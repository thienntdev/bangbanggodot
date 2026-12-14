package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestHuluDispatch_PassiveAllyHealEShieldConvertSpaceAuraAndRTurret(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("hulu-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 201, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000037)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000037)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 650, 500)
	roomMgr.SetMemberPos(room.ID, 201, 800, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2525, 1, 10000037, 500, 500)
	bs.AddMember(102, 3000, 1, 10000001, 650, 500)
	bs.AddMember(201, 3000, 2, 10000001, 800, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Reduce ally & self HP to observe heals
	bs.States[101].HP = 1500
	bs.States[102].HP = 1500
	now := time.Now().UnixMilli()

	// 1. OnSpawn + OnSpawnResult + Passive 311111 heals BOTH self and ally within 360px
	spCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}
	beh.OnSpawn(spCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000037, dispatchNonSkillSlot, sb.OnSpawnResult(spCtx))
	}
	if _, ok := bs.States[101].ActiveBuffs[311101]; !ok {
		t.Fatalf("expected passive buff 311101 on spawn")
	}
	hp101Before, hp102Before := bs.States[101].HP, bs.States[102].HP
	c.dispatchActionResult(room, 101, 10000037, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}, now+3100))
	if bs.States[101].HP <= hp101Before || bs.States[102].HP <= hp102Before {
		t.Fatalf("expected passive 311111 to heal both self (%d->%d) and ally (%d->%d)",
			hp101Before, bs.States[101].HP, hp102Before, bs.States[102].HP)
	}

	// 2. E (311201) on ally 102 with BonusEnergyATK=200 -> 961 shield + 1200ms conversion heals exact 192 HP (no double-scaling!)
	bs.States[101].BonusEnergyATK = 200
	bs.States[102].HP = 1500
	if !c.executeActorSkill(room, 101, 10000037, 1, 102, 650, 500, now) {
		t.Fatalf("expected Hulu E on ally 102 to execute")
	}
	if bs.States[102].Shield != 961 {
		t.Fatalf("expected E shield=961 on ally 102 (2.25 * 427), got %d", bs.States[102].Shield)
	}
	hp102BeforeConv := bs.States[102].HP
	sh102BeforeConv := bs.States[102].Shield
	c.dispatchActionResult(room, 101, 10000037, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}, now+4400))
	shLoss := sh102BeforeConv - bs.States[102].Shield
	hpGain := bs.States[102].HP - hp102BeforeConv
	if shLoss != 192 || hpGain != 192 {
		t.Fatalf("expected exact 1:1 shield->HP conversion (192 shield -> 192 HP, no EnergyAtk re-scaling), got shieldLoss=%d hpGain=%d", shLoss, hpGain)
	}
	// Breaking shield 311201 completely before next tick -> next conversion tick heals 0!
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 650, StartY: 500, DestX: 650, DestY: 500, Radius: 100, School: "true", RawOverride: 1000,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 102: {X: 650, Y: 500}, 201: {X: 800, Y: 500}}, now+4500)
	hpAfterBreak := bs.States[102].HP
	c.dispatchActionResult(room, 101, 10000037, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}, now+5700))
	if bs.States[102].HP != hpAfterBreak {
		t.Fatalf("expected 0 conversion heal after shield 311201 shattered, got +%d", bs.States[102].HP-hpAfterBreak)
	}
	bs.States[101].BonusEnergyATK = 0

	// 3. Space (311301) heals & buffs ally 102 within 264px
	if !c.executeActorSkill(room, 101, 10000037, 2, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulu Space to execute")
	}
	if _, ok := bs.States[102].ActiveBuffs[311312]; !ok {
		t.Fatalf("expected Space DR buff 311312 on ally 102")
	}

	// 4. R (311401) turret targets enemy 201 within 360px & deals real HP loss
	if !c.executeActorSkill(room, 101, 10000037, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulu R to execute")
	}
	hp201Before := bs.States[201].HP
	actors := []game.ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 102, Camp: 1, X: 650, Y: 500, Alive: true},
		{ID: 201, Camp: 2, X: 800, Y: 500, Alive: true},
	}
	c.dispatchActionResult(room, 101, 10000037, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037), Actors: actors,
	}, time.Now().UnixMilli()+1100))
	time.Sleep(120 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		102: {X: 650, Y: 500},
		201: {X: 800, Y: 500},
	})
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected R turret ray to damage enemy 201 from %d, got %d", hp201Before, bs.States[201].HP)
	}
}

func TestHuluDispatch_RTurretNPCStealthRevealAndDecay(t *testing.T) {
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

	room := roomMgr.CreateRoom("hulu-reveal-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000037)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000037)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 900, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2525, 1, 10000037, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 900, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	spCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000037, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000037),
	}
	beh.OnSpawn(spCtx)

	// Give enemy 201 stealth buff (305202) at 900,500 (400px from 500,500 -> inside 480px reveal radius)
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 305202, InstID: 305202, Stacks: 1, DurationMS: 8000}, 201, now)
	if !bs.IsTargetUntargetable(201, time.Now().UnixMilli()) {
		t.Fatalf("expected stealthed enemy 201 to be untargetable before Hulu R")
	}

	_ = cap.drain()
	if !c.executeActorSkill(room, 101, 10000037, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulu R to execute")
	}

	// Verify turret AINpc 20017 registered with 100% HP and 2%/s decay
	npcs := bs.GetNPCSnapshots()
	if len(npcs) != 1 || npcs[0].ID>>26 != 5 || npcs[0].MaxHP != 2525 || npcs[0].HP != 2525 {
		t.Fatalf("expected summoned turret AINpc 20017 (kind=5, hp=2525), got %+v", npcs)
	}
	turretID := npcs[0].ID

	// Verify wire frames: AddObject(1556) for 20017 & NotifyAddBuff(1558) 311421 attached to turretID (not 101)
	var sawObj, sawRadarOnTurret, sawRadarOnCaster bool
	for _, f := range cap.drain() {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil {
			continue
		}
		switch msgID {
		case protocol.MsgNotifyAddObject:
			r := protocol.NewReader(body)
			_, _ = r.GetU32()
			oid, _ := r.GetU32()
			tpl, _ := r.GetU32()
			if oid == turretID && tpl == 20017 {
				sawObj = true
			}
		case protocol.MsgNotifyAddBuff:
			r := protocol.NewReader(body)
			tid, _ := r.GetU32()
			btpl, _ := r.GetU32()
			if btpl == 311421 {
				if tid == turretID {
					sawRadarOnTurret = true
				}
				if tid == 101 {
					sawRadarOnCaster = true
				}
			}
		}
	}
	if !sawObj || !sawRadarOnTurret || sawRadarOnCaster {
		t.Fatalf("expected 1556 AddObject(20017) and 1558 311421 on turret %d only; obj=%v turretBuff=%v casterBuff=%v",
			turretID, sawObj, sawRadarOnTurret, sawRadarOnCaster)
	}

	// Immediate reveal AreaHit clears untargetable status for stealthed enemy within 480px
	if bs.IsTargetUntargetable(201, time.Now().UnixMilli()) {
		t.Fatalf("expected 311422 reveal from Hulu R to make stealthed enemy within 480px targetable")
	}

	// Move revealed enemy 201 to (800, 500) (300px from turret -> within 360px range) & verify turret fires with ShooterID=turretID
	roomMgr.SetMemberPos(room.ID, 201, 800, 500)
	hp201Before := bs.States[201].HP
	c.dispatchActionResult(room, 101, 10000037, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		RoomID:  room.ID,
		ActorID: 101,
		TankID:  10000037,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000037),
		Actors:  c.buildActorSnapshots(room, bs, nil),
		NPCs:    bs.GetNPCSnapshots(),
	}, time.Now().UnixMilli()+1100))

	var sawTurretShooter bool
	for _, f := range cap.drain() {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData {
			continue
		}
		r := protocol.NewReader(body)
		c1, _ := r.GetU16()
		c2, _ := r.GetU16()
		if c1 == 0 && c2 == 1 {
			_, _ = r.GetU32()
			shooterID, _ := r.GetU32()
			if shooterID == turretID {
				sawTurretShooter = true
			}
		}
	}
	if !sawTurretShooter {
		t.Fatalf("expected turret ray 311411 m_fireVec ShooterID=%d", turretID)
	}

	time.Sleep(250 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 800, Y: 500},
	})
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected turret to damage revealed stealthed enemy 201 from %d, got %d", hp201Before, bs.States[201].HP)
	}

	// Move 201 beyond 480px and wait 150ms (total > 350ms) -> 311422 expires, enemy returns untargetable
	time.Sleep(150 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 1200, Y: 500},
	})
	if !bs.IsTargetUntargetable(201, time.Now().UnixMilli()) {
		t.Fatalf("expected 311422 reveal to expire when enemy moves outside 480px")
	}

	// Wait past 1050ms total -> 2%/s NPC HP decay reduces turret 20017 HP (~50-51 HP from 2525)
	time.Sleep(700 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 1200, Y: 500},
	})
	npcsAfter := bs.GetNPCSnapshots()
	if len(npcsAfter) != 1 || 2525-npcsAfter[0].HP < 50 || 2525-npcsAfter[0].HP > 51 {
		t.Fatalf("expected ~2%% (50-51 HP) decay on turret 20017 after 1s, got %+v", npcsAfter)
	}
}
