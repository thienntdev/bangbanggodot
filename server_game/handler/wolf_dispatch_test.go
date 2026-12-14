package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestWolfDispatch_PassiveBasicDmgReduceEDashImpactSpaceTauntAndR(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("wolf-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000040)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000040)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 4275, 1, 10000040, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// Wall along X=580 between Wolf (500,500) and targets: Wolf E must cross walls and collide with FIRST target only.
	bs.Walls = []game.WallRect{{Left: 575, Top: 440, Right: 595, Bottom: 560}}
	bs.MoveWalls = bs.Walls

	// 1. OnSpawn + OnSpawnResult grants 314101..314104; 314101 reduces basic damage taken at low HP
	spCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000040, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000040),
	}
	beh.OnSpawn(spCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000040, 0, sb.OnSpawnResult(spCtx))
	}
	if _, ok := bs.States[101].ActiveBuffs[314101]; !ok {
		t.Fatalf("expected passive buff 314101 on spawn")
	}
	bs.States[101].HP = 2137 // ~50% missing HP -> -30% basic damage taken
	if mod := game.AttrBonusLocked(bs.States[101], now, game.AttrBasicDmgTaken); mod >= -0.25 {
		t.Fatalf("expected 314101 AttrBasicDmgTaken <= -0.25 at 50%% HP, got %f", mod)
	}

	// 2. E (314201) crosses wall, stops on FIRST enemy 201 (650,500) without passing through to enemy 202 (740,500)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 202, 740, 500)
	bs.AddMember(202, 3000, 2, 10000001, 740, 500)

	hp201BeforeE := bs.States[201].HP
	hp202BeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000040, 1, 0, 860, 500, now) {
		t.Fatalf("expected Wolf E to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201BeforeE {
		t.Fatalf("expected Wolf E DashImpact to cross wall and damage first enemy 201 from %d, got %d", hp201BeforeE, bs.States[201].HP)
	}
	if bs.States[202].HP != hp202BeforeE {
		t.Fatalf("expected Wolf E NOT to pass through or damage second enemy 202 (%d -> %d)", hp202BeforeE, bs.States[202].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[314212]; !ok {
		t.Fatalf("expected Wolf E slow 314212 on enemy 201")
	}
	// Wolf stops at impact point rather than dashing full 360px past 201
	wolfXAfterE, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if wolfXAfterE >= 690 {
		t.Fatalf("expected Wolf to stop on first target collision instead of dashing past 690, got X=%d", wolfXAfterE)
	}

	// 2b. E also collides with first combat monster (bs.NPCs) and SkipOnMiss deals 0 when missing
	delete(bs.States[101].Cooldowns, 1)
	roomMgr.SetMemberPos(room.ID, 101, 500, 1000)
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*game.MapNPC)
	}
	bs.NPCs[5001] = &game.MapNPC{
		ID: 5001, Template: 2543, Type: 6, PvpKind: "lane_creep", Camp: 2, X: 640, Y: 1000, Alive: true,
		HP: 1200, MaxHP: 1200, Speed: 160, Attack: 60, AlertRange: 192, FireIntervalMS: 600,
	}
	// Put another enemy behind monster 5001
	roomMgr.SetMemberPos(room.ID, 202, 740, 1000)
	hp202BeforeMonsterE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000040, 1, 0, 860, 1000, time.Now().UnixMilli()) {
		t.Fatalf("expected Wolf E vs monster to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
	}
	if bs.NPCs[5001].HP >= 1200 {
		t.Fatalf("expected Wolf E to collide with and damage monster 5001, got HP=%d", bs.NPCs[5001].HP)
	}
	if bs.States[202].HP != hp202BeforeMonsterE {
		t.Fatalf("expected Wolf E to stop on monster 5001 without hitting 202 behind (%d -> %d)", hp202BeforeMonsterE, bs.States[202].HP)
	}

	// Missed E at empty lane deals no damage (SkipOnMiss)
	delete(bs.States[101].Cooldowns, 1)
	roomMgr.SetMemberPos(room.ID, 101, 500, 1500)
	roomMgr.SetMemberPos(room.ID, 202, 930, 1500)
	hp202BeforeMiss := bs.States[202].HP
	c.executeActorSkill(room, 101, 10000040, 1, 0, 860, 1500, time.Now().UnixMilli())
	for i := 0; i < 12; i++ {
		time.Sleep(65 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[202].HP != hp202BeforeMiss {
		t.Fatalf("expected missed Wolf E (SkipOnMiss) to deal 0 dmg to 202, got %d -> %d", hp202BeforeMiss, bs.States[202].HP)
	}

	// 3. Space (314301) 3s taunt forces both enemy tank (201) and combat monster (5002) to walk in and basic-attack Wolf
	roomMgr.SetMemberPos(room.ID, 101, 600, 500)
	roomMgr.SetMemberPos(room.ID, 201, 740, 500) // 140px away (> 72px stop distance, <= 192px Space radius)
	bs.NPCs[5002] = &game.MapNPC{
		ID: 5002, Template: 2543, Type: 6, PvpKind: "lane_creep", Camp: 2, X: 600, Y: 630, Alive: true,
		HP: 1200, MaxHP: 1200, Speed: 160, Attack: 75, AlertRange: 192, FireIntervalMS: 500,
	}
	hp201BeforeSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000040, 2, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wolf Space to execute")
	}
	if bs.States[201].HP >= hp201BeforeSp {
		t.Fatalf("expected Wolf Space to damage enemy 201 from %d, got %d", hp201BeforeSp, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[314303]; !ok {
		t.Fatalf("expected Wolf Space taunt 314303 on enemy 201")
	}
	if bs.NPCs[5002].TauntCasterID != 101 {
		t.Fatalf("expected Wolf Space to taunt monster 5002, got %+v", bs.NPCs[5002])
	}
	// Taunted enemy manual skill is blocked
	if c.executeActorSkill(room, 201, 10000001, 1, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected taunted enemy 201 manual E cast to be blocked")
	}
	bs.States[101].HP = bs.States[101].MaxHP
	wolfHPBeforeTaunt := bs.States[101].HP
	for i := 0; i < 6; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[101].HP >= wolfHPBeforeTaunt {
		t.Fatalf("expected taunted enemy/monster basic attacks to damage Wolf from %d, got %d", wolfHPBeforeTaunt, bs.States[101].HP)
	}
	e201X, _ := roomMgr.GetMemberPosAt(room.ID, 201, time.Now().UnixMilli())
	if e201X >= 740 {
		t.Fatalf("expected taunted enemy 201 to walk closer toward Wolf (600,500), stayed at X=%d", e201X)
	}

	// 4. R (314401) deals 1.0x physical + 5% own missing HP + 5% target current HP true
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	hp201BeforeR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000040, 10, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wolf R to execute")
	}
	if bs.States[201].HP >= hp201BeforeR {
		t.Fatalf("expected Wolf R to damage enemy 201 from %d, got %d", hp201BeforeR, bs.States[201].HP)
	}
}
