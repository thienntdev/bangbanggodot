package game

import (
	"testing"
	"time"
)

func TestTimeGoddessRegistrationAndSkills(t *testing.T) {
	beh := NewTankBehavior(10000113)
	if beh == nil {
		t.Fatalf("expected tank 10000113 to be registered")
	}
	tg, ok := beh.(*TimeGoddessBehavior)
	if !ok {
		t.Fatalf("expected *TimeGoddessBehavior, got %T", beh)
	}

	ctx := &ActorContext{
		ActorID: 1001,
		TankID:  10000113,
		Camp:    1,
		PosX:    200,
		PosY:    200,
		HP:      2500,
		MaxHP:   3000,
		MP:      100,
		HasMP:   true,
	}
	tg.OnSpawn(ctx)

	spawnRes := tg.OnSpawnResult(ctx)
	if spawnRes.MPGain != 100 {
		t.Fatalf("expected OnSpawnResult MPGain=100, got %d", spawnRes.MPGain)
	}

	// Basic attack: Speed 1440, ThroughWalls, SkipDirectDamage, MPGain=-20, Slot 0 CD
	res0 := tg.OnUseSkill(ctx, 0, 0, 920, 200)
	if res0.MPGain != -20 {
		t.Fatalf("expected basic attack MPGain=-20, got %d", res0.MPGain)
	}
	if len(res0.Cooldowns) != 1 || res0.Cooldowns[0].SlotNo != 0 || res0.Cooldowns[0].CooldownMS <= 0 {
		t.Fatalf("expected Slot 0 cooldown event, got %+v", res0.Cooldowns)
	}
	if len(res0.Fires) != 1 || res0.Fires[0].Template != tgBasicAttack || res0.Fires[0].Speed != 1440 || !res0.Fires[0].ThroughWalls || !res0.Fires[0].Basic || !res0.Fires[0].SkipDirectDamage || !res0.Fires[0].ExplodeOnExpire {
		t.Fatalf("unexpected basic fire event: %+v", res0.Fires)
	}

	// SlotOnCD guard must return empty ActionResult without mutating state
	ctxOnCD := *ctx
	ctxOnCD.SlotOnCD = true
	if resCD := tg.OnUseSkill(&ctxOnCD, 0, 0, 920, 200); resCD.HasEffects() {
		t.Fatalf("expected empty ActionResult when SlotOnCD is true, got %+v", resCD)
	}

	// Impact at max range (>=720px) => IgnoreArmor=true, AllyHealMult=1.0, Radius=144
	hitCtx := *ctx
	hitCtx.TargetX = 920
	hitCtx.TargetY = 200
	hitRes := tg.OnBulletHit(&hitCtx, tgBasicAttack, 2002)
	if len(hitRes.AreaHits) != 1 {
		t.Fatalf("expected 1 AreaHit on basic impact, got %d", len(hitRes.AreaHits))
	}
	ah := hitRes.AreaHits[0]
	if ah.Radius != 144 || !ah.ExactCenter || ah.AllyHealMult != 1.0 || !ah.IgnoreArmor || ah.DamageMult != 1.0 {
		t.Fatalf("unexpected basic AreaHit: %+v", ah)
	}

	// Last 20 MP triggers reload buff 389121
	ctxLow := *ctx
	ctxLow.MP = 20
	resReload := tg.OnUseSkill(&ctxLow, 0, 0, 500, 200)
	if len(resReload.Buffs) != 1 || resReload.Buffs[0].TemplateID != tgBuffReload || resReload.Buffs[0].DurationMS != 1000 {
		t.Fatalf("expected reload buff 389121 (1000ms), got %+v", resReload.Buffs)
	}
	// Reload completes in OnTick after 1000ms
	ctxAfter := *ctx
	ctxAfter.MP = 0
	tickReload := tg.OnTick(&ctxAfter, time.Now().UnixMilli()+1500)
	if tickReload.MPGain != 100 {
		t.Fatalf("expected reload OnTick MPGain=100, got %d", tickReload.MPGain)
	}

	// E skill: Speed 800, CD 8000, DamageMult 1.75
	resE := tg.OnUseSkill(ctx, 1, 0, 920, 200)
	if len(resE.Fires) != 1 || resE.Fires[0].Speed != 800 || resE.Fires[0].DamageMult != 1.75 {
		t.Fatalf("unexpected E fire: %+v", resE.Fires)
	}
	hitE := tg.OnBulletHit(ctx, tgSkillE, 2002)
	if len(hitE.Buffs) != 2 || hitE.Buffs[0].TemplateID != tgBuffESleep || hitE.Buffs[1].TemplateID != tgBuffEDeb {
		t.Fatalf("expected E hit buffs 389202+389203, got %+v", hitE.Buffs)
	}

	// R skill: spawns registered guardian NPC with 50% MaxHP and ticks 0.75 ally heal
	resR := tg.OnUseSkill(ctx, 10, 0, 400, 200)
	if len(resR.Objects) != 1 || !resR.Objects[0].RegisterNPC || resR.Objects[0].SpawnHP != 1500 || resR.Objects[0].LifeMS != 12000 {
		t.Fatalf("unexpected R guardian object: %+v", resR.Objects)
	}
	tickR := tg.OnTick(ctx, time.Now().UnixMilli()+1500)
	if len(tickR.AreaHits) != 1 || tickR.AreaHits[0].Radius != 300 || tickR.AreaHits[0].AllyHealMult != 0.75 || !tickR.AreaHits[0].NoDamage {
		t.Fatalf("expected R guardian heal AreaHit, got %+v", tickR.AreaHits)
	}
}

func TestTimeGoddessSpaceMultiAllyAndSleepWakeRealBattle(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(1001, 3000, 1, 10000113, 500, 500)
	bs.AddMember(1002, 2000, 1, 10000001, 600, 500)
	bs.AddMember(2001, 3000, 2, 10000002, 700, 500)
	bs.States[1001].BonusEnergyATK = 300
	now := time.Now().UnixMilli()

	// Sleep wake-on-damage test via BattleState
	bs.ApplyBuff(BuffEvent{TargetID: 2001, TemplateID: tgBuffESleep, Stacks: 1, DurationMS: 4000}, 1001, now)
	bs.ApplyBuff(BuffEvent{TargetID: 2001, TemplateID: tgBuffEDeb, Stacks: 1, DurationMS: 4000}, 1001, now)
	if !bs.IsStunned(2001, now+10) {
		t.Fatalf("expected sleeping enemy 2001 to be stunned")
	}
	res, _ := bs.ApplyAreaHit(1001, 1, AreaHitEvent{
		Shape:      "circle",
		StartX:     700,
		StartY:     500,
		DestX:      700,
		DestY:      500,
		Radius:     100,
		School:     "energy",
		DamageMult: 1.0,
	}, map[uint32]*MemberPos{
		1001: {X: 500, Y: 500},
		2001: {X: 700, Y: 500},
	}, now+100)
	if len(res.TakeDamages) == 0 || res.TakeDamages[0].Damage <= 0 {
		t.Fatalf("expected damage to sleeping enemy, got %+v", res.TakeDamages)
	}
	if bs.IsStunned(2001, now+110) {
		t.Fatalf("expected enemy 2001 to wake up after taking damage")
	}

	// Space multi-ally rewind test
	tg := &TimeGoddessBehavior{}
	ctx := &ActorContext{
		ActorID: 1001,
		TankID:  10000113,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		HP:      2200,
		MaxHP:   3000,
		MP:      40,
		HasMP:   true,
		Actors: []ActorPosSnapshot{
			{ID: 1001, TankID: 10000113, Camp: 1, X: 500, Y: 500, HP: 2200, Alive: true},
			{ID: 1002, TankID: 10000001, Camp: 1, X: 600, Y: 500, HP: 1400, Alive: true},
		},
	}
	tg.OnSpawn(ctx)
	spRes := tg.OnUseSkill(ctx, 2, 0, 550, 500)
	if spRes.MPGain != 60 || len(spRes.TargetMPs) != 1 || spRes.TargetMPs[0].TargetID != 1002 || spRes.TargetMPs[0].Delta != 100 {
		t.Fatalf("expected Space MP grants to self(+60) and ally(+100), got MPGain=%d TargetMPs=%+v", spRes.MPGain, spRes.TargetMPs)
	}
	if len(spRes.Delayed) != 1 || spRes.Delayed[0].RunEx == nil {
		t.Fatalf("expected Space delayed RunEx action")
	}
	rewindRes := spRes.Delayed[0].RunEx(&DelayedContext{
		Actors: ctx.Actors,
	})
	if rewindRes.SetSelfHP != 2200 || len(rewindRes.TargetSetHPs) != 1 || rewindRes.TargetSetHPs[0].TargetID != 1002 || rewindRes.TargetSetHPs[0].HP != 1400 {
		t.Fatalf("expected Space rewind SetSelfHP=2200 and ally HP=1400, got SetSelfHP=%d TargetSetHPs=%+v", rewindRes.SetSelfHP, rewindRes.TargetSetHPs)
	}
}
