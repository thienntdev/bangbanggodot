package game

import (
	"testing"
	"time"
)

func newPikachuTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1024,
		TankID:  10000047,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000047),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 2002, Camp: 2, X: 540, Y: 500, Alive: true},
		},
	}
}

func TestPikachuRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000047)
	if _, ok := beh.(*PikachuBehavior); !ok {
		t.Fatalf("expected *PikachuBehavior for 10000047, got %T", beh)
	}
	cfg := GetTankConfig(10000047)
	if cfg == nil {
		t.Fatal("missing tank config for 10000047")
	}
	if cfg.Combat.EnergyAtk != 268 || cfg.Combat.EnergyPen != 28 || cfg.HP != 2950 {
		t.Fatalf("unexpected Pikachu stats: %+v", cfg)
	}
}

func TestPikachu5MarksEDashSpace10TicksAndR2Charges(t *testing.T) {
	ctx := newPikachuTestCtx()
	beh := NewTankBehavior(10000047).(*PikachuBehavior)
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Cooldowns) != 1 || !spawn.Cooldowns[0].HasCount || spawn.Cooldowns[0].Count != 2 {
		t.Fatalf("expected OnSpawnResult 2 R charges, got %+v", spawn.Cooldowns)
	}

	// 0. Basic attack 321100: 1.0x energy + 5-mark stun + 10% MaxHP energy burst
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic attack: %+v", b)
	}
	for i := 1; i <= 5; i++ {
		h := beh.OnBulletHit(ctx, pikaBasicNormal, 2002)
		if i < 5 && h.Buffs[4].TemplateID != pikaMarkBuffs[i-1] {
			t.Fatalf("expected mark %d at hit %d, got %+v", pikaMarkBuffs[i-1], i, h.Buffs)
		}
		if i == 5 {
			if h.Buffs[4].TemplateID != pikaBuffStun || len(h.AreaHits) != 1 || h.AreaHits[0].ExtraTrueMaxHPPct != 0.10 {
				t.Fatalf("expected stun 321111 + 10%% MaxHP burst on 5th mark, got %+v", h)
			}
		}
	}

	// 1. E (321201): 150ms windup (locked, CC-only interrupt) -> 360px dash + 4s mobile contact aura (1.85x + 2 marks)
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || eRes.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	if nonCC := beh.OnTakeDamage(ctx, 2002, 50, false); len(nonCC.SkillStops) != 0 {
		t.Fatalf("non-CC damage must not interrupt E windup, got %+v", nonCC)
	}
	beh.mu.Lock()
	eAt := beh.readyAtMS
	beh.mu.Unlock()
	farCtx := newPikachuTestCtx()
	farCtx.Actors = []ActorPosSnapshot{{ID: 2002, Camp: 2, X: 650, Y: 500, Alive: true}}
	eDash := beh.OnTick(farCtx, eAt)
	if len(eDash.Moves) != 1 || eDash.Moves[0].MoveType != 3 {
		t.Fatalf("expected E dash MoveType 3 at +150ms, got %+v", eDash)
	}
	// Contact aura hits 2002 within 73px when Pikachu moves close at eAt+20
	moveCtx := newPikachuTestCtx()
	moveCtx.Actors = []ActorPosSnapshot{{ID: 2002, Camp: 2, X: 650, Y: 500, Alive: true}}
	moveCtx.PosX = 600
	eContact := beh.OnTick(moveCtx, eAt+20)
	if len(eContact.AreaHits) != 1 || eContact.AreaHits[0].DamageMult != 1.85 || len(eContact.Buffs) == 0 {
		t.Fatalf("expected mobile contact aura hit on 2002, got %+v", eContact)
	}

	// 2. Space (321301): 50% DR 5s + 10 ticks of 0.75x energy (30% lifesteal, +1 mark)
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if sp.DamageReducePct != 0.5 || sp.DamageReduceMS != 5000 || len(sp.Buffs) != 4 {
		t.Fatalf("unexpected Space start: %+v", sp)
	}
	for tick := 1; tick <= 10; tick++ {
		beh.mu.Lock()
		tSp := beh.dischargeNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.75 || tk.AreaHits[0].Lifesteal != 0.3 || !tk.AreaHits[0].Periodic || tk.AreaHits[0].OnAreaHitTargets == nil {
			t.Fatalf("unexpected Space tick %d: %+v", tick, tk)
		}
	}

	// 3. R (321401): 2 charges, 150ms windup -> piercing HitRadius 84 1.55x energy + slow 321402 + 1s charge refund on hit
	r1 := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if r1.Skills[0].Ready != 1 || !r1.Cooldowns[0].HasCount || r1.Cooldowns[0].Count != 1 {
		t.Fatalf("unexpected R1 windup: %+v", r1)
	}
	beh.mu.Lock()
	r1At := beh.readyAtMS
	beh.mu.Unlock()
	r1Fire := beh.OnTick(ctx, r1At)
	if len(r1Fire.Fires) != 1 || !r1Fire.Fires[0].Piercing || r1Fire.Fires[0].HitRadius != 84 || r1Fire.Fires[0].DamageMult != 1.55 {
		t.Fatalf("unexpected R1 fire: %+v", r1Fire)
	}
	r2 := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(r2.Skills) != 1 {
		t.Fatalf("expected R2 charge, got %+v", r2)
	}
	beh.mu.Lock()
	r2At := beh.readyAtMS
	beh.mu.Unlock()
	beh.OnTick(ctx, r2At)
	r3 := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(r3.Skills) != 0 {
		t.Fatalf("expected no 3rd R charge, got %+v", r3)
	}
}
