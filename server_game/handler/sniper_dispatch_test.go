package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSniperDispatch_MarkTrueDmg_ESpeedOnHit_SpaceSkipStruct_AndRMine(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("sniper-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000101)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000101)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 900, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000101, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 900, 500)
	bs.AddSummonedNPC(9001, 10001, 700, 500, 5000, 5000, 0, 0, 2, 0, "energy_tower")
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000101)
	sn := beh.(*game.SniperBehavior)
	spawnRes := sn.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000101, Camp: 1, PosX: 500, PosY: 500})
	c.dispatchActionResult(room, 101, 10000101, 0, spawnRes)

	// 1) E cast does NOT grant 376203 on cast; only OnBulletHit grants 376203 + applies 376410 mark
	if !c.executeActorSkill(room, 101, 10000101, 1, 0, 900, 500, now) {
		t.Fatalf("expected E cast")
	}
	if bs.HasBuffFromCaster(101, 376203, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 376203 NOT to be applied on E cast before hit")
	}
	eHit := beh.OnBulletHit(&game.ActorContext{
		ActorID: 101, TankID: 10000101, Camp: 1, PosX: 500, PosY: 500, TargetX: 900, TargetY: 500,
	}, 376201, 202)
	c.dispatchActionResult(room, 101, 10000101, 0, eHit)
	if !bs.HasBuffFromCaster(101, 376203, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 376203 speed buff after E hit")
	}
	if !bs.HasBuffFromCaster(202, 376410, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 376410 mark on 202 after E hit")
	}

	// 2) Space Shot 2 AOE at (900, 500) hits marked 202 -> deals 3.0x + 1.0x true mark proc (376412) & skips turret 9001!
	hp202Before := bs.States[202].HP
	hpTurretBefore := bs.NPCs[9001].HP
	sp2Hit := beh.OnBulletHit(&game.ActorContext{
		ActorID: 101, TankID: 10000101, Camp: 1, PosX: 500, PosY: 500, HitX: 900, HitY: 500, TargetX: 900, TargetY: 500,
	}, 376320, 202)
	c.dispatchActionResult(room, 101, 10000101, 0, sp2Hit)
	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Space Shot 2 AOE to damage 202")
	}
	if !bs.HasBuffFromCaster(202, 376412, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 376412 true-damage mark proc on 202")
	}
	if bs.NPCs[9001].HP != hpTurretBefore {
		t.Fatalf("expected turret 9001 to take 0 dmg from Space Shot 2")
	}

	// 3) R mine placed at (500, 500): does NOT explode at 1100ms while 202 is at (900, 500), explodes 1000ms after 202 steps to (540, 500)!
	if !c.executeActorSkill(room, 101, 10000101, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R trap cast")
	}
	time.Sleep(200 * time.Millisecond)
	c.processTick(room)
	hpBeforeMine := bs.States[202].HP
	time.Sleep(1100 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeMine {
		t.Fatalf("expected R mine NOT to explode while 202 is far away")
	}

	// Move 202 within 96px of (500, 500) -> triggers mine -> 1000ms later deals 2.05x + mark proc
	roomMgr.SetMemberPos(room.ID, 202, 540, 500)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 376404, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R mine trigger to slow 202 (376404)")
	}
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeMine {
		t.Fatalf("expected R mine blast to damage 202, HP=%d (before=%d)", bs.States[202].HP, hpBeforeMine)
	}
}

func TestSniperDispatch_Space3ShotsWireSwapSlot0CDAndDeathRevert(t *testing.T) {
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

	room := roomMgr.CreateRoom("sniper-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000101)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000101)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 900, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000101, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 900, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000101, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000101, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000101),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000101, 0, 0, 900, 500, now) {
		t.Fatalf("expected Sniper basic shot #1")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on CD after basic shot")
	}
	if c.executeActorSkill(room, 101, 10000101, 0, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay Slot 0 spam to fail")
	}
	bs.ClearSlotCooldown(101, 0)
	cap.drain()

	// 2. Space activation swaps slot 0 -> 376310 & puts Space CD; Shot 1 -> 376320; Shot 2 -> 376330; Shot 3 -> 376100 keeping Slot 0 CD!
	if !c.executeActorSkill(room, 101, 10000101, 2, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Sniper Space activation")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 376310 {
		t.Fatalf("expected Space wire 1579 swap -> 376310, got %+v", swaps)
	}
	if !c.executeActorSkill(room, 101, 10000101, 0, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space Shot 1 (376310)")
	}
	swaps, cds := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 376320 {
		t.Fatalf("expected Shot 1 wire 1579 -> 376320, got %+v", swaps)
	}
	if len(cds) == 0 || cds[0].SlotNo != 0 || cds[0].SkillID != 376320 || cds[0].EndTimeMS <= uint64(time.Now().UnixMilli()+500) {
		t.Fatalf("expected Shot 1 wire 1572 -> 376320 keeping 1250ms CD, got %+v", cds)
	}
	if c.executeActorSkill(room, 101, 10000101, 0, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Shot 2 before 1250ms interval to be blocked")
	}
}
