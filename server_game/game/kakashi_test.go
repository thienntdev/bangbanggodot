package game

import (
	"testing"
	"time"
)

func newKakashiTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 105,
		TankID:  10000055,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2225,
			MP:         150,
			MoveSpeed:  170,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    252,
				Armor:     147,
				Pierce:    49,
				EnergyAtk: 252,
				EnergyDef: 165,
				EnergyPen: 49,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestKakashiRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000055)
	if _, ok := b.(*KakashiBehavior); !ok {
		t.Fatalf("expected *KakashiBehavior, got %T", b)
	}
	ctx := newKakashiTestCtx()
	b.OnSpawn(ctx)

	sp := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if len(sp.Buffs) != len(kkPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on OnSpawnResult, got %+v", len(kkPassiveBuffs), sp.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != kkBasicDart {
		t.Fatalf("unexpected basic dart fire: %+v", basic.Fires)
	}

	// E empowers next basic into Thunder 330141
	eRes := b.OnUseSkill(ctx, 1, 205, 800, 500)
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("unexpected E cooldown: %+v", eRes.Cooldowns)
	}
	thReady := b.OnUseSkill(ctx, 0, 0, 750, 500)
	if len(thReady.Delayed) != 1 || thReady.Delayed[0].DelayMS != 50 || len(thReady.Skills) != 1 || thReady.Skills[0].Ready != 1 {
		t.Fatalf("expected empowered thunder 50ms Ready:1 windup, got %+v", thReady)
	}
	// Blocked while in 50ms ready
	if blocked := b.OnUseSkill(ctx, 2, 0, 500, 500); blocked.HasEffects() {
		t.Fatalf("expected Space to be blocked during 50ms ready windup, got %+v", blocked)
	}
	thExec := thReady.Delayed[0].Run()
	if len(thExec.Moves) != 1 || thExec.ImmuneMS != 500 || len(thExec.Skills) != 1 || thExec.Skills[0].Ready != 0 {
		t.Fatalf("expected empowered thunder blink at +50ms (Ready:0, ImmuneMS:500), got %+v", thExec)
	}
	// Blocked while vanished for 500ms
	if blocked := b.OnUseSkill(ctx, 10, 0, 800, 500); blocked.HasEffects() {
		t.Fatalf("expected R to be blocked during 500ms vanish, got %+v", blocked)
	}
	thHit := b.OnTick(ctx, time.Now().UnixMilli()+600)
	if len(thHit.AreaHits) != 1 || thHit.AreaHits[0].Template != kkSkillThunder || thHit.AreaHits[0].School != "true" {
		t.Fatalf("expected thunder 120px true-dmg AOE after 500ms vanish, got %+v", thHit.AreaHits)
	}

	// Space Kamui: 50ms Ready:1 -> 250ms pre-obj (330301) -> open field (330302/330303 + swap 330311) -> 250ms ticks + 3.39x blast
	spReady := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spReady.Delayed) != 1 || spReady.Delayed[0].DelayMS != 50 || len(spReady.Skills) != 1 || spReady.Skills[0].Ready != 1 {
		t.Fatalf("expected Kamui 50ms Ready:1 windup, got %+v", spReady)
	}
	spPre := spReady.Delayed[0].Run()
	if len(spPre.Objects) != 1 || spPre.Objects[0].Template != kkSkillSpace || len(spPre.Delayed) != 1 || spPre.Delayed[0].DelayMS != 250 {
		t.Fatalf("expected Kamui 250ms pre-opening object 330301, got %+v", spPre)
	}
	spOpen := spPre.Delayed[0].Run()
	if len(spOpen.SlotSwaps) != 1 || spOpen.SlotSwaps[0].SkillID != kkSkillSpClose || !spOpen.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("expected Kamui slot swap to %d with KeepServerCooldown, got %+v", kkSkillSpClose, spOpen.SlotSwaps)
	}
	now := time.Now().UnixMilli()
	spTick := b.OnTick(ctx, now+300)
	if len(spTick.AreaHits) != 1 || !spTick.AreaHits[0].NoDamage || len(spTick.AreaHits[0].AllyBuffs) != 2 {
		t.Fatalf("expected 250ms Kamui field tick with AllyBuffs, got %+v", spTick.AreaHits)
	}
	// Outside 192px -> no heal at +1000ms
	farCtx := newKakashiTestCtx()
	farCtx.PosX = 900
	farTick := b.OnTick(farCtx, now+1050)
	if farTick.HealSelfMaxPct != 0 {
		t.Fatalf("expected 0 heal when outside 192px Kamui radius, got %v", farTick.HealSelfMaxPct)
	}
	spEnd := b.OnTick(ctx, now+3100)
	foundBlast, foundTrue, foundPreserve := false, false, false
	for _, ah := range spEnd.AreaHits {
		if ah.DamageMult == 3.39 && ah.School == "energy" && ah.Radius == 192 {
			foundBlast = true
		}
		if ah.DamageMult == 0.50 && ah.School == "true" && ah.Radius == 192 {
			foundTrue = true
		}
	}
	for _, sw := range spEnd.SlotSwaps {
		if sw.SlotNo == 2 && sw.SkillID == kkSkillSpace && sw.PreserveCooldown {
			foundPreserve = true
		}
	}
	if !foundBlast || !foundTrue || !foundPreserve {
		t.Fatalf("expected 3.39x energy + 0.50x true + PreserveCooldown on Kamui end, got hits=%+v swaps=%+v", spEnd.AreaHits, spEnd.SlotSwaps)
	}

	// R dash: distant enemy (150px) registers MoveType:3 + DashImpact without t=0 phantom AOE;
	// adjacent enemy (<=48px) stops immediately at caster pos with 330411 + radial 144px AOE + counter substitute.
	ctxDistantEnemy := newKakashiTestCtx()
	ctxDistantEnemy.Actors = []ActorPosSnapshot{{ID: 205, TankID: 10000001, Camp: 2, X: 650, Y: 500, Alive: true}}
	rDash := b.OnUseSkill(ctxDistantEnemy, 10, 0, 950, 500)
	if len(rDash.Moves) != 1 || rDash.Moves[0].MoveType != 3 || rDash.Moves[0].DestX != 950 || len(rDash.AreaHits) != 0 || len(rDash.DashImpacts) != 1 {
		t.Fatalf("expected R with distant enemy to dash (MoveType 3) and register DashImpact without t=0 AOE, got moves=%+v areas=%+v impacts=%+v", rDash.Moves, rDash.AreaHits, rDash.DashImpacts)
	}
	b.OnSpawn(ctx)
	ctxCloseEnemy := newKakashiTestCtx()
	ctxCloseEnemy.Actors = []ActorPosSnapshot{{ID: 205, TankID: 10000001, Camp: 2, X: 530, Y: 500, Alive: true}}
	rRes := b.OnUseSkill(ctxCloseEnemy, 10, 0, 950, 500)
	if len(rRes.Moves) != 1 || rRes.Moves[0].MoveType != 5 || !rRes.Moves[0].SendStop || rRes.Moves[0].DestX != 500 {
		t.Fatalf("expected R with <=48px contact to stop immediately at X=500 with SendStop, got %+v", rRes.Moves)
	}
	foundImpactVFX := false
	for _, sk := range rRes.Skills {
		if sk.Template == kkSkillRImpact && sk.TargetID == 205 {
			foundImpactVFX = true
		}
	}
	if !foundImpactVFX {
		t.Fatalf("expected R contact to emit 330411 impact VFX targeting 205, got %+v", rRes.Skills)
	}
	if len(rRes.AreaHits) != 2 || rRes.AreaHits[0].DamageMult != 1.75 || rRes.AreaHits[1].DamageMult != 0.50 || rRes.AreaHits[1].School != "true" {
		t.Fatalf("expected R 1.75x energy + 0.50x true AOE, got %+v", rRes.AreaHits)
	}
	if hitRes := rRes.AreaHits[0].OnAreaHit(3); hitRes.MPGain != 30 || len(hitRes.Buffs) != 3 {
		t.Fatalf("expected 3 enemy hits -> +30 MP and 3 Kamui mark stacks, got %+v", hitRes)
	}
	sub := b.OnTakeDamage(ctx, 205, 100, true)
	if sub.ImmuneMS != 500 || len(sub.Objects) != 1 || sub.Objects[0].Template != kkObjWood {
		t.Fatalf("expected substitute wood and 500ms immunity on skill damage, got %+v", sub)
	}
	// Attacking breaks stealth (330131)
	breakRes := b.OnUseSkill(ctx, 0, 0, 800, 500)
	brokeStealth := false
	for _, bf := range breakRes.Buffs {
		if bf.Remove && bf.InstID == kkBuffStealth {
			brokeStealth = true
		}
	}
	if !brokeStealth {
		t.Fatalf("expected basic attack to remove stealth buff 330131, got %+v", breakRes.Buffs)
	}
}

func TestKakashiBorrowEAndEarlyCloseKamui(t *testing.T) {
	b := NewTankBehavior(10000055)
	ctx := newKakashiTestCtx()
	ctx.Actors = []ActorPosSnapshot{
		{ID: 105, TankID: 10000055, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 205, TankID: 10000001, Camp: 2, X: 700, Y: 500, Alive: true},
	}
	b.OnSpawn(ctx)

	// Copy Iron Man E (363201)
	copyRes := b.OnUseSkill(ctx, 1, 205, 700, 500)
	copiedSlot1 := false
	for _, sw := range copyRes.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == 363201 {
			copiedSlot1 = true
		}
	}
	if !copiedSlot1 {
		t.Fatalf("expected E to swap slot 1 to Iron Man E (363201), got %+v", copyRes.SlotSwaps)
	}

	// Execute borrowed E -> fires Iron Man E and restores slot 1 to 330201
	castBorrowed := b.OnUseSkill(ctx, 1, 205, 700, 500)
	if !castBorrowed.BypassMPCost || !castBorrowed.BypassCooldown || !castBorrowed.HasEffects() {
		t.Fatalf("expected borrowed E execution with BypassMPCost & BypassCooldown, got %+v", castBorrowed)
	}
	restoredE := false
	for _, sw := range castBorrowed.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			restoredE = true
		}
	}
	if !restoredE {
		t.Fatalf("expected slot 1 to restore to 330201 with remaining cooldown, got %+v", castBorrowed.SlotSwaps)
	}
}

func TestKakashiParityFixes_GuardsBorrowStage2DashImpactAndKamuiCleanup(t *testing.T) {
	b := NewTankBehavior(10000055).(*KakashiBehavior)
	ctx := newKakashiTestCtx()
	ctx.Actors = []ActorPosSnapshot{
		{ID: 105, TankID: 10000055, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 205, TankID: 10000035, Camp: 2, X: 700, Y: 500, Alive: true}, // Pegasus (2-stage E: 309201 -> 309211)
		{ID: 206, TankID: 10000001, Camp: 2, X: 650, Y: 500, Alive: true, Untargetable: true},
	}
	b.OnSpawn(ctx)

	// 1. start == dest guard on slots 0, 10
	for _, slot := range []uint8{0, 10} {
		if r := b.OnUseSkill(ctx, slot, 0, 500, 500); r.HasEffects() {
			t.Fatalf("expected slot %d to reject start == dest, got %+v", slot, r)
		}
	}

	// 2. E cannot copy Untargetable (stealth/vanish) enemy
	if c := b.OnUseSkill(ctx, 1, 206, 650, 500); c.HasEffects() {
		t.Fatalf("expected E copy to reject untargetable enemy 206, got %+v", c)
	}

	// 3. Multi-stage E borrow: copying Pegasus (10000035) allows E1 (309201 -> 309211) -> E2 -> restore 330201
	copyPeg := b.OnUseSkill(ctx, 1, 205, 700, 500)
	if !copyPeg.HasEffects() || b.borrowedTankID != 10000035 {
		t.Fatalf("expected copying Pegasus E to succeed, got %+v", copyPeg)
	}
	e1 := b.OnUseSkill(ctx, 1, 205, 800, 500)
	if !e1.HasEffects() || b.borrowedUsed {
		t.Fatalf("expected Pegasus E1 cast to keep borrowedUsed=false for stage 2, e1=%+v borrowedUsed=%v", e1, b.borrowedUsed)
	}
	time.Sleep(1010 * time.Millisecond)
	e2 := b.OnUseSkill(ctx, 1, 205, 800, 500)
	if !e2.HasEffects() || !b.borrowedUsed {
		t.Fatalf("expected Pegasus E2 cast to finish borrowed chain, e2=%+v borrowedUsed=%v", e2, b.borrowedUsed)
	}

	// 4. R without t=0 contact registers DashImpact instead of phantom t=0 rect AOE
	b.OnSpawn(ctx)
	noEnemyCtx := newKakashiTestCtx()
	rMiss := b.OnUseSkill(noEnemyCtx, 10, 0, 950, 500)
	if len(rMiss.AreaHits) != 0 || len(rMiss.DashImpacts) != 1 || rMiss.DashImpacts[0].RequireBuff != kkBuffRDash || !rMiss.DashImpacts[0].SkipOnMiss || !rMiss.DashImpacts[0].IncludeMonsters {
		t.Fatalf("expected R with no t=0 contact to register DashImpact without t=0 AOE, got areas=%+v impacts=%+v", rMiss.AreaHits, rMiss.DashImpacts)
	}
	impactRes := rMiss.DashImpacts[0].OnImpactTarget(205, 720, 500, 720, 500)
	if len(impactRes.AreaHits) != 2 || impactRes.AreaHits[0].PushDist != 72 || len(impactRes.Moves) != 1 || impactRes.Moves[0].MoveType != 5 || !impactRes.Moves[0].SendStop || len(impactRes.Skills) != 1 || impactRes.Skills[0].Template != kkSkillRImpact {
		t.Fatalf("expected R DashImpact OnImpactTarget to stop dash + emit 330411 + explode radially 72px push, got %+v", impactRes)
	}

	// 5. Real death during Kamui cleans up Kamui objects + frozen targets + restores slot 2
	b.OnSpawn(ctx)
	sp := b.OnUseSkill(ctx, 2, 0, 500, 500)
	pre := sp.Delayed[0].Run()
	pre.Objects[0].OnSpawned(11)
	open := pre.Delayed[0].Run()
	open.Objects[1].OnSpawned(22)
	open.Objects[2].OnSpawned(33)
	b.OnTick(ctx, time.Now().UnixMilli()+50)
	killedCtx := newKakashiTestCtx()
	killedCtx.Killed = true
	b.passiveCDUntilMS = time.Now().UnixMilli() + 30000 // force real death instead of rescue
	deathRes := b.OnTakeDamage(killedCtx, 205, 9999, true)
	if len(deathRes.Objects) < 2 {
		t.Fatalf("expected Kamui objects cleanup on death, got %+v", deathRes.Objects)
	}
	foundFreezeClear := false
	for _, bf := range deathRes.Buffs {
		if bf.Remove && bf.InstID == kkBuffKmStop && bf.TargetID == 205 {
			foundFreezeClear = true
		}
	}
	if !foundFreezeClear {
		t.Fatalf("expected Kamui target freeze cleanup (330304 on 205) on Kakashi death, got %+v", deathRes.Buffs)
	}

	// 6. Borrowing Pegasus E1 without manual E2 -> auto-appear in OnTick forwards ClearImmune, marks borrowedUsed, removes kkBuffECopied, and skips Pegasus ward 309131
	b.OnSpawn(ctx)
	copyPeg2 := b.OnUseSkill(ctx, 1, 205, 700, 500)
	if !copyPeg2.HasEffects() {
		t.Fatalf("expected 2nd Pegasus E copy")
	}
	e1Auto := b.OnUseSkill(ctx, 1, 205, 800, 500)
	for _, bf := range e1Auto.Buffs {
		if bf.TemplateID == 309131 {
			t.Fatalf("expected borrowed Pegasus E1 NOT to grant Pegasus passive ward 309131, got %+v", e1Auto.Buffs)
		}
	}
	autoAppearTick := b.OnTick(ctx, time.Now().UnixMilli()+3100)
	if !autoAppearTick.ClearImmune || !b.borrowedUsed {
		t.Fatalf("expected OnTick auto-appear to forward ClearImmune and mark borrowedUsed=true, got ClearImmune=%v borrowedUsed=%v", autoAppearTick.ClearImmune, b.borrowedUsed)
	}
	foundCopiedClear, foundSwapBack := false, false
	for _, bf := range autoAppearTick.Buffs {
		if bf.TemplateID == 309131 {
			t.Fatalf("expected borrowed Pegasus auto-appear NOT to grant 309131 ward")
		}
		if bf.Remove && bf.InstID == kkBuffECopied {
			foundCopiedClear = true
		}
	}
	for _, sw := range autoAppearTick.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE {
			foundSwapBack = true
		}
	}
	if !foundCopiedClear || !foundSwapBack {
		t.Fatalf("expected OnTick auto-appear to remove kkBuffECopied & swap back kkSkillE, buffs=%+v swaps=%+v", autoAppearTick.Buffs, autoAppearTick.SlotSwaps)
	}
	b.OnTick(ctx, b.borrowTickUntilMS+50)
	if b.borrowedBeh != nil {
		t.Fatalf("expected borrowed Pegasus behavior cleared after borrowTickUntilMS, got %T", b.borrowedBeh)
	}
}

func TestKakashiBugFixes_SpaceFreedomTimeHunterAndMultiStageBorrows(t *testing.T) {
	// 1. Space Kamui skips caster freeze buff 330304 while granting 330305 DR
	b := NewTankBehavior(10000055).(*KakashiBehavior)
	ctx := newKakashiTestCtx()
	b.OnSpawn(ctx)
	sp := b.OnUseSkill(ctx, 2, 0, 500, 500)
	pre := sp.Delayed[0].Run()
	_ = pre.Delayed[0].Run()
	fieldTick := b.OnTick(ctx, time.Now().UnixMilli()+50)
	if len(fieldTick.AreaHits) != 1 || !fieldTick.AreaHits[0].SkipCasterAllyBuffs {
		t.Fatalf("expected Kamui field AreaHit to set SkipCasterAllyBuffs=true, got %+v", fieldTick.AreaHits)
	}
	var gotSelfDR, gotSelfStun bool
	for _, bf := range fieldTick.Buffs {
		if bf.TargetID == ctx.ActorID && bf.TemplateID == kkBuffKmDR && !bf.Remove {
			gotSelfDR = true
		}
		if bf.TargetID == ctx.ActorID && bf.TemplateID == kkBuffKmStop && !bf.Remove {
			gotSelfStun = true
		}
	}
	if !gotSelfDR || gotSelfStun {
		t.Fatalf("expected Kamui field to grant 330305 DR without 330304 self-stun, got buffs=%+v", fieldTick.Buffs)
	}

	// 2. Time Hunter E (10000050): returns kkSkillE on slot 1, accumulates rewind damage, rewinds + heals at +3.5s, NO 325401 passive
	b.OnSpawn(ctx)
	ctx.Actors = []ActorPosSnapshot{
		{ID: 105, TankID: 10000055, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 205, TankID: 10000050, Camp: 2, X: 700, Y: 500, Alive: true},
	}
	if cp := b.OnUseSkill(ctx, 1, 205, 700, 500); !cp.HasEffects() {
		t.Fatalf("expected copy Time Hunter E to succeed")
	}
	thCast := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if !thCast.HasEffects() {
		t.Fatalf("expected Time Hunter borrowed E cast to succeed")
	}
	foundSwapBack := false
	for _, sw := range thCast.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundSwapBack = true
		}
	}
	if !foundSwapBack {
		t.Fatalf("expected Time Hunter E to return slot 1 to kkSkillE with copy CD, got %+v", thCast.SlotSwaps)
	}
	ctx.PosX = 820 // walk away from origin (500,500)
	if td := b.OnTakeDamage(ctx, 205, 600, false); len(td.AreaHits) != 0 {
		t.Fatalf("expected borrowed Time Hunter NOT to trigger passive 325401 counter AoE, got %+v", td)
	}
	rewindTick := b.OnTick(ctx, time.Now().UnixMilli()+3550)
	if len(rewindTick.Moves) != 1 || rewindTick.Moves[0].DestX != 500 || rewindTick.Moves[0].DestY != 500 || rewindTick.HealSelfMaxPct <= 0 {
		t.Fatalf("expected Time Hunter +3.5s rewind back to (500,500) with HP heal, got moves=%+v heal=%v", rewindTick.Moves, rewindTick.HealSelfMaxPct)
	}

	// 3. Thach Than (10000109): E1 -> E2 (384211) emergeDelayed -> kkSkillE + copyCD, and E1 timeout -> kkSkillE + copyCD
	b.OnSpawn(ctx)
	ctx.PosX = 500
	ctx.Actors = []ActorPosSnapshot{{ID: 206, TankID: 10000109, Camp: 2, X: 700, Y: 500, Alive: true}}
	b.OnUseSkill(ctx, 1, 206, 700, 500)
	sgE1 := b.OnUseSkill(ctx, 1, 0, 500, 500)
	for _, sh := range sgE1.Shields {
		if sh.TemplateID == 384111 {
			t.Fatalf("expected borrowed StoneGod E1 NOT to grant passive shield 384111")
		}
	}
	if b.borrowedUsed {
		t.Fatalf("expected StoneGod E1 burrow to keep slot open for E2")
	}
	time.Sleep(1050 * time.Millisecond)
	sgE2 := b.OnUseSkill(ctx, 1, 0, 680, 500)
	if len(sgE2.Delayed) != 1 || b.slotBorrow == nil || b.slotBorrow.slotClosed {
		t.Fatalf("expected StoneGod E2 500ms emerge Delayed to keep slot open until emerge completes, got %+v", sgE2)
	}
	sgEmerge := sgE2.Delayed[0].Run()
	if !b.borrowedUsed {
		t.Fatalf("expected StoneGod E2 emerge to finalize borrow slot")
	}
	foundStoneReturn := false
	for _, sw := range sgEmerge.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundStoneReturn = true
		}
	}
	if !foundStoneReturn {
		t.Fatalf("expected StoneGod E2 emerge to return kkSkillE + copy CD, got %+v", sgEmerge.SlotSwaps)
	}

	// Thach Than E1 timeout at +3s
	b.OnSpawn(ctx)
	b.OnUseSkill(ctx, 1, 206, 700, 500)
	b.OnUseSkill(ctx, 1, 0, 500, 500)
	sgTimeout := b.OnTick(ctx, time.Now().UnixMilli()+3050)
	foundTimeoutReturn := false
	for _, sw := range sgTimeout.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundTimeoutReturn = true
		}
	}
	if !foundTimeoutReturn {
		t.Fatalf("expected StoneGod E1 3s timeout to return kkSkillE + copy CD, got %+v", sgTimeout.SlotSwaps)
	}

	// 4. Lu Bu (10000075): E1 (50ms Delayed) hit -> E2 (349211) -> kkSkillE; E1 miss -> kkSkillE; no Lu Bu passive 349111/349112
	b.OnSpawn(ctx)
	ctx.Actors = []ActorPosSnapshot{{ID: 207, TankID: 10000075, Camp: 2, X: 680, Y: 500, Alive: true}}
	b.OnUseSkill(ctx, 1, 207, 680, 500)
	lbE1 := b.OnUseSkill(ctx, 1, 0, 680, 500)
	for _, bf := range lbE1.Buffs {
		if bf.TemplateID == 349111 || bf.TemplateID == 349112 {
			t.Fatalf("expected borrowed LuBu E1 NOT to grant LuBu passive empower/shield, got %+v", lbE1.Buffs)
		}
	}
	if len(lbE1.Delayed) != 1 || b.slotBorrow == nil || b.slotBorrow.slotClosed {
		t.Fatalf("expected LuBu E1 50ms Delayed to hold slotBorrow before arrive, got %+v", lbE1)
	}
	time.Sleep(60 * time.Millisecond)
	lbArrive := lbE1.Delayed[0].Run()
	// Hit case -> unlocks 349211
	lbHit := lbArrive.AreaHits[0].OnAreaHit(1)
	if !b.slotBorrow.hasFollowup || len(lbHit.SlotSwaps) == 0 || lbHit.SlotSwaps[0].SkillID != 349211 {
		t.Fatalf("expected LuBu E1 hit to unlock E2 (349211), got %+v", lbHit)
	}
	lbE2 := b.OnUseSkill(ctx, 1, 0, 750, 500)
	if !b.borrowedUsed {
		t.Fatalf("expected LuBu E2 cast to close borrow slot")
	}
	foundLuBuReturn := false
	for _, sw := range lbE2.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundLuBuReturn = true
		}
	}
	if !foundLuBuReturn {
		t.Fatalf("expected LuBu E2 to return kkSkillE + copy CD, got %+v", lbE2.SlotSwaps)
	}
	// Miss case -> arrive OnAreaHit(0) immediately restores kkSkillE + copy CD
	b.OnSpawn(ctx)
	b.OnUseSkill(ctx, 1, 207, 680, 500)
	lbMissE1 := b.OnUseSkill(ctx, 1, 0, 680, 500)
	lbMissArrive := lbMissE1.Delayed[0].Run()
	lbMissRes := lbMissArrive.AreaHits[0].OnAreaHit(0)
	foundMissReturn := false
	for _, sw := range lbMissRes.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundMissReturn = true
		}
	}
	if !foundMissReturn || !b.borrowedUsed {
		t.Fatalf("expected LuBu E1 miss to immediately restore kkSkillE + copy CD, got %+v", lbMissRes.SlotSwaps)
	}

	// 5. Quan Vu (10000056): E1 -> E2 -> kkSkillE + copy CD; E1 timeout -> kkSkillE + copy CD
	b.OnSpawn(ctx)
	ctx.Actors = []ActorPosSnapshot{{ID: 208, TankID: 10000056, Camp: 2, X: 620, Y: 500, Alive: true}}
	b.OnUseSkill(ctx, 1, 208, 620, 500)
	qvE1 := b.OnUseSkill(ctx, 1, 0, 620, 500)
	if b.borrowedUsed || qvE1.SlotSwaps[0].SkillID != 331211 {
		t.Fatalf("expected QuanVu E1 to swap to 331211 and keep slotBorrow open, got %+v", qvE1.SlotSwaps)
	}
	qvE2 := b.OnUseSkill(ctx, 1, 208, 620, 500)
	if !b.borrowedUsed {
		t.Fatalf("expected QuanVu E2 cast to close borrow slot")
	}
	foundQVReturn := false
	for _, sw := range qvE2.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundQVReturn = true
		}
	}
	if !foundQVReturn {
		t.Fatalf("expected QuanVu E2 to return kkSkillE + copy CD, got %+v", qvE2.SlotSwaps)
	}
	// Timeout case
	b.OnSpawn(ctx)
	b.OnUseSkill(ctx, 1, 208, 620, 500)
	b.OnUseSkill(ctx, 1, 0, 620, 500)
	qvTimeout := b.OnTick(ctx, time.Now().UnixMilli()+3050)
	foundQVTimeout := false
	for _, sw := range qvTimeout.SlotSwaps {
		if sw.SlotNo == 1 && sw.SkillID == kkSkillE && sw.CooldownMS > 0 {
			foundQVTimeout = true
		}
	}
	if !foundQVTimeout {
		t.Fatalf("expected QuanVu E1 timeout to return kkSkillE + copy CD, got %+v", qvTimeout.SlotSwaps)
	}
}
