package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestScorpionDispatch_EPierceWall_PoisonDoT_SpaceMultiDetonate_AndLiveRSprayCC(t *testing.T) {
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
		scID  uint32 = 6901
		e1ID  uint32 = 6902
		e2ID  uint32 = 6903
		turID uint32 = 9069
	)
	room := roomMgr.CreateRoom("scorpion-dispatch", 1, 1, 1, 0, scID, nil)
	roomMgr.AddMember(room.ID, e1ID, nil, 2)
	roomMgr.AddMember(room.ID, e2ID, nil, 2)
	roomMgr.SetMemberTank(room.ID, scID, 10000069)
	roomMgr.SetMemberTank(room.ID, e1ID, 10000019)
	roomMgr.SetMemberTank(room.ID, e2ID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, scID, 10000069)
	roomMgr.InitMemberBehavior(room.ID, e1ID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, e2ID, 10000019)
	roomMgr.SetMemberPos(room.ID, scID, 200, 500)
	roomMgr.SetMemberPos(room.ID, e1ID, 420, 500) // behind wall [300..340]
	roomMgr.SetMemberPos(room.ID, e2ID, 460, 500) // within 120px of e1ID

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	wall := game.WallRect{Left: 300, Top: 400, Right: 340, Bottom: 600}
	bs.Walls = []game.WallRect{wall}
	bs.MoveWalls = []game.WallRect{wall}
	bs.AddMember(scID, 2650, 1, 10000069, 200, 500)
	bs.AddMember(e1ID, 8000, 2, 10000019, 420, 500)
	bs.AddMember(e2ID, 8000, 2, 10000019, 460, 500)
	bs.AddSummonedNPC(turID, 10001, 540, 500, 5000, 5000, 140, 140, 2, 0, "energy_tower")
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	sc := roomMgr.GetMemberBehavior(room.ID, scID, 10000069).(*game.ScorpionBehavior)
	spawnCtx := &game.ActorContext{ActorID: scID, TankID: 10000069, Camp: 1, PosX: 200, PosY: 500, Config: game.GetTankConfig(10000069)}
	sc.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, scID, 10000069, 0, sc.OnSpawnResult(spawnCtx))

	// 1. Cast E (343201) -> basic 343211 pierces wall, hits e1 + e2 + turret (-75% vs structure), applies poison 343111
	if !c.executeActorSkill(room, scID, 10000069, 1, 0, 200, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Scorpion E cast")
	}
	if !c.executeActorSkill(room, scID, 10000069, 0, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Scorpion enhanced basic fire")
	}
	positions := map[uint32]*game.MemberPos{
		scID: {X: 200, Y: 500},
		e1ID: {X: 420, Y: 500},
		e2ID: {X: 460, Y: 500},
	}
	for i := 0; i < 16; i++ {
		tr := bs.TickAt(time.Now().UnixMilli(), positions)
		for _, bh := range tr.BulletHits {
			hitCtx := game.ActorContext{
				ActorID: scID, TankID: 10000069, Camp: 1,
				PosX: 200, PosY: 500, TargetX: bh.TargetX, TargetY: bh.TargetY,
				Config:        game.GetTankConfig(10000069),
				NonTankTarget: bh.NonTankTarget,
				HasBuffFrom: func(tid, bid, cid uint32) bool {
					return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli())
				},
				IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
			}
			c.dispatchActionResult(room, scID, 10000069, 0, sc.OnBulletHit(&hitCtx, bh.Template, bh.TargetID))
		}
		time.Sleep(40 * time.Millisecond)
	}
	e1Loss := 8000 - bs.GetMemberState(e1ID).HP
	e2Loss := 8000 - bs.GetMemberState(e2ID).HP
	turLoss := 5000 - bs.NPCs[turID].HP
	if e1Loss <= 0 || e2Loss <= 0 || turLoss <= 0 {
		t.Fatalf("expected E piercing basic through wall to hit e1 (%d), e2 (%d), turret (%d)", e1Loss, e2Loss, turLoss)
	}
	if turLoss*3 >= e1Loss {
		t.Fatalf("expected E structure penalty -75%% on turret (turLoss=%d vs player e1Loss=%d)", turLoss, e1Loss)
	}
	if !bs.HasBuffFromCaster(e1ID, 343111, scID, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(e2ID, 343111, scID, time.Now().UnixMilli()) {
		t.Fatalf("expected both pierced players e1 and e2 to receive 1 stack poison 343111")
	}

	// 2. Stack e1 to 10 via basic hits, then cast Space -> both e1 and e2 take 2.37x + 2.5x explosion, ONLY e1 stunned/rooted
	for i := 0; i < 9; i++ {
		hitCtx := game.ActorContext{
			ActorID: scID, TankID: 10000069, Camp: 1, Config: game.GetTankConfig(10000069),
			HasBuffFrom: func(tid, bid, cid uint32) bool {
				return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli())
			},
			IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		}
		c.dispatchActionResult(room, scID, 10000069, 0, sc.OnBulletHit(&hitCtx, 343211, e1ID))
	}
	bs.GetMemberState(scID).HP = 1200
	e1Pre := bs.GetMemberState(e1ID).HP
	e2Pre := bs.GetMemberState(e2ID).HP
	if !c.executeActorSkill(room, scID, 10000069, 2, 0, 200, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Scorpion Space cast")
	}
	spNow := time.Now().UnixMilli()
	if e1Pre-bs.GetMemberState(e1ID).HP <= 0 || e2Pre-bs.GetMemberState(e2ID).HP <= 0 {
		t.Fatalf("expected multi-target Space + explosion real damage on both e1 and e2")
	}
	if bs.GetMemberState(scID).HP <= 1200 {
		t.Fatalf("expected Space lifesteal to heal Scorpion from 1200, got %d", bs.GetMemberState(scID).HP)
	}
	if bs.CanMove(e1ID, spNow+50) || bs.CanCastSlot(e1ID, 0, spNow+50) {
		t.Fatalf("expected 10-stack victim e1 to be paralyzed (banned+rooted)")
	}
	if !bs.CanMove(e2ID, spNow+50) || !bs.CanCastSlot(e2ID, 0, spNow+50) {
		t.Fatalf("expected 1-stack victim e2 NOT to be paralyzed by e1's 10-stack detonation")
	}
	if bs.HasBuffFromCaster(e1ID, 343120, scID, spNow+50) || bs.HasBuffFromCaster(e2ID, 343111, scID, spNow+50) {
		t.Fatalf("expected Space to consume poison marks on both e1 and e2")
	}

	// 3. Cast R (343401) while moving forward: e1 left behind at 420 is NOT hit by Wave 2; target ahead at 1050 IS hit by Wave 2
	bs.Cleanse(e1ID, spNow+100)
	roomMgr.SetMemberPos(room.ID, scID, 200, 500)
	roomMgr.SetMemberPos(room.ID, e1ID, 350, 500) // hit by Wave 1 from 200 (150px east)
	roomMgr.SetMemberPos(room.ID, e2ID, 1050, 500) // out of Wave 1 (850px), in range of Wave 2 after Scorpion moves to 700
	e1BeforeR := bs.GetMemberState(e1ID).HP
	e2BeforeR := bs.GetMemberState(e2ID).HP

	tR := time.Now().UnixMilli()
	if !c.executeActorSkill(room, scID, 10000069, 10, 0, 900, 500, tR) {
		t.Fatalf("expected Scorpion R spray cast")
	}
	if e1BeforeR-bs.GetMemberState(e1ID).HP <= 0 || bs.GetMemberState(e2ID).HP != e2BeforeR {
		t.Fatalf("expected Wave 1 to hit e1 (%d->%d) and miss e2 (%d->%d)", e1BeforeR, bs.GetMemberState(e1ID).HP, e2BeforeR, bs.GetMemberState(e2ID).HP)
	}

	// Move Scorpion to (700, 500) during R spray -> Wave 2 (~300ms) hits e2 at (1050,500) and misses e1 behind at (350,500)
	e1AfterW1 := bs.GetMemberState(e1ID).HP
	roomMgr.SetMemberMotion(room.ID, scID, 700, 500, 700, 500, tR+50, 1)
	roomMgr.SetMemberPos(room.ID, scID, 700, 500)
	time.Sleep(360 * time.Millisecond)
	if bs.GetMemberState(e1ID).HP != e1AfterW1 {
		t.Fatalf("expected Wave 2 from live pos (700,500) not to hit e1 behind at (350,500)")
	}
	if e2BeforeR-bs.GetMemberState(e2ID).HP <= 0 {
		t.Fatalf("expected Wave 2 from live pos (700,500) to hit e2 ahead at (1050,500)")
	}

	// Apply 343321 basic disarm (BanActions ValB=1) during R -> must NOT cancel waves 3..5; then Stun 216 (EffectType=30) DOES cancel
	bs.ApplyBuff(game.BuffEvent{TargetID: scID, TemplateID: 343321, InstID: 343321, Stacks: 1, DurationMS: 1000}, e2ID, time.Now().UnixMilli())
	e2BeforeDisarmW3 := bs.GetMemberState(e2ID).HP
	time.Sleep(350 * time.Millisecond)
	if bs.GetMemberState(e2ID).HP >= e2BeforeDisarmW3 {
		t.Fatalf("expected basic-only disarm 343321 NOT to cancel R spray Wave 3, HP %d -> %d", e2BeforeDisarmW3, bs.GetMemberState(e2ID).HP)
	}

	bs.ApplyBuff(game.BuffEvent{TargetID: scID, TemplateID: 216, InstID: 216, Stacks: 1, DurationMS: 1000}, e2ID, time.Now().UnixMilli())
	e2AfterCC := bs.GetMemberState(e2ID).HP
	time.Sleep(950 * time.Millisecond)
	if bs.GetMemberState(e2ID).HP != e2AfterCC {
		t.Fatalf("expected Stun CC to cancel remaining R spray waves, HP changed %d -> %d", e2AfterCC, bs.GetMemberState(e2ID).HP)
	}

	// 4. Basic attack 343100 hitting energy-immune enemy (Medusa 333301) STILL emits BulletHitEvent and stacks poison 343111
	tImm := time.Now().UnixMilli()
	bs.Cleanse(e2ID, tImm)
	bs.ApplyBuff(game.BuffEvent{TargetID: e2ID, TemplateID: 333301, InstID: 333301, Stacks: 1, DurationMS: 3000}, e2ID, tImm)
	bs.AddBullet(&game.BulletFlight{
		ID: 77701, OwnerID: scID, Camp: 1, Template: 343100,
		StartX: 700, StartY: 500, DestX: 1200, DestY: 500,
		Speed: 600, StartTime: tImm, LifeMS: 850,
		Power: 256, School: "energy", DamageMult: 1.0, Basic: true, HitRadius: 36,
	})
	var hitImmune bool
	for step := int64(50); step <= 400 && !hitImmune; step += 50 {
		immTick := bs.TickAt(tImm+step, map[uint32]*game.MemberPos{scID: {X: 700, Y: 500}, e2ID: {X: 800, Y: 500}})
		for _, bh := range immTick.BulletHits {
			if bh.Template == 343100 && bh.TargetID == e2ID {
				hitImmune = true
				res := sc.OnBulletHit(&game.ActorContext{
					ActorID:       scID,
					TankID:        10000069,
					Camp:          1,
					HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli()) },
					IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
				}, bh.Template, bh.TargetID)
				c.dispatchActionResult(room, scID, 10000069, 0, res)
			}
		}
	}
	if !hitImmune || !bs.HasBuffFromCaster(e2ID, 343111, scID, time.Now().UnixMilli()) {
		t.Fatalf("expected 343100 hitting energy-immune target (333301) to apply poison 343111 (hitImmune=%v)", hitImmune)
	}
}

func TestScorpionDispatch_SpaceConsumesPoisonBeforeAreaHit(t *testing.T) {
	roomMgr := game.NewRoomManager()
	c := &WSConn{roomMgr: roomMgr, store: game.NewStore(), broadcast: game.NewBroadcaster(), role: "test"}
	const (
		scID uint32 = 6911
		apID uint32 = 6912
	)
	room := roomMgr.CreateRoom("sc-preconsume", 1, 1, 1, 0, scID, nil)
	roomMgr.AddMember(room.ID, apID, nil, 2)
	roomMgr.SetMemberTank(room.ID, scID, 10000069)
	roomMgr.SetMemberTank(room.ID, apID, 10000072)
	roomMgr.InitMemberBehavior(room.ID, scID, 10000069)
	roomMgr.InitMemberBehavior(room.ID, apID, 10000072)
	roomMgr.SetMemberPos(room.ID, scID, 300, 500)
	roomMgr.SetMemberPos(room.ID, apID, 400, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(scID, 2650, 1, 10000069, 300, 500)
	bs.AddMember(apID, 10000, 2, 10000072, 400, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sc := roomMgr.GetMemberBehavior(room.ID, scID, 10000069).(*game.ScorpionBehavior)
	scSpawn := &game.ActorContext{ActorID: scID, TankID: 10000069, Camp: 1, PosX: 300, PosY: 500, Config: game.GetTankConfig(10000069)}
	sc.OnSpawn(scSpawn)
	c.dispatchActionResult(room, scID, 10000069, 0, sc.OnSpawnResult(scSpawn))

	apBeh := roomMgr.GetMemberBehavior(room.ID, apID, 10000072)
	apBeh.OnSpawn(&game.ActorContext{ActorID: apID, TankID: 10000072, Camp: 2, PosX: 400, PosY: 500, Config: game.GetTankConfig(10000072)})

	// Apply 1 stack poison to Apocalypse (400,500) via basic hit
	hitCtx := &game.ActorContext{
		ActorID: scID, TankID: 10000069, Camp: 1, Config: game.GetTankConfig(10000069),
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli()) },
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
	}
	c.dispatchActionResult(room, scID, 10000069, 0, sc.OnBulletHit(hitCtx, 343100, apID))
	if !bs.HasBuffFromCaster(apID, 343111, scID, time.Now().UnixMilli()) {
		t.Fatalf("expected Apocalypse to have poison 343111 before Space")
	}

	// Set Apocalypse HP=5200 so Space 2.37x drops it <50% MaxHP (5000), triggering its 10% passive heal (+1000).
	// Because Space MUST consume poison BEFORE AreaHits, Apocalypse's +1000 heal must NOT be wounded by -30% (+700).
	bs.GetMemberState(apID).HP = 5200
	if !c.executeActorSkill(room, scID, 10000069, 2, 0, 300, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Scorpion Space cast")
	}
	// Compute expected net HP without wound: 5200 - (2.37x + 1.0x energy damage) + 1000 (full 10%, not 700)
	// Verify by computing exact damage vs raw with wound: 5200 - dmg + 1000 vs 5200 - dmg + 700
	// Calculate expected damage directly using CalculateDamage: 256*2.37 = 606.72, 256*1.0 = 256 against EnergyDef of 10000072
	apCfg := game.GetTankConfig(10000072)
	scCfg := game.GetTankConfig(10000069)
	d1 := int32(game.CalculateDamage(game.DamageParams{Raw: scCfg.Combat.EnergyAtk * 2.37, School: "energy", Pierce: scCfg.Combat.EnergyPen, TargetArmor: apCfg.Combat.EnergyDef}))
	d2 := int32(game.CalculateDamage(game.DamageParams{Raw: scCfg.Combat.EnergyAtk * 1.0, School: "energy", Pierce: scCfg.Combat.EnergyPen, TargetArmor: apCfg.Combat.EnergyDef}))
	wantUnwounded := 5200 - d1 + 1000 - d2
	wantWounded := 5200 - d1 + 700 - d2
	gotHP := bs.GetMemberState(apID).HP
	if gotHP != wantUnwounded {
		t.Fatalf("expected pre-AreaHit poison consume -> unwounded Apocalypse heal HP=%d (wounded would be %d, got %d)", wantUnwounded, wantWounded, gotHP)
	}
}
