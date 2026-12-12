package game

import (
	"testing"
	"time"
)

func newHadesCtx(actors ...ActorPosSnapshot) *ActorContext {
	return &ActorContext{
		ActorID: 101,
		TankID:  hdTankID,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(hdTankID),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors:  actors,
	}
}

func TestHadesRegistrationAndRangedMeleeForms(t *testing.T) {
	beh := NewTankBehavior(hdTankID)
	hd, ok := beh.(*HadesBehavior)
	if !ok {
		t.Fatalf("expected *HadesBehavior for %d, got %T", hdTankID, beh)
	}
	ctx := newHadesCtx()
	hd.OnSpawn(ctx)

	// 0. Guard checks: start == dest and SlotOnCD rejected
	if res := hd.OnUseSkill(ctx, 0, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected ranged AA with start==dest rejected, got %+v", res)
	}
	if res := hd.OnUseSkill(ctx, 1, 0, 500, 500); res.HasEffects() {
		t.Fatalf("expected ranged E with start==dest rejected, got %+v", res)
	}
	cdCtx := newHadesCtx()
	cdCtx.SlotOnCD = true
	if res := hd.OnUseSkill(cdCtx, 0, 0, 800, 500); res.HasEffects() {
		t.Fatalf("expected SlotOnCD rejected, got %+v", res)
	}

	// 1. Ranged basic (367100): energy, speed=686, life=700ms, fixed 480px range + OnBulletHit debuff/CD
	bRes := hd.OnUseSkill(ctx, 0, 0, 600, 500)
	if len(bRes.Fires) != 1 || bRes.Fires[0].Template != hdBasicRanged || bRes.Fires[0].School != "energy" ||
		bRes.Fires[0].Speed != 686 || bRes.Fires[0].LifeMS != 700 || bRes.Fires[0].DestX != 980 || !bRes.Fires[0].Basic {
		t.Fatalf("unexpected ranged basic: %+v", bRes)
	}
	bHitTank := hd.OnBulletHit(ctx, hdBasicRanged, 202)
	if len(bHitTank.Buffs) != 1 || bHitTank.Buffs[0].TemplateID != hdBuffRangedSlow ||
		len(bHitTank.CooldownPcts) != 1 || bHitTank.CooldownPcts[0].Factor != 0.85 {
		t.Fatalf("unexpected tank OnBulletHit: %+v", bHitTank)
	}
	npcCtx := newHadesCtx()
	npcCtx.NonTankTarget = true
	bHitNPC := hd.OnBulletHit(npcCtx, hdBasicRanged, 9001)
	if len(bHitNPC.Buffs) != 0 || len(bHitNPC.CooldownPcts) != 1 || bHitNPC.CooldownPcts[0].Factor != 0.85 {
		t.Fatalf("expected NPC OnBulletHit to grant -15%% R CD without tank buff, got %+v", bHitNPC)
	}
	deadCtx := newHadesCtx()
	deadCtx.AttackerDead = true
	if bHitDead := hd.OnBulletHit(deadCtx, hdBasicRanged, 202); len(bHitDead.CooldownPcts) != 0 {
		t.Fatalf("expected dead OnBulletHit to skip -15%% R CD, got %+v", bHitDead)
	}

	// 2. Ranged E (367201): 480px 45deg cone ExactCenter 1.32x StructureDmgMult=0.5
	eRanged := hd.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(eRanged.AreaHits) != 1 || eRanged.AreaHits[0].Shape != "cone" || !eRanged.AreaHits[0].ExactCenter ||
		eRanged.AreaHits[0].DamageMult != 1.32 || eRanged.AreaHits[0].StructureDmgMult != 0.5 || len(eRanged.AreaHits[0].OnHitBuffs) != 5 {
		t.Fatalf("unexpected ranged E: %+v", eRanged)
	}

	// 3. R switches to Melee form with independent E bank (0ms CD) & CDR-scaled R cooldown
	ctxCDR := newHadesCtx()
	ctxCDR.CDRPct = 0.20
	r1 := hd.OnUseSkill(ctxCDR, 10, 0, 500, 500)
	if !hd.melee || len(r1.SlotSwaps) != 3 || r1.SlotSwaps[1].SkillID != hdSkillEMelee ||
		r1.SlotSwaps[1].CooldownMS != 0 || r1.SlotSwaps[2].CooldownMS != 4800 || len(r1.Cooldowns) != 1 || !r1.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected R switch to melee: %+v (melee=%v)", r1, hd.melee)
	}

	// 4. Melee basic alternating 367110 -> 367130 -> 367110 & OnTick expiry sync
	bm1 := hd.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(bm1.AreaHits) != 1 || bm1.AreaHits[0].Template != hdBasicMelee1 || bm1.AreaHits[0].DamageMult != 1.0 ||
		bm1.AreaHits[0].StructureDmgMult != 0.5 || !bm1.AreaHits[0].ExactCenter || !bm1.AreaHits[0].NPCLifesteal ||
		bm1.AreaHits[0].MarkBuff != hdEMarks[0] || !bm1.AreaHits[0].MarkRequireCaster || bm1.AreaHits[0].MarkBonusMult != 1.5 ||
		len(bm1.AreaHits[0].RemoveOnHitBuffs) != 0 || bm1.SlotSwaps[0].SkillID != hdBasicMelee2 {
		t.Fatalf("unexpected melee basic 1: %+v", bm1)
	}
	bm2 := hd.OnUseSkill(ctx, 0, 0, 800, 500)
	if bm2.AreaHits[0].Template != hdBasicMelee2 || bm2.SlotSwaps[0].SkillID != hdBasicMelee1 {
		t.Fatalf("unexpected melee basic 2 alternate: %+v", bm2)
	}
	// Trigger alternate again and let OnTick expire it
	hd.OnUseSkill(ctx, 0, 0, 800, 500)
	tickRes := hd.OnTick(ctx, hd.altNormUntilMS+1)
	if len(tickRes.SlotSwaps) != 1 || tickRes.SlotSwaps[0].SkillID != hdBasicMelee1 || !tickRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected OnTick to sync Slot 0 back to 367110 when 367113 expired, got %+v", tickRes)
	}

	// 5. Melee E (367601): 192px ExactCenter 1.67x 0.5x struct RequireHPLossForCallback + CountNPCHitsInCallback
	if rejected := hd.OnUseSkill(ctx, 1, 0, 500, 500); rejected.HasEffects() {
		t.Fatalf("expected Melee E with start==dest rejected, got %+v", rejected)
	}
	em := hd.OnUseSkill(ctx, 1, 0, 600, 500)
	if len(em.AreaHits) != 1 || em.AreaHits[0].Radius != 192 || !em.AreaHits[0].ExactCenter ||
		em.AreaHits[0].DamageMult != 1.67 || em.AreaHits[0].StructureDmgMult != 0.5 ||
		!em.AreaHits[0].RequireHPLossForCallback || !em.AreaHits[0].CountNPCHitsInCallback {
		t.Fatalf("unexpected melee E: %+v", em)
	}
	if noHit := em.AreaHits[0].OnAreaHitHPLoss(0); noHit.HasEffects() {
		t.Fatalf("expected OnAreaHitHPLoss(0) to grant no enh buffs, got %+v", noHit)
	}
	enhRes := em.AreaHits[0].OnAreaHitHPLoss(1)
	if len(enhRes.Buffs) != 2 || enhRes.SlotSwaps[0].SkillID != hdBasicMelee1Enh {
		t.Fatalf("expected OnAreaHitHPLoss(1) to grant 367602+367603 and swap Slot 0 to 367120, got %+v", enhRes)
	}
	bmEnh := hd.OnUseSkill(ctx, 0, 0, 800, 500)
	if bmEnh.AreaHits[0].Template != hdBasicMelee1Enh || bmEnh.AreaHits[0].Lifesteal != 1.80 ||
		bmEnh.AreaHits[0].DamageMult != 1.0 || bmEnh.SlotSwaps[0].SkillID != hdBasicMelee2Enh {
		t.Fatalf("unexpected enhanced melee AA: %+v", bmEnh)
	}
}

func TestHadesLifestealAndAttackSpeedAndCasterMarkBattleState(t *testing.T) {
	now := time.Now().UnixMilli()
	bs := NewBattleState(180000)
	bs.AddMember(101, 3200, 1, hdTankID, 500, 500)
	bs.AddMember(102, 3200, 1, hdTankID, 450, 500)
	bs.AddMember(201, 4000, 2, 10000019, 600, 500)
	bs.IntroUntil = 0

	// Reduce Hades HP to measure exact lifesteal without capping at MaxHP
	bs.States[101].HP = 1000
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffMeleeA, InstID: hdBuffMeleeA}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffMeleeVamp, InstID: hdBuffMeleeVamp}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffMEEnhAS, InstID: hdBuffMEEnhAS, DurationMS: 5000}, 101, now)

	// Verify AttrBonusLocked: 367402 must NOT double-dip AttrLifesteal, and 367603 applies AttrAttackSpeed ONLY while 367401 active
	if ls := AttrBonusLocked(bs.States[101], now, AttrLifesteal); ls != 0 {
		t.Fatalf("expected AttrBonusLocked to ignore 367402 lifesteal to prevent double-dip, got %v", ls)
	}
	meleeIV := bs.GetEffectiveFireIntervalMS(101, now)
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 101, InstID: hdBuffMeleeA}, 101, now)
	rangedIV := bs.GetEffectiveFireIntervalMS(101, now)
	if meleeIV >= rangedIV {
		t.Fatalf("expected 367603 +150%% AS only in melee (367401 active): meleeIV=%d rangedIV=%d", meleeIV, rangedIV)
	}

	// Re-enable melee & add enemy mark from OTHER caster 102 (must NOT trigger 101's MarkRequireCaster bonus)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffMeleeA, InstID: hdBuffMeleeA}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: hdEMarks[0], InstID: hdEMarks[0], DurationMS: 5000}, 102, now)

	// Enemy turret 9001 inside cone at (620, 500)
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*MapNPC)
	}
	bs.NPCs[9001] = &MapNPC{
		ID: 9001, Template: 1000002, X: 620, Y: 500, HP: 10000, MaxHP: 10000,
		Camp: 2, Width: 100, Height: 100, Type: 4, Alive: true,
	}
	positions := map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		201: {X: 600, Y: 500},
	}

	hp201Before := bs.States[201].HP
	hp101Before := bs.States[101].HP
	npcBefore := bs.NPCs[9001].HP

	ev := AreaHitEvent{
		Shape:             "cone",
		Template:          hdBasicMelee1,
		StartX:            500,
		StartY:            500,
		DestX:             650,
		DestY:             500,
		Radius:            168,
		AngleDeg:          180,
		ExactCenter:       true,
		School:            "energy",
		DamageMult:        1.0,
		StructureDmgMult:  0.5,
		Basic:             true,
		Lifesteal:         0.30,
		NPCLifesteal:      true,
		MarkBuff:          hdEMarks[0],
		MarkRequireCaster: true,
		MarkBonusMult:     1.5,
	}
	bs.ApplyAreaHit(101, 1, ev, positions, now)

	dmg201NoOwnMark := hp201Before - bs.States[201].HP
	npcDmg := npcBefore - bs.NPCs[9001].HP
	heal101 := bs.States[101].HP - hp101Before
	// Structure dmg is ~50% of unmarked player dmg (both 0 energy armor in TestBattle? check 201 tank config armor)
	expectedHeal := int32(float64(dmg201NoOwnMark+npcDmg)*0.30 + 0.5)
	if dmg201NoOwnMark <= 0 || npcDmg <= 0 {
		t.Fatalf("expected positive enemy/turret damage: dmg201=%d npcDmg=%d", dmg201NoOwnMark, npcDmg)
	}
	if heal101 < expectedHeal-2 || heal101 > expectedHeal+2 {
		t.Fatalf("expected single 30%% lifesteal (~%d, no 60%% double-dip), got %d", expectedHeal, heal101)
	}
	if float64(npcDmg) > float64(dmg201NoOwnMark)*0.8 {
		t.Fatalf("expected 0.5x StructureDmgMult on turret, npcDmg=%d vs player dmg=%d", npcDmg, dmg201NoOwnMark)
	}

	// Now apply own mark 367203 from caster 101 -> next melee basic gets 1.5x AND mark stays active
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: hdEMarks[0], InstID: hdEMarks[0], DurationMS: 5000}, 101, now)
	hp201Mid := bs.States[201].HP
	bs.ApplyAreaHit(101, 1, ev, positions, now)
	dmg201WithMark := hp201Mid - bs.States[201].HP
	if float64(dmg201WithMark) < float64(dmg201NoOwnMark)*1.4 {
		t.Fatalf("expected 1.5x mark bonus when caster matches (unmarked=%d marked=%d)", dmg201NoOwnMark, dmg201WithMark)
	}
	if !bs.HasBuffFromCaster(201, hdEMarks[0], 101, now) {
		t.Fatalf("expected mark 367203 to remain active on 201 for full 5s duration")
	}
}

func TestHadesSpaceTargetLockVanishDomainAndDeathCleanup(t *testing.T) {
	now := time.Now().UnixMilli()
	enemyFar := ActorPosSnapshot{ID: 201, TankID: 10000019, Camp: 2, X: 995, Y: 500, Alive: true}
	enemyStealth := ActorPosSnapshot{ID: 202, TankID: 10000019, Camp: 2, X: 700, Y: 500, Alive: true, Untargetable: true}
	enemyValid := ActorPosSnapshot{ID: 203, TankID: 10000019, Camp: 2, X: 800, Y: 500, Alive: true}
	enemyOther := ActorPosSnapshot{ID: 204, TankID: 10000019, Camp: 2, X: 860, Y: 500, Alive: true}
	enemyCCImm := ActorPosSnapshot{ID: 205, TankID: 10000019, Camp: 2, X: 840, Y: 500, Alive: true, CCImmune: true}

	hd := NewTankBehavior(hdTankID).(*HadesBehavior)
	ctx := newHadesCtx(
		ActorPosSnapshot{ID: 101, TankID: hdTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		enemyFar, enemyStealth, enemyValid, enemyOther, enemyCCImm,
	)
	hd.OnSpawn(ctx)

	// 1. Out-of-range (>480px), zero targetID, or Untargetable target rejected
	if res := hd.OnUseSkill(ctx, 2, 0, 800, 500); res.HasEffects() {
		t.Fatalf("expected Space with targetID=0 rejected")
	}
	if res := hd.OnUseSkill(ctx, 2, 201, 995, 500); res.HasEffects() {
		t.Fatalf("expected Space on >480px target rejected")
	}
	if res := hd.OnUseSkill(ctx, 2, 202, 700, 500); res.HasEffects() {
		t.Fatalf("expected Space on Untargetable stealth target rejected")
	}

	// 2. Valid Space cast on 203 -> IsMoveLocked=true, blocks casts, 367301/306/307 on target
	sp := hd.OnUseSkill(ctx, 2, 203, 800, 500)
	if !hd.IsMoveLocked(now) || len(sp.Delayed) != 2 || len(sp.Buffs) != 3 {
		t.Fatalf("unexpected Space windup: locked=%v buffs=%d delayed=%d", hd.IsMoveLocked(now), len(sp.Buffs), len(sp.Delayed))
	}
	if blockedCast := hd.OnUseSkill(ctx, 0, 0, 800, 500); blockedCast.HasEffects() {
		t.Fatalf("expected casts blocked during Space windup/vanish")
	}

	// +10ms Vanish -> 367303 + ImmuneMS=1000 + ObjectKind 4 (367302)
	van := sp.Delayed[0].RunEx(&DelayedContext{})
	if van.ImmuneMS != 1000 || len(van.Objects) != 1 || van.Objects[0].Template != hdObjSpVanish || van.Objects[0].ObjectKind != 4 ||
		len(van.Buffs) != 1 || van.Buffs[0].TemplateID != hdBuffSpVanish {
		t.Fatalf("unexpected Space vanish: %+v", van)
	}
	if van.Objects[0].OnSpawned != nil {
		van.Objects[0].OnSpawned(777)
	}

	// 3. Target moved during vanish to (920, 500) behind wall [650,700] -> ClearTankLanding blinks across inner wall to live pos & domain pushes 204
	wall := WallRect{Left: 650, Top: 450, Right: 700, Bottom: 550}
	liveArrive := &DelayedContext{
		DashWalls: []WallRect{wall},
		Bounds:    ctx.Bounds,
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: hdTankID, Camp: 1, X: 920, Y: 500, Alive: true},
			{ID: 203, TankID: 10000019, Camp: 2, X: 920, Y: 500, Alive: true}, // moved live!
			{ID: 204, TankID: 10000019, Camp: 2, X: 960, Y: 500, Alive: true}, // inside 264px -> pushed outward
			{ID: 205, TankID: 10000019, Camp: 2, X: 960, Y: 500, Alive: true, CCImmune: true},
		},
	}
	arr := sp.Delayed[1].RunEx(liveArrive)
	if hd.IsMoveLocked(now+1010) || len(arr.Moves) < 2 || arr.Moves[0].DestX != 920 || arr.Moves[0].DestY != 500 {
		t.Fatalf("expected Space arrive blink to live target (920,500) and unlock, got moves=%+v locked=%v", arr.Moves, hd.IsMoveLocked(now))
	}
	if len(arr.AreaHits) != 1 || arr.AreaHits[0].DamageMult != 2.23 || !arr.AreaHits[0].ExactCenter || arr.AreaHits[0].StructureDmgMult != 1.0 {
		t.Fatalf("unexpected Space arrive blast: %+v", arr.AreaHits)
	}
	if len(arr.Objects) != 1 || arr.Objects[0].Template != hdObjSpDomain || arr.Objects[0].ObjectKind != 4 || arr.Objects[0].LifeMS != 4000 {
		t.Fatalf("unexpected Space domain spawn: %+v", arr.Objects)
	}
	// Verify outward MoveEvent pushed ONLY 204 (not CCImmune 205, not locked 203), speed = round(170*1.5) = 255
	if arr.Moves[1].TargetID != 204 || arr.Moves[1].MoveType != 1 || arr.Moves[1].Speed != 255 || arr.Moves[1].DestX <= 960 {
		t.Fatalf("expected outward domain push MoveEvent for 204 only, got %+v", arr.Moves)
	}

	// Verify Domain tick removes self Unstoppable 367310 when Hades steps >264px away, and locked target 203 keeps 367321 stun even after re-entering once escaped!
	tickOut := arr.Delayed[0].RunEx(&DelayedContext{
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: hdTankID, Camp: 1, X: 1300, Y: 500, Alive: true}, // >264px from 920
			{ID: 203, TankID: 10000019, Camp: 2, X: 1200, Y: 500, Alive: true}, // escaped!
		},
	})
	hasSelf310, hasStun321 := false, false
	for _, bf := range tickOut.Buffs {
		if bf.TargetID == 101 && bf.TemplateID == hdBuffSpSelfUnst {
			hasSelf310 = true
		}
		if bf.TargetID == 203 && bf.TemplateID == hdBuffSpLockStun {
			hasStun321 = true
		}
	}
	if hasSelf310 || !hasStun321 {
		t.Fatalf("expected no self 367310 outside 264px and 367321 stun on escaped 203, got buffs=%+v", tickOut.Buffs)
	}
	// 203 steps back inside 264px -> ONCE escaped, stays stunned (367321)!
	tickReenter := tickOut.Delayed[0].RunEx(&DelayedContext{
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{
			{ID: 203, TankID: 10000019, Camp: 2, X: 940, Y: 500, Alive: true},
		},
	})
	reStun := false
	for _, bf := range tickReenter.Buffs {
		if bf.TargetID == 203 && bf.TemplateID == hdBuffSpLockStun {
			reStun = true
		}
	}
	if !reStun {
		t.Fatalf("expected escaped target 203 to keep receiving 367321 inside domain, got %+v", tickReenter.Buffs)
	}

	// 4. Target dead before arrival aborts blink, blast & domain!
	hd2 := NewTankBehavior(hdTankID).(*HadesBehavior)
	hd2.OnSpawn(ctx)
	sp2 := hd2.OnUseSkill(ctx, 2, 203, 800, 500)
	sp2.Delayed[0].RunEx(&DelayedContext{})
	deadArrive := sp2.Delayed[1].RunEx(&DelayedContext{
		Actors: []ActorPosSnapshot{{ID: 203, Alive: false}},
	})
	if len(deadArrive.AreaHits) != 0 || len(deadArrive.Objects) != 0 || len(deadArrive.Moves) != 0 ||
		len(deadArrive.Buffs) != 1 || !deadArrive.Buffs[0].Remove || deadArrive.Buffs[0].InstID != hdBuffSpVanish {
		t.Fatalf("expected dead target on arrival to abort domain/damage and only remove 367303, got %+v", deadArrive)
	}

	// 5. Hades killed during ready/vanish cleans up lock, epoch, vanish buff, and vanish object
	hd3 := NewTankBehavior(hdTankID).(*HadesBehavior)
	hd3.OnSpawn(ctx)
	sp3 := hd3.OnUseSkill(ctx, 2, 203, 800, 500)
	v3 := sp3.Delayed[0].RunEx(&DelayedContext{})
	v3.Objects[0].OnSpawned(888)
	killCtx := newHadesCtx()
	killCtx.Killed = true
	killRes := hd3.OnTakeDamage(killCtx, 203, 3200, true)
	if hd3.IsMoveLocked(now) || len(killRes.Buffs) != 1 || !killRes.Buffs[0].Remove ||
		len(killRes.Objects) != 1 || killRes.Objects[0].ObjectID != 888 {
		t.Fatalf("expected OnTakeDamage Killed to unlock & clean up vanish buff/obj 888, got %+v", killRes)
	}
	if staleArrive := sp3.Delayed[1].RunEx(&DelayedContext{}); staleArrive.HasEffects() {
		t.Fatalf("expected cancelled epoch arrive to do nothing, got %+v", staleArrive)
	}
}

func TestHadesBotLowHPSwitchToRanged(t *testing.T) {
	now := time.Now().UnixMilli()
	bs := NewBattleState(180000)
	bs.AddMember(101, 3200, 1, hdTankID, 500, 500)
	bs.AddMember(201, 3200, 2, 10000019, 600, 500)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffMeleeA, InstID: hdBuffMeleeA}, 101, now)
	bs.States[101].HP = 640 // 20% HP (< 0.28)

	kc := &botKitCtx{
		bs:         bs,
		botID:      101,
		bot:        bs.States[101],
		cfg:        GetTankConfig(hdTankID),
		bpos:       &MemberPos{X: 500, Y: 500},
		targetID:   201,
		dist:       100,
		nearbySelf: 1,
		hpRatio:    0.20,
		nowMS:      now,
	}
	act, ok := chooseBotSupportAction(kc)
	if !ok || act.SlotNo != 10 {
		t.Fatalf("expected Hades bot at 20%% HP in melee to choose R (slot 10), got ok=%v act=%+v", ok, act)
	}

	// Vanish 367303 blocks movement/casting on Hades bot and skips support R
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffSpVanish, InstID: hdBuffSpVanish, DurationMS: 1000}, 101, now)
	if bs.canMoveLocked(101, now) {
		t.Fatal("expected canMoveLocked=false during 367303 vanish")
	}
	if _, ok := chooseBotSupportAction(kc); ok {
		t.Fatal("expected Hades bot NOT to switch R during 367303 vanish")
	}

	// Space (slot 2) must NOT be attempted on structure/NPC targets (targetIsObj == true)
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 101, InstID: hdBuffSpVanish}, 101, now)
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 101, InstID: hdBuffMeleeA}, 101, now)
	combatCtx := &botKitCtx{
		bs:          bs,
		botID:       101,
		bot:         bs.States[101],
		cfg:         GetTankConfig(hdTankID),
		bpos:        &MemberPos{X: 500, Y: 500},
		targetID:    9001,
		targetX:     800,
		targetY:     500,
		dist:        300,
		targetIsObj: true,
		hpRatio:     1.0,
		targetHP:    0.30,
		nowMS:       now,
	}
	// Put E on cooldown so only Space (slot 2) would be eligible if targetIsObj wasn't checked
	bs.SetSlotCooldownExact(101, 1, 5000, now)
	if cAct, cOk := chooseBotCombatAction(combatCtx); cOk && cAct.SlotNo == 2 {
		t.Fatalf("expected Hades bot NOT to cast Space (2) on structure/NPC targetIsObj=true, got %+v", cAct)
	}
}

func TestHadesDebuff367102DR367406CCResist367407AndRespawn(t *testing.T) {
	now := time.Now().UnixMilli()
	bs := NewBattleState(180000)
	bs.AddMember(101, 3200, 1, hdTankID, 500, 500)
	bs.AddMember(102, 3200, 1, hdTankID, 500, 620)
	bs.AddMember(201, 4000, 2, 10000019, 600, 500)
	bs.IntroUntil = 0

	// 1. Apply 367102 (-30% damage dealt to Hades 101) from caster 101 onto enemy 201:
	// hitting ally 102 takes full damage, hitting Hades 101 deals 30% less!
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: hdBuffRangedSlow, InstID: hdBuffRangedSlow, DurationMS: 3000}, 101, now)
	positions := map[uint32]*MemberPos{
		101: {X: 500, Y: 500},
		102: {X: 500, Y: 620},
		201: {X: 600, Y: 500},
	}
	hp101Pre := bs.States[101].HP
	hp102Pre := bs.States[102].HP
	bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, TargetID: 101, School: "energy", DamageMult: 2.0,
	}, positions, now)
	bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 620, DestX: 500, DestY: 620, Radius: 100, TargetID: 102, School: "energy", DamageMult: 2.0,
	}, positions, now)
	dmgHadesOnly := hp101Pre - bs.States[101].HP
	dmgAlly := hp102Pre - bs.States[102].HP
	expectedReduced := int32(float64(dmgAlly) * 0.70)
	if dmgHadesOnly <= 0 || dmgAlly <= 0 || dmgHadesOnly < expectedReduced-2 || dmgHadesOnly > expectedReduced+2 {
		t.Fatalf("expected 367102 to reduce 201's dmg vs caster 101 by 30%% (~%d vs %d), got %d", expectedReduced, dmgAlly, dmgHadesOnly)
	}

	// 2. Apply 367406 (50% DR) & 367407 (-50% CC duration) on Hades 101:
	bs.ApplyBuff(BuffEvent{Remove: true, TargetID: 201, InstID: hdBuffRangedSlow}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffSwitchDR, InstID: hdBuffSwitchDR, DurationMS: 3000}, 101, now)
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffSwitchCCR, InstID: hdBuffSwitchCCR, DurationMS: 3000}, 101, now)

	hp101DRPre := bs.States[101].HP
	bs.ApplyAreaHit(201, 2, AreaHitEvent{
		Shape: "circle", StartX: 500, StartY: 500, DestX: 500, DestY: 500, Radius: 100, TargetID: 101, School: "energy", DamageMult: 2.0,
	}, positions, now)
	dmgWith50DR := hp101DRPre - bs.States[101].HP
	if float64(dmgWith50DR) > float64(dmgAlly)*0.55 || dmgWith50DR <= 0 {
		t.Fatalf("expected 367406 to halve incoming damage (~50%% of %d), got %d", dmgAlly, dmgWith50DR)
	}
	applied, ccDur, _ := bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: hdBuffSpLockStun, InstID: hdBuffSpLockStun, DurationMS: 1000}, 201, now)
	if !applied || ccDur != 500 {
		t.Fatalf("expected 367407 to halve 1000ms harmful CC stun to 500ms, got applied=%v dur=%d", applied, ccDur)
	}

	// 3. OnSpawnResult respawn reset from Melee form preserves eBankEndMS[0] CD & keeps active Domain alive across respawn
	hd := NewTankBehavior(hdTankID).(*HadesBehavior)
	ctx := newHadesCtx(
		ActorPosSnapshot{ID: 101, TankID: hdTankID, Camp: 1, X: 500, Y: 500, Alive: true},
		ActorPosSnapshot{ID: 201, TankID: 10000019, Camp: 2, X: 700, Y: 500, Alive: true},
	)
	hd.OnSpawn(ctx)
	hd.OnUseSkill(ctx, 1, 0, 700, 500) // put Ranged E bank on ~6000ms CD
	hd.OnUseSkill(ctx, 10, 0, 500, 500)
	sp := hd.OnUseSkill(ctx, 2, 201, 700, 500)
	sp.Delayed[0].RunEx(&DelayedContext{})
	arr := sp.Delayed[1].RunEx(&DelayedContext{
		Bounds: ctx.Bounds,
		Actors: ctx.Actors,
	})
	// Hades dies & respawns within 4s
	hd.OnSpawn(ctx)
	respRes := hd.OnSpawnResult(ctx)
	if hd.melee {
		t.Fatal("expected Hades to respawn in ranged form")
	}
	if respRes.SlotSwaps[1].SkillID != hdSkillERanged || respRes.SlotSwaps[1].CooldownMS < 4000 {
		t.Fatalf("expected respawn OnSpawnResult to restore ranged E (367201) with preserved eBankEndMS[0] CD, got %+v", respRes.SlotSwaps)
	}
	// Active Domain tick after Hades respawn still stuns escaped target 201, but does NOT grant old Hades self 367310
	escapedAfterRespawn := arr.Delayed[0].RunEx(&DelayedContext{
		Bounds: ctx.Bounds,
		Actors: []ActorPosSnapshot{
			{ID: 101, TankID: hdTankID, Camp: 1, X: 700, Y: 500, Alive: true},
			{ID: 201, TankID: 10000019, Camp: 2, X: 1100, Y: 500, Alive: true},
		},
	})
	gotSelf310, gotTarget321 := false, false
	for _, bf := range escapedAfterRespawn.Buffs {
		if bf.TargetID == 101 && bf.TemplateID == hdBuffSpSelfUnst {
			gotSelf310 = true
		}
		if bf.TargetID == 201 && bf.TemplateID == hdBuffSpLockStun {
			gotTarget321 = true
		}
	}
	if gotSelf310 || !gotTarget321 {
		t.Fatalf("expected active domain after respawn to continue stunning escaped 201 without granting 367310 to respawned Hades, got %+v", escapedAfterRespawn.Buffs)
	}
}
