package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSpongeDispatch_ELobBehindWallSpaceHealAndSoapPickup(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("sponge-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 201, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000045)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000045)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 800, 800)
	roomMgr.SetMemberPos(room.ID, 201, 750, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4250, 1, 10000045, 500, 500)
	bs.AddMember(102, 3000, 1, 10000001, 800, 800)
	bs.AddMember(201, 5000, 2, 10000001, 750, 500)
	bs.States[101].HP = 3000
	bs.States[102].HP = 1500
	bs.Walls = []game.WallRect{{Left: 600, Top: 450, Right: 630, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000045, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000045, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000045),
		}))
	}

	// 1. E (319201): 1000ms lob ignores wall [600..630] and explodes 96px at (750,500) -> damages 201, stuns 319211, heals 101 by 10% (425) & lobs soap!
	hp201PreE := bs.States[201].HP
	hp101PreE := bs.States[101].HP
	if !c.executeActorSkill(room, 101, 10000045, 1, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Sponge E lob to execute")
	}
	for i := 0; i < 24; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreE {
		t.Fatalf("expected E lob to damage 201 behind wall, HP stayed %d", bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[319211]; !ok {
		t.Fatalf("expected E stun 319211 on 201")
	}
	if bs.States[101].HP <= hp101PreE {
		t.Fatalf("expected passive 10%% heal on 101 when E dealt HP loss (%d -> %d)", hp101PreE, bs.States[101].HP)
	}

	// Wait for soap to finish 1000ms lob, then move ally 102 onto soap at (572,500) -> ally heals 10% (300)!
	for i := 0; i < 24; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	bs.Walls = nil
	roomMgr.SetMemberPos(room.ID, 102, 572, 500)
	hp102Pre := bs.States[102].HP
	for i := 0; i < 3; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[102].HP-hp102Pre != 300 {
		t.Fatalf("expected ally 102 picking up soap at (572,500) to heal 10%% MaxHP (300), got %d -> %d", hp102Pre, bs.States[102].HP)
	}

	// 2. Space (319301): 288px instant energy blast -> damages 201 & applies confusion 319311.
	hp201PreSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000045, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Sponge Space to execute")
	}
	if bs.States[201].HP >= hp201PreSp {
		t.Fatalf("expected Space blast to damage 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[319311]; !ok {
		t.Fatalf("expected confusion 319311 on 201")
	}
}
