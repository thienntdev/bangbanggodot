package game

import "testing"

func TestWorldBossStateDefaults(t *testing.T) {
	wbs := GetWorldBossState()
	if wbs == nil {
		t.Fatal("GetWorldBossState returned nil")
	}
	origActive := wbs.IsActive()
	defer wbs.SetActive(origActive)

	if !origActive {
		t.Fatalf("expected default WorldBossState active=true for single-player testing")
	}
	if wbs.MapID() != DefaultWorldBossMapID {
		t.Fatalf("MapID = %d, want %d", wbs.MapID(), DefaultWorldBossMapID)
	}
	if wbs.BossHP() <= 0 || wbs.MaxHP() < wbs.BossHP() {
		t.Fatalf("invalid boss HP values: hp=%d max=%d", wbs.BossHP(), wbs.MaxHP())
	}
	if wbs.CooldownSeconds() != 60 {
		t.Fatalf("CooldownSeconds = %d, want 60", wbs.CooldownSeconds())
	}

	wbs.SetActive(false)
	if wbs.IsActive() {
		t.Fatalf("expected SetActive(false) to mark inactive")
	}
	wbs.SetActive(true)
	if !wbs.IsActive() {
		t.Fatalf("expected SetActive(true) to mark active")
	}
}

func TestWorldBossMapSpawnsAndRules(t *testing.T) {
	durMS, winTarget, modeType := GetMapBattleRule(DefaultWorldBossMapID)
	if durMS != 1800*1000 || winTarget <= 0 || modeType != 3 {
		t.Fatalf("GetMapBattleRule(%d) = (%d, %d, %d), want (1800000, >0, 3)",
			DefaultWorldBossMapID, durMS, winTarget, modeType)
	}

	cfg := GetMapSpawnConfig(DefaultWorldBossMapID)
	if cfg == defaultSpawnConfig {
		t.Fatalf("expected dedicated spawn config for map %d, got defaultSpawnConfig", DefaultWorldBossMapID)
	}
	p1 := cfg.Spawn(1, 0)
	if p1 != (Point{636, 756}) {
		t.Fatalf("Camp 1 spawn = %+v, want {636 756}", p1)
	}
	p2 := cfg.Spawn(2, 0)
	if p2 != (Point{636, 300}) {
		t.Fatalf("Camp 2 spawn = %+v, want {636 300}", p2)
	}

	for _, id := range AllMapIDs() {
		if id == DefaultWorldBossMapID {
			t.Fatalf("AllMapIDs should exclude World Boss map %d from random PvP map selection", DefaultWorldBossMapID)
		}
		if id == 101 {
			t.Fatalf("AllMapIDs should exclude 3-kill practice map 101 from PvP matchmaking pool")
		}
		if r, ok := mapBattleRules[id]; ok && r.WinTarget > 0 && r.WinTarget < 10 {
			t.Fatalf("AllMapIDs should exclude short practice map %d (WinTarget=%d) from PvP matchmaking pool", id, r.WinTarget)
		}
	}
}

func TestChangeBattleTankByID(t *testing.T) {
	store := NewStore()
	ch, err := store.Register("tank_switch_user", "secret")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if ch == nil {
		t.Fatal("expected character for newly registered user")
	}

	oldTank, newTank, err := store.ChangeBattleTankByID(ch.CharID, 10000001)
	if err != nil {
		t.Fatalf("ChangeBattleTankByID(10000001) failed: %v", err)
	}
	if oldTank == nil || oldTank.TankID != 10000019 {
		t.Fatalf("oldTank = %+v, want TankID 10000019", oldTank)
	}
	if newTank == nil || newTank.TankID != 10000001 || (newTank.ExtFlag&2) == 0 {
		t.Fatalf("newTank = %+v, want TankID 10000001 with ExtFlag&2", newTank)
	}

	activeCount := 0
	for _, tk := range ch.Tanks {
		if tk.ExtFlag&2 != 0 {
			activeCount++
			if tk.TankID != 10000001 {
				t.Fatalf("unexpected active tank %d after switch", tk.TankID)
			}
		}
	}
	if activeCount != 1 {
		t.Fatalf("active tank count = %d, want 1", activeCount)
	}

	if _, _, err := store.ChangeBattleTankByID(ch.CharID, 99999999); err == nil {
		t.Fatal("expected error when switching to unowned tank ID")
	}
}
