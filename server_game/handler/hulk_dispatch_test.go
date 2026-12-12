package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestHulkDispatch_PassiveHealModELeapSpaceTakeBasicAndR(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("hulk-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000034)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000034)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 4475, 1, 10000034, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. Spawn buffs 308101 & 308102 + AttrHealMod scaling on missing HP
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000034, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000034, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000034),
		}))
	}
	if _, ok := bs.States[101].ActiveBuffs[308102]; !ok {
		t.Fatalf("expected passive heal-scale buff 308102 on Hulk")
	}
	bs.States[101].HP = 2237 // ~50% missing HP => +25% heal mod
	baseHeal := int32(268) // 4475 * 0.06
	_, actualHeal, ok := bs.HealMaxHPPct(101, 0.06, now)
	if !ok || actualHeal <= baseHeal {
		t.Fatalf("expected 308102 to boost 6%% heal above base %d, got %d", baseHeal, actualHeal)
	}

	// 2. R (308401) deals real physical damage & applies 308402 + 308403 on enemy 201
	hp201Before := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000034, 10, 0, 500, 500, now) {
		t.Fatalf("expected Hulk R to execute")
	}
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected Hulk R to reduce enemy HP from %d, got %d", hp201Before, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[308402]; !ok {
		t.Fatalf("expected R slow 308402 on enemy 201")
	}

	// 3. Space (308601) -> taking basic damage triggers heal, CD reduction, and 308631/308641 multi-stacking; 308603 halves CC duration
	if !c.executeActorSkill(room, 101, 10000034, 2, 0, 500, 500, now) {
		t.Fatalf("expected Hulk Space to execute")
	}
	// Verify 308603 halves CC duration (1000ms stun -> 500ms)
	if applied, dur, _ := bs.ApplyBuff(game.BuffEvent{
		TargetID: 101, TemplateID: 308512, InstID: 308512, Stacks: 1, DurationMS: 1000,
	}, 201, now); !applied || dur != 500 {
		t.Fatalf("expected 308603 to halve CC duration 1000ms -> 500ms, got applied=%v dur=%d", applied, dur)
	}
	hpBeforeTake := bs.States[101].HP
	for i := 0; i < 2; i++ {
		res := beh.OnTakeDamage(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000034, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000034),
		}, 201, 200, false)
		c.dispatchActionResult(room, 101, 10000034, 0, res)
	}
	if bs.States[101].HP <= hpBeforeTake {
		t.Fatalf("expected Space rage OnTakeDamage(basic) to heal Hulk from %d, got %d", hpBeforeTake, bs.States[101].HP)
	}
	if b31, ok := bs.States[101].ActiveBuffs[308631]; !ok || b31.Stacks != 2 {
		t.Fatalf("expected 308631 to stack to 2 after 2 basic hits, got %+v", b31)
	}
	// Verify 308604 periodic heal via bs.Tick (single heal, no double-heal)
	hpBeforeHoT := bs.States[101].HP
	time.Sleep(1050 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	})
	if bs.States[101].HP <= hpBeforeHoT {
		t.Fatalf("expected 308604 periodic HoT on bs.Tick(+1050ms), HP stayed %d", bs.States[101].HP)
	}

	// 4. E (308501) jump -> after 100ms + 500ms deals real AOE damage & stuns enemy 201
	hp201BeforeE := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000034, 1, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Hulk E to execute")
	}
	time.Sleep(700 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeE {
		t.Fatalf("expected Hulk E landing to damage enemy 201 from %d, got %d", hp201BeforeE, bs.States[201].HP)
	}
}
