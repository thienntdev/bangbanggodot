package game

import (
	"encoding/binary"
	"time"
)

// ============================================================================
// Ranked Match System
//
// Derived from Python ranked_matches.py
//
// Simple rating: win +150, loss -15, draw +0
// Floor 1000, ceiling 32767
// 14-day seasons, 17 rank sections from Bronze I to Commander
// ============================================================================

// --- Constants ---

const (
	SeasonDurationSec  = 14 * 86400         // 14 days
	SeasonAnchorUnix   = 1730044800         // 2026-10-28 00:00:00 UTC+7
	InitialRating      = 1000
	MaxRating          = 32767              // int16 max for PLAYER_BRIEF
	RankedHistoryLimit = 20
	ProMinSectionType  = 5                  // Diamond tier → triggers Elite AI
	SelectSeconds      = 60                 // tank selection countdown
	RankedWinDelta     = 150
	RankedLossDelta    = -15
	RankedDrawDelta    = 0
)

// --- Rank Section Definitions ---

// RankSection defines one rank tier subdivision.
type RankSection struct {
	ID        int    // 1-based sequential
	Threshold int    // Rating threshold for this section
	Type      int    // Tier grouping: 1=Bronze, 2=Silver, 3=Gold, 4=Platinum, 5=Diamond, 6=Commander
	Name      string // Vietnamese display name
}

// AllRankSections holds all 17 rank sections.
// From Python: (index+1, 1000+index*50, tierType, name)
var AllRankSections = []RankSection{
	{1, 1000, 1, "Đồng I"},
	{2, 1050, 1, "Đồng II"},
	{3, 1100, 1, "Đồng III"},
	{4, 1150, 2, "Bạc I"},
	{5, 1200, 2, "Bạc II"},
	{6, 1250, 2, "Bạc III"},
	{7, 1300, 3, "Vàng I"},
	{8, 1350, 3, "Vàng II"},
	{9, 1400, 3, "Vàng III"},
	{10, 1450, 4, "Bạch Kim I"},
	{11, 1500, 4, "Bạch Kim II"},
	{12, 1550, 4, "Bạch Kim III"},
	{13, 1600, 5, "Kim Cương I"},
	{14, 1650, 5, "Kim Cương II"},
	{15, 1700, 5, "Kim Cương III"},
	{16, 1750, 5, "Kim Cương IV"},
	{17, 1800, 6, "Chỉ Huy"},
}

// --- Section Lookup ---

// GetRankSection returns the highest section whose threshold <= rating.
func GetRankSection(rating int) RankSection {
	r := rating
	if r < InitialRating {
		r = InitialRating
	}
	best := AllRankSections[0]
	for i := len(AllRankSections) - 1; i >= 0; i-- {
		if r >= AllRankSections[i].Threshold {
			best = AllRankSections[i]
			break
		}
	}
	return best
}

// GetRankSectionID returns the section ID for a rating.
func GetRankSectionID(rating int) int {
	return GetRankSection(rating).ID
}

// GetRankTierType returns the tier type (1-6) for a rating.
func GetRankTierType(rating int) int {
	return GetRankSection(rating).Type
}

// IsProRating returns whether the rating qualifies for Elite/Pro AI.
func IsProRating(rating int) bool {
	return GetRankSection(rating).Type >= ProMinSectionType
}

// --- Rating Calculation ---

// CalcNewRating computes the new rating after a match.
// outcome: "win", "loss", or "draw"
// Python: after = clamp(before + delta, 1000, 32767)
func CalcNewRating(before int, outcome string) int {
	delta := 0
	switch outcome {
	case "win":
		delta = RankedWinDelta
	case "loss":
		delta = RankedLossDelta
	case "draw":
		delta = RankedDrawDelta
	}
	after := before + delta
	if after < InitialRating {
		after = InitialRating
	}
	if after > MaxRating {
		after = MaxRating
	}
	return after
}

// RatingDelta returns the point change for a match outcome.
func RatingDelta(outcome string) int {
	switch outcome {
	case "win":
		return RankedWinDelta
	case "loss":
		return RankedLossDelta
	default:
		return RankedDrawDelta
	}
}

// --- Season Logic ---

// CurrentSeasonNumber returns the current season number (1-based).
func CurrentSeasonNumber() int {
	now := time.Now().Unix()
	return SeasonNumberAt(now)
}

// SeasonNumberAt returns the season number for a given unix timestamp.
func SeasonNumberAt(unixSec int64) int {
	sn := 1 + int((unixSec-SeasonAnchorUnix)/SeasonDurationSec)
	if sn < 1 {
		return 1
	}
	return sn
}

// SeasonStartEnd returns the start and end unix timestamps for a season.
func SeasonStartEnd(seasonID int) (start, end int64) {
	start = int64(SeasonAnchorUnix) + int64(seasonID-1)*int64(SeasonDurationSec)
	end = start + int64(SeasonDurationSec)
	return
}

// --- Bot Rating ---

// BotDisplayRating computes the display rating for bots (one tier below human).
func BotDisplayRating(humanRating int) int {
	current := GetRankSection(humanRating)
	if current.Type == 1 {
		return InitialRating // Bronze has nothing below
	}
	lowerType := current.Type - 1

	// Find sections of one tier below and current tier
	var lowerSections []RankSection
	var ownSections []RankSection
	for _, s := range AllRankSections {
		if s.Type == lowerType {
			lowerSections = append(lowerSections, s)
		}
		if s.Type == current.Type {
			ownSections = append(ownSections, s)
		}
	}
	if len(lowerSections) == 0 || len(ownSections) == 0 {
		return InitialRating
	}
	offset := current.ID - ownSections[0].ID
	if offset < 0 {
		offset = 0
	}
	if offset >= len(lowerSections) {
		offset = len(lowerSections) - 1
	}
	return lowerSections[offset].Threshold
}

// --- Match Settlement ---

// RankResult holds the ranked settlement result for one player.
type RankResult struct {
	AccountID  uint32
	OldRating  int
	NewRating  int
	SectionID  int
	Outcome    string // "win", "loss", "draw"
	IsBot      bool
}

// SettleRankedMatch computes rating changes for all players in a ranked match.
// winnerCamp: 0=draw, 1=camp1 wins, 2=camp2 wins
func SettleRankedMatch(
	players []RankedPlayer,
	winnerCamp uint8,
) []RankResult {
	results := make([]RankResult, 0, len(players))

	for _, p := range players {
		outcome := "draw"
		if winnerCamp != 0 {
			if p.Camp == winnerCamp {
				outcome = "win"
			} else {
				outcome = "loss"
			}
		}
		newRating := CalcNewRating(p.Rating, outcome)
		section := GetRankSection(newRating)
		results = append(results, RankResult{
			AccountID: p.AccountID,
			OldRating: p.Rating,
			NewRating: newRating,
			SectionID: section.ID,
			Outcome:   outcome,
			IsBot:     p.IsBot,
		})
	}

	return results
}

// RankedPlayer represents a player in a ranked match for settlement.
type RankedPlayer struct {
	AccountID uint32
	Camp      uint8
	Rating    int
	IsBot     bool
}

// --- Protocol Messages ---

// EncodeEloUpdate builds msg 85 packets for ELO update.
// Python: [(85, struct.pack('<BIH', kind, value, 0)) for kind,key in ((6,'elo'),(8,'elo_section'))]
func EncodeEloUpdate(rating int) []byte {
	section := GetRankSectionID(rating)

	// Two msg 85 packets: kind=6 (elo) and kind=8 (section)
	// Each is 7 bytes: u8 kind + u32 value + u16 padding
	buf := make([]byte, 14)

	// Packet 1: kind=6 (elo rating)
	buf[0] = 6
	binary.LittleEndian.PutUint32(buf[1:5], uint32(rating))
	binary.LittleEndian.PutUint16(buf[5:7], 0)

	// Packet 2: kind=8 (elo section)
	buf[7] = 8
	binary.LittleEndian.PutUint32(buf[8:12], uint32(section))
	binary.LittleEndian.PutUint16(buf[12:14], 0)

	return buf
}

// --- Ranked Status ---

// RankedStatus holds the full ranked status for a player.
type RankedStatus struct {
	SeasonID   int
	ServerTime int64
	Rating     int
	Section    RankSection
	Rank       int  // position in leaderboard (0 if unranked)
	Challenger bool // top 10 with rating >= 1800
	Played     int
	Wins       int
	Losses     int
	Draws      int
}

// NewRankedStatus creates a default ranked status for a new/unranked player.
func NewRankedStatus() *RankedStatus {
	now := time.Now().Unix()
	return &RankedStatus{
		SeasonID:   SeasonNumberAt(now),
		ServerTime: now,
		Rating:     InitialRating,
		Section:    GetRankSection(InitialRating),
	}
}

// --- Match Duration ---

// GetMatchDuration returns the match duration in seconds for a map.
// From Python pk_rules.py line 34.
func GetMatchDuration(mapID uint32) int {
	switch {
	case mapID == 30 || mapID == 40:
		return 150
	case mapID == 12 || mapID == 14 || mapID == 50 || mapID == 70 || mapID == 169 || mapID == 174 || mapID == 333:
		return 900
	case mapID == 7 || mapID == 9 || mapID == 10 || mapID == 37 || mapID == 170:
		return 600
	case mapID == 18 || mapID == 34:
		return 210
	default:
		return 240
	}
}
