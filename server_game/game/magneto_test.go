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

	// 1. E (372201): 700ms lift -> 2200ms slam 108px 1.9x + passive
	eRes := mg.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Delayed) != 2 {
		t.Fatalf("expected 2 delayed phases for E, got %d", len(eRes.Delayed))
	}
	eLand := eRes.Delayed[1].Run()
	if len(eLand.AreaHits) != 1 || eLand.AreaHits[0].DamageMult != 1.9 {
		t.Fatalf("unexpected E land: %+v", eLand)
	}
	if pas := eLand.AreaHits[0].OnAreaHit(1); len(pas.Buffs) != 2 || pas.Buffs[0].TemplateID != mgBuffPassSpd {
		t.Fatalf("expected passive speed buff on hit, got %+v", pas)
	}

	// 2. Space (372301): 8 storm ticks (10000px 0.25x + 360px 1.25x)
	sp := mg.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Delayed) != 8 {
		t.Fatalf("expected 8 storm ticks, got %d", len(sp.Delayed))
	}
	st1 := sp.Delayed[0].Run()
	if len(st1.AreaHits) != 2 || st1.AreaHits[0].DamageMult != 0.25 || st1.AreaHits[1].DamageMult != 1.25 {
		t.Fatalf("unexpected storm tick: %+v", st1)
	}

	// 3. R (372401): 300ms ready -> 1000ms 1.24x -> 1600ms 1.83x + true
	rRes := mg.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Delayed) != 3 {
		t.Fatalf("expected 3 delayed phases for R, got %d", len(rRes.Delayed))
	}
	if r1 := rRes.Delayed[1].Run(); len(r1.AreaHits) != 1 || r1.AreaHits[0].DamageMult != 1.24 {
		t.Fatalf("unexpected R wave 1: %+v", r1)
	}
	if r2 := rRes.Delayed[2].Run(); len(r2.AreaHits) != 2 || r2.AreaHits[0].DamageMult != 1.83 {
		t.Fatalf("unexpected R wave 2: %+v", r2)
	}
}
