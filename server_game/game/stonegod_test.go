package game

import (
	"math"
	"testing"
	"time"
)

func newStoneGodTestContext() (*StoneGodBehavior, *ActorContext) {
	b := NewTankBehavior(stoneTankID)
	sg, ok := b.(*StoneGodBehavior)
	if !ok {
		panic("expected *StoneGodBehavior")
	}
	cfg := GetTankConfig(stoneTankID)
	ctx := &ActorContext{
		ActorID: 1009,
		TankID:  stoneTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	sg.OnSpawn(ctx)
	return sg, ctx
}

func TestStoneGodRegistrationAndPassiveShield(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	now := time.Now().UnixMilli()
	tickRes := sg.OnTick(ctx, now+3100)
	if len(tickRes.Shields) != 1 || math.Abs(tickRes.Shields[0].MaxHPPct-0.05) > 1e-6 {
		t.Fatalf("expected 5%% MaxHP periodic shield, got %+v", tickRes.Shields)
	}
}

func TestStoneGodSkillEBurrowAndEmerge(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	e1 := sg.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != stoneSkillE2 {
		t.Fatalf("expected E1 to swap slot 1 to %d, got %+v", stoneSkillE2, e1.SlotSwaps)
	}
	if len(e1.Shields) != 1 || math.Abs(e1.Shields[0].MaxHPPct-0.05) > 1e-6 {
		t.Fatalf("expected E1 5%% MaxHP shield, got %+v", e1.Shields)
	}

	// Simulate >= 1000ms into burrow and cast E2
	now := time.Now().UnixMilli()
	sg.mu.Lock()
	sg.burrowBegin = now - 1200
	sg.burrowPhaseEnd = now + 1800
	sg.mu.Unlock()

	e2 := sg.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e2.Delayed) != 1 || e2.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected E2 500ms emerge delay, got %+v", e2.Delayed)
	}
	emerge := e2.Delayed[0].Run()
	if len(emerge.AreaHits) != 1 || emerge.AreaHits[0].Radius != 168 || math.Abs(emerge.AreaHits[0].DamageMult-1.62) > 1e-6 {
		t.Fatalf("unexpected E2 emerge blast: %+v", emerge.AreaHits)
	}
}

func TestStoneGodSkillSpace(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	sp := sg.OnUseSkill(ctx, 2, 0, 980, 500)
	if len(sp.Cooldowns) != 1 || sp.Cooldowns[0].CooldownMS != 30000 {
		t.Fatalf("expected Space cooldown 30000ms, got %+v", sp.Cooldowns)
	}
	if len(sp.Delayed) != 2 || sp.Delayed[0].DelayMS != 300 {
		t.Fatalf("expected Space 300ms windup + dash, got %+v", sp.Delayed)
	}
	land := sp.Delayed[1].Run()
	if len(land.Shields) != 1 || math.Abs(land.Shields[0].MaxHPPct-0.20) > 1e-6 {
		t.Fatalf("expected Space 20%% MaxHP shield, got %+v", land.Shields)
	}
	if len(land.AreaHits) != 1 || math.Abs(land.AreaHits[0].DamageMult-2.24) > 1e-6 {
		t.Fatalf("expected Space 2.24x damage, got %+v", land.AreaHits)
	}
}

func TestStoneGodSkillRStormAndFiveSlabs(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	r1 := sg.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r1.Cooldowns) != 1 || r1.Cooldowns[0].CooldownMS != 5000 {
		t.Fatalf("expected R1 cooldown 5000ms, got %+v", r1.Cooldowns)
	}

	// Simulate 5 storm hits
	now := time.Now().UnixMilli()
	var unlock ActionResult
	for i := 0; i < 5; i++ {
		tRes := sg.OnTick(ctx, now+int64(500*(i+1))+50)
		if len(tRes.AreaHits) > 0 && tRes.AreaHits[0].OnAreaHit != nil {
			unlock = tRes.AreaHits[0].OnAreaHit(1)
		}
	}
	if len(unlock.SlotSwaps) != 1 || unlock.SlotSwaps[0].SkillID != stoneSkillR2 {
		t.Fatalf("expected 5 storm hits to unlock %d, got %+v", stoneSkillR2, unlock.SlotSwaps)
	}

	// Cast R2 -> 5 piercing slabs after 150ms
	r2 := sg.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r2.Delayed) != 1 || r2.Delayed[0].DelayMS != 150 {
		t.Fatalf("expected R2 150ms windup, got %+v", r2.Delayed)
	}
	slabs := r2.Delayed[0].Run()
	if len(slabs.Fires) != 5 || math.Abs(slabs.Fires[0].DamageMult-2.08) > 1e-6 || !slabs.Fires[0].ThroughWalls || !slabs.Fires[0].Piercing {
		t.Fatalf("expected 5 piercing slabs at 2.08x, got %+v", slabs.Fires)
	}
}
