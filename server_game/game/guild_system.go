package game

import (
	"database/sql"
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
	Coin          int32
	CreateTime    uint32
	AutoJoin      bool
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
	TeamID     uint32
	CharUUID   string
	AcctID     uint32
	JoinTime   uint32
	Merit      int32
	AllMerit   int32
}

// GuildManager manages guilds, teams, members, applies, and bonfire/boss state.
type GuildManager struct {
	mu          sync.RWMutex
	db          *sql.DB
	guilds      map[uint32]*Guild
	charGuild   map[string]uint32                // charUuid -> guildID
	charSkills  map[string]*CharGuildSkillState  // charUuid -> learned & equipped guild skills
	nextGuildID atomic.Uint32
	nextTeamID  atomic.Uint32
	bonfireCnt  uint32
}

// CharGuildSkillState stores a character's learned guild skills and equipped skill slots.
type CharGuildSkillState struct {
	Learned map[uint32]uint32
	Slots   [4]uint32
	Flag    uint32
}

var globalGuildManager = NewGuildManager()

func NewGuildManager() *GuildManager {
	m := &GuildManager{
		guilds:     make(map[uint32]*Guild),
		charGuild:  make(map[string]uint32),
		charSkills: make(map[string]*CharGuildSkillState),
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
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS create_time BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guilds ADD COLUMN IF NOT EXISTS auto_join BOOLEAN NOT NULL DEFAULT FALSE`,
		`ALTER TABLE guilds ALTER COLUMN leader_char_id DROP NOT NULL`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS char_uuid TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE guild_members ALTER COLUMN char_id DROP NOT NULL`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS team_id BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS acct_id BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS join_time BIGINT NOT NULL DEFAULT 0`,
		`ALTER TABLE guild_members ADD COLUMN IF NOT EXISTS all_merit INT NOT NULL DEFAULT 0`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			log.Printf("[guild] table init error: %v", err)
		}
	}
	m.loadFromDBLocked()
}

func (m *GuildManager) loadFromDBLocked() {
	if m.db == nil {
		return
	}
	var maxG, maxT uint32 = 100, 1000
	if rows, err := m.db.Query(`SELECT guild_id, name, level, leader_uuid, vice_uuid, notice, recruit_notice, coin, create_time FROM guilds`); err == nil {
		defer rows.Close()
		for rows.Next() {
			g := &Guild{
				Members: make(map[string]*GuildMember),
				Applies: make(map[string]uint32),
				Skills:  make(map[uint32]uint32),
			}
			var ct int64
			if rows.Scan(&g.ID, &g.Name, &g.Level, &g.LeaderUUID, &g.ViceUUID, &g.Notice, &g.RecruitNotice, &g.Coin, &ct) == nil {
				g.CreateTime = uint32(ct)
				m.guilds[g.ID] = g
				if g.ID >= maxG {
					maxG = g.ID + 1
				}
			}
		}
	}
	if rows, err := m.db.Query(`SELECT team_id, guild_id, name, leader_uuid, level, create_time FROM guild_teams`); err == nil {
		defer rows.Close()
		for rows.Next() {
			t := &GuildTeam{}
			var ct int64
			if rows.Scan(&t.ID, &t.GuildID, &t.Name, &t.LeaderUUID, &t.Level, &ct) == nil {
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
	if rows, err := m.db.Query(`SELECT char_uuid, guild_id, team_id, acct_id, join_time, merit, all_merit FROM guild_members`); err == nil {
		defer rows.Close()
		for rows.Next() {
			mem := &GuildMember{}
			var gid uint32
			var jt int64
			if rows.Scan(&mem.CharUUID, &gid, &mem.TeamID, &mem.AcctID, &jt, &mem.Merit, &mem.AllMerit) == nil {
				mem.JoinTime = uint32(jt)
				if g, ok := m.guilds[gid]; ok {
					g.Members[mem.CharUUID] = mem
					m.charGuild[mem.CharUUID] = gid
				}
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
		if leader := store.GetCharacterByUUID(g.LeaderUUID); leader != nil {
			leaderLv = leader.Level
		}
		out = append(out, map[string]any{
			"guild_id":               g.ID,
			"guild_name":             g.Name,
			"guild_level":            g.Level,
			"guild_active":           g.Coin + int32(len(g.Members)*10),
			"guild_number":           len(g.Members),
			"guild_leader_level":     leaderLv,
			"guild_leader_mil_level": 0,
		})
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
	mem := &GuildMember{
		TeamID: tid, CharUUID: c.CharUuid, AcctID: c.CharID, JoinTime: now,
	}
	g := &Guild{
		ID: gid, Name: guildName, Level: 1, LeaderUUID: c.CharUuid,
		Notice: "Chào mừng đến với " + guildName + "!", CreateTime: now,
		Teams:   []*GuildTeam{team},
		Members: map[string]*GuildMember{c.CharUuid: mem},
		Applies: make(map[string]uint32),
		Skills:  make(map[uint32]uint32),
	}
	m.guilds[gid] = g
	m.charGuild[c.CharUuid] = gid
	if m.db != nil {
		_, _ = m.db.Exec(`INSERT INTO guilds (guild_id, name, level, leader_char_id, leader_uuid, notice, create_time) VALUES ($1,$2,1,$3,$4,$5,$6)`,
			gid, guildName, c.CharID, c.CharUuid, g.Notice, now)
		_, _ = m.db.Exec(`INSERT INTO guild_teams (team_id, guild_id, name, leader_uuid, level, create_time) VALUES ($1,$2,$3,$4,1,$5)`,
			tid, gid, teamName, c.CharUuid, now)
		_, _ = m.db.Exec(`INSERT INTO guild_members (char_uuid, guild_id, team_id, acct_id, join_time) VALUES ($1,$2,$3,$4,$5)`,
			c.CharUuid, gid, tid, c.CharID, now)
	}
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
		now := uint32(time.Now().Unix())
		g.Members[c.CharUuid] = &GuildMember{
			TeamID: tid, CharUUID: c.CharUuid, AcctID: c.CharID, JoinTime: now,
		}
		m.charGuild[c.CharUuid] = g.ID
		if m.db != nil {
			_, _ = m.db.Exec(`INSERT INTO guild_members (char_uuid, guild_id, team_id, acct_id, join_time) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
				c.CharUuid, g.ID, tid, c.CharID, now)
		}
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
	now := uint32(time.Now().Unix())
	mem := &GuildMember{TeamID: teamID, CharUUID: targetUUID, AcctID: targetID, JoinTime: now}
	g.Members[targetUUID] = mem
	m.charGuild[targetUUID] = gid
	if m.db != nil {
		_, _ = m.db.Exec(`INSERT INTO guild_members (char_uuid, guild_id, team_id, acct_id, join_time) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
			targetUUID, gid, teamID, targetID, now)
	}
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
			if m.db != nil {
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

func (m *GuildManager) SetNotice(charUUID, notice string) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	g.Notice = notice
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET notice = $1 WHERE guild_id = $2`, notice, gid)
	}
	return g
}

func (m *GuildManager) UpgradeGuild(charUUID string) *Guild {
	m.mu.Lock()
	defer m.mu.Unlock()
	gid, ok := m.charGuild[charUUID]
	if !ok {
		return nil
	}
	g := m.guilds[gid]
	g.Level++
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guilds SET level = $1 WHERE guild_id = $2`, g.Level, gid)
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
	return m.bonfireCnt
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
	now := uint32(time.Now().Unix())
	mem := &GuildMember{
		TeamID: teamID, CharUUID: c.CharUuid, AcctID: c.CharID, JoinTime: now,
	}
	g.Members[c.CharUuid] = mem
	m.charGuild[c.CharUuid] = guildID
	delete(g.Applies, c.CharUuid)
	if m.db != nil {
		_, _ = m.db.Exec(`INSERT INTO guild_members (char_uuid, guild_id, team_id, acct_id, join_time) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
			c.CharUuid, guildID, teamID, c.CharID, now)
	}
	return g, mem
}

// MoveMember moves a member to destTeamID (and optionally swaps with destUUID).
func (m *GuildManager) MoveMember(actorUUID, origUUID string, destTeamID uint32, destUUID string) *Guild {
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
	origMem := g.Members[origUUID]
	if origMem == nil {
		return nil
	}
	origTeamID := origMem.TeamID
	origMem.TeamID = destTeamID
	if m.db != nil {
		_, _ = m.db.Exec(`UPDATE guild_members SET team_id = $1 WHERE char_uuid = $2`, destTeamID, origUUID)
	}
	if destUUID != "" {
		if destMem := g.Members[destUUID]; destMem != nil {
			destMem.TeamID = origTeamID
			if m.db != nil {
				_, _ = m.db.Exec(`UPDATE guild_members SET team_id = $1 WHERE char_uuid = $2`, origTeamID, destUUID)
			}
		}
	}
	return g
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
	case 1: // Guild Leader transfer
		g.LeaderUUID = targetUUID
		if g.ViceUUID == targetUUID {
			g.ViceUUID = ""
		}
	case 2: // Vice Leader
		g.ViceUUID = targetUUID
	case 3: // Team Captain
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
			t.PveOpen = open
			break
		}
	}
	return g
}

func (m *GuildManager) ensureCharSkillsLocked(charUUID string) *CharGuildSkillState {
	if m.charSkills == nil {
		m.charSkills = make(map[string]*CharGuildSkillState)
	}
	st, ok := m.charSkills[charUUID]
	if !ok {
		st = &CharGuildSkillState{
			Learned: make(map[uint32]uint32),
			Flag:    1, // slot 0 unlocked by default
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
	}
	return m.copySkillStateLocked(st)
}

// UnlockCharSkillSlot unlocks a skill slot (0..3) in Flag.
func (m *GuildManager) UnlockCharSkillSlot(charUUID string, slot uint32) CharGuildSkillState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	if slot < 4 {
		st.Flag |= (1 << slot)
	}
	return m.copySkillStateLocked(st)
}

// SetCharSkillSlot equips skillID into slot (0..3).
func (m *GuildManager) SetCharSkillSlot(charUUID string, slot, skillID uint32) CharGuildSkillState {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := m.ensureCharSkillsLocked(charUUID)
	if slot < 4 {
		st.Flag |= (1 << slot)
		st.Slots[slot] = skillID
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
