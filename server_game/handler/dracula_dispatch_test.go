package handler

import (
	"math"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func setupDraculaDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState, *captureSender) {
	t.Helper()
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

	room := roomMgr.CreateRoom("dracula-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000057)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000048)

	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000057)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000048)

	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 540, 500)
	roomMgr.SetMemberPos(room.ID, 202, 620, 500)
	roomMgr.SetMemberPos(room.ID, 203, 560, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2425, 1, 10000057, 500, 500)
	bs.AddMember(102, 3000, 1, 10000019, 540, 500)
	bs.AddMember(202, 3000, 2, 10000019, 620, 500)
	bs.AddMember(203, 3000, 2, 10000048, 560, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000057, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000057, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000057),
	}))
	cap.drain()
	return c, room, bs, cap
}

func hasSkillStopWire(frames [][]byte, casterID, skillID uint32) bool {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != 1583 {
			continue
		}
		r := protocol.NewReader(body)
		cid, _ := r.GetU32()
		sid, _ := r.GetU32()
		if cid == casterID && sid == skillID {
			return true
		}
	}
	return false
}

func TestDraculaDispatch_EBatLockoutCancelPreserves8sCDAndDeathRevert(t *testing.T) {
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

	room := roomMgr.CreateRoom("dracula-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000057)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000057)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000057, 500, 500)
	bs.AddMember(202, 5000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000057, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000057, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000057),
	}))
	cap.drain()

	// 1. Activate E (332201) -> server slot 1 gets 8000ms CD, wire 1579 swaps slot 1 to 332221 with ~500ms lockout.
	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 500, 500, now) {
		t.Fatalf("expected Dracula E bat activation to succeed")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 332221 || swaps[0].EndTimeMS > uint64(now+1500) {
		t.Fatalf("expected wire 1579 swap to 332221 with 500ms lockout, got %+v (now=%d)", swaps, now)
	}
	if cds := bs.GetActiveCooldowns(101, now); cds[1] <= now+6000 {
		t.Fatalf("expected server slot 1 8s cooldown immediately on activation, got %v", cds)
	}

	// Early cancel before 500ms must be rejected.
	if c.executeActorSkill(room, 101, 10000057, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Dracula E cancel before 500ms lockout to be rejected")
	}

	// 2. Wait 550ms -> cancel succeeds, wire 1579 reverts to 332201 keeping ~7.4s server CD, and recast is blocked.
	time.Sleep(550 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Dracula E cancel after 500ms to succeed")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterCancel := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 332201 || swaps[0].EndTimeMS <= uint64(afterCancel+5000) {
		t.Fatalf("expected wire 1579 revert to 332201 preserving >5s CD, got %+v", swaps)
	}
	if cds := bs.GetActiveCooldowns(101, afterCancel); cds[1] <= afterCancel+5000 {
		t.Fatalf("expected server slot 1 ~7.4s cooldown to survive cancel, got %v", cds)
	}
	if c.executeActorSkill(room, 101, 10000057, 1, 0, 500, 500, afterCancel+10) {
		t.Fatalf("expected E recast immediately after cancel to be blocked by cooldown")
	}

	// 3. Re-enter bat form, die via lethal hit -> wire 1579 reverts slot 1 to 332201 preserving ~7.5s CD.
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Dracula E activation")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{
		ActorID: 101, TankID: 10000057, Camp: 1, PosX: 500, PosY: 500, Killed: true,
	}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000057, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterDeath := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 1 || swaps[0].SkillID != 332201 || swaps[0].EndTimeMS <= uint64(afterDeath+5000) {
		t.Fatalf("expected death during bat form to revert 1579 -> 332201 preserving remaining CD, got %+v", swaps)
	}
}

func TestDraculaDispatch_EPhysicalImmuneBasicBlockLiveBatHomingAndDotHoT(t *testing.T) {
	c, room, bs, cap := setupDraculaDispatchRoom(t)
	now := time.Now().UnixMilli()

	// Place static wall between Dracula (500,500) and enemy 202 (620,500); stealth enemy 203 (560,500)
	bs.MoveWalls = []game.WallRect{{Left: 580, Top: 420, Right: 600, Bottom: 580}}
	bs.Walls = bs.MoveWalls
	bs.ApplyBuff(game.BuffEvent{TargetID: 203, TemplateID: 322201, InstID: 322201, DurationMS: 5000}, 203, now)
	bs.SetHP(101, 1212) // ~50% HP -> ~100% skill vamp

	// Move 202 temporarily at 720 (out of 120px E initial AoE, inside 360px bat range)
	room.Battle.SetSlotCooldownExact(101, 1, 0, now)
	c.roomMgr.SetMemberPos(room.ID, 202, 720, 500)
	c.roomMgr.SetMemberPos(room.ID, 203, 560, 500)
	// Motion on Dracula from (500,500) -> (540,500) to verify live GetMemberPosAt in Wave 1
	c.roomMgr.SetMemberMotion(room.ID, 101, 500, 500, 540, 500, now, 300)

	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 500, 500, now) {
		t.Fatal("expected E bat cast to succeed")
	}

	// Verify 332205 blocks physical AoE, 332206 blocks basic projectile, but energy AoE damages Dracula
	hpBeforeDef := bs.States[101].HP
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		AreaHits: []game.AreaHitEvent{
			{Shape: "circle", StartX: 500, StartY: 500, Radius: 200, School: "physical", RawOverride: 500},
		},
	})
	if bs.States[101].HP != hpBeforeDef {
		t.Fatalf("expected 332205 physical immunity to block physical AoE (%d -> %d)", hpBeforeDef, bs.States[101].HP)
	}
	c.dispatchActionResult(room, 202, 10000019, 0, game.ActionResult{
		Fires: []game.FireEvent{{Template: 300100, StartX: 540, StartY: 500, DestX: 500, DestY: 500, Speed: 600, DamageMult: 1.0, School: "physical", Basic: true}},
	})
	trBlk := bs.TickAt(time.Now().UnixMilli()+150, map[uint32]*game.MemberPos{
		101: {X: 520, Y: 500}, 102: {X: 100, Y: 100}, 202: {X: 720, Y: 500}, 203: {X: 560, Y: 500},
	})
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), trBlk)
	if len(trBlk.ProjectileBlocks) != 1 || bs.States[101].HP != hpBeforeDef {
		t.Fatalf("expected 332206 to block basic projectile, blocks=%d hp=%d", len(trBlk.ProjectileBlocks), bs.States[101].HP)
	}
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		AreaHits: []game.AreaHitEvent{
			{Shape: "circle", StartX: 520, StartY: 500, Radius: 200, School: "energy", RawOverride: 400},
		},
	})
	if bs.States[101].HP >= hpBeforeDef {
		t.Fatalf("expected energy AoE to damage Dracula during E bat form (%d -> %d)", hpBeforeDef, bs.States[101].HP)
	}

	// Wait 550ms -> Wave 1 fires homing bat 332211 from live (540,500) skipping stealth 203, hitting 202 through wall
	cap.drain()
	hp101PreBat := bs.States[101].HP
	hp202PreBat := bs.States[202].HP
	time.Sleep(560 * time.Millisecond)
	hitTime := time.Now().UnixMilli()
	pos := map[uint32]*game.MemberPos{
		101: {X: 540, Y: 500}, 102: {X: 540, Y: 500}, 202: {X: 720, Y: 500}, 203: {X: 560, Y: 500},
	}
	hitDispatched := false
	for dt := int64(50); dt <= 500; dt += 50 {
		tr := bs.TickAt(hitTime+dt, pos)
		c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tr)
		for _, bh := range tr.BulletHits {
			if bh.Template == 332211 && bh.TargetID == 202 {
				hitDispatched = true
			}
		}
		if hitDispatched {
			break
		}
	}
	if !hitDispatched || bs.States[202].HP >= hp202PreBat || bs.States[101].HP <= hp101PreBat {
		t.Fatalf("expected Wave 1 bat 332211 ThroughWalls to hit 202 and dynamic vamp heal 101: hit=%v 202hp=%d->%d 101hp=%d->%d",
			hitDispatched, hp202PreBat, bs.States[202].HP, hp101PreBat, bs.States[101].HP)
	}
	checkNow := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(202, 332111, 101, checkNow) || !bs.HasBuffFromCaster(101, 332112, 101, checkNow) {
		t.Fatalf("expected bat hit HPLoss to apply 332111 DoT on 202 and 332112 HoT on 101")
	}

	// Verify 332111 true DoT & 332112 HoT tick on BattleState
	hp202PreDot := bs.States[202].HP
	hp101PreHot := bs.States[101].HP
	bs.TickAt(checkNow+1100, pos)
	if bs.States[202].HP >= hp202PreDot || bs.States[101].HP <= hp101PreHot {
		t.Fatalf("expected 1%% MaxHP DoT/HoT tick at +1.1s: 202 %d->%d, 101 %d->%d",
			hp202PreDot, bs.States[202].HP, hp101PreHot, bs.States[101].HP)
	}

	// Kill Dracula cleanly to stop remaining bat waves
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000057)
	beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000057, Camp: 1, PosX: 540, PosY: 500, Killed: true}, 202, 9999, true)
}

func TestDraculaDispatch_SpaceLiveSwapAthenaFloorAndPushSilenceInterrupt(t *testing.T) {
	c, room, bs, cap := setupDraculaDispatchRoom(t)
	now := time.Now().UnixMilli()

	// 1. Cast Space (slot 2) on 202 -> locked during windup, then interrupted by Knockback (MoveType 1)
	if !c.executeActorSkill(room, 101, 10000057, 2, 202, 620, 500, now) {
		t.Fatal("expected Space ritual cast to succeed")
	}
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000057)
	if !beh.(game.MoveLockable).IsMoveLocked(now+100) || bs.CanMove(101, now+100) || bs.CanMove(202, now+100) {
		t.Fatal("expected Dracula and target 202 to be immobilized during Space windup")
	}
	cap.drain()
	// Enemy push displacement interrupts ritual -> SkillStop 332301 & 6000ms CD
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		Moves: []game.MoveEvent{{TargetID: 101, DestX: 420, DestY: 500, Speed: 700, MoveType: 1}},
	})
	frames := cap.drain()
	if !hasSkillStopWire(frames, 101, 332301) {
		t.Fatal("expected enemy MoveType=1 push to broadcast SkillStop 332301")
	}
	if cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli()); cds[2] > time.Now().UnixMilli()+7000 {
		t.Fatalf("expected 6000ms break cooldown on slot 2, got %v", cds)
	}
	if !bs.CanMove(101, time.Now().UnixMilli()) || !bs.CanMove(202, time.Now().UnixMilli()) {
		t.Fatal("expected move lock cleared on both 101 and 202 after Space interrupt")
	}

	// 2. Enemy silence/ban (334411 ValB=30) also interrupts Space via handler_battle without waiting 1.5s
	bs.ClearSlotCooldown(101, 2)
	nowSil := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000057, 2, 202, 620, 500, nowSil) {
		t.Fatal("expected Space ritual cast for silence interrupt test to succeed")
	}
	cap.drain()
	c.dispatchActionResult(room, 202, 10000059, 10, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 334411, Stacks: 1, DurationMS: 1500}},
	})
	if !hasSkillStopWire(cap.drain(), 101, 332301) || !bs.CanMove(101, time.Now().UnixMilli()) {
		t.Fatal("expected enemy 334411 ban/silence buff to interrupt Space with SkillStop 332301 and unlock movement")
	}
	bs.Cleanse(101, time.Now().UnixMilli())

	// 3. Re-cast Space on enemy 202 with Athena 359301 death-prevention floor (1 HP) while Dracula is LOWER HP% (20% vs 80%)
	// -> Swap drops enemy to 600 (swapLoss = 1800) and MinSwapOffset=1800 subtracts from 3.58x physical dmg (0 extra loss -> stays 600);
	// then test 1 HP swap against low-MaxHP enemy so Athena 359301 literally clamps floor at 1 HP!
	bs.ClearSlotCooldown(101, 2)
	now2 := time.Now().UnixMilli()
	c.roomMgr.SetMemberPos(room.ID, 101, 420, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 560, 500)
	bs.SetHP(101, 485)  // 20% of 2425
	bs.SetHP(202, 2400) // 80% of 3000
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 359301, InstID: 359301, DurationMS: 3000}, 202, now2)
	if !c.executeActorSkill(room, 101, 10000057, 2, 202, 560, 500, now2) {
		t.Fatal("expected Space ritual cast against Athena-floor enemy 202 to succeed")
	}
	time.Sleep(1580 * time.Millisecond)
	if bs.States[101].HP < 1900 {
		t.Fatalf("expected Dracula HP to rise to ~80%% (~1940), got %d", bs.States[101].HP)
	}
	if bs.States[202].HP != 600 {
		t.Fatalf("expected swapLoss=1800 MinSwapOffset to leave enemy 202 at 600 HP with 0 extra 3.58x loss, got %d", bs.States[202].HP)
	}
	// Verify Athena 359301 1-HP floor when swap candidate rounds to 0 (1/2425 * 500 = 0.2 -> 0)
	bs.ClearSlotCooldown(101, 2)
	bs.States[202].MaxHP = 500
	bs.SetHP(202, 400)
	bs.SetHP(101, 1)
	nowFloor := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 359301, InstID: 359301, DurationMS: 3000}, 202, nowFloor)
	if !c.executeActorSkill(room, 101, 10000057, 2, 202, 560, 500, nowFloor) {
		t.Fatal("expected Space ritual cast for 359301 1-HP floor test to succeed")
	}
	time.Sleep(1580 * time.Millisecond)
	if bs.States[202].HP != 1 {
		t.Fatalf("expected Athena 359301 to clamp enemy 202 swap + 3.58x at 1 HP, got %d", bs.States[202].HP)
	}
	bs.States[202].MaxHP = 3000

	// 4. Re-cast Space on enemy 202 without floor while Dracula is higher HP% (90% vs 80%) -> 3.58x physical dmg + 332111 DoT
	bs.Cleanse(202, time.Now().UnixMilli())
	bs.ClearSlotCooldown(101, 2)
	now3 := time.Now().UnixMilli()
	bs.SetHP(101, 2183)
	bs.SetHP(202, 2400)
	if !c.executeActorSkill(room, 101, 10000057, 2, 202, 560, 500, now3) {
		t.Fatal("expected unfloored Space ritual cast on 202 to succeed")
	}
	time.Sleep(1580 * time.Millisecond)
	if bs.States[101].HP < 2183 || bs.States[202].HP >= 2400 || !bs.HasBuffFromCaster(202, 332111, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Space 3.58x damage + 332111 DoT without floor, got 101=%d 202=%d dot=%v",
			bs.States[101].HP, bs.States[202].HP, bs.HasBuffFromCaster(202, 332111, 101, time.Now().UnixMilli()))
	}

	// 5. Re-cast Space on ally 102 (Dracula 20% HP <-> Ally 100% HP) -> ally drops cleanly without damage
	bs.ClearSlotCooldown(101, 2)
	bs.SetHP(101, 485)
	bs.SetHP(102, 3000)
	now4 := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000057, 2, 102, 540, 500, now4) {
		t.Fatal("expected Space ritual cast on ally 102 to succeed")
	}
	time.Sleep(1580 * time.Millisecond)
	if bs.States[101].HP < 2400 || bs.States[102].HP > 650 {
		t.Fatalf("expected ally HP ratio swap (101 ~2425, 102 ~600), got 101=%d 102=%d", bs.States[101].HP, bs.States[102].HP)
	}
}

func TestDraculaDispatch_RStatLoanBreakTrailImmediateDeathAndCooldown(t *testing.T) {
	c, room, bs, _ := setupDraculaDispatchRoom(t)
	now := time.Now().UnixMilli()
	baseSelfAtk := bs.GetEffectivePhysAttack(101, now)
	baseTgtAtk := bs.GetEffectivePhysAttack(202, now)

	// 1. Cast R (slot 10) on 202 -> Space blocked during link, 5000ms cast CD active
	if !c.executeActorSkill(room, 101, 10000057, 10, 202, 620, 500, now) {
		t.Fatal("expected R link cast to succeed")
	}
	if bs.CanCastSlot(101, 2, now+100) {
		t.Fatal("expected 332402 to block Space during active R link")
	}

	// Wait 1080ms for Tick 1 -> stat loan (+10% ATK/Armor) + 1.0x hit + 332111/332112
	time.Sleep(1080 * time.Millisecond)
	afterTick1 := time.Now().UnixMilli()
	if math.Abs((bs.GetEffectivePhysAttack(101, afterTick1)-baseSelfAtk)-baseTgtAtk*0.10) > 0.1 {
		t.Fatalf("expected +10%% target ATK loan on Dracula, got %v vs base %v", bs.GetEffectivePhysAttack(101, afterTick1), baseSelfAtk)
	}
	if bs.States[202].HP >= 3000 {
		t.Fatalf("expected R Tick 1 to damage 202, got HP=%d", bs.States[202].HP)
	}

	// Move 202 outside 360px tether -> 50ms link step breaks link with 6000ms CD and 1.5s trailing loan
	c.roomMgr.SetMemberPos(room.ID, 202, 1200, 500)
	time.Sleep(120 * time.Millisecond)
	afterBreak := time.Now().UnixMilli()
	if !bs.CanCastSlot(101, 2, afterBreak) {
		t.Fatal("expected 332402 removed and Space unlocked after tether break")
	}
	if math.Abs((bs.GetEffectivePhysAttack(101, afterBreak)-baseSelfAtk)-baseTgtAtk*0.10) > 0.1 {
		t.Fatal("expected 1.5s trailing stat loan to remain active right after distance break")
	}

	// 2. Re-link 202 and kill 202 -> OnTargetDeath immediately removes loan buffs (0 trailing loan) & sets 6000ms CD
	bs.ClearSlotCooldown(101, 10)
	c.roomMgr.SetMemberPos(room.ID, 202, 620, 500)
	time.Sleep(1600 * time.Millisecond) // expire previous trailing loan cleanly
	now2 := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000057, 10, 202, 620, 500, now2) {
		t.Fatal("expected 2nd R link cast to succeed")
	}
	bs.SetHP(202, 10)
	time.Sleep(1080 * time.Millisecond) // Tick 1 deals lethal damage -> OnTargetDeath fires immediately!
	afterDeath := time.Now().UnixMilli()
	if bs.IsAlive(202) {
		t.Fatal("expected R Tick 1 to kill low-HP 202")
	}
	if math.Abs(bs.GetEffectivePhysAttack(101, afterDeath)-baseSelfAtk) > 0.1 {
		t.Fatalf("expected OnTargetDeath to clear R stat loan immediately, got ATK=%v (base=%v)", bs.GetEffectivePhysAttack(101, afterDeath), baseSelfAtk)
	}
	if cds := bs.GetActiveCooldowns(101, afterDeath); cds[10] <= afterDeath+4000 {
		t.Fatalf("expected 6000ms R cooldown started when target died, got %v", cds)
	}
}

func TestDraculaDispatch_GateDFindingsCleanseStasisAndSlot0CD(t *testing.T) {
	c, room, bs, _ := setupDraculaDispatchRoom(t)
	now := time.Now().UnixMilli()

	// 1. Human basic attack enforces server-side game_pace Slot 0 cooldown (~1063ms, NOT unscaled 850ms)
	if !c.executeActorSkill(room, 101, 10000057, 0, 0, 700, 500, now) {
		t.Fatal("expected human Dracula basic attack to succeed")
	}
	cdEnd := bs.GetActiveCooldowns(101, now)[0]
	if cdEnd < now+1063 || cdEnd > now+1200 {
		t.Fatalf("expected scaled Slot 0 CD end near now+1063ms, got +%dms", cdEnd-now)
	}
	if !bs.IsSlotOnCooldown(101, 0, now+850) || c.executeActorSkill(room, 101, 10000057, 0, 0, 700, 500, now+850) {
		t.Fatal("expected human Dracula basic attack at 850ms to still be blocked by 1063ms scaled cooldown")
	}
	if !bs.IsSlotOnCooldown(101, 0, cdEnd-1) || bs.IsSlotOnCooldown(101, 0, cdEnd) || !c.executeActorSkill(room, 101, 10000057, 0, 0, 700, 500, cdEnd) {
		t.Fatalf("expected human Dracula basic attack to unlock cleanly at cdEnd (%d)", cdEnd)
	}
	now = cdEnd

	// 1b. R stat loan must measurably increase dispatched E-burst HP damage vs baseline under IDENTICAL target stats
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 560, 500)
	bs.States[202].BonusATK = 200
	bs.States[202].BonusArmor = 150
	bs.SetHP(202, 3000)
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 560, 500, now) {
		t.Fatal("expected baseline E cast to succeed")
	}
	baseEDmg := 3000 - bs.States[202].HP
	bs.SetHP(101, 2425)
	bs.SetHP(202, 3000)
	time.Sleep(550 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 560, 500, time.Now().UnixMilli()) {
		t.Fatal("expected E2 cancel before R stat loan damage test")
	}
	bs.ClearSlotCooldown(101, 1)
	bs.ClearSlotCooldown(101, 10)
	if !c.executeActorSkill(room, 101, 10000057, 10, 202, 560, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R link cast for loan damage test to succeed")
	}
	time.Sleep(1080 * time.Millisecond) // Tick 1 applies +/-10% ATK & Armor loans
	bs.SetHP(202, 3000)
	loanStart := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000057, 1, 0, 560, 500, loanStart) {
		t.Fatal("expected loaned E cast to succeed")
	}
	loanEDmg := 3000 - bs.States[202].HP
	if loanEDmg <= baseEDmg {
		t.Fatalf("expected R stat loans to increase dispatched E burst HP loss (%d > %d)", loanEDmg, baseEDmg)
	}
	// Clean up R link & bat before stasis test
	bs.Cleanse(202, time.Now().UnixMilli())
	time.Sleep(550 * time.Millisecond)
	_ = c.executeActorSkill(room, 101, 10000057, 1, 0, 560, 500, time.Now().UnixMilli())
	bs.States[202].BonusATK = 0
	bs.States[202].BonusArmor = 0
	bs.ClearSlotCooldown(101, 10)
	c.roomMgr.SetMemberPos(room.ID, 202, 620, 500)
	now = time.Now().UnixMilli()

	// 2. R against target who enters stasis (354404) before Tick 1 -> OnRejected aborts link cleanly with 0 damage & 0 leaked ATK loan & 6000ms CD
	baseSelfAtk := bs.GetEffectivePhysAttack(101, now)
	if !c.executeActorSkill(room, 101, 10000057, 10, 202, 620, 500, now) {
		t.Fatal("expected R link cast to succeed")
	}
	hp202Pre := bs.States[202].HP
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 354404, InstID: 354404, DurationMS: 500}, 202, time.Now().UnixMilli())
	// Wait slightly past 354404? Keep 354404 active across tick 1 (apply 2000ms duration)
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 354404, InstID: 354404, DurationMS: 2000}, 202, time.Now().UnixMilli())
	time.Sleep(1080 * time.Millisecond)
	afterRej := time.Now().UnixMilli()
	if bs.States[202].HP != hp202Pre || math.Abs(bs.GetEffectivePhysAttack(101, afterRej)-baseSelfAtk) > 0.1 {
		t.Fatalf("expected stasis target to abort R without damage or leaked loan: hp=%d->%d atk=%v->%v",
			hp202Pre, bs.States[202].HP, baseSelfAtk, bs.GetEffectivePhysAttack(101, afterRej))
	}
	if !bs.CanCastSlot(101, 2, afterRej) {
		t.Fatal("expected Space unlocked immediately when R broke on stasis rejection")
	}
	if cds := bs.GetActiveCooldowns(101, afterRej); cds[10] <= afterRej+4000 {
		t.Fatalf("expected 6000ms R end CD after stasis break, got %v", cds)
	}
}

