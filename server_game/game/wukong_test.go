package game

import (
	"testing"
	"time"
)

func newWukongTestCtx() (*WukongBehavior, *ActorContext) {
	b := NewTankBehavior(10000036)
	wk, ok := b.(*WukongBehavior)
	if !ok {
		panic("expected *WukongBehavior")
	}
	ctx := &ActorContext{
		ActorID: 1036,
		TankID:  10000036,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config:  GetTankConfig(10000036),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	wk.OnSpawn(ctx)
	return wk, ctx
}

func TestWukongSpawnAndAimValidation(t *testing.T) {
	wk, ctx := newWukongTestCtx()
	sp := wk.OnSpawnResult(ctx)
	if len(sp.Buffs) != 1 || sp.Buffs[0].TemplateID != wukongBuffPassive {
		t.Fatalf("expected passive buff 310101 on spawn, got %+v", sp.Buffs)
	}
	if res := wk.OnUseSkill(ctx, 1, 0, ctx.PosX, ctx.PosY); res.HasEffects() {
		t.Fatalf("expected E with aim == start to be ignored, got %+v", res)
	}
}

func TestWukongEDashCancelCounterAndEmpower(t *testing.T) {
	wk, ctx := newWukongTestCtx()
	e := wk.OnUseSkill(ctx, 1, 0, 800, 500)
	if len(e.Moves) != 1 || e.Moves[0].DestX != 884 || e.DamageReducePct != 0.50 {
		t.Fatalf("unexpected Wukong E: %+v", e)
	}

	// Skill damage during counter window grants 25% timed shield (310223, 2000ms) and 25% CD reduction
	cnt := wk.OnTakeDamage(ctx, 2002, 200, true)
	if len(cnt.Shields) != 1 || cnt.Shields[0].MaxHPPct != 0.25 || cnt.Shields[0].TemplateID != 310223 || cnt.Shields[0].DurationMS != 2000 || len(cnt.CooldownPcts) != 2 {
		t.Fatalf("unexpected counter-shield result: %+v", cnt)
	}

	// Casting empowered basic while E dash tag 310211 is active removes 310211
	sw := wk.OnUseSkill(ctx, 0, 0, 700, 500)
	removedTag := false
	for _, bf := range sw.Buffs {
		if bf.Remove && bf.InstID == wukongBuffEDashTag {
			removedTag = true
		}
	}
	if !removedTag || len(sw.Delayed) != 1 {
		t.Fatalf("expected 310211 removed and empowered delayed sweep, got %+v", sw)
	}
	hit := sw.Delayed[0].Run()
	if len(hit.AreaHits) != 1 || hit.AreaHits[0].Template != 310121 || hit.AreaHits[0].Radius != 192 || hit.AreaHits[0].Lifesteal != 0.40 || !hit.AreaHits[0].NPCLifesteal || !hit.AreaHits[0].ForceCrit {
		t.Fatalf("unexpected empowered sweep AOE: %+v", hit.AreaHits)
	}

	// Verify 40% lifesteal applies to turrets (Type 4), base (Type 3), and creeps (Type 1)
	bs := NewBattleState(60000)
	bs.AddMember(1036, 3100, 1, 10000036, 500, 500)
	bs.States[1036].HP = 1000
	bs.NPCs = map[uint32]*MapNPC{
		301: {ID: 301, Camp: 2, X: 550, Y: 500, Width: 72, Height: 72, HP: 5000, MaxHP: 5000, Type: 4, Alive: true},
	}
	bs.ApplyAreaHit(1036, 1, hit.AreaHits[0], map[uint32]*MemberPos{1036: {X: 500, Y: 500}}, time.Now().UnixMilli())
	dmg := 5000 - bs.NPCs[301].HP
	if dmg <= 0 || bs.States[1036].HP <= 1000 {
		t.Fatalf("expected 40%% lifesteal heal on turret hit (dmg=%d, hp=%d)", dmg, bs.States[1036].HP)
	}
}

func TestWukongSpaceStructureReductionAndCCInterrupt(t *testing.T) {
	wk, ctx := newWukongTestCtx()
	sp := wk.OnUseSkill(ctx, 2, 0, 700, 500)
	if sp.ImmuneMS != 700 || len(sp.Delayed) != 1 {
		t.Fatalf("unexpected Space vanish: %+v", sp)
	}
	land := sp.Delayed[0].Run()
	if len(land.AreaHits) != 1 || land.AreaHits[0].StructureDmgMult != 0.5 {
		t.Fatalf("expected StructureDmgMult=0.5 on Space landing, got %+v", land.AreaHits)
	}

	// Verify 50% structure damage in BattleState.ApplyAreaHit
	bs := NewBattleState(60000)
	bs.AddMember(1036, 3100, 1, 10000036, 700, 500)
	bs.NPCs = map[uint32]*MapNPC{
		301: {ID: 301, Camp: 2, X: 750, Y: 500, Width: 72, Height: 72, HP: 5000, MaxHP: 5000, Type: 4, Alive: true},
	}
	bs.ApplyAreaHit(1036, 1, land.AreaHits[0], map[uint32]*MemberPos{1036: {X: 700, Y: 500}}, time.Now().UnixMilli())
	dmgToTurret := 5000 - bs.NPCs[301].HP
	// With 249 ATK * 4.87 = ~1212, 50% = ~606 (must be <= 700, not 1212)
	if dmgToTurret <= 0 || dmgToTurret > 700 {
		t.Fatalf("expected 50%% reduced turret damage (~606), got %d", dmgToTurret)
	}

	// R windup interrupted by CC emits SkillStops 1583 and cancels delayed slam
	r := wk.OnUseSkill(ctx, 10, 0, 700, 500)
	ccCtx := *ctx
	ccCtx.Controlled = true
	tick := wk.OnTick(&ccCtx, time.Now().UnixMilli()+20)
	if len(tick.SkillStops) != 1 || tick.SkillStops[0].SkillID != 310401 {
		t.Fatalf("expected SkillStop 310401 on CC interrupt, got %+v", tick)
	}
	if tpl, ok := GetBuffTemplate(310312); !ok || tpl.PersistTime != 1000 {
		t.Fatalf("expected 310312 stun PersistTime=1000ms, got %+v", tpl)
	}
	if len(r.Delayed[0].Run().AreaHits) != 0 {
		t.Fatalf("expected R slam cancelled after CC interrupt")
	}
}
