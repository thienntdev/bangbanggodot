package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestPantherDispatch_E20msDash_SpaceEarlyFinale_AndRBombsAtHitPos(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("panther-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000100)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000100)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	roomMgr.SetMemberPos(room.ID, 203, 1600, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000100, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 700, 500)
	bs.AddMember(203, 10000, 2, 10000019, 1600, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000100)
	bp := beh.(*game.PantherBehavior)
	spawnRes := bp.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000100, Camp: 1})
	c.dispatchActionResult(room, 101, 10000100, 0, spawnRes)

	// 1) E (375201): 20ms dash -> at t=0 202 at (700,500) takes 0 dmg; after ~300ms phase 1 hits 1.25x, then phase 2 hits 1.65x
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000100, 1, 0, 900, 500, now) {
		t.Fatalf("expected E cast")
	}
	if bs.States[202].HP != hpBeforeE {
		t.Fatalf("expected 0 dmg at t=0 before 20ms dash reaches 202, lost %d", hpBeforeE-bs.States[202].HP)
	}
	time.Sleep(800 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeE {
		t.Fatalf("expected E phase 1 + phase 2 to damage 202, HP=%d (before=%d)", bs.States[202].HP, hpBeforeE)
	}

	// 2) Space (375301): target 202 at (700, 500) -> ImmuneMS 4400 + early finale when 202 dies (no other enemies within 408px)
	roomMgr.SetMemberPos(room.ID, 101, 600, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	if !c.executeActorSkill(room, 101, 10000100, 2, 202, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space cast")
	}
	if !bp.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected Panther IsMoveLocked during Space")
	}
	// Simulate 1st strike killing 202 -> OnKill triggers early finale immediately since 203 is at (1600, 500) (>408px)
	bs.States[202].HP = 10
	time.Sleep(800 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].Alive {
		t.Fatalf("expected 202 to be killed by Space strike 1")
	}
	if bp.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected Space early finale to finish combo when no enemies remain in 408px")
	}

	// 3) R (375401): bomb OnBulletHit at HitX/HitY=(1600, 500) damages 203 at (1600, 500)
	hp203Before := bs.States[203].HP
	bRes := bp.OnBulletHit(&game.ActorContext{
		ActorID: 101, TankID: 10000100, Camp: 1, PosX: 500, PosY: 500, HitX: 1600, HitY: 500, TargetX: 1600, TargetY: 500,
	}, 375420, 203)
	c.dispatchActionResult(room, 101, 10000100, 0, bRes)
	if bs.States[203].HP >= hp203Before {
		t.Fatalf("expected R bomb at (1600,500) to damage 203")
	}
	if !bs.HasBuffFromCaster(203, 375421, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R bomb slow 375421 on 203")
	}
}

func TestPantherDispatch_Slot0AndSkillCooldownsBlockRecast(t *testing.T) {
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

	room := roomMgr.CreateRoom("panther-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000100)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000100)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000100, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000100, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000100, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000100),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects back-to-back spam.
	if !c.executeActorSkill(room, 101, 10000100, 0, 0, 650, 500, now) {
		t.Fatalf("expected Panther basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on cooldown after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000100, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay basic attack spam to be rejected")
	}

	// 2. R cast via slot 3 normalizes SlotNo to 10 on wire 1572 and sets 6s cooldown blocking recast.
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000100, 3, 202, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Panther R cast via slot 3 to succeed")
	}
	_, cds := collectWireSwapAndCD(t, cap.drain())
	if len(cds) == 0 || cds[0].SlotNo != 10 {
		t.Fatalf("expected R wire 1572 normalized to SlotNo=10, got %+v", cds)
	}
	if !bs.IsSlotOnCooldown(101, 10, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 10 cooldown active after R cast")
	}
}
