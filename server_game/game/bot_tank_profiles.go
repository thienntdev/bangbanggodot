package game

import "math"

// Full 91-tank bot pool matching Python bot_setup.py AI_TANKS.
var botTankPool = []uint32{
	10000019, 10000001, 10000056, 10000031, 10000065, // Base 5
	10000003, 10000029, 10000032, 10000041, 10000063, // AI01
	10000002, 10000037, 10000073, 10000085,           // AI02
	10000039, 10000047, 10000043, 10000069, 10000089, // AI03
	10000034, 10000036, 10000046, 10000066, 10000103, // AI04
	10000067, 10000075, 10000077, 10000081, 10000096, 10000099, // AI05
	10000045, 10000074, 10000107, 10000086, 10000106, 10000079, // AI06
	10000105, 10000112, 10000058, 10000088, 10000098, // AI07
	10000008, 10000100, 10000078, 10000110, 10000111, // AI08
	10000048, 10000030, 10000071, 10000114, 10000108, // AI09
	10000038, 10000059, 10000070, 10000076,           // AI10
	10000051, 10000042, 10000064, 10000062, 10000082, // AI11
	10000061, 10000092, 10000044, 10000093,           // AI12
	10000049, 10000053, 10000090, 10000104, 10000102, // AI13
	10000033, 10000101, 10000052, 10000060, 10000095, // AI14
	10000035, 10000040, 10000072, 10000087,           // AI15
	10000050, 10000109, 10000083, 10000080,           // AI16
	10000054, 10000057, 10000091, 10000115,           // AI17
	10000084,                                         // AI18
	10000055,                                         // AI19
	10000094, 10000097, 10000113,                     // AI20
}

// staticDesiredRange maps tanks with fixed preferred combat spacing (from Python bot_ai01..20).
var staticDesiredRange = map[uint32]float64{
	10000019: 340, 10000001: 380, 10000056: 220, 10000031: 350, 10000065: 380,
	10000003: 140, 10000029: 340, 10000032: 420, 10000041: 420, 10000063: 420,
	10000037: 420, 10000085: 420,
	10000039: 410, 10000043: 410, 10000069: 410,
	10000034: 140, 10000036: 135, 10000046: 250, 10000103: 180,
	10000067: 170, 10000077: 260, 10000081: 430, 10000096: 180, 10000099: 170,
	10000045: 250, 10000074: 300, 10000107: 350, 10000086: 350, 10000106: 420, 10000079: 420,
	10000112: 420, 10000058: 380, 10000088: 500, 10000098: 340,
	10000008: 210, 10000100: 190, 10000078: 120, 10000110: 140, 10000111: 340,
	10000048: 220, 10000030: 240, 10000071: 330, 10000114: 220, 10000108: 200,
	10000059: 170, 10000070: 145, 10000076: 300,
	10000051: 340, 10000042: 280, 10000064: 300, 10000082: 330,
	10000044: 380, 10000093: 280,
	10000049: 410, 10000053: 170, 10000104: 370, 10000102: 240,
	10000033: 440, 10000101: 600, 10000052: 400, 10000060: 390, 10000095: 390,
	10000040: 135, 10000072: 400, 10000087: 145,
	10000050: 200, 10000109: 155, 10000080: 370,
	10000054: 400, 10000091: 180,
	10000084: 380, 10000055: 320,
	10000097: 400, 10000113: 500,
}

func botHasBuff(bot *MemberState, templateID uint32, nowMS int64) bool {
	if bot == nil || bot.ActiveBuffs == nil {
		return false
	}
	for _, b := range bot.ActiveBuffs {
		if b.TemplateID == templateID && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
			return true
		}
	}
	return false
}

func botBuffStacks(bot *MemberState, templateID uint32, nowMS int64) uint8 {
	if bot == nil || bot.ActiveBuffs == nil {
		return 0
	}
	var maxS uint8
	for _, b := range bot.ActiveBuffs {
		if b.TemplateID == templateID && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
			s := b.Stacks
			if s == 0 {
				s = 1
			}
			if s > maxS {
				maxS = s
			}
		}
	}
	return maxS
}

func botHasAnyBuff(bot *MemberState, nowMS int64, templates ...uint32) bool {
	for _, tpl := range templates {
		if botHasBuff(bot, tpl, nowMS) {
			return true
		}
	}
	return false
}

func botBuffRemainingMS(bot *MemberState, templateID uint32, nowMS int64) int64 {
	if bot == nil || bot.ActiveBuffs == nil {
		return 0
	}
	var best int64
	for _, b := range bot.ActiveBuffs {
		if b.TemplateID == templateID && (b.ExpiresAt == 0 || b.ExpiresAt > nowMS) {
			if b.ExpiresAt == 0 {
				return math.MaxInt64
			}
			if rem := b.ExpiresAt - nowMS; rem > best {
				best = rem
			}
		}
	}
	return best
}

func botHasBuffEffect(bot *MemberState, effType int32, nowMS int64) bool {
	if bot == nil || bot.ActiveBuffs == nil {
		return false
	}
	for _, b := range bot.ActiveBuffs {
		if b.EffectType == effType && (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) {
			return true
		}
	}
	return false
}

func targetHasBuff(bs *BattleState, targetID uint32, templateID uint32, nowMS int64) bool {
	if bs == nil {
		return false
	}
	return botHasBuff(bs.States[targetID], templateID, nowMS)
}

func targetIsControlled(bs *BattleState, targetID uint32, nowMS int64) bool {
	ts := bs.States[targetID]
	if ts == nil {
		return false
	}
	if CalcMoveSpeedLocked(ts, 100, nowMS) < 100 {
		return true
	}
	for _, b := range ts.ActiveBuffs {
		if (b.ExpiresAt == 0 || nowMS < b.ExpiresAt) &&
			(b.EffectType == BuffEffectStun || b.EffectType == BuffEffectBanSkills ||
				b.EffectType == BuffEffectRoot || b.EffectType == BuffEffectBanActions) {
			return true
		}
	}
	return false
}

// BotBasicRange returns the bot's effective basic-attack reach accounting for empowered states/forms.
func BotBasicRange(bs *BattleState, bot *MemberState, cfg *TankConfig, nowMS int64) float64 {
	var base float64 = 400
	if cfg != nil && cfg.NormalBullet.Range > 0 {
		base = float64(cfg.NormalBullet.Range)
	}
	if bot == nil {
		return base
	}
	switch bot.TankID {
	case 10000043: // Thánh Gióng R buff
		if botHasBuff(bot, 317402, nowMS) {
			return base * 1.25
		}
	case 10000036: // Wukong enhanced basic
		if botHasBuff(bot, 310111, nowMS) {
			return 192
		}
	case 10000075: // Lu Bu empowered basic
		if botHasBuff(bot, 349111, nowMS) {
			return 480
		}
	case 10000096: // Kirito
		return 408
	case 10000105: // Fire God melee form
		if botHasAnyBuff(bot, nowMS, 380111, 380112, 380301) {
			return 216
		}
	case 10000038: // Ghost Rider soul form
		if botHasBuff(bot, 312401, nowMS) {
			return 168
		}
	case 10000064: // Ichigo Bankai
		if botHasBuff(bot, 339111, nowMS) {
			return 408
		}
	case 10000062: // Optimus melee form
		if botHasAnyBuff(bot, nowMS, 8190311, 8190312, 8190315, 8190316) {
			return 216
		}
	case 10000092: // Hades melee form
		if botHasAnyBuff(bot, nowMS, 367113, 367124, 367401) {
			return 168
		}
	case 10000033: // Peashooter Gatling
		if botHasBuff(bot, 307301, nowMS) {
			return 720
		}
	case 10000101: // Sniper
		if botHasAnyBuff(bot, nowMS, 376142, 376301) {
			return 960
		}
	case 10000095: // Kurumi alt basic
		if botHasBuff(bot, 370111, nowMS) {
			return 600
		}
	case 10000055: // Kakashi enhanced/borrowed
		if botHasBuff(bot, 330111, nowMS) {
			return 420
		}
	case 10000094: // Lac Long Quan dragon form (Python bot_ai20: actor.form -> buff 387301 only)
		if botHasBuff(bot, 387301, nowMS) {
			return 480
		}
		return 336
	case 10000113: // Time Goddess
		return 720
	case 10000097: // Magneto
		return 480
	}
	return base
}

// BotDesiredRange returns the bot's optimal combat spacing matching Python desired_range().
func BotDesiredRange(bs *BattleState, bot *MemberState, cfg *TankConfig, nowMS int64) float64 {
	if bot == nil {
		return 320
	}
	switch bot.TankID {
	case 10000075: // Lu Bu closes in during E recast
		if botHasBuff(bot, 349204, nowMS) {
			return 130
		}
		return 200
	case 10000002: // Groot drain
		if botHasBuff(bot, 416401, nowMS) {
			return 155
		}
		return 300
	case 10000073: // Baymax attached form vs ranged
		if botHasAnyBuff(bot, nowMS, 347302, 347324) {
			return 100
		}
		return 350
	case 10000066: // Edwina melee spin vs ranged
		if bot.MP >= 30 && bot.Cooldowns[1] <= nowMS {
			return 110
		}
		return 340
	case 10000105: // Fire God
		if botHasAnyBuff(bot, nowMS, 380301, 380111, 380112) {
			return 160
		}
		return 330
	case 10000062: // Optimus Prime
		if botHasAnyBuff(bot, nowMS, 8190311, 8190312, 8190315, 8190316) {
			return 150
		}
		return 330
	case 10000092: // Hades
		if botHasAnyBuff(bot, nowMS, 367113, 367124, 367401) {
			return 120
		}
		return 330
	case 10000061: // Angel
		if botHasBuff(bot, 336401, nowMS) {
			return 190
		}
		return 300
	case 10000090: // Natsu
		if botHasBuff(bot, 365301, nowMS) {
			return 160
		}
		return 300
	case 10000035: // Pegasus
		return 180
	case 10000083: // Doctor Strange
		if botHasBuff(bot, 357205, nowMS) {
			return 125
		}
		return 320
	case 10000057: // Dracula
		if botHasBuff(bot, 332204, nowMS) {
			return 110
		}
		return 230
	case 10000115: // Daredevil
		if botHasBuff(bot, 391307, nowMS) {
			return 170
		}
		return 320
	case 10000094: // Lac Long Quan
		if botHasBuff(bot, 387301, nowMS) {
			return 340
		}
		return 180
	}
	if r, ok := staticDesiredRange[bot.TankID]; ok {
		basic := BotBasicRange(bs, bot, cfg, nowMS)
		if r > basic && basic > 80 {
			return basic - 36
		}
		return r
	}
	if cfg != nil && cfg.NormalBullet.Range > 0 {
		return float64(cfg.NormalBullet.Range)
	}
	return 320
}

// BotHoldStealth checks whether a stealth/fog/flight tank should hold fire to preserve invisibility.
func BotHoldStealth(bs *BattleState, bot *MemberState, cfg *TankConfig, distToTarget float64, targetIsObj, retreat bool, nowMS int64) bool {
	if bot == nil {
		return false
	}
	hidden := false
	switch bot.TankID {
	case 10000048:
		hidden = botHasBuff(bot, 322201, nowMS)
	case 10000030:
		hidden = botHasBuff(bot, 305202, nowMS)
	case 10000071:
		hidden = botHasBuff(bot, 451403, nowMS)
	case 10000114:
		hidden = botHasAnyBuff(bot, nowMS, 390201, 390304)
	case 10000093:
		return retreat && botHasBuff(bot, 368403, nowMS)
	case 10000080:
		return retreat && botHasBuff(bot, 354121, nowMS)
	case 10000084:
		return (retreat || (bot.MaxHP > 0 && float64(bot.HP)/float64(bot.MaxHP) < 0.40)) && botHasBuff(bot, 358902, nowMS)
	case 10000055:
		return (retreat || (bot.MaxHP > 0 && float64(bot.HP)/float64(bot.MaxHP) < 0.28)) &&
			botHasAnyBuff(bot, nowMS, 330131, 322201, 305202, 390201)
	}
	if !hidden {
		return false
	}
	if retreat {
		return true
	}
	reach := BotDesiredRange(bs, bot, cfg, nowMS) + 60
	if targetIsObj {
		reach = BotBasicRange(bs, bot, cfg, nowMS)
	}
	return distToTarget > reach
}

func botCanAttemptSlot(bs *BattleState, nav *BotNavState, botID uint32, bot *MemberState, cfg *TankConfig, slotNo uint8, bypassCD bool, nowMS int64) bool {
	if bot == nil || cfg == nil {
		return false
	}
	if nav != nil && int(slotNo) < len(nav.AttemptCD) && nowMS < nav.AttemptCD[slotNo] {
		return false
	}
	useInStun := (bot.TankID == 10000063 && (slotNo == 3 || slotNo == 10) &&
		!hasActiveBuffTemplateLocked(bot, 338106, nowMS) && canCastSlotLockedEx(bot, slotNo, true, nowMS)) ||
		(bot.TankID == 10000059 && slotNo == 2 && canCastSlotLockedEx(bot, slotNo, true, nowMS))
	if !useInStun && !canCastSlotLocked(bot, slotNo, nowMS) {
		return false
	}
	norm := normalizeCooldownSlot(slotNo)
	if !bypassCD && bot.Cooldowns != nil && bot.Cooldowns[norm] > nowMS {
		return false
	}
	var mpCost int32
	switch slotNo {
	case 1:
		mpCost = cfg.Skills[0].MPCost
	case 2:
		mpCost = cfg.Skills[1].MPCost
	case 3, 10:
		mpCost = cfg.Skills[3].MPCost
	}
	if mpCost > 0 && bot.MP < mpCost && !bypassCD {
		return false
	}
	return true
}

func botCountNearbyEnemies(positions map[uint32]*MemberPos, bs *BattleState, selfCamp uint8, cx, cy, radius float64) int {
	count := 0
	for eid, es := range bs.States {
		if !es.Alive || es.Camp == selfCamp {
			continue
		}
		ep := positions[eid]
		if ep != nil && math.Hypot(float64(ep.X)-cx, float64(ep.Y)-cy) <= radius {
			count++
		}
	}
	return count
}

func botCountNearbyAllies(positions map[uint32]*MemberPos, bs *BattleState, selfCamp uint8, selfID uint32, cx, cy, radius float64) int {
	count := 0
	for aid, as := range bs.States {
		if aid == selfID || !as.Alive || as.Camp != selfCamp {
			continue
		}
		ap := positions[aid]
		if ap != nil && math.Hypot(float64(ap.X)-cx, float64(ap.Y)-cy) <= radius {
			count++
		}
	}
	return count
}

func botAimInRange(bx, by, tx, ty, maxRange float64) (int16, int16) {
	dx, dy := tx-bx, ty-by
	dist := math.Hypot(dx, dy)
	if dist <= maxRange || dist < 1 || maxRange <= 0 {
		return int16(math.Round(tx)), int16(math.Round(ty))
	}
	scale := (maxRange - 8) / dist
	if scale < 0 {
		scale = 0
	}
	return int16(math.Round(bx + dx*scale)), int16(math.Round(by + dy*scale))
}

// botMobilityDest computes a safe dash/blink endpoint (away from target when retreating, toward target when engaging).
func botMobilityDest(
	bs *BattleState,
	positions map[uint32]*MemberPos,
	botID uint32,
	bot *MemberState,
	bx, by, tx, ty, goalX, goalY float64,
	retreat bool,
	length float64,
	fixed bool,
	blink bool,
) (int16, int16, bool) {
	hpRatio := 1.0
	if bot.MaxHP > 0 {
		hpRatio = float64(bot.HP) / float64(bot.MaxHP)
	}
	dist := math.Hypot(tx-bx, ty-by)

	var dirX, dirY float64
	if retreat {
		// Aim away from threat, biased slightly toward retreat goal if valid
		gx, gy := goalX-bx, goalY-by
		if math.Hypot(gx, gy) > 80 {
			dirX, dirY = goalX, goalY
		} else {
			dirX = bx - (tx - bx)
			dirY = by - (ty - by)
		}
	} else {
		dirX, dirY = tx, ty
	}

	dx, dy := dirX-bx, dirY-by
	dirDist := math.Hypot(dx, dy)
	if dirDist < 1 {
		return 0, 0, false
	}

	reqX := int16(math.Round(bx + dx/dirDist*length))
	reqY := int16(math.Round(by + dy/dirDist*length))
	if !fixed && dirDist < length {
		reqX = int16(math.Round(dirX))
		reqY = int16(math.Round(dirY))
	}

	var endX, endY int16
	if blink {
		endX, endY = ClearTankLanding(bs.MoveWalls, int16(bx), int16(by), reqX, reqY, bs.MapBounds)
	} else {
		endX, endY = ClipTankMotion(bs.MoveWalls, int16(bx), int16(by), reqX, reqY, bs.MapBounds)
	}
	if math.Hypot(float64(endX)-bx, float64(endY)-by) < 72 {
		return 0, 0, false
	}

	afterDist := math.Hypot(float64(endX)-tx, float64(endY)-ty)
	if retreat {
		if afterDist < dist+48 && math.Hypot(float64(endX)-goalX, float64(endY)-goalY) >= math.Hypot(bx-goalX, by-goalY) {
			return 0, 0, false
		}
	} else {
		if afterDist > 210 && afterDist > dist-60 {
			return 0, 0, false
		}
		friends := botCountNearbyAllies(positions, bs, bot.Camp, botID, float64(endX), float64(endY), 480)
		enemies := botCountNearbyEnemies(positions, bs, bot.Camp, float64(endX), float64(endY), 360)
		if hpRatio < 0.45 || enemies > friends+1 {
			return 0, 0, false
		}
	}

	if fixed {
		return int16(math.Round(dirX)), int16(math.Round(dirY)), true
	}
	return reqX, reqY, true
}
