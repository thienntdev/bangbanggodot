package game

import (
	"testing"
	"time"
)

func TestSasukeRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(ssTankID)
	ss, ok := beh.(*SasukeBehavior)
	if !ok {
		t.Fatalf("expected *SasukeBehavior for %d, got %T", ssTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  ssTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(ssTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: ssTankID, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 202, TankID: 10000001, Camp: 2, X: 700, Y: 500, Alive: true},
			{ID: 203, TankID: 10000001, Camp: 2, X: 810, Y: 500, Alive: true},
			{ID: 204, TankID: 10000001, Camp: 2, X: 960, Y: 500, Alive: true},
		},
	}
	ss.OnSpawn(ctx)

	// 0. OnSpawnResult grants passive 368101
	spRes := ss.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != ssPassiveBuff {
		t.Fatalf("expected passive buff 368101 on spawn, got %+v", spRes.Buffs)
	}

	// 1. OnTick +2 MP/s
	if tick := ss.OnTick(ctx, ss.lastEnergyMS+1000); tick.MPGain != 2 {
		t.Fatalf("expected +2 MP on tick, got %+v", tick)
	}

	// 1b. Basic speed 583 normal, Slot 0 ExactCooldown=true (950ms fallback), start==dest & SlotOnCD guard
	if badBasic := ss.OnUseSkill(ctx, 0, 0, 500, 500); len(badBasic.Fires) != 0 {
		t.Fatalf("expected start==dest basic shot rejected, got %+v", badBasic)
	}
	nb := ss.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(nb.Fires) != 1 || nb.Fires[0].Template != ssBasicNormal || nb.Fires[0].Speed != 583 ||
		len(nb.Cooldowns) != 1 || nb.Cooldowns[0].SlotNo != 0 || nb.Cooldowns[0].CooldownMS != 950 || !nb.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected 368100 speed 583 + ExactCooldown 950ms, got fires=%+v cd=%+v", nb.Fires, nb.Cooldowns)
	}
	cdCtx := *ctx
	cdCtx.SlotOnCD = true
	if blocked := ss.OnUseSkill(&cdCtx, 0, 0, 800, 500); blocked.HasEffects() {
		t.Fatalf("expected Slot 0 with SlotOnCD=true rejected, got %+v", blocked)
	}

	// 2. E (368201): Ready=1 windup 100ms (IsMoveLocked) -> Ready=0 MoveType=3 Speed=960 (0 premature AreaHits at t+100ms!) -> 20ms runDashStep sweeps rect
	if badE := ss.OnUseSkill(ctx, 1, 0, 500, 500); len(badE.Skills) != 0 {
		t.Fatalf("expected start==dest E dash rejected")
	}
	eRes := ss.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Skills) != 1 || eRes.Skills[0].Ready != 1 || !ss.IsMoveLocked(time.Now().UnixMilli()+50) {
		t.Fatalf("expected E Ready=1 start with IsMoveLocked=true, got %+v", eRes.Skills)
	}
	// Busy guard blocks slot 0 while E winding up
	if busy := ss.OnUseSkill(ctx, 0, 0, 800, 500); len(busy.Fires) != 0 {
		t.Fatalf("expected basic attack blocked during E windup")
	}
	eExec := eRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Bounds: ctx.Bounds})
	if len(eExec.Moves) != 1 || eExec.Moves[0].MoveType != 3 || eExec.Moves[0].Speed != 960 || len(eExec.AreaHits) != 0 || len(eExec.Delayed) != 1 {
		t.Fatalf("expected E start-of-dash MoveType=3 Speed=960, 0 premature AreaHits, and 20ms runDashStep Delayed, got %+v", eExec)
	}
	eStep := eExec.Delayed[0].RunEx(&DelayedContext{PosX: 520, PosY: 500, Bounds: ctx.Bounds})
	if len(eStep.AreaHits) != 1 || eStep.AreaHits[0].DamageMult != 2.06 || eStep.AreaHits[0].ExactCenter || eStep.AreaHits[0].HitSet == nil {
		t.Fatalf("expected E 20ms step AreaHit with ExactCenter=false 2.06x & shared HitSet, got %+v", eStep)
	}
	eCb := eStep.AreaHits[0].OnAreaHit(1)
	if eCb.MPGain != 20 || eCb.HealSelfFlat != 288 {
		t.Fatalf("expected +20 MP & +288 HP (1.0*EnergyAtk), got %+v", eCb)
	}
	if eMiss := eStep.AreaHits[0].OnAreaHit(0); eMiss.HasEffects() {
		t.Fatalf("expected 0 hit E to grant no reward, got %+v", eMiss)
	}
	// CC interrupt mid-dash cancels remaining 20ms steps and emits MoveType=5 stop at live position
	if len(eStep.Delayed) > 0 {
		ccMid := eStep.Delayed[0].RunEx(&DelayedContext{PosX: 600, PosY: 500, Bounds: ctx.Bounds, Controlled: true})
		if len(ccMid.Moves) != 1 || ccMid.Moves[0].MoveType != 5 || len(ccMid.AreaHits) != 0 || len(ccMid.Delayed) != 0 {
			t.Fatalf("expected CC mid-dash to emit MoveType=5 stop and halt remaining steps, got %+v", ccMid)
		}
	}
	ss.mu.Lock()
	ss.dashUntilMS = 0
	ss.dash = nil
	ss.mu.Unlock()

	// 3. Space 1 (368301) -> 192px ExactCenter 2.46x + KeepServerCooldown swaps; Space 2 -> PreserveCooldown 3.87x
	sp1 := ss.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp1.SlotSwaps) != 2 || !sp1.SlotSwaps[0].KeepServerCooldown || !sp1.SlotSwaps[1].KeepServerCooldown ||
		sp1.AreaHits[0].DamageMult != 2.46 || !sp1.AreaHits[0].ExactCenter {
		t.Fatalf("unexpected Space 1: %+v", sp1)
	}
	// Out-of-range Space 2 (>600px) rejected
	if badSp2 := ss.OnUseSkill(ctx, 2, 0, 1200, 500); len(badSp2.Skills) != 0 {
		t.Fatalf("expected Space 2 >600px rejected, got %+v", badSp2)
	}
	sp2 := ss.OnUseSkill(ctx, 2, 0, 800, 500)
	if !sp2.BypassCooldown || !sp2.BypassMPCost || sp2.Skills[0].Ready != 1 || !sp2.SlotSwaps[0].PreserveCooldown ||
		len(sp2.Delayed) != 3 {
		t.Fatalf("unexpected Space 2: %+v", sp2)
	}
	// Prior to 50ms launch, arrow has not launched yet
	if sp2.Delayed[2].Run().HasEffects() {
		t.Fatalf("expected Indra's Arrow explosion NOT to fire before 50ms launch")
	}
	sp2Objs := sp2.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Bounds: ctx.Bounds})
	if len(sp2Objs.Objects) != 2 || sp2Objs.Objects[0].DestroyOnExpire || sp2Objs.Objects[0].ObjectKind != 4 {
		t.Fatalf("expected Space 2 SceneItem ObjectKind=4 DestroyOnExpire=false, got %+v", sp2Objs.Objects)
	}
	// Launching E right after Space 2 launch MUST NOT cancel launched Indra's Arrow (550ms art / 850ms 3.87x hit)
	eAfterArrow := ss.OnUseSkill(ctx, 1, 0, 900, 500)
	sp2Hit := sp2.Delayed[2].Run()
	if len(eAfterArrow.Skills) != 1 || len(sp2.Delayed[1].Run().Objects) != 2 || len(sp2Hit.AreaHits) != 1 || sp2Hit.AreaHits[0].DamageMult != 3.87 {
		t.Fatalf("expected casting E after Indra's Arrow launch NOT to cancel 3.87x arrow art/explosion, got %+v", sp2Hit)
	}
	ss.mu.Lock()
	ss.readyUntilMS = 0
	ss.readySkill = 0
	ss.dash = nil
	ss.dashUntilMS = 0
	ss.mu.Unlock()

	// 4. Form basic (368310, 680 px/s) ignites Amaterasu + Periodic=true & 144px live spread via OnTick
	fb := ss.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(fb.Fires) != 1 || fb.Fires[0].Template != ssBasicForm || fb.Fires[0].Speed != 680 {
		t.Fatalf("expected form basic 368310 speed 680, got %+v", fb.Fires)
	}
	ign := ss.OnBulletHit(ctx, ssBasicForm, 202)
	if len(ign.AreaHits) != 1 || ign.AreaHits[0].DamageMult != 0.75 || !ign.AreaHits[0].Periodic || len(ign.Delayed) != 3 {
		t.Fatalf("unexpected Amaterasu ignite: %+v", ign)
	}
	dot2 := ign.Delayed[0].Run()
	if len(dot2.AreaHits) != 1 || dot2.AreaHits[0].RequireTargetBuff != ssBuffDotForm {
		t.Fatalf("expected delayed DoT to check RequireTargetBuff=%d, got %+v", ssBuffDotForm, dot2.AreaHits)
	}
	// OnTick >= 250ms spreads from 202(700,500) to 203(810,500) (110px <= 144px), skips 204(960,500) (260px > 144px)
	spTick := ss.OnTick(ctx, time.Now().UnixMilli()+300)
	if len(spTick.AreaHits) != 1 || spTick.AreaHits[0].TargetID != 203 {
		t.Fatalf("expected Amaterasu spread to target 203 only, got %+v", spTick.AreaHits)
	}

	// 5. R1 (368401) -> basic damage triggers substitution + clone + KeepServerCooldown -> R2 blinks 72px behind enemy
	ss.OnUseSkill(ctx, 10, 0, 500, 500)
	sub := ss.OnTakeDamage(ctx, 202, 100, false)
	if len(sub.CooldownPcts) != 1 || sub.CooldownPcts[0].Factor != 0.25 ||
		len(sub.SlotSwaps) != 1 || sub.SlotSwaps[0].SkillID != ssSkillR2 || !sub.SlotSwaps[0].KeepServerCooldown ||
		len(sub.Objects) != 1 || sub.Objects[0].Template != ssObjRClone || sub.Objects[0].ObjectKind != 5 {
		t.Fatalf("unexpected R substitution: %+v", sub)
	}
	// R2 with wrong targetID is rejected
	if badR2 := ss.OnUseSkill(ctx, 10, 203, 700, 500); len(badR2.Skills) != 0 {
		t.Fatalf("expected R2 with unmarked target 203 rejected")
	}
	// Enemy 202 is at (700,500), attacker vector was (500-800, 500-500)=(-300,0) -> blink behind 202 at (772, 500), ignoring cursor (200,200)!
	r2 := ss.OnUseSkill(ctx, 10, 202, 200, 200)
	if !r2.BypassCooldown || !r2.BypassMPCost || r2.Skills[0].Ready != 1 || !r2.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected R2 cast: %+v", r2)
	}
	// Casting R2 broke stealth 368403 early -> immediately grants 368414 ward
	hasWard := false
	for _, bf := range r2.Buffs {
		if bf.TemplateID == ssBuffR2Ward {
			hasWard = true
		}
	}
	if !hasWard {
		t.Fatalf("expected breaking R stealth early to grant 368414 ward immediately, got %+v", r2.Buffs)
	}
	r2Exec := r2.Delayed[0].Run()
	if r2Exec.MPGain != 30 || len(r2Exec.Moves) != 1 || r2Exec.Moves[0].DestX != 772 || r2Exec.Moves[0].DestY != 500 {
		t.Fatalf("expected R2 blink behind 202 to (772,500) & +30 MP, got %+v", r2Exec)
	}

	// 6. CC interrupt on E windup emits SkillStop (1583) and cancels Delayed
	ss.mu.Lock()
	ss.dashUntilMS = 0
	ss.readyUntilMS = 0
	ss.mu.Unlock()
	eWindup := ss.OnUseSkill(ctx, 1, 0, 900, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	intTick := ss.OnTick(&ccCtx, time.Now().UnixMilli()+20)
	if len(intTick.SkillStops) != 1 || intTick.SkillStops[0].SkillID != ssSkillE {
		t.Fatalf("expected CC interrupt SkillStop 368201, got %+v", intTick.SkillStops)
	}
	if canceled := eWindup.Delayed[0].Run(); canceled.HasEffects() {
		t.Fatalf("expected canceled E windup Delayed to be no-op, got %+v", canceled)
	}

	// 7. ResolveObjectKind fallback for Sasuke Clone (368402 / 608402)
	if kind := ResolveObjectKind(ssObjRClone, 0, true); kind != 5 {
		t.Fatalf("expected Sasuke clone 368402 ObjectKind=5 AINpc, got %d", kind)
	}
	if kind := ResolveObjectKind(608402, 0, true); kind != 5 {
		t.Fatalf("expected Sasuke skin clone 608402 ObjectKind=5 AINpc, got %d", kind)
	}
}

func TestSasukeGateC_LivePosR2_NPCSpread_DeadGuardAndVolleyWard(t *testing.T) {
	ss := NewTankBehavior(ssTankID).(*SasukeBehavior)
	ctx := &ActorContext{
		ActorID: 101, TankID: ssTankID, Camp: 1, PosX: 500, PosY: 500,
		Config: GetTankConfig(ssTankID), Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: ssTankID, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 202, TankID: 10000001, Camp: 2, X: 700, Y: 500, Alive: true},
		},
		NPCs: []ActorPosSnapshot{
			{ID: 9001, Camp: 2, X: 650, Y: 500, Alive: true},
			{ID: 9002, Camp: 2, X: 730, Y: 500, Alive: true},                    // monster within 144px of 9001
			{ID: 9003, Camp: 2, X: 690, Y: 500, Alive: true, IsStructure: true}, // turret within 144px of 9001 -> MUST NOT burn
		},
	}
	ss.OnSpawn(ctx)

	// 1. Space 2 CC during 50ms windup emits SkillStop 368320 and prevents arrow art/hit
	ss.OnUseSkill(ctx, 2, 0, 500, 500)
	sp2CC := ss.OnUseSkill(ctx, 2, 0, 750, 500)
	stopRes := sp2CC.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Bounds: ctx.Bounds, Controlled: true})
	if len(stopRes.SkillStops) != 1 || stopRes.SkillStops[0].SkillID != ssSkillSp2 || sp2CC.Delayed[2].Run().HasEffects() {
		t.Fatalf("expected CC during Space 2 windup to abort Indra's Arrow and emit SkillStop 368320, got %+v", stopRes)
	}

	// 2. R2 supports slotNo=3, RunEx tracks target movement during 50ms windup and cancels if target goes Untargetable
	ss.OnUseSkill(ctx, 3, 0, 500, 500)
	_ = ss.OnTakeDamage(&ActorContext{ActorID: 101, Camp: 1, PosX: 500, PosY: 500, TargetX: 700, TargetY: 500}, 202, 100, false)
	r2Moved := ss.OnUseSkill(ctx, 3, 202, 700, 500)
	r2MovedExec := r2Moved.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{{ID: 202, Camp: 2, X: 820, Y: 600, Alive: true}},
	})
	if len(r2MovedExec.Moves) != 1 || r2MovedExec.Moves[0].DestX != 892 || r2MovedExec.Moves[0].DestY != 600 {
		t.Fatalf("expected R2 RunEx to blink 72px behind moved target (820,600) -> (892,600), got %+v", r2MovedExec.Moves)
	}
	// If target went Untargetable during 50ms windup -> no blink/damage
	ss.OnUseSkill(ctx, 3, 0, 500, 500)
	_ = ss.OnTakeDamage(&ActorContext{ActorID: 101, Camp: 1, PosX: 500, PosY: 500, TargetX: 700, TargetY: 500}, 202, 100, false)
	r2Vanish := ss.OnUseSkill(ctx, 3, 202, 700, 500)
	r2VanishExec := r2Vanish.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true, Untargetable: true}},
	})
	if len(r2VanishExec.Moves) != 0 || len(r2VanishExec.AreaHits) != 0 {
		t.Fatalf("expected R2 vs target that went Untargetable during 50ms windup to abort move & damage, got %+v", r2VanishExec)
	}

	// 3. Susanoo form=true bullet on NPC 9001 ignites 9001 AND spreads within 144px to BOTH player 202 and NPC 9002!
	npcCtx := *ctx
	npcCtx.NonTankTarget = true
	npcIgn := ss.OnBulletHit(&npcCtx, ssBasicForm, 9001)
	if len(npcIgn.AreaHits) != 1 || npcIgn.AreaHits[0].TargetID != 9001 || len(npcIgn.Buffs) != 0 {
		t.Fatalf("expected NonTankTarget ignite on NPC 9001 with 0 player BuffEvents, got %+v", npcIgn)
	}
	spNPC := ss.OnTick(ctx, time.Now().UnixMilli()+300)
	hitIDs := map[uint32]bool{}
	for _, ah := range spNPC.AreaHits {
		hitIDs[ah.TargetID] = true
	}
	if !hitIDs[202] || !hitIDs[9002] || hitIDs[9003] {
		t.Fatalf("expected Susanoo form=true Amaterasu on NPC 9001 to spread 144px to player 202 and monster 9002 only (NOT structure 9003), got %+v", hitIDs)
	}

	// 4. Shared VolleyBudget blocking: 3-pellet shotgun volley vs Sasuke R2 3-hit ward 368414 spends only 1 charge
	bsVolley := NewBattleState(60000)
	bsVolley.AddMember(101, 2599, 1, ssTankID, 500, 500)
	bsVolley.AddMember(201, 3125, 2, 10000077, 200, 500)
	bsVolley.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: ssBuffR2Ward, InstID: ssBuffR2Ward, Stacks: 1, DurationMS: 3000}, 101, 1000)
	shared := &VolleyBudget{MaxRaw: 206, SharedHits: make(map[uint32]bool)}
	for i := 0; i < 3; i++ {
		bsVolley.AddBullet(&BulletFlight{
			ID: uint32(9901 + i), OwnerID: 201, Camp: 2, Template: 351100,
			StartX: 200, StartY: 500, DestX: 600, DestY: 500, Speed: 800, StartTime: 1000, LifeMS: 800,
			Power: 206, School: "physical", Basic: true, Budget: shared,
		})
	}
	vPos := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 200, Y: 500}}
	for _, ts := range []int64{1050, 1450} {
		bsVolley.TickAt(ts, vPos)
	}
	if bsVolley.States[101].HP != 2599 || bsVolley.States[101].ActiveBuffs[ssBuffR2Ward].RemainingHits != 2 {
		t.Fatalf("expected 3-pellet shared VolleyBudget to spend only 1 charge of 368414 (remain=2) & take 0 dmg, got hp=%d rem=%d",
			bsVolley.States[101].HP, bsVolley.States[101].ActiveBuffs[ssBuffR2Ward].RemainingHits)
	}

	// 5. Dead Sasuke ignores OnTick/OnUseSkill/OnBulletHit
	ss.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true}, 202, 5000, false)
	if ss.OnTick(ctx, time.Now().UnixMilli()+2000).HasEffects() || ss.OnUseSkill(ctx, 0, 0, 800, 500).HasEffects() ||
		ss.OnBulletHit(&npcCtx, ssBasicForm, 9001).HasEffects() {
		t.Fatalf("expected dead Sasuke not to act in OnTick/OnUseSkill/OnBulletHit")
	}
}
