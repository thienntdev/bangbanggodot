package game

import (
	"math"
	"math/rand"
	"sort"
	"sync"
	"time"
)

// ----- Battle State -----

// ShieldBucket tracks an independent buff-linked shield (matching combat_math.py Shield).
type ShieldBucket struct {
	TemplateID       uint32
	CasterID         uint32
	Remaining        int32
	ExpiresAt        int64 // 0 = permanent until broken/removed
	StepHP           int32
	AbsorbedAccum    int32
	RemainingRewards int32
}

// MemberState tracks a member's battle HP and status.
type MemberState struct {
	HP                    int32
	MaxHP                 int32
	MP                    int32
	MaxMP                 int32
	MPRecover             int32          // passive MP gained per MPRecInterv
	MPRecInterv           int32          // passive MP regen interval in ms (default 1000)
	NextMPRegenAt         int64          // unix ms for next passive MP regen
	Shield                int32          // total current shield HP (unnamed + sum of ShieldBuckets)
	ShieldBuckets         []ShieldBucket // independent buff-linked shields sorted by expiry on damage
	Alive                 bool
	Camp                  uint8
	RespawnAt             int64  // unix ms, 0 = not respawning
	Generation            uint32 // incremented on respawn to invalidate prior-life DoT lifesteal
	Kills                 int32
	Deaths                int32
	Assists               int32
	DamageOut             int32 // total damage dealt
	DamageIn              int32 // total damage received
	TankID                uint32
	SpawnX                int16
	SpawnY                int16
	SpawnIndex            int                   // player index for spawn point selection
	RepairReadyAt         int64                 // unix ms cooldown before next HP box heal (15s)
	Cooldowns             map[uint8]int64       // slotNo -> unix ms when slot is ready again
	SlotSkillIDs          map[uint8]uint32      // slotNo -> last cast skill template ID
	DamageImmuneUntil     int64                 // unix ms until damage immunity expires
	DamageReduceUntil     int64                 // unix ms until damage reduction expires
	DamageReducePct       float64               // e.g. 0.50
	ActiveBuffs           map[uint32]ActiveBuff // active buffs/debuffs by InstID
	LastSyncSpeed         int32                 // last synced move speed (msg 1560 type 1)
	LastSyncFireMS        int32                 // last synced fire interval ms (msg 1560 type 4)
	MapAmmoTemplate       uint32                // 105 (triple spread) or 106 (rapid burst), 0 = none
	MapAmmoRemaining      int                   // remaining basic attacks with map ammo
	MapShieldHits         int                   // remaining hits blocked by pickup 413 (buff 30101)
	BaseMaxHP             int32                 // unbuffed max HP (baseline for dynamic MaxHP buffs like Na Tra Space)
	LastSyncMaxHP         int32                 // last synced max HP (msg 1560 type 3)
	BuffVersions          map[uint32]uint64     // incremented on buff apply/remove/cleanse (not natural expiry)
	BonusATK              int32
	BonusEnergyATK        int32
	BonusPctATK           float64
	BonusArmor            int32
	BonusEnergyArmor      int32
	BonusPctArmor         float64
	BonusPierce           int32
	BonusEnergyPierce     int32
	BonusCDRPct           float64
	CritRateBonus         float64
	BasicLifesteal        float64
	SkillLifesteal        float64
	HPRegenPer5S          int32
	NextHPRegenAt         int64
	TankExternalID        uint32
	TankLevel             uint8
	StthLevel             uint8
	ActiveGuildSkill      uint32
	GuildCDRPct           float64
	KillStreak            int32
	MultiKill             int32
	LastKillAt            int64
	BattleExp             uint32
	BattleLevel           uint8
	BornBuffs             []uint32
	KiritoRescueNextAt    int64  // unix ms cooldown for Kirito Bất Khuất (371101) lethal-hit immunity (persists across death)
	GhostRescueNextAt     int64  // unix ms cooldown for Ghost Rider (312101) Soul Form rescue
	LuffyPassiveNextAt    int64  // unix ms cooldown for Luffy Cao Su Thể Chất (320102) 30s immune trigger
	NightWingDodgeReadyAt int64  // unix ms cooldown for Night Wing (390103) 25% dodge passive (500ms)
	DaredevilDodgeReadyAt int64  // unix ms cooldown for Daredevil (391102) 25% projectile dodge passive (250ms)
	LedgerDamage          int32  // Daredevil 391113 1s deferred damage (75% of post-shield damage)
	LedgerHealing         int32  // Daredevil 391113 1s deferred healing (125% of incoming heal)
	LedgerSource          uint32 // Daredevil 391113 credit attacker ID if net < 0
	TauntNextStepAt       int64  // unix ms next forced walk step while taunted (BuffEffectTaunt 88)
}

// BulletFlight tracks an in-flight projectile for collision detection.
type BulletFlight struct {
	ID                   uint32
	OwnerID              uint32
	Camp                 uint8
	Template             uint32
	StartX               float64
	StartY               float64
	DestX                float64
	DestY                float64
	Speed                float64                             // pixels per second
	StartTime            int64                               // unix ms
	LifeMS               int64                               // max lifetime ms (from SkillTemplate iLifeTime or distance/speed)
	Power                float64                             // ATK at fire time (snapshot)
	School               string                              // "physical" or "energy"
	Pierce               float64                             // attacker pierce stat at fire time (snapshot)
	DamageMult           float64                             // damage multiplier for this bullet (0 means 1.0)
	Basic                bool                                // true = basic attack (eligible for crit)
	ForceCrit            bool                                // true = guaranteed critical hit
	Reflected            bool                                // true = reflected damage (cannot trigger another reflect)
	CritMultiplier       float64                             // custom crit multiplier (0 = use default 2.0)
	AllyHealMult         float64                             // if > 0, heals living allies along path by Power * AllyHealMult
	Piercing             bool                                // true = bullet passes through enemies (hits all along path)
	PierceDecay          float64                             // if > 0 and Piercing, multiply DamageMult by PierceDecay after each hit
	ThroughWalls         bool                                // true = bullet ignores static map walls
	StopAtWalls          bool                                // true = piercing bullet stops at static map walls instead of passing through
	OnlyEnemyAndMonsters bool                                // true = bullet ignores non-monster NPCs and hits only opposing tanks & combat monsters
	OnlyEnemyAndSummons  bool                                // true = bullet ignores map props, structures, and monsters; hits only opposing tanks & tank-summoned NPCs
	OnlyCombatTargets    bool                                // true = bullet skips map props/crates/non-combat scenes while hitting opposing tanks, combat monsters, structures, and summoned entities
	SkipStructures       bool                                // true = bullet does not damage structures/turrets/bases
	SkipNPCs             bool                                // true = bullet ignores all NPCs and only hits opposing tanks
	SkipNPCTemplates     []uint32                            // optional NPC template IDs skipped by bullet collision (e.g. 20017, 20006, 329303)
	StructureDmgMult     float64                             // if > 0, multiply damage against structures/turrets/bases by this factor
	IgnoreArmor          bool                                // true = ignore target armor/defense (100% armor penetration)
	IgnoreActors         bool                                // true = bullet passes through tanks/NPCs until destination or wall
	HitsWall             bool                                // true = clipped endpoint is a wall (explode on expiry)
	HitRadius            float64                             // optional custom contact radius (0 = default HitboxRadius)
	MinionDmgMult        float64                             // if > 0, multiply damage against minions (npc.Type == 6) by this factor
	TargetID             uint32                              // non-zero = homing missile tracking this target
	HomingInterceptable  bool                                // true = homing missile can be intercepted by other enemy actors (Thanh Giong Space)
	ReturnToCaster       bool                                // true = boomerang bullet steers toward OwnerID while piercing enemies
	MaxEndAt             int64                               // optional absolute expiration timestamp for ReturnToCaster bullets
	BlockEndsBullet      bool                                // true = projectile block destroys bullet immediately (even if Piercing)
	SkipProjectileBlock  bool                                // true = projectile ignores Shield/Block walls on IgnoreActors flights (e.g. Doraemon R orb)
	KeepAliveFullLife    bool                                // true = even when dist==0, keep bullet active until LifeMS expires before OnEnd
	OnEnd                func(endX, endY int16) ActionResult // optional callback when bullet reaches natural end (not blocked)
	OnBlocked            func() ActionResult                 // optional callback when projectile block/absorb ends the bullet early
	Lifesteal            float64                             // per-skill lifesteal fraction (0 = none; from crystal or skill param)
	MissingHPLifesteal   float64                             // optional missing-HP lifesteal added while alive & matching OwnerGen
	NonTankLifestealHalf bool                                // if true, non-tank NPC hits grant 0.5 * Lifesteal
	LowHPThreshold       float64                             // if > 0 and target.HP <= target.MaxHP*LowHPThreshold, multiply raw by LowHPBonusMult
	LowHPBonusMult       float64
	Budget               *VolleyBudget   // optional shared per-target raw damage cap across a volley
	PreHitBuffs          []uint32        // buffs applied before death resolution
	PreMissingPct        float64         // extra true damage = pre-hit target (MaxHP - HP) * PreMissingPct (scaled by StructureDmgMult)
	RawFixed             bool            // true = Power is already final effective raw attack
	SkipDirectDamage     bool            // true = detect impact + projectile block & emit BulletHits without direct bullet damage
	EmitNPCBulletHit     bool            // true = also emit BulletHitEvent when hitting non-prop NPC targets
	MarkBuff             uint32          // optional buff template ID on target that multiplies bullet raw damage
	MarkRequireCaster    bool            // if true, MarkBuff must be cast by OwnerID
	MarkBonusMult        float64         // raw multiplier when MarkBuff active
	MarkStackBuff        uint32          // optional buff template ID on target that scales bullet raw damage per stack
	MarkStackPerStack    float64         // raw bonus added per stack (1 + float64(Stacks)*MarkStackPerStack)
	ConsumeMarkOnHit     bool            // if true, remove MarkBuff from target on hit and mark BulletHitEvent
	ExplodeOnExpire      bool            // if true, trigger OnBulletHit at DestX/DestY when bullet expires at max range
	BlowOnEnd            bool            // if true, emit m_blowUpVec instead of m_overVec when bullet reaches natural OnEnd
	ProximityScaleRef    float64         // if > 0, multiplies bullet damage by 1 + max(0, 1 - dist(caster, target)/ProximityScaleRef)
	HitTargets           map[uint32]bool // tracks targets already hit by piercing bullets (avoid re-hit)
	ChainVisited         map[uint32]bool // Map 21 electric tower or per-cast chain lightning visited targets
	ChainHop             int             // hop index for per-cast chain skills (e.g. Thor E)
	HomingDeadStop       bool            // true = locked homing target died mid-flight; fly to death point and disappear without hitting anything else
	OwnerGen             uint32          // attacker Generation+1 when fired (0 if unset)
}

// PendingElectricZap schedules delayed true damage when buff 10001141 finishes (Map 21).
type PendingElectricZap struct {
	TriggerAt  int64
	TargetID   uint32
	AttackerID uint32
	BuffInstID uint32
}

// NpcSkillEvent emits a non-player skill visual event (e.g. KFC Mascot heal 1000058, Energy Tower 1000132).
type NpcSkillEvent struct {
	CasterID uint32
	TargetID uint32
	Template uint32
	StartX   int16
	StartY   int16
	DestX    int16
	DestY    int16
}

// BulletPos computes the bullet's current position based on elapsed time.
func (b *BulletFlight) BulletPos(nowMS int64) (float64, float64) {
	elapsed := float64(nowMS-b.StartTime) / 1000.0
	dx := b.DestX - b.StartX
	dy := b.DestY - b.StartY
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return b.StartX, b.StartY
	}
	traveled := b.Speed * elapsed
	if traveled >= dist {
		return b.DestX, b.DestY
	}
	ratio := traveled / dist
	return b.StartX + dx*ratio, b.StartY + dy*ratio
}

// IsExpired checks if bullet has exceeded its lifetime or reached destination.
func (b *BulletFlight) IsExpired(nowMS int64) bool {
	if nowMS-b.StartTime >= b.LifeMS {
		return true
	}
	// Check if reached destination
	elapsed := float64(nowMS-b.StartTime) / 1000.0
	dx := b.DestX - b.StartX
	dy := b.DestY - b.StartY
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return !b.KeepAliveFullLife
	}
	return b.Speed*elapsed >= dist
}

// ----- HP Change / Death events -----

// HpChangeEvent represents an HP change to broadcast via m_hpVec.
type HpChangeEvent struct {
	ObjID uint32
	HP    int32 // current HP (absolute, not delta)
}

// MpChangeEvent represents an MP change to broadcast via m_mpVec.
type MpChangeEvent struct {
	ObjID uint32
	MP    int32 // current MP
}

// HpDeltaEvent represents an HP delta for msg 1605 (SyncHpChange) fly text.
type HpDeltaEvent struct {
	ObjID    uint32
	Delta    int32  // negative = damage, positive = heal
	Crit     bool   // true if critical hit
	CasterID uint32 // who caused the change
}

// ShieldChangeEvent represents a shield update for m_shieldVec in 1564.
type ShieldChangeEvent struct {
	ObjID  uint32
	Shield int32 // current shield value (absolute)
}

// DeathEvent represents a death to broadcast via m_deadVec + 1566.
type DeathEvent struct {
	VictimID       uint32
	KillerID       uint32
	SkillTpl       uint32
	X, Y           int16
	MultiKill      uint8    // killer's multi-kill count (2=double, 3=triple, etc.)
	KillStreak     uint8    // killer's consecutive kill streak
	DeadStreak     uint8    // victim's death streak before this death
	FirstBlood     bool     // true if this is the first kill in the match
	AssistIDs      []uint32 // allied contributors who damaged victim within AssistWindowMS
	OniMarkCasters []uint32 // caster IDs whose active 351112 Oni mark was on victim at death
	RespawnDelayMS int64    // actual server respawn delay (scaled by AttrRespawnTime)
}

// BlownBulletEvent represents a bullet that hit something (m_blowUpVec).
type BlownBulletEvent struct {
	BulletID uint32
}

// ----- Battle Tick -----

const (
	TickIntervalMS  = 50         // 50ms = 20 ticks/sec
	HitboxRadius    = 40.0       // collision radius in pixels
	DefaultDuration = 180 * 1000 // 3 minutes in ms
	WinKills        = 25         // first to 25 kills wins
)

// RespawnDelay calculates dynamic respawn delay based on elapsed time.
// Formula from Python: min(30000, 5000 * (1 + elapsed // 120000))
// Starts at 5s, +5s every 2 minutes, capped at 30s.
func RespawnDelay(elapsedMS int64) int64 {
	periods := elapsedMS / 120000 // 2-minute periods
	if periods < 0 {
		periods = 0
	}
	delay := int64(5000) * (1 + periods)
	if delay > 30000 {
		delay = 30000
	}
	return delay
}

// AbsorbWave represents an active moving projectile-absorbing wave (e.g. Aquaman E).
type AbsorbWave struct {
	OwnerID     uint32
	Camp        uint8
	StartX      float64
	StartY      float64
	DestX       float64
	DestY       float64
	StartAt     int64
	EndAt       int64
	Radius      float64
	RequireBuff uint32
}

// DashImpact tracks an active real-time dash collision check (e.g. Saitama E).
type DashImpact struct {
	OwnerID         uint32
	Camp            uint8
	StartX          float64
	StartY          float64
	DestX           float64
	DestY           float64
	StartAt         int64
	LastAt          int64
	EndAt           int64
	Radius          float64
	RequireBuff     uint32
	IncludeMonsters bool
	SkipOnMiss      bool
	OnImpact        func(impactX, impactY, stopX, stopY int16) ActionResult
	OnImpactTarget  func(targetID uint32, impactX, impactY, stopX, stopY int16) ActionResult
}

// PendingWallSlam schedules wall-slam damage+stun when a pushed target reaches the wall.
type PendingWallSlam struct {
	TriggerAt  int64
	TargetID   uint32
	AttackerID uint32
	SkillID    uint32
	MissingPct float64
	BuffID     uint32
}

// BattleState holds all runtime battle data for a room.
type MovementStep struct {
	AtMS int64
	Dist float64
}

type MovementMarkState struct {
	OwnerID uint32
	LastX   int16
	LastY   int16
	Steps   []MovementStep
	Stage   int
	Done    bool
}

// NightWingWoundState tracks accumulated active movement distance for Night Wing 390115 wound.
type NightWingWoundState struct {
	OwnerID   uint32
	LastX     int16
	LastY     int16
	DistAccum float64
}

type BattleState struct {
	mu         sync.Mutex
	BehaviorMu sync.Mutex // serializes per-tank ActorBehavior calls across WS & DelayedAction goroutines

	StartTime      int64 // unix ms
	LastTickMS     int64 // last authoritative TickAt timestamp (ms)
	Deadline       int64 // unix ms
	Duration       int64 // ms
	Finished       bool
	SettlementSent bool   // prevent double settlement
	Winner         uint8  // 0=draw, 1=camp1, 2=camp2
	MapID          uint32 // for spawn point lookup
	ModeType       uint8  // 1=base, 2=occupy, 3=deathmatch, 4=death
	WinTarget      int32  // score/kill target to win immediately (defaults to WinKills)

	States              map[uint32]*MemberState
	Bullets             map[uint32]*BulletFlight
	AbsorbWaves         []AbsorbWave
	DashImpacts         []DashImpact
	PendingWallSlams    []PendingWallSlam
	PendingElectricZaps []PendingElectricZap
	MovementMarks       map[uint32]*MovementMarkState
	NightWingWounds     map[uint32]*NightWingWoundState
	Scores              [3]int32           // Scores[1]=camp1 kills/score, Scores[2]=camp2 kills/score
	NPCs                map[uint32]*MapNPC // destructible map objects
	Flags               []*MapFlag         // capture points for occupy maps (ModeType == 2)
	Walls               []WallRect         // solid wall blocks — bullets collide with these
	MoveWalls           []WallRect         // solid + water walls — tanks cannot move through these
	BotMoveLocked       map[uint32]bool                  // refreshed before TickBots for MoveLockable windups/channels
	FrozenCooldowns     map[uint32]*FrozenCooldownEntry  // per-target skill cooldowns/charge snapshots frozen during NoelBox captivity
	AirDrops            []AirDropPoint     // air-drop spawn positions (chunk tag 5)
	AirDropDueAt        int64              // unix ms for next periodic air drop
	PendingAirDrops     []PendingAirDrop   // air-drops currently falling by parachute (1563 sent, waiting for 1556)
	Drops               map[uint32]*MapDrop
	NextDropID          uint32
	NextBulletID        uint32

	MapBounds ArenaBounds // playable area bounds for tank clamping

	// Intro lock / kill streak tracking
	IntroUntil         int64
	IntroCleared       bool
	IntroBuffs         map[uint32][4]uint32 // charID -> [inst50353, inst336302, inst4083, inst1]
	FirstBloodDone     bool
	AssistContributors map[uint32]map[uint32]int64 // victimID -> attackerID -> lastHitAtMS

	// Mode & map-specific runtime state
	Mode    ModeState
	MapFeat MapFeatureState
	BotNav  map[uint32]*BotNavState

	// Surrender vote state
	Vote         *SurrenderVote
	VoteEndAt    int64 // unix ms when current vote expires
	VoteCooldown int64 // unix ms when next vote can start

	stopCh chan struct{}
}

// NewBattleState creates a fresh battle state.
func NewBattleState(durationMS int64) *BattleState {
	now := time.Now().UnixMilli()
	if durationMS <= 0 {
		durationMS = DefaultDuration
	}
	return &BattleState{
		StartTime:          now,
		Deadline:           now + durationMS,
		Duration:           durationMS,
		WinTarget:          WinKills,
		States:             make(map[uint32]*MemberState),
		Bullets:            make(map[uint32]*BulletFlight),
		AssistContributors: make(map[uint32]map[uint32]int64),
		stopCh:             make(chan struct{}),
	}
}

// AddMember registers a member in the battle.
func (bs *BattleState) AddMember(charID uint32, hp int32, camp uint8, tankID uint32, spawnX, spawnY int16) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	bs.States[charID] = &MemberState{
		HP:            hp,
		MaxHP:         hp,
		BaseMaxHP:     hp,
		LastSyncMaxHP: hp,
		Alive:         true,
		Camp:          camp,
		TankID:        tankID,
		SpawnX:        spawnX,
		SpawnY:        spawnY,
		Cooldowns:     make(map[uint8]int64),
	}
}

// SetMemberMP initializes a member's MP, MaxMP, and passive regen parameters.
func (bs *BattleState) SetMemberMP(charID uint32, mp, maxMP, recover, recInterv int32) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s, ok := bs.States[charID]; ok {
		s.MP = mp
		s.MaxMP = maxMP
		s.MPRecover = recover
		s.MPRecInterv = recInterv
		if recInterv > 0 {
			s.NextMPRegenAt = time.Now().UnixMilli() + int64(recInterv)
		}
	}
}

// HasEnoughMP returns true if the member has at least cost MP (always true when cost <= 0).
func (bs *BattleState) HasEnoughMP(charID uint32, cost int32) bool {
	if cost <= 0 {
		return true
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return false
	}
	return s.MP >= cost
}

// ConsumeMP deducts cost MP if available and returns (newMP, changed).
func (bs *BattleState) ConsumeMP(charID uint32, cost int32) (int32, bool) {
	if cost <= 0 {
		return 0, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.MP < cost {
		return 0, false
	}
	s.MP -= cost
	return s.MP, true
}

// AddMP adjusts a member's MP by delta (clamped to [0, MaxMP]) and returns (newMP, changed).
func (bs *BattleState) AddMP(charID uint32, delta int32) (int32, bool) {
	if delta == 0 {
		return 0, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.MaxMP <= 0 {
		return 0, false
	}
	before := s.MP
	s.MP += delta
	if s.MP < 0 {
		s.MP = 0
	} else if s.MP > s.MaxMP {
		s.MP = s.MaxMP
	}
	return s.MP, s.MP != before
}

// NormalizeCooldownSlot maps client alias slot 3 (R) to canonical cooldown slot 10.
func NormalizeCooldownSlot(slotNo uint8) uint8 {
	if slotNo == 3 {
		return 10
	}
	return slotNo
}

func normalizeCooldownSlot(slotNo uint8) uint8 {
	return NormalizeCooldownSlot(slotNo)
}

// IsSlotOnCooldown returns true if the given skill slot is still on cooldown.
func (bs *BattleState) IsSlotOnCooldown(charID uint32, slotNo uint8, nowMS int64) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.Cooldowns == nil {
		return false
	}
	return s.Cooldowns[normalizeCooldownSlot(slotNo)] > nowMS
}

// ApplyBuildBonus applies pre-battle bonuses (Crystal, Rank, Booster, Guild Skill, Skin) to a member.
func (bs *BattleState) ApplyBuildBonus(charID uint32, b BattleBuildBonus) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return
	}
	s.BonusATK = b.FlatATK
	s.BonusEnergyATK = b.FlatEnergyATK
	s.BonusPctATK = b.PctATK
	s.BonusArmor = b.FlatArmor
	s.BonusEnergyArmor = b.FlatEnergyArmor
	s.BonusPctArmor = b.PctArmor
	s.BonusPierce = b.FlatPierce
	s.BonusEnergyPierce = b.FlatEnergyPierce
	s.BonusCDRPct = b.PctCDR
	s.CritRateBonus = b.CritRateBonus
	s.BasicLifesteal = b.BasicLifesteal
	s.SkillLifesteal = b.SkillLifesteal
	s.HPRegenPer5S = b.HPRegenPer5S
	s.NextHPRegenAt = time.Now().UnixMilli() + 5000
	s.TankExternalID = b.ExternalID
	s.TankLevel = b.TankLevel
	s.StthLevel = b.StthLevel
	s.ActiveGuildSkill = b.ActiveGuildSkill
	s.GuildCDRPct = b.GuildCDRPct
	if len(b.BornBuffs) > 0 {
		s.BornBuffs = append([]uint32(nil), b.BornBuffs...)
	}
}

func (s *MemberState) tankConfig() *TankConfig {
	if s == nil {
		return nil
	}
	return GetTankConfigWithUpgrade(s.TankID, s.TankLevel, s.StthLevel)
}

// GetMemberTankConfig returns the upgrade-scaled TankConfig for charID (falls back to nil if unknown).
func (bs *BattleState) GetMemberTankConfig(charID uint32) *TankConfig {
	if bs == nil {
		return nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s := bs.States[charID]; s != nil {
		return s.tankConfig()
	}
	return nil
}

// InitIntroBuffs installs the 3s match-start lock + green square shield (50353, 336302, 4083) on all players.
func (bs *BattleState) InitIntroBuffs(durationMS int64) []BuffEvent {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	now := time.Now().UnixMilli()
	bs.IntroUntil = now + durationMS
	bs.IntroCleared = false
	bs.IntroBuffs = make(map[uint32][4]uint32, len(bs.States))
	var out []BuffEvent
	templates := [4]uint32{50353, 336302, 4083, 1}
	for id, s := range bs.States {
		s.DamageImmuneUntil = bs.IntroUntil
		var insts [4]uint32
		for idx, tpl := range templates {
			inst := tpl*1000 + id%1000
			insts[idx] = inst
			ev := BuffEvent{
				TargetID:   id,
				TemplateID: tpl,
				InstID:     inst,
				Stacks:     1,
				DurationMS: uint32(durationMS),
			}
			bs.applyBuffLocked(ev, id, now)
			out = append(out, ev)
		}
		bs.IntroBuffs[id] = insts
	}
	return out
}

// GetActiveGuildSkill returns (skillID, guildCDRPct) for charID.
func (bs *BattleState) GetActiveGuildSkill(charID uint32) (uint32, float64) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return 0, 0
	}
	return s.ActiveGuildSkill, s.GuildCDRPct
}

// ExecuteGuildActiveSkill executes a Guild Active Skill (5101xx..5115xx) and returns (ActionResult, cooldownMS).
func (bs *BattleState) ExecuteGuildActiveSkill(charID, skillID, targetID uint32, destX, destY int16, nowMS int64) (ActionResult, uint32) {
	var res ActionResult
	if skillID == 0 {
		return res, 0
	}
	prefix := skillID / 100
	lv := int(skillID % 100)
	if lv < 1 {
		lv = 1
	}

	var baseCD uint32 = 76000
	switch prefix {
	case 5103, 5104, 5109, 5110, 5112, 5113:
		baseCD = 99000
	case 5115:
		baseCD = 38000
	}
	if lv > 1 && baseCD > uint32((lv-1)*2000) {
		baseCD -= uint32((lv - 1) * 2000)
	}

	bs.mu.Lock()
	s := bs.States[charID]
	if s == nil || !s.Alive {
		bs.mu.Unlock()
		return res, 0
	}
	if s.GuildCDRPct > 0 {
		baseCD = uint32(float64(baseCD) * (1.0 - s.GuildCDRPct))
		if baseCD < 1000 {
			baseCD = 1000
		}
	}

	switch prefix {
	case 5101: // MÆ°a SÆ°Æ¡ng: heal 15% MaxHP + speed buff
		heal := int32(float64(s.MaxHP) * 0.15)
		if heal > 0 && s.HP < s.MaxHP {
			s.HP += heal
			if s.HP > s.MaxHP {
				s.HP = s.MaxHP
			}
		}
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: charID, TemplateID: 30102, DurationMS: 2000})
	case 5102: // KhiÃªn ThÃ©p: shield 10% MaxHP + 440
		res.Shields = append(res.Shields, ShieldEvent{TargetID: charID, Amount: 440, MaxHPPct: 0.10})
	case 5103: // LiÃªn Xáº¡: rapid burst ammo
		s.MapAmmoTemplate = 106
		s.MapAmmoRemaining = 5
	case 5104: // TÃ¡n Xáº¡: spread ammo
		s.MapAmmoTemplate = 105
		s.MapAmmoRemaining = 5
	case 5105: // áº¨n ThÃ¢n: stealth 12s
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: charID, TemplateID: 4301, DurationMS: 12000})
	case 5106: // Cháº£y MÃ¡u: true damage 20% MaxHP on target
		if targetID != 0 {
			if ts, ok := bs.States[targetID]; ok && ts.Alive && ts.Camp != s.Camp {
				dmg := int32(float64(ts.MaxHP) * 0.20)
				if dmg < 1 {
					dmg = 1
				}
				ts.HP -= dmg
				if ts.HP < 1 {
					ts.HP = 1
				}
			}
		}
	case 5107: // Thanh Táº©y: cleanse debuffs + 3s damage reduce
		for instID, b := range s.ActiveBuffs {
			if b.ExpiresAt > 0 && (b.TemplateID/100 == 302 || b.TemplateID/100 == 303) {
				delete(s.ActiveBuffs, instID)
			}
		}
		s.DamageReduceUntil = nowMS + 3000
		s.DamageReducePct = 0.50
	case 5108: // Suy Yáº¿u: slow + weaken target 3s
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: 30201, DurationMS: 3000})
		}
	case 5109: // Báº¥t Báº¡i: +30% damage & heal buff 6s
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: charID, TemplateID: 30103, DurationMS: 6000})
	case 5110: // Chá»›p NhoÃ¡ng: blink to DestX, DestY
		res.Moves = append(res.Moves, MoveEvent{DestX: destX, DestY: destY, Speed: 2000, MoveType: 3})
	case 5111: // BÃ£o TÃ¡p: self speed +50% 4s + AOE slow
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: charID, TemplateID: 30102, DurationMS: 4000})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape: "circle", StartX: destX, StartY: destY, DestX: destX, DestY: destY,
			Radius: 240, School: "energy", DamageMult: 0.5,
		})
	case 5112: // Kim Cang Báº¥t Hoáº¡i: 3s immune
		s.DamageImmuneUntil = nowMS + 3000
	case 5113: // Há»“i ChiÃªu Nhanh: reduce Slot 1 (E) remaining CD by 10s
		if s.Cooldowns != nil {
			if endMS, ok := s.Cooldowns[1]; ok && endMS > nowMS {
				newEnd := endMS - 10000
				if newEnd < nowMS {
					newEnd = nowMS
				}
				s.Cooldowns[1] = newEnd
			}
		}
	case 5114: // Káº¿t Liá»…u: true damage 20% missing HP to nearby enemies
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape: "circle", StartX: destX, StartY: destY, DestX: destX, DestY: destY,
			Radius: 260, School: "true", DamageMult: 1.5,
		})
	case 5115: // Trá»«ng Trá»‹: true damage 5% MaxHP on enemy player
		if targetID != 0 {
			if ts, ok := bs.States[targetID]; ok && ts.Alive && ts.Camp != s.Camp {
				dmg := int32(float64(ts.MaxHP) * 0.05)
				if dmg < 100 {
					dmg = 100
				}
				ts.HP -= dmg
				if ts.HP < 0 {
					ts.HP = 0
				}
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: 30201, DurationMS: 2000})
			}
		}
	}
	bs.mu.Unlock()
	return res, baseCD
}

// GetBuildCombatMods returns (cdrPct, basicLifesteal, skillLifesteal) for charID.
func (bs *BattleState) GetBuildCombatMods(charID uint32) (float64, float64, float64) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return 0, 0, 0
	}
	return s.BonusCDRPct, s.BasicLifesteal, s.SkillLifesteal
}

func isTurretTemplate(tpl uint32) bool {
	return tpl == 20006 || tpl == 20008 || tpl == 20018 || tpl == 20017
}

// SetSlotCooldown records the server-side cooldown expiry for a skill slot (after CDR).
// isStructureNPCLocked reports whether npc is a static/summoned structure or base/turret (not a monster/creep).
func (bs *BattleState) isStructureNPCLocked(npc *MapNPC) bool {
	if npc == nil {
		return false
	}
	if isTurretTemplate(npc.Template) || npc.Template == 353201 {
		return true
	}
	if npc.PvpKind != "" {
		switch npc.PvpKind {
		case "totem", "energy_tower", "electric_tower", "barn":
			return true
		default:
			return false
		}
	}
	return bs.Mode.PveState == nil && (npc.Type == 3 || npc.Type == 4)
}

// isSummonedTankNPCLocked reports whether npc is a destructible entity created by a tank skill/passive (e.g. Kurumi clone, Strange shadow, Kakashi wood).
func (bs *BattleState) isSummonedTankNPCLocked(npc *MapNPC) bool {
	if npc == nil || npc.MaxHP < 0 {
		return false
	}
	if isTurretTemplate(npc.Template) || npc.Template == 353201 {
		return false
	}
	return npc.Type == 5 && (npc.OwnerID != 0 || npc.PvpKind == "shadow" || npc.PvpKind == "clone")
}

// isMonsterNPCLocked reports whether npc is a combat monster/minion/boss (excluding turrets, bases, obstacles, repair boxes, and totems).
func (bs *BattleState) isMonsterNPCLocked(npc *MapNPC) bool {
	if npc == nil || npc.MaxHP < 0 {
		return false
	}
	if isTurretTemplate(npc.Template) || npc.Template == 353201 || npc.Template == 329303 || npc.Template == 368402 {
		return false
	}
	if npc.PvpKind != "" {
		switch npc.PvpKind {
		case "lane_creep", "base_robot", "robo", "chieftain", "mine_spider", "mascot":
			return true
		default:
			return false
		}
	}
	if bs.Mode.PveState != nil {
		return npc.Type == 3 || npc.Type == 4 || npc.Type == 6 || npc.Type == 7
	}
	return npc.Type == 7 || (npc.Type == 6 && npc.Template == 20011)
}

func (bs *BattleState) isCombatTargetNPCLocked(npc *MapNPC) bool {
	if npc == nil || npc.MaxHP <= 0 {
		return false
	}
	if npc.Template == 329303 || npc.Template == 353201 || npc.Template == 368402 || npc.PvpKind == "barn" || npc.PvpKind == "tornado" || npc.PvpKind == "cow" {
		return false
	}
	return npc.Type == 3 || npc.Type == 4 || npc.Type == 6 || npc.Type == 7 || bs.isMonsterNPCLocked(npc) || bs.isSummonedTankNPCLocked(npc) || isTurretTemplate(npc.Template)
}

// GetNPCSnapshots returns a lightweight position/health snapshot of living NPCs (turrets, bases, minions, PvP NPCs).
func (bs *BattleState) GetNPCSnapshots() []ActorPosSnapshot {
	if bs == nil {
		return nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	now := bs.LastTickMS
	if now == 0 {
		now = time.Now().UnixMilli()
	}
	return bs.getNPCSnapshotsAtLocked(now)
}

// GetNPCSnapshotsAt returns NPC snapshots evaluated at an explicit timestamp nowMS.
func (bs *BattleState) GetNPCSnapshotsAt(nowMS int64) []ActorPosSnapshot {
	if bs == nil {
		return nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.getNPCSnapshotsAtLocked(nowMS)
}

func (bs *BattleState) getNPCSnapshotsAtLocked(nowMS int64) []ActorPosSnapshot {
	if len(bs.NPCs) == 0 {
		return nil
	}
	snaps := make([]ActorPosSnapshot, 0, len(bs.NPCs))
	for _, npc := range bs.NPCs {
		if npc == nil || npc.MaxHP < 0 {
			continue
		}
		if npc.Type != 3 && npc.Type != 4 && npc.Type != 6 && npc.Type != 7 && npc.PvpKind == "" {
			continue
		}
		moveBlocked, attackBlocked, speedScale := CalcNPCMotionStateLocked(npc, nowMS)
		snaps = append(snaps, ActorPosSnapshot{
			ID:             npc.ID,
			Camp:           npc.Camp,
			X:              npc.X,
			Y:              npc.Y,
			HP:             npc.HP,
			MaxHP:          npc.MaxHP,
			Alive:          npc.Alive,
			Untargetable:   npc.Untargetable || npc.DamageImmune || bs.isBaseLockedByTurretsLocked(npc),
			IsStructure:    !bs.isMonsterNPCLocked(npc),
			IsCombatTarget: bs.isCombatTargetNPCLocked(npc),
			MoveBlocked:    moveBlocked,
			AttackBlocked:  attackBlocked,
			SpeedScale:     speedScale,
		})
	}
	return snaps
}

// GetEffectiveCDRPct returns the actor's effective cooldown reduction fraction [0, 1] (mode level rate + build CDR).
func (bs *BattleState) GetEffectiveCDRPct(charID uint32) float64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return 0
	}
	var levelRate float64
	if bs.ModeType == 1 && s.BattleLevel >= 1 && s.BattleLevel <= 20 {
		levelRate = baseModeLevelTable[s.BattleLevel].CdrRate
	}
	cdr := levelRate + s.BonusCDRPct
	if cdr < 0 {
		return 0
	}
	if cdr > 1 {
		return 1
	}
	return cdr
}

// GetEffectiveFireIntervalMS returns the actor's current basic-attack interval (ms) after attack-speed modifiers and game pace.
func (bs *BattleState) GetEffectiveFireIntervalMS(charID uint32, nowMS int64) uint32 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return GetGamePace().ScaleFireRateMS(500)
	}
	base := int32(500)
	if cfg := s.tankConfig(); cfg != nil && cfg.FireRateMS > 0 {
		base = int32(cfg.FireRateMS)
	}
	iv := CalcFireIntervalLocked(s, base, nowMS)
	if iv < 1 {
		iv = 1
	}
	return GetGamePace().ScaleFireRateMS(uint32(iv))
}

// SetSlotSkillID records the skill template ID associated with a skill slot (for wire cooldown restore).
func (bs *BattleState) SetSlotSkillID(charID uint32, slotNo uint8, skillID uint32) {
	if bs == nil || charID == 0 || skillID == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s, ok := bs.States[charID]; ok {
		if s.SlotSkillIDs == nil {
			s.SlotSkillIDs = make(map[uint8]uint32)
		}
		s.SlotSkillIDs[normalizeCooldownSlot(slotNo)] = skillID
	}
}

// GetSlotSkillID returns the last recorded skill template ID for charID's slotNo.
func (bs *BattleState) GetSlotSkillID(charID uint32, slotNo uint8) uint32 {
	if bs == nil || charID == 0 {
		return 0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s := bs.States[charID]; s != nil && s.SlotSkillIDs != nil {
		return s.SlotSkillIDs[normalizeCooldownSlot(slotNo)]
	}
	return 0
}

// SetSlotCooldownExact records a slot cooldown without applying CDR scaling (e.g. slot 0 or fixed stack recast delay).
func (bs *BattleState) SetSlotCooldownExact(charID uint32, slotNo uint8, cooldownMS uint32, nowMS int64) {
	if cooldownMS == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return
	}
	if s.Cooldowns == nil {
		s.Cooldowns = make(map[uint8]int64)
	}
	s.Cooldowns[normalizeCooldownSlot(slotNo)] = nowMS + int64(cooldownMS)
}

func (bs *BattleState) SetSlotCooldown(charID uint32, slotNo uint8, cooldownMS uint32, nowMS int64) {
	if cooldownMS == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok {
		return
	}
	effCD := cooldownMS
	if slotNo != 0 {
		var levelRate float64
		if bs.ModeType == 1 && s.BattleLevel >= 1 && s.BattleLevel <= 20 {
			levelRate = baseModeLevelTable[s.BattleLevel].CdrRate
		}
		cdr := levelRate + s.BonusCDRPct
		if cdr > 0 {
			factor := 1.0 - cdr
			if factor < 0 {
				factor = 0
			}
			effCD = uint32(math.Round(float64(cooldownMS) * factor))
		}
	}
	if s.Cooldowns == nil {
		s.Cooldowns = make(map[uint8]int64)
	}
	s.Cooldowns[normalizeCooldownSlot(slotNo)] = nowMS + int64(effCD)
}

// ClearSlotCooldown resets the server-side cooldown for a skill slot (e.g. E recast bypass).
func (bs *BattleState) ClearSlotCooldown(charID uint32, slotNo uint8) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.Cooldowns == nil {
		return
	}
	delete(s.Cooldowns, normalizeCooldownSlot(slotNo))
}

// IsIntroLocked returns true during the 3-second pre-battle intro lock.
func (bs *BattleState) IsIntroLocked(nowMS int64) bool {
	return nowMS < bs.StartTime+3000
}

// StartUnix returns the battle start timestamp in unix seconds.
func (bs *BattleState) StartUnix() uint32 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.StartTime <= 0 {
		return uint32(time.Now().Unix())
	}
	return uint32(bs.StartTime / 1000)
}

// SnapshotNPCs returns a copy of all map NPCs/towers/bases for rejoin synchronization.
func (bs *BattleState) SnapshotNPCs() []MapNPC {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if len(bs.NPCs) == 0 {
		return nil
	}
	out := make([]MapNPC, 0, len(bs.NPCs))
	for _, n := range bs.NPCs {
		if n != nil {
			out = append(out, *n)
		}
	}
	return out
}

// SnapshotFlags returns the current occupy flag states for rejoin synchronization.
func (bs *BattleState) SnapshotFlags() []FlagWireEvent {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if len(bs.Flags) == 0 {
		return nil
	}
	now := time.Now().UnixMilli()
	out := make([]FlagWireEvent, 0, len(bs.Flags))
	for _, f := range bs.Flags {
		if f == nil {
			continue
		}
		var progress int32
		if f.CaptureCamp != 0 && f.CaptureStartedAt > 0 && f.CaptureMS > 0 {
			p := int32((now - f.CaptureStartedAt) * 100 / f.CaptureMS)
			if p > 100 {
				p = 100
			} else if p < 0 {
				p = 0
			}
			progress = p
		}
		out = append(out, FlagWireEvent{
			Index:    f.Index,
			Camp:     f.Camp,
			Locked:   f.Locked,
			Progress: progress,
		})
	}
	return out
}

// SnapshotDrops returns all currently uncollected map drops for rejoin synchronization.
func (bs *BattleState) SnapshotDrops() []MapDrop {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if len(bs.Drops) == 0 {
		return nil
	}
	out := make([]MapDrop, 0, len(bs.Drops))
	for _, d := range bs.Drops {
		if d != nil {
			out = append(out, *d)
		}
	}
	return out
}

// SnapshotBuffs returns active buffs for memberID that have not expired at nowMS.
func (bs *BattleState) SnapshotBuffs(memberID uint32, nowMS int64) []ActiveBuff {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[memberID]
	if s == nil || len(s.ActiveBuffs) == 0 {
		return nil
	}
	out := make([]ActiveBuff, 0, len(s.ActiveBuffs))
	for _, b := range s.ActiveBuffs {
		if b.ExpiresAt == 0 || b.ExpiresAt > nowMS {
			out = append(out, b)
		}
	}
	return out
}

// AddSummonedNPC registers a temporary destructible summoned NPC (e.g. Strange Shadow 357201) into bs.NPCs.
func (bs *BattleState) AddSummonedNPC(id, template uint32, x, y int16, hp, maxHP, armor, eArmor int32, camp uint8, ownerID uint32, pvpKind string) {
	if bs == nil || id == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*MapNPC)
	}
	if hp <= 0 {
		hp = 1
	}
	if maxHP < hp {
		maxHP = hp
	}
	bs.NPCs[id] = &MapNPC{
		ID:          id,
		Template:    template,
		X:           x,
		Y:           y,
		HP:          hp,
		MaxHP:       maxHP,
		Width:       72,
		Height:      72,
		Type:        5,
		Alive:       true,
		Camp:        camp,
		OwnerID:     ownerID,
		Armor:       armor,
		EnergyArmor: eArmor,
		PvpKind:     pvpKind,
		NoRespawn:   true,
	}
}

// SetNPCIncomingDmgMult sets an incoming damage multiplier (e.g. 2.0 for Kurumi clone 370404) on a MapNPC.
func (bs *BattleState) SetNPCIncomingDmgMult(id uint32, mult float64) {
	if bs == nil || id == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if npc, ok := bs.NPCs[id]; ok && npc != nil {
		npc.IncomingDmgMult = mult
	}
}

// SetNPCDecay configures periodic 1s HP decay for a summoned MapNPC (e.g. 2% MaxHP/sec on Hulu turret 20017).
func (bs *BattleState) SetNPCDecay(id uint32, pctPerSec float64, nowMS int64) {
	if bs == nil || id == 0 || pctPerSec <= 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if npc, ok := bs.NPCs[id]; ok && npc != nil {
		npc.DecayPctPerSec = pctPerSec
		npc.DecayNextAt = nowMS + 1000
	}
}

// RemoveNPC removes a temporary summoned NPC (e.g. expired/consumed Strange Shadow) from bs.NPCs.
func (bs *BattleState) RemoveNPC(id uint32) {
	if bs == nil || id == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.NPCs != nil {
		if npc, ok := bs.NPCs[id]; ok && npc != nil {
			npc.Alive = false
			delete(bs.NPCs, id)
		}
	}
}

// SetNPCMove starts linear motion or stops/snaps a living MapNPC in BattleState.
func (bs *BattleState) SetNPCMove(id uint32, destX, destY, speed int16, moveType uint8, nowMS int64) {
	if bs == nil || id == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.NPCs == nil {
		return
	}
	npc, ok := bs.NPCs[id]
	if !ok || npc == nil || !npc.Alive {
		return
	}
	if moveType == 5 {
		npc.X = destX
		npc.Y = destY
		npc.MoveSpeed = 0
		npc.MoveStartAt = 0
		npc.MoveEndAt = 0
		return
	}
	if speed <= 0 {
		if npc.MoveSpeed > 0 {
			bs.advanceNpcLinearMotionLocked(npc, nowMS)
		}
		npc.MoveSpeed = 0
		npc.MoveStartAt = 0
		npc.MoveEndAt = 0
		return
	}
	if npc.MoveSpeed > 0 {
		bs.advanceNpcLinearMotionLocked(npc, nowMS)
	}
	dist := math.Hypot(float64(destX-npc.X), float64(destY-npc.Y))
	if dist < 1 {
		npc.X = destX
		npc.Y = destY
		npc.MoveSpeed = 0
		npc.MoveStartAt = 0
		npc.MoveEndAt = 0
		return
	}
	dur := int64(math.Round(dist * 1000.0 / float64(speed)))
	if dur < 50 {
		dur = 50
	}
	npc.MoveStartX = npc.X
	npc.MoveStartY = npc.Y
	npc.MoveDestX = destX
	npc.MoveDestY = destY
	npc.MoveStartAt = nowMS
	npc.MoveEndAt = nowMS + dur
	npc.MoveSpeed = speed
}

// GetActiveCooldowns returns slot -> endTimeMS for all skill slots still on cooldown at nowMS.
func (bs *BattleState) GetActiveCooldowns(memberID uint32, nowMS int64) map[uint8]int64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[memberID]
	if s == nil || len(s.Cooldowns) == 0 {
		return nil
	}
	out := make(map[uint8]int64)
	for slot, endMS := range s.Cooldowns {
		if endMS > nowMS {
			out[slot] = endMS
		}
	}
	return out
}

// FrozenCooldownEntry holds remaining skill cooldown durations and optional behavior stack snapshot
// frozen when a combatant enters NoelBox (329303).
type FrozenCooldownEntry struct {
	Slots      map[uint8]int64
	SlotSkills map[uint8]uint32
	BehSnap    interface{}
}

// FreezeActorCooldowns captures active skill slot cooldowns and optional behavior charge snapshot for targetID.
func (bs *BattleState) FreezeActorCooldowns(targetID uint32, behSnap interface{}, nowMS int64) {
	if bs == nil || targetID == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.FrozenCooldowns == nil {
		bs.FrozenCooldowns = make(map[uint32]*FrozenCooldownEntry)
	}
	slots := make(map[uint8]int64)
	slotSkills := make(map[uint8]uint32)
	if s := bs.States[targetID]; s != nil && len(s.Cooldowns) > 0 {
		for slot, endMS := range s.Cooldowns {
			if endMS > nowMS {
				slots[slot] = endMS - nowMS
				if s.SlotSkillIDs != nil {
					if sid := s.SlotSkillIDs[slot]; sid != 0 {
						slotSkills[slot] = sid
					}
				}
			}
		}
	}
	bs.FrozenCooldowns[targetID] = &FrozenCooldownEntry{
		Slots:      slots,
		SlotSkills: slotSkills,
		BehSnap:    behSnap,
	}
}

// PopFrozenActorCooldowns restores targetID's previously frozen slot cooldowns starting from nowMS.
func (bs *BattleState) PopFrozenActorCooldowns(targetID uint32, nowMS int64) (map[uint8]int64, interface{}, bool) {
	if bs == nil || targetID == 0 {
		return nil, nil, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.FrozenCooldowns == nil {
		return nil, nil, false
	}
	entry, ok := bs.FrozenCooldowns[targetID]
	if !ok || entry == nil {
		return nil, nil, false
	}
	delete(bs.FrozenCooldowns, targetID)
	s := bs.States[targetID]
	if s == nil || !s.Alive {
		return nil, nil, false
	}
	restored := make(map[uint8]int64, len(entry.Slots))
	if s.Cooldowns == nil {
		s.Cooldowns = make(map[uint8]int64, len(entry.Slots))
	}
	for slot, rem := range entry.Slots {
		if rem > 0 {
			endMS := nowMS + rem
			s.Cooldowns[slot] = endMS
			restored[slot] = endMS
			if sid := entry.SlotSkills[slot]; sid != 0 {
				if s.SlotSkillIDs == nil {
					s.SlotSkillIDs = make(map[uint8]uint32)
				}
				s.SlotSkillIDs[slot] = sid
			}
		}
	}
	return restored, entry.BehSnap, true
}

// SetDamageImmune grants temporary damage immunity to charID.
func (bs *BattleState) SetDamageImmune(charID uint32, durationMS int64, nowMS int64) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s, ok := bs.States[charID]; ok {
		if durationMS <= 0 {
			s.DamageImmuneUntil = 0
			return
		}
		until := nowMS + durationMS
		if until > s.DamageImmuneUntil {
			s.DamageImmuneUntil = until
		}
	}
}

// SetDamageReduce grants temporary % damage reduction to charID.
func (bs *BattleState) SetDamageReduce(charID uint32, pct float64, durationMS int64, nowMS int64) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s, ok := bs.States[charID]; ok {
		s.DamageReducePct = pct
		s.DamageReduceUntil = nowMS + durationMS
	}
}

// GetEffectivePhysAttack returns charID's current physical Attack including TankConfig, build bonuses, and buffs.
func (bs *BattleState) GetEffectivePhysAttack(charID uint32, nowMS int64) float64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.getEffectivePhysAttackLocked(charID, nowMS)
}

func (bs *BattleState) getEffectivePhysAttackLocked(charID uint32, nowMS int64) float64 {
	s, ok := bs.States[charID]
	if !ok {
		return 0
	}
	base := 0.0
	if cfg := s.tankConfig(); cfg != nil {
		base = cfg.Combat.Attack
	}
	val := (base+float64(s.BonusATK))*(1+s.BonusPctATK+AttrBonusLocked(s, nowMS, AttrAllAtk, AttrPhysAtk)) + AttrFlatBonusLocked(s, nowMS, AttrAllAtk, AttrPhysAtk) + AttrLoanFlatBonusLocked(s, nowMS, AttrAllAtk)
	if val < 0 {
		return 0
	}
	return val
}

// GetEffectiveEnergyAttack returns charID's current EnergyAtk including TankConfig, build bonuses, and buffs.
func (bs *BattleState) GetEffectiveEnergyAttack(charID uint32, nowMS int64) float64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.getEffectiveEnergyAttackLocked(charID, nowMS)
}

func (bs *BattleState) getEffectiveEnergyAttackLocked(charID uint32, nowMS int64) float64 {
	s, ok := bs.States[charID]
	if !ok {
		return 0
	}
	base := 0.0
	if cfg := s.tankConfig(); cfg != nil {
		base = cfg.Combat.EnergyAtk
	}
	return (base+float64(s.BonusEnergyATK))*(1+s.BonusPctATK+AttrBonusLocked(s, nowMS, AttrAllAtk, AttrEnergyAtk)) + AttrFlatBonusLocked(s, nowMS, AttrAllAtk, AttrEnergyAtk)
}

func getEffectiveArmorLocked(s *MemberState, energy bool, nowMS int64) float64 {
	if s == nil {
		return 0
	}
	var base, bonusFlat float64
	armorParam := AttrPhysArmor
	if cfg := s.tankConfig(); cfg != nil {
		if energy {
			base = cfg.Combat.EnergyDef
		} else {
			base = cfg.Combat.Armor
		}
	}
	if energy {
		armorParam = AttrEnergyArmor
		bonusFlat = float64(s.BonusEnergyArmor)
	} else {
		bonusFlat = float64(s.BonusArmor)
	}
	pct := s.BonusPctArmor + AttrBonusLocked(s, nowMS, AttrAllArmor, armorParam)
	var loan float64
	if !energy {
		loan = AttrLoanFlatBonusLocked(s, nowMS, AttrAllArmor)
	}
	return (base+bonusFlat)*(1+pct) + AttrFlatBonusLocked(s, nowMS, AttrAllArmor, armorParam) + loan
}

// GetEffectivePhysArmor returns charID's current physical Armor including TankConfig, build bonuses, and buffs.
func (bs *BattleState) GetEffectivePhysArmor(charID uint32, nowMS int64) float64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return getEffectiveArmorLocked(bs.States[charID], false, nowMS)
}

// GetEffectiveEnergyArmor returns charID's current EnergyDef including TankConfig, build bonuses, and buffs.
func (bs *BattleState) GetEffectiveEnergyArmor(charID uint32, nowMS int64) float64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return getEffectiveArmorLocked(bs.States[charID], true, nowMS)
}

// AddShield adds (or subtracts when negative) shield HP to charID and returns the new shield total.
func (bs *BattleState) AddShield(charID uint32, amount int32, maxHPPct float64) (int32, bool) {
	return bs.AddShieldAt(charID, amount, maxHPPct, time.Now().UnixMilli())
}

// AddShieldAt adds (or subtracts when negative) shield HP to charID at nowMS and returns the new shield total.
func (bs *BattleState) AddShieldAt(charID uint32, amount int32, maxHPPct float64, nowMS int64) (int32, bool) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || (amount >= 0 && maxHPPct >= 0 && hasActiveBuffTemplateLocked(s, 329304, nowMS)) {
		return 0, false
	}
	add := amount
	if maxHPPct != 0 {
		add += int32(math.Round(float64(s.MaxHP) * maxHPPct))
	}
	if add == 0 {
		return s.Shield, false
	}
	if add < 0 {
		if s.Shield <= 0 {
			return 0, false
		}
		reduce := -add
		if reduce >= s.Shield {
			s.Shield = 0
			s.ShieldBuckets = nil
			return 0, true
		}
		named := sumShieldBuckets(s.ShieldBuckets)
		unnamed := s.Shield - named
		if unnamed >= reduce {
			s.Shield -= reduce
			return s.Shield, true
		}
		left := reduce - unnamed
		kept := s.ShieldBuckets[:0]
		for _, b := range s.ShieldBuckets {
			if left > 0 {
				if b.Remaining <= left {
					left -= b.Remaining
					continue
				}
				b.Remaining -= left
				left = 0
			}
			kept = append(kept, b)
		}
		s.ShieldBuckets = kept
		s.Shield = sumShieldBuckets(s.ShieldBuckets)
		return s.Shield, true
	}
	if add > 0 {
		add = applyShieldReductionLocked(s, add, nowMS)
		if add <= 0 {
			return s.Shield, false
		}
	}
	s.Shield += add
	return s.Shield, true
}

func applyShieldReductionLocked(s *MemberState, add int32, nowMS int64) int32 {
	if s == nil || add <= 0 {
		return add
	}
	if hasActiveBuffTemplateLocked(s, 382213, nowMS) {
		return 0
	}
	scale := 1.0
	if hasActiveBuffTemplateLocked(s, 321114, nowMS) ||
		hasActiveBuffTemplateLocked(s, 375309, nowMS) ||
		hasActiveBuffTemplateLocked(s, 376421, nowMS) ||
		hasActiveBuffTemplateLocked(s, 356322, nowMS) ||
		hasActiveBuffTemplateLocked(s, 485322, nowMS) ||
		hasActiveBuffTemplateLocked(s, 486322, nowMS) {
		scale *= 0.5
	}
	if hasActiveBuffTemplateLocked(s, 361112, nowMS) {
		scale *= 0.7
	}
	if scale == 1.0 {
		return add
	}
	return int32(math.Round(float64(add) * scale))
}

// AddNamedShield registers or replaces an independent buff-linked shield bucket on charID and updates total Shield.
func (bs *BattleState) AddNamedShield(charID, templateID uint32, amount int32, maxHPPct float64, durationMS uint32, nowMS int64) (int32, bool) {
	return bs.AddNamedShieldEx(charID, 0, templateID, amount, maxHPPct, durationMS, 0, 0, nowMS)
}

// AddNamedShieldEx registers or replaces an independent buff-linked shield bucket with optional absorb-reward tracking.
func (bs *BattleState) AddNamedShieldEx(charID, casterID, templateID uint32, amount int32, maxHPPct float64, durationMS uint32, stepHP, maxRewards int32, nowMS int64) (int32, bool) {
	if templateID == 0 {
		return bs.AddShield(charID, amount, maxHPPct)
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || !s.Alive || hasActiveBuffTemplateLocked(s, 329304, nowMS) {
		return 0, false
	}
	add := amount
	if maxHPPct != 0 {
		add += int32(math.Round(float64(s.MaxHP) * maxHPPct))
	}
	if add > 0 {
		add = applyShieldReductionLocked(s, add, nowMS)
	}
	if add <= 0 {
		return s.Shield, false
	}
	prevNamed := sumShieldBuckets(s.ShieldBuckets)
	unnamed := s.Shield - prevNamed
	if unnamed < 0 {
		unnamed = 0
	}
	var expiresAt int64
	if durationMS > 0 {
		expiresAt = nowMS + int64(durationMS)
	} else if tpl, hasTpl := GetBuffTemplate(templateID); hasTpl && tpl.PersistTime > 0 {
		expiresAt = nowMS + int64(tpl.PersistTime)
	}
	kept := make([]ShieldBucket, 0, len(s.ShieldBuckets)+1)
	for _, b := range s.ShieldBuckets {
		if b.TemplateID == templateID || b.Remaining <= 0 || (b.ExpiresAt > 0 && nowMS >= b.ExpiresAt) {
			continue
		}
		kept = append(kept, b)
	}
	kept = append(kept, ShieldBucket{
		TemplateID:       templateID,
		CasterID:         casterID,
		Remaining:        add,
		ExpiresAt:        expiresAt,
		StepHP:           stepHP,
		RemainingRewards: maxRewards,
	})
	s.ShieldBuckets = kept
	s.Shield = unnamed + sumShieldBuckets(kept)
	return s.Shield, true
}

// HasNamedShield reports whether charID has an active ShieldBucket for templateID with Remaining > 0.
func (bs *BattleState) HasNamedShield(charID, templateID uint32, nowMS int64) bool {
	if bs == nil || templateID == 0 {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s := bs.States[charID]
	if s == nil {
		return false
	}
	for _, b := range s.ShieldBuckets {
		if b.TemplateID == templateID && b.Remaining > 0 && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
			return true
		}
	}
	return false
}

// GetMemberShield returns a member's current total Shield HP safely.
func (bs *BattleState) GetMemberShield(charID uint32) int32 {
	if bs == nil {
		return 0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s := bs.States[charID]; s != nil {
		return s.Shield
	}
	return 0
}

// ConvertNamedShieldToHP converts up to amount+MaxHP*maxHPPct from templateID's active shield bucket into HP heal.
func (bs *BattleState) ConvertNamedShieldToHP(charID, templateID uint32, amount int32, maxHPPct float64, nowMS int64) (newShield, healedHP, newHP int32, depleted, ok bool) {
	if bs == nil {
		return 0, 0, 0, false, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, exists := bs.States[charID]
	if !exists || !s.Alive {
		return 0, 0, 0, false, false
	}
	req := amount
	if maxHPPct > 0 {
		req += int32(math.Round(float64(s.MaxHP) * maxHPPct))
	}
	if req <= 0 {
		return s.Shield, 0, s.HP, false, false
	}
	prevNamed := sumShieldBuckets(s.ShieldBuckets)
	unnamed := s.Shield - prevNamed
	if unnamed < 0 {
		unnamed = 0
	}
	var conv int32
	kept := make([]ShieldBucket, 0, len(s.ShieldBuckets))
	for _, b := range s.ShieldBuckets {
		if b.TemplateID == templateID && b.Remaining > 0 && (b.ExpiresAt == 0 || nowMS <= b.ExpiresAt) {
			conv = req
			if conv > b.Remaining {
				conv = b.Remaining
			}
			b.Remaining -= conv
			if b.Remaining <= 0 {
				depleted = true
				continue
			}
		}
		kept = append(kept, b)
	}
	if conv <= 0 {
		return s.Shield, 0, s.HP, false, false
	}
	s.ShieldBuckets = kept
	s.Shield = unnamed + sumShieldBuckets(kept)
	healed := bs.ApplyHealLocked(charID, conv, charID, nowMS, nil)
	return s.Shield, healed, s.HP, depleted, true
}

// ShrinkNamedShield reduces up to amount from templateID's active shield bucket without healing HP.
func (bs *BattleState) ShrinkNamedShield(charID, templateID uint32, amount int32, nowMS int64) (newShield int32, depleted, ok bool) {
	if bs == nil || amount <= 0 {
		return 0, false, false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, exists := bs.States[charID]
	if !exists || !s.Alive {
		return 0, false, false
	}
	prevNamed := sumShieldBuckets(s.ShieldBuckets)
	unnamed := s.Shield - prevNamed
	if unnamed < 0 {
		unnamed = 0
	}
	var drained int32
	kept := make([]ShieldBucket, 0, len(s.ShieldBuckets))
	for _, b := range s.ShieldBuckets {
		if b.TemplateID == templateID && b.Remaining > 0 && (b.ExpiresAt == 0 || nowMS <= b.ExpiresAt) && drained < amount {
			take := amount - drained
			if take > b.Remaining {
				take = b.Remaining
			}
			b.Remaining -= take
			drained += take
			if b.Remaining <= 0 {
				depleted = true
				continue
			}
		}
		kept = append(kept, b)
	}
	if drained <= 0 {
		return s.Shield, false, false
	}
	s.ShieldBuckets = kept
	s.Shield = unnamed + sumShieldBuckets(kept)
	return s.Shield, depleted, true
}

func sumShieldBuckets(buckets []ShieldBucket) int32 {
	var total int32
	for _, b := range buckets {
		if b.Remaining > 0 {
			total += b.Remaining
		}
	}
	return total
}

// absorbShieldLocked applies incoming damage against s.Shield, draining timed ShieldBuckets (earliest expiry first),
// then permanent buckets, then legacy unnamed shield. Emits BuffEvent removals and broken template IDs for depleted buckets.
func absorbShieldLocked(s *MemberState, memberID uint32, damage *int32, now int64, result *TickResult) (int32, []uint32) {
	if s == nil || damage == nil || *damage <= 0 || s.Shield <= 0 {
		return 0, nil
	}
	if len(s.ShieldBuckets) > 0 {
		prevNamed := sumShieldBuckets(s.ShieldBuckets)
		unnamed := s.Shield - prevNamed
		if unnamed < 0 {
			unnamed = 0
		}
		kept := make([]ShieldBucket, 0, len(s.ShieldBuckets))
		expiredAny := false
		for _, b := range s.ShieldBuckets {
			if b.Remaining <= 0 || (b.ExpiresAt > 0 && now >= b.ExpiresAt) {
				expiredAny = true
				continue
			}
			kept = append(kept, b)
		}
		if expiredAny {
			s.ShieldBuckets = kept
			s.Shield = unnamed + sumShieldBuckets(kept)
			if s.Shield <= 0 {
				return 0, nil
			}
		}
	}
	prevNamed := sumShieldBuckets(s.ShieldBuckets)
	unnamed := s.Shield - prevNamed
	if unnamed < 0 {
		unnamed = 0
	}
	var absorbed int32
	var brokenIDs []uint32
	if len(s.ShieldBuckets) > 0 {
		order := make([]int, len(s.ShieldBuckets))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(a, b int) bool {
			ba, bb := s.ShieldBuckets[order[a]], s.ShieldBuckets[order[b]]
			aPerm := ba.ExpiresAt == 0
			bPerm := bb.ExpiresAt == 0
			if aPerm != bPerm {
				return !aPerm
			}
			if ba.ExpiresAt != bb.ExpiresAt {
				return ba.ExpiresAt < bb.ExpiresAt
			}
			return ba.TemplateID < bb.TemplateID
		})
		for _, idx := range order {
			if *damage <= 0 {
				break
			}
			b := &s.ShieldBuckets[idx]
			if b.Remaining <= 0 {
				continue
			}
			used := *damage
			if used > b.Remaining {
				used = b.Remaining
			}
			*damage -= used
			b.Remaining -= used
			absorbed += used
			if used > 0 && b.TemplateID == 359201 && b.StepHP > 0 && b.RemainingRewards > 0 && b.CasterID != 0 && result != nil {
				b.AbsorbedAccum += used
				for b.AbsorbedAccum >= b.StepHP && b.RemainingRewards > 0 {
					b.AbsorbedAccum -= b.StepHP
					b.RemainingRewards--
					result.ShieldMPRewards = append(result.ShieldMPRewards, ShieldMPReward{TargetID: b.CasterID, Amount: 15})
				}
			}
			if b.Remaining == 0 {
				brokenIDs = append(brokenIDs, b.TemplateID)
				if s.ActiveBuffs != nil {
					if ab, ok := s.ActiveBuffs[b.TemplateID]; ok {
						delete(s.ActiveBuffs, b.TemplateID)
						result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, TemplateID: b.TemplateID, InstID: ab.InstID})
					}
				}
			}
		}
		kept := s.ShieldBuckets[:0]
		for _, b := range s.ShieldBuckets {
			if b.Remaining > 0 {
				kept = append(kept, b)
			}
		}
		s.ShieldBuckets = kept
	}
	if *damage > 0 && unnamed > 0 {
		used := *damage
		if used > unnamed {
			used = unnamed
		}
		*damage -= used
		unnamed -= used
		absorbed += used
	}
	s.Shield = unnamed + sumShieldBuckets(s.ShieldBuckets)
	if absorbed > 0 {
		result.ShieldChanges = append(result.ShieldChanges, ShieldChangeEvent{ObjID: memberID, Shield: s.Shield})
		if s.Shield == 0 {
			result.Buffs = append(result.Buffs, ClearCaptainShieldBuffsLocked(s, memberID)...)
		}
	}
	return absorbed, brokenIDs
}

// ScaleSlotCooldown multiplies a slot's remaining cooldown by factor and returns the updated CooldownEvent.
func (bs *BattleState) ScaleSlotCooldown(charID uint32, slotNo uint8, skillID uint32, factor float64, nowMS int64) (CooldownEvent, bool) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.Cooldowns == nil {
		return CooldownEvent{}, false
	}
	norm := normalizeCooldownSlot(slotNo)
	exp, exists := s.Cooldowns[norm]
	if !exists || exp <= nowMS {
		return CooldownEvent{}, false
	}
	rem := int64(math.Round(float64(exp-nowMS) * factor))
	if rem < 0 {
		rem = 0
	}
	s.Cooldowns[norm] = nowMS + rem
	return CooldownEvent{SlotNo: slotNo, SkillID: skillID, CooldownMS: uint32(rem)}, true
}

// ReduceSlotCooldown subtracts a flat reduceMS from a slot's remaining cooldown and returns the updated CooldownEvent.
func (bs *BattleState) ReduceSlotCooldown(charID uint32, slotNo uint8, skillID uint32, reduceMS uint32, nowMS int64) (CooldownEvent, bool) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	s, ok := bs.States[charID]
	if !ok || s.Cooldowns == nil {
		return CooldownEvent{}, false
	}
	norm := normalizeCooldownSlot(slotNo)
	exp, exists := s.Cooldowns[norm]
	if !exists || exp <= nowMS {
		return CooldownEvent{}, false
	}
	rem := (exp - nowMS) - int64(reduceMS)
	if rem < 0 {
		rem = 0
	}
	s.Cooldowns[norm] = nowMS + rem
	return CooldownEvent{SlotNo: slotNo, SkillID: skillID, CooldownMS: uint32(rem)}, true
}

// applyDefenseModifiers applies generic damage immunity, per-school immunity, 3-hit map shield, and % damage reduction.
// school parameter: "physical", "energy", "true", or "" for school-agnostic checks (DoT etc.).
func applyDefenseModifiers(state *MemberState, damage int32, now int64, school string) (int32, bool) {
	return applyDefenseModifiersEx(nil, state, damage, now, school, true)
}

// applyDefenseModifiersEx mirrors Python battle_runtime.py damage mitigation:
// - 3-hit map shield (buff 30101 from pickup 413) absorbs ONLY basic attacks, and is pierced by attacker buff 30102 (pickup 414).
func applyDefenseModifiersEx(attacker, state *MemberState, damage int32, now int64, school string, basic bool) (int32, bool) {
	if now < state.DamageImmuneUntil {
		return 0, true // immune
	}
	// Per-school immunity from buff templates (Python: damage_immune())
	if school != "" && IsSchoolImmuneLocked(state, school, now) {
		return 0, true
	}
	if damage > 0 && basic && state.MapShieldHits > 0 && !hasActiveBuffTemplateLocked(attacker, 30102, now) {
		state.MapShieldHits--
		return 0, true // absorbed by map shield pickup (413 / buff 30101)
	}
	if now < state.DamageReduceUntil && state.DamageReducePct > 0 {
		damage = int32(math.Round(float64(damage) * (1.0 - state.DamageReducePct)))
		if damage < 1 {
			damage = 1
		}
	}
	if basic && damage > 0 {
		if basicMod := AttrBonusLocked(state, now, AttrBasicDmgTaken); basicMod != 0 {
			factor := 1.0 + basicMod
			if factor < 0 {
				factor = 0
			}
			damage = int32(math.Round(float64(damage) * factor))
			if damage < 1 {
				damage = 1
			}
		}
	}
	if damage > 0 && state.MaxHP > 0 && hasActiveBuffTemplateLocked(state, 381102, now) {
		capDmg := int32(math.Round(float64(state.MaxHP) * 0.15))
		if capDmg < 1 {
			capDmg = 1
		}
		if damage > capDmg {
			damage = capDmg
		}
	}
	return damage, false
}

// absorbSkillDamageToHeal checks EffectType 76 (e.g. Groot Space 416313 ValB=2 skill, Shadowblade 383345/383402 ValB=1 basic)
// and converts matching incoming damage into HP.
func absorbSkillDamageToHeal(state *MemberState, memberID uint32, damage int32, isSkill bool, now int64, result *TickResult) bool {
	if damage <= 0 || state == nil || !state.Alive || state.ActiveBuffs == nil {
		return false
	}
	for _, b := range state.ActiveBuffs {
		if b.ExpiresAt > 0 && now >= b.ExpiresAt {
			continue
		}
		if b.EffectType == 76 {
			// EffectValB == 1: absorbs basic attack damage (!isSkill); EffectValB == 2 (or 0 default): absorbs skill damage (isSkill).
			if b.EffectValB == 1 && isSkill {
				continue
			}
			if b.EffectValB != 1 && !isSkill {
				continue
			}
			hpBefore := state.HP
			state.HP += damage
			if state.HP > state.MaxHP {
				state.HP = state.MaxHP
			}
			if actual := state.HP - hpBefore; actual > 0 {
				result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
				result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: actual, CasterID: memberID})
			}
			return true
		}
	}
	return false
}

// IsWoundedLocked reports whether state currently has a poison/burn/wound debuff (-30% heal).
func IsWoundedLocked(state *MemberState, now int64) bool {
	if state == nil {
		return false
	}
	for _, b := range state.ActiveBuffs {
		if b.ExpiresAt > 0 && b.ExpiresAt <= now {
			continue
		}
		// DoT / poison / burn / wound effect types (21=DoT, 201 negative regen, or guild bleed 5106xx)
		if b.EffectType == 21 || b.TemplateID/100 == 5106 {
			return true
		}
	}
	return false
}

// ApplyHealLocked heals targetID using CalculateHeal (outgoing/incoming modifiers + wound -30%).
func (bs *BattleState) ApplyHealLocked(targetID uint32, rawHeal int32, casterID uint32, now int64, result *TickResult) int32 {
	target := bs.States[targetID]
	if target == nil || !target.Alive || rawHeal <= 0 || hasActiveBuffTemplateLocked(target, 344104, now) || hasActiveBuffTemplateLocked(target, 329304, now) {
		return 0
	}
	var outBonus, inBonus float64
	if caster, ok := bs.States[casterID]; ok {
		for _, b := range caster.ActiveBuffs {
			if (b.ExpiresAt == 0 || b.ExpiresAt > now) && b.TemplateID/100 == 5109 {
				outBonus += 0.30
			}
		}
	}
	inBonus = AttrBonusLocked(target, now, AttrHealMod)
	wounds := WoundReductionsLocked(target, now)
	finalHeal := int32(CalculateHeal(HealParams{
		Raw:             float64(rawHeal),
		OutgoingBonus:   outBonus,
		IncomingBonus:   inBonus,
		WoundReductions: wounds,
	}))
	if finalHeal <= 0 {
		return 0
	}
	if hasActiveBuffTemplateLocked(target, 391113, now) {
		target.LedgerHealing += int32(math.Round(float64(finalHeal) * 1.25))
		return 0
	}
	before := target.HP
	target.HP += finalHeal
	if target.HP > target.MaxHP {
		target.HP = target.MaxHP
	}
	actual := target.HP - before
	if actual > 0 && result != nil {
		result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: targetID, HP: target.HP})
		result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: targetID, Delta: actual, CasterID: casterID})
	}
	return actual
}

// AddBullet registers a bullet for tracking.
// resolveHomingTargetLocked resolves whether a homing bullet's locked target still exists
// on the map, whether it is alive, and its current/death coordinates.
func (bs *BattleState) resolveHomingTargetLocked(targetID uint32, positions map[uint32]*MemberPos) (exists bool, alive bool, x int16, y int16) {
	if ts := bs.States[targetID]; ts != nil {
		pos := positions[targetID]
		if pos == nil {
			return false, false, 0, 0
		}
		return true, ts.Alive, pos.X, pos.Y
	}
	if npc := bs.NPCs[targetID]; npc != nil {
		return true, npc.Alive, npc.X, npc.Y
	}
	return false, false, 0, 0
}

func (bs *BattleState) AddBullet(bullet *BulletFlight) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if (bullet.ReturnToCaster || bullet.Template == thorSkillE || bullet.Template == thorSkillEChain || bullet.Template == giongSkillSpace || bullet.Template == 332211) && bullet.LifeMS > 0 && bullet.MaxEndAt == 0 {
		bullet.MaxEndAt = bullet.StartTime + bullet.LifeMS
	}
	if bullet.OwnerGen == 0 {
		if owner := bs.States[bullet.OwnerID]; owner != nil {
			bullet.OwnerGen = owner.Generation + 1
		}
	}
	bs.Bullets[bullet.ID] = bullet
}

// RemoveBullets deletes active bullets by ID under BattleState lock.
func (bs *BattleState) RemoveBullets(ids []uint32) {
	if bs == nil || len(ids) == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	for _, id := range ids {
		delete(bs.Bullets, id)
	}
}

// AddAbsorbWave registers a moving projectile-absorbing wave (e.g. Aquaman E).
func (bs *BattleState) AddAbsorbWave(wave AbsorbWave) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	bs.AbsorbWaves = append(bs.AbsorbWaves, wave)
}

// EraseEnemyProjectiles removes active enemy bullets matching ev and returns their bullet IDs.
func (bs *BattleState) EraseEnemyProjectiles(ev EraseProjectileEvent, now int64) []uint32 {
	if bs == nil {
		return nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	var erased []uint32
	dx := float64(ev.DestX - ev.StartX)
	dy := float64(ev.DestY - ev.StartY)
	segLen := math.Hypot(dx, dy)
	for id, b := range bs.Bullets {
		if b == nil || b.Camp == ev.Camp {
			continue
		}
		var bx, by float64
		if b.TargetID != 0 {
			bx, by = b.StartX, b.StartY
		} else {
			dur := float64(b.LifeMS)
			if dur <= 0 && b.Speed > 0 {
				dur = math.Hypot(b.DestX-b.StartX, b.DestY-b.StartY) * 1000.0 / b.Speed
			}
			t := 0.0
			if dur > 0 {
				t = float64(now-b.StartTime) / dur
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			bx = b.StartX + (b.DestX-b.StartX)*t
			by = b.StartY + (b.DestY-b.StartY)*t
		}
		match := false
		if ev.Shape == "strip" {
			if segLen > 0 {
				ux, uy := dx/segLen, dy/segLen
				rx, ry := bx-float64(ev.StartX), by-float64(ev.StartY)
				proj := rx*ux + ry*uy
				perp := math.Abs(rx*uy - ry*ux)
				if proj >= 0 && proj <= ev.Radius && perp <= ev.HalfWidth {
					match = true
				}
			}
		} else {
			if math.Hypot(bx-float64(ev.StartX), by-float64(ev.StartY)) <= ev.Radius {
				match = true
			}
		}
		if match {
			delete(bs.Bullets, id)
			erased = append(erased, id)
		}
	}
	return erased
}

// AddDashImpact registers a real-time dash collision check (e.g. Saitama E).
func (bs *BattleState) AddDashImpact(d DashImpact) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	bs.DashImpacts = append(bs.DashImpacts, d)
}

// Stop signals the tick loop to stop.
func (bs *BattleState) Stop() {
	select {
	case <-bs.stopCh:
	default:
		close(bs.stopCh)
	}
}

// ForceEnd forces the battle to end with a winner (e.g. forfeit).
func (bs *BattleState) ForceEnd(winner uint8) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.Finished {
		return
	}
	bs.Finished = true
	bs.Winner = winner
}

// StopCh returns the stop channel for select.
func (bs *BattleState) StopCh() <-chan struct{} {
	return bs.stopCh
}

// ForceRespawnNow schedules a dead member to respawn on the very next battle tick.
func (bs *BattleState) ForceRespawnNow(charID uint32) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.Finished {
		return false
	}
	st := bs.States[charID]
	if st == nil || st.Alive {
		return false
	}
	st.RespawnAt = time.Now().UnixMilli()
	return true
}

// RespawnEvent represents a member that just respawned.
type RespawnEvent struct {
	CharID uint32
	X      int16
	Y      int16
}

// NPCDamageEvent represents damage dealt to a map NPC.
type NPCDamageEvent struct {
	NpcID uint32
	HP    int32 // current HP after damage
	Dead  bool
	X     int16
	Y     int16
}

// FlagWireEvent holds a flag snapshot entry for msg 1565.
type FlagWireEvent struct {
	Index    int32
	Camp     int32
	Locked   int32
	Progress int32
}

// FlagScoreEvent holds a flag score tick for msg 1732.
type FlagScoreEvent struct {
	Index int32
	Camp  int32
	Gain  int32
}

// BulletHitEvent notifies behavior hooks when a projectile hits an enemy player.
type BulletHitEvent struct {
	AttackerID           uint32
	TargetID             uint32
	Template             uint32
	TargetX              int16
	TargetY              int16
	HitX                 int16
	HitY                 int16
	PreHP                int32
	HPLoss               int32
	SkipDirectDamage     bool
	ShieldBlocked        bool
	NonTankTarget        bool
	NonTankMonster       bool
	TargetHasPassiveMark bool
	ChainVisited         map[uint32]bool
	ChainHop             int
	OwnerGen             uint32
}

// ProjectileBlockEvent notifies defender behavior when a projectile is blocked (e.g. Zoro R 351401).
type ProjectileBlockEvent struct {
	DefenderID     uint32
	AttackerID     uint32
	AttackerX      int16
	AttackerY      int16
	AttackerAttack float64
	Reflected      bool
}

// DashImpactHitEvent invokes a DashImpact's callback outside bs.mu.
type DashImpactHitEvent struct {
	OwnerID   uint32
	TargetID  uint32
	ImpactX   int16
	ImpactY   int16
	StopX     int16
	StopY     int16
	Run       func(impactX, impactY, stopX, stopY int16) ActionResult
	RunTarget func(targetID uint32, impactX, impactY, stopX, stopY int16) ActionResult
}

// ForcedBasicEvent requests handler dispatch of a taunt-forced slot 0 basic attack.
type ForcedBasicEvent struct {
	AttackerID uint32
	TargetID   uint32
	DestX      int16
	DestY      int16
}

// TakeDamageEvent notifies a victim's behavior when they take damage.
type TakeDamageEvent struct {
	TargetID        uint32
	AttackerID      uint32
	Damage          int32
	HPLoss          int32
	School          string
	IsSkill         bool
	Reflected       bool
	ShieldBroken    bool
	BrokenShieldIDs []uint32
	Rescued         bool
	Killed          bool
}

// KillBannerEvent represents First Blood, Multi-Kill, Kill Streak, or Shut Down announcements.
type KillBannerEvent struct {
	KillerID   uint32
	VictimID   uint32
	FirstBlood bool
	MultiKill  int32
	Streak     int32
	DeadStreak int32
}

// TickResult holds events from one tick to be broadcast.
type BattleLevelEvent struct {
	ObjID uint32
	Level uint8
}

// BulletSteerEvent updates an active returning/homing bullet trajectory on clients (msg 1562).
type BulletSteerEvent struct {
	BulletID uint32
	StartX   int16
	StartY   int16
	DestX    int16
	DestY    int16
}

type BattleExpEvent struct {
	CharID uint32
	CurExp uint16
	X, Y   int16
	Kill   bool
}

type battleLevelStep struct {
	ExpNeeded uint32
	MaxHpRate float64
	AtkRate   float64
	CdrRate   float64
}

// baseModeLevelTable mirrors BattleExpTemplate_table.xml (nMode=1, levels 1..20).
var baseModeLevelTable = [21]battleLevelStep{
	{}, // 0 unused
	{ExpNeeded: 100, MaxHpRate: 0.0, AtkRate: 0.0, CdrRate: 0.0},
	{ExpNeeded: 115, MaxHpRate: 0.08, AtkRate: 0.08, CdrRate: 0.0},
	{ExpNeeded: 155, MaxHpRate: 0.1664, AtkRate: 0.1664, CdrRate: 0.0},
	{ExpNeeded: 215, MaxHpRate: 0.259712, AtkRate: 0.259712, CdrRate: 0.05},
	{ExpNeeded: 295, MaxHpRate: 0.360489, AtkRate: 0.360489, CdrRate: 0.05},
	{ExpNeeded: 385, MaxHpRate: 0.469328, AtkRate: 0.469328, CdrRate: 0.10},
	{ExpNeeded: 395, MaxHpRate: 0.586874, AtkRate: 0.586874, CdrRate: 0.10},
	{ExpNeeded: 425, MaxHpRate: 0.713824, AtkRate: 0.713824, CdrRate: 0.15},
	{ExpNeeded: 450, MaxHpRate: 0.85093, AtkRate: 0.85093, CdrRate: 0.15},
	{ExpNeeded: 475, MaxHpRate: 0.999005, AtkRate: 0.999005, CdrRate: 0.20},
	{ExpNeeded: 500, MaxHpRate: 1.158925, AtkRate: 1.158925, CdrRate: 0.20},
	{ExpNeeded: 520, MaxHpRate: 1.331639, AtkRate: 1.331639, CdrRate: 0.20},
	{ExpNeeded: 560, MaxHpRate: 1.51817, AtkRate: 1.51817, CdrRate: 0.30},
	{ExpNeeded: 570, MaxHpRate: 1.719624, AtkRate: 1.719624, CdrRate: 0.30},
	{ExpNeeded: 590, MaxHpRate: 1.937194, AtkRate: 1.937194, CdrRate: 0.30},
	{ExpNeeded: 625, MaxHpRate: 2.172169, AtkRate: 2.172169, CdrRate: 0.40},
	{ExpNeeded: 640, MaxHpRate: 2.425943, AtkRate: 2.425943, CdrRate: 0.40},
	{ExpNeeded: 655, MaxHpRate: 2.700018, AtkRate: 2.700018, CdrRate: 0.40},
	{ExpNeeded: 670, MaxHpRate: 2.996019, AtkRate: 2.996019, CdrRate: 0.50},
	{ExpNeeded: 0, MaxHpRate: 3.315701, AtkRate: 3.315701, CdrRate: 0.60},
}

// AreaTargetOutcome captures post-defense actual damage dealt and lethality for a single AoE hit target.
type AreaTargetOutcome struct {
	TargetID    uint32
	TargetGen   uint32
	ActualDmg   int32
	Killed      bool
	IsNPC       bool
	IsStructure bool
}

type TickResult struct {
	HpChanges          []HpChangeEvent
	MpChanges          []MpChangeEvent     // for m_mpVec in 1564
	HpDeltas           []HpDeltaEvent      // for msg 1605 fly text
	ShieldChanges      []ShieldChangeEvent // for m_shieldVec in 1564
	Deaths             []DeathEvent
	BlownBullets       []BlownBulletEvent
	BulletSteers       []BulletSteerEvent // msg 1562 homing/boomerang course updates
	ExpiredIDs         []uint32           // bullet IDs that expired (missed)
	Respawns           []RespawnEvent
	NPCDamages         []NPCDamageEvent
	FlagSnapshot       []FlagWireEvent
	FlagScores         []FlagScoreEvent
	Buffs              []BuffEvent
	AttrChanges        []AttrChangeEvent  // for msg 1560 speed/fire-interval/max_hp sync
	BattleLevelEvents  []BattleLevelEvent // for msg 1595
	BattleExpEvents    []BattleExpEvent   // for msg 1585
	Moves              []MoveEvent        // forced displacements (e.g. knockback/pull)
	AddDrops           []AddDropEvent     // for msg 1556 map drops
	AddedNPCs          []*MapNPC          // for msg 1556 newly spawned PvE NPCs/Bosses
	RemovedObjects     []uint32           // for msg 1564 m_delVec
	TurretFires        []TurretFireEvent  // for msg 1564 m_fireVec
	BulletHits         []BulletHitEvent
	ProjectileBlocks   []ProjectileBlockEvent
	AreaNPCsHit        int
	AreaHitMonsters    []uint32
	AreaHPLossHits     int
	AreaTargetOutcomes []AreaTargetOutcome
	DashImpactHits     []DashImpactHitEvent
	ForcedBasicAttacks []ForcedBasicEvent
	TakeDamages        []TakeDamageEvent
	KillBanners       []KillBannerEvent
	ModeAnnouncements []string
	PortalSyncs       []PortalWire
	DeathRoundWin     int32
	DeathAliveCounts  *[2]uint32
	DeathRoundStarted *DeathRoundStartEvent
	AirDropAlerts     []AddDropEvent
	AddedObjects      []ObjectEvent
	NpcSkills         []NpcSkillEvent
	CampScoreChanged  bool
	GameOver          bool
	Winner            uint8
	Scores            [3]int32
	ElapsedMS         int32
	ShieldMPRewards   []ShieldMPReward
}

// ShieldMPReward grants MP to a shield's caster when damage is absorbed (e.g. Athena 359201).
type ShieldMPReward struct {
	TargetID uint32
	Amount   int32
}

func (bs *BattleState) flushShieldMPRewardsLocked(result *TickResult) {
	if result == nil || len(result.ShieldMPRewards) == 0 {
		return
	}
	for _, rw := range result.ShieldMPRewards {
		st, ok := bs.States[rw.TargetID]
		if !ok || !st.Alive || st.MaxMP <= 0 || rw.Amount <= 0 {
			continue
		}
		before := st.MP
		st.MP += rw.Amount
		if st.MP > st.MaxMP {
			st.MP = st.MaxMP
		}
		if st.MP != before {
			result.MpChanges = append(result.MpChanges, MpChangeEvent{ObjID: rw.TargetID, MP: st.MP})
		}
	}
	result.ShieldMPRewards = nil
}

func (bs *BattleState) recordKillLocked(killerID, victimID uint32, nowMS int64, result *TickResult) {
	var deadStreak int32
	if victim := bs.States[victimID]; victim != nil {
		deadStreak = victim.KillStreak
		victim.KillStreak = 0
		victim.MultiKill = 0
		victim.LastKillAt = 0
	}
	attacker := bs.States[killerID]
	if attacker == nil {
		if deadStreak >= 3 {
			result.KillBanners = append(result.KillBanners, KillBannerEvent{
				KillerID:   killerID,
				VictimID:   victimID,
				DeadStreak: deadStreak,
			})
		}
		return
	}
	fb := !bs.FirstBloodDone
	bs.FirstBloodDone = true
	attacker.KillStreak++
	if attacker.LastKillAt > 0 && nowMS-attacker.LastKillAt <= 8000 {
		attacker.MultiKill++
	} else {
		attacker.MultiKill = 1
	}
	attacker.LastKillAt = nowMS
	if bs.ModeType == 1 {
		var vx, vy int16
		for i := len(result.Deaths) - 1; i >= 0; i-- {
			if result.Deaths[i].VictimID == victimID {
				vx, vy = result.Deaths[i].X, result.Deaths[i].Y
				break
			}
		}
		bs.grantBattleExpLocked(killerID, 50, vx, vy, true, result)
	}
	if fb || attacker.MultiKill >= 2 || attacker.KillStreak >= 3 || deadStreak >= 3 {
		result.KillBanners = append(result.KillBanners, KillBannerEvent{
			KillerID:   killerID,
			VictimID:   victimID,
			FirstBlood: fb,
			MultiKill:  attacker.MultiKill,
			Streak:     attacker.KillStreak,
			DeadStreak: deadStreak,
		})
	}
}

// recordAssistDamageLocked records real HP loss caused by an opposing player within AssistWindowMS.
func (bs *BattleState) recordAssistDamageLocked(victimID, attackerID uint32, hpLoss int32, nowMS int64) {
	if hpLoss <= 0 || attackerID == 0 || attackerID == victimID {
		return
	}
	victim := bs.States[victimID]
	attacker := bs.States[attackerID]
	if victim == nil || attacker == nil {
		return
	}
	if attacker.Camp == 0 || victim.Camp == 0 || attacker.Camp == victim.Camp {
		return
	}
	if bs.AssistContributors == nil {
		bs.AssistContributors = make(map[uint32]map[uint32]int64)
	}
	contribs, ok := bs.AssistContributors[victimID]
	if !ok {
		contribs = make(map[uint32]int64)
		bs.AssistContributors[victimID] = contribs
	}
	contribs[attackerID] = nowMS
}

// resolveAssistsLocked awards assists to allied players who damaged victim within AssistWindowMS
// and clears the victim's contributor history for their next life.
func (bs *BattleState) resolveAssistsLocked(killerID, victimID uint32, nowMS int64) []uint32 {
	if bs.AssistContributors == nil {
		return nil
	}
	contribs := bs.AssistContributors[victimID]
	delete(bs.AssistContributors, victimID)
	if len(contribs) == 0 || killerID == victimID {
		return nil
	}
	victim := bs.States[victimID]
	var killerCamp uint8
	if killer, ok := bs.States[killerID]; ok {
		killerCamp = killer.Camp
		if victim != nil && killerCamp == victim.Camp {
			return nil
		}
	} else if victim != nil && (victim.Camp == 1 || victim.Camp == 2) {
		killerCamp = 3 - victim.Camp
	}
	if killerCamp == 0 {
		return nil
	}
	var assistIDs []uint32
	for attackerID, hitAt := range contribs {
		if attackerID == killerID || attackerID == victimID {
			continue
		}
		if nowMS-hitAt > AssistWindowMS {
			continue
		}
		att := bs.States[attackerID]
		if att == nil || att.Camp != killerCamp {
			continue
		}
		att.Assists++
		assistIDs = append(assistIDs, attackerID)
	}
	if len(assistIDs) > 1 {
		sort.Slice(assistIDs, func(i, j int) bool { return assistIDs[i] < assistIDs[j] })
	}
	return assistIDs
}

// handlePlayerKillDeathLocked finalizes a player's death, killer stats, assists, and win checks.
func (bs *BattleState) handlePlayerKillDeathLocked(victimID, killerID, skillTpl uint32, px, py int16, nowMS int64, spawnDrop bool, result *TickResult) {
	state := bs.States[victimID]
	if state == nil {
		return
	}
	state.Alive = false
	state.Deaths++
	elapsed := nowMS - bs.StartTime
	var respawnDelayMS int64
	switch {
	case bs.ModeType == 4 || bs.MapID == 30 || bs.MapID == 40:
		respawnDelayMS = 0 // Death mode: no respawn
	case bs.ModeType == 1 || bs.MapID == 12 || bs.MapID == 14 || bs.MapID == 50 || bs.MapID == 70 || bs.MapID == 169 || bs.MapID == 174 || bs.MapID == 333:
		respawnDelayMS = RespawnDelay(elapsed)
	default:
		respawnDelayMS = 5000
	}
	var finalRespawnDelayMS int64
	if respawnDelayMS > 0 {
		respawnFactor := 1.0 + AttrBonusLocked(state, nowMS, AttrRespawnTime)
		if respawnFactor < 0.1 {
			respawnFactor = 0.1
		}
		finalRespawnDelayMS = int64(math.Round(float64(respawnDelayMS) * respawnFactor))
		state.RespawnAt = nowMS + finalRespawnDelayMS
	} else {
		state.RespawnAt = 0
	}
	var oniMarkCasters []uint32
	for _, b := range state.ActiveBuffs {
		if b.TemplateID == 351112 && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) && b.CasterID != 0 {
			oniMarkCasters = append(oniMarkCasters, b.CasterID)
		}
	}
	ClearBuffsOnDeathLocked(state, victimID, result)
	if bs.FrozenCooldowns != nil {
		delete(bs.FrozenCooldowns, victimID)
	}
	if spawnDrop {
		bs.SpawnDropAtLocked(px, py, 0.30, result)
	}

	var killerCamp uint8
	if attacker, ok := bs.States[killerID]; ok && killerID != victimID {
		attacker.Kills++
		killerCamp = attacker.Camp
	}
	bs.recordKillLocked(killerID, victimID, nowMS, result)
	if killerCamp > 0 && killerCamp <= 2 && bs.ModeType != 1 && bs.ModeType != 2 && bs.ModeType != 4 {
		bs.Scores[killerCamp]++
	}
	assistIDs := bs.resolveAssistsLocked(killerID, victimID, nowMS)
	result.Deaths = append(result.Deaths, DeathEvent{
		VictimID:       victimID,
		KillerID:       killerID,
		SkillTpl:       skillTpl,
		X:              px,
		Y:              py,
		AssistIDs:      assistIDs,
		OniMarkCasters: oniMarkCasters,
		RespawnDelayMS: finalRespawnDelayMS,
	})
	if bs.ModeType == 4 {
		var a1, a2 uint32
		for _, s := range bs.States {
			if s.Alive {
				if s.Camp == 1 {
					a1++
				} else if s.Camp == 2 {
					a2++
				}
			}
		}
		cnt := [2]uint32{a1, a2}
		result.DeathAliveCounts = &cnt
	}

	winTarget := bs.WinTarget
	if winTarget <= 0 {
		winTarget = WinKills
	}
	if killerCamp > 0 && bs.ModeType != 1 && bs.ModeType != 2 && bs.ModeType != 4 && bs.Scores[killerCamp] >= winTarget {
		bs.Finished = true
		bs.Winner = killerCamp
		result.GameOver = true
		result.Winner = killerCamp
		result.Scores = bs.Scores
		result.ElapsedMS = int32(elapsed)
	}
}

func (bs *BattleState) grantBattleExpLocked(charID uint32, amount uint32, x, y int16, isKill bool, result *TickResult) {
	if bs.ModeType != 1 || amount == 0 || result == nil {
		return
	}
	s := bs.States[charID]
	if s == nil {
		return
	}
	if s.BattleLevel == 0 {
		s.BattleLevel = 1
	}
	if s.BattleLevel >= 20 {
		return
	}
	oldLevel := s.BattleLevel
	exp := s.BattleExp + amount
	for s.BattleLevel < 20 {
		need := baseModeLevelTable[s.BattleLevel].ExpNeeded
		if need == 0 || exp < need {
			break
		}
		exp -= need
		s.BattleLevel++
		result.BattleLevelEvents = append(result.BattleLevelEvents, BattleLevelEvent{
			ObjID: charID,
			Level: s.BattleLevel,
		})
		result.BattleExpEvents = append(result.BattleExpEvents, BattleExpEvent{
			CharID: charID,
			CurExp: 0,
			X:      x,
			Y:      y,
			Kill:   isKill,
		})
	}
	if s.BattleLevel >= 20 {
		exp = 0
	}
	s.BattleExp = exp
	if s.BattleLevel != oldLevel {
		oldStep := baseModeLevelTable[oldLevel]
		newStep := baseModeLevelTable[s.BattleLevel]
		factor := (1.0 + newStep.MaxHpRate) / (1.0 + oldStep.MaxHpRate)
		if s.BaseMaxHP <= 0 {
			s.BaseMaxHP = s.MaxHP
		}
		s.BaseMaxHP = int32(math.Ceil(float64(s.BaseMaxHP) * factor))
		s.MaxHP = int32(math.Ceil(float64(s.MaxHP) * factor))
		s.LastSyncMaxHP = s.MaxHP
		s.HP = int32(math.Ceil(float64(s.HP) * factor))
		if s.HP > s.MaxHP {
			s.HP = s.MaxHP
		}
		s.BonusPctATK += newStep.AtkRate - oldStep.AtkRate
		result.AttrChanges = append(result.AttrChanges, AttrChangeEvent{
			CharID:     charID,
			UpdateType: 3, // MaxHP
			Value:      s.MaxHP,
		})
		result.HpChanges = append(result.HpChanges, HpChangeEvent{
			ObjID: charID,
			HP:    s.HP,
		})
	}
	result.BattleExpEvents = append(result.BattleExpEvents, BattleExpEvent{
		CharID: charID,
		CurExp: uint16(s.BattleExp),
		X:      x,
		Y:      y,
		Kill:   isKill,
	})
}

func (bs *BattleState) rewardNPCDeathLocked(killerID uint32, npc *MapNPC, result *TickResult) {
	if bs.ModeType != 1 || npc == nil || result == nil {
		return
	}
	attacker := bs.States[killerID]
	if attacker == nil || attacker.Camp == npc.Camp {
		return
	}
	var expAmt uint32
	if npc.PvpKind == "lane_creep" {
		if npc.Template == 2547 {
			expAmt = 50
		} else {
			expAmt = 25
		}
		bs.grantBattleExpLocked(killerID, expAmt, npc.X, npc.Y, true, result)
		return
	}
	switch npc.Type {
	case 2: // Turret
		expAmt = 120
	case 4: // Boss / jungle monster
		expAmt = 60
	case 3: // Base
		return
	default: // Minion / destructible
		expAmt = 25
	}
	bs.grantBattleExpLocked(killerID, expAmt, npc.X, npc.Y, true, result)
}

// Tick processes one game tick using current wall-clock time.
func (bs *BattleState) Tick(positions map[uint32]*MemberPos) TickResult {
	return bs.TickAt(time.Now().UnixMilli(), positions)
}

// TickAt processes one game tick at explicit timestamp now (ms): moves bullets, checks collisions, checks timer.
func (bs *BattleState) TickAt(now int64, positions map[uint32]*MemberPos) TickResult {
	bs.mu.Lock()
	defer bs.mu.Unlock()

	var result TickResult

	if bs.Finished {
		return result
	}
	bs.LastTickMS = now

	// --- Clear 3s match-start intro buffs once introUntil elapses ---
	if bs.IntroUntil > 0 && !bs.IntroCleared && now >= bs.IntroUntil {
		bs.IntroCleared = true
		for actorID, insts := range bs.IntroBuffs {
			for _, instID := range insts {
				result.Buffs = append(result.Buffs, BuffEvent{
					Remove:   true,
					TargetID: actorID,
					InstID:   instID,
				})
			}
		}
		bs.IntroBuffs = nil
	}

	// --- Passive 5s HP regen from Crystal attr 26 ---
	for id, s := range bs.States {
		if s.Alive && s.HPRegenPer5S > 0 && now >= s.NextHPRegenAt {
			s.NextHPRegenAt = now + 5000
			if s.HP < s.MaxHP {
				bs.ApplyHealLocked(id, s.HPRegenPer5S, id, now, &result)
			}
		}
	}

	// --- Taunt forced walk & basic attack tracking (players, bots & monsters) ---
	bs.tickTauntsLocked(positions, now, &result)

	// --- Mode & map feature ticks ---
	bs.tickModesLocked(positions, now, &result)
	if bs.Finished {
		return result
	}
	bs.LastTickMS = now

	// --- Clear 3s match-start intro buffs once introUntil elapses ---
	if bs.IntroUntil > 0 && !bs.IntroCleared && now >= bs.IntroUntil {
		bs.IntroCleared = true
		for actorID, insts := range bs.IntroBuffs {
			for _, instID := range insts {
				result.Buffs = append(result.Buffs, BuffEvent{
					Remove:   true,
					TargetID: actorID,
					InstID:   instID,
				})
			}
		}
		bs.IntroBuffs = nil
	}
	bs.tickMapFeaturesLocked(positions, now, &result)
	if bs.Finished {
		return result
	}
	bs.LastTickMS = now

	// Process delayed ElectricTower (Map 21) chain zaps (150 true damage 1000ms after hit)
	bs.tickPendingElectricZapsLocked(positions, now, &result)

	// --- Check match timer ---
	if now >= bs.Deadline {
		bs.Finished = true
		bs.Winner = bs.determineWinner()
		result.GameOver = true
		result.Winner = bs.Winner
		result.Scores = bs.Scores
		result.ElapsedMS = int32(bs.Duration)
		return result
	}

	// --- Process delayed wall-slam damage & stun (e.g. Saitama Space 377301) ---
	if len(bs.PendingWallSlams) > 0 {
		keptSlams := bs.PendingWallSlams[:0]
		for _, ws := range bs.PendingWallSlams {
			if now < ws.TriggerAt {
				keptSlams = append(keptSlams, ws)
				continue
			}
			state := bs.States[ws.TargetID]
			if state == nil || !state.Alive {
				continue
			}
			if ws.MissingPct > 0 && state.HP < state.MaxHP {
				rawSlam := float64(state.MaxHP-state.HP) * ws.MissingPct
				slamDmg, immune := calculatePhysicalRawDamageLocked(bs.States[ws.AttackerID], state, rawSlam, now)
				if !immune && slamDmg > 0 && bs.checkPreDamageBlockLocked(state, ws.TargetID, ws.AttackerID, false, false, "physical", slamDmg, now, &result) {
					immune = true
				}
				if !immune && slamDmg > 0 {
					if tryKiritoPreLethalRescueLocked(state, ws.TargetID, ws.AttackerID, "physical", true, slamDmg, false, now, &result) {
						goto slamAfterDamage
					}
					hpBefore := state.HP
					shieldAbsorbed, brokenIDs := absorbShieldLocked(state, ws.TargetID, &slamDmg, now, &result)
					state.HP -= slamDmg
					if state.HP < 0 {
						state.HP = 0
					}
					hpLoss := hpBefore - state.HP
					totalDmg := shieldAbsorbed + hpLoss
					state.DamageIn += totalDmg
					bs.recordAssistDamageLocked(ws.TargetID, ws.AttackerID, hpLoss, now)
					if atk := bs.States[ws.AttackerID]; atk != nil {
						atk.DamageOut += totalDmg
					}
					result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
						TargetID:        ws.TargetID,
						AttackerID:      ws.AttackerID,
						Damage:          totalDmg,
						HPLoss:          hpLoss,
						School:          "physical",
						IsSkill:         true,
						ShieldBroken:    shieldAbsorbed > 0 && state.Shield == 0,
						BrokenShieldIDs: brokenIDs,
					})
					result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: ws.TargetID, HP: state.HP})
					if delta := state.HP - hpBefore; delta != 0 || shieldAbsorbed > 0 {
						if shieldAbsorbed > 0 && delta == 0 {
							delta = -shieldAbsorbed
						}
						result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: ws.TargetID, Delta: delta, CasterID: ws.AttackerID})
					}
					if state.HP <= 0 {
						if checkDeathRescueExLocked(state, ws.TargetID, hpBefore, now, &result) {
							if n := len(result.TakeDamages); n > 0 {
								result.TakeDamages[n-1].Rescued = true
							}
						} else {
							if n := len(result.TakeDamages); n > 0 {
								result.TakeDamages[n-1].Killed = true
							}
							px, py := int16(0), int16(0)
							if pos := positions[ws.TargetID]; pos != nil {
								px, py = pos.X, pos.Y
							}
							bs.handlePlayerKillDeathLocked(ws.TargetID, ws.AttackerID, ws.SkillID, px, py, now, positions[ws.TargetID] != nil, &result)
						}
					}
				}
			}
		slamAfterDamage:
			if ws.BuffID > 0 && state.Alive {
				bf := BuffEvent{TargetID: ws.TargetID, CasterID: ws.AttackerID, TemplateID: ws.BuffID, InstID: ws.BuffID}
				if applied, dur, stacks := bs.applyBuffLocked(bf, ws.AttackerID, now); applied {
					bf.DurationMS = uint32(dur)
					bf.Stacks = stacks
					result.Buffs = append(result.Buffs, bf)
				}
			}
		}
		bs.PendingWallSlams = keptSlams
	}

	// --- Process real-time dash collision checks (e.g. Saitama E 377201) ---
	if len(bs.DashImpacts) > 0 {
		keptDash := bs.DashImpacts[:0]
		for _, d := range bs.DashImpacts {
			owner := bs.States[d.OwnerID]
			if owner == nil || !owner.Alive {
				continue
			}
			if d.RequireBuff != 0 {
				b, ok := owner.ActiveBuffs[d.RequireBuff]
				if !ok || (b.ExpiresAt > 0 && now >= b.ExpiresAt) {
					continue
				}
			}
			dur := float64(d.EndAt - d.StartAt)
			prevFrac, currFrac := 0.0, 1.0
			if dur > 0 {
				prevFrac = math.Max(0, math.Min(1, float64(d.LastAt-d.StartAt)/dur))
				currFrac = math.Max(0, math.Min(1, float64(now-d.StartAt)/dur))
			}
			prevX := d.StartX + (d.DestX-d.StartX)*prevFrac
			prevY := d.StartY + (d.DestY-d.StartY)*prevFrac
			currX := d.StartX + (d.DestX-d.StartX)*currFrac
			currY := d.StartY + (d.DestY-d.StartY)*currFrac

			bestFrac := 2.0
			var hitTargetID uint32
			for memberID, state := range bs.States {
				if !state.Alive || state.Camp == d.Camp || memberID == d.OwnerID {
					continue
				}
				if isAreaExiledOrStasisLocked(state, now) || hasActiveBuffTemplateLocked(state, 364409, now) || hasActiveBuffTemplateLocked(state, 354121, now) || hasActiveBuffTemplateLocked(state, 309202, now) || hasActiveBuffTemplateLocked(state, 316107, now) {
					continue
				}
				pos := positions[memberID]
				if pos == nil {
					continue
				}
				if hit, frac := SegmentCircleContact(prevX, prevY, currX, currY, float64(pos.X), float64(pos.Y), d.Radius); hit && frac < bestFrac {
					bestFrac = frac
					hitTargetID = memberID
				}
			}
			if d.IncludeMonsters {
				for npcID, npc := range bs.NPCs {
					if npc == nil || !npc.Alive || npc.Camp == d.Camp || npc.DamageImmune || npc.Untargetable || npc.MaxHP <= 0 {
						continue
					}
					if !bs.isMonsterNPCLocked(npc) && !bs.isSummonedTankNPCLocked(npc) {
						continue
					}
					npcHalf := math.Max(float64(npc.Width), float64(npc.Height)) / 2.0
					contactR := math.Max(d.Radius, npcHalf)
					if hit, frac := SegmentCircleContact(prevX, prevY, currX, currY, float64(npc.X), float64(npc.Y), contactR); hit && frac < bestFrac {
						bestFrac = frac
						hitTargetID = npcID
					}
				}
			}
			if bestFrac <= 1.0 {
				ix := int16(math.Round(prevX + (currX-prevX)*bestFrac))
				iy := int16(math.Round(prevY + (currY-prevY)*bestFrac))
				sx, sy := ClearTankLanding(bs.MoveWalls, int16(math.Round(d.StartX)), int16(math.Round(d.StartY)), ix, iy, bs.MapBounds)
				result.Moves = append(result.Moves, MoveEvent{
					TargetID: d.OwnerID,
					DestX:    sx,
					DestY:    sy,
					Speed:    0,
					MoveType: 5,
					SendStop: true,
				})
				if d.OnImpact != nil || d.OnImpactTarget != nil {
					result.DashImpactHits = append(result.DashImpactHits, DashImpactHitEvent{
						OwnerID:   d.OwnerID,
						TargetID:  hitTargetID,
						ImpactX:   ix,
						ImpactY:   iy,
						StopX:     sx,
						StopY:     sy,
						Run:       d.OnImpact,
						RunTarget: d.OnImpactTarget,
					})
				}
				continue
			}
			if now >= d.EndAt {
				if (d.OnImpact != nil || d.OnImpactTarget != nil) && !d.SkipOnMiss {
					dx, dy := int16(math.Round(d.DestX)), int16(math.Round(d.DestY))
					result.DashImpactHits = append(result.DashImpactHits, DashImpactHitEvent{
						OwnerID:   d.OwnerID,
						TargetID:  0,
						ImpactX:   dx,
						ImpactY:   dy,
						StopX:     dx,
						StopY:     dy,
						Run:       d.OnImpact,
						RunTarget: d.OnImpactTarget,
					})
				}
				continue
			}
			d.LastAt = now
			keptDash = append(keptDash, d)
		}
		bs.DashImpacts = keptDash
	}

	// --- Prune expired or interrupted projectile-absorbing waves ---
	if len(bs.AbsorbWaves) > 0 {
		kept := bs.AbsorbWaves[:0]
		for _, w := range bs.AbsorbWaves {
			if now >= w.EndAt {
				continue
			}
			owner := bs.States[w.OwnerID]
			if owner == nil || !owner.Alive {
				continue
			}
			if w.RequireBuff != 0 {
				b, ok := owner.ActiveBuffs[w.RequireBuff]
				if !ok || (b.ExpiresAt > 0 && now >= b.ExpiresAt) {
					continue
				}
			}
			kept = append(kept, w)
		}
		bs.AbsorbWaves = kept
	}

	// --- Periodic HP decay & summoned shadow motion on MapNPCs ---
	for npcID, npc := range bs.NPCs {
		if npc == nil || !npc.Alive {
			continue
		}
		if npc.PvpKind == "shadow" && npc.MoveSpeed > 0 {
			bs.advanceNpcLinearMotionLocked(npc, now)
		}
		if npc.MaxHP <= 0 || npc.DecayPctPerSec <= 0 || now < npc.DecayNextAt {
			continue
		}
		npc.DecayNextAt += 1000
		if npc.DecayNextAt <= now {
			npc.DecayNextAt = now + 1000
		}
		loss := int32(math.Round(float64(npc.MaxHP) * npc.DecayPctPerSec))
		if loss < 1 {
			loss = 1
		}
		npc.HP -= loss
		if npc.HP < 0 {
			npc.HP = 0
		}
		result.HpChanges = append(result.HpChanges, HpChangeEvent{
			ObjID: npcID,
			HP:    npc.HP,
		})
		if npc.HP == 0 {
			npc.Alive = false
			result.NPCDamages = append(result.NPCDamages, NPCDamageEvent{
				NpcID: npcID,
				HP:    0,
				Dead:  true,
				X:     npc.X,
				Y:     npc.Y,
			})
			result.RemovedObjects = append(result.RemovedObjects, npcID)
		}
	}

	// --- Process bullets ---
	var expiredIDs []uint32
	var hitBullets []uint32

	for bulletID, bullet := range bs.Bullets {
		expired := bullet.IsExpired(now)

		// Get previous and current bullet positions along this tick segment (check final segment even if expired)
		prevTime := now - TickIntervalMS
		if prevTime < bullet.StartTime {
			prevTime = bullet.StartTime
		}
		currTime := now
		if expired && bullet.StartTime+bullet.LifeMS < currTime {
			currTime = bullet.StartTime + bullet.LifeMS
		}
		pxPrev, pyPrev := bullet.BulletPos(prevTime)
		// Homing / boomerang return: steer toward live position each tick
		reachedReturnEnd := false
		if bullet.ReturnToCaster {
			ts := bs.States[bullet.OwnerID]
			opos := positions[bullet.OwnerID]
			if ts == nil || !ts.Alive || opos == nil {
				expiredIDs = append(expiredIDs, bulletID)
				continue
			}
			bullet.StartX = pxPrev
			bullet.StartY = pyPrev
			bullet.StartTime = prevTime
			if bullet.DestX != float64(opos.X) || bullet.DestY != float64(opos.Y) {
				bullet.DestX = float64(opos.X)
				bullet.DestY = float64(opos.Y)
				result.BulletSteers = append(result.BulletSteers, BulletSteerEvent{
					BulletID: bulletID,
					StartX:   int16(math.Round(pxPrev)),
					StartY:   int16(math.Round(pyPrev)),
					DestX:    opos.X,
					DestY:    opos.Y,
				})
			}
			stepDist := bullet.Speed * float64(now-prevTime) / 1000.0
			dist := math.Hypot(bullet.DestX-pxPrev, bullet.DestY-pyPrev)
			if dist <= stepDist+1.0 || (bullet.HitRadius > 0 && dist <= bullet.HitRadius) {
				reachedReturnEnd = true
			} else if bullet.MaxEndAt > 0 && now >= bullet.MaxEndAt {
				expired = true
			} else {
				expired = false
				currTime = now
			}
		} else if bullet.TargetID != 0 {
			exists, alive, tx, ty := bs.resolveHomingTargetLocked(bullet.TargetID, positions)
			if !exists {
				if bullet.HomingInterceptable {
					expired = true
				} else {
					expiredIDs = append(expiredIDs, bulletID)
					continue
				}
			} else if !alive {
				if bullet.HomingInterceptable {
					expired = true
				} else {
					bullet.StartX = pxPrev
					bullet.StartY = pyPrev
					bullet.StartTime = prevTime
					if bullet.DestX != float64(tx) || bullet.DestY != float64(ty) {
						bullet.DestX = float64(tx)
						bullet.DestY = float64(ty)
						result.BulletSteers = append(result.BulletSteers, BulletSteerEvent{
							BulletID: bulletID,
							StartX:   int16(math.Round(pxPrev)),
							StartY:   int16(math.Round(pyPrev)),
							DestX:    tx,
							DestY:    ty,
						})
					}
					bullet.TargetID = 0
					bullet.HomingDeadStop = true
					bullet.BlowOnEnd = false
					bullet.ExplodeOnExpire = false
					dist := math.Hypot(bullet.DestX-pxPrev, bullet.DestY-pyPrev)
					stepDist := bullet.Speed * float64(now-prevTime) / 1000.0
					if dist <= stepDist+1.0 || (bullet.MaxEndAt > 0 && now >= bullet.MaxEndAt) {
						reachedReturnEnd = true
					} else {
						if bullet.Speed > 0 {
							remMS := int64(math.Ceil(dist/bullet.Speed*1000.0)) + TickIntervalMS
							if bullet.MaxEndAt > 0 && prevTime+remMS > bullet.MaxEndAt {
								remMS = bullet.MaxEndAt - prevTime
								if remMS < 1 {
									remMS = 1
								}
							}
							bullet.LifeMS = remMS
						}
						expired = false
						currTime = now
					}
				}
			} else {
				bullet.StartX = pxPrev
				bullet.StartY = pyPrev
				bullet.StartTime = prevTime
				if bullet.DestX != float64(tx) || bullet.DestY != float64(ty) {
					bullet.DestX = float64(tx)
					bullet.DestY = float64(ty)
					result.BulletSteers = append(result.BulletSteers, BulletSteerEvent{
						BulletID: bulletID,
						StartX:   int16(math.Round(pxPrev)),
						StartY:   int16(math.Round(pyPrev)),
						DestX:    tx,
						DestY:    ty,
					})
				}
				if bullet.MaxEndAt > 0 && now >= bullet.MaxEndAt {
					expired = true
				} else {
					expired = false
					currTime = now
				}
			}
		}
		bx, by := bullet.BulletPos(currTime)
		if reachedReturnEnd {
			bx, by = bullet.DestX, bullet.DestY
			expired = true
		}

		contactR := HitboxRadius
		if bullet.HitRadius > 0 {
			contactR = bullet.HitRadius
		}
		type playerHitInfo struct {
			ID   uint32
			Frac float64
		}
		var allyHits []playerHitInfo
		if bullet.AllyHealMult > 0 && bullet.Power > 0 {
			for memberID, state := range bs.States {
				if !state.Alive || state.Camp != bullet.Camp || memberID == bullet.OwnerID {
					continue
				}
				if isAreaExiledOrStasisLocked(state, now) || hasActiveBuffTemplateLocked(state, 364409, now) || hasActiveBuffTemplateLocked(state, 354121, now) || hasActiveBuffTemplateLocked(state, 309202, now) || hasActiveBuffTemplateLocked(state, 316107, now) {
					continue
				}
				if bullet.HitTargets != nil && bullet.HitTargets[memberID] {
					continue
				}
				pos := positions[memberID]
				if pos == nil {
					continue
				}
				if hit, frac := SegmentCircleContact(pxPrev, pyPrev, bx, by, float64(pos.X), float64(pos.Y), contactR); hit {
					allyHits = append(allyHits, playerHitInfo{ID: memberID, Frac: frac})
				}
			}
		}
		applyAllyHealsUpTo := func(maxFrac float64) {
			if len(allyHits) == 0 || bullet.AllyHealMult <= 0 || bullet.Power <= 0 {
				return
			}
			healPower := bullet.Power
			if !bullet.RawFixed {
				if atk, ok := bs.States[bullet.OwnerID]; ok {
					healPower = atk.aoeBaseRaw(bullet.Power, 1.0, bullet.School, now)
				}
			}
			rawHeal := int32(math.Round(healPower * bullet.AllyHealMult))
			if rawHeal <= 0 {
				return
			}
			for _, ah := range allyHits {
				if ah.Frac > maxFrac {
					continue
				}
				if bullet.HitTargets == nil {
					bullet.HitTargets = make(map[uint32]bool)
				}
				if bullet.HitTargets[ah.ID] {
					continue
				}
				bullet.HitTargets[ah.ID] = true
				bs.ApplyHealLocked(ah.ID, rawHeal, bullet.OwnerID, now, &result)
			}
		}

		// 0. Check moving projectile-absorbing waves (e.g. Aquaman E 385201)
		absorbed := false
		absorbFrac := 2.0
		if !(bullet.IgnoreActors && bullet.SkipProjectileBlock) {
			for _, w := range bs.AbsorbWaves {
				if bullet.Camp == w.Camp {
					continue
				}
				dur := float64(w.EndAt - w.StartAt)
				frac := 1.0
				if dur > 0 {
					frac = float64(now-w.StartAt) / dur
					if frac < 0 {
						frac = 0
					} else if frac > 1 {
						frac = 1
					}
				}
				wx := w.StartX + (w.DestX-w.StartX)*frac
				wy := w.StartY + (w.DestY-w.StartY)*frac
				if hit, f := SegmentCircleContact(pxPrev, pyPrev, bx, by, wx, wy, w.Radius); hit {
					if !absorbed || f < absorbFrac {
						absorbed = true
						absorbFrac = f
						if bullet.OnBlocked != nil {
							blkFn := bullet.OnBlocked
							result.DashImpactHits = append(result.DashImpactHits, DashImpactHitEvent{
								OwnerID: bullet.OwnerID,
								ImpactX: int16(math.Round(wx)),
								ImpactY: int16(math.Round(wy)),
								Run: func(_, _, _, _ int16) ActionResult {
									return blkFn()
								},
							})
						}
					}
				}
			}
		}
		if absorbed {
			applyAllyHealsUpTo(absorbFrac)
			result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
			hitBullets = append(hitBullets, bulletID)
			expiredIDs = append(expiredIDs, bulletID)
			continue
		}

		// 1. Find earliest wall hit along segment
		wallHit, wallFrac := SegmentHitsWall(bs.Walls, pxPrev, pyPrev, bx, by)
		if dynHit, dynFrac := SegmentHitsWall(DynamicWaterWalls(bs.MapFeat.DynamicWalls, now), pxPrev, pyPrev, bx, by); dynHit && (!wallHit || dynFrac < wallFrac) {
			wallHit = true
			wallFrac = dynFrac
		}

		// 2. Find enemy player hits along segment
		var hitPlayers []playerHitInfo
		var firstPlayerFrac float64 = 2.0
		if !bullet.HomingDeadStop {
			for memberID, state := range bs.States {
				if !state.Alive || state.Camp == bullet.Camp || memberID == bullet.OwnerID {
					continue
				}
				if isAreaExiledOrStasisLocked(state, now) {
					continue
				}
				if bullet.TargetID != 0 && !bullet.HomingInterceptable && memberID != bullet.TargetID {
					continue // Python: homing missile only hits its locked target unless interceptable
				}
				if bullet.HitTargets != nil && bullet.HitTargets[memberID] {
					continue // piercing: already hit this target
				}
				if hasActiveBuffTemplateLocked(state, 364409, now) || hasActiveBuffTemplateLocked(state, 354121, now) || hasActiveBuffTemplateLocked(state, 309202, now) || hasActiveBuffTemplateLocked(state, 316107, now) {
					continue // untargetable mid-jump (Star Lord R 364409), Bamboo Copter (Doraemon 354121), or E vanish (Pegasus 309202)
				}
				if bullet.Budget != nil && bullet.Budget.SharedHits != nil && bullet.Budget.SharedHits[memberID] {
					continue // multi-pellet volley already hit this target (Python shared_hits)
				}
				pos := positions[memberID]
				if pos == nil {
					continue
				}
				if hit, frac := SegmentCircleContact(pxPrev, pyPrev, bx, by, float64(pos.X), float64(pos.Y), contactR); hit {
					if bullet.IgnoreActors {
						if !bullet.ReturnToCaster && !bullet.SkipProjectileBlock {
							if blocked, _ := CheckProjectileBlockedLocked(state, bullet.Basic, now); blocked && frac < firstPlayerFrac {
								firstPlayerFrac = frac
								hitPlayers = []playerHitInfo{{ID: memberID, Frac: frac}}
							}
						}
						continue
					}
					if bullet.Piercing {
						hitPlayers = append(hitPlayers, playerHitInfo{ID: memberID, Frac: frac})
					} else if frac < firstPlayerFrac {
						firstPlayerFrac = frac
						hitPlayers = []playerHitInfo{{ID: memberID, Frac: frac}}
					}
				}
			}
		}
		// For non-piercing, use the earliest player frac for priority check
		playerFrac := firstPlayerFrac
		if bullet.Piercing && len(hitPlayers) > 0 {
			playerFrac = 0.0 // piercing always processes player hits
		}

		// 3. Find NPC hits along segment (homing bullets targeting a tank skip NPCs)
		var npcHits []NPCSegmentHit
		npcFrac := 2.0
		if !bullet.HomingDeadStop && !bullet.IgnoreActors && !bullet.SkipNPCs && bs.NPCs != nil && (bullet.TargetID == 0 || bs.States[bullet.TargetID] == nil) {
			var skipNPCs map[uint32]bool
			if bullet.Piercing && len(bullet.HitTargets) > 0 {
				skipNPCs = bullet.HitTargets
			}
			rawHits := CheckBulletNPCCollisionSegments(bs.NPCs, pxPrev, pyPrev, bx, by, bullet.Camp, skipNPCs)
			for _, h := range rawHits {
				if bullet.TargetID != 0 && !bullet.HomingInterceptable && h.Res.NpcID != bullet.TargetID {
					continue
				}
				if bullet.Budget != nil && bullet.Budget.SharedHits != nil && bullet.Budget.SharedHits[h.Res.NpcID] {
					continue
				}
				if !bs.allowsBulletNPCLockedEx(bs.NPCs[h.Res.NpcID], bullet.OnlyEnemyAndMonsters, bullet.OnlyEnemyAndSummons, bullet.SkipStructures, bullet.OnlyCombatTargets, bullet.SkipNPCTemplates) {
					continue
				}
				npcHits = append(npcHits, h)
				if !bullet.Piercing {
					break
				}
			}
			if len(npcHits) > 0 {
				npcFrac = npcHits[0].Frac
			}
		}

		hitWallThisTick := wallHit && !bullet.ThroughWalls && (!bullet.Piercing || bullet.StopAtWalls)
		if hitWallThisTick {
			if len(hitPlayers) > 0 {
				keptPlayers := hitPlayers[:0]
				firstPlayerFrac = 2.0
				for _, ph := range hitPlayers {
					if ph.Frac < wallFrac {
						keptPlayers = append(keptPlayers, ph)
						if ph.Frac < firstPlayerFrac {
							firstPlayerFrac = ph.Frac
						}
					}
				}
				hitPlayers = keptPlayers
				if bullet.Piercing && len(hitPlayers) > 0 {
					playerFrac = 0.0
				} else {
					playerFrac = firstPlayerFrac
				}
			}
			if len(npcHits) > 0 {
				keptNPCs := npcHits[:0]
				for _, h := range npcHits {
					if h.Frac < wallFrac {
						keptNPCs = append(keptNPCs, h)
					}
				}
				npcHits = keptNPCs
				if len(npcHits) > 0 {
					npcFrac = npcHits[0].Frac
				} else {
					npcFrac = 2.0
				}
			}
		}

		// Determine what was hit FIRST along the segment
		if hitWallThisTick && len(hitPlayers) == 0 && len(npcHits) == 0 {
			applyAllyHealsUpTo(wallFrac)
			result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{
				BulletID: bulletID,
			})
			hitBullets = append(hitBullets, bulletID)
			continue
		}

		bulletHitPlayer := false
		blockedEnded := false
		blockedStopFrac := 2.0
		bulletBlown := false
		if len(hitPlayers) > 1 && bullet.Piercing && (bullet.BlockEndsBullet || bullet.PierceDecay > 0 || bullet.StopAtWalls || bullet.AllyHealMult > 0) {
			for i := 1; i < len(hitPlayers); i++ {
				for j := i; j > 0 && hitPlayers[j].Frac < hitPlayers[j-1].Frac; j-- {
					hitPlayers[j], hitPlayers[j-1] = hitPlayers[j-1], hitPlayers[j]
				}
			}
		}
		stepPlayer := func(ph playerHitInfo) bool {
			if blockedEnded && ph.Frac > blockedStopFrac {
				return true
			}
			if true {
				memberID := ph.ID
				state := bs.States[memberID]
				pos := positions[memberID]
				if state == nil || pos == nil {
					return false
				}
				// Projectile block/reflect check (Python: projectile_blocked())
				blocked, reflected := CheckProjectileBlockedLocked(state, bullet.Basic, now)
				if blocked {
					if bullet.Budget != nil && bullet.Budget.SharedHits != nil {
						bullet.Budget.SharedHits[memberID] = true
					}
					if !bullet.Piercing || bullet.BlockEndsBullet {
						result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
						hitBullets = append(hitBullets, bulletID)
						expiredIDs = append(expiredIDs, bulletID)
						blockedEnded = true
						blockedStopFrac = ph.Frac
						bulletBlown = true
						if bullet.OnBlocked != nil {
							blkFn := bullet.OnBlocked
							result.DashImpactHits = append(result.DashImpactHits, DashImpactHitEvent{
								OwnerID: bullet.OwnerID,
								ImpactX: pos.X,
								ImpactY: pos.Y,
								Run: func(_, _, _, _ int16) ActionResult {
									return blkFn()
								},
							})
						}
					}
					if reflected {
						// Create reflected bullet aimed back at the attacker
						if attackerPos := positions[bullet.OwnerID]; attackerPos != nil {
							bs.NextBulletID++
							refBullet := &BulletFlight{
								ID:         bs.NextBulletID,
								OwnerID:    memberID, // reflector becomes new owner
								Camp:       state.Camp,
								Template:   bullet.Template,
								StartX:     float64(pos.X),
								StartY:     float64(pos.Y),
								DestX:      float64(attackerPos.X),
								DestY:      float64(attackerPos.Y),
								Speed:      bullet.Speed,
								StartTime:  now,
								LifeMS:     bullet.LifeMS,
								Power:      bullet.Power,
								School:     bullet.School,
								Pierce:     bullet.Pierce,
								DamageMult: bullet.DamageMult,
								Basic:      bullet.Basic,
								Reflected:  true,
							}
							bs.Bullets[refBullet.ID] = refBullet
						}
					} else {
						var atkX, atkY int16
						if attackerPos := positions[bullet.OwnerID]; attackerPos != nil {
							atkX, atkY = attackerPos.X, attackerPos.Y
						}
						result.ProjectileBlocks = append(result.ProjectileBlocks, ProjectileBlockEvent{
							DefenderID:     memberID,
							AttackerID:     bullet.OwnerID,
							AttackerX:      atkX,
							AttackerY:      atkY,
							AttackerAttack: bs.getEffectivePhysAttackLocked(bullet.OwnerID, now),
							Reflected:      bullet.Reflected,
						})
					}
					if !bullet.Piercing || blockedEnded {
						return true // stop processing more targets
					}
					return false // piercing: skip this target, continue to next
				}

				if bullet.Template == 1000114 || bullet.Template == 1001114 {
					bs.onElectricTowerChainHitLocked(bullet, memberID, now, positions, &result)
					result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
					hitBullets = append(hitBullets, bulletID)
					bulletHitPlayer = true
					bulletBlown = true
					return true
				}
				if bullet.SkipDirectDamage {
					if bullet.Piercing {
						if bullet.HitTargets == nil {
							bullet.HitTargets = make(map[uint32]bool)
						}
						bullet.HitTargets[memberID] = true
					} else {
						result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
						hitBullets = append(hitBullets, bulletID)
						bulletBlown = true
					}
					hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*ph.Frac))
					hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*ph.Frac))
					result.BulletHits = append(result.BulletHits, BulletHitEvent{
						AttackerID:       bullet.OwnerID,
						TargetID:         memberID,
						Template:         bullet.Template,
						TargetX:          pos.X,
						TargetY:          pos.Y,
						HitX:             hitPtX,
						HitY:             hitPtY,
						PreHP:            state.HP,
						SkipDirectDamage: true,
					})
					bulletHitPlayer = true
					if !bullet.Piercing {
						return true
					}
					return false
				}

				// HIT! Calculate damage
				hpBefore := state.HP
				var damage int32
				var isCrit bool
				if bullet.ProximityScaleRef > 0 {
					ox, oy := bullet.StartX, bullet.StartY
					if oPos := positions[bullet.OwnerID]; oPos != nil {
						if os := bs.States[bullet.OwnerID]; os != nil && os.Alive {
							ox, oy = float64(oPos.X), float64(oPos.Y)
						}
					}
					dist := math.Hypot(float64(pos.X)-ox, float64(pos.Y)-oy)
					proxFactor := 1.0 + math.Max(0, 1.0-dist/bullet.ProximityScaleRef)
					origMult := bullet.DamageMult
					bullet.DamageMult = origMult * proxFactor
					if bullet.Template == 390311 && bullet.TargetID != 0 && bullet.TargetID != memberID {
						bullet.DamageMult *= 0.5
					}
					damage, isCrit = bs.calculateDamageEx(bullet, memberID, now)
					bullet.DamageMult = origMult
				} else {
					damage, isCrit = bs.calculateDamageEx(bullet, memberID, now)
				}
				var immune bool
				bulletAttacker := bs.States[bullet.OwnerID]
				damage, immune = applyDefenseModifiersEx(bulletAttacker, state, damage, now, bullet.School, bullet.Basic)
				if !immune && absorbSkillDamageToHeal(state, memberID, damage, !bullet.Basic, now, &result) {
					immune = true
				}
				preBlocked := false
				if !immune && damage > 0 && bs.checkDaredevilProjectileDodgeLocked(state, memberID, bullet.OwnerID, !bullet.Basic, bullet.School, now, &result) {
					immune = true
					preBlocked = true
					if bullet.Budget != nil && bullet.Budget.SharedHits != nil {
						bullet.Budget.SharedHits[memberID] = true
					}
				}
				if !immune && damage > 0 && bs.checkPreDamageBlockLocked(state, memberID, bullet.OwnerID, bullet.Basic, false, bullet.School, damage, now, &result) {
					immune = true
					preBlocked = true
					if bullet.Budget != nil && bullet.Budget.SharedHits != nil {
						bullet.Budget.SharedHits[memberID] = true
					}
				}
				if !preBlocked {
					for _, preID := range bullet.PreHitBuffs {
						bf := BuffEvent{TargetID: memberID, CasterID: bullet.OwnerID, TemplateID: preID, InstID: preID, Stacks: 1}
						if applied, instID, stacks := bs.applyBuffLocked(bf, bullet.OwnerID, now); applied {
							var dur uint32
							if tpl, ok := GetBuffTemplate(preID); ok && tpl.PersistTime > 0 {
								dur = uint32(tpl.PersistTime)
							}
							result.Buffs = append(result.Buffs, BuffEvent{
								TargetID:   memberID,
								CasterID:   bullet.OwnerID,
								TemplateID: preID,
								InstID:     instID,
								Stacks:     stacks,
								DurationMS: dur,
							})
						}
					}
				}
				if immune {
					if !bullet.Piercing {
						result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
						hitBullets = append(hitBullets, bulletID)
						bulletBlown = true
					} else if !preBlocked && (len(bullet.PreHitBuffs) > 0 || bullet.Template == 351100 || bullet.Template == 343211 || bullet.Template == nzSkillEForm || bullet.Template == mdBulletSpWave) {
						if bullet.HitTargets == nil {
							bullet.HitTargets = make(map[uint32]bool)
						}
						bullet.HitTargets[memberID] = true
					}
					if !preBlocked && (len(bullet.PreHitBuffs) > 0 || bullet.Template == 351100 || bullet.Template == 351301 || bullet.Template == 351411 || bullet.Template == 357401 || bullet.Template == 343100 || bullet.Template == 343211 || bullet.Template == nzSkillE || bullet.Template == nzSkillEForm || bullet.Template == mdBasicSnake || bullet.Template == mdSkillE || bullet.Template == mdBulletEBnc || bullet.Template == mdBulletSpWave) {
						if bullet.Budget != nil && bullet.Budget.SharedHits != nil {
							bullet.Budget.SharedHits[memberID] = true
						}
						hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*ph.Frac))
						hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*ph.Frac))
						result.BulletHits = append(result.BulletHits, BulletHitEvent{
							AttackerID:    bullet.OwnerID,
							TargetID:      memberID,
							Template:      bullet.Template,
							TargetX:       pos.X,
							TargetY:       pos.Y,
							HitX:          hitPtX,
							HitY:          hitPtY,
							ShieldBlocked: true,
							OwnerGen:      bullet.OwnerGen,
						})
					}
					return false
				}
				if bullet.Budget != nil && bullet.Budget.SharedHits != nil {
					bullet.Budget.SharedHits[memberID] = true
				}
				if tryKiritoPreLethalRescueLocked(state, memberID, bullet.OwnerID, bullet.School, !bullet.Basic, damage, false, now, &result) {
					result.HpChanges = append(result.HpChanges, HpChangeEvent{
						ObjID: memberID,
						HP:    state.HP,
					})
					if !bullet.Piercing {
						result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
						hitBullets = append(hitBullets, bulletID)
						bulletBlown = true
					} else {
						if bullet.HitTargets == nil {
							bullet.HitTargets = make(map[uint32]bool)
						}
						bullet.HitTargets[memberID] = true
					}
					bulletHitPlayer = true
					if bullet.Template == nzSkillE || bullet.Template == nzSkillEForm {
						hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*ph.Frac))
						hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*ph.Frac))
						result.BulletHits = append(result.BulletHits, BulletHitEvent{
							AttackerID:    bullet.OwnerID,
							TargetID:      memberID,
							Template:      bullet.Template,
							TargetX:       pos.X,
							TargetY:       pos.Y,
							HitX:          hitPtX,
							HitY:          hitPtY,
							ShieldBlocked: true,
							OwnerGen:      bullet.OwnerGen,
						})
					}
					return false
				}
				if damage > 0 {
					damage = capDamagePerHitLocked(state, damage, now)
				}
				result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
					TargetID:   memberID,
					AttackerID: bullet.OwnerID,
					Damage:     damage,
					School:     bullet.School,
					IsSkill:    !bullet.Basic,
					Reflected:  bullet.Reflected,
				})

				// Hostage 50% damage redirection (Cao Cao 366806 -> 366801)
				bs.redirectHostageDamageLocked(state, memberID, &damage, bullet.School, bullet.Reflected, now, &result)

				// Shield absorption: damage hits shield first
				shieldAbsorbed, brokenIDs := absorbShieldLocked(state, memberID, &damage, now, &result)
				if shieldAbsorbed > 0 && state.Shield == 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].ShieldBroken = true
					}
				}
				if len(brokenIDs) > 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].BrokenShieldIDs = append(result.TakeDamages[n-1].BrokenShieldIDs, brokenIDs...)
					}
				}
				if damage > 0 && hasActiveBuffTemplateLocked(state, 391113, now) {
					state.LedgerDamage += int32(math.Round(float64(damage) * 0.75))
					state.LedgerSource = bullet.OwnerID
					damage = 0
				}

				state.HP -= damage
				if state.HP < 0 {
					state.HP = 0
				}

				// Track damage for the attacker & victim
				totalDmg := shieldAbsorbed + damage
				hpLoss := hpBefore - state.HP
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].HPLoss = hpLoss
				}
				state.DamageIn += totalDmg
				bs.recordAssistDamageLocked(memberID, bullet.OwnerID, hpLoss, now)
				if attacker, ok := bs.States[bullet.OwnerID]; ok {
					attacker.DamageOut += totalDmg
					// Lifesteal: heal attacker based on actual HP loss (not shield, not overkill)
					sameLife := bullet.OwnerGen == 0 || attacker.Generation+1 == bullet.OwnerGen
					ls := 0.0
					if sameLife || bullet.MissingHPLifesteal == 0 {
						ls = bullet.Lifesteal
					}
					if bullet.Basic {
						ls += attacker.BasicLifesteal + AttrBonusLocked(attacker, now, AttrLifesteal)
					} else {
						ls += attacker.SkillLifesteal
						if bullet.MissingHPLifesteal > 0 && attacker.Alive && sameLife && attacker.MaxHP > 0 {
							missingFrac := 1.0 - float64(attacker.HP)/float64(attacker.MaxHP)
							if missingFrac > 0 {
								if missingFrac > 1 {
									missingFrac = 1
								}
								ls += bullet.MissingHPLifesteal * missingFrac
							}
						}
					}
					if ls > 0 && hpLoss > 0 && attacker.Alive {
						vampHeal := LifestealAmount(hpLoss, ls)
						if vampHeal > 0 {
							if actualVamp := bs.ApplyHealLocked(bullet.OwnerID, vampHeal, bullet.OwnerID, now, &result); actualVamp > 0 {
								if attacker.TankID == 10000067 {
									bf := BuffEvent{TargetID: bullet.OwnerID, CasterID: bullet.OwnerID, TemplateID: 342120, InstID: 342120, Stacks: 1, DurationMS: 700}
									bs.applyBuffLocked(bf, bullet.OwnerID, now)
									result.Buffs = append(result.Buffs, bf)
								}
							}
						}
					}
				}

				// HP delta for fly text (msg 1605)
				hpDelta := state.HP - hpBefore
				if hpDelta != 0 || shieldAbsorbed > 0 {
					delta := hpDelta
					if shieldAbsorbed > 0 && delta == 0 {
						delta = -shieldAbsorbed // show shield damage as negative delta
					}
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
						ObjID:    memberID,
						Delta:    delta,
						Crit:     isCrit,
						CasterID: bullet.OwnerID,
					})
				}
				// Optional pre-hit missing-HP true damage (evaluated against hpBefore prior to primary hit loss; respects true-damage immunity).
				if bullet.PreMissingPct > 0 && state.HP > 0 && state.MaxHP > hpBefore && !IsSchoolImmuneLocked(state, "true", now) {
					extra := int32(math.Round(float64(state.MaxHP-hpBefore) * bullet.PreMissingPct))
					if extra > 0 {
						hpBeforeExtra := state.HP
						if tryKiritoPreLethalRescueLocked(state, memberID, bullet.OwnerID, "true", true, extra, false, now, &result) {
							goto afterPreMissing
						}
						result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
							TargetID:   memberID,
							AttackerID: bullet.OwnerID,
							Damage:     extra,
							School:     "true",
							IsSkill:    true,
							Reflected:  bullet.Reflected,
						})
						extraShield, extraBrokenIDs := absorbShieldLocked(state, memberID, &extra, now, &result)
						if extraShield > 0 && state.Shield == 0 {
							if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
								result.TakeDamages[n-1].ShieldBroken = true
							}
						}
						if len(extraBrokenIDs) > 0 {
							if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
								result.TakeDamages[n-1].BrokenShieldIDs = append(result.TakeDamages[n-1].BrokenShieldIDs, extraBrokenIDs...)
							}
						}
						state.HP -= extra
						if state.HP < 0 {
							state.HP = 0
						}
						extraHPLoss := hpBeforeExtra - state.HP
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].HPLoss = extraHPLoss
						}
						extraTotal := extraShield + extra
						state.DamageIn += extraTotal
						bs.recordAssistDamageLocked(memberID, bullet.OwnerID, extraHPLoss, now)
						if attacker, ok := bs.States[bullet.OwnerID]; ok {
							attacker.DamageOut += extraTotal
						}
						extraDelta := state.HP - hpBeforeExtra
						if extraShield > 0 && extraDelta == 0 {
							extraDelta = -extraShield
						}
						if extraDelta != 0 {
							result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
								ObjID:    memberID,
								Delta:    extraDelta,
								CasterID: bullet.OwnerID,
							})
						}
					}
				}
			afterPreMissing:
				result.HpChanges = append(result.HpChanges, HpChangeEvent{
					ObjID: memberID,
					HP:    state.HP,
				})
				if !bullet.Piercing {
					result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{
						BulletID: bulletID,
					})
					bulletBlown = true
				}
				// Track piercing hit targets
				if bullet.Piercing {
					if bullet.HitTargets == nil {
						bullet.HitTargets = make(map[uint32]bool)
					}
					bullet.HitTargets[memberID] = true
					if bullet.PierceDecay > 0 {
						if bullet.DamageMult <= 0 {
							bullet.DamageMult = 1.0
						}
						bullet.DamageMult *= bullet.PierceDecay
					}
				}
				hadMark := false
				if bullet.MarkBuff != 0 && state.ActiveBuffs != nil {
					if ab, ok := state.ActiveBuffs[bullet.MarkBuff]; ok && (!bullet.MarkRequireCaster || ab.CasterID == bullet.OwnerID) && (ab.ExpiresAt == 0 || now < ab.ExpiresAt) {
						hadMark = true
						if bullet.ConsumeMarkOnHit {
							delete(state.ActiveBuffs, bullet.MarkBuff)
							result.Buffs = append(result.Buffs, BuffEvent{
								Remove:     true,
								TargetID:   memberID,
								TemplateID: bullet.MarkBuff,
								InstID:     ab.InstID,
							})
						}
					}
				}
				hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*ph.Frac))
				hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*ph.Frac))
				result.BulletHits = append(result.BulletHits, BulletHitEvent{
					AttackerID:           bullet.OwnerID,
					TargetID:             memberID,
					Template:             bullet.Template,
					TargetX:              pos.X,
					TargetY:              pos.Y,
					HitX:                 hitPtX,
					HitY:                 hitPtY,
					PreHP:                hpBefore,
					HPLoss:               hpBefore - state.HP,
					ShieldBlocked:        (hpBefore - state.HP) <= 0,
					TargetHasPassiveMark: hadMark,
					ChainVisited:         bullet.ChainVisited,
					ChainHop:             bullet.ChainHop,
					OwnerGen:             bullet.OwnerGen,
				})

				checkLuffyPassiveThresholdLocked(state, memberID, hpBefore, now, &result)

				// Check death (unless rescued by BuffEffectRescue e.g. Deadpool R / Kirito 371101)
				if state.HP <= 0 {
					if checkDeathRescueExLocked(state, memberID, hpBefore, now, &result) {
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].Rescued = true
						}
					} else {
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].Killed = true
						}
						px, py := int16(0), int16(0)
						if pos != nil {
							px, py = pos.X, pos.Y
						}
						bs.handlePlayerKillDeathLocked(memberID, bullet.OwnerID, bullet.Template, px, py, now, pos != nil, &result)
					}
				}

				if !bullet.Piercing {
					hitBullets = append(hitBullets, bulletID)
				}
				bulletHitPlayer = true
			}
			return false
		}

		// Check NPC hits (piercing bullets can hit both players AND NPCs)
		stepNPC := func(h NPCSegmentHit) bool {
			if blockedEnded && h.Frac > blockedStopFrac {
				return true
			}
			if true {
				npcHit := h.Res
				npcHitFrac := h.Frac
				if bullet.Budget != nil && bullet.Budget.SharedHits != nil {
					bullet.Budget.SharedHits[npcHit.NpcID] = true
				}
				npc := bs.NPCs[npcHit.NpcID]
				isStructure := bs.isStructureNPCLocked(npc)
				if npc != nil && bs.isBaseLockedByTurretsLocked(npc) {
					if !bullet.Piercing {
						result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
						hitBullets = append(hitBullets, bulletID)
						bulletBlown = true
						if bullet.EmitNPCBulletHit {
							hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*npcHitFrac))
							hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*npcHitFrac))
							result.BulletHits = append(result.BulletHits, BulletHitEvent{
								AttackerID:    bullet.OwnerID,
								TargetID:      npc.ID,
								Template:      bullet.Template,
								TargetX:       npc.X,
								TargetY:       npc.Y,
								HitX:          hitPtX,
								HitY:          hitPtY,
								NonTankTarget: true,
								ShieldBlocked: true,
							})
						}
					}
					bs.notifyMap333BaseLockedLocked(npc.Camp, now, &result)
				} else if npc != nil && !npc.DamageImmune && !npc.Untargetable && npc.MaxHP >= 0 && bs.allowsBulletNPCLockedEx(npc, bullet.OnlyEnemyAndMonsters, bullet.OnlyEnemyAndSummons, bullet.SkipStructures, bullet.OnlyCombatTargets, bullet.SkipNPCTemplates) {
					if bullet.Piercing {
						if bullet.HitTargets == nil {
							bullet.HitTargets = make(map[uint32]bool)
						}
						if bullet.HitTargets[npc.ID] {
							return false
						}
						bullet.HitTargets[npc.ID] = true
					}
					if bullet.SkipDirectDamage {
						if !bullet.Piercing {
							result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
							hitBullets = append(hitBullets, bulletID)
							bulletBlown = true
						}
						hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*npcHitFrac))
						hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*npcHitFrac))
						result.BulletHits = append(result.BulletHits, BulletHitEvent{
							AttackerID:       bullet.OwnerID,
							TargetID:         npc.ID,
							Template:         bullet.Template,
							TargetX:          npc.X,
							TargetY:          npc.Y,
							HitX:             hitPtX,
							HitY:             hitPtY,
							PreHP:            npc.HP,
							SkipDirectDamage: true,
							NonTankTarget:    true,
						})
						if !bullet.Piercing {
							return true
						}
						return false
					}
					// Check crit for NPC hits (0 base, crystal/buff bonus only)
					npcCritChance := attackerCritChanceLocked(bs.States[bullet.OwnerID], now)
					npcCrit := bullet.ForceCrit || (!bullet.Reflected && bullet.Basic && bullet.School != "true" && npcCritChance > 0 && rand.Float64() < npcCritChance)
					var damage int32
					if npc.Type == 3 || npc.Type == 4 || npc.Type == 6 || npc.PvpKind != "" {
						// Base (3), Turret (4), Repair Box (6), or PvP AI NPC: real attack damage with armor
						mult := bullet.DamageMult
						if mult <= 0 {
							mult = 1.0
						}
						if bullet.MinionDmgMult > 0 && npc.Type == 6 {
							mult *= bullet.MinionDmgMult
						}
						if bullet.StructureDmgMult > 0 && isStructure {
							mult *= bullet.StructureDmgMult
						}
						targetArmor := float64(npc.Armor)
						if bullet.School == "energy" && npc.EnergyArmor > 0 {
							targetArmor = float64(npc.EnergyArmor)
						}
						rawNPC, npcPierce, _, npcCritDmgMod, npcPenPct, npcArmorRed, npcInverseArmor := bs.resolveBulletAttackLocked(bullet, now)
						rawNPC *= mult
						rawNPC = applyBulletTargetMarkMultLocked(npc.ActiveBuffs, bullet, rawNPC, now)
						rawNPC = consumeVolleyBudget(bullet.Budget, npc.ID, rawNPC)
						npcCritMult := bullet.CritMultiplier
						if npcCritMult <= 0 {
							npcCritMult = DefaultCritMultiplier + npcCritDmgMod
							if npcCritMult < 1.0 {
								npcCritMult = 1.0
							}
						}
						dmgF := 0.0
						if rawNPC > 0 {
							dmgF = CalculateDamage(DamageParams{
								Raw:            rawNPC,
								School:         bullet.School,
								Pierce:         npcPierce,
								PenetrationPct: npcPenPct,
								ArmorReduction: npcArmorRed,
								TargetArmor:    targetArmor,
								InverseArmor:   npcInverseArmor,
								Critical:       npcCrit,
								CritMultiplier: npcCritMult,
							})
						}
						if npc.PvpKind == "bomb_cart" && bs.isBombCartEscortedLocked(npc, positions, now) {
							dmgF *= 0.10 // Map 70 BombCart: 90% damage reduction while escorted by allies
						}
						damage = int32(math.Round(dmgF))
						if rawNPC > 0 && damage < 1 {
							damage = 1
						}
					} else {
						// Ordinary destructible obstacle (Type == 1): always max_hp / 4 per hit (no crit)
						damage = npc.MaxHP / 4
						if damage < 1 {
							damage = 1
						}
					}
					if bullet.Piercing && bullet.PierceDecay > 0 {
						if bullet.DamageMult <= 0 {
							bullet.DamageMult = 1.0
						}
						bullet.DamageMult *= bullet.PierceDecay
					}
					if npc.IncomingDmgMult > 0 {
						damage = int32(math.Round(float64(damage) * npc.IncomingDmgMult))
					}
					npcHPBefore := npc.HP
					npc.HP -= damage
					var npcExtraTrue int32
					if bullet.PreMissingPct > 0 && npc.HP > 0 && (npc.Type == 3 || npc.Type == 4 || npc.Type == 6 || npc.PvpKind != "") && npc.MaxHP > npcHPBefore {
						extraF := float64(npc.MaxHP-npcHPBefore) * bullet.PreMissingPct
						if bullet.StructureDmgMult > 0 && isStructure {
							extraF *= bullet.StructureDmgMult
						}
						if npc.PvpKind == "bomb_cart" && bs.isBombCartEscortedLocked(npc, positions, now) {
							extraF *= 0.10
						}
						if extra := int32(math.Round(extraF)); extra > 0 {
							npcExtraTrue = extra
							npc.HP -= extra
						}
					}
					if npc.HP <= 0 {
						npc.HP = 0
						npc.Alive = false
						if npcHPBefore > 0 {
							bs.rewardNPCDeathLocked(bullet.OwnerID, npc, &result)
							bs.onPvpNPCDeathLocked(bullet.OwnerID, npc, now, &result)
						}
					}
					emittedNPCHit := false
					if (bullet.Template == 301100 || bullet.Template == 367100 || bullet.EmitNPCBulletHit) && npcHPBefore > npc.HP {
						emittedNPCHit = true
						hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*npcHitFrac))
						hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*npcHitFrac))
						result.BulletHits = append(result.BulletHits, BulletHitEvent{
							AttackerID:     bullet.OwnerID,
							TargetID:       npc.ID,
							Template:       bullet.Template,
							TargetX:        npc.X,
							TargetY:        npc.Y,
							HitX:           hitPtX,
							HitY:           hitPtY,
							HPLoss:         npcHPBefore - npc.HP,
							PreHP:          npcHPBefore,
							NonTankTarget:  true,
							NonTankMonster: bs.isMonsterNPCLocked(npc),
							OwnerGen:       bullet.OwnerGen,
						})
					}
					npcHPLoss := npcHPBefore - npc.HP
					if npcHPLoss > 0 && npc.Type != 1 && npc.Type != 6 {
						if attacker := bs.States[bullet.OwnerID]; attacker != nil && attacker.Alive {
							sameLife := bullet.OwnerGen == 0 || attacker.Generation+1 == bullet.OwnerGen
							npcLS := 0.0
							if sameLife || bullet.MissingHPLifesteal == 0 {
								npcLS = bullet.Lifesteal
							}
							if bullet.Basic {
								npcLS += AttrBonusLocked(attacker, now, AttrLifesteal)
							} else if bullet.MissingHPLifesteal > 0 && sameLife && attacker.MaxHP > 0 {
								missingFrac := 1.0 - float64(attacker.HP)/float64(attacker.MaxHP)
								if missingFrac > 0 {
									if missingFrac > 1 {
										missingFrac = 1
									}
									npcLS += bullet.MissingHPLifesteal * missingFrac
								}
							}
							if bullet.NonTankLifestealHalf {
								npcLS *= 0.5
							}
							if npcLS > 0 && !hasActiveBuffTemplateLocked(attacker, 344104, now) {
								if vampHeal := LifestealAmount(npcHPLoss, npcLS); vampHeal > 0 {
									atkHPBefore := attacker.HP
									attacker.HP += vampHeal
									if attacker.HP > attacker.MaxHP {
										attacker.HP = attacker.MaxHP
									}
									if actualVamp := attacker.HP - atkHPBefore; actualVamp > 0 {
										result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: bullet.OwnerID, HP: attacker.HP})
										result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: bullet.OwnerID, Delta: actualVamp, CasterID: bullet.OwnerID})
									}
								}
								if attacker.TankID == 10000067 {
									bf := BuffEvent{TargetID: bullet.OwnerID, CasterID: bullet.OwnerID, TemplateID: 342120, InstID: 342120, Stacks: 1, DurationMS: 700}
									bs.applyBuffLocked(bf, bullet.OwnerID, now)
									result.Buffs = append(result.Buffs, bf)
								}
							}
						}
					}
					result.HpChanges = append(result.HpChanges, HpChangeEvent{
						ObjID: npc.ID,
						HP:    npc.HP,
					})
					if npc.Type != 1 && npc.Type != 5 && npc.Type != 6 {
						if damage > 0 {
							result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
								ObjID:    npc.ID,
								Delta:    -damage,
								Crit:     npcCrit,
								CasterID: bullet.OwnerID,
							})
						}
						if npcExtraTrue > 0 {
							result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
								ObjID:    npc.ID,
								Delta:    -npcExtraTrue,
								CasterID: bullet.OwnerID,
							})
						}
						isMonster := bs.isMonsterNPCLocked(npc)
						isSummoned := bs.isSummonedTankNPCLocked(npc)
						if !emittedNPCHit && (bullet.Template != 368310 || isMonster) && (npc.Type == 3 || npc.Type == 4 || npc.Type == 7 || (npc.PvpKind != "" && (bullet.Template == 350211 || bullet.Template == 351301 || bullet.Template == 351411 || bullet.Template == 357401 || bullet.Template == 371131)) || bullet.Template == 368310 || bullet.Template == thorSkillE || bullet.Template == thorSkillEChain || (bullet.OnlyEnemyAndMonsters && isMonster) || (bullet.OnlyEnemyAndSummons && isSummoned) || (bullet.TargetID != 0 && npc.ID == bullet.TargetID)) {
							hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*npcHitFrac))
							hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*npcHitFrac))
							result.BulletHits = append(result.BulletHits, BulletHitEvent{
								AttackerID:     bullet.OwnerID,
								TargetID:       npc.ID,
								Template:       bullet.Template,
								TargetX:        npc.X,
								TargetY:        npc.Y,
								HitX:           hitPtX,
								HitY:           hitPtY,
								PreHP:          npcHPBefore,
								HPLoss:         npcHPLoss,
								NonTankTarget:  npc.PvpKind != "" || bullet.Template == 368310 || bullet.Template == 371131 || bullet.OnlyEnemyAndMonsters || bullet.OnlyEnemyAndSummons || bullet.Template == thorSkillE || bullet.Template == thorSkillEChain,
								NonTankMonster: isMonster,
								ChainVisited:   bullet.ChainVisited,
								ChainHop:       bullet.ChainHop,
							})
						}
					} else if !emittedNPCHit && (bullet.Template == 339106 || bullet.Template == 349100 || bullet.Template == 349121 || bullet.Template == 352100 ||
						bullet.Template == thorSkillE || bullet.Template == thorSkillEChain ||
						(npc.Type != 1 && bullet.TargetID != 0 && npc.ID == bullet.TargetID) ||
						(bullet.Template == 368310 && bs.isMonsterNPCLocked(npc)) ||
						(bullet.OnlyEnemyAndMonsters && bs.isMonsterNPCLocked(npc)) ||
						bullet.EmitNPCBulletHit ||
						((npc.Type == 6 || npc.PvpKind != "") && (bullet.Template == 350211 || bullet.Template == 351301 || bullet.Template == 351411 || bullet.Template == 357401 || bullet.Template == 371131 || bullet.Template == 386100 || bullet.Template == 386110 || bullet.Template == 386301 || bullet.Template == 386401))) {
						hitPtX := int16(math.Round(pxPrev + (bx-pxPrev)*npcHitFrac))
						hitPtY := int16(math.Round(pyPrev + (by-pyPrev)*npcHitFrac))
						result.BulletHits = append(result.BulletHits, BulletHitEvent{
							AttackerID:     bullet.OwnerID,
							TargetID:       npc.ID,
							Template:       bullet.Template,
							TargetX:        npc.X,
							TargetY:        npc.Y,
							HitX:           hitPtX,
							HitY:           hitPtY,
							PreHP:          npcHPBefore,
							HPLoss:         npcHPLoss,
							ShieldBlocked:  npcHPLoss <= 0,
							NonTankTarget:  true,
							NonTankMonster: bs.isMonsterNPCLocked(npc),
							ChainVisited:   bullet.ChainVisited,
							ChainHop:       bullet.ChainHop,
						})
					}
					if !bullet.Piercing {
						result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{
							BulletID: bulletID,
						})
						hitBullets = append(hitBullets, bulletID)
						bulletBlown = true
					}
					if !npc.Alive {
						if (npc.ID>>26) == 5 || npc.RespawnMS > 0 {
							result.RemovedObjects = append(result.RemovedObjects, npc.ID)
						}
						if npc.Type == 1 && !npc.NoDrop {
							bs.SpawnDropAtLocked(npc.X, npc.Y, 0.30, &result)
							if bs.MapID == 1 {
								bs.onMayaCrateDestroyedLocked(npc.X, npc.Y, positions, now, &result)
							}
						}
						if npc.Type == 6 && npc.RepairTarget != 0 {
							result.Buffs = append(result.Buffs, BuffEvent{
								Remove: true, TargetID: npc.RepairTarget, InstID: 10,
							})
							npc.RepairTarget = 0
							npc.RepairTicksLeft = 0
						}
						result.NPCDamages = append(result.NPCDamages, NPCDamageEvent{
							NpcID: npc.ID,
							HP:    0,
							Dead:  true,
							X:     npc.X,
							Y:     npc.Y,
						})
						if bs.Mode.PveState != nil && npc.Camp == 2 {
							bs.Mode.PveState.OnNPCDeath(npc.ID, npc.Template)
						}
						// Base destroyed -> opposing camp wins immediately
						if npc.Type == 4 && (bs.MapID == 333 || (bs.MapID == 174 && (npc.Template == 1000002 || npc.Template == 1000102))) {
							bs.onMap333TurretDestroyedLocked(npc.Camp, &result)
						}
						if npc.Type == 3 && (npc.Camp == 1 || npc.Camp == 2) {
							winner := uint8(3 - npc.Camp)
							bs.Finished = true
							bs.Winner = winner
							result.GameOver = true
							result.Winner = winner
							result.Scores = bs.Scores
							result.ElapsedMS = int32(now - bs.StartTime)
						}
					}
					if !bullet.Piercing {
						return true
					}
				}
			}
			return false
		}

		if bullet.Piercing && (bullet.PierceDecay > 0 || bullet.BlockEndsBullet) {
			pi, ni := 0, 0
			for pi < len(hitPlayers) || ni < len(npcHits) {
				if pi < len(hitPlayers) && (ni >= len(npcHits) || hitPlayers[pi].Frac <= npcHits[ni].Frac) {
					if stepPlayer(hitPlayers[pi]) {
						break
					}
					pi++
				} else {
					if stepNPC(npcHits[ni]) {
						break
					}
					ni++
				}
			}
		} else {
			if len(hitPlayers) > 0 && (bullet.Piercing || playerFrac <= npcFrac) {
				for _, ph := range hitPlayers {
					if stepPlayer(ph) {
						break
					}
				}
			}
			if (!bulletHitPlayer || bullet.Piercing) && len(npcHits) > 0 {
				for _, h := range npcHits {
					if stepNPC(h) {
						break
					}
				}
			}
		}
		if hitWallThisTick && !blockedEnded {
			if !bulletBlown {
				result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{BulletID: bulletID})
				hitBullets = append(hitBullets, bulletID)
				bulletBlown = true
			}
			blockedEnded = true
		}
		if len(allyHits) > 0 {
			maxFrac := 2.0
			if blockedEnded {
				if blockedStopFrac < maxFrac {
					maxFrac = blockedStopFrac
				}
				if hitWallThisTick && wallFrac < maxFrac {
					maxFrac = wallFrac
				}
			}
			applyAllyHealsUpTo(maxFrac)
		}
		if blockedEnded {
			continue
		}
		if !bullet.HomingDeadStop && !blockedEnded && !bulletBlown && !(bulletHitPlayer && !bullet.Piercing) && expired && !bullet.HitsWall && bullet.OnEnd != nil && (!bullet.ReturnToCaster || reachedReturnEnd) {
			endFn := bullet.OnEnd
			result.DashImpactHits = append(result.DashImpactHits, DashImpactHitEvent{
				OwnerID: bullet.OwnerID,
				ImpactX: int16(math.Round(bx)),
				ImpactY: int16(math.Round(by)),
				Run: func(ix, iy, _, _ int16) ActionResult {
					return endFn(ix, iy)
				},
			})
		}
		if !bulletBlown && expired {
			if !bulletHitPlayer && bullet.ExplodeOnExpire {
				endX := int16(math.Round(bullet.DestX))
				endY := int16(math.Round(bullet.DestY))
				result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{
					BulletID: bulletID,
				})
				result.BulletHits = append(result.BulletHits, BulletHitEvent{
					AttackerID:       bullet.OwnerID,
					TargetID:         0,
					Template:         bullet.Template,
					TargetX:          endX,
					TargetY:          endY,
					HitX:             endX,
					HitY:             endY,
					SkipDirectDamage: true,
				})
				hitBullets = append(hitBullets, bulletID)
			} else if !bulletHitPlayer && !bullet.HomingDeadStop && (bullet.HitsWall || bullet.BlowOnEnd) {
				result.BlownBullets = append(result.BlownBullets, BlownBulletEvent{
					BulletID: bulletID,
				})
				hitBullets = append(hitBullets, bulletID)
			} else {
				expiredIDs = append(expiredIDs, bulletID)
			}
		}
	}

	// Remove hit bullets
	for _, id := range hitBullets {
		delete(bs.Bullets, id)
	}
	// Remove expired bullets
	for _, id := range expiredIDs {
		delete(bs.Bullets, id)
	}
	result.ExpiredIDs = expiredIDs

	// --- Check respawns ---
	spawnCfg := GetMapSpawnConfig(bs.MapID)
	for memberID, state := range bs.States {
		if !state.Alive && state.RespawnAt > 0 && now >= state.RespawnAt {
			state.HP = state.MaxHP
			state.Alive = true
			state.Generation++
			state.RespawnAt = 0
			if state.MPRecInterv > 0 {
				state.NextMPRegenAt = now + int64(state.MPRecInterv)
			}
			state.DamageImmuneUntil = now + 2000 // 2s respawn invulnerability (buff 1 = protect_time, free movement)
			// Respawn at the player's map.json base spawn point (fallback to static table only if unset)
			rptX, rptY := state.SpawnX, state.SpawnY
			if rptX == 0 && rptY == 0 {
				rpt := spawnCfg.Respawn(state.Camp, state.SpawnIndex)
				rptX, rptY = rpt.X, rpt.Y
				state.SpawnX = rptX
				state.SpawnY = rptY
			}
			// 1 = buff/protect_time (vòng bảo hộ khi hồi sinh, không khóa di chuyển như 50353)
			respawnProt := BuffEvent{
				TargetID:   memberID,
				TemplateID: 1,
				InstID:     uint32(10000) + memberID%1000,
				Stacks:     1,
				DurationMS: 2000,
			}
			bs.applyBuffLocked(respawnProt, memberID, now)
			result.Buffs = append(result.Buffs, respawnProt)
			// Skin collection 4-frame born buff 10200629 -> +100% move speed for 3s (10200625)
			for _, bb := range state.BornBuffs {
				if bb == 10200629 {
					spdBuff := BuffEvent{
						TargetID:   memberID,
						TemplateID: 10200625,
						InstID:     uint32(10200625) + memberID%100,
						Stacks:     1,
						DurationMS: 3000,
					}
					bs.applyBuffLocked(spdBuff, memberID, now)
					result.Buffs = append(result.Buffs, spdBuff)
					break
				}
			}
			result.HpChanges = append(result.HpChanges, HpChangeEvent{
				ObjID: memberID,
				HP:    state.HP,
			})
			result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{
				ObjID:    memberID,
				Delta:    state.MaxHP,
				CasterID: memberID,
			})
			if state.MaxMP > 0 {
				targetMP := state.MaxMP
				if StartsZeroMP(state.TankID) {
					targetMP = 0
				}
				if state.MP != targetMP {
					state.MP = targetMP
					result.MpChanges = append(result.MpChanges, MpChangeEvent{
						ObjID: memberID,
						MP:    state.MP,
					})
				}
			}
			result.Respawns = append(result.Respawns, RespawnEvent{
				CharID: memberID,
				X:      rptX,
				Y:      rptY,
			})
		}
	}

	// --- Occupy / capture flag tick (ModeType == 2) ---
	if len(bs.Flags) > 0 && !bs.Finished {
		bs.tickFlags(positions, now, &result)
	}

	// --- HP Repair Box (iType == 6) & Turret AI (iType == 4) ---
	if bs.NPCs != nil && !bs.Finished {
		bs.tickRepairBoxes(positions, now, &result)
		bs.tickTurrets(positions, now, &result)
	}

	// --- Map Drops / Air-Drops & Map Shield cleanup ---
	if !bs.Finished {
		for memberID, state := range bs.States {
			if state.MapShieldHits <= 0 && state.ActiveBuffs != nil {
				if _, has := state.ActiveBuffs[30101]; has {
					bs.removeDropBuffLocked(memberID, 30101, &result)
				}
			}
		}
		bs.tickDrops(positions, now, &result)
	}

	// --- Buff expiration tick ---
	if !bs.Finished {
		bs.tickBuffs(now, &result)
		bs.tickMovementMarks(positions, now, &result)
		bs.tickNightWingWounds(positions, now, &result)
	}
	bs.flushShieldMPRewardsLocked(&result)
	bs.wakeSleepOnTakeDamagesLocked(&result)

	return result
}

// tickMovementMarks tracks enemies marked with EffectType 200 / TypeParam 43 (Groot Space 416324).
// After 360px movement within 2000ms, deals 25% current HP true damage + applies silence (416351) and 100% slow (416352).
func (bs *BattleState) tickMovementMarks(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	for memberID, state := range bs.States {
		var markBuff ActiveBuff
		hasMark := false
		if state.Alive && state.ActiveBuffs != nil {
			for _, b := range state.ActiveBuffs {
				if (b.TemplateID == 416324 || b.TemplateID == 606324) && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
					markBuff = b
					hasMark = true
					break
				}
			}
		}
		if !hasMark {
			if bs.MovementMarks != nil {
				delete(bs.MovementMarks, memberID)
			}
			continue
		}
		pos := positions[memberID]
		if pos == nil {
			continue
		}
		if bs.MovementMarks == nil {
			bs.MovementMarks = make(map[uint32]*MovementMarkState)
		}
		mark := bs.MovementMarks[memberID]
		if mark == nil {
			bs.MovementMarks[memberID] = &MovementMarkState{
				OwnerID: markBuff.CasterID,
				LastX:   pos.X,
				LastY:   pos.Y,
			}
			continue
		}
		if mark.Done {
			continue
		}
		stepDist := math.Hypot(float64(pos.X-mark.LastX), float64(pos.Y-mark.LastY))
		mark.LastX, mark.LastY = pos.X, pos.Y
		if stepDist > 0 {
			mark.Steps = append(mark.Steps, MovementStep{AtMS: now, Dist: stepDist})
		}
		var kept []MovementStep
		var totalDist float64
		for _, s := range mark.Steps {
			if s.AtMS > now-2000 {
				kept = append(kept, s)
				totalDist += s.Dist
			}
		}
		mark.Steps = kept

		stage := int(totalDist / 90.0)
		if stage > 3 {
			stage = 3
		}
		if stage != mark.Stage {
			for _, tplID := range []uint32{416341, 416342, 416343} {
				if _, exists := state.ActiveBuffs[tplID]; exists {
					delete(state.ActiveBuffs, tplID)
					result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: memberID, InstID: tplID})
				}
			}
			if stage > 0 {
				bid := uint32(416340 + stage)
				if ok, instID, stacks := bs.applyBuffLocked(BuffEvent{TargetID: memberID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 2000}, mark.OwnerID, now); ok {
					result.Buffs = append(result.Buffs, BuffEvent{TargetID: memberID, CasterID: mark.OwnerID, TemplateID: bid, InstID: instID, Stacks: stacks, DurationMS: 2000})
				}
			}
			mark.Stage = stage
		}
		if totalDist >= 360.0 {
			mark.Done = true
			for _, bid := range []uint32{416351, 416352} {
				if ok, instID, stacks := bs.applyBuffLocked(BuffEvent{TargetID: memberID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 2000}, mark.OwnerID, now); ok {
					result.Buffs = append(result.Buffs, BuffEvent{TargetID: memberID, CasterID: mark.OwnerID, TemplateID: bid, InstID: instID, Stacks: stacks, DurationMS: 2000})
				}
			}
			raw := float64(state.HP) * 0.25
			dmg := int32(math.Round(raw))
			if dmg < 1 && state.HP > 0 {
				dmg = 1
			}
			dmg, immune := applyDefenseModifiers(state, dmg, now, "true")
			if !immune && dmg > 0 && bs.checkPreDamageBlockLocked(state, memberID, mark.OwnerID, false, false, "true", dmg, now, result) {
				immune = true
			}
			if !immune && dmg > 0 {
				if tryKiritoPreLethalRescueLocked(state, memberID, mark.OwnerID, "true", true, dmg, false, now, result) {
					continue
				}
				result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
					TargetID:   memberID,
					AttackerID: mark.OwnerID,
					Damage:     dmg,
					IsSkill:    true,
				})
				hpBefore := state.HP
				shieldAbsorbed, brokenIDs := absorbShieldLocked(state, memberID, &dmg, now, result)
				state.HP -= dmg
				if state.HP < 0 {
					state.HP = 0
				}
				hpLoss := hpBefore - state.HP
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].HPLoss = hpLoss
				}
				bs.recordAssistDamageLocked(memberID, mark.OwnerID, hpLoss, now)
				if atk, ok := bs.States[mark.OwnerID]; ok {
					atk.DamageOut += shieldAbsorbed + hpLoss
				}
				state.DamageIn += shieldAbsorbed + hpLoss
				result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
				if delta := state.HP - hpBefore; delta != 0 || shieldAbsorbed > 0 {
					if shieldAbsorbed > 0 && delta == 0 {
						delta = -shieldAbsorbed
					}
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: mark.OwnerID})
				}
				if shieldAbsorbed > 0 && state.Shield == 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].ShieldBroken = true
					}
				}
				if len(brokenIDs) > 0 {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].BrokenShieldIDs = append(result.TakeDamages[n-1].BrokenShieldIDs, brokenIDs...)
					}
				}
				if state.HP <= 0 {
					if checkDeathRescueExLocked(state, memberID, hpBefore, now, result) {
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].Rescued = true
						}
					} else {
						if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
							result.TakeDamages[n-1].Killed = true
						}
						bs.handlePlayerKillDeathLocked(memberID, mark.OwnerID, 416301, pos.X, pos.Y, now, false, result)
					}
				}
			}
		}
	}
}

// tickNightWingWounds deals 0.5 * Attack true damage per 100px of active movement on targets holding 390115.
func (bs *BattleState) tickNightWingWounds(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	for memberID, state := range bs.States {
		var woundBuff ActiveBuff
		hasWound := false
		if state.Alive && state.ActiveBuffs != nil {
			if b, ok := state.ActiveBuffs[390115]; ok && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
				woundBuff = b
				hasWound = true
			}
		}
		if !hasWound {
			if bs.NightWingWounds != nil {
				delete(bs.NightWingWounds, memberID)
			}
			continue
		}
		pos := positions[memberID]
		if pos == nil {
			continue
		}
		if bs.NightWingWounds == nil {
			bs.NightWingWounds = make(map[uint32]*NightWingWoundState)
		}
		w := bs.NightWingWounds[memberID]
		if w == nil || w.OwnerID != woundBuff.CasterID {
			bs.NightWingWounds[memberID] = &NightWingWoundState{
				OwnerID: woundBuff.CasterID,
				LastX:   pos.X,
				LastY:   pos.Y,
			}
			continue
		}
		stepDist := math.Hypot(float64(pos.X-w.LastX), float64(pos.Y-w.LastY))
		w.LastX, w.LastY = pos.X, pos.Y
		// Skip instantaneous large jumps/teleports (e.g. >150px in a single tick)
		if stepDist > 0 && stepDist <= 150 {
			w.DistAccum += stepDist
		}
		count := int(w.DistAccum / 100.0)
		if count <= 0 {
			continue
		}
		w.DistAccum -= float64(count) * 100.0
		atk := bs.getEffectivePhysAttackLocked(woundBuff.CasterID, now)
		if atk <= 0 {
			continue
		}
		for i := 0; i < count && state.Alive; i++ {
			dmg := int32(math.Round(atk * 0.5))
			if dmg < 1 {
				dmg = 1
			}
			dmg, immune := applyDefenseModifiers(state, dmg, now, "true")
			if immune || dmg <= 0 {
				continue
			}
			if tryKiritoPreLethalRescueLocked(state, memberID, woundBuff.CasterID, "true", true, dmg, true, now, result) {
				continue
			}
			result.TakeDamages = append(result.TakeDamages, TakeDamageEvent{
				TargetID:   memberID,
				AttackerID: woundBuff.CasterID,
				Damage:     dmg,
				School:     "true",
				IsSkill:    true,
			})
			hpBefore := state.HP
			shieldAbsorbed, brokenIDs := absorbShieldLocked(state, memberID, &dmg, now, result)
			state.HP -= dmg
			if state.HP < 0 {
				state.HP = 0
			}
			hpLoss := hpBefore - state.HP
			if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
				result.TakeDamages[n-1].HPLoss = hpLoss
			}
			bs.recordAssistDamageLocked(memberID, woundBuff.CasterID, hpLoss, now)
			if owner, ok := bs.States[woundBuff.CasterID]; ok {
				owner.DamageOut += shieldAbsorbed + hpLoss
			}
			state.DamageIn += shieldAbsorbed + hpLoss
			result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: memberID, HP: state.HP})
			if delta := state.HP - hpBefore; delta != 0 || shieldAbsorbed > 0 {
				if shieldAbsorbed > 0 && delta == 0 {
					delta = -shieldAbsorbed
				}
				result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: memberID, Delta: delta, CasterID: woundBuff.CasterID})
			}
			if shieldAbsorbed > 0 && state.Shield == 0 {
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].ShieldBroken = true
				}
			}
			if len(brokenIDs) > 0 {
				if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
					result.TakeDamages[n-1].BrokenShieldIDs = append(result.TakeDamages[n-1].BrokenShieldIDs, brokenIDs...)
				}
			}
			if state.HP <= 0 {
				if checkDeathRescueExLocked(state, memberID, hpBefore, now, result) {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].Rescued = true
					}
				} else {
					if n := len(result.TakeDamages); n > 0 && result.TakeDamages[n-1].TargetID == memberID {
						result.TakeDamages[n-1].Killed = true
					}
					bs.handlePlayerKillDeathLocked(memberID, woundBuff.CasterID, 390115, pos.X, pos.Y, now, false, result)
				}
			}
		}
	}
}

// calculatePhysicalRawDamageLocked computes physical skill damage for raw damage against target (with armor, pierce, buffs, and defense modifiers).
func calculatePhysicalRawDamageLocked(attacker, target *MemberState, raw float64, now int64) (int32, bool) {
	if target == nil || raw <= 0 {
		return 0, false
	}
	var targetArmor, hitPierce, armorReduction float64
	if cfg := target.tankConfig(); cfg != nil {
		targetArmor = cfg.Combat.Armor
	}
	if attacker != nil {
		if acfg := attacker.tankConfig(); acfg != nil {
			hitPierce = acfg.Combat.Pierce
		}
		hitPierce = (hitPierce+float64(attacker.BonusPierce))*(1+AttrBonusLocked(attacker, now, AttrAllPierce, AttrPhysPierce)) + AttrFlatBonusLocked(attacker, now, AttrAllPierce, AttrPhysPierce)
		armorReduction = math.Max(0, math.Min(1, AttrBonusLocked(attacker, now, AttrPhysArmorIgnorePct)))
	}
	defBonusPct := target.BonusPctArmor + AttrBonusLocked(target, now, AttrAllArmor, AttrPhysArmor)
	defBonusFlat := float64(target.BonusArmor) + AttrFlatBonusLocked(target, now, AttrAllArmor, AttrPhysArmor) + AttrLoanFlatBonusLocked(target, now, AttrAllArmor)
	reductions, incomingBonus := DamageModifiersLocked(target, false, now)

	dmg := int32(CalculateDamage(DamageParams{
		Raw:            raw,
		School:         "physical",
		Pierce:         hitPierce,
		TargetArmor:    targetArmor,
		DefBonusPct:    defBonusPct,
		DefBonusFlat:   defBonusFlat,
		ArmorReduction: armorReduction,
		IncomingBonus:  incomingBonus,
		Reductions:     reductions,
	}))
	if dmg < 1 {
		dmg = 1
	}
	return applyDefenseModifiers(target, dmg, now, "physical")
}

// attackerCritChanceLocked returns the attacker's effective basic-attack crit chance (0 base + crystal/buff bonuses, clamped [0, 1]).
func attackerCritChanceLocked(attacker *MemberState, now int64) float64 {
	if attacker == nil {
		return 0
	}
	chance := attacker.CritRateBonus + AttrBonusLocked(attacker, now, AttrCritChance)
	if chance < 0 {
		return 0
	}
	if chance > 1.0 {
		return 1.0
	}
	return chance
}

func consumeVolleyBudget(budget *VolleyBudget, targetID uint32, raw float64) float64 {
	if budget == nil {
		return raw
	}
	if budget.RepeatHitScale > 0 {
		if budget.HitCounts == nil {
			budget.HitCounts = make(map[uint32]int)
		}
		cnt := budget.HitCounts[targetID]
		if cnt > 0 {
			raw *= budget.RepeatHitScale
		}
		budget.HitCounts[targetID] = cnt + 1
	} else if budget.PerTargetDecay > 0 {
		if budget.HitCounts == nil {
			budget.HitCounts = make(map[uint32]int)
		}
		cnt := budget.HitCounts[targetID]
		if cnt > 0 {
			raw *= math.Pow(budget.PerTargetDecay, float64(cnt))
		}
		budget.HitCounts[targetID] = cnt + 1
	}
	if budget.MaxRaw <= 0 {
		return raw
	}
	if budget.Used == nil {
		budget.Used = make(map[uint32]float64)
	}
	rem := budget.MaxRaw - budget.Used[targetID]
	if rem <= 0 {
		return 0
	}
	if raw > rem {
		raw = rem
	}
	budget.Used[targetID] += raw
	return raw
}

func (bs *BattleState) resolveBulletAttackLocked(bullet *BulletFlight, now int64) (raw, pierce, critBonus, critDmgMod, penPct, armorReduction float64, inverseArmor bool) {
	raw = bullet.Power
	if raw <= 0 {
		raw = 50 // fallback minimum damage
	}
	pierce = bullet.Pierce
	if attacker, ok := bs.States[bullet.OwnerID]; ok {
		inverseArmor = (attacker.TankID == 10000078 && bullet.School == "physical") || (bullet.Basic && hasActiveBuffTemplateLocked(attacker, 379113, now))
		atkParam := AttrPhysAtk
		pierceParam := AttrPhysPierce
		flatBuildATK := float64(attacker.BonusATK)
		flatBuildPierce := float64(attacker.BonusPierce)
		if bullet.School == "energy" {
			atkParam = AttrEnergyAtk
			pierceParam = AttrEnergyPierce
			flatBuildATK = float64(attacker.BonusEnergyATK)
			flatBuildPierce = float64(attacker.BonusEnergyPierce)
		}
		if !bullet.RawFixed {
			raw = (raw+flatBuildATK)*(1+attacker.BonusPctATK+AttrBonusLocked(attacker, now, AttrAllAtk, atkParam)) + AttrFlatBonusLocked(attacker, now, AttrAllAtk, atkParam)
			if bullet.School != "energy" && bullet.School != "true" {
				raw += AttrLoanFlatBonusLocked(attacker, now, AttrAllAtk)
			}
			if raw < 0 {
				raw = 0
			}
		}
		pierce = (pierce+flatBuildPierce)*(1+AttrBonusLocked(attacker, now, AttrAllPierce, pierceParam)) + AttrFlatBonusLocked(attacker, now, AttrAllPierce, pierceParam)
		critBonus = attackerCritChanceLocked(attacker, now)
		critDmgMod = AttrBonusLocked(attacker, now, AttrCritDamage)
		penPct = math.Max(0, math.Min(1, AttrBonusLocked(attacker, now, AttrArmorPenPct)))
		if bullet.School != "energy" && bullet.School != "true" {
			armorReduction = math.Max(0, math.Min(1, AttrBonusLocked(attacker, now, AttrPhysArmorIgnorePct)))
		}
	}
	if bullet.IgnoreArmor {
		penPct = 1.0
	}
	return
}

func applyBulletTargetMarkMultLocked(buffs map[uint32]ActiveBuff, bullet *BulletFlight, raw float64, now int64) float64 {
	if len(buffs) == 0 || bullet == nil {
		return raw
	}
	if bullet.MarkBuff != 0 && bullet.MarkBonusMult > 0 {
		for _, ab := range buffs {
			if ab.TemplateID == bullet.MarkBuff && (!bullet.MarkRequireCaster || ab.CasterID == bullet.OwnerID) && (ab.ExpiresAt == 0 || now < ab.ExpiresAt) {
				raw *= bullet.MarkBonusMult
				break
			}
		}
	}
	if bullet.MarkStackBuff != 0 && bullet.MarkStackPerStack > 0 {
		if ab, ok := buffs[bullet.MarkStackBuff]; ok && ab.Stacks > 0 && (ab.ExpiresAt == 0 || now < ab.ExpiresAt) {
			raw *= 1.0 + float64(ab.Stacks)*bullet.MarkStackPerStack
		}
	}
	return raw
}

// calculateDamageEx computes damage from a bullet hit on a target, returning (damage, isCrit).
func (bs *BattleState) calculateDamageEx(bullet *BulletFlight, targetID uint32, now int64) (int32, bool) {
	raw, pierce, critBonus, critDmgMod, penetrationPct, armorReduction, inverseArmor := bs.resolveBulletAttackLocked(bullet, now)

	// Apply skill damage multiplier
	mult := bullet.DamageMult
	if mult <= 0 {
		mult = 1.0
	}
	raw *= mult
	if bullet.Budget != nil && bullet.Budget.PerBulletDecay > 0 && len(bullet.HitTargets) > 0 {
		raw *= math.Pow(bullet.Budget.PerBulletDecay, float64(len(bullet.HitTargets)))
	}
	raw = consumeVolleyBudget(bullet.Budget, targetID, raw)
	if bullet.Budget != nil && raw <= 0 {
		return 0, false
	}

	// Look up target's armor and active buff/debuff modifiers + build armor
	var targetArmor, defBonusPct, defBonusFlat, incomingBonus float64
	var reductions []float64
	if target, ok := bs.States[targetID]; ok {
		if bullet.LowHPThreshold > 0 && bullet.LowHPBonusMult > 0 && target.MaxHP > 0 && float64(target.HP) <= float64(target.MaxHP)*bullet.LowHPThreshold {
			raw *= bullet.LowHPBonusMult
		}
		raw = applyBulletTargetMarkMultLocked(target.ActiveBuffs, bullet, raw, now)
		armorParam := AttrPhysArmor
		if bullet.School == "energy" {
			armorParam = AttrEnergyArmor
		}
		if cfg := target.tankConfig(); cfg != nil {
			if bullet.School == "energy" {
				targetArmor = cfg.Combat.EnergyDef
			} else {
				targetArmor = cfg.Combat.Armor
			}
		}
		if bullet.School == "energy" {
			defBonusFlat += float64(target.BonusEnergyArmor)
		} else {
			defBonusFlat += float64(target.BonusArmor)
			if bullet.School != "true" {
				defBonusFlat += AttrLoanFlatBonusLocked(target, now, AttrAllArmor)
			}
		}
		defBonusPct = target.BonusPctArmor + AttrBonusLocked(target, now, AttrAllArmor, armorParam)
		defBonusFlat += AttrFlatBonusLocked(target, now, AttrAllArmor, armorParam)
		reductions, incomingBonus = DamageModifiersLocked(target, bullet.Basic, now)
	}
	if attacker, ok := bs.States[bullet.OwnerID]; ok {
		if atkRed := AttackerDamageReductionsLocked(attacker, targetID, now); len(atkRed) > 0 {
			reductions = append(reductions, atkRed...)
		}
	}

	critChance := critBonus
	if critChance < 0 {
		critChance = 0
	}
	if critChance > 1.0 {
		critChance = 1.0
	}
	isCrit := bullet.ForceCrit || (!bullet.Reflected && bullet.Basic && bullet.School != "true" && critChance > 0 && rand.Float64() < critChance)

	critMult := bullet.CritMultiplier
	if critMult <= 0 {
		critMult = DefaultCritMultiplier + critDmgMod
		if critMult < 1.0 {
			critMult = 1.0
		}
	}
	dmg := CalculateDamage(DamageParams{
		Raw:            raw,
		School:         bullet.School,
		Pierce:         pierce,
		PenetrationPct: penetrationPct,
		TargetArmor:    targetArmor,
		DefBonusPct:    defBonusPct,
		DefBonusFlat:   defBonusFlat,
		ArmorReduction: armorReduction,
		InverseArmor:   inverseArmor,
		IncomingBonus:  incomingBonus,
		Reductions:     reductions,
		Critical:       isCrit,
		CritMultiplier: critMult,
	})
	if dmg < 1 {
		dmg = 1
	}
	return int32(dmg), isCrit
}

// ApplyAreaHit evaluates an immediate cone, circle, or rectangle AOE hit against all enemy actors and NPCs.
// Returns a TickResult with HP/shield/delta/death events and the list of hit player IDs (for buff application).
func (bs *BattleState) determineWinner() uint8 {
	if bs.MapID == 70 && bs.NPCs != nil {
		p1 := bs.bombCartProgressLocked(1)
		p2 := bs.bombCartProgressLocked(2)
		if p1 > p2+1e-9 {
			return 1
		}
		if p2 > p1+1e-9 {
			return 2
		}
	} else if bs.ModeType == 1 && bs.NPCs != nil {
		var hpPct [3]float64
		for _, npc := range bs.NPCs {
			if npc.Type == 3 && (npc.Camp == 1 || npc.Camp == 2) && npc.MaxHP > 0 {
				hpPct[npc.Camp] = float64(npc.HP) / float64(npc.MaxHP)
			}
		}
		if hpPct[1] > hpPct[2] {
			return 1
		}
		if hpPct[2] > hpPct[1] {
			return 2
		}
	} else {
		s1, s2 := bs.Scores[1], bs.Scores[2]
		if s1 > s2 {
			return 1
		}
		if s2 > s1 {
			return 2
		}
	}

	// Tie: side with fewer deaths wins ("chá»n bÃªn tá»‰ sá»‘ Ã­t hÆ¡n tháº¯ng")
	var deaths [3]int32
	for _, state := range bs.States {
		if state.Camp == 1 || state.Camp == 2 {
			deaths[state.Camp] += state.Deaths
		}
	}
	if deaths[1] < deaths[2] {
		return 1
	}
	if deaths[2] < deaths[1] {
		return 2
	}

	// Still equal: random
	return uint8(1 + rand.Intn(2))
}

// GetMemberState returns a member's battle state (nil if not found).
func (bs *BattleState) GetMemberState(charID uint32) *MemberState {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.States[charID]
}

// IsAlive returns whether a member is alive.
func (bs *BattleState) IsAlive(charID uint32) bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s, ok := bs.States[charID]; ok {
		return s.Alive
	}
	return false
}

// GetMemberGen returns a member's respawn generation counter (0 if missing).
func (bs *BattleState) GetMemberGen(charID uint32) uint32 {
	if bs == nil {
		return 0
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if s, ok := bs.States[charID]; ok && s != nil {
		return s.Generation
	}
	return 0
}

// SnapBotNav snaps a member's BotNav position to an instant blink/teleport destination.
func (bs *BattleState) SnapBotNav(charID uint32, x, y int16, nowMS int64) {
	if bs == nil || charID == 0 {
		return
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if nav := bs.BotNav[charID]; nav != nil {
		nav.FloatX, nav.FloatY = float64(x), float64(y)
		nav.MotionStartX, nav.MotionStartY = x, y
		nav.MotionDestX, nav.MotionDestY = x, y
		nav.MotionStartAt = nowMS
		nav.MotionEndAt = nowMS
		nav.Moving = false
	}
}

// IsFinished returns whether the battle has ended.
func (bs *BattleState) IsFinished() bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.Finished
}

// GetWinner returns the winning camp (0=draw, 1, 2).
func (bs *BattleState) GetWinner() uint8 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.Winner
}

// GetScores returns the current kill scores.
func (bs *BattleState) GetScores() [3]int32 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return bs.Scores
}

// GetElapsedMS returns the elapsed time since battle start.
func (bs *BattleState) GetElapsedMS() int64 {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	now := time.Now().UnixMilli()
	elapsed := now - bs.StartTime
	if elapsed > bs.Duration {
		elapsed = bs.Duration
	}
	return elapsed
}

// MarkSettlementSent atomically marks settlement as sent. Returns true if this call changed it.
func (bs *BattleState) MarkSettlementSent() bool {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if bs.SettlementSent {
		return false
	}
	bs.SettlementSent = true
	return true
}

// HasLivingNPC reports whether npcID exists and is alive in bs.NPCs.
func (bs *BattleState) HasLivingNPC(npcID uint32) bool {
	if bs == nil || npcID == 0 {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	npc := bs.NPCs[npcID]
	return npc != nil && npc.Alive
}

// HasActiveBullets reports whether any bullet flight is currently active in bs.Bullets.
func (bs *BattleState) HasActiveBullets() bool {
	if bs == nil {
		return false
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()
	return len(bs.Bullets) > 0
}

// ClipBulletNPC clips a non-piercing bullet's visual endpoint to the earliest alive opposing/neutral MapNPC.
func (bs *BattleState) ClipBulletNPC(startX, startY, destX, destY int16, camp uint8) (int16, int16, bool) {
	return bs.ClipBulletNPCFiltered(startX, startY, destX, destY, camp, false)
}

// ClipBulletNPCFiltered clips a non-piercing bullet's visual endpoint, optionally skipping non-monster NPCs.
func (bs *BattleState) ClipBulletNPCFiltered(startX, startY, destX, destY int16, camp uint8, onlyMonsters bool) (int16, int16, bool) {
	return bs.ClipBulletNPCFilteredEx(startX, startY, destX, destY, camp, onlyMonsters, false)
}

func (bs *BattleState) allowsBulletNPCLocked(npc *MapNPC, onlyMonsters, onlySummons, skipStructures bool, skipTemplates []uint32) bool {
	return bs.allowsBulletNPCLockedEx(npc, onlyMonsters, onlySummons, skipStructures, false, skipTemplates)
}

func (bs *BattleState) allowsBulletNPCLockedEx(npc *MapNPC, onlyMonsters, onlySummons, skipStructures, onlyCombatTargets bool, skipTemplates []uint32) bool {
	if npc == nil || npc.MaxHP < 0 {
		return false
	}
	for _, stpl := range skipTemplates {
		if npc.Template == stpl {
			return false
		}
	}
	if onlyCombatTargets {
		return bs.isCombatTargetNPCLocked(npc) && !npc.DamageImmune && !npc.Untargetable
	}
	if onlySummons {
		return bs.isSummonedTankNPCLocked(npc) && !npc.DamageImmune && !npc.Untargetable
	}
	if onlyMonsters {
		return bs.isMonsterNPCLocked(npc) && !npc.DamageImmune && !npc.Untargetable
	}
	if skipStructures && bs.isStructureNPCLocked(npc) {
		return false
	}
	return true
}

// ClipBulletNPCFilteredEx clips a non-piercing bullet's visual endpoint, optionally skipping non-monster and structure NPCs.
func (bs *BattleState) ClipBulletNPCFilteredEx(startX, startY, destX, destY int16, camp uint8, onlyMonsters, skipStructures bool) (int16, int16, bool) {
	return bs.ClipBulletNPCFilter(startX, startY, destX, destY, camp, onlyMonsters, false, skipStructures)
}

// ClipBulletNPCFilter clips a non-piercing bullet's visual endpoint according to bullet NPC targeting filters.
func (bs *BattleState) ClipBulletNPCFilter(startX, startY, destX, destY int16, camp uint8, onlyMonsters, onlySummons, skipStructures bool) (int16, int16, bool) {
	return bs.ClipBulletNPCFilterEx(startX, startY, destX, destY, camp, onlyMonsters, onlySummons, skipStructures, false, nil)
}

// ClipBulletNPCFilterEx clips a non-piercing bullet's visual endpoint according to full bullet NPC targeting filters.
func (bs *BattleState) ClipBulletNPCFilterEx(startX, startY, destX, destY int16, camp uint8, onlyMonsters, onlySummons, skipStructures, onlyCombatTargets bool, skipTemplates []uint32) (int16, int16, bool) {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	if len(bs.NPCs) == 0 {
		return destX, destY, false
	}
	hits := CheckBulletNPCCollisionSegments(bs.NPCs, float64(startX), float64(startY), float64(destX), float64(destY), camp, nil)
	for _, h := range hits {
		if h.Frac > 1.0 {
			break
		}
		if !bs.allowsBulletNPCLockedEx(bs.NPCs[h.Res.NpcID], onlyMonsters, onlySummons, skipStructures, onlyCombatTargets, skipTemplates) {
			continue
		}
		cx := startX + int16(math.Round(float64(destX-startX)*h.Frac))
		cy := startY + int16(math.Round(float64(destY-startY)*h.Frac))
		return cx, cy, true
	}
	return destX, destY, false
}
