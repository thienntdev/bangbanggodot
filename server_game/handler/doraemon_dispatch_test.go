package handler

import (
	"testing"
	"time"

	"bangbang-server/game"
)

func TestDoraemonDispatch_Flight_TrapCleanseHealMP_SpaceReactionPull_AndRPortalExit(t *testing.T) {
	roomMgr := game.NewRoomManager()
	store := game.NewStore()
	broadcast := game.NewBroadcaster()
	c := &WSConn{
		roomMgr:   roomMgr,
		store:     store,
		broadcast: broadcast,
		role:      "test",
	}

	const (
		doraID  uint32 = 8010
		allyID  uint32 = 8011
		enemyID uint32 = 8012
		zoroID  uint32 = 8013
	)
	room := roomMgr.CreateRoom("doraemon-dispatch", 1, 1, 1, 0, doraID, nil)
	roomMgr.AddMember(room.ID, allyID, nil, 1)
	roomMgr.AddMember(room.ID, enemyID, nil, 2)
	roomMgr.AddMember(room.ID, zoroID, nil, 2)
	roomMgr.SetMemberTank(room.ID, doraID, 10000080)
	roomMgr.SetMemberTank(room.ID, allyID, 10000001)
	roomMgr.SetMemberTank(room.ID, enemyID, 10000019)
	roomMgr.SetMemberTank(room.ID, zoroID, 10000068)
	roomMgr.InitMemberBehavior(room.ID, doraID, 10000080)
	roomMgr.InitMemberBehavior(room.ID, allyID, 10000001)
	roomMgr.InitMemberBehavior(room.ID, enemyID, 10000019)
	roomMgr.InitMemberBehavior(room.ID, zoroID, 10000068)

	wall := game.WallRect{Left: 620, Top: 400, Right: 660, Bottom: 600}
	bs := game.NewBattleState(180000)
	bs.MapBounds = game.ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.Walls = []game.WallRect{wall}
	bs.MoveWalls = []game.WallRect{wall}
	bs.AddMember(doraID, 3000, 1, 10000080, 300, 500)
	bs.AddMember(allyID, 3000, 1, 10000001, 480, 500)
	bs.AddMember(enemyID, 6000, 2, 10000019, 510, 500)
	bs.AddMember(zoroID, 4000, 2, 10000068, 900, 900)
	bs.IntroUntil = 0
	bs.StartTime = time.Now().UnixMilli() - 5000
	bs.BotNav = map[uint32]*game.BotNavState{
		allyID: {FloatX: 480, FloatY: 500},
	}
	room.Battle = bs

	roomMgr.SetMemberPos(room.ID, doraID, 300, 500)
	roomMgr.SetMemberPos(room.ID, allyID, 480, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 510, 500)
	roomMgr.SetMemberPos(room.ID, zoroID, 900, 900)

	dr := roomMgr.GetMemberBehavior(room.ID, doraID, 10000080).(*game.DoraemonBehavior)
	spCtx := &game.ActorContext{ActorID: doraID, TankID: 10000080, Camp: 1, PosX: 300, PosY: 500, Config: game.GetTankConfig(10000080)}
	dr.OnSpawn(spCtx)
	c.dispatchActionResult(room, doraID, 10000080, 0, dr.OnSpawnResult(spCtx))

	// 1. Trigger passive Bamboo Copter via real battle damage dropping HP below 30%
	bs.States[doraID].HP = 800
	now := time.Now().UnixMilli()
	dmgRes := dr.OnTakeDamage(&game.ActorContext{
		ActorID: doraID, TankID: 10000080, Camp: 1, HP: 800, MaxHP: 3000,
		HasHPLoss: true, HPLoss: 300, Config: game.GetTankConfig(10000080),
	}, enemyID, 300, true)
	c.dispatchActionResult(room, doraID, 10000080, 0, dmgRes)
	if !bs.HasBuffFromCaster(doraID, 354121, doraID, now) || bs.CanCastSlot(doraID, 0, now) {
		t.Fatalf("expected Bamboo Copter 354121 active and slot 0 blocked")
	}

	// 2. Cast E at (500, 500): cancels flight (354131), cleanses stunned ally, heals + adds +30 MP at 500ms, silences & damages enemy at 1000ms
	bs.States[allyID].HP = 1200
	bs.SetMemberMP(doraID, 200, 200, 0, 0)
	bs.SetMemberMP(allyID, 50, 200, 0, 0)
	bs.SetMemberMP(enemyID, 200, 200, 0, 0)
	bs.ApplyBuff(game.BuffEvent{TargetID: allyID, TemplateID: 216, DurationMS: 3000}, enemyID, now)
	ePreEnemyHP := bs.States[enemyID].HP

	if !c.executeActorSkill(room, doraID, 10000080, 1, 0, 500, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon E dispatch")
	}
	tPostCast := time.Now().UnixMilli()
	if !bs.HasBuffFromCaster(doraID, 354131, doraID, tPostCast) || !bs.CanCastSlot(doraID, 0, tPostCast) {
		t.Fatalf("expected E cast to cancel flight and unlock basic attack")
	}

	// Wait 620ms -> trap opened (tick 0 ran at 500ms): ally healed, cleansed, +30 MP, has 354209; enemy silenced
	time.Sleep(620 * time.Millisecond)
	tOpen := time.Now().UnixMilli()
	if bs.States[allyID].HP <= 1200 {
		t.Fatalf("expected E tick 0 to heal ally at (480,500), got HP=%d", bs.States[allyID].HP)
	}
	if bs.States[allyID].MP != 80 {
		t.Fatalf("expected E tick 0 to grant +30 MP (50->80), got MP=%d", bs.States[allyID].MP)
	}
	if !bs.CanMove(allyID, tOpen) {
		t.Fatalf("expected E tick 0 to cleanse stun 216 from ally")
	}
	if bs.CanCastSlot(enemyID, 2, tOpen) {
		t.Fatalf("expected E tick 0 to silence enemy Space (354203 ValB=30)")
	}
	allyHPAtTick0 := bs.States[allyID].HP

	// Wait another 550ms (~1170ms total -> tick 2 at 1000ms already ran): ally NOT healed a second time, enemy lost HP & has 354208!
	time.Sleep(550 * time.Millisecond)
	tTick2 := time.Now().UnixMilli()
	if bs.States[allyID].HP != allyHPAtTick0 {
		t.Fatalf("expected non-stacking 354209 to prevent repeat heal (%d -> %d)", allyHPAtTick0, bs.States[allyID].HP)
	}
	if bs.States[enemyID].HP >= ePreEnemyHP || !bs.HasBuffFromCaster(enemyID, 354208, doraID, tTick2) {
		t.Fatalf("expected E tick 2 (1000ms) to deal real HP damage and apply 354208 mark, enemyHP=%d->%d mark=%v",
			ePreEnemyHP, bs.States[enemyID].HP, bs.HasBuffFromCaster(enemyID, 354208, doraID, tTick2))
	}

	// 3. Cast Space (354301) toward (460, 500) -> 50ms launch -> 600ms flight -> OnEnd pulls enemy + deals 3.35x + 10% MaxHP true reaction + Root 354304!
	enemyHPBeforeSpace := bs.States[enemyID].HP
	if !c.executeActorSkill(room, doraID, 10000080, 2, 0, 460, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon Space dispatch")
	}
	if !dr.IsMoveLocked(time.Now().UnixMilli() + 10) {
		t.Fatalf("expected Space 50ms windup MoveLock")
	}
	time.Sleep(80 * time.Millisecond)
	// Step ticks across the pace-scaled flight (~750ms) so OnEnd triggers at exact (460,500)
	for i := 0; i < 20; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	tAfterSpace := time.Now().UnixMilli()
	spaceLoss := enemyHPBeforeSpace - bs.States[enemyID].HP
	if spaceLoss < 1000 {
		t.Fatalf("expected Space 3.35x + 10%% MaxHP true reaction (>1000 total loss), lost=%d", spaceLoss)
	}
	ex, ey := roomMgr.GetMemberPos(room.ID, enemyID)
	if ex != 460 || ey != 500 {
		t.Fatalf("expected Space pull (MoveType 5) to move enemy from (510,500) to (460,500), got (%d,%d)", ex, ey)
	}
	if !bs.HasBuffFromCaster(enemyID, 354303, doraID, tAfterSpace) || bs.CanMove(enemyID, tAfterSpace) {
		t.Fatalf("expected enemy to have 354303 mark and Root 354304 after E+Space reaction")
	}
	// Verify later E tick (~500ms more) does NOT trigger duplicate 10% reaction for same pair
	enemyHPAfterReaction := bs.States[enemyID].HP
	time.Sleep(550 * time.Millisecond)
	laterLoss := enemyHPAfterReaction - bs.States[enemyID].HP
	if laterLoss >= 500 {
		t.Fatalf("expected subsequent E tick NOT to repeat 10%% true damage (lost %d)", laterLoss)
	}

	// 4. Cast R (354401) across wall [620..660] -> (780, 500); +500ms portal opens; ally walks into portal -> 1s 354404 stasis -> teleports to live Doraemon (220, 400) + heal + 500ms immunity!
	roomMgr.SetMemberPos(room.ID, allyID, 780, 500)
	bs.BotNav[allyID].FloatX, bs.BotNav[allyID].FloatY = 780, 500
	bs.States[allyID].HP = 1500
	if !c.executeActorSkill(room, doraID, 10000080, 10, 0, 780, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon R dispatch")
	}
	for i := 0; i < 18; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	// Wait a short moment for 50ms portal poll to pick up ally at (780,500)
	time.Sleep(120 * time.Millisecond)
	tPortalEnter := time.Now().UnixMilli()
	if !bs.IsInStasis(allyID, tPortalEnter) {
		t.Fatalf("expected ally entering R portal to be in 354404 stasis")
	}
	// Move Doraemon to a new live position (220, 400) before 1s exit completes!
	roomMgr.SetMemberPos(room.ID, doraID, 220, 400)
	// Enemy AoE during ally stasis must deal 0 damage
	allyHPStasis := bs.States[allyID].HP
	bs.ApplyAreaHit(enemyID, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 780, StartY: 500, DestX: 780, DestY: 500,
		Radius: 200, School: "energy", DamageMult: 2.0,
	}, map[uint32]*game.MemberPos{allyID: {X: 780, Y: 500}}, tPortalEnter)
	if bs.States[allyID].HP != allyHPStasis {
		t.Fatalf("expected ally in 354404 stasis to ignore AoE damage, HP %d -> %d", allyHPStasis, bs.States[allyID].HP)
	}

	// Wait for 1000ms stasis exit + teleport + heal + 500ms damage immunity
	time.Sleep(1050 * time.Millisecond)
	tExit := time.Now().UnixMilli()
	ax, ay := roomMgr.GetMemberPos(room.ID, allyID)
	if ax != 220 || ay != 400 {
		t.Fatalf("expected ally to teleport to live Doraemon (220,400), got (%d,%d)", ax, ay)
	}
	if bs.BotNav[allyID].FloatX != 220 || bs.BotNav[allyID].FloatY != 400 {
		t.Fatalf("expected ally BotNav snapped to (220,400), got (%.0f,%.0f)", bs.BotNav[allyID].FloatX, bs.BotNav[allyID].FloatY)
	}
	if bs.States[allyID].HP <= 1500 {
		t.Fatalf("expected R portal exit to heal ally, got HP=%d", bs.States[allyID].HP)
	}
	if bs.States[allyID].DamageImmuneUntil <= tExit {
		t.Fatalf("expected R portal exit to grant 500ms damage immunity, got until=%d vs now=%d", bs.States[allyID].DamageImmuneUntil, tExit)
	}
	allyImmHP := bs.States[allyID].HP
	bs.ApplyAreaHit(enemyID, 2, game.AreaHitEvent{
		Shape: "circle", StartX: 220, StartY: 400, DestX: 220, DestY: 400,
		Radius: 150, School: "energy", DamageMult: 2.0,
	}, map[uint32]*game.MemberPos{allyID: {X: 220, Y: 400}}, tExit)
	if bs.States[allyID].HP != allyImmHP {
		t.Fatalf("expected 500ms post-exit damage immunity to block enemy hit, HP %d -> %d", allyImmHP, bs.States[allyID].HP)
	}

	// Step 4b: Ally with Respawn Protection (TemplateID=1 EffectType=21) AND Stealth (30105 EffectType=26) CAN enter R portal!
	bs.ClearSlotCooldown(doraID, 10)
	roomMgr.SetMemberPos(room.ID, doraID, 300, 500)
	roomMgr.SetMemberPos(room.ID, allyID, 950, 500)
	bs.BotNav[allyID].FloatX, bs.BotNav[allyID].FloatY = 950, 500
	bs.States[allyID].HP = 1500
	bs.ApplyBuff(game.BuffEvent{TargetID: allyID, TemplateID: 1, DurationMS: 3000}, allyID, time.Now().UnixMilli())
	bs.ApplyBuff(game.BuffEvent{TargetID: allyID, TemplateID: 30105, DurationMS: 3000}, allyID, time.Now().UnixMilli())
	if !c.executeActorSkill(room, doraID, 10000080, 10, 0, 950, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon R cast for shielded/stealthed ally")
	}
	for i := 0; i < 18; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)
	if !bs.IsInStasis(allyID, time.Now().UnixMilli()) {
		t.Fatalf("expected ally carrying Buff 1 (EffectType 21) and 30105 (EffectType 26) to be able to enter R portal")
	}
	time.Sleep(1050 * time.Millisecond)

	// Step 4c: dist == 0 R waits ~500ms; flying Doraemon (354121) CANNOT enter his own portal while flying;
	// after canceling 354121, Doraemon enters his own open portal (1s stasis) and returns to old spot + heal + immunity!
	bs.ClearSlotCooldown(doraID, 10)
	roomMgr.SetMemberPos(room.ID, allyID, 1600, 1600)
	roomMgr.SetMemberPos(room.ID, doraID, 300, 500)
	bs.States[doraID].HP = 1400
	if !c.executeActorSkill(room, doraID, 10000080, 10, 0, 300, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon R cast at own feet")
	}
	bs.ApplyBuff(game.BuffEvent{TargetID: doraID, TemplateID: 354121, DurationMS: 4000}, doraID, time.Now().UnixMilli())
	// At +150ms (well before 500ms KeepAliveFullLife expiry), portal must NOT have opened yet
	for i := 0; i < 3; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	if !bs.HasActiveBullets() {
		t.Fatalf("expected dist==0 R orb to remain in-flight across first 150ms before 500ms landing")
	}
	for i := 0; i < 12; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)
	if bs.IsInStasis(doraID, time.Now().UnixMilli()) {
		t.Fatalf("expected flying Doraemon (354121) NOT to enter his own R portal")
	}
	// Remove 354121 while portal is still open -> Doraemon himself now enters the portal -> stasis -> heals self & consumes portal!
	bs.ApplyBuff(game.BuffEvent{Remove: true, TargetID: doraID, TemplateID: 354121}, doraID, time.Now().UnixMilli())
	time.Sleep(120 * time.Millisecond)
	if !bs.IsInStasis(doraID, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon to enter his own open R portal once 354121 flight ends")
	}
	time.Sleep(1050 * time.Millisecond)
	if bs.States[doraID].HP <= 1400 {
		t.Fatalf("expected Doraemon self-teleport via own R portal to heal >= 1 HP, got %d", bs.States[doraID].HP)
	}

	// Step 5: TRUE Zoro 351401 blocking Space orb (actually fires bullet, hits Zoro, cancels OnEnd detonation & removes 354305)
	bs.ClearSlotCooldown(doraID, 2)
	roomMgr.SetMemberPos(room.ID, doraID, 1100, 500)
	roomMgr.SetMemberPos(room.ID, zoroID, 1220, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 1300, 500)
	zPreHP := bs.States[zoroID].HP
	eBlockPreHP := bs.States[enemyID].HP
	bs.ApplyBuff(game.BuffEvent{TargetID: zoroID, TemplateID: 351401, DurationMS: 3000}, zoroID, time.Now().UnixMilli())
	if !c.executeActorSkill(room, doraID, 10000080, 2, 0, 1320, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon Space blocked test cast")
	}
	time.Sleep(80 * time.Millisecond) // wait for 50ms windup to launch 354301 bullet
	if !bs.HasActiveBullets() {
		t.Fatalf("expected Space 354301 bullet to actually launch after 50ms windup (was prematurely aborted!)")
	}
	for i := 0; i < 20; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	if bs.States[zoroID].HP != zPreHP || bs.States[enemyID].HP != eBlockPreHP {
		t.Fatalf("expected Zoro 351401 projectile shield to block Space orb and deal 0 damage to both Zoro (%d->%d) and enemy (%d->%d)",
			zPreHP, bs.States[zoroID].HP, eBlockPreHP, bs.States[enemyID].HP)
	}
	if bs.HasBuffFromCaster(enemyID, 354303, doraID, time.Now().UnixMilli()) {
		t.Fatalf("expected blocked Space orb NOT to apply 354303 mark")
	}

	// Step 6: Reverse order Space -> E paired reaction on enemyID
	bs.ClearSlotCooldown(doraID, 1)
	bs.ClearSlotCooldown(doraID, 2)
	roomMgr.SetMemberPos(room.ID, zoroID, 100, 100) // move Zoro away
	roomMgr.SetMemberPos(room.ID, doraID, 1100, 500)
	roomMgr.SetMemberPos(room.ID, enemyID, 1300, 500)
	bs.Cleanse(enemyID, time.Now().UnixMilli())
	// Expire any previous E/Space marks (>3s since Step 3) -> apply Space mark 354303 first, then trigger E trap
	if !c.executeActorSkill(room, doraID, 10000080, 2, 0, 1300, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon Space cast for reverse Space->E reaction")
	}
	time.Sleep(80 * time.Millisecond)
	for i := 0; i < 20; i++ {
		c.processTick(room)
		time.Sleep(45 * time.Millisecond)
	}
	if !bs.HasBuffFromCaster(enemyID, 354303, doraID, time.Now().UnixMilli()) {
		t.Fatalf("expected enemyID to carry 354303 after Space")
	}
	bs.Cleanse(enemyID, time.Now().UnixMilli()) // cleanse root 354304 before casting E; 354303 (Aspect=1) persists!
	preRevHP := bs.States[enemyID].HP
	if !c.executeActorSkill(room, doraID, 10000080, 1, 0, 1300, 500, time.Now().UnixMilli()) {
		t.Fatalf("expected Doraemon E cast for reverse Space->E reaction")
	}
	time.Sleep(1150 * time.Millisecond) // wait 500ms trap open + 500ms periodic damage tick
	tRev := time.Now().UnixMilli()
	revLoss := preRevHP - bs.States[enemyID].HP
	if revLoss < 600 || bs.CanMove(enemyID, tRev) || !bs.HasBuffFromCaster(enemyID, 354208, doraID, tRev) {
		t.Fatalf("expected Space->E reverse order to deal 0.5x + 10%% MaxHP (600) true damage and Root 354304, lost=%d canMove=%v",
			revLoss, bs.CanMove(enemyID, tRev))
	}
}
