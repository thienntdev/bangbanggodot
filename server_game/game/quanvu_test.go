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

	// E1 -> E2 swap: E1 MUST emit ServerOnly Cooldowns + KeepServerCooldown on E2 SlotSwap
	// (suppressing Msg 1572 so it never overwrites Msg 1579 E2 swap on client while keeping server CD!),
	// MUST NOT deal t=0 endpoint AreaHits, and schedules 20ms step ticks.
	e1 := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != qvSkillE2 || !e1.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	if len(e1.Cooldowns) != 1 || !e1.Cooldowns[0].ServerOnly || e1.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("E1 must emit single ServerOnly 8000ms Cooldown alongside E2 SlotSwap, got %+v", e1.Cooldowns)
	}
	if len(e1.AreaHits) != 0 {
		t.Fatalf("E1 must NOT fire t=0 AreaHits before dash reaches enemy, got %+v", e1.AreaHits)
	}
	if len(e1.Skills) != 1 || e1.Skills[0].Template != qvSkillE1 {
		t.Fatalf("expected E1 cast to emit qvSkillE1 (331201), got %+v", e1.Skills)
	}
	if len(e1.Delayed) != 1 || e1.Delayed[0].DelayMS > 20 || e1.Delayed[0].RunEx == nil {
		t.Fatalf("expected E1 to schedule 20ms RunEx dash step, got %+v", e1.Delayed)
	}

	// Step early at (520,500) while enemy 206 is at (650,500) -> no hit yet, continues stepping
	stepEarly := e1.Delayed[0].RunEx(&DelayedContext{
		PosX:   520,
		PosY:   500,
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{{ID: 206, Camp: 2, X: 650, Y: 500, Alive: true}},
	})
	if len(stepEarly.AreaHits) != 0 || len(stepEarly.Delayed) != 1 {
		t.Fatalf("expected early E1 dash step not to hit enemy at 650 yet, got %+v", stepEarly)
	}
	// Step reaches contact at (620,500) (206 at 650 with radius 36 -> contact around x=614), stopping dash and ignoring untargetable/207 behind
	stepHit := stepEarly.Delayed[0].RunEx(&DelayedContext{
		PosX:   620,
		PosY:   500,
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{
			{ID: 206, Camp: 2, X: 650, Y: 500, Alive: true},
			{ID: 207, Camp: 2, X: 760, Y: 500, Alive: true},
		},
	})
	if len(stepHit.Moves) != 1 || stepHit.Moves[0].MoveType != 5 || stepHit.Moves[0].DestX != 610 {
		t.Fatalf("expected E1 to stop cleanly at contact point (610,500), got %+v", stepHit.Moves)
	}
	if len(stepHit.Skills) != 1 || stepHit.Skills[0].Template != qvSkillEHit || stepHit.Skills[0].TargetID != 206 {
		t.Fatalf("expected E1 hit slash 331203 on first target 206, got %+v", stepHit.Skills)
	}
	if len(stepHit.AreaHits) != 1 || stepHit.AreaHits[0].TargetID != 206 || stepHit.AreaHits[0].DamageMult != 1.5 || len(stepHit.AreaHits[0].OnHitBuffs) != 1 || stepHit.AreaHits[0].OnHitBuffs[0] != qvBuffERoot {
		t.Fatalf("expected E1 hit to damage & root only 206, got %+v", stepHit.AreaHits)
	}
	if len(stepHit.Delayed) != 0 {
		t.Fatalf("expected E1 dash to terminate after first target hit, got %d delayed steps", len(stepHit.Delayed))
	}

	e2 := b.OnUseSkill(ctx, 1, 206, 650, 500)
	if len(e2.SlotSwaps) != 1 || e2.SlotSwaps[0].SkillID != qvSkillE1 || !e2.SlotSwaps[0].PreserveCooldown || e2.SlotSwaps[0].CooldownMS != 8000 {
		t.Fatalf("unexpected E2 result: %+v", e2)
	}
	if len(e2.Delayed) != 3 || len(e2.AreaHits) != 1 || e2.AreaHits[0].DamageMult != 1.5 {
		t.Fatalf("expected 1.5x instant + 3 bleed ticks on E2, got areaHits=%+v delayed=%d", e2.AreaHits, len(e2.Delayed))
	}

	// Gate C checks: E1 skips stealth (Untargetable) targets, hits monster NPCs, handles CC cancel & E2 cancel mid-dash
	b.OnSpawn(ctx)
	e1Stealth := b.OnUseSkill(ctx, 1, 0, 800, 500)
	stepStealth := e1Stealth.Delayed[0].RunEx(&DelayedContext{
		PosX:   650,
		PosY:   500,
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{{ID: 206, Camp: 2, X: 600, Y: 500, Alive: true, Untargetable: true}},
		NPCs:   []ActorPosSnapshot{{ID: 9001, Camp: 2, X: 640, Y: 500, Alive: true}},
	})
	if len(stepStealth.AreaHits) != 1 || stepStealth.AreaHits[0].TargetID != 9001 {
		t.Fatalf("expected E1 dash to skip untargetable tank 206 and stop on NPC 9001, got %+v", stepStealth.AreaHits)
	}

	b.OnSpawn(ctx)
	e1Abort := b.OnUseSkill(ctx, 1, 0, 980, 500)
	// E2 recast cancels ongoing E1 dash
	e2Cancel := b.OnUseSkill(&ActorContext{
		RoomID: 1, ActorID: 106, TankID: 10000056, Camp: 1, PosX: 600, PosY: 500,
		Actors: []ActorPosSnapshot{{ID: 206, Camp: 2, X: 700, Y: 500, Alive: true}},
		Bounds: ctx.Bounds,
	}, 1, 206, 700, 500)
	if len(e2Cancel.Moves) != 1 || len(e2Cancel.AreaHits) != 1 {
		t.Fatalf("expected E2 recast mid-dash to blink to 206, got %+v", e2Cancel)
	}
	staleStep := e1Abort.Delayed[0].RunEx(&DelayedContext{
		PosX:   700,
		PosY:   500,
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{{ID: 206, Camp: 2, X: 700, Y: 500, Alive: true}},
	})
	if len(staleStep.AreaHits) != 0 || len(staleStep.Moves) != 0 {
		t.Fatalf("expected E2 cast to cancel unfinished E1 dash step, got %+v", staleStep)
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
	if len(deadRes.SlotSwaps) != 1 || deadRes.SlotSwaps[0].SkillID != qvSkillE1 || !deadRes.SlotSwaps[0].PreserveCooldown || deadRes.SlotSwaps[0].CooldownMS < 7000 {
		t.Fatalf("expected dying during E2 to swap Slot 1 back to E1 preserving remaining CD, got %+v", deadRes.SlotSwaps)
	}

	// Gate C extra: E2 bleed RunEx tracks moving target and requires 331212 buff; Space rejects invalid target when Actors populated
	b.OnSpawn(ctx)
	_ = b.OnUseSkill(ctx, 1, 0, 800, 500)
	e2Live := b.OnUseSkill(&ActorContext{
		RoomID: 1, ActorID: 106, TankID: 10000056, Camp: 1, PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{{ID: 206, Camp: 2, X: 650, Y: 500, Alive: true}},
		Bounds: ctx.Bounds,
	}, 1, 206, 650, 500)
	if len(e2Live.Delayed) != 3 || e2Live.Delayed[0].RunEx == nil {
		t.Fatalf("expected E2 to schedule 3 RunEx bleed ticks, got %+v", e2Live.Delayed)
	}
	bleedMoved := e2Live.Delayed[0].RunEx(&DelayedContext{
		Actors:        []ActorPosSnapshot{{ID: 206, Camp: 2, X: 820, Y: 500, Alive: true}},
		IsTargetAlive: func(id uint32) bool { return id == 206 },
	})
	if len(bleedMoved.AreaHits) != 1 || bleedMoved.AreaHits[0].StartX != 820 || bleedMoved.AreaHits[0].RequireTargetBuff != qvBuffEBleed || bleedMoved.AreaHits[0].RequireTargetBuffCaster != 106 {
		t.Fatalf("expected E2 bleed RunEx to track moved target at 820 and require 331212 caster buff, got %+v", bleedMoved.AreaHits)
	}
	bleedDead := e2Live.Delayed[1].RunEx(&DelayedContext{
		Actors:        []ActorPosSnapshot{{ID: 206, Camp: 2, X: 820, Y: 500, Alive: false}},
		IsTargetAlive: func(id uint32) bool { return false },
	})
	if len(bleedDead.AreaHits) != 0 {
		t.Fatalf("expected E2 bleed RunEx to skip dead target, got %+v", bleedDead.AreaHits)
	}

	spNoTarget := b.OnUseSkill(&ActorContext{
		RoomID: 1, ActorID: 106, TankID: 10000056, Camp: 1, PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{{ID: 206, Camp: 2, X: 650, Y: 500, Alive: true, Untargetable: true}},
		Bounds: ctx.Bounds,
	}, 2, 206, 650, 500)
	if len(spNoTarget.AreaHits) != 0 {
		t.Fatalf("expected Space to reject untargetable target when Actors populated, got %+v", spNoTarget.AreaHits)
	}
}
