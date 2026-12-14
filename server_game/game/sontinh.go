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

	readyActive   bool
	readySlot     uint8
	readyAtMS     int64
	readyDestX    int16
	readyDestY    int16
	readyTargetID uint32

	rageEndMS      int64
	rageEndPending bool

	formPhase    string // "", "gathering", "active"
	formLandMS   int64
	formActiveMS int64
	formEndMS    int64
	formLanded   bool
	formDestX    int16
	formDestY    int16
	savedHP      int32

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
	s.readyActive = false
	s.readySlot = 0
	s.readyAtMS = 0
	s.rageEndMS = 0
	s.rageEndPending = false
	s.formPhase = ""
	s.formLandMS = 0
	s.formActiveMS = 0
	s.formEndMS = 0
	s.formLanded = false
	s.savedHP = 0
	s.curses = nil
}

// OnSpawnResult initializes Sơn Tinh's passive buff and restores base slot mappings preserving CDs.
func (s *SonTinhBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	s.spawnBuffSent = true
	s.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: sonPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		}},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: sonBasicSpear, PreserveCooldown: true},
			{SlotNo: 2, SkillID: sonSkillSpace, PreserveCooldown: true},
		},
	}
}

// IsMoveLocked returns true while Sơn Tinh is in a 100ms ready windup (Boulder or Space).
func (s *SonTinhBehavior) IsMoveLocked(nowMs int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readyActive && nowMs < s.readyAtMS
}

func newSonBoulderAreaHit(cx, cy int16, excludeTargetID uint32, lifesteal float64, hitSet map[uint32]bool) AreaHitEvent {
	return AreaHitEvent{
		Shape:               "circle",
		Template:            sonBasicBoulder,
		ExcludeTargetID:     excludeTargetID,
		StartX:              cx,
		StartY:              cy,
		DestX:               cx,
		DestY:               cy,
		Radius:              120,
		ExactCenter:         true,
		School:              "physical",
		DamageMult:          1.0,
		IgnoreArmor:         true,
		ExtraTrueMissingPct: 0.03,
		StructureDmgMult:    0.25,
		Basic:               true,
		Lifesteal:           lifesteal,
		NPCLifesteal:        lifesteal > 0,
		HitSet:              hitSet,
		OnHitBuffs:          []uint32{sonPassiveMark, sonBuffSlow},
	}
}

func (s *SonTinhBehavior) HasBorrowedBasicActive(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rageEndPending && nowMS < s.rageEndMS
}

func (s *SonTinhBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return kkBasicDart
}

func (s *SonTinhBehavior) fireBasicVolleyLocked(ctx *ActorContext, now int64, isBoulder bool, destX, destY int16) ActionResult {
	tpl := sonBasicSpear
	rng := 580.0
	dmgMult := 1.5
	speed := int16(870)
	school := "physical"
	preMissing := 0.03
	if isBoulder {
		tpl = sonBasicBoulder
		rng = 552.0
		dmgMult = 1.0
		speed = int16(828)
	} else if ctx.IsBorrowed {
		tpl = kkBasicDart
		rng = 408.0
		dmgMult = 1.0
		speed = int16(583)
		school = "energy"
		preMissing = 0
	}
	lifesteal := 0.25
	rage := s.rageEndPending && now < s.rageEndMS
	if rage {
		lifesteal = 0.50
	}
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(rng), false)

	// In Stone form (326331), boulders are lobbed to the aimed cursor point (<=552px),
	// pass over frontline units/obstacles/walls, and always detonate on landing (each E fan boulder splashes too).
	if isBoulder {
		throwDist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		if throwDist > rng {
			throwDist = rng
		}
		angles := []float64{0}
		var volleyHits map[uint32]bool
		if rage {
			angles = []float64{0, -15, 15}
			volleyHits = make(map[uint32]bool)
		}
		baseAngle := math.Atan2(float64(ty-ctx.PosY), float64(tx-ctx.PosX))
		var res ActionResult
		for _, deg := range angles {
			dx, dy := tx, ty
			if deg != 0 && throwDist > 0 {
				rad := baseAngle + deg*math.Pi/180.0
				dx = ctx.PosX + int16(math.Round(math.Cos(rad)*throwDist))
				dy = ctx.PosY + int16(math.Round(math.Sin(rad)*throwDist))
			}
			hits := volleyHits
			ls := lifesteal
			res.Fires = append(res.Fires, FireEvent{
				Template:            sonBasicBoulder,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               dx,
				DestY:               dy,
				Speed:               speed,
				DamageMult:          dmgMult,
				School:              "physical",
				Basic:               true,
				Lifesteal:           ls,
				PreMissingPct:       0.03,
				IgnoreArmor:         true,
				IgnoreActors:        true,
				ThroughWalls:        true,
				SkipProjectileBlock: true,
				SkipDirectDamage:    true,
				BlowOnEnd:           true,
				StructureDmgMult:    0.25,
				OnEnd: func(endX, endY int16) ActionResult {
					return ActionResult{
						AreaHits: []AreaHitEvent{newSonBoulderAreaHit(endX, endY, 0, ls, hits)},
					}
				},
			})
		}
		return res
	}

	var res ActionResult
	if rage {
		atk := 100.0
		if ctx.IsBorrowed {
			if ctx.EnergyAttack > 0 {
				atk = ctx.EnergyAttack
			} else if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
				atk = ctx.Config.Combat.EnergyAtk
			}
		} else {
			if ctx.PhysAttack > 0 {
				atk = ctx.PhysAttack
			} else if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
				atk = ctx.Config.Combat.Attack
			}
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
				Template:      tpl,
				StartX:        ctx.PosX,
				StartY:        ctx.PosY,
				DestX:         dx,
				DestY:         dy,
				Speed:         speed,
				DamageMult:    dmgMult,
				School:        school,
				Basic:         true,
				Lifesteal:     lifesteal,
				PreMissingPct: preMissing,
				StopAtWalls:   true,
				Budget:        budget,
			})
		}
	} else {
		res.Fires = append(res.Fires, FireEvent{
			Template:      tpl,
			StartX:        ctx.PosX,
			StartY:        ctx.PosY,
			DestX:         tx,
			DestY:         ty,
			Speed:         speed,
			DamageMult:    dmgMult,
			School:        school,
			Basic:         true,
			Lifesteal:     lifesteal,
			PreMissingPct: preMissing,
			StopAtWalls:   true,
		})
	}
	return res
}

func (s *SonTinhBehavior) endRageLocked(ctx *ActorContext) ActionResult {
	s.rageEndPending = false
	res := ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    sonSkillE,
			CooldownMS: 8000,
		}},
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: sonBuffEClear,
			Stacks:     1,
			DurationMS: 500,
		}},
	}
	for _, bid := range sonRageBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Remove:     true,
		})
	}
	return res
}

func (s *SonTinhBehavior) endFormLocked(ctx *ActorContext) ActionResult {
	s.formPhase = ""
	restoredHP := s.savedHP
	s.savedHP = 0
	res := ActionResult{
		SetSelfHP: restoredHP,
		Cooldowns: []CooldownEvent{{
			SlotNo:     2,
			SkillID:    sonSkillSpace,
			CooldownMS: 30000,
		}},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: sonBasicSpear, PreserveCooldown: true},
			{SlotNo: 2, SkillID: sonSkillSpace, PreserveCooldown: true},
		},
	}
	for _, bid := range append([]uint32{sonSkillSpace, 326306, 326307, 326308}, sonActiveBuffs...) {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Remove:     true,
		})
	}
	for _, bid := range sonEndBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			Stacks:     1,
			DurationMS: 1000,
		})
	}
	return res
}

func (s *SonTinhBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	switch slotNo {
	case 0:
		if s.formPhase == "gathering" || s.readyActive {
			return ActionResult{}
		}
		if s.formPhase == "active" {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 552, false)
			s.readyActive = true
			s.readySlot = 0
			s.readyAtMS = now + 100
			s.readyDestX = tx
			s.readyDestY = ty
			s.readyTargetID = targetID
			return ActionResult{
				BypassMPCost: true,
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       sonBasicBoulder,
					CooldownMS:    BasicFireCooldownMS(ctx),
					ExactCooldown: true,
				}},
				Skills: []SkillEvent{{
					Template: sonBasicBoulder,
					TargetID: targetID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    tx,
					DestY:    ty,
					Ready:    1,
				}},
				Objects: []ObjectEvent{{
					Template: sonObjBoulder,
					PosX:     tx,
					PosY:     ty,
					Camp:     ctx.Camp,
					OwnerID:  ctx.ActorID,
					LifeMS:   500,
				}},
			}
		}
		if ctx.IsBorrowed && !(s.rageEndPending && now < s.rageEndMS) {
			return ActionResult{}
		}
		res := s.fireBasicVolleyLocked(ctx, now, false, destX, destY)
		res.BypassMPCost = true
		cdSkill := sonBasicSpear
		if ctx.IsBorrowed {
			cdSkill = kkBasicDart
		}
		res.Cooldowns = []CooldownEvent{{
			SlotNo:        0,
			SkillID:       cdSkill,
			CooldownMS:    BasicFireCooldownMS(ctx),
			ExactCooldown: true,
		}}
		return res

	case 1:
		if (s.rageEndPending && now < s.rageEndMS) || s.formPhase == "gathering" || s.readyActive {
			return ActionResult{}
		}
		s.rageEndMS = now + 4000
		s.rageEndPending = true
		res := ActionResult{
			BypassMPCost: true,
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
		if s.formPhase != "" || s.readyActive {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		s.readyActive = true
		s.readySlot = 2
		s.readyAtMS = now + 100
		s.readyDestX = tx
		s.readyDestY = ty
		s.readyTargetID = targetID
		return ActionResult{
			BypassMPCost: true,
			Skills: []SkillEvent{{
				Template: sonSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}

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
				SlotNo:     10,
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
				Template:        sonSkillR,
				ObjectKind:      4,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
		}
	}

	return ActionResult{}
}

func (s *SonTinhBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx.IsBorrowed || (template != sonBasicSpear && template != sonBasicBoulder) {
		return ActionResult{}
	}
	var res ActionResult
	if targetID != 0 {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: sonPassiveMark,
			Stacks:     1,
			DurationMS: 100,
		})
	}
	if template == sonBasicBoulder {
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: sonBuffSlow,
				Stacks:     1,
				DurationMS: 1000,
			})
		}
		cx, cy := ctx.HitX, ctx.HitY
		if cx == 0 && cy == 0 {
			cx, cy = ctx.TargetX, ctx.TargetY
		}
		ls := 0.25
		s.mu.Lock()
		if s.rageEndPending && time.Now().UnixMilli() < s.rageEndMS {
			ls = 0.50
		}
		s.mu.Unlock()
		res.AreaHits = append(res.AreaHits, newSonBoulderAreaHit(cx, cy, targetID, ls, nil))
	}
	return res
}

func (s *SonTinhBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if s.formPhase == "active" && (ctx.Rescued || ctx.HP <= 1 || ctx.Killed) {
		endRes := s.endFormLocked(ctx)
		res.SetSelfHP = endRes.SetSelfHP
		res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
	}
	if ctx.Killed {
		if s.formPhase == "gathering" {
			s.formPhase = ""
			s.savedHP = 0
			res.ClearImmune = true
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: sonSkillSpace, PreserveCooldown: true})
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:     2,
				SkillID:    sonSkillSpace,
				CooldownMS: 30000,
			})
			for _, bid := range append([]uint32{sonSkillSpace}, sonGatherBuffs...) {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid, InstID: bid})
			}
		}
		if s.readyActive {
			tpl := sonBasicBoulder
			if s.readySlot == 2 {
				tpl = sonSkillSpace
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:     2,
					SkillID:    sonSkillSpace,
					CooldownMS: 30000,
				})
			}
			s.readyActive = false
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: tpl})
		}
		if s.rageEndPending {
			endRage := s.endRageLocked(ctx)
			res.Cooldowns = append(res.Cooldowns, endRage.Cooldowns...)
			res.Buffs = append(res.Buffs, endRage.Buffs...)
		}
	}
	return res
}

func (s *SonTinhBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if !s.spawnBuffSent && (ctx == nil || !ctx.IsBorrowed) {
		s.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: sonPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if s.readyActive {
		if ctx.Controlled || ctx.Silenced || ctx.AttackerDead {
			slot := s.readySlot
			s.readyActive = false
			tpl := sonBasicBoulder
			if slot == 2 {
				tpl = sonSkillSpace
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:     2,
					SkillID:    sonSkillSpace,
					CooldownMS: 30000,
				})
			}
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: tpl})
		} else if nowMs >= s.readyAtMS {
			slot := s.readySlot
			dx, dy := s.readyDestX, s.readyDestY
			s.readyActive = false
			if slot == 0 {
				fireRes := s.fireBasicVolleyLocked(ctx, nowMs, true, dx, dy)
				res.Fires = append(res.Fires, fireRes.Fires...)
			} else if slot == 2 {
				lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, dx, dy, ctx.Bounds)
				saved := ctx.HP
				if saved <= 0 && ctx.Config != nil {
					saved = ctx.Config.HP
				}
				if saved <= 0 {
					saved = 1
				}
				s.savedHP = saved
				s.formPhase = "gathering"
				s.formLandMS = nowMs + 1000
				s.formActiveMS = nowMs + 2600
				s.formEndMS = nowMs + 14600
				s.formLanded = false
				s.formDestX = lx
				s.formDestY = ly

				res.ImmuneMS = 2600
				res.HealSelfMaxPct = 1.0
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    0,
					MoveType: 5,
				})
				res.Skills = append(res.Skills, SkillEvent{
					Template: sonSkillSpace,
					TargetID: ctx.ActorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
				})
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:  2,
					SkillID: sonSkillSpForm,
				})
				res.Objects = append(res.Objects, ObjectEvent{
					Template: sonObjGather,
					PosX:     lx,
					PosY:     ly,
					Camp:     ctx.Camp,
					OwnerID:  ctx.ActorID,
					LifeMS:   1000,
				})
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
			}
		}
	}

	if s.rageEndPending && nowMs >= s.rageEndMS {
		endRage := s.endRageLocked(ctx)
		res.Cooldowns = append(res.Cooldowns, endRage.Cooldowns...)
		res.Buffs = append(res.Buffs, endRage.Buffs...)
	}

	if s.formPhase == "gathering" {
		if !s.formLanded && nowMs >= s.formLandMS {
			s.formLanded = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:            "circle",
				Template:         sonSkillSpace,
				StartX:           s.formDestX,
				StartY:           s.formDestY,
				DestX:            s.formDestX,
				DestY:            s.formDestY,
				Radius:           168,
				ExactCenter:      true,
				School:           "physical",
				DamageMult:       3.51,
				StructureDmgMult: 0.25,
				OnHitBuffs:       []uint32{sonBuffStun},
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
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:           0,
				SkillID:          sonBasicBoulder,
				PreserveCooldown: true,
			})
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
		endRes := s.endFormLocked(ctx)
		res.SetSelfHP = endRes.SetSelfHP
		res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
	}

	remaining := s.curses[:0]
	for i := range s.curses {
		c := &s.curses[i]
		if !c.marked && nowMs >= c.markMS {
			c.marked = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    sonSkillR,
				StartX:      c.x,
				StartY:      c.y,
				DestX:       c.x,
				DestY:       c.y,
				Radius:      168,
				ExactCenter: true,
				NoDamage:    true,
				OnHitBuffs:  []uint32{sonBuffCurse1, sonBuffCurse2, sonBuffCurse3},
			})
		}
		if !c.petrified && nowMs >= c.petrifyMS {
			c.petrified = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:                   "circle",
				Template:                sonSkillR,
				StartX:                  c.x,
				StartY:                  c.y,
				DestX:                   c.x,
				DestY:                   c.y,
				Radius:                  5000,
				ExactCenter:             true,
				NoDamage:                true,
				RequireTargetBuff:       sonBuffCurse2,
				RequireTargetBuffCaster: ctx.ActorID,
				OnHitBuffs:              []uint32{sonBuffPetrify},
			})
		}
		if nowMs >= c.endMS {
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:                   "circle",
				Template:                sonSkillR,
				StartX:                  c.x,
				StartY:                  c.y,
				DestX:                   c.x,
				DestY:                   c.y,
				Radius:                  5000,
				ExactCenter:             true,
				School:                  "physical",
				DamageMult:              2.23,
				RequireTargetBuff:       sonBuffCurse2,
				RequireTargetBuffCaster: ctx.ActorID,
				OnHitBuffs:              []uint32{sonBuffCurseEnd},
			})
			continue
		}
		remaining = append(remaining, *c)
	}
	s.curses = remaining

	return res
}
