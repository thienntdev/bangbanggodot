package game

import "testing"

func TestNatsuRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(ntTankID)
	nt, ok := beh.(*NatsuBehavior)
	if !ok {
		t.Fatalf("expected *NatsuBehavior for %d, got %T", ntTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  ntTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(ntTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	nt.OnSpawn(ctx)

	// 1. E normal (365201): 100ms -> rect 480px 1.28x (stack 1)
	eRes := nt.OnUseSkill(ctx, 1, 0, 900, 500)
	eExec := eRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(eExec.AreaHits) != 1 || eExec.AreaHits[0].Shape != "rect" || eExec.AreaHits[0].DamageMult != 1.28 || nt.powerStacks != 1 {
		t.Fatalf("unexpected normal E: %+v (stacks=%d)", eExec, nt.powerStacks)
	}

	// 2. R normal (365301): dash 336px + 192px 1.76x (stack 2)
	rRes := nt.OnUseSkill(ctx, 10, 0, 800, 500)
	rExec := rRes.Delayed[0].RunEx(&DelayedContext{PosX: 800, PosY: 500})
	if len(rRes.Moves) != 1 || rRes.Moves[0].MoveType != 3 || rExec.AreaHits[0].DamageMult != 1.76 || nt.powerStacks != 2 {
		t.Fatalf("unexpected normal R: %+v (stacks=%d)", rExec, nt.powerStacks)
	}

	// 3. Space (365401): swaps E & R to enhanced + 16 aura ticks (stack 3)
	spRes := nt.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spRes.SlotSwaps) != 2 || len(spRes.Delayed) != 17 || nt.powerStacks != 3 {
		t.Fatalf("unexpected Space: %+v (stacks=%d)", spRes, nt.powerStacks)
	}
	tick1 := spRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if tick1.HealSelfMissingPct != 0.03 || len(tick1.AreaHits) != 2 {
		t.Fatalf("unexpected Space aura tick: %+v", tick1)
	}

	// 4. Enhanced E (365501) on 3rd stack resets stacks & reduces CD by 6000ms -> 0ms
	eeRes := nt.OnUseSkill(ctx, 1, 0, 900, 500)
	if eeRes.Cooldowns[0].CooldownMS != 0 || nt.powerStacks != 0 {
		t.Fatalf("expected 3-stack CD reduction to 0ms, got cd=%d stacks=%d", eeRes.Cooldowns[0].CooldownMS, nt.powerStacks)
	}
	eeExec := eeRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if eeExec.AreaHits[0].Shape != "cone" || eeExec.AreaHits[0].DamageMult != 1.66 || eeExec.AreaHits[0].Lifesteal != 0.30 {
		t.Fatalf("unexpected enhanced E: %+v", eeExec)
	}

	// 5. Enhanced R (365601): 240px 2.29x + 6% pre-hit missing HP true
	erRes := nt.OnUseSkill(ctx, 10, 0, 800, 500)
	erExec := erRes.Delayed[0].RunEx(&DelayedContext{PosX: 800, PosY: 500})
	if len(erExec.AreaHits) != 1 || erExec.AreaHits[0].DamageMult != 2.29 || erExec.AreaHits[0].ExtraTrueMissingPct != 0.06 {
		t.Fatalf("unexpected enhanced R: %+v", erExec)
	}
}
