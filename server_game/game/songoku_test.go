package game

import (
	"testing"
)

func newSongokuTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1019,
		TankID:  10000042,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000042),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSongokuRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000042)
	if _, ok := beh.(*SongokuBehavior); !ok {
		t.Fatalf("expected *SongokuBehavior for 10000042, got %T", beh)
	}
	cfg := GetTankConfig(10000042)
	if cfg == nil {
		t.Fatal("missing tank config for 10000042")
	}
	if cfg.Combat.EnergyAtk != 247 || cfg.Combat.EnergyPen != 38 || cfg.HP != 3203 {
		t.Fatalf("unexpected Songoku stats: %+v", cfg)
	}
}

func TestSongokuBasicETeleportSpaceTransformAndNoR(t *testing.T) {
	ctx := newSongokuTestCtx()
	beh := NewTankBehavior(10000042).(*SongokuBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 316100: 1.0x energy
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// No R skill (slot 10)
	r := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Fires) != 0 || len(r.AreaHits) != 0 || len(r.Skills) != 0 {
		t.Fatalf("expected empty result for slot 10 on Songoku, got %+v", r)
	}

	// 1. E (316201): 1000ms delay -> MoveType=5 + 2.0x energy + stun 316213
	eRes := beh.OnUseSkill(ctx, 1, 2002, 700, 500)
	if !eRes.BypassMPCost || len(eRes.Delayed) != 1 || len(eRes.Buffs) != 1 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	eDone := eRes.Delayed[0].Run()
	if len(eDone.Moves) != 1 || eDone.Moves[0].MoveType != 5 || len(eDone.AreaHits) != 1 || eDone.AreaHits[0].DamageMult != 2.0 || eDone.AreaHits[0].OnHitBuffs[0] != gokuBuffEStun {
		t.Fatalf("unexpected E teleport result: %+v", eDone)
	}

	// 2. Space (316301): 144px 2.0x energy + push + Saiyan form level 2 (2.3x dmg, 40% DR)
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sp.BypassMPCost || len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 144 || !sp.AreaHits[0].PushTargets {
		t.Fatalf("unexpected Space cast: %+v", sp)
	}
	formRes := sp.AreaHits[0].OnAreaHit(2)
	if formRes.DamageReducePct != 0.4 || formRes.DamageReduceMS != 12000 {
		t.Fatalf("expected 40%% DR for 2-enemy Saiyan form, got %+v", formRes)
	}

	// While transformed (level 2 -> 2.3x), basic attack deals 2.3x energy
	bForm := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if bForm.Fires[0].DamageMult != 2.3 {
		t.Fatalf("expected 2.3x basic attack in form level 2, got %f", bForm.Fires[0].DamageMult)
	}
}
