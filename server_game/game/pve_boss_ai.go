package game

import (
	"math"
)

// ============================================================================
// PvE Boss AI System
//
// Derived from Python:
//   - pve_boss_tactics.py: Chapter 9 Eye & Maze bosses
//   - pve_boss_tactics_v2.py: Chapters 2-8 boss archetypes
//   - pve_tactics.py: Shared movement/targeting helpers
//
// Implements 5 boss archetypes (Heavy, Skirmisher, Air, Hunter, Siege)
// + 2 special Ch9 bosses (Eye death-ray, Maze scatter-weapon)
// ============================================================================

// --- Boss Tactics V2 Constants (Chapters 2-8) ---

const (
	BossPerceptionMS = 200  // How often the boss re-evaluates
	BossPlanMS       = 600  // Movement replanning interval
	BossMemoryMS     = 1600 // How long to remember a lost target
	BossOrbitMS      = 4000 // Strafe direction flip interval
	BossNoticeRange  = 600  // Max perception/detection range
)

// --- Chapter 9 Boss Constants ---

const (
	EyeTemplateID  = 3160211
	MazeTemplateID = 3160111

	EyeSkillID   = 1000150 // death-ray skill
	EyeRadius    = 300     // AoE damage radius
	EyeRange     = 800     // max targeting range
	EyeWarningMS = 2000    // telegraph duration before ray fires
	EyeGapMS     = 450     // delay between consecutive shots in burst
	GuardCap     = 3       // max simultaneous guards alive
	GuardGraceMS = 1200    // grace period before new guard can attack
)

// EyeRecoveryMS is cooldown after a full burst, keyed by phase.
var EyeRecoveryMS = map[int]int64{
	1: 2500,
	2: 2300,
	3: 1800,
}

// GuardWaveTemplates defines guard NPC templates per phase.
var GuardWaveTemplates = map[int][2]uint32{
	1: {3160201, 3160210},
	2: {3160210, 3160202},
	3: {3160201, 3160202},
}

// MazePreferredRange is engagement range per phase for the Maze boss.
var MazePreferredRange = [3]float64{384, 312, 240}

// --- Boss V2 Bindings (MapID, NPCTemplate) → Archetype ---

// BossV2BindingKey is a composite key of (MapID, NPCTemplate).
type BossV2BindingKey struct {
	MapID       uint32
	NPCTemplate uint32
}

// BossV2Bindings maps specific (map, npc) pairs to archetype strings.
var BossV2Bindings = map[BossV2BindingKey]string{
	{211, 614}:       "heavy",
	{212, 625}:       "skirmisher",
	{213, 633}:       "air",
	{401, 413}:       "air",
	{403, 422}:       "skirmisher",
	{405, 1437}:      "skirmisher",
	{406, 1430}:      "heavy",
	{302, 346}:       "siege",
	{303, 347}:       "siege",
	{303, 359}:       "siege",
	{304, 1331}:      "air",
	{306, 1332}:      "heavy",
	{702, 2641}:      "heavy",
	{703, 2610}:      "air",
	{503, 515}:       "hunter",
	{506, 566}:       "skirmisher",
	{602, 710}:       "heavy",
	{603, 715}:       "skirmisher",
	{30101, 3110108}: "skirmisher",
	{30102, 3110211}: "skirmisher",
	{31201, 3120106}: "hunter",
	{31202, 3120209}: "skirmisher",
	{31203, 3120309}: "skirmisher",
	{31302, 3130209}: "skirmisher",
	{31303, 3130313}: "skirmisher",
	{31401, 3140111}: "hunter",
	{31402, 3140209}: "skirmisher",
	{31403, 3140314}: "skirmisher",
	{31501, 3150109}: "skirmisher",
	{31502, 3150208}: "skirmisher",
	{31503, 3150314}: "skirmisher",
}

// NoLeadWeapons are weapons that already track/resolve instantly — no predictive lead.
var NoLeadWeapons = map[uint32]bool{
	1000009: true, 1000015: true, 1000025: true, 1000026: true,
	1000031: true, 1000032: true, 1000033: true, 1000039: true,
	1000056: true, 1000088: true, 1000120: true, 1000123: true,
}

// SplashRadii maps splash weapons to their AoE radii for cluster scoring.
var SplashRadii = map[uint32]float64{
	1000004: 144,
	1000010: 108,
	1000017: 108,
	1000030: 216,
}

// --- Boss AI State ---

// BossAIState tracks the runtime AI state for one boss NPC.
type BossAIState struct {
	Archetype string // "heavy", "skirmisher", "air", "hunter", "siege"
	Phase     int    // 1, 2, or 3 (ratchets up only)

	// Perception timing
	NextPerceptionAt int64 // next perception tick (ms)
	NextPlanAt       int64 // next movement plan time (ms)
	MemoryExpiresAt  int64 // when memory of lost target expires

	// Target tracking
	TargetID         uint32
	TargetGeneration int
	LastTargetX      float64
	LastTargetY      float64
	HasLastTarget    bool
	ObservedAt       int64

	// Movement
	GoalX     float64
	GoalY     float64
	HasGoal   bool
	Side      int     // +1 or -1 strafe direction
	OrbitFlip int64   // next orbit direction flip time

	// Eye boss specifics
	Remaining  int   // shots remaining in current burst
	CyclePhase int   // phase when burst started
	WaveDueAt  int64 // next allowed summon time
	CastActive bool  // whether a death-ray cast is in progress
	CastEndAt  int64 // when current cast finishes

	// Maze boss specifics
	PhaseGap int64 // cooldown before next movement plan
}

// NewBossAIState creates a fresh boss AI state.
func NewBossAIState(archetype string, nowMS int64) *BossAIState {
	side := 1
	return &BossAIState{
		Archetype:        archetype,
		Phase:            1,
		NextPerceptionAt: nowMS + BossPerceptionMS,
		NextPlanAt:       nowMS,
		Side:             side,
		OrbitFlip:        nowMS + BossOrbitMS,
	}
}

// --- Phase Transition ---

// UpdatePhase computes the phase from HP and ratchets up (never down).
// Python: hp <= 35% → 3, hp <= 70% → 2, else → 1
func (s *BossAIState) UpdatePhase(hp, maxHP int32) bool {
	if maxHP <= 0 {
		return false
	}
	ratio := float64(hp) / float64(maxHP)
	newPhase := 1
	if ratio <= 0.35 {
		newPhase = 3
	} else if ratio <= 0.70 {
		newPhase = 2
	}
	if newPhase > s.Phase {
		s.Phase = newPhase
		return true
	}
	return false
}

// --- Preferred Range Calculation per Archetype ---

// PreferredRange returns the ideal engagement distance for the archetype/phase.
func (s *BossAIState) PreferredRange(fireRange float64) float64 {
	phase := s.Phase
	if phase < 1 {
		phase = 1
	}
	if phase > 3 {
		phase = 3
	}
	switch s.Archetype {
	case "heavy":
		// 0.78, 0.70, 0.60
		factors := [3]float64{0.78, 0.70, 0.60}
		r := fireRange * factors[phase-1]
		if r < 120 {
			r = 120
		}
		return r
	case "skirmisher":
		// 0.76, 0.64, 0.52
		factors := [3]float64{0.76, 0.64, 0.52}
		r := fireRange * factors[phase-1]
		if r < 120 {
			r = 120
		}
		return r
	case "air":
		// 0.80, 0.68, 0.56
		factors := [3]float64{0.80, 0.68, 0.56}
		return fireRange * factors[phase-1]
	case "hunter":
		// max(48, range * (0.68, 0.60, 0.52))
		factors := [3]float64{0.68, 0.60, 0.52}
		r := fireRange * factors[phase-1]
		if r < 48 {
			r = 48
		}
		return r
	case "siege":
		return 0 // stationary, no preferred range
	default:
		return fireRange * 0.70
	}
}

// --- Lead Prediction ---

// LeadLimit returns the max lead distance for firing aim per phase.
func (s *BossAIState) LeadLimit() float64 {
	switch s.Phase {
	case 1:
		return 0
	case 2:
		return 48
	case 3:
		return 96
	default:
		return 0
	}
}

// PredictTarget predicts where the target will be in horizonMS milliseconds.
// Returns (predictedX, predictedY) clamped to maxLeadPx from current position.
func PredictTarget(targetX, targetY, velX, velY float64, horizonMS float64, maxLeadPx float64) (float64, float64) {
	if maxLeadPx <= 0 || horizonMS <= 0 {
		return targetX, targetY
	}
	// Extrapolate position
	dt := horizonMS / 1000.0
	predX := targetX + velX*dt
	predY := targetY + velY*dt

	// Clamp lead distance
	dx := predX - targetX
	dy := predY - targetY
	dist := math.Hypot(dx, dy)
	if dist > maxLeadPx {
		scale := maxLeadPx / dist
		predX = targetX + dx*scale
		predY = targetY + dy*scale
	}
	return predX, predY
}

// --- Boss V2 Targeting ---

// BossTargetScore computes a targeting score for a candidate target.
// Lower score = better target.
func BossTargetScore(
	bossX, bossY float64,
	targetX, targetY float64,
	targetIsNPC bool,
	distToTarget float64,
	fireRange float64,
	hasWeaponLine bool,
	clusterCount int,
) float64 {
	score := distToTarget

	// Blocked penalty (wall/water blocks shot)
	if !hasWeaponLine {
		score += 900
	}
	// Out of range penalty
	if distToTarget > fireRange {
		score += 180
	}
	// NPC penalty (prefer players)
	if targetIsNPC {
		score += 48
	}
	// Cluster bonus (splash value)
	if clusterCount > 3 {
		clusterCount = 3
	}
	score -= float64(clusterCount) * 56

	return score
}

// --- Boss AI Tick (Main Entry Point) ---

// TickBossAI performs one AI tick for a boss NPC, returning movement/attack decisions.
// This is called from the PvE tick loop in battle_modes.go.
// Returns: (wantMoveToX, wantMoveToY, wantMoveBool, wantAttackTargetID, attackX, attackY, wantAttackBool)
func TickBossAI(
	state *BossAIState,
	boss *MapNPC,
	nowMS int64,
	positions map[uint32]*MemberPos,
	npcs map[uint32]*MapNPC,
	mapBounds ArenaBounds,
) (moveX, moveY float64, doMove bool, attackTarget uint32, atkX, atkY float64, doAttack bool) {

	if state == nil || boss == nil || !boss.Alive {
		return
	}

	// Phase update
	phaseChanged := state.UpdatePhase(boss.HP, boss.MaxHP)
	if phaseChanged {
		state.NextPlanAt = nowMS // immediate replan on phase change
	}

	// Orbit/strafe direction flip (every 4000ms)
	if nowMS >= state.OrbitFlip {
		turns := 1 + (nowMS-state.OrbitFlip)/BossOrbitMS
		if turns%2 == 1 {
			state.Side = -state.Side
		}
		state.OrbitFlip += turns * BossOrbitMS
	}

	// Perception gate
	if nowMS < state.NextPerceptionAt {
		return
	}
	state.NextPerceptionAt = nowMS + BossPerceptionMS

	bossX := float64(boss.X)
	bossY := float64(boss.Y)
	fireRange := float64(boss.AlertRange)

	// Find best target
	var bestTarget uint32
	var bestScore float64 = 1e9
	var bestX, bestY float64
	var targetFound bool

	for id, p := range positions {
		if p == nil {
			continue
		}
		dist := math.Hypot(float64(p.X)-bossX, float64(p.Y)-bossY)
		if dist > BossNoticeRange {
			continue
		}
		// Simple weapon line check (no water/wall check in simplified Go version)
		hasLine := true
		score := BossTargetScore(bossX, bossY, float64(p.X), float64(p.Y), false, dist, fireRange, hasLine, 0)
		// Hysteresis: keep current target if score is close
		if id == state.TargetID && score <= bestScore+72 {
			bestTarget = id
			bestScore = score
			bestX = float64(p.X)
			bestY = float64(p.Y)
			targetFound = true
		} else if score < bestScore {
			bestTarget = id
			bestScore = score
			bestX = float64(p.X)
			bestY = float64(p.Y)
			targetFound = true
		}
	}

	// Also consider NPC allies as targets (for enemy bosses targeting player NPCs)
	for id, npc := range npcs {
		if npc == nil || !npc.Alive || npc.Camp == boss.Camp || npc.ID == boss.ID {
			continue
		}
		dist := math.Hypot(float64(npc.X)-bossX, float64(npc.Y)-bossY)
		if dist > BossNoticeRange {
			continue
		}
		score := BossTargetScore(bossX, bossY, float64(npc.X), float64(npc.Y), true, dist, fireRange, true, 0)
		if score < bestScore {
			bestTarget = id
			bestScore = score
			bestX = float64(npc.X)
			bestY = float64(npc.Y)
			targetFound = true
		}
	}

	if targetFound {
		state.TargetID = bestTarget
		state.LastTargetX = bestX
		state.LastTargetY = bestY
		state.HasLastTarget = true
		state.ObservedAt = nowMS
		state.MemoryExpiresAt = nowMS + BossMemoryMS

		// Movement decision (at plan intervals)
		if nowMS >= state.NextPlanAt {
			state.NextPlanAt = nowMS + BossPlanMS
			preferredRange := state.PreferredRange(fireRange)

			if state.Archetype != "siege" {
				// Move toward preferred engagement range
				dist := math.Hypot(bestX-bossX, bestY-bossY)
				if dist > 1 {
					// Compute goal position at preferred range from target
					ratio := preferredRange / dist
					goalX := bestX + (bossX-bestX)*ratio
					goalY := bestY + (bossY-bestY)*ratio

					// Add strafe offset for skirmisher/air
					if state.Archetype == "skirmisher" || state.Archetype == "air" {
						perpX := -(bestY - bossY) / dist * 48 * float64(state.Side)
						perpY := (bestX - bossX) / dist * 48 * float64(state.Side)
						goalX += perpX
						goalY += perpY
					}

					// Clamp to map bounds
					if goalX < float64(mapBounds.Left+36) {
						goalX = float64(mapBounds.Left + 36)
					}
					if goalX > float64(mapBounds.Right-36) {
						goalX = float64(mapBounds.Right - 36)
					}
					if goalY < float64(mapBounds.Top+36) {
						goalY = float64(mapBounds.Top + 36)
					}
					if goalY > float64(mapBounds.Bottom-36) {
						goalY = float64(mapBounds.Bottom - 36)
					}

					state.GoalX = goalX
					state.GoalY = goalY
					state.HasGoal = true
				}
			}
		}

		// Attack decision
		dist := math.Hypot(bestX-bossX, bestY-bossY)
		if dist <= fireRange {
			aimX, aimY := bestX, bestY
			// Apply lead prediction for phase 2+
			limit := state.LeadLimit()
			if limit > 0 && !NoLeadWeapons[uint32(boss.Attack)] {
				// Simple lead based on target position delta
				horizonMS := 450.0
				aimX, aimY = PredictTarget(bestX, bestY, 0, 0, horizonMS, limit)
			}
			attackTarget = bestTarget
			atkX = aimX
			atkY = aimY
			doAttack = true
		}
	} else {
		// No target visible
		if state.HasLastTarget && nowMS < state.MemoryExpiresAt && state.Archetype != "siege" {
			// Move toward last known position
			state.GoalX = state.LastTargetX
			state.GoalY = state.LastTargetY
			state.HasGoal = true
		} else {
			state.TargetID = 0
			state.HasLastTarget = false
		}
	}

	// Output movement
	if state.HasGoal && state.Archetype != "siege" {
		moveX = state.GoalX
		moveY = state.GoalY
		doMove = true
	}

	return
}

// --- Eye Boss Special Tick ---

// TickEyeBoss performs the Eye boss's death-ray AI tick.
// Returns: (burstShotsRemaining, attackTargetID, aimX, aimY, doAttack, summonGuards)
func TickEyeBoss(
	state *BossAIState,
	boss *MapNPC,
	nowMS int64,
	positions map[uint32]*MemberPos,
) (attackTarget uint32, aimX, aimY float64, doAttack bool, summonPhase int) {

	if state == nil || boss == nil || !boss.Alive {
		return
	}

	// Phase update
	state.UpdatePhase(boss.HP, boss.MaxHP)

	// Perception gate
	if nowMS < state.NextPerceptionAt {
		return
	}
	state.NextPerceptionAt = nowMS + BossPerceptionMS

	bossX := float64(boss.X)
	bossY := float64(boss.Y)

	// Find target within EyeRange
	var bestTarget uint32
	var bestDist float64 = 1e9
	var bestX, bestY float64
	targetFound := false

	for id, p := range positions {
		if p == nil {
			continue
		}
		dist := math.Hypot(float64(p.X)-bossX, float64(p.Y)-bossY)
		if dist <= EyeRange && dist < bestDist {
			bestTarget = id
			bestDist = dist
			bestX = float64(p.X)
			bestY = float64(p.Y)
			targetFound = true
		}
	}

	// Guard summoning
	if nowMS >= state.WaveDueAt {
		state.WaveDueAt = nowMS + 1500
		// Count alive guards
		// summonPhase > 0 means "summon a guard from phase X"
		for phase := 1; phase <= state.Phase; phase++ {
			cursor := 0
			if phase == 2 {
				cursor = state.CyclePhase // reuse as wave cursor storage
			}
			if cursor < 2 {
				summonPhase = phase
				break
			}
		}
	}

	if !targetFound {
		return
	}

	// Cast check
	if state.CastActive && nowMS >= state.CastEndAt {
		// Cast completed — fire the ray
		state.CastActive = false
		state.Remaining--
		if state.Remaining > 0 {
			state.NextPerceptionAt = nowMS + EyeGapMS
		} else {
			recovery := EyeRecoveryMS[state.CyclePhase]
			if recovery == 0 {
				recovery = 2500
			}
			state.NextPerceptionAt = nowMS + recovery
		}
		attackTarget = bestTarget
		aimX = bestX
		aimY = bestY
		doAttack = true
		return
	}

	// Start new burst
	if !state.CastActive && nowMS >= state.NextPerceptionAt {
		if state.Remaining <= 0 {
			state.Remaining = state.Phase // phase 1=1 shot, phase 2=2, phase 3=3
			state.CyclePhase = state.Phase
		}

		// Predict aim for phase 2+
		aimX, aimY = bestX, bestY
		if state.Phase >= 2 {
			aimX, aimY = PredictTarget(bestX, bestY, 0, 0, 550, 96)
		}

		// Start cast
		state.CastActive = true
		state.CastEndAt = nowMS + EyeWarningMS
		// Telegraph sent here (caller handles the actual packet)
	}

	return
}

// --- Maze Boss Special Tick ---

// TickMazeBoss performs the Maze boss tick with scatter weapon.
// Same movement as normal boss but with phase-specific preferred ranges.
func TickMazeBoss(
	state *BossAIState,
	boss *MapNPC,
	nowMS int64,
	positions map[uint32]*MemberPos,
	mapBounds ArenaBounds,
) (moveX, moveY float64, doMove bool, attackTarget uint32, atkX, atkY float64, doAttack bool) {

	if state == nil || boss == nil || !boss.Alive {
		return
	}

	// Phase update
	state.UpdatePhase(boss.HP, boss.MaxHP)

	// Use maze-specific preferred range
	if nowMS < state.NextPerceptionAt {
		return
	}
	state.NextPerceptionAt = nowMS + BossPerceptionMS

	bossX := float64(boss.X)
	bossY := float64(boss.Y)

	// Find target within notice range (600)
	var bestTarget uint32
	var bestDist float64 = 1e9
	var bestX, bestY float64
	targetFound := false

	for id, p := range positions {
		if p == nil {
			continue
		}
		dist := math.Hypot(float64(p.X)-bossX, float64(p.Y)-bossY)
		if dist <= 600 && dist < bestDist {
			bestTarget = id
			bestDist = dist
			bestX = float64(p.X)
			bestY = float64(p.Y)
			targetFound = true
		}
	}

	if targetFound {
		state.TargetID = bestTarget
		state.LastTargetX = bestX
		state.LastTargetY = bestY
		state.HasLastTarget = true
		state.ObservedAt = nowMS

		// Movement plan
		if nowMS >= state.PhaseGap {
			state.PhaseGap = nowMS + 900
			phase := state.Phase
			if phase < 1 {
				phase = 1
			}
			if phase > 3 {
				phase = 3
			}
			preferredRange := MazePreferredRange[phase-1]

			dist := math.Hypot(bestX-bossX, bestY-bossY)
			if dist > 1 {
				ratio := preferredRange / dist
				goalX := bestX + (bossX-bestX)*ratio
				goalY := bestY + (bossY-bestY)*ratio

				// Add strafe
				perpX := -(bestY - bossY) / dist * 36 * float64(state.Side)
				perpY := (bestX - bossX) / dist * 36 * float64(state.Side)
				goalX += perpX
				goalY += perpY

				state.GoalX = goalX
				state.GoalY = goalY
				state.HasGoal = true
			}
		}

		// Attack if in range
		fireRange := 600.0
		if bestDist <= fireRange {
			aimX, aimY := bestX, bestY
			if state.Phase >= 2 {
				aimX, aimY = PredictTarget(bestX, bestY, 0, 0, 550, 96)
			}
			attackTarget = bestTarget
			atkX = aimX
			atkY = aimY
			doAttack = true
		}
	} else {
		// No target — memory or patrol
		if state.HasLastTarget && nowMS-state.ObservedAt <= BossMemoryMS {
			state.GoalX = state.LastTargetX
			state.GoalY = state.LastTargetY
			state.HasGoal = true
		} else {
			state.HasLastTarget = false
		}
	}

	if state.HasGoal {
		moveX = state.GoalX
		moveY = state.GoalY
		doMove = true
	}

	return
}
