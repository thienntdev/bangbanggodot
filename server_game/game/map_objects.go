package game

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

// MapNPC represents a destructible map object or dynamic PvP/PvE NPC.
type MapNPC struct {
	ID              uint32 // (14<<24) | instanceID for static chunk-2 NPCs; (5<<26) | seq for dynamic AINpcs
	Template        uint32 // NpcTemplate / AINpcTemplate ID
	X               int16  // center X
	Y               int16  // center Y
	HP              int32  // current HP (-1 = invincible sentinel, matching Python fHpCoef=-1)
	MaxHP           int32  // max HP (-1 = invincible sentinel)
	Camp            uint8  // 0=neutral, 1=camp1, 2=camp2
	Width           int16  // collision width
	Height          int16  // collision height
	Type            int    // iType: 1=obstacle, 3=base, 4=turret, 6=repair box
	Alive           bool
	IncomingDmgMult float64 // optional incoming damage multiplier (e.g. 2.0 for Kurumi clone 370404)
	DecayPctPerSec  float64 // optional HP decay fraction per second for summoned NPCs (e.g. 0.02 for Hulu turret 20017)
	DecayNextAt     int64   // next unix ms for summoned NPC periodic decay

	// Active repair state for iType=6 HP boxes
	RepairTarget    uint32
	RepairTicksLeft int
	RepairNextAt    int64

	// Turret / ranged AI state
	Attack           int32
	EnergyAtk        int32
	Armor            int32
	EnergyArmor      int32
	FireIntervalMS   int32
	AlertRange       int32
	TurretSkill      uint32
	TurretNextShotAt int64
	TurretTargetID   uint32
	TurretHits       int

	// PvP Map Objective & Patrol AI state (Robot, Chieftain, Mascot, Totem, Cow, Barn, BombCart, BaseRobot, Spider, Tower, Tornado)
	PvpKind       string
	OwnerID       uint32
	DamageImmune  bool
	Untargetable  bool
	NoDrop        bool
	NoRespawn     bool
	Speed         int32
	SpawnX        int16
	SpawnY        int16
	RespawnAt     int64
	RespawnMS     int64
	InitBuffs     []uint32
	Route         []Point
	RouteLengths  []float64
	RouteTotalLen float64
	RouteIdx      int
	StartPointID  int
	CurPointID    int
	PrevPointID   int
	PointGraph    map[int][]int
	Segments      map[[2]int][]Point
	MoveStartX    int16
	MoveStartY    int16
	MoveDestX     int16
	MoveDestY     int16
	MoveStartAt   int64
	MoveEndAt     int64
	MoveSpeed     int16
	NextSkillAt   int64
	EnergyReadyAt int64
	ElectricAt    int64
	Herders       map[uint32]bool
	HerderBuff    uint32
	CartBuffs     map[uint32]bool
	BarnCamp      uint8
	BurstLeft     int
	BurstDestX    int16
	BurstDestY    int16
	BurstNextAt   int64
	Activated     bool
	SpawnDueAt    int64
	Warned          bool
	SpawnDelayMS    int64
	NestPointID     int
	TauntCasterID   uint32
	TauntUntil      int64
	TauntNextStepAt int64
	ActiveBuffs     map[uint32]ActiveBuff // optional active debuffs/marks when AllowNPCTarget is enabled (e.g. 335212/335311/335312)
}

// MapNPCHitResult holds the result of a bullet hitting a map object.
type MapNPCHitResult struct {
	NpcID uint32
	HP    int32 // current HP after damage
	Dead  bool
	X     int16
	Y     int16
}

const npcKindShift = 14 << 24 // 234881024 = 0x0E000000 — matches client's 234881024|instanceID

// LoadMapNPCs loads NPCs from a map JSON file and returns them keyed by ID.
func LoadMapNPCs(staticDir string, mapID uint32) map[uint32]*MapNPC {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		log.Printf("[map_objects] warning: cannot read %s: %v", mapPath, err)
		return nil
	}

	var doc struct {
		Visual struct {
			NPCTemplates map[string]json.RawMessage `json:"npc_templates"`
		} `json:"visual"`
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		log.Printf("[map_objects] warning: invalid map JSON %s: %v", mapPath, err)
		return nil
	}

	// Parse NPC templates → {templateID: {iHp, iWidth, iHeight, iType, turret stats}}
	type npcTemplate struct {
		HP           int32
		Width        int16
		Height       int16
		Type         int
		Attack       int32
		EnergyAtk    int32
		Armor        int32
		FireInterval int32
		AlertRange   int32
		PropsID      uint32
	}
	templates := make(map[uint32]*npcTemplate)
	for key, raw := range doc.Visual.NPCTemplates {
		tid, err := strconv.ParseUint(key, 10, 32)
		if err != nil {
			continue
		}
		var row map[string]interface{}
		if err := json.Unmarshal(raw, &row); err != nil {
			continue
		}
		tpl := &npcTemplate{}
		if v, ok := row["iHp"]; ok {
			tpl.HP = parseInt32(v)
		}
		if v, ok := row["iWidth"]; ok {
			tpl.Width = int16(parseInt32(v))
		}
		if v, ok := row["iHeight"]; ok {
			tpl.Height = int16(parseInt32(v))
		}
		if v, ok := row["iType"]; ok {
			tpl.Type = int(parseInt32(v))
		}
		if v, ok := row["iAttack"]; ok {
			tpl.Attack = parseInt32(v)
		}
		if v, ok := row["iEgAtk"]; ok {
			tpl.EnergyAtk = parseInt32(v)
		}
		if v, ok := row["iBdArmor"]; ok {
			tpl.Armor = parseInt32(v)
		}
		if v, ok := row["nInterval"]; ok {
			tpl.FireInterval = parseInt32(v)
		}
		if v, ok := row["iAlertRange"]; ok {
			tpl.AlertRange = parseInt32(v)
		}
		if v, ok := row["nPropsId"]; ok {
			tpl.PropsID = uint32(parseInt32(v))
		}
		templates[uint32(tid)] = tpl
	}

	// Parse NPC instances from chunks
	result := make(map[uint32]*MapNPC)
	for _, chunk := range doc.Chunks {
		var chunkData struct {
			NPCs []struct {
				InstanceID uint32 `json:"nInstanceId"`
				TemplateID uint32 `json:"templetId"`
				CenterX    int16  `json:"iCenterX"`
				CenterY    int16  `json:"iCenterY"`
				Camp       uint8  `json:"iCamp"`
			} `json:"npcs"`
		}
		if err := json.Unmarshal(chunk.Data, &chunkData); err != nil || len(chunkData.NPCs) == 0 {
			continue
		}
		for _, npc := range chunkData.NPCs {
			tpl := templates[npc.TemplateID]
			if tpl == nil || tpl.HP <= 0 {
				continue
			}
			id := uint32(npcKindShift) | npc.InstanceID
			camp := npc.Camp
			// Ordinary obstacles (iType=1) are neutral (camp=0)
			if tpl.Type == 1 {
				camp = 0
			}
			fireInterval := tpl.FireInterval
			if fireInterval <= 0 {
				fireInterval = 1000
			}
			alertRange := tpl.AlertRange
			if alertRange <= 0 {
				alertRange = 400
			}
			armor := tpl.Armor
			var energyArmor int32
			// Map 174 (Chiến trường MOBA [Căn cứ]) authors iBdArmor=5000 on bases/turrets;
			// normalize to Base-mode structure armor (50 turrets / 100 inner fortresses & bases)
			// so tanks can damage unlocked structures under standard ArmorConstant=300 math.
			if mapID == 174 && armor >= 1000 && (tpl.Type == 3 || tpl.Type == 4) {
				switch npc.TemplateID {
				case 1000001, 1000101, 1000002, 1000102:
					armor = 100
				default:
					armor = 50
				}
				energyArmor = armor
			}
			result[id] = &MapNPC{
				ID:             id,
				Template:       npc.TemplateID,
				X:              npc.CenterX,
				Y:              npc.CenterY,
				HP:             tpl.HP,
				MaxHP:          tpl.HP,
				Camp:           camp,
				Width:          tpl.Width,
				Height:         tpl.Height,
				Type:           tpl.Type,
				Alive:          true,
				Attack:         tpl.Attack,
				EnergyAtk:      tpl.EnergyAtk,
				Armor:          armor,
				EnergyArmor:    energyArmor,
				FireIntervalMS: fireInterval,
				AlertRange:     alertRange,
				TurretSkill:    tpl.PropsID,
			}
		}
	}

	log.Printf("[map_objects] loaded %d NPCs from map %d", len(result), mapID)
	return result
}

// AirDropPoint represents a map air-drop spawn coordinate (chunk tag 5).
type AirDropPoint struct {
	X int16
	Y int16
}

// LoadMapAirDrops loads air-drop spawn points (chunk tag 5) from map.json.
func LoadMapAirDrops(staticDir string, mapID uint32) []AirDropPoint {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var pts []AirDropPoint
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 5 {
			continue
		}
		var chunkData struct {
			Points []struct {
				X int16 `json:"iCenterX"`
				Y int16 `json:"iCenterY"`
			} `json:"points"`
		}
		if err := json.Unmarshal(chunk.Data, &chunkData); err == nil {
			for _, p := range chunkData.Points {
				pts = append(pts, AirDropPoint{X: p.X, Y: p.Y})
			}
		}
	}
	return pts
}

// MapWaveRule represents one NPC wave spawn rule loaded from map.json chunk tag 9.
type MapWaveRule struct {
	Camp        uint8
	X, Y        int16
	BeginMS     int64
	IntervalMS  int64
	NextSpawnAt int64
	NpcIDs      []uint32
}

// LoadMapPortals loads portals (chunk tag 13) from map.json with portal index and state.
func LoadMapPortals(staticDir string, mapID uint32) []MapPortal {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	type rawPortal struct {
		Index       int   `json:"nIndex"`
		X           int16 `json:"iCenterX"`
		Y           int16 `json:"iCenterY"`
		DestIndices []int `json:"destIndices"`
		TransferCD  int64 `json:"nTransferCd"`
		State       int32 `json:"iState"`
	}
	byIdx := make(map[int]rawPortal)
	var all []rawPortal
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 13 {
			continue
		}
		var cd struct {
			Portals []rawPortal `json:"portals"`
		}
		if json.Unmarshal(chunk.Data, &cd) == nil {
			for _, p := range cd.Portals {
				byIdx[p.Index] = p
				all = append(all, p)
			}
		}
	}
	var out []MapPortal
	for _, p := range all {
		var dstX, dstY int16
		var destIdx int
		hasDest := false
		if len(p.DestIndices) > 0 {
			if dst, ok := byIdx[p.DestIndices[0]]; ok {
				dstX, dstY = dst.X, dst.Y
				destIdx = dst.Index
				hasDest = true
			}
		}
		cdMS := p.TransferCD * 1000
		if cdMS <= 0 {
			cdMS = 5000
		}
		st := p.State
		if st <= 0 {
			st = 1
		}
		out = append(out, MapPortal{
			Index:     int32(p.Index),
			DestIndex: int32(destIdx),
			HasDest:   hasDest,
			State:     st,
			X1:        p.X, Y1: p.Y,
			X2: dstX, Y2: dstY,
			Radius:     55,
			CooldownMS: cdMS,
		})
	}
	return out
}

// MapChunk9Rule represents an authored spawn rule in map.json chunk tag 9.
type MapChunk9Rule struct {
	Camp          uint8
	X, Y          int16
	BeginSec      int64
	IntervalSec   int64
	CreatePointID int
	LogicID       int
	NpcIDs        []uint32
}

// MapChunk9Data holds all chunk tag 9 spawn rules, routing logic graphs, and path segments.
type MapChunk9Data struct {
	Rules    []MapChunk9Rule
	Logics   map[int]map[int][]int // 1-based logicIdx -> pointID -> nextPointIDs
	Segments map[[2]int][]Point    // (beginId, endId) -> points
}

// LoadMapChunk9Data loads all npcCreateRules, findPathLogic, and path segments from chunk tag 9.
func LoadMapChunk9Data(staticDir string, mapID uint32) MapChunk9Data {
	out := MapChunk9Data{
		Logics:   make(map[int]map[int][]int),
		Segments: make(map[[2]int][]Point),
	}
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return out
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return out
	}
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 9 {
			continue
		}
		var cd struct {
			Rules []struct {
				BeginSec      int64    `json:"beginSecond"`
				IntervalSec   int64    `json:"intervalSecond"`
				Camp          uint8    `json:"camp"`
				PosX          int16    `json:"posX"`
				PosY          int16    `json:"posY"`
				CreatePointID int      `json:"createPointId"`
				LogicID       int      `json:"findPathLogicId"`
				NpcIDs        []uint32 `json:"npcIds"`
			} `json:"npcCreateRules"`
			FindPathLogic []struct {
				LogicID        int `json:"logicId"`
				PointRelations []struct {
					PointID     int   `json:"pointId"`
					NextPointID []int `json:"nextPointIds"`
				} `json:"pointRelations"`
			} `json:"findPathLogic"`
			Paths []struct {
				BeginID int `json:"beginId"`
				EndID   int `json:"endId"`
				Points  []struct {
					X int16 `json:"x"`
					Y int16 `json:"y"`
				} `json:"points"`
			} `json:"paths"`
		}
		if json.Unmarshal(chunk.Data, &cd) == nil {
			for _, r := range cd.Rules {
				if len(r.NpcIDs) == 0 {
					continue
				}
				lid := r.LogicID
				if lid <= 0 {
					lid = 1
				}
				out.Rules = append(out.Rules, MapChunk9Rule{
					Camp:          r.Camp,
					X:             r.PosX,
					Y:             r.PosY,
					BeginSec:      r.BeginSec,
					IntervalSec:   r.IntervalSec,
					CreatePointID: r.CreatePointID,
					LogicID:       lid,
					NpcIDs:        r.NpcIDs,
				})
			}
			for idx, fl := range cd.FindPathLogic {
				key := idx + 1 // rules index findPathLogic array 1-based in authored maps (or use fl.LogicID when distinct)
				if fl.LogicID > 0 && idx == 0 && len(cd.FindPathLogic) == 1 {
					key = fl.LogicID
				}
				adj := make(map[int][]int, len(fl.PointRelations))
				for _, rel := range fl.PointRelations {
					if len(rel.NextPointID) > 0 {
						cp := make([]int, len(rel.NextPointID))
						copy(cp, rel.NextPointID)
						adj[rel.PointID] = cp
					}
				}
				out.Logics[key] = adj
			}
			for _, seg := range cd.Paths {
				pts := make([]Point, 0, len(seg.Points))
				for _, pt := range seg.Points {
					pts = append(pts, Point{X: pt.X, Y: pt.Y})
				}
				out.Segments[[2]int{seg.BeginID, seg.EndID}] = pts
			}
		}
	}
	return out
}

// LookupSegmentPoints returns segment points from a -> b (reversing if stored as b -> a).
func LookupSegmentPoints(segments map[[2]int][]Point, a, b int) []Point {
	if pts, ok := segments[[2]int{a, b}]; ok && len(pts) > 0 {
		return pts
	}
	if rev, ok := segments[[2]int{b, a}]; ok && len(rev) > 0 {
		out := make([]Point, len(rev))
		for i := range rev {
			out[i] = rev[len(rev)-1-i]
		}
		return out
	}
	return nil
}

// SimplifyCollinearRoute removes collinear middle waypoints so client tweens smoothly across straight segments.
func SimplifyCollinearRoute(pts []Point) []Point {
	if len(pts) <= 2 {
		return pts
	}
	out := make([]Point, 0, len(pts))
	out = append(out, pts[0])
	for i := 1; i < len(pts)-1; i++ {
		a := out[len(out)-1]
		p := pts[i]
		b := pts[i+1]
		dx1, dy1 := int(p.X)-int(a.X), int(p.Y)-int(a.Y)
		dx2, dy2 := int(b.X)-int(p.X), int(b.Y)-int(p.Y)
		if dx1*dy2 != dy1*dx2 {
			out = append(out, p)
		}
	}
	out = append(out, pts[len(pts)-1])
	return out
}

// BuildLinearRoute walks a directed chain in logic starting from startPt, concatenating segment waypoints.
func BuildLinearRoute(startPt int, logic map[int][]int, segments map[[2]int][]Point) []Point {
	if len(logic) == 0 || startPt == 0 {
		return nil
	}
	var full []Point
	cur := startPt
	visited := make(map[[2]int]bool)
	for step := 0; step < 64; step++ {
		nexts := logic[cur]
		if len(nexts) == 0 {
			break
		}
		nxt := nexts[0]
		// For branching paths (e.g. map 20 point 21 -> [7, 17]), pick the next node whose outgoing segment exists cleanly
		if len(nexts) > 1 {
			for _, cand := range nexts {
				if len(LookupSegmentPoints(segments, cur, cand)) > 0 {
					nxt = cand
					break
				}
			}
		}
		edge := [2]int{cur, nxt}
		if visited[edge] {
			break
		}
		visited[edge] = true
		seg := LookupSegmentPoints(segments, cur, nxt)
		if len(seg) > 0 {
			startIdx := 0
			if len(full) > 0 && full[len(full)-1] == seg[0] {
				startIdx = 1
			}
			full = append(full, seg[startIdx:]...)
		}
		cur = nxt
		if cur == startPt {
			break
		}
	}
	return SimplifyCollinearRoute(full)
}

// LoadMapWaveRules loads npcCreateRules and first escort path from map.json chunk tag 9.
func LoadMapWaveRules(staticDir string, mapID uint32) ([]MapWaveRule, []Point) {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil, nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, nil
	}
	var rules []MapWaveRule
	var pathPts []Point
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 9 {
			continue
		}
		var cd struct {
			Rules []struct {
				BeginSec    int64    `json:"beginSecond"`
				IntervalSec int64    `json:"intervalSecond"`
				Camp        uint8    `json:"camp"`
				PosX        int16    `json:"posX"`
				PosY        int16    `json:"posY"`
				NpcIDs      []uint32 `json:"npcIds"`
			} `json:"npcCreateRules"`
			Paths []struct {
				Points []struct {
					X int16 `json:"x"`
					Y int16 `json:"y"`
				} `json:"points"`
			} `json:"paths"`
		}
		if json.Unmarshal(chunk.Data, &cd) == nil {
			for _, r := range cd.Rules {
				if r.Camp == 0 || len(r.NpcIDs) == 0 {
					continue
				}
				iv := r.IntervalSec * 1000
				if iv < 15000 {
					iv = 30000
				}
				rules = append(rules, MapWaveRule{
					Camp:       r.Camp,
					X:          r.PosX,
					Y:          r.PosY,
					BeginMS:    r.BeginSec * 1000,
					IntervalMS: iv,
					NpcIDs:     r.NpcIDs,
				})
			}
			if len(cd.Paths) > 0 && len(pathPts) == 0 {
				for _, pt := range cd.Paths[0].Points {
					pathPts = append(pathPts, Point{X: pt.X, Y: pt.Y})
				}
			}
		}
	}
	return rules, pathPts
}

// PveMapRule represents a PvE NPC spawn rule from map.json chunk tag 9.
type PveMapRule struct {
	WaveIndex   int
	Camp        uint8
	X, Y        int16
	BeginMS     int64
	IntervalMS  int64
	ReliveCount int
	NpcIDs      []uint32
}

// MapZone represents a rectangular script zone loaded from map.json chunk tag 8 (e.g. fountain heal/damage zones).
type MapZone struct {
	ID     uint32
	Camp   uint8
	BeginX int16
	BeginY int16
	Width  int16
	Height int16
}

// Contains returns true if point (x, y) lies inside the zone rectangle.
func (z MapZone) Contains(x, y int16) bool {
	return x >= z.BeginX && x <= z.BeginX+z.Width && y >= z.BeginY && y <= z.BeginY+z.Height
}

// LoadMapZones loads rectangular zones from map.json chunk tag 8.
func LoadMapZones(staticDir string, mapID uint32) []MapZone {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var zones []MapZone
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 8 {
			continue
		}
		var cd struct {
			Zones []struct {
				ID      uint32 `json:"nId"`
				BeginX  int16  `json:"beginX"`
				BeginY  int16  `json:"beginY"`
				Width   int16  `json:"width"`
				Height  int16  `json:"height"`
				Scripts []struct {
					Type   int `json:"type"`
					ParamA int `json:"paramA"`
				} `json:"scripts"`
			} `json:"zones"`
		}
		if json.Unmarshal(chunk.Data, &cd) != nil {
			continue
		}
		for _, z := range cd.Zones {
			if z.Width <= 0 || z.Height <= 0 {
				continue
			}
			var camp uint8
			for _, sc := range z.Scripts {
				if sc.Type == 3 && (sc.ParamA == 1 || sc.ParamA == 2) {
					if mapID == 174 {
						camp = uint8(sc.ParamA)
					} else {
						camp = uint8(3 - sc.ParamA)
					}
					break
				}
			}
			if camp != 1 && camp != 2 {
				continue
			}
			zones = append(zones, MapZone{
				ID:     z.ID,
				Camp:   camp,
				BeginX: z.BeginX,
				BeginY: z.BeginY,
				Width:  z.Width,
				Height: z.Height,
			})
		}
	}
	return zones
}

// LoadMapCampSpawns loads spawn points for a specific camp from map.json chunk tag 3 (iCamp==camp).
func LoadMapCampSpawns(staticDir string, mapID uint32, camp uint8) []Point {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var pts []Point
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 3 {
			continue
		}
		var cd struct {
			Points []struct {
				Camp uint8 `json:"iCamp"`
				X    int16 `json:"iCenterX"`
				Y    int16 `json:"iCenterY"`
			} `json:"points"`
		}
		if json.Unmarshal(chunk.Data, &cd) == nil {
			for _, p := range cd.Points {
				if p.Camp == camp {
					pts = append(pts, Point{X: p.X, Y: p.Y})
				}
			}
		}
	}
	return pts
}

// LoadMapPveRules loads PvE npcCreateRules (including waveIndex and camp==0) from map.json chunk tag 9.
func LoadMapPveRules(staticDir string, mapID uint32) []PveMapRule {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var rules []PveMapRule
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 9 {
			continue
		}
		var cd struct {
			Rules []struct {
				WaveIndex   int      `json:"waveIndex"`
				BeginSec    int64    `json:"beginSecond"`
				IntervalSec int64    `json:"intervalSecond"`
				ReliveCount int      `json:"reliveCount"`
				Camp        uint8    `json:"camp"`
				PosX        int16    `json:"posX"`
				PosY        int16    `json:"posY"`
				NpcIDs      []uint32 `json:"npcIds"`
			} `json:"npcCreateRules"`
		}
		if json.Unmarshal(chunk.Data, &cd) == nil {
			for _, r := range cd.Rules {
				if len(r.NpcIDs) == 0 {
					continue
				}
				rules = append(rules, PveMapRule{
					WaveIndex:   r.WaveIndex,
					Camp:        r.Camp,
					X:           r.PosX,
					Y:           r.PosY,
					BeginMS:     r.BeginSec * 1000,
					IntervalMS:  r.IntervalSec * 1000,
					ReliveCount: r.ReliveCount,
					NpcIDs:      r.NpcIDs,
				})
			}
		}
	}
	return rules
}

// LoadMapCamp2Spawns loads enemy/Boss spawn points from map.json chunk tag 3 (iCamp==2) and tag 9 (npcCreateRules).
func LoadMapCamp2Spawns(staticDir string, mapID uint32) []Point {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var pts []Point
	for _, chunk := range doc.Chunks {
		if chunk.Tag == 3 {
			var cd struct {
				Points []struct {
					Camp uint8 `json:"iCamp"`
					X    int16 `json:"iCenterX"`
					Y    int16 `json:"iCenterY"`
				} `json:"points"`
			}
			if json.Unmarshal(chunk.Data, &cd) == nil {
				for _, p := range cd.Points {
					if p.Camp == 2 || p.Camp == 200 {
						pts = append(pts, Point{X: p.X, Y: p.Y})
					}
				}
			}
		} else if chunk.Tag == 9 {
			var cd struct {
				Rules []struct {
					Camp uint8 `json:"camp"`
					PosX int16 `json:"posX"`
					PosY int16 `json:"posY"`
				} `json:"npcCreateRules"`
			}
			if json.Unmarshal(chunk.Data, &cd) == nil {
				for _, r := range cd.Rules {
					if (r.Camp == 0 || r.Camp == 2 || r.Camp == 200) && (r.PosX != 0 || r.PosY != 0) {
						pts = append(pts, Point{X: r.PosX, Y: r.PosY})
					}
				}
			}
		}
	}
	return pts
}

// parseInt32 parses various JSON value types (string or number) to int32.
func parseInt32(v interface{}) int32 {
	switch val := v.(type) {
	case string:
		n, _ := strconv.ParseInt(val, 10, 32)
		return int32(n)
	case float64:
		return int32(val)
	case json.Number:
		n, _ := val.Int64()
		return int32(n)
	}
	return 0
}

// NPCSegmentHit stores an ordered segment-vs-NPC collision result.
type NPCSegmentHit struct {
	Res  *MapNPCHitResult
	Frac float64
}

// CheckBulletNPCCollisionSegments checks all alive opposing NPCs hit along segment (x1,y1)->(x2,y2),
// skipping any IDs in skipIDs, sorted ascending by segment fraction.
func CheckBulletNPCCollisionSegments(npcs map[uint32]*MapNPC, x1, y1, x2, y2 float64, bulletCamp uint8, skipIDs map[uint32]bool) []NPCSegmentHit {
	var hits []NPCSegmentHit
	for _, npc := range npcs {
		if !npc.Alive {
			continue
		}
		if skipIDs != nil && skipIDs[npc.ID] {
			continue
		}
		if npc.Camp != 0 && npc.Camp == bulletCamp {
			continue
		}
		halfW := float64(npc.Width) / 2.0
		halfH := float64(npc.Height) / 2.0
		if halfW <= 0 {
			halfW = 36
		}
		if halfH <= 0 {
			halfH = 36
		}
		w := WallRect{
			Left:   float64(npc.X) - halfW,
			Top:    float64(npc.Y) - halfH,
			Right:  float64(npc.X) + halfW,
			Bottom: float64(npc.Y) + halfH,
		}
		if hit, frac := segmentHitsSingleRect(w, x1, y1, x2, y2); hit {
			hits = append(hits, NPCSegmentHit{
				Res: &MapNPCHitResult{
					NpcID: npc.ID,
					HP:    npc.HP,
					Dead:  false,
					X:     npc.X,
					Y:     npc.Y,
				},
				Frac: frac,
			})
		}
	}
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].Frac < hits[j-1].Frac; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
	return hits
}

// CheckBulletNPCCollisionSegment checks if the segment (x1,y1)->(x2,y2) hits any alive NPC.
// Returns the earliest hit NPC and fraction along the segment, or nil if no hit.
func CheckBulletNPCCollisionSegment(npcs map[uint32]*MapNPC, x1, y1, x2, y2 float64, bulletCamp uint8) (*MapNPCHitResult, float64) {
	hits := CheckBulletNPCCollisionSegments(npcs, x1, y1, x2, y2, bulletCamp, nil)
	if len(hits) == 0 {
		return nil, 2.0
	}
	return hits[0].Res, hits[0].Frac
}

// SegmentCircleContact returns (true, earliestFraction) if segment (x1,y1)->(x2,y2) intersects circle (cx,cy,radius).
func SegmentCircleContact(x1, y1, x2, y2, cx, cy, radius float64) (bool, float64) {
	rx := x1 - cx
	ry := y1 - cy
	c := rx*rx + ry*ry - radius*radius
	if c <= 0 {
		return true, 0
	}
	dx := x2 - x1
	dy := y2 - y1
	a := dx*dx + dy*dy
	if a == 0 {
		return false, 1.0
	}
	b := 2 * (rx*dx + ry*dy)
	disc := b*b - 4*a*c
	if disc < 0 {
		return false, 1.0
	}
	t := (-b - math.Sqrt(disc)) / (2 * a)
	if t >= 0 && t <= 1 {
		return true, t
	}
	return false, 1.0
}

// MapFlag represents a capture point on occupy maps (ModeType == 2).
type MapFlag struct {
	Index            int32
	X                int16
	Y                int16
	Camp             int32 // 0=neutral, 1=camp1, 2=camp2
	Locked           int32
	Score            int32
	CaptureMS        int64
	CaptureCamp      uint8
	CaptureStartedAt int64
	ScoreDueAt       int64
	LastWire         [4]int32
	HasWire          bool
}

// LoadMapFlags loads capture flags (chunk tag 7) from map.json for occupy maps.
func LoadMapFlags(staticDir string, mapID uint32) []*MapFlag {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return nil
	}
	var doc struct {
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil
	}
	for _, chunk := range doc.Chunks {
		if chunk.Tag != 7 {
			continue
		}
		var chunkData struct {
			Flags []struct {
				Index      int32 `json:"iIndex"`
				CenterX    int16 `json:"iCenterX"`
				CenterY    int16 `json:"iCenterY"`
				Camp       int32 `json:"iCamp"`
				IsLock     int32 `json:"iIsLock"`
				AwardPoint int32 `json:"iControlAwardPoint"`
				ControlSec int64 `json:"iControlSecond"`
			} `json:"flags"`
		}
		if err := json.Unmarshal(chunk.Data, &chunkData); err != nil || len(chunkData.Flags) == 0 {
			return nil
		}
		flags := make([]*MapFlag, 0, len(chunkData.Flags))
		for _, f := range chunkData.Flags {
			capMS := f.ControlSec * 1000
			if capMS <= 0 {
				capMS = 4000
			}
			pts := f.AwardPoint
			if pts <= 0 {
				pts = 25
			}
			flags = append(flags, &MapFlag{
				Index:     f.Index,
				X:         f.CenterX,
				Y:         f.CenterY,
				Camp:      f.Camp,
				Locked:    f.IsLock,
				Score:     pts,
				CaptureMS: capMS,
			})
		}
		log.Printf("[map_objects] loaded %d capture flags for map %d", len(flags), mapID)
		return flags
	}
	return nil
}

// WallRect represents an axis-aligned solid wall rectangle from map.json chunk tag 1 (blocks).
type WallRect struct {
	Left, Top, Right, Bottom float64
}

// MapWalls holds the two sets of wall rectangles loaded from a map:
//   - BulletWalls: blocks bullets (solid walls only, instanceId == -1 and chunk-1 blocks)
//   - MovementWalls: blocks tank movement (solid walls + water grids, instanceId == -1 or -2)
//
// Python reference: battle_map.py uses self.walls (bullets) vs self.movement_walls (movement).
// Water grids (instanceId == -2) block vehicle movement but let bullets pass through.
type MapWalls struct {
	BulletWalls   []WallRect
	MovementWalls []WallRect
	Bounds        ArenaBounds
}

// LoadMapWalls loads wall rectangles from map.json and separates them into
// bullet-blocking (solid only) and movement-blocking (solid + water) sets.
// chunk tag 1 (blocks) → both sets; chunk tag 6 grids: instanceId -1 → both, -2 → movement only.
func LoadMapWalls(staticDir string, mapID uint32) MapWalls {
	mapPath := filepath.Join(staticDir, "godot", "a", "m", fmt.Sprintf("%d", mapID), "map.json")
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return MapWalls{Bounds: ArenaBounds{Left: 36, Top: 36, Right: 2400, Bottom: 2400}}
	}
	var doc struct {
		Header struct {
			MapWidth  int `json:"mapWidth"`
			MapHeight int `json:"mapHeight"`
		} `json:"header"`
		Chunks []struct {
			Tag  int             `json:"tag"`
			Data json.RawMessage `json:"data"`
		} `json:"chunks"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return MapWalls{}
	}
	var bulletWalls, movementOnly, blockWalls []WallRect
	hasGrids := false
	for _, chunk := range doc.Chunks {
		if chunk.Tag == 1 {
			var chunkData struct {
				Blocks []struct {
					CenterX float64 `json:"centerX"`
					CenterY float64 `json:"centerY"`
					Width   float64 `json:"width"`
					Height  float64 `json:"height"`
				} `json:"blocks"`
			}
			if err := json.Unmarshal(chunk.Data, &chunkData); err == nil {
				for _, b := range chunkData.Blocks {
					if b.Width <= 0 || b.Height <= 0 {
						continue
					}
					blockWalls = append(blockWalls, WallRect{
						Left:   b.CenterX - b.Width/2.0,
						Top:    b.CenterY - b.Height/2.0,
						Right:  b.CenterX + b.Width/2.0,
						Bottom: b.CenterY + b.Height/2.0,
					})
				}
			}
		} else if chunk.Tag == 6 && doc.Header.MapWidth >= 24 {
			hasGrids = true
			var chunkData struct {
				Grids []struct {
					GridIndex  int `json:"gridIndex"`
					InstanceID int `json:"instanceId"`
				} `json:"grids"`
			}
			if err := json.Unmarshal(chunk.Data, &chunkData); err == nil {
				cols := doc.Header.MapWidth / 24
				for _, g := range chunkData.Grids {
					if g.GridIndex < 0 {
						continue
					}
					if g.InstanceID == -1 {
						// Solid wall: blocks both bullets and movement
						col := g.GridIndex % cols
						row := g.GridIndex / cols
						bulletWalls = append(bulletWalls, WallRect{
							Left:   float64(col * 24),
							Top:    float64(row * 24),
							Right:  float64((col + 1) * 24),
							Bottom: float64((row + 1) * 24),
						})
					} else if g.InstanceID == -2 {
						// Water: blocks movement only, bullets pass through
						col := g.GridIndex % cols
						row := g.GridIndex / cols
						movementOnly = append(movementOnly, WallRect{
							Left:   float64(col * 24),
							Top:    float64(row * 24),
							Right:  float64((col + 1) * 24),
							Bottom: float64((row + 1) * 24),
						})
					}
					// <=-3 = bush (visual only, blocks nothing)
					// >=0 = NPC (handled separately)
				}
			}
		}
	}
	// Map 7 (battle_map.py:43): north/west empty exterior behind authored fence traps 72px tanks if jumped into.
	if mapID == 7 && doc.Header.MapWidth > 0 {
		movementOnly = append(movementOnly,
			WallRect{Left: 0, Top: 0, Right: float64(doc.Header.MapWidth), Bottom: 216},
			WallRect{Left: 0, Top: 0, Right: 216, Bottom: 504},
		)
	}
	// Map 1 (client map_data.gd EXTRA_WALLS): authored collision patches missing from chunk-6 grids.
	if mapID == 1 {
		bulletWalls = append(bulletWalls,
			WallRect{Left: 744, Top: 864, Right: 792, Bottom: 888},
			WallRect{Left: 720, Top: 888, Right: 792, Bottom: 960},
			WallRect{Left: 1680, Top: 336, Right: 1776, Bottom: 408},
		)
	}
	// Chunk tag 1 (blocks) often covers water (-2) areas on maps other than map 1/35.
	// When tag 6 grids are present, use -1 grids for BulletWalls and keep blocks in MovementWalls only.
	if hasGrids {
		movementOnly = append(movementOnly, blockWalls...)
	} else {
		bulletWalls = append(bulletWalls, blockWalls...)
	}
	// MovementWalls = all bullet walls + water-only/block walls
	moveWalls := make([]WallRect, 0, len(bulletWalls)+len(movementOnly))
	moveWalls = append(moveWalls, bulletWalls...)
	moveWalls = append(moveWalls, movementOnly...)

	bounds := ArenaBounds{Left: 36, Top: 36, Right: 2400, Bottom: 2400}
	if doc.Header.MapWidth > 72 {
		bounds.Right = int16(doc.Header.MapWidth - 36)
	}
	if doc.Header.MapHeight > 72 {
		bounds.Bottom = int16(doc.Header.MapHeight - 36)
	}

	log.Printf("[map_objects] loaded %d bullet walls + %d water walls = %d movement walls for map %d (bounds=%+v)",
		len(bulletWalls), len(movementOnly), len(moveWalls), mapID, bounds)
	return MapWalls{BulletWalls: bulletWalls, MovementWalls: moveWalls, Bounds: bounds}
}

func isStaticNPCObstacle(npc *MapNPC) bool {
	if npc == nil || !npc.Alive || npc.Width <= 0 || npc.Height <= 0 {
		return false
	}
	if npc.Type == 51 || npc.Type == 52 || npc.Type == 53 || npc.Type == 7 {
		return false
	}
	if (npc.ID>>26) == 5 || (npc.ID >= 800000 && npc.ID < 1000000) || npc.OwnerID != 0 {
		return false
	}
	switch npc.PvpKind {
	case "robo", "chieftain", "mine_spider", "mascot", "lane_creep", "base_robot", "cow", "bomb_cart", "tornado", "shadow", "clone":
		return false
	}
	return true
}

func npcObstacleWalls(npcs map[uint32]*MapNPC) []WallRect {
	if len(npcs) == 0 {
		return nil
	}
	var walls []WallRect
	for _, npc := range npcs {
		if !isStaticNPCObstacle(npc) {
			continue
		}
		halfW := float64(npc.Width) / 2.0
		halfH := float64(npc.Height) / 2.0
		walls = append(walls, WallRect{
			Left:   float64(npc.X) - halfW,
			Top:    float64(npc.Y) - halfH,
			Right:  float64(npc.X) + halfW,
			Bottom: float64(npc.Y) + halfH,
		})
	}
	return walls
}

// NPCMovementWalls builds additional movement wall rects from alive static map NPCs
// (destructible props iType=1/5, bases iType=3, turrets iType=4, repair boxes iType=6).
func NPCMovementWalls(npcs map[uint32]*MapNPC) []WallRect {
	return npcObstacleWalls(npcs)
}

// StaticNPCObstacleWalls builds blocking wall rects from alive static map NPCs
// (obstacles iType=1, bases iType=3, turrets iType=4, barrels iType=5, repair boxes iType=6).
// Excludes visual markers (iType 51/52/53), dynamic moving PvE/wave monsters, and combat PvP units.
func StaticNPCObstacleWalls(npcs map[uint32]*MapNPC) []WallRect {
	return npcObstacleWalls(npcs)
}

// PointInsideWall checks if a point (px, py) is inside any wall rectangle.
// Used for movement validation — rejects positions inside solid walls or water.
func PointInsideWall(walls []WallRect, px, py float64) bool {
	for _, w := range walls {
		if px >= w.Left && px <= w.Right && py >= w.Top && py <= w.Bottom {
			return true
		}
	}
	return false
}

func segmentHitsSingleRect(w WallRect, x1, y1, x2, y2 float64) (bool, float64) {
	dx := x2 - x1
	dy := y2 - y1
	low, high := 0.0, 1.0
	if dx == 0 {
		if x1 < w.Left || x1 > w.Right {
			return false, 1.0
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
			return false, 1.0
		}
	}
	if dy == 0 {
		if y1 < w.Top || y1 > w.Bottom {
			return false, 1.0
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
			return false, 1.0
		}
	}
	return true, low
}

// SegmentHitsWall checks if the segment (x1,y1)->(x2,y2) intersects any wall rectangle.
// Returns (true, earliestFraction) using slab clipping (matching Python combat_geometry.rect_contact).
func SegmentHitsWall(walls []WallRect, x1, y1, x2, y2 float64) (bool, float64) {
	if len(walls) == 0 {
		return false, 1.0
	}
	hit := false
	first := 1.0
	for _, w := range walls {
		if h, frac := segmentHitsSingleRect(w, x1, y1, x2, y2); h && (!hit || frac < first) {
			hit = true
			first = frac
			if first == 0 {
				return true, 0
			}
		}
	}
	return hit, first
}
