package game

import (
	"testing"
	"time"
)

func newScorpionTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 116,
		TankID:  10000069,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2650,
			MP:         100,
			MoveSpeed:  165,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    107,
				Armor:     164,
				Pierce:    18,
				EnergyAtk: 256,
				EnergyDef: 140,
				EnergyPen: 29,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestScorpionRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000069)
	if _, ok := b.(*ScorpionBehavior); !ok {
		t.Fatalf("expected *ScorpionBehavior, got %T", b)
	}
	ctx := newScorpionTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != len(scPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on spawn, got %+v", len(scPassiveBuffs), tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != scBasicSting {
		t.Fatalf("unexpected basic sting fire: %+v", basic.Fires)
	}

	// Stack 10 poison marks
	for i := 1; i <= 10; i++ {
		hr := b.OnBulletHit(ctx, scBasicSting, 216)
		if len(hr.Buffs) != 1 || hr.Buffs[0].TemplateID != uint32(343110+i) {
			t.Fatalf("stack %d expected buff %d, got %+v", i, 343110+i, hr.Buffs)
		}
	}

	// Space consumes 10-stack mark -> 2.37x + 2.5x paralyze burst
	sp := b.OnUseSkill(ctx, 2, 216, 500, 500)
	if len(sp.AreaHits) != 2 || sp.AreaHits[0].DamageMult != 2.37 || sp.AreaHits[1].DamageMult != 2.5 {
		t.Fatalf("expected 2.37x + 2.5x poison burst at 10 stacks, got %+v", sp.AreaHits)
	}

	// E switches basic to piercing 343211
	eRes := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.SlotSwaps) != 1 || eRes.SlotSwaps[0].SkillID != scBasicPierce {
		t.Fatalf("expected E slot swap to %d, got %+v", scBasicPierce, eRes.SlotSwaps)
	}
	eb := b.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(eb.Fires) != 1 || !eb.Fires[0].Piercing || eb.Fires[0].Template != scBasicPierce {
		t.Fatalf("expected piercing E basic fire, got %+v", eb.Fires)
	}

	// R spray 5 cone waves
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Shape != "cone" || rRes.AreaHits[0].DamageMult != 0.58 {
		t.Fatalf("unexpected R cone wave 1: %+v", rRes.AreaHits)
	}
	tR := now + 300
	for w := 2; w <= 5; w++ {
		rt := b.OnTick(ctx, tR)
		if len(rt.AreaHits) != 1 || rt.AreaHits[0].DamageMult != 0.58 {
			t.Fatalf("wave %d expected 0.58x cone hit, got %+v", w, rt.AreaHits)
		}
		tR += 300
	}
}
