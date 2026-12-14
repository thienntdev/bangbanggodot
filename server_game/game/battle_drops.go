package game

import (
	"math"
	"math/rand"
)

// MapDrop represents a pickupable item/buff box on the map.
type MapDrop struct {
	ID       uint32
	Template uint32
	X        int16
	Y        int16
}

// PendingAirDrop represents an incoming parachute drop announced via msg 1563
// that lands on the map as a collectible MapDrop (msg 1556) at LandAtMS.
type PendingAirDrop struct {
	ID         uint32
	TemplateID uint32
	X          int16
	Y          int16
	LandAtMS   int64
}

// AirDropFallDelayMS is how long the plane + parachute animation takes before
// spawning the ground pickup (Godot battle_fx.gd: AIRDROP_ITEM_AT=1.0s + 40f@24fps ≈ 2.67s).
const AirDropFallDelayMS = 2600

// AddDropEvent notifies clients (msg 1556 or msg 1563) that a drop spawned / is falling on the map.
type AddDropEvent struct {
	DropID     uint32
	TemplateID uint32
	X          int16
	Y          int16
}

// PickupTemplates matches map_objects.py PICKUPS.
var PickupTemplates = []uint32{105, 106, 412, 413, 414, 417, 418}

// MobaExpPickupTemplate grants +150 battle EXP on base/level PvP maps (map_objects.py: 30110).
const MobaExpPickupTemplate uint32 = 30110

func (bs *BattleState) nextDropIDLocked() uint32 {
	bs.NextDropID++
	// Matches Python arena.new_id(4) = (4 << 26) | serial so Godot (id >> 26 == 4) renders _draw_item.
	return (4 << 26) | bs.NextDropID
}

func (bs *BattleState) rollPickupTemplateLocked(includeExp bool) uint32 {
	if includeExp && bs.ModeType == 1 {
		idx := rand.Intn(len(PickupTemplates) + 1)
		if idx == len(PickupTemplates) {
			return MobaExpPickupTemplate
		}
		return PickupTemplates[idx]
	}
	return PickupTemplates[rand.Intn(len(PickupTemplates))]
}

// SpawnDropAtLocked rolls a drop at (x, y) with the given probability (0.0-1.0).
func (bs *BattleState) SpawnDropAtLocked(x, y int16, chance float64, result *TickResult) {
	if chance < 1.0 && rand.Float64() >= chance {
		return
	}
	tpl := bs.rollPickupTemplateLocked(false)
	id := bs.nextDropIDLocked()
	bs.spawnDropExactLocked(id, tpl, x, y, result)
}

func (bs *BattleState) spawnDropExactLocked(id, tpl uint32, x, y int16, result *TickResult) {
	if bs.Drops == nil {
		bs.Drops = make(map[uint32]*MapDrop)
	}
	bs.Drops[id] = &MapDrop{ID: id, Template: tpl, X: x, Y: y}
	result.AddDrops = append(result.AddDrops, AddDropEvent{
		DropID:     id,
		TemplateID: tpl,
		X:          x,
		Y:          y,
	})
}

func (bs *BattleState) applyDropBuffLocked(targetID, tplID uint32, durMS int32, now int64, result *TickResult) {
	s := bs.States[targetID]
	if s == nil {
		return
	}
	if s.ActiveBuffs == nil {
		s.ActiveBuffs = make(map[uint32]ActiveBuff)
	}
	tpl, hasTpl := GetBuffTemplate(tplID)
	var expiresAt int64
	if durMS > 0 {
		expiresAt = now + int64(durMS)
	} else if durMS == 0 && hasTpl && tpl.PersistTime > 0 {
		expiresAt = now + int64(tpl.PersistTime)
		durMS = tpl.PersistTime
	}
	s.ActiveBuffs[tplID] = ActiveBuff{
		TemplateID:     tplID,
		InstID:         tplID,
		CasterID:       targetID,
		EffectType:     tpl.EffectType,
		TypeParam:      tpl.TypeParam,
		ValType:        tpl.ValType,
		EffectValA:     tpl.EffectValA,
		EffectValB:     tpl.EffectValB,
		TimeEffectValA: tpl.TimeEffectValA,
		StackAdd:       tpl.StackAdd,
		Stacks:         1,
		MaxStacks:      1,
		CoolTime:       tpl.CoolTime,
		Aspect:         tpl.Aspect,
		StartedAt:      now,
		ExpiresAt:      expiresAt,
	}
	var wireDur uint32
	if durMS > 0 {
		wireDur = uint32(durMS)
	} else {
		wireDur = 0xFFFFFFFF
	}
	result.Buffs = append(result.Buffs, BuffEvent{
		TargetID:   targetID,
		TemplateID: tplID,
		InstID:     tplID,
		Stacks:     1,
		DurationMS: wireDur,
	})
}

func (bs *BattleState) removeDropBuffLocked(targetID, tplID uint32, result *TickResult) {
	s := bs.States[targetID]
	if s == nil || s.ActiveBuffs == nil {
		return
	}
	if _, ok := s.ActiveBuffs[tplID]; ok {
		delete(s.ActiveBuffs, tplID)
		result.Buffs = append(result.Buffs, BuffEvent{
			Remove:   true,
			TargetID: targetID,
			InstID:   tplID,
		})
	}
}

// tickDrops handles periodic air-drops (every 60s), parachute landings, and pickup collection (48px radius).
func (bs *BattleState) tickDrops(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if len(bs.AirDrops) > 0 && !bs.Mode.IsPve {
		if bs.AirDropDueAt == 0 {
			bs.AirDropDueAt = bs.StartTime + 60000
		}
		if now >= bs.AirDropDueAt {
			pt := bs.AirDrops[rand.Intn(len(bs.AirDrops))]
			id := bs.nextDropIDLocked()
			tpl := bs.rollPickupTemplateLocked(true)
			result.AirDropAlerts = append(result.AirDropAlerts, AddDropEvent{
				DropID:     id,
				TemplateID: tpl,
				X:          pt.X,
				Y:          pt.Y,
			})
			bs.PendingAirDrops = append(bs.PendingAirDrops, PendingAirDrop{
				ID:         id,
				TemplateID: tpl,
				X:          pt.X,
				Y:          pt.Y,
				LandAtMS:   now + AirDropFallDelayMS,
			})
			bs.AirDropDueAt += 60000
		}
	}

	if len(bs.PendingAirDrops) > 0 {
		remaining := bs.PendingAirDrops[:0]
		for _, p := range bs.PendingAirDrops {
			if now >= p.LandAtMS {
				bs.spawnDropExactLocked(p.ID, p.TemplateID, p.X, p.Y, result)
			} else {
				remaining = append(remaining, p)
			}
		}
		bs.PendingAirDrops = remaining
	}

	if len(bs.Drops) == 0 {
		return
	}

	for dropID, drop := range bs.Drops {
		for memberID, state := range bs.States {
			if !state.Alive {
				continue
			}
			pos := positions[memberID]
			if pos == nil {
				continue
			}
			if math.Hypot(float64(pos.X-drop.X), float64(pos.Y-drop.Y)) > 48.0 {
				continue
			}

			picked := true
			switch drop.Template {
			case MobaExpPickupTemplate: // +150 battle EXP on base/MOBA maps (battle level < 20)
				if bs.ModeType != 1 || state.BattleLevel >= 20 {
					picked = false
				} else {
					bs.grantBattleExpLocked(memberID, 150, drop.X, drop.Y, false, result)
				}
			case 412: // Heal 10% MaxHP
				if state.HP >= state.MaxHP || hasActiveBuffTemplateLocked(state, 344104, now) || hasActiveBuffTemplateLocked(state, 329304, now) {
					picked = false
				} else {
					heal := int32(math.Round(float64(state.MaxHP) * 0.10))
					if heal < 1 {
						heal = 1
					}
					before := state.HP
					state.HP += heal
					if state.HP > state.MaxHP {
						state.HP = state.MaxHP
					}
					delta := state.HP - before
					if delta > 0 {
						result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
						result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: memberID})
					}
				}
			case 413: // 3-hit Shield (buff 30101)
				state.MapShieldHits = 3
				bs.applyDropBuffLocked(memberID, 30101, -1, now, result)
			case 414: // Triple buff (30102, 30108, 30109)
				bs.applyDropBuffLocked(memberID, 30102, -1, now, result)
				bs.applyDropBuffLocked(memberID, 30108, -1, now, result)
				bs.applyDropBuffLocked(memberID, 30109, -1, now, result)
			case 417: // Speed boost 10s (30105)
				bs.applyDropBuffLocked(memberID, 30105, 10000, now, result)
			case 418: // Damage/Speed boost 30s (30106)
				bs.applyDropBuffLocked(memberID, 30106, 30000, now, result)
			case 105: // Triple spread ammo (15 shots, buff 203)
				bs.removeDropBuffLocked(memberID, 204, result)
				state.MapAmmoTemplate = 105
				state.MapAmmoRemaining = 15
				bs.applyDropBuffLocked(memberID, 203, -1, now, result)
			case 106: // Rapid burst ammo (15 shots, buff 204)
				bs.removeDropBuffLocked(memberID, 203, result)
				state.MapAmmoTemplate = 106
				state.MapAmmoRemaining = 15
				bs.applyDropBuffLocked(memberID, 204, -1, now, result)
			default:
				picked = false
			}

			if picked {
				delete(bs.Drops, dropID)
				result.RemovedObjects = append(result.RemovedObjects, dropID)
				break
			}
		}
	}
}

// ConsumeStealth30105 removes map pickup camouflage buff 30105 when an actor
// actively attacks or casts a skill (Python battle_runtime.py:1773).
func (bs *BattleState) ConsumeStealth30105(charID uint32, nowMS int64) (BuffEvent, bool) {
	if bs == nil {
		return BuffEvent{}, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil || !hasActiveBuffTemplateLocked(s, 30105, nowMS) {
		return BuffEvent{}, false
	}
	b := s.ActiveBuffs[30105]
	delete(s.ActiveBuffs, 30105)
	instID := b.InstID
	if instID == 0 {
		instID = 30105
	}
	return BuffEvent{
		Remove:     true,
		TargetID:   charID,
		TemplateID: 30105,
		InstID:     instID,
	}, true
}

// ConsumeMapAmmoShot enhances a basic attack with pickup ammo (105 spread / 106 burst).
// Spread (105) fires 2 immediate extra angled bullets; burst (106) also returns immediate extras here
// while ConsumeMapAmmoShotEx splits burst extras into delayed +100ms/+200ms shots.
func (bs *BattleState) ConsumeMapAmmoShot(charID uint32, base FireEvent) ([]FireEvent, []BuffEvent) {
	imm, del, rem := bs.ConsumeMapAmmoShotEx(charID, base, 0)
	if len(del) > 0 {
		imm = append(imm, del...)
	}
	return imm, rem
}

// ConsumeMapAmmoShotEx enhances a basic attack with pickup ammo (105 spread / 106 burst).
// Python map_objects.py:359-387:
// - skips Tsubasa 386100 and any actor with active native weapon-replace buffs (EffectType 24/25/52)
// - 105: launches 2 extra bullets immediately at +/-15 deg
// - 106: schedules 2 extra bullets at +100ms and +200ms along the aim direction
func (bs *BattleState) ConsumeMapAmmoShotEx(charID uint32, base FireEvent, nowMS int64) ([]FireEvent, []FireEvent, []BuffEvent) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || !s.Alive || s.MapAmmoRemaining <= 0 {
		return nil, nil, nil
	}
	if base.SkipMapAmmo || !base.Basic || base.Reflected || base.TargetID != 0 || base.Template == 386100 {
		return nil, nil, nil
	}
	for _, b := range s.ActiveBuffs {
		if b.TemplateID == 203 || b.TemplateID == 204 {
			continue
		}
		if b.ExpiresAt > 0 && nowMS > 0 && nowMS >= b.ExpiresAt {
			continue
		}
		if b.EffectType == 24 || b.EffectType == 25 || b.EffectType == 52 {
			return nil, nil, nil
		}
	}
	tpl := s.MapAmmoTemplate
	s.MapAmmoRemaining--

	var immediateFires []FireEvent
	var delayedFires []FireEvent
	dx := float64(base.DestX - base.StartX)
	dy := float64(base.DestY - base.StartY)
	dist := math.Hypot(dx, dy)
	baseAngle := math.Atan2(dy, dx)

	for _, i := range []int{-1, 1} {
		extra := base
		extra.SkipMapAmmo = true
		if tpl == 105 {
			if dist > 0 {
				// ±15° spread
				ang := baseAngle + float64(i)*(15.0*math.Pi/180.0)
				extra.DestX = base.StartX + int16(math.Round(dist*math.Cos(ang)))
				extra.DestY = base.StartY + int16(math.Round(dist*math.Sin(ang)))
			}
			immediateFires = append(immediateFires, extra)
		} else {
			delayedFires = append(delayedFires, extra)
		}
	}

	var removeBuffs []BuffEvent
	if s.MapAmmoRemaining <= 0 {
		s.MapAmmoTemplate = 0
		buffID := uint32(203)
		if tpl == 106 {
			buffID = 204
		}
		if s.ActiveBuffs != nil {
			delete(s.ActiveBuffs, buffID)
		}
		removeBuffs = append(removeBuffs, BuffEvent{
			Remove:   true,
			TargetID: charID,
			InstID:   buffID,
		})
	}
	return immediateFires, delayedFires, removeBuffs
}
