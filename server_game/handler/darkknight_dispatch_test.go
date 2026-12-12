package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestDarkKnightDispatch_StealthPoisonDoTSpaceAndRChannel(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("dk-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000030)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000030)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 650, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2225, 1, 10000030, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 650, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// 1. E grants stealth 305202; basic attack breaks stealth & starts 8s CD
	if !c.executeActorSkill(room, 101, 10000030, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Dark Knight E stealth to execute")
	}
	if _, ok := bs.States[101].ActiveBuffs[305202]; !ok {
		t.Fatalf("expected stealth buff 305202")
	}
	if !c.executeActorSkill(room, 101, 10000030, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected basic attack to break stealth")
	}
	if _, stillStealthed := bs.States[101].ActiveBuffs[305202]; stillStealthed {
		t.Fatalf("expected stealth 305202 removed after basic attack")
	}
	if !bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatalf("expected E 8s cooldown after breaking stealth")
	}

	// 2. Space jumps backward 192px & applies 305301 + 305100 DoTs on enemy 201 -> verify real HP loss on Tick
	if !c.executeActorSkill(room, 101, 10000030, 2, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Dark Knight Space to execute")
	}
	px, _ := roomMgr.GetMemberPos(room.ID, 101)
	if px != 500-192 {
		t.Fatalf("expected backward jump to X=308, got %d", px)
	}
	if _, hasDoT := bs.States[201].ActiveBuffs[305301]; !hasDoT {
		t.Fatalf("expected Space DoT 305301 on enemy 201")
	}
	hpBeforeDoT := bs.States[201].HP
	time.Sleep(1050 * time.Millisecond)
	tickRes := bs.Tick(map[uint32]*game.MemberPos{
		101: {X: 308, Y: 500},
		201: {X: 650, Y: 500},
	})
	if bs.States[201].HP >= hpBeforeDoT || len(tickRes.HpChanges) == 0 {
		t.Fatalf("expected 305301/305100 DoT tick to reduce enemy 201 HP (%d -> %d)", hpBeforeDoT, bs.States[201].HP)
	}

	// 3. R channel -> after 250ms CC immunity, Controlled in OnTick interrupts R channel
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	if !c.executeActorSkill(room, 101, 10000030, 10, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Dark Knight R channel to start")
	}
	time.Sleep(270 * time.Millisecond)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, Stacks: 1, DurationMS: 1000}, 201, time.Now().UnixMilli())
	nowCheck := time.Now().UnixMilli()
	ccRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000030, Controlled: bs.HasHardControl(101, nowCheck)}, nowCheck)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != 305401 {
		t.Fatalf("expected CC after 250ms to interrupt R channel in OnTick with SkillStop 305401, got %+v", ccRes)
	}
}
