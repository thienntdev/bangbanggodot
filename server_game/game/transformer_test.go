package game

import (
	"testing"
)

func newTransformerTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1026,
		TankID:  10000049,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000049),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestTransformerRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000049)
	if _, ok := beh.(*TransformerBehavior); !ok {
		t.Fatalf("expected *TransformerBehavior for 10000049, got %T", beh)
	}
	cfg := GetTankConfig(10000049)
	if cfg == nil {
		t.Fatal("missing tank config for 10000049")
	}
	if cfg.Combat.EnergyAtk != 264 || cfg.Combat.EnergyPen != 29 || cfg.HP != 2600 {
		t.Fatalf("unexpected Transformer stats: %+v", cfg)
	}
}

func TestTransformerBasicERReactionAndSpaceBeam(t *testing.T) {
	ctx := newTransformerTestCtx()
	beh := NewTankBehavior(10000049).(*TransformerBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 324100: 1.0x energy
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (324201): 100ms windup -> fire -> hit 144px 2.12x + E mark
	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Delayed) != 1 || eRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eFire := eRes.Delayed[0].Run()
	if len(eFire.Fires) != 1 || eFire.Fires[0].Template != tfSkillE {
		t.Fatalf("unexpected E fire: %+v", eFire)
	}
	eHit := beh.OnBulletHit(ctx, tfSkillE, 2002)
	if len(eHit.AreaHits) != 1 || eHit.AreaHits[0].Radius != 144 || eHit.AreaHits[0].DamageMult != 2.12 {
		t.Fatalf("unexpected E blast: %+v", eHit)
	}

	// 2. R (324401) hits same target -> triggers E<->R reaction (stun 324411 + amp 324413) & reduces E CD
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rFire := rRes.Delayed[0].Run()
	if len(rFire.Fires) != 1 || !rFire.Fires[0].Piercing || rFire.Fires[0].DamageMult != 1.92 {
		t.Fatalf("unexpected R piercing shot: %+v", rFire)
	}
	rHit := beh.OnBulletHit(ctx, tfSkillR, 2002)
	if len(rHit.CooldownPcts) != 1 || len(rHit.Buffs) < 7 {
		t.Fatalf("expected E<->R reaction buffs & E CD reduction, got %+v", rHit)
	}

	// 3. Space (324301): 100ms windup -> Object 324301 -> 1000ms beam 192px 2.5x (1.5x vs 324413) + stun 324313
	sp := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	spObj := sp.Delayed[0].Run()
	if len(spObj.Objects) != 1 || spObj.Objects[0].Template != tfSkillSpace || len(spObj.Delayed) != 1 {
		t.Fatalf("unexpected Space object placement: %+v", spObj)
	}
	spBeam := spObj.Delayed[0].Run()
	if len(spBeam.AreaHits) != 1 || spBeam.AreaHits[0].Radius != 192 || spBeam.AreaHits[0].DamageMult != 2.5 || spBeam.AreaHits[0].MarkBuff != tfBuffReactAmp || spBeam.AreaHits[0].MarkBonusMult != 1.5 {
		t.Fatalf("unexpected Space beam AOE: %+v", spBeam)
	}
}
