package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"bangbang-server/game"
)

// RegisterExtraPhpRoutes registers all remaining BXH, Guild, League, and Mail .php endpoints.
func RegisterExtraPhpRoutes(mux *http.ServeMux, store *game.Store) {
	jsonEmptyArr := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte("[]"))
	}
	jsonEmptyObj := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = w.Write([]byte("{}"))
	}

	// Guild info & lists
	mux.HandleFunc("/cguildinfo.php", func(w http.ResponseWriter, r *http.Request) {
		gn := strings.TrimSpace(r.URL.Query().Get("gn"))
		g := game.GetGlobalGuildManager().FindByName(gn)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if g == nil {
			_, _ = w.Write([]byte(`{"nGuildId":0}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"nGuildId":   g.ID,
			"strName":    g.Name,
			"nLevel":     g.Level,
			"leaderUuid": g.LeaderUUID,
			"strNotice":  g.Notice,
			"nActiveNum": len(g.Members),
			"iCoin":      g.Coin,
		})
	})

	mux.HandleFunc("/cGuildJoinList.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		rows := game.GetGlobalGuildManager().ListJoinGuilds()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"amount": len(rows),
			"datas":  rows,
		})
	})

	// BXH (Leaderboards)
	mux.HandleFunc("/crankquery.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		rt, _ := strconv.Atoi(r.URL.Query().Get("rt"))
		p, _ := strconv.Atoi(r.URL.Query().Get("p"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		tidU64, _ := strconv.ParseUint(r.URL.Query().Get("tid"), 10, 32)
		if limit <= 0 {
			limit = 10
		}
		all := store.ListRankRows(rt, uint32(tidU64))
		start := p * limit
		if start > len(all) {
			start = len(all)
		}
		end := start + limit
		if end > len(all) {
			end = len(all)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"amount": len(all),
			"rank":   all[start:end],
		})
	})

	mux.HandleFunc("/cchallengerankquery.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		p, _ := strconv.Atoi(r.URL.Query().Get("p"))
		li, _ := strconv.Atoi(r.URL.Query().Get("li"))
		if p > 0 {
			p--
		}
		if li <= 0 {
			li = 10
		}
		all := store.ListRankRows(4, 0)
		start := p * li
		if start > len(all) {
			start = len(all)
		}
		end := start + li
		if end > len(all) {
			end = len(all)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"amount": len(all),
			"datas":  all[start:end],
		})
	})

	mux.HandleFunc("/cguildranklist.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		rows := game.GetGlobalGuildManager().ListGuildRankRows(store)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"amount": len(rows),
			"rank":   rows,
		})
	})

	mux.HandleFunc("/cTeamMember.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		tidU64, _ := strconv.ParseUint(r.URL.Query().Get("tid"), 10, 32)
		rows := game.GetGlobalGuildManager().ListTeamMembers(uint32(tidU64), store)
		_ = json.NewEncoder(w).Encode(rows)
	})

	// League (Giải đấu)
	mux.HandleFunc("/cLeagueList.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(game.GetGlobalLeagueManager().ListSeasons())
	})

	mux.HandleFunc("/cLeagueInfo.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(game.GetGlobalLeagueManager().GetInfo())
	})

	mux.HandleFunc("/cLeagueCheckEnroll.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		sid, _ := strconv.ParseUint(r.URL.Query().Get("sid"), 10, 32)
		tid, _ := strconv.ParseUint(r.URL.Query().Get("tid"), 10, 32)
		enrolled := 0
		if game.GetGlobalLeagueManager().IsEnrolled(uint32(sid), uint32(tid)) {
			enrolled = 1
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"bEnrolled": enrolled,
			"nZoneId":   1,
		})
	})

	for _, path := range []string{
		"/cTeamInfo.php",
		"/cteamlastweekrank.php",
		"/cteamserverlist.php",
		"/cGetGuildMatchPlayerRank.php",
		"/cGuildMatchRankList.php",
		"/cQueryGuildMatchCharRank.php",
		"/cQueryGuildMatchRank.php",
		"/cMysticBallRank.php",
		"/cLeagueRoundTeams.php",
		"/getCharSendMail.php",
	} {
		mux.HandleFunc(path, jsonEmptyArr)
	}

	for _, path := range []string{
		"/cLeagueRoundInfo.php",
		"/cLeagueAward.php",
		"/cLeagueAwardForPlayer.php",
	} {
		mux.HandleFunc(path, jsonEmptyObj)
	}
}
