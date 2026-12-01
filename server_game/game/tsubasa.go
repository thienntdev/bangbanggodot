package game

import (
	"sync"
	"time"
)

const (
	tsbTankID uint32 = 10000111

	tsbBasicAttack uint32 = 386100
	tsbBuffReflect uint32 = 386111

	tsbSkillE      uint32 = 386201
	tsbBuffE1      uint32 = 386202
	tsbBuffE2      uint32 = 386221
	tsbBuffESpd    uint32 = 386232

	tsbSkillSpace uint32 = 386301
	tsbBuffSp1    uint32 = 386311
	tsbBuffSp2    uint32 = 386312

	tsbSkillR     uint32 = 386401
	tsbBuffRSlow  uint32 = 386402
	tsbBulletBall uint32 = 386411
)

func init() {
	RegisterTankBehavior(tsbTankID, func() ActorBehavior {
		return &TsubasaBehavior{}
	})
}

// TsubasaBehavior implements Tsubasa (10000111) matching tsubasa_actions.py.
type TsubasaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	mp            int32
	eCharges      int
	eNextChargeAt int64
}

func (t *TsubasaBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.epoch++
	t.mp = 150
	if ctx.Config != nil && ctx.Config.MP > 0 {
		t.mp = ctx.Config.MP
	}
	t.eCharges = 2
	t.eNextChargeAt = 0
}

func (t *TsubasaBehavior) addMPLocked(ctx *ActorContext, delta int32) int32 {
	maxMP := int32(150)
	if ctx.Config != nil && ctx.Config.MP > 0 {
		maxMP = ctx.Config.MP
	}
	old := t.mp
	t.mp += delta
	if t.mp < 0 {
		t.mp = 0
	} else if t.mp > maxMP {
		t.mp = maxMP
	}
	return t.mp - old
}

func (t *TsubasaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.eCharges < 2 && t.eNextChargeAt > 0 && nowMs >= t.eNextChargeAt {
		t.eCharges++
		if t.eCharges < 2 {
			t.eNextChargeAt = nowMs + 6000
		} else {
			t.eNextChargeAt = 0
		}
	}
	return ActionResult{}
}

func (t *TsubasaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	switch template {
	case tsbBasicAttack:
		return ActionResult{MPGain: t.addMPLocked(ctx, 5)}

	case tsbSkillSpace:
		return ActionResult{MPGain: t.addMPLocked(ctx, 25)}

	case tsbSkillR:
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		return ActionResult{
			Buffs: []BuffEvent{{TargetID: targetID, TemplateID: tsbBuffRSlow, Stacks: 1, DurationMS: 1500}},
			Fires: []FireEvent{{
				Template:     tsbBulletBall,
				StartX:       tx,
				StartY:       ty,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				Speed:        1250,
				DamageMult:   0,
				School:       "physical",
				TargetID:     ctx.ActorID,
				ThroughWalls: true,
			}},
		}

	case tsbBulletBall:
		shieldAmt := int32(411)
		if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
			shieldAmt = int32(ctx.Config.Combat.Attack * 1.5)
		}
		return ActionResult{
			MPGain:       t.addMPLocked(ctx, 50),
			Shields:      []ShieldEvent{{TargetID: ctx.ActorID, Amount: shieldAmt}},
			CooldownPcts: []CooldownPctEvent{{SlotNo: 10, SkillID: tsbSkillR, Factor: 0.75}},
			Buffs:        []BuffEvent{{TargetID: ctx.ActorID, TemplateID: tsbBuffReflect, Stacks: 1, DurationMS: 1500}},
		}
	}

	return ActionResult{}
}

func (t *TsubasaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := t.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 552, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   tsbBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1050,
				DamageMult: 1.5,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if t.eCharges <= 0 || t.mp < 50 {
			return ActionResult{}
		}
		t.eCharges--
		if t.eNextChargeAt == 0 {
			t.eNextChargeAt = now + 6000
		}
		mpDelta := t.addMPLocked(ctx, -50)
		tx, ty := Aimed(startX, startY, destX, destY, 300, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			MPGain:    mpDelta,
			Skills:    []SkillEvent{{Template: tsbSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: tsbSkillE, CooldownMS: 3000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 720, MoveType: 3}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: tsbBuffReflect, Stacks: 1, DurationMS: 1500},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffESpd, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffE1, Stacks: 1, DurationMS: 450},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffE2, Stacks: 1, DurationMS: 950},
			},
		}

	case 2:
		if t.mp < 50 {
			return ActionResult{}
		}
		mpDelta := t.addMPLocked(ctx, -50)
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)

		return ActionResult{
			MPGain:    mpDelta,
			Skills:    []SkillEvent{{Template: tsbSkillSpace, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: tsbSkillSpace, CooldownMS: 30000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: tsbBuffSp1, Stacks: 1, DurationMS: 500},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffSp2, Stacks: 1, DurationMS: 500},
			},
			Delayed: []DelayedAction{{
				DelayMS: 500,
				Run: func() ActionResult {
					t.mu.Lock()
					valid := t.epoch == epoch
					t.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					return ActionResult{
						Fires: []FireEvent{{
							Template:     tsbSkillSpace,
							StartX:       startX,
							StartY:       startY,
							DestX:        tx,
							DestY:        ty,
							Speed:        650,
							DamageMult:   2.94,
							School:       "physical",
							Piercing:     true,
							ThroughWalls: true,
						}},
					}
				},
			}},
		}

	case 10:
		if t.mp < 25 {
			return ActionResult{}
		}
		mpDelta := t.addMPLocked(ctx, -25)
		tx, ty := Aimed(startX, startY, destX, destY, 552, false)
		return ActionResult{
			MPGain:    mpDelta,
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: tsbSkillR, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     tsbSkillR,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        700,
				DamageMult:   1.58,
				School:       "physical",
				ThroughWalls: true,
			}},
		}
	}

	return ActionResult{}
}
