package game

import (
	"math"
	"sync"
	"time"
)

const (
	slTankID uint32 = 10000089

	slBasicAttack uint32 = 364100
	slBuffSlow    uint32 = 364103
	slBuffAtkSpd  uint32 = 364109

	slSkillE     uint32 = 364201
	slSkillSpace uint32 = 364301
	slSkillSweep uint32 = 364501
	slBuffSpKill uint32 = 364307
	slBuffSpRev  uint32 = 364308

	slSkillR    uint32 = 364401
	slObjRLand  uint32 = 364402
	slBuffRWind uint32 = 364403
	slObjRTake  uint32 = 364404
	slObjRExpl  uint32 = 364408
	slBuffRJump uint32 = 364409
)

var slBurns = [4]uint32{364102, 364105, 364106, 364107}
var slSpaceBuffs = []uint32{364301, 364302, 364303, 364304, 364305}

type slBurnMark struct {
	stacks      uint8
	nextStackMS int64
	endMS       int64
}

func init() {
	RegisterTankBehavior(slTankID, func() ActorBehavior {
		return &StarLordBehavior{}
	})
}

// StarLordBehavior implements Star Lord (10000089) matching starlord_actions.py.
type StarLordBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch      uint64
	marks      map[uint32]*slBurnMark
	sweepEndMS int64
}

func (s *StarLordBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.marks = make(map[uint32]*slBurnMark)
	s.sweepEndMS = 0
}

func (s *StarLordBehavior) applyBurnLocked(ctx *ActorContext, targetID uint32, now int64) ActionResult {
	if s.marks == nil {
		s.marks = make(map[uint32]*slBurnMark)
	}
	old := s.marks[targetID]
	var stacks uint8
	var nextStackMS int64
	if old != nil && now < old.endMS {
		stacks = old.stacks
		nextStackMS = old.nextStackMS
	}
	if now >= nextStackMS {
		if stacks < 4 {
			stacks++
		}
		nextStackMS = now + 500
	}
	if stacks == 0 {
		stacks = 1
	}

	tpl := slBurns[stacks-1]
	mark := &slBurnMark{
		stacks:      stacks,
		nextStackMS: nextStackMS,
		endMS:       now + 2000,
	}
	s.marks[targetID] = mark

	buffs := make([]BuffEvent, 0, 6)
	for _, b := range slBurns {
		if b != tpl {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: b})
		}
	}
	buffs = append(buffs,
		BuffEvent{TargetID: targetID, TemplateID: tpl, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: targetID, TemplateID: slBuffSlow, Stacks: stacks, DurationMS: 2000},
	)

	burnArea := AreaHitEvent{
		Shape:      "circle",
		Template:   tpl,
		TargetID:   targetID,
		StartX:     ctx.PosX,
		StartY:     ctx.PosY,
		DestX:      ctx.PosX,
		DestY:      ctx.PosY,
		Radius:     2000,
		School:     "energy",
		DamageMult: 0.1 * float64(stacks),
	}
	epoch := s.epoch

	return ActionResult{
		Buffs:    buffs,
		AreaHits: []AreaHitEvent{burnArea},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != epoch || s.marks[targetID] != mark {
					return ActionResult{}
				}
				return ActionResult{AreaHits: []AreaHitEvent{burnArea}}
			},
		}},
	}
}

func (s *StarLordBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 580, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   slBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1050,
				DamageMult: 1.5,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: slSkillE, CooldownMS: 6000}},
			Fires: []FireEvent{{
				Template:   slSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      550,
				DamageMult: 0,
				School:     "energy",
			}},
		}

	case 2:
		s.sweepEndMS = now + 3000
		buffs := make([]BuffEvent, 0, len(slSpaceBuffs)+1)
		for _, bid := range slSpaceBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
		}
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: slBuffSpRev, Stacks: 1, DurationMS: 4000})

		delayed := make([]DelayedAction, 0, 12)
		for i := 1; i <= 12; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 250 * i,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: slSkillSweep,
							TargetID: ctx.ActorID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    ctx.PosX,
							DestY:    ctx.PosY,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   slSkillSweep,
							StartX:     ctx.PosX,
							StartY:     ctx.PosY,
							DestX:      ctx.PosX,
							DestY:      ctx.PosY,
							Radius:     288,
							School:     "energy",
							DamageMult: 1.0,
							OnHitBuffs: []uint32{slBurns[0], slBuffSlow},
						}},
					}
				},
			})
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: slSkillSpace, CooldownMS: 30000}},
			Buffs:     buffs,
			Delayed:   delayed,
		}

	case 10:
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 408, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		jumpSpeed := int16(math.Max(1, math.Round(dist*2)))

		return ActionResult{
			Skills: []SkillEvent{{
				Template: slSkillR,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: slSkillR, CooldownMS: 8000}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: slBuffRWind, Stacks: 1, DurationMS: 400}},
			Delayed: []DelayedAction{
				{
					DelayMS: 50,
					Run: func() ActionResult {
						s.mu.Lock()
						defer s.mu.Unlock()
						if s.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							ImmuneMS: 500,
							Moves: []MoveEvent{{
								TargetID: 0,
								DestX:    lx,
								DestY:    ly,
								Speed:    jumpSpeed,
								MoveType: 4,
							}},
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: slBuffRJump, Stacks: 1, DurationMS: 500}},
							Objects: []ObjectEvent{
								{Template: slObjRTake, PosX: startX, PosY: startY, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 100},
								{Template: slObjRLand, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 400},
							},
							AreaHits: []AreaHitEvent{{
								Shape:        "circle",
								Template:     slSkillR,
								StartX:       startX,
								StartY:       startY,
								DestX:        startX,
								DestY:        startY,
								Radius:       144,
								School:       "energy",
								DamageMult:   1.39,
								OnHitBuffs:   []uint32{slBurns[0], slBuffSlow},
								PushTargets:  true,
								PushDestX:    lx,
								PushDestY:    ly,
								PushSpeed:    720,
								PushMoveType: 1,
							}},
						}
					},
				},
				{
					DelayMS: 550,
					Run: func() ActionResult {
						s.mu.Lock()
						defer s.mu.Unlock()
						if s.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							Objects: []ObjectEvent{{
								Template:        slObjRExpl,
								PosX:            lx,
								PosY:            ly,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								DestroyOnExpire: true,
								LifeMS:          500,
							}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   slSkillR,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     144,
								School:     "energy",
								DamageMult: 1.68,
								OnHitBuffs: []uint32{slBurns[0], slBuffSlow},
							}},
						}
					},
				},
			},
		}
	}

	return ActionResult{}
}

func (s *StarLordBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case slBasicAttack:
		res := s.applyBurnLocked(ctx, targetID, now)
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: slBuffAtkSpd,
			Stacks:     1,
			DurationMS: 2000,
		})
		return res

	case slSkillE:
		res := s.applyBurnLocked(ctx, targetID, now)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   slSkillE,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     144,
			School:     "energy",
			DamageMult: 1.93,
			OnHitBuffs: []uint32{slBurns[0], slBuffSlow},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					CooldownPcts: []CooldownPctEvent{
						{SlotNo: 1, SkillID: slSkillE, Factor: 0.8},
						{SlotNo: 2, SkillID: slSkillSpace, Factor: 0.9},
						{SlotNo: 10, SkillID: slSkillR, Factor: 0.85},
					},
				}
			},
		})
		return res
	}
	return ActionResult{}
}

func (s *StarLordBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if time.Now().UnixMilli() <= s.sweepEndMS {
		return ActionResult{
			HealSelfMaxPct: 0.10,
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: slBuffSpKill,
				Stacks:     1,
				DurationMS: 1000,
			}},
		}
	}
	return ActionResult{}
}
