package protocol

import "time"

// ============================================================================
// Chat & Social Protocol Encoders / Decoders
// ============================================================================

const (
	MsgChatErrorInfo         int16 = 3500
	MsgRequestAddRelation    int16 = 701
	MsgRequestDeleteRelation int16 = 702
	MsgRequestQuickFriends   int16 = 707
	MsgRequestAddFriend      int16 = 750
	MsgApproveFriendApply    int16 = 751
	MsgApproveAllFriendApply int16 = 752
	MsgIgnoreFriendApply     int16 = 753
	MsgIgnoreAllFriendApply  int16 = 754
	MsgRequestRefreshFriend  int16 = 756

	MsgNotifyBuddyBrief       int16 = 1508
	MsgNotifyRelationInit     int16 = 1900
	MsgNotifyDeleteRelation   int16 = 1902
	MsgNotifyAddRelationInfo  int16 = 1903
	MsgNotifyAddFriend        int16 = 10001
	MsgNotifyApplyFriendRes   int16 = 10004
	MsgNotifyInitFriendData   int16 = 10005
	MsgNotifyRefreshFriend    int16 = 10006
)

type ChatContents struct {
	Channel        int32
	SenderVipLvl   uint8
	SenderGmLv     uint8
	ReceiverVipLvl uint8
	SenderOid      uint32
	SenderUuid     string
	Sender         string
	SenderGid      uint32
	ReceiverOid    uint32
	ReceiverUuid   string
	Receiver       string
	Content        string
	ParamVec       string
}

type ChatMsg struct {
	Contents       ChatContents
	RecvClientTime uint64
	RecvChatTime   uint64
}

func DecodeChatMessage(body []byte) (*ChatMsg, error) {
	r := NewReader(body)
	var err error
	m := &ChatMsg{}
	if m.Contents.Channel, err = r.GetI32(); err != nil {
		return nil, err
	}
	if m.Contents.SenderVipLvl, err = r.GetU8(); err != nil {
		return nil, err
	}
	if m.Contents.SenderGmLv, err = r.GetU8(); err != nil {
		return nil, err
	}
	if m.Contents.ReceiverVipLvl, err = r.GetU8(); err != nil {
		return nil, err
	}
	if m.Contents.SenderOid, err = r.GetU32(); err != nil {
		return nil, err
	}
	if m.Contents.SenderUuid, err = r.GetUTF8(); err != nil {
		return nil, err
	}
	if m.Contents.Sender, err = r.GetUTF8(); err != nil {
		return nil, err
	}
	if m.Contents.SenderGid, err = r.GetU32(); err != nil {
		return nil, err
	}
	if m.Contents.ReceiverOid, err = r.GetU32(); err != nil {
		return nil, err
	}
	if m.Contents.ReceiverUuid, err = r.GetUTF8(); err != nil {
		return nil, err
	}
	if m.Contents.Receiver, err = r.GetUTF8(); err != nil {
		return nil, err
	}
	if m.Contents.Content, err = r.GetUTF8(); err != nil {
		return nil, err
	}
	if m.Contents.ParamVec, err = r.GetUTF8(); err != nil {
		return nil, err
	}
	lo, _ := r.GetU32()
	hi, _ := r.GetU32()
	m.RecvClientTime = uint64(lo) | (uint64(hi) << 32)
	lo2, _ := r.GetU32()
	hi2, _ := r.GetU32()
	m.RecvChatTime = uint64(lo2) | (uint64(hi2) << 32)
	return m, nil
}

func EncodeChatMessage(m *ChatMsg) []byte {
	w := NewWriter()
	w.PutI32(m.Contents.Channel)
	w.PutU8(m.Contents.SenderVipLvl)
	w.PutU8(m.Contents.SenderGmLv)
	w.PutU8(m.Contents.ReceiverVipLvl)
	w.PutU32(m.Contents.SenderOid)
	w.PutUTF8(m.Contents.SenderUuid)
	w.PutUTF8(m.Contents.Sender)
	w.PutU32(m.Contents.SenderGid)
	w.PutU32(m.Contents.ReceiverOid)
	w.PutUTF8(m.Contents.ReceiverUuid)
	w.PutUTF8(m.Contents.Receiver)
	w.PutUTF8(m.Contents.Content)
	w.PutUTF8(m.Contents.ParamVec)
	w.PutU64Words(uint32(m.RecvClientTime&0xffffffff), uint32(m.RecvClientTime>>32))
	now := uint64(time.Now().UnixMilli())
	w.PutU64Words(uint32(now&0xffffffff), uint32(now>>32))
	return BuildFrame(MsgChatMessage, 0, w.Bytes())
}

func EncodeChatErrorInfo(errNo int32, desc string) []byte {
	w := NewWriter()
	w.PutI32(errNo)
	w.PutUTF8(desc)
	return BuildFrame(MsgChatErrorInfo, 0, w.Bytes())
}

type BuddyBrief struct {
	AccountID    uint32
	CharUUID     string
	Name         string
	UsedName     string
	Level        uint8
	Sex          uint8
	Online       uint8
	State        uint8
	RoomType     uint8
	VipLevel     uint8
	GmLevel      uint8
	EloSectionID uint8
	Elo          int16
	SessionTime  uint32
	LastLogin    uint32
	AvatarID     uint32
	DecorateID   uint32
	HonorID      uint32
	BoosterAtk   uint32
}

func writeBuddyBrief(w *Writer, b *BuddyBrief) {
	w.PutU32(b.AccountID)
	w.PutUTF8(b.CharUUID)
	w.PutUTF8(b.Name)
	w.PutUTF8(b.UsedName)
	w.PutU8(b.Level)
	w.PutU8(b.Sex)
	w.PutU8(b.Online)
	w.PutU8(b.State)
	w.PutU8(b.RoomType)
	w.PutU8(b.VipLevel)
	w.PutU8(b.GmLevel)
	w.PutU8(b.EloSectionID)
	w.PutI16(b.Elo)
	w.PutU32(b.SessionTime)
	w.PutU32(b.LastLogin)
	w.PutU32(b.AvatarID)
	w.PutU32(b.DecorateID)
	w.PutU32(b.HonorID)
	w.PutU32(b.BoosterAtk)
}

type FriendApplyWire struct {
	CharUUID     string
	Name         string
	AvatarID     uint32
	Level        uint8
	VipLevel     uint8
	Sex          uint8
	EloSectionID uint8
	ApplyOrigin  uint8
}

func EncodeNotifyFriendApplyListFull(applies []FriendApplyWire) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(applies)))
	for _, a := range applies {
		w.PutUTF8(a.CharUUID)
		w.PutUTF8(a.Name)
		w.PutU32(a.AvatarID)
		w.PutU8(a.Level)
		w.PutU8(a.VipLevel)
		w.PutU8(a.Sex)
		w.PutU8(a.EloSectionID)
		w.PutU8(a.ApplyOrigin)
	}
	return BuildFrame(MsgNotifyFriendApplyList, 0, w.Bytes())
}

func EncodeNotifyApplyFriendResult(result uint8) []byte {
	w := NewWriter()
	w.PutU8(result)
	return BuildFrame(MsgNotifyApplyFriendRes, 0, w.Bytes())
}

func encodeBuddyBriefList(msgID int16, list []BuddyBrief) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(list)))
	for i := range list {
		writeBuddyBrief(w, &list[i])
	}
	return BuildFrame(msgID, 0, w.Bytes())
}

// EncodeNotifyBuddyBrief builds message 1508 (guild member buddy briefs).
func EncodeNotifyBuddyBrief(members []BuddyBrief) []byte {
	return encodeBuddyBriefList(MsgNotifyBuddyBrief, members)
}

func EncodeNotifyAddFriend(friends []BuddyBrief) []byte {
	return encodeBuddyBriefList(MsgNotifyAddFriend, friends)
}

func EncodeNotifyInitFriendData(friends []BuddyBrief) []byte {
	return encodeBuddyBriefList(MsgNotifyInitFriendData, friends)
}

func EncodeNotifyRefreshFriendData(friends []BuddyBrief) []byte {
	return encodeBuddyBriefList(MsgNotifyRefreshFriend, friends)
}

func EncodeNotifyRelationInit(friendUUIDs, blackUUIDs []string) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(friendUUIDs)))
	for _, u := range friendUUIDs {
		w.PutUTF8(u)
		w.PutU32(1)
	}
	w.PutU16(uint16(len(blackUUIDs)))
	for _, u := range blackUUIDs {
		w.PutUTF8(u)
	}
	return BuildFrame(MsgNotifyRelationInit, 0, w.Bytes())
}

func EncodeNotifyDeleteRelation(charUUID string, relType int32) []byte {
	w := NewWriter()
	w.PutUTF8(charUUID)
	w.PutI32(relType)
	return BuildFrame(MsgNotifyDeleteRelation, 0, w.Bytes())
}

func EncodeNotifyAddRelationInfo(relType int32, brief *BuddyBrief) []byte {
	w := NewWriter()
	w.PutI32(relType)
	writeBuddyBrief(w, brief)
	return BuildFrame(MsgNotifyAddRelationInfo, 0, w.Bytes())
}
