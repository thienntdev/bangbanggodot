package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestStoneGodDispatchRealDamageOuterStormAndPassiveReduction(t *testing.T) {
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
		sgID    uint32 = 1091
		enemyID uint32 = 1092
	)
	room := roomMgr.CreateRoom("stonegod-test", 1, 1, 1, 0, sgID, nil)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, sgID, 10000109)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, sgID, 10000109)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, sgID, 500, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 650, 500) // 150px -> in outer ring (120..192px)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(sgID, 6000, 1, 10000109, 500, 500)
	bs.AddMember(enemyID, 8000, 2, 10000019, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, sgID, 10000109)
	sg := beh.(*game.StoneGodBehavior)
	spawnCtx := &game.ActorContext{ActorID: sgID, TankID: 10000109, Camp: 1, PosX: 500, PosY: 500, MaxHP: 6000, Config: game.GetTankConfig(10000109)}
	c.dispatchActionResult(room, sgID, 10000109, 0, sg.OnSpawnResult(spawnCtx))

	// 1. Verify 384101 passive skill-damage reduction in real BattleState ApplyAreaHit (full HP vs 50% HP)
	positions := map[uint32]*game.MemberPos{
		sgID:    {X: 500, Y: 500},
		enemyID: {X: 650, Y: 500},
	}
	probeArea := game.AreaHitEvent{
		Shape: "circle", Template: 300301, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
		Radius: 100, School: "energy", DamageMult: 2.0,
	}
	bs.ApplyAreaHit(enemyID, 2, probeArea, positions, now)
	fullHPLoss := 6000 - bs.States[sgID].HP

	bs.States[sgID].HP = 3000
	bs.ApplyAreaHit(enemyID, 2, probeArea, positions, now+10)
	lowHPLoss := 3000 - bs.States[sgID].HP
	if lowHPLoss >= fullHPLoss {
		t.Fatalf("expected 384101 to reduce real skill damage at 50%% HP (<%d), got %d", fullHPLoss, lowHPLoss)
	}
	bs.States[sgID].HP = 6000

	// 2. Real E1 -> E2 via executeActorSkill (384210 expires at 1000ms, allowing E2 at +1200ms)
	if !c.executeActorSkill(room, sgID, 10000109, 1, 0, 500, 500, now) {
		t.Fatalf("expected StoneGod E1 cast")
	}
	if bs.CanCastSlot(sgID, 1, now+200) {
		t.Fatalf("expected E2 blocked by 384210 during first 1000ms")
	}
	if !bs.CanCastSlot(sgID, 1, now+1200) {
		t.Fatalf("expected E2 allowed after 1000ms when 384210 expires")
	}
	// Dispatch death cleanup so 384201..384209 are cleared cleanly before R1 test
	deathRes := sg.OnTakeDamage(&game.ActorContext{ActorID: sgID, TankID: 10000109, Camp: 1, PosX: 500, PosY: 500, Killed: true}, enemyID, 9999, false)
	c.dispatchActionResult(room, sgID, 10000109, 0, deathRes)
	c.dispatchActionResult(room, sgID, 10000109, 0, sg.OnSpawnResult(spawnCtx))

	// 3. Real R outer-ring damage through BattleState -> HP loss on enemy at 150px (ExactCenter, no inner double-hit)
	if !c.executeActorSkill(room, sgID, 10000109, 10, 0, 500, 500, now+2000) {
		t.Fatalf("expected StoneGod R1 cast")
	}
	enemyBefore := bs.States[enemyID].HP
	tRes := sg.OnTick(&game.ActorContext{ActorID: sgID, TankID: 10000109, Camp: 1, PosX: 500, PosY: 500}, now+2550)
	c.dispatchActionResult(room, sgID, 10000109, 10, tRes)
	enemyAfter := bs.States[enemyID].HP
	if enemyAfter >= enemyBefore {
		t.Fatalf("expected outer-ring storm HP loss on enemy at 150px, before=%d after=%d", enemyBefore, enemyAfter)
	}

	// 4. Space cancels active R1 Storm & windup CC interrupt stops Space
	if !c.executeActorSkill(room, sgID, 10000109, 2, 0, 900, 500, now+2600) {
		t.Fatalf("expected StoneGod Space cast")
	}
	if bs.HasBuffFromCaster(sgID, 384401, sgID, now+2610) {
		t.Fatalf("expected Space cast to cancel active R1 Storm (remove 384401)")
	}
	if !sg.IsMoveLocked(time.Now().UnixMilli() + 50) {
		t.Fatalf("expected StoneGod move-locked during Space windup")
	}
	ccRes := sg.OnTakeDamage(&game.ActorContext{ActorID: sgID, TankID: 10000109, Camp: 1, PosX: 500, PosY: 500, Controlled: true}, enemyID, 10, false)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != 384301 {
		t.Fatalf("expected SkillStop 384301 on Space windup CC, got %+v", ccRes)
	}
}
