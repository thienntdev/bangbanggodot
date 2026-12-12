package game

import "testing"

func TestSimayiRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(smyTankID)
	sm, ok := beh.(*SimayiBehavior)
	if !ok {
		t.Fatalf("expected *SimayiBehavior for %d, got %T", smyTankID, beh)
	}
	ctx := &ActorContext{
		ActorID:      101,
		TankID:       smyTankID,
		Camp:         1,
		PosX:         500,
		PosY:         500,
		TargetX:      800,
		TargetY:      500,
		EnergyAttack: 293,
		Config:       GetTankConfig(smyTankID),
		Bounds:       ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 800, Y: 500, Alive: true},
		},
		IsTargetAlive: func(id uint32) bool { return id == 202 || id == 101 },
	}
	spawnRes := sm.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) < 5 {
		t.Fatalf("expected OnSpawnResult to apply passive buffs 373101/373111, got %+v", spawnRes.Buffs)
	}

	// 1. Passive orb gain every 3000ms (XML 373101 iCoolTime=3000) with PreserveCooldown=true + OnKill grants 3 orbs (players only)
	if t1 := sm.OnTick(ctx, sm.lastOrbMS+3000); len(t1.SlotSwaps) != 1 || t1.SlotSwaps[0].SkillID != 373320 || !t1.SlotSwaps[0].PreserveCooldown || sm.orbCount != 1 {
		t.Fatalf("expected 1 orb on 3000ms tick with PreserveCooldown, got %+v (orbs=%d)", t1, sm.orbCount)
	}
	npcKillCtx := *ctx
	npcKillCtx.NonTankTarget = true
	if npcKill := sm.OnKill(&npcKillCtx, 9001); npcKill.HasEffects() {
		t.Fatalf("expected NPC kill NOT to grant orbs, got %+v", npcKill)
	}
	if k := sm.OnKill(ctx, 202); sm.orbCount != 3 || k.SlotSwaps[0].SkillID != 373340 {
		t.Fatalf("expected 3 orbs on player kill, got %+v (orbs=%d)", k, sm.orbCount)
	}

	// 2. E (373201): 300ms burst 1.83x + spawns field orb (8000ms -> 96px 1.83x)
	eRes := sm.OnUseSkill(ctx, 1, 0, 700, 500)
	if sm.eCount != 2 || len(eRes.Delayed) != 1 || !eRes.Cooldowns[0].HasCount {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	eCreate := eRes.Delayed[0].Run()
	if len(eCreate.AreaHits) != 1 || len(sm.fieldOrbs) != 1 {
		t.Fatalf("unexpected E orb creation: %+v (orbs=%d)", eCreate, len(sm.fieldOrbs))
	}

	// 3. Space invalid target guard + valid cast launches 3 passive orbs + 1 field orb (4 total), Speed=800, SkipDirectDamage=true
	if invalidSp := sm.OnUseSkill(ctx, 2, 0, 800, 500); invalidSp.HasEffects() {
		t.Fatalf("expected Space with no target to fail, got %+v", invalidSp)
	}
	sp := sm.OnUseSkill(ctx, 2, 202, 800, 500)
	if len(sp.Fires) != 2 || sp.Fires[0].Speed != 800 || !sp.Fires[0].SkipDirectDamage || len(sp.Delayed) != 3 || sm.orbCount != 0 {
		t.Fatalf("expected 1+1 immediate fires (speed=800) and 3 delayed (2 volleys + 1 373106), got fires=%d delayed=%d orbs=%d", len(sp.Fires), len(sp.Delayed), sm.orbCount)
	}

	// 3b. OnBulletHit volley scaling: 1.0x -> 1.5x -> 2.0x + HealSelfFlat
	h1 := sm.OnBulletHit(ctx, 373340, 202)
	h2 := sm.OnBulletHit(ctx, 373340, 202)
	h3 := sm.OnBulletHit(ctx, 373310, 202)
	if h1.AreaHits[0].DamageMult != 1.0 || h2.AreaHits[0].DamageMult != 1.5 || h3.AreaHits[0].DamageMult != 2.0 || h1.HealSelfFlat <= 0 {
		t.Fatalf("expected 1.0x/1.5x/2.0x scaling and heal, got h1=%.2f h2=%.2f h3=%.2f heal=%d",
			h1.AreaHits[0].DamageMult, h2.AreaHits[0].DamageMult, h3.AreaHits[0].DamageMult, h1.HealSelfFlat)
	}

	// 4. R (373401): cone 384px 45deg 1.83x + radial push 168px
	rRes := sm.OnUseSkill(ctx, 10, 0, 800, 500)
	if sm.rCount != 1 || len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Shape != "cone" || !rRes.AreaHits[0].PushTargets || !rRes.AreaHits[0].PushRadial || rRes.AreaHits[0].PushDist != 168 {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
}
