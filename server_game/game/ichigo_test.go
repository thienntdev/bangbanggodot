package game

import (
	"testing"
	"time"
)

func newIchigoTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 113,
		TankID:  10000064,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		Config: &TankConfig{
			HP:         2450,
			MP:         150,
			MoveSpeed:  175,
			FireRateMS: 900,
			Combat: CombatStats{
				Attack:    259,
				Armor:     185,
				Pierce:    55,
				EnergyAtk: 107,
				EnergyDef: 164,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestIchigoRegistrationAndBankai(t *testing.T) {
	b := NewTankBehavior(10000064)
	if _, ok := b.(*IchigoBehavior); !ok {
		t.Fatalf("expected *IchigoBehavior, got %T", b)
	}
	ctx := newIchigoTestCtx()
	b.OnSpawn(ctx)

	now := time.Now().UnixMilli()
	sp := b.(SpawnResultBehavior).OnSpawnResult(ctx)
	if len(sp.Buffs) != len(icPassiveBuffs) {
		t.Fatalf("expected %d passive buffs on OnSpawnResult, got %+v", len(icPassiveBuffs), sp.Buffs)
	}

	basic := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].Template != icBasicZangetsu {
		t.Fatalf("unexpected basic Zangetsu fire: %+v", basic.Fires)
	}

	// E step -> +50ms fires 339201 projectile without teleporting yet; +500ms arrival teleports + deals 1.25x + empowers basic
	_ = b.OnUseSkill(ctx, 1, 213, 700, 500)
	eLaunch := b.OnTick(ctx, now+60)
	if len(eLaunch.Fires) != 1 || eLaunch.Fires[0].Template != icSkillE || len(eLaunch.Moves) != 0 || len(eLaunch.AreaHits) != 0 {
		t.Fatalf("expected E launch at +60ms to fire 339201 without teleporting yet, got fires=%+v moves=%+v hits=%+v", eLaunch.Fires, eLaunch.Moves, eLaunch.AreaHits)
	}
	eTick := b.OnTick(ctx, now+560)
	if len(eTick.Moves) != 1 || eTick.Moves[0].MoveType != 5 || len(eTick.AreaHits) != 1 || eTick.AreaHits[0].DamageMult != 1.25 {
		t.Fatalf("expected 1.25x Shunpo hit + MoveType 5 on arrival at +560ms, got moves=%+v hits=%+v", eTick.Moves, eTick.AreaHits)
	}
	slash := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(slash.AreaHits) != 2 || slash.AreaHits[0].Template != icSkillSlash || slash.AreaHits[1].DamageMult != 1.5 {
		t.Fatalf("expected empowered slash 339121 near+tip, got %+v", slash)
	}

	// Space Bankai -> upgrades R & Space
	_ = b.OnUseSkill(ctx, 2, 0, 500, 500)
	bkTick := b.OnTick(ctx, time.Now().UnixMilli()+60)
	if !bkTick.CleanseCC || bkTick.MPGain != 75 || len(bkTick.SlotSwaps) != 3 {
		t.Fatalf("expected Bankai transform at +50ms, got %+v", bkTick)
	}

	// Bankai R 339305
	rRes := b.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(rRes.Fires) != 1 || rRes.Fires[0].Template != icSkillBkR || !rRes.Fires[0].Piercing {
		t.Fatalf("expected Bankai R projectile %d, got %+v", icSkillBkR, rRes.Fires)
	}

	// Bankai Space recast 339306 -> 4 crit cuts
	sp2 := b.OnUseSkill(ctx, 2, 0, 700, 500)
	if sp2.ImmuneMS != 1500 || len(sp2.Objects) != 1 {
		t.Fatalf("expected Bankai Space recast vanish, got %+v", sp2)
	}
	tCut := time.Now().UnixMilli() + 400
	for i := 1; i <= 4; i++ {
		ct := b.OnTick(ctx, tCut)
		if len(ct.AreaHits) != 1 || !ct.AreaHits[0].ForceCrit || ct.AreaHits[0].DamageMult != 0.75 {
			t.Fatalf("cut %d expected 0.75x ForceCrit, got %+v", i, ct.AreaHits)
		}
		tCut += 375
	}
}
