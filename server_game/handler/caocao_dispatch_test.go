package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestCaoCaoDispatch_EPull_RLiveAura_AndSpaceHostageDamageRedirect(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("caocao-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2) // enemy 1 (hostage)
	roomMgr.AddMember(room.ID, 203, nil, 2) // enemy 2 (external attacker)
	roomMgr.SetMemberTank(room.ID, 101, 10000091)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000091)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 950, 500)
	roomMgr.SetMemberPos(room.ID, 203, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000091, 500, 500)
	bs.AddMember(202, 6000, 2, 10000019, 950, 500)
	bs.AddMember(203, 6000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) E (366201): 600ms flight -> 1.83x physical + 72px pull toward (980,500)
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000091, 1, 0, 980, 500, now) {
		t.Fatalf("expected Cao Cao E cast")
	}
	time.Sleep(640 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeE {
		t.Fatalf("expected E 600ms explosion to damage 202")
	}

	// 2) R (366401): move Cao Cao to (850, 500); 500ms live aura damages 202 at (950, 500)
	hpBeforeR := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000091, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Cao Cao R cast")
	}
	roomMgr.SetMemberPos(room.ID, 101, 850, 500)
	time.Sleep(540 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeR {
		t.Fatalf("expected R live aura at (850,500) to hit 202 at (950,500), hpBefore=%d hpAfter=%d", hpBeforeR, bs.States[202].HP)
	}

	// 3) Space (366301): dash to 202 at (950,500) -> holds hostage (366806/366801) & redirects 50% of external damage from 203 to 202!
	if !c.executeActorSkill(room, 101, 10000091, 2, 202, 950, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Cao Cao Space cast")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(40 * time.Millisecond)
		c.processTick(room)
	}
	if !bs.HasBuffFromCaster(101, 366806, 101, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(202, 366801, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Space hold buffs 366806 on Cao Cao and 366801 on hostage 202")
	}
	caoBefore := bs.States[101].HP
	hostBefore := bs.States[202].HP
	bs.ApplyAreaHit(203, 2, game.AreaHitEvent{
		Shape:       "circle",
		Template:    319201,
		StartX:      950,
		StartY:      500,
		DestX:       950,
		DestY:       500,
		Radius:      200,
		School:      "true",
		RawOverride: 1000,
	}, map[uint32]*game.MemberPos{101: {X: 950, Y: 500}}, time.Now().UnixMilli())
	caoLoss := caoBefore - bs.States[101].HP
	hostLoss := hostBefore - bs.States[202].HP
	if caoLoss != 500 || hostLoss != 500 {
		t.Fatalf("expected 50/50 damage split (500/500), got caoLoss=%d hostLoss=%d", caoLoss, hostLoss)
	}
}

func TestCaoCaoDispatch_Slot0AndSkillCooldownsBlockRecast(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(101, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("caocao-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000091)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000091)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 750, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000091, 500, 500)
	bs.AddMember(202, 6000, 2, 10000019, 750, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000091, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000091, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000091),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000091, 0, 0, 750, 500, now) {
		t.Fatalf("expected Cao Cao basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on cooldown after basic shot")
	}
	if c.executeActorSkill(room, 101, 10000091, 0, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay Slot 0 spam to fail")
	}

	// 2. E enforces 6s CD and blocks immediate recast.
	if !c.executeActorSkill(room, 101, 10000091, 1, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Cao Cao E cast")
	}
	if c.executeActorSkill(room, 101, 10000091, 1, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E recast during 6s cooldown to fail")
	}

	// 3. R invoked via slot 3 normalizes SlotNo to 10 on wire 1572 and blocks immediate recast.
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000091, 3, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Cao Cao R via slot 3 to succeed")
	}
	_, cds := collectWireSwapAndCD(t, cap.drain())
	if len(cds) == 0 || cds[0].SlotNo != 10 {
		t.Fatalf("expected R wire 1572 normalized to SlotNo=10, got %+v", cds)
	}
	if c.executeActorSkill(room, 101, 10000091, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R recast during 10s cooldown to fail")
	}
}
