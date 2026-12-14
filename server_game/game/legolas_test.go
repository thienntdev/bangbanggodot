package game

import (
	"testing"
	"time"
)

func newLegolasTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1018,
		TankID:  10000041,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000041),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestLegolasRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000041)
	if _, ok := beh.(*LegolasBehavior); !ok {
		t.Fatalf("expected *LegolasBehavior for 10000041, got %T", beh)
	}
	cfg := GetTankConfig(10000041)
	if cfg == nil {
		t.Fatal("missing tank config for 10000041")
	}
	if cfg.Combat.Attack != 266 || cfg.Combat.Pierce != 27 || cfg.HP != 2275 {
		t.Fatalf("unexpected Legolas stats: %+v", cfg)
	}
}

func TestLegolasMarksE3ChargesSpaceRootAndRRain(t *testing.T) {
	ctx := newLegolasTestCtx()
	beh := NewTankBehavior(10000041).(*LegolasBehavior)
	spawnRes := beh.OnSpawnResult(ctx)
	if len(spawnRes.Cooldowns) != 1 || !spawnRes.Cooldowns[0].HasCount || spawnRes.Cooldowns[0].Count != 3 {
		t.Fatalf("expected OnSpawnResult E 3 charges, got %+v", spawnRes.Cooldowns)
	}

	// 0. Basic attack 315100: 1.5x physical, ThroughWalls=true, stacks 315101..315103 & grants 315121
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "physical" || b.Fires[0].DamageMult != 1.5 || !b.Fires[0].ThroughWalls || b.Fires[0].HitRadius != 36 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}
	h1 := beh.OnBulletHit(ctx, legBasicNormal, 2002)
	h2 := beh.OnBulletHit(ctx, legBasicNormal, 2002)
	h3 := beh.OnBulletHit(ctx, legBasicNormal, 2002)
	if h1.Buffs[len(h1.Buffs)-2].TemplateID != legMark1 ||
		h2.Buffs[len(h2.Buffs)-2].TemplateID != legMark2 ||
		h3.Buffs[len(h3.Buffs)-2].TemplateID != legMark3 {
		t.Fatalf("unexpected mark progression: h1=%+v h2=%+v h3=%+v", h1.Buffs, h2.Buffs, h3.Buffs)
	}

	// 1. E (315201): 3 charges, piercing, ThroughWalls, HitRadius 84, 2.01x, detonates 3-stack mark (400ms blast 144px 2.0x)
	e1 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	e2 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	e3 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	e4 := beh.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(e1.Fires) != 1 || !e1.Fires[0].Piercing || !e1.Fires[0].ThroughWalls || e1.Fires[0].HitRadius != 84 || e1.Fires[0].DamageMult != 2.01 ||
		!e1.Cooldowns[0].HasCount || e1.Cooldowns[0].Count != 2 ||
		len(e2.Fires) != 1 || len(e3.Fires) != 1 || len(e4.Fires) != 0 {
		t.Fatalf("unexpected E 3-charge behavior: e1=%+v e4=%+v", e1, e4)
	}
	det := beh.OnBulletHit(ctx, legSkillE, 2002)
	if len(det.Objects) != 1 || det.Objects[0].Template != legMarkBlast {
		t.Fatalf("expected 3-stack mark blast object on E hit, got %+v", det)
	}
	beh.mu.Lock()
	blastAt := beh.markBlasts[0].fireAtMS
	beh.mu.Unlock()
	if pre := beh.OnTick(ctx, blastAt-10); len(pre.AreaHits) != 0 {
		t.Fatalf("mark blast must not fire before 400ms, got %+v", pre.AreaHits)
	}
	blast := beh.OnTick(ctx, blastAt)
	if len(blast.AreaHits) != 1 || blast.AreaHits[0].Radius != 144 || !blast.AreaHits[0].ExactCenter || blast.AreaHits[0].DamageMult != 2.0 {
		t.Fatalf("unexpected 3-stack mark blast AOE: %+v", blast)
	}

	// Second E hit within 5s triggers push ONLY on targetID using PushDist=72 from flight start
	pushHit := beh.OnBulletHit(ctx, legSkillE, 2002)
	if len(pushHit.AreaHits) != 1 || !pushHit.AreaHits[0].PushTargets || pushHit.AreaHits[0].TargetID != 2002 || pushHit.AreaHits[0].PushDist != 72 {
		t.Fatalf("expected second E hit to push only targetID=2002 with PushDist=72, got %+v", pushHit)
	}

	// 2. Space (315301): ThroughWalls=true, HitRadius=84, 4.37x arrow + 200ms root_start -> 2000ms root_field
	sp := beh.OnUseSkill(ctx, 2, 0, 900, 500)
	if !sp.BypassMPCost || len(sp.Fires) != 1 || !sp.Fires[0].ThroughWalls || sp.Fires[0].HitRadius != 84 || sp.Fires[0].DamageMult != 4.37 {
		t.Fatalf("unexpected Space arrow: %+v", sp)
	}
	spHit := beh.OnBulletHit(ctx, legSkillSpace, 2002)
	if len(spHit.Objects) != 1 || spHit.Objects[0].Template != legRootStart || len(spHit.AreaHits) != 0 {
		t.Fatalf("expected Space t=0 only legRootStart (no instant root), got %+v", spHit)
	}
	beh.mu.Lock()
	rootStartAt := beh.rootFields[0].startAt
	beh.mu.Unlock()
	rTick1 := beh.OnTick(ctx, rootStartAt)
	if len(rTick1.Objects) != 1 || rTick1.Objects[0].Template != legRootField || len(rTick1.AreaHits) != 1 || !rTick1.AreaHits[0].NoDamage {
		t.Fatalf("expected Space root_field + first root tick at +200ms, got %+v", rTick1)
	}
	if rootBuffs := rTick1.AreaHits[0].OnAreaHitTargets([]uint32{2002}); len(rootBuffs.Buffs) != 1 || rootBuffs.Buffs[0].TemplateID != legBuffRoot || rootBuffs.Buffs[0].DurationMS != 750 {
		t.Fatalf("expected 750ms root buff on tick 1, got %+v", rootBuffs)
	}

	// 3. R (315401): >600px rejected; <=600px -> 200ms windup (can be CC interrupted, NOT damage interrupted) -> 500ms -> 4 rain ticks
	if rFar := beh.OnUseSkill(ctx, 10, 0, 1200, 500); len(rFar.Skills) != 0 {
		t.Fatalf("expected R >600px to be rejected, got %+v", rFar)
	}
	rRes := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if !rRes.BypassMPCost || len(rRes.Skills) != 1 || rRes.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	// Non-CC non-lethal damage must NOT interrupt R windup
	if dmgNoCC := beh.OnTakeDamage(ctx, 2002, 50, false); len(dmgNoCC.SkillStops) != 0 {
		t.Fatalf("non-CC damage must not interrupt Legolas R, got %+v", dmgNoCC)
	}
	beh.mu.Lock()
	rCastAt := beh.rCastAtMS
	beh.mu.Unlock()
	rStart := beh.OnTick(ctx, rCastAt)
	if len(rStart.Objects) != 1 || rStart.Objects[0].Template != legRainStart {
		t.Fatalf("expected R rain_start at +200ms, got %+v", rStart)
	}
	beh.mu.Lock()
	rainFieldAt := beh.rainStartAtMS
	beh.mu.Unlock()
	rField := beh.OnTick(ctx, rainFieldAt)
	if len(rField.Objects) != 1 || rField.Objects[0].Template != legRainField {
		t.Fatalf("expected R rain_field at +700ms, got %+v", rField)
	}
	for tick := 1; tick <= 4; tick++ {
		beh.mu.Lock()
		tRain := beh.rainNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tRain)
		var rainHit *AreaHitEvent
		for i := range tk.AreaHits {
			if tk.AreaHits[i].Template == legRainField {
				rainHit = &tk.AreaHits[i]
				break
			}
		}
		if rainHit == nil || rainHit.DamageMult != 0.75 || rainHit.Radius != 144 || !rainHit.Periodic {
			t.Fatalf("unexpected R rain tick %d: %+v", tick, tk)
		}
	}
}

func TestLegolasThroughWallsFullRangeAndBotClearShot(t *testing.T) {
	ctx := newLegolasTestCtx()
	beh := NewTankBehavior(10000041).(*LegolasBehavior)
	beh.OnSpawn(ctx)

	// Close aim (50px, before a wall) must extend full 580px (basic) and 600px (E/Space) so arrows cross walls.
	b := beh.OnUseSkill(ctx, 0, 0, 550, 500)
	if len(b.Fires) != 1 || b.Fires[0].DestX != 1080 || b.Fires[0].DestY != 500 || !b.Fires[0].ThroughWalls {
		t.Fatalf("expected close-aim basic shot to extend full 580px ThroughWalls, got %+v", b.Fires)
	}
	e1 := beh.OnUseSkill(ctx, 1, 0, 550, 500)
	if len(e1.Fires) != 1 || e1.Fires[0].DestX != 1100 || !e1.Fires[0].ThroughWalls {
		t.Fatalf("expected close-aim E to extend full 600px ThroughWalls, got %+v", e1.Fires)
	}
	sp := beh.OnUseSkill(ctx, 2, 0, 550, 500)
	if len(sp.Fires) != 1 || sp.Fires[0].DestX != 1100 || !sp.Fires[0].ThroughWalls {
		t.Fatalf("expected close-aim Space to extend full 600px ThroughWalls, got %+v", sp.Fires)
	}
	if zero := beh.OnUseSkill(ctx, 0, 0, 500, 500); len(zero.Fires) != 0 {
		t.Fatalf("expected exact self-pos aim to return no fire, got %+v", zero)
	}

	// Bot Legolas fires basic attack through a solid wall instead of being blocked by BotHasClearShot.
	bs := NewBattleState(180000)
	botID := BotIDMin + 1
	bs.AddMember(botID, 2275, 1, 10000041, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 750, 500)
	bs.Walls = []WallRect{{Left: 560, Top: 440, Right: 600, Bottom: 560}}
	bs.MoveWalls = bs.Walls
	bs.MapBounds = ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000}
	bs.IntroUntil = 0
	bs.StartTime = 1000
	now := int64(5000)
	bs.SetSlotCooldown(botID, 1, 6000, now)
	bs.SetSlotCooldown(botID, 2, 25000, now)
	bs.SetSlotCooldown(botID, 10, 10000, now)

	positions := map[uint32]*MemberPos{
		botID: {X: 500, Y: 500},
		201:   {X: 750, Y: 500},
	}
	var seq uint32 = 1000
	_, _, skills := bs.TickBots(positions, now, func() uint32 { seq++; return seq }, func(uint32, int16, int16) {})
	var firedBasic bool
	for _, sk := range skills {
		if sk.BotID == botID && sk.SlotNo == 0 {
			firedBasic = true
		}
	}
	if !firedBasic {
		t.Fatalf("expected Legolas bot to fire slot 0 basic attack through wall, got skills=%+v", skills)
	}
}
