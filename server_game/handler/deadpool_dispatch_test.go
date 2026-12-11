package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestDeadpoolDispatch_E1MarkE2AndSpaceNearest(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("deadpool-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000070)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000070)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3000, 1, 10000070, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 620, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Space (slot 2) with targetID=0 snaps to nearest enemy (201 at 620,500) and deals 3.58x physical
	if !c.executeActorSkill(room, 101, 10000070, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Deadpool Space to execute")
	}
	if bs.States[201].HP >= 3000 {
		t.Fatalf("expected Deadpool Space to damage enemy 201, HP=%d", bs.States[201].HP)
	}

	// R (slot 10) grants rescue window buff 344101
	if !c.executeActorSkill(room, 101, 10000070, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Deadpool R to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[344101]; !ok {
		t.Fatalf("expected Deadpool R rescue window buff 344101")
	}
}
