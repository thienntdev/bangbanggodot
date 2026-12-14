package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestTimeHunterDispatch_PassiveCounterERewindSpacePullFalloffAndRWarp(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("timehunter-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000050)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000050)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 530, 500) // 30px (near center)
	roomMgr.SetMemberPos(room.ID, 202, 680, 500) // 180px (farther)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2800, 1, 10000050, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 530, 500)
	bs.AddMember(202, 6000, 2, 10000001, 680, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000050, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000050, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000050),
		}))
	}

	// 1. Space (325601): 200ms windup + pulses pull 202 inward toward (500,500) and deal more damage to closer 201 than farther 202.
	hp201PreSp := bs.States[201].HP
	hp202PreSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000050, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	loss201 := hp201PreSp - bs.States[201].HP
	loss202 := hp202PreSp - bs.States[202].HP
	if loss201 <= 0 || loss202 <= 0 || loss201 <= loss202 {
		t.Fatalf("expected closer 201 (%d loss) > farther 202 (%d loss) in Space vortex", loss201, loss202)
	}
	if x202, _ := roomMgr.GetMemberPosAt(room.ID, 202, time.Now().UnixMilli()); x202 >= 680 {
		t.Fatalf("expected Space vortex to pull 202 inward from X=680, got X=%d", x202)
	}

	// Interrupt Space channel with CC -> stops channel!
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 305402, InstID: 305402, Stacks: 1, DurationMS: 400}, 201, time.Now().UnixMilli())
	c.processTick(room)
	delete(bs.States[101].ActiveBuffs, 305402)

	// 2. R (325501) -> Warp (325701) blinks 101 to (800,500)
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected TimeHunter R to execute")
	}
	time.Sleep(320 * time.Millisecond) // wait for 300ms wormhole form lock (325503) to expire
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected TimeHunter R warp recast to execute")
	}
	for i := 0; i < 4; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX != 800 {
		t.Fatalf("expected R warp to blink 101 to X=800, got X=%d", curX)
	}
}

func TestTimeHunterDispatch_R1R2LockoutWirePreservesCD_DeathAndSlot0CD(t *testing.T) {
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

	room := roomMgr.CreateRoom("timehunter-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000050)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000050)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2800, 1, 10000050, 500, 500)
	bs.AddMember(202, 6000, 2, 10000001, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000050, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000050, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000050),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000050, 0, 0, 700, 500, now) {
		t.Fatalf("expected TimeHunter basic shot #1")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on cooldown after basic shot")
	}
	if c.executeActorSkill(room, 101, 10000050, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay Slot 0 spam to fail")
	}
	cap.drain()

	// 2. R1 (325501) -> server slot 10 gets 8s CD, wire 1579 swaps slot 10 -> 325701 with 300ms lockout; <300ms R2 rejected!
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected TimeHunter R1 cast")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 10 || swaps[0].SkillID != 325701 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()) {
		t.Fatalf("expected wire 1579 swap -> 325701 with 300ms lockout, got %+v", swaps)
	}
	if cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli()); cds[10] <= time.Now().UnixMilli()+5000 {
		t.Fatalf("expected server slot 10 8s cooldown immediately on R1, got %v", cds)
	}
	if c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R2 recast before 300ms lockout to be rejected")
	}

	// 3. After 320ms lockout, R2 succeeds -> wire 1579 reverts -> 325501 preserving ~7.6s CD, and R1 recast is blocked.
	time.Sleep(320 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R2 warp after 300ms lockout to succeed")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	afterR2 := time.Now().UnixMilli()
	if len(swaps) != 1 || swaps[0].SlotNo != 10 || swaps[0].SkillID != 325501 || swaps[0].EndTimeMS <= uint64(afterR2+4000) {
		t.Fatalf("expected wire 1579 revert -> 325501 keeping >4s CD, got %+v", swaps)
	}
	if c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, afterR2+10) {
		t.Fatalf("expected R1 recast immediately after R2 to be blocked by cooldown")
	}

	// 4. Death while wormhole open reverts slot 10 -> 325501 keeping remaining CD.
	time.Sleep(70 * time.Millisecond)
	c.processTick(room)
	bs.ClearSlotCooldown(101, 10)
	if !c.executeActorSkill(room, 101, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd R1 cast")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000050, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000050, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) == 0 || swaps[0].SlotNo != 10 || swaps[0].SkillID != 325501 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+4000) {
		t.Fatalf("expected death during wormhole to emit 1579 revert -> 325501 keeping >4s CD, got %+v", swaps)
	}
}

type decodedAddObj struct {
	objID uint32
	tplID uint32
	x, y  int16
	hp    int32
	kind  uint8
}

func collectAddObjects(t *testing.T, frames [][]byte) []decodedAddObj {
	t.Helper()
	var out []decodedAddObj
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgNotifyAddObject || len(body) < 20 {
			continue
		}
		r := protocol.NewReader(body)
		_, _ = r.GetU32() // sceneID
		objID, _ := r.GetU32()
		tplID, _ := r.GetU32()
		x, _ := r.GetI16()
		y, _ := r.GetI16()
		hp, _ := r.GetI32()
		out = append(out, decodedAddObj{
			objID: objID,
			tplID: tplID,
			x:     x,
			y:     y,
			hp:    hp,
			kind:  uint8(objID >> 26),
		})
	}
	return out
}

func hasAddBuffOnObj(frames [][]byte, objID, buffTpl uint32) bool {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgNotifyAddBuff || len(body) < 12 {
			continue
		}
		r := protocol.NewReader(body)
		tid, _ := r.GetU32()
		tpl, _ := r.GetU32()
		if tid == objID && tpl == buffTpl {
			return true
		}
	}
	return false
}

func hasSyncSceneDelObj(frames [][]byte, targetID uint32) bool {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData {
			continue
		}
		r := protocol.NewReader(body)
		// 1. m_moveVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetU8()
				_, _ = r.GetU8()
			}
		}
		// 2. m_fireVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetU32()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetU32()
			}
		}
		// 3. m_skillVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetU32()
				_, _ = r.GetU32()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetU8()
			}
		}
		// 4. m_hpVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetI32()
			}
		}
		// 5. m_deadVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
			}
		}
		// 6. m_mpVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetI32()
			}
		}
		// 7. m_blowUpVec
		if n, err := r.GetU16(); err != nil {
			continue
		} else {
			for i := uint16(0); i < n; i++ {
				_, _ = r.GetU32()
			}
		}
		// 8. m_delVec
		if n, err := r.GetU16(); err == nil {
			for i := uint16(0); i < n; i++ {
				if did, err := r.GetU32(); err == nil && did == targetID {
					return true
				}
			}
		}
	}
	return false
}

func TestTimeHunterDispatch_RPrepAndBlackHoleSpawn325511AndRecast(t *testing.T) {
	const (
		thID    uint32 = 9101
		enemyID uint32 = 9102
	)
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "th-r-hole", thID, 10000050, 500, 500, enemyID, 850, 500)
	c.session = &game.Session{Character: &game.Character{CharID: thID}}
	c.roomID = room.ID

	// 1. Cast R1 at (800, 500): emits 325501 warning + 325504, NO 325511 yet during 0.3s prep, and R2 recast blocked.
	if !c.executeActorSkill(room, thID, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatal("expected TimeHunter R1 cast to succeed")
	}
	objs0 := collectAddObjects(t, cap.drain())
	for _, o := range objs0 {
		if o.tplID == 325511 {
			t.Fatalf("did not expect black hole 325511 before 0.3s prep completes")
		}
	}
	if c.executeActorSkill(room, thID, 10000050, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R2 recast blocked before 0.3s prep finishes")
	}

	// 2. After 0.3s prep (320ms), processTick spawns AINPC 325511 (ObjectKind 5, HP=1) carrying black hole buff 325511 + 325512.
	time.Sleep(320 * time.Millisecond)
	cap.drain()
	c.processTick(room)
	framesAfterPrep := cap.drain()
	objs1 := collectAddObjects(t, framesAfterPrep)
	var holeObj decodedAddObj
	for _, o := range objs1 {
		if o.tplID == 325511 {
			holeObj = o
			break
		}
	}
	if holeObj.objID == 0 || holeObj.kind != 5 || holeObj.hp <= 0 || holeObj.x != 800 || holeObj.y != 500 {
		t.Fatalf("expected AINPC 325511 black hole at (800,500) with ObjectKind=5 HP>0 after 0.3s prep, got %+v", objs1)
	}
	if !hasAddBuffOnObj(framesAfterPrep, holeObj.objID, 325511) || !hasAddBuffOnObj(framesAfterPrep, holeObj.objID, 325512) {
		t.Fatalf("expected black hole AINPC %d to receive buffs 325511 and 325512", holeObj.objID)
	}

	// 3. Recast R2 -> blinks 101 to (800, 500), and end explosion at +3.8s deals 3.24x energy damage to enemy 9102 at (850, 500).
	if !c.executeActorSkill(room, thID, 10000050, 10, 0, 0, 0, time.Now().UnixMilli()) {
		t.Fatal("expected TimeHunter R2 recast to succeed while black hole is active")
	}
	time.Sleep(70 * time.Millisecond)
	c.processTick(room)
	if rx, ry := rm.GetMemberPosAt(room.ID, thID, time.Now().UnixMilli()); rx != 800 || ry != 500 {
		t.Fatalf("expected R2 warp to teleport TimeHunter to (800,500), got (%d,%d)", rx, ry)
	}

	hpBeforeBlast := bs.States[enemyID].HP
	c.dispatchActionResult(room, thID, 10000050, 0, rm.GetMemberBehavior(room.ID, thID, 10000050).OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: thID, TankID: 10000050, Camp: 1, PosX: 800, PosY: 500,
		Config: game.GetTankConfig(10000050), EnergyAttack: bs.GetEffectiveEnergyAttack(thID, time.Now().UnixMilli()),
	}, time.Now().UnixMilli()+4000))
	if bs.States[enemyID].HP >= hpBeforeBlast {
		t.Fatalf("expected R black hole 3.24x blast to damage enemy at (850,500) (hp %d -> %d)", hpBeforeBlast, bs.States[enemyID].HP)
	}
}

func TestTimeHunterDispatch_SpaceMoveAndHardCCCancelLikeGhostAndSlowerPull(t *testing.T) {
	const (
		thID    uint32 = 9201
		enemyID uint32 = 9202
	)
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "th-space-int", thID, 10000050, 500, 500, enemyID, 680, 500)
	c.session = &game.Session{Character: &game.Character{CharID: thID}}
	c.roomID = room.ID

	hasSkillStop325601 := func(frames [][]byte) bool {
		for _, f := range frames {
			msgID, _, body, err := protocol.ParseFrameHeader(f)
			if err != nil || msgID != 1583 || len(body) < 8 {
				continue
			}
			r := protocol.NewReader(body)
			cid, _ := r.GetU32()
			sid, _ := r.GetU32()
			if cid == thID && sid == 325601 {
				return true
			}
		}
		return false
	}

	assertSpaceCleared := func(label string, spaceObjID uint32, frames [][]byte) {
		t.Helper()
		if !hasSkillStop325601(frames) {
			t.Fatalf("%s: expected msg 1583 NotifySkillStop(325601) in %d frames", label, len(frames))
		}
		if !hasSyncSceneDelObj(frames, spaceObjID) {
			t.Fatalf("%s: expected 1564 m_delVec removal of Space object %d", label, spaceObjID)
		}
		for _, bid := range []uint32{325611, 325613, 325605} {
			if _, ok := bs.States[thID].ActiveBuffs[bid]; ok {
				t.Fatalf("%s: expected TimeHunter buff %d removed", label, bid)
			}
		}
		for _, bid := range []uint32{325601, 325603, 325604, 325607} {
			if _, ok := bs.States[enemyID].ActiveBuffs[bid]; ok {
				t.Fatalf("%s: expected enemy buff %d removed", label, bid)
			}
		}
	}

	// 1. Cast Space -> verify 325612 root omitted -> pulse 0 pulls enemy slowly (~15px @ 50px/s, not 27px @ 90px/s).
	if !c.executeActorSkill(room, thID, 10000050, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Space cast to succeed")
	}
	if _, hasRoot := bs.States[thID].ActiveBuffs[325612]; hasRoot {
		t.Fatal("expected root buff 325612 NOT applied so movement can cancel Space")
	}
	var spaceObjID uint32
	for _, o := range collectAddObjects(t, cap.drain()) {
		if o.tplID == 325614 {
			spaceObjID = o.objID
		}
	}
	if spaceObjID == 0 {
		t.Fatal("expected Space ground object 325614 spawned")
	}
	time.Sleep(220 * time.Millisecond)
	c.processTick(room) // pulse 0 triggers slow pull toward (500,500)
	if _, ok := bs.States[enemyID].ActiveBuffs[325601]; !ok {
		t.Fatal("expected enemy to receive Space debuff 325601 on pulse 0")
	}
	// Let the single 15px pull settle (~320ms) and verify total pull from 680 is slower (~15px -> >=660, <680).
	time.Sleep(320 * time.Millisecond)
	px1, _ := rm.GetMemberPosAt(room.ID, enemyID, time.Now().UnixMilli())
	if px1 >= 680 || px1 < 660 {
		t.Fatalf("expected 1 pulse of slower pull (50px/s, 15px max) to move X=680 -> [660..679], got X=%d", px1)
	}

	// 2. Player presses move (MsgRequestMoveForward 501) -> Space cancels immediately!
	cap.drain()
	mw := protocol.NewWriter()
	mw.PutU16(524)
	mw.PutU16(500)
	mw.PutU8(2)
	mw.PutU32(1)
	if err := c.handleFrame(protocol.BuildFrame(protocol.MsgRequestMoveForward, 1, mw.Bytes())); err != nil {
		t.Fatalf("handleFrame MoveForward failed: %v", err)
	}
	assertSpaceCleared("MoveForward", spaceObjID, cap.drain())

	hpAfterMoveCancel := bs.States[enemyID].HP
	c.dispatchActionResult(room, thID, 10000050, 0, rm.GetMemberBehavior(room.ID, thID, 10000050).OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: thID, TankID: 10000050, Camp: 1, PosX: 524, PosY: 500, Config: game.GetTankConfig(10000050),
	}, time.Now().UnixMilli()+600))
	if bs.States[enemyID].HP != hpAfterMoveCancel {
		t.Fatalf("expected 0 Space damage after move cancel, lost %d", hpAfterMoveCancel-bs.States[enemyID].HP)
	}

	// 3. Hard CC interrupts Space like Ghost (Stun/Airborne 339315 & Silence 312212).
	rm.SetMemberPos(room.ID, thID, 500, 500)
	rm.SetMemberPos(room.ID, enemyID, 680, 500)
	for _, cc := range []struct {
		name   string
		buffID uint32
	}{
		{"StunOrAirborne", 339315},
		{"Silence", 312212},
	} {
		bs.ClearSlotCooldown(thID, 2)
		if !c.executeActorSkill(room, thID, 10000050, 2, 0, 500, 500, time.Now().UnixMilli()) {
			t.Fatalf("%s: expected Space recast to succeed", cc.name)
		}
		var spObj uint32
		for _, o := range collectAddObjects(t, cap.drain()) {
			if o.tplID == 325614 {
				spObj = o.objID
			}
		}
		time.Sleep(220 * time.Millisecond)
		c.processTick(room) // start channel & apply debuffs to enemyID
		cap.drain()
		nowCC := time.Now().UnixMilli()
		bs.ApplyBuff(game.BuffEvent{TargetID: thID, TemplateID: cc.buffID, InstID: cc.buffID, Stacks: 1, DurationMS: 1000}, enemyID, nowCC)
		c.processTick(room)
		assertSpaceCleared(cc.name, spObj, cap.drain())
		bs.ApplyBuff(game.BuffEvent{TargetID: thID, TemplateID: cc.buffID, InstID: cc.buffID, Remove: true}, enemyID, nowCC+10)
	}
}
