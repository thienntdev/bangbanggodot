package game

import (
	"testing"
	"time"
)

func newAngelTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 111,
		TankID:  10000061,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2950,
			MP:         100,
			MoveSpeed:  155,
			FireRateMS: 900,
			Combat: CombatStats{
				Attack:    225,
				Armor:     197,
				Pierce:    27,
				EnergyAtk: 225,
				EnergyDef: 197,
				EnergyPen: 27,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestAngelRegistrationAndDualForms(t *testing.T) {
	b := NewTankBehavior(10000061)
	if _, ok := b.(*AngelBehavior); !ok {
		t.Fatalf("expected *AngelBehavior, got %T", b)
	}
	ctx := newAngelTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	sp := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if sp.DamageReducePct != 0.25 || len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != agBuffHolyDR {
		t.Fatalf("expected Holy form 25%% DR on OnSpawnResult, got %+v", sp)
	}

	// Holy basic & E
	hb := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(hb.Fires) != 1 || hb.Fires[0].Template != agHolyBasic || hb.Fires[0].School != "energy" {
		t.Fatalf("unexpected Holy basic: %+v", hb.Fires)
	}
	he := b.OnUseSkill(ctx, 1, 211, 700, 500)
	if he.HealSelfMaxPct <= 0 || len(he.Fires) != 1 || he.Fires[0].Template != agHolyEBounce {
		t.Fatalf("unexpected Holy E: %+v", he)
	}

	// Holy Space -> sanctuary at +1000ms
	hs := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if hs.ImmuneMS != 1000 {
		t.Fatalf("expected 1000ms immunity on Holy Space, got %+v", hs)
	}
	hsTick := b.OnTick(ctx, now+1050)
	if !hsTick.CleanseCC || hsTick.ImmuneMS != 2000 || hsTick.HealSelfMaxPct <= 0 || len(hsTick.AreaHits) != 1 || !hsTick.AreaHits[0].NoDamage {
		t.Fatalf("unexpected Holy Sanctuary tick at +1000ms: %+v", hsTick)
	}

	// Switch to Fallen form via R
	sw := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if !sw.ClearDamageReduce || len(sw.SlotSwaps) != 4 || sw.SlotSwaps[0].SkillID != agFallenBasic {
		t.Fatalf("unexpected form switch to Fallen: %+v", sw)
	}

	fb := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(fb.Fires) != 1 || fb.Fires[0].Template != agFallenBasic || fb.Fires[0].DamageMult != 1.25 {
		t.Fatalf("unexpected Fallen basic: %+v", fb.Fires)
	}

	fs := b.OnUseSkill(ctx, 2, 0, 500, 500)
	if len(fs.AreaHits) != 1 || fs.AreaHits[0].Template != agFallenSpace || fs.AreaHits[0].Radius != 216 {
		t.Fatalf("unexpected Fallen Space: %+v", fs.AreaHits)
	}

	fe := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(fe.Skills) != 1 || fe.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Fallen E windup: %+v", fe)
	}
	feTick := b.OnTick(ctx, time.Now().UnixMilli()+550)
	if len(feTick.AreaHits) != 1 || feTick.AreaHits[0].Shape != "cone" {
		t.Fatalf("expected Fallen E cone pull after 500ms, got %+v", feTick.AreaHits)
	}
}
