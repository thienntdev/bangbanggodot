package game

import (
	"math"
	"math/rand"
)

const (
	deathZoneRadius   = 250.0
	deathZoneTemplate = 9000030
)

func (bs *BattleState) allocDynamicObjectIDLocked(kind uint8) uint32 {
	bs.MapFeat.NextDynamicNpcSeq++
	if bs.MapFeat.NextDynamicNpcSeq == 0 {
		bs.MapFeat.NextDynamicNpcSeq = 1
	}
	return (uint32(kind) << 26) | bs.MapFeat.NextDynamicNpcSeq
}

func isInStasisLocked(s *MemberState, now int64) bool {
	return IsSchoolImmuneLocked(s, "true", now)
}

func (bs *BattleState) applyEnvironmentTrueDamageLocked(memberID uint32, dmg int32, px, py int16, now int64, result *TickResult) {
	s := bs.States[memberID]
	if s == nil || !s.Alive || dmg <= 0 || isInStasisLocked(s, now) || s.DamageImmuneUntil > now {
		return
	}
	if tryKiritoPreLethalRescueLocked(s, memberID, memberID, "true", true, dmg, false, now, result) {
		return
	}
	shieldAbsorbed, _ := absorbShieldLocked(s, memberID, &dmg, now, result)
	hpBefore := s.HP
	s.HP -= dmg
	if s.HP < 0 {
		s.HP = 0
	}
	hpLoss := hpBefore - s.HP
	result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: s.HP})
	if delta := -(hpLoss + shieldAbsorbed); delta < 0 {
		result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: memberID})
	}
	if s.HP <= 0 {
		if checkDeathRescueExLocked(s, memberID, hpBefore, now, result) {
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID: memberID,
				Damage:   hpLoss,
				School:   "true",
				IsSkill:  true,
				Rescued:  true,
			})
			return
		}
		s.Alive = false
		s.Deaths++
		s.RespawnAt = 0
		ClearBuffsOnDeathLocked(s, memberID, result)
		assistIDs := bs.resolveAssistsLocked(0, memberID, now)
		result.Deaths = append(result.Deaths, DeathEvent{
			VictimID:  memberID,
			X:         px,
			Y:         py,
			AssistIDs: assistIDs,
		})
	}
}

func (bs *BattleState) ensureTimedBuffLocked(targetID, template uint32, durMS, refreshThreshold int64, now int64, result *TickResult) {
	s := bs.States[targetID]
	if s == nil {
		return
	}
	if s.ActiveBuffs != nil {
		if b, ok := s.ActiveBuffs[template]; ok && (b.ExpiresAt == 0 || b.ExpiresAt-now > refreshThreshold) {
			return
		}
	}
	var wireDur uint32 = 0xFFFFFFFF
	if durMS > 0 {
		wireDur = uint32(durMS)
	}
	bf := BuffEvent{TargetID: targetID, TemplateID: template, InstID: template, Stacks: 1, DurationMS: wireDur}
	bs.applyBuffLocked(bf, targetID, now)
	result.Buffs = append(result.Buffs, bf)
}

func (bs *BattleState) removeBuffIfPresentLocked(targetID, template uint32, now int64, result *TickResult) {
	s := bs.States[targetID]
	if s == nil || s.ActiveBuffs == nil {
		return
	}
	if b, ok := s.ActiveBuffs[template]; ok && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
		delete(s.ActiveBuffs, template)
		result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: template, InstID: b.InstID})
	}
}

func (bs *BattleState) tickDeathMineCollapseLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	cx, cy := deathZoneCenter(bs.MapID)
	if !bs.Mode.CollapseWarned && now >= bs.Mode.CollapseAt-5000 {
		bs.Mode.CollapseWarned = true
		objID := bs.allocDynamicObjectIDLocked(4)
		bs.Mode.DeathZoneObjID = objID
		result.AddedObjects = append(result.AddedObjects, ObjectEvent{
			ObjectID: objID, Template: deathZoneTemplate, ObjectKind: 4, PosX: cx, PosY: cy, LifeMS: 180000,
		})
		result.ModeAnnouncements = append(result.ModeAnnouncements, "Sụp mỏ sau 5 giây! Về vùng bảo vệ giữa bản đồ (bán kính 250).")
	}
	if now < bs.Mode.CollapseAt {
		return
	}
	if !bs.Mode.CollapseStarted {
		bs.Mode.CollapseStarted = true
		result.ModeAnnouncements = append(result.ModeAnnouncements, "Mỏ đang sụp: ngoài vùng giữa mất 4% HP tối đa mỗi giây. Trong vùng không thể tàng hình.")
	}
	due := now >= bs.Mode.CollapseTickAt
	if due {
		bs.Mode.CollapseTickAt += 500
	}
	for id, s := range bs.States {
		if !s.Alive || isInStasisLocked(s, now) {
			continue
		}
		p := positions[id]
		if p == nil {
			continue
		}
		safe := math.Hypot(float64(p.X-cx), float64(p.Y-cy)) <= deathZoneRadius
		if safe {
			bs.removeBuffIfPresentLocked(id, 10300062, now, result)
			bs.ensureTimedBuffLocked(id, 10300061, 1500, 500, now, result)
			bs.ensureTimedBuffLocked(id, 10300063, 1500, 500, now, result)
		} else {
			bs.removeBuffIfPresentLocked(id, 10300061, now, result)
			bs.removeBuffIfPresentLocked(id, 10300063, now, result)
			bs.ensureTimedBuffLocked(id, 10300062, 1500, 500, now, result)
			if due {
				dmg := int32(math.Round(float64(s.MaxHP) * 0.02))
				if dmg < 1 {
					dmg = 1
				}
				bs.applyEnvironmentTrueDamageLocked(id, dmg, p.X, p.Y, now, result)
			}
		}
	}
}

func (bs *BattleState) tickDeathCityLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// 1. Base map buffs 108001, 108002, 108003
	for id, s := range bs.States {
		if !s.Alive {
			continue
		}
		for _, buff := range []uint32{108001, 108002, 108003} {
			bs.ensureTimedBuffLocked(id, buff, -1, 0, now, result)
		}
	}

	// 2. Spawn 2 vents every 20s starting RoundStartAt + 30s
	if bs.Mode.DeathVentDueAt > 0 && now >= bs.Mode.DeathVentDueAt {
		bs.Mode.DeathVentDueAt += 20000
		maxX := int(bs.MapBounds.Right) - 108
		maxY := int(bs.MapBounds.Bottom) - 108
		if maxX < 300 {
			maxX = 1900
		}
		if maxY < 300 {
			maxY = 1400
		}
		var cells []Point
		for x := 108; x <= maxX; x += 48 {
			for y := 108; y <= maxY; y += 48 {
				if len(bs.MoveWalls) > 0 {
					blocked := false
					for _, w := range bs.MoveWalls {
						if float64(x) >= w.Left-18 && float64(x) <= w.Right+18 && float64(y) >= w.Top-18 && float64(y) <= w.Bottom+18 {
							blocked = true
							break
						}
					}
					if blocked {
						continue
					}
				}
				cells = append(cells, Point{X: int16(x), Y: int16(y)})
			}
		}
		var chosen []Point
		for i := 0; i < 2 && len(cells) > 0; i++ {
			var cand []Point
			for _, pt := range cells {
				ok := true
				for _, prev := range chosen {
					if math.Hypot(float64(pt.X-prev.X), float64(pt.Y-prev.Y)) < 240 {
						ok = false
						break
					}
				}
				if ok {
					cand = append(cand, pt)
				}
			}
			if len(cand) == 0 {
				break
			}
			pick := cand[rand.Intn(len(cand))]
			chosen = append(chosen, pick)
			objID := bs.allocDynamicObjectIDLocked(4)
			result.AddedObjects = append(result.AddedObjects, ObjectEvent{
				ObjectID: objID, Template: 10301001, ObjectKind: 4, PosX: pick.X, PosY: pick.Y, LifeMS: 7000,
			})
			bs.Mode.DeathVents = append(bs.Mode.DeathVents, DeathVentState{
				ObjID: objID, X: pick.X, Y: pick.Y,
				BurstAt: now + 2000, EndAt: now + 7000, TickAt: now + 2500,
			})
		}
	}

	// 3. Process active vents
	keptVents := bs.Mode.DeathVents[:0]
	for i := range bs.Mode.DeathVents {
		v := &bs.Mode.DeathVents[i]
		if now >= v.EndAt {
			result.RemovedObjects = append(result.RemovedObjects, v.ObjID)
			continue
		}
		if now >= v.BurstAt {
			if !v.Active {
				result.RemovedObjects = append(result.RemovedObjects, v.ObjID)
				newID := bs.allocDynamicObjectIDLocked(4)
				v.ObjID = newID
				v.Active = true
				result.AddedObjects = append(result.AddedObjects, ObjectEvent{
					ObjectID: newID, Template: 10301002, ObjectKind: 4, PosX: v.X, PosY: v.Y, LifeMS: int(v.EndAt - now),
				})
				for id, s := range bs.States {
					if !s.Alive || isInStasisLocked(s, now) || s.DamageImmuneUntil > now {
						continue
					}
					if p := positions[id]; p != nil && math.Hypot(float64(p.X-v.X), float64(p.Y-v.Y)) <= 120 {
						bs.applyEnvironmentTrueDamageLocked(id, 50, p.X, p.Y, now, result)
						if s.Alive && !isCCImmuneLocked(s, now) {
							bf := BuffEvent{TargetID: id, TemplateID: 10301004, InstID: 10301004, Stacks: 1, DurationMS: 1000}
							bs.applyBuffLocked(bf, id, now)
							result.Buffs = append(result.Buffs, bf)
						}
					}
				}
			}
			if now >= v.TickAt {
				v.TickAt += 500
				for id, s := range bs.States {
					if !s.Alive || isInStasisLocked(s, now) || s.DamageImmuneUntil > now {
						continue
					}
					if p := positions[id]; p != nil && math.Hypot(float64(p.X-v.X), float64(p.Y-v.Y)) <= 120 {
						bs.applyEnvironmentTrueDamageLocked(id, 25, p.X, p.Y, now, result)
					}
				}
			}
		}
		keptVents = append(keptVents, *v)
	}
	bs.Mode.DeathVents = keptVents

	// Area buffs 10301006 / 10301007 while touching an active vent
	for id, s := range bs.States {
		if !s.Alive || isInStasisLocked(s, now) {
			continue
		}
		p := positions[id]
		if p == nil {
			continue
		}
		hot := false
		for _, v := range bs.Mode.DeathVents {
			if v.Active && math.Hypot(float64(p.X-v.X), float64(p.Y-v.Y)) <= 120 {
				hot = true
				break
			}
		}
		for _, ab := range []uint32{10301006, 10301007} {
			if hot {
				bs.ensureTimedBuffLocked(id, ab, 550, 100, now, result)
			} else {
				bs.removeBuffIfPresentLocked(id, ab, now, result)
			}
		}
	}

	// 4. Radiation collapse zone around (1092, 840)
	cx, cy := deathZoneCenter(bs.MapID)
	if !bs.Mode.CollapseWarned && now >= bs.Mode.CollapseAt-5000 {
		bs.Mode.CollapseWarned = true
		objID := bs.allocDynamicObjectIDLocked(4)
		bs.Mode.DeathZoneObjID = objID
		result.AddedObjects = append(result.AddedObjects, ObjectEvent{
			ObjectID: objID, Template: deathZoneTemplate, ObjectKind: 4, PosX: cx, PosY: cy, LifeMS: 180000,
		})
		result.ModeAnnouncements = append(result.ModeAnnouncements, "Phóng xạ lan rộng sau 5 giây! Về vùng bảo vệ giữa bản đồ; vẫn phải né địa hỏa.")
	}
	if now < bs.Mode.CollapseAt {
		return
	}
	if !bs.Mode.CollapseStarted {
		bs.Mode.CollapseStarted = true
		result.ModeAnnouncements = append(result.ModeAnnouncements, "Ngoài vùng bảo vệ: mất 5–10% HP tối đa mỗi giây. Vào vùng xóa mức tăng và làm lộ tàng hình.")
	}
	due := now >= bs.Mode.CollapseTickAt
	if due {
		bs.Mode.CollapseTickAt += 1000
	}
	if bs.Mode.DeathRadSteps == nil {
		bs.Mode.DeathRadSteps = make(map[uint32]int)
	}
	for id, s := range bs.States {
		if !s.Alive {
			continue
		}
		p := positions[id]
		if p == nil {
			continue
		}
		safe := math.Hypot(float64(p.X-cx), float64(p.Y-cy)) <= deathZoneRadius
		if safe {
			bs.Mode.DeathRadSteps[id] = 0
		}
		if isInStasisLocked(s, now) {
			continue
		}
		if safe {
			bs.removeBuffIfPresentLocked(id, 10301022, now, result)
			bs.ensureTimedBuffLocked(id, 10301021, 1500, 500, now, result)
			bs.ensureTimedBuffLocked(id, 10301023, 1500, 500, now, result)
		} else {
			bs.removeBuffIfPresentLocked(id, 10301021, now, result)
			bs.removeBuffIfPresentLocked(id, 10301023, now, result)
			bs.ensureTimedBuffLocked(id, 10301022, 1500, 500, now, result)
			if due {
				step := bs.Mode.DeathRadSteps[id]
				pct := 5 + step
				if pct > 10 {
					pct = 10
				}
				dmg := int32(math.Round(float64(s.MaxHP) * float64(pct) / 100.0))
				if dmg < 1 {
					dmg = 1
				}
				bs.applyEnvironmentTrueDamageLocked(id, dmg, p.X, p.Y, now, result)
				if step < 5 {
					bs.Mode.DeathRadSteps[id] = step + 1
				}
			}
		}
	}
}

func (bs *BattleState) resetDeathRoundLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// Remove temporary objects (collapse zone, vents, drops)
	if bs.Mode.DeathZoneObjID != 0 {
		result.RemovedObjects = append(result.RemovedObjects, bs.Mode.DeathZoneObjID)
		bs.Mode.DeathZoneObjID = 0
	}
	for _, v := range bs.Mode.DeathVents {
		result.RemovedObjects = append(result.RemovedObjects, v.ObjID)
	}
	bs.Mode.DeathVents = nil
	for dropID := range bs.Drops {
		result.RemovedObjects = append(result.RemovedObjects, dropID)
		delete(bs.Drops, dropID)
	}
	for bulletID := range bs.Bullets {
		delete(bs.Bullets, bulletID)
	}
	bs.AbsorbWaves = nil
	bs.DashImpacts = nil
	bs.PendingWallSlams = nil
	bs.AssistContributors = make(map[uint32]map[uint32]int64)
	bs.Mode.DeathRadSteps = make(map[uint32]int)
	bs.FrozenCooldowns = nil

	// Reset round phase and timers (3s intro countdown + 150s round + 60s collapse + 30s vents)
	bs.Mode.Round++
	bs.Mode.DeathRoundPhase = "playing"
	bs.Mode.DeathRoundWinner = 0
	bs.Mode.DeathRoundResetAt = 0
	bs.IntroUntil = now + 3000
	bs.IntroCleared = false
	bs.Mode.RoundStartAt = bs.IntroUntil
	bs.Mode.CollapseAt = bs.IntroUntil + 60000
	bs.Mode.DeathVentDueAt = bs.IntroUntil + 30000
	if bs.MapID == 40 {
		bs.Mode.CollapseTickAt = bs.Mode.CollapseAt + 1000
	} else {
		bs.Mode.CollapseTickAt = bs.Mode.CollapseAt + 500
	}
	bs.Mode.CollapseWarned = false
	bs.Mode.CollapseStarted = false
	if len(bs.AirDrops) > 0 {
		bs.AirDropDueAt = bs.IntroUntil + 60000
	}

	// Remove active buffs from every tank, clear cooldowns, restore HP/MP and spawn positions
	for id, s := range bs.States {
		for _, b := range s.ActiveBuffs {
			result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: id, TemplateID: b.TemplateID, InstID: b.InstID})
		}
		s.ActiveBuffs = make(map[uint32]ActiveBuff)
		s.Cooldowns = make(map[uint8]int64)
		s.Alive = true
		s.Generation++
		s.HP = s.MaxHP
		if StartsZeroMP(s.TankID) {
			s.MP = 0
		} else {
			s.MP = s.MaxMP
		}
		s.Shield = 0
		s.ShieldBuckets = nil
		s.LedgerDamage = 0
		s.LedgerHealing = 0
		s.LedgerSource = 0
		s.RespawnAt = 0
		s.DamageImmuneUntil = bs.IntroUntil
		s.DamageReduceUntil = 0
		s.DamageReducePct = 0
		s.MapShieldHits = 0
		s.MapAmmoTemplate = 0
		s.MapAmmoRemaining = 0
		if p := positions[id]; p != nil {
			p.X = s.SpawnX
			p.Y = s.SpawnY
		}
		result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: id, HP: s.HP})
		result.ShieldChanges = append(result.ShieldChanges, ShieldChangeEvent{ObjID: id, Shield: 0})
		if s.MaxMP > 0 {
			result.MpChanges = append(result.MpChanges, MpChangeEvent{ObjID: id, MP: s.MP})
		}
		result.Respawns = append(result.Respawns, RespawnEvent{CharID: id, X: s.SpawnX, Y: s.SpawnY})
	}
	bs.Mode.DeathResultLocks = nil

	// Re-apply 3s round-start intro locks (50353, 336302, 4083, 1)
	bs.IntroBuffs = make(map[uint32][4]uint32, len(bs.States))
	introTpls := [4]uint32{50353, 336302, 4083, 1}
	for id := range bs.States {
		var insts [4]uint32
		for idx, tpl := range introTpls {
			inst := tpl*1000 + id%1000
			insts[idx] = inst
			ev := BuffEvent{TargetID: id, TemplateID: tpl, InstID: inst, Stacks: 1, DurationMS: 3000}
			bs.applyBuffLocked(ev, id, now)
			result.Buffs = append(result.Buffs, ev)
		}
		bs.IntroBuffs[id] = insts
	}

	// Reset portals (map 40)
	if len(bs.MapFeat.Portals) > 0 {
		for i := range bs.MapFeat.Portals {
			bs.MapFeat.Portals[i].State = 1
			bs.MapFeat.Portals[i].CooldownUntil = 0
		}
		bs.MapFeat.PortalExitByChar = make(map[uint32]int32)
		result.PortalSyncs = bs.SnapshotPortalsLocked()
	}

	// Revive static map NPCs (crates, repair boxes, etc.) and clear Round 1 dynamic summoned NPCs (kind 5)
	for npcID, npc := range bs.NPCs {
		if npc == nil {
			continue
		}
		if (npc.ID >> 26) == 5 {
			result.RemovedObjects = append(result.RemovedObjects, npc.ID)
			delete(bs.NPCs, npcID)
			continue
		}
		wasDead := !npc.Alive
		npc.Alive = true
		npc.HP = npc.MaxHP
		npc.RepairTarget = 0
		npc.RepairTicksLeft = 0
		if wasDead {
			result.AddedNPCs = append(result.AddedNPCs, npc)
		} else {
			result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: npc.ID, HP: npc.HP})
		}
	}

	var alive1, alive2 uint32
	for _, s := range bs.States {
		if s.Alive {
			if s.Camp == 1 {
				alive1++
			} else if s.Camp == 2 {
				alive2++
			}
		}
	}
	result.DeathRoundStarted = &DeathRoundStartEvent{
		Round:     bs.Mode.Round,
		StartSec:  uint32(bs.IntroUntil / 1000),
		RedWins:   uint32(bs.Scores[1]),
		BlueWins:  uint32(bs.Scores[2]),
		RedAlive:  alive1,
		BlueAlive: alive2,
	}
	result.ModeAnnouncements = append(result.ModeAnnouncements, "Bắt đầu hiệp đấu mới!")
}
