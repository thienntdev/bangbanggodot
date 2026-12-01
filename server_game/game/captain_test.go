package game

import (
	"testing"
)

func newCaptainTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1009,
		TankID:  10000031,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000031),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestCaptainRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000031)
	if _, ok := beh.(*CaptainBehavior); !ok {
		t.Fatalf("expected *CaptainBehavior for 10000031, got %T", beh)
	}
	cfg := GetTankConfig(10000031)
	if cfg == nil {
		t.Fatal("missing tank config for 10000031")
	}
	if cfg.Combat.Attack != 221 || cfg.Combat.Pierce != 30 {
		t.Fatalf("unexpected Captain stats: %+v", cfg.Combat)
	}
}

func TestCaptainAuraEShieldBoomerangSpaceAndR(t *testing.T) {
	ctx := newCaptainTestCtx()
	beh := NewTankBehavior(10000031).(*CaptainBehavior)
	beh.OnSpawn(ctx)

	// E: outbound 0.76x piercing -> return 1.59x piercing + 1200ms charge reduction
	eRes := beh.OnUseSkill(ctx, 1, capSkillE, 800, 500)
	if !eRes.BypassMPCost || beh.eCount != 1 || len(eRes.Fires) != 1 || !eRes.Fires[0].Piercing || eRes.Fires[0].DamageMult != 0.76 {
		t.Fatalf("unexpected E outbound: %+v", eRes)
	}
	if len(eRes.Buffs) != 2 {
		t.Fatalf("expected 2 inspire buffs on E cast, got %+v", eRes.Buffs)
	}
	ret := eRes.Delayed[0].Run()
	if len(ret.Fires) != 1 || ret.Fires[0].Template != capSkillEReturn || !ret.Fires[0].Piercing || ret.Fires[0].DamageMult != 1.59 {
		t.Fatalf("unexpected E return fire: %+v", ret.Fires)
	}

	beh.mu.Lock()
	beforeCharge := beh.eNextChargeMS
	beh.mu.Unlock()
	hRet := beh.OnBulletHit(ctx, capSkillEReturn, 2002)
	if len(hRet.Buffs) != 1 || hRet.Buffs[0].TemplateID != capBuffEStunRet || beh.eNextChargeMS != beforeCharge-1200 {
		t.Fatalf("expected 1000ms stun & 1200ms E charge reduction, got %+v", hRet)
	}

	// Space: 500ms windup -> 1591 shield decaying over 10 ticks
	sp := beh.OnUseSkill(ctx, 2, capSkillSpace, 500, 500)
	if len(sp.Delayed) != 1 || sp.Delayed[0].DelayMS != 500 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	courage := sp.Delayed[0].Run()
	if len(courage.Shields) != 1 || courage.Shields[0].Amount != 1591 || !beh.shieldActive {
		t.Fatalf("expected 1591 Space shield, got %+v", courage)
	}

	// R: 1250ms immunity
	rRes := beh.OnUseSkill(ctx, 10, capSkillR, 500, 500)
	if !rRes.BypassMPCost || rRes.ImmuneMS != 1250 {
		t.Fatalf("expected 1250ms ImmuneMS on R, got %+v", rRes)
	}

	// OnTick: command aura every 1000ms + Space shield decay
	beh.mu.Lock()
	tNow := beh.shieldNextMS
	beh.lastAuraMS = tNow - 1000
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tNow)
	if len(tk.Buffs) < 3 || len(tk.Shields) != 1 || tk.Shields[0].Amount != -159 {
		t.Fatalf("expected command aura buffs & -159 shield decay in OnTick, got %+v", tk)
	}
}
