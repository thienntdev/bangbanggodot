package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestTimeGoddessDispatchRealDamageRewindAndGuardianHeal(t *testing.T) {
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
		tgID    uint32 = 1131
		allyID  uint32 = 1132
		enemyID uint32 = 1133
	)
	room := roomMgr.CreateRoom("tg-test", 1, 1, 1, 0, tgID, nil)
	roomMgr.AddMember(room.ID, allyID, nil, 1)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.SetMemberTank(room.ID, tgID, 10000113)
	roomMgr.SetMemberTank(room.ID, allyID, 10000001)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, tgID, 10000113)
	roomMgr.InitMemberBehavior(room.ID, allyID, 10000001)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.SetMemberPos(room.ID, tgID, 500, 500)
	roomMgr.SetMemberPos(room.ID, allyID, 600, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 620, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(tgID, 3000, 1, 10000113, 500, 500)
	bs.States[tgID].BonusEnergyATK = 400
	bs.SetMemberMP(tgID, 100, 100, 0, 0)
	bs.AddMember(allyID, 2000, 1, 10000001, 600, 500)
	bs.SetMemberMP(allyID, 20, 100, 0, 0)
	bs.AddMember(enemyID, 4000, 2, 10000019, 620, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, tgID, 10000113)
	tg := beh.(*game.TimeGoddessBehavior)
	baseCtx := &game.ActorContext{
		RoomID:  room.ID,
		ActorID: tgID,
		TankID:  10000113,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		HP:      3000,
		MaxHP:   3000,
		MP:      100,
		HasMP:   true,
		Config:  game.GetTankConfig(10000113),
		Actors: []game.ActorPosSnapshot{
			{ID: tgID, TankID: 10000113, Camp: 1, X: 500, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
			{ID: allyID, TankID: 10000001, Camp: 1, X: 600, Y: 500, HP: 1500, MaxHP: 2000, Alive: true},
		},
	}
	tg.OnSpawn(baseCtx)

	// 1. Real executeActorSkill slot 0 deducts 20 MP (100 -> 80) and fires SkipDirectDamage bullet;
	// bs.Tick collision triggers OnBulletHit AoE dealing real energy damage to enemy and healing ally
	bs.SetHP(allyID, 1200)
	if !c.executeActorSkill(room, tgID, 10000113, 0, 0, 620, 500, now) {
		t.Fatalf("expected Time Goddess slot 0 executeActorSkill to succeed")
	}
	if gotMP := bs.States[tgID].MP; gotMP != 80 {
		t.Fatalf("expected Time Goddess MP=80 after slot 0 cast, got %d", gotMP)
	}
	positions := map[uint32]*game.MemberPos{
		tgID:    {X: 500, Y: 500},
		allyID:  {X: 600, Y: 500},
		enemyID: {X: 620, Y: 500},
	}
	hitFired := false
	for step := 1; step <= 10; step++ {
		time.Sleep(20 * time.Millisecond)
		tr := bs.Tick(positions)
		for _, bh := range tr.BulletHits {
			if bh.Template == 389100 {
				hitCtx := *baseCtx
				hitCtx.HitX = bh.HitX
				hitCtx.HitY = bh.HitY
				c.dispatchActionResult(room, tgID, 10000113, 0, tg.OnBulletHit(&hitCtx, bh.Template, bh.TargetID))
				hitFired = true
			}
		}
		if hitFired {
			break
		}
	}
	if !hitFired {
		t.Fatalf("expected 389100 BulletHit from bs.Tick")
	}
	if bs.States[enemyID].HP >= 4000 {
		t.Fatalf("expected enemy HP < 4000 after basic AoE hit, got %d", bs.States[enemyID].HP)
	}
	if bs.States[allyID].HP <= 1200 {
		t.Fatalf("expected ally HP > 1200 after basic AoE ally heal, got %d", bs.States[allyID].HP)
	}

	// 2. Space marks ally, grants +100 MP, and rewinds ally HP at T0 + 2000ms
	bs.SetHP(allyID, 1500)
	spCastNow := time.Now().UnixMilli()
	spRes := tg.OnUseSkill(baseCtx, 2, 0, 550, 500)
	if len(spRes.Delayed) != 1 || spRes.Delayed[0].RunEx == nil {
		t.Fatalf("expected Space delayed action")
	}
	spNoDelay := spRes
	spNoDelay.Delayed = nil
	c.dispatchActionResult(room, tgID, 10000113, 2, spNoDelay)
	if allyMP := bs.States[allyID].MP; allyMP != 100 {
		t.Fatalf("expected ally MP=100 after Space, got %d", allyMP)
	}
	// Simulate ally taking damage during the 2s window, then evaluate at exact T0 + 2000ms
	bs.SetHP(allyID, 700)
	rewindRes := spRes.Delayed[0].RunEx(&game.DelayedContext{
		IsTargetAlive: func(id uint32) bool { return bs.IsAlive(id) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, spCastNow+2000) },
	})
	c.dispatchActionResult(room, tgID, 10000113, 2, rewindRes)
	if got := bs.States[allyID].HP; got != 1500 {
		t.Fatalf("expected ally HP rewound to 1500, got %d", got)
	}

	// 3. R spawns guardian NPC and OnTick heals ally within 300px
	bs.SetHP(allyID, 1000)
	rRes := tg.OnUseSkill(baseCtx, 10, 0, 580, 500)
	c.dispatchActionResult(room, tgID, 10000113, 10, rRes)
	if len(bs.NPCs) == 0 {
		t.Fatalf("expected guardian NPC registered in BattleState")
	}
	tickRes := tg.OnTick(baseCtx, time.Now().UnixMilli()+1500)
	c.dispatchActionResult(room, tgID, 10000113, 0, tickRes)
	if bs.States[allyID].HP <= 1000 {
		t.Fatalf("expected ally healed by Time Guardian tick, got %d", bs.States[allyID].HP)
	}
}
