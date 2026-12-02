package game

import (
	"testing"
)

func newGrootTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1004,
		TankID:  10000002,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000002),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestGrootRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000002)
	if _, ok := beh.(*GrootBehavior); !ok {
		t.Fatalf("expected *GrootBehavior for 10000002, got %T", beh)
	}
	cfg := GetTankConfig(10000002)
	if cfg == nil {
		t.Fatal("missing tank config for 10000002")
	}
	if cfg.Combat.EnergyAtk != 230 || cfg.Combat.EnergyPen != 28 {
		t.Fatalf("unexpected Groot stats: %+v", cfg.Combat)
	}
}

func TestGrootPassiveLowHPAndRegrowth(t *testing.T) {
	ctx := newGrootTestCtx()
	beh := NewTankBehavior(10000002).(*GrootBehavior)
	beh.OnSpawn(ctx)

	// 0 damage (full HP) -> no passive proc
	full := beh.OnTakeDamage(ctx, 2002, 0, false)
	if full.CleanseCC || full.HealSelfMaxPct != 0 {
		t.Fatalf("did not expect passive proc at full HP: %+v", full)
	}

	// Hit drops below 100% MaxHP -> CleanseCC + 5% immediate heal + 5 regrowth ticks (5s) + 8s ICD
	proc := beh.OnTakeDamage(ctx, 2002, 200, false)
	if !proc.CleanseCC || proc.HealSelfMaxPct != 0.05 {
		t.Fatalf("expected CleanseCC and 5%% immediate heal, got %+v", proc)
	}
	if len(proc.Buffs) != 3 || proc.Buffs[0].DurationMS != 5000 || proc.Buffs[2].DurationMS != 5000 {
		t.Fatalf("expected 5000ms duration on 416102 and 416105, got %+v", proc.Buffs)
	}

	beh.mu.Lock()
	base := beh.regrowthNextMS
	beh.mu.Unlock()
	for i := 0; i < 5; i++ {
		tick := beh.OnTick(ctx, base+int64(i)*1000)
		if tick.HealSelfMaxPct != 0.02 {
			t.Fatalf("expected 2%% regrowth heal on tick %d, got %f", i, tick.HealSelfMaxPct)
		}
	}
}

func TestGrootESeedSpaceFieldAndRDrain(t *testing.T) {
	ctx := newGrootTestCtx()
	beh := NewTankBehavior(10000002).(*GrootBehavior)
	beh.OnSpawn(ctx)

	// Basic attack: energy school, no MP cost
	bRes := beh.OnUseSkill(ctx, 0, grootBasicNormal, 800, 500)
	if !bRes.BypassMPCost || len(bRes.Fires) != 1 || bRes.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic fire: %+v", bRes)
	}

	// E seed: IgnoreActors bullet -> 1.89x energy explosion + SceneItem 416204
	eRes := beh.OnUseSkill(ctx, 1, grootSkillE, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Fires) != 1 || !eRes.Fires[0].IgnoreActors || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	// E wall clip
	ctxWall := newGrootTestCtx()
	ctxWall.Walls = []WallRect{{Left: 650, Top: 400, Right: 700, Bottom: 600}}
	eWall := beh.OnUseSkill(ctxWall, 1, grootSkillE, 900, 500)
	if eWall.Fires[0].DestX >= 700 {
		t.Fatalf("expected E to clip at wall X<700, got DestX=%d", eWall.Fires[0].DestX)
	}
	eExp := eRes.Delayed[0].Run()
	if len(eExp.AreaHits) != 1 || eExp.AreaHits[0].Radius != 168 || eExp.AreaHits[0].DamageMult != 1.89 || eExp.AreaHits[0].School != "energy" {
		t.Fatalf("unexpected E explosion: %+v", eExp.AreaHits)
	}
	if len(eExp.Objects) != 1 || eExp.Objects[0].Template != grootSkillEArea || !eExp.Objects[0].DestroyOnExpire {
		t.Fatalf("unexpected E SceneItem: %+v", eExp.Objects)
	}

	// Space field: 1000ms open -> 264px 2.47x energy + 8 ticks
	spRes := beh.OnUseSkill(ctx, 2, grootSkillSpace, 700, 500)
	if len(spRes.Objects) != 1 || spRes.Objects[0].Template != grootSkillSpace {
		t.Fatalf("expected initial 416301 SceneItem, got %+v", spRes.Objects)
	}
	open := spRes.Delayed[0].Run()
	if len(open.AreaHits) != 1 || open.AreaHits[0].Radius != 264 || open.AreaHits[0].DamageMult != 2.47 || open.AreaHits[0].School != "energy" || open.AreaHits[0].AllyHealMult != 1.95 || !open.AreaHits[0].StripEnemyDefenses {
		t.Fatalf("unexpected Space field open AOE: %+v", open.AreaHits)
	}
	if len(open.Delayed) != 8 {
		t.Fatalf("expected 8 field ticks over 4000ms, got %d", len(open.Delayed))
	}
	fTick := open.Delayed[0].Run()
	if len(fTick.AreaHits) != 1 || !fTick.AreaHits[0].NoDamage || !fTick.AreaHits[0].StripEnemyDefenses || len(fTick.AreaHits[0].AllyBuffs) != 3 {
		t.Fatalf("expected Space field tick to have NoDamage, StripEnemyDefenses, and 3 AllyBuffs, got %+v", fTick.AreaHits)
	}

	// Dying without R active must NOT put R on 8s cooldown
	ctxDead := newGrootTestCtx()
	ctxDead.Killed = true
	deadNoR := beh.OnTakeDamage(ctxDead, 2002, 5000, false)
	if len(deadNoR.Cooldowns) != 0 {
		t.Fatalf("expected no R cooldown when dying without R active, got %+v", deadNoR.Cooldowns)
	}

	// R drain: 10 ticks over 5000ms, 192px 0.42x energy, OnAreaHit borrows stats
	rRes := beh.OnUseSkill(ctx, 10, grootSkillR, 500, 500)
	if !rRes.BypassMPCost || !beh.drainActive {
		t.Fatalf("expected R drain to start: %+v", rRes)
	}
	beh.mu.Lock()
	tBase := beh.drainNextMS
	beh.mu.Unlock()
	for i := 0; i < 10; i++ {
		tk := beh.OnTick(ctx, tBase+int64(i)*500)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].Radius != 192 || tk.AreaHits[0].DamageMult != 0.42 || tk.AreaHits[0].HealPowerMult != 0.26 || tk.AreaHits[0].School != "energy" {
			t.Fatalf("unexpected R drain tick %d: %+v", i, tk.AreaHits)
		}
		if i == 0 {
			cb := tk.AreaHits[0].OnAreaHit(1)
			if len(cb.Buffs) != 2 || cb.Buffs[0].Stacks != 0 || cb.Buffs[1].Stacks != 0 {
				t.Fatalf("expected stacking (Stacks: 0) borrow buffs on R hit, got %+v", cb)
			}
		}
	}
	if beh.drainActive {
		t.Fatal("expected R drain to finish after 10 ticks")
	}

	// Out of range E (>480) & Space (>360) should be rejected
	if oobE := beh.OnUseSkill(ctx, 1, grootSkillE, 1100, 500); oobE.HasEffects() {
		t.Fatalf("expected E >480px to be rejected, got %+v", oobE)
	}
	if oobSp := beh.OnUseSkill(ctx, 2, grootSkillSpace, 900, 500); oobSp.HasEffects() {
		t.Fatalf("expected Space >360px to be rejected, got %+v", oobSp)
	}
}

func TestGrootSpaceMovementPenaltyAndDefenseBlock(t *testing.T) {
	bs := NewBattleState(60000)
	bs.States[1] = &MemberState{TankID: 10000002, Camp: 1, Alive: true, HP: 4510, MaxHP: 4510, ActiveBuffs: make(map[uint32]ActiveBuff)}
	bs.States[2] = &MemberState{TankID: 10000001, Camp: 2, Alive: true, HP: 2000, MaxHP: 2000, ActiveBuffs: make(map[uint32]ActiveBuff)}
	pos := map[uint32]*MemberPos{
		1: {X: 500, Y: 500},
		2: {X: 600, Y: 500},
	}

	// Apply Space field marks (416323, 416324) to enemy 2
	now := bs.StartTime + 100
	bs.mu.Lock()
	bs.applyBuffLocked(BuffEvent{TargetID: 2, TemplateID: 416323, InstID: 416323, Stacks: 1, DurationMS: 2000}, 1, now)
	bs.applyBuffLocked(BuffEvent{TargetID: 2, TemplateID: 416324, InstID: 416324, Stacks: 1, DurationMS: 2000}, 1, now)
	// Temporary defense buff (e.g. 363309 +50% def) must be blocked while 416323 is active
	okDef, _, _ := bs.applyBuffLocked(BuffEvent{TargetID: 2, TemplateID: 363309, InstID: 363309, Stacks: 1, DurationMS: 4000}, 2, now)
	bs.mu.Unlock()
	if okDef {
		t.Fatal("expected temporary defense buff to be blocked while 416323 is active")
	}

	// First tick initializes movement mark anchor
	var res TickResult
	bs.mu.Lock()
	bs.tickMovementMarks(pos, now+20, &res)
	// Move enemy 360px within 2s -> triggers 25% current HP true damage (500) + 416351 + 416352
	pos[2].X = 960
	bs.tickMovementMarks(pos, now+40, &res)
	bs.mu.Unlock()

	if bs.States[2].HP != 1500 {
		t.Fatalf("expected 25%% current HP true damage (2000 -> 1500), got HP=%d", bs.States[2].HP)
	}
	if _, ok := bs.States[2].ActiveBuffs[416351]; !ok {
		t.Fatalf("expected silence 416351 after 360px movement")
	}
	if _, ok := bs.States[2].ActiveBuffs[416352]; !ok {
		t.Fatalf("expected 100%% slow 416352 after 360px movement")
	}
}

func TestGrootRRequireHPLossForBorrow(t *testing.T) {
	bs := NewBattleState(60000)
	bs.States[1] = &MemberState{TankID: 10000002, Camp: 1, Alive: true, HP: 4510, MaxHP: 4510, ActiveBuffs: make(map[uint32]ActiveBuff)}
	bs.States[2] = &MemberState{TankID: 10000001, Camp: 2, Alive: true, HP: 2000, MaxHP: 2000, Shield: 5000, ActiveBuffs: make(map[uint32]ActiveBuff)}
	pos := map[uint32]*MemberPos{1: {X: 500, Y: 500}, 2: {X: 550, Y: 500}}

	_, hits := bs.ApplyAreaHit(1, 1, AreaHitEvent{
		Shape:                    "circle",
		Template:                 grootSkillRDrain,
		StartX:                   500,
		StartY:                   500,
		DestX:                    500,
		DestY:                    500,
		Radius:                   192,
		School:                   "energy",
		DamageMult:               0.42,
		RequireHPLossForCallback: true,
	}, pos, bs.StartTime+100)
	if len(hits) != 0 {
		t.Fatalf("expected 0 hpLoss hits when shield absorbs 100%%, got %v", hits)
	}
}
