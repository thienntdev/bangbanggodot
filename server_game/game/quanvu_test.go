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

	// E1 -> E2 swap: E1 MUST NOT emit Cooldowns (would overwrite 1579 swap on client!)
	e1 := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != qvSkillE2 || e1.AreaHits[0].DamageMult != 2.0 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	if len(e1.Cooldowns) != 0 {
		t.Fatalf("E1 must not emit Cooldowns alongside E2 SlotSwap, got %+v", e1.Cooldowns)
	}
	if len(e1.Skills) != 1 || e1.Skills[0].Template != qvSkillEHit {
		t.Fatalf("expected E1 to emit visual qvSkillEHit (331203), got %+v", e1.Skills)
	}
	e2 := b.OnUseSkill(ctx, 1, 206, 650, 500)
	if len(e2.SlotSwaps) != 1 || e2.SlotSwaps[0].SkillID != qvSkillE1 || e2.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("unexpected E2 result: %+v", e2)
	}
	if len(e2.Delayed) != 3 {
		t.Fatalf("expected 3 bleed ticks on E2 (0.5x + 3*0.5x), got %d", len(e2.Delayed))
	}

	// Passive +25% damage vs target < 50% HP
	lowCtx := newQuanVuTestCtx()
	lowCtx.Actors = []ActorPosSnapshot{{ID: 206, Camp: 2, X: 650, Y: 500, HP: 400, MaxHP: 1000, Alive: true}}
	lowBasic := b.OnUseSkill(lowCtx, 0, 206, 650, 500)
	if len(lowBasic.Fires) != 1 || lowBasic.Fires[0].DamageMult != 1.25 {
		t.Fatalf("expected 1.25x passive multiplier vs <50%% HP target, got %+v", lowBasic.Fires)
	}

	// R 3 charges + stack metadata + DR callback
	r1 := b.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r1.AreaHits) != 1 || r1.AreaHits[0].DamageMult != 1.5 || r1.AreaHits[0].Radius != 240 {
		t.Fatalf("unexpected R result: %+v", r1)
	}
	if len(r1.Cooldowns) != 1 || !r1.Cooldowns[0].HasCount || r1.Cooldowns[0].Count != 2 {
		t.Fatalf("expected R charge count=2 after first cast, got %+v", r1.Cooldowns)
	}
	cb := r1.AreaHits[0].OnAreaHit(1)
	if cb.DamageReducePct != 0.50 || cb.DamageReduceMS != 1500 {
		t.Fatalf("unexpected R DR callback: %+v", cb)
	}

	// Space (30% HP execute) + OnKill reset
	sp := b.OnUseSkill(ctx, 2, 206, 650, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].DamageMult != 3.6 || sp.AreaHits[0].ExecuteMaxHPPct != 0.30 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	kill := b.OnKill(ctx, 206)
	if kill.HealSelfMissingPct != 0.25 || len(kill.Cooldowns) != 3 || kill.Cooldowns[2].CooldownMS != 1500 {
		t.Fatalf("expected Space execute reset on OnKill, got %+v", kill)
	}

	// E2 timeout swaps back with remaining ~5s cooldown
	_ = b.OnUseSkill(ctx, 1, 0, 800, 500)
	tickRes := b.OnTick(ctx, time.Now().UnixMilli()+3100)
	if len(tickRes.SlotSwaps) != 1 || tickRes.SlotSwaps[0].SkillID != qvSkillE1 || tickRes.SlotSwaps[0].CooldownMS < 4000 || tickRes.SlotSwaps[0].CooldownMS > 6000 {
		t.Fatalf("expected E2 timeout to restore E1 with ~5s remaining CD, got %+v", tickRes.SlotSwaps)
	}
}
