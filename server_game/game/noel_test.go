package game

import (
	"testing"
)

func newNoelUnitState(now int64) (*BattleState, *NoelBehavior) {
	bs := NewBattleState(180000)
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(104, 2575, 1, noelTankID, 500, 500)
	bs.AddMember(105, 2000, 1, 10000019, 600, 500)
	bs.AddMember(204, 5000, 2, noelTankID, 800, 500)
	bs.AddMember(205, 5000, 2, 10000019, 900, 500)
	bs.IntroUntil = 0

	beh := NewTankBehavior(noelTankID).(*NoelBehavior)
	beh.clock = func() int64 { return now }
	beh.rngInt = func(n int) int { return 0 }
	return bs, beh
}

func makeNoelCtx(bs *BattleState, id uint32, x, y int16, snaps []ActorPosSnapshot, npcs []ActorPosSnapshot, now int64) *ActorContext {
	return &ActorContext{
		RoomID:        1,
		ActorID:       id,
		TankID:        noelTankID,
		Camp:          bs.States[id].Camp,
		PosX:          x,
		PosY:          y,
		Config:        GetTankConfig(noelTankID),
		Bounds:        bs.MapBounds,
		HP:            bs.States[id].HP,
		MaxHP:         bs.States[id].MaxHP,
		MP:            bs.States[id].MP,
		HasMP:         bs.States[id].MaxMP > 0,
		EnergyAttack:  bs.GetEffectiveEnergyAttack(id, now),
		Actors:        snaps,
		NPCs:          npcs,
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		CanCastSlot:   func(slot uint8) bool { return bs.CanCastSlot(id, slot, now) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now) },
		BuffVersion:   func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) },
	}
}

func TestNoelRegistrationBasicAndRespawnPersistence(t *testing.T) {
	now := int64(10000)
	bs, n := newNoelUnitState(now)
	n.clock = func() int64 { return now }

	n.OnSpawn(makeNoelCtx(bs, 104, 500, 500, nil, nil, now))
	spRes := n.OnSpawnResult(makeNoelCtx(bs, 104, 500, 500, nil, nil, now))
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != noelPassiveGift ||
		len(spRes.Cooldowns) != 2 || spRes.Cooldowns[0].Count != 3 || spRes.Cooldowns[1].Count != 3 {
		t.Fatalf("unexpected OnSpawnResult: %+v", spRes)
	}

	// Slot 0 rejects start == dest and sets exact BasicFireCooldownMS + 480px range
	ctx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	if selfBasic := n.OnUseSkill(ctx, 0, 0, 500, 500); selfBasic.HasEffects() {
		t.Fatalf("expected Slot 0 start==dest rejected, got %+v", selfBasic)
	}
	basic := n.OnUseSkill(ctx, 0, 0, 620, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].DestX != 980 || basic.Fires[0].School != "energy" ||
		!basic.Cooldowns[0].ExactCooldown || basic.Cooldowns[0].CooldownMS != BasicFireCooldownMS(ctx) {
		t.Fatalf("unexpected Slot 0 basic attack: %+v", basic)
	}

	// Spend 2 E charges & 1 R charge, die, advance 6000ms while dead (DeadTickBehavior), then respawn
	_ = n.OnUseSkill(ctx, 1, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	now += 1500
	_ = n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, nil, nil, now), 1, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	_ = n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, nil, nil, now), 10, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	if n.eCount != 1 || n.rCount != 2 || !n.HasDeadTickWork(now) {
		t.Fatalf("expected eCount=1 rCount=2 and HasDeadTickWork=true, got e=%d r=%d", n.eCount, n.rCount)
	}

	killCtx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	killCtx.Killed = true
	_ = n.OnTakeDamage(killCtx, 204, 3000, false)

	// At +4500ms after death (6000ms after first E cast), dead OnTick recharges E 1->2 (NOT reset to 3)
	now += 4500
	deadCtx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	deadCtx.AttackerDead = true
	dt := n.OnTick(deadCtx, now)
	if len(dt.Cooldowns) != 1 || dt.Cooldowns[0].SlotNo != 1 || dt.Cooldowns[0].Count != 2 {
		t.Fatalf("expected dead OnTick E recharge 1->2 at 6000ms, got %+v", dt.Cooldowns)
	}

	// Respawn after +1500ms (total 7500ms since E1/R1 -> R completes 6000ms recharge 2->3, E stays 2!)
	now += 1500
	respCtx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	n.OnSpawn(respCtx)
	respRes := n.OnSpawnResult(respCtx)
	if n.eCount != 2 || n.rCount != 3 || respRes.Cooldowns[0].Count != 2 || respRes.Cooldowns[1].Count != 3 {
		t.Fatalf("expected respawn to preserve partial charges e=2 r=3, got e=%d r=%d res=%+v", n.eCount, n.rCount, respRes.Cooldowns)
	}
}

func TestNoelPassiveGiftLobPickedByAllyExpiredAndCooldownRules(t *testing.T) {
	now := int64(20000)
	bs, n := newNoelUnitState(now)
	n.clock = func() int64 { return now }
	pickSeq := 0
	giftChoice := []int{0, 0, 1, 0, 2, 0} // (ringIdx=0 -> (572,500), tpl=0 purple), (0, tpl=1 green), (0, tpl=2 red)
	n.rngInt = func(limit int) int {
		if limit == 3 {
			v := giftChoice[(pickSeq)%len(giftChoice)]
			return v
		}
		pickSeq++
		return 0
	}

	snaps := []ActorPosSnapshot{
		{ID: 104, Camp: 1, X: 500, Y: 500, HP: 2575, MaxHP: 2575, Alive: true},
		{ID: 105, Camp: 1, X: 520, Y: 500, HP: 2000, MaxHP: 2000, Alive: true},
		{ID: 204, Camp: 2, X: 620, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
	}

	// 1. Cast E throws Purple gift (329103) via lobbed FireEvent at ring 120px (620,500) -> OnEnd spawns ground item -> enemy ignored, ally picks up -> m_delVec + 329113 + Space -1000ms + E -1000ms
	ctx := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now)
	pickSeq = 0
	n.rngInt = func(limit int) int {
		if limit == 3 {
			return 0 // Purple
		}
		return 16 // radius=120 angle=0 -> (620, 500)
	}
	eRes := n.OnUseSkill(ctx, 1, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	if len(eRes.Fires) != 1 || eRes.Fires[0].Template != noelGiftPurple || !eRes.Fires[0].BlowOnEnd || eRes.Fires[0].OnEnd == nil {
		t.Fatalf("expected passive gift FireEvent 329103 with BlowOnEnd+OnEnd, got %+v", eRes.Fires)
	}
	now += 1000
	landRes := eRes.Fires[0].OnEnd(620, 500)
	if len(landRes.Objects) != 1 || !landRes.Objects[0].SkipAutoRemove {
		t.Fatalf("expected gift landing ObjectEvent with SkipAutoRemove, got %+v", landRes.Objects)
	}
	landRes.Objects[0].OnSpawned(777)

	// At +100ms, enemy 204 is right on (620,500) -> must NOT pick up; Noel 104 (500,500 dist=120) & ally 105 (520,500 dist=100) are outside 72px
	noPick := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+100), now+100)
	if len(noPick.Objects) != 0 {
		t.Fatalf("expected enemy at gift NOT to consume gift, got %+v", noPick)
	}

	// Put Space slot 2 on 10s CD, E at remaining 5000ms
	bs.SetSlotCooldown(104, 2, 10000, now+100)
	// Ally 105 moves into 72px pickup radius (570,500 -> dist=50)
	snaps[1].X = 570
	pickRes := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+150), now+150)
	if len(pickRes.Objects) != 1 || !pickRes.Objects[0].Remove || !pickRes.Objects[0].DestroyOnExpire || pickRes.Objects[0].ObjectID != 777 {
		t.Fatalf("expected picked gift removed with DestroyOnExpire=true (m_delVec), got %+v", pickRes.Objects)
	}
	if len(pickRes.Buffs) != 1 || pickRes.Buffs[0].TargetID != 105 || pickRes.Buffs[0].TemplateID != noelBuffPurple {
		t.Fatalf("expected purple buff 329113 on picker 105, got %+v", pickRes.Buffs)
	}
	if len(pickRes.CooldownPcts) != 1 || pickRes.CooldownPcts[0].SlotNo != 2 || pickRes.CooldownPcts[0].ReduceMS != 1000 {
		t.Fatalf("expected 329101 rule (-1000ms Space CD), got %+v", pickRes.CooldownPcts)
	}
	// Verify E recharge reduced by 1000ms (1000+150=1150ms elapsed + 1000ms reduced -> rem ~3850ms)
	eRem := n.eNextChargeMS - (now + 150)
	if eRem < 3800 || eRem > 3900 {
		t.Fatalf("expected E recharge reduced by 1000ms to ~3850ms, got %dms", eRem)
	}

	// 2. Green gift (329104) shields picker for 20% MaxHP (329114); Red gift (329105) reduces E/R by -1000ms and *0.8 EXCLUDING Space (per 329101)
	now += 2000
	n.rngInt = func(limit int) int {
		if limit == 3 {
			return 2 // Red gift
		}
		return 16
	}
	_ = n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now), 10, 0, 800, 500)
	rFireRes := n.ready
	_ = rFireRes
	_ = n.interruptReadyLocked(104)
	eBeforeRed := n.eNextChargeMS
	rBeforeRed := n.rNextChargeMS
	snaps[1].X = 900
	redCast := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+1500), 10, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	_ = eBeforeRed
	_ = rBeforeRed
	redLand := redCast.Fires[0].OnEnd(620, 500)
	redLand.Objects[0].OnSpawned(778)
	tRed := now + 1550
	// Reset E/R remaining timers to known exact 4000ms & 5000ms before pickup
	n.eNextChargeMS = tRed + 4000
	n.rNextChargeMS = tRed + 5000
	snaps[1].X = 620
	redPick := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, nil, tRed), tRed)
	// Red gift should NOT emit Factor 0.8 on Space slot 2 — ONLY ReduceMS 1000
	if len(redPick.CooldownPcts) != 1 || redPick.CooldownPcts[0].SlotNo != 2 || redPick.CooldownPcts[0].Factor != 0 || redPick.CooldownPcts[0].ReduceMS != 1000 {
		t.Fatalf("expected Red gift to ONLY -1000ms Space (NOT *0.8 per 329101), got %+v", redPick.CooldownPcts)
	}
	// E: (4000 - 1000) * 0.8 = 2400ms; R: (5000 - 1000) * 0.8 = 3200ms
	if gotERem, gotRRem := n.eNextChargeMS-tRed, n.rNextChargeMS-tRed; gotERem != 2400 || gotRRem != 3200 {
		t.Fatalf("expected Red gift E=(4000-1000)*0.8=2400 R=(5000-1000)*0.8=3200, got E=%d R=%d", gotERem, gotRRem)
	}

	// 3. Green gift 329104 shield + uncollected expiry DestroyOnExpire=false (m_overVec)
	n.rngInt = func(limit int) int {
		if limit == 3 {
			return 1 // Green
		}
		return 16
	}
	snaps[1].X = 900
	gCast := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, tRed+2000), 1, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	gLand := gCast.Fires[0].OnEnd(620, 500)
	gLand.Objects[0].OnSpawned(779)
	snaps[1].X = 620
	gPick := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, nil, tRed+2100), tRed+2100)
	if len(gPick.Shields) != 1 || gPick.Shields[0].TemplateID != noelBuffGreen || gPick.Shields[0].MaxHPPct != 0.20 || gPick.Shields[0].DurationMS != 3000 {
		t.Fatalf("expected Green gift 20%% MaxHP 3s shield (329114), got %+v", gPick.Shields)
	}

	// Uncollected gift expires after 5000ms with DestroyOnExpire=false (m_overVec)
	snaps[1].X = 1200
	expCast := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, tRed+4000), 1, 0, 800, 500)
	_ = n.interruptReadyLocked(104)
	expLand := expCast.Fires[0].OnEnd(620, 500)
	expLand.Objects[0].OnSpawned(780)
	expTick := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, nil, tRed+10000), tRed+10000)
	if len(expTick.Objects) != 1 || !expTick.Objects[0].Remove || expTick.Objects[0].DestroyOnExpire || expTick.Objects[0].ObjectID != 780 {
		t.Fatalf("expected uncollected gift expiry with DestroyOnExpire=false (m_overVec), got %+v", expTick.Objects)
	}
}

func TestNoelSkillE_WindupCCInterruptBeamPiercingNoStructuresAndHeal(t *testing.T) {
	now := int64(30000)
	bs, n := newNoelUnitState(now)
	n.clock = func() int64 { return now }

	ctx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	// CC matrix during E 50ms windup: Root(331204) & R-only ban(329311? Wait 329311 ValB=4 Space; check ValB=8) -> NO interrupt; Stun(216) & Exile(357402) & Push(0) DO interrupt
	eCast := n.OnUseSkill(ctx, 1, 0, 900, 500)
	if !n.IsMoveLocked(now+10) || len(eCast.Delayed) != 1 {
		t.Fatalf("expected E windup IsMoveLocked=true and 50ms Delayed, got %+v", eCast)
	}
	if r := n.OnControl(ctx, 204, 331204); r.HasEffects() { // Root
		t.Fatalf("expected Root 36 NOT to interrupt Noel E windup, got %+v", r)
	}
	if sStop := n.OnControl(ctx, 204, 216); len(sStop.SkillStops) != 1 || sStop.SkillStops[0].SkillID != noelSkillE || n.IsMoveLocked(now+10) {
		t.Fatalf("expected Stun to interrupt Noel E windup with SkillStop 329201, got %+v", sStop)
	}

	// Re-cast E and execute 50ms DelayedAction with live EnergyAttack=438
	now += 2000
	e2 := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, nil, nil, now), 1, 0, 900, 500)
	fireRes := e2.Delayed[0].RunEx(&DelayedContext{PosX: 520, PosY: 500, EnergyAttack: 438})
	if fireRes.HealSelfFlat != 986 || len(fireRes.Fires) != 1 {
		t.Fatalf("expected E launch self-heal 986 (2.25*438) + 1 FireEvent, got %+v", fireRes)
	}
	f := fireRes.Fires[0]
	if f.Template != noelSkillE || !f.Piercing || !f.ThroughWalls || !f.BlockEndsBullet || !f.SkipStructures || len(f.SkipNPCTemplates) != len(noelESkipNPCs) || f.HitRadius != 84 || f.AllyHealMult != 2.25 {
		t.Fatalf("expected E beam flags (Piercing+ThroughWalls+BlockEndsBullet+SkipStructures+SkipNPCTemplates+84+2.25), got %+v", f)
	}

	// Verify allowsBulletNPCLocked skips structures (SkipStructures) and 20017/20006/329303 while allowing normal minions
	tower := &MapNPC{ID: 1, Camp: 2, Type: 4, Template: 1001, MaxHP: 1000, HP: 1000, Alive: true}
	hulu := &MapNPC{ID: 2, Camp: 2, Type: 5, Template: 20017, MaxHP: 1000, HP: 1000, Alive: true, PvpKind: "shadow"}
	minion := &MapNPC{ID: 3, Camp: 2, Type: 6, Template: 3001, MaxHP: 1000, HP: 1000, Alive: true}
	if bs.allowsBulletNPCLocked(tower, false, false, true, f.SkipNPCTemplates) {
		t.Fatal("expected SkipStructures=true to block Noel E from hitting towers per garage.json")
	}
	if bs.allowsBulletNPCLocked(hulu, false, false, true, f.SkipNPCTemplates) {
		t.Fatal("expected SkipNPCTemplates to block Noel E from hitting 20017 turret per Python")
	}
	if !bs.allowsBulletNPCLocked(minion, false, false, true, f.SkipNPCTemplates) {
		t.Fatal("expected Noel E to still hit enemy lane minions")
	}
}

func TestNoelSkillSpace_MissImmuneBoxDecayCooldownFreezeAnd8sRelease(t *testing.T) {
	now := int64(40000)
	bs, n := newNoelUnitState(now)
	n.clock = func() int64 { return now }

	// 1. Miss -> OnEnd starts 25s CD immediately
	spMiss := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, nil, nil, now), 2, 0, 900, 500)
	spFire := spMiss.Fires[len(spMiss.Fires)-1]
	if spFire.Template != noelSkillSpace || !spFire.SkipNPCs || !spFire.SkipDirectDamage || spFire.HitRadius != 72 || len(spMiss.Cooldowns) != 0 {
		t.Fatalf("expected Space fire SkipNPCs=true and NO immediate 25s CD on cast, got fires=%+v cds=%+v", spMiss.Fires, spMiss.Cooldowns)
	}
	missRes := spFire.OnEnd(1460, 500)
	if len(missRes.Cooldowns) != 1 || missRes.Cooldowns[0].SlotNo != 2 || missRes.Cooldowns[0].CooldownMS != noelSpaceCDMS {
		t.Fatalf("expected 25000ms Space CD on miss, got %+v", missRes.Cooldowns)
	}

	// 2. CC-immune hit -> immediately starts 25s CD and rejects boxing
	now += 30000
	snaps := []ActorPosSnapshot{
		{ID: 104, Camp: 1, X: 500, Y: 500, HP: 2575, MaxHP: 2575, Alive: true},
		{ID: 204, Camp: 2, X: 800, Y: 500, HP: 5000, MaxHP: 5000, Alive: true, CCImmune: true},
	}
	spImm := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now), 2, 0, 900, 500)
	immFire := spImm.Fires[len(spImm.Fires)-1]
	hitCtx := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+300)
	hitCtx.TargetX, hitCtx.TargetY = 800, 500
	hitCtx.ChainHop = immFire.ChainHop
	immRes := n.OnBulletHit(hitCtx, noelSkillSpace, 204)
	if len(immRes.Cooldowns) != 1 || immRes.Cooldowns[0].CooldownMS != noelSpaceCDMS {
		t.Fatalf("expected immediate 25s CD on CC-immune hit, got %+v", immRes)
	}

	// 3. Normal enemy Noel 204 trapped in NoelBox -> freezes enemy CDs + E/R stacks, blocks move & basic & speed=0,
	//    Noel Space sealed by 329311, box decays 8%/s, and releasing at +8000ms restores enemy CDs + starts Noel 25s CD!
	now += 30000
	snaps[1].CCImmune = false
	spHitCast := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now), 2, 0, 900, 500)
	spHitFire := spHitCast.Fires[len(spHitCast.Fires)-1]
	hitCtx2 := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+300)
	hitCtx2.TargetX, hitCtx2.TargetY = 800, 500
	hitCtx2.ChainHop = spHitFire.ChainHop
	hitOk := n.OnBulletHit(hitCtx2, noelSkillSpace, 204)
	if len(hitOk.Delayed) != 1 || !hitOk.Delayed[0].RunEvenDead || len(hitOk.Buffs) != 3 {
		t.Fatalf("expected 830ms RunEvenDead delayed + 3 buffs (329301,329302,329311), got %+v", hitOk)
	}
	hitOk.Buffs[1].OnApplied(99)

	// Recast blocked while pending/active box
	if again := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+400), 2, 0, 900, 500); again.HasEffects() {
		t.Fatalf("expected Space blocked while pending NoelBox, got %+v", again)
	}

	// Put enemy 204 Space on 15s CD & capture Noel B behavior stack freeze
	now += 830
	bs.SetSlotCooldown(204, 2, 15000, now)
	enemyNoel := NewTankBehavior(noelTankID).(*NoelBehavior)
	enemyNoel.clock = func() int64 { return now }
	enemyNoel.OnSpawn(makeNoelCtx(bs, 204, 800, 500, nil, nil, now))
	_ = enemyNoel.OnUseSkill(makeNoelCtx(bs, 204, 800, 500, nil, nil, now), 1, 0, 900, 500) // eCount=2, nextCharge=now+6000

	boxRes := hitOk.Delayed[0].RunEx(&DelayedContext{
		Actors:        snaps,
		IsTargetAlive: hitCtx2.IsTargetAlive,
		TargetGen:     hitCtx2.TargetGen,
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return true },
		BuffVersion:   func(tid, bid uint32) uint64 { return 99 },
	})
	if len(boxRes.FreezeCooldownTargetIDs) != 1 || boxRes.FreezeCooldownTargetIDs[0] != 204 ||
		len(boxRes.Objects) != 1 || boxRes.Objects[0].SpawnDecayPct != 0.08 || !boxRes.Objects[0].AllowWhenOwnerDead {
		t.Fatalf("expected NoelBox spawn with 8%%/s decay + FreezeCooldownTargetIDs=204, got %+v", boxRes)
	}
	boxRes.Objects[0].OnSpawned(888)

	// Freeze enemy 204 in BattleState + apply 329304..329306 -> verify enemy 204 cannot move, cannot slot 0 basic, and speed == 0
	snap204 := enemyNoel.SnapshotCooldowns(now)
	bs.FreezeActorCooldowns(204, snap204, now)
	for _, bf := range boxRes.Buffs {
		bs.ApplyBuff(bf, 104, now)
	}
	if bs.CanMove(204, now) || bs.CanCastSlot(204, 0, now) || bs.CanCastSlot(204, 1, now) || CalcMoveSpeedLocked(bs.States[204], 160, now) != 0 {
		t.Fatalf("expected boxed target 204 locked from move, slot 0 basic, skills, and move speed=0 (canMove=%v can0=%v spd=%d)",
			bs.CanMove(204, now), bs.CanCastSlot(204, 0, now), CalcMoveSpeedLocked(bs.States[204], 160, now))
	}

	// Kill caster Noel while enemy is in box -> HasDeadTickWork STILL keeps NoelBox alive -> expires at +8000ms releasing target & starting 25s CD!
	killCaster := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+1000)
	killCaster.Killed = true
	_ = n.OnTakeDamage(killCaster, 205, 3000, false)
	if !n.HasDeadTickWork(now + 2000) {
		t.Fatal("expected DeadTickWork=true while active NoelBox exists")
	}

	now += 8000 // 8s elapsed: enemy 204's 15s CD should restore to now+15000 (not +7000!), and E charge remains +6000ms!
	bs.States[204].Cooldowns[2] = now - 100 // even if clock ticked past or remained lower, PopFrozen overwrites to now+15000!
	deadCtx := makeNoelCtx(bs, 104, 500, 500, snaps, []ActorPosSnapshot{{ID: 888, Alive: true, HP: 2160}}, now)
	deadCtx.AttackerDead = true
	deadCtx.HasBuffFrom = func(tid, bid, cid uint32) bool { return true }
	relRes := n.OnTick(deadCtx, now)
	if len(relRes.UnfreezeCooldownTargetIDs) != 1 || relRes.UnfreezeCooldownTargetIDs[0] != 204 ||
		len(relRes.Cooldowns) != 1 || relRes.Cooldowns[0].SlotNo != 2 || relRes.Cooldowns[0].CooldownMS != noelSpaceCDMS {
		t.Fatalf("expected 8s release to unfreeze 204 & THEN start Noel 25s Space CD, got %+v", relRes)
	}
	restored, popSnap, ok := bs.PopFrozenActorCooldowns(204, now)
	if !ok || restored[2] != now+15000 {
		t.Fatalf("expected frozen Space CD restored to now+15000, got %+v ok=%v", restored, ok)
	}
	reCDs := enemyNoel.RestoreCooldowns(popSnap, now)
	if reCDs[0].Count != 2 || reCDs[0].NextChargeMS != uint64(now+6000) {
		t.Fatalf("expected enemy Noel frozen E charge restored to count=2 +6000ms, got %+v", reCDs)
	}
}

func TestNoelSkillR_FixedDestWindupInterruptSnowballBlockAndDeathSelfHealSkip(t *testing.T) {
	now := int64(60000)
	bs, n := newNoelUnitState(now)
	n.clock = func() int64 { return now }

	ctx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	rCast := n.OnUseSkill(ctx, 10, 0, 700, 500) // fixed dest within <= 720px!
	if rCast.Skills[0].DestX != 700 || len(rCast.Delayed) != 1 {
		t.Fatalf("expected R windup aimed at fixed 700 (not extended past), got %+v", rCast.Skills)
	}
	// Space-only silence 329311 (ValB=4) does NOT interrupt R windup; Ban8/Stun DOES interrupt
	if resSp := n.OnControl(ctx, 204, noelBuffBoxSeal); resSp.HasEffects() {
		t.Fatalf("expected ValB=4 Space ban NOT to interrupt R windup, got %+v", resSp)
	}
	rFireRes := rCast.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, EnergyAttack: 238})
	if len(rFireRes.Fires) != 1 || rFireRes.Fires[0].Template != noelSkillR || !rFireRes.Fires[0].BlockEndsBullet || !rFireRes.Fires[0].IgnoreActors || !rFireRes.Fires[0].BlowOnEnd || rFireRes.Fires[0].Speed != 286 {
		t.Fatalf("expected R lobbed FireEvent fixed speed 286 (200*1000/700) + BlockEndsBullet + BlowOnEnd, got %+v", rFireRes.Fires)
	}

	// Kill & respawn Noel before R snowball lands -> AreaHit still damages enemies & heals allies, SkipCasterHeal=true skips respawned Noel self!
	kCtx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now+100)
	kCtx.Killed = true
	_ = n.OnTakeDamage(kCtx, 204, 3000, false)
	n.OnSpawn(makeNoelCtx(bs, 104, 500, 500, nil, nil, now+200))

	expl := rFireRes.Fires[0].OnEnd(700, 500)
	if len(expl.AreaHits) != 1 || !expl.AreaHits[0].SkipCasterHeal || expl.AreaHits[0].DamageMult != 1.65 || expl.AreaHits[0].AllyHealMult != 1.65 || expl.AreaHits[0].Radius != 120 || !expl.AreaHits[0].ExactCenter {
		t.Fatalf("expected respawned-mid-flight R explosion SkipCasterHeal=true + 1.65x 120px ExactCenter, got %+v", expl)
	}
}

func TestNoelGateD_StasisImmunity_InstantBoxKill_NoDoubleCDR_RespawnReseal_AndGenerationGuard(t *testing.T) {
	now := int64(80000)
	bs, n := newNoelUnitState(now)
	n.clock = func() int64 { return now }

	// 1. ExactCooldown=true on Space (CDRPct=0.60 -> 10000ms scaled once) and unscaled 1500ms E/R gap CD
	ctx := makeNoelCtx(bs, 104, 500, 500, nil, nil, now)
	ctx.CDRPct = 0.60
	eCast := n.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eCast.Cooldowns) != 1 || eCast.Cooldowns[0].CooldownMS != noelGapCDMS || !eCast.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected unscaled 1500ms ExactCooldown E gap CD, got %+v", eCast.Cooldowns)
	}
	_ = n.interruptReadyLocked(104)
	spMiss := n.OnUseSkill(ctx, 2, 0, 900, 500)
	spMissRes := spMiss.Fires[len(spMiss.Fires)-1].OnEnd(1460, 500)
	if len(spMissRes.Cooldowns) != 1 || spMissRes.Cooldowns[0].CooldownMS != 10000 || !spMissRes.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected single-scaled ExactCooldown Space CD=10000 at CDR=0.60, got %+v", spMissRes.Cooldowns)
	}
	// Skinned NPC template IDs skipped by E beam (613303, 20008, 20018)
	if bs.allowsBulletNPCLocked(&MapNPC{ID: 55, Camp: 2, Type: 5, Template: 613303, MaxHP: 6000, HP: 6000, Alive: true}, false, false, true, noelESkipNPCs) {
		t.Fatal("expected skinned NoelBox 613303 to be skipped by Noel E")
	}

	// 2. Box stasis immunity (damage, DoT, wall slam, heal, shield, CC-resist on 329305)
	snaps := []ActorPosSnapshot{
		{ID: 104, Camp: 1, X: 500, Y: 500, HP: 2575, MaxHP: 2575, Alive: true},
		{ID: 204, Camp: 2, X: 800, Y: 500, HP: 4000, MaxHP: 5000, Alive: true},
	}
	now += 30000
	sp2 := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now), 2, 0, 900, 500)
	hitCtx := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+200)
	hitCtx.TargetX, hitCtx.TargetY = 800, 500
	hitCtx.ChainHop = sp2.Fires[len(sp2.Fires)-1].ChainHop
	hitRes := n.OnBulletHit(hitCtx, noelSkillSpace, 204)
	hitRes.Buffs[1].OnApplied(1)

	now += 830
	// Put CC-resist (323402) and Silence-immune (357103) + Dracula DoT on 204 beforehand
	bs.ApplyBuff(BuffEvent{TargetID: 204, TemplateID: 323402, Stacks: 1, DurationMS: 10000}, 204, now-100)
	bs.ApplyBuff(BuffEvent{TargetID: 204, TemplateID: 357103, Stacks: 1, DurationMS: 10000}, 204, now-100)
	boxRes := hitRes.Delayed[0].RunEx(&DelayedContext{
		Actors: snaps, IsTargetAlive: hitCtx.IsTargetAlive, TargetGen: hitCtx.TargetGen,
		HasBuffFrom: func(tid, bid, cid uint32) bool { return true }, BuffVersion: func(tid, bid uint32) uint64 { return 1 },
	})
	boxRes.Objects[0].OnSpawned(999)
	for _, bf := range boxRes.Buffs {
		applied, dur, _ := bs.applyBuffLocked(bf, 104, now)
		if !bf.Remove && (!applied || dur != 8500) {
			t.Fatalf("expected NoelBox lock %d to apply full 8500ms past resist/immune, got applied=%v dur=%d", bf.TemplateID, applied, dur)
		}
	}
	if !IsSchoolImmuneLocked(bs.States[204], "true", now) || !IsSchoolImmuneLocked(bs.States[204], "physical", now) {
		t.Fatal("expected 329304 NoelBox stasis to grant IsSchoolImmuneLocked=true")
	}
	if _, _, healed := bs.HealMaxHPPct(204, 0.25, now); healed {
		t.Fatal("expected 329304 stasis to block HealMaxHPPct")
	}
	if _, shielded := bs.AddNamedShield(204, 329114, 0, 0.20, 3000, now); shielded {
		t.Fatal("expected 329304 stasis to block AddNamedShield")
	}
	if okAlly, _, _ := bs.applyBuffLocked(BuffEvent{TargetID: 204, TemplateID: 329113, Stacks: 1, DurationMS: 2000}, 204, now); okAlly {
		t.Fatal("expected 329304 stasis to block new allied buffs")
	}

	// 3. Caster Noel dies & respawns before box ends -> OnSpawnResult must re-seal Space (329311)
	kCtx := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+100)
	kCtx.Killed = true
	_ = n.OnTakeDamage(kCtx, 205, 5000, false)
	n.OnSpawn(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+200))
	resp := n.OnSpawnResult(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+200))
	foundSeal := false
	for _, b := range resp.Buffs {
		if b.TemplateID == noelBuffBoxSeal && !b.Remove {
			foundSeal = true
		}
	}
	if !foundSeal {
		t.Fatalf("expected respawned Noel while box active to re-apply 329311 seal, got %+v", resp.Buffs)
	}

	// 4. Instant NoelBox kill before first OnTick ever sets seenAlive=true (foundInNPCs && !foundAlive) releases immediately + removes 329311
	relImm := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, []ActorPosSnapshot{{ID: 999, Alive: false, HP: 0}}, now+250), now+250)
	if len(relImm.UnfreezeCooldownTargetIDs) != 1 || len(relImm.Cooldowns) != 1 || !relImm.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected instant-killed NoelBox (not yet seenAlive) to release & unfreeze immediately, got %+v", relImm)
	}
	removedSeal := false
	for _, b := range relImm.Buffs {
		if b.Remove && b.TemplateID == noelBuffBoxSeal {
			removedSeal = true
		}
	}
	if !removedSeal {
		t.Fatalf("expected releaseBoxLocked after caster respawn to still remove 329311 seal, got %+v", relImm.Buffs)
	}

	// 5. Victim death / generation change clears FrozenCooldowns and skips UnfreezeCooldownTargetIDs
	now += 30000
	sp3 := n.OnUseSkill(makeNoelCtx(bs, 104, 500, 500, snaps, nil, now), 2, 0, 900, 500)
	hitCtx3 := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+200)
	hitCtx3.TargetX, hitCtx3.TargetY = 800, 500
	hitCtx3.ChainHop = sp3.Fires[len(sp3.Fires)-1].ChainHop
	hr3 := n.OnBulletHit(hitCtx3, noelSkillSpace, 204)
	hr3.Buffs[1].OnApplied(2)
	bs.SetSlotCooldown(204, 2, 15000, now+1000)
	b3 := hr3.Delayed[0].RunEx(&DelayedContext{
		Actors: snaps, IsTargetAlive: hitCtx3.IsTargetAlive, TargetGen: hitCtx3.TargetGen,
		HasBuffFrom: func(tid, bid, cid uint32) bool { return true }, BuffVersion: func(tid, bid uint32) uint64 { return 2 },
	})
	b3.Objects[0].OnSpawned(1000)
	bs.FreezeActorCooldowns(204, nil, now+1000)
	bs.handlePlayerKillDeathLocked(204, 104, 0, 800, 500, now+1200, false, &TickResult{})
	if _, _, ok := bs.PopFrozenActorCooldowns(204, now+1300); ok {
		t.Fatal("expected handlePlayerKillDeathLocked to clear FrozenCooldowns for dead victim")
	}
	relDead := n.OnTick(makeNoelCtx(bs, 104, 500, 500, snaps, []ActorPosSnapshot{{ID: 1000, Alive: true, HP: 6000}}, now+1300), now+1300)
	if len(relDead.UnfreezeCooldownTargetIDs) != 0 || len(relDead.Cooldowns) != 1 {
		t.Fatalf("expected dead boxed target to skip UnfreezeCooldownTargetIDs while starting Noel 25s CD, got %+v", relDead)
	}

	// 6. Stasis blocks positive Daredevil 391113 ledger settle, repair box, 412 heal drop, and AddShieldAt; Death Round reset clears Round 1 Noel state & NPCs
	bs.States[205].HP = 2500
	bs.States[205].MaxHP = 5000
	bs.ApplyBuff(BuffEvent{TargetID: 205, CasterID: 205, TemplateID: 391113, Stacks: 1, DurationMS: 1000}, 205, now)
	bs.States[205].LedgerHealing = 800
	bs.ApplyBuff(BuffEvent{TargetID: 205, CasterID: 104, TemplateID: 329304, Stacks: 1, DurationMS: 5000}, 104, now)
	if _, gotSh := bs.AddShieldAt(205, 500, 0, now); gotSh {
		t.Fatal("expected AddShieldAt blocked while target has 329304 stasis")
	}
	bs.NPCs = map[uint32]*MapNPC{
		7001:                {ID: 7001, Type: 6, Camp: 2, Alive: true, HP: 500, MaxHP: 500, RepairTarget: 205, RepairTicksLeft: 3, RepairNextAt: now + 1000},
		(uint32(5) << 26) | 9: {ID: (uint32(5) << 26) | 9, Type: 5, Template: 329303, Camp: 1, Alive: true, HP: 6000, MaxHP: 6000, PvpKind: "summon"},
	}
	bs.Drops = map[uint32]*MapDrop{
		11: {ID: 11, Template: 412, X: 900, Y: 500},
	}
	pos205 := map[uint32]*MemberPos{
		104: {X: 500, Y: 500},
		205: {X: 900, Y: 500},
	}
	bs.TickAt(now+1050, pos205)
	if bs.States[205].HP != 2500 {
		t.Fatalf("expected 329304 stasis to block positive 391113 ledger settle, repair box, and 412 heal drop, got HP=%d", bs.States[205].HP)
	}

	// Death Mode BO3 round reset: clears dynamic kind-5 NPCs + FrozenCooldowns, bumps Generation, and wipes Round 1 Noel pending/active boxes
	bs.ModeType = 4
	genPre := bs.GetMemberGen(205)
	bs.FreezeActorCooldowns(205, nil, now+1050)
	resetTR := &TickResult{}
	bs.resetDeathRoundLocked(pos205, now+1200, resetTR)
	if bs.GetMemberGen(205) != genPre+1 {
		t.Fatalf("expected resetDeathRoundLocked to increment Generation (%d -> %d)", genPre, bs.GetMemberGen(205))
	}
	if _, _, stillFrozen := bs.PopFrozenActorCooldowns(205, now+1200); stillFrozen {
		t.Fatal("expected resetDeathRoundLocked to clear FrozenCooldowns")
	}
	if bs.NPCs[(uint32(5)<<26)|9] != nil {
		t.Fatal("expected resetDeathRoundLocked to delete Round 1 kind-5 NoelBox NPC")
	}
	rrCtx := makeNoelCtx(bs, 104, 500, 500, snaps, nil, now+1200)
	rrCtx.RoundReset = true
	n.OnSpawn(rrCtx)
	if n.spaceLockedByBoxLocked() {
		t.Fatal("expected Noel OnSpawn(RoundReset: true) to clear Round 1 space/box state")
	}
}
