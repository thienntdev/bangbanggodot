package game

import (
	"math"
	"testing"
	"time"
)

func newElsaTestContext() (*ElsaBehavior, *ActorContext) {
	b := NewTankBehavior(elTankID)
	el, ok := b.(*ElsaBehavior)
	if !ok {
		panic("expected *ElsaBehavior")
	}
	cfg := GetTankConfig(elTankID)
	ctx := &ActorContext{
		ActorID: 1006,
		TankID:  elTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  cfg,
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	el.OnSpawn(ctx)
	return el, ctx
}

func TestElsaRegistration(t *testing.T) {
	b := NewTankBehavior(elTankID)
	if _, ok := b.(*ElsaBehavior); !ok {
		t.Fatalf("expected *ElsaBehavior for tank %d, got %T", elTankID, b)
	}
}

func TestElsaPassiveMarkOnSkillDamage(t *testing.T) {
	el, ctx := newElsaTestContext()

	res := el.OnTakeDamage(ctx, 2001, 300, true)
	foundMark := false
	for _, b := range res.Buffs {
		if b.TargetID == 2001 && b.TemplateID == elBuffMark4 && b.DurationMS == 2000 {
			foundMark = true
		}
	}
	if !foundMark {
		t.Fatalf("expected skill damage to mark attacker with %d, got %+v", elBuffMark4, res.Buffs)
	}
}

func TestElsaSkillE(t *testing.T) {
	el, ctx := newElsaTestContext()

	e := el.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e.Cooldowns) != 1 || e.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected E cooldown 6000ms, got %+v", e.Cooldowns)
	}
	if len(e.Delayed) != 1 || e.Delayed[0].DelayMS != 200 {
		t.Fatalf("expected E 200ms windup, got %+v", e.Delayed)
	}
	hit := e.Delayed[0].RunEx(&DelayedContext{PosX: 500, PosY: 500}).AreaHits[0]
	if hit.Shape != "cone" || hit.Radius != 360 || hit.AngleDeg != 60 || math.Abs(hit.DamageMult-1.88) > 1e-6 || hit.MarkBuff != elBuffMark4 || math.Abs(hit.MarkBonusMult-1.5) > 1e-6 || !hit.PushRadial || hit.PushDist != 216 {
		t.Fatalf("unexpected E cone hit: %+v", hit)
	}
}

func TestElsaSpaceChannelAndCancel(t *testing.T) {
	el, ctx := newElsaTestContext()

	sp := el.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp.SlotSwaps) != 1 || sp.SlotSwaps[0].SkillID != elSkillSpCancel {
		t.Fatalf("expected Space to swap slot 2 to cancel %d, got %+v", elSkillSpCancel, sp.SlotSwaps)
	}

	// Wave 1 at +750ms
	now := time.Now().UnixMilli()
	w1 := el.OnTick(ctx, now+800)
	if len(w1.AreaHits) != 1 || math.Abs(w1.AreaHits[0].DamageMult-1.77) > 1e-6 || w1.AreaHits[0].Radius != 216 {
		t.Fatalf("unexpected Space wave 1: %+v", w1.AreaHits)
	}

	// Cancel after >= 1000ms
	el.mu.Lock()
	el.channelBegin = now - 1100
	el.mu.Unlock()
	cancel := el.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(cancel.SlotSwaps) != 1 || cancel.SlotSwaps[0].SkillID != elSkillSpace {
		t.Fatalf("expected cancel to restore slot 2 to %d, got %+v", elSkillSpace, cancel.SlotSwaps)
	}
}

func TestElsaSkillRCharges(t *testing.T) {
	el, ctx := newElsaTestContext()

	r1 := el.OnUseSkill(ctx, 10, 0, 800, 500)
	r2 := el.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r1.Delayed) != 1 || len(r2.Delayed) != 1 {
		t.Fatalf("expected 2 R charges to succeed")
	}
	hit := r1.Delayed[0].Run().AreaHits[0]
	if hit.Radius != 168 || math.Abs(hit.DamageMult-2.37) > 1e-6 || hit.MarkBuff != elBuffMark4 {
		t.Fatalf("unexpected R blast: %+v", hit)
	}

	r3 := el.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r3.Delayed) != 0 {
		t.Fatalf("expected 3rd R cast blocked when out of charges")
	}

	now := time.Now().UnixMilli()
	el.OnTick(ctx, now+8100)
	r4 := el.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r4.Delayed) != 1 {
		t.Fatalf("expected R charge recharged after 8000ms")
	}
}

func TestElsaSpawn_DamageCap15Pct_And_ChannelInterrupt(t *testing.T) {
	el, ctx := newElsaTestContext()
	spawnRes := el.OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 5 || len(spawnRes.SlotSwaps) != 1 || !spawnRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("unexpected OnSpawnResult: %+v", spawnRes)
	}

	// Verify 15% MaxHP damage cap via applyDefenseModifiersEx when 381102 is active
	bs := NewBattleState(60000)
	bs.AddMember(ctx.ActorID, 2000, 1, elTankID, 500, 500)
	now := time.Now().UnixMilli()
	for _, bf := range spawnRes.Buffs {
		bs.ApplyBuff(bf, ctx.ActorID, now)
	}
	cappedDmg, immune := applyDefenseModifiersEx(nil, bs.States[ctx.ActorID], 900, now, "energy", false)
	if immune || cappedDmg != 300 {
		t.Fatalf("expected 15%% MaxHP damage cap (300) on 2000 MaxHP Elsa, got dmg=%d immune=%v", cappedDmg, immune)
	}

	// Space channel interrupted by CC stops channel with PreserveCooldown
	el.OnUseSkill(ctx, 2, 0, 700, 500)
	if !el.IsMoveLocked(ctx, now+50) {
		t.Fatalf("expected IsMoveLocked during Space channel")
	}
	ccRes := el.OnTakeDamage(&ActorContext{ActorID: ctx.ActorID, Controlled: true}, 2001, 10, true)
	if len(ccRes.SkillStops) != 1 || len(ccRes.SlotSwaps) != 1 || !ccRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected Space channel stop with PreserveCooldown on CC, got %+v", ccRes)
	}
	if el.IsMoveLocked(ctx, now+60) {
		t.Fatalf("expected IsMoveLocked=false after channel interrupt")
	}
}
