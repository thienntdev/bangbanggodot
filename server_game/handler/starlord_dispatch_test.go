package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestStarLordDispatch_EBurnAndFlatCDR_SpaceLiveSweep_AndRJumpCC(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("starlord-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000089)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000089)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000089, 500, 500)
	bs.AddMember(202, 6000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) R (364401): 50ms windup -> 500ms jump (364403/364409 untargetable, blocks E mid-jump) -> 550ms landing 1.68x!
	hpBeforeR := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000089, 10, 0, 850, 500, now) {
		t.Fatalf("expected Star Lord R cast")
	}
	time.Sleep(80 * time.Millisecond)
	c.processTick(room)
	if c.executeActorSkill(room, 101, 10000089, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E to be blocked while Star Lord is mid-jump in R")
	}
	time.Sleep(520 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeR {
		t.Fatalf("expected R landing at (850,500) to damage 202, hpBefore=%d hpAfter=%d", hpBeforeR, bs.States[202].HP)
	}

	// 2) E (364201) from (850,500) to 202 at (700,500): deals 1.93x at impact & reduces R CD by 1000ms flat!
	rCDBefore := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[10]
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000089, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Star Lord E cast")
	}
	time.Sleep(280 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeE {
		t.Fatalf("expected E explosion at impact to damage 202")
	}
	rCDAfter := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[10]
	if rCDBefore-rCDAfter < 900 {
		t.Fatalf("expected E hit to reduce R CD by 1000ms flat, before=%d after=%d", rCDBefore, rCDAfter)
	}

	// 3) Space (364301): move Star Lord to (900, 500), 250ms tick hits 202 moved to (1000, 500) + applies burn!
	roomMgr.SetMemberPos(room.ID, 202, 1000, 500)
	hpBeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000089, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Star Lord Space cast")
	}
	roomMgr.SetMemberPos(room.ID, 101, 900, 500)
	time.Sleep(290 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeSp {
		t.Fatalf("expected Space live sweep at (900,500) to hit 202 at (1000,500), hpBefore=%d hpAfter=%d", hpBeforeSp, bs.States[202].HP)
	}
	if !bs.HasBuffFromCaster(202, 364102, 101, time.Now().UnixMilli()) && !bs.HasBuffFromCaster(202, 364105, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Space sweep hit to apply burn 364102/364105")
	}
}
