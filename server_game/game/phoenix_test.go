package game

import (
	"math"
	"testing"
)

func newPhoenixBattleEnv(tNow int64) (*BattleState, *PhoenixBehavior, *ActorContext) {
	bs := NewBattleState(180000)
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.StartTime = tNow - 5000
	bs.AddMember(109, 2450, 1, 10000059, 500, 500)
	bs.SetMemberMP(109, 100, 100, 5, 1000)
	bs.AddMember(201, 4000, 2, 10000019, 650, 500)
	bs.AddMember(202, 4000, 2, 10000058, 1200, 500)
	bs.SetMemberMP(202, 150, 150, 0, 0)

	p := NewTankBehavior(10000059).(*PhoenixBehavior)
	curNow := tNow
	p.clock = func() int64 { return curNow }

	ctx := &ActorContext{
		RoomID:         1,
		ActorID:        109,
		TankID:         10000059,
		Camp:           1,
		PosX:           500,
		PosY:           500,
		HP:             2450,
		MaxHP:          2450,
		FireIntervalMS: 1000,
		Config:         GetTankConfig(10000059),
		Bounds:         ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	return bs, p, ctx
}

func TestPhoenixRegistrationBasicAndPassiveBurn(t *testing.T) {
	tNow := int64(100000)
	bs, p, ctx := newPhoenixBattleEnv(tNow)
	p.clock = func() int64 { return tNow }
	p.OnSpawn(ctx)

	sp := p.OnSpawnResult(ctx)
	if len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != phPassiveBuff {
		t.Fatalf("expected passive burn buff %d on spawn, got %+v", phPassiveBuff, sp.Buffs)
	}

	// Slot 0 basic scales short click (550,500) -> 408px (908,500), arms slot 0 CD, Speed 583
	basic := p.OnUseSkill(ctx, 0, 0, 550, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != phBasicFlame || basic.Fires[0].DestX != 908 || basic.Fires[0].Speed != 583 || basic.Fires[0].School != "energy" || !basic.Fires[0].Basic || len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 {
		t.Fatalf("unexpected slot 0 basic fire: fires=%+v cds=%+v", basic.Fires, basic.Cooldowns)
	}

	// Passive 334111 ticks 3% target MaxHP Energy damage every 1000ms (2 ticks over 2000ms, 1 burn clock preserves NextTickAt)
	ivBefore := bs.GetEffectiveFireIntervalMS(201, tNow)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: phBuffBurn, InstID: phBuffBurn, Stacks: 1, DurationMS: 2000}, 109, tNow)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: phBuffBurnAS, InstID: phBuffBurnAS, Stacks: 1, DurationMS: 2000}, 109, tNow)
	// Verify -30% attack speed modifier on 201
	if iv := bs.GetEffectiveFireIntervalMS(201, tNow+100); iv <= ivBefore {
		t.Fatalf("expected -30%% AS debuff 334112 to slow 201 fire interval (%d -> %d)", ivBefore, iv)
	}

	pos := map[uint32]*MemberPos{109: {X: 500, Y: 500}, 201: {X: 650, Y: 500}}
	hpBefore := bs.States[201].HP
	bs.TickAt(tNow+500, pos)
	if bs.States[201].HP != hpBefore {
		t.Fatalf("expected no burn tick at 500ms, got %d -> %d", hpBefore, bs.States[201].HP)
	}
	bs.TickAt(tNow+1000, pos)
	hpAfter1 := bs.States[201].HP
	if hpAfter1 >= hpBefore {
		t.Fatalf("expected 334111 tick at 1000ms to deal HP loss (%d -> %d)", hpBefore, hpAfter1)
	}
	// Refresh 334111 at 1500ms: preserves NextTickAt = 2000 (one burn clock -> NO instant tick at 1500ms)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: phBuffBurn, InstID: phBuffBurn, Stacks: 1, DurationMS: 2000}, 109, tNow+1500)
	bs.TickAt(tNow+1600, pos)
	if bs.States[201].HP != hpAfter1 {
		t.Fatalf("expected one burn clock not to reset tick at 1600ms, got %d vs %d", bs.States[201].HP, hpAfter1)
	}
	bs.TickAt(tNow+2000, pos)
	if bs.States[201].HP >= hpAfter1 {
		t.Fatalf("expected burn tick at preserved 2000ms clock (%d -> %d)", hpAfter1, bs.States[201].HP)
	}

	// Verify 334111 imposes -30% Wound heal reduction cleanly
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: phBuffBurn, InstID: phBuffBurn, Stacks: 1, DurationMS: 2000}, 109, tNow+2100)
	if wounds := WoundReductionsLocked(bs.States[201], tNow+2150); len(wounds) != 1 || math.Abs(wounds[0]-0.30) > 0.001 {
		t.Fatalf("expected 334111 to impose 0.30 wound reduction, got %+v", wounds)
	}
}

func TestPhoenixDashSweep5TrailsProjBlockAndHalfDamage(t *testing.T) {
	tNow := int64(200000)
	bs, p, ctx := newPhoenixBattleEnv(tNow)
	p.clock = func() int64 { return tNow }
	p.OnSpawn(ctx)

	e1 := p.OnUseSkill(ctx, 1, 0, 1100, 500)
	if len(e1.Moves) != 1 || e1.Moves[0].DestX != 932 || e1.DamageReducePct != 0 || len(e1.AreaHits) != 0 || len(e1.Delayed) != 1 {
		t.Fatalf("expected paced 432px E dash with delayed sweep and no t=0 AreaHits/double DamageReducePct, got %+v", e1)
	}
	if !p.IsMoveLocked(tNow+100) || p.IsMoveLocked(tNow+950) {
		t.Fatal("expected IsMoveLocked during active E flight")
	}
	// Other skills/basic blocked during dash, except Space (slot 2)
	if blkR := p.OnUseSkill(ctx, 10, 0, 500, 500); blkR.HasEffects() {
		t.Fatalf("expected R blocked during E dash, got %+v", blkR)
	}

	// Verify 334212 blocks projectile while AOE damage still hits at 50% (334252) -> NOT 100% immune
	for _, bf := range e1.Buffs {
		bs.ApplyBuff(bf, 109, tNow)
	}
	if IsSchoolImmuneLocked(bs.States[109], "energy", tNow+100) || IsSchoolImmuneLocked(bs.States[109], "physical", tNow+100) {
		t.Fatal("expected 334212 NOT to grant full AOE/melee immunity (only projectile block)")
	}
	if blk, _ := CheckProjectileBlockedLocked(bs.States[109], false, tNow+100); !blk {
		t.Fatal("expected 334212 in projBlockAll to block projectiles")
	}
	red, _ := DamageModifiersLocked(bs.States[109], false, tNow+100)
	if len(red) != 1 || math.Abs(red[0]-0.50) > 0.001 {
		t.Fatalf("expected exact 50%% damage reduction from 334252 alone, got %+v", red)
	}

	// Drive DelayedAction dash steps across 900ms (pace dash=0.80 -> 720/0.8=900ms), counting 5 fire trails
	trails := 0
	var trailHits []DelayedAction
	stepAct := e1.Delayed[0]
	stepCount := 0
	for {
		stepCount++
		tNow += int64(stepAct.DelayMS)
		curX := int16(500 + int64(432)*minInt64(tNow-200000, p.dashEndMS-200000)/(p.dashEndMS-200000))
		stepRes := stepAct.RunEx(&DelayedContext{PosX: curX, PosY: 500})
		for _, ob := range stepRes.Objects {
			if ob.Template == phObjTrail {
				trails++
			}
		}
		for _, dl := range stepRes.Delayed {
			if len(stepRes.Objects) > 0 && dl.DelayMS == 1000 {
				trailHits = append(trailHits, dl)
			} else if dl.DelayMS <= phEDashSweepMS {
				stepAct = dl
			}
		}
		if !p.dashActive {
			if len(stepRes.Moves) != 1 || stepRes.Moves[0].MoveType != 5 {
				t.Fatalf("expected dash end MoveType 5 stop, got %+v", stepRes.Moves)
			}
			break
		}
		if stepCount > 40 {
			t.Fatal("dash delayed loop exceeded 40 steps")
		}
	}
	if trails != 5 || len(trailHits) != 5 {
		t.Fatalf("expected 5 fire trails 334241 along dash, got trails=%d (%d delayed)", trails, len(trailHits))
	}

	// Verify 1000ms shared trail hit cooldown across overlapping trails for both tanks & monsters
	tNow += 1000
	th1 := trailHits[0].RunEx(&DelayedContext{})
	if th1.AreaHits[0].SkipNPCs || th1.AreaHits[0].OnAreaHitMonsters == nil {
		t.Fatal("expected fire trail 334241 to hit NPCs as well as tanks")
	}
	th1.AreaHits[0].OnAreaHitTargets([]uint32{201})
	th1.AreaHits[0].OnAreaHitMonsters([]uint32{9001})
	th2 := trailHits[1].RunEx(&DelayedContext{})
	if !th2.AreaHits[0].HitSet[201] || !th2.AreaHits[0].HitSet[9001] {
		t.Fatal("expected second overlapping trail to skip 201 and monster 9001 already burned within 1000ms")
	}

	// Root (BuffEffectRoot=36) interrupts active E dash cleanly via OnControl
	eRoot := p.OnUseSkill(ctx, 1, 0, 1100, 500)
	if !eRoot.Delayed[0].RunEx(&DelayedContext{PosX: 520, PosY: 500}).AreaHits[0].CountNPCHitsInCallback {
		t.Fatal("expected E dash AreaHit to set CountNPCHitsInCallback=true")
	}
	rootStop := p.OnControl(ctx, 201, 356402) // BuffEffectRoot 36
	if p.dashActive || len(rootStop.Moves) != 1 || rootStop.Moves[0].MoveType != 5 {
		t.Fatalf("expected Root 36 OnControl to cancel active E dash with MoveType 5, got dash=%v %+v", p.dashActive, rootStop)
	}
}

func TestPhoenixEggCostShieldBreakCompletionAndR(t *testing.T) {
	tNow := int64(300000)
	bs, p, ctx := newPhoenixBattleEnv(tNow)
	p.clock = func() int64 { return tNow }
	p.OnSpawn(ctx)

	// R hits 192px with 2.14x & StructureDmgMult 0.60
	rRes := p.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].DamageMult != 2.14 || rRes.AreaHits[0].StructureDmgMult != 0.60 || rRes.AreaHits[0].Radius != 192 {
		t.Fatalf("unexpected R result: %+v", rRes.AreaHits)
	}

	// Case A: Space egg deducts 50% MaxHP (down to min 1), adds named 334304 shield, wave 5 completes rebirth
	sp := p.OnUseSkill(ctx, 2, 0, 500, 500)
	if sp.SetSelfHP != 1225 || len(sp.Shields) != 1 || sp.Shields[0].TemplateID != phBuffEggShld || sp.Shields[0].MaxHPPct != 0.50 {
		t.Fatalf("expected SetSelfHP=1225 and named 334304 shield, got SetSelfHP=%d Shields=%+v", sp.SetSelfHP, sp.Shields)
	}
	// Check external Stun during Egg MUST NOT break Egg
	if cc := p.OnControl(ctx, 201, 333125); cc.HasEffects() || !p.eggActive {
		t.Fatalf("expected external CC NOT to break Phoenix Egg, got %+v", cc)
	}

	wave := sp.Delayed[0]
	for i := 1; i <= 5; i++ {
		tNow += 500
		wRes := wave.RunEx(&DelayedContext{
			PosX:           500,
			PosY:           500,
			HasNamedShield: func(tid uint32) bool { return tid == phBuffEggShld },
		})
		if i < 5 {
			if len(wRes.AreaHits) != 1 || wRes.AreaHits[0].DamageMult != 0.88 || wRes.HealSelfMaxPct != 0 {
				t.Fatalf("unexpected egg wave %d: %+v", i, wRes)
			}
			wave = wRes.Delayed[0]
		} else {
			if wRes.HealSelfMaxPct != 5.0 || len(wRes.Cooldowns) != 2 || len(wRes.AreaHits) != 2 || !wRes.AreaHits[1].NoDamage {
				t.Fatalf("expected wave 5 5.0x full heal + E/R reset + NoDamage stun pulse, got %+v", wRes)
			}
			// Verify 5.0x heal overcomes -30% Wound reduction (334111 burn) to still heal Phoenix to 100% MaxHP
			bs.SetHP(109, 200)
			bs.ApplyBuff(BuffEvent{TargetID: 109, TemplateID: phBuffBurn, InstID: phBuffBurn, Stacks: 1, DurationMS: 2000}, 201, tNow)
			if newHP, _, ok := bs.HealMaxHPPct(109, wRes.HealSelfMaxPct, tNow+50); !ok || newHP != 2450 {
				t.Fatalf("expected 5.0x Nirvana heal to restore full 2450 HP even through -30%% burn wound, got %d (ok=%v)", newHP, ok)
			}
			if p.eggActive {
				t.Fatal("expected eggActive false after rebirth")
			}
		}
	}

	// Case B: Non-334304 ShieldBroken does NOT cancel Egg; only BrokenShieldIDs containing 334304 cancels Egg
	lowCtx := *ctx
	lowCtx.HP = 500
	spFail := p.OnUseSkill(&lowCtx, 2, 0, 500, 500)
	if spFail.SetSelfHP != 1 {
		t.Fatalf("expected 50%% MaxHP cost clamped to min 1 HP (500-1225 -> 1), got %d", spFail.SetSelfHP)
	}
	otherBrkCtx := *ctx
	otherBrkCtx.ShieldBroken = true
	otherBrkCtx.BrokenShieldIDs = []uint32{323101}
	if ignoreBrk := p.OnTakeDamage(&otherBrkCtx, 201, 500, true); !p.eggActive || ignoreBrk.HasEffects() {
		t.Fatalf("expected non-334304 ShieldBroken NOT to cancel Egg, got active=%v %+v", p.eggActive, ignoreBrk)
	}
	brkCtx := *ctx
	brkCtx.BrokenShieldIDs = []uint32{phBuffEggShld}
	brkRes := p.OnTakeDamage(&brkCtx, 201, 1500, true)
	if p.eggActive || len(brkRes.Buffs) < 6 {
		t.Fatalf("expected 334304 shield break to cancel Egg + grant 334321 fail buff, got active=%v %+v", p.eggActive, brkRes.Buffs)
	}
	tNow += 500
	if late := spFail.Delayed[0].RunEx(&DelayedContext{}); late.HasEffects() {
		t.Fatalf("expected canceled egg delayed wave to be ignored, got %+v", late)
	}

	// Check CanCastSlotUseInStun for Phoenix Space 334031 (iUseInStun=1) in BattleState
	bs.ApplyBuff(BuffEvent{TargetID: 109, TemplateID: 333125, InstID: 333125, Stacks: 1, DurationMS: 1000}, 201, tNow)
	if bs.CanCastSlot(109, 2, tNow+50) || !bs.CanCastSlotUseInStun(109, 2, tNow+50) {
		t.Fatal("expected Phoenix Space blocked under CanCastSlot while stunned, allowed under CanCastSlotUseInStun")
	}
}
