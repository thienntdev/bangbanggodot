package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000029, func() ActorBehavior {
		return &ChopperBehavior{rCount: 2}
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
	rRechargeMS   int64
	rDirX         float64
	rDirY         float64

	auraActive bool
	auraEndMS  int64
	auraNextMS int64
	auraTicks  int
}

func chopperMaxShieldHP(ctx *ActorContext) int32 {
	if ctx != nil && ctx.MaxHP > 0 {
		return int32(math.Round(float64(ctx.MaxHP) * 0.25))
	}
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
	c.shieldHP = chopperMaxShieldHP(ctx)
	c.shieldReturnMS = 0
	c.rCount = 2
	c.rNextChargeMS = 0
	c.rRechargeMS = 8000
	c.rDirX = 1
	c.rDirY = 0
	c.auraActive = false
	c.auraEndMS = 0
	c.auraNextMS = 0
	c.auraTicks = 0
}

func (c *ChopperBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.shieldActive || c.shieldReturnMS > 0 {
		return ActionResult{}
	}
	c.shieldActive = true
	c.shieldHP = chopperMaxShieldHP(ctx)
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: chopBuffShield, InstID: chopBuffShield, Stacks: 1,
		}},
		Shields: []ShieldEvent{{
			TargetID: ctx.ActorID, MaxHPPct: 0.25,
		}},
	}
}

func (c *ChopperBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	if ctx.SlotOnCD {
		return ActionResult{}
	}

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
		res = c.useSkillE(ctx, skillID)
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
	fireRateMS := uint32(950)
	if ctx != nil && ctx.FireIntervalMS > 0 {
		fireRateMS = ctx.FireIntervalMS
	} else if bs := GetTankBaseStats(chopperTankID); bs != nil && bs.FireRateMS > 0 {
		fireRateMS = uint32(bs.FireRateMS)
	}
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 480, true)
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 0, SkillID: chopBasicNormal, CooldownMS: fireRateMS, ExactCooldown: true}},
		Fires: []FireEvent{{
			Template:   chopBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      565,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	}
}

func (c *ChopperBehavior) useSkillE(ctx *ActorContext, targetID uint32) ActionResult {
	healTargetID := targetID
	destX, destY := ctx.PosX, ctx.PosY
	if len(ctx.Actors) == 0 {
		if healTargetID == 0 || healTargetID == chopSkillE {
			healTargetID = ctx.ActorID
		}
	} else {
		if healTargetID == 0 {
			return ActionResult{}
		}
		var found bool
		for _, a := range ctx.Actors {
			if a.ID == healTargetID && a.Alive && a.Camp == ctx.Camp && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 480 {
				found = true
				destX, destY = a.X, a.Y
				break
			}
		}
		if !found {
			return ActionResult{}
		}
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: chopSkillE, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: chopSkillE,
			TargetID: healTargetID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:        "circle",
			Template:     chopSkillE,
			TargetID:     healTargetID,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       480,
			School:       "energy",
			NoDamage:     true,
			AllyHealMult: 2.6,
			AllyBuffs:    []uint32{chopBuffESpeed},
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
		Cooldowns:       []CooldownEvent{{SlotNo: 2, SkillID: chopSkillSpace, CooldownMS: 6000, ExactCooldown: true}},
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
	rechargeMS := int64(8000)
	if ctx != nil && ctx.CDRPct > 0 {
		rechargeMS = int64(math.Round(8000.0 * math.Max(0, 1.0-ctx.CDRPct)))
		if rechargeMS < 500 {
			rechargeMS = 500
		}
	}
	c.rRechargeMS = rechargeMS
	if c.rNextChargeMS == 0 {
		c.rNextChargeMS = now + rechargeMS
	}

	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 600, true)
	destX, destY := intendedX, intendedY
	dx := float64(intendedX - ctx.PosX)
	dy := float64(intendedY - ctx.PosY)
	if d := math.Hypot(dx, dy); d > 0 {
		c.rDirX = dx / d
		c.rDirY = dy / d
	} else {
		c.rDirX = 1
		c.rDirY = 0
	}

	cdMS := uint32(4000)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo:       10,
			SkillID:      chopSkillR,
			CooldownMS:   cdMS,
			HasCount:     true,
			Count:        int8(c.rCount),
			NextChargeMS: uint64(c.rNextChargeMS),
		}},
		Fires: []FireEvent{{
			Template:      chopSkillR,
			StartX:        ctx.PosX,
			StartY:        ctx.PosY,
			DestX:         destX,
			DestY:         destY,
			Speed:         480,
			DamageMult:    2.26,
			MinionDmgMult: 1.5,
			HitRadius:     134,
			School:        "energy",
			Piercing:      true,
			ThroughWalls:  false,
		}},
	}
}

func (c *ChopperBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != chopSkillR || targetID == 0 || ctx.NonTankTarget {
		return ActionResult{}
	}
	c.mu.Lock()
	dirX, dirY := c.rDirX, c.rDirY
	c.mu.Unlock()
	if dirX == 0 && dirY == 0 {
		dirX = 1
	}
	pushDestX := ctx.TargetX + int16(math.Round(dirX*240))
	pushDestY := ctx.TargetY + int16(math.Round(dirY*240))
	landX, landY := ClipTankMotion(ctx.Walls, ctx.TargetX, ctx.TargetY, pushDestX, pushDestY, ctx.Bounds)

	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: targetID, TemplateID: chopBuffRSlow, InstID: chopBuffRSlow, Stacks: 1, DurationMS: 2000,
		}},
		Moves: []MoveEvent{{
			TargetID: targetID,
			DestX:    landX,
			DestY:    landY,
			Speed:    480,
			MoveType: 3,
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

	if c.shieldActive {
		broken := ctx.ShieldBroken
		if !broken && ctx.MaxHP == 0 && c.shieldHP > 0 && damage > 0 {
			c.shieldHP -= damage
			if c.shieldHP <= 0 {
				broken = true
			}
		}
		if broken {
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
		c.shieldHP = chopperMaxShieldHP(ctx)
		c.shieldReturnMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: chopBuffShieldWait, InstID: chopBuffShieldWait, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: chopBuffShield, InstID: chopBuffShield, Stacks: 1},
		)
		res.Shields = append(res.Shields, ShieldEvent{TargetID: ctx.ActorID, MaxHPPct: 0.25})
	}

	// 2. R charge recharge (max 2, every 8000ms)
	if c.rNextChargeMS > 0 && nowMS >= c.rNextChargeMS {
		prevCount := c.rCount
		rechargeMS := c.rRechargeMS
		if rechargeMS <= 0 {
			rechargeMS = 8000
		}
		for c.rCount < 2 && nowMS >= c.rNextChargeMS {
			c.rCount++
			c.rNextChargeMS += rechargeMS
		}
		if c.rCount >= 2 {
			c.rNextChargeMS = 0
		}
		if c.rCount != prevCount {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       10,
				SkillID:      chopSkillR,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(c.rCount),
				NextChargeMS: uint64(c.rNextChargeMS),
			})
		}
	}

	// 3. Space heal aura (12 ticks every 500ms over 6000ms) -> 0.7x EnergyAtk + 304312 to all living allies in 300px
	if c.auraActive && nowMS >= c.auraNextMS {
		c.auraTicks++
		c.auraNextMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "circle",
			Template:     chopSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       300,
			School:       "energy",
			NoDamage:     true,
			AllyHealMult: 0.7,
			AllyBuffs:    []uint32{chopBuffAllyDR},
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
