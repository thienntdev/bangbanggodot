package protocol

import "bangbang-server/game"

const (
	MsgNotifyReceiveMPApply      int16 = 1905
	MsgNotifyMPRelationCreated   int16 = 1907
	MsgNotifyUpdateMPInfo        int16 = 1908
	MsgNotifyMPQuestList         int16 = 1909
	MsgNotifyMPQuestInfo         int16 = 1910
)

type MasterPrenticeBriefWire struct {
	Identity uint32
	Brief    BuddyBrief
	Amity    uint32
	Charge   uint32
}

func writeMPBrief(w *Writer, b *MasterPrenticeBriefWire) {
	w.PutU32(b.Identity)
	writeBuddyBrief(w, &b.Brief)
	w.PutU32(b.Amity)
	w.PutU32(b.Charge)
}

// EncodeNotifyMasterPrenticeInfo encodes S->C 1906.
func EncodeNotifyMasterPrenticeInfo(list []MasterPrenticeBriefWire) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(list)))
	for i := range list {
		writeMPBrief(w, &list[i])
	}
	return BuildFrame(MsgNotifyMPBriefInfo, 0, w.Bytes())
}

// EncodeNotifyMPRelationCreated encodes S->C 1907.
func EncodeNotifyMPRelationCreated(b *MasterPrenticeBriefWire) []byte {
	w := NewWriter()
	writeMPBrief(w, b)
	return BuildFrame(MsgNotifyMPRelationCreated, 0, w.Bytes())
}

// EncodeNotifyReceiveMPApply encodes S->C 1905.
func EncodeNotifyReceiveMPApply(b *BuddyBrief, applyType uint32) []byte {
	w := NewWriter()
	writeBuddyBrief(w, b)
	w.PutU32(applyType)
	return BuildFrame(MsgNotifyReceiveMPApply, 0, w.Bytes())
}

// EncodeNotifyMPApplyList encodes S->C 1913.
func EncodeNotifyMPApplyList(applies []BuddyBrief) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(applies)))
	for i := range applies {
		writeBuddyBrief(w, &applies[i])
	}
	return BuildFrame(MsgNotifyMPApplyList, 0, w.Bytes())
}

// EncodeNotifyMPQuestList encodes S->C 1909.
func EncodeNotifyMPQuestList(targetUUID string, quests []game.MPQuestItem) []byte {
	w := NewWriter()
	w.PutUTF8(targetUUID)
	w.PutU16(uint16(len(quests)))
	for _, q := range quests {
		w.PutU32(q.QuestID)
		w.PutI32(q.State)
		w.PutU32(q.CheckCount)
	}
	return BuildFrame(MsgNotifyMPQuestList, 0, w.Bytes())
}

// EncodeNotifyMPQuestInfo encodes S->C 1910.
func EncodeNotifyMPQuestInfo(targetUUID string, q game.MPQuestItem) []byte {
	w := NewWriter()
	w.PutUTF8(targetUUID)
	w.PutU32(q.QuestID)
	w.PutI32(q.State)
	w.PutU32(q.CheckCount)
	return BuildFrame(MsgNotifyMPQuestInfo, 0, w.Bytes())
}

// AcemInfoWire represents one achievement entry for S->C 1256 (NotifyAcemList).
type AcemInfoWire struct {
	ID         uint32
	OpenTime   uint32
	State      uint32
	CheckCount uint32
}

// EncodeNotifyAcemList encodes S->C 1256 (QuestMessage.NotifyAcemList).
func EncodeNotifyAcemList(items []AcemInfoWire) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(items)))
	for _, it := range items {
		w.PutU32(it.ID)
		w.PutU32(it.OpenTime)
		w.PutU32(it.State)
		w.PutU32(it.CheckCount)
	}
	return BuildFrame(MsgNotifyAcemList, 0, w.Bytes())
}
