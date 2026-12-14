package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func setupPhoenixDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("phoenix-test", 1, 1, 1, 0, 109, nil)
	roomMgr.SetMemberTank(room.ID, 109, 10000059)
	roomMgr.InitMemberBehavior(room.ID, 109, 10000059)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000019)

	roomMgr.SetMemberPos(room.ID, 109, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(109, 2450, 1, 10000059, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 109, 10000059).(*game.PhoenixBehavior)
	sp := beh.OnSpawnResult(&game.ActorContext{ActorID: 109, TankID: 10000059, Camp: 1, PosX: 500, PosY: 500})
	c.dispatchActionResult(room, 109, 10000059, 0, sp)
	return c, room, bs
}

func TestPhoenixDispatch_DashSweepProjBlock_AndPassiveBurnDoT(t *testing.T) {
	c, room, bs := setupPhoenixDispatchRoom(t)
	now := time.Now().UnixMilli()
	hp201Before := bs.States[201].HP

	// 1. Cast E (slot 1): must NOT deal t=0 damage; must deal real HP loss + burn when live GetMemberPosAt sweeps through 201
	if !c.executeActorSkill(room, 109, 10000059, 1, 0, 1100, 500, now) {
		t.Fatal("expected E cast")
	}
	if bs.States[201].HP != hp201Before {
		t.Fatalf("expected E NOT to damage 201 at t=0 before sweeping there, got %d -> %d", hp201Before, bs.States[201].HP)
	}
	if blk, _ := game.CheckProjectileBlockedLocked(bs.States[109], false, time.Now().UnixMilli()); !blk || game.IsSchoolImmuneLocked(bs.States[109], "energy", time.Now().UnixMilli()) {
		t.Fatal("expected E dash buff 334212 to block projectiles without granting full Energy AOE immunity")
	}
	// Enemy projectile fired at flying Phoenix must be blocked cleanly
	bs.AddBullet(&game.BulletFlight{
		ID: 551, OwnerID: 201, Camp: 2, Template: 311100,
		StartX: 700, StartY: 500, DestX: 400, DestY: 500,
		Speed: 800, StartTime: now, LifeMS: 1000, Power: 300, School: "energy",
	})
	positions := map[uint32]*game.MemberPos{
		109: {X: 540, Y: 500},
		201: {X: 700, Y: 500},
	}
	hp109Before := bs.States[109].HP
	bs.TickAt(now+200, positions)
	if bs.States[109].HP != hp109Before {
		t.Fatalf("expected 334212 to block enemy bullet (109 hp %d -> %d)", hp109Before, bs.States[109].HP)
	}
	// Meanwhile AOE Energy damage still hits at -50% via 334252
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 540, StartY: 500, Radius: 120, School: "energy", DamageMult: 1.0,
	}, positions, now+210)
	if bs.States[109].HP >= hp109Before {
		t.Fatal("expected non-projectile AOE to still damage Phoenix at 50% during E dash")
	}

	// Wait through E dash sweep (~980ms) while GetMemberPosAt interpolates Phoenix from (500,500) -> (932,500)
	time.Sleep(1050 * time.Millisecond)
	afterDash := time.Now().UnixMilli()
	hpAfterDashHit := bs.States[201].HP
	if hpAfterDashHit >= hp201Before {
		t.Fatalf("expected live GetMemberPosAt E dash sweep to hit 201 (hp %d -> %d)", hp201Before, hpAfterDashHit)
	}
	if !bs.HasBuffFromCaster(201, 334111, 109, afterDash) || !bs.HasBuffFromCaster(109, 334232, 109, afterDash) {
		t.Fatal("expected E dash hit to apply passive burn 334111 and unlock E2 334232")
	}
	// Tick passive burn 334111 through real TickAt
	bs.TickAt(afterDash+1100, positions)
	if bs.States[201].HP >= hpAfterDashHit {
		t.Fatalf("expected 334111 periodic burn DoT to reduce 201 HP further (%d -> %d)", hpAfterDashHit, bs.States[201].HP)
	}
}

func TestPhoenixDispatch_SpaceUseInStunCostShieldBreakAndNirvana(t *testing.T) {
	c, room, bs := setupPhoenixDispatchRoom(t)
	now := time.Now().UnixMilli()

	// 1. Stun Phoenix first -> Space (334031, iUseInStun=1) MUST still be castable!
	bs.ApplyBuff(game.BuffEvent{TargetID: 109, TemplateID: 333125, InstID: 333125, Stacks: 1, DurationMS: 1000}, 201, now)
	if !c.executeActorSkill(room, 109, 10000059, 2, 0, 500, 500, now) {
		t.Fatal("expected Phoenix Space (iUseInStun=1) to be castable while stunned")
	}
	// 50% MaxHP self cost (2450 -> 1225), 50% MaxHP shield (1225), Egg 334303 +250% armor
	if bs.States[109].HP != 1225 || bs.GetMemberShield(109) != 1225 {
		t.Fatalf("expected HP=1225 Shield=1225 on Space start, got HP=%d Shield=%d", bs.States[109].HP, bs.GetMemberShield(109))
	}

	// Put E and R on cooldown BEFORE breaking/testing, or test wave 5 full Nirvana!
	// Put E and R on cooldown AND inflict 334111 -30% Wound burn -> 5.0x Nirvana must STILL heal Phoenix to full 2450 HP!
	bs.SetSlotCooldownExact(109, 1, 5000, now)
	bs.SetSlotCooldownExact(109, 10, 7000, now)
	bs.ApplyBuff(game.BuffEvent{TargetID: 109, TemplateID: 334111, InstID: 334111, Stacks: 1, DurationMS: 3000}, 201, now)
	// Wait ~2.6s for 5 waves to complete Nirvana: full HP heal (2450), E/R reset, stun 201 with 0 damage at wave 5, and Egg shield 334304 cleared to 0!
	time.Sleep(2650 * time.Millisecond)
	afterEgg := time.Now().UnixMilli()
	if bs.States[109].HP != 2450 {
		t.Fatalf("expected wave 5 5.0x Nirvana heal to restore full 2450 HP through -30%% wound, got %d", bs.States[109].HP)
	}
	if bs.IsSlotOnCooldown(109, 1, afterEgg) || bs.IsSlotOnCooldown(109, 10, afterEgg) {
		t.Fatal("expected wave 5 Nirvana to reset E and R cooldowns")
	}
	if sh := bs.GetMemberShield(109); sh != 0 {
		t.Fatalf("expected completed Nirvana to clear 334304 shield to 0, got %d", sh)
	}
	if !bs.IsStunned(201, afterEgg) {
		t.Fatal("expected wave 5 Nirvana stun 334332 on nearby 201")
	}

	// 2. Second Space cast -> break shield 334304 early via enemy burst -> cancels Egg WITHOUT healing to full
	bs.ClearSlotCooldown(109, 2)
	now2 := time.Now().UnixMilli()
	c.executeActorSkill(room, 109, 10000059, 2, 0, 500, 500, now2)
	bs.SetHP(109, 1000)
	// Deal huge physical damage through ApplyAreaHit to break 334304 shield and trigger TakeDamage -> OnTakeDamage
	tr, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, Radius: 200, School: "physical", RawOverride: 8000,
	}, map[uint32]*game.MemberPos{109: {X: 500, Y: 500}, 201: {X: 700, Y: 500}}, now2+100)
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tr)
	if !bs.HasBuffFromCaster(109, 334321, 109, time.Now().UnixMilli()) {
		t.Fatal("expected broken 334304 shield to trigger Egg cancel fail buff 334321")
	}
	time.Sleep(2550 * time.Millisecond)
	if bs.States[109].HP >= 2450 {
		t.Fatalf("expected interrupted Egg NOT to heal Phoenix to full HP later, got %d", bs.States[109].HP)
	}
}
