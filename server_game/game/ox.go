package game

import (
	"sync"
	"time"
)

const (
	oxTankID uint32 = 10000103

	oxBasicAttack     uint32 = 378100
	oxBuffPassiveSelf uint32 = 378131

	oxSkillE      uint32 = 378201
	oxBuffEShield uint32 = 378202
	oxBuffESelf   uint32 = 378203
	oxBuffESlow   uint32 = 378213

	oxSkillSpace     uint32 = 378301
	oxBuffSpaceSlow1 uint32 = 378302
	oxBuffSpaceSlow2 uint32 = 378303
	oxBuffSpaceStun  uint32 = 378304

	oxSkillR       uint32 = 378401
	oxBuffRStun    uint32 = 378402
	oxBuffRDebuff1 uint32 = 378411
	oxBuffRDebuff2 uint32 = 378412
	oxBuffRDebuff3 uint32 = 378413

	oxSkillCry      uint32 = 378501
	oxBuffCrySelf   uint32 = 378502
	oxBuffCryEnemy1 uint32 = 378503
	oxBuffCryEnemy2 uint32 = 378505
)

func init() {
	RegisterTankBehavior(oxTankID, func() ActorBehavior {
		return &OxBehavior{}
	})
}

// OxBehavior implements Ngưu Ma Vương (10000103) matching ox_actions.py.
type OxBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	cryStacks     uint8
	cryExpireAt   int64
	periodicCryAt int64
	dmgAccum      int32

	rCharges      int
	rNextChargeAt int64

	shieldExpireAt int64
	convertTicks   int
	nextConvertAt  int64
}

func (o *OxBehavior) OnSpawn(ctx *ActorContext) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now().UnixMilli()
	o.epoch++
	o.cryStacks = 0
	o.cryExpireAt = 0
	o.periodicCryAt = now + 3000
	o.dmgAccum = 0
	o.rCharges = 2
	o.rNextChargeAt = 0
	o.shieldExpireAt = 0
	o.convertTicks = 0
	o.nextConvertAt = 0
}

func (o *OxBehavior) triggerCryLocked(ctx *ActorContext, now int64) ActionResult {
	if now >= o.cryExpireAt {
		o.cryStacks = 0
	}
	if o.cryStacks < 10 {
		o.cryStacks++
	}
	o.cryExpireAt = now + 5000

	mult := 0.5 * (1.0 + 0.15*float64(o.cryStacks))
	return ActionResult{
		Skills: []SkillEvent{{
			Template: oxSkillCry,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: oxBuffPassiveSelf, Stacks: o.cryStacks, DurationMS: 5000},
			{TargetID: ctx.ActorID, TemplateID: oxBuffCrySelf, Stacks: 1, DurationMS: 3000},
		},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   oxSkillCry,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     240,
			School:     "physical",
			DamageMult: mult,
			OnHitBuffs: []uint32{oxBuffCryEnemy1, oxBuffCryEnemy2},
		}},
	}
}

func (o *OxBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	if damage <= 0 || ctx.Config == nil || ctx.Config.HP <= 0 {
		return ActionResult{}
	}
	o.dmgAccum += damage
	threshold := int32(float64(ctx.Config.HP) * 0.10)
	if threshold < 1 {
		threshold = 1
	}
	if o.dmgAccum >= threshold {
		o.dmgAccum -= threshold
		return o.triggerCryLocked(ctx, time.Now().UnixMilli())
	}
	return ActionResult{}
}

func (o *OxBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	var res ActionResult

	if o.rCharges < 2 && o.rNextChargeAt > 0 && nowMs >= o.rNextChargeAt {
		o.rCharges++
		if o.rCharges < 2 {
			o.rNextChargeAt = nowMs + 6000
		} else {
			o.rNextChargeAt = 0
		}
	}

	if o.convertTicks > 0 && nowMs >= o.nextConvertAt {
		o.convertTicks--
		if nowMs < o.shieldExpireAt {
			res.HealSelfMaxPct += 0.05
		}
		if o.convertTicks > 0 {
			o.nextConvertAt = nowMs + 800
		}
	}

	if o.periodicCryAt > 0 && nowMs >= o.periodicCryAt {
		o.periodicCryAt = nowMs + 3000
		cry := o.triggerCryLocked(ctx, nowMs)
		res.Skills = append(res.Skills, cry.Skills...)
		res.Buffs = append(res.Buffs, cry.Buffs...)
		res.AreaHits = append(res.AreaHits, cry.AreaHits...)
	}

	return res
}

func (o *OxBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	now := time.Now().UnixMilli()
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   oxBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		res := o.triggerCryLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 408, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		o.shieldExpireAt = now + 4300
		o.convertTicks = 5
		o.nextConvertAt = now + 1100

		res.Skills = append(res.Skills, SkillEvent{
			Template: oxSkillE,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     1,
			SkillID:    oxSkillE,
			CooldownMS: 8000,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 300,
			Run: func() ActionResult {
				return ActionResult{
					Skills: []SkillEvent{{Template: oxSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
					Moves:  []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 360, MoveType: 3}},
					Shields: []ShieldEvent{{
						TargetID: ctx.ActorID,
						MaxHPPct: 0.25,
					}},
					Buffs: []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: oxBuffEShield, Stacks: 1, DurationMS: 4000},
						{TargetID: ctx.ActorID, TemplateID: oxBuffESelf, Stacks: 1, DurationMS: 4000},
					},
					AreaHits: []AreaHitEvent{{
						Shape:        "rect",
						Template:     oxSkillE,
						StartX:       startX,
						StartY:       startY,
						DestX:        lx,
						DestY:        ly,
						Radius:       408,
						HalfWidth:    96,
						School:       "physical",
						DamageMult:   1.62,
						OnHitBuffs:   []uint32{oxBuffESlow},
						PushTargets:  true,
						PushDestX:    lx,
						PushDestY:    ly,
						PushSpeed:    360,
						PushMoveType: 1,
					}},
				}
			},
		})
		return res

	case 2:
		res := o.triggerCryLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 720, true)

		res.Skills = append(res.Skills, SkillEvent{
			Template: oxSkillSpace,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     2,
			SkillID:    oxSkillSpace,
			CooldownMS: 25000,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 1000,
			Run: func() ActionResult {
				return ActionResult{
					Skills: []SkillEvent{{Template: oxSkillSpace, StartX: startX, StartY: startY, DestX: tx, DestY: ty}},
					AreaHits: []AreaHitEvent{{
						Shape:      "rect",
						Template:   oxSkillSpace,
						StartX:     startX,
						StartY:     startY,
						DestX:      tx,
						DestY:      ty,
						Radius:     720,
						HalfWidth:  96,
						School:     "physical",
						DamageMult: 3.57,
						OnHitBuffs: []uint32{oxBuffSpaceStun, oxBuffSpaceSlow1, oxBuffSpaceSlow2},
					}},
				}
			},
		})
		return res

	case 10:
		if o.rCharges <= 0 {
			return ActionResult{}
		}
		o.rCharges--
		if o.rNextChargeAt == 0 {
			o.rNextChargeAt = now + 6000
		}

		res := o.triggerCryLocked(ctx, now)
		px, py := Aimed(startX, startY, destX, destY, 72, false)

		res.Skills = append(res.Skills, SkillEvent{
			Template: oxSkillR,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     10,
			SkillID:    oxSkillR,
			CooldownMS: 3000,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 300,
			Run: func() ActionResult {
				return ActionResult{
					Skills: []SkillEvent{{Template: oxSkillR, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
					AreaHits: []AreaHitEvent{{
						Shape:        "circle",
						Template:     oxSkillR,
						StartX:       startX,
						StartY:       startY,
						DestX:        startX,
						DestY:        startY,
						Radius:       240,
						School:       "physical",
						DamageMult:   1.0,
						OnHitBuffs:   []uint32{oxBuffRStun, oxBuffRDebuff1, oxBuffRDebuff2, oxBuffRDebuff3},
						PushTargets:  true,
						PushDestX:    px,
						PushDestY:    py,
						PushSpeed:    360,
						PushMoveType: 1,
					}},
				}
			},
		})
		return res
	}

	return ActionResult{}
}
