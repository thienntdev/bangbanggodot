package handler

import (
	"math"
	"testing"
	"time"

	"bangbang-server/game"
)

func TestOptimusDispatch_SpawnWireSwap_Slot0CD_SpaceFormToggleAndDeath(t *testing.T) {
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

	room := roomMgr.CreateRoom("optimus-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000062)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000062)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3264, 1, 10000062, 500, 500)
	bs.SetMemberMP(101, 0, 200, 0, 0)
	bs.AddMember(202, 8000, 2, 10000019, 700, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000062),
	}))
	if !game.StartsZeroMP(10000062) {
		t.Fatalf("expected StartsZeroMP(10000062) = true")
	}
	// Verify Rage passive scaling (8190101 ASPD, 8190102 MoveSpeed, 8190103 DamageReduce): 0 at 0 MP -> +25% at 100 MP
	baseSpd := game.CalcMoveSpeedLocked(bs.States[101], 155, now)
	baseIv := game.CalcFireIntervalLocked(bs.States[101], 950, now)
	bs.SetMemberMP(101, 100, 200, 0, 0)
	ragedSpd := game.CalcMoveSpeedLocked(bs.States[101], 155, now)
	ragedIv := game.CalcFireIntervalLocked(bs.States[101], 950, now)
	reds, _ := game.DamageModifiersLocked(bs.States[101], false, now)
	bs.SetMemberMP(101, 0, 200, 0, 0)
	if ragedSpd <= baseSpd || ragedIv >= baseIv || len(reds) == 0 || reds[0] < 0.24 || reds[0] > 0.26 {
		t.Fatalf("expected 8190101..103 Rage scaling at 100/200 MP, spd=%d->%d iv=%d->%d dr=%v", baseSpd, ragedSpd, baseIv, ragedIv, reds)
	}
	swaps, _ := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 819010 {
		t.Fatalf("expected OnSpawnResult wire 1579 swap slot 0 -> 819010, got %+v", swaps)
	}

	// 1. Slot 0 enforces BasicFireCooldownMS and rejects immediate spam.
	if !c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, now) {
		t.Fatalf("expected Optimus basic shot #1 to succeed")
	}
	if !bs.IsSlotOnCooldown(101, 0, time.Now().UnixMilli()) {
		t.Fatalf("expected Slot 0 on cooldown after basic attack")
	}
	if c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected back-to-back zero-delay basic attack to be rejected")
	}
	// 1b. Shield-blocked 819010 shot through real bs.TickAt must grant 0 Rage and NOT proc 8190113!
	clear(bs.Bullets)
	bs.ClearSlotCooldown(101, 0)
	bs.AddShield(202, 5000, 0)
	mpPreShield := bs.States[101].MP
	if !c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Optimus basic shot vs shielded target")
	}
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 700, Y: 500},
	}
	for bTick := time.Now().UnixMilli() + 20; bTick <= time.Now().UnixMilli()+1000; bTick += 20 {
		tr := bs.TickAt(bTick, positions)
		for _, bh := range tr.BulletHits {
			c.dispatchActionResult(room, bh.AttackerID, 10000062, dispatchNonSkillSlot, beh.OnBulletHit(&game.ActorContext{
				ActorID:       101,
				TankID:        10000062,
				Camp:          1,
				TargetX:       bh.TargetX,
				TargetY:       bh.TargetY,
				ShieldBlocked: bh.ShieldBlocked,
				HPLoss:        bh.HPLoss,
				TargetPreHP:   bh.PreHP,
				HasHPLoss:     true,
				Actors:        c.buildActorSnapshots(room, bs, nil),
			}, bh.Template, bh.TargetID))
		}
		if len(tr.BulletHits) > 0 {
			break
		}
	}
	if bs.States[101].MP != mpPreShield || bs.HasBuffFromCaster(202, 8190113, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 100%% shield-blocked 819010 to grant 0 Rage and NO 8190113 proc, mp=%d->%d", mpPreShield, bs.States[101].MP)
	}
	// Reset shield & verify unshielded 819010 hit via TickAt uses PreHP=8000 -> shotDmg + exact 800 true damage (10% of PreHP=8000, NOT post-hit HP)
	clear(bs.Bullets)
	bs.States[202].Shield = 0
	bs.States[202].ShieldBuckets = nil
	bs.ClearSlotCooldown(101, 0)
	hp202PreShot := bs.States[202].HP
	var directHPLoss int32
	if !c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Optimus basic shot vs unshielded target")
	}
	for bTick := time.Now().UnixMilli() + 20; bTick <= time.Now().UnixMilli()+1000; bTick += 20 {
		tr := bs.TickAt(bTick, positions)
		for _, bh := range tr.BulletHits {
			directHPLoss = bh.HPLoss
			c.dispatchActionResult(room, bh.AttackerID, 10000062, dispatchNonSkillSlot, beh.OnBulletHit(&game.ActorContext{
				ActorID:       101,
				TankID:        10000062,
				Camp:          1,
				TargetX:       bh.TargetX,
				TargetY:       bh.TargetY,
				ShieldBlocked: bh.ShieldBlocked,
				HPLoss:        bh.HPLoss,
				TargetPreHP:   bh.PreHP,
				HasHPLoss:     true,
				Actors:        c.buildActorSnapshots(room, bs, nil),
			}, bh.Template, bh.TargetID))
		}
		if len(tr.BulletHits) > 0 {
			break
		}
	}
	totalLoss := hp202PreShot - bs.States[202].HP
	procTrueLoss := totalLoss - directHPLoss
	if directHPLoss <= 0 || procTrueLoss != 800 || !bs.HasBuffFromCaster(202, 8190113, 101, time.Now().UnixMilli()) || bs.States[101].MP != mpPreShield+5 {
		t.Fatalf("expected real TickAt 819010 hit to deal shotDmg>0 + exact 800 true (10%% of PreHP=8000) & +5 rage, direct=%d procTrue=%d mp=%d",
			directHPLoss, procTrueLoss, bs.States[101].MP)
	}
	bs.States[202].HP = 8000
	bs.ClearSlotCooldown(101, 0)
	cap.drain()

	// 2. Build 100 rage via real E wave (+25/hit) & R sword (+25/hit) -> Space melee form swaps slot 0 to 819012 keeping CD; also verify 8190113 10% current-HP proc & -5/600ms decay.
	if !c.executeActorSkill(room, 101, 10000062, 1, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Optimus E cast to hit 202 and grant +25 rage")
	}
	if bs.States[101].MP < 25 {
		t.Fatalf("expected E hit to grant +25 rage, got MP=%d", bs.States[101].MP)
	}
	// Verify OnTick decays -5 rage every 600ms
	decayRes := beh.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, MP: bs.States[101].MP, HasMP: true, Config: game.GetTankConfig(10000062),
	}, time.Now().UnixMilli()+1250)
	if decayRes.MPGain >= 0 {
		t.Fatalf("expected OnTick to emit negative MPGain (-5 per 600ms), got %+v", decayRes)
	}
	// Verify 2nd 819010 hit within 6s 8190113 lock grants +5 rage ONLY and does NOT re-trigger 10% true damage
	mpPreSecondHit := bs.States[101].MP
	hitCtx := &game.ActorContext{
		ActorID: 101, TankID: 10000062, Camp: 1, TargetX: 700, TargetY: 500,
		Actors: c.buildActorSnapshots(room, bs, nil),
	}
	hp202PreProc := bs.States[202].HP
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, beh.OnBulletHit(hitCtx, 819010, 202))
	if bs.States[202].HP != hp202PreProc || bs.States[101].MP != mpPreSecondHit+5 {
		t.Fatalf("expected 6s 8190113 per-target lock to suppress repeat 10%% dmg while still granting +5 rage, hp=%d->%d mp=%d->%d",
			hp202PreProc, bs.States[202].HP, mpPreSecondHit, bs.States[101].MP)
	}
	for i := 0; i < 4; i++ {
		bs.ClearSlotCooldown(101, 1)
		_ = c.executeActorSkill(room, 101, 10000062, 1, 0, 750, 500, time.Now().UnixMilli())
	}
	if !c.executeActorSkill(room, 101, 10000062, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Optimus Space melee form activation at 100 rage")
	}
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 819012 {
		t.Fatalf("expected Space activation wire 1579 swap -> 819012, got %+v", swaps)
	}
	// Space recast while form is active must be rejected.
	if c.executeActorSkill(room, 101, 10000062, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected duplicate Space cast while melee form is active to fail")
	}
	// Form melee swing 1 -> true damage (bypasses high armor) + swaps to 819013 & sets Slot 0 CD (1572 follows 1579 with SkillID=819013 so it doesn't overwrite).
	bs.States[101].BonusATK = 100
	bs.States[202].BonusArmor = 500
	hp202PreMelee := bs.States[202].HP
	if !c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected melee swing 1 to succeed")
	}
	// Optimus base ATK (221) + BonusATK (100) = 321 true damage (+ possible 8190113 10% current HP if unlocked): unreduced by BonusArmor=500!
	if meleeLoss := hp202PreMelee - bs.States[202].HP; meleeLoss < 300 {
		t.Fatalf("expected Space melee swing to deal School=true damage unreduced by BonusArmor=500 (scaled by BonusATK=100 -> >=300), got %d", meleeLoss)
	}
	bs.States[101].BonusATK = 0
	bs.States[202].BonusArmor = 0
	swaps, cds := collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 819013 {
		t.Fatalf("expected melee swing 1 wire 1579 -> 819013, got %+v", swaps)
	}
	if len(cds) == 0 || cds[0].SlotNo != 0 || cds[0].SkillID != 819013 || cds[0].EndTimeMS <= uint64(time.Now().UnixMilli()) {
		t.Fatalf("expected melee swing 1 wire 1572 CD matching 819013, got %+v", cds)
	}
	if c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected immediate melee swing 2 before Slot 0 CD to fail")
	}

	// 3. Form natural 8s timeout -> swaps back to 819010, starts 25s Space CD & blocks Space recast.
	endRes := beh.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000062),
	}, time.Now().UnixMilli()+8200)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, endRes)
	swaps, cds = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 819010 {
		t.Fatalf("expected form expiry wire 1579 revert -> 819010, got %+v", swaps)
	}
	if len(cds) == 0 || cds[0].SlotNo != 2 || cds[0].SkillID != 819031 || !bs.IsSlotOnCooldown(101, 2, time.Now().UnixMilli()) {
		t.Fatalf("expected 25s Space CD on form expiry, got cds=%+v server=%v", cds, bs.GetActiveCooldowns(101, time.Now().UnixMilli()))
	}
	if c.executeActorSkill(room, 101, 10000062, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space recast while on 25s CD to be blocked")
	}

	// 4. Death during melee form -> calls endFormLocked (reverts Slot 0 -> 819010 & sets Space 25s CD).
	bs.ClearSlotCooldown(101, 2)
	for i := 0; i < 4; i++ {
		bs.ClearSlotCooldown(101, 1)
		_ = c.executeActorSkill(room, 101, 10000062, 1, 0, 750, 500, time.Now().UnixMilli())
	}
	if !c.executeActorSkill(room, 101, 10000062, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Space activation")
	}
	cap.drain()
	deathRes := beh.OnTakeDamage(&game.ActorContext{
		ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Killed: true,
	}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, deathRes)
	swaps, _ = collectWireSwapAndCD(t, cap.drain())
	if len(swaps) != 1 || swaps[0].SlotNo != 0 || swaps[0].SkillID != 819010 {
		t.Fatalf("expected death during melee form to revert slot 0 -> 819010, got %+v", swaps)
	}
	if !bs.IsSlotOnCooldown(101, 2, time.Now().UnixMilli()) {
		t.Fatalf("expected Space 25s CD on death during form")
	}

	// 5. Respawn in BattleState must restore Optimus MP to 0 (StartsZeroMP=true), NOT MaxMP=200!
	bs.States[101].Alive = false
	bs.States[101].HP = 0
	bs.States[101].MP = 150
	respTick := time.Now().UnixMilli()
	bs.States[101].RespawnAt = respTick - 10
	respRes := bs.TickAt(respTick, positions)
	if len(respRes.Respawns) != 1 || bs.States[101].MP != 0 {
		t.Fatalf("expected Optimus respawn to reset MP to 0 (StartsZeroMP), got MP=%d respawns=%+v", bs.States[101].MP, respRes.Respawns)
	}
}

func TestOptimusDispatch_GaragePriority_And_GateC(t *testing.T) {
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

	room := roomMgr.CreateRoom("optimus-gatec", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 102, nil, 1) // ally
	roomMgr.AddMember(room.ID, 202, nil, 2) // near enemy
	roomMgr.AddMember(room.ID, 203, nil, 2) // dash-path enemy
	roomMgr.AddMember(room.ID, 204, nil, 2) // edge / abort enemy

	roomMgr.SetMemberTank(room.ID, 101, 10000062)
	roomMgr.SetMemberTank(room.ID, 102, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	roomMgr.SetMemberTank(room.ID, 203, 10000019)
	roomMgr.SetMemberTank(room.ID, 204, 10000019)

	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000062)
	roomMgr.InitMemberBehavior(room.ID, 102, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 203, 10000019)
	roomMgr.InitMemberBehavior(room.ID, 204, 10000019)

	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 102, 920, 500)
	roomMgr.SetMemberPos(room.ID, 202, 550, 500)
	roomMgr.SetMemberPos(room.ID, 203, 700, 500)
	roomMgr.SetMemberPos(room.ID, 204, 850, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3264, 1, 10000062, 500, 500)
	bs.SetMemberMP(101, 0, 200, 0, 0)
	bs.AddMember(102, 5000, 1, 10000001, 920, 500)
	bs.AddMember(202, 8000, 2, 10000019, 550, 500)
	bs.AddMember(203, 8000, 2, 10000019, 700, 500)
	bs.AddMember(204, 8000, 2, 10000019, 850, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000062),
	}))
	cap.drain()

	// 1. E without sword -> 1.46x HP loss + -50% slow (8190214) + 500ms Unstoppable (8190215 per garage.json).
	hp202Pre := bs.States[202].HP
	baseSpd202 := game.CalcMoveSpeedLocked(bs.States[202], 160, now)
	if !c.executeActorSkill(room, 101, 10000062, 1, 0, 700, 500, now) {
		t.Fatalf("expected E miss cast to succeed")
	}
	if bs.States[202].HP >= hp202Pre {
		t.Fatalf("expected E 1.46x strip to reduce 202 HP, pre=%d post=%d", hp202Pre, bs.States[202].HP)
	}
	slowSpd202 := game.CalcMoveSpeedLocked(bs.States[202], 160, now+10)
	if slowSpd202 > int32(math.Round(float64(baseSpd202)*0.55)) {
		t.Fatalf("expected -50%% E slow 8190214 (base=%d -> slowed=%d)", baseSpd202, slowSpd202)
	}
	immMiss := bs.States[101].ActiveBuffs[8190215]
	if durMiss := immMiss.ExpiresAt - immMiss.StartedAt; durMiss != 500 {
		t.Fatalf("expected 500ms Unstoppable 8190215 when E misses sword (garage.json), got %dms", durMiss)
	}

	// 2. R (819041) -> lands at +500ms, deals 1.88x HP loss, lasts 3s post-land, and enables E dash (1000ms Unstoppable + GetMemberPosAt 20ms sweep).
	roomMgr.SetMemberPos(room.ID, 202, 520, 500)
	roomMgr.SetMemberPos(room.ID, 204, 700, 500)
	// Place R sword at (900, 500) within 480px of (500, 500).
	if !c.executeActorSkill(room, 101, 10000062, 10, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R cast at 400px to succeed")
	}
	rThrowAt := time.Now().UnixMilli()
	// R > 480px must fail.
	bs.ClearSlotCooldown(101, 10)
	if c.executeActorSkill(room, 101, 10000062, 10, 0, 990, 500, rThrowAt) {
		t.Fatalf("expected R > 480px to fail")
	}

	// Simulate R land at +520ms via OnTick.
	hp204PreR := bs.States[204].HP // 204 is at (700,500) wait 204 distance to (900,500)=200 > 192; move 204 to (820,500) inside 192px of sword (900,500)!
	roomMgr.SetMemberPos(room.ID, 204, 820, 500)
	hp204PreR = bs.States[204].HP
	landRes := beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000062), Bounds: bs.MapBounds,
		Actors: []game.ActorPosSnapshot{
			{ID: 102, Camp: 1, X: 920, Y: 500, Alive: true},
			{ID: 204, Camp: 2, X: 820, Y: 500, Alive: true},
		},
	}, rThrowAt+520)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, landRes)
	if bs.States[204].HP >= hp204PreR {
		t.Fatalf("expected landed R sword 1.88x AoE to reduce 204 HP, pre=%d post=%d", hp204PreR, bs.States[204].HP)
	}
	// Verify R aura buffs: ally 102 got 8190422 (25% DR), enemy 204 got 8190423 (-50% MS).
	if redsAlly, _ := game.DamageModifiersLocked(bs.States[102], false, rThrowAt+540); len(redsAlly) == 0 || redsAlly[0] < 0.24 || redsAlly[0] > 0.26 {
		t.Fatalf("expected ally 102 inside R sword to gain 25%% DR (8190422), got %v", redsAlly)
	}
	if _, ok := bs.States[204].ActiveBuffs[8190423]; !ok {
		t.Fatalf("expected enemy 204 inside R sword to get 8190423 slow")
	}

	// Clear E cooldown and cast E toward active sword at (900, 500) -> 1000ms Unstoppable + live GetMemberPosAt dash sweep hits 203 at (700, 500)!
	bs.ClearSlotCooldown(101, 1)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 203, 700, 500)
	eHitCast := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000062, 1, 0, 900, 500, eHitCast) {
		t.Fatalf("expected E with active sword to succeed")
	}
	immHit := bs.States[101].ActiveBuffs[8190215]
	if durHit := immHit.ExpiresAt - immHit.StartedAt; durHit != 1000 {
		t.Fatalf("expected 1000ms Unstoppable 8190215 when E hits sword (garage.json), got %dms", durHit)
	}
	// Advance time across live interpolated dash via GetMemberPosAt; 203 is at (700,500) mid-path.
	hp203PreDash := bs.States[203].HP
	midSaw := false
	for dt := int64(20); dt <= 800; dt += 20 {
		tCur := eHitCast + dt
		mx, my := roomMgr.GetMemberPosAt(room.ID, 101, tCur)
		if mx > 520 && mx < 880 {
			midSaw = true
		}
		tr := beh.OnTick(&game.ActorContext{
			RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: mx, PosY: my,
			Config: game.GetTankConfig(10000062), Bounds: bs.MapBounds,
			Actors: []game.ActorPosSnapshot{
				{ID: 102, Camp: 1, X: 920, Y: 500, Alive: true},
				{ID: 203, Camp: 2, X: 700, Y: 500, Alive: true},
				{ID: 204, Camp: 2, X: 820, Y: 500, Alive: true},
			},
		}, tCur)
		if tr.HasEffects() {
			c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, tr)
		}
	}
	if !midSaw {
		t.Fatalf("expected GetMemberPosAt to report live mid-dash positions along (500,500)->(900,500)")
	}
	if bs.States[203].HP >= hp203PreDash {
		t.Fatalf("expected E dash sweep (1.96x) to damage mid-path enemy 203, pre=%d post=%d", hp203PreDash, bs.States[203].HP)
	}
	if !bs.HasHardControl(203, eHitCast+400) {
		t.Fatalf("expected E dash sweep to stun/knockup 203 (8190222 1000ms)")
	}

	// 3. Space EdgeFalloff=0.5 real HP loss: center enemy 202 (dist=20) vs edge enemy 204 (dist=200).
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 520, 500)
	roomMgr.SetMemberPos(room.ID, 204, 700, 500)
	bs.SetMemberMP(101, 150, 200, 0, 0)
	bs.ClearSlotCooldown(101, 2)
	hp202PreSp := bs.States[202].HP
	hp204PreSp := bs.States[204].HP
	spAt := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000062, 2, 0, 500, 500, spAt) {
		t.Fatalf("expected Space activation to succeed")
	}
	lossNear := hp202PreSp - bs.States[202].HP
	lossEdge := hp204PreSp - bs.States[204].HP
	if lossNear <= 0 || lossEdge <= 0 || lossNear <= lossEdge {
		t.Fatalf("expected Space EdgeFalloff=0.5 to deal significantly more near center (%d) than near edge (%d)", lossNear, lossEdge)
	}

	// 4. R DeadTickBehavior continues 500ms aura even after Optimus dies, up to 3.0s post-land!
	bs.States[101].Alive = false
	bs.States[101].HP = 0
	deathRes := beh.OnTakeDamage(&game.ActorContext{
		ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Killed: true,
	}, 202, 9999, true)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, deathRes)
	// Cast a fresh respawned R first? Let's test DeadTickBehavior directly with a fresh R!
	bs.States[101].Alive = true
	bs.States[101].HP = 3264
	bs.ClearSlotCooldown(101, 10)
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500})
	tDeadR := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000062, 10, 0, 900, 500, tDeadR) {
		t.Fatalf("expected 2nd R cast to succeed")
	}
	// Kill Optimus BEFORE the sword lands at +500ms!
	bs.States[101].Alive = false
	bs.States[101].HP = 0
	_ = beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 202, 9999, true)
	dtBeh, ok := beh.(game.DeadTickBehavior)
	if !ok || !dtBeh.HasDeadTickWork(tDeadR+100) {
		t.Fatalf("expected DeadTickBehavior work pending after R throw + death")
	}
	roomMgr.SetMemberPos(room.ID, 204, 880, 500)
	hp204DeadR := bs.States[204].HP
	deadLand := beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, AttackerDead: true,
		Config: game.GetTankConfig(10000062), Bounds: bs.MapBounds,
		Actors: []game.ActorPosSnapshot{
			{ID: 102, Camp: 1, X: 920, Y: 500, Alive: true},
			{ID: 204, Camp: 2, X: 880, Y: 500, Alive: true},
		},
	}, tDeadR+520)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, deadLand)
	if bs.States[204].HP >= hp204DeadR {
		t.Fatalf("expected dead Optimus's R sword landing to still deal 1.88x HP loss, pre=%d post=%d", hp204DeadR, bs.States[204].HP)
	}
	// Still active at land+2500ms (total tDeadR+3000ms) because post-land life is 3000ms per garage.json!
	deadAura := beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, AttackerDead: true,
		Config: game.GetTankConfig(10000062), Bounds: bs.MapBounds,
		Actors: []game.ActorPosSnapshot{
			{ID: 102, Camp: 1, X: 920, Y: 500, Alive: true},
			{ID: 204, Camp: 2, X: 880, Y: 500, Alive: true},
		},
	}, tDeadR+3100)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, deadAura)
	if _, ok := bs.States[102].ActiveBuffs[8190422]; !ok {
		t.Fatalf("expected 3s post-land R aura to still buff ally 102 at tDeadR+3100ms")
	}

	// 5. RoundReset wipes lingering swords & reverts Slot 0 -> 819010.
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, RoundReset: true})
	if dtBeh.HasDeadTickWork(tDeadR + 3200) {
		t.Fatalf("expected RoundReset to clear active R swords")
	}
}

func TestOptimusDispatch_GateD_MPCostShieldDebuffsNPCAndDashStop(t *testing.T) {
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

	room := roomMgr.CreateRoom("optimus-gated", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000062)
	roomMgr.SetMemberTank(room.ID, 202, 10000019)
	beh := roomMgr.InitMemberBehavior(room.ID, 101, 10000062)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000019)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 650, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3264, 1, 10000062, 500, 500)
	bs.SetMemberMP(101, 190, 200, 0, 0)
	bs.AddMember(202, 8000, 2, 10000019, 650, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	// Ally & Enemy combat NPCs (Type 6 lane creeps with PvpKind="lane_creep") near E/R zone.
	bs.NPCs = map[uint32]*game.MapNPC{
		9001: {ID: 9001, Template: 20010, Type: 6, PvpKind: "lane_creep", Camp: 1, X: 820, Y: 500, HP: 1500, MaxHP: 1500, Alive: true, Speed: 150},
		9002: {ID: 9002, Template: 20010, Type: 6, PvpKind: "lane_creep", Camp: 2, X: 830, Y: 500, HP: 1500, MaxHP: 1500, Alive: true, Speed: 150},
	}
	room.Battle = bs

	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000062),
	}))
	cap.drain()

	// 1. Space at 190 MP hitting 1 enemy must subtract -100 BEFORE +25 on-hit => exact 115 MP (NOT 0 double cost and NOT 100 capped).
	if !c.executeActorSkill(room, 101, 10000062, 2, 0, 500, 500, now) {
		t.Fatalf("expected Space cast at 190 MP to succeed")
	}
	if bs.States[101].MP != 115 {
		t.Fatalf("expected Space at 190 MP hitting 1 enemy -> 115 MP (190-100+25), got %d", bs.States[101].MP)
	}
	// End Space form via death & respawn to clear form and test R + E vs shield.
	_ = beh.OnTakeDamage(&game.ActorContext{ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Killed: true}, 202, 9999, true)
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500})
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, beh.(game.SpawnResultBehavior).OnSpawnResult(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500, Config: game.GetTankConfig(10000062),
	}))
	bs.SetMemberMP(101, 0, 200, 0, 0)

	// 2. E hitting 100%-shielded enemy still applies 8190214 slow (while granting 0 Rage on 0 HP loss), and monster NPC 9002 also gets 8190214 via AllowNPCTarget=true!
	bs.AddShield(202, 5000, 0)
	roomMgr.SetMemberPos(room.ID, 9002, 830, 500)
	bs.NPCs[9002].X = 830
	if !c.executeActorSkill(room, 101, 10000062, 1, 0, 850, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E vs shielded enemy + monster to succeed")
	}
	if bs.States[101].MP != 25 { // monster 9002 took HP loss (+25), shielded 202 took 0 HP loss (+0)!
		t.Fatalf("expected +25 Rage from monster 9002 only (shielded 202=0), got MP=%d", bs.States[101].MP)
	}
	if _, ok := bs.States[202].ActiveBuffs[8190214]; !ok {
		t.Fatalf("expected shielded enemy 202 to still receive E slow 8190214")
	}
	if _, ok := bs.NPCs[9002].ActiveBuffs[8190214]; !ok {
		t.Fatalf("expected monster NPC 9002 to receive 8190214 via AllowNPCTarget=true")
	}

	// 3. R land buffs ally NPC 9001 (8190422) & slows enemy NPC 9002 (8190423), while hard CC during E dash stops RoomManager motion (MoveType=5).
	tR := time.Now().UnixMilli()
	bs.ClearSlotCooldown(101, 10)
	if !c.executeActorSkill(room, 101, 10000062, 10, 0, 900, 500, tR) {
		t.Fatalf("expected R cast to succeed")
	}
	landRes := beh.OnTick(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000062), Bounds: bs.MapBounds, NPCs: bs.GetNPCSnapshots(),
	}, tR+520)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, landRes)
	if _, ok := bs.NPCs[9001].ActiveBuffs[8190422]; !ok {
		t.Fatalf("expected ally NPC 9001 to gain R aura 8190422")
	}
	if _, ok := bs.NPCs[9002].ActiveBuffs[8190423]; !ok {
		t.Fatalf("expected enemy NPC 9002 to receive R aura slow 8190423")
	}

	// Cast E to dash toward (900, 500), then strip 8190215 and trigger hard CC stun (8190222) at mid-dash -> RoomManager must stop moving!
	bs.ClearSlotCooldown(101, 1)
	if !c.executeActorSkill(room, 101, 10000062, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E dash cast to succeed")
	}
	delete(bs.States[101].ActiveBuffs, 8190215)
	c.dispatchActionResult(room, 101, 10000062, dispatchNonSkillSlot, beh.(game.ControlBehavior).OnControl(&game.ActorContext{
		RoomID: room.ID, ActorID: 101, TankID: 10000062, Camp: 1, PosX: 700, PosY: 500, Bounds: bs.MapBounds,
	}, 202, 8190222))
	laterX, _ := roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli()+500)
	if laterX != 700 {
		t.Fatalf("expected interrupted dash to halt RoomManager position at 700 via MoveType=5, got %d", laterX)
	}

	// 4. Ranged 819010 vs monster/lane_creep NPC through real bs.TickAt emits NonTankMonster=true (+5 Rage + 10% PreHP true dmg + 8190113), while map crate NPC does not.
	clear(bs.Bullets)
	bs.ClearSlotCooldown(101, 0)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 1800, 500)
	bs.NPCs[9002].X = 700
	bs.NPCs[9002].Y = 500
	bs.NPCs[9002].HP = 1000
	bs.NPCs[9002].MaxHP = 1000
	bs.NPCs[9002].Alive = true
	bs.SetMemberMP(101, 0, 200, 0, 0)
	tBasicNPC := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000062, 0, 0, 700, 500, tBasicNPC) {
		t.Fatalf("expected 819010 basic shot at lane_creep 9002 to succeed")
	}
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 1800, Y: 500},
	}
	sawMonsterHit := false
	for dt := int64(20); dt <= 800; dt += 20 {
		tr := bs.TickAt(tBasicNPC+dt, positions)
		for _, bh := range tr.BulletHits {
			if bh.TargetID == 9002 {
				sawMonsterHit = true
				if !bh.NonTankTarget || !bh.NonTankMonster {
					t.Fatalf("expected EmitNPCBulletHit 819010 vs lane_creep 9002 to set NonTankTarget=true & NonTankMonster=true, got %+v", bh)
				}
				hpAfterPrimary := bs.NPCs[9002].HP
				c.dispatchActionResult(room, bh.AttackerID, 10000062, dispatchNonSkillSlot, beh.OnBulletHit(&game.ActorContext{
					ActorID:        101,
					TankID:         10000062,
					Camp:           1,
					TargetX:        bh.TargetX,
					TargetY:        bh.TargetY,
					ShieldBlocked:  bh.ShieldBlocked,
					TargetPreHP:    bh.PreHP,
					HPLoss:         bh.HPLoss,
					HasHPLoss:      true,
					NonTankTarget:  bh.NonTankTarget,
					NonTankMonster: bh.NonTankMonster,
				}, bh.Template, bh.TargetID))
				expectedPassive := bh.PreHP / 10 // 10% of 1000 PreHP = 100 true damage
				if gotExtra := hpAfterPrimary - bs.NPCs[9002].HP; gotExtra != expectedPassive {
					t.Fatalf("expected 819010 -> lane_creep 9002 to deal %d extra passive true dmg (10%% of PreHP=%d), got %d", expectedPassive, bh.PreHP, gotExtra)
				}
			}
		}
	}
	if !sawMonsterHit {
		t.Fatalf("expected bs.TickAt BulletHit on lane_creep 9002")
	}
	if bs.States[101].MP != 5 {
		t.Fatalf("expected +5 Rage from 819010 hitting lane_creep 9002, got MP=%d", bs.States[101].MP)
	}
	if _, ok := bs.NPCs[9002].ActiveBuffs[8190113]; !ok {
		t.Fatalf("expected 8190113 6s passive cooldown marker on monster 9002")
	}
}
