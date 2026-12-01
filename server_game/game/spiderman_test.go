package game

import (
	"testing"
)

func newSpiderManTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1006,
		TankID:  10000008,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000008),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSpiderManRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000008)
	if _, ok := beh.(*SpiderManBehavior); !ok {
		t.Fatalf("expected *SpiderManBehavior for 10000008, got %T", beh)
	}
	cfg := GetTankConfig(10000008)
	if cfg == nil {
		t.Fatal("missing tank config for 10000008")
	}
	if cfg.Combat.EnergyAtk != 271 || cfg.Combat.EnergyPen != 55 {
		t.Fatalf("unexpected Spider Man stats: %+v", cfg.Combat)
	}
}

func TestSpiderManRChargesEnhancedBasicAndWebReset(t *testing.T) {
	ctx := newSpiderManTestCtx()
	beh := NewTankBehavior(10000008).(*SpiderManBehavior)
	beh.OnSpawn(ctx)

	// Cast R -> consumes 1 of 3 charges, swaps slot 0 to 303131
	r0 := beh.OnUseSkill(ctx, 10, spiderSkillR, 700, 500)
	if beh.rCount != 2 || len(r0.SlotSwaps) != 1 || r0.SlotSwaps[0].SkillID != spiderBasicEnhanced {
		t.Fatalf("expected rCount=2 and slot 0 swap to 303131, got rCount=%d, %+v", beh.rCount, r0)
	}
	shot := r0.Delayed[0].Run()
	if len(shot.Fires) != 1 || shot.Fires[0].DamageMult != 1.05 || shot.Fires[0].School != "energy" {
		t.Fatalf("unexpected R fire: %+v", shot.Fires)
	}
	web := shot.Delayed[0].Run()
	if len(web.Objects) != 1 || web.Objects[0].Template != spiderSkillRWeb || len(beh.webs) != 1 {
		t.Fatalf("expected R web SceneItem 303402, got %+v", web.Objects)
	}

	// Enhanced basic 303131 -> swaps back to 303100, fires 1.5x energy, hit grants 500ms ImmuneMS
	eb := beh.OnUseSkill(ctx, 0, spiderBasicEnhanced, 800, 500)
	if len(eb.SlotSwaps) != 1 || eb.SlotSwaps[0].SkillID != spiderBasicNormal {
		t.Fatalf("expected slot 0 reset to 303100, got %+v", eb.SlotSwaps)
	}
	ebFire := eb.Delayed[0].Run()
	if len(ebFire.Fires) != 1 || ebFire.Fires[0].DamageMult != 1.5 || ebFire.Fires[0].School != "energy" {
		t.Fatalf("unexpected enhanced basic fire: %+v", ebFire.Fires)
	}
	ebHit := beh.OnBulletHit(ctx, spiderBasicEnhanced, 2002)
	if ebHit.ImmuneMS != 500 || len(ebHit.Moves) != 1 {
		t.Fatalf("expected 500ms ImmuneMS and pull move on 303131 hit, got %+v", ebHit)
	}

	// E dash through R web -> resets E CD to 0, OnAreaHit grants +25 MP & heal
	eRes := beh.OnUseSkill(ctx, 1, spiderSkillE, 800, 500)
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected E CD reset to 0 when dashing through web, got %+v", eRes.Cooldowns)
	}
	cb := eRes.AreaHits[0].OnAreaHit(1)
	if cb.MPGain != 25 || cb.HealSelfMaxPct <= 0 {
		t.Fatalf("expected +25 MP and heal on E hit, got %+v", cb)
	}
}

func TestSpiderManSpaceFieldAndRegen(t *testing.T) {
	ctx := newSpiderManTestCtx()
	beh := NewTankBehavior(10000008).(*SpiderManBehavior)
	beh.OnSpawn(ctx)

	sp := beh.OnUseSkill(ctx, 2, spiderSkillSpace, 500, 500)
	if !sp.BypassMPCost || len(sp.Objects) != 1 || sp.Objects[0].Template != spiderSkillSpacePre {
		t.Fatalf("unexpected Space pre-field: %+v", sp)
	}
	open := sp.Delayed[0].Run()
	if len(open.Objects) != 1 || open.Objects[0].Template != spiderSkillSpace || len(beh.fields) != 1 {
		t.Fatalf("expected Space field 303301 open, got %+v", open.Objects)
	}

	// OnTick inside field -> +5 MP regen + 20 MP field bonus + 0.6x energy AOE + CD reduction
	beh.mu.Lock()
	tTick := beh.fields[0].nextTick
	beh.lastMPRegenMS = tTick - 1000
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tTick)
	if tk.MPGain != 25 || len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.6 || len(tk.CooldownPcts) != 2 {
		t.Fatalf("unexpected Space field tick inside radius: %+v", tk)
	}
}
