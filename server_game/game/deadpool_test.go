package game

import "testing"

func TestDeadpoolRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(dpTankID)
	dp, ok := beh.(*DeadpoolBehavior)
	if !ok {
		t.Fatalf("expected *DeadpoolBehavior for %d, got %T", dpTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  dpTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(dpTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	dp.OnSpawn(ctx)

	// 1. Basic attack (344100)
	basic := dp.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != dpBasicAttack || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic {
		t.Fatalf("unexpected basic attack result: %+v", basic)
	}

	// 2. E1 (344201) through-walls projectile + OnBulletHit mark -> E2 (344202)
	e1 := dp.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Fires) != 1 || e1.Fires[0].Template != dpSkillE1 || !e1.Fires[0].ThroughWalls || e1.Fires[0].DamageMult != 1.85 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	hit := dp.OnBulletHit(ctx, dpSkillE1, 202)
	if len(hit.SlotSwaps) != 1 || hit.SlotSwaps[0].SkillID != dpSkillE2 || len(hit.Buffs) != 2 {
		t.Fatalf("unexpected E1 hit result: %+v", hit)
	}
	e2 := dp.OnUseSkill(ctx, 1, 202, 700, 500)
	if !e2.BypassCooldown || !e2.BypassMPCost || len(e2.Delayed) != 1 || e2.Delayed[0].DelayMS != 50 {
		t.Fatalf("unexpected E2 windup result: %+v", e2)
	}
	e2Exec := e2.Delayed[0].Run()
	if len(e2Exec.AreaHits) != 1 || e2Exec.AreaHits[0].TargetID != 202 || e2Exec.AreaHits[0].TargetMissingPct != 0.25 || e2Exec.AreaHits[0].School != "true" {
		t.Fatalf("unexpected E2 delayed exec: %+v", e2Exec)
	}
	if len(e2Exec.SlotSwaps) != 1 || e2Exec.SlotSwaps[0].SkillID != dpSkillE1 {
		t.Fatalf("expected E slot swap back to 344201, got %+v", e2Exec.SlotSwaps)
	}

	// 3. Space (344301) knockback + wall slam
	ctxWall := *ctx
	ctxWall.Walls = []WallRect{{Left: 700, Top: 400, Right: 800, Bottom: 600}}
	sp := dp.OnUseSkill(&ctxWall, 2, 202, 620, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].DamageMult != 3.58 || !sp.AreaHits[0].PushTargets || sp.AreaHits[0].PushSpeed != 720 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	if len(sp.Delayed) != 2 {
		t.Fatalf("expected 2 delayed Space checks (collide + wall slam), got %d", len(sp.Delayed))
	}
	wallHit := sp.Delayed[1].Run()
	if len(wallHit.AreaHits) != 1 || wallHit.AreaHits[0].DamageMult != 2.5 || wallHit.AreaHits[0].TargetID != 202 {
		t.Fatalf("unexpected Space wall slam: %+v", wallHit)
	}

	// 4. R (344101) + death rescue + rebirth return
	rRes := dp.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.Buffs) != 1 || rRes.Buffs[0].TemplateID != dpBuffRescueWindow {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	ctxRescue := *ctx
	ctxRescue.Rescued = true
	rescue := dp.OnTakeDamage(&ctxRescue, 202, 5000, true)
	if rescue.ImmuneMS != 1000 || !rescue.CleanseCC || len(rescue.Delayed) != 1 || rescue.Delayed[0].DelayMS != 1000 {
		t.Fatalf("unexpected death rescue trigger: %+v", rescue)
	}
	ret := rescue.Delayed[0].Run()
	if ret.HealSelfMaxPct != 0.50 || len(ret.Objects) != 1 || ret.Objects[0].Template != dpObjRebirth {
		t.Fatalf("unexpected rebirth return result: %+v", ret)
	}

	// 5. Skin 10618 translation
	if got := TranslateSkinSkill(10618, dpSkillE1); got != 450201 {
		t.Fatalf("expected skin 10618 E1 -> 450201, got %d", got)
	}
}

func TestDeadpoolCheckDeathRescueLocked(t *testing.T) {
	st := &MemberState{
		HP:    0,
		MaxHP: 3250,
		Alive: true,
		ActiveBuffs: map[uint32]ActiveBuff{
			1: {TemplateID: dpBuffRescueWindow, InstID: 1, EffectType: BuffEffectRescue},
		},
	}
	var tickRes TickResult
	if !checkDeathRescueLocked(st, 101, 1000, &tickRes) {
		t.Fatal("expected checkDeathRescueLocked to rescue actor with BuffEffectRescue")
	}
	if st.HP != 1 || !st.Alive {
		t.Fatalf("expected HP=1 and Alive=true, got HP=%d Alive=%v", st.HP, st.Alive)
	}
	if len(tickRes.Buffs) != 1 || !tickRes.Buffs[0].Remove || len(tickRes.HpChanges) != 1 || tickRes.HpChanges[0].HP != 1 {
		t.Fatalf("unexpected TickResult after rescue: %+v", tickRes)
	}
}
