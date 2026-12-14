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

func TestHulkELeapBlockedByPropsTurretsBasesAndPockets_AllowsMonstersAndTanks(t *testing.T) {
	beh := NewTankBehavior(10000034).(*HulkBehavior)

	// Static NPCs: item row (Type 1), turret (Type 4), base (Type 3), vs combat monster (PvpKind lane_creep)
	npcs := map[uint32]*MapNPC{
		1001: {ID: 234881025, Template: 2010, X: 536, Y: 500, HP: 200, MaxHP: 200, Width: 72, Height: 48, Type: 1, Alive: true},
		1002: {ID: 234881026, Template: 2010, X: 608, Y: 500, HP: 200, MaxHP: 200, Width: 72, Height: 48, Type: 1, Alive: true},
		1003: {ID: 234881027, Template: 403, X: 800, Y: 500, HP: 3600, MaxHP: 3600, Camp: 2, Width: 72, Height: 72, Type: 4, Alive: true},
		1004: {ID: 234881028, Template: 400, X: 950, Y: 500, HP: 24000, MaxHP: 24000, Camp: 2, Width: 144, Height: 96, Type: 3, Alive: true},
		2001: {ID: 2001, Template: 2100, X: 700, Y: 800, HP: 1800, MaxHP: 1800, Camp: 2, Width: 64, Height: 64, Type: 5, PvpKind: "lane_creep", Alive: true},
		2002: {ID: (5 << 26) | 1, Template: 2100, X: 700, Y: 900, HP: 1800, MaxHP: 1800, Camp: 2, Width: 64, Height: 64, Type: 4, Alive: true},
		9001: {ID: 234881099, Template: 5018, X: 700, Y: 700, HP: 50, MaxHP: 50, Width: 0, Height: 0, Type: 1, Alive: true}, // zero-size floor marker
	}
	dashWalls := StaticNPCObstacleWalls(npcs)
	bounds := ArenaBounds{Left: 36, Top: 36, Right: 2000, Bottom: 2000}

	// 1. Jumping into row of items [500..644, 476..524] stops right in front at X = 500 - 36 = 464
	ctxItem := &ActorContext{
		ActorID: 1012, TankID: 10000034, Camp: 1, PosX: 400, PosY: 500, TargetX: 600, TargetY: 500,
		DashWalls: dashWalls, Bounds: bounds, Config: GetTankConfig(10000034),
	}
	beh.OnSpawn(ctxItem)
	resItem := beh.OnUseSkill(ctxItem, 1, hulkSkillE, 600, 500)
	if resItem.Skills[0].DestX != 464 || resItem.Skills[0].DestY != 500 {
		t.Fatalf("expected Hulk E aiming into item row to clamp to (464,500), got (%d,%d)", resItem.Skills[0].DestX, resItem.Skills[0].DestY)
	}

	// 2. Jumping onto turret [764..836] stops in front at 764 - 36 = 728
	ctxTurret := &ActorContext{
		ActorID: 1012, TankID: 10000034, Camp: 1, PosX: 680, PosY: 500, TargetX: 800, TargetY: 500,
		DashWalls: dashWalls, Bounds: bounds, Config: GetTankConfig(10000034),
	}
	resTurret := beh.OnUseSkill(ctxTurret, 1, hulkSkillE, 800, 500)
	if resTurret.Skills[0].DestX != 728 || resTurret.Skills[0].DestY != 500 {
		t.Fatalf("expected Hulk E aiming into turret to stop at (728,500), got (%d,%d)", resTurret.Skills[0].DestX, resTurret.Skills[0].DestY)
	}

	// 3. Jumping onto main base [878..1022, 452..548] stops at 878 - 36 = 842
	ctxBase := &ActorContext{
		ActorID: 1012, TankID: 10000034, Camp: 1, PosX: 700, PosY: 300, TargetX: 950, TargetY: 500,
		DashWalls: dashWalls, Bounds: bounds, Config: GetTankConfig(10000034),
	}
	resBase := beh.OnUseSkill(ctxBase, 1, hulkSkillE, 950, 500)
	bx, by := resBase.Skills[0].DestX, resBase.Skills[0].DestY
	if bx >= 878-35 && bx <= 1022+35 && by >= 452-35 && by <= 548+35 {
		t.Fatalf("expected Hulk E NOT to land inside base rect, got (%d,%d)", bx, by)
	}

	// 4. Jumping onto combat monsters / lane_creep (2001/2002) or zero-size floor (9001) succeeds directly on center!
	for _, target := range [][2]int16{{700, 800}, {700, 900}, {700, 700}} {
		ctxMob := &ActorContext{
			ActorID: 1012, TankID: 10000034, Camp: 1, PosX: 500, PosY: target[1], TargetX: target[0], TargetY: target[1],
			DashWalls: dashWalls, Bounds: bounds, Config: GetTankConfig(10000034),
		}
		resMob := beh.OnUseSkill(ctxMob, 1, hulkSkillE, target[0], target[1])
		if resMob.Skills[0].DestX != target[0] || resMob.Skills[0].DestY != target[1] {
			t.Fatalf("expected Hulk E to land directly on monster/non-obstacle (%d,%d), got (%d,%d)",
				target[0], target[1], resMob.Skills[0].DestX, resMob.Skills[0].DestY)
		}
	}

	// 5. Sealed 72px pocket between walls (has no 24px walk exit at x=500): mobile landing backtracks before entry wall!
	// Left wall X=[380..464, 420..580], top/right/bottom walls enclose [464..536, 464..536] pocket (exactly 72x72 at 500,500!)
	pocketWalls := []WallRect{
		{Left: 380, Top: 440, Right: 464, Bottom: 560},
		{Left: 464, Top: 400, Right: 580, Bottom: 464},
		{Left: 536, Top: 464, Right: 600, Bottom: 560},
		{Left: 464, Top: 536, Right: 580, Bottom: 600},
	}
	landX, landY := ClearTankLanding(pocketWalls, 300, 500, 500, 500, bounds)
	if landX >= 345 {
		t.Fatalf("expected ClearTankLanding NOT to trap Hulk inside sealed 72x72 pocket (500,500), got (%d,%d)", landX, landY)
	}

	// 6. Live +100ms RunEx re-checks live DashWalls & DynamicWater (e.g. Thuy Tinh wall spawned during windup)
	ctxLive := &ActorContext{
		ActorID: 1012, TankID: 10000034, Camp: 1, PosX: 400, PosY: 500, TargetX: 700, TargetY: 500,
		DashWalls: []WallRect{{Left: 500, Top: 400, Right: 572, Bottom: 600}}, Bounds: bounds, Config: GetTankConfig(10000034),
	}
	resCast := beh.OnUseSkill(ctxLive, 1, hulkSkillE, 700, 500)
	if resCast.Skills[0].DestX != 700 {
		t.Fatalf("expected Hulk E to clear thin obstacle at cast time, got %d", resCast.Skills[0].DestX)
	}
	if resCast.Delayed[0].RunEx == nil {
		t.Fatal("expected Hulk E DelayedAction to expose RunEx for live windup clipping")
	}
	jumpLive := resCast.Delayed[0].RunEx(&DelayedContext{
		PosX: 400, PosY: 500, Bounds: bounds,
		DashWalls:    []WallRect{{Left: 500, Top: 400, Right: 572, Bottom: 600}, {Left: 620, Top: 464, Right: 692, Bottom: 536}},
		DynamicWater: []WallRect{{Left: 620, Top: 464, Right: 692, Bottom: 536}},
	})
	if len(jumpLive.Moves) != 1 || jumpLive.Moves[0].DestX >= 620-35 {
		t.Fatalf("expected +100ms RunEx live dynamic water wall to clip landing <585, got %+v", jumpLive.Moves)
	}
}
