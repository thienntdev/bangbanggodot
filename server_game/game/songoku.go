package game

import (
	"math"
	"sync"
	"time"
)

const (
	gokuBasicNormal = uint32(316100) // Quy Phái Khí Công (đạn năng lượng)
	gokuBuffAura1   = uint32(316131) // Phẫn Nộ Chi Hồn +20% tốc bắn
	gokuBuffAura2   = uint32(316132) // Phẫn Nộ Chi Hồn +40% tốc bắn
	gokuBuffAura3   = uint32(316133) // Phẫn Nộ Chi Hồn +60% tốc bắn
	gokuPassiveBuff = uint32(316141) // Buff quét aura Phẫn Nộ Chi Hồn
	gokuSkillE      = uint32(316201) // Thuấn Gian Di Động (trễ 1s)
	gokuBuffEStun   = uint32(316213) // Choáng 1s khi trúng E
	gokuSkillSpace  = uint32(316301) // Tái Áp Chi Nộ (biến hình 12s)
	gokuBuffSpSlow  = uint32(316302) // Làm chậm -30% (2s)
)

// SongokuBehavior implements TankID 10000042 (Songoku / SongokuActions).
type SongokuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	formActive bool
	formLevel  int
	formEndMS  int64
}

func init() {
	RegisterTankBehavior(10000042, func() ActorBehavior {
		return &SongokuBehavior{}
	})
}

func (s *SongokuBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.spawnBuffSent = false
	s.castEpoch++
	s.formActive = false
	s.formLevel = 0
	s.formEndMS = 0
}

func (s *SongokuBehavior) powerMultLocked(now int64) float64 {
	if !s.formActive || now >= s.formEndMS {
		return 1.0
	}
	mults := [4]float64{2.0, 2.1, 2.3, 2.5}
	if s.formLevel >= 0 && s.formLevel < 4 {
		return mults[s.formLevel]
	}
	return 2.0
}

func (s *SongokuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	mult := s.powerMultLocked(now)

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   gokuBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: mult,
				School:     "energy",
				Basic:      true,
			}},
		}
	case 1:
		return s.useSkillE(ctx, targetID, destX, destY, mult)
	case 2:
		return s.useSkillSpace(ctx, now, mult)
	}
	return ActionResult{}
}

func (s *SongokuBehavior) useSkillE(ctx *ActorContext, targetID uint32, destX, destY int16, mult float64) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 432, false)
	epoch := s.castEpoch

	res := ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: gokuSkillE, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: gokuSkillE,
			TargetID: targetID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				s.mu.Lock()
				cancelled := s.castEpoch != epoch
				s.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
				return ActionResult{
					Moves: []MoveEvent{{
						DestX:    lx,
						DestY:    ly,
						Speed:    0,
						MoveType: 5,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   gokuSkillE,
						StartX:     lx,
						StartY:     ly,
						DestX:      lx,
						DestY:      ly,
						Radius:     72,
						School:     "energy",
						DamageMult: 2.0 * mult,
						OnHitBuffs: []uint32{gokuBuffEStun},
					}},
				}
			},
		}},
	}
	if targetID != 0 {
		res.Buffs = []BuffEvent{{
			TargetID: targetID, TemplateID: gokuSkillE, InstID: gokuSkillE, Stacks: 1, DurationMS: 1000,
		}}
	}
	return res
}

func (s *SongokuBehavior) useSkillSpace(ctx *ActorContext, now int64, mult float64) ActionResult {
	px, py := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 288, true)
	if math.Hypot(float64(px-ctx.PosX), float64(py-ctx.PosY)) < 1 {
		px = ctx.PosX + 288
		py = ctx.PosY
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: gokuSkillSpace, CooldownMS: 20000}},
		Skills: []SkillEvent{{
			Template: gokuSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:        "circle",
			Template:     gokuSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       144,
			School:       "energy",
			DamageMult:   2.0 * mult,
			OnHitBuffs:   []uint32{gokuBuffSpSlow},
			PushTargets:  true,
			PushDestX:    px,
			PushDestY:    py,
			PushSpeed:    720,
			PushMoveType: 1,
			OnAreaHit: func(hitCount int) ActionResult {
				lvl := hitCount
				if lvl > 3 {
					lvl = 3
				}
				if lvl < 0 {
					lvl = 0
				}
				drs := [4]float64{0.1, 0.2, 0.4, 0.6}

				s.mu.Lock()
				s.formActive = true
				s.formLevel = lvl
				s.formEndMS = now + 12000
				s.mu.Unlock()

				return ActionResult{
					DamageReducePct: drs[lvl],
					DamageReduceMS:  12000,
					Buffs: []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: gokuBuffAura1, InstID: gokuBuffAura1, Remove: true},
						{TargetID: ctx.ActorID, TemplateID: gokuBuffAura2, InstID: gokuBuffAura2, Remove: true},
						{TargetID: ctx.ActorID, TemplateID: gokuBuffAura3, InstID: gokuBuffAura3, Remove: true},
						{TargetID: ctx.ActorID, TemplateID: uint32(316311 + lvl), InstID: uint32(316311 + lvl), Stacks: 1, DurationMS: 12000},
						{TargetID: ctx.ActorID, TemplateID: uint32(316321 + lvl), InstID: uint32(316321 + lvl), Stacks: 1, DurationMS: 12000},
						{TargetID: ctx.ActorID, TemplateID: uint32(316331 + lvl), InstID: uint32(316331 + lvl), Stacks: 1, DurationMS: 12000},
					},
				}
			},
		}},
	}
}

func (s *SongokuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if !s.spawnBuffSent {
		s.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: gokuPassiveBuff, InstID: gokuPassiveBuff, Stacks: 1,
		})
	}
	if s.formActive && nowMs >= s.formEndMS {
		s.formActive = false
		s.formLevel = 0
		res.ClearDamageReduce = true
	}
	return res
}
