package game

import (
	"math"
	"testing"
)

func newBaymaxTestState(now int64) (*BattleState, *BaymaxBehavior) {
	bs := NewBattleState(180000)
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3075, 1, bmTankID, 500, 500)
	bs.AddMember(102, 1000, 1, 10000019, 800, 500)
	bs.AddMember(103, 2000, 1, 10000019, 650, 500)
	bs.AddMember(202, 5000, 2, 10000019, 700, 500)
	bs.AddMember(203, 5000, 2, 10000019, 900, 500)
	bs.SetMemberMP(101, 100, 100, 5, 1000)
	bm := NewTankBehavior(bmTankID).(*BaymaxBehavior)
	return bs, bm
}

func makeBaymaxCtx(bs *BattleState, id uint32, px, py int16, actors []ActorPosSnapshot, now int64) *ActorContext {
	mp, hasMP := int32(0), false
	var hp, maxHP int32
	if st := bs.GetMemberState(id); st != nil {
		hp, maxHP = st.HP, st.MaxHP
		if st.MaxMP > 0 {
			mp, hasMP = st.MP, true
		}
	}
	return &ActorContext{
		RoomID:        1,
		ActorID:       id,
		TankID:        bmTankID,
		Camp:          1,
		PosX:          px,
		PosY:          py,
		HP:            hp,
		MaxHP:         maxHP,
		MP:            mp,
		HasMP:         hasMP,
		PhysAttack:    bs.GetEffectivePhysAttack(id, now),
		Config:        GetTankConfig(bmTankID),
		Bounds:        bs.MapBounds,
		Actors:        actors,
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		CanCastSlot:   func(slot uint8) bool { return bs.CanCastSlot(id, slot, now) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now) },
		BuffVersion:   func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) },
	}
}

func applyBMBuffs(bs *BattleState, casterID uint32, buffs []BuffEvent, now int64) {
	for _, bf := range buffs {
		if bf.InstID == 0 {
			bf.InstID = bf.TemplateID
		}
		cid := casterID
		if bf.CasterID != 0 {
			cid = bf.CasterID
		}
		if applied, _, _ := bs.ApplyBuff(bf, cid, now); applied && !bf.Remove && bf.OnApplied != nil {
			bf.OnApplied(bs.BuffVersion(bf.TargetID, bf.TemplateID))
		}
	}
}

func TestBaymaxRegistrationBasicAndRespawnPersistence(t *testing.T) {
	now := int64(10000)
	bs, bm := newBaymaxTestState(now)
	bm.clock = func() int64 { return now }

	ctx := makeBaymaxCtx(bs, 101, 500, 500, nil, now)
	bm.OnSpawn(ctx)
	spRes := bm.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != bmPassiveID {
		t.Fatalf("expected 347101 passive on first spawn, got %+v", spRes.Buffs)
	}
	if len(spRes.Cooldowns) != 1 || spRes.Cooldowns[0].SlotNo != 1 || spRes.Cooldowns[0].Count != 3 {
		t.Fatalf("expected slot 1 count 3 on spawn, got %+v", spRes.Cooldowns)
	}

	// Slot 0: reject start==dest; valid shot emits fixed 336px bullet, 600ms life, BasicFireCooldownMS (1250ms)
	if same := bm.OnUseSkill(ctx, 0, 0, 500, 500); same.HasEffects() {
		t.Fatalf("expected basic attack with start==dest rejected, got %+v", same)
	}
	basic := bm.OnUseSkill(ctx, 0, 0, 1200, 500)
	expCD := BasicFireCooldownMS(ctx)
	if len(basic.Fires) != 1 || basic.Fires[0].DestX != 836 || basic.Fires[0].LifeMS != 600 ||
		len(basic.Cooldowns) != 1 || basic.Cooldowns[0].CooldownMS != expCD || !basic.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack result (expCD=%d): %+v", expCD, basic)
	}

	// Spend 1 E charge and trigger passive 347101 cooldown, then die and respawn
	_ = bm.OnUseSkill(ctx, 1, 0, 700, 500)
	bs.SetHP(101, 500) // <= 30% of 3075
	ctxLow := makeBaymaxCtx(bs, 101, 500, 500, []ActorPosSnapshot{{ID: 101, Camp: 1, X: 500, Y: 500, HP: 500, MaxHP: 3075, Alive: true}}, now)
	emRes := bm.OnTick(ctxLow, now)
	if len(emRes.Heals) != 1 || bm.eCharges != 2 {
		t.Fatalf("expected passive heal + eCharges=2 before death, got heal=%+v eCharges=%d", emRes.Heals, bm.eCharges)
	}

	now += 5000
	deadCtx := makeBaymaxCtx(bs, 101, 500, 500, nil, now)
	deadCtx.Killed = true
	_ = bm.OnTakeDamage(deadCtx, 202, 500, false)

	now += 5000 // 10s elapsed of 30s passive CD (20s remaining), 10s elapsed of 6s E recharge -> full 3 charges caught up even across death
	bs.States[101].MP = 30
	respCtx := makeBaymaxCtx(bs, 101, 500, 500, nil, now)
	bm.OnSpawn(respCtx)
	respRes := bm.OnSpawnResult(respCtx)
	if respRes.MPGain < 100 || bm.eCharges != 3 || bm.eNextChargeMS != 0 {
		t.Fatalf("expected respawn full MP restore and caught-up eCharges=3 (eNextChargeMS=0), got MPGain=%d eCharges=%d next=%d", respRes.MPGain, bm.eCharges, bm.eNextChargeMS)
	}
	foundPassCD := false
	for _, bf := range respRes.Buffs {
		if bf.TemplateID == bmBuffPassCD && bf.DurationMS == 20000 {
			foundPassCD = true
		}
	}
	if !foundPassCD {
		t.Fatalf("expected remaining 20000ms 347103 cooldown buff re-applied on respawn, got %+v", respRes.Buffs)
	}

	// Partial E recharge continues via DeadTickBehavior while Baymax is dead
	_ = bm.OnUseSkill(makeBaymaxCtx(bs, 101, 500, 500, nil, now), 1, 0, 700, 500)
	_ = bm.OnUseSkill(makeBaymaxCtx(bs, 101, 500, 500, nil, now+1250), 1, 0, 700, 500)
	if bm.eCharges != 1 || !bm.HasDeadTickWork(now+1500) {
		t.Fatalf("expected 1 charge remaining and HasDeadTickWork=true while recharging, got %d work=%v", bm.eCharges, bm.HasDeadTickWork(now+1500))
	}
	killCtx := makeBaymaxCtx(bs, 101, 500, 500, nil, now+1500)
	killCtx.Killed = true
	_ = bm.OnTakeDamage(killCtx, 202, 5000, false)
	deadTickCtx := makeBaymaxCtx(bs, 101, 500, 500, nil, now+6000)
	deadTickCtx.AttackerDead = true
	dtRes := bm.OnTick(deadTickCtx, now+6000)
	if len(dtRes.Cooldowns) != 1 || dtRes.Cooldowns[0].Count != 2 || bm.eCharges != 2 {
		t.Fatalf("expected E charge recharge (1->2) via OnTick while dead at +6000ms, got cd=%+v eCharges=%d", dtRes.Cooldowns, bm.eCharges)
	}
}

func TestBaymaxPassiveLowestRatioAllyAndDamageReduction(t *testing.T) {
	now := int64(20000)
	bs, bm := newBaymaxTestState(now)
	bm.clock = func() int64 { return now }
	bm.OnSpawn(&ActorContext{ActorID: 101, TankID: bmTankID, Camp: 1})

	// Increase Baymax Attack by +80 via BonusATK -> 300 live PhysAttack -> heal = 1350
	bs.States[101].BonusATK = 80
	bs.SetHP(102, 200) // 20% of 1000 at 350px
	bs.SetHP(103, 560) // 28% of 2000 at 150px
	snaps := []ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, HP: 3075, MaxHP: 3075, Alive: true},
		{ID: 102, Camp: 1, X: 850, Y: 500, HP: 200, MaxHP: 1000, Alive: true},
		{ID: 103, Camp: 1, X: 650, Y: 500, HP: 560, MaxHP: 2000, Alive: true},
	}
	ctx := makeBaymaxCtx(bs, 101, 500, 500, snaps, now)
	res := bm.OnTick(ctx, now)
	if len(res.Heals) != 1 || res.Heals[0].TargetID != 102 || res.Heals[0].Amount != 1350 {
		t.Fatalf("expected lowest ratio ally 102 healed for 4.5*300=1350, got %+v", res.Heals)
	}
	// Clamped heal to MaxHP=1000
	newHP, _, ok := bs.HealFlatFrom(102, 101, res.Heals[0].Amount, now)
	if !ok || newHP != 1000 {
		t.Fatalf("expected 102 healed to 1000 MaxHP, got %d ok=%v", newHP, ok)
	}
	applyBMBuffs(bs, 101, res.Buffs, now)
	if !bs.HasBuffFromCaster(102, bmBuffPassDR, 101, now) || !bs.HasBuffFromCaster(101, bmBuffPassCD, 101, now) {
		t.Fatalf("expected 347104 DR on 102 and 347103 CD on 101")
	}

	// Verify 347104 reduces real AoE damage on 102 by 50% compared to unbuffed 103
	bs.SetHP(102, 1000)
	bs.SetHP(103, 2000)
	pos := map[uint32]*MemberPos{102: {X: 850, Y: 500}, 103: {X: 850, Y: 500}, 202: {X: 850, Y: 500}}
	// Remove armor difference so only 347104 differs: measure raw override on 102 vs unbuffed 102 after cleanse
	bs.ApplyAreaHit(202, 2, AreaHitEvent{
		Shape: "circle", TargetID: 102, StartX: 850, StartY: 500, Radius: 120, School: "physical", RawOverride: 400,
	}, pos, now)
	drLoss := 1000 - bs.States[102].HP
	bs.Cleanse(102, now+1)
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 102, TemplateID: bmBuffPassDR}, 101, now+1)
	bs.SetHP(102, 1000)
	bs.ApplyAreaHit(202, 2, AreaHitEvent{
		Shape: "circle", TargetID: 102, StartX: 850, StartY: 500, Radius: 120, School: "physical", RawOverride: 400,
	}, pos, now+2)
	plainLoss := 1000 - bs.States[102].HP
	if drLoss <= 0 || plainLoss <= drLoss || math.Abs(float64(drLoss)/float64(plainLoss)-0.5) > 0.05 {
		t.Fatalf("expected 347104 to halve damage (%d vs %d)", drLoss, plainLoss)
	}
}

func TestBaymaxSkillE_ChargesCDRRingPushRadialAnd25MPNoDouble(t *testing.T) {
	now := int64(30000)
	bs, bm := newBaymaxTestState(now)
	bm.clock = func() int64 { return now }
	bm.OnSpawn(&ActorContext{ActorID: 101, TankID: bmTankID, Camp: 1})

	// With 20% CDR, slot interval = 1000ms and recharge = 4800ms
	ctx := makeBaymaxCtx(bs, 101, 500, 500, nil, now)
	ctx.CDRPct = 0.20
	e1 := bm.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1.Cooldowns) != 1 || e1.Cooldowns[0].CooldownMS != 1000 || e1.Cooldowns[0].Count != 2 || e1.Cooldowns[0].NextChargeMS != uint64(now+4800) {
		t.Fatalf("expected CDR-scaled E cooldowns (1000ms / 4800ms), got %+v", e1.Cooldowns)
	}
	if len(e1.Fires) != 1 || e1.Fires[0].Template != bmSkillE || !e1.Fires[0].IgnoreActors || !e1.Fires[0].ThroughWalls || !e1.Fires[0].SkipDirectDamage || !e1.Fires[0].BlowOnEnd || e1.Fires[0].OnEnd == nil {
		t.Fatalf("expected E bomb to emit FireEvent 347201 with IgnoreActors+ThroughWalls+BlowOnEnd+OnEnd, got %+v", e1.Fires)
	}

	// Explode against two enemies on opposite sides of (700,500): (640,500) left & (760,500) right
	expl := e1.Fires[0].OnEnd(700, 500)
	if len(expl.Objects) != 1 || expl.Objects[0].Template != bmSkillE || len(expl.AreaHits) != 1 {
		t.Fatalf("expected FireEvent.OnEnd to spawn 347201 object + AoE, got %+v", expl)
	}
	bs.SetMemberMP(101, 50, 100, 0, 0)
	pos := map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 640, Y: 500},
		203: {X: 760, Y: 500},
	}
	hp202Pre, hp203Pre := bs.States[202].HP, bs.States[203].HP
	tickRes, hits := bs.ApplyAreaHit(101, 1, expl.AreaHits[0], pos, now+500)
	if len(hits) != 2 || bs.States[202].HP >= hp202Pre || bs.States[203].HP >= hp203Pre {
		t.Fatalf("expected E AoE to damage both enemies (%d->%d, %d->%d)", hp202Pre, bs.States[202].HP, hp203Pre, bs.States[203].HP)
	}
	var push202, push203 *MoveEvent
	for i := range tickRes.Moves {
		mv := &tickRes.Moves[i]
		if mv.TargetID == 202 {
			push202 = mv
		} else if mv.TargetID == 203 {
			push203 = mv
		}
	}
	if push202 == nil || push203 == nil || push202.DestX >= 640 || push203.DestX <= 760 {
		t.Fatalf("expected radial outward pushes from (700,500), got 202=%+v 203=%+v", push202, push203)
	}

	// OnAreaHit(2): MUST emit ONLY buff 347214 (MPGain=0), recovering 5 x 5 = +25 MP (NOT +50 MP)
	cbRes := expl.AreaHits[0].OnAreaHit(len(hits))
	if cbRes.MPGain != 0 || len(cbRes.Buffs) != 1 || cbRes.Buffs[0].TemplateID != bmBuffEMPRef {
		t.Fatalf("expected E hit to grant ONLY buff 347214 (+25 MP over 1s, MPGain=0), got %+v", cbRes)
	}
	applyBMBuffs(bs, 101, cbRes.Buffs, now+500)
	for step := int64(200); step <= 1000; step += 200 {
		bs.TickAt(now+500+step, pos)
	}
	if bs.States[101].MP != 75 {
		t.Fatalf("expected MP 50 + 25 (5 ticks of 347214) = 75, got %d", bs.States[101].MP)
	}

	// If caster died before E lands: damage still runs on FireEvent.OnEnd, but 347214 MP refund is skipped
	e2 := bm.OnUseSkill(ctx, 1, 0, 700, 500)
	deadCtx := makeBaymaxCtx(bs, 101, 500, 500, nil, now+1000)
	deadCtx.Killed = true
	_ = bm.OnTakeDamage(deadCtx, 202, 5000, false)
	explDead := e2.Fires[0].OnEnd(700, 500)
	if len(explDead.AreaHits) != 1 {
		t.Fatalf("expected post-death E bomb to still detonate AreaHit")
	}
	if cbDead := explDead.AreaHits[0].OnAreaHit(1); cbDead.HasEffects() {
		t.Fatalf("expected post-death E hit NOT to grant 347214 MP refund, got %+v", cbDead)
	}

	// Verify recharge occurs at now+4800
	rechgRes := bm.OnTick(ctx, now+4800)
	if len(rechgRes.Cooldowns) != 1 || rechgRes.Cooldowns[0].Count != 2 {
		t.Fatalf("expected +1 E charge (1->2) at 4800ms, got %+v", rechgRes.Cooldowns)
	}
}

func TestBaymaxSpace_GuardWindupCCMatrixHomingDashShieldsAnd20FormPulses(t *testing.T) {
	now := int64(40000)
	bs, bm := newBaymaxTestState(now)
	bm.clock = func() int64 { return now }
	bm.OnSpawn(&ActorContext{ActorID: 101, TankID: bmTankID, Camp: 1})

	snaps := []ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, HP: 3075, MaxHP: 3075, Alive: true},
		{ID: 102, Camp: 1, X: 800, Y: 500, HP: 1000, MaxHP: 1000, Alive: true},
		{ID: 202, Camp: 2, X: 650, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		{ID: 203, Camp: 2, X: 1050, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
	}
	ctx := makeBaymaxCtx(bs, 101, 500, 500, snaps, now)

	// Reject self, enemy, out-of-range ally
	if bad := bm.OnUseSkill(ctx, 2, 101, 500, 500); bad.HasEffects() {
		t.Fatal("expected Space on self rejected")
	}
	if bad := bm.OnUseSkill(ctx, 2, 202, 700, 500); bad.HasEffects() {
		t.Fatal("expected Space on enemy rejected")
	}

	// Windup CC matrix: Root (331204) & BasicBan (347326 / 4083) do NOT interrupt ready; Stun (216), Ban4 (329311), Stasis (354404), Push (0) DO interrupt & clear 347303
	for _, cc := range []struct {
		tpl       uint32
		interrupt bool
	}{
		{331204, false}, // Root 36: allowed during windup
		{4083, false},   // Ban ValB=1 (basic only): allowed
		{216, true},     // Stun 30: interrupts + clears guard
		{329311, true},  // Ban ValB=4 (Space slot): interrupts
		{354404, true},  // Stasis 56: interrupts
		{0, true},       // Push MoveType=1: interrupts
	} {
		sp := bm.OnUseSkill(ctx, 2, 102, 800, 500)
		applyBMBuffs(bs, 101, sp.Buffs, now)
		resCC := bm.OnControl(ctx, 202, cc.tpl)
		if (len(resCC.SkillStops) > 0) != cc.interrupt {
			t.Fatalf("windup OnControl tpl=%d expected interrupt=%v, got %+v", cc.tpl, cc.interrupt, resCC)
		}
		if cc.interrupt {
			applyBMBuffs(bs, 101, resCC.Buffs, now)
			if bs.HasBuffFromCaster(102, bmBuffGuard, 101, now) {
				t.Fatalf("expected 347303 guard removed when windup interrupted by tpl=%d", cc.tpl)
			}
		} else {
			_ = bm.interruptSpaceLocked(101, 500, 500, nil, nil, ArenaBounds{}, ctx.HasBuffFrom, ctx.BuffVersion)
		}
	}

	// Verify dash is interrupted by Root (331204) cleanly & ClearTankLeapLanding snaps stop position out of a wall, then run full dash -> arrival -> 20 pulses
	spDashTest := bm.OnUseSkill(ctx, 2, 102, 800, 500)
	applyBMBuffs(bs, 101, spDashTest.Buffs, now)
	now += 500
	step1 := spDashTest.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, MaxHP: 3075, Actors: snaps,
		IsTargetAlive: ctx.IsTargetAlive, TargetGen: ctx.TargetGen, CanCastSlot: ctx.CanCastSlot,
		HasBuffFrom: ctx.HasBuffFrom, BuffVersion: ctx.BuffVersion,
	})
	if len(step1.Moves) != 1 || step1.Moves[0].MoveType != 3 || len(step1.Delayed) != 1 {
		t.Fatalf("expected Space dash launch, got %+v", step1)
	}
	wallCtx := makeBaymaxCtx(bs, 101, 650, 500, snaps, now)
	wallCtx.DashWalls = []WallRect{{Left: 620, Right: 680, Top: 450, Bottom: 550}}
	wallCtx.Bounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	rootDash := bm.OnControl(wallCtx, 202, 331204)
	if len(rootDash.SkillStops) != 1 || len(rootDash.Moves) != 1 || rootDash.Moves[0].MoveType != 5 || rootDash.Moves[0].DestX >= 620 {
		t.Fatalf("expected Root 36 during active Space dash to interrupt & snap stop position <620 outside wall, got %+v", rootDash)
	}

	// Full live flight hitting 202 along the way & landing on moved ally 102 at (1000, 500) -> 50% Baymax MaxHP shield (1538) + 20 pulses
	now += 100
	spFull := bm.OnUseSkill(ctx, 2, 102, 800, 500)
	applyBMBuffs(bs, 101, spFull.Buffs, now)
	now += 500
	dashRes := spFull.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, MaxHP: 3075, Actors: snaps,
		IsTargetAlive: ctx.IsTargetAlive, TargetGen: ctx.TargetGen, CanCastSlot: ctx.CanCastSlot,
		HasBuffFrom: ctx.HasBuffFrom, BuffVersion: ctx.BuffVersion,
	})
	// Simulate ally 102 moved to (1000,500), Baymax flew through (650,500) -> swept contact hits 202 once (2.66x real HP loss)
	movedSnaps := []ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 800, Y: 500, HP: 3075, MaxHP: 3075, Alive: true},
		{ID: 102, Camp: 1, X: 1000, Y: 500, HP: 1000, MaxHP: 1000, Alive: true},
		{ID: 202, Camp: 2, X: 650, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		{ID: 203, Camp: 2, X: 1050, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
	}
	now += 20
	midStep := dashRes.Delayed[0].RunEx(&DelayedContext{
		PosX: 800, PosY: 500, MaxHP: 3075, Actors: movedSnaps,
		IsTargetAlive: ctx.IsTargetAlive, TargetGen: ctx.TargetGen, CanCastSlot: ctx.CanCastSlot,
		HasBuffFrom: ctx.HasBuffFrom, BuffVersion: ctx.BuffVersion,
	})
	if len(midStep.AreaHits) != 1 || midStep.AreaHits[0].TargetID != 202 || midStep.AreaHits[0].RawOverride != 220*2.66 || len(midStep.Moves) != 1 || midStep.Moves[0].DestX != 1000 {
		t.Fatalf("expected swept 2.66x hit on 202 + steered MoveEvent to 1000, got %+v", midStep)
	}
	hp202Before := bs.States[202].HP
	bs.ApplyAreaHit(101, 1, midStep.AreaHits[0], map[uint32]*MemberPos{101: {X: 800, Y: 500}, 202: {X: 650, Y: 500}}, now)
	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected 2.66x swept collision to reduce 202 HP (%d -> %d)", hp202Before, bs.States[202].HP)
	}

	// Arrival step at (1000, 500): must NOT re-hit 202, emits 50% Baymax MaxHP shields (1538) + radial 240px arrival push on 203
	now += 350
	arrRes := midStep.Delayed[0].RunEx(&DelayedContext{
		PosX: 1000, PosY: 500, MaxHP: 3075, Actors: movedSnaps,
		IsTargetAlive: ctx.IsTargetAlive, TargetGen: ctx.TargetGen, CanCastSlot: ctx.CanCastSlot,
		HasBuffFrom: ctx.HasBuffFrom, BuffVersion: ctx.BuffVersion,
	})
	if len(arrRes.Shields) != 2 || arrRes.Shields[0].Amount != 1538 || arrRes.Shields[1].TargetID != 102 || arrRes.Shields[1].Amount != 1538 || arrRes.Shields[1].DurationMS != 5000 {
		t.Fatalf("expected 50%% Baymax MaxHP (1538) 5s shields for both 101 & 102, got %+v", arrRes.Shields)
	}
	if len(arrRes.AreaHits) != 1 || !arrRes.AreaHits[0].PushRadial || arrRes.AreaHits[0].PushDist != 240 {
		t.Fatalf("expected radial 240px arrival push AreaHit, got %+v", arrRes.AreaHits)
	}
	if sh102, ok := bs.AddNamedShieldEx(102, 101, bmBuffAllyShd, 1538, 0, 5000, 0, 0, now); !ok || sh102 != 1538 {
		t.Fatalf("expected ally 102 ShieldBucket to hold 1538 (50%% Baymax MaxHP), got %d ok=%v", sh102, ok)
	}

	// Count all 20 pulses from +500ms to +10000ms (each 0.5x + radial 72px push)
	pulses := 0
	for p := int64(500); p <= 10500; p += 500 {
		tRes := bm.OnTick(makeBaymaxCtx(bs, 101, 1000, 500, movedSnaps, now+p), now+p)
		if len(tRes.AreaHits) > 0 {
			for _, ah := range tRes.AreaHits {
				if ah.Template == bmSkillForm && ah.PushDist == 72 && ah.PushRadial && ah.RawOverride == 220*0.5 {
					pulses++
				}
			}
		}
	}
	if pulses != 20 {
		t.Fatalf("expected exact 20 Super Warrior pulses (500..10000ms), got %d", pulses)
	}
}

func TestBaymaxSkillR_DualHealTetherDistanceMPZeroAndTargetDeath(t *testing.T) {
	now := int64(60000)
	bs, bm := newBaymaxTestState(now)
	bm.clock = func() int64 { return now }
	bm.OnSpawn(&ActorContext{ActorID: 101, TankID: bmTankID, Camp: 1})

	bs.SetHP(101, 2000)
	bs.SetHP(102, 500)
	bs.SetMemberMP(101, 10, 100, 0, 0)
	snaps := []ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, HP: 2000, MaxHP: 3075, Alive: true},
		{ID: 102, Camp: 1, X: 700, Y: 500, HP: 500, MaxHP: 1000, Alive: true},
	}
	if lowMP := bm.OnUseSkill(makeBaymaxCtx(bs, 101, 500, 500, snaps, now), 10, 102, 700, 500); lowMP.HasEffects() {
		t.Fatalf("expected R cast with <20 MP rejected, got %+v", lowMP)
	}

	bs.SetMemberMP(101, 50, 100, 0, 0)
	rCast := bm.OnUseSkill(makeBaymaxCtx(bs, 101, 500, 500, snaps, now), 10, 102, 700, 500)
	if len(rCast.SlotSwaps) != 1 || rCast.SlotSwaps[0].SkillID != bmSkillRBreak || !rCast.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("expected R cast to swap to 347421, got %+v", rCast.SlotSwaps)
	}
	applyBMBuffs(bs, 101, rCast.Buffs, now)
	bs.ConsumeMP(101, 20) // Simulate dispatch deducting skill 347401 MPCost=20 -> MP=30

	// At t=1000ms: consumes 10 MP (30->20) and heals BOTH Baymax & ally 102 by 220 HP
	now += 1000
	t1 := bm.OnTick(makeBaymaxCtx(bs, 101, 500, 500, snaps, now), now)
	if t1.MPGain != -10 || len(t1.Heals) != 2 || t1.Heals[0].TargetID != 101 || t1.Heals[1].TargetID != 102 || t1.Heals[1].Amount != 220 {
		t.Fatalf("expected R tick to drain 10 MP and heal both 101 and 102 by 220, got %+v", t1)
	}
	bs.ConsumeMP(101, 10)
	bs.HealFlatFrom(101, 101, t1.Heals[0].Amount, now)
	bs.HealFlatFrom(102, 101, t1.Heals[1].Amount, now)
	if bs.States[101].HP != 2220 || bs.States[102].HP != 720 || bs.States[101].MP != 20 {
		t.Fatalf("expected dual heal HP 2220 & 720, MP=20, got 101=%d 102=%d MP=%d", bs.States[101].HP, bs.States[102].HP, bs.States[101].MP)
	}

	// Stepping > 360px breaks tether cleanly
	farSnaps := []ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, HP: 2220, MaxHP: 3075, Alive: true},
		{ID: 102, Camp: 1, X: 900, Y: 500, HP: 720, MaxHP: 1000, Alive: true},
	}
	now += 50
	brkDist := bm.OnTick(makeBaymaxCtx(bs, 101, 500, 500, farSnaps, now), now)
	if len(brkDist.SlotSwaps) != 1 || brkDist.SlotSwaps[0].SkillID != bmSkillR || len(brkDist.Buffs) != 2 {
		t.Fatalf("expected >360px to break R tether cleanly, got %+v", brkDist)
	}
	applyBMBuffs(bs, 101, brkDist.Buffs, now)

	// Re-link and verify OnTargetDeath clears link cleanly
	rCast2 := bm.OnUseSkill(makeBaymaxCtx(bs, 101, 500, 500, snaps, now), 10, 102, 700, 500)
	applyBMBuffs(bs, 101, rCast2.Buffs, now)
	tdRes := bm.OnTargetDeath(makeBaymaxCtx(bs, 101, 500, 500, snaps, now), 102)
	if !tdRes.BypassCooldown || !tdRes.BypassMPCost || len(tdRes.SlotSwaps) != 1 || tdRes.SlotSwaps[0].SkillID != bmSkillR {
		t.Fatalf("expected ally death to break R tether cleanly, got %+v", tdRes)
	}
}
