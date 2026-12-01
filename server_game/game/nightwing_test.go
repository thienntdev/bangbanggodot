package game

import (
	"math"
	"testing"
	"time"
)

func newNightWingTestContext() (*NightWingBehavior, *ActorContext) {
	b := NewTankBehavior(nwTankID)
	nw, ok := b.(*NightWingBehavior)
	if !ok {
		panic("expected *NightWingBehavior")
	}
	cfg := GetTankConfig(nwTankID)
	ctx := &ActorContext{
		ActorID: 1014,
		TankID:  nwTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	nw.OnSpawn(ctx)
	return nw, ctx
}

func TestNightWingRegistrationAndMarks(t *testing.T) {
	nw, ctx := newNightWingTestContext()

	// 5 basic hits trigger wound 390115
	var hitRes ActionResult
	for i := 0; i < 5; i++ {
		hitRes = nw.OnBulletHit(ctx, nwBasicAttack, 2001)
	}
	foundWound := false
	for _, b := range hitRes.Buffs {
		if b.TemplateID == nwBuffWound1 && !b.Remove {
			foundWound = true
		}
	}
	if !foundWound {
		t.Fatalf("expected 5th hit to trigger wound %d, got %+v", nwBuffWound1, hitRes.Buffs)
	}
}

func TestNightWingSkillEAndEnhancedBasic(t *testing.T) {
	nw, ctx := newNightWingTestContext()

	e := nw.OnUseSkill(ctx, 1, 0, 500, 500)
	if e.MPGain != -15 || len(e.SlotSwaps) != 1 || e.SlotSwaps[0].SkillID != nwBasicEnh {
		t.Fatalf("unexpected E cast: %+v", e)
	}

	enh := nw.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(enh.Fires) != 1 || enh.Fires[0].Template != nwBasicEnh || math.Abs(enh.Fires[0].DamageMult-0.75) > 1e-6 {
		t.Fatalf("unexpected enhanced basic: %+v", enh.Fires)
	}
	hit := nw.OnBulletHit(ctx, nwBasicEnh, 2001)
	if hit.MPGain != 15 { // 85 MP + 30 capped at 100 -> +15
		t.Fatalf("expected +15 MP capped at 100, got %d", hit.MPGain)
	}
}

func TestNightWingSpaceAndR(t *testing.T) {
	nw, ctx := newNightWingTestContext()

	sp := nw.OnUseSkill(ctx, 2, 2001, 700, 500)
	if sp.MPGain != -60 || len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 100 {
		t.Fatalf("unexpected Space cast: %+v", sp)
	}
	sp.Delayed[0].Run()
	now := time.Now().UnixMilli()
	ghost := nw.OnTick(ctx, now+300)
	if len(ghost.Fires) != 1 || ghost.Fires[0].Template != nwBulletGhost {
		t.Fatalf("expected Space ghost dart, got %+v", ghost.Fires)
	}

	r := nw.OnUseSkill(ctx, 10, 0, 800, 500)
	if r.MPGain != -25 || len(r.Delayed) != 1 || r.Delayed[0].DelayMS != 100 {
		t.Fatalf("unexpected R cast: %+v", r)
	}
	darts := r.Delayed[0].Run()
	if len(darts.Fires) != 3 || math.Abs(darts.Fires[0].DamageMult-0.15) > 1e-6 {
		t.Fatalf("expected 3 R darts at 0.15x, got %+v", darts.Fires)
	}
	hitR := nw.OnBulletHit(ctx, nwSkillR, 2001)
	if len(hitR.CooldownPcts) != 1 || math.Abs(hitR.CooldownPcts[0].Factor-0.9) > 1e-6 {
		t.Fatalf("expected R hit to reduce E CD by 10%%, got %+v", hitR.CooldownPcts)
	}
}
