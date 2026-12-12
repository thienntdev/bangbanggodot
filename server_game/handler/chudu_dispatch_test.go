package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestChuDuDispatchRealDamageSpaceLockAndRChannel(t *testing.T) {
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
		cdID    uint32 = 1121
		enemyID uint32 = 1122
	)
	room := roomMgr.CreateRoom("chudu-test", 1, 1, 1, 0, cdID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, cdID, 10000112)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, cdID, 10000112)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, cdID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 650, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(cdID, 4000, 1, 10000112, 500, 500)
	bs.SetMemberMP(cdID, 100, 100, 0, 0)
	bs.AddMember(enemyID, 8000, 2, 10000019, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, cdID, 10000112)
	cd := beh.(*game.ChuDuBehavior)
	spawnCtx := &game.ActorContext{ActorID: cdID, TankID: 10000112, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000112)}
	c.dispatchActionResult(room, cdID, 10000112, 0, cd.OnSpawnResult(spawnCtx))

	// 1. 388141 locks Space after spawn until basic attack hits enemy
	if bs.CanCastSlot(cdID, 2, now+10) {
		t.Fatalf("expected 388141 to block Space after spawn")
	}
	enemyBefore := bs.States[enemyID].HP
	if !c.executeActorSkill(room, cdID, 10000112, 0, 0, 650, 500, now) {
		t.Fatalf("expected ChuDu basic attack cast")
	}
	positions := map[uint32]*game.MemberPos{
		cdID:    {X: 500, Y: 500},
		enemyID: {X: 650, Y: 500},
	}
	for step := 1; step <= 10; step++ {
		time.Sleep(25 * time.Millisecond)
		tr := bs.Tick(positions)
		if len(tr.BulletHits) > 0 {
			for _, bh := range tr.BulletHits {
				bCtx := &game.ActorContext{RoomID: room.ID, ActorID: cdID, TankID: 10000112, Camp: 1, PosX: 500, PosY: 500, TargetX: bh.HitX, TargetY: bh.HitY}
				c.dispatchActionResult(room, cdID, 10000112, 0, cd.OnBulletHit(bCtx, bh.Template, bh.TargetID))
			}
			break
		}
	}
	if bs.States[enemyID].HP >= enemyBefore {
		t.Fatalf("expected real basic-attack HP loss on enemy, before=%d after=%d", enemyBefore, bs.States[enemyID].HP)
	}
	if !bs.CanCastSlot(cdID, 2, time.Now().UnixMilli()) {
		t.Fatalf("expected Space unlocked after basic attack hit removed 388141")
	}

	// 2. R ready windup -> IsMoveLocked + CC interrupt stops skill and applies 6000ms CD
	if !c.executeActorSkill(room, cdID, 10000112, 10, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected ChuDu R cast")
	}
	if !cd.IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected ChuDu move-locked during R windup")
	}
	ccRes := cd.OnTakeDamage(&game.ActorContext{ActorID: cdID, TankID: 10000112, Camp: 1, PosX: 500, PosY: 500, Controlled: true}, enemyID, 10, false)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != 388401 || len(ccRes.Cooldowns) != 1 || ccRes.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected SkillStop 388401 and 6000ms CD on R windup CC, got %+v", ccRes)
	}

	// 3. R channel -> live cancel via executeActorSkill (BypassCooldown) + external silence bypasses 388402
	rCast := cd.OnUseSkill(&game.ActorContext{ActorID: cdID, TankID: 10000112, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000112)}, 10, 0, 650, 500)
	c.dispatchActionResult(room, cdID, 10000112, 10, rCast)
	chRes := rCast.Delayed[0].RunEx(&game.DelayedContext{PosX: 500, PosY: 500})
	c.dispatchActionResult(room, cdID, 10000112, 10, chRes)
	if !bs.HasBuffFromCaster(cdID, 388402, cdID, time.Now().UnixMilli()) {
		t.Fatalf("expected 388402 during R channel")
	}
	// Self-lock 388406 must NOT make IsSilenced true or self-cancel R channel on OnTick
	if bs.IsSilenced(cdID, time.Now().UnixMilli()) {
		t.Fatalf("expected self-applied 388406 NOT to trigger IsSilenced")
	}
	tickKeep := cd.OnTick(&game.ActorContext{
		ActorID: cdID, TankID: 10000112, Camp: 1, PosX: 500, PosY: 500,
		Silenced: bs.IsSilenced(cdID, time.Now().UnixMilli()),
	}, time.Now().UnixMilli()+50)
	if len(tickKeep.SlotSwaps) != 0 {
		t.Fatalf("expected R channel to stay active on tick while only 388406 is active, got %+v", tickKeep)
	}
	// Live cancel via executeActorSkill after 388406 (1000ms) expires, within 6000ms CD, succeeds via BypassCooldown
	if !c.executeActorSkill(room, cdID, 10000112, 10, 0, 650, 500, time.Now().UnixMilli()+1100) {
		t.Fatalf("expected live R channel cancel (388431) to succeed via BypassCooldown")
	}
	// Re-enter channel, then verify external silence (383342 EffectType 66) bypasses 388402 unstoppable
	rCast2 := cd.OnUseSkill(&game.ActorContext{ActorID: cdID, TankID: 10000112, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000112)}, 10, 0, 650, 500)
	chRes2 := rCast2.Delayed[0].RunEx(&game.DelayedContext{PosX: 500, PosY: 500})
	c.dispatchActionResult(room, cdID, 10000112, 10, chRes2)
	if app, _, _ := bs.ApplyBuff(game.BuffEvent{TargetID: cdID, TemplateID: 383342, Stacks: 1, DurationMS: 300}, enemyID, time.Now().UnixMilli()); !app {
		t.Fatalf("expected external silence 383342 to bypass ChuDu 388402 unstoppable")
	}
}
