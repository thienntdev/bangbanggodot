package game

import (
	"math"
	"math/rand"
)

// PickGroundDropLanding samples the concentric 16-angle rings around (posX, posY)
// and picks a random walkable/in-bounds landing point matching Python's free_position check.
func PickGroundDropLanding(walls []WallRect, posX, posY int16, bounds ArenaBounds, radii []float64, rngInt func(int) int) (int16, int16, bool) {
	type pt struct{ x, y int16 }
	var candidates []pt
	for _, r := range radii {
		for i := 0; i < 16; i++ {
			ang := 2.0 * math.Pi * float64(i) / 16.0
			cx := int16(math.Round(float64(posX) + r*math.Cos(ang)))
			cy := int16(math.Round(float64(posY) + r*math.Sin(ang)))
			if tankBodyClear(walls, cx, cy, bounds) {
				candidates = append(candidates, pt{cx, cy})
			}
		}
	}
	if len(candidates) == 0 {
		return 0, 0, false
	}
	idx := 0
	if len(candidates) > 1 {
		if rngInt != nil {
			idx = rngInt(len(candidates))
			if idx < 0 || idx >= len(candidates) {
				idx = 0
			}
		} else {
			idx = rand.Intn(len(candidates))
		}
	}
	chosen := candidates[idx]
	return chosen.x, chosen.y, true
}

// GroundDropItem represents a timed ground pickup object dropped by a tank (e.g. Noel gifts, Minion parts).
type GroundDropItem struct {
	ObjID    uint32
	Template uint32
	PosX     int16
	PosY     int16
	Camp     uint8
	SpawnGen uint64
	EndMS    int64
	prevPos  map[uint32][2]int16
}

// GroundDropPickup pairs a picked-up item with the winning actor snapshot.
type GroundDropPickup struct {
	Item   *GroundDropItem
	Picker ActorPosSnapshot
}

// GroundDropTracker manages active timed ground drops and swept circle pickup detection.
type GroundDropTracker struct {
	items []*GroundDropItem
}

func (g *GroundDropTracker) Len() int {
	return len(g.items)
}

func (g *GroundDropTracker) Reset() {
	g.items = nil
}

// Add registers a newly spawned ground drop item and captures initial actor positions for swept contact.
func (g *GroundDropTracker) Add(template uint32, x, y int16, camp uint8, spawnGen uint64, endMS int64, initActors []ActorPosSnapshot) *GroundDropItem {
	prev := make(map[uint32][2]int16, len(initActors))
	for _, a := range initActors {
		prev[a.ID] = [2]int16{a.X, a.Y}
	}
	it := &GroundDropItem{
		Template: template,
		PosX:     x,
		PosY:     y,
		Camp:     camp,
		SpawnGen: spawnGen,
		EndMS:    endMS,
		prevPos:  prev,
	}
	g.items = append(g.items, it)
	return it
}

// Poll checks all tracked ground drops against swept actor motion within radius (or expiration >= EndMS),
// matching Python circle_contact + (frac, targetID) tie-breaking.
func (g *GroundDropTracker) Poll(nowMS int64, radius float64, actors []ActorPosSnapshot, allowActor func(ActorPosSnapshot) bool) (expired []*GroundDropItem, picked []GroundDropPickup) {
	return g.PollMatching(nowMS, radius, actors, func(_ *GroundDropItem, a ActorPosSnapshot) bool {
		return allowActor == nil || allowActor(a)
	})
}

// PollMatching is like Poll but supplies both the drop item and candidate actor to allow.
func (g *GroundDropTracker) PollMatching(nowMS int64, radius float64, actors []ActorPosSnapshot, allow func(*GroundDropItem, ActorPosSnapshot) bool) (expired []*GroundDropItem, picked []GroundDropPickup) {
	if len(g.items) == 0 {
		return nil, nil
	}
	kept := g.items[:0]
	for _, it := range g.items {
		bestFrac := 2.0
		var bestActor ActorPosSnapshot
		hasPicker := false

		for _, a := range actors {
			if allow != nil && !allow(it, a) {
				continue
			}
			px, py := a.X, a.Y
			if p, ok := it.prevPos[a.ID]; ok {
				px, py = p[0], p[1]
			}
			if hit, frac := SegmentCircleContact(float64(px), float64(py), float64(a.X), float64(a.Y), float64(it.PosX), float64(it.PosY), radius); hit {
				if !hasPicker || frac < bestFrac || (frac == bestFrac && a.ID < bestActor.ID) {
					hasPicker = true
					bestFrac = frac
					bestActor = a
				}
			}
		}

		if hasPicker {
			picked = append(picked, GroundDropPickup{Item: it, Picker: bestActor})
			continue
		}
		if nowMS >= it.EndMS {
			expired = append(expired, it)
			continue
		}

		if it.prevPos == nil {
			it.prevPos = make(map[uint32][2]int16, len(actors))
		}
		for _, a := range actors {
			it.prevPos[a.ID] = [2]int16{a.X, a.Y}
		}
		kept = append(kept, it)
	}
	g.items = kept
	return expired, picked
}
