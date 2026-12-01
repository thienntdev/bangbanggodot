package game

import (
	"math"
	"math/rand"
)

// chooseBotSkillSlot selects the best ready skill (slot 10=R, 1=E, 2=Space) for the bot's tank kit,
// checking MP, real cooldowns, target CC/HP state for E->R->Space combos, incoming skill threats,
// target distance, and wall line-of-sight.
func chooseBotSkillSlot(
	bs *BattleState,
	botID uint32,
	bot *MemberState,
	cfg *TankConfig,
	bpos *MemberPos,
	targetX, targetY float64,
	bestDist float64,
	decision *EliteDecision,
	nowMS int64,
) (uint8, int16, int16, bool) {
	if cfg == nil || bot == nil || bpos == nil {
		return 0, 0, 0, false
	}
	shouldFire := decision == nil || decision.ShouldFire
	if !shouldFire {
		return 0, 0, 0, false
	}
	isRetreating := decision != nil && decision.Retreat
	hpRatio := 1.0
	if bot.MaxHP > 0 {
		hpRatio = float64(bot.HP) / float64(bot.MaxHP)
	}
	targetHPRatio := 1.0
	targetCCd := false
	if decision != nil && decision.TargetID != 0 {
		if ts := bs.States[decision.TargetID]; ts != nil {
			if ts.MaxHP > 0 {
				targetHPRatio = float64(ts.HP) / float64(ts.MaxHP)
			}
			if CalcMoveSpeedLocked(ts, 100, nowMS) < 100 {
				targetCCd = true
			}
			for _, b := range ts.ActiveBuffs {
				if (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) &&
					(b.EffectType == BuffEffectStun || b.EffectType == BuffEffectRoot || b.EffectType == BuffEffectSilence) {
					targetCCd = true
					break
				}
			}
		}
	}

	// Reactive outplay: if an enemy skill/ultimate projectile is about to hit, trigger Space (slot 2) to dash/shield
	if nowMS >= bot.Cooldowns[2] {
		sk2 := cfg.Skills[1]
		if sk2.MPCost <= 0 || bot.MP >= sk2.MPCost {
			if evX, evY, threat := IncomingSkillThreat(bs, bot, bpos, nowMS); threat && (sk2.Type == "dash" || sk2.Type == "buff" || hpRatio < 0.75) {
				cd := int64(sk2.CooldownMS)
				if cd < 4000 {
					cd = 7000
				}
				bot.Cooldowns[2] = nowMS + cd + int64(rand.Intn(1200))
				return 2, evX, evY, true
			}
		}
	}

	clearShot := BotHasClearShot(bs, float64(bpos.X), float64(bpos.Y), targetX, targetY)

	// Per-tank priority order; combo E -> R -> Space when target isn't CC'd yet, or R immediately on CC'd / low-HP targets
	order := []uint8{10, 1, 2}
	switch bot.TankID {
	case 10000003: // Po / Panda: control E first, then R burst on CC'd/low-HP target
		if targetCCd || targetHPRatio < 0.55 {
			order = []uint8{10, 1, 2}
		} else {
			order = []uint8{1, 10, 2}
		}
	case 10000008: // Spider-Man: hook/web E first when clear shot, follow up with R
		if targetCCd || targetHPRatio < 0.50 {
			order = []uint8{10, 1, 2}
		} else {
			order = []uint8{1, 10, 2}
		}
	case 10000019: // Gundam: poke with E homing missile first, then burst R laser on CC'd/low-HP/mid-range target, Space for defense/close beam
		if targetCCd || targetHPRatio < 0.65 {
			order = []uint8{10, 1, 2}
		} else {
			order = []uint8{1, 10, 2}
		}
	case 10000036: // Wukong: gap-close/poke with E, Space clone/shield when pressured or close, R finisher at close range
		if bestDist <= 280 || targetCCd || targetHPRatio < 0.55 {
			order = []uint8{10, 1, 2}
		} else {
			order = []uint8{1, 2, 10}
		}
	case 10000001: // Steel / Iron Man: R burst on low HP/CC, otherwise E punch -> R
		if targetCCd || targetHPRatio < 0.60 {
			order = []uint8{10, 1, 2}
		} else {
			order = []uint8{1, 10, 2}
		}
	case 10000002: // Flying Wing: R barrage, E poke, Space reposition
		order = []uint8{10, 1, 2}
	case 10000067: // Zhao Yun: Python bot_ai05 choices(): E dash to gap-close/retreat, R channel at close range
		// Close range or CC'd → R channel (high DPS), then E, Space
		// Retreat or medium range → E dash first, Space for CC, R at close range
		if bestDist <= 225 || targetCCd || targetHPRatio < 0.55 {
			order = []uint8{10, 1, 2}
		} else if isRetreating {
			order = []uint8{1, 2, 10}
		} else {
			order = []uint8{1, 10, 2}
		}
	case 10000075: // Lu Bu: Python bot_ai05 choices(): R piercing poke at range, E dash to engage, Space blink escape/engage
		// E recast (second) at close range ≤160, E dash for gap-close/retreat
		// R piercing poke ≤480, Space blink when pressured or for assassination
		if bestDist <= 160 || targetCCd {
			order = []uint8{1, 10, 2} // E (recast) first, then R
		} else if bestDist <= 480 {
			order = []uint8{10, 1, 2} // R poke, then E dash
		} else {
			order = []uint8{2, 1, 10} // Space blink to close gap
		}
	case 10000110: // Aquaman: E dash+whirlpool engage, R 3-phase melee cone + CD reduction, Space shield/charge burst
		if bestDist <= 192 || targetCCd || targetHPRatio < 0.55 {
			order = []uint8{10, 2, 1}
		} else {
			order = []uint8{1, 10, 2}
		}
	case 10000102: // Saitama: E dash impact -> R table flip slow -> Space charged punch
		if bestDist <= 360 || targetCCd || targetHPRatio < 0.55 {
			order = []uint8{10, 2, 1}
		} else {
			order = []uint8{1, 10, 2}
		}
	}

	for _, slotNo := range order {
		if nowMS < bot.Cooldowns[slotNo] {
			continue
		}
		var skIdx int
		switch slotNo {
		case 1:
			skIdx = 0
		case 2:
			skIdx = 1
		case 10:
			skIdx = 3
		default:
			continue
		}
		sk := cfg.Skills[skIdx]
		if sk.MPCost > 0 && bot.MP < sk.MPCost {
			continue
		}

		// Determine effective cast range from skill config
		skRange := 420.0
		if sk.Range > 0 {
			skRange = float64(sk.Range)
			if skRange < 220 {
				skRange = 240
			}
			if skRange > 620 {
				skRange = 620
			}
		}

		// Defensive / mobility Space (slot 2) or buff/dash skills
		if slotNo == 2 || sk.Type == "buff" || sk.Type == "dash" {
			if isRetreating || hpRatio < 0.65 || (targetHPRatio < 0.45 && bestDist <= math.Min(skRange, 360)) {
				cd := int64(sk.CooldownMS)
				if cd < 4000 {
					cd = 7000
				}
				bot.Cooldowns[slotNo] = nowMS + cd + int64(rand.Intn(1500))
				return slotNo, int16(targetX), int16(targetY), true
			}
			continue
		}

		// Hold R (slot 10) unless target is CC'd, low HP (<65%), or within guaranteed range (<=340px)
		if slotNo == 10 && !targetCCd && targetHPRatio > 0.65 && bestDist > 340 {
			continue
		}

		// Offensive skills E (1) & R (10): require range & clear line of sight (unless close AOE)
		if isRetreating && bestDist > 280 {
			continue
		}
		if bestDist > skRange {
			continue
		}
		if sk.Type != "aoe" && !clearShot && bestDist > 180 {
			continue
		}

		cd := int64(sk.CooldownMS)
		if cd < 4500 {
			cd = 8000
		}
		bot.Cooldowns[slotNo] = nowMS + cd + int64(rand.Intn(2000))
		return slotNo, int16(targetX), int16(targetY), true
	}
	return 0, 0, 0, false
}
