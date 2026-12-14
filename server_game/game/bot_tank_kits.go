package game

import "math"

// BotActionChoice is a decided skill/basic cast returned by bot kit policies.
type BotActionChoice struct {
	SlotNo   uint8
	TargetID uint32
	DestX    int16
	DestY    int16
	Valid    bool
}

type botKitCtx struct {
	bs          *BattleState
	nav         *BotNavState
	botID       uint32
	bot         *MemberState
	cfg         *TankConfig
	bpos        *MemberPos
	positions   map[uint32]*MemberPos
	targetID    uint32
	targetX     float64
	targetY     float64
	goalX       float64
	goalY       float64
	dist        float64
	cluster     int
	nearbySelf  int
	hpRatio     float64
	targetHP    float64
	targetCC    bool
	targetIsObj bool
	retreat     bool
	clearShot   bool
	incoming    bool
	evX, evY    int16
	nowMS       int64
}

func newBotKitCtx(
	bs *BattleState,
	nav *BotNavState,
	botID uint32,
	bot *MemberState,
	cfg *TankConfig,
	bpos *MemberPos,
	positions map[uint32]*MemberPos,
	targetX, targetY float64,
	bestDist float64,
	decision *EliteDecision,
	nowMS int64,
) botKitCtx {
	bx, by := float64(bpos.X), float64(bpos.Y)
	hpRatio := 1.0
	if bot.MaxHP > 0 {
		hpRatio = float64(bot.HP) / float64(bot.MaxHP)
	}
	var targetID uint32
	goalX, goalY := targetX, targetY
	retreat := false
	if decision != nil {
		targetID = decision.TargetID
		goalX = decision.GoalX
		goalY = decision.GoalY
		retreat = decision.Retreat
	}
	targetHP := 1.0
	targetCC := false
	targetIsObj := false
	if targetID != 0 {
		if ts := bs.States[targetID]; ts != nil {
			if ts.MaxHP > 0 {
				targetHP = float64(ts.HP) / float64(ts.MaxHP)
			}
			targetCC = targetIsControlled(bs, targetID, nowMS)
		} else if _, isNPC := bs.NPCs[targetID]; isNPC {
			targetIsObj = true
		}
	}
	evX, evY, inc := IncomingSkillThreat(bs, bot, bpos, nowMS)
	return botKitCtx{
		bs:          bs,
		nav:         nav,
		botID:       botID,
		bot:         bot,
		cfg:         cfg,
		bpos:        bpos,
		positions:   positions,
		targetID:    targetID,
		targetX:     targetX,
		targetY:     targetY,
		goalX:       goalX,
		goalY:       goalY,
		dist:        bestDist,
		cluster:     botCountNearbyEnemies(positions, bs, bot.Camp, targetX, targetY, 180),
		nearbySelf:  botCountNearbyEnemies(positions, bs, bot.Camp, bx, by, 300),
		hpRatio:     hpRatio,
		targetHP:    targetHP,
		targetCC:    targetCC,
		targetIsObj: targetIsObj,
		retreat:     retreat,
		clearShot:   BotHasClearShot(bs, bx, by, targetX, targetY),
		incoming:    inc,
		evX:         evX,
		evY:         evY,
		nowMS:       nowMS,
	}
}

func (c *botKitCtx) markAttempt(slot uint8) {
	if c.nav != nil && int(slot) < len(c.nav.AttemptCD) {
		c.nav.AttemptCD[slot] = c.nowMS + 200
	}
}

func (c *botKitCtx) trySelf(slot uint8, bypassCD bool) (BotActionChoice, bool) {
	if !botCanAttemptSlot(c.bs, c.nav, c.botID, c.bot, c.cfg, slot, bypassCD, c.nowMS) {
		return BotActionChoice{}, false
	}
	c.markAttempt(slot)
	return BotActionChoice{SlotNo: slot, TargetID: c.botID, DestX: c.bpos.X, DestY: c.bpos.Y, Valid: true}, true
}

func (c *botKitCtx) trySkill(slot uint8, maxRange float64, needLOS bool, bypassCD bool) (BotActionChoice, bool) {
	if c.dist > maxRange {
		return BotActionChoice{}, false
	}
	if needLOS && !c.clearShot && c.dist > 160 {
		return BotActionChoice{}, false
	}
	if !botCanAttemptSlot(c.bs, c.nav, c.botID, c.bot, c.cfg, slot, bypassCD, c.nowMS) {
		return BotActionChoice{}, false
	}
	dx, dy := botAimInRange(float64(c.bpos.X), float64(c.bpos.Y), c.targetX, c.targetY, maxRange)
	c.markAttempt(slot)
	return BotActionChoice{SlotNo: slot, TargetID: c.targetID, DestX: dx, DestY: dy, Valid: true}, true
}

func (c *botKitCtx) tryOnActor(slot uint8, targetID uint32, tx, ty int16, bypassCD bool) (BotActionChoice, bool) {
	if !botCanAttemptSlot(c.bs, c.nav, c.botID, c.bot, c.cfg, slot, bypassCD, c.nowMS) {
		return BotActionChoice{}, false
	}
	c.markAttempt(slot)
	return BotActionChoice{SlotNo: slot, TargetID: targetID, DestX: tx, DestY: ty, Valid: true}, true
}

func (c *botKitCtx) tryMobility(slot uint8, length float64, fixed, blink, retreat bool) (BotActionChoice, bool) {
	return c.tryMobilityEx(slot, length, fixed, blink, false, retreat)
}

func (c *botKitCtx) tryMobilityEx(slot uint8, length float64, fixed, blink, bypassCD, retreat bool) (BotActionChoice, bool) {
	if !botCanAttemptSlot(c.bs, c.nav, c.botID, c.bot, c.cfg, slot, bypassCD, c.nowMS) {
		return BotActionChoice{}, false
	}
	dx, dy, ok := botMobilityDest(c.bs, c.positions, c.botID, c.bot,
		float64(c.bpos.X), float64(c.bpos.Y), c.targetX, c.targetY, c.goalX, c.goalY,
		retreat, length, fixed, blink)
	if !ok {
		return BotActionChoice{}, false
	}
	c.markAttempt(slot)
	return BotActionChoice{SlotNo: slot, TargetID: c.targetID, DestX: dx, DestY: dy, Valid: true}, true
}

// tryStrangeShadowReturn mirrors Python bot_ai16.py shadow_return: recasts E2 (bypassing E1's 8s CD)
// toward our live Shadow NPC position when >= 1s has elapsed and returning improves safety or goal distance.
func (c *botKitCtx) tryStrangeShadowReturn() (BotActionChoice, bool) {
	if c.bs == nil || c.bot == nil || c.bpos == nil || !botHasBuff(c.bot, 357205, c.nowMS) {
		return BotActionChoice{}, false
	}
	if b, ok := c.bot.ActiveBuffs[357205]; ok && b.ExpiresAt > c.nowMS+4050 {
		return BotActionChoice{}, false
	}
	if !botCanAttemptSlot(c.bs, c.nav, c.botID, c.bot, c.cfg, 1, true, c.nowMS) {
		return BotActionChoice{}, false
	}
	var shNPC *MapNPC
	for _, npc := range c.bs.NPCs {
		if npc != nil && npc.Alive && npc.HP > 0 && npc.PvpKind == "shadow" && npc.Camp == c.bot.Camp && (npc.OwnerID == 0 || npc.OwnerID == c.botID) {
			shNPC = npc
			break
		}
	}
	if shNPC == nil {
		return BotActionChoice{}, false
	}
	bx, by := float64(c.bpos.X), float64(c.bpos.Y)
	endX, endY := ClearTankLanding(c.bs.MoveWalls, c.bpos.X, c.bpos.Y, shNPC.X, shNPC.Y, c.bs.MapBounds)
	if math.Hypot(float64(endX)-bx, float64(endY)-by) < 72 {
		return BotActionChoice{}, false
	}
	enemiesEnd := botCountNearbyEnemies(c.positions, c.bs, c.bot.Camp, float64(endX), float64(endY), 360)
	friendsEnd := botCountNearbyAllies(c.positions, c.bs, c.bot.Camp, c.botID, float64(endX), float64(endY), 360)
	if enemiesEnd > friendsEnd+1 {
		return BotActionChoice{}, false
	}
	closer := false
	if c.goalX != 0 || c.goalY != 0 {
		goalCur := math.Hypot(bx-c.goalX, by-c.goalY)
		goalEnd := math.Hypot(float64(endX)-c.goalX, float64(endY)-c.goalY)
		closer = goalEnd <= goalCur-72
	}

	minCur := math.MaxFloat64
	minEnd := math.MaxFloat64
	hasEnemy := false
	for eid, es := range c.bs.States {
		if !es.Alive || es.Camp == c.bot.Camp {
			continue
		}
		ep := c.positions[eid]
		if ep == nil {
			continue
		}
		hasEnemy = true
		if dc := math.Hypot(float64(ep.X)-bx, float64(ep.Y)-by); dc < minCur {
			minCur = dc
		}
		if de := math.Hypot(float64(ep.X)-float64(endX), float64(ep.Y)-float64(endY)); de < minEnd {
			minEnd = de
		}
	}
	safer := hasEnemy && minEnd >= minCur+96
	if !closer && !safer {
		return BotActionChoice{}, false
	}
	nearCur := botCountNearbyEnemies(c.positions, c.bs, c.bot.Camp, bx, by, 300)
	nearEnd := botCountNearbyEnemies(c.positions, c.bs, c.bot.Camp, float64(endX), float64(endY), 300)
	if nearEnd > nearCur {
		return BotActionChoice{}, false
	}
	c.markAttempt(1)
	return BotActionChoice{SlotNo: 1, TargetID: shNPC.ID, DestX: endX, DestY: endY, Valid: true}, true
}

func (c *botKitCtx) lowestAlly(maxRange, maxHPFrac float64, includeSelf bool) (uint32, int16, int16, float64, bool) {
	bx, by := float64(c.bpos.X), float64(c.bpos.Y)
	var bestID uint32
	var bestPos *MemberPos
	bestRatio := maxHPFrac
	for aid, as := range c.bs.States {
		if !as.Alive || as.Camp != c.bot.Camp || (!includeSelf && aid == c.botID) {
			continue
		}
		ap := c.positions[aid]
		if ap == nil {
			continue
		}
		if math.Hypot(float64(ap.X)-bx, float64(ap.Y)-by) > maxRange {
			continue
		}
		r := 1.0
		if as.MaxHP > 0 {
			r = float64(as.HP) / float64(as.MaxHP)
		}
		if r < bestRatio {
			bestRatio = r
			bestID = aid
			bestPos = ap
		}
	}
	if bestID == 0 || bestPos == nil {
		return 0, 0, 0, 1, false
	}
	return bestID, bestPos.X, bestPos.Y, bestRatio, true
}

func (c *botKitCtx) hasMark(buffs ...uint32) bool {
	if c.targetID == 0 {
		return false
	}
	for _, b := range buffs {
		if targetHasBuff(c.bs, c.targetID, b, c.nowMS) {
			return true
		}
	}
	return false
}

// chooseBotSupportAction handles self-cleanses, ally heals/shields, defensive saves, and retreat escapes.
func chooseBotSupportAction(c *botKitCtx) (BotActionChoice, bool) {
	tank := c.bot.TankID
	control := !canCastSlotLocked(c.bot, 0, c.nowMS) || !c.bs.canMoveLocked(c.botID, c.nowMS)

	switch tank {
	case 10000003: // Panda E cleanse / defensive burst
		if control || (c.nearbySelf > 0 && c.hpRatio < 0.80) {
			return c.trySelf(1, false)
		}
	case 10000029: // Chopper Space aura / E heal wounded ally
		if aid, ax, ay, r, ok := c.lowestAlly(300, 0.45, true); ok {
			if act, ok2 := c.tryOnActor(2, aid, ax, ay, false); ok2 {
				return act, true
			}
			if r < 0.78 {
				return c.tryOnActor(1, aid, ax, ay, false)
			}
		}
		if aid, ax, ay, _, ok := c.lowestAlly(480, 0.78, true); ok {
			return c.tryOnActor(1, aid, ax, ay, false)
		}
	case 10000032: // Teddy Bear E heal
		if control || c.hpRatio <= 0.78 {
			return c.trySelf(1, false)
		}
		if _, _, _, _, ok := c.lowestAlly(600, 0.78, false); ok {
			return c.trySelf(1, false)
		}
	case 10000063: // Thạch Sanh: skip during roll (338106); R cleanses control; Space heal < 55% HP
		if botHasBuff(c.bot, 338106, c.nowMS) {
			return BotActionChoice{}, false
		}
		if control && c.targetID != 0 {
			if a, ok := c.tryMobility(10, 264, true, false, true); ok {
				return a, true
			}
		}
		if c.hpRatio < 0.55 && !botHasBuff(c.bot, 338302, c.nowMS) {
			return c.trySelf(2, false)
		}
	case 10000002: // Groot Space field
		if aid, ax, ay, _, ok := c.lowestAlly(360, 0.55, true); ok {
			return c.tryOnActor(2, aid, ax, ay, false)
		}
	case 10000037: // Hulu E shield / Space heal field
		if aid, ax, ay, r, ok := c.lowestAlly(480, 0.85, true); ok {
			if r < 0.55 {
				if act, ok2 := c.tryOnActor(2, aid, ax, ay, false); ok2 {
					return act, true
				}
			}
			if !targetHasBuff(c.bs, aid, 311201, c.nowMS) {
				return c.tryOnActor(1, aid, ax, ay, false)
			}
		}
	case 10000073: // Baymax Space rescue / R tether
		if aid, ax, ay, _, ok := c.lowestAlly(1200, 0.55, false); ok && c.nearbySelf > 0 {
			if act, ok2 := c.tryOnActor(2, aid, ax, ay, false); ok2 {
				return act, true
			}
		}
		if c.bot.MP >= 30 && !botHasBuff(c.bot, 347402, c.nowMS) {
			if aid, ax, ay, _, ok := c.lowestAlly(336, 0.80, false); ok {
				return c.tryOnActor(10, aid, ax, ay, false)
			}
		}
	case 10000085: // Athena Space save / E shield
		if aid, ax, ay, _, ok := c.lowestAlly(480, 0.32, true); ok && c.nearbySelf > 0 && !targetHasBuff(c.bs, aid, 359301, c.nowMS) {
			if act, ok2 := c.tryOnActor(2, aid, ax, ay, false); ok2 {
				return act, true
			}
		}
		if aid, ax, ay, _, ok := c.lowestAlly(480, 0.72, true); ok && !targetHasBuff(c.bs, aid, 359201, c.nowMS) {
			return c.tryOnActor(1, aid, ax, ay, false)
		}
	case 10000034: // Hulk Space shield
		if !botHasBuff(c.bot, 308601, c.nowMS) && (c.hpRatio < 0.45 || (c.hpRatio < 0.80 && c.nearbySelf > 0)) {
			return c.trySelf(2, false)
		}
	case 10000081: // Sword God R cleanse + energy
		if control || (c.bot.MP < 25 && c.dist < 840) {
			return c.trySelf(10, false)
		}
	case 10000077: // Zoro R deflect incoming
		if !botHasBuff(c.bot, 351401, c.nowMS) && c.incoming {
			return c.trySelf(10, false)
		}
	case 10000105: // Fire God R shield
		if !botHasBuff(c.bot, 380401, c.nowMS) && c.incoming {
			return c.trySelf(10, false)
		}
	case 10000088: // Gilgamesh R armor
		if !botHasBuff(c.bot, 362401, c.nowMS) && (c.incoming || (!c.retreat && c.nearbySelf > 0)) {
			return c.trySelf(10, false)
		}
	case 10000048, 10000030, 10000114: // Stealth E escape/approach
		if !BotHoldStealth(c.bs, c.bot, c.cfg, c.dist, c.targetIsObj, c.retreat, c.nowMS) {
			if c.retreat || c.incoming {
				return c.trySelf(1, false)
			}
		}
	case 10000059: // Phoenix Space egg
		if c.hpRatio < 0.55 && (c.nearbySelf == 0 || c.hpRatio < 0.25) {
			return c.trySelf(2, false)
		}
	case 10000070: // Deadpool R rescue
		if !botHasBuff(c.bot, 344101, c.nowMS) && c.hpRatio < 0.45 && (c.incoming || c.nearbySelf > 0) {
			return c.trySelf(10, false)
		}
	case 10000076: // Kaneki Space survival buff
		if !botHasBuff(c.bot, 350301, c.nowMS) && (c.hpRatio < 0.65 || (control && c.nearbySelf > 0)) {
			return c.trySelf(2, false)
		}
	case 10000064: // Ichigo Bankai cleanse
		if !botHasBuff(c.bot, 339308, c.nowMS) && (control || (c.bot.MP < 70 && c.nearbySelf > 0)) {
			return c.trySelf(2, false)
		}
	case 10000061: // Angel E/Space heal
		if !botHasBuff(c.bot, 336401, c.nowMS) {
			if _, _, _, _, ok := c.lowestAlly(240, 0.60, true); ok || (c.hpRatio < 0.45 && c.nearbySelf > 0) {
				if act, ok2 := c.trySelf(2, false); ok2 {
					return act, true
				}
			}
			if _, _, _, _, ok := c.lowestAlly(336, 0.85, true); ok || c.hpRatio < 0.85 {
				return c.trySelf(1, false)
			}
		}
	case 10000093: // Sasuke R stealth defense
		if !botHasBuff(c.bot, 368403, c.nowMS) && !botHasBuff(c.bot, 368401, c.nowMS) && c.nearbySelf > 0 && c.hpRatio < 0.70 {
			return c.trySelf(10, false)
		}
	case 10000092: // Hades: Python bot_ai12 low HP switches out of melee into ranged form
		if !botHasBuff(c.bot, 367303, c.nowMS) && botHasAnyBuff(c.bot, c.nowMS, 367113, 367124, 367401) && c.hpRatio < 0.28 {
			return c.trySelf(10, false)
		}
	case 10000083: // Doctor Strange: Python bot_ai16 returns via E2 when shadow active & hp < 0.40
		if c.hpRatio < 0.40 || c.retreat {
			return c.tryStrangeShadowReturn()
		}
	case 10000090: // Natsu Space aura
		if c.hpRatio < 0.50 {
			return c.trySelf(2, false)
		}
	case 10000052: // Pumpkin E heal
		if aid, ax, ay, _, ok := c.lowestAlly(480, 0.60, true); ok {
			return c.tryOnActor(1, aid, ax, ay, false)
		}
	case 10000035: // Pegasus E vanish
		if (c.retreat || c.hpRatio < 0.40 || c.incoming) && c.nearbySelf > 0 {
			return c.trySelf(1, false)
		}
	case 10000080: // Doraemon E heal
		if aid, ax, ay, _, ok := c.lowestAlly(480, 0.65, true); ok && !targetHasBuff(c.bs, aid, 354209, c.nowMS) {
			return c.tryOnActor(1, aid, ax, ay, false)
		}
	case 10000054: // Noel E/R heal ally
		if aid, ax, ay, _, ok := c.lowestAlly(600, 0.65, true); ok {
			if act, ok2 := c.tryOnActor(1, aid, ax, ay, false); ok2 {
				return act, true
			}
			return c.tryOnActor(10, aid, ax, ay, false)
		}
	case 10000115: // Daredevil Space stun cleanse
		if (control || c.retreat) && (c.nearbySelf > 0 || c.incoming) && c.hpRatio > 0.20 && !botHasBuff(c.bot, 391307, c.nowMS) {
			return c.trySelf(2, false)
		}
	case 10000084: // Zhuge Space fog
		if botHasBuff(c.bot, 358902, c.nowMS) {
			return BotActionChoice{}, false
		}
		if (c.incoming || c.nearbySelf > 0) && c.hpRatio < 0.50 {
			if act, ok := c.trySelf(2, false); ok {
				return act, true
			}
		}
	case 10000055: // Kakashi Kamui Space defensive save
		if c.hpRatio < 0.45 && (c.nearbySelf > 0 || c.incoming) && c.bot.MP >= 75 {
			return c.trySelf(2, false)
		}
	case 10000113: // Time Goddess Space shield / R guardian / basic heal
		if aid, ax, ay, r, ok := c.lowestAlly(480, 0.80, true); ok {
			if r < 0.65 && !targetHasBuff(c.bs, aid, 389301, c.nowMS) {
				if act, ok2 := c.tryOnActor(2, aid, ax, ay, false); ok2 {
					return act, true
				}
			}
			if r < 0.70 {
				if act, ok2 := c.tryOnActor(10, aid, ax, ay, false); ok2 {
					return act, true
				}
			}
		}
		if aid, ax, ay, _, ok := c.lowestAlly(720, 0.80, false); ok && c.bot.MP >= 20 {
			return c.tryOnActor(0, aid, ax, ay, false)
		}
	}

	// Reactive evade Space for dash/buff tanks when skill projectile incoming
	if c.incoming && !c.retreat && c.evX != 0 && c.evY != 0 {
		sk2 := c.cfg.Skills[1]
		if (sk2.Type == "dash" || sk2.Type == "buff") && botCanAttemptSlot(c.bs, c.nav, c.botID, c.bot, c.cfg, 2, false, c.nowMS) {
			c.markAttempt(2)
			return BotActionChoice{SlotNo: 2, TargetID: c.botID, DestX: c.evX, DestY: c.evY, Valid: true}, true
		}
	}

	return BotActionChoice{}, false
}

// chooseBotCombatAction selects the highest-priority tactical combat cast (including empowered basic slot 0)
// for all 91 tanks matching Python bot_ai01..20 + base 5 kits.
func chooseBotCombatAction(c *botKitCtx) (BotActionChoice, bool) {
	if c.targetID == 0 {
		return BotActionChoice{}, false
	}
	tank := c.bot.TankID
	basicRange := BotBasicRange(c.bs, c.bot, c.cfg, c.nowMS)
	empowered := func(buff uint32) (BotActionChoice, bool) {
		if !c.retreat && botHasBuff(c.bot, buff, c.nowMS) && c.dist <= basicRange && c.clearShot {
			return c.trySkill(0, basicRange, true, false)
		}
		return BotActionChoice{}, false
	}

	switch tank {
	// --- Base 5 ---
	case 10000019: // Gundam
		if c.dist < 270 || c.retreat {
			if a, ok := c.trySkill(10, 560, true, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 560, false, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.targetHP < 0.65 {
			if a, ok := c.trySkill(2, 650, true, false); ok {
				return a, true
			}
		}
	case 10000001: // Iron Man
		if c.targetCC || c.targetHP < 0.60 {
			if a, ok := c.trySkill(10, 650, true, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 650, true, false); ok {
			return a, true
		}
		if !c.retreat && c.nearbySelf > 0 {
			return c.trySkill(2, 550, false, false)
		}
	case 10000056: // Quan Vũ
		if c.targetHP < 0.30 {
			if a, ok := c.trySkill(2, 288, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 216, false, false); ok {
			return a, true
		}
		if botHasBuff(c.bot, 331205, c.nowMS) { // Quan Vũ E2 unlock template (không dùng nhầm 332204 của Dracula)
			if a, ok := c.trySkill(1, 480, true, true); ok {
				return a, true
			}
		}
		if c.retreat || c.dist > 200 {
			return c.tryMobility(1, 480, false, false, c.retreat)
		}
	case 10000031: // Captain
		if c.hpRatio < 0.65 || c.nearbySelf >= 2 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 480, false, false); ok {
			return a, true
		}
		if aid, ax, ay, _, ok := c.lowestAlly(600, 0.85, false); ok {
			return c.tryOnActor(10, aid, ax, ay, false)
		}
		if c.hpRatio < 0.70 || c.nearbySelf >= 1 {
			return c.trySelf(10, false)
		}
		return BotActionChoice{}, false
	case 10000065: // Mermaid
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 620, false, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.retreat {
			return c.trySkill(2, 750, false, false)
		}

	// --- AI01 ---
	case 10000003: // Panda
		if c.dist <= 192 {
			if a, ok := c.trySelf(1, false); ok {
				return a, true
			}
		}
		if !c.retreat {
			if a, ok := c.trySkill(2, 336, false, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 300) || (!c.retreat && c.dist > 210 && c.dist < 450) {
			return c.tryMobility(10, 336, true, false, c.retreat)
		}
	case 10000029: // Chopper
		if c.dist < 300 || c.retreat || c.cluster >= 2 {
			return c.trySkill(10, 550, true, false)
		}
	case 10000032: // Teddy Bear
		if c.cluster >= 2 || c.targetHP < 0.65 || c.retreat || c.dist < 360 {
			return c.trySkill(2, 528, false, false)
		}
	case 10000041: // Legolas
		if c.retreat || c.dist < 280 || c.cluster >= 2 {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		if c.targetCC || c.cluster >= 2 || c.targetHP < 0.60 {
			if a, ok := c.trySkill(10, 600, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 600, false, false)
	case 10000063: // Thach Sanh
		if botHasBuff(c.bot, 338106, c.nowMS) {
			return BotActionChoice{}, false
		}
		if c.retreat || c.dist < 250 || !c.bs.canMoveLocked(c.botID, c.nowMS) || !canCastSlotLocked(c.bot, 0, c.nowMS) {
			if a, ok := c.tryMobility(10, 264, true, false, true); ok {
				return a, true
			}
		}
		if (!c.retreat || c.hpRatio < 0.75) && c.dist <= BotBasicRange(c.bs, c.bot, c.cfg, c.nowMS) {
			if !botHasBuff(c.bot, 338302, c.nowMS) {
				if a, ok := c.trySelf(2, false); ok {
					return a, true
				}
			}
		}
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
		return BotActionChoice{}, false

	// --- AI02 ---
	case 10000002: // Groot
		if c.dist <= 192 && !botHasBuff(c.bot, 416401, c.nowMS) {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 480, true, false); ok {
			return a, true
		}
		if c.targetHP < 0.55 || c.cluster >= 2 {
			return c.trySkill(2, 360, false, false)
		}
	case 10000037: // Hulu
		if !c.retreat && c.dist <= 650 {
			return c.trySkill(10, 336, false, false)
		}
	case 10000073: // Baymax
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
	case 10000085: // Athena
		if c.bot.MP >= 100 || c.targetHP < 0.65 || c.retreat {
			return c.trySkill(10, 600, false, false)
		}

	// --- AI03 ---
	case 10000039: // Thor
		if c.hasMark(313132) || c.retreat || c.cluster >= 2 || c.dist < 320 {
			if a, ok := c.trySkill(10, 600, true, false); ok {
				return a, true
			}
		}
		if c.cluster >= 2 || c.targetCC || c.targetHP < 0.55 {
			if a, ok := c.trySkill(2, 700, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 600, false, false)
	case 10000047: // Pikachu
		if c.dist <= 230 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 300) || (!c.retreat && c.dist > 270 && c.dist < 540) {
			if a, ok := c.tryMobility(1, 360, true, false, c.retreat); ok {
				return a, true
			}
		}
		if c.hasMark(321123, 321124) || c.retreat || c.cluster >= 2 {
			return c.trySkill(10, 600, false, false)
		}
	case 10000043: // Thanh Giong
		if !botHasBuff(c.bot, 317402, c.nowMS) && c.dist <= basicRange {
			if a, ok := c.trySkill(10, 552, true, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 480, false, false); ok {
			return a, true
		}
		if !c.retreat && (c.targetHP < 0.55 || c.cluster >= 2 || c.targetCC) {
			return c.trySkill(2, 940, false, false)
		}
	case 10000069: // Scorpion
		if c.targetHP < 0.55 || c.cluster >= 2 || (c.dist < 360 && (c.retreat || c.hpRatio < 0.55)) {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 480, true, false); ok {
			return a, true
		}
		if !botHasBuff(c.bot, 343201, c.nowMS) && c.dist <= basicRange {
			return c.trySelf(1, false)
		}
	case 10000089: // Star Lord
		if !c.retreat || c.hpRatio < 0.50 {
			if c.dist <= 270 {
				if a, ok := c.trySelf(2, false); ok {
					return a, true
				}
			}
		}
		if (c.retreat && c.dist < 300) || (!c.retreat && c.dist > 300 && c.dist < 600) {
			if a, ok := c.tryMobility(10, 408, false, false, c.retreat); ok {
				return a, true
			}
		}
		return c.trySkill(1, 600, true, false)

	// --- AI04 ---
	case 10000034: // Hulk
		if c.dist <= 190 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 320) || (!c.retreat && c.dist > 220 && c.dist < 550) {
			return c.tryMobility(1, 408, false, false, c.retreat)
		}
	case 10000036: // Wukong
		if a, ok := empowered(310111); ok {
			return a, true
		}
		if c.dist <= 210 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 320) || (!c.retreat && c.dist > 220 && c.dist < 560) {
			if a, ok := c.tryMobility(1, 384, true, false, c.retreat); ok {
				return a, true
			}
		}
		if c.retreat && c.dist < 260 {
			return c.tryMobility(2, 264, false, true, true)
		}
		if !c.retreat && c.dist <= 430 && (c.cluster >= 2 || c.targetHP < 0.55 || c.dist < 200) {
			return c.tryMobility(2, 264, false, true, false)
		}
	case 10000046: // Luffy
		if !c.retreat || botHasBuff(c.bot, 320101, c.nowMS) {
			if a, ok := c.trySkill(2, 335, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 350, true, false)
	case 10000066: // Edwina
		if c.retreat || (c.dist < 300 && c.hpRatio < 0.45) {
			if a, ok := c.tryMobility(10, 336, true, false, true); ok {
				return a, true
			}
		} else if c.dist > 200 && c.dist < 520 {
			if a, ok := c.tryMobility(10, 336, true, false, false); ok {
				return a, true
			}
		}
		if c.dist <= 200 && c.bot.MP >= 30 {
			if a, ok := c.trySelf(1, false); ok {
				return a, true
			}
		}
		if c.cluster >= 2 || c.targetHP < 0.65 || c.hpRatio < 0.65 || c.bot.MP < 40 {
			return c.trySkill(2, 590, true, false)
		}
	case 10000103: // Ox King
		if c.dist <= 235 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 320) || (!c.retreat && c.dist > 210 && c.dist < 520) {
			if a, ok := c.tryMobility(1, 408, false, false, c.retreat); ok {
				return a, true
			}
		}
		if c.cluster >= 2 || c.targetHP < 0.60 || c.retreat || c.dist < 300 {
			return c.trySkill(2, 680, false, false)
		}

	// --- AI05 ---
	case 10000067: // Zhao Yun
		if a, ok := c.trySkill(10, 225, false, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.retreat || c.targetHP < 0.55 {
			if a, ok := c.trySkill(2, 470, false, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 320) || (!c.retreat && c.dist > 240 && c.dist < 500) {
			return c.tryMobility(1, 360, true, false, c.retreat)
		}
	case 10000075: // Lu Bu (recast E2, empowered basic, E dash, Space blink, R pierce)
		secondE := botHasBuff(c.bot, 349204, c.nowMS)
		if secondE && c.dist <= 160 {
			if a, ok := c.trySkill(1, 160, false, true); ok {
				return a, true
			}
		}
		if a, ok := empowered(349111); ok {
			return a, true
		}
		if !c.retreat && c.dist <= 160 {
			if a, ok := c.trySkill(1, 160, false, false); ok {
				return a, true
			}
		}
		if !secondE && ((c.retreat && c.dist < 320) || (!c.retreat && c.dist > 180 && c.dist < 390)) {
			if a, ok := c.tryMobility(1, 240, false, true, c.retreat); ok {
				return a, true
			}
		}
		if c.retreat || c.cluster >= 2 || c.targetHP < 0.55 {
			if a, ok := c.tryMobility(2, 720, false, true, c.retreat); ok {
				return a, true
			}
		}
		return c.trySkill(10, 480, true, false)
	case 10000077: // Zoro
		if (c.hasMark(351112) || botHasBuff(c.bot, 351204, c.nowMS)) && c.dist <= 330 && c.clearShot {
			if a, ok := c.trySkill(0, basicRange, true, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 360) || (!c.retreat && c.dist > 280 && c.dist < 600) {
			if a, ok := c.tryMobility(1, 456, true, true, c.retreat); ok {
				return a, true
			}
		}
		return c.trySkill(2, 480, false, false)
	case 10000081: // Sword God
		if (c.retreat && c.dist < 450) || c.dist < 196 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if c.hasMark(355202) || c.targetHP < 0.50 {
			if a, ok := c.trySkill(2, 1200, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 820, false, false)
	case 10000096: // Kirito
		if a, ok := empowered(371121); ok {
			return a, true
		}
		if c.dist <= 210 && (!c.retreat || c.hpRatio < 0.50) {
			if a, ok := c.trySkill(2, 210, false, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 350) || (!c.retreat && c.dist > 230 && c.dist < 490) {
			if a, ok := c.tryMobility(1, 336, true, false, c.retreat); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 350) || (!c.retreat && c.dist > 210 && c.dist < 450) {
			return c.tryMobility(10, 360, false, true, c.retreat)
		}
	case 10000099: // Mulan
		if a, ok := c.trySkill(10, 470, false, false); ok {
			return a, true
		}
		if (c.retreat && c.dist < 320) || (!c.retreat && c.dist > 210 && c.dist < 500) {
			if a, ok := c.tryMobility(1, 360, true, false, c.retreat); ok {
				return a, true
			}
		}
		if !c.retreat && c.dist < 430 && (c.cluster >= 2 || c.dist < 230) {
			return c.trySkill(2, 430, false, false)
		}

	// --- AI06 ---
	case 10000045: // Sponge
		if c.dist <= 288 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 420, true, false)
	case 10000074: // Diao Chan
		if (c.retreat && c.dist < 360) || (!c.retreat && c.dist > 240 && c.dist < 600) {
			if a, ok := c.tryMobility(1, 360, true, false, c.retreat); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 480, false, false); ok {
			return a, true
		}
		return c.trySkill(2, 480, false, false)
	case 10000107: // Hikari
		if c.dist <= 400 && (c.cluster >= 2 || c.targetHP < 0.50) {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		return c.trySkill(1, 600, true, false)
	case 10000086: // Fox / Nine-Tails
		if (c.retreat && c.dist < 360) || (!c.retreat && c.dist > 240 && c.dist < 550) {
			if a, ok := c.tryMobility(2, 336, false, true, c.retreat); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 480, false, false); ok {
			return a, true
		}
		return c.trySkill(1, 600, true, false)
	case 10000106: // Elsa
		if c.dist < 300 && (c.retreat || c.dist < 200) {
			if a, ok := c.trySkill(1, 350, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		if !c.retreat && (c.cluster >= 2 || c.targetCC) {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 350, false, false)
	case 10000079: // Thủy Tinh
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		if !botHasBuff(c.bot, 353501, c.nowMS) {
			if a, ok := c.trySkill(1, 580, false, false); ok {
				return a, true
			}
		}
		if c.cluster >= 2 || c.targetCC || c.hpRatio < 0.65 {
			return c.trySkill(2, 600, false, false)
		}

	// --- AI07 ---
	case 10000105: // Fire God
		if (c.retreat && c.dist < 360) || (!c.retreat && c.dist > 220 && c.dist < 600) {
			if a, ok := c.tryMobility(1, 480, false, false, c.retreat); ok {
				return a, true
			}
		}
		if c.dist <= 250 && !botHasBuff(c.bot, 380401, c.nowMS) {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if !c.retreat || c.dist < 160 {
			return c.trySkill(2, 240, false, false)
		}
	case 10000112: // Chu Du
		if a, ok := c.trySkill(1, 480, false, false); ok {
			return a, true
		}
		if !c.retreat && c.bot.MP >= 30 {
			if a, ok := c.trySkill(10, 450, false, false); ok {
				return a, true
			}
		}
		if c.cluster >= 2 || c.targetHP < 0.45 {
			return c.trySelf(2, false)
		}
	case 10000058: // Medusa
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 460, false, false); ok {
			return a, true
		}
		if c.bot.MP >= 50 && (c.cluster >= 2 || c.dist <= 420) {
			return c.trySkill(2, 570, true, false)
		}
	case 10000088: // Gilgamesh
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
		if !c.retreat && (c.cluster >= 2 || c.dist <= 600) {
			return c.trySkill(2, 800, false, false)
		}
	case 10000098: // Sima Yi
		if a, ok := c.trySkill(10, 360, false, false); ok {
			return a, true
		}
		if c.targetHP < 0.45 || c.cluster >= 2 {
			if a, ok := c.trySkill(2, 720, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 600, true, false)

	// --- AI08 ---
	case 10000008: // Spider Man
		if a, ok := empowered(303113); ok {
			return a, true
		}
		if c.dist <= 270 && (!c.retreat || c.dist < 180) {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 300) || (!c.retreat && c.dist > 230 && c.dist < 520) {
			if a, ok := c.tryMobility(1, 360, true, false, c.retreat); ok {
				return a, true
			}
		}
		return c.trySkill(10, 600, true, false)
	case 10000100: // Black Panther
		if c.cluster >= 2 || c.targetHP < 0.60 {
			if a, ok := c.trySkill(2, 240, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 408, false, false); ok {
			return a, true
		}
		if (c.retreat && c.dist < 320) || (!c.retreat && c.dist > 240 && c.dist < 550) {
			return c.tryMobility(1, 408, true, false, c.retreat)
		}
	case 10000078: // Mikasa
		if c.dist <= 144 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if c.retreat || c.dist > 190 {
			return c.tryMobility(1, 480, true, false, c.retreat)
		}
	case 10000110: // Aquaman
		if a, ok := c.trySkill(10, 192, false, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.dist < 210 || c.incoming {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 350) || (!c.retreat && c.dist > 300 && c.dist < 630) {
			return c.tryMobility(1, 480, true, false, c.retreat)
		}
	case 10000111: // Tsubasa
		if a, ok := c.trySkill(10, 570, true, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.targetHP < 0.60 || c.dist < 420 {
			if a, ok := c.trySkill(2, 660, true, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 380) || (!c.retreat && c.dist > 280 && c.dist < 500 && c.incoming) {
			return c.tryMobility(1, 300, true, false, c.retreat)
		}

	// --- AI09 ---
	case 10000048: // Assassin
		if !c.retreat && botHasBuff(c.bot, 322302, c.nowMS) && c.dist <= 300 {
			if !c.hasMark(322404) {
				if a, ok := c.trySkill(10, 600, true, false); ok {
					return a, true
				}
			}
			return c.trySkill(2, 300, false, true)
		}
		if (c.retreat && c.dist < 420) || (!c.retreat && c.dist > 320 && c.dist < 550) {
			if a, ok := c.tryMobility(2, 240, true, false, c.retreat); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, true, false); ok {
			return a, true
		}
		if !botHasBuff(c.bot, 322201, c.nowMS) && !c.retreat && c.dist > 180 && c.dist <= 300 {
			return c.trySelf(1, false)
		}
	case 10000030: // Dark Knight
		if c.dist <= 240 {
			if a, ok := c.trySkill(2, 240, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(10, 600, true, false)
	case 10000071: // Joker
		if (c.retreat && c.dist < 450) || (c.dist < 230 && (c.incoming || c.hpRatio < 0.65)) {
			if a, ok := c.tryMobility(10, 336, false, true, true); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 600, true, false); ok {
			return a, true
		}
		if c.targetHP < 0.65 || c.cluster >= 2 {
			return c.trySkill(2, 650, false, false)
		}
	case 10000114: // Night Wing
		if a, ok := empowered(390204); ok {
			return a, true
		}
		if c.targetHP < 0.65 || c.hpRatio < 0.65 || c.dist < 320 {
			if a, ok := c.trySkill(2, 480, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 408, false, false); ok {
			return a, true
		}
		if !botHasAnyBuff(c.bot, c.nowMS, 390201, 390304) && c.dist <= 280 {
			return c.trySelf(1, false)
		}
	case 10000108: // Shadowblade
		if a, ok := empowered(383203); ok {
			return a, true
		}
		if c.dist <= 216 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 450) || (!c.retreat && c.dist > 260 && c.dist < 650) {
			if a, ok := c.tryMobility(2, 720, false, false, c.retreat); ok {
				return a, true
			}
		}
		if c.retreat || c.dist > 240 || !botHasBuff(c.bot, 383203, c.nowMS) {
			return c.tryMobility(1, 240, false, true, c.retreat)
		}

	// --- AI10 ---
	case 10000038: // Ghost Rider
		if c.dist <= 192 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if !c.retreat {
			if a, ok := c.trySkill(2, 264, false, false); ok {
				return a, true
			}
		}
		if c.dist > 192 {
			return c.trySkill(1, 600, true, false)
		}
	case 10000059: // Phoenix
		if c.dist <= 192 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		if (c.retreat && c.dist < 500) || (!c.retreat && c.dist > 260 && c.dist < 600) {
			return c.tryMobility(1, 432, true, botHasBuff(c.bot, 334232, c.nowMS), c.retreat)
		}
	case 10000070: // Deadpool
		if !c.retreat && botHasBuff(c.bot, 344212, c.nowMS) && c.hasMark(344211) {
			if a, ok := c.trySkill(1, 600, false, true); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(2, 168, false, false); ok {
			return a, true
		}
		if !botHasBuff(c.bot, 344212, c.nowMS) {
			return c.trySkill(1, 600, true, false)
		}
	case 10000076: // Kaneki
		if c.hpRatio < 0.20 && !botHasBuff(c.bot, 350301, c.nowMS) {
			return BotActionChoice{}, false
		}
		if a, ok := c.trySkill(10, 408, false, false); ok {
			return a, true
		}
		return c.trySkill(1, 480, false, false)

	// --- AI11 ---
	case 10000051: // Son Tinh
		if c.hpRatio < 0.60 || c.cluster >= 2 || c.dist < 220 {
			if a, ok := c.tryMobility(2, 480, false, true, c.retreat); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, basicRange, true, false); ok {
			return a, true
		}
		return c.trySkill(10, 480, false, false)
	case 10000042: // Songoku (rework)
		if botHasBuff(c.bot, 316311, c.nowMS) {
			if !c.retreat && c.dist <= 432 {
				if a, ok := c.trySkill(10, 432, false, false); ok {
					return a, true
				}
				if a, ok := c.trySkill(1, 432, false, false); ok {
					return a, true
				}
			}
			if c.targetHP < 0.55 || c.dist > 432 || !c.retreat {
				if a, ok := c.trySkill(2, 1000, false, false); ok {
					return a, true
				}
			}
		} else {
			if c.dist <= 300 || (c.hpRatio < 0.45 && c.incoming) {
				if a, ok := c.trySelf(2, false); ok {
					return a, true
				}
			}
			if !c.retreat && c.dist <= 432 {
				if a, ok := c.trySkill(10, 432, false, false); ok {
					return a, true
				}
				if a, ok := c.trySkill(1, 432, false, false); ok {
					return a, true
				}
			}
		}
	case 10000064: // Ichigo
		if a, ok := empowered(339111); ok {
			return a, true
		}
		if botHasBuff(c.bot, 339303, c.nowMS) && !c.retreat {
			if a, ok := c.trySkill(2, 600, false, true); ok {
				return a, true
			}
		}
		if !c.retreat && c.dist > 180 && c.dist <= 432 && !c.hasMark(339210) {
			if a, ok := c.trySkill(1, 432, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		if !botHasBuff(c.bot, 339308, c.nowMS) {
			return c.trySelf(2, false)
		}
	case 10000062: // Optimus Prime
		if c.bot.MP >= 100 && !botHasBuff(c.bot, 8190311, c.nowMS) && c.dist <= 216 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 480, false, false); ok {
			return a, true
		}
		return c.trySkill(1, 480, false, false)
	case 10000082: // Nezha
		if c.hpRatio < 0.65 || c.dist < 380 || c.cluster >= 2 {
			if a, ok := c.tryMobility(2, 720, false, true, c.retreat); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 480, true, false); ok {
			return a, true
		}
		return c.trySkill(10, 480, false, false)

	// --- AI12 ---
	case 10000061: // Angel
		if botHasBuff(c.bot, 336401, c.nowMS) {
			if a, ok := c.trySelf(2, false); ok && c.dist <= 216 {
				return a, true
			}
			return c.trySkill(1, 408, false, false)
		}
		if c.dist <= 336 {
			if a, ok := c.trySelf(1, false); ok {
				return a, true
			}
		}
		if !c.retreat && c.hpRatio > 0.65 && c.dist > 240 && c.dist < 550 {
			return c.tryMobility(10, 360, true, false, false)
		}
	case 10000092: // Hades
		if botHasAnyBuff(c.bot, c.nowMS, 367113, 367124, 367401) {
			if !c.retreat && c.dist <= 192 {
				if a, ok := c.trySkill(1, 192, false, false); ok {
					return a, true
				}
			}
			if c.retreat || c.dist > 360 {
				if a, ok := c.trySelf(10, false); ok {
					return a, true
				}
			}
		} else {
			if a, ok := c.trySkill(1, 480, true, false); ok {
				return a, true
			}
			if !c.retreat && c.dist <= 180 && c.hpRatio > 0.35 {
				if a, ok := c.trySelf(10, false); ok {
					return a, true
				}
			}
		}
		if !c.retreat && !c.targetIsObj && c.dist > 180 && c.dist <= 480 && (c.hasMark(367203, 367204, 367205, 367206) || c.cluster >= 2 || c.targetHP < 0.50) {
			return c.trySkill(2, 480, false, false)
		}
	case 10000044: // Naruto
		if a, ok := empowered(318201); ok {
			return a, true
		}
		if a, ok := c.trySkill(1, basicRange, true, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.targetHP < 0.65 || c.dist < 420 {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		if c.retreat || (c.dist > 190 && c.dist <= 480) {
			return c.tryMobility(10, 480, false, false, c.retreat)
		}
	case 10000093: // Sasuke
		if botHasBuff(c.bot, 368404, c.nowMS) && !c.retreat {
			for eid, es := range c.bs.States {
				if !es.Alive || es.Camp == c.bot.Camp {
					continue
				}
				epos := c.positions[eid]
				if epos == nil || math.Hypot(float64(epos.X-c.bpos.X), float64(epos.Y-c.bpos.Y)) > 720 {
					continue
				}
				if c.bs.HasBuffFromCaster(eid, 368405, c.botID, c.nowMS) {
					if a, ok := c.tryOnActor(10, eid, epos.X, epos.Y, true); ok {
						return a, true
					}
				}
			}
			if a, ok := c.trySkill(10, 720, false, true); ok {
				return a, true
			}
		}
		if botHasBuff(c.bot, 368304, c.nowMS) {
			if a, ok := c.trySkill(2, 600, false, true); ok {
				return a, true
			}
		} else if !botHasBuff(c.bot, 368301, c.nowMS) && c.bot.MP >= 100 && (c.dist <= 192 || (c.nearbySelf >= 2 && c.hpRatio < 0.60)) {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if c.retreat || (c.dist > 200 && c.dist <= 560) {
			return c.tryMobility(1, 432, true, false, c.retreat)
		}

	// --- AI13 ---
	case 10000049: // Transformer
		if c.hasMark(324413) {
			if a, ok := c.trySkill(2, 960, false, false); ok {
				return a, true
			}
		}
		if c.hasMark(324203) {
			if a, ok := c.trySkill(10, 720, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 720, true, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 720, true, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.targetHP < 0.50 {
			return c.trySkill(2, 960, false, false)
		}
	case 10000053: // Superman
		if c.dist <= 240 {
			if a, ok := c.trySkill(2, 240, false, false); ok {
				return a, true
			}
		}
		if c.retreat || (c.dist > 200 && c.dist <= 560) {
			return c.tryMobility(1, 480, false, false, c.retreat)
		}
	case 10000090: // Natsu
		if !botHasBuff(c.bot, 365301, c.nowMS) && c.dist <= 300 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 528, true, false); ok {
			return a, true
		}
		if c.retreat || (c.dist > 170 && c.dist <= 480) {
			return c.tryMobility(10, 336, false, false, c.retreat)
		}
	case 10000104: // Falcon
		if c.retreat {
			if a, ok := c.tryMobility(1, 336, false, false, true); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		if !c.hasMark(379302) && c.bot.MP >= 30 {
			if a, ok := c.trySkill(2, 550, true, false); ok {
				return a, true
			}
		}
		if !c.retreat {
			return c.tryMobility(1, 336, false, false, false)
		}
	case 10000102: // Saitama
		if a, ok := c.trySkill(10, 360, false, false); ok {
			return a, true
		}
		if !c.retreat && c.bot.MP >= 60 {
			if a, ok := c.trySkill(2, 540, false, false); ok {
				return a, true
			}
		}
		if c.retreat || (c.dist > 280 && c.dist <= 540) {
			return c.tryMobility(1, 480, true, false, c.retreat)
		}

	// --- AI14 ---
	case 10000033: // Peashooter
		if botHasBuff(c.bot, 307301, c.nowMS) && c.retreat {
			return c.trySelf(2, true)
		}
		if a, ok := c.trySkill(10, 480, true, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(1, 360, false, false); ok {
			return a, true
		}
		if !c.retreat && c.hpRatio >= 0.40 && c.bot.MP >= 60 && !botHasBuff(c.bot, 307301, c.nowMS) {
			return c.trySelf(2, false)
		}
	case 10000101: // Sniper
		if c.retreat || c.dist < 360 {
			if a, ok := c.trySkill(1, 720, true, false); ok {
				return a, true
			}
		}
		if !c.retreat {
			if a, ok := c.trySkill(2, 960, true, false); ok {
				return a, true
			}
		}
		if c.dist < 300 {
			return c.trySelf(10, false)
		}
	case 10000052: // Pumpkin
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.dist >= 360 || c.retreat {
			if a, ok := c.trySkill(2, 960, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 480, true, false)
	case 10000060: // Minion
		if !c.retreat {
			if a, ok := c.trySkill(1, 480, false, false); ok {
				return a, true
			}
		}
		if c.cluster >= 2 || c.retreat {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		return c.trySkill(10, 600, true, false)
	case 10000095: // Kurumi
		if c.retreat {
			if a, ok := c.tryMobility(1, 300, false, false, true); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 336, false, false); ok {
			return a, true
		}
		if c.cluster >= 2 || c.retreat || c.targetHP < 0.65 {
			return c.trySkill(2, 600, false, false)
		}

	// --- AI15 ---
	case 10000035: // Pegasus
		if a, ok := c.trySkill(2, 480, true, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 600, true, false); ok {
			return a, true
		}
		if c.dist <= 144 {
			return c.trySelf(1, false)
		}
	case 10000040: // Wolf
		if a, ok := c.trySkill(2, 192, false, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 168, false, false); ok {
			return a, true
		}
		if c.retreat || c.dist > 200 {
			return c.tryMobility(1, 360, true, false, c.retreat)
		}
	case 10000072: // Apocalypse
		if c.dist <= 168 && c.retreat {
			if a, ok := c.trySkill(10, 168, false, false); ok {
				return a, true
			}
		}
		if c.dist >= 360 || c.cluster >= 2 {
			if a, ok := c.trySkill(2, 840, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, true, false); ok {
			return a, true
		}
		return c.trySkill(1, 480, false, false)
	case 10000087: // Erlang Shen
		if c.dist <= 192 && !c.hasMark(361403) {
			if a, ok := c.trySkill(10, 192, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(2, 300, false, false); ok {
			return a, true
		}
		if a, ok := c.trySkill(10, 192, false, false); ok {
			return a, true
		}
		return c.trySkill(1, 720, false, false)

	// --- AI16 ---
	case 10000050: // Time Hunter
		if botHasBuff(c.bot, 325502, c.nowMS) {
			if a, ok := c.trySkill(10, 600, false, true); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 480, false, false); ok {
			return a, true
		}
		if !c.retreat && c.dist <= 264 {
			return c.trySelf(2, false)
		}
	case 10000109: // Stone God
		if a, ok := c.trySkill(10, 480, false, false); ok {
			return a, true
		}
		if !c.retreat {
			return c.trySkill(2, 480, true, false)
		}
	case 10000083: // Doctor Strange
		if c.hasMark(357404) && botHasBuff(c.bot, 357406, c.nowMS) && c.dist <= 600 && c.clearShot {
			if a, ok := c.trySkill(0, 480, true, false); ok {
				return a, true
			}
		}
		if !botHasBuff(c.bot, 357205, c.nowMS) {
			if a, ok := c.tryMobility(1, 600, false, true, c.retreat); ok {
				return a, true
			}
		} else if c.retreat {
			if a, ok := c.tryStrangeShadowReturn(); ok {
				return a, true
			}
		}
		if !c.retreat {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 600, false, false); ok {
			return a, true
		}
		return BotActionChoice{}, false
	case 10000080: // Doraemon
		if c.hasMark(354208) {
			if a, ok := c.trySkill(2, 480, false, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(1, 480, true, false); ok {
			return a, true
		}
		return c.trySkill(2, 480, false, false)

	// --- AI17 ---
	case 10000054: // Noel
		if !c.targetIsObj && c.targetHP > 0.25 && !c.hasMark(329302) && !botHasBuff(c.bot, 329311, c.nowMS) && (c.retreat || c.hpRatio < 0.55 || c.nearbySelf >= 2) {
			if a, ok := c.trySkill(2, 600, true, false); ok {
				return a, true
			}
		}
		if a, ok := c.trySkill(10, 720, false, false); ok {
			return a, true
		}
		if c.hpRatio < 0.65 || c.targetHP < 0.25 {
			return c.trySkill(1, 720, true, false)
		}
	case 10000057: // Dracula
		if !c.targetIsObj && !botHasBuff(c.bot, 332402, c.nowMS) && c.hpRatio+0.20 < c.targetHP {
			if a, ok := c.trySkill(2, 264, false, false); ok {
				return a, true
			}
		}
		if c.dist <= 360 && !botHasBuff(c.bot, 332204, c.nowMS) {
			if a, ok := c.trySelf(1, false); ok {
				return a, true
			}
		}
		if !c.targetIsObj && !c.retreat {
			return c.trySkill(10, 360, false, false)
		}
	case 10000091: // Cao Cao
		if !c.targetIsObj && !c.hasMark(366806) && !c.retreat {
			if a, ok := c.trySkill(2, 264, false, false); ok {
				return a, true
			}
		}
		if c.dist <= 240 {
			if a, ok := c.trySelf(10, false); ok {
				return a, true
			}
		}
		return c.trySkill(1, 480, true, false)
	case 10000115: // Daredevil
		if a, ok := empowered(391111); ok {
			return a, true
		}
		if c.hpRatio <= 0.18 {
			return BotActionChoice{}, false
		}
		if c.dist <= 192 && !botHasBuff(c.bot, 391307, c.nowMS) {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if !c.hasMark(391413) || c.incoming {
			if a, ok := c.trySkill(10, 480, false, false); ok {
				return a, true
			}
		}
		if !c.retreat && c.hpRatio >= 0.45 && c.dist > 192 {
			return c.trySkill(1, 480, true, false)
		}

	// --- AI18 ---
	case 10000084: // Zhuge Liang
		if botHasBuff(c.bot, 358902, c.nowMS) {
			return BotActionChoice{}, false
		}
		if c.bot.MP >= 50 && (c.cluster >= 2 || c.hasMark(358501, 358604) || c.targetHP < 0.60) {
			if a, ok := c.trySkill(2, 600, false, false); ok {
				return a, true
			}
		}
		if c.bot.MP >= 20 && !c.hasMark(358501) {
			if a, ok := c.trySkill(1, 600, false, false); ok {
				return a, true
			}
		}
		if c.bot.MP >= 20 && c.cluster == 0 {
			return c.trySelf(10, false)
		}

	// --- AI19 ---
	case 10000055: // Kakashi
		if a, ok := empowered(330111); ok {
			return a, true
		}
		if c.bot.MP >= 25 && (c.retreat || (c.hpRatio > 0.50 && c.dist > 250)) {
			if a, ok := c.tryMobility(10, 480, false, false, c.retreat); ok {
				return a, true
			}
		}
		if c.bot.MP >= 75 && c.nearbySelf >= 2 {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if !c.targetIsObj {
			return c.trySkill(1, 600, false, false)
		}

	// --- AI20 ---
	case 10000094: // Lac Long Quan (Python bot_ai20)
		if botHasBuff(c.bot, 387301, c.nowMS) {
			if botBuffStacks(c.bot, 387313, c.nowMS) >= 4 || botBuffRemainingMS(c.bot, 387301, c.nowMS) < 1800 || c.targetHP < 0.20 {
				if a, ok := c.trySkill(2, 600, false, true); ok {
					return a, true
				}
			}
		} else if c.dist <= 480 && (!c.retreat || c.dist <= 240) {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if c.dist <= 192 {
			if a, ok := c.trySkill(10, 192, false, false); ok {
				return a, true
			}
		}
		second := botHasBuff(c.bot, 387202, c.nowMS)
		if c.dist > 180 || c.retreat || second {
			dashRange := 192.0
			if second {
				dashRange = 240.0
			}
			return c.tryMobilityEx(1, dashRange, false, false, second, c.retreat)
		}
	case 10000097: // Magneto
		if !botHasBuff(c.bot, 372301, c.nowMS) && (c.cluster >= 2 || c.targetHP < 0.50 || c.dist <= 360) {
			if a, ok := c.trySelf(2, false); ok {
				return a, true
			}
		}
		if !c.hasMark(372202) {
			if a, ok := c.trySkill(1, 600, true, false); ok {
				return a, true
			}
		}
		return c.trySkill(10, 600, false, false)
	case 10000113: // Time Goddess
		if !c.hasMark(389202) {
			if a, ok := c.trySkill(1, 720, true, false); ok {
				return a, true
			}
		}
		if !c.clearShot && c.bot.MP >= 20 {
			return c.trySkill(0, 720, false, false)
		}
	}

	// Generic fallback for any unrecognized tank ID
	for _, slotNo := range []uint8{10, 1, 2} {
		idx := int(slotNo - 1)
		if slotNo == 10 {
			idx = 3
		}
		sk := c.cfg.Skills[idx]
		skRange := float64(sk.Range)
		if skRange <= 0 {
			skRange = 420
		}
		if slotNo == 2 || sk.Type == "buff" || sk.Type == "dash" {
			if c.retreat || c.hpRatio < 0.65 || c.targetHP < 0.45 {
				if a, ok := c.tryMobility(slotNo, math.Min(skRange, 420), true, false, c.retreat); ok {
					return a, true
				}
			}
			continue
		}
		if slotNo == 10 && !c.targetCC && c.targetHP > 0.65 && c.dist > 340 {
			continue
		}
		if a, ok := c.trySkill(slotNo, skRange, sk.Type != "aoe", false); ok {
			return a, true
		}
	}
	return BotActionChoice{}, false
}
