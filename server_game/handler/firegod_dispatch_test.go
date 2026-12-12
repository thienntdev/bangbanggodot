package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestFireGodDispatch_SpaceStun96px_Falloff_And_EInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("firegod-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000105)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000105)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 560, 500) // 60px from 101 (<=96px -> stunned)
	roomMgr.SetMemberPos(room.ID, 203, 640, 500) // 140px from 101 (>96px -> NOT stunned, lower falloff dmg)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2800, 1, 10000105, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 560, 500)
	bs.AddMember(203, 10000, 2, 10000019, 640, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000105)
	fg := beh.(*game.FireGodBehavior)
	spawnCtx := &game.ActorContext{ActorID: 101, TankID: 10000105, Camp: 1, Config: game.GetTankConfig(10000105)}
	fg.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, 101, 10000105, 0, fg.OnSpawnResult(spawnCtx))

	// 1) Space cast: 2000ms later explodes at live pos -> 202 loses more HP than 203, 202 is stunned, 203 is not stunned
	hp202Before := bs.States[202].HP
	hp203Before := bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000105, 2, 0, 500, 500, now) {
		t.Fatalf("expected Space cast")
	}
	time.Sleep(2100 * time.Millisecond)
	loss202 := hp202Before - bs.States[202].HP
	loss203 := hp203Before - bs.States[203].HP
	if loss202 <= 0 || loss203 <= 0 || loss203 >= loss202 {
		t.Fatalf("expected Space EdgeFalloff loss202 (%d) > loss203 (%d) > 0", loss202, loss203)
	}
	checkNow := time.Now().UnixMilli()
	if !bs.IsStunned(202, checkNow) {
		t.Fatalf("expected 202 (60px <= 96px) to be stunned by Space")
	}
	if bs.IsStunned(203, checkNow) {
		t.Fatalf("expected 203 (140px > 96px) NOT to be stunned by Space")
	}

	// 2) E cast interrupted by CC during windup cancels jump & landing
	if !c.executeActorSkill(room, 101, 10000105, 1, 0, 800, 500, checkNow) {
		t.Fatalf("expected E cast")
	}
	ccRes := fg.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000105, Camp: 1, PosX: 500, PosY: 500, Controlled: true}, 202, 10, true)
	c.dispatchActionResult(room, 101, 10000105, 0, ccRes)
	time.Sleep(900 * time.Millisecond)
	px, py := roomMgr.GetMemberPos(room.ID, 101)
	if px != 500 || py != 500 {
		t.Fatalf("expected interrupted E not to move FireGod from (500,500), got (%d,%d)", px, py)
	}
}
