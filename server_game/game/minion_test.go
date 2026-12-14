package game

import (
	"testing"
)

func newMinionTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 110,
		TankID:  10000060,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		HP:      2250,
		MaxHP:   2250,
		MP:      100,
		HasMP:   true,
		Config: &TankConfig{
			HP:         2250,
			MP:         100,
			MoveSpeed:  165,
			FireRateMS: 1000,
			Combat: CombatStats{
				Attack:    234,
				Armor:     180,
				Pierce:    30,
				EnergyAtk: 107,
				EnergyDef: 153,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestMinionRegistrationAndFullParity(t *testing.T) {
	b := NewTankBehavior(10000060)
	mn, ok := b.(*MinionBehavior)
	if !ok {
		t.Fatalf("expected *MinionBehavior, got %T", b)
	}
	var curNow int64 = 100000
	mn.nowFn = func() int64 { return curNow }

	ctx := newMinionTestCtx()
	b.OnSpawn(ctx)

	// OnSpawnResult syncs slot 1 E max 3 charges without applying temporary buff 335101
	spawnRes := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if len(spawnRes.Buffs) != 0 {
		t.Fatalf("expected no initial buffs from OnSpawnResult (335101 is pickup shield, not aura), got %+v", spawnRes.Buffs)
	}
	if len(spawnRes.Cooldowns) != 1 || spawnRes.Cooldowns[0].SlotNo != 1 || !spawnRes.Cooldowns[0].HasCount || spawnRes.Cooldowns[0].Count != 3 || !spawnRes.Cooldowns[0].ExactCooldown {
		t.Fatalf("unexpected OnSpawnResult E cooldown: %+v", spawnRes.Cooldowns)
	}

	// Slot 0 Basic Banana: rejects self-pos, scales short click to full 480px range, carries MarkBuff 335311 (+25%)
	if badBasic := b.OnUseSkill(ctx, 0, 0, 500, 500); len(badBasic.Fires) != 0 {
		t.Fatalf("expected basic attack at self-pos rejected")
	}
	basic := b.OnUseSkill(ctx, 0, 0, 700, 500)
	if len(basic.Fires) != 1 {
		t.Fatalf("expected 1 basic banana fire, got %+v", basic.Fires)
	}
	bf := basic.Fires[0]
	if bf.Template != mnBasicBanana || bf.DestX != 980 || bf.DestY != 500 || bf.Speed != 565 || bf.LifeMS != 850 || bf.School != "physical" || !bf.Basic || bf.MarkBuff != mnBuffDevBanana || !bf.MarkRequireCaster || bf.MarkBonusMult != 1.25 {
		t.Fatalf("unexpected basic banana fire params: %+v", bf)
	}
	if len(basic.Cooldowns) != 1 || basic.Cooldowns[0].SlotNo != 0 || !basic.Cooldowns[0].ExactCooldown || basic.Cooldowns[0].CooldownMS != BasicFireCooldownMS(ctx) {
		t.Fatalf("unexpected basic banana cooldown: %+v", basic.Cooldowns)
	}

	// Slot 1 E validation: rejects out-of-range, out-of-bounds, walls, DynamicWater, and MP < 30 BEFORE spending charge
	ctxWall := newMinionTestCtx()
	ctxWall.Walls = []WallRect{{Left: 650, Top: 450, Right: 750, Bottom: 550}}
	if res := b.OnUseSkill(ctxWall, 1, 0, 700, 500); len(res.Objects) != 0 {
		t.Fatalf("expected E inside static wall rejected")
	}
	ctxWater := newMinionTestCtx()
	ctxWater.DynamicWater = []WallRect{{Left: 650, Top: 450, Right: 750, Bottom: 550}}
	if res := b.OnUseSkill(ctxWater, 1, 0, 700, 500); len(res.Objects) != 0 {
		t.Fatalf("expected E inside DynamicWater rejected")
	}
	if res := b.OnUseSkill(ctx, 1, 0, 1100, 500); len(res.Objects) != 0 {
		t.Fatalf("expected E out-of-range (>480px) rejected")
	}
	if res := b.OnUseSkill(ctx, 1, 0, 2100, 500); len(res.Objects) != 0 {
		t.Fatalf("expected E out-of-bounds rejected")
	}
	ctxLowMP := newMinionTestCtx()
	ctxLowMP.MP = 20
	if res := b.OnUseSkill(ctxLowMP, 1, 0, 700, 500); len(res.Objects) != 0 {
		t.Fatalf("expected E with MP < 30 rejected without consuming charges")
	}

	// Slot 1 E valid 3 charges (garage/XML override): 100% MaxHP, 5%/s decay, 1000ms exact gap, 335221 InitBuff
	ctx.CDRPct = 0.25 // 6000 * 0.75 = 4500ms charge time
	e1 := b.OnUseSkill(ctx, 1, 0, 700, 500)
	if len(e1.Objects) != 1 || e1.Objects[0].Template != mnObjTurret || !e1.Objects[0].RegisterNPC || e1.Objects[0].SpawnHP != 2250 || e1.Objects[0].SpawnMaxHP != 2250 || e1.Objects[0].SpawnArmor != 180 || e1.Objects[0].SpawnEnergyArmor != 153 || e1.Objects[0].SpawnDecayPct != 0.05 || !e1.Objects[0].SkipAutoRemove {
		t.Fatalf("unexpected E1 turret object: %+v", e1.Objects)
	}
	if len(e1.Objects[0].InitBuffs) != 1 || e1.Objects[0].InitBuffs[0] != mnBuffTurretDecay {
		t.Fatalf("expected E1 turret InitBuff 335221, got %+v", e1.Objects[0].InitBuffs)
	}
	if len(e1.Cooldowns) != 1 || e1.Cooldowns[0].CooldownMS != 1000 || !e1.Cooldowns[0].ExactCooldown || e1.Cooldowns[0].Count != 2 {
		t.Fatalf("unexpected E1 cooldown: %+v", e1.Cooldowns)
	}
	if e1.BypassMPCost {
		t.Fatalf("expected E1 NOT to set BypassMPCost so 30 MP is consumed")
	}
	// Fake objID assignment via OnSpawned callback for 1st turret
	e1.Objects[0].OnSpawned(5<<26 | 1)

	e2 := b.OnUseSkill(ctx, 1, 0, 750, 500)
	if len(e2.Objects) != 1 || e2.Cooldowns[0].Count != 1 {
		t.Fatalf("expected E2 second charge (Count=1), got %+v", e2.Cooldowns)
	}
	e2.Objects[0].OnSpawned(5<<26 | 2)

	e3 := b.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e3.Objects) != 1 || e3.Cooldowns[0].Count != 0 || e3.Cooldowns[0].CooldownMS != 4500 {
		t.Fatalf("expected E3 third charge leaving Count=0 and 4500ms CDR charge wait, got %+v", e3.Cooldowns)
	}
	e3.Objects[0].OnSpawned(5<<26 | 3)

	if e4 := b.OnUseSkill(ctx, 1, 0, 820, 500); len(e4.Objects) != 0 {
		t.Fatalf("expected 4th E cast rejected at 0 charges")
	}

	// Turret LOS & firing: blocked behind wall vs hits clear enemy + drops 335101 on early turret death
	curNow += 1050
	ctx.Actors = []ActorPosSnapshot{
		{ID: 110, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 201, Camp: 2, X: 950, Y: 500, Alive: true},
	}
	ctx.Walls = []WallRect{{Left: 850, Top: 400, Right: 880, Bottom: 600}} // blocks all turrets (700, 750, 800) from hitting 950
	ctx.NPCs = []ActorPosSnapshot{
		{ID: 5<<26 | 1, Camp: 1, X: 700, Y: 500, Alive: true},
		{ID: 5<<26 | 2, Camp: 1, X: 750, Y: 500, Alive: true},
		{ID: 5<<26 | 3, Camp: 1, X: 800, Y: 500, Alive: true},
	}
	blockedTick := b.OnTick(ctx, curNow)
	if len(blockedTick.Fires) != 0 {
		t.Fatalf("expected all 3 turrets blocked by wall LOS, got %+v", blockedTick.Fires)
	}

	// Clear walls, kill turret #3 early, and move enemy inside range of remaining 2 turrets
	curNow += 1000
	ctx.Walls = nil
	ctx.NPCs[2].Alive = false // turret #3 died early
	tk := b.OnTick(ctx, curNow)
	if len(tk.Fires) != 2 {
		t.Fatalf("expected 2 turret shots from surviving turrets #1 & #2, got %+v", tk.Fires)
	}
	for _, rf := range tk.Fires {
		if rf.Template != mnBulletTurret || rf.TargetID != 201 || rf.Speed != 706 || rf.LifeMS != 850 || !rf.Basic || rf.DamageMult != 0.5 || rf.MarkBuff != mnBuffDevRocket || rf.MarkBonusMult != 1.25 || rf.MarkStackBuff != mnBuffTurretStack || rf.MarkStackPerStack != 0.025 {
			t.Fatalf("unexpected turret homing fire: %+v", rf)
		}
		bhRes := b.OnBulletHit(ctx, mnBulletTurret, 201)
		if len(bhRes.Buffs) != 1 || bhRes.Buffs[0].TemplateID != mnBuffTurretStack || bhRes.Buffs[0].DurationMS != 1500 || bhRes.Buffs[0].Stacks != 0 || !bhRes.Buffs[0].AllowNPCTarget {
			t.Fatalf("expected OnBulletHit to stack 335212 (1500ms, Stacks=0, AllowNPCTarget), got %+v", bhRes.Buffs)
		}
		npcCtx := newMinionTestCtx()
		npcCtx.NonTankTarget = true
		npcRes := b.OnBulletHit(npcCtx, mnBulletTurret, 5<<26|9)
		if len(npcRes.Buffs) != 1 || !npcRes.Buffs[0].AllowNPCTarget || npcRes.Buffs[0].TemplateID != mnBuffTurretStack {
			t.Fatalf("expected OnBulletHit to allow 335212 stack on NPC target, got %+v", npcRes.Buffs)
		}
	}

	// Skinned turrets 20008 & 20018 retain structure classification
	bsCheck := NewBattleState(100000)
	for _, tpl := range []uint32{20006, 20008, 20018} {
		npc := &MapNPC{ID: tpl, Template: tpl, Type: 5, Camp: 1, OwnerID: 110, PvpKind: "shadow", Alive: true, MaxHP: 2250, HP: 2250}
		if !bsCheck.isStructureNPCLocked(npc) || bsCheck.isSummonedTankNPCLocked(npc) || bsCheck.isMonsterNPCLocked(npc) {
			t.Fatalf("expected turret template %d to classify as structure only", tpl)
		}
	}
	if len(tk.Objects) != 1 || tk.Objects[0].Template != mnObjPart || tk.Objects[0].PosX != 800 {
		t.Fatalf("expected early death of turret #3 to drop 335101 at (800,500), got %+v", tk.Objects)
	}
}

func TestMinionSpaceRWindupDeathAndCooldownFreeze(t *testing.T) {
	mn := NewTankBehavior(10000060).(*MinionBehavior)
	var curNow int64 = 200000
	mn.nowFn = func() int64 { return curNow }

	ctx := newMinionTestCtx()
	mn.OnSpawn(ctx)

	// Space out of range/bounds rejected
	if bad := mn.OnUseSkill(ctx, 2, 0, 1200, 500); len(bad.Skills) != 0 {
		t.Fatalf("expected Space >600px rejected")
	}
	if bad := mn.OnUseSkill(ctx, 2, 0, -10, 500); len(bad.Skills) != 0 {
		t.Fatalf("expected Space out-of-bounds rejected")
	}

	sp := mn.OnUseSkill(ctx, 2, 0, 700, 500)
	if len(sp.Objects) != 2 || sp.Cooldowns[0].CooldownMS != 25000 {
		t.Fatalf("unexpected Space prepare: %+v", sp)
	}
	sp.Objects[0].OnSpawned(4<<26 | 1)
	sp.Objects[1].OnSpawned(4<<26 | 2)

	// Enemy #1 at 800,500 (dist 100 <= 240 inner); Enemy #2 at 950,500 (dist 250 in 240..264 ring); Minion at 500,500 (dist 200 <= 264)
	ctx.Actors = []ActorPosSnapshot{
		{ID: 110, Camp: 1, X: 500, Y: 500, Alive: true},
		{ID: 201, Camp: 2, X: 800, Y: 500, Alive: true},
		{ID: 202, Camp: 2, X: 950, Y: 500, Alive: true},
	}

	curNow += 1000
	spStart := mn.OnTick(ctx, curNow)
	if len(spStart.AreaHits) != 1 || spStart.AreaHits[0].DamageMult != 3.98 || spStart.AreaHits[0].StructureDmgMult != 0.50 || !spStart.AreaHits[0].ExactCenter || spStart.AreaHits[0].Radius != 240 {
		t.Fatalf("unexpected Space blast AreaHit: %+v", spStart.AreaHits)
	}
	if spStart.DamageReducePct != 0 || spStart.DamageReduceMS != 0 {
		t.Fatalf("expected no permanent DamageReducePct on Space blast (handled by 335315 buff)")
	}
	// Check device 20007 (1 HP non-registered NPC visual) + prep removal + buffs (335311/312 on 201, 335313/314 on 202, 335315 on 110)
	hasDev := false
	hasPrepRm := false
	for _, o := range spStart.Objects {
		if o.Template == mnObjDevice && o.ObjectKind == 5 && !o.RegisterNPC && o.SpawnHP == 1 {
			hasDev = true
			o.OnSpawned(5<<26 | 10)
		}
		if o.Remove && o.ObjectID == (4<<26|1) {
			hasPrepRm = true
		}
	}
	if !hasDev || !hasPrepRm {
		t.Fatalf("expected 20007 device visual & 335301 prep removal, got %+v", spStart.Objects)
	}
	buffHit := map[uint32]map[uint32]bool{}
	for _, bf := range spStart.Buffs {
		if buffHit[bf.TargetID] == nil {
			buffHit[bf.TargetID] = map[uint32]bool{}
		}
		buffHit[bf.TargetID][bf.TemplateID] = true
	}
	if !buffHit[201][mnBuffDevBanana] || !buffHit[201][mnBuffDevRocket] || buffHit[201][mnBuffDevSlow1] {
		t.Fatalf("unexpected buffs for inner enemy 201: %+v", buffHit[201])
	}
	if !buffHit[202][mnBuffDevSlow1] || !buffHit[202][mnBuffDevSlow2] || buffHit[202][mnBuffDevBanana] {
		t.Fatalf("unexpected buffs for ring enemy 202: %+v", buffHit[202])
	}
	if !buffHit[110][mnBuffDevDR] {
		t.Fatalf("expected 335315 DR buff for Minion inside 264px, got %+v", buffHit[110])
	}

	// Move Minion outside 264px (to 100,500 -> dist 600): 335315 stops refreshing
	curNow += 100
	ctx.PosX = 100
	ctx.Actors[0].X = 100
	spOut := mn.OnTick(ctx, curNow)
	for _, bf := range spOut.Buffs {
		if bf.TargetID == 110 && bf.TemplateID == mnBuffDevDR {
			t.Fatalf("expected 335315 NOT to refresh once Minion moves outside 264px")
		}
	}

	// Simulate Minion dying before device ends -> HasDeadTickWork=true still expires device & drops 335101
	if !mn.HasDeadTickWork(curNow) {
		t.Fatalf("expected HasDeadTickWork() == true while device active")
	}
	deadCtx := newMinionTestCtx()
	deadCtx.Killed = true
	mn.OnTakeDamage(deadCtx, 201, 3000, true)

	curNow += 2900 // at t+4000ms
	ctx.AttackerDead = true
	spEnd := mn.OnTick(ctx, curNow)
	if len(spEnd.Objects) < 3 {
		t.Fatalf("expected device 20007 removal, warn 335304 removal, and part 335101 drop even while dead, got %+v", spEnd.Objects)
	}
	var dropObj *ObjectEvent
	for i := range spEnd.Objects {
		if spEnd.Objects[i].Template == mnObjPart {
			dropObj = &spEnd.Objects[i]
		}
	}
	if dropObj == nil {
		t.Fatalf("expected 335101 drop at device expiry")
	}
	dropObj.OnSpawned(4<<26 | 99)

	// Respawn increments spawnGen -> old pre-death component CANNOT be picked up even when standing at (700, 500)!
	mn.OnSpawn(newMinionTestCtx())
	respCtx := newMinionTestCtx()
	respCtx.PosX, respCtx.PosY = 700, 500
	respCtx.Actors = []ActorPosSnapshot{{ID: 110, Camp: 1, X: 700, Y: 500, Alive: true}}
	curNow += 100
	noPick := mn.OnTick(respCtx, curNow)
	if noPick.MPGain != 0 || len(noPick.Shields) != 0 {
		t.Fatalf("expected respawned Minion NOT to pick up pre-death generation component")
	}

	// Cast R (slot 3 -> normalizes SlotNo 10), verify move-lock & CC interrupt (single CDR-scaled ExactCooldown break CD)
	respCtx.CDRPct = 0.50
	r1 := mn.OnUseSkill(respCtx, 3, 0, 900, 500)
	if len(r1.Cooldowns) != 1 || r1.Cooldowns[0].SlotNo != 10 || r1.Cooldowns[0].CooldownMS != 8000 || !mn.IsMoveLocked(curNow) {
		t.Fatalf("unexpected R windup: %+v moveLocked=%v", r1, mn.IsMoveLocked(curNow))
	}
	ctrl := mn.OnControl(respCtx, 201, mnBuffRFreeze)
	if len(ctrl.SkillStops) != 1 || ctrl.SkillStops[0].SkillID != mnSkillR || len(ctrl.Cooldowns) != 1 || ctrl.Cooldowns[0].SlotNo != 10 || ctrl.Cooldowns[0].CooldownMS != 1500 || !ctrl.Cooldowns[0].ExactCooldown || mn.IsMoveLocked(curNow) {
		t.Fatalf("expected R CC interrupt SkillStop + 1500ms ExactCooldown break CD + move unlock, got %+v", ctrl)
	}
	respCtx.CDRPct = 0
	// Delayed RunEx after interrupt is stale no-op
	if len(r1.Delayed) != 1 {
		t.Fatalf("expected R DelayedAction")
	}
	if stale := r1.Delayed[0].RunEx(&DelayedContext{PosX: 720, PosY: 500}); len(stale.AreaHits) != 0 {
		t.Fatalf("expected interrupted R DelayedAction to no-op")
	}

	// Valid R release reads live moved position
	r2 := mn.OnUseSkill(respCtx, 10, 0, 900, 500)
	rel := r2.Delayed[0].RunEx(&DelayedContext{PosX: 750, PosY: 520})
	if len(rel.AreaHits) != 1 || rel.AreaHits[0].StartX != 750 || rel.AreaHits[0].StartY != 520 || rel.AreaHits[0].Shape != "rect" || !rel.AreaHits[0].ExactCenter || rel.AreaHits[0].DamageMult != 1.99 || rel.AreaHits[0].HalfWidth != 48 || rel.AreaHits[0].Radius != 600 {
		t.Fatalf("expected R RunEx to fire 600x96 rect from live pos (750,520), got %+v", rel.AreaHits)
	}
	if len(rel.AreaHits[0].OnHitBuffs) != 1 || rel.AreaHits[0].OnHitBuffs[0] != mnBuffRFreeze {
		t.Fatalf("expected R freeze buff 335402 in OnHitBuffs, got %+v", rel.AreaHits[0].OnHitBuffs)
	}

	// Freeze / restore cooldowns preserves E charge count & remaining timers across NoelBox 329304
	eSpend := mn.OnUseSkill(respCtx, 1, 0, 750, 500)
	if len(eSpend.Objects) != 1 {
		t.Fatalf("expected E spend after respawn")
	}
	snap := mn.SnapshotCooldowns(curNow + 1000)
	curNow += 10000 // long stasis while frozen
	mn.OnTick(respCtx, curNow)
	restored := mn.RestoreCooldowns(snap, curNow)
	if len(restored) != 1 || restored[0].Count != 2 {
		t.Fatalf("expected Snapshot/RestoreCooldowns to freeze E charge timer across 10s stasis, got %+v", restored)
	}
}
