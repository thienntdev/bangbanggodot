package game

import (
	"math"
	"testing"
	"time"
)

var _ AimUpdatable = (*ChuDuBehavior)(nil)

func newChuDuTestContext() (*ChuDuBehavior, *ActorContext) {
	b := NewTankBehavior(cdTankID)
	cd, ok := b.(*ChuDuBehavior)
	if !ok {
		panic("expected *ChuDuBehavior")
	}
	cfg := GetTankConfig(cdTankID)
	ctx := &ActorContext{
		ActorID: 1012,
		TankID:  cdTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 1012, Camp: 1, Alive: true, X: 500, Y: 500},
			{ID: 2001, Camp: 2, Alive: true, X: 700, Y: 500},
			{ID: 2002, Camp: 2, Alive: true, X: 780, Y: 500},
		},
	}
	cd.OnSpawn(ctx)
	return cd, ctx
}

func TestChuDuRegistrationSpawnRegenKillAndAssist(t *testing.T) {
	cd, ctx := newChuDuTestContext()
	sp := cd.OnSpawnResult(ctx)
	if sp.MPGain != 100 || len(sp.Buffs) != 5 || sp.Buffs[4].TemplateID != cdBuffSpLock {
		t.Fatalf("expected 100 MP and 5 passive buffs (ending with 388141), got %+v", sp)
	}

	// Basic hit removes 388141 Space lock
	bHit := cd.OnBulletHit(ctx, cdBasicAttack, 2001)
	if len(bHit.Buffs) != 1 || !bHit.Buffs[0].Remove || bHit.Buffs[0].TemplateID != cdBuffSpLock {
		t.Fatalf("expected basic hit to remove 388141, got %+v", bHit)
	}

	cd.mu.Lock()
	cd.mp = 50
	cd.mu.Unlock()

	now := time.Now().UnixMilli()
	tickRes := cd.OnTick(ctx, now+3100)
	if tickRes.MPGain != 10 {
		t.Fatalf("expected +10 MP regen, got %d", tickRes.MPGain)
	}

	killRes := cd.OnKill(ctx, 2001)
	if killRes.MPGain != 15 || len(killRes.CooldownPcts) != 2 || killRes.CooldownPcts[0].ReduceMS != 1500 || killRes.CooldownPcts[1].ReduceMS != 300 || killRes.Buffs[0].Stacks != 0 {
		t.Fatalf("expected OnKill +15 MP, Stacks:0 388121, and 1500/300ms CD reductions, got %+v", killRes)
	}

	// OnAssist only triggers if victim was burned (in c.marks), deduplicates victimID, skips NPC
	cd.mu.Lock()
	cd.applyBurnLocked(2002, now, nil)
	cd.mu.Unlock()
	assistRes := cd.OnAssist(ctx, 2002)
	if assistRes.MPGain != 15 {
		t.Fatalf("expected OnAssist +15 MP for burned victim, got %+v", assistRes)
	}
	if dup := cd.OnAssist(ctx, 2002); dup.HasEffects() {
		t.Fatalf("expected duplicate victim reward blocked, got %+v", dup)
	}
}

func TestChuDuSkillEChargesSelfKnockbackAndSpaceDetonate(t *testing.T) {
	cd, ctx := newChuDuTestContext()

	e1 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	e2 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	e3 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1.Fires) != 1 || !e1.Fires[0].ExplodeOnExpire || !e1.Fires[0].IgnoreActors || len(e2.Fires) != 1 || len(e3.Fires) != 1 {
		t.Fatalf("expected 3 E charges with ExplodeOnExpire+IgnoreActors to succeed")
	}
	e4 := cd.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e4.Fires) != 0 {
		t.Fatalf("expected 4th E cast blocked when out of charges")
	}

	// Bullet hit spawns orb at (600, 500) -> within 168px of ChuDu (500,500) triggers self-knockback 240px
	hitCtx := *ctx
	hitCtx.TargetX, hitCtx.TargetY = 600, 500
	hit := cd.OnBulletHit(&hitCtx, cdSkillE, 0)
	if len(hit.Objects) != 1 || hit.Objects[0].Template != cdObjOrb || math.Abs(hit.AreaHits[0].DamageMult-1.47) > 1e-6 || len(hit.Moves) != 1 || hit.Moves[0].Speed != 720 {
		t.Fatalf("unexpected E hit with self-knockback: %+v", hit)
	}
	// OnAreaHitTargets grants 388202 (EffectType 82 = +25 MP over 2000ms) + burn buffs (388113/388111/388112/388115)
	hitCB := hit.AreaHits[0].OnAreaHitTargets([]uint32{2001})
	if len(hitCB.Delayed) != 0 || len(hitCB.Buffs) < 5 {
		t.Fatalf("expected 388202 + 4 burn buffs without duplicate DelayedAction MP, got %+v", hitCB)
	}

	// Space at (600, 500) -> 100ms ready -> 100ms warning at enemies -> 1000ms blast 3.23x + orb 1.26x detonation
	sp := cd.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected Space 100ms ready, got %+v", sp.Delayed)
	}
	// Move enemy 2001 onto orb (600, 500)
	live := &DelayedContext{
		PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{{ID: 2001, Camp: 2, Alive: true, X: 600, Y: 500}},
	}
	warn := sp.Delayed[0].RunEx(live)
	if len(warn.Delayed) != 1 {
		t.Fatalf("expected 1 enemy warning scheduled, got %+v", warn)
	}
	objSpawn := warn.Delayed[0].Run()
	blast := objSpawn.Delayed[0].Run()
	if len(blast.AreaHits) != 2 || math.Abs(blast.AreaHits[0].DamageMult-3.23) > 1e-6 || math.Abs(blast.AreaHits[1].DamageMult-1.26) > 1e-6 {
		t.Fatalf("expected Space 3.23x + orb 1.26x detonation, got %+v", blast.AreaHits)
	}
}

func TestChuDuSkillRChannelAimAndCancel(t *testing.T) {
	cd, ctx := newChuDuTestContext()

	r := cd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Delayed) != 1 || r.Delayed[0].DelayMS != 300 {
		t.Fatalf("expected R 300ms windup, got %+v", r.Delayed)
	}
	ch := r.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(ch.SlotSwaps) != 1 || ch.SlotSwaps[0].SkillID != cdSkillRCancel || ch.ImmuneMS != 0 {
		t.Fatalf("expected R channel to swap slot 10 to %d without damage ImmuneMS, got %+v", cdSkillRCancel, ch)
	}

	if !cd.UpdateChannelAim(500, 800) {
		t.Fatalf("expected UpdateChannelAim true during R channel")
	}

	now := time.Now().UnixMilli()
	beam := cd.OnTick(ctx, now+450)
	if len(beam.AreaHits) != 2 || beam.AreaHits[0].Shape != "cone" || math.Abs(beam.AreaHits[0].DamageMult-0.375) > 1e-6 || beam.AreaHits[1].MinRadius != 408 || math.Abs(beam.AreaHits[1].DamageMult-0.375*1.5) > 1e-6 || beam.MPGain != -10 {
		t.Fatalf("expected R inner 0.375x + outer tip 0.5625x cone and -10 MP cost, got %+v", beam)
	}

	cancel := cd.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(cancel.SlotSwaps) != 1 || cancel.SlotSwaps[0].SkillID != cdSkillR || !cancel.BypassCooldown {
		t.Fatalf("expected cancel to restore slot 10 to %d with BypassCooldown, got %+v", cdSkillR, cancel)
	}
}
