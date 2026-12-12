package game

import "testing"

func TestFoxRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(fxTankID)
	fx, ok := beh.(*FoxBehavior)
	if !ok {
		t.Fatalf("expected *FoxBehavior for %d, got %T", fxTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  fxTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(fxTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	fx.OnSpawn(ctx)

	// 1. E (360401): 3 piercing through-walls bolts, consumes 1 of 3 charges
	eRes := fx.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Fires) != 3 || !eRes.Fires[0].ThroughWalls || !eRes.Fires[0].Piercing || fx.eCount != 2 {
		t.Fatalf("unexpected E result: %+v (eCount=%d)", eRes, fx.eCount)
	}

	// 2. Space (360701): start AOE + 50ms blink + landing AOE
	spRes := fx.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(spRes.AreaHits) != 1 || len(spRes.Delayed) != 1 || spRes.Delayed[0].RunEx == nil || fx.spCount != 2 {
		t.Fatalf("unexpected Space result: %+v (spCount=%d)", spRes, fx.spCount)
	}
	spLand := spRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(spLand.Moves) != 1 || len(spLand.AreaHits) != 1 || spLand.AreaHits[0].Radius != 168 {
		t.Fatalf("unexpected Space landing: %+v", spLand)
	}

	// 3. R (360201) + 5 stacks trigger Foxfire (5 homing bolts chained every 400ms)
	rRes := fx.OnUseSkill(ctx, 10, 202, 800, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].TargetID != 202 || rRes.Fires[0].DamageMult != 1.56 {
		t.Fatalf("unexpected R fire: %+v", rRes)
	}
	for i := 0; i < 4; i++ {
		fx.OnBulletHit(ctx, fxSkillE, 202)
	}
	fifth := fx.OnBulletHit(ctx, fxSkillR, 202)
	if len(fifth.Delayed) != 1 || fifth.Delayed[0].RunEx == nil || fx.foxfireLeft != 5 {
		t.Fatalf("expected foxfire poller on 5th stack, got %+v (left=%d)", fifth, fx.foxfireLeft)
	}
	b1 := fifth.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(b1.Fires) != 1 || b1.Fires[0].Template != fxSkillFire || fx.foxfireLeft != 4 || len(b1.Delayed) != 1 {
		t.Fatalf("unexpected foxfire shot 1: %+v (left=%d)", b1, fx.foxfireLeft)
	}
}
