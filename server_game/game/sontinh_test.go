package game

import (
	"testing"
	"time"
)

func newSonTinhTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 101,
		TankID:  10000051,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2575,
			MP:         100,
			MoveSpeed:  155,
			FireRateMS: 600,
			Combat: CombatStats{
				Attack:    257,
				Armor:     144,
				Pierce:    30,
				EnergyAtk: 107,
				EnergyDef: 159,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSonTinhRegistration(t *testing.T) {
	b := NewTankBehavior(10000051)
	if _, ok := b.(*SonTinhBehavior); !ok {
		t.Fatalf("expected *SonTinhBehavior, got %T", b)
	}
}

func TestSonTinhBasicAndRageVolley(t *testing.T) {
	b := NewTankBehavior(10000051)
	ctx := newSonTinhTestCtx()
	b.OnSpawn(ctx)

	res := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(res.Fires) != 1 || res.Fires[0].Template != sonBasicSpear {
		t.Fatalf("expected 1 spear fire, got %+v", res.Fires)
	}
	if res.Fires[0].DamageMult != 1.5 || res.Fires[0].Lifesteal != 0.25 {
		t.Fatalf("unexpected normal spear stats: %+v", res.Fires[0])
	}

	eRes := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.Buffs) != len(sonRageBuffs) || !eRes.BypassCooldown {
		t.Fatalf("unexpected E skill result: %+v", eRes)
	}

	fanRes := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(fanRes.Fires) != 3 {
		t.Fatalf("expected 3 fan fires in rage, got %d", len(fanRes.Fires))
	}
	if fanRes.Fires[0].Lifesteal != 0.50 || fanRes.Fires[0].Budget == nil {
		t.Fatalf("expected 0.50 lifesteal and shared budget in rage: %+v", fanRes.Fires[0])
	}

	now := time.Now().UnixMilli()
	endTick := b.OnTick(ctx, now+4100)
	if len(endTick.Cooldowns) != 1 || endTick.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected 8000ms E cooldown on expiry, got %+v", endTick.Cooldowns)
	}
}

func TestSonTinhSpaceAndCurseLifecycle(t *testing.T) {
	b := NewTankBehavior(10000051)
	ctx := newSonTinhTestCtx()
	b.OnSpawn(ctx)

	spRes := b.OnUseSkill(ctx, 2, 0, 750, 500)
	if len(spRes.Moves) != 1 || spRes.ImmuneMS != 2600 {
		t.Fatalf("unexpected space cast result: %+v", spRes)
	}

	// Cannot basic attack during gathering phase
	if blocked := b.OnUseSkill(ctx, 0, 0, 800, 500); len(blocked.Fires) != 0 {
		t.Fatalf("expected basic attack blocked during gathering, got %+v", blocked.Fires)
	}

	now := time.Now().UnixMilli()
	landTick := b.OnTick(ctx, now+1050)
	if len(landTick.AreaHits) != 1 || landTick.AreaHits[0].DamageMult != 3.51 {
		t.Fatalf("expected 3.51x landing AOE at +1000ms, got %+v", landTick.AreaHits)
	}

	activeTick := b.OnTick(ctx, now+2650)
	if len(activeTick.Buffs) != len(sonActiveBuffs) {
		t.Fatalf("expected active form buffs at +2600ms, got %+v", activeTick.Buffs)
	}

	boulderRes := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(boulderRes.Fires) != 1 || boulderRes.Fires[0].Template != sonBasicBoulder {
		t.Fatalf("expected boulder basic attack in active form, got %+v", boulderRes.Fires)
	}

	hitRes := b.OnBulletHit(ctx, sonBasicBoulder, 202)
	if len(hitRes.AreaHits) != 1 || hitRes.AreaHits[0].Radius != 120 {
		t.Fatalf("expected 120px boulder splash on hit, got %+v", hitRes.AreaHits)
	}

	rRes := b.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("expected 10000ms R cooldown, got %+v", rRes.Cooldowns)
	}
	rTickEnd := b.OnTick(ctx, now+4100)
	if len(rTickEnd.AreaHits) == 0 {
		t.Fatalf("expected R curse timeline area hits")
	}
}
