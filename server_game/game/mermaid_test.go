package game

import (
	"testing"
	"time"
)

func newMermaidTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 114,
		TankID:  10000065,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 750,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2350,
			MP:         100,
			MoveSpeed:  170,
			FireRateMS: 900,
			Combat: CombatStats{
				Attack:    107,
				Armor:     165,
				Pierce:    18,
				EnergyAtk: 256,
				EnergyDef: 138,
				EnergyPen: 28,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestMermaidRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000065)
	if _, ok := b.(*MermaidBehavior); !ok {
		t.Fatalf("expected *MermaidBehavior, got %T", b)
	}
	ctx := newMermaidTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	tick := b.OnTick(ctx, now)
	if len(tick.Buffs) != 1 || tick.Buffs[0].TemplateID != mmPassiveBuff {
		t.Fatalf("expected passive ocean will buff %d, got %+v", mmPassiveBuff, tick.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mmBasicWave || basic.Fires[0].School != "energy" {
		t.Fatalf("unexpected basic wave fire: %+v", basic.Fires)
	}

	// E geyser explodes at +800ms via RunEvenDead DelayedAction
	eRes := b.OnUseSkill(ctx, 1, 0, 750, 500)
	if len(eRes.Objects) != 1 || eRes.Objects[0].Template != mmSkillE {
		t.Fatalf("unexpected E geyser object: %+v", eRes.Objects)
	}
	if len(eRes.Delayed) != 1 || eRes.Delayed[0].DelayMS != 800 || !eRes.Delayed[0].RunEvenDead {
		t.Fatalf("expected E to schedule 800ms RunEvenDead DelayedAction, got %+v", eRes.Delayed)
	}
	eHit := eRes.Delayed[0].Run()
	if len(eHit.AreaHits) != 1 || eHit.AreaHits[0].DamageMult != 2.16 || eHit.AreaHits[0].MarkBuff != mmBuffMark || eHit.AreaHits[0].MarkTrueMaxHPPct != 0.10 {
		t.Fatalf("expected 2.16x + 10%% MaxHP mark proc on E explosion, got %+v", eHit.AreaHits)
	}

	// Space wave after 500ms windup (and CC interrupt cancels it)
	sp := b.OnUseSkill(ctx, 2, 0, 900, 500)
	if len(sp.Skills) != 1 || sp.Skills[0].Ready != 1 || len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	spFire := sp.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Controlled: false})
	if len(spFire.Fires) != 1 || !spFire.Fires[0].Piercing || !spFire.Fires[0].ThroughWalls || spFire.Fires[0].DamageMult != 4.44 || spFire.Fires[0].HitRadius != 120 || spFire.Fires[0].StructureDmgMult != 0.50 {
		t.Fatalf("expected 4.44x piercing/through-walls/120-radius Space wave, got %+v", spFire.Fires)
	}

	// Space CC cancel during ready emits SkillStops 1583 and prevents firing
	spCC := b.OnUseSkill(ctx, 2, 0, 900, 500)
	ccStop := spCC.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500, Controlled: true})
	if len(ccStop.SkillStops) != 1 || ccStop.SkillStops[0].SkillID != mmSkillSpace || len(ccStop.Fires) != 0 {
		t.Fatalf("expected CC during Space windup to emit SkillStops 340301 without firing, got %+v", ccStop)
	}

	// Space hit on marked target procs 10% MaxHP true damage
	spMarkHit := b.OnBulletHit(&ActorContext{ActorID: 114, TargetX: 700, TargetY: 500, TargetHasPassiveMark: true}, mmSkillSpace, 214)
	if len(spMarkHit.AreaHits) != 1 || spMarkHit.AreaHits[0].School != "true" || spMarkHit.AreaHits[0].TargetMaxHPPct != 0.10 {
		t.Fatalf("expected Space hit on marked target to proc 10%% MaxHP true damage, got %+v", spMarkHit.AreaHits)
	}

	// R burst + shield + 3000ms CD refund (ExplodeOnExpire + ThroughWalls + HitRadius 48)
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Template != mmSkillR || !rRes.Fires[0].ThroughWalls || !rRes.Fires[0].ExplodeOnExpire || rRes.Fires[0].HitRadius != 48 {
		t.Fatalf("unexpected R fire: %+v", rRes.Fires)
	}
	rHit := b.OnBulletHit(ctx, mmSkillR, 214)
	if len(rHit.AreaHits) != 1 || rHit.AreaHits[0].DamageMult != 2.05 || rHit.AreaHits[0].MarkTrueMaxHPPct != 0.10 {
		t.Fatalf("expected 2.05x R burst + 10%% MaxHP mark proc on hit, got %+v", rHit.AreaHits)
	}
	cb := rHit.AreaHits[0].OnAreaHit(1)
	if len(cb.Shields) != 1 || cb.Shields[0].Amount != 384 || len(cb.CooldownPcts) != 1 || cb.CooldownPcts[0].ReduceMS != 3000 {
		t.Fatalf("unexpected R shield/ReduceMS=3000 refund callback: %+v", cb)
	}
}
