package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bangbang-server/game"
)

func TestMatchHistoryAndReputationRoutes(t *testing.T) {
	mh := game.GetGlobalMatchHistory()
	mh.RecordMatch("pvp", 1, 180, []game.MatchHistoryItem{{Win: true, Kills: 5, Deaths: 1, Assists: 3, TankID: 101}}, []uint32{5001})

	items, pages, total, wins := mh.ListForChar(5001, "pvp", 1)
	if total != 1 || wins != 1 || pages != 1 || len(items) != 1 || items[0].Key == "" {
		t.Fatalf("ListForChar unexpected: total=%d wins=%d pages=%d items=%+v", total, wins, pages, items)
	}

	mux := http.NewServeMux()
	RegisterExtraPhpRoutes(mux, game.NewStore())

	req := httptest.NewRequest(http.MethodGet, "/api/match-history?mode=pvp&page=1&charId=5001", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("/api/match-history unexpected: code=%d body=%q", rec.Code, rec.Body.String())
	}

	reqDet := httptest.NewRequest(http.MethodGet, "/api/match-history/"+items[0].Key, nil)
	recDet := httptest.NewRecorder()
	mux.ServeHTTP(recDet, reqDet)
	if recDet.Code != http.StatusOK || !strings.Contains(recDet.Body.String(), items[0].Key) {
		t.Fatalf("/api/match-history/<key> unexpected: code=%d body=%q", recDet.Code, recDet.Body.String())
	}

	reqRep := httptest.NewRequest(http.MethodGet, "/reputation.xml", nil)
	recRep := httptest.NewRecorder()
	mux.ServeHTTP(recRep, reqRep)
	if recRep.Code != http.StatusOK || !strings.Contains(recRep.Body.String(), `<reputation score="100"`) {
		t.Fatalf("/reputation.xml unexpected: code=%d body=%q", recRep.Code, recRep.Body.String())
	}
}
