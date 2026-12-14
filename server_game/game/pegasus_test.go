package game

import (
	"testing"
	"time"
)

func newPegasusTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1013,
		TankID:  10000035,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000035),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPegasusRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000035)
	if _, ok := beh.(*PegasusBehavior); !ok {
		t.Fatalf("expected *PegasusBehavior for 10000035, got %T", beh)
	}
	cfg := GetTankConfig(10000035)
	if cfg == nil {
		t.Fatal("missing tank config for 10000035")
	}
	if cfg.Combat.EnergyAtk != 263 || cfg.Combat.EnergyPen != 50 {
		t.Fatalf("unexpected Pegasus stats: %+v", cfg.Combat)
	}
}

func TestPegasusEVanishAppearSpaceKillResetRAndWards(t *testing.T) {
	ctx := newPegasusTestCtx()
	beh := NewTankBehavior(10000035).(*PegasusBehavior)
	beh.OnSpawn(ctx)

	// 0. OnSpawnResult grants 309101..309105 + 309111 + R 2 charges; Basic emits Slot 0 exact CD
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) < 6 {
		t.Fatalf("expected 309101..309105 + 309111 spawn buffs, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 690
	basicRes := beh.OnUseSkill(ctx, 0, pegBasicNormal, 800, 500)
	if len(basicRes.Cooldowns) != 1 || basicRes.Cooldowns[0].SlotNo != 0 || basicRes.Cooldowns[0].CooldownMS != 690 || !basicRes.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected exact Slot 0 cooldown 690ms, got %+v", basicRes.Cooldowns)
	}

	// 1. E vanish: BypassMPCost + ImmuneMS=3000 + ward skill buff + SlotSwap 309211 1000ms (no 3000ms E1 CD, 309209=1000ms)
	eVanish := beh.OnUseSkill(ctx, 1, pegSkillE, 800, 500)
	if !eVanish.BypassMPCost || eVanish.ImmuneMS != 3000 || len(eVanish.Cooldowns) != 0 {
		t.Fatalf("unexpected E vanish result: %+v", eVanish)
	}
	if len(eVanish.SlotSwaps) != 1 || eVanish.SlotSwaps[0].SkillID != pegSkillEApp || eVanish.SlotSwaps[0].CooldownMS != 1000 {
		t.Fatalf("expected E vanish to swap slot 1 to 309211 with 1000ms countdown, got %+v", eVanish.SlotSwaps)
	}
	var dur309209 uint32
	for _, bf := range eVanish.Buffs {
		if bf.TemplateID == 309209 {
			dur309209 = bf.DurationMS
		}
	}
	if dur309209 != 1000 {
		t.Fatalf("expected ban buff 309209 duration=1000ms (was wrongly 3000ms), got %d", dur309209)
	}
	if beh.IsMoveLocked(time.Now().UnixMilli() + 200) {
		t.Fatalf("expected Pegasus NOT to be move-locked during E vanish")
	}

	// Simulate < 1000ms rejected, then >= 1000ms elapsed so manual appear is allowed
	if early := beh.OnUseSkill(ctx, 1, pegSkillEApp, 800, 500); early.HasEffects() {
		t.Fatalf("expected E2 before 1000ms to be rejected, got %+v", early)
	}
	beh.mu.Lock()
	beh.vanishStartMS -= 1200
	beh.mu.Unlock()

	cdrCtx := *ctx
	cdrCtx.CDRPct = 0.25
	eAppear := beh.OnUseSkill(&cdrCtx, 1, pegSkillEApp, 800, 500)
	if !eAppear.BypassCooldown || !eAppear.BypassMPCost || len(eAppear.Delayed) != 1 {
		t.Fatalf("unexpected E manual appear result: %+v", eAppear)
	}
	if len(eAppear.SlotSwaps) != 1 || eAppear.SlotSwaps[0].SkillID != pegSkillE || eAppear.SlotSwaps[0].CooldownMS != 6000 {
		t.Fatalf("expected E appear SlotSwap to 309201 with 6000ms CDR-scaled CD, got %+v", eAppear.SlotSwaps)
	}
	imp := eAppear.Delayed[0].Run()
	if len(imp.AreaHits) != 1 || !imp.AreaHits[0].ExactCenter || imp.AreaHits[0].Radius != 144 || imp.AreaHits[0].DamageMult != 2.17 || imp.AreaHits[0].School != "energy" {
		t.Fatalf("unexpected E impact AOE: %+v", imp.AreaHits)
	}

	// 2. Space: 150ms windup -> 12 piercing rays (2.1x energy) + OnKill resets E CD
	sp := beh.OnUseSkill(ctx, 2, pegSkillSpace, 800, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	burst := sp.Delayed[0].Run()
	if len(burst.Fires) != 12 {
		t.Fatalf("expected 12 Space rays, got %d", len(burst.Fires))
	}
	for i, b := range burst.Fires {
		if !b.Piercing || !b.ThroughWalls || b.DamageMult != 2.1 || b.School != "energy" || b.Budget == nil || b.Budget.PerTargetDecay != 0.95 {
			t.Fatalf("unexpected Space ray[%d]: %+v", i, b)
		}
	}

	// Space CC interrupt during 150ms windup
	sp2 := beh.OnUseSkill(ctx, 2, pegSkillSpace, 800, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	beh.mu.Lock()
	ccTime := beh.spaceReadyUntil - 50
	beh.mu.Unlock()
	if ccTick := beh.OnTick(&ccCtx, ccTime); len(ccTick.SkillStops) != 1 || ccTick.SkillStops[0].SkillID != pegSkillSpace {
		t.Fatalf("expected Space SkillStop on CC during windup, got %+v", ccTick.SkillStops)
	}
	if cancelled := sp2.Delayed[0].Run(); len(cancelled.Fires) != 0 {
		t.Fatalf("expected interrupted Space volley to be cancelled, got %+v", cancelled)
	}

	// Missed Space kill MUST NOT reset E cooldown; only victims hit by Space (OnBulletHit) reset E cooldown, and vanishActive suppresses 309201 overwrite
	missKill := beh.OnKill(ctx, 2999)
	if len(missKill.Cooldowns) != 0 {
		t.Fatalf("expected kill of enemy NOT struck by Space NOT to reset E CD, got %+v", missKill.Cooldowns)
	}
	beh.OnBulletHit(ctx, pegSkillSpace, 2002)
	killRes := beh.OnKill(ctx, 2002)
	if len(killRes.Cooldowns) == 0 || killRes.Cooldowns[0].SkillID != pegSkillE || killRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected Space kill on hit target 2002 to reset E cooldown, got %+v", killRes)
	}
	beh.OnBulletHit(ctx, pegSkillSpace, 2003)
	assistRes := beh.OnAssist(ctx, 2003)
	if len(assistRes.Cooldowns) == 0 || assistRes.Cooldowns[0].SkillID != pegSkillE || assistRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected Space OnAssist on hit target 2003 to reset E cooldown, got %+v", assistRes)
	}

	// Kill while vanishActive must NOT emit CooldownEvent 309201 overwriting swapped slot 309211
	beh.OnUseSkill(ctx, 1, pegSkillE, 800, 500)
	beh.OnBulletHit(ctx, pegSkillSpace, 2004)
	vanishAssist := beh.OnAssist(ctx, 2004)
	if len(vanishAssist.Cooldowns) != 0 {
		t.Fatalf("expected Space assist during vanishActive NOT to overwrite slot 1 with 309201 CD, got %+v", vanishAssist.Cooldowns)
	}
	// Dying while vanished resets slot 1 to 309201 with 8s CD & ClearImmune
	deadCtx := *ctx
	deadCtx.Killed = true
	deadVanish := beh.OnTakeDamage(&deadCtx, 2004, 5000, false)
	if !deadVanish.ClearImmune || len(deadVanish.SlotSwaps) != 1 || deadVanish.SlotSwaps[0].SkillID != pegSkillE || deadVanish.SlotSwaps[0].CooldownMS != 8000 {
		t.Fatalf("expected death during vanish to ClearImmune and swap E back with 8000ms CD, got %+v", deadVanish)
	}
	beh.OnSpawn(ctx)

	// 3. R: 2 charges, piercing bullet 2.26x energy + slow 309402
	r1 := beh.OnUseSkill(ctx, 10, pegSkillR, 800, 500)
	if !r1.BypassMPCost || len(r1.Fires) != 1 || !r1.Fires[0].Piercing || r1.Fires[0].DamageMult != 2.26 || r1.Fires[0].School != "energy" {
		t.Fatalf("unexpected R1 result: %+v", r1)
	}
	r2 := beh.OnUseSkill(ctx, 10, pegSkillR, 800, 500)
	if len(r2.Fires) != 1 || len(r2.Cooldowns) != 1 || !r2.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected second R charge to fire with ExactCooldown on remaining charge delay, got %+v", r2)
	}

	// 4. Passive wards: OnTakeDamage decrements wardCount; OnTick after 5s out-of-combat restores 3 wards
	beh.mu.Lock()
	beh.wardCount = 3
	beh.mu.Unlock()
	beh.OnTakeDamage(ctx, 2002, 100, false)
	beh.mu.Lock()
	afterHit := beh.wardCount
	beh.combatEndMS = 1000
	beh.mu.Unlock()
	if afterHit != 2 {
		t.Fatalf("expected wardCount to decrement to 2 after taking damage, got %d", afterHit)
	}

	beh.OnTick(ctx, 6000)
	beh.mu.Lock()
	restored := beh.wardCount
	beh.mu.Unlock()
	if restored != 3 {
		t.Fatalf("expected wardCount to restore to 3 after 5s out of combat, got %d", restored)
	}

	// 5. Real BattleState: bullets fly THROUGH vanished Pegasus (309202) to hit ally behind him!
	bs := NewBattleState(180000)
	bs.AddMember(101, 2300, 1, pegasusTankID, 500, 500)
	bs.AddMember(102, 2300, 1, 10000001, 700, 500)
	bs.AddMember(201, 3000, 2, 10000001, 200, 500)
	now := int64(20000)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 309202, InstID: 309202, Stacks: 1, DurationMS: 3000}, 101, now)
	bs.AddBullet(&BulletFlight{
		ID: 9901, OwnerID: 201, Camp: 2, Template: 100,
		StartX: 200, StartY: 500, DestX: 800, DestY: 500,
		Speed: 1000, StartTime: now, LifeMS: 600, Power: 200, School: "physical", Basic: true,
	})
	positions := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 102: {X: 700, Y: 500}, 201: {X: 200, Y: 500}}
	for dt := int64(50); dt <= 550; dt += 50 {
		bs.TickAt(now+dt, positions)
	}
	if bs.States[101].HP != 2300 || bs.States[102].HP >= 2300 {
		t.Fatalf("expected basic bullet to pass through vanished Pegasus 101 (309202) and hit ally 102 behind, HP101=%d HP102=%d", bs.States[101].HP, bs.States[102].HP)
	}
}
