package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func setupPumpkinDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState, *captureSender) {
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

	room := roomMgr.CreateRoom("pumpkin-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000052)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 201, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh101 := roomMgr.InitMemberBehavior(room.ID, 101, 10000052)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 300, 500)
	roomMgr.SetMemberPos(room.ID, 201, 740, 500)
	roomMgr.SetMemberPos(room.ID, 202, 860, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 3000, Bottom: 3000}
	bs.NPCs = make(map[uint32]*game.MapNPC)
	bs.AddMember(101, 2400, 1, 10000052, 500, 500)
	bs.SetMemberMP(101, 100, 100, 5, 1000)
	bs.AddMember(102, 5000, 1, 10000019, 300, 500)
	bs.AddMember(201, 8000, 2, 10000019, 740, 500)
	bs.AddMember(202, 8000, 2, 10000019, 860, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000052, dispatchNonSkillSlot, beh101.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000052, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000052),
	}))
	return c, room, bs, cap
}

func stepPumpkinTick(c *WSConn, room *game.Room, bs *game.BattleState, actorID uint32, tankID uint32, nowMS int64) {
	members := c.roomMgr.GetMembers(room.ID)
	pos := make(map[uint32]*game.MemberPos, len(members))
	for _, mid := range members {
		x, y := c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
		pos[mid] = &game.MemberPos{X: x, Y: y}
	}
	tr := bs.TickAt(nowMS, pos)
	c.broadcastTickResult(room, bs, members, tr)

	beh := c.roomMgr.GetMemberBehavior(room.ID, actorID, tankID)
	st := bs.GetMemberState(actorID)
	tCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: actorID, TankID: tankID, Camp: st.Camp,
		PosX: pos[actorID].X, PosY: pos[actorID].Y, HP: st.HP, MaxHP: st.MaxHP,
		MP: st.MP, HasMP: true, AttackerDead: !st.Alive,
		CDRPct:           bs.GetEffectiveCDRPct(actorID),
		PhysAttack:       bs.GetEffectivePhysAttack(actorID, nowMS),
		EnergyAttack:     bs.GetEffectiveEnergyAttack(actorID, nowMS),
		PhysArmor:        bs.GetEffectivePhysArmor(actorID, nowMS),
		EnergyArmor:      bs.GetEffectiveEnergyArmor(actorID, nowMS),
		Walls:            bs.MoveWalls,
		DashWalls:        func() []game.WallRect { _, dw := bs.SkillWallsSnapshot(nowMS); return dw }(),
		DynamicWater:     bs.DynamicWaterWallsSnapshot(nowMS),
		Bounds:           bs.MapBounds,
		Config:           game.GetTankConfig(tankID),
		Actors:           c.buildActorSnapshots(room, bs, pos),
		NPCs:             bs.GetNPCSnapshotsAt(nowMS),
		IsTargetAlive:    func(tid uint32) bool { return bs.IsAlive(tid) },
		IsTargetInStasis: func(tid uint32) bool { return bs.IsInStasis(tid, nowMS) },
		TargetGen:        func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		HasBuffFrom:      func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, nowMS) },
		BuffVersion:      func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) },
		CanCastSlot:      func(slot uint8) bool { return bs.CanCastSlot(actorID, slot, nowMS) },
		SelfExiled:       bs.HasActiveEffect(actorID, 56, nowMS),
	}
	bs.BehaviorMu.Lock()
	tkRes := beh.OnTick(tCtx, nowMS)
	bs.BehaviorMu.Unlock()
	if tkRes.HasEffects() {
		c.dispatchActionResult(room, actorID, tankID, dispatchNonSkillSlot, tkRes)
	}
}

func TestPumpkinETrapPushCollisionAndAllyHealDispatch(t *testing.T) {
	c, room, bs, cap := setupPumpkinDispatchRoom(t)
	now := time.Now().UnixMilli()

	// Out-of-range E rejected.
	if c.executeActorSkill(room, 101, 10000052, 1, 0, 1200, 500, now) {
		t.Fatalf("expected out-of-range (>480px) Pumpkin E to fail")
	}

	// Valid E lob at (700, 500) -> 200px @ ScaledSpeed 640px/s -> ~313ms flight -> OnEnd spawns trap -> hits 201 (740,500).
	if !c.executeActorSkill(room, 101, 10000052, 1, 0, 700, 500, now) {
		t.Fatalf("expected in-range Pumpkin E cast to succeed")
	}
	cap.drain()
	hpBefore := bs.States[201].HP
	time.Sleep(330 * time.Millisecond)
	stepPumpkinTick(c, room, bs, 101, 10000052, time.Now().UnixMilli()) // bullet lands -> OnEnd spawns trap
	time.Sleep(55 * time.Millisecond)
	stepPumpkinTick(c, room, bs, 101, 10000052, time.Now().UnixMilli()) // first 50ms poll triggers trap!
	if bs.States[201].HP >= hpBefore {
		t.Fatalf("expected enemy 201 HP loss from trap 327211 2.15x energy, before=%d after=%d", hpBefore, bs.States[201].HP)
	}

	// Verify GetMemberPosAt shows enemy 201 actively moving toward 202 during knockback, then collides & stuns both!
	midX, _ := c.roomMgr.GetMemberPosAt(room.ID, 201, time.Now().UnixMilli()+40)
	if midX <= 740 {
		t.Fatalf("expected mid-push live GetMemberPosAt for 201 to advance >740, got %d", midX)
	}
	// Wait for 20ms DelayedAction collision poll (~150ms real sleep covers 200px push & collision at x~788 within 72px of 202 at 860).
	deadline := time.Now().Add(450 * time.Millisecond)
	for time.Now().Before(deadline) {
		if bs.HasHardControl(201, time.Now().UnixMilli()) && bs.HasHardControl(202, time.Now().UnixMilli()) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !bs.HasHardControl(201, time.Now().UnixMilli()) || !bs.HasHardControl(202, time.Now().UnixMilli()) {
		t.Fatalf("expected trap push collision to stun both 201 and 202 via 327231/327232")
	}

	// Second E charge cast on wounded ally 102 after 4s gap -> real HP heal + 327222 invuln!
	bs.ClearSlotCooldown(101, 1)
	bs.States[102].HP = 3000
	cast2At := time.Now().UnixMilli()
	stepPumpkinTick(c, room, bs, 101, 10000052, cast2At+4100)
	if !c.executeActorSkill(room, 101, 10000052, 1, 0, 320, 500, cast2At+4100) {
		t.Fatalf("expected second E charge usable after 4s gap cooldown")
	}
	stepPumpkinTick(c, room, bs, 101, 10000052, cast2At+4400) // bullet lands -> OnEnd trap -> polls & triggers ally 102 immediately!
	if bs.States[102].HP <= 3000 || !bs.HasActiveEffect(102, 21, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(102, 327222, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected ally 102 real HP heal & 327222 invuln on trap, hp=%d", bs.States[102].HP)
	}
}

func TestPumpkinSpaceDistancePortalAndGhostMotionDispatch(t *testing.T) {
	c, room, bs, _ := setupPumpkinDispatchRoom(t)
	c.roomMgr.SetMemberPos(room.ID, 201, 1200, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 2400, 2400)
	bs.States[201].Alive = true

	// Space windup 500ms -> launches ExplodeOnExpire projectile from live PosX=500 -> hits 201 at 1200 (d=700)
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000052, 2, 0, 900, 500, now) {
		t.Fatalf("expected Space cast to succeed")
	}
	time.Sleep(550 * time.Millisecond)

	hpBefore := bs.States[201].HP
	// Flight speed=192 -> 700px takes ~3650ms; tick forward in stepPumpkinTick so bullet collides cleanly with 201.
	tCur := time.Now().UnixMilli()
	for i := 0; i < 45; i++ {
		tCur += 100
		stepPumpkinTick(c, room, bs, 101, 10000052, tCur)
		if bs.States[201].HP < hpBefore {
			break
		}
	}
	if bs.States[201].HP >= hpBefore {
		t.Fatalf("expected Space detonation to deal real distance-scaled HP damage to 201 (before=%d after=%d)", hpBefore, bs.States[201].HP)
	}
	if !bs.HasHardControl(201, time.Now().UnixMilli()) {
		t.Fatalf("expected Space detonation to stun 201 via 327302 (1.5s)")
	}

	// Kill caster 101 -> Portal 327303 continues spawning 20001 Ghost which moves via SetNPCMove + TickAt!
	bs.States[101].HP = 0
	bs.States[101].Alive = false
	beh101 := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000052)
	killRes := beh101.OnTakeDamage(&game.ActorContext{ActorID: 101, Killed: true}, 202, 99999, false)
	c.dispatchActionResult(room, 101, 10000052, dispatchNonSkillSlot, killRes)

	tCur += 1100
	stepPumpkinTick(c, room, bs, 101, 10000052, tCur)
	var ghostID uint32
	var gx0 int16
	for id, npc := range bs.NPCs {
		if npc.Template == 20001 && npc.Alive {
			ghostID = id
			gx0 = npc.X
			break
		}
	}
	if ghostID == 0 {
		t.Fatalf("expected 327303 Portal to spawn 20001 Ghost even after caster death")
	}

	// Move 201 away and place enemy 202 at (gx0+250, 500) -> advance monotonically from tCur so ghost thinks & chases 202!
	c.roomMgr.SetMemberPos(room.ID, 201, 2400, 2400)
	c.roomMgr.SetMemberPos(room.ID, 202, gx0+250, 500)
	stepPumpkinTick(c, room, bs, 101, 10000052, tCur+150)
	stepPumpkinTick(c, room, bs, 101, 10000052, tCur+1500)
	if bs.NPCs[ghostID] == nil || bs.NPCs[ghostID].X <= gx0 {
		t.Fatalf("expected movable 20001 Ghost NPC %d X to advance from %d toward enemy, got %+v", ghostID, gx0, bs.NPCs[ghostID])
	}
}

func TestPumpkinPassiveMinIDAndRKillCooldownDispatch(t *testing.T) {
	c, room, bs, _ := setupPumpkinDispatchRoom(t)
	now := time.Now().UnixMilli()

	// Make ally 102 also 10000052 -> smallest living allied Pumpkin (101) spawns ghost on 201 death.
	c.roomMgr.SetMemberTank(room.ID, 102, 10000052)
	beh102 := c.roomMgr.InitMemberBehavior(room.ID, 102, 10000052)
	c.dispatchActionResult(room, 102, 10000052, dispatchNonSkillSlot, beh102.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 102, TankID: 10000052, Camp: 1, PosX: 300, PosY: 500, Config: game.GetTankConfig(10000052),
	}))
	beh101 := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000052).(game.TargetDeathBehavior)
	snaps := c.buildActorSnapshots(room, bs, nil)
	r101 := beh101.OnTargetDeath(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000052, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000052), Actors: snaps,
	}, 201)
	r102 := beh102.(game.TargetDeathBehavior).OnTargetDeath(&game.ActorContext{
		RoomID: room.ID, ActorID: 102, TankID: 10000052, Camp: 1, PosX: 300, PosY: 500, Config: game.GetTankConfig(10000052), Actors: snaps,
	}, 201)
	if len(r101.Objects) != 1 || len(r102.Objects) != 0 {
		t.Fatalf("expected only smallest living allied Pumpkin 101 to spawn 20001 Ghost (r101=%d r102=%d)", len(r101.Objects), len(r102.Objects))
	}

	// Cast R (327401) -> enemy 201 within 600px takes 0.65x damage + heals Pumpkin 5% missing HP -> kill Pumpkin -> removes 327401/327402 & puts Slot 10 on 10s CD!
	bs.States[101].HP = 1200
	if !c.executeActorSkill(room, 101, 10000052, 10, 0, 500, 500, now) {
		t.Fatalf("expected R cast to succeed")
	}
	if !bs.HasBuffFromCaster(101, 327401, 101, now) || !bs.HasBuffFromCaster(101, 327402, 101, now) {
		t.Fatalf("expected 327401+327402 active after R cast")
	}
	hpEnemyBefore := bs.States[201].HP
	hpSelfBefore := bs.States[101].HP
	stepPumpkinTick(c, room, bs, 101, 10000052, now+550)
	stepPumpkinTick(c, room, bs, 101, 10000052, now+1500)
	if bs.States[201].HP >= hpEnemyBefore || bs.States[101].HP <= hpSelfBefore {
		t.Fatalf("expected R homing 327411 hit to damage 201 (before=%d after=%d) and heal 101 5%% missing HP (before=%d after=%d)",
			hpEnemyBefore, bs.States[201].HP, hpSelfBefore, bs.States[101].HP)
	}

	// Kill caster during R -> buffs removed and Slot 10 put on 10s cooldown.
	deadAt := now + 1600
	bs.States[101].HP = 0
	bs.States[101].Alive = false
	killRes := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000052).OnTakeDamage(&game.ActorContext{ActorID: 101, Killed: true}, 202, 99999, false)
	c.dispatchActionResult(room, 101, 10000052, dispatchNonSkillSlot, killRes)
	if bs.HasBuffFromCaster(101, 327401, 101, deadAt) || bs.HasBuffFromCaster(101, 327402, 101, deadAt) || !bs.IsSlotOnCooldown(101, 10, deadAt) {
		t.Fatalf("expected R death cleanup to remove 327401/327402 and start Slot 10 10s cooldown")
	}

	// Closer enemy Minion turret (20008) intercepts R homing 327411 before distant enemy tank!
	c2, room2, bs2, _ := setupPumpkinDispatchRoom(t)
	now2 := time.Now().UnixMilli()
	c2.roomMgr.SetMemberPos(room2.ID, 201, 950, 500) // 450px away
	c2.roomMgr.SetMemberPos(room2.ID, 202, 2400, 2400)
	bs2.NPCs[9008] = &game.MapNPC{ID: 9008, Template: 20008, Type: 5, PvpKind: "shadow", OwnerID: 201, Camp: 2, X: 650, Y: 500, HP: 1500, MaxHP: 1500, Width: 72, Height: 72, Alive: true}
	if !c2.executeActorSkill(room2, 101, 10000052, 10, 0, 500, 500, now2) {
		t.Fatalf("expected R cast against minion turret setup to succeed")
	}
	stepPumpkinTick(c2, room2, bs2, 101, 10000052, now2+550)
	stepPumpkinTick(c2, room2, bs2, 101, 10000052, now2+1500)
	if bs2.NPCs[9008].HP >= 1500 {
		t.Fatalf("expected closer Minion turret 9008 (150px) to absorb R 327411 damage over tank 201 (450px), hp=%d", bs2.NPCs[9008].HP)
	}

	// Lethal trap 2.15x hit must NOT displace dead enemy corpse!
	bs2.States[202].HP = 50
	c2.roomMgr.SetMemberPos(room2.ID, 202, 700, 500)
	if !c2.executeActorSkill(room2, 101, 10000052, 1, 0, 700, 500, now2) {
		t.Fatalf("expected E cast on low-HP 202 to succeed")
	}
	time.Sleep(330 * time.Millisecond)
	stepPumpkinTick(c2, room2, bs2, 101, 10000052, time.Now().UnixMilli())
	time.Sleep(55 * time.Millisecond)
	stepPumpkinTick(c2, room2, bs2, 101, 10000052, time.Now().UnixMilli())
	px202, py202 := c2.roomMgr.GetMemberPosAt(room2.ID, 202, time.Now().UnixMilli()+200)
	if bs2.States[202].Alive || px202 != 700 || py202 != 500 {
		t.Fatalf("expected lethal trap 2.15x NOT to displace dead target 202 (alive=%v pos=%d,%d)", bs2.States[202].Alive, px202, py202)
	}
}
