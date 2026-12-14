package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestGhostDispatch_EPullRSoulFormRescueAndDeathFlame(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("ghost-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000038)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000038)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2800, 1, 10000038, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs.AddMember(202, 3000, 2, 10000001, 650, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	// 1. OnSpawnResult applies 312101
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000038, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
		}))
	}
	if _, ok := bs.States[101].ActiveBuffs[312101]; !ok {
		t.Fatalf("expected passive buff 312101 on spawn")
	}

	// 2. E (312201) bullet hits enemy 202 -> deals real HP loss + pulls 202 to 72px from Ghost (X=572)
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000038, 1, 0, 650, 500, now) {
		t.Fatalf("expected Ghost E to execute")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(80 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Ghost E to damage enemy 202 from %d, got %d", hp202Before, bs.States[202].HP)
	}
	px202, _ := roomMgr.GetMemberPos(room.ID, 202)
	if px202 != 572 {
		t.Fatalf("expected Ghost E pull to stop enemy 202 at 72px (X=572), got X=%d", px202)
	}

	// 3. Space (312301): single-target channel only hits target 202, not enemy 201
	hp201BeforeSp := bs.States[201].HP
	hp202BeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000038, 2, 202, 572, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ghost Space channel on 202 to execute")
	}
	c.dispatchActionResult(room, 101, 10000038, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
	}, time.Now().UnixMilli()+550))
	if bs.States[202].HP >= hp202BeforeSp || bs.States[201].HP != hp201BeforeSp {
		t.Fatalf("expected Space to damage only target 202 (%d->%d), not 201 (%d->%d)",
			hp202BeforeSp, bs.States[202].HP, hp201BeforeSp, bs.States[201].HP)
	}

	// Finish remaining 4 Space channel ticks so channelActive ends cleanly
	for tick := 2; tick <= 5; tick++ {
		c.dispatchActionResult(room, 101, 10000038, 0, beh.OnTick(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
		}, time.Now().UnixMilli()+int64(tick)*550))
	}

	// 4. R (312401): deals 2.21x energy + 15% missing HP true damage
	bs.States[201].HP = 1500 // 1500 missing HP
	if !c.executeActorSkill(room, 101, 10000038, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Ghost R to execute")
	}
	if bs.States[201].HP >= 1500 {
		t.Fatalf("expected Ghost R to damage enemy 201 below 1500, got %d", bs.States[201].HP)
	}

	// 5. Lethal damage rescues into Soul Form (312111), and death during Soul Form triggers death_flame (312411)
	bs.States[101].HP = 100
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", Template: 100, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
			Radius: 200, School: "true", RawOverride: 500,
		}},
	})
	if !bs.States[101].Alive || bs.States[101].HP <= 100 {
		t.Fatalf("expected lethal damage to rescue Ghost into Soul Form (Alive=%v, HP=%d)",
			bs.States[101].Alive, bs.States[101].HP)
	}

	// Kill Ghost during Soul Form -> verify 312411 death_flame executes while Ghost is dead (RunEvenDead=true)
	roomMgr.SetMemberPos(room.ID, 201, 550, 500)
	hp201BeforeDeathFlame := bs.States[201].HP
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", Template: 100, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
			Radius: 200, School: "true", RawOverride: 10000,
		}},
	})
	if bs.States[101].Alive {
		t.Fatalf("expected Soul Form Ghost to die on 2nd lethal hit")
	}
	time.Sleep(500 * time.Millisecond)
	if bs.States[201].HP >= hp201BeforeDeathFlame {
		t.Fatalf("expected Soul Form death_flame (312411) to damage enemy 201 from %d while Ghost is dead, got %d",
			hp201BeforeDeathFlame, bs.States[201].HP)
	}
}

func TestGhostDispatch_EPierceAndSummonHitsAndMissExpiry(t *testing.T) {
	const (
		ghostID uint32 = 8101
		enemyID uint32 = 8102
	)
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "ghost-e-filter", ghostID, 10000038, 500, 500, enemyID, 1000, 500)

	// Place wall, map crate (Type 1), turret (Type 4), base (Type 3), and combat robo between (500,500) and enemy (1000,500).
	bs.Walls = []game.WallRect{{Left: 590, Top: 460, Right: 620, Bottom: 540}}
	bs.NPCs = map[uint32]*game.MapNPC{
		9001: {ID: 9001, Template: 2001, X: 680, Y: 500, HP: 500, MaxHP: 500, Camp: 0, Width: 72, Height: 72, Type: 1, Alive: true},
		9002: {ID: 9002, Template: 1000002, X: 760, Y: 500, HP: 3000, MaxHP: 3000, Camp: 2, Width: 72, Height: 72, Type: 4, Alive: true},
		9003: {ID: 9003, Template: 1000001, X: 830, Y: 500, HP: 5000, MaxHP: 5000, Camp: 2, Width: 72, Height: 72, Type: 3, Alive: true},
		9004: {ID: 9004, Template: 20011, X: 900, Y: 500, HP: 2000, MaxHP: 2000, Camp: 2, Width: 72, Height: 72, Type: 5, PvpKind: "robo", Alive: true},
	}

	// 1. Fire E (short click to 640,500) -> extends to 720px (1220,500), pierces wall+crate+turret+base+robo, hits & pulls enemy 8102!
	enemyHPBefore := bs.States[enemyID].HP
	cap.drain()
	if !c.executeActorSkill(room, ghostID, 10000038, 1, 0, 640, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Ghost E cast to succeed")
	}
	fires := collectSyncFires(t, cap.drain())
	if len(fires) != 1 || fires[0].DestX != 1220 || fires[0].DestY != 500 {
		t.Fatalf("expected Ghost E visual 1562 unclipped to (1220,500) passing props/wall/turret, got %+v", fires)
	}
	for i := 0; i < 16; i++ {
		time.Sleep(65 * time.Millisecond)
		c.processTick(room)
		if !bs.HasActiveBullets() {
			break
		}
	}
	if bs.HasActiveBullets() || bs.States[enemyID].HP >= enemyHPBefore {
		t.Fatalf("expected Ghost E to piece obstacles and hit enemy 8102 (hp %d->%d, active=%v)", enemyHPBefore, bs.States[enemyID].HP, bs.HasActiveBullets())
	}
	for _, id := range []uint32{9001, 9002, 9003, 9004} {
		if bs.NPCs[id].HP != bs.NPCs[id].MaxHP {
			t.Fatalf("expected Ghost E to pierce NPC %d without damaging it (hp=%d/%d)", id, bs.NPCs[id].HP, bs.NPCs[id].MaxHP)
		}
	}
	if ex, _ := rm.GetMemberPos(room.ID, enemyID); ex != 572 {
		t.Fatalf("expected enemy 8102 pulled to 572, got %d", ex)
	}

	// 2. Test summoned NPCs block Ghost E (Kurumi clone 370404, Strange shadow 357201, Kakashi wood 20003 via Kakashi substitute)
	kakashiID := uint32(8103)
	rm.AddMember(room.ID, kakashiID, nil, 2)
	rm.SetMemberTank(room.ID, kakashiID, 10000055)
	kBeh := rm.InitMemberBehavior(room.ID, kakashiID, 10000055)
	rm.SetMemberPos(room.ID, kakashiID, 780, 500)
	bs.AddMember(kakashiID, 2500, 2, 10000055, 780, 500)
	kSub := kBeh.OnTakeDamage(&game.ActorContext{
		RoomID: room.ID, ActorID: kakashiID, TankID: 10000055, Camp: 2, PosX: 780, PosY: 500,
		MaxHP: 2500, PhysArmor: 120, EnergyArmor: 140, Config: game.GetTankConfig(10000055),
		Rescued: true,
	}, ghostID, 100, true)
	c.dispatchActionResult(room, kakashiID, 10000055, 0, kSub)

	var woodNPC *game.MapNPC
	for _, n := range bs.NPCs {
		if n.Template == 20003 && n.OwnerID == kakashiID {
			woodNPC = n
			break
		}
	}
	if woodNPC == nil {
		t.Fatal("expected Kakashi substitute wood 20003 to register in BattleState.NPCs")
	}

	// Move enemy tank 8102 behind summoned NPCs and verify Kurumi clone / Strange shadow / Kakashi wood each intercept Ghost E
	rm.SetMemberPos(room.ID, enemyID, 950, 500)
	summons := []struct {
		name string
		tpl  uint32
		npc  *game.MapNPC
	}{
		{"KakashiWood", 20003, woodNPC},
		{"KurumiClone", 370404, &game.MapNPC{ID: (5 << 26) | 9101, Template: 370404, X: 740, Y: 500, HP: 2000, MaxHP: 2000, Camp: 2, OwnerID: enemyID, Width: 72, Height: 72, Type: 5, PvpKind: "shadow", Alive: true}},
		{"StrangeShadow", 357201, &game.MapNPC{ID: (5 << 26) | 9102, Template: 357201, X: 740, Y: 500, HP: 2000, MaxHP: 2000, Camp: 2, OwnerID: enemyID, Width: 72, Height: 72, Type: 5, PvpKind: "shadow", Alive: true}},
	}
	for _, sm := range summons {
		woodNPC.Alive = false
		if sm.tpl == 20003 {
			woodNPC.Alive = true
			woodNPC.HP = woodNPC.MaxHP
		} else {
			bs.NPCs[sm.npc.ID] = sm.npc
		}
		hpBefore := bs.States[enemyID].HP
		smHPBefore := sm.npc.HP
		bs.ClearSlotCooldown(ghostID, 1)
		nowLoop := time.Now().UnixMilli()
		if !c.executeActorSkill(room, ghostID, 10000038, 1, 0, 950, 500, nowLoop) {
			t.Fatalf("%s: expected Ghost E cast to succeed", sm.name)
		}
		fireMS := time.Now().UnixMilli()
		for step := 1; step <= 20; step++ {
			tTick := fireMS + int64(step)*50
			res := bs.TickAt(tTick, map[uint32]*game.MemberPos{
				ghostID: {X: 500, Y: 500}, enemyID: {X: 950, Y: 500}, kakashiID: {X: 1400, Y: 500},
			})
			c.broadcastTickResult(room, bs, []uint32{ghostID}, res)
			if !bs.HasActiveBullets() {
				break
			}
		}
		if sm.npc.HP >= smHPBefore {
			t.Fatalf("%s: expected Ghost E to stop on and damage summoned NPC (hp %d->%d)", sm.name, smHPBefore, sm.npc.HP)
		}
		if bs.States[enemyID].HP != hpBefore {
			t.Fatalf("%s: expected enemy behind decoy to take 0 damage, lost %d", sm.name, hpBefore-bs.States[enemyID].HP)
		}
		delete(bs.NPCs, sm.npc.ID)
	}
	woodNPC.Alive = false

	// 3. Miss at max range (aim East, no target within 720px): expires cleanly with m_overVec (empty m_blowUpVec)
	rm.SetMemberPos(room.ID, enemyID, 1500, 500)
	bs.ClearSlotCooldown(ghostID, 1)
	missAt := time.Now().UnixMilli()
	if !c.executeActorSkill(room, ghostID, 10000038, 1, 0, 1500, 500, missAt) {
		t.Fatal("expected Ghost E miss cast to succeed")
	}
	var eBullet *game.BulletFlight
	for _, b := range bs.Bullets {
		if b.OwnerID == ghostID && b.Template == 312201 {
			eBullet = b
			break
		}
	}
	if eBullet == nil {
		t.Fatal("expected E bullet registered in BattleState")
	}
	cap.drain()
	expRes := bs.TickAt(eBullet.StartTime+eBullet.LifeMS+50, map[uint32]*game.MemberPos{
		ghostID: {X: 500, Y: 500}, enemyID: {X: 1500, Y: 500}, kakashiID: {X: 1500, Y: 600},
	})
	c.broadcastTickResult(room, bs, []uint32{ghostID}, expRes)
	blownWire, overWire := collectSceneBlownAndExpired(t, cap.drain())
	if len(blownWire) != 0 || len(overWire) != 1 || overWire[0] != eBullet.ID || bs.HasActiveBullets() {
		t.Fatalf("expected missed Ghost E to expire cleanly via m_overVec=[%d] m_blowUpVec=[], got over=%v blown=%v active=%v",
			eBullet.ID, overWire, blownWire, bs.HasActiveBullets())
	}
}

func TestGhostDispatch_SpaceInterruptedByMoveAndHardCC(t *testing.T) {
	const (
		ghostID uint32 = 8201
		enemyID uint32 = 8202
	)
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "ghost-space-int", ghostID, 10000038, 500, 500, enemyID, 650, 500)
	c.session = &game.Session{Character: &game.Character{CharID: ghostID}}
	c.roomID = room.ID

	hasSkillStop312301 := func(frames [][]byte) bool {
		for _, f := range frames {
			msgID, _, body, err := protocol.ParseFrameHeader(f)
			if err != nil || msgID != 1583 || len(body) < 8 {
				continue
			}
			r := protocol.NewReader(body)
			cid, _ := r.GetU32()
			sid, _ := r.GetU32()
			if cid == ghostID && sid == 312301 {
				return true
			}
		}
		return false
	}

	assertCleared := func(label string, frames [][]byte) {
		t.Helper()
		if !hasSkillStop312301(frames) {
			t.Fatalf("%s: expected msg 1583 NotifySkillStop(312301) in %d frames", label, len(frames))
		}
		for _, bid := range []uint32{312331, 312341} {
			if _, ok := bs.States[ghostID].ActiveBuffs[bid]; ok {
				t.Fatalf("%s: expected Ghost buff %d removed", label, bid)
			}
		}
		for _, bid := range []uint32{312311, 312321} {
			if _, ok := bs.States[enemyID].ActiveBuffs[bid]; ok {
				t.Fatalf("%s: expected enemy buff %d removed", label, bid)
			}
		}
	}

	// 1. Cast Space -> send client MoveForward (501) -> channel cancels immediately
	if !c.executeActorSkill(room, ghostID, 10000038, 2, enemyID, 650, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Ghost Space cast to succeed")
	}
	if _, ok := bs.States[enemyID].ActiveBuffs[312311]; !ok {
		t.Fatal("expected 312311 prison buff on target")
	}
	cap.drain()
	mw := protocol.NewWriter()
	mw.PutU16(500)
	mw.PutU16(500)
	mw.PutU8(2)
	mw.PutU32(1)
	if err := c.handleFrame(protocol.BuildFrame(protocol.MsgRequestMoveForward, 1, mw.Bytes())); err != nil {
		t.Fatalf("handleFrame move failed: %v", err)
	}
	assertCleared("MoveForward", cap.drain())

	// Ensure delayed 500ms tick after move cancel deals 0 damage
	hpAfterMoveCancel := bs.States[enemyID].HP
	c.dispatchActionResult(room, ghostID, 10000038, 0, rm.GetMemberBehavior(room.ID, ghostID, 10000038).OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: ghostID, TankID: 10000038, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000038),
	}, time.Now().UnixMilli()+600))
	if bs.States[enemyID].HP != hpAfterMoveCancel {
		t.Fatalf("expected 0 Space damage ticks after move cancel, lost %d", hpAfterMoveCancel-bs.States[enemyID].HP)
	}

	// 2. Interrupt by Stun / Airborne (EffectType 30, buff 339315) AND Silence (EffectType 66, buff 312212) via processTick
	for _, cc := range []struct {
		name   string
		buffID uint32
	}{
		{"StunOrAirborne", 339315},
		{"Silence", 312212},
	} {
		bs.ClearSlotCooldown(ghostID, 2)
		nowSp := time.Now().UnixMilli()
		if !c.executeActorSkill(room, ghostID, 10000038, 2, enemyID, 650, 500, nowSp) {
			t.Fatalf("%s: expected Ghost Space recast to succeed", cc.name)
		}
		cap.drain()
		nowCC := time.Now().UnixMilli()
		bs.ApplyBuff(game.BuffEvent{TargetID: ghostID, TemplateID: cc.buffID, InstID: cc.buffID, Stacks: 1, DurationMS: 1000}, enemyID, nowCC)
		c.processTick(room)
		assertCleared(cc.name, cap.drain())
		bs.ApplyBuff(game.BuffEvent{TargetID: ghostID, TemplateID: cc.buffID, InstID: cc.buffID, Remove: true}, enemyID, nowCC+10)
	}
}
