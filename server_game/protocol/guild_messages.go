package protocol

import "bangbang-server/game"

const (
	MsgRequestCreateTeam          int16 = 68
	MsgRequestCreateGuild         int16 = 69
	MsgRequestGuildGift           int16 = 70
	MsgRequestChangeTeamName      int16 = 76
	MsgRequestChangeGuildName     int16 = 77
	MsgRequestGuildBossOpen       int16 = 323
	MsgRequestGuildBossAttack     int16 = 324
	MsgRequestBonfireOpen         int16 = 354
	MsgRequestBonfireClose        int16 = 355
	MsgRequestLeaveGuild          int16 = 652
	MsgRequestGuildKickout        int16 = 653
	MsgRequestChangePost          int16 = 654
	MsgRequestGuildOp             int16 = 655
	MsgRequestJoinApply           int16 = 656
	MsgRequestApplyList           int16 = 657
	MsgRequestApproveApply        int16 = 658
	MsgRequestRejectApply         int16 = 659
	MsgRequestGuildUpgrade        int16 = 660
	MsgRequestSetNotice           int16 = 662
	MsgRequestTeamMember          int16 = 664
	MsgRequestInGuildUI           int16 = 666
	MsgRequestOutGuildUI          int16 = 667
	MsgRequestResearchGuildSkill  int16 = 672

	MsgNotifyGuildInfo     int16 = 1800
	MsgNotifyLeaveGuild    int16 = 1801
	MsgNotifyTeamKickout   int16 = 1802
	MsgNotifyJoinGuild     int16 = 1805
	MsgNotifyApplyList     int16 = 1816
	MsgNotifyJoinApply     int16 = 1823
	MsgNotifyCreateTeam    int16 = 1826
	MsgNotifyUpdateGuild   int16 = 1828
	MsgNotifyTeamMember    int16 = 1831
	MsgNotifyGuildSkill    int16 = 1832
	MsgNotifyGuildBossInfo int16 = 1833
	MsgNotifyGuildBossAwrd int16 = 1352
	MsgNotifyBonfireInfo   int16 = 4235
	MsgNotifyBonfireDone   int16 = 4238
	MsgNotifyBonfireToss   int16 = 1114
)

func writeGuildInfo(w *Writer, g *game.Guild) {
	w.PutU32(g.ID)
	w.PutUTF8(g.Name)
	w.PutU32(g.Level)
	w.PutUTF8(g.LeaderUUID)
	w.PutUTF8(g.ViceUUID)
	w.PutUTF8(g.Notice)
	w.PutU32(uint32(len(g.Members)))
	w.PutI32(g.Coin)
	w.PutU32(g.CreateTime)
	w.PutI32(0)
	w.PutU32(1)
	w.PutU32(0)
	w.PutUTF8(g.RecruitNotice)
	w.PutU32(uint32(len(g.Members) * 100))
	w.PutU32(uint32(len(g.Members) * 300))
}

func writeTeamInfo(w *Writer, t *game.GuildTeam) {
	w.PutU32(t.ID)
	w.PutU32(t.GuildID)
	w.PutUTF8(t.Name)
	w.PutUTF8(t.LeaderUUID)
	w.PutU32(0)
	w.PutU32(0)
	w.PutU32(t.CreateTime)
	w.PutU32(t.Level)
	w.PutI32(t.Coin)
	w.PutI32(t.Glory)
	w.PutI32(t.Merit)
	w.PutU32(0)
	w.PutI32(0)
}

func writeMemberInfo(w *Writer, m *game.GuildMember) {
	w.PutU32(m.TeamID)
	w.PutUTF8(m.CharUUID)
	w.PutU32(m.AcctID)
	w.PutU32(m.JoinTime)
	w.PutU32(m.TransferredAt)
	w.PutI32(m.Merit)
	w.PutI32(m.AllMerit)
	w.PutU32(100)
	w.PutU32(300)
}

func EncodeNotifyGuildInfo(g *game.Guild, selfTeamID uint32) []byte {
	w := NewWriter()
	writeGuildInfo(w, g)
	w.PutU16(uint16(len(g.Teams)))
	for _, t := range g.Teams {
		writeTeamInfo(w, t)
	}
	w.PutU32(selfTeamID)
	return BuildFrame(MsgNotifyGuildInfo, 0, w.Bytes())
}

func EncodeNotifyUpdateGuild(g *game.Guild) []byte {
	w := NewWriter()
	writeGuildInfo(w, g)
	return BuildFrame(MsgNotifyUpdateGuild, 0, w.Bytes())
}

func EncodeNotifyCreateTeam(t *game.GuildTeam) []byte {
	w := NewWriter()
	writeTeamInfo(w, t)
	return BuildFrame(MsgNotifyCreateTeam, 0, w.Bytes())
}

func EncodeNotifyTeamMember(guildID, teamID uint32, members []*game.GuildMember) []byte {
	w := NewWriter()
	w.PutU32(0)
	w.PutU32(guildID)
	w.PutU32(teamID)
	w.PutU16(uint16(len(members)))
	for _, m := range members {
		writeMemberInfo(w, m)
	}
	return BuildFrame(MsgNotifyTeamMember, 0, w.Bytes())
}

func EncodeNotifyJoinGuild(brief *BuddyBrief, m *game.GuildMember) []byte {
	w := NewWriter()
	writeBuddyBrief(w, brief)
	writeMemberInfo(w, m)
	return BuildFrame(MsgNotifyJoinGuild, 0, w.Bytes())
}

func EncodeNotifyLeaveGuild(charUUID string) []byte {
	w := NewWriter()
	w.PutUTF8(charUUID)
	return BuildFrame(MsgNotifyLeaveGuild, 0, w.Bytes())
}

func EncodeNotifyTeamKickout(targetUUID string) []byte {
	w := NewWriter()
	w.PutUTF8(targetUUID)
	return BuildFrame(MsgNotifyTeamKickout, 0, w.Bytes())
}

func EncodeNotifyApplyList(applies []BuddyBrief) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(applies)))
	for i := range applies {
		writeBuddyBrief(w, &applies[i])
	}
	w.PutU16(0) // m_inviteVec
	return BuildFrame(MsgNotifyApplyList, 0, w.Bytes())
}

func EncodeNotifyGuildSkillInfo(skills map[uint32]uint32) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(skills)))
	for id, lvl := range skills {
		w.PutU32(id)
		w.PutU32(lvl)
	}
	w.PutU32(0)
	return BuildFrame(MsgNotifyGuildSkill, 0, w.Bytes())
}

func EncodeNotifyBonfireInfo(count, add uint32, param int32) []byte {
	w := NewWriter()
	w.PutU32(count)
	w.PutU32(add)
	w.PutI32(param)
	return BuildFrame(MsgNotifyBonfireInfo, 0, w.Bytes())
}

func EncodeNotifyBonfireDone(completed uint32) []byte {
	w := NewWriter()
	w.PutU32(completed)
	return BuildFrame(MsgNotifyBonfireDone, 0, w.Bytes())
}

// EncodeNotifyGuildBossInfo builds message 1833 matching client parse_guild_boss.
func EncodeNotifyGuildBossInfo(live bool, now uint32) []byte {
	return EncodeNotifyGuildBossInfoFor(live, now, "", 0)
}

// EncodeNotifyGuildBossInfoFor builds message 1833 with guild name and member role.
func EncodeNotifyGuildBossInfoFor(live bool, now uint32, guildName string, role uint8) []byte {
	w := NewWriter()
	w.PutU16(0) // flash count
	if live {
		w.PutU32(1)
	} else {
		w.PutU32(0)
	}
	w.PutU32(now)
	w.PutU8(role)
	w.PutU16(0)  // entries used
	w.PutU16(3)  // entries max
	w.PutU32(0)  // cooldown
	w.PutUTF8(guildName)
	w.PutU16(1) // 1 boss
	w.PutU32(1) // boss id
	w.PutU16(1) // tier
	w.PutU32(1) // map
	w.PutUTF8("Boss Quân Đoàn")
	w.PutUTF8("Thử thách Boss Quân Đoàn")
	w.PutU32(1000000) // max_hp
	w.PutU32(1000000) // hp
	w.PutU8(1)        // status
	w.PutU32(now + 3600)
	w.PutU8(0)  // summons
	w.PutU8(1)  // tank_ok
	w.PutU16(0) // need_a[0]
	w.PutU16(0) // need_a[1]
	w.PutU16(0) // need_b[0]
	w.PutU16(0) // need_b[1]
	w.PutU32(100)
	w.PutU32(50)
	w.PutU16(1)
	w.PutUTF8("boss")
	return BuildFrame(MsgNotifyGuildBossInfo, 0, w.Bytes())
}

// EncodeNotifyGuildGiftTime builds message 1032 (NotifyGuildGiftTime).
func EncodeNotifyGuildGiftTime(giftTime uint32) []byte {
	w := NewWriter()
	w.PutU32(giftTime)
	return BuildFrame(1032, 0, w.Bytes())
}

// EncodeNotifyJoinApplyLogin builds message 1824 (NotifyJoinApplyLogin).
func EncodeNotifyJoinApplyLogin(count int32) []byte {
	w := NewWriter()
	w.PutI32(count)
	return BuildFrame(1824, 0, w.Bytes())
}
