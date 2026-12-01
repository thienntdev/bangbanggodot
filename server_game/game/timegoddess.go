package game

import (
	"math"
	"sync"
	"time"
)

const (
	tgTankID uint32 = 10000113

	tgBasicAttack uint32 = 389100
	tgBuffReload  uint32 = 389121

	tgSkillE     uint32 = 389201
	tgBuffESleep uint32 = 389202
	tgBuffEDeb   uint32 = 389203

	tgSkillSpace  uint32 = 389301
	tgBuffSpMark  uint32 = 389301
	tgBuffSpDone  uint32 = 389302
	tgBuffSpSelf  uint32 = 389304
	tgBuffSpMark2 uint32 = 389305

	tgSkillR      uint32 = 389401
	tgObjGuardian uint32 = 389401
)

func init() {
	RegisterTankBehavior(tgTankID, func() ActorBehavior {
		return &TimeGoddessBehavior{}
	})
}

// TimeGoddessBehavior implements Nữ Thần Thời Gian (10000113) matching timegoddess_actions.py.
type TimeGoddessBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch       uint64
	mp          int32
	combatUntil int64
	nextRegenAt int64

	reloading   bool
	reloadEndAt int64

	guardianActive bool
	guardianPosX   int16
	guardianPosY   int16
	guardianNextAt int64
	guardianEndAt  int64
}

func (t *TimeGoddessBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now().UnixMilli()
	t.epoch++
	t.mp = 100
	if ctx.Config != nil && ctx.Config.MP > 0 {
		t.mp = ctx.Config.MP
	}
	t.combatUntil = now
	t.nextRegenAt = now + 500
	t.reloading = false
	t.reloadEndAt = 0
	t.guardianActive = false
}

func (t *TimeGoddessBehavior) addMPLocked(ctx *ActorContext, delta int32) int32 {
	maxMP := int32(100)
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

func (t *TimeGoddessBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if damage > 0 {
		t.mu.Lock()
		t.combatUntil = time.Now().UnixMilli() + 4000
		t.mu.Unlock()
	}
	return ActionResult{}
}

func (t *TimeGoddessBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult

	if t.reloading && nowMs >= t.reloadEndAt {
		t.reloading = false
		t.reloadEndAt = 0
		res.MPGain += t.addMPLocked(ctx, 100)
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: tgBuffReload})
	} else if !t.reloading && nowMs >= t.combatUntil && nowMs >= t.nextRegenAt {
		t.nextRegenAt = nowMs + 500
		res.MPGain += t.addMPLocked(ctx, 10)
	}

	if t.guardianActive && nowMs >= t.guardianNextAt {
		if math.Hypot(float64(ctx.PosX-t.guardianPosX), float64(ctx.PosY-t.guardianPosY)) <= 300 {
			res.HealSelfMaxPct += 0.07
		}
		if nowMs >= t.guardianEndAt {
			t.guardianActive = false
		} else {
			t.guardianNextAt = nowMs + 1000
		}
	}

	return res
}

func (t *TimeGoddessBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == tgSkillE {
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: tgBuffESleep, Stacks: 1, DurationMS: 4000},
				{TargetID: targetID, TemplateID: tgBuffEDeb, Stacks: 1, DurationMS: 4000},
			},
		}
	}
	if template == tgBasicAttack {
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		dist := math.Min(720, math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY)))
		factor := 0.5 + dist/1440.0
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   tgBasicAttack,
				StartX:     tx,
				StartY:     ty,
				DestX:      tx,
				DestY:      ty,
				Radius:     144,
				School:     "energy",
				DamageMult: factor,
				Basic:      true,
			}},
		}
	}
	return ActionResult{}
}

func (t *TimeGoddessBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := t.epoch
	startX, startY := ctx.PosX, ctx.PosY
	t.combatUntil = now + 4000

	switch slotNo {
	case 0:
		if t.mp < 20 {
			return ActionResult{}
		}
		mpDelta := t.addMPLocked(ctx, -20)
		tx, ty := Aimed(startX, startY, destX, destY, 720, false)
		res := ActionResult{
			MPGain: mpDelta,
			Fires: []FireEvent{{
				Template:     tgBasicAttack,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        500,
				DamageMult:   0,
				School:       "energy",
				Basic:        true,
				ThroughWalls: true,
			}},
		}
		if t.mp == 0 {
			t.reloading = true
			t.reloadEndAt = now + 1000
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tgBuffReload, Stacks: 1, DurationMS: 1000})
		}
		return res

	case 1:
		tx, ty := Aimed(startX, startY, destX, destY, 720, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: tgSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     tgSkillE,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        900,
				DamageMult:   1.75,
				School:       "energy",
				ThroughWalls: true,
			}},
		}

	case 2:
		rx, ry := destX, destY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
			rx, ry = Aimed(startX, startY, destX, destY, 480, true)
		}
		mpDelta := t.addMPLocked(ctx, 100)
		return ActionResult{
			MPGain:    mpDelta,
			Skills:    []SkillEvent{{Template: tgSkillSpace, StartX: startX, StartY: startY, DestX: rx, DestY: ry}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: tgSkillSpace, CooldownMS: 30000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: tgBuffSpSelf, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: tgBuffSpMark, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: tgBuffSpMark2, Stacks: 1, DurationMS: 2000},
			},
			Delayed: []DelayedAction{{
				DelayMS: 2000,
				Run: func() ActionResult {
					t.mu.Lock()
					valid := t.epoch == epoch
					t.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					return ActionResult{
						HealSelfMissingPct: 0.25,
						Buffs: []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, TemplateID: tgBuffSpMark},
							{Remove: true, TargetID: ctx.ActorID, TemplateID: tgBuffSpMark2},
							{TargetID: ctx.ActorID, TemplateID: tgBuffSpDone, Stacks: 1, DurationMS: 850},
						},
					}
				},
			}},
		}

	case 10:
		gx, gy := destX, destY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
			gx, gy = Aimed(startX, startY, destX, destY, 480, true)
		}
		t.guardianActive = true
		t.guardianPosX = gx
		t.guardianPosY = gy
		t.guardianNextAt = now + 1000
		t.guardianEndAt = now + 12000

		return ActionResult{
			Skills:    []SkillEvent{{Template: tgSkillR, StartX: startX, StartY: startY, DestX: gx, DestY: gy}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: tgSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:        tgObjGuardian,
				PosX:            gx,
				PosY:            gy,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          12000,
				DestroyOnExpire: true,
			}},
		}
	}

	return ActionResult{}
}
