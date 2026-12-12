package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestTimeHunterDispatch_PassiveCounterERewindSpacePullFalloffAndRWarp(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("timehunter-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000050)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000050)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 530, 500) // 30px (near center)
	roomMgr.SetMemberPos(room.ID, 202, 680, 500) // 180px (farther)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2800, 1, 10000050, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 530, 500)
	bs.AddMember(202, 6000, 2, 10000001, 680, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000050, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000050, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000050),
		}))
	}

	// 1. Space (325601): 200ms windup + pulses pull 202 inward toward (500,500) and deal more damage to closer 201 than farther 202.
	hp201PreSp := bs.States[201].HP
	hp202PreSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000050, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	loss201 := hp201PreSp - bs.States[201].HP
	loss202 := hp202PreSp - bs.States[202].HP
	if loss201 <= 0 || loss202 <= 0 || loss201 <= loss202 {
		t.Fatalf("expected closer 201 (%d loss) > farther 202 (%d loss) in Space vortex", loss201, loss202)
	}
	if x202, _ := roomMgr.GetMemberPosAt(room.ID, 202, time.Now().UnixMilli()); x202 >= 680 {
		t.Fatalf("expected Space vortex to pull 202 inward from X=680, got X=%d", x202)
	}

	// Interrupt Space channel with CC -> stops channel!
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 305402, InstID: 305402, Stacks: 1, DurationMS: 400}, 201, time.Now().UnixMilli())
	c.processTick(room)
	delete(bs.States[101].ActiveBuffs, 305402)

	// 2. R (325501) -> Warp (325701) blinks 101 to (800,500)
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected TimeHunter R to execute")
	}
	time.Sleep(320 * time.Millisecond) // wait for 300ms wormhole form lock (325503) to expire
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected TimeHunter R warp recast to execute")
	}
	for i := 0; i < 4; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX != 800 {
		t.Fatalf("expected R warp to blink 101 to X=800, got X=%d", curX)
	}
}
