package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSwordGodDispatchEnergyEIgnoreArmorAndRInStun(t *testing.T) {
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
		sgID    uint32 = 8101
		enemyID uint32 = 8102
	)
	room := roomMgr.CreateRoom("swordgod-test", 1, 1, 1, 0, sgID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, sgID, 10000081)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, sgID, 10000081)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, sgID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 920, 500) // 420px -> 1.5x dist bonus

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(sgID, 2425, 1, 10000081, 500, 500)
	bs.AddMember(enemyID, 10000, 2, 10000019, 920, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, sgID, 10000081)
	sg := beh.(*game.SwordGodBehavior)
	bs.States[sgID].MaxMP = 100
	bs.States[sgID].MP = 100
	spawnCtx := &game.ActorContext{ActorID: sgID, TankID: 10000081, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000081)}
	sg.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, sgID, 10000081, 0, sg.OnSpawnResult(spawnCtx))
	if bs.States[sgID].MP != 0 {
		t.Fatalf("expected SwordGod initial MP=0, got %d", bs.States[sgID].MP)
	}

	// 1. R (slot 10) is castable while stunned, cleanses CC, and grants +50 MP + radial push
	bs.ApplyBuff(game.BuffEvent{TargetID: sgID, TemplateID: 346303, Stacks: 1, DurationMS: 1000}, enemyID, time.Now().UnixMilli())
	if !c.executeActorSkill(room, sgID, 10000081, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected SwordGod R castable while stunned")
	}
	if bs.States[sgID].MP != 50 {
		t.Fatalf("expected +50 MP from R, got %d", bs.States[sgID].MP)
	}
	if bs.IsStunned(sgID, time.Now().UnixMilli()) {
		t.Fatalf("expected R CleanseCC to remove stun")
	}

	// 2. E (slot 1) consumes 50 MP (1.25x), deals IgnoreArmor dist-scaled damage, and refunds 25 MP via 355204
	if !c.executeActorSkill(room, sgID, 10000081, 1, 0, 1000, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected SwordGod E cast")
	}
	time.Sleep(80 * time.Millisecond)
	positions := map[uint32]*game.MemberPos{sgID: {X: 500, Y: 500}, enemyID: {X: 920, Y: 500}}
	hitTriggered := false
	for i := 0; i < 12; i++ {
		tr := bs.Tick(positions)
		for _, bh := range tr.BulletHits {
			if bh.Template == 355201 {
				hitTriggered = true
				hitCtx := &game.ActorContext{
					ActorID: sgID, TankID: 10000081, Camp: 1,
					PosX: 500, PosY: 500, TargetX: bh.TargetX, TargetY: bh.TargetY,
					Config: game.GetTankConfig(10000081),
				}
				c.dispatchActionResult(room, sgID, 10000081, 1, sg.OnBulletHit(hitCtx, bh.Template, bh.TargetID))
			}
		}
		if hitTriggered {
			break
		}
		time.Sleep(45 * time.Millisecond)
	}
	if !hitTriggered {
		t.Fatalf("expected 355201 BulletHit from bs.Tick")
	}
	// Expected raw = 245 * 1.25 * (1 + 420/840) = 459.375 -> 459 (IgnoreArmor, no armor reduction!)
	loss := 10000 - bs.States[enemyID].HP
	if loss < 455 || loss > 465 {
		t.Fatalf("expected IgnoreArmor dist-scaled E damage ~459, got loss=%d", loss)
	}
	if !bs.HasBuffFromCaster(enemyID, 355202, sgID, time.Now().UnixMilli()) {
		t.Fatalf("expected 355202 E-mark on enemy")
	}

	// 3. Space (slot 2) locks enemy (355301 for 1500ms) and strikes at 1490ms BEFORE buff expires, consuming 355202 for 3x damage + 15% missing HP true
	hpBeforeSpace := bs.States[enemyID].HP
	if !c.executeActorSkill(room, sgID, 10000081, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected SwordGod Space cast")
	}
	if !bs.HasBuffFromCaster(enemyID, 355301, sgID, time.Now().UnixMilli()) {
		t.Fatalf("expected 355301 lock buff on enemy")
	}
	time.Sleep(1550 * time.Millisecond)
	spLoss := hpBeforeSpace - bs.States[enemyID].HP
	if spLoss < 300 {
		t.Fatalf("expected Space 1490ms strike to land BEFORE 1500ms lock expiry with 3x E-mark + 15%% missing HP, got loss=%d", spLoss)
	}
	if bs.HasBuffFromCaster(enemyID, 355202, sgID, time.Now().UnixMilli()) {
		t.Fatalf("expected Space strike to consume 355202 E-mark")
	}
}
