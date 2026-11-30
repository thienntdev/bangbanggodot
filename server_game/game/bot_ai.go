package game

import (
	"fmt"
	"math"
	"math/rand"
	"sync/atomic"
)

const BotIDMin uint32 = 9000000
const BotIDMax uint32 = 9999999

var nextBotSeq uint32 = BotIDMin

var botNames = []string{
	"AlphaBot", "BravoBot", "ViperAI", "TitanAI",
	"NovaBot", "CobraAI", "PhantomBot", "IronBot",
}

var botTankPool = []uint32{
	10000001, // Iron Man / Classic
	10000002, // Sniper
	10000004, // Chopper
	10000008, // Gundam
	10000019, // Default starter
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

// BotTankID picks a tank template ID for a bot.
func BotTankID(botID uint32) uint32 {
	return botTankPool[int(botID)%len(botTankPool)]
}

// BotMoveEvent is emitted when an AI bot moves.
type BotMoveEvent struct {
	BotID     uint32
	X, Y      int16
	MoveSpeed int16
	Direction uint8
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

// BotSkillEvent is emitted when an AI bot casts skill E (slot 1), Space (slot 2), or R (slot 10).
type BotSkillEvent struct {
	BotID  uint32
	TankID uint32
	SlotNo uint8
	DestX  int16
	DestY  int16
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
		bestDist := math.MaxFloat64
		found := false

		if decision != nil && decision.TargetID != 0 {
			// Use elite target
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
					targetX = float64(epos.X)
					targetY = float64(epos.Y)
					found = true
				}
			}
		}
		if !found {
			// Fall back to nearest alive enemy NPC (turret/base)
			for _, npc := range bs.NPCs {
				if !npc.Alive || npc.Camp == bot.Camp || npc.Camp == 0 {
					continue
				}
				d := math.Hypot(float64(npc.X-bpos.X), float64(npc.Y-bpos.Y))
				if d < bestDist {
					bestDist = d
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

		// 1. Movement: use elite goal position or basic pursuit/dodge
		cfg := GetTankConfig(bot.TankID)
		moveSpeed := float64(cfg.MoveSpeed)
		if moveSpeed <= 0 {
			moveSpeed = 180
		}
		step := moveSpeed * (float64(TickIntervalMS) / 1000.0)

		// Use elite movement goal if available
		goalX, goalY := targetX, targetY
		if decision != nil {
			goalX = decision.GoalX
			goalY = decision.GoalY
		}

		dx := goalX - float64(bpos.X)
		dy := goalY - float64(bpos.Y)
		baseAngle := math.Atan2(dy, dx)
		wantMove := math.Hypot(dx, dy) > 60 // Tighter threshold with elite positioning

		// Elite evasion: check for projectile dodging
		if !wantMove || (decision != nil && !decision.Retreat) {
			evX, evY, shouldEvade := eliteEvade(
				float64(bpos.X), float64(bpos.Y),
				goalX, goalY,
				bs.Bullets, bs.MoveWalls, moveSpeed, nowMS)
			if shouldEvade {
				baseAngle = math.Atan2(evY-float64(bpos.Y), evX-float64(bpos.X))
				wantMove = true
			}
		}

		// Fallback: check for incoming enemy bullets within 150px to sidestep
		if !wantMove {
			for _, eb := range bs.Bullets {
				if eb.Camp == bot.Camp {
					continue
				}
				ebx, eby := eb.BulletPos(nowMS)
				if math.Hypot(ebx-float64(bpos.X), eby-float64(bpos.Y)) <= 150 {
					bAng := math.Atan2(eb.DestY-eb.StartY, eb.DestX-eb.StartX)
					baseAngle = bAng + math.Pi/2
					wantMove = true
					break
				}
			}
		}

		if wantMove {
			// Sweep angles (0, ±35°, ±70°, ±110°) to steer around walls/obstacles
			angles := []float64{0, 0.6, -0.6, 1.2, -1.2, 1.9, -1.9}
			for _, off := range angles {
				ang := baseAngle + off
				nx := float64(bpos.X) + math.Cos(ang)*step
				ny := float64(bpos.Y) + math.Sin(ang)*step
				if !PointInsideWall(bs.MoveWalls, nx, ny) {
					bpos.X = int16(nx)
					bpos.Y = int16(ny)
					if setPos != nil {
						setPos(botID, bpos.X, bpos.Y)
					}
					dir := uint8(2)
					if math.Abs(math.Cos(ang)) > math.Abs(math.Sin(ang)) {
						if math.Cos(ang) < 0 {
							dir = 4
						}
					} else if math.Sin(ang) > 0 {
						dir = 3
					} else {
						dir = 1
					}
					moves = append(moves, BotMoveEvent{
						BotID:     botID,
						X:         bpos.X,
						Y:         bpos.Y,
						MoveSpeed: int16(moveSpeed),
						Direction: dir,
					})
					break
				}
			}
		}

		// 2. Auto-cast Skills E (1), Space (2), R (10) when in range and off cooldown
		if bot.Cooldowns == nil {
			bot.Cooldowns = make(map[uint8]int64)
		}
		shouldFire := decision == nil || decision.ShouldFire
		isRetreating := decision != nil && decision.Retreat
		skillRange := 420.0
		if isRetreating {
			skillRange = 280 // shorter range when retreating
		}
		if bestDist <= skillRange && shouldFire {
			for _, slotNo := range []uint8{10, 1, 2} {
				if nowMS >= bot.Cooldowns[slotNo] {
					bot.Cooldowns[slotNo] = nowMS + 8000 + int64(rand.Intn(3000))
					skills = append(skills, BotSkillEvent{
						BotID:  botID,
						TankID: bot.TankID,
						SlotNo: slotNo,
						DestX:  int16(targetX),
						DestY:  int16(targetY),
					})
					break
				}
			}
		}

		// 3. Fire normal shot when in range and off fire cooldown
		fireMS := int64(cfg.FireRateMS)
		if fireMS < 400 {
			fireMS = 700
		}
		fireRange := math.Max(600, float64(cfg.NormalBullet.Range)+65)
		if (decision != nil || bestDist <= fireRange) && nowMS >= bot.Cooldowns[0] && shouldFire {
			bot.Cooldowns[0] = nowMS + fireMS + int64(rand.Intn(200))
			bid := nextBulletID()
			tpl := cfg.NormalBullet.Template
			if tpl == 0 {
				tpl = 1
			}
			spd := int16(cfg.NormalBullet.Speed)
			if spd <= 0 {
				spd = 600
			}
			power := cfg.Combat.Attack
			school := "physical"
			pierce := cfg.Combat.Pierce
			if cfg.Combat.EnergyAtk > power {
				power = cfg.Combat.EnergyAtk
				school = "energy"
				pierce = cfg.Combat.EnergyPen
			}
			if power <= 0 {
				power = 100
			}
			lifeMS := int64(float64(bestDist)/float64(spd)*1000.0) + 150
			if lifeMS > 2000 {
				lifeMS = 2000
			}
			bs.Bullets[bid] = &BulletFlight{
				ID:        bid,
				OwnerID:   botID,
				Camp:      bot.Camp,
				Template:  tpl,
				StartX:    float64(bpos.X),
				StartY:    float64(bpos.Y),
				DestX:     targetX,
				DestY:     targetY,
				Speed:     float64(spd),
				StartTime: nowMS,
				LifeMS:    lifeMS,
				Power:     power,
				School:    school,
				Pierce:    pierce,
				Basic:     true,
			}
			fires = append(fires, BotFireEvent{
				BotID:    botID,
				BulletID: bid,
				Template: tpl,
				StartX:   bpos.X,
				StartY:   bpos.Y,
				DestX:    int16(targetX),
				DestY:    int16(targetY),
				Speed:    spd,
			})
		}
	}
	return moves, fires, skills
}
