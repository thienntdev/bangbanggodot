package game

import (
	"testing"
)

func newAssassinTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1025,
		TankID:  10000048,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000048),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestAssassinRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000048)
	if _, ok := beh.(*AssassinBehavior); !ok {
		t.Fatalf("expected *AssassinBehavior for 10000048, got %T", beh)
	}
	cfg := GetTankConfig(10000048)
	if cfg == nil {
		t.Fatal("missing tank config for 10000048")
	}
	if cfg.Combat.Attack != 273 || cfg.Combat.Pierce != 49 || cfg.HP != 2175 {
		t.Fatalf("unexpected Assassin stats: %+v", cfg)
	}
}

func TestAssassinEStealthAmbushSpaceRecastRMarkAndKillReset(t *testing.T) {
	ctx := newAssassinTestCtx()
	beh := NewTankBehavior(10000048).(*AssassinBehavior)
	beh.OnSpawn(ctx)

	// 1. E (322201): 12s stealth
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Buffs) != len(asnStealthBuffs) {
		t.Fatalf("unexpected E stealth: %+v", eRes)
	}

	// Basic attack breaks stealth -> grants 1.5x ForceCrit & 25% DR
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.Fires[0].ForceCrit || b.Fires[0].CritMultiplier != 1.5 || b.DamageReducePct != 0.25 {
		t.Fatalf("expected ForceCrit 1.5x and 25%% DR on stealth reveal, got %+v", b)
	}

	// 2. Space1 (322301) roll -> SlotSwap 322311 -> Recast Space2 (322311)
	sp1 := beh.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp1.Moves) != 1 || sp1.Moves[0].MoveType != 4 || len(sp1.SlotSwaps) != 1 || sp1.SlotSwaps[0].SkillID != asnSkillSpace2 {
		t.Fatalf("unexpected Space1 roll: %+v", sp1)
	}
	sp2 := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if !sp2.BypassCooldown || len(sp2.AreaHits) != 1 || sp2.AreaHits[0].DamageMult != 1.8 || !sp2.AreaHits[0].ForceCrit {
		t.Fatalf("unexpected Space2 recast stab: %+v", sp2)
	}

	// 3. R (322401): 100ms windup -> piercing 1.25x -> mark -> basic hit procs stun 322431 + heal
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rFire := rRes.Delayed[0].Run()
	if len(rFire.Fires) != 1 || !rFire.Fires[0].Piercing || rFire.Fires[0].DamageMult != 1.25 {
		t.Fatalf("unexpected R piercing shot: %+v", rFire)
	}
	rHit := beh.OnBulletHit(ctx, asnSkillR, 2002)
	if len(rHit.Buffs) != len(asnRMarkBuffs) {
		t.Fatalf("expected R mark buffs, got %+v", rHit.Buffs)
	}
	procHit := beh.OnBulletHit(ctx, asnBasicNormal, 2002)
	if procHit.HealSelfMaxPct <= 0 || len(procHit.Buffs) != 2 || procHit.Buffs[1].TemplateID != asnBuffRStun {
		t.Fatalf("expected heal + stun 322431 on marked target basic hit, got %+v", procHit)
	}

	// 4. OnKill resets E & R cooldowns + grants 322113 (+200% speed)
	kRes := beh.OnKill(ctx, 2002)
	if len(kRes.Cooldowns) != 2 || kRes.Cooldowns[0].CooldownMS != 0 || kRes.Cooldowns[1].CooldownMS != 0 || kRes.Buffs[0].TemplateID != asnBuffKillSpd {
		t.Fatalf("expected E/R reset + speed buff on kill, got %+v", kRes)
	}
}
