package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestAquamanDispatchRealDamageEArmAndSpaceCharge(t *testing.T) {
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
		aqID    uint32 = 1101
		enemyID uint32 = 1102
	)
	room := roomMgr.CreateRoom("aquaman-test", 1, 1, 1, 0, aqID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, aqID, 10000110)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, aqID, 10000110)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, aqID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(aqID, 6000, 1, 10000110, 500, 500)
	bs.SetMemberMP(aqID, 100, 100, 0, 0)
	bs.AddMember(enemyID, 8000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, aqID, 10000110)
	aq := beh.(*game.AquamanBehavior)
	spawnCtx := &game.ActorContext{ActorID: aqID, TankID: 10000110, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000110)}
	c.dispatchActionResult(room, aqID, 10000110, 0, aq.OnSpawnResult(spawnCtx))

	// 1. Cast E -> preserves 385121 (enhanced 3rd shot) AND applies 385202 dash buff
	if !c.executeActorSkill(room, aqID, 10000110, 1, 0, 900, 500, now) {
		t.Fatalf("expected Aquaman E cast")
	}
	if !bs.HasBuffFromCaster(aqID, 385121, aqID, now+10) || !bs.HasBuffFromCaster(aqID, 385202, aqID, now+10) {
		t.Fatalf("expected E to apply BOTH 385121 and 385202")
	}

	// 2. Cast R1 -> real cone damage reduces enemy HP
	enemyBefore := bs.States[enemyID].HP
	if !c.executeActorSkill(room, aqID, 10000110, 10, 0, 620, 500, now+20) {
		t.Fatalf("expected Aquaman R1 cast")
	}
	enemyAfter := bs.States[enemyID].HP
	if enemyAfter >= enemyBefore {
		t.Fatalf("expected real R1 HP loss on enemy, before=%d after=%d", enemyBefore, enemyAfter)
	}

	// 3. Space charge -> IsMoveLocked + ImmuneMS, 385316 blocks <750ms and allows >=750ms recast
	if !c.executeActorSkill(room, aqID, 10000110, 2, 0, 500, 500, now+600) {
		t.Fatalf("expected Aquaman Space charge start")
	}
	if !aq.IsMoveLocked(now + 650) {
		t.Fatalf("expected Aquaman move-locked during Space charge")
	}
	if bs.CanCastSlot(aqID, 2, now+100) {
		t.Fatalf("expected Space recast blocked by 385316 before 750ms")
	}
	if !bs.CanCastSlot(aqID, 2, now+900) {
		t.Fatalf("expected Space recast allowed after 750ms when 385316 expires")
	}
	deathRes := aq.OnTakeDamage(&game.ActorContext{ActorID: aqID, TankID: 10000110, Camp: 1, PosX: 500, PosY: 500, Killed: true}, enemyID, 9999, false)
	if !deathRes.ClearImmune || len(deathRes.SkillStops) != 1 || deathRes.SkillStops[0].SkillID != 385301 {
		t.Fatalf("expected ClearImmune and SkillStop 385301 on death during Space charge, got %+v", deathRes)
	}
}
