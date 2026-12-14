package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestNightWingDispatchProximityScalingRReturnAndWound(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	const (
		nwID    uint32 = 1141
		enemyID uint32 = 1142
	)
	room := roomMgr.CreateRoom("nw-test", 1, 1, 1, 0, nwID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, nwID, 10000114)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, nwID, 10000114)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, nwID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 560, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(nwID, 2258, 1, 10000114, 500, 500)
	bs.SetMemberMP(nwID, 100, 100, 0, 0)
	bs.AddMember(enemyID, 6000, 2, 10000019, 560, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, nwID, 10000114)
	nw := beh.(*game.NightWingBehavior)
	spawnCtx := &game.ActorContext{ActorID: nwID, TankID: 10000114, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000114)}
	nw.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, nwID, 10000114, 0, nw.OnSpawnResult(spawnCtx))

	// 1. Proximity scaling: close-range basic (60px) deals more damage than far-range basic (380px)
	if !c.executeActorSkill(room, nwID, 10000114, 0, 0, 600, 500, now) {
		t.Fatalf("expected close basic cast")
	}
	closePos := map[uint32]*game.MemberPos{nwID: {X: 500, Y: 500}, enemyID: {X: 560, Y: 500}}
	hp0 := bs.States[enemyID].HP
	for step := 1; step <= 10; step++ {
		time.Sleep(20 * time.Millisecond)
		tr := bs.Tick(closePos)
		if len(tr.BulletHits) > 0 {
			break
		}
	}
	closeLoss := hp0 - bs.States[enemyID].HP
	if closeLoss <= 0 {
		t.Fatalf("expected positive close-range basic damage")
	}

	roomMgr.SetMemberPos(room.ID, enemyID, 880, 500)
	farPos := map[uint32]*game.MemberPos{nwID: {X: 500, Y: 500}, enemyID: {X: 880, Y: 500}}
	if !c.executeActorSkill(room, nwID, 10000114, 0, 0, 900, 500, time.Now().UnixMilli()+2000) {
		t.Fatalf("expected far basic cast")
	}
	hp1 := bs.States[enemyID].HP
	for step := 1; step <= 25; step++ {
		time.Sleep(35 * time.Millisecond)
		tr := bs.Tick(farPos)
		if len(tr.BulletHits) > 0 {
			break
		}
	}
	farLoss := hp1 - bs.States[enemyID].HP
	if farLoss <= 0 || closeLoss <= farLoss {
		t.Fatalf("expected closeLoss (%d) > farLoss (%d) due to 408px proximity scaling", closeLoss, farLoss)
	}

	// 2. E puts Night Wing in stealth + deducts 15 MP; taking damage breaks stealth
	if !c.executeActorSkill(room, nwID, 10000114, 1, 0, 500, 500, time.Now().UnixMilli()+2500) {
		t.Fatalf("expected E cast")
	}
	if bs.States[nwID].MP != 85 {
		t.Fatalf("expected MP=85 after E (-15), got %d", bs.States[nwID].MP)
	}
	if !bs.HasBuffFromCaster(nwID, 390201, nwID, time.Now().UnixMilli()) {
		t.Fatalf("expected stealth buff 390201 active")
	}
	brkRes := nw.OnTakeDamage(&game.ActorContext{ActorID: nwID, TankID: 10000114, Camp: 1, HPLoss: 50, HasHPLoss: true}, enemyID, 50, false)
	c.dispatchActionResult(room, nwID, 10000114, 0, brkRes)
	if bs.HasBuffFromCaster(nwID, 390201, nwID, time.Now().UnixMilli()) {
		t.Fatalf("expected stealth buff 390201 removed on taking HP loss")
	}

	// 3. R return dart 390411 (ReturnToCaster + HomingInterceptable) hits enemy in bs.Tick
	rCast := nw.OnUseSkill(&game.ActorContext{ActorID: nwID, TankID: 10000114, Camp: 1, PosX: 500, PosY: 500, MP: 100, HasMP: true}, 10, 0, 900, 500)
	rFires := rCast.Delayed[0].RunEx(&game.DelayedContext{PosX: 500, PosY: 500})
	retRes := rFires.Fires[0].OnEnd(900, 500)
	c.dispatchActionResult(room, nwID, 10000114, 10, retRes)
	retPos := map[uint32]*game.MemberPos{nwID: {X: 500, Y: 500}, enemyID: {X: 700, Y: 500}}
	hpBeforeRet := bs.States[enemyID].HP
	retHit := false
	for step := 1; step <= 20; step++ {
		time.Sleep(25 * time.Millisecond)
		tr := bs.Tick(retPos)
		for _, bh := range tr.BulletHits {
			if bh.Template == 390411 && bh.TargetID == enemyID {
				retHit = true
			}
		}
		if retHit {
			break
		}
	}
	if !retHit || bs.States[enemyID].HP >= hpBeforeRet {
		t.Fatalf("expected R return dart 390411 to hit enemy and deal real damage (retHit=%v, before=%d, after=%d)", retHit, hpBeforeRet, bs.States[enemyID].HP)
	}

	// 4. Casting R via slot 3 alias also succeeds and sets SlotNo=10 cooldown
	bs.ClearSlotCooldown(nwID, 10)
	if !c.executeActorSkill(room, nwID, 10000114, 3, 0, 900, 500, time.Now().UnixMilli()+4000) {
		t.Fatalf("expected NightWing R via slot 3 to succeed")
	}
	if !bs.IsSlotOnCooldown(nwID, 10, time.Now().UnixMilli()+100) {
		t.Fatalf("expected slot 10 server CD active after R cast via slot 3")
	}
}
