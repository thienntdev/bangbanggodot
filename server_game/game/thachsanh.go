package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000063, func() ActorBehavior {
		return &ThachSanhBehavior{}
	})
}

// ThachSanhBehavior implements combat logic for Tank 10000063 (Thạch Sanh / Hou Yi).
// Reference: BangBang_Offline/server/thachsanh_actions.py + Skill/Effect/BuffTemplate XML + garage.json
//   - Passive (338411/338412/338413): +25% crit chance, -50% crit dmg (2.0 -> 1.5x), on kill gain 338421 (+5% crit/stack, max 5)
//   - Basic (338100): 1.5x physical, fixed 580 range, 1.5x projectile speed (1243 px/s);
//     during Space becomes 338311 (fixed 552 range, 1183 px/s, Piercing, PierceDecay 0.75, StructureDmgMult 0.25)
//   - E (338201): 5 arrows in 30 deg cone (-15,-7.5,0,+7.5,+15), 1.5x physical (NoCrit), shared raw budget 2.25x/target, slow 338202 (2s)
//   - Space (338301): heal 25% MaxHP + 10s buffs (338302..338306) + swap basic 0 -> 338311 (preserving CD). Kill during Space extends +5s, adds 338405/338406, resets R CD.
//   - R (338101): usable under stun/CC, cleanses CC & speed slows, resets E CD, rolls 264px at 720px/s (MoveType 4), grants 338103..338106.
type ThachSanhBehavior struct {
	DefaultBehavior

	mu         sync.Mutex
	spawnGen   uint64
	rollGen    uint64
	dead       bool
	spaceUntil int64
	rollUntil  int64
}

var (
	_ ActorBehavior       = (*ThachSanhBehavior)(nil)
	_ MoveLockable        = (*ThachSanhBehavior)(nil)
	_ SpawnResultBehavior = (*ThachSanhBehavior)(nil)
)

const tsTankID = uint32(10000063)

func tsPhysAttack(ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.PhysAttack > 0 {
			return ctx.PhysAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
			return ctx.Config.Combat.Attack
		}
	}
	return 293.0
}

// IsMoveLocked locks normal movement while Thạch Sanh is mid-roll on R (338101).
func (ts *ThachSanhBehavior) IsMoveLocked(nowMS int64) bool {
	ts.mu.Lock()
	locked := !ts.dead && ts.rollUntil > nowMS
	ts.mu.Unlock()
	return locked
}

func (ts *ThachSanhBehavior) OnSpawn(ctx *ActorContext) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.spawnGen++
	ts.rollGen++
	ts.dead = false
	ts.spaceUntil = 0
	ts.rollUntil = 0
}

// OnSpawnResult installs passives 338411..338413, clears transient roll/space buffs, and resets basic slot 0 on spawn/respawn.
func (ts *ThachSanhBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 338411, InstID: 338411, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 338412, InstID: 338412, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 338413, InstID: 338413, Stacks: 1, DurationMS: 0},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338106},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338302},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338303},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338304},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338305},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338306},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338405},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338406},
			{Remove: true, TargetID: ctx.ActorID, InstID: 338421},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: 338100, PreserveCooldown: true},
		},
	}
}

func (ts *ThachSanhBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || ctx.ActorID == 0 || !ctx.Killed {
		return ActionResult{}
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.dead = true
	ts.spawnGen++
	ts.rollGen++

	var res ActionResult
	if ts.rollUntil > 0 {
		ts.rollUntil = 0
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 338106})
		res.Moves = append(res.Moves, MoveEvent{DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
	}
	if ts.spaceUntil > 0 {
		ts.spaceUntil = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: 338100, PreserveCooldown: true})
	}
	return res
}

func (ts *ThachSanhBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if !ts.dead && ts.spaceUntil > 0 && nowMs >= ts.spaceUntil {
		ts.spaceUntil = 0
		return ActionResult{
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: 338100, PreserveCooldown: true}},
		}
	}
	return ActionResult{}
}

func (ts *ThachSanhBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	ts.mu.Lock()
	if ts.dead || now < ts.rollUntil || ctx.SlotOnCD {
		ts.mu.Unlock()
		return ActionResult{}
	}
	if slotNo != 2 && ctx.PosX == destX && ctx.PosY == destY {
		ts.mu.Unlock()
		return ActionResult{}
	}
	startX, startY := ctx.PosX, ctx.PosY
	genSnap := ts.spawnGen
	spaceActive := ts.spaceUntil > now

	switch slotNo {
	case 0:
		ts.mu.Unlock()
		tpl := uint32(338100)
		piercing := false
		pierceDecay := 0.0
		structMult := 0.0
		flyRange := int16(580)
		if spaceActive {
			tpl = 338311
			piercing = true
			pierceDecay = 0.75
			structMult = 0.25
			flyRange = 552
		}
		lifeTime := int32(700)
		if st, ok := GetSkillTemplate(tpl); ok {
			if st.FlyRange > 0 && st.FlyRange < 30000 {
				flyRange = int16(st.FlyRange)
			}
			if st.LifeTime > 0 {
				lifeTime = st.LifeTime
			}
		}
		speed := int16(math.Round(float64(flyRange) * 1500.0 / float64(lifeTime)))
		shotDestX, shotDestY := ProjectDest(startX, startY, destX, destY, flyRange)
		fireCD := uint32(500)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = ctx.FireIntervalMS
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		return ActionResult{
			Fires: []FireEvent{
				{
					Template:         tpl,
					StartX:           startX,
					StartY:           startY,
					DestX:            shotDestX,
					DestY:            shotDestY,
					Speed:            speed,
					DamageMult:       1.5,
					School:           "physical",
					Basic:            true,
					Piercing:         piercing,
					ThroughWalls:     piercing,
					PierceDecay:      pierceDecay,
					StructureDmgMult: structMult,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 0, SkillID: tpl, CooldownMS: fireCD, ExactCooldown: exactFireCD},
			},
		}

	case 1:
		ts.mu.Unlock()
		// E (338201): 5-arrow 30-degree fan with shared 2.25x live PhysAttack budget per target
		power := tsPhysAttack(ctx)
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
				Speed:      800,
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
		// Space (338301): heal 25% MaxHP + 10s buffs (338302..338306) + swap basic to 338311 keeping CD
		ts.spaceUntil = now + 10000
		ts.mu.Unlock()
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
				{SlotNo: 0, SkillID: 338311, PreserveCooldown: true},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: 338301, CooldownMS: 30000},
			},
		}

	case 3, 10:
		// R (338101): cleanse CC/slow, reset E cooldown, roll 264px at 720px/s (MoveType 4), stop cleanly via RunEx
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 264, true)
		dashWalls := ctx.DashWalls
		if len(dashWalls) == 0 {
			dashWalls = ctx.Walls
		}
		rollX, rollY := ClipTankMotion(dashWalls, startX, startY, intendedX, intendedY, ctx.Bounds)
		rollDist := math.Hypot(float64(rollX-startX), float64(rollY-startY))
		effSpeed := float64(GetGamePace().ScaleDashSpeed(720))
		if effSpeed <= 0 {
			effSpeed = 720
		}
		rollDur := int(math.Round(rollDist / effSpeed * 1000.0))
		if rollDur < 50 {
			rollDur = 50
		}
		actorID := ctx.ActorID
		ts.rollGen++
		rGen := ts.rollGen
		ts.rollUntil = now + int64(rollDur)
		ts.mu.Unlock()

		rollEnd := func(live *DelayedContext) ActionResult {
			ts.mu.Lock()
			if ts.dead || ts.spawnGen != genSnap || ts.rollGen != rGen {
				ts.mu.Unlock()
				return ActionResult{}
			}
			ts.rollUntil = 0
			ts.mu.Unlock()

			fx, fy := rollX, rollY
			if live != nil && (live.PosX != 0 || live.PosY != 0) {
				fx, fy = live.PosX, live.PosY
			}
			return ActionResult{
				Moves: []MoveEvent{
					{DestX: fx, DestY: fy, Speed: 0, MoveType: 5},
				},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: actorID, InstID: 338106},
				},
			}
		}

		return ActionResult{
			CleanseCC: true,
			ImmuneMS:  500,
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
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: 338201, CooldownMS: 0},
				{SlotNo: 10, SkillID: 338101, CooldownMS: 8000},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: rollDur,
					Run:     func() ActionResult { return rollEnd(nil) },
					RunEx:   rollEnd,
				},
			},
		}

	default:
		ts.mu.Unlock()
		return ts.DefaultBehavior.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	}
}

func (ts *ThachSanhBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx != nil && template == 338201 && !ctx.NonTankTarget && targetID != 0 {
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: 338202, InstID: 338202, Stacks: 1, DurationMS: 2000},
			},
		}
	}
	return ActionResult{}
}

func (ts *ThachSanhBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.dead {
		return ActionResult{}
	}

	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 338421, InstID: 338421, Stacks: 0, DurationMS: 5000},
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
		res.Cooldowns = []CooldownEvent{
			{SlotNo: 10, SkillID: 338101, CooldownMS: 0},
		}
	}
	return res
}
