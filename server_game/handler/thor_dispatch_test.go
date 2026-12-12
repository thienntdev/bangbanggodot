package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestThorDispatch_EChainBouncePassiveTrueStunSpaceFieldAndRStrike(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("thor-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000039)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000039)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 850, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2375, 1, 10000039, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.AddMember(202, 3000, 2, 10000001, 850, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. OnSpawn + OnSpawnResult grants 313101 & 2 E charges
	spCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000039, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000039),
	}
	beh.OnSpawn(spCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000039, 0, sb.OnSpawnResult(spCtx))
	}
	if _, ok := bs.States[101].ActiveBuffs[313101]; !ok {
		t.Fatalf("expected passive buff 313101 on spawn")
	}

	// 2. E (313201) hits 201 and chains 313211 to 202 -> both lose HP & gain 313131 charge
	hp201Before := bs.States[201].HP
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000039, 1, 201, 650, 500, now) {
		t.Fatalf("expected Thor E to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Before || bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Thor E + 313211 chain bounce to damage both 201 (%d->%d) and 202 (%d->%d)",
			hp201Before, bs.States[201].HP, hp202Before, bs.States[202].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[313131]; !ok {
		t.Fatalf("expected 313131 charge stack on 201 after E hit")
	}

	// 3. R (313401) at (650,500) -> 600ms delay -> 2.29x energy + 3% MaxHP true + 313412 stun + 2nd charge 313132
	hp201BeforeR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000039, 10, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor R to execute")
	}
	time.Sleep(700 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeR {
		t.Fatalf("expected Thor R to damage enemy 201 from %d, got %d", hp201BeforeR, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[313412]; !ok {
		t.Fatalf("expected R stun 313412 on enemy 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[313132]; !ok {
		t.Fatalf("expected 313132 (2nd charge stack) on enemy 201 after R hit")
	}

	// 4. Space (313301) -> 150ms windup -> hammer impacts 201 mid-flight -> 192px 1.7x + 313302 field -> 3rd charge stack triggers 313133 stun (1.5s) + 313121 immune
	hp201BeforeSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000039, 2, 0, 850, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor Space to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201BeforeSp {
		t.Fatalf("expected Thor Space landing to damage enemy 201 from %d, got %d", hp201BeforeSp, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[313133]; !ok {
		t.Fatalf("expected 3rd charge stack to trigger 313133 stun on enemy 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[313121]; !ok {
		t.Fatalf("expected 313121 charge-immune buff on enemy 201")
	}
}
