package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestIchigoDispatch_EChargesMarkSlashAndBankai(t *testing.T) {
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

	// 1. E (slot 1) works from InitMemberBehavior (eCount=3), applies 339210 mark on 201
	if !c.executeActorSkill(room, 101, 10000064, 1, 201, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo E to execute")
	}

	// Trigger stepPending via OnTick after 60ms -> fires 339201 without teleporting yet; then +500ms arrival -> deals 1.25x, marks 201 with 339210, grants 339204/339205/339206
	time.Sleep(60 * time.Millisecond)
	tLaunch := time.Now().UnixMilli()
	launchRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000064, Camp: 1, PosX: 500, PosY: 500}, tLaunch)
	c.dispatchActionResult(room, 101, 10000064, 1, launchRes)
	if len(launchRes.Moves) != 0 {
		t.Fatalf("expected no immediate teleport while 339201 is flying, got %+v", launchRes.Moves)
	}
	stepRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000064, Camp: 1, PosX: 500, PosY: 500}, tLaunch+500)
	c.dispatchActionResult(room, 101, 10000064, 1, stepRes)
	if _, hasMark := bs.States[201].ActiveBuffs[339210]; !hasMark {
		t.Fatalf("expected Death Mark 339210 on enemy 201 after E arrival")
	}
	if _, hasSpd := bs.States[101].ActiveBuffs[339205]; !hasSpd {
		t.Fatalf("expected E speed buff 339205 on Ichigo")
	}

	// Cannot re-cast E on already-marked enemy 201
	if c.executeActorSkill(room, 101, 10000064, 1, 201, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E on already-marked enemy 201 to be blocked")
	}

	// 2. Empowered slash 339121 removes 339210 mark from enemy 201
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	if !c.executeActorSkill(room, 101, 10000064, 0, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected empowered slash 339121 to execute")
	}
	if _, stillMarked := bs.States[201].ActiveBuffs[339210]; stillMarked {
		t.Fatalf("expected Kiếm Áp 339121 to remove Death Mark 339210 from enemy 201")
	}

	// 3. R (slot 10) fires piercing ThroughWalls bullet 339401 (in addition to E's 339201 bullet)
	if !c.executeActorSkill(room, 101, 10000064, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo R to execute")
	}
	foundR := false
	for _, b := range bs.Bullets {
		if b.Template == 339401 {
			foundR = true
			if !b.Piercing || !b.ThroughWalls {
				t.Fatalf("expected Ichigo R bullet Piercing & ThroughWalls, got %+v", b)
			}
		}
	}
	if !foundR {
		t.Fatalf("expected Ichigo R bullet 339401 in bs.Bullets, got %+v", bs.Bullets)
	}

	// 4. Bankai Space (339301 -> 339306) preserves 25s cooldown and requires Airborne target
	if !c.executeActorSkill(room, 101, 10000064, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo Bankai 339301 to execute")
	}
	time.Sleep(60 * time.Millisecond)
	formRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000064, Camp: 1, PosX: 500, PosY: 500}, time.Now().UnixMilli())
	c.dispatchActionResult(room, 101, 10000064, 2, formRes)

	// Without airborne enemy, 339306 must NOT cast
	if c.executeActorSkill(room, 101, 10000064, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo Bankai Space 339306 to require an Airborne enemy")
	}

	// Apply airborne stun (339315) to enemy 201 -> 339306 casts, and slot 2 keeps 25s CD afterward
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 339315, InstID: 339315, Stacks: 1, DurationMS: 1500}, 101, time.Now().UnixMilli())
	if !c.executeActorSkill(room, 101, 10000064, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ichigo Bankai Space 339306 to cast on Airborne enemy 201")
	}
	if !bs.IsSlotOnCooldown(101, 2, time.Now().UnixMilli()) {
		t.Fatalf("expected slot 2 (Space) to keep its 25s cooldown after 339306")
	}
}
