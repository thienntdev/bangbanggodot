package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bangbang-server/game"
)

func TestStore_ExpandBagAndRouletteWinners(t *testing.T) {
	store := game.NewStore()
	ch, err := store.Register("bag_tester", "pass123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	store.AddCurrency(ch.CharID, 0, 0, 25000)

	newCap, err := store.ExpandBag(ch.CharID, 10000)
	if err != nil || newCap != 50 {
		t.Fatalf("ExpandBag unexpected: cap=%d err=%v", newCap, err)
	}

	recordRouletteWinner(13, ch.Name, 4, 5)
	winners := getRouletteWinners(13)
	if len(winners) == 0 || winners[0].name != ch.Name || winners[0].rollID != 4 {
		t.Fatalf("roulette winners unexpected: %+v", winners)
	}
}

func TestBattleState_ForceRespawnNow(t *testing.T) {
	bs := game.NewBattleState(60000)
	bs.AddMember(1001, 500, 1, 101, 100, 100)
	st := bs.GetMemberState(1001)
	if st == nil {
		t.Fatalf("expected member state")
	}
	st.Alive = false
	st.RespawnAt = 9999999999999

	if !bs.ForceRespawnNow(1001) {
		t.Fatalf("ForceRespawnNow failed")
	}
	if st.RespawnAt > 9999999999990 {
		t.Fatalf("expected RespawnAt updated to now, got %d", st.RespawnAt)
	}
}

func TestRedEnvelopeRoutes(t *testing.T) {
	mux := http.NewServeMux()
	RegisterExtraPhpRoutes(mux, game.NewStore())

	for _, tc := range []struct {
		method string
		path   string
		want   string
	}{
		{http.MethodGet, "/api/red-envelope/bag", `"on":true`},
		{http.MethodPost, "/api/red-envelope/send?src=own", `"ok":true`},
		{http.MethodPost, "/api/red-envelope/open?id=1001", `"amount":500`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), tc.want) {
			t.Fatalf("%s %s unexpected: code=%d body=%q", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}
