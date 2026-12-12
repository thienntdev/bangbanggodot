package game

import (
	"testing"
	"time"
)

func TestJokerRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(jkTankID)
	jk, ok := beh.(*JokerBehavior)
	if !ok {
		t.Fatalf("expected *JokerBehavior for %d, got %T", jkTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  jkTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		MaxHP:   2000,
		Config:  GetTankConfig(jkTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	jk.OnSpawn(ctx)

	// Passive buffs via OnSpawnResult
	spawnRes := jk.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 2 || spawnRes.Buffs[0].TemplateID != jkPassiveID || spawnRes.Buffs[1].TemplateID != jkPassiveMark {
		t.Fatalf("expected passive buffs on OnSpawnResult, got %+v", spawnRes.Buffs)
	}

	// 1. Basic attack (451100)
	basic := jk.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != jkBasicAttack || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic {
		t.Fatalf("unexpected basic attack result: %+v", basic)
	}

	// 2. E (451201) 3 charges + CDR recharge + delayed explosion + proc on hit only
	ctxCDR := *ctx
	ctxCDR.CDRPct = 0.25
	eRes := jk.OnUseSkill(&ctxCDR, 1, 0, 700, 500)
	if len(eRes.Objects) != 1 || eRes.Objects[0].Template != jkSkillE || !eRes.Objects[0].DestroyOnExpire || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E result: %+v", eRes)
	}
	if len(eRes.Cooldowns) != 1 || !eRes.Cooldowns[0].HasCount || eRes.Cooldowns[0].Count != 2 {
		t.Fatalf("expected E charge count=2 in cooldown event, got %+v", eRes.Cooldowns)
	}
	// Verify recharge time scaled by CDR (8000 * 0.75 = 6000ms)
	jk.mu.Lock()
	recharge := jk.eRechargeMS
	jk.mu.Unlock()
	if recharge != 6000 {
		t.Fatalf("expected E recharge 6000ms with 25%% CDR, got %d", recharge)
	}
	eExpl := eRes.Delayed[0].Run()
	if len(eExpl.AreaHits) != 1 || eExpl.AreaHits[0].Radius != 144 || eExpl.AreaHits[0].DamageMult != 3.54 {
		t.Fatalf("unexpected E explosion: %+v", eExpl)
	}
	if missProc := eExpl.AreaHits[0].OnAreaHit(0); missProc.HealSelfMaxPct != 0 {
		t.Fatalf("expected no passive proc on E miss, got %+v", missProc)
	}
	if hitProc := eExpl.AreaHits[0].OnAreaHit(1); hitProc.HealSelfMaxPct != 0.08 || len(hitProc.CooldownPcts) != 3 {
		t.Fatalf("expected 8%% heal + 3 CD reductions on E hit, got %+v", hitProc)
	}

	// 3. Space (451301) through walls + Soul Tear 24px distance-based ticks + cleanse gate
	sp := jk.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(sp.Fires) != 1 || !sp.Fires[0].ThroughWalls || sp.Fires[0].DamageMult != 4.12 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	spHit := jk.OnBulletHit(ctx, jkSkillSpace, 202)
	if len(spHit.Buffs) != 1 || spHit.Buffs[0].TemplateID != jkBuffTearPre || len(spHit.Delayed) != 1 {
		t.Fatalf("unexpected Space OnBulletHit: %+v", spHit)
	}
	// 3a. If 451302 was cleansed before 500ms, Soul Tear must not start
	cleansedLive := &DelayedContext{
		IsTargetAlive: func(id uint32) bool { return true },
		HasBuffFrom:   func(targetID, buffTpl, casterID uint32) bool { return false },
	}
	if canceled := spHit.Delayed[0].RunEx(cleansedLive); canceled.HasEffects() {
		t.Fatalf("expected Soul Tear canceled when 451302 cleansed, got %+v", canceled)
	}
	// 3b. Valid 500ms transition -> 451303 + 20ms distance polling (0px -> 0 ticks, 50px -> 2 ticks)
	posX := int16(700)
	live := &DelayedContext{
		IsTargetAlive: func(id uint32) bool { return true },
		HasBuffFrom:   func(targetID, buffTpl, casterID uint32) bool { return true },
		Actors:        []ActorPosSnapshot{{ID: 202, X: posX, Y: 500, Alive: true}},
	}
	tearStart := spHit.Delayed[0].RunEx(live)
	if len(tearStart.Buffs) != 1 || tearStart.Buffs[0].TemplateID != jkBuffTear || len(tearStart.Delayed) != 1 {
		t.Fatalf("unexpected Soul Tear start: %+v", tearStart)
	}
	// Stationary poll -> 0 ticks
	poll1 := tearStart.Delayed[0].RunEx(live)
	if len(poll1.AreaHits) != 0 || len(poll1.Delayed) != 1 {
		t.Fatalf("expected 0 ticks when stationary, got %+v", poll1)
	}
	// Move 50px -> floor(50/24) = 2 true damage ticks of 0.36x
	live.Actors[0].X = 750
	poll2 := poll1.Delayed[0].RunEx(live)
	if len(poll2.AreaHits) != 2 || poll2.AreaHits[0].School != "true" || poll2.AreaHits[0].DamageMult != 0.36 {
		t.Fatalf("expected 2 true-damage ticks after 50px move, got %+v", poll2)
	}

	// 4. R (451401) blink + stealth + destructible NPC clone (8% HP proc & early death explosion)
	rRes := jk.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Moves) != 1 || len(rRes.Objects) != 1 || !rRes.Objects[0].RegisterNPC || rRes.Objects[0].ObjectKind != 5 || len(rRes.Buffs) != 1 || rRes.Buffs[0].TemplateID != jkBuffStealth {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	rRes.Objects[0].OnSpawned(9001)
	// Wait past passive 250ms ICD so clone damage proc can trigger
	time.Sleep(260 * time.Millisecond)
	tickDmg := jk.OnTick(&ActorContext{
		ActorID: 101,
		NPCs:    []ActorPosSnapshot{{ID: 9001, HP: 1800, MaxHP: 2000, Alive: true}}, // lost 200 = 10% >= 8%
	}, time.Now().UnixMilli())
	if tickDmg.HealSelfMaxPct != 0.08 || len(tickDmg.CooldownPcts) != 3 {
		t.Fatalf("expected passive proc when clone lost >= 8%% MaxHP, got %+v", tickDmg)
	}
	// Early clone death -> immediate 2.7x explosion, and 2000ms timer becomes no-op
	tickDead := jk.OnTick(&ActorContext{
		ActorID: 101,
		NPCs:    []ActorPosSnapshot{{ID: 9001, HP: 0, MaxHP: 2000, Alive: false}},
	}, time.Now().UnixMilli())
	if len(tickDead.AreaHits) != 1 || tickDead.AreaHits[0].DamageMult != 2.7 || tickDead.AreaHits[0].Radius != 144 {
		t.Fatalf("expected immediate 2.7x explosion on early clone death, got %+v", tickDead)
	}
	if late := rRes.Delayed[0].RunEx(&DelayedContext{}); late.HasEffects() {
		t.Fatalf("expected 2000ms R timer to be no-op after early explosion, got %+v", late)
	}

	unstealth := jk.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(unstealth.Buffs) != 1 || !unstealth.Buffs[0].Remove || unstealth.Buffs[0].TemplateID != jkBuffStealth {
		t.Fatalf("expected basic attack to clear stealth buff 451403, got %+v", unstealth.Buffs)
	}
}
