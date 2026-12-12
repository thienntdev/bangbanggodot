package game

import (
	"math"
	"testing"
	"time"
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
		Actors: []ActorPosSnapshot{
			{ID: 2002, Camp: 2, X: 500, Y: 500, Alive: true},
			{ID: 2003, Camp: 2, X: 632, Y: 500, Alive: true}, // 132px -> pulse falloff 0.945x
		},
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
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != 1 || spawn.Buffs[0].TemplateID != thPassiveBuff {
		t.Fatalf("expected passive buff 325401 on spawn, got %+v", spawn.Buffs)
	}

	// 1. E (325201): places rewind marker, tracks damage, phase at 2000ms, rewinds + heals at 3500ms
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Objects) != 1 {
		t.Fatalf("unexpected E rewind cast: %+v", eRes)
	}
	// Basic damage triggers passive 192px 1.5x energy + slow 325413 AND records rewindDmg
	dmgRes := beh.OnTakeDamage(ctx, 2002, 700, false)
	if len(dmgRes.AreaHits) != 1 || dmgRes.AreaHits[0].Radius != 192 || !dmgRes.AreaHits[0].ExactCenter || dmgRes.AreaHits[0].DamageMult != 1.5 {
		t.Fatalf("expected passive counter wave on basic damage, got %+v", dmgRes)
	}
	beh.mu.Lock()
	phaseAt := beh.rewindPhaseMS
	endAt := beh.rewindEndMS
	beh.mu.Unlock()
	// Controlled (stun) without Silenced after +2000ms must NOT cancel E rewind; Silenced DOES cancel it
	ctxStun := newTimeHunterTestCtx()
	ctxStun.Controlled = true
	ctxStun.Silenced = false
	if ph := beh.OnTick(ctxStun, phaseAt); len(ph.Buffs) != 1 || ph.Buffs[0].TemplateID != thBuffEPhase {
		t.Fatalf("expected E phase buff 325213 at +2000ms even if stunned (not silenced), got %+v", ph.Buffs)
	}
	rewind := beh.OnTick(ctxStun, endAt)
	if len(rewind.Moves) != 1 || rewind.Moves[0].MoveType != 5 || rewind.HealSelfMaxPct <= 0 {
		t.Fatalf("unexpected E rewind completion: %+v", rewind)
	}
	// Verify 325212 blocks enemy silence in BattleState.ApplyBuff
	bs := NewBattleState(60000)
	bs.AddMember(1027, 2800, 1, 10000050, 500, 500)
	bs.AddMember(2002, 2800, 2, 10000001, 600, 500)
	nowTest := time.Now().UnixMilli()
	bs.ApplyBuff(BuffEvent{TargetID: 1027, TemplateID: 325212, InstID: 325212, Stacks: 1, DurationMS: 2000}, 1027, nowTest)
	if ok, _, _ := bs.ApplyBuff(BuffEvent{TargetID: 1027, TemplateID: 114, InstID: 114, Stacks: 1, DurationMS: 1000}, 2002, nowTest); ok {
		t.Fatalf("expected 325212 to block enemy silence/ban buff during first 2s")
	}

	// 2. R (325501) -> >480px rejected; <=480px -> Recast Warp (325701) -> Blast (3.24x energy)
	if rFar := beh.OnUseSkill(ctx, 10, 0, 1100, 500); len(rFar.Skills) != 0 {
		t.Fatalf("expected R >480px rejected, got %+v", rFar)
	}
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.SlotSwaps) != 1 || rRes.SlotSwaps[0].SkillID != thSkillRWarp || !rRes.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("unexpected R wormhole cast: %+v", rRes)
	}
	warp := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !warp.BypassCooldown || warp.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected R warp recast: %+v", warp)
	}
	beh.mu.Lock()
	warpAt := beh.readyAtMS
	wormEnd := beh.wormEndMS
	beh.mu.Unlock()
	warpDone := beh.OnTick(ctx, warpAt)
	if len(warpDone.Moves) != 1 || warpDone.Moves[0].MoveType != 5 {
		t.Fatalf("unexpected R warp move: %+v", warpDone)
	}
	blast := beh.OnTick(ctx, wormEnd)
	if len(blast.AreaHits) != 1 || blast.AreaHits[0].Radius != 192 || !blast.AreaHits[0].ExactCenter || blast.AreaHits[0].DamageMult != 3.24 {
		t.Fatalf("unexpected R wormhole blast: %+v", blast)
	}

	// 3. Space (325601): 200ms windup -> pulse 0 (pull only, NoDamage) -> 10 pulses of falloff (1.26 - 0.63*d/264)
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if sp.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	// Non-CC damage must not interrupt Space channel!
	if nonCC := beh.OnTakeDamage(ctx, 2002, 50, true); len(nonCC.SkillStops) != 0 {
		t.Fatalf("non-CC damage must not interrupt Space windup/channel, got %+v", nonCC)
	}
	beh.mu.Lock()
	spAt := beh.readyAtMS
	beh.mu.Unlock()
	spStart := beh.OnTick(ctx, spAt)
	if len(spStart.AreaHits) != 1 || !spStart.AreaHits[0].NoDamage || spStart.AreaHits[0].PushMaxDist != 27 || spStart.AreaHits[0].PushStopDist != 72 {
		t.Fatalf("unexpected Space initial pulse 0 pull: %+v", spStart)
	}
	for tick := 1; tick <= 10; tick++ {
		beh.mu.Lock()
		tSp := beh.channelNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 2 || math.Abs(tk.AreaHits[0].DamageMult-1.26) > 0.01 || math.Abs(tk.AreaHits[1].DamageMult-0.945) > 0.01 || !tk.AreaHits[0].Periodic {
			t.Fatalf("unexpected Space pulse %d falloff: %+v", tick, tk)
		}
		if tick == 10 && (len(tk.SkillStops) != 1 || tk.AreaHits[0].PushTargets) {
			t.Fatalf("expected SkillStop & no pull on 10th Space pulse, got %+v", tk)
		}
	}
}
