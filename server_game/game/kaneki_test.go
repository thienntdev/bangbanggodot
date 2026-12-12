package game

import "testing"

func TestKanekiRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(knTankID)
	kn, ok := beh.(*KanekiBehavior)
	if !ok {
		t.Fatalf("expected *KanekiBehavior for %d, got %T", knTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  knTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(knTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	kn.OnSpawn(ctx)

	// Spawn passive buff
	tick := kn.OnTick(ctx, 1000)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != knPassiveID {
		t.Fatalf("expected passive buff 350101 on first tick, got %+v", tick.Buffs)
	}

	// Initial OnSpawnResult syncs R x2 charges
	initSpawn := kn.OnSpawnResult(ctx)
	if len(initSpawn.Cooldowns) != 1 || initSpawn.Cooldowns[0].SlotNo != 10 || !initSpawn.Cooldowns[0].HasCount || initSpawn.Cooldowns[0].Count != 2 {
		t.Fatalf("expected initial OnSpawnResult R charge count=2, got %+v", initSpawn.Cooldowns)
	}

	// 1. Basic attack (350100) + Slot 0 ExactCooldown
	ctx.FireIntervalMS = 480
	ctx.PhysAttack = 225
	ctx.MaxHP = 2500
	ctx.HP = 2000
	basic := kn.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 || basic.Cooldowns[0].CooldownMS != 480 || !basic.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected Slot 0 ExactCooldown=true 480ms, got %+v", basic.Cooldowns)
	}
	if len(basic.Fires) != 1 || basic.Fires[0].Template != knBasicAttack || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic || basic.Fires[0].DestX != 836 {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}

	// 2. E (350201 -> 350211) -15% HP cost (2000->1700), missingHP=800 -> RawOverride = 225*1.47 + 80 = 410.75, HitRadius 72
	eRes := kn.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.TargetSetHPs) != 1 || eRes.TargetSetHPs[0].HP != 1700 {
		t.Fatalf("expected E 15%% HP cost (2000->1700), got %+v", eRes.TargetSetHPs)
	}
	if len(eRes.Fires) != 1 || eRes.Fires[0].Template != knBulletE || !eRes.Fires[0].ThroughWalls || !eRes.Fires[0].RawFixed || eRes.Fires[0].HitRadius != 72 || eRes.Fires[0].RawOverride < 410.0 {
		t.Fatalf("unexpected E result: %+v", eRes)
	}
	ctx.ShieldBlocked = true
	eBlocked := kn.OnBulletHit(ctx, knBulletE, 202)
	if len(eBlocked.Buffs) != 1 {
		t.Fatalf("expected no passive proc on ShieldBlocked E hit, got %+v", eBlocked.Buffs)
	}
	ctx.ShieldBlocked = false
	eHit := kn.OnBulletHit(ctx, knBulletE, 202)
	if eHit.HealSelfMaxPct != 0.10 || len(eHit.Cooldowns) != 1 || eHit.Cooldowns[0].CooldownMS != 1500 || len(eHit.Buffs) < 3 || eHit.Buffs[0].Stacks != 0 || eHit.Buffs[1].Stacks != 0 {
		t.Fatalf("unexpected E OnBulletHit (expected Stacks:0 for slow/passive): %+v", eHit)
	}

	// 3. Space (350301) buffs + 10 regen ticks (5% missing HP)
	sp := kn.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Buffs) != 3 || len(sp.Delayed) != 10 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	if reg := sp.Delayed[0].Run(); reg.HealSelfMissingPct != 0.05 {
		t.Fatalf("expected 5%% missing HP regen tick, got %+v", reg)
	}

	// 4. R (350401) -20% HP cost (2000->1600), 2 charges (ExactCooldown 5s, CDR-scaled recharge), cone 408px/60deg ExactCenter
	ctx.CDRPct = 0.20
	rRes := kn.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.TargetSetHPs) != 1 || rRes.TargetSetHPs[0].HP != 1600 {
		t.Fatalf("expected R 20%% HP cost (2000->1600), got %+v", rRes.TargetSetHPs)
	}
	if len(rRes.Cooldowns) != 1 || !rRes.Cooldowns[0].HasCount || rRes.Cooldowns[0].Count != 1 || !rRes.Cooldowns[0].ExactCooldown || kn.rRechargeMS != 8000 {
		t.Fatalf("expected R ExactCooldown=true charge count=1 rRechargeMS=8000, got %+v (recharge=%d)", rRes.Cooldowns, kn.rRechargeMS)
	}
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Shape != "cone" || rRes.AreaHits[0].Radius != 408 || !rRes.AreaHits[0].ExactCenter || !rRes.AreaHits[0].CountNPCHitsInCallback || rRes.AreaHits[0].RawOverride < 458.0 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	if noLoss := rRes.AreaHits[0].OnAreaHitHPLoss(0); noLoss.HasEffects() {
		t.Fatalf("expected no passive proc on 0 HP loss, got %+v", noLoss)
	}
	if miss := rRes.AreaHits[0].OnAreaHit(0); miss.HealSelfMaxPct != 0 {
		t.Fatalf("expected no heal on R miss, got %+v", miss)
	}
	if hit := rRes.AreaHits[0].OnAreaHit(2); hit.HealSelfMaxPct != 0.20 {
		t.Fatalf("expected 20%% heal on 2 R hits, got %+v", hit)
	}

	// R charge preserved across respawn (OnSpawn -> OnSpawnResult)
	kn.OnSpawn(ctx)
	spwn := kn.OnSpawnResult(ctx)
	if len(spwn.Cooldowns) != 1 || !spwn.Cooldowns[0].HasCount || spwn.Cooldowns[0].Count != 1 {
		t.Fatalf("expected R charge count=1 preserved across OnSpawnResult, got %+v", spwn.Cooldowns)
	}
}
