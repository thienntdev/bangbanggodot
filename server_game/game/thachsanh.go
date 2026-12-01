package game

import (
	"math"
	"time"
)

func init() {
	RegisterTankBehavior(10000063, func() ActorBehavior {
		return &ThachSanhBehavior{}
	})
}

// ThachSanhBehavior implements custom combat logic for Tank 10000063 (Thạch Sanh / Hou Yi).
// Reference: BangBang_Offline/server/thachsanh_actions.py
//   - Passive (338411/338412/338413): +25% crit chance, -50% crit dmg (2.0 → 1.5x), on kill gain 338421 (+5% crit/stack, max 5)
//   - Basic (338100): 1.5x physical, 580 range, 1.5x projectile speed; during Space becomes 338311 (piercing, 552 range)
//   - E (338201): 5 arrows in 30° cone (-15,-7.5,0,+7.5,+15), 1.5x each, shared raw budget 2.25x/target, applies slow 338202 (2s)
//   - Space (338301): heal 25% MaxHP + 10s buffs (338302..338306) + swap basic to 338311. Kill during Space extends by +5s, adds 338405/338406, resets R CD.
//   - R (338101): usable under CC, cleanses CC, resets E CD, rolls 264px at 720px/s, grants 338103..338106.
type ThachSanhBehavior struct {
	DefaultBehavior
	spawnBuffed bool
	spaceUntil  int64
	rollUntil   int64
}

func (ts *ThachSanhBehavior) OnSpawn(ctx *ActorContext) {
	ts.spawnBuffed = false
	ts.spaceUntil = 0
	ts.rollUntil = 0
}

func (ts *ThachSanhBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	var res ActionResult
	if !ts.spawnBuffed {
		ts.spawnBuffed = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 338411, InstID: 338411, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 338412, InstID: 338412, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 338413, InstID: 338413, Stacks: 1, DurationMS: 0},
		)
	}
	if ts.spaceUntil > 0 && nowMs >= ts.spaceUntil {
		ts.spaceUntil = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: 338100})
	}
	return res
}

func (ts *ThachSanhBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	now := time.Now().UnixMilli()
	if now < ts.rollUntil {
		return ActionResult{}
	}
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		// Basic (338100) or Space-enhanced piercing basic (338311)
		tpl := uint32(338100)
		piercing := false
		flyRange := int16(580)
		if ts.spaceUntil > now {
			tpl = 338311
			piercing = true
			flyRange = 552
		}
		speed := int16(1242)
		if st, ok := GetSkillTemplate(tpl); ok {
			if st.FlyRange > 0 && st.FlyRange < 30000 {
				flyRange = int16(st.FlyRange)
			}
			if st.LifeTime > 0 && flyRange > 0 {
				if spd := int32(flyRange) * 1500 / st.LifeTime; spd > 0 && spd < 30000 {
					speed = int16(spd)
				}
			}
		}
		shotDestX, shotDestY := ProjectDest(startX, startY, destX, destY, flyRange)
		fireCD := uint32(500)
		if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		return ActionResult{
			Fires: []FireEvent{
				{
					Template:   tpl,
					StartX:     startX,
					StartY:     startY,
					DestX:      shotDestX,
					DestY:      shotDestY,
					Speed:      speed,
					DamageMult: 1.5,
					School:     "physical",
					Basic:      true,
					Piercing:   piercing,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 0, SkillID: tpl, CooldownMS: fireCD},
			},
		}

	case 1:
		// E (338201): 5-arrow 30-degree fan with shared 2.25x raw budget per target
		power := 293.0
		if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
			power = ctx.Config.Combat.Attack
		}
		budget := &VolleyBudget{
			MaxRaw: power * 2.25,
			Used:   make(map[uint32]float64),
		}
		baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))
		fires := make([]FireEvent, 0, 5)
		for _, deg := range []float64{-15, -7.5, 0, 7.5, 15} {
			rad := baseAngle + deg*math.Pi/180.0
			aimX := startX + int16(math.Round(600.0*math.Cos(rad)))
			aimY := startY + int16(math.Round(600.0*math.Sin(rad)))
			fires = append(fires, FireEvent{
				Template:   338201,
				StartX:     startX,
				StartY:     startY,
				DestX:      aimX,
				DestY:      aimY,
				Speed:      800, // 600 / 0.75s
				DamageMult: 1.5,
				School:     "physical",
				Budget:     budget,
			})
		}
		return ActionResult{
			Fires: fires,
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: 338201, CooldownMS: 8000},
			},
		}

	case 2:
		// Space (338301): heal 25% MaxHP + 10s buffs (338302..338306) + swap basic to 338311
		ts.spaceUntil = now + 10000
		return ActionResult{
			HealSelfMaxPct: 0.25,
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: 338302, InstID: 338302, Stacks: 1, DurationMS: 10000},
				{TargetID: ctx.ActorID, TemplateID: 338303, InstID: 338303, Stacks: 1, DurationMS: 10000},
				{TargetID: ctx.ActorID, TemplateID: 338304, InstID: 338304, Stacks: 1, DurationMS: 10000},
				{TargetID: ctx.ActorID, TemplateID: 338305, InstID: 338305, Stacks: 1, DurationMS: 10000},
				{TargetID: ctx.ActorID, TemplateID: 338306, InstID: 338306, Stacks: 1, DurationMS: 10000},
			},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: 338311, CooldownMS: 0},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: 338301, CooldownMS: 30000},
			},
		}

	case 3, 10:
		// R (338101): cleanse CC, reset E cooldown, roll 264px at 720px/s
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 264, true)
		rollX, rollY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
		rollDist := math.Hypot(float64(rollX-startX), float64(rollY-startY))
		rollDur := int(math.Round(rollDist / 720.0 * 1000.0))
		if rollDur < 50 {
			rollDur = 50
		}
		actorID := ctx.ActorID
		ts.rollUntil = now + int64(rollDur)
		return ActionResult{
			CleanseCC: true,
			Moves: []MoveEvent{
				{DestX: rollX, DestY: rollY, Speed: 720, MoveType: 4},
			},
			Skills: []SkillEvent{
				{Template: 338101, StartX: startX, StartY: startY, DestX: rollX, DestY: rollY},
			},
			Buffs: []BuffEvent{
				{TargetID: actorID, TemplateID: 338103, InstID: 338103, Stacks: 1, DurationMS: 500},
				{TargetID: actorID, TemplateID: 338104, InstID: 338104, Stacks: 1, DurationMS: 2000},
				{TargetID: actorID, TemplateID: 338105, InstID: 338105, Stacks: 1, DurationMS: 2000},
				{TargetID: actorID, TemplateID: 338106, InstID: 338106, Stacks: 1, DurationMS: 1000},
			},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 1, SkillID: 338201, CooldownMS: 0}, // reset E cooldown
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: 338101, CooldownMS: 8000},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: rollDur,
					Run: func() ActionResult {
						ts.rollUntil = 0
						return ActionResult{
							Moves: []MoveEvent{
								{DestX: rollX, DestY: rollY, Speed: 0, MoveType: 5},
							},
							Buffs: []BuffEvent{
								{Remove: true, TargetID: actorID, InstID: 338106},
							},
						}
					},
				},
			},
		}

	default:
		return ts.DefaultBehavior.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	}
}

func (ts *ThachSanhBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == 338201 {
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: 338202, InstID: 338202, Stacks: 1, DurationMS: 2000},
			},
		}
	}
	return ActionResult{}
}

func (ts *ThachSanhBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	now := time.Now().UnixMilli()
	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 338421, InstID: 338421, Stacks: 1, DurationMS: 5000},
		},
	}
	if ts.spaceUntil > now {
		ts.spaceUntil += 5000
		dur := uint32(ts.spaceUntil - now)
		for _, tpl := range []uint32{338302, 338303, 338304, 338305, 338306} {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tpl, InstID: tpl, Stacks: 1, DurationMS: dur})
		}
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 338405, InstID: 338405, Stacks: 1, DurationMS: 5000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 338406, InstID: 338406, Stacks: 1, DurationMS: 5000},
		)
		res.SlotSwaps = []SlotSwapEvent{
			{SlotNo: 10, SkillID: 338101, CooldownMS: 0}, // reset R cooldown
		}
	}
	return res
}
