package game

import (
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
	spawnBuffSent    bool
	rCharges         int
	rNextChargeMS    int64
	passiveReadyAtMS int64
}

func (k *KanekiBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.epoch++
	k.spawnBuffSent = false
	k.rCharges = 2
	k.rNextChargeMS = 0
	k.passiveReadyAtMS = 0
}

func (k *KanekiBehavior) applyProcLocked(actorID uint32, now int64) []BuffEvent {
	if now < k.passiveReadyAtMS {
		return nil
	}
	k.passiveReadyAtMS = now + 100
	return []BuffEvent{
		{TargetID: actorID, TemplateID: knBuffHealMod, Stacks: 1, DurationMS: 5000},
		{TargetID: actorID, TemplateID: knBuffSpeed, Stacks: 1, DurationMS: 5000},
	}
}

func (k *KanekiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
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
		// E (350201 -> 350211): through-walls projectile 1.47 * Attack
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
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
				DamageMult:   1.47,
				School:       "physical",
				ThroughWalls: true,
			}},
		}

	case 2:
		// Space (350301): Kagune Evolution (5% missing HP heal x 10 ticks + unstoppable + 5% cap)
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
		// R (350401): max 2 charges (10s recharge), 408px 60deg cone 1.64x + heal 10% + slow
		if k.rCharges <= 0 {
			return ActionResult{}
		}
		k.rCharges--
		if k.rNextChargeMS == 0 {
			k.rNextChargeMS = now + 10000
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    knSkillR,
				CooldownMS: 5000,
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
				Shape:      "cone",
				Template:   knSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      destX,
				DestY:      destY,
				Radius:     408,
				AngleDeg:   60,
				School:     "physical",
				DamageMult: 1.64,
				OnHitBuffs: []uint32{knBuffRSlow},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					k.mu.Lock()
					defer k.mu.Unlock()
					procBuffs := k.applyProcLocked(ctx.ActorID, time.Now().UnixMilli())
					return ActionResult{
						HealSelfMaxPct: 0.10 * float64(hitCount),
						Buffs:          procBuffs,
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (k *KanekiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != knBulletE || targetID == 0 {
		return ActionResult{}
	}
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	buffs := append([]BuffEvent{
		{TargetID: targetID, TemplateID: knBuffESlow, Stacks: 1, DurationMS: 2500},
	}, k.applyProcLocked(ctx.ActorID, now)...)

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
	for k.rNextChargeMS != 0 && nowMs >= k.rNextChargeMS {
		if k.rCharges < 2 {
			k.rCharges++
		}
		if k.rCharges < 2 {
			k.rNextChargeMS += 10000
		} else {
			k.rNextChargeMS = 0
		}
	}
	return res
}
