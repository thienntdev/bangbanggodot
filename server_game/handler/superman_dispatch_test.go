package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSupermanDispatch_AuraAndSpaceNearestThrow(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("superman-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000053)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000053)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3500, 1, 10000053, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 620, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000053})
	c.dispatchActionResult(room, 101, 10000053, 0, sp)
	if _, ok := bs.States[101].ActiveBuffs[328131]; !ok {
		t.Fatalf("expected Superman passive aura 328131 on spawn")
	}

	// Space throws nearest enemy (201 at 620,500) and deals 1.05x physical damage
	if !c.executeActorSkill(room, 101, 10000053, 2, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Superman Space to execute")
	}
	if bs.States[201].HP >= 3000 {
		t.Fatalf("expected Superman Space to damage nearest enemy 201, HP=%d", bs.States[201].HP)
	}
}
