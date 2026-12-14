package handler

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"

	"github.com/gorilla/websocket"
)

// WSConn wraps a WebSocket connection with the protocol frame parser.
type WSConn struct {
	conn        *websocket.Conn
	mu          sync.Mutex
	store       *game.Store
	roomMgr     *game.RoomManager
	onlineMgr   *game.OnlineTracker
	broadcast   *game.Broadcaster
	questMgr    *game.QuestManager
	signMgr     *game.SignInManager
	talentMgr   *game.TalentManager
	crystalMgr  *game.CrystalManager
	mailMgr     *game.MailManager
	pveMgr      *game.PveManager
	itemCatalog *game.ItemCatalog
	masterMgr   *game.MasterManager
	session     *game.Session
	role        string // "login" or "gate"
	closed      bool
	roomID      uint32 // current room this connection is in (0 = none)
	mystGoods   []protocol.StoreGoodWire
	mystLast    uint32
	expTimes    [3]uint32
	expTanks    [9]uint32
}

var defaultMasterMgr = game.NewMasterManager()

func (c *WSConn) master() *game.MasterManager {
	if c.masterMgr != nil {
		return c.masterMgr
	}
	return defaultMasterMgr
}

func (c *WSConn) SetMasterManager(mm *game.MasterManager) {
	c.masterMgr = mm
}

func (c *WSConn) buildMPBriefs(charID uint32) []protocol.MasterPrenticeBriefWire {
	rels := c.master().GetRelations(charID)
	out := make([]protocol.MasterPrenticeBriefWire, 0, len(rels))
	for _, r := range rels {
		var bb protocol.BuddyBrief
		if tc := c.store.GetCharacterByUUID(r.TargetUUID); tc != nil {
			bb = c.buildBuddyBrief(tc)
		} else {
			bb = protocol.BuddyBrief{AccountID: r.TargetID, CharUUID: r.TargetUUID, Name: r.TargetName}
		}
		out = append(out, protocol.MasterPrenticeBriefWire{
			Identity: r.Identity, Brief: bb, Amity: r.Amity, Charge: r.Charge,
		})
	}
	return out
}

func NewWSConn(conn *websocket.Conn, store *game.Store, roomMgr *game.RoomManager, onlineMgr *game.OnlineTracker, broadcast *game.Broadcaster, role string, questMgr *game.QuestManager, signMgr *game.SignInManager, talentMgr *game.TalentManager, crystalMgr *game.CrystalManager, mailMgr *game.MailManager, pveMgr *game.PveManager, itemCatalog *game.ItemCatalog) *WSConn {
	return &WSConn{
		conn:        conn,
		store:       store,
		roomMgr:     roomMgr,
		onlineMgr:   onlineMgr,
		broadcast:   broadcast,
		questMgr:    questMgr,
		signMgr:     signMgr,
		talentMgr:   talentMgr,
		crystalMgr:  crystalMgr,
		mailMgr:     mailMgr,
		pveMgr:      pveMgr,
		itemCatalog: itemCatalog,
		role:        role,
	}
}

// Send writes a raw binary frame to the WebSocket.
func (c *WSConn) Send(frame []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return fmt.Errorf("connection closed")
	}
	c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteMessage(websocket.BinaryMessage, frame)
}

// SendMulti writes multiple frames.
func (c *WSConn) SendMulti(frames ...[]byte) error {
	for _, f := range frames {
		if f == nil {
			continue
		}
		if err := c.Send(f); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the connection.
func (c *WSConn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		c.conn.Close()
	}
}

// HandleLoop reads and dispatches messages from the client.
func (c *WSConn) HandleLoop() {
	c.conn.SetReadLimit(65536) // protect against oversized frame DoS
	defer c.Close()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[%s] PANIC recovered in HandleLoop: %v", c.role, r)
		}
	}()
	defer func() {
		// Cleanup on disconnect: remove from online tracker, matchmaking queue, and room
		if c.session != nil && c.session.Character != nil {
			charID := c.session.Character.CharID
			game.GetGlobalMatchmaker().Dequeue(charID)
			c.broadcast.Unregister(charID, c)
			if !c.broadcast.Has(charID) {
				c.onlineMgr.Remove(charID)
			}
			// Handle room/battle disconnect (skip if a newer session already replaced this connection)
			if c.roomID != 0 && !c.broadcast.Has(charID) {
				if battleRoom, held := c.roomMgr.MarkBattleDisconnected(charID); held {
					remaining := c.roomMgr.GetMembers(battleRoom.ID)
					tip := protocol.EncodeSystemTip(fmt.Sprintf("%s đã mất kết nối.", c.session.Character.Name))
					c.broadcast.SendToAll(remaining, charID, tip)
					// If still in battle_loading, don't block other players from starting
					if battleRoom.Battle == nil && c.roomMgr.AllLoaded(battleRoom.ID) && c.roomMgr.SetBattleStarted(battleRoom.ID) {
						c.startBattle(battleRoom)
					}
				} else {
					room := c.roomMgr.GetRoom(c.roomID)
					_, newOwner := c.roomMgr.RemoveMemberWithTransfer(charID)
					if room != nil {
						remaining := c.roomMgr.GetMembers(room.ID)
						// Broadcast leave (RoomOp 1 = leave) to remaining members
						leaveFrame := protocol.EncodeNotifyRoomOp(1, charID, charID)
						c.broadcast.SendToAll(remaining, charID, leaveFrame)
						if newOwner != 0 {
							ownerFrame := protocol.EncodeNotifyRoomOp(26, newOwner, newOwner)
							c.broadcast.SendToAll(remaining, 0, ownerFrame)
							log.Printf("[%s] transferred room %d ownership to %d", c.role, room.ID, newOwner)
						}
					}
				}
			}
			// Persist player progress asynchronously on disconnect/logout so WS cleanup never blocks
			go c.store.SaveCharacter(charID)
			log.Printf("[%s] player %s (id=%d) went offline", c.role, c.session.Character.Name, charID)
		}
	}()

	// Step 1: Send greeting (0x0000)
	if err := c.Send(protocol.Greeting()); err != nil {
		log.Printf("[%s] greeting send error: %v", c.role, err)
		return
	}

	parser := protocol.NewFrameParser()

	for {
		c.conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		msgType, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				log.Printf("[%s] client disconnected normally (%v)", c.role, err)
			} else {
				log.Printf("[%s] read error: %v", c.role, err)
			}
			return
		}
		if msgType != websocket.BinaryMessage {
			log.Printf("[%s] non-binary message, ignoring", c.role)
			continue
		}

		frames, err := parser.Feed(data)
		if err != nil {
			log.Printf("[%s] frame parse error: %v", c.role, err)
			return
		}

		for _, frame := range frames {
			if err := c.handleFrame(frame); err != nil {
				log.Printf("[%s] handle error: %v", c.role, err)
				return
			}
		}
	}
}

func (c *WSConn) handleFrame(frame []byte) (retErr error) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[%s] PANIC in handleFrame: %v", c.role, r)
			retErr = nil // don't disconnect on panic, just log it
		}
	}()
	msgID, _, body, err := protocol.ParseFrameHeader(frame)
	if err != nil {
		return err
	}

	log.Printf("[%s] ← msg %d, body %d bytes", c.role, msgID, len(body))

	switch msgID {

	case protocol.MsgRequestProtocolVersion:
		return c.handleVersion(body)

	case protocol.MsgRequestAuthLogin:
		return c.handleAuthLogin(body)

	case protocol.MsgRequestServerLogin:
		return c.handleServerLogin(body)

	case protocol.MsgWorldEnterMessage:
		return c.handleWorldEnter(body)

	case 64: // C→S: CreateCharacter (u32 sex, utf8 name, utf8 "", utf8 "")
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		sex, err := r.GetU32()
		if err != nil {
			return nil
		}
		name, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		newChar, err := c.store.CreateCharacterForUser(c.session.UserID, strings.TrimSpace(name), sex)
		if err != nil {
			log.Printf("[gate] create character failed: %v", err)
			w := protocol.NewWriter()
			w.PutU32(1)
			return c.Send(protocol.BuildFrame(1013, 0, w.Bytes()))
		}
		c.session.CharID = newChar.CharID
		c.session.Character = newChar
		c.Send(protocol.BuildFrame(1012, 0, nil))
		return c.sendWorldEnterData(newChar, c.session)

	case protocol.MsgRequestContainerItem: // 165
		req, err := protocol.DecodeRequestContainerItem(body)
		if err != nil {
			return err
		}
		log.Printf("[gate] request container items: cont=%d", req.ContType)
		if req.ContType == 0 {
			for _, ct := range []uint32{2, 3, 4, 6, 7} {
				frame := c.encodeItemList(ct, 1)
				if frame != nil {
					c.Send(frame)
				}
			}
			return nil
		}
		frame := c.encodeItemList(req.ContType, 1)
		if frame != nil {
			return c.Send(frame)
		}
		return nil

	case protocol.MsgRequestLevelUpTank: // 203
		uuid, err := protocol.DecodeTankUUIDOnly(body)
		if err != nil {
			return err
		}
		log.Printf("[gate] level up tank: uuid=%s", uuid)
		if c.session == nil {
			return nil
		}
		tank, err := c.store.LevelUpTank(c.session.CharID, uuid)
		if err != nil {
			log.Printf("[gate] level up tank error: %v", err)
			if curTank := c.store.GetTankByUUID(c.session.CharID, uuid); curTank != nil {
				return c.Send(protocol.EncodeUpdateTankInstance(toProtocolTank(curTank), 3))
			}
			return nil
		}
		log.Printf("[gate] tank %s level up success: level=%d", uuid, tank.TankLevel)
		frames := [][]byte{
			c.encodeItemList(2, 1),
			c.encodeItemList(3, 1),
			c.encodeItemList(6, 1),
			protocol.EncodeUpdateTankInstance(toProtocolTank(tank), 2),
			protocol.EncodeNotifyUpdateCharMilitaryStar(c.store.GetMilitaryStar(c.session.CharID)),
		}
		if updated := c.questMgr.UpdateTankLevel(c.session.CharID, tank.TankLevel); len(updated) > 0 {
			for _, q := range updated {
				frames = append(frames, protocol.EncodeNotifyQuestUpdate(protocol.QuestData{
					QuestID: q.QuestID, State: q.State, Count: q.Count,
					Field3: q.Field3, Field4: q.Field4, Field5: q.Field5, Field6: q.Field6,
				}))
			}
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestStrengthenTank: // 204
		uuid, err := protocol.DecodeTankUUIDOnly(body)
		if err != nil {
			return err
		}
		log.Printf("[gate] strengthen tank: uuid=%s", uuid)
		if c.session == nil {
			return nil
		}
		tank, err := c.store.StrengthenTank(c.session.CharID, uuid)
		if err != nil {
			log.Printf("[gate] strengthen tank error: %v", err)
			if curTank := c.store.GetTankByUUID(c.session.CharID, uuid); curTank != nil {
				return c.Send(protocol.EncodeUpdateTankInstance(toProtocolTank(curTank), 5))
			}
			return nil
		}
		log.Printf("[gate] tank %s strengthen success: stthLevel=%d", uuid, tank.StthLevel)
		return c.SendMulti(
			c.encodeItemList(2, 1),
			c.encodeItemList(3, 1),
			protocol.EncodeUpdateTankInstance(toProtocolTank(tank), 4),
		)

	case protocol.MsgRequestChangeBattleTank: // 200
		tankUUID, err := protocol.DecodeTankUUIDOnly(body)
		if err != nil {
			log.Printf("[gate] decode ChangeBattleTank error: %v", err)
			return nil
		}
		log.Printf("[gate] change battle tank: uuid=%s", tankUUID)
		if c.session == nil {
			return nil
		}
		oldTank, newTank, err := c.store.ChangeBattleTank(c.session.CharID, tankUUID)
		if err != nil {
			log.Printf("[gate] change battle tank error: %v", err)
			return nil
		}
		var frames [][]byte
		if oldTank != nil {
			frames = append(frames, protocol.EncodeUpdateTankInstance(toProtocolTank(oldTank), 8))
		}
		if newTank != nil {
			frames = append(frames, protocol.EncodeUpdateTankInstance(toProtocolTank(newTank), 8))
			// If in room, broadcast NotifyTankSelected (1727) to room members
			room := c.roomMgr.GetRoom(c.roomID)
			if room == nil && c.session != nil && c.session.Character != nil {
				room = c.roomMgr.FindRoomByMember(c.session.Character.CharID)
				if room != nil {
					c.roomID = room.ID
				}
			}
			if room != nil {
				tankFrame := protocol.EncodeNotifyTankSelected(c.session.CharID, newTank.TankID, 1, newTank.ExternalID, 0, 0)
				c.broadcast.SendToAll(room.Members, 0, tankFrame)
				camp := c.roomMgr.GetMemberCamp(room.ID, c.session.CharID)
				c.roomMgr.SetMemberBrief(room.ID, c.session.CharID, c.buildCharBrief(camp))
			}
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestBuyGoods: // 250
		req, err := protocol.DecodeBuyGoodsMessage(body)
		if err != nil {
			log.Printf("[gate] decode BuyGoods error: %v", err)
			return c.Send(protocol.EncodeRejectGoodsBuy())
		}
		log.Printf("[gate] buy goods: id=%d count=%d coin=%d price=%d", req.GoodsID, req.Count, req.CoinType, req.Price)
		if c.session == nil {
			return c.Send(protocol.EncodeRejectGoodsBuy())
		}
		var offerInfo *game.ShopOfferInfo
		catalogOffer := GetShopOffer(req.GoodsID)
		if catalogOffer != nil {
			var prices [3]int32
			if len(catalogOffer.Payments) > 0 {
				prices[0] = int32(catalogOffer.Payments[0].Price)
			}
			if catalogOffer.Tab == 3 || catalogOffer.Tab == 9 {
				prices[1] = 270
				prices[2] = 900
			}
			offerInfo = &game.ShopOfferInfo{
				IsTank:        catalogOffer.Tab == 2 || catalogOffer.GrantKind == "tank",
				ItemID:        uint32(catalogOffer.ItemID),
				ContainerType: uint8(catalogOffer.ContainerType),
				BuyType:       req.BuyType,
				MaxCount:      int32(catalogOffer.MaxCount),
				Prices:        prices,
			}
		}
		char, addedTank, addedItem, err := c.store.BuyGoods(c.session.CharID, req.GoodsID, req.CoinType, req.Price, req.Count, offerInfo)
		if err != nil {
			log.Printf("[gate] buy goods %d failed: %v", req.GoodsID, err)
			return c.Send(protocol.EncodeRejectGoodsBuy())
		}
		okFrame := protocol.EncodeNotifyBuyGoodsOk(req.BuyType, req.GoodsID)
		curFrame := protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
			Cash:   char.Cash,
			Golden: char.Golden,
			Silver: char.Silver,
		})
		var frames [][]byte
		frames = append(frames, okFrame, curFrame)
		if req.GoodsID == 8000001 || req.GoodsID == 8000002 {
			amt := req.Price * req.Count
			if amt <= 0 {
				amt = req.Count
			}
			if req.CoinType == 1 {
				amt *= 10
			}
			if req.GoodsID == 8000001 {
				if g := game.GetGlobalGuildManager().Donate(c.session.Character.CharUuid, amt); g != nil {
					frames = append(frames, protocol.EncodeNotifyUpdateGuild(g))
				}
			} else {
				if g, _, ok := game.GetGlobalGuildManager().DonateToTeam(c.session.Character.CharUuid, amt); ok && g != nil {
					frames = append(frames, protocol.EncodeNotifyUpdateGuild(g))
				}
			}
		}
		if addedTank != nil {
			frames = append(frames, protocol.EncodeUpdateTankInstance(toProtocolTank(addedTank), 1))
			// notifyType=2, contType=0 updates client.tanks and emits tank_achieved MV
			frames = append(frames, protocol.EncodeNotifyTankList(2, 0, []protocol.TankInstance{*toProtocolTank(addedTank)}))
		}
		if addedItem != nil {
			if addedItem.TemplateID == 2600008 {
				// Auto-activate monthly card when bought
				c.store.RemoveItem(c.session.CharID, uint8(addedItem.ContType), addedItem.SlotNo, 1)
				until, picked := c.store.ActivateMonthlyCard(c.session.CharID, 30)
				frames = append(frames, protocol.EncodeNotifyCashbackInfo(until, picked))
			} else {
				frames = append(frames, protocol.EncodeUpdateItemInstance(uint32(addedItem.ContType), toProtocolItem(addedItem)))
				frames = append(frames, c.encodeItemList(uint32(addedItem.ContType), 1))
			}
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestCleanUpCont: // 152
		req, err := protocol.DecodeRequestCleanUpCont(body)
		if err != nil {
			return err
		}
		log.Printf("[gate] clean up / sort bag: cont=%d", req.ContType)
		if c.session == nil {
			return nil
		}
		var stackLimits map[uint32]int32
		if c.itemCatalog != nil {
			stackLimits = c.itemCatalog.ItemStackMax
		}
		c.store.CleanUpCont(c.session.CharID, uint8(req.ContType), stackLimits)
		return c.Send(c.encodeItemList(req.ContType, 1))

	case protocol.MsgRequestConvertItem: // 155
		if c.session == nil {
			return nil
		}
		req, err := protocol.DecodeRequestConvertItem(body)
		if err != nil {
			log.Printf("[gate] decode RequestConvertItem error: %v", err)
			return c.Send(protocol.EncodeSystemTip("Yêu cầu đổi không hợp lệ."))
		}
		reqs := make([]game.ConvertRequest, len(req.Converts))
		for i, cv := range req.Converts {
			reqs[i] = game.ConvertRequest{ConvertID: cv.ConvertID, Count: int32(cv.ConvertCount)}
		}
		res, err := c.store.ConvertItems(c.session.CharID, reqs, c.itemCatalog)
		if err != nil {
			log.Printf("[gate] convert failed for char %d: %v", c.session.CharID, err)
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		var awardItems []protocol.AwardItem
		for _, it := range res.Items {
			awardItems = append(awardItems, protocol.AwardItem{ItemID: it.ItemID, Count: it.Count})
		}
		var tankVec []uint32
		for _, t := range res.Tanks {
			tankVec = append(tankVec, t.TankID)
		}
		awardInfo := &protocol.SettleAwardInfo{
			TankVec: tankVec,
		}
		if len(awardItems) > 0 {
			awardInfo.Groups = []protocol.AwardGroup{{GroupType: 8, Items: awardItems}}
		}
		frames := [][]byte{
			protocol.EncodeNotifySettleAward(8, awardInfo, 1, 0),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
				Cash:   res.Cash,
				Golden: res.Golden,
				Silver: res.Silver,
			}),
		}
		for contType := range res.ChangedContainers {
			frames = append(frames, c.encodeItemList(uint32(contType), 1))
		}
		for i := range res.Tanks {
			t := res.Tanks[i]
			frames = append(frames, protocol.EncodeUpdateTankInstance(toProtocolTank(&t), 1))
		}
		if len(res.Tanks) > 0 {
			frames = append(frames, c.encodeTankList(1, 0))
		}
		log.Printf("[gate] convert ok for char %d: items=%d tanks=%d", c.session.CharID, len(res.Items), len(res.Tanks))
		return c.SendMulti(frames...)

	case protocol.MsgRequestDrawAward: // 154
		r := protocol.NewReader(body)
		awardID, err := r.GetU32()
		if err != nil {
			return err
		}
		code, _ := r.GetUTF8()
		if c.session == nil {
			return nil
		}
		charID := c.session.CharID
		entry, ok := GetGlobalAwardManager().ClaimAward(charID, awardID, code)
		if !ok || entry == nil {
			return c.Send(protocol.EncodeDrawAwardResult(awardID, 1, 0))
		}
		if c.mailMgr != nil {
			bodyText := "Bạn đã nhận thưởng: " + entry.Desc + "\nHãy bấm Nhận để nhận quà!"
			if entry.Code != "" {
				bodyText = "Bạn đã đổi giftcode " + entry.Code + ": " + entry.Desc + "\nHãy bấm Nhận để nhận quà!"
			}
			c.mailMgr.SendGiftMail(charID, entry.Title, bodyText, entry.Rewards)
		}
		var frames [][]byte
		frames = append(frames, protocol.EncodeDrawAwardResult(awardID, 0, 0))
		if c.mailMgr != nil {
			frames = append(frames, protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(charID)))
			mails := c.mailMgr.GetMailList(charID)
			briefs := make([]protocol.MailBriefInfo, len(mails))
			for i, m := range mails {
				briefs[i] = protocol.MailBriefInfo{
					UUID: m.UUID, SenderUUID: m.SenderUUID, Sender: m.Sender,
					Title: m.Title, ArriveTime: m.ArriveTime, MailType: m.MailType,
					MailState: m.MailState, SendMode: m.SendMode,
					AffixSign: m.AffixSign, CreateTime: m.CreateTime,
				}
			}
			frames = append(frames, protocol.EncodeNotifyMailList(briefs))
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestUseItem: // 153
		req, err := protocol.DecodeRequestUseItem(body)
		if err != nil {
			return err
		}
		log.Printf("[gate] use item: cont=%d slot=%d count=%d target=%s", req.ContType, req.SlotNo, req.Count, req.TargetUuid)
		if c.session == nil {
			return nil
		}
		charID := c.session.CharID

		// Special: container 4 (avatar) or 7 (background) → cosmetic equip
		if req.ContType == 4 || req.ContType == 7 {
			if req.ContType == 7 && req.SlotNo == -1 {
				// Unequip background → set decorateId=0
				c.store.SetDecorate(charID, 0)
			} else {
				if err := c.store.ActivateTimedItem(charID, uint8(req.ContType), req.SlotNo); err != nil {
					log.Printf("[gate] equip cosmetic blocked: %v", err)
					return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))
				}
				item := c.store.FindItemBySlot(charID, uint8(req.ContType), req.SlotNo)
				if item != nil {
					if req.ContType == 4 {
						c.store.SetAvatar(charID, item.TemplateID)
					} else {
						c.store.SetDecorate(charID, item.TemplateID)
					}
					// Set CUR_USE ext_flag on selected, clear on others
					c.store.SetExtFlagCurUse(charID, uint8(req.ContType), req.SlotNo)
				}
			}
			bagFrame := c.encodeItemList(req.ContType, 1)
			return c.Send(bagFrame)
		}

		// Look up the item template before consuming
		item := c.store.FindItemBySlot(charID, uint8(req.ContType), req.SlotNo)
		if item == nil {
			return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))
		}
		templateID := item.TemplateID

		// --- Gift Box / Egg (type 20/27 from normal_shop_catalog.json) ---
		if c.itemCatalog != nil && c.itemCatalog.IsBox(templateID) {
			if err := c.itemCatalog.ValidateCanOpenBox(c.store, charID, templateID); err != nil {
				log.Printf("[gate] open box blocked: %v", err)
				return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))
			}
			count := req.Count
			if count <= 0 {
				count = 1
			}
			if count > item.Count {
				count = item.Count
			}
			var allRewards []game.GrantedReward
			for i := int32(0); i < count; i++ {
				one, err := c.itemCatalog.OpenBox(templateID)
				if err != nil {
					log.Printf("[gate] open box error: %v", err)
					return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))
				}
				allRewards = append(allRewards, one...)
			}
			rewards := mergeGrantedRewards(allRewards)
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, count)
			frames := c.grantRewardsFrames(charID, rewards, req.ContType, req.SlotNo, removedUUID, remaining, true)
			if remaining > 0 {
				frames = append(frames, c.encodeItemListFrames(req.ContType, 1)...)
			}
			return c.SendMulti(frames...)
		}

		// --- Present / Gift Package (from bag.json "presents") ---
		if c.itemCatalog != nil && c.itemCatalog.IsPresent(templateID) {
			count := req.Count
			if count <= 0 {
				count = 1
			}
			if count > item.Count {
				count = item.Count
			}
			rewards, err := c.itemCatalog.OpenPresent(templateID, count)
			if err != nil {
				log.Printf("[gate] open present error: %v", err)
				return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))
			}
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, count)
			frames := c.grantRewardsFrames(charID, rewards, req.ContType, req.SlotNo, removedUUID, remaining, true)
			if remaining > 0 {
				frames = append(frames, c.encodeItemListFrames(req.ContType, 1)...)
			}
			return c.SendMulti(frames...)
		}

		// --- Pet Icon stored in VP bag (cont=2, template's native contType == 5) ---
		if req.ContType == 2 && c.itemCatalog != nil && c.itemCatalog.GetRewardContainerType(templateID) == 5 {
			count := req.Count
			if count <= 0 {
				count = 1
			}
			if count > item.Count {
				count = item.Count
			}
			if count > 50 {
				count = 50
			}
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, count)
			addedPets := c.store.AddPetsToHelperBag(charID, templateID, count)
			awardInfo := &protocol.SettleAwardInfo{
				Groups: []protocol.AwardGroup{{
					GroupType: 0,
					Items:     []protocol.AwardItem{{ItemID: templateID, Count: count}},
				}},
			}
			frames := [][]byte{protocol.EncodeNotifySettleAward(0, awardInfo, 1, 0)}
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			}
			frames = append(frames, c.encodeItemListFrames(req.ContType, 1)...)
			if len(addedPets) > 0 {
				frames = append(frames, c.encodeItemListFrames(5, 1)...)
			}
			return c.SendMulti(frames...)
		}

		// --- VIP & Monthly Cards (type 22 / 42) ---
		switch templateID {
		case 2200002, 2200003, 2200020:
			days, pts, super := uint32(7), uint32(100), false
			if templateID == 2200003 {
				days, pts = 30, 500
			} else if templateID == 2200020 {
				days, pts, super = 30, 1000, true
			}
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, 1)
			vp, vt, svt, _ := c.store.ActivateVipCard(charID, days, pts, super)
			var frames [][]byte
			frames = append(frames, protocol.EncodeNotifyVipInfo(vp, vt, 0, pts, svt))
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			} else {
				frames = append(frames, c.encodeItemList(req.ContType, 1))
			}
			return c.SendMulti(frames...)
		case 2600008:
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, 1)
			until, picked := c.store.ActivateMonthlyCard(charID, 30)
			var frames [][]byte
			frames = append(frames, protocol.EncodeNotifyCashbackInfo(until, picked))
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			} else {
				frames = append(frames, c.encodeItemList(req.ContType, 1))
			}
			return c.SendMulti(frames...)
		case 3205525: // Bonfire wood toss
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, 1)
			cnt := game.GetGlobalGuildManager().TossBonfire()
			w := protocol.NewWriter()
			w.PutU8(1)
			frames := [][]byte{
				protocol.EncodeNotifyBonfireInfo(cnt, 1, 0),
				protocol.EncodeNotifyBonfireDone(cnt / 10),
				protocol.BuildFrame(1114, 0, w.Bytes()),
			}
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			} else {
				frames = append(frames, c.encodeItemList(req.ContType, 1))
			}
			return c.SendMulti(frames...)
		case 2300001, 2300002, 2300003, 2300004: // 2x EXP cards (2h, 24h, 168h, 720h)
			hoursByTpl := map[uint32]uint32{
				2300001: 2,
				2300002: 24,
				2300003: 168,
				2300004: 720,
			}
			count := req.Count
			if count <= 0 {
				count = 1
			}
			if count > item.Count {
				count = item.Count
			}
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, count)
			c.store.AddExpDoubleTime(charID, hoursByTpl[templateID]*3600*uint32(count))
			var frames [][]byte
			if ch := c.store.GetCharacter(charID); ch != nil {
				frames = append(frames, c.encodeCharDataFrame(ch))
			}
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			} else {
				frames = append(frames, c.encodeItemList(req.ContType, 1))
			}
			frames = append(frames, protocol.EncodeSystemTip("Đã kích hoạt thời gian x2 EXP nhân vật!"))
			return c.SendMulti(frames...)
		case 2320004: // Thẻ tăng Vàng (20 trận thắng +150% Vàng)
			count := req.Count
			if count <= 0 {
				count = 1
			}
			if count > item.Count {
				count = item.Count
			}
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, count)
			left := c.store.AddGoldDoubleUse(charID, 20*count)
			var frames [][]byte
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			} else {
				frames = append(frames, c.encodeItemList(req.ContType, 1))
			}
			frames = append(frames, protocol.EncodeSystemTip(fmt.Sprintf("Đã kích hoạt Thẻ tăng Vàng (+150%% Vàng khi thắng), còn %d lượt!", left)))
			return c.SendMulti(frames...)
		case 2001001, 2001002, 2001011, 2001012, 2001013, 2001014, 2001016, 2001017: // Room gifts / fireworks -> Romantic (giver) + Charm (target)
			ptsByTpl := map[uint32]int32{
				2001001: 1,
				2001002: 1,
				2001011: 10,
				2001012: 10,
				2001016: 10,
				2001013: 100,
				2001014: 100,
				2001017: 100,
			}
			count := req.Count
			if count <= 0 {
				count = 1
			}
			if count > item.Count {
				count = item.Count
			}
			removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, count)
			totalPts := ptsByTpl[templateID] * count
			giverUUID, _, targetName, _ := c.store.AddGiftRomanticCharm(charID, req.TargetUuid, totalPts)
			var frames [][]byte
			if remaining <= 0 && removedUUID != "" {
				frames = append(frames, protocol.EncodeNotifyItemRemove(req.ContType, []int16{req.SlotNo}, []string{removedUUID}))
			} else {
				frames = append(frames, c.encodeItemList(req.ContType, 1))
			}
			notifyFrame := protocol.EncodeNotifyUseItem(giverUUID, req.TargetUuid, targetName, templateID, uint32(count))
			if room := c.roomMgr.FindRoomByMember(charID); room != nil {
				c.broadcast.SendToAll(c.roomMgr.GetMembers(room.ID), 0, notifyFrame)
			} else {
				frames = append(frames, notifyFrame)
			}
			return c.SendMulti(frames...)
		}

		// --- Tank Card (type 46 from bag.json) ---
		if c.itemCatalog != nil {
			if tankID, ok := c.itemCatalog.GetTankCardReward(templateID); ok {
				if c.store.HasPermanentTank(charID, tankID) {
					log.Printf("[gate] use tank card %d blocked: tank %d already owned", templateID, tankID)
					return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))
				}
				removedUUID, remaining := c.store.RemoveItem(charID, uint8(req.ContType), req.SlotNo, 1)
				rewards := []game.GrantedReward{{Kind: "tank", ID: tankID, Quantity: 1}}
				frames := c.grantRewardsFrames(charID, rewards, req.ContType, req.SlotNo, removedUUID, remaining, true)
				if remaining > 0 {
					frames = append(frames, c.encodeItemList(req.ContType, 1))
				}
				return c.SendMulti(frames...)
			}
		}

		// --- Fallback: item has no configured reward in catalog/presents ---
		log.Printf("[gate] use item: no reward config for template=%d", templateID)
		return c.Send(protocol.EncodeNotifyItemFailed(req.ContType, req.SlotNo))

	case protocol.MsgRequestChangeSetting: // 79 — setting flags
		if len(body) >= 4 {
			r := protocol.NewReader(body)
			flags, _ := r.GetU32()
			log.Printf("[%s] setting flags = %d", c.role, flags)
			if c.session != nil {
				c.store.SetSettingFlag(c.session.CharID, flags)
			}
			return c.Send(protocol.EncodeNotifySettingFlag(flags))
		}
		return nil

	case protocol.MsgRequestSetCharOption: // 88 — key binding / smartcast
		if len(body) >= 2 {
			r := protocol.NewReader(body)
			jsonStr, _ := r.GetUTF8()
			log.Printf("[%s] char option: %s", c.role, jsonStr)
			if c.session != nil {
				c.store.SetCharOption(c.session.CharID, jsonStr)
			}
			// Echo back as 1047 to confirm
			return c.Send(protocol.EncodeNotifyCharOption(jsonStr))
		}
		return nil

	case protocol.MsgSystemHeartBeat:
		return c.Send(protocol.EncodeHeartBeat())

	case protocol.MsgRequestPing:
		nowTime := time.Now()
		return c.Send(protocol.EncodeNotifyPingGateSvr(uint64(nowTime.UnixMilli()), uint32(nowTime.Unix())))

	case protocol.MsgChatMessage: // 450
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		if c.store.IsMuted(c.session.CharID) {
			return c.Send(protocol.EncodeSystemTip("Tài khoản đang bị cấm chat."))
		}
		chatMsg, err := protocol.DecodeChatMessage(body)
		if err != nil {
			log.Printf("[chat] decode 450 failed: %v (len=%d)", err, len(body))
			return nil
		}
		p := c.session.Character
		log.Printf("[chat] recv ch=%d from=%s(%d) room=%d to=%q(%d) text=%q",
			chatMsg.Contents.Channel, p.Name, p.CharID, c.roomID, chatMsg.Contents.Receiver, chatMsg.Contents.ReceiverOid, chatMsg.Contents.Content)
		chatMsg.Contents.SenderOid = p.CharID
		chatMsg.Contents.SenderUuid = p.CharUuid
		chatMsg.Contents.Sender = p.Name
		chatMsg.Contents.SenderGid = p.CharID
		chatMsg.Contents.SenderVipLvl = p.VipLevel

		switch chatMsg.Contents.Channel {
		case 1: // Whisper
			var target *game.Character
			if chatMsg.Contents.ReceiverOid != 0 {
				target = c.store.GetCharacter(chatMsg.Contents.ReceiverOid)
			}
			if target == nil && chatMsg.Contents.Receiver != "" {
				target = c.store.GetCharacterByName(chatMsg.Contents.Receiver)
			}
			if target == nil || !c.broadcast.Has(target.CharID) {
				return c.SendMulti(
					protocol.EncodeChatErrorInfo(-1, "Người chơi không tồn tại hoặc đang offline."),
					protocol.EncodeSystemTip("Người chơi không tồn tại hoặc đang offline."),
				)
			}
			chatMsg.Contents.ReceiverOid = target.CharID
			chatMsg.Contents.ReceiverUuid = target.CharUuid
			chatMsg.Contents.Receiver = target.Name
			chatMsg.Contents.ReceiverVipLvl = target.VipLevel
			out := protocol.EncodeChatMessage(chatMsg)
			c.broadcast.SendTo(target.CharID, out)
			if target.CharID != p.CharID {
				return c.Send(out)
			}
			return nil

		case 4, 8, 16, 32: // Room / Team / Camp / Battle Scene
			out := protocol.EncodeChatMessage(chatMsg)
			rid := c.roomID
			if rid == 0 {
				if r := c.roomMgr.FindRoomByMember(p.CharID); r != nil {
					rid = r.ID
				}
			}
			if rid != 0 {
				members := c.roomMgr.GetMembers(rid)
				c.broadcast.SendToAll(members, p.CharID, out)
			}
			return c.Send(out)

		case 64: // Battle Camp-only chat
			out := protocol.EncodeChatMessage(chatMsg)
			rid := c.roomID
			if rid == 0 {
				if r := c.roomMgr.FindRoomByMember(p.CharID); r != nil {
					rid = r.ID
				}
			}
			if rid != 0 {
				myCamp := c.roomMgr.GetMemberCamp(rid, p.CharID)
				var allies []uint32
				for _, mid := range c.roomMgr.GetMembers(rid) {
					if mid != p.CharID && c.roomMgr.GetMemberCamp(rid, mid) == myCamp {
						allies = append(allies, mid)
					}
				}
				c.broadcast.SendToAll(allies, 0, out)
			}
			return c.Send(out)

		case 1024: // Guild
			out := protocol.EncodeChatMessage(chatMsg)
			if g := game.GetGlobalGuildManager().GetByChar(p.CharUuid); g != nil {
				var memberIDs []uint32
				for _, m := range g.Members {
					if m.AcctID != p.CharID {
						memberIDs = append(memberIDs, m.AcctID)
					}
				}
				c.broadcast.SendToAll(memberIDs, 0, out)
			}
			return c.Send(out)

		case 128, 256, 2048: // Global/Horn: consume horn item if present
			var hornID uint32 = 2100001
			if chatMsg.Contents.Channel == 256 {
				hornID = 2100002
			} else if chatMsg.Contents.Channel == 2048 {
				hornID = 2100007
			}
			if !c.store.RemoveOneItemByTemplate(p.CharID, hornID) {
				return c.Send(protocol.EncodeSystemTip("Không đủ Loa để phát thông báo!"))
			}
			out := protocol.EncodeChatMessage(chatMsg)
			c.broadcast.BroadcastAll(out)
			return c.SendMulti(c.encodeItemListFrames(2, 1)...)

		default: // World (2)
			out := protocol.EncodeChatMessage(chatMsg)
			c.broadcast.BroadcastAll(out)
			return nil
		}

	case protocol.MsgRequestFriendApplyList:
		if c.session == nil {
			return nil
		}
		applies := game.GetGlobalSocialManager().GetApplies(c.session.CharID)
		wireApplies := make([]protocol.FriendApplyWire, 0, len(applies))
		for _, a := range applies {
			if fc := c.store.GetCharacter(a.FromCharID); fc != nil {
				avID := fc.AvatarID
				if avID == 0 {
					avID = 2801001
				}
				_, elo := c.store.GetCharStatsSnapshot(fc.CharID)
				wireApplies = append(wireApplies, protocol.FriendApplyWire{
					CharUUID: fc.CharUuid, Name: fc.Name, AvatarID: avID,
					Level: fc.Level, VipLevel: fc.VipLevel, Sex: 1,
					EloSectionID: uint8(game.EloSectionID(elo)), ApplyOrigin: a.Origin,
				})
			}
		}
		return c.SendMulti(
			protocol.EncodeNotifyFriendApplyListFull(wireApplies),
			protocol.EncodeNotifyFriendApplyCount(uint8(len(wireApplies))),
		)

	case protocol.MsgRequestAddFriend: // 750
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetName, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		origin, _ := r.GetU8()
		target := c.store.GetCharacterByName(strings.TrimSpace(targetName))
		if target == nil {
			return c.Send(protocol.EncodeNotifyApplyFriendResult(0))
		}
		res := game.GetGlobalSocialManager().AddApply(c.session.CharID, target.CharID, origin)
		if res == 1 {
			applies := game.GetGlobalSocialManager().GetApplies(target.CharID)
			c.broadcast.SendTo(target.CharID, protocol.EncodeNotifyFriendApplyCount(uint8(len(applies))))
		}
		return c.Send(protocol.EncodeNotifyApplyFriendResult(res))

	case protocol.MsgApproveFriendApply: // 751
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		fromUUID, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		fromChar := c.store.GetCharacterByUUID(fromUUID)
		if fromChar != nil && game.GetGlobalSocialManager().ApproveApply(c.session.CharID, fromChar.CharID) {
			b1 := c.buildBuddyBrief(fromChar)
			b2 := c.buildBuddyBrief(c.session.Character)
			c.broadcast.SendTo(fromChar.CharID, protocol.EncodeNotifyAddFriend([]protocol.BuddyBrief{b2}))
			return c.Send(protocol.EncodeNotifyAddFriend([]protocol.BuddyBrief{b1}))
		}
		return nil

	case protocol.MsgApproveAllFriendApply: // 752
		if c.session == nil {
			return nil
		}
		approved := game.GetGlobalSocialManager().ApproveAll(c.session.CharID)
		var added []protocol.BuddyBrief
		selfBrief := c.buildBuddyBrief(c.session.Character)
		for _, fid := range approved {
			if fc := c.store.GetCharacter(fid); fc != nil {
				added = append(added, c.buildBuddyBrief(fc))
				c.broadcast.SendTo(fid, protocol.EncodeNotifyAddFriend([]protocol.BuddyBrief{selfBrief}))
			}
		}
		if len(added) > 0 {
			return c.Send(protocol.EncodeNotifyAddFriend(added))
		}
		return nil

	case protocol.MsgIgnoreFriendApply: // 753
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		fromUUID, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		if fromChar := c.store.GetCharacterByUUID(fromUUID); fromChar != nil {
			game.GetGlobalSocialManager().IgnoreApply(c.session.CharID, fromChar.CharID)
		}
		return nil

	case protocol.MsgIgnoreAllFriendApply: // 754
		if c.session == nil {
			return nil
		}
		game.GetGlobalSocialManager().IgnoreAll(c.session.CharID)
		return nil

	case protocol.MsgRequestRefreshFriend: // 756
		if c.session == nil {
			return nil
		}
		return c.sendFriendRefresh(c.session.CharID)

	case protocol.MsgRequestAddRelation: // 701 (blacklist / attention)
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetName, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		relType, _ := r.GetI32()
		target := c.store.GetCharacterByName(strings.TrimSpace(targetName))
		if target == nil || target.CharID == c.session.CharID {
			return nil
		}
		if relType&2 != 0 || relType == 2 {
			game.GetGlobalSocialManager().AddBlacklist(c.session.CharID, target.CharID)
			brief := c.buildBuddyBrief(target)
			return c.Send(protocol.EncodeNotifyAddRelationInfo(relType, &brief))
		}
		return nil

	case protocol.MsgRequestDeleteRelation: // 702
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetUUID, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		relType, _ := r.GetI32()
		if target := c.store.GetCharacterByUUID(targetUUID); target != nil {
			game.GetGlobalSocialManager().DeleteRelation(c.session.CharID, target.CharID, relType)
			if relType == 1 || relType&1 != 0 {
				c.broadcast.SendTo(target.CharID, protocol.EncodeNotifyDeleteRelation(c.session.Character.CharUuid, relType))
			}
		}
		return c.Send(protocol.EncodeNotifyDeleteRelation(targetUUID, relType))

	case protocol.MsgRequestQuickFriends: // 707
		if c.session == nil {
			return nil
		}
		var players []protocol.PlayerBriefData
		onlineList := c.onlineMgr.List()
		for _, op := range onlineList {
			if op.CharID == c.session.CharID {
				continue
			}
			if ch := c.store.GetCharacter(op.CharID); ch != nil {
				st, elo := c.store.GetCharStatsSnapshot(ch.CharID)
				avID := ch.AvatarID
				if avID == 0 {
					avID = 2801001
				}
				players = append(players, protocol.PlayerBriefData{
					AcctID: ch.CharID, CharUUID: ch.CharUuid, Name: ch.Name,
					Level: ch.Level, AvatarID: avID, VipLevel: ch.VipLevel,
					EloSection: uint8(game.EloSectionID(elo)), Elo: int16(elo),
					DecorateID: ch.DecorateID, HonorID: st.EquippedHonorID,
				})
			}
			if len(players) >= 10 {
				break
			}
		}
		return c.Send(protocol.EncodeNotifyPlayerList(2, players))

	case protocol.MsgRequestCreateTeam: // 68
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		teamName, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		g, team, err := game.GetGlobalGuildManager().CreateTeam(c.session.Character.CharUuid, teamName)
		if err != nil {
			return c.Send(protocol.EncodeSystemTip("Không tạo được tiểu đội: " + err.Error()))
		}
		return c.SendMulti(
			protocol.EncodeNotifyCreateTeam(team),
			c.encodeGuildMembers(g, team.ID),
		)

	case protocol.MsgRequestCreateGuild: // 69
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		guildName, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		teamName, err := r.GetUTF8()
		if err != nil {
			return nil
		}
		if c.session.Character.Silver < 50000 {
			return c.Send(protocol.EncodeSystemTip("Không đủ Bạc (cần 50.000 Bạc) để tạo quân đoàn."))
		}
		g, err := game.GetGlobalGuildManager().CreateGuild(c.session.Character, guildName, teamName)
		if err != nil {
			return c.Send(protocol.EncodeSystemTip("Không tạo được quân đoàn: " + err.Error()))
		}
		c.store.AddCurrency(c.session.CharID, 0, 0, -50000)
		_ = c.Send(protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
			Cash: c.session.Character.Cash, Golden: c.session.Character.Golden, Silver: c.session.Character.Silver,
		}))
		return c.sendFullGuildState(g, c.session.Character.CharUuid)

	case protocol.MsgRequestInGuildUI: // 666
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		if g := game.GetGlobalGuildManager().GetByChar(c.session.Character.CharUuid); g != nil {
			return c.sendFullGuildState(g, c.session.Character.CharUuid)
		}
		return nil

	case protocol.MsgRequestOutGuildUI: // 667
		return nil

	case protocol.MsgRequestJoinApply: // 656
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		gid, _ := r.GetU32()
		_, _ = r.GetUTF8()
		fast, _ := r.GetU8()
		g, joined := game.GetGlobalGuildManager().JoinOrApply(c.session.Character, gid, fast == 1)
		if g == nil {
			return c.Send(protocol.EncodeSystemTip("Không tìm thấy quân đoàn phù hợp."))
		}
		if joined {
			return c.sendFullGuildState(g, c.session.Character.CharUuid)
		}
		if leader := c.store.GetCharacterByUUID(g.LeaderUUID); leader != nil {
			c.broadcast.SendTo(leader.CharID, protocol.BuildFrame(protocol.MsgNotifyJoinApply, 0, nil))
		}
		if g.ViceUUID != "" && g.ViceUUID != g.LeaderUUID {
			if vice := c.store.GetCharacterByUUID(g.ViceUUID); vice != nil {
				c.broadcast.SendTo(vice.CharID, protocol.BuildFrame(protocol.MsgNotifyJoinApply, 0, nil))
			}
		}
		return c.Send(protocol.EncodeSystemTip("Đã gửi đơn xin gia nhập quân đoàn."))

	case protocol.MsgRequestApplyList: // 657
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		g := game.GetGlobalGuildManager().GetByChar(c.session.Character.CharUuid)
		if g == nil {
			return nil
		}
		var list []protocol.BuddyBrief
		for _, cid := range g.Applies {
			if ch := c.store.GetCharacter(cid); ch != nil {
				list = append(list, c.buildBuddyBrief(ch))
			}
		}
		return c.Send(protocol.EncodeNotifyApplyList(list))

	case protocol.MsgRequestApproveApply: // 658
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetUUID, _ := r.GetUTF8()
		teamID, _ := r.GetU32()
		g, mem := game.GetGlobalGuildManager().ApproveApply(c.session.Character.CharUuid, targetUUID, teamID)
		if g != nil && mem != nil {
			if target := c.store.GetCharacter(mem.AcctID); target != nil {
				brief := c.buildBuddyBrief(target)
				joinFrame := protocol.EncodeNotifyJoinGuild(&brief, mem)
				for _, m := range g.Members {
					if m.AcctID != c.session.CharID && m.AcctID != mem.AcctID {
						c.broadcast.SendTo(m.AcctID, joinFrame)
					}
				}
				c.broadcast.SendTo(mem.AcctID, protocol.EncodeNotifyGuildInfo(g, mem.TeamID))
				return c.Send(joinFrame)
			}
		}
		return nil

	case 651: // MsgRequestJoinGuild (accept guild invite)
		if c.session == nil || c.session.Character == nil || len(body) < 8 {
			return nil
		}
		r := protocol.NewReader(body)
		gid, _ := r.GetU32()
		tid, _ := r.GetU32()
		gm := game.GetGlobalGuildManager()
		if gm.GetByChar(c.session.Character.CharUuid) != nil {
			return c.Send(protocol.EncodeSystemTip("Bạn đã tham gia quân đoàn."))
		}
		g := gm.FindByID(gid)
		if g == nil {
			return c.Send(protocol.EncodeSystemTip("Quân đoàn không tồn tại."))
		}
		if tid == 0 && len(g.Teams) > 0 {
			tid = g.Teams[0].ID
		}
		if !gm.ConsumeInvite(c.session.Character.CharUuid, gid, tid) && !g.AutoJoin {
			return c.Send(protocol.EncodeSystemTip("Lời mời gia nhập quân đoàn không hợp lệ hoặc đã hết hạn."))
		}
		g, mem := gm.JoinGuildByInvite(c.session.Character, gid, tid)
		if g != nil && mem != nil {
			brief := c.buildBuddyBrief(c.session.Character)
			joinFrame := protocol.EncodeNotifyJoinGuild(&brief, mem)
			for _, m := range g.Members {
				if m.AcctID != c.session.CharID {
					c.broadcast.SendTo(m.AcctID, joinFrame)
				}
			}
			return c.sendFullGuildState(g, c.session.Character.CharUuid)
		}
		return nil

	case protocol.MsgRequestRejectApply: // 659
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetUUID, _ := r.GetUTF8()
		game.GetGlobalGuildManager().RejectApply(c.session.Character.CharUuid, targetUUID)
		return nil

	case protocol.MsgRequestLeaveGuild: // 652
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		uuid := c.session.Character.CharUuid
		if game.GetGlobalGuildManager().LeaveOrKick(uuid) != 0 {
			return c.Send(protocol.EncodeNotifyLeaveGuild(uuid))
		}
		return nil

	case protocol.MsgRequestGuildKickout: // 653
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetUUID, _ := r.GetUTF8()
		if game.GetGlobalGuildManager().LeaveOrKick(targetUUID) != 0 {
			if target := c.store.GetCharacterByUUID(targetUUID); target != nil {
				c.broadcast.SendTo(target.CharID, protocol.EncodeNotifyLeaveGuild(targetUUID))
			}
			return c.Send(protocol.EncodeNotifyTeamKickout(targetUUID))
		}
		return nil

	case protocol.MsgRequestSetNotice: // 662
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		notice, _ := r.GetUTF8()
		if g := game.GetGlobalGuildManager().SetNotice(c.session.Character.CharUuid, notice); g != nil {
			return c.Send(protocol.EncodeNotifyUpdateGuild(g))
		}
		return nil

	case 661: // RequestSetAnnouncement (variant of 662 for broadcast)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		notice, _ := r.GetUTF8()
		if g := game.GetGlobalGuildManager().SetAnnouncement(c.session.Character.CharUuid, notice); g != nil {
			upd := protocol.EncodeNotifyUpdateGuild(g)
			for _, m := range g.Members {
				if m.AcctID != 0 {
					c.broadcast.SendTo(m.AcctID, upd)
				}
			}
			return nil
		}
		return nil

	case 665: // RequestDisbandTeam (officer dissolves an empty team)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		tid, _ := r.GetU32()
		if g := game.GetGlobalGuildManager().DisbandTeam(c.session.Character.CharUuid, tid); g != nil {
			return c.sendFullGuildState(g, c.session.Character.CharUuid)
		}
		return c.Send(protocol.EncodeSystemTip("Không thể giải tán đội: đội chưa rỗng hoặc bạn không có quyền."))

	case protocol.MsgRequestGuildUpgrade: // 660
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		if g := game.GetGlobalGuildManager().UpgradeGuild(c.session.Character.CharUuid); g != nil {
			return c.Send(protocol.EncodeNotifyUpdateGuild(g))
		}
		return nil

	case 71: // RequestTransferTeamCoin (DEFERRED)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		return c.Send(protocol.EncodeSystemTip("Tính năng này chưa được mở."))

	case protocol.MsgRequestGuildGift: // 70 (daily guild gift)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		now := uint32(time.Now().Unix())
		giftTime, isNew := game.GetGlobalGuildManager().ClaimGuildGift(c.session.Character.CharUuid, now)
		if giftTime == 0 {
			return nil
		}
		frames := [][]byte{protocol.EncodeNotifyGuildGiftTime(giftTime)}
		if isNew {
			rewards := []game.GrantedReward{{Kind: "silver", Quantity: 500}}
			frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)...)
		} else {
			frames = append(frames, protocol.EncodeSystemTip("Hôm nay bạn đã nhận quà quân đoàn rồi!"))
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestGuildOp: // 655
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		var opType, param int32
		if len(body) >= 8 {
			r := protocol.NewReader(body)
			opType, _ = r.GetI32()
			param, _ = r.GetI32()
		} else if len(body) >= 5 {
			r := protocol.NewReader(body)
			b, _ := r.GetU8()
			opType = int32(b)
			param, _ = r.GetI32()
		}
		if g := game.GetGlobalGuildManager().SetGuildOp(c.session.Character.CharUuid, opType, param); g != nil {
			return c.Send(protocol.EncodeNotifyUpdateGuild(g))
		}
		if g := game.GetGlobalGuildManager().GetByChar(c.session.Character.CharUuid); g != nil {
			return c.Send(protocol.EncodeNotifyUpdateGuild(g))
		}
		return nil

	case protocol.MsgRequestResearchGuildSkill: // 672
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		var skillID uint32
		if len(body) >= 4 {
			r := protocol.NewReader(body)
			skillID, _ = r.GetU32()
		}
		if g, _, ok := game.GetGlobalGuildManager().ResearchGuildSkill(c.session.Character.CharUuid, skillID); ok && g != nil {
			return c.SendMulti(
				protocol.EncodeNotifyGuildSkillInfo(g.Skills),
				protocol.EncodeNotifyUpdateGuild(g),
			)
		}
		return c.Send(protocol.EncodeSystemTip("Không đủ quỹ quân đoàn hoặc không có quyền nghiên cứu!"))

	case protocol.MsgRequestBonfireOpen: // 354
		cnt := game.GetGlobalGuildManager().GetBonfireCount()
		return c.SendMulti(
			protocol.EncodeNotifyBonfireInfo(cnt, 0, 0),
			protocol.EncodeNotifyBonfireDone(cnt/10),
		)

	case protocol.MsgRequestBonfireClose: // 355
		return nil

	case protocol.MsgRequestGuildBossOpen: // 323
		return c.Send(protocol.EncodeNotifyGuildBossInfo(true, uint32(time.Now().Unix())))

	case protocol.MsgRequestGuildBossAttack: // 324
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		ch := c.session.Character
		c.store.AddCurrency(ch.CharID, 0, 10, 500)
		return c.SendMulti(
			protocol.EncodeNotifyGuildBossInfo(true, uint32(time.Now().Unix())),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip("Khiêu chiến Boss Quân Đoàn thành công (+10 Xu khóa, +500 Bạc)!"),
		)

	case protocol.MsgRequestMysteriousStore: // 256
		if c.session == nil {
			return nil
		}
		now := uint32(time.Now().Unix())
		if len(c.mystGoods) == 0 || now-c.mystLast >= 1800 {
			c.mystLast = now
			c.mystGoods = []protocol.StoreGoodWire{
				{GoodID: 1, ItemID: 8000111, LeftCount: 10, Price: 5000, CoinType: 3, OriginPrice: 10000},
				{GoodID: 2, ItemID: 3000148, LeftCount: 20, Price: 500, CoinType: 3, OriginPrice: 1000},
				{GoodID: 3, ItemID: 3000056, LeftCount: 50, Price: 200, CoinType: 3, OriginPrice: 400},
				{GoodID: 4, ItemID: 3700008, LeftCount: 20, Price: 300, CoinType: 2, OriginPrice: 600},
				{GoodID: 5, ItemID: 4400010, LeftCount: 10, Price: 500, CoinType: 2, OriginPrice: 1000},
				{GoodID: 6, ItemID: 2600008, LeftCount: 1, Price: 1000, CoinType: 2, OriginPrice: 2000},
			}
		}
		return c.Send(protocol.EncodeNotifyStoreMerchandise(1, c.mystLast, 1, c.mystGoods))

	case protocol.MsgBuyMysteriousStore: // 258
		if c.session == nil || len(body) < 6 {
			return nil
		}
		r := protocol.NewReader(body)
		storeType, _ := r.GetU16()
		pos, _ := r.GetU16()
		qty, _ := r.GetU16()
		if int(pos) >= len(c.mystGoods) || qty == 0 {
			return nil
		}
		good := &c.mystGoods[pos]
		if qty > good.LeftCount {
			qty = good.LeftCount
		}
		if qty == 0 {
			return nil
		}
		totalPrice := int32(good.Price) * int32(qty)
		charID := c.session.CharID
		var currName string
		switch good.CoinType {
		case 1:
			currName = "cash"
		case 2:
			currName = "silver"
		case 3:
			currName = "golden"
		default:
			currName = "silver"
		}
		if err := c.store.DeductCurrency(charID, currName, totalPrice); err != nil {
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		good.LeftCount -= qty
		rewards := []game.GrantedReward{{Kind: "item", ID: good.ItemID, Quantity: int32(qty)}}
		frames := c.grantRewardsFrames(charID, rewards, 0, 0, "", 0, false)
		frames = append(frames, protocol.EncodeConfirmStorePurchase(storeType, pos, good))
		return c.SendMulti(frames...)

	case 259: // MysticalShop buy_mystical(tank_id u32, kind u32)
		if c.session == nil || c.session.Character == nil || len(body) < 8 {
			return nil
		}
		r := protocol.NewReader(body)
		tankID, _ := r.GetU32()
		kind, _ := r.GetU32()
		var cost int32
		var rewards []game.GrantedReward
		switch kind {
		case 1, 2:
			cost = 10000
			rewards = []game.GrantedReward{{Kind: "tank", ID: tankID, Quantity: 1}}
		case 3:
			cost = 8000
			skinID := uint32(2900000 + (tankID%1000)*100 + 13)
			rewards = []game.GrantedReward{{Kind: "item", ID: skinID, Quantity: 1}}
		case 4:
			cost = 2000
			skinID := uint32(2900000 + (tankID%1000)*100 + 12)
			rewards = []game.GrantedReward{{Kind: "item", ID: skinID, Quantity: 1}}
		default:
			return nil
		}
		if err := c.store.DeductCurrency(c.session.CharID, "cash", cost); err != nil {
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		frames := c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)
		frames = append(frames, protocol.EncodeSystemTip("Mua vật phẩm Cửa Hàng Thần Bí thành công!"))
		return c.SendMulti(frames...)

	case protocol.MsgRequestExpStart: // 376
		if c.session == nil || c.session.Character == nil || len(body) < 16 {
			return nil
		}
		r := protocol.NewReader(body)
		group, _ := r.GetU32()
		if group >= 1 && group <= 3 {
			idx := int(group - 1)
			c.expTimes[idx] = uint32(time.Now().Unix()) + 300
			for i := 0; i < 3; i++ {
				tid, _ := r.GetU32()
				c.expTanks[idx*3+i] = tid
			}
			c.store.SetExpeditionState(c.session.CharID, c.expTimes, c.expTanks)
		}
		return c.Send(protocol.EncodeNotifyExpeditionInfo(c.expTimes, c.expTanks, true, uint32(time.Now().Unix()), uint32(len(c.session.Character.Tanks))))

	case protocol.MsgRequestExpClaim: // 377
		if c.session == nil || c.session.Character == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		group, _ := r.GetU32()
		var frames [][]byte
		if group >= 1 && group <= 3 {
			idx := int(group - 1)
			c.expTimes[idx] = 0
			for i := 0; i < 3; i++ {
				c.expTanks[idx*3+i] = 0
			}
			c.store.SetExpeditionState(c.session.CharID, c.expTimes, c.expTanks)
			rewards := []game.GrantedReward{
				{Kind: "currency", CurrName: "silver", Quantity: 5000},
				{Kind: "item", ID: 3000056, Quantity: 10},
			}
			frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)...)
		}
		frames = append(frames, protocol.EncodeNotifyExpeditionInfo(c.expTimes, c.expTanks, true, uint32(time.Now().Unix()), uint32(len(c.session.Character.Tanks))))
		return c.SendMulti(frames...)

	case protocol.MsgRequestExpCancel: // 378
		if c.session == nil || c.session.Character == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		group, _ := r.GetU32()
		if group >= 1 && group <= 3 {
			idx := int(group - 1)
			c.expTimes[idx] = 0
			for i := 0; i < 3; i++ {
				c.expTanks[idx*3+i] = 0
			}
			c.store.SetExpeditionState(c.session.CharID, c.expTimes, c.expTanks)
		}
		return c.Send(protocol.EncodeNotifyExpeditionInfo(c.expTimes, c.expTanks, true, uint32(time.Now().Unix()), uint32(len(c.session.Character.Tanks))))

	case protocol.MsgRequestMPApplyList: // 716
		if c.session == nil {
			return nil
		}
		applies := c.master().GetApplies(c.session.CharID)
		briefs := make([]protocol.BuddyBrief, 0, len(applies))
		for _, ap := range applies {
			if fc := c.store.GetCharacterByUUID(ap.FromUUID); fc != nil {
				briefs = append(briefs, c.buildBuddyBrief(fc))
			} else {
				briefs = append(briefs, protocol.BuddyBrief{AccountID: ap.FromID, CharUUID: ap.FromUUID, Name: ap.FromName})
			}
		}
		return c.Send(protocol.EncodeNotifyMPApplyList(briefs))

	case protocol.MsgRequestMPApply: // 708
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetUUID, _ := r.GetUTF8()
		applyType, _ := r.GetU32()
		target := c.store.GetCharacterByUUID(targetUUID)
		if target == nil || target.CharID == c.session.CharID {
			log.Printf("[master] apply target not found: %s", targetUUID)
			return nil
		}
		self := c.store.GetCharacter(c.session.CharID)
		if self == nil {
			return nil
		}
		if c.master().AddApply(target.CharID, game.MasterApply{
			FromID: self.CharID, FromUUID: self.CharUuid, FromName: self.Name, ApplyType: applyType,
		}) {
			if c.broadcast != nil {
				sb := c.buildBuddyBrief(self)
				c.broadcast.SendTo(target.CharID, protocol.EncodeNotifyReceiveMPApply(&sb, applyType))
			}
		}
		return c.Send(protocol.EncodeNotifyMasterPrenticeInfo(c.buildMPBriefs(self.CharID)))

	case protocol.MsgRequestMPApprove: // 709
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		fromUUID, _ := r.GetUTF8()
		self := c.store.GetCharacter(c.session.CharID)
		fromChar := c.store.GetCharacterByUUID(fromUUID)
		relSelf, relFrom := c.master().Approve(self, fromUUID, fromChar)
		if relSelf == nil {
			return nil
		}
		wSelf := protocol.MasterPrenticeBriefWire{
			Identity: relSelf.Identity, Brief: c.buildBuddyBrief(fromChar), Amity: relSelf.Amity, Charge: relSelf.Charge,
		}
		if relFrom != nil && c.broadcast != nil {
			wFrom := protocol.MasterPrenticeBriefWire{
				Identity: relFrom.Identity, Brief: c.buildBuddyBrief(self), Amity: relFrom.Amity, Charge: relFrom.Charge,
			}
			c.broadcast.SendTo(fromChar.CharID, protocol.EncodeNotifyMPRelationCreated(&wFrom))
		}
		return c.SendMulti(
			protocol.EncodeNotifyMPRelationCreated(&wSelf),
			protocol.EncodeNotifyMPQuestList(fromChar.CharUuid, c.master().GetQuests(self.CharID, fromChar.CharUuid)),
		)

	case protocol.MsgRequestMPReject: // 710
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		fromUUID, _ := r.GetUTF8()
		c.master().Reject(c.session.CharID, fromUUID)
		return nil

	case protocol.MsgRequestMPDelete: // 712
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		relType, _ := r.GetU32()
		targetUUID, _ := r.GetUTF8()
		self := c.store.GetCharacter(c.session.CharID)
		tc := c.store.GetCharacterByUUID(targetUUID)
		var tcID uint32
		var selfUUID string
		if tc != nil {
			tcID = tc.CharID
		}
		if self != nil {
			selfUUID = self.CharUuid
		}
		c.master().Delete(c.session.CharID, targetUUID, selfUUID, tcID)
		if tcID > 0 && selfUUID != "" && c.broadcast != nil {
			c.broadcast.SendTo(tcID, protocol.EncodeNotifyMPRemove(relType, selfUUID))
		}
		return c.Send(protocol.EncodeNotifyMPRemove(relType, targetUUID))

	case protocol.MsgRequestMPAward: // 713
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		targetUUID, _ := r.GetUTF8()
		questID, _ := r.GetU32()
		q := c.master().ClaimQuest(c.session.CharID, targetUUID, questID)
		c.store.AddCurrency(c.session.CharID, 0, 0, 1000)
		ch := c.store.GetCharacter(c.session.CharID)
		return c.SendMulti(
			protocol.EncodeNotifyMPQuestInfo(targetUUID, q),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
		)

	// === Helper / Pet (156..170) ===
	case protocol.MsgRequestHelperLevelUp: // 156
		if c.session == nil || len(body) < 6 {
			return nil
		}
		r := protocol.NewReader(body)
		slot, _ := r.GetI16()
		matSlotU32, _ := r.GetU32()
		if c.store.HelperOp(c.session.CharID, slot, 1, []int16{int16(matSlotU32)}) {
			var frames [][]byte
			frames = append(frames, c.encodeItemListFrames(5, 1)...)
			frames = append(frames, c.encodeItemListFrames(3, 1)...)
			return c.SendMulti(frames...)
		}
		return nil

	case protocol.MsgRequestHelperStth: // 157
		if c.session == nil || len(body) < 2 {
			return nil
		}
		r := protocol.NewReader(body)
		slot, _ := r.GetI16()
		if c.store.HelperUpgrade(c.session.CharID, slot, 2, nil, c.itemCatalog) {
			var frames [][]byte
			frames = append(frames, c.encodeItemListFrames(5, 1)...)
			frames = append(frames, c.encodeItemListFrames(3, 1)...)
			if ch := c.store.GetCharacter(c.session.CharID); ch != nil {
				frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
					Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver,
				}))
			}
			return c.SendMulti(frames...)
		}
		return nil

	case protocol.MsgRequestHelperStar: // 158
		if c.session == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		slot, _ := r.GetI16()
		cnt, _ := r.GetU16()
		var mats []int16
		for i := uint16(0); i < cnt; i++ {
			ms, err := r.GetI16()
			if err != nil {
				break
			}
			mats = append(mats, ms)
		}
		if c.store.HelperUpgrade(c.session.CharID, slot, 3, mats, c.itemCatalog) {
			var frames [][]byte
			frames = append(frames, c.encodeItemListFrames(5, 1)...)
			frames = append(frames, c.encodeItemListFrames(3, 1)...)
			if ch := c.store.GetCharacter(c.session.CharID); ch != nil {
				frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
					Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver,
				}))
			}
			return c.SendMulti(frames...)
		}
		return nil

	case protocol.MsgRequestHelperTransfer: // 159
		if c.session == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		slotA, _ := r.GetI16()
		slotB, _ := r.GetI16()
		if c.store.TransferHelperSlots(c.session.CharID, slotA, slotB) {
			return c.SendMulti(c.encodeItemListFrames(5, 1)...)
		}
		return nil

	case protocol.MsgRequestHelperDismantle: // 162
		if c.session == nil || len(body) < 6 {
			return nil
		}
		r := protocol.NewReader(body)
		cont, _ := r.GetU32()
		cnt, _ := r.GetU16()
		if cont != 5 {
			return nil
		}
		var slots []int16
		for i := uint16(0); i < cnt; i++ {
			sl, err := r.GetI16()
			if err != nil {
				break
			}
			slots = append(slots, sl)
		}
		dismantled := c.store.DismantleHelperSlots(c.session.CharID, slots)
		if len(dismantled) > 0 {
			var rawRewards []game.GrantedReward
			for idx, pet := range dismantled {
				lv := int32(pet.Level)
				if lv <= 0 {
					lv = 1
				}
				// Level-up chip (3700001..3700008): tier and modest count scale with pet level
				chipTier := uint32(1)
				chipQty := int32(1)
				switch {
				case lv >= 70:
					chipTier = 8
					chipQty = 4 + int32((idx+int(lv))%3) // 4..6
				case lv >= 50:
					chipTier = 6 + uint32(lv%2)          // 6..7
					chipQty = 3 + int32((idx+int(lv))%3) // 3..5
				case lv >= 30:
					chipTier = 5
					chipQty = 2 + int32((idx+int(lv))%3) // 2..4
				case lv >= 15:
					chipTier = 3 + uint32(lv%2)          // 3..4
					chipQty = 2 + int32((idx+int(lv))%2) // 2..3
				default:
					chipTier = 1 + uint32(lv/8)          // 1..2
					chipQty = 1 + int32((idx+int(lv))%2) // 1..2
				}
				rawRewards = append(rawRewards, game.GrantedReward{Kind: "item", ID: 3700000 + chipTier, Quantity: chipQty})

				// Star-up shards (Mảnh lõi No.1..10: 4020001..4020010), 1 tier below pet's max star tier
				starTier := uint32(1 + int(pet.Rank)/2)
				if starTier > 10 {
					starTier = 10
				}
				shardQty := int32(3 + ((int(pet.SlotNo) + idx + int(pet.Level)) % 3)) // 3..5 mảnh
				rawRewards = append(rawRewards, game.GrantedReward{Kind: "item", ID: 4020000 + starTier, Quantity: shardQty})

				// ~15% chance to drop 1 full Lõi vạn năng of that tier (4400001..4400010)
				if (time.Now().UnixNano()+int64(idx*37)+int64(pet.SlotNo*13))%100 < 15 {
					rawRewards = append(rawRewards, game.GrantedReward{Kind: "item", ID: 4400000 + starTier, Quantity: 1})
				}
				// Special pets noted in helper.json also drop Mảnh AI loại H1..H8 (4030001..4030008)
				if c.itemCatalog != nil {
					if rule, ok := c.itemCatalog.HelperDismantle[pet.TemplateID]; ok {
						qty := rule.MinQty
						if rule.MaxQty > rule.MinQty {
							spread := int64(rule.MaxQty - rule.MinQty + 1)
							qty += int32((time.Now().UnixNano() + int64(idx*53) + int64(pet.SlotNo*19)) % spread)
						}
						if qty > 0 {
							rawRewards = append(rawRewards, game.GrantedReward{Kind: "item", ID: rule.ItemID, Quantity: qty})
						}
					}
				}
			}
			rewards := mergeGrantedRewards(rawRewards)
			frames := c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)
			frames = append(frames, c.encodeItemListFrames(5, 1)...)
			return c.SendMulti(frames...)
		}
		return nil

	case protocol.MsgRequestHelperEquip: // 166
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		uuid, _ := r.GetUTF8()
		c.store.SetEquippedPet(c.session.CharID, uuid)
		return c.Send(protocol.EncodeNotifyBattleBooster(uuid))

	case protocol.MsgRequestLuckRoll: // 161 (Mystic Ball Roulette + Bag Luck kind=13)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		kind := uint32(1)
		ten := false
		if len(body) >= 4 {
			r := protocol.NewReader(body)
			if k, err := r.GetU32(); err == nil {
				if k == 1 || k == 3 || k == 13 {
					kind = k
				}
			}
			if b, err := r.GetU8(); err == nil && b == 1 {
				ten = true
			}
		}
		cost := int32(1)
		rollKind := kind
		needItemID := uint32(2600004) // Bóng Thần Bí
		if kind == 3 {
			cost = 10
		} else if kind == 13 {
			needItemID = 2003170 // Vé May Mắn (LUCK_ITEM)
			rollKind = 1
			if ten {
				cost = 10
			}
		}
		// Check and consume required ticket/ball in cont=2
		have := int32(0)
		var ballSlot int16 = -1
		for _, it := range c.store.GetPlayerItems(c.session.CharID, 2) {
			if it.TemplateID == needItemID && it.Count > 0 {
				have += it.Count
				if ballSlot < 0 {
					ballSlot = it.SlotNo
				}
			}
		}
		if have < cost || ballSlot < 0 {
			if kind == 13 {
				return c.Send(protocol.EncodeSystemTip("Vé May Mắn không đủ"))
			}
			return c.Send(protocol.EncodeSystemTip("Bóng Thần Bí không đủ"))
		}
		remUUID, rem := c.store.RemoveItem(c.session.CharID, 2, ballSlot, cost)
		var slot game.WheelSlot
		var ok bool
		if c.itemCatalog != nil {
			slot, ok = c.itemCatalog.RollWheelSlot(rollKind)
		}
		if !ok {
			slot = game.WheelSlot{SlotID: 4, ItemID: 3000001, Count: 5}
		}
		recordRouletteWinner(kind, c.session.Character.Name, slot.SlotID, uint32(slot.Count))
		// Send 1107 (rolled slot ID) so wheel slows down and stops at slot.SlotID
		rw := protocol.NewWriter()
		rw.PutU32(slot.SlotID)
		luckStage, luckSpins, luckReward := c.store.AddLuckSpins(c.session.CharID, uint32(cost))
		frames := [][]byte{
			protocol.BuildFrame(1107, 0, rw.Bytes()),
			protocol.EncodeNotifyStageInfo(luckStage, luckReward, 0, 0, 0, 0, luckSpins),
		}
		rewards := []game.GrantedReward{{Kind: "item", ID: slot.ItemID, Quantity: slot.Count}}
		frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 2, ballSlot, remUUID, rem, false)...)
		frames = append(frames, c.encodeItemListFrames(2, 1)...)
		return c.SendMulti(frames...)

	case 554: // Roulette recent winners list -> reply 1515
		if c.session == nil {
			return nil
		}
		kind := uint32(1)
		if len(body) >= 4 {
			r := protocol.NewReader(body)
			if k, err := r.GetU32(); err == nil {
				kind = k
			}
		}
		winners := getRouletteWinners(kind)
		lw := protocol.NewWriter()
		lw.PutU32(kind)
		lw.PutU16(uint16(len(winners)))
		for _, w := range winners {
			lw.PutUTF8(w.name)
			lw.PutU32(w.rollID)
			lw.PutU32(w.count)
			lw.PutU32(w.ts)
		}
		return c.Send(protocol.BuildFrame(1515, 0, lw.Bytes()))

	case protocol.MsgRequestSelectAward: // 170
		if c.session == nil || len(body) < 14 {
			return nil
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32()
		slot, _ := r.GetI16()
		cnt, _ := r.GetU32()
		pick, _ := r.GetU32()
		if cnt == 0 {
			cnt = 1
		}
		remUUID, rem := c.store.RemoveItem(c.session.CharID, 2, slot, int32(cnt))
		if pick == 0 {
			pick = 3000148
		}
		rewards := []game.GrantedReward{{Kind: "item", ID: pick, Quantity: int32(cnt)}}
		frames := c.grantRewardsFrames(c.session.CharID, rewards, 2, slot, remUUID, rem, true)
		return c.SendMulti(frames...)

	// === Skin, Halo & Skin Chip (207, 210, 212, 213) ===
	case protocol.MsgRequestChangeSkin: // 207
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		tankUUID, _ := r.GetUTF8()
		skinUUID, _ := r.GetUTF8()
		_, _ = r.GetU8() // m_contType
		var externalID uint32
		if strings.HasPrefix(skinUUID, "level-look:") {
			var lvlExt uint32
			if _, err := fmt.Sscanf(strings.TrimPrefix(skinUUID, "level-look:"), "%d", &lvlExt); err != nil || lvlExt == 0 {
				return c.Send(protocol.EncodeSystemTip("Ngoại hình theo cấp không hợp lệ."))
			}
			externalID = lvlExt
		} else if skinUUID != "" {
			var foundItem bool
			for _, it := range c.store.GetPlayerItems(c.session.CharID, 6) {
				if it.ItemUuid == skinUUID {
					foundItem = true
					externalID = game.SkinExternalID(it.TemplateID)
					if externalID == 0 {
						externalID = it.TemplateID
					}
					break
				}
			}
			if !foundItem {
				return c.Send(protocol.EncodeSystemTip("Không tìm thấy ngoại trang trong túi."))
			}
		}
		t := c.store.ChangeTankSkinOrHalo(c.session.CharID, tankUUID, &externalID, nil)
		if t == nil {
			return c.Send(protocol.EncodeSystemTip("Không tìm thấy xe tăng để đổi ngoại hình."))
		}
		// Client expects MsgNotifyTankUpdate (1151) with m_opType = 10 for skin equip updates.
		if err := c.Send(protocol.EncodeUpdateTankInstance(toProtocolTank(t), 10)); err != nil {
			return err
		}
		c.syncRoomTankAppearance(t)
		return nil

	case protocol.MsgRequestUseTankHalo: // 210
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		tankUUID, _ := r.GetUTF8()
		haloID, _ := r.GetU32()
		t := c.store.ChangeTankSkinOrHalo(c.session.CharID, tankUUID, nil, &haloID)
		if t == nil {
			return c.Send(protocol.EncodeNotifyUseTankHaloResult(0, tankUUID, haloID))
		}
		if err := c.Send(protocol.EncodeNotifyUseTankHaloResult(1, tankUUID, haloID)); err != nil {
			return err
		}
		c.syncRoomTankAppearance(t)
		return nil

	case protocol.MsgRequestBuySkinChip: // 212
		if c.session == nil || c.session.Character == nil || len(body) < 9 {
			return nil
		}
		r := protocol.NewReader(body)
		batch, _ := r.GetU8()
		skinID, _ := r.GetU32()
		coinType, _ := r.GetU32()
		var addCount uint32 = 1
		var cost int32 = 10
		if batch == 1 {
			addCount = 10
			cost = 90
		}
		curr := "golden"
		if coinType == 1 {
			curr = "cash"
		}
		if err := c.store.DeductCurrency(c.session.CharID, curr, cost); err != nil {
			return c.SendMulti(
				protocol.EncodeNotifySkinChipResult(0, skinID, 0),
				protocol.EncodeSystemTip(err.Error()),
			)
		}
		schedule := c.store.AddSkinChip(c.session.CharID, skinID, addCount)
		ch := c.session.Character
		return c.SendMulti(
			protocol.EncodeNotifySkinChipResult(1, skinID, schedule),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
		)

	case protocol.MsgRequestGetTankSkin: // 213
		if c.session == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		skinID, _ := r.GetU32()
		if !c.store.ConsumeSkinChip(c.session.CharID, skinID) {
			return c.SendMulti(
				protocol.EncodeNotifyGetTankSkinResult(0, skinID),
				protocol.EncodeSystemTip("Chưa đủ mảnh để nhận Skin!"),
			)
		}
		rewards := []game.GrantedReward{{Kind: "item", ID: skinID, Quantity: 1}}
		frames := c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)
		frames = append(frames, protocol.EncodeNotifyGetTankSkinResult(1, skinID))
		return c.SendMulti(frames...)

	// === Character & Bag Utilities (75, 78, 87, 163, 202, 209, 252, 429) ===
	case protocol.MsgRequestChangeName: // 75
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		newName, _ := r.GetUTF8()
		if err := c.store.RenameCharacter(c.session.CharID, newName); err != nil {
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		return c.Send(protocol.EncodeSystemTip("Đổi tên thành công! Đăng nhập lại để thấy tên mới."))

	case protocol.MsgRequestBuyThew: // 78
		if c.session == nil {
			return nil
		}
		newThew, thewBuy, err := c.store.BuyThew(c.session.CharID)
		if err != nil {
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		ch := c.session.Character
		return c.SendMulti(
			protocol.EncodeNotifyThew(newThew, thewBuy, 0),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip("Đã mua +200 Thể lực!"),
		)

	case protocol.MsgGmCommand: // 62
		if c.session == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		cmd, _ := r.GetUTF8()
		msg, _ := c.store.ApplyGMCommand(c.session.CharID, cmd)
		return c.Send(protocol.EncodeSystemTip(msg))

	case protocol.MsgRequestProtectPwdOp: // 87
		if c.session == nil || len(body) < 8 {
			return nil
		}
		r := protocol.NewReader(body)
		opType, err := r.GetU32()
		if err != nil {
			return nil
		}
		pwd, _ := r.GetUTF8()
		pwdChange, _ := r.GetUTF8()
		charID := c.session.CharID
		switch opType {
		case 1: // Unlock
			ok := c.store.VerifyProtectPwd(charID, pwd)
			return c.Send(protocol.EncodeNotifyProtectPwdOpResult(1, ok))
		case 2: // Sync protect info
			hasPwd, ticket := c.store.GetProtectPwdInfo(charID)
			return c.Send(protocol.EncodeNotifyCharProtectInfo(hasPwd, ticket))
		case 3: // Set initial secondary password
			ok := c.store.SetProtectPwd(charID, pwd)
			hasPwd, ticket := c.store.GetProtectPwdInfo(charID)
			return c.SendMulti(
				protocol.EncodeNotifyProtectPwdOpResult(3, ok),
				protocol.EncodeNotifyCharProtectInfo(hasPwd, ticket),
			)
		case 4: // Cancel pending delete
			ok := c.store.CancelDeleteProtectPwd(charID)
			hasPwd, ticket := c.store.GetProtectPwdInfo(charID)
			return c.SendMulti(
				protocol.EncodeNotifyProtectPwdOpResult(4, ok),
				protocol.EncodeNotifyCharProtectInfo(hasPwd, ticket),
			)
		case 5: // Request delete (7 days)
			_, ok := c.store.RequestDeleteProtectPwd(charID)
			hasPwd, ticket := c.store.GetProtectPwdInfo(charID)
			return c.SendMulti(
				protocol.EncodeNotifyProtectPwdOpResult(5, ok),
				protocol.EncodeNotifyCharProtectInfo(hasPwd, ticket),
			)
		case 6: // Change password
			ok := c.store.ChangeProtectPwd(charID, pwd, pwdChange)
			hasPwd, ticket := c.store.GetProtectPwdInfo(charID)
			return c.SendMulti(
				protocol.EncodeNotifyProtectPwdOpResult(6, ok),
				protocol.EncodeNotifyCharProtectInfo(hasPwd, ticket),
			)
		case 7: // Re-lock secondary password
			hasPwd, ticket := c.store.GetProtectPwdInfo(charID)
			return c.SendMulti(
				protocol.EncodeNotifyProtectPwdOpResult(7, hasPwd == 1),
				protocol.EncodeNotifyCharProtectInfo(hasPwd, ticket),
			)
		}
		return nil

	case protocol.MsgRequestExpandContainer: // 163
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		newCap, err := c.store.ExpandBag(c.session.CharID, 10000)
		if err != nil {
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		ch := c.session.Character
		frames := c.encodeItemListFrames(2, 1)
		frames = append(frames,
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip(fmt.Sprintf("Đã mở rộng túi đồ lên %d ô!", newCap)),
		)
		return c.SendMulti(frames...)

	case protocol.MsgRequestHireTank: // 202
		if c.session == nil || c.session.Character == nil || len(body) < 20 {
			return nil
		}
		r := protocol.NewReader(body)
		tankID, _ := r.GetU32()
		level, _ := r.GetU32()
		hours, _ := r.GetU32()
		coinType, _ := r.GetU32()
		price, _ := r.GetU32()
		vipFree, _ := r.GetU8()
		curr := "silver"
		switch coinType {
		case 1:
			curr = "cash"
		case 2:
			curr = "silver"
		case 3:
			curr = "golden"
		}
		ch := c.session.Character
		if vipFree == 1 && ch.VipLevel > 0 {
			price = 0
		}
		if price > 0 {
			if err := c.store.DeductCurrency(c.session.CharID, curr, int32(price)); err != nil {
				return c.Send(protocol.EncodeSystemTip(err.Error()))
			}
		}
		if _, ok := c.store.HireTank(c.session.CharID, tankID, level, hours); !ok {
			return c.Send(protocol.EncodeSystemTip("Thuê tank thất bại!"))
		}
		frames := c.encodeTankListFrames(1, 0)
		frames = append(frames,
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip("Thuê tank thành công!"),
		)
		return c.SendMulti(frames...)

	case protocol.MsgRequestPresentHire: // 209
		if c.session == nil || c.session.Character == nil || len(body) < 18 {
			return nil
		}
		r := protocol.NewReader(body)
		tankID, _ := r.GetU32()
		level, _ := r.GetU32()
		hours, _ := r.GetU32()
		price, _ := r.GetU32()
		receiver, _ := r.GetUTF8()
		ch := c.session.Character
		target := c.store.GetCharacterByName(strings.TrimSpace(receiver))
		if target == nil || target.CharID == ch.CharID {
			return c.Send(protocol.EncodeSystemTip("Không tìm thấy người nhận hợp lệ!"))
		}
		if price > 0 {
			if err := c.store.DeductCurrency(ch.CharID, "cash", int32(price)); err != nil {
				return c.Send(protocol.EncodeSystemTip(err.Error()))
			}
		}
		hired, ok := c.store.HireTank(target.CharID, tankID, level, hours)
		if !ok {
			return c.Send(protocol.EncodeSystemTip("Tặng thuê tank thất bại!"))
		}
		if c.broadcast != nil {
			c.broadcast.SendTo(target.CharID, protocol.EncodeNotifyReceivePresentHireTank(ch.Name, tankID, uint32(hired.TankLevel), hired.ExistTime))
		}
		return c.SendMulti(
			protocol.EncodeNotifyPresentHireTankOK(tankID, uint32(hired.TankLevel), hired.ExistTime),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip(fmt.Sprintf("Đã tặng thuê tank cho %s!", target.Name)),
		)

	case protocol.MsgRequestPresentGoods: // 252
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		goodsID, _ := r.GetU32()
		price, _ := r.GetI32()
		cnt, _ := r.GetU16()
		recvName, _ := r.GetUTF8()
		text, _ := r.GetUTF8()
		if cnt == 0 {
			cnt = 1
		}
		target := c.store.GetCharacterByName(strings.TrimSpace(recvName))
		if target == nil {
			return c.Send(protocol.EncodeRejectGoodsBuy())
		}
		if err := c.store.DeductCurrency(c.session.CharID, "cash", price*int32(cnt)); err != nil {
			return c.Send(protocol.EncodeRejectGoodsBuy())
		}
		if c.mailMgr != nil {
			c.mailMgr.SendGiftMail(target.CharID, "Quà từ "+c.session.Character.Name, text, []game.GrantedReward{{Kind: "item", ID: goodsID, Quantity: int32(cnt)}})
			c.broadcast.SendTo(target.CharID, protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(target.CharID)))
		}
		ch := c.session.Character
		return c.SendMulti(
			protocol.EncodeNotifyBuyGoodsOk(0, goodsID),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
		)

	case protocol.MsgRequestChangeHonor: // 429
		if c.session == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		honorID, _ := r.GetU32()
		c.store.SetEquippedHonor(c.session.CharID, honorID)
		return c.Send(protocol.EncodeSystemTip("Đã cập nhật danh hiệu!"))

	// === Extended Guild & League (76, 77, 320-322, 567, 654, 664, 668-671, 673-674, 778) ===
	case protocol.MsgRequestChangeTeamName: // 76
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			newName, _ := r.GetUTF8()
			tid, _ := r.GetU32()
			if g := game.GetGlobalGuildManager().RenameTeam(c.session.Character.CharUuid, tid, newName); g != nil {
				return c.sendFullGuildState(g, c.session.Character.CharUuid)
			}
		}
		return nil

	case protocol.MsgRequestChangeGuildName: // 77
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			newName, _ := r.GetUTF8()
			if g := game.GetGlobalGuildManager().RenameGuild(c.session.Character.CharUuid, newName); g != nil {
				return c.sendFullGuildState(g, c.session.Character.CharUuid)
			}
		}
		return nil

	case protocol.MsgRequestChangePost: // 654
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			targetUUID, _ := r.GetUTF8()
			post, _ := r.GetI32()
			tid, _ := r.GetU32()
			if g := game.GetGlobalGuildManager().ChangePost(c.session.Character.CharUuid, targetUUID, post, tid); g != nil {
				return c.sendFullGuildState(g, c.session.Character.CharUuid)
			}
		}
		return nil

	case 668: // RequestMoveMember
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			_, _ = r.GetU32() // origTeamId
			origUUID, _ := r.GetUTF8()
			destTeamID, _ := r.GetU32()
			destUUID, _ := r.GetUTF8()
			g, err := game.GetGlobalGuildManager().MoveMember(c.session.Character.CharUuid, origUUID, destTeamID, destUUID)
			if err != nil {
				return c.Send(protocol.EncodeSystemTip(err.Error()))
			}
			return c.sendFullGuildState(g, c.session.Character.CharUuid)
		}
		return nil

	case 669: // RequestInviteMember (invite guild member to another team)
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			tid, _ := r.GetU32()
			targetUUID, _ := r.GetUTF8()
			gm := game.GetGlobalGuildManager()
			g := gm.GetByChar(c.session.Character.CharUuid)
			target := c.store.GetCharacterByUUID(targetUUID)
			teamName, validTeam := findGuildTeamName(g, tid)
			if g != nil && target != nil && g.Members[target.CharUuid] != nil && validTeam && c.broadcast.Has(target.CharID) {
				gm.CreateInvite(target.CharUuid, g.ID, tid, c.session.Character.CharUuid)
				iw := protocol.NewWriter()
				iw.PutUTF8(c.session.Character.Name)
				iw.PutUTF8(c.session.Character.CharUuid)
				iw.PutU32(tid)
				iw.PutUTF8(teamName)
				c.broadcast.SendTo(target.CharID, protocol.BuildFrame(1830, 0, iw.Bytes()))
				return c.Send(protocol.EncodeSystemTip("Đã gửi lời mời chuyển tiểu đội."))
			}
			return c.Send(protocol.EncodeSystemTip("Thành viên hiện đang offline."))
		}
		return nil

	case 670: // AcceptChangeTeam
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			tid, _ := r.GetU32()
			_, _ = r.GetUTF8()
			gm := game.GetGlobalGuildManager()
			curGuild := gm.GetByChar(c.session.Character.CharUuid)
			if curGuild == nil {
				return nil
			}
			if !gm.ConsumeInvite(c.session.Character.CharUuid, curGuild.ID, tid) {
				return c.Send(protocol.EncodeSystemTip("Lời mời chuyển tiểu đội không hợp lệ hoặc đã hết hạn."))
			}
			g, err := gm.MoveMember(c.session.Character.CharUuid, c.session.Character.CharUuid, tid, "")
			if err != nil {
				return c.Send(protocol.EncodeSystemTip(err.Error()))
			}
			return c.sendFullGuildState(g, c.session.Character.CharUuid)
		}
		return nil

	case 778: // RequestGuildInvite (invite a player into the guild)
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			targetName, _ := r.GetUTF8()
			tid, _ := r.GetU32()
			gm := game.GetGlobalGuildManager()
			g := gm.GetByChar(c.session.Character.CharUuid)
			target := c.store.GetCharacterByName(strings.TrimSpace(targetName))
			if target == nil {
				target = c.store.GetCharacterByUUID(strings.TrimSpace(targetName))
			}
			if g == nil {
				return nil
			}
			if target == nil || !c.broadcast.Has(target.CharID) {
				return c.Send(protocol.EncodeSystemTip("Người chơi không tồn tại hoặc đang offline."))
			}
			if gm.GetByChar(target.CharUuid) != nil {
				return c.Send(protocol.EncodeSystemTip("Người chơi đã có quân đoàn."))
			}
			if tid == 0 && len(g.Teams) > 0 {
				tid = g.Teams[0].ID
			}
			teamName, validTeam := findGuildTeamName(g, tid)
			if !validTeam {
				return c.Send(protocol.EncodeSystemTip("Tiểu đội không tồn tại."))
			}
			gm.CreateInvite(target.CharUuid, g.ID, tid, c.session.Character.CharUuid)
			iw := protocol.NewWriter()
			iw.PutUTF8(c.session.Character.Name)
			iw.PutU32(g.ID)
			iw.PutUTF8(g.Name)
			iw.PutU32(tid)
			iw.PutUTF8(teamName)
			iw.PutU8(1)
			c.broadcast.SendTo(target.CharID, protocol.BuildFrame(1804, 0, iw.Bytes()))
			return c.Send(protocol.EncodeSystemTip("Đã gửi lời mời gia nhập quân đoàn."))
		}
		return nil

	case 671: // RequestChangeTeamPveFlag (DEFERRED)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		return c.Send(protocol.EncodeSystemTip("Tính năng này chưa được mở."))

	case 320: // RequestLearnGuildSkill
		if c.session != nil && c.session.Character != nil && len(body) >= 4 {
			r := protocol.NewReader(body)
			skillID, _ := r.GetU32()
			st, _, ok := game.GetGlobalGuildManager().LearnCharSkillWithMerit(c.session.Character.CharUuid, skillID)
			if !ok {
				return c.Send(protocol.EncodeSystemTip("Không đủ điểm cống hiến để học kỹ năng!"))
			}
			frames := [][]byte{encodeGuildSkillLearnedFrame(1351, st.Learned)}
			if g := game.GetGlobalGuildManager().GetByChar(c.session.Character.CharUuid); g != nil {
				frames = append(frames, protocol.EncodeNotifyUpdateGuild(g))
			}
			return c.SendMulti(frames...)
		}
		return nil

	case 321: // RequestUnlockSkillSlot
		if c.session != nil && c.session.Character != nil && len(body) >= 4 {
			r := protocol.NewReader(body)
			slot, _ := r.GetU32()
			st := game.GetGlobalGuildManager().UnlockCharSkillSlot(c.session.Character.CharUuid, slot)
			return c.Send(encodeGuildSkillSlotsFrame(st))
		}
		return nil

	case 322: // RequestSetGuildSkill
		if c.session != nil && c.session.Character != nil && len(body) >= 12 {
			r := protocol.NewReader(body)
			slot, _ := r.GetU32()
			skillID, _ := r.GetU32()
			_, _ = r.GetU32()
			st := game.GetGlobalGuildManager().SetCharSkillSlot(c.session.Character.CharUuid, slot, skillID)
			return c.Send(encodeGuildSkillSlotsFrame(st))
		}
		return nil

	case 567: // TeamMatchStartPair
		if c.session != nil && c.session.Character != nil {
			ch := c.session.Character
			g := game.GetGlobalGuildManager().GetByChar(ch.CharUuid)
			var teamID uint32
			if g != nil {
				if mem := g.Members[ch.CharUuid]; mem != nil {
					teamID = mem.TeamID
				}
			}
			_, elo := c.store.GetCharStatsSnapshot(ch.CharID)
			brief := c.buildCharBrief(1)
			qCount, avgWait := game.GetGlobalMatchmaker().Enqueue(ch.CharID, 8, elo, teamID, brief)
			return c.SendMulti(
				protocol.EncodeNotifyStartMatch(0, 8, avgWait, uint32(qCount)),
				protocol.EncodeSystemTip("Đã bắt đầu ghép trận Tiểu Đội!"),
			)
		}
		return nil

	case 568: // TeamMatchStopPair
		if c.session != nil && c.session.Character != nil {
			ch := c.session.Character
			g := game.GetGlobalGuildManager().GetByChar(ch.CharUuid)
			var teamID uint32
			if g != nil {
				if mem := g.Members[ch.CharUuid]; mem != nil {
					teamID = mem.TeamID
				}
			}
			if teamID != 0 {
				removed := game.GetGlobalMatchmaker().DequeueTeam(teamID)
				for _, cid := range removed {
					c.broadcast.SendTo(cid, protocol.EncodeNotifyStopMatch())
				}
			} else {
				game.GetGlobalMatchmaker().Dequeue(ch.CharID)
			}
			return c.SendMulti(
				protocol.EncodeNotifyStopMatch(),
				protocol.EncodeSystemTip("Đã hủy ghép trận Tiểu Đội."),
			)
		}
		return nil

	case 663: // RequestSetRecruitNotice
		if c.session != nil && c.session.Character != nil {
			r := protocol.NewReader(body)
			text, _ := r.GetUTF8()
			if g := game.GetGlobalGuildManager().SetRecruitNotice(c.session.Character.CharUuid, text); g != nil {
				return c.SendMulti(
					protocol.EncodeNotifyUpdateGuild(g),
					protocol.EncodeSystemTip("Đã cập nhật thông báo tuyển thành viên!"),
				)
			}
		}
		return nil

	case protocol.MsgRequestTeamMember: // 664
		if c.session != nil && c.session.Character != nil && len(body) >= 4 {
			r := protocol.NewReader(body)
			tid, _ := r.GetU32()
			if g := game.GetGlobalGuildManager().GetByChar(c.session.Character.CharUuid); g != nil {
				return c.Send(c.encodeGuildMembers(g, tid))
			}
		}
		return nil

	case 673: // LeagueRequestEnroll
		if c.session == nil || c.session.Character == nil || len(body) < 12 {
			return nil
		}
		r := protocol.NewReader(body)
		teamID, _ := r.GetU32()
		sid, _ := r.GetU32()
		zoneID, _ := r.GetU32()
		game.GetGlobalLeagueManager().Enroll(sid, teamID, zoneID, c.session.Character.CharUuid)
		return c.Send(protocol.EncodeSystemTip("Đăng ký tham gia Giải đấu thành công!"))

	case 674: // LeagueRequestAward
		if c.session == nil || c.session.Character == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		awardID, _ := r.GetU32()
		ok := game.GetGlobalLeagueManager().ClaimAward(c.session.Character.CharUuid, awardID)
		res := uint32(0)
		if !ok {
			res = 1
		}
		aw := protocol.NewWriter()
		aw.PutU32(res)
		aw.PutU32(awardID)
		frames := [][]byte{protocol.BuildFrame(1862, 0, aw.Bytes())}
		if ok {
			rewards := []game.GrantedReward{{Kind: "currency", CurrName: "silver", Quantity: 20000}}
			frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)...)
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestSoloPveInfo:
		if c.session == nil {
			return nil
		}
		return c.Send(c.encodeCityInfoInit(c.session.CharID))

	case protocol.MsgRequestChallengeOpen: // 356
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		st, enemies := game.GetGlobalChallengeManager().Open(c.store, c.session.CharID)
		return c.SendMulti(
			protocol.EncodeChallengeInfo(st),
			protocol.EncodeChallengeHistory(st.History),
			protocol.EncodeChallengeYesterday(st.YesterdayHas, st.YesterdayRank),
			protocol.EncodeChallengeNowAward(),
			protocol.EncodeChallengeEnemies(enemies),
		)

	case protocol.MsgRequestChallengeAward: // 357
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		st, tip := game.GetGlobalChallengeManager().ClaimAward(c.store, c.session.CharID)
		ch := c.session.Character
		return c.SendMulti(
			protocol.EncodeChallengeYesterday(st.YesterdayHas, st.YesterdayRank),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip(tip),
		)

	case protocol.MsgRequestChallengeFight: // 359
		if c.session == nil || c.session.Character == nil || len(body) < 6 {
			return nil
		}
		r := protocol.NewReader(body)
		targetRank, _ := r.GetU32()
		targetUUID, _ := r.GetUTF8()
		st, res, enemies, errTip := game.GetGlobalChallengeManager().Fight(c.store, c.session.CharID, targetRank, targetUUID)
		if errTip != "" {
			return c.Send(protocol.EncodeSystemTip(errTip))
		}
		ch := c.session.Character
		return c.SendMulti(
			protocol.EncodeChallengeResult(res),
			protocol.EncodeChallengeInfo(st),
			protocol.EncodeChallengeHistory(st.History),
			protocol.EncodeChallengeEnemies(enemies),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
		)

	case protocol.MsgRequestChallengeBuy: // 574
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		st, tip := game.GetGlobalChallengeManager().BuyAttempt(c.store, c.session.CharID)
		ch := c.session.Character
		return c.SendMulti(
			protocol.EncodeChallengeInfo(st),
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeSystemTip(tip),
		)

	case protocol.MsgOpenBossActUI:
		var charID uint32
		if c.session != nil {
			charID = c.session.CharID
		}
		hp, maxHP, harm, rank := game.GetGlobalWorldBoss().GetSnapshot(charID)
		state := int32(2)
		if !game.GetWorldBossState().IsActive() {
			state = 3
		}
		return c.SendMulti(
			protocol.EncodeNotifyBossState(1, state),
			protocol.EncodeNotifyBossSnapshot(1, hp, maxHP, harm, rank),
		)

	case protocol.MsgCloseBossActUI:
		return nil

	case protocol.MsgRequestPlayerList:
		if c.session == nil {
			return nil
		}
		var reqType uint8
		if len(body) > 0 {
			reqType = body[0]
		}
		// Client PLAYER_TABS: "guild"=3, "friend"=2, "room"=0.
		// Client players("room") reads lists[4] when in room, lists[1] when in hall.
		respType := reqType
		if reqType == 0 {
			if c.roomID != 0 {
				respType = 4
			} else {
				respType = 1
			}
		}

		var allowSet map[uint32]bool
		switch reqType {
		case 3: // GUILD: online guild members
			allowSet = c.store.GetGuildMemberIDs(c.session.CharID)
		case 2: // BẠN: online friends
			allowSet = c.store.GetFriendIDs(c.session.CharID)
		}

		inRoom := make(map[uint32]bool)
		if c.roomID != 0 {
			for _, mid := range c.roomMgr.GetMembers(c.roomID) {
				inRoom[mid] = true
			}
		}

		onlinePlayers := c.onlineMgr.List()
		briefs := make([]protocol.PlayerBriefData, 0, len(onlinePlayers))
		for _, op := range onlinePlayers {
			if op.CharID == c.session.CharID {
				continue // exclude self
			}
			if (reqType == 3 || reqType == 2) && !allowSet[op.CharID] {
				continue
			}
			if (reqType == 0 || reqType == 1 || reqType == 4) && inRoom[op.CharID] {
				continue // already in this room
			}
			var vipLv uint8
			var eloSec uint8 = 1
			var elo int16 = 1000
			var decID, honorID uint32
			if ch := c.store.GetCharacter(op.CharID); ch != nil {
				vipLv = ch.VipLevel
				decID = ch.DecorateID
				st, chElo := c.store.GetCharStatsSnapshot(op.CharID)
				elo = int16(chElo)
				eloSec = uint8(game.EloSectionID(chElo))
				honorID = st.EquippedHonorID
			}
			briefs = append(briefs, protocol.PlayerBriefData{
				AcctID:     op.CharID,
				CharUUID:   op.CharUUID,
				Name:       op.Name,
				Level:      op.Level,
				AvatarID:   op.AvatarID,
				VipLevel:   vipLv,
				EloSection: eloSec,
				Elo:        elo,
				DecorateID: decID,
				HonorID:    honorID,
			})
		}
		return c.Send(protocol.EncodeNotifyPlayerList(respType, briefs))

	case protocol.MsgRequestRoomInvite: // 717
		if c.session == nil || c.roomID == 0 {
			return nil
		}
		targetName, err := protocol.DecodeRequestRoomInvite(body)
		if err != nil || targetName == "" {
			return nil
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil {
			return nil
		}
		var targetID uint32
		for _, op := range c.onlineMgr.List() {
			if op.Name == targetName {
				targetID = op.CharID
				break
			}
		}
		if targetID == 0 {
			return c.Send(protocol.EncodeSystemTip("Người chơi hiện không trực tuyến."))
		}
		inviteFrame := protocol.EncodeNotifyRoomInvite(
			c.session.Character.Name,
			room.ID,
			room.Type,
			0,
			c.session.CharID,
			room.MapID,
			room.Mode,
		)
		c.broadcast.SendTo(targetID, inviteFrame)
		log.Printf("[%s] %s invited %s (id=%d) to room %d", c.role, c.session.Character.Name, targetName, targetID, room.ID)
		return nil

	case protocol.MsgRequestInHall:
		var roomType uint8 = 1
		var site int32 = 0
		if len(body) >= 1 {
			roomType = body[0]
		}
		if len(body) >= 5 {
			site = int32(body[1]) | int32(body[2])<<8 | int32(body[3])<<16 | int32(body[4])<<24
		}
		// Build filtered & paginated room list from room manager
		rooms := c.roomMgr.ListRooms(roomType)
		log.Printf("[%s] hall request: roomType=%d site=%d, found %d rooms", c.role, roomType, site, len(rooms))
		filtered := make([]*game.Room, 0, len(rooms))
		for _, r := range rooms {
			if strings.HasPrefix(r.Name, "Match #") {
				continue
			}
			filtered = append(filtered, r)
		}
		const pageSize = 8
		start := int(site) * pageSize
		if start < 0 {
			start = 0
		}
		var page []*game.Room
		if start < len(filtered) {
			end := start + pageSize
			if end > len(filtered) {
				end = len(filtered)
			}
			page = filtered[start:end]
		}
		roomData := make([]protocol.RoomInfoData, 0, len(page))
		for _, r := range page {
			var isValidate uint8
			if r.Password != 0 {
				isValidate = 1
			}
			roomData = append(roomData, protocol.RoomInfoData{
				RoomID:     r.ID,
				NumPlayers: uint32(len(r.Members)),
				MaxPlayers: r.MaxSlots,
				MapID:      r.MapID,
				Mode:       r.Mode,
				State:      r.State,
				IsValidate: isValidate,
				RoomType:   r.Type,
				Name:       r.Name,
				TeamID:     0,
			})
		}
		return c.Send(protocol.EncodeNotifyHallDisplayList(site, roomType, roomData))

	case protocol.MsgRequestOutHall:
		return nil

	case protocol.MsgRequestStartMatch:
		var roomType uint8 = 2
		if len(body) > 0 {
			roomType = body[0]
		}
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		ch := c.session.Character
		_, elo := c.store.GetCharStatsSnapshot(ch.CharID)
		brief := c.buildCharBrief(1)
		qCount, avgWait := game.GetGlobalMatchmaker().Enqueue(ch.CharID, roomType, elo, 0, brief)
		log.Printf("[%s] match queued: char=%d roomType=%d elo=%d queueCount=%d", c.role, ch.CharID, roomType, elo, qCount)
		return c.Send(protocol.EncodeNotifyStartMatch(0, roomType, avgWait, uint32(qCount)))

	case protocol.MsgRequestStopMatch:
		if c.session != nil && c.session.Character != nil {
			game.GetGlobalMatchmaker().Dequeue(c.session.Character.CharID)
			log.Printf("[%s] match stop requested: char=%d", c.role, c.session.Character.CharID)
		}
		return c.Send(protocol.EncodeNotifyStopMatch())

	case protocol.MsgRequestSetMap:
		if len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		mapID, _ := r.GetU32()
		if mapID == 0 {
			mapID = game.RandomMapID()
			log.Printf("[%s] random map selected: mapID=%d", c.role, mapID)
		} else {
			log.Printf("[%s] set map: mapID=%d", c.role, mapID)
		}
		mapFrame := protocol.EncodeNotifyRoomMap(mapID)
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil && c.session != nil && c.session.Character != nil {
			room = c.roomMgr.FindRoomByMember(c.session.Character.CharID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room != nil {
			c.roomMgr.UpdateMap(room.ID, mapID)
			c.broadcast.SendToAll(room.Members, 0, mapFrame)
			return nil
		}
		return c.Send(mapFrame)

	case protocol.MsgRequestCreateRoom:
		req, err := protocol.DecodeRequestCreateRoom(body)
		if err != nil {
			log.Printf("[%s] decode create room err: %v", c.role, err)
			return nil
		}
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		p := c.session.Character
		creatorBrief := c.buildCharBrief(1) // host is Camp 1 (Camp A)
		mapID := req.MapID
		if mapID == 0 {
			mapID = game.RandomMapID()
			log.Printf("[%s] random map for new room: mapID=%d", c.role, mapID)
		}
		// Create room in room manager (keep original room type as-is)
		room := c.roomMgr.CreateRoom(req.Name, req.BType, uint32(req.BMode), mapID, req.Password, p.CharID, creatorBrief)
		c.roomID = room.ID
		frame := protocol.EncodeEnterRoomOk(room.ID, p.CharID, req.Name, req.BType, uint32(req.BMode), mapID, req.Password, creatorBrief)
		log.Printf("[%s] room created: id=%d, name=%s, type=%d, map=%d", c.role, room.ID, req.Name, req.BType, mapID)
		return c.Send(frame)

	case protocol.MsgRequestJoinRoom:
		if len(body) < 4 {
			return nil
		}
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		p := c.session.Character
		r := protocol.NewReader(body)
		roomID, _ := r.GetU32()
		reqType, _ := r.GetU8()
		reqMode, _ := r.GetU8()
		reqMapID, _ := r.GetU32()
		password, _ := r.GetU32()
		log.Printf("[%s] join room requested: roomID=%d type=%d mode=%d map=%d", c.role, roomID, reqType, reqMode, reqMapID)

		var room *game.Room
		if roomID == 0 {
			// Quick join: find an open waiting room of matching type with no password
			for _, cand := range c.roomMgr.ListRooms(reqType) {
				if cand.State == 0 && cand.Password == 0 && uint32(len(cand.Members)) < cand.MaxSlots && !strings.HasPrefix(cand.Name, "Match #") {
					room = cand
					roomID = cand.ID
					break
				}
			}
			// No waiting room found: auto-create one so quick join / league / territory never dead-ends
			if room == nil {
				if reqType == 0 {
					reqType = 1
				}
				if reqMapID == 0 {
					reqMapID = game.RandomMapID()
				}
				ownerBrief := c.buildCharBrief(1)
				room = c.roomMgr.CreateRoom(fmt.Sprintf("Phòng %s", p.Name), reqType, uint32(reqMode), reqMapID, 0, p.CharID, ownerBrief)
				c.roomID = room.ID
				joinFrame := protocol.EncodeEnterRoomOk(room.ID, room.OwnerID, room.Name, room.Type, room.Mode, room.MapID, room.Password, ownerBrief)
				return c.Send(joinFrame)
			}
		} else {
			room = c.roomMgr.GetRoom(roomID)
		}

		if room == nil {
			log.Printf("[%s] room %d not found", c.role, roomID)
			return c.Send(protocol.EncodeSystemTip("Không tìm thấy phòng!"))
		}
		if room.Password != 0 && room.Password != password {
			return c.Send(protocol.EncodeSystemTip("Mật khẩu phòng không đúng!"))
		}
		if room.State != 0 {
			return c.Send(protocol.EncodeSystemTip("Phòng đã bắt đầu trận đấu!"))
		}
		if uint32(len(room.Members)) >= room.MaxSlots {
			return c.Send(protocol.EncodeSystemTip("Phòng đã đầy!"))
		}

		guestCamp := c.roomMgr.PickBalancedCamp(roomID)
		joinBrief := c.buildCharBrief(guestCamp)

		// Get existing members' briefs BEFORE adding the new member
		existingBriefs := c.roomMgr.GetMemberBriefs(roomID)
		existingMembers := make([]uint32, len(room.Members))
		copy(existingMembers, room.Members)

		// Add to room with assigned camp
		c.roomMgr.AddMember(roomID, p.CharID, joinBrief, guestCamp)
		c.roomID = roomID

		// Send EnterRoomOk to joiner with ALL members (existing + self)
		allBriefs := append(existingBriefs, joinBrief)
		joinFrame := protocol.EncodeEnterRoomOk(roomID, room.OwnerID, room.Name, room.Type, room.Mode, room.MapID, room.Password, allBriefs...)
		log.Printf("[%s] player %s joined room %d (%d members now, camp=%d)", c.role, p.Name, roomID, len(allBriefs), guestCamp)
		if err := c.Send(joinFrame); err != nil {
			return err
		}

		// Broadcast NotifyRoomAdd to existing members
		addFrame := protocol.EncodeNotifyRoomAdd(joinBrief, 0)
		c.broadcast.SendToAll(existingMembers, p.CharID, addFrame)
		return nil

	case protocol.MsgRequestRoomOp:
		var roomOp uint8 = 1
		var target uint32
		if len(body) >= 1 {
			roomOp = body[0]
		}
		if len(body) >= 5 {
			target = uint32(body[1]) | uint32(body[2])<<8 | uint32(body[3])<<16 | uint32(body[4])<<24
		}
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
			if target == 0 {
				target = charID
			}
		}
		log.Printf("[%s] room op=%d start=%d target=%d (roomID=%d)", c.role, roomOp, charID, target, c.roomID)
		opFrame := protocol.EncodeNotifyRoomOp(roomOp, charID, target)
		// Broadcast to all room members
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil && charID != 0 {
			room = c.roomMgr.FindRoomByMember(charID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room != nil {
			if roomOp == 26 {
				if !c.roomMgr.TransferOwner(room.ID, charID, target) {
					return nil
				}
				log.Printf("[%s] host %d transferred room %d ownership to %d", c.role, charID, room.ID, target)
			}
			log.Printf("[%s] broadcasting roomOp=%d to room %d members: %v", c.role, roomOp, room.ID, room.Members)
			// Broadcast opFrame to all room members
			c.broadcast.SendToAll(room.Members, 0, opFrame)

			if roomOp == 1 {
				// Leave room
				log.Printf("[%s] player %d left room %d", c.role, charID, room.ID)
				_, newOwner := c.roomMgr.RemoveMemberWithTransfer(charID)
				c.roomID = 0
				if newOwner != 0 {
					remaining := c.roomMgr.GetMembers(room.ID)
					ownerFrame := protocol.EncodeNotifyRoomOp(26, newOwner, newOwner)
					c.broadcast.SendToAll(remaining, 0, ownerFrame)
					log.Printf("[%s] transferred room %d ownership to %d", c.role, room.ID, newOwner)
				}
			} else if roomOp == 20 {
				// Kick member
				log.Printf("[%s] host %d kicked member %d from room %d", c.role, charID, target, room.ID)
				c.roomMgr.RemoveMember(target)
			} else if roomOp == 2 || roomOp == 3 {
				// Ready (2) / Unready (3)
				ready := (roomOp == 2)
				c.roomMgr.SetMemberReady(room.ID, charID, ready)
				log.Printf("[%s] player %d ready=%v in room %d", c.role, charID, ready, room.ID)
			} else if roomOp == 4 {
				// Switch camp: update camp & stored brief for this member
				newCamp := c.roomMgr.SwitchCamp(room.ID, charID)
				log.Printf("[%s] player %d switched to camp %d in room %d", c.role, charID, newCamp, room.ID)
			}

			// If op == 24, host is starting the match
			if roomOp == 24 {
				// If map is 0 (random), pick one now
				if room.MapID == 0 {
					room.MapID = game.RandomMapID()
					c.roomMgr.UpdateMap(room.ID, room.MapID)
					log.Printf("[%s] 🎲 random map for start: mapID=%d", c.role, room.MapID)
					// notify all players of the chosen map
					mapFrame := protocol.EncodeNotifyRoomMap(room.MapID)
					c.broadcast.SendToAll(room.Members, 0, mapFrame)
				}
				if !game.IsPveRoom(room) {
					log.Printf("[%s] 🎯 starting pre-battle tank pick for room %d (type=%d, map=%d, %d players: %v)",
						c.role, room.ID, room.Type, room.MapID, len(room.Members), room.Members)
					c.beginTankSelectPhase(room)
				} else {
					log.Printf("[%s] 🚀 starting PvE match for room %d (map=%d, %d players: %v)",
						c.role, room.ID, room.MapID, len(room.Members), room.Members)
					c.finishTankSelectAndStartGame(room)
				}
			}
			return nil
		}
		log.Printf("[%s] room op=%d start=%d target=%d (not in room, sending to self)", c.role, roomOp, charID, target)
		return c.Send(opFrame)

	case protocol.MsgSyncLoadAndDelay:
		if len(body) < 16 {
			return nil
		}
		r := protocol.NewReader(body)
		sceneID, _ := r.GetU32()
		tankID, _ := r.GetU32()
		delay, _ := r.GetU32()
		loaded, _ := r.GetU32()
		log.Printf("[%s] load progress: scene=%d tank=%d delay=%d loaded=%d%%", c.role, sceneID, tankID, delay, loaded)

		rateFrame := protocol.EncodeNotifyLoadedRate(tankID, delay, loaded)
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil && charID != 0 {
			room = c.roomMgr.FindRoomByMember(charID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room == nil && tankID != 0 {
			room = c.roomMgr.FindRoomByMember(tankID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room != nil {
			members := c.roomMgr.GetMembers(room.ID)
			c.broadcast.SendToAll(members, 0, rateFrame)
			for _, mid := range members {
				if !c.broadcast.Has(mid) || (room.Battle != nil && c.roomMgr.IsMemberLoaded(room.ID, mid)) {
					c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyLoadedRate(mid, 10, 100))
				}
			}
			if loaded >= 100 {
				targetID := charID
				if targetID == 0 {
					targetID = tankID
				}
				if room.Battle != nil && !room.Battle.IsFinished() {
					if c.roomMgr.FinishRejoinLoad(room.ID, targetID) {
						log.Printf("[%s] 🔄 player %d finished loading for battle rejoin room %d", c.role, targetID, room.ID)
						c.sendRejoinBattleSnapshot(room, targetID)
					}
				} else {
					c.roomMgr.MarkLoaded(room.ID, tankID)
					if c.roomMgr.AllLoaded(room.ID) && c.roomMgr.SetBattleStarted(room.ID) {
						log.Printf("[%s] 🎯 all players loaded for room %d! Starting battle...", c.role, room.ID)
						c.startBattle(room)
					}
				}
			}
			return nil
		}
		return c.Send(rateFrame)

	case 619: // Match confirmation accept (u32 sceneID)
		if c.session == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		sceneID, _ := r.GetU32()
		ConfirmMatchedRoom(c.session.CharID, sceneID)
		return nil

	case 72: // Legacy protocol echo — ignored, client may send on old Flash builds
		return nil

	case 215: // RequestPreBattleSelect (pre-battle tank pick)
		// Client sends: u32 sceneID, u32 tankID, u32 contType, u8 type (13 bytes)
		if c.session == nil || c.session.Character == nil || len(body) < 13 {
			return nil
		}
		r := protocol.NewReader(body)
		sceneID, _ := r.GetU32()
		tankID, _ := r.GetU32()
		contType, _ := r.GetU32()
		selType, _ := r.GetU8()
		log.Printf("[%s] pre-battle tank select: char=%d scene=%d tank=%d cont=%d type=%d",
			c.role, c.session.CharID, sceneID, tankID, contType, selType)

		if contType != 0 {
			return c.Send(protocol.EncodeSystemTip("Xe tăng không hợp lệ."))
		}

		// Validate tank ownership
		p := c.session.Character
		var found *game.PlayerTank
		for i := range p.Tanks {
			if p.Tanks[i].TankID == tankID {
				found = &p.Tanks[i]
				if found.ContType == 0 {
					break
				}
			}
		}
		if found == nil {
			return c.Send(protocol.EncodeSystemTip("Xe tăng không hợp lệ."))
		}

		room := c.roomMgr.GetRoom(sceneID)
		if room != nil && c.roomMgr.FindRoomByMember(p.CharID) != room {
			room = nil
		}
		if room == nil {
			room = c.roomMgr.FindRoomByMember(p.CharID)
		}
		if room != nil && room.PickType == 9 && c.roomMgr.IsCampMateTankTaken(room.ID, p.CharID, tankID) {
			return c.Send(protocol.EncodeSystemTip("Đồng đội đã chọn tank này rồi!"))
		}

		// Update active battle tank (ext_flag |= 2)
		if _, newTank, err := c.store.ChangeBattleTankByID(p.CharID, tankID); err == nil && newTank != nil {
			found = newTank
		} else {
			for i := range p.Tanks {
				if p.Tanks[i].TankUuid == found.TankUuid {
					p.Tanks[i].ExtFlag |= 2
				} else {
					p.Tanks[i].ExtFlag &^= 2
				}
			}
		}

		if room != nil {
			c.notifyRoomTankChange(room, p, found, contType)
		}
		return nil

	case 350: // ActivityEnterBoss (World Boss enter)
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		// Python requires empty payload; Godot client's ActivityEnterBoss sends 4-byte i32 m_iResetCD.
		if len(body) != 0 && len(body) != 4 {
			return nil
		}
		p := c.session.Character
		existingRoom := c.roomMgr.GetRoom(c.roomID)
		if existingRoom == nil {
			existingRoom = c.roomMgr.FindRoomByMember(p.CharID)
		}
		if existingRoom != nil && existingRoom.Battle != nil && existingRoom.Battle.IsFinished() {
			c.roomMgr.RemoveMember(p.CharID)
			c.roomID = 0
			existingRoom = nil
		}
		if c.roomID != 0 || existingRoom != nil {
			return c.Send(protocol.EncodeSystemTip("Bạn đang trong trận, không thể vào Boss."))
		}

		wbs := game.GetWorldBossState()
		if wbs == nil || !wbs.IsActive() {
			cooldown := 60
			if wbs != nil && wbs.CooldownSeconds() > 0 {
				cooldown = wbs.CooldownSeconds()
			}
			return c.Send(protocol.EncodeSystemTip(fmt.Sprintf("Boss đang nghỉ. Đợt tiếp theo mở sau tối đa %d giây.", cooldown)))
		}

		mapID := wbs.MapID()
		if mapID == 0 {
			mapID = game.DefaultWorldBossMapID
		}
		creatorBrief := c.buildCharBrief(1)
		room := c.roomMgr.CreateRoom("Boss Thế Giới", 7, 1, mapID, 0, p.CharID, creatorBrief)
		if t := activeBattleTank(p); t != nil {
			c.roomMgr.SetMemberTank(room.ID, p.CharID, t.TankID)
		}
		c.roomID = room.ID
		room.State = 1
		c.roomMgr.ResetLoaded(room.ID)
		briefs := c.roomMgr.GetMemberBriefs(room.ID)
		startFrame := protocol.EncodeNotifyStartGame(room.ID, room.MapID, room.Type, briefs, 0)
		if err := c.Send(startFrame); err != nil {
			return err
		}
		c.scheduleLoadingDeadline(room.ID)
		return nil

	case 509: // RequestExitBattle (solo/sandbox exit)
		// Client sends: u32 sceneID (4 bytes)
		if c.session == nil || c.session.Character == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		sceneID, _ := r.GetU32()
		charID := c.session.Character.CharID
		room := c.roomMgr.GetRoom(sceneID)
		if room == nil {
			room = c.roomMgr.FindRoomByMember(charID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room != nil {
			c.roomMgr.RemoveMember(charID)
			c.roomID = 0
			return c.SendMulti(
				protocol.EncodeNotifyExitBattle(0, sceneID, charID, 2, 0),
				protocol.BuildFrame(1017, 0, nil),
			)
		}
		return nil

	case 510: // SkillMessage.RequestAutoBullet (m_sceneId u32, startX i16, startY i16, destX i16, destY i16)
		if c.session == nil || c.session.Character == nil || len(body) < 12 {
			return nil
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32() // sceneID
		_, _ = r.GetI16() // startX
		_, _ = r.GetI16() // startY
		destX, _ := r.GetI16()
		destY, _ := r.GetI16()
		charID := c.session.Character.CharID
		if room := c.roomMgr.FindRoomByMember(charID); room != nil && room.Battle != nil {
			nowMS := time.Now().UnixMilli()
			if room.Battle.IsIntroLocked(nowMS) || !room.Battle.IsAlive(charID) || room.Battle.IsFinished() {
				return nil
			}
			tankID := c.roomMgr.GetMemberTank(room.ID, charID)
			if beh := c.roomMgr.GetMemberBehavior(room.ID, charID, tankID); beh != nil {
				if rb, ok := beh.(game.ReflectReplyBehavior); ok {
					ax, ay := c.roomMgr.GetMemberPosAt(room.ID, charID, nowMS)
					rCtx := &game.ActorContext{
						RoomID:     room.ID,
						ActorID:    charID,
						TankID:     tankID,
						Camp:       c.roomMgr.GetMemberCamp(room.ID, charID),
						PosX:       ax,
						PosY:       ay,
						Config:     game.GetTankConfig(tankID),
						Walls:      room.Battle.MoveWalls,
						Bounds:     room.Battle.MapBounds,
						PhysAttack: room.Battle.GetEffectivePhysAttack(charID, nowMS),
					}
					room.Battle.BehaviorMu.Lock()
					rRes := rb.OnReflectReply(rCtx, destX, destY)
					room.Battle.BehaviorMu.Unlock()
					if rRes.HasEffects() {
						c.dispatchActionResult(room, charID, tankID, 10, rRes)
					}
				}
			}
		}
		return nil

	case 514: // SkillMessage.RequestCacheSkillDestPos (m_sceneId u32, destX i16, destY i16)
		if c.session == nil || c.session.Character == nil || len(body) < 8 {
			return nil
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32() // sceneID
		destX, _ := r.GetI16()
		destY, _ := r.GetI16()
		charID := c.session.Character.CharID
		if room := c.roomMgr.FindRoomByMember(charID); room != nil {
			tankID := c.roomMgr.GetMemberTank(room.ID, charID)
			if beh := c.roomMgr.GetMemberBehavior(room.ID, charID, tankID); beh != nil {
				if ca, ok := beh.(game.CursorAimUpdatable); ok {
					ca.UpdateCursorAim(destX, destY)
				} else if aimer, ok := beh.(game.AimUpdatable); ok {
					aimer.UpdateChannelAim(destX, destY)
				}
			}
		}
		return nil

	case 560: // RequestCrystalTalentPassthrough
		// Python: reads u32 kind; if kind==20 returns (1524, pack('<IH', 20, 0))
		if c.session == nil || c.session.Character == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		kind, _ := r.GetU32()
		if kind == 20 {
			w := protocol.NewWriter()
			w.PutU32(20)
			w.PutU16(0)
			return c.Send(protocol.BuildFrame(1524, 0, w.Bytes()))
		}
		return nil

	case 614: // RequestFinishTankSelection (ranked mode confirm pick)
		// Client sends: u32 sceneID (4 bytes)
		if c.session == nil || c.session.Character == nil || len(body) < 4 {
			return nil
		}
		r := protocol.NewReader(body)
		sceneID, _ := r.GetU32()
		log.Printf("[%s] finish tank selection: char=%d scene=%d", c.role, c.session.CharID, sceneID)
		// Find the room and transition to battle if all players confirmed
		room := c.roomMgr.GetRoom(sceneID)
		if room == nil {
			room = c.roomMgr.FindRoomByMember(c.session.Character.CharID)
		}
		if room != nil {
			charID := c.session.Character.CharID
			tankID := c.roomMgr.GetMemberTank(room.ID, charID)
			if tankID == 0 {
				for i := range c.session.Character.Tanks {
					if c.session.Character.Tanks[i].ExtFlag&2 != 0 {
						tankID = c.session.Character.Tanks[i].TankID
						break
					}
				}
				if tankID == 0 && len(c.session.Character.Tanks) > 0 {
					tankID = c.session.Character.Tanks[0].TankID
				}
			}
			w := protocol.NewWriter()
			w.PutU32(charID)
			w.PutU32(tankID)
			w.PutU32(0)
			lockFrame := protocol.BuildFrame(1728, 0, w.Bytes())
			members := c.roomMgr.GetMembers(room.ID)
			c.broadcast.SendToAll(members, 0, lockFrame)
			allLocked, nextCamp, lockNum := c.roomMgr.LockMemberPick(room.ID, charID)
			if allLocked {
				c.finishTankSelectAndStartGame(room)
			} else if nextCamp != 0 {
				turnFrame := protocol.EncodeNotifySceneChangeCamp(room.ID, nextCamp, 20, lockNum)
				c.broadcast.SendToAll(members, 0, turnFrame)
			}
		}
		return nil

	case protocol.MsgRequestMoveForward:
		req, err := protocol.DecodeRequestMoveForward(body)
		if err != nil {
			log.Printf("[%s] decode move err: %v", c.role, err)
			return nil
		}
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil && charID != 0 {
			room = c.roomMgr.FindRoomByMember(charID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room != nil && charID != 0 {
			nowMS := time.Now().UnixMilli()
			// Block movement during 3s intro lock, or if dead, stunned, or battle finished
			if room.Battle != nil && (room.Battle.IsIntroLocked(nowMS) || !room.Battle.IsAlive(charID) || room.Battle.IsFinished() || room.Battle.IsStunned(charID, nowMS)) {
				return nil
			}
			// Server-side movement validation: reject position inside movement walls (solid + water)
			// Python reference: battle_map.py uses movement_walls (solid + water + NPC rects) for vehicle blocking
			if room.Battle != nil {
				destX, destY := float64(req.StartX), float64(req.StartY)
				if game.PointInsideWall(room.Battle.MoveWalls, destX, destY) {
					return nil // position inside water or solid wall — reject
				}
				if game.PointInsideWall(game.NPCMovementWalls(room.Battle.NPCs), destX, destY) {
					return nil // position inside alive NPC bounding box — reject
				}
				if game.PointInsideWall(room.Battle.DynamicWaterWallsSnapshot(nowMS), destX, destY) {
					return nil // position inside active dynamic water wall — reject
				}
				// Anti-teleport guard: reject implausibly large single-packet jumps (> 450px)
				curX, curY := c.roomMgr.GetMemberPos(room.ID, charID)
				if curX != 0 || curY != 0 {
					dx := float64(req.StartX) - float64(curX)
					dy := float64(req.StartY) - float64(curY)
					if dx*dx+dy*dy > 450*450 {
						return nil
					}
				}
			}
			tankID := c.roomMgr.GetMemberTank(room.ID, charID)
			var beh game.ActorBehavior
			if beh = c.roomMgr.GetMemberBehavior(room.ID, charID, tankID); beh != nil {
				if ml, ok := beh.(game.MoveLockable); ok && ml.IsMoveLocked(nowMS) {
					return nil
				}
				if aimer, ok := beh.(game.AimUpdatable); ok {
					if aimer.UpdateChannelAim(int16(req.StartX), int16(req.StartY)) {
						return nil
					}
				}
			}
			moveSpeed := game.GetTankConfig(tankID).MoveSpeed
			c.roomMgr.SetMemberPos(room.ID, charID, int16(req.StartX), int16(req.StartY))
			syncFrame := protocol.EncodeSyncSceneMove(charID, int16(req.StartX), int16(req.StartY), moveSpeed, req.Direction, 0)
			c.broadcast.SendToAll(room.Members, charID, syncFrame)
			if beh != nil && room.Battle != nil && req.Direction <= 7 {
				if mc, ok := beh.(game.MoveCancelBehavior); ok {
					moveCtx := &game.ActorContext{
						RoomID:  room.ID,
						ActorID: charID,
						TankID:  tankID,
						Camp:    c.roomMgr.GetMemberCamp(room.ID, charID),
						PosX:    int16(req.StartX),
						PosY:    int16(req.StartY),
						Config:  game.GetTankConfig(tankID),
					}
					room.Battle.BehaviorMu.Lock()
					cancelRes := mc.OnPlayerMove(moveCtx, req.Direction, int16(req.StartX), int16(req.StartY))
					room.Battle.BehaviorMu.Unlock()
					if cancelRes.HasEffects() {
						c.dispatchActionResult(room, charID, tankID, dispatchNonSkillSlot, cancelRes)
					}
				}
			}
		}
		return nil

	case protocol.MsgRequestBuyLife: // 506
		if c.session == nil || c.session.Character == nil || len(body) < 5 {
			return nil
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32() // sceneID
		coinType, _ := r.GetU8()
		room := c.roomMgr.FindRoomByMember(c.session.CharID)
		if room == nil || room.Battle == nil {
			return nil
		}
		curr := "cash"
		var cost int32 = 20
		if coinType == 2 {
			curr = "silver"
			cost = 500
		}
		if err := c.store.DeductCurrency(c.session.CharID, curr, cost); err != nil {
			return c.Send(protocol.EncodeSystemTip(err.Error()))
		}
		if !room.Battle.ForceRespawnNow(c.session.CharID) {
			return nil
		}
		ch := c.session.Character
		return c.Send(protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}))

	case protocol.MsgRequestUseSkill:
		req, err := protocol.DecodeRequestUseSkill(body)
		if err != nil {
			log.Printf("[%s] decode skill err: %v", c.role, err)
			return nil
		}
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil && charID != 0 {
			room = c.roomMgr.FindRoomByMember(charID)
			if room != nil {
				c.roomID = room.ID
			}
		}
		if room != nil && charID != 0 {
			nowMS := time.Now().UnixMilli()
			tankID := c.roomMgr.GetMemberTank(room.ID, charID)
			// Handle Guild Active Skill (Slot 4 or 13)
			if (req.SlotNo == 4 || req.SlotNo == 13) && room.Battle != nil {
				canCast := room.Battle.CanCastSlot(charID, req.SlotNo, nowMS)
				if room.Battle.IsIntroLocked(nowMS) || !room.Battle.IsAlive(charID) || room.Battle.IsFinished() || !canCast {
					return nil
				}
				gSkillID, _ := room.Battle.GetActiveGuildSkill(charID)
				if gSkillID == 0 {
					return nil
				}
				startX, startY := c.roomMgr.GetMemberPos(room.ID, charID)
				res, cdMS := room.Battle.ExecuteGuildActiveSkill(charID, gSkillID, req.TargetID, req.DestX, req.DestY, nowMS)
				if cdMS > 0 {
					room.Battle.SetSlotCooldown(charID, req.SlotNo, cdMS, nowMS)
					c.broadcast.SendToAll(room.Members, 0, protocol.EncodeNotifySkillCooldown(charID, gSkillID, req.SlotNo, uint64(nowMS+int64(cdMS))))
				}
				c.broadcast.SendToAll(room.Members, 0, protocol.EncodeSyncSceneSkill(charID, req.TargetID, gSkillID, startX, startY, req.DestX, req.DestY, 0))
				c.dispatchActionResult(room, charID, tankID, req.SlotNo, res)
				return nil
			}
			c.executeActorSkill(room, charID, tankID, req.SlotNo, req.TargetID, req.DestX, req.DestY, nowMS)
		}
		return nil

	case protocol.MsgRequestSurrenderVotation:
		// C→S: request to start a surrender vote. Body: u32 sceneId.
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		if charID == 0 {
			return nil
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil {
			room = c.roomMgr.FindRoomByMember(charID)
		}
		if room == nil || room.Battle == nil || room.Battle.IsFinished() {
			return nil
		}
		bs := room.Battle
		sponsorCamp := c.roomMgr.GetMemberCamp(room.ID, charID)
		if sponsorCamp == 0 {
			return nil
		}

		// Collect team members (same camp as sponsor)
		allMembers := c.roomMgr.GetMembers(room.ID)
		var teamIDs []uint32
		for _, mid := range allMembers {
			mc := c.roomMgr.GetMemberCamp(room.ID, mid)
			if mc == sponsorCamp {
				teamIDs = append(teamIDs, mid)
			}
		}
		if len(teamIDs) < 1 {
			return nil
		}

		nowMS := time.Now().UnixMilli()
		result := bs.StartSurrenderVote(charID, teamIDs, nowMS)

		if result.OnCooldown || result.AlreadyActive {
			return nil
		}
		if !result.Started {
			return nil
		}

		// Send 1597 to team members
		showEnd := bs.GetBattleSeconds(bs.VoteEndAt)
		nextTime := bs.GetBattleSeconds(nowMS + game.VoteCooldownMS) // next allowed vote time
		frame := protocol.EncodeNotifyShowSurrenderVotation(result.ValidCount, showEnd, nextTime, charID)
		c.broadcast.SendToAll(teamIDs, 0, frame)

		// If only 1 player on team, auto-pass
		if len(teamIDs) == 1 {
			winner := uint8(3 - sponsorCamp)
			bs.ForceEndSurrender(winner)
			log.Printf("[battle] 🏳️ solo surrender by %d, camp%d wins", charID, winner)
		}

		log.Printf("[battle] 🗳️ surrender vote started by %d (camp%d), %d voters", charID, sponsorCamp, len(teamIDs))
		return nil

	case protocol.MsgVoteSurrender:
		// C→S: cast a surrender vote. Body: u8 vote + u32 sceneId.
		if len(body) < 5 {
			return nil
		}
		voteValue := body[0] // 2=agree, 1=deny
		agree := voteValue == 2

		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		if charID == 0 {
			return nil
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil {
			room = c.roomMgr.FindRoomByMember(charID)
		}
		if room == nil || room.Battle == nil || room.Battle.IsFinished() {
			return nil
		}
		bs := room.Battle
		nowMS := time.Now().UnixMilli()
		result := bs.CastSurrenderVote(charID, agree, nowMS)

		if result.ValidCount == 0 {
			return nil
		}

		// Broadcast 1598 update to team
		updateFrame := protocol.EncodeUpdateVotationInfo(result.ValidCount, result.VoteSlice)
		c.broadcast.SendToAll(result.TeamIDs, 0, updateFrame)

		if result.Passed {
			// Surrender passed — opposing camp wins
			sponsorCamp := c.roomMgr.GetMemberCamp(room.ID, result.Sponsor)
			winner := uint8(3 - sponsorCamp)
			bs.ForceEndSurrender(winner)
			log.Printf("[battle] 🏳️ surrender vote passed! camp%d surrenders, camp%d wins", sponsorCamp, winner)
		} else if result.Failed {
			// Vote failed — send cooldown to team
			coolSec := bs.GetVoteCooldownSeconds(nowMS)
			coolFrame := protocol.EncodeNotifySurrenderVotationCoolTime(coolSec)
			c.broadcast.SendToAll(result.TeamIDs, 0, coolFrame)
			log.Printf("[battle] 🗳️ surrender vote failed, cooldown until %ds", coolSec)
		}
		return nil

	case 73: // RequestUseSpray (u32 sprayID)
		if len(body) < 4 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		sprayID, _ := r.GetU32()
		charID := c.session.CharID
		curSpray, _ := c.store.GetSprayState(charID)
		if sprayID == 0 || sprayID == curSpray {
			return nil
		}
		if _, _, _, ok := c.store.ConsumeItemByTemplate(charID, 2, 2600001, 1); !ok {
			return c.Send(protocol.EncodeSystemTip("Cần 1 Bình Sơn để đổi hình phun!"))
		}
		if !c.store.SetSpray(charID, sprayID) {
			return c.Send(protocol.EncodeSystemTip("Bạn chưa sở hữu hình phun này!"))
		}
		frames := [][]byte{protocol.EncodeNotifyChangeSpray(sprayID)}
		frames = append(frames, c.encodeItemListFrames(2, 1)...)
		return c.SendMulti(frames...)

	case protocol.MsgRequestOpSpray: // 507 — spray paint
		if len(body) < 8 {
			return nil
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32() // sceneId
		x, _ := r.GetI16()
		y, _ := r.GetI16()
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		if charID == 0 {
			return nil
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil {
			room = c.roomMgr.FindRoomByMember(charID)
		}
		if room == nil {
			return nil
		}
		// Use the player's equipped spray ID (from CharacterStats.SprayID)
		sprayID, _ := c.store.GetSprayState(charID)
		sprayFrame := protocol.EncodeNotifySpray(sprayID, x, y)
		c.broadcast.SendToAll(room.Members, 0, sprayFrame)
		log.Printf("[%s] spray from %d at (%d,%d) sprayID=%d", c.role, charID, x, y, sprayID)
		return nil

	case protocol.MsgRequestSignalInfo: // 511 — minimap signal (attack/retreat/rally)
		if len(body) < 9 {
			return nil
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32() // sceneId
		destX, _ := r.GetI16()
		destY, _ := r.GetI16()
		sigType, _ := r.GetU8()
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		if charID == 0 {
			return nil
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil {
			room = c.roomMgr.FindRoomByMember(charID)
		}
		if room == nil {
			return nil
		}
		// Broadcast signal to same-camp team members
		camp := c.roomMgr.GetMemberCamp(room.ID, charID)
		var teamIDs []uint32
		for _, mid := range room.Members {
			if c.roomMgr.GetMemberCamp(room.ID, mid) == camp {
				teamIDs = append(teamIDs, mid)
			}
		}
		sigFrame := protocol.EncodeNotifySignalInfo(charID, destX, destY, sigType)
		c.broadcast.SendToAll(teamIDs, 0, sigFrame)
		log.Printf("[%s] signal type=%d from %d at (%d,%d) to %d teammates", c.role, sigType, charID, destX, destY, len(teamIDs))
		return nil

	case protocol.MsgRequestExitBattleEnd:
		var exitType uint8 = 2 // 2=return to room, 3=exit to lobby/hall
		if len(body) >= 1 {
			exitType = body[0]
		}
		log.Printf("[%s] exit battle end requested (m_type=%d)", c.role, exitType)
		charID := uint32(0)
		if c.session != nil && c.session.Character != nil {
			charID = c.session.Character.CharID
		}
		room := c.roomMgr.GetRoom(c.roomID)
		if room == nil && charID != 0 {
			room = c.roomMgr.FindRoomByMember(charID)
		}
		exitFrame := protocol.EncodeNotifyExitBattle(0, 0, charID, uint32(exitType), 0)
		if room != nil {
			// If battle is still running, handle mid-battle leave
			if room.Battle != nil && !room.Battle.IsFinished() {
				// Mark this player as dead (forfeit)
				if s := room.Battle.GetMemberState(charID); s != nil {
					s.Alive = false
					s.RespawnAt = 0 // no respawn for quitters
				}
				// Check if entire team has left → other team wins
				leaverCamp := c.roomMgr.GetMemberCamp(room.ID, charID)
				_, newOwner := c.roomMgr.RemoveMemberWithTransfer(charID)
				c.roomID = 0

				// Check remaining members per camp
				remainingMembers := c.roomMgr.GetMembers(room.ID)
				campAlive := [3]bool{}
				for _, mid := range remainingMembers {
					mc := c.roomMgr.GetMemberCamp(room.ID, mid)
					campAlive[mc] = true
				}
				opFrame := protocol.EncodeNotifyRoomOp(1, charID, 0)
				c.broadcast.SendToAll(remainingMembers, 0, opFrame)
				if newOwner != 0 {
					ownerFrame := protocol.EncodeNotifyRoomOp(26, newOwner, newOwner)
					c.broadcast.SendToAll(remainingMembers, 0, ownerFrame)
					log.Printf("[%s] transferred room %d ownership to %d", c.role, room.ID, newOwner)
				}

				if !campAlive[leaverCamp] {
					// All members of leaverCamp gone → other team wins
					winner := uint8(3 - leaverCamp)
					room.Battle.ForceEnd(winner)
					log.Printf("[battle] 🏳️ camp%d all left, camp%d wins by forfeit", leaverCamp, winner)
				}
				return c.Send(exitFrame)
			}

			// Battle already finished (settlement screen)
			room.State = 0
			c.roomMgr.ResetLoaded(room.ID)
			if exitType == 3 {
				// THOÁT → exit to lobby/hall and leave room
				_, newOwner := c.roomMgr.RemoveMemberWithTransfer(charID)
				c.roomID = 0
				remaining := c.roomMgr.GetMembers(room.ID)
				if len(remaining) > 0 {
					opFrame := protocol.EncodeNotifyRoomOp(1, charID, 0)
					c.broadcast.SendToAll(remaining, 0, opFrame)
					if newOwner != 0 {
						ownerFrame := protocol.EncodeNotifyRoomOp(26, newOwner, newOwner)
						c.broadcast.SendToAll(remaining, 0, ownerFrame)
						log.Printf("[%s] transferred room %d ownership to %d", c.role, room.ID, newOwner)
					}
				}
				return c.Send(exitFrame)
			}
			// VỀ → return to room (prune opposing AI-only team so only the player's 5-member team remains)
			if removedBots := c.roomMgr.PruneOpposingBots(room.ID, charID); len(removedBots) > 0 {
				members := c.roomMgr.GetMembers(room.ID)
				for _, botID := range removedBots {
					c.broadcast.SendToAll(members, 0, protocol.EncodeNotifyRoomOp(1, botID, 0))
				}
			}
			members := c.roomMgr.GetMembers(room.ID)
			c.broadcast.SendToAll(members, 0, exitFrame)
			return nil
		}
		return c.Send(exitFrame)

	// === Quest System ===
	case protocol.MsgRequestQuestComplete: // 280 — complete quest
		if len(body) < 8 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		questID, _ := r.GetU32()
		choice, _ := r.GetU32()
		log.Printf("[gate] quest complete: quest=%d choice=%d", questID, choice)
		q, reward := c.questMgr.CompleteQuest(c.session.CharID, questID, choice)
		if q == nil {
			return c.Send(protocol.EncodeNotifyQuestFailed(questID))
		}
		// Give template-driven rewards
		var gainedExp int32
		var newLvl uint8
		var newExp int32
		var leveledUp bool
		if reward != nil {
			c.store.AddCurrency(c.session.CharID, 0, reward.Golden, reward.Silver)
			if reward.Exp > 0 {
				gainedExp = reward.Exp
				newLvl, newExp, leveledUp = c.store.AddCharExp(c.session.CharID, reward.Exp)
			}
			// Add fizz to stage progress
			if reward.Fizz > 0 {
				c.questMgr.AddFizz(c.session.CharID, reward.Fizz)
			}
		}
		p := c.store.GetCharacter(c.session.CharID)
		qd := protocol.QuestData{QuestID: q.QuestID, State: q.State, Count: q.Count, Field3: q.Field3, Field4: q.Field4, Field5: q.Field5, Field6: q.Field6}
		frames := [][]byte{
			protocol.EncodeNotifyQuestUpdate(qd),
			protocol.EncodeNotifyQuestRemove([]uint32{questID}),
		}
		if gainedExp > 0 {
			frames = append(frames, protocol.EncodeNotifyCharExpUpdate(uint32(newExp), gainedExp, 1))
			if leveledUp {
				frames = append(frames, protocol.EncodeNotifyAddLevel(c.session.CharID, uint32(newLvl), 1))
			}
		}
		if reward != nil && len(reward.Items) > 0 {
			var itemRewards []game.GrantedReward
			for _, it := range reward.Items {
				if it.ItemID > 0 && it.Count > 0 {
					itemRewards = append(itemRewards, game.GrantedReward{
						Kind:     "item",
						ID:       it.ItemID,
						Quantity: int32(it.Count),
					})
				}
			}
			if len(itemRewards) > 0 {
				frames = append(frames, c.grantRewardsFrames(c.session.CharID, itemRewards, 0, 0, "", 0, false)...)
			}
		}
		if p != nil {
			frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
				Cash: p.Cash, Golden: p.Golden, Silver: p.Silver,
			}))
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestQuestOpenUI: // 281 — quest open UI check
		if len(body) < 1 || c.session == nil {
			return nil
		}
		uiID := body[0]
		log.Printf("[gate] quest open UI: ui=%d", uiID)
		updated := c.questMgr.NotifyOpenUI(c.session.CharID, uiID)
		for _, q := range updated {
			qd := protocol.QuestData{QuestID: q.QuestID, State: q.State, Count: q.Count, Field3: q.Field3, Field4: q.Field4, Field5: q.Field5, Field6: q.Field6}
			c.Send(protocol.EncodeNotifyQuestUpdate(qd))
		}
		return nil

	case protocol.MsgRequestRandQuestSwitch: // 285 — switch random quest
		if len(body) < 4 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		questID, _ := r.GetU32()
		if newQ, ok := c.questMgr.SwitchRandQuest(c.session.CharID, questID); ok {
			return c.SendMulti(
				protocol.EncodeNotifyQuestRemove([]uint32{questID}),
				protocol.EncodeNotifyQuestUpdate(protocol.QuestData{
					QuestID: newQ.QuestID, State: newQ.State, Count: newQ.Count,
					Field3: newQ.Field3, Field4: newQ.Field4, Field5: newQ.Field5, Field6: newQ.Field6,
				}),
			)
		}
		return nil

	case protocol.MsgRequestStageReap: // 74 — reap stage reward
		if len(body) < 5 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		stageID, _ := r.GetU32()
		show, _ := r.GetU8()
		log.Printf("[gate] stage reap: stage=%d show=%d", stageID, show)
		if stageID >= 1000 && stageID <= 1004 {
			res, nextStage, nextSpins, nextReward, rewards := c.store.ReapLuckStage(c.session.CharID, stageID)
			frames := [][]byte{
				protocol.EncodeNotifyStageReaped(res, stageID),
				protocol.EncodeNotifyStageInfo(nextStage, nextReward, 0, 0, 0, 0, nextSpins),
			}
			if res == 0 && len(rewards) > 0 {
				frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, show == 1)...)
			}
			return c.SendMulti(frames...)
		}
		if stageID >= 1400 {
			// Growth / Accum / First Charge / VIP Gift / Newbie Login / Return Gift
			var gold, silver int32 = 200, 1000
			if stageID >= 1600 && stageID <= 1611 {
				gold = 500
				silver = 5000
			} else if stageID >= 1800 && stageID <= 1806 {
				gold = 300
				silver = 3000
			}
			c.store.AddCurrency(c.session.CharID, 0, gold, silver)
			p := c.store.GetCharacter(c.session.CharID)
			frames := [][]byte{
				protocol.EncodeNotifyStageReaped(0, stageID),
				protocol.EncodeNotifyStageClear(stageID),
			}
			if p != nil {
				frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
					Cash: p.Cash, Golden: p.Golden, Silver: p.Silver,
				}))
			}
			return c.SendMulti(frames...)
		}
		result, ok := c.questMgr.ReapStage(c.session.CharID, stageID)
		if !ok {
			return nil
		}
		// Send reward and update
		c.store.AddCurrency(c.session.CharID, 200, 100, 0) // milestone reward
		p := c.store.GetCharacter(c.session.CharID)
		frames := [][]byte{
			protocol.EncodeNotifyStageReaped(result, stageID),
			protocol.EncodeNotifyStageClear(stageID),
		}
		if p != nil {
			frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
				Cash: p.Cash, Golden: p.Golden, Silver: p.Silver,
			}))
		}
		return c.SendMulti(frames...)

	// === Sign-in (Điểm danh) ===
	case protocol.MsgRequestSignToday: // 360 — sign in today
		if c.session == nil {
			return nil
		}
		log.Printf("[gate] sign-in today for char %d", c.session.CharID)
		d, isNew := c.signMgr.SignToday(c.session.CharID)
		frames := [][]byte{
			protocol.EncodeNotifySignInInfo(d.Flag, d.VipFlag, d.Year, d.Month, d.Day, d.Count, d.Stage),
		}
		if !isNew {
			log.Printf("[gate] already signed today")
		} else {
			var rewards []game.GrantedReward
			if c.itemCatalog != nil {
				vnLoc := time.FixedZone("VN", 7*3600)
				weekday := int(time.Now().In(vnLoc).Weekday()) // 0=Sun..6=Sat
				rewards = c.itemCatalog.GetSignInDailyRewards(weekday)
			}
			if len(rewards) == 0 {
				rewards = []game.GrantedReward{{Kind: "currency", CurrName: "silver", Quantity: 5000}}
			}
			frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)...)
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestSignMark: // 361 — claim sign-in milestone
		if len(body) < 4 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		days, _ := r.GetU32()
		log.Printf("[gate] sign-in mark claim: days=%d", days)
		d, ok := c.signMgr.ClaimMark(c.session.CharID, days)
		if !ok || d == nil {
			return nil
		}
		var rewards []game.GrantedReward
		if c.itemCatalog != nil {
			rewards = c.itemCatalog.GetSignInMarkRewards(days)
		}
		if len(rewards) == 0 {
			rewards = []game.GrantedReward{
				{Kind: "currency", CurrName: "gift", Quantity: 50},
				{Kind: "currency", CurrName: "silver", Quantity: 10000},
			}
		}
		frames := [][]byte{
			protocol.EncodeNotifySignInInfo(d.Flag, d.VipFlag, d.Year, d.Month, d.Day, d.Count, d.Stage),
		}
		frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)...)
		return c.SendMulti(frames...)

	case protocol.MsgRequestSignVip: // 362 — VIP sign in
		if c.session == nil {
			return nil
		}
		log.Printf("[gate] VIP sign-in for char %d", c.session.CharID)
		d, isNew := c.signMgr.SignVip(c.session.CharID)
		frames := [][]byte{
			protocol.EncodeNotifySignInInfo(d.Flag, d.VipFlag, d.Year, d.Month, d.Day, d.Count, d.Stage),
		}
		if !isNew {
			log.Printf("[gate] already VIP signed today")
		} else {
			var rewards []game.GrantedReward
			if c.itemCatalog != nil {
				vipLv := uint8(1)
				if ch := c.store.GetCharacter(c.session.CharID); ch != nil && ch.VipLevel > 0 {
					vipLv = ch.VipLevel
				}
				rewards = c.itemCatalog.GetSignInVipRewards(vipLv)
			}
			if len(rewards) == 0 {
				rewards = []game.GrantedReward{{Kind: "currency", CurrName: "silver", Quantity: 5000}}
			}
			frames = append(frames, c.grantRewardsFrames(c.session.CharID, rewards, 0, 0, "", 0, false)...)
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestCashbackPick: // 80 — cashback pick (thẻ tháng)
		if c.session == nil {
			return nil
		}
		charID := c.session.CharID
		days, until, picked := c.store.PickMonthlyCard(charID)
		log.Printf("[gate] cashback pick for char %d -> days=%d", charID, days)
		if days <= 0 {
			return c.Send(protocol.EncodeNotifyCashbackInfo(until, picked))
		}
		rewards := []game.GrantedReward{
			{Kind: "currency", CurrName: "gift", Quantity: 100 * days},
			{Kind: "item", ID: 2600004, Quantity: days},
		}
		frames := c.grantRewardsFrames(charID, rewards, 0, 0, "", 0, false)
		frames = append(frames, protocol.EncodeNotifyCashbackInfo(until, picked))
		return c.SendMulti(frames...)

	// === Sell/Swap Items ===
	case protocol.MsgRequestSwapItem: // 150 — swap item position
		if len(body) < 10 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		contType, _ := r.GetU32()
		origin, _ := r.GetI16()
		dest, _ := r.GetI16()
		count, _ := r.GetI32()
		log.Printf("[gate] swap item: cont=%d origin=%d dest=%d count=%d", contType, origin, dest, count)
		c.store.SwapItem(c.session.CharID, uint8(contType), origin, dest)
		return c.Send(c.encodeItemList(contType, 1))

	case protocol.MsgRequestSellItem: // 151 — sell item
		if len(body) < 6 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		contType, _ := r.GetU32()
		slot, _ := r.GetI16()
		log.Printf("[gate] sell item: cont=%d slot=%d", contType, slot)
		sellPrice := c.store.SellItem(c.session.CharID, uint8(contType), slot)
		if sellPrice > 0 {
			c.store.AddCurrency(c.session.CharID, sellPrice, 0, 0)
		}
		p := c.store.GetCharacter(c.session.CharID)
		bagFrame := c.encodeItemList(contType, 1)
		var frames [][]byte
		frames = append(frames, bagFrame)
		if p != nil {
			frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
				Cash: p.Cash, Golden: p.Golden, Silver: p.Silver,
			}))
		}
		return c.SendMulti(frames...)

	// === Talent System ===
	case protocol.MsgRequestAddTalentPage: // 420
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		pageName, _ := r.GetUTF8()
		buyType, _ := r.GetU8()
		log.Printf("[gate] talent add page: name=%s buyType=%d", pageName, buyType)
		if c.talentMgr.NeedsPurchase(c.session.CharID) {
			if buyType == 0 {
				return nil
			}
			currName := "silver"
			cost := int32(50000)
			if buyType == 2 {
				currName = "cash"
				cost = 200
			} else if buyType == 3 {
				currName = "gift"
				cost = 200
			}
			if err := c.store.DeductCurrency(c.session.CharID, currName, cost); err != nil {
				log.Printf("[talent] add page deduct failed: %v", err)
				return nil
			}
			if ch := c.store.GetCharacter(c.session.CharID); ch != nil {
				_ = c.Send(protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}))
			}
		}
		page := c.talentMgr.AddPage(c.session.CharID, pageName, buyType)
		if page == nil {
			return nil
		}
		pPage := &protocol.TalentPage{UUID: page.UUID, Name: page.Name, CreateTime: page.CreateTime}
		pPage.Tree = make([]protocol.TalentGrid, len(page.Tree))
		for i, g := range page.Tree {
			pPage.Tree[i] = protocol.TalentGrid{TalentID: g.TalentID, Level: g.Level}
		}
		return c.Send(protocol.EncodeNotifyUpdateTalentPage(game.TalentOpAdd, pPage))

	case protocol.MsgRequestSaveTalentPage: // 421
		if c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		pPage, err := protocol.DecodeTalentPage(r)
		if err != nil {
			log.Printf("[gate] decode save talent page error: %v", err)
			return nil
		}
		log.Printf("[gate] talent save page: uuid=%s name=%s tree=%d", pPage.UUID, pPage.Name, len(pPage.Tree))
		gamePage := game.TalentPage{UUID: pPage.UUID, Name: pPage.Name, CreateTime: pPage.CreateTime}
		gamePage.Tree = make([]game.TalentGrid, len(pPage.Tree))
		for i, g := range pPage.Tree {
			gamePage.Tree[i] = game.TalentGrid{TalentID: g.TalentID, Level: g.Level}
		}
		saved := c.talentMgr.SavePage(c.session.CharID, gamePage)
		if saved == nil {
			return nil
		}
		respPage := &protocol.TalentPage{UUID: saved.UUID, Name: saved.Name, CreateTime: saved.CreateTime}
		respPage.Tree = make([]protocol.TalentGrid, len(saved.Tree))
		for i, g := range saved.Tree {
			respPage.Tree[i] = protocol.TalentGrid{TalentID: g.TalentID, Level: g.Level}
		}
		return c.Send(protocol.EncodeNotifyUpdateTalentPage(game.TalentOpSave, respPage))

	case protocol.MsgRequestOpTalentPage: // 422
		if len(body) < 8 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		opType, _ := r.GetU32()
		pageUUID, _ := r.GetUTF8()
		tankUUID, _ := r.GetUTF8()
		log.Printf("[gate] talent op: type=%d page=%s tank=%s", opType, pageUUID, tankUUID)

		switch opType {
		case game.TalentOpReset: // 3
			if c.talentMgr.ResetPage(c.session.CharID, pageUUID) {
				return c.Send(protocol.EncodeNotifyOpTalentPage(game.TalentOpReset, pageUUID))
			}
		case game.TalentOpDel: // 4
			if c.talentMgr.DeletePage(c.session.CharID, pageUUID) {
				return c.Send(protocol.EncodeNotifyOpTalentPage(game.TalentOpDel, pageUUID))
			}
		case game.TalentOpSetCur: // 5 — equip page to tank
			// Update tank's talPageUuid
			if tankUUID != "" {
				c.store.SetTankTalentPage(c.session.CharID, tankUUID, pageUUID)
				// Send 1151 with opType=20 (TALENT_TANK_OP)
				tank := c.store.GetTankByUUID(c.session.CharID, tankUUID)
				if tank != nil {
					return c.Send(protocol.EncodeUpdateTankInstance(toProtocolTank(tank), 20))
				}
			}
		case game.TalentOpAllPage: // 6 — request all pages
			data := c.talentMgr.GetTalentInfo(c.session.CharID)
			pages := make([]protocol.TalentPage, len(data.Pages))
			for i, p := range data.Pages {
				pages[i] = protocol.TalentPage{UUID: p.UUID, Name: p.Name, CreateTime: p.CreateTime}
				pages[i].Tree = make([]protocol.TalentGrid, len(p.Tree))
				for j, g := range p.Tree {
					pages[i].Tree[j] = protocol.TalentGrid{TalentID: g.TalentID, Level: g.Level}
				}
			}
			return c.Send(protocol.EncodeNotifyTalentInfo(pages, data.TotalPoint, data.BuyPageCount))
		case game.TalentOpCopy: // 7
			page := c.talentMgr.CopyPage(c.session.CharID, pageUUID)
			if page != nil {
				pTree := make([]protocol.TalentGrid, len(page.Tree))
				for j, g := range page.Tree {
					pTree[j] = protocol.TalentGrid{TalentID: g.TalentID, Level: g.Level}
				}
				pPage := &protocol.TalentPage{UUID: page.UUID, Name: page.Name, Tree: pTree, CreateTime: page.CreateTime}
				return c.Send(protocol.EncodeNotifyUpdateTalentPage(game.TalentOpAdd, pPage))
			}
		}
		return nil

	// === Crystal System ===
	case protocol.MsgRequestCrystalSchemeInfo: // 423
		if c.session == nil {
			return nil
		}
		log.Printf("[gate] crystal request schemes")
		schemes := c.crystalMgr.GetSchemes(c.session.CharID)
		names := c.crystalMgr.GetNames(c.session.CharID)
		freeAt := c.crystalMgr.GetFreeAt(c.session.CharID)
		wireSchemes := make([]protocol.CrystalSchemeInfo, len(schemes))
		for i, s := range schemes {
			wireSchemes[i] = protocol.CrystalSchemeInfo{SchemeID: s.SchemeID, Slots: s.Slots}
		}
		return c.SendMulti(
			protocol.EncodeNotifyCrystalSchemeInfo(wireSchemes),
			protocol.EncodeNotifyCrystalSchemeNames(names),
			protocol.EncodeNotifyCrystalMakeFreeCoolTime(freeAt),
		)

	case protocol.MsgRequestSaveCrystalScheme: // 424
		if c.session == nil {
			return nil
		}
		scheme, err := protocol.DecodeSaveCrystalScheme(body)
		if err != nil {
			log.Printf("[gate] decode save crystal scheme error: %v", err)
			return nil
		}
		log.Printf("[gate] crystal save scheme: id=%d", scheme.SchemeID)
		c.crystalMgr.SaveScheme(c.session.CharID, scheme.SchemeID, scheme.Slots)
		// Re-send all schemes
		schemes := c.crystalMgr.GetSchemes(c.session.CharID)
		wireSchemes := make([]protocol.CrystalSchemeInfo, len(schemes))
		for i, s := range schemes {
			wireSchemes[i] = protocol.CrystalSchemeInfo{SchemeID: s.SchemeID, Slots: s.Slots}
		}
		return c.Send(protocol.EncodeNotifyCrystalSchemeInfo(wireSchemes))

	case protocol.MsgRequestRenameCrystalScheme: // 425
		if c.session == nil {
			return nil
		}
		schemeID, name, err := protocol.DecodeRenameCrystalScheme(body)
		if err != nil {
			return nil
		}
		log.Printf("[gate] crystal rename: scheme=%d name=%s", schemeID, name)
		ok := c.crystalMgr.RenameScheme(c.session.CharID, schemeID, name)
		result := uint32(0) // success
		if !ok {
			result = 1 // fail
		}
		return c.SendMulti(
			protocol.EncodeNotifyRenameCrystalResult(result),
			protocol.EncodeNotifyCrystalSchemeNames(c.crystalMgr.GetNames(c.session.CharID)),
		)

	case protocol.MsgRequestCrystalForge: // 426
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		sell, items, err := protocol.DecodeCrystalForge(body)
		if err != nil || len(items) == 0 {
			return nil
		}
		log.Printf("[gate] crystal forge: sell=%v count=%d", sell, len(items))
		charID := c.session.CharID
		if sell {
			var totalSilver int32
			removed := 0
			for _, tid := range items {
				if c.store.RemoveOneItemByTemplate(charID, tid) {
					removed++
					lvl := int32((tid / 10000) % 10)
					if lvl < 1 {
						lvl = 1
					}
					totalSilver += 200 * lvl
				}
			}
			if removed == 0 {
				return c.Send(protocol.EncodeNotifyUpgradeCrystalResult(1))
			}
			c.store.AddCurrency(charID, 0, 0, totalSilver)
			ch := c.session.Character
			frames := c.encodeItemListFrames(2, 1)
			frames = append(frames,
				protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
				protocol.EncodeNotifyUpgradeCrystalResult(0),
			)
			return c.SendMulti(frames...)
		}
		// Forge/upgrade: consume input crystals (at least 1, typically 3) and grant upgraded crystal
		removed := 0
		for _, tid := range items {
			if c.store.RemoveOneItemByTemplate(charID, tid) {
				removed++
			}
		}
		if removed == 0 {
			return c.Send(protocol.EncodeNotifyUpgradeCrystalResult(1))
		}
		baseID := items[0]
		lvl := (baseID / 10000) % 10
		outID := baseID
		if lvl >= 1 && lvl < 5 {
			outID = baseID + 10000
		}
		rewards := []game.GrantedReward{{Kind: "item", ID: outID, Quantity: 1}}
		frames := c.grantRewardsFrames(charID, rewards, 0, 0, "", 0, false)
		frames = append(frames, c.encodeItemListFrames(2, 1)...)
		frames = append(frames, protocol.EncodeNotifyUpgradeCrystalResult(0))
		return c.SendMulti(frames...)

	case protocol.MsgRequestSetCurCrystalScheme: // 427
		if c.session == nil {
			return nil
		}
		schemeID, tankUUID, err := protocol.DecodeSetCurCrystalScheme(body)
		if err != nil {
			return nil
		}
		log.Printf("[gate] crystal set current scheme: scheme=%d tank=%s", schemeID, tankUUID)
		// Update tank's crystal scheme
		if tankUUID != "" {
			c.store.SetTankCrystalScheme(c.session.CharID, tankUUID, uint8(schemeID))
			tank := c.store.GetTankByUUID(c.session.CharID, tankUUID)
			if tank != nil {
				return c.Send(protocol.EncodeUpdateTankInstance(toProtocolTank(tank), 8))
			}
		}
		return nil

	case protocol.MsgRequestCrystalMake: // 430
		if c.session == nil || c.session.Character == nil {
			return nil
		}
		kind, err := protocol.DecodeCrystalMake(body)
		if err != nil {
			return nil
		}
		log.Printf("[gate] crystal make: kind=%d", kind)
		charID := c.session.CharID
		var curr string
		var cost int32
		count := 1
		switch kind {
		case 2: // free
		case 3:
			curr, cost, count = "silver", 2000, 1
		case 4:
			curr, cost, count = "silver", 18000, 10
		case 5:
			curr, cost, count = "cash", 50, 1
		case 6:
			curr, cost, count = "cash", 450, 10
		default:
			return nil
		}
		coolAt, ok := c.crystalMgr.CrystalMake(charID, kind)
		if !ok {
			return c.Send(protocol.EncodeSystemTip("Chưa hết thời gian chờ chế tạo miễn phí!"))
		}
		if cost > 0 {
			if err := c.store.DeductCurrency(charID, curr, cost); err != nil {
				return c.Send(protocol.EncodeSystemTip(err.Error()))
			}
		}
		pool := []uint32{5610101, 5610105, 5610205, 5610309, 5620101, 5620105, 5620205, 5620309}
		if kind >= 5 {
			pool = []uint32{5620101, 5620105, 5620205, 5620309, 5630101, 5630105, 5630205, 5630309}
		}
		rewards := make([]game.GrantedReward, 0, count)
		for i := 0; i < count; i++ {
			id := pool[(int(time.Now().UnixNano())+i*7)%len(pool)]
			rewards = append(rewards, game.GrantedReward{Kind: "item", ID: id, Quantity: 1})
		}
		frames := c.grantRewardsFrames(charID, rewards, 0, 0, "", 0, false)
		ch := c.session.Character
		frames = append(frames,
			protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver}),
			protocol.EncodeNotifyCrystalMakeFreeCoolTime(coolAt),
		)
		return c.SendMulti(frames...)

	// === Mail System ===
	case protocol.MsgRequestSendMail: // 270
		if c.session == nil {
			return nil
		}
		receiver, title, text, err := protocol.DecodeSendMail(body)
		if err != nil {
			log.Printf("[gate] decode send mail error: %v", err)
			return nil
		}
		log.Printf("[gate] send mail: to=%s title=%s", receiver, title)
		// Find receiver by character name first, fallback to username
		receiverChar := c.store.GetCharacterByName(receiver)
		if receiverChar == nil {
			receiverChar = c.store.GetActiveCharacterByUsername(receiver)
		}
		if receiverChar == nil {
			return c.Send(protocol.EncodeNotifyMailOperateResult(0, 3, ""))
		}
		c.mailMgr.SendMail(c.session.CharID, c.session.Character.Name, receiverChar.CharID, title, text)
		return c.Send(protocol.EncodeNotifyMailOperateResult(1, 3, ""))

	case protocol.MsgRequestMailOperate: // 271
		if c.session == nil {
			return nil
		}
		mailUUID, opType, err := protocol.DecodeRequestMailOperate(body)
		if err != nil {
			return nil
		}
		log.Printf("[gate] mail op: uuid=%s op=%d", mailUUID, opType)
		charID := c.session.CharID

		switch opType {
		case game.MailOpOpenBox: // 1 — request mail list
			mails := c.mailMgr.GetMailList(charID)
			briefs := make([]protocol.MailBriefInfo, len(mails))
			for i, m := range mails {
				briefs[i] = protocol.MailBriefInfo{
					UUID: m.UUID, SenderUUID: m.SenderUUID, Sender: m.Sender,
					Title: m.Title, ArriveTime: m.ArriveTime, MailType: m.MailType,
					MailState: m.MailState, SendMode: m.SendMode,
					AffixSign: m.AffixSign, CreateTime: m.CreateTime,
				}
			}
			return c.Send(protocol.EncodeNotifyMailList(briefs))

		case game.MailOpRead: // 4 — read mail
			mail := c.mailMgr.ReadMail(charID, mailUUID)
			if mail == nil {
				return c.Send(protocol.EncodeNotifyMailOperateResult(0, 4, mailUUID))
			}
			attach := make([]protocol.ItemInstance, len(mail.AttachmentItems))
			for i, a := range mail.AttachmentItems {
				attach[i] = protocol.ItemInstance{
					ItemUuid:   a.UUID,
					TemplateID: a.TemplateID,
					Count:      a.Count,
					Level:      1,
				}
			}
			return c.SendMulti(
				protocol.EncodeNotifyMailInsideInfo(mail.UUID, mail.Text, mail.CashNum, attach...),
				protocol.EncodeNotifyMailOperateResult(1, 4, mailUUID),
				protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(charID)),
			)

		case game.MailOpDelete: // 5 — delete
			if mailUUID != "" {
				if c.mailMgr.DeleteMail(charID, mailUUID) {
					return c.SendMulti(
						protocol.EncodeNotifyMailOperateResult(1, 5, mailUUID),
						protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(charID)),
					)
				}
				return c.Send(protocol.EncodeNotifyMailOperateResult(0, 5, mailUUID))
			}
			// Delete all read mails
			c.mailMgr.DeleteReadMails(charID)
			return c.SendMulti(
				protocol.EncodeNotifyMailOperateResult(1, 5, ""),
				protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(charID)),
			)

		case game.MailOpPickupItem: // 8 — claim
			return c.claimMailAndNotify(charID, mailUUID)
		}
		return nil

	case protocol.MsgRequestClaimMailItem: // 272
		if c.session == nil {
			return nil
		}
		mailUUID, _, err := protocol.DecodeClaimMailItem(body)
		if err != nil {
			return nil
		}
		log.Printf("[gate] claim mail item: mail=%s", mailUUID)
		return c.claimMailAndNotify(c.session.CharID, mailUUID)

	// === PvE Extended ===
	case protocol.MsgRequestSelectTutorMap: // 304
		if len(body) < 4 || c.session == nil || c.session.Character == nil {
			return nil
		}
		r := protocol.NewReader(body)
		mapID, _ := r.GetU32()
		p := c.session.Character
		log.Printf("[gate] select tutor map: char=%d map=%d", p.CharID, mapID)
		creatorBrief := c.buildCharBrief(1)
		roomName := fmt.Sprintf("PB %d", mapID)
		room := c.roomMgr.CreateRoom(roomName, 4, 0, mapID, 0, p.CharID, creatorBrief)
		room.MaxSlots = 1
		room.State = 1 // in-battle (loading)
		c.roomID = room.ID
		c.roomMgr.ResetLoaded(room.ID)
		briefs := c.roomMgr.GetMemberBriefs(room.ID)
		startFrame := protocol.EncodeNotifyStartGame(room.ID, room.MapID, 4, briefs, 0)
		if err := c.Send(startFrame); err != nil {
			return err
		}
		c.scheduleLoadingDeadline(room.ID)
		return nil

	case protocol.MsgRequestResetMapEnterCount: // 306
		if len(body) < 4 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		mapID, _ := r.GetU32()
		log.Printf("[gate] reset map enter: map=%d", mapID)
		if updated := c.pveMgr.ResetCityCount(c.session.CharID, mapID); updated != nil {
			return c.Send(protocol.EncodeUpdateCityInfo([]protocol.CityInfoWire{{
				CityID: updated.CityID, Value: updated.Value,
				EvalEasy: updated.EvalEasy, EvalDiff: updated.EvalDiff,
				DiffPass: updated.DiffPass, ResetTime: updated.ResetTime,
			}}))
		}
		return nil

	case protocol.MsgRequestSweepSoloMap: // 307
		if len(body) < 8 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		cityID, _ := r.GetU32()
		count, _ := r.GetU32()
		if count == 0 {
			count = 1
		}
		if count > 10 {
			count = 10
		}
		log.Printf("[gate] sweep solo: city=%d count=%d", cityID, count)
		// Deduct sweep tickets (8000006) if available, otherwise 10 Cash per sweep
		const sweepTicketID uint32 = 8000006
		var ticketSlot int16 = -1
		var haveTickets int32
		for _, it := range c.store.GetPlayerItems(c.session.CharID, 2) {
			if it.TemplateID == sweepTicketID && it.Count > 0 {
				haveTickets += it.Count
				if ticketSlot < 0 {
					ticketSlot = it.SlotNo
				}
			}
		}
		var frames [][]byte
		if haveTickets >= int32(count) && ticketSlot >= 0 {
			c.store.RemoveItem(c.session.CharID, 2, ticketSlot, int32(count))
			frames = append(frames, c.encodeItemListFrames(2, 1)...)
		} else if err := c.store.DeductCurrency(c.session.CharID, "cash", int32(count)*10); err != nil {
			return c.Send(protocol.EncodeSystemTip("Không đủ Vé Càn Quét hoặc Xu."))
		}
		updated, chapter, ok := c.pveMgr.SweepCity(c.session.CharID, cityID, count)
		if !ok {
			return c.Send(protocol.EncodeSystemTip("Không tìm thấy ải phụ bản."))
		}

		// Compute per-run rewards scaled by chapter
		crystalID := uint32(3800001 + uint32(chapter-1))
		if chapter > 7 {
			crystalID = 3800007
		}
		var runs []protocol.SettleAwardInfo
		var allRewards []game.GrantedReward
		for i := uint32(0); i < count; i++ {
			silverAmt := int32(500 + int32(chapter)*250)
			expAmt := int32(80 + int32(chapter)*20)
			c.store.AddCurrency(c.session.CharID, 0, 0, silverAmt)
			c.store.AddCharExp(c.session.CharID, expAmt)
			runItems := []protocol.AwardItem{
				{ItemID: crystalID, Count: 1},
				{ItemID: 3300201, Count: 2},
				{ItemID: 3300401, Count: 2},
			}
			runs = append(runs, protocol.SettleAwardInfo{
				Golden: silverAmt,
				Exp:    expAmt,
				Groups: []protocol.AwardGroup{{GroupType: 0, Items: runItems}},
			})
			allRewards = append(allRewards,
				game.GrantedReward{Kind: "item", ID: crystalID, Quantity: 1},
				game.GrantedReward{Kind: "item", ID: 3300201, Quantity: 2},
				game.GrantedReward{Kind: "item", ID: 3300401, Quantity: 2},
			)
		}
		frames = append(frames, c.grantRewardsFrames(c.session.CharID, allRewards, 0, 0, "", 0, false)...)
		frames = append(frames, protocol.EncodeNotifySweepSoloAward(runs))
		frames = append(frames, protocol.EncodeUpdateCityInfo([]protocol.CityInfoWire{{
			CityID: updated.CityID, Value: updated.Value,
			EvalEasy: updated.EvalEasy, EvalDiff: updated.EvalDiff,
			DiffPass: updated.DiffPass, ResetTime: updated.ResetTime,
		}}))
		if ch := c.store.GetCharacter(c.session.CharID); ch != nil {
			frames = append(frames, protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
				Cash: ch.Cash, Golden: ch.Golden, Silver: ch.Silver,
			}))
		}
		return c.SendMulti(frames...)

	case protocol.MsgRequestPveRecord: // 558
		if len(body) < 4 || c.session == nil {
			return nil
		}
		r := protocol.NewReader(body)
		mapID, _ := r.GetU32()
		log.Printf("[gate] pve record: map=%d", mapID)
		return c.Send(protocol.EncodeNotifyPveRecord(mapID))

	default:
		log.Printf("[%s] unhandled msg %d (%d bytes)", c.role, msgID, len(body))
		return nil
	}
}

func (c *WSConn) handleVersion(body []byte) error {
	msg, err := protocol.DecodeRequestProtocolVersion(body)
	if err != nil {
		return fmt.Errorf("decode version: %w", err)
	}
	log.Printf("[%s] version handshake: auth=%d gate=%d ver=%s",
		c.role, msg.AuthVer, msg.GateVer, msg.ClientVer)

	return c.Send(protocol.EncodeVersionOk(msg.AuthVer, msg.GateVer, msg.MixAuth))
}

// handleAuthLogin handles message 51 on the login role → responds with 901 + 906
func (c *WSConn) handleAuthLogin(body []byte) error {
	if c.role != "login" {
		return fmt.Errorf("auth login on wrong role: %s", c.role)
	}

	msg, err := protocol.DecodeRequestAuthLogin(body)
	if err != nil {
		return fmt.Errorf("decode auth login: %w", err)
	}

	log.Printf("[login] auth login: user=%s sid=%d", msg.Name, msg.ClientSid)

	char := c.store.GetActiveCharacterByUsername(msg.Name)
	if char == nil {
		return c.Send(protocol.EncodeLoginFail(-1, "Tài khoản không tồn tại."))
	}

	sess := c.store.CreateSession(char)
	c.session = sess

	log.Printf("[login] session created: key=%d charID=%d", sess.SessionKey, sess.CharID)

	// Send LoginOk (901)
	loginOk := protocol.EncodeLoginOk(
		sess.SessionKey,
		uint32(sess.ExpiresAt.Unix()),
		1, // has_char
		sess.CharID,
	)

	// Send RegionServerList (906)
	regionList := protocol.EncodeRegionServerList([]protocol.RegionInfo{
		{
			RegionID:   299001,
			RegionName: "BangBang",
			GateRealm:  "127.0.0.1",
			GatePort:   8080,
			CommRealm:  "127.0.0.1",
			CommPort:   8080,
			CurLoad:    1,
			IsPvP:      1,
			OpenTime:   0,
		},
	})

	return c.SendMulti(loginOk, regionList)
}

func toProtocolTank(t *game.PlayerTank) *protocol.TankInstance {
	if t == nil {
		return nil
	}
	return &protocol.TankInstance{
		TankUuid:       t.TankUuid,
		TankID:         t.TankID,
		TankLevel:      t.TankLevel,
		TankExp:        t.TankExp,
		ExtFlag:        t.ExtFlag,
		StthLevel:      t.StthLevel,
		ExternalID:     t.ExternalID,
		WarCount:       t.WarCount,
		WeekWarCount:   t.WeekWarCount,
		ContType:       t.ContType,
		ExistTime:      t.ExistTime,
		HaloID:         t.HaloID,
		OwnTime:        t.OwnTime,
		ProficiencyVal: t.ProficiencyVal,
		BattleGains:    t.BattleGains,
		TalPageUuid:    t.TalPageUuid,
	}
}

func toProtocolItem(it *game.PlayerItem) *protocol.ItemInstance {
	if it == nil {
		return nil
	}
	return &protocol.ItemInstance{
		ItemUuid:   it.ItemUuid,
		TemplateID: it.TemplateID,
		SlotNo:     it.SlotNo,
		Count:      it.Count,
		Level:      it.Level,
		UpLevel:    it.UpLevel,
		Exp:        it.Exp,
		Rank:       it.Rank,
		ExtFlag:    it.ExtFlag,
		LifeTime:   it.LifeTime,
		CreateTime: it.CreateTime,
	}
}

// encodeTankListFrames serializes the player's tank roster, chunking if needed to stay under 65KB.
func (c *WSConn) encodeTankListFrames(notifyType, contType uint8) [][]byte {
	if c.session == nil || c.session.Character == nil {
		return nil
	}
	p := c.session.Character
	var tanks []protocol.TankInstance
	for _, t := range p.Tanks {
		tanks = append(tanks, protocol.TankInstance{
			TankUuid:       t.TankUuid,
			TankID:         t.TankID,
			TankLevel:      t.TankLevel,
			TankExp:        t.TankExp,
			ExtFlag:        t.ExtFlag,
			StthLevel:      t.StthLevel,
			ExternalID:     t.ExternalID,
			WarCount:       t.WarCount,
			WeekWarCount:   t.WeekWarCount,
			ContType:       t.ContType,
			ExistTime:      t.ExistTime,
			HaloID:         t.HaloID,
			OwnTime:        t.OwnTime,
			StthCount:      t.StthCount,
			TalPageUuid:    t.TalPageUuid,
			ProficiencyVal: t.ProficiencyVal,
			BattleGains:    t.BattleGains,
		})
	}
	const maxTanksPerFrame = 400
	if len(tanks) <= maxTanksPerFrame {
		return [][]byte{protocol.EncodeNotifyTankList(notifyType, contType, tanks)}
	}
	var frames [][]byte
	for i := 0; i < len(tanks); i += maxTanksPerFrame {
		end := i + maxTanksPerFrame
		if end > len(tanks) {
			end = len(tanks)
		}
		nt, ct := notifyType, contType
		if i > 0 {
			nt, ct = 2, 1 // append without re-clearing or emitting tank_achieved
		}
		frames = append(frames, protocol.EncodeNotifyTankList(nt, ct, tanks[i:end]))
	}
	return frames
}

// encodeTankList serializes the player's tank roster with full levels, strengthen, etc.
func (c *WSConn) encodeTankList(notifyType, contType uint8) []byte {
	frames := c.encodeTankListFrames(notifyType, contType)
	if len(frames) == 0 {
		return nil
	}
	return frames[0]
}

// encodeItemListFrames serializes items in a specific bag container, chunking if needed to stay under 65KB.
func (c *WSConn) encodeItemListFrames(contType uint32, notifyType uint8) [][]byte {
	if c.session == nil || c.session.Character == nil {
		return nil
	}
	items := c.store.GetPlayerItems(c.session.CharID, uint8(contType))
	var protoItems []protocol.ItemInstance
	for _, it := range items {
		protoItems = append(protoItems, protocol.ItemInstance{
			ItemUuid:   it.ItemUuid,
			TemplateID: it.TemplateID,
			LifeTime:   it.LifeTime,
			ExtFlag:    it.ExtFlag,
			Count:      it.Count,
			Level:      it.Level,
			UpLevel:    it.UpLevel,
			Exp:        it.Exp,
			Rank:       it.Rank,
			UpCost:     it.UpCost,
			RankCost:   it.RankCost,
			CreateTime: it.CreateTime,
			SlotNo:     it.SlotNo,
		})
	}
	const maxItemsPerFrame = 500
	if len(protoItems) <= maxItemsPerFrame {
		return [][]byte{protocol.EncodeNotifyItemList(contType, notifyType, protoItems)}
	}
	var frames [][]byte
	for i := 0; i < len(protoItems); i += maxItemsPerFrame {
		end := i + maxItemsPerFrame
		if end > len(protoItems) {
			end = len(protoItems)
		}
		nt := notifyType
		if i > 0 {
			nt = 5 // put/append into existing container
		}
		frames = append(frames, protocol.EncodeNotifyItemList(contType, nt, protoItems[i:end]))
	}
	return frames
}

// encodeItemList serializes items in a specific bag container.
func (c *WSConn) encodeItemList(contType uint32, notifyType uint8) []byte {
	frames := c.encodeItemListFrames(contType, notifyType)
	if len(frames) == 0 {
		return nil
	}
	return frames[0]
}

// handleServerLogin handles message 54 on the gate role.
func (c *WSConn) handleServerLogin(body []byte) error {
	if c.role != "gate" {
		return fmt.Errorf("server login on wrong role: %s", c.role)
	}

	msg, err := protocol.DecodeRequestServerLogin(body)
	if err != nil {
		return fmt.Errorf("decode server login: %w", err)
	}

	log.Printf("[gate] server login: session=%d acctID=%d", msg.Session, msg.AcctID)

	sess := c.store.GetSession(msg.Session)
	if sess == nil || sess.CharID != msg.AcctID {
		return c.Send(protocol.EncodeLoginFail(-1, "Phiên đăng nhập không hợp lệ."))
	}
	c.session = sess

	chars := c.store.GetUserCharacters(sess.UserID)
	if len(chars) == 0 {
		return c.Send(protocol.BuildFrame(1011, 0, nil))
	}

	briefs := make([]protocol.CharPickInfo, 0, len(chars))
	for _, ch := range chars {
		avID := ch.AvatarID
		if avID == 0 {
			avID = 2801001
		}
		briefs = append(briefs, protocol.CharPickInfo{
			Basic: protocol.CharBasic{
				AccountOid: ch.CharID,
				Sexes:      1,
				Level:      ch.Level,
				Exp:        ch.Exp,
				AvatarID:   avID,
				Thew:       int16(ch.Thew),
				CreateTime: uint32(ch.Created.Unix()),
				Name:       ch.Name,
				CharUuid:   ch.CharUuid,
			},
			CharUuid: ch.CharUuid,
		})
	}
	return c.Send(protocol.EncodeNotifyCharList(briefs))
}

func (c *WSConn) sendWorldEnterData(p *game.Character, sess *game.Session) error {
	avID := p.AvatarID
	if avID == 0 {
		avID = 2801001
	}

	// 1005: World enter confirm
	enterConfirm := protocol.EncodeWorldEnterConfirm(p.CharID, sess.SessionKey)

	// 1016: Char data
	charData := c.encodeCharDataFrame(p)

	// Additional init data
	firstCharge := protocol.EncodeNotifyFirstCharge(0)
	hasPwd, delTicket := c.store.GetProtectPwdInfo(p.CharID)
	protectInfo := protocol.EncodeNotifyCharProtectInfo(hasPwd, delTicket)

	// 1150: Tank roster with full stats and levels (chunked to stay under 65KB)
	tankFrames := c.encodeTankListFrames(1, 0)

	// Ensure existing Lv4/Lv5+ tanks have their unlocked level skins in container 6.
	c.store.EnsureTankLevelSkins(p.CharID)

	// 1100: Bags (cont 2: VP, cont 3: Nguyên liệu, cont 4: Thời trang, cont 5: Trợ thủ, cont 6: Skin, cont 7: Decor)
	var bagFrames [][]byte
	for _, ct := range []uint32{2, 3, 4, 5, 6, 7} {
		bagFrames = append(bagFrames, c.encodeItemListFrames(ct, 1)...)
	}

	currencyUpdate := protocol.EncodeNotifyCharCurrency(&protocol.CharCurrency{
		Cash:   p.Cash,
		Golden: p.Golden,
		Silver: p.Silver,
	})
	settingFlag := protocol.EncodeNotifySettingFlag(c.store.GetSettingFlag(p.CharID))

	// Key binding / smartcast options (load saved data or default)
	charOption := protocol.EncodeNotifyCharOption(c.store.GetCharOption(p.CharID))

	// Register player as online and kick old session if already connected
	oldConn := c.broadcast.Register(p.CharID, c)
	if oldConn != nil && oldConn != c {
		log.Printf("[gate] ⚠️ char %d (%s) already connected! Kicking out previous session...", p.CharID, p.Name)
		kickFrame := protocol.EncodeCloseSessionConfirm(1) // 1 = session closed / logged in elsewhere
		_ = oldConn.Send(kickFrame)
		oldConn.Close()
	}

	c.onlineMgr.Add(&game.OnlinePlayer{
		CharID:   p.CharID,
		CharUUID: p.CharUuid,
		Name:     p.Name,
		Level:    p.Level,
		AvatarID: avID,
	})
	log.Printf("[gate] player %s (id=%d) is now online", p.Name, p.CharID)

	// === Quest / Sign-in / Metagame init ===
	c.questMgr.InitPlayer(p.CharID)

	// 1250: Quest list (chunked at 1800 quests/frame to stay under 65KB)
	questEntries := c.questMgr.GetQuests(p.CharID)
	var questData []protocol.QuestData
	for _, q := range questEntries {
		questData = append(questData, protocol.QuestData{
			QuestID: q.QuestID, State: q.State, Count: q.Count,
			Field3: q.Field3, Field4: q.Field4, Field5: q.Field5, Field6: q.Field6,
		})
	}
	var questFrames [][]byte
	const maxQuestsPerFrame = 1800
	if len(questData) <= maxQuestsPerFrame {
		questFrames = append(questFrames, protocol.EncodeNotifyQuestList(questData, 1))
	} else {
		for i := 0; i < len(questData); i += maxQuestsPerFrame {
			end := i + maxQuestsPerFrame
			if end > len(questData) {
				end = len(questData)
			}
			kind := uint32(1)
			if i > 0 {
				kind = 2 // append/merge
			}
			questFrames = append(questFrames, protocol.EncodeNotifyQuestList(questData[i:end], kind))
		}
	}

	// 1400: Sign-in info
	signData := c.signMgr.GetSignIn(p.CharID)
	signInfo := protocol.EncodeNotifySignInInfo(signData.Flag, signData.VipFlag,
		signData.Year, signData.Month, signData.Day, signData.Count, signData.Stage)

	// 1309: Stage progress (newbie 1800, VIP level gifts 1600..1611) + 1306: Luck wheel stage (1000..1004)
	initStages := []uint32{1800}
	if p.VipLevel > 0 {
		for v := uint8(1); v <= p.VipLevel && v <= 12; v++ {
			initStages = append(initStages, 1600+uint32(v-1))
		}
	}
	stageProgress := protocol.EncodeNotifyStageProgress(0, initStages, nil)
	luckStage, luckSpins, luckReward := c.store.GetLuckStageState(p.CharID)
	luckStageFrame := protocol.EncodeNotifyStageInfo(luckStage, luckReward, 0, 0, 0, 0, luckSpins)

	// 1045: Limit list (empty initial)
	limitList := protocol.EncodeNotifyLimitList(nil)

	// 1049: VIP info
	vipInfo := protocol.EncodeNotifyVipInfo(p.VipPoints, p.VipTime, 0, 0, p.SuperVipTime)

	// 81: Cashback info (Thẻ tháng)
	cashbackInfo := protocol.EncodeNotifyCashbackInfo(p.CardUntil, p.CardPicked)

	// Talent: 1452 — full talent info on login
	talentData := c.talentMgr.GetTalentInfo(p.CharID)
	talPages := make([]protocol.TalentPage, len(talentData.Pages))
	for i, tp := range talentData.Pages {
		talPages[i] = protocol.TalentPage{UUID: tp.UUID, Name: tp.Name, CreateTime: tp.CreateTime}
		talPages[i].Tree = make([]protocol.TalentGrid, len(tp.Tree))
		for j, g := range tp.Tree {
			talPages[i].Tree[j] = protocol.TalentGrid{TalentID: g.TalentID, Level: g.Level}
		}
	}
	talentInfo := protocol.EncodeNotifyTalentInfo(talPages, talentData.TotalPoint, talentData.BuyPageCount)

	// Crystal: 1454 + 1455 + 1461 on login
	crystalSchemes := c.crystalMgr.GetSchemes(p.CharID)
	wireCrystals := make([]protocol.CrystalSchemeInfo, len(crystalSchemes))
	for i, s := range crystalSchemes {
		wireCrystals[i] = protocol.CrystalSchemeInfo{SchemeID: s.SchemeID, Slots: s.Slots}
	}
	crystalInfo := protocol.EncodeNotifyCrystalSchemeInfo(wireCrystals)
	crystalNames := protocol.EncodeNotifyCrystalSchemeNames(c.crystalMgr.GetNames(p.CharID))
	crystalCool := protocol.EncodeNotifyCrystalMakeFreeCoolTime(c.crystalMgr.GetFreeAt(p.CharID))

	// Mail: 1230 unread count + 1231 initial mail list on login
	mailUnread := protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(p.CharID))
	mailList := c.encodeMailList(p.CharID)

	// PvE: 1303 city info on login
	pveInfo := c.encodeCityInfoInit(p.CharID)

	frames := [][]byte{
		enterConfirm, // 1005
		charData,     // 1016
		firstCharge,  // 1031
		protectInfo,  // 1033
	}
	frames = append(frames, tankFrames...)
	frames = append(frames, bagFrames...)
	frames = append(frames,
		currencyUpdate, // 1039
		settingFlag,    // 1036
		charOption,     // 1047
	)
	frames = append(frames, questFrames...)
	_, ownedSprays := c.store.GetSprayState(p.CharID)
	frames = append(frames,
		signInfo,       // 1400
		stageProgress,  // 1309
		luckStageFrame, // 1306
		limitList,      // 1045
		vipInfo,        // 1049
		cashbackInfo,   // 81
		talentInfo,     // 1452
		crystalInfo,    // 1454
		crystalNames,   // 1455
		crystalCool,    // 1461
		mailUnread,     // 1230
		mailList,       // 1231
		pveInfo,        // 1303
		protocol.EncodeNotifySprayList(ownedSprays),                        // 1115
		protocol.EncodeNotifyMasterPrenticeInfo(c.buildMPBriefs(p.CharID)), // 1906
		protocol.EncodeNotifyAcemList([]protocol.AcemInfoWire{
			{ID: 1001, OpenTime: uint32(time.Now().Unix()), State: 1, CheckCount: uint32(p.Level)},
			{ID: 1002, OpenTime: uint32(time.Now().Unix()), State: 1, CheckCount: uint32(len(p.Tanks))},
			{ID: 1003, OpenTime: uint32(time.Now().Unix()), State: 1, CheckCount: uint32(p.Exp)},
		}), // 1256
		func() []byte {
			c.expTimes, c.expTanks = c.store.GetExpeditionState(p.CharID)
			return protocol.EncodeNotifyExpeditionInfo(c.expTimes, c.expTanks, true, uint32(time.Now().Unix()), uint32(len(p.Tanks)))
		}(), // 1409
	)
	if err := c.SendMulti(frames...); err != nil {
		return err
	}
	if err := c.sendFriendRefresh(p.CharID); err != nil {
		return err
	}
	if g := game.GetGlobalGuildManager().GetByChar(p.CharUuid); g != nil {
		if err := c.sendFullGuildState(g, p.CharUuid); err != nil {
			return err
		}
	}
	if rejoinRoom := c.roomMgr.ReconnectBattleMember(p.CharID); rejoinRoom != nil {
		c.roomID = rejoinRoom.ID
		briefs := c.roomMgr.GetMemberBriefs(rejoinRoom.ID)
		startRoomType := rejoinRoom.Type
		if startRoomType >= 1 && startRoomType <= 9 {
			startRoomType = 2
		}
		if rejoinRoom.Battle != nil {
			if !rejoinRoom.Battle.IsFinished() {
				c.roomMgr.BeginRejoinLoad(rejoinRoom.ID, p.CharID)
				frames := [][]byte{
					protocol.EncodeEnterRoomOk(rejoinRoom.ID, rejoinRoom.OwnerID, rejoinRoom.Name, rejoinRoom.Type, rejoinRoom.Mode, rejoinRoom.MapID, rejoinRoom.Password, briefs...),
					protocol.EncodeNotifyStartGame(rejoinRoom.ID, rejoinRoom.MapID, startRoomType, briefs, 1),
				}
				for _, mid := range c.roomMgr.GetMembers(rejoinRoom.ID) {
					if mid != p.CharID {
						frames = append(frames, protocol.EncodeNotifyLoadedRate(mid, 10, 100))
					}
				}
				_ = c.SendMulti(frames...)
			}
		} else {
			_ = c.SendMulti(
				protocol.EncodeEnterRoomOk(rejoinRoom.ID, rejoinRoom.OwnerID, rejoinRoom.Name, rejoinRoom.Type, rejoinRoom.Mode, rejoinRoom.MapID, rejoinRoom.Password, briefs...),
				protocol.EncodeNotifyStartGame(rejoinRoom.ID, rejoinRoom.MapID, startRoomType, briefs, 0),
			)
		}
	}
	return nil
}

// handleWorldEnter handles message 56.
// grantRewardsFrames grants rewards to charID and builds the standard response frames:
// 1104 (NotifySettleAward popup), optional 1103 (item remove), 1102 (item add),
// optional 1100 (bag refresh), and 1039 (currency update).
// mergeGrantedRewards aggregates identical item/currency rewards when opening multiple boxes/eggs at once.
func mergeGrantedRewards(in []game.GrantedReward) []game.GrantedReward {
	out := make([]game.GrantedReward, 0, len(in))
	itemIdx := make(map[uint32]int)
	currIdx := make(map[string]int)
	tankIdx := make(map[uint32]int)
	for _, r := range in {
		switch r.Kind {
		case "item":
			if idx, ok := itemIdx[r.ID]; ok {
				out[idx].Quantity += r.Quantity
			} else {
				itemIdx[r.ID] = len(out)
				out = append(out, r)
			}
		case "currency":
			if idx, ok := currIdx[r.CurrName]; ok {
				out[idx].Quantity += r.Quantity
			} else {
				currIdx[r.CurrName] = len(out)
				out = append(out, r)
			}
		case "tank":
			qty := r.Quantity
			if qty <= 0 {
				qty = 1
			}
			if idx, ok := tankIdx[r.ID]; ok {
				out[idx].Quantity += qty
			} else {
				r.Quantity = qty
				tankIdx[r.ID] = len(out)
				out = append(out, r)
			}
		default:
			out = append(out, r)
		}
	}
	return out
}

func (c *WSConn) grantRewardsFrames(charID uint32, rewards []game.GrantedReward, contType uint32, slotNo int16, removedUUID string, remaining int32, refreshBag bool) [][]byte {
	addedItems, addedTanks := c.store.GrantBoxRewardsEx(charID, rewards, c.itemCatalog)

	awardInfo := &protocol.SettleAwardInfo{}
	var awardItems []protocol.AwardItem
	awardItemIdx := make(map[uint32]int)
	addAwardItem := func(id uint32, cnt int32) {
		if idx, ok := awardItemIdx[id]; ok {
			awardItems[idx].Count += cnt
		} else {
			awardItemIdx[id] = len(awardItems)
			awardItems = append(awardItems, protocol.AwardItem{ItemID: id, Count: cnt})
		}
	}
	var tankVec []uint32
	newTankSet := make(map[uint32]bool, len(addedTanks))
	for _, t := range addedTanks {
		newTankSet[t.TankID] = true
		tankVec = append(tankVec, t.TankID)
	}
	shownNewTank := make(map[uint32]bool)
	for _, r := range rewards {
		switch r.Kind {
		case "currency":
			switch r.CurrName {
			case "cash":
				awardInfo.Cash += r.Quantity
			case "gift":
				awardInfo.Gift += r.Quantity // xu khóa
			case "silver", "golden":
				awardInfo.Golden += r.Quantity // bạc
			}
		case "item":
			addAwardItem(r.ID, r.Quantity)
		case "tank":
			qty := r.Quantity
			if qty <= 0 {
				qty = 1
			}
			dupQty := qty
			if newTankSet[r.ID] && !shownNewTank[r.ID] {
				shownNewTank[r.ID] = true
				dupQty--
			}
			if dupQty > 0 && c.itemCatalog != nil {
				if cardID, ok := c.itemCatalog.GetTankCardItemID(r.ID); ok {
					addAwardItem(cardID, dupQty)
				}
			}
		}
	}
	if len(awardItems) > 0 {
		awardInfo.Groups = []protocol.AwardGroup{{GroupType: 0, Items: awardItems}}
	}
	awardInfo.TankVec = tankVec

	frames := [][]byte{protocol.EncodeNotifySettleAward(0, awardInfo, 1, 0)}

	if refreshBag && remaining <= 0 && removedUUID != "" {
		frames = append(frames, protocol.EncodeNotifyItemRemove(contType, []int16{slotNo}, []string{removedUUID}))
	}

	if len(addedItems) <= 50 {
		for _, it := range addedItems {
			frames = append(frames, protocol.EncodeNotifyItemAdd(protocol.PlayerItemData{
				ItemUuid:   it.ItemUuid,
				ContType:   it.ContType,
				SlotNo:     it.SlotNo,
				TemplateID: it.TemplateID,
				Count:      it.Count,
				Level:      it.Level,
				UpLevel:    it.UpLevel,
				Exp:        it.Exp,
				Rank:       it.Rank,
				UpCost:     it.UpCost,
				RankCost:   it.RankCost,
				LifeTime:   it.LifeTime,
				ExtFlag:    it.ExtFlag,
				CreateTime: it.CreateTime,
			}))
		}
	} else {
		seenCont := make(map[uint8]bool)
		for _, it := range addedItems {
			if !seenCont[it.ContType] {
				seenCont[it.ContType] = true
				frames = append(frames, c.encodeItemListFrames(uint32(it.ContType), 1)...)
			}
		}
	}

	if refreshBag {
		frames = append(frames, c.encodeItemListFrames(contType, 1)...)
	}

	if len(addedTanks) > 0 {
		protoTanks := make([]protocol.TankInstance, len(addedTanks))
		for i := range addedTanks {
			protoTanks[i] = *toProtocolTank(&addedTanks[i])
			if updated := c.questMgr.UpdateOwnTank(charID, addedTanks[i].TankID); len(updated) > 0 {
				for _, q := range updated {
					frames = append(frames, protocol.EncodeNotifyQuestUpdate(protocol.QuestData{
						QuestID: q.QuestID, State: q.State, Count: q.Count,
						Field3: q.Field3, Field4: q.Field4, Field5: q.Field5, Field6: q.Field6,
					}))
				}
			}
		}
		// notifyType=2, contType=0 updates client.tanks immediately and emits tank_achieved celebration
		frames = append(frames, protocol.EncodeNotifyTankList(2, 0, protoTanks))
	}

	if ch := c.store.GetCharacter(charID); ch != nil {
		cur := protocol.CharCurrency{
			Cash:   ch.Cash,
			Golden: ch.Golden,
			Silver: ch.Silver,
		}
		frames = append(frames, protocol.EncodeNotifyCharCurrency(&cur))
	}
	return frames
}

func (c *WSConn) handleWorldEnter(body []byte) error {
	msg, err := protocol.DecodeWorldEnterMessage(body)
	if err != nil {
		return fmt.Errorf("decode world enter: %w", err)
	}
	if c.session == nil {
		return nil
	}
	p := c.store.GetCharacterByUUIDForUser(c.session.UserID, msg.CharUuid)
	if p == nil {
		p = c.session.Character
	}
	if p == nil {
		return c.Send(protocol.EncodeLoginFail(-1, "Không tìm thấy nhân vật."))
	}
	c.session.CharID = p.CharID
	c.session.Character = p
	log.Printf("[gate] world enter: char=%s (%d)", p.Name, p.CharID)
	return c.sendWorldEnterData(p, c.session)
}

func (c *WSConn) encodeCityInfoInit(charID uint32) []byte {
	pveCities := c.pveMgr.GetCities(charID)
	wirePveCities := make([]protocol.CityInfoWire, len(pveCities))
	for i, city := range pveCities {
		wirePveCities[i] = protocol.CityInfoWire{
			CityID: city.CityID, Value: city.Value,
			EvalEasy: city.EvalEasy, EvalDiff: city.EvalDiff,
			DiffPass: city.DiffPass, ResetTime: city.ResetTime,
		}
	}
	return protocol.EncodeNotifyCityInfoInitFull(wirePveCities)
}

func (c *WSConn) encodeMailList(charID uint32) []byte {
	if c.mailMgr == nil {
		return nil
	}
	mails := c.mailMgr.GetMailList(charID)
	briefs := make([]protocol.MailBriefInfo, len(mails))
	for i, m := range mails {
		briefs[i] = protocol.MailBriefInfo{
			UUID: m.UUID, SenderUUID: m.SenderUUID, Sender: m.Sender,
			Title: m.Title, ArriveTime: m.ArriveTime, MailType: m.MailType,
			MailState: m.MailState, SendMode: m.SendMode,
			AffixSign: m.AffixSign, CreateTime: m.CreateTime,
		}
	}
	return protocol.EncodeNotifyMailList(briefs)
}

func (c *WSConn) claimMailAndNotify(charID uint32, mailUUID string) error {
	if c.mailMgr == nil {
		return nil
	}
	var rewards []game.GrantedReward
	var updatedMail *game.MailBrief
	if mailUUID == "" {
		rewards = c.mailMgr.ClaimAllMailRewards(charID)
	} else {
		rewards, updatedMail = c.mailMgr.ClaimMailRewards(charID, mailUUID)
	}
	if len(rewards) == 0 {
		// If client sent 272 (claim item) followed immediately by 271 op=8 (claim cash) for the same mail,
		// avoid reporting failure when the mail was already claimed.
		if mailUUID != "" {
			if m := c.mailMgr.ReadMail(charID, mailUUID); m != nil && m.AffixSign == 0 {
				return c.Send(protocol.EncodeNotifyMailOperateResult(1, 8, mailUUID))
			}
		}
		return c.Send(protocol.EncodeNotifyMailOperateResult(0, 8, mailUUID))
	}
	frames := c.grantRewardsFrames(charID, rewards, 0, 0, "", 0, false)
	if updatedMail != nil {
		frames = append(frames, protocol.EncodeUpdateMailBriefInfo(&protocol.MailBriefInfo{
			UUID: updatedMail.UUID, SenderUUID: updatedMail.SenderUUID, Sender: updatedMail.Sender,
			Title: updatedMail.Title, ArriveTime: updatedMail.ArriveTime, MailType: updatedMail.MailType,
			MailState: updatedMail.MailState, SendMode: updatedMail.SendMode,
			AffixSign: updatedMail.AffixSign, CreateTime: updatedMail.CreateTime,
		}))
		frames = append(frames, protocol.EncodeNotifyMailInsideInfo(updatedMail.UUID, updatedMail.Text, 0))
	} else {
		frames = append(frames, c.encodeMailList(charID))
	}
	frames = append(frames, protocol.EncodeNotifyMailOperateResult(1, 8, mailUUID))
	frames = append(frames, protocol.EncodeNotifyNoReadMailCount(c.mailMgr.GetUnreadCount(charID)))
	return c.SendMulti(frames...)
}

func activeBattleTank(p *game.Character) *game.PlayerTank {
	if p == nil || len(p.Tanks) == 0 {
		return nil
	}
	for i := range p.Tanks {
		if p.Tanks[i].ExtFlag&2 != 0 {
			return &p.Tanks[i]
		}
	}
	return &p.Tanks[0]
}

func (c *WSConn) buildPlayerBriefData(p *game.Character, activeTank *game.PlayerTank) (protocol.PlayerBriefData, uint32, uint8, uint32) {
	if p == nil {
		return protocol.PlayerBriefData{}, 10000019, 1, 0
	}
	if activeTank == nil {
		activeTank = activeBattleTank(p)
	}
	var tankID uint32 = 10000019
	var tankLvl uint8 = 1
	var extID uint32 = 0
	var haloID uint32 = 0
	var skinFrameType uint8 = 0
	if activeTank != nil {
		tankID = activeTank.TankID
		tankLvl = activeTank.TankLevel
		extID = activeTank.ExternalID
		haloID = activeTank.HaloID
		skinFrameType = activeTank.SkinFrameType
	}
	avID := p.AvatarID
	if avID == 0 {
		avID = 2801001
	}
	st, elo := c.store.GetCharStatsSnapshot(p.CharID)
	sprayID, _ := c.store.GetSprayState(p.CharID)
	equippedPetUUID := c.store.GetEquippedPet(p.CharID)
	var petItemID uint32
	var petRank, petLevel, petUpLevel uint8
	var bestPetScore int32 = -1
	for _, it := range p.Items {
		if it.ContType == 5 {
			if equippedPetUUID != "" && it.ItemUuid == equippedPetUUID {
				petItemID = it.TemplateID
				petRank = it.Rank
				petLevel = it.Level
				petUpLevel = it.UpLevel
				break
			}
			sc := int32(it.Level)*100 + int32(it.Rank)*500 + int32(it.UpLevel)*50
			if sc > bestPetScore {
				bestPetScore = sc
				petItemID = it.TemplateID
				petRank = it.Rank
				petLevel = it.Level
				petUpLevel = it.UpLevel
			}
		}
	}
	gState := game.GetGlobalGuildManager().GetCharSkillState(p.CharUuid)
	brief := protocol.PlayerBriefData{
		AcctID:           p.CharID,
		CharUUID:         p.CharUuid,
		Name:             p.Name,
		Level:            p.Level,
		AvatarID:         avID,
		VipLevel:         p.VipLevel,
		EloSection:       uint8(game.EloSectionID(elo)),
		Elo:              int16(elo),
		DecorateID:       p.DecorateID,
		HonorID:          st.EquippedHonorID,
		PetItemID:        petItemID,
		PetRank:          petRank,
		PetLevel:         petLevel,
		PetUpLevel:       petUpLevel,
		HaloID:           haloID,
		SkinFrameType:    skinFrameType,
		SprayID:          sprayID,
		ActiveGuildSkill: gState.Slots[4],
		MilitaryStar:     c.store.GetMilitaryStar(p.CharID),
	}
	return brief, tankID, tankLvl, extID
}

// buildCharBrief builds a pre-encoded ROOM_CHAR_BRIEF for the current connection's character.
func (c *WSConn) buildCharBrief(camp uint8) []byte {
	brief, tankID, tankLvl, extID := c.buildPlayerBriefData(c.session.Character, nil)
	return protocol.EncodeRoomCharBrief(brief, tankID, tankLvl, extID, camp)
}

// notifyRoomTankChange updates the room's tank state & brief and broadcasts 1711 + 1727 to all members.
func (c *WSConn) notifyRoomTankChange(room *game.Room, p *game.Character, tank *game.PlayerTank, tankCont uint32) {
	if room == nil || p == nil || tank == nil {
		return
	}
	c.roomMgr.SetMemberTank(room.ID, p.CharID, tank.TankID)
	brief, tankID, tankLvl, extID := c.buildPlayerBriefData(p, tank)
	camp := c.roomMgr.GetMemberCamp(room.ID, p.CharID)
	c.roomMgr.SetMemberBrief(room.ID, p.CharID, protocol.EncodeRoomCharBrief(brief, tankID, tankLvl, extID, camp))

	members := c.roomMgr.GetMembers(room.ID)
	changeFrame := protocol.EncodeNotifyRoomCharChange(brief, tankID, tankLvl, extID)
	tankFrame := protocol.EncodeNotifyTankSelected(p.CharID, tankID, tankCont, extID, uint32(tank.SkinFrameType), brief.ActiveGuildSkill)
	c.broadcast.SendToAll(members, 0, changeFrame)
	c.broadcast.SendToAll(members, 0, tankFrame)
}

func (c *WSConn) syncRoomTankAppearance(t *game.PlayerTank) {
	if c.session == nil || c.session.Character == nil || t == nil || c.roomMgr == nil {
		return
	}
	if room := c.roomMgr.FindRoomByMember(c.session.CharID); room != nil &&
		(t.ExtFlag&2 != 0 || c.roomMgr.GetMemberTank(room.ID, c.session.CharID) == t.TankID) {
		c.notifyRoomTankChange(room, c.session.Character, t, 0)
	}
}

func (c *WSConn) beginTankSelectPhase(room *game.Room) {
	beginTankSelectPhaseForRoom(room, c.roomMgr, c.broadcast, c)
}

func (c *WSConn) finishTankSelectAndStartGame(room *game.Room) {
	finishTankSelectAndStartGameForRoom(room, c.roomMgr, c.broadcast, c)
}

func beginTankSelectPhaseForRoom(room *game.Room, roomMgr *game.RoomManager, broadcast *game.Broadcaster, runner *WSConn) {
	pickType := uint8(1)
	if room.Type == 9 {
		pickType = 9
	}
	seq, preLocked, turnCamp, turnCount := roomMgr.StartPickPhase(room.ID, pickType)
	briefs := roomMgr.GetMemberBriefs(room.ID)
	members := roomMgr.GetMembers(room.ID)
	pickTime := uint32(30)
	if pickType == 9 {
		pickTime = 20
	}
	pairFrame := protocol.EncodeNotifyPairSceneStart(room.ID, room.MapID, pickType, briefs, preLocked, pickTime)
	broadcast.SendToAll(members, 0, pairFrame)
	if pickType == 9 && turnCamp != 0 && turnCount > 0 {
		turnFrame := protocol.EncodeNotifySceneChangeCamp(room.ID, turnCamp, pickTime, turnCount)
		broadcast.SendToAll(members, 0, turnFrame)
	}
	if len(preLocked) >= len(members) {
		finishTankSelectAndStartGameForRoom(room, roomMgr, broadcast, runner)
		return
	}
	deadline := time.Duration(pickTime+2) * time.Second
	if pickType == 9 {
		deadline = time.Duration(pickTime*2+5) * time.Second
	}
	time.AfterFunc(deadline, func() {
		if roomMgr.ForceFinishPick(room.ID, seq) {
			r := roomMgr.GetRoom(room.ID)
			if r != nil {
				finishTankSelectAndStartGameForRoom(r, roomMgr, broadcast, runner)
			}
		}
	})
}

func finishTankSelectAndStartGameForRoom(room *game.Room, roomMgr *game.RoomManager, broadcast *game.Broadcaster, runner *WSConn) {
	room.State = 1
	roomMgr.ResetLoaded(room.ID)
	memberIDs := roomMgr.GetMembers(room.ID)
	for _, mid := range memberIDs {
		if game.IsBotID(mid) {
			roomMgr.MarkLoaded(room.ID, mid)
		}
	}
	briefs := roomMgr.GetMemberBriefs(room.ID)
	startRoomType := room.Type
	if startRoomType >= 1 && startRoomType <= 9 {
		startRoomType = 2
	}
	startFrame := protocol.EncodeNotifyStartGame(room.ID, room.MapID, startRoomType, briefs, 0)
	broadcast.SendToAll(memberIDs, 0, startFrame)
	if runner != nil {
		runner.scheduleLoadingDeadline(room.ID)
	}
}

func (c *WSConn) scheduleLoadingDeadline(roomID uint32) {
	time.AfterFunc(61*time.Second, func() {
		r := c.roomMgr.GetRoom(roomID)
		if r == nil || r.State != 1 || r.Battle != nil {
			return
		}
		if c.roomMgr.SetBattleStarted(r.ID) {
			log.Printf("[battle] 61s loading deadline reached for room %d — forcing start!", r.ID)
			c.startBattle(r)
		}
	})
}

func (c *WSConn) buildBuddyBrief(ch *game.Character) protocol.BuddyBrief {
	if ch == nil {
		return protocol.BuddyBrief{}
	}
	st, elo := c.store.GetCharStatsSnapshot(ch.CharID)
	avID := ch.AvatarID
	if avID == 0 {
		avID = 2801001
	}
	online := uint8(0)
	if c.broadcast.Has(ch.CharID) {
		online = 1
	}
	return protocol.BuddyBrief{
		AccountID: ch.CharID, CharUUID: ch.CharUuid, Name: ch.Name,
		Level: ch.Level, Sex: 1, Online: online, VipLevel: ch.VipLevel,
		EloSectionID: uint8(game.EloSectionID(elo)), Elo: int16(elo),
		LastLogin: uint32(time.Now().Unix()), AvatarID: avID,
		DecorateID: ch.DecorateID, HonorID: st.EquippedHonorID,
	}
}

func (c *WSConn) encodeCharDataFrame(p *game.Character) []byte {
	avID := p.AvatarID
	if avID == 0 {
		avID = 2801001
	}
	charStats, _ := c.store.GetCharStatsSnapshot(p.CharID)
	sprayID, _ := c.store.GetSprayState(p.CharID)
	basic := protocol.CharBasic{
		AccountOid:    p.CharID,
		Sexes:         1,
		Level:         p.Level,
		VipTime:       charStats.VipTime,
		Exp:           p.Exp,
		ExpDoubleTime: charStats.ExpDoubleTime,
		VipPoints:     charStats.VipPoints,
		AvatarID:      avID,
		DecorateID:    p.DecorateID,
		SprayID:       sprayID,
		SuperVipTime:  charStats.SuperVipTime,
		Thew:          int16(p.Thew),
		ThewBuy:       int16(c.store.GetThewBuyToday(p.CharID)),
		CreateTime:    uint32(p.Created.Unix()),
		OnlineTime:    uint32(time.Now().Unix()),
		HonorID:       charStats.EquippedHonorID,
		NMilitaryStar: c.store.GetMilitaryStar(p.CharID),
		Name:          p.Name,
		CharUuid:      p.CharUuid,
		GmLevel:       p.GmLevel,
	}
	currency := protocol.CharCurrency{
		Cash:    p.Cash,
		Golden:  p.Golden,
		Silver:  p.Silver,
		Honor:   0,
		Crystal: 0,
	}
	technoVec := make([]int32, 11)
	return protocol.EncodeNotifyCharData(&basic, &currency, "", technoVec)
}

func (c *WSConn) encodeGuildMembers(g *game.Guild, teamID uint32) []byte {
	var members []*game.GuildMember
	for _, m := range g.Members {
		if m.TeamID == teamID {
			members = append(members, m)
		}
	}
	return protocol.EncodeNotifyTeamMember(g.ID, teamID, members)
}

func findGuildTeamName(g *game.Guild, tid uint32) (string, bool) {
	if g == nil {
		return "", false
	}
	for _, t := range g.Teams {
		if t.ID == tid {
			return t.Name, true
		}
	}
	return "", false
}

func (c *WSConn) buildFullGuildStateFrames(g *game.Guild, selfUUID string) [][]byte {
	if g == nil {
		return nil
	}
	selfTeam := uint32(0)
	joinedToday := int32(0)
	today := uint32(time.Now().Unix()) / 86400
	if mem := g.Members[selfUUID]; mem != nil {
		selfTeam = mem.TeamID
		if mem.JoinedDay == today {
			joinedToday = 1
		}
	}
	var buddies []protocol.BuddyBrief
	for _, mem := range g.Members {
		fc := c.store.GetCharacter(mem.AcctID)
		if fc == nil && mem.CharUUID != "" {
			fc = c.store.GetCharacterByUUID(mem.CharUUID)
		}
		if fc != nil {
			buddies = append(buddies, c.buildBuddyBrief(fc))
		}
	}
	st := game.GetGlobalGuildManager().GetCharSkillState(selfUUID)
	frames := [][]byte{
		protocol.EncodeNotifyBuddyBrief(buddies),
		protocol.EncodeNotifyGuildInfo(g, selfTeam),
		protocol.EncodeNotifyGuildSkillInfo(g.Skills),
		encodeGuildSkillSlotsFrame(st),
		encodeGuildSkillLearnedFrame(1351, st.Learned),
	}
	for _, t := range g.Teams {
		frames = append(frames, c.encodeGuildMembers(g, t.ID))
	}
	if len(g.Applies) > 0 && (g.LeaderUUID == selfUUID || g.ViceUUID == selfUUID) {
		frames = append(frames, protocol.EncodeNotifyJoinApplyLogin(int32(len(g.Applies))))
	}
	frames = append(frames, protocol.EncodeNotifyLimitEntries([]protocol.LimitEntry{
		{ID: 2, Value: joinedToday}, // joined_today
		{ID: 12, Value: 0},          // silver_donation
		{ID: 220, Value: 0},         // cash_donation
	}))
	return frames
}

func (c *WSConn) sendFullGuildState(g *game.Guild, selfUUID string) error {
	frames := c.buildFullGuildStateFrames(g, selfUUID)
	if len(frames) == 0 {
		return nil
	}
	return c.SendMulti(frames...)
}

func encodeGuildSkillSlotsFrame(st game.CharGuildSkillState) []byte {
	w := protocol.NewWriter()
	w.PutU16(9)
	for i := uint32(0); i < 9; i++ {
		sk := st.Slots[i]
		lv := st.Learned[sk]
		w.PutU32(i)
		w.PutU32(sk)
		w.PutU32(lv)
	}
	w.PutU32(st.Flag)
	return protocol.BuildFrame(1350, 0, w.Bytes())
}

func encodeGuildSkillLearnedFrame(msgID int16, m map[uint32]uint32) []byte {
	w := protocol.NewWriter()
	w.PutU16(uint16(len(m)))
	for id, lv := range m {
		w.PutU32(id)
		w.PutU32(lv)
	}
	w.PutU32(1) // reset=1
	return protocol.BuildFrame(msgID, 0, w.Bytes())
}

func (c *WSConn) sendFriendRefresh(charID uint32) error {
	sm := game.GetGlobalSocialManager()
	fIDs := sm.GetFriends(charID)
	bIDs := sm.GetBlacklist(charID)
	var friends []protocol.BuddyBrief
	var friendUUIDs, blackUUIDs []string
	for _, id := range fIDs {
		if fc := c.store.GetCharacter(id); fc != nil {
			friends = append(friends, c.buildBuddyBrief(fc))
			friendUUIDs = append(friendUUIDs, fc.CharUuid)
		}
	}
	for _, id := range bIDs {
		if bc := c.store.GetCharacter(id); bc != nil {
			blackUUIDs = append(blackUUIDs, bc.CharUuid)
		}
	}
	applies := sm.GetApplies(charID)
	return c.SendMulti(
		protocol.EncodeNotifyRelationInit(friendUUIDs, blackUUIDs),
		protocol.EncodeNotifyInitFriendData(friends),
		protocol.EncodeNotifyFriendApplyCount(uint8(len(applies))),
	)
}

type rouletteWinner struct {
	name   string
	rollID uint32
	count  uint32
	ts     uint32
}

var (
	rouletteWinnersMu sync.Mutex
	rouletteWinners   = make(map[uint32][]rouletteWinner)
)

func recordRouletteWinner(kind uint32, name string, rollID, count uint32) {
	rouletteWinnersMu.Lock()
	defer rouletteWinnersMu.Unlock()
	list := append([]rouletteWinner{{
		name:   name,
		rollID: rollID,
		count:  count,
		ts:     uint32(time.Now().Unix()),
	}}, rouletteWinners[kind]...)
	if len(list) > 20 {
		list = list[:20]
	}
	rouletteWinners[kind] = list
}

func getRouletteWinners(kind uint32) []rouletteWinner {
	rouletteWinnersMu.Lock()
	defer rouletteWinnersMu.Unlock()
	src := rouletteWinners[kind]
	out := make([]rouletteWinner, len(src))
	copy(out, src)
	return out
}
