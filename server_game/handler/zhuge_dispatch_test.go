package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestZhugeDispatch_WindCleanse_ThunderStack_AndFogSpellShieldCounter(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("zhuge-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 202, nil, 2) // enemy
	roomMgr.SetMemberTank(room.ID, 101, 10000084)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000065)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000084)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000065)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 600, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3000, 1, 10000084, 500, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.AddMember(102, 3000, 1, 10000019, 600, 500)
	bs.AddMember(202, 5000, 2, 10000065, 700, 500)
	bs.SetMemberMP(202, 100, 100, 0, 0)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// SpawnResult applies Wind passive 358911 (+15% move speed)
	spawnBeh := roomMgr.GetMemberBehavior(room.ID, 101, 10000084).(game.SpawnResultBehavior)
	sRes := spawnBeh.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000084, Camp: 1})
	c.dispatchActionResult(room, 101, 10000084, 0, sRes)
	if !bs.HasBuffFromCaster(101, 358911, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Wind passive 358911 on spawn")
	}

	// 1) Wind E (358501): hits 202, lifts 1000ms; early cleanse triggers 1.73x landing immediately
	hpBeforeWindE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000084, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Wind E cast")
	}
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(202, 358501, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Wind E to apply 358501 airborne on hit")
	}
	// Cleanse 358501 early -> 20ms landing poller triggers 1.73x damage
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 202, TemplateID: 358501}, 202, time.Now().UnixMilli())
	time.Sleep(80 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeWindE {
		t.Fatalf("expected Wind E landing 1.73x after cleanse, hpBefore=%d hpAfter=%d", hpBeforeWindE, bs.States[202].HP)
	}

	// 2) R -> Thunder: Thunder E (358201) deals 1.81x after 300ms + stacks 358203 + slow cooldown 6s
	if !c.executeActorSkill(room, 101, 10000084, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R to Thunder")
	}
	hpBeforeThE := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000084, 1, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Thunder E cast")
	}
	if bs.States[202].HP != hpBeforeThE {
		t.Fatalf("expected Thunder E NOT to damage at t=0")
	}
	time.Sleep(360 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeThE {
		t.Fatalf("expected Thunder E 1.81x damage after 300ms")
	}
	if !bs.HasBuffFromCaster(101, 358203, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Thunder E to grant 358203 atk buff")
	}

	// 3) R -> Fog: Fog E (358801 -> 358921) blocks enemy skill damage completely, strips Unstoppable, counters 1.17x + 30% shield
	time.Sleep(700 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000084, 10, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R to Fog")
	}
	// Give 202 an Unstoppable buff (EffectType 54)
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, CasterID: 202, TemplateID: 352601, InstID: 352601, Stacks: 1, DurationMS: 3000}, 202, time.Now().UnixMilli())
	if !c.executeActorSkill(room, 101, 10000084, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fog E cast")
	}
	hpZhugeBefore := bs.States[101].HP
	hpEnemyBefore := bs.States[202].HP
	// Enemy 202 casts Mermaid E at (500, 500) -> after 800ms geyser hits Zhuge 101 -> blocked by 358921!
	if !c.executeActorSkill(room, 202, 10000065, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected enemy 202 Mermaid E cast")
	}
	time.Sleep(880 * time.Millisecond)
	c.processTick(room)
	if bs.States[101].HP != hpZhugeBefore {
		t.Fatalf("expected Fog E 358921 to block incoming skill damage, hpBefore=%d hpAfter=%d", hpZhugeBefore, bs.States[101].HP)
	}
	if bs.States[202].HP >= hpEnemyBefore {
		t.Fatalf("expected Fog E counter to damage 202, hpBefore=%d hpAfter=%d", hpEnemyBefore, bs.States[202].HP)
	}
	if bs.States[101].Shield <= 0 {
		t.Fatalf("expected Fog E counter to grant 30%% MaxHP shield")
	}

	// 4) Fog Space (358901): after 1000ms stealths & speeds up both self (101) and nearby ally (102) in 300px
	if !c.executeActorSkill(room, 101, 10000084, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Fog Space cast")
	}
	time.Sleep(1080 * time.Millisecond)
	c.processTick(room)
	if !bs.HasBuffFromCaster(101, 358902, 101, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(102, 358902, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Fog Space to stealth both Zhuge 101 and ally 102 within 300px")
	}
}
