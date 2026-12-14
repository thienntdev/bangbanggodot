package handler

import (
	"encoding/binary"
	"sync"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type deadpoolCapSender struct {
	mu     sync.Mutex
	frames [][]byte
}

func (s *deadpoolCapSender) Send(frame []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(frame))
	copy(cp, frame)
	s.frames = append(s.frames, cp)
	return nil
}

func (s *deadpoolCapSender) Close() {}

func (s *deadpoolCapSender) TakeAll() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.frames
	s.frames = nil
	return out
}

func decodeU16FrameType(frame []byte) int16 {
	if len(frame) < 4 {
		return 0
	}
	return int16(binary.LittleEndian.Uint16(frame[2:4]))
}

func TestDeadpoolDispatch_E1MarkE2AndSpaceNearest(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap101 := &deadpoolCapSender{}
	broadcast.Register(101, cap101)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("deadpool-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000070)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000070)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 100, 500)
	roomMgr.SetMemberPos(room.ID, 201, 560, 500)
	roomMgr.SetMemberPos(room.ID, 202, 1500, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3250, 1, 10000070, 100, 500)
	bs.AddMember(201, 3250, 2, 10000001, 560, 500)
	bs.AddMember(202, 3250, 2, 10000001, 1500, 500)
	bs.Walls = []game.WallRect{{Left: 200, Top: 450, Right: 220, Bottom: 550}}
	bs.MoveWalls = bs.Walls
	bs.NPCs = make(map[uint32]*game.MapNPC)
	bs.NPCs[9001] = &game.MapNPC{ID: 9001, Template: 1001, X: 280, Y: 500, HP: 100, MaxHP: 100, Camp: 0, Width: 72, Height: 72, Type: 1, Alive: true}
	bs.NPCs[9003] = &game.MapNPC{ID: 9003, Template: 1003, X: 380, Y: 500, HP: 2000, MaxHP: 2000, Camp: 2, Width: 72, Height: 72, Type: 4, Alive: true}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// 1. Cast E1 (slot 1) -> sets 6000ms CD, emits 1572, pierces wall + crate + turret and marks 201
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000070, 1, 0, 400, 500, now) {
		t.Fatalf("expected Deadpool E1 to execute")
	}
	framesE1 := cap101.TakeAll()
	sawE1CD := false
	for _, fr := range framesE1 {
		if decodeU16FrameType(fr) == protocol.MsgNotifySkillCoolTime && len(fr) >= 34 {
			r := protocol.NewReader(fr[8:])
			sk, _ := r.GetU32()
			slot, _ := r.GetU8()
			_, _ = r.GetI8()
			lo, _ := r.GetU32()
			hi, _ := r.GetU32()
			endMS := uint64(hi)<<32 | uint64(lo)
			if slot == 1 && sk == 344201 && int64(endMS) > now {
				sawE1CD = true
			}
		}
	}
	if !sawE1CD {
		t.Fatalf("expected wire 1572 cooldown packet for E1 (344201, slot 1)")
	}

	// Step bullet flight through wall, crate 9001, and turret 9003 to hit enemy 201
	pos101 := &game.MemberPos{X: 100, Y: 500}
	pos201 := &game.MemberPos{X: 560, Y: 500}
	pos202 := &game.MemberPos{X: 1500, Y: 500}
	positions := map[uint32]*game.MemberPos{101: pos101, 201: pos201, 202: pos202}
	var e1Hits []game.BulletHitEvent
	for dt := int64(50); dt <= 750; dt += 50 {
		tickRes := bs.TickAt(now+dt, positions)
		e1Hits = append(e1Hits, tickRes.BulletHits...)
	}
	if bs.NPCs[9001].HP != 100 || bs.NPCs[9003].HP != 2000 {
		t.Fatalf("expected E1 to pierce crate & turret without damaging them, got crate=%d turret=%d", bs.NPCs[9001].HP, bs.NPCs[9003].HP)
	}
	if bs.States[201].HP >= 3250 || len(e1Hits) != 1 || e1Hits[0].TargetID != 201 {
		t.Fatalf("expected E1 bullet to hit enemy 201, HP=%d hits=%+v", bs.States[201].HP, e1Hits)
	}
	// Dispatch OnBulletHit like processTick does
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000070)
	hitRes := beh.OnBulletHit(&game.ActorContext{ActorID: 101, TankID: 10000070, Camp: 1, PosX: 100, PosY: 500}, 344201, 201)
	c.dispatchActionResult(room, 101, 10000070, 0, hitRes)
	_ = cap101.TakeAll()
	if !bs.HasBuffFromCaster(201, 344211, 101, now+600) {
		t.Fatalf("expected mark 344211 on enemy 201")
	}
	// Server cooldown for slot 1 MUST still be preserved beneath E2 swap!
	if !bs.IsSlotOnCooldown(101, 1, now+600) {
		t.Fatalf("expected server slot 1 cooldown to remain active after E1->E2 swap (KeepServerCooldown)")
	}

	// 2. Cast E2 (slot 1): enemy 201 moves before +50ms delay executes; E2 blinks to live pos, removes 344211, and keeps E1 on CD!
	if !c.executeActorSkill(room, 101, 10000070, 1, 201, 560, 500, now+650) {
		t.Fatalf("expected Deadpool E2 recast to execute while E1 CD is active")
	}
	roomMgr.SetMemberPos(room.ID, 201, 610, 500)
	time.Sleep(100 * time.Millisecond)
	px, py := roomMgr.GetMemberPos(room.ID, 101)
	if px != 610 || py != 500 {
		t.Fatalf("expected E2 to blink Deadpool to live target pos (610,500), got (%d,%d)", px, py)
	}
	if bs.HasBuffFromCaster(201, 344211, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected mark 344211 to be REMOVED from enemy 201 after E2 recast")
	}
	if !bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatalf("expected slot 1 (E1) to remain ON cooldown after E2 recast")
	}
	// Confirm cannot cast E1 again immediately while still on remaining cooldown!
	if c.executeActorSkill(room, 101, 10000070, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected immediate E1 recast to be blocked by remaining cooldown")
	}
	// Confirm 1579 swap back to 344201 carried non-zero nEndTime
	sawSwapBackCD := false
	for _, fr := range cap101.TakeAll() {
		if decodeU16FrameType(fr) == protocol.MsgNotifySwapSkill && len(fr) >= 30 {
			r := protocol.NewReader(fr[8:])
			sk, _ := r.GetU32()
			slot, _ := r.GetU8()
			_, _ = r.GetI8()
			lo, _ := r.GetU32()
			hi, _ := r.GetU32()
			endMS := uint64(hi)<<32 | uint64(lo)
			if slot == 1 && sk == 344201 && int64(endMS) > time.Now().UnixMilli() {
				sawSwapBackCD = true
			}
		}
	}
	if !sawSwapBackCD {
		t.Fatalf("expected 1579 swap-back packet for 344201 with non-zero nEndTime")
	}

	// 3. Space (slot 2): empty-air target=0 out of range must NOT cast or start CD; then move in range -> snaps & pushes
	roomMgr.SetMemberPos(room.ID, 101, 100, 1400)
	if c.executeActorSkill(room, 101, 10000070, 2, 0, 200, 1400, time.Now().UnixMilli()) {
		t.Fatalf("expected Space with no enemy within 168px NOT to execute")
	}
	if bs.IsSlotOnCooldown(101, 2, time.Now().UnixMilli()) {
		t.Fatalf("expected rejected empty Space NOT to put slot 2 on cooldown")
	}
	roomMgr.SetMemberPos(room.ID, 101, 610, 500)
	hpBeforeSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000070, 2, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Deadpool Space to execute")
	}
	if bs.States[201].HP >= hpBeforeSp {
		t.Fatalf("expected Deadpool Space to damage enemy 201, before=%d after=%d", hpBeforeSp, bs.States[201].HP)
	}

	// 4. R (slot 10): emits 1572 with 8000ms CD, prevents recast on CD, and triggers full rescue + 1s vanish + 50% revive
	rNow := time.Now().UnixMilli()
	_ = cap101.TakeAll()
	if !c.executeActorSkill(room, 101, 10000070, 10, 0, 0, 0, rNow) {
		t.Fatalf("expected Deadpool R (slot 10) to execute")
	}
	sawRCD := false
	for _, fr := range cap101.TakeAll() {
		if decodeU16FrameType(fr) == protocol.MsgNotifySkillCoolTime && len(fr) >= 34 {
			r := protocol.NewReader(fr[8:])
			sk, _ := r.GetU32()
			slot, _ := r.GetU8()
			_, _ = r.GetI8()
			lo, _ := r.GetU32()
			hi, _ := r.GetU32()
			endMS := uint64(hi)<<32 | uint64(lo)
			if slot == 10 && sk == 344101 && int64(endMS) >= rNow+7500 {
				sawRCD = true
			}
		}
	}
	if !sawRCD || !bs.IsSlotOnCooldown(101, 10, rNow+100) {
		t.Fatalf("expected R slot 10 wire 1572 cooldown & server cooldown active")
	}
	if c.executeActorSkill(room, 101, 10000070, 10, 0, 0, 0, rNow+100) {
		t.Fatalf("expected R recast while on 8s CD to be rejected")
	}
	if _, ok := bs.States[101].ActiveBuffs[344101]; !ok {
		t.Fatalf("expected Deadpool R rescue window buff 344101")
	}

	// Deal lethal AOE damage (primary + ExtraTrue) while 344101 active -> must rescue and enter 1s vanish -> then revive
	bs.SetHP(101, 80)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape:             "circle",
			StartX:            610,
			StartY:            500,
			DestX:             610,
			DestY:             500,
			Radius:            200,
			School:            "true",
			RawOverride:       500,
			ExtraTrueMaxHPPct: 0.50,
		}},
	})
	if !bs.IsAlive(101) || bs.States[101].HP != 1 {
		t.Fatalf("expected Deadpool rescued at HP=1 during R window, Alive=%v HP=%d", bs.IsAlive(101), bs.States[101].HP)
	}
	if _, ok := bs.States[101].ActiveBuffs[344104]; !ok {
		t.Fatalf("expected banish buff 344104 during 1s rebirth")
	}
	// External heal during 344104 must be blocked
	if _, _, healed := bs.HealMaxHPPct(101, 0.25, time.Now().UnixMilli()); healed {
		t.Fatalf("expected external heal blocked during 344104 vanish")
	}
	// Wait for +1000ms rebirth callback to fire -> removes 344104, heals 50% MaxHP, grants 344106..344113 + spawns 344107
	time.Sleep(1100 * time.Millisecond)
	afterNow := time.Now().UnixMilli()
	if _, ok := bs.States[101].ActiveBuffs[344104]; ok {
		t.Fatalf("expected 344104 vanish removed after 1000ms rebirth")
	}
	if bs.States[101].HP < bs.States[101].MaxHP/2 {
		t.Fatalf("expected ~50%% MaxHP heal after rebirth, got HP=%d MaxHP=%d", bs.States[101].HP, bs.States[101].MaxHP)
	}
	if !bs.HasBuffFromCaster(101, 344108, 101, afterNow) || !bs.HasBuffFromCaster(101, 344111, 101, afterNow) || !bs.HasBuffFromCaster(101, 344112, 101, afterNow) {
		t.Fatalf("expected post-rebirth buffs 344108/344111/344112 active, got %+v", bs.States[101].ActiveBuffs)
	}
	saw344107 := false
	for _, fr := range cap101.TakeAll() {
		if decodeU16FrameType(fr) == protocol.MsgNotifyAddObject && len(fr) >= 20 {
			r := protocol.NewReader(fr[8:])
			_, _ = r.GetU32()
			_, _ = r.GetU32()
			tpl, _ := r.GetU32()
			if tpl == 344107 {
				saw344107 = true
			}
		}
	}
	if !saw344107 {
		t.Fatalf("expected MsgNotifyAddObject (1556) for dpObjRebirth 344107 on rebirth completion")
	}

	// 5. Real death with 1 stack of 344111 (-10% respawn) must broadcast 1553 with 4500ms (not raw 5000ms)
	_ = cap101.TakeAll()
	bs.SetHP(101, 50)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		AreaHits: []game.AreaHitEvent{{
			Shape:       "circle",
			StartX:      610,
			StartY:      500,
			DestX:       610,
			DestY:       500,
			Radius:      200,
			School:      "true",
			RawOverride: 5000,
		}},
	})
	if bs.IsAlive(101) {
		t.Fatalf("expected Deadpool 101 to die after rescue window expired")
	}
	sawReduced1553 := false
	for _, fr := range cap101.TakeAll() {
		if decodeU16FrameType(fr) == protocol.MsgNotifyRespawnTimer && len(fr) >= 16 {
			r := protocol.NewReader(fr[8:])
			uid, _ := r.GetU32()
			delay, _ := r.GetI32()
			if uid == 101 && delay == 4500 {
				sawReduced1553 = true
			}
		}
	}
	if !sawReduced1553 {
		t.Fatalf("expected wire 1553 (MsgNotifyRespawnTimer) with reduced delay 4500ms")
	}
}
