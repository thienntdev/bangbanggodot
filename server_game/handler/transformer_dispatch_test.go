package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestTransformerDispatch_PassiveStackER15PctReactionAndSpaceBeam(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("transformer-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000049)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000049)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2600, 1, 10000049, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 680, 500)
	bs.Walls = []game.WallRect{{Left: 570, Top: 450, Right: 600, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000049, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000049, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000049),
		}))
	}

	// 1. E (324201) pierces wall -> hits 201, stacks passive 324111 (1 stack) & marks 324203.
	if !c.executeActorSkill(room, 101, 10000049, 1, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Transformer E to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[324203]; !ok {
		t.Fatalf("expected E mark 324203 on 201")
	}
	if b, ok := bs.States[101].ActiveBuffs[324111]; !ok || b.Stacks != 1 {
		t.Fatalf("expected 1 stack of passive 324111, got %+v", b)
	}

	// 2. R (324401) pierces wall -> hits 201 -> triggers E<->R reaction (324411 stun + 324413 amp + 15% MaxHP energy dmg) & 2nd stack of 324111!
	hp201PreR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000049, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Transformer R to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[324411]; !ok {
		t.Fatalf("expected E<->R stun 324411 on 201")
	}
	if _, ok := bs.States[201].ActiveBuffs[324413]; !ok {
		t.Fatalf("expected Space amp 324413 on 201")
	}
	if b, ok := bs.States[101].ActiveBuffs[324111]; !ok || b.Stacks != 2 {
		t.Fatalf("expected 2 stacks of passive 324111 after R hit, got %+v", b)
	}
	if hp201PreR-bs.States[201].HP < 800 {
		t.Fatalf("expected R + 15%% MaxHP reaction to deal heavy damage, lost %d", hp201PreR-bs.States[201].HP)
	}

	// 3. Space (324301): 100ms windup + 1000ms beam -> deals 2.5x + 15% MaxHP (x1.5 vs 324413) & stuns 324313!
	hp201PreSp := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000049, 2, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Transformer Space to execute")
	}
	for i := 0; i < 24; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[324313]; !ok {
		t.Fatalf("expected Space stun 324313 on 201")
	}
	if hp201PreSp-bs.States[201].HP < 1000 {
		t.Fatalf("expected amplified Space beam (2.5x + 15%% MaxHP)*1.5 to deal heavy damage, lost %d", hp201PreSp-bs.States[201].HP)
	}
}

func TestTransformerDispatch_EMissMaxAndNearExplodeAndPropPass_RMaxExpiry(t *testing.T) {
	const (
		tfID    uint32 = 8101
		enemyID uint32 = 8102
		crateID uint32 = 9101
	)
	// Place enemy off-line at (700, 610): 110px from (700, 500), inside E's 144px blast radius!
	c, rm, room, bs, cap := newProjectileRangeHarness(t, "test-tf-er-expiry", tfID, 10000049, 500, 500, enemyID, 700, 610)
	bs.NPCs = map[uint32]*game.MapNPC{
		crateID: {ID: crateID, Template: 1001, Camp: 0, Type: 1, X: 600, Y: 500, Width: 72, Height: 72, HP: 400, MaxHP: 400, Alive: true}, // Destructible obstacle right on bullet line!
	}
	members := rm.GetMembers(room.ID)

	// 1. Cast E nearby to designated point (700, 500) across crate at (600, 500).
	if !c.executeActorSkill(room, tfID, 10000049, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatal("expected nearby Transformer E cast to succeed")
	}
	time.Sleep(120 * time.Millisecond)
	c.processTick(room)

	var nearEBullet *game.BulletFlight
	for _, b := range bs.Bullets {
		if b.OwnerID == tfID && b.Template == 324201 {
			nearEBullet = b
			break
		}
	}
	if nearEBullet == nil {
		t.Fatalf("expected nearby E bullet 324201 to spawn")
	}
	fires := collectSyncFires(t, cap.drain())
	var wireNearE *decodedSyncFire
	for i := range fires {
		if fires[i].BulletID == nearEBullet.ID {
			wireNearE = &fires[i]
			break
		}
	}
	if wireNearE == nil || wireNearE.DestX != 700 || wireNearE.DestY != 500 {
		t.Fatalf("expected 1564 NotifyFire for nearby E to target (700,500) past crate (not clipped), got %+v", wireNearE)
	}

	hpBeforeNearE := bs.States[enemyID].HP
	nearTick := bs.TickAt(nearEBullet.StartTime+nearEBullet.LifeMS+50, map[uint32]*game.MemberPos{
		tfID:    {X: 500, Y: 500},
		enemyID: {X: 700, Y: 610},
	})
	c.broadcastTickResult(room, bs, members, nearTick)
	blownNear, overNear := collectSceneBlownAndExpired(t, cap.drain())
	if len(blownNear) != 1 || blownNear[0] != nearEBullet.ID || len(overNear) != 0 {
		t.Fatalf("expected nearby E to explode with m_blowUpVec [%d] (empty over), got blown=%v over=%v", nearEBullet.ID, blownNear, overNear)
	}
	if bs.NPCs[crateID].HP != 400 {
		t.Fatalf("expected E to skip destructible crate 9101 (OnlyCombatTargets), got crate HP=%d", bs.NPCs[crateID].HP)
	}
	if bs.States[enemyID].HP >= hpBeforeNearE || !bs.HasBuffFromCaster(enemyID, 324202, tfID, time.Now().UnixMilli()+50) {
		t.Fatalf("expected nearby E explosion at (700,500) to damage & slow enemy at (700,610) (%d->%d)", hpBeforeNearE, bs.States[enemyID].HP)
	}

	// 2. Cast E at far cursor (1500, 500) with enemy near max-range endpoint at (1220, 600) (100px from 1220,500).
	rm.SetMemberPos(room.ID, enemyID, 1220, 600)
	bs.ClearSlotCooldown(tfID, 1)
	if !c.executeActorSkill(room, tfID, 10000049, 1, 0, 1500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected max-range E cast to succeed")
	}
	time.Sleep(120 * time.Millisecond)
	c.processTick(room)

	var maxEBullet *game.BulletFlight
	for _, b := range bs.Bullets {
		if b.OwnerID == tfID && b.Template == 324201 {
			maxEBullet = b
			break
		}
	}
	if maxEBullet == nil || maxEBullet.DestX != 1220 || maxEBullet.DestY != 500 {
		t.Fatalf("expected max-range E bullet clamped to 720px (1220,500), got %+v", maxEBullet)
	}
	hpBeforeMaxE := bs.States[enemyID].HP
	maxETick := bs.TickAt(maxEBullet.StartTime+maxEBullet.LifeMS+50, map[uint32]*game.MemberPos{
		tfID:    {X: 500, Y: 500},
		enemyID: {X: 1220, Y: 600},
	})
	c.broadcastTickResult(room, bs, members, maxETick)
	blownMax, overMax := collectSceneBlownAndExpired(t, cap.drain())
	if len(blownMax) != 1 || blownMax[0] != maxEBullet.ID || len(overMax) != 0 {
		t.Fatalf("expected max-range E miss to explode at 720px via m_blowUpVec, got blown=%v over=%v", blownMax, overMax)
	}
	if bs.States[enemyID].HP >= hpBeforeMaxE {
		t.Fatalf("expected max-range E endpoint explosion at (1220,500) to hit enemy at (1220,600), HP stayed %d", hpBeforeMaxE)
	}

	// 3. Cast R aiming close (650, 500) across crate at (600, 500) with enemy at (1100, 500):
	// must project full 720px to (1220,500), skip crate, hit enemy along path, and expire cleanly via m_overVec!
	rm.SetMemberPos(room.ID, enemyID, 1100, 500)
	cap.drain()
	if !c.executeActorSkill(room, tfID, 10000049, 10, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R cast to succeed")
	}
	time.Sleep(120 * time.Millisecond)
	c.processTick(room)

	var rBullet *game.BulletFlight
	for _, b := range bs.Bullets {
		if b.OwnerID == tfID && b.Template == 324401 {
			rBullet = b
			break
		}
	}
	if rBullet == nil || rBullet.DestX != 1220 || rBullet.DestY != 500 {
		t.Fatalf("expected R bullet projected full 720px to (1220,500), got %+v", rBullet)
	}
	rFires := collectSyncFires(t, cap.drain())
	var wireR *decodedSyncFire
	for i := range rFires {
		if rFires[i].BulletID == rBullet.ID {
			wireR = &rFires[i]
			break
		}
	}
	if wireR == nil || wireR.DestX != 1220 || wireR.DestY != 500 {
		t.Fatalf("expected 1564 NotifyFire for R to terminate at (1220,500), got %+v", wireR)
	}

	hpBeforeR := bs.States[enemyID].HP
	rPos := map[uint32]*game.MemberPos{
		tfID:    {X: 500, Y: 500},
		enemyID: {X: 1100, Y: 500},
	}
	// Step past mid-flight (hit enemy) and end-of-flight (expire cleanly at 720px).
	midTickR := bs.TickAt(rBullet.StartTime+rBullet.LifeMS-40, rPos)
	c.broadcastTickResult(room, bs, members, midTickR)
	cap.drain()
	if bs.States[enemyID].HP >= hpBeforeR {
		t.Fatalf("expected 720px R laser to pierce through crate and hit enemy at (1100,500), HP stayed %d", hpBeforeR)
	}
	if bs.NPCs[crateID].HP != 400 {
		t.Fatalf("expected R to ignore destructible crate 9101, got crate HP=%d", bs.NPCs[crateID].HP)
	}
	endTickR := bs.TickAt(rBullet.StartTime+rBullet.LifeMS+50, rPos)
	c.broadcastTickResult(room, bs, members, endTickR)
	blownR, overR := collectSceneBlownAndExpired(t, cap.drain())
	if len(blownR) != 0 || len(overR) != 1 || overR[0] != rBullet.ID {
		t.Fatalf("expected R to expire cleanly at 720px via m_overVec [%d] (empty blowUp), got blown=%v over=%v", rBullet.ID, blownR, overR)
	}
}
