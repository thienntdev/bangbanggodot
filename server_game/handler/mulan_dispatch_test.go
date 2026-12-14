package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestMulanDispatch_Passive5Hit_ELivePos_SpaceSkipStruct_R1R2(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mulan-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000099)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000099)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 600, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000099, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 600, 500)
	// Add an enemy turret structure inside Space rect
	bs.AddSummonedNPC(9001, 10001, 580, 500, 5000, 5000, 0, 0, 2, 0, "energy_tower")
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000099)
	ml := beh.(*game.MulanBehavior)
	spawnRes := ml.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000099, Camp: 1})
	c.dispatchActionResult(room, 101, 10000099, 0, spawnRes)

	// 1) Passive 5-hit proc via Space + 4 basic hits -> verify real HP loss & silence 374122, and turret 9001 takes 0 dmg from Space!
	if !c.executeActorSkill(room, 101, 10000099, 2, 0, 800, 500, now) {
		t.Fatalf("expected Space charge start")
	}
	hp202Before := bs.States[202].HP
	hpTurretBefore := bs.NPCs[9001].HP
	if !c.executeActorSkill(room, 101, 10000099, 2, 0, 800, 500, now+100) {
		t.Fatalf("expected Space manual release")
	}
	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Space to damage 202")
	}
	if bs.NPCs[9001].HP != hpTurretBefore {
		t.Fatalf("expected Space SkipStructures=true so turret takes 0 dmg, lost %d", hpTurretBefore-bs.NPCs[9001].HP)
	}
	// Verify Space 20s CD was preserved after release
	if cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli()); cds[2] <= time.Now().UnixMilli() {
		t.Fatalf("expected Space CD to be preserved after release, got %v", cds)
	}

	// 4 more basic hits -> 5th hit triggers 8% MaxHP + 374122 silence!
	for i := 0; i < 4; i++ {
		r := beh.OnBulletHit(&game.ActorContext{ActorID: 101, TankID: 10000099, Camp: 1}, 374100, 202)
		c.dispatchActionResult(room, 101, 10000099, 0, r)
	}
	if !bs.HasBuffFromCaster(202, 374122, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 5th hit to apply silence 374122 to 202")
	}

	// 2) R1 (374401) at (600, 500) -> 500ms land hits 202 & unlocks R2 -> R2 dashes to 202 & preserves R CD
	hpBeforeR1 := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000099, 10, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R1 cast")
	}
	if bs.States[202].HP != hpBeforeR1 {
		t.Fatalf("expected R1 not to deal damage at t=0")
	}
	time.Sleep(550 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeR1 {
		t.Fatalf("expected R1 500ms land to damage 202")
	}
	if !c.executeActorSkill(room, 101, 10000099, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R2 cast")
	}
	if cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli()); cds[10] <= time.Now().UnixMilli() {
		t.Fatalf("expected R CD to be preserved after R2 cast, got %v", cds)
	}
}

func TestMulanDispatch_Slot0CDAndSpaceWireSwapDeathRevert(t *testing.T) {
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

	room := roomMgr.CreateRoom("mulan-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000099)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000099)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000099, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000099, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000099, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000099),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000099, 0, 0, 620, 500, now) {
		t.Fatalf("expected Mulan basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on CD after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000099, 0, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected back-to-back basic attack spam to be rejected")
	}
	cap.drain()

	// 2. Space charge start -> 20s server CD + IsMoveLocked=true + wire 1579 swap slot 2 -> 374321; release -> 374301 keeping >15s CD & blocking recast.
	if !c.executeActorSkill(room, 101, 10000099, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space charge start")
	}
	if !beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli() + 20) {
		t.Fatalf("expected Mulan IsMoveLocked=true while charging Space")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 374321 {
		t.Fatalf("expected wire 1579 swap -> 374321, got %+v", swaps)
	}
	if !c.executeActorSkill(room, 101, 10000099, 2, 0, 800, 500, time.Now().UnixMilli()+50) {
		t.Fatalf("expected Space manual release")
	}
	if beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected Mulan IsMoveLocked=false after Space release")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterRel := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 374301 || swaps[0].EndTimeMS <= uint64(afterRel+15000) {
		t.Fatalf("expected release wire 1579 -> 374301 keeping >15s CD, got %+v", swaps)
	}
	if c.executeActorSkill(room, 101, 10000099, 2, 0, 800, 500, afterRel+20) {
		t.Fatalf("expected Space recast immediately after release to be blocked")
	}

	// 3. Death while Space charge active swaps slot 2 back to 374301 preserving CD.
	bs.ClearSlotCooldown(101, 2)
	if !c.executeActorSkill(room, 101, 10000099, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Space charge start")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000099, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000099, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) == 0 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 374301 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+15000) {
		t.Fatalf("expected death during Space charge to revert -> 374301 preserving CD, got %+v", swaps)
	}
}
