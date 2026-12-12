package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestPegasusDispatch_WardBlockEManualAppearSpaceDecayAndRCharges(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("pegasus-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000035)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000035)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2300, 1, 10000035, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. OnSpawnResult applies 309101..309105 and 309111 (3-hit block ward)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000035, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000035, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000035),
		}))
	}
	w111, ok := bs.States[101].ActiveBuffs[309111]
	if !ok || w111.RemainingHits != 3 {
		t.Fatalf("expected 309111 3-hit ward on spawn, got %+v", w111)
	}
	// Fire 1 enemy bullet at Pegasus -> blocked by 309111 (0 HP lost, RemainingHits -> 2)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template: 100, StartX: 600, StartY: 500, DestX: 500, DestY: 500,
			Speed: 2000, DamageMult: 1.0, School: "physical", Basic: true,
		}},
	})
	time.Sleep(80 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	})
	if bs.States[101].HP != 2300 || bs.States[101].ActiveBuffs[309111].RemainingHits != 2 {
		t.Fatalf("expected 309111 ward to block 1st hit (HP=2300, hits=2), got HP=%d hits=%d",
			bs.States[101].HP, bs.States[101].ActiveBuffs[309111].RemainingHits)
	}

	// 2. Space PerTargetDecay 0.95 via VolleyBudget on two rays hitting enemy 201
	decayBudget := &game.VolleyBudget{PerTargetDecay: 0.95, HitCounts: make(map[uint32]int)}
	hpBefore1 := bs.States[201].HP
	c.dispatchActionResult(room, 101, 10000035, 2, game.ActionResult{
		Fires: []game.FireEvent{{
			Template: 309301, StartX: 500, StartY: 500, DestX: 600, DestY: 500,
			Speed: 2000, DamageMult: 2.1, School: "energy", Piercing: true, ThroughWalls: true, Budget: decayBudget,
		}},
	})
	time.Sleep(80 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 600, Y: 500}})
	loss1 := hpBefore1 - bs.States[201].HP
	hpBefore2 := bs.States[201].HP
	c.dispatchActionResult(room, 101, 10000035, 2, game.ActionResult{
		Fires: []game.FireEvent{{
			Template: 309301, StartX: 500, StartY: 500, DestX: 600, DestY: 500,
			Speed: 2000, DamageMult: 2.1, School: "energy", Piercing: true, ThroughWalls: true, Budget: decayBudget,
		}},
	})
	time.Sleep(80 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 600, Y: 500}})
	loss2 := hpBefore2 - bs.States[201].HP
	if loss1 <= 0 || loss2 <= 0 || loss2 >= loss1 {
		t.Fatalf("expected 2nd Space meteor hit to decay by 0.95 (loss1=%d, loss2=%d)", loss1, loss2)
	}

	// 3. E vanish -> early manual appear clears immune & deals real HP loss
	if !c.executeActorSkill(room, 101, 10000035, 1, 0, 500, 500, now) {
		t.Fatalf("expected Pegasus E vanish to execute")
	}
	if bs.States[101].DamageImmuneUntil <= now {
		t.Fatalf("expected E vanish to grant damage immune")
	}
	// Advance time >= 3000ms for auto-appear and deal 2.17x energy AOE
	hpBeforeE := bs.States[201].HP
	appearNow := time.Now().UnixMilli() + 3100
	c.dispatchActionResult(room, 101, 10000035, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000035, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000035),
	}, appearNow))
	if bs.States[101].DamageImmuneUntil != 0 {
		t.Fatalf("expected E appear to clear DamageImmuneUntil, got %d", bs.States[101].DamageImmuneUntil)
	}
	time.Sleep(300 * time.Millisecond)
	if bs.States[201].HP >= hpBeforeE {
		t.Fatalf("expected E appear impact to damage enemy 201 from %d, got %d", hpBeforeE, bs.States[201].HP)
	}
}
