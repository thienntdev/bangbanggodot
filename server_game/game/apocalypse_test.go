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

	// Basic attack consumes reload -> 2 extra burst shots at +100ms/+200ms, emits Slot 0 cooldown, fixed 580px range
	ctx.FireIntervalMS = 300
	basic := ap.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 || basic.Cooldowns[0].CooldownMS != 300 || !basic.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected SlotNo 0 CooldownMS=300 ExactCooldown=true, got %+v", basic.Cooldowns)
	}
	if len(basic.Fires) != 1 || basic.Fires[0].DamageMult != 1.5 || basic.Fires[0].DestX != 1080 || len(basic.Delayed) != 2 {
		t.Fatalf("expected 1.5x basic aimed to 1080 + 2 delayed burst shots, got %+v", basic)
	}

	// SlotOnCD guard prevents mutating windup/burst state
	ctx.SlotOnCD = true
	if cdBlocked := ap.OnUseSkill(ctx, 1, 0, 800, 500); cdBlocked.HasEffects() || ap.readySkill != 0 {
		t.Fatalf("expected SlotOnCD to reject cast without mutating readySkill, got %+v", cdBlocked)
	}
	ctx.SlotOnCD = false

	// E (346201) -> 100ms windup (move-locked) -> rect 480x72 (HalfWidth 36, ExactCenter) + speed buff + 2 bursts (no 346201 slow on E)
	eRes := ap.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected 100ms E windup, got %+v", eRes)
	}
	if !ap.IsMoveLocked(ap.readyUntilMS - 10) {
		t.Fatalf("expected IsMoveLocked during 100ms windup")
	}
	eExec := eRes.Delayed[0].RunEx(nil)
	if len(eExec.AreaHits) != 1 || eExec.AreaHits[0].Shape != "rect" || eExec.AreaHits[0].Radius != 480 || eExec.AreaHits[0].HalfWidth != 36 || !eExec.AreaHits[0].ExactCenter || eExec.AreaHits[0].DamageMult != 1.5 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}
	for _, b := range eExec.AreaHits[0].OnHitBuffs {
		if b == apBuffESlow {
			t.Fatalf("E should not apply 346201 slow, got %+v", eExec.AreaHits[0].OnHitBuffs)
		}
	}

	// Space (346301) -> 100ms windup -> through-wall SkipDirectDamage missile (fixed 840px) + distance explosion (2.03 + 3.15*ratio)
	spRes := ap.OnUseSkill(ctx, 2, 0, 1000, 500)
	spExec := spRes.Delayed[0].RunEx(nil)
	if len(spExec.Fires) != 1 || !spExec.Fires[0].ThroughWalls || !spExec.Fires[0].SkipDirectDamage || spExec.Fires[0].DestX != 1340 {
		t.Fatalf("unexpected Space exec: %+v", spExec)
	}
	ctx.HitX, ctx.HitY = 920, 500
	spHit := ap.OnBulletHit(ctx, apSkillSpace, 202)
	expectedMult := 2.03 + 3.15*(420.0/840.0)
	if len(spHit.Objects) != 1 || spHit.Objects[0].Template != apObjSpaceExpl || len(spHit.AreaHits) != 1 || !spHit.AreaHits[0].ExactCenter || spHit.AreaHits[0].DamageMult < expectedMult-0.01 {
		t.Fatalf("unexpected Space hit explosion: %+v (want mult ~%.3f)", spHit, expectedMult)
	}

	// R (346401) -> 100ms windup -> NoDamage radial cone push + 5 pellets sharing VolleyBudget (2.5 * PhysAttack)
	ctx.PhysAttack = 400
	rRes := ap.OnUseSkill(ctx, 10, 0, 900, 500)
	rExec := rRes.Delayed[0].RunEx(nil)
	if len(rExec.AreaHits) != 1 || !rExec.AreaHits[0].NoDamage || !rExec.AreaHits[0].ExactCenter || !rExec.AreaHits[0].PushTargets || !rExec.AreaHits[0].PushRadial || rExec.AreaHits[0].PushDist != 240 || len(rExec.Fires) != 5 || rExec.Fires[0].Budget == nil || rExec.Fires[0].Budget.MaxRaw != 1000 {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}

	// Passive OnTakeDamage: does NOT trigger when HP >= 50% or Killed=true; triggers CleanseCC + 10% + 346112 HoT (no duplicate Delayed ticks)
	ctx.MaxHP = 2375
	ctx.HP = 1500
	ctx.HPLoss = 100
	ctx.HasHPLoss = true
	if highHP := ap.OnTakeDamage(ctx, 202, 100, true); highHP.HasEffects() {
		t.Fatalf("expected no passive proc at HP >= 50%%, got %+v", highHP)
	}
	ctx.HP = 0
	ctx.Killed = true
	if deadRes := ap.OnTakeDamage(ctx, 202, 500, true); deadRes.HasEffects() {
		t.Fatalf("expected no passive proc when Killed=true, got %+v", deadRes)
	}
	ctx.Killed = false
	ctx.HP = 900
	dmgRes := ap.OnTakeDamage(ctx, 202, 500, true)
	if !dmgRes.CleanseCC || dmgRes.HealSelfMaxPct != 0.10 || len(dmgRes.Delayed) != 0 {
		t.Fatalf("unexpected passive damage proc: %+v", dmgRes)
	}
}
