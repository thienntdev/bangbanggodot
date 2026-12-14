package game

import (
	"math"
	"sync"
	"time"
)

const (
	gokuTankID uint32 = 10000042

	gokuBasicNormal = uint32(316100) // Kamehameha basic attack (energy projectile)
	gokuSkillR      = uint32(316101) // Bản Năng Siêu Phàm (passive + active R on slot 10)
	gokuSkillE      = uint32(316201) // Grudgeless Strike (slot 1, max 2 charges)
	gokuSkillSpace  = uint32(316301) // Saiyan Thịnh Nộ (slot 2 normal)
	gokuSkillSpace2 = uint32(316302) // Kamehameha (slot 2 Saiyan recast)

	// Rework buff template IDs (coordinated with buff_data.go & client a/e + a/i + tips)
	gokuBuffERootSelf   = uint32(316102) // Self root 360ms (EffectType 36)
	gokuBuffERootTarget = uint32(316103) // Target root 360ms (EffectType 36)
	gokuBuffRShred      = uint32(316104) // R normal: -20% Armor & EnergyDef 2500ms (EffectType 201 AttrAllArmor)
	gokuBuffRSilence    = uint32(316106) // R Saiyan: Silence target 1000ms (EffectType 35)
	gokuBuffRUntarg     = uint32(316107) // R Saiyan: Untargetable/Immune 1000ms (EffectType 87)
	gokuBuffSaiyanAura  = uint32(316311) // Super Saiyan +20% MoveSpeed 8000ms (buff/goku_aura)
	gokuBuffKameCharge  = uint32(316312) // Kamehameha Unstoppable 1500ms (buff/goku_charge + still)
	gokuBuffSaiyanScale = uint32(316318) // Super Saiyan 1.3x size visual 8000ms
	gokuBuffESlow       = uint32(316319) // E cone slow -50% 500ms (buff/slow01)
	gokuBuffRWallStun   = uint32(316328) // R normal wall-slam stun 750ms (Bản Năng Siêu Phàm - Va Địa Hình)
	gokuBuffRSlow       = uint32(316329) // R Saiyan slow -80% 1000ms (buff/slow01)
	gokuBuffSelfSkillBn = uint32(316330) // Lock own other skills during R Saiyan / Kamehameha

	// Combat & timing constants from garage.json & a/i/index.json
	gokuBasicRange      = int16(436)
	gokuBasicSpeed      = int16(560)
	gokuBasicLifeMS     = int64(780)
	gokuERange          = float64(432)
	gokuEMaxCharges     = int8(2)
	gokuEChargeCDMS     = uint32(6700)
	gokuEGapMS          = int64(1500)
	gokuERootMS         = int64(360)
	gokuEConeRadius     = float64(216)
	gokuEConeAngleDeg   = float64(120)
	gokuEPushDist       = int16(72)
	gokuEPushSpeed      = int16(600)
	gokuESlowMS         = uint32(500)
	gokuEDmgMult        = 1.60
	gokuDashSpeed       = int16(1800)
	gokuSpaceDurationMS = int64(8000)
	gokuSpaceCooldownMS = uint32(19000)
	gokuSpaceImmuneMS   = int64(1000)
	gokuSpacePushRadius = float64(144)
	gokuSpacePushDist   = int16(144)
	gokuSpacePushSpeed  = int16(720)
	gokuKameLength      = int16(1062)
	gokuKameHalfWidth   = float64(60)
	gokuKameDurationMS  = int64(1500)
	gokuKameTickMS      = int64(200)
	gokuKameTickCount   = 8
	gokuKameTickDmgMult = 0.45 // 8 * 0.45 = 3.60 (360%)
	gokuKameKillHealPct = 0.20
	gokuRCooldownMS     = uint32(9000)
	gokuRRange          = float64(432)
	gokuRSelectTol      = float64(36)
	gokuRNormChannelMS  = int64(250)
	gokuRNormDmgMult    = 1.80
	gokuRShredMS        = uint32(2500)
	gokuRThrowDist      = int16(240)
	gokuRThrowSpeed     = int16(720)
	gokuRWallDmgMult    = 0.60
	gokuRWallStunMS     = uint32(750)
	gokuRSaiyanDurMS    = int64(1000)
	gokuRSaiyanTicks    = 4
	gokuRSaiyanTickDmg  = 0.60 // 4 * 0.60 = 2.40 (240%)
)

type gokuDmgKey struct {
	targetID  uint32
	targetGen uint32
	isNPC     bool
}

type gokuECast struct {
	gen       uint32
	seq       uint64
	targetID  uint32
	targetGen uint32
	isNPC     bool
	landX     int16
	landY     int16
	aimX      int16
	aimY      int16
	rootAtMS  int64
	punchAtMS int64
	rooted    bool
}

type gokuRNormalChannel struct {
	gen          uint32
	seq          uint64
	targetID     uint32
	targetGen    uint32
	isNPC        bool
	approachX    int16
	approachY    int16
	origTargetX  int16
	origTargetY  int16
	throwAimX    int16
	throwAimY    int16
	hasCustomAim bool
	arriveAtMS   int64
	castAtMS     int64
	arrived      bool
}

type gokuRSaiyanFlurry struct {
	gen          uint32
	seq          uint64
	targetID     uint32
	targetGen    uint32
	isNPC        bool
	strikesDone  int
	nextStrikeAt int64
	endAtMS      int64
}

type gokuKameChannel struct {
	gen          uint32
	seq          uint64
	startX       int16
	startY       int16
	destX        int16
	destY        int16
	ticksDone    int
	nextTickAtMS int64
	endAtMS      int64
	targetDmg    map[gokuDmgKey]int32
}

type gokuCooldownSnap struct {
	eCount    int8
	eChargeRem int64
	eGapRem   int64
	rRem      int64
	spaceRem  int64
	formRem   int64
}

// SongokuBehavior implements reworked Songoku (TankID 10000042) matching garage.json & client assets.
type SongokuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	inited         bool
	dead           bool
	cooldownFrozen bool
	spawnGen       uint32
	actionSeq      uint64

	eCount        int8
	eNextChargeMS int64
	eGapEndMS     int64

	formActive         bool
	formEndMS          int64
	spaceCooldownEndMS int64
	rCooldownEndMS     int64

	eCast    *gokuECast
	rChannel *gokuRNormalChannel
	rFlurry  *gokuRSaiyanFlurry
	kame     *gokuKameChannel

	nowFn func() int64
}

var (
	_ SpawnResultBehavior    = (*SongokuBehavior)(nil)
	_ ControlBehavior        = (*SongokuBehavior)(nil)
	_ CursorAimUpdatable     = (*SongokuBehavior)(nil)
	_ MoveLockable           = (*SongokuBehavior)(nil)
	_ CooldownFreezeBehavior = (*SongokuBehavior)(nil)
)

func init() {
	RegisterTankBehavior(gokuTankID, func() ActorBehavior {
		return &SongokuBehavior{}
	})
}

func (s *SongokuBehavior) ensureInitLocked() {
	if !s.inited {
		s.inited = true
		s.eCount = gokuEMaxCharges
	}
	if s.nowFn == nil {
		s.nowFn = func() int64 { return time.Now().UnixMilli() }
	}
}

func (s *SongokuBehavior) now() int64 {
	if s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now().UnixMilli()
}

func (s *SongokuBehavior) catchUpChargeLocked(nowMS int64, cdrPct float64) bool {
	if s.cooldownFrozen || s.eNextChargeMS == 0 {
		return false
	}
	step := int64(ScaleCooldownMS(gokuEChargeCDMS, cdrPct))
	if step <= 0 {
		step = int64(gokuEChargeCDMS)
	}
	changed := false
	for s.eNextChargeMS != 0 && s.eNextChargeMS <= nowMS {
		if s.eCount < gokuEMaxCharges {
			s.eCount++
			changed = true
		}
		if s.eCount < gokuEMaxCharges {
			s.eNextChargeMS += step
		} else {
			s.eNextChargeMS = 0
		}
	}
	return changed
}

func (s *SongokuBehavior) eCooldownEventLocked(nowMS int64) CooldownEvent {
	var cdMS uint32
	if s.eCount > 0 {
		if s.eGapEndMS > nowMS {
			cdMS = uint32(s.eGapEndMS - nowMS)
		}
	} else if s.eNextChargeMS > nowMS {
		cdMS = uint32(s.eNextChargeMS - nowMS)
	}
	return CooldownEvent{
		SlotNo:        1,
		SkillID:       gokuSkillE,
		CooldownMS:    cdMS,
		ExactCooldown: true,
		ClearCooldown: s.eCount > 0 && cdMS == 0,
		HasCount:      true,
		Count:         s.eCount,
		NextChargeMS:  uint64(s.eNextChargeMS),
	}
}

func (s *SongokuBehavior) isActionBusyLocked(nowMS int64) bool {
	if s.eCast != nil && nowMS < s.eCast.punchAtMS {
		return true
	}
	if s.rChannel != nil && nowMS < s.rChannel.castAtMS {
		return true
	}
	if s.rFlurry != nil && nowMS < s.rFlurry.endAtMS {
		return true
	}
	if s.kame != nil && nowMS < s.kame.endAtMS {
		return true
	}
	return false
}

func (s *SongokuBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		return false
	}
	return s.isActionBusyLocked(nowMS)
}

func (s *SongokuBehavior) UpdateCursorAim(destX, destY int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead || s.rChannel == nil {
		return
	}
	if math.Hypot(float64(destX-s.rChannel.origTargetX), float64(destY-s.rChannel.origTargetY)) > 12 {
		s.rChannel.throwAimX = destX
		s.rChannel.throwAimY = destY
		s.rChannel.hasCustomAim = true
	}
}

func (s *SongokuBehavior) SnapshotCooldowns(nowMS int64) interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	s.cooldownFrozen = true
	snap := gokuCooldownSnap{eCount: s.eCount}
	if s.eNextChargeMS > nowMS {
		snap.eChargeRem = s.eNextChargeMS - nowMS
	}
	if s.eGapEndMS > nowMS {
		snap.eGapRem = s.eGapEndMS - nowMS
	}
	if s.rCooldownEndMS > nowMS {
		snap.rRem = s.rCooldownEndMS - nowMS
	}
	if s.spaceCooldownEndMS > nowMS {
		snap.spaceRem = s.spaceCooldownEndMS - nowMS
	}
	if s.formActive && s.formEndMS > nowMS {
		snap.formRem = s.formEndMS - nowMS
	}
	return snap
}

func (s *SongokuBehavior) RestoreCooldowns(raw interface{}, nowMS int64) []CooldownEvent {
	snap, ok := raw.(gokuCooldownSnap)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	s.cooldownFrozen = false
	s.eCount = snap.eCount
	if snap.eChargeRem > 0 {
		s.eNextChargeMS = nowMS + snap.eChargeRem
	} else {
		s.eNextChargeMS = 0
	}
	if snap.eGapRem > 0 {
		s.eGapEndMS = nowMS + snap.eGapRem
	} else {
		s.eGapEndMS = 0
	}
	if snap.rRem > 0 {
		s.rCooldownEndMS = nowMS + snap.rRem
	} else {
		s.rCooldownEndMS = 0
	}
	if snap.spaceRem > 0 {
		s.spaceCooldownEndMS = nowMS + snap.spaceRem
	} else {
		s.spaceCooldownEndMS = 0
	}
	if s.formActive && snap.formRem > 0 {
		s.formEndMS = nowMS + snap.formRem
	}
	cds := []CooldownEvent{s.eCooldownEventLocked(nowMS)}
	if s.rCooldownEndMS > nowMS {
		cds = append(cds, CooldownEvent{
			SlotNo:        10,
			SkillID:       gokuSkillR,
			CooldownMS:    uint32(s.rCooldownEndMS - nowMS),
			ExactCooldown: true,
		})
	}
	if s.spaceCooldownEndMS > nowMS && !s.formActive {
		cds = append(cds, CooldownEvent{
			SlotNo:        2,
			SkillID:       gokuSkillSpace,
			CooldownMS:    uint32(s.spaceCooldownEndMS - nowMS),
			ExactCooldown: true,
		})
	}
	return cds
}

func (s *SongokuBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	s.dead = false
	s.cooldownFrozen = false
	s.spawnGen++
	s.actionSeq++
	s.eCast = nil
	s.rChannel = nil
	s.rFlurry = nil
	s.kame = nil
	s.formActive = false
	s.formEndMS = 0
	if ctx != nil && ctx.RoundReset {
		s.eCount = gokuEMaxCharges
		s.eNextChargeMS = 0
		s.eGapEndMS = 0
		s.spaceCooldownEndMS = 0
		s.rCooldownEndMS = 0
	}
}

func (s *SongokuBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	if ctx == nil {
		return ActionResult{}
	}
	now := s.now()
	if !s.cooldownFrozen {
		s.catchUpChargeLocked(now, ctx.CDRPct)
	}
	var res ActionResult
	res.Cooldowns = append(res.Cooldowns, s.eCooldownEventLocked(now))
	if !s.formActive {
		res.SlotSwaps = []SlotSwapEvent{{
			SlotNo:             2,
			SkillID:            gokuSkillSpace,
			PreserveCooldown:   true,
			KeepServerCooldown: true,
		}}
	}
	return res
}

func (s *SongokuBehavior) cancelActiveCastsLocked(actorID uint32) ActionResult {
	var res ActionResult
	if s.eCast != nil {
		s.eCast = nil
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: actorID, TemplateID: gokuBuffERootSelf, InstID: gokuBuffERootSelf, Remove: true})
	}
	if s.rChannel != nil {
		s.rChannel = nil
	}
	if s.rFlurry != nil {
		s.rFlurry = nil
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: actorID, TemplateID: gokuBuffRUntarg, InstID: gokuBuffRUntarg, Remove: true},
			BuffEvent{TargetID: actorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Remove: true},
		)
	}
	if s.kame != nil {
		s.kame = nil
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: actorID, TemplateID: gokuBuffKameCharge, InstID: gokuBuffKameCharge, Remove: true},
			BuffEvent{TargetID: actorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Remove: true},
		)
	}
	return res
}

func (s *SongokuBehavior) cleanupExpiredFormLocked(actorID uint32, nowMS int64, cdrPct float64) ActionResult {
	if s.formActive && s.kame == nil && s.rFlurry == nil && nowMS >= s.formEndMS {
		return s.exitSaiyanFormLocked(actorID, nowMS, cdrPct)
	}
	return ActionResult{}
}

func (s *SongokuBehavior) exitSaiyanFormLocked(actorID uint32, nowMS int64, cdrPct float64) ActionResult {
	if !s.formActive {
		return ActionResult{}
	}
	s.formActive = false
	s.formEndMS = 0
	scaledCD := ScaleCooldownMS(gokuSpaceCooldownMS, cdrPct)
	s.spaceCooldownEndMS = nowMS + int64(scaledCD)
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: actorID, TemplateID: gokuBuffSaiyanAura, InstID: gokuBuffSaiyanAura, Remove: true},
			{TargetID: actorID, TemplateID: gokuBuffSaiyanScale, InstID: gokuBuffSaiyanScale, Remove: true},
			{TargetID: actorID, TemplateID: gokuBuffKameCharge, InstID: gokuBuffKameCharge, Remove: true},
			{TargetID: actorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Remove: true},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             2,
			SkillID:            gokuSkillSpace,
			CooldownMS:         scaledCD,
			KeepServerCooldown: true,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:     2,
			SkillID:    gokuSkillSpace,
			CooldownMS: gokuSpaceCooldownMS,
		}},
	}
}

func appendActionResults(dst *ActionResult, src ActionResult) {
	dst.Fires = append(dst.Fires, src.Fires...)
	dst.AreaHits = append(dst.AreaHits, src.AreaHits...)
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Moves = append(dst.Moves, src.Moves...)
	dst.Cooldowns = append(dst.Cooldowns, src.Cooldowns...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.SlotSwaps = append(dst.SlotSwaps, src.SlotSwaps...)
	dst.SkillStops = append(dst.SkillStops, src.SkillStops...)
	if src.ClearImmune {
		dst.ClearImmune = true
	}
	if src.ImmuneMS > dst.ImmuneMS {
		dst.ImmuneMS = src.ImmuneMS
	}
	if src.HealSelfFlat > 0 {
		dst.HealSelfFlat += src.HealSelfFlat
	}
}

func (s *SongokuBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && (templateID == gokuBuffERootSelf ||
		templateID == gokuBuffRUntarg || templateID == gokuBuffSaiyanAura || templateID == gokuBuffKameCharge ||
		templateID == gokuBuffSaiyanScale || templateID == gokuBuffSelfSkillBn)) {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead || s.kame != nil || s.rFlurry != nil {
		return ActionResult{}
	}
	interrupts := templateID == 0
	if !interrupts {
		tpl, ok := GetBuffTemplate(templateID)
		if !ok {
			return ActionResult{}
		}
		switch {
		case tpl.EffectType == BuffEffectStun || tpl.EffectType == BuffEffectCharm || tpl.EffectType == 56:
			interrupts = true
		case tpl.EffectType == BuffEffectBanSkills || tpl.EffectType == BuffEffectBanActions:
			mask := int32(tpl.EffectValB)
			if mask == 0 {
				mask = int32(tpl.EffectValA)
			}
			if s.rChannel != nil && (mask == 0 || (mask&8) != 0) {
				interrupts = true
			}
			if s.eCast != nil && (mask == 0 || (mask&2) != 0) {
				interrupts = true
			}
		}
	}
	if !interrupts {
		return ActionResult{}
	}
	var res ActionResult
	if s.eCast != nil {
		s.eCast = nil
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffERootSelf, InstID: gokuBuffERootSelf, Remove: true})
	}
	if s.rChannel != nil {
		s.rChannel = nil
	}
	return res
}

func (s *SongokuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	s.dead = true
	s.cooldownFrozen = false
	now := s.now()

	var res ActionResult
	appendActionResults(&res, s.cancelActiveCastsLocked(ctx.ActorID))
	appendActionResults(&res, s.exitSaiyanFormLocked(ctx.ActorID, now, ctx.CDRPct))
	return res
}

func gokuResolveTarget(actors, npcs []ActorPosSnapshot, casterID uint32, casterCamp uint8, fromX, fromY int16, targetID uint32, destX, destY int16, maxRange float64, selectTol float64) (uint32, uint32, int16, int16, bool, bool) {
	validActor := func(a ActorPosSnapshot) bool {
		return a.Alive && a.ID != casterID && a.Camp != casterCamp && !a.Untargetable && !a.InStasis && !a.IsStructure
	}
	validNPC := func(n ActorPosSnapshot) bool {
		return n.Alive && n.Camp != casterCamp && !n.Untargetable && !n.InStasis && n.IsCombatTarget && !n.IsStructure
	}
	if targetID != 0 {
		for _, a := range actors {
			if a.ID == targetID && validActor(a) {
				if math.Hypot(float64(a.X-fromX), float64(a.Y-fromY)) <= maxRange+selectTol {
					return a.ID, 0, a.X, a.Y, false, true
				}
				return 0, 0, 0, 0, false, false
			}
		}
		for _, n := range npcs {
			if n.ID == targetID && validNPC(n) {
				if math.Hypot(float64(n.X-fromX), float64(n.Y-fromY)) <= maxRange+selectTol {
					return n.ID, 0, n.X, n.Y, true, true
				}
				return 0, 0, 0, 0, false, false
			}
		}
		return 0, 0, 0, 0, false, false
	}
	bestDist := selectTol + 36.0
	var bestID uint32
	var bestX, bestY int16
	bestNPC := false
	found := false
	for _, a := range actors {
		if !validActor(a) {
			continue
		}
		if math.Hypot(float64(a.X-fromX), float64(a.Y-fromY)) > maxRange+selectTol {
			continue
		}
		d := math.Hypot(float64(a.X-destX), float64(a.Y-destY))
		if d <= bestDist && (!found || d < bestDist || a.ID < bestID) {
			bestDist = d
			bestID = a.ID
			bestX, bestY = a.X, a.Y
			bestNPC = false
			found = true
		}
	}
	if !found {
		for _, n := range npcs {
			if !validNPC(n) {
				continue
			}
			if math.Hypot(float64(n.X-fromX), float64(n.Y-fromY)) > maxRange+selectTol {
				continue
			}
			d := math.Hypot(float64(n.X-destX), float64(n.Y-destY))
			if d <= bestDist && (!found || d < bestDist || n.ID < bestID) {
				bestDist = d
				bestID = n.ID
				bestX, bestY = n.X, n.Y
				bestNPC = true
				found = true
			}
		}
	}
	return bestID, 0, bestX, bestY, bestNPC, found
}

func gokuApproachDest(walls []WallRect, fromX, fromY, tx, ty int16, stopDist float64, bounds ArenaBounds) (int16, int16) {
	dx, dy := float64(tx-fromX), float64(ty-fromY)
	dist := math.Hypot(dx, dy)
	rawX, rawY := tx, ty
	if dist > stopDist && dist > 0 {
		scale := (dist - stopDist) / dist
		rawX = fromX + int16(math.Round(dx*scale))
		rawY = fromY + int16(math.Round(dy*scale))
	} else if dist <= stopDist {
		return fromX, fromY
	}
	return ClearTankLanding(walls, fromX, fromY, rawX, rawY, bounds)
}

func (s *SongokuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.SelfExiled || ctx.AttackerDead {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	if s.dead {
		return ActionResult{}
	}
	now := s.now()
	if !s.cooldownFrozen {
		s.catchUpChargeLocked(now, ctx.CDRPct)
	}
	if s.isActionBusyLocked(now) {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if ctx.SlotOnCD {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, gokuBasicRange, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       gokuBasicNormal,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   gokuBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      gokuBasicSpeed,
				LifeMS:     gokuBasicLifeMS,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
				SourceGen:  s.spawnGen,
			}},
		}

	case 1:
		return s.useSkillELocked(ctx, targetID, destX, destY, now)

	case 2:
		return s.useSkillSpaceLocked(ctx, destX, destY, now)

	case 3, 10:
		return s.useSkillRLocked(ctx, targetID, destX, destY, now)
	}
	return ActionResult{}
}

func (s *SongokuBehavior) useSkillELocked(ctx *ActorContext, targetID uint32, destX, destY int16, now int64) ActionResult {
	if s.eCount <= 0 || now < s.eGapEndMS || ctx.SlotOnCD {
		return ActionResult{}
	}
	resolvedID, _, tx, ty, isNPC, hasTarget := gokuResolveTarget(
		ctx.Actors, ctx.NPCs, ctx.ActorID, ctx.Camp, ctx.PosX, ctx.PosY,
		targetID, destX, destY, gokuERange, 36,
	)
	if targetID != 0 && !hasTarget {
		return ActionResult{}
	}
	dashWalls := ctx.DashWalls
	if len(dashWalls) == 0 {
		dashWalls = ctx.Walls
	}
	var landX, landY, aimX, aimY int16
	var tGen uint32
	if hasTarget {
		landX, landY = gokuApproachDest(dashWalls, ctx.PosX, ctx.PosY, tx, ty, 48, ctx.Bounds)
		aimX, aimY = tx, ty
		if !isNPC && ctx.TargetGen != nil {
			tGen = ctx.TargetGen(resolvedID)
		}
	} else {
		clampedX, clampedY := ClampDest(ctx.PosX, ctx.PosY, destX, destY, int16(gokuERange))
		landX, landY = ClearTankLanding(dashWalls, ctx.PosX, ctx.PosY, clampedX, clampedY, ctx.Bounds)
		dx, dy := float64(destX-ctx.PosX), float64(destY-ctx.PosY)
		if math.Hypot(dx, dy) < 1 {
			dx, dy = float64(landX-ctx.PosX), float64(landY-ctx.PosY)
		}
		if math.Hypot(dx, dy) >= 1 {
			aimX, aimY = Aimed(landX, landY, landX+int16(math.Round(dx)), landY+int16(math.Round(dy)), 200, true)
		} else {
			aimX, aimY = landX, landY
		}
		resolvedID = 0
	}

	s.eCount--
	recovMS := int64(ScaleCooldownMS(gokuEChargeCDMS, ctx.CDRPct))
	if recovMS <= 0 {
		recovMS = int64(gokuEChargeCDMS)
	}
	if s.eNextChargeMS == 0 {
		s.eNextChargeMS = now + recovMS
	}
	s.eGapEndMS = now + gokuEGapMS

	dashDist := math.Hypot(float64(landX-ctx.PosX), float64(landY-ctx.PosY))
	travelMS := int64(0)
	if dashDist > 1 {
		travelMS = int64(math.Round(dashDist * 1000.0 / float64(gokuDashSpeed)))
		if travelMS < 20 {
			travelMS = 20
		}
	}

	s.actionSeq++
	ec := &gokuECast{
		gen:       s.spawnGen,
		seq:       s.actionSeq,
		targetID:  resolvedID,
		targetGen: tGen,
		isNPC:     isNPC,
		landX:     landX,
		landY:     landY,
		aimX:      aimX,
		aimY:      aimY,
		rootAtMS:  now + travelMS,
		punchAtMS: now + travelMS + gokuERootMS,
		rooted:    travelMS == 0,
	}
	s.eCast = ec

	res := ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Cooldowns:      []CooldownEvent{s.eCooldownEventLocked(now)},
	}
	if dashDist > 1 {
		res.Moves = append(res.Moves, MoveEvent{
			TargetID: 0,
			DestX:    landX,
			DestY:    landY,
			Speed:    gokuDashSpeed,
			MoveType: 3,
		})
	} else {
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffERootSelf, InstID: gokuBuffERootSelf, Stacks: 1, DurationMS: uint32(gokuERootMS)})
		if ec.targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:       ec.targetID,
				TemplateID:     gokuBuffERootTarget,
				InstID:         gokuBuffERootTarget,
				Stacks:         1,
				DurationMS:     uint32(gokuERootMS),
				AllowNPCTarget: ec.isNPC,
			})
		}
	}
	return res
}

func (s *SongokuBehavior) useSkillSpaceLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	if s.formActive && now < s.formEndMS {
		return s.useKamehamehaLocked(ctx, destX, destY, now)
	}
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	endRes := s.cleanupExpiredFormLocked(ctx.ActorID, now, ctx.CDRPct)
	if now < s.spaceCooldownEndMS {
		if endRes.HasEffects() {
			endRes.BypassCooldown = true
			endRes.BypassMPCost = true
		}
		return endRes
	}

	s.formActive = true
	s.formEndMS = now + gokuSpaceDurationMS
	s.rCooldownEndMS = 0

	var res ActionResult
	if len(endRes.Buffs) > 0 || len(endRes.Cooldowns) > 0 || len(endRes.SlotSwaps) > 0 {
		res.Buffs = append(res.Buffs, endRes.Buffs...)
		res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
	}
	res.BypassMPCost = true
	res.ImmuneMS = gokuSpaceImmuneMS
	res.Skills = []SkillEvent{{
		Template: gokuSkillSpace,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.PosX,
		DestY:    ctx.PosY,
	}}
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSaiyanAura, InstID: gokuBuffSaiyanAura, Stacks: 1, DurationMS: uint32(gokuSpaceDurationMS)},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSaiyanScale, InstID: gokuBuffSaiyanScale, Stacks: 1, DurationMS: uint32(gokuSpaceDurationMS)},
	)
	res.AreaHits = []AreaHitEvent{{
		Shape:          "circle",
		Template:       gokuSkillSpace,
		StartX:         ctx.PosX,
		StartY:         ctx.PosY,
		DestX:          ctx.PosX,
		DestY:          ctx.PosY,
		Radius:         gokuSpacePushRadius,
		NoDamage:       true,
		SkipNPCs:       true,
		SkipStructures: true,
		PushTargets:    true,
		PushDist:       gokuSpacePushDist,
		PushRadial:     true,
		PushSpeed:      gokuSpacePushSpeed,
		PushMoveType:   1,
	}}
	res.Cooldowns = append(res.Cooldowns, CooldownEvent{
		SlotNo:        10,
		SkillID:       gokuSkillR,
		CooldownMS:    0,
		ClearCooldown: true,
	})
	res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
		SlotNo:     2,
		SkillID:    gokuSkillSpace2,
		CooldownMS: 0,
	})
	return res
}

func (s *SongokuBehavior) useKamehamehaLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	s.actionSeq++
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, gokuKameLength, true)
	k := &gokuKameChannel{
		gen:          s.spawnGen,
		seq:          s.actionSeq,
		startX:       ctx.PosX,
		startY:       ctx.PosY,
		destX:        tx,
		destY:        ty,
		ticksDone:    1,
		nextTickAtMS: now + gokuKameTickMS,
		endAtMS:      now + gokuKameDurationMS,
		targetDmg:    make(map[gokuDmgKey]int32),
	}
	extended := false
	if k.endAtMS > s.formEndMS {
		s.formEndMS = k.endAtMS
		extended = true
	}
	s.kame = k

	buffs := []BuffEvent{
		{TargetID: ctx.ActorID, TemplateID: gokuBuffKameCharge, InstID: gokuBuffKameCharge, Stacks: 1, DurationMS: uint32(gokuKameDurationMS)},
		{TargetID: ctx.ActorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Stacks: 1, DurationMS: uint32(gokuKameDurationMS)},
	}
	if extended {
		remMS := uint32(s.formEndMS - now)
		buffs = append(buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSaiyanAura, InstID: gokuBuffSaiyanAura, Stacks: 1, DurationMS: remMS},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSaiyanScale, InstID: gokuBuffSaiyanScale, Stacks: 1, DurationMS: remMS},
		)
	}

	res := ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			MoveType: 5,
		}},
		Fires: []FireEvent{{
			Template:      gokuSkillSpace2,
			StartX:        ctx.PosX,
			StartY:        ctx.PosY,
			DestX:         tx,
			DestY:         ty,
			Speed:         1000,
			LifeMS:        gokuKameDurationMS,
			SkipCollision: true,
		}},
		Buffs:    buffs,
		AreaHits: []AreaHitEvent{s.newKameAreaHitLocked(k)},
	}
	return res
}

func (s *SongokuBehavior) newKameAreaHitLocked(k *gokuKameChannel) AreaHitEvent {
	gen := k.gen
	return AreaHitEvent{
		Shape:      "rect",
		Template:   gokuSkillSpace2,
		StartX:     k.startX,
		StartY:     k.startY,
		DestX:      k.destX,
		DestY:      k.destY,
		Radius:     float64(gokuKameLength),
		HalfWidth:  gokuKameHalfWidth,
		DamageMult: gokuKameTickDmgMult,
		School:     "energy",
		OnTargetHitResult: func(outcomes []AreaTargetOutcome) ActionResult {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.dead || s.spawnGen != gen {
				return ActionResult{}
			}
			var healRaw float64
			for _, o := range outcomes {
				if o.IsStructure {
					continue
				}
				key := gokuDmgKey{targetID: o.TargetID, targetGen: o.TargetGen, isNPC: o.IsNPC}
				if o.ActualDmg > 0 {
					k.targetDmg[key] += o.ActualDmg
				}
				if o.Killed {
					total := k.targetDmg[key]
					delete(k.targetDmg, key)
					if total > 0 {
						healRaw += float64(total) * gokuKameKillHealPct
					}
				}
			}
			heal := int32(math.Round(healRaw))
			if heal <= 0 {
				return ActionResult{}
			}
			return ActionResult{HealSelfFlat: heal}
		},
	}
}

func (s *SongokuBehavior) useSkillRLocked(ctx *ActorContext, targetID uint32, destX, destY int16, now int64) ActionResult {
	if ctx.SlotOnCD || now < s.rCooldownEndMS {
		return ActionResult{}
	}
	resolvedID, _, tx, ty, isNPC, found := gokuResolveTarget(
		ctx.Actors, ctx.NPCs, ctx.ActorID, ctx.Camp, ctx.PosX, ctx.PosY,
		targetID, destX, destY, gokuRRange, gokuRSelectTol,
	)
	if !found {
		return ActionResult{}
	}
	endRes := s.cleanupExpiredFormLocked(ctx.ActorID, now, ctx.CDRPct)
	var tGen uint32
	if !isNPC && ctx.TargetGen != nil {
		tGen = ctx.TargetGen(resolvedID)
	}
	dashWalls := ctx.DashWalls
	if len(dashWalls) == 0 {
		dashWalls = ctx.Walls
	}
	appX, appY := gokuApproachDest(dashWalls, ctx.PosX, ctx.PosY, tx, ty, 48, ctx.Bounds)

	scaledRCD := ScaleCooldownMS(gokuRCooldownMS, ctx.CDRPct)
	s.rCooldownEndMS = now + int64(scaledRCD)
	rCD := CooldownEvent{SlotNo: 10, SkillID: gokuSkillR, CooldownMS: gokuRCooldownMS}

	// Super Saiyan R: untargetable 1s flurry (240% energy, -80% slow + silence target, lock own other skills)
	if s.formActive && now < s.formEndMS {
		s.actionSeq++
		rf := &gokuRSaiyanFlurry{
			gen:          s.spawnGen,
			seq:          s.actionSeq,
			targetID:     resolvedID,
			targetGen:    tGen,
			isNPC:        isNPC,
			strikesDone:  1,
			nextStrikeAt: now + 330,
			endAtMS:      now + gokuRSaiyanDurMS,
		}
		s.rFlurry = rf
		buffs := []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: gokuBuffRUntarg, InstID: gokuBuffRUntarg, Stacks: 1, DurationMS: uint32(gokuRSaiyanDurMS)},
			{TargetID: ctx.ActorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Stacks: 1, DurationMS: uint32(gokuRSaiyanDurMS)},
			{TargetID: resolvedID, TemplateID: gokuBuffRSlow, InstID: gokuBuffRSlow, Stacks: 1, DurationMS: uint32(gokuRSaiyanDurMS), AllowNPCTarget: isNPC},
			{TargetID: resolvedID, TemplateID: gokuBuffRSilence, InstID: gokuBuffRSilence, Stacks: 1, DurationMS: uint32(gokuRSaiyanDurMS), AllowNPCTarget: isNPC},
		}
		if rf.endAtMS > s.formEndMS {
			s.formEndMS = rf.endAtMS
			remMS := uint32(s.formEndMS - now)
			buffs = append(buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSaiyanAura, InstID: gokuBuffSaiyanAura, Stacks: 1, DurationMS: remMS},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSaiyanScale, InstID: gokuBuffSaiyanScale, Stacks: 1, DurationMS: remMS},
			)
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{rCD},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    appX,
				DestY:    appY,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: gokuSkillR,
				TargetID: resolvedID,
				StartX:   appX,
				StartY:   appY,
				DestX:    tx,
				DestY:    ty,
			}},
			Buffs: buffs,
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    gokuSkillR,
				TargetID:    resolvedID,
				StartX:      appX,
				StartY:      appY,
				DestX:       tx,
				DestY:       ty,
				Radius:      64,
				ExactCenter: true,
				DamageMult:  gokuRSaiyanTickDmg,
				School:      "energy",
			}},
		}
	}

	// Normal R: approach, channel 0.25s, then throw target in chosen/away direction -> 180% + -20% Armor/MR 2.5s + wall slam (+60% + 0.75s stun)
	hasCustom := math.Hypot(float64(destX-tx), float64(destY-ty)) > 12
	dashDist := math.Hypot(float64(appX-ctx.PosX), float64(appY-ctx.PosY))
	travelMS := int64(0)
	if dashDist > 1 {
		travelMS = int64(math.Round(dashDist * 1000.0 / float64(gokuDashSpeed)))
		if travelMS < 20 {
			travelMS = 20
		}
	}

	s.actionSeq++
	rc := &gokuRNormalChannel{
		gen:          s.spawnGen,
		seq:          s.actionSeq,
		targetID:     resolvedID,
		targetGen:    tGen,
		isNPC:        isNPC,
		approachX:    appX,
		approachY:    appY,
		origTargetX:  tx,
		origTargetY:  ty,
		throwAimX:    destX,
		throwAimY:    destY,
		hasCustomAim: hasCustom,
		arriveAtMS:   now + travelMS,
		castAtMS:     now + travelMS + gokuRNormChannelMS,
		arrived:      travelMS == 0,
	}
	s.rChannel = rc

	res := ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{rCD},
		Skills: []SkillEvent{{
			Template: gokuSkillR,
			TargetID: resolvedID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
		}},
	}
	if dashDist > 1 {
		res.Moves = append(res.Moves, MoveEvent{
			TargetID: 0,
			DestX:    appX,
			DestY:    appY,
			Speed:    gokuDashSpeed,
			MoveType: 3,
		})
	}
	if endRes.HasEffects() {
		appendActionResults(&endRes, res)
		endRes.BypassMPCost = true
		return endRes
	}
	return res
}

func findLiveGokuTarget(actors, npcs []ActorPosSnapshot, id uint32, gen uint32, isNPC bool) (int16, int16, bool, bool) {
	if isNPC {
		for _, n := range npcs {
			if n.ID == id && n.Alive && !n.Untargetable && !n.InStasis {
				return n.X, n.Y, false, true
			}
		}
		return 0, 0, false, false
	}
	for _, a := range actors {
		if a.ID == id && a.Alive && !a.Untargetable && !a.InStasis {
			return a.X, a.Y, a.CCImmune, true
		}
	}
	return 0, 0, false, false
}

func (s *SongokuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureInitLocked()
	if s.dead || ctx.AttackerDead {
		return ActionResult{}
	}

	var res ActionResult
	if s.catchUpChargeLocked(nowMs, ctx.CDRPct) {
		res.Cooldowns = append(res.Cooldowns, s.eCooldownEventLocked(nowMs))
	}

	// 1. E (316201) dash -> 0.36s dual root -> cone punch
	if ec := s.eCast; ec != nil && ec.gen == s.spawnGen {
		if !ec.rooted && nowMs >= ec.rootAtMS {
			ec.rooted = true
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ec.landX, DestY: ec.landY, MoveType: 5})
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffERootSelf, InstID: gokuBuffERootSelf, Stacks: 1, DurationMS: uint32(gokuERootMS)})
			if ec.targetID != 0 {
				if ec.isNPC || ctx.TargetGen == nil || ctx.TargetGen(ec.targetID) == ec.targetGen {
					if _, _, _, alive := findLiveGokuTarget(ctx.Actors, ctx.NPCs, ec.targetID, ec.targetGen, ec.isNPC); alive {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:       ec.targetID,
							TemplateID:     gokuBuffERootTarget,
							InstID:         gokuBuffERootTarget,
							Stacks:         1,
							DurationMS:     uint32(gokuERootMS),
							AllowNPCTarget: ec.isNPC,
						})
					}
				}
			}
		}
		if nowMs >= ec.punchAtMS {
			s.eCast = nil
			aimX, aimY := ec.aimX, ec.aimY
			if ec.targetID != 0 && (ec.isNPC || ctx.TargetGen == nil || ctx.TargetGen(ec.targetID) == ec.targetGen) {
				if lx, ly, _, alive := findLiveGokuTarget(ctx.Actors, ctx.NPCs, ec.targetID, ec.targetGen, ec.isNPC); alive {
					aimX, aimY = lx, ly
				}
			}
			destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, int16(gokuEConeRadius), true)
			res.Skills = append(res.Skills, SkillEvent{
				Template: gokuSkillE,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:        "cone",
				Template:     gokuSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        destX,
				DestY:        destY,
				Radius:       gokuEConeRadius,
				AngleDeg:     gokuEConeAngleDeg,
				DamageMult:   gokuEDmgMult,
				School:       "energy",
				OnHitBuffs:   []uint32{gokuBuffESlow},
				PushTargets:  true,
				PushDist:     gokuEPushDist,
				PushSpeed:    gokuEPushSpeed,
				PushMoveType: 1,
			})
		}
	}

	// 2. R Normal (316101) approach -> 0.25s channel -> throw + wall-slam check
	if rc := s.rChannel; rc != nil && rc.gen == s.spawnGen {
		if ctx.Stunned || ctx.Silenced {
			s.rChannel = nil
		} else {
			if !rc.arrived && nowMs >= rc.arriveAtMS {
				rc.arrived = true
				res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: rc.approachX, DestY: rc.approachY, MoveType: 5})
			}
			if nowMs >= rc.castAtMS {
				s.rChannel = nil
				genMatch := rc.isNPC || ctx.TargetGen == nil || ctx.TargetGen(rc.targetID) == rc.targetGen
				tx, ty, targetCCImm, alive := findLiveGokuTarget(ctx.Actors, ctx.NPCs, rc.targetID, rc.targetGen, rc.isNPC)
				if genMatch && alive {
					var rawThrowX, rawThrowY int16
					if rc.hasCustomAim {
						rawThrowX, rawThrowY = Aimed(tx, ty, rc.throwAimX, rc.throwAimY, gokuRThrowDist, true)
					} else if ctx.PosX != tx || ctx.PosY != ty {
						rawThrowX, rawThrowY = Aimed(tx, ty, tx+(tx-ctx.PosX), ty+(ty-ctx.PosY), gokuRThrowDist, true)
					} else {
						rawThrowX, rawThrowY = tx+gokuRThrowDist, ty
					}
					walls := ctx.DashWalls
					if len(walls) == 0 {
						walls = ctx.Walls
					}
					clippedX, clippedY := ClipTankMotion(walls, tx, ty, rawThrowX, rawThrowY, ctx.Bounds)
					hitWall := !targetCCImm && (clippedX != rawThrowX || clippedY != rawThrowY)

					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:        "circle",
						Template:     gokuSkillR,
						TargetID:     rc.targetID,
						StartX:       ctx.PosX,
						StartY:       ctx.PosY,
						DestX:        clippedX,
						DestY:        clippedY,
						Radius:       64,
						ExactCenter:  true,
						DamageMult:   gokuRNormDmgMult,
						School:       "energy",
						OnHitBuffs:   []uint32{gokuBuffRShred},
						PushTargets:  true,
						PushDestX:    clippedX,
						PushDestY:    clippedY,
						PushSpeed:    gokuRThrowSpeed,
						PushMoveType: 1,
					})
					if hitWall {
						slamDist := math.Hypot(float64(clippedX-tx), float64(clippedY-ty))
						slamDelay := int(math.Round(slamDist * 1000.0 / float64(gokuRThrowSpeed)))
						if slamDelay < 20 {
							slamDelay = 20
						}
						targetID := rc.targetID
						targetGen := rc.targetGen
						isNPC := rc.isNPC
						sx, sy := clippedX, clippedY
						res.Delayed = append(res.Delayed, DelayedAction{
							DelayMS: slamDelay,
							RunEx: func(live *DelayedContext) ActionResult {
								if live == nil {
									return ActionResult{}
								}
								if isNPC {
									if len(live.NPCs) > 0 {
										if _, _, _, alive := findLiveGokuTarget(nil, live.NPCs, targetID, 0, true); !alive {
											return ActionResult{}
										}
									}
								} else {
									if live.TargetGen != nil && live.TargetGen(targetID) != targetGen {
										return ActionResult{}
									}
									if live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
										return ActionResult{}
									}
									if live.IsTargetInStasis != nil && live.IsTargetInStasis(targetID) {
										return ActionResult{}
									}
									if len(live.Actors) > 0 {
										if _, _, _, alive := findLiveGokuTarget(live.Actors, nil, targetID, targetGen, false); !alive {
											return ActionResult{}
										}
									}
								}
								return ActionResult{
									AreaHits: []AreaHitEvent{{
										Shape:       "circle",
										Template:    gokuSkillR,
										TargetID:    targetID,
										StartX:      sx,
										StartY:      sy,
										DestX:       sx,
										DestY:       sy,
										Radius:      64,
										ExactCenter: true,
										DamageMult:  gokuRWallDmgMult,
										School:      "energy",
										OnHitBuffs:  []uint32{gokuBuffRWallStun},
									}},
								}
							},
						})
					}
				}
			}
		}
	}

	// 3. R Super Saiyan (316101) 1s untargetable flurry
	if rf := s.rFlurry; rf != nil && rf.gen == s.spawnGen {
		genMatch := rf.isNPC || ctx.TargetGen == nil || ctx.TargetGen(rf.targetID) == rf.targetGen
		tx, ty, _, alive := findLiveGokuTarget(ctx.Actors, ctx.NPCs, rf.targetID, rf.targetGen, rf.isNPC)
		if !genMatch || !alive {
			s.rFlurry = nil
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffRUntarg, InstID: gokuBuffRUntarg, Remove: true},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Remove: true},
			)
		} else {
			for rf.strikesDone < gokuRSaiyanTicks && nowMs >= rf.nextStrikeAt {
				rf.strikesDone++
				switch rf.strikesDone {
				case 2:
					rf.nextStrikeAt += 330
				case 3:
					rf.nextStrikeAt += 330
				default:
					rf.nextStrikeAt = rf.endAtMS + 1
				}
				dashWalls := ctx.DashWalls
				if len(dashWalls) == 0 {
					dashWalls = ctx.Walls
				}
				appX, appY := gokuApproachDest(dashWalls, ctx.PosX, ctx.PosY, tx, ty, 48, ctx.Bounds)
				res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: appX, DestY: appY, MoveType: 5})
				res.Skills = append(res.Skills, SkillEvent{
					Template: gokuSkillR,
					TargetID: rf.targetID,
					StartX:   appX,
					StartY:   appY,
					DestX:    tx,
					DestY:    ty,
				})
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    gokuSkillR,
					TargetID:    rf.targetID,
					StartX:      appX,
					StartY:      appY,
					DestX:       tx,
					DestY:       ty,
					Radius:      64,
					ExactCenter: true,
					DamageMult:  gokuRSaiyanTickDmg,
					School:      "energy",
				})
			}
			if nowMs >= rf.endAtMS && rf.strikesDone >= gokuRSaiyanTicks {
				s.rFlurry = nil
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffRUntarg, InstID: gokuBuffRUntarg, Remove: true},
					BuffEvent{TargetID: ctx.ActorID, TemplateID: gokuBuffSelfSkillBn, InstID: gokuBuffSelfSkillBn, Remove: true},
				)
			}
		}
	}

	// 4. Space 2 (316302) Kamehameha beam ticks (every 0.2s, 8 ticks = 360% total)
	if k := s.kame; k != nil && k.gen == s.spawnGen {
		for k.ticksDone < gokuKameTickCount && nowMs >= k.nextTickAtMS {
			k.ticksDone++
			k.nextTickAtMS += gokuKameTickMS
			res.AreaHits = append(res.AreaHits, s.newKameAreaHitLocked(k))
		}
		if nowMs >= k.endAtMS {
			s.kame = nil
			appendActionResults(&res, s.exitSaiyanFormLocked(ctx.ActorID, nowMs, ctx.CDRPct))
		}
	} else if s.rFlurry == nil && s.formActive && nowMs >= s.formEndMS {
		// 5. Super Saiyan natural 8s expiration -> revert to normal form + start 19s CD
		appendActionResults(&res, s.exitSaiyanFormLocked(ctx.ActorID, nowMs, ctx.CDRPct))
	}

	return res
}
