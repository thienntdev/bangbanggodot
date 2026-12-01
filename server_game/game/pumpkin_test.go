package game

import (
	"math"
	"testing"
	"time"
)

func newPumpkinTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 102,
		TankID:  10000052,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2400,
			MP:         100,
			MoveSpeed:  160,
			FireRateMS: 950,
			Combat: CombatStats{
				Attack:    107,
				Armor:     155,
				Pierce:    18,
				EnergyAtk: 263,
				EnergyDef: 180,
				EnergyPen: 29,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPumpkinRegistrationAndBasic(t *testing.T) {
	b := NewTankBehavior(10000052)
	if _, ok := b.(*PumpkinBehavior); !ok {
		t.Fatalf("expected *PumpkinBehavior, got %T", b)
	}
	ctx := newPumpkinTestCtx()
	b.OnSpawn(ctx)

	tick := b.OnTick(ctx, time.Now().UnixMilli())
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != pkPassiveSpawn {
		t.Fatalf("expected passive spawn buff %d, got %+v", pkPassiveSpawn, tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != pkBasicPumpkin || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic fire: %+v", basic.Fires)
	}
}

func TestPumpkinChargesAndSpaceAndVolley(t *testing.T) {
	b := NewTankBehavior(10000052)
	ctx := newPumpkinTestCtx()
	b.OnSpawn(ctx)

	// 2 charges on E
	if e1 := b.OnUseSkill(ctx, 1, 0, 700, 500); len(e1.Objects) != 1 || e1.Objects[0].Template != pkSkillE {
		t.Fatalf("expected first E trap object, got %+v", e1.Objects)
	}
	if e2 := b.OnUseSkill(ctx, 1, 0, 750, 500); len(e2.Objects) != 1 {
		t.Fatalf("expected second E trap object, got %+v", e2.Objects)
	}
	if e3 := b.OnUseSkill(ctx, 1, 0, 800, 500); len(e3.Objects) != 0 {
		t.Fatalf("expected 3rd E rejected when 0 charges left")
	}

	now := time.Now().UnixMilli()
	sp := b.OnUseSkill(ctx, 2, 0, 1000, 500)
	if len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("expected Space ready visual, got %+v", sp.Skills)
	}
	fireTick := b.OnTick(ctx, now+550)
	if len(fireTick.Fires) != 1 || fireTick.Fires[0].Template != pkSkillSpace {
		t.Fatalf("expected Space projectile after 500ms, got %+v", fireTick.Fires)
	}

	ctx.TargetX = 1460 // 960px from 500
	ctx.TargetY = 500
	hitSp := b.OnBulletHit(ctx, pkSkillSpace, 202)
	if len(hitSp.AreaHits) != 1 || math.Abs(hitSp.AreaHits[0].DamageMult-7.77) > 0.01 {
		t.Fatalf("expected max 7.77x damage at 960px, got %+v", hitSp.AreaHits)
	}

	// R volley 10 waves
	rRes := b.OnUseSkill(ctx, 10, 0, 700, 500)
	if !rRes.BypassCooldown || len(rRes.Buffs) != 2 {
		t.Fatalf("unexpected R cast: %+v", rRes)
	}
	tCur := now + 500
	for i := 1; i <= 10; i++ {
		vt := b.OnTick(ctx, tCur)
		if len(vt.Fires) != 1 || vt.Fires[0].Template != pkBulletVolley {
			t.Fatalf("wave %d expected volley fire, got %+v", i, vt.Fires)
		}
		if i == 10 && (len(vt.Cooldowns) != 1 || vt.Cooldowns[0].CooldownMS != 10000) {
			t.Fatalf("expected 10000ms R cooldown at wave 10, got %+v", vt.Cooldowns)
		}
		tCur += 500
	}

	hitVolley := b.OnBulletHit(ctx, pkBulletVolley, 202)
	if hitVolley.HealSelfMissingPct != 0.05 {
		t.Fatalf("expected 5%% missing HP heal on volley hit, got %+v", hitVolley)
	}
}
