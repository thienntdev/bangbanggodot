package game

import (
	"math"
	"sort"
	"sync"
)

// VolleyBudget caps cumulative raw damage per target across a multi-projectile volley.
// SharedHits optionally ensures a target struck or blocked by one pellet is skipped by all remaining pellets.
type VolleyBudget struct {
	MaxRaw         float64
	Used           map[uint32]float64
	SharedHits     map[uint32]bool
	PerTargetDecay float64
	PerBulletDecay float64
	RepeatHitScale float64
	HitCounts      map[uint32]int
}

// FireEvent represents a single projectile emitted by an actor (m_fireVec in 1564).
type FireEvent struct {
	ShooterID            uint32 // optional visual shooter ID for 1561 (e.g. turret NPC); 0 = caster charID
	Template             uint32
	StartX               int16
	StartY               int16
	DestX                int16
	DestY                int16
	Speed                int16
	LifeMS               int64                               // optional fixed bullet lifetime ms (0 = compute from dist/speed)
	DamageMult           float64                             // damage multiplier (0 = use 1.0); skill bullets can be 1.5x, 2.0x, etc.
	RawOverride          float64                             // optional fixed raw damage (e.g. Panda Space reflect = 0.5 * attacker.Attack)
	School               string                              // "physical" or "energy" (empty = infer from EffectTemplate.HarmType)
	Reflected            bool                                // true = reflected damage (cannot trigger another reflect)
	Basic                bool                                // true = basic attack (eligible for crit)
	SkipMapAmmo          bool                                // true = extra shot spawned by map ammo 105/106; do not re-consume ammo
	ForceCrit            bool                                // true = guaranteed critical hit (e.g. Lu Bu enhanced basic after skill)
	CritMultiplier       float64                             // custom crit multiplier (0 = use default 2.0)
	Piercing             bool                                // true = bullet passes through enemies (hits all, not just first)
	PierceDecay          float64                             // if > 0 and Piercing, multiply DamageMult by PierceDecay after each hit (e.g. 0.5)
	ThroughWalls         bool                                // true = bullet ignores static map walls
	StopAtWalls          bool                                // true = piercing bullet stops at static map walls instead of passing through
	OnlyEnemyAndMonsters bool                                // true = bullet ignores non-monster NPCs (bases, turrets, obstacles, boxes, totems) and only hits enemy tanks & combat monsters
	OnlyEnemyAndSummons  bool                                // true = bullet ignores map props, structures, and monsters; only hits enemy tanks & tank-summoned NPCs (OwnerID != 0)
	OnlyCombatTargets    bool                                // true = bullet skips map props/crates/non-combat scenes while hitting opposing tanks, combat monsters, structures, and summoned entities
	SkipStructures       bool                                // true = bullet does not damage structures/turrets/bases
	SkipNPCs             bool                                // true = bullet ignores all NPCs and only hits opposing tanks
	SkipNPCTemplates     []uint32                            // optional NPC template IDs skipped by bullet collision (e.g. 20017, 20006, 329303)
	StructureDmgMult     float64                             // if > 0, multiply damage against structures/turrets/bases by this factor
	IgnoreArmor          bool                                // true = ignore target armor/defense (100% armor penetration)
	IgnoreActors         bool                                // true = bullet passes through tanks/NPCs until destination or wall (e.g. Groot E)
	SkipCollision        bool                                // true = visual/managed lifecycle bullet; skip bs.Bullets registration
	HitRadius            float64                             // optional custom contact radius (0 = default HitboxRadius)
	MinionDmgMult        float64                             // if > 0, multiply damage against minions (npc.Type == 6) by this factor
	TargetID             uint32                              // non-zero = homing missile tracking this target ID
	HomingInterceptable  bool                                // true = homing missile can be intercepted by other enemy actors (Thanh Giong Space)
	ReturnToCaster       bool                                // true = boomerang bullet steers toward OwnerID while piercing enemies
	BlockEndsBullet      bool                                // true = projectile block destroys bullet immediately (even if Piercing)
	SkipProjectileBlock  bool                                // true = projectile ignores Shield/Block walls on IgnoreActors flights (e.g. Doraemon R orb)
	KeepAliveFullLife    bool                                // true = even when dist==0, keep bullet active until LifeMS expires before OnEnd
	OnSpawned            func(bulletID uint32)               // optional callback invoked with the allocated bullet ID
	OnEnd                func(endX, endY int16) ActionResult // optional callback when bullet reaches natural end (not blocked)
	OnBlocked            func() ActionResult                 // optional callback when projectile block/absorb ends the bullet early
	Lifesteal            float64                             // per-skill lifesteal fraction added on top of build lifesteal (0 = none)
	MissingHPLifesteal   float64                             // optional missing-HP lifesteal added as MissingHPLifesteal*(1 - HP/MaxHP) while alive & matching generation
	AllyHealMult         float64                             // if > 0, heals living allies (excluding caster) along bullet path by Power * AllyHealMult (e.g. Noel E 2.25)
	NonTankLifestealHalf bool                                // if true, bullet hits on non-tank NPCs grant 0.5 * Lifesteal
	LowHPThreshold       float64                             // if > 0 and target.HP <= target.MaxHP*LowHPThreshold, multiply raw by LowHPBonusMult
	LowHPBonusMult       float64
	Budget               *VolleyBudget // optional shared per-target raw damage cap across a volley
	PreHitBuffs          []uint32      // buffs applied to hit target before death resolution (e.g. Zoro passive mark 351111..351113)
	PreMissingPct        float64       // if > 0, extra true damage = pre-hit target (MaxHP - HP) * PreMissingPct (scaled by StructureDmgMult)
	RawFixed             bool          // true = RawOverride is final effective raw attack (skip re-applying build/buff ATK in calculateDamageEx)
	SkipDirectDamage     bool          // true = detect impact + projectile block & emit BulletHits without applying direct bullet damage/debuffs
	EmitNPCBulletHit     bool          // true = also emit BulletHitEvent when hitting non-prop NPC targets
	MarkBuff             uint32        // if target has this active buff, multiply raw damage by MarkBonusMult
	MarkRequireCaster    bool          // if true, MarkBuff only matches buffs cast by bullet OwnerID
	MarkBonusMult        float64
	MarkStackBuff        uint32 // if target has this active buff, multiply raw damage by 1 + float64(Stacks)*MarkStackPerStack
	MarkStackPerStack    float64
	ConsumeMarkOnHit     bool    // if true, remove MarkBuff from target on hit & set TargetHasPassiveMark
	ExplodeOnExpire      bool    // if true, trigger OnBulletHit at DestX/DestY when bullet reaches max range without hitting
	BlowOnEnd            bool    // if true, emit m_blowUpVec (not m_overVec) when bullet reaches natural OnEnd
	ProximityScaleRef    float64 // if > 0 (e.g. 408 for Night Wing), multiplies damage by 1 + max(0, 1 - dist(caster, target)/ProximityScaleRef)
	ChainVisited         map[uint32]bool
	ChainHop             int
	SourceGen            uint32
}

// AreaHitEvent represents an immediate melee/cone/circle/beam AOE hit evaluated on the server.
type AreaHitEvent struct {
	Shape                    string // "circle", "cone", "rect"
	Template                 uint32 // skill/effect template ID for kill attribution
	StartX                   int16
	StartY                   int16
	DestX                    int16
	DestY                    int16
	Radius                   float64 // circle/cone radius or rect length
	MinRadius                float64 // if > 0 with TargetID == 0, skip targets within <= MinRadius of StartX/Y
	HalfWidth                float64 // rect half-width (e.g. 36 for 72px laser)
	AngleDeg                 float64 // cone full angle in degrees (e.g. 180)
	School                   string  // "physical" or "energy"
	TargetID                 uint32  // non-zero = hit only this specific target ID (e.g. Deadpool E2)
	ExcludeTargetID          uint32  // non-zero = skip this target ID (e.g. splash around primary bullet target)
	ExactCenter              bool    // true = measure distance directly to target/NPC center without hitbox pad (matches Python area=True)
	BlockedByDynamicWater    bool    // true = skip targets whose line from Start->pos intersects active DynamicWalls
	CountNPCHitsInCallback   bool    // true = include damaged NPCs in OnAreaHit hitCount
	TargetMissingPct         float64 // if > 0, raw damage = target missing HP * TargetMissingPct
	ExtraTrueMissingPct      float64 // if > 0, deals secondary true damage = pre-hit missing HP * ExtraTrueMissingPct
	ExtraTrueMaxHPPct        float64 // if > 0, deals secondary true damage = target MaxHP * ExtraTrueMaxHPPct
	ExtraTrueCurrentPct      float64 // if > 0, deals secondary true damage = target pre-hit HP * ExtraTrueCurrentPct
	ExtraTrueRaw             float64 // if > 0, deals secondary true damage = flat ExtraTrueRaw
	SplitByHitCount          bool    // if true, divide primary and ExtraTrueMissingPct damage by total matched targets
	TargetCurrentPct         float64 // if > 0, raw damage = target current HP * TargetCurrentPct
	TargetMaxHPPct           float64 // if > 0, raw damage = target MaxHP * TargetMaxHPPct
	AddTargetMaxHPPct        float64 // if > 0, adds target MaxHP * AddTargetMaxHPPct to raw damage before MarkBonusMult
	DamageMult               float64
	EdgeFalloff              float64  // if > 0 with Radius > 0, multiply raw by max(0, 1 - EdgeFalloff*dist/Radius)
	RawOverride              float64  // optional fixed raw damage (bypasses school attack stat & buff lookup)
	NoDamage                 bool     // true = utility/CC/mark only; deals 0 damage instead of defaulting to 1.0
	SkipStructures           bool     // true = do not damage structures/turrets/bases (e.g. Aquaman Space 385301)
	StructureDmgMult         float64  // if > 0, multiply damage against structures/turrets/bases by this factor (e.g. 0.5)
	IgnoreArmor              bool     // true = ignore target armor/defense (100% armor penetration)
	SkipNPCs                 bool     // if true, skip destructible NPCs/map props (bs.NPCs) and only hit tank actors
	MinionDmgMult            float64  // if > 0, multiply damage against minions (npc.Type == 6) by this factor (e.g. 1.5 for Chopper R)
	Basic                    bool     // true = eligible for crit
	ForceCrit                bool     // true = guaranteed critical hit (e.g. Wukong empowered sweep)
	CritMultiplier           float64  // optional crit multiplier override (0 = default 2.0)
	Lifesteal                float64  // fraction of damage healed to caster (e.g. 0.25)
	NPCLifesteal             bool     // if true, AOE hits on destructible NPCs/turrets/bases also grant full Lifesteal (Wukong 310121)
	NonTankLifestealHalf     bool     // if true, AOE hits on destructible NPCs grant 0.5 * Lifesteal (Panda Space)
	HealMissingPct           float64  // fraction of caster's missing HP healed per hit (e.g. 0.15 = 15%)
	HealPowerMult            float64  // heals caster by power * HealPowerMult per enemy that lost HP (e.g. 0.26 * EnergyAtk)
	AllyHealMult             float64  // heals living allies (including caster) in shape by power * AllyHealMult (e.g. 1.95 * EnergyAtk)
	SkipCasterHeal           bool     // true = AllyHealMult skips caster (e.g. Noel R cast before death/respawn)
	SkipCasterAllyBuffs      bool     // true = AllyBuffs skips caster (e.g. Kakashi Space Kamui stun)
	AllyHealMaxPct           float64  // heals living allies (including caster) in shape by MaxHP * AllyHealMaxPct (e.g. 0.10 for Sponge soap)
	AllyHealCasterMaxPct     float64  // heals living allies (including caster) in shape by caster's MaxHP * AllyHealCasterMaxPct (e.g. Hikari Space)
	AllyCleanse              bool     // cleanses CC debuffs from living allies (including caster) in shape (e.g. Hikari Space)
	AllyBuffs                []uint32 // buff template IDs applied to living allies (including caster) in shape
	StripEnemyDefenses       bool     // removes temporary defense / damage-reduction buffs from hit enemies
	StripUnstoppable         bool     // removes unstoppable / CC-immunity buffs (EffectType 54) from hit enemies
	RequireHPLossForCallback bool     // if true, hitPlayers/OnAreaHit only counts targets that actually lost HP
	OnHitBuffs               []uint32 // buff template IDs applied to each hit enemy
	MinSwapOffset            int32    // optional post-defense damage deduction from direct HP swap loss before shields/HP/vamp (Dracula Space)
	MarkBuff             uint32   // if target has this active buff, multiply raw damage by MarkBonusMult
	MarkRequireCaster    bool     // if true, MarkBuff only matches buffs cast by the AreaHit owner
	MarkBonusMult        float64
	MarkBonusPerStack    float64 // if > 0, multiply raw damage by 1 + MarkBonusPerStack*stacks
	MarkTrueMaxHPPct     float64 // if > 0 and target has MarkBuff, deals secondary true damage = target MaxHP * MarkTrueMaxHPPct when primary hit loses HP
	StunnedOrThrownMult  float64 // if > 0 and target has BuffEffectStun or StunnedOrThrownBuff, multiply raw damage by this factor
	StunnedOrThrownBuff  uint32  // optional thrown mark buff checked alongside BuffEffectStun for StunnedOrThrownMult
	LowHPThreshold       float64 // if > 0 and target.HP <= target.MaxHP*LowHPThreshold, multiply raw by LowHPBonusMult
	LowHPBonusMult       float64
	ExecuteMaxHPPct      float64 // if > 0 and target.HP <= target.MaxHP*ExecuteMaxHPPct, bypass shield/armor & execute target
	ExecuteTargetID      uint32  // optional: if non-zero, only this targetID can be executed by ExecuteMaxHPPct
	PushTargets          bool    // if true, non-CC-immune hit enemies are pushed/pulled to PushDest (or by PushDist along Start->Dest)
	PushDestX            int16
	PushDestY            int16
	PushDist             int16   // if > 0, push each target PushDist px from its own pos along Start->Dest (or radially when PushRadial is true)
	PushRadial           bool    // if true with PushDist > 0, push radially outward from StartX/Y through target pos
	PushMaxDist          int16   // if > 0, pull/push each target toward PushDest by at most PushMaxDist px
	PushStopDist         float64 // if > 0, stop pull/push at this distance from PushDest (e.g. Panda E 72px)
	PushSpeed            int16
	PushMoveType         uint8
	PushOverWalls        bool    // if true, uses ClearThrowLanding instead of ClipTankMotion so targets fly over thin walls/obstacles
	PushThrowMaxSpan     float64 // max contiguous solid wall span (px) crossed when PushOverWalls is true (0 -> DefaultMaxThrowWallSpan)
	PushUseThrowPacket   bool    // if true, emit 1578 NotifyObjThrow parabolic arc packet alongside motion sync
	PushThrowDurationMS  uint32  // explicit throw duration (ms) for 1578 and motion interpolation when > 0
	PushThrowType        uint8   // m_bType for 1578 NotifyObjThrow (0=keep facing, 1=face travel direction)
	WallSlamMissingPct       float64                                 // if > 0 and PushTargets is clipped by a wall, deals this fraction of target's missing HP
	WallSlamBuff             uint32                                  // optional buff applied when target slams into a wall (e.g. stun)
	PushBuff                 uint32                                  // optional buff applied ONLY when PushTargets actually pushes (!CCImmune)
	WallSlamDelayed          bool                                    // if true, wall slam damage+buff trigger after target slides to wall (Python saitama_wall)
	OnAreaHit                func(hitCount int) ActionResult         // optional callback invoked with number of hit players
	OnAreaHitHPLoss          func(hpLossCount int) ActionResult      // optional callback invoked with number of enemy players that lost HP
	ConditionalBuffs         []BuffEvent                             // buffs applied per hit target (supports RequireBuff)
	RemoveOnHitBuffs         []uint32                                // optional buff template IDs to remove from hit enemy targets
	HitSet                   map[uint32]bool                         // optional shared per-cast hit deduplication across segments
	PreHitBuffs              []uint32                                // buffs applied to hit target before death resolution (e.g. Zoro mark)
	Periodic                 bool                                    // true = periodic DoT (does not trigger/consume direct-hit wards)
	RequireTargetBuff        uint32                                  // optional buff template ID that TargetID must carry to take this hit
	RequireTargetBuffCaster  uint32                                  // optional caster ID filter for RequireTargetBuff
	TauntMonstersMS          int64                                   // if > 0, hit combat monsters walk toward & attack caster for this duration
	OnAreaHitTargets         func(hitTargets []uint32) ActionResult  // optional callback invoked with struck enemy player IDs
	OnAreaHitMonsters        func(hitMonsters []uint32) ActionResult // optional callback invoked with struck non-structure monster NPC IDs
	OnTargetHitResult        func(outcomes []AreaTargetOutcome) ActionResult
}

// SkillEvent represents a cast/melee/AOE skill visual (m_skillVec in 1564).
type SkillEvent struct {
	Template uint32
	TargetID uint32
	StartX   int16
	StartY   int16
	DestX    int16
	DestY    int16
	Ready    uint8
}

// MoveEvent represents a forced movement / dash / stop (m_moveVec in 1564 or 1578 throw arc).
type MoveEvent struct {
	TargetID        uint32 // 0 = self (caster)
	FromX           int16
	FromY           int16
	DestX           int16
	DestY           int16
	Speed           int16
	MoveType        uint8 // 1=knockback/push, 3=dash/recoil, 4=airborne throw, 5=stop/cast
	UseThrowPacket  bool
	ThrowDurationMS uint32
	ThrowType       uint8
	SendStop        bool // also broadcast 1554 NotifyStopMove alongside 1564 stop move
}

// CooldownEvent triggers a skill cooldown timer on client (msg 1572).
type CooldownEvent struct {
	SlotNo        uint8
	SkillID       uint32
	CooldownMS    uint32
	ExactCooldown bool   // true = skip CDR% scaling (used for cooldown/charge updates)
	ClearCooldown bool   // true = clear existing slot cooldown even when HasCount is true (e.g. 0->1 charge recovery)
	ServerOnly    bool   // true = update server cooldown map without broadcasting msg 1572
	HasCount      bool   // true when carrying explicit charge count (iCount)
	Count         int8   // remaining charge count when HasCount is true
	NextChargeMS  uint64 // unix ms when next charge restores (0 if full)
}

// BuffEvent adds (1558) or removes (1559) a buff on an actor.
type BuffEvent struct {
	Remove             bool
	TargetID           uint32
	CasterID           uint32 // optional explicit caster ID for TickResult skin translation
	TemplateID         uint32
	InstID             uint32
	Stacks             uint8
	DurationMS         uint32
	RequireBuff        uint32              // if non-zero, only apply when TargetID currently has this active buff
	AllowNPCTarget     bool                // if true, also apply/stack buff metadata on living MapNPC targets when no MemberState matches
	PreAreaHit         bool                // if true, apply/remove before res.AreaHits execute in dispatchActionResult (e.g. Scorpion Space consume)
	OnApplied          func(ver uint64)    // optional synchronous callback invoked with target's new BuffVersion when applied
	OnRejected         func() ActionResult // optional synchronous callback invoked when ApplyBuff rejects a non-removal BuffEvent
	CustomFlatBonus    float64             // optional runtime flat stat modifier override for ValType == 3 loan buffs (Dracula R 332413..332416)
	HasCustomFlatBonus bool
}

// SlotSwapEvent replaces a skill slot's active template on client (msg 1579).
type SlotSwapEvent struct {
	SlotNo             uint8
	SkillID            uint32
	CooldownMS         uint32
	PreserveCooldown   bool // if true and CooldownMS == 0, keep existing slot cooldown instead of clearing it
	KeepServerCooldown bool // if true and CooldownMS == 0, keep server-side cooldown intact while client shows 0
	HasCount           bool
	Count              int8
	NextChargeMS       uint64
}

// ObjectEvent adds (1556) or removes (via expired_bullets in 1564) a scene object.
// Python: add_object(template, position) → (ident, (1556, body))
// Object IDs use (kind<<26)|serial; kind=4 or 5 for scene objects.
type ObjectEvent struct {
	Remove             bool   // true = remove (send via 1564 expired_bullets or m_delVec)
	Blow               bool   // true with Remove = emit 1564 m_blowUpVec instead of m_overVec
	DestroyOnExpire    bool   // true = remove via 1564 m_delVec to play SceneItem remove FX
	SkipAutoRemove     bool   // true = skip handler LifeMS timer; OnTick handles removal/expiry explicitly
	AllowWhenOwnerDead bool   // true = allow RegisterNPC spawn even if OwnerID died after projectile/timer launch (e.g. NoelBox)
	ObjectKind         uint8  // 0 = auto-resolve (4=SceneItem, 5=AINpc), 4 = SceneItem, 5 = AINpc
	ObjectID           uint32 // optional spawned object ID for explicit early removal
	Template           uint32 // m_tplId (e.g., 310302, 310304, 310305 for Wukong space)
	PosX               int16
	PosY               int16
	Camp               uint8
	OwnerID            uint32
	LifeMS             int                // auto-remove after this many ms (0 = no auto-remove)
	RegisterNPC        bool               // true = also register destructible MapNPC (Type 5) in BattleState
	SpawnHP            int32              // initial HP when RegisterNPC is true
	SpawnMaxHP         int32              // max HP when RegisterNPC is true
	SpawnArmor         int32              // physical armor when RegisterNPC is true
	SpawnEnergyArmor   int32              // energy armor when RegisterNPC is true
	IncomingDmgMult    float64            // optional incoming damage multiplier when RegisterNPC is true (e.g. 2.0 for Kurumi clone 370404)
	SpawnDecayPct      float64            // optional HP decay fraction per second for summoned NPCs (e.g. 0.02 for Hulu turret 20017)
	SpawnPvpKind       string             // optional PvpKind override when RegisterNPC is true (default "shadow")
	InitBuffs          []uint32           // optional initial buffs attached visually to spawned objectID (e.g. 311421 radar ring)
	ShouldSpawn        func() bool        // optional late guard evaluated right before spawning / registering
	OnSpawned          func(objID uint32) // optional callback invoked with the allocated scene object ID
}

// ShieldEvent adds shield HP to a target actor (fixed Amount or fraction MaxHPPct of MaxHP).
// When TemplateID > 0, it registers an independent buff-linked shield bucket sorted by expiry.
type ShieldEvent struct {
	TargetID    uint32
	CasterID    uint32
	Amount      int32
	MaxHPPct    float64
	TemplateID  uint32
	DurationMS  uint32
	StepHP      int32
	MaxRewards  int32
	ConvertToHP bool // if true, converts up to Amount/MaxHPPct from TemplateID shield bucket into HP heal
	DecayOnly   bool // if true, subtracts up to Amount from TemplateID shield bucket without touching HP
}

// HealEvent heals a specific target actor (by fixed Amount and/or MaxHPPct of target MaxHP).
type HealEvent struct {
	TargetID uint32
	Amount   int32
	MaxHPPct float64
}

// SetHPEvent sets a specific target actor's HP directly (clamped [1, MaxHP], e.g. Time Goddess Space rewind).
type SetHPEvent struct {
	TargetID uint32
	HP       int32
}

// TargetImmuneEvent grants temporary damage immunity (in ms) to a specific target actor (e.g. Doraemon R portal exit).
type TargetImmuneEvent struct {
	TargetID   uint32
	DurationMS int64
}

// CooldownPctEvent scales a slot's remaining cooldown by Factor (e.g. 0.75 = -25% remaining CD),
// subtracts flat ReduceMS milliseconds when ReduceMS > 0, or subtracts TotalReducePct of the effective total cooldown.
type CooldownPctEvent struct {
	SlotNo         uint8
	SkillID        uint32
	Factor         float64
	ReduceMS       uint32
	TotalReducePct float64
	ServerOnly     bool // update server cooldown map without broadcasting msg 1572 (e.g. while slot shows E2 swap)
}

// SkillStopEvent cancels a held skill visual effect on the client (msg 1583).
type SkillStopEvent struct {
	CasterID uint32
	SkillID  uint32
}

// AbsorbWaveEvent registers a moving projectile-absorbing wave on BattleState (e.g. Aquaman E 385201).
type AbsorbWaveEvent struct {
	Camp        uint8
	StartX      int16
	StartY      int16
	DestX       int16
	DestY       int16
	Radius      float64
	DurationMS  int64
	RequireBuff uint32 // optional buff ID that must remain active on caster (e.g. 385202)
}

// DashImpactEvent registers a real-time dash collision check on BattleState (e.g. Saitama E 377201).
type DashImpactEvent struct {
	Camp            uint8
	StartX          int16
	StartY          int16
	DestX           int16
	DestY           int16
	Radius          float64
	DurationMS      int64
	RequireBuff     uint32
	IncludeMonsters bool // if true, also stop & collide on living combat monsters / summoned tank NPCs
	SkipOnMiss      bool // if true, do not invoke OnImpact at DestX/DestY when dash finishes with no collision
	OnImpact        func(impactX, impactY, stopX, stopY int16) ActionResult
	OnImpactTarget  func(targetID uint32, impactX, impactY, stopX, stopY int16) ActionResult
}

// DelayedContext passes live battle/arena state evaluated when a DelayedAction executes.
type DelayedContext struct {
	PosX          int16
	PosY          int16
	SolidWalls    []WallRect
	BulletWalls   []WallRect
	DashWalls     []WallRect
	DynamicWater  []WallRect
	Bounds        ArenaBounds
	Controlled       bool
	Stunned          bool // true if actor currently has stun (30) or charm (62)
	SelfExiled       bool // true if actor currently has EffectType 56 exile (e.g. 357402)
	Silenced         bool // true if actor is silenced or skill-banned (31/35/66)
	CDRPct           float64
	Actors           []ActorPosSnapshot
	NPCs             []ActorPosSnapshot
	IsTargetAlive    func(targetID uint32) bool
	IsTargetInStasis func(targetID uint32) bool
	TargetGen        func(targetID uint32) uint32
	CanCastSlot      func(slotNo uint8) bool
	HasBuffFrom      func(targetID, buffTpl, casterID uint32) bool
	BuffVersion      func(targetID, buffTpl uint32) uint64
	HasNamedShield   func(buffTpl uint32) bool
	MP               int32
	HasMP            bool
	HP               int32
	MaxHP            int32
	PhysAttack       float64
	EnergyAttack     float64
}

// DelayedAction schedules a follow-up ActionResult after DelayMS milliseconds (e.g., windup -> hit).
type DelayedAction struct {
	DelayMS     int
	RunEvenDead bool // if true, delayed handler still runs even if caster died (e.g., carried target cleanup/wall slam)
	Run         func() ActionResult
	RunEx       func(live *DelayedContext) ActionResult
}

// TargetMPEvent applies an MP change to a specific actor (e.g. Naruto basic hit MP drain).
type TargetMPEvent struct {
	TargetID uint32
	Delta    int32
}

// EraseProjectileEvent removes enemy projectiles inside a circle or strip (e.g. Daredevil Space/R).
type EraseProjectileEvent struct {
	Shape     string // "circle" or "strip"
	Camp      uint8
	StartX    int16
	StartY    int16
	DestX     int16
	DestY     int16
	Radius    float64
	HalfWidth float64
}

// ActionResult bundles all scene/protocol outputs produced by a combat hook.
type ActionResult struct {
	Fires                     []FireEvent
	AreaHits                  []AreaHitEvent
	Skills                    []SkillEvent
	Moves                     []MoveEvent
	Cooldowns                 []CooldownEvent
	Buffs                     []BuffEvent
	SlotSwaps                 []SlotSwapEvent
	Objects                   []ObjectEvent
	Delayed                   []DelayedAction
	ImmuneMS                  int64                  // grants damage immunity for this duration
	DamageReducePct           float64                // grants % damage reduction (0.0-1.0) for DamageReduceMS
	DamageReduceMS            int64                  // duration of DamageReducePct
	ClearDamageReduce         bool                   // clears active damage reduction immediately
	Shields                   []ShieldEvent          // adds shield HP to targets
	CooldownPcts              []CooldownPctEvent     // scales remaining slot cooldowns
	MPGain                    int32                  // MP to gain (e.g. 20 for Lu Bu R hit)
	BypassCooldown            bool                   // if true, this skill bypasses server-side slot cooldown check
	BypassMPCost              bool                   // if true, this skill bypasses MP cost
	HealSelfMaxPct            float64                // heals caster by fraction of MaxHP (e.g. 0.25 = 25%)
	HealSelfMissingPct        float64                // heals caster by fraction of missing HP (e.g. 0.05 = 5%)
	HealSelfFlat              int32                  // heals caster by flat raw HP amount (through ApplyHealLocked)
	Heals                     []HealEvent            // heals specific target actors (allies or self)
	TargetSetHPs              []SetHPEvent           // sets specific target actors' HP directly (clamped [1, MaxHP])
	SetSelfHP                 int32                  // if > 0, sets caster HP directly (clamped [1, MaxHP], e.g. Son Tinh form restore)
	CleanseCC                 bool                   // removes harmful CC debuffs from caster
	CleanseTargetIDs          []uint32               // removes harmful CC debuffs from specific targets (e.g. Athena E ally cleanse)
	ClearImmune               bool                   // clears DamageImmuneUntil immediately
	SkillStops                []SkillStopEvent       // cancel held skill visual effects (msg 1583)
	TargetMPs                 []TargetMPEvent        // MP delta applied to specific other actors (e.g. Naruto MP drain)
	AbsorbWaves               []AbsorbWaveEvent      // moving projectile-absorbing waves (e.g. Aquaman E)
	DashImpacts               []DashImpactEvent      // real-time dash collision checks (e.g. Saitama E)
	EraseProjectiles          []EraseProjectileEvent // removes enemy projectiles in area (e.g. Daredevil Space/R)
	TargetImmunes             []TargetImmuneEvent    // grants damage immunity to specific targets (e.g. Doraemon R portal exit)
	FreezeCooldownTargetIDs   []uint32               // freezes target skill cooldowns & charge timers during NoelBox captivity
	UnfreezeCooldownTargetIDs []uint32               // restores frozen skill cooldowns & charge timers upon NoelBox release
	PrivateFrames             []uint16               // raw empty-body message IDs sent privately to actor (e.g. 1590 reflection aim request)
	ExpiredBullets            []uint32               // bullet IDs to expire via msg 1564 m_overVec (e.g. beam cleanup)
}

// HasEffects returns true if the ActionResult contains any combat, visual, state, or delayed effect.
func (r ActionResult) HasEffects() bool {
	return len(r.Fires) > 0 ||
		len(r.AreaHits) > 0 ||
		len(r.Skills) > 0 ||
		len(r.Moves) > 0 ||
		len(r.Cooldowns) > 0 ||
		len(r.Buffs) > 0 ||
		len(r.SlotSwaps) > 0 ||
		len(r.Objects) > 0 ||
		len(r.Delayed) > 0 ||
		len(r.AbsorbWaves) > 0 ||
		len(r.DashImpacts) > 0 ||
		r.ImmuneMS > 0 ||
		r.ClearImmune ||
		r.DamageReduceMS > 0 ||
		r.ClearDamageReduce ||
		len(r.Shields) > 0 ||
		len(r.Heals) > 0 ||
		len(r.TargetSetHPs) > 0 ||
		len(r.CooldownPcts) > 0 ||
		r.MPGain != 0 ||
		r.HealSelfMaxPct > 0 ||
		r.HealSelfMissingPct > 0 ||
		r.HealSelfFlat > 0 ||
		r.SetSelfHP > 0 ||
		r.CleanseCC ||
		len(r.CleanseTargetIDs) > 0 ||
		len(r.SkillStops) > 0 ||
		len(r.TargetMPs) > 0 ||
		len(r.EraseProjectiles) > 0 ||
		len(r.TargetImmunes) > 0 ||
		len(r.FreezeCooldownTargetIDs) > 0 ||
		len(r.UnfreezeCooldownTargetIDs) > 0 ||
		len(r.PrivateFrames) > 0 ||
		len(r.ExpiredBullets) > 0
}

// ActorPosSnapshot captures a lightweight snapshot of a living/dead actor in the arena.
type ActorPosSnapshot struct {
	ID             uint32
	TankID         uint32
	Camp           uint8
	X              int16
	Y              int16
	HP             int32
	MaxHP          int32
	Alive          bool
	Airborne       bool
	Untargetable   bool
	CCImmune       bool
	InStasis       bool
	PhysAttack     float64
	PhysArmor      float64
	IsStructure    bool    // true for turrets/bases/props/repair boxes/totems; false for tanks and monsters/creeps
	IsCombatTarget bool    // true for combat monsters, structures/turrets/bases, and summoned entities (excludes non-combat map objects)
	MoveBlocked    bool    // true when CC (stun/root/charm/stasis) prevents NPC movement
	AttackBlocked  bool    // true when CC (stun/charm/ban-actions/stasis) prevents NPC attacks
	SpeedScale     float64 // multiplicative movement speed scale (<=0 when unpopulated means 1.0 unless MoveBlocked)
}

// ActorContext provides an actor's current state and config when executing combat hooks.
type ActorContext struct {
	RoomID               uint32
	ActorID              uint32
	TankID               uint32
	Camp                 uint8
	PosX                 int16
	PosY                 int16
	TargetX              int16
	TargetY              int16
	HitX                 int16 // exact projectile impact point when triggered via OnBulletHit
	HitY                 int16
	Config               *TankConfig
	Walls                []WallRect
	SolidWalls           []WallRect // solid map walls (-1) only — excludes water & destructible props
	BulletWalls          []WallRect // solid walls + alive static NPC structures + dynamic water walls (excludes static -2 water)
	DashWalls            []WallRect // MoveWalls + alive static NPC structures + dynamic water walls (for body clipping)
	DynamicWater     []WallRect // active dynamic water walls only (stops leaps/dashes before crossing, matching Python water_rects)
	Bounds           ArenaBounds
	HP                   int32                                            // optional live HP (for %MaxHP passive triggers)
	MaxHP                int32                                            // optional live MaxHP (for %MaxHP passive triggers)
	MP                   int32                                            // optional live MP
	HasMP                bool                                             // true when MP is populated from BattleState
	DamageSchool         string                                           // optional damage school in OnTakeDamage ("physical", "energy", "true")
	DamageReflected      bool                                             // true if incoming hit in OnTakeDamage was reflected
	AttackerAttack       float64                                          // optional attacker physical Attack snapshot for OnTakeDamage reflect
	NonTankTarget        bool                                             // true if OnBulletHit target is a non-tank NPC/creep
	NonTankMonster       bool                                             // true if NonTankTarget is a combat monster/creep/boss (isMonsterNPCLocked)
	ShieldBlocked        bool                                             // true if OnBulletHit dealt 0 HP loss (100% absorbed by shield)
	ShieldBroken         bool                                             // true if this hit broke the target's shield in BattleState
	BrokenShieldIDs      []uint32                                         // independent shield template IDs broken on this hit
	Rescued              bool                                             // true if lethal damage was just prevented by BuffEffectRescue (58)
	Killed               bool                                             // true if this hit reduced target HP to 0 without rescue
	HPLoss               int32                                            // actual post-shield HP lost on this hit (when HasHPLoss is true)
	TargetPreHP          int32                                            // pre-hit HP of OnBulletHit target when populated by BattleState
	HasHPLoss            bool                                             // true when HPLoss was populated by the battle engine
	Controlled           bool                                             // true if actor currently has Stun (30), Silence (31), BanSkills (35), or non-self-partial BanActions (66)
	Stunned              bool                                             // true if actor currently has Stun (30) or Charm (62) interrupting channels
	SelfExiled           bool                                             // true if actor currently has EffectType 56 exile (e.g. 357402)
	Silenced             bool                                             // true if actor currently has Silence (31), BanSkills (35), or BanActions (66)
	IsBot                bool                                             // true when this actor is a bot
	TargetBuffChecked    bool                                             // true when BattleState checked passive mark on BulletHit target
	TargetHasPassiveMark bool                                             // true when BulletHit target actively carried caster's passive mark
	VictimBuffChecked    bool                                             // true when BattleState checked passive mark on DeathEvent victim
	VictimHasPassiveMark bool                                             // true when DeathEvent victim actively carried caster's passive mark
	SlotOnCD             bool                                             // true if the requested slot is currently on cooldown in BattleState
	IsBorrowed           bool                                             // true when executed inside Kakashi E copy
	AttackerDead         bool                                             // true if attacker/actor is dead in BattleState (e.g. OnBulletHit after DoT death)
	CDRPct               float64                                          // optional effective cooldown reduction fraction [0, 1]
	FireIntervalMS       uint32                                           // optional effective basic-attack interval (ms) after attack-speed modifiers
	PhysAttack           float64                                          // optional live physical attack (with build/buffs; falls back to Config.Combat.Attack)
	EnergyAttack         float64                                          // optional live energy attack (with build/buffs; falls back to Config.Combat.EnergyAtk)
	PhysArmor            float64                                          // optional live physical armor (with build/buffs; falls back to Config.Combat.Armor)
	EnergyArmor          float64                                          // optional live energy armor (with build/buffs; falls back to Config.Combat.EnergyDef)
	PreviewBuffDuration  func(targetID, templateID, baseMS uint32) uint32 // optional CC-adjusted buff duration preview from BattleState
	HasBuffFrom          func(targetID, buffTpl, casterID uint32) bool    // optional live buff lookup from BattleState
	BuffVersion          func(targetID, buffTpl uint32) uint64            // optional buff version counter from BattleState
	IsTargetAlive        func(targetID uint32) bool                       // optional live alive check in BattleState
	IsTargetInStasis     func(targetID uint32) bool                       // optional live stasis/exile check in BattleState
	TargetGen            func(targetID uint32) uint32                     // optional target generation counter in BattleState
	CanCastSlot          func(slotNo uint8) bool                          // optional slot usability check in BattleState
	Actors               []ActorPosSnapshot                               // optional snapshot of arena actors for turret/aura queries
	NPCs                 []ActorPosSnapshot                               // optional snapshot of destructible/combat NPCs
	ChainVisited         map[uint32]bool
	ChainHop             int
	SourceGen            uint32
	RoundReset           bool
}

// NearestEnemy returns the closest living enemy actor within maxRange (<=0 means unlimited) from (fromX, fromY).
func (c *ActorContext) NearestEnemy(fromX, fromY int16, maxRange float64) (uint32, int16, int16, bool) {
	if c == nil || len(c.Actors) == 0 {
		return 0, 0, 0, false
	}
	bestDist := math.MaxFloat64
	if maxRange > 0 {
		bestDist = maxRange
	}
	var bestID uint32
	var bx, by int16
	found := false
	for _, a := range c.Actors {
		if !a.Alive || a.Untargetable || a.ID == c.ActorID || a.Camp == c.Camp {
			continue
		}
		d := math.Hypot(float64(a.X-fromX), float64(a.Y-fromY))
		if d <= bestDist && (!found || d < bestDist || (d == bestDist && a.ID < bestID)) {
			bestDist = d
			bestID = a.ID
			bx, by = a.X, a.Y
			found = true
		}
	}
	return bestID, bx, by, found
}

// HasBrokenShield reports whether a specific named shield template ID broke on this hit.
func (c *ActorContext) HasBrokenShield(templateID uint32) bool {
	if c == nil {
		return false
	}
	for _, id := range c.BrokenShieldIDs {
		if id == templateID {
			return true
		}
	}
	return false
}

// SpawnResultBehavior is an optional extension of ActorBehavior for behaviors that emit
// initial buffs, shields, or stack cooldowns on battle start and respawn.
type SpawnResultBehavior interface {
	OnSpawnResult(ctx *ActorContext) ActionResult
}

// AssistBehavior is an optional extension of ActorBehavior notified when an enemy player
// dies with this actor in AssistIDs (non-NPC victim within AssistWindowMS).
type AssistBehavior interface {
	OnAssist(ctx *ActorContext, victimID uint32) ActionResult
}

// ControlBehavior is an optional extension of ActorBehavior notified when an enemy applies
// a harmful control effect onto this actor (e.g. Na Tra passive 356103 Hồng Liên Hóa Sinh).
type ControlBehavior interface {
	OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult
}

// TargetDeathBehavior is an optional extension of ActorBehavior notified when another
// tank member in the arena dies (matching Python Actor.on_target_death).
type TargetDeathBehavior interface {
	OnTargetDeath(ctx *ActorContext, victimID uint32) ActionResult
}

// ArenaBounds defines playable arena boundaries for tank movement and skill clamping.
type ArenaBounds struct {
	Left   int16
	Top    int16
	Right  int16
	Bottom int16
}

// ActorBehavior defines lifecycle and combat hooks for any battle entity (Tank, Mob, Boss).
// Custom implementations should embed DefaultBehavior so they only override what they need.
type ActorBehavior interface {
	OnSpawn(ctx *ActorContext)
	OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult
	OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult
	OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult
	OnKill(ctx *ActorContext, victimID uint32) ActionResult
	OnTick(ctx *ActorContext, nowMs int64) ActionResult
}

// AimUpdatable is an optional interface for behaviors whose active channel
// can be re-aimed mid-cast (e.g., Zhao Yun R 342401).
type AimUpdatable interface {
	UpdateChannelAim(destX, destY int16) bool
}

// CursorAimUpdatable is an optional interface for behaviors whose active channel
// tracks cursor updates (C514 RequestCacheSkillDestPos) without blocking normal WASD movement (e.g., Medusa Space 333301).
type CursorAimUpdatable interface {
	UpdateCursorAim(destX, destY int16)
}

// ProjectileBlockBehavior is an optional interface notified when a projectile is blocked by this actor
// (e.g., Zoro R 351401 requesting S1590 reflection aim or bot auto-counter).
type ProjectileBlockBehavior interface {
	OnProjectileBlocked(ctx *ActorContext, attackerID uint32, alreadyReflected bool) ActionResult
}

// ReflectReplyBehavior is an optional interface handling client C510 reflection aim replies.
type ReflectReplyBehavior interface {
	OnReflectReply(ctx *ActorContext, destX, destY int16) ActionResult
}

// MoveLockable is an optional interface for behaviors that lock tank movement
// on the server during a stationary windup or channel.
type MoveLockable interface {
	IsMoveLocked(nowMS int64) bool
}

// MoveCancelBehavior is an optional interface notified when an accepted player MoveRequest occurs.
type MoveCancelBehavior interface {
	OnPlayerMove(ctx *ActorContext, dir uint8, x, y int16) ActionResult
}

// DeadTickBehavior is an optional interface for behaviors with active lingering effects
// (e.g., ground zones) that must continue calling OnTick while the caster is dead.
type DeadTickBehavior interface {
	HasDeadTickWork(nowMS int64) bool
}

// AllyTakeDamageBehavior is an optional interface notified whenever a living combatant
// takes damage (used e.g. by Baymax passive 347101 immediate <=30% life scan).
type AllyTakeDamageBehavior interface {
	OnAllyTakeDamage(ctx *ActorContext, victimID uint32, victimCamp uint8, damage int32, killed bool) ActionResult
}

// CooldownFreezeBehavior is an optional interface for behaviors holding custom cooldowns
// or skill stack recharge timers that must freeze across NoelBox (329303) captivity.
type CooldownFreezeBehavior interface {
	SnapshotCooldowns(nowMS int64) interface{}
	RestoreCooldowns(snap interface{}, nowMS int64) []CooldownEvent
}

// BehaviorFactory creates a fresh per-match instance of an ActorBehavior.
type BehaviorFactory func() ActorBehavior

var (
	behaviorMu    sync.RWMutex
	tankBehaviors = make(map[uint32]BehaviorFactory)
	npcBehaviors  = make(map[uint32]BehaviorFactory) // Ready for Boss & Mob templates
)

// RegisterTankBehavior registers a custom behavior factory for a TankID (typically called in init()).
func RegisterTankBehavior(tankID uint32, factory BehaviorFactory) {
	behaviorMu.Lock()
	defer behaviorMu.Unlock()
	tankBehaviors[tankID] = factory
}

// RegisterNPCBehavior registers a custom behavior factory for a Mob or Boss template ID.
func RegisterNPCBehavior(npcTemplateID uint32, factory BehaviorFactory) {
	behaviorMu.Lock()
	defer behaviorMu.Unlock()
	npcBehaviors[npcTemplateID] = factory
}

// NewTankBehavior returns a fresh ActorBehavior for tankID, or DefaultBehavior if none is registered.
func NewTankBehavior(tankID uint32) ActorBehavior {
	behaviorMu.RLock()
	factory, ok := tankBehaviors[tankID]
	behaviorMu.RUnlock()
	if ok && factory != nil {
		return factory()
	}
	return &DefaultBehavior{}
}

// NewNPCBehavior returns a fresh ActorBehavior for a Mob/Boss template ID.
func NewNPCBehavior(npcTemplateID uint32) ActorBehavior {
	behaviorMu.RLock()
	factory, ok := npcBehaviors[npcTemplateID]
	behaviorMu.RUnlock()
	if ok && factory != nil {
		return factory()
	}
	return &DefaultBehavior{}
}

// DefaultBehavior implements standard ranged projectile (slot 0) and skill cast (slot 1..3).
type DefaultBehavior struct{}

func (b *DefaultBehavior) OnSpawn(ctx *ActorContext) {}

func (b *DefaultBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.Config == nil {
		return ActionResult{}
	}
	template, speed := ctx.Config.SkillForSlot(slotNo)
	if slotNo == 0 {
		if ctx.Config.NormalBullet.Range > 0 {
			destX, destY = ProjectDest(ctx.PosX, ctx.PosY, destX, destY, ctx.Config.NormalBullet.Range)
		}
		dmgMult := GetEffectAddVal(template, 1.0)
		fireCD := uint32(ctx.Config.FireRateMS)
		if fireCD == 0 {
			fireCD = 500
		}
		return ActionResult{
			Fires: []FireEvent{
				{
					Template:   template,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      destX,
					DestY:      destY,
					Speed:      speed,
					DamageMult: dmgMult,
				},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 0, SkillID: template, CooldownMS: fireCD},
			},
		}
	}

	idx := int(slotNo - 1)
	if slotNo == 3 || slotNo == 10 {
		idx = 3
	}
	var cd uint32 = 5000
	// Fallback multipliers only when EffectTemplate has no fAddVal for this skill ID
	defaultMults := [4]float64{1.5, 2.5, 1.0, 2.0}
	var dmgMult float64
	if idx >= 0 && idx < 4 {
		dmgMult = GetEffectAddVal(template, defaultMults[idx])
		if r := int16(ctx.Config.Skills[idx].Range); r > 0 {
			destX, destY = ClampDest(ctx.PosX, ctx.PosY, destX, destY, r)
		}
		if ctx.Config.Skills[idx].CooldownMS > 0 {
			cd = ctx.Config.Skills[idx].CooldownMS
		}
		if ctx.Config.Skills[idx].DamageMult > 0 {
			dmgMult = ctx.Config.Skills[idx].DamageMult
		}
	} else {
		dmgMult = GetEffectAddVal(template, 1.5)
	}
	// Use SkillEvent for visual cast + FireEvent for the projectile (with damage multiplier)
	return ActionResult{
		Skills: []SkillEvent{
			{
				Template: template,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			},
		},
		Fires: []FireEvent{
			{
				Template:   template,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      destX,
				DestY:      destY,
				Speed:      speed,
				DamageMult: dmgMult,
			},
		},
		Cooldowns: []CooldownEvent{
			{SlotNo: slotNo, SkillID: template, CooldownMS: cd},
		},
	}
}

func (b *DefaultBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	return ActionResult{}
}

func (b *DefaultBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	return ActionResult{}
}

func (b *DefaultBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	return ActionResult{}
}

func (b *DefaultBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	return ActionResult{}
}

// ProjectDest projects (destX, destY) along the aim ray from (startX, startY) to exact distance targetRange.
// Used for standard straight-line projectiles (matching BangBang_Offline TankActions.shoot).
func ProjectDest(startX, startY, destX, destY, targetRange int16) (int16, int16) {
	if targetRange == 0 {
		return destX, destY
	}
	dx := float64(destX - startX)
	dy := float64(destY - startY)
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return startX + targetRange, startY
	}
	scale := float64(targetRange) / dist
	return startX + int16(math.Round(dx*scale)), startY + int16(math.Round(dy*scale))
}

// ClampDest clamps (destX, destY) to at most maxRange distance from (startX, startY).
func ClampDest(startX, startY, destX, destY, maxRange int16) (int16, int16) {
	if maxRange <= 0 {
		return destX, destY
	}
	dx := float64(destX - startX)
	dy := float64(destY - startY)
	dist := math.Hypot(dx, dy)
	if dist <= float64(maxRange) {
		return destX, destY
	}
	if dist == 0 {
		return startX + maxRange, startY
	}
	scale := float64(maxRange) / dist
	return startX + int16(math.Round(dx*scale)), startY + int16(math.Round(dy*scale))
}

// ClampToArena keeps coordinates inside safe playable arena bounds.
// Uses dynamic bounds from map data (matches Python clamp_tank_position).
func ClampToArena(x, y int16, b ArenaBounds) (int16, int16) {
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return x, y
	}
	if x < b.Left {
		x = b.Left
	} else if x > b.Right {
		x = b.Right
	}
	if y < b.Top {
		y = b.Top
	} else if y > b.Bottom {
		y = b.Bottom
	}
	return x, y
}

// Aimed computes the destination point along the ray from (startX, startY) towards (destX, destY).
// If fixed is true, the travel distance is exactly distance (like dash/fixed-range skills).
// If fixed is false, the travel distance is min(actualDistance, distance) (like blink skills).
// Matches Python melee_common.aimed.
func Aimed(startX, startY, destX, destY int16, distance int16, fixed bool) (int16, int16) {
	dx := float64(destX - startX)
	dy := float64(destY - startY)
	length := math.Hypot(dx, dy)
	if length == 0 {
		return startX, startY
	}
	var frac float64
	if fixed {
		frac = float64(distance) / length
	} else {
		frac = math.Min(1.0, float64(distance)/length)
	}
	return startX + int16(math.Round(dx*frac)), startY + int16(math.Round(dy*frac))
}

const TankMoveHalf = 36.0

// RectContactSingle computes the swept collision fraction t in [0, 1] of a moving point (x1,y1)->(x2,y2)
// against an axis-aligned rectangle padded by padding on all sides.
// Matches Python combat_geometry.rect_contact.
func RectContactSingle(w WallRect, x1, y1, x2, y2, padding float64) (bool, float64) {
	dx := x2 - x1
	dy := y2 - y1
	low, high := 0.0, 1.0

	pLeft := w.Left - padding
	pRight := w.Right + padding
	pTop := w.Top - padding
	pBottom := w.Bottom + padding

	if dx == 0 {
		if x1 < pLeft || x1 > pRight {
			return false, 1.0
		}
	} else {
		t1 := (pLeft - x1) / dx
		t2 := (pRight - x1) / dx
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > low {
			low = t1
		}
		if t2 < high {
			high = t2
		}
		if low > high {
			return false, 1.0
		}
	}

	if dy == 0 {
		if y1 < pTop || y1 > pBottom {
			return false, 1.0
		}
	} else {
		t1 := (pTop - y1) / dy
		t2 := (pBottom - y1) / dy
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > low {
			low = t1
		}
		if t2 < high {
			high = t2
		}
		if low > high {
			return false, 1.0
		}
	}

	return true, low
}

// ClipTankMotion clips movement from (startX,startY) to (destX,destY) at the nearest wall/water boundary
// so pushed/pulled tanks stop right before walls instead of passing through them.
func ClipTankMotion(walls []WallRect, startX, startY, destX, destY int16, bounds ArenaBounds) (int16, int16) {
	destX, destY = ClampToArena(destX, destY, bounds)
	if len(walls) == 0 || (startX == destX && startY == destY) {
		return destX, destY
	}
	sX, sY := float64(startX), float64(startY)
	dX, dY := float64(destX)-sX, float64(destY)-sY
	pad := TankMoveHalf - 0.001
	bestT := 1.0
	for _, w := range walls {
		left, right := w.Left-pad, w.Right+pad
		top, bottom := w.Top-pad, w.Bottom+pad
		tMin, tMax := 0.0, 1.0
		if math.Abs(dX) < 1e-9 {
			if sX < left || sX > right {
				continue
			}
		} else {
			t1 := (left - sX) / dX
			t2 := (right - sX) / dX
			if t1 > t2 {
				t1, t2 = t2, t1
			}
			if t1 > tMin {
				tMin = t1
			}
			if t2 < tMax {
				tMax = t2
			}
			if tMin > tMax {
				continue
			}
		}
		if math.Abs(dY) < 1e-9 {
			if sY < top || sY > bottom {
				continue
			}
		} else {
			t1 := (top - sY) / dY
			t2 := (bottom - sY) / dY
			if t1 > t2 {
				t1, t2 = t2, t1
			}
			if t1 > tMin {
				tMin = t1
			}
			if t2 < tMax {
				tMax = t2
			}
			if tMin > tMax {
				continue
			}
		}
		if tMin >= 0 && tMin < bestT {
			bestT = tMin
		}
	}
	if bestT < 1.0 {
		t := math.Max(0, bestT-1e-3)
		return int16(math.Round(sX + dX*t)), int16(math.Round(sY + dY*t))
	}
	return destX, destY
}

func clipRayToArena(startX, startY, destX, destY int16, b ArenaBounds) (int16, int16) {
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return destX, destY
	}
	sx, sy := ClampToArena(startX, startY, b)
	dx, dy := float64(destX-sx), float64(destY-sy)
	frac := 1.0
	if dx > 0 && float64(destX) > float64(b.Right) {
		if f := float64(b.Right-sx) / dx; f < frac {
			frac = f
		}
	} else if dx < 0 && float64(destX) < float64(b.Left) {
		if f := float64(b.Left-sx) / dx; f < frac {
			frac = f
		}
	}
	if dy > 0 && float64(destY) > float64(b.Bottom) {
		if f := float64(b.Bottom-sy) / dy; f < frac {
			frac = f
		}
	} else if dy < 0 && float64(destY) < float64(b.Top) {
		if f := float64(b.Top-sy) / dy; f < frac {
			frac = f
		}
	}
	if frac < 0 {
		frac = 0
	}
	rx := int16(math.Round(float64(sx) + dx*frac))
	ry := int16(math.Round(float64(sy) + dy*frac))
	return ClampToArena(rx, ry, b)
}

func inBoundsForTank(x, y int16, b ArenaBounds) bool {
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return true
	}
	return x >= b.Left && x <= b.Right && y >= b.Top && y <= b.Bottom
}

func filterLocalTankWalls(walls []WallRect, x1, y1, x2, y2 int16) []WallRect {
	minX := math.Min(float64(x1), float64(x2)) - 72
	maxX := math.Max(float64(x1), float64(x2)) + 72
	minY := math.Min(float64(y1), float64(y2)) - 72
	maxY := math.Max(float64(y1), float64(y2)) + 72
	var out []WallRect
	for _, w := range walls {
		if w.Right < minX || w.Left > maxX || w.Bottom < minY || w.Top > maxY {
			continue
		}
		out = append(out, w)
	}
	return out
}

func tankBodyClear(walls []WallRect, x, y int16, b ArenaBounds) bool {
	if !inBoundsForTank(x, y, b) {
		return false
	}
	px, py := float64(x), float64(y)
	const pad = TankMoveHalf - 0.001
	for _, w := range walls {
		if px >= w.Left-pad && px <= w.Right+pad && py >= w.Top-pad && py <= w.Bottom+pad {
			return false
		}
	}
	return true
}

func tankStepClear(walls []WallRect, x1, y1, x2, y2 int16, b ArenaBounds) bool {
	if !tankBodyClear(walls, x2, y2, b) {
		return false
	}
	const pad = TankMoveHalf - 0.001
	fx1, fy1, fx2, fy2 := float64(x1), float64(y1), float64(x2), float64(y2)
	for _, w := range walls {
		if hit, _ := RectContactSingle(w, fx1, fy1, fx2, fy2, pad); hit {
			return false
		}
	}
	return true
}

func hasWalkableExit(localWalls []WallRect, x, y int16, b ArenaBounds) bool {
	if !tankBodyClear(localWalls, x, y, b) {
		return false
	}
	for dx := int16(-1); dx <= 1; dx++ {
		for dy := int16(-1); dy <= 1; dy++ {
			if dx == 0 && dy == 0 {
				continue
			}
			if tankStepClear(localWalls, x, y, x+24*dx, y+24*dy, b) {
				return true
			}
		}
	}
	return false
}

// ensureMobileTankLanding mirrors Python battle_map.BattleMap._mobile_tank_landing:
// rejects isolated pockets with no 24px exit and backtracks along start->dest to the nearest mobile spot.
func ensureMobileTankLanding(walls []WallRect, startX, startY, landX, landY int16, bounds ArenaBounds) (int16, int16) {
	localWalls := filterLocalTankWalls(walls, startX, startY, landX, landY)
	if hasWalkableExit(localWalls, landX, landY, bounds) {
		return landX, landY
	}
	sx, sy := ClampToArena(startX, startY, bounds)
	adx := int(math.Abs(float64(landX - sx)))
	ady := int(math.Abs(float64(landY - sy)))
	steps := adx
	if ady > steps {
		steps = ady
	}
	if steps < 1 {
		return landX, landY
	}
	prevX, prevY := landX, landY
	for i := steps - 1; i >= 0; i-- {
		t := float64(i) / float64(steps)
		px := int16(math.Round(float64(sx) + float64(landX-sx)*t))
		py := int16(math.Round(float64(sy) + float64(landY-sy)*t))
		if px == prevX && py == prevY {
			continue
		}
		prevX, prevY = px, py
		if hasWalkableExit(localWalls, px, py, bounds) {
			return px, py
		}
	}
	return landX, landY
}

// ClearTankLanding calculates the legal landing position for dashes and blinks (e.g. Wukong E, Space, Gundam R recoil).
// Matches Python combat_geometry.clear_tank_landing & battle_map.py (_mobile_tank_landing).
// Tanks CAN cross inner walls, provided their 72px body (36px half-width) can legally land on open ground with a walkable exit.
// If the destination overlaps a wall or is trapped in a sealed pocket, it backtracks along the ray to the nearest valid spot.
func ClearTankLanding(walls []WallRect, startX, startY, destX, destY int16, bounds ArenaBounds) (int16, int16) {
	destX, destY = clipRayToArena(startX, startY, destX, destY, bounds)
	curX := float64(destX)
	curY := float64(destY)
	sX := float64(startX)
	sY := float64(startY)

	if len(walls) == 0 {
		return destX, destY
	}

	maxIter := len(walls) + 2
	if maxIter < 256 {
		maxIter = 256
	}
	if maxIter > 2048 {
		maxIter = 2048
	}

	for iter := 0; iter < maxIter; iter++ {
		var blocked []WallRect
		for _, w := range walls {
			pLeft := w.Left - (TankMoveHalf - 0.001)
			pRight := w.Right + (TankMoveHalf - 0.001)
			pTop := w.Top - (TankMoveHalf - 0.001)
			pBottom := w.Bottom + (TankMoveHalf - 0.001)
			if curX >= pLeft && curX <= pRight && curY >= pTop && curY <= pBottom {
				blocked = append(blocked, w)
			}
		}

		if len(blocked) == 0 {
			landX, landY := int16(math.Round(curX)), int16(math.Round(curY))
			return ensureMobileTankLanding(walls, startX, startY, landX, landY, bounds)
		}

		minFrac := 2.0
		hitAny := false
		for _, w := range blocked {
			hit, frac := RectContactSingle(w, sX, sY, curX, curY, TankMoveHalf)
			if hit && frac >= 0 {
				hitAny = true
				if frac < minFrac {
					minFrac = frac
				}
			}
		}

		if !hitAny || minFrac <= 0 {
			return ensureMobileTankLanding(walls, startX, startY, startX, startY, bounds)
		}

		edgeX := sX + (curX-sX)*minFrac
		edgeY := sY + (curY-sY)*minFrac
		nextX, nextY := edgeX, edgeY

		if curX > sX {
			nextX = math.Floor(edgeX)
		} else if curX < sX {
			nextX = math.Ceil(edgeX)
		} else {
			nextX = math.Round(edgeX)
		}

		if curY > sY {
			nextY = math.Floor(edgeY)
		} else if curY < sY {
			nextY = math.Ceil(edgeY)
		} else {
			nextY = math.Round(edgeY)
		}
		if nextX == curX && nextY == curY {
			return ensureMobileTankLanding(walls, startX, startY, startX, startY, bounds)
		}
		curX, curY = nextX, nextY
	}

	return ensureMobileTankLanding(walls, startX, startY, startX, startY, bounds)
}

// ClearTankLeapLanding matches Python battle_runtime.clip_motion:
// active dynamic water walls (e.g. Thuy Tinh 353201) stop the leap before crossing,
// then ClearTankLanding guarantees clear, mobile ground across walls and static obstacles.
func ClearTankLeapLanding(walls, dynamicWater []WallRect, startX, startY, destX, destY int16, bounds ArenaBounds) (int16, int16) {
	if len(dynamicWater) > 0 {
		destX, destY = ClipTankMotion(dynamicWater, startX, startY, destX, destY, bounds)
	}
	return ClearTankLanding(walls, startX, startY, destX, destY, bounds)
}

// DefaultMaxThrowWallSpan is the max contiguous solid wall span (px) an airborne throw can cross.
// Thicker solid walls (border walls / thick mountain blocks) stop the throw in front of the wall.
const DefaultMaxThrowWallSpan = 180.0

func segmentRectInterval(w WallRect, x1, y1, x2, y2 float64) (bool, float64, float64) {
	dx := x2 - x1
	dy := y2 - y1
	low, high := 0.0, 1.0
	if math.Abs(dx) < 1e-9 {
		if x1 < w.Left || x1 > w.Right {
			return false, 0, 0
		}
	} else {
		t1 := (w.Left - x1) / dx
		t2 := (w.Right - x1) / dx
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > low {
			low = t1
		}
		if t2 < high {
			high = t2
		}
		if low > high {
			return false, 0, 0
		}
	}
	if math.Abs(dy) < 1e-9 {
		if y1 < w.Top || y1 > w.Bottom {
			return false, 0, 0
		}
	} else {
		t1 := (w.Top - y1) / dy
		t2 := (w.Bottom - y1) / dy
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > low {
			low = t1
		}
		if t2 < high {
			high = t2
		}
		if low > high {
			return false, 0, 0
		}
	}
	return true, low, high
}

// ClearThrowLanding resolves landing coordinates for airborne throws (e.g. Superman Space 328301):
// - Flies OVER obstacles/props/water and thin interior walls (contiguous solid span <= maxWallSpan).
// - Stops IN FRONT OF thick solid walls (span > maxWallSpan), walls where the landing point lands inside,
//   or arena boundaries, returning hitWall=true for wall-slam detection.
func ClearThrowLanding(solidWalls, landWalls []WallRect, startX, startY, destX, destY int16, bounds ArenaBounds, maxWallSpan float64) (int16, int16, bool) {
	if maxWallSpan <= 0 {
		maxWallSpan = DefaultMaxThrowWallSpan
	}
	clippedX, clippedY := clipRayToArena(startX, startY, destX, destY, bounds)
	hasBounds := bounds.Right > bounds.Left && bounds.Bottom > bounds.Top
	hitBoundary := clippedX != destX || clippedY != destY ||
		(hasBounds && ((clippedX == bounds.Left && destX < startX) ||
			(clippedX == bounds.Right && destX > startX) ||
			(clippedY == bounds.Top && destY < startY) ||
			(clippedY == bounds.Bottom && destY > startY)))

	curX, curY := clippedX, clippedY
	hitThick := false
	sX, sY := float64(startX), float64(startY)
	eX, eY := float64(curX), float64(curY)
	segLen := math.Hypot(eX-sX, eY-sY)
	if len(solidWalls) > 0 && segLen > 0 {
		type wallSpan struct {
			t0, t1 float64
			wall   WallRect
		}
		var spans []wallSpan
		for _, w := range solidWalls {
			if hit, t0, t1 := segmentRectInterval(w, sX, sY, eX, eY); hit && t1 > t0 {
				spans = append(spans, wallSpan{t0: t0, t1: t1, wall: w})
			}
		}
		if len(spans) > 0 {
			sort.Slice(spans, func(i, j int) bool {
				if spans[i].t0 != spans[j].t0 {
					return spans[i].t0 < spans[j].t0
				}
				return spans[i].t1 < spans[j].t1
			})
			gapTol := 4.0 / segLen
			var thickWalls []WallRect
			clusterStart := 0
			cT0, cT1 := spans[0].t0, spans[0].t1
			flushCluster := func(endIdx int) {
				if (cT1-cT0)*segLen > maxWallSpan {
					for k := clusterStart; k < endIdx; k++ {
						thickWalls = append(thickWalls, spans[k].wall)
					}
				}
			}
			for i := 1; i < len(spans); i++ {
				if spans[i].t0 <= cT1+gapTol {
					if spans[i].t1 > cT1 {
						cT1 = spans[i].t1
					}
				} else {
					flushCluster(i)
					clusterStart = i
					cT0, cT1 = spans[i].t0, spans[i].t1
				}
			}
			flushCluster(len(spans))
			if len(thickWalls) > 0 {
				tx, ty := ClipTankMotion(thickWalls, startX, startY, curX, curY, bounds)
				if tx != curX || ty != curY {
					curX, curY = tx, ty
					hitThick = true
				}
			}
		}
	}

	hitSolidLand := false
	if len(solidWalls) > 0 {
		sx, sy := ClearTankLanding(solidWalls, startX, startY, curX, curY, bounds)
		if sx != curX || sy != curY {
			hitSolidLand = true
		}
	}
	if len(landWalls) == 0 {
		landWalls = solidWalls
	}
	finalX, finalY := ClearTankLanding(landWalls, startX, startY, curX, curY, bounds)
	return finalX, finalY, hitBoundary || hitThick || hitSolidLand
}

// chargedDamageMult computes linear damage scaling from baseMult (at lockoutMS)
// up to baseMult*xDame (at maxChargeMS).
func chargedDamageMult(elapsedMS, lockoutMS, maxChargeMS int64, baseMult, xDame float64) float64 {
	if xDame <= 1.0 || maxChargeMS <= lockoutMS || elapsedMS <= lockoutMS {
		return baseMult
	}
	if elapsedMS >= maxChargeMS {
		return baseMult * xDame
	}
	progress := float64(elapsedMS-lockoutMS) / float64(maxChargeMS-lockoutMS)
	return baseMult * (1.0 + (xDame-1.0)*progress)
}

// BasicFireCooldownMS returns the effective basic attack interval (ms),
// preferring BattleState's precomputed FireIntervalMS with GamePace fallback.
func BasicFireCooldownMS(ctx *ActorContext) uint32 {
	if ctx != nil {
		if ctx.FireIntervalMS > 0 {
			return ctx.FireIntervalMS
		}
		if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			return GetGamePace().ScaleFireRateMS(uint32(ctx.Config.FireRateMS))
		}
	}
	return GetGamePace().ScaleFireRateMS(500)
}

// ScaleCooldownMS applies CDR percentage matching dispatch cooldown scaling.
func ScaleCooldownMS(baseMS uint32, cdrPct float64) uint32 {
	if baseMS == 0 || cdrPct <= 0 {
		return baseMS
	}
	factor := 1.0 - cdrPct
	if factor < 0 {
		factor = 0
	}
	scaled := uint32(float64(baseMS) * factor)
	if scaled < 500 {
		scaled = 500
	}
	return scaled
}
