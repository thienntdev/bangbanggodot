package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestShadowbladeDispatchRealDamageShieldAndMoveLock(t *testing.T) {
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
		sbID    uint32 = 1081
		enemyID uint32 = 1082
	)
	room := roomMgr.CreateRoom("shadowblade-test", 1, 1, 1, 0, sbID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, sbID, 10000108)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, sbID, 10000108)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, sbID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(sbID, 5000, 1, 10000108, 500, 500)
	bs.SetMemberMP(sbID, 100, 100, 0, 0)
	bs.AddMember(enemyID, 8000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, sbID, 10000108)
	sb := beh.(*game.ShadowbladeBehavior)
	spawnCtx := &game.ActorContext{ActorID: sbID, TankID: 10000108, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000108)}
	c.dispatchActionResult(room, sbID, 10000108, 0, sb.OnSpawnResult(spawnCtx))

	// 1. Verify MoveSpeed bonus from 383102 at 100 MP (+50% move speed)
	speedBonus := game.AttrBonusLocked(bs.States[sbID], now, game.AttrMoveSpeed)
	if speedBonus < 0.49 {
		t.Fatalf("expected 383102 +50%% MoveSpeed bonus at 100 MP, got %v", speedBonus)
	}

	// 2. Real basic-attack damage through BattleState -> HP loss on enemy
	enemyBefore := bs.States[enemyID].HP
	if !c.executeActorSkill(room, sbID, 10000108, 0, 0, 620, 500, now) {
		t.Fatalf("expected Shadowblade basic attack cast")
	}
	positions := map[uint32]*game.MemberPos{
		sbID:    {X: 500, Y: 500},
		enemyID: {X: 620, Y: 500},
	}
	for step := 1; step <= 10; step++ {
		time.Sleep(25 * time.Millisecond)
		tr := bs.Tick(positions)
		if len(tr.BulletHits) > 0 {
			break
		}
	}
	enemyAfter := bs.States[enemyID].HP
	if enemyAfter >= enemyBefore {
		t.Fatalf("expected real basic-attack HP loss on enemy, before=%d after=%d", enemyBefore, enemyAfter)
	}

	// 3. Cast R (383401) -> grants 383402 basic-absorb shield, then enemy basic attack heals Shadowblade
	if !c.executeActorSkill(room, sbID, 10000108, 10, 0, 500, 500, now+20) {
		t.Fatalf("expected Shadowblade R cast")
	}
	if !bs.HasBuffFromCaster(sbID, 383402, sbID, now+25) {
		t.Fatalf("expected 383402 basic-absorb buff on Shadowblade after R hit")
	}
	bs.States[sbID].HP = 3000
	sbHPBefore := bs.States[sbID].HP
	if !c.executeActorSkill(room, enemyID, 10000019, 0, 0, 500, 500, now+30) {
		t.Fatalf("expected enemy basic attack cast")
	}
	for step := 1; step <= 10; step++ {
		time.Sleep(25 * time.Millisecond)
		bs.Tick(positions)
	}
	sbHPAfter := bs.States[sbID].HP
	if sbHPAfter <= sbHPBefore {
		t.Fatalf("expected 383402 to absorb enemy basic attack and heal Shadowblade, before=%d after=%d", sbHPBefore, sbHPAfter)
	}

	// 4. Space windup + dash: IsMoveLocked is true during windup
	if !c.executeActorSkill(room, sbID, 10000108, 2, 0, 900, 500, now+500) {
		t.Fatalf("expected Shadowblade Space cast")
	}
	if !sb.IsMoveLocked(now + 550) {
		t.Fatalf("expected Shadowblade move-locked during Space windup")
	}
}
