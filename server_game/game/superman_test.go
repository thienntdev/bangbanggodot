package game

import (
	"math"
	"testing"
	"time"
)

func newSupermanTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 103,
		TankID:  10000053,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 600,
		TargetY: 500,
		Config: &TankConfig{
			HP:         4436,
			MP:         100,
			MoveSpeed:  155,
			FireRateMS: 900,
			Combat: CombatStats{
				Attack:    224,
				Armor:     281,
				Pierce:    29,
				EnergyAtk: 107,
				EnergyDef: 281,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSupermanRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000053)
	if _, ok := b.(*SupermanBehavior); !ok {
		t.Fatalf("expected *SupermanBehavior, got %T", b)
	}
	ctx := newSupermanTestCtx()
	b.OnSpawn(ctx)

	tick := b.OnTick(ctx, time.Now().UnixMilli())
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != smPassiveAura {
		t.Fatalf("expected passive aura buff %d, got %+v", smPassiveAura, tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != smBasicLaser || basic.Fires[0].School != "physical" {
		t.Fatalf("unexpected basic laser fire: %+v", basic.Fires)
	}

	eRes := b.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Moves) != 1 || len(eRes.AreaHits) != 1 || eRes.AreaHits[0].DamageMult != 1.32 {
		t.Fatalf("unexpected E dash result: %+v", eRes)
	}
	hitCb := eRes.AreaHits[0].OnAreaHit(3)
	if math.Abs(hitCb.DamageReducePct-0.45) > 0.001 || len(hitCb.Buffs) != 1 || hitCb.Buffs[0].TemplateID != 328233 {
		t.Fatalf("unexpected E 3-hit DR callback: %+v", hitCb)
	}

	now := time.Now().UnixMilli()
	sp := b.OnUseSkill(ctx, 2, 201, 900, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].DamageMult != 1.05 || len(sp.Objects) != 1 {
		t.Fatalf("unexpected Space cast: %+v", sp)
	}
	landTick := b.OnTick(ctx, now+1050)
	if len(landTick.AreaHits) != 1 || landTick.AreaHits[0].DamageMult != 2.62 || landTick.AreaHits[0].Radius != 120 {
		t.Fatalf("expected 2.62x landing AOE after 1000ms, got %+v", landTick.AreaHits)
	}

	// No R skill in original template
	if rRes := b.OnUseSkill(ctx, 10, 0, 700, 500); len(rRes.Fires) != 0 || len(rRes.AreaHits) != 0 {
		t.Fatalf("expected empty R skill for Superman, got %+v", rRes)
	}
}
