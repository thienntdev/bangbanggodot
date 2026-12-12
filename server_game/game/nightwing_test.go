package game

import (
	"testing"
	"time"
)

func TestNightWingRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(10000114)
	if beh == nil {
		t.Fatalf("expected tank 10000114 to be registered")
	}
	nw, ok := beh.(*NightWingBehavior)
	if !ok {
		t.Fatalf("expected *NightWingBehavior, got %T", beh)
	}

	ctx := &ActorContext{
		ActorID:    1001,
		TankID:     10000114,
		Camp:       1,
		PosX:       300,
		PosY:       300,
		HP:         2000,
		MaxHP:      2258,
		MP:         100,
		HasMP:      true,
		PhysAttack: 200,
		Actors: []ActorPosSnapshot{
			{ID: 1001, TankID: 10000114, Camp: 1, X: 300, Y: 300, Alive: true},
			{ID: 2001, TankID: 10000019, Camp: 2, X: 450, Y: 300, Alive: true},
		},
	}
	nw.OnSpawn(ctx)

	spawnRes := nw.OnSpawnResult(ctx)
	if spawnRes.MPGain != 100 || len(spawnRes.Buffs) != 4 {
		t.Fatalf("unexpected OnSpawnResult: %+v", spawnRes)
	}

	// Basic attack 390100
	res0 := nw.OnUseSkill(ctx, 0, 0, 450, 300)
	if len(res0.Fires) != 1 || res0.Fires[0].Template != nwBasicAttack || res0.Fires[0].Speed != 583 || res0.Fires[0].ProximityScaleRef != 408 {
		t.Fatalf("unexpected basic fire: %+v", res0.Fires)
	}
	if len(res0.Cooldowns) != 1 || res0.Cooldowns[0].SlotNo != 0 {
		t.Fatalf("expected Slot 0 cooldown, got %+v", res0.Cooldowns)
	}

	// SlotOnCD guard
	ctxCD := *ctx
	ctxCD.SlotOnCD = true
	if nw.OnUseSkill(&ctxCD, 0, 0, 450, 300).HasEffects() {
		t.Fatalf("expected empty result when SlotOnCD is true")
	}

	// 5 basic hits trigger wound 390115 + 390117
	for i := 1; i <= 5; i++ {
		hit := nw.OnBulletHit(ctx, nwBasicAttack, 2001)
		if i < 5 {
			if len(hit.Buffs) == 0 || hit.Buffs[len(hit.Buffs)-1].TemplateID != nwBuffMark0+uint32(i) {
				t.Fatalf("hit %d: expected mark %d, got %+v", i, nwBuffMark0+uint32(i), hit.Buffs)
			}
		} else {
			foundWound := false
			for _, b := range hit.Buffs {
				if b.TemplateID == nwBuffWound1 {
					foundWound = true
				}
			}
			if !foundWound {
				t.Fatalf("hit 5: expected wound 390115, got %+v", hit.Buffs)
			}
		}
	}

	// E skill 390201 -> enhanced basic 390221 (1166 speed)
	resE := nw.OnUseSkill(ctx, 1, 0, 300, 300)
	if len(resE.SlotSwaps) != 1 || resE.SlotSwaps[0].SkillID != nwBasicEnh {
		t.Fatalf("unexpected E result: %+v", resE)
	}
	resEnh := nw.OnUseSkill(ctx, 0, 0, 450, 300)
	if len(resEnh.Fires) != 1 || resEnh.Fires[0].Template != nwBasicEnh || resEnh.Fires[0].Speed != 1166 || resEnh.Fires[0].DamageMult != 0.75 {
		t.Fatalf("unexpected enhanced basic fire: %+v", resEnh.Fires)
	}
	ctxLowMP := *ctx
	ctxLowMP.MP = 50
	hitEnh := nw.OnBulletHit(&ctxLowMP, nwBasicEnh, 2001)
	if hitEnh.MPGain != 30 {
		t.Fatalf("expected +30 MP (+5 mark +25 enh), got %d", hitEnh.MPGain)
	}

	// Space 390301: windup move lock + CC interrupt + ghost dart heal 0.25*Attack
	resSp := nw.OnUseSkill(ctx, 2, 2001, 450, 300)
	if len(resSp.Delayed) != 1 || resSp.Delayed[0].RunEx == nil {
		t.Fatalf("unexpected Space result: %+v", resSp)
	}
	if !nw.IsMoveLocked(time.Now().UnixMilli() + 20) {
		t.Fatalf("expected IsMoveLocked during Space 100ms windup")
	}
	ccCtx := *ctx
	ccCtx.Controlled = true
	ccRes := nw.OnTakeDamage(&ccCtx, 2001, 50, false)
	if len(ccRes.SkillStops) != 1 || ccRes.SkillStops[0].SkillID != nwSkillSpace {
		t.Fatalf("expected SkillStop on Space windup CC, got %+v", ccRes.SkillStops)
	}
	ghostHit := nw.OnBulletHit(ctx, nwBulletGhost, 2001)
	if ghostHit.HealSelfFlat != 50 {
		t.Fatalf("expected 0.25*200 = 50 flat heal on 390311 hit, got %d", ghostHit.HealSelfFlat)
	}

	// R 390401: windup -> 3 piercing darts 907px/s with OnEnd return dart 390411 1303px/s
	resR := nw.OnUseSkill(ctx, 10, 0, 500, 300)
	if len(resR.Delayed) != 1 || resR.Delayed[0].RunEx == nil {
		t.Fatalf("unexpected R result: %+v", resR)
	}
	rFires := resR.Delayed[0].RunEx(&DelayedContext{PosX: 300, PosY: 300})
	if len(rFires.Fires) != 3 || rFires.Fires[0].Speed != 907 || !rFires.Fires[0].Piercing || rFires.Fires[0].OnEnd == nil {
		t.Fatalf("unexpected R delayed fires: %+v", rFires.Fires)
	}
	retRes := rFires.Fires[0].OnEnd(708, 300)
	if len(retRes.Fires) != 1 || retRes.Fires[0].Template != nwBulletReturn || !retRes.Fires[0].ReturnToCaster || !retRes.Fires[0].HomingInterceptable || !retRes.Fires[0].BlockEndsBullet || retRes.Fires[0].Speed != 1303 {
		t.Fatalf("unexpected R return dart: %+v", retRes.Fires)
	}
	if len(resR.Cooldowns) != 1 || !resR.Cooldowns[0].HasCount || resR.Cooldowns[0].Count != 1 {
		t.Fatalf("expected R HasCount=true Count=1, got %+v", resR.Cooldowns)
	}
	// R recharge in OnTick emits CooldownEvent
	tickR := nw.OnTick(ctx, time.Now().UnixMilli()+9000)
	if len(tickR.Cooldowns) != 1 || !tickR.Cooldowns[0].HasCount || tickR.Cooldowns[0].Count != 2 {
		t.Fatalf("expected R recharge CooldownEvent Count=2 in OnTick, got %+v", tickR.Cooldowns)
	}
	// live.Controlled during R windup emits SkillStopEvent
	resR2 := nw.OnUseSkill(ctx, 10, 0, 500, 300)
	if stopRes := resR2.Delayed[0].RunEx(&DelayedContext{Controlled: true}); len(stopRes.SkillStops) != 1 || stopRes.SkillStops[0].SkillID != nwSkillR {
		t.Fatalf("expected SkillStop on R live.Controlled, got %+v", stopRes.SkillStops)
	}
	rHit := nw.OnBulletHit(ctx, nwBulletReturn, 2001)
	if len(rHit.CooldownPcts) != 1 || rHit.CooldownPcts[0].Factor != 0.9 {
		t.Fatalf("expected E CD *0.9 on R return hit, got %+v", rHit.CooldownPcts)
	}
}

func TestNightWingWoundMovementTrueDamageAndDodge(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(1001, 2258, 1, 10000114, 300, 300)
	bs.AddMember(2001, 3000, 2, 10000019, 400, 300)
	now := time.Now().UnixMilli()

	// Apply 390115 wound from Night Wing (1001) onto enemy (2001)
	bs.ApplyBuff(BuffEvent{TargetID: 2001, TemplateID: nwBuffWound1, Stacks: 1, DurationMS: 3000}, 1001, now)
	positions := map[uint32]*MemberPos{
		1001: {X: 300, Y: 300},
		2001: {X: 400, Y: 300},
	}
	// First tick initializes LastX/LastY
	bs.Tick(positions)
	hpBefore := bs.States[2001].HP
	// Enemy moves 105px in active movement step -> triggers 0.5*Attack true damage
	positions[2001].X = 505
	tr := bs.Tick(positions)
	if bs.States[2001].HP >= hpBefore {
		t.Fatalf("expected 390115 wound movement true damage on enemy 2001, before=%d after=%d", hpBefore, bs.States[2001].HP)
	}
	if len(tr.TakeDamages) == 0 || tr.TakeDamages[0].School != "true" {
		t.Fatalf("expected true damage TakeDamageEvent from wound, got %+v", tr.TakeDamages)
	}
	// 25% dodge passive (390103 -> 390131) in BattleState
	bs.ApplyBuff(BuffEvent{TargetID: 1001, TemplateID: 390103, Stacks: 1, DurationMS: 0}, 1001, now)
	dodged := false
	for i := 0; i < 60; i++ {
		hitNow := now + int64(i)*600
		tRes, _ := bs.ApplyAreaHit(2001, 2, AreaHitEvent{
			Shape: "circle", StartX: 300, StartY: 300, DestX: 300, DestY: 300, Radius: 100, School: "physical", DamageMult: 1.0,
		}, positions, hitNow)
		for _, bf := range tRes.Buffs {
			if bf.TargetID == 1001 && bf.TemplateID == nwBuffDodgeFX {
				dodged = true
				break
			}
		}
		if dodged {
			break
		}
	}
	if !dodged {
		t.Fatalf("expected Night Wing 390103 25%% dodge to trigger 390131 within 60 hits")
	}
}
