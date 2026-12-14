package game

import (
	"math"
	"testing"
	"time"
)

func newAquamanTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1001,
		TankID:  10000110,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000110),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestAquamanRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000110)
	if _, ok := beh.(*AquamanBehavior); !ok {
		t.Fatalf("expected *AquamanBehavior for 10000110, got %T", beh)
	}
	cfg := GetTankConfig(10000110)
	if cfg == nil {
		t.Fatal("missing tank config for 10000110")
	}
	if cfg.Combat.Attack != 232 || cfg.Combat.Pierce != 33 {
		t.Fatalf("unexpected Aquaman stats: %+v", cfg.Combat)
	}
}

func TestAquamanPassiveThirdShotAndBulletHit(t *testing.T) {
	ctx := newAquamanTestCtx()
	beh := NewTankBehavior(10000110).(*AquamanBehavior)
	beh.OnSpawn(ctx)

	// Basic with aim == start should be ignored
	bIgnored := beh.OnUseSkill(ctx, 0, aquaBasicNormal, ctx.PosX, ctx.PosY)
	if bIgnored.HasEffects() {
		t.Fatalf("expected basic attack with aim == start to be ignored, got %+v", bIgnored)
	}

	// Shot 1: normal 385100
	r1 := beh.OnUseSkill(ctx, 0, aquaBasicNormal, 800, 500)
	if len(r1.Fires) != 1 || r1.Fires[0].Template != aquaBasicNormal || r1.Fires[0].Piercing || r1.Fires[0].School != "physical" {
		t.Fatalf("unexpected shot 1 fire: %+v", r1.Fires)
	}
	if len(r1.SlotSwaps) != 0 {
		t.Fatalf("did not expect slot swap on shot 1")
	}

	// Shot 2: normal 385100 -> swaps slot 0 to 385111
	r2 := beh.OnUseSkill(ctx, 0, aquaBasicNormal, 800, 500)
	if len(r2.Fires) != 1 || r2.Fires[0].Template != aquaBasicNormal {
		t.Fatalf("unexpected shot 2 fire: %+v", r2.Fires)
	}
	if len(r2.SlotSwaps) != 1 || r2.SlotSwaps[0].SkillID != aquaBasicEnhanced {
		t.Fatalf("expected slot 0 swap to 385111 after 2nd shot, got %+v", r2.SlotSwaps)
	}

	// Shot 3: empowered 385111 (piercing + through walls, 1.5x, range 480) -> swaps back to 385100
	// Also verify aim uses (targetX, targetY) params rather than ctx.TargetX/Y!
	ctx.TargetX, ctx.TargetY = 0, 0
	r3 := beh.OnUseSkill(ctx, 0, aquaBasicEnhanced, 800, 500)
	if len(r3.Fires) != 1 || r3.Fires[0].Template != aquaBasicEnhanced || !r3.Fires[0].Piercing || !r3.Fires[0].ThroughWalls || r3.Fires[0].DamageMult != 1.5 {
		t.Fatalf("unexpected shot 3 fire: %+v", r3.Fires)
	}
	if got := TranslateSkinSkill(10913, aquaBasicEnhanced); got != 985111 {
		t.Fatalf("expected skin 10913 to translate 385111 -> 985111, got %d", got)
	}
	if r3.Fires[0].DestX != 500+480 {
		t.Fatalf("expected 480px range (DestX=980), got DestX=%d", r3.Fires[0].DestX)
	}
	if len(r3.SlotSwaps) != 1 || r3.SlotSwaps[0].SkillID != aquaBasicNormal {
		t.Fatalf("expected slot 0 reset to 385100, got %+v", r3.SlotSwaps)
	}

	// Bullet hit rewards
	hNorm := beh.OnBulletHit(ctx, aquaBasicNormal, 2002)
	if hNorm.MPGain != 5 {
		t.Fatalf("expected +5 MP on normal hit, got %d", hNorm.MPGain)
	}
	hEnh := beh.OnBulletHit(ctx, aquaBasicEnhanced, 2002)
	if hEnh.MPGain != 5 || hEnh.HealSelfMaxPct != 0.03 || len(hEnh.Buffs) != 1 || hEnh.Buffs[0].TemplateID != aquaBuffBasicRoot {
		t.Fatalf("unexpected enhanced bullet hit result: %+v", hEnh)
	}
}

func TestAquamanEDashWhirlpoolAndDeathCancel(t *testing.T) {
	ctx := newAquamanTestCtx()
	beh := NewTankBehavior(10000110).(*AquamanBehavior)
	beh.OnSpawn(ctx)

	// Cast with aim == start should be ignored
	ignored := beh.OnUseSkill(ctx, 1, aquaSkillE, ctx.PosX, ctx.PosY)
	if ignored.HasEffects() || len(ignored.Delayed) != 0 {
		t.Fatalf("expected E with aim == start to be ignored, got %+v", ignored)
	}

	res := beh.OnUseSkill(ctx, 1, aquaSkillE, 900, 500)
	if len(res.Moves) != 1 || res.Moves[0].DestX != 980 || res.Moves[0].Speed != 960 {
		t.Fatalf("expected 480px dash to (980,500) at speed 960, got %+v", res.Moves)
	}
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected 8000ms CD on E, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 {
		t.Fatalf("expected 1 delayed landing action, got %d", len(res.Delayed))
	}

	// Trigger landing (uses RunEx with live position)
	land := res.Delayed[0].RunEx(&DelayedContext{PosX: 980, PosY: 500})
	if len(land.AreaHits) != 1 || land.AreaHits[0].Radius != 168 || land.AreaHits[0].DamageMult != 1.35 || land.AreaHits[0].School != "physical" {
		t.Fatalf("unexpected E landing AOE: %+v", land.AreaHits)
	}
	if len(land.Objects) != 1 || land.Objects[0].Template != aquaSkillEWhirl || !land.Objects[0].DestroyOnExpire || land.Objects[0].LifeMS != 1000 {
		t.Fatalf("unexpected whirlpool SceneItem: %+v", land.Objects)
	}
	if len(land.Delayed) != 1 || land.Delayed[0].DelayMS != 1000 {
		t.Fatalf("expected 1000ms whirlpool delayed action, got %+v", land.Delayed)
	}

	// Trigger whirlpool explosion
	whirl := land.Delayed[0].Run()
	if len(whirl.AreaHits) != 1 || !whirl.AreaHits[0].PushTargets || whirl.AreaHits[0].PushSpeed != 0 || whirl.AreaHits[0].PushMoveType != 5 || whirl.AreaHits[0].DamageMult != 1.87 {
		t.Fatalf("unexpected whirlpool AOE: %+v", whirl.AreaHits)
	}

	// Hard CC mid-dash cancels E dash & pending landing
	resCC := beh.OnUseSkill(ctx, 1, aquaSkillE, 900, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	ccTick := beh.OnTick(&ccCtx, time.Now().UnixMilli()+50)
	if len(ccTick.Moves) != 1 || ccTick.Moves[0].Speed != 0 || ccTick.Moves[0].MoveType != 5 || len(ccTick.Buffs) != 1 || !ccTick.Buffs[0].Remove || ccTick.Buffs[0].TemplateID != aquaBuffEDash {
		t.Fatalf("expected CC tick to stop dash and remove 385202, got %+v", ccTick)
	}
	landAfterCC := resCC.Delayed[0].RunEx(&DelayedContext{PosX: 700, PosY: 500})
	if len(landAfterCC.AreaHits) != 0 || len(landAfterCC.Objects) != 0 {
		t.Fatalf("expected cancelled E landing after CC, got %+v", landAfterCC)
	}

	// Death cancels pending delayed E2
	res2 := beh.OnUseSkill(ctx, 1, aquaSkillE, 900, 500)
	killCtx := *ctx
	killCtx.Killed = true
	beh.OnTakeDamage(&killCtx, 2002, 9999, true)
	landAfterDeath := res2.Delayed[0].RunEx(&DelayedContext{PosX: 700, PosY: 500})
	if len(landAfterDeath.AreaHits) != 0 || len(landAfterDeath.Objects) != 0 {
		t.Fatalf("expected cancelled E landing after death, got %+v", landAfterDeath)
	}
}

func TestAquamanSpaceChargeShieldAndRelease(t *testing.T) {
	ctx := newAquamanTestCtx()
	beh := NewTankBehavior(10000110).(*AquamanBehavior)
	beh.OnSpawn(ctx)

	start := beh.OnUseSkill(ctx, 2, aquaSkillSpace, 500, 500)
	if len(start.Shields) != 1 || start.Shields[0].MaxHPPct != 1.0 {
		t.Fatalf("expected 100%% MaxHP shield, got %+v", start.Shields)
	}
	if len(start.Moves) != 1 || start.Moves[0].Speed != 0 || start.Moves[0].MoveType != 5 {
		t.Fatalf("expected stop MoveEvent on Space charge start, got %+v", start.Moves)
	}
	if len(start.SlotSwaps) != 2 || start.SlotSwaps[0].SkillID != aquaBasicEnhanced || start.SlotSwaps[1].SkillID != aquaSkillSpaceRel || !start.SlotSwaps[1].KeepServerCooldown {
		t.Fatalf("expected Space slot swaps to 385111 and 385321 (KeepServerCooldown), got %+v", start.SlotSwaps)
	}

	// Early recast before 750ms should not release
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 300
	beh.mu.Unlock()
	tooEarly := beh.OnUseSkill(ctx, 2, aquaSkillSpaceRel, 500, 500)
	if len(tooEarly.AreaHits) != 0 {
		t.Fatalf("expected recast at 300ms to be ignored, got %+v", tooEarly.AreaHits)
	}

	// Recast right at 750ms (right after lockout) -> dmgMult = 1.145*(1+0.25) = 1.43125, radius = 180
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 750
	beh.mu.Unlock()
	atMin := beh.OnUseSkill(ctx, 2, aquaSkillSpaceRel, 500, 500)
	if len(atMin.AreaHits) != 1 || math.Abs(atMin.AreaHits[0].DamageMult-1.145*1.25) > 0.05 {
		t.Fatalf("expected dmgMult=1.43125 right after 750ms lockout, got %+v", atMin.AreaHits)
	}

	// Re-arm Space and recast after 1500ms -> ratio = 0.5 (radius = 240), dmgMult = 1.145*1.5 = 1.7175
	beh.OnUseSkill(ctx, 2, aquaSkillSpace, 500, 500)
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 1500
	beh.mu.Unlock()
	rel := beh.OnUseSkill(ctx, 2, aquaSkillSpaceRel, 500, 500)
	if !rel.BypassCooldown || !rel.BypassMPCost {
		t.Fatalf("expected BypassCooldown & BypassMPCost on Space release")
	}
	wantMidMult := 1.145 * 1.5
	if len(rel.AreaHits) != 1 || !rel.AreaHits[0].SkipStructures || math.Abs(rel.AreaHits[0].Radius-240) > 5 || math.Abs(rel.AreaHits[0].DamageMult-wantMidMult) > 0.05 {
		t.Fatalf("unexpected Space release AOE: %+v", rel.AreaHits)
	}

	// Re-arm and auto-release at max 3000ms -> dmgMult = 2.29 (1.145*2)
	beh.OnUseSkill(ctx, 2, aquaSkillSpace, 500, 500)
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 3000
	beh.mu.Unlock()
	atMax := beh.OnUseSkill(ctx, 2, aquaSkillSpaceRel, 500, 500)
	if len(atMax.AreaHits) != 1 || math.Abs(atMax.AreaHits[0].Radius-360) > 5 || math.Abs(atMax.AreaHits[0].DamageMult-2.29) > 0.05 {
		t.Fatalf("expected max 3000ms dmgMult=2.29 and radius=360, got %+v", atMax.AreaHits)
	}
	// Verify SkipStructures skips turret (Type 4) in BattleState.ResolveAreaHit
	bsSpace := NewBattleState(60000)
	bsSpace.AddMember(1001, 3000, 1, 10000110, 500, 500)
	bsSpace.NPCs = map[uint32]*MapNPC{
		201: {ID: 201, Camp: 2, X: 550, Y: 500, Width: 72, Height: 72, HP: 2000, MaxHP: 2000, Type: 4, Alive: true},
	}
	bsSpace.ApplyAreaHit(1001, 1, rel.AreaHits[0], map[uint32]*MemberPos{1001: {X: 500, Y: 500}}, time.Now().UnixMilli())
	if bsSpace.NPCs[201].HP != 2000 {
		t.Fatalf("expected Space SkipStructures to deal 0 damage to turret, got HP=%d", bsSpace.NPCs[201].HP)
	}

	// Shield decay & MP regen on OnTick
	beh.mu.Lock()
	base := beh.shieldNextMS
	beh.lastMPRegenMS = base - 3000
	beh.mu.Unlock()
	tick := beh.OnTick(ctx, base)
	if tick.MPGain != 5 {
		t.Fatalf("expected +5 MP passive regen in OnTick, got %d", tick.MPGain)
	}
	if len(tick.Shields) != 1 || tick.Shields[0].MaxHPPct != -0.05 {
		t.Fatalf("expected -5%% shield decay in OnTick, got %+v", tick.Shields)
	}

	// Verify death during Space charge emits SkillStops
	beh.OnUseSkill(ctx, 2, aquaSkillSpace, 500, 500)
	killSpaceCtx := *ctx
	killSpaceCtx.Killed = true
	deathSpace := beh.OnTakeDamage(&killSpaceCtx, 2002, 9999, true)
	if len(deathSpace.SkillStops) != 1 || deathSpace.SkillStops[0].SkillID != aquaSkillSpace {
		t.Fatalf("expected SkillStopEvent for 385301 on death during charge, got %+v", deathSpace.SkillStops)
	}
}

func TestAquamanRThreePhaseCombo(t *testing.T) {
	ctx := newAquamanTestCtx()
	beh := NewTankBehavior(10000110).(*AquamanBehavior)
	beh.OnSpawn(ctx)

	// R with aim == start should be ignored
	rIgnored := beh.OnUseSkill(ctx, 10, aquaSkillR1, ctx.PosX, ctx.PosY)
	if rIgnored.HasEffects() {
		t.Fatalf("expected R with aim == start to be ignored, got %+v", rIgnored)
	}

	// Phase 0
	r0 := beh.OnUseSkill(ctx, 10, aquaSkillR1, 800, 500)
	if r0.BypassCooldown || r0.BypassMPCost {
		t.Fatalf("phase 0 should not bypass MP/CD")
	}
	if len(r0.AreaHits) != 1 || r0.AreaHits[0].Radius != 168 || r0.AreaHits[0].HealMissingPct != 0.05 || !r0.AreaHits[0].PushTargets || r0.AreaHits[0].PushDist != 36 || r0.AreaHits[0].OnAreaHit == nil {
		t.Fatalf("unexpected R phase 0 hit: %+v", r0.AreaHits)
	}
	// Miss -> does NOT advance combo, no MP/CD reward
	miss0 := r0.AreaHits[0].OnAreaHit(0)
	if miss0.MPGain != 0 || len(miss0.Cooldowns) != 1 || miss0.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R0 miss to trigger 8s CD without MP gain, got %+v", miss0)
	}
	// Hit 2 targets -> advances to R2, grants +20 MP (2*10) and 0.9^2 CD factor
	cb0 := r0.AreaHits[0].OnAreaHit(2)
	if cb0.MPGain != 20 || len(cb0.CooldownPcts) != 2 || math.Abs(cb0.CooldownPcts[0].Factor-0.81) > 1e-6 {
		t.Fatalf("expected +20 MP and 0.81 CooldownPcts on 2-target R0 hit, got MPGain=%d, CD=%+v", cb0.MPGain, cb0.CooldownPcts)
	}
	if len(cb0.SlotSwaps) != 1 || cb0.SlotSwaps[0].SkillID != aquaSkillR2 {
		t.Fatalf("expected R swap to 385411, got %+v", cb0.SlotSwaps)
	}

	// Simulate 500ms passed -> Phase 1
	beh.mu.Lock()
	beh.rNextCastMS = time.Now().UnixMilli() - 1
	beh.mu.Unlock()
	r1 := beh.OnUseSkill(ctx, 10, aquaSkillR2, 800, 500)
	if !r1.BypassCooldown || !r1.BypassMPCost {
		t.Fatalf("phase 1 should bypass MP/CD")
	}
	if math.Abs(r1.AreaHits[0].DamageMult-1.01*1.25) > 0.001 {
		t.Fatalf("unexpected phase 1 DamageMult: %f", r1.AreaHits[0].DamageMult)
	}
	cb1 := r1.AreaHits[0].OnAreaHit(1)
	if len(cb1.SlotSwaps) != 1 || cb1.SlotSwaps[0].SkillID != aquaSkillR3 {
		t.Fatalf("expected R swap to 385421, got %+v", cb1.SlotSwaps)
	}

	// Simulate 500ms passed -> Phase 2
	beh.mu.Lock()
	beh.rNextCastMS = time.Now().UnixMilli() - 1
	beh.mu.Unlock()
	r2 := beh.OnUseSkill(ctx, 10, aquaSkillR3, 800, 500)
	if r2.AreaHits[0].Radius != 192 || r2.AreaHits[0].HealMissingPct != 0.10 {
		t.Fatalf("unexpected phase 2 hit: %+v", r2.AreaHits[0])
	}
	cb2 := r2.AreaHits[0].OnAreaHit(1)
	if cb2.MPGain != 20 || len(cb2.Cooldowns) != 1 || cb2.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected +20 MP and 8000ms CD after R3 hit, got %+v", cb2)
	}
	if len(cb2.SlotSwaps) != 1 || cb2.SlotSwaps[0].SkillID != aquaSkillR1 {
		t.Fatalf("expected R reset to 385401, got %+v", cb2.SlotSwaps)
	}
}

func TestAquamanEAbsorbsProjectiles(t *testing.T) {
	ctx := newAquamanTestCtx()
	beh := NewTankBehavior(10000110).(*AquamanBehavior)
	beh.OnSpawn(ctx)

	res := beh.OnUseSkill(ctx, 1, aquaSkillE, 980, 500)
	if len(res.AbsorbWaves) != 1 || res.AbsorbWaves[0].RequireBuff != aquaBuffEDash || res.AbsorbWaves[0].Radius != 72 {
		t.Fatalf("expected AbsorbWave on Aquaman E, got %+v", res.AbsorbWaves)
	}

	now := time.Now().UnixMilli()
	bs := NewBattleState(60000)
	bs.AddMember(1001, 3000, 1, 10000110, 980, 500)
	bs.AddMember(2002, 3000, 2, 10000001, 1200, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 1001, TemplateID: aquaBuffEDash, InstID: aquaBuffEDash, Stacks: 1, DurationMS: 500}, 1001, now)
	w := res.AbsorbWaves[0]
	bs.AddAbsorbWave(AbsorbWave{
		OwnerID:     1001,
		Camp:        w.Camp,
		StartX:      float64(w.StartX),
		StartY:      float64(w.StartY),
		DestX:       float64(w.DestX),
		DestY:       float64(w.DestY),
		StartAt:     now - 250,
		EndAt:       now + 250,
		Radius:      w.Radius,
		RequireBuff: w.RequireBuff,
	})

	// Enemy basic bullet + enemy piercing skill projectile crossing the wave center ~(740, 500)
	bs.AddBullet(&BulletFlight{
		ID: 1, OwnerID: 2002, Camp: 2, Template: 100100, Basic: true,
		StartX: 760, StartY: 500, DestX: 500, DestY: 500, Speed: 600, StartTime: now - 50, LifeMS: 1000, Power: 200,
	})
	bs.AddBullet(&BulletFlight{
		ID: 2, OwnerID: 2002, Camp: 2, Template: 100201, Basic: false, Piercing: true,
		StartX: 760, StartY: 510, DestX: 500, DestY: 510, Speed: 700, StartTime: now - 50, LifeMS: 1000, Power: 300,
	})
	// Ally bullet should NOT be absorbed
	bs.AddBullet(&BulletFlight{
		ID: 3, OwnerID: 1001, Camp: 1, Template: 385100, Basic: true,
		StartX: 740, StartY: 500, DestX: 1100, DestY: 500, Speed: 600, StartTime: now - 50, LifeMS: 1000, Power: 200,
	})

	positions := map[uint32]*MemberPos{
		1001: {X: 980, Y: 500},
		2002: {X: 1200, Y: 500},
	}
	tickRes := bs.Tick(positions)
	if len(tickRes.BlownBullets) != 2 {
		t.Fatalf("expected 2 enemy projectiles absorbed, got %+v", tickRes.BlownBullets)
	}
	if bs.States[1001].HP != 3000 {
		t.Fatalf("expected Aquaman to take 0 damage, got HP=%d", bs.States[1001].HP)
	}
	if _, ok := bs.Bullets[3]; !ok {
		t.Fatalf("expected ally bullet 3 to remain active")
	}
}

func TestAquamanBulletHitsTurretNotObstacle(t *testing.T) {
	now := time.Now().UnixMilli()
	bs := NewBattleState(60000)
	bs.AddMember(1001, 3000, 1, 10000110, 500, 500)
	bs.NPCs = map[uint32]*MapNPC{
		101: {ID: 101, Camp: 2, X: 600, Y: 500, Width: 72, Height: 72, HP: 2000, MaxHP: 2000, Type: 4, Alive: true}, // Turret
		102: {ID: 102, Camp: 0, X: 600, Y: 600, Width: 72, Height: 72, HP: 500, MaxHP: 500, Type: 1, Alive: true},   // Obstacle
		103: {ID: 103, Camp: 2, X: 600, Y: 700, Width: 72, Height: 72, HP: 500, MaxHP: 500, Type: 6, Alive: true},   // Repair box
	}
	bs.AddBullet(&BulletFlight{
		ID: 1, OwnerID: 1001, Camp: 1, Template: aquaBasicEnhanced, Basic: true, Piercing: true,
		StartX: 550, StartY: 500, DestX: 900, DestY: 500, Speed: 700, StartTime: now - 100, LifeMS: 1000, Power: 200,
	})
	bs.AddBullet(&BulletFlight{
		ID: 2, OwnerID: 1001, Camp: 1, Template: aquaBasicEnhanced, Basic: true, Piercing: true,
		StartX: 550, StartY: 600, DestX: 900, DestY: 600, Speed: 700, StartTime: now - 100, LifeMS: 1000, Power: 200,
	})
	bs.AddBullet(&BulletFlight{
		ID: 3, OwnerID: 1001, Camp: 1, Template: aquaBasicEnhanced, Basic: true, Piercing: true,
		StartX: 550, StartY: 700, DestX: 900, DestY: 700, Speed: 700, StartTime: now - 100, LifeMS: 1000, Power: 200,
	})

	positions := map[uint32]*MemberPos{1001: {X: 500, Y: 500}}
	tickRes := bs.Tick(positions)
	if len(tickRes.BulletHits) != 1 || tickRes.BulletHits[0].TargetID != 101 || tickRes.BulletHits[0].Template != aquaBasicEnhanced {
		t.Fatalf("expected BulletHits only for turret 101 (not type 1/6), got %+v", tickRes.BulletHits)
	}
}
