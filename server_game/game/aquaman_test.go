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

	// Shot 3: empowered 385111 (piercing, 1.5x, range 480) -> swaps back to 385100
	r3 := beh.OnUseSkill(ctx, 0, aquaBasicEnhanced, 800, 500)
	if len(r3.Fires) != 1 || r3.Fires[0].Template != aquaBasicEnhanced || !r3.Fires[0].Piercing || r3.Fires[0].DamageMult != 1.5 {
		t.Fatalf("unexpected shot 3 fire: %+v", r3.Fires)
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

	// Trigger landing
	land := res.Delayed[0].Run()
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
	if len(whirl.AreaHits) != 1 || !whirl.AreaHits[0].PushTargets || whirl.AreaHits[0].DamageMult != 1.87 {
		t.Fatalf("unexpected whirlpool AOE: %+v", whirl.AreaHits)
	}

	// Death cancels pending delayed E2
	res2 := beh.OnUseSkill(ctx, 1, aquaSkillE, 900, 500)
	killCtx := *ctx
	killCtx.Killed = true
	beh.OnTakeDamage(&killCtx, 2002, 9999, true)
	landAfterDeath := res2.Delayed[0].Run()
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
	if len(start.SlotSwaps) != 1 || start.SlotSwaps[0].SkillID != aquaSkillSpaceRel {
		t.Fatalf("expected Space slot swap to 385321, got %+v", start.SlotSwaps)
	}

	// Early recast before 750ms should not release
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 300
	beh.mu.Unlock()
	tooEarly := beh.OnUseSkill(ctx, 2, aquaSkillSpaceRel, 500, 500)
	if len(tooEarly.AreaHits) != 0 {
		t.Fatalf("expected recast at 300ms to be ignored, got %+v", tooEarly.AreaHits)
	}

	// Recast after 1500ms -> ratio = 0.5, radius = 240, dmgMult = 1.145 * 1.5
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 1500
	beh.mu.Unlock()
	rel := beh.OnUseSkill(ctx, 2, aquaSkillSpaceRel, 500, 500)
	if !rel.BypassCooldown || !rel.BypassMPCost {
		t.Fatalf("expected BypassCooldown & BypassMPCost on Space release")
	}
	if len(rel.AreaHits) != 1 || math.Abs(rel.AreaHits[0].Radius-240) > 5 || math.Abs(rel.AreaHits[0].DamageMult-1.145*1.5) > 0.05 {
		t.Fatalf("unexpected Space release AOE: %+v", rel.AreaHits)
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
}

func TestAquamanRThreePhaseCombo(t *testing.T) {
	ctx := newAquamanTestCtx()
	beh := NewTankBehavior(10000110).(*AquamanBehavior)
	beh.OnSpawn(ctx)

	// Phase 0
	r0 := beh.OnUseSkill(ctx, 10, aquaSkillR1, 800, 500)
	if r0.BypassCooldown || r0.BypassMPCost {
		t.Fatalf("phase 0 should not bypass MP/CD")
	}
	if len(r0.AreaHits) != 1 || r0.AreaHits[0].Radius != 168 || r0.AreaHits[0].HealMissingPct != 0.05 || !r0.AreaHits[0].PushTargets || r0.AreaHits[0].OnAreaHit == nil {
		t.Fatalf("unexpected R phase 0 hit: %+v", r0.AreaHits)
	}
	// Miss -> does NOT advance combo, no MP/CD reward
	miss0 := r0.AreaHits[0].OnAreaHit(0)
	if miss0.MPGain != 0 || len(miss0.Cooldowns) != 1 || miss0.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R0 miss to trigger 8s CD without MP gain, got %+v", miss0)
	}
	// Hit -> advances to R2, grants +10 MP and 2 CooldownPcts
	cb0 := r0.AreaHits[0].OnAreaHit(1)
	if cb0.MPGain != 10 || len(cb0.CooldownPcts) != 2 {
		t.Fatalf("expected +10 MP and 2 CooldownPcts on R0 hit, got MPGain=%d, CD=%+v", cb0.MPGain, cb0.CooldownPcts)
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
