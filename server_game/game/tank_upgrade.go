package game

import (
	"encoding/xml"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// ItemCost represents one material requirement for tank upgrade or strengthen.
type ItemCost struct {
	ItemID uint32
	Count  int32
}

// TankUpEntry holds per-level stats, external skin, level-up awards, and upgrade costs from TankUpTemplate_table.xml.
type TankUpEntry struct {
	TankID     uint32
	Level      uint8
	ExternalID uint32
	AwardType  uint32
	AwardParam uint32
	Stats      TankBaseStats
	Costs      []ItemCost
}

// TankStrengthenEntry holds one strengthen step from TankStrengthenTemplate_table.xml.
type TankStrengthenEntry struct {
	TankID      uint32
	TankLevel   uint8
	Step        uint8
	HpValue     int32
	AttackValue int32
	Costs       []ItemCost
}

var (
	upgradeMu       sync.RWMutex
	tankUpTable     = make(map[uint32]map[uint8]*TankUpEntry)
	tankStthTable   = make(map[uint32]map[uint8]map[uint8]*TankStrengthenEntry)
	tankStthMaxStep = make(map[uint32]map[uint8]uint8)
)

// LoadTankUpgradeXML loads TankUpTemplate_table.xml and TankStrengthenTemplate_table.xml from staticDir/xml.
func LoadTankUpgradeXML(staticDir string) {
	if staticDir == "" {
		return
	}
	upPath := filepath.Join(staticDir, "xml", "TankUpTemplate_table.xml")
	stPath := filepath.Join(staticDir, "xml", "TankStrengthenTemplate_table.xml")

	newUp := parseTankUpXML(upPath)
	newSt, newMax := parseTankStrengthenXML(stPath)

	upgradeMu.Lock()
	if len(newUp) > 0 {
		tankUpTable = newUp
	}
	if len(newSt) > 0 {
		tankStthTable = newSt
		tankStthMaxStep = newMax
	}
	upgradeMu.Unlock()

	log.Printf("[tank_upgrade] Loaded %d tanks from TankUpTemplate, %d tanks from TankStrengthenTemplate", len(newUp), len(newSt))
}

// AllTankUpIDs returns all tank IDs loaded from TankUpTemplate_table.xml.
func AllTankUpIDs() []uint32 {
	upgradeMu.RLock()
	defer upgradeMu.RUnlock()
	ids := make([]uint32, 0, len(tankUpTable))
	for id := range tankUpTable {
		ids = append(ids, id)
	}
	return ids
}

func parseTankUpXML(path string) map[uint32]map[uint8]*TankUpEntry {
	out := make(map[uint32]map[uint8]*TankUpEntry)
	rows, err := readXMLRecordMaps(path)
	if err != nil {
		log.Printf("[tank_upgrade] ⚠️ Could not load %s: %v", path, err)
		return out
	}
	for _, m := range rows {
		tid := parseU32(m["nTankId"])
		lvl := uint8(parseU32(m["nLevel"]))
		if tid == 0 || lvl == 0 {
			continue
		}
		entry := &TankUpEntry{
			TankID:     tid,
			Level:      lvl,
			ExternalID: parseU32(m["nExternal"]),
			AwardType:  parseU32(m["nAwardType1"]),
			AwardParam: parseU32(m["nAwardParam1"]),
			Stats: TankBaseStats{
				HP:         parseI32(m["iHp"]),
				Armor:      parseI32(m["iArmor"]),
				Attack:     parseI32(m["iAttack"]),
				Pierce:     parseI32(m["iCentesis"]),
				EnergyDef:  parseI32(m["iEgArmor"]),
				EnergyAtk:  parseI32(m["iEgAtk"]),
				EnergyPen:  parseI32(m["iEgCtsis"]),
				FireRateMS: parseI32(m["iFireInterv"]),
				MoveSpeed:  parseI32(m["iSpeed"]),
				MP:         parseI32(m["iMp"]),
				Range:      parseI32(m["nFireRange"]),
			},
		}
		if entry.Stats.MP <= 0 {
			entry.Stats.MP = 100
		}
		if tid == 10000042 {
			// Sync reworked Songoku normal-attack range (436px in garage.json & a/i/index.json) over legacy XML 336px.
			entry.Stats.Range = 436
		}
		for i := 1; i <= 4; i++ {
			idKey := "nItemId" + strconv.Itoa(i)
			cntKey := "iItemCount" + strconv.Itoa(i)
			iid := parseU32(m[idKey])
			cnt := parseI32(m[cntKey])
			if iid > 0 && cnt > 0 {
				entry.Costs = append(entry.Costs, ItemCost{ItemID: iid, Count: cnt})
			}
		}
		if out[tid] == nil {
			out[tid] = make(map[uint8]*TankUpEntry)
		}
		out[tid][lvl] = entry
	}
	return out
}

func parseTankStrengthenXML(path string) (map[uint32]map[uint8]map[uint8]*TankStrengthenEntry, map[uint32]map[uint8]uint8) {
	out := make(map[uint32]map[uint8]map[uint8]*TankStrengthenEntry)
	maxSteps := make(map[uint32]map[uint8]uint8)
	rows, err := readXMLRecordMaps(path)
	if err != nil {
		log.Printf("[tank_upgrade] ⚠️ Could not load %s: %v", path, err)
		return out, maxSteps
	}
	for _, m := range rows {
		tid := parseU32(m["nTankId"])
		tlvl := uint8(parseU32(m["nTankLevel"]))
		step := uint8(parseU32(m["nLevel"]))
		if tid == 0 || tlvl == 0 || step == 0 {
			continue
		}
		entry := &TankStrengthenEntry{
			TankID:      tid,
			TankLevel:   tlvl,
			Step:        step,
			HpValue:     parseI32(m["nHpValue"]),
			AttackValue: parseI32(m["nAttackValue"]),
		}
		for i := 1; i <= 3; i++ {
			idKey := "nItemId" + strconv.Itoa(i)
			cntKey := "iItemCount" + strconv.Itoa(i)
			iid := parseU32(m[idKey])
			cnt := parseI32(m[cntKey])
			if iid > 0 && cnt > 0 {
				entry.Costs = append(entry.Costs, ItemCost{ItemID: iid, Count: cnt})
			}
		}
		if out[tid] == nil {
			out[tid] = make(map[uint8]map[uint8]*TankStrengthenEntry)
			maxSteps[tid] = make(map[uint8]uint8)
		}
		if out[tid][tlvl] == nil {
			out[tid][tlvl] = make(map[uint8]*TankStrengthenEntry)
		}
		out[tid][tlvl][step] = entry
		if step > maxSteps[tid][tlvl] {
			maxSteps[tid][tlvl] = step
		}
	}
	return out, maxSteps
}

// readXMLRecordMaps reads BangBang <LocalDatas><LocalData><g_...><record>...</record></g_...></LocalData></LocalDatas> XMLs.
func readXMLRecordMaps(path string) ([]map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	var records []map[string]string
	var cur map[string]string
	var curTag string
	var depth int
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth == 4 {
				cur = make(map[string]string)
			} else if depth == 5 && cur != nil {
				curTag = t.Name.Local
			}
		case xml.CharData:
			if depth == 5 && cur != nil && curTag != "" {
				cur[curTag] += strings.TrimSpace(string(t))
			}
		case xml.EndElement:
			if depth == 4 && cur != nil {
				records = append(records, cur)
				cur = nil
			} else if depth == 5 {
				curTag = ""
			}
			depth--
		}
	}
	return records, nil
}

func parseU32(s string) uint32 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 32)
	return uint32(v)
}

func parseI32(s string) int32 {
	v, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
	return int32(v)
}

// GetTankUpEntry returns the TankUpTemplate entry for (tankID, level).
func GetTankUpEntry(tankID uint32, level uint8) *TankUpEntry {
	upgradeMu.RLock()
	defer upgradeMu.RUnlock()
	if m := tankUpTable[tankID]; m != nil {
		return m[level]
	}
	return nil
}

// GetStrengthenStep returns the TankStrengthenTemplate entry for (tankID, tankLevel, step).
func GetStrengthenStep(tankID uint32, tankLevel, step uint8) *TankStrengthenEntry {
	upgradeMu.RLock()
	defer upgradeMu.RUnlock()
	if m := tankStthTable[tankID]; m != nil {
		if lm := m[tankLevel]; lm != nil {
			return lm[step]
		}
	}
	return nil
}

// GetStrengthenStepCount returns the number of strengthen steps at (tankID, tankLevel).
func GetStrengthenStepCount(tankID uint32, tankLevel uint8) uint8 {
	upgradeMu.RLock()
	defer upgradeMu.RUnlock()
	if m := tankStthMaxStep[tankID]; m != nil {
		return m[tankLevel]
	}
	return 0
}

// GetTankUpgradedStats returns combat stats for (tankID, tankLevel, stthLevel).
func GetTankUpgradedStats(tankID uint32, tankLevel, stthLevel uint8) *TankBaseStats {
	up := GetTankUpEntry(tankID, tankLevel)
	var base TankBaseStats
	if up != nil {
		base = up.Stats
	} else if b := GetTankBaseStats(tankID); b != nil {
		base = *b
	} else {
		return nil
	}
	if stthLevel > 0 {
		if st := GetStrengthenStep(tankID, tankLevel, stthLevel); st != nil {
			base.HP += st.HpValue
			if base.EnergyAtk > base.Attack {
				base.EnergyAtk += st.AttackValue
			} else {
				base.Attack += st.AttackValue
			}
		}
	}
	return &base
}
