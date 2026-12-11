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

// ModeState holds runtime state for Base, Death, Escort, and World Boss modes.
type ModeState struct {
	// Base Mode (maps 12, 14, 50, 169): periodic robot wave spawns (from map.json chunk tag 9 when available)
	NextWaveAt int64
	WaveCount  int
	WaveRules  []MapWaveRule

	// Death Mode (maps 30, 40 / ModeType == 4): best-of-3 rounds + 60s collapse zone
	Round          int
	RoundStartAt   int64
	CollapseTickAt int64

	// Escort Mode (map 70): payload cart progress 0..100 + 7500 HP (90% damage reduction)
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
	TeamPlans   map[uint8]*TeamPlan        // camp → cached team plan
	EliteStates map[uint32]*EliteBotState  // botID → elite AI state
}

// InitModeAndMapFeatures initializes mode-specific and map-specific runtime states.
func (bs *BattleState) InitModeAndMapFeatures(nowMS int64) {
	bs.mu.Lock()
	defer bs.mu.Unlock()

	bs.Mode.NextWaveAt = nowMS + 15000
	bs.Mode.Round = 1
	bs.Mode.RoundStartAt = nowMS
	bs.Mode.CollapseTickAt = nowMS + 1000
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

func (bs *BattleState) tickModesLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// 1. Base Mode (maps 12, 14, 50, 169): periodic robot minion wave spawns
	if bs.MapID == 12 || bs.MapID == 14 || bs.MapID == 50 || bs.MapID == 169 {
		if now >= bs.Mode.NextWaveAt {
			bs.Mode.NextWaveAt = now + 30000
			bs.Mode.WaveCount++
			if bs.NPCs == nil {
				bs.NPCs = make(map[uint32]*MapNPC)
			}
			for _, camp := range []uint8{1, 2} {
				npcID := uint32(800000 + bs.Mode.WaveCount*10 + int(camp))
				sx, sy := int16(350), int16(600)
				if camp == 2 {
					sx, sy = 1750, 600
				}
				bs.NPCs[npcID] = &MapNPC{
					ID:             npcID,
					Type:           4,
					Camp:           camp,
					X:              sx,
					Y:              sy,
					HP:             800,
					MaxHP:          800,
					Width:          72,
					Height:         72,
					Alive:          true,
					Attack:         80,
					FireIntervalMS: 1200,
					AlertRange:     380,
				}
			}
			result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("🤖 Đợt Robot thứ %d đã xuất trận!", bs.Mode.WaveCount))
		}
	}

	// 2. Death Mode (maps 30, 40 / ModeType == 4): no respawn during round, best of 3 + 60s shrinking zone
	if bs.ModeType == 4 {
		// Suppress auto-respawn while round is active
		for _, s := range bs.States {
			if !s.Alive {
				s.RespawnAt = 0
			}
		}
		alive1, alive2 := 0, 0
		total1, total2 := 0, 0
		for _, s := range bs.States {
			if s.Camp == 1 {
				total1++
				if s.Alive {
					alive1++
				}
			} else if s.Camp == 2 {
				total2++
				if s.Alive {
					alive2++
				}
			}
		}
		// 60s collapse zone: after 60s, shrink safe radius around center (1050, 650)
		roundElapsed := now - bs.Mode.RoundStartAt
		if roundElapsed >= 60000 && now >= bs.Mode.CollapseTickAt {
			bs.Mode.CollapseTickAt = now + 1000
			shrink := float64((roundElapsed-60000)/1000) * 18.0
			safeR := 900.0 - shrink
			if safeR < 160 {
				safeR = 160
			}
			for id, s := range bs.States {
				if !s.Alive {
					continue
				}
				p := positions[id]
				if p == nil {
					continue
				}
				if math.Hypot(float64(p.X)-1050.0, float64(p.Y)-650.0) > safeR {
					dmg := int32(float64(s.MaxHP) * 0.05)
					if dmg < 30 {
						dmg = 30
					}
					s.HP -= dmg
					if s.HP < 0 {
						s.HP = 0
					}
					result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: id, HP: s.HP})
					result.HpDeltas = append(result.HpDeltas, HpDeltaEvent{ObjID: id, Delta: -dmg, CasterID: id})
					if s.HP == 0 {
						s.Alive = false
						s.Deaths++
						assistIDs := bs.resolveAssistsLocked(0, id, now)
						result.Deaths = append(result.Deaths, DeathEvent{VictimID: id, X: p.X, Y: p.Y, AssistIDs: assistIDs})
					}
				}
			}
		}
		// Check round winner
		var roundWinner uint8
		if total1 > 0 && alive1 == 0 && alive2 > 0 {
			roundWinner = 2
		} else if total2 > 0 && alive2 == 0 && alive1 > 0 {
			roundWinner = 1
		}
		if roundWinner != 0 {
			bs.Scores[roundWinner]++
			if bs.Scores[roundWinner] >= 2 {
				bs.Finished = true
				bs.Winner = roundWinner
				result.GameOver = true
				result.Winner = roundWinner
				result.Scores = bs.Scores
				result.ElapsedMS = int32(now - bs.StartTime)
				return
			}
			bs.Mode.Round++
			bs.Mode.RoundStartAt = now
			bs.AssistContributors = make(map[uint32]map[uint32]int64)
			for id, s := range bs.States {
				s.Alive = true
				s.HP = s.MaxHP
				s.MP = s.MaxMP
				s.RespawnAt = 0
				result.Respawns = append(result.Respawns, RespawnEvent{CharID: id, X: s.SpawnX, Y: s.SpawnY})
			}
			result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("🏆 Phe %d thắng Hiệp %d! Bắt đầu Hiệp %d!", roundWinner, bs.Mode.Round-1, bs.Mode.Round))
		}
	}

	// 3. Escort Mode (map 70): payload (7500 HP, 90% dmg reduction) advances when Camp 1 nearby & uncontested
	if bs.MapID == 70 && now >= bs.Mode.EscortTickAt {
		bs.Mode.EscortTickAt = now + 500
		if bs.Mode.EscortHP <= 0 {
			if bs.Mode.EscortRepairAt == 0 {
				bs.Mode.EscortRepairAt = now + 8000
				result.ModeAnnouncements = append(result.ModeAnnouncements, "🔧 Xe hộ tống bị hỏng! Đang sửa chữa trong 8 giây...")
			} else if now >= bs.Mode.EscortRepairAt {
				bs.Mode.EscortHP = bs.Mode.EscortMaxHP
				bs.Mode.EscortRepairAt = 0
				result.ModeAnnouncements = append(result.ModeAnnouncements, "🚚 Xe hộ tống đã sửa xong và tiếp tục di chuyển!")
			}
		} else {
			c1Near, c2Near := 0, 0
			for id, s := range bs.States {
				if !s.Alive {
					continue
				}
				p := positions[id]
				if p == nil {
					continue
				}
				if math.Hypot(float64(p.X)-bs.Mode.EscortX, float64(p.Y)-bs.Mode.EscortY) <= 220 {
					if s.Camp == 1 {
						c1Near++
					} else if s.Camp == 2 {
						c2Near++
					}
				}
			}
			// Enemy bullets hitting near cart apply 90% reduced damage
			for _, b := range bs.Bullets {
				if b.Camp == 2 {
					bx, by := b.BulletPos(now)
					if math.Hypot(bx-bs.Mode.EscortX, by-bs.Mode.EscortY) <= 65 {
						dmg := int32(math.Round(b.Power * 0.10)) // 90% damage reduction
						if dmg < 1 {
							dmg = 1
						}
						bs.Mode.EscortHP -= dmg
						if bs.Mode.EscortHP < 0 {
							bs.Mode.EscortHP = 0
						}
					}
				}
			}
			if c1Near > 0 && c2Near == 0 {
				gain := float64(c1Near) * 1.2
				if gain > 4.0 {
					gain = 4.0
				}
				bs.Mode.EscortProgress += gain
				if len(bs.Mode.EscortPath) > 1 {
					idx := int(bs.Mode.EscortProgress / 100.0 * float64(len(bs.Mode.EscortPath)-1))
					if idx >= len(bs.Mode.EscortPath) {
						idx = len(bs.Mode.EscortPath) - 1
					}
					bs.Mode.EscortX = float64(bs.Mode.EscortPath[idx].X)
					bs.Mode.EscortY = float64(bs.Mode.EscortPath[idx].Y)
				} else {
					bs.Mode.EscortX += gain * 14.0
				}
				if bs.Mode.EscortProgress >= 100 {
					bs.Mode.EscortProgress = 100
					bs.Scores[1] = 100
					bs.Finished = true
					bs.Winner = 1
					result.GameOver = true
					result.Winner = 1
					result.Scores = bs.Scores
					result.ElapsedMS = int32(now - bs.StartTime)
					result.ModeAnnouncements = append(result.ModeAnnouncements, "🚚 Xe hộ tống đã về đích! Phe 1 chiến thắng!")
				}
			}
		}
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
