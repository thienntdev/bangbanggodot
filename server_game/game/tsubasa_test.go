package game

import (
	"math"
	"testing"
	"time"
)

var (
	_ AimUpdatable           = (*TsubasaBehavior)(nil)
	_ ReflectReplyBehavior   = (*TsubasaBehavior)(nil)
	_ ProjectileBlockBehavior = (*TsubasaBehavior)(nil)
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
		Actors: []ActorPosSnapshot{
			{ID: 1011, Camp: 1, Alive: true, X: 500, Y: 500},
			{ID: 2001, Camp: 2, Alive: true, X: 600, Y: 500},
			{ID: 2002, Camp: 2, Alive: true, X: 750, Y: 500},
		},
	}
	tb.OnSpawn(ctx)
	return tb, ctx
}

func TestTsubasaRegistrationSpawnAndBasicBounce(t *testing.T) {
	tb, ctx := newTsubasaTestContext()
	sp := tb.OnSpawnResult(ctx)
	if sp.MPGain != 150 || len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != tsbPassive {
		t.Fatalf("expected 150 MP and 386101 passive on spawn, got %+v", sp)
	}

	b := tb.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(b.Fires) != 1 || math.Abs(b.Fires[0].DamageMult-1.5) > 1e-6 || !b.Fires[0].Basic {
		t.Fatalf("expected 1.5x basic attack, got %+v", b.Fires)
	}
	tb.mu.Lock()
	tb.mp = 100
	tb.mu.Unlock()
	hitCtx := *ctx
	hitCtx.TargetX, hitCtx.TargetY = 600, 500
	h0 := tb.OnBulletHit(&hitCtx, tsbBasicAttack, 2001)
	if h0.MPGain != 5 || len(h0.Fires) != 1 || h0.Fires[0].Template != tsbBasicBounce || h0.Fires[0].TargetID != 2002 || math.Abs(h0.Fires[0].DamageMult-0.75) > 1e-6 {
		t.Fatalf("expected +5 MP and 0.75x bounce 386110 to 2002, got %+v", h0)
	}
}

func TestTsubasaSkillEChargesBounceAndReflect(t *testing.T) {
	tb, ctx := newTsubasaTestContext()

	e1 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if e1.BypassMPCost || len(e1.Moves) != 1 {
		t.Fatalf("expected E1 to dash without BypassMPCost, got %+v", e1)
	}
	// Dash collision with enemy 2001 at (600,500) -> root 386211 + bounce move
	ctx.PosX = 620
	now := time.Now().UnixMilli()
	bTick := tb.OnTick(ctx, now+120)
	if len(bTick.Moves) != 1 || len(bTick.Buffs) < 2 || bTick.Buffs[0].TemplateID != tsbBuffERoot {
		t.Fatalf("expected E dash bounce and 386211 root on 2001, got %+v", bTick)
	}
	// Wait for bounce dash to finish before 2nd E
	tb.OnTick(ctx, now+2000)
	ctx.PosX = 500

	e2 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if e2.BypassMPCost || len(e2.Moves) != 1 {
		t.Fatalf("expected E2 to dash without BypassMPCost, got %+v", e2)
	}
	tb.OnTick(ctx, now+4000)

	// 3rd E blocked (0 charges)
	e3 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e3.Moves) != 0 {
		t.Fatalf("expected 3rd E blocked when out of charges")
	}

	// Recharge after 6000ms
	tb.OnTick(ctx, now+6100)
	e4 := tb.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e4.Moves) != 1 || e4.BypassMPCost {
		t.Fatalf("expected E recharged with 50 MP left, got %+v", e4)
	}

	// One-shot projectile reflection (386111 -> remove 386111 + S1590 for human / OnReflectReply -> 386121, same-tick guard)
	reflCtx := *ctx
	reflCtx.TargetX, reflCtx.TargetY = 800, 500
	reflCtx.AttackerAttack = 250
	refl := tb.OnProjectileBlocked(&reflCtx, 2001, false)
	if len(refl.Buffs) != 1 || !refl.Buffs[0].Remove || refl.Buffs[0].TemplateID != tsbBuffReflect || len(refl.PrivateFrames) != 1 || refl.PrivateFrames[0] != 1590 {
		t.Fatalf("expected 386111 removal and S1590 request for human, got %+v", refl)
	}
	if dup := tb.OnProjectileBlocked(&reflCtx, 2002, false); dup.HasEffects() {
		t.Fatalf("expected same-tick duplicate reflect blocked, got %+v", dup)
	}
	reply := tb.OnReflectReply(ctx, 800, 500)
	if len(reply.Fires) != 1 || reply.Fires[0].Template != tsbBulletRefl || reply.Fires[0].RawOverride != 250 || reply.Fires[0].Speed != 789 {
		t.Fatalf("expected 386121 reflect shot on OnReflectReply, got %+v", reply)
	}
}

func TestTsubasaSpaceAndRBallCatch(t *testing.T) {
	tb, ctx := newTsubasaTestContext()

	sp := tb.OnUseSkill(ctx, 2, 0, 900, 500)
	if sp.BypassMPCost || len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected Space 500ms windup without BypassMPCost, got %+v", sp)
	}
	shot := sp.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(shot.Fires) != 1 || !shot.Fires[0].Piercing || !shot.Fires[0].ThroughWalls || shot.Fires[0].HitRadius != 132 || math.Abs(shot.Fires[0].DamageMult-2.94) > 1e-6 {
		t.Fatalf("unexpected Space shot: %+v", shot.Fires)
	}
	hitCtx := *ctx
	hitCtx.TargetX, hitCtx.TargetY = 600, 500
	hitSp := tb.OnBulletHit(&hitCtx, tsbSkillSpace, 2001)
	if hitSp.MPGain != 25 || len(hitSp.Moves) != 1 || hitSp.Moves[0].Speed != 720 {
		t.Fatalf("expected Space hit +25 MP and 240px push, got %+v", hitSp)
	}

	r := tb.OnUseSkill(ctx, 10, 0, 900, 500)
	if r.BypassMPCost || len(r.Fires) != 1 || math.Abs(r.Fires[0].DamageMult-1.58) > 1e-6 {
		t.Fatalf("unexpected R cast: %+v", r)
	}
	hitR := tb.OnBulletHit(&hitCtx, tsbSkillR, 2001)
	if len(hitR.Fires) != 1 || hitR.Fires[0].Template != tsbBulletBall || !hitR.Fires[0].ReturnToCaster || len(hitR.Moves) != 1 {
		t.Fatalf("expected R hit to push target and return ball %d, got %+v", tsbBulletBall, hitR)
	}
	catch := hitR.Fires[0].OnEnd(500, 500)
	if catch.MPGain != 50 || len(catch.Shields) != 1 || catch.Shields[0].TemplateID != tsbBuffRShield || len(catch.CooldownPcts) != 1 || math.Abs(catch.CooldownPcts[0].Factor-0.75) > 1e-6 {
		t.Fatalf("unexpected ball catch rewards: %+v", catch)
	}
}
