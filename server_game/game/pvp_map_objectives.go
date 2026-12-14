package game

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
)

var pvpMapBonusMaps = map[uint32]bool{
	1: true, 4: true, 12: true, 14: true, 17: true, 21: true, 34: true,
	35: true, 36: true, 50: true, 70: true, 169: true, 170: true, 174: true,
	333: true, 334: true,
}

func isPvpObjectiveScoreMap(mapID uint32) bool {
	switch mapID {
	case 7, 9, 10, 12, 14, 30, 37, 40, 50, 70, 169, 170, 174, 333:
		return false
	default:
		return true
	}
}

func (bs *BattleState) initPvpMapObjectivesLocked(nowMS int64) {
	if bs.Mode.IsPve || bs.MapID == 40002 {
		return
	}
	if bs.NPCs == nil {
		bs.NPCs = make(map[uint32]*MapNPC)
	}
	c9 := bs.MapFeat.Chunk9
	if bs.MapID == 1 && bs.MapFeat.MayaQuest == nil {
		bs.MapFeat.MayaQuest = &MayaQuestState{
			HunterCamp: uint8(1 + rand.Intn(2)),
			DueAt:      nowMS + 93000,
		}
	}
	if bs.MapID == 333 || bs.MapID == 174 {
		bs.Mode.NextWaveAt = nowMS + 10000
	}

	if len(c9.Rules) > 0 {
		for _, r := range c9.Rules {
			if len(r.NpcIDs) == 0 {
				continue
			}
			tpl := r.NpcIDs[0]
			logic := c9.Logics[r.LogicID]
			if logic == nil {
				logic = c9.Logics[1]
			}
			switch tpl {
			case 2100, 2101: // Map 19, 35 Robo
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 1800, MaxHP: 1800, Camp: r.Camp, Width: 64, Height: 64, Alive: true,
					Attack: 187, EnergyAtk: 187, Armor: 100, EnergyArmor: 200,
					FireIntervalMS: 2250, AlertRange: 480, TurretSkill: 1000006, Speed: 60,
					PvpKind: "robo", RespawnMS: 30000, InitBuffs: []uint32{30101},
					StartPointID: r.CreatePointID, CurPointID: r.CreatePointID,
					PointGraph: logic, Segments: c9.Segments,
				}
			case 2102: // Map 1 Maya Chieftain
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 1494, MaxHP: 1494, Camp: r.Camp, Width: 68, Height: 68, Alive: true,
					Attack: 302, EnergyAtk: 302, Armor: 225, EnergyArmor: 225,
					FireIntervalMS: 4000, AlertRange: 480, TurretSkill: 1000041, Speed: 90,
					PvpKind: "chieftain", RespawnMS: 30000,
					StartPointID: r.CreatePointID, CurPointID: r.CreatePointID,
					PointGraph: logic, Segments: c9.Segments,
				}
			case 2104: // Map 1 Spider Nest (2 dormant spiders spawned when crate at nest breaks; ignore negative-time duplicates)
				if r.BeginSec != -1 {
					continue
				}
				for i := 0; i < 2; i++ {
					id := bs.allocDynamicObjectIDLocked(5)
					bs.NPCs[id] = &MapNPC{
						ID: id, Template: 2104, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
						HP: 0, MaxHP: 139, Camp: 0, Width: 48, Height: 48, Alive: false,
						Attack: 306, EnergyAtk: 306, Armor: 113, EnergyArmor: 113,
						FireIntervalMS: 1000, AlertRange: 100, Speed: 140,
						PvpKind: "mine_spider", NoDrop: true, NoRespawn: true, NestPointID: r.CreatePointID,
					}
				}
			case 2401, 2402: // Map 17 KFC Mascots
				id := bs.allocDynamicObjectIDLocked(5)
				buff := uint32(249)
				if r.Camp == 2 {
					buff = 250
				}
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 5000, MaxHP: 5000, Camp: r.Camp, Width: 64, Height: 64, Alive: true,
					Armor: 25, EnergyArmor: 25, FireIntervalMS: 10000, AlertRange: 216, Speed: 60,
					PvpKind: "mascot", RespawnMS: 30000, InitBuffs: []uint32{buff},
					StartPointID: r.CreatePointID, CurPointID: r.CreatePointID,
					PointGraph: logic, Segments: c9.Segments, NextSkillAt: nowMS + 10000,
				}
			case 2107, 2108: // Map 18 Totems
				id := bs.allocDynamicObjectIDLocked(5)
				buff := uint32(260)
				if tpl == 2108 {
					buff = 261
				}
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 336, MaxHP: 336, Camp: r.Camp, Width: 64, Height: 64, Alive: true,
					Armor: 226, EnergyArmor: 226, PvpKind: "totem", RespawnMS: 30000, NoDrop: true,
					InitBuffs: []uint32{buff},
				}
			case 2301, 2303, 2305: // Map 20, 36 Cows / MineCarts
				route := BuildLinearRoute(r.CreatePointID, logic, c9.Segments)
				if len(route) == 0 {
					route = []Point{{X: r.X, Y: r.Y}}
				}
				barnCamp := uint8(3 - r.Camp)
				if barnCamp < 1 || barnCamp > 2 {
					barnCamp = 1
				}
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: -1, MaxHP: -1, Camp: r.Camp, Width: 64, Height: 64, Alive: true,
					Speed: 100, AlertRange: 240, PvpKind: "cow",
					DamageImmune: true, Untargetable: true, NoDrop: true, RespawnMS: 3000,
					Route: route, RouteIdx: 1, BarnCamp: barnCamp, Herders: make(map[uint32]bool),
				}
			case 2302, 2304: // Map 20, 36 Barns (invincible stationary scenery)
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: -1, MaxHP: -1, Camp: r.Camp, Width: 72, Height: 72, Alive: true,
					PvpKind: "barn", DamageImmune: true, Untargetable: true, NoDrop: true,
				}
			case 1703, 1704: // Map 21 Energy Towers
				id := bs.allocDynamicObjectIDLocked(5)
				buff := uint32(1030003)
				if tpl == 1704 {
					buff = 1030004
				}
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 10800, MaxHP: 10800, Camp: r.Camp, Width: 72, Height: 72, Alive: true,
					Armor: 226, EnergyArmor: 226, PvpKind: "energy_tower", RespawnMS: 30000, NoDrop: true,
					InitBuffs: []uint32{buff},
				}
			case 1701, 1702: // Map 21 Electric Towers (invincible chain lightning)
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: tpl, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: -1, MaxHP: -1, Camp: r.Camp, Width: 72, Height: 72, Alive: true,
					Armor: 159, EnergyArmor: 159, AlertRange: 450, FireIntervalMS: 5000,
					PvpKind: "electric_tower", DamageImmune: true, Untargetable: true, NoDrop: true,
					InitBuffs: []uint32{1030005},
				}
			case 1601: // Map 70 BombCart (skip BeginSec < 0 endpoint markers)
				if r.BeginSec < 0 {
					continue
				}
				route := BuildLinearRoute(r.CreatePointID, logic, c9.Segments)
				if len(route) == 0 {
					route = []Point{{X: r.X, Y: r.Y}}
				}
				lengths, totalLen := computeRouteLengths(route)
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: 1601, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 7500, MaxHP: 7500, Camp: r.Camp, Width: 64, Height: 64, Alive: true,
					Armor: 113, EnergyArmor: 113, AlertRange: 200, PvpKind: "bomb_cart",
					RespawnMS: 10000, NoDrop: true, Route: route, RouteLengths: lengths,
					RouteTotalLen: totalLen, RouteIdx: 1, Herders: make(map[uint32]bool),
					CartBuffs: make(map[uint32]bool),
				}
			case 3260216: // Map 170 Tornadoes
				route := BuildLinearRoute(r.CreatePointID, logic, c9.Segments)
				if len(route) < 2 {
					route = []Point{{X: r.X, Y: r.Y}, {X: r.X + 400, Y: r.Y}}
				}
				delayMS := r.BeginSec * 1000
				if delayMS < 0 {
					delayMS = 0
				}
				id := bs.allocDynamicObjectIDLocked(5)
				bs.NPCs[id] = &MapNPC{
					ID: id, Template: 3260216, X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
					HP: 0, MaxHP: -1, Camp: 0, Width: 72, Height: 72, Alive: false,
					Speed: 100, PvpKind: "tornado", DamageImmune: true, Untargetable: true, NoDrop: true,
					Route: route, RouteIdx: 1, SpawnDelayMS: delayMS, SpawnDueAt: nowMS + delayMS,
					InitBuffs: []uint32{10400192},
				}
			}
		}
	} else {
		// Minimal unit-test fallback when StaticDir wasn't loaded
		switch bs.MapID {
		case 70:
			route := bs.Mode.EscortPath
			if len(route) < 2 {
				route = []Point{{X: 400, Y: 600}, {X: 1600, Y: 600}}
			}
			lengths, totalLen := computeRouteLengths(route)
			id := bs.allocDynamicObjectIDLocked(5)
			bs.NPCs[id] = &MapNPC{
				ID: id, Template: 1601, X: route[0].X, Y: route[0].Y, SpawnX: route[0].X, SpawnY: route[0].Y,
				HP: 7500, MaxHP: 7500, Camp: 1, Width: 64, Height: 64, Alive: true,
				Armor: 113, EnergyArmor: 113, AlertRange: 200, PvpKind: "bomb_cart",
				RespawnMS: 10000, NoDrop: true, Route: route, RouteLengths: lengths,
				RouteTotalLen: totalLen, RouteIdx: 1, Herders: make(map[uint32]bool), CartBuffs: make(map[uint32]bool),
			}
		case 170:
			route := []Point{{X: 700, Y: 500}, {X: 1400, Y: 500}, {X: 700, Y: 500}}
			id := bs.allocDynamicObjectIDLocked(5)
			bs.NPCs[id] = &MapNPC{
				ID: id, Template: 3260216, X: route[0].X, Y: route[0].Y, SpawnX: route[0].X, SpawnY: route[0].Y,
				HP: 0, MaxHP: -1, Camp: 0, Width: 72, Height: 72, Alive: false, Speed: 100,
				PvpKind: "tornado", DamageImmune: true, Untargetable: true, NoDrop: true,
				Route: route, RouteIdx: 1, SpawnDelayMS: 0, SpawnDueAt: nowMS, InitBuffs: []uint32{10400192},
			}
		}
	}
	bs.MapFeat.ObjectivesInit = true
}

func computeRouteLengths(route []Point) ([]float64, float64) {
	if len(route) < 2 {
		return nil, 0
	}
	lengths := make([]float64, len(route)-1)
	var total float64
	for i := 0; i < len(route)-1; i++ {
		d := math.Hypot(float64(route[i+1].X-route[i].X), float64(route[i+1].Y-route[i].Y))
		lengths[i] = d
		total += d
	}
	return lengths, total
}

// DynamicMapSpawnNPCs returns initial alive dynamic (chunk 9) NPCs that must be sent via S1556 on battle entry/rejoin.
func (bs *BattleState) DynamicMapSpawnNPCs() []*MapNPC {
	bs.mu.Lock()
	defer bs.mu.Unlock()
	var ids []uint32
	for id, npc := range bs.NPCs {
		if npc != nil && npc.Alive && (id>>26) == 5 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]*MapNPC, len(ids))
	for i, id := range ids {
		out[i] = bs.NPCs[id]
	}
	return out
}

func (bs *BattleState) tickPvpMapObjectivesLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if bs.Mode.IsPve || bs.MapID == 40002 || bs.ModeType == 4 {
		return
	}
	if bs.IntroUntil > 0 && now < bs.IntroUntil {
		return
	}

	// Map passive buffs (10400231, 10400232, 10400233) per Python quicksand_map.py
	if pvpMapBonusMaps[bs.MapID] {
		for id, s := range bs.States {
			if !s.Alive {
				continue
			}
			for _, b := range []uint32{10400231, 10400232, 10400233} {
				bs.ensureTimedBuffLocked(id, b, -1, 0, now, result)
			}
		}
	}

	// Map 50 BaseRobot waves from Chunk 9 (only rules whose NpcIDs start with 2431/2432)
	bs.tickBaseRobotWavesLocked(now, result)

	// Map 333 & Map 174 (3-lane MOBA / Base): fountain heal/laser zones & 3-lane creep waves
	if bs.MapID == 333 || bs.MapID == 174 {
		bs.tickMap333ZonesLocked(positions, now, result)
		bs.tickMap333WavesLocked(now, result)
	}

	// Map 1 Maya 90s Chieftain Quest announcement & timeout
	if bs.MapID == 1 && bs.MapFeat.MayaQuest != nil {
		q := bs.MapFeat.MayaQuest
		if bs.IntroUntil > 0 && q.DueAt < bs.IntroUntil+90000 && !q.Announced {
			q.DueAt = bs.IntroUntil + 90000
		}
		if !q.Announced {
			q.Announced = true
			hunterName := "xanh"
			if q.HunterCamp == 2 {
				hunterName = "đỏ"
			}
			result.ModeAnnouncements = append(result.ModeAnnouncements,
				fmt.Sprintf("Thử thách 90s: phe %s hạ 2 Tù Trưởng địch; phe kia bảo vệ. Bên hoàn thành +3 điểm.", hunterName))
		}
		if !q.Finished && now >= q.DueAt {
			bs.finishMayaQuestLocked(3-q.HunterCamp, result)
			if bs.Finished {
				return
			}
		}
	}

	// Deterministic tick order over NPCs
	ids := make([]uint32, 0, len(bs.NPCs))
	for id := range bs.NPCs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	for _, id := range ids {
		npc := bs.NPCs[id]
		if npc == nil || npc.PvpKind == "" {
			continue
		}
		switch npc.PvpKind {
		case "robo", "chieftain":
			bs.tickRespawnableNpcLocked(npc, now, result)
			if npc.Alive && (npc.TauntUntil <= now || npc.TauntCasterID == 0) {
				bs.tickGraphPatrolLocked(npc, now, result)
				bs.tickMobileNpcShooterLocked(npc, positions, now, result)
			}
		case "base_robot":
			if npc.Alive && (npc.TauntUntil <= now || npc.TauntCasterID == 0) {
				bs.tickBaseRobotLocked(npc, positions, now, result)
			}
		case "lane_creep":
			if npc.Alive && (npc.TauntUntil <= now || npc.TauntCasterID == 0) {
				bs.tickLaneCreepLocked(npc, positions, now, result)
				if bs.Finished {
					return
				}
			}
		case "mine_spider":
			if npc.Alive && (npc.TauntUntil <= now || npc.TauntCasterID == 0) {
				bs.tickMineSpiderLocked(npc, positions, now, result)
			}
		case "mascot":
			bs.tickRespawnableNpcLocked(npc, now, result)
			if npc.Alive {
				if npc.TauntUntil <= now || npc.TauntCasterID == 0 {
					bs.tickGraphPatrolLocked(npc, now, result)
				}
				bs.tickMascotHealLocked(npc, positions, now, result)
			}
		case "totem":
			bs.tickRespawnableNpcLocked(npc, now, result)
		case "cow":
			bs.tickCowObjectiveLocked(npc, positions, now, result)
			if bs.Finished {
				return
			}
		case "energy_tower":
			bs.tickRespawnableNpcLocked(npc, now, result)
			if npc.Alive {
				bs.tickEnergyTowerLocked(npc, positions, now, result)
			}
		case "electric_tower":
			bs.tickElectricTowerLocked(npc, positions, now, result)
		case "bomb_cart":
			bs.tickRespawnableNpcLocked(npc, now, result)
			if npc.Alive {
				bs.tickBombCartLocked(npc, positions, now, result)
				if bs.Finished {
					return
				}
			}
		case "tornado":
			bs.tickTornadoLocked(npc, positions, now, result)
		}
	}
}

func (bs *BattleState) tickBaseRobotWavesLocked(now int64, result *TickResult) {
	rules := bs.MapFeat.Chunk9.Rules
	if len(rules) == 0 {
		return
	}
	for i := range rules {
		r := &rules[i]
		if len(r.NpcIDs) == 0 || (r.NpcIDs[0] != 2431 && r.NpcIDs[0] != 2432) {
			continue
		}
		// Match corresponding WaveRule timing in bs.Mode.WaveRules by matching Camp/Pos
		var due *MapWaveRule
		for j := range bs.Mode.WaveRules {
			wr := &bs.Mode.WaveRules[j]
			if wr.Camp == r.Camp && wr.X == r.X && wr.Y == r.Y {
				due = wr
				break
			}
		}
		if due == nil {
			iv := r.IntervalSec * 1000
			if iv <= 0 {
				iv = 90000
			}
			bs.Mode.WaveRules = append(bs.Mode.WaveRules, MapWaveRule{
				Camp: r.Camp, X: r.X, Y: r.Y, BeginMS: r.BeginSec * 1000, IntervalMS: iv,
				NextSpawnAt: bs.StartTime + r.BeginSec*1000, NpcIDs: r.NpcIDs,
			})
			due = &bs.Mode.WaveRules[len(bs.Mode.WaveRules)-1]
		}
		if bs.IntroUntil > 0 && due.NextSpawnAt < bs.IntroUntil+due.BeginMS && due.BeginMS > 0 && bs.Mode.WaveCount == 0 {
			due.NextSpawnAt = bs.IntroUntil + due.BeginMS
		}
		if now < due.NextSpawnAt {
			continue
		}
		iv := r.IntervalSec * 1000
		if iv <= 0 {
			iv = 90000
		}
		due.NextSpawnAt += iv
		logic := bs.MapFeat.Chunk9.Logics[r.LogicID]
		if logic == nil {
			logic = bs.MapFeat.Chunk9.Logics[1]
		}
		id := bs.allocDynamicObjectIDLocked(5)
		bot := &MapNPC{
			ID: id, Template: r.NpcIDs[0], X: r.X, Y: r.Y, SpawnX: r.X, SpawnY: r.Y,
			HP: 2598, MaxHP: 2598, Camp: r.Camp, Width: 64, Height: 64, Alive: true,
			Attack: 406, EnergyAtk: 406, Armor: 191, EnergyArmor: 191,
			FireIntervalMS: 2400, AlertRange: 650, TurretSkill: 1000165, Speed: 90,
			PvpKind: "base_robot", NoDrop: true, NoRespawn: true,
			StartPointID: r.CreatePointID, CurPointID: r.CreatePointID,
			PointGraph: logic, Segments: bs.MapFeat.Chunk9.Segments,
		}
		bs.NPCs[id] = bot
		result.AddedNPCs = append(result.AddedNPCs, bot)
	}
}

func (bs *BattleState) tickRespawnableNpcLocked(npc *MapNPC, now int64, result *TickResult) {
	if npc.Alive || npc.NoRespawn || npc.RespawnAt <= 0 || now < npc.RespawnAt {
		return
	}
	npc.Alive = true
	npc.HP = npc.MaxHP
	npc.X = npc.SpawnX
	npc.Y = npc.SpawnY
	npc.CurPointID = npc.StartPointID
	npc.PrevPointID = 0
	npc.Route = nil
	npc.RouteIdx = 0
	npc.MoveStartAt = 0
	npc.MoveEndAt = 0
	npc.MoveSpeed = 0
	npc.BurstLeft = 0
	npc.RespawnAt = 0
	if npc.PvpKind == "mascot" {
		npc.NextSkillAt = now + 10000
	}
	if npc.PvpKind == "energy_tower" {
		npc.EnergyReadyAt = now
		npc.NextSkillAt = now
	}
	if npc.PvpKind == "bomb_cart" {
		npc.RouteIdx = 1
		npc.Herders = make(map[uint32]bool)
		npc.CartBuffs = make(map[uint32]bool)
	}
	result.AddedNPCs = append(result.AddedNPCs, npc)
	for _, b := range npc.InitBuffs {
		bf := BuffEvent{TargetID: npc.ID, TemplateID: b, InstID: b, Stacks: 1, DurationMS: 0xFFFFFFFF}
		result.Buffs = append(result.Buffs, bf)
	}
}

func (bs *BattleState) advanceNpcLinearMotionLocked(npc *MapNPC, now int64) bool {
	if npc.MoveSpeed <= 0 || npc.MoveEndAt <= npc.MoveStartAt {
		return false
	}
	if now >= npc.MoveEndAt {
		npc.X = npc.MoveDestX
		npc.Y = npc.MoveDestY
		npc.MoveSpeed = 0
		npc.MoveStartAt = 0
		npc.MoveEndAt = 0
		return true // reached segment end
	}
	t := float64(now-npc.MoveStartAt) / float64(npc.MoveEndAt-npc.MoveStartAt)
	npc.X = int16(math.Round(float64(npc.MoveStartX) + float64(npc.MoveDestX-npc.MoveStartX)*t))
	npc.Y = int16(math.Round(float64(npc.MoveStartY) + float64(npc.MoveDestY-npc.MoveStartY)*t))
	return false
}

func (bs *BattleState) startNpcSegmentMoveLocked(npc *MapNPC, dest Point, speed int16, now int64, result *TickResult) {
	bs.startNpcSegmentMoveLockedEx(npc, dest, speed, 3, now, result)
}

func (bs *BattleState) startNpcSegmentMoveLockedEx(npc *MapNPC, dest Point, speed int16, moveType uint8, now int64, result *TickResult) {
	if speed <= 0 {
		return
	}
	dist := math.Hypot(float64(dest.X-npc.X), float64(dest.Y-npc.Y))
	if dist < 1 {
		npc.X = dest.X
		npc.Y = dest.Y
		return
	}
	dur := int64(math.Round(dist * 1000.0 / float64(speed)))
	if dur < 50 {
		dur = 50
	}
	npc.MoveStartX = npc.X
	npc.MoveStartY = npc.Y
	npc.MoveDestX = dest.X
	npc.MoveDestY = dest.Y
	npc.MoveStartAt = now
	npc.MoveEndAt = now + dur
	npc.MoveSpeed = speed
	result.Moves = append(result.Moves, MoveEvent{
		TargetID: npc.ID, DestX: dest.X, DestY: dest.Y, Speed: speed, MoveType: moveType,
	})
}

func (bs *BattleState) stopNpcMotionLocked(npc *MapNPC, result *TickResult) {
	if npc.MoveSpeed <= 0 {
		return
	}
	npc.MoveSpeed = 0
	npc.MoveStartAt = 0
	npc.MoveEndAt = 0
	result.Moves = append(result.Moves, MoveEvent{
		TargetID: npc.ID, DestX: npc.X, DestY: npc.Y, Speed: 0, MoveType: 0,
	})
}

func (bs *BattleState) tickGraphPatrolLocked(npc *MapNPC, now int64, result *TickResult) {
	if npc.Speed <= 0 || len(npc.PointGraph) == 0 {
		return
	}
	if npc.MoveSpeed > 0 {
		if !bs.advanceNpcLinearMotionLocked(npc, now) {
			return
		}
		npc.RouteIdx++
	}
	if npc.RouteIdx >= len(npc.Route) {
		nexts := npc.PointGraph[npc.CurPointID]
		if len(nexts) == 0 {
			return
		}
		var choices []int
		for _, n := range nexts {
			if n != npc.PrevPointID {
				choices = append(choices, n)
			}
		}
		if len(choices) == 0 {
			choices = nexts
		}
		nextPt := choices[rand.Intn(len(choices))]
		pts := SimplifyCollinearRoute(LookupSegmentPoints(npc.Segments, npc.CurPointID, nextPt))
		npc.PrevPointID = npc.CurPointID
		npc.CurPointID = nextPt
		npc.Route = pts
		npc.RouteIdx = 0
		if len(pts) > 0 && math.Hypot(float64(pts[0].X-npc.X), float64(pts[0].Y-npc.Y)) < 24 {
			npc.RouteIdx = 1
		}
	}
	if npc.RouteIdx < len(npc.Route) {
		bs.startNpcSegmentMoveLocked(npc, npc.Route[npc.RouteIdx], int16(npc.Speed), now, result)
	}
}

func (bs *BattleState) tickMobileNpcShooterLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// Burst queue (Robo 3-shot burst at 0, +300, +600ms)
	if npc.BurstLeft > 0 && now >= npc.BurstNextAt {
		npc.BurstLeft--
		npc.BurstNextAt = now + 300
		if npc.X != npc.BurstDestX || npc.Y != npc.BurstDestY {
			bs.fireNpcBulletLocked(npc, npc.TurretSkill, npc.BurstDestX, npc.BurstDestY, 100, "energy", 600, 800, 0, now, result)
		}
		return
	}
	if now < npc.TurretNextShotAt {
		return
	}
	bestID, bestPos := bs.nearestEnemyTankLocked(npc.Camp, npc.X, npc.Y, float64(npc.AlertRange), positions, now)
	if bestID == 0 || bestPos == nil {
		return
	}
	npc.TurretNextShotAt = now + int64(npc.FireIntervalMS)
	school := "energy"
	if npc.PvpKind == "chieftain" {
		school = "physical"
	}
	bs.fireNpcBulletLocked(npc, npc.TurretSkill, bestPos.X, bestPos.Y, 100, school, 600, 800, 0, now, result)
	if npc.PvpKind == "robo" {
		npc.BurstLeft = 2
		npc.BurstDestX = bestPos.X
		npc.BurstDestY = bestPos.Y
		npc.BurstNextAt = now + 300
	}
}

func (bs *BattleState) tickBaseRobotLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// Shoot enemy tanks or enemy structures/robots within AlertRange (650px), otherwise advance along lane
	bestID, bestPos := bs.nearestEnemyTankLocked(npc.Camp, npc.X, npc.Y, float64(npc.AlertRange), positions, now)
	var targetX, targetY int16
	hasTarget := false
	if bestID != 0 && bestPos != nil {
		targetX, targetY, hasTarget = bestPos.X, bestPos.Y, true
	} else {
		bestD := float64(npc.AlertRange)
		for _, other := range bs.NPCs {
			if other == nil || !other.Alive || other.Camp == npc.Camp || other.Camp == 0 || other.DamageImmune || other.MaxHP < 0 {
				continue
			}
			if d := math.Hypot(float64(other.X-npc.X), float64(other.Y-npc.Y)); d <= bestD {
				bestD = d
				targetX, targetY, hasTarget = other.X, other.Y, true
			}
		}
	}
	if hasTarget {
		bs.stopNpcMotionLocked(npc, result)
		if now >= npc.TurretNextShotAt {
			npc.TurretNextShotAt = now + int64(npc.FireIntervalMS)
			bs.fireNpcBulletLocked(npc, 1000165, targetX, targetY, 180, "physical", 700, 1000, 0, now, result)
		}
		return
	}
	bs.tickGraphPatrolLocked(npc, now, result)
}

func (bs *BattleState) creepMeleeStrikeTankLocked(npc *MapNPC, tankID uint32, tankPos *MemberPos, now int64, result *TickResult) {
	if npc == nil || tankID == 0 || tankPos == nil {
		return
	}
	ts := bs.States[tankID]
	if ts == nil || !ts.Alive || now < ts.DamageImmuneUntil {
		return
	}
	var armor float64
	if cfg := GetTankConfig(ts.TankID); cfg != nil {
		armor = cfg.Combat.Armor
	}
	dmg := int32(math.Round(CalculateDamage(DamageParams{
		Raw: float64(npc.Attack), School: "physical", TargetArmor: armor,
	})))
	if dmg < 1 {
		dmg = 1
	}
	bs.applyEnvironmentTrueDamageLocked(tankID, dmg, tankPos.X, tankPos.Y, now, result)
	result.NpcSkills = append(result.NpcSkills, NpcSkillEvent{
		CasterID: npc.ID, TargetID: tankID, Template: npc.TurretSkill,
		StartX: npc.X, StartY: npc.Y, DestX: tankPos.X, DestY: tankPos.Y,
	})
}

func (bs *BattleState) isTargetUntargetableLocked(s *MemberState, now int64) bool {
	if s == nil || !s.Alive {
		return true
	}
	return s.DamageImmuneUntil > now ||
		isAreaExiledOrStasisLocked(s, now) ||
		(hasActiveEffectLocked(s, BuffEffectStealth, now) && !hasActiveEffectLocked(s, 32, now)) ||
		hasActiveEffectLocked(s, 21, now)
}

func (bs *BattleState) attackTauntedNpcTargetLocked(npc *MapNPC, targetID uint32, targetPos *MemberPos, now int64, result *TickResult) {
	if npc == nil || targetPos == nil {
		return
	}
	switch npc.PvpKind {
	case "mascot", "mine_spider":
		return
	case "lane_creep":
		_, _, _, _, _, _, _, isMelee := newMap333CreepSpec(npc.Template)
		if isMelee {
			bs.creepMeleeStrikeTankLocked(npc, targetID, targetPos, now, result)
			return
		}
		bs.fireNpcBulletLocked(npc, npc.TurretSkill, targetPos.X, targetPos.Y, float64(npc.Attack), "physical", 520, 1000, 0, now, result)
	case "base_robot":
		skillID := npc.TurretSkill
		if skillID == 0 {
			skillID = 1000165
		}
		raw := float64(npc.Attack)
		if raw <= 0 {
			raw = 180
		}
		bs.fireNpcBulletLocked(npc, skillID, targetPos.X, targetPos.Y, raw, "physical", 700, 1000, 0, now, result)
	case "robo", "chieftain":
		school := "energy"
		if npc.PvpKind == "chieftain" {
			school = "physical"
		}
		raw := 100.0
		if npc.Attack > 0 {
			raw = float64(npc.Attack)
		}
		bs.fireNpcBulletLocked(npc, npc.TurretSkill, targetPos.X, targetPos.Y, raw, school, 600, 800, 0, now, result)
	default:
		if npc.Attack <= 0 {
			return
		}
		bs.fireNpcBulletLocked(npc, npc.TurretSkill, targetPos.X, targetPos.Y, float64(npc.Attack), "physical", 600, 1000, 0, now, result)
	}
}

func (bs *BattleState) clearNPCTauntLocked(npc *MapNPC, result *TickResult) {
	if npc == nil || (npc.TauntCasterID == 0 && npc.TauntUntil == 0) {
		return
	}
	npc.TauntCasterID = 0
	npc.TauntUntil = 0
	npc.TauntNextStepAt = 0
	bs.stopNpcMotionLocked(npc, result)
	for _, bid := range []uint32{314303, 314304, 314305} {
		result.Buffs = append(result.Buffs, BuffEvent{Remove: true, TargetID: npc.ID, TemplateID: bid, InstID: bid})
	}
}

func (bs *BattleState) tickTauntsLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// 1. Taunted player/bot tanks: slow walk toward caster stopping at 72px + forced slot-0 basic attack
	if len(bs.States) > 0 {
		ids := make([]uint32, 0, len(bs.States))
		for id := range bs.States {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			s := bs.States[id]
			if s == nil || !s.Alive || s.ActiveBuffs == nil {
				continue
			}
			var tauntBuff *ActiveBuff
			for _, b := range s.ActiveBuffs {
				if b.EffectType == BuffEffectTaunt && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
					bc := b
					tauntBuff = &bc
					break
				}
			}
			if tauntBuff == nil {
				continue
			}
			cs := bs.States[tauntBuff.CasterID]
			pos := positions[id]
			wolfPos := positions[tauntBuff.CasterID]
			if cs == nil || !cs.Alive || cs.Camp == s.Camp || isInStasisLocked(cs, now) || pos == nil || wolfPos == nil {
				clearWolfTauntDebuffsLocked(id, s, result)
				if pos != nil {
					result.Moves = append(result.Moves, MoveEvent{
						TargetID: id, DestX: pos.X, DestY: pos.Y, Speed: 0, MoveType: 5,
					})
				}
				continue
			}
			if isAreaExiledOrStasisLocked(s, now) {
				continue
			}

			dist := math.Hypot(float64(wolfPos.X-pos.X), float64(wolfPos.Y-pos.Y))
			if now >= s.TauntNextStepAt {
				s.TauntNextStepAt = now + 100
				if !hasActiveEffectLocked(s, BuffEffectStun, now) && !hasActiveEffectLocked(s, BuffEffectRoot, now) && dist > 72 {
					cfg := s.tankConfig()
					baseSpd := int32(160)
					if cfg != nil && cfg.MoveSpeed > 0 {
						baseSpd = int32(cfg.MoveSpeed)
					}
					walkSpd := CalcMoveSpeedLocked(s, baseSpd, now)
					if walkSpd > 0 {
						stepDist := math.Min(dist-72.0, math.Max(2.0, float64(walkSpd)*0.12))
						if tauntBuff.ExpiresAt > 0 {
							remMS := float64(tauntBuff.ExpiresAt - now)
							if maxRem := float64(walkSpd) * (remMS / 1000.0); maxRem > 0 && maxRem < stepDist {
								stepDist = maxRem
							}
						}
						if stepDist >= 1.0 {
							stepX, stepY := Aimed(pos.X, pos.Y, wolfPos.X, wolfPos.Y, int16(math.Round(stepDist)), false)
							lx, ly := ClipTankMotion(bs.MoveWalls, pos.X, pos.Y, stepX, stepY, bs.MapBounds)
							if lx != pos.X || ly != pos.Y {
								actualDist := math.Hypot(float64(lx-pos.X), float64(ly-pos.Y))
								durMS := int64(math.Round(actualDist * 1000.0 / float64(walkSpd)))
								if durMS < 100 {
									durMS = 100
								}
								s.TauntNextStepAt = now + durMS
								result.Moves = append(result.Moves, MoveEvent{
									TargetID: id, DestX: lx, DestY: ly, Speed: int16(walkSpd), MoveType: 1,
								})
							}
						}
					}
				} else if dist <= 72 {
					result.Moves = append(result.Moves, MoveEvent{
						TargetID: id, DestX: pos.X, DestY: pos.Y, Speed: 0, MoveType: 5,
					})
				}
			}

			// Forced basic attack (slot 0) toward caster
			if !bs.isTargetUntargetableLocked(cs, now) &&
				canCastForcedBasicLocked(s, now) &&
				(s.Cooldowns == nil || s.Cooldowns[0] <= now) {
				cfg := s.tankConfig()
				basicRange := BotBasicRange(bs, s, cfg, now)
				if basicRange < 192 {
					basicRange = 192
				}
				if dist <= basicRange {
					if blocked, _ := SegmentHitsWall(bs.Walls, float64(pos.X), float64(pos.Y), float64(wolfPos.X), float64(wolfPos.Y)); !blocked {
						result.ForcedBasicAttacks = append(result.ForcedBasicAttacks, ForcedBasicEvent{
							AttackerID: id,
							TargetID:   tauntBuff.CasterID,
							DestX:      wolfPos.X,
							DestY:      wolfPos.Y,
						})
					}
				}
			}
		}
	}

	// 2. Taunted combat NPCs/monsters: slow walk toward caster + attack caster
	if len(bs.NPCs) > 0 {
		npcIDs := make([]uint32, 0, len(bs.NPCs))
		for id, npc := range bs.NPCs {
			if npc != nil && (npc.TauntUntil > 0 || npc.TauntCasterID != 0) {
				npcIDs = append(npcIDs, id)
			}
		}
		sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
		for _, id := range npcIDs {
			npc := bs.NPCs[id]
			if npc == nil || !npc.Alive || now >= npc.TauntUntil || npc.TauntCasterID == 0 {
				bs.clearNPCTauntLocked(npc, result)
				continue
			}
			cs := bs.States[npc.TauntCasterID]
			wolfPos := positions[npc.TauntCasterID]
			if cs == nil || !cs.Alive || cs.Camp == npc.Camp || isInStasisLocked(cs, now) || wolfPos == nil {
				bs.clearNPCTauntLocked(npc, result)
				continue
			}
			if npc.MoveSpeed > 0 {
				bs.advanceNpcLinearMotionLocked(npc, now)
			}
			dist := math.Hypot(float64(wolfPos.X-npc.X), float64(wolfPos.Y-npc.Y))
			if npc.MoveSpeed == 0 && dist > 72 && npc.Speed > 0 && now >= npc.TauntNextStepAt {
				spd := int16(math.Round(float64(npc.Speed) * 0.15))
				if spd < 1 {
					spd = 1
				}
				stepDist := math.Min(dist-72.0, math.Max(2.0, float64(spd)*0.12))
				if stepDist >= 1.0 {
					tx, ty := Aimed(npc.X, npc.Y, wolfPos.X, wolfPos.Y, int16(math.Round(stepDist)), false)
					lx, ly := ClipTankMotion(bs.MoveWalls, npc.X, npc.Y, tx, ty, bs.MapBounds)
					if lx != npc.X || ly != npc.Y {
						bs.startNpcSegmentMoveLockedEx(npc, Point{X: lx, Y: ly}, spd, 1, now, result)
						npc.TauntNextStepAt = npc.MoveEndAt
					} else {
						npc.TauntNextStepAt = now + 100
					}
				}
			} else if dist <= 72 && npc.MoveSpeed > 0 {
				bs.stopNpcMotionLocked(npc, result)
			}

			atkRange := float64(npc.AlertRange)
			if atkRange <= 0 {
				atkRange = 192
			}
			if !bs.isTargetUntargetableLocked(cs, now) && dist <= atkRange && now >= npc.TurretNextShotAt {
				if blocked, _ := SegmentHitsWall(bs.Walls, float64(npc.X), float64(npc.Y), float64(wolfPos.X), float64(wolfPos.Y)); !blocked {
					iv := int64(npc.FireIntervalMS)
					if iv <= 0 {
						iv = 1000
					}
					npc.TurretNextShotAt = now + iv
					bs.attackTauntedNpcTargetLocked(npc, npc.TauntCasterID, wolfPos, now, result)
				}
			}
		}
	}
}

func (bs *BattleState) tickMascotHealLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if now < npc.NextSkillAt {
		return
	}
	npc.NextSkillAt = now + 10000
	for id, s := range bs.States {
		if !s.Alive || s.Camp != npc.Camp || s.DamageImmuneUntil > now || s.HP >= s.MaxHP {
			continue
		}
		p := positions[id]
		if p == nil || math.Hypot(float64(p.X-npc.X), float64(p.Y-npc.Y)) > 216 {
			continue
		}
		if hit, _ := SegmentHitsWall(bs.Walls, float64(npc.X), float64(npc.Y), float64(p.X), float64(p.Y)); hit {
			continue
		}
		rawHeal := 300.0 + float64(s.MaxHP)*0.05
		wounds := WoundReductionsLocked(s, now)
		heal := int32(CalculateHeal(HealParams{
			Raw: rawHeal, IncomingBonus: AttrBonusLocked(s, now, AttrHealMod), WoundReductions: wounds,
		}))
		if heal > 0 {
			bs.ApplyHealLocked(id, heal, npc.ID, now, result)
		}
		result.NpcSkills = append(result.NpcSkills, NpcSkillEvent{
			CasterID: npc.ID, TargetID: id, Template: 1000058, StartX: npc.X, StartY: npc.Y, DestX: p.X, DestY: p.Y,
		})
	}
}

func (bs *BattleState) tickCowObjectiveLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if !npc.Alive {
		if npc.RespawnAt > 0 && now >= npc.RespawnAt {
			npc.Alive = true
			npc.HP = -1
			npc.X = npc.SpawnX
			npc.Y = npc.SpawnY
			npc.RouteIdx = 1
			npc.MoveSpeed = 0
			npc.RespawnAt = 0
			npc.Herders = make(map[uint32]bool)
			result.AddedNPCs = append(result.AddedNPCs, npc)
		}
		return
	}
	if npc.MoveSpeed > 0 && bs.advanceNpcLinearMotionLocked(npc, now) {
		npc.RouteIdx++
		if npc.RouteIdx >= len(npc.Route) {
			// Delivered cow/cart to barn!
			for hid := range npc.Herders {
				bs.removeBuffIfPresentLocked(hid, 50313, now, result)
			}
			npc.Herders = make(map[uint32]bool)
			npc.Alive = false
			npc.HP = 0
			npc.MoveSpeed = 0
			npc.RespawnAt = now + 3000
			result.RemovedObjects = append(result.RemovedObjects, npc.ID)
			if npc.BarnCamp == 1 || npc.BarnCamp == 2 {
				bs.Scores[npc.BarnCamp]++
				result.CampScoreChanged = true
				if bs.Scores[npc.BarnCamp] >= 25 {
					bs.Finished = true
					bs.Winner = npc.BarnCamp
					result.GameOver = true
					result.Winner = npc.BarnCamp
					result.Scores = bs.Scores
					result.ElapsedMS = int32(now - bs.StartTime)
				}
			}
			return
		}
	}
	var herders []uint32
	for id, s := range bs.States {
		if !s.Alive || s.Camp == npc.Camp || s.DamageImmuneUntil > now || hasBuffTypeLocked(s, 26, now) {
			continue
		}
		if p := positions[id]; p != nil && math.Hypot(float64(p.X-npc.X), float64(p.Y-npc.Y)) <= 240 {
			herders = append(herders, id)
		}
	}
	newSet := make(map[uint32]bool, len(herders))
	for _, hid := range herders {
		newSet[hid] = true
		if !npc.Herders[hid] {
			bf := BuffEvent{TargetID: hid, CasterID: npc.ID, TemplateID: 50313, InstID: 50313, Stacks: 1, DurationMS: 0xFFFFFFFF}
			bs.applyBuffLocked(bf, npc.ID, now)
			result.Buffs = append(result.Buffs, bf)
		}
	}
	for oldID := range npc.Herders {
		if !newSet[oldID] {
			bs.removeBuffIfPresentLocked(oldID, 50313, now, result)
		}
	}
	npc.Herders = newSet

	if len(herders) == 0 {
		bs.stopNpcMotionLocked(npc, result)
		return
	}
	spd := int16(100 + 12*(len(herders)-1))
	if npc.MoveSpeed != spd {
		bs.stopNpcMotionLocked(npc, result)
	}
	if npc.MoveSpeed == 0 && npc.RouteIdx < len(npc.Route) {
		bs.startNpcSegmentMoveLocked(npc, npc.Route[npc.RouteIdx], spd, now, result)
	}
}

func (bs *BattleState) isBombCartEscortedLocked(cart *MapNPC, positions map[uint32]*MemberPos, now int64) bool {
	if cart == nil || !cart.Alive {
		return false
	}
	for id, s := range bs.States {
		if !s.Alive || s.Camp != cart.Camp || s.DamageImmuneUntil > now || hasBuffTypeLocked(s, 26, now) {
			continue
		}
		if p := positions[id]; p != nil && math.Hypot(float64(p.X-cart.X), float64(p.Y-cart.Y)) <= 200 {
			return true
		}
	}
	return false
}

func (bs *BattleState) bombCartProgressLocked(camp uint8) float64 {
	for _, npc := range bs.NPCs {
		if npc != nil && npc.PvpKind == "bomb_cart" && npc.Camp == camp {
			if !npc.Alive || npc.RouteTotalLen <= 0 {
				return 0
			}
			if npc.RouteIdx >= len(npc.Route) {
				return 1.0
			}
			var travelled float64
			for i := 0; i < npc.RouteIdx-1 && i < len(npc.RouteLengths); i++ {
				travelled += npc.RouteLengths[i]
			}
			if npc.RouteIdx-1 >= 0 && npc.RouteIdx-1 < len(npc.Route) {
				prev := npc.Route[npc.RouteIdx-1]
				travelled += math.Hypot(float64(npc.X-prev.X), float64(npc.Y-prev.Y))
			}
			p := travelled / npc.RouteTotalLen
			if p > 1.0 {
				p = 1.0
			}
			return p
		}
	}
	return 0
}

func (bs *BattleState) tickBombCartLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if npc.MoveSpeed > 0 && bs.advanceNpcLinearMotionLocked(npc, now) {
		npc.RouteIdx++
	}
	if npc.RouteIdx >= len(npc.Route) {
		bs.Scores[npc.Camp] = 100
		bs.Finished = true
		bs.Winner = npc.Camp
		result.GameOver = true
		result.Winner = npc.Camp
		result.Scores = bs.Scores
		result.ElapsedMS = int32(now - bs.StartTime)
		result.ModeAnnouncements = append(result.ModeAnnouncements, fmt.Sprintf("Xe Bom phe %d đã về đích! Chiến thắng!", npc.Camp))
		return
	}
	var friends []uint32
	opponents := 0
	for id, s := range bs.States {
		if !s.Alive || s.DamageImmuneUntil > now || hasBuffTypeLocked(s, 26, now) {
			continue
		}
		if p := positions[id]; p != nil && math.Hypot(float64(p.X-npc.X), float64(p.Y-npc.Y)) <= 200 {
			if s.Camp == npc.Camp {
				friends = append(friends, id)
			} else if s.Camp != 0 {
				opponents++
			}
		}
	}
	speeds := [6]int16{0, 50, 60, 70, 75, 80}
	var spd int16
	if len(friends) > opponents {
		idx := len(friends)
		if idx > 5 {
			idx = 5
		}
		spd = speeds[idx]
	}
	// Sync Escort buffs on nearby friends
	newHerd := make(map[uint32]bool, len(friends))
	for _, fid := range friends {
		newHerd[fid] = true
	}
	for old := range npc.Herders {
		if !newHerd[old] && npc.HerderBuff != 0 {
			bs.removeBuffIfPresentLocked(old, npc.HerderBuff, now, result)
		}
	}
	cnt := len(friends)
	if cnt > 5 {
		cnt = 5
	}
	var newBuff uint32
	if cnt > 0 {
		newBuff = uint32(7000000 + cnt*10 + 1)
	}
	if newBuff != npc.HerderBuff && npc.HerderBuff != 0 {
		for old := range npc.Herders {
			bs.removeBuffIfPresentLocked(old, npc.HerderBuff, now, result)
		}
	}
	if newBuff != 0 {
		for _, fid := range friends {
			bs.ensureTimedBuffLocked(fid, newBuff, -1, 0, now, result)
		}
	}
	npc.Herders = newHerd
	npc.HerderBuff = newBuff

	if spd != npc.MoveSpeed {
		bs.stopNpcMotionLocked(npc, result)
	}
	if spd > 0 && npc.MoveSpeed == 0 && npc.RouteIdx < len(npc.Route) {
		bs.startNpcSegmentMoveLocked(npc, npc.Route[npc.RouteIdx], spd, now, result)
	}
	if npc.Camp == 1 {
		bs.Mode.EscortX = float64(npc.X)
		bs.Mode.EscortY = float64(npc.Y)
		bs.Mode.EscortHP = npc.HP
		bs.Mode.EscortProgress = bs.bombCartProgressLocked(1) * 100.0
	}
}

func (bs *BattleState) tickEnergyTowerLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if now < npc.NextSkillAt || now < npc.EnergyReadyAt {
		return
	}
	npc.NextSkillAt = now + 200
	var targets []uint32
	for id, s := range bs.States {
		if !s.Alive || s.Camp != npc.Camp || s.DamageImmuneUntil > now {
			continue
		}
		if p := positions[id]; p != nil && math.Hypot(float64(p.X-npc.X), float64(p.Y-npc.Y)) <= 300 {
			if hit, _ := SegmentHitsWall(bs.Walls, float64(npc.X), float64(npc.Y), float64(p.X), float64(p.Y)); !hit {
				targets = append(targets, id)
			}
		}
	}
	if len(targets) == 0 {
		return
	}
	npc.EnergyReadyAt = now + 30000
	result.NpcSkills = append(result.NpcSkills, NpcSkillEvent{
		CasterID: npc.ID, TargetID: npc.ID, Template: 1000132, StartX: npc.X, StartY: npc.Y, DestX: npc.X, DestY: npc.Y,
	})
	for _, tid := range targets {
		for _, buff := range []uint32{10001321, 10001322} {
			bf := BuffEvent{TargetID: tid, CasterID: npc.ID, TemplateID: buff, InstID: buff, Stacks: 1, DurationMS: 10000}
			bs.applyBuffLocked(bf, npc.ID, now)
			result.Buffs = append(result.Buffs, bf)
		}
	}
}

func (bs *BattleState) tickElectricTowerLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if now < npc.NextSkillAt || now < npc.ElectricAt {
		return
	}
	npc.NextSkillAt = now + 200
	bestID, bestPos := bs.nearestEnemyTankLocked(npc.Camp, npc.X, npc.Y, 450, positions, now)
	if bestID == 0 || bestPos == nil {
		return
	}
	npc.ElectricAt = now + 5000
	visited := map[uint32]bool{}
	bs.fireNpcBulletLocked(npc, 1000114, bestPos.X, bestPos.Y, 0, "true", 700, 1500, bestID, now, result)
	for _, b := range bs.Bullets {
		if b.OwnerID == npc.ID && b.Template == 1000114 && b.TargetID == bestID && b.StartTime == now {
			b.ChainVisited = visited
			break
		}
	}
}

func (bs *BattleState) onElectricTowerChainHitLocked(b *BulletFlight, targetID uint32, now int64, positions map[uint32]*MemberPos, result *TickResult) {
	s := bs.States[targetID]
	if s == nil || !s.Alive {
		return
	}
	bf := BuffEvent{TargetID: targetID, CasterID: b.OwnerID, TemplateID: 10001141, InstID: 10001141, Stacks: 1, DurationMS: 1200}
	bs.applyBuffLocked(bf, b.OwnerID, now)
	result.Buffs = append(result.Buffs, bf)
	bs.PendingElectricZaps = append(bs.PendingElectricZaps, PendingElectricZap{
		TriggerAt: now + 1000, TargetID: targetID, AttackerID: b.OwnerID, BuffInstID: 10001141,
	})
	if b.ChainVisited == nil {
		b.ChainVisited = make(map[uint32]bool)
	}
	b.ChainVisited[targetID] = true
	if len(b.ChainVisited) >= 5 {
		return
	}
	tp := positions[targetID]
	if tp == nil {
		return
	}
	bestID := uint32(0)
	bestDist := 360.0
	var bestPos *MemberPos
	for id, es := range bs.States {
		if !es.Alive || es.Camp == b.Camp || es.DamageImmuneUntil > now || b.ChainVisited[id] {
			continue
		}
		if hasBuffTypeLocked(es, 26, now) && !hasBuffTypeLocked(es, 32, now) {
			continue
		}
		ep := positions[id]
		if ep == nil {
			continue
		}
		d := math.Hypot(float64(ep.X-tp.X), float64(ep.Y-tp.Y))
		if d <= bestDist {
			if hit, _ := SegmentHitsWall(bs.Walls, float64(tp.X), float64(tp.Y), float64(ep.X), float64(ep.Y)); !hit {
				bestDist = d
				bestID = id
				bestPos = ep
			}
		}
	}
	if bestID != 0 && bestPos != nil {
		bid := bs.nextBulletIDLocked()
		bs.Bullets[bid] = &BulletFlight{
			ID: bid, OwnerID: b.OwnerID, Camp: b.Camp, Template: 1001114,
			StartX: float64(tp.X), StartY: float64(tp.Y), DestX: float64(bestPos.X), DestY: float64(bestPos.Y),
			Speed: 700, StartTime: now, LifeMS: 1200, Power: 0, School: "true", TargetID: bestID, ChainVisited: b.ChainVisited,
		}
		result.TurretFires = append(result.TurretFires, TurretFireEvent{
			BulletID: bid, ShooterID: b.OwnerID, StartX: tp.X, StartY: tp.Y, DestX: bestPos.X, DestY: bestPos.Y, Speed: 700, Template: 1001114,
		})
	}
}

func (bs *BattleState) tickPendingElectricZapsLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if len(bs.PendingElectricZaps) == 0 {
		return
	}
	kept := bs.PendingElectricZaps[:0]
	for _, z := range bs.PendingElectricZaps {
		if now < z.TriggerAt {
			kept = append(kept, z)
			continue
		}
		s := bs.States[z.TargetID]
		if s == nil || !s.Alive {
			continue
		}
		px, py := int16(0), int16(0)
		if p := positions[z.TargetID]; p != nil {
			px, py = p.X, p.Y
		}
		bs.applyEnvironmentTrueDamageLocked(z.TargetID, 150, px, py, now, result)
	}
	bs.PendingElectricZaps = kept
}

func (bs *BattleState) tickMineSpiderLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// Explode on any tank within 100px (144px AOE 500 physical dmg) or chase nearest within 300px
	bestID, bestPos := bs.nearestEnemyTankLocked(0, npc.X, npc.Y, 300, positions, now)
	if bestID != 0 && bestPos != nil {
		dist := math.Hypot(float64(bestPos.X-npc.X), float64(bestPos.Y-npc.Y))
		if dist <= 100 {
			bs.stopNpcMotionLocked(npc, result)
			for tid, ts := range bs.States {
				if !ts.Alive || ts.DamageImmuneUntil > now {
					continue
				}
				if tp := positions[tid]; tp != nil && math.Hypot(float64(tp.X-npc.X), float64(tp.Y-npc.Y)) <= 144 {
					dmgF := CalculateDamage(DamageParams{
						Raw: 500, School: "physical", TargetArmor: float64(GetTankConfig(ts.TankID).Combat.Armor),
					})
					dmg := int32(math.Round(dmgF))
					if dmg < 1 {
						dmg = 1
					}
					bs.applyEnvironmentTrueDamageLocked(tid, dmg, tp.X, tp.Y, now, result)
				}
			}
			npc.Alive = false
			npc.HP = 0
			result.RemovedObjects = append(result.RemovedObjects, npc.ID)
			return
		}
		bs.startNpcSegmentMoveLocked(npc, Point{X: bestPos.X, Y: bestPos.Y}, int16(npc.Speed), now, result)
		bs.advanceNpcLinearMotionLocked(npc, now)
	}
}

func (bs *BattleState) onMayaCrateDestroyedLocked(cx, cy int16, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	for _, npc := range bs.NPCs {
		if npc == nil || npc.PvpKind != "mine_spider" || npc.Activated {
			continue
		}
		if math.Hypot(float64(npc.SpawnX-cx), float64(npc.SpawnY-cy)) > 120 {
			continue
		}
		npc.Activated = true
		npc.Alive = true
		npc.HP = npc.MaxHP
		if len(bs.MoveWalls) > 0 {
			lx, ly := ClearTankLanding(bs.MoveWalls, npc.SpawnX, npc.SpawnY, npc.SpawnX, npc.SpawnY, bs.MapBounds)
			npc.X, npc.Y = lx, ly
		}
		result.AddedNPCs = append(result.AddedNPCs, npc)
		_ = positions
		_ = now
	}
}

func (bs *BattleState) tickTornadoLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if !npc.Alive {
		if !npc.Warned && now >= npc.SpawnDueAt-3000 {
			npc.Warned = true
			result.ModeAnnouncements = append(result.ModeAnnouncements, "Lốc xoáy mới xuất hiện sau 3 giây!")
		}
		if now < npc.SpawnDueAt {
			return
		}
		npc.Alive = true
		npc.HP = -1
		msg := "Lốc xoáy đã xuất hiện — chú ý né tránh!"
		if npc.SpawnDelayMS == 0 {
			msg = "Lốc đầu đã xuất hiện: né lốc để tránh hất 1,5s và chậm dần; không gây sát thương."
		}
		result.ModeAnnouncements = append(result.ModeAnnouncements, msg)
		result.AddedNPCs = append(result.AddedNPCs, npc)
		for _, b := range npc.InitBuffs {
			bf := BuffEvent{TargetID: npc.ID, TemplateID: b, InstID: b, Stacks: 1, DurationMS: 0xFFFFFFFF}
			result.Buffs = append(result.Buffs, bf)
		}
	}
	if npc.MoveSpeed > 0 && bs.advanceNpcLinearMotionLocked(npc, now) {
		npc.RouteIdx++
		if npc.RouteIdx >= len(npc.Route) {
			npc.RouteIdx = 1
		}
	}
	if npc.MoveSpeed == 0 && len(npc.Route) > 1 && npc.RouteIdx < len(npc.Route) {
		bs.startNpcSegmentMoveLocked(npc, npc.Route[npc.RouteIdx], 100, now, result)
	}
	if now < npc.NextSkillAt {
		return
	}
	npc.NextSkillAt = now + 200
	for id, s := range bs.States {
		if !s.Alive || s.DamageImmuneUntil > now || isCCImmuneLocked(s, now) {
			continue
		}
		if s.ActiveBuffs != nil {
			if b, ok := s.ActiveBuffs[10400196]; ok && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
				continue
			}
		}
		p := positions[id]
		if p == nil || math.Hypot(float64(p.X-npc.X), float64(p.Y-npc.Y)) > 120 {
			continue
		}
		for _, buff := range []uint32{10400191, 10400193, 10400196} {
			var dur uint32 = 1500
			if buff == 10400196 {
				dur = 4000
			}
			bf := BuffEvent{TargetID: id, CasterID: npc.ID, TemplateID: buff, InstID: buff, Stacks: 1, DurationMS: dur}
			bs.applyBuffLocked(bf, npc.ID, now)
			result.Buffs = append(result.Buffs, bf)
		}
	}
}

func (bs *BattleState) onPvpNPCDeathLocked(killerID uint32, npc *MapNPC, now int64, result *TickResult) {
	if npc == nil || npc.PvpKind == "" {
		return
	}
	if npc.RespawnMS > 0 && !npc.NoRespawn {
		npc.RespawnAt = now + npc.RespawnMS
	}
	// Award +1 camp score on Deathmatch objective kills (robo, chieftain, mascot, totem, energy_tower)
	switch npc.PvpKind {
	case "robo", "chieftain", "mascot", "totem", "energy_tower":
		if isPvpObjectiveScoreMap(bs.MapID) && (npc.Camp == 1 || npc.Camp == 2) {
			killerCamp := uint8(3 - npc.Camp)
			bs.Scores[killerCamp]++
			result.CampScoreChanged = true
			if bs.MapID == 1 && npc.PvpKind == "chieftain" && bs.MapFeat.MayaQuest != nil && !bs.MapFeat.MayaQuest.Finished {
				q := bs.MapFeat.MayaQuest
				if now <= q.DueAt && npc.Camp != q.HunterCamp {
					q.Kills++
					if q.Kills >= 2 {
						bs.finishMayaQuestLocked(q.HunterCamp, result)
					}
				}
			}
			winTarget := bs.WinTarget
			if winTarget <= 0 {
				winTarget = WinKills
			}
			if !bs.Finished && bs.Scores[killerCamp] >= winTarget {
				bs.Finished = true
				bs.Winner = killerCamp
				result.GameOver = true
				result.Winner = killerCamp
				result.Scores = bs.Scores
				result.ElapsedMS = int32(now - bs.StartTime)
			}
		}
	}
}

func (bs *BattleState) finishMayaQuestLocked(winCamp uint8, result *TickResult) {
	q := bs.MapFeat.MayaQuest
	if q == nil || q.Finished {
		return
	}
	q.Finished = true
	bs.Scores[winCamp] += 3
	result.CampScoreChanged = true
	name := "xanh"
	if winCamp == 2 {
		name = "đỏ"
	}
	result.ModeAnnouncements = append(result.ModeAnnouncements,
		fmt.Sprintf("Phe %s hoàn thành thử thách Tù Trưởng: +3 điểm!", name))
	winTarget := bs.WinTarget
	if winTarget <= 0 {
		winTarget = WinKills
	}
	if bs.Scores[winCamp] >= winTarget {
		bs.Finished = true
		bs.Winner = winCamp
		result.GameOver = true
		result.Winner = winCamp
		result.Scores = bs.Scores
		result.ElapsedMS = 0
	}
}

func (bs *BattleState) nearestEnemyTankLocked(ownCamp uint8, x, y int16, radius float64, positions map[uint32]*MemberPos, now int64) (uint32, *MemberPos) {
	var bestID uint32
	var bestPos *MemberPos
	bestDist := radius
	for id, s := range bs.States {
		if !s.Alive || (ownCamp != 0 && s.Camp == ownCamp) || s.DamageImmuneUntil > now || isInStasisLocked(s, now) {
			continue
		}
		if hasBuffTypeLocked(s, 26, now) && !hasBuffTypeLocked(s, 32, now) {
			continue
		}
		p := positions[id]
		if p == nil {
			continue
		}
		d := math.Hypot(float64(p.X-x), float64(p.Y-y))
		if d <= bestDist {
			if hit, _ := SegmentHitsWall(bs.Walls, float64(x), float64(y), float64(p.X), float64(p.Y)); !hit {
				bestDist = d
				bestID = id
				bestPos = p
			}
		}
	}
	return bestID, bestPos
}

func (bs *BattleState) fireNpcBulletLocked(npc *MapNPC, skillID uint32, destX, destY int16, raw float64, school string, defSpeed int16, defLifeMS int64, targetID uint32, now int64, result *TickResult) {
	speed := defSpeed
	lifeMS := defLifeMS
	if st, ok := GetSkillTemplate(skillID); ok {
		if st.LifeTime > 0 {
			lifeMS = int64(st.LifeTime)
			if st.FlyRange > 0 {
				if spd := int32(st.FlyRange) * 1000 / st.LifeTime; spd > 0 && spd < 30000 {
					speed = int16(spd)
				}
			}
		}
	}
	bid := bs.nextBulletIDLocked()
	bs.Bullets[bid] = &BulletFlight{
		ID: bid, OwnerID: npc.ID, Camp: npc.Camp, Template: skillID,
		StartX: float64(npc.X), StartY: float64(npc.Y), DestX: float64(destX), DestY: float64(destY),
		Speed: float64(speed), StartTime: now, LifeMS: lifeMS, Power: raw, School: school, Basic: true, TargetID: targetID,
	}
	result.TurretFires = append(result.TurretFires, TurretFireEvent{
		BulletID: bid, ShooterID: npc.ID, StartX: npc.X, StartY: npc.Y, DestX: destX, DestY: destY, Speed: speed, Template: skillID,
	})
}

func hasBuffTypeLocked(s *MemberState, effectType int32, now int64) bool {
	if s == nil || s.ActiveBuffs == nil {
		return false
	}
	for _, b := range s.ActiveBuffs {
		if b.EffectType == effectType && (b.ExpiresAt == 0 || now < b.ExpiresAt) {
			return true
		}
	}
	return false
}

// isBaseLockedByTurretsLocked enforces Base-protection rules:
// - Map 333 ("Phá hết 3 tháp tên lửa mới tấn công được nhà chính"): base is immune while ANY friendly Type == 4 turret lives.
// - Map 174 (MOBA 3-lane Base): base (1000001/1000101) is immune while all 3 friendly Inner Fortresses (1000002/1000102) live;
//   destroying at least one lane's Inner Fortress unlocks the enemy Base.
func (bs *BattleState) isBaseLockedByTurretsLocked(npc *MapNPC) bool {
	if npc == nil || npc.Type != 3 || (npc.Camp != 1 && npc.Camp != 2) {
		return false
	}
	if bs.MapID == 333 {
		for _, other := range bs.NPCs {
			if other != nil && other.Alive && other.Type == 4 && other.Camp == npc.Camp {
				return true
			}
		}
		return false
	}
	if bs.MapID == 174 {
		innerTpl := uint32(1000002)
		if npc.Camp == 2 {
			innerTpl = 1000102
		}
		innerAlive := 0
		for _, other := range bs.NPCs {
			if other != nil && other.Alive && other.Camp == npc.Camp && other.Template == innerTpl {
				innerAlive++
			}
		}
		return innerAlive >= 3
	}
	return false
}

func (bs *BattleState) notifyMap333BaseLockedLocked(camp uint8, now int64, result *TickResult) {
	if bs.MapFeat.Map333BaseLockNoticeAt == nil {
		bs.MapFeat.Map333BaseLockNoticeAt = make(map[uint8]int64)
	}
	if now-bs.MapFeat.Map333BaseLockNoticeAt[camp] < 4000 {
		return
	}
	bs.MapFeat.Map333BaseLockNoticeAt[camp] = now
	campName := "xanh"
	if camp == 2 {
		campName = "đỏ"
	}
	msg := fmt.Sprintf("🛡️ Nhà chính phe %s đang được bảo vệ — hãy phá hết 3 Tháp Tên Lửa trước!", campName)
	if bs.MapID == 174 {
		msg = fmt.Sprintf("🛡️ Nhà chính phe %s đang được bảo vệ — hãy phá hủy Bệ Pháo trước!", campName)
	}
	result.ModeAnnouncements = append(result.ModeAnnouncements, msg)
}

func (bs *BattleState) onMap333TurretDestroyedLocked(camp uint8, result *TickResult) {
	if camp != 1 && camp != 2 {
		return
	}
	campName := "xanh"
	if camp == 2 {
		campName = "đỏ"
	}
	if bs.MapID == 174 {
		innerTpl := uint32(1000002)
		if camp == 2 {
			innerTpl = 1000102
		}
		rem := 0
		for _, other := range bs.NPCs {
			if other != nil && other.Alive && other.Camp == camp && other.Template == innerTpl {
				rem++
			}
		}
		if rem == 2 {
			result.ModeAnnouncements = append(result.ModeAnnouncements,
				fmt.Sprintf("⚔️ 1 Bệ Pháo trong phe %s đã bị phá hủy! Nhà chính phe %s đã mở khóa!", campName, campName))
		} else {
			result.ModeAnnouncements = append(result.ModeAnnouncements,
				fmt.Sprintf("💥 1 Bệ Pháo phe %s đã bị phá hủy! Còn %d Bệ Pháo trong.", campName, rem))
		}
		return
	}
	rem := 0
	for _, other := range bs.NPCs {
		if other != nil && other.Alive && other.Type == 4 && other.Camp == camp {
			rem++
		}
	}
	if rem == 0 {
		result.ModeAnnouncements = append(result.ModeAnnouncements,
			fmt.Sprintf("⚔️ Toàn bộ Tháp Tên Lửa phe %s đã bị phá hủy! Nhà chính phe %s đã mở khóa!", campName, campName))
	} else {
		result.ModeAnnouncements = append(result.ModeAnnouncements,
			fmt.Sprintf("💥 1 Tháp Tên Lửa phe %s bị phá hủy! Còn %d tháp bảo vệ nhà chính.", campName, rem))
	}
}

func (bs *BattleState) tickMap333ZonesLocked(positions map[uint32]*MemberPos, now int64, result *TickResult) {
	if len(bs.MapFeat.Zones) == 0 || now-bs.MapFeat.LastZoneTickAt < 1000 {
		return
	}
	bs.MapFeat.LastZoneTickAt = now
	for id, s := range bs.States {
		if !s.Alive {
			continue
		}
		p := positions[id]
		if p == nil {
			continue
		}
		for _, z := range bs.MapFeat.Zones {
			if !z.Contains(p.X, p.Y) {
				continue
			}
			if s.Camp == z.Camp {
				// Allied fountain: restore 8% MaxHP + 5% MaxMP every second
				if s.HP < s.MaxHP && s.MaxHP > 0 {
					heal := int32(math.Round(float64(s.MaxHP) * 0.08))
					if heal < 1 {
						heal = 1
					}
					bs.ApplyHealLocked(id, heal, id, now, result)
				}
				if s.MaxMP > 0 && s.MP < s.MaxMP {
					mpGain := int32(math.Round(float64(s.MaxMP) * 0.05))
					if mpGain < 1 {
						mpGain = 1
					}
					s.MP += mpGain
					if s.MP > s.MaxMP {
						s.MP = s.MaxMP
					}
					result.MpChanges = append(result.MpChanges, MpChangeEvent{ObjID: id, MP: s.MP})
				}
			} else if s.Camp != 0 && now >= s.DamageImmuneUntil && !isInStasisLocked(s, now) {
				// Enemy fountain defense laser: 15% MaxHP true damage/sec
				dmg := int32(math.Round(float64(s.MaxHP) * 0.15))
				if dmg < 50 {
					dmg = 50
				}
				bs.applyEnvironmentTrueDamageLocked(id, dmg, p.X, p.Y, now, result)
			}
		}
	}
}

func newMap333CreepSpec(tpl uint32) (hp, atk, armor, speed, fireInterv, alertRange int32, skill uint32, isMelee bool) {
	switch tpl {
	case 2543, 2544: // Người Cát / Xác ướp (melee lane creep)
		skill = 1000158
		if tpl == 2544 {
			skill = 1000159
		}
		return 600, 140, 70, 125, 1500, 100, skill, true
	case 2545, 2546: // Tank 2 / Thổ Dân (ranged lane creep)
		skill = 1000160
		if tpl == 2546 {
			skill = 100161
		}
		return 420, 220, 50, 115, 2000, 480, skill, false
	case 2547: // Cơ giáp sinh hóa (siege heavy mech)
		return 2500, 350, 120, 120, 2000, 400, 1000006, false
	default:
		return 0, 0, 0, 0, 0, 0, 0, false
	}
}

func (bs *BattleState) tickMap333WavesLocked(now int64, result *TickResult) {
	rules := bs.MapFeat.Chunk9.Rules
	if len(rules) == 0 {
		return
	}
	if bs.Mode.NextWaveAt == 0 {
		bs.Mode.NextWaveAt = bs.StartTime + 10000
	}
	if bs.IntroUntil > 0 && bs.Mode.NextWaveAt < bs.IntroUntil+10000 && bs.MapFeat.Map333WaveIdx == 0 {
		bs.Mode.NextWaveAt = bs.IntroUntil + 10000
	}
	if now < bs.Mode.NextWaveAt {
		return
	}
	waveInterval := int64(30000)
	if bs.MapID == 174 {
		waveInterval = 35000
	}
	bs.Mode.NextWaveAt += waveInterval
	waveIdx := bs.MapFeat.Map333WaveIdx
	bs.MapFeat.Map333WaveIdx++

	aliveByCamp := [3]int{}
	for _, npc := range bs.NPCs {
		if npc != nil && npc.Alive && npc.PvpKind == "lane_creep" && (npc.Camp == 1 || npc.Camp == 2) {
			aliveByCamp[npc.Camp]++
		}
	}

	seenLane := make(map[[2]int]bool)
	for _, r := range rules {
		if (r.Camp != 1 && r.Camp != 2) || len(r.NpcIDs) == 0 {
			continue
		}
		if bs.MapID == 174 {
			if r.BeginSec != 10 || r.IntervalSec != 35 || len(r.NpcIDs) <= 10 {
				continue
			}
			laneKey := [2]int{int(r.Camp), r.CreatePointID}
			if seenLane[laneKey] {
				continue
			}
			seenLane[laneKey] = true
		}
		if aliveByCamp[r.Camp] >= 24 {
			continue
		}
		meleeTpl, rangedTpl := uint32(2543), uint32(2545)
		if r.Camp == 2 {
			meleeTpl, rangedTpl = 2544, 2546
		}
		isMid := (bs.MapID == 333 && (r.CreatePointID == 20 || r.CreatePointID == 50)) ||
			(bs.MapID == 174 && (r.CreatePointID == 36 || r.CreatePointID == 37))
		// Every 2nd wave, prepend Cơ giáp sinh hóa 2547 in Mid lane
		var waveTpls []uint32
		if waveIdx%2 == 1 && isMid {
			waveTpls = []uint32{2547, meleeTpl, meleeTpl, rangedTpl}
		} else {
			waveTpls = []uint32{meleeTpl, meleeTpl, rangedTpl}
		}
		logic := bs.MapFeat.Chunk9.Logics[r.LogicID]
		offsets := [4][2]int16{{0, -24}, {0, 24}, {-24, 0}, {24, 0}}
		for idx, tpl := range waveTpls {
			if aliveByCamp[r.Camp] >= 24 {
				break
			}
			hp, atk, arm, spd, fireInterv, alertRng, skill, _ := newMap333CreepSpec(tpl)
			if hp <= 0 {
				continue
			}
			off := offsets[idx%len(offsets)]
			sx, sy := r.X+off[0], r.Y+off[1]
			id := bs.allocDynamicObjectIDLocked(5)
			creep := &MapNPC{
				ID: id, Template: tpl, X: sx, Y: sy, SpawnX: r.X, SpawnY: r.Y,
				HP: hp, MaxHP: hp, Camp: r.Camp, Width: 48, Height: 48, Type: 5, Alive: true,
				Attack: atk, EnergyAtk: atk, Armor: arm, EnergyArmor: arm,
				FireIntervalMS: fireInterv, AlertRange: alertRng, TurretSkill: skill, Speed: spd,
				PvpKind: "lane_creep", NoDrop: true, NoRespawn: true,
				StartPointID: r.CreatePointID, CurPointID: r.CreatePointID,
				PointGraph: logic, Segments: bs.MapFeat.Chunk9.Segments,
			}
			bs.NPCs[id] = creep
			result.AddedNPCs = append(result.AddedNPCs, creep)
			aliveByCamp[r.Camp]++
		}
	}
}

func (bs *BattleState) tickLaneCreepLocked(npc *MapNPC, positions map[uint32]*MemberPos, now int64, result *TickResult) {
	// Target priority inside AlertRange: enemy lane creeps -> enemy tanks -> unlocked enemy structures
	var bestTankID uint32
	var bestTankPos *MemberPos
	var bestOther *MapNPC
	bestDist := float64(npc.AlertRange) + 1e-6

	for _, other := range bs.NPCs {
		if other == nil || !other.Alive || other.Camp == npc.Camp || other.Camp == 0 || other.DamageImmune || other.MaxHP <= 0 || other.Type == 1 || other.Type == 6 || bs.isBaseLockedByTurretsLocked(other) {
			continue
		}
		if d := math.Hypot(float64(other.X-npc.X), float64(other.Y-npc.Y)); d <= bestDist {
			bestDist = d
			bestOther = other
		}
	}
	tankID, tankPos := bs.nearestEnemyTankLocked(npc.Camp, npc.X, npc.Y, float64(npc.AlertRange), positions, now)
	if tankID != 0 && tankPos != nil {
		if td := math.Hypot(float64(tankPos.X-npc.X), float64(tankPos.Y-npc.Y)); td < bestDist {
			bestOther = nil
			bestTankID = tankID
			bestTankPos = tankPos
		}
	}

	if bestOther != nil || bestTankID != 0 {
		bs.stopNpcMotionLocked(npc, result)
		if now < npc.TurretNextShotAt {
			return
		}
		npc.TurretNextShotAt = now + int64(npc.FireIntervalMS)
		_, _, _, _, _, _, _, isMelee := newMap333CreepSpec(npc.Template)
		if isMelee {
			if bestTankID != 0 && bestTankPos != nil {
				bs.creepMeleeStrikeTankLocked(npc, bestTankID, bestTankPos, now, result)
			} else if bestOther != nil {
				dmg := int32(math.Round(CalculateDamage(DamageParams{
					Raw: float64(npc.Attack), School: "physical", TargetArmor: float64(bestOther.Armor),
				})))
				if dmg < 1 {
					dmg = 1
				}
				bestOther.HP -= dmg
				if bestOther.HP < 0 {
					bestOther.HP = 0
				}
				result.HpChanges = append(result.HpChanges, HpChangeEvent{ObjID: bestOther.ID, HP: bestOther.HP})
				result.NpcSkills = append(result.NpcSkills, NpcSkillEvent{
					CasterID: npc.ID, TargetID: bestOther.ID, Template: npc.TurretSkill,
					StartX: npc.X, StartY: npc.Y, DestX: bestOther.X, DestY: bestOther.Y,
				})
				if bestOther.HP == 0 {
					bestOther.Alive = false
					result.RemovedObjects = append(result.RemovedObjects, bestOther.ID)
					result.NPCDamages = append(result.NPCDamages, NPCDamageEvent{
						NpcID: bestOther.ID, HP: 0, Dead: true, X: bestOther.X, Y: bestOther.Y,
					})
					if bestOther.Type == 4 && (bs.MapID == 333 || (bs.MapID == 174 && (bestOther.Template == 1000002 || bestOther.Template == 1000102))) {
						bs.onMap333TurretDestroyedLocked(bestOther.Camp, result)
					}
					if bestOther.Type == 3 && (bestOther.Camp == 1 || bestOther.Camp == 2) {
						winner := uint8(3 - bestOther.Camp)
						bs.Finished = true
						bs.Winner = winner
						result.GameOver = true
						result.Winner = winner
						result.Scores = bs.Scores
						result.ElapsedMS = int32(now - bs.StartTime)
					}
				}
			}
			return
		}
		var destX, destY int16
		if bestOther != nil {
			destX, destY = bestOther.X, bestOther.Y
		} else {
			destX, destY = bestTankPos.X, bestTankPos.Y
		}
		bs.fireNpcBulletLocked(npc, npc.TurretSkill, destX, destY, float64(npc.Attack), "physical", 520, 1000, 0, now, result)
		return
	}
	bs.tickGraphPatrolLocked(npc, now, result)
}
