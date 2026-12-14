package game

import (
	"math"
	"testing"
	"time"
)

func newShadowbladeTestContext() (*ShadowbladeBehavior, *ActorContext) {
	b := NewTankBehavior(sbTankID)
	sb, ok := b.(*ShadowbladeBehavior)
	if !ok {
		panic("expected *ShadowbladeBehavior")
	}
	cfg := GetTankConfig(sbTankID)
	ctx := &ActorContext{
		ActorID: 1008,
		TankID:  sbTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 1008, Camp: 1, Alive: true, X: 500, Y: 500},
			{ID: 2001, Camp: 2, Alive: true, X: 600, Y: 500},
			{ID: 2002, Camp: 2, Alive: true, X: 750, Y: 500},
		},
	}
	sb.OnSpawn(ctx)
	return sb, ctx
}

func TestShadowbladeRegistrationAndSpawn(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()
	sp := sb.OnSpawnResult(ctx)
	if len(sp.Buffs) != 7 || len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SkillID != sbBasicAttack || !sp.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected 7 passive buffs and PreserveCooldown slot 0 reset, got %+v", sp)
	}
	for i, tid := range []uint32{383101, 383102, 383103, 383104, 383105, 383106, 383107} {
		if sp.Buffs[i].TemplateID != tid {
			t.Fatalf("expected buff %d at index %d, got %d", tid, i, sp.Buffs[i].TemplateID)
		}
	}
}

func TestShadowbladeEnergyFactorKillAndAssist(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()

	// At 100 MP factor is 1.5
	f := sb.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(f.Fires) != 1 || math.Abs(f.Fires[0].DamageMult-1.5) > 1e-6 {
		t.Fatalf("expected 1.5x basic mult at 100 MP, got %+v", f.Fires)
	}

	// Drain 5 MP after 1000ms
	now := time.Now().UnixMilli()
	drain := sb.OnTick(ctx, now+1100)
	if drain.MPGain != -5 {
		t.Fatalf("expected -5 MP drain, got %d", drain.MPGain)
	}

	// Use E so eNextChargeAt is active, then verify OnKill & OnAssist reduce eNextChargeAt and skip NPCs
	sb.OnUseSkill(ctx, 1, 0, 740, 500)
	origNext := sb.eNextChargeAt

	npcCtx := *ctx
	npcCtx.NonTankTarget = true
	if npcKill := sb.OnKill(&npcCtx, 9001); npcKill.HasEffects() {
		t.Fatalf("expected NPC kill to grant no reward, got %+v", npcKill)
	}
	if npcAssist := sb.OnAssist(&npcCtx, 9001); npcAssist.HasEffects() {
		t.Fatalf("expected NPC assist to grant no reward, got %+v", npcAssist)
	}

	k := sb.OnKill(ctx, 2001)
	if math.Abs(k.HealSelfMaxPct-0.15) > 1e-6 || k.MPGain != 5 || len(k.CooldownPcts) != 2 || len(k.Cooldowns) != 1 {
		t.Fatalf("unexpected OnKill reward: %+v", k)
	}
	if sb.eNextChargeAt >= origNext {
		t.Fatalf("expected OnKill to reduce eNextChargeAt from %d, got %d", origNext, sb.eNextChargeAt)
	}

	// Drain MP to 80, test OnAssist (+5% HP, +5 MP, 0.95 CD)
	sb.mu.Lock()
	sb.mp = 80
	sb.mu.Unlock()
	prevNext := sb.eNextChargeAt
	a := sb.OnAssist(ctx, 2002)
	if math.Abs(a.HealSelfMaxPct-0.05) > 1e-6 || a.MPGain != 5 || len(a.CooldownPcts) != 2 || math.Abs(a.CooldownPcts[0].Factor-0.95) > 1e-6 {
		t.Fatalf("unexpected OnAssist reward: %+v", a)
	}
	if sb.eNextChargeAt >= prevNext {
		t.Fatalf("expected OnAssist to reduce eNextChargeAt from %d, got %d", prevNext, sb.eNextChargeAt)
	}
}

func TestShadowbladeSkillEChargesBounceAndInterrupt(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()

	// E windup (100ms) -> CC interrupt stops it
	e1 := sb.OnUseSkill(ctx, 1, 0, 740, 500)
	if len(e1.Delayed) != 1 || e1.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected E 100ms windup, got %+v", e1.Delayed)
	}
	if !sb.IsMoveLocked(time.Now().UnixMilli() + 10) {
		t.Fatalf("expected Shadowblade move-locked during E ready")
	}
	ccCtx := *ctx
	ccCtx.Controlled = true
	ccRes := sb.OnTakeDamage(&ccCtx, 2001, 50, false)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != sbSkillE {
		t.Fatalf("expected SkillStop on E ready CC, got %+v", ccRes)
	}
	if cancelled := e1.Delayed[0].Run(); cancelled.HasEffects() {
		t.Fatalf("expected cancelled E DelayedAction to be no-op, got %+v", cancelled)
	}

	// 2nd E charge succeeds
	e2 := sb.OnUseSkill(ctx, 1, 0, 740, 500)
	if len(e2.Delayed) != 1 {
		t.Fatalf("expected 2nd E charge to succeed")
	}
	blink := e2.Delayed[0].Run()
	if len(blink.SlotSwaps) != 1 || blink.SlotSwaps[0].SkillID != sbBasicEnh || !blink.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("expected E to swap slot 0 to %d with KeepServerCooldown, got %+v", sbBasicEnh, blink.SlotSwaps)
	}

	// 3rd E charge blocked
	if e3 := sb.OnUseSkill(ctx, 1, 0, 740, 500); len(e3.Delayed) != 0 {
		t.Fatalf("expected 3rd E charge to be blocked")
	}

	// Enhanced basic fires 383211 (SkipDirectDamage=true), bounces to 2002 (383221, SkipDirectDamage=true) with 0.75x decay
	enh := sb.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(enh.Fires) != 1 || enh.Fires[0].Template != sbBasicEnh || !enh.Fires[0].ThroughWalls || !enh.Fires[0].SkipDirectDamage {
		t.Fatalf("expected enhanced shot %d with SkipDirectDamage, got %+v", sbBasicEnh, enh.Fires)
	}
	hitCtx := *ctx
	hitCtx.TargetX, hitCtx.TargetY = 600, 500
	hit0 := sb.OnBulletHit(&hitCtx, sbBasicEnh, 2001)
	if len(hit0.AreaHits) != 1 || hit0.AreaHits[0].Radius != 96 || math.Abs(hit0.AreaHits[0].DamageMult-1.97*1.5) > 1e-6 {
		t.Fatalf("unexpected enhanced hit0 blast: %+v", hit0.AreaHits)
	}
	if len(hit0.Fires) != 1 || hit0.Fires[0].Template != sbBasicBounce || hit0.Fires[0].TargetID != 2002 || !hit0.Fires[0].SkipDirectDamage {
		t.Fatalf("expected bounce FireEvent to 2002 with SkipDirectDamage, got %+v", hit0.Fires)
	}
	hit1 := sb.OnBulletHit(&hitCtx, sbBasicBounce, 2002)
	if len(hit1.AreaHits) != 1 || math.Abs(hit1.AreaHits[0].DamageMult-1.97*0.75*1.5) > 1e-6 {
		t.Fatalf("expected 0.75x bounce damage mult, got %+v", hit1.AreaHits)
	}
	if len(hit1.Fires) != 0 {
		t.Fatalf("expected no further bounce when all enemies already hit, got %+v", hit1.Fires)
	}
}

func TestShadowbladeSpaceAndRLink(t *testing.T) {
	sb, ctx := newShadowbladeTestContext()

	sp := sb.OnUseSkill(ctx, 2, 0, 980, 500)
	if len(sp.Delayed) != 2 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected Space 500ms windup + arrival, got %+v", sp.Delayed)
	}
	sp.Delayed[0].Run()
	land := sp.Delayed[1].Run()
	if len(land.AreaHits) != 1 || land.AreaHits[0].Radius != 216 || math.Abs(land.AreaHits[0].DamageMult-3.19*1.5) > 1e-6 {
		t.Fatalf("unexpected Space arrival blast: %+v", land.AreaHits)
	}
	// Verify OnAreaHitTargets grants 383323 once per unique target
	cb := land.AreaHits[0].OnAreaHitTargets([]uint32{2001, 2002})
	if len(cb.Buffs) != 2 || cb.Buffs[0].TemplateID != sbBuffSpDmgRed || cb.Buffs[0].Stacks != 0 {
		t.Fatalf("expected 2x 383323 (Stacks:0) buffs, got %+v", cb.Buffs)
	}

	// R hit creates link when target alive + buffed, ticks 0.5x at 1000ms, and breaks+pulls >300px
	r := sb.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r.AreaHits) != 1 || r.AreaHits[0].Radius != 216 || math.Abs(r.AreaHits[0].DamageMult-1.5*1.5) > 1e-6 {
		t.Fatalf("unexpected R hit: %+v", r.AreaHits)
	}
	rCB := r.AreaHits[0].OnAreaHitTargets([]uint32{2001})
	if len(rCB.Buffs) != 2 {
		t.Fatalf("expected 383406 + 383402 buffs on R hit, got %+v", rCB.Buffs)
	}
	now := time.Now().UnixMilli()
	tick1 := sb.OnTick(ctx, now+1050)
	hasLinkDoT := false
	for _, ah := range tick1.AreaHits {
		if ah.Template == sbSkillR && ah.TargetID == 2001 && math.Abs(ah.DamageMult-0.5*1.5) < 1e-6 {
			hasLinkDoT = true
		}
	}
	if !hasLinkDoT {
		t.Fatalf("expected 0.5x R link DoT tick at 1000ms, got %+v", tick1.AreaHits)
	}

	// Move 2001 >300px away -> breaks link & pulls 72px
	ctx.Actors[1].X = 850
	brk := sb.OnTick(ctx, now+1200)
	if len(brk.Moves) != 1 || brk.Moves[0].TargetID != 2001 || brk.Moves[0].MoveType != 1 {
		t.Fatalf("expected pull MoveType 1 on >300px link break, got %+v", brk.Moves)
	}
	if len(brk.Delayed) != 1 || len(brk.Delayed[0].Run().Buffs) != 1 || brk.Delayed[0].Run().Buffs[0].TemplateID != sbBuffRBreakS {
		t.Fatalf("expected 383461 slow after pull")
	}
}
