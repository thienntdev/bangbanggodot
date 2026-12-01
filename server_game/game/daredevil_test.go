package game

import (
	"math"
	"testing"
	"time"
)

func newDaredevilTestContext() (*DaredevilBehavior, *ActorContext) {
	b := NewTankBehavior(ddTankID)
	dd, ok := b.(*DaredevilBehavior)
	if !ok {
		panic("expected *DaredevilBehavior")
	}
	cfg := GetTankConfig(ddTankID)
	ctx := &ActorContext{
		ActorID: 1015,
		TankID:  ddTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 750,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	dd.OnSpawn(ctx)
	return dd, ctx
}

func TestDaredevilRegistrationAndEmpoweredBasic(t *testing.T) {
	dd, ctx := newDaredevilTestContext()

	e := dd.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e.Fires) != 1 || e.Fires[0].Template != ddBulletHook || math.Abs(e.Fires[0].DamageMult-1.58) > 1e-6 {
		t.Fatalf("unexpected E hook fire: %+v", e.Fires)
	}
	if len(e.SlotSwaps) != 1 || e.SlotSwaps[0].SkillID != ddBasicEmp {
		t.Fatalf("expected E to empower basic %d, got %+v", ddBasicEmp, e.SlotSwaps)
	}

	emp := dd.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(emp.Fires) != 1 || emp.Fires[0].Template != ddBasicEmp || math.Abs(emp.Fires[0].DamageMult-1.5) > 1e-6 {
		t.Fatalf("unexpected empowered basic: %+v", emp.Fires)
	}
	hitEmp := dd.OnBulletHit(ctx, ddBasicEmp, 2001)
	if math.Abs(hitEmp.HealSelfMissingPct-0.10) > 1e-6 {
		t.Fatalf("expected empowered hit 10%% missing HP heal, got %v", hitEmp.HealSelfMissingPct)
	}

	hitHook := dd.OnBulletHit(ctx, ddBulletHook, 2001)
	if len(hitHook.Moves) != 1 || hitHook.Moves[0].Speed != 720 {
		t.Fatalf("expected hook hit to pull Daredevil at 720px/s, got %+v", hitHook.Moves)
	}
}

func TestDaredevilSpaceAndSpread(t *testing.T) {
	dd, ctx := newDaredevilTestContext()

	sp := dd.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected Space 100ms windup, got %+v", sp.Delayed)
	}
	blast := sp.Delayed[0].Run()
	if len(blast.AreaHits) != 1 || blast.AreaHits[0].Radius != 192 || math.Abs(blast.AreaHits[0].DamageMult-2.06) > 1e-6 {
		t.Fatalf("unexpected Space blast: %+v", blast.AreaHits)
	}

	// Consume empowered first, then spread 3-way shots
	dd.OnUseSkill(ctx, 0, 0, 800, 500)
	spread := dd.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(spread.Fires) != 3 || spread.Fires[0].Template != ddBasicSpread {
		t.Fatalf("expected 3 spread shots %d, got %+v", ddBasicSpread, spread.Fires)
	}
}

func TestDaredevilSkillRCharges(t *testing.T) {
	dd, ctx := newDaredevilTestContext()

	r1 := dd.OnUseSkill(ctx, 10, 0, 800, 500)
	r2 := dd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r1.Fires) != 1 || !r1.Fires[0].Piercing || !r1.Fires[0].ThroughWalls || math.Abs(r1.Fires[0].DamageMult-1.87) > 1e-6 || len(r2.Fires) != 1 {
		t.Fatalf("expected 2 piercing R casts at 1.87x")
	}
	r3 := dd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r3.Fires) != 0 {
		t.Fatalf("expected 3rd R blocked when out of charges")
	}

	now := time.Now().UnixMilli()
	dd.OnTick(ctx, now+6100)
	r4 := dd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r4.Fires) != 1 {
		t.Fatalf("expected R recharged after 6000ms")
	}
}
