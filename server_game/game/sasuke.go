package game

import (
	"math"
	"sync"
	"time"
)

const (
	ssTankID uint32 = 10000093

	ssBasicNormal uint32 = 368100
	ssBasicForm   uint32 = 368310
	ssBuffDotNorm uint32 = 368102
	ssBuffSprNorm uint32 = 368103
	ssBuffDotForm uint32 = 368311
	ssBuffSprForm uint32 = 368312

	ssSkillE      uint32 = 368201
	ssBuffEHit    uint32 = 368203
	ssBuffEStun   uint32 = 368204
	ssSkillSpace  uint32 = 368301
	ssBuffSpRed   uint32 = 368302
	ssBuffSpRdy2  uint32 = 368304
	ssBuffSpMark  uint32 = 368305
	ssBuffSpSlow  uint32 = 368306
	ssSkillSp2    uint32 = 368320
	ssObjSp2Art1  uint32 = 368321
	ssObjSp2Art2  uint32 = 368322
	ssObjSp2Warn  uint32 = 368323

	ssSkillR       uint32 = 368401
	ssBuffRInvis   uint32 = 368403
	ssBuffR2Ready  uint32 = 368404
	ssBuffRCounter uint32 = 368405
	ssBuffRSlowImm uint32 = 368406
	ssSkillR2      uint32 = 368410
	ssBuffR2Lift   uint32 = 368412
	ssBuffR2Speed  uint32 = 368413
	ssBuffR2Ward   uint32 = 368414
	ssBuffR2Mark   uint32 = 368415
)

func init() {
	RegisterTankBehavior(ssTankID, func() ActorBehavior {
		return &SasukeBehavior{}
	})
}

// SasukeBehavior implements Sasuke (10000093) matching sasuke_actions.py.
type SasukeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	lastEnergyMS   int64
	formUntilMS    int64
	sp2UntilMS     int64
	subUntilMS     int64
	counterTarget  uint32
	counterUntilMS int64
}

func (s *SasukeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.lastEnergyMS = time.Now().UnixMilli()
	s.formUntilMS = 0
	s.sp2UntilMS = 0
	s.subUntilMS = 0
	s.counterTarget = 0
	s.counterUntilMS = 0
}

func (s *SasukeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastEnergyMS == 0 {
		s.lastEnergyMS = nowMs
		return ActionResult{}
	}
	if nowMs-s.lastEnergyMS >= 1000 {
		s.lastEnergyMS = nowMs
		return ActionResult{MPGain: 2}
	}
	return ActionResult{}
}

func (s *SasukeBehavior) igniteResult(ctx *ActorContext, targetID uint32, form bool, epoch uint64) ActionResult {
	dotTpl, sprTpl := ssBuffDotNorm, ssBuffSprNorm
	if form {
		dotTpl, sprTpl = ssBuffDotForm, ssBuffSprForm
	}
	dotArea := AreaHitEvent{
		Shape:      "circle",
		Template:   dotTpl,
		TargetID:   targetID,
		StartX:     ctx.PosX,
		StartY:     ctx.PosY,
		DestX:      ctx.PosX,
		DestY:      ctx.PosY,
		Radius:     2000,
		School:     "energy",
		DamageMult: 0.75,
	}
	delayed := make([]DelayedAction, 0, 3)
	for i := 1; i <= 3; i++ {
		delayed = append(delayed, DelayedAction{
			DelayMS: 1000 * i,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != epoch {
					return ActionResult{}
				}
				return ActionResult{AreaHits: []AreaHitEvent{dotArea}}
			},
		})
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: dotTpl, Stacks: 1, DurationMS: 4000},
			{TargetID: targetID, TemplateID: sprTpl, Stacks: 1, DurationMS: 4000},
		},
		AreaHits: []AreaHitEvent{dotArea},
		Delayed:  delayed,
	}
}

func (s *SasukeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch
	inForm := s.formUntilMS > now

	switch slotNo {
	case 0:
		skill := ssBasicNormal
		speed := int16(700)
		if inForm {
			skill = ssBasicForm
			speed = 600
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   skill,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      speed,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 432, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		durMS := int(math.Max(50, math.Round(dist/960.0*1000.0)))

		return ActionResult{
			Skills: []SkillEvent{{
				Template: ssSkillE,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
				Ready:    100,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: ssSkillE, CooldownMS: 6000}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Skills: []SkillEvent{{Template: ssSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
						Moves:  []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 3}},
						Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: ssSkillE, Stacks: 1, DurationMS: uint32(durMS)}},
						AreaHits: []AreaHitEvent{{
							Shape:      "rect",
							Template:   ssSkillE,
							StartX:     startX,
							StartY:     startY,
							DestX:      lx,
							DestY:      ly,
							Radius:     432,
							HalfWidth:  48,
							School:     "energy",
							DamageMult: 2.06,
							OnHitBuffs: []uint32{ssBuffEHit, ssBuffDotNorm, ssBuffSprNorm},
							ConditionalBuffs: []BuffEvent{{
								TemplateID:  ssBuffEStun,
								Stacks:      1,
								DurationMS:  1000,
								RequireBuff: ssBuffSpMark,
							}},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								return ActionResult{
									MPGain:         int32(20 * hitCount),
									HealSelfMaxPct: 0.10 * float64(hitCount),
								}
							},
						}},
					}
				},
			}},
		}

	case 2:
		if s.sp2UntilMS > now {
			s.sp2UntilMS = 0
			px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
			return ActionResult{
				BypassCooldown: true,
				Skills: []SkillEvent{{
					Template: ssSkillSp2,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    px,
					DestY:    py,
					Ready:    50,
				}},
				Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ssBuffSpRdy2}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:     2,
					SkillID:    ssSkillSpace,
					CooldownMS: 0,
				}},
				Delayed: []DelayedAction{
					{
						DelayMS: 50,
						Run: func() ActionResult {
							return ActionResult{
								Objects: []ObjectEvent{
									{Template: ssSkillSp2, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 500},
									{Template: ssObjSp2Warn, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 800},
								},
							}
						},
					},
					{
						DelayMS: 550,
						Run: func() ActionResult {
							return ActionResult{
								Objects: []ObjectEvent{
									{Template: ssObjSp2Art1, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 1000},
									{Template: ssObjSp2Art2, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 300},
								},
							}
						},
					},
					{
						DelayMS: 850,
						Run: func() ActionResult {
							return ActionResult{
								AreaHits: []AreaHitEvent{{
									Shape:      "circle",
									Template:   ssSkillSp2,
									StartX:     px,
									StartY:     py,
									DestX:      px,
									DestY:      py,
									Radius:     192,
									School:     "energy",
									DamageMult: 3.87,
									OnHitBuffs: []uint32{ssBuffDotNorm, ssBuffSprNorm},
								}},
							}
						},
					},
				},
			}
		}

		s.formUntilMS = now + 8000
		s.sp2UntilMS = now + 8000
		return ActionResult{
			Skills: []SkillEvent{{
				Template: ssSkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: ssSkillSpace, CooldownMS: 20000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: ssSkillSpace, Stacks: 1, DurationMS: 8000},
				{TargetID: ctx.ActorID, TemplateID: ssBuffSpRed, Stacks: 1, DurationMS: 8000},
				{TargetID: ctx.ActorID, TemplateID: ssBuffSpRdy2, Stacks: 1, DurationMS: 8000},
			},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: ssBasicForm, CooldownMS: 0},
				{SlotNo: 2, SkillID: ssSkillSp2, CooldownMS: 0},
			},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   ssSkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     192,
				School:     "energy",
				DamageMult: 2.46,
				OnHitBuffs: []uint32{ssBuffSpMark, ssBuffSpSlow, ssBuffDotNorm, ssBuffSprNorm},
			}},
			Delayed: []DelayedAction{{
				DelayMS: 8000,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch || time.Now().UnixMilli() < s.formUntilMS {
						return ActionResult{}
					}
					return ActionResult{
						SlotSwaps: []SlotSwapEvent{
							{SlotNo: 0, SkillID: ssBasicNormal, CooldownMS: 0},
							{SlotNo: 2, SkillID: ssSkillSpace, CooldownMS: 0},
						},
					}
				},
			}},
		}

	case 10:
		if s.counterUntilMS > now && s.counterTarget != 0 {
			cTarget := s.counterTarget
			s.counterUntilMS = 0
			s.counterTarget = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			return ActionResult{
				BypassCooldown: true,
				Skills: []SkillEvent{{
					Template: ssSkillR2,
					TargetID: cTarget,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
					Ready:    50,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: ssBuffRInvis},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: ssBuffR2Ready},
				},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:     10,
					SkillID:    ssSkillR,
					CooldownMS: 0,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					Run: func() ActionResult {
						return ActionResult{
							MPGain: 30,
							Moves:  []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   ssSkillR2,
								TargetID:   cTarget,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     1200,
								School:     "energy",
								DamageMult: 2.0,
								OnHitBuffs: []uint32{ssBuffR2Lift, ssBuffR2Mark, ssBuffDotNorm, ssBuffSprNorm},
							}},
							Buffs: []BuffEvent{
								{TargetID: ctx.ActorID, TemplateID: ssBuffR2Speed, Stacks: 1, DurationMS: 3000},
							},
						}
					},
				}},
			}
		}

		s.subUntilMS = now + 4000
		return ActionResult{
			Skills: []SkillEvent{{
				Template: ssSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: ssSkillR, CooldownMS: 8000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: ssSkillR, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: ssBuffRSlowImm, Stacks: 1, DurationMS: 4000},
			},
		}
	}

	return ActionResult{}
}

func (s *SasukeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != ssBasicForm {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.igniteResult(ctx, targetID, true, s.epoch)
}

func (s *SasukeBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if isSkill || damage <= 0 || attackerID == 0 || attackerID == ctx.ActorID {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if s.subUntilMS <= now {
		return ActionResult{}
	}
	s.subUntilMS = 0
	s.counterTarget = attackerID
	s.counterUntilMS = now + 3000
	epoch := s.epoch

	return ActionResult{
		CooldownPcts: []CooldownPctEvent{{SlotNo: 1, SkillID: ssSkillE, Factor: 0.25}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:     10,
			SkillID:    ssSkillR2,
			CooldownMS: 0,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: ssSkillR},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: ssBuffRSlowImm},
			{TargetID: ctx.ActorID, TemplateID: ssBuffRInvis, Stacks: 1, DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: ssBuffR2Ready, Stacks: 1, DurationMS: 3000},
			{TargetID: attackerID, TemplateID: ssBuffRCounter, Stacks: 1, DurationMS: 3000},
		},
		Delayed: []DelayedAction{{
			DelayMS: 3000,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != epoch {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{{
						TargetID:   ctx.ActorID,
						TemplateID: ssBuffR2Ward,
						Stacks:     3,
						DurationMS: 3000,
					}},
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:     10,
						SkillID:    ssSkillR,
						CooldownMS: 0,
					}},
				}
			},
		}},
	}
}
