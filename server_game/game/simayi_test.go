package game

import "testing"

func TestSimayiRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(smyTankID)
	sm, ok := beh.(*SimayiBehavior)
	if !ok {
		t.Fatalf("expected *SimayiBehavior for %d, got %T", smyTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  smyTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(smyTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	sm.OnSpawn(ctx)

	// 1. Passive orb gain every 5000ms + OnKill grants 3 orbs
	if t1 := sm.OnTick(ctx, sm.lastOrbMS+5000); len(t1.SlotSwaps) != 1 || t1.SlotSwaps[0].SkillID != 373320 || sm.orbCount != 1 {
		t.Fatalf("expected 1 orb on 5000ms tick, got %+v (orbs=%d)", t1, sm.orbCount)
	}
	if k := sm.OnKill(ctx, 202); sm.orbCount != 3 || k.SlotSwaps[0].SkillID != 373340 {
		t.Fatalf("expected 3 orbs on kill, got %+v (orbs=%d)", k, sm.orbCount)
	}

	// 2. E (373201): 300ms burst 1.83x + spawns field orb (8000ms -> 96px 1.83x)
	eRes := sm.OnUseSkill(ctx, 1, 0, 700, 500)
	if sm.eCount != 2 || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	eCreate := eRes.Delayed[0].Run()
	if len(eCreate.AreaHits) != 1 || len(sm.fieldOrbs) != 1 {
		t.Fatalf("unexpected E orb creation: %+v (orbs=%d)", eCreate, len(sm.fieldOrbs))
	}

	// 3. Space launches 3 passive orbs + 1 field orb (4 total)
	sp := sm.OnUseSkill(ctx, 2, 202, 800, 500)
	if len(sp.Fires) != 2 || len(sp.Delayed) != 2 || sm.orbCount != 0 {
		t.Fatalf("expected 1+1 immediate fires and 2 delayed fires, got fires=%d delayed=%d orbs=%d", len(sp.Fires), len(sp.Delayed), sm.orbCount)
	}

	// 4. R (373401): cone 384px 45deg 1.83x + push
	rRes := sm.OnUseSkill(ctx, 10, 0, 800, 500)
	if sm.rCount != 1 || len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Shape != "cone" || !rRes.AreaHits[0].PushTargets {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
}
