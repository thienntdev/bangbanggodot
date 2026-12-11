package handler

import (
	"path/filepath"
	"testing"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestCaptainSkinAndHaloResponses(t *testing.T) {
	game.LoadTankUpgradeXML(filepath.Join("..", "..", "server", "public"))

	store, roomMgr, client := newTestGateEnv(t, "captain_skin_tester")
	ch := client.char

	// Grant Captain (10000031) at Lv5 + skin item 2903101 (Chiến Binh Mùa Đông) in cont=6.
	cat := game.NewItemCatalog()
	_, addedTanks := store.GrantBoxRewardsEx(ch.CharID, []game.GrantedReward{
		{Kind: "tank", ID: 10000031, Quantity: 1},
	}, cat)
	if len(addedTanks) != 1 {
		t.Fatalf("expected Captain tank added, got %d", len(addedTanks))
	}
	captainUUID := addedTanks[0].TankUuid

	// Simulate an existing Captain tank already at Lv5, then backfill Lv4 (2903111) & Lv5 (2903112) skins.
	for i := range ch.Tanks {
		if ch.Tanks[i].TankUuid == captainUUID {
			ch.Tanks[i].TankLevel = 5
			break
		}
	}
	if !store.EnsureTankLevelSkins(ch.CharID) {
		t.Fatalf("expected EnsureTankLevelSkins to award Lv4 & Lv5 Captain skins")
	}

	// Grant Chien Binh Mua Dong (2903101) into container 6.
	store.GrantBoxRewardsEx(ch.CharID, []game.GrantedReward{
		{Kind: "item", ID: 2903101, Quantity: 1},
	}, cat)

	skinUUIDs := make(map[uint32]string)
	for _, it := range store.GetPlayerItems(ch.CharID, 6) {
		skinUUIDs[it.TemplateID] = it.ItemUuid
	}
	for _, tpl := range []uint32{2903111, 2903112, 2903101} {
		if skinUUIDs[tpl] == "" {
			t.Fatalf("expected skin template %d in container 6, got %+v", tpl, skinUUIDs)
		}
	}

	// Set Captain as active battle tank and put player in a room to verify room sync.
	if _, _, err := store.ChangeBattleTank(ch.CharID, captainUUID); err != nil {
		t.Fatalf("ChangeBattleTank: %v", err)
	}
	room := roomMgr.CreateRoom("cap-skin-room", 1, 1, 1, 0, ch.CharID, nil)
	roomMgr.SetMemberTank(room.ID, ch.CharID, 10000031)

	sendChangeSkin := func(skinUUID string, wantExt uint32) {
		t.Helper()
		w := protocol.NewWriter()
		w.PutUTF8(captainUUID)
		w.PutUTF8(skinUUID)
		w.PutU8(6)
		client.send(protocol.MsgRequestChangeSkin, w.Bytes())

		frames := client.readUntil(protocol.MsgNotifyTankUpdate)
		var foundUpdate *testWireFrame
		for i := range frames {
			if frames[i].msgID == protocol.MsgNotifyTankUpdate {
				foundUpdate = &frames[i]
			}
		}
		if foundUpdate == nil || len(foundUpdate.body) == 0 {
			t.Fatalf("missing MsgNotifyTankUpdate (1151) for skinUUID=%q", skinUUID)
		}
		if op := foundUpdate.body[len(foundUpdate.body)-1]; op != 10 {
			t.Fatalf("expected m_opType=10 for skin change, got %d", op)
		}
		tk := store.GetTankByUUID(ch.CharID, captainUUID)
		if tk == nil || tk.ExternalID != wantExt {
			t.Fatalf("expected ExternalID=%d after skinUUID=%q, got %+v", wantExt, skinUUID, tk)
		}
	}

	sendChangeSkin(skinUUIDs[2903101], 10231) // Chiến Binh Mùa Đông
	sendChangeSkin(skinUUIDs[2903111], 174)   // Captain II (Lv4)
	sendChangeSkin(skinUUIDs[2903112], 175)   // Captain III (Lv5)
	sendChangeSkin("", 0)                     // Mặc định

	// Verify Halo (C210 -> S1160)
	hw := protocol.NewWriter()
	hw.PutUTF8(captainUUID)
	hw.PutU32(7003002)
	client.send(protocol.MsgRequestUseTankHalo, hw.Bytes())

	haloFrames := client.readUntil(protocol.MsgNotifyUseTankHaloRes)
	var haloBody []byte
	for _, f := range haloFrames {
		if f.msgID == protocol.MsgNotifyUseTankHaloRes {
			haloBody = f.body
		}
	}
	if len(haloBody) < 7 {
		t.Fatalf("expected 1160 NotifyUseTankHaloResult, got len=%d", len(haloBody))
	}
	hr := protocol.NewReader(haloBody)
	okFlag, _ := hr.GetU8()
	gotUUID, _ := hr.GetUTF8()
	gotHalo, _ := hr.GetU32()
	if okFlag != 1 || gotUUID != captainUUID || gotHalo != 7003002 {
		t.Fatalf("unexpected 1160 response: ok=%d uuid=%s halo=%d", okFlag, gotUUID, gotHalo)
	}
	if tk := store.GetTankByUUID(ch.CharID, captainUUID); tk == nil || tk.HaloID != 7003002 {
		t.Fatalf("expected HaloID=7003002 persisted, got %+v", tk)
	}
}
