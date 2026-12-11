package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestLacLongQuanDispatch_SpawnShieldAndSkills(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("llq-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000094)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000094)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3500, 1, 10000094, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 620, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// OnSpawnResult grants 15% MaxHP passive shield
	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000094})
	c.dispatchActionResult(room, 101, 10000094, 0, sp)
	if bs.States[101].Shield <= 0 {
		t.Fatalf("expected Lac Long Quan passive 15%% MaxHP shield on spawn, shield=%d", bs.States[101].Shield)
	}

	// R (slot 10) snaps to nearest enemy within 192px and deals physical damage
	if !c.executeActorSkill(room, 101, 10000094, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Lac Long Quan R (slot 10) to execute")
	}
	if bs.States[201].HP >= 3000 {
		t.Fatalf("expected Lac Long Quan R to damage nearby enemy 201, HP=%d", bs.States[201].HP)
	}
}
