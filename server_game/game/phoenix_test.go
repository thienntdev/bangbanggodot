package game

import (
	"testing"
	"time"
)

func newPhoenixTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 109,
		TankID:  10000059,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2450,
			MP:         100,
			MoveSpeed:  175,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    107,
				Armor:     161,
				Pierce:    18,
				EnergyAtk: 259,
				EnergyDef: 173,
				EnergyPen: 26,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPhoenixRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000059)
	if _, ok := b.(*PhoenixBehavior); !ok {
		t.Fatalf("expected *PhoenixBehavior, got %T", b)
	}
	ctx := newPhoenixTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != phPassiveBuff {
		t.Fatalf("expected passive burn buff %d, got %+v", phPassiveBuff, tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != phBasicFlame || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic flame fire: %+v", basic.Fires)
	}

	// E dash + trail + recast unlock
	e1 := b.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Moves) != 1 || e1.AreaHits[0].DamageMult != 1.38 || len(e1.Objects) != 1 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	recast := e1.AreaHits[0].OnAreaHit(1)
	if len(recast.SlotSwaps) != 1 || recast.SlotSwaps[0].SkillID != phSkillE2 {
		t.Fatalf("expected E2 slot swap on hit, got %+v", recast)
	}
	e2 := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if !e2.BypassCooldown || e2.SlotSwaps[0].SkillID != phSkillE1 {
		t.Fatalf("unexpected E2 cast: %+v", e2)
	}

	// R 2.14x 192px
	rRes := b.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].DamageMult != 2.14 || rRes.AreaHits[0].Radius != 192 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}

	// Space egg 5 waves -> full heal + stun
	sp := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Shields) != 1 || sp.Shields[0].MaxHPPct != 0.50 {
		t.Fatalf("unexpected Space egg shield: %+v", sp.Shields)
	}
	tEgg := now + 500
	for w := 1; w <= 5; w++ {
		et := b.OnTick(ctx, tEgg)
		if w == 5 && et.HealSelfMaxPct != 1.0 {
			t.Fatalf("expected full heal at wave 5 of egg, got %+v", et)
		}
		tEgg += 500
	}
}
