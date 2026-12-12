package game

import "testing"

func TestMagnetoRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(mgTankID)
	mg, ok := beh.(*MagnetoBehavior)
	if !ok {
		t.Fatalf("expected *MagnetoBehavior for %d, got %T", mgTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mgTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(mgTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	mg.OnSpawn(ctx)
	if spRes := mg.OnSpawnResult(ctx); len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != mgBuffPassive {
		t.Fatalf("expected passive buff 372101 on spawn, got %+v", spRes)
	}

	// 0. Basic (372100): speed 686 (480*1000/700)
	bRes := mg.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Speed != 686 || bRes.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic: %+v", bRes)
	}

	// 1. E (372201): 700ms NoDamage lift -> 2200ms slam 108px 1.9x + 372207 splash only + passive
	eRes := mg.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Delayed) != 2 {
		t.Fatalf("expected 2 delayed phases for E, got %d", len(eRes.Delayed))
	}
	dLift := &DelayedContext{
		PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{
			{ID: 202, TankID: 10000019, Camp: 2, X: 800, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		},
	}
	lift := eRes.Delayed[0].RunEx(dLift)
	if len(lift.AreaHits) != 1 || !lift.AreaHits[0].NoDamage {
		t.Fatalf("expected E lift NoDamage, got %+v", lift)
	}
	dLand := &DelayedContext{
		PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{
			{ID: 202, TankID: 10000019, Camp: 2, X: 850, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
			{ID: 203, TankID: 10000019, Camp: 2, X: 900, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		},
	}
	eLand := eRes.Delayed[1].RunEx(dLand)
	if len(eLand.AreaHits) != 2 {
		t.Fatalf("expected 2 E land AreaHits (lifted 202 + splash 203), got %d", len(eLand.AreaHits))
	}
	for _, ah := range eLand.AreaHits {
		if ah.DamageMult != 1.9 {
			t.Fatalf("expected E land 1.9x, got %+v", ah)
		}
		if ah.TargetID == 202 && len(ah.OnHitBuffs) != 0 {
			t.Fatalf("expected lifted target 202 NOT to receive stun 372207, got %+v", ah.OnHitBuffs)
		}
		if ah.TargetID == 203 && (len(ah.OnHitBuffs) != 1 || ah.OnHitBuffs[0] != mgBuffESplash) {
			t.Fatalf("expected splash target 203 to receive stun 372207, got %+v", ah.OnHitBuffs)
		}
	}

	// 2. Space (372301): 8 storm ticks (1 random close <=360px 1.5x + others 0.25x, SkipNPCs)
	sp := mg.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Delayed) != 8 {
		t.Fatalf("expected 8 storm ticks, got %d", len(sp.Delayed))
	}
	st1 := sp.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{
			{ID: 202, TankID: 10000019, Camp: 2, X: 650, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
			{ID: 203, TankID: 10000019, Camp: 2, X: 1400, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		},
	})
	if len(st1.AreaHits) != 2 || st1.AreaHits[0].TargetID != 202 || st1.AreaHits[0].DamageMult != 1.5 || st1.AreaHits[1].DamageMult != 0.25 || !st1.AreaHits[1].SkipNPCs {
		t.Fatalf("unexpected storm tick: %+v", st1.AreaHits)
	}

	// 3. R (372401): 300ms ready with move lock + CC interrupt; 1000ms 1.24x -> 1600ms 1.83x + MarkTrueMaxHPPct 0.10
	rRes := mg.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Delayed) != 3 {
		t.Fatalf("expected 3 delayed phases for R, got %d", len(rRes.Delayed))
	}
	if !mg.IsMoveLocked(9999999999999) && mg.readyUntil <= 0 {
		t.Fatalf("expected R 300ms move lock")
	}
	if r1 := rRes.Delayed[1].Run(); len(r1.AreaHits) != 1 || r1.AreaHits[0].DamageMult != 1.24 {
		t.Fatalf("unexpected R wave 1: %+v", r1)
	}
	if r2 := rRes.Delayed[2].Run(); len(r2.AreaHits) != 1 || r2.AreaHits[0].DamageMult != 1.83 || r2.AreaHits[0].MarkBuff != 372411 || r2.AreaHits[0].MarkTrueMaxHPPct != 0.10 {
		t.Fatalf("unexpected R wave 2: %+v", r2)
	}
	rCancel := mg.OnUseSkill(ctx, 10, 0, 800, 500)
	cc := mg.OnCCInterrupt(ctx)
	if len(cc.SkillStops) != 1 || cc.SkillStops[0].SkillID != mgSkillR {
		t.Fatalf("expected SkillStop on R CC interrupt, got %+v", cc)
	}
	if canceled := rCancel.Delayed[1].Run(); len(canceled.AreaHits) != 0 {
		t.Fatalf("expected canceled R wave 1 after CC, got %+v", canceled)
	}
	rDead := mg.OnUseSkill(ctx, 10, 0, 800, 500)
	stopRes := rDead.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Controlled: true})
	if len(stopRes.SkillStops) != 1 || stopRes.SkillStops[0].SkillID != mgSkillR {
		t.Fatalf("expected SkillStop when controlled at 300ms ready, got %+v", stopRes)
	}
	if w1 := rDead.Delayed[1].Run(); len(w1.AreaHits) != 0 {
		t.Fatalf("expected R wave 1 canceled when aborted at 300ms, got %+v", w1)
	}
	if w2 := rDead.Delayed[2].Run(); len(w2.AreaHits) != 0 {
		t.Fatalf("expected R wave 2 canceled when aborted at 300ms, got %+v", w2)
	}
}
