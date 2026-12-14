package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestThorDispatch_EChainBouncePassiveTrueStunSpaceFieldAndRStrike(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("thor-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000039)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000039)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 850, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2375, 1, 10000039, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.AddMember(202, 3000, 2, 10000001, 850, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. OnSpawn + OnSpawnResult grants 313101 & 2 E charges
	spCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000039, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000039),
	}
	beh.OnSpawn(spCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000039, 0, sb.OnSpawnResult(spCtx))
	}
	if _, ok := bs.States[101].ActiveBuffs[313101]; !ok {
		t.Fatalf("expected passive buff 313101 on spawn")
	}

	// 2. E (313201) hits 201 and chains 313211 to 202 -> both lose HP & gain 313131 charge
	hp201Before := bs.States[201].HP
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000039, 1, 201, 650, 500, now) {
		t.Fatalf("expected Thor E to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Before || bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Thor E + 313211 chain bounce to damage both 201 (%d->%d) and 202 (%d->%d)",
			hp201Before, bs.States[201].HP, hp202Before, bs.States[202].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[313131]; !ok {
		t.Fatalf("expected 313131 charge stack on 201 after E hit")
	}

	// 3. R (313401) at (650,500) -> 600ms delay -> 2.29x energy + 3% MaxHP true + 313412 stun + 2nd charge 313132
	hp201BeforeR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000039, 10, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor R to execute")
	}
	time.Sleep(700 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeR {
		t.Fatalf("expected Thor R to damage enemy 201 from %d, got %d", hp201BeforeR, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[313412]; !ok {
		t.Fatalf("expected R stun 313412 on enemy 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[313132]; !ok {
		t.Fatalf("expected 313132 (2nd charge stack) on enemy 201 after R hit")
	}

	// 4. Space (313301) -> 150ms windup -> hammer impacts 201 mid-flight -> 192px 1.7x + 313302 field -> 3rd charge stack triggers 313133 stun (1.5s) + 313121 immune
	hp201BeforeSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000039, 2, 0, 850, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor Space to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201BeforeSp {
		t.Fatalf("expected Thor Space landing to damage enemy 201 from %d, got %d", hp201BeforeSp, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[313133]; !ok {
		t.Fatalf("expected 3rd charge stack to trigger 313133 stun on enemy 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[313121]; !ok {
		t.Fatalf("expected 313121 charge-immune buff on enemy 201")
	}
}

func TestThorDispatch_SpaceThroughWallsBlowOnEndAndNPCHit(t *testing.T) {
	setupThor := func() (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *captureSender) {
		roomMgr := game.NewRoomManager()
		store := game.NewStore()
		broadcast := game.NewBroadcaster()
		cap := &captureSender{}
		broadcast.Register(101, cap)
		c := &WSConn{roomMgr: roomMgr, store: store, broadcast: broadcast, role: "test"}
		room := roomMgr.CreateRoom("thor-space-test", 1, 1, 1, 0, 101, nil)
		roomMgr.AddMember(room.ID, 201, nil, 2)
		roomMgr.SetMemberTank(room.ID, 101, 10000039)
		roomMgr.SetMemberTank(room.ID, 201, 10000001)
		beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000039)
		roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
		roomMgr.SetMemberPos(room.ID, 101, 500, 500)
		roomMgr.SetMemberPos(room.ID, 201, 1350, 500)
		bs := game.NewBattleState(180000)
		bs.NPCs = make(map[uint32]*game.MapNPC)
		bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
		bs.AddMember(101, 2375, 1, 10000039, 500, 500)
		bs.AddMember(201, 3000, 2, 10000001, 1350, 500)
		bs.IntroUntil = 0
		bs.StartTime = time.Now().UnixMilli() - 5000
		room.Battle = bs
		spCtx := &game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000039, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000039),
		}
		beh.OnSpawn(spCtx)
		if sb, ok := beh.(game.SpawnResultBehavior); ok {
			c.dispatchActionResult(room, 101, 10000039, 0, sb.OnSpawnResult(spCtx))
		}
		return c, roomMgr, room, bs, cap
	}

	// 1. ThroughWalls + BlowOnEnd: solid wall at (650..700, 400..600), no enemy in flight path;
	// enemy 201 waits at (1350, 500) outside hitbox of (1220, 500) endpoint but within 192px lightning field.
	c, roomMgr, room, bs, cap := setupThor()
	roomMgr.SetMemberPos(room.ID, 201, 1350, 500)
	bs.Walls = []game.WallRect{{Left: 650, Top: 400, Right: 700, Bottom: 600}}
	hp201Before := bs.States[201].HP
	_ = cap.drain()
	if !c.executeActorSkill(room, 101, 10000039, 2, 0, 1500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor Space across wall to execute")
	}
	var allBlown, allExpired []uint32
	for i := 0; i < 30; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
		b, e := collectSceneBlownAndExpired(t, cap.drain())
		allBlown = append(allBlown, b...)
		allExpired = append(allExpired, e...)
		if bs.States[201].HP < hp201Before && len(allBlown) > 0 {
			break
		}
	}
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected hammer to fly through wall to 720px endpoint and explode on 201 (%d -> %d)", hp201Before, bs.States[201].HP)
	}
	if len(allBlown) == 0 || len(allExpired) != 0 {
		t.Fatalf("expected BlowOnEnd to emit m_blowUpVec (not m_overVec) at endpoint, blown=%v expired=%v", allBlown, allExpired)
	}

	// 2. Non-tank NPC/monster hit explodes at NPC position (800, 500), damaging 201 at (900, 500) (>192px from Thor at 500,500)
	c2, roomMgr2, room2, bs2, cap2 := setupThor()
	roomMgr2.SetMemberPos(room2.ID, 201, 900, 500)
	bs2.AddSummonedNPC(90001, 20001, 800, 500, 5000, 5000, 0, 0, 2, 0, "monster")
	hpNPCBefore := bs2.States[201].HP
	_ = cap2.drain()
	if !c2.executeActorSkill(room2, 101, 10000039, 2, 0, 1200, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor Space toward NPC to execute")
	}
	var npcBlown []uint32
	for i := 0; i < 20; i++ {
		time.Sleep(80 * time.Millisecond)
		c2.processTick(room2)
		b, _ := collectSceneBlownAndExpired(t, cap2.drain())
		npcBlown = append(npcBlown, b...)
		if bs2.States[201].HP < hpNPCBefore && len(npcBlown) > 0 {
			break
		}
	}
	if bs2.States[201].HP >= hpNPCBefore || len(npcBlown) == 0 {
		t.Fatalf("expected Space hammer hitting NPC at (800,500) to blow up & damage 201 at (900,500): hp %d->%d blown=%v",
			hpNPCBefore, bs2.States[201].HP, npcBlown)
	}
}

type decodedThorSteer struct {
	BulletID uint32
	StartX   int16
	StartY   int16
	DestX    int16
	DestY    int16
}

type decodedThorFire struct {
	BulletID uint32
	Template uint32
	Speed    int16
	StartX   int16
	StartY   int16
	DestX    int16
	DestY    int16
}

func collectThorSteersAndFires(t *testing.T, frames [][]byte) (steers []decodedThorSteer, fires []decodedThorFire) {
	t.Helper()
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil {
			continue
		}
		switch msgID {
		case 1562:
			r := protocol.NewReader(body)
			bid, _ := r.GetU32()
			sx, _ := r.GetI16()
			sy, _ := r.GetI16()
			dx, _ := r.GetI16()
			dy, _ := r.GetI16()
			steers = append(steers, decodedThorSteer{BulletID: bid, StartX: sx, StartY: sy, DestX: dx, DestY: dy})
		case protocol.MsgSyncSceneData:
			r := protocol.NewReader(body)
			moveCnt, _ := r.GetU16()
			if moveCnt != 0 {
				continue
			}
			fireCnt, _ := r.GetU16()
			for i := uint16(0); i < fireCnt; i++ {
				bid, _ := r.GetU32()
				_, _ = r.GetU32() // shooter
				sx, _ := r.GetI16()
				sy, _ := r.GetI16()
				dx, _ := r.GetI16()
				dy, _ := r.GetI16()
				spd, _ := r.GetI16()
				tpl, _ := r.GetU32()
				fires = append(fires, decodedThorFire{
					BulletID: bid, Template: tpl, Speed: spd,
					StartX: sx, StartY: sy, DestX: dx, DestY: dy,
				})
			}
		}
	}
	return steers, fires
}

func TestThorDispatch_EHomingSteerDeadMissingWallAnd5HitBounce(t *testing.T) {
	newThorArena := func(name string) (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *captureSender) {
		roomMgr := game.NewRoomManager()
		store := game.NewStore()
		broadcast := game.NewBroadcaster()
		cap := &captureSender{}
		broadcast.Register(101, cap)
		c := &WSConn{roomMgr: roomMgr, store: store, broadcast: broadcast, role: "test"}
		room := roomMgr.CreateRoom(name, 1, 1, 1, 0, 101, nil)
		roomMgr.SetMemberTank(room.ID, 101, 10000039)
		beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000039)
		roomMgr.SetMemberPos(room.ID, 101, 200, 500)
		bs := game.NewBattleState(180000)
		bs.NPCs = make(map[uint32]*game.MapNPC)
		bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
		bs.AddMember(101, 2500, 1, 10000039, 200, 500)
		bs.IntroUntil = 0
		bs.StartTime = time.Now().UnixMilli() - 5000
		room.Battle = bs
		spCtx := &game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000039, Camp: 1, PosX: 200, PosY: 500, Config: game.GetTankConfig(10000039),
		}
		beh.OnSpawn(spCtx)
		if sb, ok := beh.(game.SpawnResultBehavior); ok {
			c.dispatchActionResult(room, 101, 10000039, 0, sb.OnSpawnResult(spCtx))
		}
		return c, roomMgr, room, bs, cap
	}

	// 1. Homing steers via msg 1562, pierces wall, bounces 5 hits (tanks + combat monsters) at 269 px/s, skips obstacle & 6th enemy
	c, roomMgr, room, bs, cap := newThorArena("thor-e-homing-5bounce")
	bs.Walls = []game.WallRect{{Left: 260, Top: 300, Right: 300, Bottom: 700}}
	enemies := []struct {
		id   uint32
		x, y int16
	}{
		{201, 450, 500},
		{202, 750, 560},
		{203, 1050, 560},
		{204, 1150, 560}, // 6th enemy in chain range, must NOT be hit
	}
	for _, e := range enemies {
		roomMgr.AddMember(room.ID, e.id, nil, 2)
		roomMgr.SetMemberTank(room.ID, e.id, 10000001)
		roomMgr.InitMemberBehavior(room.ID, e.id, 10000001)
		roomMgr.SetMemberPos(room.ID, e.id, e.x, e.y)
		bs.AddMember(e.id, 3000, 2, 10000001, e.x, e.y)
	}
	bs.NPCs[90001] = &game.MapNPC{ID: 90001, Template: 20011, Type: 7, PvpKind: "robo", Camp: 2, X: 600, Y: 560, HP: 5000, MaxHP: 5000, Width: 72, Height: 72, Alive: true}
	bs.NPCs[90002] = &game.MapNPC{ID: 90002, Template: 20011, Type: 7, PvpKind: "robo", Camp: 2, X: 900, Y: 560, HP: 5000, MaxHP: 5000, Width: 72, Height: 72, Alive: true}
	bs.NPCs[90099] = &game.MapNPC{ID: 90099, Template: 1001, Type: 1, Camp: 0, X: 525, Y: 560, HP: 5000, MaxHP: 5000, Width: 60, Height: 60, Alive: true}

	_ = cap.drain()
	if !c.executeActorSkill(room, 101, 10000039, 1, 201, 450, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor E cast on 201 to succeed")
	}
	// Target 201 moves to (450, 560) right after cast
	roomMgr.SetMemberPos(room.ID, 201, 450, 560)

	var allSteers []decodedThorSteer
	var chainFires []decodedThorFire
	for i := 0; i < 65; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
		st, fi := collectThorSteersAndFires(t, cap.drain())
		allSteers = append(allSteers, st...)
		for _, f := range fi {
			if f.Template == 313211 {
				chainFires = append(chainFires, f)
			}
		}
		if bs.States[203].HP < 3000 && len(bs.Bullets) == 0 {
			break
		}
	}
	steeredToMoved201 := false
	for _, s := range allSteers {
		if s.DestX == 450 && s.DestY == 560 {
			steeredToMoved201 = true
			break
		}
	}
	if !steeredToMoved201 {
		t.Fatalf("expected wire 1562 steer to moved enemy (450,560), got %+v", allSteers)
	}
	if len(chainFires) != 4 {
		t.Fatalf("expected 4 bounce fires (5 total hits), got %d (%+v)", len(chainFires), chainFires)
	}
	for _, cf := range chainFires {
		if cf.Speed != 269 {
			t.Fatalf("expected 313211 chain bounce speed=269 (336*0.80), got %d", cf.Speed)
		}
	}
	if bs.States[201].HP >= 3000 || bs.NPCs[90001].HP >= 5000 || bs.States[202].HP >= 3000 ||
		bs.NPCs[90002].HP >= 5000 || bs.States[203].HP >= 3000 {
		t.Fatalf("expected all 5 chain targets (tanks+monsters) damaged: 201=%d npc1=%d 202=%d npc2=%d 203=%d",
			bs.States[201].HP, bs.NPCs[90001].HP, bs.States[202].HP, bs.NPCs[90002].HP, bs.States[203].HP)
	}
	if bs.States[204].HP != 3000 || bs.NPCs[90099].HP != 5000 {
		t.Fatalf("expected 6th enemy 204 and obstacle 90099 untouched: 204=%d 90099=%d",
			bs.States[204].HP, bs.NPCs[90099].HP)
	}

	// 2. Dead target mid-flight: steers to death spot, skips bystander 202, disappears with m_overVec without hitting 203 behind
	c2, rm2, room2, bs2, cap2 := newThorArena("thor-e-dead-target")
	for _, id := range []uint32{201, 202, 203} {
		rm2.AddMember(room2.ID, id, nil, 2)
		rm2.SetMemberTank(room2.ID, id, 10000001)
		rm2.InitMemberBehavior(room2.ID, id, 10000001)
	}
	rm2.SetMemberPos(room2.ID, 201, 700, 500)
	rm2.SetMemberPos(room2.ID, 202, 450, 500)
	rm2.SetMemberPos(room2.ID, 203, 750, 580)
	bs2.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs2.AddMember(202, 3000, 2, 10000001, 450, 500)
	bs2.AddMember(203, 3000, 2, 10000001, 750, 580)
	_ = cap2.drain()
	if !c2.executeActorSkill(room2, 101, 10000039, 1, 201, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor E cast in scenario 2 to succeed")
	}
	time.Sleep(110 * time.Millisecond)
	c2.processTick(room2)
	_ = cap2.drain()
	// Enemy 201 moves to (700, 580) and dies mid-flight
	rm2.SetMemberPos(room2.ID, 201, 700, 580)
	bs2.States[201].Alive = false
	bs2.States[201].HP = 0
	var deadSteers []decodedThorSteer
	var deadBlown, deadExpired []uint32
	for i := 0; i < 35; i++ {
		time.Sleep(55 * time.Millisecond)
		c2.processTick(room2)
		frames := cap2.drain()
		st, _ := collectThorSteersAndFires(t, frames)
		deadSteers = append(deadSteers, st...)
		b, e := collectSceneBlownAndExpired(t, frames)
		deadBlown = append(deadBlown, b...)
		deadExpired = append(deadExpired, e...)
		if len(bs2.Bullets) == 0 && len(deadExpired) > 0 {
			break
		}
	}
	steeredDeath := false
	for _, s := range deadSteers {
		if s.DestX == 700 && s.DestY == 580 {
			steeredDeath = true
			break
		}
	}
	if !steeredDeath || len(deadExpired) == 0 || len(deadBlown) != 0 || bs2.States[202].HP != 3000 || bs2.States[203].HP != 3000 {
		t.Fatalf("dead-target dispatch failed: steeredDeath=%v expired=%v blown=%v hp202=%d hp203=%d",
			steeredDeath, deadExpired, deadBlown, bs2.States[202].HP, bs2.States[203].HP)
	}

	// 3. Target vanishes completely from map -> bullet expires immediately with m_overVec
	c3, _, room3, bs3, cap3 := newThorArena("thor-e-missing-target")
	bs3.NPCs[90001] = &game.MapNPC{ID: 90001, Template: 20011, Type: 7, PvpKind: "robo", Camp: 2, X: 700, Y: 500, HP: 5000, MaxHP: 5000, Width: 72, Height: 72, Alive: true}
	_ = cap3.drain()
	if !c3.executeActorSkill(room3, 101, 10000039, 1, 90001, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thor E cast on NPC 90001 to succeed")
	}
	delete(bs3.NPCs, 90001)
	_ = cap3.drain()
	time.Sleep(55 * time.Millisecond)
	c3.processTick(room3)
	b3, e3 := collectSceneBlownAndExpired(t, cap3.drain())
	if len(e3) != 1 || len(b3) != 0 || len(bs3.Bullets) != 0 {
		t.Fatalf("expected removed target bullet to expire immediately via m_overVec, blown=%v expired=%v rem=%d",
			b3, e3, len(bs3.Bullets))
	}
}
