package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func setupHadesDispatchHarness(t *testing.T) (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *game.HadesBehavior) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test-hades",
	}

	r := roomMgr.CreateRoom("Hades Dispatch", 1, 1, 1, 0, 101, nil)
	r.MapID = 12
	roomMgr.AddMember(r.ID, 201, nil, 2)
	roomMgr.AddMember(r.ID, 202, nil, 2)
	roomMgr.SetMemberTank(r.ID, 101, 10000092)
	roomMgr.SetMemberTank(r.ID, 201, 10000019)
	roomMgr.SetMemberTank(r.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(r.ID, 101, 10000092)
	roomMgr.InitMemberBehavior(r.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(r.ID, 202, 10000019)
	roomMgr.SetMemberPos(r.ID, 101, 500, 500)
	roomMgr.SetMemberPos(r.ID, 201, 700, 500)
	roomMgr.SetMemberPos(r.ID, 202, 1400, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3200, 1, 10000092, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 700, 500)
	bs.AddMember(202, 5000, 2, 10000019, 1400, 500)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	r.Battle = bs

	beh := roomMgr.GetMemberBehavior(r.ID, 101, 10000092).(*game.HadesBehavior)
	spCtx := &game.ActorContext{
		RoomID:  r.ID,
		ActorID: 101,
		TankID:  10000092,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000092),
		Bounds:  bs.MapBounds,
	}
	beh.OnSpawn(spCtx)
	spRes := beh.OnSpawnResult(spCtx)
	c.dispatchActionResult(r, 101, 10000092, 0, spRes)
	return c, roomMgr, r, bs, beh
}

func TestHadesDispatchIndependentEBanksHPLossAndNPCReduce(t *testing.T) {
	c, rm, r, bs, beh := setupHadesDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Add enemy turret 9001 at (750, 500) to test 0.5x StructureDmgMult & 367100 NPC -15% R CD
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*game.MapNPC)
	}
	bs.NPCs[9001] = &game.MapNPC{
		ID: 9001, Template: 1000002, X: 750, Y: 500, HP: 5000, MaxHP: 5000,
		Camp: 2, Width: 100, Height: 100, Type: 4, Alive: true,
	}
	hp201Before := bs.States[201].HP
	npcBefore := bs.NPCs[9001].HP

	// 1. Cast Ranged E (1) toward (750, 500) hitting 201 (200px) & turret 9001 (250px)
	if !c.executeActorSkill(r, 101, 10000092, 1, 0, 750, 500, now) {
		t.Fatal("expected Ranged E to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 1, now) {
		t.Fatal("expected slot 1 on CD after Ranged E")
	}
	if bs.States[201].HP >= hp201Before || bs.NPCs[9001].HP >= npcBefore {
		t.Fatalf("expected Ranged E cone to damage enemy 201 and turret 9001")
	}
	if !bs.HasBuffFromCaster(201, 367203, 101, now) || !bs.HasBuffFromCaster(201, 367202, 101, now) {
		t.Fatal("expected Ranged E marks 367202..367203 active on 201")
	}

	// SlotOnCD rejects second Ranged E immediately
	if c.executeActorSkill(r, 101, 10000092, 1, 0, 750, 500, now+10) {
		t.Fatal("expected second Ranged E on CD to be rejected")
	}

	// 2. Press R (10) -> switches to Melee, slot 1 independent Melee E is READY (0ms CD)
	if !c.executeActorSkill(r, 101, 10000092, 10, 0, 500, 500, now+20) {
		t.Fatal("expected R toggle to Melee to succeed")
	}
	if bs.IsSlotOnCooldown(101, 1, now+20) {
		t.Fatal("expected Melee E independent bank to be 0ms CD after R toggle")
	}
	if !bs.HasBuffFromCaster(101, 367401, 101, now+20) || !bs.HasBuffFromCaster(101, 367406, 101, now+20) {
		t.Fatal("expected melee buffs 367401 & 367406 on Hades")
	}

	// 3. Put enemy 201 at 650,500 (150px) WITH giant shield (0 HP loss) and cast Melee E -> MUST NOT grant 367602/367603!
	rm.SetMemberPos(r.ID, 201, 650, 500)
	bs.AddShield(201, 10000, 0)
	if !c.executeActorSkill(r, 101, 10000092, 1, 0, 650, 500, now+40) {
		t.Fatal("expected Melee E cast to succeed")
	}
	if bs.HasBuffFromCaster(101, 367602, 101, now+40) || bs.HasBuffFromCaster(101, 367603, 101, now+40) {
		t.Fatal("expected Melee E hitting only shield (0 HP loss) NOT to trigger 367602/367603")
	}

	// 3b. Remove shield on 201 (clear slot 1 CD), cast Melee E hitting unshielded enemy 201 -> MUST grant 367602+367603!
	bs.ClearSlotCooldown(101, 1)
	bs.States[201].Shield = 0
	bs.States[201].ShieldBuckets = nil
	if !c.executeActorSkill(r, 101, 10000092, 1, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Melee E unshielded cast to succeed")
	}
	if !bs.HasBuffFromCaster(101, 367602, 101, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(101, 367603, 101, time.Now().UnixMilli()) {
		t.Fatal("expected Melee E dealing HP loss to 201 to grant 367602 and 367603")
	}

	// 3c. Verify Melee E hitting ONLY an enemy NPC (CountNPCHitsInCallback) also triggers 367602+367603!
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 101, InstID: 367602}, 101, time.Now().UnixMilli())
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 101, InstID: 367603}, 101, time.Now().UnixMilli())
	bs.ClearSlotCooldown(101, 1)
	rm.SetMemberPos(r.ID, 201, 1400, 1200) // out of 192px range
	bs.NPCs[9002] = &game.MapNPC{
		ID: 9002, Template: 1000002, X: 620, Y: 500, HP: 5000, MaxHP: 5000,
		Camp: 2, Width: 80, Height: 80, Type: 4, Alive: true,
	}
	if !c.executeActorSkill(r, 101, 10000092, 1, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Melee E NPC cast to succeed")
	}
	if !bs.HasBuffFromCaster(101, 367602, 101, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(101, 367603, 101, time.Now().UnixMilli()) {
		t.Fatal("expected Melee E hitting only NPC 9002 to trigger 367602 and 367603 via CountNPCHitsInCallback")
	}
	delete(bs.NPCs, 9002)

	// Break shield on 201, clear server CD on R, switch R back to Ranged -> fire 367100 bullet at turret 9001 -> verify -15% R CD on NPC hit!
	bs.ClearSlotCooldown(101, 10)
	if !c.executeActorSkill(r, 101, 10000092, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R toggle back to Ranged to succeed")
	}
	rCDEndBefore := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[10]
	if !c.executeActorSkill(r, 101, 10000092, 0, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatal("expected 367100 ranged basic to fire")
	}
	for _, b := range bs.Bullets {
		b.StartTime -= 450
	}
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 1400, Y: 1200},
		202: {X: 1400, Y: 500},
	}
	tickRes := bs.Tick(positions)
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tickRes)
	rCDEndAfter := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[10]
	if rCDEndAfter >= rCDEndBefore {
		t.Fatalf("expected 367100 NPC hit to reduce R CD by 15%%: before=%d after=%d", rCDEndBefore, rCDEndAfter)
	}

	// Verify beh.OnTick clears expired enhanced alternate (367124 at +2s -> 367120) and then enhanced (367602 at +5s -> 367110)
	bs.ClearSlotCooldown(101, 10)
	bs.ClearSlotCooldown(101, 0)
	c.executeActorSkill(r, 101, 10000092, 10, 0, 500, 500, time.Now().UnixMilli())
	c.executeActorSkill(r, 101, 10000092, 0, 0, 600, 500, time.Now().UnixMilli())
	tBase := time.Now().UnixMilli()
	if swRes := beh.OnTick(&game.ActorContext{ActorID: 101}, tBase+3000); len(swRes.SlotSwaps) != 1 || swRes.SlotSwaps[0].SkillID != 367120 {
		t.Fatalf("expected OnTick(+3s) to swap Slot 0 from 367140 back to 367120, got %+v", swRes)
	}
	if swRes2 := beh.OnTick(&game.ActorContext{ActorID: 101}, tBase+6000); len(swRes2.SlotSwaps) != 1 || swRes2.SlotSwaps[0].SkillID != 367110 {
		t.Fatalf("expected OnTick(+6s) to swap Slot 0 back to 367110 after 367602 expires, got %+v", swRes2)
	}
}

func TestHadesDispatchSpaceLiveArrivePushAndEscapeStun(t *testing.T) {
	c, rm, r, bs, beh := setupHadesDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Move 201 within 480px (at 800, 500) and 202 nearby (880, 500)
	rm.SetMemberPos(r.ID, 201, 800, 500)
	rm.SetMemberPos(r.ID, 202, 880, 500)

	// Cast Space locked onto 201
	if !c.executeActorSkill(r, 101, 10000092, 2, 201, 800, 500, now) {
		t.Fatal("expected Space cast on 201 at 300px to succeed")
	}
	if !beh.IsMoveLocked(now) {
		t.Fatal("expected Hades IsMoveLocked=true right after Space cast")
	}
	if !bs.HasBuffFromCaster(201, 367307, 101, now) {
		t.Fatal("expected root 367307 on locked target 201")
	}

	// Re-verify behavior OnUseSkill Delayed RunEx with live RoomManager movement:
	// Reset Space via fresh roomMgr/behavior invoke for deterministic Delayed execution without waiting 1010ms wall clock:
	beh.OnSpawn(&game.ActorContext{ActorID: 101})
	ctx := &game.ActorContext{
		RoomID:  r.ID,
		ActorID: 101,
		TankID:  10000092,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Bounds:  bs.MapBounds,
		Actors: []game.ActorPosSnapshot{
			{ID: 101, TankID: 10000092, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 201, TankID: 10000019, Camp: 2, X: 800, Y: 500, Alive: true},
			{ID: 202, TankID: 10000019, Camp: 2, X: 880, Y: 500, Alive: true},
		},
	}
	spRes := beh.OnUseSkill(ctx, 2, 201, 800, 500)
	vanRes := spRes.Delayed[0].RunEx(&game.DelayedContext{})
	c.dispatchActionResult(r, 101, 10000092, 2, vanRes)
	if !bs.IsCCImmune(101, time.Now().UnixMilli()) || !game.IsSchoolImmuneLocked(bs.States[101], "energy", time.Now().UnixMilli()) {
		t.Fatal("expected Hades vanish 367303 to grant CC + energy damage immunity in BattleState")
	}
	// Enemy buff during vanish must be rejected
	if applied, _, _ := bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 367120, InstID: 367120, DurationMS: 1500}, 201, time.Now().UnixMilli()); applied {
		t.Fatal("expected enemy buff on vanished Hades to be rejected")
	}

	// Simulate live target 201 moved from (800,500) -> (900,500) before arrival, and 202 at (950,500)
	rm.SetMemberPos(r.ID, 201, 900, 500)
	rm.SetMemberPos(r.ID, 202, 950, 500)
	liveArrive := &game.DelayedContext{
		Bounds: bs.MapBounds,
		Actors: c.buildActorSnapshots(r, bs, nil),
	}
	hp201Before := bs.States[201].HP
	hp202Before := bs.States[202].HP
	arrRes := spRes.Delayed[1].RunEx(liveArrive)
	c.dispatchActionResult(r, 101, 10000092, 2, arrRes)

	hx, hy := rm.GetMemberPos(r.ID, 101)
	if hx != 900 || hy != 500 {
		t.Fatalf("expected Hades to blink to live moved target pos (900,500), got (%d,%d)", hx, hy)
	}
	if bs.States[201].HP >= hp201Before || bs.States[202].HP >= hp202Before {
		t.Fatalf("expected 2.23x blast at arrival pos to damage both 201 and 202")
	}
	// Non-locked 202 inside 264px gets fear buffs & MoveType=1 push outward, while locked 201 does NOT get fear/push
	tNow := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(202, 367308, 101, tNow) || !bs.HasBuffFromCaster(202, 367313, 101, tNow) {
		t.Fatal("expected other enemy 202 inside domain to receive 367308+367313")
	}
	if bs.HasBuffFromCaster(201, 367308, 101, tNow) || bs.HasBuffFromCaster(201, 367321, 101, tNow) {
		t.Fatal("expected locked target 201 inside domain NOT to receive 367308 or 367321")
	}
	if !bs.HasBuffFromCaster(101, 367310, 101, tNow) {
		t.Fatal("expected Hades inside own domain to receive Unstoppable 367310")
	}

	// Locked target 201 walks >264px out of domain -> next domain tick applies continuous stun 367321
	rm.SetMemberPos(r.ID, 201, 1250, 500)
	tick1Res := arrRes.Delayed[0].RunEx(&game.DelayedContext{
		Bounds: bs.MapBounds,
		Actors: c.buildActorSnapshots(r, bs, nil),
	})
	c.dispatchActionResult(r, 101, 10000092, 2, tick1Res)
	if !bs.HasBuffFromCaster(201, 367321, 101, time.Now().UnixMilli()) {
		t.Fatal("expected escaped locked target 201 (>264px) to receive 367321 stun")
	}
}
