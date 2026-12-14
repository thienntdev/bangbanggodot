package game

import (
	"testing"
	"time"
)

func newSonTinhTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 101,
		TankID:  10000051,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 700,
		TargetY: 500,
		HP:      2575,
		MaxHP:   2575,
		Config: &TankConfig{
			HP:         2575,
			MP:         100,
			MoveSpeed:  155,
			FireRateMS: 600,
			Combat: CombatStats{
				Attack:    257,
				Armor:     144,
				Pierce:    30,
				EnergyAtk: 107,
				EnergyDef: 159,
				EnergyPen: 18,
			},
		},
		Bounds: ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestSonTinhRegistration(t *testing.T) {
	b := NewTankBehavior(10000051)
	if _, ok := b.(*SonTinhBehavior); !ok {
		t.Fatalf("expected *SonTinhBehavior, got %T", b)
	}
}

func TestSonTinhBasicAndRageVolley(t *testing.T) {
	b := NewTankBehavior(10000051)
	ctx := newSonTinhTestCtx()
	b.OnSpawn(ctx)

	res := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(res.Fires) != 1 || res.Fires[0].Template != sonBasicSpear {
		t.Fatalf("expected 1 spear fire, got %+v", res.Fires)
	}
	if res.Fires[0].DamageMult != 1.5 || res.Fires[0].Lifesteal != 0.25 || res.Fires[0].PreMissingPct != 0.03 || !res.Fires[0].StopAtWalls {
		t.Fatalf("unexpected normal spear stats: %+v", res.Fires[0])
	}

	eRes := b.OnUseSkill(ctx, 1, 0, 500, 500)
	if len(eRes.Buffs) != len(sonRageBuffs) || eRes.BypassCooldown {
		t.Fatalf("unexpected E skill result: %+v", eRes)
	}
	if recast := b.OnUseSkill(ctx, 1, 0, 500, 500); len(recast.Skills) != 0 {
		t.Fatalf("expected E recast blocked while rage active, got %+v", recast)
	}

	fanRes := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(fanRes.Fires) != 3 {
		t.Fatalf("expected 3 fan fires in rage, got %d", len(fanRes.Fires))
	}
	if fanRes.Fires[0].Lifesteal != 0.50 || fanRes.Fires[0].Budget == nil || fanRes.Fires[0].PreMissingPct != 0.03 || !fanRes.Fires[0].StopAtWalls {
		t.Fatalf("expected 0.50 lifesteal, PreMissingPct=0.03, StopAtWalls and shared budget in rage: %+v", fanRes.Fires[0])
	}

	now := time.Now().UnixMilli()
	endTick := b.OnTick(ctx, now+4100)
	if len(endTick.Cooldowns) != 1 || endTick.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected 8000ms E cooldown on expiry, got %+v", endTick.Cooldowns)
	}

	// Death during E rage also ends rage and emits 8000ms E cooldown
	b.OnUseSkill(ctx, 1, 0, 500, 500)
	deadCtx := newSonTinhTestCtx()
	deadCtx.Killed = true
	deadRes := b.OnTakeDamage(deadCtx, 202, 3000, true)
	if len(deadRes.Cooldowns) != 1 || deadRes.Cooldowns[0].SlotNo != 1 || deadRes.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("expected 8000ms E cooldown on death during rage, got %+v", deadRes.Cooldowns)
	}
}

func TestSonTinhSpaceAndCurseLifecycle(t *testing.T) {
	b := NewTankBehavior(10000051).(*SonTinhBehavior)
	ctx := newSonTinhTestCtx()
	ctx.HP = 1234
	b.OnSpawn(ctx)

	// Space windup (100ms) -> CC interrupt cancels windup and starts 30s CD
	spWindup := b.OnUseSkill(ctx, 2, 0, 750, 500)
	if len(spWindup.Skills) != 1 || spWindup.Skills[0].Ready != 1 || !b.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected Space windup: %+v", spWindup)
	}
	ccCtx := newSonTinhTestCtx()
	ccCtx.Controlled = true
	ccRes := b.OnTick(ccCtx, time.Now().UnixMilli()+20)
	if len(ccRes.SkillStops) != 1 || len(ccRes.Cooldowns) != 1 || ccRes.Cooldowns[0].CooldownMS != 30000 {
		t.Fatalf("expected CC during Space windup to emit SkillStop + 30s CD, got %+v", ccRes)
	}

	// Re-cast Space -> complete 100ms windup -> gathering
	b.OnUseSkill(ctx, 2, 0, 750, 500)
	b.mu.Lock()
	readyAt := b.readyAtMS
	b.mu.Unlock()
	spRes := b.OnTick(ctx, readyAt)
	if len(spRes.Moves) != 1 || spRes.Moves[0].MoveType != 5 || spRes.ImmuneMS != 2600 || spRes.HealSelfMaxPct != 1.0 {
		t.Fatalf("unexpected space gathering transition: %+v", spRes)
	}

	// Cannot basic attack during gathering phase
	if blocked := b.OnUseSkill(ctx, 0, 0, 800, 500); len(blocked.Fires) != 0 {
		t.Fatalf("expected basic attack blocked during gathering, got %+v", blocked.Fires)
	}

	b.mu.Lock()
	landAt := b.formLandMS
	activeAt := b.formActiveMS
	b.mu.Unlock()
	landTick := b.OnTick(ctx, landAt)
	if len(landTick.AreaHits) != 1 || landTick.AreaHits[0].DamageMult != 3.51 || !landTick.AreaHits[0].ExactCenter || landTick.AreaHits[0].StructureDmgMult != 0.25 {
		t.Fatalf("expected 3.51x ExactCenter landing AOE at +1000ms, got %+v", landTick.AreaHits)
	}

	activeTick := b.OnTick(ctx, activeAt)
	if len(activeTick.Buffs) != len(sonActiveBuffs) || len(activeTick.SlotSwaps) != 1 || activeTick.SlotSwaps[0].SkillID != sonBasicBoulder {
		t.Fatalf("expected active form buffs and slot 0 swap to 326331 at +2600ms, got %+v", activeTick)
	}

	// Boulder basic attack has 100ms windup -> lobs over actors/walls to cursor (<=552px) & always explodes 120px IgnoreArmor
	boulderWindup := b.OnUseSkill(ctx, 0, 0, 680, 500) // cursor 180px away (<552px)
	if len(boulderWindup.Skills) != 1 || boulderWindup.Skills[0].Ready != 1 || !b.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("expected 100ms boulder ready windup in active form, got %+v", boulderWindup)
	}
	if boulderWindup.Objects[0].PosX != 680 || boulderWindup.Objects[0].PosY != 500 {
		t.Fatalf("expected boulder target object at cursor (680,500), got (%d,%d)", boulderWindup.Objects[0].PosX, boulderWindup.Objects[0].PosY)
	}
	b.mu.Lock()
	boulderReadyAt := b.readyAtMS
	b.mu.Unlock()
	boulderFire := b.OnTick(ctx, boulderReadyAt)
	if len(boulderFire.Fires) != 1 || boulderFire.Fires[0].Template != sonBasicBoulder || boulderFire.Fires[0].DestX != 680 || boulderFire.Fires[0].DestY != 500 || !boulderFire.Fires[0].IgnoreActors || !boulderFire.Fires[0].ThroughWalls || !boulderFire.Fires[0].SkipDirectDamage || !boulderFire.Fires[0].BlowOnEnd || boulderFire.Fires[0].OnEnd == nil {
		t.Fatalf("expected lobbed cursor-clamped IgnoreArmor boulder with OnEnd+BlowOnEnd, got %+v", boulderFire.Fires)
	}
	endExplode := boulderFire.Fires[0].OnEnd(680, 500)
	if len(endExplode.AreaHits) != 1 || endExplode.AreaHits[0].Radius != 120 || !endExplode.AreaHits[0].IgnoreArmor || endExplode.AreaHits[0].Lifesteal != 0.25 {
		t.Fatalf("expected 120px IgnoreArmor 25%% lifesteal boulder OnEnd splash, got %+v", endExplode.AreaHits)
	}

	// E + Stone form -> 3 boulders clamped to cursor dist, all 3 with BlowOnEnd + OnEnd sharing one HitSet and 50% lifesteal
	b.OnUseSkill(ctx, 1, 0, 500, 500)
	b.OnUseSkill(ctx, 0, 0, 300, 500) // 200px behind Son Tinh (<=552px)
	b.mu.Lock()
	eBoulderReadyAt := b.readyAtMS
	b.mu.Unlock()
	eBoulderFire := b.OnTick(ctx, eBoulderReadyAt)
	if len(eBoulderFire.Fires) != 3 {
		t.Fatalf("expected 3 boulders when E+Space active, got %d", len(eBoulderFire.Fires))
	}
	for i, f := range eBoulderFire.Fires {
		if !f.IgnoreActors || !f.ThroughWalls || !f.BlowOnEnd || f.OnEnd == nil {
			t.Fatalf("expected E boulder %d to have IgnoreActors+ThroughWalls+BlowOnEnd+OnEnd, got %+v", i, f)
		}
		if i == 0 && (f.DestX != 300 || f.DestY != 500) {
			t.Fatalf("expected center E boulder at backward cursor (300,500), got (%d,%d)", f.DestX, f.DestY)
		}
		ex := f.OnEnd(f.DestX, f.DestY)
		if len(ex.AreaHits) != 1 || ex.AreaHits[0].HitSet == nil || ex.AreaHits[0].Lifesteal != 0.50 {
			t.Fatalf("expected E boulder %d OnEnd 120px splash with shared HitSet and 50%% lifesteal, got %+v", i, ex.AreaHits)
		}
	}

	hitRes := b.OnBulletHit(ctx, sonBasicBoulder, 202)
	if len(hitRes.AreaHits) != 1 || hitRes.AreaHits[0].Radius != 120 || !hitRes.AreaHits[0].ExactCenter || !hitRes.AreaHits[0].IgnoreArmor || hitRes.AreaHits[0].ExcludeTargetID != 202 || hitRes.AreaHits[0].ExtraTrueMissingPct != 0.03 {
		t.Fatalf("expected 120px ExactCenter IgnoreArmor boulder splash on hit, got %+v", hitRes.AreaHits)
	}

	// Rescued from lethal damage in active form -> restores savedHP=1234 and swaps back
	rescueCtx := newSonTinhTestCtx()
	rescueCtx.Rescued = true
	rescueCtx.HP = 1
	rescueRes := b.OnTakeDamage(rescueCtx, 202, 5000, true)
	if rescueRes.SetSelfHP != 1234 || len(rescueRes.Cooldowns) != 1 || rescueRes.Cooldowns[0].CooldownMS != 30000 || len(rescueRes.SlotSwaps) != 2 {
		t.Fatalf("expected active form rescue to restore savedHP=1234 and swap slots back, got %+v", rescueRes)
	}

	rRes := b.OnUseSkill(ctx, 10, 0, 700, 500)
	if len(rRes.Cooldowns) != 1 || rRes.Cooldowns[0].CooldownMS != 10000 || len(rRes.Objects) != 1 || !rRes.Objects[0].DestroyOnExpire || rRes.Objects[0].ObjectKind != 4 {
		t.Fatalf("expected 10000ms R cooldown and DestroyOnExpire=true SceneItem 326401 for remove/sceneItem_si_shanjing_r01 FX, got %+v", rRes)
	}
	now := time.Now().UnixMilli()
	rTickMark := b.OnTick(ctx, now+1050)
	if len(rTickMark.AreaHits) != 1 || !rTickMark.AreaHits[0].NoDamage || !rTickMark.AreaHits[0].ExactCenter {
		t.Fatalf("expected R curse mark NoDamage ExactCenter at +1000ms, got %+v", rTickMark.AreaHits)
	}
	rTickEnd := b.OnTick(ctx, now+4100)
	if len(rTickEnd.AreaHits) != 2 || rTickEnd.AreaHits[0].RequireTargetBuff != sonBuffCurse2 || rTickEnd.AreaHits[1].DamageMult != 2.23 || rTickEnd.AreaHits[1].RequireTargetBuff != sonBuffCurse2 || rTickEnd.AreaHits[1].RequireTargetBuffCaster != ctx.ActorID {
		t.Fatalf("expected R curse petrify + 2.23x RequireTargetBuff=326403 hits, got %+v", rTickEnd.AreaHits)
	}
}
