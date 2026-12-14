package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSaitamaDispatch_EMissNoBoom_Space158xSkipStruct_AndRCCInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("saitama-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000102)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000102)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 1060, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000102, 500, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.AddMember(202, 10000, 2, 10000019, 1060, 500)
	bs.AddSummonedNPC(9001, 10001, 600, 500, 5000, 5000, 0, 0, 2, 0, "energy_tower")
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000102)
	sa := beh.(*game.SaitamaBehavior)
	spawnRes := sa.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000102, Camp: 1, PosX: 500, PosY: 500})
	c.dispatchActionResult(room, 101, 10000102, 0, spawnRes)

	// 1) E miss (202 at 1060, dash ends at 980 — 80px away, within 144px radius): NO explosion at dash end!
	hpBeforeE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000102, 1, 0, 980, 500, now) {
		t.Fatalf("expected E cast")
	}
	time.Sleep(700 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeE {
		t.Fatalf("expected E miss NOT to damage 202")
	}

	// 2) Space (377301): 0ms release -> 1.58x physical on 202 (at 650,500) and 0 dmg on turret 9001 (at 600,500), CD preserved!
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)
	if !c.executeActorSkill(room, 101, 10000102, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space charge start")
	}
	hp202BeforeSp := bs.States[202].HP
	hpTurretBefore := bs.NPCs[9001].HP
	if !c.executeActorSkill(room, 101, 10000102, 2, 0, 700, 500, time.Now().UnixMilli()+10) {
		t.Fatalf("expected Space release")
	}
	if bs.States[202].HP >= hp202BeforeSp {
		t.Fatalf("expected Space to damage 202")
	}
	if bs.NPCs[9001].HP != hpTurretBefore {
		t.Fatalf("expected Space SkipStructures=true so turret takes 0 dmg, lost %d", hpTurretBefore-bs.NPCs[9001].HP)
	}
	if cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli()); cds[2] <= time.Now().UnixMilli() {
		t.Fatalf("expected Space 15s CD to be preserved after release, got %v", cds)
	}

	// 3) R (377401) 300ms windup interrupted by stun -> R cone does NOT fire!
	hpBeforeR := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000102, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 1000}, 202, time.Now().UnixMilli())
	c.processTick(room)
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeR {
		t.Fatalf("expected stunned R windup NOT to deal damage")
	}
}

func TestSaitamaDispatch_WireSlotSwapSlot0CDAndDeathRevert(t *testing.T) {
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

	room := roomMgr.CreateRoom("saitama-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000102)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000102)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000102, 500, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.AddMember(202, 10000, 2, 10000019, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000102, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000102, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000102),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000102, 0, 0, 650, 500, now) {
		t.Fatalf("expected Saitama basic attack #1")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on cooldown after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000102, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected back-to-back basic attack spam to fail")
	}
	cap.drain()

	// 2. Space charge start -> 15s server CD + wire 1579 swap -> 377311; release -> 377301 keeping ~15s CD & blocking recast.
	if !c.executeActorSkill(room, 101, 10000102, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space charge start")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 377311 || swaps[0].EndTimeMS != 0 {
		t.Fatalf("expected wire 1579 swap -> 377311 (0ms toggle CD), got %+v", swaps)
	}
	if !c.executeActorSkill(room, 101, 10000102, 2, 0, 700, 500, time.Now().UnixMilli()+10) {
		t.Fatalf("expected Space release")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterRel := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 377301 || swaps[0].EndTimeMS <= uint64(afterRel+10000) {
		t.Fatalf("expected release wire 1579 -> 377301 keeping >10s CD, got %+v", swaps)
	}
	if c.executeActorSkill(room, 101, 10000102, 2, 0, 700, 500, afterRel+20) {
		t.Fatalf("expected Space recast immediately after release to be blocked")
	}

	// 3. Death during Space charge swaps slot 2 back -> 377301 preserving server CD.
	bs.ClearSlotCooldown(101, 2)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	if !c.executeActorSkill(room, 101, 10000102, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Space charge start")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000102, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000102, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 377301 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+10000) {
		t.Fatalf("expected death during Space charge to revert -> 377301 keeping >10s CD, got %+v", swaps)
	}
}
