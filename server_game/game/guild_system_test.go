package game

import (
	"strings"
	"testing"
	"time"
)

func newTestGuildManager() *GuildManager {
	m := &GuildManager{
		guilds:     make(map[uint32]*Guild),
		charGuild:  make(map[string]uint32),
		charSkills: make(map[string]*CharGuildSkillState),
	}
	m.nextGuildID.Store(101)
	m.nextTeamID.Store(1001)
	return m
}

func TestGuildChangePostClientCodes(t *testing.T) {
	m := newTestGuildManager()
	leader := &Character{CharID: 1, CharUuid: "u-leader"}
	vice := &Character{CharID: 2, CharUuid: "u-vice"}
	capCand := &Character{CharID: 3, CharUuid: "u-cap"}

	g, _ := m.CreateGuild(leader, "TestGuild", "Team1")
	if g == nil || len(g.Teams) == 0 {
		t.Fatalf("failed to create guild")
	}
	teamID := g.Teams[0].ID

	// Add vice and capCand as members
	m.mu.Lock()
	g.Members[vice.CharUuid] = &GuildMember{TeamID: teamID, CharUUID: vice.CharUuid, AcctID: vice.CharID}
	m.charGuild[vice.CharUuid] = g.ID
	g.Members[capCand.CharUuid] = &GuildMember{TeamID: teamID, CharUUID: capCand.CharUuid, AcctID: capCand.CharID}
	m.charGuild[capCand.CharUuid] = g.ID
	m.mu.Unlock()

	// 9 = Vice Leader
	if got := m.ChangePost(leader.CharUuid, vice.CharUuid, 9, teamID); got == nil || got.ViceUUID != vice.CharUuid {
		t.Fatalf("expected ViceUUID=%s, got %+v", vice.CharUuid, got)
	}
	// 5 = Team Captain
	if got := m.ChangePost(leader.CharUuid, capCand.CharUuid, 5, teamID); got == nil || got.Teams[0].LeaderUUID != capCand.CharUuid {
		t.Fatalf("expected Team LeaderUUID=%s", capCand.CharUuid)
	}
	// 0 = Demote Vice
	if got := m.ChangePost(leader.CharUuid, vice.CharUuid, 0, teamID); got == nil || got.ViceUUID != "" {
		t.Fatalf("expected ViceUUID cleared, got %q", got.ViceUUID)
	}
	// 10 = Transfer Guild Leader
	if got := m.ChangePost(leader.CharUuid, vice.CharUuid, 10, teamID); got == nil || got.LeaderUUID != vice.CharUuid {
		t.Fatalf("expected LeaderUUID=%s, got %q", vice.CharUuid, got.LeaderUUID)
	}
}

func TestGuildSkillsAndSlots4To8(t *testing.T) {
	m := newTestGuildManager()
	leader := &Character{CharID: 10, CharUuid: "u-10"}
	g, _ := m.CreateGuild(leader, "SkillGuild", "Team1")
	if g == nil || g.Coin != 1000 || g.Members[leader.CharUuid].Merit != 2000 || g.Members[leader.CharUuid].AllMerit != 2000 {
		t.Fatalf("CreateGuild initial balances unexpected: g=%+v", g)
	}
	m.Donate(leader.CharUuid, 2000)

	// Learning before guild researches should fail (research cap)
	if _, _, ok := m.LearnCharSkillWithMerit(leader.CharUuid, 7001); ok {
		t.Fatalf("LearnCharSkillWithMerit should fail before guild research")
	}

	// Research corps skill (7001%10=1 <= 2 -> costs 1300 for lv 1; 3000 - 1300 = 1700)
	gRes, lv, ok := m.ResearchGuildSkill(leader.CharUuid, 7001)
	if !ok || lv != 1 || gRes.Coin != 1700 {
		t.Fatalf("ResearchGuildSkill unexpected: ok=%v lv=%d coin=%d", ok, lv, gRes.Coin)
	}

	// Learn personal skill with merit (4000 merit -> costs 500 for lv 1)
	st, mem, ok := m.LearnCharSkillWithMerit(leader.CharUuid, 7001)
	if !ok || st.Learned[7001] != 1 || mem.Merit != 3500 {
		t.Fatalf("LearnCharSkillWithMerit unexpected: ok=%v learned=%d merit=%d", ok, st.Learned[7001], mem.Merit)
	}

	// Learning above guild research cap should fail
	if _, _, ok := m.LearnCharSkillWithMerit(leader.CharUuid, 7001); ok {
		t.Fatalf("LearnCharSkillWithMerit should not exceed guild research level")
	}

	// Default flag should unlock slot 4 (active)
	if st.Flag&(1<<4) == 0 {
		t.Fatalf("expected slot 4 unlocked by default, flag=%d", st.Flag)
	}

	// Invalid slot should be ignored without spending merit
	st = m.UnlockCharSkillSlot(leader.CharUuid, 2)
	if st.Flag&(1<<2) != 0 || mem.Merit != 3500 {
		t.Fatalf("invalid slot 2 should not unlock or cost merit: flag=%d merit=%d", st.Flag, mem.Merit)
	}

	// Unlock passive slot 6 (index 2 in {1,5,6,7,8} -> costs 3000 merit) and equip skill
	st = m.UnlockCharSkillSlot(leader.CharUuid, 6)
	if st.Flag&(1<<6) == 0 || mem.Merit != 500 {
		t.Fatalf("expected slot 6 unlocked costing 3000 merit, flag=%d merit=%d", st.Flag, mem.Merit)
	}
	// Duplicate unlock is a no-op
	st = m.UnlockCharSkillSlot(leader.CharUuid, 6)
	if mem.Merit != 500 {
		t.Fatalf("duplicate slot 6 unlock should not deduct merit: merit=%d", mem.Merit)
	}
	// Insufficient merit for slot 5 (costs 750 > 500)
	st = m.UnlockCharSkillSlot(leader.CharUuid, 5)
	if st.Flag&(1<<5) != 0 || mem.Merit != 500 {
		t.Fatalf("slot 5 should not unlock with insufficient merit: flag=%d merit=%d", st.Flag, mem.Merit)
	}
	// Slot 1 costs 0 merit
	st = m.UnlockCharSkillSlot(leader.CharUuid, 1)
	if st.Flag&(1<<1) == 0 || mem.Merit != 500 {
		t.Fatalf("slot 1 should unlock for 0 merit: flag=%d merit=%d", st.Flag, mem.Merit)
	}

	st = m.SetCharSkillSlot(leader.CharUuid, 6, 7001)
	if st.Slots[6] != 7001 {
		t.Fatalf("expected slot 6 skill=7001, got %d", st.Slots[6])
	}
}

func TestGuildOpRecruitGiftAndTeamDonate(t *testing.T) {
	m := newTestGuildManager()
	leader := &Character{CharID: 20, CharUuid: "u-20"}
	g, _ := m.CreateGuild(leader, "OpGuild", "Team1")

	if g = m.SetRecruitNotice(leader.CharUuid, "Tuyển mem chăm chỉ"); g == nil || g.RecruitNotice != "Tuyển mem chăm chỉ" {
		t.Fatalf("SetRecruitNotice failed")
	}
	if g = m.SetGuildOp(leader.CharUuid, 1, 5); g == nil || !g.AutoJoin || g.SettingsFlag != 5 {
		t.Fatalf("SetGuildOp bitmask failed: %+v", g)
	}
	if g = m.SetGuildOp(leader.CharUuid, 2, 25); g == nil || g.LevelLimit != 25 {
		t.Fatalf("SetGuildOp level limit failed: %+v", g)
	}
	if g = m.SetGuildOp(leader.CharUuid, 3, 7); g == nil || g.LadderLimit != 7 {
		t.Fatalf("SetGuildOp ladder limit failed: %+v", g)
	}

	// Daily gift once per day
	ts := uint32(1700000000)
	if gt, isNew := m.ClaimGuildGift(leader.CharUuid, ts); !isNew || gt != ts {
		t.Fatalf("first ClaimGuildGift should succeed: gt=%d isNew=%v", gt, isNew)
	}
	if _, isNew := m.ClaimGuildGift(leader.CharUuid, ts+60); isNew {
		t.Fatalf("second ClaimGuildGift same day should be rejected")
	}

	// Team donate
	_, team, ok := m.DonateToTeam(leader.CharUuid, 300)
	if !ok || team.Coin != 300 {
		t.Fatalf("DonateToTeam failed: ok=%v coin=%d", ok, team.Coin)
	}
}

func TestGuildUpgradeAndCreateTeamLimits(t *testing.T) {
	m := newTestGuildManager()
	leader := &Character{CharID: 30, CharUuid: "u-30"}
	member := &Character{CharID: 31, CharUuid: "u-31"}
	captain := &Character{CharID: 32, CharUuid: "u-32"}

	g, _ := m.CreateGuild(leader, "LimitGuild", "Team1")
	m.mu.Lock()
	g.Members[member.CharUuid] = &GuildMember{TeamID: g.Teams[0].ID, CharUUID: member.CharUuid, AcctID: member.CharID}
	m.charGuild[member.CharUuid] = g.ID
	g.Members[captain.CharUuid] = &GuildMember{TeamID: g.Teams[0].ID, CharUUID: captain.CharUuid, AcctID: captain.CharID}
	m.charGuild[captain.CharUuid] = g.ID
	m.mu.Unlock()
	m.ChangePost(leader.CharUuid, captain.CharUuid, 5, g.Teams[0].ID)

	// Regular member cannot create team
	if _, _, err := m.CreateTeam(member.CharUuid, "TeamBad"); err == nil {
		t.Fatalf("expected CreateTeam permission error for regular member")
	}

	// Captain creates Team2 spending initial 1000 guild coin
	if _, _, err := m.CreateTeam(captain.CharUuid, "Team2"); err != nil || g.Coin != 0 {
		t.Fatalf("captain CreateTeam failed: err=%v coin=%d", err, g.Coin)
	}

	// Creating Team3 without coin should fail
	if _, _, err := m.CreateTeam(leader.CharUuid, "Team3"); err == nil {
		t.Fatalf("expected insufficient guild coin error")
	}

	// Fund and create Team3 (reaches level 1 maxTeams = 2 + 1 = 3)
	m.Donate(leader.CharUuid, 5000)
	if _, _, err := m.CreateTeam(leader.CharUuid, "Team3"); err != nil || g.Coin != 4000 {
		t.Fatalf("leader CreateTeam failed: err=%v coin=%d", err, g.Coin)
	}

	// Team4 exceeds maxTeams = 3 at level 1
	if _, _, err := m.CreateTeam(leader.CharUuid, "Team4"); err == nil {
		t.Fatalf("expected team limit error at level 1")
	}

	// Upgrade checks: captain rejected, insufficient coin rejected, officer with enough coin succeeds
	if got := m.UpgradeGuild(captain.CharUuid); got != nil {
		t.Fatalf("team captain should not be able to upgrade guild")
	}
	if got := m.UpgradeGuild(leader.CharUuid); got != nil {
		t.Fatalf("expected UpgradeGuild failure when coin %d < 42000", g.Coin)
	}
	m.Donate(leader.CharUuid, 40000) // coin = 44000
	if got := m.UpgradeGuild(leader.CharUuid); got == nil || got.Level != 2 || got.Coin != 2000 {
		t.Fatalf("UpgradeGuild failed: got=%+v", got)
	}

	// At level 2, maxTeams = 4 so Team4 succeeds
	if _, _, err := m.CreateTeam(leader.CharUuid, "Team4"); err != nil {
		t.Fatalf("CreateTeam at level 2 failed: %v", err)
	}

	// Max level 9 cap
	m.mu.Lock()
	g.Level = 9
	g.Coin = 99999999
	m.mu.Unlock()
	if got := m.UpgradeGuild(leader.CharUuid); got != nil {
		t.Fatalf("UpgradeGuild should fail at max level 9")
	}
}

func TestGuildSkillResearchCostAndMaxLevel(t *testing.T) {
	if c := GuildSkillResearchCost(1301, 1); c != 1300 {
		t.Fatalf("expected tier1 lv1 research cost 1300, got %d", c)
	}
	if c := GuildSkillResearchCost(1301, 2); c != 4550 {
		t.Fatalf("expected tier1 lv2 research cost 4550, got %d", c)
	}
	if c := GuildSkillResearchCost(1303, 1); c != 3800 {
		t.Fatalf("expected tier2 lv1 research cost 3800, got %d", c)
	}
	if c := GuildSkillResearchCost(1306, 1); c != 9700 {
		t.Fatalf("expected tier3 lv1 research cost 9700, got %d", c)
	}

	m := newTestGuildManager()
	leader := &Character{CharID: 40, CharUuid: "u-40"}
	g, _ := m.CreateGuild(leader, "ResGuild", "Team1")
	m.mu.Lock()
	g.Coin = 100000000
	m.mu.Unlock()

	for wantLv := uint32(1); wantLv <= 9; wantLv++ {
		_, gotLv, ok := m.ResearchGuildSkill(leader.CharUuid, 1301)
		if !ok || gotLv != wantLv {
			t.Fatalf("research to lv %d failed: ok=%v gotLv=%d", wantLv, ok, gotLv)
		}
	}
	if _, gotLv, ok := m.ResearchGuildSkill(leader.CharUuid, 1301); ok || gotLv != 9 {
		t.Fatalf("expected research capped at 9, got ok=%v lv=%d", ok, gotLv)
	}
}

func TestGuildNoticeAndAnnouncement(t *testing.T) {
	m := newTestGuildManager()
	leader := &Character{CharID: 50, CharUuid: "u-50"}
	vice := &Character{CharID: 51, CharUuid: "u-51"}
	member := &Character{CharID: 52, CharUuid: "u-52"}

	g, _ := m.CreateGuild(leader, "TextGuild", "Team1")
	m.mu.Lock()
	g.Members[vice.CharUuid] = &GuildMember{TeamID: g.Teams[0].ID, CharUUID: vice.CharUuid, AcctID: vice.CharID}
	m.charGuild[vice.CharUuid] = g.ID
	g.Members[member.CharUuid] = &GuildMember{TeamID: g.Teams[0].ID, CharUUID: member.CharUuid, AcctID: member.CharID}
	m.charGuild[member.CharUuid] = g.ID
	m.mu.Unlock()
	m.ChangePost(leader.CharUuid, vice.CharUuid, 9, g.Teams[0].ID)

	if got := m.SetNotice(member.CharUuid, "nope"); got != nil {
		t.Fatalf("non-officer SetNotice should fail")
	}
	if got := m.SetAnnouncement(member.CharUuid, "nope"); got != nil {
		t.Fatalf("non-officer SetAnnouncement should fail")
	}
	tooLong := strings.Repeat("a", 1001)
	if got := m.SetNotice(leader.CharUuid, tooLong); got != nil {
		t.Fatalf("SetNotice over 1000 bytes should fail")
	}
	if got := m.SetAnnouncement(vice.CharUuid, tooLong); got != nil {
		t.Fatalf("SetAnnouncement over 1000 bytes should fail")
	}

	okMax := strings.Repeat("b", 1000)
	if got := m.SetNotice(leader.CharUuid, okMax); got == nil || got.Notice != okMax {
		t.Fatalf("SetNotice 1000 bytes should succeed")
	}
	if got := m.SetAnnouncement(vice.CharUuid, "Channel Msg"); got == nil || got.Channel != "Channel Msg" {
		t.Fatalf("SetAnnouncement should save to Channel")
	}
}

func TestLearnCharSkillState(t *testing.T) {
	m := newTestGuildManager()
	st := m.LearnCharSkill("u-60", 0)
	if len(st.Learned) != 0 {
		t.Fatalf("skillID 0 should not be learned")
	}
	st = m.LearnCharSkill("u-60", 7001)
	if st.Learned[7001] != 1 {
		t.Fatalf("expected learned level 1, got %d", st.Learned[7001])
	}
	if got := m.GetCharSkillState("u-60"); got.Learned[7001] != 1 {
		t.Fatalf("expected persisted in-memory learned level 1, got %d", got.Learned[7001])
	}
}

func TestMoveMemberCooldownAndMeritPenalty(t *testing.T) {
	m := newTestGuildManager()
	leader := &Character{CharID: 70, CharUuid: "u-70"}
	member1 := &Character{CharID: 71, CharUuid: "u-71"}
	member2 := &Character{CharID: 72, CharUuid: "u-72"}

	g, err := m.CreateGuild(leader, "MoveGuild", "Team1")
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	team1ID := g.Teams[0].ID
	_, team2, err := m.CreateTeam(leader.CharUuid, "Team2")
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}

	g.AutoJoin = true
	if _, joined := m.JoinOrApply(member1, g.ID, false); !joined {
		t.Fatalf("expected member1 auto join")
	}
	if _, joined := m.JoinOrApply(member2, g.ID, false); !joined {
		t.Fatalf("expected member2 auto join")
	}

	m.mu.Lock()
	g.Members[member1.CharUuid].TeamID = team1ID
	g.Members[member1.CharUuid].Merit = 1000
	g.Members[member1.CharUuid].AllMerit = 1000
	g.Members[member2.CharUuid].TeamID = team2.ID
	g.Members[member2.CharUuid].Merit = 601
	g.Members[member2.CharUuid].AllMerit = 900
	m.mu.Unlock()

	if _, err := m.MoveMember(leader.CharUuid, member1.CharUuid, 999999, ""); err == nil {
		t.Fatalf("expected error moving to unknown team")
	}
	if _, err := m.MoveMember(leader.CharUuid, member1.CharUuid, team1ID, ""); err == nil {
		t.Fatalf("expected error moving to current team")
	}

	if _, err := m.MoveMember(leader.CharUuid, member1.CharUuid, team2.ID, ""); err != nil {
		t.Fatalf("first MoveMember failed: %v", err)
	}
	mem1 := g.Members[member1.CharUuid]
	if mem1.TeamID != team2.ID || mem1.Merit != 500 || mem1.AllMerit != 1000 || mem1.TransferredAt == 0 {
		t.Fatalf("unexpected member1 state after move: %+v", mem1)
	}

	// Second move within 24h must fail without changing team or merit
	if _, err := m.MoveMember(leader.CharUuid, member1.CharUuid, team1ID, ""); err == nil {
		t.Fatalf("expected 24h cooldown error on second move")
	}
	if mem1.TeamID != team2.ID || mem1.Merit != 500 {
		t.Fatalf("failed cooldown move should not mutate state: %+v", mem1)
	}

	// If member2 transferred recently while member1 is ready, swap must fail atomically
	now := uint32(time.Now().Unix())
	m.mu.Lock()
	mem1.TransferredAt = now - guildDaySeconds - 10
	g.Members[member2.CharUuid].TeamID = team1ID
	g.Members[member2.CharUuid].TransferredAt = now - 60
	m.mu.Unlock()

	if _, err := m.MoveMember(leader.CharUuid, member1.CharUuid, team1ID, member2.CharUuid); err == nil {
		t.Fatalf("expected cooldown error when swap partner transferred recently")
	}
	if mem1.TeamID != team2.ID || g.Members[member2.CharUuid].TeamID != team1ID {
		t.Fatalf("failed swap should not mutate teams")
	}

	// Expire member2 cooldown and swap member1 (Team2) <-> member2 (Team1)
	m.mu.Lock()
	g.Members[member2.CharUuid].TransferredAt = now - guildDaySeconds - 10
	m.mu.Unlock()

	if _, err := m.MoveMember(leader.CharUuid, member1.CharUuid, team1ID, member2.CharUuid); err != nil {
		t.Fatalf("swap MoveMember after cooldown failed: %v", err)
	}
	if mem1.TeamID != team1ID || mem1.Merit != 250 {
		t.Fatalf("unexpected member1 after swap: %+v", mem1)
	}
	mem2 := g.Members[member2.CharUuid]
	if mem2.TeamID != team2.ID || mem2.Merit != 300 || mem2.AllMerit != 900 || mem2.TransferredAt < now {
		t.Fatalf("unexpected member2 after swap: %+v", mem2)
	}
}

func TestGuildInviteAndJoinedDay(t *testing.T) {
	m := newTestGuildManager()
	// Consume on nil map must be safe
	if m.ConsumeInvite("u-81", 1, 1) {
		t.Fatalf("expected ConsumeInvite false when no invites exist")
	}

	leader := &Character{CharID: 80, CharUuid: "u-80"}
	g, err := m.CreateGuild(leader, "InviteGuild", "Team1")
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	teamID := g.Teams[0].ID
	if gotDay := g.Members[leader.CharUuid].JoinedDay; gotDay == 0 || gotDay != dayNumber(g.Members[leader.CharUuid].JoinTime) {
		t.Fatalf("expected JoinedDay populated for guild creator, got %d", gotDay)
	}

	m.CreateInvite("u-81", g.ID, teamID, leader.CharUuid)
	if m.ConsumeInvite("u-81", g.ID, teamID+1) {
		t.Fatalf("expected ConsumeInvite false for mismatched team")
	}
	if !m.ConsumeInvite("u-81", g.ID, teamID) {
		t.Fatalf("expected first ConsumeInvite true")
	}
	if m.ConsumeInvite("u-81", g.ID, teamID) {
		t.Fatalf("expected second ConsumeInvite false (already consumed)")
	}

	invitee := &Character{CharID: 81, CharUuid: "u-81"}
	g2, mem := m.JoinGuildByInvite(invitee, g.ID, teamID)
	if g2 == nil || mem == nil || mem.JoinedDay != dayNumber(mem.JoinTime) {
		t.Fatalf("JoinGuildByInvite unexpected: g=%+v mem=%+v", g2, mem)
	}

	// Disbanding empty guild cleans remaining invites for that guild
	m.CreateInvite("u-82", g.ID, teamID, leader.CharUuid)
	m.LeaveOrKick(invitee.CharUuid)
	m.LeaveOrKick(leader.CharUuid)
	if m.ConsumeInvite("u-82", g.ID, teamID) {
		t.Fatalf("expected disbanded guild invites to be cleared")
	}
}
