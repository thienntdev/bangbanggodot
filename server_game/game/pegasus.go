package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000035, func() ActorBehavior {
		return &PegasusBehavior{}
	})
}

const (
	pegasusTankID = 10000035

	// Skill IDs
	pegBasicNormal = 309100
	pegSkillE      = 309201
	pegSkillEApp   = 309211
	pegSkillEImp   = 309221
	pegSkillSpace  = 309301
	pegSkillR      = 309401

	// Buff IDs
	pegBuffWardIdle  = 309111 // 3 hit-block wards (out of combat)
	pegBuffWardSkill = 309131 // 3 hit-block wards (5s after skill)
	pegBuffEImpact1  = 309211 // E appear FX (450ms)
	pegBuffEImpact2  = 309214 // E appear FX (200ms)
	pegBuffEImpact3  = 309215 // E appear FX (1000ms)
	pegBuffEStun     = 309222 // E stun (1000ms)
	pegBuffRSlow     = 309402 // R -50% move speed (2s)
)

var pegVanishBuffs = []uint32{309201, 309202, 309203, 309204, 309205, 309206, 309207, 309208, 309209, 309210}

// PegasusBehavior implements Pegasus (10000035) combat logic matching BangBang_Offline/server/pegasus_actions.py.
// Damage school: energy. Resource: no Mana (MP = 0, all skills cost 0 MP).
type PegasusBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch    uint64
	wardCount    int
	combatEndMS  int64
	wardSkillEnd int64

	vanishActive  bool
	vanishStartMS int64

	rCount        int
	rNextChargeMS int64

	spaceReadyUntil  int64
	spaceAssistEndMS int64
	spaceAssists     map[uint32]int64
}

func pegScaledCD(base uint32, cdrPct float64) uint32 {
	if cdrPct <= 0 {
		return base
	}
	v := uint32(math.Round(float64(base) * (1.0 - cdrPct)))
	if v < 500 {
		v = 500
	}
	return v
}

func (p *PegasusBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.castEpoch++
	p.wardCount = 3
	p.combatEndMS = 0
	p.wardSkillEnd = 0
	p.vanishActive = false
	p.vanishStartMS = 0
	p.rCount = 2
	p.rNextChargeMS = 0
	p.spaceReadyUntil = 0
	p.spaceAssistEndMS = 0
	p.spaceAssists = make(map[uint32]int64)
}

func (p *PegasusBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	var buffs []BuffEvent
	for tid := uint32(309101); tid <= 309105; tid++ {
		buffs = append(buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: tid, InstID: tid, Stacks: 1,
		})
	}
	buffs = append(buffs, p.grantWardsLocked(ctx.ActorID, false, now)...)
	return ActionResult{
		Buffs: buffs,
		Cooldowns: []CooldownEvent{{
			SlotNo: 10, SkillID: pegSkillR, CooldownMS: 0, HasCount: true, Count: int8(p.rCount), NextChargeMS: uint64(p.rNextChargeMS),
		}},
	}
}

func (p *PegasusBehavior) grantWardsLocked(actorID uint32, skill bool, now int64) []BuffEvent {
	p.wardCount = 3
	buffs := []BuffEvent{
		{TargetID: actorID, TemplateID: pegBuffWardIdle, InstID: pegBuffWardIdle, Remove: true},
		{TargetID: actorID, TemplateID: pegBuffWardSkill, InstID: pegBuffWardSkill, Remove: true},
	}
	if skill {
		p.wardSkillEnd = now + 5000
		buffs = append(buffs, BuffEvent{
			TargetID: actorID, TemplateID: pegBuffWardSkill, InstID: pegBuffWardSkill, Stacks: 3, DurationMS: 5000,
		})
	} else {
		p.wardSkillEnd = 0
		buffs = append(buffs, BuffEvent{
			TargetID: actorID, TemplateID: pegBuffWardIdle, InstID: pegBuffWardIdle, Stacks: 3,
		})
	}
	return buffs
}

func (p *PegasusBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	if p.vanishActive {
		if slotNo == 1 && now-p.vanishStartMS >= 1000 {
			res := p.appearLocked(ctx, now)
			res.BypassCooldown = true
			res.BypassMPCost = true
			return res
		}
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		p.combatEndMS = now + 5000
		return p.useBasic(ctx)
	case 1:
		return p.useSkillE(ctx, now)
	case 2:
		return p.useSkillSpace(ctx, now)
	case 10:
		return p.useSkillR(ctx, now)
	}
	return ActionResult{}
}

func (p *PegasusBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 408, true)
	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo: 0, SkillID: pegBasicNormal, CooldownMS: ctx.FireIntervalMS, ExactCooldown: true,
		}},
		Fires: []FireEvent{{
			Template:   pegBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      700,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	}
}

func (p *PegasusBehavior) useSkillE(ctx *ActorContext, now int64) ActionResult {
	p.vanishActive = true
	p.vanishStartMS = now
	p.combatEndMS = now + 5000

	var res ActionResult
	res.BypassMPCost = true
	res.ImmuneMS = 3000
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: pegSkillE, CooldownMS: 3000}}
	res.Buffs = p.grantWardsLocked(ctx.ActorID, true, now)
	for _, bid := range pegVanishBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3000,
		})
	}
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 1, SkillID: pegSkillEApp}}
	res.Skills = []SkillEvent{{
		Template: pegSkillE,
		TargetID: ctx.ActorID,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.PosX,
		DestY:    ctx.PosY,
	}}
	return res
}

func (p *PegasusBehavior) appearLocked(ctx *ActorContext, now int64) ActionResult {
	p.vanishActive = false
	p.vanishStartMS = 0

	var res ActionResult
	res.ClearImmune = true
	for _, bid := range pegVanishBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
		})
	}
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: pegBuffEImpact1, InstID: pegBuffEImpact1, Stacks: 1, DurationMS: 450},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: pegBuffEImpact2, InstID: pegBuffEImpact2, Stacks: 1, DurationMS: 200},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: pegBuffEImpact3, InstID: pegBuffEImpact3, Stacks: 1, DurationMS: 1000},
	)
	res.Buffs = append(res.Buffs, p.grantWardsLocked(ctx.ActorID, true, now)...)
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 1, SkillID: pegSkillE}}
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: pegSkillE, CooldownMS: 8000}}
	res.Skills = []SkillEvent{{
		Template: pegSkillEApp,
		TargetID: ctx.ActorID,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.PosX,
		DestY:    ctx.PosY,
	}}

	epoch := p.castEpoch
	res.Delayed = []DelayedAction{{
		DelayMS: 200,
		Run: func() ActionResult {
			p.mu.Lock()
			cancelled := p.castEpoch != epoch
			p.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			return ActionResult{
				AreaHits: []AreaHitEvent{{
					Shape:      "circle",
					Template:   pegSkillEImp,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      ctx.PosX,
					DestY:      ctx.PosY,
					Radius:     144,
					School:     "energy",
					DamageMult: 2.17,
					OnHitBuffs: []uint32{pegBuffEStun},
				}},
			}
		},
	}}
	return res
}

func (p *PegasusBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	epoch := p.castEpoch
	p.combatEndMS = now + 5000
	p.spaceReadyUntil = now + 150
	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := ctx.TargetX, ctx.TargetY
	theta := math.Atan2(float64(destY-startY), float64(destX-startX))

	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: pegSkillSpace, CooldownMS: 20000}}
	res.Buffs = p.grantWardsLocked(ctx.ActorID, true, now)
	res.Skills = []SkillEvent{{
		Template: pegSkillSpace,
		StartX:   startX,
		StartY:   startY,
		DestX:    destX,
		DestY:    destY,
		Ready:    1,
	}}

	res.Delayed = []DelayedAction{{
		DelayMS: 150,
		Run: func() ActionResult {
			p.mu.Lock()
			if p.castEpoch != epoch {
				p.mu.Unlock()
				return ActionResult{}
			}
			p.spaceReadyUntil = 0
			p.spaceAssistEndMS = time.Now().UnixMilli() + 5000
			p.mu.Unlock()

			budget := &VolleyBudget{
				PerTargetDecay: 0.95,
				HitCounts:      make(map[uint32]int),
			}
			var volley ActionResult
			volley.Skills = []SkillEvent{{
				Template: pegSkillSpace,
				StartX:   startX,
				StartY:   startY,
				DestX:    destX,
				DestY:    destY,
			}}
			for idx := 0; idx < 12; idx++ {
				angle := theta + float64(idx)*math.Pi/6.0
				px := startX + int16(math.Round(480.0*math.Cos(angle)))
				py := startY + int16(math.Round(480.0*math.Sin(angle)))
				volley.Fires = append(volley.Fires, FireEvent{
					Template:     pegSkillSpace,
					StartX:       startX,
					StartY:       startY,
					DestX:        px,
					DestY:        py,
					Speed:        600,
					DamageMult:   2.1,
					School:       "energy",
					Piercing:     true,
					ThroughWalls: true,
					Budget:       budget,
				})
			}
			return volley
		},
	}}
	return res
}

func (p *PegasusBehavior) useSkillR(ctx *ActorContext, now int64) ActionResult {
	if p.rCount <= 0 {
		return ActionResult{}
	}
	p.combatEndMS = now + 5000
	p.rCount--
	if p.rNextChargeMS == 0 {
		p.rNextChargeMS = now + int64(pegScaledCD(6000, ctx.CDRPct))
	}

	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 600, true)
	cdMS := uint32(3000)
	if p.rCount == 0 && p.rNextChargeMS > now {
		cdMS = uint32(p.rNextChargeMS - now)
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo: 10, SkillID: pegSkillR, CooldownMS: cdMS,
			HasCount: true, Count: int8(p.rCount), NextChargeMS: uint64(p.rNextChargeMS),
		}},
		Buffs: p.grantWardsLocked(ctx.ActorID, true, now),
		Fires: []FireEvent{{
			Template:     pegSkillR,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        destX,
			DestY:        destY,
			Speed:        800,
			DamageMult:   2.26,
			School:       "energy",
			Piercing:     true,
			ThroughWalls: true,
		}},
	}
}

func (p *PegasusBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	p.mu.Lock()
	now := time.Now().UnixMilli()
	p.combatEndMS = now + 5000
	if template == pegSkillSpace {
		if p.spaceAssists == nil {
			p.spaceAssists = make(map[uint32]int64)
		}
		p.spaceAssists[targetID] = now + 5000
		p.spaceAssistEndMS = now + 5000
	}
	p.mu.Unlock()

	if template == pegSkillR {
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: pegBuffRSlow, InstID: pegBuffRSlow, Stacks: 1, DurationMS: 2000,
			}},
		}
	}
	return ActionResult{}
}

func (p *PegasusBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	res.Buffs = p.grantWardsLocked(ctx.ActorID, false, now)
	assistMatch := p.spaceAssists[victimID] > now || (len(p.spaceAssists) == 0 && p.spaceAssistEndMS > now)
	if assistMatch {
		delete(p.spaceAssists, victimID)
		p.spaceAssistEndMS = 0
		res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: pegSkillE, CooldownMS: 0}}
	}
	return res
}

func (p *PegasusBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.Killed {
		p.castEpoch++
		p.spaceReadyUntil = 0
		p.vanishActive = false
		p.wardCount = 0
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: pegSkillSpace}},
		}
	}

	if damage > 0 {
		p.combatEndMS = now + 5000
		if p.wardCount > 0 {
			p.wardCount--
			var res ActionResult
			if p.wardCount == 0 {
				res.Buffs = []BuffEvent{
					{TargetID: ctx.ActorID, TemplateID: pegBuffWardIdle, InstID: pegBuffWardIdle, Remove: true},
					{TargetID: ctx.ActorID, TemplateID: pegBuffWardSkill, InstID: pegBuffWardSkill, Remove: true},
				}
			}
			return res
		}
	}
	return ActionResult{}
}

func (p *PegasusBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult

	// 0. CC interrupt during Space 150ms windup
	if ctx.Controlled && p.spaceReadyUntil > 0 && nowMS < p.spaceReadyUntil {
		p.castEpoch++
		p.spaceReadyUntil = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: pegSkillSpace})
	}

	// 1. Auto-appear E after 3000ms vanish
	if p.vanishActive && nowMS-p.vanishStartMS >= 3000 {
		app := p.appearLocked(ctx, nowMS)
		if app.ClearImmune {
			res.ClearImmune = true
		}
		res.Buffs = append(res.Buffs, app.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, app.SlotSwaps...)
		res.Cooldowns = append(res.Cooldowns, app.Cooldowns...)
		res.Skills = append(res.Skills, app.Skills...)
		res.Delayed = append(res.Delayed, app.Delayed...)
	}

	// 2. Out of combat 5000ms -> restore 3 wards
	if p.combatEndMS > 0 && nowMS >= p.combatEndMS {
		p.combatEndMS = 0
		res.Buffs = append(res.Buffs, p.grantWardsLocked(ctx.ActorID, false, nowMS)...)
	}

	// 3. R charge recharge (max 2, every 6000ms scaled by CDR)
	if p.rNextChargeMS > 0 && nowMS >= p.rNextChargeMS {
		stepMS := int64(pegScaledCD(6000, ctx.CDRPct))
		recharged := false
		for p.rCount < 2 && nowMS >= p.rNextChargeMS {
			p.rCount++
			p.rNextChargeMS += stepMS
			recharged = true
		}
		if p.rCount >= 2 {
			p.rNextChargeMS = 0
		}
		if recharged {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo: 10, SkillID: pegSkillR, CooldownMS: 0,
				HasCount: true, Count: int8(p.rCount), NextChargeMS: uint64(p.rNextChargeMS),
			})
		}
	}

	return res
}
