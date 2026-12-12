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
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true},
		},
	}
	spawnRes := bp.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 2 {
		t.Fatalf("expected 375101/375102 on spawn, got %+v", spawnRes.Buffs)
	}

	// 1. E (375201): 20ms dash phase 1 -> first hit -> 200ms phase 2 240px carry
	e1 := bp.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Moves) != 1 || len(e1.Delayed) != 1 {
		t.Fatalf("unexpected E1: %+v", e1)
	}
	e1Hit := e1.Delayed[0].RunEx(&DelayedContext{
		PosX:   700,
		PosY:   500,
		Actors: ctx.Actors,
	})
	if len(e1Hit.AreaHits) != 1 || e1Hit.AreaHits[0].DamageMult != 1.25 || len(e1Hit.Delayed) != 1 {
		t.Fatalf("expected E1 first-contact 1.25x + 200ms delayed, got %+v", e1Hit)
	}
	e2Start := e1Hit.Delayed[0].RunEx(&DelayedContext{
		PosX:   700,
		PosY:   500,
		Actors: ctx.Actors,
	})
	if len(e2Start.Moves) != 1 || e2Start.Moves[0].Speed != 792 || len(e2Start.Delayed) != 1 {
		t.Fatalf("expected E2 dash start, got %+v", e2Start)
	}

	// Reset combo
	bp.OnSpawnResult(ctx)

	// 2. Space (375301): ImmuneMS 4400, 6 strikes (2.22x) + final burst (3.5x + 15% missing HP + PushRadial)
	sp := bp.OnUseSkill(ctx, 2, 202, 700, 500)
	if sp.ImmuneMS != 4400 || len(sp.Delayed) != 8 {
		t.Fatalf("unexpected Space: %+v", sp)
	}
	s0 := sp.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Actors: ctx.Actors})
	if len(s0.AreaHits) != 1 || s0.AreaHits[0].DamageMult != 2.22 {
		t.Fatalf("unexpected Space slash: %+v", s0)
	}
	fin := sp.Delayed[7].RunEx(&DelayedContext{PosX: 700, PosY: 500, Actors: ctx.Actors})
	if len(fin.AreaHits) != 2 || fin.AreaHits[0].DamageMult != 3.5 || !fin.AreaHits[0].PushRadial || fin.AreaHits[1].TargetMissingPct != 0.15 {
		t.Fatalf("unexpected Space finale: %+v", fin)
	}

	// 3. R (375401): homing 1020px/s -> OnBulletHit 1.45x + backflip -> 800ms 5 bombs (375420, 560px/s) -> explode at HitX/Y
	rRes := bp.OnUseSkill(ctx, 10, 202, 800, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Speed != 1020 || !rRes.Fires[0].ThroughWalls {
		t.Fatalf("unexpected R launch: %+v", rRes)
	}
	rHit := bp.OnBulletHit(ctx, bpSkillR, 202)
	if len(rHit.Moves) != 2 || rHit.Moves[1].MoveType != 4 || rHit.AreaHits[0].DamageMult != 1.45 {
		t.Fatalf("unexpected R hit: %+v", rHit)
	}
	if !bp.UpdateChannelAim(1200, 600) {
		t.Fatalf("expected UpdateChannelAim to succeed during R backflip")
	}
	bombs := rHit.Delayed[1].RunEx(&DelayedContext{PosX: 400, PosY: 500})
	if len(bombs.Fires) != 5 || bombs.Fires[0].Template != bpBulletBomb || bombs.Fires[0].Speed != 560 || !bombs.Fires[0].ExplodeOnExpire {
		t.Fatalf("unexpected R bombs: %+v", bombs)
	}
	bombCtx := *ctx
	bombCtx.HitX = 950
	bombCtx.HitY = 620
	bHit := bp.OnBulletHit(&bombCtx, bpBulletBomb, 202)
	if len(bHit.AreaHits) != 1 || bHit.AreaHits[0].DamageMult != 1.94 || bHit.AreaHits[0].StartX != 950 || bHit.AreaHits[0].StartY != 620 {
		t.Fatalf("unexpected R bomb explosion at HitX/Y: %+v", bHit)
	}
}
