package game

import (
	"math"
	"testing"
	"time"
)

func newZhaoYunTestContext() (*ZhaoYunBehavior, *ActorContext) {
	b := NewTankBehavior(10000067)
	zy, ok := b.(*ZhaoYunBehavior)
	if !ok {
		panic("expected *ZhaoYunBehavior")
	}
	cfg := GetTankConfig(10000067)
	ctx := &ActorContext{
		ActorID: 1067,
		TankID:  10000067,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	zy.OnSpawn(ctx)
	return zy, ctx
}

func TestZhaoYunRegistrationAndSpawnPassive(t *testing.T) {
	zy, ctx := newZhaoYunTestContext()

	spawnRes := zy.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 1 || spawnRes.Buffs[0].TemplateID != 342101 {
		t.Fatalf("expected OnSpawnResult passive buff 342101, got %+v", spawnRes.Buffs)
	}
}

func TestZhaoYunPassiveRageDurationExpiryAndBasicLifesteal(t *testing.T) {
	zy, ctx := newZhaoYunTestContext()

	// Taking damage gives 342102/342103 with 3000ms duration
	dmgRes := zy.OnTakeDamage(ctx, 2001, 200, false)
	if len(dmgRes.Buffs) != 2 || dmgRes.Buffs[0].DurationMS != 3000 || dmgRes.Buffs[1].DurationMS != 3000 {
		t.Fatalf("expected 3000ms rage buffs, got %+v", dmgRes.Buffs)
	}

	// Basic attack has 0.25 + 0.15*1 = 0.40 lifesteal
	b1 := zy.OnUseSkill(ctx, 0, 0, 700, 500)
	if len(b1.Fires) != 1 || !b1.Fires[0].Basic || b1.Fires[0].School != "physical" || math.Abs(b1.Fires[0].Lifesteal-0.40) > 1e-6 {
		t.Fatalf("unexpected basic fire with 1 rage stack: %+v", b1.Fires)
	}

	// Expire rage stacks after 3000ms -> lifesteal returns to 0.25
	zy.mu.Lock()
	zy.rageExpireAt = time.Now().UnixMilli() - 10
	zy.mu.Unlock()
	b2 := zy.OnUseSkill(ctx, 0, 0, 700, 500)
	if math.Abs(b2.Fires[0].Lifesteal-0.25) > 1e-6 {
		t.Fatalf("expected expired rage stacks to reset lifesteal to 0.25, got %v", b2.Fires[0].Lifesteal)
	}
}

func TestZhaoYunSkillEChargesHitBuffAndEpoch(t *testing.T) {
	zy, ctx := newZhaoYunTestContext()

	e := zy.OnUseSkill(ctx, 1, 0, 860, 500)
	if len(e.Cooldowns) != 1 || !e.Cooldowns[0].HasCount || e.Cooldowns[0].Count != 1 || e.Cooldowns[0].NextChargeMS == 0 {
		t.Fatalf("expected E CooldownEvent with HasCount=true Count=1, got %+v", e.Cooldowns)
	}

	// Miss (hitCount=0) -> no 342207; Hit (hitCount=2) -> 2x 342207 stacks
	sweep := e.Delayed[0].Run()
	if res0 := sweep.AreaHits[0].OnAreaHit(0); len(res0.Buffs) != 0 {
		t.Fatalf("expected no 342207 on miss, got %+v", res0.Buffs)
	}
	if res2 := sweep.AreaHits[0].OnAreaHit(2); len(res2.Buffs) != 2 || res2.Buffs[0].TemplateID != 342207 {
		t.Fatalf("expected 2x 342207 on 2 hits, got %+v", res2.Buffs)
	}

	// End of dash no longer grants unconditional 342207
	endRes := e.Delayed[len(e.Delayed)-1].Run()
	for _, b := range endRes.Buffs {
		if b.TemplateID == 342207 && !b.Remove {
			t.Fatalf("expected no unconditional 342207 at dash end")
		}
	}

	// Epoch guard cancels delayed sweep after respawn
	zy.OnSpawn(ctx)
	if len(e.Delayed[0].Run().AreaHits) != 0 {
		t.Fatalf("expected stale E delayed sweep cancelled after OnSpawn")
	}
}

func TestZhaoYunSkillRChargesAndEpoch(t *testing.T) {
	zy, ctx := newZhaoYunTestContext()

	r := zy.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(r.Cooldowns) != 1 || !r.Cooldowns[0].HasCount || r.Cooldowns[0].Count != 1 || r.Cooldowns[0].NextChargeMS == 0 {
		t.Fatalf("expected R CooldownEvent with HasCount=true Count=1, got %+v", r.Cooldowns)
	}
	if len(r.Delayed) != 5 {
		t.Fatalf("expected 5 delayed R stabs, got %d", len(r.Delayed))
	}
	stab := r.Delayed[0].Run()
	if len(stab.AreaHits) != 1 || stab.AreaHits[0].MarkBuff != 342208 || math.Abs(stab.AreaHits[0].MarkBonusMult-1.25) > 1e-6 {
		t.Fatalf("unexpected R stab: %+v", stab.AreaHits)
	}

	// Epoch guard cancels stale R stabs after respawn
	zy.OnSpawn(ctx)
	if len(r.Delayed[1].Run().AreaHits) != 0 {
		t.Fatalf("expected stale R stab cancelled after OnSpawn")
	}
}

func TestZhaoYunChannelAimRotation(t *testing.T) {
	zy, ctx := newZhaoYunTestContext()

	r := zy.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(r.Delayed) != 5 {
		t.Fatalf("expected 5 stabs, got %d", len(r.Delayed))
	}

	// Re-aim mid-channel via AimUpdatable
	var aimer AimUpdatable = zy
	if !aimer.UpdateChannelAim(500, 800) {
		t.Fatalf("expected UpdateChannelAim to return true during R channel")
	}

	stab2 := r.Delayed[1].Run()
	if len(stab2.AreaHits) != 1 || stab2.AreaHits[0].DestX != 500 || stab2.AreaHits[0].DestY != 800 {
		t.Fatalf("expected stab 2 to use rotated aim (500, 800), got %+v", stab2.AreaHits)
	}
	if len(stab2.SkillStops) != 1 || stab2.SkillStops[0].SkillID != 342401 {
		t.Fatalf("expected stab 2 to emit SkillStop 342401 before new SkillEvent, got %+v", stab2.SkillStops)
	}

	// Stab 5 ends channel
	r.Delayed[4].Run()
	if aimer.UpdateChannelAim(600, 600) {
		t.Fatalf("expected UpdateChannelAim to return false after stab 5")
	}
}

func TestZhaoYunSkillSpaceDashThroughWallsAndTwoPhaseDamage(t *testing.T) {
	zy, ctx := newZhaoYunTestContext()
	// Thin wall at x=700..730; 480px dash from x=500 lands at x=980 across the wall
	ctx.Walls = []WallRect{{Left: 700, Top: 400, Right: 730, Bottom: 600}}

	sp := zy.OnUseSkill(ctx, 2, 0, 980, 500)
	if len(sp.Delayed) != 2 || sp.Delayed[0].DelayMS != 100 || sp.Delayed[1].DelayMS != 1100 {
		t.Fatalf("expected Space delays 100ms and 1100ms, got %+v", sp.Delayed)
	}

	p1 := sp.Delayed[0].Run()
	if len(p1.Moves) != 1 || p1.Moves[0].DestX != 980 || p1.Moves[0].Speed != 960 {
		t.Fatalf("expected Space phase 1 to dash through thin wall to 980 at 960px/s, got %+v", p1.Moves)
	}
	if len(p1.AreaHits) != 1 || math.Abs(p1.AreaHits[0].DamageMult-2.57) > 1e-6 || p1.AreaHits[0].HalfWidth != 96 {
		t.Fatalf("unexpected Space phase 1 rect hit: %+v", p1.AreaHits)
	}

	p2 := sp.Delayed[1].Run()
	if len(p2.AreaHits) != 1 || math.Abs(p2.AreaHits[0].DamageMult-2.93) > 1e-6 || !p2.AreaHits[0].PushTargets {
		t.Fatalf("unexpected Space phase 2 pull & 2.93x hit: %+v", p2.AreaHits)
	}

	// Epoch guard cancels pending Space after respawn
	zy.OnSpawn(ctx)
	if len(sp.Delayed[0].Run().AreaHits) != 0 || len(sp.Delayed[1].Run().AreaHits) != 0 {
		t.Fatalf("expected stale Space cancelled after OnSpawn")
	}
}
