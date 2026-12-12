package game

import (
	"encoding/binary"
	"math"
)

// ============================================================================
// PK / PvP Settlement Rules
//
// Derived from Python pk_rules.py
//
// Handles: match initialization, HP tracking, kill/death/assist logic,
// score packets, MVP calculation, settlement wire protocol (S1708)
// ============================================================================

// --- Constants ---

// BaseMaps are maps with structure damage tracking (base/turret HP).
var BaseMaps = map[uint32]bool{12: true, 14: true, 50: true, 169: true, 174: true, 333: true}

const (
	MultiKillWindowMS = 8000 // 8-second window for multi-kill chains
	AssistWindowMS    = 5000 // 5-second window for assists
	ScoreToWin        = 25   // first to 25 kills wins (default)
)

// --- PK Match State ---

// PKState holds all runtime PvP match state.
type PKState struct {
	Begin    int64 // start timestamp ms
	End      int64 // deadline timestamp ms
	Finished bool
	Winner   uint8 // 0=draw, 1=camp1, 2=camp2
	Scores   [3]int32
	Elapsed  int32 // seconds

	// Per-player stats: charID → [21]int32
	// Indices: [0]=deaths, [1]=player_kills, [2]=total_kills, [3]=assists,
	//          [6]=damage_dealt, [7]=structure_damage, [13]=damage_received
	Stats map[uint32][21]int32

	// Runtime kill tracking
	Streaks    map[uint32]int32 // kill streak per player
	MultiKills map[uint32]int32 // current multi-kill count
	LastKillAt map[uint32]int64 // timestamp of last kill per player
	FirstBlood bool

	// Contributors for assists: victimID → map[attackerID]→lastHitTimeMS
	Contributors map[uint32]map[uint32]int64

	// Structure damage tracking (BASE_MAPS only)
	StructureDamage map[uint32]int64 // charID → total structure damage

	// Ranked settlement
	Ranked      bool
	RankResults map[uint32]*RankResult // acctID → result
}

// NewPKState creates a fresh PK state for a match.
func NewPKState(beginMS, durationMS int64, ranked bool) *PKState {
	return &PKState{
		Begin:           beginMS,
		End:             beginMS + durationMS,
		Stats:           make(map[uint32][21]int32),
		Streaks:         make(map[uint32]int32),
		MultiKills:      make(map[uint32]int32),
		LastKillAt:      make(map[uint32]int64),
		Contributors:    make(map[uint32]map[uint32]int64),
		StructureDamage: make(map[uint32]int64),
		Ranked:          ranked,
	}
}

// AddPlayer registers a player in the PK state.
func (pk *PKState) AddPlayer(charID uint32) {
	if _, ok := pk.Stats[charID]; !ok {
		pk.Stats[charID] = [21]int32{}
	}
}

// --- HP Tracking ---

// RecordDamage records HP damage for stat tracking and assists.
func (pk *PKState) RecordDamage(attackerID, victimID uint32, damage int32, attackerCamp, victimCamp uint8, nowMS int64) {
	if pk.Finished || damage <= 0 {
		return
	}

	// Track damage received for victim
	stats := pk.Stats[victimID]
	stats[13] += damage
	pk.Stats[victimID] = stats

	// Track damage dealt for attacker (only if opposing camp)
	if attackerCamp != victimCamp && attackerCamp != 0 {
		aStats := pk.Stats[attackerID]
		aStats[6] += damage
		pk.Stats[attackerID] = aStats
	}

	// Track contributors for assists
	if _, ok := pk.Contributors[victimID]; !ok {
		pk.Contributors[victimID] = make(map[uint32]int64)
	}
	pk.Contributors[victimID][attackerID] = nowMS
}

// RecordStructureDamage records damage to base/turret objects.
func (pk *PKState) RecordStructureDamage(attackerID uint32, damage int64) {
	if pk.Finished || damage <= 0 {
		return
	}
	pk.StructureDamage[attackerID] += damage

	// Update stat[7]
	stats := pk.Stats[attackerID]
	stats[7] = int32(pk.StructureDamage[attackerID])
	pk.Stats[attackerID] = stats
}

// --- Kill Processing ---

// ProcessKill handles a player death event and returns kill notification data.
func (pk *PKState) ProcessKill(
	killerID, victimID uint32,
	killerCamp, victimCamp uint8,
	victimIsNPC bool,
	nowMS int64,
	mapID uint32,
) (streak, multi int32, firstBlood bool, assistIDs []uint32) {

	if pk.Finished {
		return
	}

	// Victim death stat
	stats := pk.Stats[victimID]
	stats[0]++ // deaths
	pk.Stats[victimID] = stats

	// Score update (not for special maps with separate scoring)
	oppCamp := uint8(3) - victimCamp
	if !isSpecialScoreMap(mapID) {
		pk.Scores[oppCamp]++
	}

	// Killer stats
	kStats := pk.Stats[killerID]
	if !victimIsNPC {
		kStats[1]++ // player kills
	}
	kStats[2]++ // total kills
	pk.Stats[killerID] = kStats

	// Kill streak
	pk.Streaks[victimID] = 0 // reset victim streak
	pk.Streaks[killerID]++
	streak = pk.Streaks[killerID]

	// Multi-kill
	if lastKill, ok := pk.LastKillAt[killerID]; ok && nowMS-lastKill <= MultiKillWindowMS {
		pk.MultiKills[killerID]++
	} else {
		pk.MultiKills[killerID] = 1
	}
	pk.LastKillAt[killerID] = nowMS
	multi = pk.MultiKills[killerID]

	// First blood
	if !pk.FirstBlood {
		pk.FirstBlood = true
		firstBlood = true
	}

	// Assists (non-NPC victims only)
	if !victimIsNPC {
		if contribs, ok := pk.Contributors[victimID]; ok {
			for assistID, hitTime := range contribs {
				if assistID == killerID {
					continue
				}
				if nowMS-hitTime > AssistWindowMS {
					continue
				}
				// Must be on killer's camp
				// (caller should filter by camp, we just collect IDs here)
				assistIDs = append(assistIDs, assistID)
				aStats := pk.Stats[assistID]
				aStats[3]++
				pk.Stats[assistID] = aStats
			}
		}
		// Clear contributors after death
		delete(pk.Contributors, victimID)
	}

	return
}

// isSpecialScoreMap returns true for maps that use separate score mechanisms.
func isSpecialScoreMap(mapID uint32) bool {
	// Death mode, escort, world boss etc have their own scoring
	return mapID == 30 || mapID == 40 || mapID == 70 || mapID == 40002
}

// --- Match Finish ---

// FinishMatch determines the winner and finalizes the match.
func (pk *PKState) FinishMatch(nowMS int64, mapID uint32, escortProgress float64, baseHP [3]float64) {
	if pk.Finished {
		return
	}
	pk.Finished = true

	elapsed := (nowMS - pk.Begin) / 1000
	if elapsed < 0 {
		elapsed = 0
	}
	pk.Elapsed = int32(elapsed)

	// Winner determination by map type
	switch {
	case mapID == 70: // Escort
		if escortProgress >= 100 {
			pk.Winner = 1
		} else {
			pk.Winner = 2
		}
	case BaseMaps[mapID]: // Base mode
		ratio1 := baseHP[1]
		ratio2 := baseHP[2]
		if ratio1 > ratio2 {
			pk.Winner = 1
		} else if ratio2 > ratio1 {
			pk.Winner = 2
		}
		// else draw (Winner stays 0)
	default: // Score-based
		if pk.Scores[1] > pk.Scores[2] {
			pk.Winner = 1
		} else if pk.Scores[2] > pk.Scores[1] {
			pk.Winner = 2
		}
	}
}

// --- MVP Calculation ---

// MVPResult holds the MVP/best-of awards for settlement.
type MVPResult struct {
	MVPID       uint32
	BestKiller  uint32
	BestAssist  uint32
	DestroyerID uint32
}

// ComputeMVP calculates MVP and best-of awards.
// Python: MVP = from winning team, max by (Fraction(kills+assists, max(1,deaths)), damage, -id)
func (pk *PKState) ComputeMVP(
	camps map[uint32]uint8, // charID → camp
	acctIDs map[uint32]uint32, // charID → accountID
) MVPResult {
	result := MVPResult{}

	// Best killer (highest stats[1])
	var bestKillVal int32
	for id, stats := range pk.Stats {
		if stats[1] > bestKillVal || (stats[1] == bestKillVal && stats[6] > pk.Stats[result.BestKiller][6]) {
			bestKillVal = stats[1]
			result.BestKiller = acctIDs[id]
		}
	}

	// Best assist (highest stats[3])
	var bestAssistVal int32
	for id, stats := range pk.Stats {
		if stats[3] > bestAssistVal || (stats[3] == bestAssistVal && stats[6] > pk.Stats[result.BestAssist][6]) {
			bestAssistVal = stats[3]
			result.BestAssist = acctIDs[id]
		}
	}

	// Destroyer (highest structure damage, BASE_MAPS only)
	var bestStructVal int64
	for id, dmg := range pk.StructureDamage {
		if dmg > bestStructVal {
			bestStructVal = dmg
			result.DestroyerID = acctIDs[id]
		}
	}

	// MVP from winning team
	if pk.Winner != 0 {
		var bestMVPScore float64 = -1
		for id, stats := range pk.Stats {
			camp := camps[id]
			if camp != pk.Winner {
				continue
			}
			deaths := stats[0]
			if deaths < 1 {
				deaths = 1
			}
			score := float64(stats[1]+stats[3]) / float64(deaths)
			if score > bestMVPScore || (score == bestMVPScore && stats[6] > pk.Stats[result.MVPID][6]) {
				bestMVPScore = score
				result.MVPID = acctIDs[id]
			}
		}
	}

	return result
}

// --- Settlement Packet (S1708) ---

// EncodeSettlement builds the S1708 settlement packet body.
// This is the main post-match result packet sent to all players.
func EncodeSettlement(
	sceneID, mapID uint32,
	pk *PKState,
	players []SettlementPlayer,
	matchUUID string,
) []byte {
	// Game type: 9 if ranked, 2 otherwise
	gameType := uint8(2)
	if pk.Ranked {
		gameType = 9
	}
	resultCode := uint8(1)
	if pk.Winner == 0 {
		resultCode = 4 // draw
	}

	rowCount := uint16(len(players))

	// Header: '<IIIBBBhhH' = 4+4+4+1+1+1+2+2+2 = 21 bytes
	header := make([]byte, 21)
	binary.LittleEndian.PutUint32(header[0:4], sceneID)
	binary.LittleEndian.PutUint32(header[4:8], mapID)
	binary.LittleEndian.PutUint32(header[8:12], uint32(pk.Elapsed))
	header[12] = gameType
	header[13] = pk.Winner
	header[14] = resultCode
	binary.LittleEndian.PutUint16(header[15:17], uint16(int16(pk.Scores[1])))
	binary.LittleEndian.PutUint16(header[17:19], uint16(int16(pk.Scores[2])))
	binary.LittleEndian.PutUint16(header[19:21], rowCount)

	// Per-player rows
	// '<IIH21i4hi7B4H5B' = 4+4+2+84+8+4+7+8+5 = 126 bytes per row
	rows := make([]byte, 0, len(players)*126)
	for _, p := range players {
		row := make([]byte, 126)
		binary.LittleEndian.PutUint32(row[0:4], p.AccountID)
		binary.LittleEndian.PutUint32(row[4:8], p.TankID)
		binary.LittleEndian.PutUint16(row[8:10], 21) // stat count

		// 21 stats as int32
		stats := pk.Stats[p.CharID]
		for i := 0; i < 21; i++ {
			binary.LittleEndian.PutUint32(row[10+i*4:14+i*4], uint32(stats[i]))
		}

		offset := 10 + 21*4 // 94

		// 4 shorts: 0, old_rank, new_rank, 0
		binary.LittleEndian.PutUint16(row[offset:offset+2], 0)
		oldRank := int16(0)
		newRank := int16(0)
		if p.RankResult != nil {
			oldRank = int16(p.RankResult.OldRating)
			newRank = int16(p.RankResult.NewRating)
		}
		binary.LittleEndian.PutUint16(row[offset+2:offset+4], uint16(oldRank))
		binary.LittleEndian.PutUint16(row[offset+4:offset+6], uint16(newRank))
		binary.LittleEndian.PutUint16(row[offset+6:offset+8], 0)
		offset += 8

		// i (int32): 0
		binary.LittleEndian.PutUint32(row[offset:offset+4], 0)
		offset += 4

		// 7 bytes: 0, is_winner, is_bot, section, tank_level, team_size, camp
		isWinner := uint8(0)
		if pk.Winner == p.Camp {
			isWinner = 1
		}
		isBot := uint8(0)
		if p.IsBot {
			isBot = 1
		}
		sectionID := uint8(0)
		if p.RankResult != nil {
			sectionID = uint8(p.RankResult.SectionID)
		}
		row[offset] = 0
		row[offset+1] = isWinner
		row[offset+2] = isBot
		row[offset+3] = sectionID
		row[offset+4] = p.TankLevel
		row[offset+5] = p.TeamSize
		row[offset+6] = p.Camp
		offset += 7

		// 4 uint16 padding + 5 uint8 padding
		for i := 0; i < 8+5; i++ {
			row[offset+i] = 0
		}

		rows = append(rows, row...)
	}

	// Tail: '<HffB7IH' + uuid bytes
	// H=0, f=1.0, f=1.0, B=0, 7*I, H=len(uuid)
	mvp := pk.ComputeMVP(
		buildCampMap(players),
		buildAcctMap(players),
	)

	tail := make([]byte, 2+4+4+1+7*4+2)
	binary.LittleEndian.PutUint16(tail[0:2], 0)
	binary.LittleEndian.PutUint32(tail[2:6], math.Float32bits(1.0))
	binary.LittleEndian.PutUint32(tail[6:10], math.Float32bits(1.0))
	tail[10] = 0
	binary.LittleEndian.PutUint32(tail[11:15], 0)
	binary.LittleEndian.PutUint32(tail[15:19], mvp.BestKiller)
	binary.LittleEndian.PutUint32(tail[19:23], mvp.BestAssist)
	binary.LittleEndian.PutUint32(tail[23:27], mvp.MVPID)
	binary.LittleEndian.PutUint32(tail[27:31], mvp.DestroyerID)
	binary.LittleEndian.PutUint32(tail[31:35], mvp.MVPID)
	binary.LittleEndian.PutUint32(tail[35:39], 0)

	uidBytes := []byte(matchUUID)
	binary.LittleEndian.PutUint16(tail[39:41], uint16(len(uidBytes)))

	// Assemble
	result := make([]byte, 0, len(header)+len(rows)+len(tail)+len(uidBytes))
	result = append(result, header...)
	result = append(result, rows...)
	result = append(result, tail...)
	result = append(result, uidBytes...)

	return result
}

// SettlementPlayer holds the data needed to build one row of S1708.
type SettlementPlayer struct {
	CharID     uint32
	AccountID  uint32
	TankID     uint32
	TankLevel  uint8
	Camp       uint8
	TeamSize   uint8
	IsBot      bool
	RankResult *RankResult
}

// buildCampMap creates charID→camp map from settlement players.
func buildCampMap(players []SettlementPlayer) map[uint32]uint8 {
	m := make(map[uint32]uint8, len(players))
	for _, p := range players {
		m[p.CharID] = p.Camp
	}
	return m
}

// buildAcctMap creates charID→accountID map from settlement players.
func buildAcctMap(players []SettlementPlayer) map[uint32]uint32 {
	m := make(map[uint32]uint32, len(players))
	for _, p := range players {
		m[p.CharID] = p.AccountID
	}
	return m
}

// --- Score Packet Helpers ---

// EncodeScoreUpdate builds the score update body for maps.
// Python: struct.pack('<II', score1, score2)
func EncodeScoreUpdate(score1, score2 int32) []byte {
	buf := make([]byte, 8)
	binary.LittleEndian.PutUint32(buf[0:4], uint32(score1))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(score2))
	return buf
}

// ScoreUpdateMsgID returns the correct message ID for score updates on a map.
func ScoreUpdateMsgID(mapID uint32) int16 {
	switch {
	case mapID == 7 || mapID == 9 || mapID == 10 || mapID == 37 || mapID == 170:
		return 1731
	case mapID == 30 || mapID == 40:
		return 1733
	default:
		return 1710
	}
}
