package game

import "testing"

func TestThuyTinhRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(ttTankID)
	tt, ok := beh.(*ThuyTinhBehavior)
	if !ok {
		t.Fatalf("expected *ThuyTinhBehavior for %d, got %T", ttTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  ttTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(ttTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	tt.OnSpawn(ctx)

	// Passive spawn buff
	tick := tt.OnTick(ctx, 1000)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != ttPassiveID {
		t.Fatalf("expected passive 353111 on first tick, got %+v", tick.Buffs)
	}

	// 1. Basic attack (ExactCooldown) + 5-hit freeze (353205) + R shatter & reset only for targets inside 192px
	ctx.FireIntervalMS = 560
	ctx.EnergyAttack = 237
	basic := tt.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 || !basic.Cooldowns[0].ExactCooldown || basic.Fires[0].DestX != 980 || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}
	for i := 0; i < 4; i++ {
		tt.OnBulletHit(ctx, ttBasicAttack, 202)
	}
	frz := tt.OnBulletHit(ctx, ttBasicAttack, 202)
	if len(frz.Buffs) < 3 || frz.Buffs[len(frz.Buffs)-1].TemplateID != ttBuffFrozen {
		t.Fatalf("expected 5th hit to freeze target (353205), got %+v", frz.Buffs)
	}

	rRes := tt.OnUseSkill(ctx, 10, 0, 600, 500)
	if len(rRes.AreaHits) != 1 || !rRes.AreaHits[0].ExactCenter || rRes.AreaHits[0].OnAreaHitTargets == nil {
		t.Fatalf("expected R 192px ExactCenter + OnAreaHitTargets, got %+v", rRes.AreaHits)
	}
	shatter := rRes.AreaHits[0].OnAreaHitTargets([]uint32{202})
	if len(shatter.Cooldowns) != 1 || shatter.Cooldowns[0].CooldownMS != 0 || !shatter.Cooldowns[0].ExactCooldown || len(shatter.AreaHits) != 1 {
		t.Fatalf("expected single combined R shatter + CD reset on frozen target 202, got %+v", shatter)
	}

	// 2. E (353201 <-> 353501) place 9 wall blocks + 1 prop, centered 216x72 ExactCenter rect, & cancel wall
	eRes := tt.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes.Objects) != 10 || len(eRes.SlotSwaps) != 1 || eRes.SlotSwaps[0].SkillID != ttSkillECancel || !eRes.SlotSwaps[0].KeepServerCooldown || !eRes.AreaHits[0].ExactCenter || eRes.AreaHits[0].HalfWidth != 108 {
		t.Fatalf("unexpected E wall placement: %+v", eRes)
	}
	eCancel := tt.OnUseSkill(ctx, 1, 0, 700, 500)
	if !eCancel.BypassCooldown || len(eCancel.SlotSwaps) != 1 || eCancel.SlotSwaps[0].SkillID != ttSkillE || !eCancel.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected E wall cancel: %+v", eCancel)
	}

	// 3. Space (353301) -> 50ms -> SkipDirectDamage ExplodeOnExpire orb -> OnBulletHit vortex + 8 ticks
	sp := tt.OnUseSkill(ctx, 2, 0, 600, 500)
	if !tt.IsMoveLocked(tt.readyUntilMS - 10) {
		t.Fatalf("expected IsMoveLocked during 50ms Space windup")
	}
	spExec := sp.Delayed[0].RunEx(nil)
	if len(spExec.Fires) != 1 || !spExec.Fires[0].IgnoreActors || !spExec.Fires[0].SkipDirectDamage || !spExec.Fires[0].ExplodeOnExpire || spExec.Fires[0].LifeMS != 700 {
		t.Fatalf("unexpected Space orb fire: %+v", spExec)
	}
	ctx.TargetX, ctx.TargetY = 600, 500
	vortex := tt.OnBulletHit(ctx, ttSkillSpace, 0)
	if len(vortex.Objects) != 1 || len(vortex.Delayed) != 8 || !vortex.Delayed[0].RunEvenDead {
		t.Fatalf("unexpected Space vortex: %+v", vortex)
	}
	spTick := vortex.Delayed[0].RunEx(nil)
	if len(spTick.AreaHits) != 1 || !spTick.AreaHits[0].ExactCenter || !spTick.AreaHits[0].Periodic || spTick.AreaHits[0].DamageMult != 0.81 || spTick.HealSelfMaxPct <= 0 {
		t.Fatalf("unexpected Space tick: %+v", spTick)
	}

	// 4. Passive ice rescue
	ctxRescue := *ctx
	ctxRescue.Rescued = true
	ice := tt.OnTakeDamage(&ctxRescue, 202, 5000, true)
	if ice.ImmuneMS != 2000 || !ice.CleanseCC || len(ice.Delayed) != 4 {
		t.Fatalf("unexpected passive ice rescue: %+v", ice)
	}
	iceEnd := ice.Delayed[3].Run()
	if iceEnd.HealSelfMaxPct != 0.0375 || len(iceEnd.Buffs) == 0 {
		t.Fatalf("unexpected ice end tick: %+v", iceEnd)
	}

	// 5. Skin 10651 translation
	if got := TranslateSkinSkill(10651, ttSkillE); got != 477201 {
		t.Fatalf("expected skin 10651 E -> 477201, got %d", got)
	}
}
