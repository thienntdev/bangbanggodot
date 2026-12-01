package game

import "testing"

func TestPantherRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(bpTankID)
	bp, ok := beh.(*PantherBehavior)
	if !ok {
		t.Fatalf("expected *PantherBehavior for %d, got %T", bpTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  bpTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(bpTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	bp.OnSpawn(ctx)

	// 1. E (375201): phase 1 1.25x -> OnAreaHit phase 2 240px 1.65x + carry
	e1 := bp.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Moves) != 1 || e1.AreaHits[0].DamageMult != 1.25 {
		t.Fatalf("unexpected E1: %+v", e1)
	}
	e2Wrap := e1.AreaHits[0].OnAreaHit(1)
	e2 := e2Wrap.Delayed[0].Run()
	if len(e2.Moves) != 1 || e2.AreaHits[0].DamageMult != 1.65 || !e2.AreaHits[0].PushTargets {
		t.Fatalf("unexpected E2: %+v", e2)
	}

	// 2. Space (375301): ImmuneMS 4400, 6 strikes (2.22x) + final burst (3.5x + 15% missing HP)
	sp := bp.OnUseSkill(ctx, 2, 202, 700, 500)
	if sp.ImmuneMS != 4400 || len(sp.Delayed) != 8 {
		t.Fatalf("unexpected Space: %+v", sp)
	}
	if s0 := sp.Delayed[0].Run(); s0.AreaHits[0].DamageMult != 2.22 {
		t.Fatalf("unexpected Space slash: %+v", s0)
	}
	fin := sp.Delayed[7].Run()
	if len(fin.AreaHits) != 2 || fin.AreaHits[0].DamageMult != 3.5 || fin.AreaHits[1].TargetMissingPct != 0.15 {
		t.Fatalf("unexpected Space finale: %+v", fin)
	}

	// 3. R (375401): homing -> OnBulletHit 1.45x + backflip -> 800ms 5 bombs (375420)
	rRes := bp.OnUseSkill(ctx, 10, 202, 800, 500)
	if len(rRes.Fires) != 1 || !rRes.Fires[0].ThroughWalls {
		t.Fatalf("unexpected R launch: %+v", rRes)
	}
	rHit := bp.OnBulletHit(ctx, bpSkillR, 202)
	if len(rHit.Moves) != 1 || rHit.Moves[0].MoveType != 4 || rHit.AreaHits[0].DamageMult != 1.45 {
		t.Fatalf("unexpected R hit: %+v", rHit)
	}
	bombs := rHit.Delayed[1].Run()
	if len(bombs.Fires) != 5 || bombs.Fires[0].Template != bpBulletBomb {
		t.Fatalf("unexpected R bombs: %+v", bombs)
	}
	bHit := bp.OnBulletHit(ctx, bpBulletBomb, 202)
	if len(bHit.AreaHits) != 1 || bHit.AreaHits[0].DamageMult != 1.94 {
		t.Fatalf("unexpected R bomb explosion: %+v", bHit)
	}
}
