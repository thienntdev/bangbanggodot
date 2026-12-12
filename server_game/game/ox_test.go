package game

import (
	"math"
	"testing"
	"time"
)

func newOxTestContext() (*OxBehavior, *ActorContext) {
	b := NewTankBehavior(oxTankID)
	ox, ok := b.(*OxBehavior)
	if !ok {
		panic("expected *OxBehavior")
	}
	cfg := GetTankConfig(oxTankID)
	ctx := &ActorContext{
		ActorID: 1001,
		TankID:  oxTankID,
		PosX:    500,
		PosY:    500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ox.OnSpawn(ctx)
	return ox, ctx
}

func TestOxRegistration(t *testing.T) {
	b := NewTankBehavior(oxTankID)
	if _, ok := b.(*OxBehavior); !ok {
		t.Fatalf("expected *OxBehavior for tank %d, got %T", oxTankID, b)
	}
}

func TestOxPassiveCryOnDamageAndPeriodic(t *testing.T) {
	ox, ctx := newOxTestContext()

	// Damage below 10% MaxHP (4358 -> threshold 435) should not trigger cry yet
	res := ox.OnTakeDamage(ctx, 2001, 200, false)
	if len(res.AreaHits) != 0 {
		t.Fatalf("expected no cry below 10%% MaxHP, got %d hits", len(res.AreaHits))
	}

	// Cumulative >= 10% MaxHP triggers cry (0.5x base with MarkBuff=378503, MarkBonusPerStack=0.15)
	res = ox.OnTakeDamage(ctx, 2001, 300, false)
	if len(res.AreaHits) != 1 || res.AreaHits[0].Template != oxSkillCry {
		t.Fatalf("expected cry area hit on >=10%% HP damage, got %+v", res.AreaHits)
	}
	if math.Abs(res.AreaHits[0].DamageMult-0.5) > 1e-6 || res.AreaHits[0].MarkBuff != oxBuffCryEnemy1 || math.Abs(res.AreaHits[0].MarkBonusPerStack-0.15) > 1e-6 {
		t.Fatalf("expected 0.5x base + MarkBuff 378503 +0.15/stack, got %+v", res.AreaHits[0])
	}

	// Periodic tick after 3000ms triggers cry
	future := time.Now().UnixMilli() + 3100
	tickRes := ox.OnTick(ctx, future)
	if len(tickRes.AreaHits) != 1 || tickRes.AreaHits[0].Template != oxSkillCry {
		t.Fatalf("expected periodic cry, got %+v", tickRes.AreaHits)
	}
}

func TestOxSkillEAndShieldConversion(t *testing.T) {
	ox, ctx := newOxTestContext()

	res := ox.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected E cooldown 8000ms, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 || res.Delayed[0].DelayMS != 300 {
		t.Fatalf("expected E 300ms windup, got %+v", res.Delayed)
	}
	act := res.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(act.Shields) != 1 || math.Abs(act.Shields[0].MaxHPPct-0.25) > 1e-6 || act.Shields[0].TemplateID != oxBuffEShield {
		t.Fatalf("expected E 25%% MaxHP shield (378202), got %+v", act.Shields)
	}
	if len(act.Moves) != 1 || len(act.Delayed) != 1 {
		t.Fatalf("expected E dash move + 20ms step, got moves=%d delayed=%d", len(act.Moves), len(act.Delayed))
	}
	stepHit := act.Delayed[0].RunEx(&DelayedContext{
		PosX:   700,
		PosY:   500,
		Actors: []ActorPosSnapshot{{ID: 2001, Camp: 2, X: 700, Y: 500, Alive: true}},
	})
	if len(stepHit.AreaHits) != 1 || math.Abs(stepHit.AreaHits[0].DamageMult-1.62) > 1e-6 {
		t.Fatalf("expected E 1.62x damage on dash contact, got %+v", stepHit.AreaHits)
	}

	// Shield->HP conversion tick at +900ms emits ConvertToHP shield event
	now := time.Now().UnixMilli()
	tickRes := ox.OnTick(ctx, now+900)
	if len(tickRes.Shields) != 1 || !tickRes.Shields[0].ConvertToHP || math.Abs(tickRes.Shields[0].MaxHPPct-0.05) > 1e-6 {
		t.Fatalf("expected 5%% MaxHP ConvertToHP shield conversion, got %+v", tickRes.Shields)
	}
}

func TestOxSkillSpace(t *testing.T) {
	ox, ctx := newOxTestContext()

	res := ox.OnUseSkill(ctx, 2, 0, 1200, 500)
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 25000 {
		t.Fatalf("expected Space cooldown 25000ms, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 || res.Delayed[0].DelayMS != 1000 {
		t.Fatalf("expected Space 1000ms windup, got %+v", res.Delayed)
	}
	hit := res.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500}).AreaHits[0]
	if hit.Shape != "rect" || hit.Radius != 720 || hit.HalfWidth != 132 {
		t.Fatalf("unexpected Space rect geometry: %+v", hit)
	}
	if math.Abs(hit.DamageMult-3.57) > 1e-6 {
		t.Fatalf("expected Space 3.57x damage, got %v", hit.DamageMult)
	}
}

func TestOxSkillRChargesAndRecharge(t *testing.T) {
	ox, ctx := newOxTestContext()

	// Cast 1 and 2 succeed (resolve 300ms windup between casts)
	r1 := ox.OnUseSkill(ctx, 10, 0, 600, 500)
	if len(r1.Delayed) != 1 {
		t.Fatalf("expected R1 300ms windup")
	}
	r1Exec := r1.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if hit := r1Exec.AreaHits[0]; hit.Radius != 240 || math.Abs(hit.DamageMult-1.0) > 1e-6 || !hit.PushRadial || hit.PushDist != 72 {
		t.Fatalf("unexpected R hit params: %+v", hit)
	}
	r2 := ox.OnUseSkill(ctx, 10, 0, 600, 500)
	if len(r2.Delayed) != 1 {
		t.Fatalf("expected 2nd R charge to succeed")
	}
	r2.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})

	// Cast 3 blocked while 0 charges
	r3 := ox.OnUseSkill(ctx, 10, 0, 600, 500)
	if len(r3.Delayed) != 0 {
		t.Fatalf("expected 3rd R cast blocked when out of charges")
	}

	// Recharge 1 charge after 6000ms
	now := time.Now().UnixMilli()
	ox.OnTick(ctx, now+6100)
	r4 := ox.OnUseSkill(ctx, 10, 0, 600, 500)
	if len(r4.Delayed) != 1 {
		t.Fatalf("expected R charge recharged after 6000ms")
	}
}
