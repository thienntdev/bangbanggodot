package game

import (
	"testing"
	"time"
)

func newMinionTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 110,
		TankID:  10000060,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2250,
			MP:         100,
			MoveSpeed:  165,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    234,
				Armor:     180,
				Pierce:    30,
				EnergyAtk: 107,
				EnergyDef: 153,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestMinionRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000060)
	if _, ok := b.(*MinionBehavior); !ok {
		t.Fatalf("expected *MinionBehavior, got %T", b)
	}
	ctx := newMinionTestCtx()
	b.OnSpawn(ctx)

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != mnBasicBanana || basic.Fires[0].School != "physical" {
		t.Fatalf("unexpected basic banana fire: %+v", basic.Fires)
	}

	// E turret 2 charges
	e1 := b.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1.Objects) != 1 || e1.Objects[0].Template != mnObjTurret {
		t.Fatalf("unexpected E1 turret: %+v", e1.Objects)
	}
	_ = b.OnUseSkill(ctx, 1, 0, 750, 500)
	if e3 := b.OnUseSkill(ctx, 1, 0, 800, 500); len(e3.Objects) != 0 {
		t.Fatalf("expected 3rd E rejected at 0 charges")
	}

	now := time.Now().UnixMilli()
	turretTick := b.OnTick(ctx, now+1050)
	if len(turretTick.Fires) != 2 || turretTick.Fires[0].Template != mnBulletTurret {
		t.Fatalf("expected 2 turret rockets at +1000ms, got %+v", turretTick.Fires)
	}

	// Space device: blast 3.98x at +1000ms and part drop at +4000ms
	sp := b.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp.Objects) != 2 {
		t.Fatalf("unexpected Space prepare objects: %+v", sp.Objects)
	}
	spStart := b.OnTick(ctx, time.Now().UnixMilli()+1050)
	if len(spStart.AreaHits) != 1 || spStart.AreaHits[0].DamageMult != 3.98 {
		t.Fatalf("expected 3.98x Space blast at +1000ms, got %+v", spStart.AreaHits)
	}
	spEnd := b.OnTick(ctx, time.Now().UnixMilli()+4100)
	if len(spEnd.Objects) == 0 || spEnd.Objects[0].Template != mnObjPart {
		t.Fatalf("expected component part drop at +4000ms, got %+v", spEnd.Objects)
	}

	// R freeze laser 1.99x
	rRes := b.OnUseSkill(ctx, 10, 0, 900, 500)
	if len(rRes.Skills) != 1 || rRes.Skills[0].Ready != 1 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rHit := b.OnTick(ctx, time.Now().UnixMilli()+650)
	if len(rHit.AreaHits) != 1 || rHit.AreaHits[0].DamageMult != 1.99 || rHit.AreaHits[0].Shape != "rect" {
		t.Fatalf("expected 1.99x rect freeze laser after 600ms, got %+v", rHit.AreaHits)
	}
	if len(rHit.Skills) != 1 || rHit.Skills[0].Template != mnSkillR || rHit.Skills[0].Ready != 0 {
		t.Fatalf("expected R release SkillEvent with Ready=0, got %+v", rHit.Skills)
	}

	// Turret targeting via ctx.NearestEnemy + ObjectKind check
	if ResolveObjectKind(mnObjTurret, e1.Objects[0].ObjectKind, e1.Objects[0].DestroyOnExpire) != 5 {
		t.Fatalf("expected Minion turret object kind=5 (AINpc)")
	}
	if ResolveObjectKind(mnSkillSpace, sp.Objects[0].ObjectKind, sp.Objects[0].DestroyOnExpire) != 4 {
		t.Fatalf("expected Minion Space prepare object kind=4 (SceneItem)")
	}
	ctxWithEnemy := newMinionTestCtx()
	ctxWithEnemy.TargetX, ctxWithEnemy.TargetY = 0, 0
	ctxWithEnemy.Actors = []ActorPosSnapshot{{ID: 202, Camp: 2, X: 700, Y: 700, HP: 1000, MaxHP: 1000, Alive: true}}
	turretTick2 := b.OnTick(ctxWithEnemy, time.Now().UnixMilli()+5200)
	if len(turretTick2.Fires) == 0 || turretTick2.Fires[0].DestY <= 500 {
		t.Fatalf("expected turret to target live enemy at (700,700) instead of (0,0), got %+v", turretTick2.Fires)
	}
}
