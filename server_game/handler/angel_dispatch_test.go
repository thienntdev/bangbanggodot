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

	// Holy E (slot 1) fires bounce bullet 336211
	if !c.executeActorSkill(room, 101, 10000061, 1, 201, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Angel Holy E to execute")
	}
	if len(bs.Bullets) != 1 {
		t.Fatalf("expected 1 Holy E bounce bullet, got %d", len(bs.Bullets))
	}

	// R (slot 10) switches to Fallen form and resets E cooldown
	if !c.executeActorSkill(room, 101, 10000061, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Angel R form switch to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[336401]; ok {
		t.Fatalf("expected Holy DR buff 336401 to be removed in Fallen form")
	}
}
