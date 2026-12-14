package game

import (
	"math"
	"testing"
	"time"
)

func newNarutoTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1021,
		TankID:  10000044,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 740,
		TargetY: 500,
		Config:  GetTankConfig(10000044),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestNarutoRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000044)
	if _, ok := beh.(*NarutoBehavior); !ok {
		t.Fatalf("expected *NarutoBehavior for 10000044, got %T", beh)
	}
	cfg := GetTankConfig(10000044)
	if cfg == nil {
		t.Fatal("missing tank config for 10000044")
	}
	if cfg.Combat.Attack != 239 || cfg.Combat.Pierce != 47 || cfg.HP != 2575 || cfg.MP != 100 {
		t.Fatalf("unexpected Naruto stats: %+v", cfg)
	}
}

func TestNarutoChakraE4ShotsSpaceVortexRAndNineTails(t *testing.T) {
	ctx := newNarutoTestCtx()
	beh := NewTankBehavior(10000044).(*NarutoBehavior)
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != 3 {
		t.Fatalf("expected 3 passive buffs on spawn, got %+v", spawn.Buffs)
	}

	// 0. Basic attack hit: +5 MP, -5 MP target drain, 5% MaxMP true damage (5), 5% CD reduction
	b := beh.OnUseSkill(ctx, 0, 0, 740, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].Template != narutoBasicNormal || b.Fires[0].MarkBuff != narutoBuffVorAmp {
		t.Fatalf("unexpected basic attack: %+v", b)
	}
	bHit := beh.OnBulletHit(ctx, narutoBasicNormal, 2002)
	if bHit.MPGain != 5 || len(bHit.TargetMPs) != 1 || bHit.TargetMPs[0].Delta != -5 || len(bHit.CooldownPcts) != 3 ||
		bHit.CooldownPcts[0].ReduceMS != 250 || bHit.CooldownPcts[1].ReduceMS != 1250 || bHit.CooldownPcts[2].ReduceMS != 400 ||
		len(bHit.AreaHits) != 1 || bHit.AreaHits[0].School != "true" || bHit.AreaHits[0].RawOverride != 5 {
		t.Fatalf("expected +5/-5 MP, 5 true dmg, and 3 CD reductions on basic hit, got %+v", bHit)
	}

	// 1. E (318201): 50% DR 2.5s + 4 piercing ThroughWalls clone shots 318211 -> distance mult (0.75 + 240/480 = 1.25x) -> 4th hit 10% MaxHP true + stun 318216
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if eRes.DamageReducePct != 0.5 || len(eRes.SlotSwaps) != 1 || eRes.SlotSwaps[0].SkillID != narutoBasicClone {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	for shot := 1; shot <= 4; shot++ {
		c := beh.OnUseSkill(ctx, 0, 0, 740, 500)
		if len(c.Fires) != 1 || c.Fires[0].Template != narutoBasicClone || !c.Fires[0].Piercing || !c.Fires[0].ThroughWalls || !c.Fires[0].SkipDirectDamage || c.Fires[0].StructureDmgMult != 0.5 {
			t.Fatalf("expected piercing ThroughWalls SkipDirectDamage clone shot %d, got %+v", shot, c)
		}
		if shot == 4 && (len(c.SlotSwaps) != 1 || c.SlotSwaps[0].SkillID != narutoBasicNormal) {
			t.Fatalf("expected slot 0 swap back to 318100 after 4th shot, got %+v", c.SlotSwaps)
		}
		hit := beh.OnBulletHit(ctx, narutoBasicClone, 2002)
		if len(hit.AreaHits) < 1 || math.Abs(hit.AreaHits[0].DamageMult-1.25) > 0.01 || hit.AreaHits[0].ExtraTrueRaw != 5 {
			t.Fatalf("expected clone shot distance scaling 1.25x + 5 true dmg, got %+v", hit.AreaHits)
		}
		if shot == 4 {
			if hit.Buffs[len(hit.Buffs)-1].TemplateID != narutoBuffEStun || len(hit.AreaHits) != 2 || hit.AreaHits[1].ExtraTrueMaxHPPct != 0.10 {
				t.Fatalf("expected stun 318216 + 10%% MaxHP true damage on 4th clone hit, got %+v", hit)
			}
		}
	}

	// 2. Space (318301): 500ms windup (locked, CC-only interrupt) -> ThroughWalls SkipDirectDamage -> 3.5x vortex + 8 ticks of 0.5x
	sp := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if sp.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	if nonCC := beh.OnTakeDamage(ctx, 2002, 50, false); len(nonCC.SkillStops) != 0 {
		t.Fatalf("non-CC damage must not interrupt Space windup, got %+v", nonCC)
	}
	beh.mu.Lock()
	spAt := beh.spaceAtMS
	beh.mu.Unlock()
	spFire := beh.OnTick(ctx, spAt)
	if len(spFire.Fires) != 1 || !spFire.Fires[0].ThroughWalls || !spFire.Fires[0].SkipDirectDamage || spFire.Fires[0].OnEnd == nil {
		t.Fatalf("unexpected Space shuriken fire: %+v", spFire)
	}
	spHit := beh.OnBulletHit(ctx, narutoSkillSpace, 2002)
	if len(spHit.Objects) != 1 || spHit.Objects[0].Template != narutoVortexObj || len(spHit.AreaHits) != 1 || spHit.AreaHits[0].DamageMult != 3.5 {
		t.Fatalf("unexpected Space vortex impact: %+v", spHit)
	}
	for tick := 1; tick <= 8; tick++ {
		beh.mu.Lock()
		tVor := beh.vortexNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tVor)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.5 || !tk.AreaHits[0].Periodic {
			t.Fatalf("unexpected vortex tick %d: %+v", tick, tk)
		}
	}

	// 3. R (318401): 480px dash with DashImpact -> OnImpact explodes 144px 1.96x + 240px recoil + +25 MP
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Moves) != 1 || len(rRes.AreaHits) != 0 || len(rRes.DashImpacts) != 1 {
		t.Fatalf("expected R dash to use DashImpacts without t=0 AreaHits, got %+v", rRes)
	}
	imp := rRes.DashImpacts[0].OnImpact(650, 500, 650, 500)
	if imp.MPGain != 25 || len(imp.AreaHits) != 1 || imp.AreaHits[0].DamageMult != 1.96 || imp.AreaHits[0].PushStopDist != 72 || len(imp.Moves) != 1 || imp.Moves[0].MoveType != 4 {
		t.Fatalf("unexpected R OnImpact: %+v", imp)
	}

	// 4. OnKill skips NonTankTarget; OnAssist grants Nine-Tails (+50 MP, +15% MaxHP heal, buffs)
	nonTankCtx := *ctx
	nonTankCtx.NonTankTarget = true
	if nt := beh.OnKill(&nonTankCtx, 9001); nt.HasEffects() {
		t.Fatalf("expected OnKill with NonTankTarget=true to be ignored, got %+v", nt)
	}
	aRes := AssistBehavior(beh).OnAssist(ctx, 2003)
	if aRes.MPGain != 50 || aRes.HealSelfMaxPct != 0.15 || len(aRes.Buffs) != len(narutoNineTailsBuffs) {
		t.Fatalf("expected Nine-Tails assist trigger, got %+v", aRes)
	}
	kRes := beh.OnKill(ctx, 2002)
	if kRes.MPGain != 50 || kRes.HealSelfMaxPct != 0.15 || len(kRes.Buffs) != len(narutoNineTailsBuffs) {
		t.Fatalf("unexpected Nine-Tails kill trigger: %+v", kRes)
	}
	bNine := beh.OnUseSkill(ctx, 0, 0, 740, 500)
	if bNine.Fires[0].DamageMult != 1.5 || bNine.Fires[0].Lifesteal != 0.5 {
		t.Fatalf("expected 1.5x / 50%% lifesteal basic during Nine-Tails, got %+v", bNine.Fires[0])
	}
}

func TestNarutoRMissSkipAndDeadSpaceVortexTick(t *testing.T) {
	beh := NewTankBehavior(10000044).(*NarutoBehavior)
	ctx := newNarutoTestCtx()
	beh.OnSpawnResult(ctx)

	// 1. R dash sets SkipOnMiss=true and clears dashActive cleanly after dashEndMS.
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.DashImpacts) != 1 || !rRes.DashImpacts[0].SkipOnMiss {
		t.Fatalf("expected Naruto R DashImpact SkipOnMiss=true, got %+v", rRes.DashImpacts)
	}
	beh.mu.Lock()
	endAt := beh.dashEndMS
	beh.mu.Unlock()
	beh.OnTick(ctx, endAt+1)
	if beh.IsMoveLocked(endAt + 1) {
		t.Fatalf("expected dashActive cleared cleanly when R dash misses past dashEndMS")
	}

	// Dying mid-R clears dashActive & buff 318416.
	beh.OnUseSkill(ctx, 10, 0, 900, 500)
	killCtx := *ctx
	killCtx.Killed = true
	killRes := beh.OnTakeDamage(&killCtx, 2002, 5000, true)
	if beh.IsMoveLocked(time.Now().UnixMilli()) || len(killRes.Buffs) == 0 {
		t.Fatalf("expected death mid-R to clear dashActive and remove 318416, got %+v", killRes)
	}

	// 2. Space fire sets BlowOnEnd=true, and active vortex continues all 8 ticks when AttackerDead=true.
	beh.OnUseSkill(ctx, 2, 0, 800, 500)
	beh.mu.Lock()
	spAt := beh.spaceAtMS
	beh.mu.Unlock()
	spFire := beh.OnTick(ctx, spAt)
	if len(spFire.Fires) != 1 || !spFire.Fires[0].BlowOnEnd || !spFire.Fires[0].ThroughWalls || !spFire.Fires[0].SkipDirectDamage {
		t.Fatalf("expected Space fire with BlowOnEnd=true, got %+v", spFire.Fires)
	}
	spFire.Fires[0].OnEnd(800, 500)
	if !beh.HasDeadTickWork(spAt + 600) {
		t.Fatalf("expected HasDeadTickWork=true while Space vortex is active")
	}
	deadCtx := *ctx
	deadCtx.AttackerDead = true
	for tick := 1; tick <= 8; tick++ {
		beh.mu.Lock()
		tVor := beh.vortexNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(&deadCtx, tVor)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.5 || tk.MPGain != 0 {
			t.Fatalf("expected dead vortex tick %d to still deal 0.5x without dead MP regen, got %+v", tick, tk)
		}
	}
	if beh.HasDeadTickWork(time.Now().UnixMilli()) {
		t.Fatalf("expected HasDeadTickWork=false after all 8 vortex ticks finish")
	}
}
