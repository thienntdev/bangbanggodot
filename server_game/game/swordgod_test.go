package game

import "testing"

func TestSwordGodRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(sgTankID)
	sg, ok := beh.(*SwordGodBehavior)
	if !ok {
		t.Fatalf("expected *SwordGodBehavior for %d, got %T", sgTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  sgTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 920,
		TargetY: 500,
		Config:  GetTankConfig(sgTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	sg.OnSpawn(ctx)

	// Walk movement builds energy (+5 per 120px)
	sg.OnTick(ctx, 1000)
	ctxWalk := *ctx
	ctxWalk.PosX = 630
	gain := sg.OnTick(&ctxWalk, 1500)
	if gain.MPGain != 5 || sg.energy != 5 {
		t.Fatalf("expected +5 energy on 130px walk, got MPGain=%d energy=%d", gain.MPGain, sg.energy)
	}

	// 1. R (355401) cleanse +50 energy + 196px push
	rRes := sg.OnUseSkill(ctx, 10, 0, 700, 500)
	if !rRes.CleanseCC || rRes.MPGain != 50 || len(rRes.AreaHits) != 1 || !rRes.AreaHits[0].PushTargets {
		t.Fatalf("unexpected R result: %+v", rRes)
	}

	// 2. E (355201) consumes energy -> 50ms -> through-walls blade + OnBulletHit refund
	eRes := sg.OnUseSkill(ctx, 1, 0, 1000, 500)
	if eRes.MPGain >= 0 || sg.energy != 0 || len(eRes.Delayed) != 1 {
		t.Fatalf("expected E to consume movement energy, got %+v (energy=%d)", eRes, sg.energy)
	}
	eFire := eRes.Delayed[0].Run()
	if len(eFire.Fires) != 1 || !eFire.Fires[0].ThroughWalls || eFire.Fires[0].DamageMult <= 1.0 {
		t.Fatalf("unexpected E fire: %+v", eFire)
	}
	eHit := sg.OnBulletHit(ctx, sgSkillE, 202)
	if len(eHit.AreaHits) != 1 || len(eHit.Delayed) != 5 {
		t.Fatalf("unexpected E OnBulletHit: %+v", eHit)
	}
	if r1 := eHit.Delayed[0].Run(); r1.MPGain != 5 {
		t.Fatalf("expected +5 energy refund tick, got %+v", r1)
	}

	// 3. Space (355301) -> 1500ms -> 3x mark bonus + 15% missing HP true
	sp := sg.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 1200 || len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space lock: %+v", sp)
	}
	spExec := sp.Delayed[0].Run()
	if len(spExec.AreaHits) != 2 || spExec.AreaHits[0].MarkBonusMult != 3.0 || spExec.AreaHits[1].TargetMissingPct != 0.15 || spExec.AreaHits[1].School != "true" {
		t.Fatalf("unexpected Space delayed strike: %+v", spExec)
	}
}
