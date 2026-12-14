package game

import (
	"testing"
)

func newWolfTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1017,
		TankID:  10000040,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000040),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestWolfRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000040)
	if _, ok := beh.(*WolfBehavior); !ok {
		t.Fatalf("expected *WolfBehavior for 10000040, got %T", beh)
	}
	cfg := GetTankConfig(10000040)
	if cfg == nil {
		t.Fatal("missing tank config for 10000040")
	}
	if cfg.Combat.Attack != 204 || cfg.Combat.Pierce != 26 || cfg.HP != 4275 {
		t.Fatalf("unexpected Wolf stats: %+v", cfg)
	}
}

func TestWolfBasicLifestealEDashSpaceTauntAndRCharges(t *testing.T) {
	ctx := newWolfTestCtx()
	beh := NewTankBehavior(10000040).(*WolfBehavior)
	beh.OnSpawn(ctx)

	// 0. OnSpawnResult + Basic attack 314100: physical 1.0x + 25% lifesteal + Slot 0 ExactCooldown
	spRes := beh.OnSpawnResult(ctx)
	if len(spRes.Buffs) != 4 {
		t.Fatalf("expected 4 passive buffs on spawn, got %+v", spRes.Buffs)
	}
	ctx.FireIntervalMS = 670
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "physical" || b.Fires[0].Lifesteal != 0.25 ||
		len(b.Cooldowns) != 1 || b.Cooldowns[0].SlotNo != 0 || b.Cooldowns[0].CooldownMS != 670 || !b.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// 1. E (314201): 360px wall-crossing dash + DashImpact -> 1.67x physical + 5% current HP true + slow 314212 + speed 314112
	ctx.Walls = []WallRect{{Left: 600, Top: 440, Right: 620, Bottom: 560}}
	eRes := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if !eRes.BypassMPCost || len(eRes.Moves) != 1 || eRes.Moves[0].MoveType != 3 || eRes.Moves[0].DestX <= 620 || len(eRes.DashImpacts) != 1 {
		t.Fatalf("unexpected E wall-crossing dash: %+v", eRes)
	}
	di := eRes.DashImpacts[0]
	if !di.IncludeMonsters || !di.SkipOnMiss || di.OnImpactTarget == nil {
		t.Fatalf("expected E DashImpact IncludeMonsters=true, SkipOnMiss=true, OnImpactTarget!=nil; got %+v", di)
	}
	expectedBuffDur := uint32(GetGamePace().ScaleDashDuration(di.DurationMS))
	if len(eRes.Buffs) != 1 || eRes.Buffs[0].TemplateID != wolfBuffEDash || eRes.Buffs[0].DurationMS != expectedBuffDur {
		t.Fatalf("expected 314202 buff DurationMS=%d matching scaled dash, got %+v", expectedBuffDur, eRes.Buffs)
	}
	imp := di.OnImpactTarget(201, 650, 500, 620, 500)
	if len(imp.AreaHits) != 1 || imp.AreaHits[0].TargetID != 201 || imp.AreaHits[0].DamageMult != 1.67 || imp.AreaHits[0].ExtraTrueCurrentPct != 0.05 || !imp.AreaHits[0].NPCLifesteal || !imp.AreaHits[0].CountNPCHitsInCallback {
		t.Fatalf("unexpected E dash impact AOE: %+v", imp.AreaHits)
	}
	eHit := imp.AreaHits[0].OnAreaHit(1)
	if len(eHit.Buffs) != 1 || eHit.Buffs[0].TemplateID != wolfBuffSpeed {
		t.Fatalf("expected 314112 speed buff on E hit, got %+v", eHit)
	}

	// 2. Space (314301): 192px 2.68x physical + 5% current HP true + 3s taunt on players & monsters (walk + forced basic)
	sp := beh.OnUseSkill(ctx, 2, 0, 500, 500)
	if !sp.BypassMPCost || len(sp.AreaHits) != 1 || sp.AreaHits[0].Radius != 192 || sp.AreaHits[0].DamageMult != 2.68 || sp.AreaHits[0].PushTargets || sp.AreaHits[0].TauntMonstersMS != 3000 || sp.AreaHits[0].ExtraTrueCurrentPct != 0.05 || !sp.AreaHits[0].NPCLifesteal || !sp.AreaHits[0].CountNPCHitsInCallback {
		t.Fatalf("unexpected Space taunt AOE: %+v", sp)
	}
	if tpl, ok := GetBuffTemplate(wolfBuffTaunt); !ok || tpl.PersistTime != 3000 {
		t.Fatalf("expected BuffTemplate 314303 PersistTime=3000, got %+v (ok=%v)", tpl, ok)
	}

	// 3. R (314401): 2 charges, 168px 1.0x physical + 25% lifesteal
	r1 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	r2 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	r3 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r1.AreaHits) != 1 || r1.AreaHits[0].Radius != 168 || len(r2.AreaHits) != 1 || len(r3.AreaHits) != 0 {
		t.Fatalf("unexpected R 2-charge behavior: r1=%+v r2=%+v r3=%+v", r1, r2, r3)
	}

	// Recharge 1 R charge after 8000ms
	beh.mu.Lock()
	tR := beh.rNextChargeMS
	beh.mu.Unlock()
	tk := beh.OnTick(ctx, tR)
	if len(tk.Cooldowns) != 1 || tk.Cooldowns[0].SlotNo != 10 || tk.Cooldowns[0].Count != 1 {
		t.Fatalf("expected R charge recharge CooldownEvent on tick, got %+v", tk.Cooldowns)
	}
	r4 := beh.OnUseSkill(ctx, 10, 0, 500, 500)
	if len(r4.AreaHits) != 1 {
		t.Fatalf("expected recharged R to fire, got %+v", r4)
	}
}

func TestWolfTauntEngineWalkForcedBasicAndExpiry(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(101, 4275, 1, 10000040, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 640, 500)
	bs.IntroUntil = 0
	bs.StartTime = 1000
	now := int64(5000)

	// Add combat monster NPC (PvpKind: "lane_creep" melee 2543) inside Space range
	npc := &MapNPC{
		ID: 5001, Template: 2543, Type: 6, PvpKind: "lane_creep", Camp: 2, X: 620, Y: 500, Alive: true,
		HP: 1000, MaxHP: 1000, Speed: 160, Attack: 80, AlertRange: 192, FireIntervalMS: 500,
	}
	bs.NPCs = map[uint32]*MapNPC{5001: npc}

	beh := NewTankBehavior(10000040).(*WolfBehavior)
	sp := beh.OnUseSkill(&ActorContext{
		RoomID: 1, ActorID: 101, TankID: 10000040, Camp: 1, PosX: 500, PosY: 500,
		Config: GetTankConfig(10000040), Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}, 2, 0, 500, 500)

	positions := map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 640, Y: 500},
	}
	res, hitPlayers := bs.ApplyAreaHit(101, 1, sp.AreaHits[0], positions, now)
	if len(hitPlayers) != 1 || hitPlayers[0] != 201 {
		t.Fatalf("expected Space AOE to hit 201, got %+v", hitPlayers)
	}
	if res.AreaNPCsHit != 1 || npc.TauntCasterID != 101 || npc.TauntUntil != now+3000 {
		t.Fatalf("expected Space AOE to taunt monster 5001 until %d, got npc=%+v res=%+v", now+3000, npc, res)
	}
	for _, bID := range sp.AreaHits[0].OnHitBuffs {
		bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: bID, InstID: bID}, 101, now)
	}
	for _, cb := range sp.AreaHits[0].ConditionalBuffs {
		cb.TargetID = 201
		bs.ApplyBuff(cb, 101, now)
	}
	if bs.CanCastSlot(201, 0, now) || bs.CanCastSlot(201, 1, now) {
		t.Fatalf("expected taunted enemy 201 manual slots 0 & 1 blocked")
	}
	if !bs.CanCastForcedBasic(201, now) {
		t.Fatalf("expected taunted enemy 201 CanCastForcedBasic=true")
	}

	// Tick 100ms later: enemy tank emits slow pull move + ForcedBasicAttacks; monster walks + hits Wolf HP
	wolfHPBefore := bs.States[101].HP
	tk := bs.TickAt(now+100, positions)
	var sawTankWalk bool
	for _, mv := range tk.Moves {
		if mv.TargetID == 201 && mv.MoveType == 1 && mv.DestX < 640 && mv.Speed > 0 && mv.Speed < 50 {
			sawTankWalk = true
		}
	}
	if !sawTankWalk {
		t.Fatalf("expected taunted enemy 201 slow walk toward Wolf, got Moves=%+v", tk.Moves)
	}
	if len(tk.ForcedBasicAttacks) != 1 || tk.ForcedBasicAttacks[0].AttackerID != 201 || tk.ForcedBasicAttacks[0].TargetID != 101 {
		t.Fatalf("expected ForcedBasicAttacks from 201 -> 101, got %+v", tk.ForcedBasicAttacks)
	}
	if bs.States[101].HP >= wolfHPBefore {
		t.Fatalf("expected taunted monster 5001 to basic attack Wolf and reduce HP from %d, got %d", wolfHPBefore, bs.States[101].HP)
	}
	if npc.X >= 620 && npc.MoveSpeed == 0 {
		t.Fatalf("expected taunted monster 5001 to start walking toward Wolf, got npc=%+v", npc)
	}

	// Expiry at +3000ms clears taunt on both player and monster
	bs.TickAt(now+3000, positions)
	if !bs.CanCastSlot(201, 0, now+3000) {
		t.Fatalf("expected taunt on enemy 201 to expire at +3000ms")
	}
	if npc.TauntCasterID != 0 || npc.TauntUntil != 0 {
		t.Fatalf("expected monster taunt cleared at +3000ms, got %+v", npc)
	}

	// Caster death clears active taunt early on both player and monster
	now2 := now + 5000
	_, _ = bs.ApplyAreaHit(101, 1, sp.AreaHits[0], positions, now2)
	for _, bID := range sp.AreaHits[0].OnHitBuffs {
		bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: bID, InstID: bID}, 101, now2)
	}
	bs.States[101].Alive = false
	bs.States[101].HP = 0
	bs.TickAt(now2+100, positions)
	if !bs.CanCastSlot(201, 0, now2+100) || npc.TauntCasterID != 0 {
		t.Fatalf("expected early Wolf death to clear taunt on enemy 201 and monster 5001")
	}
}
