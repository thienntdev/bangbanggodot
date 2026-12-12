package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestGhostDispatch_EPullRSoulFormRescueAndDeathFlame(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("ghost-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000038)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000038)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2800, 1, 10000038, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs.AddMember(202, 3000, 2, 10000001, 650, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. OnSpawnResult applies 312101
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000038, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
		}))
	}
	if _, ok := bs.States[101].ActiveBuffs[312101]; !ok {
		t.Fatalf("expected passive buff 312101 on spawn")
	}

	// 2. E (312201) bullet hits enemy 202 -> deals real HP loss + pulls 202 to 72px from Ghost (X=572)
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000038, 1, 0, 650, 500, now) {
		t.Fatalf("expected Ghost E to execute")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Ghost E to damage enemy 202 from %d, got %d", hp202Before, bs.States[202].HP)
	}
	px202, _ := roomMgr.GetMemberPos(room.ID, 202)
	if px202 != 572 {
		t.Fatalf("expected Ghost E pull to stop enemy 202 at 72px (X=572), got X=%d", px202)
	}

	// 3. Space (312301): single-target channel only hits target 202, not enemy 201
	hp201BeforeSp := bs.States[201].HP
	hp202BeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000038, 2, 202, 572, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ghost Space channel on 202 to execute")
	}
	c.dispatchActionResult(room, 101, 10000038, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
	}, time.Now().UnixMilli()+550))
	if bs.States[202].HP >= hp202BeforeSp || bs.States[201].HP != hp201BeforeSp {
		t.Fatalf("expected Space to damage only target 202 (%d->%d), not 201 (%d->%d)",
			hp202BeforeSp, bs.States[202].HP, hp201BeforeSp, bs.States[201].HP)
	}

	// Finish remaining 4 Space channel ticks so channelActive ends cleanly
	for tick := 2; tick <= 5; tick++ {
		c.dispatchActionResult(room, 101, 10000038, 0, beh.OnTick(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
		}, time.Now().UnixMilli()+int64(tick)*550))
	}

	// 4. R (312401): deals 2.21x energy + 15% missing HP true damage
	bs.States[201].HP = 1500 // 1500 missing HP
	if !c.executeActorSkill(room, 101, 10000038, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ghost R to execute")
	}
	if bs.States[201].HP >= 1500 {
		t.Fatalf("expected Ghost R to damage enemy 201 below 1500, got %d", bs.States[201].HP)
	}

	// 5. Lethal damage rescues into Soul Form (312111), and death during Soul Form triggers death_flame (312411)
	bs.States[101].HP = 100
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", Template: 100, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
			Radius: 200, School: "true", RawOverride: 500,
		}},
	})
	if !bs.States[101].Alive || bs.States[101].HP <= 100 {
		t.Fatalf("expected lethal damage to rescue Ghost into Soul Form (Alive=%v, HP=%d)",
			bs.States[101].Alive, bs.States[101].HP)
	}

	// Kill Ghost during Soul Form -> verify 312411 death_flame executes while Ghost is dead (RunEvenDead=true)
	roomMgr.SetMemberPos(room.ID, 201, 550, 500)
	hp201BeforeDeathFlame := bs.States[201].HP
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", Template: 100, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
			Radius: 200, School: "true", RawOverride: 10000,
		}},
	})
	if bs.States[101].Alive {
		t.Fatalf("expected Soul Form Ghost to die on 2nd lethal hit")
	}
	time.Sleep(500 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeDeathFlame {
		t.Fatalf("expected Soul Form death_flame (312411) to damage enemy 201 from %d while Ghost is dead, got %d",
			hp201BeforeDeathFlame, bs.States[201].HP)
	}
}
