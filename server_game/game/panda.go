package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000003, func() ActorBehavior {
		return &PandaBehavior{}
	})
}

const (
	pandaTankID = 10000003

	// Skill IDs
	pandaBasicNormal  = 301100
	pandaSkillE       = 301201
	pandaSkillSpace   = 301301
	pandaSkillReflect = 301331
	pandaSkillR       = 301401

	// Buff IDs
	pandaBuffShield    = 301201 // 15% MaxHP shield (4s)
	pandaBuffEStun     = 301204 // E stun (500ms)
	pandaBuffSpaceSlow = 301302 // Space initial -50% slow (2s)
	pandaBuffAura1     = 301303 // Space damage aura (5s)
	pandaBuffAuraRefl  = 301305 // Space reflect trigger (5s)
	pandaBuffAuraLock  = 301306 // lock Space recast while active (5s)
	pandaBuffAuraSlow  = 301312 // Space tick -25% slow (stackable, 300ms)
	pandaBuffRRoll     = 301403 // R rolling state (1s)
	pandaBuffRStun     = 301411 // R stun (1s)
	pandaBuffRSlow     = 301412 // R -50% decaying slow (2s)
)

// PandaBehavior implements Panda / Po (10000003) combat logic matching BangBang_Offline/server/panda_actions.py.
// Damage school: physical. Resource: no Mana (MP = 0, all skills cost 0 MP).
type PandaBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch uint64

	auraActive bool
	auraEndMS  int64
	auraNextMS int64
	auraTicks  int
}

func (p *PandaBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.castEpoch++
	p.auraActive = false
	p.auraEndMS = 0
	p.auraNextMS = 0
	p.auraTicks = 0
}

func (p *PandaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	switch slotNo {
	case 0:
		return p.useBasic(ctx)
	case 1:
		return p.useSkillE(ctx)
	case 2:
		return p.useSkillSpace(ctx)
	case 10:
		return p.useSkillR(ctx)
	}
	return ActionResult{}
}

func (p *PandaBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 336, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   pandaBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      600,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
	}
}

func (p *PandaBehavior) useSkillE(ctx *ActorContext) ActionResult {
	epoch := p.castEpoch
	actorID := ctx.ActorID
	posX, posY := ctx.PosX, ctx.PosY

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: pandaSkillE, CooldownMS: 8000}},
		Skills: []SkillEvent{{
			Template: pandaSkillE,
			TargetID: actorID,
			StartX:   posX,
			StartY:   posY,
			DestX:    posX,
			DestY:    posY,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				p.mu.Lock()
				cancelled := p.castEpoch != epoch
				p.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					CleanseCC: true,
					Skills: []SkillEvent{{
						Template: pandaSkillE,
						TargetID: actorID,
						StartX:   posX,
						StartY:   posY,
						DestX:    posX,
						DestY:    posY,
					}},
					Buffs: []BuffEvent{{
						TargetID: actorID, TemplateID: pandaBuffShield, InstID: pandaBuffShield, Stacks: 1, DurationMS: 4000,
					}},
					Shields: []ShieldEvent{{TargetID: actorID, MaxHPPct: 0.15}},
					AreaHits: []AreaHitEvent{{
						Shape:        "circle",
						Template:     pandaSkillE,
						StartX:       posX,
						StartY:       posY,
						DestX:        posX,
						DestY:        posY,
						Radius:       192,
						School:       "physical",
						DamageMult:   1.57,
						OnHitBuffs:   []uint32{pandaBuffEStun},
						PushTargets:  true,
						PushDestX:    posX,
						PushDestY:    posY,
						PushSpeed:    960,
						PushMoveType: 5,
					}},
				}
			},
		}},
	}
}

func (p *PandaBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	if p.auraActive {
		return ActionResult{}
	}
	epoch := p.castEpoch
	actorID := ctx.ActorID
	startX, startY := ctx.PosX, ctx.PosY
	intendedX, intendedY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 336, false)
	destX, destY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: pandaSkillSpace, CooldownMS: 20000}},
		Skills: []SkillEvent{{
			Template: pandaSkillSpace,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				p.mu.Lock()
				if p.castEpoch != epoch {
					p.mu.Unlock()
					return ActionResult{}
				}
				tNow := time.Now().UnixMilli()
				p.auraActive = true
				p.auraEndMS = tNow + 5000
				p.auraNextMS = tNow + 250
				p.auraTicks = 0
				p.mu.Unlock()

				return ActionResult{
					Moves: []MoveEvent{{
						TargetID: actorID,
						DestX:    destX,
						DestY:    destY,
						Speed:    0,
						MoveType: 5,
					}},
					Skills: []SkillEvent{{
						Template: pandaSkillSpace,
						StartX:   startX,
						StartY:   startY,
						DestX:    destX,
						DestY:    destY,
					}},
					Buffs: []BuffEvent{
						{TargetID: actorID, TemplateID: pandaBuffAura1, InstID: pandaBuffAura1, Stacks: 1, DurationMS: 5000},
						{TargetID: actorID, TemplateID: pandaBuffAuraRefl, InstID: pandaBuffAuraRefl, Stacks: 1, DurationMS: 5000},
						{TargetID: actorID, TemplateID: pandaBuffAuraLock, InstID: pandaBuffAuraLock, Stacks: 1, DurationMS: 5000},
					},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   pandaSkillSpace,
						StartX:     destX,
						StartY:     destY,
						DestX:      destX,
						DestY:      destY,
						Radius:     192,
						School:     "physical",
						DamageMult: 2.33,
						Lifesteal:  1.0,
						OnHitBuffs: []uint32{pandaBuffSpaceSlow},
					}},
				}
			},
		}},
	}
}

func (p *PandaBehavior) useSkillR(ctx *ActorContext) ActionResult {
	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 336, true)
	destX, destY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)
	dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
	if dist < 1 {
		dist = 1
	}
	durMS := uint32(math.Round(dist * 1000.0 / 720.0))
	if durMS < 50 {
		durMS = 50
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: pandaSkillR, CooldownMS: 6000}},
		Moves: []MoveEvent{{
			TargetID: ctx.ActorID,
			DestX:    destX,
			DestY:    destY,
			Speed:    720,
			MoveType: 4,
		}},
		Skills: []SkillEvent{{
			Template: pandaSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: pandaBuffRRoll, InstID: pandaBuffRRoll, Stacks: 1, DurationMS: durMS,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "rect",
			Template:   pandaSkillR,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Radius:     dist,
			HalfWidth:  36,
			School:     "physical",
			DamageMult: 1.71,
			OnHitBuffs: []uint32{pandaBuffRStun, pandaBuffRSlow},
		}},
	}
}

func (p *PandaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != pandaBasicNormal {
		return ActionResult{}
	}
	return ActionResult{
		HealSelfMaxPct: 0.01,
	}
}

func (p *PandaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if ctx.Killed {
		p.castEpoch++
		p.auraActive = false
		return ActionResult{}
	}

	if p.auraActive && damage > 0 && attackerID != 0 && attackerID != ctx.ActorID {
		return ActionResult{
			Fires: []FireEvent{{
				Template:   pandaSkillReflect,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Speed:      840,
				DamageMult: 0.5,
				School:     "physical",
				TargetID:   attackerID,
				Lifesteal:  1.0,
			}},
		}
	}
	return ActionResult{}
}

func (p *PandaBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if p.auraActive && nowMS >= p.auraNextMS {
		p.auraTicks++
		p.auraNextMS += 250
		res.AreaHits = []AreaHitEvent{{
			Shape:      "circle",
			Template:   pandaSkillSpace,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     192,
			School:     "physical",
			DamageMult: 0.25,
			Lifesteal:  1.0,
			OnHitBuffs: []uint32{pandaBuffAuraSlow},
		}}
		if p.auraTicks >= 20 || nowMS >= p.auraEndMS {
			p.auraActive = false
			res.Buffs = []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: pandaBuffAuraLock, InstID: pandaBuffAuraLock, Remove: true},
			}
			res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: pandaSkillSpace, CooldownMS: 20000}}
		}
	}
	return res
}
