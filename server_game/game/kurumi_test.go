package game

import "testing"

func TestKurumiRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(krTankID)
	kr, ok := beh.(*KurumiBehavior)
	if !ok {
		t.Fatalf("expected *KurumiBehavior for %d, got %T", krTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  krTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(krTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	kr.OnSpawn(ctx)

	// 1. Normal basic (370100) + OnBulletHit flat -500ms refund
	bRes := kr.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Speed != 1179 || bRes.Fires[0].DamageMult != 1.5 {
		t.Fatalf("unexpected normal basic: %+v", bRes)
	}
	if ref := kr.OnBulletHit(ctx, krBasicNormal, 202); len(ref.CooldownPcts) != 1 || ref.CooldownPcts[0].ReduceMS != 500 {
		t.Fatalf("expected -500ms E refund on basic hit, got %+v", ref)
	}

	// 2. E (370201): dash 300px + beam basic (370210); 2 combo -> enhanced beam (370220, 2.25x + ForceCrit = 4.5x)
	e1 := kr.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e1.Moves) != 1 || e1.Moves[0].MoveType != 4 || e1.SlotSwaps[0].SkillID != krBasicBeam || !e1.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected E1: %+v", e1)
	}
	beam := kr.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(beam.AreaHits) != 1 || beam.AreaHits[0].Shape != "rect" || beam.AreaHits[0].DamageMult != 2.25 || beam.AreaHits[0].StructureDmgMult != 0.5 {
		t.Fatalf("unexpected beam basic: %+v", beam)
	}
	kr.comboCount = 2
	kr.comboUntil = 9999999999999
	e3 := kr.OnUseSkill(ctx, 1, 0, 800, 500)
	if e3.SlotSwaps[0].SkillID != krBasicEnh || !e3.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected enhanced beam swap after 2 combos, got %+v", e3.SlotSwaps)
	}
	enhBeam := kr.OnUseSkill(ctx, 0, 0, 900, 500)
	if !enhBeam.AreaHits[0].ForceCrit || enhBeam.AreaHits[0].DamageMult != 2.25 {
		t.Fatalf("unexpected enhanced beam (must be 2.25 + ForceCrit = 4.5x): %+v", enhBeam)
	}

	// 3. Space (370301): 50ms windup + NoDamage + 857 speed + CC interrupt
	sp := kr.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(sp.Delayed) != 22 {
		t.Fatalf("expected 22 delayed phases for Space, got %d", len(sp.Delayed))
	}
	if !kr.IsMoveLocked(9999999999999) && kr.windupUntil <= 0 {
		t.Fatalf("expected Space 50ms move lock")
	}
	dCtx := &DelayedContext{PosX: ctx.PosX, PosY: ctx.PosY}
	if f := sp.Delayed[0].RunEx(dCtx); len(f.Fires) != 1 || !f.Fires[0].ThroughWalls || f.Fires[0].Speed != 857 || !f.Fires[0].SkipDirectDamage {
		t.Fatalf("unexpected Space launch: %+v", f)
	}
	if a := sp.Delayed[1].Run(); len(a.AreaHits) != 1 || !a.AreaHits[0].NoDamage {
		t.Fatalf("expected Space landing AOE NoDamage: %+v", a)
	}
	sp2 := kr.OnUseSkill(ctx, 2, 0, 800, 500)
	ccRes := kr.OnCCInterrupt(ctx)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != krSkillSpace {
		t.Fatalf("expected SkillStop on Space CC interrupt, got %+v", ccRes)
	}
	if canceled := sp2.Delayed[0].RunEx(dCtx); len(canceled.Fires) != 0 {
		t.Fatalf("expected CC-interrupted Space launch to be canceled, got %+v", canceled)
	}

	// 4. R (370401): 500ms RegisterNPC clone (IncomingDmgMult=2.0 for 370404) -> 8500ms 144px 1.035x explosion
	rRes := kr.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Delayed) != 2 {
		t.Fatalf("expected 2 delayed phases for R, got %d", len(rRes.Delayed))
	}
	cl := rRes.Delayed[0].Run()
	if len(cl.Objects) != 1 || cl.Objects[0].Template != krObjRClone || !cl.Objects[0].RegisterNPC || cl.Objects[0].ObjectKind != 5 || cl.Objects[0].IncomingDmgMult != 2.0 {
		t.Fatalf("unexpected R clone spawn: %+v", cl)
	}
	if ex := rRes.Delayed[1].Run(); len(ex.AreaHits) != 1 || ex.AreaHits[0].DamageMult != 1.035 {
		t.Fatalf("unexpected R clone explosion: %+v", ex)
	}
}
