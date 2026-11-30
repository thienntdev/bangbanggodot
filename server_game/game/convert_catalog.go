package game

import (
	"context"
	"encoding/xml"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

// ConvertMaterial represents one required ingredient in a convert recipe.
type ConvertMaterial struct {
	ItemID uint32
	Count  int32
}

// ConvertRecipe represents one <entry> from ItemConvertTemplate_table.xml.
type ConvertRecipe struct {
	ID           uint32
	Type         int
	Materials    []ConvertMaterial
	CoinType     uint32 // 0=none, 1=Xu(Cash), 2=Bạc(Silver), 3=Xu Khóa(Golden)
	Price        int32
	NewItemID    uint32
	NewItemCount int32
	TankID       uint32
	ConvertMax   int32
	BeginAt      int64 // unix seconds, 0 = unbounded
	EndAt        int64 // unix seconds, 0 = unbounded
}

// ConvertRequest represents one requested conversion item + count from C→S 155.
type ConvertRequest struct {
	ConvertID uint32
	Count     int32
}

// ConvertAwardItem represents one granted item in a conversion result.
type ConvertAwardItem struct {
	ItemID uint32
	Count  int32
}

// ConvertResult contains everything changed by Store.ConvertItems for building notifications.
type ConvertResult struct {
	Items             []ConvertAwardItem
	Tanks             []PlayerTank
	ChangedContainers map[uint8]bool
	Cash              int32
	Golden            int32
	Silver            int32
}

type convertXMLRoot struct {
	Entries []convertXMLEntry `xml:"LocalData>g_ItemConvertTemplate>entry"`
}

type convertXMLEntry struct {
	ID           uint32 `xml:"nId"`
	Type         int    `xml:"nType"`
	ItemID1      uint32 `xml:"nItemId1"`
	Count1       int32  `xml:"iCount1"`
	ItemID2      uint32 `xml:"nItemId2"`
	Count2       int32  `xml:"iCount2"`
	ItemID3      uint32 `xml:"nItemId3"`
	Count3       int32  `xml:"iCount3"`
	ItemID4      uint32 `xml:"nItemId4"`
	Count4       int32  `xml:"iCount4"`
	ItemID5      uint32 `xml:"nItemId5"`
	Count5       int32  `xml:"iCount5"`
	CoinType     uint32 `xml:"nCoinType"`
	Price        int32  `xml:"iPrice"`
	NewItemID    uint32 `xml:"nNewItemId"`
	NewItemCount int32  `xml:"nNewItemCount"`
	TankID       uint32 `xml:"nTankId"`
	ConvertMax   int32  `xml:"nConvertMax"`
	Begin        string `xml:"szBegin"`
	End          string `xml:"szEnd"`
}

func parseConvertTimestamp(raw string) int64 {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0" {
		return 0
	}
	vnLoc := time.FixedZone("VN", 7*3600)
	if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, vnLoc); err == nil {
		return t.Unix()
	}
	return 0
}

// LoadConvertXML loads exchange/convert recipes from ItemConvertTemplate_table.xml.
func (ic *ItemCatalog) LoadConvertXML(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read convert xml: %w", err)
	}
	var root convertXMLRoot
	if err := xml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("parse convert xml: %w", err)
	}
	if ic.ConvertRecipes == nil {
		ic.ConvertRecipes = make(map[uint32]*ConvertRecipe, len(root.Entries))
	}
	for _, e := range root.Entries {
		if e.ID == 0 || e.NewItemID == 0 {
			continue
		}
		outCount := e.NewItemCount
		if outCount <= 0 {
			outCount = 1
		}
		pairs := []struct {
			id    uint32
			count int32
		}{
			{e.ItemID1, e.Count1},
			{e.ItemID2, e.Count2},
			{e.ItemID3, e.Count3},
			{e.ItemID4, e.Count4},
			{e.ItemID5, e.Count5},
		}
		var mats []ConvertMaterial
		for _, p := range pairs {
			if p.id > 0 && p.count > 0 {
				mats = append(mats, ConvertMaterial{ItemID: p.id, Count: p.count})
			}
		}
		ic.ConvertRecipes[e.ID] = &ConvertRecipe{
			ID:           e.ID,
			Type:         e.Type,
			Materials:    mats,
			CoinType:     e.CoinType,
			Price:        e.Price,
			NewItemID:    e.NewItemID,
			NewItemCount: outCount,
			TankID:       e.TankID,
			ConvertMax:   e.ConvertMax,
			BeginAt:      parseConvertTimestamp(e.Begin),
			EndAt:        parseConvertTimestamp(e.End),
		}
	}
	log.Printf("[catalog] loaded %d convert recipes from %s", len(ic.ConvertRecipes), path)
	return nil
}

func isTankTemplateID(id uint32) bool {
	return id >= 10000000 && id < 10010000
}

func isSkinTemplateID(id uint32, recipeType int) bool {
	return recipeType == 6 || (id >= 2900000 && id < 3000000)
}

// ConvertItems validates and executes one or more ItemConvertTemplate recipes atomically.
// Currency rule: CoinType 1 (Xu) or 3 (Xu Khóa) deducts Xu Khóa (Golden) first, then Xu (Cash);
// CoinType 2 deducts Bạc (Silver).
func (s *Store) ConvertItems(charID uint32, requests []ConvertRequest, catalog *ItemCatalog) (*ConvertResult, error) {
	if len(requests) == 0 {
		return nil, fmt.Errorf("không có vật phẩm để đổi")
	}
	if catalog == nil || len(catalog.ConvertRecipes) == 0 {
		return nil, fmt.Errorf("chưa tải dữ liệu công thức đổi")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, fmt.Errorf("không tìm thấy nhân vật")
	}

	nowUnix := time.Now().Unix()
	needMats := make(map[uint32]int32)
	var needBoundOrCash int32 // CoinType 1 or 3: Xu Khóa + Xu
	var needSilver int32      // CoinType 2: Bạc
	resolved := make([]struct {
		recipe *ConvertRecipe
		count  int32
	}, 0, len(requests))

	for _, req := range requests {
		if req.Count < 1 || req.Count > 9999 {
			return nil, fmt.Errorf("số lượng đổi không hợp lệ")
		}
		recipe, ok := catalog.ConvertRecipes[req.ConvertID]
		if !ok {
			return nil, fmt.Errorf("công thức đổi #%d chưa được mở", req.ConvertID)
		}
		if recipe.BeginAt > 0 && nowUnix < recipe.BeginAt {
			return nil, fmt.Errorf("chưa đến thời gian đổi")
		}
		if recipe.EndAt > 0 && nowUnix > recipe.EndAt {
			return nil, fmt.Errorf("đã hết hạn đổi")
		}
		if recipe.ConvertMax > 0 && req.Count > recipe.ConvertMax {
			return nil, fmt.Errorf("vượt quá giới hạn số lần đổi (%d)", recipe.ConvertMax)
		}

		// Duplicate ownership checks for unique tanks & skins
		if isTankTemplateID(recipe.NewItemID) {
			if req.Count > 1 {
				return nil, fmt.Errorf("chỉ có thể đổi 1 xe tank")
			}
			for _, t := range c.Tanks {
				if t.TankID == recipe.NewItemID {
					return nil, fmt.Errorf("bạn đã sở hữu xe tank này")
				}
			}
		} else if catalog != nil {
			// Tank card items (type 46) → resolve to tank ID via reuse field
			if tankID, ok := catalog.GetTankCardReward(recipe.NewItemID); ok {
				if req.Count > 1 {
					return nil, fmt.Errorf("chỉ có thể đổi 1 xe tank")
				}
				for _, t := range c.Tanks {
					if t.TankID == tankID {
						return nil, fmt.Errorf("bạn đã sở hữu xe tank này")
					}
				}
			}
		}
		if isSkinTemplateID(recipe.NewItemID, recipe.Type) {
			if req.Count > 1 {
				return nil, fmt.Errorf("chỉ có thể đổi 1 skin")
			}
			for _, it := range c.Items {
				if it.TemplateID == recipe.NewItemID && it.Count > 0 {
					return nil, fmt.Errorf("bạn đã sở hữu skin này")
				}
			}
		}

		for _, mat := range recipe.Materials {
			needMats[mat.ItemID] += mat.Count * req.Count
		}
		if recipe.Price > 0 {
			cost := recipe.Price * req.Count
			switch recipe.CoinType {
			case 1, 3:
				needBoundOrCash += cost
			case 2:
				needSilver += cost
			}
		}
		resolved = append(resolved, struct {
			recipe *ConvertRecipe
			count  int32
		}{recipe: recipe, count: req.Count})
	}

	// Verify material counts across inventory
	haveMats := make(map[uint32]int32, len(needMats))
	for _, it := range c.Items {
		if _, needed := needMats[it.TemplateID]; needed && it.Count > 0 {
			haveMats[it.TemplateID] += it.Count
		}
	}
	for itemID, need := range needMats {
		if haveMats[itemID] < need {
			return nil, fmt.Errorf("thiếu nguyên liệu (%d: cần %d, có %d)", itemID, need, haveMats[itemID])
		}
	}

	// Verify currency balances (Xu Khóa + Xu combined for CoinType 1/3, Silver for CoinType 2)
	if c.Golden+c.Cash < needBoundOrCash {
		return nil, fmt.Errorf("không đủ Xu/Xu Khóa (cần %d)", needBoundOrCash)
	}
	if c.Silver < needSilver {
		return nil, fmt.Errorf("không đủ Bạc (cần %d)", needSilver)
	}

	// --- All checks passed: apply deductions and grants ---
	changedContainers := make(map[uint8]bool)

	// 1. Deduct materials
	for itemID, rem := range needMats {
		for i := 0; i < len(c.Items) && rem > 0; {
			if c.Items[i].TemplateID != itemID || c.Items[i].Count <= 0 {
				i++
				continue
			}
			changedContainers[c.Items[i].ContType] = true
			take := rem
			if take > c.Items[i].Count {
				take = c.Items[i].Count
			}
			c.Items[i].Count -= take
			rem -= take
			if c.Items[i].Count <= 0 {
				uuid := c.Items[i].ItemUuid
				c.Items = append(c.Items[:i], c.Items[i+1:]...)
				if s.db != nil {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					_, _ = s.db.ExecContext(ctx, "DELETE FROM character_items WHERE item_uuid = $1", uuid)
					cancel()
				}
			} else {
				if s.db != nil {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					_, _ = s.db.ExecContext(ctx, "UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2", c.Items[i].Count, c.Items[i].ItemUuid)
					cancel()
				}
				i++
			}
		}
	}

	// 2. Deduct currency (Xu Khóa first, then Xu)
	if needBoundOrCash > 0 {
		fromGolden := needBoundOrCash
		if fromGolden > c.Golden {
			fromGolden = c.Golden
		}
		fromCash := needBoundOrCash - fromGolden
		c.Golden -= fromGolden
		c.Cash -= fromCash
	}
	if needSilver > 0 {
		c.Silver -= needSilver
	}
	if (needBoundOrCash > 0 || needSilver > 0) && s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = s.db.ExecContext(ctx, `UPDATE characters SET data = jsonb_set(jsonb_set(jsonb_set(
			COALESCE(data, '{}'),
			'{cash}', to_jsonb($2::int)),
			'{golden}', to_jsonb($3::int)),
			'{silver}', to_jsonb($4::int))
			WHERE char_id = $1`, charID, c.Cash, c.Golden, c.Silver)
		cancel()
	}

	// 3. Grant converted outputs
	res := &ConvertResult{
		ChangedContainers: changedContainers,
		Cash:              c.Cash,
		Golden:            c.Golden,
		Silver:            c.Silver,
	}
	for _, r := range resolved {
		totalOut := r.recipe.NewItemCount * r.count

		// Determine if this output is a tank (direct tank ID or tank card → tank)
		grantTankID := uint32(0)
		if isTankTemplateID(r.recipe.NewItemID) {
			grantTankID = r.recipe.NewItemID
		} else if catalog != nil {
			if tid, ok := catalog.GetTankCardReward(r.recipe.NewItemID); ok {
				grantTankID = tid
			}
		}

		if grantTankID > 0 {
			beforeLen := len(c.Tanks)
			s.addTankLocked(c, grantTankID)
			if len(c.Tanks) > beforeLen {
				newTank := c.Tanks[len(c.Tanks)-1]
				res.Tanks = append(res.Tanks, newTank)
				if s.db != nil {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					_, _ = s.db.ExecContext(ctx, `
						INSERT INTO character_tanks (
							tank_uuid, char_id, tank_id, tank_level, tank_exp, stth_level, stth_count,
							ext_flag, external_id, halo_id, war_count, week_war_count, cont_type, exist_time,
							proficiency_val, battle_gains, tal_page_uuid, created_at, updated_at
						) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, NOW(), NOW())
					`, newTank.TankUuid, c.CharID, newTank.TankID, newTank.TankLevel, newTank.TankExp, newTank.StthLevel, newTank.StthCount,
						newTank.ExtFlag, newTank.ExternalID, newTank.HaloID, newTank.WarCount, newTank.WeekWarCount, newTank.ContType, newTank.ExistTime,
						newTank.ProficiencyVal, newTank.BattleGains, newTank.TalPageUuid)
					cancel()
				}
			}
			continue
		}

		var contType uint8
		if r.recipe.Type == 29 {
			contType = 10 // crystal container
		} else if isSkinTemplateID(r.recipe.NewItemID, r.recipe.Type) {
			contType = 6 // skin container
		} else {
			contType = catalog.GetRewardContainerType(r.recipe.NewItemID)
		}
		changedContainers[contType] = true
		beforeLen := len(c.Items)
		added := s.addItemLocked(c, contType, r.recipe.NewItemID, totalOut)
		if added != nil && s.db != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if len(c.Items) > beforeLen {
				_, _ = s.db.ExecContext(ctx, `
					INSERT INTO character_items (
						item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level,
						exp, rank, ext_flag, life_time, create_time, created_at, updated_at
					) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW(), NOW())
				`, added.ItemUuid, c.CharID, added.ContType, added.SlotNo, added.TemplateID, added.Count,
					added.Level, added.UpLevel, added.Exp, added.Rank, added.ExtFlag, added.LifeTime, added.CreateTime)
			} else {
				_, _ = s.db.ExecContext(ctx, "UPDATE character_items SET count = $1, updated_at = NOW() WHERE item_uuid = $2", added.Count, added.ItemUuid)
			}
			cancel()
		}
		res.Items = append(res.Items, ConvertAwardItem{ItemID: r.recipe.NewItemID, Count: totalOut})
	}

	return res, nil
}
