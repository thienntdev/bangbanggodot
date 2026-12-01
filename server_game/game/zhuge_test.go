package game

import "testing"

func TestZhugeRegistrationAndWeathers(t *testing.T) {
	beh := NewTankBehavior(zgTankID)
	zg, ok := beh.(*ZhugeBehavior)
	if !ok {
		t.Fatalf("expected *ZhugeBehavior for %d, got %T", zgTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  zgTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(zgTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	zg.OnSpawn(ctx)

	// 1. Weather 0 (Wind): E piercing through-walls + OnBulletHit landing 1.73x; Space 3 ticks + pull
	we := zg.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(we.Fires) != 1 || we.Fires[0].Template != zgSkillWindE || !we.Fires[0].ThroughWalls || !we.Fires[0].Piercing {
		t.Fatalf("unexpected Wind E: %+v", we)
	}
	weHit := zg.OnBulletHit(ctx, zgSkillWindE, 202)
	if len(weHit.Delayed) != 1 || weHit.Delayed[0].Run().AreaHits[0].DamageMult != 1.73 {
		t.Fatalf("unexpected Wind E landing: %+v", weHit)
	}
	ws := zg.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(ws.Delayed) != 4 || !ws.Delayed[3].Run().AreaHits[0].PushTargets {
		t.Fatalf("unexpected Wind Space: %+v", ws)
	}

	// 2. R cycles to Weather 1 (Thunder): E 120px 1.81x, Space 96px 4.62x + 2 ticks
	r1 := zg.OnUseSkill(ctx, 10, 0, 500, 500)
	if zg.weather != 1 || len(r1.SlotSwaps) != 3 || r1.SlotSwaps[0].SkillID != zgSkillThE {
		t.Fatalf("expected weather 1 after R, got weather=%d swaps=%+v", zg.weather, r1.SlotSwaps)
	}
	te := zg.OnUseSkill(ctx, 1, 0, 800, 500)
	if te.Delayed[0].Run().AreaHits[0].DamageMult != 1.81 {
		t.Fatalf("unexpected Thunder E: %+v", te)
	}
	ts := zg.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(ts.Objects) != 2 || ts.Delayed[0].Run().AreaHits[0].DamageMult != 4.62 {
		t.Fatalf("unexpected Thunder Space: %+v", ts)
	}

	// 3. R cycles to Weather 2 (Fog): E guard counters skill damage; Space stealth
	zg.OnUseSkill(ctx, 10, 0, 500, 500)
	if zg.weather != 2 {
		t.Fatalf("expected weather 2, got %d", zg.weather)
	}
	fe := zg.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(fe.Buffs) != 1 || fe.Buffs[0].TemplateID != zgBuffGuard {
		t.Fatalf("unexpected Fog E: %+v", fe)
	}
	ctr := zg.OnTakeDamage(ctx, 202, 100, true)
	if ctr.MPGain != 30 || len(ctr.Shields) != 1 || len(ctr.AreaHits) != 1 || ctr.AreaHits[0].DamageMult != 1.17 {
		t.Fatalf("unexpected Fog E counter: %+v", ctr)
	}
	fs := zg.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(fs.Delayed[0].Run().Buffs) != 2 {
		t.Fatalf("unexpected Fog Space: %+v", fs)
	}

	// 4. OnTick +5 MP & OnKill +30 MP
	if tick := zg.OnTick(ctx, zg.lastEnergyMS+1000); tick.MPGain != 5 {
		t.Fatalf("expected +5 MP on tick, got %+v", tick)
	}
	if kill := zg.OnKill(ctx, 202); kill.MPGain != 30 {
		t.Fatalf("expected +30 MP on kill, got %+v", kill)
	}
}
