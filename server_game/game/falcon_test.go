package game

import (
	"math"
	"testing"
	"time"
)

func newFalconTestContext() (*FalconBehavior, *ActorContext) {
	b := NewTankBehavior(flTankID)
	fl, ok := b.(*FalconBehavior)
	if !ok {
		panic("expected *FalconBehavior")
	}
	cfg := GetTankConfig(flTankID)
	ctx := &ActorContext{
		ActorID: 1002,
		TankID:  flTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	fl.OnSpawn(ctx)
	return fl, ctx
}

func TestFalconRegistration(t *testing.T) {
	b := NewTankBehavior(flTankID)
	if _, ok := b.(*FalconBehavior); !ok {
		t.Fatalf("expected *FalconBehavior for tank %d, got %T", flTankID, b)
	}
}

func TestFalconAmmoReloadAndPrecision(t *testing.T) {
	fl, ctx := newFalconTestContext()

	// Fire 4 basic shots -> 4th hit triggers precision buff 379113
	var hitRes ActionResult
	for i := 0; i < 4; i++ {
		fireRes := fl.OnUseSkill(ctx, 0, 0, 800, 500)
		if len(fireRes.Fires) != 1 || fireRes.MPGain != -10 {
			t.Fatalf("shot %d: expected fire with -10 MP, got %+v", i, fireRes)
		}
		hitRes = fl.OnBulletHit(ctx, flBasicAttack, 2001)
	}
	foundMax := false
	for _, b := range hitRes.Buffs {
		if b.TemplateID == flBuffPrecMax && !b.Remove {
			foundMax = true
		}
	}
	if !foundMax {
		t.Fatalf("expected 4th basic hit to grant precision buff %d, got %+v", flBuffPrecMax, hitRes.Buffs)
	}

	// Drain remaining 60 MP -> 10th shot triggers reload
	for i := 0; i < 6; i++ {
		fl.OnUseSkill(ctx, 0, 0, 800, 500)
	}
	// Next shot blocked while reloading
	blocked := fl.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(blocked.Fires) != 0 {
		t.Fatalf("expected shot blocked when MP < 10")
	}

	// Reload completes after 1000ms
	now := time.Now().UnixMilli()
	tickRes := fl.OnTick(ctx, now+1100)
	if tickRes.MPGain != 100 {
		t.Fatalf("expected reload to restore 100 MP, got %d", tickRes.MPGain)
	}
}

func TestFalconSkillEAndEnhancedShots(t *testing.T) {
	fl, ctx := newFalconTestContext()

	res := fl.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected E cooldown 6000ms, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 || res.Delayed[0].DelayMS != 450 {
		t.Fatalf("expected E 450ms dash reward delay, got %+v", res.Delayed)
	}
	reward := res.Delayed[0].Run()
	if len(reward.SlotSwaps) != 1 || reward.SlotSwaps[0].SkillID != flBasicEnh {
		t.Fatalf("expected slot 0 swap to %d, got %+v", flBasicEnh, reward.SlotSwaps)
	}

	// 5 enhanced shots with 50% lifesteal, 5th swaps back to 379100
	for i := 0; i < 5; i++ {
		s := fl.OnUseSkill(ctx, 0, 0, 800, 500)
		if len(s.Fires) != 1 || s.Fires[0].Template != flBasicEnh || math.Abs(s.Fires[0].Lifesteal-0.5) > 1e-6 {
			t.Fatalf("enhanced shot %d mismatch: %+v", i, s.Fires)
		}
		if i == 4 && (len(s.SlotSwaps) != 1 || s.SlotSwaps[0].SkillID != flBasicAttack) {
			t.Fatalf("expected 5th enhanced shot to restore %d, got %+v", flBasicAttack, s.SlotSwaps)
		}
	}
}

func TestFalconSpaceMarkExplosions(t *testing.T) {
	fl, ctx := newFalconTestContext()

	sp := fl.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Fires) != 1 || !sp.Fires[0].ThroughWalls || math.Abs(sp.Fires[0].DamageMult-1.57) > 1e-6 {
		t.Fatalf("unexpected Space fire: %+v", sp.Fires)
	}

	fl.OnBulletHit(ctx, flSkillSpace, 3001)
	expectedMults := []float64{0.75, 1.00, 1.25, 1.50}
	for i, exp := range expectedMults {
		h := fl.OnBulletHit(ctx, flBasicAttack, 3001)
		if len(h.Delayed) != 1 || h.Delayed[0].DelayMS != 400 {
			t.Fatalf("mark %d expected 400ms delayed explosion, got %+v", i, h.Delayed)
		}
		expRes := h.Delayed[0].Run()
		if len(expRes.AreaHits) != 1 || math.Abs(expRes.AreaHits[0].DamageMult-exp) > 1e-6 {
			t.Fatalf("mark %d expected mult %v, got %+v", i, exp, expRes.AreaHits)
		}
	}
}

func TestFalconSkillRRadar(t *testing.T) {
	fl, ctx := newFalconTestContext()

	r := fl.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Cooldowns) != 1 || r.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R cooldown 8000ms, got %+v", r.Cooldowns)
	}
	if len(r.Objects) != 1 || r.Objects[0].Template != flObjRadar || r.Objects[0].LifeMS != 5000 {
		t.Fatalf("expected radar object %d for 5000ms, got %+v", flObjRadar, r.Objects)
	}

	now := time.Now().UnixMilli()
	pulse := fl.OnTick(ctx, now+300)
	if len(pulse.AreaHits) != 1 || pulse.AreaHits[0].Radius != 192 {
		t.Fatalf("expected radar pulse 192px, got %+v", pulse.AreaHits)
	}
}
