package game

import (
	"testing"
)

func newPikachuTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1024,
		TankID:  10000047,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000047),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPikachuRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000047)
	if _, ok := beh.(*PikachuBehavior); !ok {
		t.Fatalf("expected *PikachuBehavior for 10000047, got %T", beh)
	}
	cfg := GetTankConfig(10000047)
	if cfg == nil {
		t.Fatal("missing tank config for 10000047")
	}
	if cfg.Combat.EnergyAtk != 268 || cfg.Combat.EnergyPen != 28 || cfg.HP != 2950 {
		t.Fatalf("unexpected Pikachu stats: %+v", cfg)
	}
}

func TestPikachu5MarksEDashSpace10TicksAndR2Charges(t *testing.T) {
	ctx := newPikachuTestCtx()
	beh := NewTankBehavior(10000047).(*PikachuBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 321100: 1.0x energy + 5-mark stun progression
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic attack: %+v", b)
	}
	for i := 1; i <= 5; i++ {
		h := beh.OnBulletHit(ctx, pikaBasicNormal, 2002)
		if i < 5 && h.Buffs[4].TemplateID != pikaMarkBuffs[i-1] {
			t.Fatalf("expected mark %d at hit %d, got %+v", pikaMarkBuffs[i-1], i, h.Buffs)
		}
		if i == 5 && h.Buffs[4].TemplateID != pikaBuffStun {
			t.Fatalf("expected stun 321111 on 5th mark, got %+v", h.Buffs)
		}
	}

	// 1. E (321201): 150ms windup -> 360px dash + 1.85x energy rect
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || len(eRes.Delayed) != 1 || eRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eDash := eRes.Delayed[0].Run()
	if len(eDash.Moves) != 1 || eDash.Moves[0].MoveType != 3 || len(eDash.AreaHits) != 1 || eDash.AreaHits[0].DamageMult != 1.85 {
		t.Fatalf("unexpected E dash result: %+v", eDash)
	}

	// 2. Space (321301): 50% DR 5s + 10 ticks of 0.75x energy (30% lifesteal)
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if sp.DamageReducePct != 0.5 || sp.DamageReduceMS != 5000 || len(sp.Buffs) != 4 {
		t.Fatalf("unexpected Space start: %+v", sp)
	}
	for tick := 1; tick <= 10; tick++ {
		beh.mu.Lock()
		tSp := beh.dischargeNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.75 || tk.AreaHits[0].Lifesteal != 0.3 {
			t.Fatalf("unexpected Space tick %d: %+v", tick, tk)
		}
	}

	// 3. R (321401): 2 charges, 150ms windup -> piercing 1.55x energy + slow 321402
	r1 := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(r1.Delayed) != 1 {
		t.Fatalf("unexpected R1 windup: %+v", r1)
	}
	r1Fire := r1.Delayed[0].Run()
	if len(r1Fire.Fires) != 1 || !r1Fire.Fires[0].Piercing || r1Fire.Fires[0].DamageMult != 1.55 {
		t.Fatalf("unexpected R1 fire: %+v", r1Fire)
	}
	r2 := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(r2.Delayed) != 1 {
		t.Fatalf("expected R2 charge, got %+v", r2)
	}
	r2.Delayed[0].Run()
	r3 := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(r3.Delayed) != 0 {
		t.Fatalf("expected no 3rd R charge, got %+v", r3)
	}
}
