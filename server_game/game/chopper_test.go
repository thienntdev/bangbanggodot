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

	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Shields) != 1 || spRes.Shields[0].MaxHPPct != 0.25 || len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != chopBuffShield {
		t.Fatalf("expected OnSpawnResult 25%% shield & buff 304111, got %+v", spRes)
	}

	bRes := beh.OnUseSkill(ctx, 0, chopBasicNormal, 800, 500)
	if !bRes.BypassMPCost || len(bRes.Fires) != 1 || bRes.Fires[0].Speed != 565 || len(bRes.Cooldowns) != 1 || bRes.Cooldowns[0].CooldownMS != 950 {
		t.Fatalf("expected BypassMPCost, Speed=565 & 950ms Slot 0 CD, got %+v", bRes)
	}

	// Break 25% shield via ShieldBroken (even when hpLoss == 0)
	brkCtx := *ctx
	brkCtx.MaxHP = 2450
	brkCtx.ShieldBroken = true
	brk := beh.OnTakeDamage(&brkCtx, 2002, 0, false)
	if beh.shieldActive || len(brk.Buffs) != 2 {
		t.Fatalf("expected shield break & 15s wait buff on ShieldBroken, got %+v", brk)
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

	// E: heal targeted ally 2.6x EnergyAtk + 304202 speed buff
	eRes := beh.OnUseSkill(ctx, 1, chopSkillE, 500, 500)
	if !eRes.BypassMPCost || len(eRes.AreaHits) != 1 || !eRes.AreaHits[0].NoDamage || eRes.AreaHits[0].AllyHealMult != 2.6 || len(eRes.AreaHits[0].AllyBuffs) != 1 || eRes.AreaHits[0].AllyBuffs[0] != chopBuffESpeed {
		t.Fatalf("unexpected E heal result: %+v", eRes)
	}

	// Space: 6s aura with 50% DR & 12 ally heal ticks (0.7x EnergyAtk + 304312 in 300px)
	sp := beh.OnUseSkill(ctx, 2, chopSkillSpace, 500, 500)
	if !sp.BypassMPCost || sp.DamageReducePct != 0.5 || !beh.auraActive {
		t.Fatalf("unexpected Space aura start: %+v", sp)
	}
	beh.mu.Lock()
	tBase := beh.auraNextMS
	beh.mu.Unlock()
	for i := 0; i < 12; i++ {
		tk := beh.OnTick(ctx, tBase+int64(i)*500)
		if len(tk.AreaHits) != 1 || !tk.AreaHits[0].NoDamage || tk.AreaHits[0].AllyHealMult != 0.7 || tk.AreaHits[0].Radius != 300 {
			t.Fatalf("expected ally heal AreaHit on Space tick %d, got %+v", i, tk.AreaHits)
		}
		if i == 11 && (!tk.ClearDamageReduce || len(tk.Cooldowns) != 1 || tk.Cooldowns[0].CooldownMS != 25000) {
			t.Fatalf("expected ClearDamageReduce & 25s CD at end of aura, got %+v", tk)
		}
	}
	if beh.auraActive {
		t.Fatal("expected Space aura to end after 12 ticks")
	}

	// R: 2 charges (HasCount=true), piercing wave 480 px/s, 2.26x energy + 1.5x minion mult + push 240px + slow on hit
	r1 := beh.OnUseSkill(ctx, 10, chopSkillR, 800, 500)
	if beh.rCount != 1 || len(r1.Cooldowns) != 1 || !r1.Cooldowns[0].HasCount || r1.Cooldowns[0].Count != 1 {
		t.Fatalf("expected HasCount=true Count=1 on R1 cooldown, got %+v", r1.Cooldowns)
	}
	if len(r1.Fires) != 1 || r1.Fires[0].Speed != 480 || r1.Fires[0].DamageMult != 2.26 || r1.Fires[0].MinionDmgMult != 1.5 || r1.Fires[0].HitRadius != 134 || !r1.Fires[0].Piercing || !r1.Fires[0].ThroughWalls || r1.Fires[0].School != "energy" {
		t.Fatalf("unexpected R wave 1 fire: %+v", r1.Fires)
	}
	rHit := beh.OnBulletHit(ctx, chopSkillR, 2002)
	if len(rHit.Moves) != 1 || rHit.Moves[0].TargetID != 2002 || rHit.Moves[0].DestX != 800+240 || rHit.Moves[0].Speed != 480 || len(rHit.Buffs) != 1 || rHit.Buffs[0].TemplateID != chopBuffRSlow {
		t.Fatalf("expected 240px push and slow buff on R hit, got %+v", rHit)
	}
	r2 := beh.OnUseSkill(ctx, 10, chopSkillR, 800, 500)
	if beh.rCount != 0 || len(r2.Fires) != 1 {
		t.Fatalf("unexpected R wave 2: %+v", r2)
	}
}
