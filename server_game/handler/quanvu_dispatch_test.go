package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestQuanVuSpaceExecuteReducesCooldownTo1500MS(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("qv-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000056)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000056)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3325, 1, 0, 500, 500)
	bs.AddMember(202, 2000, 2, 0, 650, 500)
	bs.IntroUntil = 0
	// Put victim at 25% HP (<= 30% execute threshold) even with a huge 5000 shield
	st202 := bs.GetMemberState(202)
	st202.HP = 500
	st202.MaxHP = 2000
	st202.Shield = 5000
	room.Battle = bs

	nowMS := time.Now().UnixMilli()
	bs.StartTime = nowMS - 5000
	bs.SetSlotCooldown(101, 1, 5000, nowMS) // Put E on cooldown to verify Space execute also resets E
	ok := c.executeActorSkill(room, 101, 10000056, 2, 202, 650, 500, nowMS)
	if !ok {
		t.Fatalf("expected Quan Vu Space execute to succeed")
	}
	if bs.IsAlive(202) {
		t.Fatalf("expected 25%% HP enemy with shield to be executed by Quan Vu Space")
	}

	cds := bs.GetActiveCooldowns(101, nowMS)
	if eEnd, hasECD := cds[1]; hasECD && eEnd > nowMS {
		t.Fatalf("expected E cooldown reset to 0ms on Space execute, got remaining %dms", eEnd-nowMS)
	}
	spaceEnd, hasSpaceCD := cds[2]
	if !hasSpaceCD {
		t.Fatalf("expected Space cooldown (1500ms) active after execute reset")
	}
	rem := spaceEnd - nowMS
	if rem < 1400 || rem > 1600 {
		t.Fatalf("expected Space cooldown reduced to ~1500ms on execute kill, got %dms", rem)
	}
}
