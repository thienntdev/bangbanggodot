package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func setupMinionDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState, *captureSender) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(101, cap)
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("minion-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000060)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 201, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000060)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 400, 500)
	roomMgr.SetMemberPos(room.ID, 201, 800, 500)
	roomMgr.SetMemberPos(room.ID, 202, 950, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.NPCs = make(map[uint32]*game.MapNPC)
	bs.AddMember(101, 2250, 1, 10000060, 500, 500)
	bs.SetMemberMP(101, 100, 100, 5, 1000)
	bs.AddMember(102, 5000, 1, 10000019, 400, 500)
	bs.AddMember(201, 10000, 2, 10000019, 800, 500)
	bs.AddMember(202, 10000, 2, 10000019, 950, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000060, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000060, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000060),
	}))
	return c, room, bs, cap
}

func stepMinionTick(c *WSConn, room *game.Room, bs *game.BattleState, nowMS int64) {
	members := c.roomMgr.GetMembers(room.ID)
	pos := make(map[uint32]*game.MemberPos, len(members))
	for _, mid := range members {
		x, y := c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
		pos[mid] = &game.MemberPos{X: x, Y: y}
	}
	tr := bs.TickAt(nowMS, pos)
	c.broadcastTickResult(room, bs, members, tr)

	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000060)
	st := bs.GetMemberState(101)
	tCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000060, Camp: 1,
		PosX: pos[101].X, PosY: pos[101].Y, HP: st.HP, MaxHP: st.MaxHP,
		MP: st.MP, HasMP: true, AttackerDead: !st.Alive,
		CDRPct:        bs.GetEffectiveCDRPct(101),
		PhysAttack:    bs.GetEffectivePhysAttack(101, nowMS),
		Walls:         bs.MoveWalls,
		DynamicWater:  bs.DynamicWaterWallsSnapshot(nowMS),
		Bounds:        bs.MapBounds,
		Config:        game.GetTankConfig(10000060),
		Actors:        c.buildActorSnapshots(room, bs, pos),
		NPCs:          bs.GetNPCSnapshots(),
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, nowMS) },
		BuffVersion:   func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) },
		CanCastSlot:   func(slot uint8) bool { return bs.CanCastSlot(101, slot, nowMS) },
		SelfExiled:    bs.HasActiveEffect(101, 56, nowMS),
	}
	if tRes := beh.OnTick(tCtx, nowMS); tRes.HasEffects() {
		c.dispatchActionResult(room, 101, 10000060, dispatchNonSkillSlot, tRes)
	}
}

func TestMinionDispatch_ETurretStackingSpaceZoneAndPartDecay(t *testing.T) {
	c, room, bs, cap := setupMinionDispatchRoom(t)

	// 1. E (335201): 3 charges (MP 100 -> 70), spawns real AINpc 20006 with 100% MaxHP (2250), decays 5%/s (-113 HP)
	baseNow := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000060, 1, 0, 700, 500, baseNow) {
		t.Fatalf("expected Minion E #1 cast to succeed")
	}
	if mp := bs.GetMemberState(101).MP; mp != 70 {
		t.Fatalf("expected E #1 to consume 30 MP -> 70, got %d", mp)
	}
	var turretID uint32
	for id, npc := range bs.NPCs {
		if npc != nil && npc.Template == 20006 {
			turretID = id
			if npc.MaxHP != 2250 || npc.HP != 2250 || npc.Armor != 180 || npc.EnergyArmor != 153 {
				t.Fatalf("expected turret 20006 HP=2250 Armor=180/153, got %d/%d armor=%d/%d", npc.HP, npc.MaxHP, npc.Armor, npc.EnergyArmor)
			}
		}
	}
	if turretID == 0 {
		t.Fatalf("expected E #1 to register real AINpc 20006 in BattleState")
	}
	cap.drain()

	// Wait real 1020ms so wall-clock buff/bullet timestamps stay aligned with 1500ms 335212 window
	time.Sleep(1020 * time.Millisecond)
	t1 := time.Now().UnixMilli()
	stepMinionTick(c, room, bs, t1)
	if bs.NPCs[turretID].HP != 2137 {
		t.Fatalf("expected turret 20006 5%%/s decay to 2137 HP, got %d", bs.NPCs[turretID].HP)
	}
	// Fly shot 1 to impact (+250ms, 100px at 600*0.80=480px/s takes ~209ms)
	hpBeforeShot1 := bs.GetMemberState(201).HP
	for dt := 50; dt <= 300; dt += 50 {
		stepMinionTick(c, room, bs, t1+int64(dt))
	}
	shot1Loss := hpBeforeShot1 - bs.GetMemberState(201).HP
	if shot1Loss <= 0 || !bs.HasBuffFromCaster(201, 335212, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected turret shot 1 to damage 201 and apply 335212 stack, loss=%d", shot1Loss)
	}

	// Wait real 750ms more (nextFireMS was baseNow+2000; we already waited ~1020ms, so 1020+1000=2020ms, <1500ms since shot 1!)
	time.Sleep(1000 * time.Millisecond)
	t2 := time.Now().UnixMilli()
	stepMinionTick(c, room, bs, t2)
	hpBeforeShot2 := bs.GetMemberState(201).HP
	for dt := 50; dt <= 300; dt += 50 {
		stepMinionTick(c, room, bs, t2+int64(dt))
	}
	shot2Loss := hpBeforeShot2 - bs.GetMemberState(201).HP
	if shot2Loss <= shot1Loss {
		t.Fatalf("expected 335212 stack (+2.5%%) to increase shot 2 damage vs shot 1: shot1=%d shot2=%d", shot1Loss, shot2Loss)
	}

	// 2. Space (335301) at (700, 500) + enemy turret Type 4 (9001) + skinned turret 20008 (9002) at (820, 500) to verify -50% structure damage
	bs.NPCs[9001] = &game.MapNPC{ID: 9001, Camp: 2, Type: 4, Template: 9001, X: 820, Y: 500, HP: 5000, MaxHP: 5000, Alive: true}
	bs.NPCs[9002] = &game.MapNPC{ID: 9002, Camp: 2, Type: 5, Template: 20008, OwnerID: 201, PvpKind: "shadow", X: 820, Y: 500, HP: 5000, MaxHP: 5000, Alive: true}
	spaceNow := time.Now().UnixMilli()
	// Baseline 335100 basic banana hit BEFORE Space 335311 buff (150px flight < 500ms)
	c.roomMgr.SetMemberPos(room.ID, 101, 650, 500)
	tFly := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000060, 0, 0, 800, 500, tFly) {
		t.Fatalf("expected baseline basic banana shot to succeed")
	}
	hpPreBaseBasic := bs.GetMemberState(201).HP
	for dt := 50; dt <= 400; dt += 50 {
		stepMinionTick(c, room, bs, tFly+int64(dt))
	}
	baseBasicLoss := hpPreBaseBasic - bs.GetMemberState(201).HP
	if baseBasicLoss <= 0 {
		t.Fatalf("expected baseline basic banana hit > 0, got %d", baseBasicLoss)
	}
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	// Wait past slot 0 basic cooldown (~1250ms) and place Space
	time.Sleep(1300 * time.Millisecond)
	spaceNow = time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000060, 2, 0, 700, 500, spaceNow) {
		t.Fatalf("expected Space cast to succeed")
	}
	hpEnemyPreSpace := bs.GetMemberState(201).HP
	stepMinionTick(c, room, bs, spaceNow+1000)
	spaceLossTank := hpEnemyPreSpace - bs.GetMemberState(201).HP
	spaceLossTurret := 5000 - bs.NPCs[9001].HP
	spaceLossSkinTurret := 5000 - bs.NPCs[9002].HP
	if spaceLossTank <= 0 || spaceLossTurret <= 0 || spaceLossTurret >= spaceLossTank || spaceLossSkinTurret != spaceLossTurret {
		t.Fatalf("expected Space 3.98x blast on 201 and -50%% on structures 9001 & skinned 20008: tankLoss=%d turretLoss=%d skinTurretLoss=%d", spaceLossTank, spaceLossTurret, spaceLossSkinTurret)
	}
	// Verify 335311/312 on inner 201 (d=100), 335313/314 ONLY on ring 202 (d=250), and 335315 on Minion (d=200<=264)
	tZone := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(201, 335311, 101, tZone) || !bs.HasBuffFromCaster(201, 335312, 101, tZone) || bs.HasBuffFromCaster(201, 335313, 101, tZone) {
		t.Fatalf("unexpected Space buff distribution on inner enemy 201")
	}
	if !bs.HasBuffFromCaster(202, 335313, 101, tZone) || !bs.HasBuffFromCaster(202, 335314, 101, tZone) || bs.HasBuffFromCaster(202, 335311, 101, tZone) {
		t.Fatalf("unexpected Space buff distribution on ring enemy 202")
	}
	if !bs.HasBuffFromCaster(101, 335315, 101, tZone) {
		t.Fatalf("expected Minion within 264px to receive 33515 DR buff")
	}
	// Enhanced 335100 basic banana hit while 335311 (+25%) is active on enemy 201 deals ~25% more HP loss
	c.roomMgr.SetMemberPos(room.ID, 101, 650, 500)
	if !c.executeActorSkill(room, 101, 10000060, 0, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 335311-boosted basic banana shot to succeed")
	}
	hpPreMarkBasic := bs.GetMemberState(201).HP
	tFly2 := time.Now().UnixMilli()
	for dt := 50; dt <= 400; dt += 50 {
		stepMinionTick(c, room, bs, tFly2+int64(dt))
	}
	markBasicLoss := hpPreMarkBasic - bs.GetMemberState(201).HP
	if markBasicLoss <= baseBasicLoss+20 {
		t.Fatalf("expected 335311 (+25%%) basic banana to exceed baseline: base=%d marked=%d", baseBasicLoss, markBasicLoss)
	}
	// Move Minion outside 264px -> wait >500ms so 335315 expires cleanly on wall clock
	c.roomMgr.SetMemberPos(room.ID, 101, 100, 500)
	time.Sleep(550 * time.Millisecond)
	stepMinionTick(c, room, bs, spaceNow+1650)
	if bs.HasBuffFromCaster(101, 335315, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 335315 to expire once Minion stays outside 264px for >500ms")
	}

	// Cast E #2 on the spot so eNextChargeMS is actively counting down, then kill turret #1 -> pickup reduces E & Space CDs by 4s
	_ = c.executeActorSkill(room, 101, 10000060, 1, 0, 680, 500, time.Now().UnixMilli())
	bs.RemoveNPC(turretID)
	stepMinionTick(c, room, bs, spaceNow+1700) // drops 335101 at (700, 500)
	// Ally 102 walks onto (700, 500)
	c.roomMgr.SetMemberPos(room.ID, 102, 700, 500)
	stepMinionTick(c, room, bs, spaceNow+1750)
	if sh := bs.GetMemberState(102).Shield; sh != 0 {
		t.Fatalf("expected ally 102 NOT to pick up Minion-only 335101 component, shield=%d", sh)
	}
	// Minion walks to (680, 500) within 72px -> picks up 335101
	c.roomMgr.SetMemberPos(room.ID, 101, 680, 500)
	prePickCDs := bs.GetActiveCooldowns(101, time.Now().UnixMilli())
	prePickMP := bs.GetMemberState(101).MP
	stepMinionTick(c, room, bs, spaceNow+1800)
	postPickCDs := bs.GetActiveCooldowns(101, time.Now().UnixMilli())
	if prePickCDs[2]-postPickCDs[2] < 3900 {
		t.Fatalf("expected 335101 pickup to reduce Space CD by 4000ms: pre=%d post=%d", prePickCDs[2], postPickCDs[2])
	}
	beh101 := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000060)
	if restored := beh101.(game.CooldownFreezeBehavior).RestoreCooldowns(beh101.(game.CooldownFreezeBehavior).SnapshotCooldowns(time.Now().UnixMilli()), time.Now().UnixMilli()); len(restored) != 1 || restored[0].NextChargeMS > uint64(time.Now().UnixMilli()+2500) {
		t.Fatalf("expected 335101 pickup to shorten E eNextChargeMS by 4000ms, got %+v", restored)
	}
	if gotMP := bs.GetMemberState(101).MP; gotMP != prePickMP+10 && gotMP != 100 {
		t.Fatalf("expected 335101 pickup to restore +10 MP (or cap 100), pre=%d got=%d", prePickMP, gotMP)
	}
	if sh := bs.GetMemberState(101).Shield; sh != 234 {
		t.Fatalf("expected 335101 pickup to grant 100%% ATK (234) shield 335103, got %d", sh)
	}

	// Wait +1150ms for first 10% (-23) DelayedAction decay without healing HP
	hpPreDecay := bs.GetMemberState(101).HP
	time.Sleep(1150 * time.Millisecond)
	shAfter1s := bs.GetMemberState(101).Shield
	if shAfter1s != 211 || bs.GetMemberState(101).HP != hpPreDecay {
		t.Fatalf("expected 335103 shield to decay by 10%% (234->211) without altering HP: shield=%d hp=%d", shAfter1s, bs.GetMemberState(101).HP)
	}
}

func TestMinionDispatch_RWindupInterruptDeadDeviceAndNoelStasis(t *testing.T) {
	c, room, bs, cap := setupMinionDispatchRoom(t)
	bs.ApplyBuildBonus(101, game.BattleBuildBonus{PctCDR: 0.50})

	// 1. Cast R at (900, 500), move Minion during 600ms windup -> stun interrupts with SkillStop + single-scaled 1500ms break CD (0.5 CDR)
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000060, 10, 0, 900, 500, now) {
		t.Fatalf("expected R cast to succeed")
	}
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000060)
	if !beh.(game.MoveLockable).IsMoveLocked(now) {
		t.Fatalf("expected R windup to lock Minion movement")
	}
	cap.drain()
	c.roomMgr.SetMemberPos(room.ID, 101, 600, 500)
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 335402, Stacks: 1, DurationMS: 1250}, 201, now+100)
	ctrl := beh.(game.ControlBehavior).OnControl(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000060, Camp: 1, CDRPct: bs.GetEffectiveCDRPct(101), Config: game.GetTankConfig(10000060),
	}, 201, 335402)
	c.dispatchActionResult(room, 101, 10000060, dispatchNonSkillSlot, ctrl)
	if beh.(game.MoveLockable).IsMoveLocked(now + 100) {
		t.Fatalf("expected OnControl stun to unlock R movement")
	}
	cdMap := bs.GetActiveCooldowns(101, now+100)
	if rem := cdMap[10] - (now + 100); rem < 1100 || rem > 1700 {
		t.Fatalf("expected single-scaled R stun interrupt 1500ms slot 10 break CD (NOT double-scaled 750ms), got %dms", rem)
	}

	// Wait past both 600ms cancelled windup AND (100 + 1250 = 1350ms) freeze (335402)
	time.Sleep(1450 * time.Millisecond)
	if bs.GetMemberState(201).HP != 10000 {
		t.Fatalf("expected interrupted R NOT to hit enemy 201, got HP=%d", bs.GetMemberState(201).HP)
	}

	// 2. Successful R after freeze & break CD expires: unblock slot 10 cleanly and test live RunEx release
	bs.ReduceSlotCooldown(101, 10, 335401, 3500, time.Now().UnixMilli())
	now2 := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000060, 10, 0, 900, 500, now2) {
		t.Fatalf("expected 2nd R cast to succeed after break CD")
	}
	// Move Minion closer so enemy 201 at (800, 500) stays inside live 600x96 rect
	c.roomMgr.SetMemberPos(room.ID, 101, 550, 500)
	time.Sleep(660 * time.Millisecond)
	if bs.GetMemberState(201).HP >= 10000 || !bs.HasBuffFromCaster(201, 335402, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R release from live pos (550,500) to hit & freeze enemy 201, HP=%d", bs.GetMemberState(201).HP)
	}

	// 3. NoelBox 329304 stasis blocks passive MP regen & freezes E charge timer cleanly
	bs.ConsumeMP(101, 40) // 100 -> 60 MP (passive regen +5/1000ms)
	stasisNow := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 329304, Stacks: 1, DurationMS: 3000}, 201, stasisNow)
	stepMinionTick(c, room, bs, stasisNow+1100)
	stepMinionTick(c, room, bs, stasisNow+2200)
	if gotMP := bs.GetMemberState(101).MP; gotMP != 60 {
		t.Fatalf("expected NoelBox 329304 stasis to pause Minion passive MP regen at 60, got %d", gotMP)
	}
	snap := beh.(game.CooldownFreezeBehavior).SnapshotCooldowns(stasisNow)
	if restored := beh.(game.CooldownFreezeBehavior).RestoreCooldowns(snap, stasisNow+2500); len(restored) != 1 || restored[0].Count != 3 {
		t.Fatalf("unexpected CooldownFreezeBehavior restore: %+v", restored)
	}
	// Verify unused Wire check helper reference doesn't fail compile
	_ = protocol.MsgSyncSceneData
}

func TestMinionDispatch_NPCTurretStackingBasicShieldAndEZeroChargeUnlock(t *testing.T) {
	c, room, bs, cap := setupMinionDispatchRoom(t)

	// Move enemy tanks away so turrets lock onto Monster NPC 9010 first, then test 30101 on 201
	c.roomMgr.SetMemberPos(room.ID, 201, 1800, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 1850, 500)
	bs.NPCs[9010] = &game.MapNPC{ID: 9010, Camp: 2, Type: 6, PvpKind: "lane_creep", X: 820, Y: 500, HP: 5000, MaxHP: 5000, Alive: true}

	// Exhaust all 3 E charges (6000ms charge CD, 90 MP spent -> 10 MP left) while clearing 1s gap CD between casts
	for i := 0; i < 3; i++ {
		if !c.executeActorSkill(room, 101, 10000060, 1, 0, 700, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected E #%d cast to succeed", i+1)
		}
		if i < 2 {
			bs.ReduceSlotCooldown(101, 1, 335201, 1500, time.Now().UnixMilli())
		}
	}
	if !bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatalf("expected slot 1 to be on server cooldown at 0 charges")
	}

	// +1020ms: 3 turrets fire volley 1 at NPC 9010 -> damages NPC and adds 3 stacks of 335212
	time.Sleep(1020 * time.Millisecond)
	t1 := time.Now().UnixMilli()
	stepMinionTick(c, room, bs, t1)
	hpNPCPre1 := bs.NPCs[9010].HP
	for dt := 50; dt <= 300; dt += 50 {
		stepMinionTick(c, room, bs, t1+int64(dt))
	}
	npcLoss1 := hpNPCPre1 - bs.NPCs[9010].HP
	if npcLoss1 <= 0 || bs.NPCs[9010].ActiveBuffs == nil || bs.NPCs[9010].ActiveBuffs[335212].Stacks != 3 {
		t.Fatalf("expected 3 turret rockets hitting NPC 9010 -> 3 stacks of 335212, loss=%d buffs=%+v", npcLoss1, bs.NPCs[9010].ActiveBuffs)
	}

	// +1000ms (~2020ms elapsed, <4s remaining on 6s charge): volley 2 benefits from 3 stacks (+7.5%) on NPC 9010
	time.Sleep(1000 * time.Millisecond)
	t2 := time.Now().UnixMilli()
	stepMinionTick(c, room, bs, t2)
	hpNPCPre2 := bs.NPCs[9010].HP
	for dt := 50; dt <= 300; dt += 50 {
		stepMinionTick(c, room, bs, t2+int64(dt))
	}
	npcLoss2 := hpNPCPre2 - bs.NPCs[9010].HP
	if npcLoss2 <= npcLoss1 {
		t.Fatalf("expected 335212 NPC stacks to increase volley 2 damage vs volley 1: loss1=%d loss2=%d", npcLoss1, npcLoss2)
	}

	// Kill one 20006 turret while eCount==0 (~3.7s left < 4s), walk onto 335101:
	// server ClearSlotCooldown + wire 1572 EndTimeMS==0, Count==1 must unlock E immediately!
	var oneTurret uint32
	for id, npc := range bs.NPCs {
		if npc != nil && npc.Template == 20006 && npc.Alive {
			oneTurret = id
			break
		}
	}
	if oneTurret == 0 {
		t.Fatalf("expected at least 1 living turret")
	}
	bs.RemoveNPC(oneTurret)
	stepMinionTick(c, room, bs, time.Now().UnixMilli())
	c.roomMgr.SetMemberPos(room.ID, 101, 700, 500)
	cap.drain()
	pickNow := time.Now().UnixMilli()
	stepMinionTick(c, room, bs, pickNow)

	if bs.IsSlotOnCooldown(101, 1, time.Now().UnixMilli()) {
		t.Fatalf("expected 335101 pickup recovering 0->1 E charge to clear server slot 1 cooldown")
	}
	_, cds := collectWireSwapAndCD(t, cap.drain())
	var slot1CD *decodedWireCD
	for i := range cds {
		if cds[i].OwnerID == 101 && cds[i].SlotNo == 1 {
			slot1CD = &cds[i]
		}
	}
	if slot1CD == nil || slot1CD.Count != 1 || slot1CD.EndTimeMS != 0 {
		t.Fatalf("expected wire 1572 for slot 1 to report Count=1 and EndTimeMS=0, got %+v", slot1CD)
	}
	// +10 MP (10 + 10) + seed +20 MP to prove ExecuteActorSkill slot 1 immediately casts without cooldown block
	bs.AddMP(101, 20)
	if !c.executeActorSkill(room, 101, 10000060, 1, 0, 740, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected recovered E charge 1 to be immediately castable on server")
	}

	// Verify 335211 has Basic=true -> absorbed by 30101 3-hit map shield on enemy 201
	bs.NPCs[9010].Alive = false
	delete(bs.NPCs, 9010)
	c.roomMgr.SetMemberPos(room.ID, 201, 820, 500)
	shieldNow := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 30101, Stacks: 1}, 201, shieldNow)
	bs.States[201].MapShieldHits = 3
	time.Sleep(1000 * time.Millisecond)
	t3 := time.Now().UnixMilli()
	hp201Pre := bs.GetMemberState(201).HP
	stepMinionTick(c, room, bs, t3)
	for dt := 50; dt <= 300; dt += 50 {
		stepMinionTick(c, room, bs, t3+int64(dt))
	}
	if bs.GetMemberState(201).HP != hp201Pre || bs.States[201].MapShieldHits != 0 {
		t.Fatalf("expected Basic=true turret shots 335211 to be absorbed by 30101 3-hit basic shield, hp=%d->%d hitsLeft=%d", hp201Pre, bs.GetMemberState(201).HP, bs.States[201].MapShieldHits)
	}
}
