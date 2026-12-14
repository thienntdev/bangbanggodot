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
	if !sp.BypassMPCost || len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 || len(sp.Moves) != 0 || beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected Space windup (must allow free movement): %+v", sp)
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

func TestGiongSpaceWindupMoveLaunchShot3ProjectDestAndNPCTarget(t *testing.T) {
	beh := NewTankBehavior(10000043).(*GiongBehavior)
	ctx := newGiongTestCtx()
	beh.OnSpawn(ctx)

	// 1. 3rd enhanced basic shot (317102) fires only 1 bullet, projects full 552px even on closer cursor, and sets BlowOnEnd=true.
	beh.OnUseSkill(ctx, 0, 0, 620, 500)
	beh.OnUseSkill(ctx, 0, 0, 620, 500)
	b3 := beh.OnUseSkill(ctx, 0, 0, 620, 500)
	if len(b3.Fires) != 1 {
		t.Fatalf("expected exactly 1 fire on 3rd basic shot, got %d (%+v)", len(b3.Fires), b3.Fires)
	}
	if b3.Fires[0].Template != giongBasicBamboo || !b3.Fires[0].BlowOnEnd || b3.Fires[0].DestX != 1052 || b3.Fires[0].DestY != 500 {
		t.Fatalf("unexpected 3rd basic shot (expected 317102, BlowOnEnd=true, Dest=(1052,500)), got %+v", b3.Fires[0])
	}

	// 2. Space (317301) supports combat NPC target (IsStructure=false) and rejects structure NPC (IsStructure=true).
	npcStructCtx := newGiongTestCtx()
	npcStructCtx.NPCs = []ActorPosSnapshot{{ID: 5<<26 | 1, Camp: 2, X: 750, Y: 500, Alive: true, IsStructure: true}}
	if res := beh.OnUseSkill(npcStructCtx, 2, 5<<26|1, 750, 500); len(res.Skills) != 0 {
		t.Fatalf("expected Space to reject structure NPC target, got %+v", res)
	}

	npcMonsterCtx := newGiongTestCtx()
	npcID := uint32(5<<26 | 2)
	npcMonsterCtx.NPCs = []ActorPosSnapshot{{ID: npcID, Camp: 2, X: 750, Y: 500, Alive: true, IsStructure: false}}
	sp := beh.OnUseSkill(npcMonsterCtx, 2, npcID, 750, 500)
	if len(sp.Skills) != 1 || beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected Space windup to lock combat NPC and keep movement unlocked, got %+v locked=%v", sp, beh.IsMoveLocked(0))
	}

	// Simulate Giong walking to (640, 620) and target moving to (820, 440) before 1s windup finishes.
	beh.mu.Lock()
	fireAt := beh.readyAtMS
	beh.mu.Unlock()
	movedCtx := newGiongTestCtx()
	movedCtx.PosX, movedCtx.PosY = 640, 620
	movedCtx.NPCs = []ActorPosSnapshot{{ID: npcID, Camp: 2, X: 820, Y: 440, Alive: true, IsStructure: false}}
	spFire := beh.OnTick(movedCtx, fireAt)
	if len(spFire.Fires) != 1 {
		t.Fatalf("expected Space missile launch after 1s, got %+v", spFire)
	}
	f := spFire.Fires[0]
	if f.StartX != 640 || f.StartY != 620 || f.DestX != 820 || f.DestY != 440 || f.LifeMS != 3000 || !f.KeepAliveFullLife {
		t.Fatalf("expected Space launch from live moved pos (640,620) to live target (820,440) with LifeMS=3000, got %+v", f)
	}

	// 3. R (317401) brief 50ms windup still locks movement until OnTick fires it.
	rCtx := newGiongTestCtx()
	rRes := beh.OnUseSkill(rCtx, 10, 0, 800, 500)
	if len(rRes.Skills) != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected R windup to keep IsMoveLocked=true, got %+v", rRes)
	}
	beh.mu.Lock()
	rAt := beh.readyAtMS
	beh.mu.Unlock()
	beh.OnTick(rCtx, rAt)
	if beh.IsMoveLocked(rAt) {
		t.Fatalf("expected R OnTick to release IsMoveLocked")
	}
}
