package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestAthenaDispatch_EShieldMPReward_SpaceDeathFloor_AndRLiveTarget(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("athena-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 202, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000085)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000085)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 600, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000085, 500, 500)
	bs.SetMemberMP(101, 60, 150, 0, 0)
	bs.AddMember(102, 2000, 1, 10000019, 600, 500)
	bs.States[102].HP = 500 // injured ally
	bs.AddMember(202, 5000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) E (359201) on ally 102: 50ms windup -> cleanses ally CC, grants 30% Athena MaxHP shield (900),
	// passive heals injured ally 102, and shield absorb grants Athena +15 MP per 3% (90 HP) absorbed!
	bs.ApplyBuff(game.BuffEvent{TargetID: 102, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 2000}, 202, now)
	if !c.executeActorSkill(room, 101, 10000085, 1, 102, 600, 500, now) {
		t.Fatalf("expected Athena E cast on ally 102")
	}
	time.Sleep(80 * time.Millisecond)
	c.processTick(room)
	if bs.HasBuffFromCaster(102, 331211, 202, time.Now().UnixMilli()) {
		t.Fatalf("expected Athena E to cleanse CC 331211 on ally 102")
	}
	if bs.States[102].Shield != 900 {
		t.Fatalf("expected 30%% Athena MaxHP shield (900) on ally 102, got %d", bs.States[102].Shield)
	}
	if bs.States[102].HP <= 500 {
		t.Fatalf("expected Athena passive to heal injured ally 102, got hp=%d", bs.States[102].HP)
	}
	// Hit ally 102's shield for 270 damage (= 3 steps of 90 HP -> +45 MP for Athena 101!)
	mpBefore := bs.States[101].MP
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape:       "circle",
		Template:    319201,
		StartX:      600,
		StartY:      500,
		DestX:       600,
		DestY:       500,
		Radius:      100,
		School:      "true",
		RawOverride: 270,
	}, map[uint32]*game.MemberPos{102: {X: 600, Y: 500}}, time.Now().UnixMilli())
	if bs.States[101].MP != mpBefore+45 {
		t.Fatalf("expected Athena MP to increase by +45 (3x15) on 270 shield absorb, got before=%d after=%d", mpBefore, bs.States[101].MP)
	}

	// 2) Space (359301) on ally 102: death floor keeps HP >= 1 under lethal damage
	if !c.executeActorSkill(room, 101, 10000085, 2, 102, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Athena Space cast on ally 102")
	}
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape:       "circle",
		Template:    319201,
		StartX:      600,
		StartY:      500,
		DestX:       600,
		DestY:       500,
		Radius:      100,
		School:      "true",
		RawOverride: 5000,
	}, map[uint32]*game.MemberPos{102: {X: 600, Y: 500}}, time.Now().UnixMilli())
	if !bs.States[102].Alive || bs.States[102].HP != 1 {
		t.Fatalf("expected Space 359301 death floor to keep ally 102 alive at HP=1, got alive=%v hp=%d", bs.States[102].Alive, bs.States[102].HP)
	}

	// 3) R (359401): costs 50 MP, acquires nearest enemy (202 at 700,500), enemy moves to (900,500) during 1000ms -> explodes at live pos (900,500)!
	bs.SetMemberMP(101, 100, 150, 0, 0)
	hpEnemyBefore := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000085, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Athena R cast")
	}
	if bs.States[202].HP != hpEnemyBefore {
		t.Fatalf("expected R NOT to damage at t=0")
	}
	// Move 202 away from cast pos (700,500) to (900,500)
	roomMgr.SetMemberPos(room.ID, 202, 900, 500)
	time.Sleep(1020 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpEnemyBefore {
		t.Fatalf("expected Athena R to explode at 202's live position (900,500) after 1000ms, hpBefore=%d hpAfter=%d", hpEnemyBefore, bs.States[202].HP)
	}
}
