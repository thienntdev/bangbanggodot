package game

import (
	"database/sql"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/google/uuid"
)

// ============================================================================
// Talent System — built from scratch based on Godot client protocol.
// Client expects:
//   C→S 420: add talent page (utf8 pageName, u8 buyType)
//   C→S 421: save talent page (TALENT_PAGE struct)
//   C→S 422: op talent page  (u32 opType, utf8 pageUuid, utf8 tankUuid)
//   S→C 1450: update talent page (u32 opType, TALENT_PAGE)
//   S→C 1451: op talent page (u32 opType, utf8 pageUuid)
//   S→C 1452: talent info (array TALENT_PAGE, u32 totalPoint, u8 buyPageCount)
//   S→C 1453: talent total point (u32 totalPoint)
// ============================================================================

const (
	TalentMaxFreePages = 5
	TalentMaxBuyPages  = 10 // max purchased pages
	TalentMaxGrids     = 65535

	TalentOpAdd     uint32 = 1
	TalentOpSave    uint32 = 2
	TalentOpReset   uint32 = 3
	TalentOpDel     uint32 = 4
	TalentOpSetCur  uint32 = 5
	TalentOpAllPage uint32 = 6
	TalentOpCopy    uint32 = 7
)

// TalentGrid represents one talent node in a page.
type TalentGrid struct {
	TalentID uint32
	Level    uint16
}

// TalentPage represents a talent page.
type TalentPage struct {
	UUID       string
	Name       string
	Tree       []TalentGrid
	CreateTime uint32
}

// PlayerTalentData stores all talent data for one player.
type PlayerTalentData struct {
	Pages        []TalentPage
	TotalPoint   uint32
	BuyPageCount uint8
}

// TalentManager manages talent data for all players.
type TalentManager struct {
	mu      sync.RWMutex
	db      *sql.DB
	players map[uint32]*PlayerTalentData // charID -> data
}

func NewTalentManager() *TalentManager {
	return &TalentManager{
		players: make(map[uint32]*PlayerTalentData),
	}
}

// SetDB attaches PostgreSQL and loads persisted talent pages.
func (m *TalentManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db == nil {
		return
	}
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS talent_data (
			char_id BIGINT PRIMARY KEY,
			data_json TEXT NOT NULL DEFAULT '{}',
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`)
	if err != nil {
		log.Printf("[talent] table init error: %v", err)
		return
	}
	rows, err := db.Query(`SELECT char_id, data_json FROM talent_data`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var cid uint32
		var raw string
		if rows.Scan(&cid, &raw) == nil {
			var pd PlayerTalentData
			if json.Unmarshal([]byte(raw), &pd) == nil && len(pd.Pages) > 0 {
				m.players[cid] = &pd
			}
		}
	}
}

func (m *TalentManager) savePlayerLocked(charID uint32, data *PlayerTalentData) {
	if m.db == nil || data == nil {
		return
	}
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	_, _ = m.db.Exec(`
		INSERT INTO talent_data (char_id, data_json, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (char_id) DO UPDATE SET data_json = EXCLUDED.data_json, updated_at = NOW()`,
		charID, string(b))
}

func (m *TalentManager) getOrCreate(charID uint32) *PlayerTalentData {
	data, ok := m.players[charID]
	if !ok {
		// Initialize with one default page
		data = &PlayerTalentData{
			Pages: []TalentPage{
				{
					UUID:       uuid.New().String(),
					Name:       "Kỹ Thuật 1",
					Tree:       nil,
					CreateTime: uint32(time.Now().Unix()),
				},
			},
			TotalPoint:   30, // default talent points
			BuyPageCount: 0,
		}
		m.players[charID] = data
	}
	return data
}

// GetTalentInfo returns all talent data for a player.
func (m *TalentManager) GetTalentInfo(charID uint32) *PlayerTalentData {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.getOrCreate(charID)
}

// NeedsPurchase returns true if the player has used all free+bought talent page slots.
func (m *TalentManager) NeedsPurchase(charID uint32) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	maxPages := TalentMaxFreePages + int(data.BuyPageCount)
	return len(data.Pages) >= maxPages
}

// AddPage adds a new talent page. If free slots are full and buyType > 0, increments BuyPageCount.
func (m *TalentManager) AddPage(charID uint32, name string, buyType uint8) *TalentPage {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)

	maxPages := TalentMaxFreePages + int(data.BuyPageCount)
	if len(data.Pages) >= maxPages {
		if buyType == 0 {
			return nil
		}
		data.BuyPageCount++
	}

	page := TalentPage{
		UUID:       uuid.New().String(),
		Name:       name,
		Tree:       nil,
		CreateTime: uint32(time.Now().Unix()),
	}
	data.Pages = append(data.Pages, page)
	m.savePlayerLocked(charID, data)
	return &data.Pages[len(data.Pages)-1]
}

// CopyPage duplicates an existing talent page (or the first page if srcUUID is empty).
func (m *TalentManager) CopyPage(charID uint32, srcUUID string) *TalentPage {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	maxPages := TalentMaxFreePages + int(data.BuyPageCount)
	if len(data.Pages) >= maxPages || len(data.Pages) == 0 {
		return nil
	}
	var src *TalentPage
	for i := range data.Pages {
		if data.Pages[i].UUID == srcUUID {
			src = &data.Pages[i]
			break
		}
	}
	if src == nil {
		src = &data.Pages[0]
	}
	copiedTree := make([]TalentGrid, len(src.Tree))
	copy(copiedTree, src.Tree)
	page := TalentPage{
		UUID:       uuid.New().String(),
		Name:       "Bản sao",
		Tree:       copiedTree,
		CreateTime: uint32(time.Now().Unix()),
	}
	data.Pages = append(data.Pages, page)
	m.savePlayerLocked(charID, data)
	cp := page
	return &cp
}

// SavePage updates an existing talent page's tree and name.
func (m *TalentManager) SavePage(charID uint32, page TalentPage) *TalentPage {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)

	for i := range data.Pages {
		if data.Pages[i].UUID == page.UUID {
			data.Pages[i].Name = page.Name
			data.Pages[i].Tree = page.Tree
			m.savePlayerLocked(charID, data)
			return &data.Pages[i]
		}
	}
	return nil
}

// ResetPage clears the tree of a talent page.
func (m *TalentManager) ResetPage(charID uint32, pageUUID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)

	for i := range data.Pages {
		if data.Pages[i].UUID == pageUUID {
			data.Pages[i].Tree = nil
			m.savePlayerLocked(charID, data)
			return true
		}
	}
	return false
}

// DeletePage removes a talent page. Returns false if page not found or is the last one.
func (m *TalentManager) DeletePage(charID uint32, pageUUID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)

	if len(data.Pages) <= 1 {
		return false // can't delete last page
	}

	for i := range data.Pages {
		if data.Pages[i].UUID == pageUUID {
			data.Pages = append(data.Pages[:i], data.Pages[i+1:]...)
			m.savePlayerLocked(charID, data)
			return true
		}
	}
	return false
}
