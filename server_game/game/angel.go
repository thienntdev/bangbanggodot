package game

import (
	"sync"
	"time"
)

const (
	agHolyBasic    = uint32(336100) // Thần Thánh Chi Tinh (1.0x energy)
	agHolyR        = uint32(336101) // Thánh Hóa / Đọa Lạc
	agHolyE        = uint32(336201) // Thánh Quang Phổ Chiếu
	agHolyEBounce  = uint32(336211) // Tia sáng nảy (1.78x energy)
	agHolySpace    = uint32(336301) // Thánh Khiết Chi Cảnh
	agBuffSpLock   = uint32(336302) // Câm lặng 1s đầu Space Thánh
	agBuffSpImm2   = uint32(336311) // Bất tử 2s sau Space Thánh
	agBuffSpFX     = uint32(336314) // Hiệu ứng Space Thánh (1.1s)
	agBuffHolyDR   = uint32(336401) // Dạng Thánh: giảm 25% sát thương nhận
	agFallenBasic  = uint32(336500) // Đánh thường Đọa (1.25x physical)
	agFallenR      = uint32(336501) // Đọa Lạc
	agFallenE      = uint32(336601) // Linh Hồn Khiên Dẫn (nón 408px kéo)
	agFallenSpace  = uint32(336701) // Linh Hồn Cấm Cố (216px, 5.6875x)
	agBuffFallStun = uint32(336702) // Choáng 2s (Đọa Space)
	agBuffSwSpeed  = uint32(336109) // Tăng 50% tốc chạy 3s khi đổi dạng
	agBuffSwImm    = uint32(336108) // Bất tử 1s khi đổi dạng
)

// AngelBehavior implements TankID 10000061 (Thiên Thần / AngelActions).
type AngelBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	fallen        bool

	pullPending bool
	pullAtMS    int64
	pullDestX   int16
	pullDestY   int16

	sanctuaryPending bool
	sanctuaryAtMS    int64
}

func init() {
	RegisterTankBehavior(10000061, func() ActorBehavior {
		return &AngelBehavior{}
	})
}

func (a *AngelBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.spawnBuffSent = false
	a.fallen = false
	a.pullPending = false
	a.sanctuaryPending = false
}

func (a *AngelBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.pullPending || a.sanctuaryPending {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		if a.fallen {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
			return ActionResult{
				BypassMPCost: true,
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
					Template:   agHolyEBounce,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      672,
					DamageMult: 1.78,
					School:     "energy",
					TargetID:   targetID,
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
					{TargetID: ctx.ActorID, TemplateID: agHolySpace, Stacks: 1, DurationMS: 1000},
					{TargetID: ctx.ActorID, TemplateID: agBuffSpLock, Stacks: 1, DurationMS: 1000},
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
		a.fallen = !a.fallen
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

		res := ActionResult{
			BypassMPCost: true,
			ImmuneMS:     1000,
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    720,
				MoveType: 4,
			}},
			Cooldowns: []CooldownEvent{
				{SlotNo: slotNo, SkillID: agHolyR, CooldownMS: 8000},
				{SlotNo: 1, SkillID: agHolyE, CooldownMS: 0},
			},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: agBuffSwSpeed, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: agBuffSwImm, Stacks: 1, DurationMS: 1000},
			},
		}

		if a.fallen {
			res.ClearDamageReduce = true
			res.Cooldowns[0].SkillID = agFallenR
			res.Cooldowns[1].SkillID = agFallenE
			res.SlotSwaps = []SlotSwapEvent{
				{SlotNo: 0, SkillID: agFallenBasic},
				{SlotNo: 1, SkillID: agFallenE},
				{SlotNo: 2, SkillID: agFallenSpace},
				{SlotNo: slotNo, SkillID: agFallenR},
			}
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: agBuffHolyDR})
		} else {
			res.DamageReducePct = 0.25
			res.DamageReduceMS = 600000
			res.SlotSwaps = []SlotSwapEvent{
				{SlotNo: 0, SkillID: agHolyBasic},
				{SlotNo: 1, SkillID: agHolyE},
				{SlotNo: 2, SkillID: agHolySpace},
				{SlotNo: slotNo, SkillID: agHolyR},
			}
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: agBuffHolyDR, Stacks: 1, DurationMS: 0})
		}
		return res
	}

	return ActionResult{}
}

func (a *AngelBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult
	if !a.spawnBuffSent {
		a.spawnBuffSent = true
		res.DamageReducePct = 0.25
		res.DamageReduceMS = 600000
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: agBuffHolyDR,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if a.pullPending && nowMs >= a.pullAtMS {
		a.pullPending = false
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
			BuffEvent{TargetID: ctx.ActorID, TemplateID: agBuffSpImm2, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: agBuffSpFX, Stacks: 1, DurationMS: 1100},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "circle",
			Template:     agHolySpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       240,
			PushTargets:  true,
			PushDestX:    ctx.PosX + 240,
			PushDestY:    ctx.PosY,
			PushSpeed:    480,
			PushMoveType: 1,
		})
	}

	return res
}
