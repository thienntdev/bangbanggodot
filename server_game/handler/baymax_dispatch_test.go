package handler

import (
	"sync"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type bmCapFrame struct {
	data []byte
}

type bmCapSender struct {
	mu     sync.Mutex
	frames []bmCapFrame
}

func (s *bmCapSender) Send(data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := append([]byte(nil), data...)
	s.frames = append(s.frames, bmCapFrame{data: cp})
	return nil
}

func (s *bmCapSender) Close() {
}

func (s *bmCapSender) drain() []bmCapFrame {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.frames
	s.frames = nil
	return out
}

func hasBaymaxSkillStop(frames []bmCapFrame, charID, skillID uint32) bool {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f.data)
		if err != nil || msgID != 1583 {
			continue
		}
		r := protocol.NewReader(body)
		cid, err1 := r.GetU32()
		sid, err2 := r.GetU32()
		if err1 == nil && err2 == nil && cid == charID && sid == skillID {
			return true
		}
	}
	return false
}

func hasBaymaxSyncFire(frames []bmCapFrame, shooterID, tpl uint32) bool {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f.data)
		if err != nil || msgID != protocol.MsgSyncSceneData || len(body) < 22 {
			continue
		}
		r := protocol.NewReader(body)
		mc, err0 := r.GetU16()
		if err0 != nil || mc != 0 {
			continue
		}
		fc, err1 := r.GetU16()
		if err1 != nil || fc == 0 {
			continue
		}
		for i := uint16(0); i < fc; i++ {
			_, _ = r.GetU32()
			sid, _ := r.GetU32()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			btpl, eTpl := r.GetU32()
			if eTpl == nil && sid == shooterID && btpl == tpl {
				return true
			}
		}
	}
	return false
}

func setupBaymaxDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState, *bmCapSender) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &bmCapSender{}
	broadcast.Register(101, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("baymax-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000073)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)

	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000073)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)

	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 900, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	roomMgr.SetMemberPos(room.ID, 203, 1150, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3075, 1, 10000073, 500, 500)
	bs.AddMember(102, 1000, 1, 10000019, 900, 500)
	bs.AddMember(202, 5000, 2, 10000019, 700, 500)
	bs.AddMember(203, 5000, 2, 10000019, 1150, 500)
	bs.SetMemberMP(101, 100, 100, 5, 1000)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	spCtx := &game.ActorContext{
		RoomID: 1, ActorID: 101, TankID: 10000073, Camp: 1, PosX: 500, PosY: 500,
		HP: 3075, MaxHP: 3075, MP: 100, HasMP: true, Config: game.GetTankConfig(10000073),
	}
	beh.OnSpawn(spCtx)
	sp := beh.(*game.BaymaxBehavior).OnSpawnResult(spCtx)
	c.dispatchActionResult(room, 101, 10000073, 0, sp)
	cap.drain()
	return c, room, bs, cap
}

func stepBaymaxRoomTick(c *WSConn, room *game.Room, bs *game.BattleState, nowMS int64) {
	members := c.roomMgr.GetMembers(room.ID)
	pos := make(map[uint32]*game.MemberPos, len(members))
	for _, mid := range members {
		x, y := c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
		pos[mid] = &game.MemberPos{X: x, Y: y}
	}
	res := bs.TickAt(nowMS, pos)
	c.broadcastTickResult(room, bs, members, res)

	actors := c.buildActorSnapshots(room, bs, pos)
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000073)
	st := bs.GetMemberState(101)
	if st == nil {
		return
	}
	tCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000073, Camp: 1,
		PosX: pos[101].X, PosY: pos[101].Y,
		HP: st.HP, MaxHP: st.MaxHP, MP: st.MP, HasMP: true,
		AttackerDead:  !st.Alive,
		PhysAttack:    bs.GetEffectivePhysAttack(101, nowMS),
		Config:        game.GetTankConfig(10000073),
		Actors:        actors,
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		CanCastSlot:   func(slot uint8) bool { return bs.CanCastSlot(101, slot, nowMS) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, nowMS) },
		BuffVersion:   func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) },
	}
	tRes := beh.OnTick(tCtx, nowMS)
	if tRes.HasEffects() {
		c.dispatchActionResult(room, 101, 10000073, 255, tRes)
	}
}

func TestBaymaxDispatch_PassiveEmergencyAllyAndSlot0ScaledCD(t *testing.T) {
	c, room, bs, _ := setupBaymaxDispatchRoom(t)
	now := time.Now().UnixMilli()

	// 1. Slot 0 basic enforces scaled 1250ms CD via BasicFireCooldownMS (NOT blocked at cdEnd, blocked at cdEnd-1 & 1000ms)
	if !c.executeActorSkill(room, 101, 10000073, 0, 0, 700, 500, now) {
		t.Fatal("expected Baymax basic fire to succeed")
	}
	cdEnd := bs.GetActiveCooldowns(101, now)[0]
	if cdEnd < now+1250 || cdEnd > now+1350 {
		t.Fatalf("expected scaled Slot 0 CD near now+1250ms, got +%dms", cdEnd-now)
	}
	if c.executeActorSkill(room, 101, 10000073, 0, 0, 700, 500, now+1000) {
		t.Fatal("expected Baymax basic before 1250ms rejected")
	}
	if !c.executeActorSkill(room, 101, 10000073, 0, 0, 700, 500, cdEnd) {
		t.Fatal("expected Baymax basic at cdEnd to succeed")
	}

	// 2. Passive 347101 rescues low-HP ally 102 within 360px on tick + halves real AoE damage via 347104
	c.roomMgr.SetMemberPos(room.ID, 102, 720, 500)
	bs.SetHP(102, 200) // 20% of 1000 <= 30%
	stepBaymaxRoomTick(c, room, bs, cdEnd+50)
	if bs.States[102].HP != 1000 || !bs.HasBuffFromCaster(102, 347104, 101, cdEnd+50) || !bs.HasBuffFromCaster(101, 347103, 101, cdEnd+50) {
		t.Fatalf("expected passive 347101 to heal 102->1000 and apply 347104/347103, got hp=%d dr=%v cd=%v",
			bs.States[102].HP, bs.HasBuffFromCaster(102, 347104, 101, cdEnd+50), bs.HasBuffFromCaster(101, 347103, 101, cdEnd+50))
	}
	// Real damage under 347104 is halved vs unbuffed
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape: "circle", TargetID: 102, StartX: 720, StartY: 500, Radius: 100, School: "physical", DamageMult: 1.0,
	}, map[uint32]*game.MemberPos{202: {X: 700, Y: 500}, 102: {X: 720, Y: 500}}, cdEnd+60)
	drLoss := 1000 - bs.States[102].HP
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 102, TemplateID: 347104}, 101, cdEnd+70)
	bs.SetHP(102, 1000)
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape: "circle", TargetID: 102, StartX: 720, StartY: 500, Radius: 100, School: "physical", DamageMult: 1.0,
	}, map[uint32]*game.MemberPos{202: {X: 700, Y: 500}, 102: {X: 720, Y: 500}}, cdEnd+70)
	baseLoss := 1000 - bs.States[102].HP
	if drLoss <= 0 || drLoss >= baseLoss {
		t.Fatalf("expected 347104 DR to cut AoE HP loss (%d < %d)", drLoss, baseLoss)
	}

	// 3. Immediate OnAllyTakeDamage proc (without OnTick!): fresh room where enemy 202 drops ally 102 <= 30%
	c2, room2, bs2, _ := setupBaymaxDispatchRoom(t)
	bs2.SetHP(102, 400) // drop below 30% (<=300) on non-lethal enemy AreaHit without any OnTick call
	c2.roomMgr.SetMemberPos(room2.ID, 101, 500, 500)
	c2.roomMgr.SetMemberPos(room2.ID, 102, 720, 500)
	c2.roomMgr.SetMemberPos(room2.ID, 202, 700, 500)
	c2.dispatchActionResult(room2, 202, 10000019, 1, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", TargetID: 102, StartX: 700, StartY: 500, Radius: 150, School: "physical", RawOverride: 250,
		}},
	})
	chkNow := time.Now().UnixMilli()
	if bs2.States[102].HP <= 400 || !bs2.HasBuffFromCaster(102, 347104, 101, chkNow) {
		t.Fatalf("expected immediate OnAllyTakeDamage passive 347101 heal + 347104 DR before OnTick, got hp=%d dr=%v",
			bs2.States[102].HP, bs2.HasBuffFromCaster(102, 347104, 101, chkNow))
	}
}

func TestBaymaxDispatch_EBombRadialPushAnd25MPRefund(t *testing.T) {
	c, room, bs, cap := setupBaymaxDispatchRoom(t)
	now := time.Now().UnixMilli()
	bs.SetMemberMP(101, 40, 100, 0, 0)
	c.roomMgr.SetMemberPos(room.ID, 202, 650, 500) // left of 700
	c.roomMgr.SetMemberPos(room.ID, 203, 750, 500) // right of 700

	cap.drain()
	hp202Pre, hp203Pre := bs.States[202].HP, bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000073, 1, 0, 700, 500, now) {
		t.Fatal("expected E cast to succeed")
	}
	if !hasBaymaxSyncFire(cap.drain(), 101, 347201) {
		t.Fatal("expected E cast to emit 1562 SyncSceneFire for 347201 (exhibit 53031)")
	}
	// Fire speed scaled by pace=0.80 -> ~625ms flight; step at +660ms triggers BlowOnEnd + OnEnd detonation
	stepBaymaxRoomTick(c, room, bs, time.Now().UnixMilli()+660)

	// Both enemies took 2.0x physical HP loss & pushed radially outward (202 < 650, 203 > 750)
	if bs.States[202].HP >= hp202Pre || bs.States[203].HP >= hp203Pre {
		t.Fatalf("expected E bomb to damage both enemies (%d->%d, %d->%d)", hp202Pre, bs.States[202].HP, hp203Pre, bs.States[203].HP)
	}
	x202, _ := c.roomMgr.GetMemberPos(room.ID, 202)
	x203, _ := c.roomMgr.GetMemberPos(room.ID, 203)
	if x202 >= 650 || x203 <= 750 {
		t.Fatalf("expected radial push outward from (700,500), got x202=%d x203=%d", x202, x203)
	}

	// Verify 347214 ticks +5 MP x 5 = +25 MP ONLY (total 65, NOT +50 = 90)
	afterHit := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(101, 347214, 101, afterHit) {
		t.Fatal("expected 347214 MP refund buff applied")
	}
	for i := int64(1); i <= 5; i++ {
		stepBaymaxRoomTick(c, room, bs, afterHit+i*210)
	}
	if bs.States[101].MP != 65 {
		t.Fatalf("expected 40 + 25 = 65 MP after 5 ticks of 347214 (no double refund), got %d", bs.States[101].MP)
	}

	// Verify map buff 10400233 (+15% skill bullet flight speed) detonates E bomb faster (~544ms < 625ms)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 10400233, Stacks: 1, DurationMS: 10000}, 0, afterHit+1100)
	bs.ClearSlotCooldown(101, 1)
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	hp202Map := bs.States[202].HP
	tMapCast := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000073, 1, 0, 700, 500, tMapCast) {
		t.Fatal("expected 2nd E cast under 10400233 to succeed")
	}
	stepBaymaxRoomTick(c, room, bs, time.Now().UnixMilli()+560)
	if bs.States[202].HP >= hp202Map {
		t.Fatalf("expected 10400233 (+15%% flight speed) to detonate E bomb by +560ms (%d -> %d)", hp202Map, bs.States[202].HP)
	}
}

func TestBaymaxDispatch_SpaceLiveMovingAllyChaseShieldAndInterrupt(t *testing.T) {
	c, room, bs, cap := setupBaymaxDispatchRoom(t)
	now := time.Now().UnixMilli()

	// 1. Cast Space on ally 102 then interrupt mid-windup with Silence/Ban (334411) -> SkillStop 347301 + 347303 guard removed
	if !c.executeActorSkill(room, 101, 10000073, 2, 102, 900, 500, now) {
		t.Fatal("expected Space windup cast to succeed")
	}
	if !bs.HasBuffFromCaster(102, 347303, 101, now+10) {
		t.Fatal("expected 347303 remote guard on ally 102 during windup")
	}
	cap.drain()
	c.dispatchActionResult(room, 202, 10000059, 10, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 334411, Stacks: 1, DurationMS: 1000}},
	})
	if !hasBaymaxSkillStop(cap.drain(), 101, 347301) || bs.HasBuffFromCaster(102, 347303, 101, time.Now().UnixMilli()) {
		t.Fatal("expected enemy silence/ban to interrupt Space windup with SkillStop 347301 and clear 347303 guard")
	}
	bs.Cleanse(101, time.Now().UnixMilli())
	bs.ClearSlotCooldown(101, 2)

	// 2. Live chase test: ally 102 walks from (900,500) -> (1100,500) over 800ms while Baymax chases from (500,500)
	// Enemy 202 sits on path at (700,500); enemy 203 sits at (1180,500) near landing
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 102, 900, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	c.roomMgr.SetMemberPos(room.ID, 203, 1180, 500)
	now2 := time.Now().UnixMilli()
	c.roomMgr.SetMemberMotion(room.ID, 102, 900, 500, 1100, 500, now2, 800)

	hp202Pre := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000073, 2, 102, 900, 500, now2) {
		t.Fatal("expected 2nd Space cast on moving ally 102 to succeed")
	}
	// At t=200ms during windup, verify enemy hasn't been hit yet!
	time.Sleep(200 * time.Millisecond)
	if bs.States[202].HP != hp202Pre {
		t.Fatalf("expected 202 unharmed during 500ms Space windup, got %d->%d", hp202Pre, bs.States[202].HP)
	}
	// Wait for 500ms windup + ~1s flight across 600px at scaled 576px/s -> arrival at ally's live (1100,500)
	time.Sleep(1550 * time.Millisecond)
	bx, _ := c.roomMgr.GetMemberPos(room.ID, 101)
	if bx < 1050 {
		t.Fatalf("expected Baymax to follow moving ally 102 to ~1100 (NOT old 900), landed at x=%d", bx)
	}
	if bs.States[202].HP >= hp202Pre {
		t.Fatalf("expected Space dash collision to deal 2.66x HP loss to 202 along path (%d->%d)", hp202Pre, bs.States[202].HP)
	}
	if bs.States[101].Shield != 1538 || bs.States[102].Shield != 1538 {
		t.Fatalf("expected BOTH Baymax & ally 102 (MaxHP=1000) to receive 50%% Baymax MaxHP (1538) shield, got 101=%d 102=%d",
			bs.States[101].Shield, bs.States[102].Shield)
	}
	if !bs.HasBuffFromCaster(101, 347324, 101, time.Now().UnixMilli()) || bs.HasBuffFromCaster(102, 347303, 101, time.Now().UnixMilli()) {
		t.Fatal("expected 347324 Super Warrior form active and 347303 guard removed on arrival")
	}
	x203, _ := c.roomMgr.GetMemberPos(room.ID, 203)
	if x203 <= 1180 {
		t.Fatalf("expected arrival radial push on 203 near (1100,500), got x203=%d", x203)
	}

	// Form pulse at +500ms deals 0.5x HP loss + 72px push
	c.roomMgr.SetMemberPos(room.ID, 203, 1180, 500)
	hp203Pre := bs.States[203].HP
	stepBaymaxRoomTick(c, room, bs, time.Now().UnixMilli()+550)
	if bs.States[203].HP >= hp203Pre {
		t.Fatalf("expected Super Warrior pulse to deal 0.5x HP loss to 203 (%d->%d)", hp203Pre, bs.States[203].HP)
	}

	// 3. Mid-dash (MoveType=3) Root interrupt (331204): freezes movement, clears 347303, emits SkillStop 347301, blocks arrival 347324
	resetT := time.Now().UnixMilli()
	bs.Cleanse(101, resetT)
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 101, TemplateID: 347324}, 101, resetT)
	bs.ClearSlotCooldown(101, 2)
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 102, 1700, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 200, 200)
	c.roomMgr.SetMemberPos(room.ID, 203, 250, 200)
	if !c.executeActorSkill(room, 101, 10000073, 2, 102, 1700, 500, resetT) {
		t.Fatal("expected 3rd Space cast for mid-dash interrupt to succeed")
	}
	// Wait past 500ms windup into active MoveType=3 flight (~200ms into 2s dash)
	time.Sleep(720 * time.Millisecond)
	midX, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if midX <= 520 || midX >= 1200 {
		t.Fatalf("expected Baymax mid-dash along (500->1700), got midX=%d", midX)
	}
	cap.drain()
	c.dispatchActionResult(room, 202, 10000056, 2, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 331204, Stacks: 1, DurationMS: 1000}},
	})
	frames3 := cap.drain()
	if !hasBaymaxSkillStop(frames3, 101, 347301) || bs.HasBuffFromCaster(102, 347303, 101, time.Now().UnixMilli()) {
		t.Fatal("expected mid-dash Root 331204 to emit SkillStop 347301 and clear 347303 guard")
	}
	time.Sleep(1600 * time.Millisecond)
	afterStopX, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if afterStopX >= 1200 || bs.HasBuffFromCaster(101, 347324, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected mid-dash Root to freeze Baymax before ally & prevent arrival form 347324, got x=%d", afterStopX)
	}
}

func TestBaymaxDispatch_RLinkDualHealMPCostToggleAndDeathBreak(t *testing.T) {
	c, room, bs, _ := setupBaymaxDispatchRoom(t)
	now := time.Now().UnixMilli()
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 102, 700, 500)
	bs.SetHP(101, 1500)
	bs.SetHP(102, 400)
	bs.SetMemberMP(101, 50, 100, 0, 0)

	// Cast R: deducts 20 MP via SkillConfig MPCost -> MP=30
	if !c.executeActorSkill(room, 101, 10000073, 10, 102, 700, 500, now) {
		t.Fatal("expected R link cast to succeed")
	}
	if bs.States[101].MP != 30 || !bs.HasBuffFromCaster(102, 347401, 101, now+10) || !bs.HasBuffFromCaster(101, 347402, 101, now+10) {
		t.Fatalf("expected 20 MP cost and 347401/347402 applied, got MP=%d", bs.States[101].MP)
	}

	// Tick at +1050ms: consumes 10 MP (30->20) & heals BOTH 101 and 102 by 220 HP
	stepBaymaxRoomTick(c, room, bs, now+1050)
	if bs.States[101].MP != 20 || bs.States[101].HP != 1720 || bs.States[102].HP != 620 {
		t.Fatalf("expected dual R heal (+220 each) and 10 MP drain, got MP=%d 101=%d 102=%d",
			bs.States[101].MP, bs.States[101].HP, bs.States[102].HP)
	}

	// Toggle before 1000ms wall-clock lockout is blocked
	if c.executeActorSkill(room, 101, 10000073, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R manual toggle before 1000ms lockout to be blocked")
	}

	// Manual toggle break after 1000ms lockout works EVEN WHILE stunned/silenced (334411); fresh R cast while CC'd stays blocked!
	time.Sleep(1050 * time.Millisecond)
	ccT := time.Now().UnixMilli()
	c.dispatchActionResult(room, 202, 10000059, 10, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 334411, Stacks: 1, DurationMS: 3000}},
	})
	if !c.executeActorSkill(room, 101, 10000073, 10, 0, 500, 500, ccT+10) {
		t.Fatal("expected R manual toggle cancel after 1000ms lockout to succeed EVEN while silenced/stunned (334411)")
	}
	if bs.States[101].MP != 20 || bs.HasBuffFromCaster(102, 347401, 101, ccT+50) || bs.HasBuffFromCaster(101, 347402, 101, ccT+50) {
		t.Fatalf("expected R toggle break under CC free of MP cost and buffs cleared, got MP=%d", bs.States[101].MP)
	}
	if c.executeActorSkill(room, 101, 10000073, 10, 102, 700, 500, ccT+1200) {
		t.Fatal("expected initial R link cast while still under CC (334411) to be blocked")
	}
	bs.Cleanse(101, time.Now().UnixMilli())

	// Re-link and verify ally death breaks tether immediately via dispatchActionResult / OnTargetDeath
	bs.ClearSlotCooldown(101, 10)
	bs.SetMemberMP(101, 50, 100, 0, 0)
	now2 := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000073, 10, 102, 700, 500, now2) {
		t.Fatal("expected 2nd R link cast to succeed")
	}
	// Kill ally 102 -> OnTargetDeath removes 347402 & restores slot 10 cleanly
	bs.SetHP(102, 10)
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape: "circle", TargetID: 102, StartX: 700, StartY: 500, Radius: 120, School: "physical", RawOverride: 2000,
		}},
	})
	if bs.HasBuffFromCaster(101, 347402, 101, time.Now().UnixMilli()) {
		t.Fatal("expected 347402 swap buff cleared immediately when linked ally 102 died")
	}
}
