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
	cdBuffBurnH1  uint32 = 388115
	cdBuffKillStk uint32 = 388121
	cdBuffSpLock  uint32 = 388141

	cdSkillE      uint32 = 388201
	cdBuffEMP     uint32 = 388202
	cdBuffESlow   uint32 = 388203
	cdObjOrb      uint32 = 388206
	cdSkillOrbExp uint32 = 388211
	cdBuffOrbSlow uint32 = 388212
	cdObjGround   uint32 = 388213

	cdSkillSpace uint32 = 388301
	cdBuffSpWarn uint32 = 388301
	cdBuffSpCast uint32 = 388302
	cdObjSpWarn  uint32 = 388311
	cdBuffSpStun uint32 = 388322

	cdSkillR       uint32 = 388401
	cdSkillRBeam   uint32 = 388411
	cdBuffRDebuff  uint32 = 388411
	cdBuffRCost    uint32 = 388421
	cdSkillRCancel uint32 = 388431
	cdBuffREnd     uint32 = 388435
)

func init() {
	RegisterTankBehavior(cdTankID, func() ActorBehavior {
		return &ChuDuBehavior{eCharges: 3}
	})
}

type cdOrbState struct {
	id       uint64
	objID    uint32
	posX     int16
	posY     int16
	expireAt int64
	ignited  bool
}

type cdGroundState struct {
	posX      int16
	posY      int16
	nextTick  int64
	ticksLeft int
}

type cdBurnMark struct {
	endAt        int64
	nextDotAt    int64
	directStacks int
	chain        map[uint32]bool
}

// ChuDuBehavior implements Chu Du (10000112) matching chudu_actions.py.
type ChuDuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64 // incremented only on spawn/death
	readyEpoch    uint64 // incremented on ready windup cancel/CC
	mp            int32
	nextRegenAt   int64
	eCharges      int
	eNextChargeAt int64

	readySlot  uint8
	readyUntil int64

	nextOrbID uint64
	orbs      []*cdOrbState
	grounds   []*cdGroundState
	marks     map[uint32]*cdBurnMark
	rewarded  map[uint32]bool

	channelActive bool
	channelDestX  int16
	channelDestY  int16
	channelBeamAt int64
	channelCostAt int64
}

func (c *ChuDuBehavior) resetLocked(ctx *ActorContext, now int64, preserveCharges bool) {
	c.epoch++
	c.readyEpoch++
	c.mp = 100
	if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
		c.mp = ctx.Config.MP
	}
	c.nextRegenAt = now + 3000
	if !preserveCharges {
		c.eCharges = 3
		c.eNextChargeAt = 0
	}
	c.readySlot = 0
	c.readyUntil = 0
	c.orbs = nil
	c.grounds = nil
	c.marks = make(map[uint32]*cdBurnMark)
	c.rewarded = make(map[uint32]bool)
	c.channelActive = false
}

func (c *ChuDuBehavior) OnSpawn(ctx *ActorContext) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.resetLocked(ctx, time.Now().UnixMilli(), false)
}

func (c *ChuDuBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	c.mu.Lock()
	c.resetLocked(ctx, time.Now().UnixMilli(), true)
	mp := c.mp
	c.mu.Unlock()

	var buffs []BuffEvent
	for _, tid := range []uint32{388101, 388102, 388103, 388104, cdBuffSpLock} {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tid, Stacks: 1})
	}
	return ActionResult{
		MPGain:    mp,
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: cdSkillR, PreserveCooldown: true}},
	}
}

func (c *ChuDuBehavior) IsMoveLocked(nowMS int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.readyUntil > nowMS
}

// UpdateChannelAim handles C514 during R channel to steer the flame cone.
func (c *ChuDuBehavior) UpdateChannelAim(destX, destY int16) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.channelActive {
		c.channelDestX = destX
		c.channelDestY = destY
		return true
	}
	return false
}

func (c *ChuDuBehavior) addMPLocked(ctx *ActorContext, delta int32) int32 {
	maxMP := int32(100)
	if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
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

func cdScaledERechargeMS(cdrPct float64) int64 {
	if cdrPct <= 0 {
		return 8000
	}
	cd := int64(math.Round(8000.0 * (1.0 - cdrPct)))
	if cd < 500 {
		cd = 500
	}
	return cd
}

func (c *ChuDuBehavior) applyBurnLocked(targetID uint32, now int64, chain map[uint32]bool) []BuffEvent {
	direct := chain == nil
	if direct {
		chain = map[uint32]bool{targetID: true}
	} else {
		if chain[targetID] {
			return nil
		}
		chain[targetID] = true
	}
	if c.marks == nil {
		c.marks = make(map[uint32]*cdBurnMark)
	}
	old := c.marks[targetID]
	stacks := 1
	if old != nil && now < old.endAt {
		old.endAt = now + 2000
		if direct {
			if old.directStacks < 5 {
				old.directStacks++
			}
			stacks = old.directStacks
		}
	} else {
		if !direct {
			stacks = 0
		}
		c.marks[targetID] = &cdBurnMark{
			endAt:        now + 2000,
			nextDotAt:    now + 1000,
			directStacks: stacks,
			chain:        chain,
		}
	}
	buffs := []BuffEvent{{TargetID: targetID, TemplateID: cdBuffBurn3, Stacks: 1, DurationMS: 2000}}
	if direct {
		for hID := uint32(388115); hID <= 388119; hID++ {
			if hID != 388114+uint32(stacks) {
				buffs = append(buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: hID})
			}
		}
		buffs = append(buffs,
			BuffEvent{TargetID: targetID, TemplateID: cdBuffBurn1, Stacks: 0, DurationMS: 2000},
			BuffEvent{TargetID: targetID, TemplateID: cdBuffBurn2, Stacks: 0, DurationMS: 2000},
			BuffEvent{TargetID: targetID, TemplateID: 388114 + uint32(stacks), Stacks: 1, DurationMS: 2000},
		)
	}
	return buffs
}

func (c *ChuDuBehavior) explodeOrbLocked(ctx *ActorContext, orb *cdOrbState, now int64) ActionResult {
	epoch := c.epoch
	c.grounds = append(c.grounds, &cdGroundState{
		posX:      orb.posX,
		posY:      orb.posY,
		nextTick:  now + 1000,
		ticksLeft: 3,
	})
	var objs []ObjectEvent
	if orb.objID != 0 {
		objs = append(objs, ObjectEvent{ObjectID: orb.objID, Remove: true, DestroyOnExpire: true})
	}
	objs = append(objs, ObjectEvent{
		Template:        cdObjGround,
		PosX:            orb.posX,
		PosY:            orb.posY,
		Camp:            ctx.Camp,
		OwnerID:         ctx.ActorID,
		LifeMS:          3000,
		DestroyOnExpire: true,
	})
	return ActionResult{
		Skills:  []SkillEvent{{Template: cdSkillOrbExp, StartX: orb.posX, StartY: orb.posY, DestX: orb.posX, DestY: orb.posY}},
		Objects: objs,
		AreaHits: []AreaHitEvent{{
			Shape:                    "circle",
			Template:                 cdSkillOrbExp,
			StartX:                   orb.posX,
			StartY:                   orb.posY,
			DestX:                    orb.posX,
			DestY:                    orb.posY,
			Radius:                   168,
			ExactCenter:              true,
			School:                   "energy",
			DamageMult:               1.26,
			OnHitBuffs:               []uint32{cdBuffOrbSlow},
			RequireHPLossForCallback: true,
			OnAreaHitTargets: func(hits []uint32) ActionResult {
				if len(hits) == 0 {
					return ActionResult{}
				}
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.epoch != epoch {
					return ActionResult{}
				}
				hNow := time.Now().UnixMilli()
				var out ActionResult
				for _, tid := range hits {
					out.Buffs = append(out.Buffs, c.applyBurnLocked(tid, hNow, nil)...)
				}
				if c.eCharges < 3 && c.eNextChargeAt > hNow {
					rem := c.eNextChargeAt - hNow
					c.eNextChargeAt = hNow + int64(math.Round(float64(rem)*0.75))
					out.Cooldowns = append(out.Cooldowns, CooldownEvent{
						SlotNo:       1,
						SkillID:      cdSkillE,
						HasCount:     true,
						Count:        int8(c.eCharges),
						NextChargeMS: uint64(c.eNextChargeAt),
					})
				}
				return out
			},
		}},
	}
}

func (c *ChuDuBehavior) endChannelLocked(ctx *ActorContext) ActionResult {
	if !c.channelActive {
		return ActionResult{}
	}
	c.channelActive = false
	var buffs []BuffEvent
	for _, t := range []uint32{388401, 388402, 388403, 388404, 388405, 388406, 388421} {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: cdBuffREnd, Stacks: 1, DurationMS: 750})
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		SlotSwaps:      []SlotSwapEvent{{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000}},
		Cooldowns:      []CooldownEvent{{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000}},
		Buffs:          buffs,
	}
}

func (c *ChuDuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isBasic bool) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	if !ctx.Killed && !ctx.Controlled && !ctx.Silenced {
		return ActionResult{}
	}
	var res ActionResult
	if c.readyUntil > now || (ctx.Killed && c.readyUntil > 0) {
		slot := c.readySlot
		c.readyEpoch++
		c.readySlot = 0
		c.readyUntil = 0
		skillID := cdSkillSpace
		if slot == 10 {
			skillID = cdSkillR
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000})
		}
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: skillID})
	}
	if ctx.Killed {
		c.epoch++
		c.orbs = nil
		c.grounds = nil
		c.marks = make(map[uint32]*cdBurnMark)
		if c.channelActive {
			end := c.endChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
			res.Buffs = append(res.Buffs, end.Buffs...)
		}
		return res
	}
	if ctx.Silenced && c.channelActive {
		end := c.endChannelLocked(ctx)
		res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
		res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
		res.Buffs = append(res.Buffs, end.Buffs...)
	}
	return res
}

func cdInCone(startX, startY, destX, destY, px, py int16) bool {
	dx := float64(px - startX)
	dy := float64(py - startY)
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return true
	}
	if dist > 456 {
		return false
	}
	ax := float64(destX - startX)
	ay := float64(destY - startY)
	aLen := math.Hypot(ax, ay)
	if aLen <= 0 {
		return false
	}
	dot := (ax*dx + ay*dy) / (aLen * dist)
	return dot >= math.Cos(7.5*math.Pi/180.0)
}

func (c *ChuDuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	var res ActionResult
	epoch := c.epoch

	// Reset kill/assist deduplication once a previously rewarded enemy respawns alive
	for _, a := range ctx.Actors {
		if a.Alive && c.rewarded[a.ID] {
			delete(c.rewarded, a.ID)
		}
	}

	if c.nextRegenAt > 0 && nowMs >= c.nextRegenAt {
		c.nextRegenAt = nowMs + 3000
		res.MPGain += c.addMPLocked(ctx, 10)
	}

	if c.eCharges < 3 && c.eNextChargeAt > 0 && nowMs >= c.eNextChargeAt {
		c.eCharges++
		if c.eCharges < 3 {
			c.eNextChargeAt = nowMs + cdScaledERechargeMS(ctx.CDRPct)
		} else {
			c.eNextChargeAt = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      cdSkillE,
			HasCount:     true,
			Count:        int8(c.eCharges),
			NextChargeMS: uint64(c.eNextChargeAt),
		})
	}

	// Passive burn DoT (2.5% missing HP every 1000ms) + 120px contagion spread (safe iteration)
	type spreadReq struct {
		victimID uint32
		chain    map[uint32]bool
	}
	var pendingSpreads []spreadReq
	var expiredMarks []uint32
	for tid, mark := range c.marks {
		var target *ActorPosSnapshot
		for i := range ctx.Actors {
			if ctx.Actors[i].ID == tid {
				target = &ctx.Actors[i]
				break
			}
		}
		if target == nil || !target.Alive || nowMs > mark.endAt {
			expiredMarks = append(expiredMarks, tid)
			continue
		}
		if nowMs >= mark.nextDotAt {
			mark.nextDotAt += 1000
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:            "circle",
				Template:         cdBuffBurn3,
				TargetID:         tid,
				StartX:           target.X,
				StartY:           target.Y,
				DestX:            target.X,
				DestY:            target.Y,
				Radius:           50,
				ExactCenter:      true,
				Periodic:         true,
				School:           "energy",
				TargetMissingPct: 0.025,
			})
			for i := range ctx.Actors {
				v := &ctx.Actors[i]
				if !v.Alive || v.Camp == ctx.Camp || v.Untargetable || mark.chain[v.ID] {
					continue
				}
				if math.Hypot(float64(v.X-target.X), float64(v.Y-target.Y)) <= 120 {
					pendingSpreads = append(pendingSpreads, spreadReq{victimID: v.ID, chain: mark.chain})
				}
			}
		}
	}
	for _, tid := range expiredMarks {
		delete(c.marks, tid)
	}
	for _, sp := range pendingSpreads {
		res.Buffs = append(res.Buffs, c.applyBurnLocked(sp.victimID, nowMs, sp.chain)...)
	}

	// Orb expiration
	if len(c.orbs) > 0 {
		remaining := c.orbs[:0]
		for _, orb := range c.orbs {
			if nowMs >= orb.expireAt {
				exp := c.explodeOrbLocked(ctx, orb, nowMs)
				res.Skills = append(res.Skills, exp.Skills...)
				res.Objects = append(res.Objects, exp.Objects...)
				res.AreaHits = append(res.AreaHits, exp.AreaHits...)
			} else {
				remaining = append(remaining, orb)
			}
		}
		c.orbs = remaining
	}

	// Ground fire ticks (3x 1000ms for 0.30x energy)
	if len(c.grounds) > 0 {
		remGrounds := c.grounds[:0]
		for _, g := range c.grounds {
			if nowMs >= g.nextTick {
				g.ticksLeft--
				g.nextTick += 1000
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:                    "circle",
					Template:                 cdObjGround,
					StartX:                   g.posX,
					StartY:                   g.posY,
					DestX:                    g.posX,
					DestY:                    g.posY,
					Radius:                   168,
					ExactCenter:              true,
					School:                   "energy",
					DamageMult:               0.30,
					RequireHPLossForCallback: true,
					OnAreaHitTargets: func(hits []uint32) ActionResult {
						if len(hits) == 0 {
							return ActionResult{}
						}
						c.mu.Lock()
						defer c.mu.Unlock()
						if c.epoch != epoch {
							return ActionResult{}
						}
						hNow := time.Now().UnixMilli()
						var out ActionResult
						for _, tid := range hits {
							out.Buffs = append(out.Buffs, c.applyBurnLocked(tid, hNow, nil)...)
						}
						return out
					},
				})
			}
			if g.ticksLeft > 0 {
				remGrounds = append(remGrounds, g)
			}
		}
		c.grounds = remGrounds
	}

	if c.channelActive {
		if ctx.Silenced {
			end := c.endChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
			res.Buffs = append(res.Buffs, end.Buffs...)
			return res
		}
		curMP := c.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if nowMs >= c.channelCostAt {
			if curMP < 10 {
				end := c.endChannelLocked(ctx)
				res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
				res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
				res.Buffs = append(res.Buffs, end.Buffs...)
				return res
			}
			delta := c.addMPLocked(ctx, -10)
			if ctx.HasMP {
				delta = -10
			}
			res.MPGain += delta
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: cdBuffRCost, Stacks: 0, DurationMS: 500})
			if curMP-10 <= 0 {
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
			burnCB := func(hits []uint32) ActionResult {
				if len(hits) == 0 {
					return ActionResult{}
				}
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.epoch != epoch {
					return ActionResult{}
				}
				hNow := time.Now().UnixMilli()
				var out ActionResult
				for _, tid := range hits {
					out.Buffs = append(out.Buffs, c.applyBurnLocked(tid, hNow, nil)...)
				}
				return out
			}
			res.AreaHits = append(res.AreaHits,
				AreaHitEvent{
					Shape:                    "cone",
					Template:                 cdSkillRBeam,
					StartX:                   ctx.PosX,
					StartY:                   ctx.PosY,
					DestX:                    c.channelDestX,
					DestY:                    c.channelDestY,
					Radius:                   408,
					AngleDeg:                 15,
					ExactCenter:              true,
					School:                   "energy",
					DamageMult:               0.375,
					Lifesteal:                0.25,
					OnHitBuffs:               []uint32{cdBuffRDebuff},
					RequireHPLossForCallback: true,
					OnAreaHitTargets:         burnCB,
				},
				AreaHitEvent{
					Shape:                    "cone",
					Template:                 cdSkillRBeam,
					StartX:                   ctx.PosX,
					StartY:                   ctx.PosY,
					DestX:                    c.channelDestX,
					DestY:                    c.channelDestY,
					MinRadius:                408,
					Radius:                   456,
					AngleDeg:                 15,
					ExactCenter:              true,
					School:                   "energy",
					DamageMult:               0.375 * 1.5,
					Lifesteal:                0.25,
					OnHitBuffs:               []uint32{cdBuffRDebuff},
					RequireHPLossForCallback: true,
					OnAreaHitTargets:         burnCB,
				},
			)
			for _, orb := range c.orbs {
				if !orb.ignited && cdInCone(ctx.PosX, ctx.PosY, c.channelDestX, c.channelDestY, orb.posX, orb.posY) {
					orb.ignited = true
					if orb.expireAt > nowMs+1000 {
						orb.expireAt = nowMs + 1000
					}
				}
			}
		}
	}

	return res
}

func (c *ChuDuBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == cdBasicAttack {
		if ctx.AttackerDead {
			return ActionResult{}
		}
		return ActionResult{
			Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: cdBuffSpLock}},
		}
	}
	if template != cdSkillE {
		return ActionResult{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := c.epoch
	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.PosX, ctx.PosY
	}
	c.nextOrbID++
	orb := &cdOrbState{id: c.nextOrbID, posX: tx, posY: ty, expireAt: now + 8000}
	c.orbs = append(c.orbs, orb)

	res := ActionResult{
		Objects: []ObjectEvent{{
			Template:        cdObjOrb,
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          8000,
			DestroyOnExpire: true,
			OnSpawned: func(objID uint32) {
				c.mu.Lock()
				orb.objID = objID
				c.mu.Unlock()
			},
		}},
		AreaHits: []AreaHitEvent{{
			Shape:                    "circle",
			Template:                 cdSkillE,
			StartX:                   tx,
			StartY:                   ty,
			DestX:                    tx,
			DestY:                    ty,
			Radius:                   168,
			ExactCenter:              true,
			School:                   "energy",
			DamageMult:               1.47,
			OnHitBuffs:               []uint32{cdBuffESlow},
			RequireHPLossForCallback: true,
			OnAreaHitTargets: func(hits []uint32) ActionResult {
				if len(hits) == 0 {
					return ActionResult{}
				}
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.epoch != epoch {
					return ActionResult{}
				}
				hNow := time.Now().UnixMilli()
				var out ActionResult
				// 388202 (EffectType 82) natively ticks +5 MP / 400ms for 2000ms (+25 MP total) in BattleState.
				out.Buffs = append(out.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: cdBuffEMP, Stacks: 1, DurationMS: 2000})
				for _, tid := range hits {
					out.Buffs = append(out.Buffs, c.applyBurnLocked(tid, hNow, nil)...)
				}
				return out
			},
		}},
	}

	// Self-knockback if Chu Du is within (0, 168] of orb explosion and not CC-immune (channeling)
	if !c.channelActive {
		dist := math.Hypot(float64(ctx.PosX-tx), float64(ctx.PosY-ty))
		if dist > 0 && dist <= 168 {
			px, py := Aimed(tx, ty, ctx.PosX, ctx.PosY, int16(math.Round(dist+240)), true)
			px, py = ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, px, py, ctx.Bounds)
			res.Moves = append(res.Moves, MoveEvent{
				TargetID: ctx.ActorID,
				DestX:    px,
				DestY:    py,
				Speed:    720,
				MoveType: 1,
			})
		}
	}

	return res
}

func (c *ChuDuBehavior) rewardLocked(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx.NonTankTarget {
		return ActionResult{}
	}
	if c.rewarded == nil {
		c.rewarded = make(map[uint32]bool)
	}
	if c.rewarded[victimID] {
		return ActionResult{}
	}
	c.rewarded[victimID] = true
	now := time.Now().UnixMilli()
	res := ActionResult{
		MPGain: c.addMPLocked(ctx, 15),
		Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: cdBuffKillStk, Stacks: 0}},
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 2, SkillID: cdSkillSpace, ReduceMS: 1500},
		},
	}
	if !c.channelActive {
		res.CooldownPcts = append(res.CooldownPcts, CooldownPctEvent{SlotNo: 10, SkillID: cdSkillR, ReduceMS: 300})
	}
	if c.eCharges < 3 && c.eNextChargeAt > now {
		c.eNextChargeAt -= 400
		if c.eNextChargeAt < now {
			c.eNextChargeAt = now
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      cdSkillE,
			HasCount:     true,
			Count:        int8(c.eCharges),
			NextChargeMS: uint64(c.eNextChargeAt),
		})
	}
	return res
}

func (c *ChuDuBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rewardLocked(ctx, victimID)
}

func (c *ChuDuBehavior) OnAssist(ctx *ActorContext, victimID uint32) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.marks[victimID]; !ok {
		return ActionResult{}
	}
	return c.rewardLocked(ctx, victimID)
}

func (c *ChuDuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	isRCancel := (slotNo == 3 || slotNo == 10) && c.channelActive
	if (ctx.SlotOnCD && !isRCancel) || c.readyUntil > now {
		return ActionResult{}
	}
	epoch := c.epoch
	readyEpoch := c.readyEpoch
	startX, startY := ctx.PosX, ctx.PosY

	if isRCancel {
		return c.endChannelLocked(ctx)
	}
	if slotNo != 2 && startX == destX && startY == destY {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: cdBasicAttack, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}},
			Fires: []FireEvent{{
				Template:   cdBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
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
			c.eNextChargeAt = now + cdScaledERechargeMS(ctx.CDRPct)
		}
		tx, ty := destX, destY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
			tx, ty = Aimed(startX, startY, destX, destY, 480, true)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      cdSkillE,
				CooldownMS:   2000,
				HasCount:     true,
				Count:        int8(c.eCharges),
				NextChargeMS: uint64(c.eNextChargeAt),
			}},
			Fires: []FireEvent{{
				Template:        cdSkillE,
				StartX:          startX,
				StartY:          startY,
				DestX:           tx,
				DestY:           ty,
				Speed:           686,
				DamageMult:      0,
				School:          "energy",
				IgnoreActors:    true,
				ThroughWalls:    true,
				ExplodeOnExpire: true,
			}},
		}

	case 2:
		c.readySlot = 2
		c.readyUntil = now + 100
		return ActionResult{
			Skills:    []SkillEvent{{Template: cdSkillSpace, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: cdSkillSpace, CooldownMS: 30000}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					c.mu.Lock()
					valid := c.readyEpoch == readyEpoch
					if valid {
						c.readySlot = 0
						c.readyUntil = 0
					}
					c.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					if live != nil && live.Controlled {
						return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: cdSkillSpace}}}
					}
					sx, sy := startX, startY
					actors := ctx.Actors
					if live != nil {
						sx, sy = live.PosX, live.PosY
						if len(live.Actors) > 0 {
							actors = live.Actors
						}
					}
					var targets []ActorPosSnapshot
					for _, a := range actors {
						if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
							continue
						}
						targets = append(targets, a)
					}
					var buffs []BuffEvent
					buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: cdBuffSpCast, Stacks: 1, DurationMS: 750})
					var warnDelays []DelayedAction
					for _, tgt := range targets {
						buffs = append(buffs, BuffEvent{TargetID: tgt.ID, TemplateID: cdBuffSpWarn, Stacks: 1, DurationMS: 100})
						tx, ty := tgt.X, tgt.Y
						warnDelays = append(warnDelays, DelayedAction{
							DelayMS:     100,
							RunEvenDead: true,
							Run: func() ActionResult {
								return ActionResult{
									Objects: []ObjectEvent{{
										Template:        cdObjSpWarn,
										PosX:            tx,
										PosY:            ty,
										Camp:            ctx.Camp,
										OwnerID:         ctx.ActorID,
										LifeMS:          1000,
										DestroyOnExpire: true,
									}},
									Delayed: []DelayedAction{{
										DelayMS:     1000,
										RunEvenDead: true,
										Run: func() ActionResult {
											c.mu.Lock()
											defer c.mu.Unlock()
											if c.epoch != epoch {
												return ActionResult{}
											}
											hNow := time.Now().UnixMilli()
											res := ActionResult{
												AreaHits: []AreaHitEvent{{
													Shape:                    "circle",
													Template:                 cdSkillSpace,
													StartX:                   tx,
													StartY:                   ty,
													DestX:                    tx,
													DestY:                    ty,
													Radius:                   120,
													ExactCenter:              true,
													School:                   "energy",
													DamageMult:               3.23,
													OnHitBuffs:               []uint32{cdBuffSpStun},
													RequireHPLossForCallback: true,
													OnAreaHitTargets: func(hits []uint32) ActionResult {
														if len(hits) == 0 {
															return ActionResult{}
														}
														c.mu.Lock()
														defer c.mu.Unlock()
														if c.epoch != epoch {
															return ActionResult{}
														}
														bNow := time.Now().UnixMilli()
														var out ActionResult
														for _, tid := range hits {
															out.Buffs = append(out.Buffs, c.applyBurnLocked(tid, bNow, nil)...)
														}
														return out
													},
												}},
											}
											remaining := c.orbs[:0]
											for _, orb := range c.orbs {
												if math.Hypot(float64(orb.posX-tx), float64(orb.posY-ty)) <= 120 {
													exp := c.explodeOrbLocked(ctx, orb, hNow)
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
									}},
								}
							},
						})
					}
					return ActionResult{
						Skills:  []SkillEvent{{Template: cdSkillSpace, StartX: sx, StartY: sy, DestX: destX, DestY: destY}},
						Buffs:   buffs,
						Delayed: warnDelays,
					}
				},
			}},
		}

	case 3, 10:
		curMP := c.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if curMP < 10 {
			return ActionResult{}
		}
		c.readySlot = 10
		c.readyUntil = now + 300
		return ActionResult{
			Skills:    []SkillEvent{{Template: cdSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000}},
			Delayed: []DelayedAction{{
				DelayMS: 300,
				RunEx: func(live *DelayedContext) ActionResult {
					c.mu.Lock()
					defer c.mu.Unlock()
					if c.readyEpoch != readyEpoch {
						return ActionResult{}
					}
					c.readySlot = 0
					c.readyUntil = 0
					if live != nil && live.Controlled {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: cdSkillR}},
							Cooldowns:  []CooldownEvent{{SlotNo: 10, SkillID: cdSkillR, CooldownMS: 6000}},
						}
					}
					chNow := time.Now().UnixMilli()
					c.channelActive = true
					c.channelDestX = destX
					c.channelDestY = destY
					c.channelBeamAt = chNow + 300
					c.channelCostAt = chNow + 400
					var buffs []BuffEvent
					for _, t := range []uint32{388401, 388402, 388403, 388404, 388405, 388406} {
						buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: t, Stacks: 1})
					}
					return ActionResult{
						Skills:    []SkillEvent{{Template: cdSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY}},
						SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: cdSkillRCancel, KeepServerCooldown: true}},
						Buffs:     buffs,
					}
				},
			}},
		}
	}

	return ActionResult{}
}
