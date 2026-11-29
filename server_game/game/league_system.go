package game

import (
	"sync"
	"time"
)

// LeagueManager manages League (Giải đấu) seasons, enrollments, rounds, and awards.
type LeagueManager struct {
	mu      sync.RWMutex
	enrolls map[uint32]map[uint32]uint32 // sid -> teamID -> zoneID
	claimed map[string]map[uint32]bool   // charUUID -> awardID -> claimed
}

var globalLeagueManager = &LeagueManager{
	enrolls: make(map[uint32]map[uint32]uint32),
	claimed: make(map[string]map[uint32]bool),
}

// GetGlobalLeagueManager returns the singleton LeagueManager.
func GetGlobalLeagueManager() *LeagueManager {
	return globalLeagueManager
}

// Enroll registers a team into league season sid.
func (lm *LeagueManager) Enroll(sid, teamID, zoneID uint32, _ string) {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	if lm.enrolls[sid] == nil {
		lm.enrolls[sid] = make(map[uint32]uint32)
	}
	lm.enrolls[sid][teamID] = zoneID
}

// IsEnrolled returns whether teamID is enrolled in sid.
func (lm *LeagueManager) IsEnrolled(sid, teamID uint32) bool {
	lm.mu.RLock()
	defer lm.mu.RUnlock()
	if m := lm.enrolls[sid]; m != nil {
		_, ok := m[teamID]
		return ok
	}
	return false
}

// ClaimAward marks awardID as claimed for charUUID. Returns false if already claimed.
func (lm *LeagueManager) ClaimAward(charUUID string, awardID uint32) bool {
	lm.mu.Lock()
	defer lm.mu.Unlock()
	if lm.claimed[charUUID] == nil {
		lm.claimed[charUUID] = make(map[uint32]bool)
	}
	if lm.claimed[charUUID][awardID] {
		return false
	}
	lm.claimed[charUUID][awardID] = true
	return true
}

// ListSeasons returns the active league season list formatted for /cLeagueList.php.
func (lm *LeagueManager) ListSeasons() []map[string]any {
	now := time.Now().Unix()
	return []map[string]any{
		{
			"nSessionId":   1,
			"szMatchName":  "Giải Đấu BangBang Mùa 1",
			"nStartTime":   now - 3600,
			"nCloseTime":   now + 7*86400,
			"nEnrollStart": now - 3600,
			"nEnrollClose": now + 3*86400,
			"bNeedEnroll":  1,
			"nType":        1,
		},
	}
}

// GetInfo returns phases & rounds for /cLeagueInfo.php.
func (lm *LeagueManager) GetInfo() map[string]any {
	now := time.Now().Unix()
	return map[string]any{
		"nCurRound": 1,
		"allPhases": []map[string]any{
			{
				"nPhaseId":       1,
				"szPhaseName":    "Vòng Bảng",
				"nZonesInitial":  4,
				"allRounds": []map[string]any{
					{"nRoundId": 1, "szRoundName": "Trận 1", "nHeldTime": now + 3600},
					{"nRoundId": 2, "szRoundName": "Trận 2", "nHeldTime": now + 7200},
				},
			},
			{
				"nPhaseId":       2,
				"szPhaseName":    "Chung Kết",
				"nZonesInitial":  1,
				"allRounds": []map[string]any{
					{"nRoundId": 3, "szRoundName": "Chung Kết", "nHeldTime": now + 86400},
				},
			},
		},
	}
}
