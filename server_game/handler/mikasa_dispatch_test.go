package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestMikasaDispatch_UseInStunAndInverseArmor(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mikasa-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000078)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000078)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 860, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2850, 1, 10000078, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 860, 500)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Stun Mikasa (301411 = EffectType 30 stun) -> R (slot 10) must still cast and cleanse
	st1 := bs.States[101]
	if st1.ActiveBuffs == nil {
		st1.ActiveBuffs = make(map[uint32]game.ActiveBuff)
	}
	st1.ActiveBuffs[301411] = game.ActiveBuff{TemplateID: 301411, EffectType: 30, Aspect: -1}

	if !c.executeActorSkill(room, 101, 10000078, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa R (352401) to cast and cleanse while stunned")
	}
	if _, stillStunned := st1.ActiveBuffs[301411]; stillStunned {
		t.Fatalf("expected Mikasa R to cleanse stun buff 301411")
	}

	// Wait for R 150ms windup, then Space AOE hits Iron Man (camp 2 at 600,500) with InverseArmor (> base 186 dmg)
	time.Sleep(170 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000078, 2, 0, 500, 500, time.Now().UnixMilli()) {
		nowCheck := time.Now().UnixMilli()
		t.Fatalf("expected Mikasa Space (352301) to execute: canCast=%v onCD=%v alive=%v mp=%d buffs=%+v",
			bs.CanCastSlot(101, 2, nowCheck), bs.IsSlotOnCooldown(101, 2, nowCheck), bs.IsAlive(101), st1.MP, st1.ActiveBuffs)
	}
	if bs.States[201].HP >= 3000-186 {
		t.Fatalf("expected Mikasa InverseArmor physical Space hit to deal > 186 dmg, HP=%d", bs.States[201].HP)
	}
}
