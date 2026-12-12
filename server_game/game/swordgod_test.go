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

	// 1. R (355401) cleanse +50 energy + 196px ExactCenter radial push
	rRes := sg.OnUseSkill(ctx, 10, 0, 700, 500)
	if !rRes.CleanseCC || rRes.MPGain != 50 || len(rRes.AreaHits) != 1 || !rRes.AreaHits[0].ExactCenter || !rRes.AreaHits[0].PushTargets || !rRes.AreaHits[0].PushRadial {
		t.Fatalf("unexpected R result: %+v", rRes)
	}

	// 2. E (355201) consumes energy -> 50ms -> SkipDirectDamage SkipStructures blade + OnBulletHit IgnoreArmor + 355204 refund
	ctx.PhysAttack = 245
	ctx.CDRPct = 0.20
	eRes := sg.OnUseSkill(ctx, 1, 0, 1000, 500)
	if eRes.MPGain >= 0 || sg.energy != 0 || len(eRes.Delayed) != 1 || !eRes.Cooldowns[0].ExactCooldown || sg.eRechargeMS != 4800 {
		t.Fatalf("expected E to consume movement energy + ExactCooldown + 4800ms CDR recharge, got %+v (energy=%d, recharge=%d)", eRes, sg.energy, sg.eRechargeMS)
	}
	eFire := eRes.Delayed[0].RunEx(nil)
	if len(eFire.Fires) != 1 || !eFire.Fires[0].ThroughWalls || !eFire.Fires[0].SkipDirectDamage || !eFire.Fires[0].SkipStructures {
		t.Fatalf("unexpected E fire: %+v", eFire)
	}
	eHit := sg.OnBulletHit(ctx, sgSkillE, 202)
	if len(eHit.AreaHits) != 1 || !eHit.AreaHits[0].IgnoreArmor || eHit.AreaHits[0].RawOverride <= 0 || eHit.AreaHits[0].OnAreaHitHPLoss == nil {
		t.Fatalf("unexpected E OnBulletHit (expected IgnoreArmor + OnAreaHitHPLoss): %+v", eHit)
	}
	if noRef := eHit.AreaHits[0].OnAreaHitHPLoss(0); noRef.HasEffects() {
		t.Fatalf("expected no refund on 0 HP loss, got %+v", noRef)
	}
	refRes := eHit.AreaHits[0].OnAreaHitHPLoss(1)
	if len(refRes.Buffs) != 1 || refRes.Buffs[0].TemplateID != sgBuffERefund || len(refRes.Delayed) != 5 {
		t.Fatalf("expected 355204 refund + 5 ticks on HP loss, got %+v", refRes)
	}
	if r1 := refRes.Delayed[0].Run(); r1.MPGain != 5 {
		t.Fatalf("expected +5 energy refund tick, got %+v", r1)
	}

	// 3. Space (355301) -> 1200px ExactCenter SkipNPCs NoDamage lock -> 1490ms -> 3x mark bonus + 15% missing HP true (omitted when missing==0)
	sp := sg.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 1200 || !sp.AreaHits[0].ExactCenter || !sp.AreaHits[0].SkipNPCs || !sp.AreaHits[0].NoDamage || len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 1490 {
		t.Fatalf("unexpected Space lock: %+v", sp)
	}
	lockRes := sp.AreaHits[0].OnAreaHitTargets([]uint32{202})
	if len(lockRes.Buffs) != 1 || lockRes.Buffs[0].TemplateID != sgBuffSpLock {
		t.Fatalf("expected 355301 lock buff on 202, got %+v", lockRes.Buffs)
	}
	spExec := sp.Delayed[0].RunEx(&DelayedContext{
		Actors: []ActorPosSnapshot{{ID: 202, Alive: true, HP: 1000, MaxHP: 2000}},
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return tid == 202 && (bid == sgBuffSpLock || bid == sgBuffEMark)
		},
	})
	if len(spExec.AreaHits) != 2 || spExec.AreaHits[0].RawOverride <= 700 || spExec.AreaHits[1].RawOverride != 150 || spExec.AreaHits[1].School != "true" {
		t.Fatalf("unexpected Space delayed strike: %+v", spExec)
	}
	// Re-lock and test full-HP target (missing == 0 -> only 1 physical AreaHit, no phantom true-damage AreaHit)
	spFull := sg.OnUseSkill(ctx, 2, 0, 500, 500)
	_ = spFull.AreaHits[0].OnAreaHitTargets([]uint32{202})
	spFullExec := spFull.Delayed[0].RunEx(&DelayedContext{
		Actors: []ActorPosSnapshot{{ID: 202, Alive: true, HP: 2000, MaxHP: 2000}},
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return tid == 202 && bid == sgBuffSpLock
		},
	})
	if len(spFullExec.AreaHits) != 1 {
		t.Fatalf("expected only 1 AreaHit (no true damage) when missing==0, got %+v", spFullExec.AreaHits)
	}
}
