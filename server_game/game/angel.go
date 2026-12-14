package game

import (
	"math"
	"sync"
	"time"
)

const (
	agHolyBasic    = uint32(336100) // Thần Thánh Chi Tinh (1.0x energy)
	agHolyR        = uint32(336101) // Thánh Hóa / Đọa Lạc
	agHolyE        = uint32(336201) // Thánh Quang Phổ Chiếu
	agHolyEBounce  = uint32(336211) // Tia sáng nảy (1.78x energy, nảy tối đa 4 lần, mỗi lần -20%)
	agHolySpace    = uint32(336301) // Thánh Khiết Chi Cảnh
	agBuffSpLock   = uint32(336302) // Câm lặng 1s đầu Space Thánh
	agBuffSpImm2   = uint32(336311) // Bất tử 2s sau Space Thánh
	agBuffSpFX     = uint32(336314) // Hiệu ứng Space Thánh (1.1s)
	agBuffHolyDR   = uint32(336401) // Dạng Thánh: giảm 25% sát thương nhận
	agFallenBasic  = uint32(336500) // Đánh thường Đọa (1.25x physical)
	agFallenR      = uint32(336501) // Đọa Lạc
	agFallenE      = uint32(336601) // Linh Hồn Khiên Dẫn (nón 408px kéo)
	agFallenSpace  = uint32(336701) // Linh Hồn Cấm Cố (216px, 4.55x * 1.25)
	agBuffFallStun = uint32(336702) // Choáng 2s (Đọa Space)
	agBuffSwSpeed  = uint32(336109) // Tăng 50% tốc chạy 3s khi đổi dạng
	agBuffSwImm    = uint32(336108) // Bất tử 1s khi đổi dạng
)

// AngelBehavior implements TankID 10000061 (Thiên Thần / AngelActions).
type AngelBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch  uint64
	fallen bool

	pullPending bool
	pullAtMS    int64
	pullDestX   int16
	pullDestY   int16

	sanctuaryPending bool
	sanctuaryAtMS    int64

	bounceIndex   int
	bounceVisited map[uint32]bool
}

func init() {
	RegisterTankBehavior(10000061, func() ActorBehavior {
		return &AngelBehavior{}
	})
}

func (a *AngelBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.epoch++
	a.fallen = false
	a.pullPending = false
	a.sanctuaryPending = false
	a.bounceIndex = 0
	a.bounceVisited = nil
}

func (a *AngelBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		DamageReducePct: 0.25,
		DamageReduceMS:  600000,
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: agBuffHolyDR,
			InstID:     agBuffHolyDR,
			Stacks:     1,
			DurationMS: 0,
		}},
	}
}

func (a *AngelBehavior) IsMoveLocked(nowMs int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.pullPending && nowMs < a.pullAtMS
}

func (a *AngelBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || (!ctx.Killed && !ctx.Controlled) {
		return ActionResult{}
	}
	a.mu.Lock()
	if !ctx.Killed {
		if a.pullPending && ctx.Controlled {
			a.pullPending = false
			a.epoch++
			a.mu.Unlock()
			return ActionResult{
				SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: agFallenE}},
			}
		}
		a.mu.Unlock()
		return ActionResult{}
	}
	wasPull := a.pullPending
	wasFallen := a.fallen
	a.epoch++
	a.fallen = false
	a.pullPending = false
	a.sanctuaryPending = false
	a.bounceIndex = 0
	a.bounceVisited = nil
	a.mu.Unlock()

	var res ActionResult
	if wasPull {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: agFallenE})
	}
	if wasFallen {
		res.SlotSwaps = []SlotSwapEvent{
			{SlotNo: 0, SkillID: agHolyBasic, PreserveCooldown: true},
			{SlotNo: 1, SkillID: agHolyE, PreserveCooldown: true},
			{SlotNo: 2, SkillID: agHolySpace, PreserveCooldown: true},
			{SlotNo: 10, SkillID: agHolyR, PreserveCooldown: true},
		}
	}
	return res
}

func (a *AngelBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.pullPending || a.sanctuaryPending {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		fireCD := BasicFireCooldownMS(ctx)
		if a.fallen {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
			return ActionResult{
				BypassMPCost: true,
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       agFallenBasic,
					CooldownMS:    fireCD,
					ExactCooldown: true,
				}},
				Fires: []FireEvent{{
					Template:   agFallenBasic,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      565,
					DamageMult: 1.25,
					School:     "physical",
					Basic:      true,
				}},
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       agHolyBasic,
				CooldownMS:    fireCD,
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   agHolyBasic,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if !a.fallen {
			healPct := 0.17
			if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.EnergyAtk > 0 {
				healPct = (2.23 * ctx.Config.Combat.EnergyAtk) / float64(ctx.Config.HP)
			}
			a.bounceIndex = 1
			a.bounceVisited = map[uint32]bool{ctx.ActorID: true}
			if targetID != 0 {
				a.bounceVisited[targetID] = true
			}
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
			return ActionResult{
				BypassMPCost:   true,
				HealSelfMaxPct: healPct,
				Cooldowns: []CooldownEvent{{
					SlotNo:     1,
					SkillID:    agHolyE,
					CooldownMS: 6000,
				}},
				Fires: []FireEvent{{
					Template:     agHolyEBounce,
					StartX:       ctx.PosX,
					StartY:       ctx.PosY,
					DestX:        tx,
					DestY:        ty,
					Speed:        672,
					DamageMult:   1.78,
					School:       "energy",
					ThroughWalls: true,
					TargetID:     targetID,
				}},
			}
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		a.pullPending = true
		a.pullAtMS = now + 500
		a.pullDestX = tx
		a.pullDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    agFallenE,
				CooldownMS: 6000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: agFallenE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}

	case 2:
		if !a.fallen {
			a.sanctuaryPending = true
			a.sanctuaryAtMS = now + 1000
			return ActionResult{
				BypassMPCost: true,
				ImmuneMS:     1000,
				Cooldowns: []CooldownEvent{{
					SlotNo:     2,
					SkillID:    agHolySpace,
					CooldownMS: 25000,
				}},
				Buffs: []BuffEvent{
					{TargetID: ctx.ActorID, TemplateID: agHolySpace, InstID: agHolySpace, Stacks: 1, DurationMS: 1000},
					{TargetID: ctx.ActorID, TemplateID: agBuffSpLock, InstID: agBuffSpLock, Stacks: 1, DurationMS: 1000},
				},
				Skills: []SkillEvent{{
					Template: agHolySpace,
					TargetID: ctx.ActorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    ctx.PosX,
					DestY:    ctx.PosY,
				}},
			}
		}

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    agFallenSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: agFallenSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   agFallenSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     216,
				School:     "physical",
				DamageMult: 4.55 * 1.25,
				OnHitBuffs: []uint32{agBuffFallStun},
			}},
		}

	case 3, 10:
		preSkill := agHolyR
		if a.fallen {
			preSkill = agFallenR
		}
		a.fallen = !a.fallen
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

		res := ActionResult{
			BypassMPCost: true,
			ImmuneMS:     1000,
			Skills: []SkillEvent{{
				Template: preSkill,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    720,
				MoveType: 4,
			}},
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: agHolyR, CooldownMS: 8000},
				{SlotNo: 1, SkillID: agHolyE, CooldownMS: 0},
			},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: agBuffSwSpeed, InstID: agBuffSwSpeed, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: agBuffSwImm, InstID: agBuffSwImm, Stacks: 1, DurationMS: 1000},
			},
		}

		if a.fallen {
			res.ClearDamageReduce = true
			res.Cooldowns[0].SkillID = agFallenR
			res.Cooldowns[1].SkillID = agFallenE
			res.SlotSwaps = []SlotSwapEvent{
				{SlotNo: 0, SkillID: agFallenBasic, PreserveCooldown: true},
				{SlotNo: 1, SkillID: agFallenE, PreserveCooldown: true},
				{SlotNo: 2, SkillID: agFallenSpace, PreserveCooldown: true},
				{SlotNo: 10, SkillID: agFallenR, PreserveCooldown: true},
			}
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: agBuffHolyDR})
		} else {
			res.DamageReducePct = 0.25
			res.DamageReduceMS = 600000
			res.SlotSwaps = []SlotSwapEvent{
				{SlotNo: 0, SkillID: agHolyBasic, PreserveCooldown: true},
				{SlotNo: 1, SkillID: agHolyE, PreserveCooldown: true},
				{SlotNo: 2, SkillID: agHolySpace, PreserveCooldown: true},
				{SlotNo: 10, SkillID: agHolyR, PreserveCooldown: true},
			}
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: agBuffHolyDR, InstID: agBuffHolyDR, Stacks: 1, DurationMS: 0})
		}
		return res
	}

	return ActionResult{}
}

func (a *AngelBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != agHolyEBounce {
		return ActionResult{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.bounceIndex >= 4 {
		return ActionResult{}
	}
	if a.bounceVisited == nil {
		a.bounceVisited = make(map[uint32]bool)
	}
	if targetID != 0 {
		a.bounceVisited[targetID] = true
	}

	// Find next unvisited alive actor within 336px of impact
	var nextID uint32
	var nextX, nextY int16
	bestDist := 336.0
	for _, act := range ctx.Actors {
		if !act.Alive || act.ID == ctx.ActorID || act.Camp == ctx.Camp || a.bounceVisited[act.ID] {
			continue
		}
		d := math.Hypot(float64(act.X-ctx.TargetX), float64(act.Y-ctx.TargetY))
		if d <= bestDist {
			bestDist = d
			nextID = act.ID
			nextX = act.X
			nextY = act.Y
		}
	}
	if nextID == 0 {
		return ActionResult{}
	}

	a.bounceVisited[nextID] = true
	mult := 1.78 * math.Pow(0.8, float64(a.bounceIndex))
	a.bounceIndex++
	return ActionResult{
		Fires: []FireEvent{{
			Template:     agHolyEBounce,
			StartX:       ctx.TargetX,
			StartY:       ctx.TargetY,
			DestX:        nextX,
			DestY:        nextY,
			Speed:        672,
			DamageMult:   mult,
			School:       "energy",
			ThroughWalls: true,
			TargetID:     nextID,
		}},
	}
}

func (a *AngelBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult
	if ctx != nil && (ctx.Controlled || ctx.Silenced) && a.pullPending {
		a.pullPending = false
		a.epoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: agFallenE})
	}
	if a.pullPending && nowMs >= a.pullAtMS {
		a.pullPending = false
		res.Skills = append(res.Skills, SkillEvent{
			Template: agFallenE,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    a.pullDestX,
			DestY:    a.pullDestY,
			Ready:    0,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "cone",
			Template:     agFallenE,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        a.pullDestX,
			DestY:        a.pullDestY,
			Radius:       408,
			AngleDeg:     20,
			School:       "physical",
			DamageMult:   1.95 * 1.25,
			PushTargets:  true,
			PushDestX:    ctx.PosX,
			PushDestY:    ctx.PosY,
			PushSpeed:    600,
			PushMoveType: 5,
		})
	}

	if a.sanctuaryPending && nowMs >= a.sanctuaryAtMS {
		a.sanctuaryPending = false
		healPct := 0.22
		if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.EnergyAtk > 0 {
			healPct = (2.96 * ctx.Config.Combat.EnergyAtk) / float64(ctx.Config.HP)
		}
		res.HealSelfMaxPct = healPct
		res.CleanseCC = true
		res.ImmuneMS = 2000
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: agBuffSpImm2, InstID: agBuffSpImm2, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: agBuffSpFX, InstID: agBuffSpFX, Stacks: 1, DurationMS: 1100},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "circle",
			Template:     agHolySpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       240,
			NoDamage:     true,
			PushTargets:  true,
			PushDestX:    ctx.PosX + 240,
			PushDestY:    ctx.PosY,
			PushSpeed:    480,
			PushMoveType: 1,
		})
	}

	return res
}
