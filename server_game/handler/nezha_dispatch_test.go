package handler

import (
	"math"
	"testing"
	"time"

	"bangbang-server/game"
)

func setupNezhaDispatchRoom(t *testing.T) (*WSConn, *game.Room, *game.BattleState) {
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

	room := roomMgr.CreateRoom("nezha-test", 1, 1, 1, 0, 101, nil)
	for _, eid := range []uint32{202, 203} {
		roomMgr.AddMember(room.ID, eid, nil, 2)
		roomMgr.SetMemberTank(room.ID, eid, 10000019)
		roomMgr.InitMemberBehavior(room.ID, eid, 10000019)
	}
	roomMgr.SetMemberTank(room.ID, 101, 10000082)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000082)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	roomMgr.SetMemberPos(room.ID, 203, 950, 500)

	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.AddMember(101, 3050, 1, 10000082, 500, 500)
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.AddMember(202, 8000, 2, 10000019, 700, 500)
	bs.AddMember(203, 8000, 2, 10000019, 950, 500)
	bs.IntroUntil = 0
	now := time.Now().UnixMilli()
	bs.StartTime = now - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000082)
	nz := beh.(*game.NezhaBehavior)
	spawnRes := nz.OnSpawnResult(&game.ActorContext{ActorID: 101, TankID: 10000082, Camp: 1, PosX: 500, PosY: 500})
	c.dispatchActionResult(room, 101, 10000082, 0, spawnRes)
	return c, room, bs
}

func TestNezhaDispatch_E_ReturnRing_And_PassiveControl(t *testing.T) {
	c, room, bs := setupNezhaDispatchRoom(t)

	// Put Na Tra at 2050/3050 HP so missing HP = 1000; cast R once so slot 10 has 8000ms CD
	bs.SetHP(101, 2050)
	if !c.executeActorSkill(room, 101, 10000082, 10, 0, 700, 700, time.Now().UnixMilli()) {
		t.Fatalf("expected R cast")
	}
	now := time.Now().UnixMilli()
	cd10Before := bs.GetActiveCooldowns(101, now)[10] - now

	// Stun Na Tra from enemy 202 via dispatchActionResult -> triggers OnControl (10% missing HP = 100, -10% slot 10 CD)
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 400}},
	})
	if bs.States[101].HP != 2150 {
		t.Fatalf("expected OnControl to heal 10%% of 1000 missing HP (-> 2150), got %d", bs.States[101].HP)
	}
	now = time.Now().UnixMilli()
	cd10After := bs.GetActiveCooldowns(101, now)[10] - now
	if cd10Before-cd10After < 700 {
		t.Fatalf("expected OnControl to reduce slot 10 CD by ~800ms (before=%d, after=%d)", cd10Before, cd10After)
	}
	// Cleanse stun for next steps + verify 3s ICD blocks second OnControl heal
	bs.Cleanse(101, time.Now().UnixMilli())
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 400}},
	})
	if bs.States[101].HP != 2150 {
		t.Fatalf("expected OnControl 3s ICD to block second heal, got %d", bs.States[101].HP)
	}
	bs.Cleanse(101, time.Now().UnixMilli())

	// E1 (356201): wait past 50ms windup -> projectile hits FIRST target 202 (NOT piercing 203 at 950,500) -> return ring 356501 caught -> CD becomes <= 1500ms
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	c.roomMgr.SetMemberPos(room.ID, 203, 950, 500)
	hp202Before := bs.States[202].HP
	hp203Before := bs.States[203].HP
	if !c.executeActorSkill(room, 101, 10000082, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 cast")
	}
	// 50ms windup + 200px @ 800px/s = 250ms flight; Na Tra walks right to catch return ring faster
	time.Sleep(100 * time.Millisecond)
	c.processTick(room)
	time.Sleep(250 * time.Millisecond)
	c.processTick(room)

	if bs.States[202].HP >= hp202Before {
		t.Fatalf("expected E1 to hit and damage 202, HP stayed %d", bs.States[202].HP)
	}
	if bs.States[203].HP != hp203Before {
		t.Fatalf("expected E1 NOT to pierce through 202 to damage 203 (hp before=%d, after=%d)", hp203Before, bs.States[203].HP)
	}
	if !bs.HasBuffFromCaster(202, 356202, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 hit to apply 356202 slow to 202")
	}

	// Move Na Tra to 600,500 while return ring flies back; wait for catch (~700ms)
	c.roomMgr.SetMemberPos(room.ID, 101, 600, 500)
	c.applyMemberMove(room.ID, 101, 600, 500, 0, 5, time.Now().UnixMilli())
	for i := 0; i < 16; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
		if bs.HasBuffFromCaster(101, 356501, 101, time.Now().UnixMilli()) {
			break
		}
	}
	nowCatch := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(101, 356501, 101, nowCatch) {
		t.Fatalf("expected catching returning ring to apply 356501 buff")
	}
	if remCD := bs.GetActiveCooldowns(101, nowCatch)[1] - nowCatch; remCD > 1550 || remCD < 800 {
		t.Fatalf("expected ring catch to reset slot 1 CD to <=1500ms, got %dms", remCD)
	}

	// Use E2 dash along live path (from 600,500 to 840,500; dash pace=0.80 -> 576px/s -> 417ms total)
	dashStart := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000082, 1, 0, 900, 500, dashStart) {
		t.Fatalf("expected E2 dash cast while 356205 window open")
	}
	mxMid, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, dashStart+200)
	if mxMid <= 600 || mxMid >= 840 {
		t.Fatalf("expected live GetMemberPosAt mid-dash between 600 and 840, got X=%d", mxMid)
	}
	mxEnd, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, dashStart+450)
	if mxEnd != 840 {
		t.Fatalf("expected E2 240px dash from 600 to 840 after completion, got X=%d", mxEnd)
	}
}

func TestNezhaDispatch_Space_WindupCC_DynamicMaxHP_And_RSprings(t *testing.T) {
	c, room, bs := setupNezhaDispatchRoom(t)

	// 1) Space windup (100ms) interrupted by stun -> no vanish/form, 30s CD applied
	if !c.executeActorSkill(room, 101, 10000082, 2, 0, 750, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space cast")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 300}, 202, time.Now().UnixMilli())
	time.Sleep(150 * time.Millisecond)
	if bs.HasActiveEffect(101, 56, time.Now().UnixMilli()) {
		t.Fatalf("expected stunned Space windup NOT to enter vanish")
	}
	if cd2 := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2] - time.Now().UnixMilli(); cd2 < 20000 {
		t.Fatalf("expected interrupted Space windup to trigger 30s CD, got %d", cd2)
	}
	bs.ClearSlotCooldown(101, 2)
	bs.Cleanse(101, time.Now().UnixMilli())
	time.Sleep(250 * time.Millisecond)

	// 2) Full Space cast hitting 2 enemies (202 at 700,500; 203 at 820,500) around landing (760,500)
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.applyMemberMove(room.ID, 101, 500, 500, 0, 5, time.Now().UnixMilli())
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	c.roomMgr.SetMemberPos(room.ID, 203, 820, 500)
	bs.SetHP(101, 2050) // missing = 1000
	hp202Pre := bs.States[202].HP
	hp203Pre := bs.States[203].HP

	if !c.executeActorSkill(room, 101, 10000082, 2, 0, 760, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected clean Space cast")
	}
	time.Sleep(180 * time.Millisecond)
	nowVan := time.Now().UnixMilli()
	if !bs.HasActiveEffect(101, 56, nowVan) || !bs.IsTargetUntargetable(101, nowVan) {
		t.Fatalf("expected Space vanish (356302 Effect 56) to make Na Tra untargetable")
	}
	if bs.States[101].HP != 2450 { // +40% of 1000 missing = +400 -> 2450
		t.Fatalf("expected Space vanish heal 40%% missing HP (-> 2450), got %d", bs.States[101].HP)
	}

	// Wait past landing (t=1100ms)
	time.Sleep(1020 * time.Millisecond)
	if bs.States[202].HP >= hp202Pre || bs.States[203].HP >= hp203Pre {
		t.Fatalf("expected Space landing smash to damage both 202 and 203, pre=(%d,%d) post=(%d,%d)", hp202Pre, hp203Pre, bs.States[202].HP, bs.States[203].HP)
	}
	// Dynamic MaxHP: 3050 * (1 + 0.20 + 0.10*2) = 4270; 356311 CritState must NOT silence!
	wantMax := int32(math.Round(3050 * 1.40))
	if bs.States[101].MaxHP != wantMax {
		t.Fatalf("expected form MaxHP=%d (+40%% for 2 hits), got %d", wantMax, bs.States[101].MaxHP)
	}
	if bs.IsSilenced(101, time.Now().UnixMilli()) {
		t.Fatalf("expected form 356311 NOT to silence Na Tra")
	}
	// Cannot re-cast Space while in form
	if c.executeActorSkill(room, 101, 10000082, 2, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space re-cast blocked while in Three-Head Six-Arms form")
	}

	// 3) R (356411) fires 600px/s projectile -> hits 202 -> roots 202 and spreads after 1000ms to nearby 203 (<=144px live pos)
	c.roomMgr.SetMemberPos(room.ID, 101, 560, 500)
	c.applyMemberMove(room.ID, 101, 560, 500, 0, 5, time.Now().UnixMilli())
	c.roomMgr.SetMemberPos(room.ID, 202, 740, 500)
	c.roomMgr.SetMemberPos(room.ID, 203, 740, 690) // outside R projectile & >144px away; moves <=144px of 202 before 1000ms spread
	if !c.executeActorSkill(room, 101, 10000082, 10, 0, 740, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected R cast in form")
	}
	for i := 0; i < 12; i++ {
		time.Sleep(50 * time.Millisecond)
		c.processTick(room)
		if bs.HasBuffFromCaster(202, 356402, 101, time.Now().UnixMilli()) {
			break
		}
	}
	if !bs.HasBuffFromCaster(202, 356402, 101, time.Now().UnixMilli()) || !bs.HasBuffFromCaster(202, 356403, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected R projectile hit to root 202 (356402) and mark immune (356403)")
	}
	if bs.HasBuffFromCaster(203, 356402, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 203 at (740,690) NOT to be hit directly by R projectile")
	}
	// Move 203 to (740, 620) — 120px from 202 (<=144px) right before 1000ms spread
	c.roomMgr.SetMemberPos(room.ID, 203, 740, 620)
	time.Sleep(1100 * time.Millisecond)
	if !bs.HasBuffFromCaster(203, 356402, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 1000ms R spread to root nearby enemy 203 within 144px of live 202 pos")
	}

	// 4) E1 while enemy 202 immune -> STILL emits BulletHit and spawns 356501 return ring; E1 opens E2 -> OnControl keeps E2 castable!
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.applyMemberMove(room.ID, 101, 500, 500, 0, 5, time.Now().UnixMilli())
	c.roomMgr.SetMemberPos(room.ID, 202, 700, 500)
	// First end Space form cleanly by death & respawn so we test clean E1+E2+OnControl flow
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000082).(*game.NezhaBehavior)
	kRes := beh.OnTakeDamage(&game.ActorContext{ActorID: 101, Killed: true}, 202, 5000, true)
	c.dispatchActionResult(room, 101, 10000082, 255, kRes)
	if bs.States[101].MaxHP != 3050 {
		t.Fatalf("expected death cleanup to restore BaseMaxHP=3050, got %d", bs.States[101].MaxHP)
	}
	if cd2 := bs.GetActiveCooldowns(101, time.Now().UnixMilli())[2] - time.Now().UnixMilli(); cd2 < 20000 {
		t.Fatalf("expected death cleanup mid-form to start Space 30s CD, got %d", cd2)
	}

	// Respawn 101 cleanly and test: (a) E1 hitting damage-immune 202 still returns 356501; (b) OnControl during E2 window keeps E2 castable!
	bs.ClearSlotCooldown(101, 1)
	bs.ClearSlotCooldown(101, 2)
	beh.OnSpawn(&game.ActorContext{ActorID: 101, TankID: 10000082, Camp: 1, PosX: 500, PosY: 500})
	bs.SetDamageImmune(202, 1000, time.Now().UnixMilli())
	if !c.executeActorSkill(room, 101, 10000082, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 cast against immune enemy")
	}
	// Stun 101 at t=20ms? Wait past 50ms windup first so E1 fires, then apply enemy stun during E2 window -> OnControl reduces CD ServerOnly while E2 still works!
	time.Sleep(80 * time.Millisecond)
	c.dispatchActionResult(room, 202, 10000019, 1, game.ActionResult{
		Buffs: []game.BuffEvent{{TargetID: 101, TemplateID: 373421, Stacks: 1, DurationMS: 300}},
	})
	bs.Cleanse(101, time.Now().UnixMilli())
	time.Sleep(280 * time.Millisecond)
	c.processTick(room)
	for i := 0; i < 20; i++ {
		time.Sleep(60 * time.Millisecond)
		c.processTick(room)
		if bs.HasBuffFromCaster(101, 356501, 101, time.Now().UnixMilli()) {
			break
		}
	}
	if !bs.HasBuffFromCaster(101, 356501, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected E1 hitting damage-immune player to still return 356501 ring")
	}
	// E2 must STILL be castable with BypassCooldown even after OnControl triggered during E2 window
	if !c.executeActorSkill(room, 101, 10000082, 1, 0, 900, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected E2 dash to remain castable after OnControl during E2 window")
	}
}
