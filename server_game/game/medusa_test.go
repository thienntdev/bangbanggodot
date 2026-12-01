package game

import (
	"testing"
	"time"
)

func newMedusaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 108,
		TankID:  10000058,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 750,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2475,
			MP:         150,
			MoveSpeed:  175,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    107,
				Armor:     147,
				Pierce:    18,
				EnergyAtk: 268,
				EnergyDef: 171,
				EnergyPen: 27,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestMedusaRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000058)
	if _, ok := b.(*MedusaBehavior); !ok {
		t.Fatalf("expected *MedusaBehavior, got %T", b)
	}
	ctx := newMedusaTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != len(mdPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on spawn, got %+v", len(mdPassiveBuffs), tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mdBasicSnake || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic snake fire: %+v", basic.Fires)
	}

	// 5 hits trigger petrify 333125
	for i := 1; i <= 5; i++ {
		hr := b.OnBulletHit(ctx, mdBasicSnake, 208)
		if i == 5 && hr.Buffs[1].TemplateID != mdBuffStone {
			t.Fatalf("expected petrify buff %d on 5th hit, got %+v", mdBuffStone, hr.Buffs)
		}
	}

	// E 2 charges
	if e1 := b.OnUseSkill(ctx, 1, 208, 750, 500); len(e1.Fires) != 1 || e1.Fires[0].DamageMult != 1.51 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	if e2 := b.OnUseSkill(ctx, 1, 208, 750, 500); len(e2.Fires) != 1 {
		t.Fatalf("unexpected E2 result: %+v", e2)
	}
	if e3 := b.OnUseSkill(ctx, 1, 208, 750, 500); len(e3.Fires) != 0 {
		t.Fatalf("expected 3rd E rejected at 0 charges")
	}

	// Space channel fires 3 piercing snakes
	sp := b.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Buffs) != len(mdChannelBuffs) {
		t.Fatalf("unexpected Space channel buffs: %+v", sp.Buffs)
	}
	chTick := b.OnTick(ctx, now+550)
	if len(chTick.Fires) != 3 || !chTick.Fires[0].Piercing {
		t.Fatalf("expected 3 piercing snakes in channel, got %+v", chTick.Fires)
	}

	// Drain MP to trigger channel end
	tCur := now + 1050
	ended := false
	for i := 0; i < 8; i++ {
		res := b.OnTick(ctx, tCur)
		if len(res.Cooldowns) == 1 && res.Cooldowns[0].CooldownMS == 15000 {
			ended = true
			break
		}
		tCur += 500
	}
	if !ended {
		t.Fatalf("expected channel to end with 15000ms cooldown once MP depleted")
	}

	// R gaze 60-deg cone 1.87x
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Skills) != 1 || rRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rHit := b.OnTick(ctx, time.Now().UnixMilli()+550)
	if len(rHit.AreaHits) != 1 || rHit.AreaHits[0].Shape != "cone" || rHit.AreaHits[0].DamageMult != 1.87 {
		t.Fatalf("expected 1.87x cone gaze after 500ms, got %+v", rHit.AreaHits)
	}
}
