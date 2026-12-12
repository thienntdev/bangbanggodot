package game

import "testing"

func TestMulanRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(mlTankID)
	ml, ok := beh.(*MulanBehavior)
	if !ok {
		t.Fatalf("expected *MulanBehavior for %d, got %T", mlTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mlTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(mlTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 650, Y: 500, Alive: true, HP: 3000, MaxHP: 3000},
		},
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return tid == 202 && bid == mlBuffRMark && cid == 101
		},
	}
	spawnRes := ml.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 2 {
		t.Fatalf("expected 374101/374102 on spawn, got %+v", spawnRes.Buffs)
	}

	// 1. Passive 4-mark proc on basic hits (5th hit deals 8% MaxHP physical)
	for i := 0; i < 4; i++ {
		r := ml.OnBulletHit(ctx, mlBasicAttack, 202)
		if len(r.AreaHits) != 0 {
			t.Fatalf("unexpected early mark proc at hit %d", i+1)
		}
	}
	p5 := ml.OnBulletHit(ctx, mlBasicAttack, 202)
	if len(p5.AreaHits) != 1 || p5.AreaHits[0].TargetMaxHPPct != 0.08 || !p5.AreaHits[0].SkipStructures {
		t.Fatalf("expected 5th hit 8%% MaxHP proc, got %+v", p5)
	}

	// 2. E (374201): 20ms dash + 2 delayed swings (1.59x, 1.98x + 3% MaxHP true)
	eRes := ml.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Moves) != 1 || len(eRes.Delayed) != 3 {
		t.Fatalf("unexpected E: %+v", eRes)
	}
	sw3 := eRes.Delayed[2].RunEx(&DelayedContext{PosX: 700, PosY: 500})
	if len(sw3.AreaHits) != 2 || sw3.AreaHits[0].DamageMult != 1.98 || sw3.AreaHits[1].TargetMaxHPPct != 0.03 {
		t.Fatalf("unexpected E swing 3: %+v", sw3)
	}
	// Clear dash for next skill
	ml.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true}, 202, 5000, false)
	ml.OnSpawnResult(ctx)

	// 3. Space (374301 -> 374321): charge + manual release (SkipStructures + PreserveCooldown)
	sp1 := ml.OnUseSkill(ctx, 2, 0, 800, 500)
	if !ml.chargeActive || sp1.SlotSwaps[0].SkillID != mlSkillSpRel {
		t.Fatalf("unexpected Space charge: %+v", sp1)
	}
	sp2 := ml.OnUseSkill(ctx, 2, 0, 800, 500)
	if ml.chargeActive || len(sp2.AreaHits) != 1 || !sp2.AreaHits[0].PushTargets || !sp2.AreaHits[0].SkipStructures || !sp2.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected Space release: %+v", sp2)
	}

	// 4. R1 (374401) -> 500ms land 1.34x -> R2 (374411) dash 720px/s 1.62x
	r1 := ml.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r1.Delayed) != 1 {
		t.Fatalf("expected 1 land delayed phase for R1, got %d", len(r1.Delayed))
	}
	rLand := r1.Delayed[0].Run()
	if len(rLand.AreaHits) != 2 || rLand.AreaHits[0].DamageMult != 1.34 || !rLand.AreaHits[0].SkipStructures {
		t.Fatalf("unexpected R1 land: %+v", rLand)
	}
	win := rLand.AreaHits[1].OnAreaHit(1)
	if len(win.SlotSwaps) != 1 || win.SlotSwaps[0].SkillID != mlSkillR2 {
		t.Fatalf("expected R2 unlock, got %+v", win)
	}
	r2 := ml.OnUseSkill(ctx, 10, 202, 800, 500)
	if !r2.BypassCooldown || len(r2.Moves) != 1 || len(r2.Delayed) != 1 || !r2.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected R2 dash: %+v", r2)
	}
}
