package game

import "testing"

func TestMulanRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(mlTankID)
	ml, ok := beh.(*MulanBehavior)
	if !ok {
		t.Fatalf("expected *MulanBehavior for %d, got %T", mlTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mlTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(mlTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ml.OnSpawn(ctx)

	// 1. Passive 4-mark proc on basic hits
	for i := 0; i < 3; i++ {
		r := ml.OnBulletHit(ctx, mlBasicAttack, 202)
		if len(r.AreaHits) != 0 {
			t.Fatalf("unexpected early mark proc at hit %d", i+1)
		}
	}
	p4 := ml.OnBulletHit(ctx, mlBasicAttack, 202)
	if len(p4.AreaHits) != 1 || p4.AreaHits[0].TargetMissingPct != 0.08 {
		t.Fatalf("expected 4th mark proc, got %+v", p4)
	}

	// 2. E (374201): dash + 3 swings (1.27x, 1.59x, 1.98x + 3% true)
	eRes := ml.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Moves) != 1 || eRes.AreaHits[0].DamageMult != 1.27 || len(eRes.Delayed) != 2 {
		t.Fatalf("unexpected E: %+v", eRes)
	}
	if sw2 := eRes.Delayed[1].Run(); len(sw2.AreaHits) != 2 || sw2.AreaHits[0].DamageMult != 1.98 {
		t.Fatalf("unexpected E swing 3: %+v", sw2)
	}

	// 3. Space (374301 -> 374321): charge + manual release
	sp1 := ml.OnUseSkill(ctx, 2, 0, 800, 500)
	if !ml.chargeActive || sp1.SlotSwaps[0].SkillID != mlSkillSpRel {
		t.Fatalf("unexpected Space charge: %+v", sp1)
	}
	sp2 := ml.OnUseSkill(ctx, 2, 0, 800, 500)
	if ml.chargeActive || len(sp2.AreaHits) != 1 || !sp2.AreaHits[0].PushTargets {
		t.Fatalf("unexpected Space release: %+v", sp2)
	}

	// 4. R1 (374401) -> 500ms land 1.34x -> R2 (374411) dash 720px/s 1.62x
	r1 := ml.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r1.Delayed) != 5 {
		t.Fatalf("expected 5 delayed phases for R1, got %d", len(r1.Delayed))
	}
	rLand := r1.Delayed[0].Run()
	if len(rLand.AreaHits) != 1 || rLand.AreaHits[0].DamageMult != 1.34 {
		t.Fatalf("unexpected R1 land: %+v", rLand)
	}
	win := rLand.AreaHits[0].OnAreaHit(1)
	if len(win.SlotSwaps) != 1 || win.SlotSwaps[0].SkillID != mlSkillR2 {
		t.Fatalf("expected R2 unlock, got %+v", win)
	}
	r2 := ml.OnUseSkill(ctx, 10, 202, 800, 500)
	if !r2.BypassCooldown || len(r2.Moves) != 1 || r2.AreaHits[0].DamageMult != 1.62 {
		t.Fatalf("unexpected R2 dash: %+v", r2)
	}
}
