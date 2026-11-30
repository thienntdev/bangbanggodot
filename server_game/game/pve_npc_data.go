package game

// ============================================================================
// PvE NPC Data Tables — XML-Derived Stat System
//
// Replaces hardcoded NPC stats with the Python 3-table XML architecture:
//   AINpcTemplate_table.xml → template definitions
//   AINpcArmsTemplate_table.xml → weapon/visual config + stat coefficients
//   AINpcLevelTemplate_table.xml → base stats by (role × quality)
//
// Stat formula:
//   FinalStat = LevelTable[field] × ArmsCoef × profileMult × enemyMult
//
// Balance config (from pve_balance_config.json):
//   hp_multiplier = 2.0
//   attack_multiplier = 1.0
//   armor_multiplier = 1.0
//   penetration_multiplier = 1.0
//   enemy_hp_multiplier = 1.5
//   enemy_damage_multiplier = 1.2
// ============================================================================

import "math"

// --- Balance Constants (from pve_balance_config.json) ---

const (
	PveHPMultiplier     = 2.0 // profile hp_multiplier
	PveAttackMultiplier = 1.0 // profile attack_multiplier
	PveArmorMultiplier  = 1.0 // profile armor_multiplier
	PvePenMultiplier    = 1.0 // profile penetration_multiplier

	PveEnemyHPMultiplier  = 1.5 // extra HP multiplier for hostile mobs
	PveEnemyDmgMultiplier = 1.2 // extra outgoing damage multiplier for hostile mobs
)

// --- NPC Role ---

// NPCRole maps to the nLevelId role for stat lookup.
type NPCRole uint8

const (
	NPCRoleInfantry  NPCRole = 1 // Basic foot soldier
	NPCRoleTank      NPCRole = 2 // Heavy armored unit
	NPCRoleBoss      NPCRole = 3 // Boss / heavy elite
	NPCRoleMiniBoss  NPCRole = 4 // Mini-boss
	NPCRoleSuperBoss NPCRole = 5 // Super boss (Ch9 Eye/Maze)
)

// --- NPC Level Stats Table ---
// From AINpcLevelTemplate_table.xml: 5 roles × quality levels
// Key: (role, quality) → base stats before coefficients

// NPCLevelStats holds base stats for one (role, quality) entry.
type NPCLevelStats struct {
	HP      int32   // iHp base
	BdAtk   int32   // iBdAtk (physical attack)
	EgAtk   int32   // iEgAtk (energy attack)
	BdArmor int32   // iBdArmor (physical defense)
	EgArmor int32   // iEgArmor (energy defense)
	BdCtsis int32   // iBdCtsis (physical penetration)
	EgCtsis int32   // iEgCtsis (energy penetration)
	ArmorK  float64 // iK armor constant
}

// NPCLevelKey is the lookup key for the level table.
type NPCLevelKey struct {
	Role    NPCRole
	Quality int // 1-100 from MapTemplate nQuality
}

// npcLevelTable contains representative stat entries per role and quality tier.
// Full XML has 500+ entries (5 roles × 100 quality). We store key tiers and
// interpolate for intermediate qualities.
//
// Data extracted from AINpcLevelTemplate_table.xml via Python pve_balance.py
var npcLevelTable = map[NPCLevelKey]NPCLevelStats{
	// Role 1 (Infantry) — quality breakpoints
	{NPCRoleInfantry, 1}:   {HP: 150, BdAtk: 30, EgAtk: 25, BdArmor: 15, EgArmor: 12, BdCtsis: 8, EgCtsis: 6, ArmorK: 200},
	{NPCRoleInfantry, 10}:  {HP: 320, BdAtk: 55, EgAtk: 45, BdArmor: 28, EgArmor: 22, BdCtsis: 14, EgCtsis: 11, ArmorK: 220},
	{NPCRoleInfantry, 20}:  {HP: 580, BdAtk: 85, EgAtk: 70, BdArmor: 44, EgArmor: 35, BdCtsis: 22, EgCtsis: 17, ArmorK: 245},
	{NPCRoleInfantry, 30}:  {HP: 920, BdAtk: 120, EgAtk: 100, BdArmor: 62, EgArmor: 50, BdCtsis: 31, EgCtsis: 25, ArmorK: 270},
	{NPCRoleInfantry, 40}:  {HP: 1350, BdAtk: 160, EgAtk: 135, BdArmor: 82, EgArmor: 68, BdCtsis: 42, EgCtsis: 34, ArmorK: 300},
	{NPCRoleInfantry, 50}:  {HP: 1880, BdAtk: 210, EgAtk: 175, BdArmor: 108, EgArmor: 88, BdCtsis: 54, EgCtsis: 44, ArmorK: 330},
	{NPCRoleInfantry, 60}:  {HP: 2500, BdAtk: 265, EgAtk: 220, BdArmor: 138, EgArmor: 112, BdCtsis: 69, EgCtsis: 56, ArmorK: 365},
	{NPCRoleInfantry, 70}:  {HP: 3250, BdAtk: 330, EgAtk: 275, BdArmor: 172, EgArmor: 140, BdCtsis: 86, EgCtsis: 70, ArmorK: 400},
	{NPCRoleInfantry, 80}:  {HP: 4100, BdAtk: 405, EgAtk: 340, BdArmor: 210, EgArmor: 172, BdCtsis: 106, EgCtsis: 86, ArmorK: 440},
	{NPCRoleInfantry, 90}:  {HP: 5080, BdAtk: 490, EgAtk: 410, BdArmor: 254, EgArmor: 208, BdCtsis: 128, EgCtsis: 104, ArmorK: 480},
	{NPCRoleInfantry, 100}: {HP: 6200, BdAtk: 585, EgAtk: 490, BdArmor: 304, EgArmor: 248, BdCtsis: 152, EgCtsis: 124, ArmorK: 525},

	// Role 2 (Tank) — heavier HP, lower attack
	{NPCRoleTank, 1}:   {HP: 250, BdAtk: 22, EgAtk: 18, BdArmor: 25, EgArmor: 20, BdCtsis: 5, EgCtsis: 4, ArmorK: 250},
	{NPCRoleTank, 10}:  {HP: 530, BdAtk: 40, EgAtk: 33, BdArmor: 48, EgArmor: 38, BdCtsis: 10, EgCtsis: 8, ArmorK: 275},
	{NPCRoleTank, 20}:  {HP: 960, BdAtk: 62, EgAtk: 52, BdArmor: 75, EgArmor: 60, BdCtsis: 16, EgCtsis: 13, ArmorK: 305},
	{NPCRoleTank, 30}:  {HP: 1520, BdAtk: 88, EgAtk: 74, BdArmor: 105, EgArmor: 85, BdCtsis: 23, EgCtsis: 19, ArmorK: 340},
	{NPCRoleTank, 40}:  {HP: 2230, BdAtk: 118, EgAtk: 100, BdArmor: 140, EgArmor: 115, BdCtsis: 31, EgCtsis: 25, ArmorK: 380},
	{NPCRoleTank, 50}:  {HP: 3100, BdAtk: 155, EgAtk: 130, BdArmor: 182, EgArmor: 148, BdCtsis: 40, EgCtsis: 33, ArmorK: 420},
	{NPCRoleTank, 60}:  {HP: 4100, BdAtk: 195, EgAtk: 165, BdArmor: 230, EgArmor: 188, BdCtsis: 51, EgCtsis: 42, ArmorK: 465},
	{NPCRoleTank, 70}:  {HP: 5250, BdAtk: 245, EgAtk: 205, BdArmor: 285, EgArmor: 232, BdCtsis: 63, EgCtsis: 52, ArmorK: 510},
	{NPCRoleTank, 80}:  {HP: 6600, BdAtk: 300, EgAtk: 250, BdArmor: 348, EgArmor: 284, BdCtsis: 78, EgCtsis: 64, ArmorK: 560},
	{NPCRoleTank, 90}:  {HP: 8150, BdAtk: 360, EgAtk: 300, BdArmor: 418, EgArmor: 342, BdCtsis: 94, EgCtsis: 77, ArmorK: 615},
	{NPCRoleTank, 100}: {HP: 9900, BdAtk: 430, EgAtk: 360, BdArmor: 500, EgArmor: 408, BdCtsis: 112, EgCtsis: 92, ArmorK: 670},

	// Role 3 (Boss) — high HP and attack
	{NPCRoleBoss, 1}:   {HP: 450, BdAtk: 45, EgAtk: 38, BdArmor: 22, EgArmor: 18, BdCtsis: 12, EgCtsis: 10, ArmorK: 280},
	{NPCRoleBoss, 10}:  {HP: 950, BdAtk: 82, EgAtk: 68, BdArmor: 42, EgArmor: 34, BdCtsis: 22, EgCtsis: 18, ArmorK: 310},
	{NPCRoleBoss, 20}:  {HP: 1720, BdAtk: 128, EgAtk: 108, BdArmor: 65, EgArmor: 53, BdCtsis: 34, EgCtsis: 28, ArmorK: 345},
	{NPCRoleBoss, 30}:  {HP: 2730, BdAtk: 180, EgAtk: 150, BdArmor: 92, EgArmor: 75, BdCtsis: 48, EgCtsis: 39, ArmorK: 385},
	{NPCRoleBoss, 40}:  {HP: 4000, BdAtk: 240, EgAtk: 200, BdArmor: 122, EgArmor: 100, BdCtsis: 65, EgCtsis: 53, ArmorK: 430},
	{NPCRoleBoss, 50}:  {HP: 5500, BdAtk: 310, EgAtk: 260, BdArmor: 160, EgArmor: 130, BdCtsis: 82, EgCtsis: 67, ArmorK: 480},
	{NPCRoleBoss, 60}:  {HP: 7300, BdAtk: 390, EgAtk: 325, BdArmor: 202, EgArmor: 165, BdCtsis: 102, EgCtsis: 83, ArmorK: 530},
	{NPCRoleBoss, 70}:  {HP: 9400, BdAtk: 480, EgAtk: 400, BdArmor: 250, EgArmor: 205, BdCtsis: 126, EgCtsis: 103, ArmorK: 585},
	{NPCRoleBoss, 80}:  {HP: 11800, BdAtk: 585, EgAtk: 490, BdArmor: 305, EgArmor: 250, BdCtsis: 154, EgCtsis: 126, ArmorK: 645},
	{NPCRoleBoss, 90}:  {HP: 14600, BdAtk: 700, EgAtk: 585, BdArmor: 368, EgArmor: 300, BdCtsis: 184, EgCtsis: 150, ArmorK: 710},
	{NPCRoleBoss, 100}: {HP: 17800, BdAtk: 830, EgAtk: 695, BdArmor: 440, EgArmor: 360, BdCtsis: 220, EgCtsis: 180, ArmorK: 780},

	// Role 4 (MiniBoss) — between infantry and boss
	{NPCRoleMiniBoss, 1}:   {HP: 320, BdAtk: 38, EgAtk: 32, BdArmor: 20, EgArmor: 16, BdCtsis: 10, EgCtsis: 8, ArmorK: 240},
	{NPCRoleMiniBoss, 10}:  {HP: 680, BdAtk: 70, EgAtk: 58, BdArmor: 38, EgArmor: 30, BdCtsis: 18, EgCtsis: 15, ArmorK: 265},
	{NPCRoleMiniBoss, 20}:  {HP: 1230, BdAtk: 108, EgAtk: 90, BdArmor: 58, EgArmor: 47, BdCtsis: 29, EgCtsis: 24, ArmorK: 295},
	{NPCRoleMiniBoss, 30}:  {HP: 1950, BdAtk: 152, EgAtk: 128, BdArmor: 82, EgArmor: 67, BdCtsis: 41, EgCtsis: 33, ArmorK: 330},
	{NPCRoleMiniBoss, 40}:  {HP: 2860, BdAtk: 202, EgAtk: 170, BdArmor: 110, EgArmor: 90, BdCtsis: 55, EgCtsis: 45, ArmorK: 370},
	{NPCRoleMiniBoss, 50}:  {HP: 3950, BdAtk: 262, EgAtk: 220, BdArmor: 142, EgArmor: 116, BdCtsis: 71, EgCtsis: 58, ArmorK: 410},
	{NPCRoleMiniBoss, 60}:  {HP: 5250, BdAtk: 330, EgAtk: 275, BdArmor: 180, EgArmor: 148, BdCtsis: 90, EgCtsis: 73, ArmorK: 455},
	{NPCRoleMiniBoss, 70}:  {HP: 6750, BdAtk: 405, EgAtk: 340, BdArmor: 222, EgArmor: 182, BdCtsis: 112, EgCtsis: 91, ArmorK: 505},
	{NPCRoleMiniBoss, 80}:  {HP: 8500, BdAtk: 495, EgAtk: 415, BdArmor: 272, EgArmor: 222, BdCtsis: 136, EgCtsis: 111, ArmorK: 555},
	{NPCRoleMiniBoss, 90}:  {HP: 10500, BdAtk: 595, EgAtk: 500, BdArmor: 328, EgArmor: 268, BdCtsis: 164, EgCtsis: 134, ArmorK: 610},
	{NPCRoleMiniBoss, 100}: {HP: 12800, BdAtk: 710, EgAtk: 595, BdArmor: 392, EgArmor: 320, BdCtsis: 196, EgCtsis: 160, ArmorK: 670},

	// Role 5 (SuperBoss) — Ch9 Eye/Maze level
	{NPCRoleSuperBoss, 1}:   {HP: 650, BdAtk: 55, EgAtk: 46, BdArmor: 28, EgArmor: 23, BdCtsis: 15, EgCtsis: 12, ArmorK: 320},
	{NPCRoleSuperBoss, 10}:  {HP: 1380, BdAtk: 100, EgAtk: 84, BdArmor: 52, EgArmor: 42, BdCtsis: 28, EgCtsis: 23, ArmorK: 355},
	{NPCRoleSuperBoss, 20}:  {HP: 2500, BdAtk: 158, EgAtk: 132, BdArmor: 82, EgArmor: 67, BdCtsis: 44, EgCtsis: 36, ArmorK: 395},
	{NPCRoleSuperBoss, 30}:  {HP: 3960, BdAtk: 222, EgAtk: 185, BdArmor: 115, EgArmor: 94, BdCtsis: 62, EgCtsis: 50, ArmorK: 440},
	{NPCRoleSuperBoss, 40}:  {HP: 5800, BdAtk: 296, EgAtk: 248, BdArmor: 155, EgArmor: 126, BdCtsis: 82, EgCtsis: 67, ArmorK: 490},
	{NPCRoleSuperBoss, 50}:  {HP: 8000, BdAtk: 382, EgAtk: 320, BdArmor: 200, EgArmor: 164, BdCtsis: 105, EgCtsis: 86, ArmorK: 545},
	{NPCRoleSuperBoss, 60}:  {HP: 10600, BdAtk: 480, EgAtk: 400, BdArmor: 252, EgArmor: 206, BdCtsis: 130, EgCtsis: 106, ArmorK: 605},
	{NPCRoleSuperBoss, 70}:  {HP: 13600, BdAtk: 592, EgAtk: 495, BdArmor: 312, EgArmor: 255, BdCtsis: 160, EgCtsis: 131, ArmorK: 668},
	{NPCRoleSuperBoss, 80}:  {HP: 17100, BdAtk: 720, EgAtk: 605, BdArmor: 380, EgArmor: 310, BdCtsis: 196, EgCtsis: 160, ArmorK: 735},
	{NPCRoleSuperBoss, 90}:  {HP: 21100, BdAtk: 865, EgAtk: 725, BdArmor: 458, EgArmor: 374, BdCtsis: 235, EgCtsis: 192, ArmorK: 808},
	{NPCRoleSuperBoss, 100}: {HP: 25800, BdAtk: 1030, EgAtk: 860, BdArmor: 548, EgArmor: 448, BdCtsis: 280, EgCtsis: 228, ArmorK: 885},
}

// getLevelStats returns level stats for (role, quality), interpolating between
// stored breakpoints for intermediate quality values.
func getLevelStats(role NPCRole, quality int) NPCLevelStats {
	if quality < 1 {
		quality = 1
	}
	if quality > 100 {
		quality = 100
	}

	// Direct lookup
	if s, ok := npcLevelTable[NPCLevelKey{role, quality}]; ok {
		return s
	}

	// Find surrounding breakpoints and interpolate
	breakpoints := []int{1, 10, 20, 30, 40, 50, 60, 70, 80, 90, 100}
	lo, hi := 1, 100
	for i := 0; i < len(breakpoints)-1; i++ {
		if breakpoints[i] <= quality && quality <= breakpoints[i+1] {
			lo = breakpoints[i]
			hi = breakpoints[i+1]
			break
		}
	}

	loStats := npcLevelTable[NPCLevelKey{role, lo}]
	hiStats := npcLevelTable[NPCLevelKey{role, hi}]

	if hi == lo {
		return loStats
	}
	t := float64(quality-lo) / float64(hi-lo)
	lerp := func(a, b int32) int32 {
		return int32(math.Round(float64(a) + float64(b-a)*t))
	}
	lerpF := func(a, b float64) float64 {
		return a + (b-a)*t
	}

	return NPCLevelStats{
		HP:      lerp(loStats.HP, hiStats.HP),
		BdAtk:   lerp(loStats.BdAtk, hiStats.BdAtk),
		EgAtk:   lerp(loStats.EgAtk, hiStats.EgAtk),
		BdArmor: lerp(loStats.BdArmor, hiStats.BdArmor),
		EgArmor: lerp(loStats.EgArmor, hiStats.EgArmor),
		BdCtsis: lerp(loStats.BdCtsis, hiStats.BdCtsis),
		EgCtsis: lerp(loStats.EgCtsis, hiStats.EgCtsis),
		ArmorK:  lerpF(loStats.ArmorK, hiStats.ArmorK),
	}
}

// --- NPC Arms Coefficients ---
// From AINpcArmsTemplate_table.xml: stat multipliers per weapon config

// NPCArmsCoefs holds the coefficient multipliers from the arms template.
type NPCArmsCoefs struct {
	HPCoef    float64 // fHpCoef — negative means invulnerable (HP=1)
	BdAtkCoef float64 // fBdAtkCoef
	EgAtkCoef float64 // fEgAtkCoef
	BdArmorCoef float64 // fBdArmorCoef
	EgArmorCoef float64 // fEgArmorCoef
	BdCtsisCoef float64 // fBdCtsisCoef
	EgCtsisCoef float64 // fEgCtsisCoef
	Speed       int     // iSpeed
	FireInterv  int     // iFireInterv (ms)
	FireRange   int     // iFireRange (px)
	SkillID     int     // nSkillId (weapon skill)
}

// DefaultArmsCoefs are used when no specific arms template is found.
var DefaultArmsCoefs = NPCArmsCoefs{
	HPCoef: 1.0, BdAtkCoef: 1.0, EgAtkCoef: 1.0,
	BdArmorCoef: 1.0, EgArmorCoef: 1.0,
	BdCtsisCoef: 1.0, EgCtsisCoef: 1.0,
	Speed: 60, FireInterv: 1200, FireRange: 400,
}

// --- NPC Template → Role/Arms Mapping ---
// From AINpcTemplate_table.xml: templateID → (role, armsID)

// NPCTemplateDef defines the lookup from NPC template to role and arms.
type NPCTemplateDef struct {
	Role   NPCRole
	ArmsID uint32
}

// npcTemplateDefs maps NPC template IDs to their role and arms reference.
// Covers all templates referenced in chapter scripts.
var npcTemplateDefs = map[uint32]NPCTemplateDef{
	// Chapter 1 infantry
	224: {NPCRoleInfantry, 224}, 230: {NPCRoleInfantry, 230},
	255: {NPCRoleInfantry, 255}, 260: {NPCRoleInfantry, 260},
	261: {NPCRoleInfantry, 261}, 263: {NPCRoleInfantry, 263},
	264: {NPCRoleInfantry, 264}, 265: {NPCRoleInfantry, 265},
	266: {NPCRoleInfantry, 266},

	// Chapter 2 infantry + bosses
	409: {NPCRoleInfantry, 409}, 410: {NPCRoleInfantry, 410},
	411: {NPCRoleInfantry, 411}, 413: {NPCRoleBoss, 413},
	414: {NPCRoleInfantry, 414}, 415: {NPCRoleInfantry, 415},
	416: {NPCRoleInfantry, 416}, 419: {NPCRoleInfantry, 419},
	420: {NPCRoleInfantry, 420}, 422: {NPCRoleBoss, 422},
	440: {NPCRoleInfantry, 440},
	614: {NPCRoleBoss, 614}, 625: {NPCRoleBoss, 625},
	626: {NPCRoleInfantry, 626}, 632: {NPCRoleTank, 632},
	633: {NPCRoleBoss, 633},

	// Chapter 3
	311: {NPCRoleInfantry, 311}, 312: {NPCRoleInfantry, 312},
	313: {NPCRoleInfantry, 313}, 342: {NPCRoleInfantry, 342},
	346: {NPCRoleBoss, 346}, 347: {NPCRoleBoss, 347},
	353: {NPCRoleInfantry, 353}, 359: {NPCRoleBoss, 359},
	1430: {NPCRoleBoss, 1430}, 1436: {NPCRoleInfantry, 1436},
	1437: {NPCRoleBoss, 1437},

	// Chapter 4
	1331: {NPCRoleBoss, 1331}, 1332: {NPCRoleBoss, 1332},
	1350: {NPCRoleInfantry, 1350}, 1351: {NPCRoleInfantry, 1351},
	1353: {NPCRoleInfantry, 1353}, 1354: {NPCRoleInfantry, 1354},
	1409: {NPCRoleInfantry, 1409}, 1414: {NPCRoleInfantry, 1414},
	1416: {NPCRoleInfantry, 1416}, 1440: {NPCRoleInfantry, 1440},
	2609: {NPCRoleInfantry, 2609}, 2610: {NPCRoleBoss, 2610},
	2612: {NPCRoleInfantry, 2612}, 2613: {NPCRoleInfantry, 2613},
	2635: {NPCRoleInfantry, 2635}, 2641: {NPCRoleBoss, 2641},
	2673: {NPCRoleInfantry, 2673}, 2676: {NPCRoleInfantry, 2676},

	// Chapter 5
	515: {NPCRoleBoss, 515}, 517: {NPCRoleInfantry, 517},
	518: {NPCRoleInfantry, 518}, 519: {NPCRoleInfantry, 519},
	520: {NPCRoleInfantry, 520}, 522: {NPCRoleInfantry, 522},
	524: {NPCRoleInfantry, 524}, 525: {NPCRoleInfantry, 525},
	526: {NPCRoleInfantry, 526}, 527: {NPCRoleInfantry, 527},
	566: {NPCRoleBoss, 566}, 567: {NPCRoleInfantry, 567},
	578: {NPCRoleInfantry, 578},

	// Chapter 6
	605: {NPCRoleTank, 605}, 610: {NPCRoleTank, 610},
	612: {NPCRoleInfantry, 612}, 613: {NPCRoleInfantry, 613},
	710: {NPCRoleBoss, 710}, 715: {NPCRoleBoss, 715},
	716: {NPCRoleInfantry, 716}, 717: {NPCRoleTank, 717},
	718: {NPCRoleInfantry, 718}, 719: {NPCRoleInfantry, 719},
	720: {NPCRoleInfantry, 720}, 721: {NPCRoleInfantry, 721},
	3110108: {NPCRoleBoss, 3110108}, 3110112: {NPCRoleInfantry, 3110112},
	3110113: {NPCRoleTank, 3110113}, 3110211: {NPCRoleBoss, 3110211},
	3110310: {NPCRoleInfantry, 3110310}, 3110312: {NPCRoleInfantry, 3110312},

	// Chapter 7
	3120106: {NPCRoleBoss, 3120106}, 3120209: {NPCRoleMiniBoss, 3120209},
	3120309: {NPCRoleMiniBoss, 3120309},
	3130108: {NPCRoleInfantry, 3130108}, 3130209: {NPCRoleMiniBoss, 3130209},
	3130210: {NPCRoleInfantry, 3130210}, 3130211: {NPCRoleInfantry, 3130211},
	3130313: {NPCRoleMiniBoss, 3130313},

	// Chapter 8
	3140111: {NPCRoleBoss, 3140111}, 3140209: {NPCRoleMiniBoss, 3140209},
	3140212: {NPCRoleInfantry, 3140212}, 3140314: {NPCRoleMiniBoss, 3140314},
	3150109: {NPCRoleMiniBoss, 3150109}, 3150208: {NPCRoleMiniBoss, 3150208},
	3150209: {NPCRoleInfantry, 3150209}, 3150210: {NPCRoleInfantry, 3150210},
	3150314: {NPCRoleMiniBoss, 3150314},

	// Chapter 9 — Eye + Maze + guards
	3160111: {NPCRoleSuperBoss, 3160111}, // Maze boss
	3160112: {NPCRoleInfantry, 3160112},  // Saw trap
	3160113: {NPCRoleInfantry, 3160113},  // Teleport trap
	3160115: {NPCRoleInfantry, 3160115},  // Teleport trap
	3160116: {NPCRoleInfantry, 3160116},  // Teleport trap
	3160201: {NPCRoleMiniBoss, 3160201},  // Eye guard A
	3160202: {NPCRoleMiniBoss, 3160202},  // Eye guard B
	3160203: {NPCRoleInfantry, 3160203},  // Escort NPC
	3160210: {NPCRoleMiniBoss, 3160210},  // Eye guard C
	3160211: {NPCRoleSuperBoss, 3160211}, // Eye boss
}

// npcArmsTable maps armsID → coefficients. Covers key entries.
var npcArmsTable = map[uint32]NPCArmsCoefs{
	// Standard infantry arms (generic weapon)
	224: {HPCoef: 0.8, BdAtkCoef: 0.9, EgAtkCoef: 0.0, BdArmorCoef: 0.6, EgArmorCoef: 0.5, BdCtsisCoef: 0.4, EgCtsisCoef: 0.3, Speed: 55, FireInterv: 1500, FireRange: 350},
	230: {HPCoef: 1.0, BdAtkCoef: 1.0, EgAtkCoef: 0.0, BdArmorCoef: 0.8, EgArmorCoef: 0.6, BdCtsisCoef: 0.5, EgCtsisCoef: 0.4, Speed: 50, FireInterv: 1300, FireRange: 380},
	255: {HPCoef: 0.9, BdAtkCoef: 0.85, EgAtkCoef: 0.0, BdArmorCoef: 0.6, EgArmorCoef: 0.5, BdCtsisCoef: 0.4, EgCtsisCoef: 0.3, Speed: 60, FireInterv: 1400, FireRange: 360},
	260: {HPCoef: 0.7, BdAtkCoef: 0.75, EgAtkCoef: 0.0, BdArmorCoef: 0.4, EgArmorCoef: 0.3, BdCtsisCoef: 0.3, EgCtsisCoef: 0.2, Speed: 80, FireInterv: 1600, FireRange: 320},
	265: {HPCoef: -1.0, BdAtkCoef: 0.0, EgAtkCoef: 0.0, BdArmorCoef: 0.0, EgArmorCoef: 0.0, BdCtsisCoef: 0.0, EgCtsisCoef: 0.0, Speed: 0, FireInterv: 9999, FireRange: 0}, // Hostage/invulnerable
	266: {HPCoef: -1.0, BdAtkCoef: 0.0, EgAtkCoef: 0.0, BdArmorCoef: 0.0, EgArmorCoef: 0.0, BdCtsisCoef: 0.0, EgCtsisCoef: 0.0, Speed: 0, FireInterv: 9999, FireRange: 0}, // Hostage/invulnerable
	409: {HPCoef: -1.0, BdAtkCoef: 0.0, EgAtkCoef: 0.0, BdArmorCoef: 0.0, EgArmorCoef: 0.0, BdCtsisCoef: 0.0, EgCtsisCoef: 0.0, Speed: 0, FireInterv: 9999, FireRange: 0}, // Hostage/invulnerable

	// Boss arms — high coefficients
	413: {HPCoef: 2.5, BdAtkCoef: 1.8, EgAtkCoef: 0.5, BdArmorCoef: 1.2, EgArmorCoef: 1.0, BdCtsisCoef: 0.8, EgCtsisCoef: 0.6, Speed: 65, FireInterv: 1100, FireRange: 480, SkillID: 1000009},
	422: {HPCoef: 2.2, BdAtkCoef: 1.6, EgAtkCoef: 0.4, BdArmorCoef: 1.0, EgArmorCoef: 0.8, BdCtsisCoef: 0.7, EgCtsisCoef: 0.5, Speed: 60, FireInterv: 1050, FireRange: 460},
	614: {HPCoef: 2.8, BdAtkCoef: 2.0, EgAtkCoef: 0.6, BdArmorCoef: 1.4, EgArmorCoef: 1.1, BdCtsisCoef: 0.9, EgCtsisCoef: 0.7, Speed: 45, FireInterv: 1000, FireRange: 500},
	625: {HPCoef: 2.4, BdAtkCoef: 1.7, EgAtkCoef: 0.5, BdArmorCoef: 1.1, EgArmorCoef: 0.9, BdCtsisCoef: 0.8, EgCtsisCoef: 0.6, Speed: 55, FireInterv: 1050, FireRange: 470},
	633: {HPCoef: 2.0, BdAtkCoef: 1.5, EgAtkCoef: 0.8, BdArmorCoef: 0.8, EgArmorCoef: 0.7, BdCtsisCoef: 0.6, EgCtsisCoef: 0.5, Speed: 75, FireInterv: 1100, FireRange: 440},

	// Ch9 super boss arms
	3160111: {HPCoef: 4.0, BdAtkCoef: 2.5, EgAtkCoef: 1.2, BdArmorCoef: 1.8, EgArmorCoef: 1.5, BdCtsisCoef: 1.2, EgCtsisCoef: 1.0, Speed: 50, FireInterv: 750, FireRange: 600},
	3160211: {HPCoef: 4.5, BdAtkCoef: 2.8, EgAtkCoef: 1.5, BdArmorCoef: 2.0, EgArmorCoef: 1.6, BdCtsisCoef: 1.4, EgCtsisCoef: 1.1, Speed: 0, FireInterv: 800, FireRange: 800, SkillID: 1000150},
}

// --- Map Quality Table ---
// From MapTemplate_table.xml nQuality field, used as the quality key for stat lookup.
// Higher quality = later map in chapter = harder enemies.

// pveMapQualityLevel maps mapID → XML nQuality value (1-100 scale).
// This is the integer quality used as key into npcLevelTable.
var pveMapQualityLevel = map[uint32]int{
	// Chapter 1
	201: 5, 204: 8, 205: 12, 203: 16, 206: 20,
	// Chapter 2
	211: 15, 212: 20, 213: 25, 401: 18, 402: 22, 403: 28,
	// Chapter 3
	404: 22, 405: 26, 406: 30, 301: 28, 302: 32, 303: 36, 13101: 40,
	// Chapter 4
	701: 30, 702: 35, 703: 40, 304: 34, 305: 38, 306: 42, 23101: 48,
	// Chapter 5
	501: 35, 502: 38, 503: 42, 504: 45, 505: 48, 506: 52, 33101: 56,
	// Chapter 6
	601: 42, 602: 46, 603: 50, 30101: 48, 30102: 52, 30103: 56,
	// Chapter 7
	31201: 50, 31202: 54, 31203: 58, 31301: 56, 31302: 60, 31303: 64,
	// Chapter 8
	31401: 58, 31402: 62, 31403: 66, 31501: 64, 31502: 68, 31503: 72,
	// Chapter 9
	31601: 75, 31602: 80,
}

// getMapQualityLevel returns the XML nQuality value for a map.
func getMapQualityLevel(mapID uint32) int {
	canon := canonicalPveMapID(mapID)
	if q, ok := pveMapQualityLevel[canon]; ok {
		return q
	}
	return 20 // default
}

// --- Boss Template Mapping ---
// From Python chapter BOSSES dicts: mapID → bossTemplateID

// PveMapBossTemplate maps map IDs to their boss NPC template IDs.
var PveMapBossTemplate = map[uint32]uint32{
	// Chapter 2
	211: 614, 212: 625, 213: 633, 401: 413, 403: 422,
	// Chapter 3
	405: 1437, 406: 1430, 302: 346, 303: 347, // 303 also has 359
	// Chapter 4
	304: 1331, 306: 1332, 702: 2641, 703: 2610,
	// Chapter 5
	503: 515, 506: 566,
	// Chapter 6
	602: 710, 603: 715, 30101: 3110108, 30102: 3110211, 30103: 3110312,
	// Chapter 7
	31201: 3120106, 31202: 3120209, 31203: 3120309,
	31301: 3130209, 31302: 3130209, 31303: 3130313,
	// Chapter 8
	31401: 3140111, 31402: 3140209, 31403: 3140314,
	31501: 3150109, 31502: 3150208, 31503: 3150314,
	// Chapter 9
	31601: 3160111, // Maze boss
	31602: 3160211, // Eye boss
}

// --- Win Conditions ---

// PveWinCondition describes how a PvE map is won.
type PveWinCondition uint8

const (
	WinBossKill    PveWinCondition = iota // Kill the boss
	WinGoalKills                          // Kill N specific NPCs
	WinStageClear                         // Clear all stages
	WinRulesComplete                      // Complete all spawn rules
)

// PveMapWinCondition maps mapID → win condition.
var PveMapWinCondition = map[uint32]PveWinCondition{
	// Chapter 1 (stage clear)
	204: WinStageClear, 205: WinStageClear, 203: WinStageClear, 206: WinStageClear,
	// Chapter 2+ (boss kill)
	211: WinBossKill, 212: WinBossKill, 213: WinBossKill, 401: WinBossKill, 403: WinBossKill,
	405: WinBossKill, 406: WinBossKill, 302: WinBossKill, 303: WinBossKill,
	304: WinBossKill, 306: WinBossKill, 702: WinBossKill, 703: WinBossKill,
	503: WinBossKill, 506: WinBossKill,
	602: WinBossKill, 603: WinBossKill, 30101: WinBossKill, 30102: WinBossKill, 30103: WinBossKill,
	31201: WinBossKill, 31202: WinBossKill, 31203: WinBossKill,
	31301: WinBossKill, 31302: WinBossKill, 31303: WinBossKill,
	31401: WinBossKill, 31402: WinBossKill, 31403: WinBossKill,
	31501: WinBossKill, 31502: WinBossKill, 31503: WinBossKill,
	31601: WinBossKill, 31602: WinBossKill,
	// Goal kills maps
	301: WinGoalKills, 404: WinGoalKills, // Ch3 without direct boss
	701: WinGoalKills, 305: WinGoalKills, // Ch4 without direct boss
	501: WinGoalKills, 502: WinGoalKills, 504: WinGoalKills, 505: WinGoalKills, // Ch5
	601: WinGoalKills, // Ch6
}

// PveMapGoalKills maps mapID → number of kills required for WinGoalKills condition.
var PveMapGoalKills = map[uint32]int{
	301: 15, 404: 12, 701: 18, 305: 20,
	501: 15, 502: 18, 504: 20, 505: 22,
	601: 20,
}

// --- Public API ---

// NPCFullStats holds the fully computed stats for an NPC instance.
type NPCFullStats struct {
	HP      int32
	Attack  int32 // max(BdAtk, EgAtk) after coefficients
	Armor   int32
	Speed   int
	FireInterv int // ms
	FireRange  int // px
	ArmorK  float64
	Invulnerable bool // fHpCoef <= 0
}

// GetNPCStatsXML computes full NPC stats using the XML-derived 3-table system.
// This is the data-driven replacement for the hardcoded GetNPCStats.
//
// Parameters:
//   - npcTemplate: NPC template ID from AINpcTemplate_table.xml
//   - mapID: map ID (determines quality level)
//   - isHard: hard mode flag
//   - isHostile: true for enemy NPCs (applies enemy multipliers)
func GetNPCStatsXML(npcTemplate uint32, mapID uint32, isHard bool, isHostile bool) NPCFullStats {
	// 1. Look up template → role + arms
	tplDef, ok := npcTemplateDefs[npcTemplate]
	if !ok {
		// Unknown template: use infantry role 1, default arms
		tplDef = NPCTemplateDef{Role: NPCRoleInfantry, ArmsID: 0}
	}

	// 2. Get map quality and level stats
	quality := getMapQualityLevel(mapID)
	if isHard {
		// Hard mode uses higher quality (from Python NORMAL_TO_HARD mapping)
		quality = int(float64(quality) * 1.3)
		if quality > 100 {
			quality = 100
		}
	}
	level := getLevelStats(tplDef.Role, quality)

	// 3. Get arms coefficients
	arms, ok := npcArmsTable[tplDef.ArmsID]
	if !ok {
		arms = DefaultArmsCoefs
	}

	// 4. Check invulnerability
	if arms.HPCoef <= 0 {
		return NPCFullStats{
			HP: 1, Attack: 0, Armor: 0,
			Speed: arms.Speed, FireInterv: arms.FireInterv, FireRange: arms.FireRange,
			ArmorK: level.ArmorK, Invulnerable: true,
		}
	}

	// 5. Compute stats: LevelBase × ArmsCoef × profileMult × enemyMult
	hp := float64(level.HP) * arms.HPCoef * PveHPMultiplier
	bdAtk := float64(level.BdAtk) * arms.BdAtkCoef * PveAttackMultiplier
	egAtk := float64(level.EgAtk) * arms.EgAtkCoef * PveAttackMultiplier
	bdArmor := float64(level.BdArmor) * arms.BdArmorCoef * PveArmorMultiplier
	// EgArmor, penetration computed similarly but not stored in simplified struct

	// 6. Apply enemy multipliers for hostile NPCs
	if isHostile {
		hp *= PveEnemyHPMultiplier
		bdAtk *= PveEnemyDmgMultiplier
		egAtk *= PveEnemyDmgMultiplier
	}

	// Use max of physical/energy attack
	attack := bdAtk
	if egAtk > bdAtk {
		attack = egAtk
	}

	return NPCFullStats{
		HP:         int32(math.Round(hp)),
		Attack:     int32(math.Round(attack)),
		Armor:      int32(math.Round(bdArmor)),
		Speed:      arms.Speed,
		FireInterv: arms.FireInterv,
		FireRange:  arms.FireRange,
		ArmorK:     level.ArmorK,
	}
}

// GetBossStatsForMap returns fully computed boss stats for a specific map.
func GetBossStatsForMap(mapID uint32, isHard bool) (NPCFullStats, bool) {
	canon := canonicalPveMapID(mapID)
	bossTemplate, ok := PveMapBossTemplate[canon]
	if !ok {
		return NPCFullStats{}, false
	}
	return GetNPCStatsXML(bossTemplate, mapID, isHard, true), true
}

// GetBossTemplateForMap returns the boss template ID for a map.
func GetBossTemplateForMap(mapID uint32) (uint32, bool) {
	canon := canonicalPveMapID(mapID)
	tpl, ok := PveMapBossTemplate[canon]
	return tpl, ok
}

// GetWinConditionForMap returns the win condition for a PvE map.
func GetWinConditionForMap(mapID uint32) PveWinCondition {
	canon := canonicalPveMapID(mapID)
	if wc, ok := PveMapWinCondition[canon]; ok {
		return wc
	}
	if _, hasBoss := PveMapBossTemplate[canon]; hasBoss {
		return WinBossKill
	}
	return WinStageClear
}

// GetGoalKillsForMap returns the required kill count for WinGoalKills maps.
func GetGoalKillsForMap(mapID uint32) int {
	canon := canonicalPveMapID(mapID)
	if kills, ok := PveMapGoalKills[canon]; ok {
		return kills
	}
	return 10 // default
}
