package game

import (
	"testing"
)

func newSpiderManTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1006,
		TankID:  10000008,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000008),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSpiderManRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000008)
	if _, ok := beh.(*SpiderManBehavior); !ok {
		t.Fatalf("expected *SpiderManBehavior for 10000008, got %T", beh)
	}
	cfg := GetTankConfig(10000008)
	if cfg == nil {
		t.Fatal("missing tank config for 10000008")
	}
	if cfg.Combat.EnergyAtk != 271 || cfg.Combat.EnergyPen != 55 {
		t.Fatalf("unexpected Spider Man stats: %+v", cfg.Combat)
	}
}

func TestSpiderManRChargesEnhancedBasicAndWebReset(t *testing.T) {
	ctx := newSpiderManTestCtx()
	beh := NewTankBehavior(10000008).(*SpiderManBehavior)
	beh.OnSpawn(ctx)

	// Cast R -> consumes 1 of 3 charges, swaps slot 0 to 303131, emits HasCount=true
	r0 := beh.OnUseSkill(ctx, 10, spiderSkillR, 700, 500)
	if beh.rCount != 2 || len(r0.SlotSwaps) != 1 || r0.SlotSwaps[0].SkillID != spiderBasicEnhanced {
		t.Fatalf("expected rCount=2 and slot 0 swap to 303131, got rCount=%d, %+v", beh.rCount, r0)
	}
	if len(r0.Cooldowns) != 1 || !r0.Cooldowns[0].HasCount || r0.Cooldowns[0].Count != 2 {
		t.Fatalf("expected HasCount=true Count=2 on R cooldown, got %+v", r0.Cooldowns)
	}
	shot := r0.Delayed[0].Run()
	if len(shot.Fires) != 1 || shot.Fires[0].DamageMult != 1.05 || shot.Fires[0].School != "energy" {
		t.Fatalf("unexpected R fire: %+v", shot.Fires)
	}
	web := shot.Delayed[0].Run()
	if len(web.Objects) != 1 || web.Objects[0].Template != spiderSkillRWeb || len(beh.webs) != 1 {
		t.Fatalf("expected R web SceneItem 303402, got %+v", web.Objects)
	}
	web.Objects[0].OnSpawned(9001)

	// Enhanced basic 303131 -> swaps back to 303100, fires 1.5x energy (686 px/s), hit grants 500ms ImmuneMS, dual pull & web root
	beh.mu.Lock()
	beh.basicLockUntilMS = 0 // bypass 250ms basic lock in unit test
	beh.mu.Unlock()
	eb := beh.OnUseSkill(ctx, 0, spiderBasicEnhanced, 800, 500)
	if len(eb.SlotSwaps) != 1 || eb.SlotSwaps[0].SkillID != spiderBasicNormal {
		t.Fatalf("expected slot 0 reset to 303100, got %+v", eb.SlotSwaps)
	}
	ebFire := eb.Delayed[0].Run()
	if len(ebFire.Fires) != 1 || ebFire.Fires[0].DamageMult != 1.05 || ebFire.Fires[0].Speed != 686 || ebFire.Fires[0].School != "energy" {
		t.Fatalf("unexpected enhanced basic fire: %+v", ebFire.Fires)
	}
	// Target at (800,500) pulled toward (500,500) across web at (800,500) -> 2 moves + 303141 root, no 303121/303122
	ebHit := beh.OnBulletHit(ctx, spiderBasicEnhanced, 2002)
	if ebHit.ImmuneMS != 500 || len(ebHit.Moves) != 2 || ebHit.Moves[1].TargetID != 2002 {
		t.Fatalf("expected 500ms ImmuneMS and dual pull moves on 303131 hit, got %+v", ebHit)
	}
	hasRoot := false
	for _, bf := range ebHit.Buffs {
		if bf.TemplateID == spiderBuffWebRoot && bf.TargetID == 2002 {
			hasRoot = true
		}
		if bf.TemplateID == spiderBuffSpdStack || bf.TemplateID == spiderBuffVampStack {
			t.Fatalf("303131 basic hit must not grant passive stack %d", bf.TemplateID)
		}
	}
	if !hasRoot {
		t.Fatalf("expected 303141 root when target pulled through R web, got %+v", ebHit.Buffs)
	}

	// E dash through R web -> resets E CD to 0, removes web objID 9001, OnAreaHit grants +25 MP, 0.75x heal, Stacks=0 buffs
	eRes := beh.OnUseSkill(ctx, 1, spiderSkillE, 800, 500)
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 0 {
		t.Fatalf("expected E CD reset to 0 when dashing through web, got %+v", eRes.Cooldowns)
	}
	if len(eRes.Objects) != 1 || !eRes.Objects[0].Remove || eRes.Objects[0].ObjectID != 9001 {
		t.Fatalf("expected absorbed web objID 9001 removal on E dash, got %+v", eRes.Objects)
	}
	cb := eRes.AreaHits[0].OnAreaHit(1)
	if eRes.AreaHits[0].HealPowerMult != 0.75 || cb.MPGain != 25 || len(cb.Buffs) != 2 || cb.Buffs[0].Stacks != 0 || cb.Buffs[1].Stacks != 0 {
		t.Fatalf("expected +25 MP, 0.75 HealPowerMult, Stacks=0 buffs on E hit, got area=%+v cb=%+v", eRes.AreaHits[0], cb)
	}
}

func TestSpiderManSpaceFieldAndRegen(t *testing.T) {
	ctx := newSpiderManTestCtx()
	beh := NewTankBehavior(10000008).(*SpiderManBehavior)
	beh.OnSpawn(ctx)

	sp := beh.OnUseSkill(ctx, 2, spiderSkillSpace, 500, 500)
	if !sp.BypassMPCost || len(sp.Objects) != 1 || sp.Objects[0].Template != spiderSkillSpacePre {
		t.Fatalf("unexpected Space pre-field: %+v", sp)
	}
	open := sp.Delayed[0].Run()
	if len(open.Objects) != 1 || open.Objects[0].Template != spiderSkillSpace || len(beh.fields) != 1 {
		t.Fatalf("expected Space field 303301 open, got %+v", open.Objects)
	}
	open.Objects[0].OnSpawned(9002)

	// OnTick immediately after open -> presence tick (500ms interval) applies 303303/303305 with NoDamage=true
	beh.mu.Lock()
	pTick := beh.fields[0].nextPresenceMS
	beh.lastMPRegenMS = pTick
	beh.mu.Unlock()
	ptk := beh.OnTick(ctx, pTick)
	if len(ptk.AreaHits) != 1 || !ptk.AreaHits[0].NoDamage || !ptk.AreaHits[0].SkipStructures {
		t.Fatalf("expected Space presence NoDamage tick on open, got %+v", ptk.AreaHits)
	}

	// OnTick at +1000ms inside field -> +5 MP regen + 10 MP field bonus + 0.30x energy AOE (SkipStructures) + CD reduction
	beh.mu.Lock()
	tTick := beh.fields[0].nextTick
	beh.lastMPRegenMS = tTick - 1000
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tTick)
	if tk.MPGain != 15 || len(tk.AreaHits) < 1 || tk.AreaHits[len(tk.AreaHits)-1].DamageMult != 0.30 || !tk.AreaHits[len(tk.AreaHits)-1].SkipStructures || len(tk.CooldownPcts) != 2 {
		t.Fatalf("unexpected Space field tick inside radius: %+v", tk)
	}

	// Death cleanup removes active field objID 9002
	deathCtx := *ctx
	deathCtx.Killed = true
	dead := beh.OnTakeDamage(&deathCtx, 2002, 9999, true)
	if len(dead.Objects) != 1 || !dead.Objects[0].Remove || dead.Objects[0].ObjectID != 9002 {
		t.Fatalf("expected Space field removal on death, got %+v", dead.Objects)
	}
}
