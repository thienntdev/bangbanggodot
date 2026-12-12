package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestFoxDispatch_EWavesDecay_SpaceRepeatSlowAndCC_RFoxfireHeal(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("fox-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000086)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000086)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 560, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2500, 1, 10000086, 500, 500)
	bs.States[101].HP = 1500 // injured to test Foxfire flat heal
	bs.AddMember(202, 6000, 2, 10000019, 560, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) E (360401) at close range (60px): all 3 bolts hit 202 with 0.75 decay, plus 1.5s recast CD prevents immediate recast
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000086, 1, 0, 600, 500, now) {
		t.Fatalf("expected Fox E cast")
	}
	if c.executeActorSkill(room, 101, 10000086, 1, 0, 600, 500, now) {
		t.Fatalf("expected Fox E 1500ms recast CD to block immediate second cast")
	}
	time.Sleep(150 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeE {
		t.Fatalf("expected Fox E bolts to damage 202")
	}

	// 2) Space (360701): start hit applies 360302, 50ms blink landing hits again -> applies 360311 slow!
	if !c.executeActorSkill(room, 101, 10000086, 2, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fox Space cast")
	}
	if !bs.HasBuffFromCaster(202, 360302, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Space start hit to mark 202 with 360302")
	}
	if bs.HasBuffFromCaster(202, 360311, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected first Space hit NOT to apply repeat slow 360311 yet")
	}
	time.Sleep(80 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 360311, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Space landing repeat hit to apply 360311 slow")
	}

	// 3) Space CC interrupt during 50ms windup cancels blink
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	time.Sleep(1550 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000086, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected second Fox Space cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, time.Now().UnixMilli())
	time.Sleep(80 * time.Millisecond)
	c.processTick(room)
	xAfter, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if xAfter != 500 {
		t.Fatalf("expected CC during Space windup to cancel blink, got x=%d want=500", xAfter)
	}
	bs.Cleanse(101, time.Now().UnixMilli())

	// 4) R (360201): hits 202, applies 360203 (-30% dmg vs Fox), and triggers 5th stack Foxfire healing Fox!
	roomMgr.SetMemberPos(room.ID, 202, 600, 500)
	hpFoxBefore := bs.States[101].HP
	if !c.executeActorSkill(room, 101, 10000086, 10, 202, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fox R cast")
	}
	time.Sleep(600 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 360203, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Fox R to apply 360203 (-30%% dmg vs Fox)")
	}
	// Wait for Foxfire bolts (every 400ms) to hit 202 and heal Fox 101
	time.Sleep(600 * time.Millisecond)
	c.processTick(room)
	if bs.States[101].HP <= hpFoxBefore {
		t.Fatalf("expected Foxfire bolt hit on enemy tank to heal Fox (0.5*EgAtk), before=%d after=%d", hpFoxBefore, bs.States[101].HP)
	}
}
