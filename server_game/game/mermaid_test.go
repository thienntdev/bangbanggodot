package game

import (
	"testing"
	"time"
)

func newMermaidTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 114,
		TankID:  10000065,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 750,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2350,
			MP:         100,
			MoveSpeed:  170,
			FireRateMS: 900,
			Combat: CombatStats{
				Attack:    107,
				Armor:     165,
				Pierce:    18,
				EnergyAtk: 256,
				EnergyDef: 138,
				EnergyPen: 28,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestMermaidRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000065)
	if _, ok := b.(*MermaidBehavior); !ok {
		t.Fatalf("expected *MermaidBehavior, got %T", b)
	}
	ctx := newMermaidTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != mmPassiveBuff {
		t.Fatalf("expected passive ocean will buff %d, got %+v", mmPassiveBuff, tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mmBasicWave || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic wave fire: %+v", basic.Fires)
	}

	// E geyser explodes at +800ms
	eRes := b.OnUseSkill(ctx, 1, 0, 750, 500)
	if len(eRes.Objects) != 1 || eRes.Objects[0].Template != mmSkillE {
		t.Fatalf("unexpected E geyser object: %+v", eRes.Objects)
	}
	eHit := b.OnTick(ctx, now+850)
	if len(eHit.AreaHits) != 1 || eHit.AreaHits[0].DamageMult != 2.16 {
		t.Fatalf("expected 2.16x geyser explosion at +800ms, got %+v", eHit.AreaHits)
	}

	// Space wave after 500ms windup
	sp := b.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp.Skills)
	}
	spFire := b.OnTick(ctx, time.Now().UnixMilli()+550)
	if len(spFire.Fires) != 1 || !spFire.Fires[0].Piercing || spFire.Fires[0].DamageMult != 4.44 {
		t.Fatalf("expected 4.44x piercing Space wave, got %+v", spFire.Fires)
	}

	// R burst + shield + CD refund
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Template != mmSkillR {
		t.Fatalf("unexpected R fire: %+v", rRes.Fires)
	}
	rHit := b.OnBulletHit(ctx, mmSkillR, 214)
	if len(rHit.AreaHits) != 1 || rHit.AreaHits[0].DamageMult != 2.05 {
		t.Fatalf("expected 2.05x R burst on hit, got %+v", rHit.AreaHits)
	}
	cb := rHit.AreaHits[0].OnAreaHit(1)
	if len(cb.Shields) != 1 || cb.Shields[0].Amount != 384 || cb.Cooldowns[0].CooldownMS != 3000 {
		t.Fatalf("unexpected R shield/cooldown refund callback: %+v", cb)
	}
}
