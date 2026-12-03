package game

import (
	"testing"
)

func newDarkKnightTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1008,
		TankID:  10000030,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000030),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestDarkKnightRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000030)
	if _, ok := beh.(*DarkKnightBehavior); !ok {
		t.Fatalf("expected *DarkKnightBehavior for 10000030, got %T", beh)
	}
	cfg := GetTankConfig(10000030)
	if cfg == nil {
		t.Fatal("missing tank config for 10000030")
	}
	if cfg.Combat.Attack != 254 || cfg.Combat.Pierce != 32 {
		t.Fatalf("unexpected Dark Knight stats: %+v", cfg.Combat)
	}
}

func TestDarkKnightStealthPoisonSpaceAndR(t *testing.T) {
	ctx := newDarkKnightTestCtx()
	beh := NewTankBehavior(10000030).(*DarkKnightBehavior)
	beh.OnSpawn(ctx)

	// E: stealth 5000ms
	eRes := beh.OnUseSkill(ctx, 1, dkSkillE, 500, 500)
	if !eRes.BypassMPCost || !beh.stealthActive || len(eRes.Buffs) != 5 {
		t.Fatalf("expected 5 stealth buffs & stealthActive=true, got %+v", eRes)
	}

	// Basic attack breaks stealth and starts 8000ms E cooldown, fires 1.5x physical at 1243 px/s with 500ms Slot 0 CD
	bRes := beh.OnUseSkill(ctx, 0, dkBasicNormal, 800, 500)
	if beh.stealthActive || len(bRes.Cooldowns) != 2 || bRes.Cooldowns[0].CooldownMS != 8000 || bRes.Cooldowns[1].CooldownMS != 500 {
		t.Fatalf("expected stealth break (8000ms E CD) & 500ms Slot 0 CD on basic attack, got %+v", bRes.Cooldowns)
	}
	if len(bRes.Fires) != 1 || bRes.Fires[0].DamageMult != 1.5 || bRes.Fires[0].Speed != 1243 || bRes.Fires[0].School != "physical" {
		t.Fatalf("unexpected basic fire: %+v", bRes.Fires)
	}

	// Poison stacking 1 -> 2 -> 3 (index 2 is the newly applied poison tier after 2 removals)
	h1 := beh.OnBulletHit(ctx, dkBasicNormal, 2002)
	h2 := beh.OnBulletHit(ctx, dkBasicNormal, 2002)
	h3 := beh.OnBulletHit(ctx, dkBasicNormal, 2002)
	if h1.Buffs[2].TemplateID != dkBuffPoison1 || h2.Buffs[2].TemplateID != dkBuffPoison2 || h3.Buffs[2].TemplateID != dkBuffPoison3 {
		t.Fatalf("unexpected poison progression: h1=%+v h2=%+v h3=%+v", h1.Buffs, h2.Buffs, h3.Buffs)
	}

	// Space: 240px 90deg cone + 192px backward jump
	sp := beh.OnUseSkill(ctx, 2, dkSkillSpace, 800, 500)
	if !sp.BypassMPCost || len(sp.Moves) != 1 || sp.Moves[0].DestX != 500-192 {
		t.Fatalf("expected 192px backward jump to X=308, got %+v", sp.Moves)
	}
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 240 || sp.AreaHits[0].AngleDeg != 90 || !sp.AreaHits[0].NoDamage || !sp.AreaHits[0].SkipStructures {
		t.Fatalf("unexpected Space cone hit: %+v", sp.AreaHits)
	}

	// R: 5 piercing + through-walls darts (PierceDecay=0.5) fired from live pos via OnTick + channel end
	rRes := beh.OnUseSkill(ctx, 10, dkSkillR, 800, 500)
	if !rRes.BypassMPCost || beh.rDartsLeft != 5 {
		t.Fatalf("expected BypassMPCost and 5 queued R darts, got rDartsLeft=%d, %+v", beh.rDartsLeft, rRes)
	}
	beh.mu.Lock()
	tDart := beh.rNextDartMS
	beh.mu.Unlock()
	movedCtx := *ctx
	movedCtx.PosX = 540
	d0 := beh.OnTick(&movedCtx, tDart)
	if len(d0.Fires) != 1 || !d0.Fires[0].Piercing || d0.Fires[0].PierceDecay != 0.5 || !d0.Fires[0].ThroughWalls || d0.Fires[0].Speed != 857 || d0.Fires[0].StartX != 540 {
		t.Fatalf("unexpected R piercing dart from live pos: %+v", d0.Fires)
	}
	end := beh.OnTick(&movedCtx, tDart+1000)
	if len(end.SkillStops) != 1 || len(end.Buffs) != 4 {
		t.Fatalf("expected R channel stop & 4 buff removals, got %+v", end)
	}
}
