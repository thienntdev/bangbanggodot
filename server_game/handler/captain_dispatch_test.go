package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestCaptainHandlerDispatchAndLifecycle(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("cap-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 201, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000031)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000031)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 750, 500) // 250px ally
	roomMgr.SetMemberPos(room.ID, 201, 800, 500) // 300px enemy

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3025, 1, 10000031, 500, 500)
	bs.AddMember(102, 2200, 1, 10000019, 750, 500)
	bs.AddMember(201, 3000, 2, 10000019, 800, 500)
	bs.IntroUntil = 0
	room.Battle = bs

	nowMS := time.Now().UnixMilli()
	bs.StartTime = nowMS - 5000

	// 1. OnSpawnResult attaches 323101 + aura to 101 & ally 102
	spCtx := &game.ActorContext{
		RoomID:  room.ID,
		ActorID: 101,
		TankID:  10000031,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000031),
		Actors:  c.buildActorSnapshots(room, bs, nil),
	}
	rawBeh := roomMgr.GetMemberBehavior(room.ID, 101, 10000031)
	rawBeh.OnSpawn(spCtx)
	spRes := rawBeh.(game.SpawnResultBehavior).OnSpawnResult(spCtx)
	c.dispatchActionResult(room, 101, 10000031, 0, spRes)
	if _, ok := bs.GetMemberState(101).ActiveBuffs[323101]; !ok {
		t.Fatal("expected passive buff 323101 on Captain after OnSpawnResult")
	}
	if _, ok := bs.GetMemberState(102).ActiveBuffs[323104]; !ok {
		t.Fatal("expected aura speed buff 323104 on nearby ally 102 after OnSpawnResult")
	}

	// 2. R (323401) on ally 102 blocks incoming bullet on 102, does NOT grant melee/AOE immunity
	if ok := c.executeActorSkill(room, 101, 10000031, 10, 102, 750, 500, nowMS); !ok {
		t.Fatal("expected Captain R cast on ally 102 to succeed")
	}
	if _, ok := bs.GetMemberState(102).ActiveBuffs[323401]; !ok {
		t.Fatal("expected 323401 buff on ally 102")
	}
	bs.AddBullet(&game.BulletFlight{
		ID: 777, OwnerID: 201, Camp: 2, Template: 301100,
		StartX: 800, StartY: 500, DestX: 700, DestY: 500,
		Speed: 1000, StartTime: nowMS, LifeMS: 500,
		Power: 500, School: "physical", Basic: true,
	})
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		102: {X: 750, Y: 500},
		201: {X: 800, Y: 500},
	}
	tk := bs.TickAt(nowMS+100, positions)
	if bs.GetMemberState(102).HP != 2200 || len(tk.BlownBullets) == 0 {
		t.Fatalf("expected Captain R 323401 on ally 102 to block enemy projectile, hp=%d blown=%+v", bs.GetMemberState(102).HP, tk.BlownBullets)
	}
	aoeTick, hits := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", Template: 301201, StartX: 750, StartY: 500, Radius: 100, School: "physical", DamageMult: 1.0,
	}, positions, nowMS+100)
	_ = aoeTick
	if len(hits) != 1 || bs.GetMemberState(102).HP >= 2200 {
		t.Fatalf("expected non-projectile AOE to still damage ally 102 under Captain R, hp=%d hits=%v", bs.GetMemberState(102).HP, hits)
	}

	// 3. Space (323301) completes -> shields 101 & 102, breaking shield via AOE removes 323302 & 323303
	if ok := c.executeActorSkill(room, 101, 10000031, 2, 101, 500, 500, nowMS+120); !ok {
		t.Fatal("expected Captain Space cast to succeed")
	}
	tRes := rawBeh.(*game.CaptainBehavior).OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000031, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000031), PhysAttack: 221, Actors: c.buildActorSnapshots(room, bs, nil),
	}, time.Now().UnixMilli()+600)
	c.dispatchActionResult(room, 101, 10000031, 0, tRes)
	if bs.GetMemberState(102).Shield != 1591 {
		t.Fatalf("expected ally 102 shield=1591 from Space, got %d", bs.GetMemberState(102).Shield)
	}
	if _, ok := bs.GetMemberState(102).ActiveBuffs[323302]; !ok {
		t.Fatal("expected 323302 CC-immune buff on ally 102")
	}
	// Break 102's shield with heavy AOE -> 323302 & 323303 removed automatically
	breakTick, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", Template: 301201, StartX: 750, StartY: 500, Radius: 100, School: "true", DamageMult: 20.0,
	}, positions, nowMS+200)
	if bs.GetMemberState(102).Shield != 0 {
		t.Fatalf("expected ally 102 shield broken to 0, got %d", bs.GetMemberState(102).Shield)
	}
	if _, hasCC := bs.GetMemberState(102).ActiveBuffs[323302]; hasCC || len(breakTick.Buffs) < 3 {
		t.Fatalf("expected 323301..323303 removed on shield break, active=%+v buffs=%+v", bs.GetMemberState(102).ActiveBuffs, breakTick.Buffs)
	}
}
