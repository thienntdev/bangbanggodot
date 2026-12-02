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
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != qvSkillE2 || e1.AreaHits[0].DamageMult != 1.5 {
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
	if len(e2.Delayed) != 3 || len(e2.AreaHits) != 1 || e2.AreaHits[0].DamageMult != 1.5 {
		t.Fatalf("expected 1.5x instant + 3 bleed ticks on E2, got areaHits=%+v delayed=%d", e2.AreaHits, len(e2.Delayed))
	}

	// Passive +25% damage vs target < 50% HP works even on free-aim basic attacks (targetID == 0)
	if len(basic.Fires) != 1 || basic.Fires[0].LowHPThreshold != 0.50 || basic.Fires[0].LowHPBonusMult != 1.25 {
		t.Fatalf("expected 0.50/1.25x passive threshold on basic fire, got %+v", basic.Fires)
	}
	bs := NewBattleState(10)
	bs.States[106] = &MemberState{Camp: 1, TankID: 10000056, Alive: true}
	bs.States[206] = &MemberState{Camp: 2, TankID: 10000019, HP: 1000, MaxHP: 1000, Alive: true}
	bf := &BulletFlight{OwnerID: 106, Power: 250, DamageMult: 1.0, School: "physical", LowHPThreshold: 0.50, LowHPBonusMult: 1.25}
	dmgFull, _ := bs.calculateDamageEx(bf, 206, 1000)
	bs.States[206].HP = 400
	dmgLow, _ := bs.calculateDamageEx(bf, 206, 1000)
	if dmgLow <= dmgFull {
		t.Fatalf("expected +25%% passive bullet damage when target <50%% HP (full=%d, low=%d)", dmgFull, dmgLow)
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
	if len(cb.CooldownPcts) != 1 || cb.CooldownPcts[0].SlotNo != 1 || cb.CooldownPcts[0].TotalReducePct != 0.10 {
		t.Fatalf("expected R hit to reduce E cooldown by 10%% of effective total CD, got %+v", cb.CooldownPcts)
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

	// Dying while holding E2 must reset Slot 1 back to E1 with remaining cooldown
	b.OnSpawn(ctx)
	_ = b.OnUseSkill(ctx, 1, 0, 800, 500)
	deadCtx := newQuanVuTestCtx()
	deadCtx.Killed = true
	deadRes := b.OnTakeDamage(deadCtx, 206, 5000, true)
	if len(deadRes.SlotSwaps) != 1 || deadRes.SlotSwaps[0].SkillID != qvSkillE1 || deadRes.SlotSwaps[0].CooldownMS < 7000 {
		t.Fatalf("expected dying during E2 to swap Slot 1 back to E1 with remaining CD, got %+v", deadRes.SlotSwaps)
	}
	if len(deadRes.Cooldowns) != 1 || deadRes.Cooldowns[0].SkillID != qvSkillE1 || deadRes.Cooldowns[0].CooldownMS < 7000 {
		t.Fatalf("expected dying during E2 to emit E1 Cooldown, got %+v", deadRes.Cooldowns)
	}
}
