package game

import (
	"math"
	"testing"
	"time"
)

func newTimeGoddessTestContext() (*TimeGoddessBehavior, *ActorContext) {
	b := NewTankBehavior(tgTankID)
	tg, ok := b.(*TimeGoddessBehavior)
	if !ok {
		panic("expected *TimeGoddessBehavior")
	}
	cfg := GetTankConfig(tgTankID)
	ctx := &ActorContext{
		ActorID: 1013,
		TankID:  tgTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 860,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	tg.OnSpawn(ctx)
	return tg, ctx
}

func TestTimeGoddessRegistrationAndAmmoReload(t *testing.T) {
	tg, ctx := newTimeGoddessTestContext()

	// 5 basic shots drain 100 MP -> 5th triggers reload
	for i := 0; i < 5; i++ {
		f := tg.OnUseSkill(ctx, 0, 0, 900, 500)
		if len(f.Fires) != 1 || f.MPGain != -20 || !f.Fires[0].ThroughWalls {
			t.Fatalf("shot %d mismatch: %+v", i, f)
		}
	}
	blocked := tg.OnUseSkill(ctx, 0, 0, 900, 500)
	if len(blocked.Fires) != 0 {
		t.Fatalf("expected shot blocked at 0 MP")
	}

	now := time.Now().UnixMilli()
	rel := tg.OnTick(ctx, now+1100)
	if rel.MPGain != 100 {
		t.Fatalf("expected reload to restore 100 MP, got %d", rel.MPGain)
	}
}

func TestTimeGoddessBasicExplosionAndSkillE(t *testing.T) {
	tg, ctx := newTimeGoddessTestContext()

	hit0 := tg.OnBulletHit(ctx, tgBasicAttack, 2001)
	if len(hit0.AreaHits) != 1 || hit0.AreaHits[0].Radius != 144 || math.Abs(hit0.AreaHits[0].DamageMult-0.75) > 1e-6 {
		t.Fatalf("unexpected basic hit explosion: %+v", hit0.AreaHits)
	}

	e := tg.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e.Fires) != 1 || !e.Fires[0].ThroughWalls || math.Abs(e.Fires[0].DamageMult-1.75) > 1e-6 {
		t.Fatalf("unexpected E fire: %+v", e.Fires)
	}
	hitE := tg.OnBulletHit(ctx, tgSkillE, 2001)
	if len(hitE.Buffs) != 2 || hitE.Buffs[0].TemplateID != tgBuffESleep {
		t.Fatalf("expected E hit to apply sleep %d, got %+v", tgBuffESleep, hitE.Buffs)
	}
}

func TestTimeGoddessSpaceAndRGuardian(t *testing.T) {
	tg, ctx := newTimeGoddessTestContext()

	sp := tg.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 2000 {
		t.Fatalf("expected Space 2000ms rewind delay, got %+v", sp.Delayed)
	}
	rew := sp.Delayed[0].Run()
	if rew.HealSelfMissingPct <= 0 || len(rew.Buffs) == 0 {
		t.Fatalf("unexpected Space rewind result: %+v", rew)
	}

	r := tg.OnUseSkill(ctx, 10, 0, 650, 500)
	if len(r.Objects) != 1 || r.Objects[0].Template != tgObjGuardian {
		t.Fatalf("expected R to spawn guardian %d, got %+v", tgObjGuardian, r.Objects)
	}
	now := time.Now().UnixMilli()
	heal := tg.OnTick(ctx, now+1100)
	if math.Abs(heal.HealSelfMaxPct-0.07) > 1e-6 {
		t.Fatalf("expected guardian heal 7%% MaxHP, got %v", heal.HealSelfMaxPct)
	}
}
