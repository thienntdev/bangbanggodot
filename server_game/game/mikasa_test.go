package game

import "testing"

func TestMikasaRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(mkTankID)
	mk, ok := beh.(*MikasaBehavior)
	if !ok {
		t.Fatalf("expected *MikasaBehavior for %d, got %T", mkTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mkTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(mkTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	mk.OnSpawn(ctx)

	// Spawn passive
	tick := mk.OnTick(ctx, 1000)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != mkPassiveID {
		t.Fatalf("expected passive 352101 on first tick, got %+v", tick.Buffs)
	}

	// 1. Basic attack + OnBulletHit +5 MP
	basic := mk.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mkBasicAttack {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}
	if hit := mk.OnBulletHit(ctx, mkBasicAttack, 202); hit.MPGain != 5 {
		t.Fatalf("expected +5 MP on basic hit, got %+v", hit)
	}

	// 2. E (352201) wall hook pull + Space crit while flying
	ctxWall := *ctx
	ctxWall.Walls = []WallRect{{Left: 800, Top: 400, Right: 900, Bottom: 600}}
	eRes := mk.OnUseSkill(&ctxWall, 1, 0, 1000, 500)
	if len(eRes.Fires) != 1 || eRes.Fires[0].Template != mkBulletHook || len(eRes.Delayed) != 1 {
		t.Fatalf("expected wall hook dash delayed action, got %+v", eRes)
	}
	eDash := eRes.Delayed[0].Run()
	if len(eDash.Moves) != 1 || len(eDash.AreaHits) != 1 || eDash.AreaHits[0].DamageMult != 1.0 {
		t.Fatalf("unexpected E dash result: %+v", eDash)
	}

	spCrit := mk.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spCrit.AreaHits) != 1 || !spCrit.AreaHits[0].ForceCrit || spCrit.AreaHits[0].DamageMult != 2.0 || spCrit.AreaHits[0].Lifesteal != 0.50 {
		t.Fatalf("expected Space 2.0x ForceCrit while flying, got %+v", spCrit)
	}

	// 3. R (352401) cleanse + 150ms -> +75 MP + 25% MaxHP shield
	rRes := mk.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.CleanseCC || len(rRes.Delayed) != 1 || rRes.Delayed[0].DelayMS != 150 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rExec := rRes.Delayed[0].Run()
	if rExec.MPGain != 75 || len(rExec.Shields) != 1 || rExec.Shields[0].MaxHPPct != 0.25 {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}
}
