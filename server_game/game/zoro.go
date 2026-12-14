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

	zrSkillE     uint32 = 351201
	zrBuffEHitFX uint32 = 351202
	zrBuffScatter uint32 = 351204
	zrBuffEAS    uint32 = 351205
	zrBuffESpeed uint32 = 351206

	zrSkillSpace uint32 = 351301
	zrBuffSpSlow uint32 = 351303

	zrSkillR        uint32 = 351401
	zrBuffRBlock    uint32 = 351401
	zrBuffRBanSpace uint32 = 351402
	zrBulletCounter uint32 = 351411
)

var zrMarkBuffs = []uint32{zrBuffMark1, zrBuffMark2, zrBuffMark3}

type zoroReflectReq struct {
	ExpiresAt int64
	Power     float64
}

func init() {
	RegisterTankBehavior(zrTankID, func() ActorBehavior {
		return &ZoroBehavior{spaceCharges: 3, rSlotNo: 10}
	})
}

// ZoroBehavior implements Zoro (10000077) matching zoro_actions.py and garage.json.
type ZoroBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	dead              bool
	spawnBuffSent     bool
	readyUntilMS      int64
	scatterCount      int
	scatterUntilMS    int64
	spaceCharges      int
	spaceNextChargeMS int64
	marks             map[uint32]int64
	rActiveUntilMS    int64
	rSlotNo           uint8
	reflections       []zoroReflectReq
}

func (z *ZoroBehavior) IsMoveLocked(nowMS int64) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.readyUntilMS > nowMS
}

func (z *ZoroBehavior) OnSpawn(ctx *ActorContext) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.epoch++
	z.dead = false
	z.spawnBuffSent = false
	z.readyUntilMS = 0
	z.scatterCount = 0
	z.scatterUntilMS = 0
	// Preserve spaceCharges and spaceNextChargeMS across death/respawn (matches Python zoro_actions.py:18,28).
	z.marks = make(map[uint32]int64)
	z.rActiveUntilMS = 0
	z.rSlotNo = 10
	z.reflections = nil
}

func (z *ZoroBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	z.mu.Lock()
	z.spawnBuffSent = true
	spCount := int8(z.spaceCharges)
	spNext := uint64(z.spaceNextChargeMS)
	z.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: zrPassiveID, InstID: zrPassiveID, Stacks: 1},
		},
		Cooldowns: []CooldownEvent{
			{SlotNo: 2, SkillID: zrSkillSpace, HasCount: true, Count: spCount, NextChargeMS: spNext},
		},
	}
}

func (z *ZoroBehavior) markLocked(targetID uint32, now int64) []BuffEvent {
	if z.marks == nil {
		z.marks = make(map[uint32]int64)
	}
	z.marks[targetID] = now + 3000
	return []BuffEvent{
		{TargetID: targetID, TemplateID: zrBuffMark1, InstID: zrBuffMark1, Stacks: 1, DurationMS: 3000},
		{TargetID: targetID, TemplateID: zrBuffMark2, InstID: zrBuffMark2, Stacks: 1, DurationMS: 3000},
		{TargetID: targetID, TemplateID: zrBuffMark3, InstID: zrBuffMark3, Stacks: 1, DurationMS: 3000},
	}
}

func (z *ZoroBehavior) interruptLocked(actorID uint32, now int64) ActionResult {
	var res ActionResult
	if z.readyUntilMS > now {
		z.epoch++
		z.readyUntilMS = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: actorID, SkillID: zrSkillE})
	}
	if z.rActiveUntilMS > now {
		z.rActiveUntilMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: zrBuffRBlock, InstID: zrBuffRBlock},
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: zrBuffRBanSpace, InstID: zrBuffRBanSpace},
		)
	}
	return res
}

func zoroScaleCooldown(baseMS uint32, ctx *ActorContext) uint32 {
	if ctx != nil && ctx.CDRPct > 0 && baseMS > 0 {
		factor := 1.0 - ctx.CDRPct
		if factor < 0 {
			factor = 0
		}
		eff := uint32(math.Round(float64(baseMS) * factor))
		if eff < 500 && baseMS >= 500 {
			eff = 500
		}
		return eff
	}
	return baseMS
}

func zoroSpaceRechargeMS(ctx *ActorContext) int64 {
	return int64(zoroScaleCooldown(10000, ctx))
}

func (z *ZoroBehavior) liveAttackPower(ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.PhysAttack > 0 {
			return ctx.PhysAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
			return ctx.Config.Combat.Attack
		}
	}
	return 206.0
}

func (z *ZoroBehavior) counterFireEvent(ctx *ActorContext, destX, destY int16, snapPower float64) FireEvent {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
	ev := FireEvent{
		Template:        zrBulletCounter,
		StartX:          ctx.PosX,
		StartY:          ctx.PosY,
		DestX:           tx,
		DestY:           ty,
		Speed:           960,
		DamageMult:      1.5,
		School:          "physical",
		Piercing:        true,
		ThroughWalls:    true,
		BlockEndsBullet: true,
		SkipStructures:  true, // In-game text: "kiếm khí không gây sát thương lên công trình."
		Reflected:       true,
		PreHitBuffs:     zrMarkBuffs,
	}
	if snapPower > 0 {
		ev.RawOverride = snapPower * 1.5
		ev.RawFixed = true
		ev.DamageMult = 1.0
	}
	return ev
}

func (z *ZoroBehavior) HasBorrowedBasicActive(nowMS int64) bool {
	z.mu.Lock()
	defer z.mu.Unlock()
	return z.scatterCount > 0 && nowMS < z.scatterUntilMS
}

func (z *ZoroBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return kkBasicDart
}

func (z *ZoroBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()

	if z.dead {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	if z.readyUntilMS > now {
		return ActionResult{}
	}
	if slotNo != 10 && slotNo != 3 {
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		if ctx.Bounds.Right > ctx.Bounds.Left &&
			(destX < ctx.Bounds.Left || destX > ctx.Bounds.Right || destY < ctx.Bounds.Top || destY > ctx.Bounds.Bottom) {
			return ActionResult{}
		}
	}
	if ctx.SlotOnCD {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		power := z.liveAttackPower(ctx)
		fireMS := ctx.FireIntervalMS
		if fireMS == 0 {
			if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
				fireMS = uint32(ctx.Config.FireRateMS)
			} else {
				fireMS = 850
			}
		}
		scatter := z.scatterCount > 0 && now < z.scatterUntilMS
		if ctx.IsBorrowed && !scatter {
			return ActionResult{}
		}
		var buffs []BuffEvent
		var swaps []SlotSwapEvent
		if scatter {
			z.scatterCount--
			if z.scatterCount == 0 {
				z.scatterUntilMS = 0
				buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: zrBuffScatter, InstID: zrBuffScatter})
				if ctx.IsBorrowed {
					swaps = append(swaps, SlotSwapEvent{SlotNo: 0, SkillID: zrBasicAttack, PreserveCooldown: true})
				}
			}
		}
		tpl := zrBasicAttack
		cdSkill := zrBasicAttack
		school := "physical"
		shotRange := 336.0
		spd := int16(560)
		maxRaw := power
		if ctx.IsBorrowed {
			tpl = kkBasicDart
			cdSkill = kkBasicDart
			school = "energy"
			shotRange = 408.0
			spd = 583
			if ctx.EnergyAttack > 0 {
				maxRaw = ctx.EnergyAttack
			} else if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
				maxRaw = ctx.Config.Combat.EnergyAtk
			}
		}
		baseAngle := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
		offsets := []float64{0}
		var budget *VolleyBudget
		if scatter {
			offsets = []float64{-15, 0, 15}
			budget = &VolleyBudget{
				MaxRaw:     maxRaw,
				SharedHits: make(map[uint32]bool),
			}
		}
		var fires []FireEvent
		for _, deg := range offsets {
			rad := baseAngle + deg*math.Pi/180.0
			ax := ctx.PosX + int16(math.Round(shotRange*math.Cos(rad)))
			ay := ctx.PosY + int16(math.Round(shotRange*math.Sin(rad)))
			fires = append(fires, FireEvent{
				Template:   tpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ax,
				DestY:      ay,
				Speed:      spd,
				DamageMult: 1.0,
				School:     school,
				Basic:      true,
				Budget:     budget,
			})
		}
		return ActionResult{
			BypassMPCost: ctx.IsBorrowed,
			Buffs:        buffs,
			SlotSwaps:    swaps,
			Fires:        fires,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       cdSkill,
				CooldownMS:    fireMS,
				ExactCooldown: true,
			}},
		}

	case 1:
		// E (351201): prepare_displacement + 50ms windup -> blink 456px (with dynamic DashWalls), rect min(432,dist) x width=96 (HalfWidth=48) 2.07x + 3 scatter shots
		rawDestX, rawDestY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 456, true)
		dashWalls := ctx.DashWalls
		if dashWalls == nil {
			dashWalls = ctx.Walls
		}
		startX, startY := ClearTankLanding(dashWalls, ctx.PosX, ctx.PosY, ctx.PosX, ctx.PosY, ctx.Bounds)
		actorID := ctx.ActorID
		bounds := ctx.Bounds
		z.readyUntilMS = now + 50
		z.epoch++
		ep := z.epoch

		evalBlink := func(liveWalls []WallRect, liveBounds ArenaBounds, controlled bool) ActionResult {
			z.mu.Lock()
			defer z.mu.Unlock()
			if z.epoch != ep || z.dead {
				return ActionResult{}
			}
			if controlled {
				return z.interruptLocked(actorID, time.Now().UnixMilli())
			}
			z.readyUntilMS = 0
			nowExec := time.Now().UnixMilli()
			z.scatterCount = 3
			z.scatterUntilMS = nowExec + 5000

			blinkWalls := liveWalls
			if blinkWalls == nil {
				blinkWalls = dashWalls
			}
			blinkX, blinkY := ClearTankLanding(blinkWalls, startX, startY, rawDestX, rawDestY, liveBounds)
			dist := math.Hypot(float64(blinkX-startX), float64(blinkY-startY))
			if dist > 432 {
				dist = 432
			}
			var areaHits []AreaHitEvent
			if blinkX != startX || blinkY != startY {
				ev := AreaHitEvent{
					Shape:       "rect",
					Template:    zrSkillE,
					StartX:      startX,
					StartY:      startY,
					DestX:       blinkX,
					DestY:       blinkY,
					Radius:      dist,
					HalfWidth:   48, // Python in_strip width=96 -> width/2 = 48
					ExactCenter: true,
					School:      "physical",
					DamageMult:  2.07,
					OnHitBuffs:  []uint32{zrBuffEHitFX},
				}
				if !ctx.IsBorrowed {
					ev.PreHitBuffs = zrMarkBuffs
					ev.OnAreaHitTargets = func(hitTargets []uint32) ActionResult {
						z.mu.Lock()
						defer z.mu.Unlock()
						markNow := time.Now().UnixMilli()
						if z.marks == nil {
							z.marks = make(map[uint32]int64)
						}
						for _, tid := range hitTargets {
							z.marks[tid] = markNow + 3000
						}
						return ActionResult{}
					}
				}
				areaHits = []AreaHitEvent{ev}
			}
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
					TargetID: actorID,
					StartX:   startX,
					StartY:   startY,
					DestX:    blinkX,
					DestY:    blinkY,
				}},
				AreaHits: areaHits,
				Buffs: []BuffEvent{
					{TargetID: actorID, TemplateID: zrBuffScatter, InstID: zrBuffScatter, Stacks: 1, DurationMS: 5000},
					{TargetID: actorID, TemplateID: zrBuffEAS, InstID: zrBuffEAS, Stacks: 1, DurationMS: 2000},
					{TargetID: actorID, TemplateID: zrBuffESpeed, InstID: zrBuffESpeed, Stacks: 1, DurationMS: 2000},
				},
			}
		}

		return ActionResult{
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    startX,
				DestY:    startY,
				Speed:    0,
				MoveType: 5,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       zrSkillE,
				CooldownMS:    zoroScaleCooldown(10000, ctx),
				ExactCooldown: true,
			}},
			Skills: []SkillEvent{{
				Template: zrSkillE,
				TargetID: actorID,
				StartX:   startX,
				StartY:   startY,
				DestX:    rawDestX,
				DestY:    rawDestY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					return evalBlink(dashWalls, bounds, false)
				},
				RunEx: func(live *DelayedContext) ActionResult {
					if live == nil {
						return evalBlink(dashWalls, bounds, false)
					}
					return evalBlink(live.DashWalls, live.Bounds, live.Controlled)
				},
			}},
		}

	case 2:
		// Space (351301): 3 charges (10s*CDR recharge, exact 1500ms interval), piercing through-walls wave 3.22x (-50% structures) + 5% pre-hit missing HP true
		if z.spaceCharges <= 0 || now < z.rActiveUntilMS {
			return ActionResult{}
		}
		z.spaceCharges--
		rechargeMS := zoroSpaceRechargeMS(ctx)
		if z.spaceNextChargeMS == 0 {
			z.spaceNextChargeMS = now + rechargeMS
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       zrSkillSpace,
				CooldownMS:    1500,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(z.spaceCharges),
				NextChargeMS:  uint64(z.spaceNextChargeMS),
			}},
			Fires: []FireEvent{{
				Template:         zrSkillSpace,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            800,
				DamageMult:       3.22,
				School:           "physical",
				Piercing:         true,
				ThroughWalls:     true,
				BlockEndsBullet:  true,
				StructureDmgMult: 0.5, // In-game text: "Sát thương kiếm ba trảm gây lên công trình giảm 50%."
				PreHitBuffs:      zrMarkBuffs,
				PreMissingPct:    0.05,
			}},
		}

	case 3, 10:
		// R (351401): 2s projectile block & S1590/C510 counter window (does NOT grant melee/AOE immunity)
		z.rActiveUntilMS = now + 2000
		z.rSlotNo = slotNo
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       zrSkillR,
				CooldownMS:    zoroScaleCooldown(10000, ctx),
				ExactCooldown: true,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: zrBuffRBlock, InstID: zrBuffRBlock, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: zrBuffRBanSpace, InstID: zrBuffRBanSpace, Stacks: 1, DurationMS: 2000},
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
		if z.dead || (ctx != nil && ctx.AttackerDead) {
			return ActionResult{}
		}
		marked := false
		if ctx != nil && ctx.TargetBuffChecked {
			marked = ctx.TargetHasPassiveMark
		} else if exp, ok := z.marks[targetID]; ok && exp > now {
			marked = true
		}
		if marked {
			buffs := z.markLocked(targetID, now)
			atk := z.liveAttackPower(ctx)
			maxHP := 0.0
			if ctx != nil {
				maxHP = float64(ctx.MaxHP)
				if maxHP <= 0 && ctx.Config != nil {
					maxHP = float64(ctx.Config.HP)
				}
			}
			healPct := 0.016
			if maxHP > 0 && atk > 0 {
				healPct = (atk * 0.25) / maxHP
			}
			rSlot := z.rSlotNo
			if rSlot == 0 {
				rSlot = 10
			}
			res := ActionResult{
				HealSelfMaxPct: healPct,
				Buffs:          buffs,
				CooldownPcts: []CooldownPctEvent{
					{SlotNo: 1, SkillID: zrSkillE, ReduceMS: 500},
					{SlotNo: rSlot, SkillID: zrSkillR, ReduceMS: 500},
				},
			}
			rechargeMS := zoroSpaceRechargeMS(ctx)
			if z.spaceNextChargeMS > 0 && z.spaceCharges < 3 {
				z.spaceNextChargeMS -= 500
				for z.spaceNextChargeMS != 0 && z.spaceNextChargeMS <= now && z.spaceCharges < 3 {
					z.spaceCharges++
					if z.spaceCharges < 3 {
						z.spaceNextChargeMS += rechargeMS
					} else {
						z.spaceNextChargeMS = 0
					}
				}
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:       2,
					SkillID:      zrSkillSpace,
					HasCount:     true,
					Count:        int8(z.spaceCharges),
					NextChargeMS: uint64(z.spaceNextChargeMS),
				})
			}
			return res
		}
	case zrSkillSpace:
		if z.marks == nil {
			z.marks = make(map[uint32]int64)
		}
		z.marks[targetID] = now + 3000
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID:   targetID,
				TemplateID: zrBuffSpSlow,
				InstID:     zrBuffSpSlow,
				Stacks:     1,
				DurationMS: 2000,
			}},
		}
	case zrBulletCounter:
		if z.marks == nil {
			z.marks = make(map[uint32]int64)
		}
		z.marks[targetID] = now + 3000
		return ActionResult{}
	}
	return ActionResult{}
}

// OnProjectileBlocked queues a counter wave when R (351401) blocks a non-reflected projectile.
func (z *ZoroBehavior) OnProjectileBlocked(ctx *ActorContext, attackerID uint32, alreadyReflected bool) ActionResult {
	if ctx == nil || alreadyReflected {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.dead {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	if z.rActiveUntilMS <= now {
		return ActionResult{}
	}
	if ctx.IsBot {
		destX, destY := ctx.TargetX, ctx.TargetY
		if destX == ctx.PosX && destY == ctx.PosY {
			if _, nx, ny, ok := ctx.NearestEnemy(ctx.PosX, ctx.PosY, 600); ok {
				destX, destY = nx, ny
			}
		}
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		return ActionResult{
			Fires: []FireEvent{z.counterFireEvent(ctx, destX, destY, 0)},
		}
	}
	z.reflections = append(z.reflections, zoroReflectReq{
		ExpiresAt: now + 2000,
		Power:     z.liveAttackPower(ctx),
	})
	return ActionResult{
		PrivateFrames: []uint16{1590},
	}
}

// OnReflectReply handles C510 RequestAutoBullet aim replies from client for Zoro R counter waves.
func (z *ZoroBehavior) OnReflectReply(ctx *ActorContext, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.dead || len(z.reflections) == 0 {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	req := z.reflections[0]
	z.reflections = z.reflections[1:]
	if now > req.ExpiresAt || (destX == ctx.PosX && destY == ctx.PosY) {
		return ActionResult{}
	}
	return ActionResult{
		Fires: []FireEvent{z.counterFireEvent(ctx, destX, destY, req.Power)},
	}
}

func (z *ZoroBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	now := time.Now().UnixMilli()
	res := z.interruptLocked(ctx.ActorID, now)
	z.epoch++
	z.dead = true
	z.scatterCount = 0
	z.scatterUntilMS = 0
	z.marks = make(map[uint32]int64)
	return res
}

func (z *ZoroBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || ctx.IsBorrowed {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.dead {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	exp, ok := z.marks[victimID]
	delete(z.marks, victimID)
	marked := false
	if ctx.VictimBuffChecked {
		marked = ctx.VictimHasPassiveMark
	} else {
		marked = ok && exp > now
	}
	if !marked {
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
	if ctx != nil && !ctx.IsBorrowed && !z.spawnBuffSent {
		z.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: zrPassiveID,
			InstID:     zrPassiveID,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	if z.scatterCount > 0 && z.scatterUntilMS > 0 && nowMs >= z.scatterUntilMS {
		z.scatterCount = 0
		z.scatterUntilMS = 0
		if ctx != nil && ctx.IsBorrowed {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: zrBasicAttack, PreserveCooldown: true})
		}
	}
	if ctx != nil && ctx.Controlled {
		intRes := z.interruptLocked(ctx.ActorID, nowMs)
		res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		res.Buffs = append(res.Buffs, intRes.Buffs...)
	}
	spChanged := false
	if ctx == nil || !ctx.IsBorrowed {
		rechargeMS := zoroSpaceRechargeMS(ctx)
		for z.spaceNextChargeMS != 0 && nowMs >= z.spaceNextChargeMS {
			if z.spaceCharges < 3 {
				z.spaceCharges++
				spChanged = true
			}
			if z.spaceCharges < 3 {
				z.spaceNextChargeMS += rechargeMS
			} else {
				z.spaceNextChargeMS = 0
			}
		}
	}
	if spChanged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       2,
			SkillID:      zrSkillSpace,
			HasCount:     true,
			Count:        int8(z.spaceCharges),
			NextChargeMS: uint64(z.spaceNextChargeMS),
		})
	}
	for len(z.reflections) > 0 && nowMs > z.reflections[0].ExpiresAt {
		z.reflections = z.reflections[1:]
	}
	return res
}
