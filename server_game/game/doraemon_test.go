package game

import "testing"

func TestDoraemonRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(doraTankID)
	dr, ok := beh.(*DoraemonBehavior)
	if !ok {
		t.Fatalf("expected *DoraemonBehavior for %d, got %T", doraTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  doraTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(doraTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	dr.OnSpawn(ctx)

	// Spawn passive
	tick := dr.OnTick(ctx, 1000)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != doraPassiveID {
		t.Fatalf("expected passive 354101 on first tick, got %+v", tick.Buffs)
	}

	// 1. E (354201) trap open + 6 ticks
	eRes := dr.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes.Objects) != 2 || len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 500 {
		t.Fatalf("unexpected E placement: %+v", eRes)
	}
	eOpen := eRes.Delayed[0].Run()
	if len(eOpen.Objects) != 1 || eOpen.Objects[0].Template != doraObjTrapOpen || len(eOpen.Delayed) != 6 {
		t.Fatalf("unexpected E open: %+v", eOpen)
	}
	eTick := eOpen.Delayed[0].Run()
	if len(eTick.AreaHits) != 1 || eTick.AreaHits[0].Radius != 84 || eTick.AreaHits[0].DamageMult != 0.5 {
		t.Fatalf("unexpected E tick: %+v", eTick)
	}

	// 2. Space (354301) -> 50ms -> orb + OnBulletHit detonation
	sp := dr.OnUseSkill(ctx, 2, 0, 800, 500)
	spExec := sp.Delayed[0].Run()
	if len(spExec.Fires) != 1 || !spExec.Fires[0].ThroughWalls {
		t.Fatalf("unexpected Space exec: %+v", spExec)
	}
	spHit := dr.OnBulletHit(ctx, doraSkillSpace, 202)
	if len(spHit.AreaHits) != 1 || spHit.AreaHits[0].Radius != 168 || spHit.AreaHits[0].DamageMult != 3.35 || !spHit.AreaHits[0].PushTargets {
		t.Fatalf("unexpected Space hit detonation: %+v", spHit)
	}

	// 3. R (354401) portal
	rRes := dr.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Objects) != 1 || rRes.Objects[0].Template != doraSkillR || rRes.Objects[0].LifeMS != 4000 {
		t.Fatalf("unexpected R portal: %+v", rRes)
	}

	// 4. Passive OnTakeDamage -> speed + bamboo copter buffs, cancelled on skill cast
	dmg := dr.OnTakeDamage(ctx, 202, 400, true)
	if len(dmg.Buffs) != 7 {
		t.Fatalf("expected 7 passive buffs on first trigger, got %+v", dmg.Buffs)
	}
	cancel := dr.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(cancel.Buffs) == 0 || !cancel.Buffs[0].Remove {
		t.Fatalf("expected R cast to cancel bamboo copter flight, got %+v", cancel.Buffs)
	}
}
