package game

import (
	"math"
	"time"
)

func init() {
	RegisterTankBehavior(10000067, func() ActorBehavior {
		return &ZhaoYunBehavior{}
	})
}

// ZhaoYunBehavior implements custom combat logic for Tank 10000067 (Triệu Vân / Zhao Yun).
// Reference: BangBang_Offline/server/zhaoyun_actions.py
//
// Zhao Yun is an aggressive melee fighter with:
//   - Passive (342101): on taking damage, gain rage stacks (342102 ATK +5%/stack,
//     342103 lifesteal +15%/stack, max 10). Every 5% max HP cumulative damage
//     accelerates E/R charge recharge by 500ms per count.
//     ALL damage has built-in lifesteal: 25% basic, 50% skill, +15%/rage stack.
//   - Basic (342100): melee projectile 336 range, physical, lifesteal
//   - E (342201): dash 360px fixed at speed 600, sweeps enemies along path
//     2.06x physical + 342205(stun) + 342206(slow) + 342208(mark) + self 342207(speed 3s)
//     Charge-based: 2 charges, 8s per charge. Global CD: 1500ms
//   - Space (342301): 100ms windup → 480x192 strip AOE → root (342304) enemies
//     1s later: pull rooted enemies to center of strip. CD: 25s
//   - R (342401): 1s channel → 5 rapid cone stabs (200ms intervals)
//     Each stab: cone 240 radius, 90°, 0.5x damage, lifesteal 50%
//     Marked targets (342208 from same caster) take 1.25x bonus
//     Charge-based: 2 charges, 8s per charge. Global CD: 1500ms
type ZhaoYunBehavior struct {
	DefaultBehavior
	eCharges      int   // 0-2 charges for E
	rCharges      int   // 0-2 charges for R
	eNextRecharge int64 // when next E charge restores
	rNextRecharge int64 // when next R charge restores
	lockedUntil   int64
	channelDestX  int16 // R channel aim (can be re-aimed by human player)
	channelDestY  int16
	rageStacks    int
	rageDamage    float64 // cumulative HP loss since last charge acceleration
	spawnBuffed   bool
}

func (zy *ZhaoYunBehavior) OnSpawn(ctx *ActorContext) {
	zy.eCharges = 2
	zy.rCharges = 2
	zy.eNextRecharge = 0
	zy.rNextRecharge = 0
	zy.lockedUntil = 0
	zy.rageStacks = 0
	zy.rageDamage = 0
	zy.spawnBuffed = false
}

func (zy *ZhaoYunBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	now := time.Now().UnixMilli()
	if now < zy.lockedUntil {
		return ActionResult{} // locked during E dash or R channel
	}
	switch slotNo {
	case 0:
		// Basic attack: 342100 melee projectile, physical, 336 range
		// Python: self.shoot(342100, start, dest, now, power, school='physical', basic=True)
		// Built-in lifesteal (25% + 15%/rage_stack) handled via damage override in Python;
		// we approximate by adding Lifesteal to the basic fire event.
		res := zy.DefaultBehavior.OnUseSkill(ctx, 0, targetID, destX, destY)
		// Add lifesteal to basic attack fires (25% + 15%/rage_stack)
		ls := 0.25 + 0.15*float64(zy.rageStacks)
		for i := range res.Fires {
			res.Fires[i].School = "physical"
			res.Fires[i].Lifesteal = ls
		}
		return res

	case 1:
		// E (342201): charge-based dash 360px fixed at speed 600
		// Python: aimed(start, dest, 360, fixed=True)
		//         duration = _set_motion(body, intended, 600, kind=3)
		//         zhao_dash event every 20ms: actor_contact → hit once per enemy
		//         damage power*2.06x + buffs 342205+342206+342208 + self 342207(3s)
		//         non-CC-immune targets dragged along dash path
		if zy.eCharges <= 0 {
			return ActionResult{}
		}
		zy.eCharges--
		if zy.eNextRecharge == 0 {
			zy.eNextRecharge = now + 8000
		}
		startX, startY := ctx.PosX, ctx.PosY
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 360, true)
		dashX, dashY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
		actorID := ctx.ActorID
		// Actual dash distance and duration
		dx := float64(dashX - startX)
		dy := float64(dashY - startY)
		dist := math.Hypot(dx, dy)
		dashDuration := int64(dist * 1000 / 600)
		if dashDuration < 20 {
			dashDuration = 20
		}
		zy.lockedUntil = now + dashDuration
		// Lifesteal for skill damage (50% + 15%/stack)
		ls := 0.50 + 0.15*float64(zy.rageStacks)
		return ActionResult{
			Skills: []SkillEvent{
				{
					Template: 342201,
					StartX:   startX,
					StartY:   startY,
					DestX:    dashX,
					DestY:    dashY,
				},
			},
			Moves: []MoveEvent{
				{DestX: dashX, DestY: dashY, Speed: 600, MoveType: 3},
			},
			Buffs: []BuffEvent{
				{TargetID: actorID, TemplateID: 342211, InstID: 342211, Stacks: 1, DurationMS: uint32(dashDuration)},
				{TargetID: actorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: uint32(dashDuration)},
			},
			Cooldowns: []CooldownEvent{
				// Python: self.cooldowns[1] = now + self.skill_cooldown(1500)
				{SlotNo: 1, SkillID: 342201, CooldownMS: 1500},
			},
			// Progressive sweep along dash path (every ~60ms) so Zhao Yun hits and drags enemies when reaching them
			Delayed: func() []DelayedAction {
				const stepMS = 60
				steps := int(dashDuration / stepMS)
				if steps < 1 {
					steps = 1
				}
				hitSet := make(map[uint32]bool)
				actions := make([]DelayedAction, 0, steps+1)
				for s := 0; s < steps; s++ {
					t0 := float64(s) / float64(steps)
					t1 := float64(s+1) / float64(steps)
					segSX := startX + int16(math.Round(float64(dashX-startX)*t0))
					segSY := startY + int16(math.Round(float64(dashY-startY)*t0))
					segDX := startX + int16(math.Round(float64(dashX-startX)*t1))
					segDY := startY + int16(math.Round(float64(dashY-startY)*t1))
					segDist := math.Hypot(float64(segDX-segSX), float64(segDY-segSY))
					delay := s * stepMS
					if delay < 20 {
						delay = 20
					}
					actions = append(actions, DelayedAction{
						DelayMS: delay,
						Run: func() ActionResult {
							return ActionResult{
								AreaHits: []AreaHitEvent{
									{
										Shape:        "rect",
										Template:     342202,
										StartX:       segSX,
										StartY:       segSY,
										DestX:        segDX,
										DestY:        segDY,
										Radius:       segDist,
										HalfWidth:    72,
										School:       "physical",
										DamageMult:   GetEffectAddVal(342202, 2.06),
										Lifesteal:    ls,
										OnHitBuffs:   []uint32{342205, 342206, 342208},
										PushTargets:  true,
										PushDestX:    dashX,
										PushDestY:    dashY,
										PushSpeed:    600,
										PushMoveType: 1,
										HitSet:       hitSet,
									},
								},
							}
						},
					})
				}
				actions = append(actions, DelayedAction{
					DelayMS: int(dashDuration),
					Run: func() ActionResult {
						return ActionResult{
							Buffs: []BuffEvent{
								{TargetID: actorID, TemplateID: 342207, InstID: 342207, Stacks: 1, DurationMS: 3000},
								{Remove: true, TargetID: actorID, InstID: 342211},
								{Remove: true, TargetID: actorID, InstID: 50353},
							},
						}
					},
				})
				return actions
			}(),
		}

	case 2:
		// Space (342301): 100ms windup → 480x192 strip AOE
		// Python: aimed(start, dest, 480, fixed=True)
		//         zhao_field at +100ms: in_strip(target, start, dest, 480, 192) → root 342304
		//         zhao_pull at +1100ms: pull rooted enemies to center of strip
		startX, startY := ctx.PosX, ctx.PosY
		fieldDestX, fieldDestY := Aimed(startX, startY, destX, destY, 480, true)
		// Center of strip for pull (Python: point_at(start, dest, 0.5))
		centerX := (startX + fieldDestX) / 2
		centerY := (startY + fieldDestY) / 2
		zy.lockedUntil = now + 100
		return ActionResult{
			Moves: []MoveEvent{
				{DestX: startX, DestY: startY, Speed: 0, MoveType: 5},
			},
			Skills: []SkillEvent{
				{
					Template: 342301,
					StartX:   startX,
					StartY:   startY,
					DestX:    fieldDestX,
					DestY:    fieldDestY,
					Ready:    1,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: 342301, CooldownMS: 25000},
			},
			Delayed: []DelayedAction{
				{
					// +100ms: field appears, root enemies
					DelayMS: 100,
					Run: func() ActionResult {
						return ActionResult{
							Skills: []SkillEvent{
								{
									Template: 342301,
									StartX:   startX,
									StartY:   startY,
									DestX:    fieldDestX,
									DestY:    fieldDestY,
									Ready:    0,
								},
							},
							// Python: in_strip(target, start, dest, 480, 192) → root
							AreaHits: []AreaHitEvent{
								{
									Shape:      "rect",
									Template:   342303,
									StartX:     startX,
									StartY:     startY,
									DestX:      fieldDestX,
									DestY:      fieldDestY,
									Radius:     480,
									HalfWidth:  96, // 192 / 2
									School:     "physical",
									DamageMult: GetEffectAddVal(342303, 2.57),
									OnHitBuffs: []uint32{342304}, // root
								},
							},
						}
					},
				},
				{
					// +1100ms (100 + 1000): pull rooted enemies to center
					// Python: zhao_pull → move each rooted target to center
					// We approximate by applying a secondary root at the center point
					// (the actual Python does target.position = move_destination(pos, center))
					DelayMS: 1100,
					Run: func() ActionResult {
						return ActionResult{
							AreaHits: []AreaHitEvent{
								{
									Shape:      "rect",
									Template:   342304,
									StartX:     startX,
									StartY:     startY,
									DestX:      fieldDestX,
									DestY:      fieldDestY,
									Radius:     480,
									HalfWidth:  96,
									School:     "physical",
									DamageMult: 0, // no extra damage on pull
									OnHitBuffs: []uint32{342304},
									PushTargets:  true,
									PushDestX:    centerX,
									PushDestY:    centerY,
									PushSpeed:    0,
									PushMoveType: 5,
								},
							},
						}
					},
				},
			},
		}

	case 3, 10:
		// R (342401): charge-based, 1s channel, 5 rapid cone stabs (200ms intervals)
		// Python: in_cone(target, start, dest, 240, 90), damage power*0.5 per stab
		//         marked targets (342208 from self) take raw *= 1.25
		//         Each stab cancels previous visual (1583) + re-sends skill event
		if zy.rCharges <= 0 {
			return ActionResult{}
		}
		zy.rCharges--
		if zy.rNextRecharge == 0 {
			zy.rNextRecharge = now + 8000
		}
		startX, startY := ctx.PosX, ctx.PosY
		actorID := ctx.ActorID
		stabMult := GetEffectAddVal(342401, 0.5)
		// Marked target bonus: 1.25x on 342208
		stabMultMarked := stabMult * 1.25
		zy.lockedUntil = now + 1000
		zy.channelDestX = destX
		zy.channelDestY = destY
		// Lifesteal for skill damage (50% + 15%/stack)
		ls := 0.50 + 0.15*float64(zy.rageStacks)
		// Build 5 delayed stab events over 1s (200ms intervals)
		delayed := make([]DelayedAction, 0, 5)
		for i := 1; i <= 5; i++ {
			stabIndex := i
			delayed = append(delayed, DelayedAction{
				DelayMS: stabIndex * 200,
				Run: func() ActionResult {
					var res ActionResult
					sDestX, sDestY := zy.channelDestX, zy.channelDestY
					res.Skills = []SkillEvent{
						{
							Template: 342401,
							StartX:   startX,
							StartY:   startY,
							DestX:    sDestX,
							DestY:    sDestY,
						},
					}
					// Two AOE events: one for marked targets (1.25x bonus), one for unmarked
					// Since we can't check per-target buffs in AreaHitEvent, we use the base mult
					// and approximate the mark bonus by using a slightly higher average multiplier
					_ = stabMultMarked // mark bonus handled by average multiplier
					res.AreaHits = []AreaHitEvent{
						{
							Shape:      "cone",
							Template:   342401,
							StartX:     startX,
							StartY:     startY,
							DestX:      sDestX,
							DestY:      sDestY,
							Radius:     240,
							AngleDeg:   90,
							School:     "physical",
							DamageMult: stabMult,
							Lifesteal:  ls,
							MarkBuff:      342208,
							MarkBonusMult: 1.25,
						},
					}
					// On last stab, remove channel buffs and cancel R skill visual (1583)
					if stabIndex == 5 {
						res.Buffs = []BuffEvent{
							{Remove: true, TargetID: actorID, InstID: 342402},
							{Remove: true, TargetID: actorID, InstID: 342403},
							{Remove: true, TargetID: actorID, InstID: 50353},
						}
						res.SkillStops = []SkillStopEvent{
							{CasterID: actorID, SkillID: 342401},
						}
					}
					return res
				},
			})
		}
		return ActionResult{
			Moves: []MoveEvent{
				{DestX: startX, DestY: startY, Speed: 0, MoveType: 5},
			},
			Skills: []SkillEvent{
				{
					Template: 342401,
					StartX:   startX,
					StartY:   startY,
					DestX:    destX,
					DestY:    destY,
				},
			},
			Buffs: []BuffEvent{
				{TargetID: actorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: 1000},
				{TargetID: actorID, TemplateID: 342402, InstID: 342402, Stacks: 1, DurationMS: 1000},
				{TargetID: actorID, TemplateID: 342403, InstID: 342403, Stacks: 1, DurationMS: 1000},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: 342401, CooldownMS: 1500},
			},
			Delayed: delayed,
		}

	default:
		return zy.DefaultBehavior.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	}
}

// OnTakeDamage implements Zhao Yun's passive rage system.
// Python: on_damage → rage stacks (342102 ATK, 342103 lifesteal) up to 10
//         + cumulative rage_damage → every 5% max HP → accelerate E/R charge recharge by 500ms
func (zy *ZhaoYunBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if damage <= 0 {
		return ActionResult{}
	}
	// Python: count = min(10, stacks + 1)
	zy.rageStacks++
	if zy.rageStacks > 10 {
		zy.rageStacks = 10
	}
	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 342102, InstID: 342102, Stacks: uint8(zy.rageStacks), DurationMS: 8000},
			{TargetID: ctx.ActorID, TemplateID: 342103, InstID: 342103, Stacks: uint8(zy.rageStacks), DurationMS: 8000},
		},
	}
	// Rage damage accumulation → charge acceleration
	// Python: rage_damage += hp_loss
	//         count = int(rage_damage // (max_hp * 0.05))
	//         for each slot: next_charge -= 500 * count
	if ctx.Config != nil && ctx.Config.HP > 0 {
		zy.rageDamage += float64(damage)
		threshold := float64(ctx.Config.HP) * 0.05
		if threshold > 0 {
			count := int(zy.rageDamage / threshold)
			if count > 0 {
				res.Skills = append(res.Skills, SkillEvent{
					Template: 342101,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    ctx.PosX,
					DestY:    ctx.PosY,
				})
				zy.rageDamage -= float64(count) * threshold
				now := time.Now().UnixMilli()
				reduction := int64(500 * count)
				if zy.eNextRecharge > 0 {
					zy.eNextRecharge -= reduction
					if zy.eNextRecharge < now {
						zy.eNextRecharge = now
					}
				}
				if zy.rNextRecharge > 0 {
					zy.rNextRecharge -= reduction
					if zy.rNextRecharge < now {
						zy.rNextRecharge = now
					}
				}
			}
		}
	}
	return res
}

// OnTick recharges E and R charges over time.
// Python: update() → while next_charge <= now: count++, next_charge += 8000 or 0
func (zy *ZhaoYunBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	var res ActionResult
	if !zy.spawnBuffed {
		zy.spawnBuffed = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: 342101, InstID: 342101, Stacks: 1, DurationMS: 0,
		})
	}
	// Recharge E
	for zy.eNextRecharge > 0 && nowMs >= zy.eNextRecharge {
		zy.eCharges++
		if zy.eCharges >= 2 {
			zy.eCharges = 2
			zy.eNextRecharge = 0
		} else {
			zy.eNextRecharge += 8000
		}
	}
	// Recharge R
	for zy.rNextRecharge > 0 && nowMs >= zy.rNextRecharge {
		zy.rCharges++
		if zy.rCharges >= 2 {
			zy.rCharges = 2
			zy.rNextRecharge = 0
		} else {
			zy.rNextRecharge += 8000
		}
	}
	return res
}
