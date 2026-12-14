package game

import (
	"math"
	"testing"
)

func newDraculaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 107,
		TankID:  10000057,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		HP:      2425,
		MaxHP:   2425,
		Config: &TankConfig{
			HP:         2425,
			MP:         100,
			MoveSpeed:  165,
			FireRateMS: 850,
			Combat: CombatStats{
				Attack:    238,
				Armor:     155,
				Pierce:    24,
				EnergyAtk: 107,
				EnergyDef: 182,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func newDraculaBattleState(now int64) (*BattleState, *DraculaBehavior) {
	bs := NewBattleState(180000)
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(107, 2425, 1, 10000057, 500, 500)
	bs.AddMember(207, 3000, 2, 10000019, 600, 500)
	bs.AddMember(108, 3000, 1, 10000019, 550, 500)
	d := NewTankBehavior(10000057).(*DraculaBehavior)
	return bs, d
}

func applyActionBuffsToBS(bs *BattleState, casterID uint32, buffs []BuffEvent, now int64) {
	for _, b := range buffs {
		if b.InstID == 0 {
			b.InstID = b.TemplateID
		}
		if b.CasterID != 0 {
			bs.ApplyBuff(b, b.CasterID, now)
		} else {
			bs.ApplyBuff(b, casterID, now)
		}
		if !b.Remove && b.OnApplied != nil {
			b.OnApplied(bs.BuffVersion(b.TargetID, b.TemplateID))
		}
	}
}

func TestDraculaRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000057)
	db, ok := b.(*DraculaBehavior)
	if !ok {
		t.Fatalf("expected *DraculaBehavior, got %T", b)
	}
	now := int64(10000)
	db.clock = func() int64 { return now }

	ctx := newDraculaTestCtx()
	ctx.Actors = []ActorPosSnapshot{
		{ID: 107, Camp: 1, X: 500, Y: 500, HP: 2425, MaxHP: 2425, Alive: true},
		{ID: 207, Camp: 2, X: 600, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
	}
	db.OnSpawn(ctx)

	tick := db.OnTick(ctx, now)
	if len(tick.Buffs) != len(drPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on spawn, got %+v", len(drPassiveBuffs), tick.Buffs)
	}

	// Basic attack: fixed 408px range even on short click (520,500)
	basic := db.OnUseSkill(ctx, 0, 0, 520, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != drBasicSonic || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic {
		t.Fatalf("unexpected basic sonic fire: %+v", basic.Fires)
	}
	if basic.Fires[0].DestX != 908 || basic.Fires[0].DestY != 500 || basic.Fires[0].Speed != 583 {
		t.Fatalf("expected fixed 408px sonic fire to (908,500) spd=583, got %+v", basic.Fires[0])
	}

	// OnBulletHit: NO instant heal (HealSelfMaxPct == 0), grants 332112 self + 332111 target ONLY on HP loss
	hitNoLoss := db.OnBulletHit(&ActorContext{ActorID: 107, HasHPLoss: true, HPLoss: 0}, drBasicSonic, 207)
	if len(hitNoLoss.Buffs) != 0 {
		t.Fatalf("expected shield-blocked basic hit (HPLoss=0) NOT to trigger _dot, got %+v", hitNoLoss.Buffs)
	}
	hitBasic := db.OnBulletHit(&ActorContext{ActorID: 107, HasHPLoss: true, HPLoss: 150}, drBasicSonic, 207)
	if hitBasic.HealSelfMaxPct != 0 || len(hitBasic.Buffs) != 2 {
		t.Fatalf("expected 332112+332111 buffs without instant HealSelfMaxPct, got %+v", hitBasic)
	}
	hitMonster := db.OnBulletHit(&ActorContext{ActorID: 107, HasHPLoss: true, HPLoss: 150, NonTankTarget: true, NonTankMonster: true}, drBasicSonic, 9001)
	if len(hitMonster.Buffs) != 1 || hitMonster.Buffs[0].TargetID != 107 || hitMonster.Buffs[0].TemplateID != drBuffRegen {
		t.Fatalf("expected self 332112 regen on monster hit, got %+v", hitMonster.Buffs)
	}
	hitProp := db.OnBulletHit(&ActorContext{ActorID: 107, HasHPLoss: true, HPLoss: 150, NonTankTarget: true, NonTankMonster: false}, drBasicSonic, 9002)
	if len(hitProp.Buffs) != 0 {
		t.Fatalf("expected crate/prop NOT to trigger _dot, got %+v", hitProp.Buffs)
	}

	// E bat form: initial 0.68x -> 6 waves 0.66x -> end burst 0.95x
	eRes := db.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.AreaHits) != 1 || math.Abs(eRes.AreaHits[0].RawOverride-238*0.68) > 0.01 || len(eRes.SlotSwaps) != 1 {
		t.Fatalf("unexpected E bat cast: %+v", eRes)
	}
	for w := 1; w <= 6; w++ {
		now += 500
		bt := db.OnTick(ctx, now)
		if len(bt.Fires) != 1 || bt.Fires[0].Template != drBulletBat || math.Abs(bt.Fires[0].RawOverride-238*0.66) > 0.01 || !bt.Fires[0].ThroughWalls || bt.Fires[0].TargetID != 207 {
			t.Fatalf("wave %d expected 0.66x homing ThroughWalls bat fire on 207, got %+v", w, bt.Fires)
		}
		if w == 6 && (len(bt.AreaHits) != 1 || math.Abs(bt.AreaHits[0].RawOverride-238*0.95) > 0.01) {
			t.Fatalf("expected 0.95x end bat burst at wave 6, got %+v", bt.AreaHits)
		}
	}

	// Space ritual 1.5s -> 3.58x
	now += 100
	sp := db.OnUseSkill(ctx, 2, 207, 600, 500)
	if len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 || len(sp.Moves) != 2 {
		t.Fatalf("unexpected Space ritual cast: %+v", sp)
	}
	now += 1550
	spEnd := db.OnTick(ctx, now)
	if len(spEnd.AreaHits) != 1 || math.Abs(spEnd.AreaHits[0].RawOverride-238*3.58) > 0.01 || len(spEnd.Skills) != 1 || spEnd.Skills[0].Ready != 0 {
		t.Fatalf("expected 3.58x ritual hit + ready=0 at +1500ms, got %+v", spEnd)
	}

	// R blood link 5s -> starts 5s CD on cast and sets 6000ms CD on link expiry
	now += 100
	rRes := db.OnUseSkill(ctx, 10, 207, 600, 500)
	if rRes.BypassCooldown || len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 5000 || len(rRes.Buffs) != 2 {
		t.Fatalf("unexpected R link cast: %+v", rRes)
	}
	now += 5000
	rEnd := db.OnTick(ctx, now)
	if len(rEnd.Cooldowns) != 1 || rEnd.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected 6000ms R cooldown on link expiry, got %+v", rEnd.Cooldowns)
	}
}

func TestDraculaPassiveDotHotDynamicVampAndEBatDefenses(t *testing.T) {
	now := int64(20000)
	bs, d := newDraculaBattleState(now)
	d.clock = func() int64 { return now }
	bs.SetHP(107, 1212) // ~50% missing -> ~0.75 + 0.25 = 1.00x spell vamp
	bs.SetHP(207, 2500)

	// Stealth enemy at 100px (must be skipped) vs visible enemy at 200px vs out-of-range enemy at 400px
	bs.AddMember(208, 3000, 2, 10000019, 600, 500) // stealth
	bs.ApplyBuff(BuffEvent{TargetID: 208, TemplateID: 322201, InstID: 322201, DurationMS: 3000}, 208, now)
	bs.AddMember(209, 3000, 2, 10000019, 900, 500) // out of 360px range

	ctx := &ActorContext{
		RoomID:     1,
		ActorID:    107,
		TankID:     10000057,
		Camp:       1,
		PosX:       500,
		PosY:       500,
		HP:         1212,
		MaxHP:      2425,
		PhysAttack: 238,
		Config:     GetTankConfig(10000057),
		Actors: []ActorPosSnapshot{
			{ID: 107, Camp: 1, X: 500, Y: 500, HP: 1212, MaxHP: 2425, Alive: true},
			{ID: 207, Camp: 2, X: 600, Y: 500, HP: 2500, MaxHP: 3000, Alive: true},
			{ID: 208, Camp: 2, X: 550, Y: 500, HP: 3000, MaxHP: 3000, Alive: true, Untargetable: true},
			{ID: 209, Camp: 2, X: 900, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
		},
	}

	eRes := d.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.AreaHits) != 1 || eRes.AreaHits[0].Lifesteal < 0.74 {
		t.Fatalf("expected E initial spell vamp >= 0.74 at 50%% HP, got %+v", eRes.AreaHits)
	}
	applyActionBuffsToBS(bs, 107, eRes.Buffs, now)

	// Verify 332203 speed decay (+100% at 0ms -> +85% at 600ms -> +70% at 1200ms)
	spd0 := CalcMoveSpeedLocked(bs.States[107], 165, now)
	spd600 := CalcMoveSpeedLocked(bs.States[107], 165, now+600)
	if spd0 != 330 || spd600 != 305 {
		t.Fatalf("expected decaying speed 330 at 0ms and 305 at +600ms, got %d, %d", spd0, spd600)
	}
	// Verify 332205 physical-only immunity & 332206 basic-only projectile block
	if !IsSchoolImmuneLocked(bs.States[107], "physical", now) || IsSchoolImmuneLocked(bs.States[107], "energy", now) {
		t.Fatalf("expected 332205 physical-only immunity")
	}
	if blk, _ := CheckProjectileBlockedLocked(bs.States[107], true, now); !blk {
		t.Fatalf("expected 332206 to block basic projectiles")
	}
	if blk, _ := CheckProjectileBlockedLocked(bs.States[107], false, now); blk {
		t.Fatalf("expected 332206 NOT to block skill projectiles")
	}
	if bs.CanCastSlot(107, 0, now+600) || bs.CanCastSlot(107, 2, now+600) || !bs.CanCastSlot(107, 1, now+600) {
		t.Fatalf("expected bat form ValB=61 to ban basic/Space/R and allow slot 1 after 500ms")
	}

	// Execute E initial 0.68x AreaHit via real BattleState
	positions := map[uint32]*MemberPos{
		107: {X: 500, Y: 500},
		207: {X: 600, Y: 500},
		208: {X: 550, Y: 500},
		209: {X: 900, Y: 500},
	}
	tr, hitPlayers := bs.ApplyAreaHit(107, 1, eRes.AreaHits[0], positions, now)
	if bs.States[207].HP >= 2500 || bs.States[209].HP != 3000 || len(hitPlayers) == 0 {
		t.Fatalf("expected E initial 0.68x physical to damage 207 (not out-of-range 209), hitPlayers=%v hp207=%d hp209=%d", hitPlayers, bs.States[207].HP, bs.States[209].HP)
	}
	if len(tr.HpDeltas) == 0 || bs.States[107].HP <= 1212 {
		t.Fatalf("expected dynamic spell vamp to heal Dracula above 1212, got HP=%d", bs.States[107].HP)
	}
	// Apply 332111 DoT & 332112 HoT triggered by HPLoss
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: drBuffDot, InstID: drBuffDot, DurationMS: 3000}, 107, now)
	if cb := eRes.AreaHits[0].OnAreaHitHPLoss(len(hitPlayers)); len(cb.Buffs) != 1 || cb.Buffs[0].TemplateID != drBuffRegen {
		t.Fatalf("expected OnAreaHitHPLoss to emit 332112 regen buff, got %+v", cb.Buffs)
	} else {
		applyActionBuffsToBS(bs, 107, cb.Buffs, now)
	}

	// Wave 1 bat skips stealth 208 & out-of-range 209, hits 207
	w1 := eRes.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, HP: bs.States[107].HP, MaxHP: 2425,
		Actors: ctx.Actors,
	})
	if len(w1.Fires) != 1 || w1.Fires[0].TargetID != 207 || w1.Fires[0].MissingHPLifesteal != 1.0 {
		t.Fatalf("expected Wave 1 homing bat on 207 with MissingHPLifesteal=1.0, got %+v", w1.Fires)
	}

	// Tick BattleState at +1000, +2000, +3000 -> verify 332111 (1% MaxHP true DoT = 30) & 332112 (1% MaxHP HoT = 24)
	hp207PreDot := bs.States[207].HP
	hp107PreHot := bs.States[107].HP
	for _, dt := range []int64{1000, 2000, 3000} {
		bs.TickAt(now+dt, positions)
	}
	if lostDot := hp207PreDot - bs.States[207].HP; lostDot != 90 {
		t.Fatalf("expected 3 ticks of 1%% MaxHP (30*3=90) true DoT from 332111, lost=%d", lostDot)
	}
	if gainedHot := bs.States[107].HP - hp107PreHot; gainedHot != 72 {
		t.Fatalf("expected 3 ticks of 1%% MaxHP (24*3=72) HoT from 332112, gained=%d", gainedHot)
	}
}

func TestDraculaSpaceRitualSwapAthenaFloorAndInterrupts(t *testing.T) {
	now := int64(30000)
	bs, d := newDraculaBattleState(now)
	d.clock = func() int64 { return now }

	// 1. Ally swap: Dracula 20% HP <-> Ally 108 80% HP -> swapped symmetrically, no 3.58x damage
	bs.SetHP(107, 485)  // 20% of 2425
	bs.SetHP(108, 2400) // 80% of 3000
	castCtx := &ActorContext{
		RoomID: 1, ActorID: 107, TankID: 10000057, Camp: 1, PosX: 500, PosY: 500,
		HP: 485, MaxHP: 2425, PhysAttack: 238, Config: GetTankConfig(10000057),
		Actors: []ActorPosSnapshot{
			{ID: 107, Camp: 1, X: 500, Y: 500, HP: 485, MaxHP: 2425, Alive: true},
			{ID: 108, Camp: 1, X: 550, Y: 500, HP: 2400, MaxHP: 3000, Alive: true},
			{ID: 207, Camp: 2, X: 600, Y: 500, HP: 2700, MaxHP: 3000, Alive: true},
		},
		TargetGen: func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
	}
	spAlly := d.OnUseSkill(castCtx, 2, 108, 550, 500)
	applyActionBuffsToBS(bs, 107, spAlly.Buffs, now)
	if bs.CanMove(107, now) || bs.CanMove(108, now) || bs.CanCastSlot(107, 0, now) || bs.CanCastSlot(108, 0, now) {
		t.Fatalf("expected 332311/332313 to immobilize & silence both Dracula and target during windup")
	}
	now += 1500
	resAlly := spAlly.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, HP: 485, MaxHP: 2425,
		Actors: castCtx.Actors,
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now) },
	})
	if len(resAlly.AreaHits) != 0 || resAlly.SetSelfHP != 1940 || len(resAlly.TargetSetHPs) != 1 || resAlly.TargetSetHPs[0].HP != 600 {
		t.Fatalf("expected clean ally swap self->1940 ally->600 with 0 damage, got %+v", resAlly)
	}
	applyActionBuffsToBS(bs, 107, resAlly.Buffs, now)
	if !bs.CanMove(107, now) || !bs.CanMove(108, now) {
		t.Fatalf("expected 332311/332313 unlock after ritual completion")
	}

	// 2. Enemy swap with lower self HP (20% vs 90%) -> MinSwapOffset subtracts swap deficit from 3.58x physical
	now += 100
	bs.SetHP(107, 485)
	bs.SetHP(207, 2700)
	spEnemy := d.OnUseSkill(castCtx, 2, 207, 600, 500)
	now += 1500
	resEnemy := spEnemy.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500, HP: 485, MaxHP: 2425,
		Actors:        castCtx.Actors,
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now) },
	})
	// Enemy swap target: 20% of 3000 = 600 (swapLoss = 2700-600 = 2100); self rises to 90% = 2183
	if resEnemy.SetSelfHP != 2183 || len(resEnemy.TargetSetHPs) != 1 || resEnemy.TargetSetHPs[0].HP != 600 || len(resEnemy.AreaHits) != 1 || resEnemy.AreaHits[0].MinSwapOffset != 2100 {
		t.Fatalf("expected enemy swap self->2183 enemy->600 offset=2100, got %+v", resEnemy)
	}
	bs.SetHP(107, resEnemy.SetSelfHP)
	bs.SetHP(207, resEnemy.TargetSetHPs[0].HP)
	_, hit207 := bs.ApplyAreaHit(107, 1, resEnemy.AreaHits[0], map[uint32]*MemberPos{107: {X: 500, Y: 500}, 207: {X: 600, Y: 500}}, now)
	if len(hit207) != 0 || bs.States[207].HP != 600 {
		t.Fatalf("expected 3.58x damage (<2100) minus MinSwapOffset=2100 to deal 0 extra damage, got hit=%v HP=%d", hit207, bs.States[207].HP)
	}

	// 3. Root (36) & R-only BanActions (ValB=8) do NOT interrupt; Stun (30), Ban (ValB=4/ValB=0/ValB=30), Stasis (56), and Push (0) DO interrupt with 6000ms CD
	for _, caseSpec := range []struct {
		tpl       uint32
		interrupt bool
	}{
		{331204, false}, // Root 36 does NOT interrupt Dracula Space
		{352407, false}, // BanActions ValB=8 (slot 10 only) does NOT interrupt Space
		{216, true},     // Stun 30 interrupts Space
		{329311, true},  // BanActions ValB=4 (Space slot) interrupts Space
		{334411, true},  // BanActions ValB=30 (includes bit 4) interrupts Space
		{50349, true},   // BanSkills ValB=0 interrupts Space
		{354404, true},  // Stasis/Exile 56 interrupts Space
		{0, true},       // Push displacement (MoveType=1) interrupts Space
	} {
		now += 100
		_ = d.OnUseSkill(castCtx, 2, 207, 600, 500)
		intRes := d.OnControl(castCtx, 207, caseSpec.tpl)
		if (len(intRes.SkillStops) > 0) != caseSpec.interrupt {
			t.Fatalf("tpl=%d expected interrupt=%v, got %+v", caseSpec.tpl, caseSpec.interrupt, intRes)
		}
		if caseSpec.interrupt {
			if len(intRes.Cooldowns) != 1 || intRes.Cooldowns[0].CooldownMS != 6000 {
				t.Fatalf("expected 6000ms break cooldown on interrupt, got %+v", intRes.Cooldowns)
			}
		} else {
			_ = d.OnTargetDeath(castCtx, 207)
		}
	}
}

func TestDraculaRLinkStatLoansCleanseAndTetherBreak(t *testing.T) {
	now := int64(40000)
	bs, d := newDraculaBattleState(now)
	d.clock = func() int64 { return now }

	// Target has 400 Attack & 200 Armor via TankConfig + bonus
	bs.States[207].BonusATK = 162   // 238? Check 207 TankConfig Attack -> let's measure before/after delta cleanly
	baseTgtAtk := bs.GetEffectivePhysAttack(207, now)
	baseTgtArm := bs.GetEffectivePhysArmor(207, now)
	baseSelfAtk := bs.GetEffectivePhysAttack(107, now)
	baseSelfArm := bs.GetEffectivePhysArmor(107, now)

	snapActors := func(tx int16) []ActorPosSnapshot {
		return []ActorPosSnapshot{
			{ID: 107, Camp: 1, X: 500, Y: 500, HP: bs.States[107].HP, MaxHP: bs.States[107].MaxHP, Alive: true, PhysAttack: bs.GetEffectivePhysAttack(107, now), PhysArmor: bs.GetEffectivePhysArmor(107, now)},
			{ID: 207, Camp: 2, X: tx, Y: 500, HP: bs.States[207].HP, MaxHP: bs.States[207].MaxHP, Alive: true, PhysAttack: bs.GetEffectivePhysAttack(207, now), PhysArmor: bs.GetEffectivePhysArmor(207, now)},
		}
	}

	rCtx := &ActorContext{
		RoomID: 1, ActorID: 107, TankID: 10000057, Camp: 1, PosX: 500, PosY: 500,
		HP: 2425, MaxHP: 2425, PhysAttack: baseSelfAtk, Config: GetTankConfig(10000057),
		Actors:    snapActors(620),
		TargetGen: func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
	}
	rCast := d.OnUseSkill(rCtx, 10, 207, 620, 500)
	applyActionBuffsToBS(bs, 107, rCast.Buffs, now)
	if bs.CanCastSlot(107, 2, now) || bs.CanCastSlot(107, 10, now) {
		t.Fatalf("expected 332402 to lock Space and R during active link")
	}

	// Advance +1000ms -> Tick 1 applies 10% ATK & Armor loan bilaterally & 1.0x pre-loan ATK
	now += 1000
	t1Ctx := *rCtx
	t1Ctx.PhysAttack = bs.GetEffectivePhysAttack(107, now)
	t1Ctx.Actors = snapActors(620)
	t1Ctx.HasBuffFrom = func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now) }
	t1Ctx.BuffVersion = func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) }
	t1Ctx.IsTargetAlive = func(tid uint32) bool { return bs.IsAlive(tid) }
	t1Res := d.OnTick(&t1Ctx, now)
	applyActionBuffsToBS(bs, 107, t1Res.Buffs, now)

	expLoanAtk := baseTgtAtk * 0.10
	expLoanArm := baseTgtArm * 0.10
	if math.Abs((bs.GetEffectivePhysAttack(107, now)-baseSelfAtk)-expLoanAtk) > 0.01 ||
		math.Abs((baseTgtAtk-bs.GetEffectivePhysAttack(207, now))-expLoanAtk) > 0.01 ||
		math.Abs((bs.GetEffectivePhysArmor(107, now)-baseSelfArm)-expLoanArm) > 0.01 ||
		math.Abs((baseTgtArm-bs.GetEffectivePhysArmor(207, now))-expLoanArm) > 0.01 {
		t.Fatalf("stat loan mismatch: selfAtk=%v->%v tgtAtk=%v->%v selfArm=%v->%v tgtArm=%v->%v",
			baseSelfAtk, bs.GetEffectivePhysAttack(107, now), baseTgtAtk, bs.GetEffectivePhysAttack(207, now),
			baseSelfArm, bs.GetEffectivePhysArmor(107, now), baseTgtArm, bs.GetEffectivePhysArmor(207, now))
	}

	// Distance > 360px breaks link with 6000ms CD and refreshes 1500ms trailing loan
	now += 100
	t1Ctx.Actors = snapActors(900) // dist 400 > 360
	brkRes := d.OnTick(&t1Ctx, now)
	applyActionBuffsToBS(bs, 107, brkRes.Buffs, now)
	if len(brkRes.Cooldowns) != 1 || brkRes.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected 6000ms CD on link distance break, got %+v", brkRes.Cooldowns)
	}
	if math.Abs((bs.GetEffectivePhysAttack(107, now+1400)-baseSelfAtk)-expLoanAtk) > 0.01 {
		t.Fatalf("expected stat loan to persist for 1.5s after tether break")
	}
	if math.Abs(bs.GetEffectivePhysAttack(107, now+1600)-baseSelfAtk) > 0.01 {
		t.Fatalf("expected stat loan to expire cleanly after 1500ms")
	}
}

func TestDraculaGateDFindingRegressions(t *testing.T) {
	now := int64(50000)
	bs, d := newDraculaBattleState(now)
	d.clock = func() int64 { return now }

	// Finding 1: 332111 DoT must NOT consume MapShieldHits (30101)
	bs.States[207].MapShieldHits = 2
	hp207Pre := bs.States[207].HP
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: drBuffDot, InstID: drBuffDot, DurationMS: 3000}, 107, now)
	bs.TickAt(now+1000, map[uint32]*MemberPos{107: {X: 500, Y: 500}, 207: {X: 600, Y: 500}})
	if bs.States[207].MapShieldHits != 2 || bs.States[207].HP >= hp207Pre {
		t.Fatalf("expected 332111 true DoT to bypass & preserve MapShieldHits=2 (%d) and deal DoT dmg (%d -> %d)",
			bs.States[207].MapShieldHits, hp207Pre, bs.States[207].HP)
	}

	// Finding 2 & 3 & 8b: Human basic has Slot 0 server CooldownEvent; E skips IsStructure; ValB=12 (Ban Space/R) does NOT block E2 cancel
	ctx := newDraculaTestCtx()
	ctx.CanCastSlot = func(s uint8) bool { return s != 2 && s != 10 } // simulates enemy BanActions ValB=12
	ctx.Controlled = true                                            // HasHardControl returns true for ValB=12
	basic := d.OnUseSkill(ctx, 0, 0, 800, 500)
	expSlot0CD := BasicFireCooldownMS(ctx)
	if len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 || basic.Cooldowns[0].CooldownMS != expSlot0CD || !basic.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected human basic attack to emit %dms Slot 0 CooldownEvent, got %+v", expSlot0CD, basic.Cooldowns)
	}
	tgtID, _, _, found := drFindNearestBatTarget(
		[]ActorPosSnapshot{{ID: 207, Camp: 2, X: 700, Y: 500, Alive: true}},
		[]ActorPosSnapshot{{ID: 9901, Camp: 2, X: 540, Y: 500, Alive: true, IsStructure: true}},
		107, 1, 500, 500,
	)
	if !found || tgtID != 207 {
		t.Fatalf("expected bat targeting to skip closer IsStructure=true 9901 and lock tank 207, got found=%v id=%d", found, tgtID)
	}
	eRes := d.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.SlotSwaps) != 1 {
		t.Fatalf("expected E activation, got %+v", eRes)
	}
	now += 550
	cancelRes := d.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(cancelRes.AreaHits) != 1 || len(cancelRes.SlotSwaps) != 1 || cancelRes.SlotSwaps[0].SkillID != drSkillE {
		t.Fatalf("expected E2 cancel allowed despite enemy ValB=12 on Space/R, got %+v", cancelRes)
	}

	// Finding 4: MinSwapOffset deducted BEFORE Groot 416313 heal-convert & 368414 ward consumption
	bs.SetHP(207, 1000)
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: 416313, InstID: 416313, DurationMS: 3000}, 207, now)
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: 368414, InstID: 368414, DurationMS: 3000}, 207, now)
	bs.ApplyAreaHit(107, 1, AreaHitEvent{
		Shape: "circle", TargetID: 207, StartX: 500, StartY: 500, Radius: 264, School: "physical", RawOverride: 800, MinSwapOffset: 2000,
	}, map[uint32]*MemberPos{107: {X: 500, Y: 500}, 207: {X: 600, Y: 500}}, now)
	if bs.States[207].HP != 1000 || !bs.HasBuffFromCaster(207, 368414, 207, now) {
		t.Fatalf("expected MinSwapOffset>=dmg to prevent Groot 416313 heal and preserve 368414 ward, got HP=%d hasWard=%v",
			bs.States[207].HP, bs.HasBuffFromCaster(207, 368414, 207, now))
	}

	// Finding 5 & 6 & 8a: IsHarmfulControlBuff on 354404/367303; Cleanse & trailing OnTargetDeath remove R loans
	if !bs.IsHarmfulControlBuff(207, BuffEvent{TargetID: 107, TemplateID: 354404}) || !bs.IsHarmfulControlBuff(207, BuffEvent{TargetID: 107, TemplateID: 367303}) {
		t.Fatal("expected IsHarmfulControlBuff true for EffectType 56 stasis 354404 and 367303")
	}
	baseAtk := bs.GetEffectivePhysAttack(107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 107, TemplateID: drBuffRSelf, InstID: drBuffRSelf, DurationMS: 5000}, 107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: drSkillR, InstID: drSkillR, DurationMS: 5000}, 107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 107, TemplateID: drLoanSelfBuffs[0], InstID: drLoanSelfBuffs[0], DurationMS: 1500, CustomFlatBonus: 30, HasCustomFlatBonus: true}, 107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: drLoanTargetBuffs[0], InstID: drLoanTargetBuffs[0], DurationMS: 1500, CustomFlatBonus: -30, HasCustomFlatBonus: true}, 107, now)
	bs.Cleanse(207, now)
	if math.Abs(bs.GetEffectivePhysAttack(107, now)-baseAtk) > 0.01 || bs.HasBuffFromCaster(107, drBuffRSelf, 107, now) {
		t.Fatalf("expected target Cleanse to clear R link & Dracula loan immediately, ATK=%v base=%v", bs.GetEffectivePhysAttack(107, now), baseAtk)
	}
	// Simulate distance break trailing loan then victim death during 1.5s window
	d.mu.Lock()
	d.linkActive = true
	d.linkSeq++
	d.linkTargetID = 207
	d.loanApplied = true
	d.loanAtk = 30
	d.loanArm = 15
	d.mu.Unlock()
	_ = d.endLinkExLocked(107, false, true)
	deathRes := d.OnTargetDeath(ctx, 207)
	if len(deathRes.Buffs) != 2 || !deathRes.Buffs[0].Remove {
		t.Fatalf("expected OnTargetDeath during trailing 1.5s window to clear Dracula loan buffs, got %+v", deathRes.Buffs)
	}

	// Gate D Round 2 Finding 1: R stat loans (+/- ATK & Armor) MUST affect real bullet and AoE damage (HP loss), not just getters
	bs, d = newDraculaBattleState(now)
	bs.Bullets = make(map[uint32]*BulletFlight)
	posLoan := map[uint32]*MemberPos{107: {X: 500, Y: 500}, 207: {X: 600, Y: 500}}
	// Baseline AoE & bullet damage without loan
	bs.ApplyAreaHit(107, 1, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 600, DestY: 500, Radius: 240, School: "physical", DamageMult: 1.0,
	}, posLoan, now)
	baseAoeLoss := 3000 - bs.States[207].HP

	bs.SetHP(207, 3000)
	bs.Bullets[9101] = &BulletFlight{
		OwnerID: 107, Camp: 1, Template: drBasicSonic, StartX: 500, StartY: 500, DestX: 750, DestY: 500,
		Speed: 800, StartTime: now, LifeMS: 500, HitRadius: 20, Power: 238, School: "physical", Basic: true, DamageMult: 1.0,
	}
	bs.TickAt(now+200, posLoan)
	baseBulletLoss := 3000 - bs.States[207].HP

	// Enemy attacking Dracula baseline
	now += 250
	bs.SetHP(107, 2425)
	bs.Bullets[9102] = &BulletFlight{
		OwnerID: 207, Camp: 2, Template: 300100, StartX: 600, StartY: 500, DestX: 350, DestY: 500,
		Speed: 800, StartTime: now, LifeMS: 500, HitRadius: 20, Power: 238, School: "physical", Basic: true, DamageMult: 1.0,
	}
	bs.TickAt(now+200, posLoan)
	baseIncomingLoss := 2425 - bs.States[107].HP

	// Apply R loans (+60 ATK / +40 Armor on Dracula 107; -60 ATK / -40 Armor on enemy 207)
	now += 300
	bs.ApplyBuff(BuffEvent{TargetID: 107, TemplateID: drLoanSelfBuffs[0], InstID: drLoanSelfBuffs[0], DurationMS: 1500, CustomFlatBonus: 60, HasCustomFlatBonus: true}, 107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 107, TemplateID: drLoanSelfBuffs[1], InstID: drLoanSelfBuffs[1], DurationMS: 1500, CustomFlatBonus: 40, HasCustomFlatBonus: true}, 107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: drLoanTargetBuffs[0], InstID: drLoanTargetBuffs[0], DurationMS: 1500, CustomFlatBonus: -60, HasCustomFlatBonus: true}, 107, now)
	bs.ApplyBuff(BuffEvent{TargetID: 207, TemplateID: drLoanTargetBuffs[1], InstID: drLoanTargetBuffs[1], DurationMS: 1500, CustomFlatBonus: -40, HasCustomFlatBonus: true}, 107, now)

	bs.SetHP(207, 3000)
	bs.ApplyAreaHit(107, 1, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 600, DestY: 500, Radius: 240, School: "physical", DamageMult: 1.0,
	}, posLoan, now)
	loanAoeLoss := 3000 - bs.States[207].HP

	bs.SetHP(207, 3000)
	bs.Bullets[9103] = &BulletFlight{
		OwnerID: 107, Camp: 1, Template: drBasicSonic, StartX: 500, StartY: 500, DestX: 750, DestY: 500,
		Speed: 800, StartTime: now, LifeMS: 500, HitRadius: 20, Power: 238, School: "physical", Basic: true, DamageMult: 1.0,
	}
	bs.TickAt(now+200, posLoan)
	loanBulletLoss := 3000 - bs.States[207].HP

	now += 250
	bs.SetHP(107, 2425)
	bs.Bullets[9104] = &BulletFlight{
		OwnerID: 207, Camp: 2, Template: 300100, StartX: 600, StartY: 500, DestX: 350, DestY: 500,
		Speed: 800, StartTime: now, LifeMS: 500, HitRadius: 20, Power: 238, School: "physical", Basic: true, DamageMult: 1.0,
	}
	bs.TickAt(now+200, posLoan)
	loanIncomingLoss := 2425 - bs.States[107].HP

	if baseAoeLoss <= 0 || baseBulletLoss <= 0 || baseIncomingLoss <= 0 || loanAoeLoss <= baseAoeLoss || loanBulletLoss <= baseBulletLoss || loanIncomingLoss >= baseIncomingLoss {
		t.Fatalf("expected R stat loans to increase outgoing AoE/bullet HP loss (%d>%d, %d>%d) and reduce incoming HP loss (%d<%d)",
			loanAoeLoss, baseAoeLoss, loanBulletLoss, baseBulletLoss, loanIncomingLoss, baseIncomingLoss)
	}
}
