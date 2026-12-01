package game

import (
	"testing"
)

func newGrootTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1004,
		TankID:  10000002,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000002),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestGrootRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000002)
	if _, ok := beh.(*GrootBehavior); !ok {
		t.Fatalf("expected *GrootBehavior for 10000002, got %T", beh)
	}
	cfg := GetTankConfig(10000002)
	if cfg == nil {
		t.Fatal("missing tank config for 10000002")
	}
	if cfg.Combat.EnergyAtk != 230 || cfg.Combat.EnergyPen != 28 {
		t.Fatalf("unexpected Groot stats: %+v", cfg.Combat)
	}
}

func TestGrootPassiveLowHPAndRegrowth(t *testing.T) {
	ctx := newGrootTestCtx()
	beh := NewTankBehavior(10000002).(*GrootBehavior)
	beh.OnSpawn(ctx)

	// Small hit (still >= 80% HP) -> no passive proc
	small := beh.OnTakeDamage(ctx, 2002, 200, false)
	if small.CleanseCC || small.HealSelfMaxPct != 0 {
		t.Fatalf("did not expect passive proc above 80%% HP: %+v", small)
	}

	// Hit drops below 80% HP -> CleanseCC + 5% immediate heal + 3 regrowth ticks
	proc := beh.OnTakeDamage(ctx, 2002, 1000, false)
	if !proc.CleanseCC || proc.HealSelfMaxPct != 0.05 {
		t.Fatalf("expected CleanseCC and 5%% immediate heal, got %+v", proc)
	}

	beh.mu.Lock()
	base := beh.regrowthNextMS
	beh.mu.Unlock()
	for i := 0; i < 3; i++ {
		tick := beh.OnTick(ctx, base+int64(i)*1000)
		if tick.HealSelfMaxPct != 0.02 {
			t.Fatalf("expected 2%% regrowth heal on tick %d, got %f", i, tick.HealSelfMaxPct)
		}
	}
}

func TestGrootESeedSpaceFieldAndRDrain(t *testing.T) {
	ctx := newGrootTestCtx()
	beh := NewTankBehavior(10000002).(*GrootBehavior)
	beh.OnSpawn(ctx)

	// Basic attack: energy school, no MP cost
	bRes := beh.OnUseSkill(ctx, 0, grootBasicNormal, 800, 500)
	if !bRes.BypassMPCost || len(bRes.Fires) != 1 || bRes.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic fire: %+v", bRes)
	}

	// E seed: 1.89x energy explosion + SceneItem 416204
	eRes := beh.OnUseSkill(ctx, 1, grootSkillE, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	eExp := eRes.Delayed[0].Run()
	if len(eExp.AreaHits) != 1 || eExp.AreaHits[0].Radius != 168 || eExp.AreaHits[0].DamageMult != 1.89 || eExp.AreaHits[0].School != "energy" {
		t.Fatalf("unexpected E explosion: %+v", eExp.AreaHits)
	}
	if len(eExp.Objects) != 1 || eExp.Objects[0].Template != grootSkillEArea || !eExp.Objects[0].DestroyOnExpire {
		t.Fatalf("unexpected E SceneItem: %+v", eExp.Objects)
	}

	// Space field: 1000ms open -> 264px 2.47x energy + 8 ticks
	spRes := beh.OnUseSkill(ctx, 2, grootSkillSpace, 700, 500)
	if len(spRes.Objects) != 1 || spRes.Objects[0].Template != grootSkillSpace {
		t.Fatalf("expected initial 416301 SceneItem, got %+v", spRes.Objects)
	}
	open := spRes.Delayed[0].Run()
	if len(open.AreaHits) != 1 || open.AreaHits[0].Radius != 264 || open.AreaHits[0].DamageMult != 2.47 || open.AreaHits[0].School != "energy" {
		t.Fatalf("unexpected Space field open AOE: %+v", open.AreaHits)
	}
	if len(open.Delayed) != 8 {
		t.Fatalf("expected 8 field ticks over 4000ms, got %d", len(open.Delayed))
	}

	// R drain: 10 ticks over 5000ms, 192px 0.42x energy, OnAreaHit borrows stats
	rRes := beh.OnUseSkill(ctx, 10, grootSkillR, 500, 500)
	if !rRes.BypassMPCost || !beh.drainActive {
		t.Fatalf("expected R drain to start: %+v", rRes)
	}
	beh.mu.Lock()
	tBase := beh.drainNextMS
	beh.mu.Unlock()
	for i := 0; i < 10; i++ {
		tk := beh.OnTick(ctx, tBase+int64(i)*500)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].Radius != 192 || tk.AreaHits[0].DamageMult != 0.42 || tk.AreaHits[0].School != "energy" {
			t.Fatalf("unexpected R drain tick %d: %+v", i, tk.AreaHits)
		}
		if i == 0 {
			cb := tk.AreaHits[0].OnAreaHit(1)
			if cb.HealSelfMaxPct <= 0 || len(cb.Buffs) != 2 {
				t.Fatalf("expected heal & borrow buffs on R hit, got %+v", cb)
			}
		}
	}
	if beh.drainActive {
		t.Fatal("expected R drain to finish after 10 ticks")
	}
}
