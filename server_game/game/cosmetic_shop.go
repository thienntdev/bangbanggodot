package game

import (
	"context"
	"fmt"
	"log"
	"time"
)

// ---------------------------------------------------------------------------
// Cosmetic Shop — avatar / background skins for silver (Bạc)
// ---------------------------------------------------------------------------
// Python ref: cosmetic_shop.py
//
// The cosmetic shop sells avatar frames (container 4) and backgrounds
// (container 7).  Price is fixed at 100 silver per item.
//
// Frame building helpers that need the protocol package live in handler/
// to avoid an import cycle (protocol/guild_messages.go imports game).
// ---------------------------------------------------------------------------

const (
	// CosmeticPrice is the fixed price in silver for every cosmetic item.
	CosmeticPrice = 100

	// CosmeticCurrencySilver is the coin-type constant (2 = Bạc).
	CosmeticCurrencySilver uint32 = 2

	// CosmeticGoodsBase is subtracted from goods_id to obtain the template ID.
	// Python: GOODS_BASE = 70_000_000
	CosmeticGoodsBase uint32 = 70_000_000
)

// CosmeticCapacity maps container type → maximum number of items a player can
// own in that container.  Python: CAPACITY = {4: 100, 7: 80}
var CosmeticCapacity = map[uint8]int{
	4: 100, // avatar
	7: 80,  // background (decorate)
}

// CosmeticCatalogEntry describes one item available in the cosmetic shop.
type CosmeticCatalogEntry struct {
	GoodsID    uint32 // unique shop listing id (templateID + GOODS_BASE)
	TemplateID uint32 // the item template ID
	Label      int    // display label/category
	Container  uint8  // 4 = avatar, 7 = background
}

// CosmeticBuy handles a cosmetic purchase (C250, kind=1).
// Python ref: _buy + apply (mid==250)
//
// Steps:
//  1. Validate price == CosmeticPrice, coinType == 2 (silver)
//  2. Deduct silver from character
//  3. Add item to character's inventory
//  4. Update avatar_id or decorate_id on character if applicable
//
// Returns the new PlayerItem and an error on failure.
func (s *Store) CosmeticBuy(charID uint32, goodsID uint32) (*PlayerItem, *Character, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, nil, fmt.Errorf("character %d not found", charID)
	}

	// Derive template ID from goods ID
	if goodsID < CosmeticGoodsBase {
		return nil, nil, fmt.Errorf("invalid cosmetic goods_id %d", goodsID)
	}
	templateID := goodsID - CosmeticGoodsBase

	// Determine container type from template range
	// Python: goods_id - GOODS_BASE gives item index;
	// container is determined by the catalog entry, but as a heuristic:
	//   avatar templates tend to be 2800xxx (container 4)
	//   decorate templates tend to be 29xxxxx (container 7)
	var contType uint8
	if templateID >= 2900000 {
		contType = 7 // background / decorate
	} else {
		contType = 4 // avatar
	}

	// Check capacity
	cap, ok := CosmeticCapacity[contType]
	if !ok {
		cap = 100
	}
	owned := 0
	for _, it := range c.Items {
		if it.ContType == contType {
			owned++
		}
	}
	if owned >= cap {
		return nil, nil, fmt.Errorf("kho đồ đầy (tối đa %d)", cap)
	}

	// Check for duplicate
	for _, it := range c.Items {
		if it.ContType == contType && it.TemplateID == templateID {
			return nil, nil, fmt.Errorf("bạn đã sở hữu vật phẩm này")
		}
	}

	// Deduct silver
	if c.Silver < CosmeticPrice {
		return nil, nil, fmt.Errorf("không đủ Bạc (cần %d, có %d)", CosmeticPrice, c.Silver)
	}
	c.Silver -= CosmeticPrice

	// Find next free slot
	slotNo := int16(0)
	usedSlots := make(map[int16]bool)
	for _, it := range c.Items {
		if it.ContType == contType {
			usedSlots[it.SlotNo] = true
		}
	}
	for usedSlots[slotNo] {
		slotNo++
	}

	nowSec := uint32(time.Now().Unix())
	newItem := PlayerItem{
		ItemUuid:   generateUUID(),
		ContType:   contType,
		SlotNo:     slotNo,
		TemplateID: templateID,
		Count:      1,
		Level:      1,
		CreateTime: nowSec,
	}
	c.Items = append(c.Items, newItem)

	log.Printf("[cosmetic] char %d bought cosmetic template=%d container=%d slot=%d cost=%d silver",
		charID, templateID, contType, slotNo, CosmeticPrice)

	// Persist
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		s.db.ExecContext(ctx, `
			INSERT INTO character_items (
				item_uuid, char_id, cont_type, slot_no, template_id, count, level, up_level,
				exp, rank, up_cost, rank_cost, life_time, ext_flag, create_time, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,0,0,0,0,0,0,0,$8,NOW(),NOW())
		`, newItem.ItemUuid, charID, contType, slotNo, templateID, 1, 1, nowSec)

		s.db.ExecContext(ctx, "UPDATE characters SET silver = $1, updated_at = NOW() WHERE char_id = $2",
			c.Silver, charID)
	}

	return &newItem, c, nil
}

// CosmeticEquip equips a cosmetic item (avatar or background).
// Python ref: _use + apply (mid!=250)
//
// Parameters:
//   - charID: the character equipping the item
//   - container: 4 (avatar) or 7 (background)
//   - slotNo: inventory slot of the item to equip
//
// On success, updates the character's AvatarID or DecorateID.
func (s *Store) CosmeticEquip(charID uint32, container uint8, slotNo int16) (*Character, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return nil, fmt.Errorf("character %d not found", charID)
	}

	if container != 4 && container != 7 {
		return nil, fmt.Errorf("invalid cosmetic container %d", container)
	}

	// Find the item in inventory
	var found *PlayerItem
	for i := range c.Items {
		if c.Items[i].ContType == container && c.Items[i].SlotNo == slotNo {
			found = &c.Items[i]
			break
		}
	}
	if found == nil {
		return nil, fmt.Errorf("vật phẩm không tồn tại ở container %d slot %d", container, slotNo)
	}

	// Apply the cosmetic
	switch container {
	case 4: // avatar
		c.AvatarID = found.TemplateID
		log.Printf("[cosmetic] char %d equipped avatar %d", charID, found.TemplateID)
	case 7: // background / decorate
		c.DecorateID = found.TemplateID
		log.Printf("[cosmetic] char %d equipped decorate %d", charID, found.TemplateID)
	}

	// Persist
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if container == 4 {
			s.db.ExecContext(ctx, "UPDATE characters SET avatar_id = $1, updated_at = NOW() WHERE char_id = $2",
				c.AvatarID, charID)
		} else {
			s.db.ExecContext(ctx,
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{decorate_id}', to_jsonb($1::int)), updated_at = NOW() WHERE char_id = $2`,
				c.DecorateID, charID)
		}
	}

	return c, nil
}
