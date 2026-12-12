package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestErlangDispatch_RMarkProc_E2LiveDogBlink_AndSpaceCCInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("erlang-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000087)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000087)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 580, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000087, 500, 500)
	bs.States[101].HP = 2000 // injured to verify 1.5% MaxHP heal on R mark proc
	bs.AddMember(202, 6000, 2, 10000019, 580, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) R (361401): lifts 202 (361402) + marks (361403); early cleanse triggers 361406 landing slow
	if !c.executeActorSkill(room, 101, 10000087, 10, 0, 500, 500, now) {
		t.Fatalf("expected Erlang R cast")
	}
	if !bs.HasBuffFromCaster(202, 361403, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R to apply 361403 mark on 202")
	}
	// Let 20ms poller observe 361402 airborne, then cleanse 361402 early -> next 20ms poll applies 361406 slow
	time.Sleep(30 * time.Millisecond)
	c.processTick(room)
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 202, TemplateID: 361402}, 202, time.Now().UnixMilli())
	time.Sleep(40 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 361406, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R landing poller to apply 361406 slow after airborne end")
	}

	// 2) E1 (361201) puts E on 8s CD, then Basic Attack hits marked 202 -> +0.45x dmg, +1.5% MaxHP heal (45), -10% E CD, 361901 FX!
	if !c.executeActorSkill(room, 101, 10000087, 1, 0, 1000, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Erlang E1 cast")
	}
	cdBefore := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[1]
	hpSelfBefore := bs.States[101].HP
	if !c.executeActorSkill(room, 101, 10000087, 0, 0, 580, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Erlang Basic Attack cast")
	}
	time.Sleep(180 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 361901, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R mark proc 361901 on basic hit")
	}
	if bs.States[101].HP <= hpSelfBefore {
		t.Fatalf("expected 1.5%% MaxHP heal on R mark proc, before=%d after=%d", hpSelfBefore, bs.States[101].HP)
	}
	cdAfter := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[1]
	if cdAfter >= cdBefore-300 {
		t.Fatalf("expected E CD to reduce by 10%% on R mark proc, before=%d after=%d", cdBefore, cdAfter)
	}

	// 3) E2 (361801) blink during dog flight -> blinks to live dog pos and slams 2.29x
	hpEnemyBeforeE2 := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000087, 1, 0, 1000, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Erlang E2 cast")
	}
	time.Sleep(80 * time.Millisecond)
	c.processTick(room)
	xNow, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if xNow <= 500 {
		t.Fatalf("expected Erlang E2 to blink forward to dog pos, got x=%d", xNow)
	}
	if bs.States[202].HP >= hpEnemyBeforeE2 {
		t.Fatalf("expected Erlang E2 slam to damage 202")
	}

	// 4) Space phase 1 (361301) CC interrupt during 100ms windup cancels cone slam
	roomMgr.SetMemberPos(room.ID, 202, xNow+60, 500)
	hpBeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000087, 2, 0, xNow+100, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Erlang Space phase 1 cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, time.Now().UnixMilli())
	time.Sleep(140 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeSp {
		t.Fatalf("expected CC during Space 100ms windup to cancel cone slam, hpBefore=%d hpAfter=%d", hpBeforeSp, bs.States[202].HP)
	}
}
