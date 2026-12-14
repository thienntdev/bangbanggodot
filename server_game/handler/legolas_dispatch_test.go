package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestLegolasDispatch_BasicThroughWallsMarksEPushSpaceRootAndRInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("legolas-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000041)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000041)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 595)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2275, 1, 10000041, 500, 500)
	bs.AddMember(201, 5000, 2, 10000001, 650, 500)
	bs.AddMember(202, 5000, 2, 10000001, 650, 595)
	bs.Walls = []game.WallRect{{Left: 560, Top: 450, Right: 590, Bottom: 560}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000041, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000041, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000041),
		}))
	}
	// 1. Basic attack 315100 shoots ThroughWalls (wall at X=560..590) -> hits 201, deals HP loss, grants 315101 + 315121.
	hp201Before := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000041, 0, 201, 650, 500, now) {
		t.Fatalf("expected Legolas basic attack to execute")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected ThroughWalls basic attack to damage 201 behind wall, HP stayed %d", bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[315101]; !ok {
		t.Fatalf("expected 1-stack mark 315101 on 201")
	}
	if _, ok := bs.States[101].ActiveBuffs[315121]; !ok {
		t.Fatalf("expected self speed buff 315121 on 101")
	}

	// 1b. Basic attack aimed short BEFORE the wall (destX=540, wall=560..590) still flies full 580px through wall to hit 201.
	bs.ClearSlotCooldown(101, 0)
	hp201BeforeShortAim := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000041, 0, 0, 540, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected short-aimed Legolas basic attack to execute")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201BeforeShortAim {
		t.Fatalf("expected short-aimed ThroughWalls basic attack to cross wall and damage 201, HP stayed %d", bs.States[201].HP)
	}

	// 2. Hit twice more with basic attack to reach 3-stack mark 315103, then E (315201) detonates 3-stack blast after 400ms.
	bs.ClearSlotCooldown(101, 0)
	c.executeActorSkill(room, 101, 10000041, 0, 201, 650, 500, time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	bs.ClearSlotCooldown(101, 0)
	c.executeActorSkill(room, 101, 10000041, 0, 201, 650, 500, time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[315103]; !ok {
		t.Fatalf("expected 3-stack mark 315103 on 201")
	}

	// Fire E1 -> pierces through wall, applies 315203, schedules 400ms mark_blast.
	hp201PreE := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000041, 1, 201, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Legolas E1 to execute")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreE {
		t.Fatalf("expected E1 direct damage on 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[315203]; !ok {
		t.Fatalf("expected E mark 315203 on 201 after E1")
	}
	// Wait for 400ms mark_blast to explode and damage 201 + 202 (within 144px).
	hp202PreBlast := bs.States[202].HP
	for i := 0; i < 8; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[202].HP >= hp202PreBlast {
		t.Fatalf("expected 3-stack mark blast 315104 to damage nearby 202, HP stayed %d", bs.States[202].HP)
	}

	// Move 101 to (500, 600) after E2 starts or fire E2 from (500, 500) -> 201 at (650, 500):
	// Second E hit pushes ONLY 201 away from (500, 500) to X > 700, NOT 202.
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000041, 1, 201, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Legolas E2 to execute")
	}
	for i := 0; i < 10; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	x201, _ := roomMgr.GetMemberPosAt(room.ID, 201, time.Now().UnixMilli())
	x202, _ := roomMgr.GetMemberPosAt(room.ID, 202, time.Now().UnixMilli())
	if x201 <= 680 {
		t.Fatalf("expected second E hit to push 201 forward away from (500,500), got X=%d", x201)
	}
	if x202 != 650 {
		t.Fatalf("expected nearby 202 NOT to be pushed by single-target E2 push, got X=%d", x202)
	}

	// 3. Space (315301): hits 201 -> t=0 NO root buff yet; after 200ms root_field starts & roots 201.
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	if !c.executeActorSkill(room, 101, 10000041, 2, 201, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Legolas Space to execute")
	}
	for i := 0; i < 4; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[315305]; ok {
		t.Fatalf("expected Space root 315305 NOT to apply before 200ms root_start delay")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[315305]; !ok {
		t.Fatalf("expected Space root 315305 to apply after 200ms root_start delay")
	}

	// 4. R (315401): 200ms windup interrupted by stun -> cancels rain (no rain damage).
	bs.ClearSlotCooldown(101, 10)
	if !c.executeActorSkill(room, 101, 10000041, 10, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Legolas R to start 200ms windup")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 305402, InstID: 305402, Stacks: 1, DurationMS: 500}, 201, time.Now().UnixMilli()) // stun during 200ms windup
	hp201PreR := bs.States[201].HP
	for i := 0; i < 20; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP != hp201PreR {
		t.Fatalf("expected CC-interrupted R windup NOT to deal rain damage, HP %d -> %d", hp201PreR, bs.States[201].HP)
	}
}
