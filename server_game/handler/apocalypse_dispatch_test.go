package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestApocalypseDispatchRealDamageWindupAndPassive(t *testing.T) {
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
		apID     uint32 = 7201
		enemy1ID uint32 = 7202
		enemy2ID uint32 = 7203
	)
	room := roomMgr.CreateRoom("apoc-test", 1, 1, 1, 0, apID, nil)
	roomMgr.AddMember(room.ID, enemy1ID, nil, 2)
	roomMgr.AddMember(room.ID, enemy2ID, nil, 2)
	roomMgr.SetMemberTank(room.ID, apID, 10000072)
	roomMgr.SetMemberTank(room.ID, enemy1ID, 10000019)
	roomMgr.SetMemberTank(room.ID, enemy2ID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, apID, 10000072)
	roomMgr.InitMemberBehavior(room.ID, enemy1ID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, enemy2ID, 10000019)
	roomMgr.SetMemberPos(room.ID, apID, 200, 500)
	roomMgr.SetMemberPos(room.ID, enemy1ID, 620, 500) // dist 420 from apID -> ratio 0.5
	roomMgr.SetMemberPos(room.ID, enemy2ID, 660, 500) // within 120px of enemy1ID

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(apID, 2375, 1, 10000072, 200, 500)
	bs.AddMember(enemy1ID, 10000, 2, 10000019, 620, 500)
	bs.AddMember(enemy2ID, 10000, 2, 10000019, 660, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, apID, 10000072)
	ap := beh.(*game.ApocalypseBehavior)
	spawnCtx := &game.ActorContext{ActorID: apID, TankID: 10000072, Camp: 1, PosX: 200, PosY: 500, Config: game.GetTankConfig(10000072)}
	ap.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, apID, 10000072, 0, ap.OnSpawnResult(spawnCtx))

	// 1. Cast Space (slot 2): 100ms windup move-locks caster, then fires SkipDirectDamage missile
	if !c.executeActorSkill(room, apID, 10000072, 2, 0, 1000, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Apocalypse Space cast")
	}
	if !ap.IsMoveLocked(time.Now().UnixMilli() + 10) {
		t.Fatalf("expected Apocalypse to be move-locked during 100ms Space windup")
	}
	time.Sleep(150 * time.Millisecond)

	positions := map[uint32]*game.MemberPos{
		apID:     {X: 200, Y: 500},
		enemy1ID: {X: 620, Y: 500},
		enemy2ID: {X: 660, Y: 500},
	}
	hitTriggered := false
	for i := 0; i < 12; i++ {
		tr := bs.Tick(positions)
		for _, bh := range tr.BulletHits {
			if bh.Template == 346301 {
				hitTriggered = true
				hitCtx := game.ActorContext{
					ActorID: apID, TankID: 10000072, Camp: 1,
					PosX: 200, PosY: 500, TargetX: bh.TargetX, TargetY: bh.TargetY,
					Config: game.GetTankConfig(10000072),
				}
				c.dispatchActionResult(room, apID, 10000072, 2, ap.OnBulletHit(&hitCtx, bh.Template, bh.TargetID))
			}
		}
		if hitTriggered {
			break
		}
		time.Sleep(45 * time.Millisecond)
	}
	if !hitTriggered {
		t.Fatalf("expected 346301 BulletHit from bs.Tick")
	}
	e1 := bs.GetMemberState(enemy1ID)
	e2 := bs.GetMemberState(enemy2ID)
	loss1 := 10000 - e1.HP
	loss2 := 10000 - e2.HP
	if loss1 <= 0 || loss2 <= 0 {
		t.Fatalf("expected both enemy1 and nearby enemy2 to take Space AoE damage, got loss1=%d loss2=%d", loss1, loss2)
	}
	if loss1 != loss2 {
		t.Fatalf("expected equal single-instance AoE damage on enemy1 and enemy2 (no double-hit), got loss1=%d loss2=%d", loss1, loss2)
	}

	// 2. CC interrupt during E windup: stun cancels 100ms windup, E does not deal damage
	hpBeforeE := e1.HP
	if !c.executeActorSkill(room, apID, 10000072, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Apocalypse E cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: apID, TemplateID: 346303, Stacks: 1, DurationMS: 500}, apID, time.Now().UnixMilli())
	time.Sleep(150 * time.Millisecond)
	if e1.HP != hpBeforeE {
		t.Fatalf("expected E windup cancelled by stun CC, HP changed %d -> %d", hpBeforeE, e1.HP)
	}

	// 3. Passive <50% HP check via OnTakeDamage + 5s HoT tick verification (10% + 5*4% = 30% total, no double HoT)
	apState := bs.GetMemberState(apID)
	apState.HP = 2000
	resHigh := ap.OnTakeDamage(&game.ActorContext{ActorID: apID, TankID: 10000072, HP: 2000, MaxHP: 2375, HPLoss: 100, HasHPLoss: true}, enemy1ID, 100, true)
	if resHigh.HasEffects() {
		t.Fatalf("expected no passive trigger at >= 50%% HP, got %+v", resHigh)
	}
	apState.HP = 1000
	resLow := ap.OnTakeDamage(&game.ActorContext{ActorID: apID, TankID: 10000072, HP: 1000, MaxHP: 2375, HPLoss: 100, HasHPLoss: true}, enemy1ID, 100, true)
	if !resLow.CleanseCC || resLow.HealSelfMaxPct != 0.10 {
		t.Fatalf("expected passive cleanse + 10%% heal at < 50%% HP, got %+v", resLow)
	}
	c.dispatchActionResult(room, apID, 10000072, 0, resLow)
	hpAfterImmediate := apState.HP // 1000 + 237 = 1237
	// Verify 346112 ticks 4% per 1000ms for 5s without duplicate Delayed ticks (total ~712 HP, never > 740)
	for tick := 0; tick < 5; tick++ {
		for k, b := range apState.ActiveBuffs {
			if b.TemplateID == 346112 {
				b.NextTickAt = time.Now().UnixMilli() - 10
				apState.ActiveBuffs[k] = b
			}
		}
		bs.Tick(positions)
	}
	totalHealed := apState.HP - 1000
	if totalHealed < 680 || totalHealed > 740 || apState.HP <= hpAfterImmediate {
		t.Fatalf("expected ~30%% MaxHP total heal (10%% + 5x4%% = ~712), got totalHealed=%d (immediate=%d, final=%d)", totalHealed, hpAfterImmediate-1000, apState.HP)
	}

	// 4. R (slot 10) cone push deals NO cone damage (NoDamage: true) and only pushes
	hpBeforeR := e1.HP
	rRes := ap.OnUseSkill(&game.ActorContext{ActorID: apID, TankID: 10000072, Camp: 1, PosX: 550, PosY: 500, PhysAttack: 252, Config: game.GetTankConfig(10000072)}, 10, 0, 700, 500)
	rExec := rRes.Delayed[0].RunEx(&game.DelayedContext{PosX: 550, PosY: 500})
	// Dispatch only the cone AreaHit (without firing bullets) to confirm NoDamage=true
	c.dispatchActionResult(room, apID, 10000072, 10, game.ActionResult{AreaHits: rExec.AreaHits})
	if e1.HP != hpBeforeR {
		t.Fatalf("expected R cone push to deal 0 damage (NoDamage: true), HP changed %d -> %d", hpBeforeR, e1.HP)
	}
}
