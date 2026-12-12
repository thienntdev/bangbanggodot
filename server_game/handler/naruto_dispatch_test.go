package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestNarutoDispatch_MPDrainE4thTrueDmgSpaceVortexAndRDashImpact(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("naruto-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000044)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000044)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 950, 500) // far target (not hit at t=0 of R)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2575, 1, 10000044, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 700, 500)
	bs.AddMember(202, 6000, 2, 10000001, 950, 500)
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	bs.States[201].MP, bs.States[201].MaxMP = 80, 100
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000044, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000044, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000044),
		}))
	}

	// 1. Basic attack drains 5 MP from 201 and deals real HP loss (physical + 5 true dmg).
	hp201Pre := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000044, 0, 201, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto basic attack to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Pre {
		t.Fatalf("expected basic attack to damage 201, HP stayed %d", bs.States[201].HP)
	}
	if bs.States[201].MP != 75 {
		t.Fatalf("expected basic attack to drain 5 MP from 201 (80->75), got %d", bs.States[201].MP)
	}

	// 2. E (318201): 4 ThroughWalls clone shots hitting 201 -> 4th hit stuns 318216 & deals 10% MaxHP (600) true damage!
	bs.Walls = []game.WallRect{{Left: 580, Top: 450, Right: 610, Bottom: 550}}
	if !c.executeActorSkill(room, 101, 10000044, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto E to execute")
	}
	var hpBefore4th int32
	for s := 1; s <= 4; s++ {
		if s == 4 {
			hpBefore4th = bs.States[201].HP
		}
		bs.ClearSlotCooldown(101, 0)
		if !c.executeActorSkill(room, 101, 10000044, 0, 201, 700, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected clone shot %d to execute", s)
		}
		for i := 0; i < 8; i++ {
			time.Sleep(45 * time.Millisecond)
			c.processTick(room)
		}
	}
	if _, ok := bs.States[201].ActiveBuffs[318216]; !ok {
		t.Fatalf("expected stun 318216 on 4th clone hit")
	}
	if hpBefore4th-bs.States[201].HP < 600 {
		t.Fatalf("expected 4th clone hit to include 10%% MaxHP (600) true damage, lost %d", hpBefore4th-bs.States[201].HP)
	}

	// 3. Space (318301): CC during 500ms windup interrupts & refunds CD to 5000ms.
	bs.Walls = nil
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	if !c.executeActorSkill(room, 101, 10000044, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space to start 500ms windup")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 305402, InstID: 305402, Stacks: 1, DurationMS: 300}, 201, time.Now().UnixMilli())
	c.processTick(room)
	remCD := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2] - time.Now().UnixMilli()
	if remCD <= 0 || remCD > 5500 {
		t.Fatalf("expected interrupted Space cooldown refunded to <=5000ms, got %dms", remCD)
	}

	// 4. R (318401): real-time dash from (500,500) -> t=0 does NOT hit 201 at (700,500); stops at impact, damages 201, recoils backward!
	delete(bs.States[101].ActiveBuffs, 305402)
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	hp201PreR := bs.States[201].HP
	hp202PreR := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000044, 10, 0, 980, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto R dash to execute")
	}
	if bs.States[201].HP != hp201PreR {
		t.Fatalf("expected t=0 of R dash NOT to damage 201 at 200px away, HP %d -> %d", hp201PreR, bs.States[201].HP)
	}
	for i := 0; i < 12; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreR {
		t.Fatalf("expected R DashImpact to damage 201 upon collision")
	}
	if bs.States[202].HP != hp202PreR {
		t.Fatalf("expected R DashImpact to stop at 201 and NOT damage 202 at (950,500)")
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX >= 680 {
		t.Fatalf("expected Naruto to recoil backward after R impact, got X=%d", curX)
	}
}
