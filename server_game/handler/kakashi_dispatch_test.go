package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestKakashiDispatch_SubstituteAndKamui(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("kakashi-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000055)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000055)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2500, 1, 10000055, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 620, 500)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000055})
	c.dispatchActionResult(room, 101, 10000055, 0, sp)
	if _, ok := bs.States[101].ActiveBuffs[330101]; !ok {
		t.Fatalf("expected Kakashi passive 330101 on spawn")
	}

	// R (slot 10) dashes through enemy at (620,500), grants +10 MP and Kamui mark stack
	if !c.executeActorSkill(room, 101, 10000055, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi R to execute")
	}
	if bs.States[201].HP >= 3000 {
		t.Fatalf("expected Kakashi R to damage enemy 201, HP=%d", bs.States[201].HP)
	}
}
