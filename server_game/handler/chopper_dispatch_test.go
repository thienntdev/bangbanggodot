package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestChopperDispatch_ShieldBreakHealAuraAndRWave(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("chopper-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 201, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000029)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000029)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 650, 500)
	roomMgr.SetMemberPos(room.ID, 201, 750, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2450, 1, 10000029, 500, 500)
	bs.AddMember(102, 3000, 1, 10000001, 650, 500)
	bs.AddMember(201, 3000, 2, 10000001, 750, 500)
	bs.States[102].HP = 1500
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// 1. OnSpawnResult grants 25% MaxHP shield (612) + buff 304111
	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000029, MaxHP: 2450})
	c.dispatchActionResult(room, 101, 10000029, 0, sp)
	if bs.States[101].Shield <= 0 {
		t.Fatalf("expected Chopper 25%% MaxHP shield on spawn, got %d", bs.States[101].Shield)
	}

	// 2. E heals ally 102 by 2.6 * EnergyAtk (225 * 2.6 = 585) and grants 304202
	if !c.executeActorSkill(room, 101, 10000029, 1, 102, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Chopper E to heal ally 102")
	}
	if bs.States[102].HP <= 1500 {
		t.Fatalf("expected ally 102 HP > 1500 after Chopper E heal, got %d", bs.States[102].HP)
	}
	if _, ok := bs.States[102].ActiveBuffs[304202]; !ok {
		t.Fatalf("expected speed buff 304202 on ally 102")
	}

	// 3. Space starts aura -> OnTick heals ally 102 in 300px and grants 304312
	hpBeforeAura := bs.States[102].HP
	if !c.executeActorSkill(room, 101, 10000029, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Chopper Space aura to start")
	}
	tickRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000029, Camp: 1, PosX: 500, PosY: 500}, time.Now().UnixMilli()+600)
	c.dispatchActionResult(room, 101, 10000029, 2, tickRes)
	if bs.States[102].HP <= hpBeforeAura {
		t.Fatalf("expected Chopper Space aura tick to heal ally 102 (%d -> %d)", hpBeforeAura, bs.States[102].HP)
	}
	if _, ok := bs.States[102].ActiveBuffs[304312]; !ok {
		t.Fatalf("expected ally DR buff 304312 on ally 102")
	}

	// 4. R fires piercing wave (ThroughWalls: false)
	if !c.executeActorSkill(room, 101, 10000029, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Chopper R to fire")
	}
	if len(bs.Bullets) != 1 {
		t.Fatalf("expected 1 Chopper R bullet, got %d", len(bs.Bullets))
	}
	for _, b := range bs.Bullets {
		if !b.Piercing || b.ThroughWalls {
			t.Fatalf("expected Chopper R bullet Piercing=true & ThroughWalls=false, got %+v", b)
		}
	}
}
