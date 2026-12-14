package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestAngelDispatch_FormSwitchAndHolyE(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("angel-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000061)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000061)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2500, 1, 10000061, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// OnSpawnResult applies Holy DR buff 336401
	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000061})
	c.dispatchActionResult(room, 101, 10000061, 0, sp)
	if _, ok := bs.States[101].ActiveBuffs[336401]; !ok {
		t.Fatalf("expected Holy DR buff 336401 on spawn")
	}

	// Holy Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000061, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Holy basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Holy Slot 0 on CD after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000061, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay Holy basic spam to fail")
	}
	bs.ClearSlotCooldown(101, 0)

	// Holy E (slot 1) fires bounce bullet 336211
	if !c.executeActorSkill(room, 101, 10000061, 1, 201, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Angel Holy E to execute")
	}
	if len(bs.Bullets) < 2 {
		t.Fatalf("expected Holy basic + Holy E bounce bullet, got %d", len(bs.Bullets))
	}

	// R (slot 10) switches to Fallen form and resets E cooldown; Fallen Slot 0 CD + Fallen E IsMoveLocked & CC interrupt
	if !c.executeActorSkill(room, 101, 10000061, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Angel R form switch to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[336401]; ok {
		t.Fatalf("expected Holy DR buff 336401 to be removed in Fallen form")
	}
	if !c.executeActorSkill(room, 101, 10000061, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fallen basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) || c.executeActorSkill(room, 101, 10000061, 0, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fallen Slot 0 CD to enforce basic interval")
	}
	if !c.executeActorSkill(room, 101, 10000061, 1, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fallen E windup to start")
	}
	if !beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected Angel IsMoveLocked=true during 500ms Fallen E windup")
	}
	ccRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000061, Controlled: true}, 201, 10, true)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != 336601 || beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli()+60) {
		t.Fatalf("expected CC to interrupt Fallen E windup (SkillStop 336601) and clear IsMoveLocked, got %+v", ccRes)
	}
}

func TestAngelDispatch_FormSwitchWirePreservesSpaceCDAndFallenDeathRevert(t *testing.T) {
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

	room := roomMgr.CreateRoom("angel-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000061)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000061)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2500, 1, 10000061, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000061, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000061, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000061),
	}))
	cap.drain()

	// 1. Cast Holy Space (336301) -> starts 25s CD on slot 2.
	if !c.executeActorSkill(room, 101, 10000061, 2, 0, 700, 500, now) {
		t.Fatalf("expected Angel Holy Space cast")
	}
	if cds := bs.GetActiveCooldowns(101, now); cds[2] <= now+15000 {
		t.Fatalf("expected Space 25s CD on slot 2, got %v", cds)
	}
	cap.drain()

	// 2. Holy Space applies 1000ms silence 336302 & sanctuaryPending (blocking R at +100ms). After 1050ms tick, R form switch succeeds and preserves ~23.9s Space CD!
	if c.executeActorSkill(room, 101, 10000061, 3, 0, 700, 500, now+100) {
		t.Fatalf("expected Angel R during 1000ms Holy Space silence 336302 to be blocked")
	}
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	if !c.executeActorSkill(room, 101, 10000061, 3, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Angel R form switch via slot 3 after 1000ms silence to succeed")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	var spSwap *decodedWireSwap
	for i := range swaps {
		if swaps[i].SlotNo == 2 && swaps[i].SkillID == 336701 {
			spSwap = &swaps[i]
		}
	}
	if spSwap == nil || spSwap.EndTimeMS <= uint64(time.Now().UnixMilli()+15000) {
		t.Fatalf("expected wire 1579 Fallen Space swap (336701) preserving >15s CD, got swaps=%+v", swaps)
	}
	if c.executeActorSkill(room, 101, 10000061, 2, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fallen Space recast while Space 25s CD active to be blocked")
	}

	// 3. Death in Fallen form reverts all 4 slots back to Holy preserving remaining Space & R cooldowns!
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000061, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 201, 9999, true)
	c.dispatchActionResult(room, 101, 10000061, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	var holySp, holyR *decodedWireSwap
	for i := range swaps {
		if swaps[i].SlotNo == 2 && swaps[i].SkillID == 336301 {
			holySp = &swaps[i]
		}
		if swaps[i].SlotNo == 10 && swaps[i].SkillID == 336101 {
			holyR = &swaps[i]
		}
	}
	if holySp == nil || holySp.EndTimeMS <= uint64(now+15000) || holyR == nil || holyR.EndTimeMS <= uint64(now+4000) {
		t.Fatalf("expected Fallen death to revert 1579 back to Holy keeping Space+R CDs, got swaps=%+v", swaps)
	}
}
