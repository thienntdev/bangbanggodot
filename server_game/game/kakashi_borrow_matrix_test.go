package game

import (
	"math"
	"testing"
	"time"
)

func testKakashiCfg() *TankConfig {
	cfg := GetTankConfig(10000055)
	if cfg != nil {
		return cfg
	}
	return &TankConfig{
		TankID: 10000055,
		HP:     3000,
		MP: 150,
		Combat: CombatStats{
			Attack:    220,
			EnergyAtk: 252,
		},
		FireRateMS: 1000,
	}
}

func makeBorrowedKakashiWithCopy(t *testing.T, donorTankID uint32, mp int32) (*KakashiBehavior, *ActorContext, ActionResult) {
	t.Helper()
	k := &KakashiBehavior{}
	cfg := testKakashiCfg()
	ctx := &ActorContext{
		ActorID:      101,
		TankID:       10000055,
		Camp:         1,
		PosX:         500,
		PosY:         500,
		TargetX:      700,
		TargetY:      500,
		Config:       cfg,
		EnergyAttack: 252,
		PhysAttack:   220,
		MaxHP:        3000,
		HP:           3000,
		HasMP:        true,
		MP:           mp,
		Bounds:       ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, TankID: 10000055, X: 500, Y: 500, Alive: true},
			{ID: 201, Camp: 2, TankID: donorTankID, X: 650, Y: 500, Alive: true},
		},
	}
	k.OnSpawn(ctx)
	copyRes := k.OnUseSkill(ctx, 1, 201, 650, 500)
	if k.slotBorrow == nil || k.slotBorrow.tankID != donorTankID {
		t.Fatalf("expected Kakashi to borrow tank %d, got %+v", donorTankID, k.slotBorrow)
	}
	return k, ctx, copyRes
}

func hasBuffTemplate(buffs []BuffEvent, targetID, tpl uint32, remove bool) bool {
	for _, b := range buffs {
		if b.TargetID == targetID && (b.TemplateID == tpl || b.InstID == tpl) && b.Remove == remove {
			return true
		}
	}
	return false
}

func findSlotSwap(swaps []SlotSwapEvent, slot uint8) (SlotSwapEvent, bool) {
	for i := len(swaps) - 1; i >= 0; i-- {
		if swaps[i].SlotNo == slot {
			return swaps[i], true
		}
	}
	return SlotSwapEvent{}, false
}

func TestKakashiBorrow_SwordGodEnergyAndCharges(t *testing.T) {
	k, ctx, _ := makeBorrowedKakashiWithCopy(t, 10000081, 100)
	castRes := k.OnUseSkill(ctx, 1, 201, 800, 500)
	if castRes.MPGain != 0 {
		t.Fatalf("expected borrowed SwordGod E NOT to drain Kakashi MP, got MPGain=%d", castRes.MPGain)
	}
	if len(castRes.Delayed) == 0 {
		t.Fatalf("expected SwordGod E 50ms windup delayed action")
	}
	windup := castRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(windup.Fires) != 1 {
		t.Fatalf("expected 1 SwordGod E projectile, got %d", len(windup.Fires))
	}
	wantSpeed := int16(math.Round(764.0 * 1.5))
	if windup.Fires[0].Speed != wantSpeed || math.Abs(windup.Fires[0].DamageMult-1.5) > 0.001 {
		t.Fatalf("expected SwordGod E 1.5x scaling at 100 MP (speed=%d, mult=%.2f), got speed=%d mult=%.2f",
			wantSpeed, 1.5, windup.Fires[0].Speed, windup.Fires[0].DamageMult)
	}
	tickRes := k.OnTick(ctx, time.Now().UnixMilli()+50)
	if hasBuffTemplate(tickRes.Buffs, ctx.ActorID, sgBuffAuraSpd, false) || tickRes.MPGain != 0 {
		t.Fatalf("expected borrowed SwordGod OnTick NOT to leak speed aura or energy gain, got buffs=%+v mpg=%d", tickRes.Buffs, tickRes.MPGain)
	}
	hitRes := k.OnBulletHit(&ActorContext{
		ActorID: ctx.ActorID,
		TargetX: 800,
		TargetY: 500,
	}, sgSkillE, 201)
	if len(hitRes.AreaHits) != 1 || hitRes.AreaHits[0].OnAreaHitHPLoss == nil {
		t.Fatalf("expected SwordGod E AreaHit on hit")
	}
	if refund := hitRes.AreaHits[0].OnAreaHitHPLoss(1); refund.MPGain != 0 {
		t.Fatalf("expected borrowed SwordGod E hit NOT to emit SwordGod passive energy refund, got %+v", refund)
	}

	kZero, ctxZero, _ := makeBorrowedKakashiWithCopy(t, 10000081, 0)
	castZero := kZero.OnUseSkill(ctxZero, 1, 201, 800, 500)
	windZero := castZero.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if windZero.Fires[0].Speed != 764 || math.Abs(windZero.Fires[0].DamageMult-1.0) > 0.001 {
		t.Fatalf("expected SwordGod E 1.0x scaling at 0 MP, got speed=%d mult=%.2f", windZero.Fires[0].Speed, windZero.Fires[0].DamageMult)
	}
}

func TestKakashiBorrow_StrangeRevealShieldAndE2CC(t *testing.T) {
	k, ctx, _ := makeBorrowedKakashiWithCopy(t, 10000083, 500)
	e1Res := k.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e1Res.Delayed) != 1 {
		t.Fatalf("expected Strange E1 50ms windup")
	}
	e1Exec := e1Res.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Actors: ctx.Actors})
	sw, ok := findSlotSwap(e1Exec.SlotSwaps, 1)
	if !ok || sw.SkillID != dsSkillE2 {
		t.Fatalf("expected Strange E1 to swap slot 1 to E2 (%d), got %+v", dsSkillE2, e1Exec.SlotSwaps)
	}
	if hasBuffTemplate(e1Exec.Buffs, ctx.ActorID, dsBuffReveal, false) {
		t.Fatalf("expected borrowed Strange E1 NOT to grant passive reveal buff %d", dsBuffReveal)
	}
	if len(e1Exec.AreaHits) == 0 || e1Exec.AreaHits[0].OnAreaHit == nil {
		t.Fatalf("expected Strange E1 landing AreaHit")
	}
	if shRes := e1Exec.AreaHits[0].OnAreaHit(1); len(shRes.Shields) > 0 || hasBuffTemplate(shRes.Buffs, ctx.ActorID, dsBuffShield, false) {
		t.Fatalf("expected borrowed Strange E1 hit NOT to grant Strange passive shield, got %+v", shRes)
	}

	// Simulate >1000ms elapsed so Strange allows E2, then interrupt E2 windup with Controlled -> slot must remain E2-ready.
	sb := k.slotBorrow.beh.(*StrangeBehavior)
	sb.mu.Lock()
	sb.shadowBeginMS = time.Now().UnixMilli() - 1200
	sb.mu.Unlock()

	e2Res := k.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(e2Res.Delayed) != 1 {
		t.Fatalf("expected Strange E2 50ms windup")
	}
	ccRes := e2Res.Delayed[0].RunEx(&DelayedContext{PosX: 700, PosY: 500, Controlled: true})
	if len(ccRes.SkillStops) == 0 || ccRes.SkillStops[0].SkillID != dsSkillE2 {
		t.Fatalf("expected E2 CC windup stop, got %+v", ccRes.SkillStops)
	}
	if k.slotBorrow == nil || k.slotBorrow.slotClosed || !k.slotBorrow.hasFollowup {
		t.Fatalf("expected Kakashi slotBorrow to keep E2 available after E2 CC interrupt, got %+v", k.slotBorrow)
	}

	// Retry E2 without CC -> succeeds and closes slotBorrow back to 330201.
	e2Retry := k.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(e2Retry.Delayed) != 1 {
		t.Fatalf("expected E2 retry windup")
	}
	e2Done := e2Retry.Delayed[0].RunEx(&DelayedContext{PosX: 700, PosY: 500})
	retSw, ok := findSlotSwap(e2Done.SlotSwaps, 1)
	if !ok || retSw.SkillID != kkSkillE {
		t.Fatalf("expected E2 completion to return slot 1 to 330201, got %+v", e2Done.SlotSwaps)
	}
	if hasBuffTemplate(e2Done.Buffs, ctx.ActorID, dsBuffReveal, false) {
		t.Fatalf("expected borrowed Strange E2 NOT to grant passive reveal buff %d", dsBuffReveal)
	}
}

func TestKakashiBorrow_PhoenixMissAndCCClose(t *testing.T) {
	// 1. Dash ends on final tick with 0 hits -> circle OnAreaHit closes borrow immediately.
	k, ctx, _ := makeBorrowedKakashiWithCopy(t, 10000059, 500)
	ph := k.slotBorrow.beh.(*PhoenixBehavior)
	base := time.Now().UnixMilli()
	cur := base
	ph.mu.Lock()
	ph.clock = func() int64 { return cur }
	ph.mu.Unlock()

	e1Res := k.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1Res.Delayed) != 1 {
		t.Fatalf("expected Phoenix dash delayed step")
	}
	var finalStep ActionResult
	nextStep := e1Res.Delayed[0]
	for {
		cur += int64(nextStep.DelayMS) + 20
		res := nextStep.RunEx(&DelayedContext{PosX: 700, PosY: 500})
		var nextDash *DelayedAction
		for i := range res.Delayed {
			if res.Delayed[i].DelayMS < 500 {
				nextDash = &res.Delayed[i]
				break
			}
		}
		if nextDash == nil {
			finalStep = res
			break
		}
		for _, ah := range res.AreaHits {
			if ah.OnAreaHit != nil {
				_ = ah.OnAreaHit(0)
			}
		}
		nextStep = *nextDash
	}
	if k.slotBorrow == nil || k.slotBorrow.slotClosed {
		t.Fatalf("expected slotBorrow to await final circle hit check before closing")
	}
	var circleCB func(int) ActionResult
	for _, ah := range finalStep.AreaHits {
		if ah.Shape == "circle" {
			circleCB = ah.OnAreaHit
		} else if ah.OnAreaHit != nil {
			_ = ah.OnAreaHit(0)
		}
	}
	if circleCB == nil {
		t.Fatalf("expected final dash tick circle AreaHit callback")
	}
	missRes := circleCB(0)
	retSw, ok := findSlotSwap(missRes.SlotSwaps, 1)
	if !ok || retSw.SkillID != kkSkillE {
		t.Fatalf("expected Phoenix miss to immediately swap slot 1 to 330201, got %+v", missRes.SlotSwaps)
	}
	if k.slotBorrow != nil {
		t.Fatalf("expected slotBorrow closed on Phoenix E1 miss")
	}

	// 2. CC interrupts mid-dash -> closes borrow immediately (both OnControl and live.Stunned tick).
	k2, ctx2, _ := makeBorrowedKakashiWithCopy(t, 10000059, 500)
	_ = k2.OnUseSkill(ctx2, 1, 0, 900, 500)
	ctrlRes := k2.OnControl(ctx2, 201, 354404)
	retSw2, ok2 := findSlotSwap(ctrlRes.SlotSwaps, 1)
	if !ok2 || retSw2.SkillID != kkSkillE || k2.slotBorrow != nil {
		t.Fatalf("expected Phoenix E1 OnControl abort to return 330201 immediately, got swaps=%+v slotBorrow=%+v", ctrlRes.SlotSwaps, k2.slotBorrow)
	}

	k3, ctx3, _ := makeBorrowedKakashiWithCopy(t, 10000059, 500)
	e3Res := k3.OnUseSkill(ctx3, 1, 0, 900, 500)
	stunStep := e3Res.Delayed[0].RunEx(&DelayedContext{PosX: 600, PosY: 500, Stunned: true})
	retSw3, ok3 := findSlotSwap(stunStep.SlotSwaps, 1)
	if !ok3 || retSw3.SkillID != kkSkillE || k3.slotBorrow != nil {
		t.Fatalf("expected Phoenix E1 live.Stunned abort to return 330201 immediately, got swaps=%+v slotBorrow=%+v", stunStep.SlotSwaps, k3.slotBorrow)
	}
}

func TestKakashiBorrow_NoPassiveLeaksRecastTanks(t *testing.T) {
	// Edwina: no 341101..104 / 341111 / 341112 passives, holds past 6s, E2 cancels after 1s
	kEd, ctxEd, _ := makeBorrowedKakashiWithCopy(t, 10000066, 500)
	_ = kEd.OnUseSkill(ctxEd, 1, 0, 500, 500)
	tickEd := kEd.OnTick(ctxEd, time.Now().UnixMilli()+2000)
	for _, bid := range append(append([]uint32{}, edPassiveBuffs...), edBuffIdleHP, edBuffIdleMP) {
		if hasBuffTemplate(tickEd.Buffs, ctxEd.ActorID, bid, false) {
			t.Fatalf("expected borrowed Edwina OnTick NOT to grant passive buff %d", bid)
		}
	}
	ed := kEd.liveBorrows[0].beh.(*EdwinaBehavior)
	ed.mu.Lock()
	ed.channelUnlockMS = time.Now().UnixMilli() - 10
	ed.mu.Unlock()
	if !ed.ShouldHoldBorrowedSession(time.Now().UnixMilli() + 7000) {
		t.Fatalf("expected Edwina channel to hold borrow session past 6s")
	}
	cancelEd := kEd.OnUseSkill(ctxEd, 1, 0, 500, 500)
	if sw, ok := findSlotSwap(cancelEd.SlotSwaps, 1); !ok || sw.SkillID != kkSkillE {
		t.Fatalf("expected Edwina E2 cancel to return 330201, got %+v", cancelEd.SlotSwaps)
	}

	// Nezha: no protection buffs, no passive heal/CD on control, no stack buffs on take damage
	kNz, ctxNz, _ := makeBorrowedKakashiWithCopy(t, 10000082, 500)
	nzE1 := kNz.OnUseSkill(ctxNz, 1, 0, 700, 500)
	for _, bid := range []uint32{356111, 356112, 356113} {
		if hasBuffTemplate(nzE1.Buffs, ctxNz.ActorID, bid, false) {
			t.Fatalf("expected borrowed Nezha E1 NOT to grant passive protection buff %d", bid)
		}
	}
	ctrlNz := kNz.OnControl(ctxNz, 201, 301401)
	if ctrlNz.HealSelfMissingPct != 0 || len(ctrlNz.CooldownPcts) != 0 {
		t.Fatalf("expected borrowed Nezha OnControl NOT to trigger passive heal/CD, got %+v", ctrlNz)
	}
	dmgNz := kNz.OnTakeDamage(ctxNz, 201, 100, true)
	if hasBuffTemplate(dmgNz.Buffs, ctxNz.ActorID, nzBuffStackDmg, false) {
		t.Fatalf("expected borrowed Nezha OnTakeDamage NOT to grant stack passive %d", nzBuffStackDmg)
	}

	// Pegasus: no wards 309111/309131 on Kill/TakeDamage/Tick
	kPeg, ctxPeg, _ := makeBorrowedKakashiWithCopy(t, 10000035, 500)
	_ = kPeg.OnUseSkill(ctxPeg, 1, 0, 500, 500)
	killPeg := kPeg.OnKill(ctxPeg, 201)
	dmgPeg := kPeg.OnTakeDamage(ctxPeg, 201, 50, false)
	tickPeg := kPeg.OnTick(ctxPeg, time.Now().UnixMilli()+5500)
	for _, res := range []ActionResult{killPeg, dmgPeg, tickPeg} {
		if hasBuffTemplate(res.Buffs, ctxPeg.ActorID, pegBuffWardIdle, false) || hasBuffTemplate(res.Buffs, ctxPeg.ActorID, pegBuffWardSkill, false) {
			t.Fatalf("expected borrowed Pegasus NOT to grant passive wards, got %+v", res.Buffs)
		}
	}

	// ThuyTinh: no ttPassiveID on Tick and no passive marks on E OnAreaHitTargets
	kTT, ctxTT, _ := makeBorrowedKakashiWithCopy(t, 10000079, 500)
	eTT := kTT.OnUseSkill(ctxTT, 1, 0, 700, 500)
	tickTT := kTT.OnTick(ctxTT, time.Now().UnixMilli()+100)
	if hasBuffTemplate(tickTT.Buffs, ctxTT.ActorID, ttPassiveID, false) {
		t.Fatalf("expected borrowed ThuyTinh NOT to grant passive %d", ttPassiveID)
	}
	if len(eTT.AreaHits) > 0 && eTT.AreaHits[0].OnAreaHitTargets != nil {
		if mRes := eTT.AreaHits[0].OnAreaHitTargets([]uint32{201}); len(mRes.Buffs) > 0 {
			t.Fatalf("expected borrowed ThuyTinh E NOT to apply passive water marks, got %+v", mRes.Buffs)
		}
	}

	// Dracula: no drPassiveBuffs on Tick
	kDr, ctxDr, _ := makeBorrowedKakashiWithCopy(t, 10000057, 500)
	_ = kDr.OnUseSkill(ctxDr, 1, 0, 500, 500)
	tickDr := kDr.OnTick(ctxDr, time.Now().UnixMilli()+100)
	for _, bid := range drPassiveBuffs {
		if hasBuffTemplate(tickDr.Buffs, ctxDr.ActorID, bid, false) {
			t.Fatalf("expected borrowed Dracula NOT to grant passive %d", bid)
		}
	}

	// Tsubasa: reflect block + reply forwards cleanly when E buffer active
	kTsb, ctxTsb, _ := makeBorrowedKakashiWithCopy(t, 10000111, 500)
	_ = kTsb.OnUseSkill(ctxTsb, 1, 0, 700, 500)
	blkCtx := *ctxTsb
	blkCtx.AttackerAttack = 300
	blkRes := kTsb.OnProjectileBlocked(&blkCtx, 201, false)
	if len(blkRes.PrivateFrames) != 1 || blkRes.PrivateFrames[0] != 1590 {
		t.Fatalf("expected Tsubasa reflect private frame 1590, got %+v", blkRes.PrivateFrames)
	}
	reflRes := kTsb.OnReflectReply(ctxTsb, 800, 500)
	if len(reflRes.Fires) != 1 || reflRes.Fires[0].Template != tsbBulletRefl || !reflRes.Fires[0].Reflected {
		t.Fatalf("expected Tsubasa reflected projectile 386121, got %+v", reflRes.Fires)
	}
}

func TestKakashiBorrow_Slot0BasicEmpowerMatrix(t *testing.T) {
	// 1. Naruto: Slot 0 -> 318211 before Thunder, 4 shots, E hit AoE works, no passive +5/+10 MP or CDR or 5% MaxMP true, returns to Thunder after 4th shot
	kNa, ctxNa, _ := makeBorrowedKakashiWithCopy(t, 10000044, 10) // low MP must NOT block borrowed Naruto E
	eNa := kNa.OnUseSkill(ctxNa, 1, 0, 700, 500)
	if sw, ok := findSlotSwap(eNa.SlotSwaps, 0); !ok || sw.SkillID != narutoBasicClone {
		t.Fatalf("expected Naruto E to swap slot 0 to 318211, got %+v", eNa.SlotSwaps)
	}
	tickNa := kNa.OnTick(ctxNa, time.Now().UnixMilli()+100)
	if tickNa.MPGain != 0 || hasBuffTemplate(tickNa.Buffs, ctxNa.ActorID, 318101, false) {
		t.Fatalf("expected borrowed Naruto OnTick NOT to leak passive buffs/MP, got %+v", tickNa)
	}
	for i := 1; i <= 4; i++ {
		shot := kNa.OnUseSkill(ctxNa, 0, 201, 700, 500)
		if len(shot.Fires) != 1 || shot.Fires[0].Template != narutoBasicClone {
			t.Fatalf("shot %d expected narutoBasicClone 318211, got %+v", i, shot.Fires)
		}
		if i == 4 {
			if sw, ok := findSlotSwap(shot.SlotSwaps, 0); !ok || sw.SkillID != kkSkillThunder {
				t.Fatalf("expected 4th Naruto shot while Lôi Độn still active to restore 330141, got %+v", shot.SlotSwaps)
			}
		}
	}
	hitNa := kNa.OnBulletHit(&ActorContext{ActorID: 101, PosX: 500, PosY: 500, TargetX: 700, TargetY: 500}, narutoBasicClone, 201)
	if hitNa.MPGain != 0 || len(hitNa.CooldownPcts) != 0 || len(hitNa.TargetMPs) != 0 {
		t.Fatalf("expected borrowed Naruto 318211 hit NOT to leak passive MP/CDR/drain, got %+v", hitNa)
	}
	if len(hitNa.AreaHits) == 0 || hitNa.AreaHits[0].ExtraTrueRaw != 0 {
		t.Fatalf("expected borrowed Naruto 318211 hit AoE with 0 passiveTrueRaw, got %+v", hitNa.AreaHits)
	}
	if killNa := kNa.OnKill(ctxNa, 201); len(killNa.Buffs) != 0 || killNa.MPGain != 0 {
		t.Fatalf("expected borrowed Naruto OnKill NOT to trigger Nine Tails passive, got %+v", killNa)
	}

	// 2. Son Tinh: Slot 0 button stays kkBasicDart (330100), fires 3 energy darts with 0 PreMissingPct, no sonPassiveMark
	kSt, ctxSt, _ := makeBorrowedKakashiWithCopy(t, 10000051, 500)
	eSt := kSt.OnUseSkill(ctxSt, 1, 0, 700, 500)
	if sw, ok := findSlotSwap(eSt.SlotSwaps, 0); !ok || sw.SkillID != kkBasicDart {
		t.Fatalf("expected Son Tinh E slot 0 button to stay kkBasicDart 330100, got %+v", eSt.SlotSwaps)
	}
	bSt := kSt.OnUseSkill(ctxSt, 0, 0, 700, 500)
	if len(bSt.Fires) != 3 || bSt.Fires[0].Template != kkBasicDart || bSt.Fires[0].School != "energy" || bSt.Fires[0].PreMissingPct != 0 {
		t.Fatalf("expected Son Tinh borrowed scatter of 3x kkBasicDart energy (no passive PreMissingPct), got %+v", bSt.Fires)
	}
	if markSt := kSt.OnBulletHit(ctxSt, sonBasicSpear, 201); len(markSt.Buffs) != 0 {
		t.Fatalf("expected borrowed Son Tinh NOT to apply sonPassiveMark")
	}

	// 3. Scorpion: Slot 0 -> 329211 piercing energy, no poison marks
	kSc, ctxSc, _ := makeBorrowedKakashiWithCopy(t, 10000069, 500)
	eSc := kSc.OnUseSkill(ctxSc, 1, 0, 700, 500)
	if sw, ok := findSlotSwap(eSc.SlotSwaps, 0); !ok || sw.SkillID != scBasicPierce {
		t.Fatalf("expected Scorpion E slot 0 -> 329211, got %+v", eSc.SlotSwaps)
	}
	bSc := kSc.OnUseSkill(ctxSc, 0, 0, 700, 500)
	if len(bSc.Fires) != 1 || bSc.Fires[0].Template != scBasicPierce || !bSc.Fires[0].Piercing || !bSc.Fires[0].ThroughWalls {
		t.Fatalf("expected piercing Scorpion basic 329211, got %+v", bSc.Fires)
	}
	if pSc := kSc.OnBulletHit(ctxSc, scBasicPierce, 201); len(pSc.Buffs) != 0 {
		t.Fatalf("expected borrowed Scorpion NOT to apply passive poison, got %+v", pSc.Buffs)
	}

	// 4. Zoro: after 50ms blink -> Slot 0 stays kkBasicDart 330100, 3x energy scatter, no zrMarkBuffs, returns to Thunder after 3rd shot
	kZr, ctxZr, _ := makeBorrowedKakashiWithCopy(t, 10000077, 500)
	eZr := kZr.OnUseSkill(ctxZr, 1, 0, 700, 500)
	if len(eZr.Delayed) != 1 {
		t.Fatalf("expected Zoro 50ms blink windup")
	}
	zrBlink := eZr.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, DashWalls: ctxZr.DashWalls, Bounds: ctxZr.Bounds})
	if sw, ok := findSlotSwap(zrBlink.SlotSwaps, 0); !ok || sw.SkillID != kkBasicDart {
		t.Fatalf("expected Zoro blink completion to swap slot 0 to kkBasicDart 330100, got %+v", zrBlink.SlotSwaps)
	}
	if len(zrBlink.AreaHits) > 0 && len(zrBlink.AreaHits[0].PreHitBuffs) != 0 {
		t.Fatalf("expected borrowed Zoro blink NOT to apply zrMarkBuffs passive")
	}
	for i := 1; i <= 3; i++ {
		zShot := kZr.OnUseSkill(ctxZr, 0, 0, 800, 500)
		if len(zShot.Fires) != 3 || zShot.Fires[0].Template != kkBasicDart || zShot.Fires[0].School != "energy" {
			t.Fatalf("Zoro shot %d expected 3x kkBasicDart energy scatter, got %+v", i, zShot.Fires)
		}
		if i == 3 {
			if sw, ok := findSlotSwap(zShot.SlotSwaps, 0); !ok || sw.SkillID != kkSkillThunder {
				t.Fatalf("expected 3rd Zoro scatter while Lôi Độn active to restore 330141, got %+v", zShot.SlotSwaps)
			}
		}
	}

	// 5. Kurumi: memory persists combo across 3 copies -> 3rd copy casts krBasicEnh with ForceCrit + heal, no Slot 1 CDR
	kKr := &KakashiBehavior{}
	ctxKr := &ActorContext{
		ActorID: 101, TankID: 10000055, Camp: 1, PosX: 500, PosY: 500, Config: testKakashiCfg(),
		EnergyAttack: 252, PhysAttack: 220, HasMP: true, MP: 500,
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{{ID: 201, Camp: 2, TankID: 10000095, X: 650, Y: 500, Alive: true}},
	}
	kKr.OnSpawn(ctxKr)
	for step := 1; step <= 3; step++ {
		kKr.mu.Lock()
		kKr.borrowCDUntilMS = 0
		kKr.mu.Unlock()
		_ = kKr.OnUseSkill(ctxKr, 1, 201, 650, 500)
		ke := kKr.OnUseSkill(ctxKr, 1, 0, 650, 500)
		wantSlot0 := krBasicBeam
		if step == 3 {
			wantSlot0 = krBasicEnh
		}
		if sw, ok := findSlotSwap(ke.SlotSwaps, 0); !ok || sw.SkillID != wantSlot0 {
			t.Fatalf("Kurumi step %d expected slot 0=%d, got %+v", step, wantSlot0, ke.SlotSwaps)
		}
		ks := kKr.OnUseSkill(ctxKr, 0, 0, 700, 500)
		if len(ks.AreaHits) != 1 || ks.AreaHits[0].Template != wantSlot0 || ks.AreaHits[0].OnAreaHit == nil {
			t.Fatalf("Kurumi step %d expected rect AreaHit %d", step, wantSlot0)
		}
		if step == 3 && !ks.AreaHits[0].ForceCrit {
			t.Fatalf("Kurumi step 3 expected ForceCrit=true")
		}
		krHit := ks.AreaHits[0].OnAreaHit(1)
		if len(krHit.CooldownPcts) != 0 {
			t.Fatalf("expected borrowed Kurumi NOT to leak Slot 1 CDR %+v", krHit.CooldownPcts)
		}
		if step == 3 && krHit.HealSelfFlat <= 0 {
			t.Fatalf("expected Kurumi 3rd Empowered Hit to heal Kakashi, got %+v", krHit)
		}
	}

	// 6. Falcon: 450ms dash unlocks 5 shots 379211, no ammo reload/MPGain leak, stays alive >6s while shots remain
	kFl, ctxFl, _ := makeBorrowedKakashiWithCopy(t, 10000104, 500)
	eFl := kFl.OnUseSkill(ctxFl, 1, 0, 700, 500)
	if len(eFl.Delayed) != 1 {
		t.Fatalf("expected Falcon E dash 450ms delayed unlock")
	}
	flUnlock := eFl.Delayed[0].RunEx(&DelayedContext{PosX: 600, PosY: 500})
	if flUnlock.MPGain != 0 {
		t.Fatalf("expected borrowed Falcon E NOT to emit reload MPGain, got %d", flUnlock.MPGain)
	}
	if sw, ok := findSlotSwap(flUnlock.SlotSwaps, 0); !ok || sw.SkillID != flBasicEnh {
		t.Fatalf("expected Falcon E unlock slot 0 -> 379211, got %+v", flUnlock.SlotSwaps)
	}
	// Tick past 6s (+6500ms) -> session still active because 5 shots haven't been used
	tickLate := kFl.OnTick(ctxFl, time.Now().UnixMilli()+6500)
	if tickLate.MPGain != 0 {
		t.Fatalf("expected borrowed Falcon OnTick NOT to reload/grant MP, got %d", tickLate.MPGain)
	}
	for i := 1; i <= 5; i++ {
		fs := kFl.OnUseSkill(ctxFl, 0, 0, 900, 500)
		if len(fs.Fires) != 1 || fs.Fires[0].Template != flBasicEnh || fs.MPGain != 0 {
			t.Fatalf("Falcon shot %d expected flBasicEnh 379211 with MPGain=0, got %+v", i, fs)
		}
		if i == 5 {
			if sw, ok := findSlotSwap(fs.SlotSwaps, 0); !ok || sw.SkillID != kkBasicDart {
				t.Fatalf("expected 5th Falcon shot after 6.5s (past Thunder 2.5s) to restore 330100, got %+v", fs.SlotSwaps)
			}
		}
	}
	if prec := kFl.OnBulletHit(ctxFl, flBasicEnh, 201); hasBuffTemplate(prec.Buffs, ctxFl.ActorID, flBuffPrec1, false) {
		t.Fatalf("expected borrowed Falcon NOT to grant passive precision stack")
	}

	// 7. Shadowblade: 100ms IsMoveLocked windup -> 383211, factor=1.0, no -5/+10 MP leak, returns Thunder/Dart on 1 shot
	kSb, ctxSb, _ := makeBorrowedKakashiWithCopy(t, 10000108, 500)
	eSb := kSb.OnUseSkill(ctxSb, 1, 0, 700, 500)
	if !kSb.IsMoveLocked(time.Now().UnixMilli() + 20) {
		t.Fatalf("expected Kakashi IsMoveLocked during Shadowblade 100ms windup")
	}
	sbReady := eSb.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if sw, ok := findSlotSwap(sbReady.SlotSwaps, 0); !ok || sw.SkillID != sbBasicEnh {
		t.Fatalf("expected Shadowblade E unlock slot 0 -> 383211, got %+v", sbReady.SlotSwaps)
	}
	tickSb := kSb.OnTick(ctxSb, time.Now().UnixMilli()+1500)
	if tickSb.MPGain != 0 {
		t.Fatalf("expected borrowed Shadowblade OnTick NOT to drain -5 MP, got %d", tickSb.MPGain)
	}
	sSb := kSb.OnUseSkill(ctxSb, 0, 0, 800, 500)
	if len(sSb.Fires) != 1 || sSb.Fires[0].Template != sbBasicEnh {
		t.Fatalf("expected Shadowblade shot 383211, got %+v", sSb.Fires)
	}
	if sw, ok := findSlotSwap(sSb.SlotSwaps, 0); !ok || sw.SkillID != kkSkillThunder {
		t.Fatalf("expected Shadowblade 1-shot consumption while Lôi Độn active to restore 330141, got %+v", sSb.SlotSwaps)
	}
	bhSb := kSb.OnBulletHit(&ActorContext{ActorID: 101, TargetX: 700, TargetY: 500}, sbBasicEnh, 201)
	if bhSb.MPGain != 0 || len(bhSb.AreaHits) != 1 || math.Abs(bhSb.AreaHits[0].DamageMult-1.97) > 0.01 {
		t.Fatalf("expected Shadowblade bounce AoE factor=1.0 (1.97x) and MPGain=0, got %+v", bhSb)
	}

	// 8. Nightwing: Slot 0 -> 390221, keeps 390201 stealth on E cast itself, no +10 MP Tick leak, R breaks stealth!
	kNw, ctxNw, _ := makeBorrowedKakashiWithCopy(t, 10000114, 5) // low MP must NOT block borrowed Nightwing E
	eNw := kNw.OnUseSkill(ctxNw, 1, 0, 500, 500)
	if sw, ok := findSlotSwap(eNw.SlotSwaps, 0); !ok || sw.SkillID != nwBasicEnh {
		t.Fatalf("expected Nightwing E slot 0 -> 390221, got %+v", eNw.SlotSwaps)
	}
	if hasBuffTemplate(eNw.Buffs, ctxNw.ActorID, nwBuffEStealth, true) {
		t.Fatalf("expected Nightwing E cast NOT to immediately remove its own 390201 stealth")
	}
	tickNw := kNw.OnTick(ctxNw, time.Now().UnixMilli()+3500)
	if tickNw.MPGain != 0 {
		t.Fatalf("expected borrowed Nightwing OnTick NOT to leak +10 MP passive, got %d", tickNw.MPGain)
	}
	rNw := kNw.OnUseSkill(ctxNw, 10, 0, 800, 500)
	if !hasBuffTemplate(rNw.Buffs, ctxNw.ActorID, nwBuffEStealth, true) {
		t.Fatalf("expected casting Kakashi R to break borrowed Nightwing 390201 stealth, got %+v", rNw.Buffs)
	}
}

func TestKakashiBorrow_DeadpoolExtendBeyond6s(t *testing.T) {
	k, ctx, _ := makeBorrowedKakashiWithCopy(t, 10000070, 500)
	e1Res := k.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1Res.Fires) == 0 {
		t.Fatalf("expected Deadpool E1 kunai projectile")
	}
	// Backdate initial E1 borrow window by 1s, then land bullet hit -> OnBulletHit extends session to now+6500ms.
	k.mu.Lock()
	origExp := k.slotBorrow.expiresAtMS
	k.slotBorrow.expiresAtMS = time.Now().UnixMilli() + 2000
	k.mu.Unlock()

	hitRes := k.OnBulletHit(ctx, dpSkillE1, 201)
	if sw, ok := findSlotSwap(hitRes.SlotSwaps, 1); !ok || sw.SkillID != dpSkillE2 {
		t.Fatalf("expected Deadpool E1 hit to unlock E2 %d, got %+v", dpSkillE2, hitRes.SlotSwaps)
	}
	k.mu.Lock()
	extExp := k.slotBorrow.expiresAtMS
	k.mu.Unlock()
	if extExp <= origExp {
		t.Fatalf("expected Deadpool E1 bullet hit to extend session expiry past %d, got %d", origExp, extExp)
	}

	// Simulate OnTick at +5500ms (still inside extended 6.5s window): slotBorrow MUST still be open!
	tickRes := k.OnTick(ctx, time.Now().UnixMilli()+5500)
	if k.slotBorrow == nil || k.slotBorrow.slotClosed {
		t.Fatalf("expected Deadpool E2 slotBorrow still open during extended mark window, got %+v swaps=%+v", k.slotBorrow, tickRes.SlotSwaps)
	}
}

