package game

import (
	"math"
	"testing"
)

func newLuBuTestContext() (*LuBuBehavior, *ActorContext) {
	b := NewTankBehavior(10000075)
	lb, ok := b.(*LuBuBehavior)
	if !ok {
		panic("expected *LuBuBehavior")
	}
	cfg := GetTankConfig(10000075)
	ctx := &ActorContext{
		ActorID: 1075,
		TankID:  10000075,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	lb.OnSpawn(ctx)
	return lb, ctx
}

func TestLuBuSkillE1MissDoesNotUnlockE2(t *testing.T) {
	lb, ctx := newLuBuTestContext()

	res := lb.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].SkillID != 349201 || res.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected E1 8000ms cooldown, got %+v", res.Cooldowns)
	}
	if len(res.Moves) != 0 {
		t.Fatalf("expected E1 to wait 50ms before blinking (Python parity), got moves %+v", res.Moves)
	}
	if len(res.Delayed) < 2 {
		t.Fatalf("expected empower delay + 50ms E1 arrive delay, got %d", len(res.Delayed))
	}
	arriveDelay := res.Delayed[len(res.Delayed)-1]
	if arriveDelay.DelayMS != 50 {
		t.Fatalf("expected 50ms E1 arrive delay, got %d", arriveDelay.DelayMS)
	}

	arrive := arriveDelay.Run()
	if len(arrive.Moves) != 1 || arrive.Moves[0].MoveType != 5 || arrive.Moves[0].DestX != 700 {
		t.Fatalf("expected instant blink MoveType=5 to (700,500), got %+v", arrive.Moves)
	}
	if len(arrive.Skills) != 1 || arrive.Skills[0].Template != 349201 || arrive.Skills[0].Ready != 0 {
		t.Fatalf("expected landing SkillEvent 349201, got %+v", arrive.Skills)
	}
	if len(arrive.AreaHits) != 1 || arrive.AreaHits[0].OnAreaHit == nil {
		t.Fatalf("expected E1 circle AreaHit with OnAreaHit callback, got %+v", arrive.AreaHits)
	}

	// Miss (hitCount == 0): must NOT unlock E2
	missRes := arrive.AreaHits[0].OnAreaHit(0)
	if len(missRes.Buffs) != 0 || len(missRes.SlotSwaps) != 0 {
		t.Fatalf("expected no E2 unlock on miss, got buffs=%+v swaps=%+v", missRes.Buffs, missRes.SlotSwaps)
	}
	if lb.eRecast {
		t.Fatalf("expected eRecast to remain false when E1 misses")
	}
}

func TestLuBuSkillE1HitUnlocksE2AndE2RestoresRemainingCD(t *testing.T) {
	lb, ctx := newLuBuTestContext()

	res := lb.OnUseSkill(ctx, 1, 0, 700, 500)
	arrive := res.Delayed[len(res.Delayed)-1].Run()
	hitRes := arrive.AreaHits[0].OnAreaHit(2)

	if len(hitRes.Buffs) != 1 || hitRes.Buffs[0].TemplateID != 349204 || hitRes.Buffs[0].DurationMS != 3000 {
		t.Fatalf("expected 349204 recast buff for 3000ms, got %+v", hitRes.Buffs)
	}
	if len(hitRes.SlotSwaps) != 1 || hitRes.SlotSwaps[0].SlotNo != 1 || hitRes.SlotSwaps[0].SkillID != 349211 || hitRes.SlotSwaps[0].CooldownMS != 0 {
		t.Fatalf("expected slot 1 swap to 349211 (ready), got %+v", hitRes.SlotSwaps)
	}
	if len(hitRes.Delayed) != 1 || hitRes.Delayed[0].DelayMS != 3000 {
		t.Fatalf("expected 3000ms recast expiry timer, got %+v", hitRes.Delayed)
	}

	// Cast E2 (349211)
	lb.mu.Lock()
	lb.lockedUntil = 0 // simulate past 50ms lock
	lb.mu.Unlock()
	e2 := lb.OnUseSkill(ctx, 1, 0, 850, 500)
	if !e2.BypassMPCost || !e2.BypassCooldown {
		t.Fatalf("expected E2 to bypass MP and cooldown")
	}
	if len(e2.Cooldowns) != 0 {
		t.Fatalf("expected E2 not to reset 8000ms cooldown, got %+v", e2.Cooldowns)
	}
	if len(e2.AreaHits) != 1 || e2.AreaHits[0].Shape != "cone" || e2.AreaHits[0].AngleDeg != 180 || e2.AreaHits[0].Radius != 168 || math.Abs(e2.AreaHits[0].HealMissingPct-0.15) > 1e-6 {
		t.Fatalf("unexpected E2 cone AreaHit: %+v", e2.AreaHits)
	}
	var reverted *SlotSwapEvent
	for i := range e2.SlotSwaps {
		if e2.SlotSwaps[i].SlotNo == 1 {
			reverted = &e2.SlotSwaps[i]
		}
	}
	if reverted == nil || reverted.SkillID != 349201 || reverted.CooldownMS == 0 || reverted.CooldownMS > 8000 {
		t.Fatalf("expected slot 1 revert to 349201 with remaining E1 cooldown, got %+v", reverted)
	}
}

func TestLuBuSkillE2ExpiryAndEpochGuard(t *testing.T) {
	lb, ctx := newLuBuTestContext()

	res := lb.OnUseSkill(ctx, 1, 0, 700, 500)
	arrive := res.Delayed[len(res.Delayed)-1].Run()
	hitRes := arrive.AreaHits[0].OnAreaHit(1)

	// Expire after 3000ms without casting E2
	expRes := hitRes.Delayed[0].Run()
	if len(expRes.SlotSwaps) != 1 || expRes.SlotSwaps[0].SlotNo != 1 || expRes.SlotSwaps[0].SkillID != 349201 || expRes.SlotSwaps[0].CooldownMS == 0 {
		t.Fatalf("expected expiry to revert slot 1 to 349201 with remaining CD, got %+v", expRes.SlotSwaps)
	}

	// Epoch guard: OnDead cancels pending 50ms E1 arrive
	lb.mu.Lock()
	lb.lockedUntil = 0
	lb.mu.Unlock()
	res2 := lb.OnUseSkill(ctx, 1, 0, 700, 500)
	lb.OnDead(ctx)
	cancelled := res2.Delayed[len(res2.Delayed)-1].Run()
	if len(cancelled.Moves) != 0 || len(cancelled.AreaHits) != 0 {
		t.Fatalf("expected pending E1 arrive to be cancelled after OnDead, got %+v", cancelled)
	}
}

func TestLuBuPassiveEmpowerAndEnhancedBasic(t *testing.T) {
	lb, ctx := newLuBuTestContext()

	// Casting R triggers empower (15% MaxHP shield, 1500ms buffs, slot 0 -> 349121)
	// and fires R as skill (Basic=false, Piercing=true, ThroughWalls=true)
	rRes := lb.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Template != 349401 || rRes.Fires[0].Basic || !rRes.Fires[0].Piercing || !rRes.Fires[0].ThroughWalls {
		t.Fatalf("unexpected R fire (must be Basic=false, Piercing=true, ThroughWalls=true): %+v", rRes.Fires)
	}
	if len(rRes.Shields) != 1 || math.Abs(rRes.Shields[0].MaxHPPct-0.15) > 1e-6 {
		t.Fatalf("expected 15%% MaxHP shield on cast, got %+v", rRes.Shields)
	}
	if len(rRes.SlotSwaps) != 1 || rRes.SlotSwaps[0].SlotNo != 0 || rRes.SlotSwaps[0].SkillID != 349121 {
		t.Fatalf("expected slot 0 swap to 349121, got %+v", rRes.SlotSwaps)
	}

	// Enhanced basic fire: guaranteed 1.5x crit (ForceCrit=true, CritMultiplier=1.5, StructureDmgMult=0.5)
	bEnh := lb.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bEnh.Fires) != 1 {
		t.Fatalf("expected 1 enhanced basic fire, got %d", len(bEnh.Fires))
	}
	f := bEnh.Fires[0]
	if f.Template != 349121 || math.Abs(f.DamageMult-1.0) > 1e-6 || !f.ForceCrit || math.Abs(f.CritMultiplier-1.5) > 1e-6 || math.Abs(f.StructureDmgMult-0.5) > 1e-6 || !f.Basic || f.School != "physical" {
		t.Fatalf("unexpected enhanced basic fire: %+v", f)
	}

	// Normal basic hit: 96px ExactCenter splash around impact center HitX/HitY (excluding primary target), +5 MP
	ctx.TargetX, ctx.TargetY = 700, 500
	ctx.HitX, ctx.HitY = 660, 500
	hNorm := lb.OnBulletHit(ctx, 349100, 2001)
	if hNorm.MPGain != 5 || len(hNorm.AreaHits) != 1 || hNorm.AreaHits[0].Radius != 96 || !hNorm.AreaHits[0].ExactCenter || hNorm.AreaHits[0].StartX != 660 || hNorm.AreaHits[0].ExcludeTargetID != 2001 {
		t.Fatalf("unexpected normal basic hit: %+v", hNorm)
	}

	// Enhanced basic hit: 120px ExactCenter guaranteed 1.5x crit splash (-50% structures) around HitX/HitY excluding primary target, +15 MP, flat -1000ms CD on slots 1,2,10
	hEnh := lb.OnBulletHit(ctx, 349121, 2001)
	if hEnh.MPGain != 15 || len(hEnh.AreaHits) != 1 || hEnh.AreaHits[0].Radius != 120 || math.Abs(hEnh.AreaHits[0].DamageMult-1.0) > 1e-6 || !hEnh.AreaHits[0].ForceCrit || math.Abs(hEnh.AreaHits[0].CritMultiplier-1.5) > 1e-6 || math.Abs(hEnh.AreaHits[0].StructureDmgMult-0.5) > 1e-6 || !hEnh.AreaHits[0].ExactCenter || hEnh.AreaHits[0].StartX != 660 || hEnh.AreaHits[0].ExcludeTargetID != 2001 {
		t.Fatalf("unexpected enhanced basic hit: %+v", hEnh)
	}
	if len(hEnh.CooldownPcts) != 3 || hEnh.CooldownPcts[0].ReduceMS != 1000 || hEnh.CooldownPcts[1].ReduceMS != 1000 || hEnh.CooldownPcts[2].ReduceMS != 1000 {
		t.Fatalf("expected flat 1000ms CD reduction on slots 1,2,10, got %+v", hEnh.CooldownPcts)
	}

	// Verify ExactCenter 96px splash skips target center at 100px (would hit under +40px pad) and hits at 95px
	bsSplash := NewBattleState(10)
	bsSplash.AddMember(1075, 3000, 1, 10000075, 500, 500)
	bsSplash.AddMember(2001, 3000, 2, 10000001, 700, 500)
	bsSplash.AddMember(2002, 3000, 2, 10000001, 660+95, 500)
	bsSplash.AddMember(2003, 3000, 2, 10000001, 660+100, 500)
	posSplash := map[uint32]*MemberPos{
		1075: {X: 500, Y: 500},
		2001: {X: 700, Y: 500},
		2002: {X: 660 + 95, Y: 500},
		2003: {X: 660 + 100, Y: 500},
	}
	_, hitSplash := bsSplash.ApplyAreaHit(1075, 1, hNorm.AreaHits[0], posSplash, 1000)
	if len(hitSplash) != 1 || hitSplash[0] != 2002 {
		t.Fatalf("expected ExactCenter 96px splash around (660,500) to hit only 2002 (95px) and exclude 2003 (100px), got %+v", hitSplash)
	}

	// Verify enhanced 349121 splash ALWAYS crits even with 0% base crit rate (CritRateBonus == 0)
	enhRes, enhHit := bsSplash.ApplyAreaHit(1075, 1, hEnh.AreaHits[0], posSplash, 1000)
	if len(enhHit) != 2 || len(enhRes.HpDeltas) != 2 || !enhRes.HpDeltas[0].Crit || !enhRes.HpDeltas[1].Crit {
		t.Fatalf("expected 349121 ForceCrit splash to emit Crit=true even at 0%% crit chance, hit=%+v deltas=%+v", enhHit, enhRes.HpDeltas)
	}

	// Verify BattleState.ReduceSlotCooldown subtracts exact flat 1000ms
	bs := NewBattleState(10)
	bs.States[1075] = &MemberState{Camp: 1, TankID: 10000075, Alive: true}
	nowMS := int64(10000)
	bs.SetSlotCooldown(1075, 1, 5000, nowMS)
	cd, ok := bs.ReduceSlotCooldown(1075, 1, 349201, 1000, nowMS)
	if !ok || cd.CooldownMS != 4000 {
		t.Fatalf("expected remaining cooldown 4000ms after -1000ms, got ok=%v cd=%+v", ok, cd)
	}
}
