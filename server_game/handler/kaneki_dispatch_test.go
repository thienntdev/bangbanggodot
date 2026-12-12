package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestKanekiDispatchHPCostStunSpaceAndDamageCap(t *testing.T) {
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
		knID    uint32 = 7601
		enemyID uint32 = 7602
	)
	room := roomMgr.CreateRoom("kaneki-test", 1, 1, 1, 0, knID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, knID, 10000076)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, knID, 10000076)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, knID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(knID, 2000, 1, 10000076, 500, 500)
	bs.AddMember(enemyID, 10000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, knID, 10000076)
	kn := beh.(*game.KanekiBehavior)
	spawnCtx := &game.ActorContext{ActorID: knID, TankID: 10000076, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000076)}
	kn.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, knID, 10000076, 0, kn.OnSpawnResult(spawnCtx))

	// 1. Casting R (slot 10) costs 20% current HP (2000 -> 1600), deals real cone damage, grants 350111 (+10% heal) BEFORE 10% MaxHP heal -> 1600 + 220 = 1820
	if !c.executeActorSkill(room, knID, 10000076, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kaneki R cast")
	}
	if bs.States[enemyID].HP >= 10000 {
		t.Fatalf("expected Kaneki R cone to deal real damage to enemy, got HP=%d", bs.States[enemyID].HP)
	}
	if bs.States[knID].HP != 1820 {
		t.Fatalf("expected Kaneki HP=1820 (2000 -20%% +10%%*1.1 MaxHP heal), got %d", bs.States[knID].HP)
	}

	// 2. Space (slot 2) is castable while stunned (iUseInStun=1) and activates 350302 5% MaxHP damage cap BEFORE shield absorption
	bs.ApplyBuff(game.BuffEvent{TargetID: knID, TemplateID: 346303, Stacks: 1, DurationMS: 1000}, enemyID, time.Now().UnixMilli())
	if !c.executeActorSkill(room, knID, 10000076, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kaneki Space (iUseInStun=1) castable while stunned")
	}
	if !bs.HasBuffFromCaster(knID, 350302, knID, time.Now().UnixMilli()) {
		t.Fatalf("expected 350302 5%% damage cap buff active")
	}

	// With a 500 shield active, 1000 incoming damage is capped to 5% MaxHP (100) BEFORE shield -> shield becomes 400 and HP stays unchanged
	c.dispatchActionResult(room, knID, 10000076, 0, game.ActionResult{
		Shields: []game.ShieldEvent{{TargetID: knID, Amount: 500}},
	})
	hpBeforeCap := bs.States[knID].HP
	c.dispatchActionResult(room, enemyID, 10000019, 1, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape:       "circle",
			Template:    999999,
			StartX:      500,
			StartY:      500,
			DestX:       500,
			DestY:       500,
			Radius:      200,
			School:      "true",
			RawOverride: 1000,
			DamageMult:  1.0,
		}},
	})
	if bs.States[knID].Shield != 400 || bs.States[knID].HP != hpBeforeCap {
		t.Fatalf("expected EffectType 48 (350302) to cap 1000 damage to 100 BEFORE 500 shield (shield=400, hp=%d), got shield=%d hp=%d", hpBeforeCap, bs.States[knID].Shield, bs.States[knID].HP)
	}
}
