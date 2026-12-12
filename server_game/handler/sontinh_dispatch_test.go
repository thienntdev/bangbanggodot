package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSonTinhDispatch_BasicPreMissingSpaceFormRescueBoulderIgnoreArmorAndRCurse(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("sontinh-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000051)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000051)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500) // 50px from 201 -> inside 120px boulder splash

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2575, 1, 10000051, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 650, 500)
	bs.AddMember(202, 6000, 2, 10000001, 700, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	bs.States[101].HP = 1500 // savedHP before Space transform
	room.Battle = bs

	// 1. Space (326301): 100ms windup -> blink to (620,500) & heal to MaxHP -> 1000ms land 3.51x -> 2600ms active form
	if !c.executeActorSkill(room, 101, 10000051, 2, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Son Tinh Space to execute")
	}
	time.Sleep(130 * time.Millisecond)
	c.processTick(room)
	if px, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); px != 620 {
		t.Fatalf("expected Space gathering blink to X=620, got X=%d", px)
	}
	if bs.States[101].HP != bs.States[101].MaxHP {
		t.Fatalf("expected Space gathering to heal to MaxHP %d, got %d", bs.States[101].MaxHP, bs.States[101].HP)
	}

	// Wait 1000ms for landing smash (3.51x in 168px)
	hp201PreLand := bs.States[201].HP
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	if bs.States[201].HP >= hp201PreLand {
		t.Fatalf("expected Space landing smash to damage 201")
	}

	// Wait another 1650ms for active form (2600ms total)
	time.Sleep(1650 * time.Millisecond)
	c.processTick(room)
	if _, ok := bs.States[101].ActiveBuffs[326321]; !ok {
		t.Fatalf("expected active form buff 326321 at +2600ms")
	}

	// 2. Boulder basic attack (326331): 100ms windup -> ignores armor & splashes 120px onto 202
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 760, 500)
	hp201PreB := bs.States[201].HP
	hp202PreB := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000051, 0, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Boulder basic attack to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreB || bs.States[202].HP >= hp202PreB {
		t.Fatalf("expected Boulder to hit 201 (%d->%d) and 120px splash 202 (%d->%d)", hp201PreB, bs.States[201].HP, hp202PreB, bs.States[202].HP)
	}

	// 3. Lethal hit during active form -> rescued (no death), restores savedHP=1500!
	roomMgr.SetMemberPos(room.ID, 201, 640, 500)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template:    301100,
			StartX:      640,
			StartY:      500,
			DestX:       600,
			DestY:       500,
			Speed:       1000,
			School:      "true",
			RawOverride: 99999,
		}},
	})
	for i := 0; i < 4; i++ {
		time.Sleep(30 * time.Millisecond)
		c.processTick(room)
	}
	if !bs.States[101].Alive || bs.States[101].HP != 1500 {
		t.Fatalf("expected Son Tinh rescued (alive=true) and restored to savedHP=1500, got alive=%v hp=%d", bs.States[101].Alive, bs.States[101].HP)
	}
}
