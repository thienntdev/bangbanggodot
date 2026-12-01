package game

import (
	"testing"
)

func newThorTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1016,
		TankID:  10000039,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000039),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestThorRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000039)
	if _, ok := beh.(*ThorBehavior); !ok {
		t.Fatalf("expected *ThorBehavior for 10000039, got %T", beh)
	}
	cfg := GetTankConfig(10000039)
	if cfg == nil {
		t.Fatal("missing tank config for 10000039")
	}
	if cfg.Combat.EnergyAtk != 241 || cfg.Combat.EnergyPen != 34 || cfg.HP != 2375 {
		t.Fatalf("unexpected Thor stats: %+v", cfg)
	}
}

func TestThorPassiveEChargesSpaceFieldAndRStrike(t *testing.T) {
	ctx := newThorTestCtx()
	beh := NewTankBehavior(10000039).(*ThorBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 313100: 1.0x energy
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (313201): 2 charges, 1.93x energy + chain AreaHit + 3-stack passive stun
	e1 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	e2 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	e3 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	if len(e1.Fires) != 1 || e1.Fires[0].DamageMult != 1.93 || len(e2.Fires) != 1 || len(e3.Fires) != 0 {
		t.Fatalf("unexpected E 2-charge behavior: e1=%+v e2=%+v e3=%+v", e1, e2, e3)
	}

	// 3 hits on 2002 -> 313131 -> 313132 -> 313133 (stun) + 313121 (immune)
	h1 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	h2 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	h3 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	if len(h1.AreaHits) != 1 || h1.AreaHits[0].Radius != 336 {
		t.Fatalf("expected E chain AreaHit, got %+v", h1)
	}
	if h1.Buffs[len(h1.Buffs)-1].TemplateID != thorBuffCharge1 ||
		h2.Buffs[len(h2.Buffs)-1].TemplateID != thorBuffCharge2 ||
		h3.Buffs[len(h3.Buffs)-1].TemplateID != thorBuffCharge3 {
		t.Fatalf("unexpected passive charge progression: h1=%+v h2=%+v h3=%+v", h1.Buffs, h2.Buffs, h3.Buffs)
	}

	// 2. Space (313301): 150ms windup -> hammer 1.7x -> 800ms -> field 313302 + 4 ticks of 0.85x
	sp := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	throwRes := sp.Delayed[0].Run()
	if len(throwRes.Fires) != 1 || throwRes.Fires[0].DamageMult != 1.7 || len(throwRes.Delayed) != 1 {
		t.Fatalf("unexpected Space hammer throw: %+v", throwRes)
	}
	landRes := throwRes.Delayed[0].Run()
	if len(landRes.Objects) != 1 || landRes.Objects[0].Template != thorFieldObj || len(landRes.AreaHits) != 1 {
		t.Fatalf("unexpected Space landing field: %+v", landRes)
	}
	for tick := 1; tick <= 4; tick++ {
		beh.mu.Lock()
		tField := beh.fieldNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tField)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.85 || tk.AreaHits[0].Radius != 192 {
			t.Fatalf("unexpected Space field tick %d: %+v", tick, tk)
		}
	}

	// 3. R (313401): 2 visual objects + 600ms delay -> 120px 2.29x energy + stun 313412
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Objects) != 2 || len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R cast: %+v", rRes)
	}
	rStrike := rRes.Delayed[0].Run()
	if len(rStrike.AreaHits) != 1 || rStrike.AreaHits[0].Radius != 120 || rStrike.AreaHits[0].DamageMult != 2.29 || rStrike.AreaHits[0].OnHitBuffs[0] != thorBuffRStun {
		t.Fatalf("unexpected R delayed strike: %+v", rStrike)
	}
}
