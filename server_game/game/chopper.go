package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000029, func() ActorBehavior {
		return &ChopperBehavior{}
	})
}

const (
	chopperTankID = 10000029

	// Skill IDs
	chopBasicNormal = 304100
	chopSkillE      = 304201
	chopSkillSpace  = 304301
	chopSkillR      = 304401

	// Buff IDs
	chopBuffShield     = 304111 // 25% MaxHP passive shield
	chopBuffShieldWait = 304121 // 15s shield cooldown indicator
	chopBuffESpeed     = 304202 // +50% decaying move speed (3s)
	chopBuffAura       = 304301 // Space heal aura (6s)
	chopBuffAuraDR     = 304302 // Space -50% incoming damage (6s)
	chopBuffAuraSpd    = 304303 // Space +50% move speed (6s)
	chopBuffAuraLock   = 304304 // lock Space recast (6s)
	chopBuffAllyDR     = 304312 // -25% incoming damage (1s)
	chopBuffRSlow      = 304401 // R -40% slow (2s)
)

// ChopperBehavior implements Chopper (10000029) combat logic matching BangBang_Offline/server/chopper_actions.py.
// Damage school: energy. Resource: no Mana (MP = 0, all skills cost 0 MP).
type ChopperBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	shieldActive   bool
	shieldHP       int32
	shieldReturnMS int64

	rCount        int
	rNextChargeMS int64

	auraActive bool
	auraEndMS  int64
	auraNextMS int64
	auraTicks  int
}

func chopperMaxShieldHP() int32 {
	maxHP := int32(2450)
	if base, ok := tankBaseStatsTable[chopperTankID]; ok && base.HP > 0 {
		maxHP = base.HP
	}
	return int32(math.Round(float64(maxHP) * 0.25))
}

func (c *ChopperBehavior) OnSpawn(ctx *ActorContext) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.shieldActive = false
	c.shieldHP = chopperMaxShieldHP()
	c.shieldReturnMS = 0
	c.rCount = 2
	c.rNextChargeMS = 0
	c.auraActive = false
	c.auraEndMS = 0
	c.auraNextMS = 0
	c.auraTicks = 0
}

func (c *ChopperBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()

	var initRes ActionResult
	if !c.shieldActive && c.shieldReturnMS == 0 && c.shieldHP > 0 {
		c.shieldActive = true
		initRes.Buffs = append(initRes.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: chopBuffShield, InstID: chopBuffShield, Stacks: 1,
		})
		initRes.Shields = append(initRes.Shields, ShieldEvent{
			TargetID: ctx.ActorID, MaxHPPct: 0.25,
		})
	}

	var res ActionResult
	switch slotNo {
	case 0:
		res = c.useBasic(ctx)
	case 1:
		res = c.useSkillE(ctx)
	case 2:
		res = c.useSkillSpace(ctx, now)
	case 10:
		res = c.useSkillR(ctx, now)
	}

	res.Buffs = append(initRes.Buffs, res.Buffs...)
	res.Shields = append(initRes.Shields, res.Shields...)
	return res
}

func (c *ChopperBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 480, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   chopBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      850,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	}
}

func (c *ChopperBehavior) useSkillE(ctx *ActorContext) ActionResult {
	return ActionResult{
		BypassMPCost:   true,
		Cooldowns:      []CooldownEvent{{SlotNo: 1, SkillID: chopSkillE, CooldownMS: 6000}},
		HealSelfMaxPct: 0.24, // 2.6 * 225 EnergyAtk = 585 HP (~23.9% MaxHP)
		Skills: []SkillEvent{{
			Template: chopSkillE,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: chopBuffESpeed, InstID: chopBuffESpeed, Stacks: 1, DurationMS: 3000,
		}},
	}
}

func (c *ChopperBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	if c.auraActive {
		return ActionResult{}
	}
	c.auraActive = true
	c.auraEndMS = now + 6000
	c.auraNextMS = now + 500
	c.auraTicks = 0

	return ActionResult{
		BypassMPCost:    true,
		DamageReducePct: 0.5,
		DamageReduceMS:  6000,
		Cooldowns:       []CooldownEvent{{SlotNo: 2, SkillID: chopSkillSpace, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: chopSkillSpace,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: chopBuffAura, InstID: chopBuffAura, Stacks: 1, DurationMS: 6000},
			{TargetID: ctx.ActorID, TemplateID: chopBuffAuraDR, InstID: chopBuffAuraDR, Stacks: 1, DurationMS: 6000},
			{TargetID: ctx.ActorID, TemplateID: chopBuffAuraSpd, InstID: chopBuffAuraSpd, Stacks: 1, DurationMS: 6000},
			{TargetID: ctx.ActorID, TemplateID: chopBuffAuraLock, InstID: chopBuffAuraLock, Stacks: 1, DurationMS: 6000},
		},
	}
}

func (c *ChopperBehavior) useSkillR(ctx *ActorContext, now int64) ActionResult {
	if c.rCount <= 0 {
		return ActionResult{}
	}
	c.rCount--
	if c.rNextChargeMS == 0 {
		c.rNextChargeMS = now + 8000
	}

	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 600, true)
	destX, destY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)
	dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
	if dist < 1 {
		dist = 1
	}
	pushX, pushY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 240, true)

	cdMS := uint32(4000)
	if c.rCount == 0 && c.rNextChargeMS > now {
		cdMS = uint32(c.rNextChargeMS - now)
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: chopSkillR, CooldownMS: cdMS}},
		Skills: []SkillEvent{{
			Template: chopSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:        "rect",
			Template:     chopSkillR,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        destX,
			DestY:        destY,
			Radius:       dist,
			HalfWidth:    98,
			School:       "energy",
			DamageMult:   2.26,
			OnHitBuffs:   []uint32{chopBuffRSlow},
			PushTargets:  true,
			PushDestX:    pushX,
			PushDestY:    pushY,
			PushSpeed:    480,
			PushMoveType: 3,
		}},
	}
}

func (c *ChopperBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.Killed {
		c.shieldActive = false
		c.shieldHP = 0
		c.shieldReturnMS = 0
		if c.auraActive {
			c.auraActive = false
			return ActionResult{
				ClearDamageReduce: true,
				Cooldowns:         []CooldownEvent{{SlotNo: 2, SkillID: chopSkillSpace, CooldownMS: 25000}},
			}
		}
		return ActionResult{}
	}

	if c.shieldActive && c.shieldHP > 0 && damage > 0 {
		c.shieldHP -= damage
		if c.shieldHP <= 0 {
			c.shieldActive = false
			c.shieldHP = 0
			c.shieldReturnMS = now + 15000
			return ActionResult{
				Buffs: []BuffEvent{
					{TargetID: ctx.ActorID, TemplateID: chopBuffShield, InstID: chopBuffShield, Remove: true},
					{TargetID: ctx.ActorID, TemplateID: chopBuffShieldWait, InstID: chopBuffShieldWait, Stacks: 1, DurationMS: 15000},
				},
			}
		}
	}
	return ActionResult{}
}

func (c *ChopperBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	var res ActionResult

	// 1. Passive shield return after 15000ms
	if !c.shieldActive && c.shieldReturnMS > 0 && nowMS >= c.shieldReturnMS {
		c.shieldActive = true
		c.shieldHP = chopperMaxShieldHP()
		c.shieldReturnMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: chopBuffShieldWait, InstID: chopBuffShieldWait, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: chopBuffShield, InstID: chopBuffShield, Stacks: 1},
		)
		res.Shields = append(res.Shields, ShieldEvent{TargetID: ctx.ActorID, MaxHPPct: 0.25})
	}

	// 2. R charge recharge (max 2, every 8000ms)
	if c.rNextChargeMS > 0 && nowMS >= c.rNextChargeMS {
		for c.rCount < 2 && nowMS >= c.rNextChargeMS {
			c.rCount++
			c.rNextChargeMS += 8000
		}
		if c.rCount >= 2 {
			c.rNextChargeMS = 0
		}
	}

	// 3. Space heal aura (12 ticks every 500ms over 6000ms)
	if c.auraActive && nowMS >= c.auraNextMS {
		c.auraTicks++
		c.auraNextMS += 500
		res.HealSelfMaxPct += 0.064 // 0.7 * 225 EnergyAtk = 157.5 HP (~6.4% MaxHP)
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: chopBuffAllyDR, InstID: chopBuffAllyDR, Stacks: 1, DurationMS: 1000,
		})
		if c.auraTicks >= 12 || nowMS >= c.auraEndMS {
			c.auraActive = false
			res.ClearDamageReduce = true
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: chopBuffAuraLock, InstID: chopBuffAuraLock, Remove: true},
			)
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: chopSkillSpace, CooldownMS: 25000})
		}
	}

	return res
}
