package game

import (
	"math"
	"testing"
)

func newGundamTestContext() (*GundamBehavior, *ActorContext) {
	b := NewTankBehavior(10000019)
	gd, ok := b.(*GundamBehavior)
	if !ok {
		panic("expected *GundamBehavior")
	}
	cfg := GetTankConfig(10000019)
	ctx := &ActorContext{
		ActorID: 1019,
		TankID:  10000019,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	gd.OnSpawn(ctx)
	return gd, ctx
}

func TestGundamRegistrationAndBasic(t *testing.T) {
	gd, ctx := newGundamTestContext()

	res := gd.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(res.Fires) != 1 {
		t.Fatalf("expected 1 basic fire, got %d", len(res.Fires))
	}
	f := res.Fires[0]
	if f.Template != 302600 || f.Speed != 1000 || f.School != "energy" || !f.Basic || math.Abs(f.DamageMult-1.5) > 1e-6 {
		t.Fatalf("unexpected basic fire: %+v", f)
	}
}

func TestGundamPassiveComboAndNoRecursion(t *testing.T) {
	gd, ctx := newGundamTestContext()

	h1 := gd.OnBulletHit(ctx, 302600, 2001)
	if len(h1.AreaHits) != 0 {
		t.Fatalf("expected no 3-hit burst on hit 1")
	}
	// Extra missile 302602 must not advance combo
	hExtra := gd.OnBulletHit(ctx, 302602, 2001)
	if len(hExtra.AreaHits) != 0 || len(hExtra.Buffs) != 0 {
		t.Fatalf("expected extra missile 302602 not to recurse, got %+v", hExtra)
	}
	gd.OnBulletHit(ctx, 302701, 2001)
	h3 := gd.OnBulletHit(ctx, 302911, 2001)
	if len(h3.AreaHits) != 1 || h3.AreaHits[0].Template != 302611 || h3.AreaHits[0].TargetID != 2001 || math.Abs(h3.AreaHits[0].DamageMult-1.5) > 1e-6 {
		t.Fatalf("expected 3rd hit burst 302611 targeting 2001 at 1.5x, got %+v", h3.AreaHits)
	}
}

func TestGundamSkillESpaceAndEpochGuard(t *testing.T) {
	gd, ctx := newGundamTestContext()

	e := gd.OnUseSkill(ctx, 1, 2001, 800, 500)
	if len(e.Delayed) != 4 || e.Delayed[0].DelayMS != 500 || e.Delayed[3].DelayMS != 2000 {
		t.Fatalf("expected 4 delayed E missiles at 500ms interval, got %+v", e.Delayed)
	}
	m1 := e.Delayed[0].Run()
	if len(m1.Fires) != 1 || m1.Fires[0].Template != 302701 || !m1.Fires[0].Basic {
		t.Fatalf("unexpected E missile fire: %+v", m1.Fires)
	}
	// Moving while E volley is active: next missile must fire from updated tank position
	moveCtx := *ctx
	moveCtx.PosX, moveCtx.PosY = 620, 540
	gd.OnTick(&moveCtx, 1000)
	m2 := e.Delayed[1].Run()
	if len(m2.Fires) != 1 || m2.Fires[0].StartX != 620 || m2.Fires[0].StartY != 540 {
		t.Fatalf("expected E missile 2 to fire from live tank pos (620,540), got %+v", m2.Fires)
	}

	sp := gd.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected Space 500ms ready delay, got %+v", sp.Delayed)
	}
	// Locked while charging Space
	locked := gd.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(locked.Fires) != 0 {
		t.Fatalf("expected basic attack blocked while Space ready")
	}

	// Respawn invalidates pending Space and E
	gd.OnSpawn(ctx)
	if len(sp.Delayed[0].Run().AreaHits) != 0 {
		t.Fatalf("expected stale Space cancelled after OnSpawn")
	}
	if len(e.Delayed[1].Run().Fires) != 0 {
		t.Fatalf("expected stale E missile cancelled after OnSpawn")
	}

	// Hard CC mid-Space-charge cancels laser, emits SkillStops (1583) and 10000ms break CD
	spCC := gd.OnUseSkill(ctx, 2, 0, 900, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	ccTick := gd.OnTick(&ccCtx, gd.readyUntil-100)
	if len(ccTick.SkillStops) != 1 || ccTick.SkillStops[0].SkillID != 302801 || len(ccTick.Cooldowns) != 1 || ccTick.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("expected CC interrupt on Space charge with 1583 and 10s break CD, got %+v", ccTick)
	}
	if len(spCC.Delayed[0].Run().AreaHits) != 0 {
		t.Fatalf("expected Space laser cancelled after CC interrupt")
	}
}

func TestGundamSkillRRecoil(t *testing.T) {
	gd, ctx := newGundamTestContext()
	// Thick wall at x=150..420 blocks landing, so ClearTankLanding stops at x >= 420
	ctx.Walls = []WallRect{{Left: 150, Top: 400, Right: 420, Bottom: 600}}

	r := gd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Fires) != 1 || r.Fires[0].Template != 302911 || r.Fires[0].Speed != 1840 || math.Abs(r.Fires[0].DamageMult-1.22) > 1e-6 {
		t.Fatalf("unexpected R fire: %+v", r.Fires)
	}
	if len(r.Moves) != 1 || r.Moves[0].DestX < 420 {
		t.Fatalf("expected R recoil stopped before thick wall x=420, got DestX=%d", r.Moves[0].DestX)
	}
}
