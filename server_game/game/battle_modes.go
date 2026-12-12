package game

import (
	"database/sql"
	"fmt"
	"math"
	"sync"
)

// WorldBossManager tracks shared server-wide HP for World Boss (map 40002).
type WorldBossManager struct {
	mu         sync.Mutex
	db         *sql.DB
	roundID    int
	hp         int64
	maxHP      int64
	playerHarm map[uint32]int64
}

var (
	globalWorldBoss     *WorldBossManager
	globalWorldBossOnce sync.Once
)

// GetGlobalWorldBoss returns the shared World Boss state.
func GetGlobalWorldBoss() *WorldBossManager {
	globalWorldBossOnce.Do(func() {
		globalWorldBoss = &WorldBossManager{
			hp:    5000000,
			maxHP: 5000000,
		}
	})
	return globalWorldBoss
}

// SetDB attaches PostgreSQL and loads or initializes the active World Boss round.
func (wb *WorldBossManager) SetDB(db *sql.DB) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	wb.db = db
	if db == nil {
		return
	}
	var rid int
	var curHP, maxHP int64
	err := db.QueryRow(`SELECT round_id, current_hp, max_hp FROM world_boss_rounds WHERE is_active = TRUE ORDER BY round_id DESC LIMIT 1`).Scan(&rid, &curHP, &maxHP)
	if err == nil && maxHP > 0 {
		wb.roundID = rid
		wb.hp = curHP
		wb.maxHP = maxHP
		return
	}
	_ = db.QueryRow(
		`INSERT INTO world_boss_rounds (boss_id, max_hp, current_hp, is_active, starts_at, ends_at)
		 VALUES (1, $1, $1, TRUE, NOW(), NOW() + INTERVAL '7 days')
		 RETURNING round_id`,
		wb.maxHP,
	).Scan(&wb.roundID)
}

// ApplyDamage subtracts dmg from the shared World Boss HP and returns (remainingHP, defeated).
func (wb *WorldBossManager) ApplyDamage(dmg int64) (int64, bool) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if dmg <= 0 {
		return wb.hp, false
	}
	wb.hp -= dmg
	defeated := false
	retHP := wb.hp
	if wb.hp <= 0 {
		wb.hp = wb.maxHP // respawn boss for next cycle after defeat
		retHP = 0
		defeated = true
	}
	if wb.db != nil && wb.roundID > 0 {
		_, _ = wb.db.Exec(`UPDATE world_boss_rounds SET current_hp = $1 WHERE round_id = $2`, wb.hp, wb.roundID)
	}
	return retHP, defeated
}

// GetSnapshot returns the current World Boss HP, MaxHP, and the player's total harm and rank.
func (wb *WorldBossManager) GetSnapshot(charID uint32) (int32, int32, int32, uint32) {
	wb.mu.Lock()
	defer wb.mu.Unlock()
	hp := int32(wb.hp)
	maxHP := int32(wb.maxHP)
	if maxHP <= 0 {
		maxHP = 5000000
	}
	if hp < 0 {
		hp = 0
	}
	var harm int64
	if wb.playerHarm != nil {
		harm = wb.playerHarm[charID]
	}
	var rank uint32
	if harm > 0 {
		rank = 1
		for otherID, otherHarm := range wb.playerHarm {
			if otherID != charID && otherHarm > harm {
				rank++
			}
		}
	}
	return hp, maxHP, int32(harm), rank
}

// RecordPlayerHarm accumulates a player's damage contribution for the active World Boss round.
func (wb *WorldBossManager) RecordPlayerHarm(charID uint32, dmg int64) {
	if charID == 0 || dmg <= 0 {
		return
	}
	wb.mu.Lock()
	defer wb.mu.Unlock()
	if wb.playerHarm == nil {
		wb.playerHarm = make(map[uint32]int64)
	}
	wb.playerHarm[charID] += dmg
}

// DeathRoundStartEvent triggers client 1733 + 1734 + 1736 + behavior reset on new BO3 round.
type DeathRoundStartEvent struct {
	Round       int
	StartSec    uint32
	RedWins     uint32
	BlueWins    uint32
	RedAlive    uint32
	BlueAlive   uint32
}

// DeathVentState tracks a Map 40 thermal/gas vent hazard.
type DeathVentState struct {
	ObjID   uint32
	X, Y    int16
	BurstAt int64
	EndAt   int64
	TickAt  int64
	Active  bool
}

// ModeState holds runtime state for Base, Death, Escort, and World Boss modes.
type ModeState struct {
	// Base Mode (maps 12, 14, 50, 169): periodic robot wave spawns (from map.json chunk tag 9 when available)
	NextWaveAt int64
	WaveCount  int
	WaveRules  []MapWaveRule

	// Death Mode (maps 30, 40 / ModeType == 4): best-of-3 rounds + 60s collapse zone + Map 40 vents
	Round                int
	RoundStartAt         int64
	CollapseAt           int64
	CollapseTickAt       int64
	CollapseWarned       bool
	CollapseStarted      bool
	DeathRoundPhase      string // "playing" or "result"
	DeathRoundWinner     uint8
	DeathRoundResetAt    int64
	DeathZoneObjID       uint32
	DeathResultLocks     [][2]uint32 // [charID, instID]
	DeathVentDueAt       int64
	DeathVents           []DeathVentState
	DeathRadSteps        map[uint32]int

	// Escort Mode (map 70): runtime BombCart progress cache (primary truth in BombCart MapNPCs)
	EscortX        float64
	EscortY        float64
	EscortProgress float64
	EscortHP       int32
	EscortMaxHP    int32
	EscortRepairAt int64
	EscortTickAt   int64
	EscortPath     []Point
	EscortWpIdx    int

	// World Boss (map 40002): 8-level energy system + bear adds + laser beam
	NextBossAttackAt int64
	BossEnergy       int
	BossWave         int

	// PvE Campaign (9 chapters): scripted wave + boss progression (spawn points from map.json)
	IsPve          bool
	PveWave        int
	PveMaxWaves    int
	PveBossSpawned bool
	PveNextWaveAt  int64
	PveSpawnPts    []Point
	PveRules       []PveMapRule        // per-wave rules from map.json chunk tag 9
	PveChapter     uint8               // chapter 1-9 from allPveCities
	PveHard        bool                // hard mode flag
	PveMechanics   *PveMechanicHandler // chapter-specific special mechanics handler
	PveState       *PveBattleState     // full per-map PvE state (stages, zones, escorts, scoring)

	// Bot AI — elite teamwork plans (populated by bot_teamwork.go)
	TeamPlans   map[uint8]*TeamPlan       // camp → cached team plan
	EliteStates map[uint32]*EliteBotState // botID → elite AI state
}

// InitModeAndMapFeatures initializes mode-specific and map-specific runtime states.
func (bs *BattleState) InitModeAndMapFeatures(nowMS int64) {
	bs.mu.Lock()
	defer bs.mu.Unlock()

	bs.Mode.NextWaveAt = nowMS + 15000
	bs.Mode.Round = 1
	bs.Mode.RoundStartAt = nowMS
	bs.Mode.CollapseAt = nowMS + 60000
	bs.Mode.CollapseTickAt = nowMS + 60500
	bs.Mode.CollapseWarned = false
	bs.Mode.CollapseStarted = false
	bs.Mode.DeathRoundPhase = "playing"
	bs.Mode.DeathRoundWinner = 0
	bs.Mode.DeathRoundResetAt = 0
	bs.Mode.DeathZoneObjID = 0
	bs.Mode.DeathVentDueAt = nowMS + 30000
	bs.Mode.DeathVents = nil
	bs.Mode.DeathRadSteps = make(map[uint32]int)
	if bs.MapID == 40 {
		bs.Mode.CollapseTickAt = bs.Mode.CollapseAt + 1000
	}

	if len(bs.Mode.EscortPath) == 0 {
		bs.Mode.EscortX = 400
		bs.Mode.EscortY = 600
	}
	bs.Mode.EscortHP = 7500
	bs.Mode.EscortMaxHP = 7500
	bs.Mode.EscortTickAt = nowMS + 500
	bs.Mode.NextBossAttackAt = nowMS + 5000
	if bs.Mode.IsPve {
		ch, hard := GetPveChapterForMap(bs.MapID)
		bs.Mode.PveChapter = ch
		bs.Mode.PveHard = hard
		bs.Mode.PveState = NewPveBattleState(bs.MapID, ch, hard)
		bs.Mode.PveMaxWaves = bs.Mode.PveState.MaxStages
		bs.Mode.PveMechanics = bs.Mode.PveState.Mechanics
	} else {
		bs.Mode.PveMaxWaves = 3
	}
	bs.Mode.PveNextWaveAt = nowMS + 4000
	for i := range bs.Mode.WaveRules {
		bs.Mode.WaveRules[i].NextSpawnAt = nowMS + bs.Mode.WaveRules[i].BeginMS
	}

	// Death mode uses 2 round wins (best of 3)
	if bs.MapID == 30 || bs.MapID == 40 || bs.ModeType == 4 {
		bs.ModeType = 4
		bs.WinTarget = 2
	}

	bs.initMapFeaturesLocked(nowMS)
}

func deathZoneCenter(mapID uint32) (int16, int16) {
	if mapID == 40 {
		return 1092, 840
	}
	return 1092, 852
}

func (bs *BattleState) tickModesLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// 1. Death Mode (maps 30, 40 / ModeType == 4): best of 3, no respawn during round, 5s round freeze, full round reset + 60s zone
	if bs.ModeType == 4 {
		for _, s := range bs.States {
			if !s.Alive {
				s.RespawnAt = 0
			}
		}
		if bs.Mode.DeathRoundPhase == "" {
			bs.Mode.DeathRoundPhase = "playing"
		}
		if bs.Mode.DeathRoundPhase == "result" {
			if now >= bs.Mode.DeathRoundResetAt {
				if bs.Scores[1] >= 2 || bs.Scores[2] >= 2 {
					winner := uint8(1)
					if bs.Scores[2] > bs.Scores[1] {
						winner = 2
					}
					bs.Finished = true
					bs.Winner = winner
					result.GameOver = true
					result.Winner = winner
					result.Scores = bs.Scores
					result.ElapsedMS = int32(now - bs.StartTime)
					return
				}
				bs.resetDeathRoundLocked(positions, now, result)
			}
			return
		}

		// Sync round clock with intro_until on round start
		if bs.IntroUntil > 0 && bs.Mode.RoundStartAt < bs.IntroUntil {
			bs.Mode.RoundStartAt = bs.IntroUntil
			bs.Mode.CollapseAt = bs.IntroUntil + 60000
			bs.Mode.DeathVentDueAt = bs.IntroUntil + 30000
			if bs.MapID == 40 {
				bs.Mode.CollapseTickAt = bs.Mode.CollapseAt + 1000
			} else {
				bs.Mode.CollapseTickAt = bs.Mode.CollapseAt + 500
			}
		}
		if bs.IntroUntil > 0 && now < bs.IntroUntil {
			return
		}

		// Environmental hazards (Map 30 mine collapse OR Map 40 Death City vents + escalating radiation)
		if bs.MapID == 40 {
			bs.tickDeathCityLocked(positions, now, result)
		} else {
			bs.tickDeathMineCollapseLocked(positions, now, result)
		}

		var alive1, alive2, total1, total2 int
		var hpPct1, hpPct2 float64
		for _, s := range bs.States {
			if s.Camp == 1 {
				total1++
				if s.Alive {
					alive1++
					if s.MaxHP > 0 {
						hpPct1 += float64(s.HP) / float64(s.MaxHP)
					}
				}
			} else if s.Camp == 2 {
				total2++
				if s.Alive {
					alive2++
					if s.MaxHP > 0 {
						hpPct2 += float64(s.HP) / float64(s.MaxHP)
					}
				}
			}
		}
		if (total1 == 0 && total2 == 0) || (alive1 > 0 && alive2 > 0 && now-bs.Mode.RoundStartAt < 150000) {
			return
		}
		var roundWinner uint8
		if alive1 > alive2 || (alive1 == alive2 && hpPct1 > hpPct2+1e-9) {
			roundWinner = 1
		} else if alive2 > alive1 || (alive2 == alive1 && hpPct2 > hpPct1+1e-9) {
			roundWinner = 2
		}

		bs.Mode.DeathRoundPhase = "result"
		bs.Mode.DeathRoundWinner = roundWinner
		bs.Mode.DeathRoundResetAt = now + 5000
		if roundWinner != 0 {
			bs.Scores[roundWinner]++
			result.DeathRoundWin = int32(roundWinner)
		} else {
			result.ModeAnnouncements = append(result.ModeAnnouncements, "Hòa vòng — không cộng cúp. Vòng này sẽ đấu lại sau 5 giây.")
		}
		aliveCounts := [2]uint32{uint32(alive1), uint32(alive2)}
		result.DeathAliveCounts = &aliveCounts

		// Freeze tanks for the 5-second inter-round result screen
		bs.Mode.DeathResultLocks = nil
		for id, s := range bs.States {
			if p := positions[id]; p != nil {
				result.Moves = append(result.Moves, MoveEvent{TargetID: id, DestX: p.X, DestY: p.Y, Speed: 0, MoveType: 0})
			}
			for _, tpl := range []uint32{50353, 336302, 4083} {
				inst := tpl*1000 + 500 + id%400
				bf := BuffEvent{TargetID: id, TemplateID: tpl, InstID: inst, Stacks: 1, DurationMS: 5000}
				bs.applyBuffLocked(bf, id, now)
				result.Buffs = append(result.Buffs, bf)
				bs.Mode.DeathResultLocks = append(bs.Mode.DeathResultLocks, [2]uint32{id, inst})
			}
			_ = s
		}
		return
	}

	// 4. World Boss (map 40002): 8-level energy system, Bear adds & Boss Laser Beam
	if bs.MapID == 40002 && now >= bs.Mode.NextBossAttackAt {
		bs.Mode.NextBossAttackAt = now + 5000
		if bs.Mode.BossEnergy < 8 {
			bs.Mode.BossEnergy++
		}
		// Spawn Bear adds at energy levels 3 & 6
		if bs.Mode.BossEnergy == 3 || bs.Mode.BossEnergy == 6 {
			bs.Mode.BossWave++
			if bs.NPCs == nil {
				bs.NPCs = make(map[uint32]*MapNPC)
			}
			bearSpawns := [][2]int16{{1092, 132}, {156, 252}}
			for k, pt := range bearSpawns {
				bearID := uint32(950000 + bs.Mode.BossWave*10 + k)
				bs.NPCs[bearID] = &MapNPC{
					ID: bearID, Type: 4, Camp: 2, X: pt[0], Y: pt[1],
					HP: 1200, MaxHP: 1200, Width: 72, Height: 72, Alive: true,
					Attack: 90, FireIntervalMS: 1200, AlertRange: 450,
				}
			}
			result.ModeAnnouncements = append(result.ModeAnnouncements, "🐻 World Boss triệu hồi Gấu Con hộ vệ!")
		}
		// Laser beam at energy 8 (resets to 0)
		isBeam := bs.Mode.BossEnergy >= 8
		if isBeam {
			bs.Mode.BossEnergy = 0
			result.ModeAnnouncements = append(result.ModeAnnouncements, "⚡ World Boss phóng Tia Laser Hủy Diệt!")
		}
		for id, s := range bs.States {
			if !s.Alive {
				continue
			}
			p := positions[id]
			if p == nil {
				continue
			}
			hitRadius := 320.0
			dmgPct := 0.08
			if isBeam {
				hitRadius = 600.0
				dmgPct = 0.25
			}
			if math.Hypot(float64(p.X)-636.0, float64(p.Y)-300.0) <= hitRadius {
				dmg := int32(float64(s.MaxHP) * dmgPct)
				if dmg < 50 {
					dmg = 50
				}
				s.HP -= dmg
				if s.HP < 1 {
					s.HP = 1
				}
				result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: id, HP: s.HP})
				result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: id, Delta: -dmg, CasterID: 999999})
			}
		}
		remHP, _ := GetGlobalWorldBoss().ApplyDamage(0)
		result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("👹 World Boss (Năng lượng %d/8) HP toàn server: %d", bs.Mode.BossEnergy, remHP))
	}

	// 5. PvE Campaign Scripted Waves & Chapter Boss (chapter-aware)
	if bs.Mode.IsPve && !bs.Finished {
		cfg := GetPveChapterConfig(bs.Mode.PveChapter)
		wc := cfg.WaveConfig
		bc := cfg.BossConfig

		alivePveEnemies := 0
		for _, n := range bs.NPCs {
			if n != nil && n.Alive && n.Camp == 2 && n.Type == 4 {
				alivePveEnemies++
			}
		}

		// Spawn next wave when all enemies dead
		if alivePveEnemies == 0 && bs.Mode.PveWave < bs.Mode.PveMaxWaves && now >= bs.Mode.PveNextWaveAt {
			bs.Mode.PveWave++
			if bs.NPCs == nil {
				bs.NPCs = make(map[uint32]*MapNPC)
			}
			var stageCfg *PveStageConfig
			if bs.Mode.PveState != nil {
				stageCfg = bs.Mode.PveState.AdvanceStage()
			}
			// Build spawn list from per-map stage config if present, else chapter defaults
			type spawnEntry struct {
				template uint32
				x, y     int16
				hasPos   bool
				camp     uint8
			}
			var entries []spawnEntry
			// 1. Prefer exact wave rules from map.json (npcCreateRules) when available
			for _, r := range bs.Mode.PveRules {
				if r.WaveIndex != bs.Mode.PveWave || r.BeginMS < 0 {
					continue
				}
				c := uint8(2)
				if r.Camp == 1 {
					c = 1
				}
				for _, tpl := range r.NpcIDs {
					if tpl == 255 {
						continue
					}
					entries = append(entries, spawnEntry{
						template: tpl,
						x:        r.X,
						y:        r.Y,
						hasPos:   r.X != 0 || r.Y != 0,
						camp:     c,
					})
				}
			}
			// 2. Fallback to per-map stage config or chapter defaults
			if len(entries) == 0 {
				if stageCfg != nil && len(stageCfg.Spawns) > 0 {
					for _, rec := range stageCfg.Spawns {
						cnt := rec.Count
						if cnt <= 0 {
							cnt = 1
						}
						for k := 0; k < cnt; k++ {
							var tpl uint32
							if len(rec.Templates) > 0 {
								tpl = rec.Templates[k%len(rec.Templates)]
							}
							entries = append(entries, spawnEntry{template: tpl, camp: 2})
						}
					}
				} else {
					count := wc.EnemiesPerWave + bs.Mode.PveWave - 1
					for k := 0; k < count; k++ {
						entries = append(entries, spawnEntry{template: 0, camp: 2})
					}
				}
			}

			for i, entry := range entries {
				nid := (uint32(5) << 26) | uint32(bs.Mode.PveWave*100+i+1)
				var nx, ny int16
				if entry.hasPos {
					nx, ny = entry.x, entry.y
				} else if len(bs.Mode.PveSpawnPts) > 0 {
					pt := bs.Mode.PveSpawnPts[i%len(bs.Mode.PveSpawnPts)]
					nx, ny = pt.X, pt.Y
				} else {
					pt := GetMapSpawnConfig(bs.MapID).Spawn(2, i)
					nx, ny = pt.X, pt.Y
				}
				var hp, atk int32
				fireInt := int32(wc.FireIntervalMS)
				alertRng := int32(wc.AlertRange)
				if entry.template != 0 {
					stats := GetNPCStatsXML(entry.template, bs.MapID, bs.Mode.PveHard, entry.camp == 2)
					hp = stats.HP
					atk = stats.Attack
					if stats.FireInterv > 0 {
						fireInt = int32(stats.FireInterv)
					}
					if stats.FireRange > 0 {
						alertRng = int32(stats.FireRange)
					}
				} else {
					hp, atk = GetNPCStats(bs.MapID, bs.Mode.PveChapter, bs.Mode.PveWave, bs.Mode.PveHard)
				}
				npc := &MapNPC{
					ID: nid, Template: entry.template, Type: 4, Camp: entry.camp, X: nx, Y: ny,
					HP: hp, MaxHP: hp, Width: int16(wc.EnemyWidth), Height: int16(wc.EnemyHeight), Alive: true,
					Attack: atk, FireIntervalMS: fireInt, AlertRange: alertRng,
				}
				bs.NPCs[nid] = npc
				result.AddedNPCs = append(result.AddedNPCs, npc)
				if bs.Mode.PveState != nil {
					bs.Mode.PveState.OnNPCSpawn(nid, entry.template, hp, entry.camp == 2)
				}
			}
			bs.Mode.PveNextWaveAt = now + wc.WaveDelayMS
			result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("⚔️ Đợt quái PvE %d/%d xuất hiện! (Ch.%d)", bs.Mode.PveWave, bs.Mode.PveMaxWaves, bs.Mode.PveChapter))

		} else if alivePveEnemies == 0 && bs.Mode.PveWave >= bs.Mode.PveMaxWaves && !bs.Mode.PveBossSpawned && (bs.Mode.PveState == nil || !bs.Mode.PveState.BossSpawnBlocked) {
			if bs.Mode.PveState != nil {
				bs.Mode.PveState.AliveEnemyCount = alivePveEnemies
				bs.Mode.PveState.CurrentStage = bs.Mode.PveWave
				if bs.Mode.PveState.Mechanics != nil && bs.Mode.PveState.Mechanics.HasMechanic(MechanicHostages) {
					bs.Mode.PveState.Mechanics.HostagesRescued = 3
				}
			}
			bossTpl, hasBoss := GetBossTemplateForMap(bs.MapID)
			winCond := GetWinConditionForMap(bs.MapID)
			if winCond != WinBossKill || !hasBoss {
				if bs.Mode.PveState == nil || bs.Mode.PveState.CheckWinCondition() || (winCond == WinGoalKills && alivePveEnemies == 0) {
					bs.Finished = true
					bs.Winner = 1
					bs.Scores[1] = 1
					result.GameOver = true
					result.Winner = 1
					result.Scores = bs.Scores
					result.ElapsedMS = int32(now - bs.StartTime)
					result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("🎉 Hoàn thành phụ bản Ch.%d! Vượt ải PvE thành công!", bs.Mode.PveChapter))
				}
				return
			}
			// Spawn chapter boss after all waves cleared
			bs.Mode.PveBossSpawned = true
			if bs.NPCs == nil {
				bs.NPCs = make(map[uint32]*MapNPC)
			}
			bossID := (uint32(5) << 26) | 9001
			bossHP := bc.BossHP
			bossAtk := bc.BossAttack
			bossFireInt := int32(bc.FireIntervalMS)
			bossAlertRng := int32(bc.AlertRange)
			if xmlStats, ok := GetBossStatsForMap(bs.MapID, bs.Mode.PveHard); ok && xmlStats.HP > 0 {
				bossHP = xmlStats.HP
				bossAtk = xmlStats.Attack
				if xmlStats.FireInterv > 0 {
					bossFireInt = int32(xmlStats.FireInterv)
				}
				if xmlStats.FireRange > 0 {
					bossAlertRng = int32(xmlStats.FireRange)
				}
			} else if bs.Mode.PveHard && bc.HardMultHP > 1.0 {
				bossHP = int32(float64(bossHP) * bc.HardMultHP)
				bossAtk = int32(float64(bossAtk) * bc.HardMultAtk)
			}
			var bossPt Point
			if len(bs.Mode.PveSpawnPts) > 0 {
				bossPt = bs.Mode.PveSpawnPts[len(bs.Mode.PveSpawnPts)-1]
			} else {
				bossPt = GetMapSpawnConfig(bs.MapID).Spawn(2, 0)
			}
			bossNPC := &MapNPC{
				ID: bossID, Template: bossTpl, Type: 3, Camp: 2, X: bossPt.X, Y: bossPt.Y,
				HP: bossHP, MaxHP: bossHP, Width: int16(bc.BossWidth), Height: int16(bc.BossHeight), Alive: true,
				Attack: bossAtk, FireIntervalMS: bossFireInt, AlertRange: bossAlertRng,
			}
			bs.NPCs[bossID] = bossNPC
			result.AddedNPCs = append(result.AddedNPCs, bossNPC)
			if bs.Mode.PveState != nil {
				bs.Mode.PveState.OnNPCSpawn(bossID, bossTpl, bossHP, true)
			}
			result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("👑 BOSS Ch.%d ĐÃ XUẤT HIỆN! Hãy tiêu diệt để qua ải!", bs.Mode.PveChapter))

		} else if bs.Mode.PveBossSpawned {
			if boss := bs.NPCs[(uint32(5)<<26)|9001]; boss == nil || !boss.Alive {
				bs.Finished = true
				bs.Winner = 1
				bs.Scores[1] = 1
				result.GameOver = true
				result.Winner = 1
				result.Scores = bs.Scores
				result.ElapsedMS = int32(now - bs.StartTime)
				result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("🎉 Đã hạ gục Boss Ch.%d! Vượt ải PvE thành công!", bs.Mode.PveChapter))
			}
		}
	}
}
