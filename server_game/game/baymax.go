package game

import (
	"math"
	"sync"
	"time"
)

const (
	bmTankID uint32 = 10000073

	bmBasicAttack uint32 = 347100
	bmPassiveID   uint32 = 347101
	bmBuffPassFX  uint32 = 347102
	bmBuffPassCD  uint32 = 347103
	bmBuffPassDR  uint32 = 347104

	bmSkillE      uint32 = 347201
	bmBuffESlow   uint32 = 347213
	bmBuffEMPRef  uint32 = 347214

	bmSkillSpace  uint32 = 347301
	bmBuffFly     uint32 = 347302
	bmBuffGuard   uint32 = 347303
	bmBuffFlyStun uint32 = 347312
	bmSkillForm   uint32 = 347321
	bmBuffSelfShd uint32 = 347321
	bmBuffAllyFX  uint32 = 347322
	bmBuffFormShd uint32 = 347324
	bmBuffFormSpd uint32 = 347325
	bmBuffFormBan uint32 = 347326
	bmBuffFormFX  uint32 = 347327
	bmBuffAllyShd uint32 = 347331

	bmSkillR      uint32 = 347401
	bmBuffRLink   uint32 = 347401
	bmBuffRSwap   uint32 = 347402
	bmSkillRBreak uint32 = 347421
)

func init() {
	RegisterTankBehavior(bmTankID, func() ActorBehavior {
		return &BaymaxBehavior{}
	})
}

// BaymaxBehavior implements Baymax (10000073) matching baymax_actions.py.
type BaymaxBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch            uint64
	spawnBuffSent    bool
	eCharges         int
	eNextChargeMS    int64
	passiveReadyAtMS int64
	readyUntilMS     int64
	linkTargetID     uint32
	linkNextTickMS   int64
	formActive       bool
	formUntilMS      int64
	formNextPulseMS  int64
}

func (b *BaymaxBehavior) OnSpawn(ctx *ActorContext) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.epoch++
	b.spawnBuffSent = false
	b.eCharges = 3
	b.eNextChargeMS = 0
	b.passiveReadyAtMS = 0
	b.readyUntilMS = 0
	b.linkTargetID = 0
	b.linkNextTickMS = 0
	b.formActive = false
	b.formUntilMS = 0
	b.formNextPulseMS = 0
}

func (b *BaymaxBehavior) endLinkLocked(actorID uint32) ActionResult {
	targetID := b.linkTargetID
	b.linkTargetID = 0
	b.linkNextTickMS = 0
	if targetID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Buffs: []BuffEvent{
			{Remove: true, TargetID: actorID, TemplateID: bmBuffRSwap},
			{Remove: true, TargetID: targetID, TemplateID: bmBuffRLink},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:  10,
			SkillID: bmSkillR,
		}},
	}
}

func (b *BaymaxBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now().UnixMilli()
	if b.readyUntilMS > now {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   bmBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E (347201): 3 charges, 6s recharge, 500ms flight -> 120px 2.0x + push 120px + slow + 25 MP on hit
		if b.eCharges <= 0 {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		b.eCharges--
		if b.eNextChargeMS == 0 {
			b.eNextChargeMS = now + 6000
		}
		ep := b.epoch
		pushX, pushY := Aimed(tx, ty, tx+120, ty, 120, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    bmSkillE,
				CooldownMS: 1250,
			}},
			Skills: []SkillEvent{{
				Template: bmSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 500,
				Run: func() ActionResult {
					b.mu.Lock()
					defer b.mu.Unlock()
					if b.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template: bmSkillE,
							PosX:     tx,
							PosY:     ty,
							Camp:     ctx.Camp,
							OwnerID:  ctx.ActorID,
							LifeMS:   100,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:        "circle",
							Template:     bmSkillE,
							StartX:       tx,
							StartY:       ty,
							DestX:        tx,
							DestY:        ty,
							Radius:       120,
							School:       "physical",
							DamageMult:   2.0,
							PushTargets:  true,
							PushDestX:    pushX,
							PushDestY:    pushY,
							PushSpeed:    360,
							PushMoveType: 1,
							OnHitBuffs:   []uint32{bmBuffESlow},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								return ActionResult{
									MPGain: 25,
									Buffs: []BuffEvent{{
										TargetID:   ctx.ActorID,
										TemplateID: bmBuffEMPRef,
										Stacks:     1,
										DurationMS: 1000,
									}},
								}
							},
						}},
					}
				},
			}},
		}

	case 2:
		// Space (347301): 500ms windup -> dash to ally -> 50% MaxHP shield + push + 10s form
		if targetID == 0 || targetID == ctx.ActorID {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 1200, false)
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		flyDurMS := int(math.Round(dist * 1000.0 / 720.0))
		if flyDurMS < 40 {
			flyDurMS = 40
		}
		b.readyUntilMS = now + 500
		ep := b.epoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    bmSkillSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: bmSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Buffs: []BuffEvent{{
				TargetID:   targetID,
				TemplateID: bmBuffGuard,
				Stacks:     1,
				DurationMS: 5000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 500,
				Run: func() ActionResult {
					b.mu.Lock()
					defer b.mu.Unlock()
					if b.epoch != ep {
						return ActionResult{}
					}
					b.readyUntilMS = 0
					return ActionResult{
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    tx,
							DestY:    ty,
							Speed:    720,
							MoveType: 3,
						}},
						Skills: []SkillEvent{{
							Template: bmSkillSpace,
							TargetID: targetID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    tx,
							DestY:    ty,
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: bmBuffFly,
							Stacks:     1,
							DurationMS: uint32(flyDurMS),
						}},
						AreaHits: []AreaHitEvent{{
							Shape:      "rect",
							Template:   bmSkillSpace,
							StartX:     ctx.PosX,
							StartY:     ctx.PosY,
							DestX:      tx,
							DestY:      ty,
							Radius:     dist,
							HalfWidth:  48,
							School:     "physical",
							DamageMult: 2.66,
							OnHitBuffs: []uint32{bmBuffFlyStun},
						}},
						Delayed: []DelayedAction{{
							DelayMS: flyDurMS,
							Run: func() ActionResult {
								b.mu.Lock()
								defer b.mu.Unlock()
								if b.epoch != ep {
									return ActionResult{}
								}
								nowArrive := time.Now().UnixMilli()
								b.formActive = true
								b.formUntilMS = nowArrive + 10000
								b.formNextPulseMS = nowArrive + 500
								px, py := Aimed(tx, ty, tx+240, ty, 240, true)
								return ActionResult{
									Shields: []ShieldEvent{
										{TargetID: ctx.ActorID, MaxHPPct: 0.50},
										{TargetID: targetID, MaxHPPct: 0.50},
									},
									AreaHits: []AreaHitEvent{{
										Shape:        "circle",
										Template:     bmSkillSpace,
										StartX:       tx,
										StartY:       ty,
										DestX:        tx,
										DestY:        ty,
										Radius:       216,
										School:       "physical",
										DamageMult:   0,
										PushTargets:  true,
										PushDestX:    px,
										PushDestY:    py,
										PushSpeed:    480,
										PushMoveType: 1,
									}},
									Buffs: []BuffEvent{
										{Remove: true, TargetID: targetID, TemplateID: bmBuffGuard},
										{Remove: true, TargetID: ctx.ActorID, TemplateID: bmBuffFly},
										{TargetID: ctx.ActorID, TemplateID: bmBuffSelfShd, Stacks: 1, DurationMS: 5000},
										{TargetID: targetID, TemplateID: bmBuffAllyShd, Stacks: 1, DurationMS: 5000},
										{TargetID: targetID, TemplateID: bmBuffAllyFX, Stacks: 1, DurationMS: 1000},
										{TargetID: ctx.ActorID, TemplateID: bmBuffFormShd, Stacks: 1, DurationMS: 10000},
										{TargetID: ctx.ActorID, TemplateID: bmBuffFormSpd, Stacks: 1, DurationMS: 10000},
										{TargetID: ctx.ActorID, TemplateID: bmBuffFormBan, Stacks: 1, DurationMS: 10000},
										{TargetID: ctx.ActorID, TemplateID: bmBuffFormFX, Stacks: 1, DurationMS: 1000},
									},
								}
							},
						}},
					}
				},
			}},
		}

	case 10:
		// R (347401 <-> 347421): Healing tether
		if b.linkTargetID != 0 {
			return b.endLinkLocked(ctx.ActorID)
		}
		if targetID == 0 || targetID == ctx.ActorID {
			return ActionResult{}
		}
		b.linkTargetID = targetID
		b.linkNextTickMS = now + 1000
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    bmSkillR,
				CooldownMS: 1000,
			}},
			Skills: []SkillEvent{{
				Template: bmSkillR,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: bmBuffRLink, Stacks: 1, DurationMS: 0},
				{TargetID: ctx.ActorID, TemplateID: bmBuffRSwap, Stacks: 1, DurationMS: 0},
			},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  10,
				SkillID: bmSkillRBreak,
			}},
		}
	}
	return ActionResult{}
}

func (b *BaymaxBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now().UnixMilli()
	if damage <= 0 || now < b.passiveReadyAtMS {
		return ActionResult{}
	}
	b.passiveReadyAtMS = now + 30000
	// Heal 4.5 * Attack (~32% MaxHP at Lv1) + 50% damage reduction for 2s
	healPct := 0.32
	if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.Attack > 0 {
		healPct = (ctx.Config.Combat.Attack * 4.5) / float64(ctx.Config.HP)
	}
	return ActionResult{
		HealSelfMaxPct: healPct,
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: bmBuffPassCD, Stacks: 1, DurationMS: 30000},
			{TargetID: ctx.ActorID, TemplateID: bmBuffPassFX, Stacks: 1, DurationMS: 500},
			{TargetID: ctx.ActorID, TemplateID: bmBuffPassDR, Stacks: 1, DurationMS: 2000},
		},
	}
}

func (b *BaymaxBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	b.mu.Lock()
	defer b.mu.Unlock()

	var res ActionResult
	if !b.spawnBuffSent {
		b.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bmPassiveID,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	for b.eNextChargeMS != 0 && nowMs >= b.eNextChargeMS {
		if b.eCharges < 3 {
			b.eCharges++
		}
		if b.eCharges < 3 {
			b.eNextChargeMS += 6000
		} else {
			b.eNextChargeMS = 0
		}
	}
	if b.linkTargetID != 0 && nowMs >= b.linkNextTickMS {
		b.linkNextTickMS += 1000
		healPct := 0.07
		if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.Attack > 0 {
			healPct = ctx.Config.Combat.Attack / float64(ctx.Config.HP)
		}
		res.HealSelfMaxPct = healPct
	}
	if b.formActive {
		if nowMs >= b.formUntilMS {
			b.formActive = false
		} else if nowMs >= b.formNextPulseMS {
			b.formNextPulseMS += 500
			res.Skills = append(res.Skills, SkillEvent{
				Template: bmSkillForm,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   bmSkillForm,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     144,
				School:     "physical",
				DamageMult: 0.5,
			})
		}
	}
	return res
}
