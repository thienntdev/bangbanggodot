package handler

import (
	"testing"

	"bangbang-server/game"
)

func TestStore_HireTankAndSkinChips(t *testing.T) {
	store := game.NewStore()
	ch, err := store.Register("hire_tester", "pass123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	// Hire tank creates ContType=1 (HIRE) with ExistTime > 0 and level
	t1, ok := store.HireTank(ch.CharID, 105, 4, 24)
	if !ok || t1.ContType != 1 || t1.TankLevel != 4 || t1.ExistTime == 0 {
		t.Fatalf("HireTank unexpected: ok=%v tank=%+v", ok, t1)
	}

	// Extending hire adds hours and keeps higher level
	t2, ok2 := store.HireTank(ch.CharID, 105, 2, 24)
	if !ok2 || t2.ExistTime <= t1.ExistTime || t2.TankLevel != 4 {
		t.Fatalf("HireTank extend unexpected: ok=%v prev=%d next=%d lvl=%d", ok2, t1.ExistTime, t2.ExistTime, t2.TankLevel)
	}

	// Skin chips lifecycle
	if store.ConsumeSkinChip(ch.CharID, 10502) {
		t.Fatalf("expected ConsumeSkinChip false when 0 chips")
	}
	sched := store.AddSkinChip(ch.CharID, 10502, 10)
	if sched != 10 {
		t.Fatalf("expected schedule=10, got %d", sched)
	}
	if !store.ConsumeSkinChip(ch.CharID, 10502) {
		t.Fatalf("expected ConsumeSkinChip true after adding chips")
	}
	if store.ConsumeSkinChip(ch.CharID, 10502) {
		t.Fatalf("expected ConsumeSkinChip false after consumed")
	}
}
