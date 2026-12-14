package game

import (
	"testing"
	"time"
)

func newEdwinaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 115,
		TankID:  10000066,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         4175,
			MP:         100,
			MoveSpeed:  160,
			FireRateMS: 950,
			Combat: CombatStats{
				Attack:    107,
				Armor:     255,
				Pierce:    18,
				EnergyAtk: 214,
				EnergyDef: 327,
				EnergyPen: 27,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestEdwinaRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000066)
	if _, ok := b.(*EdwinaBehavior); !ok {
		t.Fatalf("expected *EdwinaBehavior, got %T", b)
	}
	ctx := newEdwinaTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != len(edPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on spawn, got %+v", len(edPassiveBuffs), tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != edBasicSword {
		t.Fatalf("unexpected basic sword fire: %+v", basic.Fires)
	}
	if hit := b.OnBulletHit(ctx, edBasicSword, 215); hit.MPGain != 5 {
		t.Fatalf("expected 5 MP gain on basic hit, got %+v", hit)
	}

	// E mobile aura toggle (1000ms lockout enforced before cancel)
	eOn := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eOn.SlotSwaps) != 1 || eOn.SlotSwaps[0].SkillID != edSkillECancel || !eOn.SlotSwaps[0].KeepServerCooldown || len(eOn.Cooldowns) != 1 || !eOn.Cooldowns[0].ServerOnly {
		t.Fatalf("expected E swap to %d with KeepServerCooldown and ServerOnly 1s lockout, got %+v", edSkillECancel, eOn)
	}
	if early := b.OnUseSkill(ctx, 1, 0, 500, 500); early.HasEffects() {
		t.Fatalf("expected early E cancel before 1000ms lockout to be rejected, got %+v", early)
	}
	_ = b.OnTick(ctx, now+550) // odd tick: MP drain only
	ePulse := b.OnTick(ctx, now+1050)
	if len(ePulse.AreaHits) != 1 || ePulse.AreaHits[0].DamageMult != 1.52 || ePulse.AreaHits[0].Lifesteal != 0.30 {
		t.Fatalf("expected 1.52x 30%% lifesteal E pulse at 1000ms, got %+v", ePulse.AreaHits)
	}
	eb := b.(*EdwinaBehavior)
	eb.mu.Lock()
	eb.channelUnlockMS = 1
	eb.mu.Unlock()
	eOff := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eOff.SlotSwaps) != 1 || eOff.SlotSwaps[0].SkillID != edSkillE {
		t.Fatalf("expected E toggle off back to %d, got %+v", edSkillE, eOff.SlotSwaps)
	}

	// R dash + guard buffs (341403/341404 handle periodic +3% HP & +10 MP in BattleState)
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Moves) != 1 || len(rRes.Buffs) != len(edGuardBuffs) {
		t.Fatalf("unexpected R guard dash: %+v", rRes)
	}
	gh := b.OnTick(ctx, time.Now().UnixMilli()+550)
	if gh.HealSelfMaxPct != 0 || gh.MPGain != 0 {
		t.Fatalf("expected no duplicate OnTick heal/MP during R (341403/341404 tick in BattleState), got %+v", gh)
	}

	// Space sword -> 500ms DelayedAction -> 2.23x strip + 6s field
	sp := b.OnUseSkill(ctx, 2, 0, 900, 500)
	if sp.ImmuneMS != 500 || len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("expected 500ms immunity + DelayedAction during Space windup, got %+v", sp)
	}
	spLand := sp.Delayed[0].Run()
	if len(spLand.AreaHits) != 1 || spLand.AreaHits[0].DamageMult != 2.23 || len(spLand.Objects) != 1 || !spLand.Objects[0].DestroyOnExpire {
		t.Fatalf("expected 2.23x Space strip and DestroyOnExpire field object at +500ms, got %+v", spLand)
	}

	// Standing inside field grants 30% DR; standing outside does NOT
	ctxOut := newEdwinaTestCtx()
	ctxOut.PosX, ctxOut.PosY = 1800, 1800
	fOut := b.OnTick(ctxOut, time.Now().UnixMilli()+600)
	if fOut.DamageReducePct != 0 {
		t.Fatalf("expected no field DR when standing outside strip, got %v", fOut.DamageReducePct)
	}
	fIn := b.OnTick(ctx, time.Now().UnixMilli()+1200)
	if fIn.DamageReducePct != 0.30 || fIn.HealSelfMaxPct < 0.03 || fIn.MPGain < 15 {
		t.Fatalf("expected 30%% DR + 3%% HP + 15 MP when inside field on even tick, got %+v", fIn)
	}
}
