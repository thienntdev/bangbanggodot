package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestSimayiDispatch_SpaceVolleyScaling_PreserveCD_AndRPushedOrb(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("simayi-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000098)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000098)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000098, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// Damage Simayi so Space heal is observable
	bs.States[101].HP = 1500
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000098)
	sm := beh.(*game.SimayiBehavior)
	spawnRes := sm.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000098, Camp: 1})
	c.dispatchActionResult(room, 101, 10000098, dispatchNonSkillSlot, spawnRes)

	// 1) Cast Space with 2 orbs -> puts Space on 20s CD, fires 2 orbs (1.0x then 1.5x) & heals
	beh.OnKill(&game.ActorContext{ActorID: 101, TankID: 10000098, Camp: 1}, 202)
	hp202Before := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000098, 2, 202, 700, 500, now) {
		t.Fatalf("expected Space cast to succeed")
	}
	// Verify Space CD is active and OnTick gaining an orb does NOT clear Space CD
	tickRes := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000098, Camp: 1}, time.Now().UnixMilli()+3500)
	if tickRes.HasEffects() {
		c.dispatchActionResult(room, 101, 10000098, dispatchNonSkillSlot, tickRes)
	}
	cds := bs.GetActiveCooldowns(101, time.Now().UnixMilli())
	if cds[2] <= time.Now().UnixMilli() {
		t.Fatalf("expected Space CD to be preserved across passive orb gain, got %v", cds)
	}

	// Simulate 1st Space SkipDirectDamage orb (373340) flying through REAL bs.TickAt -> BulletHitEvent -> OnBulletHit!
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 700, Y: 500},
	}
	hit1Count := 0
	for bTick := time.Now().UnixMilli() + 20; bTick <= time.Now().UnixMilli()+1000; bTick += 20 {
		tr := bs.TickAt(bTick, positions)
		for _, bh := range tr.BulletHits {
			if bh.ShieldBlocked || !bh.SkipDirectDamage {
				t.Fatalf("expected SkipDirectDamage Space orb NOT to carry ShieldBlocked=true, got %+v", bh)
			}
			hit1Count++
			h1 := beh.OnBulletHit(&game.ActorContext{
				ActorID: 101, TankID: 10000098, Camp: 1, TargetX: bh.TargetX, TargetY: bh.TargetY,
				ShieldBlocked: bh.ShieldBlocked, HPLoss: bh.HPLoss, TargetPreHP: bh.PreHP, HasHPLoss: !bh.SkipDirectDamage,
				EnergyAttack: 293, Config: game.GetTankConfig(10000098),
			}, bh.Template, bh.TargetID)
			c.dispatchActionResult(room, 101, 10000098, dispatchNonSkillSlot, h1)
		}
		if hit1Count > 0 {
			break
		}
	}
	hpAfter1 := bs.States[202].HP
	loss1 := hp202Before - hpAfter1
	if hit1Count == 0 || loss1 <= 0 {
		t.Fatalf("expected real TickAt 1st SkipDirectDamage Space orb hit + positive HP loss, hits=%d loss=%d", hit1Count, loss1)
	}

	h2 := beh.OnBulletHit(&game.ActorContext{
		ActorID: 101, TankID: 10000098, Camp: 1, TargetX: 700, TargetY: 500,
		EnergyAttack: 293, Config: game.GetTankConfig(10000098),
	}, 373340, 202)
	c.dispatchActionResult(room, 101, 10000098, dispatchNonSkillSlot, h2)
	hpAfter2 := bs.States[202].HP
	loss2 := hpAfter1 - hpAfter2
	if loss2 <= loss1 {
		t.Fatalf("expected 2nd Space orb (1.5x) to deal more HP loss than 1st (1.0x), got loss1=%d loss2=%d", loss1, loss2)
	}
	if bs.States[101].HP <= 1500 {
		t.Fatalf("expected Simayi to heal on Space orb hits, HP=%d", bs.States[101].HP)
	}

	// 2) Cast E at (650, 500) -> wait 350ms for orb spawn -> move 202 to (900, 500) -> cast R (373401)
	// Verify R pushed orb slides over 500ms (20ms ticks), hits 202 at (900, 500) with 2.04x + 373421 stun + 10% CDR!
	if !c.executeActorSkill(room, 101, 10000098, 1, 0, 650, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E cast to succeed")
	}
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)

	roomMgr.SetMemberPos(room.ID, 202, 900, 500)
	hpBeforeR := bs.States[202].HP
	cdSpaceBeforeR := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2]

	if !c.executeActorSkill(room, 101, 10000098, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R cast to succeed")
	}
	// At t=0, 202 at (900,500) is outside 384px cone -> should NOT have taken damage yet!
	if bs.States[202].HP != hpBeforeR {
		t.Fatalf("expected 202 at (900,500) NOT to take damage at t=0 before pushed orb arrives, lost %d", hpBeforeR-bs.States[202].HP)
	}

	// Wait 450ms for pushed orb (speed 960px/s -> 250px in ~260ms) to hit 202 at (900,500)
	time.Sleep(450 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeR {
		t.Fatalf("expected R pushed orb to hit 202 at (900,500) for 2.04x damage, HP=%d (before=%d)", bs.States[202].HP, hpBeforeR)
	}
	if !bs.HasBuffFromCaster(202, 373421, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R pushed orb to apply stun 373421 to 202")
	}
	cdSpaceAfterR := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2]
	if cdSpaceAfterR >= cdSpaceBeforeR-500 {
		t.Fatalf("expected Space remaining CD to be reduced by 10%% (~2000ms), before=%d after=%d", cdSpaceBeforeR, cdSpaceAfterR)
	}
	_ = sm
}
