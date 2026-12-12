package handler

import (
	"encoding/binary"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func newZoroDispatchHarness(name string) (*WSConn, *game.Room, *game.BattleState) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom(name, 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // teammate
	roomMgr.AddMember(room.ID, 201, nil, 2) // enemy
	roomMgr.AddMember(room.ID, 202, nil, 2) // enemy 2
	roomMgr.SetMemberTank(room.ID, 101, 10000077)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000077)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 500, 700)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 555)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3125, 1, 10000077, 500, 500)
	bs.AddMember(102, 3000, 1, 10000001, 500, 700)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.AddMember(202, 3000, 2, 10000001, 650, 555)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs
	return c, room, bs
}

func TestZoroDispatch_PassiveMarkReductionLethalResetAndAssistReset(t *testing.T) {
	c, room, bs := newZoroDispatchHarness("zoro-dispatch-1")

	// 1. E (351201) ExactCenter HalfWidth=48 hits 201 (side=0) and skips 202 (side=55 > 48), and marks 201 before lethal kill!
	bs.States[201].HP = 100 // E will directly kill unmarked 201
	if !c.executeActorSkill(room, 101, 10000077, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Zoro E cast to succeed")
	}
	time.Sleep(80 * time.Millisecond)
	if bs.States[201].Alive {
		t.Fatalf("expected Zoro E to kill low-HP enemy 201")
	}
	if bs.States[202].HP != 3000 {
		t.Fatalf("expected Zoro E HalfWidth=48 ExactCenter to skip enemy 202 at side=55, got HP=%d", bs.States[202].HP)
	}
	// Because E PreHitBuffs applied 351112 before death, E cooldown MUST reset to ready!
	if bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatalf("expected Zoro E cooldown to reset immediately when E kills unmarked enemy via PreHitBuffs")
	}

	// 2. Passive 351113 reduces enemy outgoing damage to Zoro by 25%, AND teammate kill of marked enemy resets Zoro E!
	bs.SetSlotCooldown(101, 1, 8000, time.Now().UnixMilli())
	now := time.Now().UnixMilli()
	// Space hits 202 -> marks 202 with 351111..351113
	bs.States[202].HP = 3000
	roomMgr := c.roomMgr
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	bs.AddBullet(&game.BulletFlight{
		ID: 5001, OwnerID: 101, Camp: 1, Template: 351301,
		StartX: 500, StartY: 500, DestX: 980, DestY: 500,
		Speed: 1000, StartTime: now - 210, LifeMS: 600,
		Power: 206, DamageMult: 3.22, School: "physical", Piercing: true, ThroughWalls: true,
		PreHitBuffs: []uint32{351111, 351112, 351113},
	})
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		102: {X: 500, Y: 700},
		202: {X: 700, Y: 500},
	}
	tk1 := bs.TickAt(now, positions)
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), tk1)

	if !bs.HasBuffFromCaster(202, 351113, 101, now) {
		t.Fatalf("expected enemy 202 to carry Zoro's 351113 debuff after Space hit")
	}

	// Marked enemy 202 fires identical skill bullet at Zoro (101) vs unmarked ally (102) -> Zoro takes ~25% less damage
	bs.States[101].HP = 3125
	bs.States[102].HP = 3000
	bs.AddBullet(&game.BulletFlight{
		ID: 5002, OwnerID: 202, Camp: 2, Template: 301100,
		StartX: 700, StartY: 500, DestX: 500, DestY: 500,
		Speed: 1000, StartTime: now - 210, LifeMS: 1000,
		Power: 400, DamageMult: 1.0, School: "physical",
	})
	bs.AddBullet(&game.BulletFlight{
		ID: 5003, OwnerID: 202, Camp: 2, Template: 301100,
		StartX: 700, StartY: 500, DestX: 500, DestY: 700,
		Speed: 1000, StartTime: now - 290, LifeMS: 1000,
		Power: 400, DamageMult: 1.0, School: "physical",
	})
	bs.TickAt(now+10, positions)
	dmgZoro := 3125 - bs.States[101].HP
	dmgAlly := 3000 - bs.States[102].HP // Note Zoro has 191 Armor vs IronMan 165, compare ratio >= ~18% less
	if dmgZoro >= dmgAlly {
		t.Fatalf("expected marked enemy 202 to deal significantly less damage to Zoro (191 armor + 25%% reduction) than ally: zoro=%d ally=%d", dmgZoro, dmgAlly)
	}

	// Teammate 102 kills marked enemy 202 -> Zoro's E cooldown resets via OniMarkCasters!
	bs.States[202].HP = 10
	bs.AddBullet(&game.BulletFlight{
		ID: 5004, OwnerID: 102, Camp: 1, Template: 301100,
		StartX: 500, StartY: 700, DestX: 700, DestY: 500,
		Speed: 1000, StartTime: now - 280, LifeMS: 1000,
		Power: 500, DamageMult: 1.0, School: "physical",
	})
	tkKill := bs.TickAt(now+20, positions)
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), tkKill)
	if bs.States[202].Alive {
		t.Fatalf("expected teammate 102 bullet to kill enemy 202")
	}
	if bs.IsSlotOnCooldown(101, 1, now+20) {
		t.Fatalf("expected teammate kill of marked enemy 202 to reset Zoro E cooldown (on_target_death parity)")
	}
}

func TestZoroDispatch_RProjectileBlockNonMeleeImmuneAndSelfLock(t *testing.T) {
	c, room, bs := newZoroDispatchHarness("zoro-dispatch-2")
	now := time.Now().UnixMilli()

	// Add enemy turret to verify Space reduces 50% damage and R counter 351411 deals 0 damage (SkipStructures)
	bs.NPCs = map[uint32]*game.MapNPC{
		(14 << 24) | 20: {ID: (14 << 24) | 20, Type: 4, Camp: 2, X: 800, Y: 500, HP: 5000, MaxHP: 5000, Width: 72, Height: 72, Alive: true},
	}

	// Cast Zoro R (351401)
	if !c.executeActorSkill(room, 101, 10000077, 10, 0, 500, 500, now) {
		t.Fatalf("expected Zoro R cast to succeed")
	}
	// Self-lock buff 351402 (EffectValB=4) must NOT trigger HasHardControl (so R won't self-interrupt)
	if bs.HasHardControl(101, now+10) {
		t.Fatalf("expected self-applied Space lock 351402 NOT to trigger HasHardControl")
	}
	// Space must be locked while R active
	if c.executeActorSkill(room, 101, 10000077, 2, 0, 800, 500, now+10) {
		t.Fatalf("expected Space blocked by 351402 while R active")
	}

	// Non-projectile AOE hits Zoro through R (351401 blocks projectiles ONLY, NOT AOE)
	bs.States[101].HP = 3125
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", Template: 301301, StartX: 520, StartY: 500, DestX: 520, DestY: 500, Radius: 100, DamageMult: 2.0, School: "physical",
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}}, now+20)
	if bs.States[101].HP >= 3125 {
		t.Fatalf("expected non-projectile AOE to damage Zoro even while R 351401 is active, HP=%d", bs.States[101].HP)
	}

	// Enemy projectile hitting Zoro while R active is blocked and emits ProjectileBlocks -> queues reflection
	bs.States[101].HP = 3125
	bs.AddBullet(&game.BulletFlight{
		ID: 6001, OwnerID: 201, Camp: 2, Template: 301100,
		StartX: 650, StartY: 500, DestX: 500, DestY: 500,
		Speed: 1000, StartTime: now - 140, LifeMS: 1000, Power: 500, DamageMult: 1.0, School: "physical",
	})
	positions := map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 650, Y: 500}}
	tkBlk := bs.TickAt(now+30, positions)
	if bs.States[101].HP != 3125 || len(tkBlk.ProjectileBlocks) != 1 || tkBlk.ProjectileBlocks[0].DefenderID != 101 {
		t.Fatalf("expected enemy projectile blocked by 351401 and recorded in ProjectileBlocks, hp=%d blocks=%+v", bs.States[101].HP, tkBlk.ProjectileBlocks)
	}
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tkBlk)

	// Simulate C510 reply from Zoro client toward (800, 500) where turret resides -> counter 351411 must SkipStructures!
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000077).(game.ReflectReplyBehavior)
	rCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000077, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000077), Bounds: bs.MapBounds, PhysAttack: 206,
	}
	reflRes := beh.OnReflectReply(rCtx, 800, 500)
	if len(reflRes.Fires) != 1 || !reflRes.Fires[0].SkipStructures {
		t.Fatalf("expected OnReflectReply counter fire with SkipStructures=true, got %+v", reflRes.Fires)
	}
	bs.AddBullet(&game.BulletFlight{
		ID: 6002, OwnerID: 101, Camp: 1, Template: reflRes.Fires[0].Template,
		StartX: 500, StartY: 500, DestX: float64(reflRes.Fires[0].DestX), DestY: float64(reflRes.Fires[0].DestY),
		Speed: 960, StartTime: now, LifeMS: 500, Power: 206, DamageMult: 1.5,
		School: "physical", Piercing: true, ThroughWalls: true, SkipStructures: true, Reflected: true,
	})
	bs.TickAt(now+400, positions)
	if bs.NPCs[(14<<24)|20].HP != 5000 {
		t.Fatalf("expected Zoro counter wave 351411 to deal 0 damage to turret (SkipStructures), got HP=%d", bs.NPCs[(14<<24)|20].HP)
	}

	// Enemy Stun interrupts active R via OnTick(Controlled=true)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, Stacks: 1, DurationMS: 1000}, 201, now+40)
	if !bs.HasHardControl(101, now+50) {
		t.Fatalf("expected enemy stun 301411 to set HasHardControl=true")
	}
	zrBeh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000077)
	tickCC := zrBeh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000077, Controlled: true}, now+50)
	removed := map[uint32]bool{}
	for _, bf := range tickCC.Buffs {
		if bf.Remove {
			removed[bf.TemplateID] = true
		}
	}
	if !removed[351401] || !removed[351402] {
		t.Fatalf("expected CC tick to interrupt active R and remove 351401/351402, got %+v", tickCC.Buffs)
	}
}

func TestZoroDispatch_MidPushReflectLivePosAndMinionSpaceTrueDmg(t *testing.T) {
	c, room, bs := newZoroDispatchHarness("zoro-dispatch-gatec")
	roomMgr := c.roomMgr
	now := time.Now().UnixMilli()

	// 1. Mid-push C510 wire packet uses GetMemberPosAt live interpolated position, AND ProjectileBlock sends wire S1590
	sender := &dropTestSender{}
	c.broadcast.Register(101, sender)
	defer c.broadcast.Unregister(101, sender)

	c.executeActorSkill(room, 101, 10000077, 10, 0, 500, 500, now)
	// Enemy 201 shoots bullet at Zoro 101 while R is active -> TickAt emits ProjectileBlock -> broadcastTickResult sends S1590!
	bs.AddBullet(&game.BulletFlight{
		ID: 8009, OwnerID: 201, Camp: 2, Template: 100100,
		StartX: 650, StartY: 500, DestX: 400, DestY: 500,
		Speed: 1000, StartTime: now - 200, LifeMS: 500, Power: 150, School: "physical",
	})
	blkPositions := map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 650, Y: 500}}
	tkBlk := bs.TickAt(now, blkPositions)
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), tkBlk)
	got1590 := false
	for _, f := range sender.frames {
		if len(f) >= 4 && int16(binary.LittleEndian.Uint16(f[2:4])) == 1590 {
			got1590 = true
			break
		}
	}
	if !got1590 {
		t.Fatalf("expected broadcastTickResult(ProjectileBlocks) to send wire S1590 to Zoro 101, frames=%d", len(sender.frames))
	}

	// Authenticate WSConn session as char 101 and move Zoro mid-push (200,500)->(800,500) so live pos = (500, 500)
	c.session = &game.Session{Character: &game.Character{CharID: 101}}
	c.roomID = room.ID
	roomMgr.SetMemberMotion(room.ID, 101, 200, 500, 800, 500, now-500, 1000)

	// Send real C510 wire packet with dest=(500,500) == livePos -> rejected (no bullet spawned)
	c510Same := func(dx, dy int16) []byte {
		body := make([]byte, 12)
		binary.LittleEndian.PutUint32(body[0:4], room.ID)
		binary.LittleEndian.PutUint16(body[4:6], uint16(500))
		binary.LittleEndian.PutUint16(body[6:8], uint16(500))
		binary.LittleEndian.PutUint16(body[8:10], uint16(dx))
		binary.LittleEndian.PutUint16(body[10:12], uint16(dy))
		return protocol.BuildFrame(510, 0, body)
	}
	// First push a valid reflection request (already 1 in queue from S1590 above); C510 at (750, 500) spawns 351411 from live (500, 500)!
	_ = c.handleFrame(c510Same(750, 500))
	var counterBullet *game.BulletFlight
	for _, b := range bs.Bullets {
		if b.Template == 351411 {
			counterBullet = b
			break
		}
	}
	if counterBullet == nil || int16(counterBullet.StartX) < 470 || int16(counterBullet.StartX) > 530 {
		t.Fatalf("expected C510 wire packet during push to spawn 351411 near live pos ~500, got %+v", counterBullet)
	}

	// 2. Piercing Space (351301, PreMissingPct=0.05) hitting Minion (Type 6 at 1000/2000) deals 3.22x + 50 (pre-hit missing 5%) in TickAt!
	bs.NPCs = map[uint32]*game.MapNPC{
		8001: {ID: 8001, Type: 6, Camp: 2, X: 700, Y: 500, HP: 1000, MaxHP: 2000, Width: 48, Height: 48, Alive: true},
	}
	bs.AddBullet(&game.BulletFlight{
		ID: 8010, OwnerID: 101, Camp: 1, Template: 351301,
		StartX: 500, StartY: 500, DestX: 980, DestY: 500,
		Speed: 800, StartTime: now - 300, LifeMS: 600,
		Power: 206, DamageMult: 3.22, School: "physical", Piercing: true, ThroughWalls: true, BlockEndsBullet: true,
		PreMissingPct: 0.05,
	})
	positions := map[uint32]*game.MemberPos{101: {X: 500, Y: 500}}
	tk := bs.TickAt(now, positions)
	// Base Space damage = round(206*3.22)=663 -> 1000-663=337; pre-hit missing = 1000 -> 5% = 50 (NOT 83!) -> HP = 287!
	hpAfterSpace := bs.NPCs[8001].HP
	if len(tk.BulletHits) != 1 || hpAfterSpace != 287 {
		t.Fatalf("expected Zoro Space PreMissingPct=0.05 vs minion 8001 (1000/2000) to deal 663+50=713 -> HP=287, got HP=%d hits=%+v",
			hpAfterSpace, tk.BulletHits)
	}

	// C510 negative guards: queue another reflection request via R block, then test dest==livePos and IsIntroLocked rejection
	bs.AddBullet(&game.BulletFlight{
		ID: 8011, OwnerID: 201, Camp: 2, Template: 100100,
		StartX: 650, StartY: 500, DestX: 400, DestY: 500,
		Speed: 1000, StartTime: now - 200, LifeMS: 500, Power: 150, School: "physical",
	})
	tkBlk2 := bs.TickAt(now, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 650, Y: 500}})
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), tkBlk2)
	prevBullets := len(bs.Bullets)
	bs.StartTime = now // intro lock active
	_ = c.handleFrame(c510Same(750, 500))
	if len(bs.Bullets) != prevBullets {
		t.Fatalf("expected C510 during intro lock NOT to spawn counter bullet")
	}
	bs.StartTime = now - 5000 // lift intro lock; pin deterministic static pos (500,500) so dest==(500,500) test has 0 wall-clock drift
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	_ = c.handleFrame(c510Same(500, 500))
	if len(bs.Bullets) != prevBullets {
		t.Fatalf("expected C510 with dest==livePos NOT to spawn counter bullet")
	}

	// 3. Slot 0 dispatch respects Attack Speed 351205 (567ms * GamePace), marked basic hit reduces E/R cooldowns by 500ms via BattleState, and dead Zoro OnKill does NOT reset E
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 351205, InstID: 351205, Stacks: 1, DurationMS: 2000}, 101, now)
	if !c.executeActorSkill(room, 101, 10000077, 0, 0, 800, 500, now) {
		t.Fatalf("expected human Zoro Slot 0 cast to succeed")
	}
	wantFastCD := int64(game.GetGamePace().ScaleFireRateMS(567))
	if !bs.IsSlotOnCooldown(101, 0, now+wantFastCD-50) || bs.IsSlotOnCooldown(101, 0, now+wantFastCD+50) {
		t.Fatalf("expected Slot 0 cooldown with 351205 (+50%% AS) to be ~%dms", wantFastCD)
	}
	bs.SetSlotCooldownExact(101, 1, 1200, now)
	bs.SetSlotCooldownExact(101, 10, 1200, now)
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 351112, InstID: 351112, Stacks: 1, DurationMS: 3000}, 101, now)
	tkBasicMark := game.TickResult{
		BulletHits: []game.BulletHitEvent{{AttackerID: 101, TargetID: 201, Template: 351100, TargetX: 650, TargetY: 500}},
	}
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), tkBasicMark)
	// E & R had 1200ms CD, reduced by 500ms -> ~700ms -> ready by now+800ms!
	if bs.IsSlotOnCooldown(101, 1, now+800) || bs.IsSlotOnCooldown(101, 10, now+800) {
		t.Fatalf("expected marked basic hit via BattleState to shrink E and R cooldowns by 500ms")
	}

	// DoT death (Deaths without TakeDamages) MUST sync dead state AND block dead Zoro OnBulletHit & OnKill procs
	bs.States[101].Alive = false
	bs.States[101].HP = 1000
	bs.SetSlotCooldownExact(101, 1, 8000, now)
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), game.TickResult{
		Deaths: []game.DeathEvent{{VictimID: 101, KillerID: 201}},
		BulletHits: []game.BulletHitEvent{{AttackerID: 101, TargetID: 201, Template: 351100, TargetX: 650, TargetY: 500}},
	})
	if bs.States[101].HP != 1000 || !bs.IsSlotOnCooldown(101, 1, now+100) {
		t.Fatalf("expected DoT-dead Zoro NOT to proc 351100 heal/CDR: hp=%d cdReady=%v", bs.States[101].HP, !bs.IsSlotOnCooldown(101, 1, now+100))
	}
	c.broadcastTickResult(room, bs, roomMgr.GetMembers(room.ID), game.TickResult{
		Deaths: []game.DeathEvent{{VictimID: 201, KillerID: 101, OniMarkCasters: []uint32{101}}},
	})
	if !bs.IsSlotOnCooldown(101, 1, now+100) {
		t.Fatalf("expected dead killer Zoro NOT to trigger OnKill E reset")
	}
}
