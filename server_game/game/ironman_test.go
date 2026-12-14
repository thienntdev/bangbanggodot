package game

import (
	"testing"
	"time"
)

func newIronManTestCtx() *ActorContext {
	return &ActorContext{
		RoomID:  1,
		ActorID: 1003,
		TankID:  10000001,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		TargetX: 800,
		TargetY: 500,
		Config:  GetTankConfig(10000001),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
}

func TestIronManRegistrationAndConfig(t *testing.T) {
	beh := NewTankBehavior(10000001)
	if _, ok := beh.(*IronManBehavior); !ok {
		t.Fatalf("expected *IronManBehavior for 10000001, got %T", beh)
	}
	cfg := GetTankConfig(10000001)
	if cfg == nil {
		t.Fatal("missing tank config for 10000001")
	}
	if cfg.Combat.Attack != 238 || cfg.Combat.Pierce != 30 {
		t.Fatalf("unexpected Iron Man stats: %+v", cfg.Combat)
	}
}

func TestIronManPassiveShieldBreakAndReturn(t *testing.T) {
	ctx := newIronManTestCtx()
	beh := NewTankBehavior(10000001).(*IronManBehavior)
	beh.OnSpawn(ctx)

	// First action initializes 30% MaxHP shield
	bRes := beh.OnUseSkill(ctx, 0, ironBasicNormal, 800, 500)
	if !bRes.BypassMPCost || len(bRes.Shields) != 1 || bRes.Shields[0].MaxHPPct != 0.30 {
		t.Fatalf("expected BypassMPCost and 30%% initial shield, got %+v", bRes)
	}

	// Break shield (> 698 damage) -> 300px 2.36x physical explosion + 15s wait
	brk := beh.OnTakeDamage(ctx, 2002, 800, false)
	if len(brk.AreaHits) != 1 || brk.AreaHits[0].Radius != 300 || brk.AreaHits[0].DamageMult != 2.36 || brk.AreaHits[0].School != "physical" {
		t.Fatalf("unexpected shield break AOE: %+v", brk.AreaHits)
	}

	// After 15000ms in OnTick -> shield returns
	beh.mu.Lock()
	retTime := beh.shieldReturnMS
	beh.mu.Unlock()
	ret := beh.OnTick(ctx, retTime)
	if len(ret.Shields) != 1 || ret.Shields[0].MaxHPPct != 0.30 {
		t.Fatalf("expected passive shield return after 15s, got %+v", ret.Shields)
	}
}

func TestIronManPassiveShieldBreakOnLethalHit(t *testing.T) {
	ctx := newIronManTestCtx()
	beh := NewTankBehavior(10000001).(*IronManBehavior)
	beh.OnSpawn(ctx)
	beh.OnUseSkill(ctx, 0, ironBasicNormal, 800, 500)

	ctx.Killed = true
	brk := beh.OnTakeDamage(ctx, 2002, 5000, false)
	if len(brk.AreaHits) != 1 || brk.AreaHits[0].Radius != 300 || brk.AreaHits[0].DamageMult != 2.36 || brk.AreaHits[0].School != "physical" {
		t.Fatalf("expected lethal shield break to trigger 300px 2.36x physical AOE, got %+v", brk.AreaHits)
	}
	for _, b := range brk.Buffs {
		if b.TemplateID == ironBuffShieldWait {
			t.Fatalf("expected dead Iron Man not to receive shield wait buff 363103, got %+v", brk.Buffs)
		}
	}
	beh.mu.Lock()
	retMS := beh.shieldReturnMS
	beh.mu.Unlock()
	if retMS != 0 {
		t.Fatalf("expected shieldReturnMS == 0 when killed, got %d", retMS)
	}
}

func TestIronManEAirstrikeAndRCombo(t *testing.T) {
	ctx := newIronManTestCtx()
	beh := NewTankBehavior(10000001).(*IronManBehavior)
	beh.OnSpawn(ctx)

	eRes := beh.OnUseSkill(ctx, 1, ironSkillE, 800, 500)
	if !eRes.BypassMPCost || len(eRes.Cooldowns) != 1 || eRes.Cooldowns[0].CooldownMS != 8000 {
		t.Fatalf("unexpected E windup: %+v", eRes)
	}
	prep := eRes.Delayed[0].Run()
	area := prep.Delayed[0].Run()
	if len(area.Objects) != 1 || area.Objects[0].Template != ironSkillEArea || !area.Objects[0].DestroyOnExpire {
		t.Fatalf("unexpected E area SceneItem: %+v", area.Objects)
	}
	if len(area.Delayed) != 6 {
		t.Fatalf("expected 6 airstrike ticks over 3000ms, got %d", len(area.Delayed))
	}
	hit0 := area.Delayed[0].Run()
	if len(hit0.AreaHits) != 1 || hit0.AreaHits[0].Radius != 144 || hit0.AreaHits[0].DamageMult != 0.75 || hit0.AreaHits[0].StructureDmgMult != 0.5 {
		t.Fatalf("unexpected E tick hit: %+v", hit0.AreaHits)
	}
	if len(hit0.AreaHits[0].ConditionalBuffs) != 1 || hit0.AreaHits[0].ConditionalBuffs[0].RequireBuff != ironBuffRMark {
		t.Fatalf("expected E conditional stun requiring R mark 363402")
	}

	// Out-of-range E (>600px) should be ignored
	if oob := beh.OnUseSkill(ctx, 1, ironSkillE, 1500, 500); oob.HasEffects() {
		t.Fatalf("expected E > 600px to be ignored, got %+v", oob)
	}

	// R skill -> 2.67x physical bullet (SkipStructures) + conditional stun requiring E mark 363206
	rRes := beh.OnUseSkill(ctx, 10, ironSkillR, 800, 500)
	rFire := rRes.Delayed[0].Run()
	if len(rFire.Fires) != 1 || rFire.Fires[0].DamageMult != 2.67 || rFire.Fires[0].School != "physical" || !rFire.Fires[0].SkipStructures {
		t.Fatalf("unexpected R fire: %+v", rFire.Fires)
	}
	rHit := beh.OnBulletHit(ctx, ironSkillR, 2002)
	if len(rHit.Buffs) != 3 || rHit.Buffs[0].RequireBuff != ironBuffEMark {
		t.Fatalf("expected R hit to include conditional stun requiring E mark 363206, got %+v", rHit.Buffs)
	}
}

func TestIronManSpaceBeamChannelAndCancel(t *testing.T) {
	ctx := newIronManTestCtx()
	beh := NewTankBehavior(10000001).(*IronManBehavior)
	beh.OnSpawn(ctx)

	sp := beh.OnUseSkill(ctx, 2, ironSkillSpace, 800, 500)
	if !sp.BypassMPCost || len(sp.Cooldowns) != 1 || sp.Cooldowns[0].CooldownMS != 20000 {
		t.Fatalf("unexpected Space windup: %+v", sp)
	}
	ch := sp.Delayed[0].Run()
	if !beh.channeling || len(ch.Shields) != 1 || ch.Shields[0].MaxHPPct != 0.30 {
		t.Fatalf("expected Space to start channel and refresh shield, got %+v", ch)
	}

	// Other skills blocked while channeling; UpdateChannelAim updates beam direction
	if blk := beh.OnUseSkill(ctx, 0, ironBasicNormal, 800, 500); blk.HasEffects() {
		t.Fatalf("expected basic attack blocked while channeling Space, got %+v", blk)
	}
	if !beh.UpdateChannelAim(500, 800) {
		t.Fatalf("expected UpdateChannelAim to return true while channeling")
	}

	// Tick at +200ms -> rect beam 600px, HalfWidth 24, 1.25x, 0.25 lifesteal, SkipStructures=true, aimed down (500,800)
	beh.mu.Lock()
	t200 := beh.chanNextTick
	beh.mu.Unlock()
	beamTick := beh.OnTick(ctx, t200)
	if len(beamTick.AreaHits) != 1 || beamTick.AreaHits[0].Shape != "rect" || beamTick.AreaHits[0].DamageMult != 1.25 || beamTick.AreaHits[0].Lifesteal != 0.25 || !beamTick.AreaHits[0].SkipStructures || beamTick.AreaHits[0].DestY <= 500 {
		t.Fatalf("unexpected Space beam tick: %+v", beamTick.AreaHits)
	}

	// Tick at +1000ms -> unlocks early cancel 363601 while keeping 20s server cooldown
	beh.mu.Lock()
	t1000 := beh.chanUnlockMS
	beh.mu.Unlock()
	unlockTick := beh.OnTick(ctx, t1000)
	if !beh.cancelReady || len(unlockTick.SlotSwaps) != 1 || unlockTick.SlotSwaps[0].SkillID != ironSkillCancel || !unlockTick.SlotSwaps[0].KeepServerCooldown {
		t.Fatalf("expected early cancel 363601 unlock with KeepServerCooldown at 1000ms, got %+v", unlockTick)
	}

	// Manual cancel preserves remaining Space cooldown
	cancelRes := beh.OnUseSkill(ctx, 2, ironSkillCancel, 800, 500)
	if beh.channeling || !cancelRes.BypassCooldown || len(cancelRes.SkillStops) == 0 {
		t.Fatalf("expected clean Space channel cancel, got %+v", cancelRes)
	}
	if len(cancelRes.SlotSwaps) != 1 || !cancelRes.SlotSwaps[0].PreserveCooldown {
		t.Fatalf("expected Space cancel SlotSwap to preserve cooldown, got %+v", cancelRes.SlotSwaps)
	}
	_ = time.Now()
}

func TestIronManAimAndSkinAndKillCheck(t *testing.T) {
	ctxZeroAim := &ActorContext{
		RoomID:  1,
		ActorID: 1003,
		TankID:  10000001,
		Camp:    1,
		PosX:    500,
		PosY:    500,
		Config:  GetTankConfig(10000001),
		Bounds:  ArenaBounds{Left: 0, Top: 0, Right: 2000, Bottom: 2000},
	}
	beh := NewTankBehavior(10000001).(*IronManBehavior)
	beh.OnSpawn(ctxZeroAim)
	spInit := beh.OnSpawnResult(ctxZeroAim)
	if len(spInit.Shields) != 1 || spInit.Shields[0].MaxHPPct != 0.30 {
		t.Fatalf("expected OnSpawnResult shield, got %+v", spInit)
	}
	// Passing (800, 500) while ctx.TargetX/Y is (0,0) must aim right (+X), not toward (0,0)
	basic := beh.OnUseSkill(ctxZeroAim, 0, ironBasicNormal, 800, 500)
	if len(basic.Fires) != 1 || basic.Fires[0].DestX <= 500 {
		t.Fatalf("expected basic shot aimed right (+X), got %+v", basic.Fires)
	}
	// Non-lethal skill damage (isSkill=true, Killed=false) must NOT wipe shield
	beh.OnTakeDamage(ctxZeroAim, 2002, 100, true)
	if !beh.shieldActive {
		t.Fatalf("expected non-lethal skill hit to preserve shieldActive")
	}
	// Skin 10126 (Hong Lien) & 10508/10676 (Minion) & 10602/10625 (Quan Vu) translations
	if got := TranslateSkinSkill(10126, ironSkillE); got != 663201 {
		t.Fatalf("expected IronMan 10126 E skill 663201, got %d", got)
	}
	if got := TranslateSkinNPC(10508, 20006); got != 20008 {
		t.Fatalf("expected Minion 10508 turret NPC 20008, got %d", got)
	}
	if got := TranslateSkinSkill(10602, qvSkillEHit); got != 412203 {
		t.Fatalf("expected QuanVu 10602 EHit skill 412203, got %d", got)
	}
}
