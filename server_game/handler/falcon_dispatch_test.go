package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestFalconDispatch_SpaceMarkFalloff_And_EInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("falcon-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000104)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000104)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 600, 500)
	roomMgr.SetMemberPos(room.ID, 203, 740, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2520, 1, 10000104, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 600, 500)
	bs.AddMember(203, 10000, 2, 10000019, 740, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000104)
	fl := beh.(*game.FalconBehavior)
	spawnCtx := &game.ActorContext{ActorID: 101, TankID: 10000104, Camp: 1, Config: game.GetTankConfig(10000104)}
	fl.OnSpawn(spawnCtx)
	spawnRes := fl.OnSpawnResult(spawnCtx)
	c.dispatchActionResult(room, 101, 10000104, 0, spawnRes)

	// 1) R radar: NoDamage=true (202/203 lose 0 HP) and applies 379411/379412
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000104, 10, 0, 600, 500, now) {
		t.Fatalf("expected R radar cast")
	}
	if bs.States[202].HP != hp202Before {
		t.Fatalf("expected R radar to deal 0 damage, lost %d HP", hp202Before-bs.States[202].HP)
	}

	// 2) Space mark + basic hit triggers 400ms mine explosion with EdgeFalloff (202 at center > 203 at 140px)
	hitSpace := fl.OnBulletHit(&game.ActorContext{ActorID: 101, TankID: 10000104, Camp: 1, PosX: 500, PosY: 500, TargetX: 600, TargetY: 500}, 379301, 202)
	c.dispatchActionResult(room, 101, 10000104, 0, hitSpace)
	hitBasic := fl.OnBulletHit(&game.ActorContext{ActorID: 101, TankID: 10000104, Camp: 1, PosX: 500, PosY: 500, TargetX: 600, TargetY: 500}, 379100, 202)
	c.dispatchActionResult(room, 101, 10000104, 0, hitBasic)

	hp202PreMine := bs.States[202].HP
	hp203PreMine := bs.States[203].HP
	time.Sleep(480 * time.Millisecond)
	loss202 := hp202PreMine - bs.States[202].HP
	loss203 := hp203PreMine - bs.States[203].HP
	if loss202 <= 0 || loss203 <= 0 || loss203 >= loss202 {
		t.Fatalf("expected mine explosion center loss (%d) > edge loss (%d) > 0", loss202, loss203)
	}

	// 3) E dash interrupted by stun cancels 450ms enhanced shot swap
	if !c.executeActorSkill(room, 101, 10000104, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E cast")
	}
	ccRes := fl.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000104, Camp: 1, PosX: 500, PosY: 500, Controlled: true}, 202, 10, true)
	c.dispatchActionResult(room, 101, 10000104, 0, ccRes)
	time.Sleep(500 * time.Millisecond)
	shot := fl.OnUseSkill(&game.ActorContext{ActorID: 101, TankID: 10000104, Camp: 1, PosX: 500, PosY: 500}, 0, 0, 800, 500)
	if len(shot.Fires) != 1 || shot.Fires[0].Template != 379100 {
		t.Fatalf("expected basic shot 379100 after interrupted E, got %+v", shot.Fires)
	}
}
