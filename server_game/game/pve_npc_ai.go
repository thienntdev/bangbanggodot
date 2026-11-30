package game

import (
	"math"
)

// ============================================================================
// PvE NPC AI System
//
// Derived from Python:
//   - pve_npc.py: NPC initialization, combat, movement
//   - pve_tactics.py: NPC patrol, targeting, firing decisions
//
// Implements: NPC patrol, target acquisition, fire decisions, special types
// ============================================================================

// --- NPC AI Constants ---

const (
	NPCPerceptionMS = 200  // NPC re-evaluation interval
	NPCPlanMS       = 800  // NPC movement replanning interval
	NPCMemoryMS     = 1800 // NPC memory of lost target
	NPCNoticeRange  = 600  // NPC detection range
	NPCStepSize     = 24   // NPC walk step size in pixels
)

// NPC template classification constants from Python pve_npc.py

// HostageNPCTemplates are NPCs that are damage-immune hostages.
var HostageNPCTemplates = map[uint32]bool{
	265: true, 266: true, 409: true, 414: true, 415: true,
	612: true, 613: true,
	1409: true, 1414: true, 353: true, 342: true,
	1350: true, 1351: true, 1353: true,
	2612: true, 2613: true, 2673: true, 2676: true,
}

// FlyingNPCTemplates are NPCs that fly (can traverse water/walls).
var FlyingNPCTemplates = map[uint32]bool{
	260: true, 626: true, 633: true, 413: true,
	311: true, 312: true, 313: true, 1436: true,
	1331: true, 2635: true, 2609: true, 2610: true,
	716: true,
}

// StationaryNPCTemplates are NPCs that don't move (turrets, etc).
var StationaryNPCTemplates = map[uint32]bool{
	224: true, 265: true, 409: true, 414: true, 415: true,
	605: true, 610: true, 612: true, 613: true, 632: true,
	410: true, 411: true, 419: true, 420: true,
	522: true, 717: true, 3110113: true,
}

// TrapNPCTemplates are NPCs that don't contribute to scoring.
var TrapNPCTemplates = map[uint32]bool{
	1350: true, 1351: true, 2612: true, 2613: true, 2673: true, 2676: true,
	517: true, 518: true, 519: true, 520: true, 524: true, 525: true, 526: true, 567: true,
	718: true, 719: true, 720: true, 721: true, 3110112: true,
	3130108: true, 3130210: true, 3130211: true,
}

// ScriptedNPCTemplates are NPCs handled by chapter-specific scripts, not generic AI.
var ScriptedNPCTemplates = map[uint32]bool{
	255: true, 261: true, 263: true, 264: true, 265: true, 266: true,
	409: true, 414: true, 415: true, 416: true, 440: true, 612: true, 613: true,
	1409: true, 1414: true, 1416: true, 1440: true, 353: true, 342: true,
	1350: true, 1351: true, 1353: true, 1354: true, 2612: true, 2613: true, 2673: true, 2676: true,
	517: true, 518: true, 519: true, 520: true, 522: true, 524: true, 525: true,
	526: true, 527: true, 567: true, 578: true,
	717: true, 718: true, 719: true, 720: true, 721: true,
	3110112: true, 3110113: true, 3110310: true, 3110312: true,
	3130108: true, 3130210: true, 3130211: true,
	3140212: true, 3160203: true,
	3150209: true, 3150210: true,
	3160111: true, 3160112: true, 3160113: true, 3160115: true, 3160116: true,
	3160211: true,
}

// --- NPC AI State ---

// NPCAIState tracks the runtime AI state for one NPC.
type NPCAIState struct {
	Template    uint32
	IsHostage   bool
	IsFlying    bool
	IsStationary bool
	IsTrap      bool
	IsScripted  bool

	// Perception
	NextPerceptionAt int64
	NextPlanAt       int64

	// Target
	TargetID         uint32
	LastTargetX      float64
	LastTargetY      float64
	HasLastTarget    bool
	ObservedAt       int64
	MemoryExpiresAt  int64

	// Movement
	GoalX   float64
	GoalY   float64
	HasGoal bool

	// Patrol
	PatrolX float64
	PatrolY float64
	Patrolling bool
}

// NewNPCAIState creates a fresh NPC AI state from template ID.
func NewNPCAIState(template uint32, nowMS int64) *NPCAIState {
	return &NPCAIState{
		Template:         template,
		IsHostage:        HostageNPCTemplates[template],
		IsFlying:         FlyingNPCTemplates[template],
		IsStationary:     StationaryNPCTemplates[template],
		IsTrap:           TrapNPCTemplates[template],
		IsScripted:       ScriptedNPCTemplates[template],
		NextPerceptionAt: nowMS + NPCPerceptionMS,
		NextPlanAt:       nowMS,
	}
}

// IsEligibleForScoring returns whether this NPC's damage counts toward PvE scoring.
func (s *NPCAIState) IsEligibleForScoring() bool {
	return !s.IsHostage && !s.IsTrap
}

// CanMove returns whether this NPC can chase targets.
func (s *NPCAIState) CanMove() bool {
	return !s.IsHostage && !s.IsStationary
}

// --- NPC AI Tick ---

// NPCTargetResult holds the result of an NPC AI tick.
type NPCTargetResult struct {
	MoveToX float64
	MoveToY float64
	DoMove  bool

	AttackTargetID uint32
	AttackX        float64
	AttackY        float64
	DoAttack       bool
}

// TickNPCAI performs one AI tick for a regular NPC.
// Called from the PvE tick loop for each enemy NPC.
func TickNPCAI(
	state *NPCAIState,
	npc *MapNPC,
	nowMS int64,
	positions map[uint32]*MemberPos,
	npcs map[uint32]*MapNPC,
) NPCTargetResult {
	var result NPCTargetResult

	if state == nil || npc == nil || !npc.Alive {
		return result
	}

	// Scripted/hostage NPCs don't use generic AI
	if state.IsScripted || state.IsHostage {
		return result
	}

	// Perception gate
	if nowMS < state.NextPerceptionAt {
		return result
	}
	state.NextPerceptionAt = nowMS + NPCPerceptionMS

	npcX := float64(npc.X)
	npcY := float64(npc.Y)
	alertRange := float64(npc.AlertRange)
	fireRange := alertRange
	if fireRange <= 0 {
		fireRange = NPCNoticeRange
	}

	// Find best target (prefer closest player, then closest NPC on opposing camp)
	var bestTarget uint32
	var bestDist float64 = 1e9
	var bestX, bestY float64
	targetFound := false

	// Check player positions
	for id, p := range positions {
		if p == nil {
			continue
		}
		dist := math.Hypot(float64(p.X)-npcX, float64(p.Y)-npcY)
		if dist <= NPCNoticeRange && dist < bestDist {
			bestTarget = id
			bestDist = dist
			bestX = float64(p.X)
			bestY = float64(p.Y)
			targetFound = true
		}
	}

	// Also check NPCs on opposing camp (player-allied NPCs)
	for id, other := range npcs {
		if other == nil || !other.Alive || other.Camp == npc.Camp || other.ID == npc.ID {
			continue
		}
		if HostageNPCTemplates[uint32(other.Type)] {
			continue // don't target hostages
		}
		dist := math.Hypot(float64(other.X)-npcX, float64(other.Y)-npcY)
		if dist <= NPCNoticeRange && dist < bestDist {
			bestTarget = id
			bestDist = dist
			bestX = float64(other.X)
			bestY = float64(other.Y)
			targetFound = true
		}
	}

	if targetFound {
		state.TargetID = bestTarget
		state.LastTargetX = bestX
		state.LastTargetY = bestY
		state.HasLastTarget = true
		state.ObservedAt = nowMS
		state.MemoryExpiresAt = nowMS + NPCMemoryMS

		// Movement (if mobile and at plan interval)
		if state.CanMove() && nowMS >= state.NextPlanAt {
			state.NextPlanAt = nowMS + NPCPlanMS

			dist := math.Hypot(bestX-npcX, bestY-npcY)
			if dist > fireRange*0.6 {
				// Move toward target
				result.MoveToX = bestX
				result.MoveToY = bestY
				result.DoMove = true
				state.GoalX = bestX
				state.GoalY = bestY
				state.HasGoal = true
			}
		}

		// Attack if in fire range
		if bestDist <= fireRange {
			result.AttackTargetID = bestTarget
			result.AttackX = bestX
			result.AttackY = bestY
			result.DoAttack = true
		}
	} else {
		// No target visible
		if state.HasLastTarget && nowMS < state.MemoryExpiresAt {
			// Move toward last known position
			if state.CanMove() && nowMS >= state.NextPlanAt {
				state.NextPlanAt = nowMS + NPCPlanMS
				result.MoveToX = state.LastTargetX
				result.MoveToY = state.LastTargetY
				result.DoMove = true
			}
		} else {
			// Lost target
			state.TargetID = 0
			state.HasLastTarget = false
			state.Patrolling = true
		}
	}

	return result
}

// --- NPC Type Helpers ---

// IsNPCEligibleForPveScoring checks if an NPC template is eligible for PvE damage scoring.
func IsNPCEligibleForPveScoring(template uint32) bool {
	if HostageNPCTemplates[template] || TrapNPCTemplates[template] {
		return false
	}
	return true
}

// IsNPCFlying returns whether this NPC template can fly.
func IsNPCFlying(template uint32) bool {
	return FlyingNPCTemplates[template]
}

// IsNPCStationary returns whether this NPC template doesn't move.
func IsNPCStationary(template uint32) bool {
	return StationaryNPCTemplates[template]
}
