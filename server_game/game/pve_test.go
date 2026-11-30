package game

import (
	"math"
	"testing"
)

func TestGetWaveCountForMap(t *testing.T) {
	if got := GetWaveCountForMap(204, 1); got != 7 {
		t.Fatalf("map 204 wave count = %d, want 7", got)
	}
	if got := GetWaveCountForMap(5211, 2); got != 5 {
		t.Fatalf("hard map 5211 wave count = %d, want 5 (canonical 211)", got)
	}
	if got := GetWaveCountForMap(201, 1); got != 3 {
		t.Fatalf("map 201 wave count = %d, want chapter 1 default 3", got)
	}
	if got := GetWaveCountForMap(99999, 7); got != 6 {
		t.Fatalf("unknown map ch7 wave count = %d, want 6", got)
	}
}

func TestGetMapQualityAndNPCStats(t *testing.T) {
	if q := GetMapQuality(206); math.Abs(q-1.3) > 1e-9 {
		t.Fatalf("map 206 quality = %v, want 1.3", q)
	}
	if q := GetMapQuality(5403); math.Abs(q-1.4) > 1e-9 {
		t.Fatalf("hard map 5403 quality = %v, want 1.4 (canonical 403)", q)
	}
	if q := GetMapQuality(99999); math.Abs(q-1.0) > 1e-9 {
		t.Fatalf("unknown map quality = %v, want 1.0", q)
	}

	// Map 212 (ch2, quality 1.15), wave 1, normal vs hard:
	// BaseHP=1200 + 300*1 = 1500; int32(1500 * 1.15) = 1724 (IEEE-754); hard *1.5 = 2586
	// BaseAttack=75 + 15*1 = 90; int32(90 * 1.15) = 103; hard *1.2 = 123
	hp, atk := GetNPCStats(212, 2, 1, false)
	if hp != 1724 || atk != 103 {
		t.Fatalf("normal stats (212, ch2, w1) = (%d, %d), want (1724, 103)", hp, atk)
	}
	hardHP, hardAtk := GetNPCStats(5212, 2, 1, true)
	if hardHP != 2586 || hardAtk != 123 {
		t.Fatalf("hard stats (5212, ch2, w1) = (%d, %d), want (2586, 123)", hardHP, hardAtk)
	}
}

func TestPveMechanicHandler(t *testing.T) {
	// Ch1 has MechanicHostages | MechanicBridge
	h1 := NewPveMechanicHandler(206, 1)
	if h1.IsComplete() {
		t.Fatal("ch1 handler should be incomplete before 3 hostages rescued")
	}
	evs := h1.OnZoneTrigger(101, 10)
	if len(evs) != 1 || evs[0].Type != "bridge_activated" {
		t.Fatalf("expected bridge_activated event, got %+v", evs)
	}
	if second := h1.OnZoneTrigger(101, 10); len(second) != 0 {
		t.Fatalf("bridge should only activate once, got %+v", second)
	}
	for z := 1; z <= 3; z++ {
		ev := h1.OnZoneTrigger(101, z)
		if len(ev) != 1 || ev[0].Type != "hostage_rescued" || ev[0].Value != z {
			t.Fatalf("zone %d hostage event = %+v", z, ev)
		}
	}
	if !h1.IsComplete() {
		t.Fatal("ch1 handler should be complete after 3 hostages rescued")
	}

	// Ch2 has MechanicDoors
	h2 := NewPveMechanicHandler(403, 2)
	doorEv := h2.OnZoneTrigger(101, 61)
	if len(doorEv) != 1 || doorEv[0].Type != "door_opened" || doorEv[0].Value != 61 {
		t.Fatalf("expected door_opened(61), got %+v", doorEv)
	}
	if dup := h2.OnZoneTrigger(101, 61); len(dup) != 0 {
		t.Fatalf("door 61 should only open once, got %+v", dup)
	}

	// Ch3 has MechanicGunClaim
	h3 := NewPveMechanicHandler(405, 3)
	gunEv := h3.OnZoneTrigger(202, 20)
	if len(gunEv) != 1 || gunEv[0].Type != "gun_claimed" || gunEv[0].CharID != 202 {
		t.Fatalf("expected gun_claimed for 202, got %+v", gunEv)
	}
	if dup := h3.OnZoneTrigger(202, 21); len(dup) != 0 {
		t.Fatalf("same char claiming second gun should yield none, got %+v", dup)
	}

	// Ch5 has MechanicEscort
	h5 := NewPveMechanicHandler(502, 5)
	if h5.IsComplete() {
		t.Fatal("ch5 escort should start incomplete")
	}
	if ev := h5.OnEscortTick(500, 1); len(ev) != 0 || h5.EscortProgress != 0 {
		t.Fatalf("escort should stall with nearby enemies, progress=%v ev=%+v", h5.EscortProgress, ev)
	}
	if ev := h5.OnEscortTick(500, 0); len(ev) != 0 || math.Abs(h5.EscortProgress-0.5) > 1e-9 {
		t.Fatalf("expected progress 0.5, got %v ev=%+v", h5.EscortProgress, ev)
	}
	if ev := h5.OnEscortTick(500, 0); len(ev) != 1 || ev[0].Type != "escort_complete" || !h5.IsComplete() {
		t.Fatalf("expected escort_complete at 1.0, got progress=%v ev=%+v", h5.EscortProgress, ev)
	}

	// Ch6 has MechanicBombPuzzle
	h6 := NewPveMechanicHandler(602, 6)
	bombEv := h6.OnBombInteract(303, 1)
	if len(bombEv) != 1 || bombEv[0].Type != "bomb_defused" || bombEv[0].Value != 1 || bombEv[0].CharID != 303 {
		t.Fatalf("expected bomb_defused, got %+v", bombEv)
	}
}

func TestGetTargetSecondsForMap(t *testing.T) {
	if got := GetTargetSecondsForMap(203, 1); got != 160 {
		t.Fatalf("map 203 target seconds = %d, want 160", got)
	}
	if got := GetTargetSecondsForMap(5305, 4); got != 300 {
		t.Fatalf("hard map 5305 target seconds = %d, want 300", got)
	}
	if got := GetTargetSecondsForMap(5212, 2); got != 220 {
		t.Fatalf("hard map 5212 target seconds = %d, want 220 (canonical 212)", got)
	}
	if got := GetTargetSecondsForMap(99999, 5); got != 330 {
		t.Fatalf("unknown ch5 target seconds = %d, want 330", got)
	}
}

func TestBattleStateInitPveDataDriven(t *testing.T) {
	bs := NewBattleState(60000)
	bs.MapID = 204
	bs.Mode.IsPve = true
	bs.InitModeAndMapFeatures(1000)
	if bs.Mode.PveChapter != 1 || bs.Mode.PveHard {
		t.Fatalf("got ch=%d hard=%v, want ch=1 hard=false", bs.Mode.PveChapter, bs.Mode.PveHard)
	}
	if bs.Mode.PveMaxWaves != 7 {
		t.Fatalf("PveMaxWaves for 204 = %d, want 7", bs.Mode.PveMaxWaves)
	}
	if bs.Mode.PveMechanics == nil || !bs.Mode.PveMechanics.HasMechanic(MechanicHostages) {
		t.Fatalf("expected PveMechanics initialized with MechanicHostages, got %+v", bs.Mode.PveMechanics)
	}
	if bs.Mode.PveState == nil || bs.Mode.PveState.WinCondition != WinStageClear {
		t.Fatalf("expected PveState initialized with WinStageClear, got %+v", bs.Mode.PveState)
	}
}

func TestGetNPCStatsXML(t *testing.T) {
	// Hostage 265 has fHpCoef = -1.0 -> Invulnerable, HP=1
	hostage := GetNPCStatsXML(265, 206, false, false)
	if !hostage.Invulnerable || hostage.HP != 1 {
		t.Fatalf("hostage 265 should be invulnerable HP=1, got %+v", hostage)
	}

	// Hostile infantry 224 on map 204 (Ch1 quality=8) vs hard
	inf := GetNPCStatsXML(224, 204, false, true)
	if inf.HP <= 0 || inf.Attack <= 0 {
		t.Fatalf("infantry 224 should have positive HP and Attack, got %+v", inf)
	}

	// Boss 3160211 (Ch9 Eye boss) on 31602 normal vs hard
	eyeNorm, ok := GetBossStatsForMap(31602, false)
	if !ok || eyeNorm.HP <= 0 {
		t.Fatalf("expected Eye boss stats on 31602, got ok=%v %+v", ok, eyeNorm)
	}
	eyeHard, ok := GetBossStatsForMap(32602, true)
	if !ok || eyeHard.HP <= eyeNorm.HP {
		t.Fatalf("hard Eye boss HP (%d) should exceed normal (%d)", eyeHard.HP, eyeNorm.HP)
	}
}

func TestPveBattleStateAndMapConfig(t *testing.T) {
	// Map 31402 (Ch8) has 2 escort prerequisites before boss
	bs := NewPveBattleState(31402, 8, false)
	if !bs.ZoneBased || !bs.BossSpawnBlocked || bs.CanSpawnBoss() {
		t.Fatalf("map 31402 should be zone-based and boss-blocked initially: %+v", bs)
	}
	if ev := bs.OnZoneEnter(1, 901); len(ev) == 0 {
		t.Fatal("expected zone_spawn event for zone 901")
	}

	// Activate and complete both escorts
	bs.Escorts[0].NPCID = 1001
	bs.Escorts[0].Active = true
	bs.Escorts[1].NPCID = 1002
	bs.Escorts[1].Active = true

	ev1 := bs.OnEscortProgress(1001, bs.Escorts[0].EndX, bs.Escorts[0].EndY, 100)
	if len(ev1) != 1 || ev1[0].Type != "escort_complete" || !bs.BossSpawnBlocked {
		t.Fatalf("expected escort_complete and still blocked, got ev=%+v blocked=%v", ev1, bs.BossSpawnBlocked)
	}
	ev2 := bs.OnEscortProgress(1002, bs.Escorts[1].EndX, bs.Escorts[1].EndY, 100)
	if len(ev2) != 2 || ev2[1].Type != "boss_unblocked" || bs.BossSpawnBlocked || !bs.CanSpawnBoss() {
		t.Fatalf("expected boss_unblocked after 2 escorts, got ev=%+v blocked=%v", ev2, bs.BossSpawnBlocked)
	}

	// Kill boss -> win
	bs.OnNPCSpawn(9001, 3140209, 50000, true)
	bs.OnNPCDeath(9001, 3140209)
	if !bs.CheckWinCondition() || !bs.Won {
		t.Fatal("expected WinBossKill to succeed after boss killed and escorts done")
	}
}

func TestPveProgressiveCityUnlock(t *testing.T) {
	mgr := NewPveManager()
	cities := mgr.GetCities(777)
	byID := make(map[uint32]CityInfo, len(cities))
	for _, c := range cities {
		byID[c.CityID] = c
	}
	if byID[10100].Value&CityFlagEnable == 0 {
		t.Fatalf("first city 10100 should be enabled initially, got flags=%d", byID[10100].Value)
	}
	if byID[10200].Value&CityFlagEnable != 0 {
		t.Fatalf("second city 10200 should be locked initially, got flags=%d", byID[10200].Value)
	}

	// Clearing map 201 (city 10100) should unlock 10200
	mgr.RecordPveClear(777, 201, 7)
	for _, c := range mgr.GetCities(777) {
		byID[c.CityID] = c
	}
	if byID[10100].Value&CityFlagCommon == 0 {
		t.Fatalf("city 10100 should have CityFlagCommon after clear")
	}
	if byID[10200].Value&CityFlagEnable == 0 || byID[10200].Value&CityFlagPreCity == 0 {
		t.Fatalf("city 10200 should be unlocked after 10100 clear, got flags=%d", byID[10200].Value)
	}
}
