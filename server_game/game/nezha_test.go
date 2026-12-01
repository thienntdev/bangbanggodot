package game

import "testing"

func TestNezhaRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(nzTankID)
	nz, ok := beh.(*NezhaBehavior)
	if !ok {
		t.Fatalf("expected *NezhaBehavior for %d, got %T", nzTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  nzTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(nzTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	nz.OnSpawn(ctx)

	// 1. Passive: taking damage stacks 356121 & 356122 up to 5
	for i := 1; i <= 6; i++ {
		res := nz.OnTakeDamage(ctx, 202, 100, false)
		if len(res.Buffs) != 2 {
			t.Fatalf("expected 2 stack buffs on hit %d, got %+v", i, res.Buffs)
		}
		want := uint8(i)
		if want > 5 {
			want = 5
		}
		if res.Buffs[0].Stacks != want || res.Buffs[1].Stacks != want {
			t.Fatalf("hit %d expected stacks=%d, got %+v", i, want, res.Buffs)
		}
	}

	// 2. Normal Basic (356100)
	bRes := nz.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Template != nzBasicNormal || bRes.Fires[0].ForceCrit {
		t.Fatalf("unexpected normal basic: %+v", bRes)
	}

	// 3. E1 (356201) -> 50ms through-walls ring + E2 (356211) dash
	e1Res := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1Res.SlotSwaps) != 1 || e1Res.SlotSwaps[0].SkillID != nzSkillE2 || len(e1Res.Delayed) < 1 {
		t.Fatalf("unexpected E1 result: %+v", e1Res)
	}
	e1Fire := e1Res.Delayed[0].Run()
	if len(e1Fire.Fires) != 1 || !e1Fire.Fires[0].ThroughWalls || e1Fire.Fires[0].DamageMult != 2.12 {
		t.Fatalf("unexpected E1 fire: %+v", e1Fire)
	}
	e2Res := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	if !e2Res.BypassCooldown || len(e2Res.Moves) != 1 || e2Res.Moves[0].MoveType != 3 || e2Res.Moves[0].Speed != 720 {
		t.Fatalf("unexpected E2 dash: %+v", e2Res)
	}

	// 4. R normal (356401): 1 rect strip with root & mark
	rRes := nz.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Template != nzSkillR || rRes.AreaHits[0].DamageMult != 1.69 {
		t.Fatalf("unexpected R normal: %+v", rRes)
	}

	// 5. Space (356301): windup -> vanish (40% missing HP heal + immune + cleanse) -> land (216px + 10 form buffs + slot swaps)
	spRes := nz.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(spRes.Delayed) != 3 {
		t.Fatalf("expected 3 delayed phases for Space, got %d", len(spRes.Delayed))
	}
	vanish := spRes.Delayed[0].Run()
	if vanish.ImmuneMS != 1000 || !vanish.CleanseCC || vanish.HealSelfMissingPct != 0.40 {
		t.Fatalf("unexpected Space vanish: %+v", vanish)
	}
	land := spRes.Delayed[1].Run()
	if len(land.AreaHits) != 1 || land.AreaHits[0].Radius != 216 || len(land.Buffs) != len(nzFormBuffs) || len(land.SlotSwaps) != 3 {
		t.Fatalf("unexpected Space land: %+v", land)
	}

	// 6. Form active: Basic 9 crit pellets, E 3 rings, R 3 strips
	fbRes := nz.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(fbRes.Fires) != 9 || fbRes.Fires[0].Template != nzBasicForm || !fbRes.Fires[0].ForceCrit {
		t.Fatalf("unexpected form basic: %+v", fbRes)
	}
	feRes := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	feFire := feRes.Delayed[0].Run()
	if len(feFire.Fires) != 3 || feFire.Fires[0].Template != nzSkillEForm {
		t.Fatalf("unexpected form E fires: %+v", feFire)
	}
	frRes := nz.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(frRes.AreaHits) != 3 || frRes.AreaHits[0].Template != nzSkillRForm {
		t.Fatalf("unexpected form R strips: %+v", frRes)
	}
}
