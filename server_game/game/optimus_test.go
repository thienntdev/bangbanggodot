package game

import (
	"testing"
	"time"
)

func newOptimusTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 112,
		TankID:  10000062,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         3264,
			MP:         200,
			MoveSpeed:  155,
			FireRateMS: 950,
			Combat: CombatStats{
				Attack:    211,
				Armor:     206,
				Pierce:    28,
				EnergyAtk: 107,
				EnergyDef: 206,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestOptimusRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000062)
	if _, ok := b.(*OptimusBehavior); !ok {
		t.Fatalf("expected *OptimusBehavior, got %T", b)
	}
	ctx := newOptimusTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != 7 {
		t.Fatalf("expected 7 passive buffs on spawn, got %+v", tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != opBasicRocket {
		t.Fatalf("unexpected basic rocket fire: %+v", basic.Fires)
	}

	// Space requires >= 100 rage
	if spBlocked := b.OnUseSkill(ctx, 2, 0, 500, 500); len(spBlocked.AreaHits) != 0 {
		t.Fatalf("expected Space blocked at 0 rage")
	}

	// Build rage via 20 hits
	for i := 0; i < 20; i++ {
		_ = b.OnBulletHit(ctx, opBasicRocket, 212)
	}

	// R sword lands at +500ms with 1.88x
	rRes := b.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Objects) != 1 || rRes.Objects[0].Template != opObjSwordPre {
		t.Fatalf("unexpected R sword pre-object: %+v", rRes.Objects)
	}
	rLand := b.OnTick(ctx, now+550)
	if len(rLand.AreaHits) != 1 || rLand.AreaHits[0].DamageMult != 1.88 {
		t.Fatalf("expected 1.88x sword land AOE at +500ms, got %+v", rLand.AreaHits)
	}

	// E dashes to active sword (1.46x strip + 1.96x dash)
	eRes := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Moves) != 1 || len(eRes.AreaHits) != 2 {
		t.Fatalf("expected E strip + dash to sword, got %+v", eRes)
	}

	// Space melee form -> 8000ms expiry
	sp := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SkillID != opMeleeSwing1 {
		t.Fatalf("expected melee form slot swap, got %+v", sp)
	}
	melee := b.OnUseSkill(ctx, 0, 0, 700, 500)
	if len(melee.AreaHits) != 1 || melee.AreaHits[0].Shape != "cone" {
		t.Fatalf("expected melee cone attack in form, got %+v", melee)
	}
	endTick := b.OnTick(ctx, time.Now().UnixMilli()+8100)
	if len(endTick.Cooldowns) != 1 || endTick.Cooldowns[0].CooldownMS != 25000 {
		t.Fatalf("expected 25000ms Space cooldown on form expiry, got %+v", endTick.Cooldowns)
	}
}
