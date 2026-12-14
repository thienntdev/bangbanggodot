package handler

import (
	"math"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func setupNoelDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState, *captureSender) {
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

	room := roomMgr.CreateRoom("noel-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000054)
	roomMgr.SetMemberTank(room.ID, 102, 10000019)
	roomMgr.SetMemberTank(room.ID, 202, 10000054)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000054)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000054)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 600, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.NPCs = make(map[uint32]*game.MapNPC)
	bs.AddMember(101, 2575, 1, 10000054, 500, 500)
	bs.AddMember(102, 5000, 1, 10000019, 600, 500)
	bs.AddMember(202, 5000, 2, 10000054, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000054, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000054, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000054),
	}))
	if beh202, ok := roomMgr.GetMemberBehavior(room.ID, 202, 10000054).(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 202, 10000054, dispatchNonSkillSlot, beh202.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 202, TankID: 10000054, Camp: 2, PosX: 700, PosY: 500, Config: game.GetTankConfig(10000054),
		}))
	}
	return c, room, bs, cap
}

func stepNoelTick(c *WSConn, room *game.Room, bs *game.BattleState, charID uint32, tankID uint32, nowMS int64) {
	members := c.roomMgr.GetMembers(room.ID)
	pos := make(map[uint32]*game.MemberPos, len(members))
	for _, mid := range members {
		x, y := c.roomMgr.GetMemberPosAt(room.ID, mid, nowMS)
		pos[mid] = &game.MemberPos{X: x, Y: y}
	}
	tr := bs.TickAt(nowMS, pos)
	c.broadcastTickResult(room, bs, members, tr)

	beh := c.roomMgr.GetMemberBehavior(room.ID, charID, tankID)
	st := bs.GetMemberState(charID)
	tCtx := &game.ActorContext{
		RoomID: room.ID, ActorID: charID, TankID: tankID, Camp: c.roomMgr.GetMemberCamp(room.ID, charID),
		PosX: pos[charID].X, PosY: pos[charID].Y, HP: st.HP, MaxHP: st.MaxHP, AttackerDead: !st.Alive,
		CDRPct:       bs.GetEffectiveCDRPct(charID),
		EnergyAttack: bs.GetEffectiveEnergyAttack(charID, nowMS),
		Config:       game.GetTankConfig(tankID),
		Actors:        c.buildActorSnapshots(room, bs, pos),
		NPCs:          bs.GetNPCSnapshots(),
		IsTargetAlive: func(tid uint32) bool { return bs.IsAlive(tid) },
		TargetGen:     func(tid uint32) uint32 { return bs.GetMemberGen(tid) },
		HasBuffFrom:   func(tid, bid, cid uint32) bool { return bs.HasBuffFromCaster(tid, bid, cid, nowMS) },
		BuffVersion:   func(tid, bid uint32) uint64 { return bs.BuffVersion(tid, bid) },
		CanCastSlot:   func(slot uint8) bool { return bs.CanCastSlot(charID, slot, nowMS) },
		SelfExiled:    bs.HasActiveEffect(charID, 56, nowMS),
	}
	if tRes := beh.OnTick(tCtx, nowMS); tRes.HasEffects() {
		c.dispatchActionResult(room, charID, tankID, dispatchNonSkillSlot, tRes)
	}
}

func hasSyncSceneDelOrOver(frames [][]byte, msgCheck func(delLen, overLen int) bool) bool {
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData {
			continue
		}
		r := protocol.NewReader(body)
		if mc, err := r.GetU16(); err != nil || mc > 0 {
			// skip generic complex moves if non-empty
			for i := uint16(0); i < mc; i++ {
				_, _ = r.GetU32()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetI16()
				_, _ = r.GetU8()
				_, _ = r.GetU8()
			}
		}
		fc, _ := r.GetU16()
		for i := uint16(0); i < fc; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetU32()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetU32()
		}
		sc, _ := r.GetU16()
		for i := uint16(0); i < sc; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetU32()
			_, _ = r.GetU32()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetU8()
		}
		hc, _ := r.GetU16()
		for i := uint16(0); i < hc; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetI32()
		}
		dc, _ := r.GetU16()
		for i := uint16(0); i < dc; i++ {
			_, _ = r.GetU32()
		}
		mpc, _ := r.GetU16()
		for i := uint16(0); i < mpc; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetI32()
		}
		bc, _ := r.GetU16()
		for i := uint16(0); i < bc; i++ {
			_, _ = r.GetU32()
		}
		delc, _ := r.GetU16()
		for i := uint16(0); i < delc; i++ {
			_, _ = r.GetU32()
		}
		overc, eOver := r.GetU16()
		if eOver == nil && msgCheck(int(delc), int(overc)) {
			return true
		}
	}
	return false
}

func TestNoelDispatch_Slot0CD_EAndR3ChargesWireAndGapCD(t *testing.T) {
	c, room, bs, cap := setupNoelDispatchRoom(t)
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000054)

	_, spawnCDsAll := collectWireSwapAndCD(t, cap.drain())
	var spawnCDs []decodedWireCD
	for _, cd := range spawnCDsAll {
		if cd.OwnerID == 101 {
			spawnCDs = append(spawnCDs, cd)
		}
	}
	now := time.Now().UnixMilli()
	if len(spawnCDs) != 2 || !bs.HasBuffFromCaster(101, 329101, 101, now) || spawnCDs[0].Count != 3 || spawnCDs[1].Count != 3 {
		t.Fatalf("expected OnSpawnResult E/R 3 charges in wire 1572, got %+v", spawnCDs)
	}

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam
	if !c.executeActorSkill(room, 101, 10000054, 0, 0, 700, 500, now) {
		t.Fatalf("expected Noel basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) || c.executeActorSkill(room, 101, 10000054, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 CD to block immediate spam")
	}
	cap.drain()

	// 2. E (slot 1): 3 charges + 1500ms gap CD -> exhaust -> 50ms DelayedAction executes live self-heal & piercing beam
	for shot := 1; shot <= 3; shot++ {
		if !c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected Noel E shot #%d to succeed", shot)
		}
		_, eCDs := collectWireSwapAndCD(t, cap.drain())
		if len(eCDs) != 1 || eCDs[0].SlotNo != 1 || eCDs[0].Count != int8(3-shot) || eCDs[0].NextChargeMS == 0 {
			t.Fatalf("expected wire 1572 Count=%d on E shot #%d, got %+v", 3-shot, shot, eCDs)
		}
		if c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, time.Now().UnixMilli()) {
			t.Fatalf("expected immediate E recast before 1500ms gap CD to be rejected")
		}
		time.Sleep(65 * time.Millisecond) // allow 50ms windup DelayedAction to fire cleanly
		bs.ClearSlotCooldown(101, 1)
	}
	if c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 4th E cast at 0 charges to fail")
	}
	cap.drain()
	c.dispatchActionResult(room, 101, 10000054, dispatchNonSkillSlot, beh.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000054, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000054),
	}, time.Now().UnixMilli()+6200))
	_, rechCDs := collectWireSwapAndCD(t, cap.drain())
	if len(rechCDs) != 1 || rechCDs[0].SlotNo != 1 || rechCDs[0].Count != 1 {
		t.Fatalf("expected E recharge wire 1572 Count=1, got %+v", rechCDs)
	}

	// 3. R normalized to SlotNo=10 & sets 1500ms gap CD
	if !c.executeActorSkill(room, 101, 10000054, 3, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Noel R cast via slot 3 to succeed")
	}
	_, rCDs := collectWireSwapAndCD(t, cap.drain())
	if len(rCDs) != 1 || rCDs[0].SlotNo != 10 || rCDs[0].SkillID != 329401 || rCDs[0].Count != 2 || !bs.IsSlotOnCooldown(101, 10, time.Now().UnixMilli()) {
		t.Fatalf("expected R wire 1572 normalized SlotNo=10 Count=2, got %+v", rCDs)
	}
	time.Sleep(65 * time.Millisecond)

	// Drain projectiles fired in Steps 1-3 cleanly before setting up Step 4 beam + tower test
	drainT := time.Now().UnixMilli() + 14000
	stepNoelTick(c, room, bs, 101, 10000054, drainT)
	stepNoelTick(c, room, bs, 101, 10000054, drainT+100)
	cap.drain()

	// 4. E BonusEnergyATK self+ally heal & BasicOnly bypass + BlockEndsBullet stop + SkipStructures=true (tower unharmed!)
	bs.ClearSlotCooldown(101, 1)
	bs.States[101].BonusEnergyATK = 200
	bs.States[101].HP = 1000
	bs.States[102].HP = 2000
	bs.NPCs[9001] = &game.MapNPC{ID: 9001, Template: 1001, Camp: 2, Type: 4, X: 640, Y: 500, Width: 72, Height: 72, HP: 3000, MaxHP: 3000, Alive: true}
	c.roomMgr.SetMemberPos(room.ID, 102, 580, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	bs.ApplyBuff(game.BuffEvent{TargetID: 202, TemplateID: 332206, Stacks: 1, DurationMS: 2000}, 202, time.Now().UnixMilli())
	castEAt := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, castEAt) {
		t.Fatalf("expected Noel E #4 to succeed")
	}
	if !beh.(game.MoveLockable).IsMoveLocked(castEAt + 10) {
		t.Fatalf("expected Noel IsMoveLocked=true during 50ms E windup")
	}
	selfHPBeforeE := bs.States[101].HP
	time.Sleep(70 * time.Millisecond)
	if selfGain := bs.States[101].HP - selfHPBeforeE; selfGain < 800 {
		t.Fatalf("expected E live BonusEnergyATK self-heal (~986), got +%d", selfGain)
	}
	stepBase := time.Now().UnixMilli()
	for i := int64(20); i <= 800; i += 20 {
		stepNoelTick(c, room, bs, 101, 10000054, stepBase+i)
	}
	if bs.States[102].HP < 2900 || bs.States[202].HP >= 5000 || bs.NPCs[9001].HP != 3000 {
		t.Fatalf("expected E piercing beam to heal 102 (%d), hit 202 past BasicOnly (%d), and skip tower 9001 (%d)", bs.States[102].HP, bs.States[202].HP, bs.NPCs[9001].HP)
	}
}

func TestNoelDispatch_PassiveGiftDropPickupFXShieldAndCooldowns(t *testing.T) {
	c, room, bs, cap := setupNoelDispatchRoom(t)
	cap.drain()
	c.roomMgr.SetMemberPos(room.ID, 102, 1200, 500)
	bs.SetSlotCooldown(101, 2, 10000, time.Now().UnixMilli())
	cdSpaceBefore := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2]

	// Cast E -> spawns lobbed gift FireEvent (around radius 72..168) -> expires ~1250ms (pace 0.80) -> Object spawned on ground
	if !c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatal("expected E cast")
	}
	_, eWireBefore := collectWireSwapAndCD(t, cap.drain())
	var eNextBefore uint64
	for _, cd := range eWireBefore {
		if cd.OwnerID == 101 && cd.SlotNo == 1 {
			eNextBefore = cd.NextChargeMS
		}
	}
	time.Sleep(65 * time.Millisecond)
	spawnAt := time.Now().UnixMilli() + 1300
	stepNoelTick(c, room, bs, 101, 10000054, spawnAt)

	// Sweep ally 102 along candidate ring radii 72/120/168 around (500,500) -> pickup triggers 1564 m_delVec + rewards
	cap.drain()
	stepT := spawnAt + 20
	var frames [][]byte
	picked := false
	for angle := 0; angle < 16 && !picked; angle++ {
		for _, r := range []float64{72, 120, 168} {
			rad := float64(angle) * 2.0 * math.Pi / 16.0
			ax := int16(math.Round(500 + r*math.Cos(rad)))
			ay := int16(math.Round(500 + r*math.Sin(rad)))
			c.roomMgr.SetMemberPos(room.ID, 102, ax, ay)
			stepNoelTick(c, room, bs, 101, 10000054, stepT)
			stepT += 1
			cur := cap.drain()
			frames = append(frames, cur...)
			if hasSyncSceneDelOrOver(cur, func(delLen, overLen int) bool { return delLen > 0 }) {
				picked = true
				break
			}
		}
	}
	if !picked {
		t.Fatal("expected allied gift pickup to emit 1564 m_delVec (remove/sceneItem_si_shengdanb)")
	}
	checkAt := time.Now().UnixMilli()
	cdSpaceAfter := bs.GetActiveCooldowns(101, checkAt)[2]
	if cdSpaceAfter > cdSpaceBefore-1000 {
		t.Fatalf("expected picked gift to reduce Space slot 2 cooldown by >=1000ms (%d vs before %d)", cdSpaceAfter, cdSpaceBefore)
	}
	_, pickupWires := collectWireSwapAndCD(t, frames)
	var eNextAfter uint64
	for _, cd := range pickupWires {
		if cd.OwnerID == 101 && cd.SlotNo == 1 {
			eNextAfter = cd.NextChargeMS
		}
	}
	redExtraCDR := eNextBefore > 0 && eNextAfter > 0 && eNextBefore-eNextAfter >= 1700
	hasReward := bs.HasBuffFromCaster(102, 329113, 101, checkAt) ||
		bs.States[102].Shield > 0 ||
		redExtraCDR
	if !hasReward {
		t.Fatalf("expected picked gift to reward ally 102 (speed 329113 / shield %d) or Red -20%% non-Space CDR (eNext %d->%d)",
			bs.States[102].Shield, eNextBefore, eNextAfter)
	}

	// Second E cast without ally near (102 far away at 1500,500): expires after 5000ms and emits 1564 m_overVec
	c.roomMgr.SetMemberPos(room.ID, 102, 1500, 500)
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatal("expected second E cast for uncollected gift expiry test")
	}
	time.Sleep(65 * time.Millisecond)
	c.roomMgr.SetMemberPos(room.ID, 101, 1500, 500)
	tDrop := time.Now().UnixMilli() + 1300
	stepNoelTick(c, room, bs, 101, 10000054, tDrop)
	cap.drain()
	stepNoelTick(c, room, bs, 101, 10000054, tDrop+5200)
	if !hasSyncSceneDelOrOver(cap.drain(), func(delLen, overLen int) bool { return overLen > 0 }) {
		t.Fatal("expected uncollected gift 5s expiry to emit 1564 m_overVec")
	}
}

func TestNoelDispatch_SpaceCooldownFreezeRestoreDecayAndRSnowball(t *testing.T) {
	c, room, bs, cap := setupNoelDispatchRoom(t)
	now := time.Now().UnixMilli()

	// Put enemy Noel 202 Slot 0 & Slot 2 Space on CD before trapping inside NoelBox!
	bs.SetSlotCooldownExact(202, 0, 5000, now)
	bs.SetSlotSkillID(202, 0, 329100)
	bs.SetSlotCooldown(202, 2, 15000, now)
	c.roomMgr.SetMemberPos(room.ID, 102, 1500, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	// Place enemy tower in between (101 at 500, tower at 600, enemy 202 at 700): Space SkipNPCs=true must pass straight over tower!
	bs.NPCs[9002] = &game.MapNPC{ID: 9002, Template: 1001, Camp: 2, Type: 4, X: 600, Y: 500, Width: 72, Height: 72, HP: 3000, MaxHP: 3000, Alive: true}

	hp202Pre := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000054, 2, 0, 800, 500, now) {
		t.Fatal("expected Noel Space cast")
	}
	// Space CD MUST NOT be on 25s cooldown yet while flying/boxing!
	if bs.IsSlotOnCooldown(101, 2, time.Now().UnixMilli()) {
		t.Fatal("expected Noel Space CD NOT to start before target exits NoelBox (garage.json 329301)")
	}
	tickNow := time.Now().UnixMilli()
	for i := int64(20); i <= 600; i += 20 {
		stepNoelTick(c, room, bs, 101, 10000054, tickNow+i)
	}
	if bs.States[202].HP != hp202Pre || bs.NPCs[9002].HP != 3000 {
		t.Fatalf("expected Space SkipNPCs + SkipDirectDamage (202=%d, tower=%d)", bs.States[202].HP, bs.NPCs[9002].HP)
	}

	// Wait 850ms for real DelayedAction 830ms to box enemy 202 in NoelBox (6000 HP, 8%/s decay)
	time.Sleep(860 * time.Millisecond)
	var boxID uint32
	for id, npc := range bs.NPCs {
		if npc.Template == 329303 && npc.Alive {
			boxID = id
			break
		}
	}
	if boxID == 0 || bs.NPCs[boxID].MaxHP != 6000 || bs.NPCs[boxID].DecayPctPerSec != 0.08 {
		t.Fatalf("expected NoelBox 329303 (6000 HP, 8%%/s decay) spawned at +830ms, got id=%d npc=%+v", boxID, bs.NPCs[boxID])
	}
	nowBox := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(202, 329304, 101, nowBox) || !bs.HasBuffFromCaster(101, 329311, 101, nowBox) || bs.CanMove(202, nowBox) || bs.CanCastSlot(202, 0, nowBox) {
		t.Fatalf("expected boxed 202 locked (329304, CanMove=false, CanCastSlot(0)=false) & Noel sealed (329311)")
	}
	// While boxed (329304 stasis), enemy 202 rejects new allied shield & heal!
	if _, gotShield := bs.AddNamedShield(202, 329114, 0, 0.20, 3000, nowBox); gotShield {
		t.Fatal("expected 202 in NoelBox stasis to reject new shield")
	}
	if _, _, gotHeal := bs.HealFlat(202, 500, nowBox); gotHeal {
		t.Fatal("expected 202 in NoelBox stasis to reject HealFlat")
	}

	// Verify 8%/s decay damages NoelBox (-480 HP at +1050ms), then destroy box early -> 202 frozen 15s CD restores & Noel 25s CD starts NOW!
	stepNoelTick(c, room, bs, 101, 10000054, nowBox+1050)
	if bs.NPCs[boxID] == nil || bs.NPCs[boxID].HP != 5520 {
		t.Fatalf("expected NoelBox 8%%/s decay (6000 -> 5520), got %+v", bs.NPCs[boxID])
	}
	cap.drain()
	bs.ApplyAreaHit(202, 2, game.AreaHitEvent{
		Shape: "circle", StartX: bs.NPCs[boxID].X, StartY: bs.NPCs[boxID].Y, DestX: bs.NPCs[boxID].X, DestY: bs.NPCs[boxID].Y,
		Radius: 100, School: "true", RawOverride: 6000,
	}, nil, time.Now().UnixMilli())
	relT := time.Now().UnixMilli()
	stepNoelTick(c, room, bs, 101, 10000054, relT)
	if bs.HasBuffFromCaster(202, 329304, 101, relT) || bs.HasBuffFromCaster(101, 329311, 101, relT) {
		t.Fatal("expected early NoelBox destruction to clear 329304 & 329311")
	}
	cd101Space := bs.GetActiveCooldowns(101, relT)[2]
	cd202Space := bs.GetActiveCooldowns(202, relT)[2]
	if cd101Space < relT+24000 || cd202Space < relT+14000 {
		t.Fatalf("expected Noel Space 25s CD from release & enemy 202 frozen 15s CD restored (+24s/+14s), got noel=+%.0fms enemy=+%.0fms",
			float64(cd101Space-relT), float64(cd202Space-relT))
	}

	// Verify wire 1572 broadcast restored 202 Slot 0 & Slot 2 cooldowns & Noel Space 25s cooldown
	_, relCDs := collectWireSwapAndCD(t, cap.drain())
	var got202Slot0, got202Slot2, got101Space bool
	for _, rc := range relCDs {
		if rc.OwnerID == 202 && rc.SlotNo == 0 && rc.SkillID == 329100 {
			got202Slot0 = true
		}
		if rc.OwnerID == 202 && rc.SlotNo == 2 && rc.SkillID == 329301 {
			got202Slot2 = true
		}
		if rc.OwnerID == 101 && rc.SlotNo == 2 && rc.SkillID == 329301 {
			got101Space = true
		}
	}
	if !got202Slot0 || !got202Slot2 || !got101Space {
		t.Fatalf("expected wire 1572 broadcasts for 202 Slot 0 + Slot 2 & 101 Space CD, got %+v", relCDs)
	}

	// 5. R snowball: fixed dest (900, 500), IgnoreActors=true flies past 202 at (800,500) to (900,500), 1.65x AoE + heals ally 102 at (880,500)
	c.roomMgr.SetMemberPos(room.ID, 102, 880, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 800, 500)
	bs.States[102].HP = 2000
	hp202PreR := bs.States[202].HP
	bs.ClearSlotCooldown(101, 10)
	if !c.executeActorSkill(room, 101, 10000054, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R cast #2")
	}
	time.Sleep(65 * time.Millisecond)
	rFireTime := time.Now().UnixMilli()
	stepNoelTick(c, room, bs, 101, 10000054, rFireTime+900)
	if bs.States[102].HP <= 2000 || bs.States[202].HP >= hp202PreR || !bs.HasBuffFromCaster(202, 329402, 101, rFireTime+900) {
		t.Fatalf("expected R snowball OnEnd 1.65x heal ally 102 & damage + slow 202, got 102=%d 202=%d->%d", bs.States[102].HP, hp202PreR, bs.States[202].HP)
	}
}

func TestNoelDispatch_GateD_CDRNoDoubleScale(t *testing.T) {
	c, room, bs, _ := setupNoelDispatchRoom(t)
	bs.States[101].BonusCDRPct = 0.60
	now := time.Now().UnixMilli()
	c.roomMgr.SetMemberPos(room.ID, 102, 1500, 1500)
	c.roomMgr.SetMemberPos(room.ID, 202, 1500, 1500)

	if !c.executeActorSkill(room, 101, 10000054, 1, 0, 800, 500, now) {
		t.Fatal("expected E cast under CDR=0.60")
	}
	eEnd := bs.GetActiveCooldowns(101, now)[1]
	if diff := eEnd - now; diff < 1400 || diff > 1600 {
		t.Fatalf("expected E gap CD to stay exact 1500ms under CDR=0.60, got %dms", diff)
	}
	time.Sleep(65 * time.Millisecond)

	spCastAt := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000054, 2, 0, 800, 500, spCastAt) {
		t.Fatal("expected Space miss cast under CDR=0.60")
	}
	// Move Noel away after casting so passive gifts do not get auto-picked and reduce the 10000ms Space CD under test
	c.roomMgr.SetMemberPos(room.ID, 101, 1500, 1500)
	stepNoelTick(c, room, bs, 101, 10000054, spCastAt+1500)
	spNow := time.Now().UnixMilli()
	spEnd := bs.GetActiveCooldowns(101, spNow)[2]
	if diff := spEnd - spNow; diff < 9500 || diff > 10500 {
		t.Fatalf("expected Space 25s CD scaled ONCE under CDR=0.60 (~10000ms, not double-scaled 4000ms), got %dms", diff)
	}
}
