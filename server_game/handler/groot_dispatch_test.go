package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestGrootDispatch_PassiveSpaceAndRDrain(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("groot-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000002)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000002)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 4510, 1, 10000002, 500, 500)
	bs.AddMember(201, 2000, 2, 10000001, 600, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	spRes := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000002})
	c.dispatchActionResult(room, 101, 10000002, 0, spRes)
	if _, ok := bs.States[101].ActiveBuffs[416101]; !ok {
		t.Fatalf("expected Groot passive 416101 on spawn")
	}

	// R drain executes cleanly with BypassMPCost and hits enemy 201 on tick
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000002, 10, 0, 500, 500, now) {
		t.Fatalf("expected Groot R (slot 10) to execute")
	}
	rTick := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000002, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000002)}, now+550)
	c.dispatchActionResult(room, 101, 10000002, 10, rTick)
	if bs.States[201].HP >= 2000 {
		t.Fatalf("expected Groot R drain tick to damage enemy 201, HP=%d", bs.States[201].HP)
	}
	if _, ok := bs.States[101].ActiveBuffs[416412]; !ok {
		t.Fatalf("expected Groot borrow buff 416412 after R drain hit")
	}

	// Space movement mark 416324 triggers exactly once (25% current HP) via BattleState.tickMovementMarks, NOT double
	bs.States[201].HP = 1000
	bs.States[201].Alive = true
	c.dispatchActionResult(room, 101, 10000002, 2, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 201, TemplateID: 416324, InstID: 416324, Stacks: 1, DurationMS: 2000}},
	})
	pos := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	}
	bs.TickAt(now+600, pos)
	pos[201].X = 970
	bs.TickAt(now+700, pos)
	if bs.States[201].HP != 750 {
		t.Fatalf("expected single 25%% current HP true damage (1000 -> 750), got HP=%d", bs.States[201].HP)
	}
}
