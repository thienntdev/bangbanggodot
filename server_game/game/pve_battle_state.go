package game

import "math"

// ============================================================================
// PvE Battle State — Enhanced Mechanics Handler
//
// Extends PveMechanicHandler with full per-map awareness:
//   - Stage-based spawn progression
//   - Zone-trigger spawning (Ch7-9)
//   - NPC death tracking for win condition checks
//   - Escort progress with prerequisite tracking
//   - Bomb puzzle with per-map layouts
//   - Hazard damage application
//   - Scoring integration
// ============================================================================

// PveBattleState tracks the full PvE runtime state for one battle.
type PveBattleState struct {
	MapID   uint32
	Chapter uint8
	IsHard  bool

	// Win condition tracking
	WinCondition    PveWinCondition
	GoalKillsNeeded int
	GoalKillsDone   int
	BossAlive       bool
	BossTemplateID  uint32
	BossNPCID       uint32 // runtime NPC ID of the boss
	Finished        bool
	Won             bool

	// Stage progression (stage-based maps)
	CurrentStage int
	MaxStages    int
	StageCleared bool // current stage fully cleared

	// Zone tracking (zone-based maps Ch7-9)
	ZoneBased       bool
	TriggeredZones  map[int]bool
	ActiveCrossings map[int]bool

	// Escort tracking
	Escorts          []PveEscortState
	EscortPrereq     int  // how many escorts must finish before boss
	EscortsDone      int
	BossSpawnBlocked bool // true until escort prereq met

	// Mechanic handler (doors, hostages, etc.)
	Mechanics *PveMechanicHandler

	// NPC tracking
	AliveEnemyCount int
	TotalKills      int
	RuleKills       map[uint32]int // template → kill count

	// Scoring
	Scoring *PveScoringState

	// Hazard state
	HazardCooldowns map[int]int64 // hazardIndex → next allowed trigger time

	// Bomb puzzle
	BombsTotal   int
	BombsDefused int
}

// PveEscortState tracks one escort NPC's progress.
type PveEscortState struct {
	NPCTemplate uint32
	NPCID       uint32  // runtime NPC ID
	Active      bool
	Progress    float64 // 0.0 to 1.0
	EndX, EndY  float64
	Speed       float64
	Complete    bool
}

// NewPveBattleState creates a full PvE battle state from map and chapter info.
func NewPveBattleState(mapID uint32, chapter uint8, isHard bool) *PveBattleState {
	bs := &PveBattleState{
		MapID:           mapID,
		Chapter:         chapter,
		IsHard:          isHard,
		WinCondition:    GetWinConditionForMap(mapID),
		TriggeredZones:  make(map[int]bool),
		ActiveCrossings: make(map[int]bool),
		RuleKills:       make(map[uint32]int),
		HazardCooldowns: make(map[int]int64),
		Scoring:         NewPveScoringState(),
	}

	// Boss setup
	if bossTPL, ok := GetBossTemplateForMap(mapID); ok {
		bs.BossTemplateID = bossTPL
		bs.BossAlive = true
	}

	// Win condition
	if bs.WinCondition == WinGoalKills {
		bs.GoalKillsNeeded = GetGoalKillsForMap(mapID)
	}

	// Map config
	mapCfg := GetPveMapConfig(mapID)
	if mapCfg != nil {
		bs.ZoneBased = mapCfg.ZoneBased

		// Stages
		if len(mapCfg.Stages) > 0 {
			bs.MaxStages = len(mapCfg.Stages)
		} else {
			bs.MaxStages = GetWaveCountForMap(mapID, chapter)
		}

		// Escorts
		bs.EscortPrereq = mapCfg.EscortPrereq
		bs.BossSpawnBlocked = bs.EscortPrereq > 0
		for _, esc := range mapCfg.Escorts {
			bs.Escorts = append(bs.Escorts, PveEscortState{
				NPCTemplate: esc.NPCTemplate,
				EndX:        esc.EndX,
				EndY:        esc.EndY,
				Speed:       esc.Speed,
			})
		}

		// Bombs
		bs.BombsTotal = len(mapCfg.Bombs)
	} else {
		bs.MaxStages = GetWaveCountForMap(mapID, chapter)
	}

	// Mechanics handler
	bs.Mechanics = NewPveMechanicHandler(mapID, chapter)

	return bs
}

// --- Event Handlers ---

// OnNPCSpawn records an NPC spawn.
func (bs *PveBattleState) OnNPCSpawn(npcID uint32, template uint32, maxHP int32, isEnemy bool) {
	if bs == nil {
		return
	}
	if isEnemy {
		bs.AliveEnemyCount++
	}
	if template == bs.BossTemplateID {
		bs.BossNPCID = npcID
		bs.BossAlive = true
	}
	// Record for scoring
	if IsNPCEligibleForPveScoring(template) {
		bs.Scoring.RecordHP(npcID, maxHP, maxHP, false)
	}
}

// OnNPCDeath handles an NPC death and checks win conditions.
func (bs *PveBattleState) OnNPCDeath(npcID uint32, template uint32) []PveMechanicEvent {
	if bs == nil || bs.Finished {
		return nil
	}

	var events []PveMechanicEvent

	bs.AliveEnemyCount--
	if bs.AliveEnemyCount < 0 {
		bs.AliveEnemyCount = 0
	}
	bs.TotalKills++
	bs.RuleKills[template]++

	// Boss killed
	if npcID == bs.BossNPCID || template == bs.BossTemplateID {
		bs.BossAlive = false
		events = append(events, PveMechanicEvent{Type: "boss_killed", Value: int(template)})
	}

	// Goal kills check
	if bs.WinCondition == WinGoalKills {
		bs.GoalKillsDone++
	}

	// Stage clear check
	if !bs.ZoneBased && bs.AliveEnemyCount <= 0 && bs.CurrentStage < bs.MaxStages {
		bs.StageCleared = true
		events = append(events, PveMechanicEvent{Type: "stage_cleared", Value: bs.CurrentStage})
	}

	return events
}

// OnNPCDamage records damage for scoring.
func (bs *PveBattleState) OnNPCDamage(npcID uint32, currentHP, maxHP int32, template uint32) {
	if bs == nil {
		return
	}
	eligible := IsNPCEligibleForPveScoring(template)
	bs.Scoring.RecordHP(npcID, currentHP, maxHP, eligible)
}

// AdvanceStage moves to the next stage. Returns the stage config if available.
func (bs *PveBattleState) AdvanceStage() *PveStageConfig {
	if bs == nil || bs.ZoneBased || bs.CurrentStage >= bs.MaxStages {
		return nil
	}
	bs.CurrentStage++
	bs.StageCleared = false

	mapCfg := GetPveMapConfig(bs.MapID)
	if mapCfg != nil && bs.CurrentStage-1 < len(mapCfg.Stages) {
		stage := mapCfg.Stages[bs.CurrentStage-1]
		return &stage
	}
	return nil
}

// OnZoneEnter handles a player entering a zone (for zone-based maps).
func (bs *PveBattleState) OnZoneEnter(charID uint32, zoneID int) []PveMechanicEvent {
	if bs == nil || bs.Finished {
		return nil
	}

	var events []PveMechanicEvent

	// Delegate to basic mechanic handler first
	if mechEvents := bs.Mechanics.OnZoneTrigger(charID, zoneID); len(mechEvents) > 0 {
		events = append(events, mechEvents...)
	}

	// Zone-based crossing triggers
	if bs.ZoneBased && !bs.TriggeredZones[zoneID] {
		mapCfg := GetPveMapConfig(bs.MapID)
		if mapCfg != nil {
			for _, crossing := range mapCfg.Crossings {
				if crossing.ZoneID == zoneID {
					bs.TriggeredZones[zoneID] = true
					bs.ActiveCrossings[zoneID] = true
					events = append(events, PveMechanicEvent{
						Type:   "zone_spawn",
						Value:  zoneID,
						CharID: charID,
					})
					break
				}
			}
		}
	}

	return events
}

// OnEscortProgress updates escort NPCs and returns events.
func (bs *PveBattleState) OnEscortProgress(npcID uint32, npcX, npcY float64, deltaMS int64) []PveMechanicEvent {
	if bs == nil || bs.Finished {
		return nil
	}

	var events []PveMechanicEvent

	for i := range bs.Escorts {
		esc := &bs.Escorts[i]
		if esc.NPCID != npcID || esc.Complete || !esc.Active {
			continue
		}

		// Check if reached destination
		dist := math.Hypot(npcX-esc.EndX, npcY-esc.EndY)
		if dist < 50 { // close enough
			esc.Complete = true
			esc.Progress = 1.0
			bs.EscortsDone++
			events = append(events, PveMechanicEvent{
				Type:  "escort_complete",
				Value: i,
			})

			// Check if boss spawn is now unblocked
			if bs.BossSpawnBlocked && bs.EscortsDone >= bs.EscortPrereq {
				bs.BossSpawnBlocked = false
				events = append(events, PveMechanicEvent{
					Type: "boss_unblocked",
				})
			}
		} else {
			// Update progress
			totalDist := math.Hypot(esc.EndX, esc.EndY) // approximation
			if totalDist > 0 {
				esc.Progress = 1.0 - (dist / totalDist)
				if esc.Progress < 0 {
					esc.Progress = 0
				}
			}
		}
	}

	return events
}

// OnBombInteract handles a bomb puzzle interaction.
func (bs *PveBattleState) OnBombInteract(charID uint32, bombIdx int) []PveMechanicEvent {
	if bs == nil || bs.Finished {
		return nil
	}

	if bombIdx < 0 || bombIdx >= bs.BombsTotal {
		return nil
	}

	bs.BombsDefused++
	events := []PveMechanicEvent{{
		Type:   "bomb_defused",
		Value:  bs.BombsDefused,
		CharID: charID,
	}}

	if bs.BombsDefused >= bs.BombsTotal {
		events = append(events, PveMechanicEvent{Type: "all_bombs_defused"})
	}

	return events
}

// CheckHazard checks if a position triggers a hazard and returns damage info.
func (bs *PveBattleState) CheckHazard(x, y float64, nowMS int64) (hazardType PveHazardType, damagePercent int, triggered bool) {
	if bs == nil {
		return
	}

	mapCfg := GetPveMapConfig(bs.MapID)
	if mapCfg == nil {
		return
	}

	for i, haz := range mapCfg.Hazards {
		if bs.HazardCooldowns[i] > nowMS {
			continue
		}
		dist := math.Hypot(x-haz.X, y-haz.Y)
		if dist <= float64(haz.Radius) {
			bs.HazardCooldowns[i] = nowMS + haz.CooldownMS
			return haz.Type, haz.DamageHP, true
		}
	}
	return
}

// CheckWinCondition returns whether the battle is won.
func (bs *PveBattleState) CheckWinCondition() bool {
	if bs == nil || bs.Finished {
		return bs != nil && bs.Won
	}

	won := false
	switch bs.WinCondition {
	case WinBossKill:
		won = !bs.BossAlive && bs.BossTemplateID != 0
	case WinGoalKills:
		won = bs.GoalKillsDone >= bs.GoalKillsNeeded
	case WinStageClear:
		won = bs.CurrentStage >= bs.MaxStages && bs.AliveEnemyCount <= 0
	case WinRulesComplete:
		won = bs.CurrentStage >= bs.MaxStages && bs.AliveEnemyCount <= 0
	}

	// Escort prerequisite must be met
	if bs.BossSpawnBlocked {
		won = false
	}

	// All mechanics must be complete
	if won && bs.Mechanics != nil && !bs.Mechanics.IsComplete() {
		won = false
	}

	if won {
		bs.Finished = true
		bs.Won = true
	}

	return won
}

// MarkLost marks the battle as lost (all players dead or time expired).
func (bs *PveBattleState) MarkLost() {
	if bs == nil {
		return
	}
	bs.Finished = true
	bs.Won = false
}

// CanSpawnBoss returns whether the boss can spawn.
func (bs *PveBattleState) CanSpawnBoss() bool {
	if bs == nil {
		return false
	}
	return !bs.BossSpawnBlocked && bs.BossTemplateID != 0
}

// GetSpawnsForZone returns NPC templates to spawn when a zone is triggered.
func (bs *PveBattleState) GetSpawnsForZone(zoneID int) []uint32 {
	if bs == nil {
		return nil
	}
	mapCfg := GetPveMapConfig(bs.MapID)
	if mapCfg == nil {
		return nil
	}
	for _, crossing := range mapCfg.Crossings {
		if crossing.ZoneID == zoneID {
			return crossing.Spawns
		}
	}
	return nil
}
