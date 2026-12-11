package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestPeaShooterDispatch_GatlingMPAutoExitEChargesAndR(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("pea-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000033)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000033)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2425, 1, 10000033, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.SetMemberMP(101, 15, 200, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	spRes := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000033})
	c.dispatchActionResult(room, 101, 10000033, 0, spRes)

	// 1. Enter Gatling at 15 MP -> shoot once (-10 MP -> 5 MP left) -> next shot (< 10 MP) auto-exits Gatling
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000033, 2, 0, 500, 500, now) {
		t.Fatalf("expected Pea Shooter Space Gatling ON at 15 MP")
	}
	if !c.executeActorSkill(room, 101, 10000033, 0, 0, 650, 500, now+100) {
		t.Fatalf("expected Pea Shooter Gatling shot at 15 MP")
	}
	if bs.States[101].MP != 5 {
		t.Fatalf("expected MP=5 after 1 Gatling shot (-10 MP), got %d", bs.States[101].MP)
	}
	if !c.executeActorSkill(room, 101, 10000033, 0, 0, 650, 500, now+200) {
		t.Fatalf("expected Gatling auto-exit result at 5 MP")
	}
	if _, stillGat := bs.States[101].ActiveBuffs[307301]; stillGat {
		t.Fatalf("expected Gatling buff 307301 to be removed on auto-exit at < 10 MP")
	}

	// 2. E trap (slot 1) and R bomb (slot 10) execute cleanly
	if !c.executeActorSkill(room, 101, 10000033, 1, 0, 600, 500, now+300) {
		t.Fatalf("expected Pea Shooter E trap to execute")
	}
	if !c.executeActorSkill(room, 101, 10000033, 10, 201, 650, 500, now+400) {
		t.Fatalf("expected Pea Shooter R bomb to execute")
	}
	if _, hasBomb := bs.States[201].ActiveBuffs[307401]; !hasBomb {
		t.Fatalf("expected R cherry bomb buff 307401 on target 201")
	}
}
