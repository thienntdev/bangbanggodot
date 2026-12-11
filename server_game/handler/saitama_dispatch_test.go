package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSaitamaUnstoppableBlocksForcedMovesInHandler(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("sai-cc-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2) // Chopper / Spider-Man enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000102)
	roomMgr.SetMemberTank(room.ID, 201, 10000046)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 4520, 1, 10000102, 500, 500)
	bs.AddMember(201, 3000, 2, 10000046, 650, 500)
	bs.IntroUntil = 0
	room.Battle = bs

	now := time.Now().UnixMilli()

	// Helper: enemy tries to displace Saitama (101) via MoveEvent (Chopper R / Spider-Man pull)
	tryEnemyMove := func() (int16, int16) {
		c.dispatchActionResult(room, 201, 10000046, 10, game.ActionResult{
			Moves: []game.MoveEvent{{
				TargetID: 101,
				DestX:    740,
				DestY:    500,
				Speed:    480,
				MoveType: 3,
			}},
		})
		return roomMgr.GetMemberPos(room.ID, 101)
	}

	// 1. During Serious Mode (377123 EffectType 54): displacement MUST be blocked.
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 377123, InstID: 377123, Stacks: 1, DurationMS: 3000}, 101, now)
	if x, y := tryEnemyMove(); x != 500 || y != 500 {
		t.Fatalf("expected Serious Mode (377123) to block enemy MoveEvent displacement, got (%d,%d)", x, y)
	}

	// 2. Remove 377123 and apply Space Charge (377321 EffectType 54): displacement MUST still be blocked.
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, InstID: 377123, Remove: true}, 101, now)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 377321, InstID: 377321, Stacks: 1, DurationMS: 3000}, 101, now)
	if x, y := tryEnemyMove(); x != 500 || y != 500 {
		t.Fatalf("expected Space Charge (377321) to block enemy MoveEvent displacement, got (%d,%d)", x, y)
	}

	// 3. Remove 377321 -> without Unstoppable, enemy MoveEvent moves target normally.
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, InstID: 377321, Remove: true}, 101, now)
	if x, y := tryEnemyMove(); x != 740 || y != 500 {
		t.Fatalf("expected normal enemy MoveEvent without Bá Thể to move target to (740,500), got (%d,%d)", x, y)
	}
}
