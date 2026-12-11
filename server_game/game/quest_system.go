package game

import (
	"context"
	"database/sql"
	"log"
	"math/rand"
	"sync"
	"time"
)

// ============================================================================
// Quest & Stage System — data-driven from quest.json templates.
//
// Architecture:
//   Template (static): loaded from quest.json at startup → QuestCatalog
//   State (dynamic):   per-player in RAM + PostgreSQL persistence
//
// Client wire format (28 bytes per quest):
//   u32 questID + u32 state + u32 count + u32 f3 + u32 f4 + u32 f5 + u32 f6
// ============================================================================

// QuestState values used by the client.
const (
	QuestStateNone       uint32 = 0
	QuestStateAccepted   uint32 = 1
	QuestStateInProgress uint32 = 2
	QuestStateCompleted  uint32 = 3
	QuestStateRewarded   uint32 = 4
)

// Check type constants (from client quest.gd).
const (
	CKT_WIN           = 1  // win match
	CKT_WIN_CONSEC    = 2  // win consecutive
	CKT_KILL          = 3  // kill enemies
	CKT_DAMAGE        = 4  // deal damage
	CKT_PARTICIPATE   = 5  // participate in match
	CKT_USE_ITEM      = 7  // use item
	CKT_WIN_FIRST     = 13 // win 1st place
	CKT_DUNGEON_MAP   = 17 // clear specific dungeon by map
	CKT_TANK_COUNT    = 19 // own N tanks
	CKT_LEVEL         = 24 // reach level
	CKT_OPEN_UI       = 27 // open a UI panel
	CKT_HOTBLOOD      = 31 // hot-blood score
	CKT_REVIVE        = 34 // buy revive in battle
	CKT_TANK_LEVEL    = 36 // tank level
	CKT_OWN_TANK      = 37 // own specific tank
	CKT_ONLINE_TIME   = 44 // online minutes
	CKT_DUNGEON_TEAM  = 46 // team dungeon
	CKT_SHOP_BUY      = 49 // buy from shop
	CKT_DUNGEON_ANY   = 55 // clear any dungeon
	CKT_CHAT          = 59 // use chat/megaphone
	CKT_DUNGEON_VAR   = 62 // dungeon variant
	CKT_DUNGEON_SPEC  = 63 // clear specific dungeon
	CKT_PET_LEVEL     = 64 // pet level
	CKT_PET_STAR      = 65 // pet star
	CKT_PET_EVOLVE    = 66 // pet evolve
	CKT_TEAM_DUNGEON  = 74 // clear team dungeon
	CKT_BUY_STAMINA   = 75 // buy stamina
	CKT_CASH_BACK     = 87 // cashback spending
	CKT_CASH_TODAY    = 88 // spending today
	CKT_VIP_LEVEL     = 91 // VIP level
	CKT_CHALLENGE     = 93 // challenge
	CKT_GACHA         = 105 // gacha roll
	CKT_LOGIN_RANGE   = 106 // login during time range
	CKT_PET_CONVERT   = 107 // pet convert
	CKT_CHIP_EQUIP    = 113 // equip chip
	CKT_ADV_CLEAR     = 126 // adventure clear
)

// QuestEntry represents one quest tracked per player.
type QuestEntry struct {
	QuestID uint32
	State   uint32 // QuestState*
	Count   uint32 // progress counter
	Field3  uint32
	Field4  uint32
	Field5  uint32
	Field6  uint32
}

// QuestReward holds the rewards to give when a quest is completed.
type QuestReward struct {
	Exp    int32 // exp to add
	Silver int32 // bạc (gold field in template)
	Golden int32 // xu khóa (gift field in template)
	Fizz   int32 // activity points
	Items  []QuestRewardItem
}

// StageEntry represents a stage/event milestone tracked per player.
type StageEntry struct {
	StageID uint32
	Reward  uint32 // 0=not ready, 1=ready to reap
	Reaped  uint32
	Next    uint32
	Flag    uint32
	Level   uint32
	Value   uint32
}

// QuestManager manages quests and stages per player with DB persistence.
type QuestManager struct {
	mu         sync.RWMutex
	catalog    *QuestCatalog
	db         *sql.DB // nil = in-memory only
	quests     map[uint32]map[uint32]*QuestEntry // charID -> questID -> entry
	stages     map[uint32]map[uint32]*StageEntry // charID -> stageID -> entry
	dailyReset map[uint32]string                 // charID -> last reset date "2006-01-02"
}

// NewQuestManager creates a quest manager backed by the given catalog and optional DB.
func NewQuestManager2(catalog *QuestCatalog, db *sql.DB) *QuestManager {
	qm := &QuestManager{
		catalog:    catalog,
		db:         db,
		quests:     make(map[uint32]map[uint32]*QuestEntry),
		stages:     make(map[uint32]map[uint32]*StageEntry),
		dailyReset: make(map[uint32]string),
	}

	// Auto-create quest table if DB is available
	if db != nil {
		qm.migrateDB()
	}

	return qm
}

// NewQuestManager creates a legacy in-memory quest manager (no catalog).
// Kept for backward compatibility — main.go should migrate to NewQuestManager2.
func NewQuestManager() *QuestManager {
	return &QuestManager{
		quests:     make(map[uint32]map[uint32]*QuestEntry),
		stages:     make(map[uint32]map[uint32]*StageEntry),
		dailyReset: make(map[uint32]string),
	}
}

// SetCatalogAndDB upgrades a legacy QuestManager with catalog + DB.
func (qm *QuestManager) SetCatalogAndDB(catalog *QuestCatalog, db *sql.DB) {
	qm.mu.Lock()
	defer qm.mu.Unlock()
	qm.catalog = catalog
	qm.db = db
	if db != nil {
		qm.migrateDB()
	}
}

// DB returns the underlying *sql.DB (may be nil).
func (qm *QuestManager) DB() *sql.DB {
	return qm.db
}

// ---------------------------------------------------------------------------
// DB Schema
// ---------------------------------------------------------------------------

func (qm *QuestManager) migrateDB() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	_, err := qm.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS character_quests (
			char_id   BIGINT NOT NULL,
			quest_id  INT    NOT NULL,
			state     SMALLINT NOT NULL DEFAULT 0,
			count     INT    NOT NULL DEFAULT 0,
			field3    INT    NOT NULL DEFAULT 0,
			field4    INT    NOT NULL DEFAULT 0,
			field5    INT    NOT NULL DEFAULT 0,
			field6    INT    NOT NULL DEFAULT 0,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (char_id, quest_id)
		);
		CREATE INDEX IF NOT EXISTS idx_character_quests_char ON character_quests(char_id);
	`)
	if err != nil {
		log.Printf("[quest] ⚠️ failed to migrate character_quests table: %v", err)
	} else {
		log.Println("[quest] ✅ character_quests table ready")
	}
}

// ---------------------------------------------------------------------------
// DB Persistence
// ---------------------------------------------------------------------------

func (qm *QuestManager) loadFromDB(charID uint32) bool {
	if qm.db == nil {
		return false
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := qm.db.QueryContext(ctx,
		`SELECT quest_id, state, count, field3, field4, field5, field6 FROM character_quests WHERE char_id = $1`, charID)
	if err != nil {
		log.Printf("[quest] ⚠️ failed to load quests for char %d: %v", charID, err)
		return false
	}
	defer rows.Close()

	pq := qm.quests[charID]
	if pq == nil {
		pq = make(map[uint32]*QuestEntry)
		qm.quests[charID] = pq
	}

	count := 0
	for rows.Next() {
		q := &QuestEntry{}
		if err := rows.Scan(&q.QuestID, &q.State, &q.Count, &q.Field3, &q.Field4, &q.Field5, &q.Field6); err != nil {
			continue
		}
		pq[q.QuestID] = q
		count++
	}

	if count > 0 {
		log.Printf("[quest] loaded %d quests for char %d from DB", count, charID)
	}
	return count > 0
}

func (qm *QuestManager) saveQuestDB(charID uint32, q *QuestEntry) {
	if qm.db == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = qm.db.ExecContext(ctx, `
			INSERT INTO character_quests (char_id, quest_id, state, count, field3, field4, field5, field6, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			ON CONFLICT (char_id, quest_id) DO UPDATE SET
				state = EXCLUDED.state, count = EXCLUDED.count,
				field3 = EXCLUDED.field3, field4 = EXCLUDED.field4,
				field5 = EXCLUDED.field5, field6 = EXCLUDED.field6,
				updated_at = NOW()
		`, charID, q.QuestID, q.State, q.Count, q.Field3, q.Field4, q.Field5, q.Field6)
	}()
}

func (qm *QuestManager) deleteQuestDB(charID, questID uint32) {
	if qm.db == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = qm.db.ExecContext(ctx, `DELETE FROM character_quests WHERE char_id = $1 AND quest_id = $2`, charID, questID)
	}()
}

func (qm *QuestManager) deleteAllDailyDB(charID uint32) {
	if qm.db == nil || qm.catalog == nil {
		return
	}
	dailyIDs := make([]uint32, 0)
	for _, t := range qm.catalog.GetDailyQuests() {
		dailyIDs = append(dailyIDs, t.QuestID)
	}
	if len(dailyIDs) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for _, id := range dailyIDs {
			qm.db.ExecContext(ctx, `DELETE FROM character_quests WHERE char_id = $1 AND quest_id = $2`, charID, id)
		}
	}()
}

// ---------------------------------------------------------------------------
// Player Initialization
// ---------------------------------------------------------------------------

// InitPlayer sets up quests for a player on login.
// If catalog is loaded, uses data-driven quest assignment.
// Otherwise falls back to legacy hardcoded quests.
func (qm *QuestManager) InitPlayer(charID uint32) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	// Use data-driven path if catalog is available
	if qm.catalog != nil && len(qm.catalog.Templates) > 0 {
		qm.initPlayerDataDriven(charID)
		return
	}

	// Legacy fallback — hardcoded sample quests
	qm.initPlayerLegacy(charID)
}

func (qm *QuestManager) initPlayerDataDriven(charID uint32) {
	// Ensure maps exist
	if qm.quests[charID] == nil {
		qm.quests[charID] = make(map[uint32]*QuestEntry)
	}
	if qm.stages[charID] == nil {
		qm.stages[charID] = make(map[uint32]*StageEntry)
	}

	pq := qm.quests[charID]

	// Try loading from DB if empty
	if len(pq) == 0 {
		qm.loadFromDB(charID)
		pq = qm.quests[charID]
	}

	// Check daily reset
	today := time.Now().Format("2006-01-02")
	needDailyReset := qm.dailyReset[charID] != today

	if needDailyReset {
		// Remove old daily quests (type 1)
		for id, q := range pq {
			tmpl := qm.catalog.GetTemplate(q.QuestID)
			if tmpl != nil && tmpl.Type == 1 {
				delete(pq, id)
			}
		}
		qm.deleteAllDailyDB(charID)

		// Assign fresh daily quests
		for _, tmpl := range qm.catalog.GetDailyQuests() {
			if _, exists := pq[tmpl.QuestID]; !exists {
				q := &QuestEntry{
					QuestID: tmpl.QuestID,
					State:   QuestStateInProgress,
					Count:   0,
				}
				pq[tmpl.QuestID] = q
				qm.saveQuestDB(charID, q)
			}
		}
		qm.dailyReset[charID] = today
		log.Printf("[quest] daily reset for char %d — assigned %d daily quests", charID, len(qm.catalog.GetDailyQuests()))
	}

	// Assign initial main/tutorial quests if player has very few non-daily quests
	nonDaily := 0
	for _, q := range pq {
		tmpl := qm.catalog.GetTemplate(q.QuestID)
		if tmpl != nil && tmpl.Type != 1 {
			nonDaily++
		}
	}

	if nonDaily == 0 {
		// First time — assign tutorial + early main story quests
		for _, tmpl := range qm.catalog.GetInitialQuests(1) {
			if _, exists := pq[tmpl.QuestID]; !exists {
				q := &QuestEntry{
					QuestID: tmpl.QuestID,
					State:   QuestStateInProgress,
					Count:   0,
				}
				pq[tmpl.QuestID] = q
				qm.saveQuestDB(charID, q)
			}
		}

		// Also assign side quests (type 4) with show=1
		for _, tmpl := range qm.catalog.ByType[4] {
			if tmpl.Show == 1 {
				if _, exists := pq[tmpl.QuestID]; !exists {
					q := &QuestEntry{
						QuestID: tmpl.QuestID,
						State:   QuestStateInProgress,
						Count:   0,
					}
					pq[tmpl.QuestID] = q
					qm.saveQuestDB(charID, q)
				}
			}
		}

		// Activity quests (type 11) with show=1
		for _, tmpl := range qm.catalog.ByType[11] {
			if tmpl.Show == 1 {
				if _, exists := pq[tmpl.QuestID]; !exists {
					q := &QuestEntry{
						QuestID: tmpl.QuestID,
						State:   QuestStateInProgress,
						Count:   0,
					}
					pq[tmpl.QuestID] = q
					qm.saveQuestDB(charID, q)
				}
			}
		}

		log.Printf("[quest] assigned initial quests for char %d (total %d)", charID, len(pq))
	}

	// Set up fizz stages
	ps := qm.stages[charID]
	if len(ps) == 0 {
		for i := uint32(700); i <= 706; i++ {
			ps[i] = &StageEntry{
				StageID: i,
				Reward:  0,
				Next:    i + 1,
				Value:   0,
			}
		}
	}
}

func (qm *QuestManager) initPlayerLegacy(charID uint32) {
	if _, ok := qm.quests[charID]; !ok {
		qm.quests[charID] = make(map[uint32]*QuestEntry)
	}
	if _, ok := qm.stages[charID]; !ok {
		qm.stages[charID] = make(map[uint32]*StageEntry)
	}

	pq := qm.quests[charID]
	if len(pq) == 0 {
		dailyQuests := []struct {
			ID    uint32
			State uint32
			Need  uint32
		}{
			{10001, QuestStateInProgress, 0},
			{10002, QuestStateInProgress, 0},
			{10003, QuestStateInProgress, 0},
			{10004, QuestStateInProgress, 0},
			{10005, QuestStateInProgress, 0},
		}
		for _, dq := range dailyQuests {
			pq[dq.ID] = &QuestEntry{
				QuestID: dq.ID,
				State:   dq.State,
				Count:   dq.Need,
			}
		}
	}

	ps := qm.stages[charID]
	if len(ps) == 0 {
		for i := uint32(700); i <= 706; i++ {
			if _, ok := ps[i]; !ok {
				ps[i] = &StageEntry{
					StageID: i,
					Reward:  0,
					Next:    i + 1,
					Value:   0,
				}
				break
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Query
// ---------------------------------------------------------------------------

// GetQuests returns all quests for a player.
func (qm *QuestManager) GetQuests(charID uint32) []*QuestEntry {
	qm.mu.RLock()
	defer qm.mu.RUnlock()

	pq := qm.quests[charID]
	if pq == nil {
		return nil
	}
	result := make([]*QuestEntry, 0, len(pq))
	for _, q := range pq {
		// Don't send rewarded quests to client
		if q.State != QuestStateRewarded {
			result = append(result, q)
		}
	}
	return result
}

// GetStages returns all stages for a player.
func (qm *QuestManager) GetStages(charID uint32) []*StageEntry {
	qm.mu.RLock()
	defer qm.mu.RUnlock()

	ps := qm.stages[charID]
	if ps == nil {
		return nil
	}
	result := make([]*StageEntry, 0, len(ps))
	for _, s := range ps {
		result = append(result, s)
	}
	return result
}

// ---------------------------------------------------------------------------
// Progress Tracking — Data-Driven by CheckType
// ---------------------------------------------------------------------------

// updateProgress is the core data-driven progress updater.
// It finds all in-progress quests matching checkType (and optionally checkID)
// and increments their count. Returns entries that changed.
func (qm *QuestManager) updateProgress(charID uint32, checkType, checkID int, delta uint32) []*QuestEntry {
	pq := qm.quests[charID]
	if pq == nil || qm.catalog == nil {
		return nil
	}

	var updated []*QuestEntry
	for _, q := range pq {
		if q.State != QuestStateInProgress {
			continue
		}
		tmpl := qm.catalog.GetTemplate(q.QuestID)
		if tmpl == nil || tmpl.CheckType != checkType {
			continue
		}
		// If template specifies a checkID, it must match
		if tmpl.CheckID != 0 && tmpl.CheckID != checkID {
			continue
		}

		q.Count += delta
		if tmpl.Count > 0 && q.Count >= uint32(tmpl.Count) {
			q.State = QuestStateCompleted
		}
		qm.saveQuestDB(charID, q)
		updated = append(updated, q)
	}
	return updated
}

// UpdateBattleProgress updates quest progress from battle results.
// mapID = battle map ID, roomType = room type (1=custom, 2=PvP, 3=team PvE, etc.)
func (qm *QuestManager) UpdateBattleProgress(charID uint32, kills, damage, matchesPlayed, wins uint32, mapID int, roomType int) []*QuestEntry {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	// If no catalog, use legacy hardcoded logic
	if qm.catalog == nil || len(qm.catalog.Templates) == 0 {
		return qm.updateBattleProgressLegacy(charID, kills, damage, matchesPlayed, wins)
	}

	var all []*QuestEntry

	// CKT_PARTICIPATE (5): participate in match — checkID = roomType
	if matchesPlayed > 0 {
		all = append(all, qm.updateProgress(charID, CKT_PARTICIPATE, roomType, matchesPlayed)...)
	}

	// CKT_WIN (1): win match — checkID = roomType
	if wins > 0 {
		all = append(all, qm.updateProgress(charID, CKT_WIN, roomType, wins)...)
	}

	// CKT_WIN_FIRST (13): win 1st place — checkID = roomType (treat any win as 1st for simplicity)
	if wins > 0 {
		all = append(all, qm.updateProgress(charID, CKT_WIN_FIRST, roomType, wins)...)
	}

	// CKT_KILL (3): kill enemies
	if kills > 0 {
		all = append(all, qm.updateProgress(charID, CKT_KILL, 0, kills)...)
	}

	// CKT_DAMAGE (4): deal damage
	if damage > 0 {
		all = append(all, qm.updateProgress(charID, CKT_DAMAGE, 0, damage)...)
	}

	// Dungeon-specific checks (only if won and mapID is known)
	if wins > 0 && mapID > 0 {
		// CKT_DUNGEON_ANY (55): clear any dungeon — checkID = mapID
		all = append(all, qm.updateProgress(charID, CKT_DUNGEON_ANY, mapID, 1)...)
		// CKT_DUNGEON_SPEC (63): clear specific dungeon — checkID = mapID
		all = append(all, qm.updateProgress(charID, CKT_DUNGEON_SPEC, mapID, 1)...)
		// CKT_DUNGEON_MAP (17): clear dungeon by map — checkID = mapID
		all = append(all, qm.updateProgress(charID, CKT_DUNGEON_MAP, mapID, 1)...)
		// CKT_DUNGEON_VAR (62): dungeon variant — checkID = mapID
		all = append(all, qm.updateProgress(charID, CKT_DUNGEON_VAR, mapID, 1)...)
		// CKT_TEAM_DUNGEON (74): team dungeon — checkID = mapID
		all = append(all, qm.updateProgress(charID, CKT_TEAM_DUNGEON, mapID, 1)...)
		// CKT_DUNGEON_TEAM (46): team dungeon variant
		all = append(all, qm.updateProgress(charID, CKT_DUNGEON_TEAM, mapID, 1)...)
	}

	// CKT_CHALLENGE (93): challenge mode participation
	if matchesPlayed > 0 {
		all = append(all, qm.updateProgress(charID, CKT_CHALLENGE, 0, matchesPlayed)...)
	}

	return all
}

// updateBattleProgressLegacy is the old hardcoded quest progress for legacy mode.
func (qm *QuestManager) updateBattleProgressLegacy(charID uint32, kills, damage, matchesPlayed, wins uint32) []*QuestEntry {
	pq := qm.quests[charID]
	if pq == nil {
		return nil
	}

	var updated []*QuestEntry
	for _, q := range pq {
		if q.State != QuestStateInProgress {
			continue
		}
		switch q.QuestID {
		case 10001: // play 1 match
			q.Count += matchesPlayed
			if q.Count >= 1 {
				q.State = QuestStateCompleted
			}
			updated = append(updated, q)
		case 10002: // win 1 match
			q.Count += wins
			if q.Count >= 1 {
				q.State = QuestStateCompleted
			}
			updated = append(updated, q)
		case 10003: // kill 5 enemies
			q.Count += kills
			if q.Count >= 5 {
				q.State = QuestStateCompleted
			}
			updated = append(updated, q)
		case 10004: // deal 10000 damage
			q.Count += damage
			if q.Count >= 10000 {
				q.State = QuestStateCompleted
			}
			updated = append(updated, q)
		case 10005: // use skill 3 times
			// Updated from skill usage, not here
		}
	}
	return updated
}

// NotifyOpenUI is called when client opens a UI panel (msg 281).
func (qm *QuestManager) NotifyOpenUI(charID uint32, uiID uint8) []*QuestEntry {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if qm.catalog != nil {
		return qm.updateProgress(charID, CKT_OPEN_UI, int(uiID), 1)
	}

	// Legacy fallback
	pq := qm.quests[charID]
	if pq == nil {
		return nil
	}
	var updated []*QuestEntry
	for _, q := range pq {
		if q.State == QuestStateInProgress {
			q.Count++
			if q.Count >= 1 {
				q.State = QuestStateCompleted
			}
			updated = append(updated, q)
		}
	}
	return updated
}

// UpdateLevelProgress is called when a player levels up.
func (qm *QuestManager) UpdateLevelProgress(charID uint32, newLevel uint8) []*QuestEntry {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if qm.catalog == nil {
		return nil
	}
	return qm.updateProgress(charID, CKT_LEVEL, 0, uint32(newLevel))
}

// UpdateTankLevel is called when a tank is leveled up.
func (qm *QuestManager) UpdateTankLevel(charID uint32, tankLevel uint8) []*QuestEntry {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if qm.catalog == nil {
		return nil
	}
	return qm.updateProgress(charID, CKT_TANK_LEVEL, 0, uint32(tankLevel))
}

// UpdateOwnTank is called when a player acquires a new tank.
func (qm *QuestManager) UpdateOwnTank(charID uint32, tankID uint32) []*QuestEntry {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if qm.catalog == nil {
		return nil
	}
	return qm.updateProgress(charID, CKT_OWN_TANK, int(tankID), 1)
}

// UpdateTankCount is called to check tank count quests.
func (qm *QuestManager) UpdateTankCount(charID uint32, count uint32) []*QuestEntry {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if qm.catalog == nil {
		return nil
	}
	// For tank count quests, we SET the count rather than increment
	pq := qm.quests[charID]
	if pq == nil {
		return nil
	}
	var updated []*QuestEntry
	for _, q := range pq {
		if q.State != QuestStateInProgress {
			continue
		}
		tmpl := qm.catalog.GetTemplate(q.QuestID)
		if tmpl == nil || tmpl.CheckType != CKT_TANK_COUNT {
			continue
		}
		q.Count = count
		if tmpl.Count > 0 && q.Count >= uint32(tmpl.Count) {
			q.State = QuestStateCompleted
		}
		qm.saveQuestDB(charID, q)
		updated = append(updated, q)
	}
	return updated
}

// ---------------------------------------------------------------------------
// Quest Complete (Reward Claim)
// ---------------------------------------------------------------------------

// CompleteQuest claims a completed quest's reward. Returns the entry and reward info.
func (qm *QuestManager) CompleteQuest(charID, questID, choice uint32) (*QuestEntry, *QuestReward) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	pq := qm.quests[charID]
	if pq == nil {
		return nil, nil
	}
	q, ok := pq[questID]
	if !ok || q.State != QuestStateCompleted {
		return nil, nil
	}

	q.State = QuestStateRewarded
	qm.saveQuestDB(charID, q)

	// Build reward from template
	var reward QuestReward
	if qm.catalog != nil {
		tmpl := qm.catalog.GetTemplate(questID)
		if tmpl != nil {
			reward.Exp = int32(tmpl.Exp)
			reward.Silver = int32(tmpl.Gold)  // template Gold = bạc (silver)
			reward.Golden = int32(tmpl.Gift)  // template Gift = xu khóa (golden)
			reward.Fizz = int32(tmpl.Fizz)
			reward.Items = tmpl.Items
		}
	}

	// Fallback if no template rewards
	if reward.Silver == 0 && reward.Golden == 0 && reward.Exp == 0 && len(reward.Items) == 0 {
		reward.Silver = 50  // legacy: +50 bạc
		reward.Golden = 100 // legacy: +100 xu khóa
	}

	log.Printf("[quest] char %d completed quest %d (choice=%d) → exp=%d silver=%d golden=%d fizz=%d items=%d",
		charID, questID, choice, reward.Exp, reward.Silver, reward.Golden, reward.Fizz, len(reward.Items))

	// Try to unlock next quests in chain
	qm.unlockNextQuests(charID, questID)

	return q, &reward
}

// unlockNextQuests checks if completing a quest should unlock subsequent quests.
// Since quest.json doesn't have prerequisite data, we use heft-based ordering
// for main story (type 3): unlock the next-highest heft quest of the same type.
func (qm *QuestManager) unlockNextQuests(charID uint32, completedQuestID uint32) {
	if qm.catalog == nil {
		return
	}

	tmpl := qm.catalog.GetTemplate(completedQuestID)
	if tmpl == nil || tmpl.Type != 3 { // only chain main story quests
		return
	}

	pq := qm.quests[charID]

	// Find main story quests not yet assigned, sorted by heft
	for _, t := range qm.catalog.ByType[3] {
		if _, exists := pq[t.QuestID]; exists {
			continue // already assigned
		}
		if t.Heft <= tmpl.Heft { // only unlock lower-priority (later) quests
			q := &QuestEntry{
				QuestID: t.QuestID,
				State:   QuestStateInProgress,
				Count:   0,
			}
			pq[t.QuestID] = q
			qm.saveQuestDB(charID, q)
			break // unlock one at a time
		}
	}
}

// RemoveQuest removes a quest from tracking.
func (qm *QuestManager) RemoveQuest(charID, questID uint32) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	if pq := qm.quests[charID]; pq != nil {
		delete(pq, questID)
	}
	qm.deleteQuestDB(charID, questID)
}

// ---------------------------------------------------------------------------
// Stage System
// ---------------------------------------------------------------------------

// ReapStage claims a stage milestone reward.
func (qm *QuestManager) ReapStage(charID, stageID uint32) (result uint32, ok bool) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	ps := qm.stages[charID]
	if ps == nil {
		return 0, false
	}
	s, exists := ps[stageID]
	if !exists || s.Reward != 1 {
		return 0, false
	}

	s.Reaped++
	s.Reward = 0
	log.Printf("[quest] char %d reaped stage %d", charID, stageID)
	return 0, true // result=0 means success
}

// AddFizz adds activity points and updates stage milestones.
func (qm *QuestManager) AddFizz(charID uint32, fizz int32) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	ps := qm.stages[charID]
	if ps == nil {
		return
	}

	// Fizz thresholds for stages 700-706 (from client data)
	thresholds := [7]uint32{20, 40, 60, 80, 100, 120, 150}

	// Find first unclaimed stage and update its value
	for i := uint32(700); i <= 706; i++ {
		s, ok := ps[i]
		if !ok {
			continue
		}
		s.Value += uint32(fizz)
		idx := i - 700
		if idx < 7 && s.Value >= thresholds[idx] && s.Reward == 0 && s.Reaped == 0 {
			s.Reward = 1 // ready to claim
		}
	}
}

// ============================================================================
// Sign-in (Điểm danh) System — unchanged from original
// ============================================================================

// SignInData stores daily sign-in state for a player.
type SignInData struct {
	Flag    uint32
	VipFlag uint32
	Year    uint32
	Month   uint32
	Day     uint32
	Count   uint32
	Stage   uint32
}

// SignInManager handles daily check-in.
type SignInManager struct {
	mu   sync.RWMutex
	db   *sql.DB
	data map[uint32]*SignInData
}

func NewSignInManager() *SignInManager {
	return &SignInManager{
		data: make(map[uint32]*SignInData),
	}
}

// SetDB attaches PostgreSQL and loads persisted sign-in states (including VIP sign-in flags).
func (sm *SignInManager) SetDB(db *sql.DB) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.db = db
	if db == nil {
		return
	}
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS character_sign_ins (
			char_id BIGINT PRIMARY KEY,
			flag BIGINT NOT NULL DEFAULT 0,
			vip_flag BIGINT NOT NULL DEFAULT 0,
			year INT NOT NULL DEFAULT 0,
			month INT NOT NULL DEFAULT 0,
			day INT NOT NULL DEFAULT 0,
			count INT NOT NULL DEFAULT 0,
			stage INT NOT NULL DEFAULT 0,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`)
	if err != nil {
		log.Printf("[signin] table init error: %v", err)
		return
	}
	rows, err := db.Query(`SELECT char_id, flag, vip_flag, year, month, day, count, stage FROM character_sign_ins`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var cid uint32
		d := &SignInData{}
		if rows.Scan(&cid, &d.Flag, &d.VipFlag, &d.Year, &d.Month, &d.Day, &d.Count, &d.Stage) == nil {
			sm.data[cid] = d
		}
	}
}

func (sm *SignInManager) saveLocked(charID uint32, d *SignInData) {
	if sm.db == nil || d == nil {
		return
	}
	_, _ = sm.db.Exec(
		`INSERT INTO character_sign_ins (char_id, flag, vip_flag, year, month, day, count, stage, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		 ON CONFLICT (char_id) DO UPDATE SET
			flag = EXCLUDED.flag,
			vip_flag = EXCLUDED.vip_flag,
			year = EXCLUDED.year,
			month = EXCLUDED.month,
			day = EXCLUDED.day,
			count = EXCLUDED.count,
			stage = EXCLUDED.stage,
			updated_at = NOW()`,
		charID, d.Flag, d.VipFlag, d.Year, d.Month, d.Day, d.Count, d.Stage,
	)
}

func (sm *SignInManager) GetSignIn(charID uint32) *SignInData {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now()
	d := sm.data[charID]
	if d == nil || d.Year != uint32(now.Year()) || d.Month != uint32(now.Month()) {
		d = &SignInData{
			Year:  uint32(now.Year()),
			Month: uint32(now.Month()),
			Day:   uint32(now.Day()),
		}
		sm.data[charID] = d
	} else {
		d.Day = uint32(now.Day())
	}
	return d
}

func (sm *SignInManager) SignToday(charID uint32) (*SignInData, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now()
	d := sm.data[charID]
	if d == nil || d.Year != uint32(now.Year()) || d.Month != uint32(now.Month()) {
		d = &SignInData{
			Year:  uint32(now.Year()),
			Month: uint32(now.Month()),
			Day:   uint32(now.Day()),
		}
		sm.data[charID] = d
	}
	d.Day = uint32(now.Day())

	dayBit := uint32(1) << d.Day
	if d.Flag&dayBit != 0 {
		return d, false
	}

	d.Flag |= dayBit
	d.Count++
	sm.saveLocked(charID, d)
	log.Printf("[signin] char %d signed day %d (count=%d)", charID, d.Day, d.Count)
	return d, true
}

func (sm *SignInManager) SignVip(charID uint32) (*SignInData, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now()
	d := sm.data[charID]
	if d == nil || d.Year != uint32(now.Year()) || d.Month != uint32(now.Month()) {
		d = &SignInData{
			Year:  uint32(now.Year()),
			Month: uint32(now.Month()),
			Day:   uint32(now.Day()),
		}
		sm.data[charID] = d
	}
	d.Day = uint32(now.Day())

	dayBit := uint32(1) << d.Day
	if d.VipFlag&dayBit != 0 {
		return d, false
	}

	d.VipFlag |= dayBit
	sm.saveLocked(charID, d)
	log.Printf("[signin] char %d VIP signed day %d", charID, d.Day)
	return d, true
}

func (sm *SignInManager) ClaimMark(charID, days uint32) (*SignInData, bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	d := sm.data[charID]
	if d == nil {
		return nil, false
	}
	if d.Count < days {
		return d, false
	}
	if d.Stage >= days {
		return d, false
	}

	d.Stage = days
	sm.saveLocked(charID, d)
	log.Printf("[signin] char %d claimed milestone %d days", charID, days)
	return d, true
}

// SwitchRandQuest replaces oldQuestID with another random quest from the same type (or daily/side pool).
func (qm *QuestManager) SwitchRandQuest(charID, oldQuestID uint32) (*QuestEntry, bool) {
	qm.mu.Lock()
	defer qm.mu.Unlock()

	pq := qm.quests[charID]
	if pq == nil || qm.catalog == nil {
		return nil, false
	}
	if _, exists := pq[oldQuestID]; !exists {
		return nil, false
	}
	oldTmpl := qm.catalog.GetTemplate(oldQuestID)
	qType := 1
	if oldTmpl != nil {
		qType = oldTmpl.Type
	}
	var candidates []*QuestTemplate
	for _, tmpl := range qm.catalog.ByType[qType] {
		if tmpl.QuestID == oldQuestID || tmpl.Show == 0 {
			continue
		}
		if _, active := pq[tmpl.QuestID]; !active {
			candidates = append(candidates, tmpl)
		}
	}
	if len(candidates) == 0 {
		for _, t := range []int{1, 4, 11} {
			for _, tmpl := range qm.catalog.ByType[t] {
				if tmpl.QuestID == oldQuestID || tmpl.Show == 0 {
					continue
				}
				if _, active := pq[tmpl.QuestID]; !active {
					candidates = append(candidates, tmpl)
				}
			}
		}
	}
	if len(candidates) == 0 {
		return nil, false
	}

	picked := candidates[rand.Intn(len(candidates))]
	delete(pq, oldQuestID)
	if qm.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = qm.db.ExecContext(ctx, "DELETE FROM character_quests WHERE char_id = $1 AND quest_id = $2", charID, oldQuestID)
		cancel()
	}

	newQ := &QuestEntry{
		QuestID: picked.QuestID,
		State:   QuestStateInProgress,
		Count:   0,
	}
	pq[picked.QuestID] = newQ
	qm.saveQuestDB(charID, newQ)
	log.Printf("[quest] char %d switched rand quest %d -> %d", charID, oldQuestID, picked.QuestID)
	return newQ, true
}
