package game

import "math"

// ----- Combat Constants -----

const (
	// ArmorConstant K: determines how effective armor is.
	// Python reference uses K=300 (300 armor => 50% damage reduction).
	ArmorConstant float64 = 300

	// DefaultCritMultiplier is the damage multiplier when a critical hit lands.
	DefaultCritMultiplier float64 = 2.0
)

// ----- Combat Stats -----

// CombatStats holds the base combat stats for a battle actor (tank/NPC).
// These are the base values AFTER quân hàm + tinh thể flat buffs are applied.
// Mirrors Python: iAttack, iEgAtk, iArmor, iEgArmor, iCentesis, iEgCtsis
type CombatStats struct {
	Attack    float64 // Physical attack (iAttack)
	EnergyAtk float64 // Energy attack (iEgAtk)
	Armor     float64 // Physical defense (iArmor)
	EnergyDef float64 // Energy defense (iEgArmor)
	Pierce    float64 // Physical penetration (iCentesis)
	EnergyPen float64 // Energy penetration (iEgCtsis)
}

// ----- Stat Calculation -----

// StatValue computes a combat stat with percentage and flat bonuses.
//
// Formula: base * (1 + bonusPct) + bonusFlat
//
// bonusPct comes from attr_bonus() — skill buffs, tinh thể (crystal kind=2).
// bonusFlat comes from additional runtime flat modifiers (rare, most flat
// is baked into base from quân hàm / tinh thể kind=1 before battle).
func StatValue(base, bonusPct, bonusFlat float64) float64 {
	return base*(1+bonusPct) + bonusFlat
}

// ----- Effective Armor -----

// EffectiveArmor calculates armor after buffs, reductions, and flat penetration.
func EffectiveArmor(armor, defBonusPct, defBonusFlat, reductionPct, pierce float64) float64 {
	return EffectiveArmorEx(armor, defBonusPct, defBonusFlat, reductionPct, 0, pierce)
}

// EffectiveArmorEx calculates armor after buffs, reductions, percentage penetration, and flat penetration.
// Matches Python combat_math.effective_armor:
//   a = armor * (1 - reductionPct)
//   if a < 0: return a (penetration cannot strengthen an existing negative debuff)
//   return max(0, a * (1 - penetrationPct) - pierce)
func EffectiveArmorEx(armor, defBonusPct, defBonusFlat, reductionPct, penetrationPct, pierce float64) float64 {
	def := StatValue(armor, defBonusPct, defBonusFlat) * (1 - reductionPct)
	if def < 0 {
		return def
	}
	if penetrationPct < 0 {
		penetrationPct = 0
	}
	if penetrationPct > 1 {
		penetrationPct = 1
	}
	ea := def*(1-penetrationPct) - pierce
	if ea < 0 {
		ea = 0
	}
	return ea
}

// ArmorMultiplier returns the damage multiplier from armor (matches Python combat_math.armor_multiplier).
// Formula: K / (K + a) if a >= 0 else 2 - K / (K - a).
func ArmorMultiplier(effectiveArmor float64) float64 {
	if effectiveArmor < 0 {
		return 2.0 - ArmorConstant/(ArmorConstant-effectiveArmor)
	}
	return ArmorConstant / (ArmorConstant + effectiveArmor)
}

// ----- Damage Calculation -----

// DamageParams holds all inputs for a damage calculation.
type DamageParams struct {
	// Raw damage = [ATK] * [DMG%]
	// Where [ATK] = StatValue(base_atk, atk_bonus_pct, atk_bonus_flat)
	// and [DMG%] = skill damage ratio (e.g. 1.0 = 100% ATK)
	// Caller computes this before calling CalculateDamage.
	Raw float64

	// School: "physical", "energy", or "true"
	School string

	// Attacker's pierce stat (already computed with StatValue if needed)
	Pierce         float64
	PenetrationPct float64 // Attacker's % armor penetration (attr 34, 0.0-1.0)

	// Target's armor
	TargetArmor    float64 // Target's base armor for this school
	DefBonusPct    float64 // Target's DEF % buff (from skills/attr_bonus)
	DefBonusFlat   float64 // Target's DEF flat buff (runtime)
	ArmorReduction float64 // Debuff % reducing target's armor (0.0-1.0)
	InverseArmor   bool    // Mikasa passive (352101): ignore target armor and amplify damage by 1 + armor/(K+armor)

	// Multipliers
	DMGBonus       float64 // Outgoing damage bonus (attacker side, 0.0 = no bonus)
	IncomingBonus  float64 // Incoming damage bonus on target (debuffs, 0.0 = no bonus)
	Critical       bool    // Whether this hit is a critical strike
	CritMultiplier float64 // Crit multiplier (0 or <1 defaults to 2.0)

	// Damage reductions (each 0.0-1.0, applied multiplicatively like Python)
	Reductions []float64
}

// CalculateDamage computes final damage based on BB formula (matches Python).
//
// DMG = Raw * [CRIT] * [OutFactor] * [ArmorFactor] * [InFactor] * Π(1-reduction_i)
//
// Where:
//   - Raw              = [ATK]*[DMG%] (computed by caller)
//   - [CRIT]           = CritMultiplier if critical, else 1
//   - [OutFactor]      = max(0, 1 + DMGBonus)
//   - [ArmorFactor]    = K / (K + EffectiveArmor)
//   - [InFactor]       = max(0, 1 + IncomingBonus)
//   - Π(1-reduction_i) = multiplicative reductions
//
// True damage bypasses armor, crit, and reductions.
func CalculateDamage(p DamageParams) float64 {
	if p.Raw <= 0 {
		return 0
	}

	value := p.Raw

	// True damage: bypass everything
	if p.School == "true" {
		return math.Round(value)
	}

	// [CRIT]
	if p.Critical {
		cm := p.CritMultiplier
		if cm < 1 {
			cm = DefaultCritMultiplier
		}
		value *= cm
	}

	// Armor factor: K / (K + effective_armor), or 1 + a / (K + a) for InverseArmor
	armorFactor := 1.0
	if p.InverseArmor {
		a := EffectiveArmor(p.TargetArmor, p.DefBonusPct, p.DefBonusFlat, p.ArmorReduction, 0)
		if a > 0 {
			armorFactor = 1.0 + a/(ArmorConstant+a)
		}
	} else {
		ea := EffectiveArmorEx(p.TargetArmor, p.DefBonusPct, p.DefBonusFlat, p.ArmorReduction, p.PenetrationPct, p.Pierce)
		armorFactor = ArmorMultiplier(ea)
	}

	// [OutFactor] * [ArmorFactor] * [InFactor]  (same order as Python line 162)
	outFactor := 1.0 + p.DMGBonus
	if outFactor < 0 {
		outFactor = 0
	}
	inFactor := 1.0 + p.IncomingBonus
	if inFactor < 0 {
		inFactor = 0
	}
	value *= outFactor * armorFactor * inFactor

	// Reductions: multiplicative Π(1-r)  (Python line 163-164)
	for _, r := range p.Reductions {
		if r > 0 && r <= 1 {
			value *= (1 - r)
		}
	}

	// Floor at 0, round
	if value < 0 {
		value = 0
	}
	return math.Round(value)
}

// ----- Heal Calculation -----
// Python ref: combat_math.heal()
// heal_result = raw × outgoing_bonus × incoming_bonus × wound_reductions

// HealParams holds inputs for a heal calculation.
type HealParams struct {
	Raw             float64 // base heal amount
	OutgoingBonus   float64 // healer's outgoing heal bonus (0.0 = no bonus)
	IncomingBonus   float64 // target's incoming heal bonus from buffs (AttrHealMod, 0.0 = no bonus)
	WoundReductions []float64 // each 0.0-1.0, from active DoT debuffs (poison/burn → 0.30)
}

// CalculateHeal computes the final heal amount after modifiers (matches Python combat_math.heal).
//
//	heal = Raw × max(0, 1+OutgoingBonus) × max(0, 1+IncomingBonus) × Π(1-wound_i)
func CalculateHeal(p HealParams) float64 {
	if p.Raw <= 0 {
		return 0
	}
	val := p.Raw

	outFactor := 1.0 + p.OutgoingBonus
	if outFactor < 0 {
		outFactor = 0
	}
	inFactor := 1.0 + p.IncomingBonus
	if inFactor < 0 {
		inFactor = 0
	}
	val *= outFactor * inFactor

	for _, r := range p.WoundReductions {
		if r > 0 && r <= 1 {
			val *= (1 - r)
		}
	}
	if val < 0 {
		val = 0
	}
	return math.Round(val)
}

// ----- Lifesteal / Spell Vamp -----
// Python ref: crystal_combat.vamp(), combat_math.heal_conversion()
// Lifesteal only applies to actual HP loss (not overkill, not shield absorbed).

// LifestealAmount computes heal from lifesteal: actualHPLoss × vampPct.
// Returns 0 if vampPct <= 0 or hpLoss <= 0.
func LifestealAmount(hpLoss int32, vampPct float64) int32 {
	if vampPct <= 0 || hpLoss <= 0 {
		return 0
	}
	heal := math.Round(float64(hpLoss) * vampPct)
	if heal < 1 {
		return 0
	}
	return int32(heal)
}

// ----- Convenience helpers -----

// PhysicalDamage calculates physical damage with base stats only (no runtime buffs).
func PhysicalDamage(raw float64, attacker, target *CombatStats) float64 {
	return CalculateDamage(DamageParams{
		Raw:         raw,
		School:      "physical",
		Pierce:      attacker.Pierce,
		TargetArmor: target.Armor,
	})
}

// EnergyDamage calculates energy damage with base stats only (no runtime buffs).
func EnergyDamage(raw float64, attacker, target *CombatStats) float64 {
	return CalculateDamage(DamageParams{
		Raw:         raw,
		School:      "energy",
		Pierce:      attacker.EnergyPen,
		TargetArmor: target.EnergyDef,
	})
}
