package game

import (
	"math"
	"testing"
	"time"
)

func newGiongTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1020,
		TankID:  10000043,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000043),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 2002, Camp: 2, X: 800, Y: 500, Alive: true},
			{ID: 2003, Camp: 2, X: 872, Y: 500, Alive: true}, // 72px from (800,500) -> bamboo falloff 1.875x
		},
	}
}

func TestGiongRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000043)
	if _, ok := beh.(*GiongBehavior); !ok {
		t.Fatalf("expected *GiongBehavior for 10000043, got %T", beh)
	}
	cfg := GetTankConfig(10000043)
	if cfg == nil {
		t.Fatal("missing tank config for 10000043")
	}
	if cfg.Combat.Attack != 261 || cfg.Combat.Pierce != 32 || cfg.HP != 2425 {
		t.Fatalf("unexpected Thanh Giong stats: %+v", cfg)
	}
}

func TestGiong3ShotPassiveEPierceSpaceHomingAndRCleanse(t *testing.T) {
	ctx := newGiongTestCtx()
	beh := NewTankBehavior(10000043).(*GiongBehavior)
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != 1 || spawn.Buffs[0].TemplateID != giongPassiveBuff {
		t.Fatalf("expected passive buff 317101 on spawn, got %+v", spawn.Buffs)
	}

	// 0. 3-shot basic cycle: 317100 -> 317100 -> 317102 (SkipDirectDamage, Speed=1183, bamboo falloff 2.5 - 1.25*d/144)
	b1 := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	b2 := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	b3 := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if b1.Fires[0].Template != giongBasicNormal || b2.Fires[0].Template != giongBasicNormal || b3.Fires[0].Template != giongBasicBamboo ||
		!b3.Fires[0].SkipDirectDamage || b3.Fires[0].Speed != 1183 {
		t.Fatalf("unexpected 3-shot basic cycle: b3=%+v", b3.Fires[0])
	}
	b3Hit := beh.OnBulletHit(ctx, giongBasicBamboo, 2002)
	if len(b3Hit.AreaHits) != 2 || math.Abs(b3Hit.AreaHits[0].DamageMult-2.5) > 0.01 || math.Abs(b3Hit.AreaHits[1].DamageMult-1.875) > 0.01 {
		t.Fatalf("expected 144px bamboo falloff (2.5x center, 1.875x at 72px), got %+v", b3Hit.AreaHits)
	}

	// 1. E (317201): ThroughWalls, HitRadius=72, piercing 2.15x physical + 1s stun 317211
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || len(eRes.Fires) != 1 || !eRes.Fires[0].Piercing || !eRes.Fires[0].ThroughWalls || eRes.Fires[0].HitRadius != 72 || eRes.Fires[0].DamageMult != 2.15 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	eHit := beh.OnBulletHit(ctx, giongSkillE, 2002)
	if len(eHit.Buffs) != 1 || eHit.Buffs[0].TemplateID != giongBuffEStun {
		t.Fatalf("expected stun 317211 on E hit, got %+v", eHit)
	}

	// 2. Space (317301): >960px rejected; <=960px -> 1000ms windup -> homing interceptable 317301 -> 3.0x/2.0x + 20% missing HP true
	farCtx := newGiongTestCtx()
	farCtx.Actors = []ActorPosSnapshot{{ID: 2002, Camp: 2, X: 1600, Y: 500, Alive: true}}
	if spFar := beh.OnUseSkill(farCtx, 2, 2002, 1600, 500); len(spFar.Skills) != 0 {
		t.Fatalf("expected Space >960px to be rejected, got %+v", spFar)
	}
	sp := beh.OnUseSkill(ctx, 2, 2002, 800, 500)
	if !sp.BypassMPCost || len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	// Non-CC damage must not interrupt Space windup
	if dmgNoCC := beh.OnTakeDamage(ctx, 2002, 50, false); len(dmgNoCC.SkillStops) != 0 {
		t.Fatalf("non-CC damage must not interrupt Space windup, got %+v", dmgNoCC)
	}
	beh.mu.Lock()
	spFireAt := beh.readyAtMS
	beh.mu.Unlock()
	spFire := beh.OnTick(ctx, spFireAt)
	if len(spFire.Fires) != 1 || spFire.Fires[0].TargetID != 2002 || !spFire.Fires[0].HomingInterceptable || !spFire.Fires[0].SkipDirectDamage || !spFire.Fires[0].ThroughWalls {
		t.Fatalf("unexpected Space homing missile: %+v", spFire)
	}
	spHit := beh.OnBulletHit(ctx, giongSkillSpace, 2002)
	if len(spHit.AreaHits) != 2 || spHit.AreaHits[0].DamageMult != 3.0 || spHit.AreaHits[1].DamageMult != 2.0 || spHit.AreaHits[0].ExtraTrueMissingPct != 0.20 {
		t.Fatalf("unexpected Space blast AOE (3.0x locked, 2.0x other, 0.20 missing true): %+v", spHit.AreaHits)
	}

	// 3. R (317401): CleanseCC + 3 buffs + 50ms ThroughWalls shot + 3 enhanced basics (+25% range)
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if !rRes.BypassMPCost || !rRes.CleanseCC || len(rRes.Buffs) != 3 || rRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected R cast: %+v", rRes)
	}
	beh.mu.Lock()
	rFireAt := beh.readyAtMS
	beh.mu.Unlock()
	rFire := beh.OnTick(ctx, rFireAt)
	if len(rFire.Fires) != 1 || rFire.Fires[0].Template != giongSkillR || !rFire.Fires[0].ThroughWalls || !rFire.Fires[0].SkipDirectDamage {
		t.Fatalf("expected ThroughWalls SkipDirectDamage R shot after 50ms, got %+v", rFire)
	}
}
