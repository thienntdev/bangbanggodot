package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestQuanVuSpaceExecuteReducesCooldownTo1500MS(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("qv-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000056)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000056)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3325, 1, 0, 500, 500)
	bs.AddMember(202, 2000, 2, 0, 650, 500)
	bs.IntroUntil = 0
	// Put victim at 25% HP (<= 30% execute threshold) even with a huge 5000 shield
	st202 := bs.GetMemberState(202)
	st202.HP = 500
	st202.MaxHP = 2000
	st202.Shield = 5000
	room.Battle = bs

	nowMS := time.Now().UnixMilli()
	bs.StartTime = nowMS - 5000
	bs.SetSlotCooldown(101, 1, 5000, nowMS) // Put E on cooldown to verify Space execute also resets E
	ok := c.executeActorSkill(room, 101, 10000056, 2, 202, 650, 500, nowMS)
	if !ok {
		t.Fatalf("expected Quan Vu Space execute to succeed")
	}
	if bs.IsAlive(202) {
		t.Fatalf("expected 25%% HP enemy with shield to be executed by Quan Vu Space")
	}

	cds := bs.GetActiveCooldowns(101, nowMS)
	if eEnd, hasECD := cds[1]; hasECD && eEnd > nowMS {
		t.Fatalf("expected E cooldown reset to 0ms on Space execute, got remaining %dms", eEnd-nowMS)
	}
	spaceEnd, hasSpaceCD := cds[2]
	if !hasSpaceCD {
		t.Fatalf("expected Space cooldown (1500ms) active after execute reset")
	}
	rem := spaceEnd - nowMS
	if rem < 1400 || rem > 1600 {
		t.Fatalf("expected Space cooldown reduced to ~1500ms on execute kill, got %dms", rem)
	}
}

func TestQuanVuDispatch_E1DashLivePos20ms_StopsAtFirstEnemyAndTracksMovingTargets(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("qv-e-dash", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000056)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000056)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 750, 500)
	roomMgr.SetMemberPos(room.ID, 203, 880, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3325, 1, 10000056, 500, 500)
	bs.AddMember(202, 3000, 2, 10000019, 750, 500)
	bs.AddMember(203, 3000, 2, 10000019, 880, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Cast E1 (331201) toward (980, 500) -> 768px/s scaled dash (~625ms total); 202 is at (750,500) (~278ms away)
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000056, 1, 0, 980, 500, now) {
		t.Fatalf("expected Quan Vu E1 cast to succeed")
	}
	// Right after cast & at 100ms (~x=576): MUST NOT damage or root 202 at (750,500) prematurely!
	if bs.States[202].HP != 3000 || bs.HasBuffFromCaster(202, 331204, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 NOT to deal damage/root at endpoint at t=0, hp202=%d", bs.States[202].HP)
	}
	time.Sleep(100 * time.Millisecond)
	if bs.States[202].HP != 3000 || bs.HasBuffFromCaster(202, 331204, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 mid-dash before reaching 202 NOT to hit 202 yet, hp202=%d", bs.States[202].HP)
	}

	// Wait until dash hits 202 (~280ms total -> sleep 350ms more = 450ms total):
	// Quan Vu stops near x~714, damages + roots (331204) ONLY 202, and NEVER hits 203 at (880,500)!
	time.Sleep(350 * time.Millisecond)
	if bs.States[202].HP >= 3000 {
		t.Fatalf("expected E1 to damage first struck enemy 202 on contact, got hp202=%d", bs.States[202].HP)
	}
	if !bs.HasBuffFromCaster(202, 331204, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 to root (331204) struck enemy 202")
	}
	if bs.States[203].HP != 3000 || bs.HasBuffFromCaster(203, 331204, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 to stop at first enemy 202 without hitting 203 behind, hp203=%d", bs.States[203].HP)
	}
	stopX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if stopX < 690 || stopX > 760 {
		t.Fatalf("expected Quan Vu stopped near 202 contact point (~714), got stopX=%d", stopX)
	}

	// Expire E2 window via OnTick + clear slot CD, then test dodging out of path mid-dash:
	// Cast E1 toward (980, 900); move 203 out of path at 40ms -> 203 takes 0 damage!
	if beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000056); beh != nil {
		beh.OnTick(&game.ActorContext{ActorID: 101}, time.Now().UnixMilli()+3500)
	}
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 500, 900)
	roomMgr.SetMemberPos(room.ID, 203, 750, 900)
	if !c.executeActorSkill(room, 101, 10000056, 1, 0, 980, 900, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Quan Vu E1 cast to succeed")
	}
	time.Sleep(40 * time.Millisecond)
	roomMgr.SetMemberPos(room.ID, 203, 750, 1200)
	time.Sleep(650 * time.Millisecond)
	if bs.States[203].HP != 3000 {
		t.Fatalf("expected enemy 203 who dodged mid-dash NOT to take E1 damage, got hp203=%d", bs.States[203].HP)
	}
	endX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if endX < 960 {
		t.Fatalf("expected Quan Vu to finish full 480px dash to ~980 when path cleared, got endX=%d", endX)
	}
}
