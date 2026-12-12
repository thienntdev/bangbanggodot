package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestAssassinDispatch_IsolatedERThroughWallsMarkBlastAndSpace2Pierce(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("assassin-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000048)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000048)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2175, 1, 10000048, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 680, 500)
	bs.Walls = []game.WallRect{{Left: 570, Top: 450, Right: 600, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000048, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
		}))
	}

	// 1. R (322401): 100ms windup -> ThroughWalls piercing shot hits 201 behind wall, applies 322404.
	hp201PreR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000048, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Assassin R to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreR {
		t.Fatalf("expected ThroughWalls R to damage 201 behind wall, HP stayed %d", bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[322404]; !ok {
		t.Fatalf("expected R mark 322404 on 201")
	}

	// 2. Basic attack breaks E stealth -> hits 201 -> triggers R stun 322431 & heals 101!
	bs.Walls = nil
	bs.States[101].HP = 1000
	if !c.executeActorSkill(room, 101, 10000048, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Assassin E stealth to execute")
	}
	if !c.executeActorSkill(room, 101, 10000048, 0, 201, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Assassin basic attack to break stealth and fire")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[322431]; !ok {
		t.Fatalf("expected basic attack on R-marked 201 to stun with 322431")
	}
	if bs.States[101].HP <= 1000 {
		t.Fatalf("expected R mark proc to heal 101, HP stayed %d", bs.States[101].HP)
	}

	// 3. Space1 roll left -> Space2 dash & stab 201 -> damages 201 & pierces past 201 to the right!
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatalf("expected Space1 roll to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	hp201PreSp2 := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000048, 2, 201, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space2 recast stab to execute")
	}
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreSp2 {
		t.Fatalf("expected Space2 dash to damage 201, HP stayed %d", bs.States[201].HP)
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX <= 680 {
		t.Fatalf("expected Space2 pierce to dash past 201 (X>680), got X=%d", curX)
	}
}
