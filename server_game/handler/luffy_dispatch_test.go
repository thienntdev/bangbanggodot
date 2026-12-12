package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestLuffyDispatch_EPushTankCollisionSpace5PunchesAndPassive40PctImmune(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("luffy-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000046)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000046)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 760, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3328, 1, 10000046, 500, 500)
	bs.AddMember(201, 5000, 2, 10000001, 650, 500)
	bs.AddMember(202, 5000, 2, 10000001, 760, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000046, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000046, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000046),
		}))
	}

	// 1. E (320301): pushes 201 (650,500) toward (890,500); collides mid-push with 202 (760,500) -> stuns BOTH 201 & 202 with 320411 and deals collision HP loss!
	hp201Pre := bs.States[201].HP
	hp202Pre := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000046, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Luffy E to execute")
	}
	for i := 0; i < 10; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Pre || bs.States[202].HP >= hp202Pre {
		t.Fatalf("expected E push collision to damage both 201 (%d->%d) and 202 (%d->%d)", hp201Pre, bs.States[201].HP, hp202Pre, bs.States[202].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[320411]; !ok {
		t.Fatalf("expected stun 320411 on 201")
	}
	if _, ok := bs.States[202].ActiveBuffs[320411]; !ok {
		t.Fatalf("expected stun 320411 on collided 202")
	}

	// 2. Space (320201): 5 punches over 1000ms deal HP loss to 201 in cone.
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	hp201PreSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000046, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Luffy Space to execute")
	}
	for i := 0; i < 24; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreSp {
		t.Fatalf("expected Space 5 punches to deal HP loss to 201")
	}

	// 3. Passive (320102 -> 320101): dropping Luffy HP below 40% via real BattleState AOE triggers 3s immunity (320101) & clamps lethal hit to 1 HP!
	bs.States[101].HP = 1500
	posMap := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 650, Y: 500},
	}
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape:       "circle",
		TargetID:    101,
		StartX:      500,
		StartY:      500,
		DestX:       500,
		DestY:       500,
		Radius:      144,
		School:      "true",
		RawOverride: 2000,
	}, posMap, time.Now().UnixMilli())
	if !bs.States[101].Alive || bs.States[101].HP != 1 {
		t.Fatalf("expected Luffy passive to rescue lethal hit dropping below 40%% HP (alive=%v hp=%d)", bs.States[101].Alive, bs.States[101].HP)
	}
	if _, ok := bs.States[101].ActiveBuffs[320101]; !ok {
		t.Fatalf("expected immune buff 320101 on Luffy after dropping below 40%% HP")
	}
	// Subsequent hit within 3s deals 0 damage due to immunity!
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape:       "circle",
		TargetID:    101,
		StartX:      500,
		StartY:      500,
		DestX:       500,
		DestY:       500,
		Radius:      144,
		School:      "true",
		RawOverride: 500,
	}, posMap, time.Now().UnixMilli())
	if bs.States[101].HP != 1 {
		t.Fatalf("expected 0 damage while 320101 immune active, got HP=%d", bs.States[101].HP)
	}
}
