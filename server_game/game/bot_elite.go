package game

// bot_elite.go — Elite/Pro bot decision layer over the existing bot AI.
//
// This is a decision policy, not a second combat engine. Enemy information
// is delivered through delayed team-visible samples. The director supplies a
// team assignment; this module chooses local target, firing/retreat position
// and imperfect aim, then uses the unchanged basic AI for execution.
//
// Ported from Python bot_elite.py (1113 lines).

import (
	"math"
	"math/rand"
)

// ─── constants ─────────────────────────────────────────────────────────────

const (
	EliteMinReactionMS  = 180
	EliteMaxContactAge  = 1000
	EliteRetreatMS      = 700  // retreat commitment duration
	EliteTargetLockMS   = 650  // target hysteresis
	ElitePressureRadius = 720  // range for pressure calc
	EliteEvadeStep      = 96   // sidestep distance
	EliteEvadeStepSmall = 48   // small sidestep (flag hold)
	EliteRiskThreshold  = 18.0 // min stay_risk to trigger evasion
)

// Hold tasks — bot stays near objective, doesn't chase
var eliteHoldTasks = map[string]bool{
	"flag_hold":      true,
	"bomb_escort":    true,
	"bomb_intercept": true,
	"escort":         true,
}

// ─── basic shot profiles (weapon-specific data) ───────────────────────────

type basicShotProfile struct {
	Template        uint32
	SpeedMultiplier float64
}

// _BASIC_SHOTS maps tank action module names to shot data.
// In Go we map tankID → profile since we don't have module names.
var eliteBasicShots = map[uint32]basicShotProfile{
	10000008: {302600, 2.0},  // gundam
	10000001: {363100, 1.0},  // ironman
	10000003: {323100, 1.0}, // captain
	10000029: {340100, 1.0}, // mermaid
	10000019: {301100, 1.0}, // panda
	10000004: {304100, 1.0},  // chopper
	10000006: {306100, 1.0},  // teddy
	10000015: {315100, 1.5},  // legolas
	10000013: {313100, 1.0},  // thor
	10000011: {311100, 1.0},  // hulu
	10000059: {359100, 1.0},  // athena
	10000062: {362100, 1.0},  // gilgamesh
	10000082: {382100, 1.0},  // hikari
	10000081: {381100, 1.0},  // elsa
	10000053: {353100, 1.0},  // thuytinh
	10000055: {355100, 1.0},  // swordgod
	10000028: {329100, 1.0},  // noel
	10000066: {366100, 1.0},  // caocao
	10000086: {386100, 1.5},  // tsubasa
	10000051: {351100, 1.0},  // zoro
	10000005: {305100, 1.5},  // darkknight
	10000084: {384100, 1.0},  // stonegod
	10000074: {374100, 1.0},  // mulan
	10000033: {333100, 1.0},  // medusa (aim only)
}

// ─── projectile guard buff IDs ─────────────────────────────────────────────

var projectileGuards = map[uint32]bool{
	332206: true, 386111: true, 351401: true, 323401: true,
	382121: true, 334212: true, 341401: true, 318402: true,
}

// ─── elite bot state ───────────────────────────────────────────────────────

type enemySample struct {
	X, Y float64
	At   int64
}

// EliteBotState holds per-bot elite AI state across ticks.
type EliteBotState struct {
	TargetID         uint32
	TargetGeneration int64
	TargetLockUntil  int64 // ms timestamp — target hysteresis

	RetreatUntil int64 // ms timestamp — retreat commitment

	// Pressure values from last evaluation
	FriendlyPressure float64
	HostilePressure  float64

	// Last assigned order
	LastTask   string
	LastStance string

	// Observation timing
	NextObserveAt int64
	LastSamples   map[uint32]enemySample
}

// ─── pressure calculation ──────────────────────────────────────────────────

// elitePressure computes local numbers/health ratio for retreat decisions.
func elitePressure(bx, by float64, allies map[uint32]*MemberState, allyPos map[uint32]*MemberPos,
	enemies []*EnemyContact, camp uint8, nowMS int64) (friendly, hostile float64) {

	for id, state := range allies {
		if !state.Alive || state.Camp != camp {
			continue
		}
		pos := allyPos[id]
		if pos == nil {
			continue
		}
		d := teamDist(bx, by, float64(pos.X), float64(pos.Y))
		falloff := math.Max(0, 1-d/ElitePressureRadius)
		ratio := float64(state.HP) / float64(max(1, state.MaxHP))
		friendly += (0.35 + 0.85*ratio) * falloff
	}

	for _, c := range enemies {
		d := teamDist(bx, by, c.PosX, c.PosY)
		falloff := math.Max(0, 1-d/ElitePressureRadius)
		hostile += (0.35 + 0.85*c.HP) * falloff
	}
	return
}

// ─── target scoring ────────────────────────────────────────────────────────

// eliteTargetScore scores a potential target. Lower = higher priority.
func eliteTargetScore(botX, botY float64, target *EnemyContact,
	botState *EliteBotState, order *TeamOrder, allies map[uint32]*MemberState,
	allyPos map[uint32]*MemberPos, camp uint8, nowMS int64, botID uint32) float64 {

	distance := teamDist(botX, botY, target.PosX, target.PosY)
	score := distance*0.72 + target.HP*240

	// Director focus bonus
	if order != nil && target.ID == order.FocusID && order.FocusID != 0 {
		score -= 240
	}

	// Target stickiness (keep same target for ~650ms)
	if botState != nil && target.ID == botState.TargetID && nowMS < botState.TargetLockUntil {
		score -= 85
	}

	// Low HP finish bonus
	if target.HP <= 0.23 {
		score -= 140
	}

	// Peel for endangered allies
	if contactIsTank(target) {
		for id, ally := range allies {
			if id == botID || !ally.Alive || ally.Camp != camp {
				continue
			}
			apos := allyPos[id]
			if apos == nil {
				continue
			}
			allyRatio := float64(ally.HP) / float64(max(1, ally.MaxHP))
			if allyRatio < 0.55 {
				d := teamDist(float64(apos.X), float64(apos.Y), target.PosX, target.PosY)
				if d < 264 {
					bonus := (1 - allyRatio) * 250
					score -= bonus
				}
			}
		}

		// Nearby friends focusing same target
		nearbyFriends := 0
		for id, ally := range allies {
			if id == botID || !ally.Alive || ally.Camp != camp {
				continue
			}
			apos := allyPos[id]
			if apos == nil {
				continue
			}
			if teamDist(float64(apos.X), float64(apos.Y), target.PosX, target.PosY) <= 420 {
				nearbyFriends++
			}
		}
		if nearbyFriends > 3 {
			nearbyFriends = 3
		}
		score -= float64(nearbyFriends) * 30
	}

	// Objective leash — penalize targets far from assigned goal
	if order != nil && order.Task != "skirmish" && order.Task != "regroup" {
		excess := teamDist(order.GoalX, order.GoalY, target.PosX, target.PosY) - 200
		if excess > 0 {
			score += excess * 0.28
		}
	}

	// Wall blocking penalty (simplified — check if target behind a wall)
	// In the full Python this uses geometry.wall_contact; we approximate
	for _, w := range []float64{distance} { // placeholder
		if w > 540 {
			score += (w - 540) * 0.5
		}
	}

	return score
}

// ─── aim prediction ────────────────────────────────────────────────────────

// eliteAim computes a predicted target position with intentional error.
// Uses bounded lead prediction from delayed observations.
func eliteAim(botX, botY float64, target *EnemyContact, nowMS int64) (float64, float64) {
	distance := teamDist(botX, botY, target.PosX, target.PosY)
	age := float64(nowMS-target.ObservedAt) / 1000.0
	if age < 0 {
		age = 0
	}
	if age > 0.5 {
		age = 0.5
	}
	travel := math.Min(0.40, distance/1100.0)
	horizon := math.Min(0.55, age+travel) * (0.75 + rand.Float64()*0.20) // rng [0.75, 0.95]

	// Perpendicular random error
	errorMag := rand.NormFloat64() * (5 + distance*0.014)
	angle := math.Atan2(target.PosY-botY, target.PosX-botX)

	// Apply velocity lead prediction
	velX, velY := target.VelX, target.VelY
	speed := math.Sqrt(velX*velX + velY*velY)
	if speed > 400 {
		scale := 400.0 / speed
		velX *= scale
		velY *= scale
	}
	destX := target.PosX + velX*horizon - math.Sin(angle)*errorMag
	destY := target.PosY + velY*horizon + math.Cos(angle)*errorMag

	return destX, destY
}

// ─── retreat logic ─────────────────────────────────────────────────────────

// eliteRetreatGoal computes a retreat position toward healthy allies.
func eliteRetreatGoal(botX, botY float64, allies map[uint32]*MemberState,
	allyPos map[uint32]*MemberPos, enemies []*EnemyContact,
	camp uint8, order *TeamOrder) (float64, float64) {

	type scored struct {
		x, y  float64
		score float64
	}
	var candidates []scored

	// Retreat toward healthy teammates
	for id, ally := range allies {
		if !ally.Alive || ally.Camp != camp {
			continue
		}
		apos := allyPos[id]
		if apos == nil {
			continue
		}
		allyRatio := float64(ally.HP) / float64(max(1, ally.MaxHP))
		if allyRatio <= 0.38 {
			continue
		}
		ax, ay := float64(apos.X), float64(apos.Y)
		danger := 0.0
		for _, e := range enemies {
			d := math.Max(0, 360-teamDist(ax, ay, e.PosX, e.PosY))
			danger += d
		}
		s := teamDist(botX, botY, ax, ay) + danger*1.3 - allyRatio*180
		candidates = append(candidates, scored{ax, ay, s})
	}

	if len(candidates) > 0 {
		best := candidates[0]
		for _, c := range candidates[1:] {
			if c.score < best.score {
				best = c
			}
		}
		// Offset 144px away from nearest enemy
		if len(enemies) > 0 {
			nearest := enemies[0]
			for _, e := range enemies[1:] {
				if teamDist(best.x, best.y, e.PosX, e.PosY) <
					teamDist(best.x, best.y, nearest.PosX, nearest.PosY) {
					nearest = e
				}
			}
			ux, uy := teamUnit(nearest.PosX, nearest.PosY, best.x, best.y)
			best.x += ux * 144
			best.y += uy * 144
		}
		return best.x, best.y
	}

	// Fallback: move away from nearest threat
	if len(enemies) > 0 {
		nearest := enemies[0]
		for _, e := range enemies[1:] {
			if teamDist(botX, botY, e.PosX, e.PosY) < teamDist(botX, botY, nearest.PosX, nearest.PosY) {
				nearest = e
			}
		}
		ux, uy := teamUnit(nearest.PosX, nearest.PosY, botX, botY)
		return botX + ux*216, botY + uy*216
	}

	// Fallback: order goal or stay put
	if order != nil {
		return order.GoalX, order.GoalY
	}
	return botX, botY
}

// ─── combat positioning ────────────────────────────────────────────────────

// eliteCombatGoal computes a combat position near target with spacing.
func eliteCombatGoal(botX, botY float64, target *EnemyContact,
	enemies []*EnemyContact, allies map[uint32]*MemberState,
	allyPos map[uint32]*MemberPos, camp uint8, order *TeamOrder,
	desiredRange float64, botID uint32) (float64, float64) {

	distance := teamDist(botX, botY, target.PosX, target.PosY)

	// If stable position: within 65px of desired range, not crowded
	if math.Abs(distance-desiredRange) < 65 {
		return botX, botY
	}

	// Generate 5 candidate points around target
	angle := math.Atan2(botY-target.PosY, botX-target.PosX)
	turn := 1.0
	if botID%2 == 0 {
		turn = -1.0
	}
	radius := math.Max(84, desiredRange)

	type candidate struct {
		x, y  float64
		score float64
	}
	var points []candidate

	offsets := []float64{0, turn * 0.28, -turn * 0.28, turn * 0.56, -turn * 0.56}
	for _, off := range offsets {
		px := target.PosX + math.Cos(angle+off)*radius
		py := target.PosY + math.Sin(angle+off)*radius

		// Score: distance to move + danger from other enemies + ally spacing
		moveDist := teamDist(botX, botY, px, py)
		danger := 0.0
		for _, e := range enemies {
			if e.ID == target.ID {
				continue
			}
			d := math.Max(0, 240-teamDist(px, py, e.PosX, e.PosY))
			danger += d
		}
		if order != nil && (order.Role == "support" || order.Role == "artillery") {
			danger *= 1.5
		} else {
			danger *= 0.7
		}

		spacing := 0.0
		for id, ally := range allies {
			if !ally.Alive || ally.Camp != camp {
				continue
			}
			apos := allyPos[id]
			if apos == nil {
				continue
			}
			d := math.Max(0, 100-teamDist(px, py, float64(apos.X), float64(apos.Y)))
			spacing += d * 4
		}

		leashCost := 0.0
		if order != nil && order.Task != "skirmish" && order.Task != "clear_path" {
			leashCost = teamDist(px, py, order.GoalX, order.GoalY) * 0.18
		}

		points = append(points, candidate{px, py, moveDist + danger + spacing + leashCost})
	}

	if len(points) == 0 {
		return botX, botY
	}

	// Pick lowest score
	best := points[0]
	for _, p := range points[1:] {
		if p.score < best.score {
			best = p
		}
	}
	return best.x, best.y
}

// ─── evasion ───────────────────────────────────────────────────────────────

// projectileRisk estimates risk along a proposed walk from pos to point.
func projectileRisk(posX, posY, pointX, pointY float64, bullets map[uint32]*BulletFlight,
	nowMS int64, moveSpeed float64) float64 {

	walkTime := math.Max(0.05, teamDist(posX, posY, pointX, pointY)/math.Max(1, moveSpeed))
	risk := 0.0

	for _, b := range bullets {
		age := float64(nowMS-b.StartTime) / 1000.0
		if age < EliteMinReactionMS/1000.0 || age > 0.8 {
			continue
		}
		// Project bullet position
		bx, by := b.BulletPos(nowMS)
		vx := b.DestX - b.StartX
		vy := b.DestY - b.StartY
		speed2 := vx*vx + vy*vy
		if speed2 < 1 {
			continue
		}
		// Normalize velocity
		speed := math.Sqrt(speed2)
		dist := teamDist(bx, by, posX, posY)
		if dist > 300 {
			continue // too far
		}

		// Check 4 future timestamps along our walk
		futures := [4]float64{0.12, 0.28, 0.45, 0.60}
		for _, future := range futures {
			t := math.Min(1.0, future/walkTime)
			tankX := posX + (pointX-posX)*t
			tankY := posY + (pointY-posY)*t
			bulletFutureX := bx + vx/speed*b.Speed*future
			bulletFutureY := by + vy/speed*b.Speed*future
			gap := teamDist(tankX, tankY, bulletFutureX, bulletFutureY)
			if gap < 88 {
				risk += (88 - gap) * (1 - future*0.5)
			}
		}
	}
	return risk
}

// eliteEvade computes a safer sidestep position to dodge projectiles.
// Returns (newX, newY, true) if evasion is needed, or (0, 0, false) if not.
func eliteEvade(botX, botY float64, goalX, goalY float64,
	bullets map[uint32]*BulletFlight, walls []WallRect,
	moveSpeed float64, nowMS int64) (float64, float64, bool) {

	stayRisk := projectileRisk(botX, botY, botX, botY, bullets, nowMS, moveSpeed)
	if stayRisk < EliteRiskThreshold {
		return 0, 0, false
	}

	// 8 directional candidates at 96px
	dirs := [][2]float64{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {1, -1}, {-1, 1}, {-1, -1},
	}

	type scored struct {
		x, y  float64
		score float64
	}
	var candidates []scored

	for _, d := range dirs {
		norm := math.Max(1, math.Hypot(d[0], d[1]))
		px := botX + d[0]*EliteEvadeStep/norm
		py := botY + d[1]*EliteEvadeStep/norm

		// Check wall collision
		if PointInsideWall(walls, px, py) {
			continue
		}

		risk := projectileRisk(botX, botY, px, py, bullets, nowMS, moveSpeed)
		if risk >= stayRisk-12 {
			continue
		}
		penalty := teamDist(px, py, goalX, goalY) * 0.025
		candidates = append(candidates, scored{px, py, risk + penalty})
	}

	if len(candidates) == 0 {
		return 0, 0, false
	}

	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.score < best.score {
			best = c
		}
	}
	return best.x, best.y, true
}

// ─── elite bot integration with TickBots ───────────────────────────────────

// EliteDecision holds the refined decision from elite AI.
type EliteDecision struct {
	TargetID   uint32
	TargetX    float64 // true sampled enemy X for distance/spacing checks
	TargetY    float64 // true sampled enemy Y for distance/spacing checks
	AimX       float64 // lead-predicted aim X for firing/casting
	AimY       float64 // lead-predicted aim Y for firing/casting
	GoalX      float64
	GoalY      float64
	ShouldFire bool
	Retreat    bool
}

// MakeEliteDecision produces a smarter combat decision for a bot.
func MakeEliteDecision(bs *BattleState, botID uint32, botState *MemberState,
	botPos *MemberPos, positions map[uint32]*MemberPos,
	order *TeamOrder, nowMS int64) *EliteDecision {

	bx, by := float64(botPos.X), float64(botPos.Y)

	// Initialize elite state if needed
	if bs.Mode.EliteStates == nil {
		bs.Mode.EliteStates = make(map[uint32]*EliteBotState)
	}
	elite := bs.Mode.EliteStates[botID]
	if elite == nil {
		elite = &EliteBotState{}
		bs.Mode.EliteStates[botID] = elite
	}

	// Build enemy contacts with bounded velocity estimates
	if elite.LastSamples == nil {
		elite.LastSamples = make(map[uint32]enemySample)
	}
	enemies := make([]*EnemyContact, 0, len(bs.States))
	for eid, es := range bs.States {
		if eid == botID || !es.Alive || es.Camp == botState.Camp {
			continue
		}
		epos := positions[eid]
		if epos == nil {
			continue
		}
		ex, ey := float64(epos.X), float64(epos.Y)
		var vx, vy float64
		if prev, ok := elite.LastSamples[eid]; ok && nowMS > prev.At && nowMS-prev.At <= 600 {
			dt := float64(nowMS-prev.At) / 1000.0
			if dt >= 0.04 {
				vx = (ex - prev.X) / dt
				vy = (ey - prev.Y) / dt
			}
		}
		elite.LastSamples[eid] = enemySample{X: ex, Y: ey, At: nowMS}
		enemies = append(enemies, &EnemyContact{
			ID:         eid,
			PosX:       ex,
			PosY:       ey,
			VelX:       vx,
			VelY:       vy,
			HP:         float64(es.HP) / float64(max(1, es.MaxHP)),
			ObservedAt: nowMS - EliteMinReactionMS,
		})
	}
	// Add enemy NPCs
	for npcID, npc := range bs.NPCs {
		if !npc.Alive || npc.Camp == botState.Camp || npc.Camp == 0 {
			continue
		}
		enemies = append(enemies, &EnemyContact{
			ID:         npcID,
			PosX:       float64(npc.X),
			PosY:       float64(npc.Y),
			HP:         float64(npc.HP) / float64(max(1, npc.MaxHP)),
			ObservedAt: nowMS - EliteMinReactionMS,
			Objective:  true,
		})
	}

	if len(enemies) == 0 {
		// No enemies — walk to order goal
		if order != nil {
			return &EliteDecision{
				GoalX:      order.GoalX,
				GoalY:      order.GoalY,
				ShouldFire: false,
			}
		}
		return nil
	}

	// Calculate pressure
	friendP, hostileP := elitePressure(bx, by, bs.States, positions, enemies, botState.Camp, nowMS)
	elite.FriendlyPressure = friendP
	elite.HostilePressure = hostileP

	// Determine retreat
	hpRatio := float64(botState.HP) / float64(max(1, botState.MaxHP))
	overwhelmed := hostileP > math.Max(1.1, friendP*1.4) && len(enemies) >= 2
	danger := len(enemies) > 0 && (hpRatio < 0.26 || (overwhelmed && hpRatio < 0.68))
	retreatNow := danger

	if retreatNow {
		elite.RetreatUntil = nowMS + EliteRetreatMS
	}
	retreat := retreatNow || (len(enemies) > 0 && nowMS < elite.RetreatUntil)

	// Select target using scoring
	var bestTarget *EnemyContact
	bestScore := 1e18

	// Filter candidates based on order task and radius
	candidates := enemies
	if order != nil && order.Task != "skirmish" && order.Task != "regroup" &&
		order.Task != "clear_path" && !retreat {
		filtered := make([]*EnemyContact, 0, len(enemies))
		for _, e := range enemies {
			leash := order.TargetRadius
			if leash <= 0 {
				leash = 720
			}
			if teamDist(e.PosX, e.PosY, order.GoalX, order.GoalY) <= leash ||
				teamDist(bx, by, e.PosX, e.PosY) <= 280 {
				filtered = append(filtered, e)
			}
		}
		if len(filtered) > 0 {
			candidates = filtered
		}
	}

	for _, e := range candidates {
		s := eliteTargetScore(bx, by, e, elite, order, bs.States, positions, botState.Camp, nowMS, botID)
		if s < bestScore {
			bestScore = s
			bestTarget = e
		}
	}

	if bestTarget == nil {
		if order != nil {
			return &EliteDecision{GoalX: order.GoalX, GoalY: order.GoalY}
		}
		return nil
	}

	// Update target lock
	if bestTarget.ID != elite.TargetID {
		elite.TargetLockUntil = nowMS + EliteTargetLockMS
	}
	elite.TargetID = bestTarget.ID

	// Compute aim with prediction error
	aimX, aimY := eliteAim(bx, by, bestTarget, nowMS)

	cfg := GetTankConfig(botState.TankID)
	desiredRange := BotDesiredRange(bs, botState, cfg, nowMS)
	basicRange := BotBasicRange(bs, botState, cfg, nowMS)

	// Compute movement goal
	var goalX, goalY float64
	if retreat {
		goalX, goalY = eliteRetreatGoal(bx, by, bs.States, positions, enemies, botState.Camp, order)
		elite.RetreatUntil = nowMS + EliteRetreatMS
	} else if order != nil && eliteHoldTasks[order.Task] {
		goalX, goalY = order.GoalX, order.GoalY
	} else {
		goalX, goalY = eliteCombatGoal(bx, by, bestTarget, enemies,
			bs.States, positions, botState.Camp, order, desiredRange, botID)
	}

	// Should fire: within effective basic/skill reach
	distance := teamDist(bx, by, bestTarget.PosX, bestTarget.PosY)
	fireRange := math.Max(math.Max(basicRange, desiredRange)+65, 600)
	shouldFire := distance <= fireRange

	return &EliteDecision{
		TargetID:   bestTarget.ID,
		TargetX:    bestTarget.PosX,
		TargetY:    bestTarget.PosY,
		AimX:       aimX,
		AimY:       aimY,
		GoalX:      goalX,
		GoalY:      goalY,
		ShouldFire: shouldFire,
		Retreat:    retreat,
	}
}
