package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000002, func() ActorBehavior {
		return &GrootBehavior{}
	})
}

const (
	grootTankID = 10000002

	// Skill IDs
	grootBasicNormal = 416100
	grootPassiveCast = 416111
	grootSkillE      = 416201
	grootSkillEArea  = 416204
	grootSkillSpace  = 416301
	grootSkillField  = 416311
	grootSkillR      = 416401
	grootSkillRDrain = 416411

	// Buff IDs
	grootBuffPassive      = 416101 // passive trigger
	grootBuffRegrowth     = 416102 // 2% MaxHP heal per 1s for 5s
	grootBuffPassiveFX    = 416104 // passive proc FX (800ms)
	grootBuffPassiveDef   = 416105 // +25% move speed (5s)
	grootBuffESilence     = 416202 // silence (1s)
	grootBuffESlow        = 416203 // -50% move speed (1.5s)
	grootBuffFieldAllyDef = 416313 // ally shield/defense (1.5s)
	grootBuffFieldHitFX   = 416315 // enemy field open FX (1s)
	grootBuffFieldSpd     = 416321 // ally +25% move speed (550ms)
	grootBuffFieldAtkSpd  = 416322 // ally +25% attack speed (550ms)
	grootBuffFieldDebuff  = 416323 // enemy field tick FX (550ms)
	grootBuffFieldMark    = 416324 // enemy movement tracking mark (2s)
	grootBuffFieldCDR     = 416325 // ally +25% proj speed/CD (550ms)
	grootBuffRAura        = 416401 // R drain aura (5s)
	grootBuffRSpeed       = 416402 // R +25% move speed (5s)
	grootBuffRLock        = 416403 // lock recast R while active
	grootBuffBorrowDef    = 416412 // +5%/stack Armor & EnergyDef (2s)
	grootBuffBorrowAtk    = 416413 // +5%/stack Attack & EnergyAtk (2s)
	grootBuffStealDef     = 416415 // -5%/stack Armor & EnergyDef (2s)
	grootBuffStealAtk     = 416416 // -5%/stack Attack & EnergyAtk (2s)
	grootBuffREndFX       = 416421 // R end FX (3s)
	grootBuffMoveStage1   = 416341 // Space movement stage 1 (90px)
	grootBuffMoveStage2   = 416342 // Space movement stage 2 (180px)
	grootBuffMoveStage3   = 416343 // Space movement stage 3 (270px)
	grootBuffMoveSilence  = 416351 // Space 360px punishment: silence 2s
	grootBuffMoveSlow     = 416352 // Space 360px punishment: 100% decaying slow 2s
)

type grootMoveStep struct {
	atMS int64
	dist float64
}

type grootMoveMark struct {
	lastX float64
	lastY float64
	endMS int64
	steps []grootMoveStep
	stage int
	done  bool
}

// GrootBehavior implements Groot (10000002) combat logic matching BangBang_Offline/server/groot_actions.py.
// Damage school: energy (except true damage on Space movement penalty). Resource: no Mana (MP = 0).
type GrootBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch      uint64
	passiveReadyAt int64
	estHP          int32
	regrowthTicks  int
	regrowthNextMS int64

	eCastGen  uint64
	eExploded map[uint64]bool

	fieldObjIDs map[uint32]int64 // active Space field scene object ID -> expireAtMS
	fieldActive bool
	fieldX      int16
	fieldY      int16
	fieldEndMS  int64
	fieldMarks  map[uint32]*grootMoveMark

	drainActive bool
	drainEndMS  int64
	drainNextMS int64
	drainTicks  int
}

func grootMaxHP() int32 {
	if base, ok := tankBaseStatsTable[grootTankID]; ok && base.HP > 0 {
		return base.HP
	}
	return 4510
}

func (g *GrootBehavior) OnSpawn(ctx *ActorContext) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.castEpoch++
	g.passiveReadyAt = 0
	g.estHP = grootMaxHP()
	g.regrowthTicks = 0
	g.regrowthNextMS = 0
	g.eCastGen++
	g.eExploded = make(map[uint64]bool)
	g.fieldObjIDs = make(map[uint32]int64)
	g.fieldActive = false
	g.fieldMarks = make(map[uint32]*grootMoveMark)
	g.drainActive = false
	g.drainEndMS = 0
	g.drainNextMS = 0
	g.drainTicks = 0
}

func (g *GrootBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: grootBuffPassive, InstID: grootBuffPassive, Stacks: 1,
		}},
	}
}

func (g *GrootBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		return g.useBasic(ctx, targetX, targetY)
	case 1:
		return g.useSkillE(ctx, targetX, targetY)
	case 2:
		return g.useSkillSpace(ctx, targetX, targetY)
	case 10:
		return g.useSkillR(ctx, now)
	}
	return ActionResult{}
}

func (g *GrootBehavior) useBasic(ctx *ActorContext, targetX, targetY int16) ActionResult {
	if targetX == ctx.PosX && targetY == ctx.PosY {
		return ActionResult{}
	}
	fireCD := uint32(900)
	if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
		fireCD = uint32(ctx.Config.FireRateMS)
	}
	destX, destY := Aimed(ctx.PosX, ctx.PosY, targetX, targetY, 336, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   grootBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      560, // XML 416100: FlyRange 336 / LifeTime 600ms = 560 px/s
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
		Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: grootBasicNormal, CooldownMS: fireCD}},
	}
}

func (g *GrootBehavior) explodeELocked(ctx *ActorContext, x, y int16) ActionResult {
	return ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   grootSkillE,
			StartX:     x,
			StartY:     y,
			DestX:      x,
			DestY:      y,
			Radius:     168,
			School:     "energy",
			DamageMult: 1.89,
			OnHitBuffs: []uint32{grootBuffESilence, grootBuffESlow},
		}},
		Objects: []ObjectEvent{{
			Template:        grootSkillEArea,
			PosX:            x,
			PosY:            y,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          800,
			DestroyOnExpire: true,
		}},
	}
}

func (g *GrootBehavior) useSkillE(ctx *ActorContext, targetX, targetY int16) ActionResult {
	if targetX == ctx.PosX && targetY == ctx.PosY {
		return ActionResult{}
	}
	if math.Hypot(float64(targetX-ctx.PosX), float64(targetY-ctx.PosY)) > 480 {
		return ActionResult{}
	}
	destX, destY := Aimed(ctx.PosX, ctx.PosY, targetX, targetY, 480, false)
	if len(ctx.Walls) > 0 {
		if hit, frac := SegmentHitsWall(ctx.Walls, float64(ctx.PosX), float64(ctx.PosY), float64(destX), float64(destY)); hit && frac > 0 && frac < 1 {
			destX = int16(math.Round(float64(ctx.PosX) + float64(destX-ctx.PosX)*frac))
			destY = int16(math.Round(float64(ctx.PosY) + float64(destY-ctx.PosY)*frac))
		}
	}
	dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
	durMS := int(math.Round(dist * 1000.0 / 600.0))
	if durMS < 50 {
		durMS = 50
	}

	g.eCastGen++
	gen := g.eCastGen
	epoch := g.castEpoch

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: grootSkillE, CooldownMS: 6000}},
		Fires: []FireEvent{{
			Template:     grootSkillE,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        destX,
			DestY:        destY,
			Speed:        600, // XML 416201: FlyRange 480 / LifeTime 800ms = 600 px/s (Python: 600)
			DamageMult:   0.01, // visual projectile; explosion carries 1.89x energy payload
			School:       "energy",
			IgnoreActors: true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: durMS,
			Run: func() ActionResult {
				g.mu.Lock()
				defer g.mu.Unlock()
				if g.castEpoch != epoch || g.eExploded[gen] {
					return ActionResult{}
				}
				g.eExploded[gen] = true
				return g.explodeELocked(ctx, destX, destY)
			},
		}},
	}
}

func (g *GrootBehavior) useSkillSpace(ctx *ActorContext, targetX, targetY int16) ActionResult {
	if math.Hypot(float64(targetX-ctx.PosX), float64(targetY-ctx.PosY)) > 360 {
		return ActionResult{}
	}
	destX, destY := Aimed(ctx.PosX, ctx.PosY, targetX, targetY, 360, false)
	epoch := g.castEpoch
	actorID := ctx.ActorID
	camp := ctx.Camp

	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: grootSkillSpace, CooldownMS: 30000}}
	res.Skills = []SkillEvent{{
		Template: grootSkillSpace,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    destX,
		DestY:    destY,
	}}
	res.Objects = []ObjectEvent{{
		Template:        grootSkillSpace,
		PosX:            destX,
		PosY:            destY,
		Camp:            camp,
		OwnerID:         actorID,
		LifeMS:          1000,
		DestroyOnExpire: true,
		OnSpawned: func(objID uint32) {
			g.mu.Lock()
			if g.fieldObjIDs == nil {
				g.fieldObjIDs = make(map[uint32]int64)
	g.fieldActive = false
	g.fieldMarks = make(map[uint32]*grootMoveMark)
			}
			g.fieldObjIDs[objID] = time.Now().UnixMilli() + 1000
			g.mu.Unlock()
		},
	}}

	res.Delayed = []DelayedAction{{
		DelayMS: 1000,
		Run: func() ActionResult {
			g.mu.Lock()
			cancelled := g.castEpoch != epoch
			if !cancelled {
				g.fieldActive = true
				g.fieldX = destX
				g.fieldY = destY
				g.fieldEndMS = time.Now().UnixMilli() + 4000
				g.fieldMarks = make(map[uint32]*grootMoveMark)
			}
			g.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			var open ActionResult
			open.Objects = []ObjectEvent{{
				Template:        grootSkillField,
				PosX:            destX,
				PosY:            destY,
				Camp:            camp,
				OwnerID:         actorID,
				LifeMS:          4000,
				DestroyOnExpire: true,
				OnSpawned: func(objID uint32) {
					g.mu.Lock()
					if g.fieldObjIDs == nil {
						g.fieldObjIDs = make(map[uint32]int64)
	g.fieldActive = false
	g.fieldMarks = make(map[uint32]*grootMoveMark)
					}
					g.fieldObjIDs[objID] = time.Now().UnixMilli() + 4000
					g.mu.Unlock()
				},
			}}
			open.AreaHits = []AreaHitEvent{{
				Shape:              "circle",
				Template:           grootSkillField,
				StartX:             destX,
				StartY:             destY,
				DestX:              destX,
				DestY:              destY,
				Radius:             264,
				School:             "energy",
				DamageMult:         2.47,
				OnHitBuffs:         []uint32{grootBuffFieldHitFX},
				StripEnemyDefenses: true,
				AllyHealMult:       1.95,
				AllyBuffs:          []uint32{grootBuffFieldAllyDef},
			}}

			for offset := 500; offset <= 4000; offset += 500 {
				open.Delayed = append(open.Delayed, DelayedAction{
					DelayMS: offset,
					Run: func() ActionResult {
						g.mu.Lock()
						cancelledTick := g.castEpoch != epoch
						g.mu.Unlock()
						if cancelledTick {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:              "circle",
								Template:           grootSkillField,
								StartX:             destX,
								StartY:             destY,
								DestX:              destX,
								DestY:              destY,
								Radius:             264,
								School:             "energy",
								NoDamage:           true,
								OnHitBuffs:         []uint32{grootBuffFieldDebuff, grootBuffFieldMark},
								StripEnemyDefenses: true,
								AllyBuffs:          []uint32{grootBuffFieldSpd, grootBuffFieldAtkSpd, grootBuffFieldCDR},
							}},
						}
					},
				})
			}
			return open
		},
	}}

	return res
}

func (g *GrootBehavior) useSkillR(ctx *ActorContext, now int64) ActionResult {
	if g.drainActive {
		return ActionResult{}
	}
	g.drainActive = true
	g.drainEndMS = now + 5000
	g.drainNextMS = now + 500
	g.drainTicks = 0

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: grootSkillR, CooldownMS: 5000}},
		Skills: []SkillEvent{{
			Template: grootSkillR,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: grootBuffRAura, InstID: grootBuffRAura, Stacks: 1, DurationMS: 5000},
			{TargetID: ctx.ActorID, TemplateID: grootBuffRSpeed, InstID: grootBuffRSpeed, Stacks: 1, DurationMS: 5000},
			{TargetID: ctx.ActorID, TemplateID: grootBuffRLock, InstID: grootBuffRLock, Stacks: 1, DurationMS: 5000},
		},
	}
}

func (g *GrootBehavior) syncHPLocked(ctx *ActorContext) int32 {
	maxHP := grootMaxHP()
	if ctx != nil {
		if ctx.MaxHP > 0 {
			maxHP = ctx.MaxHP
		}
		if ctx.HP > 0 {
			g.estHP = ctx.HP
		}
		for _, a := range ctx.Actors {
			if a.ID == ctx.ActorID && a.MaxHP > 0 {
				maxHP = a.MaxHP
				if a.HP > 0 {
					g.estHP = a.HP
				}
				break
			}
		}
	}
	return maxHP
}

func (g *GrootBehavior) triggerPassiveLocked(ctx *ActorContext, now int64, maxHP int32) ActionResult {
	g.passiveReadyAt = now + 8000
	g.regrowthTicks = 5
	g.regrowthNextMS = now + 1000
	healImmediate := int32(math.Round(float64(maxHP) * 0.05))
	g.estHP += healImmediate
	if g.estHP > maxHP {
		g.estHP = maxHP
	}

	return ActionResult{
		CleanseCC:      true,
		HealSelfMaxPct: 0.05,
		Skills: []SkillEvent{{
			Template: grootPassiveCast,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: grootBuffRegrowth, InstID: grootBuffRegrowth, Stacks: 1, DurationMS: 5000},
			{TargetID: ctx.ActorID, TemplateID: grootBuffPassiveFX, InstID: grootBuffPassiveFX, Stacks: 1, DurationMS: 800},
			{TargetID: ctx.ActorID, TemplateID: grootBuffPassiveDef, InstID: grootBuffPassiveDef, Stacks: 1, DurationMS: 5000},
		},
	}
}

func (g *GrootBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if ctx.Killed {
		wasDrain := g.drainActive
		g.castEpoch++
		g.drainActive = false
		g.regrowthTicks = 0
		now := time.Now().UnixMilli()
		var res ActionResult
		for objID, expMS := range g.fieldObjIDs {
			if expMS > now {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:          true,
					DestroyOnExpire: true,
					ObjectID:        objID,
				})
			}
		}
		g.fieldObjIDs = make(map[uint32]int64)
	g.fieldActive = false
	g.fieldMarks = make(map[uint32]*grootMoveMark)
		if wasDrain {
			res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: grootSkillR, CooldownMS: 8000}}
		}
		return res
	}

	if damage <= 0 {
		return ActionResult{}
	}
	g.estHP -= damage
	if g.estHP < 0 {
		g.estHP = 0
	}

	now := time.Now().UnixMilli()
	maxHP := g.syncHPLocked(ctx)
	if g.estHP >= maxHP || now < g.passiveReadyAt {
		return ActionResult{}
	}
	return g.triggerPassiveLocked(ctx, now, maxHP)
}

func (g *GrootBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	var res ActionResult
	maxHP := g.syncHPLocked(ctx)

	// 1. Passive regrowth ticks (2% MaxHP every 1s x 5) & auto-proc every 8s when not full HP
	if g.regrowthTicks > 0 && nowMS >= g.regrowthNextMS {
		g.regrowthTicks--
		g.regrowthNextMS += 1000
		res.HealSelfMaxPct += 0.02
		g.estHP += int32(math.Round(float64(maxHP) * 0.02))
		if g.estHP > maxHP {
			g.estHP = maxHP
		}
	}
	if g.estHP > 0 && g.estHP < maxHP && g.passiveReadyAt > 0 && nowMS >= g.passiveReadyAt {
		pRes := g.triggerPassiveLocked(ctx, nowMS, maxHP)
		res.CleanseCC = res.CleanseCC || pRes.CleanseCC
		res.HealSelfMaxPct += pRes.HealSelfMaxPct
		res.Skills = append(res.Skills, pRes.Skills...)
		res.Buffs = append(res.Buffs, pRes.Buffs...)
	}

	// 2. R drain ticks (every 500ms up to 10 ticks over 5000ms)
	if g.drainActive && nowMS >= g.drainNextMS {
		g.drainTicks++
		g.drainNextMS += 500
		actorID := ctx.ActorID

		res.Skills = append(res.Skills, SkillEvent{
			Template: grootSkillRDrain,
			TargetID: actorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                    "circle",
			Template:                 grootSkillRDrain,
			StartX:                   ctx.PosX,
			StartY:                   ctx.PosY,
			DestX:                    ctx.PosX,
			DestY:                    ctx.PosY,
			Radius:                   192,
			School:                   "energy",
			DamageMult:               0.42,
			HealPowerMult:            0.26,
			RequireHPLossForCallback: true,
			OnHitBuffs:               []uint32{grootBuffStealDef, grootBuffStealAtk},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{
						{TargetID: actorID, TemplateID: grootBuffBorrowDef, InstID: grootBuffBorrowDef, Stacks: 0, DurationMS: 2000},
						{TargetID: actorID, TemplateID: grootBuffBorrowAtk, InstID: grootBuffBorrowAtk, Stacks: 0, DurationMS: 2000},
					},
				}
			},
		})

		if g.drainTicks >= 10 || nowMS >= g.drainEndMS {
			g.drainActive = false
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: actorID, TemplateID: grootBuffRLock, InstID: grootBuffRLock, Remove: true},
				BuffEvent{TargetID: actorID, TemplateID: grootBuffREndFX, InstID: grootBuffREndFX, Stacks: 1, DurationMS: 3000},
			)
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: grootSkillR, CooldownMS: 8000})
		}
	}

	// 3. Space field 360px movement punishment (25% CurrentHP True Damage + silence/slow)
	if g.fieldActive || len(g.fieldMarks) > 0 {
		if g.fieldActive && nowMS > g.fieldEndMS {
			g.fieldActive = false
		}
		for _, a := range ctx.Actors {
			if a.ID == ctx.ActorID || a.Camp == ctx.Camp || !a.Alive {
				delete(g.fieldMarks, a.ID)
				continue
			}
			inField := g.fieldActive && math.Hypot(float64(a.X-g.fieldX), float64(a.Y-g.fieldY)) <= 264
			mk := g.fieldMarks[a.ID]
			if inField && (mk == nil || (nowMS > mk.endMS && !mk.done)) {
				mk = &grootMoveMark{lastX: float64(a.X), lastY: float64(a.Y), endMS: nowMS + 2000}
				g.fieldMarks[a.ID] = mk
			} else if inField && mk != nil && !mk.done {
				mk.endMS = nowMS + 2000
			}
			if mk == nil || mk.done {
				continue
			}
			if nowMS > mk.endMS {
				delete(g.fieldMarks, a.ID)
				continue
			}
			d := math.Hypot(float64(a.X)-mk.lastX, float64(a.Y)-mk.lastY)
			if d > 0 {
				mk.steps = append(mk.steps, grootMoveStep{atMS: nowMS, dist: d})
			}
			mk.lastX, mk.lastY = float64(a.X), float64(a.Y)
			kept := mk.steps[:0]
			total := 0.0
			for _, st := range mk.steps {
				if st.atMS > nowMS-2000 {
					kept = append(kept, st)
					total += st.dist
				}
			}
			mk.steps = kept
			stage := int(total / 90.0)
			if stage > 3 {
				stage = 3
			}
			if stage != mk.stage {
				for _, tid := range []uint32{grootBuffMoveStage1, grootBuffMoveStage2, grootBuffMoveStage3} {
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: a.ID, TemplateID: tid, InstID: tid, Remove: true})
				}
				if stage > 0 {
					tid := uint32(416340 + stage)
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: a.ID, TemplateID: tid, InstID: tid, Stacks: 1, DurationMS: 2000})
				}
				mk.stage = stage
			}
			if total >= 360 {
				mk.done = true
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: a.ID, TemplateID: grootBuffMoveSilence, InstID: grootBuffMoveSilence, Stacks: 1, DurationMS: 2000},
					BuffEvent{TargetID: a.ID, TemplateID: grootBuffMoveSlow, InstID: grootBuffMoveSlow, Stacks: 1, DurationMS: 2000},
				)
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:            "circle",
					Template:         grootSkillField,
					StartX:           a.X,
					StartY:           a.Y,
					DestX:            a.X,
					DestY:            a.Y,
					Radius:           32,
					School:           "true",
					TargetID:         a.ID,
					TargetCurrentPct: 0.25,
				})
			}
		}
	}

	return res
}
