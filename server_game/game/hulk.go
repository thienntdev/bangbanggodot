package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000034, func() ActorBehavior {
		return &HulkBehavior{}
	})
}

const (
	hulkTankID = 10000034

	// Skill IDs
	hulkBasicNormal = 308100
	hulkSkillE      = 308501
	hulkSkillEWarn  = 308521
	hulkSkillELand  = 308522
	hulkSkillSpace  = 308601
	hulkSkillR      = 308401

	// Buff IDs
	hulkBuffRegen      = 308101 // +6% MaxHP / 3000ms
	hulkBuffHealScale  = 308102 // up to +50% heal bonus by missing HP
	hulkBuffEJump      = 308502 // jumping FX (500ms)
	hulkBuffEStun      = 308512 // E stun (500ms)
	hulkBuffRage1      = 308601 // Space rage active (8s)
	hulkBuffRageSpd    = 308602 // +25% move speed (8s)
	hulkBuffRageSup    = 308603 // Space rage support (8s)
	hulkBuffRageHot    = 308604 // +3% MaxHP / 1000ms (8s)
	hulkBuffRageAtk    = 308631 // +5%/stack Attack (2s, max 20)
	hulkBuffRageAtkSpd = 308641 // +5%/stack FireRate (2s, max 20)
	hulkBuffRSlow      = 308402 // R -25% move speed (2s)
	hulkBuffRWeak      = 308403 // R -25% Attack (2s)
)

// HulkBehavior implements Hulk (10000034) combat logic matching BangBang_Offline/server/hulk_actions.py.
// Damage school: physical. Resource: no Mana (MP = 0, all skills cost 0 MP).
type HulkBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch     uint64
	eReadyUntil   int64
	lastRegenMS   int64
	rageEndMS     int64
	rageNextHotMS int64
	rageHotCnt    int
}

func (h *HulkBehavior) OnSpawn(ctx *ActorContext) {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UnixMilli()
	h.castEpoch++
	h.eReadyUntil = 0
	h.lastRegenMS = now
	h.rageEndMS = 0
	h.rageNextHotMS = 0
	h.rageHotCnt = 0
}

func (h *HulkBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRegen, InstID: hulkBuffRegen, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: hulkBuffHealScale, InstID: hulkBuffHealScale, Stacks: 1},
		},
	}
}

func (h *HulkBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UnixMilli()
	if h.lastRegenMS == 0 {
		h.lastRegenMS = now
	}

	switch slotNo {
	case 0:
		return h.useBasic(ctx)
	case 1:
		return h.useSkillE(ctx)
	case 2:
		return h.useSkillSpace(ctx, now)
	case 10:
		return h.useSkillR(ctx)
	}
	return ActionResult{}
}

func (h *HulkBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 336, true)
	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo: 0, SkillID: hulkBasicNormal, CooldownMS: ctx.FireIntervalMS, ExactCooldown: true,
		}},
		Fires: []FireEvent{{
			Template:   hulkBasicNormal,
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

func hulkLandingPos(walls, dashWalls, dynamicWater []WallRect, startX, startY, targetX, targetY int16, bounds ArenaBounds) (int16, int16) {
	obstacleWalls := dashWalls
	if len(obstacleWalls) == 0 {
		obstacleWalls = walls
	}
	return ClearTankLeapLanding(obstacleWalls, dynamicWater, startX, startY, targetX, targetY, bounds)
}

func (h *HulkBehavior) useSkillE(ctx *ActorContext) ActionResult {
	startX, startY := ctx.PosX, ctx.PosY
	intendedX, intendedY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 408, false)
	landX, landY := hulkLandingPos(ctx.Walls, ctx.DashWalls, ctx.DynamicWater, startX, startY, intendedX, intendedY, ctx.Bounds)

	epoch := h.castEpoch
	h.eReadyUntil = time.Now().UnixMilli() + 100
	actorID := ctx.ActorID
	camp := ctx.Camp
	castWalls := ctx.Walls
	castDashWalls := ctx.DashWalls
	castBounds := ctx.Bounds

	runJump := func(live *DelayedContext) ActionResult {
		h.mu.Lock()
		cancelled := h.castEpoch != epoch
		if !cancelled {
			h.eReadyUntil = 0
		}
		h.mu.Unlock()
		if cancelled {
			return ActionResult{}
		}
		jStartX, jStartY := startX, startY
		jLandX, jLandY := landX, landY
		if live != nil {
			if live.Controlled {
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: hulkSkillE}},
				}
			}
			jStartX, jStartY = live.PosX, live.PosY
			jBounds := live.Bounds
			if jBounds.Right <= jBounds.Left || jBounds.Bottom <= jBounds.Top {
				jBounds = castBounds
			}
			jDash := live.DashWalls
			if len(jDash) == 0 && len(castDashWalls) > 0 && len(castWalls) == 0 {
				jDash = castDashWalls
			}
			jLandX, jLandY = hulkLandingPos(castWalls, jDash, live.DynamicWater, jStartX, jStartY, landX, landY, jBounds)
		}
		dist := math.Hypot(float64(jLandX-jStartX), float64(jLandY-jStartY))
		speed := int16(math.Round(dist * 2.0))
		if speed < 1 {
			speed = 1
		}
		var jump ActionResult
		jump.Moves = []MoveEvent{{
			TargetID: actorID,
			DestX:    jLandX,
			DestY:    jLandY,
			Speed:    speed,
			MoveType: 4,
		}}
		jump.Skills = []SkillEvent{{
			Template: hulkSkillE,
			StartX:   jStartX,
			StartY:   jStartY,
			DestX:    jLandX,
			DestY:    jLandY,
		}}
		jump.Buffs = []BuffEvent{{
			TargetID: actorID, TemplateID: hulkBuffEJump, InstID: hulkBuffEJump, Stacks: 1, DurationMS: 500,
		}}
		jump.Delayed = []DelayedAction{{
			DelayMS: 500,
			Run: func() ActionResult {
				h.mu.Lock()
				cancelled2 := h.castEpoch != epoch
				h.mu.Unlock()
				if cancelled2 {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{{
						TargetID: actorID, TemplateID: hulkBuffEJump, InstID: hulkBuffEJump, Remove: true,
					}},
					Objects: []ObjectEvent{{
						Template:        hulkSkillELand,
						PosX:            jLandX,
						PosY:            jLandY,
						Camp:            camp,
						OwnerID:         actorID,
						LifeMS:          416,
						DestroyOnExpire: true,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   hulkSkillE,
						StartX:     jLandX,
						StartY:     jLandY,
						DestX:      jLandX,
						DestY:      jLandY,
						Radius:     168,
						School:     "physical",
						DamageMult: 1.55,
						OnHitBuffs: []uint32{hulkBuffEStun},
					}},
				}
			},
		}}
		return jump
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: hulkSkillE, CooldownMS: 10000}},
		Skills: []SkillEvent{{
			Template: hulkSkillE,
			StartX:   startX,
			StartY:   startY,
			DestX:    landX,
			DestY:    landY,
			Ready:    1,
		}},
		Objects: []ObjectEvent{{
			Template:        hulkSkillEWarn,
			PosX:            landX,
			PosY:            landY,
			Camp:            camp,
			OwnerID:         actorID,
			LifeMS:          600,
			DestroyOnExpire: true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				return runJump(nil)
			},
			RunEx: func(live *DelayedContext) ActionResult {
				return runJump(live)
			},
		}},
	}
}

func (h *HulkBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	h.rageEndMS = now + 8000
	h.rageNextHotMS = now + 1000
	h.rageHotCnt = 0

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: hulkSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: hulkSkillSpace,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRage1, InstID: hulkBuffRage1, Stacks: 1, DurationMS: 8000},
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRageSpd, InstID: hulkBuffRageSpd, Stacks: 1, DurationMS: 8000},
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRageSup, InstID: hulkBuffRageSup, Stacks: 1, DurationMS: 8000},
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRageHot, InstID: hulkBuffRageHot, Stacks: 1, DurationMS: 8000},
		},
	}
}

func (h *HulkBehavior) useSkillR(ctx *ActorContext) ActionResult {
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: hulkSkillR, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: hulkSkillR,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   hulkSkillR,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     192,
			School:     "physical",
			DamageMult: 1.63,
			OnHitBuffs: []uint32{hulkBuffRSlow, hulkBuffRWeak},
		}},
	}
}

func (h *HulkBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	return ActionResult{}
}

func (h *HulkBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	if ctx.Killed {
		h.castEpoch++
		h.eReadyUntil = 0
		h.rageEndMS = 0
		h.rageHotCnt = 0
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: hulkSkillE}},
		}
	}

	if isSkill || damage <= 0 {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	inRage := h.rageEndMS > now || (ctx.HasBuffFrom != nil && ctx.HasBuffFrom(ctx.ActorID, hulkBuffRage1, ctx.ActorID))
	if !inRage {
		return ActionResult{}
	}
	return ActionResult{
		HealSelfMissingPct: 0.03,
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 1, SkillID: hulkSkillE, Factor: 0.9},
			{SlotNo: 10, SkillID: hulkSkillR, Factor: 0.9},
		},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRageAtk, InstID: hulkBuffRageAtk, Stacks: 0, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: hulkBuffRageAtkSpd, InstID: hulkBuffRageAtkSpd, Stacks: 0, DurationMS: 2000},
		},
	}
}

func (h *HulkBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	var res ActionResult

	// 0. Interrupt E windup if CC'd before takeoff
	if ctx.Controlled && h.eReadyUntil > 0 && nowMS < h.eReadyUntil {
		h.castEpoch++
		h.eReadyUntil = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: hulkSkillE})
	}

	// Passive 308101 (+6% MaxHP / 3000ms) & Space HoT 308604 (+3% MaxHP / 1000ms)
	// are ticked natively by BattleState.TickBuffs (EffectType 27), so OnTick must not double-heal.
	if h.rageEndMS > 0 && nowMS >= h.rageEndMS {
		h.rageEndMS = 0
	}

	return res
}
