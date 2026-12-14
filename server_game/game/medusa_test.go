package game

import (
	"math"
	"testing"
)

func newMedusaTestBattle(now int64) (*BattleState, *MedusaBehavior, *ActorContext) {
	bs := NewBattleState(180000)
	bs.StartTime = now - 5000
	bs.AddMember(101, 2475, 1, 10000058, 500, 500)
	bs.SetMemberMP(101, 150, 150, 5, 1000)

	bs.AddMember(201, 5000, 2, 10000058, 700, 500)
	bs.SetMemberMP(201, 150, 150, 0, 0)
	bs.AddMember(202, 5000, 2, 10000019, 850, 500)
	bs.SetMemberMP(202, 50, 100, 0, 0)
	bs.AddMember(203, 5000, 2, 10000019, 1000, 500)
	bs.AddMember(204, 5000, 2, 10000019, 1150, 500)
	bs.AddMember(205, 5000, 2, 10000019, 1300, 500)

	bs.NPCs = make(map[uint32]*MapNPC)
	bs.NPCs[9001] = &MapNPC{ID: 9001, Template: 1001, Type: 1, Camp: 2, X: 650, Y: 500, HP: 3000, MaxHP: 3000, Alive: true}

	curNow := now
	m := NewTankBehavior(10000058).(*MedusaBehavior)
	m.clock = func() int64 { return curNow }

	ctx := &ActorContext{
		ActorID:      101,
		TankID:       10000058,
		Camp:         1,
		PosX:         500,
		PosY:         500,
		Config:       GetTankConfig(10000058),
		MaxHP:        2475,
		MP:           150,
		HasMP:        true,
		PhysAttack:   107,
		EnergyAttack: 268,
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: 10000058, Camp: 1, X: 500, Y: 500, HP: 2475, MaxHP: 2475, Alive: true},
			{ID: 201, TankID: 10000058, Camp: 2, X: 700, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
			{ID: 202, TankID: 10000019, Camp: 2, X: 850, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
			{ID: 203, TankID: 10000019, Camp: 2, X: 1000, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
			{ID: 204, TankID: 10000019, Camp: 2, X: 1150, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
			{ID: 205, TankID: 10000019, Camp: 2, X: 1300, Y: 500, HP: 5000, MaxHP: 5000, Alive: true},
		},
		HasBuffFrom: func(tid, buffTpl, cid uint32) bool {
			return bs.HasBuffFromCaster(tid, buffTpl, cid, curNow)
		},
	}
	return bs, m, ctx
}

func TestMedusaRegistrationAndSkills(t *testing.T) {
	if _, ok := TankSkillsMap[10000058]; !ok {
		t.Fatal("missing Medusa 10000058 in TankSkillsMap")
	}
	beh := NewTankBehavior(10000058)
	m, ok := beh.(*MedusaBehavior)
	if !ok {
		t.Fatalf("expected *MedusaBehavior, got %T", beh)
	}
	var _ CursorAimUpdatable = m
	var _ MoveLockable = m
	var _ ControlBehavior = m
}

func TestMedusaPassiveCurseAndBasic(t *testing.T) {
	tNow := int64(100000)
	bs, m, ctx := newMedusaTestBattle(tNow)
	m.clock = func() int64 { return tNow }
	ctx.HasBuffFrom = func(tid, buffTpl, cid uint32) bool {
		return bs.HasBuffFromCaster(tid, buffTpl, cid, tNow)
	}
	m.OnSpawn(ctx)
	sp := m.OnSpawnResult(ctx)
	if len(sp.Buffs) != 2 || sp.Buffs[0].TemplateID != mdPassiveID || sp.Buffs[1].TemplateID != mdPassiveTrig2 {
		t.Fatalf("expected spawn passive buffs 333101/333102, got %+v", sp.Buffs)
	}
	if len(sp.Cooldowns) != 1 || !sp.Cooldowns[0].HasCount || sp.Cooldowns[0].Count != 2 {
		t.Fatalf("expected 2 initial E charges, got %+v", sp.Cooldowns)
	}

	// Basic attack via OnUseSkill slot 0 scales short click (550,500) -> 480px (980,500) + slot 0 CD
	basic := m.OnUseSkill(ctx, 0, 0, 550, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mdBasicSnake || basic.Fires[0].DestX != 980 || basic.Fires[0].Speed != 565 || basic.Fires[0].LifeMS != 850 || !basic.Fires[0].Basic || len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 {
		t.Fatalf("unexpected slot 0 basic fire: fires=%+v cds=%+v", basic.Fires, basic.Cooldowns)
	}

	// 5 hits apply 1..4 3000ms stacks (-10%..40% pierce) -> 5th hit petrifies 500ms & -50% pierce
	for i := 1; i <= 5; i++ {
		hRes := m.OnBulletHit(ctx, mdBasicSnake, 202)
		if hRes.MPGain != 5 || len(hRes.TargetMPs) != 1 || hRes.TargetMPs[0].Delta != -5 {
			t.Fatalf("hit %d expected +5/-5 MP steal, got %+v", i, hRes)
		}
		for _, bf := range hRes.Buffs {
			bs.ApplyBuff(bf, 101, tNow)
		}
		if i < 5 {
			wantVis := mdBuffCurse1 + uint32(i-1)
			if !bs.HasBuffFromCaster(202, wantVis, 101, tNow) {
				t.Fatalf("hit %d expected curse visual buff %d", i, wantVis)
			}
			gotMod := AttrBonusLocked(bs.States[202], tNow, AttrAllPierce)
			wantMod := -0.1 * float64(i)
			if math.Abs(gotMod-wantMod) > 0.001 {
				t.Fatalf("hit %d pierce mod got %.3f want %.3f", i, gotMod, wantMod)
			}
		} else {
			if !bs.IsStunned(202, tNow+100) || bs.IsStunned(202, tNow+600) {
				t.Fatalf("5th hit expected 500ms petrify stun 333125")
			}
			gotMod := AttrBonusLocked(bs.States[202], tNow, AttrAllPierce)
			if math.Abs(gotMod+0.5) > 0.001 {
				t.Fatalf("5th hit pierce mod got %.3f want -0.500", gotMod)
			}
		}
	}

	// Non-tank hit must NOT apply curse
	ntCtx := *ctx
	ntCtx.NonTankTarget = true
	if ntRes := m.OnBulletHit(&ntCtx, mdBasicSnake, 9001); ntRes.HasEffects() {
		t.Fatalf("expected non-tank hit not to trigger curse, got %+v", ntRes)
	}

	// Dead caster or stale-generation projectile must NOT apply curse or E CDR
	deadCtx := *ctx
	deadCtx.AttackerDead = true
	if deadRes := m.OnBulletHit(&deadCtx, mdSkillE, 202); deadRes.HasEffects() {
		t.Fatalf("expected dead caster OnBulletHit to be ignored, got %+v", deadRes)
	}
	staleCtx := *ctx
	staleCtx.SourceGen = 1
	staleCtx.TargetGen = func(tid uint32) uint32 { return 1 } // current Generation+1 = 2
	if staleRes := m.OnBulletHit(&staleCtx, mdSkillE, 202); staleRes.HasEffects() {
		t.Fatalf("expected stale-generation OnBulletHit to be ignored, got %+v", staleRes)
	}

	// Cleanse resets visual stacks -> next hit restarts at stack 1 (-10% pierce)
	bs.ApplyBuff(BuffEvent{TargetID: 202, TemplateID: mdBuffCurseDeb, InstID: mdBuffCurseDeb, Remove: true}, 101, tNow)
	for s := uint32(0); s < 4; s++ {
		bs.ApplyBuff(BuffEvent{TargetID: 202, TemplateID: mdBuffCurse1 + s, InstID: mdBuffCurse1 + s, Remove: true}, 101, tNow)
	}
	// Hit #6 starts at stack 1 cleanly
	h6 := m.OnBulletHit(ctx, mdBasicSnake, 202)
	for _, bf := range h6.Buffs {
		bs.ApplyBuff(bf, 101, tNow)
	}
	if !bs.HasBuffFromCaster(202, mdBuffCurse1, 101, tNow) {
		t.Fatal("expected hit after petrify/cleanse to restart at curse stack 1")
	}
	if got := AttrBonusLocked(bs.States[202], tNow, AttrAllPierce); math.Abs(got+0.1) > 0.001 {
		t.Fatalf("expected stack 1 pierce -0.10, got %.3f", got)
	}
}

func TestMedusaSkillE_ChargesLockoutAnd5HitBounce(t *testing.T) {
	tNow := int64(200000)
	bs, m, ctx := newMedusaTestBattle(tNow)
	m.clock = func() int64 { return tNow }
	ctx.HasBuffFrom = func(tid, buffTpl, cid uint32) bool {
		return bs.HasBuffFromCaster(tid, buffTpl, cid, tNow)
	}
	m.OnSpawn(ctx)

	// No valid enemy in 600px -> does not consume charge
	farCtx := *ctx
	farCtx.Actors = []ActorPosSnapshot{{ID: 299, Camp: 2, X: 1200, Y: 500, Alive: true}}
	if miss := m.OnUseSkill(&farCtx, 1, 299, 1200, 500); miss.HasEffects() || m.eCharges != 2 {
		t.Fatalf("out-of-range E should not cast/consume charge, res=%+v charges=%d", miss, m.eCharges)
	}

	// Cast 1 on enemy 201 -> leaves 1 charge, 3000ms lockout, 1.51x Speed 400 ThroughWalls
	e1 := m.OnUseSkill(ctx, 1, 201, 700, 500)
	if len(e1.Fires) != 1 || m.eCharges != 1 || len(e1.Cooldowns) != 1 || e1.Cooldowns[0].Count != 1 || e1.Cooldowns[0].CooldownMS != 3000 {
		t.Fatalf("unexpected E cast 1: fires=%+v cds=%+v charges=%d", e1.Fires, e1.Cooldowns, m.eCharges)
	}
	if !e1.Fires[0].ThroughWalls || e1.Fires[0].TargetID != 201 || e1.Fires[0].Speed != 400 || e1.Fires[0].DamageMult != 1.51 {
		t.Fatalf("unexpected E bullet 1: %+v", e1.Fires[0])
	}

	// Second cast inside 3000ms lockout blocked
	tNow += 2000
	if blocked := m.OnUseSkill(ctx, 1, 201, 700, 500); blocked.HasEffects() {
		t.Fatalf("expected 3000ms E lockout to block recast, got %+v", blocked)
	}

	// 5-hit bounce chain: 201 -> 202 -> 203 -> 204 -> 205 (each hop +10% damage, -15 total MP, -800ms CD)
	tNow += 1500
	e2 := m.OnUseSkill(ctx, 1, 201, 700, 500) // independent 2nd cast
	if len(e2.Fires) != 1 || m.eCharges != 0 {
		t.Fatalf("expected 2nd E cast to consume remaining charge, charges=%d", m.eCharges)
	}

	order := []uint32{201, 202, 203, 204, 205}
	coords := [][2]int16{{700, 500}, {850, 500}, {1000, 500}, {1150, 500}, {1300, 500}}
	visited := e1.Fires[0].ChainVisited
	hop := e1.Fires[0].ChainHop
	tpl := mdSkillE
	for idx, tid := range order {
		hCtx := *ctx
		hCtx.HitX = coords[idx][0]
		hCtx.HitY = coords[idx][1]
		hCtx.ChainVisited = visited
		hCtx.ChainHop = hop
		beforeNext := m.eNextChargeMS
		hRes := m.OnBulletHit(&hCtx, tpl, tid)
		if beforeNext > tNow && m.eNextChargeMS != beforeNext-800 {
			// note: might have advanced charge if reached tNow
			if m.eNextChargeMS > tNow {
				t.Fatalf("hop %d expected -800ms charge reduction (%d -> %d)", idx, beforeNext, m.eNextChargeMS)
			}
		}
		if len(hRes.TargetMPs) != 2 || hRes.TargetMPs[0].Delta+hRes.TargetMPs[1].Delta != -15 {
			t.Fatalf("hop %d expected -5 curse and -10 E MP drain, got %+v", idx, hRes.TargetMPs)
		}
		if idx < 4 {
			if len(hRes.Fires) != 1 {
				t.Fatalf("hop %d expected bounce fire, got %+v", idx, hRes.Fires)
			}
			f := hRes.Fires[0]
			wantMult := 1.51 * math.Pow(1.10, float64(idx+1))
			if f.Template != mdBulletEBnc || f.TargetID != order[idx+1] || f.Speed != 224 || f.LifeMS != 1500 || math.Abs(f.DamageMult-wantMult) > 1e-6 {
				t.Fatalf("hop %d unexpected bounce fire: %+v wantMult=%.5f", idx, f, wantMult)
			}
			tpl = f.Template
			visited = f.ChainVisited
			hop = f.ChainHop
		} else if len(hRes.Fires) != 0 {
			t.Fatalf("expected bounce chain to end at 5th hit, got %+v", hRes.Fires)
		}
	}
	if len(e2.Fires[0].ChainVisited) != 0 {
		t.Fatalf("expected cast 2 ChainVisited to remain isolated from cast 1, got %+v", e2.Fires[0].ChainVisited)
	}

	// OnTick emits HUD CooldownEvent immediately when a charge finishes recharging
	tNow = m.eNextChargeMS
	tickCD := m.OnTick(ctx, tNow)
	if len(tickCD.Cooldowns) == 0 || tickCD.Cooldowns[len(tickCD.Cooldowns)-1].Count != 1 {
		t.Fatalf("expected OnTick to sync recovered E charge count=1, got %+v", tickCD.Cooldowns)
	}
}

func TestMedusaSpaceChannelAimShieldMPAndCC(t *testing.T) {
	tNow := int64(300000)
	bs, m, ctx := newMedusaTestBattle(tNow)
	m.clock = func() int64 { return tNow }
	m.OnSpawn(ctx)

	// Too low MP (<25) refuses Space start
	lowCtx := *ctx
	lowCtx.MP = 20
	if res := m.OnUseSkill(&lowCtx, 2, 0, 800, 500); res.HasEffects() {
		t.Fatalf("expected MP < 25 not to start Space, got %+v", res)
	}

	// Start with 50 MP
	ctx.MP = 50
	sp := m.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(sp.Buffs) != 5 || len(sp.Fires) != 3 || len(sp.Delayed) != 1 || len(sp.Cooldowns) != 0 {
		t.Fatalf("unexpected Space start: %+v", sp)
	}
	for _, bf := range sp.Buffs {
		bs.ApplyBuff(bf, 101, tNow)
	}
	if !IsSchoolImmuneLocked(bs.States[101], "energy", tNow) || IsSchoolImmuneLocked(bs.States[101], "physical", tNow) {
		t.Fatal("expected 333301 Energy Immune ONLY (not physical immune)")
	}
	if bs.CanCastSlot(101, 0, tNow) || bs.CanCastSlot(101, 2, tNow) || !bs.CanCastSlot(101, 1, tNow) || !bs.CanCastSlot(101, 10, tNow) {
		t.Fatal("expected 333304 (ValB=5) to ban basic/Space while allowing E/R")
	}

	// Verify 3-snake volley PerTargetDecay=0.75 & StructureDmgMult=0.25 & ThroughWalls=true
	budget := sp.Fires[0].Budget
	if budget == nil || budget.PerTargetDecay != 0.75 || sp.Fires[0].StructureDmgMult != 0.25 || !sp.Fires[0].Piercing || !sp.Fires[0].ThroughWalls || sp.Fires[0].Speed != 857 {
		t.Fatalf("unexpected Space wave fire: %+v", sp.Fires[0])
	}
	d1, _ := bs.calculateDamageEx(&BulletFlight{OwnerID: 101, Camp: 1, Template: mdBulletSpWave, Power: 268, DamageMult: 1.0, School: "energy", Budget: budget}, 202, tNow)
	d2, _ := bs.calculateDamageEx(&BulletFlight{OwnerID: 101, Camp: 1, Template: mdBulletSpWave, Power: 268, DamageMult: 1.0, School: "energy", Budget: budget}, 202, tNow)
	if ratio := float64(d2) / float64(d1); d1 <= 0 || math.Abs(ratio-0.75) > 0.02 {
		t.Fatalf("expected 0.75 per-target volley decay (%d -> %d, ratio=%.3f)", d1, d2, ratio)
	}

	// Re-aim via UpdateCursorAim (C514) and move caster position at t+500ms; verifies 333302..333305 refresh
	m.UpdateCursorAim(600, 900)
	tNow += 500
	live1 := &DelayedContext{PosX: 600, PosY: 500, MP: 50, HasMP: true}
	w1 := sp.Delayed[0].RunEx(live1)
	if w1.MPGain != -25 || len(w1.Fires) != 3 || w1.Fires[0].StartX != 600 || len(w1.Delayed) != 1 || len(w1.Buffs) != 5 {
		t.Fatalf("unexpected Space 500ms tick (expected 5 refreshed buffs): %+v", w1)
	}
	// Verify aimed toward (600, 900) -> +Y center ray (~0 X offset, +600 Y)
	if w1.Fires[1].DestY <= w1.Fires[1].StartY {
		t.Fatalf("expected center wave aimed toward +Y (600,900), got %+v", w1.Fires[1])
	}

	// Next tick at t+1000ms has MP 20 (<25) -> ends channel, clamps shield <= 500ms, removes 333302..333305, starts 15s CD
	tNow += 500
	live2 := &DelayedContext{PosX: 600, PosY: 500, MP: 20, HasMP: true}
	endRes := w1.Delayed[0].RunEx(live2)
	if m.channelActive || len(endRes.Cooldowns) != 1 || endRes.Cooldowns[0].SlotNo != 2 || endRes.Cooldowns[0].CooldownMS != 15000 {
		t.Fatalf("expected Space end with 15s CD on MP<25, got %+v", endRes)
	}
	for _, bf := range endRes.Buffs {
		bs.ApplyBuff(bf, 101, tNow)
	}
	if !IsSchoolImmuneLocked(bs.States[101], "energy", tNow+100) || IsSchoolImmuneLocked(bs.States[101], "energy", tNow+600) {
		t.Fatal("expected remaining 333301 shield clamped to <=500ms after MP exhaustion")
	}

	// Silence/Stun OnControl immediately cancels active Space channel & removes 333301 shield too
	ctx.MP = 100
	m.OnUseSkill(ctx, 2, 0, 800, 500)
	ctrlRes := m.OnControl(ctx, 202, 333125) // stun 30
	if m.channelActive || len(ctrlRes.Cooldowns) != 1 || ctrlRes.Cooldowns[0].CooldownMS != 15000 {
		t.Fatalf("expected CC OnControl to end Space and start 15s CD, got %+v", ctrlRes)
	}
	removedShield := false
	for _, bf := range ctrlRes.Buffs {
		if bf.Remove && bf.TemplateID == mdSkillSpace {
			removedShield = true
		}
	}
	if !removedShield {
		t.Fatal("expected CC interrupt to remove 333301 shield immediately")
	}

	// DelayedContext Silenced=true also ends Space channel cleanly
	ctx.MP = 100
	spSil := m.OnUseSkill(ctx, 2, 0, 800, 500)
	tNow += 500
	silRes := spSil.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, MP: 100, HasMP: true, Silenced: true})
	if m.channelActive || len(silRes.Cooldowns) != 1 || silRes.Cooldowns[0].CooldownMS != 15000 {
		t.Fatalf("expected DelayedContext Silenced=true to interrupt Space channel, got %+v", silRes)
	}
}

func TestMedusaSkillR_WindupInterruptAndConeCurse(t *testing.T) {
	tNow := int64(400000)
	bs, m, ctx := newMedusaTestBattle(tNow)
	m.clock = func() int64 { return tNow }
	m.OnSpawn(ctx)

	rCast := m.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rCast.Skills) != 1 || rCast.Skills[0].Ready != 1 || !m.IsMoveLocked(tNow+200) || m.IsMoveLocked(tNow+550) {
		t.Fatalf("unexpected R windup or move lock: %+v", rCast)
	}

	// Interrupt mid-windup via silence (306331 EffectType 35)
	if stopRes := m.OnControl(ctx, 202, 306331); len(stopRes.SkillStops) != 1 || stopRes.SkillStops[0].SkillID != mdSkillR {
		t.Fatalf("expected R windup CC SkillStop, got %+v", stopRes)
	}
	if staleHit := rCast.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500}); staleHit.HasEffects() {
		t.Fatalf("expected canceled R windup delayed action to be ignored, got %+v", staleHit)
	}

	// Fresh R cast completes at live shifted position -> 60 deg cone 1.87x Energy + 333402 1000ms + _curse
	rCast2 := m.OnUseSkill(ctx, 10, 0, 800, 500)
	tNow += 500
	liveR := &DelayedContext{
		PosX: 540, PosY: 500,
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return bs.HasBuffFromCaster(tid, bid, cid, tNow)
		},
	}
	rFire := rCast2.Delayed[0].RunEx(liveR)
	if len(rFire.AreaHits) != 1 || rFire.AreaHits[0].StartX != 540 || rFire.AreaHits[0].Shape != "cone" || rFire.AreaHits[0].AngleDeg != 60 || rFire.AreaHits[0].DamageMult != 1.87 || !rFire.AreaHits[0].ExactCenter {
		t.Fatalf("unexpected completed R cone: %+v", rFire.AreaHits)
	}
	// Apply cone through real BattleState against enemy 202 (at 850, 500) -> 310px within 480px cone
	hpBefore := bs.States[202].HP
	mpBefore := bs.States[202].MP
	_, hitPlayers := bs.ApplyAreaHit(101, 1, rFire.AreaHits[0], map[uint32]*MemberPos{
		101: {X: 540, Y: 500},
		202: {X: 850, Y: 500},
	}, tNow)
	if len(hitPlayers) != 1 || hitPlayers[0] != 202 || bs.States[202].HP >= hpBefore {
		t.Fatalf("expected R cone to damage 202 (hp %d -> %d, hits=%+v)", hpBefore, bs.States[202].HP, hitPlayers)
	}
	cbRes := rFire.AreaHits[0].OnAreaHitTargets(hitPlayers)
	for _, bf := range cbRes.Buffs {
		bs.ApplyBuff(bf, 101, tNow)
	}
	bs.AddMP(202, cbRes.TargetMPs[0].Delta)
	if !bs.IsStunned(202, tNow+500) || bs.States[202].MP != mpBefore-5 || !bs.HasBuffFromCaster(202, mdBuffCurse1, 101, tNow) {
		t.Fatalf("expected R cone to apply 1s stun + curse + -5 MP (mp %d -> %d)", mpBefore, bs.States[202].MP)
	}
}
