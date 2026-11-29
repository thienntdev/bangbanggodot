package game

import "testing"

func TestRecordBattleResultAndStats(t *testing.T) {
	store := NewStore()
	acc, err := store.Register("stats_tester", "pass")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	// Unplayed tank starts at BaseFightScore = 1000
	var nilStats *TankBattleStats
	if nilStats.FightScore() != 1000 {
		t.Fatalf("expected default FightScore=1000, got %d", nilStats.FightScore())
	}

	// Record a winning PvP match (roomType=2) against 1000-Elo enemy with 5 kills, 2 assists, KillerKing + MVP
	store.RecordBattleResult(acc.CharID, 10000001, 2, 1000, true, 5, 2, true, false, true, false, false)

	st, elo := store.GetCharStatsSnapshot(acc.CharID)
	// Equal Elo (1000 vs 1000): expected=0.5, K=36 -> gain=18 -> 1018
	if elo != 1018 {
		t.Fatalf("expected elo=1018, got %d", elo)
	}
	if EloSectionID(elo) != 1 {
		t.Fatalf("expected EloSectionID(1018)=1, got %d", EloSectionID(elo))
	}
	if EloSectionID(1200) != 5 {
		t.Fatalf("expected EloSectionID(1200)=5, got %d", EloSectionID(1200))
	}
	if st.Total.TotalMatches != 1 || st.Total.WinMatches != 1 || st.Total.WinPercent() != 100 {
		t.Fatalf("unexpected total stats: %+v", st.Total)
	}
	ts := st.TankStats[10000001]
	if ts == nil || ts.Wins != 1 || ts.Kills != 5 || ts.Assists != 2 || ts.HonorAwards != 2 {
		t.Fatalf("unexpected tank stats: %+v", ts)
	}
	// Equal opponent (1000 vs 1000): K=44*0.5=22 + killBonus(15) + assistBonus(4) + mvp(12) + killerKing(8) = 1061
	if ts.FightScore() != 1061 {
		t.Fatalf("expected FightScore=1061, got %d", ts.FightScore())
	}
	if len(st.Honors) == 0 || st.EquippedHonorID == 0 {
		t.Fatalf("expected battle milestone honors unlocked, got %+v", st.Honors)
	}

	// Beating a stronger opponent (1000 vs 1500) gives more than beating an equal opponent (1000 vs 1000)
	eqWin := &TankBattleStats{Matches: 1, Score: 1000}
	eqWin.applyMatchScore(1000, true, 0, 0, false, false, false, false, false)
	upsetWin := &TankBattleStats{Matches: 1, Score: 1000}
	upsetWin.applyMatchScore(1500, true, 0, 0, false, false, false, false, false)
	if upsetWin.FightScore() <= eqWin.FightScore() {
		t.Fatalf("expected upset win (%d) > equal win (%d)", upsetWin.FightScore(), eqWin.FightScore())
	}

	// Losing to a weaker opponent (1600 vs 1000) loses more than losing to an equal opponent (1600 vs 1600)
	eqLoss := &TankBattleStats{Matches: 10, Score: 1600}
	eqLoss.applyMatchScore(1600, false, 0, 0, false, false, false, false, false)
	badLoss := &TankBattleStats{Matches: 10, Score: 1600}
	badLoss.applyMatchScore(1000, false, 0, 0, false, false, false, false, false)
	if badLoss.FightScore() >= eqLoss.FightScore() {
		t.Fatalf("expected losing to weaker opp (%d) < losing to equal opp (%d)", badLoss.FightScore(), eqLoss.FightScore())
	}

	// Losing repeatedly drops below 1000
	store2 := NewStore()
	acc2, _ := store2.Register("stats_loser", "pass")
	for i := 0; i < 3; i++ {
		store2.RecordBattleResult(acc2.CharID, 10000001, 2, 1000, false, 0, 0, false, false, false, false, false)
	}
	st2, elo2 := store2.GetCharStatsSnapshot(acc2.CharID)
	if st2.TankStats[10000001].FightScore() >= 1000 {
		t.Fatalf("expected FightScore < 1000 after 3 losses, got %d", st2.TankStats[10000001].FightScore())
	}
	if elo2 >= 1000 {
		t.Fatalf("expected Elo < 1000 after 3 losses, got %d", elo2)
	}

	// Custom room (roomType == 1) must not modify Elo, FightScore, or match counts
	store3 := NewStore()
	acc3, _ := store3.Register("custom_tester", "pass")
	store3.RecordBattleResult(acc3.CharID, 10000001, 1, 1500, true, 10, 5, true, true, true, true, false)
	st3, elo3 := store3.GetCharStatsSnapshot(acc3.CharID)
	if elo3 != 1000 || st3.Total.TotalMatches != 0 || st3.TankStats[10000001] != nil {
		t.Fatalf("expected custom room (type 1) to grant nothing, got elo=%d total=%+v", elo3, st3.Total)
	}
}
