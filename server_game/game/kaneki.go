package game

import (
	"math"
	"sync"
	"time"
)

const (
	knTankID uint32 = 10000076

	knBasicAttack uint32 = 350100
	knPassiveID   uint32 = 350101
	knBuffHealMod uint32 = 350111
	knBuffSpeed   uint32 = 350112

	knSkillE      uint32 = 350201
	knBulletE     uint32 = 350211
	knBuffESlow   uint32 = 350215

	knSkillSpace   uint32 = 350301
	knBuffRegen    uint32 = 350301
	knBuffDmgCap   uint32 = 350302
	knBuffUnstop   uint32 = 350303

	knSkillR    uint32 = 350401
	knBuffRSlow uint32 = 350405
)

func init() {
	RegisterTankBehavior(knTankID, func() ActorBehavior {
		return &KanekiBehavior{}
	})
}

// KanekiBehavior implements Kaneki - Ghoul (10000076) matching kaneki_actions.py.
type KanekiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch            uint64
	initialized      bool
	spawnBuffSent    bool
	rCharges         int
	rNextChargeMS    int64
	rRechargeMS      int64
	passiveReadyAtMS int64
}

func (k *KanekiBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.epoch++
	k.spawnBuffSent = false
	if !k.initialized {
		k.initialized = true
		k.rCharges = 2
		k.rNextChargeMS = 0
		k.rRechargeMS = 10000
	}
	k.passiveReadyAtMS = 0
}

func (k *KanekiBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.spawnBuffSent = true
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: knPassiveID,
			Stacks:     1,
			DurationMS: 0,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       10,
			SkillID:      knSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(k.rCharges),
			NextChargeMS: uint64(k.rNextChargeMS),
		}},
	}
}

func (k *KanekiBehavior) applyProcLocked(actorID uint32, now int64) []BuffEvent {
	if now < k.passiveReadyAtMS {
		return nil
	}
	k.passiveReadyAtMS = now + 100
	return []BuffEvent{
		{TargetID: actorID, TemplateID: knBuffHealMod, Stacks: 0, DurationMS: 5000},
		{TargetID: actorID, TemplateID: knBuffSpeed, Stacks: 0, DurationMS: 5000},
	}
}

func kanekiPostCostHP(hp int32, keepRatio float64) (int32, bool) {
	if hp <= 0 {
		return hp, false
	}
	next := int32(math.Round(float64(hp) * keepRatio))
	if next < 1 {
		next = 1
	}
	if next > hp {
		next = hp
	}
	return next, next != hp
}

func (k *KanekiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	if ctx.SlotOnCD {
		return ActionResult{}
	}
	if slotNo != 2 && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	physAtk := ctx.PhysAttack
	if physAtk <= 0 && ctx.Config != nil {
		physAtk = ctx.Config.Combat.Attack
	}
	if physAtk <= 0 {
		physAtk = 225.0
	}
	maxHP := ctx.MaxHP
	if maxHP <= 0 && ctx.Config != nil {
		maxHP = ctx.Config.HP
	}

	switch slotNo {
	case 0:
		fireCD := uint32(600)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = uint32(ctx.FireIntervalMS)
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       knBasicAttack,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
			Fires: []FireEvent{{
				Template:   knBasicAttack,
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
		// E (350201 -> 350211): -15% current HP, through-walls projectile 1.47*Attack + 10% missing HP
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		postHP, changed := kanekiPostCostHP(ctx.HP, 0.85)
		missingHP := int32(0)
		if maxHP > postHP && postHP > 0 {
			missingHP = maxHP - postHP
		} else if maxHP > ctx.HP && ctx.HP == 0 {
			// Fallback when unit test omits ctx.HP
			missingHP = 0
		}
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    knSkillE,
				CooldownMS: 6000,
			}},
			Skills: []SkillEvent{{
				Template: knSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Fires: []FireEvent{{
				Template:     knBulletE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        800,
				HitRadius:    72,
				RawFixed:     true,
				RawOverride:  physAtk*1.47 + 0.10*float64(missingHP),
				DamageMult:   1.47,
				School:       "physical",
				ThroughWalls: true,
			}},
		}
		if changed {
			res.TargetSetHPs = []SetHPEvent{{TargetID: ctx.ActorID, HP: postHP}}
		}
		return res

	case 2:
		// Space (350301): Kagune Evolution (5% missing HP heal x 10 ticks + unstoppable + 5% cap, iUseInStun=1)
		ep := k.epoch
		var regens []DelayedAction
		for i := 1; i <= 10; i++ {
			regens = append(regens, DelayedAction{
				DelayMS: i * 500,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{HealSelfMissingPct: 0.05}
				},
			})
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    knSkillSpace,
				CooldownMS: 20000,
			}},
			Skills: []SkillEvent{{
				Template: knSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: knBuffRegen, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: knBuffDmgCap, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: knBuffUnstop, Stacks: 1, DurationMS: 5000},
			},
			Delayed: regens,
		}

	case 10:
		// R (350401): -20% current HP, max 2 charges (10s*CDR recharge, 5s exact cast CD), 408px 60deg cone 1.64x + 10% missing HP + heal 10%/hit + slow
		if k.rCharges <= 0 {
			return ActionResult{}
		}
		rechargeMS := int64(math.Round(10000.0 * (1.0 - ctx.CDRPct)))
		if rechargeMS < 1000 {
			rechargeMS = 1000
		}
		k.rRechargeMS = rechargeMS
		k.rCharges--
		if k.rNextChargeMS == 0 {
			k.rNextChargeMS = now + k.rRechargeMS
		}
		postHP, changed := kanekiPostCostHP(ctx.HP, 0.80)
		missingHP := int32(0)
		if maxHP > postHP && postHP > 0 {
			missingHP = maxHP - postHP
		}
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       knSkillR,
				CooldownMS:    5000,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(k.rCharges),
				NextChargeMS:  uint64(k.rNextChargeMS),
			}},
			Skills: []SkillEvent{{
				Template: knSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:                  "cone",
				Template:               knSkillR,
				StartX:                 ctx.PosX,
				StartY:                 ctx.PosY,
				DestX:                  destX,
				DestY:                  destY,
				Radius:                 408,
				AngleDeg:               60,
				ExactCenter:            true,
				CountNPCHitsInCallback: true,
				School:                 "physical",
				RawOverride:            physAtk*1.64 + 0.10*float64(missingHP),
				DamageMult:             1.64,
				OnHitBuffs:             []uint32{knBuffRSlow},
				OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
					if hpLossCount <= 0 {
						return ActionResult{}
					}
					k.mu.Lock()
					defer k.mu.Unlock()
					procBuffs := k.applyProcLocked(ctx.ActorID, time.Now().UnixMilli())
					return ActionResult{Buffs: procBuffs}
				},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						HealSelfMaxPct: 0.10 * float64(hitCount),
					}
				},
			}},
		}
		if changed {
			res.TargetSetHPs = []SetHPEvent{{TargetID: ctx.ActorID, HP: postHP}}
		}
		return res
	}

	return ActionResult{}
}

func (k *KanekiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != knBulletE || targetID == 0 {
		return ActionResult{}
	}
	k.mu.Lock()
	defer k.mu.Unlock()

	buffs := []BuffEvent{
		{TargetID: targetID, TemplateID: knBuffESlow, Stacks: 0, DurationMS: 2500},
	}
	if ctx.AttackerDead {
		return ActionResult{Buffs: buffs}
	}
	if !ctx.ShieldBlocked {
		now := time.Now().UnixMilli()
		buffs = append(buffs, k.applyProcLocked(ctx.ActorID, now)...)
	}

	return ActionResult{
		HealSelfMaxPct: 0.10,
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    knSkillE,
			CooldownMS: 1500,
		}},
		Buffs: buffs,
	}
}

func (k *KanekiBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if ctx.Killed {
		k.epoch++
	}
	return ActionResult{}
}

func (k *KanekiBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	var res ActionResult
	if !k.spawnBuffSent {
		k.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: knPassiveID,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	changed := false
	rechargeMS := k.rRechargeMS
	if rechargeMS <= 0 {
		rechargeMS = 10000
	}
	for k.rNextChargeMS != 0 && nowMs >= k.rNextChargeMS {
		if k.rCharges < 2 {
			k.rCharges++
			changed = true
		}
		if k.rCharges < 2 {
			k.rNextChargeMS += rechargeMS
		} else {
			k.rNextChargeMS = 0
		}
	}
	if changed {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      knSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(k.rCharges),
			NextChargeMS: uint64(k.rNextChargeMS),
		})
	}
	return res
}
