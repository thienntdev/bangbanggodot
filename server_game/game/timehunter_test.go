package game

import (
	"testing"
)

func newTimeHunterTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1027,
		TankID:  10000050,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000050),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestTimeHunterRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000050)
	if _, ok := beh.(*TimeHunterBehavior); !ok {
		t.Fatalf("expected *TimeHunterBehavior for 10000050, got %T", beh)
	}
	cfg := GetTankConfig(10000050)
	if cfg == nil {
		t.Fatal("missing tank config for 10000050")
	}
	if cfg.Combat.EnergyAtk != 250 || cfg.Combat.EnergyPen != 29 || cfg.HP != 2800 {
		t.Fatalf("unexpected TimeHunter stats: %+v", cfg)
	}
}

func TestTimeHunterPassiveERewindSpaceChannelAndRWarp(t *testing.T) {
	ctx := newTimeHunterTestCtx()
	beh := NewTankBehavior(10000050).(*TimeHunterBehavior)
	beh.OnSpawn(ctx)

	// 1. E (325201): places rewind marker, tracks damage, rewinds + heals after 3500ms
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Objects) != 1 || len(eRes.Delayed) != 2 {
		t.Fatalf("unexpected E rewind cast: %+v", eRes)
	}
	// Basic damage triggers passive 192px 1.5x energy + slow 325413 AND records rewindDmg
	dmgRes := beh.OnTakeDamage(ctx, 2002, 700, false)
	if len(dmgRes.AreaHits) != 1 || dmgRes.AreaHits[0].Radius != 192 || dmgRes.AreaHits[0].DamageMult != 1.5 {
		t.Fatalf("expected passive counter wave on basic damage, got %+v", dmgRes)
	}
	rewind := eRes.Delayed[1].Run()
	if len(rewind.Moves) != 1 || rewind.Moves[0].MoveType != 5 || rewind.HealSelfMaxPct <= 0 {
		t.Fatalf("unexpected E rewind completion: %+v", rewind)
	}

	// 2. R (325501) -> Recast Warp (325701) -> Blast (3.24x energy)
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.SlotSwaps) != 1 || rRes.SlotSwaps[0].SkillID != thSkillRWarp || len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R wormhole cast: %+v", rRes)
	}
	warp := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !warp.BypassCooldown || len(warp.Delayed) != 1 {
		t.Fatalf("unexpected R warp recast: %+v", warp)
	}
	warpDone := warp.Delayed[0].Run()
	if len(warpDone.Moves) != 1 || warpDone.Moves[0].MoveType != 5 {
		t.Fatalf("unexpected R warp move: %+v", warpDone)
	}
	blast := rRes.Delayed[0].Run()
	if len(blast.AreaHits) != 1 || blast.AreaHits[0].Radius != 192 || blast.AreaHits[0].DamageMult != 3.24 {
		t.Fatalf("unexpected R wormhole blast: %+v", blast)
	}

	// 3. Space (325601): 200ms windup -> 10 pulses of 1.26x energy in 264px
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(sp.Delayed) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	spStart := sp.Delayed[0].Run()
	if len(spStart.AreaHits) != 1 || spStart.AreaHits[0].Radius != 264 || !spStart.AreaHits[0].PushTargets {
		t.Fatalf("unexpected Space initial pull: %+v", spStart)
	}
	for tick := 1; tick <= 10; tick++ {
		beh.mu.Lock()
		tSp := beh.channelNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 1.26 {
			t.Fatalf("unexpected Space pulse %d: %+v", tick, tk)
		}
		if tick == 10 && len(tk.SkillStops) != 1 {
			t.Fatalf("expected SkillStop on 10th Space pulse, got %+v", tk)
		}
	}
}
