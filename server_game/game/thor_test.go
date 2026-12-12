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

	// 0. OnSpawnResult + Basic attack 313100: 1.0x energy + Slot 0 ExactCooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != thorPassiveBuff {
		t.Fatalf("expected passive buff 313101 on spawn, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 ||
		len(b.Cooldowns) != 1 || b.Cooldowns[0].SlotNo != 0 || b.Cooldowns[0].CooldownMS != 670 || !b.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (313201): 2 charges, 1.93x energy + chain bounce 313211 + 3% true damage + 3-stack passive stun
	e1 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	e2 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	e3 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	if len(e1.Fires) != 1 || e1.Fires[0].DamageMult != 1.93 || len(e2.Fires) != 1 || len(e3.Fires) != 0 {
		t.Fatalf("unexpected E 2-charge behavior: e1=%+v e2=%+v e3=%+v", e1, e2, e3)
	}

	// 3 hits on 2002 -> 313131 -> 313132 -> 313133 (stun) + 313121 (immune), plus 3% true AreaHit & bounce 313211
	ctx.Actors = []ActorPosSnapshot{
		{ID: 2002, Camp: 2, X: 700, Y: 500, Alive: true},
		{ID: 2003, Camp: 2, X: 850, Y: 500, Alive: true},
	}
	h1 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	beh.OnUseSkill(ctx, 1, 2002, 800, 500) // unused when 0 charges
	h2 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	h3 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	if len(h1.AreaHits) != 1 || h1.AreaHits[0].ExtraTrueMaxHPPct != 0.03 || len(h1.Fires) != 1 || h1.Fires[0].Template != thorSkillEChain {
		t.Fatalf("expected E 3%% true AreaHit + 313211 chain bounce, got %+v", h1)
	}
	if h1.Buffs[len(h1.Buffs)-1].TemplateID != thorBuffCharge1 ||
		h2.Buffs[len(h2.Buffs)-1].TemplateID != thorBuffCharge2 ||
		h3.Buffs[len(h3.Buffs)-1].TemplateID != thorBuffCharge3 {
		t.Fatalf("unexpected passive charge progression: h1=%+v h2=%+v h3=%+v", h1.Buffs, h2.Buffs, h3.Buffs)
	}

	// 2. Space (313301): 150ms windup -> hammer 1.7x (SkipDirectDamage, OnEnd) -> field 313302 + 4 ticks of 0.85x
	sp := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	throwRes := sp.Delayed[0].Run()
	if len(throwRes.Fires) != 1 || throwRes.Fires[0].DamageMult != 1.7 || !throwRes.Fires[0].SkipDirectDamage || throwRes.Fires[0].OnEnd == nil {
		t.Fatalf("unexpected Space hammer throw: %+v", throwRes)
	}
	landRes := throwRes.Fires[0].OnEnd(900, 500)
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

	// 2b. Space windup CC interrupt -> SkillStop + 10s CD
	beh.OnUseSkill(ctx, 2, 0, 900, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	if ccTick := beh.OnTick(&ccCtx, 100); len(ccTick.SkillStops) != 1 || len(ccTick.Cooldowns) != 1 || ccTick.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("expected Space CC interrupt with 10s CD, got %+v", ccTick)
	}

	// 3. R (313401): 2 visual objects + 600ms delay -> 120px 2.29x energy + 3% true + stun 313412
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Objects) != 2 || len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R cast: %+v", rRes)
	}
	rStrike := rRes.Delayed[0].Run()
	if len(rStrike.AreaHits) != 1 || rStrike.AreaHits[0].Radius != 120 || rStrike.AreaHits[0].DamageMult != 2.29 || rStrike.AreaHits[0].ExtraTrueMaxHPPct != 0.03 || rStrike.AreaHits[0].OnHitBuffs[0] != thorBuffRStun {
		t.Fatalf("unexpected R delayed strike: %+v", rStrike)
	}
}
