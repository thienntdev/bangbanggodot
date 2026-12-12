package game

import (
	"math"
	"testing"
	"time"
)

func newThachSanhCtx() *ActorContext {
	return &ActorContext{
		ActorID:    101,
		TankID:     tsTankID,
		Camp:       1,
		PosX:       500,
		PosY:       500,
		TargetX:    900,
		TargetY:    500,
		HP:         2336,
		MaxHP:      2336,
		PhysAttack: 293,
		Config:     GetTankConfig(tsTankID),
		Bounds:     ArenaBounds{Left: 0, Top: 0, Right: 2400, Bottom: 1800},
	}
}

func TestThachSanhPassivesCritStackAndBasicsBattleState(t *testing.T) {
	now := time.Now().UnixMilli()
	ts := NewTankBehavior(tsTankID).(*ThachSanhBehavior)
	ctx := newThachSanhCtx()
	ts.OnSpawn(ctx)

	// 1. OnSpawnResult installs 338411..338413 & resets slot 0 -> 338100 (PreserveCooldown)
	sp := ts.OnSpawnResult(ctx)
	if len(sp.Buffs) < 3 || sp.Buffs[0].TemplateID != 338411 || sp.Buffs[1].TemplateID != 338412 || sp.Buffs[2].TemplateID != 338413 ||
		len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SkillID != 338100 || !sp.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected OnSpawnResult: %+v", sp)
	}

	bs := NewBattleState(180000)
	bs.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 750, 500)
	bs.IntroUntil = 0
	for _, bf := range sp.Buffs {
		bs.ApplyBuff(bf, 101, now)
	}

	if cc := attackerCritChanceLocked(bs.States[101], now); math.Abs(cc-0.25) > 1e-6 {
		t.Fatalf("expected 338411 base crit chance 0.25, got %v", cc)
	}
	if cdm := AttrBonusLocked(bs.States[101], now, AttrCritDamage); math.Abs(cdm+0.5) > 1e-6 {
		t.Fatalf("expected 338412 crit dmg mod -0.5, got %v", cdm)
	}

	// 2. OnKill stacks 338421 (+5% crit/stack, Stacks:0 increments 1 -> 5 -> 50% total crit)
	for i := 1; i <= 5; i++ {
		kRes := ts.OnKill(ctx, uint32(200+i))
		if len(kRes.Buffs) == 0 || kRes.Buffs[0].Stacks != 0 {
			t.Fatalf("expected 338421 with Stacks=0 for stacking, got %+v", kRes.Buffs)
		}
		_, _, st := bs.ApplyBuff(kRes.Buffs[0], 101, now+int64(i*10))
		if st != uint8(i) {
			t.Fatalf("kill %d: expected 338421 stack=%d, got %d", i, i, st)
		}
	}
	if cc5 := attackerCritChanceLocked(bs.States[101], now+100); math.Abs(cc5-0.50) > 1e-6 {
		t.Fatalf("expected 5-stack 338421 crit chance 0.50, got %v", cc5)
	}

	// 3. Guards: start==dest rejected on 0/1/10, allowed on Space slot 2
	if r := ts.OnUseSkill(ctx, 0, 0, 500, 500); r.HasEffects() {
		t.Fatal("expected start==dest rejected on slot 0")
	}
	if r := ts.OnUseSkill(ctx, 1, 0, 500, 500); r.HasEffects() {
		t.Fatal("expected start==dest rejected on slot 1")
	}
	if r := ts.OnUseSkill(ctx, 10, 0, 500, 500); r.HasEffects() {
		t.Fatal("expected start==dest rejected on slot 10")
	}

	// 4. Normal basic 338100: speed 1243 (1.5x), fixed 580, 1.5x physical, FireIntervalMS ExactCooldown + real HP loss
	ctxSpeed := newThachSanhCtx()
	ctxSpeed.FireIntervalMS = 400
	b0 := ts.OnUseSkill(ctxSpeed, 0, 0, 600, 500)
	if len(b0.Fires) != 1 || b0.Fires[0].Template != 338100 || b0.Fires[0].Speed != 1243 || b0.Fires[0].DestX != 1080 ||
		len(b0.Cooldowns) != 1 || b0.Cooldowns[0].CooldownMS != 400 || !b0.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected normal basic fire/CD: %+v", b0)
	}
	// Fire 338100 bullet with 100% crit forced via temporary 338421/crit -> verify 1.5x base * 1.5x crit (due to 338412 -0.5)
	// Base raw 293 * 1.5 = 439.5; 201 Armor(10000019)=152 -> 600/(600+152-45)=600/707 => non-crit ~373, crit (1.5x) ~559
	bs.AddBullet(&BulletFlight{
		ID: 1, OwnerID: 101, Camp: 1, Template: 338100, StartX: 500, StartY: 500, DestX: 1080, DestY: 500,
		Speed: 1243, StartTime: now - 190, LifeMS: 500, Power: 293, Pierce: 45, School: "physical", DamageMult: 1.5, Basic: true, ForceCrit: true,
	})
	hpPre := bs.States[201].HP
	bs.TickAt(now, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 750, Y: 500}})
	critLoss := hpPre - bs.States[201].HP
	if critLoss < 500 || critLoss > 620 {
		t.Fatalf("expected 1.5x raw * 1.5x crit (338412 -0.5) HP loss (~559), got %d", critLoss)
	}
}

func TestThachSanhEBudgetNPCStructureAndSlowDecayBattleState(t *testing.T) {
	now := time.Now().UnixMilli()
	ts := NewTankBehavior(tsTankID).(*ThachSanhBehavior)
	ctx := newThachSanhCtx()
	ctx.PhysAttack = 366.25 // simulated Space +25% PhysAttack
	ts.OnSpawn(ctx)

	eRes := ts.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRes.Fires) != 5 || eRes.Fires[0].Budget == nil || math.Abs(eRes.Fires[0].Budget.MaxRaw-366.25*2.25) > 0.1 {
		t.Fatalf("expected 5 E arrows sharing 2.25x live PhysAttack budget (~824.06), got %+v", eRes.Fires)
	}

	// Test E VolleyBudget in real BattleState against BOTH enemy player AND enemy Turret NPC!
	bs := NewBattleState(180000)
	bs.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 580, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338303, InstID: 338303, Stacks: 1, DurationMS: 10000}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338411, InstID: 338411, Stacks: 1}, 101, now) // ensure NoCrit even with 25% crit
	bs.IntroUntil = 0
	for i := 0; i < 5; i++ {
		bs.AddBullet(&BulletFlight{
			ID: uint32(10 + i), OwnerID: 101, Camp: 1, Template: 338201,
			StartX: 500, StartY: 500, DestX: 1100, DestY: 500,
			Speed: 800, StartTime: now - 90, LifeMS: 750, Power: 293, Pierce: 45,
			School: "physical", DamageMult: 1.5, Basic: false, Budget: eRes.Fires[0].Budget,
		})
	}
	hpPre201 := bs.States[201].HP
	tk := bs.TickAt(now, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 580, Y: 500}})
	loss201 := hpPre201 - bs.States[201].HP
	// Max raw = 824.0625; 201 Armor(10000019)=128 vs Pierce 45 -> 300/(300+128-45)=300/383 => ~645 HP (vs uncapped ~2413 HP!)
	if loss201 < 620 || loss201 > 670 {
		t.Fatalf("expected E 5-arrow player damage capped at 2.25x raw (~645 HP), got %d", loss201)
	}
	if len(tk.BulletHits) != 5 {
		t.Fatalf("expected 5 E arrow BulletHits, got %d", len(tk.BulletHits))
	}

	// Test same VolleyBudget capping on NPC Turret (Type 4)
	bs.AddSummonedNPC(9001, 20004, 620, 500, 4000, 4000, 100, 100, 2, 0, "")
	bs.NPCs[9001].Type = 4
	npcBudget := &VolleyBudget{MaxRaw: 366.25 * 2.25, Used: make(map[uint32]float64)}
	for i := 0; i < 5; i++ {
		bs.AddBullet(&BulletFlight{
			ID: uint32(20 + i), OwnerID: 101, Camp: 1, Template: 338201,
			StartX: 500, StartY: 500, DestX: 1100, DestY: 500,
			Speed: 800, StartTime: now - 140, LifeMS: 750, Power: 293, Pierce: 45,
			School: "physical", DamageMult: 1.5, Basic: false, Budget: npcBudget,
		})
	}
	hpPreNPC := bs.NPCs[9001].HP
	bs.TickAt(now+10, map[uint32]*MemberPos{101: {X: 500, Y: 500}})
	lossNPC := hpPreNPC - bs.NPCs[9001].HP
	// Max raw 824.0625 * 300 / (300+100-45) ~= 696 (vs uncapped 5 * 439.5 * 300/355 ~= 1857!)
	if lossNPC < 660 || lossNPC > 730 {
		t.Fatalf("expected E 5-arrow NPC Turret damage capped at 2.25x raw (~696 HP), got %d", lossNPC)
	}

	// Verify 338202 decaying slow on OnBulletHit (t=0 -> -50%, t=1000ms -> -40%)
	hitSlow := ts.OnBulletHit(ctx, 338201, 201)
	if len(hitSlow.Buffs) != 1 || hitSlow.Buffs[0].TemplateID != 338202 {
		t.Fatalf("expected 338202 slow on E bullet hit, got %+v", hitSlow.Buffs)
	}
	bs.ApplyBuff(hitSlow.Buffs[0], 101, now)
	if s0 := CalcMoveSpeedLocked(bs.States[201], 160, now+10); s0 != 80 {
		t.Fatalf("expected initial 338202 slow -50%% (160->80), got %d", s0)
	}
	if s1 := CalcMoveSpeedLocked(bs.States[201], 160, now+1050); s1 != 96 {
		t.Fatalf("expected decayed 338202 slow after 1s to -40%% (160->96), got %d", s1)
	}
}

func TestThachSanhSpacePierceDecayStructureAndKillExtendBattleState(t *testing.T) {
	now := time.Now().UnixMilli()
	ts := NewTankBehavior(tsTankID).(*ThachSanhBehavior)
	ctx := newThachSanhCtx()
	ts.OnSpawn(ctx)

	// 1. Space (338301): heal 25% MaxHP, 338302..338306 (10s), swap basic 0 -> 338311 preserving CD
	spRes := ts.OnUseSkill(ctx, 2, 0, 500, 500)
	if spRes.HealSelfMaxPct != 0.25 || len(spRes.Buffs) != 5 || len(spRes.SlotSwaps) != 1 ||
		spRes.SlotSwaps[0].SkillID != 338311 || !spRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected Space result: %+v", spRes)
	}

	bs := NewBattleState(180000)
	bs.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 680, 500)
	bs.AddMember(202, 5000, 2, 10000019, 820, 500)
	bs.AddSummonedNPC(9002, 20004, 960, 500, 4000, 4000, 152, 100, 2, 0, "")
	bs.NPCs[9002].Type = 4 // turret structure
	bs.IntroUntil = 0
	for _, bf := range spRes.Buffs {
		bs.ApplyBuff(bf, 101, now)
	}
	// Space 338302 (EffectType 52) blocks map ammo 105 spread!
	bs.States[101].MapAmmoTemplate = 105
	bs.States[101].MapAmmoRemaining = 3

	bSp := ts.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bSp.Fires) != 1 || bSp.Fires[0].Template != 338311 || !bSp.Fires[0].Piercing ||
		!bSp.Fires[0].ThroughWalls || bSp.Fires[0].StopAtWalls || bSp.Fires[0].PierceDecay != 0.75 || bSp.Fires[0].StructureDmgMult != 0.25 {
		t.Fatalf("expected 338311 piercing arrow (ThroughWalls, PierceDecay 0.75, StructureDmgMult 0.25), got %+v", bSp.Fires)
	}
	if imm, del, _ := bs.ConsumeMapAmmoShotEx(101, bSp.Fires[0], now); len(imm) != 0 || len(del) != 0 {
		t.Fatal("expected Space 338302 (EffectType 52) to suppress map spread/burst ammo 105/106")
	}

	// Verify PierceDecay 0.75 across Player (680) -> Player (820) -> Turret 9002 (960) -> through wall [1005..1025] -> Player (1060)
	bs.Walls = []WallRect{{Left: 1005, Top: 450, Right: 1025, Bottom: 550}}
	bs.AddMember(203, 5000, 2, 10000019, 1060, 500)
	bs.AddBullet(&BulletFlight{
		ID: 50, OwnerID: 101, Camp: 1, Template: 338311,
		StartX: 500, StartY: 500, DestX: 1100, DestY: 500,
		Speed: 1183, StartTime: now, LifeMS: 700, Power: 293, Pierce: 45,
		School: "physical", DamageMult: 1.5, Basic: true,
		Piercing: true, ThroughWalls: true, PierceDecay: 0.75, StructureDmgMult: 0.25,
	})
	positions := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 680, Y: 500}, 202: {X: 820, Y: 500}, 203: {X: 1060, Y: 500}}
	for tick := int64(20); tick <= 640; tick += 20 {
		bs.TickAt(now+tick, positions)
	}
	loss1 := 5000 - bs.States[201].HP
	loss2 := 5000 - bs.States[202].HP
	loss3 := 5000 - bs.States[203].HP
	lossTurret := 4000 - bs.NPCs[9002].HP
	if loss3 <= 0 || math.Abs(float64(loss3)-float64(loss1)*0.75*0.75*0.75) > 3 {
		t.Fatalf("expected 338311 ThroughWalls to pierce [1005..1025] and hit behind-wall 203 with 0.75^3 decay (~%.1f), got %d", float64(loss1)*0.75*0.75*0.75, loss3)
	}
	// Hit 1 (player 201, 338303 +25% atk): 293*1.25*1.5 * 300/383 ~= 430; Hit 2 (0.75x): ~323;
	// Hit 3 (Turret 9002, Armor 152, with 338303 +25% atk): 293*1.25*1.5 * 0.75^2 * 0.25 * 300/(300+152-45) = 56.95 -> 57!
	if loss1 <= 0 || loss2 <= 0 || math.Abs(float64(loss2)-float64(loss1)*0.75) > 3 {
		t.Fatalf("expected 0.75 PierceDecay on 2nd target, got loss1=%d loss2=%d", loss1, loss2)
	}
	expectedTurret := math.Round(293 * 1.25 * 1.5 * 0.75 * 0.75 * 0.25 * 300 / float64(300+152-45))
	if math.Abs(float64(lossTurret)-expectedTurret) > 2 {
		t.Fatalf("expected 0.25 StructureDmgMult + 338303 ATK on decayed turret hit (~%.0f), got %d", expectedTurret, lossTurret)
	}

	// Verify interleaved Player (620) -> NPC Turret (760) -> Player (900) decay in SAME long segment tick!
	bsMix := NewBattleState(180000)
	bsMix.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bsMix.AddMember(201, 5000, 2, 10000019, 620, 500)
	bsMix.AddSummonedNPC(9010, 20004, 760, 500, 4000, 4000, 128, 100, 2, 0, "")
	bsMix.NPCs[9010].Type = 4
	bsMix.AddMember(202, 5000, 2, 10000019, 900, 500)
	bsMix.IntroUntil = 0
	bsMix.AddBullet(&BulletFlight{
		ID: 55, OwnerID: 101, Camp: 1, Template: 338311,
		StartX: 500, StartY: 500, DestX: 1052, DestY: 500,
		Speed: 10000, StartTime: now, LifeMS: 500, Power: 293, Pierce: 45,
		School: "physical", DamageMult: 1.5, Basic: true,
		Piercing: true, ThroughWalls: true, PierceDecay: 0.75, StructureDmgMult: 0.25,
	})
	bsMix.TickAt(now+50, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 620, Y: 500}, 202: {X: 900, Y: 500}})
	mixLoss1 := 5000 - bsMix.States[201].HP
	mixLoss2 := 5000 - bsMix.States[202].HP
	// Player 202 is 3rd hit (after Player 201 and NPC 9010), so must take 0.75^2 = 0.5625x of Player 201!
	if math.Abs(float64(mixLoss2)-float64(mixLoss1)*0.75*0.75) > 3 {
		t.Fatalf("expected interleaved Player->NPC->Player 0.75^2 decay on 202 (~%.1f), got mixLoss1=%d mixLoss2=%d", float64(mixLoss1)*0.75*0.75, mixLoss1, mixLoss2)
	}

	// Verify 338412 (-0.5 CritDamage) -> 1.5x crit on NPC Turret AND 338405 (+25% Basic Lifesteal) heals from NPC Turret!
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338412, InstID: 338412, Stacks: 1}, 101, now+500)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338405, InstID: 338405, Stacks: 1, DurationMS: 5000}, 101, now+500)
	bs.States[101].HP = 1500
	hpTurCritPre := bs.NPCs[9002].HP
	bs.AddBullet(&BulletFlight{
		ID: 51, OwnerID: 101, Camp: 1, Template: 338100,
		StartX: 880, StartY: 500, DestX: 1000, DestY: 500,
		Speed: 1243, StartTime: now + 500, LifeMS: 500, Power: 293, Pierce: 45,
		School: "physical", DamageMult: 1.5, Basic: true, ForceCrit: true,
	})
	bs.TickAt(now+600, positions)
	critNPCLoss := hpTurCritPre - bs.NPCs[9002].HP
	// 293*1.25*1.5 * 1.5(crit) * 300/407 = 607 HP (whereas 2.0x would be ~810 HP!)
	if critNPCLoss < 580 || critNPCLoss > 635 {
		t.Fatalf("expected 338412 (1.5x crit) on NPC Turret (~607), got %d", critNPCLoss)
	}
	healedNPC := bs.States[101].HP - 1500
	if healedNPC < 140 || healedNPC > 165 {
		t.Fatalf("expected 338405 (+25%% basic lifesteal) to heal ~152 HP from NPC Turret, got %d", healedNPC)
	}

	// 2. Kill during Space -> extends 338302..338306 +5s, grants 338405/338406 (5s), resets R CD (slot 10)
	kRes := ts.OnKill(ctx, 201)
	if len(kRes.Buffs) < 8 || kRes.Buffs[1].DurationMS < 14000 ||
		len(kRes.Cooldowns) != 1 || kRes.Cooldowns[0].SlotNo != 10 || kRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected OnKill in Space to extend 338302..338306 (+5s -> ~15s) & reset slot 10 CD, got %+v", kRes)
	}

	// 3. Death clears Space & returns slot 0 back to 338100
	deadRes := ts.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true, PosX: 500, PosY: 500}, 201, 3000, true)
	if len(deadRes.SlotSwaps) != 1 || deadRes.SlotSwaps[0].SkillID != 338100 {
		t.Fatalf("expected Killed during Space to swap slot 0 back to 338100, got %+v", deadRes.SlotSwaps)
	}
}

func TestThachSanhRCleanseDashLiveEndAndBotAI(t *testing.T) {
	now := time.Now().UnixMilli()
	ts := NewTankBehavior(tsTankID).(*ThachSanhBehavior)
	ctx := newThachSanhCtx()
	ctx.DashWalls = []WallRect{{Left: 660, Top: 450, Right: 720, Bottom: 550}}
	ts.OnSpawn(ctx)

	// 1. R clips dash against wall (cannot blink through [660..720]), sets ImmuneMS 500, IsMoveLocked, RunEx stops at LIVE pos!
	rRes := ts.OnUseSkill(ctx, 10, 0, 900, 500)
	if !rRes.CleanseCC || rRes.ImmuneMS != 500 || !ts.IsMoveLocked(now) || len(rRes.Moves) != 1 || rRes.Moves[0].MoveType != 4 ||
		rRes.Moves[0].DestX >= 660 || len(rRes.Cooldowns) != 2 || rRes.Cooldowns[0].SlotNo != 1 || rRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("unexpected R roll result: %+v locked=%v", rRes, ts.IsMoveLocked(now))
	}
	// Verify 338103 grants all-school damage immunity in BattleState (schoolImmuneAll + CC immune)
	bsImm := NewBattleState(180000)
	bsImm.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bsImm.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338103, InstID: 338103, DurationMS: 500}, 101, now)
	if !IsSchoolImmuneLocked(bsImm.States[101], "physical", now+100) || !IsSchoolImmuneLocked(bsImm.States[101], "true", now+100) || !bsImm.IsCCImmune(101, now+100) {
		t.Fatal("expected 338103 to grant 500ms damage & CC immunity")
	}
	// Verify CanCastSlotUseInStun allows stun (30) while blocking exile (357402), stasis (367303), and skill/action seals (35, 66)
	bsImm.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 20001, InstID: 20001, DurationMS: 1000}, 201, now)
	if !bsImm.CanCastSlotUseInStun(101, 10, now+10) {
		t.Fatal("expected CanCastSlotUseInStun=true under regular stun 20001")
	}
	bsImm.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 357322, InstID: 357322, DurationMS: 1000}, 201, now) // EffectType 66 BanActions
	if bsImm.CanCastSlotUseInStun(101, 10, now+10) {
		t.Fatal("expected CanCastSlotUseInStun=false under BuffEffectBanActions 66")
	}
	if blocked := ts.OnUseSkill(ctx, 0, 0, 900, 500); blocked.HasEffects() {
		t.Fatal("expected slot 0 blocked while mid-roll")
	}
	endRoll := rRes.Delayed[0].RunEx(&DelayedContext{PosX: 615, PosY: 500})
	if ts.IsMoveLocked(now) || len(endRoll.Moves) != 1 || endRoll.Moves[0].MoveType != 5 ||
		endRoll.Moves[0].DestX != 615 || len(endRoll.Buffs) != 1 || !endRoll.Buffs[0].Remove || endRoll.Buffs[0].InstID != 338106 {
		t.Fatalf("expected R end RunEx at live (615,500) removing 338106, got %+v", endRoll)
	}

	// 2. Cleanse on 10000063 clears Aspect==-1 CC & speed slow (367321, 338202), preserves non-CC mark (357312)!
	bs := NewBattleState(180000)
	bs.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bs.AddMember(201, 4000, 2, 10000083, 700, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 20001, InstID: 20001, DurationMS: 2000}, 201, now)  // stun Aspect=-1 (EffType 30)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338202, InstID: 338202, DurationMS: 2000}, 201, now) // slow Aspect=-1
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 357312, InstID: 357312, DurationMS: 3000}, 201, now) // mark Aspect=-1 (EffType 49)
	removed := bs.Cleanse(101, now+10)
	if len(removed) != 2 || bs.HasActiveEffect(101, BuffEffectStun, now+10) || !bs.HasBuffFromCaster(101, 357312, 201, now+10) {
		t.Fatalf("expected 10000063 Cleanse to clear stun+slow while keeping non-CC mark 357312, removed=%+v", removed)
	}

	// 3. Death cancels queued R RunEx via spawnGen
	rRes2 := ts.OnUseSkill(ctx, 10, 0, 100, 500)
	ts.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true, PosX: 480, PosY: 500}, 201, 5000, true)
	if stale := rRes2.Delayed[0].RunEx(&DelayedContext{PosX: 300, PosY: 500}); stale.HasEffects() {
		t.Fatalf("expected killed ThachSanh to cancel pending roll RunEx, got %+v", stale)
	}

	// 4. Bot AI: under stun (367321), support casts R (slot 10) cleanse-roll away from enemy; suppressed during 338106 roll
	bsBot := NewBattleState(180000)
	bsBot.AddMember(101, 2336, 1, tsTankID, 500, 500)
	bsBot.AddMember(201, 4000, 2, 10000019, 680, 500)
	bsBot.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 20001, InstID: 20001, DurationMS: 2000}, 201, now)
	posBot := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 680, Y: 500}}
	kc := &botKitCtx{
		bs: bsBot, positions: posBot, botID: 101, bot: bsBot.States[101], cfg: GetTankConfig(tsTankID),
		bpos: posBot[101], targetID: 201, targetX: 680, targetY: 500, dist: 180, hpRatio: 0.80, nowMS: now,
	}
	actSup, okSup := chooseBotSupportAction(kc)
	if !okSup || actSup.SlotNo != 10 || actSup.DestX >= 500 {
		t.Fatalf("expected stunned ThachSanh bot to cast R cleanse-roll away from enemy, got ok=%v act=%+v", okSup, actSup)
	}
	// While 338106 roll active, bot must NOT act
	bsBot.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 338106, InstID: 338106, DurationMS: 1000}, 101, now)
	if actRoll, okRoll := chooseBotSupportAction(kc); okRoll {
		t.Fatalf("expected bot support skipped during 338106 roll, got %+v", actRoll)
	}
	if actCombRoll, okCombRoll := chooseBotCombatAction(kc); okCombRoll {
		t.Fatalf("expected bot combat skipped during 338106 roll, got %+v", actCombRoll)
	}
}
