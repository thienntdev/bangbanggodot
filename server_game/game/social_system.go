package game

import (
	"database/sql"
	"log"
	"sync"
)

// FriendApplyRecord stores a pending friend request.
type FriendApplyRecord struct {
	FromCharID uint32
	Origin     uint8
}

// SocialManager manages friends, friend requests, and blacklists with PostgreSQL persistence.
type SocialManager struct {
	mu          sync.RWMutex
	db          *sql.DB
	friends     map[uint32]map[uint32]bool               // charID -> friendCharID -> true
	blacks      map[uint32]map[uint32]bool               // charID -> blockedCharID -> true
	applies     map[uint32]map[uint32]FriendApplyRecord  // targetCharID -> fromCharID -> record
	loadedChars map[uint32]bool
}

var globalSocialManager = NewSocialManager()

func NewSocialManager() *SocialManager {
	return &SocialManager{
		friends:     make(map[uint32]map[uint32]bool),
		blacks:      make(map[uint32]map[uint32]bool),
		applies:     make(map[uint32]map[uint32]FriendApplyRecord),
		loadedChars: make(map[uint32]bool),
	}
}

func GetGlobalSocialManager() *SocialManager {
	return globalSocialManager
}

func (m *SocialManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db == nil {
		return
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS character_friends (
			char_id BIGINT NOT NULL,
			target_id BIGINT NOT NULL,
			rel_type INT NOT NULL DEFAULT 1,
			PRIMARY KEY (char_id, target_id, rel_type)
		)`,
		`CREATE TABLE IF NOT EXISTS character_friend_applies (
			target_id BIGINT NOT NULL,
			from_id BIGINT NOT NULL,
			origin INT NOT NULL DEFAULT 0,
			PRIMARY KEY (target_id, from_id)
		)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			log.Printf("[social] table init error: %v", err)
		}
	}
}

func (m *SocialManager) ensureLoadedLocked(charID uint32) {
	if charID == 0 || m.loadedChars[charID] || m.db == nil {
		return
	}
	m.loadedChars[charID] = true
	if rows, err := m.db.Query(`SELECT target_id, rel_type FROM character_friends WHERE char_id = $1`, charID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var tid uint32
			var rel int
			if rows.Scan(&tid, &rel) == nil {
				if rel == 1 {
					if m.friends[charID] == nil {
						m.friends[charID] = make(map[uint32]bool)
					}
					m.friends[charID][tid] = true
				} else if rel == 2 {
					if m.blacks[charID] == nil {
						m.blacks[charID] = make(map[uint32]bool)
					}
					m.blacks[charID][tid] = true
				}
			}
		}
	}
	if rows, err := m.db.Query(`SELECT from_id, origin FROM character_friend_applies WHERE target_id = $1`, charID); err == nil {
		defer rows.Close()
		for rows.Next() {
			var fid uint32
			var origin uint8
			if rows.Scan(&fid, &origin) == nil {
				if m.applies[charID] == nil {
					m.applies[charID] = make(map[uint32]FriendApplyRecord)
				}
				m.applies[charID][fid] = FriendApplyRecord{FromCharID: fid, Origin: origin}
			}
		}
	}
}

func (m *SocialManager) GetFriends(charID uint32) []uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	out := make([]uint32, 0, len(m.friends[charID]))
	for id := range m.friends[charID] {
		out = append(out, id)
	}
	return out
}

func (m *SocialManager) GetBlacklist(charID uint32) []uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	out := make([]uint32, 0, len(m.blacks[charID]))
	for id := range m.blacks[charID] {
		out = append(out, id)
	}
	return out
}

func (m *SocialManager) GetApplies(charID uint32) []FriendApplyRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	out := make([]FriendApplyRecord, 0, len(m.applies[charID]))
	for _, rec := range m.applies[charID] {
		out = append(out, rec)
	}
	return out
}

// AddApply records a friend request. Returns result code matching client FRIEND_RESULTS:
// 1 = ok, 2 = already friend, 3 = already applied, 4 = self
func (m *SocialManager) AddApply(fromID, targetID uint32, origin uint8) uint8 {
	if fromID == targetID {
		return 4
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(fromID)
	m.ensureLoadedLocked(targetID)
	if m.friends[fromID] != nil && m.friends[fromID][targetID] {
		return 2
	}
	if m.applies[targetID] != nil {
		if _, exists := m.applies[targetID][fromID]; exists {
			return 3
		}
	}
	if m.applies[targetID] == nil {
		m.applies[targetID] = make(map[uint32]FriendApplyRecord)
	}
	m.applies[targetID][fromID] = FriendApplyRecord{FromCharID: fromID, Origin: origin}
	if m.db != nil {
		_, _ = m.db.Exec(`INSERT INTO character_friend_applies (target_id, from_id, origin) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, targetID, fromID, origin)
	}
	return 1
}

func (m *SocialManager) ApproveApply(charID, fromID uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	m.ensureLoadedLocked(fromID)
	if m.applies[charID] == nil {
		return false
	}
	if _, ok := m.applies[charID][fromID]; !ok {
		return false
	}
	delete(m.applies[charID], fromID)
	if m.friends[charID] == nil {
		m.friends[charID] = make(map[uint32]bool)
	}
	if m.friends[fromID] == nil {
		m.friends[fromID] = make(map[uint32]bool)
	}
	m.friends[charID][fromID] = true
	m.friends[fromID][charID] = true
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM character_friend_applies WHERE target_id = $1 AND from_id = $2`, charID, fromID)
		_, _ = m.db.Exec(`INSERT INTO character_friends (char_id, target_id, rel_type) VALUES ($1,$2,1), ($2,$1,1) ON CONFLICT DO NOTHING`, charID, fromID)
	}
	return true
}

func (m *SocialManager) ApproveAll(charID uint32) []uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	var approved []uint32
	for fromID := range m.applies[charID] {
		m.ensureLoadedLocked(fromID)
		if m.friends[charID] == nil {
			m.friends[charID] = make(map[uint32]bool)
		}
		if m.friends[fromID] == nil {
			m.friends[fromID] = make(map[uint32]bool)
		}
		m.friends[charID][fromID] = true
		m.friends[fromID][charID] = true
		approved = append(approved, fromID)
		if m.db != nil {
			_, _ = m.db.Exec(`INSERT INTO character_friends (char_id, target_id, rel_type) VALUES ($1,$2,1), ($2,$1,1) ON CONFLICT DO NOTHING`, charID, fromID)
		}
	}
	delete(m.applies, charID)
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM character_friend_applies WHERE target_id = $1`, charID)
	}
	return approved
}

func (m *SocialManager) IgnoreApply(charID, fromID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	if m.applies[charID] != nil {
		delete(m.applies[charID], fromID)
	}
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM character_friend_applies WHERE target_id = $1 AND from_id = $2`, charID, fromID)
	}
}

func (m *SocialManager) IgnoreAll(charID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.applies, charID)
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM character_friend_applies WHERE target_id = $1`, charID)
	}
}

func (m *SocialManager) AddBlacklist(charID, targetID uint32) {
	if charID == targetID {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	if m.friends[charID] != nil {
		delete(m.friends[charID], targetID)
	}
	if m.blacks[charID] == nil {
		m.blacks[charID] = make(map[uint32]bool)
	}
	m.blacks[charID][targetID] = true
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM character_friends WHERE char_id = $1 AND target_id = $2 AND rel_type = 1`, charID, targetID)
		_, _ = m.db.Exec(`INSERT INTO character_friends (char_id, target_id, rel_type) VALUES ($1,$2,2) ON CONFLICT DO NOTHING`, charID, targetID)
	}
}

func (m *SocialManager) DeleteRelation(charID, targetID uint32, relType int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)
	if relType&1 != 0 || relType == 1 {
		if m.friends[charID] != nil {
			delete(m.friends[charID], targetID)
		}
		if m.friends[targetID] != nil {
			delete(m.friends[targetID], charID)
		}
		if m.db != nil {
			_, _ = m.db.Exec(`DELETE FROM character_friends WHERE ((char_id=$1 AND target_id=$2) OR (char_id=$2 AND target_id=$1)) AND rel_type=1`, charID, targetID)
		}
	}
	if relType&2 != 0 || relType == 2 {
		if m.blacks[charID] != nil {
			delete(m.blacks[charID], targetID)
		}
		if m.db != nil {
			_, _ = m.db.Exec(`DELETE FROM character_friends WHERE char_id=$1 AND target_id=$2 AND rel_type=2`, charID, targetID)
		}
	}
}
