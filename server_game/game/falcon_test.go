package game

import (
	"math"
	"testing"
	"time"
)

func newFalconTestContext() (*FalconBehavior, *ActorContext) {
	b := NewTankBehavior(flTankID)
	fl, ok := b.(*FalconBehavior)
	if !ok {
		panic("expected *FalconBehavior")
	}
	cfg := GetTankConfig(flTankID)
	ctx := &ActorContext{
		ActorID: 1002,
		TankID:  flTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	fl.OnSpawn(ctx)
	return fl, ctx
}

func TestFalconRegistration(t *testing.T) {
	b := NewTankBehavior(flTankID)
	if _, ok := b.(*FalconBehavior); !ok {
		t.Fatalf("expected *FalconBehavior for tank %d, got %T", flTankID, b)
	}
}

func TestFalconAmmoReloadAndPrecision(t *testing.T) {
	fl, ctx := newFalconTestContext()

	// Fire 4 basic shots -> 4th hit triggers precision buff 379113
	var hitRes ActionResult
	for i := 0; i < 4; i++ {
		fireRes := fl.OnUseSkill(ctx, 0, 0, 800, 500)
		if len(fireRes.Fires) != 1 || fireRes.MPGain != -10 {
			t.Fatalf("shot %d: expected fire with -10 MP, got %+v", i, fireRes)
		}
		hitRes = fl.OnBulletHit(ctx, flBasicAttack, 2001)
	}
	foundMax := false
	for _, b := range hitRes.Buffs {
		if b.TemplateID == flBuffPrecMax && !b.Remove {
			foundMax = true
		}
	}
	if !foundMax {
		t.Fatalf("expected 4th basic hit to grant precision buff %d, got %+v", flBuffPrecMax, hitRes.Buffs)
	}

	// Drain remaining 60 MP -> 10th shot triggers reload
	for i := 0; i < 6; i++ {
		fl.OnUseSkill(ctx, 0, 0, 800, 500)
	}
	// Next shot blocked while reloading
	blocked := fl.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(blocked.Fires) != 0 {
		t.Fatalf("expected shot blocked when MP < 10")
	}

	// Reload completes after 1000ms
	now := time.Now().UnixMilli()
	tickRes := fl.OnTick(ctx, now+1100)
	if tickRes.MPGain != 100 {
		t.Fatalf("expected reload to restore 100 MP, got %d", tickRes.MPGain)
	}
}

func TestFalconSkillEAndEnhancedShots(t *testing.T) {
	fl, ctx := newFalconTestContext()

	res := fl.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected E cooldown 6000ms, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 || res.Delayed[0].DelayMS != 450 {
		t.Fatalf("expected E 450ms dash reward delay, got %+v", res.Delayed)
	}
	reward := res.Delayed[0].Run()
	if len(reward.SlotSwaps) != 1 || reward.SlotSwaps[0].SkillID != flBasicEnh {
		t.Fatalf("expected slot 0 swap to %d, got %+v", flBasicEnh, reward.SlotSwaps)
	}

	// 5 enhanced shots with 50% lifesteal, 5th swaps back to 379100
	for i := 0; i < 5; i++ {
		s := fl.OnUseSkill(ctx, 0, 0, 800, 500)
		if len(s.Fires) != 1 || s.Fires[0].Template != flBasicEnh || math.Abs(s.Fires[0].Lifesteal-0.5) > 1e-6 {
			t.Fatalf("enhanced shot %d mismatch: %+v", i, s.Fires)
		}
		if i == 4 && (len(s.SlotSwaps) != 1 || s.SlotSwaps[0].SkillID != flBasicAttack) {
			t.Fatalf("expected 5th enhanced shot to restore %d, got %+v", flBasicAttack, s.SlotSwaps)
		}
	}
}

func TestFalconSpaceMarkExplosions(t *testing.T) {
	fl, ctx := newFalconTestContext()

	sp := fl.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Fires) != 1 || !sp.Fires[0].ThroughWalls || math.Abs(sp.Fires[0].DamageMult-1.57) > 1e-6 {
		t.Fatalf("unexpected Space fire: %+v", sp.Fires)
	}

	fl.OnBulletHit(ctx, flSkillSpace, 3001)
	expectedMults := []float64{0.75, 1.00, 1.25, 1.50}
	for i, exp := range expectedMults {
		h := fl.OnBulletHit(ctx, flBasicAttack, 3001)
		if len(h.Delayed) != 1 || h.Delayed[0].DelayMS != 400 {
			t.Fatalf("mark %d expected 400ms delayed explosion, got %+v", i, h.Delayed)
		}
		expRes := h.Delayed[0].Run()
		if len(expRes.AreaHits) != 1 || math.Abs(expRes.AreaHits[0].DamageMult-exp) > 1e-6 {
			t.Fatalf("mark %d expected mult %v, got %+v", i, exp, expRes.AreaHits)
		}
	}
}

func TestFalconSkillRRadar(t *testing.T) {
	fl, ctx := newFalconTestContext()

	r := fl.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Cooldowns) != 1 || r.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected R cooldown 8000ms, got %+v", r.Cooldowns)
	}
	if len(r.Objects) != 1 || r.Objects[0].Template != flObjRadar || r.Objects[0].LifeMS != 5000 {
		t.Fatalf("expected radar object %d for 5000ms, got %+v", flObjRadar, r.Objects)
	}

	now := time.Now().UnixMilli()
	pulse := fl.OnTick(ctx, now+300)
	if len(pulse.AreaHits) != 1 || pulse.AreaHits[0].Radius != 192 || !pulse.AreaHits[0].NoDamage {
		t.Fatalf("expected radar pulse 192px with NoDamage=true, got %+v", pulse.AreaHits)
	}
}

func TestFalconSpawnResult_LowHPPassive_And_EInterrupt(t *testing.T) {
	fl, ctx := newFalconTestContext()
	spawnRes := fl.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 6 || len(spawnRes.SlotSwaps) != 1 || !spawnRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected 6 passive buffs and PreserveCooldown slot swap, got %+v", spawnRes)
	}

	// Low-HP passive (379105/379106): at 50% HP, +0.25 AttrEnergyAtk and +0.25 AttrLifesteal
	bs := NewBattleState(60000)
	bs.AddMember(ctx.ActorID, 2000, 1, flTankID, 500, 500)
	now := time.Now().UnixMilli()
	for _, bf := range spawnRes.Buffs {
		bs.ApplyBuff(bf, ctx.ActorID, now)
	}
	bs.States[ctx.ActorID].HP = 1000
	atkBonus := AttrBonusLocked(bs.States[ctx.ActorID], now, AttrEnergyAtk)
	lsBonus := AttrBonusLocked(bs.States[ctx.ActorID], now, AttrLifesteal)
	if math.Abs(atkBonus-0.25) > 1e-6 || math.Abs(lsBonus-0.25) > 1e-6 {
		t.Fatalf("expected +0.25 EnergyAtk and +0.25 Lifesteal at 50%% HP, got atk=%v ls=%v", atkBonus, lsBonus)
	}

	// E dash + OnTakeDamage CC interrupt cancels 450ms reward & unlocks movement
	eRes := fl.OnUseSkill(ctx, 1, 0, 900, 500)
	if !fl.IsMoveLocked(now + 50) {
		t.Fatalf("expected IsMoveLocked=true during E dash")
	}
	ccRes := fl.OnTakeDamage(&ActorContext{ActorID: ctx.ActorID, PosX: ctx.PosX, PosY: ctx.PosY, Controlled: true}, 999, 10, true)
	if len(ccRes.Moves) != 1 || ccRes.Moves[0].MoveType != 5 || len(ccRes.Buffs) != 2 {
		t.Fatalf("expected MoveType 5 stop and buff removals on CC, got %+v", ccRes)
	}
	if fl.IsMoveLocked(now + 60) {
		t.Fatalf("expected IsMoveLocked=false after CC interrupt")
	}
	if reward := eRes.Delayed[0].Run(); len(reward.SlotSwaps) != 0 {
		t.Fatalf("expected cancelled E dash reward to be empty, got %+v", reward)
	}

	// Death while enhanced (dashActive=false, enhanced>0) still cleans up buff removals & swaps slot 0 -> 379100
	eRes2 := fl.OnUseSkill(ctx, 1, 0, 900, 500)
	_ = eRes2.Delayed[0].Run()
	deathRes := fl.OnTakeDamage(&ActorContext{ActorID: ctx.ActorID, PosX: ctx.PosX, PosY: ctx.PosY, Killed: true}, 999, 9999, true)
	if len(deathRes.SlotSwaps) != 1 || deathRes.SlotSwaps[0].SkillID != flBasicAttack || len(deathRes.Buffs) != 3 {
		t.Fatalf("expected enhanced death cleanup to swap slot 0 -> %d and remove 3 enh buffs, got %+v", flBasicAttack, deathRes)
	}
}

func TestFalconInverseArmorAndEdgeFalloff_BattleState(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(101, 2500, 1, flTankID, 500, 500)
	bs.AddMember(202, 10000, 2, 10000019, 600, 500)
	bs.AddMember(203, 10000, 2, 10000019, 750, 500)
	now := time.Now().UnixMilli()

	// Test 379113 InverseArmor via resolveBulletAttackLocked on basic energy bullet
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: flBuffPrecMax, Stacks: 1, DurationMS: 2000}, 101, now)
	b := &BulletFlight{OwnerID: 101, School: "energy", Basic: true, Power: 200}
	_, _, _, _, _, _, inv := bs.resolveBulletAttackLocked(b, now)
	if !inv {
		t.Fatalf("expected InverseArmor=true when 379113 active on basic energy bullet")
	}
	bSkill := &BulletFlight{OwnerID: 101, School: "energy", Basic: false, Power: 200}
	_, _, _, _, _, _, invSkill := bs.resolveBulletAttackLocked(bSkill, now)
	if invSkill {
		t.Fatalf("expected InverseArmor=false on non-basic bullet")
	}

	// Test EdgeFalloff: 202 at center (dist=0 -> 1.0x), 203 at 150px (dist=150 -> 1 - 0.5*150/192 = 0.609375x)
	hp202Before := bs.States[202].HP
	hp203Before := bs.States[203].HP
	bs.ApplyAreaHit(101, 1, AreaHitEvent{
		Shape:       "circle",
		Template:    flSkillSpace,
		StartX:      600,
		StartY:      500,
		DestX:       600,
		DestY:       500,
		Radius:      192,
		ExactCenter: true,
		School:      "energy",
		DamageMult:  1.0,
		EdgeFalloff: 0.5,
	}, map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		202: {X: 600, Y: 500},
		203: {X: 750, Y: 500},
	}, now)
	loss202 := hp202Before - bs.States[202].HP
	loss203 := hp203Before - bs.States[203].HP
	if loss202 <= 0 || loss203 <= 0 || loss203 >= loss202 {
		t.Fatalf("expected EdgeFalloff center loss (%d) > edge loss (%d) > 0", loss202, loss203)
	}
}
