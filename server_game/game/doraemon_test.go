package game

import (
	"math"
	"testing"
	"time"
)

func newDoraTestBattle(t *testing.T) (*BattleState, map[uint32]*MemberPos, uint32, uint32, uint32) {
	t.Helper()
	const (
		doraID  uint32 = 8001
		allyID  uint32 = 8002
		enemyID uint32 = 8003
	)
	bs := NewBattleState(180000)
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(doraID, 3000, 1, doraTankID, 500, 500)
	bs.AddMember(allyID, 3000, 1, 10000001, 700, 500)
	bs.AddMember(enemyID, 6000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	pos := map[uint32]*MemberPos{
		doraID:  {X: 500, Y: 500},
		allyID:  {X: 700, Y: 500},
		enemyID: {X: 700, Y: 500},
	}
	return bs, pos, doraID, allyID, enemyID
}

func TestDoraemonPassiveAndBasicRules(t *testing.T) {
	beh := NewTankBehavior(doraTankID)
	dr, ok := beh.(*DoraemonBehavior)
	if !ok {
		t.Fatalf("expected *DoraemonBehavior for %d, got %T", doraTankID, beh)
	}
	bs, pos, doraID, _, enemyID := newDoraTestBattle(t)
	now := time.Now().UnixMilli()
	ctx := &ActorContext{
		ActorID:        doraID,
		TankID:         doraTankID,
		Camp:           1,
		PosX:           500,
		PosY:           500,
		HP:             2500,
		MaxHP:          3000,
		FireIntervalMS: 650,
		Config:         GetTankConfig(doraTankID),
		Bounds:         bs.MapBounds,
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli())
		},
	}
	dr.OnSpawn(ctx)

	// Spawn passive 354101
	sp := dr.OnSpawnResult(ctx)
	if len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != doraPassiveID {
		t.Fatalf("expected 354101 in OnSpawnResult, got %+v", sp.Buffs)
	}

	// 1. Basic start == dest -> no shot, no CD; short aim < 480px MUST project full 480px along ray; ExactCooldown FireIntervalMS
	if noop := dr.OnUseSkill(ctx, 0, 0, 500, 500); len(noop.Fires) != 0 || len(noop.Cooldowns) != 0 {
		t.Fatalf("expected start==dest basic to return empty, got %+v", noop)
	}
	bShort := dr.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(bShort.Fires) != 1 || bShort.Fires[0].DestX != 980 || bShort.Fires[0].DestY != 500 {
		t.Fatalf("expected short-aim basic shot to project full 480px (980,500), got %+v", bShort.Fires)
	}
	bShot := dr.OnUseSkill(ctx, 0, 0, 1100, 500)
	if len(bShot.Fires) != 1 || bShot.Fires[0].Speed != 686 || bShot.Fires[0].DestX != 980 {
		t.Fatalf("unexpected basic fire: %+v", bShot.Fires)
	}
	if len(bShot.Cooldowns) != 1 || !bShot.Cooldowns[0].ExactCooldown || bShot.Cooldowns[0].CooldownMS != 650 {
		t.Fatalf("unexpected basic cooldown: %+v", bShot.Cooldowns)
	}

	// 2. Shield-only absorb (HasHPLoss: true, HPLoss: 0) -> no passive procs
	ctx.HasHPLoss = true
	ctx.HPLoss = 0
	if noProc := dr.OnTakeDamage(ctx, enemyID, 200, true); noProc.HasEffects() {
		t.Fatalf("expected 0 HPLoss damage not to trigger passive, got %+v", noProc)
	}

	// 3. HP >= 30% -> speed 354111 only, no Bamboo Copter
	ctx.HPLoss = 200
	ctx.HP = 1000 // 33.3% >= 30%
	above30 := dr.OnTakeDamage(ctx, enemyID, 200, true)
	if len(above30.Buffs) != 1 || above30.Buffs[0].TemplateID != doraBuffSpdHit || above30.Buffs[0].DurationMS != 2000 {
		t.Fatalf("expected only 354111 (2000ms) at >=30%% HP, got %+v", above30.Buffs)
	}

	// 4. HP < 30% -> 354111 + 354121..126 (4000ms; CD indicator 354123 = 30000ms)
	ctx.HP = 800 // 26.7% < 30%
	below30 := dr.OnTakeDamage(ctx, enemyID, 200, true)
	if len(below30.Buffs) != 7 {
		t.Fatalf("expected 7 passive buffs below 30%% HP, got %+v", below30.Buffs)
	}
	for _, bf := range below30.Buffs {
		bs.ApplyBuff(bf, doraID, now)
	}
	// Second hit within 30s ICD only grants 354111
	again := dr.OnTakeDamage(ctx, enemyID, 50, true)
	if len(again.Buffs) != 1 || again.Buffs[0].TemplateID != doraBuffSpdHit {
		t.Fatalf("expected ICD to block repeat Bamboo Copter, got %+v", again.Buffs)
	}
	// Basic blocked during 354124 (ValB=1), E/Space/R still castable; casting R cancels Bamboo Copter -> 354131
	if bs.CanCastSlot(doraID, 0, now+100) || !bs.CanCastSlot(doraID, 1, now+100) || !bs.CanCastSlot(doraID, 2, now+100) {
		t.Fatalf("expected 354124 to block only slot 0 basic attack")
	}
	if bs.HasHardControl(doraID, now+100) {
		t.Fatalf("expected self 354124 not to count as hard control")
	}

	// Projectiles must skip flying Doraemon (354121) at (500,500) and pass straight through to hit ally 8002 at (700,500), while AOE STILL hits 354121!
	bs.AddBullet(&BulletFlight{
		ID: 9901, OwnerID: enemyID, Camp: 2, Template: 301100,
		StartX: 300, StartY: 500, DestX: 700, DestY: 500,
		Speed: 1000, StartTime: now, LifeMS: 500,
		Power: 300, School: "physical", DamageMult: 1.0, Basic: true,
	})
	var hitAllyBehindDora bool
	for step := int64(50); step <= 450; step += 50 {
		tr := bs.TickAt(now+step, pos)
		for _, bh := range tr.BulletHits {
			if bh.TargetID == doraID {
				t.Fatalf("expected projectile to ignore flying Doraemon (354121), got hit on doraID: %+v", bh)
			}
			if bh.TargetID == 8002 {
				hitAllyBehindDora = true
			}
		}
	}
	if !hitAllyBehindDora {
		t.Fatalf("expected projectile to pass through flying Doraemon and hit ally behind him")
	}
	aoePre := bs.GetMemberState(doraID).HP
	bs.ApplyAreaHit(enemyID, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500,
		Radius: 120, School: "energy", DamageMult: 1.0,
	}, pos, now+100)
	if bs.GetMemberState(doraID).HP >= aoePre {
		t.Fatalf("expected AOE to still hit flying Doraemon (354121), hp remained %d", aoePre)
	}

	// On-cooldown casts must NOT cancel active Bamboo Copter or lock Space ready
	cdCtx := *ctx
	cdCtx.SlotOnCD = true
	if cdRes := dr.OnUseSkill(&cdCtx, 1, 0, 800, 500); cdRes.HasEffects() {
		t.Fatalf("expected SlotOnCD E cast to return empty without canceling flight, got %+v", cdRes)
	}
	if dr.flightUntilMS == 0 {
		t.Fatalf("expected SlotOnCD E cast to keep flightUntilMS intact")
	}
	if cdSp := dr.OnUseSkill(&cdCtx, 2, 0, 800, 500); cdSp.HasEffects() || dr.IsMoveLocked(time.Now().UnixMilli()+10) {
		t.Fatalf("expected SlotOnCD Space cast not to lock movement or cancel flight, got %+v", cdSp)
	}

	// Cancel flight via valid R
	rRes := dr.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Buffs) != 6 || rRes.Buffs[5].TemplateID != doraBuffFlyEnd {
		t.Fatalf("expected R to remove 5 fly buffs and grant 354131, got %+v", rRes.Buffs)
	}
}

func TestDoraemonTrapNonStackingAndPairedReactionOrder(t *testing.T) {
	bs, pos, doraID, allyID, enemyID := newDoraTestBattle(t)
	now := time.Now().UnixMilli()
	dr := NewTankBehavior(doraTankID).(*DoraemonBehavior)

	ctx := &ActorContext{
		ActorID:      doraID,
		TankID:       doraTankID,
		Camp:         1,
		PosX:         500,
		PosY:         500,
		EnergyAttack: 200,
		CDRPct:       0.25, // E base 8000 -> 6000
		Config:       GetTankConfig(doraTankID),
		Bounds:       bs.MapBounds,
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return bs.HasBuffFromCaster(tid, bid, cid, time.Now().UnixMilli())
		},
	}
	dr.OnSpawn(ctx)

	eRes := dr.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected 25%% CDR E cooldown 6000ms, got %+v", eRes.Cooldowns)
	}
	if len(eRes.Objects) != 2 || len(eRes.Delayed) != 1 || !eRes.Delayed[0].RunEvenDead || eRes.Delayed[0].DelayMS != 500 {
		t.Fatalf("unexpected E setup: %+v", eRes)
	}
	eRes.Objects[0].OnSpawned(4001)
	eRes.Objects[1].OnSpawned(4002)

	// Open at 500ms + simulate 13 ticks (0..12) every 250ms, verifying stasis skip & non-stacking 500ms ICD.
	live := &DelayedContext{
		PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{
			{ID: allyID, Camp: 1, X: 700, Y: 500, Alive: true},
			{ID: enemyID, Camp: 2, X: 700, Y: 500, Alive: true},
		},
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now) },
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		IsTargetInStasis: func(tid uint32) bool {
			return bs.IsInStasis(tid, now)
		},
	}
	// Apply 354404 stasis to ally initially -> E tick 0 must skip stasis ally
	bs.ApplyBuff(BuffEvent{TargetID: allyID, TemplateID: doraBuffPortalStasis, DurationMS: 1000}, doraID, now)
	cur := eRes.Delayed[0].RunEx(live)
	if len(cur.Objects) != 2 || !cur.Objects[0].Remove || cur.Objects[0].ObjectID != 4002 || cur.Objects[1].Template != doraObjTrapOpen {
		t.Fatalf("expected open phase to remove warn 4002 and spawn open trap 354203, got %+v", cur.Objects)
	}
	cur.Objects[1].OnSpawned(4003)
	if len(cur.Heals) != 0 || len(cur.CleanseTargetIDs) != 0 {
		t.Fatalf("expected E tick 0 to skip ally in stasis 354404, got heals=%+v", cur.Heals)
	}
	// Clear stasis on ally for tick 1 -> heals 418 (200*2.09), cleanses, +30 MP, applies 354209/354210
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: allyID, TemplateID: doraBuffPortalStasis}, doraID, now)
	bs.ApplyBuff(BuffEvent{TargetID: allyID, TemplateID: 216, DurationMS: 2000}, enemyID, now)
	bs.States[allyID].HP = 1500
	bs.States[allyID].MP = 100
	cur = cur.Delayed[0].RunEx(live) // index 1
	if len(cur.CleanseTargetIDs) != 1 || len(cur.Heals) != 1 || cur.Heals[0].Amount != 418 || len(cur.TargetMPs) != 1 || cur.TargetMPs[0].Delta != 30 {
		t.Fatalf("unexpected ally E benefits at tick 1: cleanse=%+v heals=%+v mps=%+v", cur.CleanseTargetIDs, cur.Heals, cur.TargetMPs)
	}
	for _, bf := range cur.Buffs {
		bs.ApplyBuff(bf, doraID, now)
	}
	// Ensure 354209 / 354210 do NOT auto-tick in TickAt even across 3500ms!
	tickRes := bs.TickAt(now+3500, pos)
	if len(tickRes.Deaths) != 0 || len(tickRes.TakeDamages) != 0 {
		t.Fatalf("expected 354209/354210 not to periodic-tick")
	}

	// Second E trap cast overlapping at (700, 500): on index 2, first trap damages enemy and updates 500ms ICD; second trap at same moment must skip damage!
	e2 := dr.OnUseSkill(ctx, 1, 0, 700, 500)
	cur2 := e2.Delayed[0].RunEx(live) // e2 index 0
	cur2 = cur2.Delayed[0].RunEx(live) // e2 index 1
	// Advance cur to index 2 (has AreaHit 0.5x = 100) and cur2 to index 2 right away
	cur = cur.Delayed[0].RunEx(live)  // index 2
	cur2 = cur2.Delayed[0].RunEx(live) // e2 index 2 (within 500ms ICD)
	if len(cur.AreaHits) != 1 || len(cur2.AreaHits) != 0 {
		t.Fatalf("expected overlapping trap non-stacking 500ms ICD: first=%d second=%d", len(cur.AreaHits), len(cur2.AreaHits))
	}

	// Verify tick runs through index 12 and removes base + open objects at index 12
	for len(cur.Delayed) > 0 {
		cur = cur.Delayed[0].RunEx(live)
	}
	if len(cur.Objects) != 2 || !cur.Objects[0].Remove || !cur.Objects[1].Remove {
		t.Fatalf("expected index 12 to remove base+open objects, got %+v", cur.Objects)
	}

	// Verify paired E + Space reaction dedup per (eToken, spToken, target)
	eToken1 := uint64(9001)
	spToken1 := uint64(9002)
	rx1, ok1 := dr.triggerPairedReactionLocked(enemyID, eToken1, "e", doraID, doraSkillE, now, func(tid, tpl, cid uint32) bool {
		return bs.HasBuffFromCaster(tid, tpl, cid, now)
	}, false)
	if ok1 || len(rx1.AreaHits) != 0 {
		t.Fatalf("expected no reaction before Space mark")
	}
	bs.ApplyBuff(BuffEvent{TargetID: enemyID, CasterID: doraID, TemplateID: doraBuffEMark, DurationMS: 3000}, doraID, now)
	bs.ApplyBuff(BuffEvent{TargetID: enemyID, CasterID: doraID, TemplateID: doraBuffSpMark, DurationMS: 3000}, doraID, now)

	rx2, ok2 := dr.triggerPairedReactionLocked(enemyID, spToken1, "space", doraID, doraSkillSpace, now, func(tid, tpl, cid uint32) bool {
		return bs.HasBuffFromCaster(tid, tpl, cid, now)
	}, true)
	if !ok2 || len(rx2.AreaHits) != 1 || math.Abs(rx2.AreaHits[0].TargetMaxHPPct-0.10) > 1e-6 || rx2.AreaHits[0].School != "true" {
		t.Fatalf("expected 10%% MaxHP true reaction AreaHit, got ok=%v res=%+v", ok2, rx2)
	}
	// Simulate callback firing after ApplyAreaHit matched 354208
	preHP := bs.States[enemyID].HP
	tr, hits := bs.ApplyAreaHit(doraID, 1, rx2.AreaHits[0], pos, now)
	if len(hits) != 1 || bs.States[enemyID].HP != preHP-600 || len(tr.TakeDamages) != 1 {
		t.Fatalf("expected exact 600 (10%% of 6000) true damage, got hits=%v hp=%d->%d", hits, preHP, bs.States[enemyID].HP)
	}
	rx2.AreaHits[0].OnAreaHitTargets(hits)
	// Same pair refreshed -> must NOT react again
	if _, okDup := dr.triggerPairedReactionLocked(enemyID, eToken1, "e", doraID, doraSkillE, now+100, func(tid, tpl, cid uint32) bool {
		return bs.HasBuffFromCaster(tid, tpl, cid, now+100)
	}, false); okDup {
		t.Fatalf("expected duplicate reaction for same (eToken, spToken) pair to be blocked")
	}
}

func TestDoraemonSpaceInterruptLivePosBlockedAndRPortalDeath(t *testing.T) {
	bs, _, doraID, _, _ := newDoraTestBattle(t)
	now := time.Now().UnixMilli()
	dr := NewTankBehavior(doraTankID).(*DoraemonBehavior)
	ctx := &ActorContext{
		ActorID:      doraID,
		TankID:       doraTankID,
		Camp:         1,
		PosX:         500,
		PosY:         500,
		EnergyAttack: 250,
		Config:       GetTankConfig(doraTankID),
		Bounds:       bs.MapBounds,
		Walls:        []WallRect{{Left: 650, Top: 400, Right: 750, Bottom: 600}},
	}
	dr.OnSpawn(ctx)

	// 1. Space 50ms windup -> IsMoveLocked -> CC cancels with SkillStopEvent
	sp := dr.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Moves) != 1 || sp.Moves[0].MoveType != 5 || len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 || !dr.IsMoveLocked(time.Now().UnixMilli()+10) {
		t.Fatalf("unexpected Space windup state: %+v locked=%v", sp, dr.IsMoveLocked(now+10))
	}
	tickStop := dr.OnTick(&ActorContext{ActorID: doraID, Stunned: true}, now+20)
	if len(tickStop.SkillStops) != 1 || tickStop.SkillStops[0].SkillID != doraSkillSpace || dr.IsMoveLocked(now+25) {
		t.Fatalf("expected Stun in OnTick to stop Space ready and unlock movement, got %+v", tickStop)
	}
	// Stale DelayedAction after interrupt does nothing
	if stale := sp.Delayed[0].RunEx(&DelayedContext{PosX: 520, PosY: 500}); stale.HasEffects() {
		t.Fatalf("expected stale Space launch after interrupt to be ignored, got %+v", stale)
	}

	// 2. Space launch uses live PosX/Y and OnBlocked removes warning
	sp2 := dr.OnUseSkill(ctx, 2, 0, 900, 500)
	sp2.Objects[0].OnSpawned(5001)
	launch := sp2.Delayed[0].RunEx(&DelayedContext{PosX: 550, PosY: 510})
	if len(launch.Fires) != 1 || launch.Fires[0].StartX != 550 || launch.Fires[0].StartY != 510 || !launch.Fires[0].IgnoreActors || !launch.Fires[0].BlockEndsBullet {
		t.Fatalf("unexpected Space live launch: %+v", launch.Fires)
	}
	blk := launch.Fires[0].OnBlocked()
	if len(blk.Objects) != 1 || !blk.Objects[0].Remove || blk.Objects[0].ObjectID != 5001 {
		t.Fatalf("expected OnBlocked to remove warning 5001, got %+v", blk.Objects)
	}

	// 3. R clamps past wall [650..750] to legal ClearTankLanding, orb SkipsProjectileBlock, lands clear outside wall, death before landing aborts portal
	r := dr.OnUseSkill(ctx, 10, 0, 700, 500) // dest inside wall -> lands clear outside wall
	if len(r.Fires) != 1 || !r.Fires[0].SkipProjectileBlock || (r.Fires[0].DestX >= 650 && r.Fires[0].DestX <= 750) {
		t.Fatalf("unexpected R launch or wall landing: %+v", r.Fires)
	}
	deathBeforeOpen := dr.OnTakeDamage(&ActorContext{ActorID: doraID, Killed: true}, 202, 5000, true)
	_ = deathBeforeOpen
	if portal := r.Fires[0].OnEnd(r.Fires[0].DestX, r.Fires[0].DestY); portal.HasEffects() {
		t.Fatalf("expected R orb finishing after caster death NOT to spawn portal, got %+v", portal)
	}

	// 4. Dist == 0 Space & R flights keep KeepAliveFullLife=true until LifeMS (600ms / 500ms) instead of expiring on tick 1
	dr.OnSpawn(ctx)
	rZero := dr.OnUseSkill(ctx, 10, 0, ctx.PosX, ctx.PosY)
	if len(rZero.Fires) != 1 || !rZero.Fires[0].KeepAliveFullLife || rZero.Fires[0].LifeMS != 500 {
		t.Fatalf("expected dist==0 R orb KeepAliveFullLife=true LifeMS=500, got %+v", rZero.Fires)
	}
	rFlight := &BulletFlight{
		ID: 777, OwnerID: doraID, Camp: 1, Template: doraSkillR,
		StartX: 500, StartY: 500, DestX: 500, DestY: 500,
		Speed: 1, StartTime: now, LifeMS: 500, KeepAliveFullLife: true,
	}
	if rFlight.IsExpired(now + 100) {
		t.Fatalf("expected KeepAliveFullLife dist==0 bullet NOT to expire at 100ms")
	}
	if !rFlight.IsExpired(now + 500) {
		t.Fatalf("expected KeepAliveFullLife dist==0 bullet to expire at 500ms")
	}
	// Verify ShouldSpawn cancels portal if Doraemon dies between OnEnd and object broadcast
	rOpen := rZero.Fires[0].OnEnd(500, 500)
	if len(rOpen.Objects) != 1 || rOpen.Objects[0].ShouldSpawn == nil || !rOpen.Objects[0].ShouldSpawn() {
		t.Fatalf("expected R portal ShouldSpawn true while alive")
	}
	dr.OnTakeDamage(&ActorContext{ActorID: doraID, Killed: true}, 202, 5000, true)
	if rOpen.Objects[0].ShouldSpawn() {
		t.Fatalf("expected R portal ShouldSpawn false after Doraemon dies before object spawn broadcast")
	}
}
