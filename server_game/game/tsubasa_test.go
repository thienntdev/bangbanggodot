package game

import (
	"math"
	"testing"
	"time"
)

func newTsubasaTestContext() (*TsubasaBehavior, *ActorContext) {
	b := NewTankBehavior(tsbTankID)
	tb, ok := b.(*TsubasaBehavior)
	if !ok {
		panic("expected *TsubasaBehavior")
	}
	cfg := GetTankConfig(tsbTankID)
	ctx := &ActorContext{
		ActorID: 1011,
		TankID:  tsbTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	tb.OnSpawn(ctx)
	return tb, ctx
}

func TestTsubasaRegistrationAndBasic(t *testing.T) {
	tb, ctx := newTsubasaTestContext()

	b := tb.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(b.Fires) != 1 || math.Abs(b.Fires[0].DamageMult-1.5) > 1e-6 || !b.Fires[0].Basic {
		t.Fatalf("expected 1.5x basic attack, got %+v", b.Fires)
	}
}

func TestTsubasaSkillEChargesAndMP(t *testing.T) {
	tb, ctx := newTsubasaTestContext()

	e1 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if e1.MPGain != -50 || len(e1.Moves) != 1 {
		t.Fatalf("expected E1 to cost 50 MP and dash, got %+v", e1)
	}
	e2 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if e2.MPGain != -50 {
		t.Fatalf("expected E2 to cost 50 MP, got %+v", e2)
	}
	// 3rd E blocked (0 charges)
	e3 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e3.Moves) != 0 {
		t.Fatalf("expected 3rd E blocked when out of charges")
	}

	// Recharge after 6000ms
	now := time.Now().UnixMilli()
	tb.OnTick(ctx, now+6100)
	e4 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e4.Moves) != 1 || e4.MPGain != -50 {
		t.Fatalf("expected E recharged with 50 MP left, got %+v", e4)
	}
}

func TestTsubasaSpaceAndRBallCatch(t *testing.T) {
	tb, ctx := newTsubasaTestContext()

	sp := tb.OnUseSkill(ctx, 2, 0, 900, 500)
	if sp.MPGain != -50 || len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected Space -50 MP and 500ms windup, got %+v", sp)
	}
	shot := sp.Delayed[0].Run()
	if len(shot.Fires) != 1 || !shot.Fires[0].Piercing || !shot.Fires[0].ThroughWalls || math.Abs(shot.Fires[0].DamageMult-2.94) > 1e-6 {
		t.Fatalf("unexpected Space shot: %+v", shot.Fires)
	}
	hitSp := tb.OnBulletHit(ctx, tsbSkillSpace, 2001)
	if hitSp.MPGain != 25 {
		t.Fatalf("expected Space hit +25 MP, got %d", hitSp.MPGain)
	}

	r := tb.OnUseSkill(ctx, 10, 0, 900, 500)
	if r.MPGain != -25 || len(r.Fires) != 1 || math.Abs(r.Fires[0].DamageMult-1.58) > 1e-6 {
		t.Fatalf("unexpected R cast: %+v", r)
	}
	hitR := tb.OnBulletHit(ctx, tsbSkillR, 2001)
	if len(hitR.Fires) != 1 || hitR.Fires[0].Template != tsbBulletBall {
		t.Fatalf("expected R hit to return ball %d, got %+v", tsbBulletBall, hitR.Fires)
	}
	catch := tb.OnBulletHit(ctx, tsbBulletBall, ctx.ActorID)
	if catch.MPGain != 50 || len(catch.Shields) != 1 || len(catch.CooldownPcts) != 1 || math.Abs(catch.CooldownPcts[0].Factor-0.75) > 1e-6 {
		t.Fatalf("unexpected ball catch rewards: %+v", catch)
	}
}
