package game

import (
	"math"
	"testing"
	"time"
)

func newChuDuTestContext() (*ChuDuBehavior, *ActorContext) {
	b := NewTankBehavior(cdTankID)
	cd, ok := b.(*ChuDuBehavior)
	if !ok {
		panic("expected *ChuDuBehavior")
	}
	cfg := GetTankConfig(cdTankID)
	ctx := &ActorContext{
		ActorID: 1012,
		TankID:  cdTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	cd.OnSpawn(ctx)
	return cd, ctx
}

func TestChuDuRegistrationAndRegenKill(t *testing.T) {
	cd, ctx := newChuDuTestContext()

	cd.mu.Lock()
	cd.mp = 50
	cd.mu.Unlock()

	now := time.Now().UnixMilli()
	tickRes := cd.OnTick(ctx, now+3100)
	if tickRes.MPGain != 10 {
		t.Fatalf("expected +10 MP regen, got %d", tickRes.MPGain)
	}

	killRes := cd.OnKill(ctx, 2001)
	if killRes.MPGain != 15 || len(killRes.CooldownPcts) != 2 {
		t.Fatalf("expected OnKill +15 MP and 2 CD reductions, got %+v", killRes)
	}
}

func TestChuDuSkillEChargesAndSpaceDetonate(t *testing.T) {
	cd, ctx := newChuDuTestContext()

	e1 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	e2 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	e3 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1.Fires) != 1 || len(e2.Fires) != 1 || len(e3.Fires) != 1 {
		t.Fatalf("expected 3 E charges to succeed")
	}
	e4 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e4.Fires) != 0 {
		t.Fatalf("expected 4th E cast blocked when out of charges")
	}

	// Bullet hit spawns orb at (700, 500)
	hit := cd.OnBulletHit(ctx, cdSkillE, 2001)
	if len(hit.Objects) != 1 || hit.Objects[0].Template != cdObjOrb || math.Abs(hit.AreaHits[0].DamageMult-1.47) > 1e-6 {
		t.Fatalf("unexpected E hit: %+v", hit)
	}

	// Space at (700, 500) detonates orb + deals 3.23x
	sp := cd.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp.Delayed) != 2 || sp.Delayed[1].DelayMS != 1100 {
		t.Fatalf("expected Space 100ms + 1100ms delays, got %+v", sp.Delayed)
	}
	blast := sp.Delayed[1].Run()
	if len(blast.AreaHits) != 2 || math.Abs(blast.AreaHits[0].DamageMult-3.23) > 1e-6 || math.Abs(blast.AreaHits[1].DamageMult-1.26) > 1e-6 {
		t.Fatalf("expected Space 3.23x + orb 1.26x detonation, got %+v", blast.AreaHits)
	}
}

func TestChuDuSkillRChannelAndCancel(t *testing.T) {
	cd, ctx := newChuDuTestContext()

	r := cd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Delayed) != 1 || r.Delayed[0].DelayMS != 300 {
		t.Fatalf("expected R 300ms windup, got %+v", r.Delayed)
	}
	ch := r.Delayed[0].Run()
	if len(ch.SlotSwaps) != 1 || ch.SlotSwaps[0].SkillID != cdSkillRCancel {
		t.Fatalf("expected R channel to swap slot 10 to %d, got %+v", cdSkillRCancel, ch.SlotSwaps)
	}

	now := time.Now().UnixMilli()
	beam := cd.OnTick(ctx, now+450)
	if len(beam.AreaHits) != 1 || beam.AreaHits[0].Shape != "cone" || math.Abs(beam.AreaHits[0].DamageMult-0.375) > 1e-6 || beam.MPGain != -10 {
		t.Fatalf("expected R beam cone 0.375x and -10 MP cost, got %+v", beam)
	}

	cancel := cd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(cancel.SlotSwaps) != 1 || cancel.SlotSwaps[0].SkillID != cdSkillR {
		t.Fatalf("expected cancel to restore slot 10 to %d, got %+v", cdSkillR, cancel.SlotSwaps)
	}
}
