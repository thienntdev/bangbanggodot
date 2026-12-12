package game

import (
	"testing"
)

func newHuluTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1014,
		TankID:  10000037,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000037),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestHuluRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000037)
	if _, ok := beh.(*HuluBehavior); !ok {
		t.Fatalf("expected *HuluBehavior for 10000037, got %T", beh)
	}
	cfg := GetTankConfig(10000037)
	if cfg == nil {
		t.Fatal("missing tank config for 10000037")
	}
	if cfg.Combat.EnergyAtk != 227 || cfg.Combat.EnergyPen != 31 || cfg.HP != 2525 {
		t.Fatalf("unexpected Hulu stats: %+v", cfg.Combat)
	}
}

func TestHuluPassiveEShieldConvertSpaceAndRTurret(t *testing.T) {
	ctx := newHuluTestCtx()
	beh := NewTankBehavior(10000037).(*HuluBehavior)
	beh.OnSpawn(ctx)

	// 0. OnSpawnResult + Basic attack 311100: energy 1.0x, BypassMPCost, Slot 0 ExactCooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != huluPassiveBuff {
		t.Fatalf("expected passive buff 311101 on spawn, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 ||
		len(b.Cooldowns) != 1 || b.Cooldowns[0].SlotNo != 0 || b.Cooldowns[0].CooldownMS != 670 || !b.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (311201): 2.25 * 227 = 511 timed shield + 4 buffs
	eRes := beh.OnUseSkill(ctx, 1, ctx.ActorID, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Shields) != 1 || eRes.Shields[0].Amount != 511 || eRes.Shields[0].DurationMS != 6000 || len(eRes.Buffs) != 4 {
		t.Fatalf("unexpected E shield cast: %+v", eRes)
	}

	// E conversion tick after 1200ms: converts 0.45 * 227 = 102 shield to heal via AreaHitEvent
	beh.mu.Lock()
	tConv := beh.eNextConvertMS
	beh.mu.Unlock()
	tkConv := beh.OnTick(ctx, tConv)
	if len(tkConv.Shields) != 1 || tkConv.Shields[0].Amount != -102 || len(tkConv.AreaHits) != 1 || tkConv.AreaHits[0].AllyHealMult <= 0 {
		t.Fatalf("expected E shield conversion tick, got %+v", tkConv)
	}

	// 2. Space (311301): places 4000ms SceneItem + immediate AreaHit AllyBuffs (311312, 311313)
	sp := beh.OnUseSkill(ctx, 2, 0, 600, 500)
	if !sp.BypassMPCost || len(sp.Objects) != 1 || sp.Objects[0].Template != huluSkillSpace || sp.Objects[0].LifeMS != 4000 || len(sp.AreaHits) != 1 || len(sp.AreaHits[0].AllyBuffs) != 2 {
		t.Fatalf("unexpected Space cast: %+v", sp)
	}
	beh.mu.Lock()
	tSp := beh.spaceNextHealMS
	beh.mu.Unlock()
	tkSp := beh.OnTick(ctx, tSp)
	if len(tkSp.AreaHits) != 1 || tkSp.AreaHits[0].AllyHealMult != 0.5 || len(tkSp.AreaHits[0].AllyBuffs) != 2 {
		t.Fatalf("expected Space heal & DR/CC-immune refresh AreaHit on tick, got %+v", tkSp)
	}

	// 3. R (311401): places 10000ms turret object & fires 0.5x energy ray on tick
	rRes := beh.OnUseSkill(ctx, 10, 0, 700, 500)
	if !rRes.BypassMPCost || len(rRes.Objects) != 1 || rRes.Objects[0].Template != huluSkillR || rRes.Objects[0].LifeMS != 10000 {
		t.Fatalf("unexpected R turret placement: %+v", rRes)
	}
	beh.mu.Lock()
	tTurret := beh.turretNextTickMS
	beh.mu.Unlock()
	tkTurret := beh.OnTick(ctx, tTurret)
	if len(tkTurret.Fires) != 1 || tkTurret.Fires[0].Template != huluTurretRay || tkTurret.Fires[0].DamageMult != 0.5 || tkTurret.Fires[0].School != "energy" {
		t.Fatalf("expected R turret fire on tick, got %+v", tkTurret)
	}

	// Turret hit applies stackable slow 311412 (Stacks: 0)
	hit := beh.OnBulletHit(ctx, huluTurretRay, 2002)
	if len(hit.Buffs) != 1 || hit.Buffs[0].TemplateID != huluBuffRSlow || hit.Buffs[0].Stacks != 0 {
		t.Fatalf("expected stackable slow buff 311412 on turret ray hit, got %+v", hit)
	}

	// 4. Passive Hóa Sinh Thuật (311111) every 3000ms
	beh.mu.Lock()
	tPass := beh.passiveNextMS
	beh.mu.Unlock()
	tkPass := beh.OnTick(ctx, tPass)
	foundPass := false
	for _, ah := range tkPass.AreaHits {
		if ah.Template == huluPassiveHeal && ah.AllyHealMult == 0.5 {
			foundPass = true
		}
	}
	if !foundPass || len(tkPass.Skills) == 0 || tkPass.Skills[0].Template != huluPassiveHeal {
		t.Fatalf("expected passive heal 311111 AreaHit on tick, got %+v", tkPass)
	}
}
