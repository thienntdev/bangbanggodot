package game

import (
	"testing"
	"time"
)

func newQuanVuTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 106,
		TankID:  10000056,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 650,
		TargetY: 500,
		Config: &TankConfig{
			HP:         3325,
			MP:         100,
			MoveSpeed:  155,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    250,
				Armor:     260,
				Pierce:    33,
				EnergyAtk: 107,
				EnergyDef: 230,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestQuanVuRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000056)
	if _, ok := b.(*QuanVuBehavior); !ok {
		t.Fatalf("expected *QuanVuBehavior, got %T", b)
	}
	ctx := newQuanVuTestCtx()
	b.OnSpawn(ctx)

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != qvBasicBlade || basic.Fires[0].School != "physical" {
		t.Fatalf("unexpected basic blade fire: %+v", basic.Fires)
	}

	// E1 -> E2 swap
	e1 := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != qvSkillE2 || e1.AreaHits[0].DamageMult != 2.0 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	e2 := b.OnUseSkill(ctx, 1, 206, 650, 500)
	if len(e2.SlotSwaps) != 1 || e2.SlotSwaps[0].SkillID != qvSkillE1 || e2.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("unexpected E2 result: %+v", e2)
	}

	// R 3 charges + DR callback
	r1 := b.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r1.AreaHits) != 1 || r1.AreaHits[0].DamageMult != 1.5 || r1.AreaHits[0].Radius != 240 {
		t.Fatalf("unexpected R result: %+v", r1)
	}
	cb := r1.AreaHits[0].OnAreaHit(1)
	if cb.DamageReducePct != 0.50 || cb.DamageReduceMS != 1500 {
		t.Fatalf("unexpected R DR callback: %+v", cb)
	}

	// Space + OnKill reset
	sp := b.OnUseSkill(ctx, 2, 206, 650, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].DamageMult != 3.6 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	kill := b.OnKill(ctx, 206)
	if kill.HealSelfMissingPct != 0.25 || len(kill.Cooldowns) != 3 || kill.Cooldowns[2].CooldownMS != 1500 {
		t.Fatalf("expected Space execute reset on OnKill, got %+v", kill)
	}

	_ = time.Now()
}
