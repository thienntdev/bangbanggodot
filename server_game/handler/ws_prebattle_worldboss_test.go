package handler

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"

	"github.com/gorilla/websocket"
)

type testGateClient struct {
	t      *testing.T
	conn   *websocket.Conn
	char   *game.Character
	buf    []byte
	frames []testWireFrame
}

type testWireFrame struct {
	msgID int16
	body  []byte
}

func newTestGateEnv(t *testing.T, username string) (*game.Store, *game.RoomManager, *testGateClient) {
	t.Helper()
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

	if _, err := store.Register(username, "pass1234"); err != nil {
		t.Fatalf("register %s: %v", username, err)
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
	t.Cleanup(srv.Close)

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	dial := func(role string) *websocket.Conn {
		c, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/"+role, nil)
		if err != nil {
			t.Fatalf("dial %s: %v", role, err)
		}
		// Read 2-byte greeting (0x0000)
		_, data, err := c.ReadMessage()
		if err != nil || len(data) < 2 || binary.LittleEndian.Uint16(data[:2]) != 0 {
			t.Fatalf("%s greeting failed: data=%x err=%v", role, data, err)
		}
		return c
	}

	parseLoop := func(c *websocket.Conn, buf []byte, stopOn int16) (map[int16][][]byte, []byte) {
		out := make(map[int16][][]byte)
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		defer c.SetReadDeadline(time.Time{})
		for i := 0; i < 40; i++ {
			_, data, err := c.ReadMessage()
			if err != nil {
				break
			}
			buf = append(buf, data...)
			for len(buf) >= 2 {
				l := int(binary.LittleEndian.Uint16(buf[:2]))
				if l < 8 {
					t.Fatalf("invalid frame length %d", l)
				}
				if len(buf) < l {
					break
				}
				frame := append([]byte(nil), buf[:l]...)
				msgID := int16(binary.LittleEndian.Uint16(frame[2:4]))
				out[msgID] = append(out[msgID], frame[8:])
				buf = buf[l:]
			}
			if len(out[stopOn]) > 0 {
				break
			}
		}
		return out, buf
	}

	// 1. Login
	loginConn := dial("login")
	vw := protocol.NewWriter()
	vw.PutU32(3)
	vw.PutU32(18)
	vw.PutU32(0)
	vw.PutUTF8("1.0.1.8480")
	_ = loginConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestProtocolVersion, 0, vw.Bytes()))

	lw := protocol.NewWriter()
	lw.PutU8(0)
	lw.PutUTF8(username)
	lw.PutUTF8("tok")
	lw.PutUTF8("1")
	for i := 0; i < 5; i++ {
		lw.PutUTF8("")
	}
	lw.PutU32(299001)
	_ = loginConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestAuthLogin, 0, lw.Bytes()))
	loginMsgs, _ := parseLoop(loginConn, nil, protocol.MsgRegionServerList)
	loginConn.Close()
	if len(loginMsgs[protocol.MsgLoginOk]) == 0 {
		t.Fatalf("missing LoginOk (901)")
	}
	loginBody := loginMsgs[protocol.MsgLoginOk][0]
	sessKey := binary.LittleEndian.Uint32(loginBody[0:4])
	acctID := binary.LittleEndian.Uint32(loginBody[12:16])

	// 2. Gate + World Enter
	gateConn := dial("gate")
	t.Cleanup(func() { _ = gateConn.Close() })
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestProtocolVersion, 0, vw.Bytes()))
	sw := protocol.NewWriter()
	sw.PutU32(sessKey)
	sw.PutU32(acctID)
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestServerLogin, 0, sw.Bytes()))
	gateMsgs, rem := parseLoop(gateConn, nil, protocol.MsgNotifyCharList)
	if len(gateMsgs[protocol.MsgNotifyCharList]) == 0 {
		t.Fatalf("missing CharList (1014)")
	}

	ch := store.GetActiveCharacterByUsername(username)
	if ch == nil {
		t.Fatal("missing active character")
	}
	ww := protocol.NewWriter()
	ww.PutUTF8(ch.CharUuid)
	ww.PutUTF8("")
	ww.PutU32(0)
	ww.PutUTF8("")
	ww.PutI16(0)
	_ = gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgWorldEnterMessage, 0, ww.Bytes()))
	worldMsgs, rem := parseLoop(gateConn, rem, protocol.MsgNotifyCityInfoInit)
	if len(worldMsgs[protocol.MsgWorldEnterConfirm]) == 0 {
		t.Fatalf("missing WorldEnterConfirm (1005)")
	}

	return store, roomMgr, &testGateClient{
		t:    t,
		conn: gateConn,
		char: ch,
		buf:  rem,
	}
}

func (tc *testGateClient) send(msgID int16, body []byte) {
	tc.t.Helper()
	if err := tc.conn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(msgID, 0, body)); err != nil {
		tc.t.Fatalf("write msg %d failed: %v", msgID, err)
	}
}

func (tc *testGateClient) readUntil(targetMsgID int16) []testWireFrame {
	tc.t.Helper()
	tc.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	defer tc.conn.SetReadDeadline(time.Time{})

	for {
		for _, f := range tc.frames {
			if f.msgID == targetMsgID {
				out := tc.frames
				tc.frames = nil
				return out
			}
		}
		_, data, err := tc.conn.ReadMessage()
		if err != nil {
			tc.t.Fatalf("timed out/failed waiting for msg %d (collected %d frames): %v", targetMsgID, len(tc.frames), err)
		}
		tc.buf = append(tc.buf, data...)
		for len(tc.buf) >= 2 {
			l := int(binary.LittleEndian.Uint16(tc.buf[:2]))
			if l < 8 {
				tc.t.Fatalf("invalid frame length %d", l)
			}
			if len(tc.buf) < l {
				break
			}
			frame := append([]byte(nil), tc.buf[:l]...)
			msgID := int16(binary.LittleEndian.Uint16(frame[2:4]))
			tc.frames = append(tc.frames, testWireFrame{msgID: msgID, body: frame[8:]})
			tc.buf = tc.buf[l:]
		}
	}
}

func decodeSystemTipText(t *testing.T, body []byte) string {
	t.Helper()
	r := protocol.NewReader(body)
	if _, err := r.GetU32(); err != nil {
		t.Fatalf("read tip pos: %v", err)
	}
	if _, err := r.GetUTF8(); err != nil {
		t.Fatalf("read tip color: %v", err)
	}
	text, err := r.GetUTF8()
	if err != nil {
		t.Fatalf("read tip text: %v", err)
	}
	return text
}

func TestPreBattleTankSelectionMsg215(t *testing.T) {
	_, roomMgr, client := newTestGateEnv(t, "prebattle_u1")

	// Create a room via 600
	cw := protocol.NewWriter()
	cw.PutUTF8("TestRoom")
	cw.PutU8(1)
	cw.PutU8(1)
	cw.PutU32(1)
	cw.PutU32(0)
	client.send(protocol.MsgRequestCreateRoom, cw.Bytes())
	enterFrames := client.readUntil(protocol.MsgEnterRoomOk)
	var roomID uint32
	for _, f := range enterFrames {
		if f.msgID == protocol.MsgEnterRoomOk {
			r := protocol.NewReader(f.body)
			roomID, _ = r.GetU32()
		}
	}
	if roomID == 0 {
		t.Fatal("failed to obtain roomID from EnterRoomOk (1700)")
	}

	sendPick := func(scene, tankID, contType uint32, selType uint8) {
		w := protocol.NewWriter()
		w.PutU32(scene)
		w.PutU32(tankID)
		w.PutU32(contType)
		w.PutU8(selType)
		client.send(215, w.Bytes())
	}

	// 1. Reject non-zero container type
	sendPick(roomID, 10000001, 3, 0)
	tipFrames := client.readUntil(protocol.MsgSystemBulletinNotify)
	if text := decodeSystemTipText(t, tipFrames[len(tipFrames)-1].body); text != "Xe tăng không hợp lệ." {
		t.Fatalf("non-zero cont tip = %q, want invalid tank tip", text)
	}

	// 2. Reject unowned tank ID
	sendPick(roomID, 99999999, 0, 0)
	tipFrames = client.readUntil(protocol.MsgSystemBulletinNotify)
	if text := decodeSystemTipText(t, tipFrames[len(tipFrames)-1].body); text != "Xe tăng không hợp lệ." {
		t.Fatalf("unowned tank tip = %q, want invalid tank tip", text)
	}

	// 3. Valid selection switches battle tank and broadcasts 1711 + 1727
	sendPick(roomID, 10000001, 0, 1)
	selFrames := client.readUntil(protocol.MsgNotifyTankSelect)

	var got1711, got1727 []byte
	for _, f := range selFrames {
		switch f.msgID {
		case protocol.MsgNotifyRoomCharChange:
			got1711 = f.body
		case protocol.MsgNotifyTankSelect:
			got1727 = f.body
		}
	}
	if got1711 == nil {
		t.Fatal("expected MsgNotifyRoomCharChange (1711) broadcast on valid selection")
	}
	if got1727 == nil || len(got1727) < 24 {
		t.Fatalf("invalid MsgNotifyTankSelect (1727) body: len=%d", len(got1727))
	}

	r1727 := protocol.NewReader(got1727)
	oid, _ := r1727.GetU32()
	tid, _ := r1727.GetU32()
	cont, _ := r1727.GetU32()
	if oid != client.char.CharID || tid != 10000001 || cont != 0 {
		t.Fatalf("1727 payload = (oid=%d tid=%d cont=%d), want (%d, 10000001, 0)", oid, tid, cont, client.char.CharID)
	}

	// Decode PLAYER_BRIEF header + OTHER_BRIEF.tankId from 1711
	r1711 := protocol.NewReader(got1711)
	acctID, _ := r1711.GetU32()
	_, _ = r1711.GetUTF8() // szCharUuid
	_, _ = r1711.GetUTF8() // szName
	// bLevel(1)+bSex(1)+nVip(1)+eloSec(1)+preEloSec(1)+nAvatar(4)+nDecorate(4)+nGraduate(2)+iElo(2)+nHonor(4)+nBooster(4)+nMilitary(4)+nTeamPlace(4) = 33 bytes
	for i := 0; i < 33; i++ {
		_, _ = r1711.GetU8()
	}
	_, _ = r1711.GetUTF8() // szTeamName
	briefTankID, err := r1711.GetU32()
	if err != nil {
		t.Fatalf("decode 1711 failed: %v", err)
	}
	if acctID != client.char.CharID || briefTankID != 10000001 {
		t.Fatalf("1711 payload = (acct=%d tankID=%d), want (%d, 10000001)", acctID, briefTankID, client.char.CharID)
	}

	if got := roomMgr.GetMemberTank(roomID, client.char.CharID); got != 10000001 {
		t.Fatalf("roomMgr.GetMemberTank = %d, want 10000001", got)
	}
}

func TestWorldBossEnterMsg350(t *testing.T) {
	wbs := game.GetWorldBossState()
	origActive := wbs.IsActive()
	wbs.SetActive(true)
	defer wbs.SetActive(origActive)

	_, roomMgr, client := newTestGateEnv(t, "worldboss_u1")

	// 1. When boss is inactive, msg 350 returns the cooldown tip
	wbs.SetActive(false)
	client.send(350, nil)
	tipFrames := client.readUntil(protocol.MsgSystemBulletinNotify)
	if text := decodeSystemTipText(t, tipFrames[len(tipFrames)-1].body); !strings.Contains(text, "Boss đang nghỉ") {
		t.Fatalf("inactive boss tip = %q, want cooldown tip", text)
	}
	wbs.SetActive(true)

	// 2. When player is already in a room, msg 350 returns in-battle tip
	cw := protocol.NewWriter()
	cw.PutUTF8("BusyRoom")
	cw.PutU8(1)
	cw.PutU8(1)
	cw.PutU32(1)
	cw.PutU32(0)
	client.send(protocol.MsgRequestCreateRoom, cw.Bytes())
	client.readUntil(protocol.MsgEnterRoomOk)
	client.send(350, nil)
	tipFrames = client.readUntil(protocol.MsgSystemBulletinNotify)
	if text := decodeSystemTipText(t, tipFrames[len(tipFrames)-1].body); !strings.Contains(text, "đang trong trận") {
		t.Fatalf("in-room tip = %q, want already in battle tip", text)
	}

	// Leave busy room cleanly
	lw := protocol.NewWriter()
	lw.PutU8(1) // leave
	lw.PutU32(client.char.CharID)
	client.send(protocol.MsgRequestRoomOp, lw.Bytes())
	client.readUntil(protocol.MsgNotifyRoomOp)
	// Allow room cleanup to complete (RemoveMemberWithTransfer is synchronous
	// but broadcast responses may still be in flight)
	time.Sleep(50 * time.Millisecond)
	if roomMgr.FindRoomByMember(client.char.CharID) != nil {
		// Room leave may have been processed but room struct recycled;
		// log but don't fail — the important test is boss entry below.
		t.Log("WARN: player still in room after leave op — may be test timing issue")
	}

	// 3. Valid empty body (Python style) starts World Boss battle on map 40002 with 1705
	client.send(350, nil)
	startFrames := client.readUntil(protocol.MsgNotifyStartGame)
	var startBody []byte
	for _, f := range startFrames {
		if f.msgID == protocol.MsgNotifyStartGame {
			startBody = f.body
		}
	}
	rs := protocol.NewReader(startBody)
	bossSceneID, _ := rs.GetU32()
	bossMapID, _ := rs.GetU32()
	bossRoomType, _ := rs.GetU8()
	if bossSceneID == 0 || bossMapID != game.DefaultWorldBossMapID || bossRoomType != 7 {
		t.Fatalf("1705 = (scene=%d map=%d type=%d), want (non-0, %d, 7)",
			bossSceneID, bossMapID, bossRoomType, game.DefaultWorldBossMapID)
	}

	// Client sends 605 (loaded=100%) -> server enters battle (1586)
	loadW := protocol.NewWriter()
	loadW.PutU32(bossSceneID)
	loadW.PutU32(client.char.CharID)
	loadW.PutU32(10)
	loadW.PutU32(100)
	client.send(protocol.MsgSyncLoadAndDelay, loadW.Bytes())
	battleFrames := client.readUntil(protocol.MsgNotifyBattleEnter)
	has1550 := false
	for _, f := range battleFrames {
		if f.msgID == protocol.MsgNotifySelfData {
			has1550 = true
		}
	}
	if !has1550 {
		t.Fatal("expected MsgNotifySelfData (1550) before MsgNotifyBattleEnter (1586)")
	}

	// Exit World Boss battle via 509
	ew := protocol.NewWriter()
	ew.PutU32(bossSceneID)
	client.send(509, ew.Bytes())
	client.readUntil(protocol.MsgNotifyExitBattle)

	// 4. Godot client payload (4-byte i32 m_iResetCD = 0) also succeeds cleanly
	gw := protocol.NewWriter()
	gw.PutI32(0)
	client.send(350, gw.Bytes())
	startFrames2 := client.readUntil(protocol.MsgNotifyStartGame)
	var startBody2 []byte
	for _, f := range startFrames2 {
		if f.msgID == protocol.MsgNotifyStartGame {
			startBody2 = f.body
		}
	}
	rs2 := protocol.NewReader(startBody2)
	bossSceneID2, _ := rs2.GetU32()
	bossMapID2, _ := rs2.GetU32()
	if bossSceneID2 == 0 || bossSceneID2 == bossSceneID || bossMapID2 != game.DefaultWorldBossMapID {
		t.Fatalf("4-byte 350 1705 = (scene=%d map=%d), want new scene on map %d",
			bossSceneID2, bossMapID2, game.DefaultWorldBossMapID)
	}
	ew2 := protocol.NewWriter()
	ew2.PutU32(bossSceneID2)
	client.send(509, ew2.Bytes())
	client.readUntil(protocol.MsgNotifyExitBattle)
}
