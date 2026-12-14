package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestHulkDispatch_PassiveHealModELeapSpaceTakeBasicAndR(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("hulk-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000034)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000034)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 4475, 1, 10000034, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. Spawn buffs 308101 & 308102 + AttrHealMod scaling on missing HP
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000034, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000034, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000034),
		}))
	}
	if _, ok := bs.States[101].ActiveBuffs[308102]; !ok {
		t.Fatalf("expected passive heal-scale buff 308102 on Hulk")
	}
	bs.States[101].HP = 2237 // ~50% missing HP => +25% heal mod
	baseHeal := int32(268) // 4475 * 0.06
	_, actualHeal, ok := bs.HealMaxHPPct(101, 0.06, now)
	if !ok || actualHeal <= baseHeal {
		t.Fatalf("expected 308102 to boost 6%% heal above base %d, got %d", baseHeal, actualHeal)
	}

	// 2. R (308401) deals real physical damage & applies 308402 + 308403 on enemy 201
	hp201Before := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000034, 10, 0, 500, 500, now) {
		t.Fatalf("expected Hulk R to execute")
	}
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected Hulk R to reduce enemy HP from %d, got %d", hp201Before, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[308402]; !ok {
		t.Fatalf("expected R slow 308402 on enemy 201")
	}

	// 3. Space (308601) -> taking basic damage triggers heal, CD reduction, and 308631/308641 multi-stacking; 308603 halves CC duration
	if !c.executeActorSkill(room, 101, 10000034, 2, 0, 500, 500, now) {
		t.Fatalf("expected Hulk Space to execute")
	}
	// Verify 308603 halves CC duration (1000ms stun -> 500ms)
	if applied, dur, _ := bs.ApplyBuff(game.BuffEvent{
		TargetID: 101, TemplateID: 308512, InstID: 308512, Stacks: 1, DurationMS: 1000,
	}, 201, now); !applied || dur != 500 {
		t.Fatalf("expected 308603 to halve CC duration 1000ms -> 500ms, got applied=%v dur=%d", applied, dur)
	}
	hpBeforeTake := bs.States[101].HP
	for i := 0; i < 2; i++ {
		res := beh.OnTakeDamage(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000034, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000034),
		}, 201, 200, false)
		c.dispatchActionResult(room, 101, 10000034, 0, res)
	}
	if bs.States[101].HP <= hpBeforeTake {
		t.Fatalf("expected Space rage OnTakeDamage(basic) to heal Hulk from %d, got %d", hpBeforeTake, bs.States[101].HP)
	}
	if b31, ok := bs.States[101].ActiveBuffs[308631]; !ok || b31.Stacks != 2 {
		t.Fatalf("expected 308631 to stack to 2 after 2 basic hits, got %+v", b31)
	}
	// Verify 308604 periodic heal via bs.Tick (single heal, no double-heal)
	hpBeforeHoT := bs.States[101].HP
	time.Sleep(1050 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	})
	if bs.States[101].HP <= hpBeforeHoT {
		t.Fatalf("expected 308604 periodic HoT on bs.Tick(+1050ms), HP stayed %d", bs.States[101].HP)
	}

	// 4. E (308501) jump -> after 100ms + 500ms deals real AOE damage & stuns enemy 201
	hp201BeforeE := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulk E to execute")
	}
	time.Sleep(700 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeE {
		t.Fatalf("expected Hulk E landing to damage enemy 201 from %d, got %d", hp201BeforeE, bs.States[201].HP)
	}
}

func TestHulkDispatch_ECannotLandInTurretBasePropsWater_CanLandOnEnemyTankAndMonster(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test-hulk-e",
	}

	room := roomMgr.CreateRoom("hulk-e-obstacles", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000034)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000034)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 36, Top: 36, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4475, 1, 10000034, 400, 500)
	bs.AddMember(201, 5000, 2, 10000001, 600, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	bs.NPCs = map[uint32]*game.MapNPC{
		// Row of crates at Y=800
		10001: {ID: 234881025, Template: 2003, X: 536, Y: 800, HP: 200, MaxHP: 200, Width: 72, Height: 72, Type: 1, Alive: true},
		10002: {ID: 234881026, Template: 2003, X: 608, Y: 800, HP: 200, MaxHP: 200, Width: 72, Height: 72, Type: 1, Alive: true},
		// Enemy turret at Y=1000
		10003: {ID: 234881027, Template: 403, X: 600, Y: 1000, HP: 3600, MaxHP: 3600, Camp: 2, Width: 72, Height: 72, Type: 4, Alive: true},
		// Enemy base at Y=1200
		10004: {ID: 234881028, Template: 400, X: 650, Y: 1200, HP: 24000, MaxHP: 24000, Camp: 2, Width: 144, Height: 96, Type: 3, Alive: true},
		// Combat monster (lane_creep / robot) at Y=1400
		10005: {ID: (uint32(5) << 26) | 1, Template: 2100, X: 600, Y: 1400, HP: 1800, MaxHP: 1800, Camp: 2, Width: 64, Height: 64, Type: 5, PvpKind: "robo", Alive: true},
	}
	room.Battle = bs
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000034, Camp: 1, PosX: 400, PosY: 500, Config: game.GetTankConfig(10000034)})

	// 1. Leap directly onto enemy tank 201 at (600, 500): allowed!
	roomMgr.SetMemberPos(room.ID, 101, 400, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Hulk E onto enemy tank to execute")
	}
	time.Sleep(800 * time.Millisecond)
	px, py := roomMgr.GetMemberPos(room.ID, 101)
	if px != 600 || py != 500 {
		t.Fatalf("expected Hulk E to jump directly onto enemy tank (600,500), landed at (%d,%d)", px, py)
	}

	// 2. Leap onto combat monster at (600, 1400): allowed & damages monster!
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 400, 1400)
	mobHPBefore := bs.NPCs[10005].HP
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 600, 1400, time.Now().UnixMilli()) {
		t.Fatal("expected Hulk E onto monster to execute")
	}
	time.Sleep(800 * time.Millisecond)
	px, py = roomMgr.GetMemberPos(room.ID, 101)
	if px != 600 || py != 1400 {
		t.Fatalf("expected Hulk E to land directly on monster (600,1400), got (%d,%d)", px, py)
	}
	if bs.NPCs[10005].HP >= mobHPBefore {
		t.Fatalf("expected Hulk E landing to damage monster, HP stayed %d", mobHPBefore)
	}

	// 3. Leap into crate row at Y=800 -> stops in front at X = 536-36-36 = 464 (clear of crates!)
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 350, 800)
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 600, 800, time.Now().UnixMilli()) {
		t.Fatal("expected Hulk E toward crate row to execute")
	}
	time.Sleep(800 * time.Millisecond)
	px, py = roomMgr.GetMemberPos(room.ID, 101)
	if px != 464 || py != 800 {
		t.Fatalf("expected Hulk E into crate row to stop at (464,800), got (%d,%d)", px, py)
	}

	// 4. Leap into turret at (600, 1000) -> stops in front at 600-36-36 = 528
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 400, 1000)
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 600, 1000, time.Now().UnixMilli()) {
		t.Fatal("expected Hulk E toward turret to execute")
	}
	time.Sleep(800 * time.Millisecond)
	px, py = roomMgr.GetMemberPos(room.ID, 101)
	if px != 528 || py != 1000 {
		t.Fatalf("expected Hulk E into turret to stop at (528,1000), got (%d,%d)", px, py)
	}

	// 5. Leap into base at (650, 1200) -> stops in front at 650-72-36 = 542
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 400, 1200)
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 650, 1200, time.Now().UnixMilli()) {
		t.Fatal("expected Hulk E toward base to execute")
	}
	time.Sleep(800 * time.Millisecond)
	px, py = roomMgr.GetMemberPos(room.ID, 101)
	if px != 542 || py != 1200 {
		t.Fatalf("expected Hulk E into base to stop at (542,1200), got (%d,%d)", px, py)
	}

	// 6. Dynamic water wall spawned in front blocks leaping over it
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 400, 650)
	bs.AddDynamicWaterWallOwned(201, 520, 650, 72, 4000, time.Now().UnixMilli())
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 700, 650, time.Now().UnixMilli()) {
		t.Fatal("expected Hulk E toward dynamic water wall to execute")
	}
	time.Sleep(800 * time.Millisecond)
	px, py = roomMgr.GetMemberPos(room.ID, 101)
	if px >= 520-36 {
		t.Fatalf("expected Hulk E NOT to cross active dynamic water wall [484..556], landed at (%d,%d)", px, py)
	}
}
