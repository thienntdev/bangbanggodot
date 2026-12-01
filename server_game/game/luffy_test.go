package game

import (
	"testing"
)

func newLuffyTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1023,
		TankID:  10000046,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000046),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestLuffyRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000046)
	if _, ok := beh.(*LuffyBehavior); !ok {
		t.Fatalf("expected *LuffyBehavior for 10000046, got %T", beh)
	}
	cfg := GetTankConfig(10000046)
	if cfg == nil {
		t.Fatal("missing tank config for 10000046")
	}
	if cfg.Combat.Attack != 274 || cfg.Combat.Pierce != 29 || cfg.HP != 3328 {
		t.Fatalf("unexpected Luffy stats: %+v", cfg)
	}
}

func TestLuffyBasicEPushWallSlamSpace5PunchesAndPassiveImmune(t *testing.T) {
	ctx := newLuffyTestCtx()
	beh := NewTankBehavior(10000046).(*LuffyBehavior)
	beh.OnSpawn(ctx)

	// 0. Basic attack 320100: 1.0x physical
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "physical" || b.Fires[0].DamageMult != 1.0 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// No R skill (slot 10)
	r := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Fires) != 0 || len(r.AreaHits) != 0 {
		t.Fatalf("expected empty result for slot 10 on Luffy, got %+v", r)
	}

	// 1. E (320301): 360x72 rect, 1.24x physical + push + wall slam stun 320411
	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || len(eRes.AreaHits) != 1 || eRes.AreaHits[0].DamageMult != 1.24 || !eRes.AreaHits[0].PushTargets || eRes.AreaHits[0].WallSlamBuff != luffyBuffWallStun {
		t.Fatalf("unexpected E push: %+v", eRes)
	}

	// 2. Space (320201): 1000ms channel, 5 cone punches of 0.91x physical
	sp := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if !sp.BypassMPCost || len(sp.Moves) != 1 || sp.Moves[0].MoveType != 5 || len(sp.AreaHits) != 1 {
		t.Fatalf("unexpected Space channel start: %+v", sp)
	}
	for tick := 1; tick <= 5; tick++ {
		beh.mu.Lock()
		tSp := beh.channelNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].Shape != "cone" || tk.AreaHits[0].DamageMult != 0.91 {
			t.Fatalf("unexpected Space punch %d: %+v", tick, tk)
		}
		if tick == 5 && len(tk.SkillStops) != 1 {
			t.Fatalf("expected SkillStop on 5th punch, got %+v", tk)
		}
	}

	// 3. Passive (320101): heavy damage below 40% HP threshold grants 3000ms ImmuneMS
	dmg := beh.OnTakeDamage(ctx, 2002, 2100, true)
	if dmg.ImmuneMS != 3000 || len(dmg.Buffs) != 1 || dmg.Buffs[0].TemplateID != luffyBuffImmune {
		t.Fatalf("expected 3000ms immune passive trigger, got %+v", dmg)
	}
}
