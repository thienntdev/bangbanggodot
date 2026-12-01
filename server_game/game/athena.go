package game

import (
	"sync"
	"time"
)

const (
	athTankID uint32 = 10000085

	athBasicAttack uint32 = 359100
	athPassiveID   uint32 = 359101
	athSkillPass   uint32 = 359111
	athBuffPass1   uint32 = 359112
	athBuffPassHoT uint32 = 359113

	athSkillE     uint32 = 359201
	athSkillSpace uint32 = 359301
	athBuffSpImm  uint32 = 359301
	athBuffSpMark uint32 = 359302

	athSkillR   uint32 = 359401
	athBuffRMrk uint32 = 359401
	athObjRZone uint32 = 359701
)

func init() {
	RegisterTankBehavior(athTankID, func() ActorBehavior {
		return &AthenaBehavior{}
	})
}

// AthenaBehavior implements Athena (10000085) matching athena_actions.py.
type AthenaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	rCount        int
	rNextChargeMS int64
	lastMPMS      int64
}

func (a *AthenaBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.epoch++
	a.rCount = 3
	a.rNextChargeMS = 0
	a.lastMPMS = time.Now().UnixMilli()
}

func (a *AthenaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	for a.rNextChargeMS > 0 && a.rNextChargeMS <= nowMs {
		if a.rCount < 3 {
			a.rCount++
		}
		if a.rCount < 3 {
			a.rNextChargeMS += 6000
		} else {
			a.rNextChargeMS = 0
		}
	}

	if a.lastMPMS == 0 {
		a.lastMPMS = nowMs
		return ActionResult{}
	}
	if nowMs-a.lastMPMS >= 3000 {
		a.lastMPMS = nowMs
		return ActionResult{MPGain: 10}
	}
	return ActionResult{}
}

func (a *AthenaBehavior) passiveResult(ctx *ActorContext, epoch uint64) ActionResult {
	healFrac := 0.0
	hotFrac := 0.0
	if ctx.Config != nil && ctx.Config.HP > 0 {
		eatk := float64(ctx.Config.Combat.EnergyAtk)
		hp := float64(ctx.Config.HP)
		healFrac = (eatk * 1.5) / hp
		hotFrac = (eatk * 0.3) / hp
	}

	delayed := make([]DelayedAction, 0, 5)
	for i := 1; i <= 5; i++ {
		delayed = append(delayed, DelayedAction{
			DelayMS: 400 * i,
			Run: func() ActionResult {
				a.mu.Lock()
				defer a.mu.Unlock()
				if a.epoch != epoch {
					return ActionResult{}
				}
				return ActionResult{HealSelfMaxPct: hotFrac}
			},
		})
	}

	return ActionResult{
		HealSelfMaxPct: healFrac,
		Skills: []SkillEvent{{
			Template: athSkillPass,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: athBuffPass1, Stacks: 1, DurationMS: 1000},
			{TargetID: ctx.ActorID, TemplateID: athBuffPassHoT, Stacks: 1, DurationMS: 2000},
		},
		Delayed: delayed,
	}
}

func athMergeResult(dst *ActionResult, src ActionResult) {
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.Delayed = append(dst.Delayed, src.Delayed...)
	dst.HealSelfMaxPct += src.HealSelfMaxPct
}

func (a *AthenaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := a.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   athBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		allyID := targetID
		if allyID == 0 {
			allyID = ctx.ActorID
		}
		return ActionResult{
			Skills: []SkillEvent{{
				Template: athSkillE,
				TargetID: allyID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    athSkillE,
				CooldownMS: 8000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.epoch != epoch {
						return ActionResult{}
					}
					res := ActionResult{
						CleanseCC: allyID == ctx.ActorID,
						Skills: []SkillEvent{{
							Template: athSkillE,
							TargetID: allyID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    destX,
							DestY:    destY,
						}},
						Shields: []ShieldEvent{{
							TargetID: allyID,
							MaxHPPct: 0.30,
						}},
						Buffs: []BuffEvent{{
							TargetID:   allyID,
							TemplateID: athSkillE,
							Stacks:     1,
							DurationMS: 2000,
						}},
					}
					athMergeResult(&res, a.passiveResult(ctx, epoch))
					return res
				},
			}},
		}

	case 2:
		allyID := targetID
		if allyID == 0 {
			allyID = ctx.ActorID
		}
		res := ActionResult{
			Skills: []SkillEvent{{
				Template: athSkillSpace,
				TargetID: allyID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    athSkillSpace,
				CooldownMS: 25000,
			}},
			Buffs: []BuffEvent{
				{TargetID: allyID, TemplateID: athBuffSpImm, Stacks: 1, DurationMS: 3000},
				{TargetID: allyID, TemplateID: athBuffSpMark, Stacks: 1, DurationMS: 3000},
			},
			Delayed: []DelayedAction{{
				DelayMS: 3000,
				Run: func() ActionResult {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{HealSelfMaxPct: 0.30}
				},
			}},
		}
		athMergeResult(&res, a.passiveResult(ctx, epoch))
		return res

	case 10:
		if a.rCount <= 0 {
			return ActionResult{}
		}
		a.rCount--
		if a.rNextChargeMS == 0 {
			a.rNextChargeMS = now + 6000
		}
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		res := ActionResult{
			Skills: []SkillEvent{{
				Template: athSkillR,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    px,
				DestY:    py,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    athSkillR,
				CooldownMS: 2000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        athObjRZone,
							PosX:            px,
							PosY:            py,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							DestroyOnExpire: true,
							LifeMS:          500,
						}},
						AreaHits: []AreaHitEvent{
							{
								Shape:      "circle",
								Template:   athSkillR,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     96,
								School:     "energy",
								DamageMult: 1.76,
							},
							{
								Shape:            "circle",
								Template:         athSkillR,
								StartX:           px,
								StartY:           py,
								DestX:            px,
								DestY:            py,
								Radius:           96,
								School:           "true",
								TargetMissingPct: 0.15,
							},
						},
					}
				},
			}},
		}
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: athBuffRMrk,
				Stacks:     1,
				DurationMS: 1000,
			})
		}
		athMergeResult(&res, a.passiveResult(ctx, epoch))
		return res
	}

	return ActionResult{}
}
