package game

import (
	"math"
	"sync"
	"time"
)

const (
	thorBasicNormal  = uint32(313100) // Điện Năng Chấn Đãng
	thorPassiveBuff  = uint32(313101) // Tĩnh Điện Quá Tải
	thorBuffImmune   = uint32(313121) // Miễn nhiễm đánh dấu (3s)
	thorBuffCharge1  = uint32(313131) // Siêu Năng Điện Hà tầng 1 (4s)
	thorBuffCharge2  = uint32(313132) // Siêu Năng Điện Hà tầng 2 (4s)
	thorBuffCharge3  = uint32(313133) // Siêu Năng Điện Hà tầng 3 - Choáng 1.5s
	thorSkillE       = uint32(313201) // Thiểm Điện Đạn Xạ
	thorSkillEChain  = uint32(313211) // Cầu sét nảy chuỗi
	thorSkillSpace   = uint32(313301) // Lôi Thần Chi Chùy
	thorFieldObj     = uint32(313302) // Vùng sét Lôi Thần (4s)
	thorBuffSpSlow   = uint32(313312) // Làm chậm -50% (2s)
	thorSkillR       = uint32(313401) // Lôi Điện Đả Kích (visual 500ms)
	thorSkillRObj2   = uint32(313402) // Điểm nổ sét R (600ms)
	thorBuffRStun    = uint32(313412) // Choáng 1s
)

// ThorBehavior implements TankID 10000039 (Thor / ThorActions).
type ThorBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	eCount        int
	eNextChargeMS int64

	spaceReady bool

	fieldActive bool
	fieldX      int16
	fieldY      int16
	fieldEndMS  int64
	fieldNextMS int64
	fieldTicks  int

	chargeStacks  map[uint32]int
	chargeExpiry  map[uint32]int64
	immuneUntil   map[uint32]int64
	eChainVisited map[uint32]bool
	eChainHop     int
}

func thorScaledCD(base uint32, cdrPct float64) uint32 {
	if cdrPct <= 0 {
		return base
	}
	v := uint32(math.Round(float64(base) * (1.0 - cdrPct)))
	if v < 500 {
		v = 500
	}
	return v
}

func thorIsValidEnemySnapshot(ctx *ActorContext, a ActorPosSnapshot) bool {
	return a.Alive && a.ID != ctx.ActorID && a.Camp != ctx.Camp && !a.Untargetable && !a.IsStructure
}

func thorFindTargetSnapshot(ctx *ActorContext, targetID uint32) (ActorPosSnapshot, bool) {
	for _, a := range ctx.Actors {
		if a.ID == targetID {
			return a, true
		}
	}
	for _, n := range ctx.NPCs {
		if n.ID == targetID {
			return n, true
		}
	}
	return ActorPosSnapshot{}, false
}

func init() {
	RegisterTankBehavior(10000039, func() ActorBehavior {
		return &ThorBehavior{}
	})
}

func (t *ThorBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.spawnBuffSent = false
	t.castEpoch++
	t.eCount = 2
	t.eNextChargeMS = 0
	t.spaceReady = false
	t.fieldActive = false
	t.fieldTicks = 0
	t.chargeStacks = make(map[uint32]int)
	t.chargeExpiry = make(map[uint32]int64)
	t.immuneUntil = make(map[uint32]int64)
	t.eChainVisited = make(map[uint32]bool)
	t.eChainHop = 0
}

func (t *ThorBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	t.mu.Lock()
	t.spawnBuffSent = true
	t.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: thorPassiveBuff, InstID: thorPassiveBuff, Stacks: 1,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo: 1, SkillID: thorSkillE, CooldownMS: 0, HasCount: true, Count: int8(t.eCount),
		}},
	}
}

func (t *ThorBehavior) applyChargeLocked(targetID uint32, now int64) []BuffEvent {
	if targetID == 0 {
		return nil
	}
	if t.chargeStacks == nil {
		t.chargeStacks = make(map[uint32]int)
	}
	if t.chargeExpiry == nil {
		t.chargeExpiry = make(map[uint32]int64)
	}
	if t.immuneUntil == nil {
		t.immuneUntil = make(map[uint32]int64)
	}
	if until, ok := t.immuneUntil[targetID]; ok && now < until {
		return nil
	}
	stage := 0
	if exp, ok := t.chargeExpiry[targetID]; ok && now < exp {
		stage = t.chargeStacks[targetID]
	}

	var out []BuffEvent
	out = append(out,
		BuffEvent{TargetID: targetID, TemplateID: thorBuffCharge1, InstID: thorBuffCharge1, Remove: true},
		BuffEvent{TargetID: targetID, TemplateID: thorBuffCharge2, InstID: thorBuffCharge2, Remove: true},
	)
	if stage >= 2 {
		t.chargeStacks[targetID] = 0
		t.chargeExpiry[targetID] = 0
		t.immuneUntil[targetID] = now + 3000
		out = append(out,
			BuffEvent{TargetID: targetID, TemplateID: thorBuffImmune, InstID: thorBuffImmune, Stacks: 1, DurationMS: 3000},
			BuffEvent{TargetID: targetID, TemplateID: thorBuffCharge3, InstID: thorBuffCharge3, Stacks: 1, DurationMS: 1500},
		)
		return out
	}
	nextStage := stage + 1
	t.chargeStacks[targetID] = nextStage
	t.chargeExpiry[targetID] = now + 4000
	bid := thorBuffCharge1
	if nextStage == 2 {
		bid = thorBuffCharge2
	}
	out = append(out, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 4000})
	return out
}

func (t *ThorBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.spaceReady {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo: 0, SkillID: thorBasicNormal, CooldownMS: ctx.FireIntervalMS, ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   thorBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
	case 1:
		if t.eCount <= 0 || targetID == 0 {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		if len(ctx.Actors) > 0 || len(ctx.NPCs) > 0 {
			snap, ok := thorFindTargetSnapshot(ctx, targetID)
			if !ok || !thorIsValidEnemySnapshot(ctx, snap) {
				return ActionResult{}
			}
			if math.Hypot(float64(snap.X-ctx.PosX), float64(snap.Y-ctx.PosY)) > 636.0 {
				return ActionResult{}
			}
			tx, ty = snap.X, snap.Y
		}
		t.eCount--
		if t.eNextChargeMS == 0 {
			t.eNextChargeMS = now + int64(thorScaledCD(6000, ctx.CDRPct))
		}
		t.eChainVisited = make(map[uint32]bool)
		t.eChainHop = 0
		cdMS := uint32(3000)
		if t.eCount == 0 && t.eNextChargeMS > now {
			cdMS = uint32(t.eNextChargeMS - now)
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo: 1, SkillID: thorSkillE, CooldownMS: cdMS,
				HasCount: true, Count: int8(t.eCount), NextChargeMS: uint64(t.eNextChargeMS),
			}},
			Fires: []FireEvent{{
				Template:             thorSkillE,
				StartX:               ctx.PosX,
				StartY:               ctx.PosY,
				DestX:                tx,
				DestY:                ty,
				Speed:                600,
				LifeMS:               2500,
				DamageMult:           1.93,
				School:               "energy",
				TargetID:             targetID,
				ThroughWalls:         true,
				OnlyEnemyAndMonsters: true,
				ChainVisited:         make(map[uint32]bool),
				ChainHop:             0,
			}},
		}
	case 2:
		return t.useSkillSpace(ctx, destX, destY)
	case 10:
		return t.useSkillR(ctx, destX, destY)
	}
	return ActionResult{}
}

func (t *ThorBehavior) useSkillSpace(ctx *ActorContext, destX, destY int16) ActionResult {
	t.spaceReady = true
	epoch := t.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)

	launchAt := func(sx, sy int16, controlled bool) ActionResult {
		t.mu.Lock()
		if t.castEpoch != epoch || !t.spaceReady {
			t.mu.Unlock()
			return ActionResult{}
		}
		t.spaceReady = false
		if controlled {
			t.castEpoch++
			t.mu.Unlock()
			return ActionResult{
				SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: thorSkillSpace}},
				Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: thorSkillSpace, CooldownMS: 10000}},
			}
		}
		t.mu.Unlock()

		aimX, aimY := Aimed(sx, sy, destX, destY, 720, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:         thorSkillSpace,
				StartX:           sx,
				StartY:           sy,
				DestX:            aimX,
				DestY:            aimY,
				Speed:            900,
				DamageMult:       1.7,
				School:           "energy",
				SkipDirectDamage: true,
				ThroughWalls:     true,
				BlowOnEnd:        true,
				OnEnd: func(endX, endY int16) ActionResult {
					return t.spaceExplodeAt(ctx.Camp, ctx.ActorID, endX, endY)
				},
			}},
		}
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: thorSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: thorSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 150,
			Run: func() ActionResult {
				return launchAt(ctx.PosX, ctx.PosY, false)
			},
			RunEx: func(live *DelayedContext) ActionResult {
				if live != nil {
					return launchAt(live.PosX, live.PosY, live.Controlled)
				}
				return launchAt(ctx.PosX, ctx.PosY, false)
			},
		}},
	}
}

func (t *ThorBehavior) useSkillR(ctx *ActorContext, destX, destY int16) ActionResult {
	epoch := t.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: thorSkillR, CooldownMS: 8000}},
		Objects: []ObjectEvent{
			{Template: thorSkillR, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 500, DestroyOnExpire: true},
			{Template: thorSkillRObj2, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 600, DestroyOnExpire: true},
		},
		Delayed: []DelayedAction{{
			DelayMS: 600,
			Run: func() ActionResult {
				t.mu.Lock()
				cancelled := t.castEpoch != epoch
				t.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:             "circle",
						Template:          thorSkillR,
						StartX:            tx,
						StartY:            ty,
						DestX:             tx,
						DestY:             ty,
						Radius:            120,
						School:            "energy",
						DamageMult:        2.29,
						ExtraTrueMaxHPPct: 0.03,
						OnHitBuffs:        []uint32{thorBuffRStun},
						OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
							return t.applyChargeBatch(hitTargets)
						},
					}},
				}
			},
		}},
	}
}

func (t *ThorBehavior) spaceExplodeAt(camp uint8, actorID uint32, px, py int16) ActionResult {
	now := time.Now().UnixMilli()
	t.mu.Lock()
	t.fieldActive = true
	t.fieldX = px
	t.fieldY = py
	t.fieldEndMS = now + 4000
	t.fieldNextMS = now + 900
	t.fieldTicks = 0
	t.mu.Unlock()

	return ActionResult{
		Objects: []ObjectEvent{{
			Template:        thorFieldObj,
			PosX:            px,
			PosY:            py,
			Camp:            camp,
			OwnerID:         actorID,
			LifeMS:          4000,
			DestroyOnExpire: true,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:             "circle",
			Template:          thorSkillSpace,
			StartX:            px,
			StartY:            py,
			DestX:             px,
			DestY:             py,
			Radius:            192,
			School:            "energy",
			DamageMult:        1.7,
			ExtraTrueMaxHPPct: 0.03,
			OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
				return t.applyChargeBatch(hitTargets)
			},
		}},
	}
}

func (t *ThorBehavior) applyChargeBatch(hitTargets []uint32) ActionResult {
	if len(hitTargets) == 0 {
		return ActionResult{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now().UnixMilli()
	var buffs []BuffEvent
	for _, tid := range hitTargets {
		buffs = append(buffs, t.applyChargeLocked(tid, now)...)
	}
	if len(buffs) == 0 {
		return ActionResult{}
	}
	return ActionResult{Buffs: buffs}
}

func (t *ThorBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case thorSkillE, thorSkillEChain:
		visited := ctx.ChainVisited
		hop := ctx.ChainHop
		if visited == nil {
			if t.eChainVisited == nil {
				t.eChainVisited = make(map[uint32]bool)
			}
			visited = t.eChainVisited
			hop = t.eChainHop
		}
		visited[targetID] = true
		hop++
		if ctx.ChainVisited == nil {
			t.eChainHop = hop
		}

		var buffs []BuffEvent
		if !ctx.NonTankTarget {
			buffs = t.applyChargeLocked(targetID, now)
		}
		res := ActionResult{
			Buffs: buffs,
			AreaHits: []AreaHitEvent{{
				Shape:             "circle",
				Template:          thorPassiveBuff,
				TargetID:          targetID,
				StartX:            ctx.PosX,
				StartY:            ctx.PosY,
				DestX:             ctx.PosX,
				DestY:             ctx.PosY,
				Radius:            5000,
				School:            "true",
				NoDamage:          true,
				ExtraTrueMaxHPPct: 0.03,
			}},
		}
		if !ctx.AttackerDead && hop < 5 && (len(ctx.Actors) > 0 || len(ctx.NPCs) > 0) {
			sx, sy := ctx.TargetX, ctx.TargetY
			if hitSnap, ok := thorFindTargetSnapshot(ctx, targetID); ok {
				sx, sy = hitSnap.X, hitSnap.Y
			} else if sx == 0 && sy == 0 {
				if ctx.HitX != 0 || ctx.HitY != 0 {
					sx, sy = ctx.HitX, ctx.HitY
				} else {
					sx, sy = ctx.PosX, ctx.PosY
				}
			}
			var nextID uint32
			var nx, ny int16
			bestDist := 336.001
			considerCandidates := func(cands []ActorPosSnapshot) {
				for _, a := range cands {
					if !thorIsValidEnemySnapshot(ctx, a) || visited[a.ID] {
						continue
					}
					d := math.Hypot(float64(a.X-sx), float64(a.Y-sy))
					if d <= bestDist {
						bestDist = d
						nextID = a.ID
						nx, ny = a.X, a.Y
					}
				}
			}
			considerCandidates(ctx.Actors)
			considerCandidates(ctx.NPCs)
			if nextID != 0 {
				res.Fires = append(res.Fires, FireEvent{
					Template:             thorSkillEChain,
					StartX:               sx,
					StartY:               sy,
					DestX:                nx,
					DestY:                ny,
					Speed:                336,
					LifeMS:               2500,
					DamageMult:           1.93 * math.Pow(0.75, float64(hop)),
					School:               "energy",
					TargetID:             nextID,
					ThroughWalls:         true,
					OnlyEnemyAndMonsters: true,
					ChainVisited:         visited,
					ChainHop:             hop,
				})
			}
		}
		return res
	case thorSkillSpace:
		px, py := ctx.PosX, ctx.PosY
		found := false
		for _, a := range ctx.Actors {
			if a.ID == targetID {
				px, py = a.X, a.Y
				found = true
				break
			}
		}
		if !found {
			if ctx.TargetX != 0 || ctx.TargetY != 0 {
				px, py = ctx.TargetX, ctx.TargetY
			} else if ctx.HitX != 0 || ctx.HitY != 0 {
				px, py = ctx.HitX, ctx.HitY
			}
		}
		t.mu.Unlock()
		res := t.spaceExplodeAt(ctx.Camp, ctx.ActorID, px, py)
		t.mu.Lock()
		return res
	}
	return ActionResult{}
}

func (t *ThorBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx.Killed {
		t.mu.Lock()
		t.spaceReady = false
		t.castEpoch++
		t.mu.Unlock()
	}
	return ActionResult{}
}

func (t *ThorBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if !t.spawnBuffSent {
		t.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: thorPassiveBuff, InstID: thorPassiveBuff, Stacks: 1,
		})
	}

	// CC interrupt during Space 150ms windup -> 10s CD + SkillStop
	if t.spaceReady && ctx.Controlled {
		t.spaceReady = false
		t.castEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: thorSkillSpace})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: thorSkillSpace, CooldownMS: 10000})
	}

	if t.eNextChargeMS > 0 && nowMs >= t.eNextChargeMS {
		stepMS := int64(thorScaledCD(6000, ctx.CDRPct))
		recharged := false
		for t.eCount < 2 && nowMs >= t.eNextChargeMS {
			t.eCount++
			t.eNextChargeMS += stepMS
			recharged = true
		}
		if t.eCount >= 2 {
			t.eCount = 2
			t.eNextChargeMS = 0
		}
		if recharged {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo: 1, SkillID: thorSkillE, CooldownMS: 0,
				HasCount: true, Count: int8(t.eCount), NextChargeMS: uint64(t.eNextChargeMS),
			})
		}
	}

	if t.fieldActive && nowMs >= t.fieldNextMS {
		t.fieldTicks++
		t.fieldNextMS += 900
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:             "circle",
			Template:          thorFieldObj,
			StartX:            t.fieldX,
			StartY:            t.fieldY,
			DestX:             t.fieldX,
			DestY:             t.fieldY,
			Radius:            192,
			School:            "energy",
			DamageMult:        0.85,
			ExtraTrueMaxHPPct: 0.03,
			OnHitBuffs:        []uint32{thorBuffSpSlow},
			OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
				return t.applyChargeBatch(hitTargets)
			},
		})
		if t.fieldTicks >= 4 || nowMs >= t.fieldEndMS {
			t.fieldActive = false
		}
	}

	return res
}
