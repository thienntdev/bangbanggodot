package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestGilgameshDispatch_EFieldStructureAndMark_SpaceLivePosAndCC_RShield(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("gil-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000088)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000088)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000088, 500, 500)
	bs.AddMember(202, 6000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) E (362201): 300ms ticks deal 0.6x energy & mark enemy with 362103
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000088, 1, 0, 700, 500, now) {
		t.Fatalf("expected Gilgamesh E cast")
	}
	if bs.States[202].HP != hpBeforeE {
		t.Fatalf("expected E NOT to damage at t=0")
	}
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeE {
		t.Fatalf("expected E tick 1 at 300ms to damage 202")
	}
	if !bs.HasBuffFromCaster(202, 362103, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E tick to apply passive mark 362103")
	}

	// 2) R (362401): grants 20% MaxHP named shield (600) + 3 buffs
	if !c.executeActorSkill(room, 101, 10000088, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Gilgamesh R cast")
	}
	if bs.States[101].Shield != 600 {
		t.Fatalf("expected R 20%% MaxHP shield (600), got %d", bs.States[101].Shield)
	}

	// 3) Space (362301): move 101 to (800, 500) after 300ms windup; weapons fire from live pos and hit 202 at (950, 500)!
	roomMgr.SetMemberPos(room.ID, 202, 950, 500)
	hpBeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000088, 2, 0, 950, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Gilgamesh Space cast")
	}
	// Move Gilgamesh forward to (800, 500) during sweep and step 50ms ticks so bullets collide at (950, 500)
	roomMgr.SetMemberPos(room.ID, 101, 800, 500)
	for step := 0; step < 16; step++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[202].HP >= hpBeforeSp {
		t.Fatalf("expected Space weapons fired from live pos (800,500) to hit 202 at (950,500), hpBefore=%d hpAfter=%d", hpBeforeSp, bs.States[202].HP)
	}

	// Silence/CC after 300ms windup ends Space sweep buffs
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, time.Now().UnixMilli())
	time.Sleep(150 * time.Millisecond)
	c.processTick(room)
	if bs.HasBuffFromCaster(101, 362302, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected CC during active Space sweep to remove 362302")
	}
}
