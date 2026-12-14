package game

import (
	"math"
	"testing"
	"time"
)

func TestNezhaRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(nzTankID)
	nz, ok := beh.(*NezhaBehavior)
	if !ok {
		t.Fatalf("expected *NezhaBehavior for %d, got %T", nzTankID, beh)
	}
	cfg := GetTankConfig(nzTankID)
	ctx := &ActorContext{
		ActorID:   101,
		TankID:    nzTankID,
		Camp:      1,
		PosX:      500,
		PosY:      500,
		TargetX:   900,
		TargetY:   500,
		Config:    cfg,
		Bounds:    ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		HasHPLoss: true,
		HPLoss:    100,
	}
	nz.OnSpawn(ctx)

	// dest == pos guard across slots
	if res := nz.OnUseSkill(ctx, 0, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected dest==pos on slot 0 to be ignored, got %+v", res)
	}
	if res := nz.OnUseSkill(ctx, 1, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected dest==pos on slot 1 to be ignored, got %+v", res)
	}
	if res := nz.OnUseSkill(ctx, 2, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected dest==pos on slot 2 to be ignored, got %+v", res)
	}
	if res := nz.OnUseSkill(ctx, 10, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected dest==pos on slot 10 to be ignored, got %+v", res)
	}
	// Space > 720px guard
	if res := nz.OnUseSkill(ctx, 2, 0, 1400, 500); res.HasEffects() {
		t.Fatalf("expected Space > 720px to be ignored, got %+v", res)
	}

	// 1. Passive: basic damage does NOT grant stacks; skill damage stacks 356121 & 356122 up to 5
	if res := nz.OnTakeDamage(ctx, 202, 100, false); res.HasEffects() {
		t.Fatalf("expected non-skill damage NOT to trigger 356121/356122, got %+v", res)
	}
	for i := 1; i <= 6; i++ {
		res := nz.OnTakeDamage(ctx, 202, 100, true)
		if len(res.Buffs) != 2 {
			t.Fatalf("expected 2 stack buffs on skill hit %d, got %+v", i, res.Buffs)
		}
		want := uint8(i)
		if want > 5 {
			want = 5
		}
		if res.Buffs[0].Stacks != want || res.Buffs[1].Stacks != want {
			t.Fatalf("hit %d expected stacks=%d, got %+v", i, want, res.Buffs)
		}
	}

	// 1b. Passive 356103 OnControl: 10% missing HP + -10% cooldowns with 3s ICD
	ctrlRes := nz.OnControl(ctx, 202, 373421)
	if math.Abs(ctrlRes.HealSelfMissingPct-0.10) > 1e-6 || len(ctrlRes.CooldownPcts) != 3 {
		t.Fatalf("unexpected OnControl result: %+v", ctrlRes)
	}
	if again := nz.OnControl(ctx, 202, 373421); again.HasEffects() {
		t.Fatalf("expected OnControl 3s ICD to suppress immediate repeat, got %+v", again)
	}

	// 2. Normal Basic (356100)
	bRes := nz.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Template != nzBasicNormal || bRes.Fires[0].ForceCrit {
		t.Fatalf("unexpected normal basic: %+v", bRes)
	}

	// 3. E1 (356201) -> 50ms windup + 800px/s non-piercing through-walls ring + E2 (356211) dash
	e1Res := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1Res.SlotSwaps) != 1 || e1Res.SlotSwaps[0].SkillID != nzSkillE2 || len(e1Res.Delayed) < 1 {
		t.Fatalf("unexpected E1 result: %+v", e1Res)
	}
	e1Fire := e1Res.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if len(e1Fire.Fires) != 1 || !e1Fire.Fires[0].ThroughWalls || e1Fire.Fires[0].Piercing || e1Fire.Fires[0].Speed != 800 || e1Fire.Fires[0].LifeMS != 600 || e1Fire.Fires[0].DamageMult != 2.12 || !e1Fire.Fires[0].EmitNPCBulletHit {
		t.Fatalf("unexpected E1 fire: %+v", e1Fire)
	}
	// OnEnd spawn return ring 356501 -> catch grants 356501 + 1500ms CD
	retMiss := e1Fire.Fires[0].OnEnd(980, 500)
	if len(retMiss.Fires) != 1 || retMiss.Fires[0].Template != nzSkillEReturn || retMiss.Fires[0].Speed != 300 || !retMiss.Fires[0].ReturnToCaster || retMiss.Fires[0].HitRadius != 48 {
		t.Fatalf("unexpected return ring: %+v", retMiss)
	}
	caught := retMiss.Fires[0].OnEnd(500, 500)
	if len(caught.Buffs) != 1 || caught.Buffs[0].TemplateID != nzBuffECaught || len(caught.Cooldowns) != 1 || caught.Cooldowns[0].CooldownMS != 1500 {
		t.Fatalf("unexpected ring catch result: %+v", caught)
	}
	if dupCatch := retMiss.Fires[0].OnEnd(500, 500); dupCatch.HasEffects() {
		t.Fatalf("expected duplicate catch on same E cast to be ignored, got %+v", dupCatch)
	}

	e2Res := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	if !e2Res.BypassCooldown || len(e2Res.Moves) != 1 || e2Res.Moves[0].MoveType != 3 || e2Res.Moves[0].Speed != 720 {
		t.Fatalf("unexpected E2 dash: %+v", e2Res)
	}

	// 4. R normal (356401): 600px/s 800ms piercing through-walls projectile (1.69x)
	rRes := nz.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Template != nzSkillR || rRes.Fires[0].DamageMult != 1.69 || rRes.Fires[0].Speed != 600 || rRes.Fires[0].LifeMS != 800 || !rRes.Fires[0].Piercing || !rRes.Fires[0].ThroughWalls {
		t.Fatalf("unexpected R normal: %+v", rRes)
	}

	// 5. Space (356301): warning SceneItem + vanish + land (216px ExactCenter + OnAreaHit) + form end (13100ms 30s CD)
	spRes := nz.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(spRes.Delayed) != 3 || len(spRes.Objects) != 1 || spRes.Objects[0].Template != nzBuffSpWindup {
		t.Fatalf("expected 3 delayed phases + 356314 SceneItem for Space, got %+v", spRes)
	}
	spRes.Objects[0].OnSpawned(777)
	vanish := spRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	if vanish.ImmuneMS != 1000 || !vanish.CleanseCC || vanish.HealSelfMissingPct != 0.40 || !nz.IsMoveLocked(time.Now().UnixMilli()+500) {
		t.Fatalf("unexpected Space vanish: %+v", vanish)
	}
	land := spRes.Delayed[1].Run()
	if len(land.AreaHits) != 1 || land.AreaHits[0].Radius != 216 || !land.AreaHits[0].ExactCenter || len(land.Buffs) != len(nzFormBuffs)+1 || len(land.SlotSwaps) != 3 || len(land.Objects) != 1 || !land.Objects[0].DestroyOnExpire {
		t.Fatalf("unexpected Space land: %+v", land)
	}
	hitBonus := land.AreaHits[0].OnAreaHit(2)
	if len(hitBonus.Buffs) != 2 || hitBonus.Buffs[0].TemplateID != nzBuffSpStackHP || hitBonus.Buffs[0].Stacks != 2 || !hitBonus.Buffs[0].PreAreaHit || hitBonus.Buffs[1].TemplateID != nzBuffSpStackAtk || hitBonus.Buffs[1].Stacks != 2 || math.Abs(hitBonus.HealSelfMissingPct-(1.0-0.64)) > 1e-6 {
		t.Fatalf("unexpected Space OnAreaHit(2): %+v", hitBonus)
	}

	// 6. Form active: Basic 9 crit pellets (0.5x + ForceCrit + StructureDmgMult 0.5 + PerTargetDecay 0.7), E 3 rings (RepeatHitScale 0.2), R 3 projectiles
	fbRes := nz.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(fbRes.Fires) != 9 || fbRes.Fires[0].Template != nzBasicForm || !fbRes.Fires[0].ForceCrit || fbRes.Fires[0].StructureDmgMult != 0.5 || fbRes.Fires[0].Budget == nil || fbRes.Fires[0].Budget.PerTargetDecay != 0.70 {
		t.Fatalf("unexpected form basic: %+v", fbRes)
	}
	feRes := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	feFire := feRes.Delayed[0].RunEx(&DelayedContext{PosX: 800, PosY: 500})
	if len(feFire.Fires) != 3 || feFire.Fires[0].Template != nzSkillEForm || feFire.Fires[0].Budget == nil || feFire.Fires[0].Budget.RepeatHitScale != 0.2 {
		t.Fatalf("unexpected form E fires: %+v", feFire)
	}
	frRes := nz.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(frRes.Fires) != 3 || frRes.Fires[0].Template != nzSkillRForm {
		t.Fatalf("unexpected form R projectiles: %+v", frRes)
	}

	// Form end removes buffs, swaps back, starts 30s Space cooldown
	endRes := spRes.Delayed[2].Run()
	if len(endRes.SlotSwaps) < 2 || len(endRes.Cooldowns) != 1 || endRes.Cooldowns[0].CooldownMS != 30000 {
		t.Fatalf("unexpected Space end result: %+v", endRes)
	}
}

func TestNezhaBattleStateMechanics(t *testing.T) {
	bs := NewBattleState(180000)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 1000
	bs.AddMember(101, 3050, 1, nzTankID, 500, 500)
	bs.AddMember(202, 5000, 2, 10000019, 600, 500)

	// 1. Dynamic MaxHP buffs (356312 +20%, 356324 2 stacks +20% -> +40% MaxHP)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: nzBuffSpMaxHP, Stacks: 1, DurationMS: 12000}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: nzBuffSpStackHP, Stacks: 2, DurationMS: 12000}, 101, now)
	newMax, newHP, _, changed := bs.SyncMemberMaxHP(101, now)
	wantMax := int32(math.Round(3050 * 1.40))
	if !changed || newMax != wantMax || newHP != wantMax {
		t.Fatalf("expected dynamic MaxHP=%d HP=%d changed=true, got max=%d hp=%d changed=%v", wantMax, wantMax, newMax, newHP, changed)
	}
	// 356311 is positive CritState (EffectType 31, Aspect 1), must NOT trigger IsSilenced or HasHardControl
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 356311, Stacks: 1, DurationMS: 12000}, 101, now)
	if bs.IsSilenced(101, now) || bs.HasHardControl(101, now) {
		t.Fatalf("356311 CritState buff must NOT silence or hard-control caster")
	}
	// Removing MaxHP buffs restores BaseMaxHP and clamps HP
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 101, TemplateID: nzBuffSpMaxHP}, 101, now+100)
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 101, TemplateID: nzBuffSpStackHP}, 101, now+100)
	restoredMax, restoredHP, _, restChanged := bs.SyncMemberMaxHP(101, now+100)
	if !restChanged || restoredMax != 3050 || restoredHP != 3050 {
		t.Fatalf("expected restored MaxHP/HP=3050, got max=%d hp=%d", restoredMax, restoredHP)
	}

	// 2. Buff 356111 halves incoming enemy CC duration
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: nzBuffProtBasic, Stacks: 1, DurationMS: 1500}, 101, now)
	_, ccDur, _ := bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: nzBuffRRoot, Stacks: 1, DurationMS: 1000}, 202, now)
	if ccDur != 500 {
		t.Fatalf("expected 356111 to halve 1000ms root to 500ms, got %d", ccDur)
	}

	// 3. E3 RepeatHitScale 0.2 and Form Basic PerTargetDecay 0.70 through calculateDamageEx
	budgetE := &VolleyBudget{RepeatHitScale: 0.2}
	bE1 := &BulletFlight{OwnerID: 101, Camp: 1, Template: nzSkillEForm, Power: 243, DamageMult: 2.12, School: "physical", Budget: budgetE}
	bE2 := &BulletFlight{OwnerID: 101, Camp: 1, Template: nzSkillEForm, Power: 243, DamageMult: 2.12, School: "physical", Budget: budgetE}
	dmg1, _ := bs.calculateDamageEx(bE1, 202, now)
	dmg2, _ := bs.calculateDamageEx(bE2, 202, now)
	ratioE := float64(dmg2) / float64(dmg1)
	if dmg1 <= 0 || math.Abs(ratioE-0.2) > 0.02 {
		t.Fatalf("expected 2nd form E ring to deal 20%% of 1st (%d -> %d, ratio=%.3f)", dmg1, dmg2, ratioE)
	}

	budgetB := &VolleyBudget{PerTargetDecay: 0.70}
	bBasic1 := &BulletFlight{OwnerID: 101, Camp: 1, Template: nzBasicForm, Power: 243, DamageMult: 0.5, ForceCrit: true, Basic: true, School: "physical", Budget: budgetB}
	bBasic2 := &BulletFlight{OwnerID: 101, Camp: 1, Template: nzBasicForm, Power: 243, DamageMult: 0.5, ForceCrit: true, Basic: true, School: "physical", Budget: budgetB}
	bd1, c1 := bs.calculateDamageEx(bBasic1, 202, now)
	bd2, c2 := bs.calculateDamageEx(bBasic2, 202, now)
	ratioB := float64(bd2) / float64(bd1)
	if !c1 || !c2 || bd1 <= 0 || math.Abs(ratioB-0.70) > 0.02 {
		t.Fatalf("expected form basic decay 0.70 (%d -> %d, ratio=%.3f, crit=%v/%v)", bd1, bd2, ratioB, c1, c2)
	}

	// 4. 356322 halves incoming shields (AddShield & AddNamedShieldEx)
	bs.ApplyBuff(BuffEvent{TargetID: 202, TemplateID: nzBuffSpAntiHeal, Stacks: 1, DurationMS: 3000}, 101, now)
	if sh, ok := bs.AddShield(202, 1000, 0); !ok || sh != 500 {
		t.Fatalf("expected 356322 to halve AddShield(1000)->500, got %d ok=%v", sh, ok)
	}
	if sh2, ok := bs.AddNamedShieldEx(202, 202, 323301, 400, 0, 2000, 0, 0, now); !ok || sh2 != 700 {
		t.Fatalf("expected 356322 to halve AddNamedShieldEx(400)->+200 (total 700), got %d ok=%v", sh2, ok)
	}

	// 5. IsHarmfulControlBuff detects enemy NPC casters (not just bs.States)
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*MapNPC)
	}
	bs.NPCs[8801] = &MapNPC{ID: 8801, Camp: 2, Type: 7, Alive: true, HP: 1000, MaxHP: 1000}
	if !bs.IsHarmfulControlBuff(8801, BuffEvent{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 500}) {
		t.Fatalf("expected IsHarmfulControlBuff to detect enemy MapNPC stun caster")
	}

	// 6. E1 emits BulletHitEvent against crate (Type=1) and immune enemy player so 356501 always spawns
	bs.NPCs[8802] = &MapNPC{ID: 8802, Camp: 0, Type: 1, Alive: true, HP: 1000, MaxHP: 1000, X: 620, Y: 500}
	cratePositions := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 202: {X: 1500, Y: 500}}
	if bs.Bullets == nil {
		bs.Bullets = make(map[uint32]*BulletFlight)
	}
	bs.Bullets[9901] = &BulletFlight{
		OwnerID: 101, Camp: 1, Template: nzSkillE, StartX: 500, StartY: 500, DestX: 980, DestY: 500,
		Speed: 800, StartTime: now, LifeMS: 600, Power: 243, DamageMult: 2.12, School: "physical",
		ThroughWalls: true, EmitNPCBulletHit: true, BlowOnEnd: true, HitRadius: 36,
	}
	crateRes := bs.TickAt(now+200, cratePositions)
	if len(crateRes.BulletHits) != 1 || crateRes.BulletHits[0].TargetID != 8802 || crateRes.BulletHits[0].Template != nzSkillE {
		t.Fatalf("expected E1 hitting Type=1 crate to emit BulletHitEvent, got %+v", crateRes.BulletHits)
	}
}

func TestNezhaOnControlInterruptAndE2ServerOnly(t *testing.T) {
	nz := NewTankBehavior(nzTankID).(*NezhaBehavior)
	cfg := GetTankConfig(nzTankID)
	ctx := &ActorContext{ActorID: 101, TankID: nzTankID, Camp: 1, PosX: 500, PosY: 500, Config: cfg}
	nz.OnSpawn(ctx)

	// Start E1 -> opens 3000ms E2 window
	nz.OnUseSkill(ctx, 1, 0, 900, 500)
	ctrl := nz.OnControl(ctx, 202, 373421)
	if len(ctrl.CooldownPcts) != 3 || !ctrl.CooldownPcts[0].ServerOnly {
		t.Fatalf("expected OnControl slot 1 CooldownPctEvent.ServerOnly=true while E2 active, got %+v", ctrl.CooldownPcts)
	}
	if len(ctrl.SkillStops) != 1 || ctrl.SkillStops[0].SkillID != nzSkillE {
		t.Fatalf("expected OnControl stun during 50ms E1 windup to emit immediate SkillStop, got %+v", ctrl.SkillStops)
	}
}

func TestNezhaWindupCancelPreservesFormEndAndE2Timer(t *testing.T) {
	nz := NewTankBehavior(nzTankID).(*NezhaBehavior)
	cfg := GetTankConfig(nzTankID)
	ctx := &ActorContext{
		ActorID: 101, TankID: nzTankID, Camp: 1, PosX: 500, PosY: 500, Config: cfg,
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	nz.OnSpawn(ctx)

	// (a) Enter Space form (landed == true), then cast E1 and get stunned during 50ms E1 windup:
	// form end timer at 13100ms MUST still clear formCast, revert slots, and start 30s Space CD!
	spRes := nz.OnUseSkill(ctx, 2, 0, 750, 500)
	spRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	spRes.Delayed[1].Run()

	eFormRes := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	ctrl := nz.OnControl(ctx, 202, 373421)
	if len(ctrl.SkillStops) != 1 || ctrl.SkillStops[0].SkillID != nzSkillEForm {
		t.Fatalf("expected OnControl stun during form E1 windup to emit SkillStop(356221), got %+v", ctrl.SkillStops)
	}
	// Delayed[0] at 50ms must now be a no-op (not firing ring and not duplicating SkillStop)
	if fireDup := eFormRes.Delayed[0].RunEx(&DelayedContext{PosX: 750, PosY: 500, Controlled: true}); fireDup.HasEffects() {
		t.Fatalf("expected E1 windup RunEx after OnControl interrupt to be no-op, got %+v", fireDup)
	}
	// Form end timer at 13100ms must STILL execute!
	endRes := spRes.Delayed[2].Run()
	if len(endRes.Cooldowns) != 1 || endRes.Cooldowns[0].CooldownMS != 30000 || len(endRes.SlotSwaps) < 2 {
		t.Fatalf("expected Space form end timer to still run after stunned E1 windup, got %+v", endRes)
	}
	if nz.formCast != nil {
		t.Fatalf("expected nz.formCast cleared after form end")
	}

	// (b) Cast E1, cast Space and get stunned in 100ms Space windup inside E2 3000ms window:
	// E2 timeout at 3000ms MUST still revert slot 1 back to 356201!
	nz.OnSpawn(ctx)
	eBaseRes := nz.OnUseSkill(ctx, 1, 0, 900, 500)
	eBaseRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500})
	spWinRes := nz.OnUseSkill(ctx, 2, 0, 750, 500)
	spWinRes.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Controlled: true})

	// Simulate 3000ms elapsed for E2 timeout
	nz.mu.Lock()
	nz.e2UntilMS = time.Now().UnixMilli() - 1
	nz.mu.Unlock()
	e2Timeout := eBaseRes.Delayed[1].Run()
	if len(e2Timeout.SlotSwaps) != 1 || e2Timeout.SlotSwaps[0].SkillID != nzSkillE {
		t.Fatalf("expected E2 3000ms timeout to still revert slot 1 to 356201 after Space windup CC, got %+v", e2Timeout)
	}
}

func TestNezhaOnControlFilterMatchesPythonReceivedControl(t *testing.T) {
	nz := NewTankBehavior(nzTankID).(*NezhaBehavior)
	cfg := GetTankConfig(nzTankID)
	ctx := &ActorContext{ActorID: 101, TankID: nzTankID, Camp: 1, PosX: 500, PosY: 500, Config: cfg}
	nz.OnSpawn(ctx)

	// Non-received_control inputs (push=0, stasis 354404/367303 EffectType=56, Space-only ban 329311 ValB=4) must NOT trigger 356103
	for _, tpl := range []uint32{0, 354404, 367303, 329311} {
		if res := nz.OnControl(ctx, 202, tpl); res.HasEffects() {
			t.Fatalf("expected templateID=%d NOT to proc Nezha 356103 OnControl passive, got %+v", tpl, res)
		}
	}

	// Root (331204 EffectType=36) and BanActions with ValB&8!=0 (334411 ValB=30) DO trigger 356103
	rootRes := nz.OnControl(ctx, 202, 331204)
	if math.Abs(rootRes.HealSelfMissingPct-0.10) > 1e-6 || len(rootRes.CooldownPcts) != 3 {
		t.Fatalf("expected Root 331204 to trigger Nezha 356103, got %+v", rootRes)
	}
	nz.mu.Lock()
	nz.controlCDUntilMS = 0
	nz.mu.Unlock()
	banRes := nz.OnControl(ctx, 202, 334411)
	if math.Abs(banRes.HealSelfMissingPct-0.10) > 1e-6 || len(banRes.CooldownPcts) != 3 {
		t.Fatalf("expected ValB=30 (&8) 334411 to trigger Nezha 356103, got %+v", banRes)
	}
}
