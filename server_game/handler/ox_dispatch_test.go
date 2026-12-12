package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestOxDispatch_CryMarkScaling_EShieldConvert_AndSpaceInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("ox-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000103)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000103)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 600, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000103, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 600, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000103)
	ox := beh.(*game.OxBehavior)
	spawnRes := ox.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000103, Camp: 1})
	c.dispatchActionResult(room, 101, 10000103, 0, spawnRes)

	// 1) Space windup (1000ms) interrupted by stun -> cancels Space hit AND sets Space CD to 5000ms!
	// Also triggers Cry 1 on cast, applying 378503 to 202.
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000103, 2, 0, 900, 500, now) {
		t.Fatalf("expected Space cast")
	}
	hpAfterCry1 := bs.States[202].HP
	lossCry1 := hp202Before - hpAfterCry1
	if lossCry1 <= 0 {
		t.Fatalf("expected Cry 1 to damage 202")
	}
	// Stun Ox during Space windup
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 1000}, 202, time.Now().UnixMilli())
	oxCC := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000103, Camp: 1, Controlled: true}, 202, 0, true)
	c.dispatchActionResult(room, 101, 10000103, 0, oxCC)

	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpAfterCry1 {
		t.Fatalf("expected interrupted Space NOT to deal 3.57x damage")
	}
	if cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli()); cds[2] <= time.Now().UnixMilli() || cds[2] > time.Now().UnixMilli()+6000 {
		t.Fatalf("expected Space interrupt CD ~5000ms, got %v", cds[2]-time.Now().UnixMilli())
	}

	// 2) E (378201): 300ms windup -> 25% MaxHP shield (1000) + Cry 2 (scaled +15% by 378503 on 202!)
	// Damage Ox first so shield->HP conversion is observable
	bs.States[101].HP = 2000
	if !c.executeActorSkill(room, 101, 10000103, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E cast")
	}
	lossCry2 := hpAfterCry1 - bs.States[202].HP
	if lossCry2 <= lossCry1 {
		t.Fatalf("expected Cry 2 (+15%% from 378503) to deal more HP loss than Cry 1, got cry1=%d cry2=%d", lossCry1, lossCry2)
	}
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	if bs.States[101].Shield <= 0 {
		t.Fatalf("expected E 25%% MaxHP shield after 300ms windup, got %d", bs.States[101].Shield)
	}
	// Convert 1 tick (5% MaxHP = 200) -> shield drops by 200, HP rises by 200!
	shBefore := bs.States[101].Shield
	hpBeforeConv := bs.States[101].HP
	convRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000103, Camp: 1}, time.Now().UnixMilli()+900)
	c.dispatchActionResult(room, 101, 10000103, 0, convRes)
	if bs.States[101].Shield != shBefore-200 || bs.States[101].HP != hpBeforeConv+200 {
		t.Fatalf("expected shield-to-HP conversion of 200, shield=%d (was %d) HP=%d (was %d)",
			bs.States[101].Shield, shBefore, bs.States[101].HP, hpBeforeConv)
	}
}
