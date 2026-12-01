package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000031, func() ActorBehavior {
		return &CaptainBehavior{}
	})
}

const (
	captainTankID = 10000031

	// Skill IDs
	capBasicNormal  = 323100
	capSkillE       = 323201
	capSkillEReturn = 323211
	capSkillSpace   = 323301
	capSkillR       = 323401

	// Buff IDs
	capBuffAura1     = 323102 // +10% armor/atk (1.1s)
	capBuffAura2     = 323103 // +10% energy def (1.1s)
	capBuffAura3     = 323104 // +10% move speed (1.1s)
	capBuffInspire1  = 323121 // +25% move speed (2s)
	capBuffInspire2  = 323122 // -25% cooldowns (2s)
	capBuffEStunOut  = 323202 // E outbound stun (500ms)
	capBuffEStunRet  = 323212 // E return stun (1000ms)
	capBuffSpaceSh   = 323301 // Space decaying shield (5s)
	capBuffSpaceCC   = 323302 // Space CC-immune (5s)
	capBuffSpaceSpd  = 323303 // Space +50% decaying speed (5s)
	capBuffRImmune   = 323401 // R damage immunity (1.25s)
	capBuffRBonus    = 323402 // R buff (1.25s)
)

// CaptainBehavior implements Captain (10000031) combat logic matching BangBang_Offline/server/captain_actions.py.
// Damage school: physical. Resource: no Mana (MP = 0, all skills cost 0 MP).
type CaptainBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch     uint64
	lastAuraMS    int64
	eCount        int
	eNextChargeMS int64

	shieldActive   bool
	shieldNextMS   int64
	shieldDecayCnt int
}

func (c *CaptainBehavior) OnSpawn(ctx *ActorContext) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	c.castEpoch++
	c.lastAuraMS = now
	c.eCount = 2
	c.eNextChargeMS = 0
	c.shieldActive = false
	c.shieldNextMS = 0
	c.shieldDecayCnt = 0
}

func (c *CaptainBehavior) inspireLocked(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, TemplateID: capBuffInspire1, InstID: capBuffInspire1, Stacks: 1, DurationMS: 2000},
		{TargetID: actorID, TemplateID: capBuffInspire2, InstID: capBuffInspire2, Stacks: 1, DurationMS: 2000},
	}
}

func (c *CaptainBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	if c.lastAuraMS == 0 {
		c.lastAuraMS = now
	}

	var res ActionResult
	switch slotNo {
	case 0:
		return c.useBasic(ctx)
	case 1:
		res = c.useSkillE(ctx, now)
	case 2:
		res = c.useSkillSpace(ctx)
	case 10:
		res = c.useSkillR(ctx)
	default:
		return ActionResult{}
	}
	res.Buffs = append(c.inspireLocked(ctx.ActorID), res.Buffs...)
	return res
}

func (c *CaptainBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 336, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   capBasicNormal,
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

func (c *CaptainBehavior) useSkillE(ctx *ActorContext, now int64) ActionResult {
	if c.eCount <= 0 {
		return ActionResult{}
	}
	c.eCount--
	if c.eNextChargeMS == 0 {
		c.eNextChargeMS = now + 8000
	}

	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 480, true)
	dist := math.Hypot(float64(destX-startX), float64(destY-startY))
	flyMS := int(math.Round(dist * 1000.0 / 800.0))
	if flyMS < 50 {
		flyMS = 50
	}

	cdMS := uint32(4000)
	if c.eCount == 0 && c.eNextChargeMS > now {
		cdMS = uint32(c.eNextChargeMS - now)
	}
	epoch := c.castEpoch

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: capSkillE, CooldownMS: cdMS}},
		Fires: []FireEvent{{
			Template:   capSkillE,
			StartX:     startX,
			StartY:     startY,
			DestX:      destX,
			DestY:      destY,
			Speed:      800,
			DamageMult: 0.76,
			School:     "physical",
			Piercing:   true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: flyMS,
			Run: func() ActionResult {
				c.mu.Lock()
				cancelled := c.castEpoch != epoch
				c.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					Fires: []FireEvent{{
						Template:   capSkillEReturn,
						StartX:     destX,
						StartY:     destY,
						DestX:      ctx.PosX,
						DestY:      ctx.PosY,
						Speed:      800,
						DamageMult: 1.59,
						School:     "physical",
						Piercing:   true,
					}},
				}
			},
		}},
	}
}

func (c *CaptainBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	epoch := c.castEpoch
	actorID := ctx.ActorID

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: capSkillSpace, CooldownMS: 30000}},
		Skills: []SkillEvent{{
			Template: capSkillSpace,
			TargetID: actorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 500,
			Run: func() ActionResult {
				c.mu.Lock()
				if c.castEpoch != epoch {
					c.mu.Unlock()
					return ActionResult{}
				}
				tNow := time.Now().UnixMilli()
				c.shieldActive = true
				c.shieldNextMS = tNow + 500
				c.shieldDecayCnt = 0
				c.mu.Unlock()

				return ActionResult{
					Skills: []SkillEvent{{
						Template: capSkillSpace,
						TargetID: actorID,
						StartX:   ctx.PosX,
						StartY:   ctx.PosY,
						DestX:    ctx.PosX,
						DestY:    ctx.PosY,
					}},
					Shields: []ShieldEvent{{TargetID: actorID, Amount: 1591}}, // 7.2 * 221 Attack
					Buffs: []BuffEvent{
						{TargetID: actorID, TemplateID: capBuffSpaceSh, InstID: capBuffSpaceSh, Stacks: 1, DurationMS: 5000},
						{TargetID: actorID, TemplateID: capBuffSpaceCC, InstID: capBuffSpaceCC, Stacks: 1, DurationMS: 5000},
						{TargetID: actorID, TemplateID: capBuffSpaceSpd, InstID: capBuffSpaceSpd, Stacks: 1, DurationMS: 5000},
					},
				}
			},
		}},
	}
}

func (c *CaptainBehavior) useSkillR(ctx *ActorContext) ActionResult {
	return ActionResult{
		BypassMPCost: true,
		ImmuneMS:     1250,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: capSkillR, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: capSkillR,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: capBuffRImmune, InstID: capBuffRImmune, Stacks: 1, DurationMS: 1250},
			{TargetID: ctx.ActorID, TemplateID: capBuffRBonus, InstID: capBuffRBonus, Stacks: 1, DurationMS: 1250},
		},
	}
}

func (c *CaptainBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case capSkillE:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: capBuffEStunOut, InstID: capBuffEStunOut, Stacks: 1, DurationMS: 500,
			}},
		}
	case capSkillEReturn:
		c.mu.Lock()
		if c.eNextChargeMS > 0 {
			c.eNextChargeMS -= 1200
		}
		c.mu.Unlock()
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: capBuffEStunRet, InstID: capBuffEStunRet, Stacks: 1, DurationMS: 1000,
			}},
		}
	}
	return ActionResult{}
}

func (c *CaptainBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	c.castEpoch++
	c.shieldActive = false
	return ActionResult{}
}

func (c *CaptainBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	var res ActionResult

	// 1. Command aura every 1000ms
	if c.lastAuraMS == 0 {
		c.lastAuraMS = nowMS
	} else if nowMS-c.lastAuraMS >= 1000 {
		c.lastAuraMS = nowMS
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: capBuffAura1, InstID: capBuffAura1, Stacks: 1, DurationMS: 1100},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: capBuffAura2, InstID: capBuffAura2, Stacks: 1, DurationMS: 1100},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: capBuffAura3, InstID: capBuffAura3, Stacks: 1, DurationMS: 1100},
		)
	}

	// 2. E charge recharge (max 2, every 8000ms)
	if c.eNextChargeMS > 0 && nowMS >= c.eNextChargeMS {
		for c.eCount < 2 && nowMS >= c.eNextChargeMS {
			c.eCount++
			c.eNextChargeMS += 8000
		}
		if c.eCount >= 2 {
			c.eNextChargeMS = 0
		}
	}

	// 3. Space shield decay (-10% every 500ms for 5000ms)
	if c.shieldActive && nowMS >= c.shieldNextMS {
		c.shieldDecayCnt++
		c.shieldNextMS += 500
		res.Shields = append(res.Shields, ShieldEvent{TargetID: ctx.ActorID, Amount: -159})
		if c.shieldDecayCnt >= 10 {
			c.shieldActive = false
		}
	}

	return res
}
