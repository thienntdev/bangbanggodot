package game

import (
	"sync"
	"time"
)

const (
	icBasicZangetsu  = uint32(339100) // Trảm Nguyệt (1.0x physical)
	icBankaiBasic    = uint32(339106) // Thiên Tỏa Trảm Nguyệt (1.0x physical, 96px splash)
	icBuffEmpower    = uint32(339111) // Cường hóa Kiếm Áp (3s)
	icSkillSlash     = uint32(339121) // Kiếm Áp (408x72)
	icSkillE         = uint32(339201) // Quỷ Ảnh Bộ (1.25x physical)
	icBuffEDR        = uint32(339204) // Giảm 25% sát thương nhận (2s)
	icBuffEMark      = uint32(339210) // Dấu Tử Thần (6s)
	icSkillSpace     = uint32(339301) // Vạn Giải (Bankai)
	icBuffBkR        = uint32(339302) // Đổi R thành 339305
	icBuffBkSp       = uint32(339303) // Đổi Space thành 339306
	icSkillBkR       = uint32(339305) // Nguyệt Nha Tàn Nhẫn (1.65x, hất tung)
	icSkillBkSp      = uint32(339306) // Hắc Lưu Đột Thứ (4 nhát 1.5x crit)
	icBuffBkBasic    = uint32(339308) // Đổi đánh thường thành 339106
	icBuffBkSlowStun = uint32(339315) // Hất tung (1.5s)
	icObjCut         = uint32(339327) // Vật thể Hắc Lưu Đột Thứ (1.5s)
	icSkillR         = uint32(339401) // Nguyệt Nha Thiên Xung (1.65x)
	icBuffRSlow      = uint32(339402) // Làm chậm -50% (1.5s)
)

var icPassiveBuffs = []uint32{339101, 339102}
var icBankaiBuffs = []uint32{339301, 339302, 339303, 339308, 339309}
var icCutSelfBuffs = []uint32{339336, 339346}

// IchigoBehavior implements TankID 10000064 (Ichigo / IchigoActions).
type IchigoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	eCount        int
	eNextChargeMS int64

	empoweredUntilMS int64
	bankaiUntilMS    int64
	rUpgraded        bool
	spUpgraded       bool

	stepPending bool
	stepAtMS    int64
	stepDestX   int16
	stepDestY   int16

	formPending bool
	formAtMS    int64

	cutActive bool
	cutNextMS int64
	cutCount  int
	cutX      int16
	cutY      int16
}

func init() {
	RegisterTankBehavior(10000064, func() ActorBehavior {
		return &IchigoBehavior{}
	})
}

func (ic *IchigoBehavior) OnSpawn(ctx *ActorContext) {
	ic.mu.Lock()
	defer ic.mu.Unlock()

	ic.spawnBuffSent = false
	ic.eCount = 3
	ic.eNextChargeMS = 0
	ic.empoweredUntilMS = 0
	ic.bankaiUntilMS = 0
	ic.rUpgraded = false
	ic.spUpgraded = false
	ic.stepPending = false
	ic.formPending = false
	ic.cutActive = false
}

func (ic *IchigoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	ic.mu.Lock()
	defer ic.mu.Unlock()

	if ic.cutActive || ic.stepPending || ic.formPending {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		if ic.empoweredUntilMS > now {
			ic.empoweredUntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, true)
			healPct := 0.10
			if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.Attack > 0 {
				healPct = ctx.Config.Combat.Attack / float64(ctx.Config.HP)
			}
			return ActionResult{
				BypassMPCost: true,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo: 0,
					SkillID: func() uint32 {
						if ic.bankaiUntilMS > now {
							return icBankaiBasic
						}
						return icBasicZangetsu
					}(),
				}},
				Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: icBuffEmpower}},
				Skills: []SkillEvent{{
					Template: icSkillSlash,
					TargetID: ctx.ActorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    tx,
					DestY:    ty,
				}},
				AreaHits: []AreaHitEvent{{
					Shape:      "rect",
					Template:   icSkillSlash,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Radius:     408,
					HalfWidth:  36,
					School:     "physical",
					DamageMult: 1.0,
					Basic:      true,
					OnAreaHit: func(hitCount int) ActionResult {
						if hitCount <= 0 {
							return ActionResult{}
						}
						return ActionResult{
							MPGain:         15,
							HealSelfMaxPct: healPct,
						}
					},
				}},
			}
		}

		skill := icBasicZangetsu
		if ic.bankaiUntilMS > now {
			skill = icBankaiBasic
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   skill,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if ic.eCount <= 0 {
			return ActionResult{}
		}
		ic.eCount--
		if ic.eNextChargeMS == 0 {
			ic.eNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 432, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		ic.stepPending = true
		ic.stepAtMS = now + 50
		ic.stepDestX = lx
		ic.stepDestY = ly
		return ActionResult{
			MPGain: -40,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    icSkillE,
				CooldownMS: 1500,
			}},
		}

	case 2:
		if ic.spUpgraded && ic.bankaiUntilMS > now {
			ic.spUpgraded = false
			ic.empoweredUntilMS = now + 3000
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			ic.cutActive = true
			ic.cutNextMS = now + 375
			ic.cutCount = 0
			ic.cutX = lx
			ic.cutY = ly
			res := ActionResult{
				BypassMPCost:   true,
				BypassCooldown: true,
				ImmuneMS:       1500,
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    0,
					MoveType: 5,
				}},
				SlotSwaps: []SlotSwapEvent{
					{SlotNo: 2, SkillID: icSkillSpace},
					{SlotNo: 0, SkillID: icSkillSlash},
				},
				Objects: []ObjectEvent{{
					Template: icObjCut,
					PosX:     lx,
					PosY:     ly,
					Camp:     ctx.Camp,
					OwnerID:  ctx.ActorID,
					LifeMS:   1500,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: icBuffBkSp},
					{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, Stacks: 1, DurationMS: 3000},
				},
			}
			for _, bid := range icCutSelfBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: bid,
					Stacks:     1,
					DurationMS: 1500,
				})
			}
			return res
		}

		ic.formPending = true
		ic.formAtMS = now + 50
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    icSkillSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: icSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}

	case 3, 10:
		skill := icSkillR
		debuff := icBuffRSlow
		upgraded := ic.rUpgraded && ic.bankaiUntilMS > now
		if upgraded {
			skill = icSkillBkR
			debuff = icBuffBkSlowStun
			ic.rUpgraded = false
		}
		ic.empoweredUntilMS = now + 3000
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		res := ActionResult{
			MPGain: -30,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    icSkillR,
				CooldownMS: 8000,
			}},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: icSkillSlash},
			},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, Stacks: 1, DurationMS: 3000},
			},
			Fires: []FireEvent{{
				Template:   skill,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      750,
				DamageMult: 1.65,
				School:     "physical",
				Piercing:   true,
			}},
		}
		if upgraded {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: slotNo, SkillID: icSkillR})
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: icBuffBkR})
		}
		_ = debuff
		return res
	}

	return ActionResult{}
}

func (ic *IchigoBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case icBankaiBasic:
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   icBankaiBasic,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     96,
				School:     "physical",
				DamageMult: 1.0,
				Basic:      true,
			}},
		}
	case icSkillR:
		return ActionResult{
			Buffs: []BuffEvent{{TargetID: targetID, TemplateID: icBuffRSlow, Stacks: 1, DurationMS: 1500}},
		}
	case icSkillBkR:
		return ActionResult{
			Buffs: []BuffEvent{{TargetID: targetID, TemplateID: icBuffBkSlowStun, Stacks: 1, DurationMS: 1500}},
		}
	}
	return ActionResult{}
}

func (ic *IchigoBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	ic.mu.Lock()
	defer ic.mu.Unlock()

	var res ActionResult
	if !ic.spawnBuffSent {
		ic.spawnBuffSent = true
		for _, bid := range icPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	for ic.eNextChargeMS != 0 && ic.eNextChargeMS <= nowMs {
		if ic.eCount < 3 {
			ic.eCount++
		}
		if ic.eCount < 3 {
			ic.eNextChargeMS += 6000
		} else {
			ic.eNextChargeMS = 0
		}
	}

	if ic.stepPending && nowMs >= ic.stepAtMS {
		ic.stepPending = false
		ic.empoweredUntilMS = nowMs + 3000
		res.DamageReducePct = 0.25
		res.DamageReduceMS = 2000
		res.Moves = append(res.Moves, MoveEvent{
			TargetID: 0,
			DestX:    ic.stepDestX,
			DestY:    ic.stepDestY,
			Speed:    0,
			MoveType: 5,
		})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: icSkillSlash})
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: icBuffEDR, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, Stacks: 1, DurationMS: 3000},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   icSkillE,
			StartX:     ic.stepDestX,
			StartY:     ic.stepDestY,
			DestX:      ic.stepDestX,
			DestY:      ic.stepDestY,
			Radius:     72,
			School:     "physical",
			DamageMult: 1.25,
			OnHitBuffs: []uint32{icBuffEMark},
		})
	}

	if ic.formPending && nowMs >= ic.formAtMS {
		ic.formPending = false
		ic.bankaiUntilMS = nowMs + 10000
		ic.empoweredUntilMS = nowMs + 3000
		ic.rUpgraded = true
		ic.spUpgraded = true
		res.CleanseCC = true
		res.MPGain = 75
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     10,
			SkillID:    icSkillBkR,
			CooldownMS: 0,
		})
		res.SlotSwaps = append(res.SlotSwaps,
			SlotSwapEvent{SlotNo: 0, SkillID: icSkillSlash},
			SlotSwapEvent{SlotNo: 2, SkillID: icSkillBkSp},
			SlotSwapEvent{SlotNo: 10, SkillID: icSkillBkR},
		)
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, Stacks: 1, DurationMS: 3000})
		for _, bid := range icBankaiBuffs {
			dur := uint32(10000)
			if bid == 339301 || bid == 339309 {
				dur = 2000
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
	}

	if ic.cutActive && nowMs >= ic.cutNextMS {
		ic.cutCount++
		ic.cutNextMS += 375
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   icSkillBkSp,
			StartX:     ic.cutX,
			StartY:     ic.cutY,
			DestX:      ic.cutX,
			DestY:      ic.cutY,
			Radius:     96,
			School:     "physical",
			DamageMult: 1.5,
			ForceCrit:  true,
		})
		if ic.cutCount >= 4 {
			ic.cutActive = false
			for _, bid := range icCutSelfBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					Remove:     true,
					TargetID:   ctx.ActorID,
					TemplateID: bid,
				})
			}
		}
	}

	return res
}
