package handler

import (
	"encoding/json"
	"log"
	"net/http"

	"bangbang-server/game"
)

type ObserveHandler struct {
	Store *game.Store
}

func NewObserveHandler(store *game.Store) *ObserveHandler {
	return &ObserveHandler{Store: store}
}

func (h *ObserveHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	q := r.URL.Query()
	identity := q.Get("charoid")
	if identity == "" {
		identity = q.Get("char")
	}

	char := h.Store.FindCharacterByIdentity(identity)
	if char == nil {
		log.Printf("[observe] ⚠️ Character not found for identity=%q", identity)
		resp := map[string]interface{}{
			"state":     0,
			"code":      404,
			"char_tank": []interface{}{},
			"msg":       "Không tìm thấy nhân vật.",
		}
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	log.Printf("[observe] 👤 Character profile requested: charID=%d, name=%s", char.CharID, char.Name)

	stats, elo := h.Store.GetCharStatsSnapshot(char.CharID)
	gt := h.Store.GetGuildTeamInfo(char.CharID)
	booster := h.Store.GetEquippedBooster(char.CharID)

	// Build real tank list with per-tank wins, kills, assists, and fightScore (Chiến tích)
	charTanks := make([]map[string]interface{}, 0, len(char.Tanks))
	totalStars := 0
	for _, t := range char.Tanks {
		ts := stats.TankStats[t.TankID]
		var wins, kills, assists int32
		fightScore := game.BaseFightScore
		if ts != nil {
			wins = ts.Wins
			kills = ts.Kills
			assists = ts.Assists
			fightScore = ts.FightScore()
		}
		charTanks = append(charTanks, map[string]interface{}{
			"tank_tplt_id":    t.TankID,
			"level":           t.TankLevel,
			"external_id":     t.ExternalID,
			"halo_id":         t.HaloID,
			"skin_frame_type": t.SkinFrameType,
			"proficiency_val": t.ProficiencyVal,
			"winmatchs":       wins,
			"totalkill":       kills,
			"totalassist":     assists,
			"fightScore":      fightScore,
		})
		totalStars += int(t.TankLevel)
	}

	avID := char.AvatarID
	if avID == 0 {
		avID = 2801001
	}

	var equippedHonors []uint32
	if stats.EquippedHonorID > 0 {
		equippedHonors = []uint32{stats.EquippedHonorID}
	} else {
		equippedHonors = []uint32{}
	}
	honorsList := stats.Honors
	if honorsList == nil {
		honorsList = []uint32{}
	}

	resp := map[string]interface{}{
		"state":               1,
		"code":                0,
		"displayId":           char.CharID,
		"char_oid":            char.CharID,
		"account_oid":         char.CharID,
		"account_id":          char.CharID,
		"char_uuid":           char.CharUuid,
		"char_name":           char.Name,
		"char_level":          char.Level,
		"char_avatar":         avID,
		"char_decorate":       char.DecorateID,
		"char_vippoint":       stats.VipPoints,
		"char_vip_time":       stats.VipTime,
		"char_super_vip_time": stats.SuperVipTime,
		"char_elo":            elo,
		"elo_section_id":      game.EloSectionID(elo),
		"char_charm":          stats.Charm,
		"char_romantic":       stats.Romantic,
		"char_honors":         honorsList,
		"equipped_honor_ids":  equippedHonors,
		"guild_id":            gt.GuildID,
		"guild_level":         gt.GuildLevel,
		"guild_name":          gt.GuildName,
		"team_id":             gt.TeamID,
		"team_level":          gt.TeamLevel,
		"team_name":           gt.TeamName,
		"military_star":       totalStars,
		"booster":             booster,
		"char_tank":           charTanks,
		"char_tech": map[string]interface{}{
			"total":     stats.Total.ToMap(),
			"pvp":       stats.Pvp.ToMap(),
			"league":    stats.League.ToMap(),
			"ladderpvp": stats.LadderPvp.ToMap(),
		},
	}

	_ = json.NewEncoder(w).Encode(resp)
}
