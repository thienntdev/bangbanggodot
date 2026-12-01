package game

import (
	"testing"
)

func newGiongTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1020,
		TankID:  10000043,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000043),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestGiongRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000043)
	if _, ok := beh.(*GiongBehavior); !ok {
		t.Fatalf("expected *GiongBehavior for 10000043, got %T", beh)
	}
	cfg := GetTankConfig(10000043)
	if cfg == nil {
		t.Fatal("missing tank config for 10000043")
	}
	if cfg.Combat.Attack != 261 || cfg.Combat.Pierce != 32 || cfg.HP != 2425 {
		t.Fatalf("unexpected Thanh Giong stats: %+v", cfg)
	}
}

func TestGiong3ShotPassiveEPierceSpaceHomingAndRCleanse(t *testing.T) {
	ctx := newGiongTestCtx()
	beh := NewTankBehavior(10000043).(*GiongBehavior)
	beh.OnSpawn(ctx)

	// 0. 3-shot basic cycle: 317100 -> 317100 -> 317102 (bamboo blast 144px 2.5x)
	b1 := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	b2 := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	b3 := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if b1.Fires[0].Template != giongBasicNormal || b2.Fires[0].Template != giongBasicNormal || b3.Fires[0].Template != giongBasicBamboo {
		t.Fatalf("unexpected 3-shot basic cycle: %d, %d, %d", b1.Fires[0].Template, b2.Fires[0].Template, b3.Fires[0].Template)
	}
	b3Hit := beh.OnBulletHit(ctx, giongBasicBamboo, 2002)
	if len(b3Hit.AreaHits) != 1 || b3Hit.AreaHits[0].Radius != 144 || b3Hit.AreaHits[0].DamageMult != 2.5 {
		t.Fatalf("expected 144px 2.5x bamboo blast on 3rd shot, got %+v", b3Hit)
	}

	// 1. E (317201): piercing 2.15x physical + 1s stun 317211
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || len(eRes.Fires) != 1 || !eRes.Fires[0].Piercing || eRes.Fires[0].DamageMult != 2.15 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	eHit := beh.OnBulletHit(ctx, giongSkillE, 2002)
	if len(eHit.Buffs) != 1 || eHit.Buffs[0].TemplateID != giongBuffEStun {
		t.Fatalf("expected stun 317211 on E hit, got %+v", eHit)
	}

	// 2. Space (317301): 1000ms windup -> homing 3.0x + 168px 2.0x blast
	sp := beh.OnUseSkill(ctx, 2, 2002, 900, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	spFire := sp.Delayed[0].Run()
	if len(spFire.Fires) != 1 || spFire.Fires[0].TargetID != 2002 || spFire.Fires[0].DamageMult != 3.0 {
		t.Fatalf("unexpected Space homing missile: %+v", spFire)
	}
	spHit := beh.OnBulletHit(ctx, giongSkillSpace, 2002)
	if len(spHit.AreaHits) != 1 || spHit.AreaHits[0].Radius != 168 || spHit.AreaHits[0].DamageMult != 2.0 {
		t.Fatalf("unexpected Space blast AOE: %+v", spHit)
	}

	// 3. R (317401): CleanseCC + 3 buffs + 50ms fire + 3 enhanced basics (+25% range)
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if !rRes.BypassMPCost || !rRes.CleanseCC || len(rRes.Buffs) != 3 || len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R cast: %+v", rRes)
	}
	rFire := rRes.Delayed[0].Run()
	if len(rFire.Fires) != 1 || rFire.Fires[0].Template != giongSkillR {
		t.Fatalf("expected immediate R shot after 50ms, got %+v", rFire)
	}
}
