package game

import (
	"math"
	"testing"
	"time"
)

func newStoneGodTestContext() (*StoneGodBehavior, *ActorContext) {
	b := NewTankBehavior(stoneTankID)
	sg, ok := b.(*StoneGodBehavior)
	if !ok {
		panic("expected *StoneGodBehavior")
	}
	cfg := GetTankConfig(stoneTankID)
	ctx := &ActorContext{
		ActorID: 1009,
		TankID:  stoneTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		MaxHP:   4000,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 1009, Camp: 1, Alive: true, X: 500, Y: 500},
			{ID: 1010, Camp: 1, Alive: true, X: 650, Y: 500},
			{ID: 2001, Camp: 2, Alive: true, X: 700, Y: 500},
		},
	}
	sg.OnSpawn(ctx)
	return sg, ctx
}

func TestStoneGodRegistrationSpawnAndPassiveShield(t *testing.T) {
	sg, ctx := newStoneGodTestContext()
	sp := sg.OnSpawnResult(ctx)
	if len(sp.Buffs) != 2 || sp.Buffs[0].TemplateID != stonePassive1 || sp.Buffs[1].TemplateID != stonePassive2 {
		t.Fatalf("expected 384101/384103 passive buffs, got %+v", sp.Buffs)
	}

	now := time.Now().UnixMilli()
	tickRes := sg.OnTick(ctx, now+3100)
	if len(tickRes.Shields) != 1 || tickRes.Shields[0].TemplateID != stoneBuffShield || math.Abs(tickRes.Shields[0].MaxHPPct-0.05) > 1e-6 {
		t.Fatalf("expected 5%% MaxHP periodic shield (384111), got %+v", tickRes.Shields)
	}
}

func TestStoneGodSkillEBurrowAndEmerge(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	e1 := sg.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(e1.SlotSwaps) != 1 || e1.SlotSwaps[0].SkillID != stoneSkillE2 {
		t.Fatalf("expected E1 to swap slot 1 to %d, got %+v", stoneSkillE2, e1.SlotSwaps)
	}
	if len(e1.Shields) != 1 || e1.Shields[0].TemplateID != stoneBuffShield || math.Abs(e1.Shields[0].MaxHPPct-0.05) > 1e-6 {
		t.Fatalf("expected E1 5%% MaxHP shield, got %+v", e1.Shields)
	}
	if !sg.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected StoneGod move-locked during burrow")
	}

	// Simulate >= 1000ms into burrow and cast E2
	now := time.Now().UnixMilli()
	sg.mu.Lock()
	sg.burrowBegin = now - 1200
	sg.burrowPhaseEnd = now + 1800
	sg.mu.Unlock()

	e2 := sg.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e2.Delayed) != 1 || e2.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected E2 500ms emerge delay, got %+v", e2.Delayed)
	}
	emerge := e2.Delayed[0].Run()
	if len(emerge.AreaHits) != 1 || emerge.AreaHits[0].Radius != 168 || math.Abs(emerge.AreaHits[0].DamageMult-1.62) > 1e-6 {
		t.Fatalf("unexpected E2 emerge blast: %+v", emerge.AreaHits)
	}
	fallCB := emerge.AreaHits[0].OnAreaHitTargets([]uint32{2001})
	if len(fallCB.Delayed) != 1 || fallCB.Delayed[0].Run().Buffs[0].TemplateID != stoneBuffEFall {
		t.Fatalf("expected 384223 slow scheduled after emerge knockup")
	}
}

func TestStoneGodSkillSpaceAttachAllyAndEnemy(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	sp := sg.OnUseSkill(ctx, 2, 0, 980, 500)
	if len(sp.Cooldowns) != 1 || sp.Cooldowns[0].CooldownMS != 30000 {
		t.Fatalf("expected Space cooldown 30000ms, got %+v", sp.Cooldowns)
	}
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 300 {
		t.Fatalf("expected Space 300ms windup, got %+v", sp.Delayed)
	}
	// Windup finishes -> starts dash
	sp.Delayed[0].Run()
	// Move StoneGod across ally 1010 (at 650,500) -> attaches to ally 1010
	ctx.PosX = 680
	now := time.Now().UnixMilli()
	att := sg.OnTick(ctx, now+150)
	if att.ImmuneMS != 5000 || !sg.attachActive || sg.attachTargetID != 1010 {
		t.Fatalf("expected Space dash to attach to ally 1010, got ImmuneMS=%d attach=%v tid=%d", att.ImmuneMS, sg.attachActive, sg.attachTargetID)
	}
	// Tick at +500ms -> grants ally 10% shield + 384335/384336
	t1 := sg.OnTick(ctx, now+700)
	if len(t1.Shields) != 1 || t1.Shields[0].TargetID != 1010 || t1.Shields[0].Amount != 400 {
		t.Fatalf("expected 400 (10%% of 4000) shield on attached ally, got %+v", t1.Shields)
	}
	// Expire attach at +5000ms -> burst 2.24x + 20% ally shields
	tEnd := sg.OnTick(ctx, now+5200)
	if len(tEnd.AreaHits) != 1 || math.Abs(tEnd.AreaHits[0].DamageMult-2.24) > 1e-6 {
		t.Fatalf("expected Space end burst 2.24x, got %+v", tEnd.AreaHits)
	}
	if len(tEnd.Shields) < 2 {
		t.Fatalf("expected Space end 20%% ally shields, got %+v", tEnd.Shields)
	}
}

func TestStoneGodSkillRStormOuterRingAndFiveSlabs(t *testing.T) {
	sg, ctx := newStoneGodTestContext()

	r1 := sg.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r1.Cooldowns) != 1 || r1.Cooldowns[0].CooldownMS != 5000 {
		t.Fatalf("expected R1 cooldown 5000ms, got %+v", r1.Cooldowns)
	}

	// Simulate 5 storm hits; verify inner (0.25x, r=120) and outer (1.25x, min=120, r=192)
	now := time.Now().UnixMilli()
	var unlock ActionResult
	for i := 0; i < 5; i++ {
		tRes := sg.OnTick(ctx, now+int64(500*(i+1))+50)
		if len(tRes.AreaHits) != 2 || tRes.AreaHits[0].DamageMult != 0.25 || tRes.AreaHits[1].MinRadius != 120 || tRes.AreaHits[1].DamageMult != 1.25 {
			t.Fatalf("expected inner 0.25x and outer 1.25x (MinRadius=120) storm rings, got %+v", tRes.AreaHits)
		}
		unlock = tRes.AreaHits[1].OnAreaHit(1)
	}
	if len(unlock.SlotSwaps) != 1 || unlock.SlotSwaps[0].SkillID != stoneSkillR2 {
		t.Fatalf("expected 5 storm hits to unlock %d, got %+v", stoneSkillR2, unlock.SlotSwaps)
	}

	// Cast R2 -> 5 piercing slabs after 150ms
	r2 := sg.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r2.Delayed) != 1 || r2.Delayed[0].DelayMS != 150 {
		t.Fatalf("expected R2 150ms windup, got %+v", r2.Delayed)
	}
	slabs := r2.Delayed[0].Run()
	if len(slabs.Fires) != 5 || math.Abs(slabs.Fires[0].DamageMult-2.08) > 1e-6 || !slabs.Fires[0].ThroughWalls || !slabs.Fires[0].Piercing {
		t.Fatalf("expected 5 piercing slabs at 2.08x, got %+v", slabs.Fires)
	}
}
