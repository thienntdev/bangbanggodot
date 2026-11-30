package game

import (
	"math"
	"sort"
	"sync"
	"time"
)

// MatchEntry represents a player waiting in the matchmaking queue.
type MatchEntry struct {
	CharID   uint32
	RoomType uint8
	Elo      int32
	TeamID   uint32
	QueuedAt time.Time
	Brief    []byte
}

// MatchedPlayer is a player assigned to a camp in a formed match.
type MatchedPlayer struct {
	CharID uint32
	Camp   uint8
	Elo    int32
	Brief  []byte
}

// MatchResult represents a newly formed match ready for room creation.
type MatchResult struct {
	RoomType uint8
	Players  []MatchedPlayer
}

// Matchmaker manages Elo-based PvP and Team matchmaking queues.
type Matchmaker struct {
	mu      sync.Mutex
	entries map[uint32]*MatchEntry // charID -> entry
}

var (
	globalMatchmaker     *Matchmaker
	globalMatchmakerOnce sync.Once
)

// GetGlobalMatchmaker returns the singleton Matchmaker instance.
func GetGlobalMatchmaker() *Matchmaker {
	globalMatchmakerOnce.Do(func() {
		globalMatchmaker = &Matchmaker{
			entries: make(map[uint32]*MatchEntry),
		}
	})
	return globalMatchmaker
}

// Enqueue adds or updates a player in the matchmaking queue.
// Returns the current queue size for roomType and estimated wait seconds.
func (m *Matchmaker) Enqueue(charID uint32, roomType uint8, elo int32, teamID uint32, brief []byte) (int, uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[charID] = &MatchEntry{
		CharID:   charID,
		RoomType: roomType,
		Elo:      elo,
		TeamID:   teamID,
		QueuedAt: time.Now(),
		Brief:    brief,
	}
	count := 0
	for _, e := range m.entries {
		if e.RoomType == roomType {
			count++
		}
	}
	avgWait := uint32(10)
	if count >= 2 {
		avgWait = 3
	}
	return count, avgWait
}

// Dequeue removes a player from the matchmaking queue.
func (m *Matchmaker) Dequeue(charID uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[charID]; ok {
		delete(m.entries, charID)
		return true
	}
	return false
}

// DequeueTeam removes all players belonging to teamID from the queue.
func (m *Matchmaker) DequeueTeam(teamID uint32) []uint32 {
	if teamID == 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var removed []uint32
	for cid, e := range m.entries {
		if e.TeamID == teamID {
			removed = append(removed, cid)
			delete(m.entries, cid)
		}
	}
	return removed
}

func eloTolerance(e *MatchEntry, now time.Time) int32 {
	waitedSec := int32(now.Sub(e.QueuedAt).Seconds())
	if waitedSec >= 30 {
		return math.MaxInt32
	}
	return 150 + (waitedSec/5)*100
}

// FindMatches scans all queues and pops balanced matches of 2..10 players (even count).
func (m *Matchmaker) FindMatches(now time.Time) []MatchResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	byType := make(map[uint8][]*MatchEntry)
	for _, e := range m.entries {
		byType[e.RoomType] = append(byType[e.RoomType], e)
	}

	var results []MatchResult
	for roomType, pool := range byType {
		sort.Slice(pool, func(i, j int) bool {
			return pool[i].QueuedAt.Before(pool[j].QueuedAt)
		})

		used := make(map[uint32]bool, len(pool))
		for i := 0; i < len(pool); i++ {
			anchor := pool[i]
			if used[anchor.CharID] {
				continue
			}
			tolA := eloTolerance(anchor, now)
			group := []*MatchEntry{anchor}
			for j := i + 1; j < len(pool) && len(group) < 10; j++ {
				cand := pool[j]
				if used[cand.CharID] {
					continue
				}
				tolB := eloTolerance(cand, now)
				maxTol := tolA
				if tolB > maxTol {
					maxTol = tolB
				}
				diff := anchor.Elo - cand.Elo
				if diff < 0 {
					diff = -diff
				}
				if diff <= maxTol {
					group = append(group, cand)
				}
			}
			// If solo player waited >= 5s with no human match, backfill to 5v5 with 9 AI bots (4 allies + 5 enemies)
			if len(group) < 2 {
				if now.Sub(anchor.QueuedAt) >= 5*time.Second {
					used[anchor.CharID] = true
					delete(m.entries, anchor.CharID)
					players := make([]MatchedPlayer, 0, 10)
					players = append(players, MatchedPlayer{CharID: anchor.CharID, Camp: 1, Elo: anchor.Elo, Brief: anchor.Brief})
					for b := 0; b < 4; b++ {
						players = append(players, MatchedPlayer{CharID: NextBotID(), Camp: 1, Elo: anchor.Elo, Brief: nil})
					}
					for b := 0; b < 5; b++ {
						players = append(players, MatchedPlayer{CharID: NextBotID(), Camp: 2, Elo: anchor.Elo, Brief: nil})
					}
					results = append(results, MatchResult{
						RoomType: roomType,
						Players:  players,
					})
				}
				continue
			}
			if len(group)%2 != 0 {
				group = group[:len(group)-1]
			}
			// Sort group by Elo descending and snake-draft into Camp 1 and Camp 2 for fair teams
			sort.Slice(group, func(a, b int) bool {
				return group[a].Elo > group[b].Elo
			})
			matched := make([]MatchedPlayer, len(group))
			for idx, e := range group {
				used[e.CharID] = true
				delete(m.entries, e.CharID)
				camp := uint8(1)
				if idx%4 == 1 || idx%4 == 2 {
					camp = 2
				}
				matched[idx] = MatchedPlayer{
					CharID: e.CharID,
					Camp:   camp,
					Elo:    e.Elo,
					Brief:  e.Brief,
				}
			}
			results = append(results, MatchResult{
				RoomType: roomType,
				Players:  matched,
			})
		}
	}
	return results
}
