package game

import (
	"testing"
)

func newPandaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1005,
		TankID:  10000003,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(10000003),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPandaRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000003)
	if _, ok := beh.(*PandaBehavior); !ok {
		t.Fatalf("expected *PandaBehavior for 10000003, got %T", beh)
	}
	cfg := GetTankConfig(10000003)
	if cfg == nil {
		t.Fatal("missing tank config for 10000003")
	}
	if cfg.Combat.Attack != 246 || cfg.Combat.Pierce != 27 {
		t.Fatalf("unexpected Panda stats: %+v", cfg.Combat)
	}
}

func TestPandaPassiveBasicEAndR(t *testing.T) {
	ctx := newPandaTestCtx()
	beh := NewTankBehavior(10000003).(*PandaBehavior)
	beh.OnSpawn(ctx)

	// Basic hit heals 1% MaxHP
	hit := beh.OnBulletHit(ctx, pandaBasicNormal, 2002)
	if hit.HealSelfMaxPct != 0.01 {
		t.Fatalf("expected 1%% MaxHP heal on basic hit, got %f", hit.HealSelfMaxPct)
	}

	// E: 100ms windup -> CleanseCC + 15% shield + 192px pull & 1.57x physical
	eRes := beh.OnUseSkill(ctx, 1, pandaSkillE, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eAct := eRes.Delayed[0].Run()
	if !eAct.CleanseCC || len(eAct.Shields) != 1 || eAct.Shields[0].MaxHPPct != 0.15 {
		t.Fatalf("expected CleanseCC & 15%% shield on E, got %+v", eAct)
	}
	if len(eAct.AreaHits) != 1 || eAct.AreaHits[0].Radius != 192 || eAct.AreaHits[0].DamageMult != 1.57 || !eAct.AreaHits[0].PushTargets {
		t.Fatalf("unexpected E AOE: %+v", eAct.AreaHits)
	}

	// R: 336px roll + rect 1.71x physical
	rRes := beh.OnUseSkill(ctx, 10, pandaSkillR, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Moves) != 1 || rRes.Moves[0].MoveType != 4 {
		t.Fatalf("unexpected R roll move: %+v", rRes.Moves)
	}
	if len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Shape != "rect" || rRes.AreaHits[0].DamageMult != 1.71 {
		t.Fatalf("unexpected R rect hit: %+v", rRes.AreaHits)
	}
}

func TestPandaSpaceAuraAndReflect(t *testing.T) {
	ctx := newPandaTestCtx()
	beh := NewTankBehavior(10000003).(*PandaBehavior)
	beh.OnSpawn(ctx)

	sp := beh.OnUseSkill(ctx, 2, pandaSkillSpace, 700, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	act := sp.Delayed[0].Run()
	if !beh.auraActive || len(act.AreaHits) != 1 || act.AreaHits[0].DamageMult != 2.33 || act.AreaHits[0].Lifesteal != 1.0 {
		t.Fatalf("unexpected Space teleport impact: %+v", act)
	}

	// Reflect shot when taking damage during Space aura
	refl := beh.OnTakeDamage(ctx, 2002, 100, false)
	if len(refl.Fires) != 1 || refl.Fires[0].Template != pandaSkillReflect || refl.Fires[0].TargetID != 2002 || refl.Fires[0].Lifesteal != 1.0 {
		t.Fatalf("expected homing reflect shot on damage, got %+v", refl.Fires)
	}

	// 20 aura ticks over 5000ms
	beh.mu.Lock()
	tBase := beh.auraNextMS
	beh.mu.Unlock()
	for i := 0; i < 20; i++ {
		tk := beh.OnTick(ctx, tBase+int64(i)*250)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.25 || tk.AreaHits[0].Lifesteal != 1.0 {
			t.Fatalf("unexpected Space aura tick %d: %+v", i, tk.AreaHits)
		}
	}
	if beh.auraActive {
		t.Fatal("expected Space aura to end after 20 ticks")
	}
}
