package game

import (
	"math"
	"sync"
	"time"
)

const (
	sonBasicSpear   = uint32(326100) // Mâu (1.5x physical)
	sonPassiveBuff  = uint32(326101) // Thị Huyết
	sonPassiveMark  = uint32(326112) // Trạng thái phản ứng Thị Huyết
	sonSkillE       = uint32(326201) // Đại Địa Chi Nộ
	sonBuffEClear   = uint32(326211) // Gỡ câm lặng khi hết E
	sonSkillSpace   = uint32(326301) // Sơn Thần Giáng Lâm
	sonSkillSpForm  = uint32(326371) // Sơn Thần Giáng Lâm (dạng biến thân)
	sonObjGather    = uint32(326309) // Vật thể tụ lực Sơn Thần
	sonBuffStun     = uint32(326312) // Choáng giáng lâm (1s)
	sonObjLand      = uint32(326313) // Vùng giáng lâm (1.6s)
	sonBasicBoulder = uint32(326331) // Cự Thạch (1.0x physical, ignore armor, 120px splash)
	sonBuffSlow     = uint32(326332) // Làm chậm Cự Thạch (-50%, 1s)
	sonObjBoulder   = uint32(326351) // Hiệu ứng chuẩn bị Cự Thạch
	sonSkillR       = uint32(326401) // Đại Địa Nguyền Rủa
	sonBuffCurse1   = uint32(326402) // Làm chậm tăng dần (2.5s)
	sonBuffCurse2   = uint32(326403) // Dấu ấn nguyền rủa (3s)
	sonBuffCurse3   = uint32(326404) // Trạng thái phản ứng (3s)
	sonBuffPetrify  = uint32(326411) // Hóa đá (500ms)
	sonBuffCurseEnd = uint32(326422) // Kết thúc nguyền rủa (450ms)
)

var sonRageBuffs = []uint32{326201, 326202, 326203, 326204, 326205}
var sonGatherBuffs = []uint32{326301, 326304, 326305, 326306, 326307, 326308, 326316}
var sonActiveBuffs = []uint32{326309, 326310, 326316, 326321, 326322}
var sonEndBuffs = []uint32{326341, 326343, 326344}

type sonCurseState struct {
	x         int16
	y         int16
	markMS    int64
	petrifyMS int64
	endMS     int64
	marked    bool
	petrified bool
}

// SonTinhBehavior implements TankID 10000051 (Sơn Tinh / SonTinhActions).
type SonTinhBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool

	rageEndMS      int64
	rageEndPending bool

	formPhase    string // "", "gathering", "active"
	formLandMS   int64
	formActiveMS int64
	formEndMS    int64
	formLanded   bool
	formDestX    int16
	formDestY    int16

	curses []sonCurseState
}

func init() {
	RegisterTankBehavior(10000051, func() ActorBehavior {
		return &SonTinhBehavior{}
	})
}

func (s *SonTinhBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.spawnBuffSent = false
	s.rageEndMS = 0
	s.rageEndPending = false
	s.formPhase = ""
	s.formLandMS = 0
	s.formActiveMS = 0
	s.formEndMS = 0
	s.formLanded = false
	s.curses = nil
}

func (s *SonTinhBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		if s.formPhase == "gathering" {
			return ActionResult{}
		}
		isBoulder := s.formPhase == "active"
		tpl := sonBasicSpear
		rng := 580.0
		dmgMult := 1.5
		speed := int16(870) // 580 * 1.5
		if isBoulder {
			tpl = sonBasicBoulder
			rng = 552.0
			dmgMult = 1.0
			speed = int16(828) // 552 * 1.5
		}
		lifesteal := 0.25
		if s.rageEndPending && now < s.rageEndMS {
			lifesteal = 0.50
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(rng), false)
		res := ActionResult{BypassMPCost: true}
		if isBoulder {
			res.Objects = append(res.Objects, ObjectEvent{
				Template: sonObjBoulder,
				PosX:     ctx.PosX,
				PosY:     ctx.PosY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   300,
			})
		}

		if s.rageEndPending && now < s.rageEndMS {
			atk := 100.0
			if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
				atk = ctx.Config.Combat.Attack
			}
			budget := &VolleyBudget{
				MaxRaw: atk * dmgMult,
				Used:   make(map[uint32]float64),
			}
			angles := []float64{0, -15, 15}
			baseAngle := math.Atan2(float64(ty-ctx.PosY), float64(tx-ctx.PosX))
			for _, deg := range angles {
				rad := baseAngle + deg*math.Pi/180.0
				dx := ctx.PosX + int16(math.Round(math.Cos(rad)*rng))
				dy := ctx.PosY + int16(math.Round(math.Sin(rad)*rng))
				res.Fires = append(res.Fires, FireEvent{
					Template:   tpl,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      dx,
					DestY:      dy,
					Speed:      speed,
					DamageMult: dmgMult,
					School:     "physical",
					Basic:      true,
					Lifesteal:  lifesteal,
					Budget:     budget,
				})
			}
		} else {
			res.Fires = append(res.Fires, FireEvent{
				Template:   tpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      speed,
				DamageMult: dmgMult,
				School:     "physical",
				Basic:      true,
				Lifesteal:  lifesteal,
			})
		}
		return res

	case 1:
		s.rageEndMS = now + 4000
		s.rageEndPending = true
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			Skills: []SkillEvent{{
				Template: sonSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}
		for _, bid := range sonRageBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 4000,
			})
		}
		return res

	case 2:
		if s.formPhase != "" {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

		s.formPhase = "gathering"
		s.formLandMS = now + 1000
		s.formActiveMS = now + 2600
		s.formEndMS = now + 14600
		s.formLanded = false
		s.formDestX = lx
		s.formDestY = ly

		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			ImmuneMS:       2600,
			HealSelfMaxPct: 1.0,
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    0,
				MoveType: 3,
			}},
			Skills: []SkillEvent{{
				Template: sonSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  2,
				SkillID: sonSkillSpForm,
			}},
			Objects: []ObjectEvent{{
				Template: sonObjGather,
				PosX:     lx,
				PosY:     ly,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   2600,
			}},
		}
		for _, bid := range sonGatherBuffs {
			dur := uint32(14600)
			if bid == 326304 || bid == 326305 {
				dur = 2600
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		return res

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		s.curses = append(s.curses, sonCurseState{
			x:         tx,
			y:         ty,
			markMS:    now + 1000,
			petrifyMS: now + 3500,
			endMS:     now + 4000,
		})
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    sonSkillR,
				CooldownMS: 10000,
			}},
			Skills: []SkillEvent{{
				Template: sonSkillR,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template: sonSkillR,
				PosX:     tx,
				PosY:     ty,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   1000,
			}},
		}
	}

	return ActionResult{}
}

func (s *SonTinhBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != sonBasicSpear && template != sonBasicBoulder {
		return ActionResult{}
	}
	res := ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   targetID,
			TemplateID: sonPassiveMark,
			Stacks:     1,
			DurationMS: 100,
		}},
	}
	if template == sonBasicBoulder {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: sonBuffSlow,
			Stacks:     1,
			DurationMS: 1000,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   sonBasicBoulder,
			StartX:     ctx.TargetX,
			StartY:     ctx.TargetY,
			DestX:      ctx.TargetX,
			DestY:      ctx.TargetY,
			Radius:     120,
			School:     "physical",
			DamageMult: 1.0,
			Basic:      true,
			OnHitBuffs: []uint32{sonBuffSlow},
		})
	}
	return res
}

func (s *SonTinhBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if !s.spawnBuffSent {
		s.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: sonPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if s.rageEndPending && nowMs >= s.rageEndMS {
		s.rageEndPending = false
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     1,
			SkillID:    sonSkillE,
			CooldownMS: 8000,
		})
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: sonBuffEClear,
			Stacks:     1,
			DurationMS: 500,
		})
	}

	if s.formPhase == "gathering" {
		if !s.formLanded && nowMs >= s.formLandMS {
			s.formLanded = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   sonSkillSpace,
				StartX:     s.formDestX,
				StartY:     s.formDestY,
				DestX:      s.formDestX,
				DestY:      s.formDestY,
				Radius:     168,
				School:     "physical",
				DamageMult: 3.51,
				OnHitBuffs: []uint32{sonBuffStun},
			})
			res.Objects = append(res.Objects, ObjectEvent{
				Template: sonObjLand,
				PosX:     s.formDestX,
				PosY:     s.formDestY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   1600,
			})
		}
		if nowMs >= s.formActiveMS {
			s.formPhase = "active"
			for _, bid := range sonActiveBuffs {
				dur := uint32(12000)
				if bid == 326309 || bid == 326310 || bid == 326316 {
					dur = 14600
				}
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: bid,
					Stacks:     1,
					DurationMS: dur,
				})
			}
		}
	} else if s.formPhase == "active" && nowMs >= s.formEndMS {
		s.formPhase = ""
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     2,
			SkillID:    sonSkillSpace,
			CooldownMS: 30000,
		})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:  2,
			SkillID: sonSkillSpace,
		})
		for _, bid := range sonEndBuffs {
			dur := uint32(1000)
			if bid == 326341 {
				dur = 100
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
	}

	remaining := s.curses[:0]
	for i := range s.curses {
		c := &s.curses[i]
		if !c.marked && nowMs >= c.markMS {
			c.marked = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   sonSkillR,
				StartX:     c.x,
				StartY:     c.y,
				DestX:      c.x,
				DestY:      c.y,
				Radius:     168,
				OnHitBuffs: []uint32{sonBuffCurse1, sonBuffCurse2, sonBuffCurse3},
			})
		}
		if !c.petrified && nowMs >= c.petrifyMS {
			c.petrified = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   sonSkillR,
				StartX:     c.x,
				StartY:     c.y,
				DestX:      c.x,
				DestY:      c.y,
				Radius:     168,
				OnHitBuffs: []uint32{sonBuffPetrify},
			})
		}
		if nowMs >= c.endMS {
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   sonSkillR,
				StartX:     c.x,
				StartY:     c.y,
				DestX:      c.x,
				DestY:      c.y,
				Radius:     168,
				School:     "physical",
				DamageMult: 2.23,
				OnHitBuffs: []uint32{sonBuffCurseEnd},
			})
			continue
		}
		remaining = append(remaining, *c)
	}
	s.curses = remaining

	return res
}
