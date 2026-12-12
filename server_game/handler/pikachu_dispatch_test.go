package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestPikachuDispatch_5Marks10PctHPEDashContactSpaceAndR2Charges(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("pikachu-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000047)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000047)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2950, 1, 10000047, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 680, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000047, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000047, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000047),
		}))
	}

	// 1. E (321201): 150ms windup -> dashes 360px through 201 (680,500) -> mobile contact aura deals 1.85x HP loss + 2 marks + 321213!
	hp201PreE := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000047, 1, 0, 860, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Pikachu E to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreE {
		t.Fatalf("expected E contact aura to damage 201, HP stayed %d", bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[321122]; !ok {
		t.Fatalf("expected 2-stack mark 321122 on 201 after E contact")
	}

	// 2. R (321401) + 2 basic hits -> reaches 5th mark -> triggers 321111 stun + 10% MaxHP (600) damage!
	if !c.executeActorSkill(room, 101, 10000047, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Pikachu R1 to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[321123]; !ok {
		t.Fatalf("expected 3-stack mark 321123 on 201 after R hit")
	}

	// Basic hit 1 -> 4th mark (321124)
	bs.ClearSlotCooldown(101, 0)
	c.executeActorSkill(room, 101, 10000047, 0, 201, 680, 500, time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[321124]; !ok {
		t.Fatalf("expected 4-stack mark 321124 on 201")
	}

	// Basic hit 2 -> 5th mark -> stun 321111 + 600 extra damage!
	hp201Pre5th := bs.States[201].HP
	bs.ClearSlotCooldown(101, 0)
	c.executeActorSkill(room, 101, 10000047, 0, 201, 680, 500, time.Now().UnixMilli())
	for i := 0; i < 6; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[321111]; !ok {
		t.Fatalf("expected stun 321111 on 5th mark")
	}
	if hp201Pre5th-bs.States[201].HP < 600 {
		t.Fatalf("expected 5th mark to deal >=600 (10%% MaxHP) damage, lost %d", hp201Pre5th-bs.States[201].HP)
	}
}
