package game

import (
	"testing"
	"time"
)

func TestTurretAIFiresAtNearestEnemy(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	bs.AddMember(2, 1000, 2, 10000036, 300, 100)
	bs.NPCs = map[uint32]*MapNPC{
		234881025: {
			ID:             234881025,
			Template:       9001,
			X:              120,
			Y:              100,
			HP:             2000,
			MaxHP:          2000,
			Camp:           1,
			Type:           4,
			Alive:          true,
			Attack:         150,
			FireIntervalMS: 1000,
			AlertRange:     400,
			TurretSkill:    301,
		},
	}

	positions := map[uint32]*MemberPos{
		1: {X: 100, Y: 100},
		2: {X: 300, Y: 100},
	}

	var res TickResult
	now := int64(50000)
	bs.mu.Lock()
	bs.tickTurrets(positions, now, &res)
	bs.mu.Unlock()

	if len(res.TurretFires) != 1 {
		t.Fatalf("expected 1 turret fire, got %d", len(res.TurretFires))
	}
	if res.TurretFires[0].DestX != 300 || res.TurretFires[0].DestY != 100 {
		t.Fatalf("expected turret to target enemy at (300,100), got (%d,%d)", res.TurretFires[0].DestX, res.TurretFires[0].DestY)
	}
	if len(bs.Bullets) != 1 {
		t.Fatalf("expected 1 registered turret bullet, got %d", len(bs.Bullets))
	}
}

func TestMapDropsShieldHealAndAmmo(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	bs.States[1].HP = 800 // injured

	bs.Drops = map[uint32]*MapDrop{
		1001: {ID: 1001, Template: 412, X: 110, Y: 100}, // +10% MaxHP heal (100)
		1002: {ID: 1002, Template: 413, X: 110, Y: 100}, // 3-hit shield
		1003: {ID: 1003, Template: 105, X: 110, Y: 100}, // triple spread ammo (15 shots)
	}
	positions := map[uint32]*MemberPos{
		1: {X: 100, Y: 100},
	}

	var res TickResult
	now := int64(50000)
	bs.mu.Lock()
	bs.tickDrops(positions, now, &res)
	bs.mu.Unlock()

	if bs.States[1].HP != 900 {
		t.Fatalf("expected HP 900 after 412 heal, got %d", bs.States[1].HP)
	}
	if bs.States[1].MapShieldHits != 3 {
		t.Fatalf("expected 3 shield hits after 413 pickup, got %d", bs.States[1].MapShieldHits)
	}
	if len(res.RemovedObjects) != 3 {
		t.Fatalf("expected 3 drops removed, got %d", len(res.RemovedObjects))
	}

	// Verify 3-hit shield absorbs damage
	dmg, immune := applyDefenseModifiers(bs.States[1], 200, now, "physical")
	if !immune || dmg != 0 || bs.States[1].MapShieldHits != 2 {
		t.Fatalf("expected 1st hit absorbed (hits left=2), got dmg=%d immune=%v hits=%d", dmg, immune, bs.States[1].MapShieldHits)
	}

	// Verify 105 triple spread ammo produces 2 extra angled bullets
	extra, rem := bs.ConsumeMapAmmoShot(1, FireEvent{
		Template: 302600, StartX: 100, StartY: 100, DestX: 500, DestY: 100, Speed: 800, Basic: true,
	})
	if len(extra) != 2 || len(rem) != 0 || bs.States[1].MapAmmoRemaining != 14 {
		t.Fatalf("expected 2 extra spread bullets and 14 remaining, got extra=%d rem=%d left=%d", len(extra), len(rem), bs.States[1].MapAmmoRemaining)
	}
}

func TestBulletHitsDestructibleNPCEdge(t *testing.T) {
	npcs := map[uint32]*MapNPC{
		1: {ID: 1, X: 200, Y: 100, HP: 100, MaxHP: 100, Camp: 0, Width: 72, Height: 72, Type: 1, Alive: true},
	}
	// Bullet aimed at center of NPC (200, 100) from (50, 100)
	hit, frac := CheckBulletNPCCollisionSegment(npcs, 50, 100, 200, 100, 1)
	if hit == nil || hit.NpcID != 1 || frac <= 0 || frac >= 1 {
		t.Fatalf("expected NPC hit along segment, got hit=%v frac=%v", hit, frac)
	}
}

func TestAreaHitsDestructibleNPCAndRemovesOnDeath(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000036, 100, 100)
	bs.NPCs = map[uint32]*MapNPC{
		234881024: {
			ID:       234881024,
			Template: 2003,
			X:        160,
			Y:        100,
			HP:       50,
			MaxHP:    100,
			Camp:     0,
			Width:    72,
			Height:   72,
			Type:     1,
			Alive:    true,
		},
	}
	positions := map[uint32]*MemberPos{
		1: {X: 100, Y: 100},
	}

	// 0. Non-basic AOE skill must NOT damage destructible map props (Type == 1)
	resSkill, _ := bs.ApplyAreaHit(1, 1, AreaHitEvent{
		Shape:      "circle",
		Template:   310401,
		StartX:     100,
		StartY:     100,
		DestX:      100,
		DestY:      100,
		Radius:     216,
		DamageMult: 1.0,
	}, positions, 500)
	if len(resSkill.HpChanges) != 0 || bs.NPCs[234881024].HP != 50 {
		t.Fatalf("expected non-basic AOE skill to skip Type==1 obstacle, got hp=%d changes=%+v", bs.NPCs[234881024].HP, resSkill.HpChanges)
	}

	// 1. Wukong cone empowered basic attack hitting the box
	res, _ := bs.ApplyAreaHit(1, 1, AreaHitEvent{
		Shape:      "cone",
		Template:   310121,
		StartX:     100,
		StartY:     100,
		DestX:      200,
		DestY:      100,
		Radius:     192,
		AngleDeg:   180,
		DamageMult: 1.0,
		Basic:      true,
	}, positions, 1000)

	npc := bs.NPCs[234881024]
	if len(res.HpChanges) != 1 || res.HpChanges[0].ObjID != 234881024 {
		t.Fatalf("expected HpChanges for NPC, got %+v", res.HpChanges)
	}
	if npc.HP != 25 {
		t.Fatalf("expected NPC HP 25 (50 - 100/4), got %d", npc.HP)
	}

	// 2. Second basic AOE hit destroys the box
	res2, _ := bs.ApplyAreaHit(1, 1, AreaHitEvent{
		Shape:      "cone",
		Template:   310121,
		StartX:     100,
		StartY:     100,
		DestX:      200,
		DestY:      100,
		Radius:     192,
		AngleDeg:   180,
		DamageMult: 1.0,
		Basic:      true,
	}, positions, 2000)

	if npc.Alive {
		t.Fatalf("expected NPC to be destroyed")
	}
	if len(res2.RemovedObjects) != 1 || res2.RemovedObjects[0] != 234881024 {
		t.Fatalf("expected RemovedObjects to contain 234881024, got %+v", res2.RemovedObjects)
	}
}

func TestBulletTickHitsDestructibleNPCAndDeductsHP(t *testing.T) {
	bs := NewBattleState(60000)
	bs.AddMember(1, 1000, 1, 10000036, 100, 100)
	bs.NPCs = map[uint32]*MapNPC{
		234881024: {
			ID:       234881024,
			Template: 2003,
			X:        300,
			Y:        100,
			HP:       100,
			MaxHP:    100,
			Camp:     0,
			Width:    72,
			Height:   72,
			Type:     1,
			Alive:    true,
		},
	}
	positions := map[uint32]*MemberPos{
		1: {X: 100, Y: 100},
	}

	now := time.Now().UnixMilli()
	bs.StartTime = now - 220
	bs.Deadline = now + 60000

	// Bullet flies from 100 to 500 at speed 1000 px/s (takes 400ms)
	// Started 220ms ago, so at Tick (now) bullet has traveled 220px to X=320 (penetrating box at X=300)
	bs.AddBullet(&BulletFlight{
		ID:        999,
		OwnerID:   1,
		Camp:      1,
		Template:  310101,
		StartX:    100,
		StartY:    100,
		DestX:     500,
		DestY:     100,
		Speed:     1000,
		StartTime: now - 220,
		LifeMS:    400,
		Power:     100,
		HitsWall:  false,
	})

	res := bs.Tick(positions)

	npc := bs.NPCs[234881024]
	if npc.HP != 75 {
		t.Fatalf("expected NPC HP 75 (100 - 100/4), got %d", npc.HP)
	}
	if len(res.HpChanges) != 1 || res.HpChanges[0].ObjID != 234881024 || res.HpChanges[0].HP != 75 {
		t.Fatalf("expected HpChanges for NPC with HP=75, got %+v", res.HpChanges)
	}
	if len(res.BlownBullets) != 1 || res.BlownBullets[0].BulletID != 999 {
		t.Fatalf("expected BlownBullets to contain bullet 999, got %+v", res.BlownBullets)
	}
	// NPC-hit bullets go into hitBullets (removed from bs.Bullets) but NOT ExpiredIDs.
	// ExpiredIDs is only for bullets that reach max lifetime without hitting anything.
	if _, ok := bs.Bullets[999]; ok {
		t.Fatalf("expected bullet 999 to be removed from bs.Bullets")
	}
}

func TestBasicAttackZeroBaseCrit(t *testing.T) {
	bs := NewBattleState(100)
	bs.AddMember(1, 1000, 1, 10000036, 100, 100)
	bs.AddMember(2, 2000, 2, 10000036, 160, 100)
	now := int64(10000)

	bullet := &BulletFlight{
		ID:      1,
		OwnerID: 1,
		Camp:    1,
		Power:   100,
		Basic:   true,
		School:  "physical",
	}
	for i := 0; i < 50; i++ {
		_, isCrit := bs.calculateDamageEx(bullet, 2, now)
		if isCrit {
			t.Fatalf("expected 0%% base crit when CritRateBonus==0, got crit on iteration %d", i)
		}
	}

	bs.States[1].CritRateBonus = 1.0
	_, isCrit := bs.calculateDamageEx(bullet, 2, now)
	if !isCrit {
		t.Fatalf("expected guaranteed crit when CritRateBonus==1.0")
	}
}

func TestDropIDEncodingAndAirDropParachute1563(t *testing.T) {
	bs := NewBattleState(180000)
	bs.ModeType = 1
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	bs.AirDrops = []AirDropPoint{{X: 500, Y: 500}}
	now := int64(10000)
	bs.StartTime = now
	bs.AirDropDueAt = now + 60000
	positions := map[uint32]*MemberPos{1: {X: 100, Y: 100}}

	// 1. Crate/instant drop uses kind == 4 << 26 (Godot _draw_item checks id >> 26 == 4)
	var crateRes TickResult
	bs.mu.Lock()
	bs.SpawnDropAtLocked(300, 300, 1.0, &crateRes)
	bs.mu.Unlock()
	if len(crateRes.AddDrops) != 1 {
		t.Fatalf("expected 1 crate drop, got %d", len(crateRes.AddDrops))
	}
	if gotKind := crateRes.AddDrops[0].DropID >> 26; gotKind != 4 {
		t.Fatalf("expected drop ID kind 4 (id>>26 == 4), got %d (id=%#x)", gotKind, crateRes.AddDrops[0].DropID)
	}

	// 2. Periodic AirDrop emits 1563 alert first, then spawns ground drop 1556 after AirDropFallDelayMS
	var airRes TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, now+60000, &airRes)
	bs.mu.Unlock()
	if len(airRes.AirDropAlerts) != 1 || airRes.AirDropAlerts[0].X != 500 || airRes.AirDropAlerts[0].Y != 500 {
		t.Fatalf("expected 1 AirDropAlert at (500,500), got %+v", airRes.AirDropAlerts)
	}
	if len(airRes.AddDrops) != 0 {
		t.Fatalf("expected drop not to land immediately while parachute falls, got %+v", airRes.AddDrops)
	}
	if gotKind := airRes.AirDropAlerts[0].DropID >> 26; gotKind != 4 {
		t.Fatalf("expected alert DropID kind 4, got %d", gotKind)
	}

	// Before landing
	var midRes TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, now+60000+AirDropFallDelayMS-100, &midRes)
	bs.mu.Unlock()
	if len(midRes.AddDrops) != 0 {
		t.Fatalf("expected no AddDrops before AirDropFallDelayMS")
	}

	// On landing
	var landRes TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, now+60000+AirDropFallDelayMS, &landRes)
	bs.mu.Unlock()
	if len(landRes.AddDrops) != 1 || landRes.AddDrops[0].DropID != airRes.AirDropAlerts[0].DropID {
		t.Fatalf("expected landed drop matching alert ID %d, got %+v", airRes.AirDropAlerts[0].DropID, landRes.AddDrops)
	}
}

func TestMobaExpPickup30110(t *testing.T) {
	bs := NewBattleState(180000)
	bs.ModeType = 1
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	bs.Drops = map[uint32]*MapDrop{
		(4 << 26) | 1: {ID: (4 << 26) | 1, Template: MobaExpPickupTemplate, X: 100, Y: 100},
	}
	positions := map[uint32]*MemberPos{1: {X: 100, Y: 100}}

	var res TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, 10000, &res)
	bs.mu.Unlock()
	if len(res.RemovedObjects) != 1 || len(res.BattleExpEvents) == 0 || bs.States[1].BattleLevel < 2 {
		t.Fatalf("expected 30110 pickup to grant 150 EXP and level up, got lvl=%d exp=%d removed=%d events=%+v",
			bs.States[1].BattleLevel, bs.States[1].BattleExp, len(res.RemovedObjects), res.BattleExpEvents)
	}

	// At level 20, 30110 must NOT be picked up
	bs.States[1].BattleLevel = 20
	bs.Drops[(4<<26)|2] = &MapDrop{ID: (4 << 26) | 2, Template: MobaExpPickupTemplate, X: 100, Y: 100}
	var res2 TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, 11000, &res2)
	bs.mu.Unlock()
	if len(res2.RemovedObjects) != 0 {
		t.Fatalf("expected level 20 tank not to consume 30110 EXP drop")
	}
}

func TestPickupShield30101SkillBypassAndRedStar30102Pierce(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	bs.AddMember(2, 1000, 2, 10000019, 150, 100)
	now := int64(50000)
	bs.Drops = map[uint32]*MapDrop{
		(4 << 26) | 1: {ID: (4 << 26) | 1, Template: 413, X: 150, Y: 100}, // 3-hit basic shield for target 2
		(4 << 26) | 2: {ID: (4 << 26) | 2, Template: 414, X: 100, Y: 100}, // Red Star (30102+30108+30109) for attacker 1
	}
	positions := map[uint32]*MemberPos{1: {X: 100, Y: 100}, 2: {X: 150, Y: 100}}

	var res TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, now, &res)
	bs.mu.Unlock()

	if bs.States[2].MapShieldHits != 3 {
		t.Fatalf("expected 3 shield hits on target 2, got %d", bs.States[2].MapShieldHits)
	}

	// Non-basic skill must NOT be blocked by 30101
	dmgSkill, immSkill := applyDefenseModifiersEx(nil, bs.States[2], 200, now, "physical", false)
	if immSkill || dmgSkill != 200 || bs.States[2].MapShieldHits != 3 {
		t.Fatalf("expected non-basic skill to bypass 30101 shield, got dmg=%d imm=%v hits=%d", dmgSkill, immSkill, bs.States[2].MapShieldHits)
	}

	// Basic attack from attacker 1 carrying 30102 (Red Star) must pierce 30101 shield
	dmgPierce, immPierce := applyDefenseModifiersEx(bs.States[1], bs.States[2], 200, now, "physical", true)
	if immPierce || dmgPierce != 200 || bs.States[2].MapShieldHits != 3 {
		t.Fatalf("expected 30102 Red Star basic attack to pierce 30101 shield, got dmg=%d imm=%v hits=%d", dmgPierce, immPierce, bs.States[2].MapShieldHits)
	}

	// Basic attack from attacker without 30102 IS absorbed by 30101
	dmgBasic, immBasic := applyDefenseModifiersEx(nil, bs.States[2], 200, now, "physical", true)
	if !immBasic || dmgBasic != 0 || bs.States[2].MapShieldHits != 2 {
		t.Fatalf("expected basic attack absorbed (hits=2), got dmg=%d imm=%v hits=%d", dmgBasic, immBasic, bs.States[2].MapShieldHits)
	}
}

func TestPickupStealth30105AndBurst106(t *testing.T) {
	bs := NewBattleState(180000)
	bs.AddMember(1, 1000, 1, 10000019, 100, 100)
	now := int64(50000)
	bs.Drops = map[uint32]*MapDrop{
		(4 << 26) | 1: {ID: (4 << 26) | 1, Template: 417, X: 100, Y: 100},
		(4 << 26) | 2: {ID: (4 << 26) | 2, Template: 106, X: 100, Y: 100},
	}
	positions := map[uint32]*MemberPos{1: {X: 100, Y: 100}}
	var res TickResult
	bs.mu.Lock()
	bs.tickDrops(positions, now, &res)
	bs.mu.Unlock()

	if _, ok := bs.States[1].ActiveBuffs[30105]; !ok {
		t.Fatalf("expected buff 30105 active after 417 pickup")
	}
	rm, ok := bs.ConsumeStealth30105(1, now)
	if !ok || !rm.Remove || rm.InstID != 30105 {
		t.Fatalf("expected ConsumeStealth30105 to remove 30105, got ok=%v rm=%+v", ok, rm)
	}
	if _, still := bs.States[1].ActiveBuffs[30105]; still {
		t.Fatalf("expected 30105 removed from ActiveBuffs")
	}

	imm, del, _ := bs.ConsumeMapAmmoShotEx(1, FireEvent{
		Template: 301100, StartX: 100, StartY: 100, DestX: 500, DestY: 100, Speed: 800, Basic: true,
	}, now)
	if len(imm) != 0 || len(del) != 2 || !del[0].SkipMapAmmo {
		t.Fatalf("expected 106 burst to return 2 delayed SkipMapAmmo shots, got imm=%d del=%d", len(imm), len(del))
	}
	// Tsubasa 386100 must skip map ammo enhancement (Python map_objects.py:366)
	immT, delT, _ := bs.ConsumeMapAmmoShotEx(1, FireEvent{
		Template: 386100, StartX: 100, StartY: 100, DestX: 500, DestY: 100, Speed: 800, Basic: true,
	}, now)
	if len(immT) != 0 || len(delT) != 0 || bs.States[1].MapAmmoRemaining != 14 {
		t.Fatalf("expected Tsubasa 386100 not to consume map ammo, got imm=%d del=%d rem=%d", len(immT), len(delT), bs.States[1].MapAmmoRemaining)
	}
}
