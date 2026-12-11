package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestTeddyDispatch_UseInStunAndSpaceStrip(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("teddy-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000032)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000032)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 700, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3000, 1, 10000032, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 700, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Stun Teddy (301411 = EffectType 30 stun) & reduce HP
	st1 := bs.States[101]
	st1.HP = st1.MaxHP / 2
	if st1.ActiveBuffs == nil {
		st1.ActiveBuffs = make(map[uint32]game.ActiveBuff)
	}
	st1.ActiveBuffs[301411] = game.ActiveBuff{TemplateID: 301411, EffectType: 30}

	ok := c.executeActorSkill(room, 101, 10000032, 1, 0, 500, 500, time.Now().UnixMilli())
	if !ok || st1.HP <= st1.MaxHP/2 {
		t.Fatalf("expected Teddy E (306201) to heal even while stunned (iUseInStun=1), ok=%v HP=%d", ok, st1.HP)
	}
}
