package protocol

// ============================================================================
// Mysterious Store, Expedition & Master/Apprentice Encoders
// ============================================================================

const (
	MsgRequestMysteriousStore int16 = 256
	MsgBuyMysteriousStore     int16 = 258
	MsgRequestExpStart        int16 = 376
	MsgRequestExpClaim        int16 = 377
	MsgRequestExpCancel       int16 = 378

	MsgRequestMPApply       int16 = 708
	MsgRequestMPApprove     int16 = 709
	MsgRequestMPReject      int16 = 710
	MsgRequestMPDelete      int16 = 712
	MsgRequestMPAward       int16 = 713
	MsgRequestMPApplyList   int16 = 716

	MsgNotifyStoreMerchandise int16 = 1108
	MsgConfirmStorePurchase   int16 = 1109
	MsgNotifyExpeditionInfo   int16 = 1409
	MsgNotifyMPBriefInfo      int16 = 1906
	MsgNotifyMPRemove         int16 = 1911
	MsgNotifyMPApplyList      int16 = 1913
)

type StoreGoodWire struct {
	GoodID      uint32
	ItemID      uint32
	LeftCount   uint16
	Price       uint32
	CoinType    uint8 // 1=Cash, 2=Golden(Xu Khóa), 3=Silver(Bạc)
	OriginPrice uint32
}

func writeStoreGood(w *Writer, g *StoreGoodWire) {
	w.PutU32(g.GoodID)
	w.PutU32(g.ItemID)
	w.PutU16(g.LeftCount)
	w.PutU32(g.Price)
	w.PutU8(g.CoinType)
	w.PutU32(g.OriginPrice)
}

func EncodeNotifyStoreMerchandise(storeType uint16, lastUpdate, refreshCount uint32, goods []StoreGoodWire) []byte {
	w := NewWriter()
	w.PutU16(storeType)
	w.PutU32(lastUpdate)
	w.PutU32(refreshCount)
	w.PutU16(uint16(len(goods)))
	for i := range goods {
		writeStoreGood(w, &goods[i])
	}
	return BuildFrame(MsgNotifyStoreMerchandise, 0, w.Bytes())
}

func EncodeConfirmStorePurchase(storeType, pos uint16, g *StoreGoodWire) []byte {
	w := NewWriter()
	w.PutU16(storeType)
	w.PutU16(pos)
	writeStoreGood(w, g)
	return BuildFrame(MsgConfirmStorePurchase, 0, w.Bytes())
}

func EncodeNotifyExpeditionInfo(times [3]uint32, tanks [9]uint32, live bool, now, owned uint32) []byte {
	w := NewWriter()
	for i := 0; i < 3; i++ {
		w.PutU32(times[i])
	}
	for i := 0; i < 9; i++ {
		w.PutU32(tanks[i])
	}
	if live {
		w.PutU32(1)
	} else {
		w.PutU32(0)
	}
	w.PutU32(now)
	w.PutU32(owned)
	return BuildFrame(MsgNotifyExpeditionInfo, 0, w.Bytes())
}

func EncodeNotifyMPApplyListEmpty() []byte {
	w := NewWriter()
	w.PutU16(0)
	return BuildFrame(MsgNotifyMPApplyList, 0, w.Bytes())
}

func EncodeNotifyMPBriefEmpty() []byte {
	w := NewWriter()
	w.PutU16(0)
	return BuildFrame(MsgNotifyMPBriefInfo, 0, w.Bytes())
}

func EncodeNotifyMPRemove(relType uint32, uuid string) []byte {
	w := NewWriter()
	w.PutU32(relType)
	w.PutUTF8(uuid)
	return BuildFrame(MsgNotifyMPRemove, 0, w.Bytes())
}

const (
	MsgRequestChangeName      int16 = 75
	MsgRequestProtectPwdOp    int16 = 87
	MsgRequestHelperLevelUp   int16 = 156
	MsgRequestHelperStth      int16 = 157
	MsgRequestHelperStar      int16 = 158
	MsgRequestHelperTransfer  int16 = 159
	MsgRequestLuckRoll        int16 = 161
	MsgRequestHelperDismantle int16 = 162
	MsgRequestExpandContainer int16 = 163
	MsgRequestHelperEquip     int16 = 166
	MsgRequestSelectAward     int16 = 170
	MsgRequestHireTank        int16 = 202
	MsgRequestChangeSkin      int16 = 207
	MsgRequestPresentHire     int16 = 209
	MsgRequestUseTankHalo     int16 = 210
	MsgRequestBuySkinChip     int16 = 212
	MsgRequestGetTankSkin     int16 = 213
	MsgRequestPresentGoods    int16 = 252
	MsgRequestChangeHonor     int16 = 429

	MsgNotifySkinChipResult         int16 = 1164
	MsgNotifyGetTankSkinRes         int16 = 1165
	MsgNotifyReceivePresentHireTank int16 = 1158
	MsgNotifyPresentHireTankOK      int16 = 1159
	MsgNotifyUseTankHaloRes         int16 = 1160
)

func EncodeNotifyUseTankHaloResult(success uint8, tankUUID string, haloID uint32) []byte {
	w := NewWriter()
	w.PutU8(success)
	w.PutUTF8(tankUUID)
	w.PutU32(haloID)
	return BuildFrame(MsgNotifyUseTankHaloRes, 0, w.Bytes())
}

func EncodeNotifyBattleBooster(uuid string) []byte {
	w := NewWriter()
	w.PutUTF8(uuid)
	return BuildFrame(MsgNotifyBattleBooster, 0, w.Bytes())
}

func EncodeNotifySkinChipResult(result, skinID, schedule uint32) []byte {
	w := NewWriter()
	w.PutU32(result)
	w.PutU32(skinID)
	w.PutU32(schedule)
	return BuildFrame(MsgNotifySkinChipResult, 0, w.Bytes())
}

func EncodeNotifyGetTankSkinResult(result, skinID uint32) []byte {
	w := NewWriter()
	w.PutU32(result)
	w.PutU32(skinID)
	return BuildFrame(MsgNotifyGetTankSkinRes, 0, w.Bytes())
}

// EncodeNotifyReceivePresentHireTank builds msg 1158.
func EncodeNotifyReceivePresentHireTank(presentName string, tankID, level, hireTime uint32) []byte {
	w := NewWriter()
	w.PutUTF8(presentName)
	w.PutU32(tankID)
	w.PutU32(level)
	w.PutU32(hireTime)
	return BuildFrame(MsgNotifyReceivePresentHireTank, 0, w.Bytes())
}

// EncodeNotifyPresentHireTankOK builds msg 1159.
func EncodeNotifyPresentHireTankOK(tankID, level, hireTime uint32) []byte {
	w := NewWriter()
	w.PutU32(tankID)
	w.PutU32(level)
	w.PutU32(hireTime)
	return BuildFrame(MsgNotifyPresentHireTankOK, 0, w.Bytes())
}
