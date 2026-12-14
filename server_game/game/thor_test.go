package game

import (
	"math"
	"testing"
)

func newThorTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1016,
		TankID:  10000039,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000039),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestThorRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000039)
	if _, ok := beh.(*ThorBehavior); !ok {
		t.Fatalf("expected *ThorBehavior for 10000039, got %T", beh)
	}
	cfg := GetTankConfig(10000039)
	if cfg == nil {
		t.Fatal("missing tank config for 10000039")
	}
	if cfg.Combat.EnergyAtk != 241 || cfg.Combat.EnergyPen != 34 || cfg.HP != 2375 {
		t.Fatalf("unexpected Thor stats: %+v", cfg)
	}
}

func TestThorPassiveEChargesSpaceFieldAndRStrike(t *testing.T) {
	ctx := newThorTestCtx()
	beh := NewTankBehavior(10000039).(*ThorBehavior)
	beh.OnSpawn(ctx)

	// 0. OnSpawnResult + Basic attack 313100: 1.0x energy + Slot 0 ExactCooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 1 || spRes.Buffs[0].TemplateID != thorPassiveBuff {
		t.Fatalf("expected passive buff 313101 on spawn, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "energy" || b.Fires[0].DamageMult != 1.0 ||
		len(b.Cooldowns) != 1 || b.Cooldowns[0].SlotNo != 0 || b.Cooldowns[0].CooldownMS != 670 || !b.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (313201): 2 charges, 1.93x energy + chain bounce 313211 + 3% true damage + 3-stack passive stun
	e1 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	e2 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	e3 := beh.OnUseSkill(ctx, 1, 2002, 800, 500)
	if len(e1.Fires) != 1 || e1.Fires[0].DamageMult != 1.93 || len(e2.Fires) != 1 || len(e3.Fires) != 0 {
		t.Fatalf("unexpected E 2-charge behavior: e1=%+v e2=%+v e3=%+v", e1, e2, e3)
	}

	// 3 hits on 2002 -> 313131 -> 313132 -> 313133 (stun) + 313121 (immune), plus 3% true AreaHit & bounce 313211
	ctx.Actors = []ActorPosSnapshot{
		{ID: 2002, Camp: 2, X: 700, Y: 500, Alive: true},
		{ID: 2003, Camp: 2, X: 850, Y: 500, Alive: true},
	}
	h1 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	beh.OnUseSkill(ctx, 1, 2002, 800, 500) // unused when 0 charges
	h2 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	h3 := beh.OnBulletHit(ctx, thorSkillE, 2002)
	if len(h1.AreaHits) != 1 || h1.AreaHits[0].ExtraTrueMaxHPPct != 0.03 || len(h1.Fires) != 1 || h1.Fires[0].Template != thorSkillEChain {
		t.Fatalf("expected E 3%% true AreaHit + 313211 chain bounce, got %+v", h1)
	}
	if h1.Buffs[len(h1.Buffs)-1].TemplateID != thorBuffCharge1 ||
		h2.Buffs[len(h2.Buffs)-1].TemplateID != thorBuffCharge2 ||
		h3.Buffs[len(h3.Buffs)-1].TemplateID != thorBuffCharge3 {
		t.Fatalf("unexpected passive charge progression: h1=%+v h2=%+v h3=%+v", h1.Buffs, h2.Buffs, h3.Buffs)
	}

	// 2. Space (313301): 150ms windup -> hammer 1.7x (SkipDirectDamage, ThroughWalls, BlowOnEnd, OnEnd) -> field 313302 + 4 ticks of 0.85x
	sp := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	if !sp.BypassMPCost || len(sp.Delayed) != 1 || sp.Skills[0].Ready != 1 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	throwRes := sp.Delayed[0].Run()
	if len(throwRes.Fires) != 1 || throwRes.Fires[0].DamageMult != 1.7 || !throwRes.Fires[0].SkipDirectDamage ||
		!throwRes.Fires[0].ThroughWalls || !throwRes.Fires[0].BlowOnEnd || throwRes.Fires[0].OnEnd == nil {
		t.Fatalf("unexpected Space hammer throw: %+v", throwRes)
	}
	landRes := throwRes.Fires[0].OnEnd(900, 500)
	if len(landRes.Objects) != 1 || landRes.Objects[0].Template != thorFieldObj || len(landRes.AreaHits) != 1 {
		t.Fatalf("unexpected Space landing field: %+v", landRes)
	}
	for tick := 1; tick <= 4; tick++ {
		beh.mu.Lock()
		tField := beh.fieldNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tField)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].DamageMult != 0.85 || tk.AreaHits[0].Radius != 192 {
			t.Fatalf("unexpected Space field tick %d: %+v", tick, tk)
		}
	}

	// 2a. Space RunEx uses live post-windup PosX/PosY and checks live Controlled
	spLive := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	liveRes := spLive.Delayed[0].RunEx(&DelayedContext{PosX: 540, PosY: 510})
	if len(liveRes.Fires) != 1 || liveRes.Fires[0].StartX != 540 || liveRes.Fires[0].StartY != 510 ||
		!liveRes.Fires[0].ThroughWalls || !liveRes.Fires[0].BlowOnEnd {
		t.Fatalf("expected RunEx to launch from live position with ThroughWalls+BlowOnEnd, got %+v", liveRes)
	}
	spCtrl := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	ctrlRes := spCtrl.Delayed[0].RunEx(&DelayedContext{PosX: 540, PosY: 510, Controlled: true})
	if len(ctrlRes.Fires) != 0 || len(ctrlRes.SkillStops) != 1 || len(ctrlRes.Cooldowns) != 1 || ctrlRes.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("expected RunEx under hard CC to cancel with SkillStop + 10s CD, got %+v", ctrlRes)
	}

	// 2b. Space windup CC interrupt -> SkillStop + 10s CD
	beh.OnUseSkill(ctx, 2, 0, 900, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	if ccTick := beh.OnTick(&ccCtx, 100); len(ccTick.SkillStops) != 1 || len(ccTick.Cooldowns) != 1 || ccTick.Cooldowns[0].CooldownMS != 10000 {
		t.Fatalf("expected Space CC interrupt with 10s CD, got %+v", ccTick)
	}

	// 2c. Space OnBulletHit against non-tank NPC/monster uses ctx.TargetX/TargetY instead of caster PosX/PosY
	npcCtx := *ctx
	npcCtx.Actors = nil
	npcCtx.NonTankTarget = true
	npcCtx.TargetX = 777
	npcCtx.TargetY = 555
	npcHitRes := beh.OnBulletHit(&npcCtx, thorSkillSpace, 9001)
	if len(npcHitRes.Objects) != 1 || npcHitRes.Objects[0].PosX != 777 || npcHitRes.Objects[0].PosY != 555 ||
		len(npcHitRes.AreaHits) != 1 || npcHitRes.AreaHits[0].StartX != 777 || npcHitRes.AreaHits[0].StartY != 555 {
		t.Fatalf("expected Space NPC hit explosion centered at Target(777,555), got %+v", npcHitRes)
	}

	// 3. R (313401): 2 visual objects + 600ms delay -> 120px 2.29x energy + 3% true + stun 313412
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Objects) != 2 || len(rRes.Delayed) != 1 {
		t.Fatalf("unexpected R cast: %+v", rRes)
	}
	rStrike := rRes.Delayed[0].Run()
	if len(rStrike.AreaHits) != 1 || rStrike.AreaHits[0].Radius != 120 || rStrike.AreaHits[0].DamageMult != 2.29 || rStrike.AreaHits[0].ExtraTrueMaxHPPct != 0.03 || rStrike.AreaHits[0].OnHitBuffs[0] != thorBuffRStun {
		t.Fatalf("unexpected R delayed strike: %+v", rStrike)
	}
}

func TestThorEHomingSteeringDeadMissingPerCastAndMonsterBounce(t *testing.T) {
	beh := NewTankBehavior(10000039).(*ThorBehavior)
	ctx := newThorTestCtx()
	beh.OnSpawn(ctx)
	ctx.PosX, ctx.PosY = 200, 500
	ctx.Actors = []ActorPosSnapshot{
		{ID: 1016, Camp: 1, X: 200, Y: 500, Alive: true},
		{ID: 2001, Camp: 2, X: 400, Y: 500, Alive: true},
		{ID: 2002, Camp: 2, X: 700, Y: 500, Alive: true},
		{ID: 2003, Camp: 2, X: 1000, Y: 500, Alive: true},
		{ID: 2004, Camp: 2, X: 1200, Y: 500, Alive: true},
		{ID: 2999, Camp: 2, X: 1500, Y: 500, Alive: true}, // >636px cast range
		{ID: 2998, Camp: 2, X: 350, Y: 500, Alive: false}, // dead
	}
	ctx.NPCs = []ActorPosSnapshot{
		{ID: 9001, Camp: 2, X: 550, Y: 500, Alive: true, IsStructure: false},
		{ID: 9002, Camp: 2, X: 850, Y: 500, Alive: true, IsStructure: false},
		{ID: 9009, Camp: 2, X: 480, Y: 500, Alive: true, IsStructure: true}, // structure ignored
	}

	// Reject invalid cast targets without spending charge
	if res := beh.OnUseSkill(ctx, 1, 0, 400, 500); res.HasEffects() {
		t.Fatalf("expected E with targetID=0 to be rejected, got %+v", res)
	}
	if res := beh.OnUseSkill(ctx, 1, 2999, 1500, 500); res.HasEffects() {
		t.Fatalf("expected E out-of-range (>636) to be rejected, got %+v", res)
	}
	if res := beh.OnUseSkill(ctx, 1, 2998, 350, 500); res.HasEffects() {
		t.Fatalf("expected E on dead target to be rejected, got %+v", res)
	}
	if res := beh.OnUseSkill(ctx, 1, 9009, 480, 500); res.HasEffects() {
		t.Fatalf("expected E on structure NPC to be rejected, got %+v", res)
	}
	if beh.eCount != 2 {
		t.Fatalf("expected failed E casts not to consume charges, eCount=%d", beh.eCount)
	}

	// Cast 1 on tank 2001, Cast 2 on monster 9001 simultaneously -> independent per-cast ChainVisited
	cast1 := beh.OnUseSkill(ctx, 1, 2001, 250, 500)
	if len(cast1.Fires) != 1 || !cast1.Fires[0].ThroughWalls || !cast1.Fires[0].OnlyEnemyAndMonsters ||
		cast1.Fires[0].LifeMS != 2500 || cast1.Fires[0].DestX != 400 || cast1.Fires[0].DestY != 500 || cast1.Fires[0].ChainVisited == nil {
		t.Fatalf("unexpected E cast1 fire: %+v", cast1)
	}
	cast2 := beh.OnUseSkill(ctx, 1, 9001, 550, 500)
	if len(cast2.Fires) != 1 || cast2.Fires[0].DestX != 550 || cast2.Fires[0].ChainVisited == nil {
		t.Fatalf("unexpected E cast2 monster fire: %+v", cast2)
	}

	// Full 5-hit (1 initial + 4 bounces) chain for cast1 across tanks + monsters, ignoring structure 9009 and stopping after 5th hit (2004)
	expectedOrder := []uint32{2001, 9001, 2002, 9002, 2003}
	visited := cast1.Fires[0].ChainVisited
	hop := cast1.Fires[0].ChainHop
	tpl := thorSkillE
	for idx, hitTarget := range expectedOrder {
		hCtx := *ctx
		hCtx.ChainVisited = visited
		hCtx.ChainHop = hop
		hCtx.NonTankTarget = hitTarget >= 9000
		hRes := beh.OnBulletHit(&hCtx, tpl, hitTarget)
		if idx < 4 {
			if len(hRes.Fires) != 1 {
				t.Fatalf("hit %d on %d expected 1 bounce fire, got %+v", idx+1, hitTarget, hRes)
			}
			f := hRes.Fires[0]
			if f.Template != thorSkillEChain || f.TargetID != expectedOrder[idx+1] || f.Speed != 336 ||
				f.LifeMS != 2500 || !f.ThroughWalls || !f.OnlyEnemyAndMonsters {
				t.Fatalf("hit %d bounce mismatch: %+v", idx+1, f)
			}
			wantMult := 1.93 * math.Pow(0.75, float64(idx+1))
			if math.Abs(f.DamageMult-wantMult) > 1e-6 {
				t.Fatalf("hit %d damage mult %.4f != %.4f", idx+1, f.DamageMult, wantMult)
			}
			tpl = f.Template
			visited = f.ChainVisited
			hop = f.ChainHop
		} else if len(hRes.Fires) != 0 {
			t.Fatalf("expected chain to stop at 5th hit (2003), got extra fire toward %+v", hRes.Fires)
		}
	}
	// Verify cast2's ChainVisited stayed completely isolated from cast1
	if len(cast2.Fires[0].ChainVisited) != 0 {
		t.Fatalf("expected cast2 ChainVisited to remain empty/isolated, got %+v", cast2.Fires[0].ChainVisited)
	}

	// Engine TickAt homing checks: steer event on move, dead target stops at death spot without bystander hit, missing target disappears at once
	bs := NewBattleState(180000)
	bs.AddMember(101, 2500, 1, 10000039, 200, 500)
	bs.AddMember(201, 2500, 2, 10000001, 600, 500)
	bs.AddMember(202, 2500, 2, 10000001, 450, 540)
	bs.AddBullet(&BulletFlight{
		ID: 5001, OwnerID: 101, Camp: 1, Template: thorSkillE,
		StartX: 200, StartY: 500, DestX: 600, DestY: 500,
		Speed: 480, StartTime: 1000, LifeMS: 2500,
		Power: 200, School: "energy", DamageMult: 1.93,
		TargetID: 201, ThroughWalls: true, OnlyEnemyAndMonsters: true,
	})
	pos := map[uint32]*MemberPos{
		101: {X: 200, Y: 500},
		201: {X: 600, Y: 580},
		202: {X: 450, Y: 540},
	}
	resSteer := bs.TickAt(1050, pos)
	if len(resSteer.BulletSteers) != 1 || resSteer.BulletSteers[0].DestX != 600 || resSteer.BulletSteers[0].DestY != 580 {
		t.Fatalf("expected BulletSteers 1562 when target moved to (600,580), got %+v", resSteer.BulletSteers)
	}

	// Kill 201 on map at (600, 620) mid-flight -> steer to (600,620), ignore bystander 202, expire cleanly into ExpiredIDs
	pos[201].Y = 620
	bs.States[201].Alive = false
	bs.States[201].HP = 0
	hp202Before := bs.States[202].HP
	var deadSteered, deadExpired bool
	for ts := int64(1100); ts <= 3000; ts += 50 {
		tk := bs.TickAt(ts, pos)
		for _, st := range tk.BulletSteers {
			if st.BulletID == 5001 && st.DestX == 600 && st.DestY == 620 {
				deadSteered = true
			}
		}
		if len(tk.BlownBullets) > 0 {
			t.Fatalf("expected dead-target homing bullet NOT to emit BlownBullets, got %+v", tk.BlownBullets)
		}
		for _, id := range tk.ExpiredIDs {
			if id == 5001 {
				deadExpired = true
			}
		}
		if deadExpired {
			break
		}
	}
	if !deadSteered || !deadExpired || len(bs.Bullets) != 0 || bs.States[202].HP != hp202Before {
		t.Fatalf("dead-target homing failed: steered=%v expired=%v bullets=%d hp202=%d/%d",
			deadSteered, deadExpired, len(bs.Bullets), bs.States[202].HP, hp202Before)
	}

	// Missing target on map -> disappear immediately on next tick
	bs.AddBullet(&BulletFlight{
		ID: 5002, OwnerID: 101, Camp: 1, Template: thorSkillE,
		StartX: 200, StartY: 500, DestX: 700, DestY: 500,
		Speed: 480, StartTime: 3000, LifeMS: 2500,
		Power: 200, School: "energy", DamageMult: 1.93,
		TargetID: 99999, ThroughWalls: true,
	})
	resMissing := bs.TickAt(3050, pos)
	if len(resMissing.ExpiredIDs) != 1 || resMissing.ExpiredIDs[0] != 5002 || len(bs.Bullets) != 0 {
		t.Fatalf("expected missing-target homing bullet 5002 to expire immediately, expired=%+v rem=%d",
			resMissing.ExpiredIDs, len(bs.Bullets))
	}
}
