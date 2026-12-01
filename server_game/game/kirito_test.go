package game

import "testing"

func TestKiritoRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(kiTankID)
	ki, ok := beh.(*KiritoBehavior)
	if !ok {
		t.Fatalf("expected *KiritoBehavior for %d, got %T", kiTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  kiTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(kiTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ki.OnSpawn(ctx)

	// 1. E (371201): dash 1200px/s + rect carry + OnAreaHit empowers basic
	eRes := ki.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Moves) != 1 || eRes.Moves[0].Speed != 1200 || !eRes.AreaHits[0].PushTargets {
		t.Fatalf("unexpected E: %+v", eRes)
	}
	emp := eRes.AreaHits[0].OnAreaHit(1)
	if len(emp.SlotSwaps) != 1 || emp.SlotSwaps[0].SkillID != kiBasicBlade {
		t.Fatalf("expected empower slot swap to 371131, got %+v", emp)
	}

	// 2. Empowered basic fires 1 + 4 blades (371131)
	bRes := ki.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bRes.Fires) != 5 || bRes.Fires[1].Template != kiBasicBlade || bRes.Fires[1].Lifesteal != 0.25 {
		t.Fatalf("unexpected empowered basic: %+v", bRes)
	}

	// 3. Space (371301): ImmuneMS 1500, 15 cuts + final strike (1.75x + 20% missing HP true)
	sp := ki.OnUseSkill(ctx, 2, 0, 700, 500)
	if sp.ImmuneMS != 1500 || len(sp.Delayed) != 16 {
		t.Fatalf("unexpected Space: %+v", sp)
	}
	fin := sp.Delayed[15].Run()
	if len(fin.AreaHits) != 2 || fin.AreaHits[0].DamageMult != 1.75 || fin.AreaHits[1].TargetMissingPct != 0.20 {
		t.Fatalf("unexpected Space final strike: %+v", fin)
	}

	// 4. R (371401): 50ms blink (ImmuneMS 500) -> 550ms land 144px 1.27x
	rRes := ki.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Delayed) != 2 || rRes.Delayed[0].Run().ImmuneMS != 500 || rRes.Delayed[1].Run().AreaHits[0].DamageMult != 1.27 {
		t.Fatalf("unexpected R: %+v", rRes)
	}

	// 5. Passive rescue resets E & R CD
	ctxRescue := *ctx
	ctxRescue.Rescued = true
	res := ki.OnTakeDamage(&ctxRescue, 202, 500, false)
	if len(res.Cooldowns) != 2 || res.Cooldowns[0].CooldownMS != 0 || res.Cooldowns[1].CooldownMS != 0 {
		t.Fatalf("expected E & R CD reset on rescue, got %+v", res)
	}
}
