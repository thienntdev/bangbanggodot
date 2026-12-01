package game

import (
	"math"
	"testing"
	"time"
)

func newFireGodTestContext() (*FireGodBehavior, *ActorContext) {
	b := NewTankBehavior(fgTankID)
	fg, ok := b.(*FireGodBehavior)
	if !ok {
		panic("expected *FireGodBehavior")
	}
	cfg := GetTankConfig(fgTankID)
	ctx := &ActorContext{
		ActorID: 1005,
		TankID:  fgTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	fg.OnSpawn(ctx)
	return fg, ctx
}

func TestFireGodRegistration(t *testing.T) {
	b := NewTankBehavior(fgTankID)
	if _, ok := b.(*FireGodBehavior); !ok {
		t.Fatalf("expected *FireGodBehavior for tank %d, got %T", fgTankID, b)
	}
}

func TestFireGodRAndMeleeCombo(t *testing.T) {
	fg, ctx := newFireGodTestContext()

	r := fg.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r.Cooldowns) != 1 || r.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R cooldown 8000ms, got %+v", r.Cooldowns)
	}
	expectedShield := int32(ctx.Config.Combat.EnergyAtk * 1.5)
	if len(r.Shields) != 1 || r.Shields[0].Amount != expectedShield {
		t.Fatalf("expected R shield %d, got %+v", expectedShield, r.Shields)
	}
	if len(r.SlotSwaps) != 1 || r.SlotSwaps[0].SkillID != fgMelee1 {
		t.Fatalf("expected R to swap slot 0 to %d, got %+v", fgMelee1, r.SlotSwaps)
	}

	// 3 melee combo hits: 180deg cone, 180deg cone, 360deg circle -> back to 380100
	expectedSwaps := []uint32{fgMelee1 + 1, fgMelee1 + 2, fgBasicAttack}
	for i := 0; i < 3; i++ {
		m := fg.OnUseSkill(ctx, 0, 0, 700, 500)
		if len(m.AreaHits) != 1 || math.Abs(m.AreaHits[0].DamageMult-1.5) > 1e-6 || math.Abs(m.AreaHits[0].Lifesteal-0.75) > 1e-6 {
			t.Fatalf("melee stage %d mismatch: %+v", i, m.AreaHits)
		}
		if len(m.SlotSwaps) != 1 || m.SlotSwaps[0].SkillID != expectedSwaps[i] {
			t.Fatalf("melee stage %d expected swap %d, got %+v", i, expectedSwaps[i], m.SlotSwaps)
		}
		cdRes := m.AreaHits[0].OnAreaHit(1)
		if len(cdRes.CooldownPcts) != 1 || math.Abs(cdRes.CooldownPcts[0].Factor-0.9) > 1e-6 {
			t.Fatalf("expected melee hit to reduce E CD by 10%%, got %+v", cdRes.CooldownPcts)
		}
	}
}

func TestFireGodSkillEAndLavaTrail(t *testing.T) {
	fg, ctx := newFireGodTestContext()

	e := fg.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e.Cooldowns) != 1 || e.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected E cooldown 8000ms, got %+v", e.Cooldowns)
	}
	if len(e.Delayed) != 2 || e.Delayed[0].DelayMS != 300 || e.Delayed[1].DelayMS != 850 {
		t.Fatalf("expected E delays 300ms and 850ms, got %+v", e.Delayed)
	}
	land := e.Delayed[1].Run()
	if len(land.AreaHits) != 1 || math.Abs(land.AreaHits[0].DamageMult-2.29) > 1e-6 || land.AreaHits[0].Radius != 192 {
		t.Fatalf("unexpected E landing hit: %+v", land.AreaHits)
	}

	// Move and tick to spawn lava pool
	ctx.PosX = 600
	now := time.Now().UnixMilli()
	tickRes := fg.OnTick(ctx, now+350)
	if len(tickRes.Objects) != 1 || tickRes.Objects[0].Template != fgObjLava {
		t.Fatalf("expected lava pool object %d on move, got %+v", fgObjLava, tickRes.Objects)
	}
}

func TestFireGodSkillSpace(t *testing.T) {
	fg, ctx := newFireGodTestContext()

	sp := fg.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Cooldowns) != 1 || sp.Cooldowns[0].CooldownMS != 20000 {
		t.Fatalf("expected Space cooldown 20000ms, got %+v", sp.Cooldowns)
	}
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 2000 {
		t.Fatalf("expected Space 2000ms delay, got %+v", sp.Delayed)
	}
	blast := sp.Delayed[0].Run()
	if len(blast.AreaHits) != 1 || math.Abs(blast.AreaHits[0].DamageMult-7.25) > 1e-6 || blast.AreaHits[0].Radius != 192 {
		t.Fatalf("unexpected Space blast: %+v", blast.AreaHits)
	}
}
