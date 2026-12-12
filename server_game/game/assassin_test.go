package game

import (
	"math"
	"testing"
	"time"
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
		Actors: []ActorPosSnapshot{
			{ID: 2002, Camp: 2, X: 650, Y: 500, HP: 3000, MaxHP: 4000, Alive: true},
		},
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
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != len(asnPassiveBuffs) || len(spawn.Cooldowns) != 1 || spawn.Cooldowns[0].Count != 3 {
		t.Fatalf("unexpected OnSpawnResult: %+v", spawn)
	}

	// 1. E (322201): 12s stealth; OnTick activates isolated 322101 (+25% dmg)
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Buffs) != len(asnStealthBuffs) {
		t.Fatalf("unexpected E stealth: %+v", eRes)
	}

	// Basic attack breaks stealth -> grants 1.5x ForceCrit, 25% DR, 1.25x isolated mult, MarkBuff 322404
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.Fires[0].ForceCrit || b.Fires[0].CritMultiplier != 1.5 || b.DamageReducePct != 0.25 || math.Abs(b.Fires[0].DamageMult-1.25) > 0.01 {
		t.Fatalf("expected ForceCrit 1.5x, 25%% DR, and 1.25x isolated mult on stealth reveal, got %+v", b)
	}

	// 2. Space1 (322301) roll -> end dash -> SlotSwap 322311 -> Recast Space2 (322311) dash+pierce
	sp1 := beh.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp1.Moves) != 1 || sp1.Moves[0].MoveType != 4 || len(sp1.SlotSwaps) != 1 || sp1.SlotSwaps[0].SkillID != asnSkillSpace2 {
		t.Fatalf("unexpected Space1 roll: %+v", sp1)
	}
	beh.mu.Lock()
	rollEnd := beh.dash.endAt
	beh.mu.Unlock()
	beh.OnTick(ctx, rollEnd)

	sp2 := beh.OnUseSkill(ctx, 2, 0, 650, 500)
	if !sp2.BypassCooldown || len(sp2.Moves) != 1 || sp2.Moves[0].MoveType != 3 {
		t.Fatalf("unexpected Space2 dash start: %+v", sp2)
	}
	// Contact 2002 at (650,500) during dash
	stabCtx := newAssassinTestCtx()
	stabCtx.PosX = 640
	beh.mu.Lock()
	stabEnd := beh.dash.endAt
	beh.mu.Unlock()
	stabHit := beh.OnTick(stabCtx, stabEnd)
	if len(stabHit.AreaHits) != 1 || stabHit.AreaHits[0].DamageMult < 2.2 || len(stabHit.Moves) != 1 || stabHit.Moves[0].MoveType != 4 {
		t.Fatalf("expected Space2 contact hit + 240px pierce MoveType 4, got %+v", stabHit)
	}
	beh.mu.Lock()
	pierceEnd := beh.dash.endAt
	beh.mu.Unlock()
	beh.OnTick(stabCtx, pierceEnd)

	// 3. R (322401): 100ms windup -> ThroughWalls piercing 1.25x*1.25 -> mark -> basic hit procs stun 322431 + 3s mark blast 20% missing HP
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if rRes.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	beh.mu.Lock()
	rAt := beh.rCastAtMS
	beh.mu.Unlock()
	rFire := beh.OnTick(ctx, rAt)
	if len(rFire.Fires) != 1 || !rFire.Fires[0].Piercing || !rFire.Fires[0].ThroughWalls || math.Abs(rFire.Fires[0].DamageMult-1.5625) > 0.01 {
		t.Fatalf("unexpected R piercing ThroughWalls shot: %+v", rFire)
	}
	rHit := beh.OnBulletHit(ctx, asnSkillR, 2002)
	if len(rHit.Buffs) != len(asnRMarkBuffs) {
		t.Fatalf("expected R mark buffs, got %+v", rHit.Buffs)
	}
	procHit := beh.OnBulletHit(ctx, asnBasicNormal, 2002)
	if procHit.HealSelfMaxPct <= 0 || len(procHit.Buffs) != 2 || procHit.Buffs[1].TemplateID != asnBuffRStun {
		t.Fatalf("expected heal + stun 322431 on marked target basic hit, got %+v", procHit)
	}
	beh.mu.Lock()
	markEnd := beh.rMarks[2002].endAtMS
	beh.mu.Unlock()
	markBlast := beh.OnTick(ctx, markEnd)
	if len(markBlast.AreaHits) != 1 || markBlast.AreaHits[0].School != "true" || math.Abs(markBlast.AreaHits[0].ExtraTrueMissingPct-0.25) > 0.01 {
		t.Fatalf("expected 3s R mark expiry to deal 20%%*1.25=25%% missing HP true dmg, got %+v", markBlast)
	}

	// 4. OnKill resets E & R cooldowns + grants 322113 (+200% speed)
	kRes := beh.OnKill(ctx, 2002)
	if len(kRes.Cooldowns) != 2 || kRes.Cooldowns[0].CooldownMS != 0 || kRes.Cooldowns[1].CooldownMS != 0 || kRes.Buffs[0].TemplateID != asnBuffKillSpd {
		t.Fatalf("expected E/R reset + speed buff on kill, got %+v", kRes)
	}
}
