package game

import (
	"path/filepath"
	"testing"
)

func TestTankStrengthenAndLevelUp(t *testing.T) {
	staticDir := filepath.Join("..", "..", "server", "public")
	LoadTankUpgradeXML(staticDir)

	maxSteps := GetStrengthenStepCount(10000001, 1)
	if maxSteps == 0 {
		t.Fatalf("expected TankStrengthenTemplate steps for 10000001 level 1, got 0")
	}
	up1 := GetTankUpEntry(10000001, 1)
	if up1 == nil || len(up1.Costs) == 0 {
		t.Fatalf("expected TankUpTemplate entry for 10000001 level 1 with costs")
	}

	s := NewStore()
	acc, err := s.Register("test_upgrader", "pw")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	c := s.GetCharacter(acc.CharID)
	if c == nil || len(c.Tanks) == 0 {
		t.Fatalf("expected starter tank")
	}
	tankUUID := c.Tanks[0].TankUuid
	tankID := c.Tanks[0].TankID
	steps := GetStrengthenStepCount(tankID, 1)

	// Cannot level up before completing strengthen steps
	if _, err := s.LevelUpTank(c.CharID, tankUUID); err == nil {
		t.Fatalf("expected LevelUpTank to fail before completing strengthen steps")
	}

	// Cannot strengthen without materials
	if _, err := s.StrengthenTank(c.CharID, tankUUID); err == nil {
		t.Fatalf("expected StrengthenTank to fail when materials are missing")
	}

	// Grant enough materials for all strengthen steps + level up
	for step := uint8(1); step <= steps; step++ {
		st := GetStrengthenStep(tankID, 1, step)
		s.mu.Lock()
		for _, cost := range st.Costs {
			s.addItemLocked(c, 3, cost.ItemID, cost.Count)
		}
		s.mu.Unlock()
		updated, err := s.StrengthenTank(c.CharID, tankUUID)
		if err != nil {
			t.Fatalf("StrengthenTank step %d failed: %v", step, err)
		}
		if updated.StthLevel != step {
			t.Fatalf("expected StthLevel=%d, got %d", step, updated.StthLevel)
		}
	}

	// Extra strengthen step at same level should fail
	if _, err := s.StrengthenTank(c.CharID, tankUUID); err == nil {
		t.Fatalf("expected StrengthenTank past max step to fail")
	}

	// Grant level up materials
	curUp := GetTankUpEntry(tankID, 1)
	if curUp != nil {
		s.mu.Lock()
		for _, cost := range curUp.Costs {
			s.addItemLocked(c, 3, cost.ItemID, cost.Count)
		}
		s.mu.Unlock()
	}

	leveled, err := s.LevelUpTank(c.CharID, tankUUID)
	if err != nil {
		t.Fatalf("LevelUpTank failed: %v", err)
	}
	if leveled.TankLevel != 2 || leveled.StthLevel != 0 {
		t.Fatalf("expected TankLevel=2, StthLevel=0; got %d, %d", leveled.TankLevel, leveled.StthLevel)
	}

	stats1 := GetTankUpgradedStats(tankID, 1, 0)
	stats2 := GetTankUpgradedStats(tankID, 2, 0)
	if stats1 == nil || stats2 == nil || stats2.HP <= stats1.HP {
		t.Fatalf("expected level 2 HP (%v) > level 1 HP (%v)", stats2, stats1)
	}
}

func TestCleanUpContMergesStacks(t *testing.T) {
	s := NewStore()
	acc, err := s.Register("bag_sorter", "pw")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	c := s.GetCharacter(acc.CharID)
	s.mu.Lock()
	c.Items = []PlayerItem{
		{ItemUuid: "u1", ContType: 3, SlotNo: 5, TemplateID: 3000003, Count: 10},
		{ItemUuid: "u2", ContType: 3, SlotNo: 2, TemplateID: 3000001, Count: 30},
		{ItemUuid: "u3", ContType: 3, SlotNo: 8, TemplateID: 3000001, Count: 25},
	}
	s.mu.Unlock()

	limits := map[uint32]int32{3000001: 9999, 3000003: 9999}
	res := s.CleanUpCont(acc.CharID, 3, limits)
	if len(res) != 2 {
		t.Fatalf("expected 2 merged slots, got %d (%+v)", len(res), res)
	}
	if res[0].TemplateID != 3000001 || res[0].Count != 55 || res[0].SlotNo != 0 {
		t.Fatalf("expected slot 0 to be merged 3000001 x55, got %+v", res[0])
	}
	if res[1].TemplateID != 3000003 || res[1].Count != 10 || res[1].SlotNo != 1 {
		t.Fatalf("expected slot 1 to be 3000003 x10, got %+v", res[1])
	}
}


func TestDuplicateTankGrantsCardAndPetsUseSeparateSlots(t *testing.T) {
	cat := NewItemCatalog()
	if err := cat.LoadBagJSON(filepath.Join("..", "..", "server", "public", "godot", "a", "l", "bag.json")); err != nil {
		t.Fatalf("LoadBagJSON failed: %v", err)
	}
	s := NewStore()
	acc, err := s.Register("dup_tester", "pw")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	c := s.GetCharacter(acc.CharID)
	ownedTankID := c.Tanks[0].TankID // starter tank (10000001)

	added := s.GrantBoxRewards(acc.CharID, []GrantedReward{
		{Kind: "tank", ID: ownedTankID, Quantity: 1},
	}, cat)
	if len(added) != 1 || added[0].ContType != 2 {
		t.Fatalf("expected duplicate tank to grant 1 tank card in container 2, got %+v", added)
	}

	// Grant 2 identical pets (contType 5) → should occupy 2 separate slots
	petAdded := s.GrantBoxRewards(acc.CharID, []GrantedReward{
		{Kind: "item", ID: 3300001, Quantity: 2},
	}, cat)
	if len(petAdded) != 2 || petAdded[0].SlotNo == petAdded[1].SlotNo {
		t.Fatalf("expected 2 separate pet slots, got %+v", petAdded)
	}
}

func TestCaptainLevelUpAwardsLevelSkins(t *testing.T) {
	staticDir := filepath.Join("..", "..", "server", "public")
	LoadTankUpgradeXML(staticDir)

	s := NewStore()
	acc, err := s.Register("captain_skin_lv_tester", "pw")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	cat := NewItemCatalog()
	_, addedTanks := s.GrantBoxRewardsEx(acc.CharID, []GrantedReward{
		{Kind: "tank", ID: 10000031, Quantity: 1},
	}, cat)
	if len(addedTanks) != 1 {
		t.Fatalf("expected Captain tank granted, got %d", len(addedTanks))
	}
	tankUUID := addedTanks[0].TankUuid

	c := s.GetCharacter(acc.CharID)
	hasSkin := func(tpl uint32) int {
		cnt := 0
		for _, it := range s.GetPlayerItems(acc.CharID, 6) {
			if it.ContType == 6 && it.TemplateID == tpl && it.Count > 0 {
				cnt++
			}
		}
		return cnt
	}

	// Level Captain from 1 -> 5 through strengthen + level up
	for targetLv := uint8(2); targetLv <= 5; targetLv++ {
		curLv := targetLv - 1
		steps := GetStrengthenStepCount(10000031, curLv)
		s.mu.Lock()
		for i := range c.Tanks {
			if c.Tanks[i].TankUuid == tankUUID {
				c.Tanks[i].StthLevel = steps
				break
			}
		}
		if curUp := GetTankUpEntry(10000031, curLv); curUp != nil {
			for _, cost := range curUp.Costs {
				s.addItemLocked(c, 3, cost.ItemID, cost.Count)
			}
		}
		s.mu.Unlock()

		leveled, err := s.LevelUpTank(acc.CharID, tankUUID)
		if err != nil {
			t.Fatalf("LevelUpTank to %d failed: %v", targetLv, err)
		}
		if leveled.TankLevel != targetLv {
			t.Fatalf("expected TankLevel=%d, got %d", targetLv, leveled.TankLevel)
		}
	}

	if got := hasSkin(2903111); got != 1 {
		t.Fatalf("expected 1x Captain II (2903111) at Lv4+, got %d", got)
	}
	if got := hasSkin(2903112); got != 1 {
		t.Fatalf("expected 1x Captain III (2903112) at Lv5+, got %d", got)
	}
	// EnsureTankLevelSkins is idempotent and does not duplicate already-owned skins.
	if s.EnsureTankLevelSkins(acc.CharID) {
		t.Fatalf("expected EnsureTankLevelSkins to be no-op when skins already owned")
	}
	if got := hasSkin(2903111); got != 1 || hasSkin(2903112) != 1 {
		t.Fatalf("expected idempotent skin counts (1, 1), got (%d, %d)", got, hasSkin(2903112))
	}
}
