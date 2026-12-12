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

	// 2. E (314201) dash stops on mid-dash impact with enemy 201 (650,500) + deals real HP loss + slow 314212
	hp201BeforeE := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000040, 1, 0, 860, 500, now) {
		t.Fatalf("expected Wolf E to execute")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201BeforeE {
		t.Fatalf("expected Wolf E DashImpact to damage enemy 201 from %d, got %d", hp201BeforeE, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[314212]; !ok {
		t.Fatalf("expected Wolf E slow 314212 on enemy 201")
	}

	// 3. Space (314301) taunt + 2.68x physical + 10% own missing HP + 5% target current HP true
	roomMgr.SetMemberPos(room.ID, 101, 600, 500)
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

	// 4. R (314401) deals 1.0x physical + 5% own missing HP + 5% target current HP true
	hp201BeforeR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000040, 10, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wolf R to execute")
	}
	if bs.States[201].HP >= hp201BeforeR {
		t.Fatalf("expected Wolf R to damage enemy 201 from %d, got %d", hp201BeforeR, bs.States[201].HP)
	}
}
