package game

import (
	"database/sql"
	"log"
	"sync"
	"time"
)

// MasterRelation represents a master-apprentice bond between two characters.
type MasterRelation struct {
	Identity   uint32 `json:"identity"` // 1 = Master (Sư phụ), 2 = Prentice (Đồ đệ)
	TargetID   uint32 `json:"target_id"`
	TargetUUID string `json:"target_uuid"`
	TargetName string `json:"target_name"`
	Amity      uint32 `json:"amity"`
	Charge     uint32 `json:"charge"`
}

// MasterApply represents a pending master/apprentice application.
type MasterApply struct {
	FromID    uint32 `json:"from_id"`
	FromUUID  string `json:"from_uuid"`
	FromName  string `json:"from_name"`
	ApplyType uint32 `json:"apply_type"` // 1 = apply to be prentice, 2 = recruit prentice
	CreatedAt int64  `json:"created_at"`
}

// MPQuestItem represents a master-apprentice quest state.
type MPQuestItem struct {
	QuestID    uint32
	State      int32 // 0=in-progress, 1=claimable, 2=claimed
	CheckCount uint32
}

// MasterManager manages Sư đồ (Master/Apprentice) relations, applies, and quests.
type MasterManager struct {
	mu        sync.RWMutex
	db        *sql.DB
	relations map[uint32][]MasterRelation
	applies   map[uint32][]MasterApply
	claimed   map[string]map[uint32]bool // "charID:targetUUID" -> questID -> claimed
}

func NewMasterManager() *MasterManager {
	return &MasterManager{
		relations: make(map[uint32][]MasterRelation),
		applies:   make(map[uint32][]MasterApply),
		claimed:   make(map[string]map[uint32]bool),
	}
}

func (m *MasterManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db == nil {
		return
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS master_relations (
			char_id BIGINT NOT NULL,
			target_uuid TEXT NOT NULL,
			target_id BIGINT NOT NULL DEFAULT 0,
			target_name TEXT NOT NULL DEFAULT '',
			identity INT NOT NULL DEFAULT 1,
			amity BIGINT NOT NULL DEFAULT 0,
			charge BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (char_id, target_uuid)
		)`,
		`CREATE TABLE IF NOT EXISTS master_applies (
			target_char_id BIGINT NOT NULL,
			from_uuid TEXT NOT NULL,
			from_id BIGINT NOT NULL DEFAULT 0,
			from_name TEXT NOT NULL DEFAULT '',
			apply_type INT NOT NULL DEFAULT 1,
			created_at BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (target_char_id, from_uuid)
		)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			log.Printf("[master] table init error: %v", err)
		}
	}
	if rows, err := db.Query(`SELECT char_id, target_uuid, target_id, target_name, identity, amity, charge FROM master_relations`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var cid uint32
			var rel MasterRelation
			if rows.Scan(&cid, &rel.TargetUUID, &rel.TargetID, &rel.TargetName, &rel.Identity, &rel.Amity, &rel.Charge) == nil {
				m.relations[cid] = append(m.relations[cid], rel)
			}
		}
	}
	if rows, err := db.Query(`SELECT target_char_id, from_uuid, from_id, from_name, apply_type, created_at FROM master_applies`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var tid uint32
			var ap MasterApply
			if rows.Scan(&tid, &ap.FromUUID, &ap.FromID, &ap.FromName, &ap.ApplyType, &ap.CreatedAt) == nil {
				m.applies[tid] = append(m.applies[tid], ap)
			}
		}
	}
}

func (m *MasterManager) GetRelations(charID uint32) []MasterRelation {
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := m.relations[charID]
	out := make([]MasterRelation, len(src))
	copy(out, src)
	return out
}

func (m *MasterManager) GetApplies(charID uint32) []MasterApply {
	m.mu.RLock()
	defer m.mu.RUnlock()
	src := m.applies[charID]
	out := make([]MasterApply, len(src))
	copy(out, src)
	return out
}

func (m *MasterManager) AddApply(targetCharID uint32, ap MasterApply) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.applies[targetCharID] {
		if existing.FromUUID == ap.FromUUID {
			return false
		}
	}
	if ap.CreatedAt == 0 {
		ap.CreatedAt = time.Now().Unix()
	}
	m.applies[targetCharID] = append(m.applies[targetCharID], ap)
	if m.db != nil {
		_, _ = m.db.Exec(
			`INSERT INTO master_applies (target_char_id, from_uuid, from_id, from_name, apply_type, created_at)
			 VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (target_char_id, from_uuid) DO NOTHING`,
			targetCharID, ap.FromUUID, ap.FromID, ap.FromName, ap.ApplyType, ap.CreatedAt,
		)
	}
	return true
}

func (m *MasterManager) Approve(selfChar *Character, fromUUID string, fromChar *Character) (*MasterRelation, *MasterRelation) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if selfChar == nil || fromChar == nil {
		return nil, nil
	}
	var applyType uint32 = 1
	list := m.applies[selfChar.CharID]
	newList := make([]MasterApply, 0, len(list))
	found := false
	for _, ap := range list {
		if ap.FromUUID == fromUUID {
			applyType = ap.ApplyType
			found = true
			continue
		}
		newList = append(newList, ap)
	}
	if !found {
		return nil, nil
	}
	m.applies[selfChar.CharID] = newList
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM master_applies WHERE target_char_id = $1 AND from_uuid = $2`, selfChar.CharID, fromUUID)
	}
	selfIdentity := uint32(1)
	fromIdentity := uint32(2)
	if applyType == 2 {
		selfIdentity = 2
		fromIdentity = 1
	}
	relSelf := MasterRelation{
		Identity:   fromIdentity,
		TargetID:   fromChar.CharID,
		TargetUUID: fromChar.CharUuid,
		TargetName: fromChar.Name,
		Amity:      10,
	}
	relFrom := MasterRelation{
		Identity:   selfIdentity,
		TargetID:   selfChar.CharID,
		TargetUUID: selfChar.CharUuid,
		TargetName: selfChar.Name,
		Amity:      10,
	}
	m.upsertRelLocked(selfChar.CharID, relSelf)
	m.upsertRelLocked(fromChar.CharID, relFrom)
	return &relSelf, &relFrom
}

func (m *MasterManager) upsertRelLocked(charID uint32, rel MasterRelation) {
	for _, r := range m.relations[charID] {
		if r.TargetUUID == rel.TargetUUID {
			return
		}
	}
	m.relations[charID] = append(m.relations[charID], rel)
	if m.db != nil {
		_, _ = m.db.Exec(
			`INSERT INTO master_relations (char_id, target_uuid, target_id, target_name, identity, amity, charge)
			 VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT (char_id, target_uuid) DO NOTHING`,
			charID, rel.TargetUUID, rel.TargetID, rel.TargetName, rel.Identity, rel.Amity, rel.Charge,
		)
	}
}

func (m *MasterManager) Reject(charID uint32, fromUUID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.applies[charID]
	out := make([]MasterApply, 0, len(list))
	for _, ap := range list {
		if ap.FromUUID != fromUUID {
			out = append(out, ap)
		}
	}
	m.applies[charID] = out
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM master_applies WHERE target_char_id = $1 AND from_uuid = $2`, charID, fromUUID)
	}
}

func (m *MasterManager) Delete(charID uint32, targetUUID string, selfUUID string, targetCharID uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.removeRelLocked(charID, targetUUID)
	if targetCharID > 0 && selfUUID != "" {
		m.removeRelLocked(targetCharID, selfUUID)
	}
}

func (m *MasterManager) removeRelLocked(charID uint32, targetUUID string) {
	list := m.relations[charID]
	out := make([]MasterRelation, 0, len(list))
	for _, r := range list {
		if r.TargetUUID != targetUUID {
			out = append(out, r)
		}
	}
	m.relations[charID] = out
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM master_relations WHERE char_id = $1 AND target_uuid = $2`, charID, targetUUID)
	}
}

func (m *MasterManager) GetQuests(charID uint32, targetUUID string) []MPQuestItem {
	m.mu.RLock()
	defer m.mu.RUnlock()
	key := questKey(charID, targetUUID)
	c := m.claimed[key]
	defaults := []uint32{1, 2, 3, 4}
	out := make([]MPQuestItem, 0, len(defaults))
	for _, qid := range defaults {
		st := int32(1)
		if c != nil && c[qid] {
			st = 2
		}
		out = append(out, MPQuestItem{QuestID: qid, State: st, CheckCount: 1})
	}
	return out
}

func (m *MasterManager) ClaimQuest(charID uint32, targetUUID string, questID uint32) MPQuestItem {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := questKey(charID, targetUUID)
	if m.claimed[key] == nil {
		m.claimed[key] = make(map[uint32]bool)
	}
	m.claimed[key][questID] = true
	return MPQuestItem{QuestID: questID, State: 2, CheckCount: 1}
}

func questKey(charID uint32, targetUUID string) string {
	return string(rune(charID)) + ":" + targetUUID
}
