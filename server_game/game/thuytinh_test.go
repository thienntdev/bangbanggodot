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

	// 1. Basic attack + 5-hit freeze (353205) + R shatter & reset
	basic := tt.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].School != "energy" {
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
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 0 || len(rRes.AreaHits) < 2 {
		t.Fatalf("expected R shatter + CD reset on frozen target, got %+v", rRes)
	}

	// 2. E (353201 <-> 353501) place & cancel wall
	eRes := tt.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes.Objects) != 1 || len(eRes.SlotSwaps) != 1 || eRes.SlotSwaps[0].SkillID != ttSkillECancel {
		t.Fatalf("unexpected E wall placement: %+v", eRes)
	}
	eCancel := tt.OnUseSkill(ctx, 1, 0, 700, 500)
	if !eCancel.BypassCooldown || len(eCancel.SlotSwaps) != 1 || eCancel.SlotSwaps[0].SkillID != ttSkillE {
		t.Fatalf("unexpected E wall cancel: %+v", eCancel)
	}

	// 3. Space (353301) -> 50ms -> vortex + 8 ticks
	sp := tt.OnUseSkill(ctx, 2, 0, 600, 500)
	spExec := sp.Delayed[0].Run()
	if len(spExec.Objects) != 1 || len(spExec.Delayed) != 8 {
		t.Fatalf("unexpected Space vortex: %+v", spExec)
	}
	spTick := spExec.Delayed[0].Run()
	if len(spTick.AreaHits) != 1 || spTick.AreaHits[0].DamageMult != 0.81 || spTick.HealSelfMaxPct <= 0 {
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
