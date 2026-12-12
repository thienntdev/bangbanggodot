package game

import (
	"math"
	"testing"
	"time"
)

func newKiritoUnitState(t *testing.T) (*KiritoBehavior, *ActorContext, *BattleState) {
	t.Helper()
	beh := NewTankBehavior(kiTankID)
	ki, ok := beh.(*KiritoBehavior)
	if !ok {
		t.Fatalf("expected *KiritoBehavior for %d, got %T", kiTankID, beh)
	}
	cfg := GetTankConfig(kiTankID)
	ctx := &ActorContext{
		ActorID:        101,
		TankID:         kiTankID,
		Camp:           1,
		PosX:           500,
		PosY:           500,
		TargetX:        800,
		TargetY:        500,
		Config:         cfg,
		FireIntervalMS: GetGamePace().ScaleFireRateMS(uint32(cfg.FireRateMS)),
		PhysAttack:     cfg.Combat.Attack,
		Bounds:         ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	ki.OnSpawn(ctx)

	bs := NewBattleState(180000)
	bs.AddMember(101, int32(cfg.HP), 1, kiTankID, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.AddMember(202, 3000, 2, 10000002, 650, 500)
	bs.MapBounds = ctx.Bounds
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000

	sp := ki.OnSpawnResult(ctx)
	now := time.Now().UnixMilli()
	for _, bf := range sp.Buffs {
		bs.ApplyBuff(bf, 101, now)
	}
	return ki, ctx, bs
}

func TestKiritoRegistrationSpawnAndConfig(t *testing.T) {
	ki, ctx, bs := newKiritoUnitState(t)
	cfg := ctx.Config
	if cfg == nil || cfg.Combat.Attack != 258 || cfg.HP != 2651 || cfg.FireRateMS != 1357 || cfg.MoveSpeed != 175 {
		t.Fatalf("unexpected Kirito config: %+v", cfg)
	}
	sk := TankSkillsMap[kiTankID]
	if sk != [4]uint32{371201, 371301, 371101, 371401} {
		t.Fatalf("unexpected Kirito skill slots: %v", sk)
	}
	if !bs.HasBuffFromCaster(101, kiPassive1, 101, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(101, kiPassive2, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected passive buffs 371101 and 371102 on spawn")
	}
	sp := ki.OnSpawnResult(ctx)
	if len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SkillID != kiBasicNormal || !sp.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected OnSpawnResult to swap slot 0 to 371100 keeping CD, got %+v", sp.SlotSwaps)
	}
}

func TestKiritoBasicAttackSpeedsCDAndEmpowered10Stacks(t *testing.T) {
	ki, ctx, bs := newKiritoUnitState(t)
	now := time.Now().UnixMilli()

	// 1. start == dest must be rejected cleanly
	if zero := ki.OnUseSkill(ctx, 0, 0, 500, 500); zero.HasEffects() {
		t.Fatalf("expected start==dest slot 0 cast to return empty result, got %+v", zero)
	}

	// 2. Normal basic attack: fixed 408px range, 583 speed, ExactCooldown slot 0
	bNorm := ki.OnUseSkill(ctx, 0, 0, 620, 500)
	if len(bNorm.Fires) != 1 || bNorm.Fires[0].Template != kiBasicNormal || bNorm.Fires[0].Speed != 583 || bNorm.Fires[0].DestX != 908 {
		t.Fatalf("expected normal basic 371100 (408px @ 583), got %+v", bNorm.Fires)
	}
	if len(bNorm.Cooldowns) != 1 || bNorm.Cooldowns[0].SlotNo != 0 || !bNorm.Cooldowns[0].ExactCooldown || bNorm.Cooldowns[0].CooldownMS != ctx.FireIntervalMS {
		t.Fatalf("expected exact slot 0 cooldown=%d, got %+v", ctx.FireIntervalMS, bNorm.Cooldowns)
	}

	// 3. Empower grants 371121..124, swaps slot 0 to 371131 with PreserveCooldown
	ki.mu.Lock()
	emp := ki.empowerLocked(101, ki.epoch, now)
	ki.mu.Unlock()
	if len(emp.Buffs) != 4 || len(emp.SlotSwaps) != 1 || emp.SlotSwaps[0].SkillID != kiBasicBlade || !emp.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected empower result: %+v", emp)
	}

	// 4. Empowered basic fires 371100 (583) + 4 x 371131 (800, ±72°/±144°, 0.75x, 25% lifesteal) + removes 371121 & 371122
	bEmp := ki.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bEmp.Fires) != 5 || bEmp.Fires[0].Speed != 583 || bEmp.Fires[1].Template != kiBasicBlade || bEmp.Fires[1].Speed != 800 || bEmp.Fires[1].Lifesteal != 0.25 {
		t.Fatalf("unexpected empowered basic fires: %+v", bEmp.Fires)
	}
	expectedDeg := []float64{-144, -72, 72, 144}
	for idx, deg := range expectedDeg {
		f := bEmp.Fires[idx+1]
		if f.DamageMult != 0.75 {
			t.Fatalf("expected blade %d DamageMult=0.75, got %v", idx, f.DamageMult)
		}
		rad := deg * math.Pi / 180.0
		wantX := ctx.PosX + int16(math.Round(480*math.Cos(rad)))
		wantY := ctx.PosY + int16(math.Round(480*math.Sin(rad)))
		if f.DestX != wantX || f.DestY != wantY || math.Abs(math.Hypot(float64(f.DestX-f.StartX), float64(f.DestY-f.StartY))-480) > 1.5 {
			t.Fatalf("expected blade %d at %.0f° (480px) dest=(%d,%d), got (%d,%d)", idx, deg, wantX, wantY, f.DestX, f.DestY)
		}
	}
	if len(bEmp.Buffs) != 2 || !bEmp.Buffs[0].Remove || !bEmp.Buffs[1].Remove || len(bEmp.Cooldowns) != 1 || !bEmp.Cooldowns[0].ExactCooldown {
		t.Fatalf("expected empowered basic to remove 371121/371122 and emit exact slot 0 CD: %+v", bEmp)
	}

	// 5. OnBulletHit(371131) returns Stacks=0 (incrementable to 10 stacks) & guards dead / shield-blocked
	deadCtx := *ctx
	deadCtx.AttackerDead = true
	if r := ki.OnBulletHit(&deadCtx, kiBasicBlade, 201); r.HasEffects() {
		t.Fatalf("expected no pierce stack when attacker dead")
	}
	blkCtx := *ctx
	blkCtx.ShieldBlocked = true
	if r := ki.OnBulletHit(&blkCtx, kiBasicBlade, 201); r.HasEffects() {
		t.Fatalf("expected no pierce stack when fully blocked by shield")
	}
	hitRes := ki.OnBulletHit(ctx, kiBasicBlade, 201)
	if len(hitRes.Buffs) != 1 || hitRes.Buffs[0].TemplateID != kiBuffLifest || hitRes.Buffs[0].Stacks != 0 {
		t.Fatalf("expected 371132 Stacks=0 increment buff, got %+v", hitRes.Buffs)
	}
	for i := 0; i < 12; i++ {
		bs.ApplyBuff(hitRes.Buffs[0], 101, now)
	}
	st := bs.States[101].ActiveBuffs[kiBuffLifest].Stacks
	if st != 10 {
		t.Fatalf("expected 371132 to stack up to 10, got %d", st)
	}
	pierceBonus := AttrBonusLocked(bs.States[101], now, AttrPhysPierce)
	if math.Abs(pierceBonus-1.0) > 1e-6 {
		t.Fatalf("expected +100%% (1.0) physical pierce at 10 stacks, got %v", pierceBonus)
	}
}

func TestKiritoEDashStepsCarryWallSlamAndInterrupt(t *testing.T) {
	ki, ctx, bs := newKiritoUnitState(t)

	// 1. start == dest rejected
	if zero := ki.OnUseSkill(ctx, 1, 0, 500, 500); zero.HasEffects() {
		t.Fatalf("expected start==dest E to return empty, got %+v", zero)
	}

	// 2. E clips against solid wall at X=700..750 -> dest X clipped to ~664 (castWall=true)
	ctxWall := *ctx
	ctxWall.DashWalls = []WallRect{{Left: 700, Top: 400, Right: 750, Bottom: 600}}
	eRes := ki.OnUseSkill(&ctxWall, 1, 0, 900, 500)
	if len(eRes.Moves) != 1 || eRes.Moves[0].MoveType != 3 || eRes.Moves[0].Speed != 1200 {
		t.Fatalf("expected E dash move, got %+v", eRes.Moves)
	}
	if len(eRes.AreaHits) != 0 || len(eRes.Delayed) != 1 {
		t.Fatalf("expected E to sweep via 20ms Delayed step (not instant AreaHit at t=0), got area=%d delayed=%d", len(eRes.AreaHits), len(eRes.Delayed))
	}
	if eRes.Moves[0].DestX >= 700 {
		t.Fatalf("expected E dash to stop before wall at X=700, got DestX=%d", eRes.Moves[0].DestX)
	}

	// 3. Busy lock during active dash blocks Space/R/Basic
	if r := ki.OnUseSkill(&ctxWall, 2, 0, 600, 500); r.HasEffects() {
		t.Fatalf("expected active E dash to block Space")
	}

	// 4. First 20ms step cannot hit enemy standing at far end (660, 500)
	d := ki.dash
	step1 := ki.runDashStep(d, &DelayedContext{PosX: 519, PosY: 500, Bounds: ctxWall.Bounds}, d.startAt+20)
	if len(step1.AreaHits) != 1 || step1.AreaHits[0].HalfWidth != 0 {
		t.Fatalf("expected 20ms E step with 0 HalfWidth (36px hitbox contact), got %+v", step1.AreaHits)
	}
	posFar := map[uint32]*MemberPos{101: {X: 519, Y: 500}, 201: {X: 660, Y: 500}, 202: {X: 1500, Y: 1500}}
	_, hitsFar := bs.ApplyAreaHit(101, 1, step1.AreaHits[0], posFar, d.startAt+20)
	if len(hitsFar) != 0 {
		t.Fatalf("expected first 20ms E step NOT to hit far target at 660, hits=%v", hitsFar)
	}

	// 5. Carry -> wall slam deals 1.45x physical + HealSelfFlat 1.0x + Empower (NOT old 20% missing HP)
	hpBeforeSlam := bs.States[201].HP
	cRes := ki.runCarryStep(&kiCarryState{
		actorID: 101, targetID: 201, ep: ki.epoch, destX: 664, destY: 500, startAt: 100, endAt: 200, wall: true, power: 258,
	}, nil, 250)
	if len(cRes.AreaHits) != 1 || cRes.AreaHits[0].DamageMult != 1.45 || cRes.AreaHits[0].WallSlamMissingPct != 0 || cRes.HealSelfFlat != 258 {
		t.Fatalf("unexpected Kirito wall slam result: %+v", cRes)
	}
	slamPos := map[uint32]*MemberPos{101: {X: 664, Y: 500}, 201: {X: 664, Y: 500}}
	_, slamHits := bs.ApplyAreaHit(101, 1, cRes.AreaHits[0], slamPos, 250)
	if len(slamHits) != 1 {
		t.Fatalf("expected wall slam to hit target 201")
	}
	// Enemy 201 (Armor=150 default, Kirito Pierce=34): 258*1.45 * 300/(300+116) ~ 270 dmg
	if bs.States[201].HP >= hpBeforeSlam-200 {
		t.Fatalf("expected wall slam 1.45x physical damage to deal >200 HP even at full HP, delta=%d", hpBeforeSlam-bs.States[201].HP)
	}

	// 6. CC interrupt stops E dash cleanly
	ki.OnSpawn(ctx)
	ki.OnUseSkill(ctx, 1, 0, 900, 500)
	d2 := ki.dash
	ccStep := ki.runDashStep(d2, &DelayedContext{PosX: 540, PosY: 500, Controlled: true}, d2.startAt+30)
	if len(ccStep.Moves) != 1 || ccStep.Moves[0].MoveType != 5 || len(ccStep.Buffs) != 1 || !ccStep.Buffs[0].Remove {
		t.Fatalf("expected Controlled during E dash to emit MoveType 5 stop + remove 371201, got %+v", ccStep)
	}
	if ki.dash != nil {
		t.Fatalf("expected ki.dash cleared after CC interrupt")
	}
}

func TestKiritoSpaceSplitDamageAimUpdateAndVanish(t *testing.T) {
	ki, ctx, bs := newKiritoUnitState(t)
	now := time.Now().UnixMilli()

	sp := ki.OnUseSkill(ctx, 2, 0, 700, 500)
	if sp.ImmuneMS != 1500 || len(sp.Delayed) != 16 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	if !ki.IsMoveLocked(now + 100) {
		t.Fatalf("expected Kirito MoveLocked during 1500ms Space vanish")
	}
	// CC tick during Space does NOT interrupt active vanish
	if tickCC := ki.OnTick(&ActorContext{ActorID: 101, Controlled: true}, now+200); len(tickCC.Buffs) != 0 || ki.vanish == nil {
		t.Fatalf("expected active vanish NOT to be interrupted by CC, got %+v", tickCC)
	}
	// UpdateChannelAim (C514) updates final strike direction to +Y (500, 700)
	if !ki.UpdateChannelAim(500, 700) {
		t.Fatalf("expected UpdateChannelAim during Space vanish to return true")
	}
	cut14 := sp.Delayed[14].Run()
	if len(cut14.Skills) != 1 || cut14.Skills[0].Template != kiSkillSpFin || cut14.Skills[0].Ready != 1 || cut14.Skills[0].DestY != 724 {
		t.Fatalf("expected cut 14 telegraph aimed toward updated C514 aim (500,724), got %+v", cut14.Skills)
	}

	// Verify SplitByHitCount & ExtraTrueMissingPct via real BattleState.ApplyAreaHit
	// Two targets at (500, 600) and (500, 650), both missing 1000 HP (2000/3000)
	bs.States[201].HP = 2000
	bs.States[202].HP = 2000
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: kiBuffSpVan, InstID: kiBuffSpVan, DurationMS: 1500}, 101, now)
	fin := sp.Delayed[15].Run()
	if len(fin.AreaHits) != 1 || !fin.AreaHits[0].SplitByHitCount || fin.AreaHits[0].ExtraTrueMissingPct != 0.20 || fin.AreaHits[0].DamageMult != 1.75 {
		t.Fatalf("expected combined SplitByHitCount final AreaHit, got %+v", fin.AreaHits)
	}
	pos2Targets := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 600}, 202: {X: 500, Y: 650}}
	_, hits2 := bs.ApplyAreaHit(101, 1, fin.AreaHits[0], pos2Targets, now+1500)
	if len(hits2) != 2 {
		t.Fatalf("expected 2 enemies in updated +Y strip, got %v", hits2)
	}
	// Each enemy took 1/2 of (258*1.75 = 451.5 -> ~225.75 physical mitigated) + 1/2 of (1000*0.20 = 100 true)
	loss2Targets := 2000 - bs.States[201].HP

	// Compare vs 1 enemy alone in strip -> must take ~2x loss!
	bs.States[201].HP = 2000
	pos1Target := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 600}, 202: {X: 1600, Y: 1600}}
	ki2, ctx2, _ := newKiritoUnitState(t)
	spSolo := ki2.OnUseSkill(ctx2, 2, 0, 500, 700)
	finSolo := spSolo.Delayed[15].Run()
	bs.ApplyAreaHit(101, 1, finSolo.AreaHits[0], pos1Target, now+1500)
	loss1Target := 2000 - bs.States[201].HP
	if loss1Target <= loss2Targets+120 || math.Abs(float64(loss1Target)-2*float64(loss2Targets)) > 4 {
		t.Fatalf("expected 2-target split damage (~%d) to be half of solo target damage (~%d)", loss2Targets, loss1Target)
	}
}

func TestKiritoRRangeWindupInterruptLiveBlinkAndRescue(t *testing.T) {
	ki, ctx, bs := newKiritoUnitState(t)

	// 1. Out of range (>360px) or out of bounds must be rejected
	if oor := ki.OnUseSkill(ctx, 10, 0, 900, 500); oor.HasEffects() {
		t.Fatalf("expected R at dist > 360px to return empty")
	}
	if oob := ki.OnUseSkill(ctx, 10, 0, 400, -10); oob.HasEffects() {
		t.Fatalf("expected out-of-bounds R to return empty")
	}

	// 2. Windup CC interrupt cancels R blink (SkillStop 371401)
	rCC := ki.OnUseSkill(ctx, 10, 0, 800, 500)
	if !ki.IsMoveLocked(time.Now().UnixMilli() + 20) {
		t.Fatalf("expected MoveLocked during 50ms R windup")
	}
	stopRes := rCC.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Controlled: true})
	if len(stopRes.SkillStops) != 1 || stopRes.SkillStops[0].SkillID != kiSkillR || stopRes.ImmuneMS != 0 {
		t.Fatalf("expected CC during 50ms R windup to emit SkillStop 371401 and abort blink, got %+v", stopRes)
	}
	if landAfterStop := rCC.Delayed[1].Run(); landAfterStop.HasEffects() {
		t.Fatalf("expected aborted R not to deal landing damage at 550ms")
	}

	// 3. Successful R blink respects live DashWalls (RunEx) and deals 1.27x at 550ms
	ki.OnSpawn(ctx)
	rOk := ki.OnUseSkill(ctx, 10, 0, 800, 500)
	blinkRes := rOk.Delayed[0].RunEx(&DelayedContext{
		PosX:      520,
		PosY:      500,
		DashWalls: []WallRect{{Left: 780, Top: 450, Right: 850, Bottom: 550}},
		Bounds:    ctx.Bounds,
	})
	if blinkRes.ImmuneMS != 500 || len(blinkRes.Moves) != 1 || blinkRes.Moves[0].DestX >= 780 {
		t.Fatalf("expected R blink to clear wall edge <780 and grant ImmuneMS=500, got %+v", blinkRes)
	}
	landRes := rOk.Delayed[1].Run()
	if len(landRes.AreaHits) != 1 || landRes.AreaHits[0].DamageMult != 1.27 || !landRes.AreaHits[0].ExactCenter {
		t.Fatalf("expected R land 1.27x ExactCenter, got %+v", landRes.AreaHits)
	}

	// 4. Passive 371101 Bất Khuất in BattleState negates lethal damage, preserves HP, applies 371111 + 371114 on expiry
	now := time.Now().UnixMilli()
	bs.States[101].HP = 120
	tr, _ := bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape:      "circle",
		StartX:     500,
		StartY:     500,
		DestX:      500,
		DestY:      500,
		Radius:     300,
		School:     "true",
		DamageMult: 5.0,
	}, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}}, now)
	if !bs.States[101].Alive || bs.States[101].HP != 120 {
		t.Fatalf("expected 371101 Bất Khuất to negate lethal hit and preserve HP=120, alive=%v hp=%d", bs.States[101].Alive, bs.States[101].HP)
	}
	if len(tr.TakeDamages) == 0 || !tr.TakeDamages[0].Rescued {
		t.Fatalf("expected TakeDamages[0].Rescued=true, got %+v", tr.TakeDamages)
	}
	if _, has371111 := bs.States[101].ActiveBuffs[kiBuffRescue]; !has371111 {
		t.Fatalf("expected 371111 1.5s immunity buff after lethal rescue")
	}

	// Expiry of 371111 in TickAt(now+1550) creates 371114
	bs.TickAt(now+1550, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}})
	if !bs.HasBuffFromCaster(101, 371114, 101, now+1600) {
		t.Fatalf("expected 371114 CD indicator buff after 371111 expiry")
	}

	// Dynamic water clip mid-dash emits MoveType: 5 stop and updates wall=true without shifting prior start
	ki.OnSpawn(ctx)
	ki.OnUseSkill(ctx, 1, 0, 900, 500)
	dDyn := ki.dash
	dynRes := ki.runDashStep(dDyn, &DelayedContext{
		PosX:      520,
		PosY:      500,
		DashWalls: []WallRect{{Left: 560, Top: 450, Right: 600, Bottom: 550}},
		Bounds:    ctx.Bounds,
	}, dDyn.startAt+60)
	if len(dynRes.Moves) != 1 || dynRes.Moves[0].MoveType != 5 || !dDyn.wall || ki.dash != nil {
		t.Fatalf("expected dynamic mid-dash wall clip to emit MoveType:5 stop and clear ki.dash, moves=%+v wall=%v dash=%v", dynRes.Moves, dDyn.wall, ki.dash)
	}

	// Space final slash against physical-only immunity (Luffy 332205) still lands 20% missing HP true damage
	bs.States[201].HP = 1500
	bs.States[201].MaxHP = 3000
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: 332205, InstID: 332205, DurationMS: 2000}, 201, now+2000)
	spLuffy := AreaHitEvent{
		Shape: "rect", Template: kiSkillSpFin, StartX: 500, StartY: 500, DestX: 724, DestY: 500,
		Radius: 224, HalfWidth: 150, ExactCenter: true, SplitByHitCount: true,
		School: "physical", DamageMult: 1.75, ExtraTrueMissingPct: 0.20,
	}
	bs.ApplyAreaHit(101, 1, spLuffy, map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 600, Y: 500}, 202: {X: 1800, Y: 1800}}, now+2000)
	// 1500 missing * 0.20 = 300 true dmg -> HP should be 1200 even while 332205 blocks 1.75x physical
	if bs.States[201].HP != 1200 {
		t.Fatalf("expected Space ExtraTrueMissingPct=0.20 to still deal 300 true dmg through physical-only immunity 332205, got HP=%d", bs.States[201].HP)
	}

	// Death Mode hazard (applyEnvironmentTrueDamageLocked) triggers Kirito 371101 pre-lethal rescue (preserves HP + Rescued=true)
	ki2, ctx2, bs2 := newKiritoUnitState(t)
	bs2.States[101].HP = 200
	bs2.States[101].Shield = 100
	var dmRes TickResult
	bs2.applyEnvironmentTrueDamageLocked(101, 500, 500, 500, now+3000, &dmRes)
	if !bs2.States[101].Alive || bs2.States[101].HP != 200 || bs2.States[101].Shield != 100 {
		t.Fatalf("expected Death Mode hazard rescue to preserve HP=200 & Shield=100, alive=%v hp=%d sh=%d", bs2.States[101].Alive, bs2.States[101].HP, bs2.States[101].Shield)
	}
	if len(dmRes.TakeDamages) != 1 || !dmRes.TakeDamages[0].Rescued {
		t.Fatalf("expected Death Mode hazard rescue to emit TakeDamages[0].Rescued=true, got %+v", dmRes.TakeDamages)
	}
	// Simulated +35000ms after rescue persists 30s ICD across OnSpawn respawn then allows 2nd rescue!
	ki2.OnSpawn(ctx2)
	for _, bf := range ki2.OnSpawnResult(ctx2).Buffs {
		bs2.ApplyBuff(bf, 101, now+3100)
	}
	var dmEarly TickResult
	bs2.applyEnvironmentTrueDamageLocked(101, 500, 500, 500, now+10000, &dmEarly)
	if bs2.States[101].Alive {
		t.Fatalf("expected KiritoRescueNextAt ICD to persist across OnSpawn and block 2nd rescue at +7s")
	}
	// Fresh respawn after +35s -> rescue available again
	bs2.States[101].Alive = true
	bs2.States[101].HP = 200
	for _, bf := range ki2.OnSpawnResult(ctx2).Buffs {
		bs2.ApplyBuff(bf, 101, now+34000)
	}
	bs2.TickAt(now+35000, map[uint32]*MemberPos{101: {X: 500, Y: 500}}) // expire 371114
	var dmLater TickResult
	bs2.applyEnvironmentTrueDamageLocked(101, 500, 500, 500, now+36000, &dmLater)
	if !bs2.States[101].Alive || bs2.States[101].HP != 200 || len(dmLater.TakeDamages) == 0 || !dmLater.TakeDamages[0].Rescued {
		t.Fatalf("expected simulated +33s past first rescue to re-enable Kirito 371101 rescue, alive=%v hp=%d", bs2.States[101].Alive, bs2.States[101].HP)
	}
}
