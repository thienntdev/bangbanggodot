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

	// 1. Basic attack (350100)
	basic := kn.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != knBasicAttack || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}

	// 2. E (350201 -> 350211) through-walls + OnBulletHit heal 10%, CD 1500ms, slow + passive stacks
	eRes := kn.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Fires) != 1 || eRes.Fires[0].Template != knBulletE || !eRes.Fires[0].ThroughWalls || eRes.Fires[0].DamageMult != 1.47 {
		t.Fatalf("unexpected E result: %+v", eRes)
	}
	eHit := kn.OnBulletHit(ctx, knBulletE, 202)
	if eHit.HealSelfMaxPct != 0.10 || len(eHit.Cooldowns) != 1 || eHit.Cooldowns[0].CooldownMS != 1500 || len(eHit.Buffs) < 3 {
		t.Fatalf("unexpected E OnBulletHit: %+v", eHit)
	}

	// 3. Space (350301) buffs + 10 regen ticks (5% missing HP)
	sp := kn.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Buffs) != 3 || len(sp.Delayed) != 10 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	if reg := sp.Delayed[0].Run(); reg.HealSelfMissingPct != 0.05 {
		t.Fatalf("expected 5%% missing HP regen tick, got %+v", reg)
	}

	// 4. R (350401) 2 charges, cone 408px/60deg 1.64x + heal 10% on hit
	rRes := kn.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Shape != "cone" || rRes.AreaHits[0].Radius != 408 || rRes.AreaHits[0].DamageMult != 1.64 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	if miss := rRes.AreaHits[0].OnAreaHit(0); miss.HealSelfMaxPct != 0 {
		t.Fatalf("expected no heal on R miss, got %+v", miss)
	}
	if hit := rRes.AreaHits[0].OnAreaHit(2); hit.HealSelfMaxPct != 0.20 {
		t.Fatalf("expected 20%% heal on 2 R hits, got %+v", hit)
	}
}
