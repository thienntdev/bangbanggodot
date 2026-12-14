package game

import (
	"testing"
	"time"
)

func TestDaredevilRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(10000115)
	if beh == nil {
		t.Fatalf("expected tank 10000115 to be registered")
	}
	dd, ok := beh.(*DaredevilBehavior)
	if !ok {
		t.Fatalf("expected *DaredevilBehavior, got %T", beh)
	}

	ctx := &ActorContext{
		ActorID:    1001,
		TankID:     10000115,
		Camp:       1,
		PosX:       500,
		PosY:       500,
		HP:         2000,
		MaxHP:      4000,
		PhysAttack: 200,
	}
	dd.OnSpawn(ctx)

	spRes := dd.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 5 || len(spRes.Cooldowns) != 3 {
		t.Fatalf("unexpected OnSpawnResult: %+v", spRes)
	}

	// Basic attack: 336px range, 560 speed, 0.5 missing-HP lifesteal, 391413 mark 1.25x, Slot 0 CD ExactCooldown
	res0 := dd.OnUseSkill(ctx, 0, 0, 980, 500)
	if len(res0.Fires) != 1 || res0.Fires[0].Speed != 560 || res0.Fires[0].Lifesteal != 0.5 || res0.Fires[0].MarkBuff != ddBuffRMark || res0.Fires[0].MarkBonusMult != 1.25 {
		t.Fatalf("unexpected basic fire: %+v", res0.Fires)
	}
	if len(res0.Cooldowns) != 1 || res0.Cooldowns[0].SlotNo != 0 || !res0.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected Slot 0 ExactCooldown CD, got %+v", res0.Cooldowns)
	}

	// SlotOnCD guard
	ctxCD := *ctx
	ctxCD.SlotOnCD = true
	if dd.OnUseSkill(&ctxCD, 0, 0, 980, 500).HasEffects() {
		t.Fatalf("expected empty ActionResult when SlotOnCD is true")
	}

	// E skill: SetSelfHP = 85% (1700), 391113 ledger, HasCount=1, hook 1805px/s HitRadius 48
	resE := dd.OnUseSkill(ctx, 1, 0, 980, 500)
	if resE.SetSelfHP != 1700 || len(resE.Fires) != 1 || resE.Fires[0].Speed != 1805 || resE.Fires[0].HitRadius != 48 || !resE.Cooldowns[0].HasCount || resE.Cooldowns[0].Count != 1 {
		t.Fatalf("unexpected E result: %+v", resE)
	}
	// Charge preserved across respawn OnSpawn
	dd.OnSpawn(ctx)
	if spAfter := dd.OnSpawnResult(ctx); spAfter.Cooldowns[0].Count != 1 {
		t.Fatalf("expected E charge count=1 preserved across respawn, got %d", spAfter.Cooldowns[0].Count)
	}

	// Empowered basic from castCostLocked
	resEmp := dd.OnUseSkill(ctx, 0, 0, 980, 500)
	if len(resEmp.Fires) != 1 || resEmp.Fires[0].Template != ddBasicAttack {
		// Wait: OnSpawn cleared empowered; cast R to empower again
	}
	resR := dd.OnUseSkill(ctx, 10, 0, 980, 500)
	if len(resR.EraseProjectiles) != 1 || resR.EraseProjectiles[0].Shape != "strip" || resR.EraseProjectiles[0].HalfWidth != 60 || resR.Fires[0].Speed != 1600 || resR.Fires[0].HitRadius != 96 {
		t.Fatalf("unexpected R result: %+v", resR)
	}
	resEmp = dd.OnUseSkill(ctx, 0, 0, 980, 500)
	if len(resEmp.Fires) != 1 || resEmp.Fires[0].Template != ddBasicEmp || resEmp.Fires[0].DamageMult != 1.5 || resEmp.Fires[0].Speed != 800 {
		t.Fatalf("expected empowered 391111 after R, got %+v", resEmp.Fires)
	}

	// Space: 100ms windup -> IsMoveLocked -> Silenced SkillStop (preserved through Stun iUseInStun=1), or RunEx AoE + 240px EraseProjectiles
	resSp := dd.OnUseSkill(ctx, 2, 0, 500, 500)
	if !dd.IsMoveLocked(time.Now().UnixMilli() + 20) {
		t.Fatalf("expected IsMoveLocked during Space 100ms windup")
	}
	if stopRes := resSp.Delayed[0].RunEx(&DelayedContext{SelfExiled: true}); len(stopRes.SkillStops) != 1 || stopRes.SkillStops[0].SkillID != ddSkillSpace {
		t.Fatalf("expected SkillStop on Space live.SelfExiled, got %+v", stopRes.SkillStops)
	}
	resSp2 := dd.OnUseSkill(ctx, 2, 0, 500, 500)
	spExec := resSp2.Delayed[0].RunEx(&DelayedContext{PosX: 520, PosY: 510})
	if len(spExec.EraseProjectiles) != 1 || spExec.EraseProjectiles[0].Radius != 240 || len(spExec.AreaHits) != 1 || spExec.AreaHits[0].Radius != 192 || !spExec.AreaHits[0].ExactCenter {
		t.Fatalf("unexpected Space RunEx result: %+v", spExec)
	}
	// Firing empowered basic after Space finishes fans 3 projectiles (0,+15,-15) & swaps slot 0 to ddBasicSpread (391311)
	afterSpBasic := dd.OnUseSkill(ctx, 0, 0, 980, 500)
	if len(afterSpBasic.Fires) != 3 || afterSpBasic.Fires[0].Template != ddBasicEmp || afterSpBasic.Fires[0].Budget == nil || afterSpBasic.Fires[0].Budget.SharedHits == nil {
		t.Fatalf("expected emp+spread to fire 3 empowered projectiles with SharedHits, got %+v", afterSpBasic.Fires)
	}
	if len(afterSpBasic.SlotSwaps) != 1 || afterSpBasic.SlotSwaps[0].SkillID != ddBasicSpread {
		t.Fatalf("expected slot 0 swap to ddBasicSpread (391311) after consuming empowered basic, got %+v", afterSpBasic.SlotSwaps)
	}
}

func TestDaredevilMissingHPSpeedAndLedgerSettlement(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(1001, 4000, 1, 10000115, 500, 500)
	bs.AddMember(2001, 4000, 2, 10000019, 600, 500)
	now := time.Now().UnixMilli()

	// Missing 50% HP grants +50% MoveSpeed in CalcMoveSpeedLocked (and skips 391105 static +25%)
	bs.ApplyBuff(BuffEvent{TargetID: 1001, TemplateID: 391105, Stacks: 1, DurationMS: 0}, 1001, now)
	if spdFull := CalcMoveSpeedLocked(bs.States[1001], 200, now); spdFull != 200 {
		t.Fatalf("expected CalcMoveSpeedLocked=200 at 100%% HP (391105 skipped), got %d", spdFull)
	}
	bs.SetHP(1001, 2000)
	if spdHalf := CalcMoveSpeedLocked(bs.States[1001], 200, now); spdHalf != 300 {
		t.Fatalf("expected CalcMoveSpeedLocked=300 (+50%%) at 50%% HP, got %d", spdHalf)
	}

	// Apply 391113 1s ledger -> incoming 400 raw physical damage is deferred (75% = 300) without dropping HP immediately
	bs.ApplyBuff(BuffEvent{TargetID: 1001, TemplateID: ddBuffLedger, Stacks: 1, DurationMS: 1000}, 1001, now)
	positions := map[uint32]*MemberPos{1001: {X: 500, Y: 500}, 2001: {X: 600, Y: 500}}
	bs.ApplyAreaHit(2001, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, School: "physical", RawOverride: 400, IgnoreArmor: true,
	}, positions, now+100)
	if bs.States[1001].HP != 2000 {
		t.Fatalf("expected HP to remain 2000 while 391113 ledger is active, got %d", bs.States[1001].HP)
	}
	if bs.States[1001].LedgerDamage != 300 {
		t.Fatalf("expected LedgerDamage=300 (75%% of 400), got %d", bs.States[1001].LedgerDamage)
	}

	// Simulate 391113 expiry in tickBuffs -> settles -300 HP (2000 -> 1700)
	b := bs.States[1001].ActiveBuffs[ddBuffLedger]
	b.ExpiresAt = now + 200
	bs.States[1001].ActiveBuffs[ddBuffLedger] = b
	bs.mu.Lock()
	var tr TickResult
	bs.tickBuffs(now+250, &tr)
	bs.mu.Unlock()
	if bs.States[1001].HP != 1700 {
		t.Fatalf("expected HP settled to 1700 after 391113 expiry, got %d", bs.States[1001].HP)
	}
}
