package game

import (
	"math"
	"sync"
	"time"
)

const (
	narutoBasicNormal = uint32(318100) // Phong Kiếm
	narutoSkillE      = uint32(318201) // Phân Thân Tứ Liên Đạn
	narutoBuffEDR     = uint32(318202) // Giảm 50% sát thương nhận (2.5s)
	narutoBasicClone  = uint32(318211) // Phân Thân Liên Đạn (xuyên mục tiêu & tường, giảm 50% lên công trình)
	narutoBuffESlow1  = uint32(318212) // -25% tốc chạy
	narutoBuffESlow2  = uint32(318213) // -50% tốc chạy
	narutoBuffESlow3  = uint32(318214) // -75% tốc chạy
	narutoBuffEStun   = uint32(318216) // Hất tung / Choáng 1s
	narutoSkillSpace  = uint32(318301) // Toàn Phong Thủ Lý Kiếm (Rasenshuriken)
	narutoBuffSpSil   = uint32(318302) // Câm lặng 1s
	narutoBuffSpSlow  = uint32(318303) // Làm chậm -50% (2s)
	narutoVortexObj   = uint32(318304) // Xoáy Thủ Lý Kiếm (4s)
	narutoBuffVorSlow = uint32(318311) // Làm chậm cộng dồn
	narutoBuffVorAmp  = uint32(318313) // +50% sát thương đánh thường nhận
	narutoSkillR      = uint32(318401) // Loa Toàn Hoàn (Rasengan)
	narutoBuffRAbsorb = uint32(318402) // Hấp thụ đạn (1s)
	narutoSkillRHit   = uint32(318411) // Nổ Loa Toàn Hoàn
	narutoBuffRRoot   = uint32(318413) // Trói 1s
	narutoBuffRAtkSpd = uint32(318414) // +50% tốc đánh (3s)
	narutoBuffRMove   = uint32(318415) // +50% tốc chạy (3s)
	narutoBuffRDash   = uint32(318416) // Buff lướt R
)

var narutoPassiveBuffs = []uint32{318101, 318102, 318103}
var narutoNineTailsBuffs = []uint32{318111, 318112, 318113, 318115, 318116, 318117}

// NarutoBehavior implements TankID 10000044 (Naruto / NarutoActions).
type NarutoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64
	mpNextMS      int64

	eShots  int
	eEndMS  int64
	eHits   map[uint32]int
	eHitExp map[uint32]int64

	nineTailsEndMS int64

	spaceReady  bool
	spaceAtMS   int64
	spaceStartX int16
	spaceStartY int16
	spaceDestX  int16
	spaceDestY  int16

	dashActive bool
	dashEndMS  int64

	vortexActive bool
	vortexX      int16
	vortexY      int16
	vortexNextMS int64
	vortexTicks  int
}

func init() {
	RegisterTankBehavior(10000044, func() ActorBehavior {
		return &NarutoBehavior{}
	})
}

func (n *NarutoBehavior) ensureMapsLocked() {
	if n.eHits == nil {
		n.eHits = make(map[uint32]int)
	}
	if n.eHitExp == nil {
		n.eHitExp = make(map[uint32]int64)
	}
}

func (n *NarutoBehavior) IsMoveLocked(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.dashActive && nowMS >= n.dashEndMS {
		n.dashActive = false
	}
	return n.spaceReady || n.dashActive
}

func (n *NarutoBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	n.spawnBuffSent = false
	n.castEpoch++
	n.mpNextMS = now + 3000

	n.eShots = 0
	n.eEndMS = 0
	n.eHits = make(map[uint32]int)
	n.eHitExp = make(map[uint32]int64)

	n.nineTailsEndMS = 0
	n.spaceReady = false
	n.spaceAtMS = 0
	n.dashActive = false
	n.vortexActive = false
	n.vortexTicks = 0
}

func (n *NarutoBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	n.OnSpawn(ctx)
	n.mu.Lock()
	n.spawnBuffSent = true
	n.mu.Unlock()
	var buffs []BuffEvent
	for _, bid := range narutoPassiveBuffs {
		buffs = append(buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
		})
	}
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: narutoBasicNormal, PreserveCooldown: true}},
	}
}

func (n *NarutoBehavior) HasBorrowedBasicActive(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.eShots > 0 && nowMS < n.eEndMS
}

func (n *NarutoBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return narutoBasicClone
}

func (n *NarutoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ensureMapsLocked()

	if ctx.SlotOnCD || n.spaceReady || n.dashActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		enhanced := n.eShots > 0 && now < n.eEndMS
		if ctx.IsBorrowed && !enhanced {
			return ActionResult{}
		}
		nine := !ctx.IsBorrowed && now < n.nineTailsEndMS
		tmpl := narutoBasicNormal
		rng := float64(408)
		spd := int16(583)
		pierce := false
		throughWalls := false
		skipDirect := false
		structMult := 0.0
		if enhanced {
			tmpl = narutoBasicClone
			rng = 480
			spd = 960
			pierce = true
			throughWalls = true
			skipDirect = true
			structMult = 0.5
			n.eShots--
		}
		mult := 1.0
		lifesteal := 0.0
		if nine {
			mult = 1.5
			lifesteal = 0.5
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(rng), false)
		cdSkill := tmpl
		res := ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:          tmpl,
				StartX:            ctx.PosX,
				StartY:            ctx.PosY,
				DestX:             tx,
				DestY:             ty,
				Speed:             spd,
				DamageMult:        mult,
				School:            "physical",
				Basic:             true,
				Piercing:          pierce,
				ThroughWalls:      throughWalls,
				SkipDirectDamage:  skipDirect,
				StructureDmgMult:  structMult,
				Lifesteal:         lifesteal,
				MarkBuff:          narutoBuffVorAmp,
				MarkRequireCaster: true,
				MarkBonusMult:     1.5,
			}},
		}
		if enhanced && n.eShots == 0 {
			n.eEndMS = 0
			cdSkill = narutoBasicNormal
			res.Buffs = []BuffEvent{{TargetID: ctx.ActorID, TemplateID: narutoSkillE, InstID: narutoSkillE, Remove: true}}
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: narutoBasicNormal, PreserveCooldown: true}}
		}
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: cdSkill, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}}
		return res

	case 1:
		if !ctx.IsBorrowed && ctx.HasMP && ctx.MP < 25 {
			return ActionResult{}
		}
		n.eShots = 4
		n.eEndMS = now + 5000
		return ActionResult{
			Cooldowns:       []CooldownEvent{{SlotNo: 1, SkillID: narutoSkillE, CooldownMS: 5000}},
			DamageReducePct: 0.5,
			DamageReduceMS:  2500,
			SlotSwaps:       []SlotSwapEvent{{SlotNo: 0, SkillID: narutoBasicClone, PreserveCooldown: true}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: narutoSkillE, InstID: narutoSkillE, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: narutoBuffEDR, InstID: narutoBuffEDR, Stacks: 1, DurationMS: 2500},
			},
		}

	case 2:
		if ctx.HasMP && ctx.MP < 50 {
			return ActionResult{}
		}
		return n.useSkillSpace(ctx, destX, destY, now)

	case 3, 10:
		if ctx.HasMP && ctx.MP < 25 {
			return ActionResult{}
		}
		return n.useSkillR(ctx, destX, destY)
	}
	return ActionResult{}
}

func (n *NarutoBehavior) useSkillSpace(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 528, false)
	n.spaceReady = true
	n.spaceAtMS = now + 500
	n.spaceStartX = ctx.PosX
	n.spaceStartY = ctx.PosY
	n.spaceDestX = tx
	n.spaceDestY = ty

	return ActionResult{
		Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: narutoSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: narutoSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Moves: []MoveEvent{{
			DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
		}},
	}
}

func (n *NarutoBehavior) triggerVortexLocked(ctx *ActorContext, vx, vy int16, now int64) ActionResult {
	n.vortexActive = true
	n.vortexX = vx
	n.vortexY = vy
	n.vortexNextMS = now + 500
	n.vortexTicks = 0
	return ActionResult{
		Objects: []ObjectEvent{{
			Template: narutoVortexObj, PosX: vx, PosY: vy, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 4000, DestroyOnExpire: true,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:            "circle",
			Template:         narutoSkillSpace,
			StartX:           vx,
			StartY:           vy,
			DestX:            vx,
			DestY:            vy,
			Radius:           144,
			ExactCenter:      true,
			School:           "physical",
			DamageMult:       3.5,
			StructureDmgMult: 0.5,
			OnHitBuffs:       []uint32{narutoBuffSpSil, narutoBuffSpSlow},
		}},
	}
}

func (n *NarutoBehavior) useSkillR(ctx *ActorContext, destX, destY int16) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
	dirX := float64(tx - ctx.PosX)
	dirY := float64(ty - ctx.PosY)
	dist := math.Hypot(dirX, dirY)
	if dist <= 0 {
		dirX, dirY = 1, 0
	} else {
		dirX /= dist
		dirY /= dist
	}

	dashDist := math.Hypot(float64(dx-ctx.PosX), float64(dy-ctx.PosY))
	dashDur := int64(math.Round(dashDist * 1000.0 / 960.0))
	if dashDur < 20 {
		dashDur = 20
	}
	scaledDashDur := GetGamePace().ScaleDashDuration(dashDur)
	if scaledDashDur < 20 {
		scaledDashDur = dashDur
	}
	n.dashActive = true
	n.dashEndMS = time.Now().UnixMilli() + scaledDashDur
	epoch := n.castEpoch
	walls := ctx.Walls
	bounds := ctx.Bounds
	actorID := ctx.ActorID

	return ActionResult{
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: narutoSkillR, CooldownMS: 8000}},
		Skills: []SkillEvent{{
			Template: narutoSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    dx,
			DestY:    dy,
		}},
		Moves: []MoveEvent{{
			DestX: dx, DestY: dy, Speed: 960, MoveType: 3,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: narutoBuffRAbsorb, InstID: narutoBuffRAbsorb, Stacks: 1, DurationMS: 1000},
			{TargetID: ctx.ActorID, TemplateID: narutoBuffRDash, InstID: narutoBuffRDash, Stacks: 1, DurationMS: uint32(scaledDashDur)},
		},
		DashImpacts: []DashImpactEvent{{
			Camp:       ctx.Camp,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      dx,
			DestY:      dy,
			Radius:     36,
			DurationMS: dashDur,
			SkipOnMiss: true,
			OnImpact: func(impactX, impactY, targetX, targetY int16) ActionResult {
				n.mu.Lock()
				if !n.dashActive || n.castEpoch != epoch {
					n.mu.Unlock()
					return ActionResult{}
				}
				n.dashActive = false
				n.mu.Unlock()

				backRawX := int16(math.Round(float64(impactX) - dirX*240.0))
				backRawY := int16(math.Round(float64(impactY) - dirY*240.0))
				backX, backY := ClipTankMotion(walls, impactX, impactY, backRawX, backRawY, bounds)

				return ActionResult{
					MPGain: 25,
					Buffs: []BuffEvent{
						{TargetID: actorID, TemplateID: narutoBuffRDash, InstID: narutoBuffRDash, Remove: true},
						{TargetID: actorID, TemplateID: narutoBuffRAtkSpd, InstID: narutoBuffRAtkSpd, Stacks: 1, DurationMS: 3000},
						{TargetID: actorID, TemplateID: narutoBuffRMove, InstID: narutoBuffRMove, Stacks: 1, DurationMS: 3000},
					},
					Skills: []SkillEvent{{
						Template: narutoSkillRHit,
						StartX:   impactX,
						StartY:   impactY,
						DestX:    dx,
						DestY:    dy,
					}},
					Moves: []MoveEvent{{
						DestX: backX, DestY: backY, Speed: 960, MoveType: 4,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:        "circle",
						Template:     narutoSkillRHit,
						StartX:       impactX,
						StartY:       impactY,
						DestX:        impactX,
						DestY:        impactY,
						Radius:       144,
						ExactCenter:  true,
						School:       "physical",
						DamageMult:   1.96,
						OnHitBuffs:   []uint32{narutoBuffRRoot},
						PushTargets:  true,
						PushDestX:    impactX,
						PushDestY:    impactY,
						PushStopDist: 72,
						PushSpeed:    0,
						PushMoveType: 5,
					}},
				}
			},
		}},
	}
}

func (n *NarutoBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ensureMapsLocked()

	now := time.Now().UnixMilli()
	maxMP := int32(100)
	if ctx.Config != nil && ctx.Config.MP > 0 {
		maxMP = ctx.Config.MP
	}
	passiveTrueRaw := float64(maxMP) * 0.05
	if ctx.IsBorrowed {
		passiveTrueRaw = 0
	}

	switch template {
	case narutoBasicNormal:
		res := ActionResult{
			MPGain: 5,
			CooldownPcts: []CooldownPctEvent{
				{SlotNo: 1, SkillID: narutoSkillE, ReduceMS: 250},
				{SlotNo: 2, SkillID: narutoSkillSpace, ReduceMS: 1250},
				{SlotNo: 10, SkillID: narutoSkillR, ReduceMS: 400},
			},
		}
		if !ctx.NonTankTarget && targetID != 0 {
			res.TargetMPs = []TargetMPEvent{{TargetID: targetID, Delta: -5}}
		}
		if targetID != 0 && passiveTrueRaw > 0 {
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    narutoBasicNormal,
				TargetID:    targetID,
				StartX:      ctx.TargetX,
				StartY:      ctx.TargetY,
				DestX:       ctx.TargetX,
				DestY:       ctx.TargetY,
				Radius:      144,
				ExactCenter: true,
				School:      "true",
				RawOverride: passiveTrueRaw,
			})
		}
		return res

	case narutoBasicClone:
		var res ActionResult
		if !ctx.IsBorrowed {
			res.MPGain = 5
			res.CooldownPcts = []CooldownPctEvent{
				{SlotNo: 1, SkillID: narutoSkillE, ReduceMS: 250},
				{SlotNo: 2, SkillID: narutoSkillSpace, ReduceMS: 1250},
				{SlotNo: 10, SkillID: narutoSkillR, ReduceMS: 400},
			}
			if !ctx.NonTankTarget && targetID != 0 {
				res.TargetMPs = []TargetMPEvent{{TargetID: targetID, Delta: -5}}
			}
		}
		if targetID != 0 {
			dist := math.Hypot(float64(ctx.TargetX-ctx.PosX), float64(ctx.TargetY-ctx.PosY))
			mult := 0.75 + math.Min(1.0, dist/480.0)
			if !ctx.IsBorrowed && now < n.nineTailsEndMS {
				mult *= 1.5
			}
			if ctx.HasBuffFrom != nil && ctx.HasBuffFrom(targetID, narutoBuffVorAmp, ctx.ActorID) {
				mult *= 1.5
			}
			lifesteal := 0.0
			if !ctx.IsBorrowed && now < n.nineTailsEndMS {
				lifesteal = 0.5
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:            "circle",
				Template:         narutoBasicClone,
				TargetID:         targetID,
				StartX:           ctx.TargetX,
				StartY:           ctx.TargetY,
				DestX:            ctx.TargetX,
				DestY:            ctx.TargetY,
				Radius:           144,
				ExactCenter:      true,
				School:           "physical",
				Basic:            true,
				DamageMult:       mult,
				StructureDmgMult: 0.5,
				Lifesteal:        lifesteal,
				ExtraTrueRaw:     passiveTrueRaw,
			})

			cnt := 0
			if exp, ok := n.eHitExp[targetID]; ok && now < exp {
				cnt = n.eHits[targetID]
			}
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: targetID, TemplateID: narutoBuffESlow1, InstID: narutoBuffESlow1, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: narutoBuffESlow2, InstID: narutoBuffESlow2, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: narutoBuffESlow3, InstID: narutoBuffESlow3, Remove: true},
			)
			if cnt >= 3 {
				n.eHits[targetID] = 0
				n.eHitExp[targetID] = 0
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: targetID, TemplateID: narutoBuffEStun, InstID: narutoBuffEStun, Stacks: 1, DurationMS: 1000,
				})
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:             "circle",
					Template:          narutoBasicClone,
					TargetID:          targetID,
					StartX:            ctx.TargetX,
					StartY:            ctx.TargetY,
					DestX:             ctx.TargetX,
					DestY:             ctx.TargetY,
					Radius:            144,
					ExactCenter:       true,
					School:            "true",
					NoDamage:          true,
					ExtraTrueMaxHPPct: 0.10,
				})
			} else {
				n.eHits[targetID] = cnt + 1
				n.eHitExp[targetID] = now + 1500
				slows := [3]uint32{narutoBuffESlow1, narutoBuffESlow2, narutoBuffESlow3}
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: targetID, TemplateID: slows[cnt], InstID: slows[cnt], Stacks: 1, DurationMS: 1500,
				})
			}
		}
		return res

	case narutoSkillSpace:
		vx, vy := ctx.HitX, ctx.HitY
		if vx == 0 && vy == 0 {
			vx, vy = ctx.TargetX, ctx.TargetY
		}
		return n.triggerVortexLocked(ctx, vx, vy, now)
	}
	return ActionResult{}
}

func (n *NarutoBehavior) interruptSpaceLocked(ctx *ActorContext) ActionResult {
	if !n.spaceReady {
		return ActionResult{}
	}
	n.spaceReady = false
	n.spaceAtMS = 0
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: narutoSkillSpace}},
		Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: narutoSkillSpace, CooldownMS: 5000}},
	}
}

func (n *NarutoBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	var res ActionResult
	if n.spaceReady && (ctx.Killed || ctx.Controlled) {
		intRes := n.interruptSpaceLocked(ctx)
		res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		res.Cooldowns = append(res.Cooldowns, intRes.Cooldowns...)
	}
	if ctx.Killed && n.eShots > 0 {
		n.eShots = 0
		n.eEndMS = 0
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: narutoSkillE, InstID: narutoSkillE, Remove: true})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: narutoBasicNormal, PreserveCooldown: true})
	}
	if n.dashActive && (ctx.Killed || ctx.Controlled) {
		n.dashActive = false
		n.castEpoch++
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: narutoBuffRDash, InstID: narutoBuffRDash, Remove: true})
	}
	return res
}

func (n *NarutoBehavior) triggerNineTailsLocked(ctx *ActorContext, now int64) ActionResult {
	n.nineTailsEndMS = now + 5000

	res := ActionResult{
		MPGain:         50,
		HealSelfMaxPct: 0.15,
	}
	for _, bid := range narutoNineTailsBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 5000,
		})
	}
	return res
}

func (n *NarutoBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || ctx.NonTankTarget || ctx.IsBorrowed {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.triggerNineTailsLocked(ctx, time.Now().UnixMilli())
}

func (n *NarutoBehavior) OnAssist(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || ctx.NonTankTarget || ctx.IsBorrowed {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.triggerNineTailsLocked(ctx, time.Now().UnixMilli())
}

func (n *NarutoBehavior) HasDeadTickWork(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.vortexActive || n.spaceReady || n.dashActive || n.eShots > 0
}

func (n *NarutoBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	var res ActionResult
	if !ctx.IsBorrowed && !ctx.AttackerDead && !n.spawnBuffSent {
		n.spawnBuffSent = true
		for _, bid := range narutoPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
			})
		}
	}

	if n.dashActive && (ctx.AttackerDead || ctx.Controlled || nowMs >= n.dashEndMS) {
		n.dashActive = false
		if ctx.AttackerDead || ctx.Controlled {
			n.castEpoch++
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: narutoBuffRDash, InstID: narutoBuffRDash, Remove: true,
			})
		}
	}

	if n.eShots > 0 && (ctx.AttackerDead || (n.eEndMS > 0 && nowMs >= n.eEndMS)) {
		n.eShots = 0
		n.eEndMS = 0
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: narutoSkillE, InstID: narutoSkillE, Remove: true,
		})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo: 0, SkillID: narutoBasicNormal, PreserveCooldown: true,
		})
	}

	if !ctx.IsBorrowed && n.mpNextMS > 0 && nowMs >= n.mpNextMS {
		n.mpNextMS += 3000
		if !ctx.AttackerDead {
			res.MPGain += 10
		}
	}

	if n.spaceReady {
		if ctx.Controlled || ctx.AttackerDead {
			intRes := n.interruptSpaceLocked(ctx)
			res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
			res.Cooldowns = append(res.Cooldowns, intRes.Cooldowns...)
		} else if nowMs >= n.spaceAtMS {
			n.spaceReady = false
			n.spaceAtMS = 0
			sx, sy := n.spaceStartX, n.spaceStartY
			tx, ty := n.spaceDestX, n.spaceDestY
			res.Fires = append(res.Fires, FireEvent{
				Template:         narutoSkillSpace,
				StartX:           sx,
				StartY:           sy,
				DestX:            tx,
				DestY:            ty,
				Speed:            1056,
				School:           "physical",
				ThroughWalls:     true,
				BlowOnEnd:        true,
				SkipDirectDamage: true,
				OnEnd: func(endX, endY int16) ActionResult {
					n.mu.Lock()
					defer n.mu.Unlock()
					return n.triggerVortexLocked(ctx, endX, endY, time.Now().UnixMilli())
				},
			})
		}
	}

	if n.vortexActive && nowMs >= n.vortexNextMS {
		n.vortexTicks++
		n.vortexNextMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:            "circle",
			Template:         narutoVortexObj,
			StartX:           n.vortexX,
			StartY:           n.vortexY,
			DestX:            n.vortexX,
			DestY:            n.vortexY,
			Radius:           144,
			ExactCenter:      true,
			School:           "physical",
			DamageMult:       0.5,
			StructureDmgMult: 0.5,
			Periodic:         true,
			OnHitBuffs:       []uint32{narutoBuffVorSlow, narutoBuffVorAmp},
		})
		if n.vortexTicks >= 8 {
			n.vortexActive = false
		}
	}

	return res
}
