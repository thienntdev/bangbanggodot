package game

import (
	"container/heap"
	"fmt"
	"math"
	"sync/atomic"
)

const BotIDMin uint32 = 9000000
const BotIDMax uint32 = 9999999

var nextBotSeq uint32 = BotIDMin

var botNames = []string{
	"AlphaBot", "BravoBot", "ViperAI", "TitanAI",
	"NovaBot", "CobraAI", "PhantomBot", "IronBot",
}

// IsBotID reports whether charID belongs to an AI bot.
func IsBotID(charID uint32) bool {
	return charID >= BotIDMin && charID <= BotIDMax
}

// NextBotID allocates a unique AI bot ID.
func NextBotID() uint32 {
	id := atomic.AddUint32(&nextBotSeq, 1)
	if id >= BotIDMax {
		atomic.StoreUint32(&nextBotSeq, BotIDMin+1)
		return BotIDMin + 1
	}
	return id
}

// BotDisplayName returns a deterministic friendly name for a bot ID.
func BotDisplayName(botID uint32) string {
	return fmt.Sprintf("%s#%d", botNames[int(botID)%len(botNames)], botID%100)
}

// BotTankID picks a deterministic tank template ID for a bot across all 91 tanks.
func BotTankID(botID uint32) uint32 {
	if len(botTankPool) == 0 {
		return 10000019
	}
	idx := int((uint64(botID) * 2654435761) % uint64(len(botTankPool)))
	return botTankPool[idx]
}

// BotMoveEvent is emitted when an AI bot moves.
type BotMoveEvent struct {
	BotID     uint32
	X, Y      int16
	MoveSpeed int16
	Direction uint8
}

// BotNavState tracks Python-style 24px step motion and timing for an AI bot.
type BotNavState struct {
	FloatX, FloatY             float64
	InitPos                    bool
	DirX, DirY                 float64
	SteerLockUntil             int64
	LastSentX, LastSentY       int16
	LastSentAt                 int64
	LastSentDir                uint8
	MotionStartX, MotionStartY int16
	MotionDestX, MotionDestY   int16
	MotionStartAt, MotionEndAt int64
	PrevStepX, PrevStepY       int16
	AStarCooldownUntil         int64
	AStarDir                   uint8
	Moving                     bool
	PrevTargetID               uint32
	PrevTargetX, PrevTargetY   float64
	PrevTargetAt               int64
	TargetVX, TargetVY         float64
	AttemptCD                  [16]int64
}

type astarNode struct {
	x, y     int16
	g, f     float64
	firstDir uint8
	index    int
}

type astarHeap []*astarNode

func (h astarHeap) Len() int           { return len(h) }
func (h astarHeap) Less(i, j int) bool { return h[i].f < h[j].f }
func (h astarHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i]; h[i].index = i; h[j].index = j }
func (h *astarHeap) Push(x any)        { n := x.(*astarNode); n.index = len(*h); *h = append(*h, n) }
func (h *astarHeap) Pop() any {
	old := *h
	n := old[len(old)-1]
	*h = old[:len(old)-1]
	return n
}

// botCanStandStatic checks arena bounds, solid/water walls, and alive NPC walls (used inside A* so it stays fast).
func botCanStandStatic(bs *BattleState, npcWalls []WallRect, x, y float64) bool {
	if bs.MapBounds.Right > bs.MapBounds.Left && bs.MapBounds.Bottom > bs.MapBounds.Top {
		if x < float64(bs.MapBounds.Left)+TankMoveHalf || x > float64(bs.MapBounds.Right)-TankMoveHalf ||
			y < float64(bs.MapBounds.Top)+TankMoveHalf || y > float64(bs.MapBounds.Bottom)-TankMoveHalf {
			return false
		}
	}
	for _, w := range bs.MoveWalls {
		if x >= w.Left-TankMoveHalf && x <= w.Right+TankMoveHalf && y >= w.Top-TankMoveHalf && y <= w.Bottom+TankMoveHalf {
			return false
		}
	}
	for _, w := range npcWalls {
		if x >= w.Left-TankMoveHalf && x <= w.Right+TankMoveHalf && y >= w.Top-TankMoveHalf && y <= w.Bottom+TankMoveHalf {
			return false
		}
	}
	return true
}

// botAStarFirstDir runs lightweight bounded A* on 24px steps (up to 64 expansions) to route around walls without stalling the tick loop.
func botAStarFirstDir(bs *BattleState, npcWalls []WallRect, startX, startY int16, goalX, goalY float64, avoidX, avoidY int16) uint8 {
	type key struct{ x, y int16 }
	pq := &astarHeap{}
	heap.Init(pq)
	bestG := map[key]float64{{startX, startY}: 0}
	heap.Push(pq, &astarNode{
		x: startX, y: startY, g: 0,
		f: math.Hypot(goalX-float64(startX), goalY-float64(startY)), firstDir: 8,
	})
	bestFallbackDir := uint8(8)
	bestFallbackDist := math.Hypot(goalX-float64(startX), goalY-float64(startY))

	const maxExpansions = 64
	expansions := 0
	for pq.Len() > 0 && expansions < maxExpansions {
		cur := heap.Pop(pq).(*astarNode)
		expansions++
		curDist := math.Hypot(goalX-float64(cur.x), goalY-float64(cur.y))
		if cur.firstDir < 8 && curDist < bestFallbackDist {
			bestFallbackDist = curDist
			bestFallbackDir = cur.firstDir
		}
		if curDist <= 34.0 && cur.firstDir < 8 {
			return cur.firstDir
		}
		for dirIdx := uint8(0); dirIdx < 8; dirIdx++ {
			vec := clientStepVecs[dirIdx]
			nx := cur.x + vec[0]*24
			ny := cur.y + vec[1]*24
			if cur.firstDir == 8 && nx == avoidX && ny == avoidY {
				continue
			}
			if !botCanStandStatic(bs, npcWalls, float64(nx), float64(ny)) {
				continue
			}
			stepCost := 24.0
			if vec[0] != 0 && vec[1] != 0 {
				stepCost = 33.94
			}
			ng := cur.g + stepCost
			k := key{nx, ny}
			if prev, ok := bestG[k]; ok && prev <= ng {
				continue
			}
			bestG[k] = ng
			fDir := cur.firstDir
			if fDir == 8 {
				fDir = dirIdx
			}
			h := math.Hypot(goalX-float64(nx), goalY-float64(ny))
			heap.Push(pq, &astarNode{x: nx, y: ny, g: ng, f: ng + h*1.2, firstDir: fDir})
		}
	}
	return bestFallbackDir
}

var clientStepVecs = [8][2]int16{
	{-1, -1}, // 0: NW
	{0, -1},  // 1: N
	{1, -1},  // 2: NE
	{1, 0},   // 3: E
	{1, 1},   // 4: SE
	{0, 1},   // 5: S
	{-1, 1},  // 6: SW
	{-1, 0},  // 7: W
}

// botDirFromVector maps (dx, dy) to the client's 8-way STEPS index (0=NW, 1=N, 2=NE, 3=E, 4=SE, 5=S, 6=SW, 7=W).
func botDirFromVector(dx, dy float64) uint8 {
	if dx == 0 && dy == 0 {
		return 8
	}
	deg := math.Atan2(dx, -dy) * 180.0 / math.Pi
	shifted := math.Mod(math.Mod(deg+22.0, 360.0)+360.0, 360.0)
	return uint8((int(math.Floor(shifted/45.0)) + 1) % 8)
}

// botCanStand checks arena bounds, solid/water walls (padded by TankMoveHalf=36px),
// alive NPC walls, and tank-to-tank separation just like human-controlled tanks.
func botCanStand(bs *BattleState, npcWalls []WallRect, positions map[uint32]*MemberPos, selfID uint32, x, y, curX, curY float64) bool {
	if bs.MapBounds.Right > bs.MapBounds.Left && bs.MapBounds.Bottom > bs.MapBounds.Top {
		if x < float64(bs.MapBounds.Left)+TankMoveHalf || x > float64(bs.MapBounds.Right)-TankMoveHalf ||
			y < float64(bs.MapBounds.Top)+TankMoveHalf || y > float64(bs.MapBounds.Bottom)-TankMoveHalf {
			return false
		}
	}
	for _, w := range bs.MoveWalls {
		if x >= w.Left-TankMoveHalf && x <= w.Right+TankMoveHalf && y >= w.Top-TankMoveHalf && y <= w.Bottom+TankMoveHalf {
			return false
		}
	}
	for _, w := range npcWalls {
		if x >= w.Left-TankMoveHalf && x <= w.Right+TankMoveHalf && y >= w.Top-TankMoveHalf && y <= w.Bottom+TankMoveHalf {
			return false
		}
	}
	const minTankDist = 42.0
	var selfCamp uint8
	if selfState, ok := bs.States[selfID]; ok {
		selfCamp = selfState.Camp
	}
	for eid, es := range bs.States {
		if eid == selfID || !es.Alive || (selfCamp != 0 && es.Camp == selfCamp) {
			continue
		}
		ep := positions[eid]
		if ep == nil {
			continue
		}
		newD := math.Hypot(x-float64(ep.X), y-float64(ep.Y))
		if newD < minTankDist {
			curD := math.Hypot(curX-float64(ep.X), curY-float64(ep.Y))
			if newD <= curD {
				return false
			}
		}
	}
	return true
}

// BotFireEvent is emitted when an AI bot fires a basic shot.
type BotFireEvent struct {
	BotID    uint32
	BulletID uint32
	Template uint32
	StartX   int16
	StartY   int16
	DestX    int16
	DestY    int16
	Speed    int16
}

// BotSkillEvent is emitted when an AI bot fires basic (slot 0) or casts skill E (slot 1), Space (slot 2), or R (slot 10).
type BotSkillEvent struct {
	BotID    uint32
	TankID   uint32
	SlotNo   uint8
	TargetID uint32
	DestX    int16
	DestY    int16
}

// TickBots runs tactical combat AI for all alive bots: bullet dodging, obstacle steering, basic fire, and skill casting.
func (bs *BattleState) TickBots(positions map[uint32]*MemberPos, nowMS int64, nextBulletID func() uint32, setPos func(uint32, int16, int16)) ([]BotMoveEvent, []BotFireEvent, []BotSkillEvent) {
	if bs.IsIntroLocked(nowMS) || bs.Finished {
		return nil, nil, nil
	}
	bs.mu.Lock()
	defer bs.mu.Unlock()

	// Pre-compute team orders for each camp
	teamOrders := make(map[uint8]map[uint32]*TeamOrder)
	for _, c := range []uint8{1, 2} {
		orders := bs.PlanTeamOrders(positions, c, nowMS)
		if orders != nil {
			teamOrders[c] = orders
		}
	}

	var moves []BotMoveEvent
	var fires []BotFireEvent
	var skills []BotSkillEvent
	npcWalls := NPCMovementWalls(bs.NPCs)
	if bs.BotNav == nil {
		bs.BotNav = make(map[uint32]*BotNavState)
	}

	for botID, bot := range bs.States {
		if !IsBotID(botID) || !bot.Alive {
			continue
		}
		bpos := positions[botID]
		if bpos == nil {
			continue
		}

		// Try elite AI decision first (uses team orders + scoring)
		var order *TeamOrder
		if orders, ok := teamOrders[bot.Camp]; ok {
			order = orders[botID]
		}
		decision := MakeEliteDecision(bs, botID, bot, bpos, positions, order, nowMS)

		// Find target: elite decision overrides simple nearest-enemy
		var targetX, targetY float64
		var fallbackTargetID uint32
		bestDist := math.MaxFloat64
		found := false

		if decision != nil && decision.TargetID != 0 {
			// Use elite target
			fallbackTargetID = decision.TargetID
			targetX = decision.TargetX
			targetY = decision.TargetY
			bestDist = math.Hypot(targetX-float64(bpos.X), targetY-float64(bpos.Y))
			found = true
		}

		if !found {
			// Fallback: nearest alive enemy player
			for eid, es := range bs.States {
				if eid == botID || !es.Alive || es.Camp == bot.Camp {
					continue
				}
				epos := positions[eid]
				if epos == nil {
					continue
				}
				d := math.Hypot(float64(epos.X-bpos.X), float64(epos.Y-bpos.Y))
				if d < bestDist {
					bestDist = d
					fallbackTargetID = eid
					targetX = float64(epos.X)
					targetY = float64(epos.Y)
					found = true
				}
			}
		}
		if !found {
			// Fall back to nearest alive damageable enemy NPC (turret/base/robo/totem/bomb_cart)
			for _, npc := range bs.NPCs {
				if !npc.Alive || npc.Camp == bot.Camp || npc.Camp == 0 || npc.DamageImmune || npc.Untargetable || npc.MaxHP <= 0 || bs.isBaseLockedByTurretsLocked(npc) {
					continue
				}
				d := math.Hypot(float64(npc.X-bpos.X), float64(npc.Y-bpos.Y))
				if d < bestDist {
					bestDist = d
					fallbackTargetID = npc.ID
					targetX = float64(npc.X)
					targetY = float64(npc.Y)
					found = true
				}
			}
		}
		if !found {
			// No target — if we have an order goal, walk there
			if decision != nil {
				targetX = decision.GoalX
				targetY = decision.GoalY
				bestDist = math.Hypot(targetX-float64(bpos.X), targetY-float64(bpos.Y))
				found = true
			}
			if !found {
				continue
			}
		}

		// 1. Movement: Python-faithful 24px step motion timed by exact moveSpeed (1 packet per 24px/34px step)
		cfg := GetTankConfig(bot.TankID)
		moveSpeed := float64(CalcMoveSpeedLocked(bot, int32(cfg.MoveSpeed), nowMS))
		if moveSpeed <= 0 {
			moveSpeed = 170
		}

		nav := bs.BotNav[botID]
		if nav == nil {
			nav = &BotNavState{}
			bs.BotNav[botID] = nav
		}
		if !nav.InitPos {
			nav.FloatX = float64(bpos.X)
			nav.FloatY = float64(bpos.Y)
			nav.MotionStartX, nav.MotionStartY = bpos.X, bpos.Y
			nav.MotionDestX, nav.MotionDestY = bpos.X, bpos.Y
			nav.LastSentDir = 8
			nav.InitPos = true
		}

		// If currently mid-step, interpolate server position linearly to match client movement and do not emit extra SyncSceneMove
		if nav.Moving && nowMS < nav.MotionEndAt && nav.MotionEndAt > nav.MotionStartAt {
			ratio := float64(nowMS-nav.MotionStartAt) / float64(nav.MotionEndAt-nav.MotionStartAt)
			if ratio < 0 {
				ratio = 0
			} else if ratio > 1 {
				ratio = 1
			}
			curX := float64(nav.MotionStartX) + float64(nav.MotionDestX-nav.MotionStartX)*ratio
			curY := float64(nav.MotionStartY) + float64(nav.MotionDestY-nav.MotionStartY)*ratio
			nav.FloatX, nav.FloatY = curX, curY
			bpos.X = int16(math.Round(curX))
			bpos.Y = int16(math.Round(curY))
			if setPos != nil {
				setPos(botID, bpos.X, bpos.Y)
			}
		} else {
			// Arrived at step destination (or idle)
			if nav.Moving {
				nav.FloatX = float64(nav.MotionDestX)
				nav.FloatY = float64(nav.MotionDestY)
				bpos.X = nav.MotionDestX
				bpos.Y = nav.MotionDestY
				if setPos != nil {
					setPos(botID, bpos.X, bpos.Y)
				}
			}

			goalX, goalY := targetX, targetY
			isRetreating := false
			if decision != nil {
				goalX = decision.GoalX
				goalY = decision.GoalY
				isRetreating = decision.Retreat
			}
			minStopDist := 80.0
			holdForHeal := false
			if rx, ry, holdPos, ok := ChooseBotResourceGoal(bs, botID, bot, nav.FloatX, nav.FloatY, isRetreating, nowMS); ok {
				goalX, goalY = rx, ry
				holdForHeal = holdPos
				minStopDist = 36.0
			}
			dx := goalX - nav.FloatX
			dy := goalY - nav.FloatY
			canMove := bs.canMoveLocked(botID, nowMS) && !bs.BotMoveLocked[botID]
			wantMove := !holdForHeal && math.Hypot(dx, dy) > minStopDist && canMove

			if canMove && (!wantMove || (decision != nil && !decision.Retreat)) {
				evX, evY, shouldEvade := eliteEvade(
					nav.FloatX, nav.FloatY,
					goalX, goalY,
					bs.Bullets, bs.MoveWalls, moveSpeed, nowMS)
				if shouldEvade {
					goalX, goalY = evX, evY
					wantMove = true
				}
			}

			if !wantMove && canMove {
				for _, eb := range bs.Bullets {
					if eb.Camp == bot.Camp {
						continue
					}
					ebx, eby := eb.BulletPos(nowMS)
					if math.Hypot(ebx-nav.FloatX, eby-nav.FloatY) <= 150 {
						bAng := math.Atan2(eb.DestY-eb.StartY, eb.DestX-eb.StartX) + math.Pi/2
						goalX = nav.FloatX + math.Cos(bAng)*120
						goalY = nav.FloatY + math.Sin(bAng)*120
						wantMove = true
						break
					}
				}
			}

			startedStep := false
			if wantMove {
				// Use cached/throttled bounded A* when direct line to goal is blocked by a wall
				bestDir := uint8(8)
				var bestDestX, bestDestY int16
				if blocked, _ := SegmentHitsWall(bs.MoveWalls, float64(bpos.X), float64(bpos.Y), goalX, goalY); blocked {
					if nowMS >= nav.AStarCooldownUntil || nav.AStarDir >= 8 {
						nav.AStarDir = botAStarFirstDir(bs, npcWalls, bpos.X, bpos.Y, goalX, goalY, nav.PrevStepX, nav.PrevStepY)
						nav.AStarCooldownUntil = nowMS + 450
					}
					if aDir := nav.AStarDir; aDir < 8 {
						vec := clientStepVecs[aDir]
						candX := bpos.X + vec[0]*24
						candY := bpos.Y + vec[1]*24
						if botCanStand(bs, npcWalls, positions, botID, float64(candX), float64(candY), nav.FloatX, nav.FloatY) {
							bestDir = aDir
							bestDestX = candX
							bestDestY = candY
						} else {
							nav.AStarCooldownUntil = 0
						}
					}
				}
				if bestDir == 8 {
					// Pick best 24px 8-way step toward (goalX, goalY) using open-corridor lookahead & anti-oscillation
					bestScore := math.MaxFloat64
					curDist := math.Hypot(goalX-nav.FloatX, goalY-nav.FloatY)
					for dirIdx := uint8(0); dirIdx < 8; dirIdx++ {
						vec := clientStepVecs[dirIdx]
						nx := float64(bpos.X + vec[0]*24)
						ny := float64(bpos.Y + vec[1]*24)
						if !botCanStand(bs, npcWalls, positions, botID, nx, ny, nav.FloatX, nav.FloatY) {
							continue
						}
						d := math.Hypot(goalX-nx, goalY-ny)
						clearBonus := 0.0
						for k := int16(2); k <= 4; k++ {
							if !botCanStand(bs, npcWalls, positions, botID, float64(bpos.X+vec[0]*24*k), float64(bpos.Y+vec[1]*24*k), nav.FloatX, nav.FloatY) {
								break
							}
							clearBonus += 12.0
						}
						oscPenalty := 0.0
						if (nav.LastSentDir < 8 && (dirIdx+4)%8 == nav.LastSentDir) || (bpos.X+vec[0]*24 == nav.PrevStepX && bpos.Y+vec[1]*24 == nav.PrevStepY) {
							oscPenalty = 120.0
						}
						if d >= curDist {
							oscPenalty += 10.0
						}
						hazardPenalty := EvaluatePointHazard(bs, botID, bot, nx, ny, nowMS)
						score := d - clearBonus + oscPenalty + hazardPenalty
						if score < bestScore {
							bestScore = score
							bestDir = dirIdx
							bestDestX = int16(math.Round(nx))
							bestDestY = int16(math.Round(ny))
						}
					}
				}
				if bestDir < 8 {
					stepDist := math.Hypot(float64(bestDestX-bpos.X), float64(bestDestY-bpos.Y))
					durMS := int64(math.Round(stepDist * 1000.0 / moveSpeed))
					if durMS < 50 {
						durMS = 50
					}
					nav.PrevStepX, nav.PrevStepY = bpos.X, bpos.Y
					nav.Moving = true
					nav.MotionStartX, nav.MotionStartY = bpos.X, bpos.Y
					nav.MotionDestX, nav.MotionDestY = bestDestX, bestDestY
					nav.MotionStartAt = nowMS
					nav.MotionEndAt = nowMS + durMS
					nav.LastSentX, nav.LastSentY = bpos.X, bpos.Y
					nav.LastSentAt = nowMS
					nav.LastSentDir = bestDir
					startedStep = true
					moves = append(moves, BotMoveEvent{
						BotID:     botID,
						X:         bpos.X,
						Y:         bpos.Y,
						MoveSpeed: int16(moveSpeed),
						Direction: bestDir,
					})
				}
			}
			if !startedStep && nav.Moving {
				nav.Moving = false
				nav.MotionStartX, nav.MotionStartY = bpos.X, bpos.Y
				nav.MotionDestX, nav.MotionDestY = bpos.X, bpos.Y
				nav.MotionEndAt = nowMS
				if !hasActiveEffectLocked(bot, BuffEffectTaunt, nowMS) {
					moves = append(moves, BotMoveEvent{
						BotID:     botID,
						X:         bpos.X,
						Y:         bpos.Y,
						MoveSpeed: 0,
						Direction: nav.LastSentDir,
					})
				}
			}
		}

		// 2. Track target velocity for Python-style lead aiming
		if fallbackTargetID != 0 {
			if nav.PrevTargetID == fallbackTargetID && nowMS > nav.PrevTargetAt && nowMS-nav.PrevTargetAt <= 600 {
				dt := float64(nowMS-nav.PrevTargetAt) / 1000.0
				if dt > 0.01 {
					nav.TargetVX = (targetX - nav.PrevTargetX) / dt
					nav.TargetVY = (targetY - nav.PrevTargetY) / dt
				}
			} else {
				nav.TargetVX, nav.TargetVY = 0, 0
			}
			nav.PrevTargetID = fallbackTargetID
			nav.PrevTargetX, nav.PrevTargetY = targetX, targetY
			nav.PrevTargetAt = nowMS
		} else {
			nav.TargetVX, nav.TargetVY = 0, 0
		}

		// Lead-adjusted aim position for projectiles & skillshots (avoid double-leading when eliteAim already computed AimX/AimY)
		aimX, aimY := targetX, targetY
		if decision != nil && decision.TargetID != 0 {
			aimX, aimY = decision.AimX, decision.AimY
		} else if nav.TargetVX != 0 || nav.TargetVY != 0 {
			spd := float64(cfg.NormalBullet.Speed)
			if spd <= 0 {
				spd = 650
			}
			leadT := bestDist / spd
			if leadT > 0.50 {
				leadT = 0.50
			}
			aimX += nav.TargetVX * leadT
			aimY += nav.TargetVY * leadT
		}

		// 3. Tank-specific support, combat skill kit, and behavior-driven basic attack (all 91 tanks)
		if bot.Cooldowns == nil {
			bot.Cooldowns = make(map[uint8]int64)
		}
		kitDecision := decision
		if kitDecision == nil && fallbackTargetID != 0 {
			kitDecision = &EliteDecision{
				TargetID:   fallbackTargetID,
				TargetX:    targetX,
				TargetY:    targetY,
				AimX:       aimX,
				AimY:       aimY,
				GoalX:      targetX,
				GoalY:      targetY,
				ShouldFire: true,
			}
		}
		kitCtx := newBotKitCtx(bs, nav, botID, bot, cfg, bpos, positions, aimX, aimY, bestDist, kitDecision, nowMS)

		acted := false
		if act, ok := chooseBotSupportAction(&kitCtx); ok {
			skills = append(skills, BotSkillEvent{
				BotID:    botID,
				TankID:   bot.TankID,
				SlotNo:   act.SlotNo,
				TargetID: act.TargetID,
				DestX:    act.DestX,
				DestY:    act.DestY,
			})
			acted = true
		}

		holdStealth := BotHoldStealth(bs, bot, cfg, bestDist, kitCtx.targetIsObj, kitCtx.retreat, nowMS)
		if !acted && !holdStealth && (decision == nil || decision.ShouldFire || kitCtx.retreat) {
			if act, ok := chooseBotCombatAction(&kitCtx); ok {
				skills = append(skills, BotSkillEvent{
					BotID:    botID,
					TankID:   bot.TankID,
					SlotNo:   act.SlotNo,
					TargetID: act.TargetID,
					DestX:    act.DestX,
					DestY:    act.DestY,
				})
				acted = true
			}
		}

		// Basic attack (slot 0) executed through ActorBehavior so empowered attacks, melee AOEs,
		// passive stacks, CD reductions, and lifesteal all work identically to human players.
		basicRange := BotBasicRange(bs, bot, cfg, nowMS)
		if !acted && !holdStealth && fallbackTargetID != 0 && bestDist <= basicRange &&
			botCanAttemptSlot(bs, nav, botID, bot, cfg, 0, false, nowMS) &&
			(botBasicThroughWalls(bot) || BotHasClearShot(bs, float64(bpos.X), float64(bpos.Y), aimX, aimY)) {
			kitCtx.markAttempt(0)
			skills = append(skills, BotSkillEvent{
				BotID:    botID,
				TankID:   bot.TankID,
				SlotNo:   0,
				TargetID: fallbackTargetID,
				DestX:    int16(math.Round(aimX)),
				DestY:    int16(math.Round(aimY)),
			})
		}
	}
	return moves, fires, skills
}

// botBasicThroughWalls reports whether bot's basic attack ignores static bullet walls.
func botBasicThroughWalls(bot *MemberState) bool {
	return bot != nil && (bot.TankID == 10000041 || bot.TankID == 10000113)
}
