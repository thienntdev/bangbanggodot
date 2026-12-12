package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestLuBuDispatch_MoveType5AndSkillFlow(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("lubu-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000075)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000075)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3325, 1, 10000075, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Verify MoveType 5 self-blink updates SetMemberPos via dispatchActionResult
	c.dispatchActionResult(room, 101, 10000075, 1, game.ActionResult{
		Moves: []game.MoveEvent{{DestX: 680, DestY: 500, Speed: 0, MoveType: 5}},
	})
	px, py := roomMgr.GetMemberPos(room.ID, 101)
	if px != 680 || py != 500 {
		t.Fatalf("expected MoveType 5 self-blink to update pos to (680,500), got (%d,%d)", px, py)
	}

	// Verify R (slot 10) executes cleanly and registers piercing bullet with StructureDmgMult=0.25
	nowMS := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000075, 10, 0, 900, 500, nowMS) {
		t.Fatalf("expected Lu Bu R (slot 10) to execute")
	}
	if len(bs.Bullets) != 1 {
		t.Fatalf("expected 1 piercing R bullet, got %d", len(bs.Bullets))
	}
	for _, b := range bs.Bullets {
		if !b.Piercing || !b.ThroughWalls || b.StructureDmgMult != 0.25 {
			t.Fatalf("unexpected Lu Bu R bullet flags: %+v", b)
		}
	}

	// Verify enhanced basic bullet (349121) unlocked by casting R carries ForceCrit=true, CritMultiplier=1.5, StructureDmgMult=0.5 even at 0% base crit
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	if !c.executeActorSkill(room, 101, 10000075, 0, 0, 700, 500, nowMS+10) {
		t.Fatalf("expected Lu Bu enhanced basic (slot 0) to fire")
	}
	var foundEnh bool
	for _, b := range bs.Bullets {
		if b.Template == 349121 {
			foundEnh = true
			if !b.ForceCrit || b.CritMultiplier != 1.5 || b.StructureDmgMult != 0.5 || b.DamageMult != 1.0 {
				t.Fatalf("expected 349121 bullet ForceCrit=true CritMultiplier=1.5 StructureDmgMult=0.5 DamageMult=1.0, got %+v", b)
			}
		}
	}
	if !foundEnh {
		t.Fatalf("expected enhanced basic bullet 349121 to be spawned after skill cast")
	}
}
