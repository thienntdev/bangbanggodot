package game

import (
	"math"
	"testing"
	"time"
)

func newHikariTestContext() (*HikariBehavior, *ActorContext) {
	b := NewTankBehavior(hkTankID)
	hk, ok := b.(*HikariBehavior)
	if !ok {
		panic("expected *HikariBehavior")
	}
	cfg := GetTankConfig(hkTankID)
	ctx := &ActorContext{
		ActorID: 1007,
		TankID:  hkTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	hk.OnSpawn(ctx)
	return hk, ctx
}

func TestHikariRegistration(t *testing.T) {
	b := NewTankBehavior(hkTankID)
	if _, ok := b.(*HikariBehavior); !ok {
		t.Fatalf("expected *HikariBehavior for tank %d, got %T", hkTankID, b)
	}
}

func TestHikariSkillEChargesAndImpact(t *testing.T) {
	hk, ctx := newHikariTestContext()

	e1 := hk.OnUseSkill(ctx, 1, 0, 800, 500)
	e2 := hk.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e1.Fires) != 1 || !e1.Fires[0].ThroughWalls || len(e2.Fires) != 1 {
		t.Fatalf("expected 2 E charges with ThroughWalls")
	}
	e3 := hk.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e3.Fires) != 0 {
		t.Fatalf("expected 3rd E cast blocked when out of charges")
	}

	hit := hk.OnBulletHit(ctx, hkSkillE, 2001)
	if len(hit.AreaHits) != 2 || hit.AreaHits[0].Radius != 168 || math.Abs(hit.AreaHits[1].TargetMissingPct-0.05) > 1e-6 {
		t.Fatalf("unexpected E hit blast: %+v", hit.AreaHits)
	}

	now := time.Now().UnixMilli()
	hk.OnTick(ctx, now+6100)
	e4 := hk.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e4.Fires) != 1 {
		t.Fatalf("expected E charge recharged after 6000ms")
	}
}

func TestHikariSkillSpacePulses(t *testing.T) {
	hk, ctx := newHikariTestContext()

	sp := hk.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Cooldowns) != 1 || sp.Cooldowns[0].CooldownMS != 30000 {
		t.Fatalf("expected Space cooldown 30000ms, got %+v", sp.Cooldowns)
	}
	if len(sp.Delayed) != 3 || sp.Delayed[0].DelayMS != 1000 || sp.Delayed[1].DelayMS != 2500 || sp.Delayed[2].DelayMS != 4000 {
		t.Fatalf("expected 3 Space pulses at 1000/2500/4000ms, got %+v", sp.Delayed)
	}

	p1 := sp.Delayed[0].Run()
	if !p1.CleanseCC || math.Abs(p1.HealSelfMaxPct-0.10) > 1e-6 || math.Abs(p1.AreaHits[0].TargetMissingPct-0.10) > 1e-6 {
		t.Fatalf("unexpected Space pulse 1: %+v", p1)
	}
	p2 := sp.Delayed[1].Run()
	if math.Abs(p2.HealSelfMaxPct-0.05) > 1e-6 || math.Abs(p2.AreaHits[0].TargetMissingPct-0.05) > 1e-6 {
		t.Fatalf("unexpected Space pulse 2: %+v", p2)
	}
}

func TestHikariSkillR(t *testing.T) {
	hk, ctx := newHikariTestContext()

	r := hk.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Cooldowns) != 1 || r.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R cooldown 8000ms, got %+v", r.Cooldowns)
	}
	if len(r.Delayed) != 1 || r.Delayed[0].DelayMS != 750 {
		t.Fatalf("expected R 750ms delay, got %+v", r.Delayed)
	}
	hit := r.Delayed[0].Run().AreaHits[0]
	if hit.Radius != 168 || math.Abs(hit.DamageMult-1.0) > 1e-6 {
		t.Fatalf("unexpected R blast: %+v", hit)
	}
}
