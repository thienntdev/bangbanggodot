package game

import (
	"testing"
)

func newSpongeTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1022,
		TankID:  10000045,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000045),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSpongeRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000045)
	if _, ok := beh.(*SpongeBehavior); !ok {
		t.Fatalf("expected *SpongeBehavior for 10000045, got %T", beh)
	}
	cfg := GetTankConfig(10000045)
	if cfg == nil {
		t.Fatal("missing tank config for 10000045")
	}
	if cfg.Combat.EnergyAtk != 201 || cfg.Combat.EnergyPen != 34 || cfg.HP != 4250 {
		t.Fatalf("unexpected Sponge stats: %+v", cfg)
	}
}

func TestSpongeBasicEBubbleSpaceConfusionAndSoapPassive(t *testing.T) {
	ctx := newSpongeTestCtx()
	beh := NewTankBehavior(10000045).(*SpongeBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 319100: 1.0x energy
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// No R skill (slot 10)
	r := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Fires) != 0 || len(r.AreaHits) != 0 {
		t.Fatalf("expected empty result for slot 10 on Sponge, got %+v", r)
	}

	// 1. E (319201): 1000ms lob -> 96px 1.7x energy + stun 319211 -> passive heal + soap
	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Fires) != 1 || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	ePop := eRes.Delayed[0].Run()
	if len(ePop.AreaHits) != 1 || ePop.AreaHits[0].Radius != 96 || ePop.AreaHits[0].DamageMult != 1.7 || ePop.AreaHits[0].OnHitBuffs[0] != spongeBuffEStun {
		t.Fatalf("unexpected E bubble burst: %+v", ePop)
	}
	pRes := ePop.AreaHits[0].OnAreaHit(1)
	if pRes.HealSelfMaxPct != 0.1 || len(pRes.Fires) != 1 || pRes.Fires[0].Template != spongeSoapObj || len(pRes.Delayed) != 1 {
		t.Fatalf("expected 10%% MaxHP heal + soap lob on hit, got %+v", pRes)
	}
	soapLand := pRes.Delayed[0].Run()
	if len(soapLand.Objects) != 1 || soapLand.Objects[0].Template != spongeSoapObj || soapLand.Objects[0].LifeMS != 8000 {
		t.Fatalf("unexpected soap landing: %+v", soapLand)
	}

	// 2. Space (319301): 288px 3.8x energy + confusion 319311
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sp.BypassMPCost || len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 288 || sp.AreaHits[0].DamageMult != 3.8 || sp.AreaHits[0].OnHitBuffs[0] != spongeBuffSpConf {
		t.Fatalf("unexpected Space blast: %+v", sp)
	}
}
