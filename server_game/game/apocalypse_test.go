package game

import "testing"

func TestApocalypseRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(apTankID)
	ap, ok := beh.(*ApocalypseBehavior)
	if !ok {
		t.Fatalf("expected *ApocalypseBehavior for %d, got %T", apTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  apTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 920,
		TargetY: 500,
		Config:  GetTankConfig(apTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ap.OnSpawn(ctx)

	// Passive spawn buffs + reload at +3000ms
	t0 := ap.OnTick(ctx, 1000)
	if len(t0.Buffs) != 3 {
		t.Fatalf("expected 3 spawn passive buffs, got %+v", t0.Buffs)
	}
	tReload := ap.OnTick(ctx, ap.nextReloadMS+10)
	if len(tReload.Buffs) != 1 || tReload.Buffs[0].TemplateID != apBuffReload {
		t.Fatalf("expected reload buff 346121, got %+v", tReload.Buffs)
	}

	// Basic attack consumes reload -> 2 extra burst shots at +100ms/+200ms
	basic := ap.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].DamageMult != 1.5 || len(basic.Delayed) != 2 {
		t.Fatalf("expected 1.5x basic + 2 delayed burst shots, got %+v", basic)
	}

	// E (346201) -> 100ms windup -> rect 480x72 + speed buff + 2 bursts
	eRes := ap.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected 100ms E windup, got %+v", eRes)
	}
	eExec := eRes.Delayed[0].Run()
	if len(eExec.AreaHits) != 1 || eExec.AreaHits[0].Shape != "rect" || eExec.AreaHits[0].Radius != 480 || eExec.AreaHits[0].DamageMult != 1.5 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}

	// Space (346301) -> 100ms windup -> through-wall missile + distance explosion
	spRes := ap.OnUseSkill(ctx, 2, 0, 1000, 500)
	spExec := spRes.Delayed[0].Run()
	if len(spExec.Fires) != 1 || !spExec.Fires[0].ThroughWalls || spExec.Fires[0].DamageMult != 2.03 {
		t.Fatalf("unexpected Space exec: %+v", spExec)
	}
	spHit := ap.OnBulletHit(ctx, apSkillSpace, 202)
	if len(spHit.Objects) != 1 || spHit.Objects[0].Template != apObjSpaceExpl || len(spHit.AreaHits) != 1 || spHit.AreaHits[0].DamageMult <= 1.5 {
		t.Fatalf("unexpected Space hit explosion: %+v", spHit)
	}

	// R (346401) -> 100ms windup -> cone push + 5 pellets sharing VolleyBudget
	rRes := ap.OnUseSkill(ctx, 10, 0, 900, 500)
	rExec := rRes.Delayed[0].Run()
	if len(rExec.AreaHits) != 1 || !rExec.AreaHits[0].PushTargets || len(rExec.Fires) != 5 || rExec.Fires[0].Budget == nil {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}

	// Passive OnTakeDamage -> cleanse + 10% + 5 ticks of 4%
	dmgRes := ap.OnTakeDamage(ctx, 202, 500, true)
	if !dmgRes.CleanseCC || dmgRes.HealSelfMaxPct != 0.10 || len(dmgRes.Delayed) != 5 {
		t.Fatalf("unexpected passive damage proc: %+v", dmgRes)
	}
}
