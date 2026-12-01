package game

import (
	"math"
	"sync"
	"time"
)

const (
	cdTankID uint32 = 10000112

	cdBasicAttack uint32 = 388100
	cdBuffBurn1   uint32 = 388111
	cdBuffBurn2   uint32 = 388112
	cdBuffBurn3   uint32 = 388113
	cdBuffKillStk uint32 = 388121

	cdSkillE      uint32 = 388201
	cdBuffEMP     uint32 = 388202
	cdBuffESlow   uint32 = 388203
	cdObjOrb      uint32 = 388206
	cdSkillOrbExp uint32 = 388211
	cdBuffOrbSlow uint32 = 388212
	cdObjGround   uint32 = 388213

	cdSkillSpace    uint32 = 388301
	cdBuffSpCast    uint32 = 388302
	cdObjSpWarn     uint32 = 388311
	cdBuffSpStun    uint32 = 388322

	cdSkillR      uint32 = 388401
	cdSkillRBeam  uint32 = 388411
	cdBuffRCost   uint32 = 388421
	cdSkillRCancel uint32 = 388431
	cdBuffREnd    uint32 = 388435
)

func init() {
	RegisterTankBehavior(cdTankID, func() ActorBehavior {
		return &ChuDuBehavior{}
	})
}

type cdOrbState struct {
	posX     int16
	posY     int16
	expireAt int64
}

// ChuDuBehavior implements Chu Du (10000112) matching chudu_actions.py.
type ChuDuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	mp            int32
	nextRegenAt   int64
	eCharges      int
	eNextChargeAt int64

	orbs []cdOrbState

	channelActive bool
	channelDestX  int16
	channelDestY  int16
	channelBeamAt int64
	channelCostAt int64
}

func (c *ChuDuBehavior) OnSpawn(ctx *ActorContext) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now().UnixMilli()
	c.epoch++
	c.mp = 100
	if ctx.Config != nil && ctx.Config.MP > 0 {
		c.mp = ctx.Config.MP
	}
	c.nextRegenAt = now + 3000
	c.eCharges = 3
	c.eNextChargeAt = 0
	c.orbs = nil
	c.channelActive = false
}

func (c *ChuDuBehavior) addMPLocked(ctx *ActorContext, delta int32) int32 {
	maxMP := int32(100)
	if ctx.Config != nil && ctx.Config.MP > 0 {
		maxMP = ctx.Config.MP
	}
	old := c.mp
	c.mp += delta
	if c.mp < 0 {
		c.mp = 0
	} else if c.mp > maxMP {
		c.mp = maxMP
	}
	return c.mp - old
}

func (c *ChuDuBehavior) explodeOrbLocked(ctx *ActorContext, orb cdOrbState) ActionResult {
	return ActionResult{
		Skills: []SkillEvent{{Template: cdSkillOrbExp, StartX: orb.posX, StartY: orb.posY, DestX: orb.posX, DestY: orb.posY}},
		Objects: []ObjectEvent{{
			Template:        cdObjGround,
			PosX:            orb.posX,
			PosY:            orb.posY,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          3000,
			DestroyOnExpire: true,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   cdSkillOrbExp,
			StartX:     orb.posX,
			StartY:     orb.posY,
			DestX:      orb.posX,
			DestY:      orb.posY,
			Radius:     168,
			School:     "energy",
			DamageMult: 1.26,
			OnHitBuffs: []uint32{cdBuffOrbSlow, cdBuffBurn1, cdBuffBurn2, cdBuffBurn3},
		}},
	}
}

func (c *ChuDuBehavior) endChannelLocked(ctx *ActorContext) ActionResult {
	c.channelActive = false
	var buffs []BuffEvent
	for _, t := range []uint32{388401, 388402, 388403, 388404, 388405, 388406, 388421} {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: cdBuffREnd, Stacks: 1, DurationMS: 500})
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: cdSkillR}},
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000}},
		Buffs:     buffs,
	}
}

func (c *ChuDuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	var res ActionResult

	if c.nextRegenAt > 0 && nowMs >= c.nextRegenAt {
		c.nextRegenAt = nowMs + 3000
		res.MPGain += c.addMPLocked(ctx, 10)
	}

	if c.eCharges < 3 && c.eNextChargeAt > 0 && nowMs >= c.eNextChargeAt {
		c.eCharges++
		if c.eCharges < 3 {
			c.eNextChargeAt = nowMs + 8000
		} else {
			c.eNextChargeAt = 0
		}
	}

	if len(c.orbs) > 0 {
		remaining := c.orbs[:0]
		for _, orb := range c.orbs {
			if nowMs >= orb.expireAt {
				exp := c.explodeOrbLocked(ctx, orb)
				res.Skills = append(res.Skills, exp.Skills...)
				res.Objects = append(res.Objects, exp.Objects...)
				res.AreaHits = append(res.AreaHits, exp.AreaHits...)
			} else {
				remaining = append(remaining, orb)
			}
		}
		c.orbs = remaining
	}

	if c.channelActive {
		if nowMs >= c.channelCostAt {
			if c.mp < 10 {
				end := c.endChannelLocked(ctx)
				res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
				res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
				res.Buffs = append(res.Buffs, end.Buffs...)
				return res
			}
			res.MPGain += c.addMPLocked(ctx, -10)
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: cdBuffRCost, Stacks: 1, DurationMS: 400})
			if c.mp == 0 {
				end := c.endChannelLocked(ctx)
				res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
				res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
				res.Buffs = append(res.Buffs, end.Buffs...)
				return res
			}
			c.channelCostAt = nowMs + 400
		}
		if nowMs >= c.channelBeamAt {
			c.channelBeamAt = nowMs + 300
			res.Skills = append(res.Skills, SkillEvent{Template: cdSkillRBeam, StartX: ctx.PosX, StartY: ctx.PosY, DestX: c.channelDestX, DestY: c.channelDestY})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "cone",
				Template:   cdSkillRBeam,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      c.channelDestX,
				DestY:      c.channelDestY,
				Radius:     456,
				AngleDeg:   15,
				School:     "energy",
				DamageMult: 0.375,
				Lifesteal:  0.25,
				OnHitBuffs: []uint32{cdSkillRBeam, cdBuffBurn1, cdBuffBurn2, cdBuffBurn3},
			})
		}
	}

	return res
}

func (c *ChuDuBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != cdSkillE {
		return ActionResult{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.PosX, ctx.PosY
	}
	c.orbs = append(c.orbs, cdOrbState{posX: tx, posY: ty, expireAt: now + 8000})

	return ActionResult{
		MPGain: c.addMPLocked(ctx, 25),
		Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: cdBuffEMP, Stacks: 1, DurationMS: 2000}},
		Objects: []ObjectEvent{{
			Template:        cdObjOrb,
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          8000,
			DestroyOnExpire: true,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   cdSkillE,
			StartX:     tx,
			StartY:     ty,
			DestX:      tx,
			DestY:      ty,
			Radius:     168,
			School:     "energy",
			DamageMult: 1.47,
			OnHitBuffs: []uint32{cdBuffESlow, cdBuffBurn1, cdBuffBurn2, cdBuffBurn3},
		}},
	}
}

func (c *ChuDuBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return ActionResult{
		MPGain: c.addMPLocked(ctx, 15),
		Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: cdBuffKillStk, Stacks: 1}},
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 2, SkillID: cdSkillSpace, Factor: 0.90},
			{SlotNo: 10, SkillID: cdSkillR, Factor: 0.95},
		},
	}
}

func (c *ChuDuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := c.epoch
	startX, startY := ctx.PosX, ctx.PosY

	if slotNo == 10 && c.channelActive {
		return c.endChannelLocked(ctx)
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   cdBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if c.eCharges <= 0 {
			return ActionResult{}
		}
		c.eCharges--
		if c.eNextChargeAt == 0 {
			c.eNextChargeAt = now + 8000
		}
		tx, ty := destX, destY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
			tx, ty = Aimed(startX, startY, destX, destY, 480, true)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: cdSkillE, CooldownMS: 2000}},
			Fires: []FireEvent{{
				Template:     cdSkillE,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        700,
				DamageMult:   0,
				School:       "energy",
				ThroughWalls: true,
			}},
		}

	case 2:
		tx, ty := destX, destY
		return ActionResult{
			Skills:    []SkillEvent{{Template: cdSkillSpace, StartX: startX, StartY: startY, DestX: tx, DestY: ty, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: cdSkillSpace, CooldownMS: 30000}},
			Delayed: []DelayedAction{
				{
					DelayMS: 100,
					Run: func() ActionResult {
						c.mu.Lock()
						valid := c.epoch == epoch
						c.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Skills: []SkillEvent{{Template: cdSkillSpace, StartX: startX, StartY: startY, DestX: tx, DestY: ty}},
							Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: cdBuffSpCast, Stacks: 1, DurationMS: 1000}},
							Objects: []ObjectEvent{{
								Template:        cdObjSpWarn,
								PosX:            tx,
								PosY:            ty,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								LifeMS:          1000,
								DestroyOnExpire: true,
							}},
						}
					},
				},
				{
					DelayMS: 1100,
					Run: func() ActionResult {
						c.mu.Lock()
						defer c.mu.Unlock()
						if c.epoch != epoch {
							return ActionResult{}
						}
						res := ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   cdSkillSpace,
								StartX:     tx,
								StartY:     ty,
								DestX:      tx,
								DestY:      ty,
								Radius:     120,
								School:     "energy",
								DamageMult: 3.23,
								OnHitBuffs: []uint32{cdBuffSpStun, cdBuffBurn1, cdBuffBurn2, cdBuffBurn3},
							}},
						}
						remaining := c.orbs[:0]
						for _, orb := range c.orbs {
							if math.Hypot(float64(orb.posX-tx), float64(orb.posY-ty)) <= 120 {
								exp := c.explodeOrbLocked(ctx, orb)
								res.Skills = append(res.Skills, exp.Skills...)
								res.Objects = append(res.Objects, exp.Objects...)
								res.AreaHits = append(res.AreaHits, exp.AreaHits...)
							} else {
								remaining = append(remaining, orb)
							}
						}
						c.orbs = remaining
						return res
					},
				},
			},
		}

	case 10:
		if c.mp < 10 {
			return ActionResult{}
		}
		return ActionResult{
			Skills:    []SkillEvent{{Template: cdSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000}},
			Delayed: []DelayedAction{{
				DelayMS: 300,
				Run: func() ActionResult {
					c.mu.Lock()
					defer c.mu.Unlock()
					if c.epoch != epoch {
						return ActionResult{}
					}
					chNow := time.Now().UnixMilli()
					c.channelActive = true
					c.channelDestX = destX
					c.channelDestY = destY
					c.channelBeamAt = chNow + 300
					c.channelCostAt = chNow + 400
					var buffs []BuffEvent
					for _, t := range []uint32{388401, 388402, 388403, 388404, 388405, 388406} {
						buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: t, Stacks: 1, DurationMS: 4000})
					}
					return ActionResult{
						Skills:    []SkillEvent{{Template: cdSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY}},
						SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: cdSkillRCancel}},
						Buffs:     buffs,
					}
				},
			}},
		}
	}

	return ActionResult{}
}
