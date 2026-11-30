package game

import (
	"database/sql"
	"encoding/json"
	"log"
	"sync"
)

// ============================================================================
// PvE Progression & Military Rank System
// Client expects:
//   C→S 308: request solo PvE info (empty)
//   C→S 304: select tutor map (u32 mapId)
//   C→S 307: sweep solo map (u32 cityId, u32 count)
//   C→S 306: reset map enter count (u32 mapId)
//   C→S 558: request PvE record (u32 mapId)
//   S→C 1303: city info init (array CITY_INFO)
//   S→C 1304: update city info (array CITY_INFO)
//   S→C 1300: chapter scenes (u32 chapterId, array CHAPTER_SCENE) — simplified
//   S→C 1305: sweep solo award (array SettleAwardInfo)
//   S→C 1516: PvE record (OnePveRecord + u8 byte)
//   S→C 85: update char data (u8 type=27, u32 militaryStar, utf8 "")
// ============================================================================

// CityInfo is the wire-level PvE city record.
// 18 bytes: u32 cityId, u32 value, u8 evalEasy, u8 evalDiff, u32 diffPass, u32 resetTime
type CityInfo struct {
	CityID    uint32
	Value     uint32 // bitmask flags
	EvalEasy  uint8  // normal grade
	EvalDiff  uint8  // hard grade
	DiffPass  uint32 // hard passes today
	ResetTime uint32 // daily reset count
}

// CityFlag bitmask constants.
const (
	CityFlagEnable      uint32 = 1
	CityFlagLevel       uint32 = 2
	CityFlagQuest       uint32 = 4
	CityFlagPreCity     uint32 = 8
	CityFlagCommon      uint32 = 16  // permanent normal clear
	CityFlagHero        uint32 = 32  // permanent hard clear
	CityFlagCommonToday uint32 = 64  // cleared today normal
	CityFlagHeroToday   uint32 = 128 // cleared today hard
)

// PlayerPveData stores PvE data for one player.
type PlayerPveData struct {
	Cities       map[uint32]*CityInfo
	MilitaryStar uint32
}

// PveManager manages PvE data for all players.
type PveManager struct {
	mu      sync.RWMutex
	db      *sql.DB
	players map[uint32]*PlayerPveData
}

func NewPveManager() *PveManager {
	return &PveManager{
		players: make(map[uint32]*PlayerPveData),
	}
}

// SetDB attaches PostgreSQL and loads persisted PvE progress across all 9 chapters.
func (m *PveManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db == nil {
		return
	}
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS pve_progress (
			char_id BIGINT PRIMARY KEY,
			military_star INT NOT NULL DEFAULT 0,
			cities_json TEXT NOT NULL DEFAULT '{}',
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`)
	if err != nil {
		log.Printf("[pve] table init error: %v", err)
		return
	}
	rows, err := db.Query(`SELECT char_id, military_star, cities_json FROM pve_progress`)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var cid uint32
		var stars uint32
		var citiesJSON string
		if rows.Scan(&cid, &stars, &citiesJSON) == nil {
			data := m.getOrCreate(cid)
			data.MilitaryStar = stars
			var saved map[uint32]*CityInfo
			if json.Unmarshal([]byte(citiesJSON), &saved) == nil {
				for id, ci := range saved {
					if ci != nil {
						data.Cities[id] = ci
					}
				}
			}
		}
	}
}

func (m *PveManager) savePlayerLocked(charID uint32, data *PlayerPveData) {
	if m.db == nil || data == nil {
		return
	}
	raw, err := json.Marshal(data.Cities)
	if err != nil {
		return
	}
	_, _ = m.db.Exec(
		`INSERT INTO pve_progress (char_id, military_star, cities_json, updated_at)
		 VALUES ($1, $2, $3, NOW())
		 ON CONFLICT (char_id) DO UPDATE SET military_star = EXCLUDED.military_star, cities_json = EXCLUDED.cities_json, updated_at = NOW()`,
		charID, data.MilitaryStar, string(raw),
	)
}

// PveCityMeta defines one of the 52 PvE stages across 9 chapters.
type PveCityMeta struct {
	CityID    uint32
	NormalMap uint32
	HardMap   uint32
	PreCity   uint32
	Chapter   uint8
}

// All 52 PvE cities across Chapters 1..9 matching client pve_hall_atlas.gd CITIES.
var allPveCities = []PveCityMeta{
	// Chapter 1
	{10100, 201, 0, 0, 1}, {10200, 204, 0, 10100, 1}, {10300, 205, 0, 10200, 1}, {10400, 203, 0, 10300, 1}, {10500, 206, 0, 10400, 1},
	// Chapter 2
	{20100, 211, 5211, 10500, 2}, {20200, 212, 5212, 20100, 2}, {20300, 213, 5213, 20200, 2},
	{20400, 401, 5401, 20300, 2}, {20500, 402, 5402, 20400, 2}, {20600, 403, 5403, 20500, 2},
	// Chapter 3
	{30100, 404, 5404, 20600, 3}, {30200, 405, 5405, 30100, 3}, {30300, 406, 5406, 30200, 3},
	{30400, 301, 5301, 30300, 3}, {30500, 302, 5302, 30400, 3}, {30600, 303, 5303, 30500, 3},
	{30701, 13101, 14101, 0, 3},
	// Chapter 4
	{40100, 701, 5701, 30600, 4}, {40200, 702, 5702, 40100, 4}, {40300, 703, 5703, 40200, 4},
	{40400, 304, 5304, 40300, 4}, {40500, 305, 5305, 40400, 4}, {40600, 306, 5306, 40500, 4},
	{40701, 23101, 24101, 0, 4},
	// Chapter 5
	{50100, 501, 5501, 40600, 5}, {50200, 502, 5502, 50100, 5}, {50300, 503, 5503, 50200, 5},
	{50400, 504, 5504, 50300, 5}, {50500, 505, 5505, 50400, 5}, {50600, 506, 5506, 50500, 5},
	{50701, 33101, 34101, 0, 5},
	// Chapter 6
	{60100, 601, 5601, 50600, 6}, {60200, 602, 5602, 60100, 6}, {60300, 603, 5603, 60200, 6},
	{60400, 30101, 31101, 60300, 6}, {60500, 30102, 31102, 60400, 6}, {60600, 30103, 31103, 60500, 6},
	// Chapter 7
	{70100, 31201, 32201, 60600, 7}, {70200, 31202, 32202, 70100, 7}, {70300, 31203, 32203, 70200, 7},
	{70400, 31301, 32301, 70300, 7}, {70500, 31302, 32302, 70400, 7}, {70600, 31303, 32303, 70500, 7},
	// Chapter 8
	{80100, 31401, 32401, 70600, 8}, {80200, 31402, 32402, 80100, 8}, {80300, 31403, 32403, 80200, 8},
	{80400, 31501, 32501, 80300, 8}, {80500, 31502, 32502, 80400, 8}, {80600, 31503, 32503, 80500, 8},
	// Chapter 9
	{90100, 31601, 32601, 80600, 9}, {90200, 31602, 32602, 90100, 9},
}

func pveCityByMap(mapID uint32) (PveCityMeta, bool, bool) {
	for _, meta := range allPveCities {
		if meta.NormalMap == mapID {
			return meta, false, true
		}
		if meta.HardMap != 0 && meta.HardMap == mapID {
			return meta, true, true
		}
	}
	return PveCityMeta{}, false, false
}

func pveCityByID(cityID uint32) (PveCityMeta, bool) {
	for _, meta := range allPveCities {
		if meta.CityID == cityID {
			return meta, true
		}
	}
	return PveCityMeta{}, false
}

func (m *PveManager) getOrCreate(charID uint32) *PlayerPveData {
	data, ok := m.players[charID]
	if !ok {
		data = &PlayerPveData{
			Cities: make(map[uint32]*CityInfo, len(allPveCities)),
		}
		for _, meta := range allPveCities {
			flags := CityFlagLevel | CityFlagQuest
			if meta.PreCity == 0 {
				flags |= CityFlagEnable | CityFlagPreCity
			}
			data.Cities[meta.CityID] = &CityInfo{
				CityID: meta.CityID,
				Value:  flags,
			}
		}
		m.players[charID] = data
	}
	m.syncUnlockFlagsLocked(data)
	return data
}

// syncUnlockFlagsLocked updates CityFlagPreCity and CityFlagEnable on all cities
// according to whether their prerequisite city has been cleared (CityFlagCommon).
func (m *PveManager) syncUnlockFlagsLocked(data *PlayerPveData) {
	if data == nil {
		return
	}
	for _, meta := range allPveCities {
		c := data.Cities[meta.CityID]
		if c == nil {
			continue
		}
		if meta.PreCity == 0 {
			c.Value |= CityFlagEnable | CityFlagLevel | CityFlagQuest | CityFlagPreCity
			continue
		}
		pre := data.Cities[meta.PreCity]
		if pre != nil && (pre.Value&CityFlagCommon != 0 || c.Value&CityFlagCommon != 0) {
			c.Value |= CityFlagEnable | CityFlagLevel | CityFlagQuest | CityFlagPreCity
		} else {
			c.Value &^= CityFlagEnable | CityFlagPreCity
			c.Value |= CityFlagLevel | CityFlagQuest
		}
	}
}

// GetCities returns all PvE cities for a player.
func (m *PveManager) GetCities(charID uint32) []CityInfo {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	result := make([]CityInfo, 0, len(data.Cities))
	for _, c := range data.Cities {
		result = append(result, *c)
	}
	return result
}

// GetMilitaryStar returns military star count for a player.
func (m *PveManager) GetMilitaryStar(charID uint32) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	return data.MilitaryStar
}

// SetMilitaryStar sets military star count for a player.
func (m *PveManager) SetMilitaryStar(charID uint32, stars uint32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	data.MilitaryStar = stars
	m.syncUnlockFlagsLocked(data)
	m.savePlayerLocked(charID, data)
}

// RecordPveClear records completion of a PvE map (normal or hard) and returns the updated CityInfo.
func (m *PveManager) RecordPveClear(charID uint32, mapID uint32, eval uint8) *CityInfo {
	meta, hard, ok := pveCityByMap(mapID)
	if !ok {
		return nil
	}
	if eval == 0 {
		eval = 3 // default S/3-star pass
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	c := data.Cities[meta.CityID]
	if c == nil {
		c = &CityInfo{CityID: meta.CityID, Value: CityFlagEnable | CityFlagLevel | CityFlagQuest | CityFlagPreCity}
		data.Cities[meta.CityID] = c
	}
	if hard {
		c.Value |= CityFlagHero | CityFlagHeroToday
		if eval > c.EvalDiff {
			c.EvalDiff = eval
		}
		c.DiffPass++
	} else {
		c.Value |= CityFlagCommon | CityFlagCommonToday
		if eval > c.EvalEasy {
			c.EvalEasy = eval
		}
	}
	m.syncUnlockFlagsLocked(data)
	m.savePlayerLocked(charID, data)
	cp := *c
	return &cp
}

// ResetCityCount resets daily hard pass count for a city/map and increments ResetTime.
func (m *PveManager) ResetCityCount(charID uint32, mapOrCityID uint32) *CityInfo {
	cityID := mapOrCityID
	if meta, _, ok := pveCityByMap(mapOrCityID); ok {
		cityID = meta.CityID
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	c := data.Cities[cityID]
	if c == nil {
		return nil
	}
	c.DiffPass = 0
	c.ResetTime++
	m.syncUnlockFlagsLocked(data)
	m.savePlayerLocked(charID, data)
	cp := *c
	return &cp
}

// SweepCity computes rewards for sweeping a PvE city/map `count` times and updates city stats.
func (m *PveManager) SweepCity(charID uint32, mapOrCityID uint32, count uint32) (*CityInfo, uint8, bool) {
	if count == 0 {
		count = 1
	}
	cityID := mapOrCityID
	chapter := uint8(1)
	hard := false
	if meta, isHard, ok := pveCityByMap(mapOrCityID); ok {
		cityID = meta.CityID
		chapter = meta.Chapter
		hard = isHard
	} else if meta, ok := pveCityByID(mapOrCityID); ok {
		cityID = meta.CityID
		chapter = meta.Chapter
	} else {
		return nil, 1, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data := m.getOrCreate(charID)
	c := data.Cities[cityID]
	if c == nil {
		return nil, chapter, false
	}
	if hard {
		c.Value |= CityFlagHero | CityFlagHeroToday
		c.DiffPass += count
	} else {
		c.Value |= CityFlagCommon | CityFlagCommonToday
	}
	m.syncUnlockFlagsLocked(data)
	m.savePlayerLocked(charID, data)
	cp := *c
	return &cp, chapter, true
}
