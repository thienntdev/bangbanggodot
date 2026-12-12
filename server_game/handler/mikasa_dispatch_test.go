package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestMikasaDispatch_UseInStunAndInverseArmor(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mikasa-test", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000078)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000078)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 500, 500)
	roomMgr.SetMemberPos(room.ID, 201, 860, 500)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2850, 1, 10000078, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 860, 500)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Stun Mikasa (301411 = EffectType 30 stun) -> R (slot 10) aimed LEFT (300, 500) retreats RIGHT (836, 500) toward enemy Iron Man (860, 500)
	st1 := bs.States[101]
	if st1.ActiveBuffs == nil {
		st1.ActiveBuffs = make(map[uint32]game.ActiveBuff)
	}
	st1.ActiveBuffs[301411] = game.ActiveBuff{TemplateID: 301411, EffectType: 30, Aspect: -1}

	if !c.executeActorSkill(room, 101, 10000078, 10, 0, 300, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa R (352401) to cast and cleanse while stunned")
	}
	if _, stillStunned := st1.ActiveBuffs[301411]; stillStunned {
		t.Fatalf("expected Mikasa R to cleanse stun buff 301411")
	}

	// Wait for R 150ms windup + ~438ms retreat dash (336px at 768px/s) to reach (836,500), then Space AOE hits Iron Man (860,500) with InverseArmor (> base 186 dmg)
	time.Sleep(640 * time.Millisecond)
	if !c.executeActorSkill(room, 101, 10000078, 2, 0, 500, 500, time.Now().UnixMilli()) {
		nowCheck := time.Now().UnixMilli()
		t.Fatalf("expected Mikasa Space (352301) to execute: canCast=%v onCD=%v alive=%v mp=%d buffs=%+v",
			bs.CanCastSlot(101, 2, nowCheck), bs.IsSlotOnCooldown(101, 2, nowCheck), bs.IsAlive(101), st1.MP, st1.ActiveBuffs)
	}
	if bs.States[201].HP >= 3000-186 {
		t.Fatalf("expected Mikasa InverseArmor physical Space hit to deal > 186 dmg, HP=%d", bs.States[201].HP)
	}
}

func TestMikasaDispatch_RWindupRootHostileCleanseAndHookLatch(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mikasa-dispatch-2", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000078)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000078)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 200, 200)
	roomMgr.SetMemberPos(room.ID, 201, 1200, 1200)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2850, 1, 10000078, 200, 200)
	bs.AddMember(201, 3000, 2, 10000001, 1200, 1200)
	bs.SetMemberMP(101, 100, 150, 0, 0)
	bs.MoveWalls = []game.WallRect{{Left: 450, Top: 100, Right: 500, Bottom: 300}}
	bs.Walls = bs.MoveWalls
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Hostile Aspect=1 Root (EffectType=36) from enemy 201 + E hook toward wall -> R cleanses + cancels rope + roots during 150ms windup
	bs.States[101].ActiveBuffs = map[uint32]game.ActiveBuff{
		999002: {TemplateID: 999002, InstID: 999002, CasterID: 201, EffectType: game.BuffEffectRoot, Aspect: 1, ExpiresAt: time.Now().UnixMilli() + 5000},
	}
	if !c.executeActorSkill(room, 101, 10000078, 1, 0, 600, 200, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa E hook cast toward wall to succeed")
	}
	if !c.executeActorSkill(room, 101, 10000078, 10, 0, 100, 200, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa R to cancel active hook")
	}
	if _, exists := bs.States[101].ActiveBuffs[999002]; exists {
		t.Fatalf("expected R Cleanse to remove hostile Aspect=1 root 999002")
	}
	if bs.CanMove(101, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa to be rooted during 150ms R windup")
	}

	time.Sleep(220 * time.Millisecond)
	if !bs.CanMove(101, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa movement root to clear after 150ms R windup")
	}
	pxR, pyR := roomMgr.GetMemberPos(room.ID, 101)
	if pxR <= 200 || pyR != 200 {
		t.Fatalf("expected Mikasa R aimed LEFT (100,200) to retreat RIGHT (opposite cursor) from x=200, got (%d, %d)", pxR, pyR)
	}
	if bs.States[101].Shield <= 0 || bs.States[101].MP != 125 {
		t.Fatalf("expected R exec to grant 25%% MaxHP shield and +75 MP (100-50+75=125), shield=%d mp=%d",
			bs.States[101].Shield, bs.States[101].MP)
	}
}

func TestMikasaDispatch_HookLatchesAllyTurretThroughShortAimAndStopsBeforeIt(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mikasa-hook-npc", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000078)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000078)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 200, 200)
	roomMgr.SetMemberPos(room.ID, 201, 1200, 1200)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2850, 1, 10000078, 200, 200)
	bs.AddMember(201, 3000, 2, 10000001, 1200, 1200)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.MapBounds = game.ArenaBounds{Left: 36, Top: 36, Right: 2000, Bottom: 2000}
	// Static -2 water directly in front doesn't stop hook, ally turret at (600, 200) (72x72 => left=564) latches hook
	// wait: put static -2 water OFF the path so dash reaches the turret edge cleanly!
	bs.NPCs = map[uint32]*game.MapNPC{
		(14 << 24) | 10: {ID: (14 << 24) | 10, Type: 4, Camp: 1, X: 600, Y: 200, HP: 3000, MaxHP: 3000, Width: 72, Height: 72, Alive: true},
	}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	// Player clicks only 120px away at (320, 200); hook projects 720px and latches onto ally turret at x=564
	if !c.executeActorSkill(room, 101, 10000078, 1, 0, 320, 200, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa E toward ally turret to succeed")
	}
	// Wait for hookDelay (~202ms at 1800px/s for 364px) + buffer -> should pull Mikasa near x = 564 - 36 = 528
	time.Sleep(260 * time.Millisecond)
	px, py := roomMgr.GetMemberPos(room.ID, 101)
	if px < 500 || px > 540 || py != 200 {
		t.Fatalf("expected Mikasa pulled to turret outer edge (~528, 200), got (%d, %d)", px, py)
	}
}

func TestMikasaDispatch_CCInterruptsHookFlight(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mikasa-cc-hook", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000078)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000078)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.SetMemberPos(room.ID, 101, 200, 200)
	roomMgr.SetMemberPos(room.ID, 201, 1200, 1200)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2850, 1, 10000078, 200, 200)
	bs.AddMember(201, 3000, 2, 10000001, 1200, 1200)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.Walls = []game.WallRect{{Left: 700, Top: 100, Right: 750, Bottom: 300}}
	bs.MoveWalls = bs.Walls
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	now := time.Now().UnixMilli()
	if !c.executeActorSkill(room, 101, 10000078, 1, 0, 700, 200, now) {
		t.Fatalf("expected Mikasa E hook cast toward distant wall to succeed")
	}
	// Apply stun (301411 EffectType 30) while hook is still flying -> OnTick interrupts hook before latch
	bs.ApplyBuff(game.BuffEvent{TargetID: 101, TemplateID: 301411, InstID: 301411, Stacks: 1, DurationMS: 1000}, 201, now+10)
	beh := roomMgr.GetMemberBehavior(room.ID, 101, 10000078)
	res := beh.OnTick(&game.ActorContext{
		ActorID: 101, TankID: 10000078, Camp: 1, PosX: 200, PosY: 200, Controlled: true,
	}, now+20)
	c.dispatchActionResult(room, 101, 10000078, 0, res)
	time.Sleep(420 * time.Millisecond)
	px, py := roomMgr.GetMemberPos(room.ID, 101)
	if px != 200 || py != 200 {
		t.Fatalf("expected CC-interrupted E hook not to pull Mikasa, got (%d, %d)", px, py)
	}
}

func TestMikasaDispatch_MidFlightSpaceUsesLivePositionNotEndpoint(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	room := roomMgr.CreateRoom("mikasa-midflight-space", 1, 1, 1, 0, 101, nil)
	roomMgr.AddMember(room.ID, 201, nil, 2)
	roomMgr.AddMember(room.ID, 202, nil, 2)
	roomMgr.SetMemberTank(room.ID, 101, 10000078)
	roomMgr.SetMemberTank(room.ID, 201, 10000001)
	roomMgr.SetMemberTank(room.ID, 202, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 101, 10000078)
	roomMgr.InitMemberBehavior(room.ID, 201, 10000001)
	roomMgr.InitMemberBehavior(room.ID, 202, 10000001)
	// Mikasa starts at (200, 200), wall at x=900..950 -> hook latches x=900 (~486ms at scaled 1440px/s),
	// then dash flies (200,200) -> (864,200) (~1153ms at scaled 576px/s).
	// Enemy 201 sits mid-path at (440, 310) (110px off centerline: outside E's 88px rect, inside Space 144+40 circle).
	// Enemy 202 sits near endpoint at (864, 310) (110px off centerline: outside E's rect, would be hit ONLY if Space wrongly used endpoint).
	roomMgr.SetMemberPos(room.ID, 101, 200, 200)
	roomMgr.SetMemberPos(room.ID, 201, 440, 310)
	roomMgr.SetMemberPos(room.ID, 202, 864, 310)

	bs := game.NewBattleState(180000)
	bs.AddMember(101, 2850, 1, 10000078, 200, 200)
	bs.AddMember(201, 5000, 2, 10000001, 440, 310)
	bs.AddMember(202, 5000, 2, 10000001, 864, 310)
	bs.SetMemberMP(101, 150, 150, 0, 0)
	bs.Walls = []game.WallRect{{Left: 900, Top: 100, Right: 950, Bottom: 300}}
	bs.MoveWalls = bs.Walls
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	room.Battle = bs

	if !c.executeActorSkill(room, 101, 10000078, 1, 0, 900, 200, time.Now().UnixMilli()) {
		t.Fatalf("expected Mikasa E cast to succeed")
	}
	// Wait ~486ms (hookDelay) + ~420ms mid-flight -> Mikasa is ~242px into dash around x ~ 442.
	time.Sleep(900 * time.Millisecond)

	castNow := time.Now().UnixMilli()
	liveX, liveY := roomMgr.GetMemberPosAt(room.ID, 101, castNow)
	if liveX <= 260 || liveX >= 750 || liveY != 200 {
		t.Fatalf("expected Mikasa live mid-flight position strictly between 260 and 750 on y=200, got (%d, %d)", liveX, liveY)
	}
	if !c.executeActorSkill(room, 101, 10000078, 2, 0, liveX, liveY, castNow) {
		t.Fatalf("expected Mikasa mid-flight Space cast to succeed")
	}
	if bs.States[201].HP >= 5000 {
		t.Fatalf("expected mid-flight Space to damage mid-path enemy 201 around live position (%d,%d), HP=%d", liveX, liveY, bs.States[201].HP)
	}
	if bs.States[202].HP != 5000 {
		t.Fatalf("expected mid-flight Space NOT to damage endpoint enemy 202 before arrival, got HP=%d (live=(%d,%d))", bs.States[202].HP, liveX, liveY)
	}
}
