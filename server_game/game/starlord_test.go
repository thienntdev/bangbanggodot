package game

import "testing"

func TestStarLordRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(slTankID)
	sl, ok := beh.(*StarLordBehavior)
	if !ok {
		t.Fatalf("expected *StarLordBehavior for %d, got %T", slTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  slTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(slTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	sl.OnSpawn(ctx)

	// 1. Basic (364100): 1.5x at 1243px/s + OnBulletHit burn & attack speed buff
	bRes := sl.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Speed != 1243 || bRes.Fires[0].DamageMult != 1.5 {
		t.Fatalf("unexpected basic attack: %+v", bRes)
	}
	bHit := sl.OnBulletHit(ctx, slBasicAttack, 202)
	if len(bHit.AreaHits) != 1 || len(bHit.Delayed) != 1 {
		t.Fatalf("unexpected basic burn hit: %+v", bHit)
	}

	// 2. E (364201): 1091px/s -> OnBulletHit 144px 1.93x explosion
	eRes := sl.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Fires) != 1 || eRes.Fires[0].Speed != 1091 {
		t.Fatalf("unexpected E fire: %+v", eRes)
	}
	eHit := sl.OnBulletHit(ctx, slSkillE, 202)
	if len(eHit.AreaHits) != 1 || eHit.AreaHits[0].DamageMult != 1.93 {
		t.Fatalf("unexpected E explosion: %+v", eHit)
	}

	// 3. Space (364301): 12 sweep ticks (288px, 1.0x) + OnKill 10% heal
	spRes := sl.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spRes.Delayed) != 12 {
		t.Fatalf("expected 12 sweep ticks, got %d", len(spRes.Delayed))
	}
	spTick := spRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(spTick.AreaHits) != 1 || spTick.AreaHits[0].Radius != 288 {
		t.Fatalf("unexpected Space tick: %+v", spTick)
	}
	if kill := sl.OnKill(ctx, 202); kill.HealSelfMaxPct != 0.10 {
		t.Fatalf("expected 10%% MaxHP heal on sweep kill, got %+v", kill)
	}

	// 4. R (364401): 50ms takeoff (ImmuneMS 500, 1.39x + radial push) + 550ms land (1.68x)
	sl.sweepEndMS = 0
	rRes := sl.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Delayed) != 2 {
		t.Fatalf("expected 2 delayed phases for R, got %d", len(rRes.Delayed))
	}
	take := rRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if take.ImmuneMS != 500 || len(take.Moves) != 1 || take.AreaHits[0].DamageMult != 1.39 || !take.AreaHits[0].PushTargets || take.AreaHits[0].PushDist != 144 {
		t.Fatalf("unexpected R takeoff: %+v", take)
	}
	land := rRes.Delayed[1].RunEx(&DelayedContext{PosX: 800, PosY: 500})
	if len(land.AreaHits) != 1 || land.AreaHits[0].DamageMult != 1.68 {
		t.Fatalf("unexpected R land: %+v", land)
	}
}
