package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestJokerDispatch_SoulTearLiveMove_And_RCloneEarlyExplode(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("joker-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000071)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000071)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2000, 1, 10000071, 500, 500)
	bs.AddMember(202, 5000, 2, 10000019, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) Space (451301) hits enemy 202 at (650, 500)
	if !c.executeActorSkill(room, 101, 10000071, 2, 0, 650, 500, now) {
		t.Fatalf("expected Joker Space cast to succeed")
	}
	time.Sleep(300 * time.Millisecond)
	c.processTick(room)
	hpAfterSpaceHit := bs.States[202].HP
	if hpAfterSpaceHit >= 5000 {
		t.Fatalf("expected Joker Space direct hit to damage 202, got hp=%d", hpAfterSpaceHit)
	}

	// Wait past 500ms windup -> 451303 active, enemy stationary -> HP unchanged
	time.Sleep(560 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 451303, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Soul Tear buff 451303 after 500ms windup")
	}
	hpStationary := bs.States[202].HP
	if hpStationary != hpAfterSpaceHit {
		t.Fatalf("expected 0 Soul Tear ticks while stationary, got hp=%d want=%d", hpStationary, hpAfterSpaceHit)
	}

	// Move enemy 202 by 120px -> should trigger multiple 24px true damage ticks
	roomMgr.SetMemberPos(room.ID, 202, 770, 500)
	time.Sleep(300 * time.Millisecond)
	c.processTick(room)
	hpAfterMove := bs.States[202].HP
	if hpAfterMove >= hpStationary {
		t.Fatalf("expected Soul Tear distance ticks when enemy moved, got before=%d after=%d", hpStationary, hpAfterMove)
	}

	// 2) R (451401) blinks from (500,500) toward (800,500), leaves destructible NPC clone at (500,500)
	roomMgr.SetMemberPos(room.ID, 202, 550, 500) // within 144px of Joker's clone origin
	hpBeforeR := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000071, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Joker R cast to succeed")
	}
	if len(bs.NPCs) == 0 {
		t.Fatalf("expected Joker R to register a destructible clone NPC in BattleState")
	}
	var cloneID uint32
	for id, npc := range bs.NPCs {
		if npc.Template == 451401 && npc.OwnerID == 101 {
			cloneID = id
			break
		}
	}
	if cloneID == 0 {
		t.Fatalf("expected clone NPC with template 451401 and owner 101, got %+v", bs.NPCs)
	}
	// Simulate enemy killing clone early -> clone explodes immediately for 2.7x
	bs.NPCs[cloneID].HP = 0
	bs.NPCs[cloneID].Alive = false
	c.processTick(room)
	hpAfterEarlyExpl := bs.States[202].HP
	if hpAfterEarlyExpl >= hpBeforeR {
		t.Fatalf("expected early clone death to explode immediately and damage 202, got before=%d after=%d", hpBeforeR, hpAfterEarlyExpl)
	}

	// 3) R (451401) natural 2000ms expiry still explodes 451411 even if RemoveNPC runs right before Delayed
	bs.ClearSlotCooldown(101, 10)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 550, 500)
	if !c.executeActorSkill(room, 101, 10000071, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected second Joker R cast to succeed")
	}
	var cloneID2 uint32
	for id, npc := range bs.NPCs {
		if npc.Template == 451401 && npc.OwnerID == 101 {
			cloneID2 = id
			break
		}
	}
	if cloneID2 == 0 {
		t.Fatalf("expected second clone NPC in BattleState")
	}
	// Force RemoveNPC + OnTick before 2000ms Delayed fires (reproducing expiry race)
	bs.RemoveNPC(cloneID2)
	c.processTick(room)
	time.Sleep(2100 * time.Millisecond)
	if bs.States[202].HP >= hpAfterEarlyExpl {
		t.Fatalf("expected natural 2000ms R clone expiry to still explode 451411 after RemoveNPC, got before=%d after=%d", hpAfterEarlyExpl, bs.States[202].HP)
	}
}
