package game

// ============================================================================
// PvE Per-Map Configuration
//
// Derived from Python pve_chapter*.py:
//   - Per-map stage/wave sequences with spawn templates
//   - Switch/door positions and connections
//   - Crossing zones (zone-based maps Ch7-9)
//   - Escort endpoints and routes
//   - Helper NPC templates
//   - Special map hazards (lasers, turrets, saws, transport traps)
//   - Bomb puzzle layouts
// ============================================================================

// --- Stage/Spawn Definitions ---

// PveSpawnRecord defines one spawn rule within a stage.
type PveSpawnRecord struct {
	Templates []uint32 // NPC template IDs to spawn
	Count     int      // how many to spawn
	Camp      int      // 0 = enemy, 1 = allied, 2 = neutral
	Repeat    int      // -1 = infinite respawn, 0+ = additional respawns after initial
	DelayMS   int64    // delay before this spawn activates
	ZoneID    int      // trigger zone (0 = stage start, >0 = zone trigger)
}

// PveStageConfig defines one stage within a map.
type PveStageConfig struct {
	Spawns []PveSpawnRecord // spawn rules for this stage
}

// --- Switch/Door Configs ---

// PveSwitchConfig defines a switch that opens a door/barrier.
type PveSwitchConfig struct {
	SwitchZoneID int // zone trigger ID for the switch
	DoorID       int // barrier/door to open
	RequiredHits int // hits to activate (0 = single trigger)
}

// --- Crossing Zone Configs (Ch7-9 zone-based) ---

// PveCrossingConfig defines a zone trigger that activates spawns.
type PveCrossingConfig struct {
	ZoneID    int      // trigger zone
	Radius    int      // activation radius (px)
	Spawns    []uint32 // NPC templates to spawn
	SpawnCamp int      // camp for spawned NPCs
}

// --- Escort Config ---

// PveEscortConfig defines an escort mission endpoint.
type PveEscortConfig struct {
	NPCTemplate uint32  // escort NPC template
	EndX        float64 // destination X
	EndY        float64 // destination Y
	Speed       float64 // movement speed px/tick
}

// --- Factory/Spawn Point Config ---

// PveFactoryConfig defines a persistent spawn point (factory/barracks).
type PveFactoryConfig struct {
	FactoryTemplate uint32   // the factory NPC template
	SpawnTemplates  []uint32 // what it produces
	IntervalMS      int64    // spawn interval
	MaxAlive        int      // max simultaneous spawned
}

// --- Hazard Configs ---

// PveHazardType identifies a map hazard type.
type PveHazardType uint8

const (
	HazardLaser     PveHazardType = 1
	HazardSaw       PveHazardType = 2
	HazardTransport PveHazardType = 3
	HazardMine      PveHazardType = 4
	HazardAirstrike PveHazardType = 5
)

// PveHazardConfig defines one hazard instance on a map.
type PveHazardConfig struct {
	Type      PveHazardType
	X, Y      float64 // position
	Radius    int     // effect radius
	DamageHP  int     // % of max HP dealt (25 for mine, 40 for airstrike)
	CooldownMS int64  // cooldown between triggers
	Direction  int    // direction for transport pull (degrees)
}

// HazardDefaults has default parameters per type.
var HazardDefaults = map[PveHazardType]PveHazardConfig{
	HazardMine:      {Radius: 120, DamageHP: 25, CooldownMS: 1200},
	HazardAirstrike: {Radius: 192, DamageHP: 40, CooldownMS: 2000},
	HazardLaser:     {Radius: 60, DamageHP: 15, CooldownMS: 500},
	HazardSaw:       {Radius: 48, DamageHP: 20, CooldownMS: 800},
}

// --- Bomb Puzzle Config ---

// PveBombConfig defines one bomb puzzle on a map.
type PveBombConfig struct {
	BombX, BombY float64 // bomb location
	BrickCount   int     // number of bricks to destroy
	TimeoutMS    int64   // time limit for the puzzle
}

// --- Full Map Config ---

// PveMapConfig holds all per-map configuration.
type PveMapConfig struct {
	MapID     uint32
	Chapter   uint8
	Stages    []PveStageConfig     // sequential stages (nil for zone-based maps)
	Switches  []PveSwitchConfig    // door switches
	Crossings []PveCrossingConfig  // zone triggers (Ch7-9)
	Escorts   []PveEscortConfig    // escort missions
	Factories []PveFactoryConfig   // spawn factories
	Hazards   []PveHazardConfig    // map hazards
	Bombs     []PveBombConfig      // bomb puzzles
	HelperNPCs []uint32            // ally NPC templates available
	ZoneBased bool                 // true for Ch7-9 (no sequential stages)
	EscortPrereq int              // number of escorts that must complete before boss spawns
}

// pveMapConfigs holds per-map configurations for maps with special mechanics.
var pveMapConfigs = map[uint32]*PveMapConfig{
	// --- Chapter 1 ---
	204: {MapID: 204, Chapter: 1, Stages: ch1Map204Stages()},
	205: {MapID: 205, Chapter: 1, Stages: ch1Map205Stages(),
		Switches: []PveSwitchConfig{{SwitchZoneID: 10, DoorID: 1}}},
	206: {MapID: 206, Chapter: 1, Stages: ch1Map206Stages(),
		HelperNPCs: []uint32{265, 266}},

	// --- Chapter 2 ---
	211: {MapID: 211, Chapter: 2, Stages: ch2Map211Stages(),
		Switches: []PveSwitchConfig{{SwitchZoneID: 50, DoorID: 2}, {SwitchZoneID: 51, DoorID: 3}}},
	403: {MapID: 403, Chapter: 2, Stages: ch2Map403Stages(),
		Switches: []PveSwitchConfig{{SwitchZoneID: 60, DoorID: 4}, {SwitchZoneID: 61, DoorID: 5}}},

	// --- Chapter 5 ---
	502: {MapID: 502, Chapter: 5, Escorts: []PveEscortConfig{
		{NPCTemplate: 527, EndX: 1200, EndY: 800, Speed: 1.5},
	}},
	503: {MapID: 503, Chapter: 5, Escorts: []PveEscortConfig{
		{NPCTemplate: 578, EndX: 1500, EndY: 600, Speed: 1.2},
	}},

	// --- Chapter 6 ---
	602: {MapID: 602, Chapter: 6, Bombs: []PveBombConfig{
		{BombX: 800, BombY: 400, BrickCount: 4, TimeoutMS: 30000},
	}},
	603: {MapID: 603, Chapter: 6, Bombs: []PveBombConfig{
		{BombX: 600, BombY: 350, BrickCount: 5, TimeoutMS: 35000},
		{BombX: 1200, BombY: 500, BrickCount: 3, TimeoutMS: 25000},
	}},

	// --- Chapter 7 (zone-based) ---
	31201: {MapID: 31201, Chapter: 7, ZoneBased: true,
		Crossings: ch7Crossings(31201)},
	31202: {MapID: 31202, Chapter: 7, ZoneBased: true,
		Crossings: ch7Crossings(31202)},

	// --- Chapter 8 ---
	31401: {MapID: 31401, Chapter: 8, ZoneBased: true,
		Crossings: ch8Crossings(31401)},
	31402: {MapID: 31402, Chapter: 8, ZoneBased: true,
		Escorts: []PveEscortConfig{
			{NPCTemplate: 3140212, EndX: 1898, EndY: 1395, Speed: 1.0},
			{NPCTemplate: 3140212, EndX: 1088, EndY: 505, Speed: 1.0},
		},
		EscortPrereq: 2, // 2 escorts must complete before boss
		Crossings: ch8Crossings(31402)},

	// --- Chapter 9 ---
	31601: {MapID: 31601, Chapter: 9, ZoneBased: true,
		Hazards: []PveHazardConfig{
			{Type: HazardSaw, X: 500, Y: 400, Radius: 48, DamageHP: 20, CooldownMS: 800},
			{Type: HazardTransport, X: 800, Y: 300, Radius: 60, DamageHP: 0, CooldownMS: 1500, Direction: 180},
		},
		Crossings: ch9Crossings(31601)},
	31602: {MapID: 31602, Chapter: 9, ZoneBased: true,
		Escorts: []PveEscortConfig{
			{NPCTemplate: 3160203, EndX: 1026, EndY: 933, Speed: 1.0},
		},
		Hazards: []PveHazardConfig{
			{Type: HazardTransport, X: 600, Y: 500, Radius: 60, DamageHP: 0, CooldownMS: 1500, Direction: 90},
		},
		Crossings: ch9Crossings(31602)},
}

// GetPveMapConfig returns the per-map config, or nil if no special config exists.
func GetPveMapConfig(mapID uint32) *PveMapConfig {
	canon := canonicalPveMapID(mapID)
	if cfg, ok := pveMapConfigs[canon]; ok {
		return cfg
	}
	return nil
}

// --- Stage Generators ---
// These return stage definitions derived from Python STAGES dicts.

func ch1Map204Stages() []PveStageConfig {
	return []PveStageConfig{
		{Spawns: []PveSpawnRecord{{Templates: []uint32{224, 230}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{224, 230, 255}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{230, 255}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{230, 255, 260}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{255, 260}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{260, 261}, Count: 5, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{261, 263, 264}, Count: 5, Camp: 0}}},
	}
}

func ch1Map205Stages() []PveStageConfig {
	return []PveStageConfig{
		{Spawns: []PveSpawnRecord{{Templates: []uint32{224, 230}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{230, 255}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{255, 260}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{260, 261}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{261, 263}, Count: 5, Camp: 0}}},
	}
}

func ch1Map206Stages() []PveStageConfig {
	return []PveStageConfig{
		{Spawns: []PveSpawnRecord{{Templates: []uint32{224, 230}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{230, 255}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{255, 260}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{260, 261}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{261, 263}, Count: 5, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{263, 264}, Count: 5, Camp: 0}}},
	}
}

func ch2Map211Stages() []PveStageConfig {
	return []PveStageConfig{
		{Spawns: []PveSpawnRecord{{Templates: []uint32{410, 411}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{410, 411, 416}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{416, 419, 420}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{419, 420, 440}, Count: 5, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{614}, Count: 1, Camp: 0}}}, // Boss stage
	}
}

func ch2Map403Stages() []PveStageConfig {
	return []PveStageConfig{
		{Spawns: []PveSpawnRecord{{Templates: []uint32{410, 411}, Count: 3, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{411, 416}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{416, 419}, Count: 4, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{419, 440}, Count: 5, Camp: 0}}},
		{Spawns: []PveSpawnRecord{{Templates: []uint32{422}, Count: 1, Camp: 0}}}, // Boss stage
	}
}

// --- Zone-based crossing generators ---

func ch7Crossings(mapID uint32) []PveCrossingConfig {
	switch mapID {
	case 31201:
		return []PveCrossingConfig{
			{ZoneID: 100, Radius: 200, Spawns: []uint32{3120106}, SpawnCamp: 0},
			{ZoneID: 101, Radius: 150, Spawns: []uint32{3120106}, SpawnCamp: 0},
			{ZoneID: 102, Radius: 150, Spawns: []uint32{3120106}, SpawnCamp: 0},
		}
	case 31202:
		return []PveCrossingConfig{
			{ZoneID: 100, Radius: 200, Spawns: []uint32{3120209}, SpawnCamp: 0},
			{ZoneID: 101, Radius: 150, Spawns: []uint32{3120209}, SpawnCamp: 0},
		}
	default:
		return nil
	}
}

func ch8Crossings(mapID uint32) []PveCrossingConfig {
	switch mapID {
	case 31401:
		return []PveCrossingConfig{
			{ZoneID: 100, Radius: 200, Spawns: []uint32{3140111}, SpawnCamp: 0},
			{ZoneID: 101, Radius: 150, Spawns: []uint32{3140111}, SpawnCamp: 0},
		}
	case 31402:
		return []PveCrossingConfig{
			{ZoneID: 100, Radius: 200, Spawns: []uint32{3140209}, SpawnCamp: 0},
			{ZoneID: 101, Radius: 150, Spawns: []uint32{3140209}, SpawnCamp: 0},
			{ZoneID: 901, Radius: 100, Spawns: []uint32{3140212}, SpawnCamp: 1}, // escort
			{ZoneID: 902, Radius: 100, Spawns: []uint32{3140212}, SpawnCamp: 1}, // escort
		}
	default:
		return nil
	}
}

func ch9Crossings(mapID uint32) []PveCrossingConfig {
	switch mapID {
	case 31601:
		return []PveCrossingConfig{
			{ZoneID: 100, Radius: 200, Spawns: []uint32{3160111}, SpawnCamp: 0}, // Maze boss spawn zone
			{ZoneID: 101, Radius: 150, Spawns: []uint32{3160112}, SpawnCamp: 0}, // Saw traps
			{ZoneID: 102, Radius: 150, Spawns: []uint32{3160113, 3160115, 3160116}, SpawnCamp: 0}, // Teleport traps
		}
	case 31602:
		return []PveCrossingConfig{
			{ZoneID: 100, Radius: 200, Spawns: []uint32{3160211}, SpawnCamp: 0}, // Eye boss spawn zone
			{ZoneID: 301, Radius: 100, Spawns: []uint32{3160203}, SpawnCamp: 1}, // Escort NPC
		}
	default:
		return nil
	}
}
