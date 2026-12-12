package game

import "testing"

func TestErlangRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(erTankID)
	er, ok := beh.(*ErlangBehavior)
	if !ok {
		t.Fatalf("expected *ErlangBehavior for %d, got %T", erTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  erTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(erTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	er.OnSpawn(ctx)

	// 1. E1 (361201 -> 361501) + E2 (361801) blink & 192px slam
	e1 := er.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Fires) != 1 || e1.Fires[0].Template != erBulletDog || !e1.Fires[0].ThroughWalls || len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != erSkillE2 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	e2 := er.OnUseSkill(ctx, 1, 0, 900, 500)
	if !e2.BypassCooldown || len(e2.Delayed) != 1 {
		t.Fatalf("unexpected E2 result: %+v", e2)
	}
	e2Exec := e2.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(e2Exec.Moves) != 1 || len(e2Exec.AreaHits) != 1 || e2Exec.AreaHits[0].DamageMult != 2.29 {
		t.Fatalf("unexpected E2 exec: %+v", e2Exec)
	}

	// 2. Space 3 phases: phase 1 (361301) -> phase 2 (361601) -> phase 3 (361701, 3 bolts)
	sp1 := er.OnUseSkill(ctx, 2, 0, 800, 500)
	sp1Exec := sp1.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(sp1Exec.AreaHits) != 1 || sp1Exec.AreaHits[0].Shape != "cone" || sp1Exec.AreaHits[0].DamageMult != 2.0 || er.phase != 2 {
		t.Fatalf("unexpected Space phase 1: %+v (phase=%d)", sp1Exec, er.phase)
	}
	er.phaseGapMS = 0
	sp2 := er.OnUseSkill(ctx, 2, 0, 800, 500)
	sp2Exec := sp2.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if er.phase != 3 || len(sp2Exec.SlotSwaps) != 1 || sp2Exec.SlotSwaps[0].SkillID != erSkillSp3 {
		t.Fatalf("unexpected Space phase 2: %+v (phase=%d)", sp2Exec, er.phase)
	}
	er.phaseGapMS = 0
	sp3 := er.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(sp3.Fires) != 3 || sp3.Fires[0].Template != erSkillSp3 || sp3.Fires[0].Budget == nil || sp3.Fires[0].Budget.PerTargetDecay != 0.75 || er.phase != 1 {
		t.Fatalf("unexpected Space phase 3: %+v (phase=%d)", sp3, er.phase)
	}

	// 3. R (361401): 192px lift + mark
	rRes := er.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].DamageMult != 1.36 || rRes.AreaHits[0].OnAreaHitTargets == nil {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
}
