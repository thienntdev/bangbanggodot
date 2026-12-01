package game

import "testing"

func TestSniperRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(snTankID)
	sn, ok := beh.(*SniperBehavior)
	if !ok {
		t.Fatalf("expected *SniperBehavior for %d, got %T", snTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  snTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(snTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	sn.OnSpawn(ctx)

	// 1. Stationary 1500ms activates aimed basic (376151)
	tick := sn.OnTick(ctx, sn.aimBeginMS+1600)
	if !sn.aimedActive || len(tick.SlotSwaps) != 1 || tick.SlotSwaps[0].SkillID != snBasicAimed {
		t.Fatalf("expected aimed basic activation, got %+v", tick)
	}
	bAim := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bAim.Fires) != 1 || bAim.Fires[0].Template != snBasicAimed || bAim.Fires[0].DamageMult != 2.0 {
		t.Fatalf("unexpected aimed basic: %+v", bAim)
	}

	// 2. E (376201): through-walls 1.75x + OnBulletHit push
	eRes := sn.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Fires) != 1 || !eRes.Fires[0].ThroughWalls || eRes.Fires[0].DamageMult != 1.75 {
		t.Fatalf("unexpected E: %+v", eRes)
	}

	// 3. Space (376301) -> 3 special shots (376310, 376320, 376330)
	sp := sn.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sn.specialActive || sp.SlotSwaps[0].SkillID != snShot1 {
		t.Fatalf("unexpected Space enter: %+v", sp)
	}
	s1 := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	if s1.Delayed[0].Run().Fires[0].Template != snShot1 || sn.specialIdx != 1 {
		t.Fatalf("unexpected Space shot 1: %+v", s1)
	}
	s2 := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	if s2.Delayed[1].Run().Fires[0].Template != snShot2 || sn.specialIdx != 2 {
		t.Fatalf("unexpected Space shot 2: %+v", s2)
	}
	s3 := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	if s3.Delayed[0].Run().AreaHits[0].Shape != "rect" || sn.specialActive {
		t.Fatalf("unexpected Space shot 3: %+v", s3)
	}

	// 4. R (376401): 100ms trap -> 1100ms 120px 2.05x
	rRes := sn.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.Delayed) != 2 || rRes.Delayed[1].Run().AreaHits[0].DamageMult != 2.05 {
		t.Fatalf("unexpected R trap: %+v", rRes)
	}
}
