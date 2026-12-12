package game

import "testing"

func TestDiaoChanRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(dcTankID)
	dc, ok := beh.(*DiaoChanBehavior)
	if !ok {
		t.Fatalf("expected *DiaoChanBehavior for %d, got %T", dcTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  dcTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(dcTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	dc.OnSpawn(ctx)

	// Spawn passives
	tick := dc.OnTick(ctx, 1000)
	if len(tick.Buffs) != 2 || tick.Buffs[0].TemplateID != dcPassive1 || tick.Buffs[1].TemplateID != dcPassive2 {
		t.Fatalf("expected passive buffs 348101 & 348102, got %+v", tick.Buffs)
	}

	// 1. Basic attack (348100) energy + Slot 0 ExactCooldown; basic attack does NOT stack marks, skills DO
	ctx.FireIntervalMS = 440
	ctx.EnergyAttack = 350
	basic := dc.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 || basic.Cooldowns[0].CooldownMS != 440 || !basic.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected Slot 0 ExactCooldown=true 440ms, got %+v", basic.Cooldowns)
	}
	if len(basic.Fires) != 1 || basic.Fires[0].School != "energy" || basic.Fires[0].DestX != 980 {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}
	if basicHit := dc.OnBulletHit(ctx, dcBasicAttack, 202); basicHit.HasEffects() {
		t.Fatalf("basic attack 348100 must NOT stack passive marks, got %+v", basicHit)
	}
	for i := 0; i < 4; i++ {
		mk := dc.OnBulletHit(ctx, dcSkillEFlower, 202)
		if len(mk.AreaHits) != 0 {
			t.Fatalf("did not expect mark detonation on hit %d", i+1)
		}
	}
	det := dc.OnBulletHit(ctx, dcSkillEFlower, 202)
	if len(det.AreaHits) != 1 || det.AreaHits[0].School != "true" || det.AreaHits[0].RawOverride != 350 || det.AreaHits[0].Radius != 192 || !det.AreaHits[0].ExactCenter || det.AreaHits[0].Lifesteal != 0.25 {
		t.Fatalf("expected 5th hit true-dmg 192px ExactCenter RawOverride=350 detonation, got %+v", det)
	}

	// 2. E (348201) -> 100ms (move-locked) -> 1s immune + dash + 4 chained homing flowers (LifeMS 5000)
	eRes := dc.OnUseSkill(ctx, 1, 0, 800, 500)
	if !dc.IsMoveLocked(dc.readyUntilMS - 10) {
		t.Fatalf("expected IsMoveLocked during 100ms E windup")
	}
	eExec := eRes.Delayed[0].RunEx(nil)
	if eExec.ImmuneMS != 1000 || len(eExec.Moves) != 1 || len(eExec.Delayed) != 1 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}
	flower := eExec.Delayed[0].RunEx(nil)
	if len(flower.Fires) != 1 || flower.Fires[0].Template != dcSkillEFlower || flower.Fires[0].DamageMult != 0.5 || flower.Fires[0].LifeMS != 5000 || len(flower.Delayed) != 1 {
		t.Fatalf("unexpected E flower shot: %+v", flower)
	}

	// 3. Space (348301 -> 348311) blocked while dashing, then ExactCooldown + 3 fans out & ReturnToCaster (LifeMS 5000) + 30% E/R CD reduction
	if blocked := dc.OnUseSkill(ctx, 2, 0, 800, 500); blocked.HasEffects() {
		t.Fatalf("expected Space blocked during E dash, got %+v", blocked)
	}
	dc.dashUntilMS = 0
	sp := dc.OnUseSkill(ctx, 2, 0, 800, 500)
	if !sp.Cooldowns[0].HasCount || sp.Cooldowns[0].Count != 2 || !sp.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected Space ExactCooldown=true charge count=2, got %+v", sp.Cooldowns)
	}
	spExec := sp.Delayed[0].RunEx(nil)
	if len(spExec.Fires) != 3 || !spExec.Fires[0].Piercing || !spExec.Fires[0].ThroughWalls || spExec.Fires[0].DamageMult != 0.6 || spExec.Fires[0].HitRadius != 84 || spExec.Fires[0].StructureDmgMult != 0.5 {
		t.Fatalf("unexpected Space out fans: %+v", spExec)
	}
	// CC during a later windup increments windupEpoch without cancelling in-flight Space return fans
	epBeforeCC := dc.epoch
	_ = dc.OnUseSkill(ctx, 10, 0, 800, 500)
	ctx.Controlled = true
	ccRes := dc.OnTakeDamage(ctx, 202, 50, true)
	ctx.Controlled = false
	if len(ccRes.SkillStops) != 1 || dc.epoch != epBeforeCC {
		t.Fatalf("expected windup CC SkillStop without resetting life epoch, got %+v", ccRes)
	}
	spRet := spExec.Delayed[0].RunEx(nil)
	if len(spRet.Fires) != 3 || spRet.Fires[0].Template != dcSkillSpaceRet || spRet.Fires[0].DamageMult != 1.8 || spRet.Fires[0].LifeMS != 5000 || !spRet.Fires[0].ReturnToCaster || spRet.Fires[0].HitRadius != 84 || spRet.Fires[0].StructureDmgMult != 0.5 {
		t.Fatalf("unexpected Space return fans: %+v", spRet)
	}
	spHit := dc.OnBulletHit(ctx, dcSkillSpaceGo, 203)
	if len(spHit.CooldownPcts) != 2 || spHit.CooldownPcts[0].Factor != 0.70 {
		t.Fatalf("expected 30%% CD reduction on E & R, got %+v", spHit.CooldownPcts)
	}

	// Space charge preservation across OnSpawn -> OnSpawnResult & OnTick charge recovery
	dc.OnSpawn(ctx)
	spRespawn := dc.OnSpawnResult(ctx)
	if len(spRespawn.Cooldowns) != 1 || !spRespawn.Cooldowns[0].HasCount || spRespawn.Cooldowns[0].Count != 2 {
		t.Fatalf("expected Space charge count=2 preserved across OnSpawnResult, got %+v", spRespawn.Cooldowns)
	}
	tickRec := dc.OnTick(ctx, dc.spaceNextChargeMS+10)
	if len(tickRec.Cooldowns) != 1 || tickRec.Cooldowns[0].Count != 3 {
		t.Fatalf("expected OnTick to recover Space charge to 3, got %+v", tickRec.Cooldowns)
	}

	// 4. R (348401) -> 100ms -> heart (HitRadius 72) + NoDamage clamped 9px periodic charm pull
	rRes := dc.OnUseSkill(ctx, 10, 0, 800, 500)
	rExec := rRes.Delayed[0].RunEx(nil)
	if len(rExec.Fires) != 1 || rExec.Fires[0].DamageMult != 1.52 || !rExec.Fires[0].ThroughWalls || rExec.Fires[0].HitRadius != 72 {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}
	rHit := dc.OnBulletHit(ctx, dcSkillR, 204)
	if len(rHit.AreaHits) != 1 || !rHit.AreaHits[0].NoDamage || !rHit.AreaHits[0].PushTargets || rHit.AreaHits[0].PushDestX != 691 || len(rHit.Buffs) < 3 || len(rHit.Delayed) != 1 {
		t.Fatalf("unexpected R charm hit: %+v", rHit)
	}
}
