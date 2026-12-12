package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestMermaidDispatch_MarkTrueProc_RMaxRangeExplode_AndSpaceCCInterrupt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mermaid-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000065)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000065)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2350, 1, 10000065, 500, 500)
	bs.AddMember(202, 3000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) Cast E (340201) at (700, 500): t=0 does NOT deal damage yet
	if !c.executeActorSkill(room, 101, 10000065, 1, 0, 700, 500, now) {
		t.Fatalf("expected Mermaid E cast to succeed")
	}
	if bs.States[202].HP != 3000 {
		t.Fatalf("expected E NOT to damage at t=0, got hp=%d", bs.States[202].HP)
	}
	time.Sleep(880 * time.Millisecond)
	hpAfterE := bs.States[202].HP
	if hpAfterE >= 3000 {
		t.Fatalf("expected E geyser to damage 202 after 800ms, got hp=%d", hpAfterE)
	}
	if !bs.HasBuffFromCaster(202, 340103, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E geyser to apply Ocean Mark 340103")
	}

	// 2) Cast R (340401) aimed past 202 to max range? Place 202 at (1200, 500) (700px away, within 720+120 burst)
	// so bullet expires at 1220 without direct collision, yet ExplodeOnExpire triggers 120px AoE + 10% MaxHP true mark proc + 3s CD refund!
	roomMgr.SetMemberPos(room.ID, 202, 1200, 500)
	if !c.executeActorSkill(room, 101, 10000065, 10, 0, 1220, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Mermaid R cast to succeed")
	}
	// Tick bullet to expiry (~1000ms at pace-scaled 720px/s for 720px)
	time.Sleep(1050 * time.Millisecond)
	c.processTick(room)
	hpAfterR := bs.States[202].HP
	// 10% of 3000 = 300 true dmg + 2.05x energy dmg => loss must be well over 300
	if hpAfterE-hpAfterR <= 300 {
		t.Fatalf("expected R max-range ExplodeOnExpire + 10%% MaxHP true mark proc (>300 loss), got before=%d after=%d", hpAfterE, hpAfterR)
	}
	if bs.States[101].Shield <= 0 {
		t.Fatalf("expected Mermaid to gain 340403 water shield on R hit, got shield=%d", bs.States[101].Shield)
	}
	cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli())
	if rEnd, ok := cds[10]; ok && rEnd-time.Now().UnixMilli() > 2600 {
		t.Fatalf("expected R 3000ms ReduceMS refund on hit, got remaining=%dms", rEnd-time.Now().UnixMilli())
	}

	// 3) Space (340301) CC interrupt during 500ms windup prevents wave from firing
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	hpBeforeSp := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000065, 2, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Mermaid Space cast to succeed")
	}
	// Apply stun (331211 = airborne/stun) to 101 mid-windup
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 331211, InstID: 331211, Stacks: 1, DurationMS: 1000}, 202, time.Now().UnixMilli())
	time.Sleep(600 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeSp {
		t.Fatalf("expected CC during Space windup to cancel wave without damaging 202, got hp=%d want=%d", bs.States[202].HP, hpBeforeSp)
	}
}
