package game

import (
	"math"
	"math/rand"
)

func (s *MemberState) aoeBaseRaw(power, mult float64, school string, now int64) float64 {
	if s == nil || school == "true" {
		return power * mult
	}
	atkParam := AttrPhysAtk
	flatBuildATK := float64(s.BonusATK)
	if school == "energy" {
		atkParam = AttrEnergyAtk
		flatBuildATK = float64(s.BonusEnergyATK)
	}
	effAtk := (power+flatBuildATK)*(1+s.BonusPctATK+AttrBonusLocked(s, now, AttrAllAtk, atkParam)) + AttrFlatBonusLocked(s, now, AttrAllAtk, atkParam)
	return effAtk * mult
}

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
		if cfg := attacker.tankConfig(); cfg != nil {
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
	if ev.NoDamage {
		mult = 0
	} else if mult <= 0 {
		mult = 1.0
	}
	raw := power * mult
	if hasAttacker && !ev.NoDamage && ev.TargetMissingPct == 0 && ev.TargetCurrentPct == 0 {
		raw = attacker.aoeBaseRaw(power, mult, ev.School, now)
	}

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
	var hpLossHits int

	// 1. Check enemy players
	for memberID, state := range bs.States {
		if !state.Alive || state.Camp == ownerCamp || memberID == ownerID {
			continue
		}
		if ev.HitSet != nil && ev.HitSet[memberID] {
			continue
		}
		if ev.TargetID != 0 && memberID != ev.TargetID {
			continue
		}
		if ev.ExcludeTargetID != 0 && memberID == ev.ExcludeTargetID {
			continue
		}
		pos := positions[memberID]
		if ev.TargetID == 0 && (pos == nil || !inShape(float64(pos.X), float64(pos.Y), HitboxRadius)) {
			continue
		}
		if ev.HitSet != nil {
			ev.HitSet[memberID] = true
		}
		if !ev.RequireHPLossForCallback {
			hitPlayers = append(hitPlayers, memberID)
		}

		var targetArmor float64
		armorParam := AttrPhysArmor
		if ev.School == "energy" {
			armorParam = AttrEnergyArmor
		}
		if cfg := state.tankConfig(); cfg != nil {
			if ev.School == "energy" {
				targetArmor = cfg.Combat.EnergyDef
			} else {
				targetArmor = cfg.Combat.Armor
			}
		}
		hitRaw := raw
		if ev.TargetMissingPct > 0 {
			missing := state.MaxHP - state.HP
			if missing < 0 {
				missing = 0
			}
			hitRaw = float64(missing) * ev.TargetMissingPct
		} else if ev.TargetCurrentPct > 0 {
			hitRaw = float64(state.HP) * ev.TargetCurrentPct
		}
		if ev.MarkBuff != 0 && ev.MarkBonusMult > 0 {
			for _, b := range state.ActiveBuffs {
				if b.TemplateID == ev.MarkBuff && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
					hitRaw *= ev.MarkBonusMult
					break
				}
			}
		}
		if ev.LowHPThreshold > 0 && ev.LowHPBonusMult > 0 && state.MaxHP > 0 && float64(state.HP) <= float64(state.MaxHP)*ev.LowHPThreshold {
			hitRaw *= ev.LowHPBonusMult
		}
		executeNow := ev.ExecuteMaxHPPct > 0 && (ev.ExecuteTargetID == 0 || ev.ExecuteTargetID == memberID) && state.MaxHP > 0 && float64(state.HP) <= float64(state.MaxHP)*ev.ExecuteMaxHPPct
		hitPierce := pierce
		var critBonus, armorReduction float64
		if hasAttacker {
			pierceParam := AttrPhysPierce
			flatBuildPierce := float64(attacker.BonusPierce)
			if ev.School == "energy" {
				pierceParam = AttrEnergyPierce
				flatBuildPierce = float64(attacker.BonusEnergyPierce)
			}
			hitPierce = (hitPierce+flatBuildPierce)*(1+AttrBonusLocked(attacker, now, AttrAllPierce, pierceParam)) + AttrFlatBonusLocked(attacker, now, AttrAllPierce, pierceParam)
			critBonus = attacker.CritRateBonus
			if ev.School != "energy" && ev.School != "true" {
				armorReduction = math.Max(0, math.Min(1, AttrBonusLocked(attacker, now, AttrPhysArmorIgnorePct)))
			}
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
		var damage int32
		var isCrit bool
		var immune bool
		if ev.NoDamage {
			immune = state.DamageImmuneUntil > now
		} else {
			isCrit = ev.ForceCrit || (ev.Basic && ev.School != "true" && rand.Float64() < critChance)
			dmgF := CalculateDamage(DamageParams{
				Raw:            hitRaw,
				School:         ev.School,
				Pierce:         hitPierce,
				TargetArmor:    targetArmor,
				DefBonusPct:    defBonusPct,
				DefBonusFlat:   defBonusFlat,
				ArmorReduction: armorReduction,
				InverseArmor:   hasAttacker && attacker.TankID == 10000078 && ev.School == "physical",
				IncomingBonus:  incomingBonus,
				Reductions:     reductions,
				Critical:       isCrit,
				CritMultiplier: ev.CritMultiplier,
			})
			damage = int32(dmgF)
			if damage < 1 {
				damage = 1
			}
			damage, immune = applyDefenseModifiers(state, damage, now, ev.School)
			if !immune && absorbSkillDamageToHeal(state, memberID, damage, !ev.Basic, now, &result) {
				immune = true
			}
		}
		if immune {
			continue
		}
		if ev.StripEnemyDefenses && state.ActiveBuffs != nil {
			for id, b := range state.ActiveBuffs {
				if b.ExpiresAt > 0 && now >= b.ExpiresAt {
					continue
				}
				isDefBuff := b.EffectType == BuffEffectDmgReduce || b.EffectType == 44 ||
					(b.EffectType == BuffEffectAttrMod &&
						(((b.TypeParam == AttrAllArmor || b.TypeParam == AttrPhysArmor || b.TypeParam == AttrEnergyArmor) && b.EffectValA > 0) ||
							((b.TypeParam == AttrDmgTaken || b.TypeParam == AttrSkillDmgTaken) && b.EffectValA < 0)))
				if isDefBuff {
					delete(state.ActiveBuffs, id)
					result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, InstID: b.InstID})
				}
			}
		}
		if ev.PushTargets {
			if !isCCImmuneLocked(state, now) {
				destX, destY := ev.PushDestX, ev.PushDestY
				if ev.PushDist > 0 {
					endX := pos.X + (ev.DestX - ev.StartX)
					endY := pos.Y + (ev.DestY - ev.StartY)
					destX, destY = Aimed(pos.X, pos.Y, endX, endY, ev.PushDist, true)
				} else if ev.PushMaxDist > 0 {
					destX, destY = Aimed(pos.X, pos.Y, ev.PushDestX, ev.PushDestY, ev.PushMaxDist, false)
				} else if ev.PushStopDist > 0 {
					d := math.Hypot(float64(pos.X-ev.PushDestX), float64(pos.Y-ev.PushDestY))
					if d > ev.PushStopDist && d > 0 {
						ratio := ev.PushStopDist / d
						destX = int16(math.Round(float64(ev.PushDestX) + float64(pos.X-ev.PushDestX)*ratio))
						destY = int16(math.Round(float64(ev.PushDestY) + float64(pos.Y-ev.PushDestY)*ratio))
					} else {
						destX, destY = pos.X, pos.Y
					}
				}
				px, py := ClipTankMotion(bs.MoveWalls, pos.X, pos.Y, destX, destY, bs.MapBounds)
				if ev.WallSlamMissingPct > 0 && (px != destX || py != destY) {
					if ev.WallSlamDelayed {
						slamDur := int64(20)
						if ev.PushSpeed > 0 {
							sDist := math.Hypot(float64(px-pos.X), float64(py-pos.Y))
							slamDur = int64(math.Round(sDist * 1000.0 / float64(ev.PushSpeed)))
							if slamDur < 20 {
								slamDur = 20
							}
						}
						bs.PendingWallSlams = append(bs.PendingWallSlams, PendingWallSlam{
							TriggerAt:  now + slamDur,
							TargetID:   memberID,
							AttackerID: ownerID,
							SkillID:    ev.Template,
							MissingPct: ev.WallSlamMissingPct,
							BuffID:     ev.WallSlamBuff,
						})
					} else {
						estHP := state.HP - damage
						if estHP < 0 {
							estHP = 0
						}
						if estHP < state.MaxHP {
							slamRaw := float64(state.MaxHP-estHP) * ev.WallSlamMissingPct
							if slamDmg, slamImmune := calculatePhysicalRawDamageLocked(attacker, state, slamRaw, now); !slamImmune && slamDmg > 0 {
								damage += slamDmg
							}
						}
						if ev.WallSlamBuff > 0 {
							bs.applyBuffLocked(BuffEvent{TargetID: memberID, TemplateID: ev.WallSlamBuff, InstID: ev.WallSlamBuff}, ownerID, now)
						}
					}
				}
				if nav := bs.BotNav[memberID]; nav != nil {
					if ev.PushSpeed > 0 {
						pDist := math.Hypot(float64(px-pos.X), float64(py-pos.Y))
						pDur := int64(math.Round(pDist * 1000.0 / float64(ev.PushSpeed)))
						if pDur < 20 {
							pDur = 20
						}
						nav.FloatX, nav.FloatY = float64(pos.X), float64(pos.Y)
						nav.MotionStartX, nav.MotionStartY = pos.X, pos.Y
						nav.MotionDestX, nav.MotionDestY = px, py
						nav.MotionStartAt = now
						nav.MotionEndAt = now + pDur
						nav.Moving = true
					} else {
						nav.FloatX, nav.FloatY = float64(px), float64(py)
						nav.MotionStartX, nav.MotionStartY = px, py
						nav.MotionDestX, nav.MotionDestY = px, py
						nav.MotionStartAt = now
						nav.MotionEndAt = now
						nav.Moving = false
					}
				}
				result.Moves = append(result.Moves, MoveEvent{
					TargetID: memberID,
					DestX:    px,
					DestY:    py,
					Speed:    ev.PushSpeed,
					MoveType: ev.PushMoveType,
				})
			}
		}
		if !ev.NoDamage && executeNow {
			damage = state.HP
			if damage < 1 {
				damage = 1
			}
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:   memberID,
				AttackerID: ownerID,
				Damage:     damage,
				School:     ev.School,
				IsSkill:    !ev.Basic,
			})
			hpBefore := state.HP
			state.HP = 0
			hpLoss := hpBefore
			bs.recordAssistDamageLocked(memberID, ownerID, hpLoss, now)
			if hasAttacker {
				attacker.DamageOut += hpLoss
			}
			state.DamageIn += hpLoss
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: memberID,
				HP:    0,
			})
			if hpLoss > 0 {
				result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
					ObjID:    memberID,
					Delta:    -hpLoss,
					Crit:     false,
					CasterID: ownerID,
				})
			}
			if checkDeathRescueLocked(state, memberID, now, &result) {
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].Rescued = true
				}
			} else {
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].Killed = true
				}
				bs.handlePlayerKillDeathLocked(memberID, ownerID, ev.Template, pos.X, pos.Y, now, false, &result)
			}
		} else if !ev.NoDamage && damage > 0 {
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:   memberID,
				AttackerID: ownerID,
				Damage:     damage,
				School:     ev.School,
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
				if shieldAbsorbed > 0 && state.Shield == 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].ShieldBroken = true
					}
					result.Buffs = append(result.Buffs, ClearCaptainShieldBuffsLocked(state, memberID)...)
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
			if hpLoss > 0 {
				hpLossHits++
				if ev.RequireHPLossForCallback {
					hitPlayers = append(hitPlayers, memberID)
				}
			}
			bs.recordAssistDamageLocked(memberID, ownerID, hpLoss, now)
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
				if checkDeathRescueLocked(state, memberID, now, &result) {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].Rescued = true
					}
				} else {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].Killed = true
					}
					bs.handlePlayerKillDeathLocked(memberID, ownerID, ev.Template, pos.X, pos.Y, now, false, &result)
				}
			}
		}
	}

	// 2. Check destructible NPCs
	npcCrit := ev.ForceCrit || (ev.Basic && ev.School != "true" && rand.Float64() < 0.15)
	npcRaw := raw
	if npcCrit {
		cm := ev.CritMultiplier
		if cm <= 0 {
			cm = DefaultCritMultiplier
		}
		npcRaw *= cm
	}
	for npcID, npc := range bs.NPCs {
		if !npc.Alive || (npc.Camp != 0 && npc.Camp == ownerCamp) {
			continue
		}
		isStructure := npc.Template == 20006 || npc.Template == 20017 || npc.Template == 353201 || (bs.Mode.PveState == nil && (npc.Type == 3 || npc.Type == 4))
		if ev.SkipStructures && isStructure {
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
			dmgF := npcRaw
			if ev.StructureDmgMult > 0 && isStructure {
				dmgF *= ev.StructureDmgMult
			}
			if ev.MinionDmgMult > 0 && npc.Type == 6 {
				dmgF *= ev.MinionDmgMult
			}
			npcDmg = int32(dmgF)
		} else {
			npcDmg = npc.MaxHP / 4
		}
		if npcDmg < 1 {
			npcDmg = 1
		}
		npcHPBefore := npc.HP
		npc.HP -= npcDmg
		if npc.HP <= 0 {
			npc.HP = 0
			npc.Alive = false
			if npcHPBefore > 0 {
				bs.rewardNPCDeathLocked(ownerID, npc, &result)
			}
		}
		if ev.Lifesteal > 0 && npcHPBefore > npc.HP {
			if ev.NPCLifesteal {
				totalLifesteal += float64(npcHPBefore-npc.HP) * ev.Lifesteal
			} else if ev.NonTankLifestealHalf {
				totalLifesteal += float64(npcHPBefore-npc.HP) * ev.Lifesteal * 0.5
			}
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
			if attacker.TankID == 10000067 {
				bf := BuffEvent{TargetID: ownerID, CasterID: ownerID, TemplateID: 342120, InstID: 342120, Stacks: 1, DurationMS: 700}
				bs.applyBuffLocked(bf, ownerID, now)
				result.Buffs = append(result.Buffs, bf)
			}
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

	// 5. Apply HealPowerMult: heal caster by power * HealPowerMult per enemy that lost HP
	if ev.HealPowerMult > 0 && hasAttacker && attacker.Alive && hpLossHits > 0 {
		woundMult := 1.0
		for _, r := range WoundReductionsLocked(attacker, now) {
			woundMult *= (1.0 - r)
		}
		healPerHit := power * ev.HealPowerMult * woundMult
		totalHeal := int32(math.Round(healPerHit * float64(hpLossHits)))
		if totalHeal > 0 {
			hpBefore := attacker.HP
			attacker.HP += totalHeal
			if attacker.HP > attacker.MaxHP {
				attacker.HP = attacker.MaxHP
			}
			if actualHeal := attacker.HP - hpBefore; actualHeal > 0 {
				result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: ownerID, HP: attacker.HP})
				result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: ownerID, Delta: actualHeal, CasterID: ownerID})
			}
		}
	}

	// 6. Apply AllyHealMult & AllyBuffs to living allies (including caster) inside shape
	if ev.AllyHealMult > 0 || len(ev.AllyBuffs) > 0 {
		for memberID, state := range bs.States {
			if !state.Alive || state.Camp != ownerCamp {
				continue
			}
			if ev.TargetID != 0 && memberID != ev.TargetID {
				continue
			}
			pos := positions[memberID]
			if pos == nil || !inShape(float64(pos.X), float64(pos.Y), HitboxRadius) {
				continue
			}
			if ev.AllyHealMult > 0 {
				woundMult := 1.0
				for _, r := range WoundReductionsLocked(state, now) {
					woundMult *= (1.0 - r)
				}
				heal := int32(math.Round(power * ev.AllyHealMult * woundMult))
				if heal > 0 {
					hpBefore := state.HP
					state.HP += heal
					if state.HP > state.MaxHP {
						state.HP = state.MaxHP
					}
					if actualHeal := state.HP - hpBefore; actualHeal > 0 {
						result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
						result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: actualHeal, CasterID: ownerID})
					}
				}
			}
			for _, bid := range ev.AllyBuffs {
				if ok, instID, stacks := bs.applyBuffLocked(BuffEvent{TargetID: memberID, TemplateID: bid, InstID: bid, Stacks: 1}, ownerID, now); ok {
					var dur uint32
					if tpl, hasTpl := GetBuffTemplate(bid); hasTpl && tpl.PersistTime > 0 {
						dur = uint32(tpl.PersistTime)
					}
					result.Buffs = append(result.Buffs, BuffEvent{
						TargetID:   memberID,
						CasterID:   ownerID,
						TemplateID: bid,
						InstID:     instID,
						Stacks:     stacks,
						DurationMS: dur,
					})
				}
			}
		}
	}

	return result, hitPlayers
}

// tickFlags updates capture progress and periodic occupy scoring (occupy_rules.py).
