package game

import (
	"fmt"
	"sync"
	"time"
)

// MatchHistoryItem represents one settled match record for /api/match-history.
type MatchHistoryItem struct {
	Key       string `json:"key"`
	Mode      string `json:"mode"`
	MapID     uint32 `json:"mapId"`
	Win       bool   `json:"win"`
	Kills     int32  `json:"kills"`
	Deaths    int32  `json:"deaths"`
	Assists   int32  `json:"assists"`
	TankID    uint32 `json:"tankId"`
	DurationS uint32 `json:"durationS"`
	Time      int64  `json:"time"`
}

// MatchHistoryManager stores recent battle records in memory (up to 50 per player).
type MatchHistoryManager struct {
	mu      sync.RWMutex
	byChar  map[uint32][]MatchHistoryItem
	byKey   map[string]map[string]any
	nextSeq uint64
}

var (
	globalMatchHistory     *MatchHistoryManager
	globalMatchHistoryOnce sync.Once
)

// GetGlobalMatchHistory returns the singleton MatchHistoryManager.
func GetGlobalMatchHistory() *MatchHistoryManager {
	globalMatchHistoryOnce.Do(func() {
		globalMatchHistory = &MatchHistoryManager{
			byChar: make(map[uint32][]MatchHistoryItem),
			byKey:  make(map[string]map[string]any),
		}
	})
	return globalMatchHistory
}

// RecordMatch saves a settled match for each participating player.
func (m *MatchHistoryManager) RecordMatch(mode string, mapID uint32, durationS uint32, players []MatchHistoryItem, charIDs []uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextSeq++
	key := fmt.Sprintf("m-%d-%d", time.Now().Unix(), m.nextSeq)
	now := time.Now().Unix()
	m.byKey[key] = map[string]any{
		"key":       key,
		"mode":      mode,
		"mapId":     mapID,
		"durationS": durationS,
		"time":      now,
		"players":   players,
	}
	for i, cid := range charIDs {
		if cid == 0 || i >= len(players) {
			continue
		}
		item := players[i]
		item.Key = key
		item.Mode = mode
		item.MapID = mapID
		item.DurationS = durationS
		item.Time = now
		list := append([]MatchHistoryItem{item}, m.byChar[cid]...)
		if len(list) > 50 {
			list = list[:50]
		}
		m.byChar[cid] = list
	}
}

// ListForChar returns paginated match history + total/wins summary for charID.
func (m *MatchHistoryManager) ListForChar(charID uint32, mode string, page int) (items []MatchHistoryItem, pages, total, wins int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := m.byChar[charID]
	var filtered []MatchHistoryItem
	for _, it := range src {
		if mode != "" && mode != "all" && it.Mode != mode {
			continue
		}
		filtered = append(filtered, it)
		if it.Win {
			wins++
		}
	}
	total = len(filtered)
	const pageSize = 10
	pages = (total + pageSize - 1) / pageSize
	if pages < 1 {
		pages = 1
	}
	if page < 1 {
		page = 1
	}
	start := (page - 1) * pageSize
	if start >= total {
		return []MatchHistoryItem{}, pages, total, wins
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	out := make([]MatchHistoryItem, end-start)
	copy(out, filtered[start:end])
	return out, pages, total, wins
}

// GetDetail returns the detail payload for a match key.
func (m *MatchHistoryManager) GetDetail(key string) (map[string]any, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.byKey[key]
	return d, ok
}
