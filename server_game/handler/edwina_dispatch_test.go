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
	cap := &captureSender{}
	broadcast.Register(101, cap)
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

	// 1) Space (341301): 25s CD on wire 1572; t=0 does NOT damage 202 yet; after 500ms windup deals 2.23x strip damage
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000066, 2, 0, 900, 500, now) {
		t.Fatalf("expected Edwina Space cast to succeed")
	}
	_, spCDs := collectWireSwapAndCD(t, cap.drain())
	if len(spCDs) != 1 || spCDs[0].SlotNo != 2 || spCDs[0].SkillID != 341301 || spCDs[0].EndTimeMS <= uint64(now+20000) {
		t.Fatalf("expected wire 1572 Space 25s CD, got %+v", spCDs)
	}
	if bs.States[202].HP != 3000 {
		t.Fatalf("expected Space NOT to damage 202 at t=0 during 500ms windup, got hp=%d", bs.States[202].HP)
	}
	time.Sleep(560 * time.Millisecond)
	if bs.States[202].HP >= 3000 {
		t.Fatalf("expected Space sword landing at +500ms to damage 202, got hp=%d", bs.States[202].HP)
	}

	// 2) E (341201 <-> 341221) toggle on/off (1000ms lockout enforced before cancel; 1000ms cooldown on exit + wire 1579/1572)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle on to succeed")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 341221 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+400) {
		t.Fatalf("expected wire 1579 swap to 341221 with 1s lockout, got %+v", swaps)
	}
	if !bs.HasBuffFromCaster(101, 341201, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E to apply 341201 aura buff")
	}
	if c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle off before 1000ms lockout to be rejected")
	}
	if !bs.HasBuffFromCaster(101, 341201, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina 341201 aura buff to remain active after rejected early toggle-off")
	}
	time.Sleep(1050 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle off after 1000ms lockout to succeed")
	}
	swaps, eCDs := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 341201 {
		t.Fatalf("expected wire 1579 revert -> 341201, got %+v", swaps)
	}
	if len(eCDs) != 1 || eCDs[0].SlotNo != 1 || eCDs[0].SkillID != 341201 || eCDs[0].EndTimeMS <= uint64(time.Now().UnixMilli()+400) {
		t.Fatalf("expected wire 1572 1s exit cooldown on slot 1, got %+v", eCDs)
	}
	if bs.HasBuffFromCaster(101, 341201, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle off to remove 341201 aura buff")
	}
	if !bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E toggle off to put slot 1 on 1000ms exit cooldown")
	}
	if c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Edwina E recast during 1s exit cooldown to be blocked")
	}

	// 2b) Low MP (<10 MP) OnTick auto-exit AND death both revert 1579 -> 341201 + 1s cooldown!
	bs.ClearSlotCooldown(101, 1)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	if !c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Edwina E toggle on")
	}
	eb := roomMgr.GetMemberBehavior(room.ID, 101, 10000066)
	cap.drain()
	lowMPTick := eb.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000066, Camp: 1, PosX: 500, PosY: 500, MP: 5, HasMP: true, Config: game.GetTankConfig(10000066),
	}, time.Now().UnixMilli()+600)
	c.dispatchActionResult(room, 101, 10000066, 0, lowMPTick)
	swaps, eCDs = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SkillID != 341201 || len(eCDs) != 1 || eCDs[0].SkillID != 341201 {
		t.Fatalf("expected <10 MP tick to revert 1579 -> 341201 + 1s CD, got swaps=%+v cds=%+v", swaps, eCDs)
	}
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000066, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 3rd Edwina E toggle on")
	}
	cap.drain()
	deathRes := eb.OnTakeDamage(&game.ActorContext{
		ActorID: 101, TankID: 10000066, Camp: 1, PosX: 500, PosY: 500, Killed: true, Config: game.GetTankConfig(10000066),
	}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000066, 0, deathRes)
	swaps, eCDs = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SkillID != 341201 || len(eCDs) != 1 || eCDs[0].SkillID != 341201 {
		t.Fatalf("expected death during E to revert 1579 -> 341201 + 1s CD, got swaps=%+v cds=%+v", swaps, eCDs)
	}

	// 3) R (341401) has iUseInStun=1: castable even while stunned (331211), grants 341401 projectile ward + wire 1572 10s CD
	rNow := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, rNow)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000066, 10, 0, 836, 500, rNow) {
		t.Fatalf("expected Edwina R (iUseInStun=1) to be castable while stunned")
	}
	_, rCDs := collectWireSwapAndCD(t, cap.drain())
	if len(rCDs) != 1 || rCDs[0].SlotNo != 10 || rCDs[0].SkillID != 341401 || rCDs[0].EndTimeMS <= uint64(rNow+7000) {
		t.Fatalf("expected wire 1572 R 10s CD, got %+v", rCDs)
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
