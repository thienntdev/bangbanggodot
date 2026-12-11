package game

import (
	"testing"
	"time"
)

func newKakashiTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 105,
		TankID:  10000055,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2225,
			MP:         150,
			MoveSpeed:  170,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    252,
				Armor:     147,
				Pierce:    49,
				EnergyAtk: 252,
				EnergyDef: 165,
				EnergyPen: 49,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestKakashiRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000055)
	if _, ok := b.(*KakashiBehavior); !ok {
		t.Fatalf("expected *KakashiBehavior, got %T", b)
	}
	ctx := newKakashiTestCtx()
	b.OnSpawn(ctx)

	sp := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if len(sp.Buffs) != len(kkPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on OnSpawnResult, got %+v", len(kkPassiveBuffs), sp.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != kkBasicDart {
		t.Fatalf("unexpected basic dart fire: %+v", basic.Fires)
	}

	// E empowers next basic into Thunder 330141
	eRes := b.OnUseSkill(ctx, 1, 205, 800, 500)
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("unexpected E cooldown: %+v", eRes.Cooldowns)
	}
	thRes := b.OnUseSkill(ctx, 0, 0, 750, 500)
	if len(thRes.Moves) != 1 || thRes.ImmuneMS != 500 {
		t.Fatalf("expected empowered thunder blink, got %+v", thRes)
	}
	thHit := b.OnTick(ctx, time.Now().UnixMilli()+550)
	if len(thHit.AreaHits) != 1 || thHit.AreaHits[0].Template != kkSkillThunder || thHit.AreaHits[0].School != "true" {
		t.Fatalf("expected thunder 120px true-dmg AOE after 500ms, got %+v", thHit.AreaHits)
	}

	// Space Kamui field -> ends at +3000ms with 3.39x blast
	spRes := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spRes.SlotSwaps) != 2 || spRes.SlotSwaps[1].SkillID != kkSkillSpClose {
		t.Fatalf("expected Kamui slot swap to %d, got %+v", kkSkillSpClose, spRes.SlotSwaps)
	}
	spEnd := b.OnTick(ctx, time.Now().UnixMilli()+3100)
	foundBlast := false
	for _, ah := range spEnd.AreaHits {
		if ah.DamageMult == 3.39 && ah.Radius == 192 {
			foundBlast = true
		}
	}
	if !foundBlast {
		t.Fatalf("expected 3.39x Kamui blast at +3000ms, got %+v", spEnd.AreaHits)
	}

	// R dash + counter substitute on skill damage
	rRes := b.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].DamageMult != 1.75 {
		t.Fatalf("unexpected R dash result: %+v", rRes)
	}
	sub := b.OnTakeDamage(ctx, 205, 100, true)
	if sub.ImmuneMS != 500 || len(sub.Objects) != 1 || sub.Objects[0].Template != kkObjWood {
		t.Fatalf("expected substitute wood and 500ms immunity on skill damage, got %+v", sub)
	}
}
