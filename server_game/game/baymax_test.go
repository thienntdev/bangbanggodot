package game

import "testing"

func TestBaymaxRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(bmTankID)
	bm, ok := beh.(*BaymaxBehavior)
	if !ok {
		t.Fatalf("expected *BaymaxBehavior for %d, got %T", bmTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  bmTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(bmTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	bm.OnSpawn(ctx)

	// Passive spawn buff
	tick := bm.OnTick(ctx, 1000)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != bmPassiveID {
		t.Fatalf("expected passive buff 347101 on first tick, got %+v", tick.Buffs)
	}

	// 1. Basic attack (347100)
	basic := bm.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != bmBasicAttack || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic {
		t.Fatalf("unexpected basic attack result: %+v", basic)
	}

	// 2. E (347201) -> 500ms -> 120px 2.0x + push + 25 MP on hit
	eRes := bm.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 500 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eExpl := eRes.Delayed[0].Run()
	if len(eExpl.Objects) != 1 || len(eExpl.AreaHits) != 1 || eExpl.AreaHits[0].DamageMult != 2.0 || !eExpl.AreaHits[0].PushTargets {
		t.Fatalf("unexpected E explosion: %+v", eExpl)
	}
	if hit := eExpl.AreaHits[0].OnAreaHit(1); hit.MPGain != 25 {
		t.Fatalf("expected +25 MP on E hit, got %+v", hit)
	}

	// 3. Space (347301) -> 500ms -> dash -> shields 50% MaxHP + form pulse
	sp := bm.OnUseSkill(ctx, 2, 102, 800, 500)
	if len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != bmBuffGuard || len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	spDash := sp.Delayed[0].Run()
	if len(spDash.Moves) != 1 || len(spDash.AreaHits) != 1 || spDash.AreaHits[0].DamageMult != 2.66 {
		t.Fatalf("unexpected Space dash: %+v", spDash)
	}
	spArrive := spDash.Delayed[0].Run()
	if len(spArrive.Shields) != 2 || spArrive.Shields[0].MaxHPPct != 0.50 || !bm.formActive {
		t.Fatalf("unexpected Space arrive: %+v", spArrive)
	}
	pulse := bm.OnTick(ctx, bm.formNextPulseMS+10)
	if len(pulse.AreaHits) != 1 || pulse.AreaHits[0].DamageMult != 0.5 || pulse.AreaHits[0].Radius != 144 {
		t.Fatalf("expected 0.5x form pulse on tick, got %+v", pulse)
	}

	// 4. R (347401 <-> 347421) tether & break
	rLink := bm.OnUseSkill(ctx, 10, 102, 550, 500)
	if len(rLink.SlotSwaps) != 1 || rLink.SlotSwaps[0].SkillID != bmSkillRBreak {
		t.Fatalf("expected R slot swap to 347421, got %+v", rLink.SlotSwaps)
	}
	rBreak := bm.OnUseSkill(ctx, 10, 0, 500, 500)
	if !rBreak.BypassCooldown || len(rBreak.SlotSwaps) != 1 || rBreak.SlotSwaps[0].SkillID != bmSkillR {
		t.Fatalf("expected R break swap back to 347401, got %+v", rBreak)
	}
}
