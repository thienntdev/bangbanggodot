package handler

import (
	"encoding/binary"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestBuildFullGuildStateFramesIncludes1508And1045(t *testing.T) {
	store := game.NewStore()
	if _, err := store.Register("guildsnap1", "pass"); err != nil {
		t.Fatalf("register1: %v", err)
	}
	if _, err := store.Register("guildsnap2", "pass"); err != nil {
		t.Fatalf("register2: %v", err)
	}
	ch1 := store.GetActiveCharacterByUsername("guildsnap1")
	ch2 := store.GetActiveCharacterByUsername("guildsnap2")
	if ch1 == nil || ch2 == nil {
		t.Fatalf("missing test characters")
	}

	today := uint32(time.Now().Unix()) / 86400
	g := &game.Guild{
		ID:         777,
		Name:       "SnapGuild",
		Level:      1,
		LeaderUUID: ch1.CharUuid,
		Teams: []*game.GuildTeam{
			{ID: 7771, GuildID: 777, Name: "Team1", LeaderUUID: ch1.CharUuid, Level: 1},
		},
		Members: map[string]*game.GuildMember{
			ch1.CharUuid: {
				TeamID:        7771,
				CharUUID:      ch1.CharUuid,
				AcctID:        ch1.CharID,
				JoinTime:      uint32(time.Now().Unix()),
				TransferredAt: 1700001234,
				JoinedDay:     today,
				Merit:         2000,
				AllMerit:      2000,
			},
			ch2.CharUuid: {
				TeamID:    7771,
				CharUUID:  ch2.CharUuid,
				AcctID:    ch2.CharID,
				JoinTime:  1700000000,
				JoinedDay: today - 1,
				Merit:     500,
				AllMerit:  500,
			},
		},
		Applies: map[string]uint32{},
		Skills:  map[uint32]uint32{},
	}

	ws := &WSConn{
		store:     store,
		broadcast: game.NewBroadcaster(),
	}
	frames := ws.buildFullGuildStateFrames(g, ch1.CharUuid)
	if len(frames) == 0 {
		t.Fatalf("expected non-empty snapshot frames")
	}

	msgID := func(frame []byte) int16 {
		return int16(binary.LittleEndian.Uint16(frame[2:4]))
	}

	if got := msgID(frames[0]); got != protocol.MsgNotifyBuddyBrief {
		t.Fatalf("expected first frame to be 1508 (MsgNotifyBuddyBrief), got %d", got)
	}
	r1508 := protocol.NewReader(frames[0][protocol.FrameHeaderSize:])
	buddyCnt, err := r1508.GetU16()
	if err != nil || buddyCnt != 2 {
		t.Fatalf("expected 2 guild buddy briefs in 1508, got %d (err=%v)", buddyCnt, err)
	}

	last := frames[len(frames)-1]
	if got := msgID(last); got != protocol.MsgNotifyLimitList {
		t.Fatalf("expected last frame to be 1045 (MsgNotifyLimitList), got %d", got)
	}
	r1045 := protocol.NewReader(last[protocol.FrameHeaderSize:])
	limitCnt, err := r1045.GetU16()
	if err != nil || limitCnt != 3 {
		t.Fatalf("expected 3 entries in 1045, got %d (err=%v)", limitCnt, err)
	}
	wantLimits := []protocol.LimitEntry{
		{ID: 2, Value: 1},
		{ID: 12, Value: 0},
		{ID: 220, Value: 0},
	}
	for i, want := range wantLimits {
		id, err1 := r1045.GetU32()
		val, err2 := r1045.GetI32()
		if err1 != nil || err2 != nil || id != want.ID || val != want.Value {
			t.Fatalf("limit entry %d mismatch: got (%d,%d, err=%v/%v), want %+v", i, id, val, err1, err2, want)
		}
	}

	// Verify 1831 (MsgNotifyTeamMember) encodes TransferredAt in nTransTime slot
	var found1831 bool
	for _, f := range frames {
		if msgID(f) == protocol.MsgNotifyTeamMember {
			found1831 = true
			r1831 := protocol.NewReader(f[protocol.FrameHeaderSize:])
			_, _ = r1831.GetU32() // 0
			_, _ = r1831.GetU32() // guildID
			_, _ = r1831.GetU32() // teamID
			cnt, err := r1831.GetU16()
			if err != nil || cnt != 2 {
				t.Fatalf("expected 2 members in 1831, got %d (err=%v)", cnt, err)
			}
			gotTrans := make(map[string]uint32)
			for i := uint16(0); i < cnt; i++ {
				_, _ = r1831.GetU32() // teamID
				uuid, _ := r1831.GetUTF8()
				_, _ = r1831.GetU32() // acctID
				_, _ = r1831.GetU32() // joinTime
				transAt, _ := r1831.GetU32()
				_, _ = r1831.GetI32() // merit
				_, _ = r1831.GetI32() // allMerit
				_, _ = r1831.GetU32() // 100
				_, _ = r1831.GetU32() // 300
				gotTrans[uuid] = transAt
			}
			if gotTrans[ch1.CharUuid] != 1700001234 || gotTrans[ch2.CharUuid] != 0 {
				t.Fatalf("expected TransferredAt [1700001234, 0], got %+v", gotTrans)
			}
		}
	}
	if !found1831 {
		t.Fatalf("missing 1831 frame in buildFullGuildStateFrames output")
	}

	// Member ch2 joined on a previous day -> joined_today (2) must be 0
	frames2 := ws.buildFullGuildStateFrames(g, ch2.CharUuid)
	last2 := frames2[len(frames2)-1]
	r1045_2 := protocol.NewReader(last2[protocol.FrameHeaderSize:])
	_, _ = r1045_2.GetU16()
	id0, _ := r1045_2.GetU32()
	val0, _ := r1045_2.GetI32()
	if id0 != 2 || val0 != 0 {
		t.Fatalf("expected joined_today limit 0 for yesterday joiner, got (%d,%d)", id0, val0)
	}
}

func TestGuildMoveCooldownMeritAndInvites(t *testing.T) {
	gm := game.NewGuildManager()
	leader := &game.Character{CharID: 901, CharUuid: "u-901"}
	memChar := &game.Character{CharID: 902, CharUuid: "u-902"}

	g, err := gm.CreateGuild(leader, "HandlerGuild", "TeamA")
	if err != nil {
		t.Fatalf("CreateGuild: %v", err)
	}
	teamAID := g.Teams[0].ID
	_, teamB, err := gm.CreateTeam(leader.CharUuid, "TeamB")
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}

	// Invite lifecycle: only invited guild/team consumes true once
	if gm.ConsumeInvite(memChar.CharUuid, g.ID, teamAID) {
		t.Fatalf("expected ConsumeInvite false before invite")
	}
	gm.CreateInvite(memChar.CharUuid, g.ID, teamAID, leader.CharUuid)
	if !gm.ConsumeInvite(memChar.CharUuid, g.ID, teamAID) {
		t.Fatalf("expected first ConsumeInvite true")
	}
	if gm.ConsumeInvite(memChar.CharUuid, g.ID, teamAID) {
		t.Fatalf("expected second ConsumeInvite false")
	}

	_, mem := gm.JoinGuildByInvite(memChar, g.ID, teamAID)
	if mem == nil || mem.JoinedDay != uint32(time.Now().Unix())/86400 {
		t.Fatalf("JoinGuildByInvite unexpected member state: %+v", mem)
	}
	mem.Merit = 800
	mem.AllMerit = 800

	if _, err := gm.MoveMember(leader.CharUuid, memChar.CharUuid, teamB.ID, ""); err != nil {
		t.Fatalf("first MoveMember failed: %v", err)
	}
	if mem.TeamID != teamB.ID || mem.Merit != 400 || mem.AllMerit != 800 || mem.TransferredAt == 0 {
		t.Fatalf("unexpected member state after move: %+v", mem)
	}
	if _, err := gm.MoveMember(leader.CharUuid, memChar.CharUuid, teamAID, ""); err == nil {
		t.Fatalf("expected 24h cooldown error on immediate repeat move")
	}

	// Simulate >24h elapsed and verify move succeeds and halves merit again
	mem.TransferredAt = uint32(time.Now().Unix()) - 86401
	if _, err := gm.MoveMember(leader.CharUuid, memChar.CharUuid, teamAID, ""); err != nil {
		t.Fatalf("MoveMember after 24h cooldown failed: %v", err)
	}
	if mem.TeamID != teamAID || mem.Merit != 200 {
		t.Fatalf("unexpected member state after second move: %+v", mem)
	}
}
