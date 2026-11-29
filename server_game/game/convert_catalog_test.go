package game

import (
	"path/filepath"
	"testing"
)

func TestLoadConvertXMLAndConvertItems(t *testing.T) {
	cat := NewItemCatalog()
	xmlPath := filepath.Join("..", "..", "server", "public", "xml", "ItemConvertTemplate_table.xml")
	if err := cat.LoadConvertXML(xmlPath); err != nil {
		t.Fatalf("LoadConvertXML failed: %v", err)
	}
	if len(cat.ConvertRecipes) < 400 {
		t.Fatalf("expected >= 400 convert recipes, got %d", len(cat.ConvertRecipes))
	}

	// Recipe 58: 5x 3000001 + 50 Bạc (CoinType=2) -> 1x 3000003
	r58, ok := cat.ConvertRecipes[58]
	if !ok {
		t.Fatalf("missing recipe 58")
	}
	if r58.NewItemID != 3000003 || r58.CoinType != 2 || r58.Price != 50 {
		t.Fatalf("unexpected recipe 58: %+v", r58)
	}

	store := NewStore()
	acc, err := store.Register("conv_tester", "pass")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	ch := store.GetCharacter(acc.CharID)
	if ch == nil {
		t.Fatalf("character not found")
	}

	// Seed 12x 3000001 into container 3
	store.mu.Lock()
	store.addItemLocked(ch, 3, 3000001, 12)
	store.mu.Unlock()

	// Convert 2x recipe 58: costs 10x 3000001 + 100 Silver
	res, err := store.ConvertItems(acc.CharID, []ConvertRequest{{ConvertID: 58, Count: 2}}, cat)
	if err != nil {
		t.Fatalf("ConvertItems(58 x2) failed: %v", err)
	}
	if res.Silver != 4900 {
		t.Fatalf("expected Silver=4900, got %d", res.Silver)
	}
	if len(res.Items) != 1 || res.Items[0].ItemID != 3000003 || res.Items[0].Count != 2 {
		t.Fatalf("unexpected awarded items: %+v", res.Items)
	}
	if !res.ChangedContainers[3] {
		t.Fatalf("expected container 3 to be marked changed")
	}

	// Insufficient materials should fail without mutating currency
	if _, err := store.ConvertItems(acc.CharID, []ConvertRequest{{ConvertID: 58, Count: 1}}, cat); err == nil {
		t.Fatalf("expected error on insufficient materials")
	}
	if store.GetCharacter(acc.CharID).Silver != 4900 {
		t.Fatalf("Silver mutated on failed convert")
	}

	// Test skin conversion (recipe 89: 52x 3000151 + 10000 Silver -> skin 2901002 in container 6)
	store.mu.Lock()
	ch.Silver = 15000
	store.addItemLocked(ch, 3, 3000151, 60)
	store.mu.Unlock()

	resSkin, err := store.ConvertItems(acc.CharID, []ConvertRequest{{ConvertID: 89, Count: 1}}, cat)
	if err != nil {
		t.Fatalf("ConvertItems(89 skin) failed: %v", err)
	}
	if !resSkin.ChangedContainers[6] {
		t.Fatalf("expected skin container 6 to be marked changed")
	}
	// Duplicate skin conversion must be rejected
	if _, err := store.ConvertItems(acc.CharID, []ConvertRequest{{ConvertID: 89, Count: 1}}, cat); err == nil {
		t.Fatalf("expected duplicate skin conversion to fail")
	}
}
