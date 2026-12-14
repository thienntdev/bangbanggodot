package game

import (
	"testing"
)

func newGhostTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1015,
		TankID:  10000038,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000038),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestGhostRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000038)
	if _, ok := beh.(*GhostBehavior); !ok {
		t.Fatalf("expected *GhostBehavior for 10000038, got %T", beh)
	}
	cfg := GetTankConfig(10000038)
	if cfg == nil {
		t.Fatal("missing tank config for 10000038")
	}
	if cfg.Combat.EnergyAtk != 254 || cfg.Combat.EnergyPen != 34 || cfg.HP != 2800 {
		t.Fatalf("unexpected Ghost Rider stats: %+v", cfg)
	}
}

func TestGhostBasicESpaceRAndSoulForm(t *testing.T) {
	ctx := newGhostTestCtx()
	beh := NewTankBehavior(10000038).(*GhostBehavior)
	beh.OnSpawn(ctx)

	// 0. OnSpawnResult + Basic attack 312100: energy 1.0x + Slot 0 ExactCooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != ghostPassiveBuff {
		t.Fatalf("expected passive buff 312101 on spawn, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 ||
		len(b.Cooldowns) != 1 || b.Cooldowns[0].SlotNo != 0 || b.Cooldowns[0].CooldownMS != 670 || !b.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (312201): 2.35x energy + silence 312212 + pull to 72px on hit
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || len(eRes.Fires) != 1 || eRes.Fires[0].DamageMult != 2.35 || eRes.Fires[0].School != "energy" {
		t.Fatalf("unexpected E hook: %+v", eRes)
	}
	eHit := beh.OnBulletHit(ctx, ghostSkillE, 2002)
	if len(eHit.Buffs) != 1 || eHit.Buffs[0].TemplateID != ghostBuffESil || len(eHit.AreaHits) != 1 || !eHit.AreaHits[0].PushTargets || eHit.AreaHits[0].PushStopDist != 72 {
		t.Fatalf("expected silence 312212 + pull AreaHit on E hit, got %+v", eHit)
	}

	// 2. R (312401): 192px 2.21x energy + 15% missing HP true + slow 312403 + 2000ms flat CD reduction
	rRes := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	if !rRes.BypassMPCost || len(rRes.AreaHits) != 1 || rRes.AreaHits[0].Radius != 192 || rRes.AreaHits[0].DamageMult != 2.21 || rRes.AreaHits[0].ExtraTrueMissingPct != 0.15 {
		t.Fatalf("unexpected R flame: %+v", rRes)
	}
	rHit := rRes.AreaHits[0].OnAreaHit(1)
	if len(rHit.CooldownPcts) != 1 || rHit.CooldownPcts[0].SkillID != ghostSkillR || rHit.CooldownPcts[0].ReduceMS != 2000 {
		t.Fatalf("expected R 2000ms flat CD reduction when hitting target, got %+v", rHit)
	}

	// 3. Space (312301): 2500ms channel, MoveType=5, 5 ticks of 1.5x energy, SkillStop on end
	sp := beh.OnUseSkill(ctx, 2, 2002, 600, 500)
	if !sp.BypassMPCost || len(sp.Moves) != 1 || sp.Moves[0].MoveType != 5 || len(sp.Buffs) != 4 {
		t.Fatalf("unexpected Space channel start: %+v", sp)
	}
	for tick := 1; tick <= 5; tick++ {
		beh.mu.Lock()
		tSp := beh.channelNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 1.5 || tk.AreaHits[0].Radius != 264 {
			t.Fatalf("unexpected Space tick %d: %+v", tick, tk)
		}
		if tick == 5 && len(tk.SkillStops) != 1 {
			t.Fatalf("expected SkillStop on final Space tick, got %+v", tk)
		}
	}

	// 4. Passive Soul Form: lethal rescue (Rescued=true) triggers CleanseCC + 100% heal + 50% shield + FORM_BUFFS; 10 hellfire hits revive
	rescueCtx := *ctx
	rescueCtx.Rescued = true
	dmgRes := beh.OnTakeDamage(&rescueCtx, 2002, 1000, true)
	if !dmgRes.CleanseCC || dmgRes.HealSelfMaxPct != 1.0 || len(dmgRes.Shields) != 1 || len(dmgRes.Buffs) != len(ghostFormBuffs) {
		t.Fatalf("unexpected Soul Form activation: %+v", dmgRes)
	}
	for hit := 1; hit <= 10; hit++ {
		beh.mu.Lock()
		tSoul := beh.soulNextTickMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSoul)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].Radius != 168 || tk.AreaHits[0].DamageMult != 0.75 {
			t.Fatalf("unexpected Soul tick %d: %+v", hit, tk)
		}
		cb := tk.AreaHits[0].OnAreaHit(1)
		if hit == 10 && cb.HealSelfMaxPct != 0.5 {
			t.Fatalf("expected 50%% revive heal on 10th ember hit, got %+v", cb)
		}
	}
}

func TestGhostEFlagsAndSpaceMoveCCInterrupt(t *testing.T) {
	ctx := newGhostTestCtx()
	beh := NewTankBehavior(10000038).(*GhostBehavior)
	beh.OnSpawn(ctx)

	// 1. E (312201): ThroughWalls + OnlyEnemyAndSummons + fixed 720px range even on short click
	eShort := beh.OnUseSkill(ctx, 1, 0, 620, 500)
	if len(eShort.Fires) != 1 {
		t.Fatalf("expected 1 E fire event, got %+v", eShort.Fires)
	}
	f := eShort.Fires[0]
	if !f.ThroughWalls || !f.OnlyEnemyAndSummons || f.HitRadius != 54 || f.DestX != 1220 || f.DestY != 500 {
		t.Fatalf("expected E ThroughWalls+OnlyEnemyAndSummons HitRadius=54 Dest=(1220,500), got %+v", f)
	}

	assertSpaceCanceled := func(label string, res ActionResult) {
		t.Helper()
		if len(res.SkillStops) != 1 || res.SkillStops[0].SkillID != ghostSkillSpace {
			t.Fatalf("%s: expected SkillStop 312301, got %+v", label, res.SkillStops)
		}
		removed := make(map[uint32]bool)
		for _, b := range res.Buffs {
			if b.Remove {
				removed[b.TemplateID] = true
			}
		}
		for _, bid := range []uint32{ghostBuffSpArmor, ghostBuffSpEgDef, ghostBuffSpRoot, ghostBuffSpSil} {
			if !removed[bid] {
				t.Fatalf("%s: expected buff %d removed, got %+v", label, bid, res.Buffs)
			}
		}
		if beh.channelActive {
			t.Fatalf("%s: expected channelActive=false", label)
		}
	}

	// 2. Space canceled immediately via OnPlayerMove
	beh.OnUseSkill(ctx, 2, 2002, 600, 500)
	if tk := beh.OnTick(ctx, 100); len(tk.SkillStops) != 0 {
		// note OnTick before channelNextMS does not interrupt while stationary & healthy
	}
	assertSpaceCanceled("OnPlayerMove", beh.OnPlayerMove(ctx, 2, 500, 500))

	// 3. Space canceled in OnTick if Ghost moved/displaced even before 500ms tick
	beh.OnUseSkill(ctx, 2, 2002, 600, 500)
	movedCtx := *ctx
	movedCtx.PosX = 524
	assertSpaceCanceled("OnTick position change", beh.OnTick(&movedCtx, 100))

	// 4. Space canceled on Stunned / Controlled / Silenced in OnTick and OnTakeDamage, and on Killed
	for _, tc := range []struct {
		name string
		mod  func(c *ActorContext)
	}{
		{"Stunned", func(c *ActorContext) { c.Stunned = true }},
		{"Controlled", func(c *ActorContext) { c.Controlled = true }},
		{"Silenced", func(c *ActorContext) { c.Silenced = true }},
		{"SelfExiled", func(c *ActorContext) { c.SelfExiled = true }},
	} {
		beh.OnUseSkill(ctx, 2, 2002, 600, 500)
		ccCtx := *ctx
		tc.mod(&ccCtx)
		assertSpaceCanceled("OnTick "+tc.name, beh.OnTick(&ccCtx, 100))

		beh.OnUseSkill(ctx, 2, 2002, 600, 500)
		assertSpaceCanceled("OnTakeDamage "+tc.name, beh.OnTakeDamage(&ccCtx, 2002, 0, true))
	}

	beh.OnUseSkill(ctx, 2, 2002, 600, 500)
	killCtx := *ctx
	killCtx.Killed = true
	assertSpaceCanceled("OnTakeDamage Killed", beh.OnTakeDamage(&killCtx, 2002, 5000, true))
}
