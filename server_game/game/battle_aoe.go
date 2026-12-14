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
	if school != "energy" {
		effAtk += AttrLoanFlatBonusLocked(s, now, AttrAllAtk)
	}
	if effAtk < 0 {
		effAtk = 0
	}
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
	if ev.RawOverride > 0 {
		raw = ev.RawOverride
	} else if hasAttacker && !ev.NoDamage && ev.TargetMissingPct == 0 && ev.TargetCurrentPct == 0 {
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
	var activeWater []WallRect
	if ev.BlockedByDynamicWater {
		for _, dw := range bs.MapFeat.DynamicWalls {
			if dw.ExpiresAt > now {
				activeWater = append(activeWater, dw.Rect)
			}
		}
	}
	splitDiv := 1.0
	if ev.SplitByHitCount {
		splitCount := 0
		for memberID, state := range bs.States {
			if !state.Alive || state.Camp == ownerCamp || memberID == ownerID {
				continue
			}
			if isAreaExiledOrStasisLocked(state, now) || hasActiveBuffTemplateLocked(state, 316107, now) {
				continue
			}
			if ev.HitSet != nil && ev.HitSet[memberID] {
				continue
			}
			if ev.TargetID != 0 && memberID != ev.TargetID {
				continue
			}
			if ev.RequireTargetBuff != 0 {
				hasReq := false
				if state.ActiveBuffs != nil {
					for _, ab := range state.ActiveBuffs {
						if ab.TemplateID == ev.RequireTargetBuff && (ev.RequireTargetBuffCaster == 0 || ab.CasterID == ev.RequireTargetBuffCaster) && (ab.ExpiresAt == 0 || now < ab.ExpiresAt) {
							hasReq = true
							break
						}
					}
				}
				if !hasReq {
					continue
				}
			}
			if ev.ExcludeTargetID != 0 && memberID == ev.ExcludeTargetID {
				continue
			}
			pos := positions[memberID]
			playerPad := HitboxRadius
			if ev.ExactCenter {
				playerPad = 0
			}
			if ev.TargetID == 0 && (pos == nil || !inShape(float64(pos.X), float64(pos.Y), playerPad)) {
				continue
			}
			if len(activeWater) > 0 && pos != nil {
				if blocked, frac := SegmentHitsWall(activeWater, sx, sy, float64(pos.X), float64(pos.Y)); blocked && frac <= 1.0 {
					continue
				}
			}
			splitCount++
		}
		if !ev.SkipNPCs {
			for npcID, npc := range bs.NPCs {
				if !npc.Alive || npc.DamageImmune || npc.Untargetable || npc.MaxHP < 0 || (npc.Camp != 0 && npc.Camp == ownerCamp) || bs.isBaseLockedByTurretsLocked(npc) {
					continue
				}
				if ev.HitSet != nil && ev.HitSet[npcID] {
					continue
				}
				if ev.TargetID != 0 && npcID != ev.TargetID {
					continue
				}
				if ev.ExcludeTargetID != 0 && npcID == ev.ExcludeTargetID {
					continue
				}
				if ev.TargetID == 0 && !ev.Basic && !bs.Mode.IsPve && bs.Mode.PveState == nil && npc.PvpKind == "" && (npc.Type == 1 || npc.Type == 5 || npc.Type == 6) {
					continue
				}
				isStructure := bs.isStructureNPCLocked(npc)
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
				if ev.ExactCenter {
					npcRadius = 0
				}
				if ev.TargetID == 0 && !inShape(float64(npc.X), float64(npc.Y), npcRadius) {
					continue
				}
				if len(activeWater) > 0 {
					if blocked, frac := SegmentHitsWall(activeWater, sx, sy, float64(npc.X), float64(npc.Y)); blocked && frac <= 1.0 {
						continue
					}
				}
				splitCount++
			}
		}
		if splitCount > 1 {
			splitDiv = float64(splitCount)
			raw /= splitDiv
		}
	}

	// 1. Check enemy players
	for memberID, state := range bs.States {
		if !state.Alive || state.Camp == ownerCamp || memberID == ownerID {
			continue
		}
		if isAreaExiledOrStasisLocked(state, now) || hasActiveBuffTemplateLocked(state, 316107, now) {
			continue
		}
		if ev.HitSet != nil && ev.HitSet[memberID] {
			continue
		}
		if ev.TargetID != 0 && memberID != ev.TargetID {
			continue
		}
		if ev.RequireTargetBuff != 0 {
			hasReq := false
			if state.ActiveBuffs != nil {
				for _, ab := range state.ActiveBuffs {
					if ab.TemplateID == ev.RequireTargetBuff && (ev.RequireTargetBuffCaster == 0 || ab.CasterID == ev.RequireTargetBuffCaster) && (ab.ExpiresAt == 0 || now < ab.ExpiresAt) {
						hasReq = true
						break
					}
				}
			}
			if !hasReq {
				continue
			}
		}
		if ev.ExcludeTargetID != 0 && memberID == ev.ExcludeTargetID {
			continue
		}
		pos := positions[memberID]
		playerPad := HitboxRadius
		if ev.ExactCenter {
			playerPad = 0
		}
		if ev.TargetID == 0 && (pos == nil || !inShape(float64(pos.X), float64(pos.Y), playerPad)) {
			continue
		}
		if ev.MinRadius > 0 && ev.TargetID == 0 && pos != nil && math.Hypot(float64(pos.X)-sx, float64(pos.Y)-sy) <= ev.MinRadius {
			continue
		}
		if len(activeWater) > 0 && pos != nil {
			if blocked, frac := SegmentHitsWall(activeWater, sx, sy, float64(pos.X), float64(pos.Y)); blocked && frac <= 1.0 {
				continue
			}
		}
		if ev.HitSet != nil {
			ev.HitSet[memberID] = true
		}
		for _, preID := range ev.PreHitBuffs {
			bf := BuffEvent{TargetID: memberID, CasterID: ownerID, TemplateID: preID, InstID: preID, Stacks: 1}
			if applied, instID, stacks := bs.applyBuffLocked(bf, ownerID, now); applied {
				var dur uint32
				if tpl, ok := GetBuffTemplate(preID); ok && tpl.PersistTime > 0 {
					dur = uint32(tpl.PersistTime)
				}
				result.Buffs = append(result.Buffs, BuffEvent{
					TargetID:   memberID,
					CasterID:   ownerID,
					TemplateID: preID,
					InstID:     instID,
					Stacks:     stacks,
					DurationMS: dur,
				})
			}
		}
		if !ev.RequireHPLossForCallback {
			hitPlayers = append(hitPlayers, memberID)
		}

		preHitHP := state.HP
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
			hitRaw = float64(missing) * ev.TargetMissingPct / splitDiv
		} else if ev.TargetCurrentPct > 0 {
			hitRaw = float64(state.HP) * ev.TargetCurrentPct / splitDiv
		} else if ev.TargetMaxHPPct > 0 {
			hitRaw = float64(state.MaxHP) * ev.TargetMaxHPPct / splitDiv
		}
		if ev.AddTargetMaxHPPct > 0 {
			hitRaw += float64(state.MaxHP) * ev.AddTargetMaxHPPct / splitDiv
		}
		if ev.EdgeFalloff > 0 && ev.Radius > 0 && pos != nil {
			d := math.Hypot(float64(pos.X)-sx, float64(pos.Y)-sy)
			f := 1.0 - ev.EdgeFalloff*(d/float64(ev.Radius))
			if f < 0 {
				f = 0
			}
			hitRaw *= f
		}
		markFactor := 1.0
		hasMark := false
		if ev.MarkBuff != 0 && (ev.MarkBonusMult > 0 || ev.MarkBonusPerStack > 0 || ev.MarkTrueMaxHPPct > 0) {
			for _, b := range state.ActiveBuffs {
				if b.TemplateID == ev.MarkBuff && (!ev.MarkRequireCaster || b.CasterID == ownerID) && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
					hasMark = true
					if ev.MarkBonusPerStack > 0 {
						st := b.Stacks
						if st < 1 {
							st = 1
						}
						markFactor = 1.0 + ev.MarkBonusPerStack*float64(st)
					} else if ev.MarkBonusMult > 0 {
						markFactor = ev.MarkBonusMult
					}
					hitRaw *= markFactor
					break
				}
			}
		}
		if ev.StunnedOrThrownMult > 0 {
			if hasActiveEffectLocked(state, BuffEffectStun, now) || (ev.StunnedOrThrownBuff != 0 && hasActiveBuffTemplateLocked(state, ev.StunnedOrThrownBuff, now)) {
				hitRaw *= ev.StunnedOrThrownMult
			}
		}
		if ev.LowHPThreshold > 0 && ev.LowHPBonusMult > 0 && state.MaxHP > 0 && float64(state.HP) <= float64(state.MaxHP)*ev.LowHPThreshold {
			hitRaw *= ev.LowHPBonusMult
		}
		executeNow := ev.ExecuteMaxHPPct > 0 && (ev.ExecuteTargetID == 0 || ev.ExecuteTargetID == memberID) && state.MaxHP > 0 && float64(state.HP) <= float64(state.MaxHP)*ev.ExecuteMaxHPPct
		hitPierce := pierce
		var critBonus, critDmgMod, armorReduction, penetrationPct float64
		if hasAttacker {
			pierceParam := AttrPhysPierce
			flatBuildPierce := float64(attacker.BonusPierce)
			if ev.School == "energy" {
				pierceParam = AttrEnergyPierce
				flatBuildPierce = float64(attacker.BonusEnergyPierce)
			}
			hitPierce = (hitPierce+flatBuildPierce)*(1+AttrBonusLocked(attacker, now, AttrAllPierce, pierceParam)) + AttrFlatBonusLocked(attacker, now, AttrAllPierce, pierceParam)
			critBonus = attackerCritChanceLocked(attacker, now)
			critDmgMod = AttrBonusLocked(attacker, now, AttrCritDamage)
			penetrationPct = math.Max(0, math.Min(1, AttrBonusLocked(attacker, now, AttrArmorPenPct)))
			if ev.School != "energy" && ev.School != "true" {
				armorReduction = math.Max(0, math.Min(1, AttrBonusLocked(attacker, now, AttrPhysArmorIgnorePct)))
			}
		}
		if ev.IgnoreArmor {
			penetrationPct = 1.0
		}
		defBonusPct := state.BonusPctArmor + AttrBonusLocked(state, now, AttrAllArmor, armorParam)
		defBonusFlat := AttrFlatBonusLocked(state, now, AttrAllArmor, armorParam)
		if ev.School == "energy" {
			defBonusFlat += float64(state.BonusEnergyArmor)
		} else {
			defBonusFlat += float64(state.BonusArmor)
			if ev.School != "true" {
				defBonusFlat += AttrLoanFlatBonusLocked(state, now, AttrAllArmor)
			}
		}
		reductions, incomingBonus := DamageModifiersLocked(state, ev.Basic, now)
		if hasAttacker {
			if atkRed := AttackerDamageReductionsLocked(attacker, memberID, now); len(atkRed) > 0 {
				reductions = append(reductions, atkRed...)
			}
		}
		critChance := critBonus
		if critChance > 1.0 {
			critChance = 1.0
		}
		critMult := ev.CritMultiplier
		if critMult <= 0 {
			critMult = DefaultCritMultiplier + critDmgMod
			if critMult < 1.0 {
				critMult = 1.0
			}
		}
		var damage int32
		var isCrit bool
		var immune bool
		var primaryImmune bool
		if ev.NoDamage {
			immune = state.DamageImmuneUntil > now
		} else {
			isCrit = ev.ForceCrit || (ev.Basic && ev.School != "true" && critChance > 0 && rand.Float64() < critChance)
			dmgF := CalculateDamage(DamageParams{
				Raw:            hitRaw,
				School:         ev.School,
				Pierce:         hitPierce,
				PenetrationPct: penetrationPct,
				TargetArmor:    targetArmor,
				DefBonusPct:    defBonusPct,
				DefBonusFlat:   defBonusFlat,
				ArmorReduction: armorReduction,
				InverseArmor:   hasAttacker && attacker.TankID == 10000078 && ev.School == "physical",
				IncomingBonus:  incomingBonus,
				Reductions:     reductions,
				Critical:       isCrit,
				CritMultiplier: critMult,
			})
			damage = int32(dmgF)
			if damage < 1 {
				damage = 1
			}
			damage, immune = applyDefenseModifiersEx(attacker, state, damage, now, ev.School, ev.Basic)
			if !immune && ev.MinSwapOffset > 0 && damage > 0 {
				if damage <= ev.MinSwapOffset {
					damage = 0
				} else {
					damage -= ev.MinSwapOffset
				}
			}
			if !immune && damage > 0 && absorbSkillDamageToHeal(state, memberID, damage, !ev.Basic, now, &result) {
				immune = true
			}
			if !immune && damage > 0 && bs.checkPreDamageBlockLocked(state, memberID, ownerID, ev.Basic, ev.Periodic, ev.School, damage, now, &result) {
				immune = true
				if !ev.RequireHPLossForCallback && len(hitPlayers) > 0 && hitPlayers[len(hitPlayers)-1] == memberID {
					hitPlayers = hitPlayers[:len(hitPlayers)-1]
				}
			}
		}
		allowExtraOnly := immune && ev.ExtraTrueMissingPct > 0 && !ev.NoDamage && now >= state.DamageImmuneUntil && !IsSchoolImmuneLocked(state, "true", now) && IsSchoolImmuneLocked(state, ev.School, now)
		if immune && !allowExtraOnly {
			continue
		}
		primaryImmune = immune
		if ev.StripUnstoppable && state.ActiveBuffs != nil {
			for id, b := range state.ActiveBuffs {
				if b.ExpiresAt > 0 && now >= b.ExpiresAt {
					continue
				}
				if b.EffectType == BuffEffectUnstoppable || b.EffectType == 21 {
					delete(state.ActiveBuffs, id)
					result.Buffs = append(result.Buffs, BuffEvent{
						Remove:     true,
						TargetID:   memberID,
						TemplateID: b.TemplateID,
						InstID:     b.InstID,
					})
				}
			}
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
		if len(ev.RemoveOnHitBuffs) > 0 && state.ActiveBuffs != nil {
			for _, rid := range ev.RemoveOnHitBuffs {
				if b, ok := state.ActiveBuffs[rid]; ok {
					delete(state.ActiveBuffs, rid)
					result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: b.TemplateID, InstID: b.InstID})
				}
			}
		}
		if ev.PushTargets {
			if !isCCImmuneLocked(state, now) {
				destX, destY := ev.PushDestX, ev.PushDestY
				if ev.PushDist > 0 {
					if ev.PushRadial || (ev.StartX == ev.DestX && ev.StartY == ev.DestY) {
						if pos.X == ev.StartX && pos.Y == ev.StartY {
							destX, destY = pos.X+ev.PushDist, pos.Y
						} else {
							radialDist := math.Hypot(float64(pos.X-ev.StartX), float64(pos.Y-ev.StartY)) + float64(ev.PushDist)
							destX, destY = Aimed(ev.StartX, ev.StartY, pos.X, pos.Y, int16(math.Round(radialDist)), true)
						}
					} else {
						endX := pos.X + (ev.DestX - ev.StartX)
						endY := pos.Y + (ev.DestY - ev.StartY)
						destX, destY = Aimed(pos.X, pos.Y, endX, endY, ev.PushDist, true)
					}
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
				var px, py int16
				if ev.PushOverWalls {
					solidWalls := bs.Walls
					if len(solidWalls) == 0 {
						solidWalls = bs.MoveWalls
					}
					_, dashWalls := bs.skillWallsSnapshotLocked(now)
					landWalls := dashWalls
					if len(landWalls) == 0 {
						landWalls = bs.MoveWalls
					}
					maxSpan := ev.PushThrowMaxSpan
					if maxSpan <= 0 {
						maxSpan = DefaultMaxThrowWallSpan
					}
					px, py, _ = ClearThrowLanding(solidWalls, landWalls, pos.X, pos.Y, destX, destY, bs.MapBounds, maxSpan)
				} else {
					px, py = ClipTankMotion(bs.MoveWalls, pos.X, pos.Y, destX, destY, bs.MapBounds)
				}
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
				pushSpeed := ev.PushSpeed
				pDist := math.Hypot(float64(px-pos.X), float64(py-pos.Y))
				if ev.PushThrowDurationMS > 0 {
					if pDist > 0 {
						pushSpeed = int16(math.Max(1, math.Round(pDist*1000.0/float64(ev.PushThrowDurationMS))))
					} else {
						pushSpeed = 0
					}
				}
				if nav := bs.BotNav[memberID]; nav != nil {
					if pushSpeed > 0 && pDist > 0 {
						pDur := int64(ev.PushThrowDurationMS)
						if pDur <= 0 {
							pDur = int64(math.Round(pDist * 1000.0 / float64(pushSpeed)))
							if pDur < 20 {
								pDur = 20
							}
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
					TargetID:        memberID,
					FromX:           pos.X,
					FromY:           pos.Y,
					DestX:           px,
					DestY:           py,
					Speed:           pushSpeed,
					MoveType:        ev.PushMoveType,
					UseThrowPacket:  ev.PushUseThrowPacket,
					ThrowDurationMS: ev.PushThrowDurationMS,
					ThrowType:       ev.PushThrowType,
				})
				if ev.PushBuff > 0 {
					bf := BuffEvent{TargetID: memberID, CasterID: ownerID, TemplateID: ev.PushBuff, InstID: ev.PushBuff, Stacks: 1}
					if applied, _, stacks := bs.applyBuffLocked(bf, ownerID, now); applied {
						var dur uint32
						if tpl, ok := GetBuffTemplate(ev.PushBuff); ok && tpl.PersistTime > 0 {
							dur = uint32(tpl.PersistTime)
						}
						result.Buffs = append(result.Buffs, BuffEvent{
							TargetID:   memberID,
							CasterID:   ownerID,
							TemplateID: ev.PushBuff,
							InstID:     ev.PushBuff,
							Stacks:     stacks,
							DurationMS: dur,
						})
					}
				}
			}
		}
		rescuedOnPrimary := false
		var targetActualDmg int32
		var targetKilled bool
		if !ev.NoDamage && executeNow {
			if tryKiritoPreLethalRescueLocked(state, memberID, ownerID, ev.School, !ev.Basic, state.Shield+state.HP, true, now, &result) {
				continue
			}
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
			targetActualDmg += hpLoss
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
			if checkDeathRescueExLocked(state, memberID, hpBefore, now, &result) {
				rescuedOnPrimary = true
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].Rescued = true
				}
			} else {
				targetKilled = true
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].Killed = true
				}
				bs.handlePlayerKillDeathLocked(memberID, ownerID, ev.Template, pos.X, pos.Y, now, false, &result)
			}
		} else {
			hpBefore := state.HP
			preHitMissing := state.MaxHP - hpBefore
			if preHitMissing < 0 {
				preHitMissing = 0
			}
			var hpLoss int32
			if !ev.NoDamage && damage > 0 && !primaryImmune {
				if tryKiritoPreLethalRescueLocked(state, memberID, ownerID, ev.School, !ev.Basic, damage, false, now, &result) {
					continue
				}
				if damage > 0 {
					damage = capDamagePerHitLocked(state, damage, now)
				}
				result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
					TargetID:   memberID,
					AttackerID: ownerID,
					Damage:     damage,
					School:     ev.School,
					IsSkill:    !ev.Basic,
				})

				bs.redirectHostageDamageLocked(state, memberID, &damage, ev.School, false, now, &result)
				shieldAbsorbed, brokenIDs := absorbShieldLocked(state, memberID, &damage, now, &result)
				if shieldAbsorbed > 0 && state.Shield == 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].ShieldBroken = true
					}
				}
				if len(brokenIDs) > 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].BrokenShieldIDs = append(result.TakeDamages[n-1].BrokenShieldIDs, brokenIDs...)
					}
				}
				if damage > 0 && hasActiveBuffTemplateLocked(state, 391113, now) {
					state.LedgerDamage += int32(math.Round(float64(damage) * 0.75))
					state.LedgerSource = ownerID
					damage = 0
				}

				state.HP -= damage
				if state.HP < 0 {
					state.HP = 0
				}
				hpLoss = hpBefore - state.HP
				targetActualDmg += shieldAbsorbed + hpLoss
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].HPLoss = hpLoss
				}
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
							vampPct = attacker.BasicLifesteal + AttrBonusLocked(attacker, now, AttrLifesteal)
						}
						if vampHeal := LifestealAmount(hpLoss, vampPct); vampHeal > 0 {
							bs.ApplyHealLocked(ownerID, vampHeal, ownerID, now, &result)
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

				checkLuffyPassiveThresholdLocked(state, memberID, hpBefore, now, &result)

				if state.HP <= 0 {
					if checkDeathRescueExLocked(state, memberID, hpBefore, now, &result) {
						rescuedOnPrimary = true
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].Rescued = true
						}
					} else {
						targetKilled = true
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].Killed = true
						}
						bs.handlePlayerKillDeathLocked(memberID, ownerID, ev.Template, pos.X, pos.Y, now, false, &result)
					}
				}
			}
			if !rescuedOnPrimary && (ev.ExtraTrueMissingPct > 0 || ev.ExtraTrueMaxHPPct > 0 || ev.ExtraTrueCurrentPct > 0 || ev.ExtraTrueRaw > 0 || (ev.MarkTrueMaxHPPct > 0 && hasMark && preHitHP > state.HP)) && state.Alive && !IsSchoolImmuneLocked(state, "true", now) && state.DamageImmuneUntil <= now {
				var extraRaw float64
				if ev.ExtraTrueMissingPct > 0 && preHitMissing > 0 {
					extraRaw += float64(preHitMissing) * ev.ExtraTrueMissingPct * markFactor / splitDiv
				}
				if ev.ExtraTrueMaxHPPct > 0 && state.MaxHP > 0 {
					extraRaw += float64(state.MaxHP) * ev.ExtraTrueMaxHPPct
				}
				if ev.MarkTrueMaxHPPct > 0 && hasMark && preHitHP > state.HP && state.MaxHP > 0 {
					extraRaw += float64(state.MaxHP) * ev.MarkTrueMaxHPPct
				}
				if ev.ExtraTrueCurrentPct > 0 && preHitHP > 0 {
					extraRaw += float64(preHitHP) * ev.ExtraTrueCurrentPct
				}
				if ev.ExtraTrueRaw > 0 {
					extraRaw += ev.ExtraTrueRaw
				}
				if extraRaw > 0 {
					extraF := CalculateDamage(DamageParams{
					Raw:           extraRaw,
					School:        "true",
					IncomingBonus: incomingBonus,
					Reductions:    reductions,
				})
				extraDmg := int32(extraF)
				if extraDmg < 1 {
					extraDmg = 1
				}
				extraIsBasic := ev.NoDamage && ev.Basic
				if bs.checkPreDamageBlockLocked(state, memberID, ownerID, extraIsBasic, ev.Periodic, "true", extraDmg, now, &result) {
					extraDmg = 0
				}
				if extraDmg > 0 && tryKiritoPreLethalRescueLocked(state, memberID, ownerID, "true", !extraIsBasic, extraDmg, false, now, &result) {
					extraDmg = 0
				}
				if extraDmg > 0 {
					result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
						TargetID:   memberID,
						AttackerID: ownerID,
						Damage:     extraDmg,
						School:     "true",
						IsSkill:    !extraIsBasic,
					})
					exHPBefore := state.HP
					exShield, exBrokenIDs := absorbShieldLocked(state, memberID, &extraDmg, now, &result)
					if exShield > 0 && state.Shield == 0 {
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].ShieldBroken = true
						}
					}
					if len(exBrokenIDs) > 0 {
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].BrokenShieldIDs = append(result.TakeDamages[n-1].BrokenShieldIDs, exBrokenIDs...)
						}
					}
					state.HP -= extraDmg
					if state.HP < 0 {
						state.HP = 0
					}
					exLoss := exHPBefore - state.HP
					targetActualDmg += exShield + exLoss
					if exLoss > 0 {
						if hpLoss == 0 {
							hpLossHits++
							if ev.RequireHPLossForCallback && !containsMember(hitPlayers, memberID) {
								hitPlayers = append(hitPlayers, memberID)
							}
						}
					}
					bs.recordAssistDamageLocked(memberID, ownerID, exLoss, now)
					if hasAttacker {
						attacker.DamageOut += exShield + exLoss
					}
					state.DamageIn += exShield + exLoss
					result.HpChanges = append(result.HpChanges, HpChangeEvent{
						ObjID: memberID,
						HP:    state.HP,
					})
					exDelta := state.HP - exHPBefore
					if exShield > 0 && exDelta == 0 {
						exDelta = -exShield
					}
					if exDelta != 0 {
						result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
							ObjID:    memberID,
							Delta:    exDelta,
							CasterID: ownerID,
						})
					}
					checkLuffyPassiveThresholdLocked(state, memberID, hpBefore, now, &result)

				if state.HP <= 0 {
						if checkDeathRescueExLocked(state, memberID, exHPBefore, now, &result) {
							if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
								result.TakeDamages[n-1].Rescued = true
							}
						} else {
							targetKilled = true
							if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
								result.TakeDamages[n-1].Killed = true
							}
							bs.handlePlayerKillDeathLocked(memberID, ownerID, ev.Template, pos.X, pos.Y, now, false, &result)
						}
					}
				}
			}
			}
			if targetActualDmg > 0 || targetKilled {
				result.AreaTargetOutcomes = append(result.AreaTargetOutcomes, AreaTargetOutcome{
					TargetID:  memberID,
					TargetGen: state.Generation,
					ActualDmg: targetActualDmg,
					Killed:    targetKilled,
				})
			}
		}
	}

	// 2. Check destructible NPCs
	if !ev.SkipNPCs {
		npcCritChance := attackerCritChanceLocked(bs.States[ownerID], now)
		npcCrit := ev.ForceCrit || (ev.Basic && ev.School != "true" && npcCritChance > 0 && rand.Float64() < npcCritChance)
		npcRaw := raw
		if npcCrit {
			cm := ev.CritMultiplier
			if cm <= 0 {
				cm = DefaultCritMultiplier
			}
			npcRaw *= cm
		}
		for npcID, npc := range bs.NPCs {
		if !npc.Alive || npc.DamageImmune || npc.Untargetable || npc.MaxHP < 0 || (npc.Camp != 0 && npc.Camp == ownerCamp) || bs.isBaseLockedByTurretsLocked(npc) {
			continue
		}
		if ev.HitSet != nil && ev.HitSet[npcID] {
			continue
		}
		if ev.TargetID != 0 && npcID != ev.TargetID {
			continue
		}
		if ev.ExcludeTargetID != 0 && npcID == ev.ExcludeTargetID {
			continue
		}
		if ev.TargetID == 0 && !ev.Basic && !bs.Mode.IsPve && bs.Mode.PveState == nil && npc.PvpKind == "" && (npc.Type == 1 || npc.Type == 5 || npc.Type == 6) {
			continue
		}
		isStructure := bs.isStructureNPCLocked(npc)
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
		if ev.ExactCenter {
			npcRadius = 0
		}
		if ev.TargetID == 0 && !inShape(float64(npc.X), float64(npc.Y), npcRadius) {
			continue
		}
		if ev.TargetID == 0 && ev.MinRadius > 0 && math.Hypot(float64(npc.X)-sx, float64(npc.Y)-sy) <= ev.MinRadius {
			continue
		}
		if len(activeWater) > 0 {
			if blocked, frac := SegmentHitsWall(activeWater, sx, sy, float64(npc.X), float64(npc.Y)); blocked && frac <= 1.0 {
				continue
			}
		}
			if ev.HitSet != nil {
				ev.HitSet[npcID] = true
			}
			var npcDmg int32
			if ev.NoDamage {
				npcDmg = 0
			} else {
				if npc.Type == 3 || npc.Type == 4 || npc.Type == 6 || npc.PvpKind != "" || bs.Mode.PveState != nil {
					dmgF := npcRaw
					if ev.TargetMissingPct > 0 {
						missing := npc.MaxHP - npc.HP
						if missing < 0 {
							missing = 0
						}
						dmgF = float64(missing) * ev.TargetMissingPct / splitDiv
					}
					if ev.EdgeFalloff > 0 && ev.Radius > 0 {
						d := math.Hypot(float64(npc.X)-sx, float64(npc.Y)-sy)
						f := 1.0 - ev.EdgeFalloff*(d/float64(ev.Radius))
						if f < 0 {
							f = 0
						}
						dmgF *= f
					}
					if ev.LowHPThreshold > 0 && ev.LowHPBonusMult > 0 && npc.MaxHP > 0 && float64(npc.HP) <= float64(npc.MaxHP)*ev.LowHPThreshold {
						dmgF *= ev.LowHPBonusMult
					}
					if ev.StructureDmgMult > 0 && isStructure {
						dmgF *= ev.StructureDmgMult
					}
					if ev.MinionDmgMult > 0 && npc.Type == 6 {
						dmgF *= ev.MinionDmgMult
					}
					targetArmor := float64(npc.Armor)
					if ev.School == "energy" && npc.EnergyArmor > 0 {
						targetArmor = float64(npc.EnergyArmor)
					}
					npcInverseArmor := hasAttacker && attacker.TankID == 10000078 && ev.School == "physical"
					if !ev.IgnoreArmor && ev.School != "true" && targetArmor > 0 {
						if npcInverseArmor {
							ea := EffectiveArmorEx(targetArmor, 0, 0, 0, 0, 0)
							if ea > 0 {
								dmgF *= 1.0 + ea/(ArmorConstant+ea)
							}
						} else {
							ea := EffectiveArmorEx(targetArmor, 0, 0, 0, 0, pierce)
							dmgF *= ArmorMultiplier(ea)
						}
					}
					if npc.PvpKind == "bomb_cart" && bs.isBombCartEscortedLocked(npc, positions, now) {
						dmgF *= 0.10
					}
					npcDmg = int32(math.Round(dmgF))
				} else {
					npcDmg = npc.MaxHP / 4
				}
				if npcDmg < 1 {
					npcDmg = 1
				}
			}
			if npc.IncomingDmgMult > 0 {
				npcDmg = int32(math.Round(float64(npcDmg) * npc.IncomingDmgMult))
			}
			npcHPBefore := npc.HP
			preNPCMissing := npc.MaxHP - npcHPBefore
			if preNPCMissing < 0 {
				preNPCMissing = 0
			}
			npc.HP -= npcDmg
			if npc.HP < 0 {
				npc.HP = 0
			}
			if (ev.ExtraTrueMissingPct > 0 || (ev.ExtraTrueMaxHPPct > 0 && !isStructure) || ev.ExtraTrueCurrentPct > 0 || ev.ExtraTrueRaw > 0) && npc.HP > 0 && (npc.Type == 3 || npc.Type == 4 || npc.Type == 6 || npc.Type == 7 || npc.PvpKind != "" || bs.Mode.PveState != nil) {
				var exF float64
				if ev.ExtraTrueMissingPct > 0 && preNPCMissing > 0 {
					exF += float64(preNPCMissing) * ev.ExtraTrueMissingPct / splitDiv
				}
				if ev.ExtraTrueMaxHPPct > 0 && !isStructure && npc.MaxHP > 0 {
					exF += float64(npc.MaxHP) * ev.ExtraTrueMaxHPPct / splitDiv
				}
				if ev.ExtraTrueCurrentPct > 0 && npcHPBefore > 0 {
					exF += float64(npcHPBefore) * ev.ExtraTrueCurrentPct / splitDiv
				}
				if ev.ExtraTrueRaw > 0 {
					exF += ev.ExtraTrueRaw
				}
				if ev.StructureDmgMult > 0 && isStructure {
					exF *= ev.StructureDmgMult
				}
				if ev.MinionDmgMult > 0 && npc.Type == 6 {
					exF *= ev.MinionDmgMult
				}
				if npc.PvpKind == "bomb_cart" && bs.isBombCartEscortedLocked(npc, positions, now) {
					exF *= 0.10
				}
				if ex := int32(math.Round(exF)); ex > 0 {
					npc.HP -= ex
					if npc.HP < 0 {
						npc.HP = 0
					}
					npcDmg += ex
				}
			}
			if npcHPBefore > npc.HP {
				result.AreaNPCsHit++
				if bs.isMonsterNPCLocked(npc) {
					result.AreaHitMonsters = append(result.AreaHitMonsters, npc.ID)
				}
				if ev.CountNPCHitsInCallback {
					hpLossHits++
				}
			}
			if ev.TauntMonstersMS > 0 && npc.HP > 0 && npc.Alive && ownerID != 0 && bs.isMonsterNPCLocked(npc) {
				bs.stopNpcMotionLocked(npc, &result)
				npc.TauntCasterID = ownerID
				npc.TauntUntil = now + ev.TauntMonstersMS
				npc.TauntNextStepAt = now
				for _, bid := range []uint32{314303, 314304, 314305} {
					result.Buffs = append(result.Buffs, BuffEvent{
						TargetID:   npc.ID,
						CasterID:   ownerID,
						TemplateID: bid,
						InstID:     bid,
						Stacks:     1,
						DurationMS: uint32(ev.TauntMonstersMS),
					})
				}
			}
			if npc.HP <= 0 {
				npc.HP = 0
				npc.Alive = false
				if npcHPBefore > 0 {
					bs.rewardNPCDeathLocked(ownerID, npc, &result)
					bs.onPvpNPCDeathLocked(ownerID, npc, now, &result)
				}
			}
			if npcActual := npcHPBefore - npc.HP; npcActual > 0 || (!npc.Alive && npcHPBefore > 0) {
				result.AreaTargetOutcomes = append(result.AreaTargetOutcomes, AreaTargetOutcome{
					TargetID:    npc.ID,
					ActualDmg:   npcActual,
					Killed:      !npc.Alive && npcHPBefore > 0,
					IsNPC:       true,
					IsStructure: isStructure,
				})
			}
			if (ev.Lifesteal > 0 || ev.Basic) && npcHPBefore > npc.HP {
				if ev.Lifesteal > 0 {
					if ev.NPCLifesteal {
						totalLifesteal += float64(npcHPBefore-npc.HP) * ev.Lifesteal
					} else if ev.NonTankLifestealHalf {
						totalLifesteal += float64(npcHPBefore-npc.HP) * ev.Lifesteal * 0.5
					}
				}
				if ev.Basic && hasAttacker && attacker.Alive && npc.Type != 1 && (npc.Type != 6 || bs.isMonsterNPCLocked(npc)) {
					if basicVamp := attacker.BasicLifesteal + AttrBonusLocked(attacker, now, AttrLifesteal); basicVamp > 0 {
						totalLifesteal += float64(npcHPBefore-npc.HP) * basicVamp
					}
				}
			}
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: npc.ID,
				HP:    npc.HP,
			})
			// Fly text for base/turret — skip destructible items (type 1, 5, 6)
			if npc.Type != 1 && npc.Type != 5 && npc.Type != 6 {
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
				if npc.Type == 1 && !npc.NoDrop {
					bs.SpawnDropAtLocked(npc.X, npc.Y, 0.30, &result)
					if bs.MapID == 1 {
						bs.onMayaCrateDestroyedLocked(npc.X, npc.Y, positions, now, &result)
					}
				}
				if npc.Type == 6 && npc.RepairTarget != 0 {
					result.Buffs = append(result.Buffs, BuffEvent{
						Remove: true, TargetID: npc.RepairTarget, InstID: 10,
					})
					npc.RepairTarget = 0
					npc.RepairTicksLeft = 0
				}
				if npc.Type == 4 && (bs.MapID == 333 || (bs.MapID == 174 && (npc.Template == 1000002 || npc.Template == 1000102))) {
					bs.onMap333TurretDestroyedLocked(npc.Camp, &result)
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
	}

	// 3. Apply lifesteal heal to attacker
	if hasAttacker && attacker.Alive && totalLifesteal >= 1 {
		heal := int32(math.Round(totalLifesteal))
		if actualHeal := bs.ApplyHealLocked(ownerID, heal, ownerID, now, &result); actualHeal > 0 {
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
				bs.ApplyHealLocked(ownerID, totalHeal, ownerID, now, &result)
			}
		}
	}

	// 5. Apply HealPowerMult: heal caster by power * HealPowerMult per enemy that lost HP
	if ev.HealPowerMult > 0 && hasAttacker && attacker.Alive && hpLossHits > 0 {
		totalHeal := int32(math.Round(power * ev.HealPowerMult * float64(hpLossHits)))
		if totalHeal > 0 {
			bs.ApplyHealLocked(ownerID, totalHeal, ownerID, now, &result)
		}
	}

	// 6. Apply AllyHealMult, AllyHealMaxPct, AllyHealCasterMaxPct, AllyCleanse & AllyBuffs to living allies (including caster) inside shape
	if ev.AllyHealMult > 0 || ev.AllyHealMaxPct > 0 || ev.AllyHealCasterMaxPct > 0 || ev.AllyCleanse || len(ev.AllyBuffs) > 0 {
		for memberID, state := range bs.States {
			if !state.Alive || state.Camp != ownerCamp {
				continue
			}
			if isAreaExiledOrStasisLocked(state, now) {
				continue
			}
			if ev.SkipCasterHeal && memberID == ownerID {
				continue
			}
			if ev.TargetID != 0 && memberID != ev.TargetID {
				continue
			}
			pos := positions[memberID]
			allyPad := HitboxRadius
			if ev.ExactCenter {
				allyPad = 0
			}
			if pos == nil || !inShape(float64(pos.X), float64(pos.Y), allyPad) {
				continue
			}
			if ev.AllyCleanse {
				if removed := bs.cleanseLocked(state, memberID, now); len(removed) > 0 {
					result.Buffs = append(result.Buffs, removed...)
				}
			}
			if ev.AllyHealMult > 0 {
				healRaw := power * ev.AllyHealMult
				if hasAttacker {
					healRaw = attacker.aoeBaseRaw(power, ev.AllyHealMult, ev.School, now)
				}
				heal := int32(math.Round(healRaw))
				if heal > 0 {
					bs.ApplyHealLocked(memberID, heal, ownerID, now, &result)
				}
			}
			if ev.AllyHealMaxPct > 0 {
				heal := int32(math.Round(float64(state.MaxHP) * ev.AllyHealMaxPct))
				if heal > 0 {
					bs.ApplyHealLocked(memberID, heal, ownerID, now, &result)
				}
			}
			if ev.AllyHealCasterMaxPct > 0 && hasAttacker {
				heal := int32(math.Round(float64(attacker.MaxHP) * ev.AllyHealCasterMaxPct))
				if heal > 0 {
					bs.ApplyHealLocked(memberID, heal, ownerID, now, &result)
				}
			}
			if !ev.SkipCasterAllyBuffs || memberID != ownerID {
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
	}

	bs.flushShieldMPRewardsLocked(&result)
	bs.wakeSleepOnTakeDamagesLocked(&result)
	result.AreaHPLossHits = hpLossHits
	return result, hitPlayers
}

func containsMember(list []uint32, id uint32) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}

// tickFlags updates capture progress and periodic occupy scoring (occupy_rules.py).
