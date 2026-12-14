package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestWukongDispatch_EDashCounterEmpowerSweepSpaceBlinkAndRSlam(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("wukong-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000036)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000036)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 884, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3100, 1, 10000036, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 884, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. E (310201): Dash + empower (310111) + counter shield (310204 -> 310223 on skill damage)
	if !c.executeActorSkill(room, 101, 10000036, 1, 0, 884, 500, now) {
		t.Fatalf("expected Wukong E to execute")
	}
	if b, ok := bs.States[101].ActiveBuffs[9001]; !ok || b.TemplateID != 310111 {
		t.Fatalf("expected empower buff 310111 (InstID 9001) after E, got %+v", b)
	}
	// Simulate skill damage hitting Wukong -> grants 25% timed shield (310223)
	cnt := beh.OnTakeDamage(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000036, Camp: 1, PosX: 884, PosY: 500, Config: game.GetTankConfig(10000036),
	}, 201, 200, true)
	c.dispatchActionResult(room, 101, 10000036, 0, cnt)
	if bs.States[101].Shield <= 0 {
		t.Fatalf("expected counter-shield after taking skill damage, got Shield=%d", bs.States[101].Shield)
	}

	// 2. Empowered basic sweep (310121) -> real HP loss on enemy 201 + lifesteal + Slot 0 cooldown
	roomMgr.SetMemberPos(room.ID, 101, 800, 500)
	hp201Before := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000036, 0, 0, 884, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wukong empowered basic sweep to execute")
	}
	time.Sleep(80 * time.Millisecond)
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected empowered sweep 310121 to damage enemy 201 from %d, got %d", hp201Before, bs.States[201].HP)
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 cooldown after empowered basic sweep")
	}

	// 3. Space (310301): Blink 264px + IsMoveLocked + 700ms vanish immune + real landing AOE damage
	roomMgr.SetMemberPos(room.ID, 101, 620, 500)
	hp201BeforeSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000036, 2, 0, 884, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wukong Space to execute")
	}
	if !beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected Wukong IsMoveLocked=true during Space vanish")
	}
	if bs.States[101].DamageImmuneUntil <= time.Now().UnixMilli() {
		t.Fatalf("expected Space vanish to grant 700ms damage immune")
	}
	time.Sleep(800 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeSp {
		t.Fatalf("expected Space landing 310301 to damage enemy 201 from %d, got %d", hp201BeforeSp, bs.States[201].HP)
	}

	// 4. R (310401): 100ms windup (IsMoveLocked=true) -> 216px slam real HP loss + empower
	hp201BeforeR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000036, 10, 0, 884, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wukong R to execute")
	}
	if !beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli() + 20) {
		t.Fatalf("expected Wukong IsMoveLocked=true during R windup")
	}
	time.Sleep(200 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeR {
		t.Fatalf("expected R slam 310401 to damage enemy 201 from %d, got %d", hp201BeforeR, bs.States[201].HP)
	}
}

func TestWukongDispatch_EmpowerWireSwapKeepsSlot0CDAndDeathRevert(t *testing.T) {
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

	room := roomMgr.CreateRoom("wukong-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000036)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000036)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3100, 1, 10000036, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000036, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000036, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000036),
	}))
	cap.drain()

	// 1. Fire Slot 0 -> puts BasicFireCooldownMS on Slot 0; instant spam rejected.
	if !c.executeActorSkill(room, 101, 10000036, 0, 0, 700, 500, now) {
		t.Fatalf("expected Wukong basic shot #1")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on cooldown after basic shot")
	}
	if c.executeActorSkill(room, 101, 10000036, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay Slot 0 spam to fail")
	}
	cap.drain()

	// 2. Cast E while Slot 0 is STILL on CD -> wire 1579 swaps slot 0 -> 310121 preserving live Slot 0 CD!
	if !c.executeActorSkill(room, 101, 10000036, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wukong E cast")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 310121 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+100) {
		t.Fatalf("expected E wire 1579 swap -> 310121 preserving live Slot 0 CD, got %+v", swaps)
	}
	// Attempting empowered basic while Slot 0 CD is still active must fail!
	if c.executeActorSkill(room, 101, 10000036, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected empowered basic attack while Slot 0 still on CD to fail")
	}

	// 3. Death while empowered swaps slot 0 back to 310100 preserving Slot 0 CD.
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000036, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 201, 9999, true)
	c.dispatchActionResult(room, 101, 10000036, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 310100 {
		t.Fatalf("expected death while empowered to emit wire 1579 revert -> 310100, got %+v", swaps)
	}
}
