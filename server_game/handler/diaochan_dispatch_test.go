package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestDiaoChanDispatchMarksCharmAndWindupInterrupt(t *testing.T) {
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
		dcID    uint32 = 7401
		enemyID uint32 = 7402
	)
	room := roomMgr.CreateRoom("dc-test", 1, 1, 1, 0, dcID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, dcID, 10000074)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, dcID, 10000074)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, dcID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(dcID, 2000, 1, 10000074, 500, 500)
	bs.AddMember(enemyID, 10000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, dcID, 10000074)
	dc := beh.(*game.DiaoChanBehavior)
	spawnCtx := &game.ActorContext{ActorID: dcID, TankID: 10000074, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000074)}
	dc.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, dcID, 10000074, 0, dc.OnSpawnResult(spawnCtx))

	// 1. Basic attack 348100 does NOT stack marks; skill 348211 stacks marks & 5th hit deals EnergyAtk (282) true damage + 25% lifesteal
	bs.States[dcID].HP = 1000
	hitCtx := &game.ActorContext{ActorID: dcID, TankID: 10000074, Camp: 1, PosX: 500, PosY: 500, TargetX: 700, TargetY: 500, EnergyAttack: 282, Config: game.GetTankConfig(10000074)}
	if resBasic := dc.OnBulletHit(hitCtx, 348100, enemyID); resBasic.HasEffects() {
		t.Fatalf("expected basic attack 348100 not to apply marks, got %+v", resBasic)
	}
	for i := 0; i < 4; i++ {
		c.dispatchActionResult(room, dcID, 10000074, 1, dc.OnBulletHit(hitCtx, 348211, enemyID))
	}
	hpBefore5th := bs.States[enemyID].HP
	c.dispatchActionResult(room, dcID, 10000074, 1, dc.OnBulletHit(hitCtx, 348211, enemyID))
	if dmg := hpBefore5th - bs.States[enemyID].HP; dmg < 282 {
		t.Fatalf("expected 5th mark detonation to deal EnergyAtk (>=282) true damage, got %d", dmg)
	}
	if bs.States[dcID].HP <= 1000 {
		t.Fatalf("expected 25%% lifesteal heal on 5th mark detonation, got HP=%d", bs.States[dcID].HP)
	}

	// 2. R hit applies charm (348402, EffectType 62) blocking move/attack/skills + pulls enemy without extra damage
	hpBeforeCharm := bs.States[enemyID].HP
	rHit := dc.OnBulletHit(hitCtx, 348401, enemyID)
	c.dispatchActionResult(room, dcID, 10000074, 10, rHit)
	if bs.States[enemyID].HP != hpBeforeCharm {
		t.Fatalf("expected R charm pull AreaHit to have NoDamage: true, HP changed %d -> %d", hpBeforeCharm, bs.States[enemyID].HP)
	}
	nowMS := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(enemyID, 348402, dcID, nowMS) {
		t.Fatalf("expected 348402 charm buff active on enemy")
	}
	if bs.CanMove(enemyID, nowMS) || bs.CanCastSlot(enemyID, 0, nowMS) || bs.CanCastSlot(enemyID, 1, nowMS) || !bs.HasHardControl(enemyID, nowMS) {
		t.Fatalf("expected BuffEffectCharm (348402) to block move/basic/skills and report HasHardControl=true")
	}

	// 3. CC interrupt during Space 100ms windup cancels cast
	if !c.executeActorSkill(room, dcID, 10000074, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: dcID, TemplateID: 348123, Stacks: 1, DurationMS: 500}, enemyID, time.Now().UnixMilli())
	bs.ApplyBuff(game.BuffEvent{TargetID: dcID, TemplateID: 346303, Stacks: 1, DurationMS: 500}, enemyID, time.Now().UnixMilli())
	time.Sleep(150 * time.Millisecond)
	if len(bs.Bullets) != 0 {
		t.Fatalf("expected Space windup cancelled by stun CC, got %d bullets", len(bs.Bullets))
	}
}
