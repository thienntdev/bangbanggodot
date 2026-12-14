package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

func TestAssassinDispatch_IsolatedERThroughWallsMarkBlastAndSpace2Pierce(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("assassin-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000048)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000048)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2175, 1, 10000048, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 680, 500)
	bs.Walls = []game.WallRect{{Left: 570, Top: 450, Right: 600, Bottom: 550}}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		c.dispatchActionResult(room, 101, 10000048, 0, sb.OnSpawnResult(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
		}))
	}

	// 1. R (322401): 100ms windup -> ThroughWalls piercing shot hits 201 behind wall, applies 322404.
	hp201PreR := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000048, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Assassin R to execute")
	}
	for i := 0; i < 9; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreR {
		t.Fatalf("expected ThroughWalls R to damage 201 behind wall, HP stayed %d", bs.States[201].HP)
	}
	if _, ok := bs.States[201].ActiveBuffs[322404]; !ok {
		t.Fatalf("expected R mark 322404 on 201")
	}

	// 2. Basic attack breaks E stealth -> hits 201 -> triggers R stun 322431 & heals 101!
	bs.Walls = nil
	bs.States[101].HP = 1000
	if !c.executeActorSkill(room, 101, 10000048, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Assassin E stealth to execute")
	}
	if !c.executeActorSkill(room, 101, 10000048, 0, 201, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Assassin basic attack to break stealth and fire")
	}
	for i := 0; i < 9; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	if _, ok := bs.States[201].ActiveBuffs[322431]; !ok {
		t.Fatalf("expected basic attack on R-marked 201 to stun with 322431")
	}
	if bs.States[101].HP <= 1000 {
		t.Fatalf("expected R mark proc to heal 101, HP stayed %d", bs.States[101].HP)
	}

	// 3. Space1 roll left -> Space2 dash & stab 201 -> damages 201 & pierces past 201 to the right!
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatalf("expected Space1 roll to execute")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	hp201PreSp2 := bs.States[201].HP
	if !c.executeActorSkill(room, 101, 10000048, 2, 201, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space2 recast stab to execute")
	}
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201PreSp2 {
		t.Fatalf("expected Space2 dash to damage 201, HP stayed %d", bs.States[201].HP)
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX <= 680 {
		t.Fatalf("expected Space2 pierce to dash past 201 (X>680), got X=%d", curX)
	}
}

func TestAssassinDispatch_Space1Space2WirePreservesCD_TimeoutDeathAndSlot0CD(t *testing.T) {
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

	room := roomMgr.CreateRoom("assassin-cd", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000048)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000048)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2175, 1, 10000048, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 680, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000048, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
	}))
	cap.drain()

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects spam.
	if !c.executeActorSkill(room, 101, 10000048, 0, 201, 680, 500, now) {
		t.Fatalf("expected Assassin basic shot #1")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on CD after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000048, 0, 201, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected zero-delay Slot 0 spam to fail")
	}
	cap.drain()

	// 2. Space1 puts 1000ms server CD on slot 2 & swaps -> 322311; Space2 recast succeeds & reverts -> 322301 keeping remaining CD & blocking Space1 recast.
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatalf("expected Space1 cast")
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 322311 {
		t.Fatalf("expected wire 1579 swap -> 322311 on Space1, got %+v", swaps)
	}
	if !bs.IsSlotOnCooldown(101, 2, time.Now().UnixMilli()) {
		t.Fatalf("expected server slot 2 1s cooldown immediately after Space1")
	}
	for i := 0; i < 9; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	if !c.executeActorSkill(room, 101, 10000048, 2, 201, 680, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space2 recast during 1s CD to succeed via BypassCooldown")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 322301 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+100) {
		t.Fatalf("expected Space2 recast wire 1579 revert -> 322301 preserving server CD, got %+v", swaps)
	}
	if c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatalf("expected Space1 recast within 1s gap CD after Space2 to be blocked")
	}

	// 3. Space recast stays open across mid-window OnTick and restores 322301 when expired.
	bs.ClearSlotCooldown(101, 2)
	for i := 0; i < 16; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	recastStart := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, recastStart) {
		t.Fatalf("expected Space1 cast #2")
	}
	cap.drain()
	// Mid-recast tick (+1500ms < 3000ms recast window) must NOT emit 1572/1579 reverting to 322301.
	midTick := beh.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
	}, recastStart+1500)
	c.dispatchActionResult(room, 101, 10000048, 0, midTick)
	midSwaps, midCDs := collectWireSwapAndCD(t, cap.drain())
	for _, cd := range midCDs {
		if cd.SlotNo == 2 && cd.SkillID == 322301 {
			t.Fatalf("expected Space tick during 322311 recast window NOT to emit 1572 322301, got %+v", midCDs)
		}
	}
	if len(midSwaps) != 0 {
		t.Fatalf("expected no early SlotSwap during 322311 recast window, got %+v", midSwaps)
	}
	// After 3000ms recast window (+3500ms), wire 1579 restores 322301!
	expTick := beh.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
	}, recastStart+3500)
	c.dispatchActionResult(room, 101, 10000048, 0, expTick)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 322301 {
		t.Fatalf("expected recast expiry to restore 322301, got %+v", swaps)
	}

	// 4. Death while Space2 window open reverts slot 2 -> 322301 keeping server CD.
	bs.ClearSlotCooldown(101, 2)
	for i := 0; i < 16; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatalf("expected 3rd Space1 cast")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 201, 9999, true)
	c.dispatchActionResult(room, 101, 10000048, 0, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) == 0 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 322301 || swaps[0].EndTimeMS <= uint64(time.Now().UnixMilli()+300) {
		t.Fatalf("expected death during Space2 window to revert -> 322301 keeping remaining CD, got %+v", swaps)
	}
}

func collectWireHpDeltas(frames [][]byte) []protocol.HpDelta {
	var deltas []protocol.HpDelta
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncHpChange {
			continue
		}
		r := protocol.NewReader(body)
		n, _ := r.GetU16()
		for i := uint16(0); i < n; i++ {
			objID, _ := r.GetU32()
			delta, _ := r.GetI32()
			fury, _ := r.GetU8()
			casterID, _ := r.GetU32()
			deltas = append(deltas, protocol.HpDelta{ObjID: objID, Delta: delta, Fury: fury, CasterID: casterID})
		}
	}
	return deltas
}

func countWireBasicBullets(frames [][]byte, casterID uint32) int {
	cnt := 0
	for _, f := range frames {
		msgID, _, body, err := protocol.ParseFrameHeader(f)
		if err != nil || msgID != protocol.MsgSyncSceneData || len(body) < 4 {
			continue
		}
		r := protocol.NewReader(body)
		moveN, _ := r.GetU16()
		for i := uint16(0); i < moveN; i++ {
			_, _ = r.GetU32()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetU16()
			_, _ = r.GetU8()
		}
		fireN, _ := r.GetU16()
		for i := uint16(0); i < fireN; i++ {
			_, _ = r.GetU32()
			cid, _ := r.GetU32()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			_, _ = r.GetI16()
			tpl, _ := r.GetU32()
			if cid == casterID && tpl == 322100 {
				cnt++
			}
		}
	}
	return cnt
}

func TestAssassinDispatch_SpaceSlot0NearestNoBulletSpamCritLifestealAndCC(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	cap := &captureSender{}
	broadcast.Register(101, cap)
	c := &WSConn{roomMgr: roomMgr, store: store, broadcast: broadcast, role: "test"}

	room := roomMgr.CreateRoom("assassin-sp0", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000048)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000048)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 860, 500) // outside 300px initially
	roomMgr.SetMemberPos(room.ID, 202, 860, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 2175, 1, 10000048, 500, 500)
	bs.AddMember(201, 6000, 2, 10000001, 860, 500)
	bs.AddMember(202, 6000, 2, 10000001, 860, 500)
	bs.States[101].BasicLifesteal = 0.25
	bs.States[101].HP = 1200
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000048, 0, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
	}))
	cap.drain()

	// 1. Space1 -> no 322307 AS boost; 750ms stealth 322303; Slot 0 with no enemy in 300px emits ZERO 322100 bullets!
	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, now) {
		t.Fatal("expected Space1 cast")
	}
	if _, has307 := bs.States[101].ActiveBuffs[322307]; has307 {
		t.Fatal("expected Space1 NOT to grant 322307 (+300% AS bullet spam buff)")
	}
	bf303, has303 := bs.States[101].ActiveBuffs[322303]
	if !has303 || bf303.ExpiresAt < now+650 {
		t.Fatalf("expected 750ms stealth buff 322303 after Space1, got %+v (has=%v)", bf303, has303)
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	cap.drain()
	if c.executeActorSkill(room, 101, 10000048, 0, 0, 860, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Slot 0 while armed with no enemy in 300px NOT to fire normal 322100 bullet")
	}
	if got := countWireBasicBullets(cap.drain(), 101); got != 0 {
		t.Fatalf("expected 0 basic bullet packets when armed outside 300px, got %d", got)
	}

	// 2. Move 201 to (680,500) and 202 behind at (760,500) (low HP to verify nearest 201 wins);
	// even with Slot 0 on cooldown, pressing Slot 0 dashes through 201 AND 202 behind it + heals via BasicLifesteal!
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)
	roomMgr.SetMemberPos(room.ID, 202, 760, 500)
	bs.States[202].HP = 1500
	bs.SetSlotCooldownExact(101, 0, 800, time.Now().UnixMilli())
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000048, 0, 0, 760, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Slot 0 while Space2 armed + enemy in 300px to trigger Hidden Blade even on Slot 0 CD")
	}
	frames := cap.drain()
	if got := countWireBasicBullets(frames, 101); got != 0 {
		t.Fatalf("expected Hidden Blade via Slot 0 to fire 0 throwing-dagger bullets, got %d", got)
	}
	swaps, _ := collectWireSwapAndCD(t, frames)
	if len(swaps) != 1 || swaps[0].SlotNo != 2 || swaps[0].SkillID != 322301 {
		t.Fatalf("expected Slot 0 Hidden Blade to revert Slot 2 -> 322301, got %+v", swaps)
	}
	if bs.HasBuffFromCaster(101, 322302, 101, time.Now().UnixMilli()) || bs.HasBuffFromCaster(101, 322303, 101, time.Now().UnixMilli()) {
		t.Fatal("expected Hidden Blade via Slot 0 to remove 322302 and 322303")
	}
	hp201Before, hp202Before, hp101Before := bs.States[201].HP, bs.States[202].HP, bs.States[101].HP
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.States[201].HP >= hp201Before {
		t.Fatalf("expected Hidden Blade Slot 0 lunge to damage nearest 201, HP %d -> %d", hp201Before, bs.States[201].HP)
	}
	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected Hidden Blade pierce behind 201 to damage 202 along slash direction, HP %d -> %d", hp202Before, bs.States[202].HP)
	}
	if curX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()); curX <= 760 {
		t.Fatalf("expected Hidden Blade pierce to land behind 201 (X>760), got X=%d", curX)
	}
	if bs.States[101].HP <= hp101Before {
		t.Fatalf("expected BasicLifesteal to heal 101 on Hidden Blade slash hits, HP %d -> %d", hp101Before, bs.States[101].HP)
	}

	// 3. E stealth + R mark + Space1 + Slot 0: triggers E 1.5x Crit (Fury=1), R stun 322431 + 1.5*ATK heal, NO 322406/322322 double-dip!
	bs.ClearSlotCooldown(101, 0)
	bs.ClearSlotCooldown(101, 1)
	bs.ClearSlotCooldown(101, 2)
	bs.ClearSlotCooldown(101, 10)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 680, 500)
	roomMgr.SetMemberPos(room.ID, 202, 1600, 1600) // move 202 far away
	bs.States[201].HP = 6000
	if !c.executeActorSkill(room, 101, 10000048, 10, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatal("expected R cast")
	}
	for i := 0; i < 6; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if _, marked := bs.States[201].ActiveBuffs[322404]; !marked {
		t.Fatal("expected R mark 322404 on 201")
	}
	if !c.executeActorSkill(room, 101, 10000048, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected E stealth cast")
	}
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatal("expected Space1 cast")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	bs.States[101].HP = 500
	hp201PreCrit := bs.States[201].HP
	cap.drain()
	if !c.executeActorSkill(room, 101, 10000048, 0, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Slot 0 Hidden Blade after E + Space1")
	}
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	critDeltas := collectWireHpDeltas(cap.drain())
	sawCrit := false
	for _, d := range critDeltas {
		if d.ObjID == 201 && d.Delta < 0 && d.Fury > 0 {
			sawCrit = true
		}
	}
	if !sawCrit {
		t.Fatalf("expected 1605 HpDelta Crit (Fury>0) on Hidden Blade after E stealth, got %+v", critDeltas)
	}
	if _, stunned := bs.States[201].ActiveBuffs[322431]; !stunned {
		t.Fatal("expected Hidden Blade via Slot 0 on R-marked target to stun with 322431")
	}
	if bs.States[101].HP < 900 {
		t.Fatalf("expected 1.5*ATK R-mark heal + basic lifesteal on 101 from 500 -> >=900, got %d", bs.States[101].HP)
	}
	// Exact non-double-dipped dmg on 201 (10000001 armor=70 vs pierce=49, stack1 +0.25 + R +0.25 -> amp=0.50):
	// 273 * 1.5 * 1.50 * 1.25 * 1.5 * 300/(300+21) = 1077 (double-dipping via DamageModifiersLocked would exceed 1800!).
	critLoss := hp201PreCrit - bs.States[201].HP
	if critLoss < 1000 || critLoss > 1200 {
		t.Fatalf("expected exact non-double-dipped E+R+stack1+Space2 crit loss (~1077), got %d", critLoss)
	}

	// Verify exact 25% DR on 322214 (NOT 43.75% double-dip) when hit right after E reveal through real BattleState!
	redList, _ := game.DamageModifiersLocked(bs.States[101], false, time.Now().UnixMilli())
	bs.States[101].HP = 2000
	bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", TargetID: 101, StartX: 500, StartY: 500, DestX: 500, DestY: 500,
		Radius: 100, School: "physical", RawOverride: 1000, IgnoreArmor: true,
	}, map[uint32]*game.MemberPos{101: {X: 500, Y: 500}, 201: {X: 680, Y: 500}}, time.Now().UnixMilli())
	drLoss := 2000 - bs.States[101].HP
	if len(redList) != 1 || redList[0] != 0.25 || drLoss != 750 || bs.States[101].DamageReducePct != 0 {
		t.Fatalf("expected single 25%% DR from 322214 (750 HP loss vs 562 double-dip), got red=%v loss=%d stateDR=%.2f", redList, drLoss, bs.States[101].DamageReducePct)
	}

	// 4. Mid-dash GetMemberPosAt, OnControl CC interrupt (no-damage BuffEffectStun -> immediate MoveType 5 motion halt!),
	// AND live combat NPC targeting + BasicLifesteal in WSConn!
	bs.ClearSlotCooldown(101, 0)
	bs.ClearSlotCooldown(101, 2)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 750, 500)
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatal("expected Space1 cast for CC interrupt test")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	if !c.executeActorSkill(room, 101, 10000048, 0, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Slot 0 Hidden Blade launch")
	}
	time.Sleep(120 * time.Millisecond)
	midX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if midX <= 500 || midX >= 750 {
		t.Fatalf("expected live GetMemberPosAt mid-dash in (500, 750), got X=%d", midX)
	}
	// Apply non-damage stun via AreaHit OnHitBuffs (triggers triggerControlBehavior -> OnControl immediately!)
	bs.ClearSlotCooldown(201, 0)
	bs.States[201].ActiveBuffs = nil
	ccArea := game.AreaHitEvent{
		Shape: "circle", TargetID: 101, StartX: midX, StartY: 500, DestX: midX, DestY: 500,
		Radius: 100, NoDamage: true, OnHitBuffs: []uint32{322431},
	}
	roomMgr.SetMemberPos(room.ID, 201, midX, 500)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{AreaHits: []game.AreaHitEvent{ccArea}})
	if ml, ok := beh.(game.MoveLockable); !ok || ml.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatal("expected OnControl CC interrupt during Hidden Blade dash to release IsMoveLocked immediately")
	}
	if bs.HasBuffFromCaster(101, 322312, 101, time.Now().UnixMilli()) || bs.HasBuffFromCaster(101, 322341, 101, time.Now().UnixMilli()) {
		t.Fatal("expected OnControl CC interrupt to remove 322312 and 322341 immediately")
	}
	posAtCC, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	time.Sleep(160 * time.Millisecond)
	posAfterCC, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	if posAfterCC != posAtCC {
		t.Fatalf("expected OnControl MoveType:5 halt to stop RoomManager dash interpolation: atCC=%d after=%d", posAtCC, posAfterCC)
	}

	// 5. Real WSConn combat NPC targeting (lane_creep via Type:5 + PvpKind:"lane_creep") + BasicLifesteal from NPC!
	bs.States[101].ActiveBuffs = nil
	bs.ClearSlotCooldown(101, 0)
	bs.ClearSlotCooldown(101, 2)
	beh.OnSpawn(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000048, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000048),
	})
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 1600, 1600) // player far out of range
	bs.NPCs = map[uint32]*game.MapNPC{
		9005: {
			ID: 9005, Template: 2543, Type: 5, PvpKind: "lane_creep", Camp: 2,
			X: 680, Y: 500, HP: 3000, MaxHP: 3000, Width: 60, Height: 60, Alive: true,
		},
	}
	if !c.executeActorSkill(room, 101, 10000048, 2, 0, 500, 400, time.Now().UnixMilli()) {
		t.Fatal("expected Space1 cast before NPC target test")
	}
	for i := 0; i < 8; i++ {
		time.Sleep(55 * time.Millisecond)
		c.processTick(room)
	}
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	bs.States[101].HP = 1000
	bs.States[101].BasicLifesteal = 0.25
	if !c.executeActorSkill(room, 101, 10000048, 0, 0, 680, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Slot 0 Hidden Blade to lock onto living combat NPC 9005 in WSConn")
	}
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
	}
	if bs.NPCs[9005].HP >= 3000 {
		t.Fatalf("expected Hidden Blade Slot 0 to damage combat NPC 9005, HP stayed %d", bs.NPCs[9005].HP)
	}
	if bs.States[101].HP <= 1000 {
		t.Fatalf("expected AreaHitEvent{Basic:true} on combat NPC 9005 to heal 101 via BasicLifesteal, HP stayed %d", bs.States[101].HP)
	}
}
