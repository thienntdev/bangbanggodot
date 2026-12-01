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

	// 1. Basic attack (348100) energy + 25% lifesteal + 5-hit mark detonation
	basic := dc.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].School != "energy" || basic.Fires[0].Lifesteal != 0.25 {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}
	for i := 0; i < 4; i++ {
		mk := dc.OnBulletHit(ctx, dcBasicAttack, 202)
		if len(mk.AreaHits) != 0 {
			t.Fatalf("did not expect mark detonation on hit %d", i+1)
		}
	}
	det := dc.OnBulletHit(ctx, dcBasicAttack, 202)
	if len(det.AreaHits) != 1 || det.AreaHits[0].School != "true" || det.AreaHits[0].Radius != 192 || det.AreaHits[0].Lifesteal != 0.25 {
		t.Fatalf("expected 5th hit true-dmg 192px detonation, got %+v", det)
	}

	// 2. E (348201) -> 100ms -> 1s immune + dash + 4 flowers
	eRes := dc.OnUseSkill(ctx, 1, 0, 800, 500)
	eExec := eRes.Delayed[0].Run()
	if eExec.ImmuneMS != 1000 || len(eExec.Moves) != 1 || len(eExec.Delayed) != 4 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}
	flower := eExec.Delayed[0].Run()
	if len(flower.Fires) != 1 || flower.Fires[0].Template != dcSkillEFlower || flower.Fires[0].DamageMult != 0.5 {
		t.Fatalf("unexpected E flower shot: %+v", flower)
	}

	// 3. Space (348301 -> 348311) 3 fans out & return + 30% E/R CD reduction on hit
	sp := dc.OnUseSkill(ctx, 2, 0, 800, 500)
	spExec := sp.Delayed[0].Run()
	if len(spExec.Fires) != 3 || !spExec.Fires[0].Piercing || !spExec.Fires[0].ThroughWalls || spExec.Fires[0].DamageMult != 0.6 {
		t.Fatalf("unexpected Space out fans: %+v", spExec)
	}
	spRet := spExec.Delayed[0].Run()
	if len(spRet.Fires) != 3 || spRet.Fires[0].Template != dcSkillSpaceRet || spRet.Fires[0].DamageMult != 1.8 {
		t.Fatalf("unexpected Space return fans: %+v", spRet)
	}
	spHit := dc.OnBulletHit(ctx, dcSkillSpaceGo, 203)
	if len(spHit.CooldownPcts) != 2 || spHit.CooldownPcts[0].Factor != 0.70 {
		t.Fatalf("expected 30%% CD reduction on E & R, got %+v", spHit.CooldownPcts)
	}

	// 4. R (348401) -> 100ms -> heart + charm pull
	rRes := dc.OnUseSkill(ctx, 10, 0, 800, 500)
	rExec := rRes.Delayed[0].Run()
	if len(rExec.Fires) != 1 || rExec.Fires[0].DamageMult != 1.52 || !rExec.Fires[0].ThroughWalls {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}
	rHit := dc.OnBulletHit(ctx, dcSkillR, 204)
	if len(rHit.AreaHits) != 1 || !rHit.AreaHits[0].PushTargets || len(rHit.Buffs) < 3 {
		t.Fatalf("unexpected R charm hit: %+v", rHit)
	}
}
