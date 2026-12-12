package game

import (
	"sync"
	"testing"
	"time"
)

func TestBattleDisconnectAndReconnectConcurrency(t *testing.T) {
	rm := NewRoomManager()
	humanID := uint32(101)
	botID := BotIDMin + 1

	room := rm.CreateRoom("rejoin-race", 2, 1, 4, 0, humanID, nil)
	rm.AddMember(room.ID, botID, nil, 2)
	rm.SetMemberPos(room.ID, humanID, 300, 300)
	rm.SetMemberPos(room.ID, botID, 450, 300)
	room.State = 1

	bs := NewBattleState(180000)
	bs.IntroUntil = 0
	bs.AddMember(humanID, 3000, 1, 10000001, 300, 300)
	bs.AddMember(botID, 3000, 2, 10000019, 450, 300)
	room.Battle = bs

	stop := make(chan struct{})
	var wg sync.WaitGroup

	// Goroutine A: battleTickLoop calling TickBots (holds bs.mu -> calls rm.NextBulletID & rm.SetMemberPos)
	wg.Add(1)
	go func() {
		defer wg.Done()
		now := bs.StartTime + 4000
		for i := 0; i < 300; i++ {
			select {
			case <-stop:
				return
			default:
			}
			hx, hy := rm.GetMemberPos(room.ID, humanID)
			bx, by := rm.GetMemberPos(room.ID, botID)
			positions := map[uint32]*MemberPos{
				humanID: {X: hx, Y: hy},
				botID:   {X: bx, Y: by},
			}
			bs.TickBots(positions, now+int64(i*50), func() uint32 {
				return rm.NextBulletID(room.ID)
			}, func(id uint32, x, y int16) {
				rm.SetMemberPos(room.ID, id, x, y)
			})
		}
	}()

	// Goroutine B: disconnect / reconnect churn
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 300; i++ {
			r, held := rm.MarkBattleDisconnected(humanID)
			if !held || r == nil {
				t.Errorf("MarkBattleDisconnected failed at iter %d: held=%v r=%v", i, held, r)
				close(stop)
				return
			}
			rejoined := rm.ReconnectBattleMember(humanID)
			if rejoined == nil || rejoined.ID != room.ID {
				t.Errorf("ReconnectBattleMember failed at iter %d: rejoined=%v", i, rejoined)
				close(stop)
				return
			}
		}
		close(stop)
	}()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("deadlock detected between TickBots and MarkBattleDisconnected/ReconnectBattleMember")
	}
}

func TestBattleDisconnectBehaviorPvPAndPvE(t *testing.T) {
	rm := NewRoomManager()

	// 1. PvP room holds slot during active battle and clears on reconnect
	pvp := rm.CreateRoom("pvp", 2, 1, 4, 0, 1001, nil)
	rm.AddMember(pvp.ID, BotIDMin+1, nil, 2)
	pvp.State = 1
	pvpBS := NewBattleState(120000)
	pvp.Battle = pvpBS

	gotRoom, held := rm.MarkBattleDisconnected(1001)
	if !held || gotRoom != pvp {
		t.Fatalf("PvP MarkBattleDisconnected = (%v, %v), want (%v, true)", gotRoom, held, pvp)
	}
	if rejoined := rm.ReconnectBattleMember(1001); rejoined != pvp {
		t.Fatalf("PvP ReconnectBattleMember = %v, want %v", rejoined, pvp)
	}

	// Finished battle cannot be held or rejoined
	pvpBS.ForceEnd(1)
	if _, heldFinished := rm.MarkBattleDisconnected(1001); heldFinished {
		t.Fatal("expected finished PvP battle not to hold disconnect")
	}
	if rejoinedFinished := rm.ReconnectBattleMember(1001); rejoinedFinished != nil {
		t.Fatalf("expected nil on finished battle reconnect, got %v", rejoinedFinished)
	}

	// 2. Solo PvE disconnects immediately delete the room
	soloPve := rm.CreateRoom("pve-solo", 4, 0, 30001, 0, 2001, nil)
	soloPve.State = 1
	soloPve.Battle = NewBattleState(120000)
	if r, heldSolo := rm.MarkBattleDisconnected(2001); heldSolo || r != nil {
		t.Fatalf("solo PvE MarkBattleDisconnected = (%v, %v), want (nil, false)", r, heldSolo)
	}
	if rm.GetRoom(soloPve.ID) != nil {
		t.Fatal("expected solo PvE room to be deleted on disconnect")
	}

	// 3. Co-op PvE holds slot if another online teammate remains
	coopPve := rm.CreateRoom("pve-coop", 4, 0, 30001, 0, 3001, nil)
	rm.AddMember(coopPve.ID, 3002, nil, 1)
	coopPve.State = 1
	coopPve.Battle = NewBattleState(120000)
	if r, heldCoop := rm.MarkBattleDisconnected(3001); !heldCoop || r != coopPve {
		t.Fatalf("coop PvE MarkBattleDisconnected = (%v, %v), want (%v, true)", r, heldCoop, coopPve)
	}
	if rejoinedCoop := rm.ReconnectBattleMember(3001); rejoinedCoop != coopPve {
		t.Fatalf("coop PvE ReconnectBattleMember = %v, want %v", rejoinedCoop, coopPve)
	}
}
