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
	grootBuffRegrowth     = 416102 // 2% MaxHP heal per 1s for 3s
	grootBuffPassiveFX    = 416104 // passive proc FX (800ms)
	grootBuffPassiveDef   = 416105 // +25% armor/energy def (3s)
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
)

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
	g.drainActive = false
	g.drainEndMS = 0
	g.drainNextMS = 0
	g.drainTicks = 0
}

func (g *GrootBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		return g.useBasic(ctx)
	case 1:
		return g.useSkillE(ctx)
	case 2:
		return g.useSkillSpace(ctx)
	case 10:
		return g.useSkillR(ctx, now)
	}
	return ActionResult{}
}

func (g *GrootBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 336, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   grootBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      600,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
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

func (g *GrootBehavior) useSkillE(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 480, false)
	dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
	durMS := int(math.Round(dist * 1000.0 / 800.0))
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
			Template:   grootSkillE,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      800,
			DamageMult: 0.01, // explosion carries the 1.89x energy payload
			School:     "energy",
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

func (g *GrootBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 360, false)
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
	}}

	res.Delayed = []DelayedAction{{
		DelayMS: 1000,
		Run: func() ActionResult {
			g.mu.Lock()
			cancelled := g.castEpoch != epoch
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
			}}
			open.HealSelfMaxPct = 0.10 // ~1.95 * EnergyAtk (448 HP)
			open.Buffs = []BuffEvent{{
				TargetID: actorID, TemplateID: grootBuffFieldAllyDef, InstID: grootBuffFieldAllyDef, Stacks: 1, DurationMS: 1500,
			}}
			open.AreaHits = []AreaHitEvent{{
				Shape:      "circle",
				Template:   grootSkillField,
				StartX:     destX,
				StartY:     destY,
				DestX:      destX,
				DestY:      destY,
				Radius:     264,
				School:     "energy",
				DamageMult: 2.47,
				OnHitBuffs: []uint32{grootBuffFieldHitFX},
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
							Buffs: []BuffEvent{
								{TargetID: actorID, TemplateID: grootBuffFieldSpd, InstID: grootBuffFieldSpd, Stacks: 1, DurationMS: 550},
								{TargetID: actorID, TemplateID: grootBuffFieldAtkSpd, InstID: grootBuffFieldAtkSpd, Stacks: 1, DurationMS: 550},
								{TargetID: actorID, TemplateID: grootBuffFieldCDR, InstID: grootBuffFieldCDR, Stacks: 1, DurationMS: 550},
							},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   grootSkillField,
								StartX:     destX,
								StartY:     destY,
								DestX:      destX,
								DestY:      destY,
								Radius:     264,
								School:     "energy",
								DamageMult: 0.01,
								OnHitBuffs: []uint32{grootBuffFieldDebuff, grootBuffFieldMark},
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

func (g *GrootBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != grootSkillE {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.eExploded[g.eCastGen] {
		return ActionResult{}
	}
	g.eExploded[g.eCastGen] = true
	return g.explodeELocked(ctx, ctx.TargetX, ctx.TargetY)
}

func (g *GrootBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if ctx.Killed {
		g.castEpoch++
		g.drainActive = false
		g.regrowthTicks = 0
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: grootSkillR, CooldownMS: 8000}},
		}
	}

	if damage <= 0 {
		return ActionResult{}
	}
	g.estHP -= damage
	if g.estHP < 0 {
		g.estHP = 0
	}

	now := time.Now().UnixMilli()
	maxHP := grootMaxHP()
	if float64(g.estHP) >= float64(maxHP)*0.80 || now < g.passiveReadyAt {
		return ActionResult{}
	}

	g.passiveReadyAt = now + 10000
	g.regrowthTicks = 3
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
			{TargetID: ctx.ActorID, TemplateID: grootBuffRegrowth, InstID: grootBuffRegrowth, Stacks: 1, DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: grootBuffPassiveFX, InstID: grootBuffPassiveFX, Stacks: 1, DurationMS: 800},
			{TargetID: ctx.ActorID, TemplateID: grootBuffPassiveDef, InstID: grootBuffPassiveDef, Stacks: 1, DurationMS: 3000},
		},
	}
}

func (g *GrootBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	var res ActionResult

	// 1. Passive regrowth ticks (2% MaxHP every 1s x 3)
	if g.regrowthTicks > 0 && nowMS >= g.regrowthNextMS {
		g.regrowthTicks--
		g.regrowthNextMS += 1000
		res.HealSelfMaxPct += 0.02
		maxHP := grootMaxHP()
		g.estHP += int32(math.Round(float64(maxHP) * 0.02))
		if g.estHP > maxHP {
			g.estHP = maxHP
		}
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
			Shape:      "circle",
			Template:   grootSkillRDrain,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     192,
			School:     "energy",
			DamageMult: 0.42,
			OnHitBuffs: []uint32{grootBuffStealDef, grootBuffStealAtk},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					HealSelfMaxPct: 0.013 * float64(hitCount), // ~0.26 * EnergyAtk (60 HP) per hit
					Buffs: []BuffEvent{
						{TargetID: actorID, TemplateID: grootBuffBorrowDef, InstID: grootBuffBorrowDef, Stacks: 1, DurationMS: 2000},
						{TargetID: actorID, TemplateID: grootBuffBorrowAtk, InstID: grootBuffBorrowAtk, Stacks: 1, DurationMS: 2000},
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

	return res
}
