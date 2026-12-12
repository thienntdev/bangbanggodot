package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func setupThachSanhDispatchHarness(t *testing.T) (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *game.ThachSanhBehavior) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test-thachsanh",
	}

	r := roomMgr.CreateRoom("ThachSanh Dispatch", 1, 1, 1, 0, 101, nil)
	r.MapID = 12
	roomMgr.AddMember(r.ID, 201, nil, 2)
	roomMgr.SetMemberTank(r.ID, 101, 10000063)
	roomMgr.SetMemberTank(r.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(r.ID, 101, 10000063)
	roomMgr.InitMemberBehavior(r.ID, 201, 10000019)
	roomMgr.SetMemberPos(r.ID, 101, 500, 500)
	roomMgr.SetMemberPos(r.ID, 201, 700, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2336, 1, 10000063, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 700, 500)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2400, Bottom: 1800}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	r.Battle = bs

	beh := roomMgr.GetMemberBehavior(r.ID, 101, 10000063).(*game.ThachSanhBehavior)
	spCtx := &game.ActorContext{
		RoomID:  r.ID,
		ActorID: 101,
		TankID:  10000063,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000063),
		Bounds:  bs.MapBounds,
	}
	beh.OnSpawn(spCtx)
	c.dispatchActionResult(r, 101, 10000063, 0, beh.OnSpawnResult(spCtx))
	return c, roomMgr, r, bs, beh
}

func TestThachSanhDispatchRUnderStunMidMotionGetMemberPosAtAndResetE(t *testing.T) {
	c, rm, r, bs, beh := setupThachSanhDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Verify 367303 / BuffEffectBanActions (66: 357322) STILL block R (even though regular Stun 20001 allows R!)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 367303, InstID: 367303, DurationMS: 1000}, 201, now)
	if c.executeActorSkill(r, 101, 10000063, 10, 0, 800, 500, now) {
		t.Fatal("expected R to be blocked under stasis 367303")
	}
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 101, InstID: 367303}, 201, now)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 357322, InstID: 357322, DurationMS: 1000}, 201, now)
	if c.executeActorSkill(r, 101, 10000063, 10, 0, 800, 500, now) {
		t.Fatal("expected R to be blocked under BuffEffectBanActions (66)")
	}
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 101, InstID: 357322}, 201, now)

	// Stun 101 (20001 Aspect=-1), attach E slow (338202), keep non-CC mark (357312), and put E (slot 1) on 8s CD
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 20001, InstID: 20001, DurationMS: 3000}, 201, now)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 338202, InstID: 338202, DurationMS: 2000}, 201, now)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 357312, InstID: 357312, DurationMS: 5000}, 201, now)
	bs.SetSlotCooldownExact(101, 1, 8000, now)

	// Cast R (slot 10) right toward (800, 500) WHILE STUNNED
	if !c.executeActorSkill(r, 101, 10000063, 10, 0, 800, 500, now) {
		t.Fatal("expected Thach Sanh R (slot 10) to cast cleanly under Stun")
	}
	// Verify 500ms damage immunity from R (ImmuneMS + 338103) blocks incoming bullet
	hpPreImm := bs.States[101].HP
	bs.AddBullet(&game.BulletFlight{
		ID: 99, OwnerID: 201, Camp: 2, Template: 101, StartX: 700, StartY: 500, DestX: 500, DestY: 500,
		Speed: 1000, StartTime: now - 150, LifeMS: 500, Power: 400, School: "physical", DamageMult: 1.0,
	})
	bs.TickAt(now, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 700, Y: 500}})
	if bs.States[101].HP != hpPreImm {
		t.Fatalf("expected R 338103/ImmuneMS(500ms) to block incoming damage, lost %d HP", hpPreImm-bs.States[101].HP)
	}
	if bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatal("expected R to reset E (slot 1) server cooldown immediately")
	}
	if !bs.IsSlotOnCooldown(101, 10, time.Now().UnixMilli()) {
		t.Fatal("expected R (slot 10) to go on 8000ms server cooldown")
	}
	if bs.HasActiveEffect(101, game.BuffEffectStun, time.Now().UnixMilli()) || bs.HasBuffFromCaster(101, 338202, 201, time.Now().UnixMilli()) {
		t.Fatal("expected R CleanseCC to remove stun & slow")
	}
	if !bs.HasBuffFromCaster(101, 357312, 201, time.Now().UnixMilli()) {
		t.Fatal("expected R CleanseCC to preserve non-CC mark 357312")
	}
	if !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatal("expected IsMoveLocked=true immediately during R roll")
	}

	// Verify continuous live motion via GetMemberPosAt (not teleported to 764 at t=0!)
	t0 := time.Now().UnixMilli()
	x0, _ := rm.GetMemberPosAt(r.ID, 101, t0)
	xMid, _ := rm.GetMemberPosAt(r.ID, 101, t0+200)
	if x0 >= 760 || xMid <= x0 || xMid >= 764 {
		t.Fatalf("expected live GetMemberPosAt interpolation during 264px roll (not teleport), got x0=%d xMid=%d", x0, xMid)
	}

	// Wait for roll completion -> MoveType 5 & 338106 removed, final PosX=764
	deadline := time.Now().Add(700 * time.Millisecond)
	for time.Now().Before(deadline) {
		if !beh.IsMoveLocked(time.Now().UnixMilli()) && !bs.HasBuffFromCaster(101, 338106, 101, time.Now().UnixMilli()) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if beh.IsMoveLocked(time.Now().UnixMilli()) || bs.HasBuffFromCaster(101, 338106, 101, time.Now().UnixMilli()) {
		t.Fatal("expected roll end timer to unlock movement and remove 338106")
	}
	fx, fy := rm.GetMemberPos(r.ID, 101)
	if fx != 764 || fy != 500 {
		t.Fatalf("expected R roll endpoint (764,500), got (%d,%d)", fx, fy)
	}
}

func TestThachSanhDispatchSpacePierceStructureAndOnKillExtend(t *testing.T) {
	c, rm, r, bs, _ := setupThachSanhDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Injure 101 to verify 25% MaxHP heal on Space cast, add second enemy 202 + Turret 9003 in line at Y=500,
	// plus inner wall [990..1010] and behind-wall enemy 203 (1035) to verify 338311 pierces through walls!
	bs.States[101].HP = 1000
	rm.AddMember(r.ID, 202, nil, 2)
	rm.SetMemberTank(r.ID, 202, 10000019)
	rm.InitMemberBehavior(r.ID, 202, 10000019)
	rm.SetMemberPos(r.ID, 202, 820, 500)
	bs.AddMember(202, 5000, 2, 10000019, 820, 500)
	rm.AddMember(r.ID, 203, nil, 2)
	rm.SetMemberTank(r.ID, 203, 10000019)
	rm.InitMemberBehavior(r.ID, 203, 10000019)
	rm.SetMemberPos(r.ID, 203, 1035, 500)
	bs.AddMember(203, 5000, 2, 10000019, 1035, 500)
	bs.Walls = []game.WallRect{{Left: 990, Top: 450, Right: 1020, Bottom: 550}}
	bs.AddSummonedNPC(9003, 20004, 940, 500, 4000, 4000, 152, 100, 2, 0, "")
	bs.NPCs[9003].Type = 4

	// Put R on cooldown so OnKill during Space proves slot 10 reset
	bs.SetSlotCooldownExact(101, 10, 8000, now)

	if !c.executeActorSkill(r, 101, 10000063, 2, 0, 500, 500, now) {
		t.Fatal("expected Space (slot 2) to cast")
	}
	// Heal 25% of 2336 = 584 -> 1584 HP
	if bs.States[101].HP != 1584 {
		t.Fatalf("expected Space 25%% MaxHP heal (1000->1584), got %d", bs.States[101].HP)
	}

	// Fire 338311 via executeActorSkill(slot 0) along (500,500) -> (1052,500), piercing 201 -> 202 -> Turret 9003 -> wall -> 203!
	bs.States[201].HP = 300 // lethal kill on 201!
	if !c.executeActorSkill(r, 101, 10000063, 0, 0, 1052, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Space-enhanced basic 338311 to fire")
	}
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 700, Y: 500},
		202: {X: 820, Y: 500},
		203: {X: 1035, Y: 500},
	}
	hp202Pre := bs.States[202].HP
	hpTurPre := bs.NPCs[9003].HP
	tStart := time.Now().UnixMilli()
	for step := int64(20); step <= 600; step += 20 {
		for _, b := range bs.Bullets {
			b.StartTime -= 20
		}
		tk := bs.TickAt(tStart+step, positions)
		c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tk)
	}
	if bs.States[201].Alive {
		t.Fatal("expected first hit of 338311 to kill injured 201 (300 HP)")
	}
	if bs.States[203].HP >= 5000 {
		t.Fatalf("expected piercing 338311 ThroughWalls to pass [990..1020] and hit behind-wall 203, got HP=%d", bs.States[203].HP)
	}
	loss202 := hp202Pre - bs.States[202].HP
	lossTur := hpTurPre - bs.NPCs[9003].HP
	if loss202 < 315 || lossTur < 55 || lossTur > 105 || float64(lossTur) >= float64(loss202)*0.35 {
		t.Fatalf("expected decayed 338311 pierce onto 202 (>=315, got %d) and 0.25 structure dmg onto Turret 9003 (55..105, got %d)", loss202, lossTur)
	}

	// Verify OnKill during Space triggered: 338421 crit stack, 338405/338406 bloodlust buffs, and R (slot 10) CD cleared!
	tNow := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(101, 338421, 101, tNow) || !bs.HasBuffFromCaster(101, 338405, 101, tNow) || !bs.HasBuffFromCaster(101, 338406, 101, tNow) {
		t.Fatalf("expected Space OnKill to install 338421, 338405, 338406")
	}
	if bs.IsSlotOnCooldown(101, 10, tNow) {
		t.Fatal("expected Space OnKill to reset R (slot 10) cooldown on BattleState")
	}
}
