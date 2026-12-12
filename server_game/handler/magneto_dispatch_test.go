package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestMagnetoDispatch_ELiveSlam_SpaceRandomClose_AndR10PctMaxHP(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("magneto-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.AddMember(room.ID, 204, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000097)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.SetMemberTank(room.ID, 204, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000097)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 204, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 800, 500)
	roomMgr.SetMemberPos(room.ID, 203, 1050, 500)
	roomMgr.SetMemberPos(room.ID, 204, 1700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000097, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 800, 500)
	bs.AddMember(203, 10000, 2, 10000019, 1050, 500)
	bs.AddMember(204, 10000, 2, 10000019, 1700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) E (372201): 700ms lift (0 dmg); move 202 to (1000,500) near 203 (1050,500); 2200ms slam hits BOTH at live pos, only 203 gets 372207 stun!
	hp202 := bs.States[202].HP
	hp203 := bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000097, 1, 0, 800, 500, now) {
		t.Fatalf("expected Magneto E cast")
	}
	time.Sleep(740 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hp202 {
		t.Fatalf("expected E 700ms lift to deal 0 damage, lost %d HP", hp202-bs.States[202].HP)
	}
	roomMgr.SetMemberPos(room.ID, 202, 1000, 500)
	time.Sleep(1510 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hp202 || bs.States[203].HP >= hp203 {
		t.Fatalf("expected E slam at 202 live pos (1000,500) to damage both 202 and 203")
	}
	nowAfterE := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(101, 372102, 101, nowAfterE) {
		t.Fatalf("expected Magneto passive 372102 speed buff after E hit")
	}
	if bs.HasBuffFromCaster(202, 372207, 101, nowAfterE) {
		t.Fatalf("expected lifted target 202 NOT to receive stun 372207")
	}
	if !bs.HasBuffFromCaster(203, 372207, 101, nowAfterE) {
		t.Fatalf("expected splash target 203 to receive stun 372207")
	}

	// 2) Space (372301): move Magneto to (950,500); 750ms tick hits 1 random close enemy (202 or 203) for 1.5x and far 204 for 0.25x
	roomMgr.SetMemberPos(room.ID, 101, 950, 500)
	hp202Sp := bs.States[202].HP
	hp203Sp := bs.States[203].HP
	hp204Sp := bs.States[204].HP
	if !c.executeActorSkill(room, 101, 10000097, 2, 0, 950, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Magneto Space cast")
	}
	time.Sleep(800 * time.Millisecond)
	c.processTick(room)
	d202 := hp202Sp - bs.States[202].HP
	d203 := hp203Sp - bs.States[203].HP
	d204 := hp204Sp - bs.States[204].HP
	if d204 <= 0 {
		t.Fatalf("expected global storm to hit far enemy 204")
	}
	if !((d202 > d204*3 && d203 == d204) || (d203 > d204*3 && d202 == d204)) {
		t.Fatalf("expected exactly 1 random close enemy to take 1.5x and the other 0.25x (far=%d): d202=%d d203=%d", d204, d202, d203)
	}

	// 3) R (372401): 1000ms wave 1 (1.24x + 372411) + 1600ms wave 2 (1.83x + 10% MaxHP=1000 true damage even at high HP!)
	roomMgr.SetMemberPos(room.ID, 202, 800, 500)
	bs.States[202].HP = 10000
	if !c.executeActorSkill(room, 101, 10000097, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Magneto R cast")
	}
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	hpAfterR1 := bs.States[202].HP
	if hpAfterR1 >= 10000 {
		t.Fatalf("expected R wave 1 to damage 202")
	}
	time.Sleep(600 * time.Millisecond)
	c.processTick(room)
	r2Loss := hpAfterR1 - bs.States[202].HP
	// Wave 2 = 1.83x energy + 10% MaxHP (1000) true damage -> must be > 1000
	if r2Loss <= 1000 {
		t.Fatalf("expected R wave 2 to include 10%% MaxHP (1000) true damage, got r2Loss=%d", r2Loss)
	}
}
