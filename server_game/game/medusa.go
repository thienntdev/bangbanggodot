package game

import (
	"math"
	"sync"
	"time"
)

const (
	mdTankID       uint32 = 10000058
	mdBasicSnake   uint32 = 333100
	mdPassiveID    uint32 = 333101
	mdPassiveTrig2 uint32 = 333102
	mdBuffCurseDeb uint32 = 333112 // AttrAllPierce -10% per stack (max 5 stacks, 3000ms per garage.json 333401)
	mdBuffCurse1   uint32 = 333121
	mdBuffCurse2   uint32 = 333122
	mdBuffCurse3   uint32 = 333123
	mdBuffCurse4   uint32 = 333124
	mdBuffPetrify  uint32 = 333125 // Petrify stun 500ms at 5th stack

	mdSkillE     uint32 = 333201 // Bi Thuat Di Xa
	mdBulletEBnc uint32 = 333211 // Chain bounce snake

	mdSkillSpace   uint32 = 333301 // Ma Xa Chi Xuc (Energy Immune shield 1000ms initial)
	mdBuffSpAura   uint32 = 333302 // EffectType 81
	mdBuffSpSlow   uint32 = 333303 // -25% MoveSpeed
	mdBuffSpBan    uint32 = 333304 // BanActions ValB=5 (bans basic slot 0 & Space slot 2)
	mdBuffSpCost   uint32 = 333305 // EffectType 38
	mdBulletSpWave uint32 = 333311 // Piercing wave snake (3-fan -15/0/+15 deg)

	mdSkillR    uint32 = 333401 // Anh Nhin Tu Than
	mdBuffRStun uint32 = 333402 // Petrify stun 1000ms

	mdBasicSpeed   int16   = 565
	mdBasicLifeMS  int64   = 850
	mdBasicRange   float64 = 480
	mdCurseDurMS   uint32  = 3000
	mdPetrifyDurMS uint32  = 500
	mdCurseMPSteal int32   = 5

	mdECooldownMS  uint32  = 8000
	mdEMaxCharges          = 2
	mdELockoutMS   int64   = 3000
	mdERange       float64 = 600
	mdESpeed       int16   = 400
	mdELifeMS      int64   = 1500
	mdEBounceRange float64 = 336
	mdEBounceSpeed int16   = 224
	mdEBounceLife  int64   = 1500
	mdEEMPDamage   int32   = 10
	mdEMaxHits             = 5

	mdSpaceCooldownMS   uint32  = 15000
	mdSpaceTickMS       int     = 500
	mdSpaceTickMPCost   int32   = 25
	mdSpaceRange        float64 = 600
	mdSpaceWaveSpeed    int16   = 857
	mdSpaceWaveLifeMS   int64   = 700
	mdSpaceSafetyBuffMS uint32  = 15000

	mdRCooldownMS uint32  = 10000
	mdRWindupMS   int     = 500
	mdRRange      float64 = 480
	mdRAngleDeg   float64 = 60
)

var (
	mdChannelAllBuffs     = []uint32{mdSkillSpace, mdBuffSpAura, mdBuffSpSlow, mdBuffSpBan, mdBuffSpCost}
	mdChannelNonShieldBuf = []uint32{mdBuffSpAura, mdBuffSpSlow, mdBuffSpBan, mdBuffSpCost}
)

var (
	_ CursorAimUpdatable = (*MedusaBehavior)(nil)
	_ MoveLockable       = (*MedusaBehavior)(nil)
	_ ControlBehavior    = (*MedusaBehavior)(nil)
)

func init() {
	RegisterTankBehavior(mdTankID, func() ActorBehavior {
		return &MedusaBehavior{}
	})
}

type mdCurseFallback struct {
	stacks    int
	expiresAt int64
}

// MedusaBehavior implements Medusa (10000058) matching medusa_actions.py + XML + garage.json 333100..333401.
type MedusaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	clock func() int64

	epoch        uint64
	windupEpoch  uint64
	channelEpoch uint64
	spawnSent    bool

	eInit         bool
	eCharges      int
	eNextChargeMS int64
	eLockUntilMS  int64

	eFallbackVisited map[uint32]bool
	eFallbackHop     int

	channelActive bool
	channelDestX  int16
	channelDestY  int16
	shieldEndMS   int64

	rCasting     bool
	rCastUntilMS int64

	curses map[uint32]mdCurseFallback
}

func (m *MedusaBehavior) now() int64 {
	if m.clock != nil {
		return m.clock()
	}
	return time.Now().UnixMilli()
}

// IsMoveLocked returns true during R (333401) 500ms windup animation.
func (m *MedusaBehavior) IsMoveLocked(nowMS int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rCasting && nowMS < m.rCastUntilMS
}

// UpdateCursorAim handles C514 RequestCacheSkillDestPos during Space (333301) channel
// without blocking free WASD movement.
func (m *MedusaBehavior) UpdateCursorAim(destX, destY int16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.channelActive {
		return
	}
	m.channelDestX = destX
	m.channelDestY = destY
}

// OnSpawn resets transient channel/windup state while preserving E multi-charge progress across respawns.
func (m *MedusaBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.epoch++
	m.windupEpoch++
	m.channelEpoch++
	m.spawnSent = false
	m.channelActive = false
	m.rCasting = false
	m.rCastUntilMS = 0
	m.eFallbackVisited = nil
	m.eFallbackHop = 0
	m.curses = make(map[uint32]mdCurseFallback)
	if !m.eInit {
		m.eInit = true
		m.eCharges = mdEMaxCharges
		m.eNextChargeMS = 0
		m.eLockUntilMS = 0
	}
}

// OnSpawnResult registers Medusa's permanent passive buffs (333101/333102) and syncs E charges.
func (m *MedusaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	now := m.now()
	if !m.eInit {
		m.eInit = true
		m.eCharges = mdEMaxCharges
	}
	rechargeMS := int64(ScaleCooldownMS(mdECooldownMS, ctx.CDRPct))
	m.advanceChargesLocked(now, rechargeMS)

	var res ActionResult
	if !m.spawnSent {
		m.spawnSent = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: mdPassiveID, InstID: mdPassiveID},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: mdPassiveTrig2, InstID: mdPassiveTrig2},
		)
	}
	res.Cooldowns = append(res.Cooldowns, m.buildECooldownEventLocked(now))
	return res
}

// OnBasicAttack fires basic energy snake 333100 (delegates to OnUseSkill slot 0).
func (m *MedusaBehavior) OnBasicAttack(ctx *ActorContext, targetX, targetY int16) ActionResult {
	return m.OnUseSkill(ctx, 0, 0, targetX, targetY)
}

// OnUseSkill handles Medusa basic attack (0), E (333201), Space (333301), and R (333401).
func (m *MedusaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	slot := NormalizeCooldownSlot(slotNo)
	now := m.now()

	m.mu.Lock()
	defer m.mu.Unlock()

	if m.rCasting && now < m.rCastUntilMS {
		return ActionResult{}
	}

	switch slot {
	case 0: // Basic attack: 333100 (Speed 565, LifeMS 850, 480px fixed flight range, 1.0x Energy)
		ax, ay := aimFallback(ctx.PosX, ctx.PosY, destX, destY, mdBasicRange)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, ax, ay, int16(mdBasicRange), true)
		fireCD := ctx.FireIntervalMS
		if fireCD == 0 && ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		if fireCD == 0 {
			fireCD = 1000
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       mdBasicSnake,
				CooldownMS:    fireCD,
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   mdBasicSnake,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      mdBasicSpeed,
				LifeMS:     mdBasicLifeMS,
				School:     "energy",
				DamageMult: 1.0,
				Basic:      true,
			}},
		}
	case 1: // E: Bi Thuat Di Xa (333201)
		if !m.eInit {
			m.eInit = true
			m.eCharges = mdEMaxCharges
		}
		rechargeMS := int64(ScaleCooldownMS(mdECooldownMS, ctx.CDRPct))
		m.advanceChargesLocked(now, rechargeMS)
		if m.eCharges <= 0 || now < m.eLockUntilMS {
			return ActionResult{}
		}
		tgt, ok := findMedusaTarget(ctx.Actors, ctx.Camp, ctx.IsTargetInStasis, ctx.PosX, ctx.PosY, targetID, destX, destY, mdERange, nil)
		if !ok {
			return ActionResult{}
		}

		wasFull := m.eCharges >= mdEMaxCharges
		m.eCharges--
		if wasFull || m.eNextChargeMS <= now {
			m.eNextChargeMS = now + rechargeMS
		}
		m.eLockUntilMS = now + mdELockoutMS

		visited := make(map[uint32]bool)
		m.eFallbackVisited = visited
		m.eFallbackHop = 0

		return ActionResult{
			Skills: []SkillEvent{{
				Template: mdSkillE,
				TargetID: tgt.ID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tgt.X,
				DestY:    tgt.Y,
			}},
			Cooldowns: []CooldownEvent{m.buildECooldownEventLocked(now)},
			Fires: []FireEvent{{
				Template:     mdSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tgt.X,
				DestY:        tgt.Y,
				TargetID:     tgt.ID,
				Speed:        mdESpeed,
				LifeMS:       mdELifeMS,
				ThroughWalls: true,
				School:       "energy",
				DamageMult:   1.51,
				ChainVisited: visited,
				ChainHop:     0,
			}},
		}

	case 2: // Space: Ma Xa Chi Xuc (333301)
		if m.channelActive {
			return ActionResult{}
		}
		if ctx.HasMP && ctx.MP < mdSpaceTickMPCost {
			return ActionResult{}
		}
		if ctx.Controlled || ctx.Stunned || ctx.SelfExiled {
			return ActionResult{}
		}

		aimX, aimY := aimFallback(ctx.PosX, ctx.PosY, destX, destY, mdSpaceRange)
		m.channelActive = true
		m.channelEpoch++
		chEpoch := m.channelEpoch
		m.channelDestX = aimX
		m.channelDestY = aimY
		m.shieldEndMS = now + 1000

		return ActionResult{
			Skills: []SkillEvent{{
				Template: mdSkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    aimX,
				DestY:    aimY,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: mdSkillSpace, InstID: mdSkillSpace, Stacks: 1, DurationMS: 1000},
				{TargetID: ctx.ActorID, TemplateID: mdBuffSpAura, InstID: mdBuffSpAura, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
				{TargetID: ctx.ActorID, TemplateID: mdBuffSpSlow, InstID: mdBuffSpSlow, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
				{TargetID: ctx.ActorID, TemplateID: mdBuffSpBan, InstID: mdBuffSpBan, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
				{TargetID: ctx.ActorID, TemplateID: mdBuffSpCost, InstID: mdBuffSpCost, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
			},
			Fires:   buildMedusaSpaceVolley(ctx.PosX, ctx.PosY, aimX, aimY),
			Delayed: []DelayedAction{m.nextSpaceTickActionLocked(ctx.ActorID, chEpoch)},
		}

	case 10: // R: Anh Nhin Tu Than (333401)
		aimX, aimY := aimFallback(ctx.PosX, ctx.PosY, destX, destY, mdRRange)
		offX, offY := scaledDirectionOffset(ctx.PosX, ctx.PosY, aimX, aimY, mdRRange)

		m.rCasting = true
		m.rCastUntilMS = now + int64(mdRWindupMS)
		m.windupEpoch++
		wEpoch := m.windupEpoch
		actorID := ctx.ActorID
		camp := ctx.Camp

		return ActionResult{
			Skills: []SkillEvent{{
				Template: mdSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    aimX,
				DestY:    aimY,
				Ready:    1,
			}},
			Moves: []MoveEvent{{
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				MoveType: 5,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    mdSkillR,
				CooldownMS: mdRCooldownMS,
			}},
			Delayed: []DelayedAction{{
				DelayMS: mdRWindupMS,
				RunEx: func(live *DelayedContext) ActionResult {
					if live == nil {
						return ActionResult{}
					}
					m.mu.Lock()
					if !m.rCasting || wEpoch != m.windupEpoch {
						m.mu.Unlock()
						return ActionResult{}
					}
					m.rCasting = false
					if live.Controlled || live.Stunned || live.SelfExiled || live.Silenced {
						m.mu.Unlock()
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: mdSkillR}},
						}
					}
					startX, startY := live.PosX, live.PosY
					coneDestX := startX + offX
					coneDestY := startY + offY
					hasBuffFrom := live.HasBuffFrom
					liveActors := live.Actors
					m.mu.Unlock()

					return ActionResult{
						Skills: []SkillEvent{{
							Template: mdSkillR,
							StartX:   startX,
							StartY:   startY,
							DestX:    coneDestX,
							DestY:    coneDestY,
							Ready:    0,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:       "cone",
							Template:    mdSkillR,
							StartX:      startX,
							StartY:      startY,
							DestX:       coneDestX,
							DestY:       coneDestY,
							Radius:      mdRRange,
							AngleDeg:    mdRAngleDeg,
							School:      "energy",
							DamageMult:  1.87,
							ExactCenter: true,
							OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
								m.mu.Lock()
								defer m.mu.Unlock()
								hitNow := m.now()
								var cbRes ActionResult
								for _, tid := range hitTargets {
									if tid == 0 || tid == actorID {
										continue
									}
									cbRes.Buffs = append(cbRes.Buffs, BuffEvent{
										TargetID:   tid,
										TemplateID: mdBuffRStun,
										InstID:     mdBuffRStun,
										Stacks:     1,
										DurationMS: 1000,
									})
									m.applyCurseLocked(actorID, tid, hasBuffFrom, liveActors, camp, &cbRes, hitNow)
								}
								return cbRes
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

// OnBulletHit triggers _curse on enemy tank hits and drives E chain bounce + MP drain + CDR.
func (m *MedusaBehavior) OnBulletHit(ctx *ActorContext, template, targetID uint32) ActionResult {
	if ctx == nil || targetID == 0 || ctx.NonTankTarget || ctx.AttackerDead {
		return ActionResult{}
	}
	if ctx.SourceGen != 0 && ctx.TargetGen != nil && ctx.SourceGen != ctx.TargetGen(ctx.ActorID)+1 {
		return ActionResult{}
	}
	now := m.now()

	m.mu.Lock()
	defer m.mu.Unlock()

	var res ActionResult
	switch template {
	case mdBasicSnake, mdBulletSpWave:
		m.applyCurseLocked(ctx.ActorID, targetID, ctx.HasBuffFrom, ctx.Actors, ctx.Camp, &res, now)

	case mdSkillE, mdBulletEBnc:
		m.applyCurseLocked(ctx.ActorID, targetID, ctx.HasBuffFrom, ctx.Actors, ctx.Camp, &res, now)
		res.TargetMPs = append(res.TargetMPs, TargetMPEvent{TargetID: targetID, Delta: -mdEEMPDamage})

		rechargeMS := int64(ScaleCooldownMS(mdECooldownMS, ctx.CDRPct))
		if m.eInit {
			m.advanceChargesLocked(now, rechargeMS)
			if m.eNextChargeMS > now {
				m.eNextChargeMS -= rechargeMS / 10
				m.advanceChargesLocked(now, rechargeMS)
			}
			cdEv := m.buildECooldownEventLocked(now)
			if cdEv.CooldownMS == 0 {
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:     1,
					SkillID:    mdSkillE,
					CooldownMS: 0,
					ServerOnly: true,
				})
			}
			res.Cooldowns = append(res.Cooldowns, cdEv)
		}

		visited := ctx.ChainVisited
		hop := ctx.ChainHop
		if visited == nil {
			if m.eFallbackVisited == nil {
				m.eFallbackVisited = make(map[uint32]bool)
			}
			visited = m.eFallbackVisited
			hop = m.eFallbackHop
		}
		visited[targetID] = true
		nextHop := hop + 1
		if ctx.ChainVisited == nil {
			m.eFallbackHop = nextHop
		}

		if nextHop < mdEMaxHits {
			hx, hy := ctx.HitX, ctx.HitY
			if hx == 0 && hy == 0 {
				hx, hy = ctx.TargetX, ctx.TargetY
			}
			if hx == 0 && hy == 0 {
				hx, hy = ctx.PosX, ctx.PosY
			}
			if nextTgt, ok := findMedusaTarget(ctx.Actors, ctx.Camp, ctx.IsTargetInStasis, hx, hy, 0, hx, hy, mdEBounceRange, visited); ok {
				nextMult := 1.51 * math.Pow(1.10, float64(nextHop))
				res.Fires = append(res.Fires, FireEvent{
					Template:     mdBulletEBnc,
					StartX:       hx,
					StartY:       hy,
					DestX:        nextTgt.X,
					DestY:        nextTgt.Y,
					TargetID:     nextTgt.ID,
					Speed:        mdEBounceSpeed,
					LifeMS:       mdEBounceLife,
					ThroughWalls: true,
					School:       "energy",
					DamageMult:   nextMult,
					ChainVisited: visited,
					ChainHop:     nextHop,
				})
			}
		}
	}
	return res
}

// OnTick syncs E charge recovery for the HUD and cancels active Space channel or R windup under CC/silence.
func (m *MedusaBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	var res ActionResult
	if m.eInit && m.eCharges < mdEMaxCharges && m.eNextChargeMS > 0 && nowMS >= m.eNextChargeMS {
		prev := m.eCharges
		rechargeMS := int64(ScaleCooldownMS(mdECooldownMS, ctx.CDRPct))
		m.advanceChargesLocked(nowMS, rechargeMS)
		if m.eCharges != prev {
			cdEv := m.buildECooldownEventLocked(nowMS)
			if cdEv.CooldownMS == 0 {
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:     1,
					SkillID:    mdSkillE,
					CooldownMS: 0,
					ServerOnly: true,
				})
			}
			res.Cooldowns = append(res.Cooldowns, cdEv)
		}
	}

	if ctx.Controlled || ctx.Stunned || ctx.SelfExiled || ctx.Silenced {
		ccRes := m.interruptMaskedLocked(ctx.ActorID, nowMS, true, true)
		res.Buffs = append(res.Buffs, ccRes.Buffs...)
		res.Cooldowns = append(res.Cooldowns, ccRes.Cooldowns...)
		res.SkillStops = append(res.SkillStops, ccRes.SkillStops...)
	}
	return res
}

// OnControl interrupts Space channel and/or R windup immediately upon receiving matching CC or silence/skill-ban.
func (m *MedusaBehavior) OnControl(ctx *ActorContext, _ uint32, buffTemplate uint32) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	cancelSpace, cancelR := medusaInterruptMask(buffTemplate)
	if !cancelSpace && !cancelR {
		return ActionResult{}
	}
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.interruptMaskedLocked(ctx.ActorID, now, cancelSpace, cancelR)
}

// OnTakeDamage cleans up Space channel and R windup when Medusa dies.
func (m *MedusaBehavior) OnTakeDamage(ctx *ActorContext, _ uint32, _ int32, _ bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	res := m.interruptMaskedLocked(ctx.ActorID, now, true, true)
	m.epoch++
	m.curses = make(map[uint32]mdCurseFallback)
	return res
}

func (m *MedusaBehavior) nextSpaceTickActionLocked(actorID uint32, chEpoch uint64) DelayedAction {
	return DelayedAction{
		DelayMS: mdSpaceTickMS,
		RunEx: func(live *DelayedContext) ActionResult {
			if live == nil {
				return ActionResult{}
			}
			tickNow := m.now()
			m.mu.Lock()
			defer m.mu.Unlock()
			if !m.channelActive || chEpoch != m.channelEpoch {
				return ActionResult{}
			}
			if live.Controlled || live.Stunned || live.SelfExiled || live.Silenced {
				return m.endChannelResultLocked(actorID, false, tickNow)
			}
			if live.HasMP && live.MP < mdSpaceTickMPCost {
				return m.endChannelResultLocked(actorID, true, tickNow)
			}

			aimX, aimY := aimFallback(live.PosX, live.PosY, m.channelDestX, m.channelDestY, mdSpaceRange)
			m.shieldEndMS = tickNow + 1000
			return ActionResult{
				MPGain: -mdSpaceTickMPCost,
				Buffs: []BuffEvent{
					{TargetID: actorID, TemplateID: mdSkillSpace, InstID: mdSkillSpace, Stacks: 1, DurationMS: 1000},
					{TargetID: actorID, TemplateID: mdBuffSpAura, InstID: mdBuffSpAura, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
					{TargetID: actorID, TemplateID: mdBuffSpSlow, InstID: mdBuffSpSlow, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
					{TargetID: actorID, TemplateID: mdBuffSpBan, InstID: mdBuffSpBan, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
					{TargetID: actorID, TemplateID: mdBuffSpCost, InstID: mdBuffSpCost, Stacks: 1, DurationMS: mdSpaceSafetyBuffMS},
				},
				Fires:   buildMedusaSpaceVolley(live.PosX, live.PosY, aimX, aimY),
				Delayed: []DelayedAction{m.nextSpaceTickActionLocked(actorID, chEpoch)},
			}
		},
	}
}

func (m *MedusaBehavior) interruptMaskedLocked(actorID uint32, nowMS int64, cancelSpace, cancelR bool) ActionResult {
	var res ActionResult
	if cancelSpace && m.channelActive {
		res = m.endChannelResultLocked(actorID, false, nowMS)
	}
	if cancelR && m.rCasting {
		m.rCasting = false
		m.rCastUntilMS = 0
		m.windupEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: actorID, SkillID: mdSkillR})
	}
	return res
}

func (m *MedusaBehavior) endChannelResultLocked(actorID uint32, keepShield bool, now int64) ActionResult {
	m.channelActive = false
	m.channelEpoch++
	var res ActionResult
	if keepShield {
		for _, bid := range mdChannelNonShieldBuf {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true})
		}
		rem := m.shieldEndMS - now
		if rem > 500 {
			rem = 500
		}
		if rem <= 0 {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: actorID, TemplateID: mdSkillSpace, InstID: mdSkillSpace, Remove: true})
		} else {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   actorID,
				TemplateID: mdSkillSpace,
				InstID:     mdSkillSpace,
				Stacks:     1,
				DurationMS: uint32(rem),
			})
		}
	} else {
		for _, bid := range mdChannelAllBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true})
		}
	}
	m.shieldEndMS = 0
	res.Cooldowns = []CooldownEvent{{
		SlotNo:     2,
		SkillID:    mdSkillSpace,
		CooldownMS: mdSpaceCooldownMS,
	}}
	return res
}

func (m *MedusaBehavior) advanceChargesLocked(nowMS, rechargeMS int64) {
	if rechargeMS <= 0 {
		rechargeMS = int64(mdECooldownMS)
	}
	for m.eCharges < mdEMaxCharges && m.eNextChargeMS > 0 && nowMS >= m.eNextChargeMS {
		m.eCharges++
		if m.eCharges >= mdEMaxCharges {
			m.eNextChargeMS = 0
		} else {
			m.eNextChargeMS += rechargeMS
		}
	}
	if m.eCharges >= mdEMaxCharges {
		m.eNextChargeMS = 0
	}
}

func (m *MedusaBehavior) buildECooldownEventLocked(nowMS int64) CooldownEvent {
	waitUntil := m.eLockUntilMS
	if m.eCharges <= 0 && m.eNextChargeMS > waitUntil {
		waitUntil = m.eNextChargeMS
	}
	var waitMS uint32
	if waitUntil > nowMS {
		waitMS = uint32(waitUntil - nowMS)
	}
	var nextCharge uint64
	if m.eCharges < mdEMaxCharges && m.eNextChargeMS > nowMS {
		nextCharge = uint64(m.eNextChargeMS)
	}
	return CooldownEvent{
		SlotNo:        1,
		SkillID:       mdSkillE,
		CooldownMS:    waitMS,
		ExactCooldown: true,
		HasCount:      true,
		Count:         int8(m.eCharges),
		NextChargeMS:  nextCharge,
	}
}

func (m *MedusaBehavior) applyCurseLocked(
	casterID, targetID uint32,
	hasBuffFrom func(tid, buffTpl, cid uint32) bool,
	actors []ActorPosSnapshot,
	casterCamp uint8,
	res *ActionResult,
	now int64,
) {
	if targetID == 0 || targetID == casterID {
		return
	}
	for _, a := range actors {
		if a.ID == targetID && casterCamp != 0 && a.Camp == casterCamp {
			return
		}
	}

	res.MPGain += mdCurseMPSteal
	res.TargetMPs = append(res.TargetMPs, TargetMPEvent{
		TargetID: targetID,
		Delta:    -mdCurseMPSteal,
	})

	curStack := 0
	if hasBuffFrom != nil {
		for s := 4; s >= 1; s-- {
			if hasBuffFrom(targetID, mdBuffCurse1+uint32(s-1), casterID) {
				curStack = s
				break
			}
		}
	} else if m.curses != nil {
		if e, ok := m.curses[targetID]; ok && now < e.expiresAt {
			curStack = e.stacks
		}
	}

	if curStack > 0 {
		prevTpl := mdBuffCurse1 + uint32(curStack-1)
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: prevTpl,
			InstID:     prevTpl,
			Remove:     true,
		})
	}

	nextStack := curStack + 1
	if m.curses == nil {
		m.curses = make(map[uint32]mdCurseFallback)
	}
	if nextStack >= 5 {
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: mdBuffCurseDeb, InstID: mdBuffCurseDeb, Stacks: 0, DurationMS: mdCurseDurMS},
			BuffEvent{TargetID: targetID, TemplateID: mdBuffPetrify, InstID: mdBuffPetrify, Stacks: 1, DurationMS: mdPetrifyDurMS},
		)
		delete(m.curses, targetID)
		return
	}

	curTpl := mdBuffCurse1 + uint32(nextStack-1)
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: targetID, TemplateID: mdBuffCurseDeb, InstID: mdBuffCurseDeb, Stacks: 0, DurationMS: mdCurseDurMS},
		BuffEvent{TargetID: targetID, TemplateID: curTpl, InstID: curTpl, Stacks: 1, DurationMS: mdCurseDurMS},
	)
	m.curses[targetID] = mdCurseFallback{stacks: nextStack, expiresAt: now + int64(mdCurseDurMS)}
}

func buildMedusaSpaceVolley(sx, sy, destX, destY int16) []FireEvent {
	base := math.Atan2(float64(destY-sy), float64(destX-sx))
	budget := &VolleyBudget{PerTargetDecay: 0.75}
	fires := make([]FireEvent, 0, 3)
	for _, deg := range []float64{-15, 0, 15} {
		rad := base + deg*math.Pi/180.0
		ex := sx + int16(math.Round(mdSpaceRange*math.Cos(rad)))
		ey := sy + int16(math.Round(mdSpaceRange*math.Sin(rad)))
		fires = append(fires, FireEvent{
			Template:         mdBulletSpWave,
			StartX:           sx,
			StartY:           sy,
			DestX:            ex,
			DestY:            ey,
			Speed:            mdSpaceWaveSpeed,
			LifeMS:           mdSpaceWaveLifeMS,
			Piercing:         true,
			ThroughWalls:     true,
			School:           "energy",
			DamageMult:       1.0,
			StructureDmgMult: 0.25,
			Budget:           budget,
		})
	}
	return fires
}

func findMedusaTarget(
	actors []ActorPosSnapshot,
	casterCamp uint8,
	isInStasis func(uint32) bool,
	originX, originY int16,
	explicitID uint32,
	aimX, aimY int16,
	maxRange float64,
	visited map[uint32]bool,
) (ActorPosSnapshot, bool) {
	maxDistSq := maxRange * maxRange
	if explicitID != 0 {
		for _, a := range actors {
			if a.ID != explicitID {
				continue
			}
			if !a.Alive || a.Camp == casterCamp || a.Untargetable || a.IsStructure {
				return ActorPosSnapshot{}, false
			}
			if visited != nil && visited[a.ID] {
				return ActorPosSnapshot{}, false
			}
			if isInStasis != nil && isInStasis(a.ID) {
				return ActorPosSnapshot{}, false
			}
			dx := float64(a.X - originX)
			dy := float64(a.Y - originY)
			if dx*dx+dy*dy > maxDistSq {
				return ActorPosSnapshot{}, false
			}
			return a, true
		}
		return ActorPosSnapshot{}, false
	}

	refX, refY := aimX, aimY
	if refX == 0 && refY == 0 {
		refX, refY = originX, originY
	}
	var best ActorPosSnapshot
	bestScoreSq := math.MaxFloat64
	found := false
	for _, a := range actors {
		if !a.Alive || a.Camp == casterCamp || a.Untargetable || a.IsStructure {
			continue
		}
		if visited != nil && visited[a.ID] {
			continue
		}
		if isInStasis != nil && isInStasis(a.ID) {
			continue
		}
		odx := float64(a.X - originX)
		ody := float64(a.Y - originY)
		if odx*odx+ody*ody > maxDistSq {
			continue
		}
		adx := float64(a.X - refX)
		ady := float64(a.Y - refY)
		scoreSq := adx*adx + ady*ady
		if !found || scoreSq < bestScoreSq {
			best = a
			bestScoreSq = scoreSq
			found = true
		}
	}
	return best, found
}

func aimFallback(sx, sy, dx, dy int16, dist float64) (int16, int16) {
	if dx == sx && dy == sy {
		return sx + int16(math.Round(dist)), sy
	}
	return dx, dy
}

func scaledDirectionOffset(sx, sy, dx, dy int16, dist float64) (int16, int16) {
	vx := float64(dx - sx)
	vy := float64(dy - sy)
	norm := math.Hypot(vx, vy)
	if norm < 1e-6 {
		return int16(math.Round(dist)), 0
	}
	return int16(math.Round(dist * vx / norm)), int16(math.Round(dist * vy / norm))
}

func medusaInterruptMask(buffTemplate uint32) (cancelSpace, cancelR bool) {
	if buffTemplate == 357402 || buffTemplate == 367303 || buffTemplate == 354404 {
		return true, true
	}
	tpl, ok := GetBuffTemplate(buffTemplate)
	if !ok {
		return false, false
	}
	switch tpl.EffectType {
	case BuffEffectStun, BuffEffectCharm, BuffEffectTaunt, 56:
		return true, true
	case BuffEffectSilence:
		return tpl.Aspect == -1, tpl.Aspect == -1
	case BuffEffectBanSkills:
		valB := int32(tpl.EffectValB)
		return valB == 0 || (valB&4) != 0, valB == 0 || (valB&8) != 0
	case BuffEffectBanActions:
		if tpl.Aspect != -1 {
			return false, false
		}
		valB := int32(tpl.EffectValB)
		return valB == 0 || (valB&4) != 0, valB == 0 || (valB&8) != 0
	default:
		return false, false
	}
}
