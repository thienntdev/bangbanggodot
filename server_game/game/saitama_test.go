package game

import (
	"math"
	"testing"
	"time"
)

func newSaitamaTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1002,
		TankID:  10000102,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000102),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSaitamaRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000102)
	if _, ok := beh.(*SaitamaBehavior); !ok {
		t.Fatalf("expected *SaitamaBehavior for 10000102, got %T", beh)
	}
	cfg := GetTankConfig(10000102)
	if cfg == nil {
		t.Fatal("missing tank config for 10000102")
	}
	if cfg.Combat.Attack != 205 || cfg.Combat.Pierce != 36 {
		t.Fatalf("unexpected Saitama stats: %+v", cfg.Combat)
	}
}

func TestSaitamaStacksAndSeriousMode(t *testing.T) {
	ctx := newSaitamaTestCtx()
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	// Taking 50% MaxHP damage (~1615 of 3229) grants 10 stacks -> enters serious mode
	dmgRes := beh.OnTakeDamage(ctx, 2002, 1620, false)
	if !beh.serious || beh.stacks != 10 {
		t.Fatalf("expected serious=true and stacks=10, got serious=%v stacks=%d", beh.serious, beh.stacks)
	}
	if len(dmgRes.Buffs) == 0 {
		t.Fatal("expected stack + serious buffs on reaching 10 stacks")
	}

	// During serious mode, basic hit grants +5 +10 = +15 MP
	hit := beh.OnBulletHit(ctx, saiBasicNormal, 2002)
	if hit.MPGain != 15 {
		t.Fatalf("expected +15 MP on basic hit in serious mode, got %d", hit.MPGain)
	}

	// Simulate 6 heal ticks (500ms each) -> serious mode ends
	beh.mu.Lock()
	base := beh.seriousHealMS
	beh.lastMPRegenMS = base
	beh.mu.Unlock()
	for i := 0; i < 6; i++ {
		tick := beh.OnTick(ctx, base+int64(i)*500)
		if tick.HealSelfMissingPct != 0.05 {
			t.Fatalf("expected 5%% missing HP heal on serious tick %d, got %f", i, tick.HealSelfMissingPct)
		}
	}
	if beh.serious || beh.stacks != 0 {
		t.Fatalf("expected serious mode to end after 6 ticks, got serious=%v stacks=%d", beh.serious, beh.stacks)
	}
}

func TestSaitamaEDashAndImpact(t *testing.T) {
	ctx := newSaitamaTestCtx()
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	res := beh.OnUseSkill(ctx, 1, saiSkillE, 900, 500)
	if len(res.Cooldowns) != 1 || res.Cooldowns[0].CooldownMS != 6000 {
		t.Fatalf("expected 6000ms CD on E, got %+v", res.Cooldowns)
	}
	if len(res.Delayed) != 1 || res.Delayed[0].DelayMS != 100 {
		t.Fatalf("expected 100ms windup delay on E, got %+v", res.Delayed)
	}

	dash := res.Delayed[0].Run()
	if len(dash.Moves) != 1 || dash.Moves[0].DestX != 980 || dash.Moves[0].Speed != 960 {
		t.Fatalf("expected 480px dash to (980,500) at speed 960, got %+v", dash.Moves)
	}
	if len(dash.Delayed) != 1 {
		t.Fatalf("expected impact delayed action, got %d", len(dash.Delayed))
	}

	impact := dash.Delayed[0].Run()
	if len(impact.AreaHits) != 1 || impact.AreaHits[0].Radius != 144 || impact.AreaHits[0].DamageMult != 2.25 || impact.AreaHits[0].School != "physical" {
		t.Fatalf("unexpected E impact AOE: %+v", impact.AreaHits)
	}
}

func TestSaitamaSpaceChargeWallAndR(t *testing.T) {
	ctx := newSaitamaTestCtx()
	ctx.Walls = []WallRect{{Left: 700, Top: 400, Right: 800, Bottom: 600}}
	beh := NewTankBehavior(10000102).(*SaitamaBehavior)
	beh.OnSpawn(ctx)

	// Start Space charge
	start := beh.OnUseSkill(ctx, 2, saiSkillSpace, 800, 500)
	if start.DamageReducePct != 0.5 || len(start.SlotSwaps) != 1 || start.SlotSwaps[0].SkillID != saiSkillSpaceRel {
		t.Fatalf("unexpected Space charge start: %+v", start)
	}

	// Release at 1500ms -> fraction=0.5, radius=420, dmgMult=1.58*1.5, ClearDamageReduce & WallSlamMissingPct=0.5
	beh.mu.Lock()
	beh.chargeStartMS = time.Now().UnixMilli() - 1500
	beh.mu.Unlock()
	rel := beh.OnUseSkill(ctx, 2, saiSkillSpaceRel, 800, 500)
	if !rel.BypassCooldown || !rel.BypassMPCost || !rel.ClearDamageReduce {
		t.Fatalf("expected BypassCooldown, BypassMPCost & ClearDamageReduce on Space release")
	}
	if len(rel.AreaHits) != 1 || math.Abs(rel.AreaHits[0].Radius-420) > 5 || math.Abs(rel.AreaHits[0].DamageMult-1.58*1.5) > 0.05 {
		t.Fatalf("unexpected Space release AOE: %+v", rel.AreaHits)
	}
	if rel.AreaHits[0].WallSlamMissingPct != 0.5 || rel.AreaHits[0].WallSlamBuff != saiBuffWallStun {
		t.Fatalf("expected WallSlamMissingPct=0.5 and WallSlamBuff=%d, got %+v", saiBuffWallStun, rel.AreaHits[0])
	}

	// Skill R: 300ms windup -> 60deg cone 360px 1.75x physical, hitting 2 targets adds 2 stacks
	rRes := beh.OnUseSkill(ctx, 10, saiSkillR, 800, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 8000 || len(rRes.Delayed) != 1 || rRes.Delayed[0].DelayMS != 300 {
		t.Fatalf("unexpected R windup: %+v", rRes)
	}
	rHit := rRes.Delayed[0].Run()
	if len(rHit.AreaHits) != 1 || rHit.AreaHits[0].Radius != 360 || rHit.AreaHits[0].DamageMult != 1.75 || !rHit.AreaHits[0].PushTargets || rHit.AreaHits[0].OnAreaHit == nil {
		t.Fatalf("unexpected R cone hit: %+v", rHit.AreaHits)
	}
	rHit.AreaHits[0].OnAreaHit(2)
	if beh.stacks != 2 {
		t.Fatalf("expected 2 stacks when R hits 2 targets, got %d", beh.stacks)
	}
}
