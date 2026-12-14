package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func setupMedusaDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("medusa-test", 1, 1, 1, 0, 101, nil)
	roomMgr.SetMemberTank(room.ID, 101, 10000058)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000058)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 202, 10000058)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000058)
	roomMgr.AddMember(room.ID, 203, nil, 2)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)

	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	roomMgr.SetMemberPos(room.ID, 203, 850, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2475, 1, 10000058, 500, 500)
	bs.SetMemberMP(101, 150, 150, 5, 1000)
	bs.AddMember(202, 5000, 2, 10000058, 700, 500)
	bs.SetMemberMP(202, 3, 150, 0, 0) // Low MP (<5) tests AddMP clamp to 0
	bs.AddMember(203, 5000, 2, 10000019, 850, 500)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000058).(*game.MedusaBehavior)
	spawnRes := beh.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000058, Camp: 1, PosX: 500, PosY: 500})
	c.dispatchActionResult(room, 101, 10000058, 0, spawnRes)
	return c, room, bs
}

func TestMedusaDispatch_EChainThroughEnergyShieldAndMPClamp(t *testing.T) {
	c, room, bs := setupMedusaDispatchRoom(t)
	now := time.Now().UnixMilli()

	// Give enemy Medusa 202 Energy Immune shield 333301 (Energy dmg blocked -> bullet still triggers curse/MP/bounce)
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 333301, InstID: 333301, Stacks: 1, DurationMS: 2000}, 202, now)
	mp101Before := bs.States[101].MP
	bs.SetMemberMP(101, 100, 150, 0, 0)
	mp101Before = bs.States[101].MP

	if !c.executeActorSkill(room, 101, 10000058, 1, 202, 700, 500, now) {
		t.Fatal("expected E cast on 202")
	}

	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 700, Y: 500},
		203: {X: 850, Y: 500},
	}
	hp202Before := bs.States[202].HP
	hp203Before := bs.States[203].HP

	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000058)
	bounced := false
	hit203 := false
	for step := 1; step <= 40; step++ {
		tStep := now + int64(step*50)
		tickRes := bs.TickAt(tStep, positions)
		for _, bh := range tickRes.BulletHits {
			if bh.Template == 333201 && bh.TargetID == 202 {
				bounced = true
			}
			if bh.Template == 333211 && bh.TargetID == 203 {
				hit203 = true
			}
			hitCtx := &game.ActorContext{
				RoomID: room.ID, ActorID: bh.AttackerID, TankID: 10000058, Camp: 1,
				PosX: 500, PosY: 500, HitX: bh.HitX, HitY: bh.HitY,
				TargetX: bh.TargetX, TargetY: bh.TargetY,
				Actors: c.buildActorSnapshots(room, bs, positions),
				HasBuffFrom: func(tid, bid, cid uint32) bool {
					return bs.HasBuffFromCaster(tid, bid, cid, tStep)
				},
				ChainVisited: bh.ChainVisited,
				ChainHop:     bh.ChainHop,
			}
			res := beh.OnBulletHit(hitCtx, bh.Template, bh.TargetID)
			c.dispatchActionResult(room, 101, 10000058, dispatchNonSkillSlot, res)
		}
		if bounced && hit203 {
			break
		}
	}
	if !bounced || !hit203 {
		t.Fatalf("expected E to hit immune 202 and bounce 333211 onto 203 (bounced=%v hit203=%v)", bounced, hit203)
	}
	if bs.States[202].HP != hp202Before || bs.States[202].MP != 0 || !bs.HasBuffFromCaster(202, 333121, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected immune 202 to take 0 Energy HP loss, drain MP 3->0, and gain curse 333121 (hp=%d mp=%d)", bs.States[202].HP, bs.States[202].MP)
	}
	if bs.States[203].HP >= hp203Before || !bs.HasBuffFromCaster(203, 333121, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected bounced 333211 to damage 203 and apply curse (hp %d -> %d)", hp203Before, bs.States[203].HP)
	}
	if bs.States[101].MP != mp101Before+10 {
		t.Fatalf("expected Medusa 101 to steal +5 MP twice (+10), %d -> %d", mp101Before, bs.States[101].MP)
	}
}

func TestMedusaDispatch_SpaceSteerMoveAndCCInterrupt(t *testing.T) {
	c, room, bs := setupMedusaDispatchRoom(t)
	now := time.Now().UnixMilli()
	bs.SetMemberMP(101, 100, 150, 0, 0)

	if !c.executeActorSkill(room, 101, 10000058, 2, 0, 800, 500, now) {
		t.Fatal("expected Space cast")
	}
	if !bs.HasBuffFromCaster(101, 333301, 101, now+10) || !game.IsSchoolImmuneLocked(bs.States[101], "energy", now+10) {
		t.Fatal("expected active Space 333301 Energy Immune shield")
	}
	if cd2 := bs.GetActiveCooldowns(101, now)[2]; cd2 > now {
		t.Fatalf("expected Space cooldown NOT to start until channel ends, got %d", cd2-now)
	}

	// Simulate WASD move while Space is active (must NOT block or overwrite C514 aim)
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000058)
	if _, isOldAimer := beh.(game.AimUpdatable); isOldAimer {
		t.Fatal("expected Medusa NOT to implement blocking AimUpdatable (must use CursorAimUpdatable)")
	}
	if ca, ok := beh.(game.CursorAimUpdatable); !ok {
		t.Fatal("expected Medusa to implement CursorAimUpdatable")
	} else {
		ca.UpdateCursorAim(900, 200)
	}
	// Move Medusa while Space channels -> 500ms delayed wave must read live GetMemberPosAt (580, 520)
	c.roomMgr.SetMemberPos(room.ID, 101, 580, 520)

	// Wait for 500ms wave tick to deduct 25 MP, take a non-lethal physical skill hit (must NOT cancel Space!), then interrupt via Stun 30
	time.Sleep(600 * time.Millisecond)
	beh.(game.ActorBehavior).OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000058, Camp: 1}, 203, 150, true)
	if !bs.HasBuffFromCaster(101, 333301, 101, time.Now().UnixMilli()) {
		t.Fatal("expected non-lethal skill hit OnTakeDamage(..., isSkill=true) NOT to cancel Space channel")
	}
	if bs.States[101].MP > 80 {
		t.Fatalf("expected Space delayed loop to spend 25 MP on 500ms tick, got MP=%d", bs.States[101].MP)
	}
	var foundLiveWave bool
	for _, b := range bs.Bullets {
		if b.Template == 333311 && int16(b.StartX) == 580 && int16(b.StartY) == 520 {
			foundLiveWave = true
			break
		}
	}
	if !foundLiveWave {
		t.Fatal("expected Space 500ms wave to spawn from live GetMemberPosAt (580,520)")
	}

	c.dispatchActionResult(room, 203, 10000019, dispatchNonSkillSlot, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 400}},
	})
	afterCtrl := time.Now().UnixMilli()
	if bs.HasBuffFromCaster(101, 333301, 101, afterCtrl) || bs.HasBuffFromCaster(101, 333303, 101, afterCtrl) {
		t.Fatal("expected triggerControlBehavior CC to cancel Space buffs immediately")
	}
	if cd2 := bs.GetActiveCooldowns(101, afterCtrl)[2]; cd2 <= afterCtrl {
		t.Fatalf("expected Space 15s cooldown to start immediately upon CC interrupt, got %d", cd2)
	}
}

func TestMedusaDispatch_RConeLivePosAndCurseDamage(t *testing.T) {
	c, room, bs := setupMedusaDispatchRoom(t)
	now := time.Now().UnixMilli()

	// Move 101 to (500, 500) aiming toward +X (800, 500), 203 is at (850, 500) -> 350px within 480px cone
	hp203Before := bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000058, 10, 0, 800, 500, now) {
		t.Fatal("expected R cast")
	}
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000058).(game.MoveLockable)
	if !beh.IsMoveLocked(time.Now().UnixMilli() + 100) {
		t.Fatal("expected R 500ms windup to engage MoveLockable")
	}
	// Shift live position to (540, 500) so cone fires from live GetMemberPosAt (540,500) -> reaches 203 (850,500) cleanly
	c.roomMgr.SetMemberPos(room.ID, 101, 540, 500)

	time.Sleep(620 * time.Millisecond)
	after := time.Now().UnixMilli()
	if bs.States[203].HP >= hp203Before {
		t.Fatalf("expected R cone to deal real Energy HP loss to 203 (before=%d after=%d)", hp203Before, bs.States[203].HP)
	}
	if !bs.IsStunned(203, after) {
		t.Fatal("expected R cone to stun 203 with 333402")
	}
	if !bs.HasBuffFromCaster(203, 333121, 101, after) {
		t.Fatal("expected R cone to apply Medusa curse stack 333121 to 203")
	}
}

func TestMedusaDispatch_Slot0BasicAndSingleWaveHitOnEnergyShield(t *testing.T) {
	c, room, bs := setupMedusaDispatchRoom(t)
	now := time.Now().UnixMilli()

	// 1. Real slot 0 basic attack via executeActorSkill with short click (550,500) -> travels 480px to hit 203 at (850,500)
	hp203Before := bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000058, 0, 0, 550, 500, now) {
		t.Fatal("expected slot 0 basic attack cast")
	}
	if !bs.IsSlotOnCooldown(101, 0, now) {
		t.Fatal("expected slot 0 basic cooldown to be armed")
	}
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 700, Y: 700}, // move 202 off the line
		203: {X: 850, Y: 500},
	}
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000058)
	basicHit := false
	for step := 1; step <= 25; step++ {
		tStep := now + int64(step*50)
		tickRes := bs.TickAt(tStep, positions)
		for _, bh := range tickRes.BulletHits {
			if bh.Template == 333100 && bh.TargetID == 203 {
				basicHit = true
				hitCtx := &game.ActorContext{
					RoomID: room.ID, ActorID: bh.AttackerID, TankID: 10000058, Camp: 1,
					PosX: 500, PosY: 500, SourceGen: bh.OwnerGen,
					TargetGen:   func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
					HasBuffFrom: func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, tStep) },
				}
				c.dispatchActionResult(room, 101, 10000058, dispatchNonSkillSlot, beh.OnBulletHit(hitCtx, bh.Template, bh.TargetID))
			}
		}
		if basicHit {
			break
		}
	}
	if !basicHit || bs.States[203].HP >= hp203Before || !bs.HasBuffFromCaster(203, 333121, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected slot 0 basic to damage 203 and apply curse (hit=%v hp %d -> %d)", basicHit, hp203Before, bs.States[203].HP)
	}

	// 2. Piercing Space wave 333311 hitting an Energy Immune 333301 enemy across multiple ticks only emits BulletHitEvent ONCE per bullet
	tWave := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 333301, InstID: 333301, Stacks: 1, DurationMS: 3000}, 202, tWave)
	positions[202] = &game.MemberPos{X: 700, Y: 500}
	bs.AddBullet(&game.BulletFlight{
		ID: 9991, OwnerID: 101, Camp: 1, Template: 333311,
		StartX: 500, StartY: 500, DestX: 1100, DestY: 500,
		Speed: 857, StartTime: tWave, LifeMS: 700, Power: 268,
		School: "energy", DamageMult: 1.0, Piercing: true, ThroughWalls: true,
	})
	immuneHitCount := 0
	for step := 1; step <= 14; step++ {
		tr := bs.TickAt(tWave+int64(step*50), positions)
		for _, bh := range tr.BulletHits {
			if bh.Template == 333311 && bh.TargetID == 202 {
				immuneHitCount++
			}
		}
	}
	if immuneHitCount != 1 {
		t.Fatalf("expected piercing 333311 over immune 333301 to emit BulletHitEvent exactly once, got %d", immuneHitCount)
	}
}
