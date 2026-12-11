package game

import "math"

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
	382121: true, 334212: true, 341401: true, 318402: true,
	351401: true, // Saitama block
}

// ----- Projectile Block/Reflect Buff Templates -----
// Python ref: TankActions.projectile_blocked()
var projBlockAll = map[uint32]bool{351401: true, 323401: true, 382121: true, 334212: true, 341401: true, 318402: true}
var projBlockBasicOnly = map[uint32]bool{332206: true} // Luffy: block basic attacks only
var projReflect = map[uint32]bool{386111: true}        // Tsubasa/Kakashi: reflect projectile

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
// Each active DoT (EffectType 27 with negative EffectValA = damage) applies 0.30 wound reduction.
// Python ref: combat_math.heal() applies wound_reduction for each active DoT on target.
func WoundReductionsLocked(s *MemberState, nowMS int64) []float64 {
	if s == nil || s.ActiveBuffs == nil {
		return nil
	}
	var wounds []float64
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType == BuffEffectPeriodic && b.EffectValA < 0 {
			// Active DoT → 30% heal reduction
			wounds = append(wounds, 0.30)
		}
	}
	return wounds
}

// ActiveBuff tracks an active buff or debuff on a battle actor.
type ActiveBuff struct {
	TemplateID     uint32
	InstID         uint32
	CasterID       uint32
	EffectType     int32
	TypeParam      int32
	ValType        int32
	EffectValA     float64
	EffectValB     int32
	TimeEffectValA float64
	StackAdd       float64
	Stacks         uint8
	MaxStacks      uint8
	CoolTime       int32
	Aspect         int32
	FixType        int32
	FixValType     int32
	FixParam       float64
	StartedAt      int64
	NextTickAt     int64
	ExpiresAt      int64 // 0 = permanent until removed
}

// AttrChangeEvent represents a synced attribute change (msg 1560) to send to clients.
type AttrChangeEvent struct {
	CharID     uint32
	UpdateType uint8 // 1 = move speed, 4 = fire interval ms
	Value      int32
}

// isTempDefenseBuffLocked returns true for temporary defense / damage-reduction buffs stripped/blocked by Groot Space.
func isTempDefenseBuffLocked(tpl BuffTemplateData) bool {
	return tpl.EffectType == BuffEffectDmgReduce || tpl.EffectType == 44 ||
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
		if (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) && (b.EffectType == BuffEffectUnstoppable || b.EffectType == 21 || b.TemplateID == 352601) {
			return true
		}
	}
	return false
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
	if target == nil {
		return false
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

func (bs *BattleState) applyBuffLocked(ev BuffEvent, casterID uint32, nowMS int64) (bool, uint32, uint8) {
	s, ok := bs.States[ev.TargetID]
	if !ok {
		return false, 0, 0
	}
	if s.ActiveBuffs == nil {
		s.ActiveBuffs = make(map[uint32]ActiveBuff)
	}
	key := ev.InstID
	if key == 0 {
		key = ev.TemplateID
	}
	if ev.Remove {
		delete(s.ActiveBuffs, key)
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

	// Groot Space (416323 / skin 606323) prevents enemies inside the field from gaining temporary defense / damage-reduction buffs.
	if hasTpl && isTempDefenseBuffLocked(tpl) {
		for _, b := range s.ActiveBuffs {
			if (b.TemplateID == 416323 || b.TemplateID == 606323) && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
				return false, 0, 0
			}
		}
	}

	// Check Unstoppable (EffectType 54) against harmful hard CC and Captain R (323402 -50% CC duration).
	if hasTpl {
		var casterCamp uint8
		if caster, ok := bs.States[casterID]; ok {
			casterCamp = caster.Camp
		}
		if casterCamp != 0 && casterCamp != s.Camp {
			if isHardCCLocked(ev.TemplateID, tpl) && hasActiveEffectLocked(s, BuffEffectUnstoppable, nowMS) {
				return false, 0, 0
			}
			if dur > 0 && isCCForResistLocked(ev.TemplateID, tpl) {
				if rb, ok := s.ActiveBuffs[323402]; ok && (rb.ExpiresAt == 0 || nowMS < rb.ExpiresAt) {
					dur = int64(math.Round(float64(dur) * 0.5))
					if dur < 1 {
						dur = 1
					}
				}
			}
		}
	}

	var expiresAt int64
	if dur > 0 {
		expiresAt = nowMS + dur
	}

	maxStacks := uint8(1)
	if hasTpl && tpl.StackCount > 1 {
		if tpl.StackCount > 255 {
			maxStacks = 255
		} else {
			maxStacks = uint8(tpl.StackCount)
		}
	}

	stacks := ev.Stacks
	if stacks == 0 {
		if existing, exists := s.ActiveBuffs[key]; exists && (existing.ExpiresAt == 0 || nowMS < existing.ExpiresAt) {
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

	var nextTickAt int64
	if hasTpl && (tpl.EffectType == BuffEffectPeriodic || tpl.EffectType == BuffEffectMPRecover) && tpl.CoolTime > 0 {
		nextTickAt = nowMS + int64(tpl.CoolTime)
	}

	s.ActiveBuffs[key] = ActiveBuff{
		TemplateID:     ev.TemplateID,
		InstID:         key,
		CasterID:       casterID,
		EffectType:     tpl.EffectType,
		TypeParam:      tpl.TypeParam,
		ValType:        tpl.ValType,
		EffectValA:     tpl.EffectValA,
		EffectValB:     tpl.EffectValB,
		TimeEffectValA: tpl.TimeEffectValA,
		StackAdd:       tpl.StackAdd,
		Stacks:         stacks,
		MaxStacks:      maxStacks,
		CoolTime:       tpl.CoolTime,
		Aspect:         tpl.Aspect,
		FixType:        tpl.FixType,
		FixValType:     tpl.FixValType,
		FixParam:       tpl.FixParam,
		StartedAt:      nowMS,
		NextTickAt:     nextTickAt,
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
		if b.EffectType == BuffEffectStun || b.EffectType == BuffEffectRoot {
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

func canCastSlotLocked(s *MemberState, slotNo uint8, nowMS int64) bool {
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
	case 10:
		mask = 8
	case 4:
		mask = 16
	}
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue // expired — skip but don't delete; tickBuffs handles removal + client notification
		}
		switch b.EffectType {
		case BuffEffectStun:
			return false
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

// IsStunned returns true if the member has an active stun/knockup buff (EffectType == 30).
func (bs *BattleState) IsStunned(charID uint32, nowMS int64) bool {
	return !bs.CanMove(charID, nowMS)
}

// IsSilenced returns true if the member cannot cast skills (E/Space/R).
func (bs *BattleState) IsSilenced(charID uint32, nowMS int64) bool {
	return !bs.CanCastSlot(charID, 1, nowMS)
}

// Cleanse removes all harmful debuffs (Aspect == -1) from charID and returns removal events.
func (bs *BattleState) Cleanse(charID uint32, nowMS int64) []BuffEvent {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.ActiveBuffs == nil {
		return nil
	}
	var removed []BuffEvent
	for id, b := range s.ActiveBuffs {
		if b.Aspect == -1 {
			delete(s.ActiveBuffs, id)
			removed = append(removed, BuffEvent{
				Remove:   true,
				TargetID: charID,
				InstID:   b.InstID,
			})
		}
	}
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
	if !ok || !s.Alive || s.MaxHP <= 0 {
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
	if healAmt <= 0 || s.HP >= s.MaxHP {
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
	if !ok || !s.Alive || s.MaxHP <= 0 || s.HP >= s.MaxHP {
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
	before := s.HP
	s.HP += healAmt
	if s.HP > s.MaxHP {
		s.HP = s.MaxHP
	}
	return s.HP, s.HP - before, s.HP > before
}

// ClearBuffsOnDeathLocked removes all active buffs on a dead member and emits BuffEvent removals.
func ClearBuffsOnDeathLocked(s *MemberState, memberID uint32, result *TickResult) {
	s.MapAmmoTemplate = 0
	s.MapAmmoRemaining = 0
	s.MapShieldHits = 0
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
	if s == nil || s.ActiveBuffs == nil {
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
		for _, p := range params {
			if b.TypeParam == p {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		if b.ValType == 1 {
			continue // flat values handled separately
		}
		total += buffEffectiveVal(b, nowMS)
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
		for _, p := range params {
			if b.TypeParam == p {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		total += buffEffectiveVal(b, nowMS)
	}
	return total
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

// HasHardControl returns true if charID currently has an active Stun (30), BanSkills (35), or BanActions (66) buff.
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
	return hasActiveEffectLocked(s, BuffEffectStun, nowMS) ||
		hasActiveEffectLocked(s, BuffEffectBanSkills, nowMS) ||
		hasActiveEffectLocked(s, BuffEffectBanActions, nowMS)
}

// CalcMoveSpeedLocked computes current move speed after roots, speed buffs, and strongest slow.
func CalcMoveSpeedLocked(s *MemberState, baseSpeed int32, nowMS int64) int32 {
	if s == nil || baseSpeed <= 0 {
		return baseSpeed
	}
	if hasActiveEffectLocked(s, BuffEffectStun, nowMS) || hasActiveEffectLocked(s, BuffEffectRoot, nowMS) {
		return 0
	}
	var bonusSum, strongestSlow, flat float64
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType != BuffEffectAttrMod || b.TypeParam != AttrMoveSpeed {
			continue
		}
		val := buffEffectiveVal(b, nowMS)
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
	mult := 1.0 + bonusSum + strongestSlow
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

// DamageModifiersLocked collects multiplicative damage reductions and additive incoming damage bonuses from active buffs.
func DamageModifiersLocked(target *MemberState, isBasic bool, nowMS int64) (reductions []float64, incomingBonus float64) {
	if target == nil || target.ActiveBuffs == nil {
		return nil, 0
	}
	for _, b := range target.ActiveBuffs {
		if b.ExpiresAt > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		switch b.EffectType {
		case BuffEffectDmgReduce:
			r := buffEffectiveVal(b, nowMS)
			if r > 0 && r <= 1 {
				reductions = append(reductions, r)
			}
		case BuffEffectAttrMod:
			if b.TypeParam == AttrDmgTaken || (b.TypeParam == AttrSkillDmgTaken && !isBasic) || (isBasic && b.TemplateID == 323122) {
				// Negative EffectValA (e.g. -0.5) means 50% reduced damage taken.
				v := buffEffectiveVal(b, nowMS)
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
					delete(state.ActiveBuffs, id)
					result.Buffs = append(result.Buffs, BuffEvent{
						Remove:   true,
						TargetID: memberID,
						InstID:   b.InstID,
					})
					continue
				}
				// Periodic DoT / HoT (EffectType == 27)
				if state.Alive && b.EffectType == BuffEffectPeriodic && b.CoolTime > 0 && b.NextTickAt > 0 && now >= b.NextTickAt {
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
					if state.MP < state.MaxMP {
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
		}
	}
}

func (bs *BattleState) applyPeriodicBuffTickLocked(memberID uint32, state *MemberState, b ActiveBuff, now int64, result *TickResult) {
	val := buffEffectiveVal(b, now)
	if b.FixParam != 0 {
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
		if healAmt <= 0 || state.HP >= state.MaxHP {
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
	dmg := int32(math.Round(-val))
	if dmg <= 0 {
		return
	}
	var immune bool
	dmg, immune = applyDefenseModifiers(state, dmg, now, "") // DoT has no school for per-school immunity
	if immune || dmg <= 0 {
		return
	}

	hpBefore := state.HP
	shieldAbsorbed := int32(0)
	if state.Shield > 0 {
		if state.Shield >= dmg {
			state.Shield -= dmg
			shieldAbsorbed = dmg
			dmg = 0
		} else {
			shieldAbsorbed = state.Shield
			dmg -= state.Shield
			state.Shield = 0
		}
		result.ShieldChanges = append(result.ShieldChanges, ShieldChangeEvent{ObjID: memberID, Shield: state.Shield})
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

	if state.HP <= 0 && !checkDeathRescueLocked(state, memberID, now, result) {
		bs.handlePlayerKillDeathLocked(memberID, b.CasterID, b.TemplateID, 0, 0, now, false, result)
	}
}

// checkDeathRescueLocked prevents lethal damage when an active BuffEffectRescue (58) buff is present.
// It clamps HP to 1, consumes the rescue buff, and suppresses death/kill attribution.
func checkDeathRescueLocked(state *MemberState, memberID uint32, now int64, result *TickResult) bool {
	if state == nil || state.ActiveBuffs == nil {
		return false
	}
	hasIceCD := false
	hasKakashiCD := false
	for _, b := range state.ActiveBuffs {
		if b.ExpiresAt == 0 || now < b.ExpiresAt {
			if b.TemplateID == 353124 {
				hasIceCD = true
			}
			if b.TemplateID == 330105 {
				hasKakashiCD = true
			}
		}
	}
	for id, b := range state.ActiveBuffs {
		isPassiveIce := b.TemplateID == 353111 && !hasIceCD
		isPassiveKakashi := b.TemplateID == 330103 && !hasKakashiCD
		if b.EffectType != BuffEffectRescue && !isPassiveIce && !isPassiveKakashi {
			continue
		}
		if b.ExpiresAt > 0 && now >= b.ExpiresAt {
			continue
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
