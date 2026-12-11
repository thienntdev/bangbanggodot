package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestIchigoDispatch_EChargesAndRThroughWalls(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("ichigo-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000064)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000064)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3000, 1, 10000064, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000064})
	c.dispatchActionResult(room, 101, 10000064, 0, sp)
	if _, ok := bs.States[101].ActiveBuffs[339101]; !ok {
		t.Fatalf("expected Ichigo passive 339101 on spawn")
	}

	// E (slot 1) works from InitMemberBehavior (eCount=3)
	if !c.executeActorSkill(room, 101, 10000064, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo E to execute")
	}

	// Clear stepPending via OnTick after 60ms, then R (slot 10) fires piercing ThroughWalls bullet
	time.Sleep(60 * time.Millisecond)
	beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000064, PosX: 700, PosY: 500}, time.Now().UnixMilli())
	if !c.executeActorSkill(room, 101, 10000064, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo R to execute")
	}
	if len(bs.Bullets) != 1 {
		t.Fatalf("expected 1 Ichigo R bullet, got %d", len(bs.Bullets))
	}
	for _, b := range bs.Bullets {
		if !b.Piercing || !b.ThroughWalls {
			t.Fatalf("expected Ichigo R bullet Piercing & ThroughWalls, got %+v", b)
		}
	}
}
