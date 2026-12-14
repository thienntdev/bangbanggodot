package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestIronManDispatch_SpaceCancelPreservesCooldown_AndRExpiresAtRange(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	const (
		ironID  uint32 = 1201
		enemyID uint32 = 1202
	)
	broadcast.Register(ironID, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("ironman-dispatch", 1, 1, 1, 0, ironID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, ironID, 10000001)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, ironID, 10000001)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, ironID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 1250, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2400, Bottom: 2000}
	bs.AddMember(ironID, 2325, 1, 10000001, 500, 500)
	bs.AddMember(enemyID, 8000, 2, 10000019, 1250, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, ironID, 10000001).(*game.IronManBehavior)
	spawnCtx := &game.ActorContext{
		ActorID: ironID,
		TankID:  10000001,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000001),
	}
	c.dispatchActionResult(room, ironID, 10000001, 0, beh.OnSpawnResult(spawnCtx))
	cap.drain()

	// 1. Cast Space (363301) -> starts 20s cooldown on wire 1572; after 50ms windup enters channel & locks movement.
	if !c.executeActorSkill(room, ironID, 10000001, 2, 0, 800, 500, now) {
		t.Fatalf("expected Iron Man Space activation to succeed")
	}
	_, spCDs := collectWireSwapAndCD(t, cap.drain())
	if len(spCDs) != 1 || spCDs[0].SlotNo != 2 || spCDs[0].SkillID != 363301 || spCDs[0].EndTimeMS <= uint64(now+15000) {
		t.Fatalf("expected wire 1572 for Space 20s CD, got %+v", spCDs)
	}
	if !bs.IsSlotOnCooldown(ironID, 2, now+100) {
		t.Fatalf("expected slot 2 to be on cooldown immediately after Space cast")
	}
	time.Sleep(80 * time.Millisecond)
	if !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected Iron Man to be move-locked during Space channel")
	}

	// Clicking Space again before 1000ms must be rejected without modifying aim or cancelling.
	if c.executeActorSkill(room, ironID, 10000001, 2, 0, 500, 900, time.Now().UnixMilli()) {
		t.Fatalf("expected early Space click (<1s) to be rejected")
	}

	// Simulate OnTick >= chanUnlockMS (1s): unlocks 363601 while KEEPING server 20s cooldown.
	later := time.Now().UnixMilli() + 1050
	tickCtx := &game.ActorContext{
		ActorID: ironID,
		TankID:  10000001,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000001),
	}
	tickRes := beh.OnTick(tickCtx, later)
	if len(tickRes.SlotSwaps) != 1 || tickRes.SlotSwaps[0].SkillID != 363601 || !tickRes.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("expected Space +1s unlock swap to 363601 with KeepServerCooldown=true, got %+v", tickRes.SlotSwaps)
	}
	c.dispatchActionResult(room, ironID, 10000001, 0, tickRes)
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 363601 || swaps[0].EndTimeMS != 0 {
		t.Fatalf("expected wire 1579 swap to 363601 with EndTimeMS=0 on +1s unlock, got %+v", swaps)
	}
	cdMap := bs.GetActiveCooldowns(ironID, later)
	if cdMap[2] <= later+15000 {
		t.Fatalf("expected server slot 2 cooldown (~19s left) to survive 363601 swap, got %v (later=%d)", cdMap[2], later)
	}

	// 2. Press Space again (>= 1s) -> cancels channel, wire 1579 preserves remaining ~19s CD, prevents immediate recast.
	if !c.executeActorSkill(room, ironID, 10000001, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space cancel (363601) to succeed after 1s")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterCancel := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 363301 || swaps[0].EndTimeMS <= uint64(afterCancel+15000) {
		t.Fatalf("expected wire 1579 cancel revert -> 363301 preserving >15s CD, got %+v", swaps)
	}
	if beh.IsMoveLocked(afterCancel) {
		t.Fatalf("expected Iron Man move unlock after cancelling Space channel")
	}
	if !bs.IsSlotOnCooldown(ironID, 2, afterCancel) {
		t.Fatalf("expected slot 2 cooldown to remain active after Space cancel")
	}
	cdAfter := bs.GetActiveCooldowns(ironID, afterCancel)
	if cdAfter[2] <= afterCancel+15000 {
		t.Fatalf("expected ~19s remaining cooldown after cancel, got end=%d now=%d", cdAfter[2], afterCancel)
	}
	if c.executeActorSkill(room, ironID, 10000001, 2, 0, 800, 500, afterCancel+50) {
		t.Fatalf("expected Space recast immediately after cancel to be blocked by cooldown")
	}

	// 3. Cast R (363401) toward empty South air (+Y, no enemy or monster hit) -> stops at 600px, emits 1572 6s CD and m_overVec (no m_blowUpVec)!
	cap.drain()
	if !c.executeActorSkill(room, ironID, 10000001, 10, 0, 500, 1400, time.Now().UnixMilli()) {
		t.Fatalf("expected Iron Man R cast to succeed")
	}
	_, rCDs := collectWireSwapAndCD(t, cap.drain())
	if len(rCDs) != 1 || rCDs[0].SlotNo != 10 || rCDs[0].SkillID != 363401 || rCDs[0].EndTimeMS <= uint64(time.Now().UnixMilli()+4000) {
		t.Fatalf("expected wire 1572 for R 6s CD, got %+v", rCDs)
	}
	time.Sleep(150 * time.Millisecond)
	if !bs.HasActiveBullets() {
		t.Fatalf("expected Iron Man R bullet to be active in BattleState")
	}
	// Find the spawned bullet and verify destination is clamped to 600px (500, 1100) and OnlyEnemyAndMonsters+SkipStructures set
	var rBulletID uint32
	for id, b := range bs.Bullets {
		if b.Template == 363401 {
			rBulletID = id
			if b.DestX != 500 || b.DestY != 1100 || !b.OnlyEnemyAndMonsters || !b.SkipStructures {
				t.Fatalf("expected R bullet Dest=(500,1100) OnlyEnemyAndMonsters+SkipStructures, got %+v", b)
			}
		}
	}
	if rBulletID == 0 {
		t.Fatalf("expected spawned 363401 bullet in BattleState")
	}
	positions := map[uint32]*game.MemberPos{
		ironID:  {X: 500, Y: 500},
		enemyID: {X: 1250, Y: 500},
	}
	expTick := bs.TickAt(bs.Bullets[rBulletID].StartTime+bs.Bullets[rBulletID].LifeMS+50, positions)
	foundExpired := false
	for _, id := range expTick.ExpiredIDs {
		if id == rBulletID {
			foundExpired = true
			break
		}
	}
	if !foundExpired {
		t.Fatalf("expected missed Iron Man R bullet %d in ExpiredIDs (m_overVec), got %+v", rBulletID, expTick.ExpiredIDs)
	}
	cap.drain()
	c.broadcastTickResult(room, bs, []uint32{ironID}, expTick)
	blownWire, overWire := collectSceneBlownAndExpired(t, cap.drain())
	if len(blownWire) != 0 || len(overWire) != 1 || overWire[0] != rBulletID {
		t.Fatalf("expected msg 1564 m_overVec=[%d] and m_blowUpVec=[], got over=%v blown=%v", rBulletID, overWire, blownWire)
	}
	if bs.HasActiveBullets() {
		t.Fatalf("expected expired Iron Man R bullet to be removed from BattleState")
	}

	// 4. Cast R through an intervening crate + enemy turret toward enemy at (1020, 500): must pass through props/turret and hit enemy!
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*game.MapNPC)
	}
	bs.NPCs[9101] = &game.MapNPC{ID: 9101, Template: 1001, X: 700, Y: 500, HP: 100, MaxHP: 100, Camp: 0, Width: 72, Height: 72, Type: 1, Alive: true}
	bs.NPCs[9102] = &game.MapNPC{ID: 9102, Template: 1003, X: 850, Y: 500, HP: 2000, MaxHP: 2000, Camp: 2, Width: 72, Height: 72, Type: 4, Alive: true}
	roomMgr.SetMemberPos(room.ID, enemyID, 1020, 500)
	enemyBefore := bs.States[enemyID].HP
	now2 := time.Now().UnixMilli() + 7000
	if !c.executeActorSkill(room, ironID, 10000001, 10, 0, 1200, 500, now2) {
		t.Fatalf("expected second Iron Man R cast to succeed")
	}
	time.Sleep(150 * time.Millisecond)
	positions[enemyID] = &game.MemberPos{X: 1020, Y: 500}
	var r2Start int64
	for _, b := range bs.Bullets {
		if b.Template == 363401 {
			r2Start = b.StartTime
		}
	}
	if r2Start == 0 {
		t.Fatalf("expected second R bullet")
	}
	for tMS := r2Start + 20; tMS <= r2Start+1200; tMS += 20 {
		bs.TickAt(tMS, positions)
	}
	if bs.States[enemyID].HP >= enemyBefore {
		t.Fatalf("expected Iron Man R to pass crate/turret and damage enemy, before=%d after=%d", enemyBefore, bs.States[enemyID].HP)
	}
	if bs.NPCs[9101].HP != 100 || bs.NPCs[9102].HP != 2000 {
		t.Fatalf("expected crate and turret to take 0 R damage, got crate=%d turret=%d", bs.NPCs[9101].HP, bs.NPCs[9102].HP)
	}

	// 5. Space 4000ms channel timeout AND death revert 1579 -> 363301 while preserving remaining 20s Space CD!
	bs.ClearSlotCooldown(ironID, 2)
	cast2At := time.Now().UnixMilli()
	if !c.executeActorSkill(room, ironID, 10000001, 2, 0, 800, 500, cast2At) {
		t.Fatalf("expected 2nd Iron Man Space cast")
	}
	time.Sleep(80 * time.Millisecond)
	cap.drain()
	// First advance +1200ms (past 50ms windup + 1000ms lockout) to unlock early-cancel button 363601
	unlockTick := beh.OnTick(&game.ActorContext{
		ActorID: ironID, TankID: 10000001, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000001),
	}, cast2At+1200)
	c.dispatchActionResult(room, ironID, 10000001, 0, unlockTick)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 363601 {
		t.Fatalf("expected +1050ms unlock swap -> 363601 before timeout, got %+v", swaps)
	}
	endTick := beh.OnTick(&game.ActorContext{
		ActorID: ironID, TankID: 10000001, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000001),
	}, cast2At+4100)
	c.dispatchActionResult(room, ironID, 10000001, 0, endTick)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 363301 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+14000) {
		t.Fatalf("expected 4s Space timeout wire 1579 revert -> 363301 keeping >14s CD, got %+v", swaps)
	}

	// Re-arm and die while channeling Space -> wire 1579 reverts to 363301 preserving CD!
	bs.ClearSlotCooldown(ironID, 2)
	if !c.executeActorSkill(room, ironID, 10000001, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 3rd Iron Man Space cast")
	}
	time.Sleep(80 * time.Millisecond)
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{
		ActorID: ironID, TankID: 10000001, Camp: 1, PosX: 500, PosY: 500, Killed: true,
	}, enemyID, 9999, true)
	c.dispatchActionResult(room, ironID, 10000001, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 363301 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+15000) {
		t.Fatalf("expected death while channeling Space wire 1579 revert -> 363301 keeping >15s CD, got %+v", swaps)
	}
}
