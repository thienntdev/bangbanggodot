package game

import "testing"

func TestAthenaRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(athTankID)
	ath, ok := beh.(*AthenaBehavior)
	if !ok {
		t.Fatalf("expected *AthenaBehavior for %d, got %T", athTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  athTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(athTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ath.OnSpawn(ctx)

	// 1. OnTick +10 MP every 3000ms
	if tick := ath.OnTick(ctx, ath.lastMPMS+3000); tick.MPGain != 10 {
		t.Fatalf("expected +10 MP on 3000ms tick, got %+v", tick)
	}

	// 2. Basic attack (359100)
	bRes := ath.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Template != athBasicAttack || bRes.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic attack: %+v", bRes)
	}

	// 3. E (359201): 50ms windup -> cleanse + 30% shield + passive HoT
	eRes := ath.OnUseSkill(ctx, 1, 101, 500, 500)
	if len(eRes.Delayed) != 1 {
		t.Fatalf("expected 1 delayed windup for E, got %d", len(eRes.Delayed))
	}
	eExec := eRes.Delayed[0].Run()
	if !eExec.CleanseCC || len(eExec.Shields) != 1 || eExec.Shields[0].MaxHPPct != 0.30 || len(eExec.Delayed) != 5 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}

	// 4. Space (359301): 359301/359302 buffs + 3000ms 30% MaxHP heal + passive
	spRes := ath.OnUseSkill(ctx, 2, 101, 500, 500)
	if len(spRes.Buffs) < 2 || len(spRes.Delayed) != 6 {
		t.Fatalf("unexpected Space result: %+v", spRes)
	}
	if spHeal := spRes.Delayed[0].Run(); spHeal.HealSelfMaxPct != 0.30 {
		t.Fatalf("expected 30%% MaxHP delayed heal, got %+v", spHeal)
	}

	// 5. R (359401): consumes 1 of 3 charges, 1000ms -> 359701 + 1.76x energy + 15% missing HP true
	rRes := ath.OnUseSkill(ctx, 10, 202, 700, 500)
	if ath.rCount != 2 || len(rRes.Delayed) != 6 {
		t.Fatalf("unexpected R result (rCount=%d): %+v", ath.rCount, rRes)
	}
	rExec := rRes.Delayed[0].Run()
	if len(rExec.Objects) != 1 || rExec.Objects[0].Template != athObjRZone || len(rExec.AreaHits) != 2 || rExec.AreaHits[0].DamageMult != 1.76 || rExec.AreaHits[1].TargetMissingPct != 0.15 {
		t.Fatalf("unexpected R delayed explosion: %+v", rExec)
	}
}
