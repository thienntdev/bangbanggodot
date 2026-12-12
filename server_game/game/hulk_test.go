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

	// 0. OnSpawnResult applies 308101 & 308102; Basic attack emits Slot 0 cooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 2 || spRes.Buffs[0].TemplateID != hulkBuffRegen || spRes.Buffs[1].TemplateID != hulkBuffHealScale {
		t.Fatalf("expected 308101 & 308102 spawn buffs, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	basicRes := beh.OnUseSkill(ctx, 0, hulkBasicNormal, 800, 500)
	if len(basicRes.Cooldowns) != 1 || basicRes.Cooldowns[0].SlotNo != 0 || basicRes.Cooldowns[0].CooldownMS != 670 || !basicRes.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected exact Slot 0 cooldown 670ms, got %+v", basicRes.Cooldowns)
	}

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

	// 1b. E CC interrupt during 100ms windup
	eRes2 := beh.OnUseSkill(ctx, 1, hulkSkillE, 800, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	beh.mu.Lock()
	ccTime := beh.eReadyUntil - 50
	beh.mu.Unlock()
	ccTick := beh.OnTick(&ccCtx, ccTime)
	if len(ccTick.SkillStops) != 1 || ccTick.SkillStops[0].SkillID != hulkSkillE {
		t.Fatalf("expected E SkillStop on CC during windup, got %+v", ccTick.SkillStops)
	}
	if jumpCancelled := eRes2.Delayed[0].Run(); len(jumpCancelled.Moves) != 0 {
		t.Fatalf("expected interrupted E jump to be cancelled, got %+v", jumpCancelled)
	}

	// 2. Space rage -> taking basic damage (OnTakeDamage !isSkill) heals 3% missing HP & reduces E/R CD by 10%
	sp := beh.OnUseSkill(ctx, 2, hulkSkillSpace, 500, 500)
	if !sp.BypassMPCost || len(sp.Buffs) != 4 {
		t.Fatalf("unexpected Space rage start: %+v", sp)
	}
	if bHit := beh.OnBulletHit(ctx, hulkBasicNormal, 2002); bHit.HasEffects() {
		t.Fatalf("expected Hulk OnBulletHit to not trigger rage, got %+v", bHit)
	}
	if skDmg := beh.OnTakeDamage(ctx, 2002, 100, true); skDmg.HasEffects() {
		t.Fatalf("expected skill damage to not trigger Space rage, got %+v", skDmg)
	}
	takeBasic := beh.OnTakeDamage(ctx, 2002, 100, false)
	if takeBasic.HealSelfMissingPct != 0.03 || len(takeBasic.CooldownPcts) != 2 || len(takeBasic.Buffs) != 2 {
		t.Fatalf("expected 3%% missing HP heal, 2 CD reductions & 2 rage buffs on taking basic damage, got %+v", takeBasic)
	}

	// 3. OnTick does NOT double-heal (308101 & 308604 are ticked by BattleState.TickBuffs)
	beh.mu.Lock()
	tHot := beh.rageNextHotMS
	beh.lastRegenMS = tHot - 3000
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tHot)
	if tk.HealSelfMaxPct != 0 {
		t.Fatalf("expected OnTick not to double-heal (handled by TickBuffs), got %f", tk.HealSelfMaxPct)
	}

	// 4. R: 192px 1.63x physical + slow + attack weak
	rRes := beh.OnUseSkill(ctx, 10, hulkSkillR, 500, 500)
	if !rRes.BypassMPCost || len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Radius != 192 || rRes.AreaHits[0].DamageMult != 1.63 {
		t.Fatalf("unexpected R roar AOE: %+v", rRes)
	}
}
