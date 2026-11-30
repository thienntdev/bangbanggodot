package game

import "math"

// EvaluatePointHazard scores tactical danger at (x, y) from incoming enemy bullets
// (with 3x priority on enemy skill/ultimate projectiles), enemy ground traps/warnings
// (e.g. 388311 Chu Du warning), and enemy turret aggro ranges when low HP.
func EvaluatePointHazard(bs *BattleState, botID uint32, bot *MemberState, x, y float64, nowMS int64) float64 {
	if bs == nil || bot == nil {
		return 0
	}
	hazard := projectileRisk(x, y, x, y, bs.Bullets, nowMS, 170) * 2.5

	// Extra penalty for incoming non-basic skill/ultimate projectiles
	for _, b := range bs.Bullets {
		if b.Camp == bot.Camp || b.Basic {
			continue
		}
		bx, by := b.BulletPos(nowMS)
		dx, dy := b.DestX-bx, b.DestY-by
		segLen := math.Hypot(dx, dy)
		if segLen < 1 {
			continue
		}
		proj := ((x-bx)*dx + (y-by)*dy) / segLen
		if proj >= -20 && proj <= segLen+40 {
			perp := math.Abs((x-bx)*dy-(y-by)*dx) / segLen
			if perp < 95 {
				hazard += (95 - perp) * 2.2
			}
		}
	}

	hpRatio := 1.0
	if bot.MaxHP > 0 {
		hpRatio = float64(bot.HP) / float64(bot.MaxHP)
	}

	// Ground traps / timed warning objects (e.g., 388311) & enemy turret aggro ranges
	for _, npc := range bs.NPCs {
		if !npc.Alive || npc.Camp == bot.Camp || npc.Camp == 0 {
			continue
		}
		if npc.Template == 388311 {
			d := math.Hypot(x-float64(npc.X), y-float64(npc.Y))
			if d <= 144 {
				hazard += (144 - d) * 3.0
			}
			continue
		}
		if npc.Type == 4 && hpRatio < 0.55 {
			alert := float64(npc.AlertRange)
			if alert <= 0 {
				alert = 400
			}
			d := math.Hypot(x-float64(npc.X), y-float64(npc.Y))
			if d <= alert+24 {
				hazard += (alert + 24 - d) * 0.35
			}
		}
	}

	return hazard
}

// IncomingSkillThreat checks if an enemy skill/ultimate projectile is about to hit the bot within ~0.45s
// and returns a perpendicular evade destination for dash/shield reactions.
func IncomingSkillThreat(bs *BattleState, bot *MemberState, bpos *MemberPos, nowMS int64) (int16, int16, bool) {
	if bs == nil || bot == nil || bpos == nil {
		return 0, 0, false
	}
	px, py := float64(bpos.X), float64(bpos.Y)
	for _, b := range bs.Bullets {
		if b.Camp == bot.Camp || b.Basic || b.Speed <= 0 {
			continue
		}
		bx, by := b.BulletPos(nowMS)
		dx, dy := b.DestX-bx, b.DestY-by
		segLen := math.Hypot(dx, dy)
		if segLen < 1 {
			continue
		}
		ux, uy := dx/segLen, dy/segLen
		along := (px-bx)*ux + (py-by)*uy
		maxLook := b.Speed * 0.45
		if along < -10 || along > maxLook {
			continue
		}
		perp := (px-bx)*uy - (py-by)*ux
		if math.Abs(perp) <= 65 {
			// Evade perpendicularly away from the projectile line
			side := 1.0
			if perp < 0 {
				side = -1.0
			}
			evX := px + uy*140*side
			evY := py - ux*140*side
			return int16(math.Round(evX)), int16(math.Round(evY)), true
		}
	}
	return 0, 0, false
}

// BotHasClearShot reports whether the line from (x1, y1) to (x2, y2) is free of solid bullet walls.
func BotHasClearShot(bs *BattleState, x1, y1, x2, y2 float64) bool {
	if bs == nil || len(bs.Walls) == 0 {
		return true
	}
	hit, _ := SegmentHitsWall(bs.Walls, x1, y1, x2, y2)
	return !hit
}

// ChooseBotResourceGoal checks if the bot should seek an available Repair Box (iType == 6) when low HP
// or pick up a nearby field drop / air-drop (bs.Drops) within 450px.
// Returns (goalX, goalY, holdPosition, found).
func ChooseBotResourceGoal(bs *BattleState, botID uint32, bot *MemberState, curX, curY float64, isRetreating bool, nowMS int64) (float64, float64, bool, bool) {
	if bs == nil || bot == nil {
		return 0, 0, false, false
	}
	hpRatio := 1.0
	if bot.MaxHP > 0 {
		hpRatio = float64(bot.HP) / float64(bot.MaxHP)
	}

	// 1. Seek nearest ready Repair Box (iType == 6) when low HP
	if (hpRatio < 0.50 || (isRetreating && hpRatio < 0.75)) && (bot.RepairReadyAt == 0 || nowMS >= bot.RepairReadyAt) {
		var bestNPC *MapNPC
		bestDist := 1000.0
		for _, npc := range bs.NPCs {
			if !npc.Alive || npc.Type != 6 {
				continue
			}
			if npc.Camp != 0 && npc.Camp != bot.Camp {
				continue
			}
			if npc.RepairTarget != 0 && npc.RepairTarget != botID {
				continue
			}
			d := math.Hypot(float64(npc.X)-curX, float64(npc.Y)-curY)
			if npc.RepairTarget == botID && d <= 72 {
				// Currently being healed by this box — hold position to finish the 5s heal
				return float64(npc.X), float64(npc.Y), true, true
			}
			if d < bestDist {
				bestDist = d
				bestNPC = npc
			}
		}
		if bestNPC != nil {
			return float64(bestNPC.X), float64(bestNPC.Y), false, true
		}
	}

	// 2. Pick up nearby Air-Drop / Map Drop within 450px
	if len(bs.Drops) > 0 && (!isRetreating || hpRatio >= 0.40) {
		var bestDrop *MapDrop
		bestDist := 450.0
		for _, drop := range bs.Drops {
			if drop == nil {
				continue
			}
			d := math.Hypot(float64(drop.X)-curX, float64(drop.Y)-curY)
			if d < bestDist {
				bestDist = d
				bestDrop = drop
			}
		}
		if bestDrop != nil {
			return float64(bestDrop.X), float64(bestDrop.Y), false, true
		}
	}

	return 0, 0, false, false
}
