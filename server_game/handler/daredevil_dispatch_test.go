package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestDaredevilDispatchCastCostLedgerAndEraseProjectiles(t *testing.T) {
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
		ddID    uint32 = 1151
		enemyID uint32 = 1152
	)
	room := roomMgr.CreateRoom("dd-test", 1, 1, 1, 0, ddID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, ddID, 10000115)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, ddID, 10000115)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, ddID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(ddID, 4000, 1, 10000115, 500, 500)
	bs.AddMember(enemyID, 6000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, ddID, 10000115)
	dd := beh.(*game.DaredevilBehavior)
	spawnCtx := &game.ActorContext{ActorID: ddID, TankID: 10000115, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000115)}
	dd.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, ddID, 10000115, 0, dd.OnSpawnResult(spawnCtx))

	// 1. Casting E costs 15% current HP (4000 -> 3400) and activates 391113 ledger
	if !c.executeActorSkill(room, ddID, 10000115, 1, 0, 700, 500, now) {
		t.Fatalf("expected Daredevil E cast")
	}
	if bs.States[ddID].HP != 3400 {
		t.Fatalf("expected Daredevil HP=3400 (85%% of 4000) after E cast, got %d", bs.States[ddID].HP)
	}
	if !bs.HasBuffFromCaster(ddID, 391113, ddID, time.Now().UnixMilli()) {
		t.Fatalf("expected 391113 ledger buff active after E cast")
	}

	// 2. Space EraseProjectiles removes active enemy bullet within 240px and damages enemy in 192px
	bs.AddBullet(&game.BulletFlight{
		ID:        9991,
		OwnerID:   enemyID,
		Camp:      2,
		Template:  301100,
		StartX:    550,
		StartY:    500,
		DestX:     400,
		DestY:     500,
		Speed:     500,
		StartTime: time.Now().UnixMilli(),
		LifeMS:    1000,
	})
	spRes := dd.OnUseSkill(&game.ActorContext{
		ActorID: ddID, TankID: 10000115, Camp: 1, PosX: 500, PosY: 500, HP: 3400, MaxHP: 4000,
	}, 2, 0, 500, 500)
	spExec := spRes.Delayed[0].RunEx(&game.DelayedContext{PosX: 500, PosY: 500})
	enemyBefore := bs.States[enemyID].HP
	c.dispatchActionResult(room, ddID, 10000115, 2, spExec)
	if _, exists := bs.Bullets[9991]; exists {
		t.Fatalf("expected enemy bullet 9991 erased by Daredevil Space 240px erase")
	}
	if bs.States[enemyID].HP >= enemyBefore {
		t.Fatalf("expected Space 192px AoE to damage enemy, before=%d after=%d", enemyBefore, bs.States[enemyID].HP)
	}
}
