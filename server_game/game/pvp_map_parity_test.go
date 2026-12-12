package game

import (
	"os"
	"path/filepath"
	"testing"
)

func testStaticDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join("..", "..", "server", "public")
	if _, err := os.Stat(filepath.Join(dir, "godot", "a", "m", "30", "map.json")); err != nil {
		t.Skipf("static map data not found at %s: %v", dir, err)
	}
	return dir
}

func setupMapBattleState(t *testing.T, mapID uint32, nowMS int64) *BattleState {
	t.Helper()
	staticDir := testStaticDir(t)
	dur, wt, mt := GetMapBattleRule(mapID)
	bs := NewBattleState(dur)
	bs.MapID = mapID
	bs.ModeType = mt
	bs.WinTarget = wt
	bs.NPCs = LoadMapNPCs(staticDir, mapID)
	bs.Flags = LoadMapFlags(staticDir, mapID)
	mw := LoadMapWalls(staticDir, mapID)
	bs.Walls = mw.BulletWalls
	bs.MoveWalls = mw.MovementWalls
	bs.MapBounds = mw.Bounds
	bs.AirDrops = LoadMapAirDrops(staticDir, mapID)
	bs.MapFeat.Portals = LoadMapPortals(staticDir, mapID)
	bs.MapFeat.Chunk9 = LoadMapChunk9Data(staticDir, mapID)
	bs.MapFeat.Zones = LoadMapZones(staticDir, mapID)
	waves, escortPts := LoadMapWaveRules(staticDir, mapID)
	bs.Mode.WaveRules = waves
	bs.Mode.EscortPath = escortPts
	bs.IntroUntil = nowMS
	bs.IntroCleared = true
	return bs
}

func TestDeathModeBO3_FullTwoRoundsAndKillIsolation(t *testing.T) {
	now := int64(1000000)
	bs := setupMapBattleState(t, 30, now)
	bs.AddMember(101, 3000, 1, 10000001, 1092, 852)
	bs.AddMember(102, 3000, 1, 10000002, 1092, 900)
	bs.AddMember(201, 3000, 2, 10000001, 1200, 852)
	bs.AddMember(202, 3000, 2, 10000002, 1200, 900)
	bs.InitModeAndMapFeatures(now)
	bs.IntroUntil = now
	bs.Mode.RoundStartAt = now
	bs.Mode.CollapseAt = now + 60000

	// 1. Kill 201 and 202 in Round 1 via direct bullet/AOE kill path:
	// ModeType == 4 MUST NOT increment bs.Scores on kills or finish the match at 2 kills!
	pos := map[uint32]*MemberPos{
		101: {X: 1092, Y: 852}, 102: {X: 1092, Y: 900},
		201: {X: 1120, Y: 852}, 202: {X: 1120, Y: 900},
	}
	bs.ApplyAreaHit(101, 1, AreaHitEvent{Shape: "circle", StartX: 1120, StartY: 870, Radius: 200, DamageMult: 100, School: "true"}, pos, now+100)
	if bs.Finished {
		t.Fatalf("expected Death Mode round 1 kills not to finish match immediately, winner=%d", bs.Winner)
	}
	if bs.Scores[1] != 0 {
		t.Fatalf("expected kill in Death Mode not to increment round score, got %+v", bs.Scores)
	}

	// Next tick enters 5s result phase and increments Scores[1] to 1 (Round 1 trophy)
	r1End := bs.TickAt(now+150, pos)
	if r1End.GameOver || bs.Finished {
		t.Fatalf("expected match to continue to round 2 after winning round 1, scores=%+v", bs.Scores)
	}
	if r1End.DeathRoundWin != 1 || bs.Scores[1] != 1 {
		t.Fatalf("expected round 1 win for camp 1, got win=%d scores=%+v", r1End.DeathRoundWin, bs.Scores)
	}

	// Still in result phase at +4000ms
	mid := bs.TickAt(now+4150, pos)
	if mid.DeathRoundStarted != nil || bs.Finished {
		t.Fatalf("expected 5s round result wait before resetting round 2")
	}

	// After 5s -> full round reset into Round 2 (HP/MP restored, round 2 started)
	r2Start := bs.TickAt(now+5200, pos)
	if r2Start.DeathRoundStarted == nil || r2Start.DeathRoundStarted.Round != 2 {
		t.Fatalf("expected Round 2 reset after 5s, got %+v", r2Start.DeathRoundStarted)
	}
	if !bs.States[201].Alive || !bs.States[202].Alive || bs.States[201].HP != bs.States[201].MaxHP {
		t.Fatalf("expected defeated enemies revived with full HP for Round 2")
	}

	// 2. Skip 3s round 2 intro, test Mine Collapse hazard at +65s (outside radius 250px from 1092,852)
	r2Now := bs.Mode.RoundStartAt
	bs.TickAt(r2Now+55000, pos) // spawns zone warning
	if !bs.Mode.CollapseWarned {
		t.Fatalf("expected mine collapse warning 5s before 60s")
	}
	pos[201] = &MemberPos{X: 1600, Y: 852} // far outside 250px
	pos[202] = &MemberPos{X: 1600, Y: 900}
	hpBefore := bs.States[201].HP
	bs.TickAt(r2Now+60500, pos)
	if bs.States[201].HP >= hpBefore {
		t.Fatalf("expected collapse hazard outside 250px to deal 2%% MaxHP damage, before=%d after=%d", hpBefore, bs.States[201].HP)
	}

	// 3. Wipe camp 2 in Round 2 -> win Round 2 (Scores[1] == 2) -> finish after 5s result phase
	bs.ApplyAreaHit(101, 1, AreaHitEvent{Shape: "circle", StartX: 1600, StartY: 870, Radius: 200, DamageMult: 100, School: "true"}, pos, r2Now+60600)
	r2End := bs.TickAt(r2Now+60650, pos)
	if r2End.DeathRoundWin != 1 || bs.Scores[1] != 2 {
		t.Fatalf("expected camp 1 to reach 2 round wins, got win=%d scores=%+v", r2End.DeathRoundWin, bs.Scores)
	}
	fin := bs.TickAt(r2Now+65700, pos)
	if !fin.GameOver || fin.Winner != 1 {
		t.Fatalf("expected BO3 match over with Winner=1 after 2 round wins, got over=%v winner=%d", fin.GameOver, fin.Winner)
	}
}

func TestDeathCityMap40_VentsRadiationAndPortals(t *testing.T) {
	now := int64(2000000)
	bs := setupMapBattleState(t, 40, now)
	bs.AddMember(101, 3000, 1, 10000001, 1092, 840)
	bs.AddMember(201, 3000, 2, 10000001, 1092, 132) // standing on Portal 1 of Map 40
	bs.InitModeAndMapFeatures(now)
	bs.IntroUntil = now
	bs.Mode.RoundStartAt = now
	bs.Mode.CollapseAt = now + 60000
	bs.Mode.DeathVentDueAt = now + 30000

	pos := map[uint32]*MemberPos{
		101: {X: 1092, Y: 840},
		201: {X: 1092, Y: 132},
	}
	res := bs.TickAt(now+100, pos)
	if len(res.PortalSyncs) == 0 {
		t.Fatalf("expected Map 40 portal cooldown sync on teleport")
	}
	if pos[201].Y == 132 {
		t.Fatalf("expected player 201 to teleport across Map 40 portal")
	}
	// Base buffs 108001..108003 applied
	for _, b := range []uint32{108001, 108002, 108003} {
		if _, ok := bs.States[101].ActiveBuffs[b]; !ok {
			t.Fatalf("expected Death City base buff %d on player 101", b)
		}
	}
	// Trigger vent spawn at +30s
	ventRes := bs.TickAt(now+30100, pos)
	if len(bs.Mode.DeathVents) == 0 || len(ventRes.AddedObjects) == 0 {
		t.Fatalf("expected Death City vents to spawn at +30s")
	}
}

func TestAllSpecialPvPMaps_ObjectivesFromRealMapJSON(t *testing.T) {
	now := int64(3000000)

	// 1. Maps 19 & 35: Robos (2100/2101) + Portals
	for _, mid := range []uint32{19, 35} {
		bs := setupMapBattleState(t, mid, now)
		bs.AddMember(101, 3000, 1, 10000001, 500, 500)
		bs.AddMember(201, 3000, 2, 10000001, 1500, 500)
		bs.InitModeAndMapFeatures(now)
		if len(bs.MapFeat.Portals) != 4 {
			t.Fatalf("map %d: expected 4 chunk-13 portals, got %d", mid, len(bs.MapFeat.Portals))
		}
		var robos int
		for _, npc := range bs.NPCs {
			if npc.PvpKind == "robo" {
				robos++
			}
		}
		if robos != 2 {
			t.Fatalf("map %d: expected 2 robos, got %d", mid, robos)
		}
	}

	// 2. Map 17: KFC Mascots (2401/2402) patrol + heal wounded ally
	bs17 := setupMapBattleState(t, 17, now)
	bs17.AddMember(101, 3000, 1, 10000001, 612, 444)
	bs17.States[101].HP = 1500
	bs17.InitModeAndMapFeatures(now)
	var mascot1 *MapNPC
	for _, npc := range bs17.NPCs {
		if npc.PvpKind == "mascot" && npc.Camp == 1 {
			mascot1 = npc
			break
		}
	}
	if mascot1 == nil {
		t.Fatalf("map 17: expected KFC Mascot camp 1")
	}
	res17 := bs17.TickAt(now+10100, map[uint32]*MemberPos{101: {X: mascot1.X, Y: mascot1.Y}})
	if bs17.States[101].HP <= 1500 || len(res17.NpcSkills) == 0 {
		t.Fatalf("map 17: expected Mascot to heal ally and emit skill 1000058, hp=%d skills=%d", bs17.States[101].HP, len(res17.NpcSkills))
	}

	// 3. Map 18: Totems (2107/2108) score +1 and respawn in 30s
	bs18 := setupMapBattleState(t, 18, now)
	bs18.AddMember(101, 3000, 1, 10000001, 1188, 1100)
	bs18.InitModeAndMapFeatures(now)
	var enemyTotem *MapNPC
	for _, npc := range bs18.NPCs {
		if npc.PvpKind == "totem" && npc.Camp == 2 {
			enemyTotem = npc
			break
		}
	}
	if enemyTotem == nil {
		t.Fatalf("map 18: expected Camp 2 Totem 2108")
	}
	bs18.ApplyAreaHit(101, 1, AreaHitEvent{Shape: "circle", StartX: enemyTotem.X, StartY: enemyTotem.Y, Radius: 100, DamageMult: 100, Basic: true, School: "physical"}, map[uint32]*MemberPos{101: {X: enemyTotem.X, Y: enemyTotem.Y - 50}}, now+100)
	if enemyTotem.Alive || bs18.Scores[1] != 1 {
		t.Fatalf("map 18: expected destroying Totem to grant +1 score, alive=%v scores=%+v", enemyTotem.Alive, bs18.Scores)
	}
	resp18 := bs18.TickAt(now+30200, map[uint32]*MemberPos{101: {X: 500, Y: 500}})
	if !enemyTotem.Alive || len(resp18.AddedNPCs) == 0 {
		t.Fatalf("map 18: expected Totem to respawn after 30s")
	}

	// 4. Maps 20 & 36: Cows/MineCarts (-1 sentinel HP) + Barns + Herding + Scoring
	for _, mid := range []uint32{20, 36} {
		bs := setupMapBattleState(t, mid, now)
		bs.AddMember(101, 3000, 1, 10000001, 0, 0)
		bs.InitModeAndMapFeatures(now)
		var cow2 *MapNPC
		var barns int
		for _, npc := range bs.NPCs {
			if npc.PvpKind == "cow" && npc.Camp == 2 {
				cow2 = npc
			} else if npc.PvpKind == "barn" {
				barns++
			}
		}
		if cow2 == nil || barns != 2 || cow2.MaxHP != -1 || len(cow2.Route) < 2 {
			t.Fatalf("map %d: expected 2 cows (-1 HP, valid route) and 2 barns, got cow=%+v barns=%d", mid, cow2, barns)
		}
		// Player 101 herds Camp-2 cow
		pos := map[uint32]*MemberPos{101: {X: cow2.X, Y: cow2.Y}}
		mvRes := bs.TickAt(now+100, pos)
		if cow2.MoveSpeed != 100 || len(mvRes.Moves) == 0 {
			t.Fatalf("map %d: expected Cow to start moving at speed 100 when herded, spd=%d moves=%d", mid, cow2.MoveSpeed, len(mvRes.Moves))
		}
	}

	// 5. Map 50: Base Robot waves (2431/2432) from real Chunk 9 rules
	bs50 := setupMapBattleState(t, 50, now)
	bs50.AddMember(101, 3000, 1, 10000001, 444, 420)
	bs50.InitModeAndMapFeatures(now)
	bs50.TickAt(now+10500, map[uint32]*MemberPos{101: {X: 444, Y: 420}})
	var baseRobots int
	for _, npc := range bs50.NPCs {
		if npc.PvpKind == "base_robot" {
			baseRobots++
		}
	}
	if baseRobots < 4 {
		t.Fatalf("map 50: expected BaseRobot wave spawns from Chunk 9 rules, got %d", baseRobots)
	}

	// 6. Map 70: Two-team BombCart (1601) Escort Race + 90% DR
	bs70 := setupMapBattleState(t, 70, now)
	bs70.AddMember(101, 3000, 1, 10000001, 396, 1620)
	bs70.AddMember(201, 3000, 2, 10000001, 396, 1620) // contested
	bs70.InitModeAndMapFeatures(now)
	var cart1, cart2 *MapNPC
	for _, npc := range bs70.NPCs {
		if npc.PvpKind == "bomb_cart" {
			if npc.Camp == 1 {
				cart1 = npc
			} else {
				cart2 = npc
			}
		}
	}
	if cart1 == nil || cart2 == nil || len(cart1.Route) < 2 || len(cart2.Route) < 2 {
		t.Fatalf("map 70: expected 2 BombCarts with routes, got %v / %v", cart1, cart2)
	}
	// Remove enemy -> cart1 moves at speed 50
	res70 := bs70.TickAt(now+100, map[uint32]*MemberPos{101: {X: cart1.X, Y: cart1.Y}, 201: {X: 1900, Y: 1900}})
	if cart1.MoveSpeed != 50 || len(res70.Moves) == 0 {
		t.Fatalf("map 70: expected Camp 1 BombCart speed 50, got %d moves=%d", cart1.MoveSpeed, len(res70.Moves))
	}

	// 7. Map 1: Maya Chieftain + Spider Nest break -> MineSpider explosion + Quest
	bs1 := setupMapBattleState(t, 1, now)
	bs1.AddMember(101, 3000, 1, 10000001, 1284, 492)
	bs1.InitModeAndMapFeatures(now)
	var nestCrate *MapNPC
	for _, npc := range bs1.NPCs {
		if npc.Type == 1 && npc.SpawnX == 0 && (npc.X-1284)*(npc.X-1284)+(npc.Y-492)*(npc.Y-492) <= 120*120 {
			nestCrate = npc
			break
		}
	}
	if nestCrate != nil {
		bs1.ApplyAreaHit(101, 1, AreaHitEvent{Shape: "circle", StartX: nestCrate.X, StartY: nestCrate.Y, Radius: 20, DamageMult: 100, Basic: true, School: "physical"}, map[uint32]*MemberPos{101: {X: 1200, Y: 492}}, now+100)
		bs1.TickAt(now+120, map[uint32]*MemberPos{101: {X: 1284, Y: 492}})
	}
	// Also test Map 21 ElectricTower + EnergyTower
	bs21 := setupMapBattleState(t, 21, now)
	bs21.AddMember(101, 3000, 1, 10000001, 540, 804)
	bs21.AddMember(201, 3000, 2, 10000001, 180, 320) // within 450px of Camp 1 ElectricTower (180,180)
	bs21.InitModeAndMapFeatures(now)
	bs21.TickAt(now+100, map[uint32]*MemberPos{101: {X: 540, Y: 804}, 201: {X: 180, Y: 320}})
	if _, ok := bs21.States[101].ActiveBuffs[10001321]; !ok {
		t.Fatalf("map 21: expected EnergyTower to grant buff 10001321 to ally 101")
	}

	// 8. Map 170: Tornadoes (3260216, -1 HP sentinel, 0 damage + lift/slow buffs) & Bonus buffs (10400231..233)
	bs170 := setupMapBattleState(t, 170, now)
	bs170.AddMember(101, 3000, 1, 10000001, 972, 588)
	bs170.InitModeAndMapFeatures(now)
	bs170.TickAt(now+100, map[uint32]*MemberPos{101: {X: 972, Y: 588}})
	if bs170.States[101].HP != 3000 {
		t.Fatalf("map 170: expected Tornado NOT to deal HP damage (Python parity), got HP=%d", bs170.States[101].HP)
	}
	for _, b := range []uint32{10400191, 10400193, 10400231, 10400232, 10400233} {
		if _, ok := bs170.States[101].ActiveBuffs[b]; !ok {
			t.Fatalf("map 170: expected buff %d on player 101", b)
		}
	}

	// 9. Map 174 (Chiến trường MOBA [Căn cứ]): 5088x5088 bounds, 26 NPCs (2 bases, 18 turrets, 6 repair boxes), ModeType=1,
	// normalized structure armor (<=100), Base immune until 1 friendly Inner Fortress (1000002/1000102) falls, 2 fountains, 3-lane waves.
	bs174 := setupMapBattleState(t, 174, now)
	if bs174.ModeType != 1 || !BaseMaps[174] || bs174.Duration != 900000 || len(bs174.MapFeat.Zones) != 2 {
		t.Fatalf("map 174: expected ModeType=1 BaseMaps=true Dur=900000 Zones=2, got ModeType=%d Base=%v Dur=%d zones=%d",
			bs174.ModeType, BaseMaps[174], bs174.Duration, len(bs174.MapFeat.Zones))
	}
	if bs174.MapBounds.Right < 5000 || bs174.MapBounds.Bottom < 5000 || len(bs174.Walls) == 0 {
		t.Fatalf("map 174: expected 5088x5088 walls/bounds, got bounds=%+v walls=%d", bs174.MapBounds, len(bs174.Walls))
	}
	if len(bs174.NPCs) != 26 {
		t.Fatalf("map 174: expected 26 static NPCs from map.json, got %d", len(bs174.NPCs))
	}
	var base174Red *MapNPC
	var inner174Red *MapNPC
	for _, npc := range bs174.NPCs {
		if (npc.Type == 3 || npc.Type == 4) && npc.Armor > 100 {
			t.Fatalf("map 174: expected normalized armor <= 100 on %d, got %d", npc.Template, npc.Armor)
		}
		if npc.Template == 1000001 {
			base174Red = npc
		}
		if npc.Template == 1000002 && inner174Red == nil {
			inner174Red = npc
		}
	}
	if base174Red == nil || inner174Red == nil {
		t.Fatalf("map 174: missing camp 1 base or inner fortress")
	}
	if !bs174.isBaseLockedByTurretsLocked(base174Red) {
		t.Fatalf("map 174: expected camp 1 base to be locked while all 3 inner fortresses live")
	}
	inner174Red.Alive = false
	if bs174.isBaseLockedByTurretsLocked(base174Red) {
		t.Fatalf("map 174: expected camp 1 base to unlock after 1 inner fortress falls")
	}
	bs174.AddMember(101, 3000, 1, 10000001, 204, 4788)
	bs174.AddMember(201, 3000, 2, 10000001, 4788, 204)
	bs174.SetMemberMP(101, 200, 1000, 0, 0)
	bs174.States[101].HP = 1500 // injured in Camp 1 fountain ([0..504, 4536..5064])
	bs174.InitModeAndMapFeatures(now)
	bs174.TickAt(now+1000, map[uint32]*MemberPos{101: {X: 204, Y: 4788}, 201: {X: 204, Y: 4788}})
	if _, ok := bs174.States[101].ActiveBuffs[10400231]; !ok {
		t.Fatalf("map 174: expected PvP bonus buff 10400231 on player 101")
	}
	if bs174.States[101].HP <= 1500 || bs174.States[101].MP <= 200 {
		t.Fatalf("map 174: expected allied fountain heal/MP regen on player 101, got HP=%d MP=%d", bs174.States[101].HP, bs174.States[101].MP)
	}
	if bs174.States[201].HP >= 3000 {
		t.Fatalf("map 174: expected Camp 1 fountain laser damage on enemy 201, got HP=%d", bs174.States[201].HP)
	}
	// Spawn Wave 0 (+10s) and Wave 1 (+45s): expect 3-lane creeps + siege mech 2547
	bs174.TickAt(now+10500, map[uint32]*MemberPos{101: {X: 204, Y: 4788}})
	bs174.TickAt(now+45500, map[uint32]*MemberPos{101: {X: 204, Y: 4788}})
	creeps174 := 0
	hasSiege174 := false
	for _, npc := range bs174.NPCs {
		if npc != nil && npc.PvpKind == "lane_creep" {
			creeps174++
			if npc.Template == 2547 {
				hasSiege174 = true
			}
		}
	}
	if creeps174 == 0 || !hasSiege174 {
		t.Fatalf("map 174: expected 3-lane creeps + siege 2547 spawned by +45s, got count=%d siege=%v", creeps174, hasSiege174)
	}

	// 10. Map 333 (Lô Cốt Pháo Đài 3C): ModeType=1, BaseMaps=true, 24 NPCs (2 bases, 6 turrets, 8 repair boxes, 8 crates),
	// Base immune until all 3 friendly rocket turrets are destroyed, Chunk 8 fountain heal/laser, Chunk 9 3-lane creep waves.
	bs333 := setupMapBattleState(t, 333, now)
	if bs333.ModeType != 1 || !BaseMaps[333] || bs333.Duration != 900000 || len(bs333.AirDrops) != 4 || len(bs333.MapFeat.Zones) != 2 {
		t.Fatalf("map 333: unexpected config ModeType=%d Base=%v Dur=%d airDrops=%d zones=%d",
			bs333.ModeType, BaseMaps[333], bs333.Duration, len(bs333.AirDrops), len(bs333.MapFeat.Zones))
	}
	if len(bs333.NPCs) != 24 {
		t.Fatalf("map 333: expected 24 static combat NPCs, got %d", len(bs333.NPCs))
	}
	bs333.AddMember(101, 3000, 1, 10000001, 324, 972)
	bs333.AddMember(201, 3000, 2, 10000001, 3540, 972)
	bs333.States[101].HP = 1500 // injured in ally fountain (Camp 1 zone x=[276..444], y=[924..1332])
	bs333.States[201].HP = 2000
	bs333.InitModeAndMapFeatures(now)

	// Locate Camp 2 Base (tpl 1019) & Camp 2 Turrets (tpl 1115)
	var base2 *MapNPC
	var turrets2 []*MapNPC
	for _, npc := range bs333.NPCs {
		if npc.Camp == 2 && npc.Type == 3 {
			base2 = npc
		} else if npc.Camp == 2 && npc.Type == 4 {
			turrets2 = append(turrets2, npc)
		}
	}
	if base2 == nil || len(turrets2) != 3 {
		t.Fatalf("map 333: expected Camp 2 base + 3 rocket turrets, got base=%v turrets=%d", base2 != nil, len(turrets2))
	}

	// Base 2 must be immune to AOE/bullet while any of its 3 turrets is alive
	bs333.ApplyAreaHit(101, 1, AreaHitEvent{
		Shape: "circle", StartX: base2.X, StartY: base2.Y, Radius: 120, DamageMult: 100, School: "true", Basic: true,
	}, map[uint32]*MemberPos{101: {X: base2.X - 60, Y: base2.Y}, 201: {X: 3540, Y: 972}}, now+100)
	if base2.HP != base2.MaxHP {
		t.Fatalf("map 333: expected Camp 2 Base immune while 3 turrets alive, got HP=%d/%d", base2.HP, base2.MaxHP)
	}

	// Destroy all 3 Camp 2 rocket turrets -> Base 2 unlocks and takes damage
	for _, tu := range turrets2 {
		tu.HP = 0
		tu.Alive = false
	}
	bs333.ApplyAreaHit(101, 1, AreaHitEvent{
		Shape: "circle", StartX: base2.X, StartY: base2.Y, Radius: 120, DamageMult: 1, School: "physical", Basic: true,
	}, map[uint32]*MemberPos{101: {X: base2.X - 60, Y: base2.Y}, 201: {X: 3540, Y: 972}}, now+200)
	if base2.HP >= base2.MaxHP {
		t.Fatalf("map 333: expected Camp 2 Base vulnerable after all 3 turrets destroyed, HP=%d/%d", base2.HP, base2.MaxHP)
	}

	// Fountain Zone tick (+1000ms): Camp 1 tank in Camp 1 fountain heals; Camp 1 tank inside Camp 2 fountain takes damage
	bs333.TickAt(now+1100, map[uint32]*MemberPos{
		101: {X: 350, Y: 1080},  // inside Camp 1 fountain -> heal
		201: {X: 350, Y: 1080},  // enemy inside Camp 1 fountain -> laser dmg
	})
	if bs333.States[101].HP <= 1500 {
		t.Fatalf("map 333: expected Camp 1 tank to heal in allied fountain, HP=%d", bs333.States[101].HP)
	}
	if bs333.States[201].HP >= 2000 {
		t.Fatalf("map 333: expected Camp 2 tank to take enemy fountain laser damage, HP=%d", bs333.States[201].HP)
	}

	// Wave 0 at +10s spawns 3-lane creeps (2543..2546); Wave 1 at +40s also spawns heavy mech 2547
	wave0 := bs333.TickAt(now+10050, map[uint32]*MemberPos{101: {X: 350, Y: 1080}, 201: {X: 3500, Y: 1080}})
	if len(wave0.AddedNPCs) != 18 {
		t.Fatalf("map 333: expected 18 lane creeps on Wave 0 (3 lanes x 2 camps x 3 creeps), got %d", len(wave0.AddedNPCs))
	}
	wave1 := bs333.TickAt(now+40050, map[uint32]*MemberPos{101: {X: 350, Y: 1080}, 201: {X: 3500, Y: 1080}})
	found2547 := false
	for _, n := range wave1.AddedNPCs {
		if n.Template == 2547 {
			found2547 = true
			break
		}
	}
	if !found2547 {
		t.Fatalf("map 333: expected siege mech 2547 spawned on Wave 1 (+40s), got %d creeps", len(wave1.AddedNPCs))
	}

	// 11. Map 334 (Trại Gỗ Rừng Thông [Tính Điểm]): ModeType=3, Duration=240s, WinTarget=25, 8 NPCs, 2 AirDrops
	bs334 := setupMapBattleState(t, 334, now)
	if bs334.ModeType != 3 || bs334.WinTarget != 25 || bs334.Duration != 240000 || len(bs334.AirDrops) != 2 || len(bs334.NPCs) != 8 {
		t.Fatalf("map 334: unexpected config ModeType=%d Win=%d Dur=%d airDrops=%d npcs=%d",
			bs334.ModeType, bs334.WinTarget, bs334.Duration, len(bs334.AirDrops), len(bs334.NPCs))
	}
	bs334.AddMember(101, 3000, 1, 10000001, 240, 660)
	bs334.InitModeAndMapFeatures(now)
	bs334.TickAt(now+100, map[uint32]*MemberPos{101: {X: 240, Y: 660}})
	if _, ok := bs334.States[101].ActiveBuffs[10400231]; !ok {
		t.Fatalf("map 334: expected PvP bonus buff 10400231 on player 101")
	}
}
