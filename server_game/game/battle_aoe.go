package game

import (
	"math"
	"math/rand"
)

func (bs *BattleState) ApplyAreaHit(ownerID uint32, ownerCamp uint8, ev AreaHitEvent, positions map[uint32]*MemberPos, now int64) (TickResult, []uint32) {
	bs.mu.Lock()
	defer bs.mu.Unlock()

	var result TickResult
	var hitPlayers []uint32
	if bs.Finished {
		return result, nil
	}

	attacker, hasAttacker := bs.States[ownerID]
	var power, pierce float64 = 100, 0
	if hasAttacker {
		if cfg := GetTankConfig(attacker.TankID); cfg != nil {
			if ev.School == "energy" {
				power = cfg.Combat.EnergyAtk
				pierce = cfg.Combat.EnergyPen
			} else {
				power = cfg.Combat.Attack
				pierce = cfg.Combat.Pierce
			}
		}
	}
	if power <= 0 {
		power = 100
	}
	mult := ev.DamageMult
	if mult <= 0 {
		mult = 1.0
	}
	raw := power * mult

	sx, sy := float64(ev.StartX), float64(ev.StartY)
	dxAim, dyAim := float64(ev.DestX)-sx, float64(ev.DestY)-sy
	aimDist := math.Hypot(dxAim, dyAim)
	ux, uy := 1.0, 0.0
	if aimDist > 0 {
		ux, uy = dxAim/aimDist, dyAim/aimDist
	}

	inShape := func(tx, ty, extraRadius float64) bool {
		dx, dy := tx-sx, ty-sy
		switch ev.Shape {
		case "cone":
			dist := math.Hypot(dx, dy)
			if dist > ev.Radius+extraRadius {
				return false
			}
			if dist == 0 {
				return true
			}
			dot := (dx*ux + dy*uy) / dist
			halfRad := (ev.AngleDeg * math.Pi / 180.0) / 2.0
			return dot >= math.Cos(halfRad)
		case "rect":
			along := dx*ux + dy*uy
			side := -dx*uy + dy*ux
			outX := math.Max(0, math.Max(-along, along-ev.Radius))
			outY := math.Max(0, math.Abs(side)-ev.HalfWidth)
			return math.Hypot(outX, outY) <= extraRadius
		default: // "circle"
			return math.Hypot(dx, dy) <= ev.Radius+extraRadius
		}
	}

	var totalLifesteal float64

	// 1. Check enemy players
	for memberID, state := range bs.States {
		if !state.Alive || state.Camp == ownerCamp || memberID == ownerID {
			continue
		}
		pos := positions[memberID]
		if pos == nil || !inShape(float64(pos.X), float64(pos.Y), HitboxRadius) {
			continue
		}
		hitPlayers = append(hitPlayers, memberID)

		var targetArmor float64
		armorParam := AttrPhysArmor
		if ev.School == "energy" {
			armorParam = AttrEnergyArmor
		}
		if cfg := GetTankConfig(state.TankID); cfg != nil {
			if ev.School == "energy" {
				targetArmor = cfg.Combat.EnergyDef
			} else {
				targetArmor = cfg.Combat.Armor
			}
		}
		hitRaw := raw
		hitPierce := pierce
		var critBonus float64
		if hasAttacker {
			atkParam := AttrPhysAtk
			pierceParam := AttrPhysPierce
			flatBuildATK := float64(attacker.BonusATK)
			flatBuildPierce := float64(attacker.BonusPierce)
			if ev.School == "energy" {
				atkParam = AttrEnergyAtk
				pierceParam = AttrEnergyPierce
				flatBuildATK = float64(attacker.BonusEnergyATK)
				flatBuildPierce = float64(attacker.BonusEnergyPierce)
			}
			hitRaw = (hitRaw+flatBuildATK)*(1+attacker.BonusPctATK+AttrBonusLocked(attacker, now, AttrAllAtk, atkParam)) + AttrFlatBonusLocked(attacker, now, AttrAllAtk, atkParam)
			hitPierce = (hitPierce+flatBuildPierce)*(1+AttrBonusLocked(attacker, now, AttrAllPierce, pierceParam)) + AttrFlatBonusLocked(attacker, now, AttrAllPierce, pierceParam)
			critBonus = attacker.CritRateBonus
		}
		defBonusPct := state.BonusPctArmor + AttrBonusLocked(state, now, AttrAllArmor, armorParam)
		defBonusFlat := AttrFlatBonusLocked(state, now, AttrAllArmor, armorParam)
		if ev.School == "energy" {
			defBonusFlat += float64(state.BonusEnergyArmor)
		} else {
			defBonusFlat += float64(state.BonusArmor)
		}
		reductions, incomingBonus := DamageModifiersLocked(state, ev.Basic, now)
		critChance := 0.15 + critBonus
		if critChance > 0.75 {
			critChance = 0.75
		}
		isCrit := ev.ForceCrit || (ev.Basic && ev.School != "true" && rand.Float64() < critChance)
		dmgF := CalculateDamage(DamageParams{
			Raw:           hitRaw,
			School:        ev.School,
			Pierce:        hitPierce,
			TargetArmor:   targetArmor,
			DefBonusPct:   defBonusPct,
			DefBonusFlat:  defBonusFlat,
			IncomingBonus: incomingBonus,
			Reductions:    reductions,
			Critical:      isCrit,
		})
		damage := int32(dmgF)
		if damage < 1 {
			damage = 1
		}
		var immune bool
		damage, immune = applyDefenseModifiers(state, damage, now, ev.School)
		if immune {
			continue
		}
		result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
			TargetID:   memberID,
			AttackerID: ownerID,
			Damage:     damage,
			IsSkill:    !ev.Basic,
		})

		hpBefore := state.HP
		shieldAbsorbed := int32(0)
		if state.Shield > 0 {
			if state.Shield >= damage {
				state.Shield -= damage
				shieldAbsorbed = damage
				damage = 0
			} else {
				shieldAbsorbed = state.Shield
				damage -= state.Shield
				state.Shield = 0
			}
			result.ShieldChanges = append(result.ShieldChanges, ShieldChangeEvent{
				ObjID:  memberID,
				Shield: state.Shield,
			})
		}

		state.HP -= damage
		if state.HP < 0 {
			state.HP = 0
		}
		hpLoss := hpBefore - state.HP
		if hasAttacker {
			attacker.DamageOut += shieldAbsorbed + hpLoss
			if hpLoss > 0 && attacker.Alive {
				vampPct := attacker.SkillLifesteal
				if ev.Basic {
					vampPct = attacker.BasicLifesteal
				}
				if vampHeal := LifestealAmount(hpLoss, vampPct); vampHeal > 0 {
					atkBefore := attacker.HP
					attacker.HP += vampHeal
					if attacker.HP > attacker.MaxHP {
						attacker.HP = attacker.MaxHP
					}
					if actualVamp := attacker.HP - atkBefore; actualVamp > 0 {
						result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: ownerID, HP: attacker.HP})
						result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: ownerID, Delta: actualVamp, CasterID: ownerID})
					}
				}
			}
		}
		state.DamageIn += shieldAbsorbed + hpLoss
		if ev.Lifesteal > 0 && hpLoss > 0 {
			totalLifesteal += float64(hpLoss) * ev.Lifesteal
		}

		result.HpChanges = append(result.HpChanges, HpChangeEvent{
			ObjID: memberID,
			HP:    state.HP,
		})
		hpDelta := state.HP - hpBefore
		if hpDelta != 0 || shieldAbsorbed > 0 {
			delta := hpDelta
			if shieldAbsorbed > 0 && delta == 0 {
				delta = -shieldAbsorbed
			}
			result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
				ObjID:    memberID,
				Delta:    delta,
				Crit:     isCrit,
				CasterID: ownerID,
			})
		}

		if state.HP <= 0 {
			state.Alive = false
			state.Deaths++
			elapsed := now - bs.StartTime
			state.RespawnAt = now + RespawnDelay(elapsed)
			ClearBuffsOnDeathLocked(state, memberID, &result)

			var killerCamp uint8
			if hasAttacker {
				attacker.Kills++
				killerCamp = attacker.Camp
				if bs.ModeType != 1 && bs.ModeType != 2 {
					bs.Scores[killerCamp]++
				}
			}
			result.Deaths = append(result.Deaths, DeathEvent{
				VictimID: memberID,
				KillerID: ownerID,
				SkillTpl: ev.Template,
				X:        pos.X,
				Y:        pos.Y,
			})
			winTarget := bs.WinTarget
			if winTarget <= 0 {
				winTarget = WinKills
			}
			if killerCamp != 0 && bs.ModeType != 1 && bs.ModeType != 2 && bs.Scores[killerCamp] >= winTarget {
				bs.Finished = true
				bs.Winner = killerCamp
				result.GameOver = true
				result.Winner = killerCamp
				result.Scores = bs.Scores
				result.ElapsedMS = int32(now - bs.StartTime)
			}
		}
	}

	// 2. Check destructible NPCs
	npcCrit := ev.ForceCrit || (ev.Basic && ev.School != "true" && rand.Float64() < 0.15)
	npcRaw := raw
	if npcCrit {
		npcRaw *= 2
	}
	for npcID, npc := range bs.NPCs {
		if !npc.Alive || (npc.Camp != 0 && npc.Camp == ownerCamp) {
			continue
		}
		halfW := float64(npc.Width) / 2.0
		if halfW <= 0 {
			halfW = 36
		}
		halfH := float64(npc.Height) / 2.0
		if halfH <= 0 {
			halfH = 36
		}
		npcRadius := math.Max(halfW, halfH)
		if !inShape(float64(npc.X), float64(npc.Y), npcRadius) {
			continue
		}
		var npcDmg int32
		if npc.Type == 3 || npc.Type == 4 || npc.Type == 6 {
			npcDmg = int32(npcRaw)
		} else {
			npcDmg = npc.MaxHP / 4
		}
		if npcDmg < 1 {
			npcDmg = 1
		}
		npc.HP -= npcDmg
		if npc.HP <= 0 {
			npc.HP = 0
			npc.Alive = false
		}
		result.HpChanges = append(result.HpChanges, HpChangeEvent{
			ObjID: npc.ID,
			HP:    npc.HP,
		})
		// Fly text for base/turret/repair box — skip destructible items (type 1)
		if npc.Type != 1 && npc.Type != 6 {
			result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
				ObjID:    npc.ID,
				Delta:    -npcDmg,
				Crit:     npcCrit,
				CasterID: ownerID,
			})
		}
		result.NPCDamages = append(result.NPCDamages, NPCDamageEvent{
			NpcID: npcID,
			HP:    npc.HP,
			Dead:  !npc.Alive,
			X:     npc.X,
			Y:     npc.Y,
		})
		if !npc.Alive {
			if bs.Mode.PveState != nil && npc.Camp == 2 {
				bs.Mode.PveState.OnNPCDeath(npc.ID, npc.Template)
			}
			result.RemovedObjects = append(result.RemovedObjects, npc.ID)
			if npc.Type == 1 {
				bs.SpawnDropAtLocked(npc.X, npc.Y, 0.30, &result)
			}
			if npc.Type == 6 && npc.RepairTarget != 0 {
				result.Buffs = append(result.Buffs, BuffEvent{
					Remove: true, TargetID: npc.RepairTarget, InstID: 10,
				})
				npc.RepairTarget = 0
				npc.RepairTicksLeft = 0
			}
			if npc.Type == 3 && (npc.Camp == 1 || npc.Camp == 2) {
				winner := uint8(3 - npc.Camp)
				bs.Finished = true
				bs.Winner = winner
				result.GameOver = true
				result.Winner = winner
				result.Scores = bs.Scores
				result.ElapsedMS = int32(now - bs.StartTime)
			}
		}
	}

	// 3. Apply lifesteal heal to attacker
	if hasAttacker && attacker.Alive && totalLifesteal >= 1 {
		heal := int32(math.Round(totalLifesteal))
		hpBefore := attacker.HP
		attacker.HP += heal
		if attacker.HP > attacker.MaxHP {
			attacker.HP = attacker.MaxHP
		}
		actualHeal := attacker.HP - hpBefore
		if actualHeal > 0 {
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: ownerID,
				HP:    attacker.HP,
			})
			result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
				ObjID:    ownerID,
				Delta:    actualHeal,
				Crit:     false,
				CasterID: ownerID,
			})
		}
	}

	// 4. Apply HealMissingPct: heal caster by % of missing HP per target hit
	// In-game (Lu Bu E recast): "mỗi mục tiêu trúng phải hồi máu bằng 15% máu đã mất"
	if ev.HealMissingPct > 0 && hasAttacker && attacker.Alive && len(hitPlayers) > 0 {
		missingHP := attacker.MaxHP - attacker.HP
		if missingHP > 0 {
			healPerHit := int32(math.Round(float64(missingHP) * ev.HealMissingPct))
			totalHeal := healPerHit * int32(len(hitPlayers))
			if totalHeal > 0 {
				hpBefore := attacker.HP
				attacker.HP += totalHeal
				if attacker.HP > attacker.MaxHP {
					attacker.HP = attacker.MaxHP
				}
				actualHeal := attacker.HP - hpBefore
				if actualHeal > 0 {
					result.HpChanges = append(result.HpChanges, HpChangeEvent{
						ObjID: ownerID,
						HP:    attacker.HP,
					})
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
						ObjID:    ownerID,
						Delta:    actualHeal,
						Crit:     false,
						CasterID: ownerID,
					})
				}
			}
		}
	}

	return result, hitPlayers
}

// tickFlags updates capture progress and periodic occupy scoring (occupy_rules.py).
