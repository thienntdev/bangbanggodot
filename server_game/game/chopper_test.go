package game

import (
	"testing"
)

func newChopperTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1007,
		TankID:  10000029,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000029),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestChopperRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000029)
	if _, ok := beh.(*ChopperBehavior); !ok {
		t.Fatalf("expected *ChopperBehavior for 10000029, got %T", beh)
	}
	cfg := GetTankConfig(10000029)
	if cfg == nil {
		t.Fatal("missing tank config for 10000029")
	}
	if cfg.Combat.EnergyAtk != 225 || cfg.Combat.EnergyPen != 30 {
		t.Fatalf("unexpected Chopper stats: %+v", cfg.Combat)
	}
}

func TestChopperPassiveShieldBreakAndReturn(t *testing.T) {
	ctx := newChopperTestCtx()
	beh := NewTankBehavior(10000029).(*ChopperBehavior)
	beh.OnSpawn(ctx)

	bRes := beh.OnUseSkill(ctx, 0, chopBasicNormal, 800, 500)
	if !bRes.BypassMPCost || len(bRes.Shields) != 1 || bRes.Shields[0].MaxHPPct != 0.25 {
		t.Fatalf("expected BypassMPCost & 25%% initial shield, got %+v", bRes)
	}

	// Break 25% shield (~613 HP)
	brk := beh.OnTakeDamage(ctx, 2002, 700, false)
	if beh.shieldActive || len(brk.Buffs) != 2 {
		t.Fatalf("expected shield break & 15s wait buff, got %+v", brk)
	}

	beh.mu.Lock()
	retMS := beh.shieldReturnMS
	beh.mu.Unlock()
	ret := beh.OnTick(ctx, retMS)
	if !beh.shieldActive || len(ret.Shields) != 1 || ret.Shields[0].MaxHPPct != 0.25 {
		t.Fatalf("expected shield return after 15s, got %+v", ret)
	}
}

func TestChopperESpaceAuraAndRCharges(t *testing.T) {
	ctx := newChopperTestCtx()
	beh := NewTankBehavior(10000029).(*ChopperBehavior)
	beh.OnSpawn(ctx)

	// E: heal & speed boost (plus initial shield buff 304111 on first action)
	eRes := beh.OnUseSkill(ctx, 1, chopSkillE, 500, 500)
	if !eRes.BypassMPCost || eRes.HealSelfMaxPct != 0.24 || len(eRes.Buffs) != 2 {
		t.Fatalf("unexpected E heal result: %+v", eRes)
	}

	// Space: 6s aura with 50% DR & 12 heal ticks
	sp := beh.OnUseSkill(ctx, 2, chopSkillSpace, 500, 500)
	if !sp.BypassMPCost || sp.DamageReducePct != 0.5 || !beh.auraActive {
		t.Fatalf("unexpected Space aura start: %+v", sp)
	}
	beh.mu.Lock()
	tBase := beh.auraNextMS
	beh.mu.Unlock()
	for i := 0; i < 12; i++ {
		tk := beh.OnTick(ctx, tBase+int64(i)*500)
		if tk.HealSelfMaxPct <= 0 {
			t.Fatalf("expected heal on Space tick %d", i)
		}
		if i == 11 && (!tk.ClearDamageReduce || len(tk.Cooldowns) != 1 || tk.Cooldowns[0].CooldownMS != 25000) {
			t.Fatalf("expected ClearDamageReduce & 25s CD at end of aura, got %+v", tk)
		}
	}
	if beh.auraActive {
		t.Fatal("expected Space aura to end after 12 ticks")
	}

	// R: 2 charges, rect wave 2.26x energy + push 240px
	r1 := beh.OnUseSkill(ctx, 10, chopSkillR, 800, 500)
	if beh.rCount != 1 || len(r1.AreaHits) != 1 || r1.AreaHits[0].DamageMult != 2.26 || !r1.AreaHits[0].PushTargets || r1.AreaHits[0].School != "energy" {
		t.Fatalf("unexpected R wave 1: %+v", r1)
	}
	r2 := beh.OnUseSkill(ctx, 10, chopSkillR, 800, 500)
	if beh.rCount != 0 || len(r2.AreaHits) != 1 {
		t.Fatalf("unexpected R wave 2: %+v", r2)
	}
}
