package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func collectKakashiWireEvents(frames [][]byte) (rImpactHits []uint32, stopMoves []uint32) {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil {
			continue
		}
		switch msgID {
		case protocol.MsgNotifyStopMove:
			r := protocol.NewReader(body)
			_, _ = r.GetU32()
			objID, _ := r.GetU32()
			stopMoves = append(stopMoves, objID)
		case protocol.MsgSyncSceneData:
			r := protocol.NewReader(body)
			mvCnt, _ := r.GetU16()
			if mvCnt > 0 {
				continue
			}
			fireCnt, _ := r.GetU16()
			if fireCnt > 0 {
				continue
			}
			skCnt, _ := r.GetU16()
			for i := uint16(0); i < skCnt; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetU32()
				skID, _ := r.GetU32()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetU8()
				_, _ = r.GetU8()
				if skID == 330411 {
					rImpactHits = append(rImpactHits, skID)
				}
			}
		}
	}
	return rImpactHits, stopMoves
}

func setupKakashiDispatchRoom(name string, enemyID uint32, enemyTank uint32, ex, ey int16) (*WSConn, *game.Room, *game.RoomManager, *game.BattleState, *captureSender) {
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

	room := roomMgr.CreateRoom(name, 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000055)
	roomMgr.SetMemberTank(room.ID, enemyID, enemyTank)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000055)
	roomMgr.InitMemberBehavior(room.ID, enemyID, enemyTank)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, ex, ey)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2500, 1, 10000055, 500, 500)
	bs.AddMember(enemyID, 6000, 2, enemyTank, ex, ey)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	sp := beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000055})
	c.dispatchActionResult(room, 101, 10000055, 0, sp)
	cap.drain()
	return c, room, roomMgr, bs, cap
}

func TestKakashiDispatch_SubstituteBorrowAndKamui(t *testing.T) {
	c, room, roomMgr, bs, cap := setupKakashiDispatchRoom("kakashi-test", 201, 10000001, 620, 500)
	if _, ok := bs.States[101].ActiveBuffs[330101]; !ok {
		t.Fatalf("expected Kakashi passive 330101 on spawn")
	}
	if _, ok := bs.States[101].ActiveBuffs[330103]; !ok {
		t.Fatalf("expected Kakashi lethal substitute passive 330103 on spawn")
	}

	// 1. Copy enemy 201's E skill (Iron Man 10000001) and execute it -> returns immediately to 330201 + removes 330203 (NO IronMan 363101 shield)
	if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi E copy to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[330203]; !ok {
		t.Fatalf("expected copied E buff 330203 on Kakashi")
	}
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi borrowed E execution to succeed")
	}
	if _, ok := bs.States[101].ActiveBuffs[330203]; ok {
		t.Fatalf("expected 330203 to be removed after casting borrowed E")
	}
	if _, leaked := bs.States[101].ActiveBuffs[363101]; leaked {
		t.Fatalf("expected borrowed Iron Man E NOT to grant Iron Man passive shield 363101")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if ret := findWireSwap(swaps, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
		t.Fatalf("expected 1579 swap back to 330201 with copy CD after borrowed IronMan E, got %+v", swaps)
	}

	// 2. R (slot 10) collides dynamically mid-dash against enemy at (620,500), broadcasts 330411 + 1554 stop, deals HP loss, grants +10 MP and 330122 mark
	cap.drain()
	enemyBefore := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000055, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi R to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(35 * time.Millisecond)
		c.processTick(room)
		if bs.States[201].HP < enemyBefore {
			break
		}
	}
	if bs.States[201].HP >= enemyBefore {
		t.Fatalf("expected Kakashi R mid-dash impact to damage enemy 201, HP=%d (before=%d)", bs.States[201].HP, enemyBefore)
	}
	if _, ok := bs.States[101].ActiveBuffs[330122]; !ok {
		t.Fatalf("expected Kamui mark 330122 after R hits enemy")
	}
	rImpacts, rStops := collectKakashiWireEvents(cap.drain())
	if len(rImpacts) == 0 || len(rStops) == 0 {
		t.Fatalf("expected R collision to broadcast both 330411 impact VFX and 1554 NotifyStopMove, impacts=%v stops=%v", rImpacts, rStops)
	}
	kx, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if kx >= 620 {
		t.Fatalf("expected Kakashi to stop on colliding with enemy at x=620, got x=%d", kx)
	}

	// 3. Lethal damage triggers checkDeathRescueLocked -> Kakashi survives at 1 HP with substitute
	bs.States[101].HP = 10
	bs.States[101].DamageImmuneUntil = 0
	hitRes, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape:      "circle",
		Template:   301201,
		StartX:     kx,
		StartY:     500,
		DestX:      kx,
		DestY:      500,
		Radius:     200,
		School:     "true",
		DamageMult: 5.0,
	}, map[uint32]*game.MemberPos{
		101: {X: kx, Y: 500},
		201: {X: 620, Y: 500},
	}, time.Now().UnixMilli())
	if !bs.States[101].Alive || bs.States[101].HP != 1 {
		t.Fatalf("expected Kakashi to survive lethal hit at 1 HP via 330103 rescue, alive=%v hp=%d", bs.States[101].Alive, bs.States[101].HP)
	}
	if len(hitRes.TakeDamages) == 0 || !hitRes.TakeDamages[0].Rescued {
		t.Fatalf("expected TakeDamages[0].Rescued=true, got %+v", hitRes.TakeDamages)
	}
}

func TestKakashiDispatch_KamuiStagesAndRadialKnockback(t *testing.T) {
	c, room, roomMgr, bs, cap := setupKakashiDispatchRoom("kakashi-stages", 201, 10000001, 600, 500)
	// Also add an ally (102) inside Space range to verify ally + enemy get 330304 freeze while caster Kakashi does NOT.
	roomMgr.AddMember(room.ID, 102, nil, 1)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.SetMemberPos(room.ID, 102, 540, 500)
	bs.AddMember(102, 3000, 1, 10000001, 540, 500)

	// 1. Enemy stealth blocks E copy
	bs.States[201].ActiveBuffs = map[uint32]game.ActiveBuff{
		330131: {TemplateID: 330131, EffectType: game.BuffEffectStealth, Aspect: 1, ExpiresAt: time.Now().UnixMilli() + 2500},
	}
	if c.executeActorSkill(room, 101, 10000055, 1, 201, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi E copy to reject stealthed enemy 201")
	}
	delete(bs.States[201].ActiveBuffs, 330131)

	// 2. R miss path (cast downward empty ground) must NOT emit 330411 or deal damage
	cap.drain()
	hp201Before := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000055, 10, 0, 500, 950, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi R miss cast to start")
	}
	for i := 0; i < 25; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if rMissImpacts, _ := collectKakashiWireEvents(cap.drain()); len(rMissImpacts) != 0 || bs.States[201].HP != hp201Before {
		t.Fatalf("expected R missing all targets to never explode/emit 330411, impacts=%v hp=%d", rMissImpacts, bs.States[201].HP)
	}

	// Reset Kakashi to (500,500) with R CD cleared, then cast R at enemy (600,500) -> mid-dash 330411 + radial 72px knockback -> x=672
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	bs.ClearSlotCooldown(101, 10)
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000055, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kakashi R toward enemy to execute")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(35 * time.Millisecond)
		c.processTick(room)
		if ex, _ := roomMgr.GetMemberPos(room.ID, 201); ex != 600 {
			break
		}
	}
	ex, _ := roomMgr.GetMemberPos(room.ID, 201)
	if ex != 672 {
		t.Fatalf("expected radial 72px knockback from R impact to move enemy from 600 to 672, got x=%d", ex)
	}
	if impacts, stops := collectKakashiWireEvents(cap.drain()); len(impacts) == 0 || len(stops) == 0 {
		t.Fatalf("expected R collision to broadcast 330411 + 1554, got impacts=%v stops=%v", impacts, stops)
	}

	// 3. Space Kamui opens after 50ms+250ms, freezes ally 102 + enemy 201 (330304) while Kakashi 101 moves & casts freely without 330304
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 540, 500)
	roomMgr.SetMemberPos(room.ID, 201, 580, 500)
	if !c.executeActorSkill(room, 101, 10000055, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space Kamui cast to start")
	}
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	now := time.Now().UnixMilli()
	if _, swapped := bs.States[101].ActiveBuffs[330307]; !swapped {
		t.Fatalf("expected Kamui 330307 swap to activate after opening")
	}
	if _, stunSelf := bs.States[101].ActiveBuffs[330304]; stunSelf {
		t.Fatalf("expected caster Kakashi NOT to receive 330304 freeze inside Kamui")
	}
	if _, drSelf := bs.States[101].ActiveBuffs[330305]; !drSelf {
		t.Fatalf("expected caster Kakashi to receive 330305 DR inside Kamui")
	}
	if !bs.HasHardControl(102, now) || bs.CanMove(102, now) || !bs.HasHardControl(201, now) || bs.CanMove(201, now) {
		t.Fatalf("expected ally 102 and enemy 201 inside 192px Kamui to be frozen (330304)")
	}
	if bs.HasHardControl(101, now) || !bs.CanMove(101, now) {
		t.Fatalf("expected Kakashi NOT to be movement/action-controlled by his own Space Kamui, buffs=%+v", bs.States[101].ActiveBuffs)
	}
	if !bs.CanCastSlot(101, 0, now) || !bs.CanCastSlot(101, 1, now) || !bs.CanCastSlot(101, 10, now) {
		t.Fatalf("expected Kakashi slots 0, 1, and 10 usable inside Kamui")
	}
	// Caster movement inside Kamui must succeed
	c.applyMemberMove(room.ID, 101, 560, 500, 300, 0, now)
	time.Sleep(150 * time.Millisecond)
	mx, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if mx <= 500 {
		t.Fatalf("expected Kakashi to move freely inside Kamui, got x=%d", mx)
	}
}

func TestKakashiDispatch_BorrowedTimeHunterStoneGodLuBuAndQuanVu(t *testing.T) {
	// A. Time Hunter E (10000050): rewinds back to cast pos + heals HP at +3.5s
	t.Run("TimeHunterRewindAndHeal", func(t *testing.T) {
		c, room, roomMgr, bs, cap := setupKakashiDispatchRoom("kk-th", 201, 10000050, 650, 500)
		now := time.Now().UnixMilli()
		if !c.executeActorSkill(room, 101, 10000055, 1, 201, 650, 500, now) {
			t.Fatalf("copy Time Hunter failed")
		}
		cap.drain()
		if !c.executeActorSkill(room, 101, 10000055, 1, 0, 500, 500, now+10) {
			t.Fatalf("cast borrowed Time Hunter E failed")
		}
		swaps, _ := collectWireSwapAndCD(t, cap.drain())
		if findWireSwap(swaps, 1, 330201) == nil {
			t.Fatalf("expected slot 1 swapped back to 330201 right after TimeHunter E cast, got %+v", swaps)
		}
		// Walk away and take real damage via BattleState
		roomMgr.SetMemberPos(room.ID, 101, 820, 500)
		bs.States[101].DamageImmuneUntil = 0
		bs.States[101].HP = 2500
		hitRes, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
			Shape: "circle", Template: 301201, StartX: 820, StartY: 500, DestX: 820, DestY: 500, Radius: 100, School: "true", DamageMult: 2.0,
		}, map[uint32]*game.MemberPos{101: {X: 820, Y: 500}, 201: {X: 650, Y: 500}}, now+2100)
		if len(hitRes.TakeDamages) == 0 || bs.States[101].HP >= 2500 {
			t.Fatalf("expected real damage applied to Kakashi, hp=%d", bs.States[101].HP)
		}
		// Dispatch OnTakeDamage so borrowed TimeHunter records rewindDmg
		dmgCtx := &game.ActorContext{ActorID: 101, TankID: 10000055, Camp: 1, PosX: 820, PosY: 500, MaxHP: 2500, HP: bs.States[101].HP, Config: game.GetTankConfig(10000055)}
		tdRes := roomMgr.GetMemberBehavior(room.ID, 101, 10000055).OnTakeDamage(dmgCtx, 201, hitRes.TakeDamages[0].Damage, false)
		c.dispatchActionResult(room, 101, 10000055, 0, tdRes)
		hpAfterHit := bs.States[101].HP

		time.Sleep(3560 * time.Millisecond)
		c.processTick(room)
		kx, ky := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
		if kx != 500 || ky != 500 {
			t.Fatalf("expected TimeHunter borrowed rewind back to (500,500), got (%d,%d)", kx, ky)
		}
		if bs.States[101].HP <= hpAfterHit {
			t.Fatalf("expected TimeHunter borrowed rewind to heal HP (before=%d after=%d)", hpAfterHit, bs.States[101].HP)
		}
	})

	// B. Thach Than E (10000109): E1 -> 1s -> E2 (384211) -> emerge Delayed -> 1579 swaps 330201 + Copy CD
	t.Run("StoneGodTwoStageE", func(t *testing.T) {
		c, room, _, bs, cap := setupKakashiDispatchRoom("kk-sg", 201, 10000109, 650, 500)
		now := time.Now().UnixMilli()
		if !c.executeActorSkill(room, 101, 10000055, 1, 201, 650, 500, now) {
			t.Fatalf("copy StoneGod failed")
		}
		cap.drain()
		if !c.executeActorSkill(room, 101, 10000055, 1, 0, 500, 500, now+10) {
			t.Fatalf("StoneGod borrowed E1 failed")
		}
		swE1, _ := collectWireSwapAndCD(t, cap.drain())
		if findWireSwap(swE1, 1, 384211) == nil {
			t.Fatalf("expected StoneGod E1 to swap slot 1 to 384211, got %+v", swE1)
		}
		if _, leaked := bs.States[101].ActiveBuffs[384111]; leaked {
			t.Fatalf("expected NO passive StoneGod shield 384111 on Kakashi")
		}
		time.Sleep(1050 * time.Millisecond)
		cap.drain()
		if !c.executeActorSkill(room, 101, 10000055, 1, 0, 630, 500, time.Now().UnixMilli()) {
			t.Fatalf("StoneGod borrowed E2 (384211) failed")
		}
		time.Sleep(580 * time.Millisecond)
		swE2, _ := collectWireSwapAndCD(t, cap.drain())
		ret := findWireSwap(swE2, 1, 330201)
		if ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected StoneGod E2 emerge to swap slot 1 back to 330201 with copy CD, got %+v", swE2)
		}
		if _, hasCopy := bs.States[101].ActiveBuffs[330203]; hasCopy {
			t.Fatalf("expected 330203 removed after StoneGod E2 completes")
		}
	})

	// C. Lu Bu E (10000075): E1 hit -> E2 (349211) -> 330201 + Copy CD; E1 timeout -> 330201 + Copy CD
	t.Run("LuBuTwoStageE", func(t *testing.T) {
		c, room, _, bs, cap := setupKakashiDispatchRoom("kk-lb", 201, 10000075, 620, 500)
		now := time.Now().UnixMilli()
		if !c.executeActorSkill(room, 101, 10000055, 1, 201, 620, 500, now) {
			t.Fatalf("copy LuBu failed")
		}
		cap.drain()
		enemyBefore := bs.States[201].HP
		if !c.executeActorSkill(room, 101, 10000055, 1, 0, 620, 500, now+10) {
			t.Fatalf("LuBu borrowed E1 failed")
		}
		time.Sleep(90 * time.Millisecond)
		if bs.States[201].HP >= enemyBefore {
			t.Fatalf("expected LuBu E1 arrive to damage enemy 201")
		}
		if _, leaked := bs.States[101].ActiveBuffs[349111]; leaked {
			t.Fatalf("expected NO LuBu passive empower 349111 on Kakashi")
		}
		swArrive, _ := collectWireSwapAndCD(t, cap.drain())
		if findWireSwap(swArrive, 1, 349211) == nil {
			t.Fatalf("expected LuBu E1 hit to swap slot 1 to E2 (349211), got %+v", swArrive)
		}
		hpAfterE1 := bs.States[201].HP
		if !c.executeActorSkill(room, 101, 10000055, 1, 0, 680, 500, time.Now().UnixMilli()) {
			t.Fatalf("LuBu borrowed E2 failed")
		}
		if bs.States[201].HP >= hpAfterE1 {
			t.Fatalf("expected LuBu E2 sweep to damage enemy 201")
		}
		swE2, _ := collectWireSwapAndCD(t, cap.drain())
		ret := findWireSwap(swE2, 1, 330201)
		if ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected LuBu E2 to swap slot 1 back to 330201 with copy CD, got %+v", swE2)
		}
	})

	// D. Quan Vu E (10000056): E1 dash -> E2 slash -> 330201 + Copy CD; also E1 timeout -> 330201 + Copy CD
	t.Run("QuanVuTwoStageE", func(t *testing.T) {
		c, room, _, bs, cap := setupKakashiDispatchRoom("kk-qv", 201, 10000056, 600, 500)
		now := time.Now().UnixMilli()
		if !c.executeActorSkill(room, 101, 10000055, 1, 201, 600, 500, now) {
			t.Fatalf("copy QuanVu failed")
		}
		cap.drain()
		if !c.executeActorSkill(room, 101, 10000055, 1, 0, 560, 500, now+10) {
			t.Fatalf("QuanVu borrowed E1 failed")
		}
		swE1, _ := collectWireSwapAndCD(t, cap.drain())
		if findWireSwap(swE1, 1, 331211) == nil {
			t.Fatalf("expected QuanVu E1 to swap slot 1 to E2 (331211), got %+v", swE1)
		}
		enemyBefore := bs.States[201].HP
		if !c.executeActorSkill(room, 101, 10000055, 1, 201, 600, 500, now+120) {
			t.Fatalf("QuanVu borrowed E2 failed")
		}
		if bs.States[201].HP >= enemyBefore {
			t.Fatalf("expected QuanVu E2 slash to damage enemy 201")
		}
		swE2, cds := collectWireSwapAndCD(t, cap.drain())
		ret := findWireSwap(swE2, 1, 330201)
		if ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected QuanVu E2 to swap slot 1 back to 330201 with copy CD, got %+v", swE2)
		}
		for _, cd := range cds {
			if cd.SlotNo == 10 {
				t.Fatalf("expected NO QuanVu slot-10 R recharge cooldown on Kakashi, got %+v", cds)
			}
		}
	})

	// E. Timeouts & Miss paths through dispatch + real BattleState cooldowns:
	t.Run("StoneGodAndQuanVuE1TimeoutAndLuBuMissAndTimeout", func(t *testing.T) {
		// 1) StoneGod E1 timeout (+3s OnTick)
		c1, r1, _, bs1, cap1 := setupKakashiDispatchRoom("kk-sg-to", 201, 10000109, 650, 500)
		now := time.Now().UnixMilli()
		c1.executeActorSkill(r1, 101, 10000055, 1, 201, 650, 500, now)
		c1.executeActorSkill(r1, 101, 10000055, 1, 0, 500, 500, now+10)
		cap1.drain()
		time.Sleep(3050 * time.Millisecond)
		c1.processTick(r1)
		swSG, _ := collectWireSwapAndCD(t, cap1.drain())
		if ret := findWireSwap(swSG, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected StoneGod E1 timeout to swap slot 1 back to 330201 with copy CD, got %+v", swSG)
		}
		if _, hasCopy := bs1.States[101].ActiveBuffs[330203]; hasCopy {
			t.Fatalf("expected 330203 removed after StoneGod E1 timeout")
		}

		// 2) QuanVu E1 timeout (+3s OnTick)
		c2, r2, _, bs2, cap2 := setupKakashiDispatchRoom("kk-qv-to", 201, 10000056, 650, 500)
		now = time.Now().UnixMilli()
		c2.executeActorSkill(r2, 101, 10000055, 1, 201, 650, 500, now)
		c2.executeActorSkill(r2, 101, 10000055, 1, 0, 560, 500, now+10)
		cap2.drain()
		time.Sleep(3050 * time.Millisecond)
		c2.processTick(r2)
		swQV, _ := collectWireSwapAndCD(t, cap2.drain())
		if ret := findWireSwap(swQV, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected QuanVu E1 timeout to swap slot 1 back to 330201 with copy CD, got %+v", swQV)
		}
		if _, hasCopy := bs2.States[101].ActiveBuffs[330203]; hasCopy {
			t.Fatalf("expected 330203 removed after QuanVu E1 timeout")
		}

		// 3) LuBu E1 miss (cast away from enemy) -> +50ms arrive immediately restores 330201 + copy CD
		c3, r3, _, bs3, cap3 := setupKakashiDispatchRoom("kk-lb-miss", 201, 10000075, 1100, 500)
		now = time.Now().UnixMilli()
		c3.executeActorSkill(r3, 101, 10000055, 1, 201, 1100, 500, now)
		// Wait: move within 960px to copy first, then cast downward to miss
		c3.executeActorSkill(r3, 101, 10000055, 1, 0, 500, 740, now+10)
		time.Sleep(90 * time.Millisecond)
		swLBMiss, _ := collectWireSwapAndCD(t, cap3.drain())
		if ret := findWireSwap(swLBMiss, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected LuBu E1 miss to immediately swap slot 1 back to 330201 with copy CD, got %+v", swLBMiss)
		}
		if _, hasCopy := bs3.States[101].ActiveBuffs[330203]; hasCopy {
			t.Fatalf("expected 330203 removed after LuBu E1 miss")
		}

		// 4) LuBu E1 hit timeout (+3s Delayed) -> swaps slot 1 back to 330201 + copy CD
		c4, r4, _, bs4, cap4 := setupKakashiDispatchRoom("kk-lb-to", 201, 10000075, 620, 500)
		now = time.Now().UnixMilli()
		c4.executeActorSkill(r4, 101, 10000055, 1, 201, 620, 500, now)
		c4.executeActorSkill(r4, 101, 10000055, 1, 0, 620, 500, now+10)
		time.Sleep(90 * time.Millisecond)
		cap4.drain()
		time.Sleep(3050 * time.Millisecond)
		swLBTO, _ := collectWireSwapAndCD(t, cap4.drain())
		if ret := findWireSwap(swLBTO, 1, 330201); ret == nil || ret.EndTimeMS == 0 {
			t.Fatalf("expected LuBu E1 3s timeout to swap slot 1 back to 330201 with copy CD, got %+v", swLBTO)
		}
		if _, hasCopy := bs4.States[101].ActiveBuffs[330203]; hasCopy {
			t.Fatalf("expected 330203 removed after LuBu E1 timeout")
		}
	})
}
