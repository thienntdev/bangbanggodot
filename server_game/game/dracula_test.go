package game

import (
	"testing"
	"time"
)

func newDraculaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 107,
		TankID:  10000057,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2425,
			MP:         100,
			MoveSpeed:  165,
			FireRateMS: 850,
			Combat: CombatStats{
				Attack:    238,
				Armor:     155,
				Pierce:    24,
				EnergyAtk: 107,
				EnergyDef: 182,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestDraculaRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000057)
	if _, ok := b.(*DraculaBehavior); !ok {
		t.Fatalf("expected *DraculaBehavior, got %T", b)
	}
	ctx := newDraculaTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != len(drPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on spawn, got %+v", len(drPassiveBuffs), tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != drBasicSonic || basic.Fires[0].School != "physical" {
		t.Fatalf("unexpected basic sonic fire: %+v", basic.Fires)
	}
	hitBasic := b.OnBulletHit(ctx, drBasicSonic, 207)
	if hitBasic.HealSelfMaxPct != 0.01 || len(hitBasic.Buffs) != 2 {
		t.Fatalf("expected DOT/regen buffs on basic hit, got %+v", hitBasic)
	}

	// E bat form: initial 0.68x -> 6 waves 0.66x -> end burst 0.95x
	eRes := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.AreaHits) != 1 || eRes.AreaHits[0].DamageMult != 0.68 || len(eRes.SlotSwaps) != 1 {
		t.Fatalf("unexpected E bat cast: %+v", eRes)
	}
	tBat := now + 500
	for w := 1; w <= 6; w++ {
		bt := b.OnTick(ctx, tBat)
		if len(bt.Fires) != 1 || bt.Fires[0].Template != drBulletBat || bt.Fires[0].DamageMult != 0.66 {
			t.Fatalf("wave %d expected 0.66x bat fire, got %+v", w, bt.Fires)
		}
		if w == 6 && (len(bt.AreaHits) != 1 || bt.AreaHits[0].DamageMult != 0.95) {
			t.Fatalf("expected 0.95x end bat burst at wave 6, got %+v", bt.AreaHits)
		}
		tBat += 500
	}

	// Space ritual 1.5s -> 3.58x
	sp := b.OnUseSkill(ctx, 2, 207, 650, 500)
	if len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space ritual cast: %+v", sp)
	}
	spEnd := b.OnTick(ctx, time.Now().UnixMilli()+1550)
	if len(spEnd.AreaHits) != 1 || spEnd.AreaHits[0].DamageMult != 3.58 {
		t.Fatalf("expected 3.58x ritual hit at +1500ms, got %+v", spEnd.AreaHits)
	}

	// R blood link 5s -> 6000ms CD
	rRes := b.OnUseSkill(ctx, 10, 207, 650, 500)
	if !rRes.BypassCooldown || len(rRes.Buffs) != 2 {
		t.Fatalf("unexpected R link cast: %+v", rRes)
	}
	rEnd := b.OnTick(ctx, time.Now().UnixMilli()+5100)
	if len(rEnd.Cooldowns) != 1 || rEnd.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected 6000ms R cooldown on link expiry, got %+v", rEnd.Cooldowns)
	}
}
