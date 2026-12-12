package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestHikariDispatch_SpaceAllyCleanseHeal_Pull_And_Inspire382121(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("hikari-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 202, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000107)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000107)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 650, 500)
	roomMgr.SetMemberPos(room.ID, 202, 800, 500) // 300px from 101 -> within 432px

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000107, 500, 500)
	bs.AddMember(102, 5000, 1, 10000019, 650, 500)
	bs.AddMember(202, 10000, 2, 10000019, 800, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000107)
	hk := beh.(*game.HikariBehavior)
	spawnCtx := &game.ActorContext{ActorID: 101, TankID: 10000107, Camp: 1, Config: game.GetTankConfig(10000107)}
	hk.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, 101, 10000107, 0, hk.OnSpawnResult(spawnCtx))

	// Lower ally 102 HP and apply stun to 102; lower enemy 202 HP so 10% missing HP true dmg > 0
	bs.States[102].HP = 4000
	bs.ApplyBuff(game.BuffEvent{TargetID: 102, TemplateID: 373421, Stacks: 1, DurationMS: 3000}, 202, now)
	bs.States[202].HP = 6000

	// 1) Cast Space -> grants ally 102 projectile-block 382121 immediately via _inspire
	if !c.executeActorSkill(room, 101, 10000107, 2, 0, 500, 500, now) {
		t.Fatalf("expected Space cast")
	}
	if !bs.HasBuffFromCaster(102, 382121, 101, now) {
		t.Fatalf("expected Space _inspire to grant ally 102 projectile-block 382121")
	}

	// Wait for Pulse 1 at 1000ms: ally 102 cleansed + healed 10% of Hikari's 3000 MaxHP (+300), enemy 202 takes 10% missing HP (400) true dmg
	time.Sleep(1100 * time.Millisecond)
	checkNow := time.Now().UnixMilli()
	if bs.IsStunned(102, checkNow) {
		t.Fatalf("expected Space Pulse 1 to cleanse ally 102 stun")
	}
	if bs.States[102].HP != 4300 {
		t.Fatalf("expected ally 102 healed +300 (10%% of Hikari 3000 MaxHP) to 4300, got %d", bs.States[102].HP)
	}
	if bs.States[202].HP != 5600 {
		t.Fatalf("expected enemy 202 to take 400 true dmg (10%% of 4000 missing HP) to 5600, got %d", bs.States[202].HP)
	}
}
