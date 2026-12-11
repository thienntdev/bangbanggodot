package game

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Guild struct {
	ID            uint32
	Name          string
	Level         uint32
	LeaderUUID    string
	ViceUUID      string
	Notice        string
	RecruitNotice string
	Channel       string
	Coin          int32
	CreateTime    uint32
	AutoJoin      bool
	LevelLimit    uint8
	LadderLimit   int32
	SettingsFlag  uint32
	Teams         []*GuildTeam
	Members       map[string]*GuildMember // charUuid -> member
	Applies       map[string]uint32       // charUuid -> charID
	Skills        map[uint32]uint32       // skillID -> level
}

type GuildTeam struct {
	ID         uint32
	GuildID    uint32
	Name       string
	LeaderUUID string
	Level      uint32
	Coin       int32
	Glory      int32
	Merit      int32
	CreateTime uint32
	PveOpen    bool
}

type GuildMember struct {
	TeamID        uint32
	CharUUID      string
	AcctID        uint32
	JoinTime      uint32
	TransferredAt uint32 // last transfer timestamp (for 24h cooldown)
	JoinedDay     uint32 // day number when joined (for daily join limit)
	Merit         int32
	AllMerit      int32
	LastGiftTime  uint32
}

type guildInviteKey struct {
	targetUUID string
	guildID    uint32
	teamID     uint32
}

type guildInvite struct {
	inviterUUID string
	createdAt   uint32
}

// GuildManager manages guilds, teams, members, applies, and bonfire/boss state.
type GuildManager struct {
	mu          sync.RWMutex
	db          *sql.DB
	guilds      map[uint32]*Guild
	charGuild   map[string]uint32               // charUuid -> guildID
	charSkills  map[string]*CharGuildSkillState // charUuid -> learned & equipped guild skills
	invites     map[guildInviteKey]guildInvite  // pending guild/team invites
	nextGuildID atomic.Uint32
	nextTeamID  atomic.Uint32
	bonfireCnt  uint32
}

// CharGuildSkillState stores a character's learned guild skills and equipped skill slots.
type CharGuildSkillState struct {
	Learned map[uint32]uint32
	Slots   [9]uint32
	Flag    uint32
}

// GuildUpgradeCost maps current guild level (1..8) to the guild coin cost for the next level.
var GuildUpgradeCost = map[uint32]int32{
	1: 42000,
	2: 126000,
	3: 378000,
	4: 1134000,
	5: 1800000,
	6: 2920000,
	7: 4680000,
	8: 8761500,
}

var validUnlockSkillSlots = [5]uint32{1, 5, 6, 7, 8}

func skillTierScaledCost(skillID, level uint32, lowBase, midBase, highBase, mult int32) int32 {
	base := highBase
	switch {
	case skillID%10 <= 2:
		base = lowBase
	case skillID%10 <= 5:
		base = midBase
	}
	cost := base
	for i := uint32(1); i < level; i++ {
		cost = cost*mult + base/2
	}
	return cost
}

// GuildSkillResearchCost returns the guild coin cost to research skillID to the given target level.
func GuildSkillResearchCost(skillID, level uint32) int32 {
	return skillTierScaledCost(skillID, level, 1300, 3800, 9700, 3)
}

// GuildSkillMeritCost returns the personal merit cost to learn skillID to the given target level.
func GuildSkillMeritCost(skillID, level uint32) int32 {
	return skillTierScaledCost(skillID, level, 500, 1300, 2000, 2)
}

func isGuildOfficer(g *Guild, charUUID string) bool {
	return g != nil && (g.LeaderUUID == charUUID || g.ViceUUID == charUUID)
}

func (m *GuildManager) memberLocked(charUUID string) (*Guild, *GuildMember) {
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil, nil
	}
	g := m.guilds[gid]
	if g == nil {
		return nil, nil
	}
	return g, g.Members[charUUID]
}

func (m *GuildManager) deductMemberMeritLocked(mem *GuildMember, charUUID string, cost int32) bool {
	if mem == nil || mem.Merit < cost {
		return false
	}
	if cost > 0 {
		mem.Merit -= cost
		if m.db != nil {
			_, _ = m.db.Exec(`UPDATE guild_members SET merit = $1 WHERE char_uuid = $2`, mem.Merit, charUUID)
		}
	}
	return true
}

var globalGuildManager = NewGuildManager()

const guildDaySeconds uint32 = 86400

func dayNumber(ts uint32) uint32 {
	return ts / guildDaySeconds
}

func (m *GuildManager) addMemberLocked(g *Guild, teamID, acctID uint32, charUUID string, merit, allMerit int32, now uint32) *GuildMember {
	mem := &GuildMember{
		TeamID:    teamID,
		CharUUID:  charUUID,
		AcctID:    acctID,
		JoinTime:  now,
		JoinedDay: dayNumber(now),
		Merit:     merit,
		AllMerit:  allMerit,
	}
	g.Members[charUUID] = mem
	m.charGuild[charUUID] = g.ID
	if m.db != nil {
		_, _ = m.db.Exec(
			`INSERT INTO guild_members (char_uuid, guild_id, team_id, acct_id, join_time, joined_day, merit, all_merit) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING`,
			charUUID, g.ID, teamID, acctID, int64(now), int64(mem.JoinedDay), merit, allMerit,
		)
	}
	return mem
}

func NewGuildManager() *GuildManager {
	m := &GuildManager{
		guilds:     make(map[uint32]*Guild),
		charGuild:  make(map[string]uint32),
		charSkills: make(map[string]*CharGuildSkillState),
		invites:    make(map[guildInviteKey]guildInvite),
	}
	m.nextGuildID.Store(100)
	m.nextTeamID.Store(1000)
	return m
}

func GetGlobalGuildManager() *GuildManager {
	return globalGuildManager
}

func (m *GuildManager) SetDB(db *sql.DB) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.db = db
	if db == nil {
		return
	}
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS guilds (
			guild_id BIGINT PRIMARY KEY,
			name TEXT NOT NULL UNIQUE,
			level INT NOT NULL DEFAULT 1,
			leader_uuid TEXT NOT NULL,
			vice_uuid TEXT NOT NULL DEFAULT '',
			notice TEXT NOT NULL DEFAULT '',
			recruit_notice TEXT NOT NULL DEFAULT '',
			channel TEXT NOT NULL DEFAULT '',
			coin INT NOT NULL DEFAULT 0,
			create_time BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS guild_teams (
			team_id BIGINT PRIMARY KEY,
			guild_id BIGINT NOT NULL,
			name TEXT NOT NULL,
			leader_uuid TEXT NOT NULL,
			level INT NOT NULL DEFAULT 1,
			create_time BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS guild_members (
			char_uuid TEXT PRIMARY KEY,
			guild_id BIGINT NOT NULL,
			team_id BIGINT NOT NULL,
			acct_id BIGINT NOT NULL,
			join_time BIGINT NOT NULL,
			merit INT NOT NULL DEFAULT 0,
			all_merit INT NOT NULL DEFAULT 0
		)`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS leader_uuid TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS vice_uuid TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS recruit_notice TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS channel TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS create_time BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS auto_join BOOLEAN NOT NULL DEFAULT FALSE`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS level_limit INT NOT NULL DEFAULT 0`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS ladder_limit INT NOT NULL DEFAULT 0`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS settings_flag INT NOT NULL DEFAULT 0`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS guild_skills TEXT NOT NULL DEFAULT '{}'`,
		`DO $$ BEGIN IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'guilds' AND column_name = 'leader_char_id' AND is_nullable = 'NO') THEN ALTER TABLE guilds ALTER COLUMN leader_char_id DROP NOT NULL; END IF; END $$`,
		`ALTER TABLE guild_teams ADD COLUMN IF NOT EXISTS coin INT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_teams ADD COLUMN IF NOT EXISTS glory INT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_teams ADD COLUMN IF NOT EXISTS pve_open BOOLEAN NOT NULL DEFAULT FALSE`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS char_uuid TEXT NOT NULL DEFAULT ''`,
		`DO $$ BEGIN IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'guild_members' AND column_name = 'char_id' AND is_nullable = 'NO') AND NOT EXISTS (SELECT 1 FROM information_schema.table_constraints tc JOIN information_schema.key_column_usage kcu ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema WHERE tc.table_name = 'guild_members' AND tc.constraint_type = 'PRIMARY KEY' AND kcu.column_name = 'char_id') THEN ALTER TABLE guild_members ALTER COLUMN char_id DROP NOT NULL; END IF; END $$`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS team_id BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS acct_id BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS join_time BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS transferred_at BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS joined_day BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS all_merit INT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS last_gift_time BIGINT NOT NULL DEFAULT 0`,
		`CREATE TABLE IF NOT EXISTS guild_invites (
			target_uuid TEXT NOT NULL,
			guild_id INT NOT NULL,
			team_id INT NOT NULL,
			inviter_uuid TEXT NOT NULL,
			created_at INT NOT NULL DEFAULT 0,
			PRIMARY KEY (target_uuid, guild_id, team_id)
		)`,
		`CREATE TABLE IF NOT EXISTS char_guild_skills (
			char_uuid TEXT PRIMARY KEY,
			learned_json TEXT NOT NULL DEFAULT '{}',
			slots_json TEXT NOT NULL DEFAULT '[0,0,0,0,0,0,0,0,0]',
			flag INT NOT NULL DEFAULT 16
		)`,
		`CREATE TABLE IF NOT EXISTS guild_meta (
			key TEXT PRIMARY KEY,
			val INT NOT NULL DEFAULT 0
		)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			log.Printf("[guild] table init error: %v", err)
		}
	}
	m.loadFromDBLocked()
	var cnt int
	if err := db.QueryRow(`SELECT val FROM guild_meta WHERE key='bonfire_cnt'`).Scan(&cnt); err == nil && cnt >= 0 {
		m.bonfireCnt = uint32(cnt)
	}
}

func (m *GuildManager) loadFromDBLocked() {
	if m.db == nil {
		return
	}
	if m.invites == nil {
		m.invites = make(map[guildInviteKey]guildInvite)
	}
	var maxG, maxT uint32 = 100, 1000
	if rows, err := m.db.Query(`SELECT guild_id, name, level, leader_uuid, vice_uuid, notice, recruit_notice, channel, coin, create_time, auto_join, level_limit, ladder_limit, settings_flag, guild_skills FROM guilds`); err == nil {
		defer rows.Close()
		for rows.Next() {
			g := &Guild{
				Members: make(map[string]*GuildMember),
				Applies: make(map[string]uint32),
				Skills:  make(map[uint32]uint32),
			}
			var ct int64
			var lvlLim int32
			var skillsJSON string
			if rows.Scan(&g.ID, &g.Name, &g.Level, &g.LeaderUUID, &g.ViceUUID, &g.Notice, &g.RecruitNotice, &g.Channel, &g.Coin, &ct, &g.AutoJoin, &lvlLim, &g.LadderLimit, &g.SettingsFlag, &skillsJSON) == nil {
				g.CreateTime = uint32(ct)
				g.LevelLimit = uint8(lvlLim)
				_ = json.Unmarshal([]byte(skillsJSON), &g.Skills)
				if g.Skills == nil {
					g.Skills = make(map[uint32]uint32)
				}
				m.guilds[g.ID] = g
				if g.ID >= maxG {
					maxG = g.ID + 1
				}
			}
		}
	}
	if rows, err := m.db.Query(`SELECT team_id, guild_id, name, leader_uuid, level, create_time, coin, glory, pve_open FROM guild_teams`); err == nil {
		defer rows.Close()
		for rows.Next() {
			t := &GuildTeam{}
			var ct int64
			if rows.Scan(&t.ID, &t.GuildID, &t.Name, &t.LeaderUUID, &t.Level, &ct, &t.Coin, &t.Glory, &t.PveOpen) == nil {
				t.CreateTime = uint32(ct)
				if g, ok := m.guilds[t.GuildID]; ok {
					g.Teams = append(g.Teams, t)
				}
				if t.ID >= maxT {
					maxT = t.ID + 1
				}
			}
		}
	}
	if rows, err := m.db.Query(`SELECT char_uuid, guild_id, team_id, acct_id, join_time, transferred_at, joined_day, merit, all_merit, last_gift_time FROM guild_members`); err == nil {
		defer rows.Close()
		for rows.Next() {
			mem := &GuildMember{}
			var gid uint32
			var jt, ta, jd, lgt int64
			if rows.Scan(&mem.CharUUID, &gid, &mem.TeamID, &mem.AcctID, &jt, &ta, &jd, &mem.Merit, &mem.AllMerit, &lgt) == nil {
				mem.JoinTime = uint32(jt)
				mem.TransferredAt = uint32(ta)
				mem.JoinedDay = uint32(jd)
				mem.LastGiftTime = uint32(lgt)
				if g, ok := m.guilds[gid]; ok {
					g.Members[mem.CharUUID] = mem
					m.charGuild[mem.CharUUID] = gid
				}
			}
		}
	}
	if rows, err := m.db.Query(`SELECT target_uuid, guild_id, team_id, inviter_uuid, created_at FROM guild_invites`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var k guildInviteKey
			var v guildInvite
			var gid, tid, ca int64
			if rows.Scan(&k.targetUUID, &gid, &tid, &v.inviterUUID, &ca) == nil {
				k.guildID = uint32(gid)
				k.teamID = uint32(tid)
				v.createdAt = uint32(ca)
				m.invites[k] = v
			}
		}
	}
	if rows, err := m.db.Query(`SELECT char_uuid, learned_json, slots_json, flag FROM char_guild_skills`); err == nil {
		defer rows.Close()
		for rows.Next() {
			var charUUID, learnedJSON, slotsJSON string
			var flag uint32
			if rows.Scan(&charUUID, &learnedJSON, &slotsJSON, &flag) == nil {
				st := &CharGuildSkillState{
					Learned: make(map[uint32]uint32),
					Flag:    flag,
				}
				_ = json.Unmarshal([]byte(learnedJSON), &st.Learned)
				var slots []uint32
				if json.Unmarshal([]byte(slotsJSON), &slots) == nil {
					for i := 0; i < len(slots) && i < len(st.Slots); i++ {
						st.Slots[i] = slots[i]
					}
				}
				m.charSkills[charUUID] = st
			}
		}
	}
	m.nextGuildID.Store(maxG)
	m.nextTeamID.Store(maxT)
}

func (m *GuildManager) FindByName(name string) *Guild {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, g := range m.guilds {
		if strings.EqualFold(g.Name, name) {
			return g
		}
	}
	return nil
}

func (m *GuildManager) GetByChar(charUUID string) *Guild {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if gid, ok := m.charGuild[charUUID]; ok {
		return m.guilds[gid]
	}
	return nil
}

// GuildJoinRow represents one guild entry for /cGuildJoinList.php.
type GuildJoinRow struct {
	GuildID          uint32 `json:"guild_id"`
	GuildName        string `json:"guild_name"`
	GuildNumber      int    `json:"guild_number"`
	GuildMaxNum      int    `json:"guild_maxnum"`
	GuildActive      int32  `json:"guild_active"`
	GuildLevelLimit  int    `json:"guild_level_limit"`
	GuildLadderLimit int    `json:"guild_ladder_limit"`
	GuildNotice      string `json:"guild_notice"`
	AutoJoin         int    `json:"auto_join"`
}

// ListJoinGuilds returns all guilds formatted for the Guild Recruitment Board.
func (m *GuildManager) ListJoinGuilds() []GuildJoinRow {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]GuildJoinRow, 0, len(m.guilds))
	for _, g := range m.guilds {
		maxNum := 30 + int(g.Level)*5
			autoJoinVal := 0
			if g.AutoJoin {
				autoJoinVal = 1
			}
			out = append(out, GuildJoinRow{
				GuildID:          g.ID,
				GuildName:        g.Name,
				GuildNumber:      len(g.Members),
				GuildMaxNum:      maxNum,
				GuildActive:      g.Coin + int32(len(g.Members)*10),
				GuildLevelLimit:  1,
				GuildLadderLimit: 0,
				GuildNotice:      g.Notice,
				AutoJoin:         autoJoinVal,
			})
	}
	return out
}

// ListGuildRankRows returns guild leaderboard rows for /cguildranklist.php.
func (m *GuildManager) ListGuildRankRows(store *Store) []map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]map[string]any, 0, len(m.guilds))
	for _, g := range m.guilds {
		leaderLv := uint8(1)
		leaderName := ""
		var leaderMil uint32
		var leaderVipPts, leaderVipTime, leaderSuperVipTime uint32
		if leader := store.GetCharacterByUUID(g.LeaderUUID); leader != nil {
			leaderLv = leader.Level
			leaderName = leader.Name
			leaderMil = store.GetMilitaryStar(leader.CharID)
			if leader.Stats != nil {
				leaderVipPts = leader.Stats.VipPoints
				leaderVipTime = leader.Stats.VipTime
				leaderSuperVipTime = leader.Stats.SuperVipTime
			}
			if leaderVipPts == 0 {
				leaderVipPts = leader.VipPoints
			}
			if leaderVipTime == 0 {
				leaderVipTime = leader.VipTime
			}
			if leaderSuperVipTime == 0 {
				leaderSuperVipTime = leader.SuperVipTime
			}
		}
		var teamLevelSum uint32
		for _, t := range g.Teams {
			teamLevelSum += t.Level
		}
		out = append(out, map[string]any{
			"guild_id":                 g.ID,
			"guild_name":               g.Name,
			"guild_level":              g.Level,
			"guild_teamlevel":          teamLevelSum,
			"guild_active":             g.Coin + int32(len(g.Members)*10),
			"guild_number":             len(g.Members),
			"guild_leader":             leaderName,
			"guild_leader_level":       leaderLv,
			"guild_leader_mil_level":   leaderMil,
			"guild_leader_vippoint":    leaderVipPts,
			"guild_leader_vip":         leaderVipTime,
			"guild_leader_super_vip":   leaderSuperVipTime,
		})
	}
	for i := 1; i < len(out); i++ {
		cur := out[i]
		j := i - 1
		for j >= 0 && out[j]["guild_level"].(uint32) < cur["guild_level"].(uint32) {
			out[j+1] = out[j]
			j--
		}
		out[j+1] = cur
	}
	for i := range out {
		out[i]["rank"] = i + 1
	}
	return out
}

// ListTeamMembers returns member rows for /cTeamMember.php?tid=...
func (m *GuildManager) ListTeamMembers(tid uint32, store *Store) []map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, g := range m.guilds {
		var teamName, teamLeader string
		for _, t := range g.Teams {
			if t.ID == tid {
				teamName = t.Name
				teamLeader = t.LeaderUUID
				break
			}
		}
		if teamName == "" {
			continue
		}
		out := make([]map[string]any, 0)
		for _, mem := range g.Members {
			if mem.TeamID != tid {
				continue
			}
			ch := store.GetCharacterByUUID(mem.CharUUID)
			if ch == nil {
				continue
			}
			post := 0
			if mem.CharUUID == teamLeader {
				post = 3
			}
			if mem.CharUUID == g.ViceUUID {
				post = 2
			}
			if mem.CharUUID == g.LeaderUUID {
				post = 1
			}
			out = append(out, map[string]any{
				"char_uuid":         ch.CharUuid,
				"char_name":         ch.Name,
				"char_level":        ch.Level,
				"char_oid":          ch.CharID,
				"team_post":         post,
				"team_name":         teamName,
				"char_elo":          ch.Elo,
				"team_merit":        mem.Merit,
				"char_viptime":      ch.VipTime,
				"char_superviptime": ch.SuperVipTime,
				"char_vippoints":    ch.VipPoints,
				"elo_section_id":    1,
			})
		}
		return out
	}
	return []map[string]any{}
}

func (m *GuildManager) CreateGuild(c *Character, guildName, teamName string) (*Guild, error) {
	guildName = strings.TrimSpace(guildName)
	teamName = strings.TrimSpace(teamName)
	if guildName == "" || teamName == "" {
		return nil, fmt.Errorf("empty name")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.charGuild[c.CharUuid]; exists {
		return nil, fmt.Errorf("already in guild")
	}
	for _, g := range m.guilds {
		if strings.EqualFold(g.Name, guildName) {
			return nil, fmt.Errorf("guild name taken")
		}
	}
	gid := m.nextGuildID.Add(1)
	tid := m.nextTeamID.Add(1)
	now := uint32(time.Now().Unix())
	team := &GuildTeam{
		ID: tid, GuildID: gid, Name: teamName, LeaderUUID: c.CharUuid, Level: 1, CreateTime: now,
	}
	g := &Guild{
		ID: gid, Name: guildName, Level: 1, LeaderUUID: c.CharUuid,
		Notice: "Chào mừng đến với " + guildName + "!", Coin: 1000, CreateTime: now,
		Teams:   []*GuildTeam{team},
		Members: make(map[string]*GuildMember),
		Applies: make(map[string]uint32),
		Skills:  make(map[uint32]uint32),
	}
	m.guilds[gid] = g
	if m.db != nil {
		_, _ = m.db.Exec(`INSERT INTO guilds (guild_id, name, level, leader_char_id, leader_uuid, notice, coin, create_time) VALUES ($1,$2,1,$3,$4,$5,$6,$7)`,
			gid, guildName, c.CharID, c.CharUuid, g.Notice, g.Coin, now)
		_, _ = m.db.Exec(`INSERT INTO guild_teams (team_id, guild_id, name, leader_uuid, level, create_time) VALUES ($1,$2,$3,$4,1,$5)`,
			tid, gid, teamName, c.CharUuid, now)
	}
	m.addMemberLocked(g, tid, c.CharID, c.CharUuid, 2000, 2000, now)
	return g, nil
}

func (m *GuildManager) CreateTeam(charUUID, teamName string) (*Guild, *GuildTeam, error) {
	teamName = strings.TrimSpace(teamName)
	if teamName == "" {
		return nil, nil, fmt.Errorf("empty team name")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil, nil, fmt.Errorf("not in guild")
	}
	g := m.guilds[gid]
	if g == nil {
		return nil, nil, fmt.Errorf("guild not found")
	}
	allowed := isGuildOfficer(g, charUUID)
	if !allowed {
		for _, t := range g.Teams {
			if t.LeaderUUID == charUUID {
				allowed = true
				break
			}
		}
	}
	if !allowed {
		return nil, nil, fmt.Errorf("insufficient permission")
	}
	maxTeams := 2 + g.Level
	if uint32(len(g.Teams)) >= maxTeams {
		return nil, nil, fmt.Errorf("team limit reached")
	}
	const createTeamCost int32 = 1000
	if g.Coin < createTeamCost {
		return nil, nil, fmt.Errorf("insufficient guild coin")
	}
	g.Coin -= createTeamCost
	tid := m.nextTeamID.Add(1)
	now := uint32(time.Now().Unix())
	team := &GuildTeam{
		ID: tid, GuildID: gid, Name: teamName, LeaderUUID: charUUID, Level: 1, CreateTime: now,
	}
	g.Teams = append(g.Teams, team)
	if mem := g.Members[charUUID]; mem != nil {
		mem.TeamID = tid
		if m.db != nil {
			_, _ = m.db.Exec(`UPDATE guild_members SET team_id = $1 WHERE char_uuid = $2`, tid, charUUID)
		}
	}
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET coin = $1 WHERE guild_id = $2`, g.Coin, gid)
		_, _ = m.db.Exec(`INSERT INTO guild_teams (team_id, guild_id, name, leader_uuid, level, create_time) VALUES ($1,$2,$3,$4,1,$5)`,
			tid, gid, teamName, charUUID, now)
	}
	return g, team, nil
}

func (m *GuildManager) JoinOrApply(c *Character, guildID uint32, fast bool) (*Guild, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.charGuild[c.CharUuid]; exists {
		return nil, false
	}
	var g *Guild
	if guildID == 0 && fast {
		for _, cand := range m.guilds {
			g = cand
			break
		}
	} else {
		g = m.guilds[guildID]
	}
	if g == nil {
		return nil, false
	}
	if fast || g.AutoJoin || len(g.Members) == 0 {
		tid := uint32(0)
		if len(g.Teams) > 0 {
			tid = g.Teams[0].ID
		}
		m.addMemberLocked(g, tid, c.CharID, c.CharUuid, 0, 0, uint32(time.Now().Unix()))
		return g, true
	}
	g.Applies[c.CharUuid] = c.CharID
	return g, false
}

func (m *GuildManager) ApproveApply(leaderUUID, targetUUID string, teamID uint32) (*Guild, *GuildMember) {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[leaderUUID]
	if !ok {
		return nil, nil
	}
	g := m.guilds[gid]
	targetID, applied := g.Applies[targetUUID]
	if !applied {
		return nil, nil
	}
	delete(g.Applies, targetUUID)
	if teamID == 0 && len(g.Teams) > 0 {
		teamID = g.Teams[0].ID
	}
	mem := m.addMemberLocked(g, teamID, targetID, targetUUID, 0, 0, uint32(time.Now().Unix()))
	return g, mem
}

func (m *GuildManager) RejectApply(leaderUUID, targetUUID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if gid, ok := m.charGuild[leaderUUID]; ok {
		delete(m.guilds[gid].Applies, targetUUID)
	}
}

func (m *GuildManager) LeaveOrKick(targetUUID string) uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[targetUUID]
	if !ok {
		return 0
	}
	delete(m.charGuild, targetUUID)
	g := m.guilds[gid]
	if g != nil {
		delete(g.Members, targetUUID)
		if len(g.Members) == 0 {
			// Disband empty guild
			delete(m.guilds, gid)
			for k := range m.invites {
				if k.guildID == gid {
					delete(m.invites, k)
				}
			}
			if m.db != nil {
				_, _ = m.db.Exec(`DELETE FROM guild_invites WHERE guild_id = $1`, gid)
				_, _ = m.db.Exec(`DELETE FROM guild_members WHERE guild_id = $1`, gid)
				_, _ = m.db.Exec(`DELETE FROM guild_teams WHERE guild_id = $1`, gid)
				_, _ = m.db.Exec(`DELETE FROM guilds WHERE guild_id = $1`, gid)
			}
			return gid
		}
		if g.ViceUUID == targetUUID {
			g.ViceUUID = ""
		}
		if g.LeaderUUID == targetUUID {
			if g.ViceUUID != "" && g.Members[g.ViceUUID] != nil {
				g.LeaderUUID = g.ViceUUID
				g.ViceUUID = ""
			} else {
				for u := range g.Members {
					g.LeaderUUID = u
					break
				}
			}
			if m.db != nil {
				_, _ = m.db.Exec(`UPDATE guilds SET leader_uuid = $1, vice_uuid = $2 WHERE guild_id = $3`, g.LeaderUUID, g.ViceUUID, gid)
			}
		}
	}
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM guild_members WHERE char_uuid = $1`, targetUUID)
	}
	return gid
}

func (m *GuildManager) setGuildTextField(charUUID, text, query string, assign func(*Guild, string)) *Guild {
	if len(text) > 1000 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if !isGuildOfficer(g, charUUID) {
		return nil
	}
	assign(g, text)
	if m.db != nil {
		_, _ = m.db.Exec(query, text, gid)
	}
	return g
}

func (m *GuildManager) SetNotice(charUUID, notice string) *Guild {
	return m.setGuildTextField(charUUID, notice, `UPDATE guilds SET notice = $1 WHERE guild_id = $2`, func(g *Guild, s string) {
		g.Notice = s
	})
}

// SetAnnouncement updates the guild channel announcement text (Leader or Vice only, max 1000 bytes).
func (m *GuildManager) SetAnnouncement(charUUID, text string) *Guild {
	return m.setGuildTextField(charUUID, text, `UPDATE guilds SET channel = $1 WHERE guild_id = $2`, func(g *Guild, s string) {
		g.Channel = s
	})
}

func (m *GuildManager) UpgradeGuild(charUUID string) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if !isGuildOfficer(g, charUUID) || g.Level >= 9 {
		return nil
	}
	cost, ok := GuildUpgradeCost[g.Level]
	if !ok || g.Coin < cost {
		return nil
	}
	g.Coin -= cost
	g.Level++
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET level = $1, coin = $2 WHERE guild_id = $3`, g.Level, g.Coin, gid)
	}
	return g
}

func (m *GuildManager) Donate(charUUID string, amount int32) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	g.Coin += amount
	if mem := g.Members[charUUID]; mem != nil {
		mem.Merit += amount
		mem.AllMerit += amount
		if m.db != nil {
			_, _ = m.db.Exec(`UPDATE guild_members SET merit = $1, all_merit = $2 WHERE char_uuid = $3`, mem.Merit, mem.AllMerit, charUUID)
		}
	}
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET coin = $1 WHERE guild_id = $2`, g.Coin, gid)
	}
	return g
}

func (m *GuildManager) TossBonfire() uint32 {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.bonfireCnt++
	cnt := m.bonfireCnt
	if m.db != nil {
		if _, err := m.db.Exec(
			`INSERT INTO guild_meta (key, val) VALUES ('bonfire_cnt', $1)
			 ON CONFLICT (key) DO UPDATE SET val = EXCLUDED.val`,
			int(cnt),
		); err != nil {
			log.Printf("[guild] save bonfire_cnt error: %v", err)
		}
	}
	return cnt
}

func (m *GuildManager) GetBonfireCount() uint32 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.bonfireCnt
}

// JoinGuildByInvite adds a character directly to a guild/team (e.g., when accepting a guild invite).
func (m *GuildManager) JoinGuildByInvite(c *Character, guildID, teamID uint32) (*Guild, *GuildMember) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.charGuild[c.CharUuid]; exists {
		return nil, nil
	}
	g := m.guilds[guildID]
	if g == nil {
		return nil, nil
	}
	if teamID == 0 && len(g.Teams) > 0 {
		teamID = g.Teams[0].ID
	}
	mem := m.addMemberLocked(g, teamID, c.CharID, c.CharUuid, 0, 0, uint32(time.Now().Unix()))
	delete(g.Applies, c.CharUuid)
	return g, mem
}

// CreateInvite persists a guild or team invite for targetUUID.
func (m *GuildManager) CreateInvite(targetUUID string, guildID, teamID uint32, inviterUUID string) {
	if targetUUID == "" || guildID == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.invites == nil {
		m.invites = make(map[guildInviteKey]guildInvite)
	}
	now := uint32(time.Now().Unix())
	m.invites[guildInviteKey{targetUUID: targetUUID, guildID: guildID, teamID: teamID}] = guildInvite{
		inviterUUID: inviterUUID,
		createdAt:   now,
	}
	if m.db != nil {
		_, _ = m.db.Exec(
			`INSERT INTO guild_invites (target_uuid, guild_id, team_id, inviter_uuid, created_at)
			 VALUES ($1, $2, $3, $4, $5)
			 ON CONFLICT (target_uuid, guild_id, team_id) DO UPDATE
			 SET inviter_uuid = EXCLUDED.inviter_uuid, created_at = EXCLUDED.created_at`,
			targetUUID, int64(guildID), int64(teamID), inviterUUID, int64(now),
		)
	}
}

// ConsumeInvite checks and removes a pending guild or team invite, returning whether one existed.
func (m *GuildManager) ConsumeInvite(targetUUID string, guildID, teamID uint32) bool {
	if targetUUID == "" || guildID == 0 {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	key := guildInviteKey{targetUUID: targetUUID, guildID: guildID, teamID: teamID}
	if _, ok := m.invites[key]; !ok {
		return false
	}
	delete(m.invites, key)
	if m.db != nil {
		_, _ = m.db.Exec(
			`DELETE FROM guild_invites WHERE target_uuid = $1 AND guild_id = $2 AND team_id = $3`,
			targetUUID, int64(guildID), int64(teamID),
		)
	}
	return true
}

// MoveMember moves origUUID to destTeamID (and optionally swaps with destUUID),
// enforcing the 24h transfer cooldown and halving current merit.
func (m *GuildManager) MoveMember(actorUUID, origUUID string, destTeamID uint32, destUUID string) (*Guild, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[actorUUID]
	if !ok {
		return nil, fmt.Errorf("bạn chưa tham gia quân đoàn")
	}
	g := m.guilds[gid]
	if g == nil {
		return nil, fmt.Errorf("không tìm thấy quân đoàn")
	}
	origMem := g.Members[origUUID]
	if origMem == nil {
		return nil, fmt.Errorf("không tìm thấy thành viên cần chuyển")
	}
	if (actorUUID != origUUID || destUUID != "") && !isGuildOfficer(g, actorUUID) {
		return nil, fmt.Errorf("không có quyền chuyển thành viên")
	}
	destValid := false
	for _, t := range g.Teams {
		if t.ID == destTeamID {
			destValid = true
			break
		}
	}
	if !destValid || destTeamID == origMem.TeamID {
		return nil, fmt.Errorf("tiểu đội đích không hợp lệ")
	}
	var destMem *GuildMember
	if destUUID != "" {
		destMem = g.Members[destUUID]
		if destMem == nil || destMem == origMem || destMem.TeamID != destTeamID {
			return nil, fmt.Errorf("thành viên hoán đổi không hợp lệ")
		}
	}
	now := uint32(time.Now().Unix())
	moving := []*GuildMember{origMem}
	if destMem != nil {
		moving = append(moving, destMem)
	}
	for _, mem := range moving {
		if mem.TransferredAt > 0 && (now < mem.TransferredAt || now-mem.TransferredAt < guildDaySeconds) {
			return nil, fmt.Errorf("chưa đủ 24 giờ kể từ lần chuyển tiểu đội trước")
		}
	}
	origTeamID := origMem.TeamID
	origMem.TeamID = destTeamID
	if destMem != nil {
		destMem.TeamID = origTeamID
	}
	for _, mem := range moving {
		mem.Merit = mem.Merit / 2
		mem.TransferredAt = now
		if m.db != nil {
			_, _ = m.db.Exec(
				`UPDATE guild_members SET team_id = $1, merit = $2, transferred_at = $3 WHERE char_uuid = $4`,
				mem.TeamID, mem.Merit, int64(mem.TransferredAt), mem.CharUUID,
			)
		}
	}
	return g, nil
}

// ChangePost updates guild leader/vice/team-captain post for targetUUID.
func (m *GuildManager) ChangePost(actorUUID, targetUUID string, post int32, teamID uint32) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[actorUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil || g.LeaderUUID != actorUUID {
		return nil
	}
	if g.Members[targetUUID] == nil {
		return nil
	}
	switch post {
	case 10, 1: // Guild Leader transfer
		g.LeaderUUID = targetUUID
		if g.ViceUUID == targetUUID {
			g.ViceUUID = ""
		}
	case 9, 2: // Vice Leader
		g.ViceUUID = targetUUID
	case 5, 3: // Team Captain
		for _, t := range g.Teams {
			if t.ID == teamID {
				t.LeaderUUID = targetUUID
				if m.db != nil {
					_, _ = m.db.Exec(`UPDATE guild_teams SET leader_uuid = $1 WHERE team_id = $2`, targetUUID, teamID)
				}
				break
			}
		}
	default: // Demote from vice
		if g.ViceUUID == targetUUID {
			g.ViceUUID = ""
		}
	}
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET leader_uuid = $1, vice_uuid = $2 WHERE guild_id = $3`, g.LeaderUUID, g.ViceUUID, gid)
	}
	return g
}

// RenameGuild renames the guild if actor is leader.
func (m *GuildManager) RenameGuild(actorUUID, newName string) *Guild {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[actorUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil || g.LeaderUUID != actorUUID {
		return nil
	}
	for _, other := range m.guilds {
		if other.ID != gid && strings.EqualFold(other.Name, newName) {
			return nil
		}
	}
	g.Name = newName
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET name = $1 WHERE guild_id = $2`, newName, gid)
	}
	return g
}

// SetTeamPveFlag toggles the PvE flag on the actor's team.
func (m *GuildManager) SetTeamPveFlag(actorUUID string, open bool) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[actorUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil {
		return nil
	}
	mem := g.Members[actorUUID]
	if mem == nil {
		return nil
	}
	for _, t := range g.Teams {
		if t.ID == mem.TeamID {
			if open && !t.PveOpen {
				// Deduct daily Team PvE open fee from team coin if available (KEEP[lv][1] from guild_team_atlas.gd)
				lv := int(t.Level)
				if lv < 1 {
					lv = 1
				} else if lv > 9 {
					lv = 9
				}
				fee := int32(1000 + (lv-1)*125)
				if t.Coin < fee {
					return nil
				}
				t.Coin -= fee
			}
			t.PveOpen = open
			if m.db != nil {
				_, _ = m.db.Exec(`UPDATE guild_teams SET coin = $1, pve_open = $2 WHERE team_id = $3`, t.Coin, t.PveOpen, t.ID)
			}
			break
		}
	}
	return g
}

// AddTeamGlory adds glory (Uy Vọng Team) to the character's team and persists to DB.

// DisbandTeam lets an officer dissolve an empty team. Returns nil if the team is non-empty, is the last team, or the actor has no officer rank.
func (m *GuildManager) DisbandTeam(actorUUID string, teamID uint32) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[actorUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil {
		return nil
	}
	// Only leader or vice can disband
	if actorUUID != g.LeaderUUID && actorUUID != g.ViceUUID {
		return nil
	}
	// Must have more than 1 team
	if len(g.Teams) <= 1 {
		return nil
	}
	// Check the team exists and is empty
	found := -1
	for i, t := range g.Teams {
		if t.ID == teamID {
			found = i
			break
		}
	}
	if found < 0 {
		return nil
	}
	// Ensure no members in this team
	for _, mem := range g.Members {
		if mem.TeamID == teamID {
			return nil // team has members, cannot disband
		}
	}
	g.Teams = append(g.Teams[:found], g.Teams[found+1:]...)
	if m.db != nil {
		_, _ = m.db.Exec(`DELETE FROM guild_teams WHERE team_id = $1`, teamID)
	}
	return g
}

func (m *GuildManager) AddTeamGlory(charUUID string, addGlory int32) *Guild {
	if addGlory <= 0 || charUUID == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil {
		return nil
	}
	mem := g.Members[charUUID]
	if mem == nil {
		return nil
	}
	for _, t := range g.Teams {
		if t.ID == mem.TeamID {
			t.Glory += addGlory
			if m.db != nil {
				_, _ = m.db.Exec(`UPDATE guild_teams SET glory = $1 WHERE team_id = $2`, t.Glory, t.ID)
			}
			return g
		}
	}
	return nil
}

func (m *GuildManager) ensureCharSkillsLocked(charUUID string) *CharGuildSkillState {
	if m.charSkills == nil {
		m.charSkills = make(map[string]*CharGuildSkillState)
	}
	st, ok := m.charSkills[charUUID]
	if !ok {
		st = &CharGuildSkillState{
			Learned: make(map[uint32]uint32),
			Flag:    1 << 4, // slot 4 (active skill) unlocked by default
		}
		m.charSkills[charUUID] = st
	}
	return st
}

// GetCharSkillState returns a copy of the character's guild skill state.
func (m *GuildManager) GetCharSkillState(charUUID string) CharGuildSkillState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	cp := CharGuildSkillState{
		Learned: make(map[uint32]uint32, len(st.Learned)),
		Slots:   st.Slots,
		Flag:    st.Flag,
	}
	for k, v := range st.Learned {
		cp.Learned[k] = v
	}
	return cp
}

// LearnCharSkill increments the level of skillID for charUUID.
func (m *GuildManager) LearnCharSkill(charUUID string, skillID uint32) CharGuildSkillState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	if skillID > 0 {
		st.Learned[skillID]++
		m.saveCharSkillsLocked(charUUID, st)
	}
	return m.copySkillStateLocked(st)
}

// UnlockCharSkillSlot unlocks a valid guild skill slot (1, 5, 6, 7, 8) in Flag after deducting member merit.
func (m *GuildManager) UnlockCharSkillSlot(charUUID string, slot uint32) CharGuildSkillState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	slotIdx := -1
	for i, s := range validUnlockSkillSlots {
		if s == slot {
			slotIdx = i
			break
		}
	}
	if slotIdx < 0 || (st.Flag&(1<<slot)) != 0 {
		return m.copySkillStateLocked(st)
	}
	_, mem := m.memberLocked(charUUID)
	cost := int32(750 * slotIdx * slotIdx)
	if !m.deductMemberMeritLocked(mem, charUUID, cost) {
		return m.copySkillStateLocked(st)
	}
	st.Flag |= (1 << slot)
	m.saveCharSkillsLocked(charUUID, st)
	return m.copySkillStateLocked(st)
}

// SetCharSkillSlot equips skillID into slot (0..8).
func (m *GuildManager) SetCharSkillSlot(charUUID string, slot, skillID uint32) CharGuildSkillState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	if slot < 9 {
		st.Flag |= (1 << slot)
		st.Slots[slot] = skillID
		m.saveCharSkillsLocked(charUUID, st)
	}
	return m.copySkillStateLocked(st)
}

func (m *GuildManager) copySkillStateLocked(st *CharGuildSkillState) CharGuildSkillState {
	cp := CharGuildSkillState{
		Learned: make(map[uint32]uint32, len(st.Learned)),
		Slots:   st.Slots,
		Flag:    st.Flag,
	}
	for k, v := range st.Learned {
		cp.Learned[k] = v
	}
	return cp
}
func (m *GuildManager) RenameTeam(actorUUID string, teamID uint32, newName string) *Guild {
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[actorUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil {
		return nil
	}
	for _, t := range g.Teams {
		if t.ID == teamID {
			t.Name = newName
			if m.db != nil {
				_, _ = m.db.Exec(`UPDATE guild_teams SET name = $1 WHERE team_id = $2`, newName, teamID)
			}
			return g
		}
	}
	return nil
}

func (m *GuildManager) saveCharSkillsLocked(charUUID string, st *CharGuildSkillState) {
	if m.db == nil || st == nil {
		return
	}
	learnedJSON, _ := json.Marshal(st.Learned)
	slotsJSON, _ := json.Marshal(st.Slots)
	_, _ = m.db.Exec(
		`INSERT INTO char_guild_skills (char_uuid, learned_json, slots_json, flag)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (char_uuid) DO UPDATE SET learned_json = EXCLUDED.learned_json, slots_json = EXCLUDED.slots_json, flag = EXCLUDED.flag`,
		charUUID, string(learnedJSON), string(slotsJSON), st.Flag,
	)
}

func (m *GuildManager) saveGuildSkillsLocked(g *Guild) {
	if m.db == nil || g == nil {
		return
	}
	skillsJSON, _ := json.Marshal(g.Skills)
	_, _ = m.db.Exec(`UPDATE guilds SET coin = $1, guild_skills = $2 WHERE guild_id = $3`, g.Coin, string(skillsJSON), g.ID)
}

// FindByID returns a guild by ID, or nil if not found.
func (m *GuildManager) FindByID(guildID uint32) *Guild {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.guilds[guildID]
}

// GetTeamByID returns the guild and team matching teamID, or (nil, nil).
func (m *GuildManager) GetTeamByID(teamID uint32) (*Guild, *GuildTeam) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, g := range m.guilds {
		for _, t := range g.Teams {
			if t.ID == teamID {
				return g, t
			}
		}
	}
	return nil, nil
}

// SetRecruitNotice updates the guild's recruitment notice (Leader or Vice only).
func (m *GuildManager) SetRecruitNotice(charUUID, text string) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil || (g.LeaderUUID != charUUID && g.ViceUUID != charUUID) {
		return nil
	}
	g.RecruitNotice = strings.TrimSpace(text)
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET recruit_notice = $1 WHERE guild_id = $2`, g.RecruitNotice, g.ID)
	}
	return g
}

// SetGuildOp updates guild settings (1=bitmask, 2=level limit, 3=ladder limit).
func (m *GuildManager) SetGuildOp(charUUID string, opType, param int32) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	if g == nil || (g.LeaderUUID != charUUID && g.ViceUUID != charUUID) {
		return nil
	}
	switch opType {
	case 1:
		g.SettingsFlag = uint32(param)
		g.AutoJoin = (param & 1) != 0
	case 2:
		if param < 0 {
			param = 0
		} else if param > 255 {
			param = 255
		}
		g.LevelLimit = uint8(param)
	case 3:
		g.LadderLimit = param
	default:
		return nil
	}
	if m.db != nil {
		_, _ = m.db.Exec(
			`UPDATE guilds SET auto_join = $1, level_limit = $2, ladder_limit = $3, settings_flag = $4 WHERE guild_id = $5`,
			g.AutoJoin, int32(g.LevelLimit), g.LadderLimit, int32(g.SettingsFlag), g.ID,
		)
	}
	return g
}

// ResearchGuildSkill upgrades a corps-level guild skill (Leader/Vice), deducting guild coin.
func (m *GuildManager) ResearchGuildSkill(charUUID string, skillID uint32) (*Guild, uint32, bool) {
	if skillID == 0 {
		return nil, 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil, 0, false
	}
	g := m.guilds[gid]
	if !isGuildOfficer(g, charUUID) {
		return nil, 0, false
	}
	curLv := g.Skills[skillID]
	if curLv >= 9 {
		return nil, curLv, false
	}
	cost := GuildSkillResearchCost(skillID, curLv+1)
	if g.Coin < cost {
		return nil, curLv, false
	}
	g.Coin -= cost
	g.Skills[skillID] = curLv + 1
	m.saveGuildSkillsLocked(g)
	return g, g.Skills[skillID], true
}

// LearnCharSkillWithMerit learns/upgrades a personal guild skill up to the guild's researched level and deducts member merit.
func (m *GuildManager) LearnCharSkillWithMerit(charUUID string, skillID uint32) (CharGuildSkillState, *GuildMember, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	g, mem := m.memberLocked(charUUID)
	if skillID == 0 || g == nil || mem == nil {
		return m.copySkillStateLocked(st), mem, false
	}
	curLv := st.Learned[skillID]
	if curLv >= 9 || curLv >= g.Skills[skillID] {
		return m.copySkillStateLocked(st), mem, false
	}
	cost := GuildSkillMeritCost(skillID, curLv+1)
	if !m.deductMemberMeritLocked(mem, charUUID, cost) {
		return m.copySkillStateLocked(st), mem, false
	}
	st.Learned[skillID] = curLv + 1
	m.saveCharSkillsLocked(charUUID, st)
	return m.copySkillStateLocked(st), mem, true
}

// ClaimGuildGift checks daily guild gift eligibility and records claim timestamp.
func (m *GuildManager) ClaimGuildGift(charUUID string, now uint32) (uint32, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return 0, false
	}
	g := m.guilds[gid]
	if g == nil {
		return 0, false
	}
	mem := g.Members[charUUID]
	if mem == nil {
		return 0, false
	}
	if mem.LastGiftTime > 0 {
		lastDay := time.Unix(int64(mem.LastGiftTime), 0).Format("2006-01-02")
		nowDay := time.Unix(int64(now), 0).Format("2006-01-02")
		if lastDay == nowDay {
			return mem.LastGiftTime, false
		}
	}
	mem.LastGiftTime = now
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guild_members SET last_gift_time = $1 WHERE char_uuid = $2`, int64(now), charUUID)
	}
	return now, true
}

// DonateToTeam adds coin to the member's team and credits member merit.
func (m *GuildManager) DonateToTeam(charUUID string, amount int32) (*Guild, *GuildTeam, bool) {
	if amount <= 0 {
		return nil, nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil, nil, false
	}
	g := m.guilds[gid]
	if g == nil {
		return nil, nil, false
	}
	mem := g.Members[charUUID]
	if mem == nil {
		return nil, nil, false
	}
	var team *GuildTeam
	for _, t := range g.Teams {
		if t.ID == mem.TeamID {
			team = t
			break
		}
	}
	if team == nil {
		return nil, nil, false
	}
	team.Coin += amount
	mem.Merit += amount
	mem.AllMerit += amount
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guild_teams SET coin = $1 WHERE team_id = $2`, team.Coin, team.ID)
		_, _ = m.db.Exec(`UPDATE guild_members SET merit = $1, all_merit = $2 WHERE char_uuid = $3`, mem.Merit, mem.AllMerit, charUUID)
	}
	return g, team, true
}

// AddMemberMerit adds merit and all_merit to a guild member (e.g. post-match PvP reward).
// Returns the added merit if the character is in a guild, or 0 otherwise.
func (m *GuildManager) AddMemberMerit(charUUID string, add int32) int32 {
	if add <= 0 || charUUID == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return 0
	}
	g := m.guilds[gid]
	if g == nil {
		return 0
	}
	mem := g.Members[charUUID]
	if mem == nil {
		return 0
	}
	mem.Merit += add
	mem.AllMerit += add
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guild_members SET merit = $1, all_merit = $2 WHERE char_uuid = $3`, mem.Merit, mem.AllMerit, charUUID)
	}
	return add
}
