package game

import (
	"testing"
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

	// 1. E vanish: BypassMPCost + ImmuneMS=3000 + ward skill buff
	eVanish := beh.OnUseSkill(ctx, 1, pegSkillE, 800, 500)
	if !eVanish.BypassMPCost || eVanish.ImmuneMS != 3000 {
		t.Fatalf("unexpected E vanish result: %+v", eVanish)
	}

	// Simulate >= 1000ms elapsed so manual appear is allowed
	beh.mu.Lock()
	beh.vanishStartMS -= 1200
	beh.mu.Unlock()

	eAppear := beh.OnUseSkill(ctx, 1, pegSkillE, 800, 500)
	if !eAppear.BypassCooldown || !eAppear.BypassMPCost || len(eAppear.Delayed) != 1 {
		t.Fatalf("unexpected E manual appear result: %+v", eAppear)
	}
	imp := eAppear.Delayed[0].Run()
	if len(imp.AreaHits) != 1 || imp.AreaHits[0].Radius != 144 || imp.AreaHits[0].DamageMult != 2.17 || imp.AreaHits[0].School != "energy" {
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

	// Kill within 5s window resets E cooldown
	killRes := beh.OnKill(ctx, 2002)
	if len(killRes.Cooldowns) == 0 || killRes.Cooldowns[0].SkillID != pegSkillE || killRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected Space kill to reset E cooldown, got %+v", killRes)
	}

	// 3. R: 2 charges, piercing bullet 2.26x energy + slow 309402
	r1 := beh.OnUseSkill(ctx, 10, pegSkillR, 800, 500)
	if !r1.BypassMPCost || len(r1.Fires) != 1 || !r1.Fires[0].Piercing || r1.Fires[0].DamageMult != 2.26 || r1.Fires[0].School != "energy" {
		t.Fatalf("unexpected R1 result: %+v", r1)
	}
	r2 := beh.OnUseSkill(ctx, 10, pegSkillR, 800, 500)
	if len(r2.Fires) != 1 {
		t.Fatalf("expected second R charge to fire, got %+v", r2)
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
}
