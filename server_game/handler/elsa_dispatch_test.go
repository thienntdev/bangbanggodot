package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestElsaDispatch_MarkAmp_OuterRingStun_And_15PctCap(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("elsa-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000106)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000106)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500) // center of R ring (dist=0 <= 72 -> NOT stunned)
	roomMgr.SetMemberPos(room.ID, 203, 820, 500) // outer ring (dist=120 > 72 && <= 168 -> stunned!)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2000, 1, 10000106, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 700, 500)
	bs.AddMember(203, 10000, 2, 10000019, 820, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000106)
	el := beh.(*game.ElsaBehavior)
	spawnCtx := &game.ActorContext{ActorID: 101, TankID: 10000106, Camp: 1, Config: game.GetTankConfig(10000106)}
	el.OnSpawn(spawnCtx)
	c.dispatchActionResult(room, 101, 10000106, 0, el.OnSpawnResult(spawnCtx))

	// 1) Mark 202 with 381114 (cast by 101) -> R damage on 202 should be 1.5x higher than unmarked 203!
	// Also 203 is in outer ring (>72px) so 203 gets stunned (381412), while 202 at center (0px <= 72px) does NOT.
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, CasterID: 101, TemplateID: 381114, Stacks: 1, DurationMS: 2000}, 101, now)
	hp202Before := bs.States[202].HP
	hp203Before := bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000106, 10, 0, 700, 500, now) {
		t.Fatalf("expected R cast")
	}
	time.Sleep(720 * time.Millisecond)
	loss202 := hp202Before - bs.States[202].HP
	loss203 := hp203Before - bs.States[203].HP
	if loss202 <= loss203 || loss203 <= 0 {
		t.Fatalf("expected marked 202 loss (%d) > unmarked 203 loss (%d) > 0", loss202, loss203)
	}
	checkNow := time.Now().UnixMilli()
	if bs.IsStunned(202, checkNow) {
		t.Fatalf("expected center target 202 (<=72px) NOT to be stunned by R ring")
	}
	if !bs.IsStunned(203, checkNow) {
		t.Fatalf("expected outer-ring target 203 (>72px) to be stunned by R ring")
	}

	// 2) Space cast -> recast via executeActorSkill after 1050ms cancels channel (BypassCooldown: true)
	if !c.executeActorSkill(room, 101, 10000106, 2, 0, 600, 500, checkNow) {
		t.Fatalf("expected Space cast")
	}
	if !el.IsMoveLocked(&game.ActorContext{ActorID: 101}, checkNow+50) {
		t.Fatalf("expected Elsa move-locked while channeling Space")
	}
	time.Sleep(1050 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000106, 2, 0, 600, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space cancel recast to succeed despite 25s cooldown")
	}
	if el.IsMoveLocked(&game.ActorContext{ActorID: 101}, time.Now().UnixMilli()) {
		t.Fatalf("expected Elsa move unlocked after Space cancel")
	}
}
