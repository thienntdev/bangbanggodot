package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func setupLacLongQuanDispatchHarness(t *testing.T) (*WSConn, *game.RoomManager, *game.Room, *game.BattleState, *game.LacLongQuanBehavior) {
	t.Helper()
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test-llq",
	}

	r := roomMgr.CreateRoom("LLQ Dispatch", 1, 1, 1, 0, 101, nil)
	r.MapID = 12
	roomMgr.AddMember(r.ID, 201, nil, 2)
	roomMgr.SetMemberTank(r.ID, 101, 10000094)
	roomMgr.SetMemberTank(r.ID, 201, 10000019)
	roomMgr.InitMemberBehavior(r.ID, 101, 10000094)
	roomMgr.InitMemberBehavior(r.ID, 201, 10000019)
	roomMgr.SetMemberPos(r.ID, 101, 500, 500)
	roomMgr.SetMemberPos(r.ID, 201, 600, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 3439, 1, 10000094, 500, 500)
	bs.AddMember(201, 5000, 2, 10000019, 600, 500)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 1500}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	r.Battle = bs

	beh := roomMgr.GetMemberBehavior(r.ID, 101, 10000094).(*game.LacLongQuanBehavior)
	spCtx := &game.ActorContext{
		RoomID:  r.ID,
		ActorID: 101,
		TankID:  10000094,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  game.GetTankConfig(10000094),
		Bounds:  bs.MapBounds,
	}
	beh.OnSpawn(spCtx)
	spRes := beh.OnSpawnResult(spCtx)
	c.dispatchActionResult(r, 101, 10000094, 0, spRes)

	return c, roomMgr, r, bs, beh
}

func TestLacLongQuanDispatchShieldsAndPassiveBreak(t *testing.T) {
	c, rm, r, bs, _ := setupLacLongQuanDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Verify 387101 passive shield installed in BattleState (516)
	if st := bs.GetMemberState(101); st == nil || st.Shield != 516 {
		t.Fatalf("expected passive shield 516 on spawn, got %+v", st)
	}

	// Cast R (387401) against enemy 201 within 192px -> damages 201 via real BattleState + adds independent 387405 (total 1032)
	hp201Before := bs.GetMemberState(201).HP
	if !c.executeActorSkill(r, 101, 10000094, 10, 0, 500, 500, now) {
		t.Fatal("expected R cast to succeed with enemy 201 at 100px")
	}
	if hp201After := bs.GetMemberState(201).HP; hp201After >= hp201Before {
		t.Fatalf("expected R 2.04x AOE to reduce enemy 201 HP from %d, got %d", hp201Before, hp201After)
	}
	if sh := bs.GetMemberState(101).Shield; sh != 1032 {
		t.Fatalf("expected dual shield total 1032 after R, got %d", sh)
	}

	// Hit LLQ for 642 true damage (6.0 * 107) -> breaks 387405 (516) AND takes 126 off 387101 (leaves 390).
	// Passive 387101 did NOT break -> enemy 201 HP should NOT drop further!
	hp201Mid := bs.GetMemberState(201).HP
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	}
	tick1, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, School: "true", DamageMult: 6.0,
	}, positions, time.Now().UnixMilli())
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tick1)
	if bs.GetMemberState(201).HP != hp201Mid {
		t.Fatalf("breaking only R shield 387405 must NOT trigger passive 387101 explosion! HP before=%d after=%d", hp201Mid, bs.GetMemberState(201).HP)
	}
	if sh := bs.GetMemberState(101).Shield; sh != 390 {
		t.Fatalf("expected 390 passive shield left after 642 dmg hit 1032, got %d", sh)
	}

	// Next hit 428 true damage (4.0 * 107) -> breaks 387101 -> passive 2.31x explosion hits enemy 201 inside 192px & slows!
	tick2, _ := bs.ApplyAreaHit(201, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, School: "true", DamageMult: 4.0,
	}, positions, time.Now().UnixMilli())
	c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tick2)
	if bs.GetMemberState(201).HP >= hp201Mid {
		t.Fatalf("expected breaking passive shield 387101 to explode for 2.31x against 201! HP stayed %d", bs.GetMemberState(201).HP)
	}
	if !bs.HasBuffFromCaster(201, 387105, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected passive shield break slow 387105 active on 201")
	}
}

func TestLacLongQuanDispatchWaterFormAndEnhancedWave(t *testing.T) {
	c, rm, r, bs, _ := setupLacLongQuanDispatchHarness(t)
	rm.AddMember(r.ID, 202, nil, 2)
	rm.SetMemberTank(r.ID, 202, 10000019)
	rm.InitMemberBehavior(r.ID, 202, 10000019)
	rm.SetMemberPos(r.ID, 202, 680, 500)
	bs.AddMember(202, 5000, 2, 10000019, 680, 500)

	// Reduce LLQ HP to verify 5% missing HP heal
	bs.States[101].HP = 1439
	now := time.Now().UnixMilli()

	// Cast Space 1 -> enter Water Form
	if !c.executeActorSkill(r, 101, 10000094, 2, 0, 500, 500, now) {
		t.Fatal("expected Space 1 to succeed")
	}
	if !bs.HasBuffFromCaster(101, 387301, 101, now) || !bs.IsSlotOnCooldown(101, 2, now) {
		t.Fatalf("expected 387301 form buff and server CD active on slot 2")
	}

	// Fire 4 water basic bullets advancing bullet StartTime to simulate flight contact -> splash hits BOTH 201 and 202 ONCE per shot
	positions := map[uint32]*game.MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
		202: {X: 680, Y: 500},
	}
	for i := 0; i < 4; i++ {
		shotNow := time.Now().UnixMilli()
		if !c.executeActorSkill(r, 101, 10000094, 0, 0, 600, 500, shotNow) {
			t.Fatalf("water shot %d rejected", i+1)
		}
		// Advance active bullets by 150ms so 960*0.85=816px/s travels > 100px past enemy 201
		for _, b := range bs.Bullets {
			b.StartTime -= 150
		}
		hp201Pre := bs.States[201].HP
		hp202Pre := bs.States[202].HP
		tick := bs.Tick(positions)
		c.broadcastTickResult(r, bs, rm.GetMembers(r.ID), tick)
		loss201 := hp201Pre - bs.States[201].HP
		loss202 := hp202Pre - bs.States[202].HP
		if loss201 <= 0 || loss202 <= 0 || loss201 != loss202 {
			t.Fatalf("shot %d expected equal single 1.5x splash loss on 201 and 202, got loss201=%d loss202=%d", i+1, loss201, loss202)
		}
		if !bs.HasBuffFromCaster(201, 387312, 101, time.Now().UnixMilli()) {
			t.Fatalf("shot %d: primary target 201 must receive 387312 slow!", i+1)
		}
		// Clear slot 0 cooldown between shots cleanly
		bs.ClearSlotCooldown(101, 0)
	}
	if bs.States[101].HP <= 1439 {
		t.Fatalf("expected water basic hits to heal LLQ, got HP=%d", bs.States[101].HP)
	}

	// Cast Space 2 enhanced (387331) -> wave 1 (3.68x at +1000ms) & wave 2 (2.16x + 387339 stun at +2000ms)
	hp201PreWave := bs.States[201].HP
	if !c.executeActorSkill(r, 101, 10000094, 2, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Space 2 enhanced wave cast to succeed (must bypass Space 1 server CD)")
	}
	deadline := time.Now().Add(2600 * time.Millisecond)
	for time.Now().Before(deadline) {
		if bs.HasBuffFromCaster(201, 387339, 101, time.Now().UnixMilli()) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if bs.States[201].HP >= hp201PreWave {
		t.Fatalf("expected enhanced Space 2 waves to deal heavy damage to 201, HP=%d -> %d", hp201PreWave, bs.States[201].HP)
	}
	if !bs.HasBuffFromCaster(201, 387339, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected enhanced wave 2 stun 387339 on enemy 201")
	}
}

func TestLacLongQuanDispatchEDashPushAndCCInterrupt(t *testing.T) {
	c, rm, r, bs, _ := setupLacLongQuanDispatchHarness(t)
	rm.SetMemberPos(r.ID, 201, 560, 500)
	hp201Before := bs.GetMemberState(201).HP

	now := time.Now().UnixMilli()
	if !c.executeActorSkill(r, 101, 10000094, 1, 0, 700, 500, now) {
		t.Fatal("expected E1 cast to succeed")
	}

	// Wait ~180ms for 20ms dash steps to sweep & push enemy 201 via live GetMemberPosAt
	time.Sleep(180 * time.Millisecond)
	midX, _ := rm.GetMemberPosAt(r.ID, 101, time.Now().UnixMilli())
	if midX <= 500 {
		t.Fatalf("expected LLQ live GetMemberPosAt X > 500 during E1 dash, got %d", midX)
	}
	exAfter, _ := rm.GetMemberPosAt(r.ID, 201, time.Now().UnixMilli())
	if exAfter <= 560 {
		t.Fatalf("expected enemy 201 to be pushed along cast direction from X=560, got X=%d", exAfter)
	}

	// Apply hard CC (301411 stun) mid-dash -> remaining 20ms step stops dash & prevents 168px end burst
	ccNow := time.Now().UnixMilli()
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, Stacks: 1, DurationMS: 1000}, 201, ccNow)
	if !bs.HasHardControl(101, ccNow+10) {
		t.Fatalf("expected HasHardControl=true after enemy stun 301411")
	}
	time.Sleep(150 * time.Millisecond)
	if bs.States[201].HP != hp201Before {
		t.Fatalf("CC interrupt mid-dash must cancel E1 168px end burst! HP changed %d -> %d", hp201Before, bs.States[201].HP)
	}
}

func TestLacLongQuanDispatchSingleCDRAndSlotOnCDGuard(t *testing.T) {
	c, _, r, bs, beh := setupLacLongQuanDispatchHarness(t)
	now := time.Now().UnixMilli()

	// Grant 20% CDR build bonus and verify server cooldowns are NOT double-scaled (0.8^2 = 0.64)
	bs.States[101].BonusCDRPct = 0.20

	// Cast R (6000ms * 0.8 = 4800ms, NOT 3840ms)
	if !c.executeActorSkill(r, 101, 10000094, 10, 0, 500, 500, now) {
		t.Fatal("expected R cast to succeed")
	}
	checkNow := time.Now().UnixMilli()
	cds := bs.GetActiveCooldowns(101, checkNow)
	rRem := cds[10] - checkNow
	if rRem < 4700 || rRem > 4850 {
		t.Fatalf("expected single-CDR 4800ms cooldown on R (not double-scaled 3840ms), got %dms (cds=%+v)", rRem, cds)
	}

	// Subsequent R press while on CD must be rejected by executeActorSkill AND not re-apply shield/DMG
	hp201 := bs.States[201].HP
	if c.executeActorSkill(r, 101, 10000094, 10, 0, 500, 500, now+100) {
		t.Fatal("expected R recast while on CD to fail")
	}
	if bs.States[201].HP != hp201 {
		t.Fatalf("rejected R recast must not deal damage")
	}

	// Cast E1 (8000ms * 0.8 = 6400ms, NOT 5120ms)
	if !c.executeActorSkill(r, 101, 10000094, 1, 0, 700, 500, now) {
		t.Fatal("expected E1 cast to succeed")
	}
	checkENow := time.Now().UnixMilli()
	cdsE := bs.GetActiveCooldowns(101, checkENow)
	eRem := cdsE[1] - checkENow
	if eRem < 6300 || eRem > 6450 {
		t.Fatalf("expected single-CDR 6400ms cooldown on E1 (not double-scaled 5120ms), got %dms (cds=%+v)", eRem, cdsE)
	}

	// Verify attempting E1 while on CD AFTER dash+window expire leaves behavior clean (no E2/dash leak)
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000094, Camp: 1, PosX: 500, PosY: 500})
	bs.SetSlotCooldownExact(101, 2, 10000, time.Now().UnixMilli())
	if c.executeActorSkill(r, 101, 10000094, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatal("expected Space1 while on CD to be rejected")
	}
	// Attempting Space2 after rejected Space1 must ALSO fail (no phantom inForm leak!)
	if c.executeActorSkill(r, 101, 10000094, 2, 0, 620, 500, time.Now().UnixMilli()+10) {
		t.Fatal("rejected Space1 must not leak inForm to enable Space2")
	}

	// Base Mode (ModeType=1, BattleLevel=10): verify level CdrRate applies consistently to Cooldowns & EffectiveCDRPct
	bs.ModeType = 1
	bs.States[101].BonusCDRPct = 0
	bs.States[101].BattleLevel = 10
	lvlCDR := bs.GetEffectiveCDRPct(101)
	if lvlCDR <= 0 {
		t.Fatalf("expected positive Base Mode BattleLevel 10 CdrRate, got %v", lvlCDR)
	}
	bs.ClearSlotCooldown(101, 1)
	baseNow := time.Now().UnixMilli()
	if !c.executeActorSkill(r, 101, 10000094, 1, 0, 700, 500, baseNow) {
		t.Fatal("expected E1 in Base Mode lv10 to succeed")
	}
	baseCheck := time.Now().UnixMilli()
	baseRem := bs.GetActiveCooldowns(101, baseCheck)[1] - baseCheck
	wantBaseRem := int64(8000.0 * (1.0 - lvlCDR))
	if baseRem < wantBaseRem-60 || baseRem > wantBaseRem+60 {
		t.Fatalf("expected Base Mode lv10 E1 CD ~%dms (CDR=%.3f), got %dms", wantBaseRem, lvlCDR, baseRem)
	}
}
