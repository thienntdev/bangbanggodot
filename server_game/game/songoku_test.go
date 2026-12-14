package game

import (
	"math"
	"path/filepath"
	"testing"
)

func newSongokuTestCtx(actors ...ActorPosSnapshot) *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1019,
		TankID:  10000042,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(10000042),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors:  actors,
	}
}

func TestSongokuRegistrationConfigAndSkillSlots(t *testing.T) {
	beh := NewTankBehavior(10000042)
	if _, ok := beh.(*SongokuBehavior); !ok {
		t.Fatalf("expected *SongokuBehavior for 10000042, got %T", beh)
	}
	skills := GetTankSkills(10000042)
	if skills != [4]uint32{316201, 316301, 0, 316101} {
		t.Fatalf("expected Songoku slots {316201, 316301, 0, 316101} with active R on slot 10, got %v", skills)
	}
	cfg := GetTankConfig(10000042)
	if cfg == nil {
		t.Fatal("missing tank config for 10000042")
	}
	if cfg.Combat.EnergyAtk != 247 || cfg.Combat.EnergyPen != 38 || cfg.HP != 3203 {
		t.Fatalf("unexpected Songoku stats: %+v", cfg)
	}
	if base := GetTankBaseStats(10000042); base == nil || base.Range != 436 {
		t.Fatalf("expected TankStats[10000042].Range=436, got %+v", base)
	}
	if st, ok := GetSkillTemplate(316100); !ok || st.FlyRange != 436 || st.LifeTime != 780 {
		t.Fatalf("expected SkillTemplate[316100] FlyRange=436 LifeTime=780, got %+v (ok=%v)", st, ok)
	}
	if st, ok := GetSkillTemplate(316101); !ok || st.CoolTime != 9000 {
		t.Fatalf("expected SkillTemplate[316101].CoolTime=9000, got %+v (ok=%v)", st, ok)
	}
	if st, ok := GetSkillTemplate(316201); !ok || st.CoolTime != 6700 {
		t.Fatalf("expected SkillTemplate[316201].CoolTime=6700, got %+v (ok=%v)", st, ok)
	}
	if st, ok := GetSkillTemplate(316302); !ok || st.Range != 1062 {
		t.Fatalf("expected SkillTemplate[316302].Range=1062, got %+v (ok=%v)", st, ok)
	}
}

func TestSongokuPassiveDamageReductionThresholds(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(1019, 3203, 1, 10000042, 500, 500)
	bs.AddMember(2001, 3000, 2, 10000019, 650, 500)
	now := int64(10000)

	cases := []struct {
		hp     int32
		wantDR float64
	}{
		{3203, 0.00},
		{2562, 0.05}, // <= 80%
		{1921, 0.10}, // <= 60%
		{1281, 0.15}, // <= 40%
		{640, 0.20},  // <= 20%
	}
	for _, tc := range cases {
		bs.States[1019].HP = tc.hp
		reds, _ := DamageModifiersLocked(bs.States[1019], false, now)
		got := 0.0
		if len(reds) > 0 {
			got = reds[0]
		}
		if math.Abs(got-tc.wantDR) > 1e-6 {
			t.Fatalf("at HP=%d/%d expected passive DR %.2f, got %v", tc.hp, bs.States[1019].MaxHP, tc.wantDR, reds)
		}
	}

	// Verify passive DR actually reduces HP lost through BattleState.ApplyAreaHit AND survives StripEnemyDefenses
	positions := map[uint32]*MemberPos{
		1019: {X: 500, Y: 500},
		2001: {X: 650, Y: 500},
	}
	bs.States[1019].HP = 3203
	bs.ApplyAreaHit(2001, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100,
		RawOverride: 500, School: "energy", StripEnemyDefenses: true,
	}, positions, now)
	lossAtFull := 3203 - bs.States[1019].HP

	bs.States[1019].HP = 640 // <= 20% => 20% DR, raw 500 after StripEnemyDefenses still reduced by 20%
	bs.ApplyAreaHit(2001, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100,
		RawOverride: 500, School: "energy", StripEnemyDefenses: true,
	}, positions, now+100)
	lossAtLow := 640 - bs.States[1019].HP
	if lossAtLow >= lossAtFull {
		t.Fatalf("expected <=20%% HP passive DR to lower damage below full-HP hit: full=%d low=%d", lossAtFull, lossAtLow)
	}
	expectedRatio := float64(lossAtLow) / float64(lossAtFull)
	if math.Abs(expectedRatio-0.80) > 0.02 {
		t.Fatalf("expected ~0.80 damage ratio (20%% DR), got %.3f (full=%d low=%d)", expectedRatio, lossAtFull, lossAtLow)
	}
}

func TestSongokuSkillEChargesDashDualRootConePushSlowAndFreeze(t *testing.T) {
	now := int64(50000)
	beh := NewTankBehavior(10000042).(*SongokuBehavior)
	beh.nowFn = func() int64 { return now }

	enemy := ActorPosSnapshot{ID: 2002, TankID: 10000019, Camp: 2, X: 700, Y: 500, HP: 3000, MaxHP: 3000, Alive: true}
	ctx := newSongokuTestCtx(enemy)
	ctx.TargetGen = func(id uint32) uint32 { return 1 }
	beh.OnSpawn(ctx)

	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Cooldowns) != 1 || spRes.Cooldowns[0].SlotNo != 1 || !spRes.Cooldowns[0].HasCount || spRes.Cooldowns[0].Count != 2 {
		t.Fatalf("expected initial E 2 charges on spawn, got %+v", spRes.Cooldowns)
	}

	// Cast E #1 toward enemy 2002 at (700, 500): dashes from 500 to ~652 (dist 152 => travel ~84ms), then 360ms dual root, then cone punch
	e1 := beh.OnUseSkill(ctx, 1, 2002, 700, 500)
	if !e1.BypassCooldown || !e1.BypassMPCost || len(e1.Moves) != 1 || e1.Moves[0].MoveType != 3 {
		t.Fatalf("unexpected E #1 cast: %+v", e1)
	}
	if len(e1.Cooldowns) != 1 || e1.Cooldowns[0].Count != 1 || e1.Cooldowns[0].CooldownMS != 1500 {
		t.Fatalf("expected E #1 CD count=1 with 1500ms gap, got %+v", e1.Cooldowns)
	}
	landX, landY := e1.Moves[0].DestX, e1.Moves[0].DestY

	// During dash + 360ms windup, MoveLockable must lock manual moves and E #2 must be blocked by busy/gap
	if !beh.IsMoveLocked(now + 40) {
		t.Fatal("expected IsMoveLocked true during E dash/root windup")
	}
	now += 90
	ctx.PosX, ctx.PosY = landX, landY
	rootTick := beh.OnTick(ctx, now)
	var selfRoot, targetRoot bool
	for _, b := range rootTick.Buffs {
		if b.TemplateID == gokuBuffERootSelf && b.TargetID == ctx.ActorID && b.DurationMS == 360 {
			selfRoot = true
		}
		if b.TemplateID == gokuBuffERootTarget && b.TargetID == 2002 && b.DurationMS == 360 {
			targetRoot = true
		}
	}
	if !selfRoot || !targetRoot {
		t.Fatalf("expected 360ms dual root (316102 self + 316103 target) on arrival, got %+v", rootTick.Buffs)
	}

	// Before 360ms finishes, still move-locked and E gap blocks E #2
	now += 200
	if !beh.IsMoveLocked(now) {
		t.Fatal("expected IsMoveLocked true mid-360ms root")
	}
	if blocked := beh.OnUseSkill(ctx, 1, 2002, 700, 500); blocked.HasEffects() {
		t.Fatalf("expected E #2 blocked during root/gap, got %+v", blocked)
	}

	// Complete 360ms root -> fires 160% Energy cone + 72px push + 500ms -50% slow (316319)
	now += 200
	punchTick := beh.OnTick(ctx, now)
	if len(punchTick.AreaHits) != 1 {
		t.Fatalf("expected E cone AreaHit at root completion, got %+v", punchTick)
	}
	cone := punchTick.AreaHits[0]
	if cone.Shape != "cone" || cone.Radius != 216 || cone.AngleDeg != 120 || cone.DamageMult != 1.60 || cone.School != "energy" || !cone.PushTargets || cone.PushDist != 72 || len(cone.OnHitBuffs) != 1 || cone.OnHitBuffs[0] != gokuBuffESlow {
		t.Fatalf("unexpected E cone AreaHit params: %+v", cone)
	}

	// Freeze cooldowns via NoelBox (CooldownFreezeBehavior) across +10s
	snap := beh.SnapshotCooldowns(now)
	now += 10000
	restored := beh.RestoreCooldowns(snap, now)
	if len(restored) == 0 || restored[0].Count != 1 {
		t.Fatalf("expected E charge timer frozen at Count=1 across NoelBox, got %+v", restored)
	}

	// After remaining gap (now + 1100ms), E #2 succeeds -> Count=0, CD until nextCharge
	now += 1200
	e2 := beh.OnUseSkill(ctx, 1, 0, 900, 500) // point-targeted E (TARGET_OR_POINT)
	if len(e2.Cooldowns) != 1 || e2.Cooldowns[0].Count != 0 || e2.Cooldowns[0].CooldownMS == 0 {
		t.Fatalf("expected point-targeted E #2 to consume last charge and go on CD, got %+v", e2.Cooldowns)
	}

	// Verify stun interrupts active E before punch
	now += 7000
	ctx.Actors[0].X, ctx.Actors[0].Y = 0, 0
	beh.OnTick(ctx, now) // recharge E
	e3 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e3.Moves) == 0 && len(e3.Buffs) == 0 {
		t.Fatalf("expected E #3 ready after recharge, got %+v", e3)
	}
	ctrl := beh.OnControl(ctx, 9999, gokuBuffRWallStun)
	if len(ctrl.Buffs) != 1 || !ctrl.Buffs[0].Remove || ctrl.Buffs[0].TemplateID != gokuBuffERootSelf {
		t.Fatalf("expected stun to cancel pending E windup & clear self root, got %+v", ctrl)
	}
	now += 500
	afterCancel := beh.OnTick(ctx, now)
	if len(afterCancel.AreaHits) != 0 {
		t.Fatalf("expected cancelled E NOT to punch later, got %+v", afterCancel.AreaHits)
	}
}

func TestSongokuSpaceTransformImmunityPushRResetAndDelayed19sCD(t *testing.T) {
	now := int64(10000)
	beh := NewTankBehavior(10000042).(*SongokuBehavior)
	beh.nowFn = func() int64 { return now }
	ctx := newSongokuTestCtx(ActorPosSnapshot{ID: 2002, Camp: 2, X: 600, Y: 500, Alive: true})
	ctx.TargetGen = func(uint32) uint32 { return 1 }
	beh.OnSpawn(ctx)

	// Put R (slot 10) on cooldown first
	rCast := beh.OnUseSkill(ctx, 10, 2002, 600, 500)
	if len(rCast.Cooldowns) != 1 || rCast.Cooldowns[0].SlotNo != 10 || rCast.Cooldowns[0].CooldownMS != 9000 {
		t.Fatalf("expected R 9000ms CD on slot 10, got %+v", rCast.Cooldowns)
	}
	beh.OnControl(ctx, 9999, gokuBuffRWallStun) // cancel channel cleanly

	// Space 1 (316301): 1s Invincible, push nearby (NoDamage), +20% MS (316311 8s) & 316318 scale, reset R CD, swap Space -> 316302 (0ms CD)
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if sp.ImmuneMS != 1000 {
		t.Fatalf("expected 1000ms Invincibility on Space 1, got ImmuneMS=%d", sp.ImmuneMS)
	}
	if len(sp.AreaHits) != 1 || !sp.AreaHits[0].NoDamage || !sp.AreaHits[0].PushTargets || !sp.AreaHits[0].PushRadial || sp.AreaHits[0].PushDist != 144 {
		t.Fatalf("unexpected Space 1 NoDamage radial push: %+v", sp.AreaHits)
	}
	if len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SlotNo != 2 || sp.SlotSwaps[0].SkillID != 316302 || sp.SlotSwaps[0].CooldownMS != 0 {
		t.Fatalf("expected Space 1 swap -> 316302 with 0ms CD, got %+v", sp.SlotSwaps)
	}
	var rReset bool
	for _, cd := range sp.Cooldowns {
		if cd.SlotNo == 10 && cd.CooldownMS == 0 && cd.ClearCooldown {
			rReset = true
		}
		if cd.SlotNo == 2 {
			t.Fatalf("Space 19s CD must NOT start on transform, got %+v", sp.Cooldowns)
		}
	}
	if !rReset {
		t.Fatalf("expected Space 1 to immediately reset R cooldown, got %+v", sp.Cooldowns)
	}

	// Expire 8000ms Saiyan form naturally -> reverts to 316301 & starts 19000ms CD (scaled by 20% CDR => 15200ms swap wire, 19000ms CooldownEvent)
	ctx.CDRPct = 0.20
	now += 8000
	exp := beh.OnTick(ctx, now)
	if len(exp.SlotSwaps) != 1 || exp.SlotSwaps[0].SkillID != 316301 || exp.SlotSwaps[0].CooldownMS != 15200 {
		t.Fatalf("expected 8s expiry to revert 316301 with CDR-scaled 15200ms CD, got %+v", exp.SlotSwaps)
	}
	if len(exp.Cooldowns) != 1 || exp.Cooldowns[0].SlotNo != 2 || exp.Cooldowns[0].CooldownMS != 19000 {
		t.Fatalf("expected CooldownEvent 19000ms for slot 2 on form end, got %+v", exp.Cooldowns)
	}
	// Space cannot recast during 19s cooldown
	now += 1000
	if again := beh.OnUseSkill(ctx, 2, 0, 500, 500); again.HasEffects() {
		t.Fatalf("expected Space blocked while on 19s cooldown, got %+v", again)
	}
}

func TestSongokuKamehameha8Ticks360PctCCImmunityKillHealAndNoRefund(t *testing.T) {
	now := int64(20000)
	beh := NewTankBehavior(10000042).(*SongokuBehavior)
	beh.nowFn = func() int64 { return now }
	ctx := newSongokuTestCtx()
	beh.OnSpawn(ctx)

	sp1 := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp1.SlotSwaps) != 1 {
		t.Fatalf("expected Space 1 transform: %+v", sp1)
	}

	// Cast Kamehameha near end of 8s form (+7500ms) -> channel extends cleanly for full 1500ms
	now += 7500
	kame := beh.OnUseSkill(ctx, 2, 0, 1200, 500)
	if len(kame.Fires) != 1 || kame.Fires[0].Template != 316302 || !kame.Fires[0].SkipCollision {
		t.Fatalf("expected visual 316302 beam FireEvent, got %+v", kame.Fires)
	}
	var hasUnstop bool
	for _, b := range kame.Buffs {
		if b.TemplateID == gokuBuffKameCharge && b.DurationMS == 1500 {
			hasUnstop = true
		}
	}
	if !hasUnstop {
		t.Fatalf("expected 316312 (Unstoppable/goku_charge) 1500ms buff on Kamehameha cast, got %+v", kame.Buffs)
	}
	if len(kame.AreaHits) != 1 || kame.AreaHits[0].Shape != "rect" || kame.AreaHits[0].Radius != 1062 || kame.AreaHits[0].HalfWidth != 60 || kame.AreaHits[0].DamageMult != 0.45 {
		t.Fatalf("unexpected Kamehameha tick #1 AoE: %+v", kame.AreaHits)
	}

	// Stun attempt must NOT interrupt Kamehameha channel
	if ctrl := beh.OnControl(ctx, 9999, gokuBuffRWallStun); ctrl.HasEffects() {
		t.Fatalf("expected Kamehameha Bảo Hộ Ngắt Chiêu NOT interrupted by stun, got %+v", ctrl)
	}

	// Verify all 8 ticks sum to 3.60x and OnTargetHitResult heals 20% of actual damage dealt upon kill
	allHits := []AreaHitEvent{kame.AreaHits[0]}
	now += 1500
	doneTick := beh.OnTick(ctx, now)
	allHits = append(allHits, doneTick.AreaHits...)
	if len(allHits) != 8 {
		t.Fatalf("expected 8 Kamehameha ticks (0..1400ms every 200ms), got %d", len(allHits))
	}
	totalMult := 0.0
	for _, h := range allHits {
		totalMult += h.DamageMult
	}
	if math.Abs(totalMult-3.60) > 1e-6 {
		t.Fatalf("expected total Kamehameha multiplier 3.60 (360%%), got %.4f", totalMult)
	}
	// Simulate 600 + 400 = 1000 actual damage dealt -> kill on final tick heals 20% = 200 HP!
	h1 := allHits[0].OnTargetHitResult([]AreaTargetOutcome{{TargetID: 2002, TargetGen: 1, ActualDmg: 600, Killed: false}})
	if h1.HealSelfFlat != 0 {
		t.Fatalf("expected 0 heal on non-lethal Kamehameha tick, got %d", h1.HealSelfFlat)
	}
	hKill := allHits[7].OnTargetHitResult([]AreaTargetOutcome{{TargetID: 2002, TargetGen: 1, ActualDmg: 400, Killed: true}})
	if hKill.HealSelfFlat != 200 {
		t.Fatalf("expected 200 HP heal (20%% of 1000 actual Kamehameha dmg) on kill even on final tick, got %d", hKill.HealSelfFlat)
	}
	// Completed channel immediately reverts to normal form with full 19000ms CD (no refund!)
	if len(doneTick.SlotSwaps) != 1 || doneTick.SlotSwaps[0].SkillID != 316301 || doneTick.SlotSwaps[0].CooldownMS != 19000 {
		t.Fatalf("expected immediate revert to 316301 with full 19000ms CD on Kamehameha end, got %+v", doneTick.SlotSwaps)
	}
}

func TestSongokuRLongNormalThrowWallSlamAndSaiyanUntargetableFlurry(t *testing.T) {
	now := int64(30000)
	beh := NewTankBehavior(10000042).(*SongokuBehavior)
	beh.nowFn = func() int64 { return now }

	enemy := ActorPosSnapshot{ID: 2002, TankID: 10000019, Camp: 2, X: 700, Y: 500, HP: 3000, MaxHP: 3000, Alive: true}
	ctx := newSongokuTestCtx(enemy)
	ctx.TargetGen = func(uint32) uint32 { return 1 }
	ctx.Walls = []WallRect{{Left: 820, Top: 400, Right: 900, Bottom: 600}}
	ctx.DashWalls = ctx.Walls
	beh.OnSpawn(ctx)

	// Out-of-range enemy (> 468px) or empty cast must be rejected
	if bad := beh.OnUseSkill(ctx, 10, 0, 500, 500); bad.HasEffects() {
		t.Fatalf("expected R with no target nearby rejected, got %+v", bad)
	}
	// Normal R cast: dashes to target + channels 250ms
	rNorm := beh.OnUseSkill(ctx, 10, 2002, 700, 500)
	if len(rNorm.Cooldowns) != 1 || rNorm.Cooldowns[0].CooldownMS != 9000 || rNorm.Cooldowns[0].SlotNo != 10 {
		t.Fatalf("expected 9000ms CD on R slot 10, got %+v", rNorm.Cooldowns)
	}
	if len(rNorm.Moves) != 1 || rNorm.Moves[0].MoveType != 3 {
		t.Fatalf("expected approach move on R normal, got %+v", rNorm.Moves)
	}
	// C514 cursor update steers throw direction toward +X into wall at X=820
	beh.UpdateCursorAim(950, 500)

	// Finish dash (~84ms) + 250ms channel
	now += 350
	ctx.PosX, ctx.PosY = rNorm.Moves[0].DestX, rNorm.Moves[0].DestY
	throwRes := beh.OnTick(ctx, now)
	if len(throwRes.AreaHits) != 1 || throwRes.AreaHits[0].DamageMult != 1.80 || !throwRes.AreaHits[0].PushTargets || throwRes.AreaHits[0].OnHitBuffs[0] != gokuBuffRShred {
		t.Fatalf("expected R normal throw 1.80x + shred 316104 + push, got %+v", throwRes.AreaHits)
	}
	if len(throwRes.Delayed) != 1 {
		t.Fatalf("expected terrain wall-slam Delayed action when thrown into wall X=820, got %+v", throwRes.Delayed)
	}
	slamRes := throwRes.Delayed[0].RunEx(&DelayedContext{TargetGen: ctx.TargetGen})
	if len(slamRes.AreaHits) != 1 || slamRes.AreaHits[0].DamageMult != 0.60 || slamRes.AreaHits[0].OnHitBuffs[0] != gokuBuffRWallStun {
		t.Fatalf("expected wall-slam +0.60x energy + 750ms stun 316328, got %+v", slamRes.AreaHits)
	}

	// Activate Space 1 -> resets R cooldown immediately, then cast Saiyan R
	sp := beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	if len(sp.Cooldowns) == 0 || !sp.Cooldowns[0].ClearCooldown {
		t.Fatalf("expected Space 1 to clear R CD: %+v", sp.Cooldowns)
	}
	rSaiyan := beh.OnUseSkill(ctx, 10, 2002, 700, 500)
	if len(rSaiyan.AreaHits) != 1 || rSaiyan.AreaHits[0].DamageMult != 0.60 {
		t.Fatalf("expected Saiyan R strike #1 0.60x, got %+v", rSaiyan.AreaHits)
	}
	var hasUntarg, hasSelfBan, hasTargetSlow, hasTargetSil bool
	for _, b := range rSaiyan.Buffs {
		switch b.TemplateID {
		case gokuBuffRUntarg:
			hasUntarg = b.TargetID == ctx.ActorID && b.DurationMS == 1000
		case gokuBuffSelfSkillBn:
			hasSelfBan = b.TargetID == ctx.ActorID && b.DurationMS == 1000
		case gokuBuffRSlow:
			hasTargetSlow = b.TargetID == 2002 && b.DurationMS == 1000
		case gokuBuffRSilence:
			hasTargetSil = b.TargetID == 2002 && b.DurationMS == 1000
		}
	}
	if !hasUntarg || !hasSelfBan || !hasTargetSlow || !hasTargetSil {
		t.Fatalf("expected untargetable (316107), self skill ban (316330), target slow (316329), target silence (316106), got %+v", rSaiyan.Buffs)
	}
	if blocked := beh.OnUseSkill(ctx, 2, 0, 900, 500); blocked.HasEffects() {
		t.Fatalf("expected other skills blocked while in Saiyan R flurry, got %+v", blocked)
	}

	totalSaiyanMult := rSaiyan.AreaHits[0].DamageMult
	for step := 1; step <= 4; step++ {
		now += 250
		tRes := beh.OnTick(ctx, now)
		for _, ah := range tRes.AreaHits {
			totalSaiyanMult += ah.DamageMult
		}
	}
	if math.Abs(totalSaiyanMult-2.40) > 1e-6 {
		t.Fatalf("expected total 1s Saiyan R flurry 2.40x (240%%), got %.4f", totalSaiyanMult)
	}

	// Late Saiyan R cast near 8s expiry (at +7500ms) must finish all 4 strikes before form reverts
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	now += 7500
	lateR := beh.OnUseSkill(ctx, 10, 2002, 700, 500)
	if len(lateR.AreaHits) != 1 {
		t.Fatalf("expected late Saiyan R to start flurry, got %+v", lateR)
	}
	now += 600 // +8100ms total: past original 8000ms, still inside 1000ms flurry -> must NOT exit form yet!
	midLate := beh.OnTick(ctx, now)
	if len(midLate.SlotSwaps) != 0 {
		t.Fatalf("expected form NOT to exit while late Saiyan R flurry is mid-channel, got %+v", midLate.SlotSwaps)
	}
	now += 500 // +8600ms total: flurry complete -> cleanly revert form & start Space CD
	doneLate := beh.OnTick(ctx, now)
	if len(doneLate.SlotSwaps) != 1 || doneLate.SlotSwaps[0].SkillID != gokuSkillSpace {
		t.Fatalf("expected form to revert cleanly once late Saiyan R flurry finishes, got %+v", doneLate.SlotSwaps)
	}
}

func TestSongokuBotRotation(t *testing.T) {
	now := int64(40000)
	bs := NewBattleState(180000)
	bs.AddMember(101, 3203, 1, 10000042, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 760, 500)

	kc := &botKitCtx{
		bs:       bs,
		botID:    101,
		bot:      bs.States[101],
		cfg:      GetTankConfig(10000042),
		bpos:     &MemberPos{X: 500, Y: 500},
		targetID: 201,
		targetX:  760,
		targetY:  500,
		dist:     260,
		hpRatio:  1.0,
		targetHP: 0.9,
		nowMS:    now,
	}
	act, ok := chooseBotCombatAction(kc)
	if !ok || act.SlotNo != 2 {
		t.Fatalf("expected normal Goku bot near enemy (260px) to transform via Space (slot 2), got ok=%v act=%+v", ok, act)
	}

	// While in Super Saiyan (316311 active), prefer Saiyan R (slot 10) in close combat (<=432px) then Kamehameha (slot 2) at range
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: gokuBuffSaiyanAura, InstID: gokuBuffSaiyanAura, DurationMS: 8000}, 101, now)
	actSaiyanClose, okClose := chooseBotCombatAction(kc)
	if !okClose || actSaiyanClose.SlotNo != 10 {
		t.Fatalf("expected Super Saiyan close bot to prioritize R flurry (slot 10), got ok=%v act=%+v", okClose, actSaiyanClose)
	}

	kc.dist = 820
	kc.targetX = 1320
	bs.SetSlotCooldownExact(101, 1, 5000, now)
	bs.SetSlotCooldownExact(101, 10, 5000, now)
	actKame, okKame := chooseBotCombatAction(kc)
	if !okKame || actKame.SlotNo != 2 {
		t.Fatalf("expected Super Saiyan bot at 820px to fire Kamehameha (slot 2), got ok=%v act=%+v", okKame, actKame)
	}
}

func TestSongokuGateDFixesEdgeCasesAndUpgradedRange(t *testing.T) {
	// 1. E point-cast <= 432px pointing West/North must punch along dash vector (NOT East +X fallback)
	now := int64(50000)
	beh := NewTankBehavior(10000042).(*SongokuBehavior)
	beh.nowFn = func() int64 { return now }
	ctx := newSongokuTestCtx()
	beh.OnSpawn(ctx)

	eWest := beh.OnUseSkill(ctx, 1, 0, 300, 350) // dx=-200, dy=-150 (dist=250 <= 432)
	if len(eWest.Moves) != 1 || eWest.Moves[0].DestX != 300 || eWest.Moves[0].DestY != 350 {
		t.Fatalf("expected point-cast E dash to (300,350), got %+v", eWest.Moves)
	}
	now += 600
	ctx.PosX, ctx.PosY = 300, 350
	punchWest := beh.OnTick(ctx, now)
	if len(punchWest.AreaHits) != 1 || punchWest.AreaHits[0].DestX >= punchWest.AreaHits[0].StartX || punchWest.AreaHits[0].DestY >= punchWest.AreaHits[0].StartY {
		t.Fatalf("expected West/North E cone Dest < Start (300,350), got %+v", punchWest.AreaHits)
	}

	// 2. Late Saiyan R & Kamehameha extending past 8000ms must also refresh 316311 & 316318 buffs
	now += 2000
	beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	now += 7500
	enemy := ActorPosSnapshot{ID: 2002, TankID: 10000019, Camp: 2, X: 450, Y: 350, HP: 3000, MaxHP: 3000, Alive: true}
	ctx.Actors = []ActorPosSnapshot{enemy}
	lateR := beh.OnUseSkill(ctx, 10, 2002, 450, 350)
	var extAura, extScale bool
	for _, b := range lateR.Buffs {
		if b.TemplateID == gokuBuffSaiyanAura && b.DurationMS == 1000 {
			extAura = true
		}
		if b.TemplateID == gokuBuffSaiyanScale && b.DurationMS == 1000 {
			extScale = true
		}
	}
	if !extAura || !extScale {
		t.Fatalf("expected late Saiyan R to extend 316311 & 316318 to form end, got buffs=%+v", lateR.Buffs)
	}
	now += 1100
	beh.OnTick(ctx, now) // exits form cleanly

	// 3. R called when formActive && now >= formEndMS BEFORE OnTick:
	//    - When R is on CD (SlotOnCD=true), must NOT clear formActive prematurely (let OnTick clean up cleanly);
	//    - When R is ready (SlotOnCD=false), must clean expired form & cast Normal R (not Saiyan flurry).
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	now += 8100 // expired BEFORE OnTick runs
	ctx.SlotOnCD = true
	if blockedPostExp := beh.OnUseSkill(ctx, 10, 2002, 450, 350); blockedPostExp.HasEffects() {
		t.Fatalf("expected SlotOnCD=true post-8s to return empty without clearing formActive, got %+v", blockedPostExp)
	}
	ctx.SlotOnCD = false
	rAfterExp := beh.OnUseSkill(ctx, 10, 2002, 450, 350)
	if len(rAfterExp.SlotSwaps) != 1 || rAfterExp.SlotSwaps[0].SkillID != gokuSkillSpace {
		t.Fatalf("expected expired-form cleanup Swap->316301 when R is cast post-8s, got %+v", rAfterExp.SlotSwaps)
	}
	if len(rAfterExp.Moves) != 1 || rAfterExp.Moves[0].MoveType != 3 || len(rAfterExp.AreaHits) != 0 {
		t.Fatalf("expected Normal R approach move (not immediate Saiyan flurry AoE) after form expiry, got moves=%+v hits=%+v", rAfterExp.Moves, rAfterExp.AreaHits)
	}

	// Space called post-8s before OnTick must return endRes cleanly instead of dropping it
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	now += 8100
	spExp := beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	if len(spExp.SlotSwaps) != 1 || spExp.SlotSwaps[0].SkillID != gokuSkillSpace || len(spExp.Cooldowns) != 1 || spExp.Cooldowns[0].CooldownMS != 19000 {
		t.Fatalf("expected late Space cast after 8s expiry to return revert swap + 19000ms CD, got %+v", spExp)
	}

	// 4. Late Kamehameha extends 316311 & 316318 by 1500ms
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	now += 7500
	kExt := beh.OnUseSkill(ctx, 2, 0, 700, 350)
	var kAura, kScale bool
	for _, b := range kExt.Buffs {
		if b.TemplateID == gokuBuffSaiyanAura && b.DurationMS == 1500 {
			kAura = true
		}
		if b.TemplateID == gokuBuffSaiyanScale && b.DurationMS == 1500 {
			kScale = true
		}
	}
	if !kAura || !kScale {
		t.Fatalf("expected late Kamehameha to extend 316311 & 316318 for 1500ms, got %+v", kExt.Buffs)
	}

	// 5. findLiveGokuTarget Player !Untargetable + OnControl(0) displacement interrupt
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	ctx.Actors = []ActorPosSnapshot{{ID: 2002, TankID: 10000019, Camp: 2, X: 450, Y: 350, HP: 3000, MaxHP: 3000, Alive: true}}
	beh.OnUseSkill(ctx, 1, 2002, 450, 350)
	ctx.Actors[0].Untargetable = true // target turns untargetable mid-E dash
	now += 150
	arrUntarg := beh.OnTick(ctx, now)
	for _, b := range arrUntarg.Buffs {
		if b.TargetID == 2002 && b.TemplateID == gokuBuffERootTarget {
			t.Fatalf("expected untargetable player 2002 NOT to receive E dual root 316103, got %+v", arrUntarg.Buffs)
		}
	}
	// Displacement interrupt (templateID=0) cancels pending E & clears self root
	ctrlDisp := beh.OnControl(ctx, 2002, 0)
	if len(ctrlDisp.Buffs) != 1 || !ctrlDisp.Buffs[0].Remove || ctrlDisp.Buffs[0].TemplateID != gokuBuffERootSelf {
		t.Fatalf("expected OnControl(0) displacement to cancel E windup & remove self root, got %+v", ctrlDisp)
	}

	// R Normal aborted if target becomes untargetable OR displacement occurs during 0.25s channel
	now += 1000
	ctx.Actors[0].Untargetable = false
	beh.OnUseSkill(ctx, 10, 2002, 450, 350)
	ctrlRDisp := beh.OnControl(ctx, 2002, 0)
	_ = ctrlRDisp
	now += 500
	if afterDisp := beh.OnTick(ctx, now); len(afterDisp.AreaHits) != 0 {
		t.Fatalf("expected OnControl(0) displacement to cancel Normal R channel before throw, got %+v", afterDisp.AreaHits)
	}

	// Saiyan R flurry stops if player target goes Untargetable mid-flurry
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	beh.OnUseSkill(ctx, 2, 0, ctx.PosX, ctx.PosY)
	beh.OnUseSkill(ctx, 10, 2002, 450, 350)
	ctx.Actors[0].Untargetable = true
	now += 350
	stopFlurry := beh.OnTick(ctx, now)
	if len(stopFlurry.AreaHits) != 0 || len(stopFlurry.Buffs) == 0 {
		t.Fatalf("expected Saiyan R flurry to abort cleanly when player turns Untargetable, got %+v", stopFlurry)
	}

	// 6. Wall-slam DelayedAction works for live NPC targets & skips dead NPCs
	beh.OnSpawn(&ActorContext{ActorID: 1019, TankID: 10000042, Camp: 1, RoundReset: true})
	now += 1000
	ctx.PosX, ctx.PosY = 500, 500
	ctx.Actors = nil
	ctx.NPCs = []ActorPosSnapshot{{ID: 9002, Camp: 2, X: 700, Y: 500, HP: 1500, MaxHP: 1500, Alive: true, IsCombatTarget: true}}
	ctx.Walls = []WallRect{{Left: 820, Top: 400, Right: 900, Bottom: 600}}
	ctx.DashWalls = ctx.Walls
	rNPC := beh.OnUseSkill(ctx, 10, 9002, 700, 500)
	if len(rNPC.Moves) != 1 {
		t.Fatalf("expected Normal R vs NPC 9002, got %+v", rNPC)
	}
	now += 400
	ctx.PosX, ctx.PosY = rNPC.Moves[0].DestX, rNPC.Moves[0].DestY
	throwNPC := beh.OnTick(ctx, now)
	if len(throwNPC.Delayed) != 1 {
		t.Fatalf("expected wall-slam Delayed for NPC into wall X=820, got %+v", throwNPC.Delayed)
	}
	if aliveNPCSlam := throwNPC.Delayed[0].RunEx(&DelayedContext{NPCs: ctx.NPCs}); len(aliveNPCSlam.AreaHits) != 1 || aliveNPCSlam.AreaHits[0].DamageMult != 0.60 {
		t.Fatalf("expected living NPC wall-slam +0.60x Energy damage, got %+v", aliveNPCSlam)
	}
	deadNPC := []ActorPosSnapshot{{ID: 9002, Camp: 2, X: 700, Y: 500, Alive: false}}
	if deadNPCSlam := throwNPC.Delayed[0].RunEx(&DelayedContext{NPCs: deadNPC}); deadNPCSlam.HasEffects() {
		t.Fatalf("expected dead NPC to skip wall-slam damage, got %+v", deadNPCSlam)
	}

	// 7. TankUpgrade XML syncs 10000042 Range=436 cleanly
	LoadTankUpgradeXML(filepath.Join("..", "..", "server", "public"))
	if up := GetTankUpgradedStats(10000042, 1, 0); up == nil || up.Range != 436 {
		t.Fatalf("expected GetTankUpgradedStats(10000042, 1, 0).Range=436 matching garage.json, got %+v", up)
	}
}
