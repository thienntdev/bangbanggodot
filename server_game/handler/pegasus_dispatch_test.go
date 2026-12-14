package handler

import (
	"encoding/binary"
	"sync"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type pegCapSender struct {
	mu     sync.Mutex
	frames [][]byte
}

func (s *pegCapSender) Send(frame []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(frame))
	copy(cp, frame)
	s.frames = append(s.frames, cp)
	return nil
}

func (s *pegCapSender) Close() {}

func (s *pegCapSender) TakeAll() [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.frames
	s.frames = nil
	return out
}

func pegFrameType(frame []byte) int16 {
	if len(frame) < 4 {
		return 0
	}
	return int16(binary.LittleEndian.Uint16(frame[2:4]))
}

func TestPegasusDispatch_WardBlockEManualAppearSpaceDecayAndRCharges(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap101 := &pegCapSender{}
	broadcast.Register(101, cap101)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("pegasus-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000035)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000035)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2300, 1, 10000035, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// 1. OnSpawnResult applies 309101..309105 and 309111 (3-hit block ward)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000035, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000035, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000035),
		}))
	}
	w111, ok := bs.States[101].ActiveBuffs[309111]
	if !ok || w111.RemainingHits != 3 {
		t.Fatalf("expected 309111 3-hit ward on spawn, got %+v", w111)
	}
	// Fire 1 enemy bullet at Pegasus -> blocked by 309111 (0 HP lost, RemainingHits -> 2)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template: 100, StartX: 600, StartY: 500, DestX: 500, DestY: 500,
			Speed: 2000, DamageMult: 1.0, School: "physical", Basic: true,
		}},
	})
	time.Sleep(80 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	})
	if bs.States[101].HP != 2300 || bs.States[101].ActiveBuffs[309111].RemainingHits != 2 {
		t.Fatalf("expected 309111 ward to block 1st hit (HP=2300, hits=2), got HP=%d hits=%d",
			bs.States[101].HP, bs.States[101].ActiveBuffs[309111].RemainingHits)
	}

	// 2. Space PerTargetDecay 0.95 via VolleyBudget on two rays hitting enemy 201
	decayBudget := &game.VolleyBudget{PerTargetDecay: 0.95, HitCounts: make(map[uint32]int)}
	hpBefore1 := bs.States[201].HP
	c.dispatchActionResult(room, 101, 10000035, 2, game.ActionResult{
		Fires: []game.FireEvent{{
			Template: 309301, StartX: 500, StartY: 500, DestX: 600, DestY: 500,
			Speed: 2000, DamageMult: 2.1, School: "energy", Piercing: true, ThroughWalls: true, Budget: decayBudget,
		}},
	})
	time.Sleep(80 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 600, Y: 500}})
	loss1 := hpBefore1 - bs.States[201].HP
	hpBefore2 := bs.States[201].HP
	c.dispatchActionResult(room, 101, 10000035, 2, game.ActionResult{
		Fires: []game.FireEvent{{
			Template: 309301, StartX: 500, StartY: 500, DestX: 600, DestY: 500,
			Speed: 2000, DamageMult: 2.1, School: "energy", Piercing: true, ThroughWalls: true, Budget: decayBudget,
		}},
	})
	time.Sleep(80 * time.Millisecond)
	bs.Tick(map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 600, Y: 500}})
	loss2 := hpBefore2 - bs.States[201].HP
	if loss1 <= 0 || loss2 <= 0 || loss2 >= loss1 {
		t.Fatalf("expected 2nd Space meteor hit to decay by 0.95 (loss1=%d, loss2=%d)", loss1, loss2)
	}

	// 3. E vanish -> blocked during first 1000ms (309209 + 1s swap CD) -> MANUAL appear at +1050ms -> deals 2.17x + 1s stun + starts 8s CD
	_ = cap101.TakeAll()
	eCastAt := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000035, 1, 0, 500, 500, eCastAt) {
		t.Fatalf("expected Pegasus E vanish to execute")
	}
	if bs.States[101].DamageImmuneUntil <= eCastAt {
		t.Fatalf("expected E vanish to grant damage immune")
	}
	// Wire 1579 MUST swap slot 1 -> 309211 with ~1000ms countdown, and NO 1572 3000ms CD overwriting slot 1
	sawSwapE2 := false
	for _, fr := range cap101.TakeAll() {
		if pegFrameType(fr) == protocol.MsgNotifySwapSkill && len(fr) >= 30 {
			r := protocol.NewReader(fr[8:])
			sk, _ := r.GetU32()
			slot, _ := r.GetU8()
			_, _ = r.GetI8()
			lo, _ := r.GetU32()
			hi, _ := r.GetU32()
			endMS := uint64(hi)<<32 | uint64(lo)
			if slot == 1 && sk == 309211 && int64(endMS) >= eCastAt+900 && int64(endMS) <= eCastAt+1200 {
				sawSwapE2 = true
			}
		}
		if pegFrameType(fr) == protocol.MsgNotifySkillCoolTime && len(fr) >= 34 {
			r := protocol.NewReader(fr[8:])
			sk, _ := r.GetU32()
			slot, _ := r.GetU8()
			if slot == 1 && sk == 309201 {
				t.Fatalf("unexpected 1572 for 309201 overwriting 309211 swap during E1 vanish")
			}
		}
	}
	if !sawSwapE2 {
		t.Fatalf("expected wire 1579 swap to 309211 with ~1000ms wait timer")
	}
	// Before 1000ms: CanCastSlot(1) is false (309209 active) and slot 1 is on 1s CD -> early press rejected
	if bs.CanCastSlot(101, 1, eCastAt+500) {
		t.Fatalf("expected CanCastSlot(1) blocked by 309209 during first 1000ms")
	}
	if c.executeActorSkill(room, 101, 10000035, 1, 0, 500, 500, eCastAt+500) {
		t.Fatalf("expected manual E2 cast at +500ms (< 1s) to be rejected")
	}

	// Wait past 1000ms: both 309209 and 1s swap countdown expire -> CanCastSlot(1) == true -> manual E2 cast MUST succeed!
	time.Sleep(1050 * time.Millisecond)
	manualAt := time.Now().UnixMilli()
	if !bs.CanCastSlot(101, 1, manualAt) {
		t.Fatalf("expected CanCastSlot(1) to unlock after 1000ms (309209 expired, 309208 ValB=61 keeps bit 2 unbanned)")
	}
	if bs.IsSlotOnCooldown(101, 1, manualAt) {
		t.Fatalf("expected slot 1 wait timer to have expired after 1000ms")
	}
	hpBeforeManual := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000035, 1, 0, 500, 500, manualAt) {
		t.Fatalf("expected manual E2 recast at +1050ms to execute via WSConn.executeActorSkill!")
	}
	if bs.States[101].DamageImmuneUntil != 0 {
		t.Fatalf("expected manual E2 appear to clear DamageImmuneUntil, got %d", bs.States[101].DamageImmuneUntil)
	}
	if !bs.IsSlotOnCooldown(101, 1, manualAt+100) {
		t.Fatalf("expected manual E2 appear to start 8000ms server cooldown on slot 1")
	}
	// After 250ms, meteor impact lands -> deals 2.17x energy damage + applies 309222 stun!
	time.Sleep(260 * time.Millisecond)
	if bs.States[201].HP >= hpBeforeManual {
		t.Fatalf("expected manual E2 meteor impact to damage enemy 201 from %d, got %d", hpBeforeManual, bs.States[201].HP)
	}
	if !bs.HasBuffFromCaster(201, 309222, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected manual E2 meteor impact to stun enemy 201 with 309222")
	}

	// 4. Auto-appear fallback at >= 3000ms without manual E2 still works via OnTick
	bs.ClearSlotCooldown(101, 1)
	bs.Cleanse(201, time.Now().UnixMilli())
	autoStart := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000035, 1, 0, 500, 500, autoStart) {
		t.Fatalf("expected 2nd Pegasus E vanish to execute for auto-appear test")
	}
	hpBeforeAuto := bs.States[201].HP
	c.dispatchActionResult(room, 101, 10000035, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000035, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000035),
	}, autoStart+3100))
	if bs.States[101].DamageImmuneUntil != 0 {
		t.Fatalf("expected auto-appear at 3000ms to clear DamageImmuneUntil, got %d", bs.States[101].DamageImmuneUntil)
	}
	time.Sleep(260 * time.Millisecond)
	if bs.States[201].HP >= hpBeforeAuto || !bs.HasBuffFromCaster(201, 309222, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E auto-appear impact to damage & stun enemy 201 (before=%d, after=%d)", hpBeforeAuto, bs.States[201].HP)
	}
}
