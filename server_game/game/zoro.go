package game

import (
	"math"
	"sync"
	"time"
)

const (
	zrTankID uint32 = 10000077

	zrBasicAttack uint32 = 351100
	zrPassiveID   uint32 = 351101
	zrBuffMark1   uint32 = 351111
	zrBuffMark2   uint32 = 351112
	zrBuffMark3   uint32 = 351113
	zrSkillReset  uint32 = 351121

	zrSkillE       uint32 = 351201
	zrBuffEHitFX   uint32 = 351202
	zrBuffScatter  uint32 = 351204
	zrBuffEAS      uint32 = 351205
	zrBuffESpeed   uint32 = 351206

	zrSkillSpace uint32 = 351301
	zrBuffSpSlow uint32 = 351303

	zrSkillR        uint32 = 351401
	zrBuffRBlock    uint32 = 351401
	zrBuffRBanSpace uint32 = 351402
	zrBulletCounter uint32 = 351411
)

func init() {
	RegisterTankBehavior(zrTankID, func() ActorBehavior {
		return &ZoroBehavior{}
	})
}

// ZoroBehavior implements Zoro (10000077) matching zoro_actions.py.
type ZoroBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	spawnBuffSent     bool
	readyUntilMS      int64
	scatterCount      int
	scatterUntilMS    int64
	spaceCharges      int
	spaceNextChargeMS int64
	marks             map[uint32]int64
	rActiveUntilMS    int64
}

func (z *ZoroBehavior) OnSpawn(ctx *ActorContext) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.epoch++
	z.spawnBuffSent = false
	z.readyUntilMS = 0
	z.scatterCount = 0
	z.scatterUntilMS = 0
	z.spaceCharges = 3
	z.spaceNextChargeMS = 0
	z.marks = make(map[uint32]int64)
	z.rActiveUntilMS = 0
}

func (z *ZoroBehavior) markLocked(targetID uint32, now int64) []BuffEvent {
	if z.marks == nil {
		z.marks = make(map[uint32]int64)
	}
	z.marks[targetID] = now + 3000
	return []BuffEvent{
		{TargetID: targetID, TemplateID: zrBuffMark1, Stacks: 1, DurationMS: 3000},
		{TargetID: targetID, TemplateID: zrBuffMark2, Stacks: 1, DurationMS: 3000},
		{TargetID: targetID, TemplateID: zrBuffMark3, Stacks: 1, DurationMS: 3000},
	}
}

func (z *ZoroBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	z.mu.Lock()
	defer z.mu.Unlock()

	now := time.Now().UnixMilli()
	if z.readyUntilMS > now {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		power := 206.0
		if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
			power = ctx.Config.Combat.Attack
		}
		scatter := z.scatterCount > 0 && now < z.scatterUntilMS
		var buffs []BuffEvent
		if scatter {
			z.scatterCount--
			if z.scatterCount == 0 {
				z.scatterUntilMS = 0
				buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: zrBuffScatter})
			}
		}
		baseAngle := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
		offsets := []float64{0}
		var budget *VolleyBudget
		if scatter {
			offsets = []float64{-15, 0, 15}
			budget = &VolleyBudget{MaxRaw: power}
		}
		var fires []FireEvent
		for _, deg := range offsets {
			rad := baseAngle + deg*math.Pi/180.0
			ax := ctx.PosX + int16(math.Round(336*math.Cos(rad)))
			ay := ctx.PosY + int16(math.Round(336*math.Sin(rad)))
			fires = append(fires, FireEvent{
				Template:   zrBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ax,
				DestY:      ay,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
				Budget:     budget,
			})
		}
		return ActionResult{Buffs: buffs, Fires: fires}

	case 1:
		// E (351201): 50ms windup -> blink 456px, rect 432x96 2.07x + 3 scatter shots
		rawDestX, rawDestY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 456, true)
		blinkX, blinkY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, rawDestX, rawDestY, ctx.Bounds)
		startX, startY := ctx.PosX, ctx.PosY
		z.readyUntilMS = now + 50
		ep := z.epoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    zrSkillE,
				CooldownMS: 10000,
			}},
			Skills: []SkillEvent{{
				Template: zrSkillE,
				TargetID: ctx.ActorID,
				StartX:   startX,
				StartY:   startY,
				DestX:    blinkX,
				DestY:    blinkY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					z.mu.Lock()
					defer z.mu.Unlock()
					if z.epoch != ep {
						return ActionResult{}
					}
					z.readyUntilMS = 0
					nowExec := time.Now().UnixMilli()
					z.scatterCount = 3
					z.scatterUntilMS = nowExec + 5000

					dist := math.Hypot(float64(blinkX-startX), float64(blinkY-startY))
					if dist > 432 {
						dist = 432
					}
					mark := z.markLocked(0, nowExec)
					_ = mark // per-target mark handled via OnHitBuffs
					return ActionResult{
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    blinkX,
							DestY:    blinkY,
							Speed:    0,
							MoveType: 5,
						}},
						Skills: []SkillEvent{{
							Template: zrSkillE,
							TargetID: ctx.ActorID,
							StartX:   startX,
							StartY:   startY,
							DestX:    blinkX,
							DestY:    blinkY,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:      "rect",
							Template:   zrSkillE,
							StartX:     startX,
							StartY:     startY,
							DestX:      blinkX,
							DestY:      blinkY,
							Radius:     dist,
							HalfWidth:  96,
							School:     "physical",
							DamageMult: 2.07,
							OnHitBuffs: []uint32{zrBuffEHitFX, zrBuffMark1, zrBuffMark2, zrBuffMark3},
						}},
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: zrBuffScatter, Stacks: 1, DurationMS: 5000},
							{TargetID: ctx.ActorID, TemplateID: zrBuffEAS, Stacks: 1, DurationMS: 2000},
							{TargetID: ctx.ActorID, TemplateID: zrBuffESpeed, Stacks: 1, DurationMS: 2000},
						},
					}
				},
			}},
		}

	case 2:
		// Space (351301): 3 charges (10s recharge), piercing through-walls wave 3.22x + 5% missing HP true
		if z.spaceCharges <= 0 {
			return ActionResult{}
		}
		z.spaceCharges--
		if z.spaceNextChargeMS == 0 {
			z.spaceNextChargeMS = now + 10000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    zrSkillSpace,
				CooldownMS: 1500,
			}},
			Fires: []FireEvent{{
				Template:     zrSkillSpace,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        800,
				DamageMult:   3.22,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
			}},
		}

	case 10:
		// R (351401): 2s projectile block & counter window
		z.rActiveUntilMS = now + 2000
		return ActionResult{
			ImmuneMS: 2000,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    zrSkillR,
				CooldownMS: 10000,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: zrBuffRBlock, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: zrBuffRBanSpace, Stacks: 1, DurationMS: 2000},
			},
		}
	}

	return ActionResult{}
}

func (z *ZoroBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if targetID == 0 {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	now := time.Now().UnixMilli()

	switch template {
	case zrBasicAttack:
		if exp, ok := z.marks[targetID]; ok && exp > now {
			buffs := z.markLocked(targetID, now)
			healPct := 0.016
			if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.Attack > 0 {
				healPct = (ctx.Config.Combat.Attack * 0.25) / float64(ctx.Config.HP)
			}
			if z.spaceNextChargeMS > now {
				z.spaceNextChargeMS -= 500
				if z.spaceNextChargeMS < now {
					z.spaceNextChargeMS = now
				}
			}
			return ActionResult{
				HealSelfMaxPct: healPct,
				Buffs:          buffs,
			}
		}
	case zrSkillSpace:
		buffs := append(z.markLocked(targetID, now), BuffEvent{
			TargetID:   targetID,
			TemplateID: zrBuffSpSlow,
			Stacks:     1,
			DurationMS: 2000,
		})
		return ActionResult{
			Buffs: buffs,
			AreaHits: []AreaHitEvent{{
				Shape:            "target",
				Template:         zrSkillSpace,
				TargetID:         targetID,
				TargetMissingPct: 0.05,
				School:           "true",
			}},
		}
	case zrBulletCounter:
		return ActionResult{
			Buffs: z.markLocked(targetID, now),
		}
	}
	return ActionResult{}
}

func (z *ZoroBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	z.mu.Lock()
	defer z.mu.Unlock()
	now := time.Now().UnixMilli()
	if z.rActiveUntilMS <= now || attackerID == 0 {
		return ActionResult{}
	}
	tx, ty := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 480, false)
	return ActionResult{
		Fires: []FireEvent{{
			Template:     zrBulletCounter,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Speed:        960,
			DamageMult:   1.5,
			School:       "physical",
			Piercing:     true,
			ThroughWalls: true,
		}},
	}
}

func (z *ZoroBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	z.mu.Lock()
	defer z.mu.Unlock()
	now := time.Now().UnixMilli()
	exp, ok := z.marks[victimID]
	delete(z.marks, victimID)
	if !ok || exp <= now {
		return ActionResult{}
	}
	return ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    zrSkillE,
			CooldownMS: 0,
		}},
		Skills: []SkillEvent{{
			Template: zrSkillReset,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
	}
}

func (z *ZoroBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	z.mu.Lock()
	defer z.mu.Unlock()

	var res ActionResult
	if !z.spawnBuffSent {
		z.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: zrPassiveID,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	for z.spaceNextChargeMS != 0 && nowMs >= z.spaceNextChargeMS {
		if z.spaceCharges < 3 {
			z.spaceCharges++
		}
		if z.spaceCharges < 3 {
			z.spaceNextChargeMS += 10000
		} else {
			z.spaceNextChargeMS = 0
		}
	}
	return res
}
