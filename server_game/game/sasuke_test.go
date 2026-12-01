package game

import "testing"

func TestSasukeRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(ssTankID)
	ss, ok := beh.(*SasukeBehavior)
	if !ok {
		t.Fatalf("expected *SasukeBehavior for %d, got %T", ssTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  ssTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(ssTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ss.OnSpawn(ctx)

	// 1. OnTick +2 MP/s
	if tick := ss.OnTick(ctx, ss.lastEnergyMS+1000); tick.MPGain != 2 {
		t.Fatalf("expected +2 MP on tick, got %+v", tick)
	}

	// 2. E (368201): 100ms -> rect 432px 2.06x
	eRes := ss.OnUseSkill(ctx, 1, 0, 900, 500)
	eExec := eRes.Delayed[0].Run()
	if len(eExec.Moves) != 1 || len(eExec.AreaHits) != 1 || eExec.AreaHits[0].DamageMult != 2.06 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}

	// 3. Space 1 (368301) -> 192px 2.46x + swaps 0->368310, 2->368320; Space 2 -> 850ms 3.87x
	sp1 := ss.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp1.SlotSwaps) != 2 || sp1.AreaHits[0].DamageMult != 2.46 {
		t.Fatalf("unexpected Space 1: %+v", sp1)
	}
	sp2 := ss.OnUseSkill(ctx, 2, 0, 800, 500)
	if !sp2.BypassCooldown || len(sp2.Delayed) != 3 || sp2.Delayed[2].Run().AreaHits[0].DamageMult != 3.87 {
		t.Fatalf("unexpected Space 2: %+v", sp2)
	}

	// 4. Form basic (368310) ignites Amaterasu on hit
	fb := ss.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(fb.Fires) != 1 || fb.Fires[0].Template != ssBasicForm {
		t.Fatalf("expected form basic 368310, got %+v", fb)
	}
	ign := ss.OnBulletHit(ctx, ssBasicForm, 202)
	if len(ign.AreaHits) != 1 || ign.AreaHits[0].DamageMult != 0.75 || len(ign.Delayed) != 3 {
		t.Fatalf("unexpected Amaterasu ignite: %+v", ign)
	}

	// 5. R1 (368401) -> basic damage triggers substitution -> R2 (368410)
	ss.OnUseSkill(ctx, 10, 0, 500, 500)
	sub := ss.OnTakeDamage(ctx, 202, 100, false)
	if len(sub.CooldownPcts) != 1 || sub.CooldownPcts[0].Factor != 0.25 || sub.SlotSwaps[0].SkillID != ssSkillR2 {
		t.Fatalf("unexpected R substitution: %+v", sub)
	}
	r2 := ss.OnUseSkill(ctx, 10, 202, 700, 500)
	if !r2.BypassCooldown || len(r2.Delayed) != 1 || r2.Delayed[0].Run().MPGain != 30 {
		t.Fatalf("unexpected R2 counter: %+v", r2)
	}
}
