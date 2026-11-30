package game

import (
	"encoding/json"
	"fmt"
	"time"
)

// Quest/Sign-in related store methods — AddCurrency, SwapItem, SellItem.

// charLevelNeedExp mirrors CharLevelTemplate_table.xml (levels 0..39; level 40 is max).
var charLevelNeedExp = [40]int32{
	150, 350, 550, 800, 1000, 1250, 1600, 2000, 2500, 3300,
	4500, 5800, 6800, 8300, 10000, 13000, 15000, 19000, 22000, 27000,
	42000, 50000, 60000, 73000, 87000, 156000, 191000, 227000, 270000, 330000,
	363000, 399300, 439200, 483200, 531500, 956700, 1148000, 1377600, 1653200, 1983800,
}

// AddCharExp adds character EXP, handles level-ups up to level 40, and persists to PostgreSQL.
func (s *Store) AddCharExp(charID uint32, addExp int32) (newLevel uint8, newExp int32, leveledUp bool) {
	if addExp <= 0 {
		return 0, 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return 0, 0, false
	}
	startLevel := c.Level
	if c.Level >= 40 {
		return c.Level, c.Exp, false
	}
	c.Exp += addExp
	for int(c.Level) < len(charLevelNeedExp) {
		need := charLevelNeedExp[c.Level]
		if c.Exp < need {
			break
		}
		c.Exp -= need
		c.Level++
	}
	if c.Level >= 40 {
		c.Level = 40
		c.Exp = 0
	}
	leveledUp = c.Level > startLevel

	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE characters SET level = $1, exp = $2, updated_at = NOW() WHERE char_id = $3`,
			c.Level, c.Exp, charID)
	}
	return c.Level, c.Exp, leveledUp
}

// AddCurrency adds currency to a character's wallet.
func (s *Store) AddCurrency(charID uint32, cash, golden, silver int32) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return
	}
	c.Cash += cash
	c.Golden += golden
	c.Silver += silver

	// Persist to DB if available
	if s.db != nil {
		_, _ = s.db.Exec(
			`UPDATE characters SET cash = $1, golden = $2, silver = $3, updated_at = NOW() WHERE char_id = $4`,
			c.Cash, c.Golden, c.Silver, charID,
		)
	}
}

// SwapItem swaps two item positions in a bag container.
func (s *Store) SwapItem(charID uint32, contType uint8, originSlot, destSlot int16) {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return
	}

	var originIdx, destIdx int = -1, -1
	for i := range c.Items {
		if c.Items[i].ContType == contType {
			if c.Items[i].SlotNo == originSlot {
				originIdx = i
			}
			if c.Items[i].SlotNo == destSlot {
				destIdx = i
			}
		}
	}

	if originIdx >= 0 && destIdx >= 0 {
		// Swap slots
		c.Items[originIdx].SlotNo, c.Items[destIdx].SlotNo = c.Items[destIdx].SlotNo, c.Items[originIdx].SlotNo
		if s.db != nil {
			_, _ = s.db.Exec(`UPDATE character_items SET slot_no = $1, updated_at = NOW() WHERE item_uuid = $2`,
				c.Items[originIdx].SlotNo, c.Items[originIdx].ItemUuid)
			_, _ = s.db.Exec(`UPDATE character_items SET slot_no = $1, updated_at = NOW() WHERE item_uuid = $2`,
				c.Items[destIdx].SlotNo, c.Items[destIdx].ItemUuid)
		}
	} else if originIdx >= 0 {
		// Move to empty slot
		c.Items[originIdx].SlotNo = destSlot
		if s.db != nil {
			_, _ = s.db.Exec(`UPDATE character_items SET slot_no = $1, updated_at = NOW() WHERE item_uuid = $2`,
				destSlot, c.Items[originIdx].ItemUuid)
		}
	}
}

// SellItem removes an item from inventory and returns a sell price.
func (s *Store) SellItem(charID uint32, contType uint8, slot int16) int32 {
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return 0
	}

	for i := range c.Items {
		if c.Items[i].ContType == contType && c.Items[i].SlotNo == slot {
			// Calculate sell price (simple: 10 xu per item)
			sellPrice := int32(10) * c.Items[i].Count
			uuid := c.Items[i].ItemUuid
			// Remove item
			c.Items = append(c.Items[:i], c.Items[i+1:]...)
			if s.db != nil {
				_, _ = s.db.Exec(`DELETE FROM character_items WHERE item_uuid = $1`, uuid)
			}
			return sellPrice
		}
	}
	return 0
}

// SetTankTalentPage sets the talent page UUID for a specific tank.
func (s *Store) SetTankTalentPage(charID uint32, tankUUID, pageUUID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	for i := range c.Tanks {
		if c.Tanks[i].TankUuid == tankUUID {
			c.Tanks[i].TalPageUuid = pageUUID
			if s.db != nil {
				_, _ = s.db.Exec(`UPDATE character_tanks SET tal_page_uuid = $1, updated_at = NOW() WHERE char_id = $2 AND tank_uuid = $3`,
					pageUUID, charID, tankUUID)
			}
			return
		}
	}
}

// SetTankCrystalScheme sets the crystal scheme ID for a specific tank.
func (s *Store) SetTankCrystalScheme(charID uint32, tankUUID string, schemeID uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	for i := range c.Tanks {
		if c.Tanks[i].TankUuid == tankUUID {
			c.Tanks[i].CrystalSchemeID = schemeID
			return
		}
	}
}

// GetTankByUUID returns a pointer to a tank by its UUID.
func (s *Store) GetTankByUUID(charID uint32, tankUUID string) *PlayerTank {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return nil
	}
	for i := range c.Tanks {
		if c.Tanks[i].TankUuid == tankUUID {
			return &c.Tanks[i]
		}
	}
	return nil
}

// FindItemBySlot returns a pointer to an item at a specific slot in a container.
func (s *Store) FindItemBySlot(charID uint32, contType uint8, slotNo int16) *PlayerItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return nil
	}
	for i := range c.Items {
		if c.Items[i].ContType == contType && c.Items[i].SlotNo == slotNo {
			return &c.Items[i]
		}
	}
	return nil
}

// SetAvatar sets the avatar template ID for a character.
func (s *Store) SetAvatar(charID uint32, templateID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	c.AvatarID = templateID
	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE characters SET avatar_id = $1, updated_at = NOW() WHERE char_id = $2`, templateID, charID)
	}
}

// SetDecorate sets the decorate (background) template ID for a character.
func (s *Store) SetDecorate(charID uint32, templateID uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	c.DecorateID = templateID
	if s.db != nil {
		_, _ = s.db.Exec(`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'), '{decorate_id}', to_jsonb($1::int)), updated_at = NOW() WHERE char_id = $2`, templateID, charID)
	}
}

// ActivateTimedItem starts the countdown on first use (TIME_START=4) and rejects expired items.
func (s *Store) ActivateTimedItem(charID uint32, contType uint8, slotNo int16) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return fmt.Errorf("character %d not found", charID)
	}
	const timeStart = uint32(4)
	nowSec := uint32(time.Now().Unix())
	for i := range c.Items {
		if c.Items[i].ContType == contType && c.Items[i].SlotNo == slotNo {
			if c.Items[i].LifeTime == 0 {
				return nil
			}
			if (c.Items[i].ExtFlag & timeStart) == 0 {
				c.Items[i].ExtFlag |= timeStart
				c.Items[i].LifeTime = nowSec + c.Items[i].LifeTime*86400
				if s.db != nil {
					_, _ = s.db.Exec(`UPDATE character_items SET ext_flag = $1, life_time = $2, updated_at = NOW() WHERE item_uuid = $3`,
						c.Items[i].ExtFlag, c.Items[i].LifeTime, c.Items[i].ItemUuid)
				}
				return nil
			}
			if c.Items[i].LifeTime <= nowSec {
				return fmt.Errorf("vật phẩm đã hết hạn")
			}
			return nil
		}
	}
	return fmt.Errorf("vật phẩm không tồn tại")
}

// SetExtFlagCurUse sets ext_flag CUR_USE (32) on the item at slotNo, clears on others.
func (s *Store) SetExtFlagCurUse(charID uint32, contType uint8, slotNo int16) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	const curUse = uint32(32)
	for i := range c.Items {
		if c.Items[i].ContType == contType {
			if c.Items[i].SlotNo == slotNo {
				c.Items[i].ExtFlag |= curUse
			} else {
				c.Items[i].ExtFlag &^= curUse
			}
			if s.db != nil {
				_, _ = s.db.Exec(`UPDATE character_items SET ext_flag = $1, updated_at = NOW() WHERE item_uuid = $2`,
					c.Items[i].ExtFlag, c.Items[i].ItemUuid)
			}
		}
	}
}

var vipThresholds = [12]uint32{10, 250, 500, 2000, 7000, 15000, 40000, 70000, 100000, 150000, 200000, 300000}

// ActivateVipCard extends VIP time and adds VIP points/level.
func (s *Store) ActivateVipCard(charID, days, points uint32, super bool) (vipPoints, vipTime, superVipTime uint32, vipLevel uint8) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0, 0, 0, 0
	}
	now := uint32(time.Now().Unix())
	c.VipPoints += points
	lv := uint8(0)
	for i, req := range vipThresholds {
		if c.VipPoints >= req {
			lv = uint8(i + 1)
		}
	}
	if lv > c.VipLevel {
		c.VipLevel = lv
	}
	base := now
	if c.VipTime > base {
		base = c.VipTime
	}
	c.VipTime = base + days*86400
	if super {
		sBase := now
		if c.SuperVipTime > sBase {
			sBase = c.SuperVipTime
		}
		c.SuperVipTime = sBase + days*86400
	}
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	c.Stats.VipPoints = c.VipPoints
	c.Stats.VipTime = c.VipTime
	c.Stats.SuperVipTime = c.SuperVipTime
	if s.db != nil {
		if statsBytes, err := json.Marshal(c.Stats); err == nil {
			_, _ = s.db.Exec(`
				UPDATE characters
				SET vip_level = $1,
				    data = jsonb_set(COALESCE(data, '{}'::jsonb), '{stats}', $2::jsonb, true),
				    updated_at = NOW()
				WHERE char_id = $3`,
				c.VipLevel, string(statsBytes), charID)
		} else {
			_, _ = s.db.Exec(`UPDATE characters SET vip_level = $1, updated_at = NOW() WHERE char_id = $2`, c.VipLevel, charID)
		}
	}
	return c.VipPoints, c.VipTime, c.SuperVipTime, c.VipLevel
}

// ActivateMonthlyCard activates or extends the 30-day monthly card (2600008).
func (s *Store) ActivateMonthlyCard(charID, days uint32) (cardUntil, cardPicked uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0, 0
	}
	const vnOffset = int64(25200)
	const daySec = int64(86400)
	now := time.Now().Unix()
	today := uint32(((now+vnOffset)/daySec)*daySec - vnOffset)
	if c.CardUntil <= uint32(now) {
		c.CardPicked = today - uint32(daySec)
		c.CardUntil = today + (days-1)*uint32(daySec)
	} else {
		c.CardUntil += days * uint32(daySec)
	}
	s.saveMonthlyCardLocked(charID, c.CardUntil, c.CardPicked)
	return c.CardUntil, c.CardPicked
}

func (s *Store) saveMonthlyCardLocked(charID, cardUntil, cardPicked uint32) {
	if s.db == nil {
		return
	}
	_, _ = s.db.Exec(`
		UPDATE characters
		SET data = jsonb_set(
				jsonb_set(COALESCE(data, '{}'::jsonb), '{card_until}', to_jsonb($1::bigint), true),
				'{card_picked}', to_jsonb($2::bigint), true
			),
			updated_at = NOW()
		WHERE char_id = $3`,
		int64(cardUntil), int64(cardPicked), charID,
	)
}

// PickMonthlyCard claims accumulated monthly card days and returns days claimed.
func (s *Store) PickMonthlyCard(charID uint32) (days int32, cardUntil, cardPicked uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return 0, 0, 0
	}
	const vnOffset = int64(25200)
	const daySec = int64(86400)
	now := time.Now().Unix()
	today := uint32(((now+vnOffset)/daySec)*daySec - vnOffset)
	capTime := today
	if c.CardUntil < capTime {
		capTime = c.CardUntil
	}
	if capTime <= c.CardPicked {
		return 0, c.CardUntil, c.CardPicked
	}
	d := int32((capTime - c.CardPicked) / uint32(daySec))
	if d <= 0 {
		return 0, c.CardUntil, c.CardPicked
	}
	c.CardPicked += uint32(d) * uint32(daySec)
	s.saveMonthlyCardLocked(charID, c.CardUntil, c.CardPicked)
	return d, c.CardUntil, c.CardPicked
}

// HasPermanentTank reports whether charID already owns a permanent tank with tankID.
func (s *Store) HasPermanentTank(charID, tankID uint32) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return false
	}
	for _, t := range c.Tanks {
		if t.TankID == tankID && t.ExistTime == 0 {
			return true
		}
	}
	return false
}

// GetUsedItemTemplate returns the template ID of an item at a slot (for award display).
// Returns 0 if not found.
func (s *Store) GetUsedItemTemplate(charID uint32, contType uint8, slotNo int16) uint32 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return 0
	}
	for _, it := range c.Items {
		if it.ContType == contType && it.SlotNo == slotNo {
			return it.TemplateID
		}
	}
	return 0
}

// GetExpeditionState returns the character's persisted expedition timers and tank slots.
func (s *Store) GetExpeditionState(charID uint32) (times [3]uint32, tanks [9]uint32) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if c := s.characters[charID]; c != nil {
		return c.ExpTimes, c.ExpTanks
	}
	return
}

// SetExpeditionState updates and persists the character's expedition state in PostgreSQL.
func (s *Store) SetExpeditionState(charID uint32, times [3]uint32, tanks [9]uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.characters[charID]
	if c == nil {
		return
	}
	c.ExpTimes = times
	c.ExpTanks = tanks
	if s.db != nil {
		payload, err := json.Marshal(struct {
			Times [3]uint32 `json:"times"`
			Tanks [9]uint32 `json:"tanks"`
		}{Times: times, Tanks: tanks})
		if err == nil {
			_, _ = s.db.Exec(
				`UPDATE characters SET data = jsonb_set(COALESCE(data, '{}'::jsonb), '{expedition}', $1::jsonb, true), updated_at = NOW() WHERE char_id = $2`,
				string(payload), charID,
			)
		}
	}
}
