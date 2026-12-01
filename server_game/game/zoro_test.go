package game

import "testing"

func TestZoroRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(zrTankID)
	zr, ok := beh.(*ZoroBehavior)
	if !ok {
		t.Fatalf("expected *ZoroBehavior for %d, got %T", zrTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  zrTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(zrTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	zr.OnSpawn(ctx)

	// Passive spawn buff
	tick := zr.OnTick(ctx, 1000)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != zrPassiveID {
		t.Fatalf("expected passive buff 351101 on first tick, got %+v", tick.Buffs)
	}

	// 1. E (351201) -> 50ms -> blink + rect 2.07x + 3-shot scatter
	eRes := zr.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 50 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eExec := eRes.Delayed[0].Run()
	if len(eExec.Moves) != 1 || len(eExec.AreaHits) != 1 || eExec.AreaHits[0].DamageMult != 2.07 || zr.scatterCount != 3 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}
	scatterShot := zr.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(scatterShot.Fires) != 3 || scatterShot.Fires[0].Budget == nil {
		t.Fatalf("expected 3-shot scatter basic after E, got %+v", scatterShot.Fires)
	}

	// 2. Space (351301) -> piercing through-walls + OnBulletHit 5% missing HP true + mark
	sp := zr.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Fires) != 1 || !sp.Fires[0].Piercing || !sp.Fires[0].ThroughWalls || sp.Fires[0].DamageMult != 3.22 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	spHit := zr.OnBulletHit(ctx, zrSkillSpace, 202)
	if len(spHit.AreaHits) != 1 || spHit.AreaHits[0].TargetMissingPct != 0.05 || spHit.AreaHits[0].School != "true" {
		t.Fatalf("unexpected Space OnBulletHit: %+v", spHit)
	}

	// 3. Basic hit on marked target heals + OnKill resets E cooldown
	basicHit := zr.OnBulletHit(ctx, zrBasicAttack, 202)
	if basicHit.HealSelfMaxPct <= 0 {
		t.Fatalf("expected heal on marked target basic hit, got %+v", basicHit)
	}
	killRes := zr.OnKill(ctx, 202)
	if len(killRes.Cooldowns) != 1 || killRes.Cooldowns[0].SlotNo != 1 || killRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected E cooldown reset on marked kill, got %+v", killRes)
	}

	// 4. R (351401) 2s block + counter wave
	rRes := zr.OnUseSkill(ctx, 10, 0, 500, 500)
	if rRes.ImmuneMS != 2000 || len(rRes.Buffs) != 2 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	counter := zr.OnTakeDamage(ctx, 203, 0, false)
	if len(counter.Fires) != 1 || counter.Fires[0].Template != zrBulletCounter || counter.Fires[0].DamageMult != 1.5 {
		t.Fatalf("expected R counter wave 351411, got %+v", counter)
	}
}
