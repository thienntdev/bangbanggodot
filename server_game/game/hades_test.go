package game

import "testing"

func TestHadesRegistrationAndForms(t *testing.T) {
	beh := NewTankBehavior(hdTankID)
	hd, ok := beh.(*HadesBehavior)
	if !ok {
		t.Fatalf("expected *HadesBehavior for %d, got %T", hdTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  hdTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(hdTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	hd.OnSpawn(ctx)

	// 1. Ranged basic (367100) + OnBulletHit debuff 367102 + -15% R CD
	bRes := hd.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Template != hdBasicRanged {
		t.Fatalf("unexpected ranged basic: %+v", bRes)
	}
	bHit := hd.OnBulletHit(ctx, hdBasicRanged, 202)
	if len(bHit.CooldownPcts) != 1 || bHit.CooldownPcts[0].Factor != 0.85 {
		t.Fatalf("unexpected ranged hit: %+v", bHit)
	}

	// 2. Ranged E (367201): 480px 45deg cone 1.32x
	eRanged := hd.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRanged.AreaHits) != 1 || eRanged.AreaHits[0].Shape != "cone" || eRanged.AreaHits[0].DamageMult != 1.32 {
		t.Fatalf("unexpected ranged E: %+v", eRanged)
	}

	// 3. R switches to Melee form with independent E bank (0ms CD)
	r1 := hd.OnUseSkill(ctx, 10, 0, 500, 500)
	if !hd.melee || len(r1.SlotSwaps) != 3 || r1.SlotSwaps[1].SkillID != hdSkillEMelee || r1.SlotSwaps[1].CooldownMS != 0 {
		t.Fatalf("unexpected R switch to melee: %+v (melee=%v)", r1, hd.melee)
	}

	// 4. Melee basic (cone 168px 180deg, 1.5x mark bonus) & Melee E (192px 1.67x)
	bm := hd.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bm.AreaHits) != 1 || bm.AreaHits[0].MarkBuff != hdEMarks[0] || bm.AreaHits[0].MarkBonusMult != 1.5 {
		t.Fatalf("unexpected melee basic: %+v", bm)
	}
	em := hd.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(em.AreaHits) != 1 || em.AreaHits[0].Radius != 192 || em.AreaHits[0].DamageMult != 1.67 {
		t.Fatalf("unexpected melee E: %+v", em)
	}

	// 5. Space (367301): vanish 1000ms -> arrive 264px 2.23x + domain 367312
	sp := hd.OnUseSkill(ctx, 2, 202, 700, 500)
	if len(sp.Delayed) != 18 {
		t.Fatalf("expected 18 delayed phases for Space, got %d", len(sp.Delayed))
	}
	if van := sp.Delayed[0].Run(); van.ImmuneMS != 1000 {
		t.Fatalf("unexpected Space vanish: %+v", van)
	}
	arr := sp.Delayed[1].Run()
	if len(arr.AreaHits) != 1 || arr.AreaHits[0].DamageMult != 2.23 || len(arr.Objects) != 1 || arr.Objects[0].Template != hdObjSpDomain {
		t.Fatalf("unexpected Space arrive: %+v", arr)
	}
}
