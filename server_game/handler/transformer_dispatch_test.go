package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestTransformerDispatch_PassiveStackER15PctReactionAndSpaceBeam(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("transformer-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000049)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000049)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2600, 1, 10000049, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 680, 500)
	bs.Walls = []game.WallRect{{Left: 570, Top: 450, Right: 600, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000049, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000049, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000049),
		}))
	}

	// 1. E (324201) pierces wall -> hits 201, stacks passive 324111 (1 stack) & marks 324203.
	if !c.executeActorSkill(room, 101, 10000049, 1, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Transformer E to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[324203]; !ok {
		t.Fatalf("expected E mark 324203 on 201")
	}
	if b, ok := bs.States[101].ActiveBuffs[324111]; !ok || b.Stacks != 1 {
		t.Fatalf("expected 1 stack of passive 324111, got %+v", b)
	}

	// 2. R (324401) pierces wall -> hits 201 -> triggers E<->R reaction (324411 stun + 324413 amp + 15% MaxHP energy dmg) & 2nd stack of 324111!
	hp201PreR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000049, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Transformer R to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[324411]; !ok {
		t.Fatalf("expected E<->R stun 324411 on 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[324413]; !ok {
		t.Fatalf("expected Space amp 324413 on 201")
	}
	if b, ok := bs.States[101].ActiveBuffs[324111]; !ok || b.Stacks != 2 {
		t.Fatalf("expected 2 stacks of passive 324111 after R hit, got %+v", b)
	}
	if hp201PreR-bs.States[201].HP < 800 {
		t.Fatalf("expected R + 15%% MaxHP reaction to deal heavy damage, lost %d", hp201PreR-bs.States[201].HP)
	}

	// 3. Space (324301): 100ms windup + 1000ms beam -> deals 2.5x + 15% MaxHP (x1.5 vs 324413) & stuns 324313!
	hp201PreSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000049, 2, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Transformer Space to execute")
	}
	for i := 0; i < 24; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[324313]; !ok {
		t.Fatalf("expected Space stun 324313 on 201")
	}
	if hp201PreSp-bs.States[201].HP < 1000 {
		t.Fatalf("expected amplified Space beam (2.5x + 15%% MaxHP)*1.5 to deal heavy damage, lost %d", hp201PreSp-bs.States[201].HP)
	}
}
