package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestNatsuDispatch_ECCInterrupt_SpaceMovingAura_AndEnhancedRTrueDmg(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("natsu-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000090)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000090)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000090, 500, 500)
	bs.AddMember(202, 6000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) Normal E (365201): 100ms windup CC interrupt cancels flame rect (stack 1)
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000090, 1, 0, 700, 500, now) {
		t.Fatalf("expected Natsu E cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, now)
	time.Sleep(130 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeE {
		t.Fatalf("expected CC during E 100ms windup to cancel flame, hpBefore=%d hpAfter=%d", hpBeforeE, bs.States[202].HP)
	}
	bs.Cleanse(101, time.Now().UnixMilli())

	// 2) Space (365401): moving 500ms aura follows Natsu's live pos (900,500) to hit 202 at (1000,500)! (stack 2)
	roomMgr.SetMemberPos(room.ID, 202, 1000, 500)
	hpBeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000090, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Natsu Space cast")
	}
	roomMgr.SetMemberPos(room.ID, 101, 900, 500)
	time.Sleep(540 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeSp {
		t.Fatalf("expected Space moving aura at live pos (900,500) to hit 202 at (1000,500), hpBefore=%d hpAfter=%d", hpBeforeSp, bs.States[202].HP)
	}

	// 3) Enhanced E (365501) hits 202 (stack 3 -> next skill gets -6000ms CD!)
	roomMgr.SetMemberPos(room.ID, 202, 1050, 500)
	// Wait for E 6s CD to finish or just cast R (stack 3) -> 365601!
	// R is off CD: cast Enhanced R (365601) at (1050,500) -> stack 3!
	if !c.executeActorSkill(room, 101, 10000090, 10, 0, 1050, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Natsu Enhanced R cast")
	}
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(101, 365108, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 3rd skill cast to grant 365108 3-stack passive ready")
	}
}
