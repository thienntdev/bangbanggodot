package game

import (
	"math"
	"sync"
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
	mu            sync.Mutex
	epoch         uint64
	eCharges      int   // 0-2 charges for E
	rCharges      int   // 0-2 charges for R
	eNextRecharge int64 // when next E charge restores
	rNextRecharge int64 // when next R charge restores
	lockedUntil   int64
	channelActive bool
	channelUntil  int64
	channelDestX  int16 // R channel aim (can be re-aimed by human player)
	channelDestY  int16
	rageStacks    int
	rageExpireAt  int64
	rageDamage    float64 // cumulative HP loss since last charge acceleration
	spawnBuffed   bool
}

func (zy *ZhaoYunBehavior) OnSpawn(ctx *ActorContext) {
	zy.mu.Lock()
	defer zy.mu.Unlock()
	zy.epoch++
	zy.eCharges = 2
	zy.rCharges = 2
	zy.eNextRecharge = 0
	zy.rNextRecharge = 0
	zy.lockedUntil = 0
	zy.channelActive = false
	zy.channelUntil = 0
	zy.rageStacks = 0
	zy.rageExpireAt = 0
	zy.rageDamage = 0
	zy.spawnBuffed = false
}

func (zy *ZhaoYunBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	zy.mu.Lock()
	zy.spawnBuffed = true
	zy.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 342101, InstID: 342101, Stacks: 1, DurationMS: 0},
		},
	}
}

func (zy *ZhaoYunBehavior) activeRageStacksLocked(now int64) int {
	if zy.rageStacks > 0 && now >= zy.rageExpireAt {
		zy.rageStacks = 0
	}
	return zy.rageStacks
}

// UpdateChannelAim updates Zhao Yun's R channel aim mid-cast if currently channeling.
func (zy *ZhaoYunBehavior) UpdateChannelAim(destX, destY int16) bool {
	zy.mu.Lock()
	defer zy.mu.Unlock()
	if !zy.channelActive || time.Now().UnixMilli() >= zy.channelUntil {
		return false
	}
	zy.channelDestX = destX
	zy.channelDestY = destY
	return true
}

func (zy *ZhaoYunBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	zy.mu.Lock()
	defer zy.mu.Unlock()

	now := time.Now().UnixMilli()
	if now < zy.lockedUntil {
		if zy.channelActive && now < zy.channelUntil && (destX != ctx.PosX || destY != ctx.PosY) {
			zy.channelDestX = destX
			zy.channelDestY = destY
		}
		return ActionResult{} // locked during E dash or R channel
	}
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	epoch := zy.epoch
	stacks := zy.activeRageStacksLocked(now)

	switch slotNo {
	case 0:
		// Basic attack: 342100 melee projectile, physical, 336 range
		// Python: self.shoot(342100, start, dest, now, power, school='physical', basic=True)
		res := zy.DefaultBehavior.OnUseSkill(ctx, 0, targetID, destX, destY)
		ls := 0.25 + 0.15*float64(stacks)
		for i := range res.Fires {
			res.Fires[i].School = "physical"
			res.Fires[i].Basic = true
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
		ls := 0.50 + 0.15*float64(stacks)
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
				{SlotNo: 1, SkillID: 342201, CooldownMS: 1500, HasCount: true, Count: int8(zy.eCharges), NextChargeMS: uint64(zy.eNextRecharge)},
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
							zy.mu.Lock()
							valid := zy.epoch == epoch
							zy.mu.Unlock()
							if !valid {
								return ActionResult{}
							}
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
										OnAreaHit: func(hitCount int) ActionResult {
											if hitCount <= 0 {
												return ActionResult{}
											}
											buffs := make([]BuffEvent, 0, hitCount)
											for i := 0; i < hitCount; i++ {
												buffs = append(buffs, BuffEvent{
													TargetID: actorID, TemplateID: 342207, InstID: 342207, Stacks: 0, DurationMS: 3000,
												})
											}
											return ActionResult{Buffs: buffs}
										},
									},
								},
							}
						},
					})
				}
				actions = append(actions, DelayedAction{
					DelayMS: int(dashDuration),
					Run: func() ActionResult {
						zy.mu.Lock()
						valid := zy.epoch == epoch
						zy.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Buffs: []BuffEvent{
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
		// Space (342301 — Thương Xuất Như Long, theo garage.json + EffectTemplate 342301..342313):
		//   +0ms: tụ lực 100ms (Ready: 1, đứng yên)
		//   +100ms (Ready: 0): Triệu Vân lướt xuyên tường 480px (speed 960), gây 2.57x ST Vật Lý + làm chậm 50% trên rect 480x192
		//   +1100ms: kéo địch trong rect 480x192 về đường thẳng/tâm, gây 2.93x ST Vật Lý + định thân 342304 (1s)
		startX, startY := ctx.PosX, ctx.PosY
		fieldDestX, fieldDestY := Aimed(startX, startY, destX, destY, 480, true)
		dashX, dashY := ClearTankLanding(ctx.Walls, startX, startY, fieldDestX, fieldDestY, ctx.Bounds)
		centerX := (startX + fieldDestX) / 2
		centerY := (startY + fieldDestY) / 2
		ls := 0.50 + 0.15*float64(stacks)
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
					// +100ms: Triệu Vân lướt xuyên tường tới vị trí Thần Long xuất hiện + 2.57x ST Vật Lý + slow 50%
					DelayMS: 100,
					Run: func() ActionResult {
						zy.mu.Lock()
						valid := zy.epoch == epoch
						zy.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Moves: []MoveEvent{
								{DestX: dashX, DestY: dashY, Speed: 960, MoveType: 3},
							},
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
							AreaHits: []AreaHitEvent{
								{
									Shape:      "rect",
									Template:   342303,
									StartX:     startX,
									StartY:     startY,
									DestX:      fieldDestX,
									DestY:      fieldDestY,
									Radius:     480,
									HalfWidth:  96,
									School:     "physical",
									DamageMult: GetEffectAddVal(342303, 2.57),
									Lifesteal:  ls,
									OnHitBuffs: []uint32{342205},
								},
							},
						}
					},
				},
				{
					// +1100ms: kéo địch về đường thẳng/tâm + 2.93x ST Vật Lý + định thân 342304 (1s)
					DelayMS: 1100,
					Run: func() ActionResult {
						zy.mu.Lock()
						valid := zy.epoch == epoch
						zy.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{
								{
									Shape:        "rect",
									Template:     342311,
									StartX:       startX,
									StartY:       startY,
									DestX:        fieldDestX,
									DestY:        fieldDestY,
									Radius:       480,
									HalfWidth:    96,
									School:       "physical",
									DamageMult:   GetEffectAddVal(342311, 2.93),
									Lifesteal:    ls,
									OnHitBuffs:   []uint32{342304},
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
		zy.channelActive = true
		zy.channelUntil = now + 1000
		zy.channelDestX = destX
		zy.channelDestY = destY
		// Lifesteal for skill damage (50% + 15%/stack)
		ls := 0.50 + 0.15*float64(stacks)
		// Build 5 delayed stab events over 1s (200ms intervals)
		delayed := make([]DelayedAction, 0, 5)
		for i := 1; i <= 5; i++ {
			stabIndex := i
			delayed = append(delayed, DelayedAction{
				DelayMS: stabIndex * 200,
				Run: func() ActionResult {
					zy.mu.Lock()
					if zy.epoch != epoch {
						zy.mu.Unlock()
						return ActionResult{}
					}
					sDestX, sDestY := zy.channelDestX, zy.channelDestY
					if stabIndex == 5 {
						zy.channelActive = false
					}
					zy.mu.Unlock()

					var res ActionResult
					if stabIndex > 1 {
						res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: actorID, SkillID: 342401})
					}
					res.Skills = []SkillEvent{
						{
							Template: 342401,
							StartX:   startX,
							StartY:   startY,
							DestX:    sDestX,
							DestY:    sDestY,
						},
					}
					_ = stabMultMarked
					res.AreaHits = []AreaHitEvent{
						{
							Shape:         "cone",
							Template:      342401,
							StartX:        startX,
							StartY:        startY,
							DestX:         sDestX,
							DestY:         sDestY,
							Radius:        240,
							AngleDeg:      90,
							School:        "physical",
							DamageMult:    stabMult,
							Lifesteal:     ls,
							MarkBuff:      342208,
							MarkBonusMult: 1.25,
						},
					}
					// On last stab, remove channel buffs and schedule 200ms visual end (1583)
					// Python: self._queue(now+200, 'zhao_visual_end', cast)
					if stabIndex == 5 {
						res.Buffs = []BuffEvent{
							{Remove: true, TargetID: actorID, InstID: 342402},
							{Remove: true, TargetID: actorID, InstID: 342403},
							{Remove: true, TargetID: actorID, InstID: 50353},
						}
						res.Delayed = []DelayedAction{
							{
								DelayMS: 200,
								Run: func() ActionResult {
									zy.mu.Lock()
									stale := zy.epoch != epoch
									zy.mu.Unlock()
									if stale {
										return ActionResult{}
									}
									return ActionResult{
										SkillStops: []SkillStopEvent{
											{CasterID: actorID, SkillID: 342401},
										},
									}
								},
							},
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
			Buffs: []BuffEvent{
				{TargetID: actorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: 1000},
				{TargetID: actorID, TemplateID: 342402, InstID: 342402, Stacks: 1, DurationMS: 1000},
				{TargetID: actorID, TemplateID: 342403, InstID: 342403, Stacks: 1, DurationMS: 1000},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: 342401, CooldownMS: 1500, HasCount: true, Count: int8(zy.rCharges), NextChargeMS: uint64(zy.rNextRecharge)},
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
	zy.mu.Lock()
	defer zy.mu.Unlock()

	if damage <= 0 {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	stacks := zy.activeRageStacksLocked(now) + 1
	if stacks > 10 {
		stacks = 10
	}
	zy.rageStacks = stacks
	zy.rageExpireAt = now + 3000

	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 342102, InstID: 342102, Stacks: uint8(zy.rageStacks), DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: 342103, InstID: 342103, Stacks: uint8(zy.rageStacks), DurationMS: 3000},
		},
	}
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
				reduction := int64(500 * count)
				if zy.eNextRecharge > 0 {
					zy.eNextRecharge -= reduction
					if zy.eNextRecharge < now {
						zy.eNextRecharge = now
					}
					res.Cooldowns = append(res.Cooldowns, CooldownEvent{
						SlotNo: 1, SkillID: 342201, CooldownMS: 0, HasCount: true, Count: int8(zy.eCharges), NextChargeMS: uint64(zy.eNextRecharge),
					})
				}
				if zy.rNextRecharge > 0 {
					zy.rNextRecharge -= reduction
					if zy.rNextRecharge < now {
						zy.rNextRecharge = now
					}
					res.Cooldowns = append(res.Cooldowns, CooldownEvent{
						SlotNo: 10, SkillID: 342401, CooldownMS: 0, HasCount: true, Count: int8(zy.rCharges), NextChargeMS: uint64(zy.rNextRecharge),
					})
				}
			}
		}
	}
	return res
}

// OnTick recharges E and R charges over time.
// Python: update() → while next_charge <= now: count++, next_charge += 8000 or 0
func (zy *ZhaoYunBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	zy.mu.Lock()
	defer zy.mu.Unlock()

	var res ActionResult
	if !zy.spawnBuffed {
		zy.spawnBuffed = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: 342101, InstID: 342101, Stacks: 1, DurationMS: 0,
		})
	}
	// Recharge E
	eChanged := false
	for zy.eNextRecharge > 0 && nowMs >= zy.eNextRecharge {
		eChanged = true
		zy.eCharges++
		if zy.eCharges >= 2 {
			zy.eCharges = 2
			zy.eNextRecharge = 0
		} else {
			zy.eNextRecharge += 8000
		}
	}
	if eChanged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo: 1, SkillID: 342201, CooldownMS: 0, HasCount: true, Count: int8(zy.eCharges), NextChargeMS: uint64(zy.eNextRecharge),
		})
	}
	// Recharge R
	rChanged := false
	for zy.rNextRecharge > 0 && nowMs >= zy.rNextRecharge {
		rChanged = true
		zy.rCharges++
		if zy.rCharges >= 2 {
			zy.rCharges = 2
			zy.rNextRecharge = 0
		} else {
			zy.rNextRecharge += 8000
		}
	}
	if rChanged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo: 10, SkillID: 342401, CooldownMS: 0, HasCount: true, Count: int8(zy.rCharges), NextChargeMS: uint64(zy.rNextRecharge),
		})
	}
	return res
}
