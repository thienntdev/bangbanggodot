package handler

import (
	"math"
	"testing"
	"time"

	"bangbang-server/game"
)

func setupKiritoTestRoom(t *testing.T, name string) (*WSConn, *game.Room, *game.BattleState) {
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

	room := roomMgr.CreateRoom(name, 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000096)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000096)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)
	roomMgr.SetMemberPos(room.ID, 202, 720, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2651, 1, 10000096, 500, 500)
	bs.AddMember(201, 5000, 2, 10000001, 620, 500)
	bs.AddMember(202, 5000, 2, 10000001, 720, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000096)
	spawnCtx := &game.ActorContext{ActorID: 101, TankID: 10000096, Camp: 1, PosX: 500, PosY: 500}
	beh.OnSpawn(spawnCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		spRes := sb.OnSpawnResult(spawnCtx)
		c.dispatchActionResult(room, 101, 10000096, 0, spRes)
	}
	return c, room, bs
}

func TestKiritoDispatch_Slot0CD_ASBoost_5ProjectileStacks_And_Lifesteal(t *testing.T) {
	c, room, bs := setupKiritoTestRoom(t, "kirito-dispatch-slot0")
	c.roomMgr.SetMemberPos(room.ID, 202, 1800, 1800)

	// Normal Slot 0 shot puts slot 0 on FireIntervalMS exact cooldown (no CDR scaling)
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000096, 0, 0, 620, 500, now) {
		t.Fatalf("expected Slot 0 normal basic to execute")
	}
	if !bs.IsSlotOnCooldown(101, 0, now+100) {
		t.Fatalf("expected Slot 0 to be on server cooldown right after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000096, 0, 0, 620, 500, now+100) {
		t.Fatalf("expected rapid recast during Slot 0 cooldown to be blocked")
	}

	// Hit enemy with R to trigger empower (371121..124, including 371122 +300% AttackSpeed -> 4x faster AS!)
	c.roomMgr.SetMemberPos(room.ID, 201, 800, 500)
	if !c.executeActorSkill(room, 101, 10000096, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R cast to execute")
	}
	time.Sleep(620 * time.Millisecond)

	empNow := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(101, 371121, 101, empNow) || !bs.HasBuffFromCaster(101, 371122, 101, empNow) {
		t.Fatalf("expected empower buffs 371121 & 371122 after R hit, active=%+v", bs.States[101].ActiveBuffs)
	}
	fastIV := bs.GetEffectiveFireIntervalMS(101, empNow)
	baseIV := game.GetGamePace().ScaleFireRateMS(1357)
	if fastIV >= baseIV/2 {
		t.Fatalf("expected 371122 (+300%% AS) to drop fire interval (~4x), got fastIV=%d baseIV=%d", fastIV, baseIV)
	}

	// Place Kirito at low HP, fire empowered basic toward 201 (at 825, 500 so 371100 + ±72° blades hit) and 202 along -72°
	bs.States[101].HP = 1000
	bs.ClearSlotCooldown(101, 0)
	c.roomMgr.SetMemberPos(room.ID, 101, 800, 500)
	c.roomMgr.SetMemberPos(room.ID, 201, 825, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 874, 272)
	if !c.executeActorSkill(room, 101, 10000096, 0, 0, 825, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected empowered Slot 0 attack to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[371122]; ok {
		t.Fatalf("expected empowered basic attack to remove 371122 AS boost immediately")
	}

	// Step bullets until hit
	t0 := time.Now().UnixMilli()
	pos := map[uint32]*game.MemberPos{
		101: {X: 800, Y: 500},
		201: {X: 825, Y: 500},
		202: {X: 874, Y: 272},
	}
	for i := 1; i <= 25; i++ {
		tk := bs.TickAt(t0+int64(i*20), pos)
		c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tk)
	}
	if bs.States[101].HP <= 1000 {
		t.Fatalf("expected empowered blade 25%% lifesteal heal on hit, HP=%d", bs.States[101].HP)
	}
	st, ok := bs.States[101].ActiveBuffs[371132]
	if !ok || st.Stacks < 2 {
		t.Fatalf("expected 371132 armor-pierce stack >= 2 after multiple 371131 blade hits, ok=%v buff=%+v", ok, st)
	}

	// Verify 3000ms unconsumed empower timeout cleans up 371122 automatically in tickBuffs
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, CasterID: 101, TemplateID: 371121, InstID: 371121, DurationMS: 3000}, 101, t0+500)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, CasterID: 101, TemplateID: 371122, InstID: 371122, DurationMS: 1500}, 101, t0+500)
	tkExp := bs.TickAt(t0+3600, pos)
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tkExp)
	if bs.HasBuffFromCaster(101, 371121, 101, t0+3600) || bs.HasBuffFromCaster(101, 371122, 101, t0+3600) {
		t.Fatalf("expected 371121 expiry to clean up both 371121 & 371122")
	}
}

func TestKiritoDispatch_EMidDashLivePos_CarryWallSlam_SelfHeal_And_CC(t *testing.T) {
	c, room, bs := setupKiritoTestRoom(t, "kirito-dispatch-e")
	// Wall at X=750..800 -> clipped dash endpoint at ~714
	bs.Walls = []game.WallRect{{Left: 750, Top: 400, Right: 800, Bottom: 600}}
	bs.MoveWalls = bs.Walls
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 201, 610, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 1600, 1600)
	bs.States[101].HP = 1500

	// Cast E toward (900, 500): dash clips before wall X=750
	if !c.executeActorSkill(room, 101, 10000096, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E dash to execute")
	}
	// Right at t=15ms (before Kirito reaches 201 at 610), live pos is ~514 and 201 must still be near full HP
	time.Sleep(15 * time.Millisecond)
	pxEarly, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if pxEarly <= 500 || pxEarly >= 610 {
		t.Fatalf("expected Kirito live GetMemberPosAt mid-dash between 500 and 610, got %d", pxEarly)
	}
	if bs.States[201].HP < 5000 {
		t.Fatalf("expected enemy at 610 NOT damaged before Kirito dash swept through 610, HP=%d", bs.States[201].HP)
	}

	// Wait for dash (214px @ 960px/s ~ 223ms) + carry to wall + wall slam (~300ms total)
	time.Sleep(380 * time.Millisecond)
	hp201 := bs.States[201].HP
	if hp201 >= 4550 {
		t.Fatalf("expected E impact (1.0x) + wall slam (1.45x) to deal ~470+ damage to 201, got HP=%d (loss=%d)", hp201, 5000-hp201)
	}
	if !bs.IsStunned(201, time.Now().UnixMilli()) {
		t.Fatalf("expected carried enemy 201 slammed into wall to be stunned (371232)")
	}
	if bs.States[101].HP <= 1650 {
		t.Fatalf("expected E wall slam self-heal (+258) to heal Kirito from 1500, got HP=%d", bs.States[101].HP)
	}

	// Case B: Mid-dash stun interrupts Kirito's dash and stops movement before reaching 202
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 820, 500)
	bs.Walls = nil
	bs.MoveWalls = nil
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000096, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd E dash to execute")
	}
	time.Sleep(10 * time.Millisecond)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, DurationMS: 1000}, 202, time.Now().UnixMilli())
	time.Sleep(300 * time.Millisecond)
	pxAfterInterrupt, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if pxAfterInterrupt >= 750 {
		t.Fatalf("expected mid-dash stun to stop Kirito well before full dash end (836), got X=%d", pxAfterInterrupt)
	}
	if bs.States[202].HP < 5000 {
		t.Fatalf("expected aborted E dash NOT to hit far enemy 202 at 820, HP=%d", bs.States[202].HP)
	}
}

func TestKiritoDispatch_SpaceVanish_Untargetable_C514Aim_And_Split(t *testing.T) {
	c, room, bs := setupKiritoTestRoom(t, "kirito-dispatch-space")
	// 201 and 202 both placed along +Y axis at (500, 600) and (500, 660) with missing HP = 1000
	c.roomMgr.SetMemberPos(room.ID, 201, 500, 600)
	c.roomMgr.SetMemberPos(room.ID, 202, 500, 660)
	bs.States[201].HP = 4000
	bs.States[202].HP = 4000

	// Start Space initially aimed along +X (700, 500)
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000096, 2, 0, 700, 500, now) {
		t.Fatalf("expected Space to execute")
	}

	// Enemy 201 shoots non-piercing bullet at Kirito (500,500) during Space vanish -> bullet MUST pass through (untargetable)!
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template:   302100,
			StartX:     500,
			StartY:     560,
			DestX:      500,
			DestY:      420,
			Speed:      2000,
			DamageMult: 1.0,
			Basic:      true,
		}},
	})
	pos := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 500, Y: 600},
		202: {X: 500, Y: 660},
	}
	tickBullet := bs.TickAt(now+60, pos)
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tickBullet)
	if len(tickBullet.BlownBullets) != 0 {
		t.Fatalf("expected enemy bullet to pass through vanished Kirito without blowing up, blown=%+v", tickBullet.BlownBullets)
	}
	// Enemy stun buff rejected during Space vanish (reject_buff)
	appliedCC, _, _ := bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, DurationMS: 1000}, 201, now+60)
	if appliedCC {
		t.Fatalf("expected Space vanish (371306) to reject enemy buffs")
	}

	// Re-aim final slash toward +Y (500, 680) via UpdateChannelAim (C514 handler path)
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000096).(game.AimUpdatable)
	if !beh.UpdateChannelAim(500, 680) {
		t.Fatalf("expected UpdateChannelAim during Space to succeed")
	}

	// Verify -100% healing reduction (371314) applied on 201 during cuts
	time.Sleep(150 * time.Millisecond)
	_, healRes, _ := bs.HealFlat(201, 200, time.Now().UnixMilli())
	if healRes != 0 {
		t.Fatalf("expected 371314 (-100%% heal mod) to reduce enemy 201 healing to 0, got %d", healRes)
	}

	// Wait for 15 cuts + 1500ms final slash along +Y strip
	hpPreFin201 := bs.States[201].HP
	hpPreFin202 := bs.States[202].HP
	time.Sleep(1450 * time.Millisecond)
	loss201 := hpPreFin201 - bs.States[201].HP
	loss202 := hpPreFin202 - bs.States[202].HP
	if loss201 <= 150 || loss202 <= 150 || math.Abs(float64(loss201)-float64(loss202)) > 40 {
		t.Fatalf("expected re-aimed Space final strike to hit both 201 and 202 evenly, loss201=%d loss202=%d", loss201, loss202)
	}
}

func TestKiritoDispatch_RMoveLockInterruptAndPassiveRescue(t *testing.T) {
	c, room, bs := setupKiritoTestRoom(t, "kirito-dispatch-rescue")
	now := time.Now().UnixMilli()

	// 1. Cast R -> IsMoveLocked for 50ms -> CC during windup cancels blink
	if !c.executeActorSkill(room, 101, 10000096, 10, 0, 800, 500, now) {
		t.Fatalf("expected R cast to execute")
	}
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000096)
	if !beh.(game.MoveLockable).IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected R 50ms windup to lock movement")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, DurationMS: 500}, 201, time.Now().UnixMilli())
	time.Sleep(80 * time.Millisecond)
	px, _ := c.roomMgr.GetMemberPos(room.ID, 101)
	if px != 500 {
		t.Fatalf("expected windup CC to cancel R blink so Kirito stays at X=500, got %d", px)
	}

	// 2. Passive Rescue (371101): put E & R on CD -> deal lethal damage -> HP preserved, E & R reset, 371114 on 1.5s expiry, ICD persists across death
	bs.Cleanse(101, time.Now().UnixMilli())
	now2 := time.Now().UnixMilli()
	bs.SetSlotCooldown(101, 1, 5000, now2)
	bs.SetSlotCooldown(101, 10, 7000, now2)
	bs.States[101].HP = 150

	tr, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape:      "circle",
		StartX:     500,
		StartY:     500,
		DestX:      500,
		DestY:      500,
		Radius:     300,
		School:     "true",
		DamageMult: 4.0,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}}, now2)
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tr)

	if !bs.States[101].Alive || bs.States[101].HP != 150 {
		t.Fatalf("expected Kirito lethal hit negated with HP preserved=150, alive=%v hp=%d", bs.States[101].Alive, bs.States[101].HP)
	}
	if bs.IsSlotOnCooldown(101, 1, now2+10) || bs.IsSlotOnCooldown(101, 10, now2+10) {
		t.Fatalf("expected passive rescue to reset E (1) & R (10) cooldowns to 0")
	}
	if !bs.HasBuffFromCaster(101, 371111, 101, now2+10) || !bs.HasBuffFromCaster(101, 371113, 101, now2+10) {
		t.Fatalf("expected rescue buffs 371111 and 371113 after lethal save")
	}
	// Subsequent lethal hit within 1500ms is blocked by 371111 immunity
	trImm, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 300, School: "true", DamageMult: 4.0,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}}, now2+500)
	if len(trImm.TakeDamages) != 0 || bs.States[101].HP != 150 {
		t.Fatalf("expected 371111 immunity to block damage for 1.5s, got td=%+v hp=%d", trImm.TakeDamages, bs.States[101].HP)
	}

	// Expiry of 371111 at +1500ms spawns 371114 cooldown buff
	tkExp := bs.TickAt(now2+1600, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}})
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tkExp)
	if !bs.HasBuffFromCaster(101, 371114, 101, now2+1700) {
		t.Fatalf("expected 371111 expiry to grant 371114 rescue CD buff")
	}

	// Lethal hit inside 30s ICD kills Kirito (cannot double-rescue)
	trKill, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 300, School: "true", DamageMult: 4.0,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}}, now2+2000)
	if bs.States[101].Alive || len(trKill.Deaths) == 0 {
		t.Fatalf("expected lethal hit inside 30s rescue ICD to kill Kirito, alive=%v deaths=%d", bs.States[101].Alive, len(trKill.Deaths))
	}
}

func TestKiritoDispatch_ReviewCoverageGaps(t *testing.T) {
	c, room, bs := setupKiritoTestRoom(t, "kirito-dispatch-gaps")
	now := time.Now().UnixMilli()

	// 1. Pre-lethal rescue preserves Shields intact and grants attacker 0 Lifesteal & 0 DamageOut
	bs.AddShield(101, 200, 0)
	bs.States[101].HP = 150
	bs.States[201].HP = 1000
	bs.States[201].BasicLifesteal = 0.50
	bs.States[201].DamageOut = 0
	trPre, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 300, School: "true", DamageMult: 5.0, Basic: true, Lifesteal: 0.50,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}}, now)
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), trPre)
	if !bs.States[101].Alive || bs.States[101].HP != 150 || bs.States[101].Shield != 200 {
		t.Fatalf("expected pre-lethal rescue to keep Shield=200 & HP=150 intact, shield=%d hp=%d", bs.States[101].Shield, bs.States[101].HP)
	}
	if bs.States[201].HP != 1000 || bs.States[201].DamageOut != 0 {
		t.Fatalf("expected rescued hit to grant 0 lifesteal & 0 DamageOut to attacker 201, hp=%d dmgOut=%d", bs.States[201].HP, bs.States[201].DamageOut)
	}

	// Simulated +35000ms past first rescue: expire 371111 at +1600ms, expire 371114 at +35000ms, then 2nd rescue resets E & R CDs cleanly
	bs.SetSlotCooldown(101, 1, 5000, now+35000)
	bs.SetSlotCooldown(101, 10, 7000, now+35000)
	bs.TickAt(now+1600, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}})
	bs.TickAt(now+35000, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}})
	tr2, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 300, School: "true", DamageMult: 5.0,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 500, Y: 500}}, now+36000)
	c.broadcastTickResult(room, bs, c.roomMgr.GetMembers(room.ID), tr2)
	if !bs.States[101].Alive || bs.IsSlotOnCooldown(101, 1, now+36010) || bs.IsSlotOnCooldown(101, 10, now+36010) {
		t.Fatalf("expected 2nd simulated rescue at +36s to reset E & R cooldowns via OnTakeDamage")
	}

	// 2. NPC hits on R/Space/E trigger Empower + 371131 hitting PvP NPC stacks 371132 + Bot CanMove=false during vanish
	c2, room2, bs2 := setupKiritoTestRoom(t, "kirito-dispatch-npc")
	c2.roomMgr.SetMemberPos(room2.ID, 201, 1800, 1800)
	c2.roomMgr.SetMemberPos(room2.ID, 202, 1800, 1800)
	if bs2.NPCs == nil {
		bs2.NPCs = make(map[uint32]*game.MapNPC)
	}
	bs2.NPCs[99001] = &game.MapNPC{
		ID: 99001, Template: 2001, Camp: 2, Type: 6, PvpKind: "robo",
		X: 700, Y: 500, HP: 3000, MaxHP: 3000, Width: 72, Height: 72, Alive: true,
	}
	// Cast Space (371301) so vanish 371306 locks bot movement & slashes hit PvP NPC 99001 -> grants Empower 371121
	nowN := time.Now().UnixMilli()
	if !c2.executeActorSkill(room2, 101, 10000096, 2, 0, 700, 500, nowN) {
		t.Fatalf("expected Space vs NPC to execute")
	}
	if bs2.CanMove(101, nowN+100) {
		t.Fatalf("expected bs.CanMove=false during Space vanish 371306 (locks bot Kirito)")
	}
	time.Sleep(100 * time.Millisecond)
	if bs2.NPCs[99001].HP >= 3000 {
		t.Fatalf("expected Space slash to damage PvP NPC 99001, HP=%d", bs2.NPCs[99001].HP)
	}
	if !bs2.HasBuffFromCaster(101, 371121, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected NPC HP loss from Space slash to grant Empower 371121")
	}

	// Place another PvP NPC along -72° (574, 272 from 500,500) -> 371131 hit stacks 371132
	bs2.NPCs[99002] = &game.MapNPC{
		ID: 99002, Template: 2002, Camp: 2, Type: 6, PvpKind: "robo",
		X: 574, Y: 272, HP: 3000, MaxHP: 3000, Width: 72, Height: 72, Alive: true,
	}
	time.Sleep(1550 * time.Millisecond)
	c2.executeActorSkill(room2, 101, 10000096, 0, 0, 800, 500, time.Now().UnixMilli())
	tB := time.Now().UnixMilli()
	for i := 1; i <= 25; i++ {
		tk := bs2.TickAt(tB+int64(i*20), map[uint32]*game.MemberPos{101: {X: 500, Y: 500}})
		c2.broadcastTickResult(room2, bs2, c2.roomMgr.GetMembers(room2.ID), tk)
	}
	if !bs2.HasBuffFromCaster(101, 371132, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected empowered blade 371131 hit on PvP NPC 99002 to stack 371132 pierce")
	}

	// Verify real KiritoBehavior OnTick cleans up an UNCONSUMED empower at +3000ms (swapping slot 0 back + clearing 371122)
	c2.roomMgr.SetMemberPos(room2.ID, 101, 700, 500)
	if !c2.executeActorSkill(room2, 101, 10000096, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R vs NPC 99001 to execute")
	}
	time.Sleep(620 * time.Millisecond)
	beh2 := c2.roomMgr.GetMemberBehavior(room2.ID, 101, 10000096)
	tickEmp := beh2.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000096}, time.Now().UnixMilli()+3500)
	if len(tickEmp.SlotSwaps) != 1 || tickEmp.SlotSwaps[0].SkillID != 371100 || !tickEmp.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected Kirito OnTick after 3000ms to swap slot 0 back to 371100 keeping CD, got %+v", tickEmp)
	}

	// 3. Dead-on-E-impact enemy must NOT be carried; Kirito dying mid-carry must STILL finish wall slam without self-heal/empower
	c3, room3, bs3 := setupKiritoTestRoom(t, "kirito-dispatch-carry-edge")
	bs3.Walls = []game.WallRect{{Left: 800, Top: 400, Right: 840, Bottom: 600}}
	bs3.MoveWalls = bs3.Walls
	c3.roomMgr.SetMemberPos(room3.ID, 101, 500, 500)
	c3.roomMgr.SetMemberPos(room3.ID, 201, 555, 500) // weak enemy killed on first E step
	c3.roomMgr.SetMemberPos(room3.ID, 202, 600, 500) // tanky enemy hit at ~65ms, carried 164px to wall at X=764 (~235ms)
	bs3.States[201].HP = 50
	bs3.States[202].HP = 5000

	if !c3.executeActorSkill(room3, 101, 10000096, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E dash to execute")
	}
	time.Sleep(115 * time.Millisecond)
	if bs3.States[201].Alive {
		t.Fatalf("expected 50 HP enemy 201 to die on E 1.0x impact")
	}
	if bs3.HasBuffFromCaster(201, 371221, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected dead-on-impact enemy 201 NOT to receive carry buff 371221")
	}
	if !bs3.HasBuffFromCaster(202, 371221, 101, time.Now().UnixMilli()) || bs3.States[202].HP >= 5000 {
		t.Fatalf("expected 202 to have taken 1.0x hit and active carry 371221 before Kirito death, hp=%d", bs3.States[202].HP)
	}
	// Kill Kirito mid-carry before 202 finishes sliding to wall!
	hp202PreSlam := bs3.States[202].HP
	bs3.States[101].HP = 0
	bs3.States[101].Alive = false
	beh3 := c3.roomMgr.GetMemberBehavior(room3.ID, 101, 10000096)
	beh3.OnTakeDamage(&game.ActorContext{ActorID: 101, Killed: true}, 202, 500, true)

	time.Sleep(250 * time.Millisecond)
	if bs3.HasBuffFromCaster(202, 371221, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected dead Kirito runCarryStep (RunEvenDead) to clean up carry buff 371221 on arrival")
	}
	if bs3.States[202].HP >= hp202PreSlam-150 {
		t.Fatalf("expected dead Kirito carried enemy 202 to still take 1.45x wall slam at wall, pre=%d post=%d", hp202PreSlam, bs3.States[202].HP)
	}
	if !bs3.IsStunned(202, time.Now().UnixMilli()) {
		t.Fatalf("expected carried enemy 202 to still be stunned (371232) on wall slam after Kirito died")
	}
}
