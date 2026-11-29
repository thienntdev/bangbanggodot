package game

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"log"
	"math/big"
	"os"
	"regexp"
	"strconv"
	"time"
)

// ============================================================================
// Item Catalog & Gift Box System
// Loads box definitions from normal_shop_catalog.json and handles gift box
// opening with random/fixed rewards.
// ============================================================================

// BoxReward represents a single reward entry in a box definition.
type BoxReward struct {
	Kind     string      `json:"kind"` // "item", "tank", "currency"
	ID       interface{} `json:"id"`   // uint32 for items/tanks, string for currency
	Quantity int32       `json:"quantity"`
}

// BoxDef represents a gift box / egg definition.
type BoxDef struct {
	ItemID          uint32      `json:"itemId"`
	Name            string      `json:"name"`
	Mode            string      `json:"mode"` // "fixed" or "random"
	MainPercent     int         `json:"main_percent"`
	MaterialPercent int         `json:"material_percent"`
	FixedRewards    []BoxReward `json:"fixed_rewards"`
	MainRewards     []BoxReward `json:"main_rewards"`
	MaterialRewards []BoxReward `json:"material_rewards"`
	DuplicatePolicy string      `json:"duplicate_policy"` // e.g. "reject_owned_unique_main"
	NativeType      int         `json:"nativeType"`       // 20=gift, 27=egg
	Container       int         `json:"container"`
}

// RewardDef describes a reward template from the catalog.
type RewardDef struct {
	Key       string `json:"key"`
	Kind      string `json:"kind"` // "item", "tank"
	ID        uint32 `json:"id"`
	Category  string `json:"category"`
	Name      string `json:"name"`
	Container int    `json:"container"`
	StackMax  int    `json:"stack_max"`
	Unique    bool   `json:"unique"`
}

// GrantedReward represents a single granted reward from opening a box/present or sign-in.
type GrantedReward struct {
	Kind     string // "item", "tank", "currency"
	ID       uint32 // template ID for items/tanks
	CurrName string // "cash" (Xu), "gift" (Xu khóa), "silver"/"golden" (Bạc)
	Quantity int32
}

// CurrencyGrant defines what currency a consumable item gives per unit.
type CurrencyGrant struct {
	Cash   int32
	Golden int32 // xu khóa (Store.Golden, SettleAwardInfo.Gift)
	Silver int32 // bạc (Store.Silver, SettleAwardInfo.Golden)
}

// PresentEntry represents one reward row from bag.json "presents".
// Format in bag.json: [giveType, reuseA, count]
//
//	giveType 1 = item/pet/skin (reuseA = itemID)
//	giveType 2 = currency (reuseA: 1=cash/xu, 2=silver/bạc, 3=gift/xu khóa)
//	giveType 3 = tank (reuseA = tankID)
type PresentEntry struct {
	GiveType int
	ReuseA   uint32
	Count    int32
}

// SignInCatalog holds daily, milestone, and VIP sign-in rewards loaded from events.json.
type SignInCatalog struct {
	Week    [7][]GrantedReward         // index 0=Sun..6=Sat
	Marks   map[uint32][]GrantedReward // milestone days (5, 12, 21) → rewards
	VipGift [][]GrantedReward          // index (vipLevel-1) → rewards
}

// ItemCatalog holds box definitions, present definitions, container types, and sign-in rewards.
type ItemCatalog struct {
	Boxes           map[uint32]*BoxDef        // itemId → box definition (normal_shop_catalog.json)
	Rewards         map[string]*RewardDef     // "item:3000148" → reward info
	Presents        map[uint32][]PresentEntry // itemId → present rewards (bag.json "presents")
	ItemContainers  map[uint32]uint8          // itemId → container type (bag.json "items" row[5])
	ItemTypes       map[uint32]int            // itemId → item type (bag.json "items" row[4])
	ItemReuse       map[uint32]uint32         // itemId → reuse/requirement ID (bag.json "items" row[9])
	ItemStackMax    map[uint32]int32          // itemId → max stack (bag.json "items" row[6])
	TankCardsByTank map[uint32]uint32         // tankID → base tank card itemID (type 46)
	SignIn          SignInCatalog                // sign-in rewards (events.json)
	ConvertRecipes  map[uint32]*ConvertRecipe      // convert/exchange recipes (ItemConvertTemplate_table.xml)
	HelperDismantle map[uint32]HelperDismantleRule   // pet templateID -> extra AI shard drop parsed from helper.json
	HelperCosts     map[int]map[int]HelperCostRule   // kind (1=strengthen, 2=star) -> target level -> cost rule
	HelperMats      map[uint32]HelperMatRule         // helper.json "mats" itemID -> rule
	HelperLimits    map[uint32]HelperTplLimits       // helper.json "tpl" pet templateID -> max level/rank/up
	FairWheels      map[uint32][]WheelSlot           // fair.json "wheel" kind (1=normal, 3=vip) -> slots with weights
}

// WheelSlot represents one slice of the Mystic Ball roulette wheel.
type WheelSlot struct {
	SlotID uint32
	ItemID uint32
	Count  int32
	Weight int
}

// LoadFairJSON loads Mystic Ball roulette wheels and drop weights from fair.json.
func (c *ItemCatalog) LoadFairJSON(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var data struct {
		Wheel   map[string][][]int64 `json:"wheel"`
		Weights map[string][]int     `json:"weights"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	if c.FairWheels == nil {
		c.FairWheels = make(map[uint32][]WheelSlot)
	}
	total := 0
	for kStr, rows := range data.Wheel {
		kind, err := strconv.ParseUint(kStr, 10, 32)
		if err != nil {
			continue
		}
		weights := data.Weights[kStr]
		slots := make([]WheelSlot, 0, len(rows))
		for idx, r := range rows {
			if len(r) < 3 {
				continue
			}
			w := 10
			if idx < len(weights) && weights[idx] > 0 {
				w = weights[idx]
			}
			slots = append(slots, WheelSlot{
				SlotID: uint32(r[0]),
				ItemID: uint32(r[1]),
				Count:  int32(r[2]),
				Weight: w,
			})
			total++
		}
		c.FairWheels[uint32(kind)] = slots
	}
	log.Printf("[catalog] Loaded %d roulette wheel slots from %s", total, path)
	return nil
}

// RollWheelSlot picks a weighted random slot from FairWheels[kind].
func (c *ItemCatalog) RollWheelSlot(kind uint32) (WheelSlot, bool) {
	slots := c.FairWheels[kind]
	if len(slots) == 0 {
		return WheelSlot{}, false
	}
	total := 0
	for _, s := range slots {
		if s.Weight > 0 {
			total += s.Weight
		}
	}
	if total <= 0 {
		return slots[0], true
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(total)))
	roll := 0
	if err == nil {
		roll = int(n.Int64())
	}
	acc := 0
	for _, s := range slots {
		if s.Weight <= 0 {
			continue
		}
		acc += s.Weight
		if roll < acc {
			return s, true
		}
	}
	return slots[0], true
}

// HelperCostRule defines material, completion bar, success rate, and golden(bạc) cost for strengthen/star-up.
type HelperCostRule struct {
	MatItemID   uint32
	MatCount    int32
	PerFailGain int32
	MaxCostTop  int32
	BaseRate    int64 // out of 10,000,000
	GoldenCost  int32
}

// HelperMatRule defines helper material metadata from helper.json["mats"].
type HelperMatRule struct {
	Kind int
	Gain int64
	Tier int
}

// HelperTplLimits defines max level/rank/up_level for a helper template from helper.json["tpl"].
type HelperTplLimits struct {
	LvMax   uint8
	RankMax uint8
	UpMax   uint8
}

// HelperDismantleRule defines extra AI shard drops for special pets when dismantled.
type HelperDismantleRule struct {
	ItemID uint32
	MinQty int32
	MaxQty int32
}

var helperAIShardRegex = regexp.MustCompile(`(?i)(\d+)(?:~(\d+))?\s+Mảnh AI [Ll]oại H(\d+)`)

// LoadHelperJSON loads special pet dismantle AI shard drops from helper.json's desc/text tables.
func (c *ItemCatalog) LoadHelperJSON(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var data struct {
		Text []string                      `json:"text"`
		Desc map[string]int                `json:"desc"`
		Cost map[string]map[string][]int64 `json:"cost"`
		Mats map[string][]int64            `json:"mats"`
		Tpl  map[string][]int64            `json:"tpl"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	if c.HelperDismantle == nil {
		c.HelperDismantle = make(map[uint32]HelperDismantleRule)
	}
	if c.HelperCosts == nil {
		c.HelperCosts = make(map[int]map[int]HelperCostRule)
	}
	if c.HelperMats == nil {
		c.HelperMats = make(map[uint32]HelperMatRule)
	}
	if c.HelperLimits == nil {
		c.HelperLimits = make(map[uint32]HelperTplLimits)
	}
	for kindStr, byLv := range data.Cost {
		kind, err := strconv.Atoi(kindStr)
		if err != nil {
			continue
		}
		if c.HelperCosts[kind] == nil {
			c.HelperCosts[kind] = make(map[int]HelperCostRule)
		}
		for lvStr, row := range byLv {
			lv, err := strconv.Atoi(lvStr)
			if err != nil || len(row) < 6 {
				continue
			}
			c.HelperCosts[kind][lv] = HelperCostRule{
				MatItemID:   uint32(row[0]),
				MatCount:    int32(row[1]),
				PerFailGain: int32(row[2]),
				MaxCostTop:  int32(row[3]),
				BaseRate:    row[4],
				GoldenCost:  int32(row[5]),
			}
		}
	}
	for itemStr, row := range data.Mats {
		id, err := strconv.ParseUint(itemStr, 10, 32)
		if err != nil || len(row) < 3 {
			continue
		}
		c.HelperMats[uint32(id)] = HelperMatRule{
			Kind: int(row[0]),
			Gain: row[1],
			Tier: int(row[2]),
		}
	}
	for tplStr, row := range data.Tpl {
		id, err := strconv.ParseUint(tplStr, 10, 32)
		if err != nil || len(row) < 5 {
			continue
		}
		c.HelperLimits[uint32(id)] = HelperTplLimits{
			LvMax:   uint8(row[2]),
			RankMax: uint8(row[3]),
			UpMax:   uint8(row[4]),
		}
	}
	loaded := 0
	for petIDStr, textIdx := range data.Desc {
		if textIdx < 0 || textIdx >= len(data.Text) {
			continue
		}
		m := helperAIShardRegex.FindStringSubmatch(data.Text[textIdx])
		if len(m) != 4 {
			continue
		}
		petID, err := strconv.ParseUint(petIDStr, 10, 32)
		if err != nil || petID == 0 {
			continue
		}
		minQ, err := strconv.ParseInt(m[1], 10, 32)
		if err != nil || minQ <= 0 {
			continue
		}
		maxQ := minQ
		if m[2] != "" {
			if parsedMax, err := strconv.ParseInt(m[2], 10, 32); err == nil && parsedMax >= minQ {
				maxQ = parsedMax
			}
		}
		hTier, err := strconv.ParseUint(m[3], 10, 32)
		if err != nil || hTier == 0 {
			continue
		}
		c.HelperDismantle[uint32(petID)] = HelperDismantleRule{
			ItemID: 4030000 + uint32(hTier),
			MinQty: int32(minQ),
			MaxQty: int32(maxQ),
		}
		loaded++
	}
	log.Printf("[catalog] Loaded %d special pet AI shard dismantle rules from %s", loaded, path)
	return nil
}

// catalogJSON is the top-level structure of normal_shop_catalog.json.
type catalogJSON struct {
	Boxes   map[string]json.RawMessage `json:"boxes"`
	Rewards map[string]json.RawMessage `json:"rewards"`
}

// NewItemCatalog creates an empty catalog (all item/gift data loaded from JSON config files).
func NewItemCatalog() *ItemCatalog {
	return &ItemCatalog{
		Boxes:           make(map[uint32]*BoxDef),
		Rewards:         make(map[string]*RewardDef),
		Presents:        make(map[uint32][]PresentEntry),
		ItemContainers:  make(map[uint32]uint8),
		ItemTypes:       make(map[uint32]int),
		ItemReuse:       make(map[uint32]uint32),
		ItemStackMax:    make(map[uint32]int32),
		TankCardsByTank: make(map[uint32]uint32),
		HelperDismantle: make(map[uint32]HelperDismantleRule),
		HelperCosts:     make(map[int]map[int]HelperCostRule),
		HelperMats:      make(map[uint32]HelperMatRule),
		HelperLimits:    make(map[uint32]HelperTplLimits),
		FairWheels:      make(map[uint32][]WheelSlot),
		SignIn: SignInCatalog{
			Marks: make(map[uint32][]GrantedReward),
		},
		ConvertRecipes: make(map[uint32]*ConvertRecipe),
	}
}

// LoadCatalog loads box definitions from normal_shop_catalog.json.
func (ic *ItemCatalog) LoadCatalog(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read catalog: %w", err)
	}

	var cat catalogJSON
	if err := json.Unmarshal(data, &cat); err != nil {
		return fmt.Errorf("parse catalog: %w", err)
	}

	// Parse boxes
	for _, raw := range cat.Boxes {
		var box BoxDef
		if err := json.Unmarshal(raw, &box); err != nil {
			log.Printf("[catalog] skip bad box: %v", err)
			continue
		}
		ic.Boxes[box.ItemID] = &box
	}

	// Ensure Rương tank ngẫu nhiên (8000111) is openable even if omitted from normal_shop_catalog.json
	if _, ok := ic.Boxes[8000111]; !ok {
		ic.Boxes[8000111] = &BoxDef{
			ItemID:      8000111,
			Name:        "Rương tank ngẫu nhiên",
			Mode:        "random",
			MainPercent: 100,
			MainRewards: []BoxReward{
				{Kind: "tank", ID: float64(10000078), Quantity: 1}, // Mikasa 1 Sao
				{Kind: "tank", ID: float64(10000066), Quantity: 1}, // Edwina Knight 1 Sao
				{Kind: "tank", ID: float64(10000073), Quantity: 1}, // Baymax 1 Sao
				{Kind: "tank", ID: float64(10000034), Quantity: 1}, // Hulk 1 Sao
			},
			NativeType: 27,
			Container:  2,
		}
	}

	// Parse rewards
	for key, raw := range cat.Rewards {
		var rew RewardDef
		if err := json.Unmarshal(raw, &rew); err != nil {
			log.Printf("[catalog] skip bad reward %s: %v", key, err)
			continue
		}
		ic.Rewards[key] = &rew
	}

	log.Printf("[catalog] loaded %d boxes, %d reward defs", len(ic.Boxes), len(ic.Rewards))
	return nil
}

// LoadBagJSON loads "presents" (725+ item gift definitions) and "items" container types
// from the Godot client asset file (godot/a/l/bag.json).
func (ic *ItemCatalog) LoadBagJSON(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read bag.json: %w", err)
	}

	var raw struct {
		Presents map[string][][]int64         `json:"presents"`
		Items    map[string][]json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse bag.json: %w", err)
	}

	for idStr, entries := range raw.Presents {
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil {
			continue
		}
		var list []PresentEntry
		for _, e := range entries {
			if len(e) < 3 {
				continue
			}
			list = append(list, PresentEntry{
				GiveType: int(e[0]),
				ReuseA:   uint32(e[1]),
				Count:    int32(e[2]),
			})
		}
		if len(list) > 0 {
			ic.Presents[uint32(id)] = list
		}
	}

	// row[4] = item type (46=tank card, 20=gift, 27=drop...), row[5] = container type, row[9] = reuse ID
	for idStr, row := range raw.Items {
		if len(row) <= 5 {
			continue
		}
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil {
			continue
		}
		tid := uint32(id)
		var itemType int
		if err := json.Unmarshal(row[4], &itemType); err == nil {
			ic.ItemTypes[tid] = itemType
		}
		var cont int
		if err := json.Unmarshal(row[5], &cont); err == nil && cont > 0 {
			ic.ItemContainers[tid] = uint8(cont)
		}
		if len(row) > 6 {
			var sm int32
			if err := json.Unmarshal(row[6], &sm); err == nil && sm > 0 {
				ic.ItemStackMax[tid] = sm
			}
		}
		if len(row) > 9 {
			var reuse uint32
			if err := json.Unmarshal(row[9], &reuse); err == nil && reuse > 0 {
				ic.ItemReuse[tid] = reuse
				if itemType == 46 {
					// Prefer base permanent tank card (2000xxx) over 5-star/timed variants
					cur, exists := ic.TankCardsByTank[reuse]
					if !exists || (tid >= 2000000 && tid < 2001000 && (cur < 2000000 || cur >= 2001000)) {
						ic.TankCardsByTank[reuse] = tid
					}
				}
			}
		}
	}

	// Register Rương Tank Ngẫu Nhiên (8000111) if not already in Boxes
	if _, ok := ic.Boxes[8000111]; !ok {
		ic.Boxes[8000111] = &BoxDef{
			ItemID:      8000111,
			Name:        "Rương tank ngẫu nhiên",
			Mode:        "random",
			MainPercent: 100,
			MainRewards: []BoxReward{
				{Kind: "tank", ID: 10000078, Quantity: 1}, // Mikasa
				{Kind: "tank", ID: 10000066, Quantity: 1}, // Edwina Knight / Kỵ Sĩ Canh Gác
				{Kind: "tank", ID: 10000073, Quantity: 1}, // Baymax
				{Kind: "tank", ID: 10000034, Quantity: 1}, // Hulk
			},
			NativeType: 27,
			Container:  2,
		}
	}

	// Auto-register any type=69 tank eggs from bag.json not already configured in Boxes/Presents
	for tid, itemType := range ic.ItemTypes {
		if itemType != 69 {
			continue
		}
		if _, ok := ic.Boxes[tid]; ok {
			continue
		}
		if _, ok := ic.Presents[tid]; ok {
			continue
		}
		reuse := ic.ItemReuse[tid]
		var tankID uint32
		if reuse >= 16020000 && reuse < 16030000 {
			cardID := 2000000 + (reuse - 16020000)
			tankID = ic.ItemReuse[cardID]
		}
		if tankID < 10000000 {
			continue
		}
		ic.Boxes[tid] = &BoxDef{
			ItemID:          tid,
			Mode:            "random",
			MainPercent:     10,
			MaterialPercent: 90,
			MainRewards:     []BoxReward{{Kind: "tank", ID: tankID, Quantity: 1}},
			MaterialRewards: []BoxReward{
				{Kind: "item", ID: 3000148, Quantity: 1},
				{Kind: "item", ID: 3000147, Quantity: 1},
				{Kind: "item", ID: 3000052, Quantity: 5},
				{Kind: "item", ID: 3000001, Quantity: 10},
			},
			NativeType: 69,
			Container:  2,
		}
	}

	log.Printf("[catalog] loaded %d presents, %d item containers from bag.json", len(ic.Presents), len(ic.ItemContainers))
	return nil
}

// GetTankCardReward returns the TankID if templateID is a tank card (type 46) with valid reuse TankID.
func (ic *ItemCatalog) GetTankCardReward(templateID uint32) (uint32, bool) {
	if ic.ItemTypes[templateID] == 46 {
		if tankID := ic.ItemReuse[templateID]; tankID > 0 {
			return tankID, true
		}
	}
	return 0, false
}

// parseEventRewards converts events.json reward tuples ([itemID, count] or [0, coinIdx, count])
// into []GrantedReward.
// In events.gd: COINS = ["Xu", "Xu Khóa", "Bạc"] → 0=cash, 1=gift (xu khóa), 2=silver (bạc).
func parseEventRewards(tuples [][]int64) []GrantedReward {
	var out []GrantedReward
	for _, r := range tuples {
		if len(r) < 2 {
			continue
		}
		if r[0] == 0 && len(r) >= 3 {
			currName := "cash"
			switch r[1] {
			case 0:
				currName = "cash"
			case 1:
				currName = "gift"
			case 2:
				currName = "silver"
			}
			out = append(out, GrantedReward{
				Kind:     "currency",
				CurrName: currName,
				Quantity: int32(r[2]),
			})
		} else if r[0] > 0 {
			out = append(out, GrantedReward{
				Kind:     "item",
				ID:       uint32(r[0]),
				Quantity: int32(r[1]),
			})
		}
	}
	return out
}

// LoadEventsJSON loads daily/milestone/VIP sign-in rewards from godot/a/l/events.json.
func (ic *ItemCatalog) LoadEventsJSON(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read events.json: %w", err)
	}

	var raw struct {
		Week    [][][]int64         `json:"week"`
		Marks   [][]json.RawMessage `json:"marks"`
		VipGift [][][]int64         `json:"vip_gift"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse events.json: %w", err)
	}

	for i := 0; i < len(raw.Week) && i < 7; i++ {
		ic.SignIn.Week[i] = parseEventRewards(raw.Week[i])
	}

	for _, m := range raw.Marks {
		if len(m) < 2 {
			continue
		}
		var days uint32
		var tuples [][]int64
		if err := json.Unmarshal(m[0], &days); err != nil {
			continue
		}
		if err := json.Unmarshal(m[1], &tuples); err != nil {
			continue
		}
		ic.SignIn.Marks[days] = parseEventRewards(tuples)
	}

	ic.SignIn.VipGift = make([][]GrantedReward, len(raw.VipGift))
	for i, vg := range raw.VipGift {
		ic.SignIn.VipGift[i] = parseEventRewards(vg)
	}

	log.Printf("[catalog] loaded sign-in rewards from events.json (marks=%d, vip_levels=%d)", len(ic.SignIn.Marks), len(ic.SignIn.VipGift))
	return nil
}

// IsPresent returns true if templateID is defined in bag.json "presents".
func (ic *ItemCatalog) IsPresent(templateID uint32) bool {
	_, ok := ic.Presents[templateID]
	return ok
}

// OpenPresent expands a bag.json present template into GrantedReward entries (multiplied by count).
func (ic *ItemCatalog) OpenPresent(templateID uint32, count int32) ([]GrantedReward, error) {
	entries, ok := ic.Presents[templateID]
	if !ok {
		return nil, fmt.Errorf("unknown present template %d", templateID)
	}
	if count <= 0 {
		count = 1
	}

	var granted []GrantedReward
	for _, e := range entries {
		switch e.GiveType {
		case 1: // item / pet / skin
			granted = append(granted, GrantedReward{
				Kind:     "item",
				ID:       e.ReuseA,
				Quantity: e.Count * count,
			})
		case 2: // currency: 1=cash (xu), 2=silver (bạc), 3=gift (xu khóa)
			currName := "silver"
			switch e.ReuseA {
			case 1:
				currName = "cash"
			case 2:
				currName = "silver"
			case 3:
				currName = "gift"
			}
			granted = append(granted, GrantedReward{
				Kind:     "currency",
				CurrName: currName,
				Quantity: e.Count * count,
			})
		case 3: // tank
			granted = append(granted, GrantedReward{
				Kind:     "tank",
				ID:       e.ReuseA,
				Quantity: 1,
			})
		}
	}
	return granted, nil
}

// GetSignInDailyRewards returns the daily sign-in rewards for a weekday (0=Sunday..6=Saturday).
func (ic *ItemCatalog) GetSignInDailyRewards(weekday int) []GrantedReward {
	if weekday < 0 || weekday >= 7 {
		return nil
	}
	return ic.SignIn.Week[weekday]
}

// GetSignInMarkRewards returns the milestone sign-in rewards for days (5, 12, 21).
func (ic *ItemCatalog) GetSignInMarkRewards(days uint32) []GrantedReward {
	return ic.SignIn.Marks[days]
}

// GetSignInVipRewards returns the VIP daily sign-in rewards for vipLevel (1-based).
func (ic *ItemCatalog) GetSignInVipRewards(vipLevel uint8) []GrantedReward {
	idx := int(vipLevel) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(ic.SignIn.VipGift) {
		return nil
	}
	return ic.SignIn.VipGift[idx]
}

// IsBox returns true if templateID is a known box (gift/egg).
func (ic *ItemCatalog) IsBox(templateID uint32) bool {
	_, ok := ic.Boxes[templateID]
	return ok
}

// containerCapacity returns max slot count per container (matches Python mail_rewards.CAPACITIES).
func containerCapacity(contType uint8) int {
	switch contType {
	case 2:
		return 45
	case 3, 5:
		return 135
	case 4, 10:
		return 100
	case 6:
		return 512
	case 7, 9:
		return 80
	default:
		return 100
	}
}

func rewardIDUint32(v interface{}) uint32 {
	switch id := v.(type) {
	case float64:
		return uint32(id)
	case int:
		return uint32(id)
	case uint32:
		return id
	}
	return 0
}

// ValidateCanOpenBox checks Python shop_boxes.plans invariants BEFORE consuming/rolling:
//  1. Rejects if character already owns a permanent unique main prize (reject_owned_unique_main).
//  2. Rejects if any possible reward's target bag container has no space (bag_full).
func (ic *ItemCatalog) ValidateCanOpenBox(s *Store, charID uint32, templateID uint32) error {
	box, ok := ic.Boxes[templateID]
	if !ok {
		return fmt.Errorf("unknown box template %d", templateID)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	c := s.characters[charID]
	if c == nil {
		return fmt.Errorf("character %d not found", charID)
	}

	// 1. Check duplicate unique main prize (only when box explicitly enforces reject_owned_unique_main)
	// Note: tanks are NOT rejected here because GrantBoxRewards converts duplicate tanks into Tank Cards.
	if box.DuplicatePolicy == "reject_owned_unique_main" {
		for _, r := range box.MainRewards {
			id := rewardIDUint32(r.ID)
			if id == 0 {
				continue
			}
			switch r.Kind {
			case "item":
				isUnique := false
				if rew, ok := ic.Rewards[fmt.Sprintf("item:%d", id)]; ok && rew.Unique {
					isUnique = true
				}
				cont := ic.GetRewardContainerType(id)
				if cont == 4 || cont == 6 || cont == 7 || cont == 9 {
					isUnique = true
				}
				if isUnique {
					for _, it := range c.Items {
						if it.TemplateID == id && it.Count > 0 && it.LifeTime == 0 {
							return fmt.Errorf("already_owned: item %d", id)
						}
					}
				}
			}
		}
	}

	// 2. Check target bag container capacity across all possible branches
	var allPossible []BoxReward
	allPossible = append(allPossible, box.FixedRewards...)
	allPossible = append(allPossible, box.MainRewards...)
	allPossible = append(allPossible, box.MaterialRewards...)

	for _, r := range allPossible {
		if r.Kind != "item" {
			continue
		}
		id := rewardIDUint32(r.ID)
		if id == 0 {
			continue
		}
		cont := ic.GetRewardContainerType(id)

		// Check if stackable onto an existing slot
		canStack := false
		usedSlots := 0
		for _, it := range c.Items {
			if it.ContType == cont {
				usedSlots++
				if it.TemplateID == id {
					canStack = true
				}
			}
		}
		if !canStack && usedSlots >= containerCapacity(cont) {
			return fmt.Errorf("bag_full: container %d (%d/%d)", cont, usedSlots, containerCapacity(cont))
		}
	}

	return nil
}

// OpenBox opens a gift box and returns the granted rewards.
// Uses crypto/rand for fair randomness (matching Python's secrets.randbelow).
func (ic *ItemCatalog) OpenBox(templateID uint32) ([]GrantedReward, error) {
	box, ok := ic.Boxes[templateID]
	if !ok {
		return nil, fmt.Errorf("unknown box template %d", templateID)
	}

	var rewards []BoxReward

	switch box.Mode {
	case "fixed":
		rewards = box.FixedRewards

	case "random":
		// 10% chance for main reward, 90% for material
		n, err := rand.Int(rand.Reader, big.NewInt(100))
		if err != nil {
			return nil, fmt.Errorf("random error: %w", err)
		}
		if n.Int64() < int64(box.MainPercent) {
			// Main prize — pick one random main reward
			if len(box.MainRewards) == 1 {
				rewards = box.MainRewards
			} else if len(box.MainRewards) > 1 {
				idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(box.MainRewards))))
				rewards = []BoxReward{box.MainRewards[idx.Int64()]}
			}
		} else {
			// Material prize — pick one random material reward (matches Python shop_boxes.select)
			if len(box.MaterialRewards) == 1 {
				rewards = box.MaterialRewards
			} else if len(box.MaterialRewards) > 1 {
				idx, _ := rand.Int(rand.Reader, big.NewInt(int64(len(box.MaterialRewards))))
				rewards = []BoxReward{box.MaterialRewards[idx.Int64()]}
			}
		}

	default:
		return nil, fmt.Errorf("unknown box mode %q for %d", box.Mode, templateID)
	}

	// Convert BoxReward → GrantedReward
	var granted []GrantedReward
	for _, r := range rewards {
		gr := GrantedReward{
			Kind:     r.Kind,
			Quantity: r.Quantity,
		}
		switch r.Kind {
		case "item", "tank":
			switch id := r.ID.(type) {
			case float64:
				gr.ID = uint32(id)
			case int:
				gr.ID = uint32(id)
			}
		case "currency":
			if name, ok := r.ID.(string); ok {
				gr.CurrName = name
			}
		}
		granted = append(granted, gr)
	}

	return granted, nil
}

// GetRewardContainerType returns the container type for a reward item template ID.
// Checks bag.json "items" row[5], then normal_shop_catalog.json rewards, then heuristics.
func (ic *ItemCatalog) GetRewardContainerType(templateID uint32) uint8 {
	if cont, ok := ic.ItemContainers[templateID]; ok && cont > 0 {
		return cont
	}
	key := fmt.Sprintf("item:%d", templateID)
	if rew, ok := ic.Rewards[key]; ok && rew.Container > 0 {
		return uint8(rew.Container)
	}
	// Default containers by ID range heuristics
	if templateID >= 2900000 && templateID < 3000000 {
		return 6 // skins (ngoại trang / skin tank)
	}
	if templateID >= 2000000 && templateID < 2900000 {
		return 2 // props / items
	}
	if templateID >= 3000000 && templateID < 4000000 {
		return 3 // materials
	}
	if templateID >= 4400000 && templateID < 4500000 {
		return 5 // helpers (trợ thủ)
	}
	if templateID >= 5600000 && templateID < 5700000 {
		return 10 // crystals (tinh thể)
	}
	return 3 // default: materials
}

// ============================================================================
// Store methods for granting box rewards
// ============================================================================

// GetTankCardItemID returns the base tank card item ID for an already-owned tankID.
func (ic *ItemCatalog) GetTankCardItemID(tankID uint32) (uint32, bool) {
	if ic == nil {
		return 0, false
	}
	id, ok := ic.TankCardsByTank[tankID]
	return id, ok
}

// GrantBoxRewards processes granted rewards: adds items/tanks/currency to character and persists to DB.
// Returns the list of items actually added (for 1102 notifications).
func (s *Store) GrantBoxRewards(charID uint32, rewards []GrantedReward, catalog *ItemCatalog) []PlayerItem {
	items, _ := s.GrantBoxRewardsEx(charID, rewards, catalog)
	return items
}

// GrantBoxRewardsEx processes granted rewards and returns both added items (1102) and newly added tanks (1150).
func (s *Store) GrantBoxRewardsEx(charID uint32, rewards []GrantedReward, catalog *ItemCatalog) ([]PlayerItem, []PlayerTank) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, nil
	}

	var addedItems []PlayerItem
	var addedTanks []PlayerTank
	currChanged := false

	for _, r := range rewards {
		switch r.Kind {
		case "currency":
			currChanged = true
			switch r.CurrName {
			case "cash":
				c.Cash += r.Quantity
			case "gift":
				c.Golden += r.Quantity // xu khóa
			case "silver", "golden":
				c.Silver += r.Quantity // bạc ("golden" in Python normal_shop_catalog.json = Bạc)
			}

		case "item":
			contType := catalog.GetRewardContainerType(r.ID)
			maxStack := int32(9999)
			if catalog != nil {
				if sm, ok := catalog.ItemStackMax[r.ID]; ok && sm > 0 {
					maxStack = sm
				}
			}
			if contType == 5 {
				// Pets: keep 1 per unique pet in Helper bag (cont=5), stack duplicate Pet icons in VP bag (cont=2) so players can use them later.
				qty := r.Quantity
				if qty <= 0 {
					qty = 1
				}
				alreadyOwns := false
				for _, existing := range c.Items {
					if existing.ContType == 5 && existing.TemplateID == r.ID {
						alreadyOwns = true
						break
					}
				}
				dupCount := qty
				if !alreadyOwns {
					if item := s.addItemSingleSlotLocked(c, 5, r.ID, 1); item != nil {
						addedItems = append(addedItems, *item)
					}
					dupCount--
				}
				if dupCount > 0 {
					if iconStack := s.addItemLocked(c, 2, r.ID, dupCount); iconStack != nil {
						addedItems = append(addedItems, *iconStack)
					}
				}
			} else if maxStack <= 1 {
				qty := r.Quantity
				if qty <= 0 {
					qty = 1
				}
				if qty > 50 {
					qty = 50 // avoid 9999 individual DB inserts/slots in one batch
				}
				for i := int32(0); i < qty; i++ {
					if item := s.addItemSingleSlotLocked(c, contType, r.ID, 1); item != nil {
						addedItems = append(addedItems, *item)
					}
				}
			} else {
				if item := s.addItemLocked(c, contType, r.ID, r.Quantity); item != nil {
					addedItems = append(addedItems, *item)
				}
			}

		case "tank":
			qty := r.Quantity
			if qty <= 0 {
				qty = 1
			}
			dupCount := int32(0)
			for q := int32(0); q < qty; q++ {
				if newTank := s.addTankLocked(c, r.ID); newTank != nil {
					addedTanks = append(addedTanks, *newTank)
				} else {
					dupCount++
				}
			}
			if dupCount > 0 && catalog != nil {
				// Already owns tank → grant stacked Tank Card items into bag (contType 2)
				if cardID, ok := catalog.GetTankCardItemID(r.ID); ok {
					if item := s.addItemLocked(c, 2, cardID, dupCount); item != nil {
						addedItems = append(addedItems, *item)
					}
				}
			}
		}
	}

	if currChanged && s.db != nil {
		_, _ = s.db.Exec(`UPDATE characters SET cash = $1, golden = $2, silver = $3, updated_at = NOW() WHERE char_id = $4`,
			c.Cash, c.Golden, c.Silver, charID)
	}

	return addedItems, addedTanks
}

// AddPetsToHelperBag directly grants count Pet instances into Helper bag (contType=5).
func (s *Store) AddPetsToHelperBag(charID uint32, templateID uint32, count int32) []PlayerItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil || count <= 0 {
		return nil
	}
	var added []PlayerItem
	for i := int32(0); i < count; i++ {
		if it := s.addItemSingleSlotLocked(c, 5, templateID, 1); it != nil {
			added = append(added, *it)
		}
	}
	return added
}

// addItemSingleSlotLocked always creates a new slot (used for pets / tank cards / stack=1 items).
func (s *Store) addItemSingleSlotLocked(c *Character, contType uint8, templateID uint32, count int32) *PlayerItem {
	var maxSlot int16 = -1
	for _, it := range c.Items {
		if it.ContType == contType && it.SlotNo > maxSlot {
			maxSlot = it.SlotNo
		}
	}
	newItem := PlayerItem{
		ItemUuid:   generateUUID(),
		ContType:   contType,
		SlotNo:     maxSlot + 1,
		TemplateID: templateID,
		Count:      count,
		CreateTime: uint32(time.Now().Unix()),
	}
	c.Items = append(c.Items, newItem)
	if s.db != nil {
		_, _ = s.db.Exec(`
			INSERT INTO character_items (item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level, exp, rank, ext_flag, life_time, create_time)
			VALUES ($1, $2, $3, $4, $5, $6, 0, 0, 0, 0, 0, 0, $7)`,
			newItem.ItemUuid, c.CharID, newItem.ContType, newItem.SlotNo, newItem.TemplateID, newItem.Count, newItem.CreateTime)
	}
	return &newItem
}

// addItemLocked adds an item to character inventory (must hold s.mu).
func (s *Store) addItemLocked(c *Character, contType uint8, templateID uint32, count int32) *PlayerItem {
	// Check if stackable: find existing item with same template
	for i := range c.Items {
		if c.Items[i].ContType == contType && c.Items[i].TemplateID == templateID {
			c.Items[i].Count += count
			if s.db != nil {
				_, _ = s.db.Exec(`UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2`,
					c.Items[i].Count, c.Items[i].ItemUuid)
			}
			return &c.Items[i]
		}
	}

	return s.addItemSingleSlotLocked(c, contType, templateID, count)
}

// addTankLocked adds a tank to character (must hold s.mu). Returns nil if already owned.
func (s *Store) addTankLocked(c *Character, tankTemplateID uint32) *PlayerTank {
	// Check if already owned
	for _, t := range c.Tanks {
		if t.TankID == tankTemplateID {
			return nil
		}
	}

	newTank := PlayerTank{
		TankUuid:  generateUUID(),
		TankID:    tankTemplateID,
		TankLevel: 1,
		ContType:  0,
		OwnTime:   uint32(time.Now().Unix()),
	}
	c.Tanks = append(c.Tanks, newTank)
	if s.db != nil {
		_, _ = s.db.Exec(`
			INSERT INTO character_tanks (
				tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
				ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
				proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
			) VALUES ($1, $2, $3, $4, 0, 0, 0, 0, 0, 0, 0, 0, $5, 0, 0, 0, '', NOW(), NOW())`,
			newTank.TankUuid, c.CharID, newTank.TankID, newTank.TankLevel, newTank.ContType)
	}
	return &newTank
}

// RemoveItem removes count units of an item at a specific slot. Returns the item UUID for notifications.
func (s *Store) RemoveItem(charID uint32, contType uint8, slotNo int16, count int32) (removedUUID string, remainingCount int32) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return "", 0
	}

	for i := range c.Items {
		if c.Items[i].ContType == contType && c.Items[i].SlotNo == slotNo {
			removedUUID = c.Items[i].ItemUuid
			c.Items[i].Count -= count
			if c.Items[i].Count <= 0 {
				c.Items = append(c.Items[:i], c.Items[i+1:]...)
				if s.db != nil {
					_, _ = s.db.Exec(`DELETE FROM character_items WHERE item_uuid = $1`, removedUUID)
				}
				return removedUUID, 0
			}
			if s.db != nil {
				_, _ = s.db.Exec(`UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2`,
					c.Items[i].Count, removedUUID)
			}
			return removedUUID, c.Items[i].Count
		}
	}
	return "", 0
}

// generateUUID is defined in store.go — reuse it via the same package.
