package game

import "testing"

func TestLacLongQuanRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(llqTankID)
	llq, ok := beh.(*LacLongQuanBehavior)
	if !ok {
		t.Fatalf("expected *LacLongQuanBehavior for %d, got %T", llqTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  llqTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(llqTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	llq.OnSpawn(ctx)

	// 1. Passive shield break triggers 2.31x burst + 15s regen
	sh := llq.OnTakeDamage(ctx, 202, 600, false)
	if len(sh.AreaHits) != 1 || sh.AreaHits[0].DamageMult != 2.31 || len(sh.Delayed) != 1 {
		t.Fatalf("unexpected passive shield break: %+v", sh)
	}

	// 2. E1 (387201) -> 1.23x; E2 (387231) -> 1.57x + lift 387210
	e1 := llq.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1.Moves) != 1 || e1.Delayed[0].Run().AreaHits[0].DamageMult != 1.23 {
		t.Fatalf("unexpected E1: %+v", e1)
	}
	llq.eGapMS = 0
	e2 := llq.OnUseSkill(ctx, 1, 0, 700, 500)
	if !e2.BypassCooldown || e2.Delayed[0].Run().AreaHits[0].DamageMult != 1.57 {
		t.Fatalf("unexpected E2: %+v", e2)
	}

	// 3. Space (387301) enters Water Form; 4 water basic hits unlock enhanced wave (387331)
	sp1 := llq.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp1.SlotSwaps) != 2 || sp1.SlotSwaps[0].SkillID != llqBasicWater {
		t.Fatalf("unexpected Space form entry: %+v", sp1)
	}
	for i := 0; i < 4; i++ {
		llq.OnBulletHit(ctx, llqBasicWater, 202)
	}
	sp2 := llq.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp2.Delayed) != 2 || sp2.Delayed[0].Run().AreaHits[0].DamageMult != 3.68 || sp2.Delayed[1].Run().AreaHits[0].DamageMult != 2.16 {
		t.Fatalf("unexpected enhanced wave: %+v", sp2)
	}

	// 4. R (387401): 168px 2.04x + 15% MaxHP shield
	rRes := llq.OnUseSkill(ctx, 10, 202, 650, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].DamageMult != 2.04 || len(rRes.Shields) != 1 || rRes.Shields[0].MaxHPPct != 0.15 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
}
