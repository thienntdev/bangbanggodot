package game

import (
	"testing"
	"time"
)

func TestDeadpoolRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(dpTankID)
	dp, ok := beh.(*DeadpoolBehavior)
	if !ok {
		t.Fatalf("expected *DeadpoolBehavior for %d, got %T", dpTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  dpTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(dpTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	dp.OnSpawn(ctx)

	// 1. Basic attack (344100)
	basic := dp.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != dpBasicAttack || basic.Fires[0].School != "physical" || !basic.Fires[0].Basic {
		t.Fatalf("unexpected basic attack result: %+v", basic)
	}

	// 2. E1 (344201) fixed 600px through-walls + OnlyEnemyAndMonsters projectile -> E2 (344202)
	e1 := dp.OnUseSkill(ctx, 1, 0, 700, 500) // short aim still shoots fixed 600px
	if len(e1.Fires) != 1 || e1.Fires[0].Template != dpSkillE1 || !e1.Fires[0].ThroughWalls || !e1.Fires[0].OnlyEnemyAndMonsters || e1.Fires[0].DamageMult != 1.85 || e1.Fires[0].DestX != 1100 {
		t.Fatalf("unexpected E1 result: %+v", e1)
	}
	// Non-monster NPC hit must NOT mark or swap to E2
	npcCtx := *ctx
	npcCtx.NonTankTarget = true
	npcCtx.NonTankMonster = false
	if npcHit := dp.OnBulletHit(&npcCtx, dpSkillE1, 9001); npcHit.HasEffects() {
		t.Fatalf("expected E1 OnBulletHit to ignore non-monster NPC, got %+v", npcHit)
	}

	hit := dp.OnBulletHit(ctx, dpSkillE1, 202)
	if len(hit.SlotSwaps) != 1 || hit.SlotSwaps[0].SkillID != dpSkillE2 || !hit.SlotSwaps[0].KeepServerCooldown || len(hit.Buffs) != 2 {
		t.Fatalf("unexpected E1 hit result: %+v", hit)
	}
	e2 := dp.OnUseSkill(ctx, 1, 202, 700, 500)
	if !e2.BypassCooldown || !e2.BypassMPCost || len(e2.Delayed) != 1 || e2.Delayed[0].DelayMS != 50 {
		t.Fatalf("unexpected E2 windup result: %+v", e2)
	}
	e2Exec := e2.Delayed[0].RunEx(&DelayedContext{
		PosX: 500, PosY: 500,
		DashWalls: ctx.Walls, Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{{ID: 202, Camp: 2, X: 740, Y: 500, Alive: true}},
		IsTargetAlive: func(id uint32) bool { return id == 202 },
		HasBuffFrom: func(tid, bid, cid uint32) bool {
			return tid == 202 && bid == dpBuffEMark && cid == 101
		},
	})
	if len(e2Exec.Moves) != 1 || e2Exec.Moves[0].DestX != 740 || e2Exec.Moves[0].DestY != 500 {
		t.Fatalf("expected E2 blink to live target (740,500), got %+v", e2Exec.Moves)
	}
	if len(e2Exec.AreaHits) != 1 || e2Exec.AreaHits[0].TargetID != 202 || e2Exec.AreaHits[0].TargetMissingPct != 0.25 || e2Exec.AreaHits[0].School != "true" {
		t.Fatalf("unexpected E2 delayed exec: %+v", e2Exec.AreaHits)
	}
	hasMarkRemove := false
	for _, b := range e2Exec.Buffs {
		if b.Remove && b.TargetID == 202 && b.InstID == dpBuffEMark {
			hasMarkRemove = true
		}
	}
	if !hasMarkRemove {
		t.Fatalf("expected E2 to explicitly remove dpBuffEMark (344211), got %+v", e2Exec.Buffs)
	}
	if len(e2Exec.SlotSwaps) != 1 || e2Exec.SlotSwaps[0].SkillID != dpSkillE1 || !e2Exec.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected E slot swap back to 344201 with PreserveCooldown, got %+v", e2Exec.SlotSwaps)
	}

	// E2 monster mark + CC cancel restores E1 preserving cooldown
	monCtx := *ctx
	monCtx.NonTankTarget = true
	monCtx.NonTankMonster = true
	monCtx.NPCs = []ActorPosSnapshot{{ID: 9005, Camp: 2, X: 750, Y: 500, Alive: true}}
	if monHit := dp.OnBulletHit(&monCtx, dpSkillE1, 9005); len(monHit.SlotSwaps) != 1 || monHit.SlotSwaps[0].SkillID != dpSkillE2 {
		t.Fatalf("expected E1 OnBulletHit to mark combat monster 9005, got %+v", monHit)
	}
	e2Mon := dp.OnUseSkill(&monCtx, 1, 0, 500, 500)
	if len(e2Mon.Delayed) != 1 {
		t.Fatalf("expected E2 windup against monster 9005, got %+v", e2Mon)
	}
	e2CC := e2Mon.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Stunned: true})
	if len(e2CC.AreaHits) != 0 || len(e2CC.SkillStops) != 1 || e2CC.SkillStops[0].SkillID != dpSkillE2 || len(e2CC.SlotSwaps) != 1 || !e2CC.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected CC during E2 windup to SkillStop 344202 & swap back preserving CD, got %+v", e2CC)
	}

	// 3. Space (344301) knockback + wall slam
	ctxWall := *ctx
	ctxWall.Walls = []WallRect{{Left: 700, Top: 400, Right: 800, Bottom: 600}}
	sp := dp.OnUseSkill(&ctxWall, 2, 202, 620, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].DamageMult != 3.58 || !sp.AreaHits[0].PushTargets || sp.AreaHits[0].PushSpeed != 720 {
		t.Fatalf("unexpected Space result: %+v", sp)
	}
	if len(sp.Delayed) != 2 {
		t.Fatalf("expected 2 delayed Space checks (collide + wall slam), got %d", len(sp.Delayed))
	}
	wallHit := sp.Delayed[1].Run()
	if len(wallHit.AreaHits) != 1 || wallHit.AreaHits[0].DamageMult != 2.5 || wallHit.AreaHits[0].TargetID != 202 {
		t.Fatalf("unexpected Space wall slam: %+v", wallHit)
	}

	// 4. R (344101) + death rescue + vanish MoveLockable + live pos rebirth return
	rRes := dp.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].SlotNo != 10 || rRes.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected 8000ms CD on slot 10 for R, got %+v", rRes.Cooldowns)
	}
	if len(rRes.Buffs) != 1 || rRes.Buffs[0].TemplateID != dpBuffRescueWindow {
		t.Fatalf("unexpected R result: %+v", rRes)
	}
	ctxRescue := *ctx
	ctxRescue.Rescued = true
	rescue := dp.OnTakeDamage(&ctxRescue, 202, 5000, true)
	if rescue.ImmuneMS != 1000 || !rescue.CleanseCC || len(rescue.Delayed) != 1 || rescue.Delayed[0].DelayMS != 1000 {
		t.Fatalf("unexpected death rescue trigger: %+v", rescue)
	}
	if !dp.IsMoveLocked(time.Now().UnixMilli() + 200) {
		t.Fatalf("expected IsMoveLocked=true during 1000ms R vanish")
	}
	ret := rescue.Delayed[0].RunEx(&DelayedContext{PosX: 540, PosY: 510})
	if !ret.CleanseCC || ret.HealSelfMaxPct != 0.50 || len(ret.Objects) != 1 || ret.Objects[0].Template != dpObjRebirth || ret.Objects[0].PosX != 540 || ret.Objects[0].PosY != 510 {
		t.Fatalf("unexpected rebirth return result: %+v", ret)
	}
	hasPreImm, hasPreHide := false, false
	for _, b := range ret.Buffs {
		if b.Remove && b.PreAreaHit && b.TemplateID == dpBuffRebirthImm {
			hasPreImm = true
		}
		if b.Remove && b.PreAreaHit && b.TemplateID == dpBuffRebirthHide {
			hasPreHide = true
		}
	}
	if !hasPreImm || !hasPreHide {
		t.Fatalf("expected rebirth PreAreaHit removal of 344103/344104 before 50%% heal, got %+v", ret.Buffs)
	}

	// 5. Skin 10618 translation
	if got := TranslateSkinSkill(10618, dpSkillE1); got != 450201 {
		t.Fatalf("expected skin 10618 E1 -> 450201, got %d", got)
	}
}

func TestDeadpoolCheckDeathRescueLockedAndGuards(t *testing.T) {
	now := int64(10000)
	st := &MemberState{
		HP:    0,
		MaxHP: 3250,
		Alive: true,
		ActiveBuffs: map[uint32]ActiveBuff{
			1: {TemplateID: dpBuffRescueWindow, InstID: 1, EffectType: BuffEffectRescue},
		},
	}
	var tickRes TickResult
	if !checkDeathRescueLocked(st, 101, now, &tickRes) {
		t.Fatal("expected checkDeathRescueLocked to rescue actor with BuffEffectRescue")
	}
	if st.HP != 1 || !st.Alive || st.DamageImmuneUntil < now+1000 {
		t.Fatalf("expected HP=1, Alive=true, DamageImmuneUntil>=now+1000; got HP=%d Alive=%v imm=%d", st.HP, st.Alive, st.DamageImmuneUntil)
	}
	if len(tickRes.Buffs) != 1 || !tickRes.Buffs[0].Remove || len(tickRes.HpChanges) != 1 || tickRes.HpChanges[0].HP != 1 {
		t.Fatalf("unexpected TickResult after rescue: %+v", tickRes)
	}

	// Multi-hit AOE with ExtraTrueMaxHPPct + lethal primary dmg must NOT kill Deadpool at HP=1 in same hit
	bs := NewBattleState(180000)
	bs.AddMember(101, 3000, 1, dpTankID, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 550, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dpBuffRescueWindow, InstID: dpBuffRescueWindow, Stacks: 1, DurationMS: 2000}, 101, now)
	bs.States[101].HP = 100
	positions := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 550, Y: 500}}
	aoeRes, _ := bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape:             "circle",
		StartX:            550,
		StartY:            500,
		DestX:             500,
		DestY:             500,
		Radius:            200,
		School:            "true",
		RawOverride:       500,
		ExtraTrueMaxHPPct: 0.50,
	}, positions, now+50)
	if !bs.States[101].Alive || bs.States[101].HP != 1 || len(aoeRes.Deaths) != 0 {
		t.Fatalf("expected R to prevent lethal primary + ExtraTrue in same AOE, HP=%d Alive=%v Deaths=%v", bs.States[101].HP, bs.States[101].Alive, aoeRes.Deaths)
	}
	if len(aoeRes.TakeDamages) != 1 || !aoeRes.TakeDamages[0].Rescued {
		t.Fatalf("expected single Rescued TakeDamageEvent, got %+v", aoeRes.TakeDamages)
	}

	// Environment true damage (creeps / DeathZone) also rescues AND emits TakeDamageEvent{Rescued: true}
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dpBuffRescueWindow, InstID: dpBuffRescueWindow, Stacks: 1, DurationMS: 2000}, 101, now+2000)
	bs.States[101].DamageImmuneUntil = 0
	bs.States[101].HP = 50
	var envRes TickResult
	bs.mu.Lock()
	bs.applyEnvironmentTrueDamageLocked(101, 500, 500, 500, now+2100, &envRes)
	bs.mu.Unlock()
	if !bs.States[101].Alive || bs.States[101].HP != 1 || len(envRes.TakeDamages) != 1 || !envRes.TakeDamages[0].Rescued {
		t.Fatalf("expected applyEnvironmentTrueDamageLocked to rescue & emit Rescued TakeDamageEvent, got HP=%d Alive=%v TDs=%+v", bs.States[101].HP, bs.States[101].Alive, envRes.TakeDamages)
	}

	// Respawn reduction from 344111 (2 stacks = -20% respawn delay)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dpBuffStackRespawn, InstID: dpBuffStackRespawn, Stacks: 2, DurationMS: 0}, 101, now+3000)
	var deathRes TickResult
	bs.mu.Lock()
	bs.handlePlayerKillDeathLocked(101, 201, 3001, 500, 500, now+3100, false, &deathRes)
	bs.mu.Unlock()
	if gotDelay := bs.States[101].RespawnAt - (now + 3100); gotDelay != 4000 {
		t.Fatalf("expected 2 stacks of 344111 (-20%%) to reduce 5000ms respawn to 4000ms, got %dms", gotDelay)
	}
	if len(deathRes.Deaths) != 1 || deathRes.Deaths[0].RespawnDelayMS != 4000 {
		t.Fatalf("expected DeathEvent.RespawnDelayMS=4000, got %+v", deathRes.Deaths)
	}

	// Repair box (battle_repair.go) and heal drop 412 (battle_drops.go) must NOT heal during 344104 vanish
	bsDrop := NewBattleState(180000)
	bsDrop.AddMember(101, 3000, 1, dpTankID, 500, 500)
	bsDrop.States[101].HP = 1000
	bsDrop.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dpBuffRebirthHide, InstID: dpBuffRebirthHide, Stacks: 1, DurationMS: 1000}, 101, now)
	bsDrop.NPCs = map[uint32]*MapNPC{
		8801: {ID: 8801, Type: 6, Camp: 1, X: 500, Y: 500, HP: 500, MaxHP: 500, Width: 72, Height: 72, Alive: true, RepairTarget: 101, RepairNextAt: now, RepairTicksLeft: 3},
	}
	bsDrop.Drops = map[uint32]*MapDrop{
		1: {ID: 1, Template: 412, X: 500, Y: 500},
	}
	var dropRes TickResult
	bsDrop.mu.Lock()
	bsDrop.tickRepairBoxes(map[uint32]*MemberPos{101: {X: 500, Y: 500}}, now+50, &dropRes)
	bsDrop.tickDrops(map[uint32]*MemberPos{101: {X: 500, Y: 500}}, now+50, &dropRes)
	bsDrop.mu.Unlock()
	if bsDrop.States[101].HP != 1000 {
		t.Fatalf("expected repair box & drop 412 blocked during 344104 vanish, got HP=%d", bsDrop.States[101].HP)
	}

	// Cleanse removes enemy-cast 344211 (mark) and 344207 (weaken) despite Aspect=1
	bsDrop.ApplyBuff(BuffEvent{Remove: true, TargetID: 101, InstID: dpBuffRebirthHide}, 101, now+100)
	bsDrop.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dpBuffEMark, InstID: dpBuffEMark, Stacks: 1, DurationMS: 6000}, 201, now+100)
	bsDrop.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: dpBuffEWeaken, InstID: dpBuffEWeaken, Stacks: 1, DurationMS: 2000}, 201, now+100)
	bsDrop.Cleanse(101, now+120)
	if bsDrop.HasBuffFromCaster(101, dpBuffEMark, 201, now+120) || bsDrop.HasBuffFromCaster(101, dpBuffEWeaken, 201, now+120) {
		t.Fatalf("expected Cleanse to remove enemy 344211 & 344207, got buffs=%+v", bsDrop.States[101].ActiveBuffs)
	}
}

func TestDeadpoolE1_OnlyEnemyAndMonsters_BattleState(t *testing.T) {
	now := int64(5000)
	bs := NewBattleState(180000)
	bs.Walls = []WallRect{{Left: 200, Top: 450, Right: 220, Bottom: 550}}
	bs.MoveWalls = bs.Walls
	bs.NPCs = make(map[uint32]*MapNPC)
	bs.AddMember(101, 3250, 1, dpTankID, 100, 500)
	bs.AddMember(201, 3250, 2, 10000001, 600, 500)
	bs.NPCs[9001] = &MapNPC{ID: 9001, Template: 1001, X: 260, Y: 500, HP: 100, MaxHP: 100, Camp: 0, Width: 72, Height: 72, Type: 1, Alive: true}                                 // crate/obstacle
	bs.NPCs[9002] = &MapNPC{ID: 9002, Template: 1002, X: 330, Y: 500, HP: 500, MaxHP: 500, Camp: 2, Width: 72, Height: 72, Type: 6, Alive: true}                                 // repair box
	bs.NPCs[9003] = &MapNPC{ID: 9003, Template: 1003, X: 400, Y: 500, HP: 2000, MaxHP: 2000, Camp: 2, Width: 72, Height: 72, Type: 4, Alive: true}                               // turret
	bs.NPCs[9004] = &MapNPC{ID: 9004, Template: 1004, X: 460, Y: 500, HP: 5000, MaxHP: 5000, Camp: 2, Width: 72, Height: 72, Type: 3, Alive: true}                               // base
	bs.NPCs[9005] = &MapNPC{ID: 9005, Template: 2001, X: 530, Y: 500, HP: 1500, MaxHP: 1500, Camp: 2, Width: 60, Height: 60, Type: 5, PvpKind: "lane_creep", Alive: true}        // combat monster

	// ClipBulletNPCFiltered must skip crate, repair box, turret, base and clip ONLY to combat monster 9005
	cx, cy, hit := bs.ClipBulletNPCFiltered(100, 500, 700, 500, 1, true)
	if !hit || cx < 490 || cx > 530 || cy != 500 {
		t.Fatalf("expected ClipBulletNPCFiltered(onlyMonsters=true) to skip non-monster props/turrets/base and clip at monster 9005 (~500,500), got (%d,%d) hit=%v", cx, cy, hit)
	}

	// BulletFlight with ThroughWalls+OnlyEnemyAndMonsters must pierce wall, crate, box, turret, base and hit monster 9005
	bs.AddBullet(&BulletFlight{
		ID:                   1,
		OwnerID:              101,
		Camp:                 1,
		Template:             dpSkillE1,
		StartX:               100,
		StartY:               500,
		DestX:                700,
		DestY:                500,
		Speed:                1000,
		StartTime:            now,
		LifeMS:               600,
		Power:                234,
		School:               "physical",
		DamageMult:           1.85,
		ThroughWalls:         true,
		OnlyEnemyAndMonsters: true,
	})
	positions := map[uint32]*MemberPos{101: {X: 100, Y: 500}, 201: {X: 600, Y: 500}}
	var monsterHits []BulletHitEvent
	for dt := int64(50); dt <= 600; dt += 50 {
		res := bs.TickAt(now+dt, positions)
		monsterHits = append(monsterHits, res.BulletHits...)
	}
	if bs.NPCs[9001].HP != 100 || bs.NPCs[9002].HP != 500 || bs.NPCs[9003].HP != 2000 || bs.NPCs[9004].HP != 5000 {
		t.Fatalf("expected crate/box/turret/base HP untouched, got crate=%d box=%d turret=%d base=%d", bs.NPCs[9001].HP, bs.NPCs[9002].HP, bs.NPCs[9003].HP, bs.NPCs[9004].HP)
	}
	if bs.NPCs[9005].HP >= 1500 {
		t.Fatalf("expected monster 9005 to take E1 damage, got HP=%d", bs.NPCs[9005].HP)
	}
	if len(monsterHits) != 1 || monsterHits[0].TargetID != 9005 || !monsterHits[0].NonTankTarget || !monsterHits[0].NonTankMonster {
		t.Fatalf("expected single BulletHitEvent on monster 9005 with NonTankMonster=true, got %+v", monsterHits)
	}

	// If no monster is in the way, E1 pierces everything to hit enemy tank 201
	bs.NPCs[9005].Alive = false
	bs.AddBullet(&BulletFlight{
		ID:                   2,
		OwnerID:              101,
		Camp:                 1,
		Template:             dpSkillE1,
		StartX:               100,
		StartY:               500,
		DestX:                700,
		DestY:                500,
		Speed:                1000,
		StartTime:            now + 700,
		LifeMS:               600,
		Power:                234,
		School:               "physical",
		DamageMult:           1.85,
		ThroughWalls:         true,
		OnlyEnemyAndMonsters: true,
	})
	var tankHits []BulletHitEvent
	for dt := int64(50); dt <= 600; dt += 50 {
		res2 := bs.TickAt(now+700+dt, positions)
		tankHits = append(tankHits, res2.BulletHits...)
	}
	if bs.States[201].HP >= 3250 || len(tankHits) != 1 || tankHits[0].TargetID != 201 || tankHits[0].NonTankTarget {
		t.Fatalf("expected E1 to pierce structures/boxes and hit enemy tank 201, HP=%d hits=%+v", bs.States[201].HP, tankHits)
	}
}

func TestDeadpoolSpace_NoEmptyAir_And_NoFakePushOnCCImmune(t *testing.T) {
	now := int64(8000)
	beh := NewTankBehavior(dpTankID).(*DeadpoolBehavior)

	// 1. Empty-air or untargetable-only Space (targetID==0) returns empty ActionResult (no CD / no AreaHit)
	emptyCtx := &ActorContext{
		ActorID: 101, TankID: dpTankID, Camp: 1, PosX: 500, PosY: 500,
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 201, Camp: 2, X: 560, Y: 500, Alive: true, Untargetable: true},
			{ID: 202, Camp: 2, X: 900, Y: 500, Alive: true}, // out of 168px range
		},
	}
	if spEmpty := beh.OnUseSkill(emptyCtx, 2, 0, 560, 500); spEmpty.HasEffects() || len(spEmpty.Cooldowns) != 0 {
		t.Fatalf("expected empty/untargetable Space cast to return empty ActionResult, got %+v", spEmpty)
	}

	// 2. CC-immune target (Unstoppable 344108): AreaHit deals primary damage but does NOT apply PushBuff (344303),
	// so execCollide & execEnd do NOT deal fake 2.32x collateral or 2.5x wall slam / stun 344307.
	bs := NewBattleState(180000)
	bs.Walls = []WallRect{{Left: 650, Top: 400, Right: 750, Bottom: 600}}
	bs.MoveWalls = bs.Walls
	bs.AddMember(101, 3250, 1, dpTankID, 500, 500)
	bs.AddMember(201, 5000, 2, 10000001, 580, 500)
	bs.AddMember(202, 5000, 2, 10000001, 610, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: dpBuffUnstoppable, InstID: dpBuffUnstoppable, Stacks: 1, DurationMS: 4000}, 201, now)

	sp := beh.OnUseSkill(&ActorContext{
		ActorID: 101, TankID: dpTankID, Camp: 1, PosX: 500, PosY: 500, Walls: bs.MoveWalls,
		Actors: []ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 201, Camp: 2, X: 580, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 610, Y: 500, Alive: true},
		},
	}, 2, 201, 580, 500)
	if len(sp.AreaHits) != 1 || sp.AreaHits[0].PushBuff != dpBuffPushTrack {
		t.Fatalf("expected Space AreaHit with PushBuff=344303, got %+v", sp.AreaHits)
	}
	positions := map[uint32]*MemberPos{101: {X: 500, Y: 500}, 201: {X: 580, Y: 500}, 202: {X: 610, Y: 500}}
	aoeRes, _ := bs.ApplyAreaHit(101, 1, sp.AreaHits[0], positions, now)
	if len(aoeRes.Moves) != 0 || bs.HasBuffFromCaster(201, dpBuffPushTrack, 101, now) {
		t.Fatalf("expected Unstoppable 201 NOT to be pushed or receive PushBuff 344303, moves=%+v buffs=%+v", aoeRes.Moves, bs.States[201].ActiveBuffs)
	}
	dctx := &DelayedContext{
		PosX: 500, PosY: 500,
		IsTargetAlive:    func(id uint32) bool { return bs.IsAlive(id) },
		IsTargetInStasis: func(id uint32) bool { return bs.IsInStasis(id, now+100) },
		HasBuffFrom:      func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, now+100) },
	}
	for _, da := range sp.Delayed {
		if follow := da.RunEx(dctx); len(follow.AreaHits) != 0 {
			t.Fatalf("expected CC-immune unpushed target NOT to trigger Space collide/wall AreaHits, got %+v", follow.AreaHits)
		}
	}
}
