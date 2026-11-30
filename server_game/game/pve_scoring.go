package game

// ============================================================================
// PvE Scoring / Grading System
//
// Derived from Python pve_scoring.py (M29 helper-weighted grading)
//
// Tracks HP damage dealt to eligible NPCs, then at settlement computes a
// 5-grade evaluation: [total, harm, dead, time, helper]
// Each grade is 0-7 (0=lost, 3=minimum, 7=SSS)
// ============================================================================

// --- Grading Rule Tables ---
// From Python RULES dict, frozen into the world state at run start.

// GradeEntry represents a threshold → (grade, points) mapping.
type GradeEntry struct {
	Threshold int
	Grade     int
	Points    int
}

// TotalGradeEntry represents a total-points → grade mapping.
type TotalGradeEntry struct {
	Threshold int
	Grade     int
}

// HelperGradeRules: if helperPower*100 >= recommendedPower*percent → (grade, points)
var HelperGradeRules = []GradeEntry{
	{125, 7, 20},
	{100, 6, 18},
	{80, 5, 14},
	{50, 4, 10},
	{0, 3, 5},
}

// NoHelperGrade: grade and points when no helper.
var NoHelperGrade = [2]int{3, 0}

// HarmGradeRules: if damage*100 >= totalHP*percent → (grade, points)
var HarmGradeRules = []GradeEntry{
	{85, 5, 35},
	{65, 4, 25},
	{0, 3, 10},
}

// DeadGradeRules: if deaths <= count → (grade, points)
var DeadGradeRules = []GradeEntry{
	{0, 5, 25},
	{1, 4, 12},
	{2, 3, 0},
}

// TimeGradeRules: if elapsed*100 <= target*percent → (grade, points)
var TimeGradeRules = []GradeEntry{
	{100, 5, 20},
	{150, 4, 16},
	{200, 3, 8},
}

// SlowTimeGrade: fallback when too slow.
var SlowTimeGrade = [2]int{3, 0}

// TotalGradeRules: if totalPoints >= threshold → grade
var TotalGradeRules = []TotalGradeEntry{
	{90, 7},
	{80, 6},
	{65, 5},
	{50, 4},
	{0, 3},
}

// SSSRequirements: all must be met + must have won to be eligible for grade 7.
type SSSReqs struct {
	DamagePercent int // damage*100 >= totalHP * this
	MaximumDeaths int // deaths <= this
	TimePercent   int // elapsed*100 <= target * this
}

var SSSRequirements = SSSReqs{
	DamagePercent: 85,
	MaximumDeaths: 0,
	TimePercent:   150,
}

// --- PvE Scoring State ---

// PveScoringState tracks damage accumulation during a PvE run.
type PveScoringState struct {
	// Per-NPC HP ledger: npcID → {maxHP, lowestHP}
	Ledger map[uint32]*NPCHPLedger

	// Cumulative credited damage
	TotalDamage int64
	// Total eligible HP pool
	TotalHP int64
}

// NPCHPLedger tracks the HP budget for a single NPC.
type NPCHPLedger struct {
	MaxHP   int32 // maximum HP (at spawn)
	LowestHP int32 // lowest HP seen (ratchets down, never up)
}

// NewPveScoringState creates a fresh scoring state.
func NewPveScoringState() *PveScoringState {
	return &PveScoringState{
		Ledger: make(map[uint32]*NPCHPLedger),
	}
}

// RecordHP records an HP change on an eligible NPC.
// Called each time an NPC takes damage during the PvE run.
// Python logic: only "fresh" damage below the previous lowest counts.
// Healing never resets the HP budget.
func (s *PveScoringState) RecordHP(npcID uint32, currentHP, maxHP int32, isCredited bool) {
	entry, ok := s.Ledger[npcID]
	if !ok {
		entry = &NPCHPLedger{
			MaxHP:    maxHP,
			LowestHP: maxHP,
		}
		s.Ledger[npcID] = entry
		s.TotalHP += int64(maxHP)
	}

	// Clamp current HP to [0, maxHP]
	remaining := currentHP
	if remaining < 0 {
		remaining = 0
	}
	if remaining > entry.MaxHP {
		remaining = entry.MaxHP
	}

	// Only count fresh damage below previous lowest
	fresh := entry.LowestHP - remaining
	if fresh < 0 {
		fresh = 0
	}

	// Ratchet down
	if remaining < entry.LowestHP {
		entry.LowestHP = remaining
	}

	// Credit damage
	if isCredited && fresh > 0 {
		s.TotalDamage += int64(fresh)
	}
}

// --- PvE Grading ---

// PveGrades holds the 5-grade evaluation result.
type PveGrades struct {
	Total  int // 0-7
	Harm   int // 0-7
	Dead   int // 0-7
	Time   int // 0-7
	Helper int // 0-7

	// Point breakdown
	TotalPoints   int
	HarmPoints    int
	DeadPoints    int
	TimePoints    int
	HelperPoints  int

	EligibleSSS bool
}

// AsSlice returns the 5 grades as a [5]int in Python order: [total, harm, dead, time, helper].
func (g *PveGrades) AsSlice() [5]int {
	return [5]int{g.Total, g.Harm, g.Dead, g.Time, g.Helper}
}

// Stars returns a 1-3 star evaluation from the total grade.
// Python: grades[0] is used for star display.
func (g *PveGrades) Stars() int {
	switch {
	case g.Total >= 6:
		return 3
	case g.Total >= 4:
		return 2
	default:
		return 1
	}
}

// ComputePveGrades calculates the full PvE grading evaluation.
//
// Parameters:
//   - won: whether the player won (killed the boss / cleared all waves)
//   - damage: total credited damage dealt to eligible NPCs
//   - totalHP: total eligible HP pool of all NPCs
//   - deaths: player death count during the run
//   - elapsedSec: total elapsed time in seconds
//   - targetSec: target time in seconds (from MapTemplate_table.xml, clamped 180-360)
//   - helperPower: helper power (0 if no helper)
//   - recommendedPower: recommended power for this map
func ComputePveGrades(
	won bool,
	damage, totalHP int64,
	deaths, elapsedSec, targetSec int,
	helperPower, recommendedPower int,
) *PveGrades {
	g := &PveGrades{}

	if !won {
		// All zeros if lost
		return g
	}

	// 1. HELPER GRADE
	if helperPower > 0 && recommendedPower > 0 {
		for _, rule := range HelperGradeRules {
			if helperPower*100 >= recommendedPower*rule.Threshold {
				g.Helper = rule.Grade
				g.HelperPoints = rule.Points
				break
			}
		}
	} else {
		g.Helper = NoHelperGrade[0]
		g.HelperPoints = NoHelperGrade[1]
	}

	// 2. HARM GRADE
	for _, rule := range HarmGradeRules {
		if totalHP > 0 && damage*100 >= totalHP*int64(rule.Threshold) {
			g.Harm = rule.Grade
			g.HarmPoints = rule.Points
			break
		} else if rule.Threshold == 0 {
			g.Harm = rule.Grade
			g.HarmPoints = rule.Points
			break
		}
	}

	// 3. DEAD GRADE
	for i, rule := range DeadGradeRules {
		if deaths <= rule.Threshold || i == len(DeadGradeRules)-1 {
			g.Dead = rule.Grade
			g.DeadPoints = rule.Points
			break
		}
	}

	// 4. TIME GRADE
	timeGraded := false
	if targetSec > 0 {
		for _, rule := range TimeGradeRules {
			if elapsedSec*100 <= targetSec*rule.Threshold {
				g.Time = rule.Grade
				g.TimePoints = rule.Points
				timeGraded = true
				break
			}
		}
	}
	if !timeGraded {
		g.Time = SlowTimeGrade[0]
		g.TimePoints = SlowTimeGrade[1]
	}

	// 5. TOTAL POINTS
	g.TotalPoints = g.HelperPoints + g.HarmPoints + g.DeadPoints + g.TimePoints

	// 6. SSS ELIGIBILITY
	g.EligibleSSS = won && totalHP > 0 &&
		damage*100 >= totalHP*int64(SSSRequirements.DamagePercent) &&
		deaths <= SSSRequirements.MaximumDeaths &&
		(targetSec <= 0 || elapsedSec*100 <= targetSec*SSSRequirements.TimePercent)

	// 7. TOTAL GRADE
	for _, rule := range TotalGradeRules {
		if g.TotalPoints >= rule.Threshold {
			g.Total = rule.Grade
			break
		}
	}
	// Cap at 6 if not SSS-eligible
	if !g.EligibleSSS && g.Total > 6 {
		g.Total = 6
	}

	return g
}

// DefaultTargetSeconds returns the default target time for PvE grading.
// Python: clamp(nPassTime from MapTemplate_table.xml, 180, 360), default 300.
func DefaultTargetSeconds(chapter uint8) int {
	switch {
	case chapter <= 2:
		return 180
	case chapter <= 5:
		return 240
	case chapter <= 7:
		return 300
	default:
		return 360
	}
}

// PveMapTargetSeconds overrides the per-chapter default.
// Python reads nPassTime from MapTemplate_table.xml per map (clamped 180-360 for Ch4+).
var PveMapTargetSeconds = map[uint32]int{
	// Chapter 1
	201: 160, 204: 180, 205: 200, 203: 160, 206: 240,
	// Chapter 2
	211: 200, 212: 220, 213: 200, 401: 180, 402: 220, 403: 240,
	// Chapter 3
	404: 220, 405: 240, 406: 220, 301: 240, 302: 260, 303: 260, 13101: 240,
	// Chapter 4
	701: 360, 702: 360, 703: 360, 304: 300, 305: 360, 5305: 300, 306: 360, 23101: 240,
	// Chapter 5
	501: 300, 502: 300, 5502: 360, 503: 360, 504: 360, 505: 360, 506: 300, 33101: 240,
	// Chapter 6
	601: 300, 602: 360, 603: 360, 30101: 360, 30102: 360, 30103: 360,
	// Chapter 7
	31201: 300, 31202: 240, 31203: 300, 31301: 360, 31302: 240, 31303: 360,
	// Chapter 8
	31401: 300, 31402: 360, 31403: 240, 31501: 240, 31502: 360, 31503: 360,
	// Chapter 9
	31601: 240, 31602: 240,
}

// GetTargetSecondsForMap returns the target completion seconds for a PvE map.
func GetTargetSecondsForMap(mapID uint32, chapter uint8) int {
	if ts, ok := lookupMapValue(PveMapTargetSeconds, mapID); ok {
		return ts
	}
	// Default based on chapter
	return 180 + int(chapter)*30
}
