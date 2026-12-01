package game

import (
	"math"
	"sync"
	"time"
)

const (
	dsTankID uint32 = 10000083

	dsBasicNormal    uint32 = 357100
	dsBasicEmpowered uint32 = 357411

	dsPassive1     uint32 = 357101
	dsPassive2     uint32 = 357102
	dsPassive3     uint32 = 357103
	dsBuffShield   uint32 = 357111
	dsBuffReveal   uint32 = 357121
	dsBuffShSlow   uint32 = 357132
	dsBuffShSelf   uint32 = 357133
	dsBuffRevealed uint32 = 357141

	dsSkillE        uint32 = 357201
	dsSkillE2       uint32 = 357211
	dsSkillEPulse   uint32 = 357221
	dsBuffEAreaDeb  uint32 = 357204
	dsBuffE2Ready   uint32 = 357205
	dsBuffEPulseAmp uint32 = 357312

	dsSkillSpace    uint32 = 357301
	dsObjSpField    uint32 = 357305
	dsBuffSpHit1    uint32 = 357303
	dsBuffSpSlow    uint32 = 357304
	dsBuffSpField   uint32 = 357306
	dsBuffSpEntered uint32 = 357311
	dsBuffSpSilence uint32 = 357322
	dsBuffSpSelf    uint32 = 357323

	dsSkillR       uint32 = 357401
	dsBuffRExile   uint32 = 357402
	dsBuffRSlow    uint32 = 357403
	dsBuffRMark    uint32 = 357404
	dsObjRExile    uint32 = 357405
	dsBuffREmpower uint32 = 357406
)

func init() {
	RegisterTankBehavior(dsTankID, func() ActorBehavior {
		return &StrangeBehavior{}
	})
}

// StrangeBehavior implements Doctor Strange (10000083) matching strange_actions.py.
type StrangeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	shadowActive   bool
	shadowX        int16
	shadowY        int16
	shadowBeginMS  int64
	shadowEndMS    int64
	shieldGen      uint64
	shieldUntilMS  int64
	empoweredEndMS int64

	fieldActive  bool
	fieldX       int16
	fieldY       int16
	fieldEndMS   int64
	fieldEntered bool
	fieldTickMS  int64

	rMarks map[uint32]int64
}

func (s *StrangeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.shadowActive = false
	s.shadowBeginMS = 0
	s.shadowEndMS = 0
	s.shieldGen = 0
	s.shieldUntilMS = 0
	s.empoweredEndMS = 0
	s.fieldActive = false
	s.fieldEntered = false
	s.rMarks = make(map[uint32]int64)
}

func (s *StrangeBehavior) shieldBurstArea(ctx *ActorContext) AreaHitEvent {
	return AreaHitEvent{
		Shape:      "circle",
		Template:   dsBuffShield,
		StartX:     ctx.PosX,
		StartY:     ctx.PosY,
		DestX:      ctx.PosX,
		DestY:      ctx.PosY,
		Radius:     144,
		School:     "true",
		DamageMult: 0.25,
		OnHitBuffs: []uint32{dsBuffShSlow},
	}
}

func (s *StrangeBehavior) grantShieldLocked(ctx *ActorContext, now int64) ActionResult {
	var res ActionResult
	if s.shieldUntilMS > now {
		res.AreaHits = append(res.AreaHits, s.shieldBurstArea(ctx))
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: dsBuffShSelf,
			Stacks:     1,
			DurationMS: 500,
		})
	}
	s.shieldGen++
	gen := s.shieldGen
	epoch := s.epoch
	s.shieldUntilMS = now + 2000

	res.Shields = []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.10}}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   ctx.ActorID,
		TemplateID: dsBuffShield,
		Stacks:     1,
		DurationMS: 2000,
	})
	res.Delayed = []DelayedAction{{
		DelayMS: 2000,
		Run: func() ActionResult {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.epoch != epoch || s.shieldGen != gen {
				return ActionResult{}
			}
			s.shieldUntilMS = 0
			return ActionResult{
				AreaHits: []AreaHitEvent{s.shieldBurstArea(ctx)},
				Buffs: []BuffEvent{{
					TargetID:   ctx.ActorID,
					TemplateID: dsBuffShSelf,
					Stacks:     1,
					DurationMS: 500,
				}},
			}
		},
	}}
	return res
}

func dsRevealAction(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: dsBuffReveal,
			Stacks:     1,
			DurationMS: 2000,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   dsBuffReveal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     360,
			DamageMult: 0,
			OnHitBuffs: []uint32{dsBuffRevealed},
		}},
	}
}

func dsMergeResult(dst *ActionResult, src ActionResult) {
	dst.Fires = append(dst.Fires, src.Fires...)
	dst.AreaHits = append(dst.AreaHits, src.AreaHits...)
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Moves = append(dst.Moves, src.Moves...)
	dst.Cooldowns = append(dst.Cooldowns, src.Cooldowns...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.SlotSwaps = append(dst.SlotSwaps, src.SlotSwaps...)
	dst.Objects = append(dst.Objects, src.Objects...)
	dst.Delayed = append(dst.Delayed, src.Delayed...)
	dst.Shields = append(dst.Shields, src.Shields...)
}

func (s *StrangeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		if s.empoweredEndMS > now {
			s.empoweredEndMS = 0
			return ActionResult{
				Fires: []FireEvent{{
					Template:   dsBasicEmpowered,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      700,
					DamageMult: 1.0,
					School:     "energy",
					Basic:      true,
				}},
				Buffs: []BuffEvent{{
					Remove:     true,
					TargetID:   ctx.ActorID,
					TemplateID: dsBuffREmpower,
				}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:     0,
					SkillID:    dsBasicNormal,
					CooldownMS: 0,
				}},
			}
		}
		return ActionResult{
			Fires: []FireEvent{{
				Template:   dsBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		// E2: return to shadow position
		if s.shadowActive && now < s.shadowEndMS && now >= s.shadowBeginMS+1000 {
			sx, sy := s.shadowX, s.shadowY
			s.shadowActive = false
			res := ActionResult{
				BypassCooldown: true,
				Skills: []SkillEvent{{
					Template: dsSkillE2,
					TargetID: targetID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    sx,
					DestY:    sy,
				}},
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    sx,
					DestY:    sy,
					Speed:    0,
					MoveType: 5,
				}},
				Buffs: []BuffEvent{{
					Remove:     true,
					TargetID:   ctx.ActorID,
					TemplateID: dsBuffE2Ready,
				}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:     1,
					SkillID:    dsSkillE,
					CooldownMS: 0,
				}},
			}
			dsMergeResult(&res, dsRevealAction(ctx))
			return res
		}

		// E1: 50ms windup -> spawn shadow at origin, blink <= 600px, burst 144px + 4 pulses
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 600, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		delayed := []DelayedAction{{
			DelayMS: 50,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != epoch {
					return ActionResult{}
				}
				nowCast := time.Now().UnixMilli()
				s.shadowActive = true
				s.shadowX = startX
				s.shadowY = startY
				s.shadowBeginMS = nowCast
				s.shadowEndMS = nowCast + 5000

				res := ActionResult{
					Skills: []SkillEvent{{
						Template: dsSkillE,
						StartX:   startX,
						StartY:   startY,
						DestX:    lx,
						DestY:    ly,
					}},
					Moves: []MoveEvent{{
						TargetID: 0,
						DestX:    lx,
						DestY:    ly,
						Speed:    0,
						MoveType: 5,
					}},
					AreaHits: []AreaHitEvent{
						{
							Shape:      "circle",
							Template:   dsSkillE,
							StartX:     lx,
							StartY:     ly,
							DestX:      lx,
							DestY:      ly,
							Radius:     144,
							School:     "energy",
							DamageMult: 1.63,
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								s.mu.Lock()
								defer s.mu.Unlock()
								return s.grantShieldLocked(ctx, time.Now().UnixMilli())
							},
						},
						{
							Shape:      "circle",
							Template:   dsBuffEAreaDeb,
							StartX:     lx,
							StartY:     ly,
							DestX:      lx,
							DestY:      ly,
							Radius:     96,
							DamageMult: 0,
							OnHitBuffs: []uint32{dsBuffEAreaDeb},
						},
					},
					Buffs: []BuffEvent{{
						TargetID:   ctx.ActorID,
						TemplateID: dsBuffE2Ready,
						Stacks:     1,
						DurationMS: 5000,
					}},
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:     1,
						SkillID:    dsSkillE2,
						CooldownMS: 1000,
					}},
				}
				dsMergeResult(&res, dsRevealAction(ctx))
				return res
			},
		}}

		// 4 orbital pulses at 750, 1500, 2250, 3000ms after cast
		for tick := 1; tick <= 4; tick++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 50 + 750*tick,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: dsSkillEPulse,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    ctx.PosX,
							DestY:    ctx.PosY,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:         "circle",
							Template:      dsSkillEPulse,
							StartX:        ctx.PosX,
							StartY:        ctx.PosY,
							DestX:         ctx.PosX,
							DestY:         ctx.PosY,
							Radius:        144,
							School:        "energy",
							DamageMult:    0.5,
							MarkBuff:      dsBuffEPulseAmp,
							MarkBonusMult: 2.0,
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								s.mu.Lock()
								defer s.mu.Unlock()
								return s.grantShieldLocked(ctx, time.Now().UnixMilli())
							},
						}},
					}
				},
			})
		}

		// Restore slot 1 if shadow expires after 5000ms
		delayed = append(delayed, DelayedAction{
			DelayMS: 5050,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != epoch || !s.shadowActive {
					return ActionResult{}
				}
				s.shadowActive = false
				return ActionResult{
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:     1,
						SkillID:    dsSkillE,
						CooldownMS: 0,
					}},
				}
			},
		})

		return ActionResult{
			Skills: []SkillEvent{{
				Template: dsSkillE,
				TargetID: targetID,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    dsSkillE,
				CooldownMS: 8000,
			}},
			Delayed: delayed,
		}

	case 2:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    dsSkillSpace,
				CooldownMS: 20000,
			}},
			Objects: []ObjectEvent{{
				Template: dsSkillSpace,
				PosX:     px,
				PosY:     py,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   1000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch {
						return ActionResult{}
					}
					nowOpen := time.Now().UnixMilli()
					s.fieldActive = true
					s.fieldX = px
					s.fieldY = py
					s.fieldEndMS = nowOpen + 4000
					s.fieldEntered = false
					s.fieldTickMS = nowOpen

					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   dsSkillSpace,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     144,
							School:     "energy",
							DamageMult: 2.03,
							OnHitBuffs: []uint32{dsBuffSpHit1, dsBuffSpSlow},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								s.mu.Lock()
								defer s.mu.Unlock()
								return s.grantShieldLocked(ctx, time.Now().UnixMilli())
							},
						}},
						Objects: []ObjectEvent{{
							Template: dsObjSpField,
							PosX:     px,
							PosY:     py,
							Camp:     ctx.Camp,
							OwnerID:  ctx.ActorID,
							LifeMS:   4000,
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: dsBuffSpField,
							Stacks:     1,
							DurationMS: 4000,
						}},
					}
				},
			}},
		}
		dsMergeResult(&res, dsRevealAction(ctx))
		return res

	case 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    dsSkillR,
				CooldownMS: 6000,
			}},
			Fires: []FireEvent{{
				Template:     dsSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        700,
				DamageMult:   1.44,
				School:       "energy",
				ThroughWalls: true,
			}},
		}
		dsMergeResult(&res, dsRevealAction(ctx))
		return res
	}

	return ActionResult{}
}

func (s *StrangeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch

	switch template {
	case dsSkillR:
		s.empoweredEndMS = now + 3000
		if s.rMarks == nil {
			s.rMarks = make(map[uint32]int64)
		}
		s.rMarks[targetID] = now + 3000

		res := s.grantShieldLocked(ctx, now)
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: dsBuffRExile, Stacks: 1, DurationMS: 1000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: dsBuffREmpower, Stacks: 1, DurationMS: 3000},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:     0,
			SkillID:    dsBasicEmpowered,
			CooldownMS: 0,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 1000,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != epoch {
					return ActionResult{}
				}
				rem := uint32(2000)
				if end, ok := s.rMarks[targetID]; ok && end > time.Now().UnixMilli() {
					rem = uint32(end - time.Now().UnixMilli())
				}
				return ActionResult{
					Buffs: []BuffEvent{
						{TargetID: targetID, TemplateID: dsBuffRSlow, Stacks: 1, DurationMS: 2000},
						{TargetID: targetID, TemplateID: dsBuffRMark, Stacks: 1, DurationMS: rem},
					},
				}
			},
		})
		return res

	case dsBasicEmpowered:
		if end, ok := s.rMarks[targetID]; ok && end > now {
			delete(s.rMarks, targetID)
			return ActionResult{
				AreaHits: []AreaHitEvent{{
					Shape:      "circle",
					Template:   dsBasicEmpowered,
					TargetID:   targetID,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      ctx.PosX,
					DestY:      ctx.PosY,
					Radius:     1000,
					School:     "energy",
					DamageMult: 1.0,
					Basic:      true,
					Lifesteal:  1.5,
				}},
				Buffs: []BuffEvent{{
					Remove:     true,
					TargetID:   targetID,
					TemplateID: dsBuffRMark,
				}},
			}
		}
	}
	return ActionResult{}
}

func (s *StrangeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.fieldActive {
		return ActionResult{}
	}
	if nowMs >= s.fieldEndMS {
		s.fieldActive = false
		return ActionResult{}
	}
	if nowMs-s.fieldTickMS < 100 {
		return ActionResult{}
	}
	s.fieldTickMS = nowMs

	res := ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   dsBuffEPulseAmp,
			StartX:     s.fieldX,
			StartY:     s.fieldY,
			DestX:      s.fieldX,
			DestY:      s.fieldY,
			Radius:     144,
			DamageMult: 0,
			OnHitBuffs: []uint32{dsBuffEPulseAmp},
		}},
	}

	if !s.fieldEntered {
		dx := float64(ctx.PosX - s.fieldX)
		dy := float64(ctx.PosY - s.fieldY)
		if math.Hypot(dx, dy) <= 144 {
			s.fieldEntered = true
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: dsBuffSpEntered, Stacks: 1, DurationMS: 4000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: dsBuffSpSelf, Stacks: 1, DurationMS: 500},
			)
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   dsObjSpField,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     144,
				School:     "energy",
				DamageMult: 1.67,
				OnHitBuffs: []uint32{dsBuffSpSilence},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					s.mu.Lock()
					defer s.mu.Unlock()
					return s.grantShieldLocked(ctx, time.Now().UnixMilli())
				},
			})
		}
	}
	return res
}
