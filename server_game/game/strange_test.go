package game

import (
	"testing"
	"time"
)

func newStrangeCtx(actors ...ActorPosSnapshot) *ActorContext {
	return &ActorContext{
		ActorID:      101,
		TankID:       dsTankID,
		Camp:         1,
		PosX:         500,
		PosY:         500,
		TargetX:      900,
		TargetY:      500,
		HP:           2950,
		MaxHP:        2950,
		EnergyAttack: 254,
		Config:       GetTankConfig(dsTankID),
		Bounds:       ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors:       actors,
	}
}

func TestStrangeSpawnPassiveSilenceCCResistAndShieldBattleState(t *testing.T) {
	now := time.Now().UnixMilli()
	beh := NewTankBehavior(dsTankID)
	ds, ok := beh.(*StrangeBehavior)
	if !ok {
		t.Fatalf("expected *StrangeBehavior for %d, got %T", dsTankID, beh)
	}
	ctx := newStrangeCtx()
	ds.OnSpawn(ctx)
	sp := ds.OnSpawnResult(ctx)
	if len(sp.Buffs) < 3 || sp.Buffs[0].TemplateID != dsPassive1 || sp.Buffs[1].TemplateID != dsPassive2 || sp.Buffs[2].TemplateID != dsPassive3 {
		t.Fatalf("expected OnSpawnResult to install 357101..357103, got %+v", sp.Buffs)
	}

	bs := NewBattleState(180000)
	bs.AddMember(101, 2950, 1, dsTankID, 500, 500)
	bs.AddMember(201, 4000, 2, 10000019, 580, 500)
	bs.IntroUntil = 0
	for _, bf := range sp.Buffs {
		bs.ApplyBuff(bf, 101, now)
	}

	// 1. 357103 rejects enemy Silence / BanActions (31, 35, 66) while NOT rejecting Strange's own E self-lock (357207)
	if app, _, _ := bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dsBuffSpSilence, InstID: dsBuffSpSilence, DurationMS: 2000}, 201, now); app {
		t.Fatal("expected 357103 to reject enemy BuffEffectBanActions (66)")
	}
	if app, _, _ := bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dsBuffESelfLock, InstID: dsBuffESelfLock, DurationMS: 500}, 101, now); !app {
		t.Fatal("expected Strange self E lock buff 357207 to apply")
	}

	// 2. 357103 increases non-silence harmful CC duration by +25% (1000ms -> 1250ms)
	appCC, durCC, _ := bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 367321, InstID: 367321, DurationMS: 1000}, 201, now)
	if !appCC || durCC != 1250 {
		t.Fatalf("expected 357103 to extend 1000ms stun to 1250ms, got app=%v dur=%d", appCC, durCC)
	}

	// 3. Shield 357111 refresh burst & live-pos expiry burst + BrokenShieldIDs burst + no burst on Killed
	ds.mu.Lock()
	sh1 := ds.grantShieldAtLocked(101, 500, 500, 254, now)
	if len(sh1.Shields) != 1 || sh1.Shields[0].TemplateID != dsBuffShield || sh1.Shields[0].MaxHPPct != 0.10 {
		ds.mu.Unlock()
		t.Fatalf("unexpected first shield: %+v", sh1)
	}
	// Refresh while active -> immediate 0.25x true burst!
	sh2 := ds.grantShieldAtLocked(101, 520, 500, 254, now+100)
	ds.mu.Unlock()
	if len(sh2.AreaHits) != 1 || sh2.AreaHits[0].School != "true" || sh2.AreaHits[0].DamageMult != 0.25 || sh2.AreaHits[0].StartX != 520 {
		t.Fatalf("expected refresh shield burst at (520,500) true 0.25x, got %+v", sh2.AreaHits)
	}
	// Verify real true-damage HP loss (~63 HP = 254*0.25) and 357132 slow stack 1 -> 2
	positions := map[uint32]*MemberPos{101: {X: 520, Y: 500}, 201: {X: 580, Y: 500}}
	hp201Pre := bs.States[201].HP
	bs.ApplyAreaHit(101, 1, sh2.AreaHits[0], positions, now+100)
	if loss := hp201Pre - bs.States[201].HP; loss < 60 || loss > 66 {
		t.Fatalf("expected true 0.25x shield burst (~63 HP) on 201, got loss=%d", loss)
	}
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffShSlow, InstID: dsBuffShSlow}, 101, now+100)

	// Enemy breaks shield early -> OnTakeDamage with BrokenShieldIDs triggers 0.25x burst & cancels expiry timer!
	brokenCtx := newStrangeCtx()
	brokenCtx.BrokenShieldIDs = []uint32{dsBuffShield}
	brokenCtx.PosX, brokenCtx.PosY = 550, 500
	brRes := ds.OnTakeDamage(brokenCtx, 201, 300, true)
	if len(brRes.AreaHits) != 1 || brRes.AreaHits[0].StartX != 550 || len(brRes.Buffs) != 2 {
		t.Fatalf("expected early shield break to trigger 357131 burst at (550,500) + remove 357111 + add 357133, got %+v", brRes)
	}
	if staleExp := sh2.Delayed[0].RunEx(&DelayedContext{PosX: 700, PosY: 500}); staleExp.HasEffects() {
		t.Fatalf("expected cancelled shield expiry timer to do nothing after break, got %+v", staleExp)
	}

	// Expiry when not broken uses LIVE PosX/Y!
	ds.mu.Lock()
	sh3 := ds.grantShieldAtLocked(101, 500, 500, 254, now+300)
	ds.mu.Unlock()
	expLive := sh3.Delayed[0].RunEx(&DelayedContext{PosX: 880, PosY: 500})
	if len(expLive.AreaHits) != 1 || expLive.AreaHits[0].StartX != 880 {
		t.Fatalf("expected expired shield burst at live (880,500), got %+v", expLive)
	}

	// Timer jitter race (Bug 4): refresh arrives at now+2005ms (after prev shieldUntilMS) BEFORE stale timer fires -> refresh MUST explode once & stale timer returns empty!
	ds.mu.Lock()
	shJitter := ds.grantShieldAtLocked(101, 500, 500, 254, now+400)
	shRefreshLate := ds.grantShieldAtLocked(101, 610, 500, 254, now+2405)
	ds.mu.Unlock()
	if len(shRefreshLate.AreaHits) != 1 || shRefreshLate.AreaHits[0].StartX != 610 || shRefreshLate.AreaHits[0].School != "true" {
		t.Fatalf("expected late refresh after shieldUntilMS to burst once at (610,500), got %+v", shRefreshLate.AreaHits)
	}
	if stale := shJitter.Delayed[0].RunEx(&DelayedContext{PosX: 700, PosY: 500}); stale.HasEffects() {
		t.Fatalf("expected superseded shield timer to be no-op after late refresh, got %+v", stale)
	}
	ds.mu.Lock()
	ds.shieldGen++
	ds.shieldUntilMS = 0
	ds.mu.Unlock()

	// Reveal aura 250ms ticks at live pos
	ds.mu.Lock()
	rev0 := ds.activateRevealLocked(101, 500, 500, now)
	revNext := ds.revealNextAtMS
	ds.mu.Unlock()
	if len(rev0.AreaHits) != 1 || rev0.AreaHits[0].Radius != 360 || !rev0.AreaHits[0].NoDamage {
		t.Fatalf("expected immediate 360px reveal pulse, got %+v", rev0)
	}
	ctxMove := newStrangeCtx()
	ctxMove.PosX, ctxMove.PosY = 777, 500
	revTick := ds.OnTick(ctxMove, revNext)
	if len(revTick.AreaHits) != 1 || revTick.AreaHits[0].StartX != 777 || revTick.AreaHits[0].ConditionalBuffs[0].TemplateID != dsBuffRevealed {
		t.Fatalf("expected 250ms OnTick reveal pulse around live (777,500), got %+v", revTick)
	}
}

func TestStrangeBasicsEmpowerAndRExileBattleState(t *testing.T) {
	now := time.Now().UnixMilli()
	ds := NewTankBehavior(dsTankID).(*StrangeBehavior)
	ctx := newStrangeCtx(
		ActorPosSnapshot{ID: 101, TankID: dsTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		ActorPosSnapshot{ID: 201, TankID: 10000019, Camp: 2, X: 800, Y: 500, Alive: true},
	)
	ds.OnSpawn(ctx)

	// Guards
	if res := ds.OnUseSkill(ctx, 0, 0, 500, 500); res.HasEffects() {
		t.Fatal("expected start==dest rejected on slot 0")
	}
	if res := ds.OnUseSkill(ctx, 10, 0, 500, 500); res.HasEffects() {
		t.Fatal("expected start==dest rejected on slot 10")
	}
	cdCtx := newStrangeCtx()
	cdCtx.SlotOnCD = true
	if res := ds.OnUseSkill(cdCtx, 0, 0, 900, 500); res.HasEffects() {
		t.Fatal("expected SlotOnCD rejected")
	}

	// Normal basic: speed 686, life 700, fixed 480, energy, CD set
	bNorm := ds.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(bNorm.Fires) != 1 || bNorm.Fires[0].Speed != 686 || bNorm.Fires[0].LifeMS != 700 ||
		bNorm.Fires[0].DestX != 980 || len(bNorm.Cooldowns) != 1 || bNorm.Cooldowns[0].SlotNo != 0 {
		t.Fatalf("unexpected normal basic: %+v", bNorm)
	}

	// R shot: speed 857, life 700, fixed 600, throughWalls, +reveal
	rRes := ds.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Speed != 857 || rRes.Fires[0].LifeMS != 700 ||
		rRes.Fires[0].DestX != 1100 || !rRes.Fires[0].ThroughWalls || rRes.Fires[0].DamageMult != 1.44 {
		t.Fatalf("unexpected R shot: %+v", rRes)
	}

	// R hit: grants 357111 + 357406 + 357402 exile + 357405 SceneItem + Delayed(1000) 357403/357404
	rHit := ds.OnBulletHit(ctx, dsSkillR, 201)
	if len(rHit.Shields) != 1 || len(rHit.Objects) != 1 || rHit.Objects[0].Template != dsObjRExile ||
		rHit.Objects[0].ObjectKind != 4 || len(rHit.SlotSwaps) != 1 || rHit.SlotSwaps[0].SkillID != dsBasicEmpowered {
		t.Fatalf("unexpected R OnBulletHit: %+v", rHit)
	}
	exEnd := rHit.Delayed[1].RunEx(&DelayedContext{IsTargetAlive: func(id uint32) bool { return id == 201 }})
	if len(exEnd.Buffs) != 2 || exEnd.Buffs[0].TemplateID != dsBuffRSlow || exEnd.Buffs[0].DurationMS != 2000 ||
		exEnd.Buffs[1].TemplateID != dsBuffRMark || exEnd.Buffs[1].DurationMS == 0 {
		t.Fatalf("unexpected exile end buffs: %+v", exEnd.Buffs)
	}

	// Bug 2: R hit on CCImmune enemy skips Exile 357402 & object, but IMMEDIATELY applies BOTH 357403 (-50% slow 2s) and 357404 mark (3s)
	ctxCCImm := newStrangeCtx(
		ActorPosSnapshot{ID: 101, TankID: dsTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		ActorPosSnapshot{ID: 202, TankID: 10000019, Camp: 2, X: 800, Y: 500, Alive: true, CCImmune: true},
	)
	rHitImm := ds.OnBulletHit(ctxCCImm, dsSkillR, 202)
	var gotImmSlow, gotImmMark, gotImmExile bool
	for _, bf := range rHitImm.Buffs {
		if bf.TargetID == 202 && bf.TemplateID == dsBuffRSlow && bf.DurationMS == 2000 {
			gotImmSlow = true
		}
		if bf.TargetID == 202 && bf.TemplateID == dsBuffRMark && bf.DurationMS == 3000 {
			gotImmMark = true
		}
		if bf.TargetID == 202 && bf.TemplateID == dsBuffRExile {
			gotImmExile = true
		}
	}
	if len(rHitImm.Objects) != 0 || !gotImmSlow || !gotImmMark || gotImmExile {
		t.Fatalf("expected CCImmune R hit to apply 357403 slow + 357404 mark without 357402/object, got %+v", rHitImm.Buffs)
	}

	// Bug 3: R hit against enemy with +25% CC duration (357103) syncs 357405 object & runExileEnd delay to 1250ms
	bsCC := NewBattleState(180000)
	bsCC.AddMember(101, 2950, 1, dsTankID, 500, 500)
	bsCC.AddMember(201, 5000, 2, dsTankID, 800, 500)
	bsCC.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsPassive3, InstID: dsPassive3}, 201, now)
	ctxCCSync := newStrangeCtx(
		ActorPosSnapshot{ID: 101, TankID: dsTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		ActorPosSnapshot{ID: 201, TankID: dsTankID, Camp: 2, X: 800, Y: 500, Alive: true},
	)
	ctxCCSync.PreviewBuffDuration = func(tid, bid, baseMS uint32) uint32 {
		return bsCC.PreviewBuffDuration(tid, 101, bid, baseMS, now)
	}
	rHitCCSync := ds.OnBulletHit(ctxCCSync, dsSkillR, 201)
	if len(rHitCCSync.Objects) != 1 || rHitCCSync.Objects[0].LifeMS != 1250 || rHitCCSync.Delayed[1].DelayMS != 1250 {
		t.Fatalf("expected 357405 LifeMS & exile-end DelayMS = 1250ms against 357103 enemy, got obj=%d delay=%d",
			rHitCCSync.Objects[0].LifeMS, rHitCCSync.Delayed[1].DelayMS)
	}
	var exileBuf BuffEvent
	for _, bf := range rHitCCSync.Buffs {
		if bf.TemplateID == dsBuffRExile {
			exileBuf = bf
			break
		}
	}
	if exileBuf.TemplateID != dsBuffRExile {
		t.Fatalf("expected 357402 buff in rHitCCSync, got %+v", rHitCCSync.Buffs)
	}
	appEx, durEx, _ := bsCC.ApplyBuff(exileBuf, 101, now)
	if !appEx || durEx != 1250 {
		t.Fatalf("expected 357402 exile to last 1250ms in BattleState, got app=%v dur=%d", appEx, durEx)
	}
	if appSlowEarly, _, _ := bsCC.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffRSlow, InstID: dsBuffRSlow, DurationMS: 2000}, 101, now+1000); appSlowEarly {
		t.Fatal("expected 357403 slow at 1000ms to be blocked while 1250ms Exile is still active")
	}
	exSyncEnd := rHitCCSync.Delayed[1].RunEx(&DelayedContext{IsTargetAlive: func(id uint32) bool { return id == 201 }})
	for _, bf := range exSyncEnd.Buffs {
		if appAfter, _, _ := bsCC.ApplyBuff(bf, 101, now+1250); !appAfter {
			t.Fatalf("expected exile-end buff %d at 1250ms to succeed once 1250ms Exile expires", bf.TemplateID)
		}
	}

	// Bug 6a: R 357401 hitting living DamageImmune enemy still emits BulletHits so OnBulletHit triggers
	bsImm := NewBattleState(180000)
	bsImm.AddMember(101, 2950, 1, dsTankID, 500, 500)
	bsImm.AddMember(201, 5000, 2, 10000019, 700, 500)
	bsImm.IntroUntil = 0
	bsImm.States[201].DamageImmuneUntil = now + 2000
	bsImm.AddBullet(&BulletFlight{
		ID: 99, OwnerID: 101, Camp: 1, Template: dsSkillR, StartX: 500, StartY: 500, DestX: 1100, DestY: 500,
		Speed: 857, StartTime: now - 250, LifeMS: 700, Power: 254, School: "energy", DamageMult: 1.44, ThroughWalls: true,
	})
	tkDmgImm := bsImm.TickAt(now, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 700, Y: 500}})
	if bsImm.States[201].HP != 5000 || len(tkDmgImm.BulletHits) != 1 || tkDmgImm.BulletHits[0].TargetID != 201 || !tkDmgImm.BulletHits[0].ShieldBlocked {
		t.Fatalf("expected R 357401 on DamageImmune 201 to deal 0 HP dmg yet still emit BulletHit, got HP=%d hits=%+v",
			bsImm.States[201].HP, tkDmgImm.BulletHits)
	}

	// Verify 357402 Exile immunity + 357411 single 2.0x energy hit & 1.5x heal in BattleState
	bs := NewBattleState(180000)
	bs.AddMember(101, 2950, 1, dsTankID, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffRExile, InstID: dsBuffRExile, DurationMS: 1000}, 101, now)
	if !bs.IsCCImmune(201, now) || !IsSchoolImmuneLocked(bs.States[201], "energy", now) || bs.canMoveLocked(201, now) || bs.CanCastSlot(201, 0, now) {
		t.Fatal("expected 357402 Exile to freeze move/cast and grant full CC & energy immunity")
	}
	// Bullet skips exiled 201
	bs.AddBullet(&BulletFlight{
		ID: 1, OwnerID: 101, Camp: 1, Template: dsBasicNormal, StartX: 500, StartY: 500, DestX: 900, DestY: 500,
		Speed: 686, StartTime: now - 350, LifeMS: 700, Power: 254, School: "energy", DamageMult: 1.0, Basic: true,
	})
	positions := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 700, Y: 500}}
	bs.TickAt(now, positions)
	if bs.States[201].HP != 5000 {
		t.Fatalf("expected bullet to pass through exiled 201 without damage, got HP=%d", bs.States[201].HP)
	}

	// Remove exile & clear passed-through normal bullet 1, apply 357404 mark, shoot 357411 -> ONE single 2.0x hit + consumes 357404!
	delete(bs.Bullets, 1)
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 201, InstID: dsBuffRExile}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffRMark, InstID: dsBuffRMark, DurationMS: 2000}, 101, now+10)
	bEmp := ds.OnUseSkill(ctx, 0, 0, 700, 500)
	if len(bEmp.Fires) != 1 || bEmp.Fires[0].Template != dsBasicEmpowered || !bEmp.Fires[0].ConsumeMarkOnHit || bEmp.Fires[0].MarkBonusMult != 2.0 {
		t.Fatalf("unexpected empowered 357411 fire: %+v", bEmp)
	}
	bs.AddBullet(&BulletFlight{
		ID: 2, OwnerID: 101, Camp: 1, Template: dsBasicEmpowered, StartX: 500, StartY: 500, DestX: 980, DestY: 500,
		Speed: 686, StartTime: now - 350, LifeMS: 700, Power: 254, School: "energy", DamageMult: 1.0, Basic: true,
		MarkBuff: dsBuffRMark, MarkRequireCaster: true, MarkBonusMult: 2.0, ConsumeMarkOnHit: true,
	})
	tk := bs.TickAt(now+20, positions)
	loss2x := 5000 - bs.States[201].HP
	if len(tk.TakeDamages) != 1 || loss2x <= 250 {
		t.Fatalf("expected single 2.0x energy basic hit (~290+ after armor) on marked 201, got TakeDamages=%d loss=%d", len(tk.TakeDamages), loss2x)
	}
	if bs.HasBuffFromCaster(201, dsBuffRMark, 101, now+20) || len(tk.BulletHits) != 1 || !tk.BulletHits[0].TargetHasPassiveMark {
		t.Fatal("expected 357404 mark consumed on hit and TargetHasPassiveMark set")
	}
	ctxHit := newStrangeCtx()
	ctxHit.TargetHasPassiveMark = true
	bEmpHit := ds.OnBulletHit(ctxHit, dsBasicEmpowered, 201)
	if bEmpHit.HealSelfFlat != 381 { // round(254 * 1.5)
		t.Fatalf("expected 1.5x EnergyAtk heal (381), got %+v", bEmpHit)
	}
}

func TestStrangeEShadowWindupLivePulsesAndE2Return(t *testing.T) {
	now := time.Now().UnixMilli()
	ds := NewTankBehavior(dsTankID).(*StrangeBehavior)
	ctx := newStrangeCtx()
	ctx.DashWalls = []WallRect{{Left: 620, Top: 450, Right: 680, Bottom: 550}}
	ds.OnSpawn(ctx)

	// 1. E1 windup locks movement for 50ms -> CC cancels E1 with SkillStopEvent
	e1 := ds.OnUseSkill(ctx, 1, 0, 1000, 500)
	if !ds.IsMoveLocked(now) || len(e1.Delayed) != 1 {
		t.Fatalf("expected 50ms E1 windup MoveLocked, got locked=%v delayed=%d", ds.IsMoveLocked(now), len(e1.Delayed))
	}
	ccCancel := e1.Delayed[0].RunEx(&DelayedContext{Controlled: true})
	if ds.IsMoveLocked(now) || len(ccCancel.SkillStops) != 1 || ccCancel.SkillStops[0].SkillID != dsSkillE {
		t.Fatalf("expected CC during E1 windup to cancel with SkillStop 357201, got %+v", ccCancel)
	}

	// 2. Clean E1 executes -> spawns Shadow NPC (ObjectKind 5, RegisterNPC, effective armor), pulses use LIVE PosX/Y, E2 keeps E1 remaining CD
	ctx.PhysArmor = 210
	ctx.EnergyArmor = 240
	e1Ok := ds.OnUseSkill(ctx, 1, 0, 1000, 500)
	eExec := e1Ok.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, DashWalls: ctx.DashWalls, Bounds: ctx.Bounds,
	})
	if ds.IsMoveLocked(now) || len(eExec.Objects) != 1 || eExec.Objects[0].ObjectKind != 5 || !eExec.Objects[0].RegisterNPC ||
		eExec.Objects[0].SpawnArmor != 210 || eExec.Objects[0].SpawnEnergyArmor != 240 ||
		eExec.SlotSwaps[0].SkillID != dsSkillE2 || !eExec.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("unexpected E1 execute: %+v", eExec)
	}
	if !eExec.Objects[0].ShouldSpawn() {
		t.Fatal("expected E1 ShouldSpawn() == true while Strange alive with active shadow")
	}
	eExec.Objects[0].OnSpawned(555)
	// Simulate pulse 1 at moved position (1250, 700)
	p1 := eExec.Delayed[0].RunEx(&DelayedContext{PosX: 1250, PosY: 700})
	if len(p1.AreaHits) != 1 || p1.AreaHits[0].StartX != 1250 || p1.AreaHits[0].StartY != 700 || !p1.AreaHits[0].MarkRequireCaster {
		t.Fatalf("expected E pulse to use live pos (1250,700) and MarkRequireCaster, got %+v", p1.AreaHits)
	}

	// E2 cannot recast before +1000ms
	if earlyE2 := ds.OnUseSkill(ctx, 1, 0, 500, 500); earlyE2.HasEffects() {
		t.Fatal("expected E2 blocked before 1000ms after E1 cast")
	}

	// Move shadow begin back >1s -> E2 returns to Shadow's live pushed position (420, 560) & keeps remaining E1 CD!
	ds.mu.Lock()
	ds.shadowBeginMS -= 1500
	ds.mu.Unlock()
	e2 := ds.OnUseSkill(ctx, 1, 0, 500, 500)
	if !e2.BypassCooldown || !ds.IsMoveLocked(now) {
		t.Fatalf("expected E2 to bypass E1 CD and enter 50ms windup, got %+v", e2)
	}
	e2Exec := e2.Delayed[0].RunEx(&DelayedContext{
		PosX: 1000, PosY: 500, Bounds: ctx.Bounds,
		NPCs: []ActorPosSnapshot{{ID: 555, X: 420, Y: 560, Alive: true}},
	})
	if len(e2Exec.Moves) != 1 || e2Exec.Moves[0].DestX != 420 || e2Exec.Moves[0].DestY != 560 ||
		len(e2Exec.Objects) != 1 || !e2Exec.Objects[0].Remove || e2Exec.Objects[0].ObjectID != 555 ||
		e2Exec.SlotSwaps[0].SkillID != dsSkillE || e2Exec.SlotSwaps[0].CooldownMS < 5000 ||
		!e2Exec.SlotSwaps[0].PreserveCooldown || !e2Exec.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("unexpected E2 execute: %+v", e2Exec)
	}

	// 3. Premature Shadow death removes E2 readiness on OnTick
	ctxTick := newStrangeCtx()
	ds.mu.Lock()
	ds.shadowActive = true
	ds.shadowObjID = 556
	ds.mu.Unlock()
	ctxTick.NPCs = []ActorPosSnapshot{{ID: 556, Alive: false}}
	tickDead := ds.OnTick(ctxTick, now)
	if len(tickDead.Buffs) != 1 || !tickDead.Buffs[0].Remove || tickDead.Buffs[0].InstID != dsBuffE2Ready ||
		len(tickDead.SlotSwaps) != 1 || tickDead.SlotSwaps[0].SkillID != dsSkillE {
		t.Fatalf("expected dead shadow on OnTick to cancel E2 ready and restore slot 1, got %+v", tickDead)
	}

	// 4. A.5: ShouldSpawn, Death SlotSwap restore & orphanShadowIDs cleanup if Strange dies mid-dispatch
	e1Race := ds.OnUseSkill(ctx, 1, 0, 1000, 500)
	eExecRace := e1Race.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, DashWalls: ctx.DashWalls, Bounds: ctx.Bounds})
	if !eExecRace.Objects[0].ShouldSpawn() {
		t.Fatal("expected fresh E1 ShouldSpawn() == true before death")
	}
	deadSwap := ds.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true}, 201, 5000, true)
	if len(deadSwap.SlotSwaps) != 1 || deadSwap.SlotSwaps[0].SkillID != dsSkillE || !deadSwap.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected OnTakeDamage(Killed) during shadowActive to swap slot 1 back to 357201, got %+v", deadSwap.SlotSwaps)
	}
	if eExecRace.Objects[0].ShouldSpawn() {
		t.Fatal("expected E1 ShouldSpawn() == false once Strange is dead")
	}
	eExecRace.Objects[0].OnSpawned(888)
	orphanClean := ds.OnTick(newStrangeCtx(), now+50)
	if len(orphanClean.Objects) != 1 || !orphanClean.Objects[0].Remove || orphanClean.Objects[0].ObjectID != 888 {
		t.Fatalf("expected OnTick to clean orphanShadowID 888 after dead OnSpawned, got %+v", orphanClean.Objects)
	}
}

func TestStrangeSpaceFieldOverDeathExileBlockAndBot(t *testing.T) {
	now := time.Now().UnixMilli()
	ds := NewTankBehavior(dsTankID).(*StrangeBehavior)
	ctx := newStrangeCtx()
	ds.OnSpawn(ctx)

	sp := ds.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Delayed) != 1 || !sp.Delayed[0].RunEvenDead {
		t.Fatalf("expected Space delayed open with RunEvenDead=true, got %+v", sp)
	}

	// Simulate Strange Exiled when entering -> entry burst suppressed while 357312 aura ticks
	openExiled := sp.Delayed[0].RunEx(&DelayedContext{
		PosX: 900, PosY: 500, SelfExiled: true,
		Actors: []ActorPosSnapshot{{ID: 101, X: 900, Y: 500, Alive: true, Untargetable: true}},
	})
	// Field still opens with 2.03x + 357312 tick, WITHOUT 1.67x entry burst!
	if len(openExiled.AreaHits) != 2 || len(openExiled.Objects) != 1 || openExiled.Objects[0].Template != dsObjSpField {
		t.Fatalf("expected open + 357312 tick only when exiled, got %+v", openExiled.AreaHits)
	}
	// Next 100ms tick without Exile -> Strange enters & triggers 1.67x entry burst + 357322 silence!
	tickEnter := openExiled.Delayed[0].RunEx(&DelayedContext{
		PosX: 920, PosY: 500, SelfExiled: false,
		Actors: []ActorPosSnapshot{{ID: 101, X: 920, Y: 500, Alive: true}},
	})
	if len(tickEnter.AreaHits) != 2 || tickEnter.AreaHits[1].DamageMult != 1.67 || tickEnter.AreaHits[1].StartX != 920 {
		t.Fatalf("expected 1.67x entry burst at (920,500) once exile clears, got %+v", tickEnter.AreaHits)
	}

	// Bug 6b: Exit field >144px then step back inside within 4s -> re-triggers 1.67x entry burst + silence!
	tickExit := tickEnter.Delayed[0].RunEx(&DelayedContext{
		PosX: 1200, PosY: 500, SelfExiled: false,
		Actors: []ActorPosSnapshot{{ID: 101, X: 1200, Y: 500, Alive: true}},
	})
	if len(tickExit.AreaHits) != 1 {
		t.Fatalf("expected no entry burst when outside field, got %+v", tickExit.AreaHits)
	}
	tickReenter := tickExit.Delayed[0].RunEx(&DelayedContext{
		PosX: 950, PosY: 500, SelfExiled: false,
		Actors: []ActorPosSnapshot{{ID: 101, X: 950, Y: 500, Alive: true}},
	})
	if len(tickReenter.AreaHits) != 2 || tickReenter.AreaHits[1].DamageMult != 1.67 || tickReenter.AreaHits[1].StartX != 950 {
		t.Fatalf("expected 1.67x burst again on re-entry into Space field, got %+v", tickReenter.AreaHits)
	}

	// Gate C B.2: Verify Space (357301/357305) & E orbital pulse (357221) + 357312 amp in REAL BattleState!
	bsSp := NewBattleState(180000)
	bsSp.AddMember(101, 2950, 1, dsTankID, 950, 500)
	bsSp.AddMember(201, 5000, 2, 10000019, 910, 500)
	bsSp.IntroUntil = 0
	posSp := map[uint32]*MemberPos{101: {X: 950, Y: 500}, 201: {X: 910, Y: 500}}
	// Apply 2.03x open burst
	hp201Pre203 := bsSp.States[201].HP
	bsSp.ApplyAreaHit(101, 1, openExiled.AreaHits[0], posSp, now)
	loss203 := hp201Pre203 - bsSp.States[201].HP
	if loss203 < 300 {
		t.Fatalf("expected Space 2.03x energy open burst real HP loss (>300), got %d", loss203)
	}
	// Apply 357304 slow (-50% move speed) & 357312 E-amp mark -> verify CalcMoveSpeedLocked drops 160 -> 80
	bsSp.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffSpSlow, InstID: dsBuffSpSlow}, 101, now)
	bsSp.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffEPulseAmp, InstID: dsBuffEPulseAmp}, 101, now)
	if spd := CalcMoveSpeedLocked(bsSp.States[201], 160, now+10); spd != 80 {
		t.Fatalf("expected Space 357304 -50%% slow to halve MoveSpeed 160->80, got %d", spd)
	}
	// Apply 1.67x re-entry burst + 357322 silence -> bans skills (slot 1/2/10) WITHOUT banning basic attack (slot 0, EffectValB=30)
	hp201Pre167 := bsSp.States[201].HP
	bsSp.ApplyAreaHit(101, 1, tickReenter.AreaHits[1], posSp, now+20)
	if loss167 := hp201Pre167 - bsSp.States[201].HP; loss167 < 240 {
		t.Fatalf("expected Space 1.67x re-entry energy burst real HP loss (>240), got %d", loss167)
	}
	bsSp.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dsBuffSpSilence, InstID: dsBuffSpSilence}, 101, now+20)
	if bsSp.CanCastSlot(201, 1, now+30) || !bsSp.CanCastSlot(201, 0, now+30) {
		t.Fatalf("expected 357322 (BanSkills, ValB=30) to silence slot 1 while allowing basic slot 0, got slot1=%v slot0=%v",
			bsSp.CanCastSlot(201, 1, now+30), bsSp.CanCastSlot(201, 0, now+30))
	}
	// Verify E orbital pulse 357221 deals 2.0x damage when 201 has caster's 357312 vs without 357312!
	pulseArea := AreaHitEvent{
		Shape: "circle", Template: dsSkillEPulse, StartX: 950, StartY: 500, DestX: 950, DestY: 500,
		Radius: dsERadius, ExactCenter: true, School: "energy", DamageMult: 0.5,
		MarkBuff: dsBuffEPulseAmp, MarkRequireCaster: true, MarkBonusMult: 2.0,
	}
	hpWithAmpPre := bsSp.States[201].HP
	bsSp.ApplyAreaHit(101, 1, pulseArea, posSp, now+40)
	lossWithAmp := hpWithAmpPre - bsSp.States[201].HP
	bsSp.ApplyBuff(BuffEvent{Remove: true, TargetID: 201, InstID: dsBuffEPulseAmp}, 101, now+50)
	hpNoAmpPre := bsSp.States[201].HP
	bsSp.ApplyAreaHit(101, 1, pulseArea, posSp, now+60)
	lossNoAmp := hpNoAmpPre - bsSp.States[201].HP
	if lossNoAmp <= 0 || lossWithAmp < lossNoAmp*2-2 {
		t.Fatalf("expected 357312 to double E pulse damage (0.5x->1.0x), got withAmp=%d noAmp=%d", lossWithAmp, lossNoAmp)
	}

	// Verify Bot AI: desired range 125 when 357205 active, 320 when inactive, Bug 1 E2 recast bypasses E1 8s CD without 600px clamp + safe_endpoint!
	bs := NewBattleState(180000)
	bs.AddMember(101, 2950, 1, dsTankID, 1200, 500)
	bs.AddMember(201, 4000, 2, 10000019, 1320, 500)
	if r := BotDesiredRange(bs, bs.States[101], GetTankConfig(dsTankID), now); r != 320 {
		t.Fatalf("expected Strange default desired range 320, got %v", r)
	}
	// Spawn Shadow NPC at (300, 500) — 900px away (>600px!) — must return directly to (300,500) without 600px clamp!
	bs.AddSummonedNPC(777, dsSkillE, 300, 500, 2950, 2950, 152, 179, 1, 101, "shadow")
	bs.SetSlotCooldownExact(101, 1, 6000, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dsBuffE2Ready, InstID: dsBuffE2Ready, DurationMS: 3500}, 101, now)
	if r := BotDesiredRange(bs, bs.States[101], GetTankConfig(dsTankID), now); r != 125 {
		t.Fatalf("expected Strange shadow desired range 125, got %v", r)
	}
	positions := map[uint32]*MemberPos{101: {X: 1200, Y: 500}, 201: {X: 1320, Y: 500}}
	kc := &botKitCtx{
		bs: bs, positions: positions, botID: 101, bot: bs.States[101], cfg: GetTankConfig(dsTankID),
		bpos: positions[101], targetID: 201, targetX: 1320, targetY: 500, hpRatio: 0.30, nowMS: now,
	}
	actSup, okSup := chooseBotSupportAction(kc)
	if !okSup || actSup.SlotNo != 1 || actSup.TargetID != 777 || actSup.DestX != 300 || actSup.DestY != 500 {
		t.Fatalf("expected support E2 return directly to shadow (300,500) >600px bypassing E1 CD, got ok=%v act=%+v", okSup, actSup)
	}
	kc.hpRatio = 0.70
	kc.retreat = true
	kc.dist = 120
	actComb, okComb := chooseBotCombatAction(kc)
	if !okComb || actComb.SlotNo != 1 || actComb.TargetID != 777 || actComb.DestX != 300 || actComb.DestY != 500 {
		t.Fatalf("expected combat retreat E2 return directly to shadow (300,500), got ok=%v act=%+v", okComb, actComb)
	}
	// safe_endpoint guard: if 2 enemies camp on Shadow (300,500) with 0 allies, bot MUST NOT E2 return into 2 enemies!
	bs.AddMember(202, 4000, 2, 10000019, 320, 500)
	bs.AddMember(203, 4000, 2, 10000019, 340, 500)
	positions[202] = &MemberPos{X: 320, Y: 500}
	positions[203] = &MemberPos{X: 340, Y: 500}
	if actUnsafe, okUnsafe := chooseBotSupportAction(kc); okUnsafe {
		t.Fatalf("expected E2 blocked when >=2 enemies camp near Shadow endpoint (safe_endpoint), got %+v", actUnsafe)
	}
	delete(positions, 202)
	delete(positions, 203)
	delete(bs.States, 202)
	delete(bs.States, 203)
	// Before 1s shadow lock expires (remaining 4500ms > 4050ms), bot must NOT E2
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dsBuffE2Ready, InstID: dsBuffE2Ready, DurationMS: 4500}, 101, now)
	if actEarly, okEarly := chooseBotSupportAction(kc); okEarly {
		t.Fatalf("expected E2 blocked during initial 1s shadow lock, got %+v", actEarly)
	}
}
