package game

import (
	"math"
	"sync"
	"time"
)

const (
	doraTankID uint32 = 10000080

	doraBasicAttack uint32 = 354100
	doraPassiveID   uint32 = 354101
	doraBuffSpdHit  uint32 = 354111
	doraBuffFly1    uint32 = 354121
	doraBuffFly2    uint32 = 354122
	doraBuffFlyCD   uint32 = 354123
	doraBuffFly4    uint32 = 354124
	doraBuffFly5    uint32 = 354125
	doraBuffFly6    uint32 = 354126
	doraBuffFlyEnd  uint32 = 354131

	doraSkillE      uint32 = 354201
	doraObjTrapWarn uint32 = 354202
	doraObjTrapOpen uint32 = 354203
	doraBuffTrapSil uint32 = 354203
	doraBuffTrapSlw uint32 = 354204
	doraBuffEMark   uint32 = 354208
	doraBuffTrapHoT uint32 = 354209
	doraBuffTrapMP  uint32 = 354210

	doraSkillSpace uint32 = 354301
	doraBuffSpMark uint32 = 354303
	doraBuffRoot   uint32 = 354304
	doraObjSpWarn  uint32 = 354305

	doraSkillR uint32 = 354401
)

func init() {
	RegisterTankBehavior(doraTankID, func() ActorBehavior {
		return &DoraemonBehavior{}
	})
}

// DoraemonBehavior implements Doraemon (10000080) matching doraemon_actions.py.
type DoraemonBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch            uint64
	spawnBuffSent    bool
	passiveReadyAtMS int64
	flightUntilMS    int64
	readyUntilMS     int64
}

func (d *DoraemonBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.spawnBuffSent = false
	d.passiveReadyAtMS = 0
	d.flightUntilMS = 0
	d.readyUntilMS = 0
}

func (d *DoraemonBehavior) endFlightLocked(actorID uint32, now int64) []BuffEvent {
	if d.flightUntilMS <= now {
		return nil
	}
	d.flightUntilMS = 0
	return []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly1},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly2},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly4},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly5},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly6},
		{TargetID: actorID, TemplateID: doraBuffFlyEnd, Stacks: 1, DurationMS: 1000},
	}
}

func (d *DoraemonBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if d.readyUntilMS > now {
		return ActionResult{}
	}

	if slotNo == 0 {
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   doraBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
	}

	cancelFlight := d.endFlightLocked(ctx.ActorID, now)

	switch slotNo {
	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		ep := d.epoch
		var ticks []DelayedAction
		for i := 1; i <= 6; i++ {
			ticks = append(ticks, DelayedAction{
				DelayMS: i * 500,
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					res := ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   doraSkillE,
							StartX:     tx,
							StartY:     ty,
							DestX:      tx,
							DestY:      ty,
							Radius:     84,
							School:     "energy",
							DamageMult: 0.5,
							OnHitBuffs: []uint32{doraBuffTrapSil, doraBuffTrapSlw, doraBuffEMark},
						}},
					}
					if math.Hypot(float64(ctx.PosX-tx), float64(ctx.PosY-ty)) <= 84 {
						res.CleanseCC = true
						res.MPGain = 30
						res.HealSelfMaxPct = 0.20
						res.Buffs = []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: doraBuffTrapHoT, Stacks: 1, DurationMS: 3500},
							{TargetID: ctx.ActorID, TemplateID: doraBuffTrapMP, Stacks: 1, DurationMS: 3500},
						}
					}
					return res
				},
			})
		}

		return ActionResult{
			Buffs: cancelFlight,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    doraSkillE,
				CooldownMS: 8000,
			}},
			Objects: []ObjectEvent{
				{Template: doraSkillE, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3500},
				{Template: doraObjTrapWarn, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 500},
			},
			Delayed: []DelayedAction{{
				DelayMS: 500,
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        doraObjTrapOpen,
							PosX:            tx,
							PosY:            ty,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							LifeMS:          3000,
							DestroyOnExpire: true,
						}},
						Delayed: ticks,
					}
				},
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		d.readyUntilMS = now + 50
		ep := d.epoch
		return ActionResult{
			Buffs: cancelFlight,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    doraSkillSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: doraSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Objects: []ObjectEvent{{
				Template: doraObjSpWarn,
				PosX:     tx,
				PosY:     ty,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   700,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					d.readyUntilMS = 0
					return ActionResult{
						Fires: []FireEvent{{
							Template:     doraSkillSpace,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        tx,
							DestY:        ty,
							Speed:        800,
							DamageMult:   0,
							School:       "energy",
							ThroughWalls: true,
						}},
					}
				},
			}},
		}

	case 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Buffs: cancelFlight,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    doraSkillR,
				CooldownMS: 8000,
			}},
			Fires: []FireEvent{{
				Template:     doraSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1200,
				DamageMult:   0,
				School:       "energy",
				ThroughWalls: true,
			}},
			Objects: []ObjectEvent{{
				Template:        doraSkillR,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          4000,
				DestroyOnExpire: true,
			}},
		}
	}

	return ActionResult{}
}

func (d *DoraemonBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != doraSkillSpace || targetID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:         "circle",
			Template:      doraSkillSpace,
			StartX:        ctx.TargetX,
			StartY:        ctx.TargetY,
			DestX:         ctx.TargetX,
			DestY:         ctx.TargetY,
			Radius:        168,
			School:        "energy",
			DamageMult:    3.35,
			PushTargets:   true,
			PushDestX:     ctx.TargetX,
			PushDestY:     ctx.TargetY,
			PushSpeed:     480,
			PushMoveType:  1,
			MarkBuff:      doraBuffEMark,
			MarkBonusMult: 1.5,
			OnHitBuffs:    []uint32{doraBuffSpMark},
			ConditionalBuffs: []BuffEvent{{
				TargetID:    0,
				TemplateID:  doraBuffRoot,
				Stacks:      1,
				DurationMS:  2000,
				RequireBuff: doraBuffEMark,
			}},
		}},
	}
}

func (d *DoraemonBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	if damage <= 0 {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	buffs := []BuffEvent{{
		TargetID:   ctx.ActorID,
		TemplateID: doraBuffSpdHit,
		Stacks:     1,
		DurationMS: 2000,
	}}
	if now >= d.passiveReadyAtMS {
		d.passiveReadyAtMS = now + 30000
		d.flightUntilMS = now + 4000
		buffs = append(buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: doraBuffFly1, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: doraBuffFly2, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: doraBuffFlyCD, Stacks: 1, DurationMS: 30000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: doraBuffFly4, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: doraBuffFly5, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: doraBuffFly6, Stacks: 1, DurationMS: 4000},
		)
	}
	return ActionResult{Buffs: buffs}
}

func (d *DoraemonBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	if !d.spawnBuffSent {
		d.spawnBuffSent = true
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: doraPassiveID,
				Stacks:     1,
				DurationMS: 0,
			}},
		}
	}
	return ActionResult{}
}
