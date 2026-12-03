package game

import (
	"testing"
)

func newPandaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1005,
		TankID:  10000003,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(10000003),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestPandaRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000003)
	if _, ok := beh.(*PandaBehavior); !ok {
		t.Fatalf("expected *PandaBehavior for 10000003, got %T", beh)
	}
	cfg := GetTankConfig(10000003)
	if cfg == nil {
		t.Fatal("missing tank config for 10000003")
	}
	if cfg.Combat.Attack != 246 || cfg.Combat.Pierce != 27 {
		t.Fatalf("unexpected Panda stats: %+v", cfg.Combat)
	}
}

func TestPandaPassiveBasicEAndR(t *testing.T) {
	ctx := newPandaTestCtx()
	beh := NewTankBehavior(10000003).(*PandaBehavior)
	beh.OnSpawn(ctx)

	// Basic hit heals 5% missing HP (note in game)
	hit := beh.OnBulletHit(ctx, pandaBasicNormal, 2002)
	if hit.HealSelfMaxPct != 0 || hit.HealSelfMissingPct != 0.05 {
		t.Fatalf("expected 5%% missing HP heal (0 MaxHP heal) on basic hit, got %+v", hit)
	}

	// Basic hit on non-tank heals half: 2.5% missing HP
	ctxNonTank := newPandaTestCtx()
	ctxNonTank.NonTankTarget = true
	hitNT := beh.OnBulletHit(ctxNonTank, pandaBasicNormal, 9001)
	if hitNT.HealSelfMaxPct != 0 || hitNT.HealSelfMissingPct != 0.025 {
		t.Fatalf("expected half heal (2.5%% missing HP) on non-tank hit, got %+v", hitNT)
	}

	// E: 100ms windup -> CleanseCC + 15% shield + 192px pull & 1.57x physical
	eRes := beh.OnUseSkill(ctx, 1, pandaSkillE, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Delayed) != 1 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	eAct := eRes.Delayed[0].Run()
	if !eAct.CleanseCC || len(eAct.Shields) != 1 || eAct.Shields[0].MaxHPPct != 0.15 {
		t.Fatalf("expected CleanseCC & 15%% shield on E, got %+v", eAct)
	}
	if len(eAct.AreaHits) != 1 || eAct.AreaHits[0].Radius != 192 || eAct.AreaHits[0].DamageMult != 1.57 || !eAct.AreaHits[0].PushTargets || eAct.AreaHits[0].PushStopDist != 72 {
		t.Fatalf("unexpected E AOE: %+v", eAct.AreaHits)
	}

	// R: 336px roll + progressive delayed rect slices (1.71x physical, shared HitSet)
	rRes := beh.OnUseSkill(ctx, 10, pandaSkillR, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Moves) != 1 || rRes.Moves[0].MoveType != 4 {
		t.Fatalf("unexpected R roll move: %+v", rRes.Moves)
	}
	if len(rRes.Delayed) == 0 {
		t.Fatalf("expected progressive R roll delayed slices")
	}
	rSeg := rRes.Delayed[0].Run()
	if len(rSeg.AreaHits) != 1 || rSeg.AreaHits[0].Shape != "rect" || rSeg.AreaHits[0].DamageMult != 1.71 || rSeg.AreaHits[0].HitSet == nil {
		t.Fatalf("unexpected R roll rect slice: %+v", rSeg.AreaHits)
	}
}

func TestPandaSpaceAuraAndReflect(t *testing.T) {
	ctx := newPandaTestCtx()
	ctx.Actors = []ActorPosSnapshot{{ID: 2002, Camp: 2, Alive: true, X: 700, Y: 500}}
	beh := NewTankBehavior(10000003).(*PandaBehavior)
	beh.OnSpawn(ctx)

	// Space requires valid living enemy target within 336px
	if noTgt := beh.OnUseSkill(ctx, 2, 0, 700, 500); noTgt.HasEffects() {
		t.Fatalf("expected Space without targetID to be rejected, got %+v", noTgt)
	}

	sp := beh.OnUseSkill(ctx, 2, 2002, 700, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	act := sp.Delayed[0].Run()
	if !beh.auraActive || len(act.AreaHits) != 1 || act.AreaHits[0].DamageMult != 2.33 || act.AreaHits[0].Lifesteal != 1.0 {
		t.Fatalf("unexpected Space teleport impact: %+v", act)
	}

	// Physical damage must NOT trigger Space reflect
	ctxPhys := newPandaTestCtx()
	ctxPhys.DamageSchool = "physical"
	if physRefl := beh.OnTakeDamage(ctxPhys, 2002, 100, false); len(physRefl.Fires) != 0 {
		t.Fatalf("expected physical damage not to trigger reflect, got %+v", physRefl.Fires)
	}

	// Energy damage triggers homing reflect shot using 0.5 * AttackerAttack
	ctxEn := newPandaTestCtx()
	ctxEn.DamageSchool = "energy"
	ctxEn.AttackerAttack = 200
	refl := beh.OnTakeDamage(ctxEn, 2002, 100, false)
	if len(refl.Fires) != 1 || refl.Fires[0].Template != pandaSkillReflect || refl.Fires[0].TargetID != 2002 || refl.Fires[0].Lifesteal != 1.0 || !refl.Fires[0].NonTankLifestealHalf || refl.Fires[0].RawOverride != 100 || !refl.Fires[0].Reflected {
		t.Fatalf("expected homing reflect shot on energy damage, got %+v", refl.Fires)
	}

	// 20 aura ticks over 5000ms
	beh.mu.Lock()
	tBase := beh.auraNextMS
	beh.mu.Unlock()
	for i := 0; i < 20; i++ {
		tk := beh.OnTick(ctx, tBase+int64(i)*250)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.25 || tk.AreaHits[0].Lifesteal != 1.0 {
			t.Fatalf("unexpected Space aura tick %d: %+v", i, tk.AreaHits)
		}
	}
	if beh.auraActive {
		t.Fatal("expected Space aura to end after 20 ticks")
	}
}

func TestPandaNonTankSpaceLifestealHalf(t *testing.T) {
	bs := NewBattleState(60000)
	bs.States[1] = &MemberState{TankID: 10000003, Camp: 1, Alive: true, HP: 2000, MaxHP: 4300, ActiveBuffs: make(map[uint32]ActiveBuff)}
	bs.NPCs = map[uint32]*MapNPC{
		9001: {ID: 9001, Type: 4, Camp: 2, Alive: true, HP: 1000, MaxHP: 1000, X: 550, Y: 500, Width: 72, Height: 72},
	}
	pos := map[uint32]*MemberPos{1: {X: 500, Y: 500}}

	// 1.0x physical on NPC Type 4 (Attack 246 -> 246 dmg); NonTankLifestealHalf -> 123 heal
	bs.ApplyAreaHit(1, 1, AreaHitEvent{
		Shape:                "circle",
		Template:             pandaSkillSpace,
		StartX:               500,
		StartY:               500,
		DestX:                500,
		DestY:                500,
		Radius:               192,
		School:               "physical",
		DamageMult:           1.0,
		Lifesteal:            1.0,
		NonTankLifestealHalf: true,
	}, pos, bs.StartTime+100)

	if bs.States[1].HP != 2123 {
		t.Fatalf("expected 50%% lifesteal (123 HP -> 2123) on non-tank NPC hit, got HP=%d", bs.States[1].HP)
	}
}
