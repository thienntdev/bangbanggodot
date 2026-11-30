package game

// ============================================================================
// PvE Chapter Configurations
//
// Derived from Python reference: pve_chapter1..8_9.py, pve_balance.py,
// pve_boss_tactics.py, pve_support.py, pve_tactics.py
//
// Python PvE is extremely complex (each chapter 8-15KB of scripts with
// geometry-driven spawn rules, door switches, hostage rescue, hazards, etc.).
// This Go version captures the **data-driven essence**:
//   - Per-chapter wave count, enemy scaling, wave timing
//   - Per-chapter boss config (HP, attack, archetype/tactics)
//   - Per-chapter special mechanics flags
//   - Map-to-chapter mapping for all 52 PvE cities
//
// The actual wave spawning uses these configs to produce chapter-appropriate
// difficulty scaling, rather than the Python's geometry-driven spawn rules
// which require the full map pve_spawns data.
// ============================================================================

// BossArchetype represents the boss combat behavior pattern.
// From Python pve_boss_tactics.py BINDINGS map.
type BossArchetype uint8

const (
	BossArchetypeDefault    BossArchetype = 0
	BossArchetypeHeavy      BossArchetype = 1 // Slow, high HP, charges player
	BossArchetypeSkirmisher BossArchetype = 2 // Mid-range, changes angle/distance
	BossArchetypeAir        BossArchetype = 3 // Flying, orbits without grounding
	BossArchetypeHunter     BossArchetype = 4 // Intercepts visible walk paths
	BossArchetypeSiege      BossArchetype = 5 // Immobile/slow, high damage
)

// ChapterWaveConfig defines enemy wave parameters for one chapter.
type ChapterWaveConfig struct {
	WaveCount      int     // number of enemy waves before boss
	EnemiesPerWave int     // base enemy count per wave (scales +1 per wave)
	BaseHP         int32   // base enemy HP for wave 1
	HPPerWave      int32   // HP increase per wave
	BaseAttack     int32   // base enemy attack for wave 1
	AttackPerWave  int32   // attack increase per wave
	WaveDelayMS    int64   // delay between waves in ms
	FireIntervalMS int64   // enemy fire interval ms
	AlertRange     int16   // enemy alert range pixels
	EnemyWidth     int16   // enemy sprite width
	EnemyHeight    int16   // enemy sprite height
	HardMultHP     float64 // HP multiplier for hard mode (from pve_balance enemy_hp_multiplier)
	HardMultAtk    float64 // Attack multiplier for hard mode (from pve_balance enemy_damage_multiplier)
}

// ChapterBossConfig defines the chapter boss parameters.
type ChapterBossConfig struct {
	BossHP         int32         // boss HP
	BossAttack     int32         // boss attack
	BossWidth      int16         // boss sprite size
	BossHeight     int16         // boss sprite size
	Archetype      BossArchetype // combat behavior from pve_boss_tactics.py
	FireIntervalMS int64         // boss fire interval ms
	AlertRange     int16         // boss detection range
	HardMultHP     float64       // HP multiplier for hard boss
	HardMultAtk    float64       // Attack multiplier for hard boss
	// Phase thresholds (HP %) from pve_boss_tactics.py RECOVERY_MS
	Phase2HP float64 // triggers phase 2 behavior at this HP %
	Phase3HP float64 // triggers phase 3 behavior at this HP %
}

// ChapterMechanic flags for special chapter mechanics.
type ChapterMechanic uint16

const (
	MechanicNone       ChapterMechanic = 0
	MechanicHostages   ChapterMechanic = 1 << iota // Ch1 map 206: rescue hostages
	MechanicDoors                                   // Ch2: door switches
	MechanicBridge                                  // Ch1 map 205: bridge trigger
	MechanicHazards                                 // Ch2+: environmental hazards (lava, saw)
	MechanicAirstrikes                              // Ch3+: periodic airstrikes
	MechanicGunClaim                                // Ch3 map 405: claim turret guns
	MechanicEscort                                  // Ch5+: escort missions
	MechanicBombPuzzle                              // Ch6+: bomb puzzles
	MechanicEyeBoss                                 // Ch9 map 31602: Eye death-ray boss
	MechanicMazeBoss                                // Ch9 map 31601: Maze chase boss
)

// PveChapterConfig holds the full config for one PvE chapter.
type PveChapterConfig struct {
	Chapter    uint8
	WaveConfig ChapterWaveConfig
	BossConfig ChapterBossConfig
	Mechanics  ChapterMechanic
}

// pveChapterConfigs holds configs for all 9 chapters.
// Data derived from Python:
//   - pve_chapter1.py: STAGES maps (204,205,203,206), easy enemies
//   - pve_chapter2.py: BOSSES={211:614, 212:625, 213:633, 401:413, 403:422}
//   - pve_chapter3.py: MAPS=(404,405,406,301,302,303)
//   - pve_chapter4.py: MAPS=(701,702,703,304,305,306)
//   - pve_chapter5.py: harder enemies, escort mechanics
//   - pve_chapter6.py: bomb puzzles, environmental hazards
//   - pve_chapter7.py: advanced boss tactics
//   - pve_chapter8_9.py: MAZE(3160111), EYE(3160211) final bosses
//   - pve_balance_config.json: enemy_hp_multiplier=1.5, enemy_damage_multiplier=1.2
var pveChapterConfigs = map[uint8]*PveChapterConfig{
	1: {
		Chapter: 1,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 3, EnemiesPerWave: 3,
			BaseHP: 800, HPPerWave: 200,
			BaseAttack: 60, AttackPerWave: 10,
			WaveDelayMS: 4000, FireIntervalMS: 1500, AlertRange: 400,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.0, HardMultAtk: 1.0, // Ch1 has no hard mode
		},
		BossConfig: ChapterBossConfig{
			BossHP: 3500, BossAttack: 100,
			BossWidth: 100, BossHeight: 100,
			Archetype: BossArchetypeDefault, FireIntervalMS: 1200, AlertRange: 480,
			HardMultHP: 1.0, HardMultAtk: 1.0,
			Phase2HP: 0.5, Phase3HP: 0.2,
		},
		Mechanics: MechanicHostages | MechanicBridge,
	},
	2: {
		Chapter: 2,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 4, EnemiesPerWave: 3,
			BaseHP: 1200, HPPerWave: 300,
			BaseAttack: 75, AttackPerWave: 15,
			WaveDelayMS: 4000, FireIntervalMS: 1400, AlertRange: 420,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python BOSSES: 211:614(heavy), 212:625(skirmisher), 213:633(air), 401:413(air), 403:422(skirmisher)
			BossHP: 5000, BossAttack: 130,
			BossWidth: 110, BossHeight: 110,
			Archetype: BossArchetypeHeavy, FireIntervalMS: 1100, AlertRange: 500,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.6, Phase3HP: 0.3,
		},
		Mechanics: MechanicDoors | MechanicHazards,
	},
	3: {
		Chapter: 3,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 5, EnemiesPerWave: 4,
			BaseHP: 1600, HPPerWave: 350,
			BaseAttack: 85, AttackPerWave: 18,
			WaveDelayMS: 3800, FireIntervalMS: 1300, AlertRange: 440,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python: 405:1437(skirmisher), 406:1430(heavy), 302:346(siege), 303:347+359(siege)
			BossHP: 7000, BossAttack: 155,
			BossWidth: 110, BossHeight: 110,
			Archetype: BossArchetypeSkirmisher, FireIntervalMS: 1050, AlertRange: 520,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.6, Phase3HP: 0.25,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes | MechanicGunClaim,
	},
	4: {
		Chapter: 4,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 5, EnemiesPerWave: 4,
			BaseHP: 2200, HPPerWave: 400,
			BaseAttack: 95, AttackPerWave: 20,
			WaveDelayMS: 3500, FireIntervalMS: 1250, AlertRange: 450,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python: 304:1331(air), 306:1332(heavy), 702:2641(heavy), 703:2610(air)
			BossHP: 9500, BossAttack: 180,
			BossWidth: 120, BossHeight: 120,
			Archetype: BossArchetypeAir, FireIntervalMS: 1000, AlertRange: 540,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.6, Phase3HP: 0.25,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes,
	},
	5: {
		Chapter: 5,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 5, EnemiesPerWave: 5,
			BaseHP: 2800, HPPerWave: 500,
			BaseAttack: 110, AttackPerWave: 22,
			WaveDelayMS: 3500, FireIntervalMS: 1200, AlertRange: 460,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python: 503:515(hunter), 506:566(skirmisher)
			BossHP: 12000, BossAttack: 200,
			BossWidth: 120, BossHeight: 120,
			Archetype: BossArchetypeHunter, FireIntervalMS: 950, AlertRange: 560,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.55, Phase3HP: 0.2,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes | MechanicEscort,
	},
	6: {
		Chapter: 6,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 5, EnemiesPerWave: 5,
			BaseHP: 3500, HPPerWave: 600,
			BaseAttack: 125, AttackPerWave: 25,
			WaveDelayMS: 3200, FireIntervalMS: 1150, AlertRange: 470,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python: 602:710(heavy), 603:715(skirmisher), 30101:3110108(skirmisher), 30102:3110211(skirmisher)
			BossHP: 15000, BossAttack: 230,
			BossWidth: 130, BossHeight: 130,
			Archetype: BossArchetypeHeavy, FireIntervalMS: 900, AlertRange: 580,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.55, Phase3HP: 0.2,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes | MechanicBombPuzzle,
	},
	7: {
		Chapter: 7,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 6, EnemiesPerWave: 5,
			BaseHP: 4200, HPPerWave: 700,
			BaseAttack: 140, AttackPerWave: 28,
			WaveDelayMS: 3000, FireIntervalMS: 1100, AlertRange: 480,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python: 31201:3120106(hunter), 31202:skirmisher
			BossHP: 20000, BossAttack: 260,
			BossWidth: 130, BossHeight: 130,
			Archetype: BossArchetypeHunter, FireIntervalMS: 850, AlertRange: 600,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.5, Phase3HP: 0.2,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes,
	},
	8: {
		Chapter: 8,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 6, EnemiesPerWave: 6,
			BaseHP: 5000, HPPerWave: 800,
			BaseAttack: 160, AttackPerWave: 30,
			WaveDelayMS: 3000, FireIntervalMS: 1050, AlertRange: 490,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			BossHP: 25000, BossAttack: 300,
			BossWidth: 140, BossHeight: 140,
			Archetype: BossArchetypeSiege, FireIntervalMS: 800, AlertRange: 620,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.5, Phase3HP: 0.15,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes | MechanicBombPuzzle,
	},
	9: {
		Chapter: 9,
		WaveConfig: ChapterWaveConfig{
			WaveCount: 6, EnemiesPerWave: 6,
			BaseHP: 6000, HPPerWave: 1000,
			BaseAttack: 180, AttackPerWave: 35,
			WaveDelayMS: 2800, FireIntervalMS: 1000, AlertRange: 500,
			EnemyWidth: 72, EnemyHeight: 72,
			HardMultHP: 1.5, HardMultAtk: 1.2,
		},
		BossConfig: ChapterBossConfig{
			// Python: MAZE=3160111 on 31601, EYE=3160211 on 31602
			// EYE: death-ray SKILL=1000150, RADIUS=300, RANGE=800, WARNING_MS=2000
			// MAZE: lifesteal, scatter weapon, three-shot burst
			// RECOVERY_MS={1:2500, 2:2300, 3:1800} — faster between attacks per phase
			// GUARD_WAVES={1:(3160201,3160210), 2:(3160210,3160202), 3:(3160201,3160202)}
			BossHP: 35000, BossAttack: 350,
			BossWidth: 150, BossHeight: 150,
			Archetype: BossArchetypeSiege, FireIntervalMS: 750, AlertRange: 650,
			HardMultHP: 1.5, HardMultAtk: 1.2,
			Phase2HP: 0.65, Phase3HP: 0.3,
		},
		Mechanics: MechanicHazards | MechanicAirstrikes | MechanicEyeBoss | MechanicMazeBoss,
	},
}

// GetPveChapterConfig returns the PvE chapter configuration for a given chapter number.
// Falls back to chapter 1 config if unknown chapter.
func GetPveChapterConfig(chapter uint8) *PveChapterConfig {
	if cfg, ok := pveChapterConfigs[chapter]; ok {
		return cfg
	}
	return pveChapterConfigs[1]
}

// GetPveChapterForMap returns the chapter number and hard-mode flag for a map ID.
// Uses the allPveCities table from pve_system.go.
func GetPveChapterForMap(mapID uint32) (chapter uint8, isHard bool) {
	meta, hard, ok := pveCityByMap(mapID)
	if !ok {
		return 1, false
	}
	return meta.Chapter, hard
}

// PveBossArchetypeForMap returns the specific boss archetype for a map.
// From Python pve_boss_tactics.py BINDINGS table.
var pveBossArchetypeByMap = map[uint32]BossArchetype{
	// Chapter 2
	211: BossArchetypeHeavy,      // boss 614
	212: BossArchetypeSkirmisher, // boss 625
	213: BossArchetypeAir,        // boss 633
	401: BossArchetypeAir,        // boss 413
	403: BossArchetypeSkirmisher, // boss 422
	// Chapter 3
	405: BossArchetypeSkirmisher, // boss 1437
	406: BossArchetypeHeavy,      // boss 1430
	302: BossArchetypeSiege,      // boss 346
	303: BossArchetypeSiege,      // boss 347+359
	// Chapter 4
	304: BossArchetypeAir,   // boss 1331
	306: BossArchetypeHeavy, // boss 1332
	702: BossArchetypeHeavy, // boss 2641
	703: BossArchetypeAir,   // boss 2610
	// Chapter 5
	503: BossArchetypeHunter,     // boss 515
	506: BossArchetypeSkirmisher, // boss 566
	// Chapter 6
	602:   BossArchetypeHeavy,      // boss 710
	603:   BossArchetypeSkirmisher, // boss 715
	30101: BossArchetypeSkirmisher, // boss 3110108
	30102: BossArchetypeSkirmisher, // boss 3110211
	// Chapter 7
	31201: BossArchetypeHunter, // boss 3120106
	// Chapter 9
	31601: BossArchetypeHunter, // MAZE boss 3160111
	31602: BossArchetypeSiege,  // EYE boss 3160211
}

// canonicalPveMapID resolves a hard-mode PvE map ID back to its normal layout ID
// so per-map override tables keyed by normal map IDs also cover hard runs.
func canonicalPveMapID(mapID uint32) uint32 {
	if meta, _, ok := pveCityByMap(mapID); ok && meta.NormalMap != 0 {
		return meta.NormalMap
	}
	return mapID
}

// lookupMapValue resolves a per-map table value for mapID, falling back to its canonical normal map.
func lookupMapValue[T any](table map[uint32]T, mapID uint32) (T, bool) {
	if v, ok := table[mapID]; ok {
		return v, true
	}
	if canonical := canonicalPveMapID(mapID); canonical != mapID {
		if v, ok := table[canonical]; ok {
			return v, true
		}
	}
	var zero T
	return zero, false
}

// PveMapWaveCount overrides the chapter default wave count for specific maps.
// From Python pve_chapter*.py STAGES definitions.
var PveMapWaveCount = map[uint32]int{
	// Chapter 1
	204: 7, 205: 5, 203: 4, 206: 6,
	// Chapter 2
	211: 5, 212: 6, 213: 5, 401: 4, 403: 5,
	// Chapter 3
	404: 5, 405: 6, 406: 5, 301: 5, 302: 6, 303: 5,
	// Chapter 4
	701: 5, 702: 6, 703: 5, 304: 5, 305: 6, 306: 5,
	// Chapter 5
	501: 5, 502: 6, 503: 5, 504: 5, 505: 6, 506: 5,
	// Chapter 6
	601: 5, 602: 6, 603: 6, 30101: 5, 30102: 6,
	// Chapter 7
	31201: 6, 31202: 6,
	// Chapter 8
	31401: 6, 31402: 6,
	// Chapter 9
	31601: 6, 31602: 6,
}

// GetWaveCountForMap returns the wave count for a given map, falling back to the chapter default.
func GetWaveCountForMap(mapID uint32, chapter uint8) int {
	if wc, ok := lookupMapValue(PveMapWaveCount, mapID); ok {
		return wc
	}
	cfg := GetPveChapterConfig(chapter)
	return cfg.WaveConfig.WaveCount
}

// PveMapQuality returns a difficulty multiplier for NPC stats on a given map.
// Python uses XML nQuality field. Maps later in a chapter are harder.
var PveMapQuality = map[uint32]float64{
	// Chapter 1 (quality 1.0-1.3)
	201: 1.0, 204: 1.0, 205: 1.1, 203: 1.2, 206: 1.3,
	// Chapter 2 (quality 1.0-1.4)
	211: 1.0, 212: 1.15, 213: 1.3, 401: 1.1, 402: 1.25, 403: 1.4,
	// Chapter 3 (quality 1.0-1.5)
	404: 1.0, 405: 1.1, 406: 1.2, 301: 1.25, 302: 1.3, 303: 1.4, 13101: 1.5,
	// Chapter 4 (quality 1.0-1.55)
	701: 1.0, 702: 1.1, 703: 1.2, 304: 1.25, 305: 1.35, 306: 1.45, 23101: 1.55,
	// Chapter 5 (quality 1.0-1.55)
	501: 1.0, 502: 1.08, 503: 1.16, 504: 1.24, 505: 1.32, 506: 1.4, 33101: 1.55,
	// Chapter 6 (quality 1.0-1.45)
	601: 1.0, 602: 1.1, 603: 1.2, 30101: 1.25, 30102: 1.35, 30103: 1.45,
	// Chapter 7 (quality 1.0-1.45)
	31201: 1.0, 31202: 1.08, 31203: 1.16, 31301: 1.24, 31302: 1.32, 31303: 1.45,
	// Chapter 8 (quality 1.0-1.45)
	31401: 1.0, 31402: 1.08, 31403: 1.16, 31501: 1.24, 31502: 1.32, 31503: 1.45,
	// Chapter 9 (quality 1.2-1.4)
	31601: 1.2, 31602: 1.4,
}

// GetMapQuality returns the per-map NPC difficulty multiplier (defaults to 1.0).
func GetMapQuality(mapID uint32) float64 {
	if q, ok := lookupMapValue(PveMapQuality, mapID); ok {
		return q
	}
	return 1.0
}

// GetNPCStats returns HP and Attack for NPCs on a given map and wave.
func GetNPCStats(mapID uint32, chapter uint8, waveIndex int, isHard bool) (hp int32, attack int32) {
	cfg := GetPveChapterConfig(chapter)
	quality := GetMapQuality(mapID)
	hp = int32(float64(cfg.WaveConfig.BaseHP+cfg.WaveConfig.HPPerWave*int32(waveIndex)) * quality)
	attack = int32(float64(cfg.WaveConfig.BaseAttack+cfg.WaveConfig.AttackPerWave*int32(waveIndex)) * quality)
	if isHard {
		hp = int32(float64(hp) * cfg.WaveConfig.HardMultHP)
		attack = int32(float64(attack) * cfg.WaveConfig.HardMultAtk)
	}
	return
}

// GetBossArchetypeForMap returns the boss archetype for a specific map,
// falling back to the chapter default.
func GetBossArchetypeForMap(mapID uint32, chapter uint8) BossArchetype {
	if arch, ok := lookupMapValue(pveBossArchetypeByMap, mapID); ok {
		return arch
	}
	cfg := GetPveChapterConfig(chapter)
	return cfg.BossConfig.Archetype
}
