package game

import (
	"testing"
	"time"
)

func newLuffyTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1023,
		TankID:  10000046,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000046),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
		Actors: []ActorPosSnapshot{
			{ID: 2002, Camp: 2, X: 650, Y: 500, MaxHP: 4000, Alive: true},
			{ID: 2003, Camp: 2, X: 760, Y: 500, MaxHP: 4000, Alive: true},
		},
	}
}

func TestLuffyRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000046)
	if _, ok := beh.(*LuffyBehavior); !ok {
		t.Fatalf("expected *LuffyBehavior for 10000046, got %T", beh)
	}
	cfg := GetTankConfig(10000046)
	if cfg == nil {
		t.Fatal("missing tank config for 10000046")
	}
	if cfg.Combat.Attack != 274 || cfg.Combat.Pierce != 29 || cfg.HP != 3328 {
		t.Fatalf("unexpected Luffy stats: %+v", cfg)
	}
	wantSkills := [4]uint32{320301, 320201, 320101, 0}
	if got := cfg.SkillArray(); got != wantSkills {
		t.Fatalf("unexpected Luffy SkillArray: got %v, want %v", got, wantSkills)
	}
	if got := GetTankConfigWithUpgrade(10000046, 6, 0).SkillArray(); got != wantSkills {
		t.Fatalf("unexpected upgraded Luffy SkillArray: got %v, want %v", got, wantSkills)
	}
}

func TestLuffyBasicEPushWallSlamSpace5PunchesAndPassiveImmune(t *testing.T) {
	ctx := newLuffyTestCtx()
	beh := NewTankBehavior(10000046).(*LuffyBehavior)
	spawn := beh.OnSpawnResult(ctx)
	if len(spawn.Buffs) != 1 || spawn.Buffs[0].TemplateID != luffyPassiveBuff {
		t.Fatalf("expected passive buff 320102 on spawn, got %+v", spawn.Buffs)
	}

	// 0. Basic attack 320100: 1.0x physical
	b := beh.OnUseSkill(ctx, 0, 0, 800, 500)
	if !b.BypassMPCost || len(b.Fires) != 1 || b.Fires[0].School != "physical" || b.Fires[0].DamageMult != 1.0 {
		t.Fatalf("unexpected basic attack: %+v", b)
	}

	// No R skill (slot 10)
	r := beh.OnUseSkill(ctx, 10, 0, 800, 500)
	if len(r.Fires) != 0 || len(r.AreaHits) != 0 {
		t.Fatalf("expected empty result for slot 10 on Luffy, got %+v", r)
	}

	// 1. E (320301): 360x72 strip (HalfWidth=36), 1.24x physical + push 240px + tank-to-tank collision 5% MaxHP + stun 320411
	eRes := beh.OnUseSkill(ctx, 1, 0, 800, 500)
	if !eRes.BypassMPCost || len(eRes.AreaHits) != 1 || eRes.AreaHits[0].HalfWidth != 36 || !eRes.AreaHits[0].ExactCenter || eRes.AreaHits[0].DamageMult != 1.24 {
		t.Fatalf("unexpected E cast: %+v", eRes)
	}
	pushRes := eRes.AreaHits[0].OnAreaHitTargets([]uint32{2002})
	if len(pushRes.Moves) != 1 || pushRes.Moves[0].DestX != 890 || pushRes.Moves[0].MoveType != 1 {
		t.Fatalf("expected 240px push on 2002 (650 -> 890), got %+v", pushRes)
	}
	// Mid-push collision with 2003 at X=760 -> stops 2002 & deals 5% MaxHP (200) + 320411 stun to BOTH 2002 and 2003!
	beh.mu.Lock()
	midTime := beh.pushes[0].startAt + (beh.pushes[0].endAt-beh.pushes[0].startAt)/2
	beh.mu.Unlock()
	colTick := beh.OnTick(ctx, midTime)
	if len(colTick.AreaHits) != 2 || colTick.AreaHits[0].RawOverride != 200 || colTick.AreaHits[1].RawOverride != 200 {
		t.Fatalf("expected tank-to-tank collision to deal 5%% MaxHP (200) to both 2002 & 2003, got %+v", colTick)
	}

	// 2. Space (320201): 1000ms channel (locked), 5 cone punches of 0.91x physical, normal completion has NO SkillStop
	sp := beh.OnUseSkill(ctx, 2, 0, 800, 500)
	if !sp.BypassMPCost || len(sp.Moves) != 1 || sp.Moves[0].MoveType != 5 || len(sp.AreaHits) != 1 || !beh.IsMoveLocked(time.Now().UnixMilli()) {
		t.Fatalf("unexpected Space channel start: %+v", sp)
	}
	for tick := 1; tick <= 5; tick++ {
		beh.mu.Lock()
		tSp := beh.channelNextMS
		beh.mu.Unlock()
		tk := beh.OnTick(ctx, tSp)
		if len(tk.AreaHits) != 1 || tk.AreaHits[0].Shape != "cone" || tk.AreaHits[0].DamageMult != 0.91 || !tk.AreaHits[0].ExactCenter {
			t.Fatalf("unexpected Space punch %d: %+v", tick, tk)
		}
		if tick == 5 && len(tk.SkillStops) != 0 {
			t.Fatalf("normal 5th punch completion must not emit SkillStop, got %+v", tk.SkillStops)
		}
	}

	// 3. Passive (320102 -> 320101): BattleState HP < 40% threshold rescues lethal hit & grants 3s immunity (30s CD)
	st := &MemberState{
		TankID: 10000046,
		HP:     1600, // 48% of 3328
		MaxHP:  3328,
		Alive:  true,
		ActiveBuffs: map[uint32]ActiveBuff{
			320102: {TemplateID: 320102},
		},
	}
	st.HP -= 2000 // drops below 0 (< 40% MaxHP)
	var tr TickResult
	checkLuffyPassiveThresholdLocked(st, 1023, 1600, 10000, &tr)
	if st.HP != 1 || st.DamageImmuneUntil != 13000 || len(tr.Buffs) != 1 || tr.Buffs[0].TemplateID != luffyBuffImmune {
		t.Fatalf("expected Luffy passive to clamp HP=1 and grant 3s immunity, got hp=%d imm=%d buffs=%+v", st.HP, st.DamageImmuneUntil, tr.Buffs)
	}
}
