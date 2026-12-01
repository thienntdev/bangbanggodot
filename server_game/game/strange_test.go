package game

import "testing"

func TestStrangeRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(dsTankID)
	ds, ok := beh.(*StrangeBehavior)
	if !ok {
		t.Fatalf("expected *StrangeBehavior for %d, got %T", dsTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  dsTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(dsTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ds.OnSpawn(ctx)

	// 1. R (357401): through-walls energy + reveal + OnBulletHit exile & empowered basic
	rRes := ds.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Fires) != 1 || !rRes.Fires[0].ThroughWalls || rRes.Fires[0].DamageMult != 1.44 {
		t.Fatalf("unexpected R fire: %+v", rRes)
	}
	rHit := ds.OnBulletHit(ctx, dsSkillR, 202)
	if len(rHit.Shields) != 1 || len(rHit.SlotSwaps) != 1 || rHit.SlotSwaps[0].SkillID != dsBasicEmpowered {
		t.Fatalf("unexpected R hit: %+v", rHit)
	}

	// 2. Empowered basic (357411) consumes 357406 and triggers mark bonus on hit
	bRes := ds.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Template != dsBasicEmpowered {
		t.Fatalf("expected empowered basic 357411, got %+v", bRes)
	}
	bHit := ds.OnBulletHit(ctx, dsBasicEmpowered, 202)
	if len(bHit.AreaHits) != 1 || bHit.AreaHits[0].Lifesteal != 1.5 {
		t.Fatalf("unexpected empowered basic hit: %+v", bHit)
	}

	// 3. E (357201): windup 50ms -> blink + 1.63x + 4 orbital pulses with 2x mark
	eRes := ds.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Delayed) != 6 {
		t.Fatalf("expected 6 delayed actions for E, got %d", len(eRes.Delayed))
	}
	eExec := eRes.Delayed[0].Run()
	if len(eExec.Moves) != 1 || len(eExec.AreaHits) != 3 || eExec.AreaHits[0].DamageMult != 1.63 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}
	p1 := eRes.Delayed[1].Run()
	if len(p1.AreaHits) != 1 || p1.AreaHits[0].MarkBuff != dsBuffEPulseAmp || p1.AreaHits[0].MarkBonusMult != 2.0 {
		t.Fatalf("unexpected E pulse: %+v", p1)
	}

	// 4. Space (357301): object 357301 -> 1000ms -> 2.03x + field 357305 + OnTick entry burst
	spRes := ds.OnUseSkill(ctx, 2, 0, 550, 500)
	if len(spRes.Objects) != 1 || spRes.Objects[0].Template != dsSkillSpace || len(spRes.Delayed) != 1 {
		t.Fatalf("unexpected Space cast: %+v", spRes)
	}
	spOpen := spRes.Delayed[0].Run()
	if len(spOpen.AreaHits) != 1 || spOpen.AreaHits[0].DamageMult != 2.03 || len(spOpen.Objects) != 1 || spOpen.Objects[0].Template != dsObjSpField {
		t.Fatalf("unexpected Space open: %+v", spOpen)
	}
	tickRes := ds.OnTick(ctx, ds.fieldTickMS+150)
	if len(tickRes.AreaHits) != 2 || tickRes.AreaHits[1].DamageMult != 1.67 {
		t.Fatalf("unexpected Space OnTick entry burst: %+v", tickRes)
	}
}
