package game

import (
	"math"
	"testing"
)

func newOptimusTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 112,
		TankID:  10000062,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         3264,
			MP:         200,
			MoveSpeed:  155,
			FireRateMS: 950,
			Combat: CombatStats{
				Attack:    211,
				Armor:     206,
				Pierce:    28,
				EnergyAtk: 107,
				EnergyDef: 206,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestOptimusRegistrationAndSkills(t *testing.T) {
	now := int64(10000)
	b := NewTankBehavior(10000062)
	ob, ok := b.(*OptimusBehavior)
	if !ok {
		t.Fatalf("expected *OptimusBehavior, got %T", b)
	}
	ob.nowFn = func() int64 { return now }

	ctx := newOptimusTestCtx()
	b.OnSpawn(ctx)

	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != 7 {
		t.Fatalf("expected 7 passive buffs on spawn, got %+v", tick.Buffs)
	}

	// Self-cast slot 0 and 1 (dest == pos) must be rejected.
	if res := b.OnUseSkill(ctx, 0, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected self-cast slot 0 to be rejected, got %+v", res)
	}
	if res := b.OnUseSkill(ctx, 1, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected self-cast slot 1 to be rejected, got %+v", res)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 1200, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != opBasicRocket {
		t.Fatalf("unexpected basic rocket fire: %+v", basic.Fires)
	}
	if basic.Fires[0].DestX != 836 || basic.Fires[0].DestY != 500 || basic.Fires[0].Speed != 560 || basic.Fires[0].LifeMS != 600 || !basic.Fires[0].EmitNPCBulletHit {
		t.Fatalf("unexpected aimed basic rocket params (range 336, speed 560, life 600, EmitNPCBulletHit): %+v", basic.Fires[0])
	}

	// Space requires >= 100 rage
	if spBlocked := b.OnUseSkill(ctx, 2, 0, 500, 500); len(spBlocked.AreaHits) != 0 {
		t.Fatalf("expected Space blocked at 0 rage")
	}

	// Build rage via 22 hits -> 110 MP (stays >= 100 even after 1 decay tick of -5 every 600ms)
	ctx.TargetPreHP = 4000
	for i := 0; i < 22; i++ {
		_ = b.OnBulletHit(ctx, opBasicRocket, 212)
	}
	if ob.mp != 110 {
		t.Fatalf("expected 110 MP after 22 hits, got %d", ob.mp)
	}

	// R range > 480 or out-of-bounds rejected; R <= 480 spawns 8190411 -> lands at +500ms -> stays 3000ms (garage.json)
	if rFar := b.OnUseSkill(ctx, 10, 0, 990, 500); rFar.HasEffects() {
		t.Fatalf("expected R > 480px rejected, got %+v", rFar)
	}
	if rOOB := b.OnUseSkill(ctx, 10, 0, 2100, 500); rOOB.HasEffects() {
		t.Fatalf("expected R out-of-bounds rejected, got %+v", rOOB)
	}
	rRes := b.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Objects) != 1 || rRes.Objects[0].Template != opObjSwordPre || rRes.Objects[0].LifeMS != 500 {
		t.Fatalf("unexpected R sword pre-object: %+v", rRes.Objects)
	}
	rRes.Objects[0].OnSpawned(777)

	now += 500
	rLand := b.OnTick(ctx, now)
	if len(rLand.AreaHits) != 1 || rLand.AreaHits[0].DamageMult != 1.88 || !rLand.AreaHits[0].ExactCenter {
		t.Fatalf("expected 1.88x sword land ExactCenter AOE at +500ms, got %+v", rLand.AreaHits)
	}
	if len(rLand.Objects) != 2 || !rLand.Objects[0].Remove || rLand.Objects[0].ObjectID != 777 || rLand.Objects[1].Template != opObjSword || rLand.Objects[1].LifeMS != 3000 || !rLand.Objects[1].AllowWhenOwnerDead {
		t.Fatalf("expected R land to swap 8190411->8190412 with 3000ms life & AllowWhenOwnerDead, got %+v", rLand.Objects)
	}

	// E dashes to active sword: 1000ms unstoppable (garage.json) + MoveEvent 960 + 20ms swept 1.96x dash
	eRes := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Moves) != 1 || len(eRes.AreaHits) != 1 || eRes.Moves[0].DestX != 700 || eRes.Moves[0].Speed != 960 || eRes.Moves[0].MoveType != 3 {
		t.Fatalf("expected E 1.46x strip + MoveEvent to sword (700,500), got %+v", eRes)
	}
	if len(eRes.Buffs) < 2 || eRes.Buffs[0].TemplateID != opBuffESelf || eRes.Buffs[0].DurationMS != 1000 {
		t.Fatalf("expected 1000ms Unstoppable 8190215 on sword hit (garage.json), got %+v", eRes.Buffs)
	}

	// Sweep along dash in OnTick hits enemy tank + monster, excludes structure
	ctx.PosX, ctx.PosY = 600, 500
	ctx.Actors = []ActorPosSnapshot{
		{ID: 212, Camp: 2, X: 580, Y: 500, Alive: true, HP: 3000, MaxHP: 3000},
	}
	ctx.NPCs = []ActorPosSnapshot{
		{ID: 9001, Camp: 0, X: 560, Y: 520, Alive: true, IsCombatTarget: true, IsStructure: false, HP: 1000},
		{ID: 9002, Camp: 2, X: 590, Y: 500, Alive: true, IsCombatTarget: true, IsStructure: true, HP: 2000},
	}
	now += 100
	dashTick := b.OnTick(ctx, now)
	if len(dashTick.AreaHits) != 2 || dashTick.AreaHits[0].TargetID != 212 || dashTick.AreaHits[0].DamageMult != 1.96 || dashTick.AreaHits[1].TargetID != 9001 {
		t.Fatalf("expected dash sweep to hit enemy 212 & monster 9001 (not structure 9002), got %+v", dashTick.AreaHits)
	}

	// Space melee form -> EdgeFalloff 0.5, swaps Slot 0 -> 819012, 8000ms expiry -> CDR-scaled CD & revert
	ctx.CDRPct = 0.20
	sp := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SkillID != opMeleeSwing1 {
		t.Fatalf("expected melee form slot swap, got %+v", sp)
	}
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].DamageMult != 3.37 || sp.AreaHits[0].EdgeFalloff != 0.5 {
		t.Fatalf("expected Space 3.37x EdgeFalloff=0.5 AoE, got %+v", sp.AreaHits)
	}
	melee := b.OnUseSkill(ctx, 0, 0, 700, 500)
	if len(melee.AreaHits) != 1 || melee.AreaHits[0].Shape != "cone" || melee.AreaHits[0].Radius != 216 || melee.AreaHits[0].AngleDeg != 180 || melee.AreaHits[0].School != "true" {
		t.Fatalf("expected 216px 180deg true melee cone in form, got %+v", melee.AreaHits)
	}
	now += 8100
	endTick := b.OnTick(ctx, now)
	if len(endTick.Cooldowns) != 1 || endTick.Cooldowns[0].CooldownMS != 20000 || !endTick.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected 20%% CDR-scaled 20000ms Space cooldown on form expiry, got %+v", endTick.Cooldowns)
	}
}

func TestOptimusGarageOverridesPassiveLockGenAndDashAbort(t *testing.T) {
	now := int64(20000)
	b := NewTankBehavior(10000062)
	ob := b.(*OptimusBehavior)
	ob.nowFn = func() int64 { return now }

	// 1. BuffTemplate 8190214 overridden to -50% slow per SkillTemplate 819021 & garage.json.
	if tpl, ok := GetBuffTemplate(opBuffESlow); !ok || math.Abs(tpl.EffectValA+0.5) > 1e-6 {
		t.Fatalf("expected 8190214 slow EffectValA=-0.5 per garage.json, got ok=%v tpl=%+v", ok, tpl)
	}

	ctx := newOptimusTestCtx()
	var gen212 uint32 = 1
	ctx.TargetGen = func(tid uint32) uint32 {
		if tid == 212 {
			return gen212
		}
		return 0
	}
	b.OnSpawn(ctx)
	_ = ob.OnSpawnResult(ctx)

	// 2. E missing sword grants 500ms Unstoppable 8190215 (garage.json).
	eMiss := b.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eMiss.Buffs) != 1 || eMiss.Buffs[0].TemplateID != opBuffESelf || eMiss.Buffs[0].DurationMS != 500 {
		t.Fatalf("expected 500ms Unstoppable 8190215 when E misses sword, got %+v", eMiss.Buffs)
	}

	// 3. Passive 8190113 locks per (targetID, targetGen): blocked within 6s for gen=1, unlocked immediately if gen->2, skips crate NonTankTarget=true && NonTankMonster=false.
	ctx.TargetPreHP = 5000
	ctx.HPLoss = 100
	ctx.HasHPLoss = true
	hit1 := b.OnBulletHit(ctx, opBasicRocket, 212)
	if len(hit1.AreaHits) != 1 || hit1.AreaHits[0].ExtraTrueRaw != 500 {
		t.Fatalf("expected 10%% PreHP (500) passive proc on gen 1, got %+v", hit1)
	}
	now += 1000
	if hit2 := b.OnBulletHit(ctx, opBasicRocket, 212); len(hit2.AreaHits) != 0 {
		t.Fatalf("expected 6s passive cooldown to block gen 1 re-proc at +1s, got %+v", hit2.AreaHits)
	}
	gen212 = 2
	hit3 := b.OnBulletHit(ctx, opBasicRocket, 212)
	if len(hit3.AreaHits) != 1 || hit3.AreaHits[0].ExtraTrueRaw != 500 {
		t.Fatalf("expected respawn gen increment to unlock 10%% passive immediately, got %+v", hit3)
	}

	crateCtx := newOptimusTestCtx()
	crateCtx.NonTankTarget = true
	crateCtx.NonTankMonster = false
	crateCtx.TargetPreHP = 200
	if crateHit := b.OnBulletHit(crateCtx, opBasicRocket, 999); crateHit.HasEffects() {
		t.Fatalf("expected non-monster NonTankTarget crate hit to grant no Rage/passive, got %+v", crateHit)
	}

	// 4. R sword aura 500ms poll for 3.0s post-land + continues via HasDeadTickWork after death!
	_ = b.OnUseSkill(ctx, 10, 0, 600, 500)
	now += 500
	ctx.Actors = []ActorPosSnapshot{
		{ID: 102, Camp: 1, X: 650, Y: 500, Alive: true}, // within 192px of (600,500)
		{ID: 212, Camp: 2, X: 700, Y: 500, Alive: true}, // within 192px of (600,500)
		{ID: 213, Camp: 2, X: 950, Y: 500, Alive: true}, // outside 192px
	}
	// Caster stays within 192px of sword while alive -> gets 8190421, ally gets 8190422, enemy 212 gets 8190423.
	ctx.PosX, ctx.PosY = 620, 500
	aura0 := b.OnTick(ctx, now)
	if len(aura0.Buffs) != 3 {
		t.Fatalf("expected 3 aura buffs at R land (self 8190421, ally 8190422, enemy 8190423), got %+v", aura0.Buffs)
	}
	// Caster dies -> DeadTickBehavior still true, +500ms tick still applies 8190422 ally + 8190423 enemy (NO 8190421 self).
	_ = b.OnTakeDamage(&ActorContext{ActorID: 112, Killed: true}, 212, 9999, true)
	if !ob.HasDeadTickWork(now) {
		t.Fatalf("expected HasDeadTickWork=true while R sword active")
	}
	now += 2900 // at land+2900ms (total 3400ms from throw < 3500ms): remaining=100ms, ally & enemy still buffed!
	ctx.AttackerDead = true
	auraEnd := b.OnTick(ctx, now)
	if len(auraEnd.Buffs) != 2 || auraEnd.Buffs[0].DurationMS != 100 || auraEnd.Buffs[1].DurationMS != 100 {
		t.Fatalf("expected ally+enemy aura with clamped 100ms duration at 2.9s post-land when dead, got %+v", auraEnd.Buffs)
	}
	now += 200
	_ = b.OnTick(ctx, now)
	if ob.HasDeadTickWork(now) {
		t.Fatalf("expected HasDeadTickWork=false once 3s post-land R sword expires")
	}

	// 5. E dash aborted mid-flight by OnControl(stun) must NOT hit enemies ahead.
	ctx.AttackerDead = false
	ctx.RoundReset = true
	b.OnSpawn(ctx)
	_ = ob.OnSpawnResult(ctx)
	ctx.RoundReset = false
	ctx.PosX, ctx.PosY = 500, 500
	_ = b.OnUseSkill(ctx, 10, 0, 900, 500)
	_ = b.OnUseSkill(ctx, 1, 0, 900, 500)
	// Non-hard slow debuff (8190214) does NOT cancel dash, whereas hard CC stun (8190222) clears it immediately.
	_ = ob.OnControl(ctx, 212, opBuffESlow)
	_ = ob.OnControl(ctx, 212, opBuffEKnock) // stun/interrupt clears dash
	ctx.PosX = 850
	ctx.Actors = []ActorPosSnapshot{{ID: 212, Camp: 2, X: 820, Y: 500, Alive: true}}
	now += 200
	abortedTick := b.OnTick(ctx, now)
	if len(abortedTick.AreaHits) != 0 {
		t.Fatalf("expected aborted dash to deal 0 sweep hits, got %+v", abortedTick.AreaHits)
	}

	// 6. CooldownFreezeBehavior pauses Rage decay and form timer while SelfExiled, then shifts them cleanly on unfreeze.
	ob.nowFn = func() int64 { return now }
	ob.mp = 120
	ob.nextDecayMS = now + 600
	_ = b.OnUseSkill(ctx, 2, 0, 500, 500) // form ends at now+8000, mp=20
	snap := ob.SnapshotCooldowns(now)
	now += 5000 // frozen for 5s
	frozenTick := b.OnTick(&ActorContext{ActorID: 112, SelfExiled: true, PosX: 500, PosY: 500}, now)
	if frozenTick.MPGain != 0 || !ob.formActive {
		t.Fatalf("expected no decay and no form end while frozen, got %+v", frozenTick)
	}
	ob.RestoreCooldowns(snap, now)
	now += 6000 // only 6s after unfreeze (<8s remaining) -> form still active!
	stillForm := b.OnTick(&ActorContext{ActorID: 112, PosX: 500, PosY: 500}, now)
	if !ob.formActive || len(stillForm.Cooldowns) != 0 {
		t.Fatalf("expected shifted form timer still active at +6s post-unfreeze, got %+v", stillForm)
	}
}

func TestOptimusGateDFixesEdgeCases(t *testing.T) {
	now := int64(50000)
	b := NewTankBehavior(10000062)
	ob := b.(*OptimusBehavior)
	ob.nowFn = func() int64 { return now }
	ctx := newOptimusTestCtx()
	b.OnSpawn(ctx)
	_ = ob.OnSpawnResult(ctx)

	// 1. ExactCenter: true on E, Space, and Melee cone; RequireHPLossForCallback false on E/Space.
	eRes := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.AreaHits[0].ExactCenter || eRes.AreaHits[0].RequireHPLossForCallback {
		t.Fatalf("expected E rect ExactCenter=true and RequireHPLossForCallback=false, got %+v", eRes.AreaHits[0])
	}
	// Monster debuff callback sets AllowNPCTarget=true
	monRes := eRes.AreaHits[0].OnAreaHitMonsters([]uint32{9011})
	if len(monRes.Buffs) != 1 || !monRes.Buffs[0].AllowNPCTarget || monRes.Buffs[0].TemplateID != opBuffESlow {
		t.Fatalf("expected AllowNPCTarget=true on E monster slow, got %+v", monRes.Buffs)
	}

	// 2. E ignores prior-generation R sword after death+respawn (sw.gen != o.epoch).
	_ = b.OnUseSkill(ctx, 10, 0, 750, 500)
	now += 500
	_ = b.OnTick(ctx, now)
	_ = ob.OnTakeDamage(&ActorContext{ActorID: 112, Killed: true}, 212, 9999, true)
	b.OnSpawn(ctx) // respawn increments o.epoch
	_ = ob.OnSpawnResult(ctx)
	eRespawn := b.OnUseSkill(ctx, 1, 0, 750, 500)
	if len(eRespawn.Moves) != 0 || eRespawn.Buffs[0].DurationMS != opEDashMissSelfMS {
		t.Fatalf("expected E after respawn to ignore pre-death sword (no dash, 500ms Unstoppable), got %+v", eRespawn)
	}
	// Let the pre-death sword finish its 3s lifespan cleanly before testing new R aura below.
	now += 3500
	_ = b.OnTick(ctx, now)

	// 3. Hard CC (8190222) interrupting E dash emits MoveEvent{MoveType: 5} with ClearTankLanding stop spot.
	rNew := b.OnUseSkill(ctx, 10, 0, 800, 500)
	rNew.Objects[0].OnSpawned(501)
	_ = b.OnUseSkill(ctx, 1, 0, 800, 500)
	ctx.Walls = []WallRect{{Left: 620, Top: 450, Right: 680, Bottom: 550}}
	ctx.PosX, ctx.PosY = 650, 500 // inside wall mid-dash
	stopRes := ob.OnControl(ctx, 212, opBuffEKnock)
	if len(stopRes.Moves) != 1 || stopRes.Moves[0].MoveType != 5 || (stopRes.Moves[0].DestX > 620-36 && stopRes.Moves[0].DestX < 680+36) {
		t.Fatalf("expected MoveType=5 stop outside wall on CC dash interrupt, got %+v", stopRes.Moves)
	}
	ctx.Walls = nil

	// 4. R aura buffs ally NPC (8190422, AllowNPCTarget=true) & enemy NPC (8190423, AllowNPCTarget=true).
	now += 500
	ctx.PosX, ctx.PosY = 500, 500
	ctx.NPCs = []ActorPosSnapshot{
		{ID: 9101, Camp: 1, X: 790, Y: 500, Alive: true, IsCombatTarget: true},
		{ID: 9102, Camp: 2, X: 810, Y: 500, Alive: true, IsCombatTarget: true},
	}
	landRes := b.OnTick(ctx, now)
	if len(landRes.Buffs) != 2 || landRes.Buffs[0].TemplateID != opBuffSwAlly || !landRes.Buffs[0].AllowNPCTarget || landRes.Buffs[1].TemplateID != opBuffSwSlow || !landRes.Buffs[1].AllowNPCTarget {
		t.Fatalf("expected R aura to buff ally NPC 8190422 & slow enemy NPC 8190423 with AllowNPCTarget=true, got %+v", landRes.Buffs)
	}
	landRes.Objects[1].OnSpawned(502) // track landed sword object

	// 5. RoundReset removes lingering 8190412 sword object on OnSpawnResult.
	ctx.RoundReset = true
	b.OnSpawn(ctx)
	resetRes := ob.OnSpawnResult(ctx)
	foundRemove502 := false
	for _, obj := range resetRes.Objects {
		if obj.Remove && obj.ObjectID == 502 {
			foundRemove502 = true
		}
	}
	if !foundRemove502 {
		t.Fatalf("expected RoundReset OnSpawnResult to emit Remove object 502, got %+v", resetRes.Objects)
	}

	// 6. Bot profile melee range uses 8190311 (216 basic, 150 desired).
	bot := &MemberState{
		TankID: 10000062,
		Alive:  true,
		ActiveBuffs: map[uint32]ActiveBuff{
			8190311: {TemplateID: 8190311, StartedAt: now, ExpiresAt: now + 8000},
		},
	}
	if rng := BotBasicRange(nil, bot, ctx.Config, now); rng != 216 {
		t.Fatalf("expected Optimus bot melee BotBasicRange=216 with 8190311 buff, got %v", rng)
	}
	if des := BotDesiredRange(nil, bot, ctx.Config, now); des != 150 {
		t.Fatalf("expected Optimus bot melee BotDesiredRange=150 with 8190311 buff, got %v", des)
	}
}
