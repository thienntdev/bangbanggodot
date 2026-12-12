package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestEdwinaDispatch_RUseInStun_SpaceWindupAndField_AndEChannel(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("edwina-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000066)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000066)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4175, 1, 10000066, 500, 500)
	bs.States[101].MaxMP = 100
	bs.AddMember(202, 3000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs
	if eb := roomMgr.GetMemberBehavior(room.ID, 101, 10000066); eb != nil {
		if sb, ok := eb.(game.SpawnResultBehavior); ok {
			c.dispatchActionResult(room, 101, 10000066, 0, sb.OnSpawnResult(&game.ActorContext{
				RoomID: room.ID, ActorID: 101, TankID: 10000066, Camp: 1, PosX: 500, PosY: 500,
				Config: game.GetTankConfig(10000066),
			}))
		}
	}

	// 1) Space (341301): t=0 does NOT damage 202 yet; after 500ms windup deals 2.23x strip damage
	if !c.executeActorSkill(room, 101, 10000066, 2, 0, 900, 500, now) {
		t.Fatalf("expected Edwina Space cast to succeed")
	}
	if bs.States[202].HP != 3000 {
		t.Fatalf("expected Space NOT to damage 202 at t=0 during 500ms windup, got hp=%d", bs.States[202].HP)
	}
	time.Sleep(560 * time.Millisecond)
	if bs.States[202].HP >= 3000 {
		t.Fatalf("expected Space sword landing at +500ms to damage 202, got hp=%d", bs.States[202].HP)
	}

	// 2) E (341201) toggle on/off
	if !c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle on to succeed")
	}
	if !bs.HasBuffFromCaster(101, 341201, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E to apply 341201 aura buff")
	}
	if !c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle off to succeed")
	}
	if bs.HasBuffFromCaster(101, 341201, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle off to remove 341201 aura buff")
	}

	// 3) R (341401) has iUseInStun=1: castable even while stunned (331211), grants 341401 projectile ward
	rNow := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, rNow)
	if !c.executeActorSkill(room, 101, 10000066, 10, 0, 836, 500, rNow) {
		t.Fatalf("expected Edwina R (iUseInStun=1) to be castable while stunned")
	}
	if !bs.HasBuffFromCaster(101, 341401, 101, rNow) {
		t.Fatalf("expected Edwina R to apply 341401 shield/ward buff")
	}
	// R 341401 blocks projectiles only (NOT all AoE/damage immunity)
	hpBeforeAoE := bs.States[101].HP
	c.dispatchActionResult(room, 202, 10000019, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", Template: 301201, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
			Radius: 200, School: "energy", DamageMult: 1.0,
		}},
	})
	if bs.States[101].HP >= hpBeforeAoE {
		t.Fatalf("expected Edwina R (341401) to block projectiles only and still take AoE damage, hpBefore=%d hpAfter=%d", hpBeforeAoE, bs.States[101].HP)
	}
}
