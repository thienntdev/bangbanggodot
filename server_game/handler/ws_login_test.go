package handler

import (
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bangbang-server/game"
	"bangbang-server/protocol"

	"github.com/gorilla/websocket"
)

func TestLoginAndWorldEnterFrames(t *testing.T) {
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

	// Create test user + character
	_, err := store.Register("test3333", "pass")
	if err != nil {
		t.Fatalf("register: %v", err)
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

	// Helper to simulate frame_stream.gd
	checkStream := func(name string, conn *websocket.Conn, sendSteps func()) map[int16][][]byte {
		received := make(map[int16][][]byte)
		var buf []byte
		greeted := false

		// Read greeting
		_, data, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("%s read greeting: %v", name, err)
		}
		buf = append(buf, data...)
		if len(buf) < 2 || binary.LittleEndian.Uint16(buf[0:2]) != 0 {
			t.Fatalf("%s bad greeting: %x", name, buf)
		}
		greeted = true
		_ = greeted
		buf = buf[2:]

		sendSteps()

		// Read responses until idle or expected
		for i := 0; i < 30; i++ {
			_, data, err := conn.ReadMessage()
			if err != nil {
				break
			}
			buf = append(buf, data...)
			if len(buf) > 327680 {
				t.Fatalf("%s buffer overflow: %d", name, len(buf))
			}
			for len(buf) >= 2 {
				l := int(binary.LittleEndian.Uint16(buf[0:2]))
				if l < 8 {
					t.Fatalf("%s invalid frame length %d (msg %x)", name, l, buf)
				}
				if len(buf) < l {
					break
				}
				frame := append([]byte(nil), buf[:l]...)
				msgID := int16(binary.LittleEndian.Uint16(frame[2:4]))
				received[msgID] = append(received[msgID], frame)
				buf = buf[l:]
			}
			if name == "login" && len(received[906]) > 0 {
				break
			}
			if name == "gate" && len(received[1303]) > 0 {
				break
			}
			if name == "gate-chars" && len(received[1014]) > 0 {
				break
			}
		}
		return received
	}

	// 1. Login WS
	loginConn, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/login", nil)
	if err != nil {
		t.Fatalf("dial login: %v", err)
	}
	defer loginConn.Close()

	var sessKey, acctID uint32
	loginMsgs := checkStream("login", loginConn, func() {
		// RequestProtocolVersion (50? let's use MsgRequestProtocolVersion)
		w := protocol.NewWriter()
		w.PutU32(3)
		w.PutU32(18)
		w.PutU32(0)
		w.PutUTF8("curVersion")
		loginConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestProtocolVersion, 0, w.Bytes()))

		w2 := protocol.NewWriter()
		w2.PutU8(0)
		w2.PutUTF8("test3333")
		w2.PutUTF8("tok")
		w2.PutUTF8("1")
		w2.PutUTF8("")
		w2.PutUTF8("")
		w2.PutUTF8("")
		w2.PutUTF8("")
		w2.PutUTF8("")
		w2.PutU32(299001)
		loginConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestAuthLogin, 0, w2.Bytes()))
	})
	if len(loginMsgs[901]) == 0 || len(loginMsgs[906]) == 0 {
		t.Fatalf("missing 901/906: %v", loginMsgs)
	}
	sessKey = binary.LittleEndian.Uint32(loginMsgs[901][0][8:12])
	acctID = binary.LittleEndian.Uint32(loginMsgs[901][0][20:24])

	// 2. Gate WS
	gateConn, _, err := websocket.DefaultDialer.Dial(wsURL+"/ws/gate", nil)
	if err != nil {
		t.Fatalf("dial gate: %v", err)
	}
	defer gateConn.Close()

	gateMsgs := checkStream("gate-chars", gateConn, func() {
		w := protocol.NewWriter()
		w.PutU32(3)
		w.PutU32(18)
		w.PutU32(0)
		w.PutUTF8("1.0.1.8480")
		gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestProtocolVersion, 0, w.Bytes()))

		w2 := protocol.NewWriter()
		w2.PutU32(sessKey)
		w2.PutU32(acctID)
		gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgRequestServerLogin, 0, w2.Bytes()))
	})
	if len(gateMsgs[1014]) == 0 {
		t.Fatalf("missing 1014")
	}
	t.Logf("1014 len=%d", len(gateMsgs[1014][0]))

	// 3. Send WorldEnterMessage (56)
	ch := store.GetActiveCharacterByUsername("test3333")
	if ch == nil {
		t.Fatalf("no chars")
	}
	w3 := protocol.NewWriter()
	w3.PutUTF8(ch.CharUuid)
	w3.PutUTF8("")
	w3.PutU32(0)
	w3.PutUTF8("")
	w3.PutI16(0)
	gateConn.WriteMessage(websocket.BinaryMessage, protocol.BuildFrame(protocol.MsgWorldEnterMessage, 0, w3.Bytes()))

	// Read sendWorldEnterData frames
	var buf []byte
	worldMsgs := make(map[int16]int)
	for i := 0; i < 30; i++ {
		_, data, err := gateConn.ReadMessage()
		if err != nil {
			t.Fatalf("read world: %v", err)
		}
		buf = append(buf, data...)
		for len(buf) >= 2 {
			l := int(binary.LittleEndian.Uint16(buf[0:2]))
			if l < 8 {
				t.Fatalf("world invalid frame length %d", l)
			}
			if len(buf) < l {
				break
			}
			msgID := int16(binary.LittleEndian.Uint16(buf[2:4]))
			worldMsgs[msgID] = l
			buf = buf[l:]
		}
		if worldMsgs[1303] > 0 {
			break
		}
	}
	t.Logf("world msgs=%d (1005=%d, 1016=%d, 1303=%d)", len(worldMsgs), worldMsgs[1005], worldMsgs[1016], worldMsgs[1303])
}
