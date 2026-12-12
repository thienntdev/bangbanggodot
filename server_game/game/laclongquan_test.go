package game

import (
	"math"
	"testing"
	"time"
)

func TestLacLongQuanStatsSkinAndConfig(t *testing.T) {
	cfg := GetTankConfig(10000094)
	if cfg == nil {
		t.Fatal("missing TankConfig for 10000094")
	}
	if cfg.HP != 3439 || cfg.Combat.Armor != 219 || cfg.Combat.Attack != 236 || cfg.Combat.Pierce != 31 {
		t.Fatalf("unexpected physical stats: HP=%v Combat=%+v", cfg.HP, cfg.Combat)
	}
	if cfg.Combat.EnergyDef != 195 || cfg.Combat.EnergyAtk != 107 || cfg.Combat.EnergyPen != 18 {
		t.Fatalf("unexpected energy stats: %+v", cfg.Combat)
	}
	if cfg.FireRateMS != 850 || cfg.MoveSpeed != 170 {
		t.Fatalf("unexpected mobility/fire stats: FireRate=%d MoveSpeed=%d", cfg.FireRateMS, cfg.MoveSpeed)
	}
	base, ok := tankBaseStatsTable[10000094]
	if !ok || base.Range != 336 {
		t.Fatalf("unexpected base range in tankBaseStatsTable: ok=%v Range=%d", ok, base.Range)
	}
	skills := GetTankSkills(10000094)
	wantSkills := [4]uint32{387201, 387301, 387101, 387401}
	if skills != wantSkills {
		t.Fatalf("skills=%v, want %v", skills, wantSkills)
	}
	if ext := SkinExternalID(2909413); ext != 10689 {
		t.Fatalf("expected skin 2909413 -> external 10689, got %d", ext)
	}
	if tr := TranslateSkinSkill(10689, 387331); tr != 609331 {
		t.Fatalf("expected skill translation 387331 -> 609331, got %d", tr)
	}
}

func TestLacLongQuanIndependentShieldsAndBreak(t *testing.T) {
	bs := NewBattleState(180000)
	now := time.Now().UnixMilli()
	bs.IntroUntil = 0
	bs.StartTime = now - 5000
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500}
	bs.AddMember(101, 3439, 1, 10000094, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 580, 500)
	positions := map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 580, Y: 500},
	}

	beh := NewTankBehavior(10000094).(*LacLongQuanBehavior)
	ctx := &ActorContext{
		RoomID:  1,
		ActorID: 101,
		TankID:  10000094,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(10000094),
		Bounds:  bs.MapBounds,
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: 10000094, Camp: 1, X: 500, Y: 500, HP: 3439, MaxHP: 3439, Alive: true},
			{ID: 201, TankID: 10000019, Camp: 2, X: 580, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		},
	}
	beh.OnSpawn(ctx)
	sp := beh.OnSpawnResult(ctx)
	if len(sp.Shields) != 1 || sp.Shields[0].TemplateID != 387101 || sp.Shields[0].MaxHPPct != 0.15 {
		t.Fatalf("expected passive shield 387101 15%% MaxHP, got %+v", sp.Shields)
	}

	for _, bf := range sp.Buffs {
		bs.ApplyBuff(bf, 101, now)
	}
	sPassive, ok := bs.AddNamedShield(101, 387101, 0, 0.15, 0, now)
	if !ok || sPassive != 516 {
		t.Fatalf("expected passive shield 516, got %d (ok=%v)", sPassive, ok)
	}

	rRes := beh.OnUseSkill(ctx, 10, 0, 580, 500)
	if len(rRes.Shields) != 1 || rRes.Shields[0].TemplateID != 387405 || rRes.Shields[0].DurationMS != 2000 {
		t.Fatalf("expected R shield 387405 2000ms, got %+v", rRes.Shields)
	}
	for _, bf := range rRes.Buffs {
		bs.ApplyBuff(bf, 101, now)
	}
	sTotal, _ := bs.AddNamedShield(101, 387405, 0, 0.15, 2000, now)
	if sTotal != 1032 {
		t.Fatalf("expected stacked independent shields 1032, got %d", sTotal)
	}

	// Hit 1: deals 321 true damage (3.0 * 107) -> timed R shield 387405 absorbs first; passive 387101 untouched
	tickHit, _ := bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, School: "true", DamageMult: 3.0,
	}, positions, now+100)
	if len(tickHit.TakeDamages) != 1 || tickHit.TakeDamages[0].ShieldBroken || len(tickHit.TakeDamages[0].BrokenShieldIDs) != 0 {
		t.Fatalf("partial hit on 387405 must not break any shield, got %+v", tickHit.TakeDamages)
	}
	if rem := bs.States[101].Shield; rem != 711 {
		t.Fatalf("expected remaining shield 711 (516 passive + 195 R), got %d", rem)
	}

	// Simulate R shield 387405 2000ms expiry -> 387405 leftover vanishes cleanly, 387101 (516) remains intact!
	bs.mu.Lock()
	ab := bs.States[101].ActiveBuffs[387405]
	ab.ExpiresAt = now - 1
	bs.States[101].ActiveBuffs[387405] = ab
	bs.mu.Unlock()
	tickExp := bs.Tick(positions)
	if bs.States[101].Shield != 516 {
		t.Fatalf("expected passive shield 516 intact after R shield expired, got %d (ShieldChanges=%+v)", bs.States[101].Shield, tickExp.ShieldChanges)
	}
	if resExp := beh.OnTakeDamage(ctx, 201, 0, true); len(resExp.AreaHits) > 0 {
		t.Fatalf("expiry must not trigger shield break burst")
	}

	// Next hit 642 true dmg (6.0 * 107) -> breaks passive 387101, emits BrokenShieldIDs=[387101]
	tickBreak, _ := bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, School: "true", DamageMult: 6.0,
	}, positions, time.Now().UnixMilli())
	if len(tickBreak.TakeDamages) != 1 || !tickBreak.TakeDamages[0].ShieldBroken {
		t.Fatalf("expected passive shield break event, got %+v", tickBreak.TakeDamages)
	}
	ctx.BrokenShieldIDs = tickBreak.TakeDamages[0].BrokenShieldIDs
	ctx.ShieldBroken = true
	brk := beh.OnTakeDamage(ctx, 201, tickBreak.TakeDamages[0].Damage, true)
	if len(brk.AreaHits) != 1 || brk.AreaHits[0].Radius != 192 || brk.AreaHits[0].DamageMult != 2.31 || brk.AreaHits[0].StructureDmgMult != 1.0 || !brk.AreaHits[0].ExactCenter || !brk.AreaHits[0].BlockedByDynamicWater {
		t.Fatalf("unexpected passive break AreaHit: %+v", brk.AreaHits)
	}
	if len(brk.Delayed) != 1 || brk.Delayed[0].DelayMS != 15000 {
		t.Fatalf("expected 15000ms shield regen delayed action, got %+v", brk.Delayed)
	}
	// Stale generation check: after OnSpawn, delayed callback must be a no-op
	beh.OnSpawn(ctx)
	if stale := brk.Delayed[0].Run(); len(stale.Shields) > 0 || len(stale.Buffs) > 0 {
		t.Fatalf("expected stale lifeEpoch shield callback to be ignored, got %+v", stale)
	}

	// Lethal hit breaking 387101 must NOT trigger shield break burst, and clears active Water Form with 30s*CDR CD
	beh.OnUseSkill(ctx, 2, 0, 500, 500) // enter Water Form
	ctx.BrokenShieldIDs = []uint32{387101}
	ctx.Killed = true
	ctx.CDRPct = 0.20
	lethal := beh.OnTakeDamage(ctx, 201, 5000, true)
	if len(lethal.AreaHits) != 0 || len(lethal.Delayed) != 0 {
		t.Fatalf("lethal hit breaking shield must NOT trigger shield explosion, got AreaHits=%+v Delayed=%+v", lethal.AreaHits, lethal.Delayed)
	}
	if len(lethal.Cooldowns) != 1 || lethal.Cooldowns[0].SlotNo != 2 || lethal.Cooldowns[0].CooldownMS != 30000 {
		t.Fatalf("expected death during form to put Space on 30s CD, got %+v", lethal.Cooldowns)
	}
	if len(lethal.SlotSwaps) < 2 || lethal.SlotSwaps[1].CooldownMS != 24000 {
		t.Fatalf("expected slot 2 swap with scaled 24000ms CD on death during form, got %+v", lethal.SlotSwaps)
	}
}

func TestLacLongQuanBasic387313APOnlyAndWaterHit(t *testing.T) {
	bs := NewBattleState(180000)
	now := time.Now().UnixMilli()
	bs.IntroUntil = 0
	bs.StartTime = now - 5000
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500}
	bs.AddMember(101, 3439, 1, 10000094, 400, 500)
	bs.AddMember(201, 3000, 2, 10000019, 480, 500)
	bs.AddMember(202, 5000, 2, 10000019, 580, 500)

	// Verify 387313 boosts physical Attack only, NOT EnergyAtk
	basePhys := bs.GetEffectivePhysAttack(101, now)
	baseEnergy := bs.GetEffectiveEnergyAttack(101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 387313, InstID: 387313, Stacks: 4, DurationMS: 5000}, 101, now)
	gotPhys := bs.GetEffectivePhysAttack(101, now)
	gotEnergy := bs.GetEffectiveEnergyAttack(101, now)
	if math.Abs(gotPhys-basePhys*1.20) > 0.01 {
		t.Fatalf("expected 4 stacks 387313 (+20%% phys ATK) -> %.2f, got %.2f", basePhys*1.20, gotPhys)
	}
	if math.Abs(gotEnergy-baseEnergy) > 0.01 {
		t.Fatalf("expected 387313 to NOT boost energy attack (%.2f), got %.2f", baseEnergy, gotEnergy)
	}

	beh := NewTankBehavior(10000094).(*LacLongQuanBehavior)
	ctx := &ActorContext{
		RoomID:         1,
		ActorID:        101,
		TankID:         10000094,
		Camp:           1,
		PosX:           400,
		PosY:           500,
		Config:         GetTankConfig(10000094),
		Bounds:         bs.MapBounds,
		FireIntervalMS: 680,
	}
	// Normal 387100 rejects zero-length / out-of-bounds
	if res := beh.OnUseSkill(ctx, 0, 0, 400, 500); len(res.Fires) > 0 {
		t.Fatalf("expected zero-length basic to be rejected")
	}
	if res := beh.OnUseSkill(ctx, 0, 0, -50, 500); len(res.Fires) > 0 {
		t.Fatalf("expected out-of-bounds basic to be rejected")
	}
	norm := beh.OnUseSkill(ctx, 0, 0, 500, 500)
	if len(norm.Fires) != 1 || norm.Fires[0].Speed != 560 || norm.Fires[0].DestX != 736 || norm.Fires[0].LifeMS != 600 {
		t.Fatalf("unexpected normal basic 387100: %+v", norm.Fires)
	}
	if len(norm.Cooldowns) != 1 || !norm.Cooldowns[0].ExactCooldown || norm.Cooldowns[0].CooldownMS != 680 {
		t.Fatalf("expected exact slot 0 fire interval 680ms, got %+v", norm.Cooldowns)
	}

	// Enter Water Form -> fire 387311
	beh.OnUseSkill(ctx, 2, 0, 500, 500)
	water := beh.OnUseSkill(ctx, 0, 0, 500, 500)
	if len(water.Fires) != 1 || water.Fires[0].Template != 387311 || water.Fires[0].Speed != 960 || water.Fires[0].DestX != 880 || water.Fires[0].LifeMS != 500 || water.Fires[0].HitRadius != 48 || !water.Fires[0].SkipDirectDamage {
		t.Fatalf("unexpected water basic 387311: %+v", water.Fires)
	}

	// Verify real BattleState bullet collision with SkipDirectDamage=true skips direct damage & emits BulletHitEvent once
	bs.AddBullet(&BulletFlight{
		ID:               99,
		OwnerID:          101,
		Camp:             1,
		Template:         387311,
		StartX:           400,
		StartY:           500,
		DestX:            880,
		DestY:            500,
		Speed:            960,
		StartTime:        time.Now().UnixMilli() - 60, // elapsed 60ms -> already traveled > 40px past 480
		LifeMS:           500,
		Power:            236,
		School:           "physical",
		DamageMult:       1.5,
		Basic:            true,
		HitRadius:        48,
		SkipDirectDamage: true,
	})
	positions := map[uint32]*MemberPos{
		101: {X: 400, Y: 500},
		201: {X: 480, Y: 500},
		202: {X: 580, Y: 500}, // within 144px of 201
	}
	bTick := bs.Tick(positions)
	if bs.States[201].HP != 3000 {
		t.Fatalf("SkipDirectDamage bullet must deal 0 direct HP damage before OnBulletHit AOE, got HP=%d", bs.States[201].HP)
	}
	if len(bTick.BulletHits) != 1 || bTick.BulletHits[0].TargetID != 201 {
		t.Fatalf("expected BulletHitEvent on 201, got %+v", bTick.BulletHits)
	}

	// OnBulletHit(387311) must NOT exclude TargetID (hits both 201 and 202 with 1.5x + 387312/387316) and swaps Space2 at 4 stacks
	var lastHit ActionResult
	for i := 1; i <= 4; i++ {
		hitCtx := *ctx
		hitCtx.TargetX, hitCtx.TargetY = 480, 500
		lastHit = beh.OnBulletHit(&hitCtx, 387311, 201)
		if len(lastHit.AreaHits) != 1 || lastHit.AreaHits[0].ExcludeTargetID != 0 || !lastHit.AreaHits[0].ExactCenter || !lastHit.AreaHits[0].BlockedByDynamicWater || !lastHit.AreaHits[0].Basic {
			t.Fatalf("hit %d: unexpected splash AreaHit (must include primary target): %+v", i, lastHit.AreaHits)
		}
		if lastHit.HealSelfMissingPct != 0.05 {
			t.Fatalf("hit %d: expected 5%% missing HP heal, got %v", i, lastHit.HealSelfMissingPct)
		}
	}
	if len(lastHit.SlotSwaps) != 1 || lastHit.SlotSwaps[0].SkillID != 387331 || !lastHit.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("expected 4th hit to unlock Space 2 enhanced 387331, got %+v", lastHit.SlotSwaps)
	}
	hitTick, hitPlayers := bs.ApplyAreaHit(101, 1, lastHit.AreaHits[0], positions, time.Now().UnixMilli())
	if len(hitPlayers) != 2 || bs.States[201].HP >= 3000 || bs.States[202].HP >= 5000 {
		t.Fatalf("expected both primary 201 and neighbor 202 damaged by 387311 splash, hitPlayers=%v HP201=%d HP202=%d tick=%+v",
			hitPlayers, bs.States[201].HP, bs.States[202].HP, hitTick.TakeDamages)
	}
}

func TestLacLongQuanE20msDashPushAndCCInterrupt(t *testing.T) {
	beh := NewTankBehavior(10000094).(*LacLongQuanBehavior)
	ctx := &ActorContext{
		RoomID:  1,
		ActorID: 101,
		TankID:  10000094,
		Camp:    1,
		PosX:    300,
		PosY:    500,
		Config:  GetTankConfig(10000094),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500},
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 300, Y: 500, Alive: true},
			{ID: 201, Camp: 2, X: 360, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 420, Y: 500, Alive: true, CCImmune: true},
		},
	}

	e1 := beh.OnUseSkill(ctx, 1, 0, 600, 500)
	if len(e1.Moves) != 1 || e1.Moves[0].DestX != 492 || e1.Moves[0].MoveType != 1 || e1.Moves[0].Speed != 480 {
		t.Fatalf("unexpected E1 move: %+v", e1.Moves)
	}
	if len(e1.Cooldowns) != 1 || !e1.Cooldowns[0].ServerOnly || e1.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected E1 server-only 8000ms CD, got %+v", e1.Cooldowns)
	}
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != 387231 || e1.SlotSwaps[0].CooldownMS != 500 {
		t.Fatalf("expected E1 swap to 387231 with 500ms gap, got %+v", e1.SlotSwaps)
	}
	// Blocked while dashing
	if !beh.IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected IsMoveLocked=true during E1 dash")
	}
	if bCast := beh.OnUseSkill(ctx, 0, 0, 500, 500); len(bCast.Fires) > 0 {
		t.Fatalf("expected slot 0 blocked while dashing E1")
	}

	// Step 1 (20ms): reads live PosX=350 -> contacts 201 (dist 10 <= 36), pushes 201 +192px along cast direction!
	step1 := e1.Delayed[0].RunEx(&DelayedContext{
		PosX:   350,
		PosY:   500,
		Bounds: ctx.Bounds,
		Actors: ctx.Actors,
	})
	if len(step1.Moves) != 1 || step1.Moves[0].TargetID != 201 || step1.Moves[0].DestX != 552 || step1.Moves[0].MoveType != 1 || step1.Moves[0].Speed != 480 {
		t.Fatalf("expected E1 step 1 to push enemy 201 to 552, got %+v", step1.Moves)
	}
	if len(step1.AreaHits) != 0 {
		t.Fatalf("E1 mid-dash step must not fire end burst early")
	}

	// Step 2 (40ms): CC interrupt cancels dash at live PosX=410 without firing 168px end burst
	ccStop := step1.Delayed[0].RunEx(&DelayedContext{
		PosX:       410,
		PosY:       500,
		Bounds:     ctx.Bounds,
		Controlled: true,
		Actors:     ctx.Actors,
	})
	if len(ccStop.AreaHits) != 0 {
		t.Fatalf("CC interrupt must cancel end burst, got %+v", ccStop.AreaHits)
	}
	if len(ccStop.Moves) != 1 || ccStop.Moves[0].MoveType != 5 || ccStop.Moves[0].DestX != 410 {
		t.Fatalf("expected CC stop move at live PosX=410, got %+v", ccStop.Moves)
	}

	// Reset gap and test E2 full walk-through -> skips CCImmune 202 push & fires 168px 1.57x + 387210
	beh.mu.Lock()
	beh.eGapUntilMS = 0
	beh.e2UntilMS = time.Now().UnixMilli() + 2000
	beh.mu.Unlock()
	e2 := beh.OnUseSkill(ctx, 1, 0, 700, 500)
	if !e2.BypassCooldown || len(e2.Moves) != 1 || e2.Moves[0].DestX != 540 || e2.Moves[0].Speed != 600 {
		t.Fatalf("unexpected E2 cast: %+v", e2)
	}
	cur := e2
	pushedImmune := false
	for steps := 0; steps < 60 && len(cur.Delayed) > 0; steps++ {
		livePos := int16(300 + (steps+1)*20)
		if livePos > 540 {
			livePos = 540
		}
		cur = cur.Delayed[0].RunEx(&DelayedContext{
			PosX:   livePos,
			PosY:   500,
			Bounds: ctx.Bounds,
			Actors: ctx.Actors,
		})
		for _, mv := range cur.Moves {
			if mv.TargetID == 202 {
				pushedImmune = true
			}
		}
	}
	if pushedImmune {
		t.Fatalf("E2 must NOT push CCImmune enemy 202")
	}
	if len(cur.AreaHits) != 1 || cur.AreaHits[0].Radius != 168 || cur.AreaHits[0].DamageMult != 1.57 || !cur.AreaHits[0].ExactCenter || cur.AreaHits[0].StructureDmgMult != 0.5 || len(cur.AreaHits[0].OnHitBuffs) != 1 || cur.AreaHits[0].OnHitBuffs[0] != 387210 {
		t.Fatalf("unexpected E2 end burst: %+v", cur.AreaHits)
	}
}

func TestLacLongQuanSpaceAndREdgeCases(t *testing.T) {
	beh := NewTankBehavior(10000094).(*LacLongQuanBehavior)
	ctx := &ActorContext{
		RoomID:  1,
		ActorID: 101,
		TankID:  10000094,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		CDRPct:  0.20,
		Config:  GetTankConfig(10000094),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500},
	}

	// Space 1 with 20% CDR: 8000 (not CDR scaled) + 30000*0.8 (24000) = 32000 ExactCooldown ServerOnly
	sp1 := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp1.Cooldowns) != 1 || !sp1.Cooldowns[0].ExactCooldown || !sp1.Cooldowns[0].ServerOnly || sp1.Cooldowns[0].CooldownMS != 32000 {
		t.Fatalf("expected Space1 server CD 32000 Exact+ServerOnly, got %+v", sp1.Cooldowns)
	}
	if len(sp1.SlotSwaps) != 2 || sp1.SlotSwaps[1].SkillID != 387321 || !sp1.SlotSwaps[1].KeepServerCooldown {
		t.Fatalf("expected Space1 slot swap to 387321 KeepServerCooldown, got %+v", sp1.SlotSwaps)
	}

	// Space 2 out of 600px range -> rejected
	if bad := beh.OnUseSkill(ctx, 2, 0, 1200, 500); len(bad.Skills) > 0 {
		t.Fatalf("expected Space2 > 600px to be rejected, got %+v", bad)
	}
	// Space 2 un-enhanced valid
	sp2 := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp2.Skills) != 1 || sp2.Skills[0].Template != 387321 || len(sp2.Delayed) != 2 {
		t.Fatalf("expected normal Space2 wave 387321 with prop+impact, got %+v", sp2)
	}
	w1 := sp2.Delayed[1].Run()
	if len(w1.AreaHits) != 1 || w1.AreaHits[0].Radius != 192 || w1.AreaHits[0].DamageMult != 2.16 || w1.AreaHits[0].StructureDmgMult != 1.0 || w1.AreaHits[0].OnHitBuffs[0] != 387327 {
		t.Fatalf("unexpected normal wave1 AreaHit: %+v", w1.AreaHits)
	}

	// R with NO enemy within 192px -> rejected (returns empty)
	if rEmpty := beh.OnUseSkill(ctx, 10, 0, 600, 500); len(rEmpty.Skills) > 0 || len(rEmpty.Cooldowns) > 0 {
		t.Fatalf("expected R with no target <= 192px to fail silently, got %+v", rEmpty)
	}

	// R prioritizes visible tank player over closer NPC
	ctx.NPCs = []ActorPosSnapshot{{ID: 5001, Camp: 2, X: 540, Y: 500, HP: 1000, MaxHP: 1000, Alive: true}}
	ctx.Actors = []ActorPosSnapshot{{ID: 201, Camp: 2, X: 680, Y: 500, HP: 3000, MaxHP: 3000, Alive: true}}
	rCast := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rCast.Skills) != 1 || rCast.Skills[0].TargetID != 201 || rCast.Skills[0].DestX != 680 {
		t.Fatalf("expected R to prioritize player 201 over closer NPC 5001, got %+v", rCast.Skills)
	}
	if len(rCast.AreaHits) != 1 || len(rCast.AreaHits[0].OnHitBuffs) != 2 || rCast.AreaHits[0].Radius != 168 || rCast.AreaHits[0].DamageMult != 2.04 || rCast.AreaHits[0].StructureDmgMult != 0.5 || !rCast.AreaHits[0].ExactCenter || !rCast.AreaHits[0].BlockedByDynamicWater {
		t.Fatalf("unexpected R AreaHit: %+v", rCast.AreaHits)
	}
}

func TestLacLongQuanSlotOnCDAndBotFormDetection(t *testing.T) {
	beh := NewTankBehavior(10000094).(*LacLongQuanBehavior)
	ctx := &ActorContext{
		RoomID:  1,
		ActorID: 101,
		TankID:  10000094,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		SlotOnCD: true,
		Config:  GetTankConfig(10000094),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500},
		Actors:  []ActorPosSnapshot{{ID: 201, Camp: 2, X: 600, Y: 500, HP: 3000, MaxHP: 3000, Alive: true}},
	}

	// SlotOnCD=true must return empty AND NOT mutate dash / e2UntilMS / inForm!
	if r0 := beh.OnUseSkill(ctx, 0, 0, 600, 500); r0.HasEffects() {
		t.Fatalf("slot 0 with SlotOnCD must return empty")
	}
	if r1 := beh.OnUseSkill(ctx, 1, 0, 700, 500); r1.HasEffects() {
		t.Fatalf("slot 1 E1 with SlotOnCD must return empty")
	}
	if beh.IsMoveLocked(time.Now().UnixMilli() + 10) {
		t.Fatalf("rejected E1 on CD must NOT lock movement or set dash")
	}
	if beh.e2UntilMS != 0 {
		t.Fatalf("rejected E1 on CD must NOT open E2 window")
	}
	if r2 := beh.OnUseSkill(ctx, 2, 0, 500, 500); r2.HasEffects() {
		t.Fatalf("slot 2 Space1 with SlotOnCD must return empty")
	}
	if beh.inForm {
		t.Fatalf("rejected Space1 on CD must NOT mutate inForm")
	}
	if r10 := beh.OnUseSkill(ctx, 10, 0, 600, 500); r10.HasEffects() {
		t.Fatalf("slot 10 R with SlotOnCD must return empty")
	}

	// Bot AI checks 387301 only for form (lingering 387313 after form ends must NOT trigger Water Form range/actions)
	bs := NewBattleState(180000)
	now := time.Now().UnixMilli()
	bs.AddMember(101, 3439, 1, 10000094, 500, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 387313, InstID: 387313, Stacks: 4, DurationMS: 5000}, 101, now)
	bot := bs.States[101]
	if r := BotBasicRange(bs, bot, ctx.Config, now); r != 336 {
		t.Fatalf("lingering 387313 without 387301 must use normal basic range 336, got %v", r)
	}
	if r := BotDesiredRange(bs, bot, ctx.Config, now); r != 180 {
		t.Fatalf("lingering 387313 without 387301 must use normal desired range 180, got %v", r)
	}
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 387301, InstID: 387301, Stacks: 1, DurationMS: 8000}, 101, now)
	if r := BotBasicRange(bs, bot, ctx.Config, now); r != 480 {
		t.Fatalf("active 387301 must use Water Form range 480, got %v", r)
	}

	// Bot E2 recast via chooseBotCombatAction: clear Space form buff first so E2 branch is evaluated
	delete(bot.ActiveBuffs, 387301)
	bs.AddMember(201, 5000, 2, 10000019, 720, 500)
	bs.MapBounds = ctx.Bounds
	bs.SetSlotCooldownExact(101, 1, 7500, now)
	bs.SetSlotCooldownExact(101, 2, 20000, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 387202, InstID: 387202, Stacks: 1, DurationMS: 2000}, 101, now)
	botPositions := map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 720, Y: 500},
	}
	bs.MoveWalls = []WallRect{{Left: 520, Top: 400, Right: 530, Bottom: 600}}
	navWall := &BotNavState{}
	kitBlocked := newBotKitCtx(bs, navWall, 101, bot, ctx.Config, botPositions[101], botPositions, 720, 500, 220, &EliteDecision{TargetID: 201, GoalX: 720, GoalY: 500}, now)
	if blockedChoice, ok := chooseBotCombatAction(&kitBlocked); ok && blockedChoice.SlotNo == 1 {
		t.Fatalf("expected bot E2 dash (blink=false) to reject wall-blocked path at x=520, got %+v", blockedChoice)
	}

	bs.MoveWalls = []WallRect{{Left: 650, Top: 400, Right: 690, Bottom: 600}}
	navOpen := &BotNavState{}
	kitOpen := newBotKitCtx(bs, navOpen, 101, bot, ctx.Config, botPositions[101], botPositions, 720, 500, 220, &EliteDecision{TargetID: 201, GoalX: 720, GoalY: 500}, now)
	e2Choice, ok := chooseBotCombatAction(&kitOpen)
	if !ok || e2Choice.SlotNo != 1 {
		t.Fatalf("expected LLQ bot chooseBotCombatAction to recast E2 with 387202 while E1 on CD, got ok=%v choice=%+v", ok, e2Choice)
	}
	behBot := NewTankBehavior(10000094).(*LacLongQuanBehavior)
	ctxBot := &ActorContext{RoomID: 1, ActorID: 101, TankID: 10000094, Camp: 1, PosX: 500, PosY: 500, Config: ctx.Config, Bounds: ctx.Bounds, DashWalls: bs.MoveWalls}
	e1Bot := behBot.OnUseSkill(ctxBot, 1, 0, 720, 500)
	if len(e1Bot.Moves) != 1 || e1Bot.Moves[0].DestX >= 650 {
		t.Fatalf("expected dash clip before wall x=650, got %+v", e1Bot.Moves)
	}
}
