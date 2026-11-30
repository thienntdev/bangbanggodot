package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"bangbang-server/game"
)

// GiftCodeDef defines a redeemable giftcode or direct-claim reward pack.
type GiftCodeDef struct {
	Code    string
	Title   string
	Desc    string
	Rewards []game.GrantedReward
	Dynamic string // non-empty = build rewards dynamically at claim time
}

// AwardEntry defines an exchange/giftcode entry shown in Fair -> Đổi thưởng.
type AwardEntry struct {
	ID      uint32
	Name    string
	Desc    string
	ActType int   // 1: direct claim, 2: giftcode required (ADT_VALID)
	EndTime int64 // unix timestamp, 0 = no expiry
	Rewards []game.GrantedReward
	Dynamic string // non-empty = build rewards dynamically at claim time
}

// AwardManager manages /awardquery.php, /getuseraward.php, and award/giftcode claims.
type AwardManager struct {
	mu           sync.RWMutex
	db           *sql.DB
	entries      []*AwardEntry
	codes        map[string]GiftCodeDef
	claimedIDs   map[uint32]map[uint32]bool // charID -> awardID -> claimed (for ActType=1)
	claimedCodes map[uint32]map[string]bool // charID -> CODE -> claimed (for ActType=2)
	loadedChars  map[uint32]bool
	itemCatalog  *game.ItemCatalog
}

var globalAwardManager = NewAwardManager()

func itemsX9999(ids ...uint32) []game.GrantedReward {
	out := make([]game.GrantedReward, 0, len(ids))
	for _, id := range ids {
		out = append(out, game.GrantedReward{Kind: "item", ID: id, Quantity: 9999})
	}
	return out
}

// NewAwardManager creates the single Giftcode entry plus direct-claim resource packs.
func NewAwardManager() *AwardManager {
	codes := map[string]GiftCodeDef{
		"BANGBANG": {
			Code:  "BANGBANG",
			Title: "Giftcode Chào Mừng (BANGBANG)",
			Desc:  "20.000 Bạc, 1.000 Xu Khóa, 50 Thạch Anh Mặt Trời và 100 Linh Hồn Thạch.",
			Rewards: []game.GrantedReward{
				{Kind: "currency", CurrName: "silver", Quantity: 20000},
				{Kind: "currency", CurrName: "gift", Quantity: 1000},
				{Kind: "item", ID: 3000148, Quantity: 50},
				{Kind: "item", ID: 3000056, Quantity: 100},
			},
		},
		"TANTHU": {
			Code:  "TANTHU",
			Title: "Giftcode Tân Thủ (TANTHU)",
			Desc:  "10.000 Bạc, 500 Xu Khóa và 5 Rương Tank Ngẫu Nhiên.",
			Rewards: []game.GrantedReward{
				{Kind: "currency", CurrName: "silver", Quantity: 10000},
				{Kind: "currency", CurrName: "gift", Quantity: 500},
				{Kind: "item", ID: 8000111, Quantity: 5},
			},
		},
		"VIP888": {
			Code:  "VIP888",
			Title: "Giftcode Tri Ân (VIP888)",
			Desc:  "50.000 Bạc, 2.000 Xu Khóa, 10 Rương Tank Ngẫu Nhiên và 100 Carbon.",
			Rewards: []game.GrantedReward{
				{Kind: "currency", CurrName: "silver", Quantity: 50000},
				{Kind: "currency", CurrName: "gift", Quantity: 2000},
				{Kind: "item", ID: 8000111, Quantity: 10},
				{Kind: "item", ID: 3000004, Quantity: 100},
			},
		},
		"MANH999": {
			Code:    "MANH999",
			Title:   "Giftcode Mảnh Tank (MANH999)",
			Desc:    "Nhận x999 mảnh tank (1 sao) dùng để đổi tank cho tất cả xe tăng.",
			Dynamic: "tank_shards_999",
		},
	}

	entries := []*AwardEntry{
		{
			ID:      1,
			Name:    "Nhập Giftcode Đổi Thưởng",
			Desc:    "Nhập mã Giftcode của bạn để nhận quà gửi vào Thư.",
			ActType: 2,
		},
		{
			ID:      2,
			Name:    "Full Nguyên Liệu Nâng Cấp Tank (x9999)",
			Desc:    "Nhận x9999 toàn bộ nguyên liệu nâng cấp & cường hóa Tank (Mảnh Sắt..Volfram, Topaz..Linh Hồn Thạch, Moonlight, Thạch Anh Mặt Trời).",
			ActType: 1,
			Rewards: itemsX9999(
				3000001, 3000002, 3000003, 3000004, 3000005, 3000006,
				3000051, 3000052, 3000053, 3000054, 3000055, 3000056,
				3000147, 3000148,
			),
		},
		{
			ID:      3,
			Name:    "Full Nguyên Liệu Nâng Cấp Pet (x9999)",
			Desc:    "Nhận x9999 toàn bộ Chip siêu dẫn (1-8), Siêu tinh thể (1-10) và Lõi vạn năng (1-10).",
			ActType: 1,
			Rewards: itemsX9999(
				3700001, 3700002, 3700003, 3700004, 3700005, 3700006, 3700007, 3700008,
				3800001, 3800002, 3800003, 3800004, 3800005, 3800006, 3800007, 3800008, 3800009, 3800010,
				4400001, 4400002, 4400003, 4400004, 4400005, 4400006, 4400007, 4400008, 4400009, 4400010,
			),
		},
		{
			ID:      4,
			Name:    "Full Trứng Hỏa Kỳ Lân & Trứng Pet (x9999)",
			Desc:    "Nhận x9999 Trứng Hỏa Kỳ Lân, Tử Kỳ Lân, Bích Kỳ Lân, Trứng Thần Bí, Trứng Trợ Thủ Cao và Kero.",
			ActType: 1,
			Rewards: itemsX9999(
				2005025, 2005024, 2005023, 2005022, 2005018, 2005015, 2005019, 2005020, 2005021,
			),
		},
		{
			ID:      5,
			Name:    "Full Trứng Tank & Rương Tank (x9999)",
			Desc:    "Nhận x9999 Rương Tank Ngẫu Nhiên, Trứng Thánh Gióng, Xe Bí Ngô, Người Cây, Kỵ Sĩ Canh Gác, Tư Mã Ý...",
			ActType: 1,
			Rewards: itemsX9999(
				8000111, 2009300, 2009302, 2010007, 2003065, 2003503,
			),
		},
		{
			ID:      6,
			Name:    "Full Xu, Xu Khóa & Bạc (9.999.999)",
			Desc:    "Nhận 9.999.999 Xu vàng, 9.999.999 Xu Khóa và 9.999.999 Bạc.",
			ActType: 1,
			Rewards: []game.GrantedReward{
				{Kind: "currency", CurrName: "cash", Quantity: 9999999},
				{Kind: "currency", CurrName: "gift", Quantity: 9999999},
				{Kind: "currency", CurrName: "silver", Quantity: 9999999},
			},
		},
	}

	return &AwardManager{
		claimedIDs:   make(map[uint32]map[uint32]bool),
		claimedCodes: make(map[uint32]map[string]bool),
		loadedChars:  make(map[uint32]bool),
		codes:        codes,
		entries:      entries,
	}
}

// SetDB attaches PostgreSQL persistence for claimed awards/giftcodes.
func (m *AwardManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db == nil {
		return
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS character_awards (
			char_id BIGINT NOT NULL,
			award_key TEXT NOT NULL,
			claimed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			PRIMARY KEY (char_id, award_key)
		)
	`); err != nil {
		log.Printf("[award] create character_awards table failed: %v", err)
	}
}

// SetItemCatalog attaches the ItemCatalog for dynamic reward generation.
func (m *AwardManager) SetItemCatalog(catalog *game.ItemCatalog) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.itemCatalog = catalog
}

func (m *AwardManager) ensureLoadedLocked(charID uint32) {
	if charID == 0 || m.loadedChars[charID] || m.db == nil {
		return
	}
	m.loadedChars[charID] = true
	rows, err := m.db.Query(`SELECT award_key FROM character_awards WHERE char_id = $1`, charID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if rows.Scan(&key) != nil {
			continue
		}
		if strings.HasPrefix(key, "id:") {
			if id, err := strconv.ParseUint(strings.TrimPrefix(key, "id:"), 10, 32); err == nil {
				if m.claimedIDs[charID] == nil {
					m.claimedIDs[charID] = make(map[uint32]bool)
				}
				m.claimedIDs[charID][uint32(id)] = true
			}
		} else if strings.HasPrefix(key, "code:") {
			code := strings.TrimPrefix(key, "code:")
			if m.claimedCodes[charID] == nil {
				m.claimedCodes[charID] = make(map[string]bool)
			}
			m.claimedCodes[charID][code] = true
		}
	}
}

func (m *AwardManager) persistClaimLocked(charID uint32, key string) {
	if m.db == nil {
		return
	}
	_, _ = m.db.Exec(
		`INSERT INTO character_awards (char_id, award_key) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
		charID, key,
	)
}

// GetGlobalAwardManager returns the shared AwardManager instance.
func GetGlobalAwardManager() *AwardManager {
	return globalAwardManager
}

// ServeHTTP handles /awardquery.php and /getuseraward.php.
func (m *AwardManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.URL.Path == "/getuseraward.php" {
		accID, _ := strconv.ParseUint(r.URL.Query().Get("account_id"), 10, 32)
		charID := uint32(accID)
		m.mu.Lock()
		m.ensureLoadedLocked(charID)
		userClaimed := m.claimedIDs[charID]
		var okList, okCodeList, completeList []string
		for _, e := range m.entries {
			idStr := strconv.FormatUint(uint64(e.ID), 10)
			if e.ActType == 2 {
				okCodeList = append(okCodeList, idStr)
			} else if userClaimed != nil && userClaimed[e.ID] {
				completeList = append(completeList, idStr)
			} else {
				okList = append(okList, idStr)
			}
		}
		m.mu.Unlock()

		resp := map[string]string{
			"ok":       strings.Join(okList, ","),
			"ok_code":  strings.Join(okCodeList, ","),
			"complete": strings.Join(completeList, ","),
			"hide":     "",
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	// /awardquery.php
	m.mu.RLock()
	var sb strings.Builder
	sb.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n<award>\n")
	for _, e := range m.entries {
		sb.WriteString(fmt.Sprintf(
			"  <row op_act_id=\"%d\" op_act_name=\"%s\" op_act_desc=\"%s\" op_act_type=\"%d\" op_act_time_end=\"%d\" op_act_plat=\"\"/>\n",
			e.ID,
			html.EscapeString(e.Name),
			html.EscapeString(e.Desc),
			e.ActType,
			e.EndTime,
		))
	}
	sb.WriteString("</award>\n")
	m.mu.RUnlock()

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(sb.String()))
}

// ClaimAward validates and marks a direct award or giftcode as claimed for charID.
func (m *AwardManager) ClaimAward(charID uint32, awardID uint32, code string) (*GiftCodeDef, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ensureLoadedLocked(charID)

	var target *AwardEntry
	for _, e := range m.entries {
		if e.ID == awardID {
			target = e
			break
		}
	}
	if target == nil {
		return nil, false
	}

	if target.ActType == 2 {
		trimmed := strings.ToUpper(strings.TrimSpace(code))
		def, ok := m.codes[trimmed]
		if !ok {
			return nil, false
		}
		if m.claimedCodes[charID] != nil && m.claimedCodes[charID][trimmed] {
			return nil, false
		}
		if m.claimedCodes[charID] == nil {
			m.claimedCodes[charID] = make(map[string]bool)
		}
		m.claimedCodes[charID][trimmed] = true
		m.persistClaimLocked(charID, "code:"+trimmed)
		result := def
		if result.Dynamic != "" {
			result.Rewards = m.buildDynamicRewards(result.Dynamic)
		}
		return &result, true
	}

	// Direct-claim pack (ActType == 1)
	if m.claimedIDs[charID] != nil && m.claimedIDs[charID][awardID] {
		return nil, false
	}
	if m.claimedIDs[charID] == nil {
		m.claimedIDs[charID] = make(map[uint32]bool)
	}
	m.claimedIDs[charID][awardID] = true
	m.persistClaimLocked(charID, fmt.Sprintf("id:%d", awardID))

	rewards := target.Rewards
	if target.Dynamic != "" {
		rewards = m.buildDynamicRewards(target.Dynamic)
	}
	return &GiftCodeDef{
		Title:   target.Name,
		Desc:    target.Desc,
		Rewards: rewards,
	}, true
}

// buildDynamicRewards generates rewards at claim time for dynamic entries.
func (m *AwardManager) buildDynamicRewards(tag string) []game.GrantedReward {
	switch tag {
	case "tank_shards_999":
		return m.buildTankShardRewards(999)
	default:
		return nil
	}
}

// buildTankShardRewards creates x(count) of each "Mảnh [TankName]" (type=26, cont=3, 2003xxx range).
// These are the stackable shards used in TANK ITEM exchange tab (100 mảnh → 1 tank).
func (m *AwardManager) buildTankShardRewards(count int32) []game.GrantedReward {
	if m.itemCatalog == nil {
		log.Printf("[award] itemCatalog not set, cannot build tank shard rewards")
		return nil
	}
	var rewards []game.GrantedReward
	for itemID, itemType := range m.itemCatalog.ItemTypes {
		// type 26 = "Mảnh tank" shards, range 2003200+ are the tank exchange shards
		if itemType != 26 || itemID < 2003200 || itemID >= 2004000 {
			continue
		}
		// Only stackable ones (stack >= 9999)
		if sm, ok := m.itemCatalog.ItemStackMax[itemID]; !ok || sm < 9999 {
			continue
		}
		rewards = append(rewards, game.GrantedReward{
			Kind:     "item",
			ID:       itemID,
			Quantity: count,
		})
	}
	log.Printf("[award] built tank_shards_%d: %d shard items", count, len(rewards))
	return rewards
}
