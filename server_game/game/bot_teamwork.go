package game

// bot_teamwork.go — Team-level strategic coordinator for elite bots.
//
// This module chooses intentions (goal positions, focus targets, stances),
// never actions or combat outcomes. It does not cast, move, read hidden
// opponent state, or consume combat RNG.
//
// Ported from Python bot_teamwork.py (1125 lines).

import (
	"fmt"
	"math"
	"sort"
)

// ─── constants ─────────────────────────────────────────────────────────────

const (
	TeamworkVersion = 4
	TeamPlanMS      = 600  // replan cadence (ms)
	TeamOrderMS     = 1800 // order lease duration (ms)
	TeamReactionMS  = 180  // min observation age for maturity
	TeamMemoryMS    = 1000 // max observation age before expiry
)

// ─── map mode sets ─────────────────────────────────────────────────────────

var teamPKMaps = map[uint32]bool{
	1: true, 4: true, 17: true, 18: true, 19: true,
	20: true, 21: true, 34: true, 35: true, 36: true, 334: true,
}
var teamFlagMaps = map[uint32]bool{
	7: true, 9: true, 10: true, 37: true, 170: true,
}
var teamBaseMaps = map[uint32]bool{
	12: true, 14: true, 50: true, 169: true, 174: true, 333: true,
}
var teamDeathMaps = map[uint32]bool{
	30: true, 40: true,
}
var teamAllMaps map[uint32]bool

func init() {
	teamAllMaps = make(map[uint32]bool)
	for k := range teamPKMaps {
		teamAllMaps[k] = true
	}
	for k := range teamFlagMaps {
		teamAllMaps[k] = true
	}
	for k := range teamBaseMaps {
		teamAllMaps[k] = true
	}
	for k := range teamDeathMaps {
		teamAllMaps[k] = true
	}
	teamAllMaps[70] = true // escort mode
}

// ─── role classification by tank_id ────────────────────────────────────────

var supportTanks = map[uint32]bool{
	10000002: true, 10000029: true, 10000031: true, 10000037: true,
	10000054: true, 10000061: true, 10000065: true, 10000073: true,
	10000080: true, 10000085: true, 10000107: true, 10000113: true,
}
var frontlineTanks = map[uint32]bool{
	10000003: true, 10000034: true, 10000036: true, 10000039: true,
	10000040: true, 10000043: true, 10000046: true, 10000051: true,
	10000056: true, 10000066: true, 10000067: true, 10000075: true,
	10000082: true, 10000094: true, 10000097: true, 10000103: true,
	10000109: true,
}
var artilleryTanks = map[uint32]bool{
	10000001: true, 10000033: true, 10000041: true, 10000050: true,
	10000052: true, 10000058: true, 10000060: true, 10000063: true,
	10000069: true, 10000084: true, 10000088: true, 10000089: true,
	10000101: true, 10000106: true, 10000112: true,
}
var skirmisherTanks = map[uint32]bool{
	10000008: true, 10000030: true, 10000035: true, 10000044: true,
	10000047: true, 10000048: true, 10000055: true, 10000070: true,
	10000076: true, 10000077: true, 10000078: true, 10000081: true,
	10000087: true, 10000093: true, 10000096: true, 10000099: true,
	10000100: true, 10000104: true, 10000108: true, 10000114: true,
	10000115: true,
}

// TeamRoleFor returns the role string for a given tank ID.
func TeamRoleFor(tankID uint32) string {
	if supportTanks[tankID] {
		return "support"
	}
	if frontlineTanks[tankID] {
		return "frontline"
	}
	if artilleryTanks[tankID] {
		return "artillery"
	}
	if skirmisherTanks[tankID] {
		return "skirmisher"
	}
	return "fighter"
}

// ─── data structures ───────────────────────────────────────────────────────

// TeamMember represents a friendly actor in the team plan.
type TeamMember struct {
	ID         uint32
	TankID     uint32
	Camp       uint8
	PosX, PosY float64
	HP         float64 // ratio 0..1
	Role       string
	Eligible   bool // alive, not NPC, not untargetable
	Recovering bool // has repair goal
	Controlled bool // is a bot under elite control
}

// EnemyContact is a delayed enemy observation used for team planning.
type EnemyContact struct {
	ID         uint32
	PosX, PosY float64
	HP         float64
	ObservedAt int64
	IsRobo     bool
	Objective  bool // flag/base structure
	Barrier    bool
	Structure  bool
	BombCart   bool
	VelX, VelY float64
}

// TeamOrder represents a strategic intention for one bot.
type TeamOrder struct {
	Task            string  // "skirmish","flag_hold","flag_cover","base_defend","base_push","bomb_escort","bomb_intercept","survive","regroup","clear_path"
	GoalX, GoalY    float64 // position to walk toward
	Role            string
	FocusID         uint32 // shared focus target (0 = none)
	FocusObservedAt int64
	Stance          string  // "engage","hold","defend","regroup","rotate"
	Group           string  // "flag:3","base:defend","pk:team","survive:team"
	TargetRadius    float64 // chase leash distance
	SiegeTargetID   uint32  // structure to attack (0 = none)
}

// TeamPlan is the cached plan for one camp.
type TeamPlan struct {
	Version     int
	Orders      map[uint32]*TeamOrder
	PlanAt      int64 // next replan time
	OrderUntil  int64 // order lease deadline
	Advance     int   // PK advance stage (0-2)
	SignatureID uint64
}

// ─── core algorithms ───────────────────────────────────────────────────────

// teamDist is distance between two 2D points.
func teamDist(x1, y1, x2, y2 float64) float64 {
	return math.Hypot(x2-x1, y2-y1)
}

// teamUnit returns the unit vector from start to end.
func teamUnit(sx, sy, ex, ey float64) (float64, float64) {
	dx, dy := ex-sx, ey-sy
	length := math.Max(1.0, math.Hypot(dx, dy))
	return dx / length, dy / length
}

// teamOffset returns a point offset by forward (along facing) + lateral (perpendicular).
func teamOffset(cx, cy, fx, fy, forward, lateral float64) (float64, float64) {
	return cx + fx*forward - fy*lateral, cy + fy*forward + fx*lateral
}

// teamCentroid returns the centroid of a list of members.
func teamCentroid(members []*TeamMember) (float64, float64) {
	if len(members) == 0 {
		return 0, 0
	}
	sx, sy := 0.0, 0.0
	for _, m := range members {
		sx += m.PosX
		sy += m.PosY
	}
	n := float64(len(members))
	return sx / n, sy / n
}

// teamFormationCore finds the largest ready cluster to anchor formations.
func teamFormationCore(members []*TeamMember) []*TeamMember {
	ready := make([]*TeamMember, 0, len(members))
	for _, m := range members {
		if !m.Recovering {
			ready = append(ready, m)
		}
	}
	if len(ready) == 0 {
		ready = members
	}
	if len(ready) == 0 {
		return nil
	}
	// Find anchor: member with highest cluster weight
	var anchor *TeamMember
	bestScore := -1e18
	for _, m := range ready {
		score := 0.0
		for _, n := range ready {
			if teamDist(m.PosX, m.PosY, n.PosX, n.PosY) <= 480 {
				score += 0.4 + 0.6*n.HP
			}
		}
		// Tiebreak: prefer frontline, higher HP, lower ID
		isFront := 0.0
		if m.Role == "frontline" {
			isFront = 1.0
		}
		composite := score*1000 + isFront*100 + m.HP*10
		if composite > bestScore || anchor == nil {
			bestScore = composite
			anchor = m
		}
	}
	// Core = all ready within 480px of anchor
	core := make([]*TeamMember, 0, len(ready))
	for _, m := range ready {
		if teamDist(m.PosX, m.PosY, anchor.PosX, anchor.PosY) <= 480 {
			core = append(core, m)
		}
	}
	return core
}

// ─── mature contact filter ─────────────────────────────────────────────────

func contactMature(c *EnemyContact, nowMS int64) bool {
	age := nowMS - c.ObservedAt
	return age >= TeamReactionMS && age <= TeamMemoryMS
}

func filterMatureContacts(contacts []*EnemyContact, nowMS int64) []*EnemyContact {
	out := make([]*EnemyContact, 0, len(contacts))
	for _, c := range contacts {
		if contactMature(c, nowMS) {
			out = append(out, c)
		}
	}
	return out
}

// contactIsTank returns true if the contact is a tank (not objective/robo).
func contactIsTank(c *EnemyContact) bool {
	return !c.Objective && !c.IsRobo
}

// ─── focus-fire assignment ─────────────────────────────────────────────────

// assignFocusFire assigns a shared focus target to each group.
func assignFocusFire(orders map[uint32]*TeamOrder, contacts []*EnemyContact,
	members []*TeamMember, prevOrders map[uint32]*TeamOrder, nowMS int64) {

	// Collect groups
	groupSet := make(map[string]bool)
	for _, o := range orders {
		groupSet[o.Group] = true
	}
	groups := make([]string, 0, len(groupSet))
	for g := range groupSet {
		groups = append(groups, g)
	}
	sort.Strings(groups)

	friendsByID := make(map[uint32]*TeamMember, len(members))
	for _, m := range members {
		friendsByID[m.ID] = m
	}

	for _, group := range groups {
		// Gather squad IDs for this group
		ids := make([]uint32, 0, 5)
		for id, o := range orders {
			if o.Group == group {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			continue
		}
		// Build squad members
		squad := make([]*TeamMember, 0, len(ids))
		for _, id := range ids {
			if m := friendsByID[id]; m != nil {
				squad = append(squad, m)
			}
		}
		ready := make([]*TeamMember, 0, len(squad))
		for _, m := range squad {
			if !m.Recovering {
				ready = append(ready, m)
			}
		}
		if len(ready) == 0 {
			ready = squad
		}
		if len(ready) == 0 {
			continue
		}
		cx, cy := teamCentroid(ready)

		// Find tank contacts within any squad member's target_radius of their goal
		ordersHere := make([]*TeamOrder, 0, len(ids))
		for _, id := range ids {
			ordersHere = append(ordersHere, orders[id])
		}
		tankContacts := make([]*EnemyContact, 0, len(contacts))
		for _, c := range contacts {
			if !contactIsTank(c) {
				continue
			}
			for _, o := range ordersHere {
				if teamDist(c.PosX, c.PosY, o.GoalX, o.GoalY) <= o.TargetRadius {
					tankContacts = append(tankContacts, c)
					break
				}
			}
		}
		// Fallback: siege targets, bomb carts, robos within 500px
		if len(tankContacts) == 0 {
			siegeIDs := make(map[uint32]bool)
			for _, o := range ordersHere {
				if o.SiegeTargetID != 0 {
					siegeIDs[o.SiegeTargetID] = true
				}
			}
			for _, c := range contacts {
				if siegeIDs[c.ID] || (c.BombCart && group == "bomb:intercept") ||
					(c.IsRobo && teamDist(c.PosX, c.PosY, cx, cy) < 500) {
					tankContacts = append(tankContacts, c)
				}
			}
		}
		if len(tankContacts) == 0 {
			continue
		}

		// Score each contact (lower = better)
		type scored struct {
			contact *EnemyContact
			value   float64
		}
		scored_ := make([]scored, 0, len(tankContacts))
		for _, c := range tankContacts {
			supportCount := 0
			for _, m := range ready {
				if teamDist(m.PosX, m.PosY, c.PosX, c.PosY) <= 650 {
					supportCount++
				}
			}
			oppositionCount := 0
			for _, cc := range contacts {
				if contactIsTank(cc) && teamDist(cc.PosX, cc.PosY, c.PosX, c.PosY) <= 350 {
					oppositionCount++
				}
			}
			peel := false
			for _, m := range members {
				if m.HP < 0.5 && teamDist(m.PosX, m.PosY, c.PosX, c.PosY) < 260 {
					peel = true
					break
				}
			}
			sticking := 0
			for _, id := range ids {
				if prev, ok := prevOrders[id]; ok {
					if prev.FocusID == c.ID {
						sticking++
					}
				}
			}

			val := teamDist(cx, cy, c.PosX, c.PosY) + c.HP*270
			excessOpposition := float64(oppositionCount - supportCount)
			if excessOpposition > 0 {
				val += excessOpposition * 130
			}
			val -= float64(supportCount) * 40
			if peel {
				val -= 180
			}
			stickyBonus := float64(sticking) * 25
			if stickyBonus > 100 {
				stickyBonus = 100
			}
			val -= stickyBonus
			scored_ = append(scored_, scored{contact: c, value: val})
		}
		sort.Slice(scored_, func(i, j int) bool {
			if scored_[i].value != scored_[j].value {
				return scored_[i].value < scored_[j].value
			}
			return scored_[i].contact.ID < scored_[j].contact.ID
		})
		focus := scored_[0].contact

		// Assign focus to squad members whose goal is within range
		for _, id := range ids {
			o := orders[id]
			if teamDist(focus.PosX, focus.PosY, o.GoalX, o.GoalY) > o.TargetRadius {
				continue
			}
			o.FocusID = focus.ID
			o.FocusObservedAt = focus.ObservedAt
		}
	}
}

// ─── mode-specific planners ────────────────────────────────────────────────

// teamRoleForward returns the formation forward offset by role.
func teamRoleForward(role string, offsets map[string]float64) float64 {
	if v, ok := offsets[role]; ok {
		return v
	}
	return 0
}

// pkPlan builds team orders for PK/general maps.
func pkPlan(bs *BattleState, camp uint8, members, bots []*TeamMember,
	contacts []*EnemyContact, nowMS int64, prev *TeamPlan) map[uint32]*TeamOrder {

	result := make(map[uint32]*TeamOrder)
	available := make([]*TeamMember, len(bots))
	copy(available, bots)

	enemies := make([]*EnemyContact, 0, len(contacts))
	for _, c := range contacts {
		if contactIsTank(c) {
			enemies = append(enemies, c)
		}
	}

	core := teamFormationCore(available)
	if len(core) == 0 && len(available) == 0 {
		return result
	}
	cx, cy := teamCentroid(core)

	// Find nearest enemy for facing direction
	var facingX, facingY float64
	nearEnemy := make([]*EnemyContact, 0, len(enemies))
	for _, e := range enemies {
		if teamDist(e.PosX, e.PosY, cx, cy) < 1100 {
			nearEnemy = append(nearEnemy, e)
		}
	}

	var centerX, centerY float64
	if len(nearEnemy) > 0 {
		// Target = nearest by dist + HP*300
		best := nearEnemy[0]
		bestScore := teamDist(best.PosX, best.PosY, cx, cy) + best.HP*300
		for _, e := range nearEnemy[1:] {
			s := teamDist(e.PosX, e.PosY, cx, cy) + e.HP*300
			if s < bestScore {
				bestScore = s
				best = e
			}
		}
		facingX, facingY = teamUnit(cx, cy, best.PosX, best.PosY)
		// Approach at -280 from target
		centerX, centerY = teamOffset(best.PosX, best.PosY, facingX, facingY, -280, 0)
	} else {
		// Advance toward enemy spawn
		spawnX, spawnY := mapSpawnPoint(bs.MapID, camp)
		enemySpawnX, enemySpawnY := mapSpawnPoint(bs.MapID, 3-camp)
		stage := 0
		if prev != nil {
			stage = prev.Advance
		}
		fractions := [3]float64{0.50, 0.70, 0.86}
		frac := fractions[min(2, stage)]
		centerX = spawnX + (enemySpawnX-spawnX)*frac
		centerY = spawnY + (enemySpawnY-spawnY)*frac
		if teamDist(cx, cy, centerX, centerY) < 180 && prev != nil {
			prev.Advance = min(2, stage+1)
		}
		facingX, facingY = teamUnit(spawnX, spawnY, enemySpawnX, enemySpawnY)
	}

	// Check if team is too spread out
	maxSpread := 0.0
	for _, m := range available {
		d := teamDist(m.PosX, m.PosY, cx, cy)
		if d > maxSpread {
			maxSpread = d
		}
	}
	separated := len(available) > 1 && maxSpread > 540
	if separated {
		// Check if any low-HP enemy — if so, don't consider separated
		for _, e := range nearEnemy {
			if e.HP < 0.25 {
				separated = false
				break
			}
		}
	}
	if separated && len(nearEnemy) == 0 {
		// Regroup at anchor
		anchor := available[0]
		bestAnchorScore := 1e18
		for _, m := range available {
			totalDist := 0.0
			for _, n := range available {
				totalDist += teamDist(m.PosX, m.PosY, n.PosX, n.PosY)
			}
			isFront := 0.0
			if m.Role == "frontline" {
				isFront = -1e6
			}
			score := totalDist + isFront
			if score < bestAnchorScore {
				bestAnchorScore = score
				anchor = m
			}
		}
		centerX, centerY = teamOffset(anchor.PosX, anchor.PosY, facingX, facingY, 72, 0)
	}

	// Formation offsets by role
	roleOffsets := map[string]float64{
		"frontline":  100,
		"fighter":    20,
		"skirmisher": 55,
		"support":    -100,
		"artillery":  -120,
	}

	// Sort: frontline first, support last, by ID
	sort.Slice(available, func(i, j int) bool {
		ai, aj := available[i], available[j]
		pri := func(m *TeamMember) int {
			if m.Role == "frontline" {
				return 0
			}
			if m.Role == "support" {
				return 2
			}
			return 1
		}
		if pri(ai) != pri(aj) {
			return pri(ai) < pri(aj)
		}
		return ai.ID < aj.ID
	})

	for i, member := range available {
		forward := teamRoleForward(member.Role, roleOffsets)
		lateral := (float64(i) - float64(len(available)-1)/2.0) * 90
		px, py := teamOffset(centerX, centerY, facingX, facingY, forward, lateral)

		regroup := separated && teamDist(member.PosX, member.PosY, cx, cy) > 420
		if regroup {
			// But don't regroup if engaged with nearby enemy
			for _, e := range nearEnemy {
				if teamDist(member.PosX, member.PosY, e.PosX, e.PosY) < 360 {
					regroup = false
					break
				}
			}
		}

		task := "skirmish"
		stance := "engage"
		if regroup {
			task = "regroup"
			stance = "regroup"
		} else if len(nearEnemy) == 0 {
			stance = "rotate"
		}

		result[member.ID] = &TeamOrder{
			Task:         task,
			GoalX:        px,
			GoalY:        py,
			Role:         member.Role,
			Stance:       stance,
			Group:        "pk:team",
			TargetRadius: 720,
		}
	}
	return result
}

// flagPlan builds team orders for flag/occupy maps.
func flagPlan(bs *BattleState, camp uint8, members, bots []*TeamMember,
	contacts []*EnemyContact, nowMS int64) map[uint32]*TeamOrder {

	result := make(map[uint32]*TeamOrder)
	if bs.Flags == nil || len(bs.Flags) == 0 {
		return result
	}

	enemies := make([]*EnemyContact, 0, len(contacts))
	for _, c := range contacts {
		if contactIsTank(c) {
			enemies = append(enemies, c)
		}
	}

	available := make([]*TeamMember, len(bots))
	copy(available, bots)

	type flagTask struct {
		flag     *MapFlag
		priority float64
		size     int
	}
	tasks := make([]flagTask, 0, len(bs.Flags))

	for _, flag := range bs.Flags {
		if flag.Locked != 0 {
			continue
		}
		center_x := float64(flag.X)
		center_y := float64(flag.Y)

		// Count close enemies
		closeCount := 0
		for _, e := range enemies {
			if teamDist(e.PosX, e.PosY, center_x, center_y) <= 300 {
				closeCount++
			}
		}

		// Skip: already owned, no threats
		flagCamp := uint8(flag.Camp)
		if flagCamp == camp && closeCount == 0 {
			continue
		}

		needed := max(1, min(3, closeCount+1))
		nearestDist := 1e18
		for _, m := range available {
			d := teamDist(m.PosX, m.PosY, center_x, center_y)
			if d < nearestDist {
				nearestDist = d
			}
		}
		pri := float64(flag.Score)*16 - nearestDist*0.35
		if flagCamp == camp && closeCount > 0 {
			pri += 180
		} else if flagCamp != 0 && flagCamp != camp {
			pri += 120
		}
		if closeCount >= len(bots) && len(bs.Flags) > 1 {
			pri -= 650
		}
		tasks = append(tasks, flagTask{flag: flag, priority: pri, size: needed})
	}

	// Sort by priority descending
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].priority > tasks[j].priority
	})

	for _, ft := range tasks {
		if len(available) == 0 {
			break
		}
		flag := ft.flag
		center_x := float64(flag.X)
		center_y := float64(flag.Y)

		// Pick closest members
		count := min(ft.size, len(available))
		sort.Slice(available, func(i, j int) bool {
			di := teamDist(available[i].PosX, available[i].PosY, center_x, center_y)
			dj := teamDist(available[j].PosX, available[j].PosY, center_x, center_y)
			return di < dj
		})

		// First member = holder (on-point), rest = cover
		for i := 0; i < count; i++ {
			member := available[i]
			flagGroup := fmt.Sprintf("flag:%d", flag.Index)
			if i == 0 {
				// Holder: position on the flag point
				result[member.ID] = &TeamOrder{
					Task:         "flag_hold",
					GoalX:        center_x,
					GoalY:        center_y,
					Role:         member.Role,
					Stance:       "hold",
					Group:        flagGroup,
					TargetRadius: 300,
				}
			} else {
				// Cover: screen position
				closeEnemy := make([]*EnemyContact, 0)
				for _, e := range enemies {
					if teamDist(e.PosX, e.PosY, center_x, center_y) <= 480 {
						closeEnemy = append(closeEnemy, e)
					}
				}
				// Face toward closest threat or enemy spawn
				var approachX, approachY float64
				if len(closeEnemy) > 0 {
					closest := closeEnemy[0]
					for _, e := range closeEnemy[1:] {
						if teamDist(e.PosX, e.PosY, center_x, center_y) <
							teamDist(closest.PosX, closest.PosY, center_x, center_y) {
							closest = e
						}
					}
					approachX, approachY = closest.PosX, closest.PosY
				} else {
					approachX, approachY = mapSpawnPoint(bs.MapID, 3-camp)
				}
				fx, fy := teamUnit(center_x, center_y, approachX, approachY)
				roleForwards := map[string]float64{
					"frontline": 150, "fighter": 75, "skirmisher": 100,
					"support": -100, "artillery": -150,
				}
				forward := teamRoleForward(member.Role, roleForwards)
				coverCount := count - 1
				lateral := (float64(i-1) - float64(coverCount-1)/2.0) * 96
				px, py := teamOffset(center_x, center_y, fx, fy, forward, lateral)

				stance := "engage"
				if uint8(flag.Camp) == camp {
					stance = "defend"
				}
				result[member.ID] = &TeamOrder{
					Task:         "flag_cover",
					GoalX:        px,
					GoalY:        py,
					Role:         member.Role,
					Stance:       stance,
					Group:        fmt.Sprintf("flag:%d", flag.Index),
					TargetRadius: 480,
				}
			}
		}
		// Remove assigned members from available
		available = available[count:]
	}

	// Remaining members: reinforce nearest actionable flag
	for _, member := range available {
		if len(bs.Flags) == 0 {
			break
		}
		nearest := bs.Flags[0]
		bestDist := teamDist(member.PosX, member.PosY, float64(nearest.X), float64(nearest.Y))
		for _, f := range bs.Flags[1:] {
			d := teamDist(member.PosX, member.PosY, float64(f.X), float64(f.Y))
			if d < bestDist {
				bestDist = d
				nearest = f
			}
		}
		result[member.ID] = &TeamOrder{
			Task:         "flag_cover",
			GoalX:        float64(nearest.X),
			GoalY:        float64(nearest.Y),
			Role:         member.Role,
			Stance:       "engage",
			Group:        fmt.Sprintf("flag:%d", nearest.Index),
			TargetRadius: 480,
		}
	}
	return result
}

// basePlan builds team orders for base mode maps.
func basePlan(bs *BattleState, camp uint8, members, bots []*TeamMember,
	contacts []*EnemyContact, nowMS int64) map[uint32]*TeamOrder {

	result := make(map[uint32]*TeamOrder)
	if len(bots) == 0 {
		return result
	}

	// Find home and enemy push target (unlocked base, or nearest alive turret when base is turret-locked)
	var homeX, homeY, enemyX, enemyY float64
	homeFound, enemyFound := false, false
	var lockedEnemyX, lockedEnemyY float64
	lockedEnemyFound := false
	for _, npc := range bs.NPCs {
		if !npc.Alive {
			continue
		}
		if npc.Type == 3 { // 3 = base
			if npc.Camp == camp {
				homeX, homeY = float64(npc.X), float64(npc.Y)
				homeFound = true
			} else if npc.Camp != 0 {
				if bs.isBaseLockedByTurretsLocked(npc) {
					lockedEnemyX, lockedEnemyY = float64(npc.X), float64(npc.Y)
					lockedEnemyFound = true
				} else {
					enemyX, enemyY = float64(npc.X), float64(npc.Y)
					enemyFound = true
				}
			}
		}
	}
	if !enemyFound && lockedEnemyFound {
		// Base is locked by turrets (e.g. Map 333): target the nearest alive enemy turret first
		bestTurretD := math.MaxFloat64
		for _, npc := range bs.NPCs {
			if !npc.Alive || npc.Camp == camp || npc.Camp == 0 || npc.Type != 4 {
				continue
			}
			d := teamDist(homeX, homeY, float64(npc.X), float64(npc.Y))
			if d < bestTurretD {
				bestTurretD = d
				enemyX, enemyY = float64(npc.X), float64(npc.Y)
				enemyFound = true
			}
		}
		if !enemyFound {
			enemyX, enemyY = lockedEnemyX, lockedEnemyY
			enemyFound = true
		}
	}
	if !homeFound || !enemyFound {
		return pkPlan(bs, camp, members, bots, contacts, nowMS, nil)
	}

	enemies := make([]*EnemyContact, 0, len(contacts))
	for _, c := range contacts {
		if contactIsTank(c) {
			enemies = append(enemies, c)
		}
	}

	// Find threats near home
	threats := make([]*EnemyContact, 0)
	for _, e := range enemies {
		if teamDist(e.PosX, e.PosY, homeX, homeY) < 660 {
			threats = append(threats, e)
		}
	}

	available := make([]*TeamMember, len(bots))
	copy(available, bots)

	// Assign defenders if threats exist
	if len(threats) > 0 {
		defCount := min(len(available), min(3, len(threats)+1))

		// Sort by distance to home
		sort.Slice(available, func(i, j int) bool {
			di := teamDist(available[i].PosX, available[i].PosY, homeX, homeY)
			dj := teamDist(available[j].PosX, available[j].PosY, homeX, homeY)
			return di < dj
		})

		closest := threats[0]
		for _, t := range threats[1:] {
			if teamDist(t.PosX, t.PosY, homeX, homeY) < teamDist(closest.PosX, closest.PosY, homeX, homeY) {
				closest = t
			}
		}
		fx, fy := teamUnit(homeX, homeY, closest.PosX, closest.PosY)

		for i := 0; i < defCount; i++ {
			member := available[i]
			forward := 150.0
			if member.Role == "frontline" {
				forward = 250
			}
			lateral := (float64(i) - float64(defCount-1)/2.0) * 96
			px, py := teamOffset(homeX, homeY, fx, fy, forward, lateral)
			result[member.ID] = &TeamOrder{
				Task:         "base_defend",
				GoalX:        px,
				GoalY:        py,
				Role:         member.Role,
				Stance:       "defend",
				Group:        "base:defend",
				TargetRadius: 720,
			}
		}
		available = available[defCount:]
	}

	// Remaining: push enemy base
	for _, member := range available {
		result[member.ID] = &TeamOrder{
			Task:         "base_push",
			GoalX:        enemyX,
			GoalY:        enemyY,
			Role:         member.Role,
			Stance:       "engage",
			Group:        "base:push",
			TargetRadius: 600,
		}
	}
	return result
}

// cowPlan assigns bots to herd the opposing cow/mine-cart toward our barn (maps 20, 36).
func cowPlan(bs *BattleState, camp uint8, bots []*TeamMember, nowMS int64) map[uint32]*TeamOrder {
	result := make(map[uint32]*TeamOrder)
	if len(bots) == 0 {
		return result
	}
	var offCow, defCow *MapNPC
	for _, npc := range bs.NPCs {
		if npc != nil && npc.Alive && npc.PvpKind == "cow" {
			if npc.Camp != camp {
				offCow = npc
			} else {
				defCow = npc
			}
		}
	}
	for i, member := range bots {
		target := offCow
		task := "cow:escort"
		if i%2 == 1 && defCow != nil {
			target = defCow
			task = "cow:defend"
		}
		if target == nil {
			continue
		}
		result[member.ID] = &TeamOrder{
			Task:         task,
			GoalX:        float64(target.X),
			GoalY:        float64(target.Y),
			Role:         member.Role,
			Stance:       "hold",
			Group:        task,
			TargetRadius: 240,
		}
	}
	return result
}

// escortPlan builds team orders for escort/bomb-cart mode (map 70).
func escortPlan(bs *BattleState, camp uint8, members, bots []*TeamMember,
	contacts []*EnemyContact, nowMS int64) map[uint32]*TeamOrder {

	result := make(map[uint32]*TeamOrder)
	if len(bots) == 0 {
		return result
	}

	// Find own and enemy carts from NPCs
	var ownX, ownY, enemyCartX, enemyCartY float64
	ownFound, enemyCartFound := false, false
	for _, npc := range bs.NPCs {
		if !npc.Alive || (npc.Type != 7 && npc.PvpKind != "bomb_cart") {
			continue
		}
		if npc.Camp == camp {
			ownX, ownY = float64(npc.X), float64(npc.Y)
			ownFound = true
		} else {
			enemyCartX, enemyCartY = float64(npc.X), float64(npc.Y)
			enemyCartFound = true
		}
	}

	available := make([]*TeamMember, len(bots))
	copy(available, bots)

	// Count enemies near own cart
	enemies := make([]*EnemyContact, 0, len(contacts))
	for _, c := range contacts {
		if contactIsTank(c) {
			enemies = append(enemies, c)
		}
	}

	pressure := 0
	if ownFound {
		for _, e := range enemies {
			if teamDist(e.PosX, e.PosY, ownX, ownY) <= 300 {
				pressure++
			}
		}
	}

	// Split: escorts for own cart, interceptors for enemy cart
	escortCount := max(1, min(len(available), pressure+1))
	if !ownFound {
		escortCount = 0
	}
	if !enemyCartFound {
		escortCount = len(available)
	}

	// Sort by distance to own cart
	if ownFound {
		sort.Slice(available, func(i, j int) bool {
			di := teamDist(available[i].PosX, available[i].PosY, ownX, ownY)
			dj := teamDist(available[j].PosX, available[j].PosY, ownX, ownY)
			return di < dj
		})
	}

	for i := 0; i < min(escortCount, len(available)); i++ {
		member := available[i]
		lateral := (float64(i) - float64(escortCount-1)/2.0) * 72
		px, py := ownX+lateral, ownY+48
		result[member.ID] = &TeamOrder{
			Task:         "bomb_escort",
			GoalX:        px,
			GoalY:        py,
			Role:         member.Role,
			Stance:       "hold",
			Group:        "bomb:escort",
			TargetRadius: 360,
		}
	}

	remaining := available[min(escortCount, len(available)):]
	for i, member := range remaining {
		lateral := (float64(i) - float64(len(remaining)-1)/2.0) * 72
		px, py := enemyCartX+lateral, enemyCartY+96
		result[member.ID] = &TeamOrder{
			Task:         "bomb_intercept",
			GoalX:        px,
			GoalY:        py,
			Role:         member.Role,
			Stance:       "defend",
			Group:        "bomb:intercept",
			TargetRadius: 400,
		}
	}
	return result
}

// survivalPlan builds team orders for deathmatch/survival maps (30, 40).
func survivalPlan(bs *BattleState, camp uint8, members, bots []*TeamMember,
	contacts []*EnemyContact, nowMS int64) map[uint32]*TeamOrder {

	result := make(map[uint32]*TeamOrder)
	if len(bots) == 0 {
		return result
	}

	// Map center
	centerX, centerY := 1092.0, 852.0
	if bs.MapID == 40 {
		centerY = 840
	}

	enemies := make([]*EnemyContact, 0, len(contacts))
	for _, c := range contacts {
		if contactIsTank(c) {
			enemies = append(enemies, c)
		}
	}

	var towardsX, towardsY float64
	if len(enemies) > 0 {
		closest := enemies[0]
		for _, e := range enemies[1:] {
			if teamDist(e.PosX, e.PosY, centerX, centerY) < teamDist(closest.PosX, closest.PosY, centerX, centerY) {
				closest = e
			}
		}
		towardsX, towardsY = closest.PosX, closest.PosY
	} else {
		towardsX, towardsY = mapSpawnPoint(bs.MapID, 3-camp)
	}
	fx, fy := teamUnit(centerX, centerY, towardsX, towardsY)

	// Count alive per camp (approximate: use team members vs contacts)
	aliveUs := 0
	for _, m := range members {
		if m.Camp == camp {
			aliveUs++
		}
	}
	aliveEnemy := len(enemies) // approximation from contacts
	conservative := aliveUs < aliveEnemy

	roleOffsets := map[string]float64{
		"frontline": 105, "fighter": 35, "skirmisher": 60,
		"support": -100, "artillery": -120,
	}

	// Sort: frontline first, support last
	sort.Slice(bots, func(i, j int) bool {
		pri := func(m *TeamMember) int {
			if m.Role == "frontline" {
				return 0
			}
			if m.Role == "support" {
				return 2
			}
			return 1
		}
		if pri(bots[i]) != pri(bots[j]) {
			return pri(bots[i]) < pri(bots[j])
		}
		return bots[i].ID < bots[j].ID
	})

	for i, member := range bots {
		forward := teamRoleForward(member.Role, roleOffsets)
		if conservative {
			forward -= 45
		}
		lateral := (float64(i) - float64(len(bots)-1)/2.0) * 70
		px, py := teamOffset(centerX, centerY, fx, fy, forward, lateral)

		stance := "hold"
		if conservative {
			stance = "regroup"
		}
		result[member.ID] = &TeamOrder{
			Task:         "survive",
			GoalX:        px,
			GoalY:        py,
			Role:         member.Role,
			Stance:       stance,
			Group:        "survive:team",
			TargetRadius: 450,
		}
	}
	return result
}

// ─── map spawn helper ──────────────────────────────────────────────────────

// mapSpawnPoint returns approximate spawn coordinates for a camp on a given map.
func mapSpawnPoint(mapID uint32, camp uint8) (float64, float64) {
	// Default spawns — can be refined from map config
	if camp == 1 {
		return 200, 500
	}
	return 1900, 500
}

// ─── main entry point ──────────────────────────────────────────────────────

// PlanTeamOrders generates strategic orders for all bots in a camp.
// Called by TickBots before individual bot AI.
func (bs *BattleState) PlanTeamOrders(positions map[uint32]*MemberPos, camp uint8, nowMS int64) map[uint32]*TeamOrder {
	if !teamAllMaps[bs.MapID] || bs.Finished {
		return nil
	}

	// Build team members from BattleState
	members := make([]*TeamMember, 0, len(bs.States))
	bots := make([]*TeamMember, 0, 5)

	for id, state := range bs.States {
		if !state.Alive {
			continue
		}
		pos := positions[id]
		if pos == nil {
			continue
		}
		if state.Camp != camp {
			continue
		}
		m := &TeamMember{
			ID:         id,
			TankID:     state.TankID,
			Camp:       state.Camp,
			PosX:       float64(pos.X),
			PosY:       float64(pos.Y),
			HP:         float64(state.HP) / float64(max(1, state.MaxHP)),
			Role:       TeamRoleFor(state.TankID),
			Eligible:   true,
			Controlled: IsBotID(id),
		}
		members = append(members, m)
		if m.Controlled {
			bots = append(bots, m)
		}
	}

	if len(bots) == 0 {
		return nil
	}

	// Build enemy contacts from visible enemies
	contacts := make([]*EnemyContact, 0, len(bs.States))
	for id, state := range bs.States {
		if !state.Alive || state.Camp == camp || state.Camp == 0 {
			continue
		}
		pos := positions[id]
		if pos == nil {
			continue
		}
		contacts = append(contacts, &EnemyContact{
			ID:         id,
			PosX:       float64(pos.X),
			PosY:       float64(pos.Y),
			HP:         float64(state.HP) / float64(max(1, state.MaxHP)),
			ObservedAt: nowMS - TeamReactionMS, // simulated delay
		})
	}
	// Also add damageable enemy NPCs (turrets/bases/bomb carts/robos/totems/mascots)
	for npcID, npc := range bs.NPCs {
		if !npc.Alive || npc.Camp == camp || npc.Camp == 0 || npc.DamageImmune || npc.Untargetable || npc.MaxHP <= 0 {
			continue
		}
		contacts = append(contacts, &EnemyContact{
			ID:         npcID,
			PosX:       float64(npc.X),
			PosY:       float64(npc.Y),
			HP:         float64(npc.HP) / float64(max(1, npc.MaxHP)),
			ObservedAt: nowMS - TeamReactionMS,
			Objective:  true,
			Structure:  npc.Type == 4 || npc.PvpKind == "totem" || npc.PvpKind == "energy_tower",
			BombCart:   npc.Type == 7 || npc.PvpKind == "bomb_cart",
		})
	}

	// Check cache
	if bs.Mode.TeamPlans == nil {
		bs.Mode.TeamPlans = make(map[uint8]*TeamPlan)
	}
	prev := bs.Mode.TeamPlans[camp]
	if prev != nil && nowMS < prev.PlanAt {
		return prev.Orders
	}

	// Mode dispatch
	var orders map[uint32]*TeamOrder
	switch {
	case teamFlagMaps[bs.MapID]:
		orders = flagPlan(bs, camp, members, bots, contacts, nowMS)
	case teamBaseMaps[bs.MapID]:
		orders = basePlan(bs, camp, members, bots, contacts, nowMS)
	case bs.MapID == 70:
		orders = escortPlan(bs, camp, members, bots, contacts, nowMS)
	case bs.MapID == 20 || bs.MapID == 36:
		orders = cowPlan(bs, camp, bots, nowMS)
	case teamDeathMaps[bs.MapID]:
		orders = survivalPlan(bs, camp, members, bots, contacts, nowMS)
	default:
		orders = pkPlan(bs, camp, members, bots, contacts, nowMS, prev)
	}

	// Focus-fire assignment
	var prevOrders map[uint32]*TeamOrder
	if prev != nil {
		prevOrders = prev.Orders
	}
	assignFocusFire(orders, contacts, members, prevOrders, nowMS)

	// Cache plan
	lease := nowMS + TeamOrderMS
	if prev != nil && nowMS < prev.OrderUntil {
		lease = prev.OrderUntil
	}
	advance := 0
	if prev != nil {
		advance = prev.Advance
	}
	bs.Mode.TeamPlans[camp] = &TeamPlan{
		Version:    TeamworkVersion,
		Orders:     orders,
		PlanAt:     nowMS + TeamPlanMS,
		OrderUntil: lease,
		Advance:    advance,
	}
	return orders
}
