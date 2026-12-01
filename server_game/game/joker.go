package game

import (
	"math"
	"sync"
	"time"
)

const (
	jkTankID uint32 = 10000071

	jkBasicAttack uint32 = 451100
	jkPassiveID   uint32 = 451101
	jkPassiveMark uint32 = 451102
	jkSkillE      uint32 = 451201
	jkBuffESlow   uint32 = 451204
	jkSkillSpace  uint32 = 451301
	jkBuffTearPre uint32 = 451302
	jkBuffTear    uint32 = 451303
	jkSkillR      uint32 = 451401
	jkBuffStealth uint32 = 451403
	jkSkillRExpl  uint32 = 451411
)

func init() {
	RegisterTankBehavior(jkTankID, func() ActorBehavior {
		return &JokerBehavior{}
	})
}

// JokerBehavior implements Joker (10000071) matching joker_actions.py.
type JokerBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch            uint64
	spawnBuffSent    bool
	eCharges         int
	eNextChargeMS    int64
	passiveReadyAtMS int64
	stealthUntilMS   int64
}

func (j *JokerBehavior) OnSpawn(ctx *ActorContext) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.epoch++
	j.spawnBuffSent = false
	j.eCharges = 3
	j.eNextChargeMS = 0
	j.passiveReadyAtMS = 0
	j.stealthUntilMS = 0
}

// applyProcLocked triggers Joker passive (8% MaxHP heal + 8% remaining CD reduction, 250ms ICD).
func (j *JokerBehavior) applyProcLocked(now int64) ActionResult {
	if now < j.passiveReadyAtMS {
		return ActionResult{}
	}
	j.passiveReadyAtMS = now + 250
	if j.eNextChargeMS > now {
		rem := j.eNextChargeMS - now
		j.eNextChargeMS = now + int64(math.Round(float64(rem)*0.92))
	}
	return ActionResult{
		HealSelfMaxPct: 0.08,
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 1, SkillID: jkSkillE, Factor: 0.92},
			{SlotNo: 2, SkillID: jkSkillSpace, Factor: 0.92},
			{SlotNo: 10, SkillID: jkSkillR, Factor: 0.92},
		},
	}
}

func (j *JokerBehavior) clearStealthLocked(actorID uint32, now int64) []BuffEvent {
	if j.stealthUntilMS <= now {
		return nil
	}
	j.stealthUntilMS = 0
	return []BuffEvent{{
		Remove:     true,
		TargetID:   actorID,
		TemplateID: jkBuffStealth,
	}}
}

func (j *JokerBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	j.mu.Lock()
	defer j.mu.Unlock()

	now := time.Now().UnixMilli()
	stealthRem := j.clearStealthLocked(ctx.ActorID, now)

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Buffs: stealthRem,
			Fires: []FireEvent{{
				Template:   jkBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E (451201): Jack-in-the-Box (max 3 charges, 8s recharge, 1s fuse -> 144px 3.54x + slow)
		if j.eCharges <= 0 {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		j.eCharges--
		if j.eNextChargeMS == 0 {
			j.eNextChargeMS = now + 8000
		}
		ep := j.epoch
		return ActionResult{
			Buffs: stealthRem,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    jkSkillE,
				CooldownMS: 1000,
			}},
			Skills: []SkillEvent{{
				Template: jkSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template:        jkSkillE,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					j.mu.Lock()
					defer j.mu.Unlock()
					if j.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   jkSkillE,
							StartX:     tx,
							StartY:     ty,
							DestX:      tx,
							DestY:      ty,
							Radius:     144,
							School:     "physical",
							DamageMult: 3.54,
							OnHitBuffs: []uint32{jkBuffESlow},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								j.mu.Lock()
								defer j.mu.Unlock()
								return j.applyProcLocked(time.Now().UnixMilli())
							},
						}},
					}
				},
			}},
		}

	case 2:
		// Space (451301): Ace Card (through walls, 4.12x physical + Soul Tear)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Buffs: stealthRem,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    jkSkillSpace,
				CooldownMS: 25000,
			}},
			Fires: []FireEvent{{
				Template:     jkSkillSpace,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        800,
				DamageMult:   4.12,
				School:       "physical",
				ThroughWalls: true,
			}},
		}

	case 10:
		// R (451401): Deceive Clone — blink <= 336px, stealth 2s, leave clone exploding after 2s
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		landX, landY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		startX, startY := ctx.PosX, ctx.PosY
		j.stealthUntilMS = now + 2000
		ep := j.epoch

		buffs := append(stealthRem, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: jkBuffStealth,
			Stacks:     1,
			DurationMS: 2000,
		})
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    jkSkillR,
				CooldownMS: 8000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    landX,
				DestY:    landY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: jkSkillR,
				TargetID: ctx.ActorID,
				StartX:   startX,
				StartY:   startY,
				DestX:    landX,
				DestY:    landY,
			}},
			Buffs: buffs,
			Objects: []ObjectEvent{{
				Template:        jkSkillR,
				PosX:            startX,
				PosY:            startY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          2000,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 2000,
				Run: func() ActionResult {
					j.mu.Lock()
					defer j.mu.Unlock()
					if j.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: jkSkillRExpl,
							TargetID: ctx.ActorID,
							StartX:   startX,
							StartY:   startY,
							DestX:    startX,
							DestY:    startY,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   jkSkillRExpl,
							StartX:     startX,
							StartY:     startY,
							DestX:      startX,
							DestY:      startY,
							Radius:     144,
							School:     "physical",
							DamageMult: 2.7,
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								j.mu.Lock()
								defer j.mu.Unlock()
								return j.applyProcLocked(time.Now().UnixMilli())
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (j *JokerBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != jkSkillSpace || targetID == 0 {
		return ActionResult{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()

	now := time.Now().UnixMilli()
	res := j.applyProcLocked(now)
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   targetID,
		TemplateID: jkBuffTearPre,
		Stacks:     1,
		DurationMS: 500,
	})
	ep := j.epoch

	// After 500ms windup, apply Soul Tear (451303, 3000ms) and periodic true damage ticks
	var tearTicks []DelayedAction
	for i := 1; i <= 12; i++ {
		tearTicks = append(tearTicks, DelayedAction{
			DelayMS: i * 250,
			Run: func() ActionResult {
				j.mu.Lock()
				defer j.mu.Unlock()
				if j.epoch != ep {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "target",
						Template:   jkSkillSpace,
						TargetID:   targetID,
						School:     "true",
						DamageMult: 0.36,
						OnAreaHit: func(hitCount int) ActionResult {
							if hitCount <= 0 {
								return ActionResult{}
							}
							j.mu.Lock()
							defer j.mu.Unlock()
							return j.applyProcLocked(time.Now().UnixMilli())
						},
					}},
				}
			},
		})
	}

	res.Delayed = append(res.Delayed, DelayedAction{
		DelayMS: 500,
		Run: func() ActionResult {
			j.mu.Lock()
			defer j.mu.Unlock()
			if j.epoch != ep {
				return ActionResult{}
			}
			return ActionResult{
				Buffs: []BuffEvent{{
					TargetID:   targetID,
					TemplateID: jkBuffTear,
					Stacks:     1,
					DurationMS: 3000,
				}},
				Delayed: tearTicks,
			}
		},
	})
	return res
}

func (j *JokerBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	j.mu.Lock()
	defer j.mu.Unlock()

	var res ActionResult
	if !j.spawnBuffSent {
		j.spawnBuffSent = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: jkPassiveID, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: jkPassiveMark, Stacks: 1, DurationMS: 0},
		)
	}
	for j.eNextChargeMS != 0 && nowMs >= j.eNextChargeMS {
		if j.eCharges < 3 {
			j.eCharges++
		}
		if j.eCharges < 3 {
			j.eNextChargeMS += 8000
		} else {
			j.eNextChargeMS = 0
		}
	}
	return res
}
