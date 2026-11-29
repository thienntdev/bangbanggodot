package game

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strconv"
)

// ---------------------------------------------------------------------------
// Quest Template Catalog — loaded from quest.json (static data, same source
// the Godot client uses via HTTP).
//
// Array indices from client quest.gd:
//   [0] Q_TYPE       — quest type (1=daily, 3=main, 4=side, ...)
//   [1] Q_NAME       — name
//   [2] Q_DESC       — description
//   [3] Q_CHECK      — check description (goal text)
//   [4] Q_COUNT      — required count for completion
//   [5] Q_FIZZ       — activity points reward
//   [6] Q_EXP        — exp reward
//   [7] Q_GOLD       — silver (bạc) reward
//   [8] Q_GIFT       — golden (xu khóa) reward
//   [9] Q_THEW       — stamina cost
//  [10] Q_ITEMS      — [[itemID, count], ...] item rewards
//  [11] Q_LINK       — shortcut link type
//  [12] Q_CHECK_TYPE — check condition type (1=win, 5=participate, 27=open UI, ...)
//  [13] Q_CHECK_ID   — check target (room type, map ID, UI ID, ...)
//  [14] Q_HEFT       — sort priority (higher=first)
//  [15] Q_SHOW       — show flag (0 or 1)
//  [16] Q_CHOICES    — multi-reward choices
// ---------------------------------------------------------------------------

// QuestRewardItem is a single item reward.
type QuestRewardItem struct {
	ItemID uint32
	Count  uint32
}

// QuestTemplate holds one quest's static definition from quest.json.
type QuestTemplate struct {
	QuestID   uint32
	Type      int // 1=daily, 3=main, 4=side, 11=activity, ...
	Name      string
	Desc      string
	CheckDesc string
	Count     int // required progress count
	Fizz      int // activity points reward
	Exp       int // exp reward
	Gold      int // silver/bạc reward
	Gift      int // golden/xu khóa reward
	Thew      int // stamina
	Items     []QuestRewardItem
	Link      int // shortcut link type
	CheckType int // check condition type
	CheckID   int // check target
	Heft      int // sort priority
	Show      int // show flag
}

// QuestCatalog holds all quest templates indexed by ID and type.
type QuestCatalog struct {
	Templates map[uint32]*QuestTemplate
	ByType    map[int][]*QuestTemplate // type -> sorted templates
}

// NewQuestCatalog creates an empty catalog.
func NewQuestCatalog() *QuestCatalog {
	return &QuestCatalog{
		Templates: make(map[uint32]*QuestTemplate),
		ByType:    make(map[int][]*QuestTemplate),
	}
}

// LoadJSON loads quest templates from quest.json.
// Format: {"quests": {"1001": [type, name, desc, check, count, fizz, exp, gold, gift, thew, items, link, checkType, checkID, heft, show, choices], ...}}
func (c *QuestCatalog) LoadJSON(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read quest.json: %w", err)
	}

	var file struct {
		Quests map[string][]interface{} `json:"quests"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("parse quest.json: %w", err)
	}

	for idStr, row := range file.Quests {
		if len(row) < 16 {
			continue
		}
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil {
			continue
		}

		t := &QuestTemplate{
			QuestID:   uint32(id),
			Type:      jsonInt(row[0]),
			Name:      jsonStr(row[1]),
			Desc:      jsonStr(row[2]),
			CheckDesc: jsonStr(row[3]),
			Count:     jsonInt(row[4]),
			Fizz:      jsonInt(row[5]),
			Exp:       jsonInt(row[6]),
			Gold:      jsonInt(row[7]),
			Gift:      jsonInt(row[8]),
			Thew:      jsonInt(row[9]),
			Link:      jsonInt(row[11]),
			CheckType: jsonInt(row[12]),
			CheckID:   jsonInt(row[13]),
			Heft:      jsonInt(row[14]),
			Show:      jsonInt(row[15]),
		}

		// Parse items array: [[itemID, count], ...]
		if items, ok := row[10].([]interface{}); ok {
			for _, item := range items {
				if pair, ok := item.([]interface{}); ok && len(pair) >= 2 {
					t.Items = append(t.Items, QuestRewardItem{
						ItemID: uint32(jsonInt(pair[0])),
						Count:  uint32(jsonInt(pair[1])),
					})
				}
			}
		}

		c.Templates[t.QuestID] = t
		c.ByType[t.Type] = append(c.ByType[t.Type], t)
	}

	log.Printf("[quest-catalog] loaded %d quest templates (%d types)", len(c.Templates), len(c.ByType))
	for typ, list := range c.ByType {
		log.Printf("[quest-catalog]   type %d: %d quests", typ, len(list))
	}
	return nil
}

// GetTemplate returns a quest template by ID, or nil.
func (c *QuestCatalog) GetTemplate(questID uint32) *QuestTemplate {
	return c.Templates[questID]
}

// GetDailyQuests returns all type=1 (daily) quest templates.
func (c *QuestCatalog) GetDailyQuests() []*QuestTemplate {
	return c.ByType[1]
}

// GetInitialQuests returns quests suitable for a new player at the given level.
// Includes: type 3 (main) with show=1, type 8 (tutorial guide).
func (c *QuestCatalog) GetInitialQuests(level uint8) []*QuestTemplate {
	var result []*QuestTemplate

	// Tutorial/guide quests (type 8)
	for _, t := range c.ByType[8] {
		result = append(result, t)
	}

	// Main story quests (type 3) — give the first batch
	for _, t := range c.ByType[3] {
		if t.Heft >= 900 { // early-game quests have high heft
			result = append(result, t)
		}
	}

	return result
}

// jsonInt converts a JSON value to int (handles float64 from json.Unmarshal).
func jsonInt(v interface{}) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

// jsonStr converts a JSON value to string.
func jsonStr(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
