package game

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

// StatAttrMod represents one attribute modifier from crystal.json or rank.json.
// Mode: 1 = flat, 2 = percentage (e.g. 2.5 means +2.5%).
type StatAttrMod struct {
	AttrID int
	Mode   int
	Value  float64
}

type helperStatEntry struct {
	ATK         int32
	Armor       int32
	EnergyArmor int32
	HP          int32
}

type skinBonusRow struct {
	ActiveType int
	Kind       int
	AttrOrBuff int
	Value      float64
}

type skinGradePair struct {
	TemplateID uint32
	Quality    int
}

// BuildCatalog holds static attribute tables from crystal.json, rank.json, helper.json, and garagex.json.
type BuildCatalog struct {
	mu           sync.RWMutex
	crystalAttrs map[uint32][]StatAttrMod
	rankSteps    [][]StatAttrMod
	helperStats  map[uint32]helperStatEntry
	skinBonuses  map[uint32][]skinBonusRow
	skinGrades   map[uint32][]skinGradePair
}

var (
	globalBuildCatalog     *BuildCatalog
	globalBuildCatalogOnce sync.Once
)

// GetBuildCatalog returns the singleton BuildCatalog.
func GetBuildCatalog() *BuildCatalog {
	globalBuildCatalogOnce.Do(func() {
		globalBuildCatalog = &BuildCatalog{
			crystalAttrs: make(map[uint32][]StatAttrMod),
			helperStats:  make(map[uint32]helperStatEntry),
			skinBonuses:  make(map[uint32][]skinBonusRow),
			skinGrades:   make(map[uint32][]skinGradePair),
		}
	})
	return globalBuildCatalog
}

// LoadBuildCatalog loads crystal.json, rank.json, helper.json, and garagex.json from staticDir.
func LoadBuildCatalog(staticDir string) {
	if staticDir == "" {
		return
	}
	bc := GetBuildCatalog()
	base := filepath.Join(staticDir, "godot", "a", "l")
	bc.loadCrystalJSON(filepath.Join(base, "crystal.json"))
	bc.loadRankJSON(filepath.Join(base, "rank.json"))
	bc.loadHelperJSON(filepath.Join(base, "helper.json"))
	bc.loadGaragexJSON(filepath.Join(base, "garagex.json"))
	LoadObjectKindCatalog(staticDir)
}

func (bc *BuildCatalog) loadCrystalJSON(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw struct {
		Items map[string][]interface{} `json:"items"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	parsed := make(map[uint32][]StatAttrMod, len(raw.Items))
	for idStr, row := range raw.Items {
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil || len(row) < 7 {
			continue
		}
		mods := parseAttrModSlice(row[6])
		if len(mods) > 0 {
			parsed[uint32(id)] = mods
		}
	}
	bc.mu.Lock()
	bc.crystalAttrs = parsed
	bc.mu.Unlock()
	log.Printf("[build] Loaded %d crystal stat definitions from crystal.json", len(parsed))
}

func (bc *BuildCatalog) loadRankJSON(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw struct {
		Ranks [][]interface{} `json:"ranks"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	var steps [][]StatAttrMod
	for _, rankRow := range raw.Ranks {
		if len(rankRow) < 3 {
			continue
		}
		subNodes, ok := rankRow[2].([]interface{})
		if !ok {
			continue
		}
		for _, nodeAny := range subNodes {
			node, ok := nodeAny.([]interface{})
			if !ok || len(node) < 2 {
				continue
			}
			mods := parseAttrModSlice(node[1])
			steps = append(steps, mods)
		}
	}
	bc.mu.Lock()
	bc.rankSteps = steps
	bc.mu.Unlock()
	log.Printf("[build] Loaded %d military rank steps from rank.json", len(steps))
}

func (bc *BuildCatalog) loadHelperJSON(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw struct {
		Tpl map[string][]interface{} `json:"tpl"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	parsed := make(map[uint32]helperStatEntry, len(raw.Tpl))
	for idStr, row := range raw.Tpl {
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil || len(row) < 9 {
			continue
		}
		parsed[uint32(id)] = helperStatEntry{
			ATK:         int32(toFloat(row[5])),
			Armor:       int32(toFloat(row[6])),
			EnergyArmor: int32(toFloat(row[7])),
			HP:          int32(toFloat(row[8])),
		}
	}
	bc.mu.Lock()
	bc.helperStats = parsed
	bc.mu.Unlock()
	log.Printf("[build] Loaded %d booster templates from helper.json", len(parsed))
}

func (bc *BuildCatalog) loadGaragexJSON(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var raw struct {
		Skin  map[string][][]float64 `json:"skin"`
		Skins map[string][][]int     `json:"skins"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	parsedBonuses := make(map[uint32][]skinBonusRow, len(raw.Skin))
	for idStr, rows := range raw.Skin {
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil {
			continue
		}
		var list []skinBonusRow
		for _, r := range rows {
			if len(r) < 4 {
				continue
			}
			list = append(list, skinBonusRow{
				ActiveType: int(r[0]),
				Kind:       int(r[1]),
				AttrOrBuff: int(r[2]),
				Value:      r[3],
			})
		}
		if len(list) > 0 {
			parsedBonuses[uint32(id)] = list
		}
	}
	parsedGrades := make(map[uint32][]skinGradePair, len(raw.Skins))
	for idStr, rows := range raw.Skins {
		id, err := strconv.ParseUint(idStr, 10, 32)
		if err != nil {
			continue
		}
		var list []skinGradePair
		for _, r := range rows {
			if len(r) < 2 {
				continue
			}
			list = append(list, skinGradePair{
				TemplateID: uint32(r[0]),
				Quality:    r[1],
			})
		}
		if len(list) > 0 {
			parsedGrades[uint32(id)] = list
		}
	}
	bc.mu.Lock()
	bc.skinBonuses = parsedBonuses
	bc.skinGrades = parsedGrades
	bc.mu.Unlock()
	log.Printf("[build] Loaded %d tank skin bonus tables from garagex.json", len(parsedBonuses))
}

func parseAttrModSlice(v interface{}) []StatAttrMod {
	arr, ok := v.([]interface{})
	if !ok {
		return nil
	}
	var mods []StatAttrMod
	for _, itemAny := range arr {
		tup, ok := itemAny.([]interface{})
		if !ok || len(tup) < 3 {
			continue
		}
		mods = append(mods, StatAttrMod{
			AttrID: int(toFloat(tup[0])),
			Mode:   int(toFloat(tup[1])),
			Value:  toFloat(tup[2]),
		})
	}
	return mods
}

func toFloat(v interface{}) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return 0
}

// BattleBuildBonus holds aggregated pre-battle bonuses from Crystal, Military Rank, Booster, Guild Skill, and Skin.
type BattleBuildBonus struct {
	TankLevel         uint8
	StthLevel         uint8
	FlatHP            int32
	PctHP             float64
	FlatMP            int32
	FlatATK           int32
	PctATK            float64
	FlatEnergyATK     int32
	FlatArmor         int32
	PctArmor          float64
	FlatEnergyArmor   int32
	FlatPierce        int32
	FlatEnergyPierce  int32
	PctMoveSpeed      float64
	PctFireRate       float64
	PctCDR           float64
	GuildCDRPct      float64
	CritRateBonus    float64 // e.g. 0.05 = +5%
	BasicLifesteal    float64 // e.g. 0.05 = 5%
	SkillLifesteal    float64 // e.g. 0.05 = 5%
	HPRegenPer5S      int32
	ExternalID        uint32   // equipped skin ID
	ActiveGuildSkill  uint32   // slot 4 guild active skill ID
	BornBuffs         []uint32 // skin collection born buff IDs (e.g. 10200629)
}

func (b *BattleBuildBonus) applyMod(m StatAttrMod) {
	switch m.AttrID {
	case 1: // Attack
		if m.Mode == 2 {
			b.PctATK += m.Value / 100.0
		} else {
			b.FlatATK += int32(m.Value)
		}
	case 2: // Defense (both armor types)
		if m.Mode == 2 {
			b.PctArmor += m.Value / 100.0
		} else {
			b.FlatArmor += int32(m.Value)
			b.FlatEnergyArmor += int32(m.Value)
		}
	case 3: // Pierce (both types)
		b.FlatPierce += int32(m.Value)
		b.FlatEnergyPierce += int32(m.Value)
	case 4: // Physical ATK
		b.FlatATK += int32(m.Value)
	case 5: // Energy ATK
		b.FlatEnergyATK += int32(m.Value)
	case 6: // Physical Armor
		b.FlatArmor += int32(m.Value)
	case 7: // Energy Armor
		b.FlatEnergyArmor += int32(m.Value)
	case 8: // Physical Pierce
		b.FlatPierce += int32(m.Value)
	case 9: // Energy Pierce
		b.FlatEnergyPierce += int32(m.Value)
	case 10: // Attack speed / fire rate (%)
		b.PctFireRate += m.Value / 100.0
	case 11: // Move speed (%)
		b.PctMoveSpeed += m.Value / 100.0
	case 12: // Max HP
		if m.Mode == 2 {
			b.PctHP += m.Value / 100.0
		} else {
			b.FlatHP += int32(m.Value)
		}
	case 14, 16: // Global CDR / Tank CDR (%)
		b.PctCDR += m.Value / 100.0
	case 25: // Max MP
		b.FlatMP += int32(m.Value)
	case 26: // HP regen per 5s
		b.HPRegenPer5S += int32(m.Value)
	case 27: // Crit rate (%)
		b.CritRateBonus += m.Value / 100.0
	case 28: // Basic lifesteal (%)
		b.BasicLifesteal += m.Value / 100.0
	case 29: // Skill lifesteal (%)
		b.SkillLifesteal += m.Value / 100.0
	}
}

// ComputePlayerBuild aggregates Crystal, Military Rank, Pet/Booster (PvE), Guild Skills, Talent Page, and Tank Skin for battle start.
func ComputePlayerBuild(store *Store, crystalMgr *CrystalManager, talentMgr *TalentManager, charID, tankID uint32) BattleBuildBonus {
	return ComputePlayerBuildForMode(store, crystalMgr, talentMgr, charID, tankID, true)
}

// ComputePlayerBuildForMode aggregates build bonuses, applying Pet/Booster stats only in PvE rooms.
func ComputePlayerBuildForMode(store *Store, crystalMgr *CrystalManager, talentMgr *TalentManager, charID, tankID uint32, isPve bool) BattleBuildBonus {
	var out BattleBuildBonus
	if store == nil {
		return out
	}
	ch := store.GetCharacter(charID)
	if ch == nil {
		return out
	}
	bc := GetBuildCatalog()

	// 1. Tank Skin, Crystal Scheme & Talent Page selection
	var crystalSchemeID uint32 = 1
	var talentPageUUID string
	for _, t := range ch.Tanks {
		if t.TankID == tankID {
			out.TankLevel = t.TankLevel
			out.StthLevel = t.StthLevel
			out.ExternalID = t.ExternalID
			talentPageUUID = t.TalPageUuid
			if t.CrystalSchemeID > 0 {
				crystalSchemeID = uint32(t.CrystalSchemeID)
			}
			break
		}
	}

	// 1b. Tank Skin collection bonuses (garagex.json: active qualities in cont=6)
	ownedSkins := make(map[uint32]bool)
	for _, it := range ch.Items {
		if it.ContType == 6 && it.Count > 0 {
			ownedSkins[it.TemplateID] = true
		}
	}
	bc.mu.RLock()
	var gradeFlags [4]bool // index 0..3 => quality 2..5
	for _, tidKey := range []uint32{tankID, 0} {
		for _, pair := range bc.skinGrades[tidKey] {
			if ownedSkins[pair.TemplateID] && pair.Quality >= 2 && pair.Quality <= 5 {
				gradeFlags[pair.Quality-2] = true
			}
		}
	}
	gradeCount := 0
	for _, f := range gradeFlags {
		if f {
			gradeCount++
		}
	}
	isSkinTypeActive := func(kind int) bool {
		switch kind {
		case 1, 2, 3, 4:
			return gradeFlags[kind-1]
		case 11:
			return gradeCount >= 1
		case 12:
			return gradeCount >= 2
		case 13:
			return gradeCount >= 3 && gradeFlags[3]
		case 14:
			return gradeCount >= 4
		}
		return false
	}
	for _, row := range bc.skinBonuses[tankID] {
		if !isSkinTypeActive(row.ActiveType) {
			continue
		}
		if row.Kind == 2 && row.Value > 0 {
			buffID := uint32(row.Value)
			dup := false
			for _, existing := range out.BornBuffs {
				if existing == buffID {
					dup = true
					break
				}
			}
			if !dup {
				out.BornBuffs = append(out.BornBuffs, buffID)
			}
			continue
		}
		if row.Kind != 1 {
			continue
		}
		switch row.AttrOrBuff {
		case 1:
			out.PctATK += row.Value
		case 2:
			out.PctArmor += row.Value
		case 10:
			out.PctFireRate += row.Value
		case 11:
			out.PctMoveSpeed += row.Value
		case 12:
			out.PctHP += row.Value
		case 14, 16:
			out.PctCDR += row.Value
		}
	}
	bc.mu.RUnlock()

	// 2. Crystal Scheme bonuses
	if crystalMgr != nil {
		for _, sc := range crystalMgr.GetSchemes(charID) {
			if sc.SchemeID == crystalSchemeID {
				bc.mu.RLock()
				for _, itemID := range sc.Slots {
					if itemID == 0 {
						continue
					}
					for _, mod := range bc.crystalAttrs[itemID] {
						out.applyMod(mod)
					}
				}
				bc.mu.RUnlock()
				break
			}
		}
	}

	// 3. Military Rank bonuses (from military stars -> rank.json steps)
	stars := int(store.GetMilitaryStar(charID))
	bc.mu.RLock()
	limit := stars
	if limit > len(bc.rankSteps) {
		limit = len(bc.rankSteps)
	}
	for i := 0; i < limit; i++ {
		for _, mod := range bc.rankSteps[i] {
			out.applyMod(mod)
		}
	}

	// 4. Pet / Booster (PvE only; prefer equipped Pet UUID in cont=5; fallback to highest score)
	if isPve {
		equippedPetUUID := store.GetEquippedPet(charID)
		var bestBooster PlayerItem
		var bestScore int32 = -1
		for _, it := range ch.Items {
			if it.ContType == 5 {
				if equippedPetUUID != "" && it.ItemUuid == equippedPetUUID {
					bestBooster = it
					bestScore = 1
					break
				}
				sc := int32(it.Level)*100 + int32(it.Rank)*500 + int32(it.UpLevel)*50
				if sc > bestScore {
					bestScore = sc
					bestBooster = it
				}
			}
		}
		if bestScore >= 0 {
			if tpl, ok := bc.helperStats[bestBooster.TemplateID]; ok {
				lvlScale := 1.0 + float64(max(0, int(bestBooster.Level)-1))*0.05
				upScale := 1.0 + float64(bestBooster.UpLevel)*0.03
				rankScale := 1.0 + float64(bestBooster.Rank)*0.08
				petScale := lvlScale * upScale * rankScale
				petAtkBonus := int32(float64(tpl.ATK) * petScale)
				out.FlatATK += petAtkBonus
				out.FlatEnergyATK += petAtkBonus
				out.FlatArmor += int32(float64(tpl.Armor) * petScale)
				out.FlatEnergyArmor += int32(float64(tpl.EnergyArmor) * petScale)
				out.FlatHP += int32(float64(tpl.HP) * petScale)
			}
		}
	}
	bc.mu.RUnlock()

	// 5. Guild Skills (personal learned passive skills + slot 4 active skill)
	gm := GetGlobalGuildManager()
	gState := gm.GetCharSkillState(ch.CharUuid)
	out.ActiveGuildSkill = gState.Slots[4]
	for skillID, lv := range gState.Learned {
		if lv == 0 {
			continue
		}
		prefix := skillID / 100
		switch prefix {
		case 5001: // Max HP
			out.PctHP += 0.02 * float64(lv)
		case 5011: // Attack
			out.PctATK += 0.015 * float64(lv)
		case 5021: // Physical Armor
			out.PctArmor += 0.02 * float64(lv)
		case 5031: // Energy Armor
			out.FlatEnergyArmor += int32(15 * lv)
		case 5041: // Pierce
			out.FlatPierce += int32(10 * lv)
		case 5051: // Move Speed
			out.PctMoveSpeed += 0.01 * float64(lv)
		case 5061: // CDR
			out.PctCDR += 0.015 * float64(lv)
		}
	}

	// 6. Talent Page bonuses (equipped page or first page)
	if talentMgr != nil {
		td := talentMgr.GetTalentInfo(charID)
		if td != nil && len(td.Pages) > 0 {
			var page *TalentPage
			for i := range td.Pages {
				if talentPageUUID != "" && td.Pages[i].UUID == talentPageUUID {
					page = &td.Pages[i]
					break
				}
			}
			if page == nil {
				page = &td.Pages[0]
			}
			for _, node := range page.Tree {
				lv := float64(node.Level)
				if lv <= 0 {
					continue
				}
				switch node.TalentID {
				case 10101: // Nạp Đạn Nhanh: +2% fire rate/lv
					out.PctFireRate += 0.02 * lv
				case 10102: // Tăng Hoả Lực: +2% ATK/lv
					out.PctATK += 0.02 * lv
				case 10201: // Kiếm Hai Lưỡi: +5% ATK
					out.PctATK += 0.05
				case 10301: // Cường Hoá Pháo: +8 Physical ATK/lv
					out.FlatATK += int32(8 * lv)
				case 10302: // Đạn Xuyên Giáp: +8 Energy Pierce/lv
					out.FlatEnergyPierce += int32(8 * lv)
				case 20101: // Giáp Titan: +1% Armor/lv
					out.PctArmor += 0.01 * lv
				case 20201: // Kiên Cố: +2.5% MaxHP/lv
					out.PctHP += 0.025 * lv
				case 20301: // Phòng Vật Lý: +10 Armor/lv
					out.FlatArmor += int32(10 * lv)
				case 20302: // Phòng Năng Lượng: +10 Energy Armor/lv
					out.FlatEnergyArmor += int32(10 * lv)
				case 20502: // Hồi Phục: +10 HP5/lv
					out.HPRegenPer5S += int32(10 * lv)
				case 30101: // Động Cơ Siêu Cấp: +2% MoveSpeed/lv
					out.PctMoveSpeed += 0.02 * lv
				case 30201: // Thân Nhẹ Nhàng / Giảm Hồi Sinh: +2% MoveSpeed/lv & -3% Respawn/lv
					out.PctMoveSpeed += 0.02 * lv
				case 30301: // Đạn Tốc Độ / Sức Mạnh Đạn: +2% BulletSpeed/lv & +1% ATK/lv
					out.PctATK += 0.01 * lv
				case 30401: // Hồi Phục / Tiếp Tế: +1.5% HP/lv
					out.PctHP += 0.015 * lv
				case 30501: // Thiết Bị Tinh Vi: +2% CDR/lv
					out.PctCDR += 0.02 * lv
				case 30502: // Quân Sư Guild: +3% Guild CDR/lv
					out.GuildCDRPct += 0.03 * lv
				case 10401: // Công Kích Tầm Xa: +2% ATK/lv
					out.PctATK += 0.02 * lv
				case 10501: // Sát Thương Chí Mạng: +3% FireRate/ATK/lv
					out.PctATK += 0.015 * lv
					out.PctFireRate += 0.015 * lv
				case 20401: // Phản Đòn / Kháng Đòn: +2% Armor/lv
					out.PctArmor += 0.02 * lv
				case 20501: // Bất Tử / Sinh Lực Cực Đại: +2.5% HP/lv
					out.PctHP += 0.025 * lv
				}
			}
		}
	}

	// Clamp total CDR from build to 50% (matches Python combat_math.py)
	if out.PctCDR > 0.50 {
		out.PctCDR = 0.50
	}
	if out.GuildCDRPct > 0.50 {
		out.GuildCDRPct = 0.50
	}
	return out
}

// MaxMilitaryStar returns the maximum military star count (510 = Đại Nguyên Soái).
func MaxMilitaryStar() uint32 {
	return 510
}

// PickBotSkinExternalID picks a skin ExternalID for tankID from garagex.json
// with priority: SSS (5) -> SS (4) -> S (3) -> default (0).
func PickBotSkinExternalID(botID, tankID uint32) uint32 {
	bc := GetBuildCatalog()
	bc.mu.RLock()
	grades := bc.skinGrades[tankID]
	bc.mu.RUnlock()
	if len(grades) == 0 {
		return 0
	}
	for _, targetQuality := range []int{5, 4, 3} {
		var candidates []uint32
		for _, g := range grades {
			if g.Quality != targetQuality {
				continue
			}
			if ext := SkinExternalID(g.TemplateID); ext != 0 {
				candidates = append(candidates, ext)
			}
		}
		if len(candidates) > 0 {
			idx := int((uint64(botID)*2654435761 + uint64(tankID)) % uint64(len(candidates)))
			return candidates[idx]
		}
	}
	return 0
}

// ComputeBotBuild returns a full max-military-rank + skin build for an AI bot.
func ComputeBotBuild(tankID, extID uint32) BattleBuildBonus {
	var out BattleBuildBonus
	out.TankLevel = 6
	out.ExternalID = extID
	bc := GetBuildCatalog()
	bc.mu.RLock()
	for _, mods := range bc.rankSteps {
		for _, mod := range mods {
			out.applyMod(mod)
		}
	}
	if extID != 0 {
		for _, r := range bc.skinBonuses[tankID] {
			if r.Kind == 1 && (r.ActiveType == 1 || r.ActiveType == 2 || r.ActiveType == 3 || r.ActiveType == 4) {
				out.applyMod(StatAttrMod{AttrID: r.AttrOrBuff, Mode: 2, Value: r.Value})
			}
		}
	}
	bc.mu.RUnlock()
	return out
}
