package game

import (
	"testing"
)

func newLegolasTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1018,
		TankID:  10000041,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000041),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestLegolasRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000041)
	if _, ok := beh.(*LegolasBehavior); !ok {
		t.Fatalf("expected *LegolasBehavior for 10000041, got %T", beh)
	}
	cfg := GetTankConfig(10000041)
	if cfg == nil {
		t.Fatal("missing tank config for 10000041")
	}
	if cfg.Combat.Attack != 266 || cfg.Combat.Pierce != 27 || cfg.HP != 2275 {
		t.Fatalf("unexpected Legolas stats: %+v", cfg)
	}
}

func TestLegolasMarksE3ChargesSpaceRootAndRRain(t *testing.T) {
	ctx := newLegolasTestCtx()
	beh := NewTankBehavior(10000041).(*LegolasBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 315100: 1.5x physical, stacks 315101..315103 & grants 315121
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "physical" || b.Fires[0].DamageMult != 1.5 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}
	h1 := beh.OnBulletHit(ctx, legBasicNormal, 2002)
	h2 := beh.OnBulletHit(ctx, legBasicNormal, 2002)
	h3 := beh.OnBulletHit(ctx, legBasicNormal, 2002)
	if h1.Buffs[len(h1.Buffs)-2].TemplateID != legMark1 ||
		h2.Buffs[len(h2.Buffs)-2].TemplateID != legMark2 ||
		h3.Buffs[len(h3.Buffs)-2].TemplateID != legMark3 {
		t.Fatalf("unexpected mark progression: h1=%+v h2=%+v h3=%+v", h1.Buffs, h2.Buffs, h3.Buffs)
	}

	// 1. E (315201): 3 charges, piercing 2.01x, detonates 3-stack mark (400ms blast 144px 2.0x)
	e1 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	e2 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	e3 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	e4 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Fires) != 1 || !e1.Fires[0].Piercing || e1.Fires[0].DamageMult != 2.01 ||
		len(e2.Fires) != 1 || len(e3.Fires) != 1 || len(e4.Fires) != 0 {
		t.Fatalf("unexpected E 3-charge behavior: e1=%+v e4=%+v", e1, e4)
	}
	det := beh.OnBulletHit(ctx, legSkillE, 2002)
	if len(det.Delayed) != 1 || len(det.Objects) != 1 || det.Objects[0].Template != legMarkBlast {
		t.Fatalf("expected 3-stack mark blast on E hit, got %+v", det)
	}
	blast := det.Delayed[0].Run()
	if len(blast.AreaHits) != 1 || blast.AreaHits[0].Radius != 144 || blast.AreaHits[0].DamageMult != 2.0 {
		t.Fatalf("unexpected 3-stack mark blast AOE: %+v", blast)
	}

	// Second E hit within 5s triggers push
	pushHit := beh.OnBulletHit(ctx, legSkillE, 2002)
	if len(pushHit.AreaHits) != 1 || !pushHit.AreaHits[0].PushTargets {
		t.Fatalf("expected second E hit to push target, got %+v", pushHit)
	}

	// 2. Space (315301): 4.37x arrow + root field 315304
	sp := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	if !sp.BypassMPCost || len(sp.Fires) != 1 || sp.Fires[0].DamageMult != 4.37 {
		t.Fatalf("unexpected Space arrow: %+v", sp)
	}
	spHit := beh.OnBulletHit(ctx, legSkillSpace, 2002)
	if len(spHit.Objects) != 2 || len(spHit.AreaHits) != 1 || spHit.AreaHits[0].OnHitBuffs[0] != legBuffRoot {
		t.Fatalf("expected Space root field on hit, got %+v", spHit)
	}

	// 3. R (315401): 200ms windup -> 500ms -> 4 rain ticks of 0.75x physical
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Delayed) != 1 || rRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rStart := rRes.Delayed[0].Run()
	if len(rStart.Delayed) != 1 || len(rStart.Objects) != 1 {
		t.Fatalf("unexpected R rain start: %+v", rStart)
	}
	rField := rStart.Delayed[0].Run()
	if len(rField.Objects) != 1 || rField.Objects[0].Template != legRainField {
		t.Fatalf("unexpected R rain field: %+v", rField)
	}
	for tick := 1; tick <= 4; tick++ {
		beh.mu.Lock()
		tRain := beh.rainNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tRain)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.75 || tk.AreaHits[0].Radius != 144 {
			t.Fatalf("unexpected R rain tick %d: %+v", tick, tk)
		}
	}
}
