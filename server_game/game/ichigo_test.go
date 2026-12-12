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

	// E step -> +50ms fires 339201 at constant speed (icSkillESpeed) without teleporting yet;
	// arrival teleports + deals 1.25x + empowers basic after dist / effectiveSpeed
	_ = b.OnUseSkill(ctx, 1, 213, 700, 500)
	eLaunch := b.OnTick(ctx, now+60)
	if len(eLaunch.Fires) != 1 || eLaunch.Fires[0].Template != icSkillE || eLaunch.Fires[0].Speed != icSkillESpeed || len(eLaunch.Moves) != 0 || len(eLaunch.AreaHits) != 0 {
		t.Fatalf("expected E launch at +60ms to fire 339201 at fixed speed %d without teleporting yet, got fires=%+v moves=%+v hits=%+v", icSkillESpeed, eLaunch.Fires, eLaunch.Moves, eLaunch.AreaHits)
	}
	effSpeed := float64(GetGamePace().ScaleSkillBulletSpeed(icSkillESpeed))
	wantTravelMS := int64(200.0 * 1000.0 / effSpeed)
	if eEarly := b.OnTick(ctx, now+60+wantTravelMS/2); len(eEarly.Moves) != 0 {
		t.Fatalf("expected no teleport mid-flight at +%dms, got %+v", wantTravelMS/2, eEarly.Moves)
	}
	eTick := b.OnTick(ctx, now+60+wantTravelMS+10)
	if len(eTick.Moves) != 1 || eTick.Moves[0].MoveType != 5 || len(eTick.AreaHits) != 1 || eTick.AreaHits[0].DamageMult != 1.25 {
		t.Fatalf("expected 1.25x Shunpo hit + MoveType 5 on arrival after ~%dms, got moves=%+v hits=%+v", wantTravelMS, eTick.Moves, eTick.AreaHits)
	}
	slash := b.OnUseSkill(ctx, 0, 0, 800, 500)
	if len(slash.AreaHits) != 2 || slash.AreaHits[0].Template != icSkillSlash || slash.AreaHits[1].DamageMult != 1.5 {
		t.Fatalf("expected empowered slash 339121 near+tip, got %+v", slash)
	}
	if slash.AreaHits[0].SkipNPCs || !slash.AreaHits[0].ExactCenter || !slash.AreaHits[0].BlockedByDynamicWater || !slash.AreaHits[0].CountNPCHitsInCallback {
		t.Fatalf("expected 339121 Python parity flags (no SkipNPCs, ExactCenter, BlockedByDynamicWater, CountNPCHitsInCallback), got %+v", slash.AreaHits[0])
	}

	// Verify 339121 exact center (408x72), NPC hit without SkipNPCs, and DynamicWall block via BattleState
	bsSlash := NewBattleState(10)
	bsSlash.AddMember(113, 2450, 1, 10000064, 500, 500)
	bsSlash.AddMember(201, 3000, 2, 10000001, 700, 535) // within half-width 36 (near <= 240)
	bsSlash.AddMember(202, 3000, 2, 10000001, 700, 540) // outside half-width 36
	bsSlash.AddMember(203, 3000, 2, 10000001, 800, 500) // behind DynamicWater
	bsSlash.NPCs = map[uint32]*MapNPC{
		(14 << 24) | 5: {ID: (14 << 24) | 5, Type: 4, Camp: 2, X: 820, Y: 520, HP: 2000, MaxHP: 2000, Width: 72, Height: 72, Alive: true},
	}
	bsSlash.AddDynamicWaterWall(760, 500, 24, 4000, 1000)
	posSlash := map[uint32]*MemberPos{
		113: {X: 500, Y: 500},
		201: {X: 700, Y: 535},
		202: {X: 700, Y: 540},
		203: {X: 800, Y: 500},
	}
	rNear, hitNear := bsSlash.ApplyAreaHit(113, 1, slash.AreaHits[0], posSlash, 1000)
	rTip, hitTip := bsSlash.ApplyAreaHit(113, 1, slash.AreaHits[1], posSlash, 1000)
	if len(hitNear) != 1 || hitNear[0] != 201 || len(hitTip) != 0 {
		t.Fatalf("expected 201 hit in near (skip 202 side=40 and 203 behind water), got near=%+v tip=%+v", hitNear, hitTip)
	}
	if rNear.AreaNPCsHit != 0 || rTip.AreaNPCsHit != 1 {
		t.Fatalf("expected enemy turret at x=820 (tip >240..408) hit once cleanly by tip only, got nearNPC=%d tipNPC=%d", rNear.AreaNPCsHit, rTip.AreaNPCsHit)
	}
	if cb := slash.AreaHits[1].OnAreaHit(len(hitTip) + rTip.AreaNPCsHit); cb.MPGain != 15 || cb.HealSelfMaxPct <= 0 {
		t.Fatalf("expected OnAreaHit on NPC hit to trigger +15 MP & self heal, got %+v", cb)
	}

	// Verify Bankai 339106 ExactCenter 96px splash
	bkHit := b.OnBulletHit(ctx, icBankaiBasic, 201)
	if len(bkHit.AreaHits) != 1 || bkHit.AreaHits[0].Radius != 96 || !bkHit.AreaHits[0].ExactCenter {
		t.Fatalf("expected Bankai 339106 96px ExactCenter splash, got %+v", bkHit)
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
