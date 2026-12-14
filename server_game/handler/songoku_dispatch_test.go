package handler

import (
	"math"
	"testing"
	"time"

	"bangbang-server/game"
)

func newSongokuDispatchTestHarness(t *testing.T, walls []game.WallRect) (*game.RoomManager, *game.Room, *game.BattleState, *WSConn, *captureSender) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(101, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("songoku-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000042)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000042)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.Walls = walls
	bs.MoveWalls = walls
	bs.AddMember(101, 3203, 1, 10000042, 500, 500)
	bs.AddMember(202, 5000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000042),
	}))
	cap.drain()
	return roomMgr, room, bs, c, cap
}

func songokuSnapPos(roomMgr *game.RoomManager, nowMS int64, ids ...uint32) map[uint32]*game.MemberPos {
	pos := make(map[uint32]*game.MemberPos, len(ids))
	for _, id := range ids {
		x, y := roomMgr.GetMemberPosAt(1, id, nowMS)
		pos[id] = &game.MemberPos{X: x, Y: y}
	}
	return pos
}

func TestSongokuDispatch_NotifySelfSlot10_ELivePosDualRootSlow_And_RoundReset(t *testing.T) {
	// Verify TankSkills[10000042] puts 316101 in Skills[3] (wire slot 10 R) and leaves passive slot 3 = 0
	skills := game.GetTankSkills(10000042)
	if skills != [4]uint32{316201, 316301, 0, 316101} {
		t.Fatalf("expected Songoku skills {316201, 316301, 0, 316101}, got %v", skills)
	}

	roomMgr, room, bs, c, _ := newSongokuDispatchTestHarness(t, nil)
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000042)

	// Use real clock for GetMemberPosAt mid-dash check on E (500,500 -> ~652,500)
	start := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000042, 1, 202, 700, 500, start) {
		t.Fatal("expected E #1 dispatch to succeed")
	}
	midX, _ := roomMgr.GetMemberPosAt(room.ID, 101, start+40)
	if midX <= 510 || midX >= 650 {
		t.Fatalf("expected live GetMemberPosAt mid-dash between 510 and 650, got X=%d", midX)
	}
	if beh.(game.MoveLockable).IsMoveLocked(start + 40) != true {
		t.Fatal("expected MoveLockable true during E dash")
	}

	// Step through dash (~84ms) -> arrival dual root -> +360ms cone punch (160% EnergyAtk + -50% slow + 72px push)
	hpBefore := bs.States[202].HP
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 652, PosY: 500,
		Config: game.GetTankConfig(10000042),
		Actors: []game.ActorPosSnapshot{{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true}},
		TargetGen: bs.GetMemberGen,
	}, start+100))
	if bs.CanMove(101, start+120) || bs.CanMove(202, start+120) {
		t.Fatalf("expected both Goku (101) and target (202) rooted on arrival, move101=%v move202=%v", bs.CanMove(101, start+120), bs.CanMove(202, start+120))
	}
	// Run punch tick after root duration -> check real HP loss, slow 316319 & knockback via dispatcher
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 652, PosY: 500,
		Config: game.GetTankConfig(10000042),
		Actors: []game.ActorPosSnapshot{{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true}},
		TargetGen: bs.GetMemberGen,
	}, start+500))
	if bs.States[202].HP >= hpBefore {
		t.Fatalf("expected E cone punch to deal HP damage to 202, before=%d after=%d", hpBefore, bs.States[202].HP)
	}
	if !bs.HasBuffFromCaster(202, 316319, 101, start+400) {
		t.Fatal("expected E cone punch to apply -50% slow buff 316319 to 202")
	}
	if bs.HasBuffFromCaster(202, 316319, 101, start+600) {
		t.Fatal("expected E cone punch 500ms slow 316319 to expire cleanly after 500ms")
	}

	// RoundReset resets E charges back to 2 cleanly
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000042, Camp: 1, RoundReset: true})
	resetRes := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000042, Camp: 1})
	if len(resetRes.Cooldowns) == 0 || resetRes.Cooldowns[0].Count != 2 {
		t.Fatalf("expected RoundReset to restore 2 E charges, got %+v", resetRes.Cooldowns)
	}
}

func TestSongokuDispatch_SpaceTransform_KamehamehaKillHeal_And_RSaiyanUntargetable(t *testing.T) {
	roomMgr, room, bs, c, cap := newSongokuDispatchTestHarness(t, nil)
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000042)
	now := time.Now().UnixMilli()

	// Pre-damage Songoku to 2000/3203 so kill heal can be verified cleanly
	bs.States[101].HP = 2000

	// 1. Put R on CD then cast Space 1 -> resets R CD, grants 1s Invincible & +20% MS 316311, swaps slot 2 -> 316302
	if !c.executeActorSkill(room, 101, 10000042, 10, 202, 700, 500, now) {
		t.Fatal("expected R initial cast to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 10, now+10) {
		t.Fatal("expected R on cooldown before Space 1")
	}
	beh.(game.ControlBehavior).OnControl(&game.ActorContext{ActorID: 101, TankID: 10000042, Camp: 1}, 9999, 316328)

	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 600, 500)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000042, 2, 0, 500, 500, now+20) {
		t.Fatal("expected Space 1 (316301) transform to succeed")
	}
	swaps, cds := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 316302 || swaps[0].EndTimeMS != 0 {
		t.Fatalf("expected wire 1579 swap slot 2 -> 316302 (0ms), got %+v", swaps)
	}
	if bs.IsSlotOnCooldown(101, 10, now+25) {
		t.Fatalf("expected Space 1 to immediately clear R cooldown, wireCDs=%+v", cds)
	}
	if !bs.IsCCImmune(101, now+500) || bs.States[101].DamageImmuneUntil < now+1000 {
		t.Fatal("expected 1s DamageImmuneUntil on Space 1")
	}

	// 2. Cast Saiyan R (316101) while transformed -> untargetable 316107 skips enemy AoE/bullets, slows -80% 316329 + silences 316106, bans other skills 316330
	if !c.executeActorSkill(room, 101, 10000042, 10, 202, 600, 500, now+50) {
		t.Fatal("expected Saiyan R cast to succeed")
	}
	if !bs.IsTargetUntargetable(101, now+100) {
		t.Fatal("expected Goku 101 to be Untargetable during 1s Saiyan R flurry")
	}
	if bs.CanCastSlot(202, 1, now+100) {
		t.Fatal("expected victim 202 silenced (316106) during Saiyan R")
	}
	if bs.CanCastSlot(101, 2, now+100) || c.executeActorSkill(room, 101, 10000042, 2, 0, 800, 500, now+100) {
		t.Fatal("expected Goku banned from other skills (316330) during Saiyan R flurry")
	}
	gokuHPBeforeAoE := bs.States[101].HP
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 550, StartY: 500, Radius: 200, RawOverride: 1000, School: "energy",
	}, map[uint32]*game.MemberPos{101: {X: 552, Y: 500}, 202: {X: 600, Y: 500}}, now+100)
	if bs.States[101].HP != gokuHPBeforeAoE {
		t.Fatalf("expected untargetable Goku (316107) to take 0 AoE damage during Saiyan R, before=%d after=%d", gokuHPBeforeAoE, bs.States[101].HP)
	}
	// Finish Saiyan R flurry after 1000ms
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 552, PosY: 500,
		Config: game.GetTankConfig(10000042),
		Actors: []game.ActorPosSnapshot{{ID: 202, Camp: 2, X: 600, Y: 500, Alive: true}},
		TargetGen: bs.GetMemberGen,
	}, now+1100))
	if bs.IsTargetUntargetable(101, now+1150) {
		t.Fatal("expected 316107 untargetable cleared after 1s Saiyan R flurry")
	}

	// 3. Cast Kamehameha (316302 on slot 2) -> aim at enemy 202 with 700 HP -> kills across ticks -> heals Goku 20% of actual Kamehameha damage (~140 HP) + starts full 19000ms CD on revert
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 800, 500)
	bs.States[101].HP = 2000
	bs.States[202].HP = 600
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000042, 2, 0, 1200, 500, now+1200) {
		t.Fatal("expected Kamehameha (slot 2 recast) to execute")
	}
	if !bs.HasBuffFromCaster(101, 316312, 101, now+1250) {
		t.Fatal("expected Kamehameha Unstoppable buff 316312 during channel")
	}
	// Try applying stun during Kamehameha -> must be rejected by Unstoppable
	appliedStun, _, _ := bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 316328, InstID: 316328}, 202, now+1250)
	if appliedStun {
		t.Fatal("expected Kamehameha Bảo Hộ Ngắt Chiêu to block stun")
	}
	// Run remaining Kamehameha ticks through 1500ms
	cap.drain()
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000042),
		Actors: []game.ActorPosSnapshot{{ID: 202, Camp: 2, X: 800, Y: 500, Alive: bs.States[202].Alive}},
		TargetGen: bs.GetMemberGen,
	}, now+2750))
	if bs.States[202].Alive || bs.States[202].HP != 0 {
		t.Fatalf("expected Kamehameha 360%% energy ticks to kill 600-HP enemy 202, alive=%v hp=%d", bs.States[202].Alive, bs.States[202].HP)
	}
	// Victim had 600 HP (lost 600 total over ticks) -> 20% * 600 = 120 HP heal (2000 -> 2120)
	if math.Abs(float64(bs.States[101].HP-2120)) > 2 {
		t.Fatalf("expected Goku heal +120 HP (20%% of 600 actual Kamehameha dmg), got HP=%d", bs.States[101].HP)
	}
	revSwaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(revSwaps) == 0 || revSwaps[0].SlotNo != 2 || revSwaps[0].SkillID != 316301 || revSwaps[0].EndTimeMS <= uint64(now+17000) {
		t.Fatalf("expected Kamehameha end to revert slot 2 -> 316301 with full 19000ms CD, got %+v", revSwaps)
	}
	if !bs.IsSlotOnCooldown(101, 2, now+2800) {
		t.Fatal("expected slot 2 server cooldown 19000ms active after Kamehameha")
	}
}

func TestSongokuDispatch_RNormalShredArmorAndWallSlamVsOpen(t *testing.T) {
	// Wall at X=800 -> target 202 at X=700 thrown +X (aim 950,500) hits wall at ~764 -> +60% EnergyAtk + 750ms stun 316328
	walls := []game.WallRect{{Left: 800, Top: 400, Right: 880, Bottom: 600}}
	roomMgr, room, bs, c, _ := newSongokuDispatchTestHarness(t, walls)
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000042)
	now := time.Now().UnixMilli()

	basePhysArm := bs.GetEffectivePhysArmor(202, now)
	baseEngArm := bs.GetEffectiveEnergyArmor(202, now)
	if !c.executeActorSkill(room, 101, 10000042, 10, 202, 950, 500, now) {
		t.Fatal("expected Normal R cast to succeed")
	}
	// Run OnTick after approach + 250ms channel
	hpPreThrow := bs.States[202].HP
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 652, PosY: 500,
		DashWalls: walls, Walls: walls, Bounds: bs.MapBounds,
		Config: game.GetTankConfig(10000042),
		Actors: []game.ActorPosSnapshot{{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true}},
		TargetGen: bs.GetMemberGen,
	}, now+400))

	hpAfterThrow := bs.States[202].HP
	if hpAfterThrow >= hpPreThrow {
		t.Fatalf("expected R throw 180%% damage, before=%d after=%d", hpPreThrow, hpAfterThrow)
	}
	// Check 316104 reduced BOTH Armor & EnergyDef by 20%
	shredPhys := bs.GetEffectivePhysArmor(202, now+450)
	shredEng := bs.GetEffectiveEnergyArmor(202, now+450)
	if math.Abs(shredPhys-basePhysArm*0.80) > 1.0 || math.Abs(shredEng-baseEngArm*0.80) > 1.0 {
		t.Fatalf("expected 316104 to reduce Armor & EnergyDef by 20%%: phys %.1f->%.1f, eng %.1f->%.1f", basePhysArm, shredPhys, baseEngArm, shredEng)
	}
	// Wait deterministically for wall-slam Delayed (~90ms slide) -> +60% EnergyAtk & 316328 stun 750ms
	// Use lock-safe bs.GetMemberHP + bs.HasBuffFromCaster so -race is completely race-free.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if bs.GetMemberHP(202) < hpAfterThrow && bs.HasBuffFromCaster(202, 316328, 101, time.Now().UnixMilli()) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if hpNow := bs.GetMemberHP(202); hpNow >= hpAfterThrow {
		t.Fatalf("expected wall slam +60%% damage after throw slide, afterThrow=%d now=%d", hpAfterThrow, hpNow)
	}
	if !bs.HasBuffFromCaster(202, 316328, 101, time.Now().UnixMilli()) {
		t.Fatal("expected wall slam stun buff 316328 on target 202")
	}
}

func TestSongokuDispatch_DeathDuringSaiyanFormRevertsAndStartsCD(t *testing.T) {
	roomMgr, room, bs, c, cap := newSongokuDispatchTestHarness(t, nil)
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000042)
	now := time.Now().UnixMilli()

	if !c.executeActorSkill(room, 101, 10000042, 2, 0, 500, 500, now) {
		t.Fatal("expected Space 1 (316301) transform to succeed")
	}
	cap.drain()

	deathRes := beh.OnTakeDamage(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500, Killed: true,
	}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, deathRes)

	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 316301 || swaps[0].EndTimeMS <= uint64(now+17000) {
		t.Fatalf("expected death during Saiyan form to revert wire slot 2 -> 316301 + 19s CD, got %+v", swaps)
	}
	if !bs.IsSlotOnCooldown(101, 2, now+1000) {
		t.Fatal("expected server slot 2 on 19s CD after death during Saiyan form")
	}
}

func TestSongokuDispatch_GateD_316107NonStasisAllyHeal_SlotOnCDFormGuard_And_KameNPCStructureOverkill(t *testing.T) {
	roomMgr, room, bs, c, _ := newSongokuDispatchTestHarness(t, nil)
	bs.AddMember(303, 3000, 1, 10000019, 460, 500) // ally healer
	roomMgr.AddMember(room.ID, 303, nil, 1)
	roomMgr.SetMemberTank(room.ID, 303, 10000019)
	roomMgr.SetMemberPos(room.ID, 303, 460, 500)
	// Enemy NPC lane_creep (150 HP -> overkilled by Kamehameha) + tower structure (100 HP -> IsStructure excluded)
	bs.NPCs = map[uint32]*game.MapNPC{
		9101: {ID: 9101, Template: 20010, Type: 6, PvpKind: "lane_creep", Camp: 2, X: 750, Y: 500, HP: 150, MaxHP: 150, Alive: true},
		9102: {ID: 9102, Template: 20011, Type: 4, Camp: 2, X: 820, Y: 500, HP: 100, MaxHP: 100, Alive: true},
	}

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000042)
	now := time.Now().UnixMilli()
	bs.States[101].HP = 2000

	// 1. Transform Space 1 -> cast Saiyan R (316107): non-stasis, allows slot 0 basic attack, blocks enemy bullet & AoE, ALLOWS ally heal
	if !c.executeActorSkill(room, 101, 10000042, 2, 0, 500, 500, now) {
		t.Fatal("expected Space 1 transform")
	}
	roomMgr.SetMemberPos(room.ID, 202, 600, 500)
	bs.States[202].HP = 5000
	if !c.executeActorSkill(room, 101, 10000042, 10, 202, 600, 500, now+10) {
		t.Fatal("expected Saiyan R cast")
	}
	checkTime := time.Now().UnixMilli() + 100
	if bs.IsInStasis(101, checkTime) {
		t.Fatal("expected 316107 Saiyan R NOT to set BattleState.IsInStasis=true (no fake exile/stasis)")
	}
	if !bs.CanCastSlot(101, 0, checkTime) {
		t.Fatal("expected basic attack slot 0 NOT banned by 316107/316330")
	}
	if bs.CanCastSlot(101, 1, checkTime) || bs.CanCastSlot(101, 2, checkTime) {
		t.Fatal("expected other skill slots (1, 2) banned via 316330 during Saiyan R")
	}
	// Enemy bullet passes through untargetable Goku 316107
	bs.AddBullet(&game.BulletFlight{
		ID: 777, OwnerID: 202, Camp: 2, StartX: 650, StartY: 500, DestX: 400, DestY: 500,
		Speed: 1000, StartTime: time.Now().UnixMilli(), LifeMS: 500, Power: 1000, School: "physical", HitRadius: 40,
	})
	positions := map[uint32]*game.MemberPos{101: {X: 552, Y: 500}, 202: {X: 600, Y: 500}, 303: {X: 460, Y: 500}}
	hpPreBullet := bs.States[101].HP
	bs.TickAt(time.Now().UnixMilli()+150, positions)
	if bs.States[101].HP != hpPreBullet {
		t.Fatalf("expected enemy bullet to skip untargetable Goku 316107, before=%d after=%d", hpPreBullet, bs.States[101].HP)
	}
	// Ally AoE heal STILL heals Goku during 316107
	bs.ApplyAreaHit(303, 1, game.AreaHitEvent{
		Shape: "circle", StartX: 552, StartY: 500, DestX: 552, DestY: 500, Radius: 200,
		NoDamage: true, AllyHealMaxPct: 0.10,
	}, positions, time.Now().UnixMilli()+160)
	if bs.States[101].HP <= hpPreBullet {
		t.Fatalf("expected ally AoE heal to STILL heal Goku during non-stasis 316107, before=%d after=%d", hpPreBullet, bs.States[101].HP)
	}

	// 2. Fresh transform -> Kamehameha through real BattleState.ApplyAreaHit kills 150-HP creep (overkill) & 100-HP tower:
	// heals exact +30 HP (20% of 150 HP creep actual damage), ignoring overkill and excluding tower structure!
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500, RoundReset: true})
	for id := range bs.States[101].ActiveBuffs {
		delete(bs.States[101].ActiveBuffs, id)
	}
	bs.ClearSlotCooldown(101, 2)
	bs.States[101].HP = 2000
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 1800, 500) // player enemy out of beam so only creep 9101 + tower 9102 are hit
	c.dispatchActionResult(room, 101, 10000042, 2, beh.OnUseSkill(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000042), Bounds: bs.MapBounds,
	}, 2, 0, 500, 500))
	if !bs.HasBuffFromCaster(101, 316311, 101, time.Now().UnixMilli()+100) || !bs.HasBuffFromCaster(101, 316318, 101, time.Now().UnixMilli()+100) {
		t.Fatal("expected Space 1 to apply 316311 aura & 316318 scale buffs in BattleState")
	}
	c.dispatchActionResult(room, 101, 10000042, 2, beh.OnUseSkill(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000042), Bounds: bs.MapBounds,
	}, 2, 0, 1200, 500))
	// Step tick #2 (+250ms) so 150-HP creep (taking 111 + 39 actual dmg across 2 ticks) dies with overkill discarded
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000042), Bounds: bs.MapBounds,
	}, time.Now().UnixMilli()+250))
	if bs.NPCs[9101].Alive || bs.NPCs[9102].Alive {
		t.Fatalf("expected real Kamehameha AoE to kill creep 9101 (150 HP) & tower 9102 (100 HP), alive=%v/%v", bs.NPCs[9101].Alive, bs.NPCs[9102].Alive)
	}
	if bs.States[101].HP != 2030 {
		t.Fatalf("expected Kamehameha kill heal +30 HP (20%% of 150 HP creep only, excluding 100 HP structure & overkill), got %d", bs.States[101].HP)
	}

	// 3. SlotOnCD guard when R is pressed post-8s expiry BEFORE OnTick must NOT strand slot 2 at 316302:
	// OnTick immediately afterwards must still cleanly exit Saiyan form & emit 316301 + 19s CD.
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500, RoundReset: true})
	clear(bs.States[101].ActiveBuffs)
	bs.ClearSlotCooldown(101, 2)
	bs.ClearSlotCooldown(101, 10)
	t3 := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000042, 2, 0, 500, 500, t3) {
		t.Fatal("expected Space 1 transform")
	}
	bs.SetSlotCooldownExact(101, 10, 9000, t3) // put R on server CD
	if c.executeActorSkill(room, 101, 10000042, 10, 202, 1800, 500, t3+8100) {
		t.Fatal("expected R cast on cooldown post-8s to be rejected")
	}
	c.dispatchActionResult(room, 101, 10000042, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000042, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000042), Bounds: bs.MapBounds,
	}, t3+8150))
	if !bs.IsSlotOnCooldown(101, 2, t3+8200) {
		t.Fatal("expected OnTick after rejected SlotOnCD R call post-8s to STILL revert form and start 19s Space CD")
	}
}
