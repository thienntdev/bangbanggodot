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

	castEpoch  uint64
	readySkill uint32
	rolling    bool

	spaceTargetID    uint32
	spaceTargetAlive bool
	spaceTargetX     int16
	spaceTargetY     int16

	auraActive bool
	auraEndMS  int64
	auraNextMS int64
	auraTicks  int
}

func (p *PandaBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.castEpoch++
	p.readySkill = 0
	p.rolling = false
	p.spaceTargetID = 0
	p.spaceTargetAlive = false
	p.auraActive = false
	p.auraEndMS = 0
	p.auraNextMS = 0
	p.auraTicks = 0
}

func (p *PandaBehavior) IsMoveLocked(nowMS int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.readySkill != 0
}

func (p *PandaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.readySkill != 0 {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		return p.useBasic(ctx, targetX, targetY)
	case 1:
		return p.useSkillE(ctx)
	case 2:
		return p.useSkillSpace(ctx, skillID, targetX, targetY)
	case 10:
		return p.useSkillR(ctx, targetX, targetY)
	}
	return ActionResult{}
}

func (p *PandaBehavior) useBasic(ctx *ActorContext, targetX, targetY int16) ActionResult {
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
			Template:   pandaBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      560, // XML 301100: FlyRange 336 / LifeTime 600ms = 560 px/s
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
		Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: pandaBasicNormal, CooldownMS: fireCD}},
	}
}

func (p *PandaBehavior) useSkillE(ctx *ActorContext) ActionResult {
	if p.rolling {
		p.rolling = false
		p.castEpoch++
	}
	epoch := p.castEpoch
	actorID := ctx.ActorID
	posX, posY := ctx.PosX, ctx.PosY
	p.readySkill = pandaSkillE

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: pandaSkillE, CooldownMS: 8000}},
		Buffs: []BuffEvent{{
			TargetID: actorID, TemplateID: pandaBuffRRoll, InstID: pandaBuffRRoll, Remove: true,
		}},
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
				if p.readySkill == pandaSkillE {
					p.readySkill = 0
				}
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
						PushStopDist: 72,
						PushSpeed:    960,
						PushMoveType: 5,
					}},
				}
			},
		}},
	}
}

func (p *PandaBehavior) useSkillSpace(ctx *ActorContext, targetID uint32, targetX, targetY int16) ActionResult {
	if p.auraActive || targetID == 0 {
		return ActionResult{}
	}
	var aimX, aimY int16
	found := false
	for _, a := range ctx.Actors {
		if a.ID == targetID && a.Alive && a.Camp != ctx.Camp {
			aimX, aimY = a.X, a.Y
			found = true
			break
		}
	}
	if !found || math.Hypot(float64(aimX-ctx.PosX), float64(aimY-ctx.PosY)) > 336 {
		return ActionResult{}
	}
	if p.rolling {
		p.rolling = false
		p.castEpoch++
	}
	epoch := p.castEpoch
	actorID := ctx.ActorID
	startX, startY := ctx.PosX, ctx.PosY
	intendedX, intendedY := Aimed(startX, startY, aimX, aimY, 336, false)
	destX, destY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
	p.readySkill = pandaSkillSpace
	p.spaceTargetID = targetID
	p.spaceTargetAlive = true
	p.spaceTargetX = aimX
	p.spaceTargetY = aimY

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: pandaSkillSpace, CooldownMS: 20000}},
		Buffs: []BuffEvent{{
			TargetID: actorID, TemplateID: pandaBuffRRoll, InstID: pandaBuffRRoll, Remove: true,
		}},
		Skills: []SkillEvent{{
			Template: pandaSkillSpace,
			TargetID: targetID,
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
				if p.readySkill == pandaSkillSpace {
					p.readySkill = 0
				}
				if p.castEpoch != epoch {
					p.mu.Unlock()
					return ActionResult{}
				}
				tAlive := p.spaceTargetAlive
				tx, ty := p.spaceTargetX, p.spaceTargetY
				p.spaceTargetID = 0
				if !tAlive || math.Hypot(float64(tx-startX), float64(ty-startY)) > 336 {
					p.mu.Unlock()
					return ActionResult{
						SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: pandaSkillSpace}},
						Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: pandaSkillSpace, CooldownMS: 20000}},
					}
				}
				landIntendedX, landIntendedY := Aimed(startX, startY, tx, ty, 336, false)
				landX, landY := ClearTankLanding(ctx.Walls, startX, startY, landIntendedX, landIntendedY, ctx.Bounds)
				tNow := time.Now().UnixMilli()
				p.auraActive = true
				p.auraEndMS = tNow + 5000
				p.auraNextMS = tNow + 250
				p.auraTicks = 0
				p.mu.Unlock()

				return ActionResult{
					Moves: []MoveEvent{{
						TargetID: actorID,
						DestX:    landX,
						DestY:    landY,
						Speed:    0,
						MoveType: 5,
					}},
					Skills: []SkillEvent{{
						Template: pandaSkillSpace,
						TargetID: targetID,
						StartX:   startX,
						StartY:   startY,
						DestX:    landX,
						DestY:    landY,
					}},
					Buffs: []BuffEvent{
						{TargetID: actorID, TemplateID: pandaBuffAura1, InstID: pandaBuffAura1, Stacks: 1, DurationMS: 5000},
						{TargetID: actorID, TemplateID: pandaBuffAuraRefl, InstID: pandaBuffAuraRefl, Stacks: 1, DurationMS: 5000},
						{TargetID: actorID, TemplateID: pandaBuffAuraLock, InstID: pandaBuffAuraLock, Stacks: 1, DurationMS: 5000},
					},
					AreaHits: []AreaHitEvent{{
						Shape:                "circle",
						Template:             pandaSkillSpace,
						StartX:               landX,
						StartY:               landY,
						DestX:                landX,
						DestY:                landY,
						Radius:               192,
						School:               "physical",
						DamageMult:           2.33,
						Lifesteal:            1.0,
						NonTankLifestealHalf: true,
						OnHitBuffs:           []uint32{pandaBuffSpaceSlow},
					}},
				}
			},
		}},
	}
}

func (p *PandaBehavior) useSkillR(ctx *ActorContext, targetX, targetY int16) ActionResult {
	if targetX == ctx.PosX && targetY == ctx.PosY {
		return ActionResult{}
	}
	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, targetX, targetY, 336, true)
	destX, destY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)
	dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
	if dist < 1 {
		dist = 1
	}
	durMS := uint32(math.Round(dist * 1000.0 / 720.0))
	if durMS < 50 {
		durMS = 50
	}

	if p.rolling {
		p.rolling = false
		p.castEpoch++
	}
	p.rolling = true
	epoch := p.castEpoch
	startX, startY := ctx.PosX, ctx.PosY
	hitSet := make(map[uint32]bool)
	steps := int(durMS) / 50
	if steps < 1 {
		steps = 1
	}
	var delayed []DelayedAction
	prevX, prevY := startX, startY
	for s := 1; s <= steps; s++ {
		isLast := s == steps
		frac := float64(s) / float64(steps)
		segX := int16(math.Round(float64(startX) + float64(destX-startX)*frac))
		segY := int16(math.Round(float64(startY) + float64(destY-startY)*frac))
		segLen := math.Hypot(float64(segX-prevX), float64(segY-prevY))
		sx, sy, ex, ey := prevX, prevY, segX, segY
		delayMS := int(math.Round(float64(durMS) * frac))
		if delayMS < 20 {
			delayMS = 20
		}
		delayed = append(delayed, DelayedAction{
			DelayMS: delayMS,
			Run: func() ActionResult {
				p.mu.Lock()
				cancelled := p.castEpoch != epoch
				if !cancelled && isLast {
					p.rolling = false
				}
				p.mu.Unlock()
				if cancelled || segLen < 1 {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "rect",
						Template:   pandaSkillR,
						StartX:     sx,
						StartY:     sy,
						DestX:      ex,
						DestY:      ey,
						Radius:     segLen,
						HalfWidth:  36,
						School:     "physical",
						DamageMult: 1.71,
						OnHitBuffs: []uint32{pandaBuffRStun, pandaBuffRSlow},
						HitSet:     hitSet,
					}},
				}
			},
		})
		prevX, prevY = segX, segY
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
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: pandaBuffRRoll, InstID: pandaBuffRRoll, Stacks: 1, DurationMS: durMS,
		}},
		Delayed: delayed,
	}
}

func (p *PandaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != pandaBasicNormal {
		return ActionResult{}
	}
	if ctx != nil && ctx.NonTankTarget {
		return ActionResult{
			HealSelfMissingPct: 0.025,
		}
	}
	return ActionResult{
		HealSelfMissingPct: 0.05,
	}
}

func (p *PandaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if ctx.Killed {
		wasAura := p.auraActive
		p.castEpoch++
		p.rolling = false
		p.auraActive = false
		var res ActionResult
		if p.readySkill != 0 {
			res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: p.readySkill}}
			p.readySkill = 0
		}
		if wasAura {
			res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: pandaSkillSpace, CooldownMS: 20000}}
		}
		return res
	}

	if p.auraActive && damage > 0 && attackerID != 0 && attackerID != ctx.ActorID &&
		ctx.DamageSchool == "energy" && !ctx.DamageReflected {
		raw := ctx.AttackerAttack * 0.5
		dmgMult := 0.5
		if raw > 0 {
			dmgMult = 1.0
		}
		return ActionResult{
			Fires: []FireEvent{{
				Template:    pandaSkillReflect,
				StartX:      ctx.PosX,
				StartY:      ctx.PosY,
				DestX:       ctx.TargetX,
				DestY:       ctx.TargetY,
				Speed:       840,
				LifeMS:      400, // XML 301331: FlyRange 336 / LifeTime 400ms = 840 px/s
				DamageMult:  dmgMult,
				RawOverride: raw,
				School:               "physical",
				Reflected:            true,
				TargetID:             attackerID,
				Lifesteal:            1.0,
				NonTankLifestealHalf: true,
			}},
		}
	}
	return ActionResult{}
}

func (p *PandaBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if ctx != nil && ctx.Controlled {
		if p.readySkill == pandaSkillSpace {
			p.readySkill = 0
			p.castEpoch++
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: pandaSkillSpace})
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: pandaSkillSpace, CooldownMS: 20000})
		}
		if p.rolling {
			p.rolling = false
			p.castEpoch++
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: pandaBuffRRoll, InstID: pandaBuffRRoll, Remove: true})
		}
	}
	if p.readySkill == pandaSkillSpace && p.spaceTargetID != 0 && ctx != nil {
		for _, a := range ctx.Actors {
			if a.ID == p.spaceTargetID {
				p.spaceTargetAlive = a.Alive
				p.spaceTargetX, p.spaceTargetY = a.X, a.Y
				break
			}
		}
	}
	if p.auraActive && nowMS >= p.auraNextMS {
		p.auraTicks++
		p.auraNextMS += 250
		res.AreaHits = []AreaHitEvent{{
			Shape:                "circle",
			Template:             pandaSkillSpace,
			StartX:               ctx.PosX,
			StartY:               ctx.PosY,
			DestX:                ctx.PosX,
			DestY:                ctx.PosY,
			Radius:               192,
			School:               "physical",
			DamageMult:           0.25,
			Lifesteal:            1.0,
			NonTankLifestealHalf: true,
			OnHitBuffs:           []uint32{pandaBuffAuraSlow},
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
