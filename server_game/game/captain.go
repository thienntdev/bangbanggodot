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
	capSkillPassive = 323101
	capBasicNormal  = 323100
	capSkillE       = 323201
	capSkillEReturn = 323211
	capSkillSpace   = 323301
	capSkillR       = 323401

	// Buff IDs
	capBuffAura1     = 323102 // Hào quang chỉ huy: +10% giáp vật lý (1.1s)
	capBuffAura2     = 323103 // Hào quang chỉ huy: +10% giáp năng lượng (1.1s)
	capBuffAura3     = 323104 // Hào quang chỉ huy: +10% tốc chạy (1.1s)
	capBuffInspire1  = 323121 // Cổ vũ: +25% tốc chạy (2s)
	capBuffInspire2  = 323122 // Cổ vũ: -25% sát thương đánh thường nhận vào (2s)
	capBuffEStunOut  = 323202 // Khiên Công Lý lượt đi: Choáng (500ms)
	capBuffEStunRet  = 323212 // Khiên Công Lý lượt về: Choáng (1000ms)
	capBuffSpaceSh   = 323301 // Khiên Dũng Khí: khiên giảm dần theo thời gian (5s)
	capBuffSpaceCC   = 323302 // Khiên Dũng Khí: Không Thể Cản Phá / Miễn CC (5s)
	capBuffSpaceSpd  = 323303 // Khiên Dũng Khí: +50% tốc chạy giảm -5%/500ms (5s)
	capBuffRBlock    = 323401 // Khiên Vinh Quang: chặn mọi đạn bay (1.25s)
	capBuffRCCResist = 323402 // Khiên Vinh Quang: giảm 50% thời gian khống chế (1.25s)
)

type captainShieldDecay struct {
	targetID    uint32
	total       int32
	prevRemoved int32
	step        int
	nextMS      int64
}

// CaptainBehavior implements Captain (10000031) combat logic matching BangBang_Offline/server/captain_actions.py and XML/garage.json.
// Damage school: physical. Resource: no Mana (MP = 0, all skills cost 0 MP).
type CaptainBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch     uint64
	lastPosX      int16
	lastPosY      int16
	lastAuraMS    int64
	eCount        int
	eNextChargeMS int64
	eRechargeMS   int64
	eGcdEndMS     int64

	readyUntil int64
	shieldRuns []captainShieldDecay
}

func (c *CaptainBehavior) OnSpawn(ctx *ActorContext) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.castEpoch++
	if ctx != nil {
		c.lastPosX = ctx.PosX
		c.lastPosY = ctx.PosY
	}
	c.lastAuraMS = 0
	c.eCount = 2
	c.eNextChargeMS = 0
	c.eRechargeMS = 8000
	c.eGcdEndMS = 0
	c.readyUntil = 0
	c.shieldRuns = nil
}

func (c *CaptainBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	if ctx == nil {
		return ActionResult{}
	}
	c.lastPosX = ctx.PosX
	c.lastPosY = ctx.PosY

	buffs := []BuffEvent{{
		TargetID:   ctx.ActorID,
		TemplateID: capSkillPassive,
		InstID:     capSkillPassive,
		Stacks:     1,
		DurationMS: 0,
	}}
	for _, aid := range alliesInRangeLocked(ctx, 480) {
		buffs = append(buffs, auraBuffsLocked(aid)...)
	}

	return ActionResult{
		Buffs: buffs,
		Cooldowns: []CooldownEvent{{
			SlotNo:       1,
			SkillID:      capSkillE,
			CooldownMS:   0,
			ExactCooldown: true,
			HasCount:     true,
			Count:        int8(c.eCount),
			NextChargeMS: 0,
		}},
	}
}

func (c *CaptainBehavior) IsMoveLocked(nowMS int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readyUntil > 0 && nowMS < c.readyUntil
}

func alliesInRangeLocked(ctx *ActorContext, radius float64) []uint32 {
	if ctx == nil {
		return nil
	}
	if len(ctx.Actors) == 0 {
		return []uint32{ctx.ActorID}
	}
	out := make([]uint32, 0, len(ctx.Actors))
	seenSelf := false
	for _, a := range ctx.Actors {
		if !a.Alive || a.Camp != ctx.Camp {
			continue
		}
		if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= radius {
			out = append(out, a.ID)
			if a.ID == ctx.ActorID {
				seenSelf = true
			}
		}
	}
	if !seenSelf {
		out = append(out, ctx.ActorID)
	}
	return out
}

func auraBuffsLocked(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, TemplateID: capBuffAura1, InstID: capBuffAura1, Stacks: 1, DurationMS: 1100},
		{TargetID: actorID, TemplateID: capBuffAura2, InstID: capBuffAura2, Stacks: 1, DurationMS: 1100},
		{TargetID: actorID, TemplateID: capBuffAura3, InstID: capBuffAura3, Stacks: 1, DurationMS: 1100},
	}
}

func inspireBuffsLocked(ctx *ActorContext) []BuffEvent {
	allies := alliesInRangeLocked(ctx, 480)
	buffs := make([]BuffEvent, 0, len(allies)*2)
	for _, aid := range allies {
		buffs = append(buffs,
			BuffEvent{TargetID: aid, TemplateID: capBuffInspire1, InstID: capBuffInspire1, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: aid, TemplateID: capBuffInspire2, InstID: capBuffInspire2, Stacks: 1, DurationMS: 2000},
		)
	}
	return buffs
}

func effectivePhysAttackLocked(ctx *ActorContext) float64 {
	if ctx == nil {
		return 221
	}
	if ctx.PhysAttack > 0 {
		return ctx.PhysAttack
	}
	if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
		return ctx.Config.Combat.Attack
	}
	return 221
}

func (c *CaptainBehavior) rechargeELocked(now int64) bool {
	if c.eNextChargeMS == 0 || now < c.eNextChargeMS {
		return false
	}
	rechargeMS := c.eRechargeMS
	if rechargeMS <= 0 {
		rechargeMS = 8000
	}
	for c.eCount < 2 && now >= c.eNextChargeMS {
		c.eCount++
		c.eNextChargeMS += rechargeMS
	}
	if c.eCount >= 2 {
		c.eNextChargeMS = 0
	}
	return true
}

func (c *CaptainBehavior) eCooldownEventLocked(now int64, gcdMS uint32, exact bool) CooldownEvent {
	rem := gcdMS
	if exact && c.eGcdEndMS > now {
		rem = uint32(c.eGcdEndMS - now)
	}
	return CooldownEvent{
		SlotNo:        1,
		SkillID:       capSkillE,
		CooldownMS:    rem,
		ExactCooldown: exact,
		HasCount:      true,
		Count:         int8(c.eCount),
		NextChargeMS:  uint64(c.eNextChargeMS),
	}
}

func (c *CaptainBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	c.lastPosX = ctx.PosX
	c.lastPosY = ctx.PosY
	if c.readyUntil > 0 && now < c.readyUntil {
		return ActionResult{}
	}
	if destX == 0 && destY == 0 {
		destX, destY = ctx.TargetX, ctx.TargetY
	}

	var res ActionResult
	switch slotNo {
	case 0:
		return c.useBasic(ctx, destX, destY)
	case 1:
		res = c.useSkillE(ctx, destX, destY, now)
	case 2:
		res = c.useSkillSpace(ctx, now)
	case 10:
		res = c.useSkillR(ctx, targetID)
	default:
		return ActionResult{}
	}
	if !res.HasEffects() {
		return ActionResult{}
	}
	res.Buffs = append(inspireBuffsLocked(ctx), res.Buffs...)
	return res
}

func (c *CaptainBehavior) useBasic(ctx *ActorContext, aimX, aimY int16) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 336, true)
	var cds []CooldownEvent
	if ctx != nil && ctx.FireIntervalMS > 0 {
		cds = []CooldownEvent{{SlotNo: 0, SkillID: capBasicNormal, CooldownMS: ctx.FireIntervalMS, ExactCooldown: true}}
	}
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    cds,
		Fires: []FireEvent{{
			Template:   capBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      560, // XML: iFlyRange=336, iLifeTime=600 -> 560 px/s
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
	}
}

func (c *CaptainBehavior) useSkillE(ctx *ActorContext, aimX, aimY int16, now int64) ActionResult {
	c.rechargeELocked(now)
	if c.eCount <= 0 {
		return ActionResult{}
	}
	c.eCount--
	rechargeMS := int64(8000)
	if ctx != nil && ctx.CDRPct > 0 {
		rechargeMS = int64(math.Round(8000.0 * math.Max(0, 1.0-ctx.CDRPct)))
		if rechargeMS < 500 {
			rechargeMS = 500
		}
	}
	c.eRechargeMS = rechargeMS
	if c.eNextChargeMS == 0 {
		c.eNextChargeMS = now + rechargeMS
	}
	c.eGcdEndMS = now + 4000

	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := Aimed(startX, startY, aimX, aimY, 480, true)
	epoch := c.castEpoch

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{c.eCooldownEventLocked(now, 4000, false)},
		Fires: []FireEvent{{
			Template:        capSkillE,
			StartX:          startX,
			StartY:          startY,
			DestX:           destX,
			DestY:           destY,
			Speed:           600, // XML/Python: iFlyRange=480, iLifeTime=800 -> 600 px/s
			DamageMult:      0.76,
			School:          "physical",
			Piercing:        true,
			ThroughWalls:    true,
			BlockEndsBullet: true,
			HitRadius:       72,
			OnEnd: func(endX, endY int16) ActionResult {
				c.mu.Lock()
				cancelled := c.castEpoch != epoch
				rx, ry := c.lastPosX, c.lastPosY
				c.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					Fires: []FireEvent{{
						Template:        capSkillEReturn,
						StartX:          endX,
						StartY:          endY,
						DestX:           rx,
						DestY:           ry,
						Speed:           800,
						LifeMS:          5000,
						DamageMult:      1.59,
						School:          "physical",
						Piercing:        true,
						ThroughWalls:    true,
						BlockEndsBullet: true,
						ReturnToCaster:  true,
						HitRadius:       72,
					}},
				}
			},
		}},
	}
}

func (c *CaptainBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	c.readyUntil = now + 500
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: capSkillSpace, CooldownMS: 30000}},
		Moves: []MoveEvent{{
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Speed:    0,
			MoveType: 5,
		}},
		Skills: []SkillEvent{{
			Template: capSkillSpace,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Ready:    1,
		}},
	}
}

func (c *CaptainBehavior) useSkillR(ctx *ActorContext, targetID uint32) ActionResult {
	if targetID == 0 {
		return ActionResult{}
	}
	tx, ty := ctx.PosX, ctx.PosY
	if len(ctx.Actors) > 0 {
		found := false
		for _, a := range ctx.Actors {
			if a.ID == targetID && a.Alive && a.Camp == ctx.Camp {
				if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 600 {
					tx, ty = a.X, a.Y
					found = true
				}
				break
			}
		}
		if !found {
			return ActionResult{}
		}
	} else if targetID != ctx.ActorID {
		return ActionResult{}
	}

	targets := []uint32{ctx.ActorID}
	if targetID != ctx.ActorID {
		targets = append(targets, targetID)
	}
	buffs := make([]BuffEvent, 0, len(targets)*2)
	for _, tid := range targets {
		buffs = append(buffs,
			BuffEvent{TargetID: tid, TemplateID: capBuffRBlock, InstID: capBuffRBlock, Stacks: 1, DurationMS: 1250},
			BuffEvent{TargetID: tid, TemplateID: capBuffRCCResist, InstID: capBuffRCCResist, Stacks: 1, DurationMS: 1250},
		)
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: capSkillR, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: capSkillR,
			TargetID: targetID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
		}},
		Buffs: buffs,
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
		var cds []CooldownEvent
		c.mu.Lock()
		if c.eNextChargeMS > 0 {
			now := time.Now().UnixMilli()
			c.eNextChargeMS -= 1200
			if c.eNextChargeMS < now {
				c.eNextChargeMS = now
			}
			c.rechargeELocked(now)
			cds = append(cds, c.eCooldownEventLocked(now, 0, true))
		}
		c.mu.Unlock()
		return ActionResult{
			Cooldowns: cds,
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

	wasReady := c.readyUntil > 0
	c.castEpoch++
	c.readyUntil = 0
	kept := c.shieldRuns[:0]
	for _, r := range c.shieldRuns {
		if r.targetID != ctx.ActorID {
			kept = append(kept, r)
		}
	}
	c.shieldRuns = kept
	if wasReady {
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: capSkillSpace}},
		}
	}
	return ActionResult{}
}

func (c *CaptainBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	if ctx != nil {
		c.lastPosX = ctx.PosX
		c.lastPosY = ctx.PosY
	}
	var res ActionResult

	// 1. Space 500ms windup: interrupt by hard CC (1583 + 10s break CD) or complete Courage shield AoE (360px)
	if c.readyUntil > 0 && ctx != nil {
		if ctx.Controlled {
			c.readyUntil = 0
			c.castEpoch++
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: capSkillSpace})
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: capSkillSpace, CooldownMS: 10000})
		} else if nowMS >= c.readyUntil {
			c.readyUntil = 0
			res.Skills = append(res.Skills, SkillEvent{
				Template: capSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Ready:    0,
			})
			totalShield := int32(math.Round(effectivePhysAttackLocked(ctx) * 7.2))
			for _, aid := range alliesInRangeLocked(ctx, 360) {
				res.Shields = append(res.Shields, ShieldEvent{TargetID: aid, Amount: totalShield})
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: aid, TemplateID: capBuffSpaceSh, InstID: capBuffSpaceSh, Stacks: 1, DurationMS: 5000},
					BuffEvent{TargetID: aid, TemplateID: capBuffSpaceCC, InstID: capBuffSpaceCC, Stacks: 1, DurationMS: 5000},
					BuffEvent{TargetID: aid, TemplateID: capBuffSpaceSpd, InstID: capBuffSpaceSpd, Stacks: 1, DurationMS: 5000},
				)
				c.shieldRuns = append(c.shieldRuns, captainShieldDecay{
					targetID: aid,
					total:    totalShield,
					nextMS:   nowMS + 500,
				})
			}
		}
	}

	// 2. Command aura every 1000ms (allies within 480px)
	if ctx != nil {
		if c.lastAuraMS == 0 {
			c.lastAuraMS = nowMS
		} else if nowMS-c.lastAuraMS >= 1000 {
			c.lastAuraMS = nowMS
			for _, aid := range alliesInRangeLocked(ctx, 480) {
				res.Buffs = append(res.Buffs, auraBuffsLocked(aid)...)
			}
		}
	}

	// 3. E charge recharge (max 2, every 8000ms) -> notify client 1572
	if c.rechargeELocked(nowMS) {
		res.Cooldowns = append(res.Cooldowns, c.eCooldownEventLocked(nowMS, 0, true))
	}

	// 4. Space shield decay (-10% every 500ms for 5000ms)
	if len(c.shieldRuns) > 0 {
		kept := c.shieldRuns[:0]
		for i := range c.shieldRuns {
			run := &c.shieldRuns[i]
			if nowMS >= run.nextMS {
				run.step++
				run.nextMS += 500
				targetRemoved := int32(math.Round(float64(run.total) * float64(run.step) / 10.0))
				delta := targetRemoved - run.prevRemoved
				run.prevRemoved = targetRemoved
				if delta > 0 {
					res.Shields = append(res.Shields, ShieldEvent{TargetID: run.targetID, Amount: -delta})
				}
				if run.step >= 10 {
					res.Buffs = append(res.Buffs,
						BuffEvent{Remove: true, TargetID: run.targetID, TemplateID: capBuffSpaceSh, InstID: capBuffSpaceSh},
						BuffEvent{Remove: true, TargetID: run.targetID, TemplateID: capBuffSpaceCC, InstID: capBuffSpaceCC},
						BuffEvent{Remove: true, TargetID: run.targetID, TemplateID: capBuffSpaceSpd, InstID: capBuffSpaceSpd},
					)
					continue
				}
			}
			kept = append(kept, *run)
		}
		c.shieldRuns = kept
	}

	return res
}
