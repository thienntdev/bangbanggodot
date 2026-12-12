package game

import (
	"math"
	"testing"
	"time"
)

func TestZoroRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(zrTankID)
	zr, ok := beh.(*ZoroBehavior)
	if !ok {
		t.Fatalf("expected *ZoroBehavior for %d, got %T", zrTankID, beh)
	}
	ctx := &ActorContext{
		ActorID:    101,
		TankID:     zrTankID,
		Camp:       1,
		PosX:       500,
		PosY:       500,
		TargetX:    800,
		TargetY:    500,
		MaxHP:      3125,
		PhysAttack: 206,
		Config:     GetTankConfig(zrTankID),
		Bounds:     ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	zr.OnSpawn(ctx)

	// SpawnResult grants passive 351101 + Space 3 charges
	spRes := zr.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != zrPassiveID || len(spRes.Cooldowns) != 1 || !spRes.Cooldowns[0].HasCount || spRes.Cooldowns[0].Count != 3 {
		t.Fatalf("expected passive 351101 and Space Count=3 on spawn, got %+v", spRes)
	}

	// Guard: start == dest rejected for slots 0, 1, 2
	for _, slot := range []uint8{0, 1, 2} {
		if res := zr.OnUseSkill(ctx, slot, 0, 500, 500); res.HasEffects() {
			t.Fatalf("expected slot %d to reject start == dest, got %+v", slot, res)
		}
	}

	// 1. E (351201) -> MoveType=5 stop + 50ms -> blink + rect ExactCenter HalfWidth=48 2.07x + PreHitBuffs + 3 scatter shots sharing SharedHits
	eRes := zr.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Moves) != 1 || eRes.Moves[0].MoveType != 5 || len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 50 {
		t.Fatalf("unexpected E windup (expected MoveType=5 stop + 50ms delayed): %+v", eRes)
	}
	eExec := eRes.Delayed[0].Run()
	if len(eExec.Moves) != 1 || len(eExec.AreaHits) != 1 || eExec.AreaHits[0].DamageMult != 2.07 ||
		eExec.AreaHits[0].HalfWidth != 48 || !eExec.AreaHits[0].ExactCenter || len(eExec.AreaHits[0].PreHitBuffs) != 3 ||
		zr.scatterCount != 3 {
		t.Fatalf("unexpected E exec: %+v", eExec)
	}
	scatterShot := zr.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(scatterShot.Fires) != 3 || scatterShot.Fires[0].Budget == nil || scatterShot.Fires[0].Budget.SharedHits == nil {
		t.Fatalf("expected 3-shot scatter basic sharing Budget.SharedHits after E, got %+v", scatterShot.Fires)
	}

	// 2. Space (351301) -> fixed 480px piercing through-walls BlockEndsBullet=true StructureDmgMult=0.5 PreMissingPct=0.05 + HasCount=2 + OnBulletHit slow 351303 (no dup mark)
	sp := zr.OnUseSkill(ctx, 2, 0, 620, 500) // short cursor aim (120px) still projects 480px -> DestX=980
	if len(sp.Fires) != 1 || sp.Fires[0].DestX != 980 || !sp.Fires[0].Piercing || !sp.Fires[0].ThroughWalls ||
		!sp.Fires[0].BlockEndsBullet || sp.Fires[0].DamageMult != 3.22 || sp.Fires[0].StructureDmgMult != 0.5 ||
		sp.Fires[0].PreMissingPct != 0.05 || len(sp.Fires[0].PreHitBuffs) != 3 {
		t.Fatalf("unexpected Space fire result: %+v", sp.Fires)
	}
	if len(sp.Cooldowns) != 1 || !sp.Cooldowns[0].ExactCooldown || sp.Cooldowns[0].CooldownMS != 1500 ||
		!sp.Cooldowns[0].HasCount || sp.Cooldowns[0].Count != 2 || sp.Cooldowns[0].NextChargeMS == 0 {
		t.Fatalf("expected Space ExactCooldown=true 1500ms HasCount=2 & NextChargeMS on cast, got %+v", sp.Cooldowns)
	}
	spHit := zr.OnBulletHit(ctx, zrSkillSpace, 202)
	if len(spHit.AreaHits) != 0 || len(spHit.Buffs) != 1 || spHit.Buffs[0].TemplateID != zrBuffSpSlow {
		t.Fatalf("expected Space OnBulletHit to emit only 351303 slow (no dup mark/AOE), got %+v", spHit)
	}

	// 3. Basic hit on marked target heals + reduces E, Space, and R cooldowns by 500ms + OnKill resets E cooldown
	basicHit := zr.OnBulletHit(ctx, zrBasicAttack, 202)
	if basicHit.HealSelfMaxPct <= 0 || len(basicHit.CooldownPcts) != 2 || basicHit.CooldownPcts[0].ReduceMS != 500 || basicHit.CooldownPcts[1].ReduceMS != 500 || len(basicHit.Cooldowns) != 1 || !basicHit.Cooldowns[0].HasCount {
		t.Fatalf("expected heal + E/R/Space -500ms CDR on marked basic hit, got %+v", basicHit)
	}
	killRes := zr.OnKill(ctx, 202)
	if len(killRes.Cooldowns) != 1 || killRes.Cooldowns[0].SlotNo != 1 || killRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected E cooldown reset on marked kill, got %+v", killRes)
	}

	// 4. R (351401): no global ImmuneMS; blocks projectiles -> OnProjectileBlocked queues S1590 -> OnReflectReply fires 351411 (SkipStructures=true)
	rRes := zr.OnUseSkill(ctx, 10, 0, 500, 500)
	if rRes.ImmuneMS != 0 || len(rRes.Buffs) != 2 {
		t.Fatalf("expected R with ImmuneMS=0 (projectile block only) and buffs 351401/351402, got %+v", rRes)
	}
	// Space blocked while R active
	if spBlocked := zr.OnUseSkill(ctx, 2, 0, 800, 500); spBlocked.HasEffects() {
		t.Fatalf("expected Space sealed while R active, got %+v", spBlocked)
	}
	// Reflected shot does NOT queue another counter
	if reflSkip := zr.OnProjectileBlocked(ctx, 203, true); reflSkip.HasEffects() {
		t.Fatalf("expected already-reflected projectile not to queue counter, got %+v", reflSkip)
	}
	// Human block emits S1590; OnReflectReply aims & fires 351411 SkipStructures=true
	blkHuman := zr.OnProjectileBlocked(ctx, 203, false)
	if len(blkHuman.PrivateFrames) != 1 || blkHuman.PrivateFrames[0] != 1590 {
		t.Fatalf("expected S1590 request on human R projectile block, got %+v", blkHuman)
	}
	reply := zr.OnReflectReply(ctx, 650, 500)
	if len(reply.Fires) != 1 || reply.Fires[0].Template != zrBulletCounter || reply.Fires[0].DestX != 980 ||
		reply.Fires[0].RawOverride != 206*1.5 || !reply.Fires[0].RawFixed || !reply.Fires[0].SkipStructures || !reply.Fires[0].Reflected || !reply.Fires[0].BlockEndsBullet {
		t.Fatalf("expected reflected 351411 RawOverride=309 RawFixed=true SkipStructures=true BlockEndsBullet=true fixed 480px counter wave, got %+v", reply.Fires)
	}
	// Bot auto-fires immediately
	botCtx := *ctx
	botCtx.IsBot = true
	botCtx.TargetX, botCtx.TargetY = 650, 500
	blkBot := zr.OnProjectileBlocked(&botCtx, 203, false)
	if len(blkBot.Fires) != 1 || blkBot.Fires[0].Template != zrBulletCounter {
		t.Fatalf("expected bot immediate counter wave on R projectile block, got %+v", blkBot)
	}

	// 5. CC interrupt stops active R and cancels pending E windup (1583)
	ccCtx := *ctx
	ccCtx.Controlled = true
	ccTick := zr.OnTick(&ccCtx, time.Now().UnixMilli()+50)
	if len(ccTick.Buffs) != 2 || !ccTick.Buffs[0].Remove || !ccTick.Buffs[1].Remove {
		t.Fatalf("expected CC tick to remove active R buffs 351401/351402, got %+v", ccTick.Buffs)
	}
	e2 := zr.OnUseSkill(ctx, 1, 0, 900, 500)
	e2CC := zr.OnTick(&ccCtx, time.Now().UnixMilli()+10)
	if len(e2CC.SkillStops) != 1 || e2CC.SkillStops[0].SkillID != zrSkillE {
		t.Fatalf("expected CC tick to emit SkillStop 351201 during E windup, got %+v", e2CC)
	}
	if ran := e2.Delayed[0].Run(); ran.HasEffects() {
		t.Fatalf("expected cancelled E DelayedAction after CC interrupt, got %+v", ran)
	}

	// 6. Buff 351113 reduces outgoing damage ONLY when attacking Zoro (CasterID)
	bs := NewBattleState(10000)
	bs.AddMember(101, 3125, 1, zrTankID, 500, 500)
	bs.AddMember(102, 3125, 1, 10000001, 500, 600) // ally
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: zrBuffMark3, InstID: zrBuffMark3, Stacks: 1, DurationMS: 3000}, 101, 1000)
	redToZoro := AttackerDamageReductionsLocked(bs.States[201], 101, 1500)
	redToAlly := AttackerDamageReductionsLocked(bs.States[201], 102, 1500)
	if len(redToZoro) != 1 || math.Abs(redToZoro[0]-0.25) > 1e-6 || len(redToAlly) != 0 {
		t.Fatalf("expected 351113 to reduce damage 0.25 ONLY vs Zoro (101), got zoro=%v ally=%v", redToZoro, redToAlly)
	}
}

func TestZoroGateC_RealDamageBlockStopsPierceAndSingleNPCHit(t *testing.T) {
	zr := NewTankBehavior(zrTankID).(*ZoroBehavior)
	ctx := &ActorContext{
		ActorID: 101, TankID: zrTankID, Camp: 1, PosX: 200, PosY: 500,
		MaxHP: 3125, PhysAttack: 206, Config: GetTankConfig(zrTankID),
		Bounds:    ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		DashWalls: []WallRect{{Left: 600, Top: 400, Right: 720, Bottom: 600}}, // dynamic water wall covering blink landing (656,500)
	}
	zr.OnSpawn(ctx)

	// 1. Dynamic DashWalls blocks E blink landing inside dynamic water even if static Walls is empty
	eBlocked := zr.OnUseSkill(ctx, 1, 0, 700, 500)
	eExec := eBlocked.Delayed[0].Run()
	if eExec.Moves[0].DestX >= 600 {
		t.Fatalf("expected dynamic DashWalls to stop Zoro E blink before landing inside x=600..720, got %+v", eExec.Moves)
	}

	// 2. Real BattleState scatter shot budget: 3 overlapping rays vs single target deal exact ~1.0x Attack (206), NOT 3x (~618)
	bs := NewBattleState(60000)
	bs.AddMember(101, 3125, 1, zrTankID, 200, 500)
	bs.AddMember(201, 5000, 2, 10000001, 250, 500) // IronMan (165 armor -> 300/465 = 0.645 -> 206*0.645 ~ 133 dmg, NOT 3*133=399)
	scat := zr.OnUseSkill(ctx, 0, 0, 400, 500)
	for i, f := range scat.Fires {
		bs.AddBullet(&BulletFlight{
			ID: uint32(7001 + i), OwnerID: 101, Camp: 1, Template: f.Template,
			StartX: float64(f.StartX), StartY: float64(f.StartY), DestX: float64(f.DestX), DestY: float64(f.DestY),
			Speed: float64(f.Speed), StartTime: 1000, LifeMS: 600, Power: 206, School: "physical", DamageMult: 1.0, Basic: true, Budget: f.Budget,
		})
	}
	pos := map[uint32]*MemberPos{101: {X: 200, Y: 500}, 201: {X: 250, Y: 500}}
	bs.TickAt(1100, pos)
	scatLoss := 5000 - bs.States[201].HP
	if scatLoss < 100 || scatLoss > 180 {
		t.Fatalf("expected 3-pellet scatter at close range capped at 1x raw (~133 dmg with armor/pierce), got loss=%d", scatLoss)
	}

	// 3. Space (351301) BlockEndsBullet stops at enemy R 351401 and does NOT hit enemy behind him
	bsBlk := NewBattleState(60000)
	bsBlk.AddMember(101, 3125, 1, zrTankID, 200, 500)
	bsBlk.AddMember(202, 5000, 2, zrTankID, 380, 500)
	bsBlk.AddMember(203, 5000, 2, 10000001, 500, 500) // behind blocker 202
	bsBlk.ApplyBuff(BuffEvent{TargetID: 202, TemplateID: 351401, InstID: 351401, Stacks: 1, DurationMS: 2000}, 202, 1100)
	sp := zr.OnUseSkill(ctx, 2, 0, 600, 500)
	bsBlk.AddBullet(&BulletFlight{
		ID: 7010, OwnerID: 101, Camp: 1, Template: sp.Fires[0].Template,
		StartX: 200, StartY: 500, DestX: float64(sp.Fires[0].DestX), DestY: float64(sp.Fires[0].DestY),
		Speed: 800, StartTime: 1200, LifeMS: 600, Power: 206, School: "physical",
		DamageMult: sp.Fires[0].DamageMult, Piercing: true, ThroughWalls: true, BlockEndsBullet: sp.Fires[0].BlockEndsBullet,
	})
	posBlock := map[uint32]*MemberPos{101: {X: 200, Y: 500}, 202: {X: 380, Y: 500}, 203: {X: 500, Y: 500}}
	// At t=1450 (prev=1400 -> x=360..400), wave contacts blocker 202 at x=380 and must stop; subsequent tick at 1650 must NOT hit 203
	blkTk := bsBlk.TickAt(1450, posBlock)
	bsBlk.TickAt(1650, posBlock)
	if len(blkTk.ProjectileBlocks) != 1 || bsBlk.States[202].HP != 5000 || bsBlk.States[203].HP != 5000 {
		t.Fatalf("expected Space BlockEndsBullet to stop at blocking Zoro 202 and leave 203 behind untouched: blk=%+v hp202=%d hp203=%d",
			blkTk.ProjectileBlocks, bsBlk.States[202].HP, bsBlk.States[203].HP)
	}

	// 4. Piercing Space vs Turret (Type 4, 0.5x StructureDmgMult) & Minion (Type 6, 1.0x) across 2 ticks hits each NPC ONCE only
	bsNPC := NewBattleState(60000)
	bsNPC.AddMember(101, 3125, 1, zrTankID, 200, 500)
	bsNPC.NPCs = map[uint32]*MapNPC{
		1001: {ID: 1001, Type: 4, Camp: 2, X: 350, Y: 500, HP: 5000, MaxHP: 5000, Width: 72, Height: 72, Alive: true},
		1002: {ID: 1002, Type: 6, Camp: 2, X: 480, Y: 500, HP: 5000, MaxHP: 5000, Width: 48, Height: 48, Alive: true},
	}
	bsNPC.AddBullet(&BulletFlight{
		ID: 7011, OwnerID: 101, Camp: 1, Template: zrSkillSpace,
		StartX: 200, StartY: 500, DestX: 680, DestY: 500,
		Speed: 800, StartTime: 1000, LifeMS: 600, Power: 206, School: "physical",
		DamageMult: 3.22, Piercing: true, ThroughWalls: true, BlockEndsBullet: true, StructureDmgMult: 0.5,
	})
	npcPos := map[uint32]*MemberPos{101: {X: 200, Y: 500}}
	tkA := bsNPC.TickAt(1250, npcPos) // t=1200..1250 (x=360..400) -> hits turret 1001 once (314..386)
	hpTurretAfter1 := bsNPC.NPCs[1001].HP
	tkB := bsNPC.TickAt(1350, npcPos) // t=1300..1350 (x=440..480) -> hits minion 1002 once (456..504)
	hpMinionAfter1 := bsNPC.NPCs[1002].HP
	bsNPC.TickAt(1400, npcPos)        // t=1350..1400 (x=480..520) -> still overlapping 1002 (456..504), must NOT re-hit 1001 or 1002!
	if bsNPC.NPCs[1001].HP != hpTurretAfter1 || bsNPC.NPCs[1002].HP != hpMinionAfter1 {
		t.Fatalf("expected piercing Space NOT to re-hit turret 1001 or minion 1002 across ticks: 1001=%d->%d 1002=%d->%d",
			hpTurretAfter1, bsNPC.NPCs[1001].HP, hpMinionAfter1, bsNPC.NPCs[1002].HP)
	}
	turretLoss := 5000 - hpTurretAfter1
	minionLoss := 5000 - bsNPC.NPCs[1002].HP
	// Turret (0 armor, 0.5x StructureDmgMult) loses ~332 (206*3.22*0.5), Minion (0 armor, 1.0x) loses ~663 (206*3.22)
	if turretLoss < 280 || turretLoss > 380 || minionLoss < 580 || minionLoss > 720 {
		t.Fatalf("unexpected turret/minion HP loss: turret=%d (~332) minion=%d (~663)", turretLoss, minionLoss)
	}
	if len(tkA.BulletHits) != 1 || tkA.BulletHits[0].TargetID != 1001 || len(tkB.BulletHits) != 1 || tkB.BulletHits[0].TargetID != 1002 {
		t.Fatalf("expected single BulletHit per NPC (turret 1001 then minion 1002), got tkA=%+v tkB=%+v", tkA.BulletHits, tkB.BulletHits)
	}

	// 5. Dead Zoro cannot trigger OnKill E reset
	zr.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true}, 201, 5000, false)
	if resDead := zr.OnKill(&ActorContext{ActorID: 101, VictimBuffChecked: true, VictimHasPassiveMark: true}, 201); resDead.HasEffects() {
		t.Fatalf("expected dead Zoro NOT to trigger OnKill E reset, got %+v", resDead)
	}
}

func TestZoroGateC_PreMissingHPImmuneMarkCounterBlockAndEdgeCases(t *testing.T) {
	zr := NewTankBehavior(zrTankID).(*ZoroBehavior)
	ctx := &ActorContext{
		ActorID: 101, TankID: zrTankID, Camp: 1, PosX: 200, PosY: 500,
		MaxHP: 3125, PhysAttack: 206, Config: GetTankConfig(zrTankID),
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	zr.OnSpawn(ctx)

	// 1. Out-of-bounds dest rejected on slots 0, 1, 2
	for _, slot := range []uint8{0, 1, 2} {
		if res := zr.OnUseSkill(ctx, slot, 0, 2100, 500); res.HasEffects() {
			t.Fatalf("expected out-of-bounds dest to fail for slot %d, got %+v", slot, res)
		}
	}

	// 2. Slot 0 cooldown & Attack Speed (351205 +50% -> 850/1.5 = 567ms, scaled by GamePace), plus SlotOnCD guard
	bsCD := NewBattleState(60000)
	bsCD.AddMember(101, 3125, 1, zrTankID, 200, 500)
	wantBaseIv := GetGamePace().ScaleFireRateMS(850)
	if baseIv := bsCD.GetEffectiveFireIntervalMS(101, 1000); baseIv != wantBaseIv {
		t.Fatalf("expected base Zoro fire interval %dms, got %d", wantBaseIv, baseIv)
	}
	bsCD.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: zrBuffEAS, InstID: zrBuffEAS, Stacks: 1, DurationMS: 2000}, 101, 1000)
	wantFastIv := GetGamePace().ScaleFireRateMS(567)
	if fastIv := bsCD.GetEffectiveFireIntervalMS(101, 1100); fastIv != wantFastIv {
		t.Fatalf("expected Zoro fire interval with 351205 (+50%% AS) to be %dms, got %d", wantFastIv, fastIv)
	}
	cdCtx := *ctx
	cdCtx.FireIntervalMS = 567
	bShot := zr.OnUseSkill(&cdCtx, 0, 0, 600, 500)
	if len(bShot.Cooldowns) != 1 || bShot.Cooldowns[0].SlotNo != 0 || bShot.Cooldowns[0].CooldownMS != 567 || !bShot.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected Slot 0 ExactCooldown=true CooldownMS=567, got %+v", bShot.Cooldowns)
	}
	cdCtx.SlotOnCD = true
	if blocked := zr.OnUseSkill(&cdCtx, 0, 0, 600, 500); blocked.HasEffects() {
		t.Fatalf("expected Slot 0 with SlotOnCD=true to be rejected, got %+v", blocked)
	}

	// 3. E IsMoveLocked + dist==0 pinned wall yields 0 AreaHits + RunEx Controlled cancels E
	wallPinCtx := *ctx
	wallPinCtx.PosX = 100
	wallPinCtx.DashWalls = []WallRect{{Left: 136, Top: 400, Right: 700, Bottom: 600}}
	ePin := zr.OnUseSkill(&wallPinCtx, 1, 0, 556, 500)
	if !zr.IsMoveLocked(time.Now().UnixMilli() + 25) {
		t.Fatalf("expected IsMoveLocked=true during 50ms E windup")
	}
	if zr.IsMoveLocked(time.Now().UnixMilli() + 100) {
		t.Fatalf("expected IsMoveLocked=false after 50ms E windup")
	}
	pinExec := ePin.Delayed[0].RunEx(&DelayedContext{DashWalls: wallPinCtx.DashWalls, Bounds: ctx.Bounds, Controlled: false})
	if len(pinExec.AreaHits) != 0 {
		t.Fatalf("expected E dist==0 pinned blink NOT to emit AreaHits, got %+v", pinExec.AreaHits)
	}
	eCtrl := zr.OnUseSkill(ctx, 1, 0, 600, 500)
	ctrlExec := eCtrl.Delayed[0].RunEx(&DelayedContext{Bounds: ctx.Bounds, Controlled: true})
	if len(ctrlExec.SkillStops) != 1 || ctrlExec.SkillStops[0].SkillID != zrSkillE || len(ctrlExec.AreaHits) != 0 {
		t.Fatalf("expected Controlled RunEx to cancel E and emit SkillStop 351201, got %+v", ctrlExec)
	}

	// 4. Respawn (OnSpawn) preserves Space charges + CDR scales 10000ms charge recharge (not 1500ms interval)
	zrCDR := NewTankBehavior(zrTankID).(*ZoroBehavior)
	cdrCtx := *ctx
	cdrCtx.CDRPct = 0.25
	zrCDR.OnSpawn(&cdrCtx)
	spCast := zrCDR.OnUseSkill(&cdrCtx, 2, 0, 600, 500)
	if zrCDR.spaceCharges != 2 || spCast.Cooldowns[0].CooldownMS != 1500 || !spCast.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected 1500ms ExactCooldown and 2 remaining charges, got charges=%d cd=%+v", zrCDR.spaceCharges, spCast.Cooldowns)
	}
	firstNext := int64(spCast.Cooldowns[0].NextChargeMS)
	zrCDR.OnSpawn(&cdrCtx) // respawn must NOT reset remaining Space charges to 3
	spResp := zrCDR.OnSpawnResult(&cdrCtx)
	if zrCDR.spaceCharges != 2 || spResp.Cooldowns[0].Count != 2 || int64(spResp.Cooldowns[0].NextChargeMS) != firstNext {
		t.Fatalf("expected OnSpawn to preserve spaceCharges=2 & NextChargeMS across respawn, got charges=%d resp=%+v", zrCDR.spaceCharges, spResp.Cooldowns)
	}
	// OnTick at firstNext restores charge -> 3 and uses 7500ms interval when recharging further
	spCast2 := zrCDR.OnUseSkill(&cdrCtx, 2, 0, 600, 500) // charges -> 1
	_ = spCast2
	tickRec := zrCDR.OnTick(&cdrCtx, firstNext)
	if zrCDR.spaceCharges != 2 || len(tickRec.Cooldowns) != 1 || int64(tickRec.Cooldowns[0].NextChargeMS) != firstNext+7500 {
		t.Fatalf("expected CDR 25%% to scale Space charge recharge to +7500ms, got charges=%d next=%d (want %d)",
			zrCDR.spaceCharges, tickRec.Cooldowns[0].NextChargeMS, firstNext+7500)
	}

	// 5. Real BattleState: Space PreMissingPct=0.05 (0 on full HP, 50 on 1000/2000) & DamageImmune receives PreHitBuffs+BulletHits
	bs := NewBattleState(60000)
	bs.AddMember(101, 3125, 1, zrTankID, 200, 500)
	bs.AddMember(201, 2000, 2, 10000001, 400, 500) // full HP 2000/2000 -> missing before = 0 -> NO 5% bonus
	bs.AddMember(202, 2000, 2, 10000001, 550, 500) // damaged 1000/2000 -> missing before = 1000 -> +50 true damage
	bs.States[202].HP = 1000
	bs.AddMember(203, 2000, 2, 10000001, 700, 500) // DamageImmune -> takes 0 HP damage, still gets PreHitBuffs & BulletHit
	bs.States[203].DamageImmuneUntil = 5000
	bs.AddBullet(&BulletFlight{
		ID: 8801, OwnerID: 101, Camp: 1, Template: zrSkillSpace,
		StartX: 200, StartY: 500, DestX: 800, DestY: 500, Speed: 800, StartTime: 1000, LifeMS: 1000,
		Power: 206, DamageMult: 3.22, School: "physical", Piercing: true, ThroughWalls: true, BlockEndsBullet: true,
		PreHitBuffs: zrMarkBuffs, PreMissingPct: 0.05,
	})
	pos := map[uint32]*MemberPos{101: {X: 200, Y: 500}, 201: {X: 400, Y: 500}, 202: {X: 550, Y: 500}, 203: {X: 700, Y: 500}}
	totalHits := 0
	for _, ts := range []int64{1050, 1300, 1500, 1700} {
		tk := bs.TickAt(ts, pos)
		totalHits += len(tk.BulletHits)
	}
	loss201 := 2000 - bs.States[201].HP
	loss202 := 1000 - bs.States[202].HP
	if loss202-loss201 != 50 {
		t.Fatalf("expected 5%% pre-hit missing HP on 202 (1000/2000) to add exact 50 true dmg vs full-HP 201: loss201=%d loss202=%d", loss201, loss202)
	}
	if bs.States[203].HP != 2000 || !bs.HasBuffFromCaster(203, zrBuffMark2, 101, 1750) || totalHits != 3 {
		t.Fatalf("expected DamageImmune 203 to take 0 HP dmg, still receive 351112 mark & emit 3 BulletHits: hp203=%d mark=%v hits=%d",
			bs.States[203].HP, bs.HasBuffFromCaster(203, zrBuffMark2, 101, 1750), totalHits)
	}

	// 6. Counter wave (351411) BlockEndsBullet stops at blocking Zoro R and skips target behind
	bsCnt := NewBattleState(60000)
	bsCnt.AddMember(101, 3125, 1, zrTankID, 200, 500)
	bsCnt.AddMember(204, 3000, 2, zrTankID, 380, 500)
	bsCnt.AddMember(205, 3000, 2, 10000001, 500, 500)
	bsCnt.ApplyBuff(BuffEvent{TargetID: 204, TemplateID: 351401, InstID: 351401, Stacks: 1, DurationMS: 2000}, 204, 1000)
	bsCnt.AddBullet(&BulletFlight{
		ID: 8802, OwnerID: 101, Camp: 1, Template: zrBulletCounter,
		StartX: 200, StartY: 500, DestX: 680, DestY: 500, Speed: 960, StartTime: 1000, LifeMS: 600,
		Power: 206 * 1.5, RawFixed: true, DamageMult: 1.0, School: "physical", Piercing: true, ThroughWalls: true, BlockEndsBullet: true,
		SkipStructures: true, Reflected: true,
	})
	posCnt := map[uint32]*MemberPos{101: {X: 200, Y: 500}, 204: {X: 380, Y: 500}, 205: {X: 500, Y: 500}}
	tkC := bsCnt.TickAt(1250, posCnt)
	bsCnt.TickAt(1450, posCnt)
	if len(tkC.ProjectileBlocks) != 1 || bsCnt.States[204].HP != 3000 || bsCnt.States[205].HP != 3000 {
		t.Fatalf("expected 351411 BlockEndsBullet to stop at blocking 204 and leave 205 untouched: blk=%+v hp204=%d hp205=%d",
			tkC.ProjectileBlocks, bsCnt.States[204].HP, bsCnt.States[205].HP)
	}

	// 7. True-damage immunity (330305) blocks PreMissingPct 5% true damage while physical primary 3.22x still lands; AttackerDead blocks basic mark proc
	bsTrueImm := NewBattleState(60000)
	bsTrueImm.AddMember(101, 3125, 1, zrTankID, 200, 500)
	bsTrueImm.AddMember(206, 2000, 2, 10000001, 400, 500) // 1000/2000 + true immune (330305) -> loses exact same as full-HP 201 (no +50)
	bsTrueImm.States[206].HP = 1000
	bsTrueImm.States[206].ActiveBuffs = map[uint32]ActiveBuff{
		330305: {TemplateID: 330305, InstID: 330305, ExpiresAt: 5000},
	}
	bsTrueImm.AddBullet(&BulletFlight{
		ID: 8803, OwnerID: 101, Camp: 1, Template: zrSkillSpace,
		StartX: 200, StartY: 500, DestX: 680, DestY: 500, Speed: 800, StartTime: 1000, LifeMS: 800,
		Power: 206, DamageMult: 3.22, School: "physical", Piercing: true, ThroughWalls: true, BlockEndsBullet: true,
		PreHitBuffs: zrMarkBuffs, PreMissingPct: 0.05,
	})
	posImm := map[uint32]*MemberPos{101: {X: 200, Y: 500}, 206: {X: 400, Y: 500}}
	for _, ts := range []int64{1050, 1300} {
		bsTrueImm.TickAt(ts, posImm)
	}
	loss206 := 1000 - bsTrueImm.States[206].HP
	if loss206 != loss201 {
		t.Fatalf("expected 330305 true-damage immunity to skip 5%% PreMissingPct true bonus (want physical loss %d, got %d)", loss201, loss206)
	}
	deadProc := zr.OnBulletHit(&ActorContext{ActorID: 101, AttackerDead: true, TargetBuffChecked: true, TargetHasPassiveMark: true}, zrBasicAttack, 201)
	if deadProc.HasEffects() {
		t.Fatalf("expected AttackerDead=true to suppress basic mark heal/CDR proc, got %+v", deadProc)
	}
}
