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

func TestPeaShooterDispatch_GatlingToggleAndDeathSwapPreservesCooldown(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(101, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("pea-cd-test", 1, 1, 1, 0, 101, nil)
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
	bs.SetMemberMP(101, 100, 200, 0, 0)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000033, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000033}))
	cap.drain()

	// 1. Toggle Gatling ON -> server gets 20s CD on slot 2; wire 1579 swaps slot 0->307321 & slot 2->307311 keeping server CD.
	if !c.executeActorSkill(room, 101, 10000033, 2, 0, 500, 500, now) {
		t.Fatalf("expected Gatling ON to succeed")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 2 || swaps[0].SkillID != 307321 || swaps[1].SkillID != 307311 || swaps[1].EndTimeMS != 0 {
		t.Fatalf("expected wire 1579 swaps -> 307321 / 307311 (0ms toggle CD), got %+v", swaps)
	}
	if cds := bs.GetActiveCooldowns(101, now); cds[2] <= now+15000 {
		t.Fatalf("expected server slot 2 20s cooldown while Gatling is ON, got %v", cds)
	}

	// 2. Toggle Gatling OFF -> wire 1579 reverts slots 0 & 2 preserving ~20s Space CD and blocks immediate Space recast.
	if !c.executeActorSkill(room, 101, 10000033, 2, 0, 500, 500, now+100) {
		t.Fatalf("expected Gatling OFF to succeed despite 20s server CD")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterOff := time.Now().UnixMilli()
	if len(swaps) != 2 || swaps[0].SkillID != 307100 || swaps[1].SkillID != 307301 || swaps[1].EndTimeMS <= uint64(afterOff+15000) {
		t.Fatalf("expected wire 1579 revert -> 307100 / 307301 keeping >15s CD, got %+v", swaps)
	}
	if c.executeActorSkill(room, 101, 10000033, 2, 0, 500, 500, afterOff+20) {
		t.Fatalf("expected Space recast immediately after Gatling OFF to be blocked by cooldown")
	}

	// 3. Death while Gatling ON -> swaps slots 0 & 2 back preserving remaining Space CD.
	bs.ClearSlotCooldown(101, 2)
	if !c.executeActorSkill(room, 101, 10000033, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Gatling ON to succeed")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000033, Killed: true}, 201, 9999, true)
	c.dispatchActionResult(room, 101, 10000033, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 2 || swaps[0].SkillID != 307100 || swaps[1].SkillID != 307301 || swaps[1].EndTimeMS <= uint64(time.Now().UnixMilli()+15000) {
		t.Fatalf("expected death during Gatling to revert -> 307100 / 307301 keeping Space CD, got %+v", swaps)
	}
}
