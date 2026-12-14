package game

import (
	"math"
	"sync"
	"time"
)

const (
	mnBasicBanana     = uint32(335100) // Banana (1.0x physical basic attack)
	mnBasicRange      = 480.0
	mnBasicSpeed      = int16(565)
	mnBasicLifeMS     = int64(850)

	mnObjPart         = uint32(335101) // Dropped component (5s)
	mnShieldPart      = uint32(335103) // Decaying shield 100% Attack (5s, -10% per 1s x4)
	mnPartLifeMS      = int64(5000)
	mnPartPickupR     = 72.0
	mnPartCDReduceMS  = uint32(4000)
	mnPartMPGain      = int32(10)
	mnPartShieldDurMS = uint32(5000)

	mnSkillE         = uint32(335201) // Gelu Paor! (max 3 stacks per garage/XML, 6000ms charge, 1000ms gap, 30 MP)
	mnEMPCost        = int32(30)
	mnMaxCharges     = 3
	mnEChargeCDMS    = uint32(6000)
	mnEGapCDMS       = uint32(1000)
	mnERange         = 480.0

	mnBulletTurret     = uint32(335211) // Rocket turret homing shot (0.5x physical basic)
	mnBulletTurretSpd  = int16(706)     // XML iFlyRange=600 / iLifeTime=850ms -> round(600*1000/850)=706 (600 px/s @0.85 basic pace)
	mnBulletTurretLife = int64(850)
	mnBuffTurretStack  = uint32(335212) // +2.5% damage per stack (up to 40 stacks, 1500ms)
	mnTurretStackDurMS = uint32(1500)
	mnObjTurret        = uint32(20006) // AINpc Rocket Turret (100% MaxHP, -5%/s decay, 20s)
	mnBuffTurretDecay  = uint32(335221)
	mnTurretLifeMS     = int64(20000)
	mnTurretDecayPct   = 0.05
	mnTurretFireIntMS  = int64(1000)
	mnTurretRange      = 480.0

	mnSkillSpace    = uint32(335301) // BEE DO BEE DO! (3.98x physical blast after 1s, 240px, -50% structure)
	mnObjPrepare2   = uint32(335304) // Warning zone visual (1s prepare + 3s device)
	mnObjDevice     = uint32(20007)  // Active BEE DO device visual (3s, initBuff 335321)
	mnBuffDevBanana = uint32(335311) // +25% 335100 damage from Minion (500ms, <=240px)
	mnBuffDevRocket = uint32(335312) // +25% 335211 damage from Minion turrets (500ms, <=240px)
	mnBuffDevSlow1  = uint32(335313) // -75% move speed (3s, 240..264px ring)
	mnBuffDevSlow2  = uint32(335314) // -75% attack speed (3s, 240..264px ring)
	mnBuffDevDR     = uint32(335315) // -25% incoming damage for Minion (500ms, <=264px)
	mnBuffDevVisual = uint32(335321) // Ring FX attached to 20007 (3s)
	mnSpaceCDMS     = uint32(25000)
	mnSpaceRange    = 600.0
	mnSpaceDelayMS  = int64(1000)
	mnDeviceLifeMS  = int64(3000)
	mnDeviceTickMS  = int64(100)
	mnDevInnerR     = 240.0
	mnDevOuterR     = 264.0

	mnSkillR       = uint32(335401) // Dong~Wastel! / Freeze Laser (1.99x physical, 600x96 rect after 600ms)
	mnBuffRFreeze  = uint32(335402) // Freeze (1250ms)
	mnRCDMS        = uint32(8000)
	mnRBreakCDMS   = uint32(3000)
	mnRWindupMS    = 600
	mnRLaserRange  = int16(600)
	mnRLaserHalfW  = 48.0
	mnRFreezeDurMS = uint32(1250)
)

type mnTurretState struct {
	objID      uint32
	seenAlive  bool
	x          int16
	y          int16
	gen        uint64
	nextFireMS int64
	endMS      int64
}

type mnDeviceState struct {
	prepObjID  uint32
	warnObjID  uint32
	devObjID   uint32
	x          int16
	y          int16
	gen        uint64
	startMS    int64
	nextAreaMS int64
	endMS      int64
	started    bool
}

type mnReadyCast struct {
	ep    uint64
	seq   uint64
	slot  uint8
	destX int16
	destY int16
}

type mnCooldownSnap struct {
	eCount int
	eRemMS int64
	gapRem int64
}

type mnShieldVersionRef struct {
	mu  sync.Mutex
	ver uint64
}

// MinionBehavior implements TankID 10000060 (Minion / MinionActions).
type MinionBehavior struct {
	DefaultBehavior
	mu    sync.Mutex
	nowFn func() int64

	initialized    bool
	dead           bool
	cooldownFrozen bool
	epoch          uint64
	spawnGen       uint64

	eCount        int
	eNextChargeMS int64
	eGapEndMS     int64

	turrets []*mnTurretState
	devices []*mnDeviceState
	drops   GroundDropTracker

	ready    *mnReadyCast
	readySeq uint64
}

var (
	_ ActorBehavior          = (*MinionBehavior)(nil)
	_ ControlBehavior        = (*MinionBehavior)(nil)
	_ MoveLockable           = (*MinionBehavior)(nil)
	_ DeadTickBehavior       = (*MinionBehavior)(nil)
	_ SpawnResultBehavior    = (*MinionBehavior)(nil)
	_ CooldownFreezeBehavior = (*MinionBehavior)(nil)
)

func init() {
	RegisterTankBehavior(10000060, func() ActorBehavior {
		return &MinionBehavior{}
	})
}

func (m *MinionBehavior) now() int64 {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now().UnixMilli()
}

func (m *MinionBehavior) ensureInitLocked() {
	if !m.initialized {
		m.initialized = true
		m.eCount = mnMaxCharges
	}
}

func mnPhysAttack(ctx *ActorContext) float64 {
	if ctx != nil && ctx.PhysAttack > 0 {
		return ctx.PhysAttack
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
		return ctx.Config.Combat.Attack
	}
	return 234
}

func mnInBounds(b ArenaBounds, x, y int16) bool {
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return true
	}
	return x >= b.Left && x <= b.Right && y >= b.Top && y <= b.Bottom
}

func (m *MinionBehavior) HasDeadTickWork(nowMS int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return (!m.cooldownFrozen && m.eNextChargeMS != 0) || len(m.turrets) > 0 || len(m.devices) > 0 || m.drops.Len() > 0
}

func (m *MinionBehavior) IsMoveLocked(nowMs int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.ready != nil
}

func (m *MinionBehavior) SnapshotCooldowns(nowMS int64) interface{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitLocked()
	m.cooldownFrozen = true
	var eRem, gapRem int64
	if m.eNextChargeMS > nowMS {
		eRem = m.eNextChargeMS - nowMS
	}
	if m.eGapEndMS > nowMS {
		gapRem = m.eGapEndMS - nowMS
	}
	return mnCooldownSnap{
		eCount: m.eCount,
		eRemMS: eRem,
		gapRem: gapRem,
	}
}

func (m *MinionBehavior) RestoreCooldowns(snap interface{}, nowMS int64) []CooldownEvent {
	s, ok := snap.(mnCooldownSnap)
	if !ok {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureInitLocked()
	m.cooldownFrozen = false
	m.eCount = s.eCount
	if s.eRemMS > 0 {
		m.eNextChargeMS = nowMS + s.eRemMS
	} else {
		m.eNextChargeMS = 0
	}
	if s.gapRem > 0 {
		m.eGapEndMS = nowMS + s.gapRem
	} else {
		m.eGapEndMS = 0
	}
	return []CooldownEvent{m.eCooldownEventLocked(nowMS)}
}

func (m *MinionBehavior) OnBulletHit(ctx *ActorContext, bulletTemplate uint32, targetID uint32) ActionResult {
	if ctx == nil || bulletTemplate != mnBulletTurret || targetID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:       targetID,
			TemplateID:     mnBuffTurretStack,
			Stacks:         0,
			DurationMS:     mnTurretStackDurMS,
			AllowNPCTarget: true,
		}},
	}
}

func (m *MinionBehavior) catchUpChargeLocked(nowMS int64, cdrPct float64) bool {
	if m.cooldownFrozen || m.eNextChargeMS == 0 {
		return false
	}
	step := int64(ScaleCooldownMS(mnEChargeCDMS, cdrPct))
	if step <= 0 {
		step = int64(mnEChargeCDMS)
	}
	changed := false
	for m.eNextChargeMS != 0 && m.eNextChargeMS <= nowMS {
		if m.eCount < mnMaxCharges {
			m.eCount++
			changed = true
		}
		if m.eCount < mnMaxCharges {
			m.eNextChargeMS += step
		} else {
			m.eNextChargeMS = 0
		}
	}
	return changed
}

func (m *MinionBehavior) eCooldownEventLocked(nowMS int64) CooldownEvent {
	var cdMS uint32
	if m.eCount > 0 {
		if m.eGapEndMS > nowMS {
			cdMS = uint32(m.eGapEndMS - nowMS)
		}
	} else if m.eNextChargeMS > nowMS {
		cdMS = uint32(m.eNextChargeMS - nowMS)
	}
	return CooldownEvent{
		SlotNo:        1,
		SkillID:       mnSkillE,
		CooldownMS:    cdMS,
		ExactCooldown: true,
		ClearCooldown: m.eCount > 0 && cdMS == 0,
		HasCount:      true,
		Count:         int8(m.eCount),
		NextChargeMS:  uint64(m.eNextChargeMS),
	}
}

func (m *MinionBehavior) interruptReadyLocked(actorID uint32, cdrPct float64, withBreakCD bool) ActionResult {
	if m.ready == nil {
		return ActionResult{}
	}
	m.ready = nil
	m.readySeq++
	res := ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: mnSkillR}},
	}
	if withBreakCD {
		res.Cooldowns = []CooldownEvent{{
			SlotNo:        10,
			SkillID:       mnSkillR,
			CooldownMS:    ScaleCooldownMS(mnRBreakCDMS, cdrPct),
			ExactCooldown: true,
		}}
	}
	return res
}

func (m *MinionBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.ensureInitLocked()
	if ctx != nil && ctx.RoundReset {
		m.eCount = mnMaxCharges
		m.eNextChargeMS = 0
		m.eGapEndMS = 0
		m.turrets = nil
		m.devices = nil
		m.drops.Reset()
	}
	m.dead = false
	m.cooldownFrozen = false
	m.epoch++
	m.spawnGen++
	m.ready = nil
	m.readySeq++
}

func (m *MinionBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.ensureInitLocked()
	now := m.now()
	var cdrPct float64
	if ctx != nil {
		cdrPct = ctx.CDRPct
	}
	if !m.cooldownFrozen {
		m.catchUpChargeLocked(now, cdrPct)
	}
	return ActionResult{
		Cooldowns: []CooldownEvent{m.eCooldownEventLocked(now)},
	}
}

func (m *MinionBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && templateID != 0) {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ready == nil || !noelWindupInterrupted(templateID, 10) {
		return ActionResult{}
	}
	return m.interruptReadyLocked(ctx.ActorID, ctx.CDRPct, true)
}

func (m *MinionBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.dead = true
	m.cooldownFrozen = false
	m.epoch++
	return m.interruptReadyLocked(ctx.ActorID, ctx.CDRPct, false)
}

func (m *MinionBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.SlotOnCD || ctx.SelfExiled || ctx.AttackerDead {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.ensureInitLocked()
	if m.dead || m.ready != nil {
		return ActionResult{}
	}

	now := m.now()
	if !m.cooldownFrozen {
		m.catchUpChargeLocked(now, ctx.CDRPct)
	}

	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(mnBasicRange), true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       mnBasicBanana,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:          mnBasicBanana,
				StartX:            ctx.PosX,
				StartY:            ctx.PosY,
				DestX:             tx,
				DestY:             ty,
				Speed:             mnBasicSpeed,
				LifeMS:            mnBasicLifeMS,
				DamageMult:        1.0,
				School:            "physical",
				Basic:             true,
				MarkBuff:          mnBuffDevBanana,
				MarkRequireCaster: true,
				MarkBonusMult:     1.25,
			}},
		}

	case 1:
		if m.eCount <= 0 {
			return ActionResult{}
		}
		if ctx.HasMP && ctx.MP < mnEMPCost {
			return ActionResult{}
		}
		if !mnInBounds(ctx.Bounds, destX, destY) {
			return ActionResult{}
		}
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > mnERange {
			return ActionResult{}
		}
		if !tankBodyClear(ctx.Walls, destX, destY, ctx.Bounds) || (len(ctx.DynamicWater) > 0 && !tankBodyClear(ctx.DynamicWater, destX, destY, ctx.Bounds)) {
			return ActionResult{}
		}

		m.eCount--
		if m.eNextChargeMS == 0 {
			m.eNextChargeMS = now + int64(ScaleCooldownMS(mnEChargeCDMS, ctx.CDRPct))
		}
		m.eGapEndMS = now + int64(mnEGapCDMS)

		turretHP := ctx.MaxHP
		if turretHP <= 0 && ctx.Config != nil {
			turretHP = ctx.Config.HP
		}
		if turretHP <= 0 {
			turretHP = 2250
		}
		var armor, eArmor int32
		if ctx.PhysArmor > 0 || ctx.EnergyArmor > 0 {
			armor = int32(math.Round(ctx.PhysArmor))
			eArmor = int32(math.Round(ctx.EnergyArmor))
		} else if ctx.Config != nil {
			armor = int32(math.Round(ctx.Config.Combat.Armor))
			eArmor = int32(math.Round(ctx.Config.Combat.EnergyDef))
		}

		tr := &mnTurretState{
			x:          destX,
			y:          destY,
			gen:        m.spawnGen,
			nextFireMS: now + mnTurretFireIntMS,
			endMS:      now + mnTurretLifeMS,
		}
		m.turrets = append(m.turrets, tr)

		return ActionResult{
			Cooldowns: []CooldownEvent{m.eCooldownEventLocked(now)},
			Skills: []SkillEvent{{
				Template: mnSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Objects: []ObjectEvent{{
				Template:         mnObjTurret,
				PosX:             destX,
				PosY:             destY,
				Camp:             ctx.Camp,
				OwnerID:          ctx.ActorID,
				LifeMS:           int(mnTurretLifeMS),
				ObjectKind:       5,
				DestroyOnExpire:  true,
				SkipAutoRemove:   true,
				RegisterNPC:      true,
				SpawnHP:          turretHP,
				SpawnMaxHP:       turretHP,
				SpawnArmor:       armor,
				SpawnEnergyArmor: eArmor,
				SpawnDecayPct:    mnTurretDecayPct,
				InitBuffs:        []uint32{mnBuffTurretDecay},
				OnSpawned: func(id uint32) {
					m.mu.Lock()
					tr.objID = id
					m.mu.Unlock()
				},
			}},
		}

	case 2:
		if !mnInBounds(ctx.Bounds, destX, destY) {
			return ActionResult{}
		}
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > mnSpaceRange {
			return ActionResult{}
		}
		dv := &mnDeviceState{
			x:       destX,
			y:       destY,
			gen:     m.spawnGen,
			startMS: now + mnSpaceDelayMS,
			endMS:   now + mnSpaceDelayMS + mnDeviceLifeMS,
		}
		m.devices = append(m.devices, dv)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    mnSkillSpace,
				CooldownMS: mnSpaceCDMS,
			}},
			Skills: []SkillEvent{{
				Template: mnSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Objects: []ObjectEvent{
				{
					Template:       mnSkillSpace,
					PosX:           destX,
					PosY:           destY,
					Camp:           ctx.Camp,
					OwnerID:        ctx.ActorID,
					LifeMS:         int(mnSpaceDelayMS),
					ObjectKind:     4,
					SkipAutoRemove: true,
					OnSpawned: func(id uint32) {
						m.mu.Lock()
						dv.prepObjID = id
						m.mu.Unlock()
					},
				},
				{
					Template:       mnObjPrepare2,
					PosX:           destX,
					PosY:           destY,
					Camp:           ctx.Camp,
					OwnerID:        ctx.ActorID,
					LifeMS:         int(mnSpaceDelayMS + mnDeviceLifeMS),
					ObjectKind:     4,
					SkipAutoRemove: true,
					OnSpawned: func(id uint32) {
						m.mu.Lock()
						dv.warnObjID = id
						m.mu.Unlock()
					},
				},
			},
		}

	case 3, 10:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, mnRLaserRange, true)
		m.readySeq++
		cast := &mnReadyCast{
			ep:    m.epoch,
			seq:   m.readySeq,
			slot:  10,
			destX: tx,
			destY: ty,
		}
		m.ready = cast
		sGen := m.spawnGen
		actorID := ctx.ActorID

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    mnSkillR,
				CooldownMS: mnRCDMS,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: mnSkillR,
				TargetID: actorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: mnRWindupMS,
				RunEx: func(live *DelayedContext) ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if live == nil || m.dead || m.spawnGen != sGen || m.ready != cast || m.readySeq != cast.seq {
						return ActionResult{}
					}
					if live.Stunned || live.SelfExiled || (live.CanCastSlot != nil && !live.CanCastSlot(10)) {
						return m.interruptReadyLocked(actorID, ctx.CDRPct, true)
					}
					m.ready = nil
					m.readySeq++
					rtx, rty := Aimed(live.PosX, live.PosY, cast.destX, cast.destY, mnRLaserRange, true)
					if live.PosX == rtx && live.PosY == rty {
						rtx = live.PosX + mnRLaserRange
						rty = live.PosY
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: mnSkillR,
							TargetID: actorID,
							StartX:   live.PosX,
							StartY:   live.PosY,
							DestX:    rtx,
							DestY:    rty,
							Ready:    0,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:       "rect",
							Template:    mnSkillR,
							StartX:      live.PosX,
							StartY:      live.PosY,
							DestX:       rtx,
							DestY:       rty,
							Radius:      float64(mnRLaserRange),
							HalfWidth:   mnRLaserHalfW,
							School:      "physical",
							DamageMult:  1.99,
							ExactCenter: true,
							OnHitBuffs:  []uint32{mnBuffRFreeze},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (m *MinionBehavior) dropComponentLocked(ctx *ActorContext, x, y int16, gen uint64, nowMS int64, res *ActionResult) {
	drop := m.drops.Add(mnObjPart, x, y, ctx.Camp, gen, nowMS+mnPartLifeMS, ctx.Actors)
	res.Objects = append(res.Objects, ObjectEvent{
		Template:       mnObjPart,
		PosX:           x,
		PosY:           y,
		Camp:           ctx.Camp,
		OwnerID:        ctx.ActorID,
		LifeMS:         int(mnPartLifeMS),
		ObjectKind:     4,
		SkipAutoRemove: true,
		OnSpawned: func(id uint32) {
			m.mu.Lock()
			drop.ObjID = id
			m.mu.Unlock()
		},
	})
}

func (m *MinionBehavior) applyDeviceAreaLocked(ctx *ActorContext, dv *mnDeviceState, res *ActionResult) {
	for _, a := range ctx.Actors {
		if !a.Alive || a.ID == 0 || a.Camp == ctx.Camp || a.Untargetable || a.InStasis {
			continue
		}
		dist := math.Hypot(float64(a.X-dv.x), float64(a.Y-dv.y))
		if dist <= mnDevInnerR {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: a.ID, TemplateID: mnBuffDevBanana, Stacks: 1, DurationMS: 500},
				BuffEvent{TargetID: a.ID, TemplateID: mnBuffDevRocket, Stacks: 1, DurationMS: 500},
			)
		}
		if dist >= mnDevInnerR && dist <= mnDevOuterR {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: a.ID, TemplateID: mnBuffDevSlow1, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: a.ID, TemplateID: mnBuffDevSlow2, Stacks: 1, DurationMS: 3000},
			)
		}
	}
	for _, npc := range ctx.NPCs {
		if !npc.Alive || npc.ID == 0 || npc.Camp == ctx.Camp || npc.Untargetable || npc.InStasis || npc.MaxHP < 0 {
			continue
		}
		dist := math.Hypot(float64(npc.X-dv.x), float64(npc.Y-dv.y))
		if dist <= mnDevInnerR {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: npc.ID, TemplateID: mnBuffDevBanana, Stacks: 1, DurationMS: 500, AllowNPCTarget: true},
				BuffEvent{TargetID: npc.ID, TemplateID: mnBuffDevRocket, Stacks: 1, DurationMS: 500, AllowNPCTarget: true},
			)
		}
	}
	if !ctx.AttackerDead && !m.dead && !ctx.SelfExiled && m.spawnGen == dv.gen {
		if math.Hypot(float64(ctx.PosX-dv.x), float64(ctx.PosY-dv.y)) <= mnDevOuterR {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: mnBuffDevDR,
				Stacks:     1,
				DurationMS: 500,
			})
		}
	}
}

func mnTurretHasLOS(ctx *ActorContext, fx, fy, tx, ty int16) bool {
	if hit, _ := SegmentHitsWall(ctx.Walls, float64(fx), float64(fy), float64(tx), float64(ty)); hit {
		return false
	}
	dyn := ctx.DynamicWater
	if len(dyn) > 0 {
		if hit, _ := SegmentHitsWall(dyn, float64(fx), float64(fy), float64(tx), float64(ty)); hit {
			return false
		}
	}
	return true
}

func mnNearestTurretTarget(ctx *ActorContext, fromX, fromY int16) (targetID uint32, tx, ty int16, isTank, ok bool) {
	bestDist := mnTurretRange
	scan := func(list []ActorPosSnapshot, tankList bool) {
		for _, a := range list {
			if !a.Alive || a.ID == 0 || a.ID == ctx.ActorID || a.Camp == ctx.Camp || a.Untargetable || a.InStasis {
				continue
			}
			d := math.Hypot(float64(a.X-fromX), float64(a.Y-fromY))
			if d > bestDist {
				continue
			}
			if !mnTurretHasLOS(ctx, fromX, fromY, a.X, a.Y) {
				continue
			}
			if !ok || d < bestDist || (d == bestDist && a.ID < targetID) {
				ok = true
				bestDist = d
				targetID = a.ID
				tx = a.X
				ty = a.Y
				isTank = tankList
			}
		}
	}
	scan(ctx.Actors, true)
	scan(ctx.NPCs, false)
	return targetID, tx, ty, isTank, ok
}

func (m *MinionBehavior) pickupComponentLocked(ctx *ActorContext, nowMS int64, res *ActionResult) {
	res.MPGain += mnPartMPGain
	res.CooldownPcts = append(res.CooldownPcts,
		CooldownPctEvent{SlotNo: 2, SkillID: mnSkillSpace, ReduceMS: mnPartCDReduceMS},
		CooldownPctEvent{SlotNo: 10, SkillID: mnSkillR, ReduceMS: mnPartCDReduceMS},
	)
	if m.eNextChargeMS > 0 && !m.cooldownFrozen {
		m.eNextChargeMS -= int64(mnPartCDReduceMS)
		if m.eNextChargeMS < nowMS {
			m.eNextChargeMS = nowMS
		}
		m.catchUpChargeLocked(nowMS, ctx.CDRPct)
	}
	res.Cooldowns = append(res.Cooldowns, m.eCooldownEventLocked(nowMS))

	power := mnPhysAttack(ctx)
	shieldAmt := int32(math.Round(power))
	decayAmt := int32(math.Round(power * 0.1))
	if shieldAmt > 0 {
		verRef := &mnShieldVersionRef{}
		actorID := ctx.ActorID
		sGen := m.spawnGen
		res.Shields = append(res.Shields, ShieldEvent{
			TargetID:   actorID,
			CasterID:   actorID,
			TemplateID: mnShieldPart,
			Amount:     shieldAmt,
			DurationMS: mnPartShieldDurMS,
		})
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: mnShieldPart,
			Stacks:     1,
			DurationMS: mnPartShieldDurMS,
			OnApplied: func(ver uint64) {
				verRef.mu.Lock()
				verRef.ver = ver
				verRef.mu.Unlock()
			},
		})
		if decayAmt > 0 {
			for step := 1; step <= 4; step++ {
				res.Delayed = append(res.Delayed, DelayedAction{
					DelayMS: step * 1000,
					RunEx: func(live *DelayedContext) ActionResult {
						m.mu.Lock()
						deadOrRespawned := m.dead || m.spawnGen != sGen
						m.mu.Unlock()
						if live == nil || deadOrRespawned {
							return ActionResult{}
						}
						verRef.mu.Lock()
						expectedVer := verRef.ver
						verRef.mu.Unlock()
						if expectedVer == 0 || live.BuffVersion == nil || live.BuffVersion(actorID, mnShieldPart) != expectedVer {
							return ActionResult{}
						}
						if live.HasNamedShield != nil && !live.HasNamedShield(mnShieldPart) {
							return ActionResult{}
						}
						return ActionResult{
							Shields: []ShieldEvent{{
								TargetID:   actorID,
								CasterID:   actorID,
								TemplateID: mnShieldPart,
								Amount:     decayAmt,
								DecayOnly:  true,
							}},
						}
					},
				})
			}
		}
	}
}

func (m *MinionBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	m.ensureInitLocked()
	if nowMs <= 0 {
		nowMs = m.now()
	}

	var res ActionResult
	if m.catchUpChargeLocked(nowMs, ctx.CDRPct) {
		res.Cooldowns = append(res.Cooldowns, m.eCooldownEventLocked(nowMs))
	}

	if m.ready != nil && !m.dead && (ctx.Stunned || ctx.SelfExiled || ctx.AttackerDead || (ctx.CanCastSlot != nil && !ctx.CanCastSlot(10))) {
		intRes := m.interruptReadyLocked(ctx.ActorID, ctx.CDRPct, true)
		res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		res.Cooldowns = append(res.Cooldowns, intRes.Cooldowns...)
	}

	// Poll previously dropped 335101 components BEFORE spawning new drops this tick
	// so newly spawned components always finish ObjectEvent registration first.
	expiredParts, pickedParts := m.drops.PollMatching(nowMs, mnPartPickupR, ctx.Actors, func(it *GroundDropItem, a ActorPosSnapshot) bool {
		return a.ID == ctx.ActorID && a.Alive && !a.InStasis && !m.dead && !ctx.AttackerDead && !ctx.SelfExiled && it.SpawnGen == m.spawnGen
	})
	for _, ep := range expiredParts {
		if ep.ObjID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove:     true,
				ObjectID:   ep.ObjID,
				ObjectKind: 4,
			})
		}
	}
	for _, pp := range pickedParts {
		if pp.Item.ObjID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove:     true,
				ObjectID:   pp.Item.ObjID,
				ObjectKind: 4,
			})
		}
		m.pickupComponentLocked(ctx, nowMs, &res)
	}

	// Poll active 20006 turrets.
	remTurrets := m.turrets[:0]
	for _, tr := range m.turrets {
		if tr.objID != 0 {
			found := false
			alive := false
			for _, npc := range ctx.NPCs {
				if npc.ID == tr.objID {
					found = true
					alive = npc.Alive
					break
				}
			}
			if found && alive {
				tr.seenAlive = true
			} else if (found && !alive) || (tr.seenAlive && !found) {
				m.dropComponentLocked(ctx, tr.x, tr.y, tr.gen, nowMs, &res)
				continue
			}
		}
		if nowMs >= tr.endMS {
			if tr.objID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:          true,
					ObjectID:        tr.objID,
					ObjectKind:      5,
					DestroyOnExpire: true,
				})
			}
			m.dropComponentLocked(ctx, tr.x, tr.y, tr.gen, nowMs, &res)
			continue
		}
		for nowMs >= tr.nextFireMS {
			tr.nextFireMS += mnTurretFireIntMS
			if tid, ex, ey, _, ok := mnNearestTurretTarget(ctx, tr.x, tr.y); ok {
				res.Fires = append(res.Fires, FireEvent{
					ShooterID:         tr.objID,
					TargetID:          tid,
					Template:          mnBulletTurret,
					StartX:            tr.x,
					StartY:            tr.y,
					DestX:             ex,
					DestY:             ey,
					Speed:             mnBulletTurretSpd,
					LifeMS:            mnBulletTurretLife,
					DamageMult:        0.5,
					School:            "physical",
					Basic:             true,
					MarkBuff:          mnBuffDevRocket,
					MarkRequireCaster: true,
					MarkBonusMult:     1.25,
					MarkStackBuff:     mnBuffTurretStack,
					MarkStackPerStack: 0.025,
				})
			}
		}
		remTurrets = append(remTurrets, tr)
	}
	m.turrets = remTurrets

	// Poll active 20007 BEE DO devices.
	remDevices := m.devices[:0]
	for _, dv := range m.devices {
		if !dv.started && nowMs >= dv.startMS {
			dv.started = true
			if dv.prepObjID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:     true,
					ObjectID:   dv.prepObjID,
					ObjectKind: 4,
				})
			}
			curDev := dv
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        mnObjDevice,
				PosX:            dv.x,
				PosY:            dv.y,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          int(mnDeviceLifeMS),
				ObjectKind:      5,
				SpawnHP:         1,
				SpawnMaxHP:      1,
				DestroyOnExpire: true,
				SkipAutoRemove:  true,
				InitBuffs:       []uint32{mnBuffDevVisual},
				OnSpawned: func(id uint32) {
					m.mu.Lock()
					curDev.devObjID = id
					m.mu.Unlock()
				},
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:            "circle",
				Template:         mnSkillSpace,
				StartX:           dv.x,
				StartY:           dv.y,
				DestX:            dv.x,
				DestY:            dv.y,
				Radius:           mnDevInnerR,
				School:           "physical",
				DamageMult:       3.98,
				StructureDmgMult: 0.50,
				ExactCenter:      true,
			})
			m.applyDeviceAreaLocked(ctx, dv, &res)
			dv.nextAreaMS = nowMs + mnDeviceTickMS
		}
		if dv.started && nowMs >= dv.endMS {
			if dv.devObjID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:          true,
					ObjectID:        dv.devObjID,
					ObjectKind:      5,
					DestroyOnExpire: true,
				})
			}
			if dv.warnObjID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:     true,
					ObjectID:   dv.warnObjID,
					ObjectKind: 4,
				})
			}
			m.dropComponentLocked(ctx, dv.x, dv.y, dv.gen, nowMs, &res)
			continue
		}
		if dv.started && nowMs >= dv.nextAreaMS {
			m.applyDeviceAreaLocked(ctx, dv, &res)
			for dv.nextAreaMS <= nowMs {
				dv.nextAreaMS += mnDeviceTickMS
			}
		}
		remDevices = append(remDevices, dv)
	}
	m.devices = remDevices

	return res
}
