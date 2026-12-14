package game

import (
	"math"
	"testing"
)

func newTestPumpkin(curNow *int64) *PumpkinBehavior {
	p := &PumpkinBehavior{
		nowFn: func() int64 { return *curNow },
	}
	return p
}

func makePumpkinCtx(actorID uint32, camp uint8, x, y int16) *ActorContext {
	return &ActorContext{
		ActorID:      actorID,
		TankID:       pumpkinTankID,
		Camp:         camp,
		PosX:         x,
		PosY:         y,
		HP:           2400,
		MaxHP:        2400,
		PhysArmor:    155,
		EnergyArmor:  180,
		EnergyAttack: 263,
		Config:       GetTankConfig(pumpkinTankID),
		Bounds:       ArenaBounds{Left: 0, Top: 0, Right: 3000, Bottom: 3000},
	}
}

func TestPumpkinBasicAndPassiveGhost(t *testing.T) {
	now := int64(100000)
	p := newTestPumpkin(&now)
	ctx := makePumpkinCtx(101, 1, 500, 500)
	ctx.Actors = []ActorPosSnapshot{
		{ID: 101, TankID: pumpkinTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 102, TankID: pumpkinTankID, Camp: 1, X: 540, Y: 500, Alive: true},
		{ID: 201, TankID: 10000001, Camp: 2, X: 900, Y: 500, Alive: false},
	}

	p.OnSpawn(ctx)
	sp := p.OnSpawnResult(ctx)
	if len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != pumpkinBuffSpawn {
		t.Fatalf("expected spawn buff %d, got %+v", pumpkinBuffSpawn, sp.Buffs)
	}
	if len(sp.Cooldowns) != 1 || sp.Cooldowns[0].SlotNo != 1 || !sp.Cooldowns[0].HasCount || sp.Cooldowns[0].Count != 2 {
		t.Fatalf("expected initial E charge count=2, got %+v", sp.Cooldowns)
	}

	// Self-click basic shot rejected; aimed basic fires 480px fixed range Energy projectile.
	if selfBasic := p.OnUseSkill(ctx, 0, 0, 500, 500); len(selfBasic.Fires) != 0 {
		t.Fatalf("expected dest==pos basic attack rejected, got %+v", selfBasic.Fires)
	}
	ctx.FireIntervalMS = 800
	basic := p.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].DestX != 980 || basic.Fires[0].LifeMS != 850 || basic.Fires[0].School != "energy" {
		t.Fatalf("expected 480px fixed energy basic attack (LifeMS=850), got %+v", basic.Fires)
	}
	if len(basic.Cooldowns) != 1 || !basic.Cooldowns[0].ExactCooldown || basic.Cooldowns[0].CooldownMS != 800 {
		t.Fatalf("expected ExactCooldown 800ms on basic shot, got %+v", basic.Cooldowns)
	}

	// OnTargetDeath: only smallest living allied 10000052 spawns 20001 Ghost at 50% MaxHP + 0.125/s decay.
	p2 := newTestPumpkin(&now)
	p2Ctx := makePumpkinCtx(102, 1, 540, 500)
	p2Ctx.Actors = ctx.Actors
	p2.OnSpawn(p2Ctx)
	if r2 := p2.OnTargetDeath(p2Ctx, 201); len(r2.Objects) != 0 {
		t.Fatalf("expected larger allied Pumpkin ID 102 NOT to spawn passive ghost when 101 alive, got %+v", r2.Objects)
	}

	td := p.OnTargetDeath(ctx, 201)
	if len(td.Objects) != 1 || td.Objects[0].Template != pumpkinNPCGhost || td.Objects[0].SpawnHP != 1200 || td.Objects[0].SpawnDecayPct != 0.125 || td.Objects[0].SpawnArmor != 155 || td.Objects[0].SpawnEnergyArmor != 180 {
		t.Fatalf("expected passive 20001 ghost 50%% MaxHP (1200), armor 155/180, decay 0.125/s, got %+v", td.Objects)
	}
	td.Objects[0].OnSpawned(9001)

	// Movable Ghost AI: chases distant enemy at 150 MoveType 3 (aimed 90px short of target), stops on walls/CC, melee every 1500ms, explodes 327121 + FX on death.
	ctx.Actors[2].Alive = true
	ctx.NPCs = []ActorPosSnapshot{{ID: 9001, Camp: 1, X: 900, Y: 500, HP: 1200, MaxHP: 1200, Alive: true, SpeedScale: 1.0}}
	ctx.Actors[2].X, ctx.Actors[2].Y = 1200, 500
	tkChase := p.OnTick(ctx, now)
	if len(tkChase.Moves) != 1 || tkChase.Moves[0].TargetID != 9001 || tkChase.Moves[0].Speed != 150 || tkChase.Moves[0].MoveType != 3 || tkChase.Moves[0].DestX != 1110 {
		t.Fatalf("expected ghost 9001 to chase toward (1110,500) at Speed=150 MoveType=3, got %+v", tkChase.Moves)
	}

	// Closer Minion turret / combat NPC takes priority over distant enemy tank!
	now += 150
	ctx.NPCs = append(ctx.NPCs, ActorPosSnapshot{ID: 9002, Camp: 2, X: 960, Y: 500, HP: 500, MaxHP: 500, Alive: true, IsStructure: true, IsCombatTarget: true})
	tkTurret := p.OnTick(ctx, now)
	if len(tkTurret.AreaHits) != 1 || tkTurret.AreaHits[0].TargetID != 9002 {
		t.Fatalf("expected closer combat turret 9002 (60px) to take priority over enemy tank 201 (300px), got %+v", tkTurret.AreaHits)
	}
	ctx.NPCs = ctx.NPCs[:1]

	// Wall blocking between ghost & target prevents wall clipping; MoveBlocked stops an actively moving ghost cleanly.
	now += 150
	ctx.Walls = []WallRect{{Left: 910, Top: 400, Right: 960, Bottom: 600}}
	tkWall := p.OnTick(ctx, now)
	if len(tkWall.Moves) != 0 {
		t.Fatalf("expected solid wall at x=910..960 to prevent wall-piercing chase, got %+v", tkWall.Moves)
	}
	ctx.Walls = nil
	now += 150
	tkResume := p.OnTick(ctx, now)
	if len(tkResume.Moves) != 1 || tkResume.Moves[0].Speed != 150 || tkResume.Moves[0].MoveType != 3 {
		t.Fatalf("expected ghost to resume chasing once wall cleared, got %+v", tkResume.Moves)
	}
	now += 50
	ctx.NPCs[0].MoveBlocked = true
	tkBlocked := p.OnTick(ctx, now)
	if len(tkBlocked.Moves) != 1 || tkBlocked.Moves[0].Speed != 0 {
		t.Fatalf("expected MoveBlocked ghost to stop active movement cleanly, got %+v", tkBlocked.Moves)
	}
	ctx.NPCs[0].MoveBlocked = false

	// Move ghost within 96px -> melee at 1500ms cadence (no double attack at +1000ms), then fires again at +1500ms!
	now += 1500
	ctx.NPCs[0].X, ctx.NPCs[0].Y = 1140, 500
	tkAtk := p.OnTick(ctx, now)
	if len(tkAtk.AreaHits) != 1 || tkAtk.AreaHits[0].Template != pumpkinGhostAtkID || tkAtk.AreaHits[0].DamageMult != 0.50 || tkAtk.AreaHits[0].TargetID != 201 {
		t.Fatalf("expected ghost melee 327112 0.50x energy on target 201, got %+v", tkAtk.AreaHits)
	}
	if len(tkAtk.Buffs) != 1 || tkAtk.Buffs[0].TemplateID != pumpkinBuffGhostSlow || tkAtk.Buffs[0].Stacks != 0 {
		t.Fatalf("expected ghost slow buff 327113 Stacks=0, got %+v", tkAtk.Buffs)
	}
	now += 1000
	if tkEarly := p.OnTick(ctx, now); len(tkEarly.AreaHits) != 0 {
		t.Fatalf("expected 1500ms melee CD NOT to attack at +1000ms, got %+v", tkEarly.AreaHits)
	}
	now += 500
	if tkSecond := p.OnTick(ctx, now); len(tkSecond.AreaHits) != 1 {
		t.Fatalf("expected second ghost melee at +1500ms, got %+v", tkSecond.AreaHits)
	}

	// Ghost dies at (1140, 500) -> 327121 death explosion 168px 1.50x + SkillEvent 327121 + DestroyOnExpire=true!
	now += 100
	ctx.NPCs[0].Alive = false
	ctx.NPCs[0].HP = 0
	tkDie := p.OnTick(ctx, now)
	if len(tkDie.AreaHits) != 1 || tkDie.AreaHits[0].Template != pumpkinGhostDieID || tkDie.AreaHits[0].Radius != 168 || tkDie.AreaHits[0].DamageMult != 1.50 || tkDie.AreaHits[0].StartX != 1140 {
		t.Fatalf("expected ghost death AoE 327121 168px 1.50x at (1140,500), got %+v", tkDie.AreaHits)
	}
	if len(tkDie.Skills) != 1 || tkDie.Skills[0].Template != pumpkinGhostDieID {
		t.Fatalf("expected death VFX SkillEvent 327121, got %+v", tkDie.Skills)
	}
	if len(tkDie.Objects) != 1 || !tkDie.Objects[0].Remove || !tkDie.Objects[0].DestroyOnExpire {
		t.Fatalf("expected DestroyOnExpire=true removal on ghost death, got %+v", tkDie.Objects)
	}

	// Verify 327113 stacks up to 6 stacks (-50% move speed) via BattleState.
	bsSlow := NewBattleState(60000)
	bsSlow.AddMember(201, 5000, 2, 10000001, 500, 500)
	for s := 0; s < 6; s++ {
		bsSlow.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: pumpkinBuffGhostSlow, InstID: pumpkinBuffGhostSlow, Stacks: 0}, 101, now)
	}
	if spd := CalcMoveSpeedLocked(bsSlow.States[201], 200, now); spd != 100 {
		t.Fatalf("expected 6 stacks of 327113 (-50%%) on base speed 200 -> 100, got %d", spd)
	}
}

func TestPumpkinSkillETrapPushAndCollisions(t *testing.T) {
	now := int64(200000)
	p := newTestPumpkin(&now)
	ctx := makePumpkinCtx(101, 1, 500, 500)
	ctx.CDRPct = 0.25 // 8000->6000ms charge CD, 4000->3000ms gap CD
	ctx.Actors = []ActorPosSnapshot{
		{ID: 101, TankID: pumpkinTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 201, TankID: 10000001, Camp: 2, X: 730, Y: 500, Alive: true},
		{ID: 202, TankID: 10000002, Camp: 2, X: 830, Y: 500, Alive: true},
	}
	p.OnSpawn(ctx)

	// Out-of-range E (>480px) rejected without consuming charges.
	if oob := p.OnUseSkill(ctx, 1, 0, 1000, 500); len(oob.Fires) != 0 {
		t.Fatalf("expected dist>480 E cast rejected, got %+v", oob.Fires)
	}

	// Valid E lob to (700, 500) -> dist 200 -> 800px/s -> 250ms ThroughWalls/IgnoreActors/BlowOnEnd flight.
	eRes := p.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes.Fires) != 1 || !eRes.Fires[0].ThroughWalls || !eRes.Fires[0].IgnoreActors || !eRes.Fires[0].BlowOnEnd || eRes.Fires[0].Speed != 800 || eRes.Fires[0].LifeMS != 250 {
		t.Fatalf("expected E lob Speed=800 LifeMS=250 ThroughWalls/IgnoreActors/BlowOnEnd, got %+v", eRes.Fires)
	}
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].Count != 1 || eRes.Cooldowns[0].CooldownMS != 3000 || eRes.Cooldowns[0].NextChargeMS != uint64(now+6000) {
		t.Fatalf("expected E charge=1, CDR-scaled gap=3000ms, nextCharge=+6000ms, got %+v", eRes.Cooldowns)
	}

	// Flight OnEnd spawns 45s trap 327201 -> enemy 201 at (730,500) triggers 2.15x + 240px push -> collides into 202 at (830,500).
	now += 250
	land := eRes.Fires[0].OnEnd(700, 500)
	if len(land.Objects) != 1 || land.Objects[0].Template != pumpkinObjTrap || !land.Objects[0].DestroyOnExpire || !land.Objects[0].SkipAutoRemove {
		t.Fatalf("expected 327201 trap spawn on lob OnEnd, got %+v", land.Objects)
	}
	land.Objects[0].OnSpawned(7001)

	trig := p.OnTick(ctx, now)
	if len(trig.AreaHits) != 1 || trig.AreaHits[0].Template != pumpkinTrapHitID || trig.AreaHits[0].DamageMult != 2.15 || trig.AreaHits[0].TargetID != 201 {
		t.Fatalf("expected trap 2.15x energy hit on 201, got %+v", trig.AreaHits)
	}
	if len(trig.Moves) != 1 || trig.Moves[0].TargetID != 201 || trig.Moves[0].DestX != 970 || trig.Moves[0].Speed != 480 || trig.Moves[0].MoveType != 1 {
		t.Fatalf("expected 240px push 730->970 Speed=480 MoveType=1, got %+v", trig.Moves)
	}
	if len(trig.Delayed) != 1 {
		t.Fatalf("expected 20ms push collision poll DelayedAction, got %d", len(trig.Delayed))
	}

	// Step 20ms polls until enemy 201 reaches within 72px of enemy 202 (at ~760 -> ~60ms).
	poll := trig.Delayed[0]
	var hitRes ActionResult
	for step := 0; step < 15; step++ {
		now += int64(poll.DelayMS)
		hitRes = poll.RunEx(&DelayedContext{
			Actors:           ctx.Actors,
			IsTargetAlive:    func(id uint32) bool { return true },
			IsTargetInStasis: func(id uint32) bool { return false },
		})
		if len(hitRes.Moves) > 0 || len(hitRes.Delayed) == 0 {
			break
		}
		poll = hitRes.Delayed[0]
	}
	if len(hitRes.Moves) != 1 || hitRes.Moves[0].MoveType != 5 {
		t.Fatalf("expected colliding push to snap enemy 201 MoveType=5, got %+v", hitRes.Moves)
	}
	foundStunSelf, foundStunOther := false, false
	for _, bf := range hitRes.Buffs {
		if bf.TargetID == 201 && bf.TemplateID == pumpkinBuffEStunSelf && bf.DurationMS == 500 {
			foundStunSelf = true
		}
		if bf.TargetID == 202 && bf.TemplateID == pumpkinBuffEStunOther && bf.DurationMS == 500 {
			foundStunOther = true
		}
	}
	if !foundStunSelf || !foundStunOther {
		t.Fatalf("expected both pushed 201 (327231) and collided 202 (327232) 500ms stuns, got %+v", hitRes.Buffs)
	}

	// Wall slam test on second E charge (Wait until gap cooldown clears).
	now += 3000
	ctx.Walls = []WallRect{{Left: 800, Top: 400, Right: 860, Bottom: 600}}
	ctx.Actors[2].Alive = false
	ctx.Actors[1].X, ctx.Actors[1].Y = 730, 500
	eRes2 := p.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(eRes2.Fires) != 1 {
		t.Fatalf("expected second E charge usable after gap CD")
	}
	now += 250
	land2 := eRes2.Fires[0].OnEnd(700, 500)
	land2.Objects[0].OnSpawned(7002)
	trigWall := p.OnTick(ctx, now)
	if len(trigWall.Moves) != 1 || trigWall.Moves[0].DestX >= 800 {
		t.Fatalf("expected push clipped before wall at x=800, got %+v", trigWall.Moves)
	}
	pollW := trigWall.Delayed[0]
	var wallRes ActionResult
	for step := 0; step < 15; step++ {
		now += int64(pollW.DelayMS)
		wallRes = pollW.RunEx(&DelayedContext{
			Actors:           ctx.Actors,
			IsTargetAlive:    func(id uint32) bool { return true },
			IsTargetInStasis: func(id uint32) bool { return false },
		})
		if len(wallRes.Moves) > 0 || len(wallRes.Delayed) == 0 {
			break
		}
		pollW = wallRes.Delayed[0]
	}
	wallStun := false
	for _, bf := range wallRes.Buffs {
		if bf.TargetID == 201 && bf.TemplateID == pumpkinBuffEStunSelf && bf.DurationMS == 500 {
			wallStun = true
		}
	}
	if !wallStun {
		t.Fatalf("expected wall slam stun 327231 (500ms) on pushed target, got %+v", wallRes.Buffs)
	}

	// Ally stepping on trap receives 1.27*EnergyAtk heal + 327222 1000ms invuln, and trap is removed.
	now += 3000
	ctx.Actors[1].Alive = false
	ctx.Actors[0].X, ctx.Actors[0].Y = 650, 500
	eRes3 := p.OnUseSkill(ctx, 1, 0, 620, 500)
	if len(eRes3.Fires) != 1 {
		t.Fatalf("expected recovered E charge usable")
	}
	now += 200
	land3 := eRes3.Fires[0].OnEnd(620, 500)
	land3.Objects[0].OnSpawned(7003)
	trigAlly := p.OnTick(ctx, now)
	if len(trigAlly.Heals) != 1 || trigAlly.Heals[0].TargetID != 101 || trigAlly.Heals[0].Amount != int32(math.Round(263*1.27)) {
		t.Fatalf("expected ally trap heal %d, got %+v", int32(math.Round(263*1.27)), trigAlly.Heals)
	}
	if len(trigAlly.Buffs) != 1 || trigAlly.Buffs[0].TargetID != 101 || trigAlly.Buffs[0].TemplateID != pumpkinBuffEAllyInvul || trigAlly.Buffs[0].DurationMS != 1000 {
		t.Fatalf("expected ally invuln 327222 (1000ms), got %+v", trigAlly.Buffs)
	}
}

func TestPumpkinSpaceWindupPortalAndDeadWork(t *testing.T) {
	now := int64(300000)
	p := newTestPumpkin(&now)
	ctx := makePumpkinCtx(101, 1, 500, 500)
	ctx.Actors = []ActorPosSnapshot{
		{ID: 101, TankID: pumpkinTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 201, TankID: 10000001, Camp: 2, X: 500, Y: 500, Alive: true},
		{ID: 202, TankID: 10000002, Camp: 2, X: 1460, Y: 500, Alive: true},
	}
	p.OnSpawn(ctx)

	// Start==dest still allowed, locks movement during 500ms windup, interrupted by Stun OnControl.
	spInterrupt := p.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spInterrupt.Delayed) != 1 || !p.IsMoveLocked(now) {
		t.Fatalf("expected Space windup on start==dest with IsMoveLocked=true, got delayed=%d locked=%v", len(spInterrupt.Delayed), p.IsMoveLocked(now))
	}
	ctrl := p.OnControl(ctx, 201, 301411) // enemy stun
	if len(ctrl.SkillStops) != 1 || p.IsMoveLocked(now) {
		t.Fatalf("expected enemy stun OnControl to cancel Space windup & unlock movement, got %+v locked=%v", ctrl, p.IsMoveLocked(now))
	}
	if afterCtrl := spInterrupt.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500}); len(afterCtrl.Fires) != 0 {
		t.Fatalf("expected canceled windup RunEx not to fire projectile, got %+v", afterCtrl.Fires)
	}

	// Fresh Space cast stops movement immediately (MoveType 5) and re-aims using live PosX/PosY at +500ms -> OnlyCombatTargets/ThroughWalls/SkipDirectDamage/ExplodeOnExpire.
	sp := p.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Moves) != 1 || sp.Moves[0].MoveType != 5 || sp.Moves[0].Speed != 0 {
		t.Fatalf("expected Space cast to emit MoveType=5 stop move on windup start, got %+v", sp.Moves)
	}
	now += 500
	launch := sp.Delayed[0].RunEx(&DelayedContext{PosX: 600, PosY: 500})
	if len(launch.Fires) != 1 || !launch.Fires[0].ExplodeOnExpire || !launch.Fires[0].SkipDirectDamage || !launch.Fires[0].ThroughWalls || !launch.Fires[0].OnlyCombatTargets {
		t.Fatalf("expected Space live projectile with ExplodeOnExpire/SkipDirectDamage/ThroughWalls/OnlyCombatTargets, got %+v", launch.Fires)
	}
	if launch.Fires[0].StartX != 600 || launch.Fires[0].DestX != 1560 || launch.Fires[0].Speed != 192 || launch.Fires[0].LifeMS != 5000 {
		t.Fatalf("expected live aim from (600,500) -> (1560,500) Speed=192 LifeMS=5000, got %+v", launch.Fires[0])
	}

	// Distance scaling 1.11x (d=0) .. 7.77x (d=960) & Portal spawns 6 ghosts even after Pumpkin dies.
	pNear := newTestPumpkin(&now)
	pNear.OnSpawn(ctx)
	ctx.HitX, ctx.HitY = 500, 500
	hitNear := pNear.OnBulletHit(ctx, pumpkinSkillSpaceID, 201)
	if len(hitNear.AreaHits) != 1 || math.Abs(hitNear.AreaHits[0].DamageMult-1.11) > 1e-6 {
		t.Fatalf("expected near d=0 multiplier 1.11x, got %+v", hitNear.AreaHits)
	}
	ctx.Actors[1].Alive = false
	ctx.HitX, ctx.HitY = 1460, 500
	hitFar := p.OnBulletHit(ctx, pumpkinSkillSpaceID, 0)
	if len(hitFar.AreaHits) != 1 || math.Abs(hitFar.AreaHits[0].DamageMult-7.77) > 1e-6 || len(hitFar.Buffs) != 1 || hitFar.Buffs[0].DurationMS != 1500 {
		t.Fatalf("expected far d=960 multiplier 7.77x + 1500ms stun 327302, got %+v", hitFar)
	}
	if len(hitFar.Objects) != 1 || hitFar.Objects[0].Template != pumpkinObjPortal || !hitFar.Objects[0].AllowWhenOwnerDead {
		t.Fatalf("expected Portal 327303 with AllowWhenOwnerDead=true, got %+v", hitFar.Objects)
	}
	hitFar.Objects[0].OnSpawned(8001)

	// Kill caster Pumpkin before portal spawns -> HasDeadTickWork=true -> all 6 ghosts spawn & Portal removes at #6.
	p.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true}, 202, 5000, false)
	if !p.HasDeadTickWork(now) {
		t.Fatalf("expected HasDeadTickWork=true while portal active")
	}
	spawned := 0
	removedPortal := false
	for i := 0; i < 6; i++ {
		now += 1000
		tk := p.OnTick(ctx, now)
		for _, obj := range tk.Objects {
			if !obj.Remove && obj.Template == pumpkinNPCGhost {
				spawned++
				if !obj.AllowWhenOwnerDead {
					t.Fatalf("expected portal ghost AllowWhenOwnerDead=true")
				}
			}
			if obj.Remove && obj.ObjectID == 8001 && obj.DestroyOnExpire {
				removedPortal = true
			}
		}
	}
	if spawned != 6 || !removedPortal {
		t.Fatalf("expected 6 portal ghosts & portal removal at #6 across both portals (got spawned=%d removed=%v)", spawned, removedPortal)
	}
}

func TestPumpkinSkillRHomingHealKillAndFreeze(t *testing.T) {
	now := int64(400000)
	p := newTestPumpkin(&now)
	ctx := makePumpkinCtx(101, 1, 500, 500)
	ctx.Actors = []ActorPosSnapshot{
		{ID: 101, TankID: pumpkinTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 201, TankID: 10000001, Camp: 2, X: 1400, Y: 500, Alive: true}, // out of 600px range initially
	}
	p.OnSpawn(ctx)

	// Cast via legacy Slot 3 -> normalized CD on Slot 10, applies 327401+327402.
	rRes := p.OnUseSkill(ctx, 3, 0, 500, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].SlotNo != 10 || !rRes.Cooldowns[0].ClearCooldown {
		t.Fatalf("expected R slot 10 ClearCooldown on start, got %+v", rRes.Cooldowns)
	}
	if len(rRes.Buffs) != 2 || rRes.Buffs[0].TemplateID != pumpkinBuffRActive || rRes.Buffs[1].TemplateID != pumpkinBuffRLock {
		t.Fatalf("expected buffs 327401+327402 on R start, got %+v", rRes.Buffs)
	}

	// Wave 1 with enemy > 600px -> NO blind fire!
	now += 500
	tkNoEnemy := p.OnTick(ctx, now)
	if len(tkNoEnemy.Fires) != 0 {
		t.Fatalf("expected NO blind R bullet when no enemy within 600px, got %+v", tkNoEnemy.Fires)
	}

	// Move enemy within 600px -> fires homing 327411 0.65x Speed=300 ThroughWalls SkipStructures.
	ctx.Actors[1].X = 950
	now += 500
	tkWave := p.OnTick(ctx, now)
	if len(tkWave.Fires) != 1 || tkWave.Fires[0].Template != pumpkinRBulletID || tkWave.Fires[0].TargetID != 201 || tkWave.Fires[0].DamageMult != 0.65 || tkWave.Fires[0].Speed != 300 || !tkWave.Fires[0].ThroughWalls || !tkWave.Fires[0].OnlyCombatTargets {
		t.Fatalf("expected homing 327411 0.65x Speed=300 OnlyCombatTargets on 201, got %+v", tkWave.Fires)
	}
	// Closer Minion turret / combat NPC takes homing priority over enemy tank 201.
	ctx.NPCs = []ActorPosSnapshot{{ID: 9100, Camp: 2, X: 700, Y: 500, HP: 500, MaxHP: 500, Alive: true, IsStructure: true, IsCombatTarget: true}}
	now += 500
	if tkNPC := p.OnTick(ctx, now); len(tkNPC.Fires) != 1 || tkNPC.Fires[0].TargetID != 9100 {
		t.Fatalf("expected closer combat turret 9100 (200px) to take R homing priority over 201 (450px), got %+v", tkNPC.Fires)
	}
	ctx.NPCs = nil

	// Tank hit heals 5% missing HP; NPC hit, stale TargetGen, or dead attacker does NOT heal.
	ctx.SourceGen = 1
	ctx.TargetGen = func(id uint32) uint32 { return 0 } // Generation+1 == 1
	healHit := p.OnBulletHit(ctx, pumpkinRBulletID, 201)
	if healHit.HealSelfMissingPct != 0.05 {
		t.Fatalf("expected 5%% missing HP heal on R tank hit, got %+v", healHit)
	}
	staleCtx := *ctx
	staleCtx.TargetGen = func(id uint32) uint32 { return 1 } // respawned: Generation+1 == 2 != 1
	if staleHit := p.OnBulletHit(&staleCtx, pumpkinRBulletID, 201); staleHit.HasEffects() {
		t.Fatalf("expected stale-generation R bullet hit NOT to heal, got %+v", staleHit)
	}
	npcCtx := *ctx
	npcCtx.NonTankTarget = true
	if npcHit := p.OnBulletHit(&npcCtx, pumpkinRBulletID, 9001); npcHit.HealSelfMissingPct != 0 {
		t.Fatalf("expected NO R heal on NPC hit, got %+v", npcHit)
	}

	// Caster killed during R -> removes 327401/327402 & starts 10s CD on Slot 10; post-death hit cannot heal.
	killRes := p.OnTakeDamage(&ActorContext{ActorID: 101, Killed: true, CDRPct: 0.2}, 201, 5000, false)
	if len(killRes.Cooldowns) != 1 || killRes.Cooldowns[0].SlotNo != 10 || killRes.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R death cleanup starting 8000ms (10s*0.8) Slot 10 CD, got %+v", killRes.Cooldowns)
	}
	if len(killRes.Buffs) != 2 || !killRes.Buffs[0].Remove || !killRes.Buffs[1].Remove {
		t.Fatalf("expected 327401+327402 removed on R caster death, got %+v", killRes.Buffs)
	}
	deadHit := p.OnBulletHit(&ActorContext{ActorID: 101, AttackerDead: true, SourceGen: ctx.SourceGen}, pumpkinRBulletID, 201)
	if deadHit.HealSelfMissingPct != 0 {
		t.Fatalf("expected dead caster NOT to receive R missing-HP heal, got %+v", deadHit)
	}

	// CooldownFreezeBehavior + RoundReset
	ctx2 := makePumpkinCtx(101, 1, 500, 500)
	p.OnSpawn(ctx2)
	p.OnUseSkill(ctx2, 1, 0, 700, 500) // eCount=1, nextCharge=+8000, gap=+4000
	snap := p.SnapshotCooldowns(now + 1000)
	now += 15000
	rest := p.RestoreCooldowns(snap, now)
	if len(rest) != 1 || rest[0].Count != 1 || rest[0].CooldownMS != 3000 {
		t.Fatalf("expected Snapshot/RestoreCooldowns to freeze E charge/gap timers, got %+v", rest)
	}
	roundCtx := *ctx2
	roundCtx.RoundReset = true
	p.OnSpawn(&roundCtx)
	spRound := p.OnSpawnResult(&roundCtx)
	if spRound.Cooldowns[0].Count != 2 || spRound.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected RoundReset to reset E charges to 2 and clear active CD, got %+v", spRound.Cooldowns)
	}
}
