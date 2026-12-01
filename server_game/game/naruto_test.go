package game

import (
	"testing"
)

func newNarutoTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1021,
		TankID:  10000044,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000044),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestNarutoRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000044)
	if _, ok := beh.(*NarutoBehavior); !ok {
		t.Fatalf("expected *NarutoBehavior for 10000044, got %T", beh)
	}
	cfg := GetTankConfig(10000044)
	if cfg == nil {
		t.Fatal("missing tank config for 10000044")
	}
	if cfg.Combat.Attack != 239 || cfg.Combat.Pierce != 47 || cfg.HP != 2575 || cfg.MP != 100 {
		t.Fatalf("unexpected Naruto stats: %+v", cfg)
	}
}

func TestNarutoChakraE4ShotsSpaceVortexRAndNineTails(t *testing.T) {
	ctx := newNarutoTestCtx()
	beh := NewTankBehavior(10000044).(*NarutoBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack hit: +5 MP + 5% CD reduction
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].Template != narutoBasicNormal {
		t.Fatalf("unexpected basic attack: %+v", b)
	}
	bHit := beh.OnBulletHit(ctx, narutoBasicNormal, 2002)
	if bHit.MPGain != 5 || len(bHit.CooldownPcts) != 3 {
		t.Fatalf("expected +5 MP and 3 CD reductions on basic hit, got %+v", bHit)
	}

	// 1. E (318201): 50% DR 2.5s + 4 piercing clone shots 318211 -> 4th hit stuns 318216
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if eRes.DamageReducePct != 0.5 || len(eRes.SlotSwaps) != 1 || eRes.SlotSwaps[0].SkillID != narutoBasicClone {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	for shot := 1; shot <= 4; shot++ {
		c := beh.OnUseSkill(ctx, 0, 0, 800, 500)
		if len(c.Fires) != 1 || c.Fires[0].Template != narutoBasicClone || !c.Fires[0].Piercing {
			t.Fatalf("expected piercing clone shot %d, got %+v", shot, c)
		}
		if shot == 4 && (len(c.SlotSwaps) != 1 || c.SlotSwaps[0].SkillID != narutoBasicNormal) {
			t.Fatalf("expected slot 0 swap back to 318100 after 4th shot, got %+v", c.SlotSwaps)
		}
		hit := beh.OnBulletHit(ctx, narutoBasicClone, 2002)
		if shot == 4 && hit.Buffs[len(hit.Buffs)-1].TemplateID != narutoBuffEStun {
			t.Fatalf("expected stun 318216 on 4th clone hit, got %+v", hit.Buffs)
		}
	}

	// 2. Space (318301): 500ms windup -> 3.5x vortex + 8 ticks of 0.5x
	sp := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if len(sp.Delayed) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	spFire := sp.Delayed[0].Run()
	if len(spFire.Fires) != 1 || spFire.Fires[0].DamageMult != 3.5 {
		t.Fatalf("unexpected Space shuriken fire: %+v", spFire)
	}
	spHit := beh.OnBulletHit(ctx, narutoSkillSpace, 2002)
	if len(spHit.Objects) != 1 || spHit.Objects[0].Template != narutoVortexObj || len(spHit.AreaHits) != 1 {
		t.Fatalf("unexpected Space vortex impact: %+v", spHit)
	}
	for tick := 1; tick <= 8; tick++ {
		beh.mu.Lock()
		tVor := beh.vortexNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tVor)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.5 {
			t.Fatalf("unexpected vortex tick %d: %+v", tick, tk)
		}
	}

	// 3. R (318401): 480px dash + 1.96x rect + +25 MP on hit
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Moves) != 1 || len(rRes.AreaHits) != 1 || rRes.AreaHits[0].DamageMult != 1.96 {
		t.Fatalf("unexpected R dash: %+v", rRes)
	}
	rHit := rRes.AreaHits[0].OnAreaHit(1)
	if rHit.MPGain != 25 || len(rHit.Buffs) != 2 {
		t.Fatalf("expected +25 MP and 2 buffs on R hit, got %+v", rHit)
	}

	// 4. OnKill: +50 MP + 15% MaxHP heal + 6 Nine-Tails buffs + 1.5x/50% lifesteal basic
	kRes := beh.OnKill(ctx, 2002)
	if kRes.MPGain != 50 || kRes.HealSelfMaxPct != 0.15 || len(kRes.Buffs) != len(narutoNineTailsBuffs) {
		t.Fatalf("unexpected Nine-Tails kill trigger: %+v", kRes)
	}
	bNine := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if bNine.Fires[0].DamageMult != 1.5 || bNine.Fires[0].Lifesteal != 0.5 {
		t.Fatalf("expected 1.5x / 50%% lifesteal basic during Nine-Tails, got %+v", bNine.Fires[0])
	}
}
