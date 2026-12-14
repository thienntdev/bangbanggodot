package game

import (
	"math"
	"testing"
	"time"
)

func newAssassinTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1025,
		TankID:  10000048,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000048),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 2002, Camp: 2, X: 650, Y: 500, HP: 3000, MaxHP: 4000, Alive: true},
		},
	}
}

func TestAssassinRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000048)
	if _, ok := beh.(*AssassinBehavior); !ok {
		t.Fatalf("expected *AssassinBehavior for 10000048, got %T", beh)
	}
	cfg := GetTankConfig(10000048)
	if cfg == nil {
		t.Fatal("missing tank config for 10000048")
	}
	if cfg.Combat.Attack != 273 || cfg.Combat.Pierce != 49 || cfg.HP != 2175 {
		t.Fatalf("unexpected Assassin stats: %+v", cfg)
	}
}

func TestAssassinEStealthAmbushSpaceRecastRMarkAndKillReset(t *testing.T) {
	ctx := newAssassinTestCtx()
	beh := NewTankBehavior(10000048).(*AssassinBehavior)
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != len(asnPassiveBuffs) || len(spawn.Cooldowns) != 1 || spawn.Cooldowns[0].Count != 3 {
		t.Fatalf("unexpected OnSpawnResult: %+v", spawn)
	}

	// 1. E (322201): 12s stealth; OnTick activates isolated 322101 (+25% dmg)
	eRes := beh.OnUseSkill(ctx, 1, 0, 500, 500)
	if !eRes.BypassMPCost || len(eRes.Buffs) != len(asnStealthBuffs) {
		t.Fatalf("unexpected E stealth: %+v", eRes)
	}

	// Basic attack breaks stealth -> grants 1.5x ForceCrit, 322214 (25% DR buff), 1.25x isolated mult, MarkBuff 322404
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	hasAmbushDR := false
	for _, bf := range b.Buffs {
		if bf.TemplateID == 322214 && bf.DurationMS == 3000 {
			hasAmbushDR = true
		}
	}
	if !b.Fires[0].ForceCrit || b.Fires[0].CritMultiplier != 1.5 || b.DamageReducePct != 0 || !hasAmbushDR || math.Abs(b.Fires[0].DamageMult-1.25) > 0.01 {
		t.Fatalf("expected ForceCrit 1.5x, 322214 25%% DR buff (no double-dip), and 1.25x isolated mult on stealth reveal, got %+v", b)
	}

	// 2. Space1 (322301) roll -> 750ms stealth (no 322307 4x AS spam) -> end dash -> SlotSwap 322311 -> Recast Space2 (322311) dash+pierce
	sp1 := beh.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp1.Moves) != 1 || sp1.Moves[0].MoveType != 4 || len(sp1.SlotSwaps) != 1 || sp1.SlotSwaps[0].SkillID != asnSkillSpace2 {
		t.Fatalf("unexpected Space1 roll: %+v", sp1)
	}
	var has322303Dur uint32
	for _, bf := range sp1.Buffs {
		if bf.TemplateID == 322303 {
			has322303Dur = bf.DurationMS
		}
		if bf.TemplateID == 322307 {
			t.Fatalf("did not expect 322307 +300%% AS buff to be applied after Space1")
		}
	}
	if has322303Dur != 750 {
		t.Fatalf("expected 322303 stealth duration 750ms, got %d", has322303Dur)
	}
	beh.mu.Lock()
	rollEnd := beh.dash.endAt
	beh.mu.Unlock()
	beh.OnTick(ctx, rollEnd)

	sp2 := beh.OnUseSkill(ctx, 2, 0, 650, 500)
	if !sp2.BypassCooldown || len(sp2.Moves) != 1 || sp2.Moves[0].MoveType != 3 {
		t.Fatalf("unexpected Space2 dash start: %+v", sp2)
	}
	// Contact 2002 at (650,500) during dash
	stabCtx := newAssassinTestCtx()
	stabCtx.PosX = 640
	beh.mu.Lock()
	stabEnd := beh.dash.endAt
	beh.mu.Unlock()
	stabHit := beh.OnTick(stabCtx, stabEnd)
	if len(stabHit.AreaHits) != 1 || math.Abs(stabHit.AreaHits[0].DamageMult-1.875) > 0.01 || len(stabHit.Moves) != 1 || stabHit.Moves[0].MoveType != 4 {
		t.Fatalf("expected Space2 contact hit 1.5*1.25=1.875x + 240px pierce MoveType 4, got %+v", stabHit)
	}
	beh.mu.Lock()
	pierceEnd := beh.dash.endAt
	beh.mu.Unlock()
	beh.OnTick(stabCtx, pierceEnd)

	// 3. R (322401): 100ms windup -> ThroughWalls piercing 1.25x*1.25 -> mark -> basic hit procs stun 322431 + 3s mark blast 20% missing HP
	rRes := beh.OnUseSkill(ctx, 10, 0, 900, 500)
	if rRes.Skills[0].Ready != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	beh.mu.Lock()
	rAt := beh.rCastAtMS
	beh.mu.Unlock()
	rFire := beh.OnTick(ctx, rAt)
	if len(rFire.Fires) != 1 || !rFire.Fires[0].Piercing || !rFire.Fires[0].ThroughWalls || math.Abs(rFire.Fires[0].DamageMult-1.5625) > 0.01 {
		t.Fatalf("unexpected R piercing ThroughWalls shot: %+v", rFire)
	}
	rHit := beh.OnBulletHit(ctx, asnSkillR, 2002)
	if len(rHit.Buffs) != len(asnRMarkBuffs) {
		t.Fatalf("expected R mark buffs, got %+v", rHit.Buffs)
	}
	procHit := beh.OnBulletHit(ctx, asnBasicNormal, 2002)
	if procHit.HealSelfFlat != int32(math.Round(1.5*273)) || len(procHit.Buffs) != 2 || procHit.Buffs[1].TemplateID != asnBuffRStun {
		t.Fatalf("expected HealSelfFlat=410 + stun 322431 on marked target basic hit, got %+v", procHit)
	}
	beh.mu.Lock()
	markEnd := beh.rMarks[2002].endAtMS
	beh.mu.Unlock()
	markBlast := beh.OnTick(ctx, markEnd)
	if len(markBlast.AreaHits) != 1 || markBlast.AreaHits[0].School != "true" || math.Abs(markBlast.AreaHits[0].ExtraTrueMissingPct-0.25) > 0.01 {
		t.Fatalf("expected 3s R mark expiry to deal 20%%*1.25=25%% missing HP true dmg, got %+v", markBlast)
	}

	// 4. OnKill resets E & R cooldowns + grants 322113 (+200% speed)
	kRes := beh.OnKill(ctx, 2002)
	if len(kRes.Cooldowns) != 2 || kRes.Cooldowns[0].CooldownMS != 0 || kRes.Cooldowns[1].CooldownMS != 0 || kRes.Buffs[0].TemplateID != asnBuffKillSpd {
		t.Fatalf("expected E/R reset + speed buff on kill, got %+v", kRes)
	}

	// 5. Space charge restore while 322311 recast window active does NOT emit 1572 322301; expiry reverts to 322301 with updated Count
	beh2 := NewTankBehavior(10000048).(*AssassinBehavior)
	beh2.OnSpawn(ctx)
	_ = beh2.OnUseSkill(ctx, 2, 0, 500, 400)
	now := time.Now().UnixMilli()
	beh2.mu.Lock()
	beh2.recastEndMS = now + 3000
	beh2.spaceNextChargeMS = now + 500
	beh2.mu.Unlock()
	midTick := beh2.OnTick(ctx, now+600)
	for _, cd := range midTick.Cooldowns {
		if cd.SlotNo == 2 && cd.SkillID == asnSkillSpace1 {
			t.Fatalf("expected Space recharge during open 322311 recast NOT to emit 1572 322301, got %+v", midTick.Cooldowns)
		}
	}
	if beh2.spaceCount != 3 {
		t.Fatalf("expected spaceCount=3 after recharge, got %d", beh2.spaceCount)
	}
	expTick := beh2.OnTick(ctx, now+3100)
	if len(expTick.SlotSwaps) != 1 || expTick.SlotSwaps[0].SkillID != asnSkillSpace1 || expTick.SlotSwaps[0].Count != 3 {
		t.Fatalf("expected recast expiry SlotSwap -> 322301 with Count=3, got %+v", expTick.SlotSwaps)
	}
}

func TestAssassinSpaceSlot0HiddenBladeNearestNPCSweepAndQueuedStab(t *testing.T) {
	// 1. After Space1, Slot 0 must NOT fire 322100 bullet spam when no target is in 300px;
	// when multiple enemies are in 300px, Slot 0 picks strictly nearest target (ignoring cursor/low HP).
	beh := NewTankBehavior(10000048).(*AssassinBehavior)
	ctx := newAssassinTestCtx()
	ctx.Actors = []ActorPosSnapshot{
		{ID: 2002, Camp: 2, X: 650, Y: 500, HP: 3000, MaxHP: 4000, Alive: true},
		{ID: 2003, Camp: 2, X: 750, Y: 500, HP: 100, MaxHP: 4000, Alive: true},
		{ID: 2004, Camp: 2, X: 820, Y: 500, HP: 50, MaxHP: 4000, Alive: true}, // >300px outside red ring
	}
	beh.OnSpawnResult(ctx)
	_ = beh.OnUseSkill(ctx, 2, 0, 700, 500)
	beh.mu.Lock()
	rollEnd := beh.dash.endAt
	beh.mu.Unlock()
	beh.OnTick(ctx, rollEnd)

	outCtx := newAssassinTestCtx()
	outCtx.Actors = []ActorPosSnapshot{{ID: 2004, Camp: 2, X: 850, Y: 500, HP: 500, MaxHP: 4000, Alive: true}}
	noTargetRes := beh.OnUseSkill(outCtx, 0, 0, 850, 500)
	if noTargetRes.HasEffects() {
		t.Fatalf("expected Slot 0 during armed Space2 with no target in 300px NOT to fire bullets, got %+v", noTargetRes)
	}

	// Slot 0 with SlotOnCD=true still activates Hidden Blade via BypassCooldown on nearest 2002 (150px < 250px).
	ctx.SlotOnCD = true
	stabStart := beh.OnUseSkill(ctx, 0, 2003, 750, 500)
	if !stabStart.BypassCooldown || len(stabStart.Fires) != 0 {
		t.Fatalf("expected Slot 0 armed attack to execute Hidden Blade with BypassCooldown and 0 bullets, got %+v", stabStart)
	}
	if len(stabStart.Skills) != 1 || stabStart.Skills[0].Template != asnSkillSpace2 || stabStart.Skills[0].TargetID != 2002 {
		t.Fatalf("expected Slot 0 Hidden Blade to pick strictly nearest 2002 (not low-HP/cursor 2003), got %+v", stabStart.Skills)
	}
	if len(stabStart.Moves) != 1 || stabStart.Moves[0].MoveType != 3 || stabStart.Moves[0].DestX != 650 {
		t.Fatalf("expected MoveType 3 dash to nearest 2002 at X=650, got %+v", stabStart.Moves)
	}
	if len(stabStart.Cooldowns) != 1 || stabStart.Cooldowns[0].SlotNo != 0 || stabStart.Cooldowns[0].CooldownMS == 0 {
		t.Fatalf("expected Slot 0 cooldown to be set after Hidden Blade, got %+v", stabStart.Cooldowns)
	}
	removed := map[uint32]bool{}
	for _, bf := range stabStart.Buffs {
		if bf.Remove {
			removed[bf.TemplateID] = true
		}
	}
	if !removed[asnBuffRecast] || !removed[322303] || !removed[322311] {
		t.Fatalf("expected Hidden Blade start to remove 322302/322303/322311, got %+v", stabStart.Buffs)
	}

	// 2. Combat NPC targeting (skips structure turrets, crates, and overlapped dist==0 targets) + sweep hit along slash
	behNPC := NewTankBehavior(10000048).(*AssassinBehavior)
	npcCtx := newAssassinTestCtx()
	npcCtx.Actors = []ActorPosSnapshot{{ID: 2009, Camp: 2, X: 500, Y: 500, HP: 3000, MaxHP: 3000, Alive: true}} // exact overlap dist=0
	npcCtx.NPCs = []ActorPosSnapshot{
		{ID: 9001, Camp: 2, X: 560, Y: 500, HP: 500, MaxHP: 500, Alive: true, IsStructure: true, IsCombatTarget: false},
		{ID: 9002, Camp: 2, X: 590, Y: 500, HP: 3000, MaxHP: 3000, Alive: true, IsStructure: true, IsCombatTarget: true},
		{ID: 9003, Camp: 2, X: 720, Y: 500, HP: 3000, MaxHP: 3000, Alive: true, IsStructure: false, IsCombatTarget: true},
	}
	npcCtx.IsTargetAlive = func(id uint32) bool {
		// Reproduces BattleState.IsAlive(id): returns false for NPCs, true only for living players
		return id == 2009
	}
	behNPC.OnSpawnResult(npcCtx)
	_ = behNPC.OnUseSkill(npcCtx, 2, 0, 500, 400)
	behNPC.mu.Lock()
	npcRollEnd := behNPC.dash.endAt
	behNPC.mu.Unlock()
	behNPC.OnTick(npcCtx, npcRollEnd)
	npcStab := behNPC.OnUseSkill(npcCtx, 0, 0, 590, 500)
	if len(npcStab.Skills) != 1 || npcStab.Skills[0].TargetID != 9003 {
		t.Fatalf("expected Hidden Blade to skip structure/crate/overlap and pick nearest combat NPC 9003 even when IsTargetAlive returns false for NPCs, got %+v", npcStab.Skills)
	}
	npcSweepCtx := newAssassinTestCtx()
	npcSweepCtx.Actors = npcCtx.Actors
	npcSweepCtx.NPCs = npcCtx.NPCs
	npcSweepCtx.IsTargetAlive = npcCtx.IsTargetAlive
	npcSweepCtx.PosX = 660
	behNPC.mu.Lock()
	npcT1 := behNPC.dash.startAt + 50
	behNPC.mu.Unlock()
	npcStep := behNPC.OnTick(npcSweepCtx, npcT1)
	hit9003 := false
	for _, ah := range npcStep.AreaHits {
		if ah.TargetID == 9003 && ah.Basic {
			hit9003 = true
		}
	}
	if !hit9003 {
		t.Fatalf("expected sweep against combat NPC 9003 to hit when IsTargetAlive only tracks players, got %+v", npcStep.AreaHits)
	}

	// 3. Queued Slot 0 during roll -> fires Hidden Blade right after roll finishes -> E stealth ForceCrit 1.5x -> hits nearest 2002, then 2010 and behind-target 2011 along slash without overshooting backward
	behQ := NewTankBehavior(10000048).(*AssassinBehavior)
	qCtx := newAssassinTestCtx()
	qCtx.Actors = []ActorPosSnapshot{
		{ID: 2002, Camp: 2, X: 580, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
		{ID: 2010, Camp: 2, X: 660, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
		{ID: 2011, Camp: 2, X: 790, Y: 500, HP: 3000, MaxHP: 3000, Alive: true},
	}
	behQ.OnSpawnResult(qCtx)
	_ = behQ.OnUseSkill(qCtx, 1, 0, 500, 500) // E stealth
	_ = behQ.OnUseSkill(qCtx, 2, 0, 500, 400) // Space1 roll
	if resMidRoll := behQ.OnUseSkill(qCtx, 0, 0, 580, 500); resMidRoll.HasEffects() {
		t.Fatalf("expected Slot 0 tap mid-roll to buffer cleanly without firing bullet, got %+v", resMidRoll)
	}
	behQ.mu.Lock()
	qRollEnd := behQ.dash.endAt
	behQ.mu.Unlock()
	autoStab := behQ.OnTick(qCtx, qRollEnd)
	if len(autoStab.Skills) != 1 || autoStab.Skills[0].Template != asnSkillSpace2 || autoStab.Skills[0].TargetID != 2002 {
		t.Fatalf("expected buffered Slot 0 tap to launch Hidden Blade on roll completion, got %+v", autoStab)
	}
	hasQDR := false
	for _, bf := range autoStab.Buffs {
		if bf.TemplateID == 322214 && bf.DurationMS == 3000 {
			hasQDR = true
		}
	}
	if autoStab.DamageReducePct != 0 || !hasQDR {
		t.Fatalf("expected Hidden Blade breaking E stealth to grant 322214 25%% DR buff without double-dip, got %+v", autoStab)
	}

	// Sweep (500,500) -> (660,500) (past nearest 2002 at 580!): must hit 2002 & 2010 with ForceCrit 1.5x,
	// and continue pierce forward to X=900 (NOT reverse back toward X=580!).
	step1Ctx := newAssassinTestCtx()
	step1Ctx.Actors = qCtx.Actors
	step1Ctx.PosX = 660
	behQ.mu.Lock()
	t1 := behQ.dash.startAt + 50
	behQ.mu.Unlock()
	step1 := behQ.OnTick(step1Ctx, t1)
	if len(step1.AreaHits) != 2 || !step1.AreaHits[0].ForceCrit || step1.AreaHits[0].CritMultiplier != 1.5 {
		t.Fatalf("expected sweep 500->660 to hit 2002 and 2010 with ForceCrit 1.5x, got %+v", step1.AreaHits)
	}
	if len(step1.Moves) != 1 || step1.Moves[0].MoveType != 4 || step1.Moves[0].DestX != 900 {
		t.Fatalf("expected pierce forward past target to X=900 (no backward reversal), got %+v", step1.Moves)
	}

	// Sweep pierce (660,500) -> (900,500): must hit 2011 behind target ONCE, and not re-hit 2002/2010!
	step2Ctx := newAssassinTestCtx()
	step2Ctx.Actors = qCtx.Actors
	step2Ctx.PosX = 900
	behQ.mu.Lock()
	t2 := behQ.dash.endAt
	behQ.mu.Unlock()
	step2 := behQ.OnTick(step2Ctx, t2)
	if len(step2.AreaHits) != 1 || step2.AreaHits[0].TargetID != 2011 {
		t.Fatalf("expected pierce sweep 660->900 to hit 2011 behind target once, got %+v", step2.AreaHits)
	}
}
