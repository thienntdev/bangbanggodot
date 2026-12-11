package game

import (
	"fmt"
	"math/rand"
	"sync"
	"time"
)

// ChallengeEnemyCard represents an opponent card for Challenge mode (msg 1838).
type ChallengeEnemyCard struct {
	Oid       uint32
	Uuid      string
	Name      string
	Avatar    uint32
	Item      uint32
	Level     uint32
	UpLevel   uint32
	Grade     uint32
	UpCost    uint32
	GradeCost uint32
	TankLevel uint32
	TankID    uint32
	External  uint32
	SeqWin    uint32
	Win       uint32
	Lose      uint32
	Rank      uint32
	Atk       uint32
}

// ChallengeHistoryRow represents one entry in Challenge battle history (msg 1415).
type ChallengeHistoryRow struct {
	Enemy  string
	Result uint32 // 1=win, 0=lose
	Rank   uint32
	Time   uint32
}

// ChallengePlayerState tracks a player's daily Challenge arena progress.
type ChallengePlayerState struct {
	Count         uint32 // remaining free/bought attempts
	Buy           uint32 // attempts bought today
	BuyLimit      uint32
	SeqWin        uint32
	Win           uint32
	Lose          uint32
	Cool          uint32
	Rank          uint32
	TodaySeq      uint32
	Atk           uint32
	YesterdayHas  bool
	YesterdayRank uint32
	YesterdayWon  bool
	History       []ChallengeHistoryRow
}

// ChallengeResult holds the outcome of a Challenge fight (msg 1414).
type ChallengeResult struct {
	Win    bool
	Silver uint32
	Items  [][2]uint32
}

// ChallengeManager manages the Challenge arena (Msg 356/357/359/574).
type ChallengeManager struct {
	mu      sync.Mutex
	players map[uint32]*ChallengePlayerState
}

var (
	globalChallengeMgr  *ChallengeManager
	globalChallengeOnce sync.Once
)

// GetGlobalChallengeManager returns the singleton ChallengeManager.
func GetGlobalChallengeManager() *ChallengeManager {
	globalChallengeOnce.Do(func() {
		globalChallengeMgr = &ChallengeManager{
			players: make(map[uint32]*ChallengePlayerState),
		}
	})
	return globalChallengeMgr
}

func (cm *ChallengeManager) getOrCreateLocked(store *Store, charID uint32) *ChallengePlayerState {
	if st, ok := cm.players[charID]; ok {
		return st
	}
	ch := store.GetCharacter(charID)
	atk := uint32(1200)
	if ch != nil {
		atk = 1000 + uint32(ch.Level)*120 + uint32(len(ch.Tanks))*80
	}
	rank := uint32(len(cm.players) + 12)
	st := &ChallengePlayerState{
		Count:         5,
		Buy:           0,
		BuyLimit:      5,
		Rank:          rank,
		Atk:           atk,
		YesterdayHas:  true,
		YesterdayRank: rank,
	}
	cm.players[charID] = st
	return st
}

// Open returns the player's current challenge state and 4 opponents around their rank.
func (cm *ChallengeManager) Open(store *Store, charID uint32) (ChallengePlayerState, []ChallengeEnemyCard) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	st := cm.getOrCreateLocked(store, charID)
	enemies := cm.buildEnemiesLocked(store, charID, st)
	cp := *st
	cp.History = append([]ChallengeHistoryRow(nil), st.History...)
	return cp, enemies
}

func (cm *ChallengeManager) buildEnemiesLocked(store *Store, selfID uint32, st *ChallengePlayerState) []ChallengeEnemyCard {
	baseRank := st.Rank
	if baseRank < 5 {
		baseRank = 5
	}
	botNames := []string{"IronWolf", "ShadowTank", "ValkyrieVN", "ThunderAce"}
	botTanks := []uint32{101, 102, 103, 104}
	cards := make([]ChallengeEnemyCard, 0, 4)

	// Prefer real characters from store when available, pad with bots to 4 cards
	for _, ch := range store.ListAllCharacters() {
		if ch == nil || ch.CharID == selfID {
			continue
		}
		idx := uint32(len(cards))
		r := baseRank - (idx + 1)
		if r == 0 {
			r = idx + 1
		}
		var tankID, tankLvl, ext uint32 = 101, 1, 10101
		if len(ch.Tanks) > 0 {
			tankID = ch.Tanks[0].TankID
			tankLvl = uint32(ch.Tanks[0].TankLevel)
			ext = ch.Tanks[0].ExternalID
		}
		cards = append(cards, ChallengeEnemyCard{
			Oid:       ch.CharID,
			Uuid:      ch.CharUuid,
			Name:      ch.Name,
			Avatar:    ch.AvatarID,
			Level:     uint32(ch.Level),
			TankLevel: tankLvl,
			TankID:    tankID,
			External:  ext,
			Rank:      r,
			Atk:       950 + uint32(ch.Level)*110,
		})
		if len(cards) == 4 {
			break
		}
	}

	for len(cards) < 4 {
		idx := len(cards)
		r := baseRank - uint32(idx+1)
		if r == 0 {
			r = uint32(idx + 1)
		}
		atkDelta := int32(st.Atk) - int32((4-idx)*90)
		if atkDelta < 600 {
			atkDelta = 600
		}
		cards = append(cards, ChallengeEnemyCard{
			Oid:       900001 + uint32(idx),
			Uuid:      fmt.Sprintf("challenge-bot-%d", idx+1),
			Name:      botNames[idx],
			Level:     uint32(15 + idx*3),
			TankLevel: 6,
			TankID:    botTanks[idx],
			External:  botTanks[idx]*100 + 1,
			Rank:      r,
			Atk:       uint32(atkDelta),
		})
	}
	return cards
}

// Fight resolves a Challenge battle against targetRank/targetUUID.
func (cm *ChallengeManager) Fight(store *Store, charID uint32, targetRank uint32, targetUUID string) (ChallengePlayerState, ChallengeResult, []ChallengeEnemyCard, string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	st := cm.getOrCreateLocked(store, charID)
	if st.Count == 0 {
		cp := *st
		return cp, ChallengeResult{}, cm.buildEnemiesLocked(store, charID, st), "Đã hết lượt thách đấu hôm nay!"
	}
	st.Count--

	enemies := cm.buildEnemiesLocked(store, charID, st)
	enemyName := targetUUID
	enemyAtk := st.Atk
	for _, e := range enemies {
		if e.Uuid == targetUUID || e.Rank == targetRank {
			enemyName = e.Name
			enemyAtk = e.Atk
			break
		}
	}

	win := st.Atk >= enemyAtk || rand.Intn(100) < 60
	var silver uint32 = 300
	if win {
		silver = 800
		st.Win++
		st.SeqWin++
		st.TodaySeq++
		if targetRank > 0 && targetRank < st.Rank {
			st.Rank = targetRank
		}
	} else {
		st.Lose++
		st.SeqWin = 0
	}

	var resFlag uint32
	if win {
		resFlag = 1
	}
	row := ChallengeHistoryRow{
		Enemy:  enemyName,
		Result: resFlag,
		Rank:   st.Rank,
		Time:   uint32(time.Now().Unix()),
	}
	st.History = append([]ChallengeHistoryRow{row}, st.History...)
	if len(st.History) > 10 {
		st.History = st.History[:10]
	}

	if store != nil {
		store.AddCurrency(charID, 0, 0, int32(silver))
	}

	res := ChallengeResult{
		Win:    win,
		Silver: silver,
	}
	cp := *st
	cp.History = append([]ChallengeHistoryRow(nil), st.History...)
	return cp, res, cm.buildEnemiesLocked(store, charID, st), ""
}

// ClaimAward claims yesterday's challenge rank reward.
func (cm *ChallengeManager) ClaimAward(store *Store, charID uint32) (ChallengePlayerState, string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	st := cm.getOrCreateLocked(store, charID)
	if !st.YesterdayHas || st.YesterdayWon {
		cp := *st
		return cp, "Bạn đã nhận thưởng hạng hôm qua rồi!"
	}
	st.YesterdayWon = true
	st.YesterdayHas = false
	if store != nil {
		store.AddCurrency(charID, 0, 50, 1000)
	}
	cp := *st
	return cp, "Nhận thưởng Thách Đấu thành công (+50 Xu khóa, +1000 Bạc)!"
}

// BuyAttempt buys 1 additional Challenge attempt for 20 Golden/Cash.
func (cm *ChallengeManager) BuyAttempt(store *Store, charID uint32) (ChallengePlayerState, string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	st := cm.getOrCreateLocked(store, charID)
	if st.Buy >= st.BuyLimit {
		cp := *st
		return cp, "Đã đạt giới hạn mua lượt hôm nay!"
	}
	if store != nil {
		if store.DeductCurrency(charID, "golden", 20) != nil && store.DeductCurrency(charID, "cash", 20) != nil {
			cp := *st
			return cp, "Không đủ Xu / Xu khóa (cần 20)!"
		}
	}
	st.Buy++
	st.Count++
	cp := *st
	return cp, "Đã mua +1 lượt thách đấu!"
}
