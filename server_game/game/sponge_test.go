package game

import (
	"testing"
	"time"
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
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != 1 || spawn.Buffs[0].TemplateID != spongePassiveBuff {
		t.Fatalf("expected passive buff 319101 on spawn, got %+v", spawn.Buffs)
	}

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

	// 1. E (319201): ThroughWalls/IgnoreActors lob -> OnEnd 96px ExactCenter 1.7x energy + stun 319211 -> passive heal + soap
	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Fires) != 1 || !eRes.Fires[0].IgnoreActors || !eRes.Fires[0].ThroughWalls || eRes.Fires[0].OnEnd == nil {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	ePop := eRes.Fires[0].OnEnd(800, 500)
	if len(ePop.AreaHits) != 1 || ePop.AreaHits[0].Radius != 96 || !ePop.AreaHits[0].ExactCenter || ePop.AreaHits[0].DamageMult != 1.7 || ePop.AreaHits[0].OnHitBuffs[0] != spongeBuffEStun {
		t.Fatalf("unexpected E bubble burst: %+v", ePop)
	}
	pRes := ePop.AreaHits[0].OnAreaHitHPLoss(1)
	if pRes.HealSelfMaxPct != 0.1 || len(pRes.Fires) != 1 || pRes.Fires[0].Template != spongeSoapObj || !pRes.Fires[0].ThroughWalls || pRes.Fires[0].OnEnd == nil {
		t.Fatalf("expected 10%% MaxHP heal + soap lob on hit, got %+v", pRes)
	}
	soapLand := pRes.Fires[0].OnEnd(572, 500)
	if len(soapLand.Objects) != 1 || soapLand.Objects[0].Template != spongeSoapObj || soapLand.Objects[0].LifeMS != 8000 {
		t.Fatalf("unexpected soap landing: %+v", soapLand)
	}
	soapLand.Objects[0].OnSpawned(9001)

	// Pickup by enemy after 50ms -> removes soap object + roots enemy 319104
	pickCtx := newSpongeTestCtx()
	pickCtx.Actors = []ActorPosSnapshot{{ID: 2002, Camp: 2, X: 580, Y: 500, Alive: true}}
	pick := beh.OnTick(pickCtx, time.Now().UnixMilli()+100)
	if len(pick.Objects) != 1 || !pick.Objects[0].Remove || pick.Objects[0].ObjectID != 9001 || len(pick.Buffs) != 1 || pick.Buffs[0].TemplateID != spongeBuffSoapRoot {
		t.Fatalf("expected soap pickup to remove object 9001 and root enemy 319104, got %+v", pick)
	}

	// 2. Space (319301): 288px ExactCenter 3.8x energy + confusion 319311
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sp.BypassMPCost || len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 288 || !sp.AreaHits[0].ExactCenter || sp.AreaHits[0].DamageMult != 3.8 || sp.AreaHits[0].OnHitBuffs[0] != spongeBuffSpConf {
		t.Fatalf("unexpected Space blast: %+v", sp)
	}
}
