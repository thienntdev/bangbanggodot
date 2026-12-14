package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestNarutoDispatch_MPDrainE4thTrueDmgSpaceVortexAndRDashImpact(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("naruto-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000044)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000044)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 950, 500) // far target (not hit at t=0 of R)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2575, 1, 10000044, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 700, 500)
	bs.AddMember(202, 6000, 2, 10000001, 950, 500)
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	bs.States[201].MP, bs.States[201].MaxMP = 80, 100
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000044, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000044, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000044),
		}))
	}

	// 1. Basic attack drains 5 MP from 201 and deals real HP loss (physical + 5 true dmg).
	hp201Pre := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000044, 0, 201, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto basic attack to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Pre {
		t.Fatalf("expected basic attack to damage 201, HP stayed %d", bs.States[201].HP)
	}
	if bs.States[201].MP != 75 {
		t.Fatalf("expected basic attack to drain 5 MP from 201 (80->75), got %d", bs.States[201].MP)
	}

	// 2. E (318201): 4 ThroughWalls clone shots hitting 201 -> 4th hit stuns 318216 & deals 10% MaxHP (600) true damage!
	bs.Walls = []game.WallRect{{Left: 580, Top: 450, Right: 610, Bottom: 550}}
	if !c.executeActorSkill(room, 101, 10000044, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto E to execute")
	}
	var hpBefore4th int32
	for s := 1; s <= 4; s++ {
		if s == 4 {
			hpBefore4th = bs.States[201].HP
		}
		bs.ClearSlotCooldown(101, 0)
		if !c.executeActorSkill(room, 101, 10000044, 0, 201, 700, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected clone shot %d to execute", s)
		}
		for i := 0; i < 8; i++ {
			time.Sleep(45 * time.Millisecond)
			c.processTick(room)
		}
	}
	if _, ok := bs.States[201].ActiveBuffs[318216]; !ok {
		t.Fatalf("expected stun 318216 on 4th clone hit")
	}
	if hpBefore4th-bs.States[201].HP < 600 {
		t.Fatalf("expected 4th clone hit to include 10%% MaxHP (600) true damage, lost %d", hpBefore4th-bs.States[201].HP)
	}

	// 3. Space (318301): CC during 500ms windup interrupts & refunds CD to 5000ms.
	bs.Walls = nil
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	if !c.executeActorSkill(room, 101, 10000044, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space to start 500ms windup")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 305402, InstID: 305402, Stacks: 1, DurationMS: 300}, 201, time.Now().UnixMilli())
	c.processTick(room)
	remCD := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2] - time.Now().UnixMilli()
	if remCD <= 0 || remCD > 5500 {
		t.Fatalf("expected interrupted Space cooldown refunded to <=5000ms, got %dms", remCD)
	}

	// 4. R (318401): real-time dash from (500,500) -> t=0 does NOT hit 201 at (700,500); stops at impact, damages 201, recoils backward!
	delete(bs.States[101].ActiveBuffs, 305402)
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	hp201PreR := bs.States[201].HP
	hp202PreR := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000044, 10, 0, 980, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto R dash to execute")
	}
	if bs.States[201].HP != hp201PreR {
		t.Fatalf("expected t=0 of R dash NOT to damage 201 at 200px away, HP %d -> %d", hp201PreR, bs.States[201].HP)
	}
	for i := 0; i < 12; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreR {
		t.Fatalf("expected R DashImpact to damage 201 upon collision")
	}
	if bs.States[202].HP != hp202PreR {
		t.Fatalf("expected R DashImpact to stop at 201 and NOT damage 202 at (950,500)")
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX >= 680 {
		t.Fatalf("expected Naruto to recoil backward after R impact, got X=%d", curX)
	}
}

func TestNarutoDispatch_RMissNoRecoilAndPostDeathSpaceVortexBlow(t *testing.T) {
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

	room := roomMgr.CreateRoom("naruto-fix-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000044)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000044)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 1600, 1600)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2575, 1, 10000044, 500, 500)
	bs.AddMember(201, 8000, 2, 10000001, 1600, 1600)
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000044, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000044, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000044),
		}))
	}

	// 1. R dash missing all enemies MUST NOT recoil back, explode, grant +25 MP, or grant 318414/415.
	hp201Init := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000044, 10, 0, 980, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto R empty dash to execute")
	}
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if curX < 960 {
		t.Fatalf("expected Naruto empty R dash to finish near 980 without backward recoil, got X=%d", curX)
	}
	if _, hasSpd := bs.States[101].ActiveBuffs[318414]; hasSpd || bs.States[101].MP > 85 || bs.States[201].HP != hp201Init {
		t.Fatalf("expected empty R dash NOT to trigger OnImpact rewards (has318414=%v, mp=%d, enemyHP=%d)",
			hasSpd, bs.States[101].MP, bs.States[201].HP)
	}
	// Can act normally right after empty dash completes.
	if !c.executeActorSkill(room, 101, 10000044, 0, 0, 1200, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto to be able to fire basic attack right after empty R dash ends")
	}
	for _, b := range bs.Bullets {
		delete(bs.Bullets, b.ID)
	}

	// 2. Space launched -> Naruto dies mid-flight -> 318301 explodes cleanly at Dest (m_blowUpVec) AND still deals initial 3.5x + periodic 0.5x vortex ticks while dead!
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 860, 500) // inside 144px vortex radius around (800, 500), outside 36px flight line hit
	bs.States[101].MP, bs.States[101].MaxMP = 100, 100
	bs.States[201].HP = 8000
	bs.ClearSlotCooldown(101, 0)
	_ = cap.drain()
	if !c.executeActorSkill(room, 101, 10000044, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Naruto Space windup to start")
	}
	time.Sleep(550 * time.Millisecond)
	c.processTick(room) // launches 318301 shuriken
	if len(bs.Bullets) != 1 {
		t.Fatalf("expected Space shuriken 318301 in flight after 500ms windup, got %d bullets", len(bs.Bullets))
	}

	// Kill Naruto after Space shuriken is launched!
	bs.States[101].Alive = false
	bs.States[101].HP = 0
	bs.States[101].RespawnAt = time.Now().UnixMilli() + 20000

	var allBlown, allExpired []uint32
	for i := 0; i < 12; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
		b, e := collectSceneBlownAndExpired(t, cap.drain())
		allBlown = append(allBlown, b...)
		allExpired = append(allExpired, e...)
	}
	hpAfterBurst := bs.States[201].HP
	if hpAfterBurst >= 8000 {
		t.Fatalf("expected launched Space shuriken to still deal 3.5x burst damage after Naruto died, got HP=%d", hpAfterBurst)
	}
	if len(allBlown) == 0 || len(allExpired) != 0 {
		t.Fatalf("expected Space shuriken reaching Dest to emit m_blowUpVec (not m_overVec) so animation disappears at zone, blown=%v expired=%v", allBlown, allExpired)
	}

	// Wait through remaining vortex ticks while Naruto stays dead.
	for i := 0; i < 40; i++ {
		time.Sleep(110 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hpAfterBurst {
		t.Fatalf("expected Space vortex 318304 periodic ticks to keep dealing damage while Naruto is dead (postBurst=%d, final=%d)",
			hpAfterBurst, bs.States[201].HP)
	}
}
