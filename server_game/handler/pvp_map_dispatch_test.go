package handler

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"

	"github.com/gorilla/websocket"
)

func TestPvPMapDispatch_DeathModeBO3AndMap70Portals(t *testing.T) {
	staticDir := filepath.Join("..", "..", "server", "public")
	if _, err := os.Stat(filepath.Join(staticDir, "godot", "a", "m", "30", "map.json")); err != nil {
		t.Skipf("static maps missing: %v", err)
	}

	roomMgr := game.NewRoomManager()
	roomMgr.StaticDir = staticDir
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	// 1. Death Mode Map 30 through WSConn.processTick -> kill camp 2 in Round 1 -> Round 2 -> Match Win
	room := roomMgr.CreateRoom("pvp-death-30", 30, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000001)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 1092, 852)
	roomMgr.SetMemberPos(room.ID, 201, 1150, 852)

	dur, wt, mt := game.GetMapBattleRule(30)
	bs := game.NewBattleState(dur)
	bs.MapID = 30
	bs.ModeType = mt
	bs.WinTarget = wt
	bs.AddMember(101, 3000, 1, 10000001, 1092, 852)
	bs.AddMember(201, 3000, 2, 10000001, 1150, 852)
	bs.IntroUntil = time.Now().UnixMilli() - 1000
	bs.IntroCleared = true
	bs.InitModeAndMapFeatures(time.Now().UnixMilli() - 1000)
	bs.IntroUntil = time.Now().UnixMilli() - 1000
	bs.Mode.RoundStartAt = bs.IntroUntil
	room.Battle = bs

	// Round 1 wipe
	bs.ApplyAreaHit(101, 1, game.AreaHitEvent{Shape: "circle", StartX: 1150, StartY: 852, Radius: 100, DamageMult: 100, School: "true"}, map[uint32]*game.MemberPos{
		101: {X: 1092, Y: 852}, 201: {X: 1150, Y: 852},
	}, time.Now().UnixMilli())
	c.processTick(room)

	if bs.Finished {
		t.Fatalf("expected Death Mode map 30 NOT to finish after Round 1, scores=%+v", bs.GetScores())
	}
	if scores := bs.GetScores(); scores[1] != 1 {
		t.Fatalf("expected Round 1 score [1]=1 via dispatch, got %+v", scores)
	}

	// Verify Round 2 transition resets handler room positions and revives members
	bs.Mode.DeathRoundResetAt = time.Now().UnixMilli() - 10
	c.processTick(room)
	if bs.Mode.Round != 2 || !bs.GetMemberState(201).Alive {
		t.Fatalf("expected Round 2 reset with revived 201, round=%d alive=%v", bs.Mode.Round, bs.GetMemberState(201).Alive)
	}

	// 2. Map 35 portals + Dynamic Robos loading via handler setup
	bs35 := game.NewBattleState(240000)
	bs35.MapID = 35
	bs35.MapFeat.Portals = game.LoadMapPortals(staticDir, 35)
	bs35.MapFeat.Chunk9 = game.LoadMapChunk9Data(staticDir, 35)
	bs35.InitModeAndMapFeatures(time.Now().UnixMilli())
	dyn := bs35.DynamicMapSpawnNPCs()
	if len(bs35.SnapshotPortals()) != 4 || len(dyn) != 2 {
		t.Fatalf("expected 4 portals + 2 dynamic robos on map 35, got portals=%d dyn=%d", len(bs35.SnapshotPortals()), len(dyn))
	}
}

func TestPvPMapDispatch_RejoinShowsLoadingAndWaitsFor605(t *testing.T) {
	store := game.NewStore()
	cat := game.NewItemCatalog()
	questMgr := game.NewQuestManager()
	signMgr := game.NewSignInManager()
	talentMgr := game.NewTalentManager()
	crystalMgr := game.NewCrystalManager()
	mailMgr := game.NewMailManager()
	pveMgr := game.NewPveManager()
	roomMgr := game.NewRoomManager()
	onlineMgr := game.NewOnlineTracker()
	broadcast := game.NewBroadcaster()

	if _, err := store.Register("rejoin_load_user", "pass1234"); err != nil {
		t.Fatalf("register: %v", err)
	}
	ch := store.GetActiveCharacterByUsername("rejoin_load_user")
	if ch == nil {
		t.Fatal("missing active character")
	}

	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		role := strings.TrimPrefix(r.URL.Path, "/ws/")
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		ws := NewWSConn(conn, store, roomMgr, onlineMgr, broadcast, role, questMgr, signMgr, talentMgr, crystalMgr, mailMgr, pveMgr, cat)
		ws.HandleLoop()
	}))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	dial := func(role string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/"+role, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", role, err)
		}
		_, data, err := c.ReadMessage()
		if err != nil || len(data) < 2 || binary.LittleEndian.Uint16(data[:2]) != 0 {
			t.Fatalf("%s greeting failed: %v", role, err)
		}
		return c
	}

	readUntil := func(c *websocket.Conn, stopOn int16) []testWireFrame {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		defer c.SetReadDeadline(time.Time{})
		var out []testWireFrame
		var buf []byte
		for {
			_, data, err := c.ReadMessage()
			if err != nil {
				t.Fatalf("readUntil(%d) err: %v", stopOn, err)
			}
			buf = append(buf, data...)
			hitStop := false
			for len(buf) >= 2 {
				l := int(binary.LittleEndian.Uint16(buf[:2]))
				if l < 8 || len(buf) < l {
					break
				}
				mid := int16(binary.LittleEndian.Uint16(buf[2:4]))
				out = append(out, testWireFrame{
					msgID: mid,
					body:  append([]byte(nil), buf[8:l]...),
				})
				if mid == stopOn {
					hitStop = true
				}
				buf = buf[l:]
			}
			if hitStop {
				return out
			}
		}
	}

	// 1. Login WS to get session key + acctID (same flow as ws_login_test.go)
	loginConn := dial("login")
	w := protocol.NewWriter()
	w.PutU32(3)
	w.PutU32(18)
	w.PutU32(0)
	w.PutUTF8("1.0.1.8480")
	_ = loginConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestProtocolVersion, 0, w.Bytes()))
	w2 := protocol.NewWriter()
	w2.PutU8(0)
	w2.PutUTF8("rejoin_load_user")
	w2.PutUTF8("tok")
	w2.PutUTF8("1")
	w2.PutUTF8("")
	w2.PutUTF8("")
	w2.PutUTF8("")
	w2.PutUTF8("")
	w2.PutUTF8("")
	w2.PutU32(299001)
	_ = loginConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestAuthLogin, 0, w2.Bytes()))
	loginFrames := readUntil(loginConn, 906)
	_ = loginConn.Close()
	var sessKey, acctID uint32
	for _, f := range loginFrames {
		if f.msgID == 901 && len(f.body) >= 16 {
			sessKey = binary.LittleEndian.Uint32(f.body[0:4])
			acctID = binary.LittleEndian.Uint32(f.body[12:16])
		}
	}
	if sessKey == 0 || acctID == 0 {
		t.Fatalf("failed ws login: frames=%d", len(loginFrames))
	}

	// 2. Seed an ongoing battle room and disconnect human member
	botID := game.BotIDMin + 1
	briefHuman := protocol.EncodeRoomCharBrief(protocol.PlayerBriefData{AcctID: ch.CharID, CharUUID: ch.CharUuid, Name: ch.Name, Level: ch.Level}, 10000001, 1, 0, 1)
	briefBot := protocol.EncodeRoomCharBrief(protocol.PlayerBriefData{AcctID: botID, Name: "Bot", Level: 1}, 10000019, 1, 0, 2)
	room := roomMgr.CreateRoom("rejoin-loading", 2, 1, 4, 0, ch.CharID, briefHuman)
	roomMgr.AddMember(room.ID, botID, briefBot, 2)
	room.State = 1
	room.BattleStarted = true
	roomMgr.MarkLoaded(room.ID, ch.CharID)
	roomMgr.MarkLoaded(room.ID, botID)
	roomMgr.SetMemberTank(room.ID, ch.CharID, 10000001)
	roomMgr.SetMemberTank(room.ID, botID, 10000019)
	roomMgr.SetMemberSkills(room.ID, ch.CharID, game.GetTankConfig(10000001).SkillArray())
	roomMgr.SetMemberSkills(room.ID, botID, game.GetTankConfig(10000019).SkillArray())
	roomMgr.SetMemberPos(room.ID, ch.CharID, 396, 612)
	roomMgr.SetMemberPos(room.ID, botID, 1404, 756)
	bs := game.NewBattleState(240000)
	bs.MapID = 4
	bs.ModeType = 3
	bs.WinTarget = 25
	bs.AddMember(ch.CharID, 3000, 1, 10000001, 396, 612)
	bs.AddMember(botID, 3000, 2, 10000019, 1404, 756)
	room.Battle = bs
	roomMgr.MarkBattleDisconnected(ch.CharID)

	// 3. Reconnect via gate + WorldEnter -> must get 1705 with enterType=1 and NO 1550/1586 yet
	gateConn := dial("gate")
	defer gateConn.Close()
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestProtocolVersion, 0, w.Bytes()))
	wl := protocol.NewWriter()
	wl.PutU32(sessKey)
	wl.PutU32(acctID)
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestServerLogin, 0, wl.Bytes()))
	_ = readUntil(gateConn, 1014)

	we := protocol.NewWriter()
	we.PutUTF8(ch.CharUuid)
	we.PutUTF8("")
	we.PutU32(0)
	we.PutUTF8("")
	we.PutI16(0)
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgWorldEnterMessage, 0, we.Bytes()))
	entryFrames := readUntil(gateConn, protocol.MsgNotifyLoadedRate)

	var startEnterType uint8 = 255
	var got1550, got1586, got1709 bool
	for _, f := range entryFrames {
		switch f.msgID {
		case protocol.MsgNotifyStartGame:
			if len(f.body) > 0 {
				startEnterType = f.body[len(f.body)-1]
			}
		case protocol.MsgNotifySelfData:
			got1550 = true
		case protocol.MsgNotifyBattleEnter:
			got1586 = true
		case protocol.MsgNotifyLoadedRate:
			got1709 = true
		}
	}
	if startEnterType != 1 {
		t.Fatalf("expected 1705 enterType=1 (reconnect) on rejoin login, got %d", startEnterType)
	}
	if got1550 || got1586 {
		t.Fatalf("expected battle entry packets (1550=%v, 1586=%v) to wait until client finishes battle_loading", got1550, got1586)
	}
	if !got1709 {
		t.Fatalf("expected 1709 loaded rate for existing members while rejoining")
	}
	for _, id := range roomMgr.ActiveBattleRecipients(room.ID) {
		if id == ch.CharID {
			t.Fatalf("expected reconnecting player %d to be excluded from ActiveBattleRecipients while loading", ch.CharID)
		}
	}

	// 4. Send 605 at 50% -> still loading, no 1550/1586 yet
	p50 := protocol.NewWriter()
	p50.PutU32(room.ID)
	p50.PutU32(ch.CharID)
	p50.PutU32(10)
	p50.PutU32(50)
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgSyncLoadAndDelay, 0, p50.Bytes()))
	midFrames := readUntil(gateConn, protocol.MsgNotifyLoadedRate)
	for _, f := range midFrames {
		if f.msgID == protocol.MsgNotifySelfData || f.msgID == protocol.MsgNotifyBattleEnter {
			t.Fatalf("unexpected %d while load progress is only 50%%", f.msgID)
		}
	}

	// 5. Send 605 at 100% -> server now delivers live snapshot (1550 + 1551 + 1586 + 1561)
	p100 := protocol.NewWriter()
	p100.PutU32(room.ID)
	p100.PutU32(ch.CharID)
	p100.PutU32(10)
	p100.PutU32(100)
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgSyncLoadAndDelay, 0, p100.Bytes()))
	enterFrames := readUntil(gateConn, protocol.MsgNotifySceneStat)
	var has1550, has1551, has1586, has1561 bool
	for _, f := range enterFrames {
		switch f.msgID {
		case protocol.MsgNotifySelfData:
			has1550 = true
		case protocol.MsgNotifyOtherList:
			has1551 = true
		case protocol.MsgNotifyBattleEnter:
			has1586 = true
		case protocol.MsgNotifySceneStat:
			has1561 = true
		}
	}
	if !has1550 || !has1551 || !has1586 || !has1561 {
		t.Fatalf("expected rejoin snapshot after 605(100%%): 1550=%v 1551=%v 1586=%v 1561=%v", has1550, has1551, has1586, has1561)
	}
	foundRecipient := false
	for _, id := range roomMgr.ActiveBattleRecipients(room.ID) {
		if id == ch.CharID {
			foundRecipient = true
			break
		}
	}
	if !foundRecipient {
		t.Fatalf("expected player %d restored into ActiveBattleRecipients after 605(100%%)", ch.CharID)
	}
}

type dropTestSender struct {
	frames [][]byte
}

func (s *dropTestSender) Send(frame []byte) error {
	cp := make([]byte, len(frame))
	copy(cp, frame)
	s.frames = append(s.frames, cp)
	return nil
}

func (s *dropTestSender) Close() {}

func TestPvPMapDispatch_AirDrop1563AndStealthBreak(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "gate",
	}

	const charID uint32 = 900101
	room := roomMgr.CreateRoom("airdrop-test", 14, 1, 1, 0, charID, nil)
	if room == nil {
		t.Fatalf("failed to create room")
	}
	roomMgr.SetMemberTank(room.ID, charID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, charID, 10000019)
	roomMgr.SetMemberPos(room.ID, charID, 200, 200)
	room.Battle = game.NewBattleState(180000)
	room.Battle.MapID = 14
	room.Battle.ModeType = 1
	nowMS := time.Now().UnixMilli()
	room.Battle.StartTime = nowMS - 5000
	room.Battle.IntroUntil = 0
	room.Battle.AddMember(charID, 3000, 1, 10000019, 200, 200)

	sender := &dropTestSender{}
	broadcast.Register(charID, sender)
	defer broadcast.Unregister(charID, sender)

	// 1. Broadcast AirDropAlerts (1563) and AddDrops (1556 with kind=4 << 26)
	dropID := uint32((4 << 26) | 7)
	c.broadcastTickResult(room, room.Battle, room.Members, game.TickResult{
		AirDropAlerts: []game.AddDropEvent{{DropID: dropID, TemplateID: 413, X: 600, Y: 400}},
		AddDrops:      []game.AddDropEvent{{DropID: dropID, TemplateID: 413, X: 600, Y: 400}},
	})

	if len(sender.frames) < 2 {
		t.Fatalf("expected at least 2 frames (1563 + 1556), got %d", len(sender.frames))
	}
	frameMsgID := func(f []byte) int16 { return int16(binary.LittleEndian.Uint16(f[2:4])) }
	if frameMsgID(sender.frames[0]) != protocol.MsgNotifyAirDropProp {
		t.Fatalf("expected first frame MsgNotifyAirDropProp (1563), got %d", frameMsgID(sender.frames[0]))
	}
	gotAlertPropID := binary.LittleEndian.Uint32(sender.frames[0][12:16])
	if gotAlertPropID != dropID || (gotAlertPropID>>26) != 4 {
		t.Fatalf("unexpected 1563 propID=%#x", gotAlertPropID)
	}
	if frameMsgID(sender.frames[1]) != protocol.MsgNotifyAddObject {
		t.Fatalf("expected second frame MsgNotifyAddObject (1556), got %d", frameMsgID(sender.frames[1]))
	}
	gotAddObjID := binary.LittleEndian.Uint32(sender.frames[1][12:16])
	if gotAddObjID != dropID || (gotAddObjID>>26) != 4 {
		t.Fatalf("expected 1556 objID kind 4 (%#x), got %#x", dropID, gotAddObjID)
	}

	// 2. Active attack breaks stealth buff 30105 and emits 1559 remove buff
	sender.frames = nil
	room.Battle.ApplyBuff(game.BuffEvent{
		TargetID:   charID,
		CasterID:   charID,
		TemplateID: 30105,
		InstID:     30105,
		Stacks:     1,
		DurationMS: 10000,
	}, charID, nowMS)
	if ok := c.executeActorSkill(room, charID, 10000019, 0, 0, 500, 200, nowMS); !ok {
		t.Fatalf("expected basic attack cast to succeed")
	}
	foundRemove30105 := false
	for _, f := range sender.frames {
		if frameMsgID(f) == protocol.MsgNotifyRemoveBuff && len(f) >= 16 {
			inst := binary.LittleEndian.Uint32(f[12:16])
			if inst == 30105 {
				foundRemove30105 = true
				break
			}
		}
	}
	if !foundRemove30105 {
		t.Fatalf("expected MsgNotifyRemoveBuff (1559) for stealth 30105 on active shot")
	}
}
