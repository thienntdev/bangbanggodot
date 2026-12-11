package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestMiniEventRoutesXML(t *testing.T) {
	mux := http.NewServeMux()
	RegisterMiniEventRoutes(mux)

	for _, path := range []string{"/fortune-wheel.xml", "/mission-book.xml", "/duck-race.xml", "/farm.xml", "/noel.xml"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "<root") && !strings.Contains(rec.Body.String(), "<?xml") {
			t.Fatalf("%s did not return XML: %s", path, rec.Body.String())
		}
	}
}

func TestMuc5_TalentPurchasePetAllModesAndBonfire(t *testing.T) {
	tm := game.NewTalentManager()
	_ = tm.GetTalentInfo(9001)
	for i := 1; i < game.TalentMaxFreePages; i++ {
		if p := tm.AddPage(9001, "Free", 0); p == nil {
			t.Fatalf("expected free page %d", i)
		}
	}
	if !tm.NeedsPurchase(9001) {
		t.Fatalf("expected NeedsPurchase=true after free limit")
	}
	if p := tm.AddPage(9001, "FreeFail", 0); p != nil {
		t.Fatalf("expected nil when buyType=0 over limit")
	}
	if p := tm.AddPage(9001, "Paid", 1); p == nil {
		t.Fatalf("expected paid page when buyType=1")
	}

	gm := game.NewGuildManager()
	if c := gm.TossBonfire(); c != 1 {
		t.Fatalf("expected bonfire=1, got %d", c)
	}

	store := game.NewStore()
	ch, err := store.Register("pet_tester", "pass123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	ch.Items = append(ch.Items, game.PlayerItem{ItemUuid: "pet-u1", ContType: 5, SlotNo: 0, TemplateID: 190001, Count: 1, Level: 1})
	tm.SavePage(ch.CharID, game.TalentPage{
		UUID: tm.GetTalentInfo(ch.CharID).Pages[0].UUID,
		Name: "P1",
		Tree: []game.TalentGrid{
			{TalentID: 10401, Level: 2},
			{TalentID: 20501, Level: 2},
			{TalentID: 30201, Level: 2},
		},
	})
	buildPvp := game.ComputePlayerBuildForMode(store, nil, tm, ch.CharID, 1, false)
	if buildPvp.PctATK <= 0 || buildPvp.PctHP <= 0 || buildPvp.PctMoveSpeed <= 0 {
		t.Fatalf("expected talent bonuses in PvP build: %+v", buildPvp)
	}
}

func TestMuc6_SocialExtendedRoutesAndMaster(t *testing.T) {
	store := game.NewStore()
	c1, _ := store.Register("alice_muc6", "pass123")
	c2, _ := store.Register("bob_muc6", "pass123")
	cid1 := c1.CharID
	cid2 := c2.CharID
	_ = cid2

	mux := http.NewServeMux()
	RegisterSocialExtendedRoutes(mux, store)

	// 6.1 TTS
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/chat-tts.mp3?q=hello", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() < 128 {
		t.Fatalf("tts failed: code=%d len=%d", rec.Code, rec.Body.Len())
	}

	// 6.1 Chat Media upload + fetch
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/chat-media/upload?kind=img&char="+strconv.Itoa(int(cid1)), bytes.NewReader([]byte("FAKEJPEG"))))
	if rec.Code != http.StatusOK {
		t.Fatalf("media upload failed: %d", rec.Code)
	}
	var upResp struct {
		OK    bool `json:"ok"`
		Media struct {
			ID string `json:"id"`
		} `json:"media"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &upResp)
	if !upResp.OK || upResp.Media.ID == "" {
		t.Fatalf("unexpected upload resp: %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/chat-media/file/"+upResp.Media.ID, nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "FAKEJPEG" {
		t.Fatalf("media fetch failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6.2 Voice ticket
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/voice/ticket?scope=room&char="+strconv.Itoa(int(cid1)), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"token"`) {
		t.Fatalf("voice ticket failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6.3 Forum create + feed
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/forum/create?char="+strconv.Itoa(int(cid1)), strings.NewReader(`{"text":"hello forum","images":[]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("forum create failed: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/forum/feed?char="+strconv.Itoa(int(cid1)), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "hello forum") {
		t.Fatalf("forum feed failed: %d %s", rec.Code, rec.Body.String())
	}

	// 6.5 Love + Tea Room + MasterManager
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/love/invite?id="+strconv.Itoa(int(cid2))+"&char="+strconv.Itoa(int(cid1)), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"partnerId"`) {
		t.Fatalf("love invite failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/voice/tea?op=create&char="+strconv.Itoa(int(cid1)), strings.NewReader(`{"name":"Tra 1"}`)))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tea"`) {
		t.Fatalf("tea create failed: %d %s", rec.Code, rec.Body.String())
	}

	mm := game.NewMasterManager()
	if !mm.AddApply(c1.CharID, game.MasterApply{FromID: c2.CharID, FromUUID: c2.CharUuid, FromName: c2.Name, ApplyType: 1}) {
		t.Fatalf("AddApply failed")
	}
	r1, r2 := mm.Approve(c1, c2.CharUuid, c2)
	if r1 == nil || r2 == nil {
		t.Fatalf("Approve failed")
	}
	if len(mm.GetRelations(c1.CharID)) != 1 || len(mm.GetRelations(c2.CharID)) != 1 {
		t.Fatalf("expected 1 relation on each side")
	}
	q := mm.ClaimQuest(c1.CharID, c2.CharUuid, 1)
	if q.State != 2 {
		t.Fatalf("expected claimed state=2, got %d", q.State)
	}
}

func TestMuc7_AcemListEncode(t *testing.T) {
	frame := protocol.EncodeNotifyAcemList([]protocol.AcemInfoWire{
		{ID: 1001, OpenTime: 1700000000, State: 1, CheckCount: 5},
	})
	if len(frame) < 20 {
		t.Fatalf("expected valid AcemList frame, got len=%d", len(frame))
	}
}
