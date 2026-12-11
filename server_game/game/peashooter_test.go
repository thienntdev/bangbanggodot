package game

import (
	"testing"
)

func newPeaShooterTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1011,
		TankID:  10000033,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000033),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPeaShooterRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000033)
	if _, ok := beh.(*PeaShooterBehavior); !ok {
		t.Fatalf("expected *PeaShooterBehavior for 10000033, got %T", beh)
	}
	cfg := GetTankConfig(10000033)
	if cfg == nil {
		t.Fatal("missing tank config for 10000033")
	}
	if cfg.Combat.EnergyAtk != 266 || cfg.Combat.EnergyPen != 30 {
		t.Fatalf("unexpected Pea Shooter stats: %+v", cfg.Combat)
	}
}

func TestPeaShooterPhotoTrapGatlingAndBomb(t *testing.T) {
	ctx := newPeaShooterTestCtx()
	beh := NewTankBehavior(10000033).(*PeaShooterBehavior)
	beh.OnSpawn(ctx)

	// 1. Photosynthesis after 2500ms stationary
	beh.mu.Lock()
	startStat := beh.stationarySinceMS
	beh.lastMPRegenMS = startStat + 2500
	beh.mu.Unlock()
	pStart := beh.OnTick(ctx, startStat+2500)
	if !beh.photosynthesis || len(pStart.Buffs) != 3 {
		t.Fatalf("expected photosynthesis start after 2.5s stationary, got %+v", pStart)
	}
	pTick := beh.OnTick(ctx, startStat+3000)
	if pTick.HealSelfMaxPct != 0.025 || pTick.MPGain != 5 {
		t.Fatalf("expected 2.5%% HP & +5 MP on photo tick, got %+v", pTick)
	}

	// 2. Gatling mode on/off (clears photosynthesis)
	sp := beh.OnUseSkill(ctx, 2, peaSkillSpace, 500, 500)
	if !beh.gatling || beh.photosynthesis || sp.DamageReducePct != 0.25 || len(sp.SlotSwaps) != 2 {
		t.Fatalf("unexpected Gatling start: %+v", sp)
	}
	gShot := beh.OnUseSkill(ctx, 0, peaBasicGatling, 900, 500)
	if gShot.BypassMPCost || len(gShot.Fires) != 1 || !gShot.Fires[0].ThroughWalls || gShot.Fires[0].StructureDmgMult != 0.25 || gShot.Fires[0].School != "energy" {
		t.Fatalf("unexpected Gatling shot (should cost MP, pierce walls, 0.25x struct): %+v", gShot)
	}
	bHit := beh.OnBulletHit(ctx, peaBasicNormal, 2002)
	if bHit.MPGain != 5 || len(bHit.Buffs) != 2 || bHit.Buffs[0].Stacks != 0 {
		t.Fatalf("expected +5 MP & 2 stackable bloodseed buffs on normal hit, got %+v", bHit)
	}
	gHit := beh.OnBulletHit(ctx, peaBasicGatling, 2002)
	if gHit.MPGain != 0 {
		t.Fatalf("expected 0 MP gain on gatling hit, got %+v", gHit)
	}
	spOff := beh.OnUseSkill(ctx, 2, peaSkillSpaceOff, 500, 500)
	if beh.gatling || !spOff.ClearDamageReduce || !spOff.BypassCooldown || len(spOff.SlotSwaps) != 2 || !spOff.SlotSwaps[1].PreserveCooldown {
		t.Fatalf("unexpected Gatling off (expected PreserveCooldown on slot 2): %+v", spOff)
	}

	// Auto-exit Gatling when MP < 10
	lowMP := newPeaShooterTestCtx()
	lowMP.MP = 20
	lowMP.HasMP = true
	_ = beh.OnUseSkill(lowMP, 2, peaSkillSpace, 500, 500)
	if !beh.gatling {
		t.Fatal("expected Gatling to turn on at 20 MP")
	}
	lowMP.MP = 0
	autoOff := beh.OnTick(lowMP, startStat+3500)
	if beh.gatling || !autoOff.ClearDamageReduce || len(autoOff.SlotSwaps) != 2 {
		t.Fatalf("expected Gatling to auto-exit when MP hits 0, got %+v", autoOff)
	}

	// 3. E trap arm & trigger
	eRes := beh.OnUseSkill(ctx, 1, peaSkillE, 600, 500)
	if !eRes.BypassMPCost || beh.eCount != 1 || len(beh.traps) != 1 {
		t.Fatalf("expected BypassMPCost, eCount=1 and 1 trap planted, got %+v", eRes)
	}
	beh.mu.Lock()
	armTime := beh.traps[0].armMS
	beh.mu.Unlock()
	armTick := beh.OnTick(ctx, armTime)
	if len(armTick.Objects) != 1 || len(armTick.AreaHits) != 1 || armTick.AreaHits[0].Radius != 72 {
		t.Fatalf("expected armed trap & 72px trigger check, got %+v", armTick)
	}
	cb := armTick.AreaHits[0].OnAreaHit(1)
	if cb.MPGain != 25 || !beh.traps[0].used {
		t.Fatalf("expected +25 MP & trap marked used on hit, got %+v", cb)
	}

	// 4. R bomb 2000ms -> 144px 2.78x energy + 0.5 lifesteal + 25 MP
	_ = beh.OnUseSkill(ctx, 10, peaSkillR, 700, 500)
	beh.mu.Lock()
	if len(beh.bombs) != 1 {
		beh.mu.Unlock()
		t.Fatalf("expected 1 active R bomb, got %d", len(beh.bombs))
	}
	explodeAt := beh.bombs[0].explodeAtMS
	beh.mu.Unlock()
	det := beh.OnTick(ctx, explodeAt)
	if len(det.AreaHits) != 1 || det.AreaHits[0].Radius != 144 || det.AreaHits[0].DamageMult != 2.78 || det.AreaHits[0].Lifesteal != 0.5 {
		t.Fatalf("unexpected R bomb explosion: %+v", det.AreaHits)
	}
}
