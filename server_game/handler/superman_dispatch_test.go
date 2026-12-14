package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type wireThrowEvent struct {
	ObjID      uint32
	StartX     int16
	StartY     int16
	DestX      int16
	DestY      int16
	DurationMS uint32
	ThrowType  uint8
}

func collectWireThrows(frames [][]byte) []wireThrowEvent {
	var out []wireThrowEvent
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgNotifyObjThrow {
			continue
		}
		r := protocol.NewReader(body)
		id, _ := r.GetU32()
		sx, _ := r.GetI16()
		sy, _ := r.GetI16()
		dx, _ := r.GetI16()
		dy, _ := r.GetI16()
		dur, _ := r.GetU32()
		tt, _ := r.GetU8()
		out = append(out, wireThrowEvent{
			ObjID:      id,
			StartX:     sx,
			StartY:     sy,
			DestX:      dx,
			DestY:      dy,
			DurationMS: dur,
			ThrowType:  tt,
		})
	}
	return out
}

func collectWireExpiredBullets(frames [][]byte) []uint32 {
	var out []uint32
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData || len(body) < 20 {
			continue
		}
		r := protocol.NewReader(body)
		if mv, _ := r.GetU16(); mv != 0 {
			continue
		}
		if fv, _ := r.GetU16(); fv != 0 {
			continue
		}
		if sv, _ := r.GetU16(); sv != 0 {
			continue
		}
		if hv, _ := r.GetU16(); hv != 0 {
			continue
		}
		if dv, _ := r.GetU16(); dv != 0 {
			continue
		}
		if mpv, _ := r.GetU16(); mpv != 0 {
			continue
		}
		if bv, _ := r.GetU16(); bv != 0 {
			continue
		}
		if delv, _ := r.GetU16(); delv != 0 {
			continue
		}
		overN, err := r.GetU16()
		if err != nil || overN == 0 {
			continue
		}
		for i := uint16(0); i < overN; i++ {
			id, err := r.GetU32()
			if err != nil {
				break
			}
			out = append(out, id)
		}
	}
	return out
}

func TestSupermanDispatch_AuraEWallsThrowLeapAndRHeatVision(t *testing.T) {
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

	room := roomMgr.CreateRoom("superman-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000053)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.SetMemberTank(room.ID, 203, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000053)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000001)

	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)
	roomMgr.SetMemberPos(room.ID, 202, 1700, 500)
	roomMgr.SetMemberPos(room.ID, 203, 1700, 600)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4436, 1, 10000053, 500, 500)
	bs.AddMember(201, 8000, 2, 10000001, 620, 500)
	bs.AddMember(202, 8000, 2, 10000001, 1700, 500)
	bs.AddMember(203, 8000, 2, 10000001, 1700, 600)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000053})
	c.dispatchActionResult(room, 101, 10000053, 0, sp)
	if _, ok := bs.States[101].ActiveBuffs[328131]; !ok {
		t.Fatalf("expected Superman passive aura 328131 on spawn")
	}

	// 1. E (328201): 1.75x Physical + 750ms stun (328222) + DR (328231) + 4% Solar Energy heal
	bs.States[101].HP = 3000
	hp201PreE := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000053, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Superman E to execute")
	}
	if bs.States[201].HP >= hp201PreE {
		t.Fatalf("expected E to damage 201, HP=%d->%d", hp201PreE, bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[328222]; !ok {
		t.Fatalf("expected E stun 328222 on 201")
	}
	if _, ok := bs.States[101].ActiveBuffs[328231]; !ok {
		t.Fatalf("expected E DR stack 328231 on 101")
	}
	if bs.States[101].HP <= 3000 {
		t.Fatalf("expected Solar Energy 4%% heal on E hit, HP=%d", bs.States[101].HP)
	}

	// 2. Space Branch A (thin wall): flies OVER thin wall [700..772], sends 1578 throw, live mid-flight GetMemberPosAt, lands at +1000ms
	thinWall := []game.WallRect{{Left: 700, Top: 400, Right: 772, Bottom: 600}}
	bs.Walls = thinWall
	bs.MoveWalls = thinWall
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 600, 500)
	bs.States[201].HP = 8000
	bs.ClearSlotCooldown(101, 2)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000053, 2, 0, 1028, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space thin-wall throw to execute")
	}
	throws := collectWireThrows(cap.drain())
	if len(throws) != 1 || throws[0].ObjID != 201 || throws[0].DestX <= 900 || throws[0].DurationMS != 1000 {
		t.Fatalf("expected 1578 throw of 201 over thin wall to DestX>900 (dur=1000), got %+v", throws)
	}
	if _, ok := bs.States[201].ActiveBuffs[328303]; !ok {
		t.Fatalf("expected thrown buff 328303 on 201")
	}
	time.Sleep(500 * time.Millisecond)
	c.processTick(room)
	if midX, _ := roomMgr.GetMemberPosAt(room.ID, 201, time.Now().UnixMilli()); midX <= 650 || midX >= throws[0].DestX-20 {
		t.Fatalf("expected 201 mid-flight GetMemberPosAt between 650 and %d, got X=%d", throws[0].DestX-20, midX)
	}
	hpPreLandThin := bs.States[201].HP
	time.Sleep(550 * time.Millisecond)
	c.processTick(room)
	if bs.States[201].HP >= hpPreLandThin {
		t.Fatalf("expected Space landing crater to damage 201 (%d -> %d)", hpPreLandThin, bs.States[201].HP)
	}
	if landX, _ := roomMgr.GetMemberPosAt(room.ID, 201, time.Now().UnixMilli()); landX < 950 {
		t.Fatalf("expected 201 landed past thin wall (X>=950), got X=%d", landX)
	}

	// 3. Space Branch A (thick wall [700..920] = 220px): stops BEFORE wall + wall slam 4.80x & 1500ms stun vs 202 (3.20x & 1000ms)
	thickWall := []game.WallRect{{Left: 700, Top: 400, Right: 920, Bottom: 600}}
	bs.Walls = thickWall
	bs.MoveWalls = thickWall
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 660, 500) // closest to aim (1028,500) -> grabbed & slammed into wall [700..920]
	roomMgr.SetMemberPos(room.ID, 202, 600, 530) // inside 120px landing crater of (664,500), not grabbed
	bs.States[201].HP = 8000
	bs.States[202].HP = 8000
	bs.ClearSlotCooldown(101, 2)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000053, 2, 0, 1028, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space thick-wall throw to execute")
	}
	throwsThick := collectWireThrows(cap.drain())
	if len(throwsThick) != 1 || throwsThick[0].DestX > 670 {
		t.Fatalf("expected 1578 thick-wall throw to stop before x=700, got %+v", throwsThick)
	}
	hp201AfterGrab := bs.States[201].HP
	hp202PreLand := bs.States[202].HP
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	loss201 := hp201AfterGrab - bs.States[201].HP
	loss202 := hp202PreLand - bs.States[202].HP
	if loss201 <= loss202 || loss202 <= 0 {
		t.Fatalf("expected wall-slam target 201 (4.80x) to take more landing dmg than bystander 202 (3.20x): loss201=%d loss202=%d", loss201, loss202)
	}
	nowAfterSlam := time.Now().UnixMilli()
	stun201, ok201 := bs.States[201].ActiveBuffs[328306]
	stun202, ok202 := bs.States[202].ActiveBuffs[328306]
	if !ok201 || !ok202 || stun201.ExpiresAt-nowAfterSlam <= stun202.ExpiresAt-nowAfterSlam+250 {
		t.Fatalf("expected 201 wall-slam stun ~1500ms vs 202 ~1000ms, got 201=%v(%d) 202=%v(%d)",
			ok201, stun201.ExpiresAt-nowAfterSlam, ok202, stun202.ExpiresAt-nowAfterSlam)
	}

	// 4. Space Branch B (fallback Self-Leap when no enemy within 240px): 1578 ThrowType=1 + mid-leap pos + landing 2.50x + Solar heal
	bs.Walls = nil
	bs.MoveWalls = nil
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 860, 500) // outside 240px grab range, inside 900+/-120 landing radius
	roomMgr.SetMemberPos(room.ID, 202, 1700, 500)
	bs.States[101].HP = 3000
	bs.States[201].HP = 8000
	bs.ClearSlotCooldown(101, 2)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000053, 2, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space fallback Self-Leap to execute")
	}
	leapThrows := collectWireThrows(cap.drain())
	if len(leapThrows) != 1 || leapThrows[0].ObjID != 101 || leapThrows[0].ThrowType != 1 || leapThrows[0].DestX != 900 {
		t.Fatalf("expected 1578 Self-Leap packet for 101 to DestX=900 ThrowType=1, got %+v", leapThrows)
	}
	time.Sleep(250 * time.Millisecond)
	c.processTick(room)
	if midX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); midX <= 530 || midX >= 880 {
		t.Fatalf("expected Self-Leap 101 mid-air GetMemberPosAt in (530..880), got X=%d", midX)
	}
	time.Sleep(650 * time.Millisecond)
	c.processTick(room)
	if bs.States[201].HP >= 8000 || bs.States[101].HP <= 3000 {
		t.Fatalf("expected Self-Leap landing to slam 201 (%d) and heal 101 (%d)", bs.States[201].HP, bs.States[101].HP)
	}

	// 5. R (328401, slot 10): 250ms windup, stops at SolidWall [800..880], +50% on stunned target, burn 328402 ticks, slow 205, 1564 m_overVec cleanup
	rWall := []game.WallRect{{Left: 800, Top: 400, Right: 880, Bottom: 600}}
	bs.Walls = rWall
	bs.MoveWalls = rWall
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 490) // stunned -> takes 2.25x
	roomMgr.SetMemberPos(room.ID, 202, 680, 510) // not stunned -> takes 1.50x
	roomMgr.SetMemberPos(room.ID, 203, 950, 500) // behind wall -> 0 damage
	bs.States[101].HP = 3000
	bs.States[201].HP = 8000
	bs.States[202].HP = 8000
	bs.States[203].HP = 8000
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 328222, InstID: 328222, DurationMS: 2000}, 101, time.Now().UnixMilli())
	// Remove lingering slow/stun on 202 before R
	delete(bs.States[202].ActiveBuffs, 328306)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000053, 10, 0, 950, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Superman R to execute")
	}
	time.Sleep(50 * time.Millisecond)
	c.processTick(room)
	if bs.States[201].HP != 8000 || bs.States[202].HP != 8000 {
		t.Fatalf("expected R 250ms windup NOT to deal damage yet (201=%d 202=%d)", bs.States[201].HP, bs.States[202].HP)
	}
	time.Sleep(240 * time.Millisecond)
	c.processTick(room)
	lossR201 := 8000 - bs.States[201].HP
	lossR202 := 8000 - bs.States[202].HP
	if bs.States[203].HP != 8000 {
		t.Fatalf("expected R laser blocked by wall [800..880], yet 203 at 950 lost %d HP", 8000-bs.States[203].HP)
	}
	if lossR202 <= 0 || lossR201 <= lossR202 {
		t.Fatalf("expected R to hit 202 (1.50x=%d) and deal +50%% more to stunned 201 (2.25x=%d)", lossR202, lossR201)
	}
	if _, ok := bs.States[202].ActiveBuffs[328402]; !ok {
		t.Fatalf("expected R burn buff 328402 on 202")
	}
	if _, ok := bs.States[202].ActiveBuffs[205]; !ok {
		t.Fatalf("expected R slow buff 205 on 202")
	}
	if bs.States[101].HP <= 3000 {
		t.Fatalf("expected Solar Energy 4%% heal on R hit, HP=%d", bs.States[101].HP)
	}

	// Wait >350ms for R beam visual expire (1564 m_overVec)
	time.Sleep(400 * time.Millisecond)
	c.processTick(room)
	if exp := collectWireExpiredBullets(cap.drain()); len(exp) == 0 {
		t.Fatalf("expected R laser visual cleanup 1564 m_overVec after +350ms")
	}

	// Verify 328402 burn deals 3 periodic ticks when advancing time
	hpPreBurnTick := bs.States[202].HP
	burnNow := time.Now().UnixMilli()
	for i := int64(1); i <= 3; i++ {
		bs.TickAt(burnNow+i*1000, nil)
	}
	if bs.States[202].HP >= hpPreBurnTick {
		t.Fatalf("expected 328402 burn ticks to reduce 202 HP from %d, stayed %d", hpPreBurnTick, bs.States[202].HP)
	}
}
