package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestKakashiDispatch_SubstituteBorrowAndKamui(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("kakashi-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000055)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000055)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2500, 1, 10000055, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 620, 500)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000055})
	c.dispatchActionResult(room, 101, 10000055, 0, sp)
	if _, ok := bs.States[101].ActiveBuffs[330101]; !ok {
		t.Fatalf("expected Kakashi passive 330101 on spawn")
	}
	if _, ok := bs.States[101].ActiveBuffs[330103]; !ok {
		t.Fatalf("expected Kakashi lethal substitute passive 330103 on spawn")
	}

	// 1. Copy enemy 201's E skill (Iron Man 10000001) and execute it
	if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi E copy to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[330203]; !ok {
		t.Fatalf("expected copied E buff 330203 on Kakashi")
	}
	if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi borrowed E execution to succeed")
	}
	if _, ok := bs.States[101].ActiveBuffs[330203]; ok {
		t.Fatalf("expected 330203 to be removed after casting borrowed E")
	}

	// 2. R (slot 10) hits enemy at (620,500), deals 1.75x energy + 0.50x true, grants +10 MP and 330122 mark
	if !c.executeActorSkill(room, 101, 10000055, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi R to execute")
	}
	if bs.States[201].HP >= 3000 {
		t.Fatalf("expected Kakashi R to damage enemy 201, HP=%d", bs.States[201].HP)
	}
	if _, ok := bs.States[101].ActiveBuffs[330122]; !ok {
		t.Fatalf("expected Kamui mark 330122 after R hits enemy")
	}

	// 3. Lethal damage triggers checkDeathRescueLocked -> Kakashi survives at 1 HP with substitute
	bs.States[101].HP = 10
	bs.States[101].DamageImmuneUntil = 0
	hitRes, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape:      "circle",
		Template:   301201,
		StartX:     500,
		StartY:     500,
		DestX:      500,
		DestY:      500,
		Radius:     200,
		School:     "true",
		DamageMult: 5.0,
	}, map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 620, Y: 500},
	}, time.Now().UnixMilli())
	if !bs.States[101].Alive || bs.States[101].HP != 1 {
		t.Fatalf("expected Kakashi to survive lethal hit at 1 HP via 330103 rescue, alive=%v hp=%d", bs.States[101].Alive, bs.States[101].HP)
	}
	if len(hitRes.TakeDamages) == 0 || !hitRes.TakeDamages[0].Rescued {
		t.Fatalf("expected TakeDamages[0].Rescued=true, got %+v", hitRes.TakeDamages)
	}
}

func TestKakashiDispatch_KamuiStagesAndRadialKnockback(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("kakashi-stages", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000055)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000055)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2500, 1, 10000055, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Enemy stealth blocks E copy
	bs.States[201].ActiveBuffs = map[uint32]game.ActiveBuff{
		330131: {TemplateID: 330131, EffectType: game.BuffEffectStealth, Aspect: 1, ExpiresAt: time.Now().UnixMilli() + 2500},
	}
	if c.executeActorSkill(room, 101, 10000055, 1, 201, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi E copy to reject stealthed enemy 201")
	}
	delete(bs.States[201].ActiveBuffs, 330131)

	// R triggers radial PushDist: 72 away from impact point (600,500), pushing enemy at (600,500) -> +72px (x=672)
	if !c.executeActorSkill(room, 101, 10000055, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi R to execute")
	}
	ex, _ := roomMgr.GetMemberPos(room.ID, 201)
	if ex != 672 {
		t.Fatalf("expected radial 72px knockback from R impact to move enemy from 600 to 672, got x=%d", ex)
	}

	//Wait 60ms so R dash/ready finishes? Wait: R had no ready, wait 100ms for R dash on enemy impact (t=0) and cast Space Kamui
	if !c.executeActorSkill(room, 101, 10000055, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space Kamui cast to start 50ms+250ms opening")
	}
	// At t=0 Kamui field is NOT open yet (50ms ready + 250ms pre-opening 330301)
	if _, swapped := bs.States[101].ActiveBuffs[330307]; swapped {
		t.Fatalf("expected Kamui 330307 swap NOT active at t=0 before 300ms opening")
	}
	time.Sleep(340 * time.Millisecond)
	if _, swapped := bs.States[101].ActiveBuffs[330307]; !swapped {
		t.Fatalf("expected Kamui 330307 swap to activate after 50ms+250ms opening")
	}
}
