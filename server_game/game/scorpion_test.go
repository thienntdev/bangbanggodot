package game

import (
	"math"
	"testing"
	"time"
)

func newScorpionTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 116,
		TankID:  10000069,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(10000069),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestScorpionRegistrationBasicEAndStructurePenalty(t *testing.T) {
	b := NewTankBehavior(10000069)
	if _, ok := b.(*ScorpionBehavior); !ok {
		t.Fatalf("expected *ScorpionBehavior, got %T", b)
	}
	ctx := newScorpionTestCtx()
	b.OnSpawn(ctx)

	sp := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if len(sp.Buffs) != len(scPassiveBuffs) || len(sp.Cooldowns) != 1 || sp.Cooldowns[0].Count != 2 {
		t.Fatalf("unexpected spawn result: %+v", sp)
	}

	// Normal basic: 343100, range 510, speed 600, HitRadius 36
	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != scBasicSting || basic.Fires[0].Speed != 600 || basic.Fires[0].HitRadius != 36 || basic.Fires[0].Piercing || basic.Fires[0].ThroughWalls || basic.Fires[0].StructureDmgMult != 0 {
		t.Fatalf("unexpected basic sting fire: %+v", basic.Fires)
	}

	// E (343201): 3 buffs (343201..343203), slot 0 swap to 343211 (PreserveCooldown)
	eRes := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.Buffs) != 3 || len(eRes.SlotSwaps) != 1 || eRes.SlotSwaps[0].SkillID != scBasicPierce || !eRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected E result: %+v", eRes)
	}

	// Enhanced basic: 343211, speed 741, range 630, HitRadius 60, Piercing, ThroughWalls, -75% vs structures
	eb := b.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(eb.Fires) != 1 || eb.Fires[0].Template != scBasicPierce || eb.Fires[0].Speed != 741 || eb.Fires[0].HitRadius != 60 || !eb.Fires[0].Piercing || !eb.Fires[0].ThroughWalls || eb.Fires[0].StructureDmgMult != 0.25 {
		t.Fatalf("unexpected piercing E basic fire: %+v", eb.Fires)
	}

	// E expiration after 3s swaps slot 0 back to 343100
	expTick := b.OnTick(ctx, time.Now().UnixMilli()+3100)
	if len(expTick.SlotSwaps) != 1 || expTick.SlotSwaps[0].SkillID != scBasicSting || !expTick.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected E expiry slot swap back to 343100, got %+v", expTick.SlotSwaps)
	}

	// Non-tank target does not receive poison mark
	ntCtx := *ctx
	ntCtx.NonTankTarget = true
	if ntRes := b.OnBulletHit(&ntCtx, scBasicSting, 9001); ntRes.HasEffects() {
		t.Fatalf("expected NonTankTarget to reject poison mark, got %+v", ntRes)
	}
}

func TestScorpionPoisonDoTReductionsWoundAndRealDamage(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(101, 2650, 1, 10000069, 500, 500) // Scorpion: EnergyAtk=256, EnergyPen=29, EnergyDef=140
	bs.AddMember(102, 3000, 1, 10000019, 450, 500) // Scorpion ally
	bs.AddMember(201, 5000, 2, 10000019, 700, 500) // Enemy: Attack=..., EnergyDef from tank_stats
	bs.States[101].HP = 1500
	now := int64(10000)

	// 1. Apply 1 stack of poison (343111) at t=10000 -> NextTickAt=11000, ExpiresAt=15000
	applied, dur, _ := bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: 343111, InstID: 343111, Stacks: 1, DurationMS: 5000}, 101, now)
	if !applied || dur != 5000 {
		t.Fatalf("expected poison 343111 applied for 5000ms, got applied=%v dur=%d", applied, dur)
	}

	// Verify -20% outgoing damage against Scorpion (101), full damage against ally (102)
	bEnemy := &BulletFlight{
		ID: 1, OwnerID: 201, Camp: 2, Template: 301100,
		Power: 200, School: "physical", DamageMult: 1.0,
	}
	dmgVsSc, _ := bs.calculateDamageEx(bEnemy, 101, now+100)
	// Same armor comparison: set 102 EnergyAtk/Armor equal to 101 to compare pure reduction
	bs.States[102].TankID = 10000069
	dmgVsAlly, _ := bs.calculateDamageEx(bEnemy, 102, now+100)
	if dmgVsSc >= dmgVsAlly || math.Abs(float64(dmgVsSc)-float64(dmgVsAlly)*0.80) > 2 {
		t.Fatalf("expected poisoned enemy to deal 20%% less damage to Scorpion owner (%d vs %d)", dmgVsSc, dmgVsAlly)
	}

	// Verify -30% wound heal reduction on poisoned target 201 (shared non-stacking pool)
	bs.States[201].HP = 4000
	bs.ApplyHealLocked(201, 1000, 201, now+100, &TickResult{})
	if bs.States[201].HP != 4700 {
		t.Fatalf("expected 1000 heal reduced by 30%% wound to +700 (4700 HP), got %d", bs.States[201].HP)
	}

	// 2. Refresh poison to stack 2 at t=10400 -> keeps clock at t=11000 while extending expiry to t=15400
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: 343112, InstID: 343112, Stacks: 1, DurationMS: 5000}, 101, now+400)
	if _, stillHas1 := bs.States[201].ActiveBuffs[343111]; stillHas1 {
		t.Fatalf("expected old stack 343111 removed when upgrading to 343112")
	}
	b2 := bs.States[201].ActiveBuffs[343112]
	if b2.NextTickAt != 11000 || b2.ExpiresAt != 15400 {
		t.Fatalf("expected clock preserved at NextTickAt=11000 and ExpiresAt=15400, got %d / %d", b2.NextTickAt, b2.ExpiresAt)
	}

	// Tick at 11000 -> stack 2 (0.13 * EnergyAtk) energy DoT + 50% lifesteal to Scorpion
	hpBefore := bs.States[201].HP
	scBefore := bs.States[101].HP
	pos := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 102: {X: 450, Y: 500}, 201: {X: 700, Y: 500}}
	tr1 := bs.TickAt(11000, pos)
	loss := hpBefore - bs.States[201].HP
	healed := bs.States[101].HP - scBefore
	if loss <= 0 {
		t.Fatalf("expected poison DoT tick at 11000 to deal real HP damage, got loss=%d, tr=%+v", loss, tr1)
	}
	if wantHeal := LifestealAmount(loss, 0.50); healed != wantHeal {
		t.Fatalf("expected 50%% DoT lifesteal=%d, got %d (loss=%d)", wantHeal, healed, loss)
	}

	// Tick at 15400 (expiry tick): final tick runs BEFORE buff removal
	hpBeforeExp := bs.States[201].HP
	trExp := bs.TickAt(15400, pos)
	if bs.States[201].HP >= hpBeforeExp {
		t.Fatalf("expected final poison tick at expiry t=15400, HP stayed %d -> %d (tr=%+v)", hpBeforeExp, bs.States[201].HP, trExp)
	}
	if _, exists := bs.States[201].ActiveBuffs[343112]; exists {
		t.Fatalf("expected poison buff 343112 removed after t=15400")
	}

	// Dead / respawned Scorpion gets NO DoT lifesteal from prior life's poison
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: 343115, InstID: 343115, Stacks: 1, DurationMS: 5000}, 101, 20000)
	bs.States[101].Generation++ // simulates death + respawn
	scHPBefore := bs.States[101].HP
	bs.States[101].HP = 1000
	bs.TickAt(21000, pos)
	if bs.States[101].HP != 1000 {
		t.Fatalf("expected prior-generation poison to grant 0 lifesteal after Scorpion respawn, got HP=%d (was %d)", bs.States[101].HP, scHPBefore)
	}
}

func TestScorpionSpaceMultiTargetDetonationAndCharges(t *testing.T) {
	sc := NewTankBehavior(10000069).(*ScorpionBehavior)
	bs := NewBattleState(180000)
	bs.AddMember(116, 2650, 1, 10000069, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 700, 500) // within 600px, 3 stacks -> 1.0x burst
	bs.AddMember(202, 5000, 2, 10000019, 950, 500) // within 600px, 10 stacks -> 2.5x + stun/root
	bs.AddMember(203, 5000, 2, 10000019, 990, 500) // within 600px of caster AND 40px of 202 -> 0 stacks, takes 202's 2.5x splash, NO stun

	ctx := newScorpionTestCtx()
	ctx.Actors = []ActorPosSnapshot{
		{ID: 116, Camp: 1, Alive: true, X: 500, Y: 500},
		{ID: 201, Camp: 2, Alive: true, X: 700, Y: 500},
		{ID: 202, Camp: 2, Alive: true, X: 950, Y: 500},
		{ID: 203, Camp: 2, Alive: true, X: 990, Y: 500},
	}
	now := time.Now().UnixMilli()
	sc.OnSpawn(ctx)

	for i := 1; i <= 3; i++ {
		hr := sc.OnBulletHit(ctx, scBasicSting, 201)
		bs.ApplyBuff(hr.Buffs[0], 116, now)
	}
	for i := 1; i <= 10; i++ {
		hr := sc.OnBulletHit(ctx, scBasicSting, 202)
		bs.ApplyBuff(hr.Buffs[0], 116, now)
	}

	sp := sc.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Cooldowns) != 1 || !sp.Cooldowns[0].ExactCooldown || sp.Cooldowns[0].CooldownMS != 5000 || sp.Cooldowns[0].Count != 1 {
		t.Fatalf("unexpected Space charge/cooldown: %+v", sp.Cooldowns)
	}
	// Primary 2.37x + 2 explosions (201: 1.0x at 700,500; 202: 2.5x at 950,500)
	if len(sp.AreaHits) != 3 {
		t.Fatalf("expected 3 AreaHits (600px + 2x120px explosions), got %d", len(sp.AreaHits))
	}
	if sp.AreaHits[1].DamageMult != 1.0 || sp.AreaHits[1].StartX != 700 || !sp.AreaHits[1].ExactCenter {
		t.Fatalf("unexpected 3-stack explosion for 201: %+v", sp.AreaHits[1])
	}
	if sp.AreaHits[2].DamageMult != 2.5 || sp.AreaHits[2].StartX != 950 || !sp.AreaHits[2].ExactCenter {
		t.Fatalf("unexpected 10-stack explosion for 202: %+v", sp.AreaHits[2])
	}
	// Verify only 202 gets 343321/343322 stun+root (203 does NOT!)
	var stun202, stun203 bool
	for _, b := range sp.Buffs {
		if !b.Remove && b.TargetID == 202 && (b.TemplateID == scBuffSpPara1 || b.TemplateID == scBuffSpPara2) {
			stun202 = true
		}
		if !b.Remove && b.TargetID == 203 && (b.TemplateID == scBuffSpPara1 || b.TemplateID == scBuffSpPara2) {
			stun203 = true
		}
	}
	if !stun202 || stun203 {
		t.Fatalf("expected paralysis buffs ONLY on 10-stack victim 202 (stun202=%v stun203=%v)", stun202, stun203)
	}

	// Execute Space AreaHits in BattleState and verify real HP damage
	positions := map[uint32]*MemberPos{116: {X: 500, Y: 500}, 201: {X: 700, Y: 500}, 202: {X: 950, Y: 500}, 203: {X: 990, Y: 500}}
	for _, ah := range sp.AreaHits {
		bs.ApplyAreaHit(116, 1, ah, positions, now)
	}
	// 203 took 2.37x + 2.5x splash, so should take much more damage than 201 (2.37x + 1.0x)
	loss201 := 5000 - bs.States[201].HP
	loss202 := 5000 - bs.States[202].HP
	loss203 := 5000 - bs.States[203].HP
	if loss201 <= 0 || loss202 != loss203 || loss202 <= loss201 {
		t.Fatalf("expected 202 & nearby 203 to both suffer 2.37x+2.5x (%d, %d) > 201's 2.37x+1.0x (%d)", loss202, loss203, loss201)
	}

	// Space second cast consumes last charge; separate CDR recharge test checks 20% CDR -> +12000ms
	sp2 := sc.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp2.Cooldowns) != 1 || sp2.Cooldowns[0].Count != 0 {
		t.Fatalf("expected Space charge count 0 after 2nd cast, got %+v", sp2.Cooldowns)
	}
	if blocked := sc.OnUseSkill(ctx, 2, 0, 500, 500); blocked.HasEffects() {
		t.Fatalf("expected 0-charge Space cast to be rejected, got %+v", blocked)
	}
	recharged := sc.OnTick(ctx, now+15000)
	if len(recharged.Cooldowns) != 1 || recharged.Cooldowns[0].Count != 1 {
		t.Fatalf("expected charge recharge CooldownEvent Count=1 at +15000ms, got %+v", recharged.Cooldowns)
	}

	// Verify 20% CDR scales Space charge recharge cleanly: 15000 * 0.80 = 12000ms
	scCDR := NewTankBehavior(10000069).(*ScorpionBehavior)
	ctxCDR := newScorpionTestCtx()
	ctxCDR.CDRPct = 0.20
	scCDR.OnSpawn(ctxCDR)
	t0 := time.Now().UnixMilli()
	_ = scCDR.OnUseSkill(ctxCDR, 2, 0, 500, 500)
	if early := scCDR.OnTick(ctxCDR, t0+11999); len(early.Cooldowns) != 0 {
		t.Fatalf("expected no recharge before +12000ms with 20%% CDR, got %+v", early.Cooldowns)
	}
	if ok12 := scCDR.OnTick(ctxCDR, t0+12100); len(ok12.Cooldowns) != 1 || ok12.Cooldowns[0].Count != 2 {
		t.Fatalf("expected 20%% CDR Space charge recharge at +12100ms, got %+v", ok12.Cooldowns)
	}
}

func TestScorpionRLiveSprayWavesAndCCInterrupt(t *testing.T) {
	sc := NewTankBehavior(10000069).(*ScorpionBehavior)
	ctx := newScorpionTestCtx()
	sc.OnSpawn(ctx)

	// Guard: start == dest rejected
	if noAim := sc.OnUseSkill(ctx, 10, 0, ctx.PosX, ctx.PosY); noAim.HasEffects() {
		t.Fatalf("expected R with start==dest to return empty, got %+v", noAim)
	}

	// Wave 1 at (500,500) aiming East (900,500): ExactCenter=true so 500px misses while 480px hits
	rRes := sc.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Skills) != 1 || rRes.Skills[0].Template != scSkillR || len(rRes.AreaHits) != 1 || !rRes.AreaHits[0].ExactCenter || len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R wave 1 (ExactCenter required): %+v", rRes)
	}
	bsCone := NewBattleState(180000)
	bsCone.AddMember(116, 2650, 1, 10000069, 500, 500)
	bsCone.AddMember(201, 5000, 2, 10000019, 980, 500)  // exact 480px -> hit
	bsCone.AddMember(202, 5000, 2, 10000019, 1000, 500) // 500px (>480px) -> miss when ExactCenter=true
	_, hitCone := bsCone.ApplyAreaHit(116, 1, rRes.AreaHits[0], map[uint32]*MemberPos{
		116: {X: 500, Y: 500}, 201: {X: 980, Y: 500}, 202: {X: 1000, Y: 500},
	}, time.Now().UnixMilli())
	if len(hitCone) != 1 || hitCone[0] != 201 || bsCone.States[202].HP != 5000 {
		t.Fatalf("expected ExactCenter 480px cone to hit 201 and miss 500px 202, got hits=%v hp202=%d", hitCone, bsCone.States[202].HP)
	}

	// OnAreaHitTargets on Wave 1 poisons ALL hit targets
	w1BuffRes := rRes.AreaHits[0].OnAreaHitTargets([]uint32{201, 202})
	if len(w1BuffRes.Buffs) != 2 || w1BuffRes.Buffs[0].TemplateID != 343111 || w1BuffRes.Buffs[1].TemplateID != 343111 {
		t.Fatalf("expected Wave 1 to poison both targets 201 & 202, got %+v", w1BuffRes.Buffs)
	}

	// Wave 2..5 track live moved position (800, 500) -> DestX = 1280
	cur := rRes
	for w := 2; w <= 5; w++ {
		live := &DelayedContext{PosX: 800, PosY: 500}
		cur = cur.Delayed[0].RunEx(live)
		if len(cur.Skills) != 1 || cur.Skills[0].StartX != 800 || cur.Skills[0].DestX != 1280 {
			t.Fatalf("wave %d expected live origin (800,500)->(1280,500), got %+v", w, cur.Skills)
		}
		if len(cur.AreaHits) != 1 || cur.AreaHits[0].StartX != 800 || cur.AreaHits[0].DestX != 1280 {
			t.Fatalf("wave %d expected live cone AreaHit, got %+v", w, cur.AreaHits)
		}
		wHit := cur.AreaHits[0].OnAreaHitTargets([]uint32{201})
		if len(wHit.Buffs) < 1 || wHit.Buffs[0].TemplateID != scBuffPoisonBase+uint32(w) {
			t.Fatalf("wave %d expected poison stack %d, got %+v", w, w, wHit.Buffs)
		}
		if w < 5 && len(cur.Delayed) != 1 {
			t.Fatalf("wave %d expected next DelayedAction", w)
		}
		if w == 5 && len(cur.Delayed) != 0 {
			t.Fatalf("wave 5 must not schedule wave 6")
		}
	}

	// Basic disarm / silence (Controlled=true, Stunned=false) does NOT cancel R spray, while Stunned or SelfExiled DOES
	r2 := sc.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(r2.Delayed) != 1 {
		t.Fatalf("expected delayed wave 2 before CC")
	}
	w2Disarm := r2.Delayed[0].RunEx(&DelayedContext{PosX: 800, PosY: 500, Controlled: true, Stunned: false, SelfExiled: false})
	if len(w2Disarm.AreaHits) != 1 {
		t.Fatalf("expected non-stun disarm/silence NOT to cancel R spray wave 2, got %+v", w2Disarm)
	}
	if stopped := w2Disarm.Delayed[0].RunEx(&DelayedContext{PosX: 800, PosY: 500, Controlled: true, Stunned: true}); stopped.HasEffects() {
		t.Fatalf("expected Stunned CC to interrupt R spray waves, got %+v", stopped)
	}
	r3 := sc.OnUseSkill(ctx, 10, 0, 900, 500)
	if exiled := r3.Delayed[0].RunEx(&DelayedContext{PosX: 800, PosY: 500, SelfExiled: true}); exiled.HasEffects() {
		t.Fatalf("expected SelfExiled stasis to interrupt R spray waves, got %+v", exiled)
	}
}
