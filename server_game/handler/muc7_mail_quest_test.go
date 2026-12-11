package handler

import (
	"testing"

	"bangbang-server/game"
)

func TestMailAndQuestFixes(t *testing.T) {
	store := game.NewStore()
	c1, err := store.Register("mail_sender", "pass123")
	if err != nil {
		t.Fatalf("register sender: %v", err)
	}
	c2, err := store.Register("mail_receiver", "pass123")
	if err != nil {
		t.Fatalf("register receiver: %v", err)
	}
	c2.Name = "TenNhanVatRieng"

	// Lookup by character name works even when Name != Username
	if found := store.GetCharacterByName("TenNhanVatRieng"); found == nil || found.CharID != c2.CharID {
		t.Fatalf("GetCharacterByName failed: %+v", found)
	}

	mm := game.NewMailManager()
	mm.SendMail(c1.CharID, c1.Name, c2.CharID, "Test", "Hello")
	list := mm.GetMailList(c2.CharID)
	if len(list) == 0 || list[0].Title != "Test" {
		t.Fatalf("expected mail in receiver inbox, got %+v", list)
	}
}
