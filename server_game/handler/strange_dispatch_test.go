package handler

import (
	"encoding/binary"
	"sync"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type strangeSyncRecorder struct {
	mu     sync.Mutex
	frames [][]byte
}

func (r *strangeSyncRecorder) Send(frame []byte) error {
	cp := make([]byte, len(frame))
	copy(cp, frame)
	r.mu.Lock()
	r.frames = append(r.frames, cp)
	r.mu.Unlock()
	return nil
}

func (r *strangeSyncRecorder) Close() {}

func (r *strangeSyncRecorder) findShadow1556(tpl uint32) (hp, maxHP int32, ownerID uint32, found bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, f := range r.frames {
		if len(f) < 37 || int16(binary.LittleEndian.Uint16(f[2:4])) != protocol.MsgNotifyAddObject {
			continue
		}
		if binary.LittleEndian.Uint32(f[16:20]) != tpl {
			continue
		}
		hp = int32(binary.LittleEndian.Uint32(f[24:28]))
		maxHP = int32(binary.LittleEndian.Uint32(f[29:33]))
		ownerID = binary.LittleEndian.Uint32(f[33:37])
		return hp, maxHP, ownerID, true
	}
	return 0, 0, 0, false
}

func setupStrangeDispatchHarness(t *testing.T) (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *game.StrangeBehavior) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test-strange",
	}

	r := roomMgr.CreateRoom("Strange Dispatch", 1, 1, 1, 0, 101, nil)
	r.MapID = 12
	roomMgr.AddMember(r.ID, 201, nil, 2)
	roomMgr.SetMemberTank(r.ID, 101, 10000083)
	roomMgr.SetMemberTank(r.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(r.ID, 101, 10000083)
	roomMgr.InitMemberBehavior(r.ID, 201, 10000019)
	roomMgr.SetMemberPos(r.ID, 101, 500, 500)
	roomMgr.SetMemberPos(r.ID, 201, 760, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2950, 1, 10000083, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 760, 500)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500}
	bs.Walls = []game.WallRect{{Left: 620, Top: 450, Right: 660, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	r.Battle = bs

	beh := roomMgr.GetMemberBehavior(r.ID, 101, 10000083).(*game.StrangeBehavior)
	spCtx := &game.ActorContext{
		RoomID:  r.ID,
		ActorID: 101,
		TankID:  10000083,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000083),
		Bounds:  bs.MapBounds,
	}
	beh.OnSpawn(spCtx)
	spRes := beh.OnSpawnResult(spCtx)
	c.dispatchActionResult(r, 101, 10000083, 0, spRes)
	return c, roomMgr, r, bs, beh
}

func TestStrangeDispatchRToEmpoweredBasicExileAndShieldBreak(t *testing.T) {
	c, rm, r, bs, _ := setupStrangeDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Reduce Strange HP so 1.5x EnergyAtk heal from empowered basic is measurable
	bs.States[101].HP = 1500

	// 1. Fire R (357401) across wall [620..660] -> hits 201 at 760,500
	hp201Pre := bs.States[201].HP
	if !c.executeActorSkill(r, 101, 10000083, 10, 0, 760, 500, now) {
		t.Fatal("expected R cast to succeed")
	}
	for _, b := range bs.Bullets {
		b.StartTime -= 450
	}
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 760, Y: 500},
	}
	tick1 := bs.Tick(positions)
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tick1)

	if bs.States[201].HP >= hp201Pre {
		t.Fatalf("expected ThroughWalls R bullet to damage 201 behind wall, HP stayed %d", bs.States[201].HP)
	}
	tNow := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(201, 357402, 101, tNow) {
		t.Fatal("expected 357402 Exile active on 201 after R hit")
	}
	if !bs.HasBuffFromCaster(101, 357406, 101, tNow) || bs.States[101].Shield != 295 {
		t.Fatalf("expected 357406 empower & 295 (10%% MaxHP) shield on Strange, got shield=%d", bs.States[101].Shield)
	}

	// 2. While 201 has 357402 Exile, Space bomb / normal bullets skip 201
	bs.Walls = nil
	hpExiled := bs.States[201].HP
	bs.ApplyAreaHit(101, 1, game.AreaHitEvent{
		Shape: "circle", StartX: 760, StartY: 500, DestX: 760, DestY: 500, Radius: 144, School: "energy", DamageMult: 2.03,
	}, positions, tNow)
	if bs.States[201].HP != hpExiled {
		t.Fatalf("expected 357402 Exile to skip 2.03x Space AOE, got HP %d -> %d", hpExiled, bs.States[201].HP)
	}

	// 3. Remove Exile & wait/apply 357404 mark (exile end) -> fire empowered basic 357411 -> 2.0x hit + consumes 357404 + heals 1.5x EnergyAtk
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: 201, InstID: 357402}, 101, time.Now().UnixMilli())
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 357404, InstID: 357404, DurationMS: 2000}, 101, time.Now().UnixMilli())
	rm.SetMemberPos(r.ID, 101, 600, 500)
	if !c.executeActorSkill(r, 101, 10000083, 0, 0, 760, 500, time.Now().UnixMilli()) {
		t.Fatal("expected empowered basic 357411 to fire")
	}
	for _, b := range bs.Bullets {
		b.StartTime -= 300
	}
	hp201PreEmp := bs.States[201].HP
	hp101PreEmp := bs.States[101].HP
	positions[101] = &game.MemberPos{X: 600, Y: 500}
	tick2 := bs.Tick(positions)
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tick2)
	if hp201PreEmp-bs.States[201].HP <= 250 {
		t.Fatalf("expected single 2.0x empowered hit to deal heavy damage, lost %d", hp201PreEmp-bs.States[201].HP)
	}
	if bs.HasBuffFromCaster(201, 357404, 101, time.Now().UnixMilli()) {
		t.Fatal("expected 357404 mark consumed on empowered basic hit")
	}
	if bs.States[101].HP <= hp101PreEmp {
		t.Fatalf("expected 1.5x EnergyAtk heal on Strange, HP=%d -> %d", hp101PreEmp, bs.States[101].HP)
	}

	// 4. Break Strange's 357111 shield early via damage -> triggers 357131 true burst on 201 within 144px!
	rm.SetMemberPos(r.ID, 201, 680, 500)
	positions[201] = &game.MemberPos{X: 680, Y: 500}
	hp201PreBurst := bs.States[201].HP
	tkShieldBreak, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 600, StartY: 500, DestX: 600, DestY: 500, Radius: 100, School: "true", DamageMult: 3.0,
	}, positions, time.Now().UnixMilli())
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tkShieldBreak)
	if bs.States[201].HP >= hp201PreBurst {
		t.Fatalf("expected breaking 357111 shield to burst 357131 (0.25x true) onto 201, HP stayed %d", bs.States[201].HP)
	}
}

func TestStrangeDispatchEShadowDestroyPulsesAndCD(t *testing.T) {
	c, rm, r, bs, beh := setupStrangeDispatchHarness(t)
	bs.Walls = nil
	bs.MoveWalls = nil

	// Move enemy 201 within 144px of E1 blink dest (1000, 500)
	rm.SetMemberPos(r.ID, 201, 1050, 500)
	hp201Pre := bs.States[201].HP
	now := time.Now().UnixMilli()

	// 1. Cast E1 -> 50ms windup -> blink to (1000,500), spawn destructible Shadow NPC in bs.NPCs at (500,500)
	if !c.executeActorSkill(r, 101, 10000083, 1, 0, 1000, 500, now) {
		t.Fatal("expected E1 cast to succeed")
	}
	if !beh.IsMoveLocked(now) {
		t.Fatal("expected IsMoveLocked=true during 50ms E1 windup")
	}
	// Wait ~120ms for 50ms Delayed E1 execution to fire inside Room
	deadline := time.Now().Add(400 * time.Millisecond)
	var shadowID uint32
	for time.Now().Before(deadline) {
		for id, npc := range bs.NPCs {
			if npc.PvpKind == "shadow" && npc.Alive {
				shadowID = id
				break
			}
		}
		if shadowID != 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if shadowID == 0 {
		t.Fatal("expected Shadow NPC (PvpKind=shadow) to register in bs.NPCs after 50ms E1 windup")
	}
	if bs.States[201].HP >= hp201Pre {
		t.Fatal("expected E1 1.63x blast at (1000,500) to damage enemy 201")
	}
	// Server Slot 1 CD must remain ~8000ms (NOT overwritten to 1000ms by SlotSwap 357211!)
	cdEnd := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[1]
	if cdEnd-time.Now().UnixMilli() < 4000 {
		t.Fatalf("expected Slot 1 server E1 cooldown preserved (~8000ms), got rem=%dms", cdEnd-time.Now().UnixMilli())
	}

	// 2. Kill Shadow NPC via real enemy ApplyAreaHit damage -> OnTick removes 357205 and restores Slot 1 E1 while keeping remaining E1 CD!
	positions := map[uint32]*game.MemberPos{
		101: {X: 1000, Y: 500},
		201: {X: 520, Y: 500},
	}
	tkKillShadow, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 120, School: "true", DamageMult: 30.0,
	}, positions, time.Now().UnixMilli())
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tkKillShadow)
	if npc := bs.NPCs[shadowID]; npc != nil && npc.Alive {
		t.Fatalf("expected real enemy AOE hit to kill Shadow NPC, got HP=%d Alive=%v", npc.HP, npc.Alive)
	}
	tickDead := beh.OnTick(&game.ActorContext{
		ActorID: 101, PosX: 1000, PosY: 500, NPCs: bs.GetNPCSnapshots(),
	}, time.Now().UnixMilli())
	c.dispatchActionResult(r, 101, 10000083, 0, tickDead)
	if bs.HasBuffFromCaster(101, 357205, 101, time.Now().UnixMilli()) {
		t.Fatal("expected killing Shadow NPC to remove 357205 E2 ready")
	}
	if !bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatal("expected Slot 1 to retain remaining E1 server cooldown after Shadow death")
	}
}

func TestStrangeDispatchE2RecastPreserveReducedCDAndDeadNoOrphan(t *testing.T) {
	c, rm, r, bs, _ := setupStrangeDispatchHarness(t)
	bs.Walls = nil
	bs.MoveWalls = nil
	rec := &strangeSyncRecorder{}
	c.broadcast.Register(101, rec)
	defer c.broadcast.Unregister(101, rec)
	now := time.Now().UnixMilli()

	// 1. Cast E1 -> wait 50ms windup -> blink to (1000,500) & spawn Shadow NPC at (500,500) with REAL HP/MaxHP/OwnerID on wire 1556!
	if !c.executeActorSkill(r, 101, 10000083, 1, 0, 1000, 500, now) {
		t.Fatal("expected E1 cast to succeed")
	}
	deadline := time.Now().Add(400 * time.Millisecond)
	var shadowID uint32
	for time.Now().Before(deadline) {
		for id, npc := range bs.NPCs {
			if npc.PvpKind == "shadow" && npc.Alive {
				shadowID = id
				break
			}
		}
		if shadowID != 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if shadowID == 0 {
		t.Fatal("expected Shadow NPC to spawn after E1 windup")
	}
	wireHP, wireMaxHP, wireOwner, foundWire := rec.findShadow1556(357201)
	if !foundWire || wireHP != 2950 || wireMaxHP != 2950 || wireOwner != 101 {
		t.Fatalf("expected wire 1556 Shadow to carry hp=2950 maxHP=2950 ownerID=101, got found=%v hp=%d max=%d owner=%d",
			foundWire, wireHP, wireMaxHP, wireOwner)
	}

	// Test Shadow real Armor/EnergyArmor mitigation + rejoin 1556 packet via DynamicMapSpawnNPCs!
	preShadowHP := bs.NPCs[shadowID].HP
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 120, School: "energy", RawOverride: 300,
	}, map[uint32]*game.MemberPos{201: {X: 500, Y: 500}}, time.Now().UnixMilli())
	shadowDmg := preShadowHP - bs.NPCs[shadowID].HP
	// With Strange Lv1 EnergyDef=179 (300 * 600 / (600+179) ~= 231), Shadow MUST mitigate significantly below 300!
	if shadowDmg <= 0 || shadowDmg >= 280 {
		t.Fatalf("expected Shadow NPC EnergyArmor mitigation on 300 energy hit (around ~231), got dmg=%d", shadowDmg)
	}
	dynNPCs := bs.DynamicMapSpawnNPCs()
	if len(dynNPCs) != 1 || dynNPCs[0].OwnerID != 101 || dynNPCs[0].HP != bs.NPCs[shadowID].HP {
		t.Fatalf("expected DynamicMapSpawnNPCs to carry OwnerID=101 & live HP for rejoin, got %+v", dynNPCs)
	}
	rejoinFrame := protocol.EncodeAddOwnedNpc(r.ID, dynNPCs[0].ID, dynNPCs[0].Template, dynNPCs[0].X, dynNPCs[0].Y, dynNPCs[0].HP, dynNPCs[0].Camp, dynNPCs[0].MaxHP, dynNPCs[0].OwnerID)
	if int32(binary.LittleEndian.Uint32(rejoinFrame[24:28])) != dynNPCs[0].HP || binary.LittleEndian.Uint32(rejoinFrame[33:37]) != 101 {
		t.Fatalf("expected rejoin 1556 Shadow packet to preserve HP=%d & OwnerID=101", dynNPCs[0].HP)
	}

	// Simulate Guild Skill 5113 reducing E1 remaining CD dynamically by 3000ms while Shadow is active
	bs.ReduceSlotCooldown(101, 1, 357201, 3000, time.Now().UnixMilli())
	reducedEnd := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[1]
	if rem := reducedEnd - time.Now().UnixMilli(); rem > 5200 || rem < 3500 {
		t.Fatalf("expected Guild-reduced slot 1 CD ~4900ms, got rem=%dms", rem)
	}

	// Wait until 1s E2 lock expires, then recast E2 via real executeActorSkill(slot=1)
	time.Sleep(1050 * time.Millisecond)
	if !c.executeActorSkill(r, 101, 10000083, 1, shadowID, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected E2 recast via executeActorSkill(slot=1) to succeed while E1 on cooldown")
	}
	e2Deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(e2Deadline) {
		if _, exists := bs.NPCs[shadowID]; !exists {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, exists := bs.NPCs[shadowID]; exists {
		t.Fatal("expected E2 recast to remove Shadow NPC")
	}
	rx, ry := rm.GetMemberPos(r.ID, 101)
	if rx != 500 || ry != 500 {
		t.Fatalf("expected Strange to blink back to Shadow (500,500) on E2, got (%d,%d)", rx, ry)
	}
	// Preserve reduced server cooldown (must NOT be overwritten by cached 8000ms)
	afterE2End := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[1]
	if remAfter := afterE2End - time.Now().UnixMilli(); remAfter > 4200 || remAfter <= 0 {
		t.Fatalf("expected server slot 1 CD to keep Guild reduction (<=4200ms left), got rem=%dms", remAfter)
	}

	// 2. Bug 5: If Strange dies BEFORE dispatchActionResult runs ObjectEvent spawn, Shadow MUST NOT spawn as an orphan NPC
	bs.ClearSlotCooldown(101, 1)
	bs.States[101].HP = 0
	bs.States[101].Alive = false
	for id := range bs.NPCs {
		delete(bs.NPCs, id)
	}
	c.dispatchActionResult(r, 101, 10000083, 1, game.ActionResult{
		Objects: []game.ObjectEvent{{
			ObjectKind:  5,
			Template:    357201,
			PosX:        500,
			PosY:        500,
			Camp:        1,
			OwnerID:     101,
			LifeMS:      5000,
			RegisterNPC: true,
			SpawnHP:     2950,
			SpawnMaxHP:  2950,
			ShouldSpawn: func() bool { return false },
		}},
	})
	if len(bs.NPCs) != 0 {
		t.Fatalf("expected dead caster ObjectEvent NOT to spawn orphan Shadow NPC, got %+v", bs.NPCs)
	}
}
