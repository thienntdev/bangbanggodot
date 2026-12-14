package game

import (
	"testing"
	"time"
)

func newTransformerTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1026,
		TankID:  10000049,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000049),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestTransformerRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000049)
	if _, ok := beh.(*TransformerBehavior); !ok {
		t.Fatalf("expected *TransformerBehavior for 10000049, got %T", beh)
	}
	cfg := GetTankConfig(10000049)
	if cfg == nil {
		t.Fatal("missing tank config for 10000049")
	}
	if cfg.Combat.EnergyAtk != 264 || cfg.Combat.EnergyPen != 29 || cfg.HP != 2600 {
		t.Fatalf("unexpected Transformer stats: %+v", cfg)
	}
}

func TestTransformerBasicERReactionAndSpaceBeam(t *testing.T) {
	ctx := newTransformerTestCtx()
	beh := NewTankBehavior(10000049).(*TransformerBehavior)
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != 1 || len(spawn.Cooldowns) != 1 || spawn.Cooldowns[0].Count != 2 {
		t.Fatalf("unexpected OnSpawnResult: %+v", spawn)
	}

	// 0. Basic attack 324100: 1.0x energy
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (324201): 100ms windup (locked, CC-only interrupt) -> ThroughWalls SkipDirectDamage fire -> 144px 2.12x + E mark
	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || eRes.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	if nonCC := beh.OnTakeDamage(ctx, 2002, 50, false); len(nonCC.SkillStops) != 0 {
		t.Fatalf("non-CC damage must not interrupt windup, got %+v", nonCC)
	}
	beh.mu.Lock()
	eAt := beh.readyAtMS
	beh.mu.Unlock()
	eFire := beh.OnTick(ctx, eAt)
	if len(eFire.Fires) != 1 || eFire.Fires[0].Template != tfSkillE || !eFire.Fires[0].ThroughWalls || !eFire.Fires[0].SkipDirectDamage {
		t.Fatalf("unexpected E fire: %+v", eFire)
	}
	eHit := beh.OnBulletHit(ctx, tfSkillE, 2002)
	if len(eHit.AreaHits) != 1 || eHit.AreaHits[0].Radius != 144 || eHit.AreaHits[0].DamageMult != 2.12 || eHit.AreaHits[0].StructureDmgMult != 0.75 {
		t.Fatalf("unexpected E blast: %+v", eHit)
	}
	eCb := eHit.AreaHits[0].OnAreaHitTargets([]uint32{2002})
	if len(eCb.Buffs) != 2 || eCb.Buffs[0].Stacks != 0 {
		t.Fatalf("expected passive stackable buffs (Stacks=0) on E hit, got %+v", eCb.Buffs)
	}

	// 2. R (324401) hits same target -> ThroughWalls HitRadius 84 -> E<->R reaction (stun 324411 + amp 324413 + 15% MaxHP energy) & ReduceMS 1200
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if rRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	beh.mu.Lock()
	rAt := beh.readyAtMS
	beh.mu.Unlock()
	rFire := beh.OnTick(ctx, rAt)
	if len(rFire.Fires) != 1 || !rFire.Fires[0].Piercing || !rFire.Fires[0].ThroughWalls || rFire.Fires[0].HitRadius != 84 || rFire.Fires[0].DamageMult != 1.92 {
		t.Fatalf("unexpected R piercing shot: %+v", rFire)
	}
	rHit := beh.OnBulletHit(ctx, tfSkillR, 2002)
	if len(rHit.CooldownPcts) != 1 || rHit.CooldownPcts[0].ReduceMS != 1200 || len(rHit.AreaHits) != 1 || rHit.AreaHits[0].TargetMaxHPPct != 0.15 {
		t.Fatalf("expected E<->R reaction 15%% MaxHP + ReduceMS 1200, got %+v", rHit)
	}

	// 3. Space (324301): >960px rejected; <=960px -> 100ms windup -> Object 324301 -> 1000ms beam 192px 2.5x + 15% MaxHP (1.5x vs 324413)
	if spFar := beh.OnUseSkill(ctx, 2, 0, 1600, 500); len(spFar.Skills) != 0 {
		t.Fatalf("expected Space >960px rejected, got %+v", spFar)
	}
	sp := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	beh.mu.Lock()
	spAt := beh.readyAtMS
	beh.mu.Unlock()
	spObj := beh.OnTick(ctx, spAt)
	if len(spObj.Objects) != 1 || spObj.Objects[0].Template != tfSkillSpace {
		t.Fatalf("unexpected Space object placement: %+v", spObj)
	}
	beh.mu.Lock()
	beamAt := beh.beamAtMS
	beh.mu.Unlock()
	spBeam := beh.OnTick(ctx, beamAt)
	if len(spBeam.AreaHits) != 1 || spBeam.AreaHits[0].Radius != 192 || spBeam.AreaHits[0].DamageMult != 2.5 || spBeam.AreaHits[0].AddTargetMaxHPPct != 0.15 || spBeam.AreaHits[0].MarkBuff != tfBuffReactAmp {
		t.Fatalf("unexpected Space beam AOE: %+v", spBeam)
	}
}

func TestTransformerEAndRRangeAndExpiry(t *testing.T) {
	ctx := newTransformerTestCtx()
	beh := NewTankBehavior(10000049).(*TransformerBehavior)
	beh.OnSpawn(ctx)
	_ = beh.OnSpawnResult(ctx)

	// 1. E cast beyond max range -> clamped 720px with ExplodeOnExpire/BlowOnEnd/OnlyCombatTargets.
	_ = beh.OnUseSkill(ctx, 1, 0, 1600, 500)
	beh.mu.Lock()
	eAt := beh.readyAtMS
	beh.mu.Unlock()
	eFar := beh.OnTick(ctx, eAt)
	if len(eFar.Fires) != 1 {
		t.Fatalf("expected E fire event, got %+v", eFar)
	}
	ef := eFar.Fires[0]
	if ef.DestX != 1220 || ef.DestY != 500 || !ef.ExplodeOnExpire || !ef.BlowOnEnd || !ef.OnlyCombatTargets || !ef.ThroughWalls {
		t.Fatalf("unexpected max-range E fire config: %+v", ef)
	}

	// 2. E cast nearby (<720px) -> stops & explodes at exact designated cursor position (680, 500).
	_ = beh.OnUseSkill(ctx, 1, 0, 680, 500)
	beh.mu.Lock()
	eNearAt := beh.readyAtMS
	beh.mu.Unlock()
	eNear := beh.OnTick(ctx, eNearAt)
	if len(eNear.Fires) != 1 || eNear.Fires[0].DestX != 680 || eNear.Fires[0].DestY != 500 || !eNear.Fires[0].ExplodeOnExpire || !eNear.Fires[0].BlowOnEnd {
		t.Fatalf("expected nearby E fire to target exact (680,500) with ExplodeOnExpire/BlowOnEnd, got %+v", eNear.Fires)
	}
	// Expiry OnBulletHit (targetID==0, TargetX/Y==680/500) must detonate 144px AOE at designated point.
	expCtx := *ctx
	expCtx.TargetX, expCtx.TargetY = 680, 500
	eExpHit := beh.OnBulletHit(&expCtx, tfSkillE, 0)
	if len(eExpHit.AreaHits) != 1 || eExpHit.AreaHits[0].StartX != 680 || eExpHit.AreaHits[0].StartY != 500 || eExpHit.AreaHits[0].Radius != 144 {
		t.Fatalf("expected E expiry OnBulletHit to explode 144px at (680,500), got %+v", eExpHit)
	}

	// 3. E cast right on self (500, 500) also carries ExplodeOnExpire/BlowOnEnd so point-blank throws detonate cleanly.
	_ = beh.OnUseSkill(ctx, 1, 0, 500, 500)
	beh.mu.Lock()
	eSelfAt := beh.readyAtMS
	beh.mu.Unlock()
	eSelf := beh.OnTick(ctx, eSelfAt)
	if len(eSelf.Fires) != 1 || eSelf.Fires[0].DestX != 500 || eSelf.Fires[0].DestY != 500 || !eSelf.Fires[0].ExplodeOnExpire || !eSelf.Fires[0].BlowOnEnd {
		t.Fatalf("expected self-point E fire at (500,500) with ExplodeOnExpire/BlowOnEnd, got %+v", eSelf.Fires)
	}

	// 4. R cast closer than 720px projects full 720px range along aim direction and expires cleanly without ExplodeOnExpire.
	_ = beh.OnUseSkill(ctx, 10, 0, 680, 500)
	beh.mu.Lock()
	rAt := beh.readyAtMS
	beh.mu.Unlock()
	rFire := beh.OnTick(ctx, rAt)
	if len(rFire.Fires) != 1 {
		t.Fatalf("expected R fire event, got %+v", rFire)
	}
	rf := rFire.Fires[0]
	if rf.DestX != 1220 || rf.DestY != 500 || rf.ExplodeOnExpire || rf.BlowOnEnd || !rf.Piercing || !rf.OnlyCombatTargets || !rf.ThroughWalls {
		t.Fatalf("unexpected R fire config (must project 720px & expire cleanly without blow): %+v", rf)
	}
}
