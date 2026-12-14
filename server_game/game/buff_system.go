package game

import (
	"math"
	"math/rand"
)

// Buff/debuff EffectType constants matching BuffTemplate_table.xml and battle_runtime.py.
const (
	BuffEffectIncomingAmp int32 = 2   // Debuff: incoming damage amplification (+%)
	BuffEffectPeriodic    int32 = 27  // Periodic DoT (<0) or HoT (>0) every CoolTime ms
	BuffEffectDmgReduce   int32 = 29  // Damage reduction (%)
	BuffEffectStun        int32 = 30  // Stun / Knockup / Freeze (cannot move, attack, or cast)
	BuffEffectSilence     int32 = 31  // Silence (cannot cast skills)
	BuffEffectBanSkills   int32 = 35  // Silence excluding basic attack (masked by EffectValB)
	BuffEffectRoot        int32 = 36  // Root / Snare (cannot move, can attack/cast)
	BuffEffectConfuse     int32 = 39  // Confuse / Disorient (client-side reverse controls)
	BuffEffectUnstoppable int32 = 54  // Unstoppable / CC immunity against harmful hard CC
	BuffEffectRescue      int32 = 58  // Death prevention / rescue window (Deadpool R 344101)
	BuffEffectCharm       int32 = 62  // Charm / forced pull lock (blocked by Unstoppable)
	BuffEffectBanActions  int32 = 66  // Ban actions including basic attack (masked by EffectValB)
	BuffEffectTaunt       int32 = 88  // Taunt / fear (blocked by Unstoppable)
	BuffEffectMPRecover   int32 = 82  // Periodic MP recovery every CoolTime ms
	BuffEffectAttrMod     int32 = 201 // Attribute modifier (TypeParam selects attribute)
)

// Buff effect types for per-school immunity and projectile blocking.
const (
	BuffEffectSchoolImmune int32 = 25 // Per-school damage immunity (TypeParam: 1=phys,2=energy,3=true)
	BuffEffectStealth      int32 = 26 // Stealth / invisibility
	BuffEffectProjBlock    int32 = 40 // Block incoming projectiles (EffectValB: 0=all,1=basic-only)
	BuffEffectProjReflect  int32 = 41 // Reflect incoming projectiles back at attacker
)

// Attribute TypeParam constants for EffectType == 201 (matching battle_runtime.py).
const (
	AttrAllAtk             int32 = 1
	AttrAllArmor           int32 = 2
	AttrAllPierce          int32 = 3
	AttrPhysAtk            int32 = 4
	AttrEnergyAtk          int32 = 5
	AttrPhysArmor          int32 = 6
	AttrEnergyArmor        int32 = 7
	AttrPhysPierce         int32 = 8
	AttrEnergyPierce       int32 = 9
	AttrAttackSpeed        int32 = 10
	AttrMoveSpeed          int32 = 11
	AttrAllMaxHP           int32 = 12
	AttrRespawnTime        int32 = 13
	AttrDmgTaken           int32 = 19
	AttrSkillDmgTaken      int32 = 20
	AttrHealMod            int32 = 21
	AttrCCResist           int32 = 24
	AttrCritChance         int32 = 27
	AttrLifesteal          int32 = 28
	AttrCritDamage         int32 = 31
	AttrPhysArmorIgnorePct int32 = 33
	AttrArmorPenPct        int32 = 34
	AttrBasicDmgTaken      int32 = 35
)

// ----- Per-school Immunity Buff Templates -----
// Python ref: TankActions.damage_immune() checks specific buff templates per school.
var schoolImmunePhysical = map[uint32]bool{332205: true} // immune physical only
var schoolImmuneEnergy = map[uint32]bool{333301: true}   // immune energy only
var schoolImmuneTrue = map[uint32]bool{330305: true}     // immune true only
var schoolImmuneAll = map[uint32]bool{                   // immune all damage
	382121: true, 318402: true, 371111: true, 367303: true, 357402: true, 338103: true, 354404: true,
	344103: true, 344104: true, 329304: true, 316107: true,
}

// ----- Projectile Block/Reflect Buff Templates -----
// Python ref: TankActions.projectile_blocked()
var projBlockAll = map[uint32]bool{351401: true, 323401: true, 382121: true, 334212: true, 341401: true, 318402: true, 386111: true}
var projBlockBasicOnly = map[uint32]bool{332206: true} // Luffy: block basic attacks only
var projReflect = map[uint32]bool{}                    // Legacy instant reflect (Tsubasa uses projBlockAll + OnProjectileBlocked)

// IsSchoolImmuneLocked checks if the target has a per-school damage immunity buff active.
// Python ref: TankActions.damage_immune() checks specific buff template IDs per school.
func IsSchoolImmuneLocked(s *MemberState, school string, nowMS int64) bool {
	if s == nil || s.ActiveBuffs == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		tid := b.TemplateID
		// Generic all-school immunity
		if schoolImmuneAll[tid] {
			return true
		}
		switch school {
		case "physical":
			if schoolImmunePhysical[tid] {
				return true
			}
		case "energy":
			if schoolImmuneEnergy[tid] {
				return true
			}
		case "true":
			if schoolImmuneTrue[tid] {
				return true
			}
		}
	}
	return false
}

// CheckProjectileBlockedLocked checks if the target has a buff that blocks or reflects projectiles.
// Returns (blocked, reflected). If reflected, the caller should create a new bullet aimed at the attacker.
// Python ref: TankActions.projectile_blocked()
func CheckProjectileBlockedLocked(s *MemberState, isBasic bool, nowMS int64) (blocked bool, reflected bool) {
	if s == nil || s.ActiveBuffs == nil {
		return false, false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		tid := b.TemplateID
		// Reflect takes priority (Tsubasa/Kakashi)
		if projReflect[tid] {
			return true, true
		}
		// Full block (Saitama, etc.)
		if projBlockAll[tid] {
			return true, false
		}
		// Basic-attack-only block (Luffy)
		if isBasic && projBlockBasicOnly[tid] {
			return true, false
		}
	}
	return false, false
}

// WoundReductionsLocked returns a slice of heal-reduction factors from active DoT debuffs.
// Active DoTs, burns, and Scorpion poison share one 30% wound pool (non-stacking).
// Python ref: combat_math.heal() & battle_runtime.py:1072-1073.
func WoundReductionsLocked(s *MemberState, nowMS int64) []float64 {
	if s == nil || s.ActiveBuffs == nil {
		return nil
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if (b.EffectType == BuffEffectPeriodic && b.EffectValA < 0) ||
			b.TemplateID == 368102 || b.TemplateID == 368311 ||
			b.TemplateID == 364102 || (b.TemplateID >= 364105 && b.TemplateID <= 364107) ||
			(b.TemplateID >= 343111 && b.TemplateID <= 343120) ||
			isPhoenixBurnBuff(b.TemplateID) {
			return []float64{0.30}
		}
	}
	return nil
}

// ActiveBuff tracks an active buff or debuff on a battle actor.
type ActiveBuff struct {
	TemplateID         uint32
	InstID             uint32
	CasterID           uint32
	SourceGen          uint32
	CasterPower        float64
	EffectType         int32
	TypeParam          int32
	ValType            int32
	EffectValA         float64
	EffectValB         int32
	TimeEffectValA     float64
	StackAdd           float64
	Stacks             uint8
	MaxStacks          uint8
	CoolTime           int32
	Aspect             int32
	FixType            int32
	FixValType         int32
	FixParam           float64
	CustomFlatBonus    float64
	HasCustomFlatBonus bool
	StartedAt          int64
	NextTickAt         int64
	ExpiresAt          int64 // 0 = permanent until removed
	RemainingHits      int32 // remaining hit charges for hit-count wards (e.g. Sasuke 368414)
}

// AttrChangeEvent represents a synced attribute change (msg 1560) to send to clients.
type AttrChangeEvent struct {
	CharID     uint32
	UpdateType uint8 // 1 = move speed, 4 = fire interval ms
	Value      int32
}

// isTempDefenseBuffLocked returns true for temporary defense / damage-reduction buffs stripped/blocked by Groot Space.
func isTempDefenseBuffLocked(tpl BuffTemplateData) bool {
	return tpl.EffectType == BuffEffectDmgReduce || tpl.EffectType == 44 || tpl.EffectType == 48 ||
		(tpl.EffectType == BuffEffectAttrMod &&
			(((tpl.TypeParam == AttrAllArmor || tpl.TypeParam == AttrPhysArmor || tpl.TypeParam == AttrEnergyArmor) && tpl.EffectValA > 0) ||
				((tpl.TypeParam == AttrDmgTaken || tpl.TypeParam == AttrSkillDmgTaken) && tpl.EffectValA < 0)))
}

// isHardCC returns true for control effects blocked by Unstoppable (EffectType 54).
func isHardCC(effectType int32) bool {
	switch effectType {
	case BuffEffectStun, BuffEffectSilence, BuffEffectBanSkills, BuffEffectRoot, BuffEffectConfuse, BuffEffectCharm, BuffEffectBanActions, BuffEffectTaunt:
		return true
	}
	return false
}

// isHardCCLocked includes special hard-CC template IDs (e.g. Dr. Strange R exile 357402) alongside effectType checks.
func isHardCCLocked(templateID uint32, tpl BuffTemplateData) bool {
	return isHardCC(tpl.EffectType) || templateID == 357402 || templateID == 487402 || templateID == 488402
}

// isCCImmuneLocked returns true if s has active Unstoppable (54), CC-immune (21), or DamageImmuneUntil.
func isCCImmuneLocked(s *MemberState, nowMS int64) bool {
	if s == nil {
		return false
	}
	if s.DamageImmuneUntil > nowMS {
		return true
	}
	for _, b := range s.ActiveBuffs {
		if (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) && (b.EffectType == BuffEffectUnstoppable || b.EffectType == 21 || b.TemplateID == 352601 || b.TemplateID == 474601 || b.TemplateID == 475601 || b.TemplateID == 371306 || b.TemplateID == 371401 || b.TemplateID == 367303 || b.TemplateID == 357402 || b.TemplateID == 354404 || b.TemplateID == 329304 || b.TemplateID == 356302 || b.TemplateID == 485302 || b.TemplateID == 486302 || b.TemplateID == 316107) {
			return true
		}
	}
	return false
}

func isAreaExiledOrStasisLocked(s *MemberState, nowMS int64) bool {
	if s == nil || s.ActiveBuffs == nil {
		return false
	}
	return hasActiveBuffTemplateLocked(s, 371306, nowMS) ||
		hasActiveBuffTemplateLocked(s, 371401, nowMS) ||
		hasActiveBuffTemplateLocked(s, 367303, nowMS) ||
		hasActiveBuffTemplateLocked(s, 357402, nowMS) ||
		hasActiveBuffTemplateLocked(s, 354404, nowMS) ||
		hasActiveEffectLocked(s, 56, nowMS)
}

// IsInStasis reports whether charID currently has an active stasis/exile effect (e.g. Doraemon R 354404, Dr. Strange 357402).
func (bs *BattleState) IsInStasis(charID uint32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return isAreaExiledOrStasisLocked(bs.States[charID], nowMS)
}

// IsTargetUntargetable reports whether charID is currently untargetable by projectiles or target locks.
func (bs *BattleState) IsTargetUntargetable(charID uint32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return false
	}
	return hasActiveBuffTemplateLocked(s, 354121, nowMS) ||
		hasActiveBuffTemplateLocked(s, 364409, nowMS) ||
		hasActiveBuffTemplateLocked(s, 316107, nowMS) ||
		isAreaExiledOrStasisLocked(s, nowMS) ||
		hasActiveEffectLocked(s, BuffEffectStealth, nowMS) && !hasActiveEffectLocked(s, 32, nowMS) ||
		hasActiveEffectLocked(s, 21, nowMS)
}

// IsCCImmune returns true if charID is currently immune to hard CC and forced displacement.
func (bs *BattleState) IsCCImmune(charID uint32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return isCCImmuneLocked(bs.States[charID], nowMS)
}

// HasActiveEffect returns true if charID currently has an active buff with the given EffectType.
func (bs *BattleState) HasActiveEffect(charID uint32, effectType int32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.EffectType == effectType && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
			return true
		}
	}
	return false
}

// ShouldBlockDisplacement returns true when an enemy forced MoveEvent against targetID must be blocked by CC/damage immunity.
func (bs *BattleState) ShouldBlockDisplacement(casterID, targetID uint32, nowMS int64) bool {
	if bs == nil || targetID == 0 || targetID == casterID {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	target := bs.States[targetID]
	if target == nil || !target.Alive {
		return target != nil && !target.Alive
	}
	if caster := bs.States[casterID]; caster != nil && caster.Camp != 0 && caster.Camp == target.Camp {
		return false
	}
	return isCCImmuneLocked(target, nowMS)
}

// isCCForResistLocked matches Python battle_runtime.py is_cc check (hard CC + slow).
func isCCForResistLocked(templateID uint32, tpl BuffTemplateData) bool {
	if isHardCCLocked(templateID, tpl) {
		return true
	}
	if templateID == 381203 {
		return true
	}
	return tpl.EffectType == BuffEffectAttrMod && tpl.TypeParam == AttrMoveSpeed && tpl.EffectValA < 0
}

// ClearCaptainShieldBuffsLocked removes 323302 (Miễn CC) and 323303 (+50% tốc chạy) when Captain Space shield 323301 breaks/ends.
func ClearCaptainShieldBuffsLocked(s *MemberState, charID uint32) []BuffEvent {
	if s == nil || s.ActiveBuffs == nil {
		return nil
	}
	if _, ok := s.ActiveBuffs[323301]; !ok {
		return nil
	}
	var removed []BuffEvent
	for _, tid := range []uint32{323301, 323302, 323303} {
		if b, exists := s.ActiveBuffs[tid]; exists {
			delete(s.ActiveBuffs, tid)
			removed = append(removed, BuffEvent{Remove: true, TargetID: charID, TemplateID: tid, InstID: b.InstID})
		}
	}
	return removed
}

// ClearZeroShieldBuffs removes Captain Space shield-dependent buffs if charID's shield reached 0.
func (bs *BattleState) ClearZeroShieldBuffs(charID uint32) []BuffEvent {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.Shield > 0 {
		return nil
	}
	return ClearCaptainShieldBuffsLocked(s, charID)
}

// ApplyBuff registers, stacks, or removes a buff/debuff on a member using BuffTemplateData.
// Returns (applied, actualDurationMS, actualStacks). If rejected (e.g. target dead or CC-immune), returns (false, 0, 0).
func (bs *BattleState) ApplyBuff(ev BuffEvent, casterID uint32, nowMS int64) (bool, uint32, uint8) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.applyBuffLocked(ev, casterID, nowMS)
}

// applyBuffModifiersLocked checks target immunities/bans against casterCamp and adjusts harmful CC duration.
// Returns (allowed, adjustedDurationMS).
func applyBuffModifiersLocked(s *MemberState, casterCamp uint8, templateID uint32, tpl BuffTemplateData, hasTpl bool, baseDur int64, nowMS int64) (bool, int64) {
	dur := baseDur
	if !hasTpl {
		return true, dur
	}
	if isTempDefenseBuffLocked(tpl) {
		for _, b := range s.ActiveBuffs {
			if (b.TemplateID == 416323 || b.TemplateID == 606323) && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
				return false, 0
			}
		}
	}
	// NoelBox stasis (329304): reject all new buffs (allied or enemy), except companion box-lock buffs (329305/329306).
	if hasActiveBuffTemplateLocked(s, 329304, nowMS) && templateID != 329305 && templateID != 329306 {
		return false, 0
	}
	isNoelBoxLock := templateID == 329304 || templateID == 329305 || templateID == 329306
	if casterCamp != 0 && casterCamp != s.Camp {
		if !isNoelBoxLock && (hasActiveBuffTemplateLocked(s, 371306, nowMS) || hasActiveBuffTemplateLocked(s, 371401, nowMS) || hasActiveBuffTemplateLocked(s, 367303, nowMS) || hasActiveBuffTemplateLocked(s, 357402, nowMS) || hasActiveBuffTemplateLocked(s, 354404, nowMS) || hasActiveBuffTemplateLocked(s, 356302, nowMS) || hasActiveBuffTemplateLocked(s, 485302, nowMS) || hasActiveBuffTemplateLocked(s, 486302, nowMS) || hasActiveBuffTemplateLocked(s, 316107, nowMS) || hasActiveEffectLocked(s, 21, nowMS)) {
			return false, 0
		}
		// Doctor Strange passive 357103 / TimeHunter E 325212: immune to enemy silence / skill bans (31, 35, 66).
		if !isNoelBoxLock && (tpl.EffectType == BuffEffectSilence || tpl.EffectType == BuffEffectBanSkills || tpl.EffectType == BuffEffectBanActions) && (hasActiveBuffTemplateLocked(s, 357103, nowMS) || hasActiveBuffTemplateLocked(s, 325212, nowMS)) {
			return false, 0
		}
		// Python silence_chu_channel: external silences affecting slot 10 (ValB == 0 or ValB&8) bypass Chu Du R unstoppable (388402).
		chuSilenceBypass := (tpl.EffectType == BuffEffectBanSkills || tpl.EffectType == BuffEffectBanActions) &&
			(tpl.EffectValB == 0 || (int32(tpl.EffectValB)&8) != 0) &&
			hasActiveBuffTemplateLocked(s, 388402, nowMS)
		if !isNoelBoxLock && !chuSilenceBypass && isHardCCLocked(templateID, tpl) && hasActiveEffectLocked(s, BuffEffectUnstoppable, nowMS) {
			return false, 0
		}
		if !isNoelBoxLock && dur > 0 && isCCForResistLocked(templateID, tpl) {
			if rb, ok := s.ActiveBuffs[357103]; ok && (rb.ExpiresAt == 0 || nowMS < rb.ExpiresAt) {
				dur = int64(math.Round(float64(dur) * 1.25))
				if dur < 1 {
					dur = 1
				}
			}
			if rb, ok := s.ActiveBuffs[323402]; ok && (rb.ExpiresAt == 0 || nowMS < rb.ExpiresAt) {
				dur = int64(math.Round(float64(dur) * 0.5))
				if dur < 1 {
					dur = 1
				}
			}
			if rb, ok := s.ActiveBuffs[367407]; ok && (rb.ExpiresAt == 0 || nowMS < rb.ExpiresAt) {
				dur = int64(math.Round(float64(dur) * 0.5))
				if dur < 1 {
					dur = 1
				}
			}
			if rb, ok := s.ActiveBuffs[308603]; ok && (rb.ExpiresAt == 0 || nowMS < rb.ExpiresAt) {
				dur = int64(math.Round(float64(dur) * 0.5))
				if dur < 1 {
					dur = 1
				}
			}
			for _, bid := range []uint32{356111, 485111, 486111} {
				if rb, ok := s.ActiveBuffs[bid]; ok && (rb.ExpiresAt == 0 || nowMS < rb.ExpiresAt) {
					dur = int64(math.Round(float64(dur) * 0.5))
					if dur < 1 {
						dur = 1
					}
					break
				}
			}
		}
	}
	return true, dur
}

// PreviewBuffDuration returns the effective CC-adjusted duration (ms) for applying templateID from casterID to targetID at nowMS.
func (bs *BattleState) PreviewBuffDuration(targetID, casterID, templateID uint32, baseMS uint32, nowMS int64) uint32 {
	if bs == nil {
		return baseMS
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[targetID]
	if s == nil {
		return baseMS
	}
	tpl, hasTpl := GetBuffTemplate(templateID)
	dur := int64(baseMS)
	if hasTpl && dur <= 0 && tpl.PersistTime > 0 {
		dur = int64(tpl.PersistTime)
	}
	var casterCamp uint8
	if caster := bs.States[casterID]; caster != nil {
		casterCamp = caster.Camp
	}
	allowed, adj := applyBuffModifiersLocked(s, casterCamp, templateID, tpl, hasTpl, dur, nowMS)
	if !allowed {
		return 0
	}
	if adj <= 0 {
		return baseMS
	}
	return uint32(adj)
}

func (bs *BattleState) applyBuffLocked(ev BuffEvent, casterID uint32, nowMS int64) (bool, uint32, uint8) {
	key := ev.InstID
	if key == 0 {
		key = ev.TemplateID
	}
	s, ok := bs.States[ev.TargetID]
	if !ok {
		if ev.AllowNPCTarget && bs.NPCs != nil {
			if npc, npcOK := bs.NPCs[ev.TargetID]; npcOK && npc != nil {
				return bs.applyNPCBuffLocked(npc, ev, key, casterID, nowMS)
			}
		}
		return false, 0, 0
	}
	if s.ActiveBuffs == nil {
		s.ActiveBuffs = make(map[uint32]ActiveBuff)
	}
	if ev.Remove {
		if existing, existed := s.ActiveBuffs[key]; existed {
			delete(s.ActiveBuffs, key)
			if s.BuffVersions == nil {
				s.BuffVersions = make(map[uint32]uint64)
			}
			s.BuffVersions[existing.TemplateID]++
		}
		targetTpl := ev.TemplateID
		if targetTpl == 0 {
			targetTpl = key
		}
		if len(s.ShieldBuckets) > 0 && targetTpl != 0 {
			prevNamed := sumShieldBuckets(s.ShieldBuckets)
			unnamed := s.Shield - prevNamed
			if unnamed < 0 {
				unnamed = 0
			}
			kept := s.ShieldBuckets[:0]
			removedBucket := false
			for _, sb := range s.ShieldBuckets {
				if sb.TemplateID == targetTpl {
					removedBucket = true
					continue
				}
				kept = append(kept, sb)
			}
			if removedBucket {
				s.ShieldBuckets = kept
				s.Shield = unnamed + sumShieldBuckets(kept)
			}
		}
		return true, 0, 0
	}
	if !s.Alive {
		return false, 0, 0
	}
	if ev.RequireBuff != 0 {
		rb, ok := s.ActiveBuffs[ev.RequireBuff]
		if !ok || (rb.ExpiresAt > 0 && nowMS >= rb.ExpiresAt) {
			return false, 0, 0
		}
	}

	tpl, hasTpl := GetBuffTemplate(ev.TemplateID)
	dur := int64(ev.DurationMS)
	if hasTpl && dur <= 0 && tpl.PersistTime > 0 {
		dur = int64(tpl.PersistTime)
	}

	var casterCamp uint8
	if caster, ok := bs.States[casterID]; ok {
		casterCamp = caster.Camp
	}
	allowed, adjDur := applyBuffModifiersLocked(s, casterCamp, ev.TemplateID, tpl, hasTpl, dur, nowMS)
	if !allowed {
		return false, 0, 0
	}
	dur = adjDur

	var expiresAt int64
	if dur > 0 {
		expiresAt = nowMS + dur
	}

	stacks, maxStacks := resolveBuffStacksLocked(func() *ActiveBuff {
		if b, ok := s.ActiveBuffs[key]; ok {
			return &b
		}
		return nil
	}(), ev.TemplateID, ev.Stacks, tpl, hasTpl, nowMS)

	var nextTickAt int64
	isScorpionPoison := ev.TemplateID >= 343111 && ev.TemplateID <= 343120
	isPhoenixBurn := isPhoenixBurnBuff(ev.TemplateID)
	isSupermanBurn := isSupermanBurnBuff(ev.TemplateID)
	isDraculaDot := isDraculaDotBuff(ev.TemplateID)
	isDraculaHot := ev.TemplateID == 332112 || ev.TemplateID == 469112
	var casterGen uint32
	var casterPower float64
	if caster, ok := bs.States[casterID]; ok && caster != nil {
		casterGen = caster.Generation
		if isScorpionPoison {
			casterPower = bs.getEffectiveEnergyAttackLocked(casterID, nowMS)
		} else if isSupermanBurn {
			casterPower = bs.getEffectivePhysAttackLocked(casterID, nowMS)
		}
	}
	if hasTpl && ev.TemplateID != 311204 && ev.TemplateID != 353123 && ev.TemplateID != 355204 && ev.TemplateID != 354209 && ev.TemplateID != 354210 && (tpl.EffectType == BuffEffectPeriodic || tpl.EffectType == BuffEffectMPRecover || tpl.EffectType == 40 || (tpl.EffectType == 60 && ((ev.TemplateID >= 305100 && ev.TemplateID <= 305102) || isScorpionPoison || isPhoenixBurn || isDraculaDot))) && tpl.CoolTime > 0 {
		nextTickAt = nowMS + int64(tpl.CoolTime)
	}
	if isPhoenixBurn || isSupermanBurn || isDraculaDot || isDraculaHot {
		if existing, ok := s.ActiveBuffs[key]; ok && existing.CasterID == casterID && existing.SourceGen == casterGen && existing.NextTickAt > 0 && (existing.ExpiresAt == 0 || nowMS < existing.ExpiresAt) {
			nextTickAt = existing.NextTickAt
		}
	}
	if isScorpionPoison {
		for oldKey, existing := range s.ActiveBuffs {
			if existing.TemplateID >= 343111 && existing.TemplateID <= 343120 && existing.CasterID == casterID {
				if existing.SourceGen == casterGen && existing.NextTickAt > 0 && (existing.ExpiresAt == 0 || nowMS < existing.ExpiresAt) {
					nextTickAt = existing.NextTickAt
				}
				if oldKey != key {
					delete(s.ActiveBuffs, oldKey)
				}
			}
		}
	}
	var remainingHits int32
	if (ev.TemplateID == 368414 || ev.TemplateID == 309111 || ev.TemplateID == 309131) && hasTpl && tpl.EffectType == 22 && tpl.EffectValA > 0 {
		remainingHits = int32(math.Round(tpl.EffectValA))
	}

	s.ActiveBuffs[key] = ActiveBuff{
		TemplateID:         ev.TemplateID,
		InstID:             key,
		CasterID:           casterID,
		SourceGen:          casterGen,
		CasterPower:        casterPower,
		EffectType:         tpl.EffectType,
		TypeParam:          tpl.TypeParam,
		ValType:            tpl.ValType,
		EffectValA:         tpl.EffectValA,
		EffectValB:         tpl.EffectValB,
		TimeEffectValA:     tpl.TimeEffectValA,
		StackAdd:           tpl.StackAdd,
		Stacks:             stacks,
		MaxStacks:          maxStacks,
		CoolTime:           tpl.CoolTime,
		Aspect:             tpl.Aspect,
		FixType:            tpl.FixType,
		FixValType:         tpl.FixValType,
		FixParam:           tpl.FixParam,
		CustomFlatBonus:    ev.CustomFlatBonus,
		HasCustomFlatBonus: ev.HasCustomFlatBonus,
		StartedAt:          nowMS,
		NextTickAt:         nextTickAt,
		ExpiresAt:          expiresAt,
		RemainingHits:      remainingHits,
	}
	if s.BuffVersions == nil {
		s.BuffVersions = make(map[uint32]uint64)
	}
	s.BuffVersions[ev.TemplateID]++

	var actualDur uint32
	if dur > 0 {
		actualDur = uint32(dur)
	}
	return true, actualDur, stacks
}

func (bs *BattleState) applyNPCBuffLocked(npc *MapNPC, ev BuffEvent, key, casterID uint32, nowMS int64) (bool, uint32, uint8) {
	if ev.Remove {
		if npc.ActiveBuffs != nil {
			delete(npc.ActiveBuffs, key)
		}
		return true, 0, 0
	}
	if !npc.Alive || npc.MaxHP < 0 {
		return false, 0, 0
	}
	if npc.ActiveBuffs == nil {
		npc.ActiveBuffs = make(map[uint32]ActiveBuff)
	}
	if ev.RequireBuff != 0 {
		rb, ok := npc.ActiveBuffs[ev.RequireBuff]
		if !ok || (rb.ExpiresAt > 0 && nowMS >= rb.ExpiresAt) {
			return false, 0, 0
		}
	}
	tpl, hasTpl := GetBuffTemplate(ev.TemplateID)
	dur := int64(ev.DurationMS)
	if hasTpl && dur <= 0 && tpl.PersistTime > 0 {
		dur = int64(tpl.PersistTime)
	}
	var expiresAt int64
	if dur > 0 {
		expiresAt = nowMS + dur
	}
	stacks, _ := resolveBuffStacksLocked(func() *ActiveBuff {
		if b, ok := npc.ActiveBuffs[key]; ok {
			return &b
		}
		return nil
	}(), ev.TemplateID, ev.Stacks, tpl, hasTpl, nowMS)
	npc.ActiveBuffs[key] = ActiveBuff{
		TemplateID:     ev.TemplateID,
		InstID:         key,
		CasterID:       casterID,
		Stacks:         stacks,
		EffectType:     tpl.EffectType,
		TypeParam:      tpl.TypeParam,
		ValType:        tpl.ValType,
		EffectValA:     tpl.EffectValA,
		EffectValB:     tpl.EffectValB,
		TimeEffectValA: tpl.TimeEffectValA,
		StackAdd:       tpl.StackAdd,
		CoolTime:       tpl.CoolTime,
		StartedAt:      nowMS,
		ExpiresAt:      expiresAt,
	}
	var actualDur uint32
	if dur > 0 {
		actualDur = uint32(dur)
	}
	return true, actualDur, stacks
}

func hasActiveEffectLocked(s *MemberState, effectType int32, nowMS int64) bool {
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue // expired — skip but don't delete; tickBuffs handles removal + client notification
		}
		if b.EffectType == effectType {
			return true
		}
	}
	return false
}

func hasActiveBuffTemplateLocked(s *MemberState, templateID uint32, nowMS int64) bool {
	if s == nil || s.ActiveBuffs == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.TemplateID == templateID {
			return true
		}
	}
	return false
}

// CanMove returns false if the member is stunned (30) or rooted (36).
func (bs *BattleState) CanMove(charID uint32, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.canMoveLocked(charID, nowMS)
}

func (bs *BattleState) canMoveLocked(charID uint32, nowMS int64) bool {
	s, ok := bs.States[charID]
	if !ok || s.ActiveBuffs == nil {
		return true
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue // expired — skip but don't delete; tickBuffs handles removal + client notification
		}
		if b.EffectType == BuffEffectStun || b.EffectType == BuffEffectRoot || b.EffectType == BuffEffectCharm || b.TemplateID == 371306 || b.TemplateID == 371401 || b.TemplateID == 367303 || b.TemplateID == 357402 || b.TemplateID == 354404 || b.TemplateID == 344104 || b.TemplateID == 329304 || isDraculaRitualLockBuff(b.TemplateID) {
			return false
		}
	}
	return true
}

// CanCastSlot returns false if the member is stunned, silenced, or banned from using slotNo.
func (bs *BattleState) CanCastSlot(charID uint32, slotNo uint8, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return canCastSlotLocked(bs.States[charID], slotNo, nowMS)
}

// CanCastForcedBasic returns true when charID can perform a taunt-forced basic attack (slot 0),
// ignoring Wolf taunt/taunt-move (314303 EffectType 88 / 314304) while still blocking stun, exile, and other slot-0 bans.
func (bs *BattleState) CanCastForcedBasic(charID uint32, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return canCastForcedBasicLocked(bs.States[charID], nowMS)
}

func canCastForcedBasicLocked(s *MemberState, nowMS int64) bool {
	return canCastSlotLockedWithOptions(s, 0, false, true, nowMS)
}

func canCastSlotLocked(s *MemberState, slotNo uint8, nowMS int64) bool {
	return canCastSlotLockedWithOptions(s, slotNo, false, false, nowMS)
}

// CanCastSlotUseInStun returns true for iUseInStun=1 skills (e.g. Thach Sanh R 338101):
// ignores BuffEffectStun (30), while still blocking exile/stasis (357402, 367303) and skill/action seals (35, 66).
func (bs *BattleState) CanCastSlotUseInStun(charID uint32, slotNo uint8, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return canCastSlotLockedEx(bs.States[charID], slotNo, true, nowMS)
}

func canCastSlotLockedEx(s *MemberState, slotNo uint8, allowStun bool, nowMS int64) bool {
	return canCastSlotLockedWithOptions(s, slotNo, allowStun, false, nowMS)
}

func canCastSlotLockedWithOptions(s *MemberState, slotNo uint8, allowStun, allowTauntSlot0 bool, nowMS int64) bool {
	if s == nil || s.ActiveBuffs == nil {
		return true
	}
	var mask int32
	switch slotNo {
	case 0:
		mask = 1
	case 1:
		mask = 2
	case 2:
		mask = 4
	case 3, 10:
		mask = 8
	case 4:
		mask = 16
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue // expired — skip but don't delete; tickBuffs handles removal + client notification
		}
		if b.TemplateID == 367303 || b.TemplateID == 357402 || b.TemplateID == 354404 || b.TemplateID == 344104 || b.TemplateID == 329304 || isDraculaRitualLockBuff(b.TemplateID) {
			return false
		}
		if allowTauntSlot0 && slotNo == 0 && b.TemplateID == 320311 {
			return false
		}
		switch b.EffectType {
		case BuffEffectTaunt:
			if allowTauntSlot0 && slotNo == 0 {
				continue
			}
			return false
		case BuffEffectCharm:
			if allowTauntSlot0 && slotNo == 0 && b.TemplateID == 314304 {
				continue
			}
			return false
		case BuffEffectStun:
			if !allowStun {
				return false
			}
		case BuffEffectBanSkills:
			slotMask := int32(b.EffectValB)
			if slotMask == 0 {
				slotMask = int32(b.EffectValA)
			}
			if slotNo != 0 && (slotMask == 0 || (mask != 0 && slotMask&mask != 0)) {
				return false
			}
		case BuffEffectBanActions:
			slotMask := int32(b.EffectValB)
			if slotMask == 0 {
				slotMask = int32(b.EffectValA)
			}
			if slotMask == 0 || (mask != 0 && slotMask&mask != 0) {
				return false
			}
		}
	}
	return true
}

// HasInterruptCC reports whether charID currently has stun (30) or charm (62) that interrupts channels.
func (bs *BattleState) HasInterruptCC(charID uint32, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s == nil || s.ActiveBuffs == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType == BuffEffectStun || b.EffectType == BuffEffectCharm {
			return true
		}
	}
	return false
}

// IsStunned returns true if the member has an active stun/knockup buff (EffectType == 30).
func (bs *BattleState) IsStunned(charID uint32, nowMS int64) bool {
	return !bs.CanMove(charID, nowMS)
}

// IsSilenced returns true if the member has an active external silence or skill-ban buff (excluding self-locks like Chu Du 388406).
func (bs *BattleState) IsSilenced(charID uint32, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s == nil || !s.Alive {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.CasterID == charID {
			continue
		}
		if (b.EffectType == BuffEffectSilence && b.Aspect == -1) || b.EffectType == BuffEffectBanSkills || b.EffectType == BuffEffectBanActions {
			return true
		}
	}
	return false
}

// Cleanse removes all harmful debuffs (Aspect == -1) from charID and returns removal events.
// For Mikasa (10000078), matches mikasa_actions.py cleanse() by also removing enemy CC debuffs
// (EffectType 30, 35, 36, 39, 62, 66) even if BuffTemplate sets iAspect != -1.
// For Thach Sanh (10000063), matches thachsanh_actions.py:165-172 by clearing only Aspect == -1
// crowd control & move-speed slows (30, 31, 35, 36, 66, 201/AttrMoveSpeed<0), keeping unrelated marks/DoTs.
func (bs *BattleState) Cleanse(charID uint32, nowMS int64) []BuffEvent {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return nil
	}
	return bs.cleanseLocked(s, charID, nowMS)
}

func (bs *BattleState) cleanseLocked(s *MemberState, charID uint32, nowMS int64) []BuffEvent {
	if s == nil || s.ActiveBuffs == nil {
		return nil
	}
	var peerIDs map[uint32]bool
	for _, b := range s.ActiveBuffs {
		if isDraculaLinkOrLoanBuff(b.TemplateID) && b.CasterID != 0 && b.CasterID != charID {
			if peerIDs == nil {
				peerIDs = make(map[uint32]bool)
			}
			peerIDs[b.CasterID] = true
		}
	}
	var removed []BuffEvent
	for id, b := range s.ActiveBuffs {
		var shouldRemove bool
		if s.TankID == 10000063 {
			shouldRemove = b.Aspect == -1 && (b.EffectType == BuffEffectStun ||
				b.EffectType == BuffEffectSilence ||
				b.EffectType == BuffEffectBanSkills ||
				b.EffectType == BuffEffectRoot ||
				b.EffectType == BuffEffectBanActions ||
				(b.EffectType == BuffEffectAttrMod && b.TypeParam == AttrMoveSpeed && b.EffectValA < 0))
		} else {
			shouldRemove = b.Aspect == -1 || ((b.TemplateID == 368305 || b.TemplateID == 368405 || b.TemplateID == 344207 || b.TemplateID == 344211) && b.CasterID != charID)
			if !shouldRemove && (s.TankID == mkTankID || s.TankID == sgTankID) && b.CasterID != 0 && b.CasterID != charID {
				if caster, ok := bs.States[b.CasterID]; ok && caster.Camp != 0 && caster.Camp != s.Camp {
					switch b.EffectType {
					case BuffEffectStun, BuffEffectBanSkills, BuffEffectRoot, BuffEffectConfuse, BuffEffectCharm, BuffEffectBanActions:
						shouldRemove = true
					}
				}
			}
		}
		if isDraculaLinkOrLoanBuff(b.TemplateID) {
			shouldRemove = true
		}
		if shouldRemove {
			delete(s.ActiveBuffs, id)
			if s.BuffVersions == nil {
				s.BuffVersions = make(map[uint32]uint64)
			}
			s.BuffVersions[b.TemplateID]++
			removed = append(removed, BuffEvent{
				Remove:   true,
				TargetID: charID,
				InstID:   b.InstID,
			})
		}
	}
	removed = append(removed, bs.cleanseDraculaPeerLinksLocked(charID, peerIDs)...)
	return removed
}

// HealMaxHPPct heals charID by pct * MaxHP (respecting wounds and AttrHealMod), returning (newHP, actualHeal, ok).
func (bs *BattleState) HealMaxHPPct(charID uint32, pct float64, nowMS int64) (int32, int32, bool) {
	if pct <= 0 {
		return 0, 0, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || !s.Alive || s.MaxHP <= 0 || hasActiveBuffTemplateLocked(s, 344104, nowMS) || hasActiveBuffTemplateLocked(s, 329304, nowMS) {
		return 0, 0, false
	}
	healMod := 1.0 + AttrBonusLocked(s, nowMS, AttrHealMod)
	if healMod < 0 {
		healMod = 0
	}
	wounds := WoundReductionsLocked(s, nowMS)
	healAmt := int32(CalculateHeal(HealParams{
		Raw:             float64(s.MaxHP) * pct,
		IncomingBonus:   healMod - 1.0,
		WoundReductions: wounds,
	}))
	if healAmt <= 0 {
		return s.HP, 0, false
	}
	if hasActiveBuffTemplateLocked(s, 391113, nowMS) {
		s.LedgerHealing += int32(math.Round(float64(healAmt) * 1.25))
		return s.HP, 0, false
	}
	if s.HP >= s.MaxHP {
		return s.HP, 0, false
	}
	before := s.HP
	s.HP += healAmt
	if s.HP > s.MaxHP {
		s.HP = s.MaxHP
	}
	return s.HP, s.HP - before, s.HP > before
}

// HealMissingHPPct heals charID by pct * (MaxHP - HP) with heal modifiers/wounds.
func (bs *BattleState) HealMissingHPPct(charID uint32, pct float64, nowMS int64) (int32, int32, bool) {
	if pct <= 0 {
		return 0, 0, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || !s.Alive || s.MaxHP <= 0 || s.HP >= s.MaxHP || hasActiveBuffTemplateLocked(s, 344104, nowMS) || hasActiveBuffTemplateLocked(s, 329304, nowMS) {
		return 0, 0, false
	}
	healMod := 1.0 + AttrBonusLocked(s, nowMS, AttrHealMod)
	if healMod < 0 {
		healMod = 0
	}
	wounds := WoundReductionsLocked(s, nowMS)
	healAmt := int32(CalculateHeal(HealParams{
		Raw:             float64(s.MaxHP-s.HP) * pct,
		IncomingBonus:   healMod - 1.0,
		WoundReductions: wounds,
	}))
	if healAmt <= 0 {
		return s.HP, 0, false
	}
	if hasActiveBuffTemplateLocked(s, 391113, nowMS) {
		s.LedgerHealing += int32(math.Round(float64(healAmt) * 1.25))
		return s.HP, 0, false
	}
	before := s.HP
	s.HP += healAmt
	if s.HP > s.MaxHP {
		s.HP = s.MaxHP
	}
	return s.HP, s.HP - before, s.HP > before
}

// capDamagePerHitLocked enforces EffectType 48 per-hit MaxHP damage caps (e.g. Kaneki 350302 5% MaxHP).
func capDamagePerHitLocked(s *MemberState, damage int32, nowMS int64) int32 {
	if s == nil || damage <= 0 || s.MaxHP <= 0 || s.ActiveBuffs == nil {
		return damage
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType == 48 && b.FixValType == 2 && b.FixParam > 0 {
			capAmt := int32(math.Round(float64(s.MaxHP) * b.FixParam))
			if capAmt < 1 {
				capAmt = 1
			}
			if damage > capAmt {
				damage = capAmt
			}
		}
	}
	return damage
}

// ClearBuffsOnDeathLocked removes all active buffs on a dead member and emits BuffEvent removals.
func ClearBuffsOnDeathLocked(s *MemberState, memberID uint32, result *TickResult) {
	s.MapAmmoTemplate = 0
	s.MapAmmoRemaining = 0
	s.MapShieldHits = 0
	s.Shield = 0
	s.ShieldBuckets = nil
	s.LedgerDamage = 0
	s.LedgerHealing = 0
	s.LedgerSource = 0
	if s.ActiveBuffs == nil {
		return
	}
	for id, b := range s.ActiveBuffs {
		delete(s.ActiveBuffs, id)
		result.Buffs = append(result.Buffs, BuffEvent{
			Remove:   true,
			TargetID: memberID,
			InstID:   b.InstID,
		})
	}
}

// buffEffectiveVal computes current EffectValA including stacks and time-based decay/ramp.
func optimusRageScaledVal(b ActiveBuff, mp int32) (float64, bool) {
	if b.FixValType == 19 && (b.TemplateID == 8190101 || b.TemplateID == 8190102 || b.TemplateID == 8190103) {
		frac := float64(mp) / 200.0
		if frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		return b.FixParam * frac, true
	}
	return 0, false
}

func buffEffectiveVal(b ActiveBuff, nowMS int64) float64 {
	val := b.EffectValA + b.StackAdd*float64(max(0, int(b.Stacks)-1))
	if b.TimeEffectValA != 0 && b.CoolTime > 0 && nowMS > b.StartedAt {
		steps := (nowMS - b.StartedAt) / int64(b.CoolTime)
		changed := val + b.TimeEffectValA*float64(steps)
		if val > 0 {
			if changed < 0 {
				changed = 0
			}
		} else if val < 0 {
			if changed > 0 {
				changed = 0
			}
		}
		val = changed
	}
	return val
}

// AttrBonusLocked sums percentage (and non-flat) EffectType 201 modifiers matching any of params.
func AttrBonusLocked(s *MemberState, nowMS int64, params ...int32) float64 {
	if s == nil {
		return 0
	}
	var total float64
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType != BuffEffectAttrMod {
			continue
		}
		matched := false
		hasEnergyParam := false
		hasArmorPenParam := false
		for _, p := range params {
			if p == AttrEnergyAtk {
				hasEnergyParam = true
			}
			if p == AttrArmorPenPct {
				hasArmorPenParam = true
			}
			if b.TypeParam == p {
				matched = true
			}
		}
		if b.TemplateID == 305201 && hasArmorPenParam {
			total += 0.25
		}
		if b.TemplateID == 383102 && matched {
			total += 0.05 * float64(s.MP/10)
		}
		if (b.TemplateID == 308102 || b.TemplateID == 379105 || b.TemplateID == 379106) && matched && s.MaxHP > 0 {
			missingFrac := 1.0 - float64(s.HP)/float64(s.MaxHP)
			if missingFrac > 0 {
				if missingFrac > 1 {
					missingFrac = 1
				}
				total += 0.5 * missingFrac
			}
		}
		if (b.TemplateID == 314101 || b.TemplateID == 384101) && matched && s.MaxHP > 0 {
			missingFrac := 1.0 - float64(s.HP)/float64(s.MaxHP)
			if missingFrac > 0 {
				if missingFrac > 1 {
					missingFrac = 1
				}
				total += -0.6 * missingFrac
			}
		}
		// Python LacLongQuanActions.attr_bonus: 387313 boosts physical attack only, not energy attack.
		if b.TemplateID == 387313 && hasEnergyParam {
			continue
		}
		// Python crystal_combat.vamp / HadesActions.attr_bonus:
		// 367402 lifesteal is passed explicitly on Hades melee basic AreaHitEvent (no double-dip).
		// 367603 attack speed bonus applies in melee form (367401) only.
		if b.TemplateID == 367402 && b.TypeParam == AttrLifesteal {
			continue
		}
		if b.TemplateID == 391103 || b.TemplateID == 391104 || b.TemplateID == 391105 {
			continue
		}
		if b.TemplateID == 367603 && b.TypeParam == AttrAttackSpeed && !hasActiveBuffTemplateLocked(s, 367401, nowMS) {
			continue
		}
		if !matched {
			continue
		}
		if b.ValType == 1 || b.ValType == 3 {
			continue // flat and custom loan values handled separately
		}
		if v, ok := optimusRageScaledVal(b, s.MP); ok {
			total += v
			continue
		}
		total += buffEffectiveVal(b, nowMS)
	}
	if s.TankID == 10000115 && s.MaxHP > 0 {
		for _, p := range params {
			if p == AttrAttackSpeed || p == AttrMoveSpeed {
				missing := 1.0 - float64(s.HP)/float64(s.MaxHP)
				if missing > 0 {
					total += missing
				}
				break
			}
		}
	}
	return total
}

// AttrFlatBonusLocked sums flat (ValType == 1) EffectType 201 modifiers matching any of params.
func AttrFlatBonusLocked(s *MemberState, nowMS int64, params ...int32) float64 {
	if s == nil || s.ActiveBuffs == nil {
		return 0
	}
	var total float64
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType != BuffEffectAttrMod || b.ValType != 1 {
			continue
		}
		matched := false
		hasEnergyParam := false
		hasArmorPenParam := false
		for _, p := range params {
			if p == AttrEnergyAtk {
				hasEnergyParam = true
			}
			if p == AttrArmorPenPct {
				hasArmorPenParam = true
			}
			if b.TypeParam == p {
				matched = true
			}
		}
		if b.TemplateID == 305201 && hasArmorPenParam {
			total += 0.25
		}
		if b.TemplateID == 383102 && matched {
			total += 0.05 * float64(s.MP/10)
		}
		if (b.TemplateID == 308102 || b.TemplateID == 379105 || b.TemplateID == 379106) && matched && s.MaxHP > 0 {
			missingFrac := 1.0 - float64(s.HP)/float64(s.MaxHP)
			if missingFrac > 0 {
				if missingFrac > 1 {
					missingFrac = 1
				}
				total += 0.5 * missingFrac
			}
		}
		if (b.TemplateID == 314101 || b.TemplateID == 384101) && matched && s.MaxHP > 0 {
			missingFrac := 1.0 - float64(s.HP)/float64(s.MaxHP)
			if missingFrac > 0 {
				if missingFrac > 1 {
					missingFrac = 1
				}
				total += -0.6 * missingFrac
			}
		}
		// Python LacLongQuanActions.attr_bonus: 387313 boosts physical attack only, not energy attack.
		if b.TemplateID == 387313 && hasEnergyParam {
			continue
		}
		// Python crystal_combat.vamp / HadesActions.attr_bonus:
		// 367402 lifesteal is passed explicitly on Hades melee basic AreaHitEvent (no double-dip).
		// 367603 attack speed bonus applies in melee form (367401) only.
		if b.TemplateID == 367402 && b.TypeParam == AttrLifesteal {
			continue
		}
		if b.TemplateID == 391103 || b.TemplateID == 391104 || b.TemplateID == 391105 {
			continue
		}
		if b.TemplateID == 367603 && b.TypeParam == AttrAttackSpeed && !hasActiveBuffTemplateLocked(s, 367401, nowMS) {
			continue
		}
		if !matched {
			continue
		}
		total += buffEffectiveVal(b, nowMS)
	}
	return total
}

// GetMemberHP returns the live HP of charID in BattleState under bs.mu lock (0 if missing).
func (bs *BattleState) GetMemberHP(charID uint32) int32 {
	if bs == nil {
		return 0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s := bs.States[charID]; s != nil {
		return s.HP
	}
	return 0
}

// GetMemberMaxHP returns the live MaxHP of charID in BattleState (0 if missing).
func (bs *BattleState) GetMemberMaxHP(charID uint32) int32 {
	if bs == nil {
		return 0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s := bs.States[charID]; s != nil {
		return s.MaxHP
	}
	return 0
}

// HasHardControl returns true if charID currently has an active Stun (30), Silence (31),
// full BanSkills (35), or non-self-partial BanActions (66) buff.
// Self-applied partial locks (e.g. Zoro 351402 EffectValB=4 or Mikasa 352407 EffectValB=8)
// are excluded so they do not interrupt the caster's own active channel.
func (bs *BattleState) HasHardControl(charID uint32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		switch b.EffectType {
		case BuffEffectStun, BuffEffectCharm, BuffEffectTaunt:
			return true
		case BuffEffectSilence:
			if b.Aspect == -1 && b.CasterID != charID {
				return true
			}
		case BuffEffectBanSkills, BuffEffectBanActions:
			slotMask := int32(b.EffectValB)
			if slotMask == 0 {
				slotMask = int32(b.EffectValA)
			}
			if slotMask == 0 || b.CasterID != charID {
				return true
			}
		}
	}
	return false
}

func clearWolfTauntDebuffsLocked(memberID uint32, state *MemberState, result *TickResult) {
	if state == nil || state.ActiveBuffs == nil {
		return
	}
	state.TauntNextStepAt = 0
	for _, tid := range []uint32{314303, 314304, 314305} {
		if bv, ok := state.ActiveBuffs[tid]; ok {
			delete(state.ActiveBuffs, tid)
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: tid, InstID: bv.InstID})
		}
	}
	for id, ab := range state.ActiveBuffs {
		if ab.EffectType == BuffEffectTaunt {
			delete(state.ActiveBuffs, id)
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: ab.TemplateID, InstID: ab.InstID})
		}
	}
}

// AttackerDamageReductionsLocked collects outgoing damage reduction fractions on attacker
// targeting targetID (e.g. BuffTemplate 351113 EffectType=1 EffectValA=-0.25 scoped to CasterID==targetID).
func AttackerDamageReductionsLocked(attacker *MemberState, targetID uint32, nowMS int64) []float64 {
	if attacker == nil || attacker.ActiveBuffs == nil || targetID == 0 {
		return nil
	}
	var out []float64
	for _, b := range attacker.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.TemplateID >= 343111 && b.TemplateID <= 343120 && b.CasterID == targetID {
			out = append(out, 0.20)
		}
		if b.EffectType == 1 && b.CasterID == targetID {
			v := buffEffectiveVal(b, nowMS)
			if v < 0 {
				r := -v
				if r > 1 {
					r = 1
				}
				out = append(out, r)
			}
		}
	}
	return out
}

// HasBuffFromCaster returns true if charID currently has an active buff templateID placed by casterID.
func (bs *BattleState) HasBuffFromCaster(charID uint32, templateID uint32, casterID uint32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil || s.ActiveBuffs == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.TemplateID == templateID && (casterID == 0 || b.CasterID == casterID) && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
			return true
		}
	}
	return false
}

// CalcMoveSpeedLocked computes current move speed after roots, speed buffs, and strongest slow.
func effectiveMaxBuffStacks(templateID uint32, tpl BuffTemplateData, hasTpl bool) uint8 {
	if templateID == 327113 || templateID == 427113 {
		return 6 // Python battle_runtime.py#L942 & garage 327401: -25% + 5*(-5%) = max -50%
	}
	maxStacks := uint8(1)
	if hasTpl && tpl.StackCount > 1 {
		if tpl.StackCount > 255 {
			maxStacks = 255
		} else {
			maxStacks = uint8(tpl.StackCount)
		}
	}
	return maxStacks
}

func resolveBuffStacksLocked(existing *ActiveBuff, templateID uint32, reqStacks uint8, tpl BuffTemplateData, hasTpl bool, nowMS int64) (stacks, maxStacks uint8) {
	maxStacks = effectiveMaxBuffStacks(templateID, tpl, hasTpl)
	stacks = reqStacks
	if stacks == 0 {
		if existing != nil && (existing.ExpiresAt == 0 || nowMS < existing.ExpiresAt) {
			if existing.Stacks < maxStacks {
				stacks = existing.Stacks + 1
			} else {
				stacks = maxStacks
			}
		} else {
			stacks = 1
		}
	} else if stacks > maxStacks {
		stacks = maxStacks
	}
	return stacks, maxStacks
}

func calcMoveSpeedScaleFromBuffs(buffs map[uint32]ActiveBuff, mp int32, useMP bool, nowMS int64) (mult, flat float64) {
	var bonusSum, strongestSlow float64
	for _, b := range buffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType != BuffEffectAttrMod || b.TypeParam != AttrMoveSpeed {
			continue
		}
		if b.TemplateID == 391105 {
			continue
		}
		val := buffEffectiveVal(b, nowMS)
		if useMP {
			if v, ok := optimusRageScaledVal(b, mp); ok {
				val = v
			}
		}
		if b.ValType == 1 {
			flat += val
			continue
		}
		if val < 0 {
			if val < strongestSlow {
				strongestSlow = val
			}
		} else {
			bonusSum += val
		}
	}
	return 1.0 + bonusSum + strongestSlow, flat
}

// CalcNPCMotionStateLocked evaluates movement lock, attack lock, and speed scale on a MapNPC from ActiveBuffs.
func CalcNPCMotionStateLocked(npc *MapNPC, nowMS int64) (moveBlocked, attackBlocked bool, speedScale float64) {
	if npc == nil || len(npc.ActiveBuffs) == 0 {
		return false, false, 1.0
	}
	for _, b := range npc.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		switch b.EffectType {
		case BuffEffectStun, BuffEffectCharm:
			moveBlocked = true
			attackBlocked = true
		case BuffEffectRoot:
			moveBlocked = true
		case BuffEffectBanActions:
			if b.EffectValB == 0 || (b.EffectValB&1) != 0 {
				attackBlocked = true
			}
			if b.EffectValB == 0 {
				moveBlocked = true
			}
		}
		if b.TemplateID == 329304 || b.TemplateID == 354404 || b.TemplateID == 367303 || b.TemplateID == 357402 {
			moveBlocked = true
			attackBlocked = true
		}
	}
	if moveBlocked {
		return true, attackBlocked, 0
	}
	mult, _ := calcMoveSpeedScaleFromBuffs(npc.ActiveBuffs, 0, false, nowMS)
	if mult < 0.1 {
		mult = 0.1
	}
	return false, attackBlocked, mult
}

func CalcMoveSpeedLocked(s *MemberState, baseSpeed int32, nowMS int64) int32 {
	if s == nil || baseSpeed <= 0 {
		return baseSpeed
	}
	if hasActiveEffectLocked(s, BuffEffectStun, nowMS) || hasActiveEffectLocked(s, BuffEffectRoot, nowMS) || hasActiveBuffTemplateLocked(s, 329304, nowMS) || isDraculaRitualActiveLocked(s, nowMS) {
		return 0
	}
	mult, flat := calcMoveSpeedScaleFromBuffs(s.ActiveBuffs, s.MP, true, nowMS)
	if s.TankID == 10000115 && s.MaxHP > 0 && s.HP < s.MaxHP {
		mult += 1.0 - float64(s.HP)/float64(s.MaxHP)
	}
	if mult < 0 {
		mult = 0
	}
	spd := math.Round(float64(baseSpeed)*mult + flat)
	if spd < 0 {
		return 0
	}
	return int32(spd)
}

// CalcFireIntervalLocked computes current basic-attack interval (ms) after attack-speed buffs/debuffs.
func CalcFireIntervalLocked(s *MemberState, baseInterval int32, nowMS int64) int32 {
	if baseInterval <= 0 {
		baseInterval = 500
	}
	if s == nil {
		return baseInterval
	}
	bonus := AttrBonusLocked(s, nowMS, AttrAttackSpeed)
	mult := 1.0 + bonus
	if mult < 0.01 {
		mult = 0.01
	}
	iv := int32(math.Round(float64(baseInterval) / mult))
	if iv < 1 {
		iv = 1
	}
	return iv
}

// GetBulletSpeedScale returns the bullet speed multiplier from active buffs (TypeParam 23/37, clamped >= 0.1).
func (bs *BattleState) GetBulletSpeedScale(charID uint32, nowMS int64) float64 {
	if bs == nil {
		return 1.0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return 1.0
	}
	scale := 1.0 + AttrBonusLocked(s, nowMS, 23, 37)
	if scale < 0.1 {
		scale = 0.1
	}
	return scale
}

// SongokuMissingHPDR returns Songoku passive damage reduction at 80%/60%/40%/20% remaining HP.
func SongokuMissingHPDR(hp, maxHP int32) float64 {
	if maxHP <= 0 {
		return 0
	}
	pct := float64(hp) / float64(maxHP)
	switch {
	case pct <= 0.20:
		return 0.20
	case pct <= 0.40:
		return 0.15
	case pct <= 0.60:
		return 0.10
	case pct <= 0.80:
		return 0.05
	default:
		return 0
	}
}

// DamageModifiersLocked collects multiplicative damage reductions and additive incoming damage bonuses from active buffs.
func DamageModifiersLocked(target *MemberState, isBasic bool, nowMS int64) (reductions []float64, incomingBonus float64) {
	if target == nil {
		return nil, 0
	}
	if target.TankID == 10000042 && target.MaxHP > 0 {
		if r := SongokuMissingHPDR(target.HP, target.MaxHP); r > 0 {
			reductions = append(reductions, r)
		}
	}
	if target.ActiveBuffs == nil {
		return reductions, 0
	}
	for _, b := range target.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		switch b.EffectType {
		case BuffEffectDmgReduce:
			r := buffEffectiveVal(b, nowMS)
			if v, ok := optimusRageScaledVal(b, target.MP); ok {
				r = v
			}
			if r > 0 && r <= 1 {
				reductions = append(reductions, r)
			} else if r < 0 {
				incomingBonus += -r
			}
		case BuffEffectAttrMod:
			if b.TypeParam == AttrDmgTaken || (b.TypeParam == AttrSkillDmgTaken && !isBasic) || (b.TypeParam == AttrBasicDmgTaken && isBasic) {
				// Negative EffectValA (e.g. -0.5) means 50% reduced damage taken.
				v := buffEffectiveVal(b, nowMS)
				if (b.TemplateID == 314101 || b.TemplateID == 384101) && target.MaxHP > 0 {
					missingFrac := 1.0 - float64(target.HP)/float64(target.MaxHP)
					if missingFrac > 0 {
						if missingFrac > 1 {
							missingFrac = 1
						}
						v += -0.6 * missingFrac
					}
				}
				if v < 0 {
					r := -v
					if r > 1 {
						r = 1
					}
					reductions = append(reductions, r)
				} else if v > 0 {
					incomingBonus += v
				}
			}
		case BuffEffectIncomingAmp:
			// Assassin 322322/322406/322407 are caster-and-skill-scoped amps handled directly in AssassinBehavior/MarkBonusMult.
			if b.TemplateID == 322322 || b.TemplateID == 322406 || b.TemplateID == 322407 {
				continue
			}
			v := buffEffectiveVal(b, nowMS)
			if v > 0 {
				incomingBonus += v
			}
		}
	}
	return reductions, incomingBonus
}

// tickBuffs expires timed-out buffs, ticks periodic DoT/HoT buffs, and detects speed/fire-interval changes.
func (bs *BattleState) tickBuffs(now int64, result *TickResult) {
	for memberID, state := range bs.States {
		if state.ActiveBuffs != nil {
			for id, b := range state.ActiveBuffs {
				if b.ExpiresAt > 0 && now >= b.ExpiresAt {
					if state.Alive && (b.EffectType == BuffEffectPeriodic || b.EffectType == 40 || (b.EffectType == 60 && ((b.TemplateID >= 305100 && b.TemplateID <= 305102) || (b.TemplateID >= 343111 && b.TemplateID <= 343120) || isPhoenixBurnBuff(b.TemplateID) || isDraculaDotBuff(b.TemplateID)))) && b.CoolTime > 0 && b.NextTickAt > 0 && now >= b.NextTickAt && b.NextTickAt <= b.ExpiresAt {
						bs.applyPeriodicBuffTickLocked(memberID, state, b, now, result)
					}
					if state.Alive && b.EffectType == BuffEffectMPRecover && b.CoolTime > 0 && b.NextTickAt > 0 && now >= b.NextTickAt && b.NextTickAt <= b.ExpiresAt {
						delta := int32(math.Round(buffEffectiveVal(b, now)))
						if delta != 0 && state.MaxMP > 0 {
							before := state.MP
							state.MP += delta
							if state.MP < 0 {
								state.MP = 0
							} else if state.MP > state.MaxMP {
								state.MP = state.MaxMP
							}
							if state.MP != before {
								result.MpChanges = append(result.MpChanges, MpChangeEvent{ObjID: memberID, MP: state.MP})
							}
						}
					}
					delete(state.ActiveBuffs, id)
					result.Buffs = append(result.Buffs, BuffEvent{
						Remove:   true,
						TargetID: memberID,
						InstID:   b.InstID,
					})
					if len(state.ShieldBuckets) > 0 {
						prevNamed := sumShieldBuckets(state.ShieldBuckets)
						unnamed := state.Shield - prevNamed
						if unnamed < 0 {
							unnamed = 0
						}
						kept := state.ShieldBuckets[:0]
						removedBucket := false
						for _, sb := range state.ShieldBuckets {
							if sb.TemplateID == b.TemplateID {
								removedBucket = true
								continue
							}
							kept = append(kept, sb)
						}
						if removedBucket {
							state.ShieldBuckets = kept
							state.Shield = unnamed + sumShieldBuckets(kept)
							result.ShieldChanges = append(result.ShieldChanges, ShieldChangeEvent{ObjID: memberID, Shield: state.Shield})
						}
					}
					if b.TemplateID == 387313 {
						for vis := uint32(387351); vis <= 387354; vis++ {
							if bv, ok := state.ActiveBuffs[vis]; ok {
								delete(state.ActiveBuffs, vis)
								result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: vis, InstID: bv.InstID})
							}
						}
					}
					if b.EffectType == BuffEffectTaunt {
						clearWolfTauntDebuffsLocked(memberID, state, result)
					}
					if b.TemplateID == 371121 {
						if b22, ok := state.ActiveBuffs[371122]; ok {
							delete(state.ActiveBuffs, 371122)
							result.Buffs = append(result.Buffs, BuffEvent{
								Remove:     true,
								TargetID:   memberID,
								TemplateID: 371122,
								InstID:     b22.InstID,
							})
						}
					} else if b.TemplateID == 391113 && state.Alive {
						net := state.LedgerHealing - state.LedgerDamage
						credit := state.LedgerSource
						state.LedgerHealing = 0
						state.LedgerDamage = 0
						state.LedgerSource = 0
						if net != 0 && !hasActiveBuffTemplateLocked(state, 329304, now) {
							hpBefore := state.HP
							newHP := hpBefore + net
							if newHP > state.MaxHP {
								newHP = state.MaxHP
							}
							if newHP < 0 {
								newHP = 0
							}
							state.HP = newHP
							delta := newHP - hpBefore
							if delta != 0 {
								result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: newHP})
								result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: credit})
							}
							if newHP <= 0 {
								if checkDeathRescueExLocked(state, memberID, hpBefore, now, result) {
									result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
										TargetID:   memberID,
										AttackerID: credit,
										Damage:     -delta,
										School:     "true",
										IsSkill:    true,
										Rescued:    true,
									})
								} else {
									bs.handlePlayerKillDeathLocked(memberID, credit, 391113, 0, 0, now, false, result)
								}
							}
						}
					} else if b.TemplateID == 371111 && state.Alive {
						if rem := (b.ExpiresAt + 28500) - now; rem > 0 {
							if applied, dur, stacks := bs.applyBuffLocked(BuffEvent{TargetID: memberID, CasterID: memberID, TemplateID: 371114, InstID: 371114, Stacks: 1, DurationMS: uint32(rem)}, memberID, now); applied {
								result.Buffs = append(result.Buffs, BuffEvent{
									TargetID:   memberID,
									CasterID:   memberID,
									TemplateID: 371114,
									InstID:     371114,
									Stacks:     stacks,
									DurationMS: dur,
								})
							}
						}
					}
					continue
				}
				// Periodic DoT / HoT (EffectType == 27, 40, Dark Knight 305100..305102, Scorpion poison 343111..343120, Phoenix burn 334111, or Dracula bleed 332111)
				if state.Alive && (b.EffectType == BuffEffectPeriodic || b.EffectType == 40 || (b.EffectType == 60 && ((b.TemplateID >= 305100 && b.TemplateID <= 305102) || (b.TemplateID >= 343111 && b.TemplateID <= 343120) || isPhoenixBurnBuff(b.TemplateID) || isDraculaDotBuff(b.TemplateID)))) && b.CoolTime > 0 && b.NextTickAt > 0 && now >= b.NextTickAt {
					b.NextTickAt += int64(b.CoolTime)
					state.ActiveBuffs[id] = b
					bs.applyPeriodicBuffTickLocked(memberID, state, b, now, result)
				}
				// Periodic MP recovery (EffectType == 82)
				if state.Alive && b.EffectType == BuffEffectMPRecover && b.CoolTime > 0 && b.NextTickAt > 0 && now >= b.NextTickAt {
					b.NextTickAt += int64(b.CoolTime)
					state.ActiveBuffs[id] = b
					delta := int32(math.Round(buffEffectiveVal(b, now)))
					if delta != 0 && state.MaxMP > 0 {
						before := state.MP
						state.MP += delta
						if state.MP < 0 {
							state.MP = 0
						} else if state.MP > state.MaxMP {
							state.MP = state.MaxMP
						}
						if state.MP != before {
							result.MpChanges = append(result.MpChanges, MpChangeEvent{ObjID: memberID, MP: state.MP})
						}
					}
				}
			}
		}

		if state.Alive {
			// Passive MP regeneration
			if state.MPRecover > 0 && state.MPRecInterv > 0 && state.MaxMP > 0 && now >= state.NextMPRegenAt {
				if state.NextMPRegenAt == 0 {
					state.NextMPRegenAt = now + int64(state.MPRecInterv)
				} else {
					state.NextMPRegenAt += int64(state.MPRecInterv)
					if state.MP < state.MaxMP && !hasActiveBuffTemplateLocked(state, 329304, now) {
						state.MP += state.MPRecover
						if state.MP > state.MaxMP {
							state.MP = state.MaxMP
						}
						result.MpChanges = append(result.MpChanges, MpChangeEvent{ObjID: memberID, MP: state.MP})
					}
				}
			}
			cfg := GetTankConfig(state.TankID)
			if cfg != nil {
				baseSpeed := int32(cfg.MoveSpeed)
				if baseSpeed <= 0 {
					baseSpeed = 160
				}
				curSpeed := CalcMoveSpeedLocked(state, baseSpeed, now)
				if curSpeed != state.LastSyncSpeed {
					state.LastSyncSpeed = curSpeed
					result.AttrChanges = append(result.AttrChanges, AttrChangeEvent{
						CharID:     memberID,
						UpdateType: 1,
						Value:      curSpeed,
					})
				}

				baseFire := int32(cfg.FireRateMS)
				if baseFire <= 0 {
					baseFire = 500
				}
				curFire := CalcFireIntervalLocked(state, baseFire, now)
				if curFire != state.LastSyncFireMS {
					state.LastSyncFireMS = curFire
					result.AttrChanges = append(result.AttrChanges, AttrChangeEvent{
						CharID:     memberID,
						UpdateType: 4,
						Value:      curFire,
					})
				}
			}
			if ac, hc := syncDynamicMaxHPLocked(memberID, state, now); ac != nil {
				result.AttrChanges = append(result.AttrChanges, *ac)
				if hc != nil {
					result.HpChanges = append(result.HpChanges, *hc)
				}
			}
		}
	}
}

func isDynamicMaxHPBuff(templateID uint32) bool {
	return templateID == 356312 || templateID == 356324 ||
		templateID == 485312 || templateID == 485324 ||
		templateID == 486312 || templateID == 486324
}

func syncDynamicMaxHPLocked(memberID uint32, s *MemberState, nowMS int64) (*AttrChangeEvent, *HpChangeEvent) {
	if s == nil {
		return nil, nil
	}
	if s.BaseMaxHP <= 0 {
		if s.MaxHP > 0 {
			s.BaseMaxHP = s.MaxHP
		} else {
			return nil, nil
		}
	}
	if s.LastSyncMaxHP <= 0 {
		s.LastSyncMaxHP = s.MaxHP
	}
	var pct float64
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType == BuffEffectAttrMod && b.TypeParam == AttrAllMaxHP && isDynamicMaxHPBuff(b.TemplateID) {
			pct += buffEffectiveVal(b, nowMS)
		}
	}
	newMax := int32(math.Round(float64(s.BaseMaxHP) * (1.0 + pct)))
	if newMax < 1 {
		newMax = 1
	}
	if newMax == s.MaxHP && newMax == s.LastSyncMaxHP {
		return nil, nil
	}
	oldMax := s.MaxHP
	oldHP := s.HP
	s.MaxHP = newMax
	s.LastSyncMaxHP = newMax
	if s.Alive {
		if newMax > oldMax {
			s.HP += newMax - oldMax
		}
		if s.HP > newMax {
			s.HP = newMax
		}
	} else if s.HP > newMax {
		s.HP = newMax
	}
	ac := &AttrChangeEvent{CharID: memberID, UpdateType: 3, Value: newMax}
	var hc *HpChangeEvent
	if s.HP != oldHP {
		hc = &HpChangeEvent{ObjID: memberID, HP: s.HP}
	}
	return ac, hc
}

// SyncMemberMaxHP recalculates dynamic MaxHP (e.g. Na Tra 356312/356324) and returns changes if modified.
func (bs *BattleState) SyncMemberMaxHP(charID uint32, nowMS int64) (newMaxHP, newHP int32, hpChanged, maxChanged bool) {
	if bs == nil {
		return 0, 0, false, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return 0, 0, false, false
	}
	ac, hc := syncDynamicMaxHPLocked(charID, s, nowMS)
	if ac != nil {
		return ac.Value, s.HP, hc != nil, true
	}
	return s.MaxHP, s.HP, false, false
}

// BuffVersion returns the mutation counter for templateID on targetID (0 if never modified).
func (bs *BattleState) BuffVersion(targetID, templateID uint32) uint64 {
	if bs == nil {
		return 0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[targetID]
	if s == nil || s.BuffVersions == nil {
		return 0
	}
	return s.BuffVersions[templateID]
}

// IsHarmfulControlBuff returns true when ev applies a harmful enemy control effect onto a living actor.
func (bs *BattleState) IsHarmfulControlBuff(casterID uint32, ev BuffEvent) bool {
	if bs == nil || ev.Remove || ev.TargetID == 0 || (casterID != 0 && casterID == ev.TargetID) {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	target := bs.States[ev.TargetID]
	if target == nil || !target.Alive {
		return false
	}
	tpl, hasTpl := GetBuffTemplate(ev.TemplateID)
	if !hasTpl {
		return false
	}
	var casterCamp uint8
	if caster := bs.States[casterID]; caster != nil {
		casterCamp = caster.Camp
	} else if npc := bs.NPCs[casterID]; npc != nil {
		casterCamp = npc.Camp
	}
	harmful := (casterCamp != 0 && casterCamp != target.Camp) || (tpl.Aspect == -1)
	if !harmful {
		return false
	}
	switch tpl.EffectType {
	case BuffEffectStun, BuffEffectRoot, BuffEffectCharm, BuffEffectTaunt, 56:
		return true
	case BuffEffectSilence:
		return tpl.Aspect == -1
	case BuffEffectBanSkills, BuffEffectBanActions:
		return tpl.EffectValB == 0 || (int32(tpl.EffectValB)&12) != 0
	default:
		return ev.TemplateID == 357402 || ev.TemplateID == 487402 || ev.TemplateID == 488402
	}
}

func isPhoenixBurnBuff(tplID uint32) bool {
	return tplID == 334111 || tplID == 627111 || tplID == 628111
}

func isSupermanBurnBuff(tplID uint32) bool {
	return tplID == 328402
}

func isDraculaDotBuff(tplID uint32) bool {
	return tplID == 332111 || tplID == 469111
}

func isDraculaLinkOrLoanBuff(tplID uint32) bool {
	return tplID == 332401 || tplID == 332402 || (tplID >= 332413 && tplID <= 332416) ||
		tplID == 469401 || tplID == 469402 || (tplID >= 469413 && tplID <= 469416)
}

func (bs *BattleState) cleanseDraculaPeerLinksLocked(cleansedID uint32, peerIDs map[uint32]bool) []BuffEvent {
	var removed []BuffEvent
	for pid, ps := range bs.States {
		if ps == nil || ps.ActiveBuffs == nil || pid == cleansedID {
			continue
		}
		for id, b := range ps.ActiveBuffs {
			if !isDraculaLinkOrLoanBuff(b.TemplateID) {
				continue
			}
			if b.CasterID == cleansedID || (peerIDs != nil && peerIDs[pid] && b.CasterID == pid) {
				delete(ps.ActiveBuffs, id)
				if ps.BuffVersions == nil {
					ps.BuffVersions = make(map[uint32]uint64)
				}
				ps.BuffVersions[b.TemplateID]++
				removed = append(removed, BuffEvent{
					Remove:   true,
					TargetID: pid,
					InstID:   b.InstID,
				})
			}
		}
	}
	return removed
}

func isDraculaRitualLockBuff(tplID uint32) bool {
	return tplID == 332311 || tplID == 332313 || tplID == 469311 || tplID == 469313
}

func isDraculaRitualActiveLocked(s *MemberState, nowMS int64) bool {
	if s == nil || s.ActiveBuffs == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if isDraculaRitualLockBuff(b.TemplateID) {
			return true
		}
	}
	return false
}

// AttrLoanFlatBonusLocked sums runtime flat stat loans (CustomFlatBonus on ValType == 3 buffs such as Dracula R 332413..332416).
func AttrLoanFlatBonusLocked(s *MemberState, nowMS int64, param int32) float64 {
	if s == nil || s.ActiveBuffs == nil {
		return 0
	}
	var total float64
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.HasCustomFlatBonus && b.EffectType == BuffEffectAttrMod && b.TypeParam == param {
			total += b.CustomFlatBonus
		}
	}
	return total
}

func (bs *BattleState) applyPeriodicBuffTickLocked(memberID uint32, state *MemberState, b ActiveBuff, now int64, result *TickResult) {
	if b.TemplateID >= 343111 && b.TemplateID <= 343120 {
		bs.applyScorpionPoisonTickLocked(memberID, state, b, now, result)
		return
	}
	if isDraculaDotBuff(b.TemplateID) {
		val := float64(state.MaxHP) * 0.01
		dmg := int32(math.Round(val))
		if dmg <= 0 {
			return
		}
		var immune bool
		dmg, immune = applyDefenseModifiersEx(bs.States[b.CasterID], state, dmg, now, "true", false)
		if immune || dmg <= 0 {
			return
		}
		bs.applyResolvedDoTDamageLocked(memberID, state, b, dmg, "true", now, result)
		return
	}
	if isPhoenixBurnBuff(b.TemplateID) {
		val := float64(state.MaxHP) * 0.03
		if val <= 0 {
			return
		}
		var pierce, targetArmor, penetrationPct float64
		caster := bs.States[b.CasterID]
		if caster != nil {
			if ccfg := caster.tankConfig(); ccfg != nil {
				pierce = ccfg.Combat.EnergyPen
			}
			pierce = (pierce+float64(caster.BonusEnergyPierce))*(1+AttrBonusLocked(caster, now, AttrAllPierce, AttrEnergyPierce)) + AttrFlatBonusLocked(caster, now, AttrAllPierce, AttrEnergyPierce)
			penetrationPct = math.Max(0, math.Min(1, AttrBonusLocked(caster, now, AttrArmorPenPct)))
		}
		if tcfg := state.tankConfig(); tcfg != nil {
			targetArmor = tcfg.Combat.EnergyDef
		}
		defBonusPct := state.BonusPctArmor + AttrBonusLocked(state, now, AttrAllArmor, AttrEnergyArmor)
		defBonusFlat := float64(state.BonusEnergyArmor) + AttrFlatBonusLocked(state, now, AttrAllArmor, AttrEnergyArmor)
		reductions, incomingBonus := DamageModifiersLocked(state, false, now)
		if caster != nil {
			if atkRed := AttackerDamageReductionsLocked(caster, memberID, now); len(atkRed) > 0 {
				reductions = append(reductions, atkRed...)
			}
		}
		dmg := int32(math.Round(CalculateDamage(DamageParams{
			Raw:            val,
			School:         "energy",
			Pierce:         pierce,
			PenetrationPct: penetrationPct,
			TargetArmor:    targetArmor,
			DefBonusPct:    defBonusPct,
			DefBonusFlat:   defBonusFlat,
			Reductions:     reductions,
			IncomingBonus:  incomingBonus,
		})))
		var immune bool
		dmg, immune = applyDefenseModifiersEx(caster, state, dmg, now, "energy", false)
		if immune || dmg <= 0 {
			return
		}
		bs.applyResolvedDoTDamageLocked(memberID, state, b, dmg, "energy", now, result)
		return
	}
	if isSupermanBurnBuff(b.TemplateID) {
		caster := bs.States[b.CasterID]
		effAtk := b.CasterPower
		var pierce, targetArmor, penetrationPct, armorReduction float64
		if caster != nil {
			effAtk = bs.getEffectivePhysAttackLocked(b.CasterID, now)
			if ccfg := caster.tankConfig(); ccfg != nil {
				pierce = ccfg.Combat.Pierce
			}
			pierce = (pierce+float64(caster.BonusPierce))*(1+AttrBonusLocked(caster, now, AttrAllPierce, AttrPhysPierce)) + AttrFlatBonusLocked(caster, now, AttrAllPierce, AttrPhysPierce)
			penetrationPct = math.Max(0, math.Min(1, AttrBonusLocked(caster, now, AttrArmorPenPct)))
			armorReduction = math.Max(0, math.Min(1, AttrBonusLocked(caster, now, AttrPhysArmorIgnorePct)))
		}
		val := effAtk * 0.15
		if val <= 0 {
			return
		}
		if tcfg := state.tankConfig(); tcfg != nil {
			targetArmor = tcfg.Combat.Armor
		}
		defBonusPct := state.BonusPctArmor + AttrBonusLocked(state, now, AttrAllArmor, AttrPhysArmor)
		defBonusFlat := float64(state.BonusArmor) + AttrFlatBonusLocked(state, now, AttrAllArmor, AttrPhysArmor) + AttrLoanFlatBonusLocked(state, now, AttrAllArmor)
		reductions, incomingBonus := DamageModifiersLocked(state, false, now)
		if caster != nil {
			if atkRed := AttackerDamageReductionsLocked(caster, memberID, now); len(atkRed) > 0 {
				reductions = append(reductions, atkRed...)
			}
		}
		dmg := int32(math.Round(CalculateDamage(DamageParams{
			Raw:            val,
			School:         "physical",
			Pierce:         pierce,
			PenetrationPct: penetrationPct,
			ArmorReduction: armorReduction,
			TargetArmor:    targetArmor,
			DefBonusPct:    defBonusPct,
			DefBonusFlat:   defBonusFlat,
			Reductions:     reductions,
			IncomingBonus:  incomingBonus,
		})))
		var immune bool
		dmg, immune = applyDefenseModifiersEx(caster, state, dmg, now, "physical", false)
		if immune || dmg <= 0 {
			return
		}
		bs.applyResolvedDoTDamageLocked(memberID, state, b, dmg, "physical", now, result)
		return
	}
	val := buffEffectiveVal(b, now)
	if b.TemplateID >= 305100 && b.TemplateID <= 305102 {
		tier := int(b.TemplateID - 305099)
		val = -float64(state.MaxHP) * 0.01 * float64(tier)
	} else if b.FixParam != 0 {
		switch b.FixValType {
		case 2: // % of target MaxHP
			val += float64(state.MaxHP) * b.FixParam
		case 1, 11: // % of caster ATK
			if caster, ok := bs.States[b.CasterID]; ok {
				if cfg := GetTankConfig(caster.TankID); cfg != nil {
					atk := cfg.Combat.Attack
					if cfg.Combat.EnergyAtk > atk {
						atk = cfg.Combat.EnergyAtk
					}
					val += atk * b.FixParam
				}
			}
		}
	}
	if b.EffectType == 40 && b.Aspect == -1 && val > 0 {
		val = -val
	}
	if val == 0 {
		return
	}
	if val > 0 {
		// HoT heal — apply wound reductions from active DoTs
		healMod := 1.0 + AttrBonusLocked(state, now, AttrHealMod)
		if healMod < 0 {
			healMod = 0
		}
		wounds := WoundReductionsLocked(state, now)
		healAmt := int32(CalculateHeal(HealParams{
			Raw:             val,
			IncomingBonus:   healMod - 1.0,
			WoundReductions: wounds,
		}))
		if healAmt <= 0 {
			return
		}
		if hasActiveBuffTemplateLocked(state, 344104, now) || hasActiveBuffTemplateLocked(state, 329304, now) {
			return
		}
		if hasActiveBuffTemplateLocked(state, 391113, now) {
			state.LedgerHealing += int32(math.Round(float64(healAmt) * 1.25))
			return
		}
		if state.HP >= state.MaxHP {
			return
		}
		hpBefore := state.HP
		state.HP += healAmt
		if state.HP > state.MaxHP {
			state.HP = state.MaxHP
		}
		delta := state.HP - hpBefore
		if delta > 0 {
			result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
			result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: b.CasterID})
		}
		return
	}

	// DoT damage
	rawDoT := -val
	dmg := int32(math.Round(rawDoT))
	if b.TemplateID == 305301 || (b.TemplateID >= 305100 && b.TemplateID <= 305102) || b.TemplateID == 390117 {
		var pierce, targetArmor, armorReduction float64
		if caster := bs.States[b.CasterID]; caster != nil {
			if ccfg := GetTankConfig(caster.TankID); ccfg != nil {
				pierce = ccfg.Combat.Pierce
			}
			armorReduction = math.Max(0, math.Min(1, AttrBonusLocked(caster, now, AttrPhysArmorIgnorePct)))
		}
		if tcfg := GetTankConfig(state.TankID); tcfg != nil {
			targetArmor = tcfg.Combat.Armor
		}
		dmg = int32(math.Round(CalculateDamage(DamageParams{
			Raw:            rawDoT,
			School:         "physical",
			Pierce:         pierce,
			TargetArmor:    targetArmor,
			ArmorReduction: armorReduction,
		})))
	}
	if dmg <= 0 {
		return
	}
	var immune bool
	dmg, immune = applyDefenseModifiers(state, dmg, now, "") // DoT has no school for per-school immunity
	if immune || dmg <= 0 {
		return
	}
	bs.applyResolvedDoTDamageLocked(memberID, state, b, dmg, "true", now, result)
}

func (bs *BattleState) applyResolvedDoTDamageLocked(memberID uint32, state *MemberState, b ActiveBuff, dmg int32, school string, now int64, result *TickResult) {
	if tryKiritoPreLethalRescueLocked(state, memberID, b.CasterID, school, true, dmg, false, now, result) {
		return
	}
	if absorbSkillDamageToHeal(state, memberID, dmg, true, now, result) {
		return
	}

	hpBefore := state.HP
	shieldAbsorbed, brokenIDs := absorbShieldLocked(state, memberID, &dmg, now, result)
	if dmg > 0 {
		dmg = capDamagePerHitLocked(state, dmg, now)
	}
	if dmg > 0 && hasActiveBuffTemplateLocked(state, 391113, now) {
		state.LedgerDamage += int32(math.Round(float64(dmg) * 0.75))
		state.LedgerSource = b.CasterID
		dmg = 0
	}
	state.HP -= dmg
	if state.HP < 0 {
		state.HP = 0
	}
	hpLoss := hpBefore - state.HP
	state.DamageIn += shieldAbsorbed + hpLoss
	bs.recordAssistDamageLocked(memberID, b.CasterID, hpLoss, now)
	if caster, ok := bs.States[b.CasterID]; ok {
		caster.DamageOut += shieldAbsorbed + hpLoss
	}
	result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
	delta := state.HP - hpBefore
	if shieldAbsorbed > 0 && delta == 0 {
		delta = -shieldAbsorbed
	}
	if delta != 0 {
		result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: b.CasterID})
	}
	if len(brokenIDs) > 0 && state.HP > 0 {
		result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
			TargetID:        memberID,
			AttackerID:      b.CasterID,
			Damage:          shieldAbsorbed + hpLoss,
			HPLoss:          hpLoss,
			School:          school,
			IsSkill:         true,
			ShieldBroken:    state.Shield == 0,
			BrokenShieldIDs: brokenIDs,
		})
	}

	checkLuffyPassiveThresholdLocked(state, memberID, hpBefore, now, result)

	if state.HP <= 0 {
		if checkDeathRescueExLocked(state, memberID, hpBefore, now, result) {
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:   memberID,
				AttackerID: b.CasterID,
				Damage:     hpLoss,
				School:     school,
				IsSkill:    true,
				Rescued:    true,
			})
		} else {
			bs.handlePlayerKillDeathLocked(memberID, b.CasterID, b.TemplateID, 0, 0, now, false, result)
		}
	}
}

func (bs *BattleState) applyScorpionPoisonTickLocked(memberID uint32, state *MemberState, b ActiveBuff, now int64, result *TickResult) {
	scPoisonRates := [10]float64{0.10, 0.13, 0.16, 0.20, 0.24, 0.31, 0.38, 0.48, 0.60, 0.75}
	idx := int(b.TemplateID - 343111)
	if idx < 0 || idx >= len(scPoisonRates) {
		return
	}
	mult := scPoisonRates[idx]
	if eff, ok := GetEffectTemplate(uint32(b.EffectValA)); ok && eff.AddVal > 0 {
		mult = eff.AddVal
	}
	caster := bs.States[b.CasterID]
	power := b.CasterPower
	if power <= 0 && caster != nil {
		power = bs.getEffectiveEnergyAttackLocked(b.CasterID, now)
	}
	if power <= 0 {
		return
	}
	rawDoT := power * mult
	var pierce, penPct float64
	if caster != nil {
		if cfg := caster.tankConfig(); cfg != nil {
			pierce = cfg.Combat.EnergyPen
		}
		pierce = (pierce+float64(caster.BonusEnergyPierce))*(1+AttrBonusLocked(caster, now, AttrAllPierce, AttrEnergyPierce)) + AttrFlatBonusLocked(caster, now, AttrAllPierce, AttrEnergyPierce)
		penPct = math.Max(0, math.Min(1, AttrBonusLocked(caster, now, AttrArmorPenPct)))
	}
	var targetArmor float64
	if tcfg := state.tankConfig(); tcfg != nil {
		targetArmor = tcfg.Combat.EnergyDef
	}
	defBonusPct := state.BonusPctArmor + AttrBonusLocked(state, now, AttrAllArmor, AttrEnergyArmor)
	defBonusFlat := float64(state.BonusEnergyArmor) + AttrFlatBonusLocked(state, now, AttrAllArmor, AttrEnergyArmor)
	reductions, incomingBonus := DamageModifiersLocked(state, false, now)
	if caster != nil {
		if atkRed := AttackerDamageReductionsLocked(caster, memberID, now); len(atkRed) > 0 {
			reductions = append(reductions, atkRed...)
		}
	}
	dmg := int32(math.Round(CalculateDamage(DamageParams{
		Raw:            rawDoT,
		School:         "energy",
		Pierce:         pierce,
		PenetrationPct: penPct,
		TargetArmor:    targetArmor,
		DefBonusPct:    defBonusPct,
		DefBonusFlat:   defBonusFlat,
		IncomingBonus:  incomingBonus,
		Reductions:     reductions,
	})))
	if dmg < 1 {
		dmg = 1
	}
	var immune bool
	dmg, immune = applyDefenseModifiersEx(caster, state, dmg, now, "energy", false)
	if immune || dmg <= 0 {
		return
	}
	if absorbSkillDamageToHeal(state, memberID, dmg, true, now, result) {
		return
	}
	if tryKiritoPreLethalRescueLocked(state, memberID, b.CasterID, "energy", true, dmg, false, now, result) {
		return
	}

	hpBefore := state.HP
	shieldAbsorbed, brokenIDs := absorbShieldLocked(state, memberID, &dmg, now, result)
	if dmg > 0 {
		dmg = capDamagePerHitLocked(state, dmg, now)
	}
	if dmg > 0 && hasActiveBuffTemplateLocked(state, 391113, now) {
		state.LedgerDamage += int32(math.Round(float64(dmg) * 0.75))
		state.LedgerSource = b.CasterID
		dmg = 0
	}
	state.HP -= dmg
	if state.HP < 0 {
		state.HP = 0
	}
	hpLoss := hpBefore - state.HP
	state.DamageIn += shieldAbsorbed + hpLoss
	bs.recordAssistDamageLocked(memberID, b.CasterID, hpLoss, now)
	if caster != nil {
		caster.DamageOut += shieldAbsorbed + hpLoss
	}
	result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
	delta := state.HP - hpBefore
	if shieldAbsorbed > 0 && delta == 0 {
		delta = -shieldAbsorbed
	}
	if delta != 0 {
		result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: b.CasterID})
	}
	if hpLoss > 0 && caster != nil && caster.Alive && b.SourceGen == caster.Generation {
		if healRaw := LifestealAmount(hpLoss, 0.50); healRaw > 0 {
			bs.ApplyHealLocked(b.CasterID, healRaw, b.CasterID, now, result)
		}
	}
	if len(brokenIDs) > 0 && state.HP > 0 {
		result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
			TargetID:        memberID,
			AttackerID:      b.CasterID,
			Damage:          shieldAbsorbed + hpLoss,
			School:          "energy",
			IsSkill:         true,
			ShieldBroken:    state.Shield == 0,
			BrokenShieldIDs: brokenIDs,
		})
	}
	checkLuffyPassiveThresholdLocked(state, memberID, hpBefore, now, result)
	if state.HP <= 0 {
		if checkDeathRescueExLocked(state, memberID, hpBefore, now, result) {
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:   memberID,
				AttackerID: b.CasterID,
				Damage:     hpLoss,
				School:     "energy",
				IsSkill:    true,
				Rescued:    true,
			})
		} else {
			bs.handlePlayerKillDeathLocked(memberID, b.CasterID, b.TemplateID, 0, 0, now, false, result)
		}
	}
}

// CheckDeathRescue prevents lethal damage when an active BuffEffectRescue (58) buff is present.
// HealFlat applies rawHeal to charID as self-healer, returning (newHP, actualHeal, healed).
func (bs *BattleState) HealFlat(charID uint32, rawHeal int32, nowMS int64) (int32, int32, bool) {
	return bs.HealFlatFrom(charID, charID, rawHeal, nowMS)
}

// HealFlatFrom applies rawHeal from casterID to charID (honoring caster outgoing-heal modifiers, target AttrHealMod, and Wounds).
func (bs *BattleState) HealFlatFrom(charID, casterID uint32, rawHeal int32, nowMS int64) (int32, int32, bool) {
	if bs == nil || rawHeal <= 0 {
		return 0, 0, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || !s.Alive {
		return 0, 0, false
	}
	actual := bs.ApplyHealLocked(charID, rawHeal, casterID, nowMS, nil)
	return s.HP, actual, actual > 0
}

// SetHP directly sets a living actor's HP clamped to [1, MaxHP] (used for form HP restoration).
func (bs *BattleState) SetHP(charID uint32, hp int32) (int32, int32, bool) {
	if bs == nil || hp <= 0 {
		return 0, 0, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || !s.Alive {
		return 0, 0, false
	}
	if hp > s.MaxHP && s.MaxHP > 0 {
		hp = s.MaxHP
	}
	if hp < 1 {
		hp = 1
	}
	delta := hp - s.HP
	s.HP = hp
	return s.HP, delta, true
}

// checkPreDamageBlockLocked handles pre-damage hit blocks before shield/HP loss:
//   - Sasuke R1 (368401): blocks the next basic attack completely and emits removal + TakeDamageEvent to trigger counter/stealth/clone.
//   - Sasuke R2 ward (368414): blocks 1 non-periodic direct hit per stack (3 stacks max).
func (bs *BattleState) checkPreDamageBlockLocked(state *MemberState, memberID, attackerID uint32, isBasic, isPeriodic bool, school string, damage int32, now int64, result *TickResult) bool {
	if state == nil || !state.Alive || state.ActiveBuffs == nil || damage <= 0 {
		return false
	}
	if _, attackerIsTank := bs.States[attackerID]; attackerIsTank && isBasic && !isPeriodic && attackerID != 0 && attackerID != memberID {
		if b, ok := state.ActiveBuffs[368401]; ok && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
			delete(state.ActiveBuffs, 368401)
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: 368401, InstID: b.InstID})
			if b6, ok6 := state.ActiveBuffs[368406]; ok6 {
				delete(state.ActiveBuffs, 368406)
				result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: 368406, InstID: b6.InstID})
			}
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:   memberID,
				AttackerID: attackerID,
				Damage:     damage,
				School:     school,
				IsSkill:    false,
			})
			return true
		}
	}
	if !isBasic && !isPeriodic && attackerID != 0 && attackerID != memberID {
		if b, ok := state.ActiveBuffs[358921]; ok && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
			delete(state.ActiveBuffs, 358921)
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: 358921, InstID: b.InstID})
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:        memberID,
				AttackerID:      attackerID,
				Damage:          damage,
				School:          school,
				IsSkill:         true,
				BrokenShieldIDs: []uint32{358921},
			})
			return true
		}
	}
	if !isPeriodic {
		for _, wardID := range []uint32{368414, 309111, 309131} {
			if b, ok := state.ActiveBuffs[wardID]; ok && (b.ExpiresAt == 0 || now < b.ExpiresAt) && b.RemainingHits > 0 {
				b.RemainingHits--
				if b.RemainingHits <= 0 {
					delete(state.ActiveBuffs, wardID)
					result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: wardID, InstID: b.InstID})
				} else {
					state.ActiveBuffs[wardID] = b
				}
				return true
			}
		}
		if hasActiveBuffTemplateLocked(state, 390103, now) && now >= state.NightWingDodgeReadyAt {
			if rand.Float64() < 0.25 {
				state.NightWingDodgeReadyAt = now + 500
				if applied, instID, _ := bs.applyBuffLocked(BuffEvent{TargetID: memberID, TemplateID: 390131, Stacks: 1, DurationMS: 700}, memberID, now); applied && result != nil {
					result.Buffs = append(result.Buffs, BuffEvent{
						TargetID:   memberID,
						CasterID:   memberID,
						TemplateID: 390131,
						InstID:     instID,
						Stacks:     1,
						DurationMS: 700,
					})
				}
				return true
			}
		}
	}
	return false
}

// checkDaredevilProjectileDodgeLocked rolls Daredevil's 25% projectile dodge (391102, 250ms CD) on incoming projectiles,
// applying 391131+391143, healing 5% missing HP, and emitting a zero-damage TakeDamageEvent so OnTakeDamage refunds 5% charges.
func (bs *BattleState) checkDaredevilProjectileDodgeLocked(state *MemberState, memberID, attackerID uint32, isSkill bool, school string, now int64, result *TickResult) bool {
	if state == nil || !state.Alive || state.ActiveBuffs == nil {
		return false
	}
	if !hasActiveBuffTemplateLocked(state, 391102, now) || now < state.DaredevilDodgeReadyAt {
		return false
	}
	if rand.Float64() >= 0.25 {
		return false
	}
	state.DaredevilDodgeReadyAt = now + 250
	for _, bid := range []struct {
		id  uint32
		dur uint32
	}{{391131, 250}, {391143, 700}} {
		if applied, instID, _ := bs.applyBuffLocked(BuffEvent{TargetID: memberID, TemplateID: bid.id, Stacks: 1, DurationMS: bid.dur}, memberID, now); applied && result != nil {
			result.Buffs = append(result.Buffs, BuffEvent{
				TargetID:   memberID,
				CasterID:   memberID,
				TemplateID: bid.id,
				InstID:     instID,
				Stacks:     1,
				DurationMS: bid.dur,
			})
		}
	}
	if state.MaxHP > state.HP {
		heal := int32(math.Round(float64(state.MaxHP-state.HP) * 0.05))
		if heal > 0 {
			bs.ApplyHealLocked(memberID, heal, memberID, now, result)
		}
	}
	if result != nil {
		result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
			TargetID:   memberID,
			AttackerID: attackerID,
			Damage:     0,
			School:     school,
			IsSkill:    isSkill,
		})
	}
	return true
}

// redirectHostageDamageLocked splits incoming non-reflected damage 50/50 onto Cao Cao's active hostage (366806 -> 366801).
func (bs *BattleState) redirectHostageDamageLocked(state *MemberState, memberID uint32, damage *int32, school string, reflected bool, now int64, result *TickResult) {
	if bs == nil || state == nil || !state.Alive || reflected || damage == nil || *damage <= 1 || state.ActiveBuffs == nil {
		return
	}
	b, ok := state.ActiveBuffs[366806]
	if !ok || (b.ExpiresAt > 0 && now >= b.ExpiresAt) {
		return
	}
	frac := b.EffectValA
	if frac <= 0 || frac >= 1 {
		frac = 0.5
	}
	var hostageID uint32
	var hostage *MemberState
	for id, st := range bs.States {
		if id == memberID || st == nil || !st.Alive || st.ActiveBuffs == nil {
			continue
		}
		if hb, hok := st.ActiveBuffs[366801]; hok && hb.CasterID == memberID && (hb.ExpiresAt == 0 || now < hb.ExpiresAt) {
			hostageID = id
			hostage = st
			break
		}
	}
	if hostage == nil {
		return
	}
	half := int32(math.Round(float64(*damage) * frac))
	if half <= 0 {
		return
	}
	*damage -= half
	rem := half
	hpBefore := hostage.HP
	if tryKiritoPreLethalRescueLocked(hostage, hostageID, memberID, school, true, rem, false, now, result) {
		return
	}
	shieldAbsorbed, _ := absorbShieldLocked(hostage, hostageID, &rem, now, result)
	hostage.HP -= rem
	if hostage.HP < 0 {
		hostage.HP = 0
	}
	hpLoss := hpBefore - hostage.HP
	hostage.DamageIn += shieldAbsorbed + hpLoss
	bs.recordAssistDamageLocked(hostageID, memberID, hpLoss, now)
	state.DamageOut += shieldAbsorbed + hpLoss
	if result != nil {
		result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: hostageID, HP: hostage.HP})
		delta := hostage.HP - hpBefore
		if shieldAbsorbed > 0 && delta == 0 {
			delta = -shieldAbsorbed
		}
		if delta != 0 {
			result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: hostageID, Delta: delta, CasterID: memberID})
		}
		if hostage.HP <= 0 {
			if checkDeathRescueExLocked(hostage, hostageID, hpBefore, now, result) {
				result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
					TargetID:   hostageID,
					AttackerID: memberID,
					Damage:     hpLoss,
					School:     school,
					IsSkill:    true,
					Rescued:    true,
				})
			} else {
				bs.handlePlayerKillDeathLocked(hostageID, memberID, 366301, hostage.SpawnX, hostage.SpawnY, now, false, result)
			}
		}
	}
}

// tryKiritoPreLethalRescueLocked negates a lethal hit on Kirito (371101 Bất Khuất) before shields, HP,
// damage credit, or attacker lifesteal are applied (matching Python prevent_lethal_hit).
func tryKiritoPreLethalRescueLocked(state *MemberState, memberID, attackerID uint32, school string, isSkill bool, incomingDmg int32, bypassShield bool, now int64, result *TickResult) bool {
	if state == nil || !state.Alive || incomingDmg <= 0 || state.ActiveBuffs == nil {
		return false
	}
	if state.KiritoRescueNextAt > now || !hasActiveBuffTemplateLocked(state, 371101, now) || hasActiveBuffTemplateLocked(state, 371111, now) || hasActiveBuffTemplateLocked(state, 371114, now) {
		return false
	}
	hpDmg := incomingDmg
	if !bypassShield && state.Shield > 0 {
		if state.Shield >= incomingDmg {
			return false
		}
		hpDmg -= state.Shield
	}
	if state.HP > hpDmg {
		return false
	}
	state.KiritoRescueNextAt = now + 30000
	if now+1500 > state.DamageImmuneUntil {
		state.DamageImmuneUntil = now + 1500
	}
	tpl, _ := GetBuffTemplate(371111)
	state.ActiveBuffs[371111] = ActiveBuff{
		TemplateID: 371111,
		InstID:     371111,
		CasterID:   memberID,
		EffectType: tpl.EffectType,
		Stacks:     1,
		MaxStacks:  1,
		Aspect:     tpl.Aspect,
		StartedAt:  now,
		ExpiresAt:  now + 1500,
	}
	if result != nil {
		result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
			TargetID:   memberID,
			AttackerID: attackerID,
			Damage:     incomingDmg,
			School:     school,
			IsSkill:    isSkill,
			Rescued:    true,
		})
		result.Buffs = append(result.Buffs, BuffEvent{
			TargetID:   memberID,
			CasterID:   memberID,
			TemplateID: 371111,
			InstID:     371111,
			Stacks:     1,
			DurationMS: 1500,
		})
		result.HpChanges = append(result.HpChanges, HpChangeEvent{
			ObjID: memberID,
			HP:    state.HP,
		})
	}
	return true
}

// checkLuffyPassiveThresholdLocked triggers Luffy passive (320102 -> 320101) when taking damage drops HP below 40% MaxHP (30s CD).
// Matches Python LuffyActions.commit_hp: clamps HP >= 1 on the triggering hit and grants 3s damage immunity.
func checkLuffyPassiveThresholdLocked(state *MemberState, memberID uint32, hpBefore int32, now int64, result *TickResult) {
	if state == nil || hpBefore <= 0 || state.HP >= hpBefore || state.MaxHP <= 0 {
		return
	}
	if float64(state.HP) >= float64(state.MaxHP)*0.40 {
		return
	}
	if now < state.LuffyPassiveNextAt {
		return
	}
	if !hasActiveBuffTemplateLocked(state, 320102, now) {
		return
	}
	state.LuffyPassiveNextAt = now + 30000
	if state.HP < 1 {
		state.HP = 1
		if result != nil {
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: memberID,
				HP:    1,
			})
			if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
				result.TakeDamages[n-1].Rescued = true
			}
		}
	}
	if state.DamageImmuneUntil < now+3000 {
		state.DamageImmuneUntil = now + 3000
	}
	if ok, instID, stacks := bsApplyPassiveBuffHelper(state, 320101, memberID, 3000, now); ok && result != nil {
		result.Buffs = append(result.Buffs, BuffEvent{
			TargetID:   memberID,
			CasterID:   memberID,
			TemplateID: 320101,
			InstID:     instID,
			Stacks:     uint8(stacks),
			DurationMS: 3000,
		})
	}
}

func bsApplyPassiveBuffHelper(state *MemberState, templateID, casterID uint32, durMS uint32, now int64) (bool, uint32, int) {
	if state.ActiveBuffs == nil {
		state.ActiveBuffs = make(map[uint32]ActiveBuff)
	}
	tpl, hasTpl := GetBuffTemplate(templateID)
	effType := int32(21)
	if hasTpl {
		effType = tpl.EffectType
	}
	state.ActiveBuffs[templateID] = ActiveBuff{
		TemplateID: templateID,
		InstID:     templateID,
		CasterID:   casterID,
		EffectType: effType,
		Stacks:     1,
		ExpiresAt:  now + int64(durMS),
	}
	return true, templateID, 1
}

// checkDeathRescueLocked prevents lethal damage when an active BuffEffectRescue (58) or passive rescue buff is present.
// It clamps HP to 1 (or preserves hpBefore for Kirito 371101 lethal-hit negation), consumes/triggers the rescue buff, and suppresses death/kill attribution.
func checkDeathRescueLocked(state *MemberState, memberID uint32, now int64, result *TickResult) bool {
	return checkDeathRescueExLocked(state, memberID, 1, now, result)
}

func checkDeathRescueExLocked(state *MemberState, memberID uint32, hpBefore int32, now int64, result *TickResult) bool {
	if state == nil || state.ActiveBuffs == nil {
		return false
	}
	hasIceCD := false
	hasKakashiCD := false
	hasKiritoCD := state.KiritoRescueNextAt > now
	hasGhostCD := state.GhostRescueNextAt > now || hasActiveBuffTemplateLocked(state, 312114, now)
	for _, b := range state.ActiveBuffs {
		if b.ExpiresAt == 0 || now < b.ExpiresAt {
			if b.TemplateID == 353124 {
				hasIceCD = true
			}
			if b.TemplateID == 330105 {
				hasKakashiCD = true
			}
			if b.TemplateID == 371111 || b.TemplateID == 371114 {
				hasKiritoCD = true
			}
		}
	}
	if state.TankID == 10000051 && hasActiveBuffTemplateLocked(state, 326321, now) {
		state.HP = 1
		if result != nil {
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: memberID,
				HP:    1,
			})
		}
		return true
	}
	for id, b := range state.ActiveBuffs {
		if b.EffectType == 74 && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
			state.HP = 1
			if result != nil {
				result.HpChanges = append(result.HpChanges, HpChangeEvent{
					ObjID: memberID,
					HP:    1,
				})
			}
			return true
		}
		isPassiveIce := b.TemplateID == 353111 && !hasIceCD
		isPassiveKakashi := b.TemplateID == 330103 && !hasKakashiCD
		isPassiveKirito := b.TemplateID == 371101 && !hasKiritoCD
		isPassiveGhost := b.TemplateID == 312101 && !hasGhostCD
		if b.EffectType != BuffEffectRescue && !isPassiveIce && !isPassiveKakashi && !isPassiveKirito && !isPassiveGhost {
			continue
		}
		if b.ExpiresAt > 0 && now >= b.ExpiresAt {
			continue
		}
		if isPassiveGhost {
			state.GhostRescueNextAt = now + 10000
			state.HP = 1
			if result != nil {
				result.HpChanges = append(result.HpChanges, HpChangeEvent{
					ObjID: memberID,
					HP:    1,
				})
			}
			return true
		}
		if isPassiveKirito {
			state.KiritoRescueNextAt = now + 30000
			if now+1500 > state.DamageImmuneUntil {
				state.DamageImmuneUntil = now + 1500
			}
			tpl371111, _ := GetBuffTemplate(371111)
			state.ActiveBuffs[371111] = ActiveBuff{
				TemplateID: 371111,
				InstID:     371111,
				CasterID:   memberID,
				EffectType: tpl371111.EffectType,
				Stacks:     1,
				MaxStacks:  1,
				Aspect:     tpl371111.Aspect,
				StartedAt:  now,
				ExpiresAt:  now + 1500,
			}
			restoredHP := hpBefore
			if restoredHP <= 0 {
				restoredHP = 1
			}
			state.HP = restoredHP
			if result != nil {
				result.Buffs = append(result.Buffs, BuffEvent{
					TargetID:   memberID,
					CasterID:   memberID,
					TemplateID: 371111,
					InstID:     371111,
					Stacks:     1,
					DurationMS: 1500,
				})
				result.HpChanges = append(result.HpChanges, HpChangeEvent{
					ObjID: memberID,
					HP:    restoredHP,
				})
			}
			return true
		}
		if isPassiveKakashi {
			state.ActiveBuffs[330105] = ActiveBuff{
				TemplateID: 330105,
				InstID:     330105,
				Stacks:     1,
				ExpiresAt:  now + 30000,
			}
		} else if !isPassiveIce {
			delete(state.ActiveBuffs, id)
		}
		if b.EffectType == BuffEffectRescue && now+1000 > state.DamageImmuneUntil {
			state.DamageImmuneUntil = now + 1000
		}
		state.HP = 1
		if result != nil {
			if !isPassiveIce && !isPassiveKakashi {
				result.Buffs = append(result.Buffs, BuffEvent{
					Remove:     true,
					TargetID:   memberID,
					TemplateID: b.TemplateID,
					InstID:     b.InstID,
				})
			}
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: memberID,
				HP:    1,
			})
		}
		return true
	}
	return false
}

// wakeSleepOnTakeDamagesLocked removes Time Goddess sleep (389202) and its wake trigger (389203)
// when a sleeping target takes positive damage, skipping targets whose sleep was just applied in this same TickResult.
func (bs *BattleState) wakeSleepOnTakeDamagesLocked(result *TickResult) {
	if bs == nil || result == nil || len(result.TakeDamages) == 0 {
		return
	}
	for _, td := range result.TakeDamages {
		if td.Damage <= 0 || td.TargetID == 0 {
			continue
		}
		justSlept := false
		for _, bf := range result.Buffs {
			if !bf.Remove && bf.TargetID == td.TargetID && bf.TemplateID == 389202 {
				justSlept = true
				break
			}
		}
		if justSlept {
			continue
		}
		state, ok := bs.States[td.TargetID]
		if !ok || state == nil || state.ActiveBuffs == nil {
			continue
		}
		if b, hasSleep := state.ActiveBuffs[389202]; hasSleep {
			delete(state.ActiveBuffs, 389202)
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: td.TargetID, TemplateID: 389202, InstID: b.InstID})
		}
		if b, hasTrig := state.ActiveBuffs[389203]; hasTrig {
			delete(state.ActiveBuffs, 389203)
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: td.TargetID, TemplateID: 389203, InstID: b.InstID})
		}
	}
}
