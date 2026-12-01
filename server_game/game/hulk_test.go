package game

import (
	"testing"
)

func newHulkTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1012,
		TankID:  10000034,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000034),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestHulkRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000034)
	if _, ok := beh.(*HulkBehavior); !ok {
		t.Fatalf("expected *HulkBehavior for 10000034, got %T", beh)
	}
	cfg := GetTankConfig(10000034)
	if cfg == nil {
		t.Fatal("missing tank config for 10000034")
	}
	if cfg.Combat.Attack != 209 || cfg.Combat.Pierce != 26 {
		t.Fatalf("unexpected Hulk stats: %+v", cfg.Combat)
	}
}

func TestHulkPassiveELeapSpaceRageAndR(t *testing.T) {
	ctx := newHulkTestCtx()
	beh := NewTankBehavior(10000034).(*HulkBehavior)
	beh.OnSpawn(ctx)

	// 1. E leap: 100ms windup -> 500ms jump -> 168px 1.55x physical + stun
	eRes := beh.OnUseSkill(ctx, 1, hulkSkillE, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Objects) != 1 || eRes.Objects[0].Template != hulkSkillEWarn {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	jump := eRes.Delayed[0].Run()
	if len(jump.Moves) != 1 || jump.Moves[0].MoveType != 4 {
		t.Fatalf("unexpected E jump move: %+v", jump.Moves)
	}
	land := jump.Delayed[0].Run()
	if len(land.AreaHits) != 1 || land.AreaHits[0].Radius != 168 || land.AreaHits[0].DamageMult != 1.55 || land.AreaHits[0].School != "physical" {
		t.Fatalf("unexpected E landing AOE: %+v", land.AreaHits)
	}

	// 2. Space rage -> basic hit heals 3% missing HP & reduces E/R CD by 10%
	sp := beh.OnUseSkill(ctx, 2, hulkSkillSpace, 500, 500)
	if !sp.BypassMPCost || len(sp.Buffs) != 4 {
		t.Fatalf("unexpected Space rage start: %+v", sp)
	}
	bHit := beh.OnBulletHit(ctx, hulkBasicNormal, 2002)
	if bHit.HealSelfMissingPct != 0.03 || len(bHit.CooldownPcts) != 2 || len(bHit.Buffs) != 2 {
		t.Fatalf("expected 3%% missing HP heal, 2 CD reductions & 2 rage buffs on basic hit, got %+v", bHit)
	}

	// 3. OnTick: passive 6% regen + Space 3% HoT
	beh.mu.Lock()
	tHot := beh.rageNextHotMS
	beh.lastRegenMS = tHot - 3000
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tHot)
	if tk.HealSelfMaxPct < 0.089 || tk.HealSelfMaxPct > 0.091 {
		t.Fatalf("expected 6%% + 3%% = 9%% MaxHP heal in OnTick, got %f", tk.HealSelfMaxPct)
	}

	// 4. R: 192px 1.63x physical + slow + attack weak
	rRes := beh.OnUseSkill(ctx, 10, hulkSkillR, 500, 500)
	if !rRes.BypassMPCost || len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Radius != 192 || rRes.AreaHits[0].DamageMult != 1.63 {
		t.Fatalf("unexpected R roar AOE: %+v", rRes)
	}
}
