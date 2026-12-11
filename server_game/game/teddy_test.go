package game

import (
	"testing"
)

func newTeddyTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1010,
		TankID:  10000032,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000032),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestTeddyRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000032)
	if _, ok := beh.(*TeddyBehavior); !ok {
		t.Fatalf("expected *TeddyBehavior for 10000032, got %T", beh)
	}
	cfg := GetTankConfig(10000032)
	if cfg == nil {
		t.Fatal("missing tank config for 10000032")
	}
	if cfg.Combat.EnergyAtk != 190 || cfg.Combat.EnergyPen != 31 {
		t.Fatalf("unexpected Teddy stats: %+v", cfg.Combat)
	}
}

func TestTeddyBasicDebuffsEAndSpace(t *testing.T) {
	ctx := newTeddyTestCtx()
	beh := NewTankBehavior(10000032).(*TeddyBehavior)
	beh.OnSpawn(ctx)

	// Basic hit applies 3 debuffs (armor, edef, slow)
	bHit := beh.OnBulletHit(ctx, teddyBasicNormal, 2002)
	if len(bHit.Buffs) != 3 {
		t.Fatalf("expected 3 debuffs on basic hit, got %+v", bHit.Buffs)
	}

	// E: CleanseCC + 20% MaxHP heal
	eRes := beh.OnUseSkill(ctx, 1, teddySkillE, 500, 500)
	if !eRes.BypassMPCost || !eRes.CleanseCC || eRes.HealSelfMaxPct != 0.20 {
		t.Fatalf("unexpected E result: %+v", eRes)
	}

	// Space: 1000ms travel -> 216px 3.79x energy + 144px 4 debuffs
	sp := beh.OnUseSkill(ctx, 2, teddySkillSpace, 800, 500)
	if !sp.BypassMPCost || len(sp.Fires) != 1 || !sp.Fires[0].IgnoreActors || !sp.Fires[0].ThroughWalls {
		t.Fatalf("unexpected Space launch: %+v", sp)
	}
	det := sp.Delayed[0].Run()
	if len(det.AreaHits) != 2 {
		t.Fatalf("expected outer 216px & inner 144px AreaHits, got %d", len(det.AreaHits))
	}
	if det.AreaHits[0].Radius != 216 || det.AreaHits[0].DamageMult != 3.79 || det.AreaHits[0].School != "energy" {
		t.Fatalf("unexpected outer Space explosion: %+v", det.AreaHits[0])
	}
	if det.AreaHits[1].Radius != 144 || len(det.AreaHits[1].OnHitBuffs) != 4 {
		t.Fatalf("unexpected inner Space debuffs: %+v", det.AreaHits[1])
	}
}
