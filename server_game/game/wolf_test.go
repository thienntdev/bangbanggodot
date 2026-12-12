package game

import (
	"testing"
)

func newWolfTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1017,
		TankID:  10000040,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000040),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestWolfRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000040)
	if _, ok := beh.(*WolfBehavior); !ok {
		t.Fatalf("expected *WolfBehavior for 10000040, got %T", beh)
	}
	cfg := GetTankConfig(10000040)
	if cfg == nil {
		t.Fatal("missing tank config for 10000040")
	}
	if cfg.Combat.Attack != 204 || cfg.Combat.Pierce != 26 || cfg.HP != 4275 {
		t.Fatalf("unexpected Wolf stats: %+v", cfg)
	}
}

func TestWolfBasicLifestealEDashSpaceTauntAndRCharges(t *testing.T) {
	ctx := newWolfTestCtx()
	beh := NewTankBehavior(10000040).(*WolfBehavior)
	beh.OnSpawn(ctx)

	// 0. OnSpawnResult + Basic attack 314100: physical 1.0x + 25% lifesteal + Slot 0 ExactCooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 4 {
		t.Fatalf("expected 4 passive buffs on spawn, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "physical" || b.Fires[0].Lifesteal != 0.25 ||
		len(b.Cooldowns) != 1 || b.Cooldowns[0].SlotNo != 0 || b.Cooldowns[0].CooldownMS != 670 || !b.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (314201): 360px dash + DashImpact -> 1.67x physical + 5% current HP true + slow 314212 + speed 314112
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || len(eRes.Moves) != 1 || eRes.Moves[0].MoveType != 3 || len(eRes.DashImpacts) != 1 {
		t.Fatalf("unexpected E dash: %+v", eRes)
	}
	imp := eRes.DashImpacts[0].OnImpact(650, 500, 620, 500)
	if len(imp.AreaHits) != 1 || imp.AreaHits[0].DamageMult != 1.67 || imp.AreaHits[0].ExtraTrueCurrentPct != 0.05 {
		t.Fatalf("unexpected E dash impact AOE: %+v", imp.AreaHits)
	}
	eHit := imp.AreaHits[0].OnAreaHit(1)
	if len(eHit.Buffs) != 1 || eHit.Buffs[0].TemplateID != wolfBuffSpeed {
		t.Fatalf("expected 314112 speed buff on E hit, got %+v", eHit)
	}

	// 2. Space (314301): 192px 2.68x physical + 5% current HP true + taunt buffs + pull stopping at 72px
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sp.BypassMPCost || len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 192 || sp.AreaHits[0].DamageMult != 2.68 || !sp.AreaHits[0].PushTargets || sp.AreaHits[0].PushStopDist != 72 || sp.AreaHits[0].ExtraTrueCurrentPct != 0.05 {
		t.Fatalf("unexpected Space taunt AOE: %+v", sp)
	}

	// 3. R (314401): 2 charges, 168px 1.0x physical + 25% lifesteal
	r1 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	r2 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	r3 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r1.AreaHits) != 1 || r1.AreaHits[0].Radius != 168 || len(r2.AreaHits) != 1 || len(r3.AreaHits) != 0 {
		t.Fatalf("unexpected R 2-charge behavior: r1=%+v r2=%+v r3=%+v", r1, r2, r3)
	}

	// Recharge 1 R charge after 8000ms
	beh.mu.Lock()
	tR := beh.rNextChargeMS
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tR)
	if len(tk.Cooldowns) != 1 || tk.Cooldowns[0].SlotNo != 10 || tk.Cooldowns[0].Count != 1 {
		t.Fatalf("expected R charge recharge CooldownEvent on tick, got %+v", tk.Cooldowns)
	}
	r4 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r4.AreaHits) != 1 {
		t.Fatalf("expected recharged R to fire, got %+v", r4)
	}
}
