package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func findWireSwap(swaps []decodedWireSwap, slot uint8, skillID uint32) *decodedWireSwap {
	for i := range swaps {
		if swaps[i].SlotNo == slot && swaps[i].SkillID == skillID {
			return &swaps[i]
		}
	}
	return nil
}

func TestAquamanDispatchRealDamageEArmAndSpaceCharge(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	const (
		aqID    uint32 = 1101
		enemyID uint32 = 1102
	)
	broadcast.Register(aqID, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("aquaman-test", 1, 1, 1, 0, aqID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, aqID, 10000110)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, aqID, 10000110)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, aqID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(aqID, 6000, 1, 10000110, 500, 500)
	bs.SetMemberMP(aqID, 100, 100, 0, 0)
	bs.AddMember(enemyID, 8000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, aqID, 10000110)
	aq := beh.(*game.AquamanBehavior)
	spawnCtx := &game.ActorContext{ActorID: aqID, TankID: 10000110, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000110)}
	c.dispatchActionResult(room, aqID, 10000110, 0, aq.OnSpawnResult(spawnCtx))

	// 1. Cast E -> preserves 385121 (enhanced 3rd shot) AND applies 385202 dash buff
	if !c.executeActorSkill(room, aqID, 10000110, 1, 0, 900, 500, now) {
		t.Fatalf("expected Aquaman E cast")
	}
	if !bs.HasBuffFromCaster(aqID, 385121, aqID, now+10) || !bs.HasBuffFromCaster(aqID, 385202, aqID, now+10) {
		t.Fatalf("expected E to apply BOTH 385121 and 385202")
	}

	// 2. R1 -> R2 -> R3 combo (385401 -> 385411 -> 385421 -> 8s CD) via real executeActorSkill + wire 1579/1572
	cap.drain()
	enemyBefore := bs.States[enemyID].HP
	if !c.executeActorSkill(room, aqID, 10000110, 10, 0, 620, 500, now+20) {
		t.Fatalf("expected Aquaman R1 cast")
	}
	enemyAfter := bs.States[enemyID].HP
	if enemyAfter >= enemyBefore {
		t.Fatalf("expected real R1 HP loss on enemy, before=%d after=%d", enemyBefore, enemyAfter)
	}
	swaps, rCDs := collectWireSwapAndCD(t, cap.drain())
	var r1Swap *decodedWireSwap
	for i := range swaps {
		if swaps[i].SlotNo == 10 && swaps[i].SkillID == 385411 {
			r1Swap = &swaps[i]
		}
	}
	var r1CD *decodedWireCD
	for i := range rCDs {
		if rCDs[i].SlotNo == 10 && rCDs[i].SkillID == 385411 {
			r1CD = &rCDs[i]
		}
	}
	if r1Swap == nil || r1CD == nil {
		t.Fatalf("expected wire 1579/1572 R1->R2 (385411), got swaps=%+v cds=%+v", swaps, rCDs)
	}
	// Early R2 before 500ms gap must be rejected by server slot 10 cooldown
	if c.executeActorSkill(room, aqID, 10000110, 10, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R2 before 500ms gap to fail")
	}
	time.Sleep(550 * time.Millisecond)
	roomMgr.SetMemberPos(room.ID, aqID, 500, 500)
	if !c.executeActorSkill(room, aqID, 10000110, 10, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Aquaman R2 cast after 500ms")
	}
	swaps, rCDs = collectWireSwapAndCD(t, cap.drain())
	var r2Swap *decodedWireSwap
	for i := range swaps {
		if swaps[i].SlotNo == 10 && swaps[i].SkillID == 385421 {
			r2Swap = &swaps[i]
		}
	}
	var r2CD *decodedWireCD
	for i := range rCDs {
		if rCDs[i].SlotNo == 10 && rCDs[i].SkillID == 385421 {
			r2CD = &rCDs[i]
		}
	}
	if r2Swap == nil || r2CD == nil {
		t.Fatalf("expected wire 1579/1572 R2->R3 (385421), got swaps=%+v cds=%+v", swaps, rCDs)
	}
	time.Sleep(550 * time.Millisecond)
	roomMgr.SetMemberPos(room.ID, aqID, 500, 500)
	if !c.executeActorSkill(room, aqID, 10000110, 10, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Aquaman R3 cast after 500ms")
	}
	swaps, rCDs = collectWireSwapAndCD(t, cap.drain())
	var r3Swap *decodedWireSwap
	for i := range swaps {
		if swaps[i].SlotNo == 10 && swaps[i].SkillID == 385401 {
			r3Swap = &swaps[i]
		}
	}
	var r3CD *decodedWireCD
	for i := range rCDs {
		if rCDs[i].SlotNo == 10 && rCDs[i].SkillID == 385401 {
			r3CD = &rCDs[i]
		}
	}
	if r3Swap == nil || r3CD == nil || r3CD.EndTimeMS <= uint64(time.Now().UnixMilli()+5000) {
		t.Fatalf("expected wire 1579/1572 R3 revert -> 385401 + 8s CD, got swaps=%+v cds=%+v", swaps, rCDs)
	}
	if c.executeActorSkill(room, aqID, 10000110, 10, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R1 recast immediately after R3 to be blocked by 8s CD")
	}

	// 3. Space charge -> wire 1579 385321 750ms lockout, release via executeActorSkill keeps 15s CD & blocks recast; death reverts 385301 keeping CD
	roomMgr.SetMemberPos(room.ID, aqID, 500, 500)
	cap.drain()
	if !c.executeActorSkill(room, aqID, 10000110, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Aquaman Space charge start")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if sw := findWireSwap(swaps, 2, 385321); sw == nil || sw.EndTimeMS <= uint64(time.Now().UnixMilli()+400) {
		t.Fatalf("expected wire 1579 Space charge -> 385321 with 750ms lockout, got %+v", swaps)
	}
	if !aq.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected Aquaman move-locked during Space charge")
	}
	if bs.CanCastSlot(aqID, 2, time.Now().UnixMilli()+100) || c.executeActorSkill(room, aqID, 10000110, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space early release before 750ms to be blocked")
	}
	time.Sleep(800 * time.Millisecond)
	if !c.executeActorSkill(room, aqID, 10000110, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Aquaman Space release after 750ms via executeActorSkill")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterSpRel := time.Now().UnixMilli()
	if sw := findWireSwap(swaps, 2, 385301); sw == nil || sw.EndTimeMS <= uint64(afterSpRel+10000) {
		t.Fatalf("expected Space release wire 1579 revert -> 385301 preserving 15s CD, got %+v", swaps)
	}
	if !bs.IsSlotOnCooldown(aqID, 2, afterSpRel) || c.executeActorSkill(room, aqID, 10000110, 2, 0, 500, 500, afterSpRel+20) {
		t.Fatalf("expected Space recast immediately after release to be blocked by 15s CD")
	}

	// Re-arm and die during Space charge -> wire 1579 reverts to 385301 keeping 15s CD via dispatchActionResult
	bs.ClearSlotCooldown(aqID, 2)
	bs.SetMemberMP(aqID, 100, 100, 0, 0)
	if !c.executeActorSkill(room, aqID, 10000110, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Space charge start")
	}
	cap.drain()
	deathRes := aq.OnTakeDamage(&game.ActorContext{ActorID: aqID, TankID: 10000110, Camp: 1, PosX: 500, PosY: 500, Killed: true}, enemyID, 9999, false)
	if !deathRes.ClearImmune || len(deathRes.SkillStops) != 1 || deathRes.SkillStops[0].SkillID != 385301 {
		t.Fatalf("expected ClearImmune and SkillStop 385301 on death during Space charge, got %+v", deathRes)
	}
	c.dispatchActionResult(room, aqID, 10000110, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if sw := findWireSwap(swaps, 2, 385301); sw == nil || sw.EndTimeMS <= uint64(time.Now().UnixMilli()+10000) {
		t.Fatalf("expected death during Space charge wire 1579 -> 385301 preserving 15s CD, got %+v", swaps)
	}
}
