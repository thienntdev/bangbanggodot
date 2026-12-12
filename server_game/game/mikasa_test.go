package game

import (
	"testing"
	"time"
)

func TestMikasaRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(mkTankID)
	mk, ok := beh.(*MikasaBehavior)
	if !ok {
		t.Fatalf("expected *MikasaBehavior for %d, got %T", mkTankID, beh)
	}
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mkTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(mkTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	mk.OnSpawn(ctx)

	// Spawn passive + initial charges
	sp := mk.OnSpawnResult(ctx)
	if len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != mkPassiveID || len(sp.Cooldowns) != 2 {
		t.Fatalf("expected passive 352101 and E/Space charge cooldowns on spawn, got %+v", sp)
	}

	// 1. Basic attack + OnBulletHit +5 MP
	basic := mk.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mkBasicAttack {
		t.Fatalf("unexpected basic attack: %+v", basic)
	}
	if hit := mk.OnBulletHit(ctx, mkBasicAttack, 202); hit.MPGain != 5 {
		t.Fatalf("expected +5 MP on basic hit, got %+v", hit)
	}

	// 2. E (352201) wall hook pull (IgnoreActors + HasCount=2) + Space crit while flying (StructureDmgMult=0.75)
	ctxWall := *ctx
	ctxWall.Walls = []WallRect{{Left: 800, Top: 400, Right: 900, Bottom: 600}}
	eRes := mk.OnUseSkill(&ctxWall, 1, 0, 1000, 500)
	if len(eRes.Fires) != 1 || eRes.Fires[0].Template != mkBulletHook || !eRes.Fires[0].IgnoreActors || len(eRes.Delayed) != 1 {
		t.Fatalf("expected wall hook dash delayed action with IgnoreActors, got %+v", eRes)
	}
	if len(eRes.Cooldowns) != 1 || !eRes.Cooldowns[0].HasCount || eRes.Cooldowns[0].Count != 2 {
		t.Fatalf("expected E HasCount=2 after 1 cast, got %+v", eRes.Cooldowns)
	}
	eDash := eRes.Delayed[0].Run()
	if len(eDash.Moves) != 1 || len(eDash.AreaHits) != 0 || len(eDash.Delayed) != 1 || eDash.Delayed[0].DelayMS != 20 {
		t.Fatalf("expected E dash to schedule 20ms sweep step instead of t=0 AreaHits, got %+v", eDash)
	}

	spCrit := mk.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spCrit.AreaHits) != 1 || !spCrit.AreaHits[0].ForceCrit || spCrit.AreaHits[0].DamageMult != 1.0 || spCrit.AreaHits[0].Lifesteal != 0.50 || spCrit.AreaHits[0].StructureDmgMult != 0.75 {
		t.Fatalf("expected Space 1.0x + ForceCrit (2.0x total crit) + StructureDmgMult 0.75 while flying, got %+v", spCrit)
	}
	if len(spCrit.Cooldowns) != 1 || !spCrit.Cooldowns[0].HasCount || spCrit.Cooldowns[0].Count != 2 {
		t.Fatalf("expected Space HasCount=2 after 1 cast, got %+v", spCrit.Cooldowns)
	}

	// Charge regeneration on OnTick after 4000ms
	future := time.Now().UnixMilli() + 5000
	regen := mk.OnTick(ctx, future)
	if len(regen.Cooldowns) != 2 || regen.Cooldowns[0].Count != 3 || regen.Cooldowns[1].Count != 3 {
		t.Fatalf("expected E & Space charges to regen to 3, got %+v", regen.Cooldowns)
	}

	// 3. R (352401): NO 7s CD on cast; dashes 336px OPPOSITE cursor (800 -> 164); starts 7000ms CD ONLY when shield breaks/expires
	rRes := mk.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.CleanseCC || len(rRes.Cooldowns) != 0 || len(rRes.Delayed) != 1 || rRes.Delayed[0].DelayMS != 150 {
		t.Fatalf("unexpected R windup (must not start 7s CD on cast): %+v", rRes)
	}
	rExec := rRes.Delayed[0].Run()
	if rExec.MPGain != 75 || len(rExec.Shields) != 1 || rExec.Shields[0].MaxHPPct != 0.25 || len(rExec.Delayed) != 1 {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}
	if len(rExec.Moves) != 1 || rExec.Moves[0].DestX != 164 || rExec.Moves[0].DestY != 500 {
		t.Fatalf("expected R to dash backward 336px (500 -> 164) opposite cursor (800,500), got %+v", rExec.Moves)
	}
	// Shield break triggers 7000ms CD and clears reload buffs
	ctxBreak := *ctx
	ctxBreak.ShieldBroken = true
	brk := mk.OnTakeDamage(&ctxBreak, 202, 500, true)
	if len(brk.Cooldowns) != 1 || brk.Cooldowns[0].CooldownMS != 7000 || len(brk.Buffs) != 4 {
		t.Fatalf("expected R 7000ms CD on shield break, got %+v", brk)
	}
}

func TestMikasaParityFixes_SkinHookGuardCleanseAndShieldExpiry(t *testing.T) {
	// 1. Skin 10648 (2907813 Xạ Thủ Bóng Đêm) translates skills & buffs to 474*
	ext := SkinExternalID(2907813)
	if ext != 10648 {
		t.Fatalf("expected skin item 2907813 -> ext 10648, got ext=%d", ext)
	}
	for base, want := range map[uint32]uint32{
		352100: 474100, 352101: 474101, 352201: 474201,
		352301: 474301, 352401: 474401, 352501: 474501, 352601: 474601,
	} {
		if got := TranslateSkinSkill(10648, base); got != want {
			t.Fatalf("TranslateSkinSkill(10648, %d) = %d, want %d", base, got, want)
		}
	}
	for base, want := range map[uint32]uint32{
		352101: 474101, 352302: 474302, 352404: 474404, 352406: 474406, 352502: 474502, 352602: 474602,
	} {
		if got := TranslateSkinBuff(10648, base); got != want {
			t.Fatalf("TranslateSkinBuff(10648, %d) = %d, want %d", base, got, want)
		}
	}

	// 2. start == dest guard blocks slots 0, 1, 10 but allows Space (slot 2)
	mk := NewTankBehavior(mkTankID).(*MikasaBehavior)
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mkTankID,
		Camp:    1,
		PosX:    200,
		PosY:    200,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Walls:   []WallRect{{Left: 450, Top: 100, Right: 500, Bottom: 300}},
	}
	mk.OnSpawn(ctx)
	for _, slot := range []uint8{0, 1, 10} {
		if res := mk.OnUseSkill(ctx, slot, 0, 200, 200); res.HasEffects() {
			t.Fatalf("expected slot %d to reject start == dest, got %+v", slot, res)
		}
	}
	spSame := mk.OnUseSkill(ctx, 2, 0, 200, 200)
	if len(spSame.AreaHits) != 1 || !spSame.AreaHits[0].NPCLifesteal {
		t.Fatalf("expected Space at start == dest with NPCLifesteal=true, got %+v", spSame)
	}

	// 3. E hook stops visually at wall latch (450, 200), tracks OnSpawned bulletID, and R cancels it + roots 150ms
	eRes := mk.OnUseSkill(ctx, 1, 0, 600, 200)
	if len(eRes.Fires) != 1 || eRes.Fires[0].DestX != 450 || eRes.Fires[0].DestY != 200 || eRes.Fires[0].OnSpawned == nil {
		t.Fatalf("expected E hook Dest=(450,200) at wall latch with OnSpawned, got %+v", eRes.Fires)
	}
	eRes.Fires[0].OnSpawned(777)

	rCast := mk.OnUseSkill(ctx, 10, 0, 100, 200)
	if len(rCast.Objects) != 1 || !rCast.Objects[0].Remove || rCast.Objects[0].ObjectID != 777 {
		t.Fatalf("expected R cancel to remove active hook bullet 777, got %+v", rCast.Objects)
	}
	if len(rCast.Moves) != 1 || rCast.Moves[0].MoveType != 5 || rCast.Moves[0].Speed != 0 {
		t.Fatalf("expected MoveType=5 stop during R 150ms windup, got %+v", rCast.Moves)
	}
	rExec := rCast.Delayed[0].Run()
	rExp := rExec.Delayed[0].Run()
	if len(rExp.Shields) != 1 || rExp.Shields[0].MaxHPPct != -0.25 {
		t.Fatalf("expected 4000ms R expiry to clear remaining shield (-0.25 MaxHP), got %+v", rExp.Shields)
	}

	// 4. Cleanse removes enemy Aspect=1 CC (EffectType 36 root) while preserving self passive (352101)
	bs := NewBattleState(60000)
	bs.AddMember(101, 2850, 1, mkTankID, 200, 200)
	bs.AddMember(201, 3000, 2, 10000001, 500, 200)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: mkPassiveID, InstID: mkPassiveID, Stacks: 1}, 101, 1000)
	bs.States[101].ActiveBuffs[999001] = ActiveBuff{
		TemplateID: 999001, InstID: 999001, CasterID: 201, EffectType: BuffEffectRoot, Aspect: 1, ExpiresAt: 999999,
	}
	removed := bs.Cleanse(101, 1000)
	if len(removed) != 1 || removed[0].InstID != 999001 {
		t.Fatalf("expected Cleanse to remove hostile Aspect=1 root 999001, got %+v", removed)
	}
	if _, ok := bs.States[101].ActiveBuffs[mkPassiveID]; !ok {
		t.Fatalf("expected passive 352101 to remain after Cleanse")
	}

	// 5. Space NPCLifesteal heals 50% of damage dealt to enemy PvE minion / turret
	bs.States[101].HP = 1000
	bs.NPCs = map[uint32]*MapNPC{
		40001: {ID: 40001, Type: 4, Camp: 2, X: 250, Y: 200, HP: 1000, MaxHP: 1000, Alive: true},
	}
	pos := map[uint32]*MemberPos{101: {X: 200, Y: 200}, 201: {X: 1500, Y: 1500}}
	bs.ApplyAreaHit(101, 1, AreaHitEvent{
		Shape: "circle", Template: mkSkillSpace, StartX: 200, StartY: 200, DestX: 200, DestY: 200,
		Radius: 144, School: "physical", DamageMult: 1.0, Lifesteal: 0.50, NPCLifesteal: true, StructureDmgMult: 0.75,
	}, pos, 1000)
	if bs.States[101].HP <= 1000 {
		t.Fatalf("expected Space NPCLifesteal to heal Mikasa when hitting enemy NPC, HP=%d", bs.States[101].HP)
	}
}

func TestMikasaInverseArmorPassive(t *testing.T) {
	lowArmor := CalculateDamage(DamageParams{
		Raw: 200, School: "physical", TargetArmor: 0, InverseArmor: true,
	})
	highArmor := CalculateDamage(DamageParams{
		Raw: 200, School: "physical", TargetArmor: 300, InverseArmor: true,
	})
	if lowArmor != 200 || highArmor != 300 {
		t.Fatalf("expected InverseArmor (300 armor -> 1+300/(300+300)=1.5x = 300, 0 armor -> 200), got low=%.1f high=%.1f", lowArmor, highArmor)
	}

	// Verify flying Space deals exact 2.0x crit (NOT 4.0x) and InverseArmor works on armored NPC turrets
	bs := NewBattleState(60000)
	bs.AddMember(101, 2850, 1, mkTankID, 200, 200)
	bs.AddMember(201, 5000, 2, 10000001, 250, 200) // Iron Man enemy (0 armor test via Attack=186)
	bs.NPCs = map[uint32]*MapNPC{
		40001: {ID: 40001, Type: 4, Camp: 2, X: 250, Y: 200, HP: 5000, MaxHP: 5000, Armor: 300, Alive: true},
	}
	mk2 := NewTankBehavior(mkTankID).(*MikasaBehavior)
	ctx2 := &ActorContext{
		ActorID: 101, TankID: mkTankID, Camp: 1, PosX: 200, PosY: 200, Config: GetTankConfig(mkTankID),
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Walls:  []WallRect{{Left: 450, Top: 100, Right: 500, Bottom: 300}},
	}
	mk2.OnSpawn(ctx2)
	e2 := mk2.OnUseSkill(ctx2, 1, 0, 500, 200)
	e2.Delayed[0].Run() // sets flyUntilMS (352502)
	sp2 := mk2.OnUseSkill(ctx2, 2, 0, 200, 200)
	pos := map[uint32]*MemberPos{101: {X: 200, Y: 200}, 201: {X: 250, Y: 200}}
	resFly, _ := bs.ApplyAreaHit(101, 1, sp2.AreaHits[0], pos, 1000)
	if len(resFly.HpDeltas) == 0 || !resFly.HpDeltas[0].Crit {
		t.Fatalf("expected flying Space to mark HpDelta.Crit=true, got %+v", resFly.HpDeltas)
	}
	// vs Turret (Armor=300): 186 * 2.0 (crit) * 0.75 (structure) * 1.5 (inverse armor 300) = ~418 (NOT 4x = ~837)
	turretDmg := 5000 - bs.NPCs[40001].HP
	if turretDmg < 400 || turretDmg > 450 {
		t.Fatalf("expected flying Space vs 300-armor turret to deal ~418 (2x crit * 0.75 * 1.5), got %d", turretDmg)
	}
}

func TestMikasaHookBlockAndSpaceStackScaling(t *testing.T) {
	mk := NewTankBehavior(10000078)
	ctx := &ActorContext{
		ActorID: 101,
		PosX:    200,
		PosY:    200,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Walls: []WallRect{
			{Left: 450, Top: 100, Right: 500, Bottom: 300},
		},
	}
	mk.OnSpawn(ctx)

	// Cast E toward wall -> hookUntilMS blocks Space (slot 2), but R (slot 10) cancels hook
	eRes := mk.OnUseSkill(ctx, 1, 0, 600, 200)
	if len(eRes.Fires) != 1 || !eRes.Fires[0].ThroughWalls || eRes.Fires[0].LifeMS <= 0 {
		t.Fatalf("expected E hook fire with ThroughWalls & LifeMS, got %+v", eRes.Fires)
	}
	spBlocked := mk.OnUseSkill(ctx, 2, 0, 200, 200)
	if len(spBlocked.AreaHits) != 0 {
		t.Fatalf("expected Space to be blocked while hook is flying, got %+v", spBlocked)
	}
	rCancel := mk.OnUseSkill(ctx, 10, 0, 100, 200)
	if !rCancel.CleanseCC || len(rCancel.Buffs) < 2 || len(rCancel.Skills) != 1 || rCancel.Skills[0].Ready != 1 {
		t.Fatalf("expected R to cancel active hook and start windup (Ready=1), got %+v", rCancel)
	}
	rExec := rCancel.Delayed[0].Run()
	if len(rExec.Skills) != 1 || rExec.Skills[0].Ready != 0 {
		t.Fatalf("expected R exec to emit Ready=0, got %+v", rExec.Skills)
	}

	// Verify 3-stack Space mark scaling (1.25x / 1.50x / 1.75x) via BattleState
	bs := NewBattleState(60000)
	bs.AddMember(101, 2850, 1, 10000078, 200, 200)
	bs.AddMember(201, 5000, 2, 10000001, 250, 200)
	bs.States[201].ActiveBuffs = map[uint32]ActiveBuff{
		352302: {TemplateID: 352302, InstID: 352302, Stacks: 3, ExpiresAt: 999999},
	}
	pos := map[uint32]*MemberPos{101: {X: 200, Y: 200}, 201: {X: 250, Y: 200}}
	res, _ := bs.ApplyAreaHit(101, 1, AreaHitEvent{
		Shape: "circle", Template: 352301, StartX: 200, StartY: 200, DestX: 200, DestY: 200,
		Radius: 144, School: "physical", DamageMult: 1.0, MarkBuff: 352302, MarkBonusPerStack: 0.25,
	}, pos, 1000)
	if len(res.HpChanges) != 1 {
		t.Fatalf("expected HpChanges for 3-stack Space mark hit")
	}
	// Compare with 0-stack hit
	bs.States[201].HP = 5000
	delete(bs.States[201].ActiveBuffs, 352302)
	res0, _ := bs.ApplyAreaHit(101, 1, AreaHitEvent{
		Shape: "circle", Template: 352301, StartX: 200, StartY: 200, DestX: 200, DestY: 200,
		Radius: 144, School: "physical", DamageMult: 1.0, MarkBuff: 352302, MarkBonusPerStack: 0.25,
	}, pos, 1000)
	dmg3 := 5000 - res.HpChanges[0].HP
	dmg0 := 5000 - res0.HpChanges[0].HP
	if dmg3 < int32(float64(dmg0)*1.70) {
		t.Fatalf("expected 3-stack Space mark to deal ~1.75x dmg (dmg0=%d, dmg3=%d)", dmg0, dmg3)
	}
}

func TestMikasaEHookTargetsAndFullRangeRay(t *testing.T) {
	mk := NewTankBehavior(mkTankID).(*MikasaBehavior)

	// 1. Short cursor aim (350, 200) at 150px still projects full 720px to hit wall at x=700,
	//    ignores -2 water-only wall in DashWalls, and emits Blow=true at hookDelay.
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mkTankID,
		Camp:    1,
		PosX:    200,
		PosY:    200,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		BulletWalls: []WallRect{
			{Left: 700, Top: 100, Right: 750, Bottom: 300},
		},
		DashWalls: []WallRect{
			{Left: 700, Top: 100, Right: 750, Bottom: 300},
		},
	}
	mk.OnSpawn(ctx)
	eRes := mk.OnUseSkill(ctx, 1, 0, 350, 200)
	if len(eRes.Fires) != 1 || eRes.Fires[0].DestX != 700 || eRes.Fires[0].DestY != 200 || !eRes.Fires[0].SkipCollision {
		t.Fatalf("expected short-aim E hook to project 720px and latch wall at (700,200), got %+v", eRes.Fires)
	}
	eRes.Fires[0].OnSpawned(901)
	eDash := eRes.Delayed[0].Run()
	if len(eDash.Objects) != 1 || !eDash.Objects[0].Remove || !eDash.Objects[0].Blow || eDash.Objects[0].ObjectID != 901 {
		t.Fatalf("expected latch to emit Blow=true for hook 901, got %+v", eDash.Objects)
	}
	if len(eDash.Moves) != 1 || eDash.Moves[0].DestX >= 700 {
		t.Fatalf("expected dash DestX clipped before wall edge (<700), got %+v", eDash.Moves)
	}
	// Step through the 20ms dash ticks until endAt -> final step expires hook rope 901 (Blow=false)
	eEnd := mk.runDashStep(mk.dash, mk.dash.endAt)
	if len(eEnd.Objects) != 1 || !eEnd.Objects[0].Remove || eEnd.Objects[0].Blow || eEnd.Objects[0].ObjectID != 901 {
		t.Fatalf("expected dash end to expire hook 901 (Blow=false), got %+v", eEnd.Objects)
	}

	// 2. Static -2 water in DashWalls alone does NOT trigger a hook latch (miss -> 720px fly, no Moves)
	ctxWater := *ctx
	ctxWater.BulletWalls = []WallRect{} // no solid walls / NPCs / dynamic walls
	ctxWater.DashWalls = []WallRect{{Left: 400, Top: 100, Right: 500, Bottom: 300}}
	eMiss := mk.OnUseSkill(&ctxWater, 1, 0, 350, 200)
	if len(eMiss.Fires) != 1 || eMiss.Fires[0].DestX != 920 || eMiss.Fires[0].ThroughWalls {
		t.Fatalf("expected E hook over -2 water without solid wall to miss at 920 (720px), got %+v", eMiss.Fires)
	}
	missEnd := eMiss.Delayed[0].Run()
	if len(missEnd.Moves) != 0 {
		t.Fatalf("expected missed hook over -2 water not to dash, got %+v", missEnd.Moves)
	}

	// 3. SkillWallsSnapshot includes alive static NPCs (allies, enemies, crates) + DynamicWalls, excludes dead/PvE creeps/-2 water
	bs := NewBattleState(60000)
	bs.Walls = []WallRect{{Left: 100, Top: 100, Right: 148, Bottom: 148}}
	bs.MoveWalls = append([]WallRect{{Left: 200, Top: 100, Right: 248, Bottom: 148}}, bs.Walls...)
	bs.NPCs = map[uint32]*MapNPC{
		(14 << 24) | 1: {ID: (14 << 24) | 1, Type: 4, Camp: 1, X: 500, Y: 200, Width: 72, Height: 72, Alive: true},  // ally turret
		(14 << 24) | 2: {ID: (14 << 24) | 2, Type: 1, Camp: 0, X: 700, Y: 200, Width: 48, Height: 48, Alive: false}, // dead crate
		(14 << 24) | 3: {ID: (14 << 24) | 3, Type: 52, Camp: 0, X: 800, Y: 200, Width: 48, Height: 48, Alive: true}, // marker
		(5 << 26) | 1:  {ID: (5 << 26) | 1, Type: 4, Camp: 2, X: 900, Y: 200, Width: 48, Height: 48, Alive: true},   // PvE mob
	}
	nowMS := time.Now().UnixMilli()
	bs.AddDynamicWaterWall(1000, 200, 72, 4000, nowMS)
	bWalls, dWalls := bs.SkillWallsSnapshot(nowMS)
	if len(bWalls) != 3 { // 1 solid wall + 1 alive ally turret + 1 dynamic water wall
		t.Fatalf("expected 3 hookable BulletWalls (solid + ally turret + dynamic water), got %d: %+v", len(bWalls), bWalls)
	}
	if len(dWalls) != 4 { // 2 MoveWalls + 1 alive ally turret + 1 dynamic water wall
		t.Fatalf("expected 4 DashWalls, got %d: %+v", len(dWalls), dWalls)
	}
}

func TestMikasaCCInterruptAndPostLatchImmunity(t *testing.T) {
	mk := NewTankBehavior(mkTankID).(*MikasaBehavior)
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mkTankID,
		Camp:    1,
		PosX:    200,
		PosY:    200,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		BulletWalls: []WallRect{
			{Left: 700, Top: 100, Right: 750, Bottom: 300},
		},
		DashWalls: []WallRect{
			{Left: 700, Top: 100, Right: 750, Bottom: 300},
		},
	}
	mk.OnSpawn(ctx)

	// 1. CC during E hook flight (before wall latch) cancels hook, removes rope & root 352201, and invalidates Delayed dash
	eRes := mk.OnUseSkill(ctx, 1, 0, 700, 200)
	eRes.Fires[0].OnSpawned(811)
	ccCtx := *ctx
	ccCtx.Controlled = true
	ccRes := mk.OnTick(&ccCtx, time.Now().UnixMilli()+50)
	if len(ccRes.Objects) != 1 || !ccRes.Objects[0].Remove || ccRes.Objects[0].ObjectID != 811 {
		t.Fatalf("expected CC during E hook flight to expire hook rope 811, got %+v", ccRes.Objects)
	}
	if len(ccRes.Buffs) != 1 || !ccRes.Buffs[0].Remove || ccRes.Buffs[0].InstID != mkBuffHookRoot {
		t.Fatalf("expected CC during E hook flight to remove root 352201, got %+v", ccRes.Buffs)
	}
	if dashCancelled := eRes.Delayed[0].Run(); dashCancelled.HasEffects() {
		t.Fatalf("expected cancelled E hook delayed dash to produce no effects, got %+v", dashCancelled)
	}

	// 2. CC during R 150ms windup cancels windup, emits 1583 SkillStop, removes 352201, and invalidates R Delayed exec
	rRes := mk.OnUseSkill(ctx, 10, 0, 100, 200)
	ccR := mk.OnTick(&ccCtx, time.Now().UnixMilli()+50)
	if len(ccR.SkillStops) != 1 || ccR.SkillStops[0].SkillID != mkSkillR {
		t.Fatalf("expected CC during R windup to emit 1583 SkillStop for 352401, got %+v", ccR.SkillStops)
	}
	if rCancelled := rRes.Delayed[0].Run(); rCancelled.HasEffects() {
		t.Fatalf("expected cancelled R delayed exec to produce no effects, got %+v", rCancelled)
	}

	// 3. E latch -> R preserves 352502 Space crit window within 1s, and skin 474601/475601 keeps CC immunity
	e2 := mk.OnUseSkill(ctx, 1, 0, 700, 200)
	dash2 := e2.Delayed[0].Run()
	if !dash2.HasEffects() {
		t.Fatalf("expected E2 latch to succeed")
	}
	r2 := mk.OnUseSkill(ctx, 10, 0, 100, 200)
	r2.Delayed[0].Run()
	sp := mk.OnUseSkill(ctx, 2, 0, 200, 200)
	if len(sp.AreaHits) != 1 || !sp.AreaHits[0].ForceCrit {
		t.Fatalf("expected Space crit window 352502 to remain active after R within 1s, got %+v", sp.AreaHits)
	}
	bs := NewBattleState(60000)
	bs.AddMember(101, 2850, 1, mkTankID, 200, 200)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: 474601, InstID: 474601, Stacks: 1, DurationMS: 1000}, 101, 1000)
	if !bs.IsCCImmune(101, 1200) {
		t.Fatalf("expected translated Mikasa dash buff 474601 to grant CC immunity")
	}
}

func TestMikasaEDashSweepIncrementalHitsAndCancel(t *testing.T) {
	mk := NewTankBehavior(mkTankID).(*MikasaBehavior)
	ctx := &ActorContext{
		ActorID: 101,
		TankID:  mkTankID,
		Camp:    1,
		PosX:    200,
		PosY:    200,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Walls:   []WallRect{{Left: 800, Top: 100, Right: 850, Bottom: 300}},
	}
	mk.OnSpawn(ctx)

	eRes := mk.OnUseSkill(ctx, 1, 0, 800, 200)
	if len(eRes.Delayed) != 1 {
		t.Fatalf("expected E hook delayed latch, got %+v", eRes)
	}
	eDash := eRes.Delayed[0].Run()
	if len(eDash.Delayed) != 1 || eDash.Delayed[0].DelayMS != 20 || mk.dash == nil {
		t.Fatalf("expected E dash to schedule 20ms runDashStep, got %+v dash=%+v", eDash, mk.dash)
	}
	d := mk.dash
	t0 := d.startAt
	dashDur := d.endAt - d.startAt

	bs := NewBattleState(60000)
	bs.AddMember(101, 2850, 1, mkTankID, 200, 200)
	bs.AddMember(201, 5000, 2, 10000001, 450, 200) // mid-path enemy
	bs.AddMember(202, 5000, 2, 10000001, 750, 200) // near-endpoint enemy

	pos := map[uint32]*MemberPos{
		101: {X: 200, Y: 200},
		201: {X: 450, Y: 200},
		202: {X: 750, Y: 200},
	}

	// Early 20ms tick (~12px moved): neither 201 (450px) nor 202 (750px) should be hit yet
	earlyStep := mk.runDashStep(d, t0+20)
	if len(earlyStep.AreaHits) != 1 || len(earlyStep.Delayed) != 1 || earlyStep.Delayed[0].DelayMS != 20 {
		t.Fatalf("expected early 20ms step to continue with 20ms schedule, got %+v", earlyStep)
	}
	bs.ApplyAreaHit(101, 1, earlyStep.AreaHits[0], pos, t0+20)
	if bs.States[201].HP != 5000 || bs.States[202].HP != 5000 {
		t.Fatalf("expected early 20ms E step NOT to hit distant targets yet, 201=%d 202=%d", bs.States[201].HP, bs.States[202].HP)
	}

	// Mid step (55% through dash -> ~510px): passes 201 (hits + OnHitBuffs 352602), still far from 202
	midStep := mk.runDashStep(d, t0+(dashDur*55)/100)
	if len(midStep.AreaHits) != 1 || len(midStep.AreaHits[0].OnHitBuffs) != 1 || midStep.AreaHits[0].OnHitBuffs[0] != mkBuffFlySlow {
		t.Fatalf("expected mid step AreaHit with 352602 slow, got %+v", midStep)
	}
	_, hitPlayers := bs.ApplyAreaHit(101, 1, midStep.AreaHits[0], pos, t0+(dashDur*55)/100)
	if len(hitPlayers) != 1 || hitPlayers[0] != 201 || bs.States[201].HP >= 5000 || bs.States[202].HP != 5000 {
		t.Fatalf("expected mid step to hit 201 only (HP=%d) and not 202 (HP=%d), hits=%v", bs.States[201].HP, bs.States[202].HP, hitPlayers)
	}
	hpAfterFirstHit := bs.States[201].HP

	// Next 20ms step covering same range must NOT re-hit 201 thanks to HitSet deduplication
	recheckStep := mk.runDashStep(d, t0+(dashDur*55)/100+20)
	bs.ApplyAreaHit(101, 1, recheckStep.AreaHits[0], pos, t0+(dashDur*55)/100+20)
	if bs.States[201].HP != hpAfterFirstHit {
		t.Fatalf("expected E sweep HitSet to hit 201 at most once, HP changed %d -> %d", hpAfterFirstHit, bs.States[201].HP)
	}

	// Simulate R cancel before Mikasa reaches 202 -> subsequent 20ms step yields empty ActionResult and 202 stays untouched
	mk.OnUseSkill(ctx, 10, 0, 100, 200)
	if cancelledStep := mk.runDashStep(d, t0+dashDur); cancelledStep.HasEffects() {
		t.Fatalf("expected R cancel to stop pending 20ms E dash steps, got %+v", cancelledStep)
	}
	if bs.States[202].HP != 5000 {
		t.Fatalf("expected cancelled E dash NOT to hit 202, HP=%d", bs.States[202].HP)
	}

	// Fresh E dash running to completion (now >= endAt) expires hook line and removes 352601
	mk2 := NewTankBehavior(mkTankID).(*MikasaBehavior)
	mk2.OnSpawn(ctx)
	eRes2 := mk2.OnUseSkill(ctx, 1, 0, 800, 200)
	eRes2.Fires[0].OnSpawned(902)
	eRes2.Delayed[0].Run()
	d2 := mk2.dash
	endStep := mk2.runDashStep(d2, d2.endAt)
	if len(endStep.Objects) != 1 || !endStep.Objects[0].Remove || endStep.Objects[0].ObjectID != 902 {
		t.Fatalf("expected final dash step to expire hook rope 902, got %+v", endStep.Objects)
	}
	if len(endStep.Delayed) != 0 || len(endStep.Buffs) != 1 || !endStep.Buffs[0].Remove || endStep.Buffs[0].InstID != mkBuffFlyCol {
		t.Fatalf("expected final 20ms E step at endAt to stop scheduling and remove 352601, got %+v", endStep)
	}
}
