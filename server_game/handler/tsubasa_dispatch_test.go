package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestTsubasaDispatchRealDamageReflectAndInterrupt(t *testing.T) {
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
		tsbID   uint32 = 1111
		enemyID uint32 = 1112
	)
	room := roomMgr.CreateRoom("tsubasa-test", 1, 1, 1, 0, tsbID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, tsbID, 10000111)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, tsbID, 10000111)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, tsbID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(tsbID, 4000, 1, 10000111, 500, 500)
	bs.SetMemberMP(tsbID, 150, 150, 0, 0)
	bs.AddMember(enemyID, 8000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, tsbID, 10000111)
	tb := beh.(*game.TsubasaBehavior)
	spawnCtx := &game.ActorContext{ActorID: tsbID, TankID: 10000111, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000111)}
	c.dispatchActionResult(room, tsbID, 10000111, 0, tb.OnSpawnResult(spawnCtx))

	// 1. Real basic attack damage through BattleState -> HP loss on enemy
	enemyBefore := bs.States[enemyID].HP
	if !c.executeActorSkill(room, tsbID, 10000111, 0, 0, 620, 500, now) {
		t.Fatalf("expected Tsubasa basic attack cast")
	}
	positions := map[uint32]*game.MemberPos{
		tsbID:   {X: 500, Y: 500},
		enemyID: {X: 620, Y: 500},
	}
	for step := 1; step <= 10; step++ {
		time.Sleep(25 * time.Millisecond)
		tr := bs.Tick(positions)
		if len(tr.BulletHits) > 0 {
			break
		}
	}
	if bs.States[enemyID].HP >= enemyBefore {
		t.Fatalf("expected real basic-attack HP loss on enemy, before=%d after=%d", enemyBefore, bs.States[enemyID].HP)
	}

	// 2. Cast E -> grants 386111 one-shot block/reflect -> enemy bullet triggers ProjectileBlockEvent -> OnProjectileBlocked removes 386111 and fires 386121
	if !c.executeActorSkill(room, tsbID, 10000111, 1, 0, 500, 650, now+300) {
		t.Fatalf("expected Tsubasa E cast")
	}
	if !bs.HasBuffFromCaster(tsbID, 386111, tsbID, now+310) {
		t.Fatalf("expected 386111 reflect buff after E")
	}
	if !c.executeActorSkill(room, enemyID, 10000019, 0, 0, 500, 500, now+320) {
		t.Fatalf("expected enemy basic cast")
	}
	var gotBlock bool
	for step := 1; step <= 10; step++ {
		time.Sleep(25 * time.Millisecond)
		tr := bs.Tick(positions)
		if len(tr.ProjectileBlocks) > 0 {
			gotBlock = true
			for _, pb := range tr.ProjectileBlocks {
				pCtx := &game.ActorContext{
					RoomID: room.ID, ActorID: pb.DefenderID, TankID: 10000111, Camp: 1,
					PosX: 500, PosY: 500, TargetX: pb.AttackerX, TargetY: pb.AttackerY,
					AttackerAttack: pb.AttackerAttack, Config: game.GetTankConfig(10000111),
				}
				c.dispatchActionResult(room, tsbID, 10000111, 10, tb.OnProjectileBlocked(pCtx, pb.AttackerID, pb.Reflected))
			}
			break
		}
	}
	if !gotBlock {
		t.Fatalf("expected ProjectileBlockEvent on 386111")
	}
	if bs.HasBuffFromCaster(tsbID, 386111, tsbID, time.Now().UnixMilli()) {
		t.Fatalf("expected 386111 to be consumed after blocking 1 projectile")
	}
	// Human C510 OnReflectReply fires 386121
	rCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: tsbID, TankID: 10000111, Camp: 1,
		PosX: 500, PosY: 500, Config: game.GetTankConfig(10000111),
	}
	reply := tb.OnReflectReply(rCtx, 620, 500)
	if len(reply.Fires) != 1 || reply.Fires[0].Template != 386121 {
		t.Fatalf("expected OnReflectReply to fire 386121, got %+v", reply.Fires)
	}

	// 3. Space windup CC interrupt cancels Space and stops skill
	ccE := tb.OnTakeDamage(&game.ActorContext{ActorID: tsbID, TankID: 10000111, Camp: 1, PosX: 500, PosY: 500, Controlled: true}, enemyID, 10, false)
	c.dispatchActionResult(room, tsbID, 10000111, 1, ccE)
	tNow := time.Now().UnixMilli() + 500
	if !c.executeActorSkill(room, tsbID, 10000111, 2, 0, 900, 500, tNow) {
		t.Fatalf("expected Tsubasa Space cast (mp=%d canCast=%v moveLocked=%v)", bs.States[tsbID].MP, bs.CanCastSlot(tsbID, 2, tNow), tb.IsMoveLocked(tNow))
	}
	if !tb.IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected Tsubasa move-locked during Space windup")
	}
	ccRes := tb.OnTakeDamage(&game.ActorContext{ActorID: tsbID, TankID: 10000111, Camp: 1, PosX: 500, PosY: 500, Controlled: true}, enemyID, 10, false)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != 386301 {
		t.Fatalf("expected SkillStop 386301 on Space windup CC, got %+v", ccRes)
	}
}
