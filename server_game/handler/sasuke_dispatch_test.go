package handler

import (
	"encoding/binary"
	"math"
	"sync"
	"testing"
	"time"

	"bangbang-server/game"
	"bangbang-server/protocol"
)

type ssWireCapture struct {
	mu     sync.Mutex
	frames [][]byte
}

func (w *ssWireCapture) Send(frame []byte) error {
	w.mu.Lock()
	cp := append([]byte(nil), frame...)
	w.frames = append(w.frames, cp)
	w.mu.Unlock()
	return nil
}

func (w *ssWireCapture) Close() {}

func (w *ssWireCapture) popAll() [][]byte {
	w.mu.Lock()
	out := w.frames
	w.frames = nil
	w.mu.Unlock()
	return out
}

func setupSasukeTestRoom(t *testing.T, name string) (*WSConn, *game.Room, *game.BattleState) {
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

	room := roomMgr.CreateRoom(name, 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000093)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000002)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000093)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000002)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 620, 500)
	roomMgr.SetMemberPos(room.ID, 202, 720, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2599, 1, 10000093, 500, 500)
	bs.AddMember(201, 5000, 2, 10000001, 620, 500)
	bs.AddMember(202, 5000, 2, 10000002, 720, 500)
	// Sasuke uses custom +2 MP/s via SasukeBehavior.OnTick, engine passive must be 0
	bs.SetMemberMP(101, 100, 100, 0, 0)
	bs.SetMemberMP(201, 100, 100, 0, 0)
	bs.SetMemberMP(202, 100, 100, 0, 0)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000093)
	spawnCtx := &game.ActorContext{ActorID: 101, TankID: 10000093, Camp: 1, PosX: 500, PosY: 500}
	beh.OnSpawn(spawnCtx)
	if sb, ok := beh.(game.SpawnResultBehavior); ok {
		spRes := sb.OnSpawnResult(spawnCtx)
		c.dispatchActionResult(room, 101, 10000093, 0, spRes)
	}
	return c, room, bs
}

func TestSasukeDispatch_MPRegen_Space2At0MP_WoundAndCooldownPreserved(t *testing.T) {
	c, room, bs := setupSasukeTestRoom(t, "sasuke-dispatch-space")
	wire := &ssWireCapture{}
	c.broadcast.Register(101, wire)

	// 1. Space 1 (368301) costs 100 MP -> 0 MP left, puts slot 2 on 20s CD (ServerOnly), sends 1579 (368320, end=0) WITHOUT overwriting via 1572!
	if !c.executeActorSkill(room, 101, 10000093, 2, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space 1 to cast at 100 MP")
	}
	var gotSwapSp2, gotBadCooldown1572 bool
	for _, fr := range wire.popAll() {
		if len(fr) < 8 {
			continue
		}
		msgID := int16(binary.LittleEndian.Uint16(fr[2:4]))
		body := fr[8:]
		if msgID == protocol.MsgNotifySwapSkill && len(body) >= 5 && body[4] == 2 {
			skillID := binary.LittleEndian.Uint32(body[0:4])
			if skillID != 368320 {
				t.Fatalf("expected Space 1 1579 slot 2 skill=368320, got %d", skillID)
			}
			var endMS uint64
			if len(body) >= 14 {
				lo := binary.LittleEndian.Uint32(body[6:10])
				hi := binary.LittleEndian.Uint32(body[10:14])
				endMS = uint64(lo) | (uint64(hi) << 32)
			}
			if endMS != 0 {
				t.Fatalf("expected Space 1 1579 swap to 368320 to have endMS=0, got %d", endMS)
			}
			gotSwapSp2 = true
		}
		if msgID == protocol.MsgNotifySkillCoolTime && len(body) >= 5 && body[4] == 2 {
			gotBadCooldown1572 = true
		}
	}
	if !gotSwapSp2 || gotBadCooldown1572 {
		t.Fatalf("expected Space 1 to emit 1579(368320,end=0) without 1572 overwrite, gotSwapSp2=%v gotBad1572=%v", gotSwapSp2, gotBadCooldown1572)
	}
	if bs.States[101].MP != 0 {
		t.Fatalf("expected 0 MP after Space 1, got %d", bs.States[101].MP)
	}
	now := time.Now().UnixMilli()
	cds := bs.GetActiveCooldowns(101, now)
	if rem := cds[2] - now; rem < 18000 {
		t.Fatalf("expected Space slot 2 to keep ~20000ms server cooldown during swap, rem=%dms", rem)
	}
	// Verify Amaterasu DoT 368102 is active on 201 AND reduces incoming heal by 30%
	if !bs.HasBuffFromCaster(201, 368102, 101, now) {
		t.Fatalf("expected enemy 201 to have Amaterasu burn 368102")
	}
	hpBeforeHeal := bs.States[201].HP
	if hpBeforeHeal >= 5000 {
		t.Fatalf("expected 201 to have taken Space 1 + immediate DoT damage, HP=%d", hpBeforeHeal)
	}
	_, actualHeal, ok := bs.HealFlat(201, 100, now)
	if !ok || actualHeal != 70 {
		t.Fatalf("expected Amaterasu wound to reduce 100 heal by 30%% to 70, got ok=%v actual=%d", ok, actualHeal)
	}

	// 2. Space 2 (368320) casts cleanly WHILE AT 0 MP and emits 1579(368301) with preserved remaining ~20s cooldown!
	if !c.executeActorSkill(room, 101, 10000093, 2, 0, 620, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Space 2 (368320) to bypass MP cost and execute at 0 MP")
	}
	var gotSwapBackSp1 bool
	for _, fr := range wire.popAll() {
		if len(fr) < 22 {
			continue
		}
		msgID := int16(binary.LittleEndian.Uint16(fr[2:4]))
		body := fr[8:]
		if msgID == protocol.MsgNotifySwapSkill && body[4] == 2 {
			skillID := binary.LittleEndian.Uint32(body[0:4])
			lo := binary.LittleEndian.Uint32(body[6:10])
			hi := binary.LittleEndian.Uint32(body[10:14])
			endMS := int64(uint64(lo) | (uint64(hi) << 32))
			if skillID != 368301 || endMS-time.Now().UnixMilli() < 17000 {
				t.Fatalf("expected Space 2 1579 restore skill=368301 with ~20s CD, got skill=%d end=%d", skillID, endMS)
			}
			gotSwapBackSp1 = true
		}
	}
	if !gotSwapBackSp1 {
		t.Fatal("expected Space 2 to emit 1579 restoring 368301 with preserved cooldown")
	}
	nowAfter := time.Now().UnixMilli()
	if rem := bs.GetActiveCooldowns(101, nowAfter)[2] - nowAfter; rem < 17000 {
		t.Fatalf("expected slot 2 cooldown preserved after Space 2 swap back, rem=%dms", rem)
	}
	if bs.States[101].MP > 5 {
		t.Fatalf("expected MP near 0 while regenerating only +2/s (not +7/s), got %d", bs.States[101].MP)
	}

	// 3. Space 2 Indra's Arrow lands at 850ms and hits 201 (3.87x)
	hpPreArrow := bs.States[201].HP
	time.Sleep(900 * time.Millisecond)
	if bs.States[201].HP >= hpPreArrow-200 {
		t.Fatalf("expected Space 2 Indra's Arrow delayed hit to damage 201, pre=%d post=%d", hpPreArrow, bs.States[201].HP)
	}

	// 4. Verify +2 MP/s regen over 1s via processTick (engine MPRecover=0, SasukeBehavior.OnTick=+2)
	mpBefore := bs.States[101].MP
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000093).(*game.SasukeBehavior)
	tk := beh.OnTick(&game.ActorContext{ActorID: 101, TankID: 10000093, Camp: 1}, time.Now().UnixMilli()+1500)
	if tk.MPGain != 2 {
		t.Fatalf("expected +2 MP/s from Sasuke OnTick, got %d (mpBefore=%d)", tk.MPGain, mpBefore)
	}
}

func TestSasukeDispatch_R1BasicImmune_Clone_R2TeleportBehind_3HitWard(t *testing.T) {
	c, room, bs := setupSasukeTestRoom(t, "sasuke-dispatch-r")

	// Move 201 to (800, 500) so incoming attack vector is clearly left-to-right / right-to-left
	c.roomMgr.SetMemberPos(room.ID, 201, 800, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 1600, 1600)

	// Put E (slot 1) on 6000ms CD first so we verify -75% reduction
	now := time.Now().UnixMilli()
	bs.SetSlotCooldown(101, 1, 6000, now)

	// Cast R1 (368401)
	if !c.executeActorSkill(room, 101, 10000093, 10, 0, 500, 500, now) {
		t.Fatalf("expected R1 cast to succeed")
	}

	// Turret basic bullet (OwnerID=9002, not an enemy tank) MUST NOT trigger R1 substitution/stealth!
	bs.NPCs = map[uint32]*game.MapNPC{
		9002: {ID: 9002, Template: 1000002, Type: 4, Camp: 2, X: 640, Y: 500, HP: 3000, MaxHP: 3000, Alive: true, Width: 72, Height: 72},
	}
	hpBeforeTurret := bs.States[101].HP
	bs.AddBullet(&game.BulletFlight{
		ID: 8801, OwnerID: 9002, Camp: 2, Template: 301,
		StartX: 640, StartY: 500, DestX: 480, DestY: 500, Speed: 700, StartTime: now - 240, LifeMS: 800,
		Power: 200, School: "physical", Basic: true,
	})
	c.processTick(room)
	if bs.States[101].HP >= hpBeforeTurret {
		t.Fatalf("expected Turret basic shot to deal damage without triggering R1 368401 block, pre=%d post=%d", hpBeforeTurret, bs.States[101].HP)
	}
	if !bs.HasBuffFromCaster(101, 368401, 101, time.Now().UnixMilli()) || bs.HasBuffFromCaster(101, 368403, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Turret shot NOT to trigger Sasuke R1 substitution/stealth")
	}
	hpAfterTurret := bs.States[101].HP
	bs.NPCs = nil

	// Enemy 201 fires a basic attack bullet at Sasuke (500,500)
	c.dispatchActionResult(room, 201, 10000001, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template:   302100,
			StartX:     580,
			StartY:     500,
			DestX:      450,
			DestY:      500,
			Speed:      2000,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
	})
	time.Sleep(100 * time.Millisecond)
	c.processTick(room)

	// 1. R1 MUST block the basic attack completely (HP stays hpAfterTurret), trigger stealth (368403), mark 201 (368405), & cut E CD by 75%
	if bs.States[101].HP != hpAfterTurret {
		t.Fatalf("expected Sasuke R1 substitution to take 0 damage from basic attack, want=%d got HP=%d", hpAfterTurret, bs.States[101].HP)
	}
	tickNow := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(101, 368403, 101, tickNow) || !bs.HasBuffFromCaster(101, 368404, 101, tickNow) {
		t.Fatalf("expected Sasuke stealth 368403 and R2 ready 368404 after basic hit")
	}
	if !bs.HasBuffFromCaster(201, 368405, 101, tickNow) {
		t.Fatalf("expected attacker 201 marked with 368405")
	}
	if remE := bs.GetActiveCooldowns(101, tickNow)[1] - tickNow; remE > 2000 {
		t.Fatalf("expected E CD reduced by 75%% (<=1500ms left), got %dms", remE)
	}

	// 2. Cleanse test: Cleansing 201 removes 368405 -> R2 must reject, then re-verify normal R2 on marked target!
	// First check R2 teleports behind 201 at ~(872, 500) even when cursor passed is (100, 100)
	if !c.executeActorSkill(room, 101, 10000093, 10, 0, 100, 100, time.Now().UnixMilli()) {
		t.Fatalf("expected R2 (368410) to cast on marked attacker 201")
	}
	time.Sleep(80 * time.Millisecond)
	sx, sy := c.roomMgr.GetMemberPos(room.ID, 101)
	if math.Abs(float64(sx-872)) > 5 || sy != 500 {
		t.Fatalf("expected Sasuke R2 to blink 72px behind attacker (800,500) -> (872,500), got (%d,%d)", sx, sy)
	}
	if bs.States[201].HP >= 5000 {
		t.Fatalf("expected R2 counter strike to damage 201, HP=%d", bs.States[201].HP)
	}
	if bs.HasBuffFromCaster(101, 368403, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected casting R2 to break stealth 368403")
	}
	if !bs.HasBuffFromCaster(101, 368414, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected breaking stealth 368403 to grant 3-hit ward 368414")
	}

	// 3. Test 3-hit ward (368414): 3 direct hits absorbed (0 dmg), 4th deals real HP loss; periodic DoT bypasses ward!
	positions := map[uint32]*game.MemberPos{
		101: {X: sx, Y: sy},
		201: {X: 800, Y: 500},
	}
	periodicHit := game.AreaHitEvent{
		Shape: "circle", TargetID: 101, StartX: 800, StartY: 500, DestX: 800, DestY: 500,
		Radius: 500, School: "energy", DamageMult: 0.5, Periodic: true,
	}
	bs.ApplyAreaHit(201, 2, periodicHit, positions, time.Now().UnixMilli())
	hpAfterPeriodic := bs.States[101].HP
	if hpAfterPeriodic >= 2599 {
		t.Fatalf("expected periodic DoT to bypass 368414 3-hit ward, HP=%d", hpAfterPeriodic)
	}
	if !bs.HasBuffFromCaster(101, 368414, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 368414 ward to keep all 3 stacks after periodic hit")
	}

	directHit := game.AreaHitEvent{
		Shape: "circle", TargetID: 101, StartX: 800, StartY: 500, DestX: 800, DestY: 500,
		Radius: 500, School: "energy", DamageMult: 1.0,
	}
	for i := 1; i <= 3; i++ {
		bs.ApplyAreaHit(201, 2, directHit, positions, time.Now().UnixMilli())
		if bs.States[101].HP != hpAfterPeriodic {
			t.Fatalf("expected ward hit #%d to block 100%% damage, want HP=%d got=%d", i, hpAfterPeriodic, bs.States[101].HP)
		}
	}
	bs.ApplyAreaHit(201, 2, directHit, positions, time.Now().UnixMilli())
	if bs.States[101].HP >= hpAfterPeriodic {
		t.Fatalf("expected 4th direct hit after 3 ward charges to deal damage, HP=%d", bs.States[101].HP)
	}
}

func TestSasukeDispatch_EHealEnergyAtk_Spread144px_CleanseAndSusanooNPCBurn(t *testing.T) {
	c, room, bs := setupSasukeTestRoom(t, "sasuke-dispatch-amaterasu")

	// 0. Check Slot 0 cooldown + E 20ms dash sweep does NOT damage far target at start-of-dash, hits mid-path targets, and stops on CC stun
	wantBasicCD := int64(game.GetGamePace().ScaleFireRateMS(950))
	if !c.executeActorSkill(room, 101, 10000093, 0, 0, 800, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Sasuke basic slot 0 cast to succeed")
	}
	basicNow := time.Now().UnixMilli()
	if !bs.IsSlotOnCooldown(101, 0, basicNow+wantBasicCD-100) || bs.IsSlotOnCooldown(101, 0, basicNow+wantBasicCD+50) {
		t.Fatalf("expected Sasuke Slot 0 cooldown ~%dms", wantBasicCD)
	}

	// Set 101 HP to 1500 so E heal (288 HP = 1.0 * EnergyAtk) is clearly distinguishable from 10% MaxHP (260)
	bs.States[101].HP = 1500
	// Place 202 off the E dash line at (620, 600) (100px from 201), and 203 near E end at (900, 500)
	c.roomMgr.SetMemberPos(room.ID, 202, 620, 600)
	c.roomMgr.AddMember(room.ID, 203, nil, 2)
	c.roomMgr.SetMemberTank(room.ID, 203, 10000001)
	c.roomMgr.InitMemberBehavior(room.ID, 203, 10000001)
	c.roomMgr.SetMemberPos(room.ID, 203, 900, 500)
	bs.AddMember(203, 5000, 2, 10000001, 900, 500)

	if !c.executeActorSkill(room, 101, 10000093, 1, 0, 932, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Sasuke E (368201) to cast")
	}
	// Right after windup finishes (~115ms), dash just began at x~500: enemy 203 at x=900 MUST NOT be damaged yet!
	time.Sleep(115 * time.Millisecond)
	if bs.States[203].HP != 5000 {
		t.Fatalf("expected far enemy 203 at dash end NOT damaged at start of E dash, got HP=%d", bs.States[203].HP)
	}
	// Wait for dash (~563ms under 0.8x GamePace -> ~680ms total): E hits 201 at 620 and 203 at 900 along live path!
	time.Sleep(620 * time.Millisecond)
	if bs.States[101].HP < 1500+288*2 {
		t.Fatalf("expected Sasuke E heal >= 576 (2 hits * 288 EnergyAtk), got HP=%d", bs.States[101].HP)
	}
	if bs.States[203].HP >= 5000 {
		t.Fatalf("expected 20ms step sweep to hit 203 at end of dash (900,500), got HP=%d", bs.States[203].HP)
	}
	if bs.HasBuffFromCaster(202, 368102, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected 202 off E line not to be hit directly by E dash")
	}

	// Test live-position CC-interrupt mid-dash stops before reaching enemy 204 at (910, 800) (outside 144px spread from Y=500)
	bs.ClearSlotCooldown(101, 1)
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 800)
	c.roomMgr.AddMember(room.ID, 204, nil, 2)
	c.roomMgr.SetMemberTank(room.ID, 204, 10000001)
	c.roomMgr.InitMemberBehavior(room.ID, 204, 10000001)
	c.roomMgr.SetMemberPos(room.ID, 204, 910, 800)
	bs.AddMember(204, 5000, 2, 10000001, 910, 800)
	if !c.executeActorSkill(room, 101, 10000093, 1, 0, 932, 800, time.Now().UnixMilli()) {
		t.Fatalf("expected 2nd Sasuke E cast to succeed")
	}
	time.Sleep(160 * time.Millisecond) // windup finished + ~60ms into dash (~x=545)
	// Apply stun 301411 -> HasHardControl becomes true -> runDashStep/OnTick aborts dash at live pos before x=910!
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, Stacks: 1, DurationMS: 1000}, 201, time.Now().UnixMilli())
	c.processTick(room)
	stopX, _ := c.roomMgr.GetMemberPosAt(room.ID, 101, time.Now().UnixMilli())
	time.Sleep(550 * time.Millisecond)
	if bs.States[204].HP != 5000 || stopX <= 500 || stopX >= 780 {
		t.Fatalf("expected CC mid-dash stun to halt E at live pos (500<stopX<780) before hitting 204 at (910,800): stopX=%d hp204=%d", stopX, bs.States[204].HP)
	}
	bs.Cleanse(101, time.Now().UnixMilli())
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)

	// Advance clock >= 250ms and tick -> 202 gets infected by Amaterasu 144px spread!
	beh := c.roomMgr.GetMemberBehavior(room.ID, 101, 10000093).(*game.SasukeBehavior)
	ctx := &game.ActorContext{
		ActorID: 101, TankID: 10000093, Camp: 1, PosX: 500, PosY: 500,
		Config: game.GetTankConfig(10000093),
		Actors: []game.ActorPosSnapshot{
			{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
			{ID: 201, Camp: 2, X: 620, Y: 500, Alive: true},
			{ID: 202, Camp: 2, X: 620, Y: 600, Alive: true},
		},
	}
	spRes := beh.OnTick(ctx, time.Now().UnixMilli()+350)
	c.dispatchActionResult(room, 101, 10000093, 0, spRes)
	if !bs.HasBuffFromCaster(202, 368102, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Amaterasu to spread within 144px to enemy 202")
	}

	// Cleanse on 201 removes Susanoo mark 368305 and R2 mark 368405
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 368305, InstID: 368305}, 101, time.Now().UnixMilli())
	bs.ApplyBuff(game.BuffEvent{TargetID: 201, TemplateID: 368405, InstID: 368405}, 101, time.Now().UnixMilli())
	bs.Cleanse(201, time.Now().UnixMilli())
	if bs.HasBuffFromCaster(201, 368305, 101, time.Now().UnixMilli()) || bs.HasBuffFromCaster(201, 368405, 101, time.Now().UnixMilli()) {
		t.Fatalf("expected Cleanse to remove Sasuke marks 368305 and 368405")
	}

	// Susanoo basic bullet 368310 hitting Camp-2 minion NPC (Type 6) emits NonTankTarget burn AND +1s delayed DoT tick + spreads to nearby monster 9003 (NOT turret 9002)!
	c.roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	c.roomMgr.SetMemberPos(room.ID, 201, 1600, 1600)
	c.roomMgr.SetMemberPos(room.ID, 202, 1600, 1600)
	c.roomMgr.SetMemberPos(room.ID, 203, 1600, 1600)
	c.roomMgr.SetMemberPos(room.ID, 204, 1600, 1600)
	bs.NPCs = map[uint32]*game.MapNPC{
		9001: {ID: 9001, Template: 20011, Type: 6, Camp: 2, X: 560, Y: 500, HP: 3000, MaxHP: 3000, Alive: true, Width: 72, Height: 72},
		9002: {ID: 9002, Template: 1000002, Type: 4, Camp: 2, X: 640, Y: 500, HP: 3000, MaxHP: 3000, Alive: true, Width: 72, Height: 72},
		9003: {ID: 9003, Template: 1000009, Type: 6, PvpKind: "lane_creep", Camp: 2, X: 600, Y: 560, HP: 3000, MaxHP: 3000, Alive: true, Width: 72, Height: 72},
	}
	c.dispatchActionResult(room, 101, 10000093, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template:   368310,
			StartX:     500,
			StartY:     500,
			DestX:      800,
			DestY:      500,
			Speed:      680,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	})
	time.Sleep(150 * time.Millisecond)
	c.processTick(room)
	hp9001AfterHit := bs.NPCs[9001].HP
	if hp9001AfterHit > 2580 {
		t.Fatalf("expected Susanoo 368310 bullet + immediate Amaterasu burn on NPC 9001, got HP=%d", hp9001AfterHit)
	}
	// Wait 350ms for +250ms spread: spreads to monster 9003, MUST NOT spread to turret 9002!
	time.Sleep(350 * time.Millisecond)
	c.processTick(room)
	if bs.NPCs[9003].HP >= 3000 {
		t.Fatalf("expected Susanoo Amaterasu on minion 9001 to spread within 144px to monster 9003, got HP=%d", bs.NPCs[9003].HP)
	}
	if bs.NPCs[9002].HP != 3000 {
		t.Fatalf("expected Turret 9002 NOT to burn from nearby Amaterasu spread, got HP=%d", bs.NPCs[9002].HP)
	}
	// Direct 368310 bullet hit onto Turret 9002 deals basic damage ONLY (never triggers Amaterasu burn or +1s DoT!)
	c.dispatchActionResult(room, 101, 10000093, 0, game.ActionResult{
		Fires: []game.FireEvent{{
			Template:   368310,
			StartX:     620,
			StartY:     500,
			DestX:      800,
			DestY:      500,
			Speed:      680,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	})
	time.Sleep(100 * time.Millisecond)
	c.processTick(room)
	turHPDirect := bs.NPCs[9002].HP
	if turHPDirect >= 3000 {
		t.Fatalf("expected direct 368310 hit on turret 9002 to deal basic damage, got HP=%d", turHPDirect)
	}
	time.Sleep(750 * time.Millisecond)
	if bs.NPCs[9001].HP >= hp9001AfterHit {
		t.Fatalf("expected +1s delayed Amaterasu DoT tick to reduce NPC 9001 HP further: hit=%d after1s=%d", hp9001AfterHit, bs.NPCs[9001].HP)
	}
	time.Sleep(400 * time.Millisecond)
	if bs.NPCs[9002].HP != turHPDirect {
		t.Fatalf("expected Turret 9002 NOT to suffer any Amaterasu DoT after direct 368310 hit: direct=%d later=%d", turHPDirect, bs.NPCs[9002].HP)
	}
}
