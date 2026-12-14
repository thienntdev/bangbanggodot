package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestThuyTinhDispatchWallMarksShatterAndIceRescue(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	const (
		ttID    uint32 = 7901
		enemyID uint32 = 7902
	)
	room := roomMgr.CreateRoom("thuytinh-test", 1, 1, 1, 0, ttID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, ttID, 10000079)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, ttID, 10000079)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, ttID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(ttID, 2500, 1, 10000079, 500, 500)
	bs.AddMember(enemyID, 10000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, ttID, 10000079)
	tt := beh.(*game.ThuyTinhBehavior)
	spawnCtx := &game.ActorContext{ActorID: ttID, TankID: 10000079, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000079)}
	tt.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, ttID, 10000079, 0, tt.OnSpawnResult(spawnCtx))

	// 1. E (slot 1) at (700,500) deals real energy damage, applies 2 marks (353201), and spawns dynamic water walls
	if !c.executeActorSkill(room, ttID, 10000079, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected ThuyTinh E cast")
	}
	if bs.States[enemyID].HP >= 10000 {
		t.Fatalf("expected E rect to deal energy damage, got HP=%d", bs.States[enemyID].HP)
	}
	if !bs.HasBuffFromCaster(enemyID, 353201, ttID, time.Now().UnixMilli()) {
		t.Fatalf("expected E to apply 2nd mark (353201) on enemy")
	}
	bWalls, _ := bs.SkillWallsSnapshot(time.Now().UnixMilli())
	if len(bWalls) == 0 {
		t.Fatalf("expected E to register dynamic water walls in BattleState")
	}
	// Normal non-ThroughWalls bullet fired by enemy toward ThuyTinh is blocked by the dynamic water wall at (700, 500)
	bs.AddBullet(&game.BulletFlight{
		ID:        7991,
		OwnerID:   enemyID,
		Camp:      2,
		Template:  301100,
		StartX:    760,
		StartY:    500,
		DestX:     500,
		DestY:     500,
		Speed:     1000,
		StartTime: time.Now().UnixMilli() - 100,
		LifeMS:    1000,
	})
	_ = bs.Tick(map[uint32]*game.MemberPos{ttID: {X: 500, Y: 500}, enemyID: {X: 760, Y: 500}})
	if _, stillFlying := bs.Bullets[7991]; stillFlying {
		t.Fatalf("expected normal bullet 7991 blocked by E dynamic water wall")
	}
	// Cancel wall (353501) clears dynamic water walls
	if !c.executeActorSkill(room, ttID, 10000079, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected ThuyTinh E cancel cast")
	}
	bWallsAfter, _ := bs.SkillWallsSnapshot(time.Now().UnixMilli())
	if len(bWallsAfter) != 0 {
		t.Fatalf("expected 353501 cancel to clear dynamic water walls, got %d", len(bWallsAfter))
	}

	// 2. Stack 3 more marks via basic hits -> frozen (353205), then R (slot 10) shatters + deals missing HP dmg + resets R CD
	hitCtx := &game.ActorContext{ActorID: ttID, TankID: 10000079, Camp: 1, PosX: 500, PosY: 500, EnergyAttack: 237, Config: game.GetTankConfig(10000079)}
	for i := 0; i < 3; i++ {
		c.dispatchActionResult(room, ttID, 10000079, 0, tt.OnBulletHit(hitCtx, 353100, enemyID))
	}
	if !bs.HasBuffFromCaster(enemyID, 353205, ttID, time.Now().UnixMilli()) {
		t.Fatalf("expected 5th mark to freeze enemy (353205)")
	}
	hpBeforeR := bs.States[enemyID].HP
	if !c.executeActorSkill(room, ttID, 10000079, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected ThuyTinh R cast")
	}
	rLoss := hpBeforeR - bs.States[enemyID].HP
	if rLoss < 500 {
		t.Fatalf("expected R + shatter (1.75x + 2.25x + 15%% missing HP) to deal >=500 dmg, got %d", rLoss)
	}
	if bs.IsSlotOnCooldown(ttID, 10, time.Now().UnixMilli()) {
		t.Fatalf("expected R shatter to reset R cooldown to 0")
	}

	// 3. 353123 does NOT double-heal in buff_system.go (ice rescue = 4 * 3.75% = ~15% MaxHP only)
	bs.States[ttID].HP = 1
	rescueRes := tt.OnTakeDamage(&game.ActorContext{ActorID: ttID, TankID: 10000079, Rescued: true}, enemyID, 5000, true)
	c.dispatchActionResult(room, ttID, 10000079, 0, rescueRes)
	positions := map[uint32]*game.MemberPos{ttID: {X: 500, Y: 500}, enemyID: {X: 700, Y: 500}}
	for tick := 0; tick < 4; tick++ {
		for k, b := range bs.States[ttID].ActiveBuffs {
			if b.TemplateID == 353123 && b.NextTickAt > 0 {
				b.NextTickAt = time.Now().UnixMilli() - 10
				bs.States[ttID].ActiveBuffs[k] = b
			}
		}
		bs.Tick(positions)
	}
	if bs.States[ttID].HP != 1 {
		t.Fatalf("expected 353123 not to double-tick in buff_system.go (Delayed handles 4x3.75%%), got HP=%d", bs.States[ttID].HP)
	}
	// Breaking ice early via Space clears DamageImmuneUntil (ClearImmune: true)
	if !c.executeActorSkill(room, ttID, 10000079, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space cast while in ice to break ice early")
	}
	if bs.States[ttID].DamageImmuneUntil > time.Now().UnixMilli() {
		t.Fatalf("expected ClearImmune: true to clear DamageImmuneUntil when breaking ice early")
	}
}

func TestThuyTinhDispatch_EWallToggleWireSwapKeepsCooldown(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(7901, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("thuytinh-cd", 1, 1, 1, 0, 7901, nil)
	roomMgr.AddMember(room.ID, 7902, nil, 2)
	roomMgr.SetMemberTank(room.ID, 7901, 10000079)
	roomMgr.SetMemberTank(room.ID, 7902, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 7901, 10000079)
	roomMgr.InitMemberBehavior(room.ID, 7902, 10000019)
	roomMgr.SetMemberPos(room.ID, 7901, 500, 500)
	roomMgr.SetMemberPos(room.ID, 7902, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(7901, 2500, 1, 10000079, 500, 500)
	bs.AddMember(7902, 5000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 7901, 10000079, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		ActorID: 7901, TankID: 10000079, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000079),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS & rejects immediate spam.
	if !c.executeActorSkill(room, 7901, 10000079, 0, 0, 700, 500, now) {
		t.Fatalf("expected basic attack #1 to succeed")
	}
	if c.executeActorSkill(room, 7901, 10000079, 0, 0, 700, 500, now+10) {
		t.Fatalf("expected back-to-back Slot 0 cast to be rejected")
	}
	cap.drain()

	// 2. Place E wall -> server gets 10s CD on slot 1, wire 1579 swaps slot 1 -> 353501 keeping server CD.
	if !c.executeActorSkill(room, 7901, 10000079, 1, 0, 700, 500, now+20) {
		t.Fatalf("expected E wall cast to succeed")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 353501 {
		t.Fatalf("expected wire 1579 swap -> 353501 on wall placement, got %+v", swaps)
	}
	if cds := bs.GetActiveCooldowns(7901, time.Now().UnixMilli()); cds[1] <= time.Now().UnixMilli()+7000 {
		t.Fatalf("expected server slot 1 10s CD during active wall, got %v", cds)
	}

	// 3. Cancel wall (353501) -> wire 1579 reverts -> 353201 keeping ~10s CD & blocks immediate E recast.
	if !c.executeActorSkill(room, 7901, 10000079, 1, 0, 700, 500, now+100) {
		t.Fatalf("expected E wall cancel (353501) to succeed")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterCancel := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 353201 || swaps[0].EndTimeMS <= uint64(afterCancel+7000) {
		t.Fatalf("expected wire 1579 revert -> 353201 preserving >7s CD, got %+v", swaps)
	}
	if c.executeActorSkill(room, 7901, 10000079, 1, 0, 700, 500, afterCancel+20) {
		t.Fatalf("expected E recast immediately after wall cancel to be blocked by cooldown")
	}

	// 4. R via slot 3 alias -> executes R and emits wire 1572 normalized to SlotNo=10.
	cap.drain()
	if !c.executeActorSkill(room, 7901, 10000079, 3, 0, 700, 500, afterCancel+30) {
		t.Fatalf("expected ThuyTinh R via slot 3 to succeed")
	}
	_, rCDs := collectWireSwapAndCD(t, cap.drain())
	if len(rCDs) != 1 || rCDs[0].SlotNo != 10 || rCDs[0].SkillID != 353101 {
		t.Fatalf("expected R wire 1572 normalized to SlotNo=10, got %+v", rCDs)
	}
}
