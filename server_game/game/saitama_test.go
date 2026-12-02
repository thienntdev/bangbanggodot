package game

import (
	"math"
	"testing"
	"time"
)

func newSaitamaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1002,
		TankID:  10000102,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000102),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSaitamaRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000102)
	if _, ok := beh.(*SaitamaBehavior); !ok {
		t.Fatalf("expected *SaitamaBehavior for 10000102, got %T", beh)
	}
	cfg := GetTankConfig(10000102)
	if cfg == nil {
		t.Fatal("missing tank config for 10000102")
	}
	if cfg.Combat.Attack != 205 || cfg.Combat.Pierce != 36 {
		t.Fatalf("unexpected Saitama stats: %+v", cfg.Combat)
	}
}

func TestSaitamaStacksAndSeriousMode(t *testing.T) {
	ctx := newSaitamaTestCtx()
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	spawnRes := beh.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 3 || spawnRes.Buffs[0].TemplateID != saiBuffPassive1 {
		t.Fatalf("expected 3 passive marker buffs on spawn, got %+v", spawnRes.Buffs)
	}

	// Taking 200 dmg with live MaxHP=5000 (5% = 250) should NOT grant a stack yet
	ctxLive := *ctx
	ctxLive.MaxHP = 5000
	beh.OnTakeDamage(&ctxLive, 2002, 200, false)
	if beh.stacks != 0 {
		t.Fatalf("expected 0 stacks at 200/5000 dmg, got %d", beh.stacks)
	}
	beh.OnSpawn(ctx)

	// Taking 50% MaxHP damage (~1615 of 3229) grants 10 stacks -> enters serious mode
	dmgRes := beh.OnTakeDamage(ctx, 2002, 1620, false)
	if !beh.serious || beh.stacks != 10 {
		t.Fatalf("expected serious=true and stacks=10, got serious=%v stacks=%d", beh.serious, beh.stacks)
	}
	if len(dmgRes.Buffs) == 0 {
		t.Fatal("expected stack + serious buffs on reaching 10 stacks")
	}

	// During serious mode, basic hit grants +5 +10 = +15 MP
	hit := beh.OnBulletHit(ctx, saiBasicNormal, 2002)
	if hit.MPGain != 15 {
		t.Fatalf("expected +15 MP on basic hit in serious mode, got %d", hit.MPGain)
	}

	// Simulate 6 heal ticks (500ms each) -> serious mode ends
	beh.mu.Lock()
	base := beh.seriousHealMS
	beh.lastMPRegenMS = base
	beh.mu.Unlock()
	for i := 0; i < 6; i++ {
		tick := beh.OnTick(ctx, base+int64(i)*500)
		if tick.HealSelfMissingPct != 0.05 {
			t.Fatalf("expected 5%% missing HP heal on serious tick %d, got %f", i, tick.HealSelfMissingPct)
		}
	}
	if beh.serious || beh.stacks != 0 {
		t.Fatalf("expected serious mode to end after 6 ticks, got serious=%v stacks=%d", beh.serious, beh.stacks)
	}
}

func TestSaitamaEDashAndImpact(t *testing.T) {
	ctx := newSaitamaTestCtx()
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	// E with aim == start should be ignored
	eIgnored := beh.OnUseSkill(ctx, 1, saiSkillE, ctx.PosX, ctx.PosY)
	if eIgnored.HasEffects() {
		t.Fatalf("expected E with aim == start to be ignored, got %+v", eIgnored)
	}

	res := beh.OnUseSkill(ctx, 1, saiSkillE, 900, 500)
	// Other skills blocked while E windup is active
	if blk := beh.OnUseSkill(ctx, 0, saiBasicNormal, 900, 500); blk.HasEffects() {
		t.Fatalf("expected basic attack blocked during E windup, got %+v", blk)
	}
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected 6000ms CD on E, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 || res.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected 100ms windup delay on E, got %+v", res.Delayed)
	}

	dash := res.Delayed[0].Run()
	if len(dash.Moves) != 1 || dash.Moves[0].DestX != 980 || dash.Moves[0].Speed != 960 {
		t.Fatalf("expected 480px dash to (980,500) at speed 960, got %+v", dash.Moves)
	}
	if len(dash.Delayed) != 1 {
		t.Fatalf("expected impact delayed action, got %d", len(dash.Delayed))
	}

	impact := dash.Delayed[0].Run()
	if len(impact.AreaHits) != 1 || impact.AreaHits[0].Radius != 144 || impact.AreaHits[0].DamageMult != 2.25 || impact.AreaHits[0].School != "physical" {
		t.Fatalf("unexpected E impact AOE: %+v", impact.AreaHits)
	}
	// Missing E should NOT grant stack; hitting 1 target DOES grant 1 stack
	if miss := impact.AreaHits[0].OnAreaHit(0); len(miss.Buffs) != 0 {
		t.Fatalf("expected no stack on E miss, got %+v", miss.Buffs)
	}
	if hit1 := impact.AreaHits[0].OnAreaHit(1); len(hit1.Buffs) == 0 || beh.stacks != 1 {
		t.Fatalf("expected 1 stack on E hit, got stacks=%d", beh.stacks)
	}

	// E stops at first enemy actor along dash path
	beh.OnSpawn(ctx)
	ctxEnemy := *ctx
	ctxEnemy.Actors = []ActorPosSnapshot{{ID: 2002, Camp: 2, X: 700, Y: 500, Alive: true}}
	resStop := beh.OnUseSkill(&ctxEnemy, 1, saiSkillE, 980, 500)
	dashStop := resStop.Delayed[0].Run()
	if len(dashStop.Moves) != 1 || dashStop.Moves[0].DestX >= 800 {
		t.Fatalf("expected E dash to stop at enemy ~700, got DestX=%d", dashStop.Moves[0].DestX)
	}
}

func TestSaitamaSpaceChargeWallAndR(t *testing.T) {
	ctx := newSaitamaTestCtx()
	ctx.Walls = []WallRect{{Left: 700, Top: 400, Right: 800, Bottom: 600}}
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	// Start Space charge
	start := beh.OnUseSkill(ctx, 2, saiSkillSpace, 800, 500)
	if start.DamageReducePct != 0.5 || len(start.SlotSwaps) != 1 || start.SlotSwaps[0].SkillID != saiSkillSpaceRel || len(start.Moves) != 1 || start.Moves[0].MoveType != 5 {
		t.Fatalf("unexpected Space charge start: %+v", start)
	}
	if blk := beh.OnUseSkill(ctx, 10, saiSkillR, 800, 500); blk.HasEffects() {
		t.Fatalf("expected R blocked while charging Space, got %+v", blk)
	}

	// Release at 1500ms -> fraction=0.5, radius=420, dmgMult=1.58*1.5, ClearDamageReduce & WallSlamMissingPct=0.5
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 1500
	beh.mu.Unlock()
	rel := beh.OnUseSkill(ctx, 2, saiSkillSpaceRel, 800, 500)
	if !rel.BypassCooldown || !rel.BypassMPCost || !rel.ClearDamageReduce {
		t.Fatalf("expected BypassCooldown, BypassMPCost & ClearDamageReduce on Space release")
	}
	if len(rel.AreaHits) != 1 || math.Abs(rel.AreaHits[0].Radius-420) > 5 || math.Abs(rel.AreaHits[0].DamageMult-1.58*1.5) > 0.05 {
		t.Fatalf("unexpected Space release AOE: %+v", rel.AreaHits)
	}
	if rel.AreaHits[0].WallSlamMissingPct != 0.5 || rel.AreaHits[0].WallSlamBuff != saiBuffWallStun || rel.AreaHits[0].PushDist != 360 || !rel.AreaHits[0].SkipStructures {
		t.Fatalf("expected WallSlamMissingPct=0.5, WallSlamBuff=%d, PushDist=360, SkipStructures=true, got %+v", saiBuffWallStun, rel.AreaHits[0])
	}

	// Skill R: 300ms windup -> 60deg cone 360px 1.75x physical, pulls toward cursor center (800,500) up to 120px, hitting 2 targets adds 2 stacks
	rRes := beh.OnUseSkill(ctx, 10, saiSkillR, 800, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 8000 || len(rRes.Delayed) != 1 || rRes.Delayed[0].DelayMS != 300 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rHit := rRes.Delayed[0].Run()
	if len(rHit.AreaHits) != 1 || rHit.AreaHits[0].Radius != 360 || rHit.AreaHits[0].DamageMult != 1.75 || !rHit.AreaHits[0].PushTargets || rHit.AreaHits[0].PushDestX != 800 || rHit.AreaHits[0].PushMaxDist != 120 || rHit.AreaHits[0].OnAreaHit == nil {
		t.Fatalf("unexpected R cone hit: %+v", rHit.AreaHits)
	}
	rHit.AreaHits[0].OnAreaHit(2)
	if beh.stacks != 2 {
		t.Fatalf("expected 2 stacks when R hits 2 targets, got %d", beh.stacks)
	}
}

func TestSaitamaSeriousArmorIgnore50Pct(t *testing.T) {
	now := time.Now().UnixMilli()
	bs := NewBattleState(60000)
	bs.AddMember(1002, 3229, 1, 10000102, 500, 500)
	bs.AddMember(2002, 4000, 2, 10000001, 600, 500)
	positions := map[uint32]*MemberPos{
		1002: {X: 500, Y: 500},
		2002: {X: 600, Y: 500},
	}
	hit := AreaHitEvent{
		Shape: "circle", Template: saiSkillEImpact, StartX: 600, StartY: 500, DestX: 600, DestY: 500,
		Radius: 150, School: "physical", DamageMult: 1.0,
	}
	resNormal, _ := bs.ApplyAreaHit(1002, 1, hit, positions, now)
	dmgNormal := resNormal.TakeDamages[0].Damage

	// Reset target HP & apply 377121 (50% physical armor ignore)
	bs.States[2002].HP = 4000
	bs.ApplyBuff(BuffEvent{TargetID: 1002, TemplateID: saiBuffSerious1, InstID: saiBuffSerious1, Stacks: 1, DurationMS: 3000}, 1002, now)
	resSerious, _ := bs.ApplyAreaHit(1002, 1, hit, positions, now)
	dmgSerious := resSerious.TakeDamages[0].Damage
	if dmgSerious <= dmgNormal {
		t.Fatalf("expected higher damage with 50%% armor ignore (377121): normal=%d serious=%d", dmgNormal, dmgSerious)
	}
}

func TestSaitamaShieldBlockRealtimeDashAndDelayedWallSlam(t *testing.T) {
	ctx := newSaitamaTestCtx()
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	// 1. ShieldBlocked basic hit grants 0 MP and 0 stacks
	shieldCtx := *ctx
	shieldCtx.ShieldBlocked = true
	if sh := beh.OnBulletHit(&shieldCtx, saiBasicNormal, 2002); sh.MPGain != 0 || len(sh.Buffs) != 0 || beh.stacks != 0 {
		t.Fatalf("expected no MP/stack when shield absorbed 100%% damage, got %+v stacks=%d", sh, beh.stacks)
	}

	// 2. Real-time DashImpact in BattleState.Tick stops dash at live enemy position
	now := time.Now().UnixMilli()
	bs := NewBattleState(60000)
	bs.AddMember(1002, 3229, 1, 10000102, 500, 500)
	bs.AddMember(2002, 4000, 2, 10000001, 700, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 1002, TemplateID: saiBuffEDash, InstID: saiBuffEDash, Stacks: 1, DurationMS: 500}, 1002, now)
	eRes := beh.OnUseSkill(ctx, 1, saiSkillE, 980, 500)
	dashRes := eRes.Delayed[0].Run()
	if len(dashRes.DashImpacts) != 1 {
		t.Fatalf("expected DashImpactEvent on Saitama E, got %+v", dashRes)
	}
	di := dashRes.DashImpacts[0]
	bs.AddDashImpact(DashImpact{
		OwnerID:     1002,
		Camp:        di.Camp,
		StartX:      float64(di.StartX),
		StartY:      float64(di.StartY),
		DestX:       float64(di.DestX),
		DestY:       float64(di.DestY),
		StartAt:     now - 250,
		LastAt:      now - 250,
		EndAt:       now + 250,
		Radius:      di.Radius,
		RequireBuff: di.RequireBuff,
		OnImpact:    di.OnImpact,
	})
	tickDash := bs.Tick(map[uint32]*MemberPos{1002: {X: 980, Y: 500}, 2002: {X: 700, Y: 500}})
	if len(tickDash.DashImpactHits) != 1 || len(tickDash.Moves) != 1 || tickDash.Moves[0].MoveType != 5 {
		t.Fatalf("expected real-time DashImpactHit and stop MoveEvent, got hits=%+v moves=%+v", tickDash.DashImpactHits, tickDash.Moves)
	}

	// 3. Delayed WallSlam: immediate punch does NOT include wall-slam, PendingWallSlam triggers later
	bsWall := NewBattleState(60000)
	bsWall.Walls = []WallRect{{Left: 700, Top: 400, Right: 800, Bottom: 600}}
	bsWall.MoveWalls = bsWall.Walls
	bsWall.AddMember(1002, 3229, 1, 10000102, 500, 500)
	bsWall.AddMember(2002, 4000, 2, 10000001, 600, 500)
	spaceHit := AreaHitEvent{
		Shape: "cone", Template: saiSkillSpace, StartX: 500, StartY: 500, DestX: 800, DestY: 500,
		Radius: 300, AngleDeg: 60, School: "physical", DamageMult: 1.58,
		PushTargets: true, PushDist: 360, PushSpeed: 960, PushMoveType: 1,
		WallSlamMissingPct: 0.5, WallSlamBuff: saiBuffWallStun, WallSlamDelayed: true,
	}
	bsWall.ApplyAreaHit(1002, 1, spaceHit, map[uint32]*MemberPos{1002: {X: 500, Y: 500}, 2002: {X: 600, Y: 500}}, now)
	if len(bsWall.PendingWallSlams) != 1 {
		t.Fatalf("expected 1 PendingWallSlam scheduled, got %d", len(bsWall.PendingWallSlams))
	}
	hpAfterPunch := bsWall.States[2002].HP
	bsWall.PendingWallSlams[0].TriggerAt = now - 1
	tickSlam := bsWall.Tick(map[uint32]*MemberPos{1002: {X: 500, Y: 500}, 2002: {X: 664, Y: 500}})
	if bsWall.States[2002].HP >= hpAfterPunch {
		t.Fatalf("expected delayed wall-slam damage to reduce HP from %d, got %d", hpAfterPunch, bsWall.States[2002].HP)
	}
	if len(tickSlam.Buffs) == 0 || tickSlam.Buffs[0].TemplateID != saiBuffWallStun {
		t.Fatalf("expected wall-slam stun buff %d on delayed impact, got %+v", saiBuffWallStun, tickSlam.Buffs)
	}
}
