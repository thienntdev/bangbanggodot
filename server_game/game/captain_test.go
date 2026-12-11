package game

import (
	"testing"
	"time"
)

func newCaptainTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1009,
		TankID:  10000031,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000031),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 1009, Camp: 1, X: 500, Y: 500, HP: 3025, MaxHP: 3025, Alive: true},
			{ID: 1010, Camp: 1, X: 800, Y: 500, HP: 2000, MaxHP: 2000, Alive: true}, // 300px away (inside 360 & 480 & 600)
			{ID: 1011, Camp: 1, X: 950, Y: 500, HP: 2000, MaxHP: 2000, Alive: true}, // 450px away (inside 480 & 600, outside 360)
			{ID: 1012, Camp: 1, X: 1200, Y: 500, HP: 2000, MaxHP: 2000, Alive: true}, // 700px away (outside all ranges)
			{ID: 2002, Camp: 2, X: 850, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
		},
	}
}

func TestCaptainRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000031)
	if _, ok := beh.(*CaptainBehavior); !ok {
		t.Fatalf("expected *CaptainBehavior for 10000031, got %T", beh)
	}
	cfg := GetTankConfig(10000031)
	if cfg == nil {
		t.Fatal("missing tank config for 10000031")
	}
	if cfg.Combat.Attack != 221 || cfg.Combat.Pierce != 30 {
		t.Fatalf("unexpected Captain stats: %+v", cfg.Combat)
	}
}

func TestCaptainSpawnPassiveBasicAndAuraInspire(t *testing.T) {
	ctx := newCaptainTestCtx()
	beh := NewTankBehavior(10000031).(*CaptainBehavior)
	beh.OnSpawn(ctx)

	sp := beh.OnSpawnResult(ctx)
	if len(sp.Cooldowns) != 1 || !sp.Cooldowns[0].HasCount || sp.Cooldowns[0].Count != 2 {
		t.Fatalf("expected E 2 charges in OnSpawnResult, got %+v", sp.Cooldowns)
	}
	// Self 323101 + 3 allies (1009,1010,1011) * 3 aura buffs = 1 + 9 = 10 buffs
	if len(sp.Buffs) != 10 {
		t.Fatalf("expected 10 spawn buffs (323101 + 3 allies aura), got %d", len(sp.Buffs))
	}
	for _, b := range sp.Buffs {
		if b.TargetID == 1012 || b.TargetID == 2002 {
			t.Fatalf("unexpected aura buff on out-of-range ally or enemy: %+v", b)
		}
	}

	// Basic attack: speed 560, does NOT trigger inspire
	basic := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Speed != 560 || !basic.Fires[0].Basic || len(basic.Buffs) != 0 {
		t.Fatalf("unexpected basic attack result: %+v", basic)
	}

	// Inspire buff 323122 reduces basic attack damage taken by 25% in BattleState
	bs := NewBattleState(180000)
	bs.AddMember(1009, 3025, 1, 10000031, 500, 500)
	bs.AddMember(2002, 3000, 2, 10000019, 800, 500)
	now := time.Now().UnixMilli()
	bs.ApplyBuff(BuffEvent{TargetID: 1009, TemplateID: capBuffInspire2, InstID: capBuffInspire2, DurationMS: 2000}, 1009, now)
	redBasic, _ := DamageModifiersLocked(bs.GetMemberState(1009), true, now)
	redSkill, _ := DamageModifiersLocked(bs.GetMemberState(1009), false, now)
	if len(redBasic) != 1 || redBasic[0] != 0.25 || len(redSkill) != 0 {
		t.Fatalf("expected 323122 25%% reduction on basic only, got basic=%v skill=%v", redBasic, redSkill)
	}
}

func TestCaptainEThroughWallsHomingReturnAndChargeRefund(t *testing.T) {
	ctx := newCaptainTestCtx()
	beh := NewTankBehavior(10000031).(*CaptainBehavior)
	beh.OnSpawn(ctx)

	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || beh.eCount != 1 || len(eRes.Fires) != 1 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	out := eRes.Fires[0]
	if out.Speed != 600 || !out.Piercing || !out.ThroughWalls || !out.BlockEndsBullet || out.HitRadius != 72 || out.DamageMult != 0.76 {
		t.Fatalf("unexpected E outbound projectile flags: %+v", out)
	}
	if len(eRes.Cooldowns) != 1 || !eRes.Cooldowns[0].HasCount || eRes.Cooldowns[0].Count != 1 || eRes.Cooldowns[0].CooldownMS != 4000 {
		t.Fatalf("expected E 4000ms GCD + HasCount=true Count=1, got %+v", eRes.Cooldowns)
	}
	// Inspire granted to 3 living allies within 480px (1009, 1010, 1011) * 2 buffs = 6
	if len(eRes.Buffs) != 6 {
		t.Fatalf("expected 6 inspire buffs across 3 allies, got %d", len(eRes.Buffs))
	}
	if out.OnEnd == nil {
		t.Fatal("expected E outbound OnEnd callback")
	}
	ret := out.OnEnd(980, 500)
	if len(ret.Fires) != 1 || ret.Fires[0].Template != capSkillEReturn || !ret.Fires[0].ReturnToCaster || !ret.Fires[0].ThroughWalls || ret.Fires[0].Speed != 800 || ret.Fires[0].DamageMult != 1.59 {
		t.Fatalf("unexpected E return fire: %+v", ret.Fires)
	}

	beh.mu.Lock()
	beforeCharge := beh.eNextChargeMS
	beh.mu.Unlock()
	hRet := beh.OnBulletHit(ctx, capSkillEReturn, 2002)
	if len(hRet.Buffs) != 1 || hRet.Buffs[0].TemplateID != capBuffEStunRet || beh.eNextChargeMS != beforeCharge-1200 {
		t.Fatalf("expected 1000ms stun & 1200ms charge reduction, got %+v", hRet)
	}
	if len(hRet.Cooldowns) != 1 || !hRet.Cooldowns[0].HasCount || hRet.Cooldowns[0].NextChargeMS != uint64(beh.eNextChargeMS) {
		t.Fatalf("expected E cooldown sync event on return hit, got %+v", hRet.Cooldowns)
	}

	// Verify ReturnToCaster in BattleState.Tick steers to moving Captain, pierces enemy, and expires on arrival
	bs := NewBattleState(180000)
	bs.AddMember(1009, 3025, 1, 10000031, 500, 500)
	bs.AddMember(2002, 3000, 2, 0, 750, 500)
	bs.IntroUntil = 0
	t0 := time.Now().UnixMilli()
	bs.StartTime = t0 - 5000
	bs.AddBullet(&BulletFlight{
		ID:             99,
		OwnerID:        1009,
		Camp:           1,
		Template:       capSkillEReturn,
		StartX:         980,
		StartY:         500,
		DestX:          500,
		DestY:          500,
		Speed:          800,
		StartTime:      t0,
		LifeMS:         5000,
		Power:          221,
		School:         "physical",
		DamageMult:     1.59,
		Piercing:       true,
		ThroughWalls:   true,
		ReturnToCaster: true,
		HitRadius:      72,
	})
	positions := map[uint32]*MemberPos{
		1009: {X: 500, Y: 540}, // Captain moved vertically
		2002: {X: 750, Y: 510}, // Enemy along return path
	}
	res1 := bs.TickAt(t0+50, positions)
	if len(res1.BulletSteers) != 1 || res1.BulletSteers[0].DestY != 540 {
		t.Fatalf("expected BulletSteers 1562 toward moving Captain (y=540), got %+v", res1.BulletSteers)
	}
	hitEnemy := false
	for step := int64(100); step <= 1000; step += 50 {
		tk := bs.TickAt(t0+step, positions)
		for _, bh := range tk.BulletHits {
			if bh.TargetID == 2002 {
				hitEnemy = true
			}
		}
		if len(bs.Bullets) == 0 {
			break
		}
	}
	if !hitEnemy {
		t.Fatal("expected ReturnToCaster boomerang to pierce enemy 2002 along path")
	}
	if len(bs.Bullets) != 0 {
		t.Fatalf("expected ReturnToCaster boomerang to expire cleanly on reaching Captain, remaining=%d", len(bs.Bullets))
	}
}

func TestCaptainSpaceWindupCCInterruptAllyShieldDecayAndBreak(t *testing.T) {
	ctx := newCaptainTestCtx()
	ctx.PhysAttack = 300 // 7.2 * 300 = 2160 shield
	beh := NewTankBehavior(10000031).(*CaptainBehavior)
	beh.OnSpawn(ctx)

	sp := beh.OnUseSkill(ctx, 2, ctx.ActorID, 500, 500)
	if len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 || len(sp.Moves) != 1 || sp.Moves[0].MoveType != 5 {
		t.Fatalf("unexpected Space windup start: %+v", sp)
	}
	now := time.Now().UnixMilli()
	if !beh.IsMoveLocked(now + 100) {
		t.Fatal("expected Captain move locked during 500ms Space windup")
	}
	if blockedCast := beh.OnUseSkill(ctx, 1, 0, 800, 500); blockedCast.HasEffects() {
		t.Fatalf("expected skills blocked during Space windup, got %+v", blockedCast)
	}

	// Controlled during windup -> SkillStop 1583 + 10000ms break CD
	ctxCC := *ctx
	ctxCC.Controlled = true
	intRes := beh.OnTick(&ctxCC, now+200)
	if len(intRes.SkillStops) != 1 || intRes.SkillStops[0].SkillID != capSkillSpace || len(intRes.Cooldowns) != 1 || intRes.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("expected Space CC interrupt 1583 + 10000ms CD, got %+v", intRes)
	}
	if beh.IsMoveLocked(now + 250) {
		t.Fatal("expected move unlocked after Space CC interrupt")
	}

	// Fresh Space cast completes after 500ms -> shields 1009 & 1010 (<=360px), skips 1011 (450px)
	beh.OnSpawn(ctx)
	sp2 := beh.OnUseSkill(ctx, 2, ctx.ActorID, 500, 500)
	_ = sp2
	beh.mu.Lock()
	tTrigger := beh.readyUntil
	beh.mu.Unlock()
	courage := beh.OnTick(ctx, tTrigger)
	if len(courage.Skills) != 1 || courage.Skills[0].Ready != 0 {
		t.Fatalf("expected Ready=0 skill event on Courage complete, got %+v", courage.Skills)
	}
	if len(courage.Shields) != 2 || courage.Shields[0].Amount != 2160 || courage.Shields[1].Amount != 2160 {
		t.Fatalf("expected 2160 shield on Captain and ally 1010 (300px), got %+v", courage.Shields)
	}
	if len(courage.Buffs) != 6 {
		t.Fatalf("expected 6 buffs (323301,323302,323303 x 2 allies), got %d", len(courage.Buffs))
	}

	// Verify 10 decay ticks total exact -2160 and negative AddShield works in BattleState
	bs := NewBattleState(180000)
	bs.AddMember(1009, 3025, 1, 10000031, 500, 500)
	bs.AddShield(1009, 2160, 0)
	for _, bid := range []uint32{capBuffSpaceSh, capBuffSpaceCC, capBuffSpaceSpd} {
		bs.ApplyBuff(BuffEvent{TargetID: 1009, TemplateID: bid, InstID: bid, DurationMS: 5000}, 1009, tTrigger)
	}
	sumDecay := int32(0)
	for step := 1; step <= 10; step++ {
		dt := beh.OnTick(ctx, tTrigger+int64(step*500))
		for _, sh := range dt.Shields {
			if sh.TargetID == 1009 {
				sumDecay += sh.Amount
				bs.AddShield(1009, sh.Amount, 0)
			}
		}
	}
	if sumDecay != -2160 || bs.GetMemberState(1009).Shield != 0 {
		t.Fatalf("expected exact -2160 total decay leaving 0 shield, got sumDecay=%d rem=%d", sumDecay, bs.GetMemberState(1009).Shield)
	}
}

func TestCaptainRAllyProjectileBlockOnlyAndCCResist(t *testing.T) {
	ctx := newCaptainTestCtx()
	beh := NewTankBehavior(10000031).(*CaptainBehavior)
	beh.OnSpawn(ctx)

	// Invalid R targets: no target, enemy, out-of-range ally (>600px)
	if rBad := beh.OnUseSkill(ctx, 10, 0, 500, 500); rBad.HasEffects() {
		t.Fatalf("expected empty result for R with targetID=0, got %+v", rBad)
	}
	if rEnemy := beh.OnUseSkill(ctx, 10, 2002, 850, 500); rEnemy.HasEffects() {
		t.Fatalf("expected empty result for R on enemy, got %+v", rEnemy)
	}
	if rFar := beh.OnUseSkill(ctx, 10, 1012, 1200, 500); rFar.HasEffects() {
		t.Fatalf("expected empty result for R on ally >600px, got %+v", rFar)
	}

	// Valid R on ally 1011 (450px): NO ImmuneMS, grants 323401+323402 to self (1009) & ally (1011) for 1250ms
	rRes := beh.OnUseSkill(ctx, 10, 1011, 950, 500)
	if !rRes.BypassMPCost || rRes.ImmuneMS != 0 {
		t.Fatalf("expected R to NOT grant blanket ImmuneMS, got %+v", rRes)
	}
	// 3 inspire allies * 2 (6) + 2 targets * 2 R buffs (4) = 10 buffs
	if len(rRes.Buffs) != 10 {
		t.Fatalf("expected 10 buffs (6 inspire + 4 R buffs on self+ally), got %d", len(rRes.Buffs))
	}

	// Engine checks: 323401 blocks projectiles, does NOT make target immune to AOE/melee, 323402 halves CC duration
	bs := NewBattleState(180000)
	bs.AddMember(1009, 3025, 1, 10000031, 500, 500)
	bs.AddMember(2002, 3000, 2, 10000019, 800, 500)
	now := time.Now().UnixMilli()
	bs.ApplyBuff(BuffEvent{TargetID: 1009, TemplateID: capBuffRBlock, InstID: capBuffRBlock, DurationMS: 1250}, 1009, now)
	bs.ApplyBuff(BuffEvent{TargetID: 1009, TemplateID: capBuffRCCResist, InstID: capBuffRCCResist, DurationMS: 1250}, 1009, now)

	blocked, _ := CheckProjectileBlockedLocked(bs.GetMemberState(1009), false, now)
	if !blocked {
		t.Fatal("expected 323401 to block projectiles")
	}
	if IsSchoolImmuneLocked(bs.GetMemberState(1009), "physical", now) {
		t.Fatal("expected 323401 to NOT grant melee/AOE school immunity")
	}
	applied, dur, _ := bs.ApplyBuff(BuffEvent{TargetID: 1009, TemplateID: capBuffEStunRet, InstID: capBuffEStunRet, DurationMS: 1000}, 2002, now)
	if !applied || dur != 500 {
		t.Fatalf("expected 323402 to halve 1000ms stun duration to 500ms, got applied=%v dur=%d", applied, dur)
	}
}
