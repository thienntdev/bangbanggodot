package handler

import (
	"encoding/json"
	"fmt"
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

	// Guild info & lists (register both lowercase and CamelCase paths for client compatibility)
	guildInfoHandler := func(w http.ResponseWriter, r *http.Request) {
		gm := game.GetGlobalGuildManager()
		var g *game.Guild
		if gidStr := strings.TrimSpace(r.URL.Query().Get("gid")); gidStr != "" {
			if gid, err := strconv.ParseUint(gidStr, 10, 32); err == nil && gid > 0 {
				g = gm.FindByID(uint32(gid))
			}
		}
		if g == nil {
			gn := strings.TrimSpace(r.URL.Query().Get("gn"))
			if gn != "" {
				g = gm.FindByName(gn)
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if g == nil {
			_, _ = w.Write([]byte(`{"nGuildId":0}`))
			return
		}
		teams := make([]map[string]any, 0, len(g.Teams))
		for idx, t := range g.Teams {
			cnt := 0
			for _, m := range g.Members {
				if m.TeamID == t.ID {
					cnt++
				}
			}
			teams = append(teams, map[string]any{
				"nTeamId":                 t.ID,
				"szTeamName":              t.Name,
				"szTeamLeader":            t.LeaderUUID,
				"nTeamPlace":              idx + 1,
				"nTeamNumMember":          cnt,
				"nTeamLeaderVippoint":     0,
				"nTeamLeaderViptime":      0,
				"nTeamLeaderSuperViptime": 0,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"nGuildId":        g.ID,
			"strName":         g.Name,
			"szGuildName":     g.Name,
			"nLevel":          g.Level,
			"nGuildLv":        g.Level,
			"leaderUuid":      g.LeaderUUID,
			"szGuildLeader":   g.LeaderUUID,
			"strNotice":       g.Notice,
			"nActiveNum":      len(g.Members),
			"nGuildNumMember": len(g.Members),
			"iCoin":           g.Coin,
			"allTeams":        teams,
		})
	}
	mux.HandleFunc("/cguildinfo.php", guildInfoHandler)
	mux.HandleFunc("/cGuildInfo.php", guildInfoHandler)

	mux.HandleFunc("/cTeamInfo.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		tidStr := strings.TrimSpace(r.URL.Query().Get("tid"))
		tid, _ := strconv.ParseUint(tidStr, 10, 32)
		if tid == 0 {
			_, _ = w.Write([]byte("{}"))
			return
		}
		_, t := game.GetGlobalGuildManager().GetTeamByID(uint32(tid))
		if t == nil {
			_, _ = w.Write([]byte("{}"))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"team_id":     t.ID,
			"team_name":   t.Name,
			"team_leader": t.LeaderUUID,
			"team_level":  t.Level,
			"team_glory":  t.Glory,
			"team_coin":   t.Coin,
			"team_merit":  t.Merit,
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

	mux.HandleFunc("/ctoppowertanklist.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(store.ListTopPowerTanks())
	})

	mux.HandleFunc("/ccharrankquery.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		rt, _ := strconv.Atoi(r.URL.Query().Get("rt"))
		charU64, _ := strconv.ParseUint(r.URL.Query().Get("char"), 10, 32)
		tiU64, _ := strconv.ParseUint(r.URL.Query().Get("ti"), 10, 32)
		rank := 0
		if charU64 > 0 {
			all := store.ListRankRows(rt, uint32(tiU64))
			for i, row := range all {
				if row.CharOid == uint32(charU64) {
					rank = i + 1
					break
				}
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"today_rank":    rank,
			"yestoday_rank": 0,
			"total_rank":    rank,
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
		datas := make([]map[string]any, 0, end-start)
		for _, row := range all[start:end] {
			datas = append(datas, map[string]any{
				"rank":             row.CharRank,
				"charOid":          row.CharOid,
				"charUuid":         row.CharUuid,
				"charName":         row.CharName,
				"charLevel":        row.CharLevel,
				"charAvatar":       row.CharAvatar,
				"charVippoint":     row.CharVipPoint,
				"charViptime":      row.CharVipTime,
				"charSuperViptime": row.CharSuperVipTime,
				"tankId":           row.CharMainTank,
				"tankLevel":        row.CharMainTankLv,
				"tankExtId":        row.CharMainTankExt,
				"halo_id":          row.HaloID,
				"char_honor":       row.CharHonor,
				"charAtk":          row.CharPoint,
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"amount": len(all),
			"datas":  datas,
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

	// Territory War map status (/territory/map.txt — TMAP1 format)
	mux.HandleFunc("/territory/map.txt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		var b strings.Builder
		b.WriteString("TMAP1\n")
		b.WriteString("Lãnh Thổ Chiến đang mở cửa — chọn thành trì để xuất chiến!\n")
		b.WriteString("Chú thích: Thành trì tự do có thể chiếm đóng ngay.\n")
		cities := []string{
			"Thành Bắc Đẩu", "Pháo Đài Sắt", "Thung Lũng Gió", "Cảng Ánh Sáng", "Đỉnh Tuyết Sơn",
			"Rừng Hổ Phách", "Hẻm Núi Đỏ", "Thành Bạch Hổ", "Đảo San Hô", "Sa Mạc Lửa",
			"Thành Chu Tước", "Hồ Băng Giá", "Cao Nguyên Đá", "Thành Huyền Vũ", "Trung Tâm Vương Đô",
		}
		for i, name := range cities {
			fmt.Fprintf(&b, "%d\tfree\t1\t%s\tChưa chiếm\tSẵn sàng giao chiến\n", i+1, name)
		}
		_, _ = w.Write([]byte(b.String()))
	})

	mux.HandleFunc("/cLeagueRoundTeams.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode([]map[string]any{})
	})
	mux.HandleFunc("/cLeagueRoundInfo.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(game.GetGlobalLeagueManager().GetInfo())
	})
	mux.HandleFunc("/cLeagueAward.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"bHas": 0, "nAwardId": 0})
	})
	mux.HandleFunc("/cLeagueAwardForPlayer.php", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"bHas": 0, "nAwardId": 0})
	})

	// Red Envelope (/api/red-envelope/bag, /send, /open)
	mux.HandleFunc("/api/red-envelope/bag", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":        true,
			"on":        true,
			"wishMax":   30,
			"sendsLeft": 5,
			"grants":    []any{},
			"own": map[string]any{
				"sendsLeft": 5,
				"cashgold": map[string]any{
					"toCash":   1,
					"toSilver": 1000,
				},
			},
		})
	})
	mux.HandleFunc("/api/red-envelope/send", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		envID := uint32(1001)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"id": envID,
		})
	})
	mux.HandleFunc("/api/red-envelope/open", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":     true,
			"amount": 500,
			"money":  "silver",
			"wish":   "Chúc mừng phát tài!",
		})
	})

	// Match History (/api/match-history & /api/match-history/<key>)
	mux.HandleFunc("/api/match-history", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		mode := r.URL.Query().Get("mode")
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		cid, _ := strconv.ParseUint(r.URL.Query().Get("charId"), 10, 32)
		items, pages, total, wins := game.GetGlobalMatchHistory().ListForChar(uint32(cid), mode, page)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": items,
			"pages": pages,
			"total": total,
			"wins":  wins,
		})
	})
	mux.HandleFunc("/api/match-history/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		key := strings.TrimPrefix(r.URL.Path, "/api/match-history/")
		if d, ok := game.GetGlobalMatchHistory().GetDetail(key); ok {
			_ = json.NewEncoder(w).Encode(d)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{})
	})

	// Reputation XML (/reputation.xml, /reputation-claim.xml)
	repXMLHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><reputation score="100" max="100" status="ok" tip="Uy tín tốt, đủ điều kiện tham gia mọi chế độ." notice=""><threshold value="60"/><threshold value="90"/></reputation>`))
	}
	mux.HandleFunc("/reputation.xml", repXMLHandler)
	mux.HandleFunc("/reputation-claim.xml", repXMLHandler)

	// Guild Match Ranks
	guildMatchRankHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(game.GetGlobalGuildManager().ListGuildRankRows(store))
	}
	mux.HandleFunc("/cGuildMatchRankList.php", guildMatchRankHandler)
	mux.HandleFunc("/cQueryGuildMatchRank.php", guildMatchRankHandler)
	mux.HandleFunc("/cGetGuildMatchPlayerRank.php", guildMatchRankHandler)
	mux.HandleFunc("/cQueryGuildMatchCharRank.php", guildMatchRankHandler)

	mux.HandleFunc("/cteamlastweekrank.php", guildMatchRankHandler)
	mux.HandleFunc("/cteamserverlist.php", guildMatchRankHandler)

	for _, path := range []string{
		"/cMysticBallRank.php",
		"/getCharSendMail.php",
	} {
		mux.HandleFunc(path, jsonEmptyArr)
	}

	RegisterMiniEventRoutes(mux)
	RegisterSocialExtendedRoutes(mux, store)
}
