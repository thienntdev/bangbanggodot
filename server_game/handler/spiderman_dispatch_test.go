package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSpiderManDispatch_RChargesAndEDash(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("spider-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000008)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000008)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2500, 1, 10000008, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Spawn passives 303101, 303102
	spRes := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000008})
	c.dispatchActionResult(room, 101, 10000008, 0, spRes)
	if _, ok := bs.States[101].ActiveBuffs[303101]; !ok {
		t.Fatalf("expected Spider Man passive 303101 on spawn")
	}

	// Space (slot 2) opens field and applies 303303/303305 + 0.30x damage
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000008, 2, 0, 500, 500, now) {
		t.Fatalf("expected Spider Man Space (slot 2) to execute")
	}
	if !bs.IsSlotOnCooldown(101, 2, now+100) {
		t.Fatalf("expected Space slot 2 to be on cooldown")
	}

	// R (slot 10) must execute cleanly from InitMemberBehavior (rCount=3) and empower basic
	if !c.executeActorSkill(room, 101, 10000008, 10, 0, 800, 500, now+100) {
		t.Fatalf("expected Spider Man R (slot 10) to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[303113]; !ok {
		t.Fatalf("expected empowered basic buff 303113 after R")
	}

	// Enhanced basic (slot 0) after basicLock (250ms) executes cleanly
	time.Sleep(260 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000008, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Spider Man enhanced basic (slot 0) to execute")
	}

	// E (slot 1) dashes through enemy at (650,500) and deals energy damage
	if !c.executeActorSkill(room, 101, 10000008, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Spider Man E (slot 1) to execute")
	}
	if bs.States[201].HP >= 3000 {
		t.Fatalf("expected Spider Man E dash to damage enemy 201, HP=%d", bs.States[201].HP)
	}
}
