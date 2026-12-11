package handler

import (
	"testing"

	"bangbang-server/game"
)

func TestCrystalMakeAndRemoveOneByTemplate(t *testing.T) {
	store := game.NewStore()
	ch, err := store.Register("crystal_tester", "pass123")
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	ch.Items = append(ch.Items, game.PlayerItem{ItemUuid: "c-u1", ContType: 2, SlotNo: 0, TemplateID: 5610101, Count: 2})

	if !store.RemoveOneItemByTemplate(ch.CharID, 5610101) {
		t.Fatalf("expected first RemoveOneItemByTemplate true")
	}
	if !store.RemoveOneItemByTemplate(ch.CharID, 5610101) {
		t.Fatalf("expected second RemoveOneItemByTemplate true")
	}
	if store.RemoveOneItemByTemplate(ch.CharID, 5610101) {
		t.Fatalf("expected third RemoveOneItemByTemplate false")
	}

	cm := game.NewCrystalManager()
	coolAt, ok := cm.CrystalMake(ch.CharID, 2)
	if !ok || coolAt == 0 {
		t.Fatalf("expected free crystal make ok with cooldown, got ok=%v cool=%d", ok, coolAt)
	}
	_, ok2 := cm.CrystalMake(ch.CharID, 2)
	if ok2 {
		t.Fatalf("expected second free crystal make blocked by cooldown")
	}
}

func TestTalentManager_CopyPage(t *testing.T) {
	tm := game.NewTalentManager()
	info := tm.GetTalentInfo(2001)
	if len(info.Pages) == 0 {
		t.Fatalf("expected default talent page")
	}
	src := info.Pages[0]
	src.Tree = []game.TalentGrid{{TalentID: 10101, Level: 3}, {TalentID: 20101, Level: 2}}
	tm.SavePage(2001, src)

	copied := tm.CopyPage(2001, src.UUID)
	if copied == nil || len(copied.Tree) != 2 || copied.Tree[0].TalentID != 10101 || copied.Tree[0].Level != 3 {
		t.Fatalf("CopyPage unexpected: %+v", copied)
	}
}
