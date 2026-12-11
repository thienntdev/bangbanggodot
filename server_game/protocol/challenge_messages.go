package protocol

import "bangbang-server/game"

const (
	MsgRequestChallengeOpen  int16 = 356
	MsgRequestChallengeAward int16 = 357
	MsgRequestChallengeFight int16 = 359
	MsgRequestChallengeBuy   int16 = 574

	MsgNotifyChallengeInfo      int16 = 1413
	MsgNotifyChallengeResult    int16 = 1414
	MsgNotifyChallengeHistory   int16 = 1415
	MsgNotifyChallengeYesterday int16 = 1416
	MsgNotifyChallengeNowAward  int16 = 1417
	MsgNotifyChallengeEnemies   int16 = 1838
)

// EncodeChallengeInfo builds msg 1413 (10 x u32 = 40 bytes).
func EncodeChallengeInfo(st game.ChallengePlayerState) []byte {
	w := NewWriter()
	w.PutU32(st.Count)
	w.PutU32(st.Buy)
	w.PutU32(st.BuyLimit)
	w.PutU32(st.SeqWin)
	w.PutU32(st.Win)
	w.PutU32(st.Lose)
	w.PutU32(st.Cool)
	w.PutU32(st.Rank)
	w.PutU32(st.TodaySeq)
	w.PutU32(st.Atk)
	return BuildFrame(MsgNotifyChallengeInfo, 0, w.Bytes())
}

// EncodeChallengeResult builds msg 1414.
func EncodeChallengeResult(res game.ChallengeResult) []byte {
	w := NewWriter()
	if res.Win {
		w.PutU8(1)
	} else {
		w.PutU8(0)
	}
	w.PutU32(res.Silver)
	w.PutU16(uint16(len(res.Items)))
	for _, it := range res.Items {
		w.PutU32(it[0])
		w.PutU32(it[1])
	}
	return BuildFrame(MsgNotifyChallengeResult, 0, w.Bytes())
}

// EncodeChallengeHistory builds msg 1415.
func EncodeChallengeHistory(rows []game.ChallengeHistoryRow) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(rows)))
	for _, row := range rows {
		w.PutUTF8(row.Enemy)
		w.PutU32(row.Result)
		w.PutU32(row.Rank)
		w.PutU32(row.Time)
	}
	return BuildFrame(MsgNotifyChallengeHistory, 0, w.Bytes())
}

// EncodeChallengeYesterday builds msg 1416 (has u8, rank u32, 7 x u32 award).
func EncodeChallengeYesterday(has bool, rank uint32) []byte {
	w := NewWriter()
	if has {
		w.PutU8(1)
	} else {
		w.PutU8(0)
	}
	w.PutU32(rank)
	for i := 0; i < 7; i++ {
		if i == 0 {
			w.PutU32(1000)
		} else if i == 1 {
			w.PutU32(50)
		} else {
			w.PutU32(0)
		}
	}
	return BuildFrame(MsgNotifyChallengeYesterday, 0, w.Bytes())
}

// EncodeChallengeNowAward builds msg 1417 (7 x u32).
func EncodeChallengeNowAward() []byte {
	w := NewWriter()
	for i := 0; i < 7; i++ {
		if i == 0 {
			w.PutU32(1000)
		} else if i == 1 {
			w.PutU32(50)
		} else {
			w.PutU32(0)
		}
	}
	return BuildFrame(MsgNotifyChallengeNowAward, 0, w.Bytes())
}

// EncodeChallengeEnemies builds msg 1838.
func EncodeChallengeEnemies(cards []game.ChallengeEnemyCard) []byte {
	w := NewWriter()
	w.PutU16(uint16(len(cards)))
	for _, c := range cards {
		w.PutU32(c.Oid)
		w.PutUTF8(c.Uuid)
		w.PutUTF8(c.Name)
		w.PutU32(c.Avatar)
		w.PutU32(c.Item)
		w.PutU32(c.Level)
		w.PutU32(c.UpLevel)
		w.PutU32(c.Grade)
		w.PutU32(c.UpCost)
		w.PutU32(c.GradeCost)
		w.PutU32(c.TankLevel)
		w.PutU32(c.TankID)
		w.PutU32(c.External)
		w.PutU32(c.SeqWin)
		w.PutU32(c.Win)
		w.PutU32(c.Lose)
		w.PutU32(c.Rank)
		w.PutU32(c.Atk)
	}
	return BuildFrame(MsgNotifyChallengeEnemies, 0, w.Bytes())
}
