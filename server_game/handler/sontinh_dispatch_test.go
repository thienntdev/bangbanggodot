package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSonTinhDispatch_BasicPreMissingSpaceFormRescueBoulderIgnoreArmorAndRCurse(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("sontinh-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000051)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000051)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500) // 50px from 201 -> inside 120px boulder splash

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2575, 1, 10000051, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 650, 500)
	bs.AddMember(202, 6000, 2, 10000001, 700, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	bs.States[101].HP = 1500 // savedHP before Space transform
	room.Battle = bs

	// 1. Space (326301): 100ms windup -> blink to (620,500) & heal to MaxHP -> 1000ms land 3.51x -> 2600ms active form
	if !c.executeActorSkill(room, 101, 10000051, 2, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Son Tinh Space to execute")
	}
	time.Sleep(130 * time.Millisecond)
	c.processTick(room)
	if px, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); px != 620 {
		t.Fatalf("expected Space gathering blink to X=620, got X=%d", px)
	}
	if bs.States[101].HP != bs.States[101].MaxHP {
		t.Fatalf("expected Space gathering to heal to MaxHP %d, got %d", bs.States[101].MaxHP, bs.States[101].HP)
	}

	// Wait 1000ms for landing smash (3.51x in 168px)
	hp201PreLand := bs.States[201].HP
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	if bs.States[201].HP >= hp201PreLand {
		t.Fatalf("expected Space landing smash to damage 201")
	}

	// Wait another 1650ms for active form (2600ms total)
	time.Sleep(1650 * time.Millisecond)
	c.processTick(room)
	if _, ok := bs.States[101].ActiveBuffs[326321]; !ok {
		t.Fatalf("expected active form buff 326321 at +2600ms")
	}

	// 2. Boulder basic attack (326331): 100ms windup -> ignores armor & splashes 120px onto 202
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)
	roomMgr.SetMemberPos(room.ID, 202, 760, 500)
	hp201PreB := bs.States[201].HP
	hp202PreB := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000051, 0, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Boulder basic attack to execute")
	}
	for i := 0; i < 10; i++ {
		time.Sleep(45 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreB || bs.States[202].HP >= hp202PreB {
		t.Fatalf("expected Boulder to hit 201 (%d->%d) and 120px splash 202 (%d->%d)", hp201PreB, bs.States[201].HP, hp202PreB, bs.States[202].HP)
	}

	// 3. Lethal hit during active form -> rescued (no death), restores savedHP=1500!
	roomMgr.SetMemberPos(room.ID, 201, 640, 500)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template:    301100,
			StartX:      640,
			StartY:      500,
			DestX:       600,
			DestY:       500,
			Speed:       1000,
			School:      "true",
			RawOverride: 99999,
		}},
	})
	for i := 0; i < 4; i++ {
		time.Sleep(30 * time.Millisecond)
		c.processTick(room)
	}
	if !bs.States[101].Alive || bs.States[101].HP != 1500 {
		t.Fatalf("expected Son Tinh rescued (alive=true) and restored to savedHP=1500, got alive=%v hp=%d", bs.States[101].Alive, bs.States[101].HP)
	}
}

func TestSonTinhDispatch_RFX_SpaceBoulderCursorBackwardOverBlockersMaxRangeAndEBoulders(t *testing.T) {
	const (
		sonID    uint32 = 9501
		frontID  uint32 = 9502
		backID   uint32 = 9503
		behindID uint32 = 9504
		sideUpID uint32 = 9505
		sideDnID uint32 = 9506
	)
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "sontinh-boulder-r", sonID, 10000051, 500, 500, frontID, 680, 500)
	for _, m := range []struct {
		id   uint32
		x, y int16
	}{
		{backID, 900, 500},   // behind blocker frontID & wall
		{behindID, 350, 500}, // behind Son Tinh
		{sideUpID, 838, 410}, // -15deg E fan splash target (~350px)
		{sideDnID, 838, 590}, // +15deg E fan splash target (~350px)
	} {
		rm.AddMember(room.ID, m.id, nil, 2)
		rm.SetMemberTank(room.ID, m.id, 10000001)
		rm.InitMemberBehavior(room.ID, m.id, 10000001)
		rm.SetMemberPos(room.ID, m.id, m.x, m.y)
		bs.AddMember(m.id, 6000, 2, 10000001, m.x, m.y)
	}
	// Static wall between (500,500) and backID (900,500)
	bs.Walls = []game.WallRect{{Left: 740, Top: 440, Right: 770, Bottom: 560}}
	// Destructible crate near max range empty-ground landing (1052, 500)
	const crateID uint32 = (3 << 26) | 9601
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*game.MapNPC)
	}
	bs.NPCs[crateID] = &game.MapNPC{
		ID: crateID, Template: 2001, X: 1120, Y: 500, Width: 48, Height: 48,
		HP: 400, MaxHP: 400, Camp: 0, Type: 1, Alive: true,
	}
	members := rm.GetMembers(room.ID)
	buildPosMap := func() map[uint32]*game.MemberPos {
		now := time.Now().UnixMilli()
		out := make(map[uint32]*game.MemberPos, len(members))
		for _, mid := range members {
			x, y := rm.GetMemberPosAt(room.ID, mid, now)
			out[mid] = &game.MemberPos{X: x, Y: y}
		}
		return out
	}

	// 1. Chiêu R (326401): spawns SceneItem 326401 (ObjectKind 4) -> emits m_delVec after 1000ms (playing remove/sceneItem_si_shanjing_r01 FX).
	cap.drain()
	if !c.executeActorSkill(room, sonID, 10000051, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Son Tinh R cast to succeed")
	}
	rObjs := collectAddObjects(t, cap.drain())
	var rObjID uint32
	for _, o := range rObjs {
		if o.tplID == 326401 && o.kind == 4 {
			rObjID = o.objID
		}
	}
	if rObjID == 0 {
		t.Fatalf("expected R to spawn SceneItem 326401 with ObjectKind=4, got %+v", rObjs)
	}
	time.Sleep(1100 * time.Millisecond)
	rDelFrames := cap.drain()
	if !hasSyncSceneDelObj(rDelFrames, rObjID) {
		t.Fatalf("expected R expiry after 1s to emit m_delVec removing %d so remove/sceneItem_si_shanjing_r01 plays", rObjID)
	}
	beh := rm.GetMemberBehavior(room.ID, sonID, 10000051)
	hpFrontBeforeR := bs.States[frontID].HP
	c.dispatchActionResult(room, sonID, 10000051, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: sonID, TankID: 10000051, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000051),
	}, time.Now().UnixMilli()+50))
	if !bs.HasBuffFromCaster(frontID, 326403, sonID, time.Now().UnixMilli()+50) {
		t.Fatal("expected R curse aura 326403 on frontID")
	}
	c.dispatchActionResult(room, sonID, 10000051, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: sonID, TankID: 10000051, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000051),
		PhysAttack: bs.GetEffectivePhysAttack(sonID, time.Now().UnixMilli()),
	}, time.Now().UnixMilli()+4500))
	if bs.States[frontID].HP >= hpFrontBeforeR {
		t.Fatalf("expected R curse shatter damage on frontID (%d->%d)", hpFrontBeforeR, bs.States[frontID].HP)
	}

	// Activate Space -> skip forward 2700ms into active Stone form.
	if !c.executeActorSkill(room, sonID, 10000051, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Space cast to succeed")
	}
	c.dispatchActionResult(room, sonID, 10000051, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: sonID, TankID: 10000051, Camp: 1, PosX: 500, PosY: 500, HP: bs.States[sonID].HP, Config: game.GetTankConfig(10000051),
	}, time.Now().UnixMilli()+200))
	c.dispatchActionResult(room, sonID, 10000051, 0, beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: sonID, TankID: 10000051, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000051),
	}, time.Now().UnixMilli()+3000))
	if _, ok := bs.States[sonID].ActiveBuffs[326321]; !ok {
		t.Fatal("expected Son Tinh to be in active Stone form (326321)")
	}

	launchBoulderAndWaitEnd := func(aimX, aimY int16) ([]*game.BulletFlight, []uint32, []uint32) {
		t.Helper()
		bs.ClearSlotCooldown(sonID, 0)
		now := time.Now().UnixMilli()
		if !c.executeActorSkill(room, sonID, 10000051, 0, 0, aimX, aimY, now) {
			t.Fatalf("expected boulder fire to (%d,%d) to succeed", aimX, aimY)
		}
		cap.drain()
		c.dispatchActionResult(room, sonID, 10000051, 0, beh.OnTick(&game.ActorContext{
			RoomID: room.ID, ActorID: sonID, TankID: 10000051, Camp: 1, PosX: 500, PosY: 500,
			Config: game.GetTankConfig(10000051), PhysAttack: bs.GetEffectivePhysAttack(sonID, now+120),
		}, now+150))
		var launched []*game.BulletFlight
		for _, b := range bs.Bullets {
			if b.OwnerID == sonID && b.Template == 326331 {
				launched = append(launched, b)
			}
		}
		if len(launched) == 0 {
			t.Fatalf("expected boulder projectile launched toward (%d,%d)", aimX, aimY)
		}
		var maxEnd int64
		for _, b := range launched {
			if b.StartTime+b.LifeMS > maxEnd {
				maxEnd = b.StartTime + b.LifeMS
			}
		}
		cap.drain()
		tickRes := bs.TickAt(maxEnd+50, buildPosMap())
		c.broadcastTickResult(room, bs, members, tickRes)
		blown, over := collectSceneBlownAndExpired(t, cap.drain())
		return launched, blown, over
	}

	// 2. Throw behind frontline enemy frontID (680,500) and static wall (740..770) to hit backID (900,500).
	hpFrontBefore := bs.States[frontID].HP
	hpBackBefore := bs.States[backID].HP
	bOver, blownOver, overOver := launchBoulderAndWaitEnd(900, 500)
	if len(bOver) != 1 || bOver[0].DestX != 900 || bOver[0].DestY != 500 || len(blownOver) != 1 || len(overOver) != 0 {
		t.Fatalf("expected boulder to reach (900,500) and blow up cleanly, bullets=%+v blown=%v over=%v", bOver, blownOver, overOver)
	}
	if bs.States[frontID].HP != hpFrontBefore {
		t.Fatalf("expected boulder thrown to (900,500) NOT to be intercepted by frontID at (680,500)")
	}
	if bs.States[backID].HP >= hpBackBefore {
		t.Fatalf("expected boulder explosion at (900,500) to damage backID (%d->%d)", hpBackBefore, bs.States[backID].HP)
	}

	// 3. Aim behind Son Tinh -> hits behindID at (350,500) and explodes.
	hpBehindBefore := bs.States[behindID].HP
	bBack, blownBack, _ := launchBoulderAndWaitEnd(350, 500)
	if len(bBack) != 1 || bBack[0].DestX != 350 || bBack[0].DestY != 500 || len(blownBack) != 1 {
		t.Fatalf("expected backward boulder at (350,500) to blow up, got %+v blown=%v", bBack, blownBack)
	}
	if bs.States[behindID].HP >= hpBehindBefore {
		t.Fatalf("expected backward boulder to damage behindID at (350,500) (%d->%d)", hpBehindBefore, bs.States[behindID].HP)
	}

	// 4. Aim far beyond 552px (1800,500) -> clamps to max range (1052,500), ALWAYS explodes via m_blowUpVec, and splashes crate at (1120,500).
	crateBefore := bs.NPCs[crateID].HP
	bFar, blownFar, overFar := launchBoulderAndWaitEnd(1800, 500)
	if len(bFar) != 1 || bFar[0].DestX != 1052 || bFar[0].DestY != 500 || len(blownFar) != 1 || len(overFar) != 0 {
		t.Fatalf("expected max-range boulder at (1052,500) to emit m_blowUpVec (empty over), dest=(%.0f,%.0f) blown=%v over=%v", bFar[0].DestX, bFar[0].DestY, blownFar, overFar)
	}
	if bs.NPCs[crateID].HP >= crateBefore {
		t.Fatalf("expected max-range boulder explosion at (1052,500) to splash crate at (1120,500) (%d->%d)", crateBefore, bs.NPCs[crateID].HP)
	}

	// 5. E + Space -> throws 3 boulders at cursor distance (350px), ALL 3 explode via m_blowUpVec and splash spread enemies.
	rm.SetMemberPos(room.ID, backID, 850, 500)
	if !c.executeActorSkill(room, sonID, 10000051, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected E rage cast in Stone form to succeed")
	}
	bs.States[sonID].HP = 1500 // verify 50% lifesteal heals
	hpCenterBefore := bs.States[backID].HP
	hpUpBefore := bs.States[sideUpID].HP
	hpDnBefore := bs.States[sideDnID].HP
	bRage, blownRage, overRage := launchBoulderAndWaitEnd(850, 500)
	if len(bRage) != 3 || len(blownRage) != 3 || len(overRage) != 0 {
		t.Fatalf("expected 3 E+Space boulders to all explode via m_blowUpVec, bullets=%d blown=%v over=%v", len(bRage), blownRage, overRage)
	}
	if bs.States[backID].HP >= hpCenterBefore || bs.States[sideUpID].HP >= hpUpBefore || bs.States[sideDnID].HP >= hpDnBefore {
		t.Fatalf("expected all 3 E+Space boulders to splash targets (center %d->%d, up %d->%d, down %d->%d)",
			hpCenterBefore, bs.States[backID].HP, hpUpBefore, bs.States[sideUpID].HP, hpDnBefore, bs.States[sideDnID].HP)
	}
	if bs.States[sonID].HP <= 1500 {
		t.Fatalf("expected E+Space boulder explosion 50%% lifesteal to heal Son Tinh above 1500, got %d", bs.States[sonID].HP)
	}
}
