package game

import "testing"

func TestSniperRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(snTankID)
	sn, ok := beh.(*SniperBehavior)
	if !ok {
		t.Fatalf("expected *SniperBehavior for %d, got %T", snTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  snTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 900,
		TargetY: 500,
		Config:  GetTankConfig(snTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 900, Y: 500, Alive: true},
		},
	}
	spawnRes := sn.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 9 {
		t.Fatalf("expected 376101..376107 + camo on spawn, got %+v", spawnRes.Buffs)
	}

	// 1. Stationary 1500ms activates aimed basic (376151, 1600px/s) + PreserveCooldown
	tick := sn.OnTick(ctx, sn.aimBeginMS+1600)
	if !sn.aimedActive || len(tick.SlotSwaps) != 1 || tick.SlotSwaps[0].SkillID != snBasicAimed || !tick.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected aimed basic activation, got %+v", tick)
	}
	bAim := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bAim.Fires) != 1 || bAim.Fires[0].Template != snBasicAimed || bAim.Fires[0].Speed != 1600 || bAim.Fires[0].DamageMult != 2.0 {
		t.Fatalf("unexpected aimed basic: %+v", bAim)
	}

	// 2. E (376201): 1200px/s through-walls 1.75x + OnBulletHit push + 376203 speed buff
	eRes := sn.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Fires) != 1 || !eRes.Fires[0].ThroughWalls || eRes.Fires[0].Speed != 1200 || eRes.Fires[0].DamageMult != 1.75 {
		t.Fatalf("unexpected E: %+v", eRes)
	}
	eHit := sn.OnBulletHit(ctx, snSkillE, 202)
	if !eHit.AreaHits[0].NoDamage || eHit.AreaHits[0].PushDist != 240 || eHit.AreaHits[0].WallSlamBuff != snBuffEStun {
		t.Fatalf("unexpected E OnBulletHit: %+v", eHit)
	}

	// 3. Space (376301) -> 3 special shots (376310, 376320, 376330)
	sp := sn.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sn.specialActive || sp.SlotSwaps[0].SkillID != snShot1 {
		t.Fatalf("unexpected Space enter: %+v", sp)
	}
	s1 := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	s1Fire := s1.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if s1Fire.Fires[0].Template != snShot1 || s1Fire.Fires[0].Speed != 2400 || !s1Fire.Fires[0].SkipStructures || sn.specialIdx != 1 {
		t.Fatalf("unexpected Space shot 1: %+v", s1Fire)
	}
	sn.nextSpecialShotMS = 0
	s2 := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	s2Fire := s2.Delayed[1].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if s2Fire.Fires[0].Template != snShot2 || !s2Fire.Fires[0].SkipDirectDamage || sn.specialIdx != 2 {
		t.Fatalf("unexpected Space shot 2: %+v", s2Fire)
	}
	sn.nextSpecialShotMS = 0
	s3 := sn.OnUseSkill(ctx, 0, 0, 900, 500)
	s3Area := s3.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if s3Area.AreaHits[0].Shape != "rect" || !s3Area.AreaHits[0].SkipStructures || !s3Area.AreaHits[0].BlockedByDynamicWater || sn.specialActive {
		t.Fatalf("unexpected Space shot 3: %+v", s3Area)
	}

	// 4. R (376401): 100ms trap -> OnTick proximity 96px -> 1000ms blast 120px 2.05x (SkipStructures)
	rRes := sn.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.Delayed) != 1 {
		t.Fatalf("expected 100ms trap placement delayed action, got %+v", rRes)
	}
	rRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(sn.traps) != 1 {
		t.Fatalf("expected 1 armed trap, got %d", len(sn.traps))
	}
	// Far enemy (900, 500) does NOT trigger trap
	if noTrig := sn.OnTick(ctx, sn.aimBeginMS+100); len(noTrig.Delayed) != 0 {
		t.Fatalf("expected far enemy not to trigger mine")
	}
	// Nearby enemy (550, 500) triggers trap -> 1000ms blast
	ctxNear := *ctx
	ctxNear.Actors = []ActorPosSnapshot{{ID: 202, Camp: 2, X: 550, Y: 500, Alive: true}}
	trig := sn.OnTick(&ctxNear, sn.aimBeginMS+120)
	if len(trig.Delayed) != 1 || trig.Delayed[0].Run().AreaHits[0].DamageMult != 2.05 {
		t.Fatalf("expected mine trigger + 2.05x blast, got %+v", trig)
	}
}
