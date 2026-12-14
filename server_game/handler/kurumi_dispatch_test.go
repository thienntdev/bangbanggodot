package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestKurumiDispatch_BeamDamage_SpaceNoDmgAndBulletSlow_AndRClone(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("kurumi-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000095)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000095)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 750, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 4000, 1, 10000095, 500, 500)
	bs.AddMember(202, 8000, 2, 10000019, 750, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	// 1) Normal Beam (370210) x2 builds 2 combo stacks -> 3rd E grants Enhanced Beam (370220) = 4.5x total (2x Normal Beam, NOT 4x!) + flat heal + -500ms E CD
	var dmgNormal int32
	for i := 0; i < 2; i++ {
		if !c.executeActorSkill(room, 101, 10000095, 1, 0, 520, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected Kurumi E #%d cast", i+1)
		}
		// Verify Slot 0 cooldown blocks zero-delay basic attack spam, then reset E+Basic CD so test can chain E casts
		roomMgr.SetMemberPos(room.ID, 101, 500, 500)
		bs.ClearSlotCooldown(101, 1)
		hpBefore := bs.States[202].HP
		if !c.executeActorSkill(room, 101, 10000095, 0, 0, 750, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected Kurumi beam #%d cast", i+1)
		}
		if c.executeActorSkill(room, 101, 10000095, 0, 0, 750, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected back-to-back zero-delay slot 0 cast after beam #%d to be blocked by cooldown", i+1)
		}
		bs.ClearSlotCooldown(101, 0)
		if i == 0 {
			dmgNormal = hpBefore - bs.States[202].HP
		}
	}
	bs.ClearSlotCooldown(101, 0)
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000095, 1, 0, 520, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kurumi E #3 cast")
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	bs.States[101].HP = 1000
	hpBeforeEnh := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000095, 0, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kurumi enhanced beam cast")
	}
	dmgEnh := hpBeforeEnh - bs.States[202].HP
	if dmgNormal <= 0 || float64(dmgEnh) < float64(dmgNormal)*1.8 || float64(dmgEnh) > float64(dmgNormal)*2.2 {
		t.Fatalf("expected enhanced beam (~4.5x = 2x normal beam %d), got dmgEnh=%d", dmgNormal, dmgEnh)
	}
	if bs.States[101].HP <= 1000 {
		t.Fatalf("expected enhanced beam to heal Kurumi")
	}

	// 2) Space (370301): deals 0 damage (NoDamage) and applies -90% bullet speed (GetBulletSpeedScale == 0.1)
	roomMgr.SetMemberPos(room.ID, 202, 750, 500)
	hpBeforeSpace := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000095, 2, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kurumi Space cast")
	}
	time.Sleep(420 * time.Millisecond)
	c.processTick(room)
	if bs.States[202].HP != hpBeforeSpace {
		t.Fatalf("expected Kurumi Space to deal 0 damage, lost %d HP", hpBeforeSpace-bs.States[202].HP)
	}
	if scale := bs.GetBulletSpeedScale(202, time.Now().UnixMilli()); scale > 0.2 {
		t.Fatalf("expected Space debuff to reduce enemy bullet speed to ~0.1, got %.2f", scale)
	}

	// 3) R (370401): spawns destructible NPC clone (370402) + early kill triggers 370411 (1.035x)
	if !c.executeActorSkill(room, 101, 10000095, 10, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Kurumi R cast")
	}
	time.Sleep(550 * time.Millisecond)
	c.processTick(room)
	var cloneID uint32
	for id, npc := range bs.NPCs {
		if npc.Template == 370402 && npc.Alive {
			cloneID = id
			break
		}
	}
	if cloneID == 0 {
		t.Fatalf("expected Kurumi R clone NPC (370402) to be registered in bs.NPCs")
	}
	if bs.NPCs[cloneID].IncomingDmgMult != 2.0 {
		t.Fatalf("expected clone IncomingDmgMult=2.0 (370404), got %.2f", bs.NPCs[cloneID].IncomingDmgMult)
	}
	// Verify clone takes 2x incoming damage through BattleState AOE hit
	cloneHPBefore := bs.NPCs[cloneID].HP
	bs.NPCs[cloneID].Armor = 0
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 700, StartY: 500, DestX: 700, DestY: 500, Radius: 100, School: "true", RawOverride: 100,
	}, nil, time.Now().UnixMilli())
	if lost := cloneHPBefore - bs.NPCs[cloneID].HP; lost != 200 {
		t.Fatalf("expected clone to take 2x damage (200) from 100 true hit, got %d", lost)
	}
	// Kill clone early -> next tick detects dead clone and triggers 370411 144px explosion hitting 202 at (750,500)
	bs.NPCs[cloneID].HP = 0
	bs.NPCs[cloneID].Alive = false
	hpBeforeExpl := bs.States[202].HP
	c.processTick(room)
	if bs.States[202].HP >= hpBeforeExpl {
		t.Fatalf("expected early clone death to trigger 370411 explosion on 202")
	}
}
