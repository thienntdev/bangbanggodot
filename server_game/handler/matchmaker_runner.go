package handler

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type pendingMatchConfirm struct {
	room       *game.Room
	runner     *WSConn
	roomMgr    *game.RoomManager
	broadcast  *game.Broadcaster
	humans     map[uint32]bool // charID -> confirmed
	total      int32
	botCount   int32
	createdAt  time.Time
}

var (
	pendingConfirmMu sync.Mutex
	pendingConfirms  = make(map[uint32]*pendingMatchConfirm) // roomID -> pending confirm
)

// ConfirmMatchedRoom records a human player's confirmation (C→S 619) for a pending matched room.
// When all human players confirm, it broadcasts 1741 + 1701 + 1705 and starts the 61s loading timer.
func ConfirmMatchedRoom(charID, sceneID uint32) bool {
	pendingConfirmMu.Lock()
	pm, ok := pendingConfirms[sceneID]
	if !ok {
		pendingConfirmMu.Unlock()
		return false
	}
	if _, isHuman := pm.humans[charID]; !isHuman {
		pendingConfirmMu.Unlock()
		return false
	}
	pm.humans[charID] = true
	confirmed := pm.botCount
	allConfirmed := true
	for _, done := range pm.humans {
		if done {
			confirmed++
		} else {
			allConfirmed = false
		}
	}
	if allConfirmed {
		delete(pendingConfirms, sceneID)
	}
	pendingConfirmMu.Unlock()

	memberIDs := pm.roomMgr.GetMembers(pm.room.ID)
	confirmFrame := protocol.EncodeNotifyMatchConfirmCount(confirmed)
	for _, mid := range memberIDs {
		if !game.IsBotID(mid) {
			pm.broadcast.SendTo(mid, confirmFrame)
		}
	}
	if allConfirmed {
		launchMatchedRoom(pm.room, pm.roomMgr, pm.broadcast, pm.runner)
	}
	return true
}

func launchMatchedRoom(room *game.Room, roomMgr *game.RoomManager, broadcast *game.Broadcaster, runner *WSConn) {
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
	stopMatchFrame := protocol.EncodeNotifyStopMatch()
	enterRoomFrame := protocol.EncodeEnterRoomOk(room.ID, room.OwnerID, room.Name, room.Type, room.Mode, room.MapID, room.Password, briefs...)
	startFrame := protocol.EncodeNotifyStartGame(room.ID, room.MapID, startRoomType, briefs, 0)

	for _, mid := range memberIDs {
		if !game.IsBotID(mid) {
			broadcast.SendTo(mid, stopMatchFrame)
			broadcast.SendTo(mid, enterRoomFrame)
			broadcast.SendTo(mid, startFrame)
		}
	}
	log.Printf("[matchmaker] launched room=%d type=%d map=%d players=%v", room.ID, room.Type, room.MapID, memberIDs)

	roomIDForTimer := room.ID
	time.AfterFunc(61*time.Second, func() {
		r := roomMgr.GetRoom(roomIDForTimer)
		if r == nil || r.State != 1 || r.Battle != nil {
			return
		}
		if roomMgr.SetBattleStarted(r.ID) {
			log.Printf("[battle] 61s loading deadline reached for matched room %d — forcing start!", r.ID)
			runner.startBattle(r)
		}
	})
}

// StartMatchmakerLoop runs a 1-second ticker that pairs queued players by Elo/mode
// and launches matched rooms with the standard battle_loading + 61s deadline flow.
func StartMatchmakerLoop(
	ctx context.Context,
	store *game.Store,
	roomMgr *game.RoomManager,
	broadcast *game.Broadcaster,
	questMgr *game.QuestManager,
	signMgr *game.SignInManager,
	talentMgr *game.TalentManager,
	crystalMgr *game.CrystalManager,
	mailMgr *game.MailManager,
	pveMgr *game.PveManager,
	itemCatalog *game.ItemCatalog,
) {
	// Helper WSConn (no socket) used to invoke startBattle / battleTickLoop for matched rooms.
	runner := NewWSConn(nil, store, roomMgr, nil, broadcast, "matchmaker", questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, itemCatalog)
	mm := game.GetGlobalMatchmaker()

	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				matches := mm.FindMatches(now)
				for _, m := range matches {
					if len(m.Players) < 2 {
						continue
					}
					owner := m.Players[0]
					mapID := game.RandomMapID()
					roomName := fmt.Sprintf("Match #%d", owner.CharID)
					room := roomMgr.CreateRoom(roomName, m.RoomType, 1, mapID, 0, owner.CharID, owner.Brief)
					for _, p := range m.Players[1:] {
						brief := p.Brief
						if game.IsBotID(p.CharID) && len(brief) == 0 {
							bData := protocol.PlayerBriefData{
								AcctID:     p.CharID,
								CharUUID:   fmt.Sprintf("bot-%d", p.CharID),
								Name:       game.BotDisplayName(p.CharID),
								Level:      10,
								AvatarID:   2801001,
								EloSection: uint8(game.EloSectionID(p.Elo)),
								Elo:        int16(p.Elo),
							}
							brief = protocol.EncodeRoomCharBrief(bData, game.BotTankID(p.CharID), 1, 0, p.Camp)
						}
						roomMgr.AddMember(room.ID, p.CharID, brief, p.Camp)
					}
					humans := make(map[uint32]bool)
					var botCount int32
					for _, p := range m.Players {
						if game.IsBotID(p.CharID) {
							botCount++
						} else {
							humans[p.CharID] = false
						}
					}
					pm := &pendingMatchConfirm{
						room:      room,
						runner:    runner,
						roomMgr:   roomMgr,
						broadcast: broadcast,
						humans:    humans,
						total:     int32(len(m.Players)),
						botCount:  botCount,
						createdAt: time.Now(),
					}
					pendingConfirmMu.Lock()
					pendingConfirms[room.ID] = pm
					pendingConfirmMu.Unlock()

					readyFrame := protocol.EncodeNotifyMatchReady(15, pm.total, pm.botCount, pm.botCount, room.ID)
					for hid := range humans {
						broadcast.SendTo(hid, readyFrame)
					}
					log.Printf("[matchmaker] pending confirm room=%d total=%d bots=%d", room.ID, pm.total, pm.botCount)

					roomIDForConfirm := room.ID
					time.AfterFunc(16*time.Second, func() {
						pendingConfirmMu.Lock()
						expired, exists := pendingConfirms[roomIDForConfirm]
						if exists {
							delete(pendingConfirms, roomIDForConfirm)
						}
						pendingConfirmMu.Unlock()
						if exists {
							cancelFrame := protocol.EncodeNotifyMatchCancel()
							for hid := range expired.humans {
								broadcast.SendTo(hid, cancelFrame)
							}
							roomMgr.RemoveRoom(roomIDForConfirm)
							log.Printf("[matchmaker] match confirm timed out for room=%d", roomIDForConfirm)
						}
					})
				}
			}
		}
	}()
}
