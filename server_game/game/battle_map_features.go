package game

import (
	"math"
)

// DynamicWall represents a temporary blocking wall (e.g. Thủy Tinh 4s water wall).
type DynamicWall struct {
	OwnerID   uint32
	Rect      WallRect
	ExpiresAt int64
}

// MapPortal represents a portal loaded from map.json chunk tag 13.
type MapPortal struct {
	Index         int32
	DestIndex     int32
	HasDest       bool
	State         int32 // 1=open, 2=cooldown
	X1, Y1        int16
	X2, Y2        int16
	Radius        float64
	CooldownMS    int64
	CooldownUntil int64
}

// MapFeatureState holds runtime state for map-specific hazards, portals, and dynamic walls.
type MapFeatureState struct {
	DynamicWalls      []DynamicWall
	Portals           []MapPortal
	PortalCooldowns   map[uint32]int64
	PortalExitByChar  map[uint32]int32
	Chunk9                 MapChunk9Data
	Zones                  []MapZone
	LastZoneTickAt         int64
	Map333WaveIdx          int
	Map333BaseLockNoticeAt map[uint8]int64
	NextDynamicNpcSeq      uint32
	ObjectivesInit    bool
	MayaQuest         *MayaQuestState
	OpenedNests       map[int]bool
}

// MayaQuestState tracks Map 1 90s Chieftain challenge.
type MayaQuestState struct {
	HunterCamp uint8
	Kills      int
	Finished   bool
	Announced  bool
	DueAt      int64
}

func (bs *BattleState) initMapFeaturesLocked(nowMS int64) {
	bs.MapFeat.PortalCooldowns = make(map[uint32]int64)
	bs.MapFeat.PortalExitByChar = make(map[uint32]int32)
	bs.MapFeat.OpenedNests = make(map[int]bool)

	if len(bs.MapFeat.Portals) == 0 && (bs.MapID == 35 || bs.MapID == 40) {
		bs.MapFeat.Portals = []MapPortal{
			{Index: 1, DestIndex: 2, HasDest: true, State: 1, X1: 350, Y1: 300, X2: 1750, Y2: 950, Radius: 55, CooldownMS: 5000},
			{Index: 2, DestIndex: 1, HasDest: true, State: 1, X1: 1750, Y1: 300, X2: 350, Y2: 950, Radius: 55, CooldownMS: 5000},
		}
	}
	for i := range bs.MapFeat.Portals {
		if bs.MapFeat.Portals[i].State <= 0 {
			bs.MapFeat.Portals[i].State = 1
		}
		if bs.MapFeat.Portals[i].Radius <= 0 {
			bs.MapFeat.Portals[i].Radius = 55
		}
		if bs.MapFeat.Portals[i].CooldownMS <= 0 {
			bs.MapFeat.Portals[i].CooldownMS = 5000
		}
		bs.MapFeat.Portals[i].CooldownUntil = 0
	}
	bs.initPvpMapObjectivesLocked(nowMS)
}

// AddDynamicWaterWall spawns a temporary 72x72 wall that blocks both bullets and movement.
func (bs *BattleState) AddDynamicWaterWall(cx, cy int16, size float64, durationMS int64, nowMS int64) {
	bs.AddDynamicWaterWallOwned(0, cx, cy, size, durationMS, nowMS)
}

// AddDynamicWaterWallOwned spawns a temporary 72x72 wall owned by ownerID.
func (bs *BattleState) AddDynamicWaterWallOwned(ownerID uint32, cx, cy int16, size float64, durationMS int64, nowMS int64) {
	if size <= 0 {
		size = 72
	}
	if durationMS <= 0 {
		durationMS = 4000
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	half := size / 2.0
	rect := WallRect{
		Left:   float64(cx) - half,
		Top:    float64(cy) - half,
		Right:  float64(cx) + half,
		Bottom: float64(cy) + half,
	}
	bs.MapFeat.DynamicWalls = append(bs.MapFeat.DynamicWalls, DynamicWall{
		OwnerID:   ownerID,
		Rect:      rect,
		ExpiresAt: nowMS + durationMS,
	})
}

// DynamicWaterWallsSnapshot returns a copy of active dynamic water wall rects at nowMS.
func (bs *BattleState) DynamicWaterWallsSnapshot(nowMS int64) []WallRect {
	if bs == nil {
		return nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return DynamicWaterWalls(bs.MapFeat.DynamicWalls, nowMS)
}

// ClearDynamicWaterWalls removes all active dynamic water walls owned by ownerID.
func (bs *BattleState) ClearDynamicWaterWalls(ownerID uint32) {
	if bs == nil || ownerID == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	kept := bs.MapFeat.DynamicWalls[:0]
	for _, dw := range bs.MapFeat.DynamicWalls {
		if dw.OwnerID != ownerID {
			kept = append(kept, dw)
		}
	}
	bs.MapFeat.DynamicWalls = kept
}

// SkillWallsSnapshot returns current wall slices for projectile/hook latching and tank dash clipping:
//   - bulletWalls: solid map walls (-1) + alive static NPC obstacles/structures + active dynamic water walls
//   - dashWalls: MoveWalls (-1 + -2 water) + alive static NPC obstacles/structures + active dynamic water walls
func (bs *BattleState) SkillWallsSnapshot(nowMS int64) (bulletWalls, dashWalls []WallRect) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.skillWallsSnapshotLocked(nowMS)
}

func (bs *BattleState) skillWallsSnapshotLocked(nowMS int64) (bulletWalls, dashWalls []WallRect) {
	npcWalls := StaticNPCObstacleWalls(bs.NPCs)
	var dynWalls []WallRect
	for _, dw := range bs.MapFeat.DynamicWalls {
		if dw.ExpiresAt > nowMS {
			dynWalls = append(dynWalls, dw.Rect)
		}
	}
	bulletWalls = make([]WallRect, 0, len(bs.Walls)+len(npcWalls)+len(dynWalls))
	bulletWalls = append(bulletWalls, bs.Walls...)
	bulletWalls = append(bulletWalls, npcWalls...)
	bulletWalls = append(bulletWalls, dynWalls...)

	dashWalls = make([]WallRect, 0, len(bs.MoveWalls)+len(npcWalls)+len(dynWalls))
	dashWalls = append(dashWalls, bs.MoveWalls...)
	dashWalls = append(dashWalls, npcWalls...)
	dashWalls = append(dashWalls, dynWalls...)
	return bulletWalls, dashWalls
}

func (bs *BattleState) tickMapFeaturesLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// 1. Prune expired dynamic water walls
	if len(bs.MapFeat.DynamicWalls) > 0 {
		kept := bs.MapFeat.DynamicWalls[:0]
		for _, dw := range bs.MapFeat.DynamicWalls {
			if dw.ExpiresAt > now {
				kept = append(kept, dw)
			}
		}
		bs.MapFeat.DynamicWalls = kept
	}

	// 2. Portals (maps 19, 35, 40) — matches Python map_portals.py
	if len(bs.MapFeat.Portals) > 0 && now >= bs.IntroUntil {
		if bs.MapFeat.PortalExitByChar == nil {
			bs.MapFeat.PortalExitByChar = make(map[uint32]int32)
		}
		if bs.MapID == 40 {
			for charID, exitIdx := range bs.MapFeat.PortalExitByChar {
				p := positions[charID]
				if p == nil {
					delete(bs.MapFeat.PortalExitByChar, charID)
					continue
				}
				left := true
				for _, pt := range bs.MapFeat.Portals {
					if pt.Index == exitIdx {
						if math.Hypot(float64(p.X-pt.X1), float64(p.Y-pt.Y1)) <= pt.Radius {
							left = false
						}
						break
					}
				}
				if left {
					delete(bs.MapFeat.PortalExitByChar, charID)
				}
			}
		}
		changed := false
		moved := make(map[uint32]bool)
		activeWater := DynamicWaterWalls(bs.MapFeat.DynamicWalls, now)
		for i := range bs.MapFeat.Portals {
			pt := &bs.MapFeat.Portals[i]
			if !pt.HasDest {
				continue
			}
			if pt.State == 2 && now >= pt.CooldownUntil {
				pt.State = 1
				changed = true
			}
			if pt.State != 1 {
				continue
			}
			for id, s := range bs.States {
				if !s.Alive || moved[id] || s.DamageImmuneUntil > now || IsSchoolImmuneLocked(s, "true", now) {
					continue
				}
				if bs.MapID == 40 && bs.MapFeat.PortalExitByChar[id] != 0 {
					continue
				}
				p := positions[id]
				if p == nil {
					continue
				}
				if math.Hypot(float64(p.X-pt.X1), float64(p.Y-pt.Y1)) > pt.Radius {
					continue
				}
				if hit, _ := SegmentHitsWall(bs.Walls, float64(p.X), float64(p.Y), float64(pt.X1), float64(pt.Y1)); hit {
					continue
				}
				if len(activeWater) > 0 {
					if hit, _ := SegmentHitsWall(activeWater, float64(p.X), float64(p.Y), float64(pt.X1), float64(pt.Y1)); hit {
						continue
					}
				}
				destX, destY := pt.X2, pt.Y2
				if len(bs.MoveWalls) > 0 {
					destX, destY = ClearTankLanding(bs.MoveWalls, pt.X2, pt.Y2, pt.X2, pt.Y2, bs.MapBounds)
				}
				p.X = destX
				p.Y = destY
				if bs.MapID == 40 {
					bs.MapFeat.PortalExitByChar[id] = pt.DestIndex
				}
				moved[id] = true
				pt.State = 2
				pt.CooldownUntil = now + pt.CooldownMS
				changed = true
				result.Respawns = append(result.Respawns, RespawnEvent{CharID: id, X: destX, Y: destY})
				break
			}
		}
		if changed {
			result.PortalSyncs = bs.SnapshotPortalsLocked()
		}
	}

	// 3. PvP Map Objectives & Hazards (Robos, Cows, Mascots, Totems, Maya, Lightning, Quicksand/Tornadoes)
	bs.tickPvpMapObjectivesLocked(positions, now, result)
}

// SnapshotPortals returns current portal index+state wire entries (msg 1589).
func (bs *BattleState) SnapshotPortals() []PortalWire {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.SnapshotPortalsLocked()
}

func (bs *BattleState) SnapshotPortalsLocked() []PortalWire {
	if len(bs.MapFeat.Portals) == 0 {
		return nil
	}
	out := make([]PortalWire, len(bs.MapFeat.Portals))
	for i, pt := range bs.MapFeat.Portals {
		st := pt.State
		if st <= 0 {
			st = 1
		}
		out[i] = PortalWire{Index: pt.Index, State: st}
	}
	return out
}

// PortalWire mirrors protocol.PortalWire without importing protocol in game.
type PortalWire struct {
	Index int32
	State int32
}

// DynamicWaterWalls returns active temporary water walls at nowMS.
func DynamicWaterWalls(dws []DynamicWall, nowMS int64) []WallRect {
	var out []WallRect
	for _, dw := range dws {
		if dw.ExpiresAt > nowMS {
			out = append(out, dw.Rect)
		}
	}
	return out
}
