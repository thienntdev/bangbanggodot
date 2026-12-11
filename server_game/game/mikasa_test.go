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
	if len(eDash.Moves) != 1 || len(eDash.AreaHits) != 1 || eDash.AreaHits[0].DamageMult != 1.0 {
		t.Fatalf("unexpected E dash result: %+v", eDash)
	}

	spCrit := mk.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(spCrit.AreaHits) != 1 || !spCrit.AreaHits[0].ForceCrit || spCrit.AreaHits[0].DamageMult != 2.0 || spCrit.AreaHits[0].Lifesteal != 0.50 || spCrit.AreaHits[0].StructureDmgMult != 0.75 {
		t.Fatalf("expected Space 2.0x ForceCrit + StructureDmgMult 0.75 while flying, got %+v", spCrit)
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

	// 3. R (352401): NO 7s CD on cast; starts 7000ms CD ONLY when shield breaks/expires
	rRes := mk.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.CleanseCC || len(rRes.Cooldowns) != 0 || len(rRes.Delayed) != 1 || rRes.Delayed[0].DelayMS != 150 {
		t.Fatalf("unexpected R windup (must not start 7s CD on cast): %+v", rRes)
	}
	rExec := rRes.Delayed[0].Run()
	if rExec.MPGain != 75 || len(rExec.Shields) != 1 || rExec.Shields[0].MaxHPPct != 0.25 || len(rExec.Delayed) != 1 {
		t.Fatalf("unexpected R exec: %+v", rExec)
	}
	// Shield break triggers 7000ms CD and clears reload buffs
	ctxBreak := *ctx
	ctxBreak.ShieldBroken = true
	brk := mk.OnTakeDamage(&ctxBreak, 202, 500, true)
	if len(brk.Cooldowns) != 1 || brk.Cooldowns[0].CooldownMS != 7000 || len(brk.Buffs) != 4 {
		t.Fatalf("expected R 7000ms CD on shield break, got %+v", brk)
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
