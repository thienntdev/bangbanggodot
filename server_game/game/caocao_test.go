package game

import "testing"

func TestCaoCaoRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(ccTankID)
	cc, ok := beh.(*CaoCaoBehavior)
	if !ok {
		t.Fatalf("expected *CaoCaoBehavior for %d, got %T", ccTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  ccTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(ccTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	cc.OnSpawn(ctx)

	// 1. Passive: taking 30% MaxHP triggers 366103 (3000ms), then skill damage heals 3% MaxHP
	p1 := cc.OnTakeDamage(ctx, 202, 1300, false)
	if len(p1.Buffs) != 2 || p1.Buffs[0].TemplateID != ccBuffPass1 {
		t.Fatalf("expected passive 366103 trigger, got %+v", p1)
	}
	p2 := cc.OnTakeDamage(ctx, 202, 100, true)
	if p2.HealSelfMaxPct != 0.03 {
		t.Fatalf("expected 3%% MaxHP heal on skill hit, got %+v", p2)
	}

	// 2. E (366201): 480px through-walls -> 800ms 144px 1.83x + pull
	eRes := cc.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Fires) != 1 || !eRes.Fires[0].ThroughWalls || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E fire: %+v", eRes)
	}
	eExpl := eRes.Delayed[0].Run()
	if len(eExpl.AreaHits) != 1 || eExpl.AreaHits[0].DamageMult != 1.83 || !eExpl.AreaHits[0].PushTargets {
		t.Fatalf("unexpected E explosion: %+v", eExpl)
	}

	// 3. R (366401): 4 aura buffs + recursive 500ms aura ticker (0.5x)
	rRes := cc.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.Buffs) != 4 || len(rRes.Delayed) != 1 || rRes.Delayed[0].RunEx == nil {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	rTick := rRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(rTick.AreaHits) != 1 || rTick.AreaHits[0].DamageMult != 0.5 || len(rTick.Delayed) != 1 {
		t.Fatalf("unexpected R aura tick: %+v", rTick)
	}

	// 4. Space (366301): 10ms ready -> dash 960px/s -> 20ms hold -> 12 periodic ticks (0.2x)
	spRes := cc.OnUseSkill(ctx, 2, 202, 700, 500)
	if len(spRes.Delayed) != 1 || spRes.Delayed[0].RunEx == nil {
		t.Fatalf("unexpected Space cast: %+v", spRes)
	}
	dashRes := spRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(dashRes.Moves) != 1 || dashRes.Moves[0].Speed != 960 || len(dashRes.Delayed) < 1 {
		t.Fatalf("unexpected Space dash: %+v", dashRes)
	}
	hold := dashRes.Delayed[len(dashRes.Delayed)-1].RunEx(nil)
	if len(hold.Delayed) != 13 || hold.Delayed[0].RunEx(&DelayedContext{}).AreaHits[0].DamageMult != 0.2 {
		t.Fatalf("unexpected Space hostage hold: %+v", hold)
	}
}
