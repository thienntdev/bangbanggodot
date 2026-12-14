package game

import (
	"math"
	"testing"
	"time"
)

func newSupermanTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 103,
		TankID:  10000053,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 600,
		TargetY: 500,
		Config: &TankConfig{
			HP:         4436,
			MP:         100,
			MoveSpeed:  155,
			FireRateMS: 900,
			Combat: CombatStats{
				Attack:    224,
				Armor:     281,
				Pierce:    29,
				EnergyAtk: 107,
				EnergyDef: 281,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSupermanRegistrationAndSkills(t *testing.T) {
	b := NewTankBehavior(10000053)
	sm, ok := b.(*SupermanBehavior)
	if !ok {
		t.Fatalf("expected *SupermanBehavior, got %T", b)
	}
	ctx := newSupermanTestCtx()
	b.OnSpawn(ctx)

	sp0 := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if len(sp0.Buffs) != 1 || sp0.Buffs[0].TemplateID != smPassiveAura {
		t.Fatalf("expected passive aura buff %d, got %+v", smPassiveAura, sp0.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != smBasicLaser || basic.Fires[0].School != "physical" {
		t.Fatalf("unexpected basic laser fire: %+v", basic.Fires)
	}

	// E: 1.75x Physical + 0.75s stun + up to 4x 15% DR + 4% MaxHP Solar Energy heal
	eRes := b.OnUseSkill(ctx, 1, 0, 900, 500)
	if len(eRes.Moves) != 1 || len(eRes.AreaHits) != 1 || eRes.AreaHits[0].DamageMult != 1.75 {
		t.Fatalf("unexpected E dash result: %+v", eRes)
	}
	if len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected E 6000ms cooldown, got %+v", eRes.Cooldowns)
	}
	if len(eRes.AreaHits[0].OnHitBuffs) != 1 || eRes.AreaHits[0].OnHitBuffs[0] != smBuffEStun {
		t.Fatalf("expected E stun buff %d, got %+v", smBuffEStun, eRes.AreaHits[0].OnHitBuffs)
	}
	hitCb := eRes.AreaHits[0].OnAreaHit(3)
	if math.Abs(hitCb.DamageReducePct-0.45) > 0.001 || hitCb.HealSelfMaxPct != 0.04 || hitCb.Buffs[len(hitCb.Buffs)-1].TemplateID != 328233 {
		t.Fatalf("unexpected E 3-hit DR + Solar heal callback: %+v", hitCb)
	}

	// Space Branch A: picks enemy within 240px closest to aim cursor, throws over thin wall (no wall-slam)
	thinWall := WallRect{Left: 700, Top: 400, Right: 772, Bottom: 600}
	ctxThrow := newSupermanTestCtx()
	ctxThrow.Walls = []WallRect{thinWall}
	ctxThrow.SolidWalls = []WallRect{thinWall}
	ctxThrow.DashWalls = []WallRect{thinWall}
	ctxThrow.Actors = []ActorPosSnapshot{
		{ID: 201, Camp: 2, X: 580, Y: 500, Alive: true},
		{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true}, // closer to destX=1028 than 201
	}
	spThin := b.OnUseSkill(ctxThrow, 2, 0, 1028, 500)
	if len(spThin.AreaHits) != 1 || spThin.AreaHits[0].DamageMult != 1.50 || spThin.AreaHits[0].TargetID != 202 {
		t.Fatalf("expected Space grab on target 202 (closest to aim in 240px) with 1.50x dmg, got %+v", spThin.AreaHits)
	}
	ahThin := spThin.AreaHits[0]
	if !ahThin.PushOverWalls || !ahThin.PushUseThrowPacket || ahThin.PushThrowDurationMS != 1000 || ahThin.PushMoveType != 4 {
		t.Fatalf("expected PushOverWalls+ThrowPacket settings, got %+v", ahThin)
	}
	if len(spThin.Objects) != 1 || spThin.Objects[0].PosX <= 850 {
		t.Fatalf("expected Space thin-wall throw to fly over [700..772] to PosX>850, got %+v", spThin.Objects)
	}
	if len(spThin.Delayed) != 1 || spThin.Delayed[0].DelayMS != 1000 || !spThin.Delayed[0].RunEvenDead {
		t.Fatalf("expected 1000ms RunEvenDead landing delayed action, got %+v", spThin.Delayed)
	}
	landThin := spThin.Delayed[0].RunEx(nil)
	if len(landThin.AreaHits) != 1 || landThin.AreaHits[0].DamageMult != 3.20 || landThin.AreaHits[0].Radius != 120 {
		t.Fatalf("expected single 3.20x landing AOE over thin wall, got %+v", landThin.AreaHits)
	}

	// Space Branch A: thick wall (>180px) stops throw in front of wall & triggers wall-slam (+50% -> 4.80x, 1.5s stun)
	thickWall := WallRect{Left: 720, Top: 400, Right: 940, Bottom: 600}
	ctxThick := newSupermanTestCtx()
	ctxThick.Walls = []WallRect{thickWall}
	ctxThick.SolidWalls = []WallRect{thickWall}
	ctxThick.DashWalls = []WallRect{thickWall}
	ctxThick.Actors = []ActorPosSnapshot{{ID: 201, Camp: 2, X: 620, Y: 500, Alive: true}}
	spThick := b.OnUseSkill(ctxThick, 2, 0, 1028, 500)
	if len(spThick.Objects) != 1 || spThick.Objects[0].PosX > 690 {
		t.Fatalf("expected Space thick-wall throw to stop before x=720, got %+v", spThick.Objects)
	}
	landThick := spThick.Delayed[0].RunEx(nil)
	if len(landThick.AreaHits) != 2 {
		t.Fatalf("expected 2 landing AreaHits (crater + wall slam), got %+v", landThick.AreaHits)
	}
	if landThick.AreaHits[0].DamageMult != 3.20 || landThick.AreaHits[0].ExcludeTargetID != 201 {
		t.Fatalf("unexpected non-grabbed crater AOE: %+v", landThick.AreaHits[0])
	}
	slamHit := landThick.AreaHits[1]
	if slamHit.TargetID != 201 || slamHit.DamageMult != 4.80 || len(slamHit.ConditionalBuffs) != 1 || slamHit.ConditionalBuffs[0].DurationMS != 1500 {
		t.Fatalf("expected 4.80x + 1500ms stun wall slam on target 201, got %+v", slamHit)
	}

	// Space Branch B: fallback Self-Leap when target in 240px is CC-immune, plus mid-air CC cancellation
	ctxLeap := newSupermanTestCtx()
	ctxLeap.Actors = []ActorPosSnapshot{{ID: 201, Camp: 2, X: 620, Y: 500, Alive: true, CCImmune: true}}
	now := time.Now().UnixMilli()
	spLeap := b.OnUseSkill(ctxLeap, 2, 0, 900, 500)
	if len(spLeap.Moves) != 1 || spLeap.Moves[0].MoveType != 4 || !spLeap.Moves[0].UseThrowPacket || spLeap.Moves[0].ThrowType != 1 {
		t.Fatalf("expected fallback Self-Leap MoveType=4 with ThrowPacket, got %+v", spLeap.Moves)
	}
	if len(spLeap.Delayed) != 1 || !sm.IsMoveLocked(now+20) {
		t.Fatalf("expected leap delayed slam and move-lock while airborne")
	}
	ctrlRes := sm.OnControl(ctxLeap, 201, smBuffEStun)
	if len(ctrlRes.Moves) != 1 || ctrlRes.Moves[0].MoveType != 5 {
		t.Fatalf("expected OnControl during leap to emit stop MoveType=5, got %+v", ctrlRes.Moves)
	}
	if sm.IsMoveLocked(now + 20) {
		t.Fatalf("expected OnControl to cancel Self-Leap move lock")
	}
	if cancelled := spLeap.Delayed[0].RunEx(&DelayedContext{Stunned: true}); len(cancelled.AreaHits) != 0 {
		t.Fatalf("expected cancelled Self-Leap landing to deal no slam, got %+v", cancelled)
	}

	// Uninterrupted Self-Leap lands with 2.50x Physical + 500ms stun
	ctxLeap2 := newSupermanTestCtx()
	spLeap2 := b.OnUseSkill(ctxLeap2, 2, 0, 900, 500)
	landLeap := spLeap2.Delayed[0].RunEx(&DelayedContext{PosX: spLeap2.Moves[0].DestX, PosY: spLeap2.Moves[0].DestY})
	if len(landLeap.AreaHits) != 1 || landLeap.AreaHits[0].DamageMult != 2.50 || landLeap.AreaHits[0].ConditionalBuffs[0].DurationMS != 500 {
		t.Fatalf("expected 2.50x + 500ms stun Self-Leap landing, got %+v", landLeap.AreaHits)
	}

	// R (328401): 8000ms CD, 250ms windup, fires eye laser clipped by SolidWalls, 1.50x + 50% stunned/thrown + burn + slow + 350ms expire
	rWall := WallRect{Left: 800, Top: 400, Right: 880, Bottom: 600}
	ctxR := newSupermanTestCtx()
	ctxR.Walls = []WallRect{rWall}
	ctxR.SolidWalls = []WallRect{rWall}
	rRes := b.OnUseSkill(ctxR, 10, 0, 950, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 8000 || rRes.Cooldowns[0].SlotNo != 10 {
		t.Fatalf("expected R 8000ms CD on slot 10, got %+v", rRes.Cooldowns)
	}
	if len(rRes.Skills) != 1 || rRes.Skills[0].Template != smSkillR || rRes.Skills[0].Ready != 1 {
		t.Fatalf("expected R windup Ready=1 skill frame, got %+v", rRes.Skills)
	}
	if len(rRes.Delayed) != 1 || rRes.Delayed[0].DelayMS != 250 {
		t.Fatalf("expected R 250ms windup delay, got %+v", rRes.Delayed)
	}
	// Cancel test on windup CC
	if stopRes := rRes.Delayed[0].RunEx(&DelayedContext{Stunned: true}); len(stopRes.SkillStops) != 1 || len(stopRes.Fires) != 0 {
		t.Fatalf("expected stunned R windup to emit SkillStop and skip beam, got %+v", stopRes)
	}
	// Normal fire after moving during windup to (560, 500)
	rRes2 := b.OnUseSkill(ctxR, 10, 0, 950, 500)
	beamRes := rRes2.Delayed[0].RunEx(&DelayedContext{
		PosX:          560,
		PosY:          500,
		SolidWalls:    []WallRect{rWall},
		IsTargetAlive: func(id uint32) bool { return true },
	})
	if len(beamRes.Fires) != 1 || beamRes.Fires[0].Template != smSkillR || !beamRes.Fires[0].BlowOnEnd || !beamRes.Fires[0].SkipDirectDamage {
		t.Fatalf("unexpected R FireEvent: %+v", beamRes.Fires)
	}
	if beamRes.Fires[0].StartX != 560 || beamRes.Fires[0].DestX != 800 {
		t.Fatalf("expected R beam to start at live caster 560 and stop at wall 800, got start=%d dest=%d", beamRes.Fires[0].StartX, beamRes.Fires[0].DestX)
	}
	if len(beamRes.AreaHits) != 1 || beamRes.AreaHits[0].DamageMult != 1.50 || beamRes.AreaHits[0].StunnedOrThrownMult != 1.50 {
		t.Fatalf("unexpected R AreaHit: %+v", beamRes.AreaHits)
	}
	if len(beamRes.AreaHits[0].OnHitBuffs) != 1 || beamRes.AreaHits[0].OnHitBuffs[0] != smBuffRBurn {
		t.Fatalf("expected R burn buff %d, got %+v", smBuffRBurn, beamRes.AreaHits[0].OnHitBuffs)
	}
	if len(beamRes.AreaHits[0].ConditionalBuffs) != 1 || beamRes.AreaHits[0].ConditionalBuffs[0].TemplateID != smBuffRSlow || beamRes.AreaHits[0].ConditionalBuffs[0].DurationMS != 1500 {
		t.Fatalf("expected R slow 205 (1500ms), got %+v", beamRes.AreaHits[0].ConditionalBuffs)
	}
	beamRes.Fires[0].OnSpawned(777)
	if len(beamRes.Delayed) != 1 || beamRes.Delayed[0].DelayMS != 350 {
		t.Fatalf("expected R 350ms expire delay, got %+v", beamRes.Delayed)
	}
	expRes := beamRes.Delayed[0].Run()
	if len(expRes.ExpiredBullets) != 1 || expRes.ExpiredBullets[0] != 777 {
		t.Fatalf("expected ExpiredBullets [777], got %+v", expRes.ExpiredBullets)
	}
}

func TestSupermanPassiveStatsAndBurnDot(t *testing.T) {
	bs := NewBattleState(180000)
	now := int64(10000)
	bs.AddMember(101, 4436, 1, 10000053, 500, 500)
	bs.AddMember(201, 3000, 2, 10000001, 600, 500)
	bs.AddMember(202, 3000, 2, 10000001, 700, 500)
	bs.AddMember(203, 3000, 2, 10000001, 1200, 500) // outside 408px

	// Apply Superman passive aura (328131) and drive Superman OnTick so 2 nearby enemies grant +10% Atk, +30% Arm/EDef
	bs.ApplyBuff(BuffEvent{TargetID: 101, TemplateID: smPassiveAura, InstID: smPassiveAura}, 101, now)
	beh := NewTankBehavior(10000053)
	ctx := newSupermanTestCtx()
	ctx.ActorID = 101
	ctx.Actors = []ActorPosSnapshot{
		{ID: 101, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 201, Camp: 2, X: 600, Y: 500, Alive: true},
		{ID: 202, Camp: 2, X: 700, Y: 500, Alive: true},
		{ID: 203, Camp: 2, X: 1200, Y: 500, Alive: true},
	}
	beh.OnSpawn(ctx)
	auraRes := beh.OnTick(ctx, now+1000)
	for _, bf := range auraRes.Buffs {
		bs.ApplyBuff(bf, 101, now+1000)
	}

	smState := bs.States[101]
	atkPct := AttrBonusLocked(smState, now+1000, AttrPhysAtk, AttrAllAtk)
	armPct := AttrBonusLocked(smState, now+1000, AttrPhysArmor, AttrAllArmor)
	edefPct := AttrBonusLocked(smState, now+1000, AttrEnergyArmor, AttrAllArmor)
	if math.Abs(atkPct-0.10) > 0.001 {
		t.Fatalf("expected +10%% PhysAtk bonus for 2 nearby enemies, got %.4f", atkPct)
	}
	if math.Abs(armPct-0.30) > 0.001 || math.Abs(edefPct-0.30) > 0.001 {
		t.Fatalf("expected +30%% Armor/EDef for 2 nearby enemies, got arm=%.4f edef=%.4f", armPct, edefPct)
	}

	// Apply R Burn 328402 on enemy 201 and advance 3 ticks (1s each, 15% PhysAtk Physical DoT)
	hpBefore := bs.States[201].HP
	bs.ApplyBuff(BuffEvent{TargetID: 201, TemplateID: smBuffRBurn, InstID: smBuffRBurn}, 101, now+1000)
	ticks := 0
	for sec := int64(2); sec <= 4; sec++ {
		tr := bs.TickAt(now+sec*1000, nil)
		for _, hc := range tr.HpChanges {
			if hc.ObjID == 201 {
				ticks++
			}
		}
	}
	hpAfter := bs.States[201].HP
	if ticks != 3 || hpAfter >= hpBefore {
		t.Fatalf("expected 3 physical burn ticks reducing HP from %d, got ticks=%d hpAfter=%d", hpBefore, ticks, hpAfter)
	}
}
