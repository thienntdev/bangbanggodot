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
