package game

import (
	"testing"
	"time"
)

func newNoelTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 104,
		TankID:  10000054,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2575,
			MP:         100,
			MoveSpeed:  160,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    107,
				Armor:     143,
				Pierce:    18,
				EnergyAtk: 238,
				EnergyDef: 153,
				EnergyPen: 29,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestNoelRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000054)
	if _, ok := b.(*NoelBehavior); !ok {
		t.Fatalf("expected *NoelBehavior, got %T", b)
	}
	ctx := newNoelTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != noelPassiveGift {
		t.Fatalf("expected passive gift buff %d, got %+v", noelPassiveGift, tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != noelBasicSnow || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic snow fire: %+v", basic.Fires)
	}

	// E skill: 50ms windup + gift object + piercing 2.25x
	eRes := b.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Objects) != 1 || len(eRes.Skills) != 1 || eRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eFire := b.OnTick(ctx, now+60)
	if len(eFire.Fires) != 1 || !eFire.Fires[0].Piercing || eFire.Fires[0].DamageMult != 2.25 || eFire.HealSelfMaxPct <= 0 {
		t.Fatalf("unexpected E fire after 50ms: %+v", eFire)
	}

	// Space box hit + lock after 830ms
	spRes := b.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(spRes.Fires) != 1 || spRes.Fires[0].Template != noelSkillSpace {
		t.Fatalf("unexpected Space fire: %+v", spRes.Fires)
	}
	hitSp := b.OnBulletHit(ctx, noelSkillSpace, 204)
	if len(hitSp.Buffs) != 2 {
		t.Fatalf("expected 2 box timer buffs on hit, got %+v", hitSp.Buffs)
	}
	boxTick := b.OnTick(ctx, time.Now().UnixMilli()+900)
	if len(boxTick.Objects) != 1 || boxTick.Objects[0].Template != noelObjBox || len(boxTick.Buffs) != len(noelBoxLockBuffs) {
		t.Fatalf("expected NoelBox spawn and lock buffs after 830ms, got %+v", boxTick)
	}

	// R snowball 1.65x 120px
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Objects) != 1 || len(rRes.Skills) != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rFire := b.OnTick(ctx, time.Now().UnixMilli()+60)
	if len(rFire.Fires) != 1 || rFire.Fires[0].Template != noelSkillR {
		t.Fatalf("unexpected R fire after 50ms: %+v", rFire.Fires)
	}
	hitR := b.OnBulletHit(ctx, noelSkillR, 205)
	if len(hitR.AreaHits) != 1 || hitR.AreaHits[0].DamageMult != 1.65 || hitR.AreaHits[0].Radius != 120 {
		t.Fatalf("expected 1.65x 120px R explosion, got %+v", hitR.AreaHits)
	}
}
