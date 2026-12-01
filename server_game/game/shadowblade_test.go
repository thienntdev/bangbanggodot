package game

import (
	"math"
	"testing"
	"time"
)

func newShadowbladeTestContext() (*ShadowbladeBehavior, *ActorContext) {
	b := NewTankBehavior(sbTankID)
	sb, ok := b.(*ShadowbladeBehavior)
	if !ok {
		panic("expected *ShadowbladeBehavior")
	}
	cfg := GetTankConfig(sbTankID)
	ctx := &ActorContext{
		ActorID: 1008,
		TankID:  sbTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	sb.OnSpawn(ctx)
	return sb, ctx
}

func TestShadowbladeRegistration(t *testing.T) {
	b := NewTankBehavior(sbTankID)
	if _, ok := b.(*ShadowbladeBehavior); !ok {
		t.Fatalf("expected *ShadowbladeBehavior for tank %d, got %T", sbTankID, b)
	}
}

func TestShadowbladeEnergyFactorAndKill(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()

	// At 100 MP factor is 1.5
	f := sb.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(f.Fires) != 1 || math.Abs(f.Fires[0].DamageMult-1.5) > 1e-6 {
		t.Fatalf("expected 1.5x basic mult at 100 MP, got %+v", f.Fires)
	}

	// Drain 5 MP after 1000ms
	now := time.Now().UnixMilli()
	drain := sb.OnTick(ctx, now+1100)
	if drain.MPGain != -5 {
		t.Fatalf("expected -5 MP drain, got %d", drain.MPGain)
	}

	// Kill restores 15% MaxHP, +5 MP (capped at 100) and -15% CD on Space/R
	k := sb.OnKill(ctx, 2001)
	if math.Abs(k.HealSelfMaxPct-0.15) > 1e-6 || k.MPGain != 5 || len(k.CooldownPcts) != 2 {
		t.Fatalf("unexpected OnKill reward: %+v", k)
	}
}

func TestShadowbladeSkillEChargesAndEnhancedBasic(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()

	e1 := sb.OnUseSkill(ctx, 1, 0, 740, 500)
	if len(e1.Delayed) != 1 || e1.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected E 100ms windup, got %+v", e1.Delayed)
	}
	blink := e1.Delayed[0].Run()
	if len(blink.SlotSwaps) != 1 || blink.SlotSwaps[0].SkillID != sbBasicEnh {
		t.Fatalf("expected E to swap slot 0 to %d, got %+v", sbBasicEnh, blink.SlotSwaps)
	}

	enh := sb.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(enh.Fires) != 1 || enh.Fires[0].Template != sbBasicEnh || !enh.Fires[0].ThroughWalls {
		t.Fatalf("expected enhanced shot %d, got %+v", sbBasicEnh, enh.Fires)
	}
	hit := sb.OnBulletHit(ctx, sbBasicEnh, 2001)
	if len(hit.AreaHits) != 1 || hit.AreaHits[0].Radius != 96 || math.Abs(hit.AreaHits[0].DamageMult-1.97*1.5) > 1e-6 {
		t.Fatalf("unexpected enhanced hit blast: %+v", hit.AreaHits)
	}

	// Second E charge works, third is blocked until recharge
	e2 := sb.OnUseSkill(ctx, 1, 0, 740, 500)
	e3 := sb.OnUseSkill(ctx, 1, 0, 740, 500)
	if len(e2.Delayed) != 1 || len(e3.Delayed) != 0 {
		t.Fatalf("expected 2nd E charge to succeed and 3rd to be blocked")
	}
}

func TestShadowbladeSpaceAndR(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()

	sp := sb.OnUseSkill(ctx, 2, 0, 980, 500)
	if len(sp.Delayed) != 2 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected Space 500ms windup + arrival, got %+v", sp.Delayed)
	}
	land := sp.Delayed[1].Run()
	if len(land.AreaHits) != 1 || land.AreaHits[0].Radius != 216 || math.Abs(land.AreaHits[0].DamageMult-3.19*1.5) > 1e-6 {
		t.Fatalf("unexpected Space arrival blast: %+v", land.AreaHits)
	}

	r := sb.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r.AreaHits) != 1 || r.AreaHits[0].Radius != 216 || math.Abs(r.AreaHits[0].DamageMult-1.5*1.5) > 1e-6 {
		t.Fatalf("unexpected R hit: %+v", r.AreaHits)
	}
}
