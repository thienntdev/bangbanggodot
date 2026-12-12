package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000110, func() ActorBehavior {
		return &AquamanBehavior{}
	})
}

const (
	aquamanTankID = 10000110

	// Skill IDs
	aquaBasicNormal   = 385100
	aquaBasicEnhanced = 385111
	aquaSkillE        = 385201
	aquaSkillELand    = 385211
	aquaSkillEWhirl   = 385212
	aquaSkillSpace    = 385301
	aquaSkillSpaceRel = 385321
	aquaSkillR1       = 385401
	aquaSkillR2       = 385411
	aquaSkillR3       = 385421

	// Buff IDs
	aquaBuffBasicSwap1 = 385121
	aquaBuffBasicSwap2 = 385122
	aquaBuffBasicRoot  = 385112
	aquaBuffEDash      = 385202
	aquaBuffEWhirl     = 385213
	aquaBuffEStun      = 385223
	aquaBuffCharge1    = 385311 // CC immunity during Space charge
	aquaBuffCharge2    = 385312
	aquaBuffCharge3    = 385313
	aquaBuffCharge4    = 385314
	aquaBuffCharge5    = 385316
	aquaBuffShield     = 385315
	aquaBuffSpaceStun1 = 385302
	aquaBuffSpaceStun2 = 385303
	aquaBuffRPhase1    = 385402
	aquaBuffRPhase2    = 385412
	aquaBuffRWindow    = 385408
	aquaBuffRStun      = 385423

	// Space charge tuning:
	// Python: 1.145 * (1 + ratio) where ratio = min(1, elapsed / 3000) -> max 2.29 (229%, XML fAddVal=2.29).
	aquaSpaceHalfMult    = 1.145
	aquaSpaceLockoutMS   = 750
	aquaSpaceMaxChargeMS = 3000
)

var aquamanChargeBuffs = []uint32{
	aquaBuffCharge1,
	aquaBuffCharge2,
	aquaBuffCharge3,
	aquaBuffCharge4,
	aquaBuffCharge5,
}

// AquamanBehavior implements Aquaman (10000110) combat logic matching BangBang_Offline/server/aquaman_actions.py.
// Damage school: physical. Resource: 100 MP (+5 MP / 3000ms passive regen, +5 MP on basic hit, +10/+20 MP on R).
type AquamanBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	shots int // 0, 1 -> next is 2 (enhanced 3rd shot)

	lastMPRegenMS int64

	dashGen   uint64 // incremented on spawn/death/CC to cancel pending E landing/whirlpool
	dashing   bool
	dashEndMS int64

	charging       bool
	chargeStartMS  int64
	shieldActive   bool
	shieldNextMS   int64
	shieldDecayCnt int

	rPhase       int // 0, 1, 2
	rWindowEndMS int64
	rNextCastMS  int64
}

func (a *AquamanBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	a.shots = 0
	a.lastMPRegenMS = now
	a.dashGen++
	a.dashing = false
	a.dashEndMS = 0
	a.charging = false
	a.chargeStartMS = 0
	a.shieldActive = false
	a.shieldNextMS = 0
	a.shieldDecayCnt = 0
	a.rPhase = 0
	a.rWindowEndMS = 0
	a.rNextCastMS = 0
}

func (a *AquamanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	a.OnSpawn(ctx)
	return ActionResult{
		MPGain: 100,
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: aquaBasicNormal, PreserveCooldown: true},
			{SlotNo: 2, SkillID: aquaSkillSpace, PreserveCooldown: true},
			{SlotNo: 10, SkillID: aquaSkillR1, PreserveCooldown: true},
		},
	}
}

func (a *AquamanBehavior) IsMoveLocked(nowMS int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.charging
}

func (a *AquamanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	if a.lastMPRegenMS == 0 {
		a.lastMPRegenMS = now
	}
	if a.charging && slotNo != 2 {
		return ActionResult{} // Python: blocked('attack', now) while charging Space
	}

	switch slotNo {
	case 0:
		return a.useBasic(ctx, targetX, targetY)
	case 1:
		return a.useSkillE(ctx, targetX, targetY)
	case 2:
		return a.useSkillSpace(ctx, now)
	case 10:
		return a.useSkillR(ctx, now, targetX, targetY)
	}
	return ActionResult{}
}

func (a *AquamanBehavior) useBasic(ctx *ActorContext, aimX, aimY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	if aimX == ctx.PosX && aimY == ctx.PosY {
		return ActionResult{} // Python: if slot in (0,1,10) and start==dest: return []
	}
	fireCD := uint32(1000)
	if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
		fireCD = uint32(ctx.Config.FireRateMS)
	}
	var res ActionResult
	if a.shots == 2 {
		// 3rd shot empowered: piercing + through walls, 1.5x physical, range 480
		destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 480, true)
		res.Fires = []FireEvent{{
			Template:     aquaBasicEnhanced,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        destX,
			DestY:        destY,
			Speed:        700,
			DamageMult:   1.5,
			School:       "physical",
			Basic:        true,
			Piercing:     true,
			ThroughWalls: true,
		}}
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: aquaBuffBasicSwap1, InstID: aquaBuffBasicSwap1, Remove: true},
			{TargetID: ctx.ActorID, TemplateID: aquaBuffBasicSwap2, InstID: aquaBuffBasicSwap2, Remove: true},
		}
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: aquaBasicNormal, CooldownMS: fireCD}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: aquaBasicNormal, CooldownMS: fireCD}}
		a.shots = 0
		return res
	}

	rng := int16(336)
	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, rng, true)
	res.Fires = []FireEvent{{
		Template:   aquaBasicNormal,
		StartX:     ctx.PosX,
		StartY:     ctx.PosY,
		DestX:      destX,
		DestY:      destY,
		Speed:      600,
		DamageMult: 1.0,
		School:     "physical",
		Basic:      true,
	}}
	a.shots = (a.shots + 1) % 3
	if a.shots == 2 {
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: aquaBuffBasicSwap1, InstID: aquaBuffBasicSwap1, Stacks: 1, DurationMS: 3600000},
		}
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: aquaBasicEnhanced, CooldownMS: fireCD}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: aquaBasicEnhanced, CooldownMS: fireCD}}
	} else {
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: aquaBasicNormal, CooldownMS: fireCD}}
	}
	return res
}

func (a *AquamanBehavior) armPassiveLocked(actorID uint32, res *ActionResult) {
	a.shots = 2
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   actorID,
		TemplateID: aquaBuffBasicSwap1,
		InstID:     aquaBuffBasicSwap1,
		Stacks:     1,
		DurationMS: 3600000,
	})
	res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
		SlotNo:           0,
		SkillID:          aquaBasicEnhanced,
		PreserveCooldown: true,
	})
}

func (a *AquamanBehavior) useSkillE(ctx *ActorContext, aimX, aimY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	if aimX == ctx.PosX && aimY == ctx.PosY {
		return ActionResult{} // Python: if slot in (0,1,10) and start==dest: return []
	}
	var res ActionResult
	a.armPassiveLocked(ctx.ActorID, &res)
	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 480, true)
	landX, landY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)

	scaledSpeed := float64(GetGamePace().ScaleDashSpeed(960))
	if scaledSpeed <= 0 {
		scaledSpeed = 960
	}
	dist := math.Hypot(float64(landX-ctx.PosX), float64(landY-ctx.PosY))
	durMS := int(math.Round(dist * 1000.0 / scaledSpeed))
	if durMS < 100 {
		durMS = 100
	}
	a.dashing = true
	a.dashEndMS = time.Now().UnixMilli() + int64(durMS)

	res.Moves = []MoveEvent{{
		TargetID: ctx.ActorID,
		DestX:    landX,
		DestY:    landY,
		Speed:    960,
		MoveType: 3,
	}}
	res.Skills = []SkillEvent{{
		Template: aquaSkillE,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    landX,
		DestY:    landY,
	}}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   ctx.ActorID,
		TemplateID: aquaBuffEDash,
		InstID:     aquaBuffEDash,
		Stacks:     1,
		DurationMS: uint32(durMS),
	})
	res.Cooldowns = []CooldownEvent{{
		SlotNo:     1,
		SkillID:    aquaSkillE,
		CooldownMS: 8000,
	}}
	res.AbsorbWaves = []AbsorbWaveEvent{{
		Camp:        ctx.Camp,
		StartX:      ctx.PosX,
		StartY:      ctx.PosY,
		DestX:       landX,
		DestY:       landY,
		Radius:      72,
		DurationMS:  int64(durMS),
		RequireBuff: aquaBuffEDash,
	}}

	gen := a.dashGen
	camp := ctx.Camp
	actorID := ctx.ActorID

	res.Delayed = []DelayedAction{{
		DelayMS: durMS,
		RunEx: func(live *DelayedContext) ActionResult {
			a.mu.Lock()
			cancelled := a.dashGen != gen
			if !cancelled {
				a.dashing = false
			}
			a.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			lx, ly := landX, landY
			if live != nil {
				lx, ly = live.PosX, live.PosY
			}
			var landRes ActionResult
			landRes.Skills = []SkillEvent{{
				Template: aquaSkillELand,
				StartX:   lx,
				StartY:   ly,
				DestX:    lx,
				DestY:    ly,
			}}
			landRes.AreaHits = []AreaHitEvent{{
				Shape:      "circle",
				Template:   aquaSkillELand,
				StartX:     lx,
				StartY:     ly,
				DestX:      lx,
				DestY:      ly,
				Radius:     168,
				School:     "physical",
				DamageMult: 1.35,
			}}
			landRes.Objects = []ObjectEvent{{
				Template:        aquaSkillEWhirl,
				PosX:            lx,
				PosY:            ly,
				Camp:            camp,
				OwnerID:         actorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}}
			landRes.Buffs = []BuffEvent{{
				TargetID:   actorID,
				TemplateID: aquaBuffEWhirl,
				InstID:     aquaBuffEWhirl,
				Stacks:     1,
				DurationMS: 1000,
			}}
			landRes.Delayed = []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					a.mu.Lock()
					cancelled2 := a.dashGen != gen
					a.mu.Unlock()
					if cancelled2 {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:        "circle",
							Template:     aquaSkillELand,
							StartX:       lx,
							StartY:       ly,
							DestX:        lx,
							DestY:        ly,
							Radius:       168,
							School:       "physical",
							DamageMult:   1.87,
							OnHitBuffs:   []uint32{aquaBuffEStun},
							PushTargets:  true,
							PushDestX:    lx,
							PushDestY:    ly,
							PushSpeed:    0,
							PushMoveType: 5,
						}},
					}
				},
			}}
			return landRes
		},
	}}

	return res
}

func (a *AquamanBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	if !a.charging {
		if ctx.SlotOnCD {
			return ActionResult{}
		}
		a.charging = true
		a.chargeStartMS = now
		a.shieldActive = true
		a.shieldNextMS = now + 250
		a.shieldDecayCnt = 0

		var res ActionResult
		a.armPassiveLocked(ctx.ActorID, &res)
		for _, bid := range aquamanChargeBuffs {
			dur := uint32(3000)
			if bid == aquaBuffCharge5 {
				dur = 750
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: aquaBuffShield,
			InstID:     aquaBuffShield,
			Stacks:     1,
			DurationMS: 5000,
		})
		res.ImmuneMS = 3000
		res.Shields = []ShieldEvent{{
			TargetID: ctx.ActorID,
			MaxHPPct: 1.0,
		}}
		// Do NOT attach 15000ms Cooldowns when starting Space charge: Msg 1572 would overwrite Msg 1579 SlotSwap (385321) on client!
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: aquaSkillSpaceRel, CooldownMS: aquaSpaceLockoutMS}}
		res.Moves = []MoveEvent{{TargetID: ctx.ActorID, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}}
		res.Skills = []SkillEvent{{
			Template: aquaSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Ready:    1,
		}}
		return res
	}

	// Recast while charging: allow manual release only after >= aquaSpaceLockoutMS
	elapsed := now - a.chargeStartMS
	if elapsed < aquaSpaceLockoutMS {
		return ActionResult{BypassCooldown: true, BypassMPCost: true}
	}
	res := a.releaseChargeLocked(ctx, now)
	res.BypassCooldown = true
	res.BypassMPCost = true
	return res
}

func (a *AquamanBehavior) releaseChargeLocked(ctx *ActorContext, now int64) ActionResult {
	elapsed := now - a.chargeStartMS
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > aquaSpaceMaxChargeMS {
		elapsed = aquaSpaceMaxChargeMS
	}
	ratio := float64(elapsed) / float64(aquaSpaceMaxChargeMS)
	radius := 120.0 + 240.0*ratio
	dmgMult := aquaSpaceHalfMult * (1.0 + ratio)

	a.charging = false
	a.chargeStartMS = 0

	var res ActionResult
	res.ClearImmune = true
	for _, bid := range aquamanChargeBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Remove:     true,
		})
	}
	remCD := uint32(15000)
	if elapsed > 0 && elapsed < 14500 {
		remCD = uint32(15000 - elapsed)
	} else if elapsed >= 14500 {
		remCD = 12000
	}

	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: aquaSkillSpace, CooldownMS: remCD}}
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: aquaSkillSpace, CooldownMS: remCD}}
	res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: aquaSkillSpace}}
	res.Skills = []SkillEvent{{
		Template: aquaSkillSpace,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.PosX,
		DestY:    ctx.PosY,
		Ready:    0,
	}}
	res.AreaHits = []AreaHitEvent{{
		Shape:          "circle",
		Template:       aquaSkillSpace,
		StartX:         ctx.PosX,
		StartY:         ctx.PosY,
		DestX:          ctx.PosX,
		DestY:          ctx.PosY,
		Radius:         radius,
		School:         "physical",
		DamageMult:     dmgMult,
		SkipStructures: true,
		OnHitBuffs:     []uint32{aquaBuffSpaceStun1, aquaBuffSpaceStun2},
	}}
	return res
}

func (a *AquamanBehavior) useSkillR(ctx *ActorContext, now int64, aimX, aimY int16) ActionResult {
	if a.rPhase > 0 && now > a.rWindowEndMS {
		a.rPhase = 0
	}
	if a.rPhase == 0 && ctx.SlotOnCD {
		return ActionResult{}
	}
	if aimX == ctx.PosX && aimY == ctx.PosY {
		return ActionResult{} // Python: if slot in (0,1,10) and start==dest: return []
	}
	if a.rPhase > 0 && now < a.rNextCastMS {
		return ActionResult{BypassCooldown: true, BypassMPCost: true}
	}

	phase := a.rPhase
	var res ActionResult
	a.armPassiveLocked(ctx.ActorID, &res)
	if phase > 0 {
		res.BypassCooldown = true
		res.BypassMPCost = true
	}

	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 36, true)
	stepX, stepY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)

	res.Moves = []MoveEvent{{
		TargetID: ctx.ActorID,
		DestX:    stepX,
		DestY:    stepY,
		Speed:    240,
		MoveType: 3,
	}}

	tpl := uint32(aquaSkillR1)
	radius := 168.0
	healPct := 0.05
	mpGain := int32(10)
	if phase == 1 {
		tpl = aquaSkillR2
	} else if phase == 2 {
		tpl = aquaSkillR3
		radius = 192.0
		healPct = 0.10
		mpGain = 20
	}
	dmgMult := 1.01 * math.Pow(1.25, float64(phase))

	hit := AreaHitEvent{
		Shape:          "cone",
		Template:       tpl,
		StartX:         ctx.PosX,
		StartY:         ctx.PosY,
		DestX:          aimX,
		DestY:          aimY,
		Radius:         radius,
		AngleDeg:       180,
		School:         "physical",
		DamageMult:     dmgMult,
		HealMissingPct: healPct,
	}
	if phase < 2 {
		hit.PushTargets = true
		hit.PushDist = 36
		hit.PushSpeed = 240
		hit.PushMoveType = 1
	} else {
		hit.OnHitBuffs = []uint32{aquaBuffRStun}
	}

	actorID := ctx.ActorID
	hit.OnAreaHit = func(hitCount int) ActionResult {
		a.mu.Lock()
		defer a.mu.Unlock()
		var cb ActionResult
		if hitCount <= 0 {
			// Python: only advances combo / grants MP & CD reduction if hit > 0
			a.rPhase = 0
			a.rWindowEndMS = 0
			a.rNextCastMS = 0
			cb.Buffs = []BuffEvent{
				{TargetID: actorID, TemplateID: aquaBuffRPhase1, InstID: aquaBuffRPhase1, Remove: true},
				{TargetID: actorID, TemplateID: aquaBuffRPhase2, InstID: aquaBuffRPhase2, Remove: true},
				{TargetID: actorID, TemplateID: aquaBuffRWindow, InstID: aquaBuffRWindow, Remove: true},
			}
			cb.SlotSwaps = []SlotSwapEvent{{SlotNo: 10, SkillID: aquaSkillR1}}
			cb.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: aquaSkillR1, CooldownMS: 8000}}
			return cb
		}

		cb.MPGain = mpGain * int32(hitCount)
		cdFactor := math.Pow(0.9, float64(hitCount))
		cb.CooldownPcts = []CooldownPctEvent{
			{SlotNo: 1, SkillID: aquaSkillE, Factor: cdFactor},
			{SlotNo: 2, SkillID: aquaSkillSpace, Factor: cdFactor},
		}
		tNow := time.Now().UnixMilli()
		switch phase {
		case 0:
			a.rPhase = 1
			a.rWindowEndMS = tNow + 3000
			a.rNextCastMS = tNow + 500
			cb.Buffs = []BuffEvent{
				{TargetID: actorID, TemplateID: aquaBuffRPhase1, InstID: aquaBuffRPhase1, Stacks: 1, DurationMS: 3000},
			}
			cb.SlotSwaps = []SlotSwapEvent{{SlotNo: 10, SkillID: aquaSkillR2, CooldownMS: 500}}
			cb.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: aquaSkillR2, CooldownMS: 500}}
		case 1:
			a.rPhase = 2
			a.rWindowEndMS = tNow + 3000
			a.rNextCastMS = tNow + 500
			cb.Buffs = []BuffEvent{
				{TargetID: actorID, TemplateID: aquaBuffRPhase1, InstID: aquaBuffRPhase1, Remove: true},
				{TargetID: actorID, TemplateID: aquaBuffRPhase2, InstID: aquaBuffRPhase2, Stacks: 1, DurationMS: 3000},
			}
			cb.SlotSwaps = []SlotSwapEvent{{SlotNo: 10, SkillID: aquaSkillR3, CooldownMS: 500}}
			cb.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: aquaSkillR3, CooldownMS: 500}}
		default:
			a.rPhase = 0
			a.rWindowEndMS = 0
			a.rNextCastMS = 0
			cb.Buffs = []BuffEvent{
				{TargetID: actorID, TemplateID: aquaBuffRPhase1, InstID: aquaBuffRPhase1, Remove: true},
				{TargetID: actorID, TemplateID: aquaBuffRPhase2, InstID: aquaBuffRPhase2, Remove: true},
				{TargetID: actorID, TemplateID: aquaBuffRWindow, InstID: aquaBuffRWindow, Remove: true},
			}
			cb.SlotSwaps = []SlotSwapEvent{{SlotNo: 10, SkillID: aquaSkillR1}}
			cb.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: aquaSkillR1, CooldownMS: 8000}}
		}
		return cb
	}

	res.Skills = []SkillEvent{{
		Template: tpl,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    aimX,
		DestY:    aimY,
	}}
	res.AreaHits = []AreaHitEvent{hit}

	return res
}

func (a *AquamanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	var res ActionResult
	switch template {
	case aquaBasicNormal:
		if !ctx.AttackerDead {
			res.MPGain = 5
		}
	case aquaBasicEnhanced:
		res.Buffs = []BuffEvent{{
			TargetID:   targetID,
			TemplateID: aquaBuffBasicRoot,
			InstID:     aquaBuffBasicRoot,
			Stacks:     1,
			DurationMS: 250,
		}}
		if !ctx.AttackerDead {
			res.HealSelfMaxPct = 0.03
			res.MPGain = 5
		}
	}
	return res
}

func (a *AquamanBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	if !ctx.Killed {
		if ctx.Controlled && a.dashing {
			a.dashing = false
			a.dashEndMS = 0
			a.dashGen++
			return ActionResult{
				Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: aquaBuffEDash, InstID: aquaBuffEDash, Remove: true}},
				Moves: []MoveEvent{{TargetID: ctx.ActorID, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}},
			}
		}
		return ActionResult{}
	}

	a.dashGen++
	a.dashing = false
	a.dashEndMS = 0
	wasCharging := a.charging
	chargeStart := a.chargeStartMS
	a.charging = false
	a.chargeStartMS = 0
	a.shieldActive = false
	hadR := a.rPhase > 0
	a.rPhase = 0
	a.rWindowEndMS = 0
	a.rNextCastMS = 0

	var res ActionResult
	if wasCharging {
		res.ClearImmune = true
		elapsed := time.Now().UnixMilli() - chargeStart
		remCD := uint32(15000)
		if elapsed > 0 && elapsed < 14500 {
			remCD = uint32(15000 - elapsed)
		} else if elapsed >= 14500 {
			remCD = 12000
		}
		for _, bid := range aquamanChargeBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
			})
		}
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: aquaSkillSpace, CooldownMS: remCD})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: aquaSkillSpace, CooldownMS: remCD})
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: aquaSkillSpace})
	}
	if hadR {
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: aquaBuffRPhase1, InstID: aquaBuffRPhase1, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: aquaBuffRPhase2, InstID: aquaBuffRPhase2, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: aquaBuffRWindow, InstID: aquaBuffRWindow, Remove: true},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 10, SkillID: aquaSkillR1, CooldownMS: 8000})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: aquaSkillR1, CooldownMS: 8000})
	}
	return res
}

func (a *AquamanBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult

	// 0. Interrupt active E dash if hit by hard CC (Python: on_control -> interrupt)
	if a.dashing {
		if ctx.Controlled {
			a.dashing = false
			a.dashEndMS = 0
			a.dashGen++
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: aquaBuffEDash, InstID: aquaBuffEDash, Remove: true,
			})
			res.Moves = append(res.Moves, MoveEvent{
				TargetID: ctx.ActorID, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
			})
		} else if nowMS >= a.dashEndMS {
			a.dashing = false
		}
	}

	// 1. Passive MP regen: +5 MP every 3000ms (Python aqua_energy)
	if a.lastMPRegenMS == 0 {
		a.lastMPRegenMS = nowMS
	} else if nowMS-a.lastMPRegenMS >= 3000 {
		ticks := int32((nowMS - a.lastMPRegenMS) / 3000)
		a.lastMPRegenMS += int64(ticks) * 3000
		res.MPGain += 5 * ticks
	}

	// 2. Auto-release Space at 3000ms charge
	if a.charging && nowMS-a.chargeStartMS >= 3000 {
		rel := a.releaseChargeLocked(ctx, nowMS)
		res.ClearImmune = res.ClearImmune || rel.ClearImmune
		res.Buffs = append(res.Buffs, rel.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, rel.SlotSwaps...)
		res.Cooldowns = append(res.Cooldowns, rel.Cooldowns...)
		res.SkillStops = append(res.SkillStops, rel.SkillStops...)
		res.Skills = append(res.Skills, rel.Skills...)
		res.AreaHits = append(res.AreaHits, rel.AreaHits...)
	}

	// 3. Space shield decay: -5% MaxHP every 250ms up to 5000ms (20 ticks)
	if a.shieldActive && nowMS >= a.shieldNextMS {
		a.shieldDecayCnt++
		a.shieldNextMS += 250
		res.Shields = append(res.Shields, ShieldEvent{
			TargetID: ctx.ActorID,
			MaxHPPct: -0.05,
		})
		if a.shieldDecayCnt >= 20 {
			a.shieldActive = false
		}
	}

	// 4. R combo window expiry (3000ms) -> reset to R1 and start 8000ms CD
	if a.rPhase > 0 && nowMS >= a.rWindowEndMS {
		a.rPhase = 0
		a.rWindowEndMS = 0
		a.rNextCastMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: aquaBuffRPhase1, InstID: aquaBuffRPhase1, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: aquaBuffRPhase2, InstID: aquaBuffRPhase2, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: aquaBuffRWindow, InstID: aquaBuffRWindow, Remove: true},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 10, SkillID: aquaSkillR1})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: aquaSkillR1, CooldownMS: 8000})
	}

	return res
}
