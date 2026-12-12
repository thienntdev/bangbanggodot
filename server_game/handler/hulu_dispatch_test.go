package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestHuluDispatch_PassiveAllyHealEShieldConvertSpaceAuraAndRTurret(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("hulu-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 201, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000037)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000037)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 650, 500)
	roomMgr.SetMemberPos(room.ID, 201, 800, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2525, 1, 10000037, 500, 500)
	bs.AddMember(102, 3000, 1, 10000001, 650, 500)
	bs.AddMember(201, 3000, 2, 10000001, 800, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Reduce ally & self HP to observe heals
	bs.States[101].HP = 1500
	bs.States[102].HP = 1500
	now := time.Now().UnixMilli()

	// 1. OnSpawn + OnSpawnResult + Passive 311111 heals BOTH self and ally within 360px
	spCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}
	beh.OnSpawn(spCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000037, 0, sb.OnSpawnResult(spCtx))
	}
	if _, ok := bs.States[101].ActiveBuffs[311101]; !ok {
		t.Fatalf("expected passive buff 311101 on spawn")
	}
	hp101Before, hp102Before := bs.States[101].HP, bs.States[102].HP
	c.dispatchActionResult(room, 101, 10000037, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}, now+3100))
	if bs.States[101].HP <= hp101Before || bs.States[102].HP <= hp102Before {
		t.Fatalf("expected passive 311111 to heal both self (%d->%d) and ally (%d->%d)",
			hp101Before, bs.States[101].HP, hp102Before, bs.States[102].HP)
	}

	// 2. E (311201) on ally 102 -> grants shield + 1200ms conversion heals ally 102
	if !c.executeActorSkill(room, 101, 10000037, 1, 102, 650, 500, now) {
		t.Fatalf("expected Hulu E on ally 102 to execute")
	}
	if bs.States[102].Shield <= 0 {
		t.Fatalf("expected E shield on ally 102, got %d", bs.States[102].Shield)
	}
	hp102BeforeConv := bs.States[102].HP
	sh102BeforeConv := bs.States[102].Shield
	c.dispatchActionResult(room, 101, 10000037, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}, now+4400))
	if bs.States[102].Shield >= sh102BeforeConv || bs.States[102].HP <= hp102BeforeConv {
		t.Fatalf("expected E shield conversion on ally 102 (shield %d->%d, HP %d->%d)",
			sh102BeforeConv, bs.States[102].Shield, hp102BeforeConv, bs.States[102].HP)
	}

	// 3. Space (311301) heals & buffs ally 102 within 264px
	if !c.executeActorSkill(room, 101, 10000037, 2, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulu Space to execute")
	}
	if _, ok := bs.States[102].ActiveBuffs[311312]; !ok {
		t.Fatalf("expected Space DR buff 311312 on ally 102")
	}

	// 4. R (311401) turret targets enemy 201 within 360px & deals real HP loss
	if !c.executeActorSkill(room, 101, 10000037, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulu R to execute")
	}
	hp201Before := bs.States[201].HP
	actors := []game.ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 102, Camp: 1, X: 650, Y: 500, Alive: true},
		{ID: 201, Camp: 2, X: 800, Y: 500, Alive: true},
	}
	c.dispatchActionResult(room, 101, 10000037, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037), Actors: actors,
	}, time.Now().UnixMilli()+1100))
	time.Sleep(120 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		102: {X: 650, Y: 500},
		201: {X: 800, Y: 500},
	})
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected R turret ray to damage enemy 201 from %d, got %d", hp201Before, bs.States[201].HP)
	}
}
