package game

import "testing"

func TestGilgameshRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(glTankID)
	gl, ok := beh.(*GilgameshBehavior)
	if !ok {
		t.Fatalf("expected *GilgameshBehavior for %d, got %T", glTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  glTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(glTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	gl.OnSpawn(ctx)

	// 1. E (362201): 10 field ticks (144px, 0.6x)
	eRes := gl.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Objects) != 1 || len(eRes.Delayed) != 10 {
		t.Fatalf("unexpected E result: %+v", eRes)
	}
	eTick := eRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(eTick.AreaHits) != 1 || eTick.AreaHits[0].Radius != 144 || eTick.AreaHits[0].DamageMult != 0.6 || eTick.AreaHits[0].StructureDmgMult != 0.5 {
		t.Fatalf("unexpected E tick: %+v", eTick)
	}

	// 2. Space (362301): 4 buffs + 40 weapons (362501, 0.72x, Speed 1200, ThroughWalls)
	spRes := gl.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(spRes.Buffs) != 4 || len(spRes.Delayed) != 40 {
		t.Fatalf("unexpected Space result: %+v", spRes)
	}
	w0 := spRes.Delayed[0].RunEx(&DelayedContext{PosX: 550, PosY: 500})
	if len(w0.Fires) != 1 || w0.Fires[0].Template != glBulletWeap || !w0.Fires[0].ThroughWalls || w0.Fires[0].DamageMult != 0.72 || w0.Fires[0].Speed != 1200 {
		t.Fatalf("unexpected Space weapon: %+v", w0)
	}

	// 3. Passive: 7 hits in 2000ms triggers root 362107
	for i := 0; i < 6; i++ {
		hit := gl.OnBulletHit(ctx, glBulletWeap, 202)
		if len(hit.Buffs) != 1 || hit.Buffs[0].TemplateID != glBuffMark {
			t.Fatalf("hit %d expected mark 362103, got %+v", i+1, hit.Buffs)
		}
	}
	seventh := gl.OnBulletHit(ctx, glBulletWeap, 202)
	if len(seventh.Buffs) != 2 || seventh.Buffs[1].TemplateID != glBuffRoot {
		t.Fatalf("expected 7th hit to trigger root 362107, got %+v", seventh.Buffs)
	}

	// 4. R (362401): 20% MaxHP shield + buffs
	rRes := gl.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.Shields) != 1 || rRes.Shields[0].MaxHPPct != 0.20 || len(rRes.Buffs) != 3 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
}
