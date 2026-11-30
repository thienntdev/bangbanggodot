package game

import (
	"context"
	"encoding/json"
	"math"
	"time"
)

// ModeStats tracks battle statistics for one game mode bucket (total, pvp, league, ladderpvp).
type ModeStats struct {
	TotalMatches      int32 `json:"totalmatchs"`
	WinMatches        int32 `json:"winmatchs"`
	Escapes           int32 `json:"escapes"`
	KillerKingMatches int32 `json:"killerkingmatchs"`
	AssistKingMatches int32 `json:"assistkingmatchs"`
	KdaCount          int32 `json:"kda_count"`
	DestroyerCount    int32 `json:"destroyer_count"`
}

// WinPercent returns integer win percentage [0..100].
func (m *ModeStats) WinPercent() int32 {
	if m.TotalMatches <= 0 {
		return 0
	}
	return (m.WinMatches * 100) / m.TotalMatches
}

// EscapePercent returns integer escape percentage [0..100].
func (m *ModeStats) EscapePercent() int32 {
	if m.TotalMatches <= 0 {
		return 0
	}
	return (m.Escapes * 100) / m.TotalMatches
}

// ToMap formats ModeStats for observechar.php JSON output.
func (m *ModeStats) ToMap() map[string]interface{} {
	return map[string]interface{}{
		"totalmatchs":      m.TotalMatches,
		"winmatchs":        m.WinMatches,
		"winpercent":       m.WinPercent(),
		"escapeprecent":    m.EscapePercent(),
		"killerkingmatchs": m.KillerKingMatches,
		"assistkingmatchs": m.AssistKingMatches,
		"kda_count":        m.KdaCount,
		"destroyer_count":  m.DestroyerCount,
	}
}

const BaseFightScore int32 = 1000

// TankBattleStats tracks per-tank combat statistics for Chiến tích tank.
type TankBattleStats struct {
	Matches     int32 `json:"matches"`
	Wins        int32 `json:"wins"`
	Kills       int32 `json:"kills"`
	Assists     int32 `json:"assists"`
	HonorAwards int32 `json:"honor_awards"` // Kẻ Tàn Sát / Vua Toàn Năng / Vua Phá Hoại / Vua Trợ Công
	Escapes     int32 `json:"escapes"`
	Score       int32 `json:"fight_score"` // starts at 1000; can drop below 1000 or climb to 2000+
}

// FightScore returns the tank's current Chiến tích (starting at 1000).
func (t *TankBattleStats) FightScore() int32 {
	if t == nil {
		return BaseFightScore
	}
	if t.Matches == 0 && t.Score == 0 {
		return BaseFightScore
	}
	if t.Score < 0 {
		return 0
	}
	return t.Score
}

// expectedWinProb computes standard Elo expected score: 1 / (1 + 10^((opp - self)/400)).
func expectedWinProb(selfRating, oppRating int32) float64 {
	return 1.0 / (1.0 + math.Pow(10.0, float64(oppRating-selfRating)/400.0))
}

func (t *TankBattleStats) applyMatchScore(oppRating int32, won bool, kills, assists int32, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped bool) {
	if t.Matches == 0 && t.Score == 0 {
		t.Score = BaseFightScore
	}
	if oppRating <= 0 {
		oppRating = BaseFightScore
	}

	killBonus := kills * 3
	if killBonus > 15 {
		killBonus = 15
	}
	assistBonus := assists * 2
	if assistBonus > 10 {
		assistBonus = 10
	}
	honorBonus := int32(0)
	if isMVP {
		honorBonus += 12
	}
	if isKillerKing {
		honorBonus += 8
	}
	if isAssistKing {
		honorBonus += 8
	}
	if isDestroyer {
		honorBonus += 8
	}
	perfBonus := killBonus + assistBonus + honorBonus

	expected := expectedWinProb(t.Score, oppRating)

	if won {
		var k float64
		switch {
		case t.Score < 1200:
			k = 44
		case t.Score < 1500:
			k = 34
		case t.Score < 1800:
			k = 24
		case t.Score < 2000:
			k = 16
		default:
			k = 10
		}
		gain := int32(math.Round(k * (1.0 - expected)))
		if gain < 3 {
			gain = 3
		}
		if t.Score >= 1800 {
			perfBonus /= 2
		}
		t.Score += gain + perfBonus
	} else {
		var k float64
		switch {
		case t.Score < 1000:
			k = 24
		case t.Score < 1200:
			k = 32
		case t.Score < 1500:
			k = 40
		case t.Score < 1800:
			k = 48
		default:
			k = 56
		}
		loss := int32(math.Round(k * expected))
		netLoss := loss - perfBonus/2
		if netLoss < 4 {
			netLoss = 4
		}
		t.Score -= netLoss
	}

	if escaped {
		t.Score -= 30
	}
	if t.Score < 0 {
		t.Score = 0
	}
}

// CharacterStats holds persistent profile & combat stats stored in characters.data->>'stats'.
type CharacterStats struct {
	Total           ModeStats                   `json:"total"`
	Pvp             ModeStats                   `json:"pvp"`
	League          ModeStats                   `json:"league"`
	LadderPvp       ModeStats                   `json:"ladderpvp"`
	TankStats       map[uint32]*TankBattleStats `json:"tank_stats"`
	Charm           int32                       `json:"charm"`
	Romantic        int32                       `json:"romantic"`
	Honors          []uint32                    `json:"honors"`
	EquippedHonorID uint32                      `json:"equipped_honor_id"`
	VipPoints       uint32                      `json:"vip_points"`
	VipTime         uint32                      `json:"vip_time"`
	SuperVipTime    uint32                      `json:"super_vip_time"`
	ExpDoubleTime   uint32                      `json:"exp_double_time"`
	ThewBuy         int32                       `json:"thew_buy"`
	ThewBuyDay      string                      `json:"thew_buy_day"`
	PvpDropDay      string                      `json:"pvp_drop_day"`
	PvpDropCount    int32                       `json:"pvp_drop_count"`
	LuckStage       uint32                      `json:"luck_stage"`
	LuckSpins       uint32                      `json:"luck_spins"`
	GoldDoubleUse   int32                       `json:"gold_double_use"`
	SprayID         uint32                      `json:"spray_id"`
	Sprays          []uint32                    `json:"sprays"`
	EquippedPetUUID string                      `json:"equipped_pet_uuid"`
}

func newCharacterStats() *CharacterStats {
	return &CharacterStats{
		TankStats: make(map[uint32]*TankBattleStats),
	}
}

func (c *Character) ensureStats() *CharacterStats {
	if c.Stats == nil {
		c.Stats = newCharacterStats()
	}
	if c.Stats.TankStats == nil {
		c.Stats.TankStats = make(map[uint32]*TankBattleStats)
	}
	return c.Stats
}

func (c *Character) addHonorLocked(honorID uint32) {
	if honorID == 0 {
		return
	}
	st := c.ensureStats()
	for _, h := range st.Honors {
		if h == honorID {
			return
		}
	}
	st.Honors = append(st.Honors, honorID)
	if st.EquippedHonorID == 0 {
		st.EquippedHonorID = honorID
	}
}

// EloSectionID maps character Elo to bxh.json section ID (1=Đồng I .. 17=Chỉ Huy).
func EloSectionID(elo int32) int {
	thresholds := []struct {
		min int32
		id  int
	}{
		{1800, 17},
		{1750, 16},
		{1700, 15},
		{1650, 14},
		{1600, 13},
		{1550, 12},
		{1500, 11},
		{1450, 10},
		{1400, 9},
		{1350, 8},
		{1300, 7},
		{1250, 6},
		{1200, 5},
		{1150, 4},
		{1100, 3},
		{1050, 2},
		{1000, 1},
	}
	for _, th := range thresholds {
		if elo >= th.min {
			return th.id
		}
	}
	if elo > 0 {
		return 1
	}
	return 0
}

// GuildTeamInfo represents a character's current guild and team membership.
type GuildTeamInfo struct {
	GuildID    uint32
	GuildName  string
	GuildLevel uint16
	TeamID     uint32
	TeamName   string
	TeamLevel  uint16
}

// GetGuildTeamInfo queries the character's guild membership from PostgreSQL if available.
func (s *Store) GetGuildTeamInfo(charID uint32) GuildTeamInfo {
	var info GuildTeamInfo
	if s.db == nil {
		return info
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var gid int64
	var gname string
	var glevel int16
	err := s.db.QueryRowContext(ctx, `
		SELECT g.guild_id, g.name, g.level
		FROM guild_members gm
		JOIN guilds g ON g.guild_id = gm.guild_id
		WHERE gm.char_id = $1
		LIMIT 1
	`, charID).Scan(&gid, &gname, &glevel)
	if err == nil {
		info.GuildID = uint32(gid)
		info.GuildName = gname
		info.GuildLevel = uint16(glevel)
	}
	return info
}

// GetGuildMemberIDs returns a set of charIDs in the same guild as charID.
func (s *Store) GetGuildMemberIDs(charID uint32) map[uint32]bool {
	out := make(map[uint32]bool)
	if s.db == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, `
		SELECT gm2.char_id
		FROM guild_members gm1
		JOIN guild_members gm2 ON gm1.guild_id = gm2.guild_id
		WHERE gm1.char_id = $1
	`, charID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err == nil {
			out[uint32(cid)] = true
		}
	}
	return out
}

// GetFriendIDs returns a set of friend charIDs for charID (if a friends table exists).
func (s *Store) GetFriendIDs(charID uint32) map[uint32]bool {
	out := make(map[uint32]bool)
	if s.db == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, `
		SELECT friend_id FROM friends WHERE char_id = $1
	`, charID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var fid int64
		if err := rows.Scan(&fid); err == nil {
			out[uint32(fid)] = true
		}
	}
	return out
}

// GetEquippedBooster returns the character's active helper (container 5) for observechar.php.
func (s *Store) GetEquippedBooster(charID uint32) map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return nil
	}
	var chosen *PlayerItem
	for i := range c.Items {
		if c.Items[i].ContType != 5 || c.Items[i].TemplateID == 0 {
			continue
		}
		if c.Items[i].ExtFlag != 0 {
			chosen = &c.Items[i]
			break
		}
		if chosen == nil {
			chosen = &c.Items[i]
		}
	}
	if chosen == nil {
		return nil
	}
	return map[string]interface{}{
		"booster_tid":    chosen.TemplateID,
		"booster_r":      chosen.Rank,
		"booster_rcost":  chosen.RankCost,
		"booster_l":      chosen.Level,
		"booster_ul":     chosen.UpLevel,
		"booster_ulcost": chosen.UpCost,
	}
}

// GetCharStatsSnapshot returns a copy of CharacterStats and Elo safely.
func (s *Store) GetCharStatsSnapshot(charID uint32) (CharacterStats, int32) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.characters[charID]
	if c == nil {
		return *newCharacterStats(), 1000
	}
	if c.Stats == nil {
		return *newCharacterStats(), c.Elo
	}
	cp := *c.Stats
	cp.TankStats = make(map[uint32]*TankBattleStats, len(c.Stats.TankStats))
	for k, v := range c.Stats.TankStats {
		if v != nil {
			tv := *v
			cp.TankStats[k] = &tv
		}
	}
	cp.Honors = append([]uint32(nil), c.Stats.Honors...)
	return cp, c.Elo
}

func applyModeMatch(m *ModeStats, won, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped bool) {
	m.TotalMatches++
	if won {
		m.WinMatches++
	}
	if escaped {
		m.Escapes++
	}
	if isKillerKing {
		m.KillerKingMatches++
	}
	if isAssistKing {
		m.AssistKingMatches++
	}
	if isMVP {
		m.KdaCount++
	}
	if isDestroyer {
		m.DestroyerCount++
	}
}

// RecordBattleResult updates character & tank stats after a battle finishes and persists to PostgreSQL.
// Custom rooms (roomType == 1) never grant stats, Elo, FightScore, or honors.
func (s *Store) RecordBattleResult(charID uint32, tankID uint32, roomType uint8, enemyAvgElo int32, won bool, kills, assists int32, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped bool) {
	if roomType == 1 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	c := s.characters[charID]
	if c == nil {
		return
	}
	if enemyAvgElo <= 0 {
		enemyAvgElo = BaseFightScore
	}
	st := c.ensureStats()

	// Update Total + mode bucket
	applyModeMatch(&st.Total, won, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped)
	switch roomType {
	case 4: // League
		applyModeMatch(&st.League, won, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped)
	case 5, 6: // Ladder / Ranked
		applyModeMatch(&st.LadderPvp, won, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped)
	default: // Normal PvP
		applyModeMatch(&st.Pvp, won, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped)
	}

	if tankID > 0 {
		ts := st.TankStats[tankID]
		if ts == nil {
			ts = &TankBattleStats{Score: BaseFightScore}
			st.TankStats[tankID] = ts
		}
		ts.applyMatchScore(enemyAvgElo, won, kills, assists, isKillerKing, isAssistKing, isMVP, isDestroyer, escaped)
		ts.Matches++
		if won {
			ts.Wins++
		}
		if escaped {
			ts.Escapes++
		}
		if kills > 0 {
			ts.Kills += kills
		}
		if assists > 0 {
			ts.Assists += assists
		}
		var honorCount int32
		if isKillerKing {
			honorCount++
		}
		if isAssistKing {
			honorCount++
		}
		if isMVP {
			honorCount++
		}
		if isDestroyer {
			honorCount++
		}
		ts.HonorAwards += honorCount

		for i := range c.Tanks {
			if c.Tanks[i].TankID == tankID {
				c.Tanks[i].WarCount++
				c.Tanks[i].WeekWarCount++
				c.Tanks[i].ProficiencyVal += 10
				if won {
					c.Tanks[i].ProficiencyVal += 10
				}
				break
			}
		}
	}

	// Update Elo using standard opponent-weighted Elo formula with rating-scaled K-factor
	expectedElo := expectedWinProb(c.Elo, enemyAvgElo)
	if won {
		var k float64
		switch {
		case c.Elo < 1200:
			k = 36
		case c.Elo < 1500:
			k = 28
		case c.Elo < 1800:
			k = 22
		default:
			k = 16
		}
		gain := int32(math.Round(k * (1.0 - expectedElo)))
		if gain < 3 {
			gain = 3
		}
		c.Elo += gain
	} else {
		var k float64
		switch {
		case c.Elo < 1000:
			k = 24
		case c.Elo < 1200:
			k = 32
		case c.Elo < 1500:
			k = 38
		case c.Elo < 1800:
			k = 44
		default:
			k = 52
		}
		loss := int32(math.Round(k * expectedElo))
		if loss < 4 {
			loss = 4
		}
		c.Elo -= loss
		if c.Elo < 0 {
			c.Elo = 0
		}
	}

	// Unlock milestone/battle honors so earned medals appear in player profile
	if st.Total.WinMatches >= 1 {
		c.addHonorLocked(10004) // Huy chương Tinh anh
	}
	if st.Total.WinMatches >= 5 || isMVP {
		c.addHonorLocked(10003) // Huy chương Dũng sĩ
	}
	if st.Total.WinMatches >= 15 || isKillerKing {
		c.addHonorLocked(10002) // Huy chương Anh hùng
	}
	if st.Total.WinMatches >= 30 {
		c.addHonorLocked(10001) // Huy chương Huyền thoại
	}

	if s.db != nil {
		if raw, err := json.Marshal(st); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, _ = s.db.ExecContext(ctx, `
				UPDATE characters
				SET elo = $2,
				    data = jsonb_set(COALESCE(data, '{}'), '{stats}', $3::jsonb),
				    updated_at = NOW()
				WHERE char_id = $1
			`, charID, c.Elo, string(raw))
			cancel()
		}
		if tankID > 0 {
			for _, t := range c.Tanks {
				if t.TankID == tankID {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					_, _ = s.db.ExecContext(ctx, `
						UPDATE character_tanks
						SET war_count = $1, week_war_count = $2, proficiency_val = $3, updated_at = NOW()
						WHERE tank_uuid = $4
					`, t.WarCount, t.WeekWarCount, t.ProficiencyVal, t.TankUuid)
					cancel()
					break
				}
			}
		}
	}
}
