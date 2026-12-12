package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestGiongDispatch_BambooFalloffEPierceSpaceInterceptAndCCInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("giong-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000043)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000043)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 772, 500) // 72px away from 201

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2425, 1, 10000043, 500, 500)
	bs.AddMember(201, 5000, 2, 10000001, 700, 500)
	bs.AddMember(202, 5000, 2, 10000001, 772, 500)
	bs.Walls = []game.WallRect{{Left: 580, Top: 450, Right: 610, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000043, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000043, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000043),
		}))
	}
	if _, ok := bs.States[101].ActiveBuffs[317101]; !ok {
		t.Fatalf("expected passive 317101 on spawn")
	}

	// 1. E (317201) pierces wall [580..610] and hits both 201 & 202, applying stun 317211.
	hp201PreE := bs.States[201].HP
	hp202PreE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000043, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thanh Giong E to execute")
	}
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreE || bs.States[202].HP >= hp202PreE {
		t.Fatalf("expected ThroughWalls piercing E to damage 201 & 202 behind wall")
	}
	if _, ok := bs.States[201].ActiveBuffs[317211]; !ok {
		t.Fatalf("expected stun 317211 on 201")
	}

	// Remove wall for basic 3rd shot & Space tests.
	bs.Walls = nil
	// Clear stun on 201 & reset HP to 5000 for clean falloff comparison.
	bs.States[201].HP = 5000
	bs.States[202].HP = 5000

	// 2. 3-shot basic cycle: shot 1 & 2 hit 201; shot 3 (317102) explodes at 201 (2.5x) and splashes 202 at 72px (1.875x).
	for s := 1; s <= 2; s++ {
		bs.ClearSlotCooldown(101, 0)
		c.executeActorSkill(room, 101, 10000043, 0, 201, 700, 500, time.Now().UnixMilli())
		for i := 0; i < 6; i++ {
			time.Sleep(50 * time.Millisecond)
			c.processTick(room)
		}
	}
	hp201PreB3 := bs.States[201].HP
	hp202PreB3 := bs.States[202].HP
	bs.ClearSlotCooldown(101, 0)
	c.executeActorSkill(room, 101, 10000043, 0, 201, 700, 500, time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	loss201 := hp201PreB3 - bs.States[201].HP
	loss202 := hp202PreB3 - bs.States[202].HP
	if loss201 <= 0 || loss202 <= 0 || loss201 <= loss202 {
		t.Fatalf("expected 3rd shot bamboo center 201 (%d loss) > 72px splash 202 (%d loss)", loss201, loss202)
	}

	// 3. Space (317301): CC during 1000ms windup interrupts and refunds cooldown to 6000ms.
	if !c.executeActorSkill(room, 101, 10000043, 2, 202, 772, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space to start 1000ms windup")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 305402, InstID: 305402, Stacks: 1, DurationMS: 400}, 201, time.Now().UnixMilli())
	c.processTick(room)
	cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli())
	remCD := cds[2] - time.Now().UnixMilli()
	if remCD <= 0 || remCD > 6500 {
		t.Fatalf("expected interrupted Space cooldown refunded to <=6000ms, got rem=%dms", remCD)
	}

	// 4. Space (317301) locking 202 behind blocker 201 (at 700,500) is intercepted by 201 and deals 20% missing HP true damage!
	bs.ClearSlotCooldown(101, 2)
	delete(bs.States[101].ActiveBuffs, 305402)
	bs.States[201].HP = 2500 // 2500 missing HP -> extra 500 true damage
	bs.States[202].HP = 5000
	if !c.executeActorSkill(room, 101, 10000043, 2, 202, 772, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space to lock 202")
	}
	hp201PreSp := bs.States[201].HP
	hp202PreSp := bs.States[202].HP
	for i := 0; i < 32; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreSp || bs.States[202].HP >= hp202PreSp {
		t.Fatalf("expected Space homing missile intercepted by 201 to blast both 201 (%d->%d) and 202 (%d->%d)", hp201PreSp, bs.States[201].HP, hp202PreSp, bs.States[202].HP)
	}
}
