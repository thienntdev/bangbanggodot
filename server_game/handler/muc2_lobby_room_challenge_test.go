package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bangbang-server/game"
)

func TestRoomManager_TransferOwnerAndBalancedCamp(t *testing.T) {
	rm := game.NewRoomManager()
	r := rm.CreateRoom("PhongTest", 1, 0, 1, 1234, 101, []byte("b1"))
	rm.AddMember(r.ID, 102, []byte("b2"), rm.PickBalancedCamp(r.ID))

	if rm.PickBalancedCamp(r.ID) != 1 {
		// 101 is camp 1, 102 is camp 2 -> next balanced camp should be 1
		t.Fatalf("expected balanced camp 1, got %d", rm.PickBalancedCamp(r.ID))
	}

	// Non-owner cannot transfer ownership
	if rm.TransferOwner(r.ID, 102, 101) {
		t.Fatalf("non-owner should not transfer ownership")
	}
	// Owner can transfer to member
	if !rm.TransferOwner(r.ID, 101, 102) {
		t.Fatalf("owner transfer failed")
	}
	if rm.GetRoom(r.ID).OwnerID != 102 {
		t.Fatalf("expected OwnerID=102, got %d", rm.GetRoom(r.ID).OwnerID)
	}
}

func TestChallengeManager_OpenFightClaimBuy(t *testing.T) {
	store := game.NewStore()
	ch, err := store.Register("challenger1", "pass123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	store.AddCurrency(ch.CharID, 100, 0, 0)

	cm := game.GetGlobalChallengeManager()
	st, enemies := cm.Open(store, ch.CharID)
	if len(enemies) != 4 || st.Count == 0 {
		t.Fatalf("expected 4 enemies and attempts>0, got enemies=%d count=%d", len(enemies), st.Count)
	}

	st2, res, _, errTip := cm.Fight(store, ch.CharID, enemies[0].Rank, enemies[0].Uuid)
	if errTip != "" || res.Silver == 0 || st2.Count != st.Count-1 {
		t.Fatalf("fight unexpected: err=%q silver=%d count=%d", errTip, res.Silver, st2.Count)
	}

	st3, tip := cm.ClaimAward(store, ch.CharID)
	if !st3.YesterdayWon || !strings.Contains(tip, "thành công") {
		t.Fatalf("claim award unexpected: won=%v tip=%q", st3.YesterdayWon, tip)
	}

	st4, buyTip := cm.BuyAttempt(store, ch.CharID)
	if st4.Buy != 1 || st4.Count != st3.Count+1 || !strings.Contains(buyTip, "+1") {
		t.Fatalf("buy attempt unexpected: buy=%d count=%d tip=%q", st4.Buy, st4.Count, buyTip)
	}
}

func TestWorldBossSnapshotAndTerritoryRoute(t *testing.T) {
	wb := game.GetGlobalWorldBoss()
	wb.RecordPlayerHarm(1001, 25000)
	hp, maxHP, harm, rank := wb.GetSnapshot(1001)
	if maxHP <= 0 || hp < 0 || harm < 25000 || rank == 0 {
		t.Fatalf("world boss snapshot unexpected: hp=%d max=%d harm=%d rank=%d", hp, maxHP, harm, rank)
	}

	mux := http.NewServeMux()
	RegisterExtraPhpRoutes(mux, game.NewStore())
	req := httptest.NewRequest(http.MethodGet, "/territory/map.txt", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "TMAP1\n") {
		t.Fatalf("territory map.txt unexpected: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
