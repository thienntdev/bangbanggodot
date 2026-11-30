package game

import (
	"math"
)

// DynamicWall represents a temporary blocking wall (e.g. Thủy Tinh 4s water wall).
type DynamicWall struct {
	Rect      WallRect
	ExpiresAt int64
}

// MapPortal represents a one-way or two-way teleporter loaded from map.json chunk tag 13.
type MapPortal struct {
	X1, Y1     int16
	X2, Y2     int16
	Radius     float64
	CooldownMS int64
}

// MapTornado represents a patrolling tornado hazard on map 170.
type MapTornado struct {
	X, Y      float64
	MinX      float64
	MaxX      float64
	VelX      float64
	NextHitAt int64
}

// MapFeatureState holds runtime state for map-specific hazards and dynamic walls.
type MapFeatureState struct {
	DynamicWalls    []DynamicWall
	Portals         []MapPortal
	PortalCooldowns map[uint32]int64
	NextLightningAt int64
	Tornadoes       []MapTornado
}

func (bs *BattleState) initMapFeaturesLocked(nowMS int64) {
	bs.MapFeat.PortalCooldowns = make(map[uint32]int64)
	bs.MapFeat.NextLightningAt = nowMS + 3000

	if len(bs.MapFeat.Portals) == 0 && (bs.MapID == 35 || bs.MapID == 40) {
		bs.MapFeat.Portals = []MapPortal{
			{X1: 350, Y1: 300, X2: 1750, Y2: 950, Radius: 55, CooldownMS: 5000},
			{X1: 1750, Y1: 300, X2: 350, Y2: 950, Radius: 55, CooldownMS: 5000},
		}
	}
	if bs.MapID == 170 {
		if len(bs.Mode.EscortPath) >= 2 {
			p0, p1 := bs.Mode.EscortPath[0], bs.Mode.EscortPath[len(bs.Mode.EscortPath)-1]
			minX, maxX := float64(p0.X), float64(p1.X)
			if minX > maxX {
				minX, maxX = maxX, minX
			}
			if maxX-minX < 100 {
				maxX = minX + 600
			}
			bs.MapFeat.Tornadoes = []MapTornado{
				{X: minX, Y: float64(p0.Y), MinX: minX, MaxX: maxX, VelX: 140},
			}
		} else {
			bs.MapFeat.Tornadoes = []MapTornado{
				{X: 700, Y: 500, MinX: 450, MaxX: 1650, VelX: 140},
				{X: 1400, Y: 800, MinX: 450, MaxX: 1650, VelX: -140},
			}
		}
	}
}

// AddDynamicWaterWall spawns a temporary 72x72 wall that blocks both bullets and movement.
func (bs *BattleState) AddDynamicWaterWall(cx, cy int16, size float64, durationMS int64, nowMS int64) {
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
		Rect:      rect,
		ExpiresAt: nowMS + durationMS,
	})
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

	// 2. Portals (maps 35, 40)
	for _, pt := range bs.MapFeat.Portals {
		for id, s := range bs.States {
			if !s.Alive {
				continue
			}
			if cd, ok := bs.MapFeat.PortalCooldowns[id]; ok && now < cd {
				continue
			}
			p := positions[id]
			if p == nil {
				continue
			}
			if math.Hypot(float64(p.X-pt.X1), float64(p.Y-pt.Y1)) <= pt.Radius {
				cdMS := pt.CooldownMS
				if cdMS <= 0 {
					cdMS = 5000
				}
				bs.MapFeat.PortalCooldowns[id] = now + cdMS
				p.X = pt.X2
				p.Y = pt.Y2
				result.Respawns = append(result.Respawns, RespawnEvent{CharID: id, X: pt.X2, Y: pt.Y2})
			}
		}
	}

	// 3. Lightning Map (map 21): Electric/Energy Towers from map.json npcs zap enemies (450px) & buff allies (300px)
	if bs.MapID == 21 && now >= bs.MapFeat.NextLightningAt {
		bs.MapFeat.NextLightningAt = now + 3000
		for _, tower := range bs.NPCs {
			if tower == nil || !tower.Alive || tower.Type != 4 {
				continue
			}
			for id, s := range bs.States {
				if !s.Alive {
					continue
				}
				p := positions[id]
				if p == nil {
					continue
				}
				dist := math.Hypot(float64(p.X-tower.X), float64(p.Y-tower.Y))
				if s.Camp == tower.Camp && dist <= 300 {
					result.Buffs = append(result.Buffs, BuffEvent{TargetID: id, TemplateID: 30102, DurationMS: 2500})
				} else if s.Camp != tower.Camp && dist <= 450 {
					const zapDmg int32 = 120
					s.HP -= zapDmg
					if s.HP < 1 {
						s.HP = 1
					}
					result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: id, HP: s.HP})
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: id, Delta: -zapDmg, CasterID: tower.ID})
				}
			}
		}
	}

	// 3b. Maya Map (map 1): Spider Nest explosion hazard around neutral nest NPCs loaded from map.json
	if bs.MapID == 1 && now >= bs.MapFeat.NextLightningAt {
		bs.MapFeat.NextLightningAt = now + 4000
		for _, nest := range bs.NPCs {
			if nest == nil || !nest.Alive || nest.Camp != 0 {
				continue
			}
			for id, s := range bs.States {
				if !s.Alive {
					continue
				}
				p := positions[id]
				if p == nil {
					continue
				}
				if math.Hypot(float64(p.X-nest.X), float64(p.Y-nest.Y)) <= 120 {
					const nestDmg int32 = 180
					s.HP -= nestDmg
					if s.HP < 1 {
						s.HP = 1
					}
					result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: id, HP: s.HP})
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: id, Delta: -nestDmg, CasterID: nest.ID})
					result.ModeAnnouncements = append(result.ModeAnnouncements, "🕷️ Ổ Nhện Maya phát nổ!")
				}
			}
		}
	}

	// 4. Quicksand / Tornado Map (map 170): patrol tornadoes slow & damage tanks on contact
	if bs.MapID == 170 && len(bs.MapFeat.Tornadoes) > 0 {
		dt := float64(TickIntervalMS) / 1000.0
		for i := range bs.MapFeat.Tornadoes {
			t := &bs.MapFeat.Tornadoes[i]
			t.X += t.VelX * dt
			if t.X <= t.MinX {
				t.X = t.MinX
				t.VelX = math.Abs(t.VelX)
			} else if t.X >= t.MaxX {
				t.X = t.MaxX
				t.VelX = -math.Abs(t.VelX)
			}
			if now < t.NextHitAt {
				continue
			}
			for id, s := range bs.States {
				if !s.Alive {
					continue
				}
				p := positions[id]
				if p == nil {
					continue
				}
				if math.Hypot(float64(p.X)-t.X, float64(p.Y)-t.Y) <= 75 {
					t.NextHitAt = now + 1000
					const tornDmg int32 = 80
					s.HP -= tornDmg
					if s.HP < 1 {
						s.HP = 1
					}
					result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: id, HP: s.HP})
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: id, Delta: -tornDmg, CasterID: 0})
					result.Buffs = append(result.Buffs, BuffEvent{TargetID: id, TemplateID: 30201, DurationMS: 2000})
				}
			}
		}
	}
}
