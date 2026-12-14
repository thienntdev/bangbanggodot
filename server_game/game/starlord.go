package game

import (
	"math"
	"sync"
	"time"
)

const (
	slTankID uint32 = 10000089

	slBasicAttack uint32 = 364100
	slBuffPassive uint32 = 364101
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

	epoch        uint64
	marks        map[uint32]*slBurnMark
	sweepEndMS   int64
	readyUntilMS int64
	jumpUntilMS  int64
}

func (s *StarLordBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.marks = make(map[uint32]*slBurnMark)
	s.sweepEndMS = 0
	s.readyUntilMS = 0
	s.jumpUntilMS = 0
}

func (s *StarLordBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: slBuffPassive,
			Stacks:     1,
		}},
	}
}

func (s *StarLordBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (s.readyUntilMS > 0 && nowMS < s.readyUntilMS) || (s.jumpUntilMS > 0 && nowMS < s.jumpUntilMS)
}

func (s *StarLordBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.readyUntilMS == 0 {
		return ActionResult{}
	}
	s.readyUntilMS = 0
	s.epoch++
	return ActionResult{
		Buffs:      []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: slBuffRWind}},
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: slSkillR}},
	}
}

func (s *StarLordBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.sweepEndMS = 0
	var res ActionResult
	if s.readyUntilMS > 0 {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: slSkillR})
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: slBuffRWind})
		s.readyUntilMS = 0
	}
	if s.jumpUntilMS > 0 {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: slBuffRJump})
		s.jumpUntilMS = 0
	}
	for _, bid := range slSpaceBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
	}
	res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: slBuffSpRev})
	return res
}

func (s *StarLordBehavior) applyBurnLocked(ctx *ActorContext, targetID uint32, tx, ty int16, hasBuffFrom func(uint32, uint32, uint32) bool, now int64) ActionResult {
	if s.marks == nil {
		s.marks = make(map[uint32]*slBurnMark)
	}
	old := s.marks[targetID]
	var stacks uint8
	var nextStackMS int64
	if old != nil && now < old.endMS && (hasBuffFrom == nil || hasBuffFrom(targetID, slBurns[old.stacks-1], ctx.ActorID)) {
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
		BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: tpl, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: slBuffSlow, Stacks: stacks, DurationMS: 2000},
	)

	makeBurnArea := func(ax, ay int16) AreaHitEvent {
		return AreaHitEvent{
			Shape:       "circle",
			Template:    tpl,
			TargetID:    targetID,
			StartX:      ax,
			StartY:      ay,
			DestX:       ax,
			DestY:       ay,
			Radius:      120,
			ExactCenter: true,
			Periodic:    true,
			School:      "energy",
			DamageMult:  0.1 * float64(stacks),
		}
	}
	epoch := s.epoch

	return ActionResult{
		Buffs:    buffs,
		AreaHits: []AreaHitEvent{makeBurnArea(tx, ty)},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			RunEx: func(live *DelayedContext) ActionResult {
				s.mu.Lock()
				stale := s.epoch != epoch || s.marks[targetID] != mark
				s.mu.Unlock()
				if stale {
					return ActionResult{}
				}
				if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
					return ActionResult{}
				}
				if live != nil && live.HasBuffFrom != nil && !live.HasBuffFrom(targetID, tpl, ctx.ActorID) {
					return ActionResult{}
				}
				lx, ly := tx, ty
				if live != nil {
					for _, a := range live.Actors {
						if a.ID == targetID {
							lx, ly = a.X, a.Y
							break
						}
					}
				}
				return ActionResult{AreaHits: []AreaHitEvent{makeBurnArea(lx, ly)}}
			},
		}},
	}
}

func (s *StarLordBehavior) applyBurnForTargetsLocked(ctx *ActorContext, hitTargets []uint32, fallbackX, fallbackY int16, actors []ActorPosSnapshot, hasBuffFrom func(uint32, uint32, uint32) bool, now int64) ActionResult {
	var out ActionResult
	for _, tid := range hitTargets {
		tx, ty := fallbackX, fallbackY
		for _, a := range actors {
			if a.ID == tid {
				tx, ty = a.X, a.Y
				break
			}
		}
		r := s.applyBurnLocked(ctx, tid, tx, ty, hasBuffFrom, now)
		out.Buffs = append(out.Buffs, r.Buffs...)
		out.AreaHits = append(out.AreaHits, r.AreaHits...)
		out.Delayed = append(out.Delayed, r.Delayed...)
	}
	return out
}

func (s *StarLordBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch
	if (s.readyUntilMS > 0 && now < s.readyUntilMS) || (s.jumpUntilMS > 0 && now < s.jumpUntilMS) || (s.sweepEndMS > 0 && now < s.sweepEndMS) {
		return ActionResult{}
	}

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
				Speed:      1243,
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
				Template:         slSkillE,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            1091,
				SkipDirectDamage: true,
				DamageMult:       0,
				School:           "energy",
			}},
		}

	case 2:
		s.sweepEndMS = now + 3000
		buffs := make([]BuffEvent, 0, len(slSpaceBuffs)+1)
		for _, bid := range slSpaceBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
		}
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: slBuffSpRev, Stacks: 1, DurationMS: 4000})

		delayed := make([]DelayedAction, 0, 12)
		for i := 1; i <= 12; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 250 * i,
				RunEx: func(live *DelayedContext) ActionResult {
					s.mu.Lock()
					stale := s.epoch != epoch
					s.mu.Unlock()
					if stale {
						return ActionResult{}
					}
					cx, cy := ctx.PosX, ctx.PosY
					var hbf func(uint32, uint32, uint32) bool
					var actors []ActorPosSnapshot
					if live != nil {
						cx, cy = live.PosX, live.PosY
						hbf = live.HasBuffFrom
						actors = live.Actors
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: slSkillSweep,
							TargetID: ctx.ActorID,
							StartX:   cx,
							StartY:   cy,
							DestX:    cx,
							DestY:    cy,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:                    "circle",
							Template:                 slSkillSweep,
							StartX:                   cx,
							StartY:                   cy,
							DestX:                    cx,
							DestY:                    cy,
							Radius:                   288,
							ExactCenter:              true,
							School:                   "energy",
							DamageMult:               1.0,
							RequireHPLossForCallback: true,
							OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
								if len(hitTargets) == 0 {
									return ActionResult{}
								}
								s.mu.Lock()
								defer s.mu.Unlock()
								return s.applyBurnForTargetsLocked(ctx, hitTargets, cx, cy, actors, hbf, time.Now().UnixMilli())
							},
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
		s.readyUntilMS = now + 50
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 408, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			Moves: []MoveEvent{{DestX: startX, DestY: startY, MoveType: 5}},
			Skills: []SkillEvent{{
				Template: slSkillR,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: slSkillR, CooldownMS: 8000}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: slBuffRWind, Stacks: 1, DurationMS: 400}},
			Delayed: []DelayedAction{
				{
					DelayMS: 50,
					RunEx: func(live *DelayedContext) ActionResult {
						s.mu.Lock()
						if s.epoch != epoch {
							s.mu.Unlock()
							return ActionResult{}
						}
						s.readyUntilMS = 0
						if live != nil && live.Controlled {
							s.mu.Unlock()
							return ActionResult{
								Buffs:      []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: slBuffRWind}},
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: slSkillR}},
							}
						}
						curX, curY := startX, startY
						var hbf func(uint32, uint32, uint32) bool
						var actors []ActorPosSnapshot
						if live != nil {
							curX, curY = live.PosX, live.PosY
							hbf = live.HasBuffFrom
							actors = live.Actors
						}
						landX, landY := ClearTankLanding(ctx.Walls, curX, curY, tx, ty, ctx.Bounds)
						dist := math.Hypot(float64(landX-curX), float64(landY-curY))
						jumpSpeed := int16(math.Max(1, math.Round(dist*2)))
						s.jumpUntilMS = time.Now().UnixMilli() + 500
						s.mu.Unlock()

						return ActionResult{
							ImmuneMS: 500,
							Moves: []MoveEvent{{
								TargetID: 0,
								DestX:    landX,
								DestY:    landY,
								Speed:    jumpSpeed,
								MoveType: 4,
							}},
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: slBuffRJump, Stacks: 1, DurationMS: 500}},
							Objects: []ObjectEvent{
								{Template: slObjRTake, PosX: curX, PosY: curY, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 100},
								{Template: slObjRLand, PosX: landX, PosY: landY, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 400},
							},
							AreaHits: []AreaHitEvent{{
								Shape:                    "circle",
								Template:                 slSkillR,
								StartX:                   curX,
								StartY:                   curY,
								DestX:                    curX,
								DestY:                    curY,
								Radius:                   144,
								ExactCenter:              true,
								School:                   "energy",
								DamageMult:               1.39,
								RequireHPLossForCallback: true,
								PushTargets:              true,
								PushDist:                 144,
								PushSpeed:                720,
								PushMoveType:             1,
								OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
									if len(hitTargets) == 0 {
										return ActionResult{}
									}
									s.mu.Lock()
									defer s.mu.Unlock()
									return s.applyBurnForTargetsLocked(ctx, hitTargets, curX, curY, actors, hbf, time.Now().UnixMilli())
								},
							}},
						}
					},
				},
				{
					DelayMS: 550,
					RunEx: func(live *DelayedContext) ActionResult {
						s.mu.Lock()
						if s.epoch != epoch {
							s.mu.Unlock()
							return ActionResult{}
						}
						s.jumpUntilMS = 0
						s.mu.Unlock()

						landX, landY := lx, ly
						var hbf func(uint32, uint32, uint32) bool
						var actors []ActorPosSnapshot
						if live != nil {
							landX, landY = live.PosX, live.PosY
							hbf = live.HasBuffFrom
							actors = live.Actors
						}
						return ActionResult{
							Objects: []ObjectEvent{{
								Template:        slObjRExpl,
								PosX:            landX,
								PosY:            landY,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								DestroyOnExpire: true,
								LifeMS:          500,
							}},
							AreaHits: []AreaHitEvent{{
								Shape:                    "circle",
								Template:                 slSkillR,
								StartX:                   landX,
								StartY:                   landY,
								DestX:                    landX,
								DestY:                    landY,
								Radius:                   144,
								ExactCenter:              true,
								School:                   "energy",
								DamageMult:               1.68,
								RequireHPLossForCallback: true,
								OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
									if len(hitTargets) == 0 {
										return ActionResult{}
									}
									s.mu.Lock()
									defer s.mu.Unlock()
									return s.applyBurnForTargetsLocked(ctx, hitTargets, landX, landY, actors, hbf, time.Now().UnixMilli())
								},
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
	tx, ty := ctx.HitX, ctx.HitY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.TargetX, ctx.TargetY
	}
	switch template {
	case slBasicAttack:
		var res ActionResult
		if !ctx.ShieldBlocked && targetID != 0 {
			res = s.applyBurnLocked(ctx, targetID, tx, ty, ctx.HasBuffFrom, now)
		}
		if !ctx.AttackerDead {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				CasterID:   ctx.ActorID,
				TemplateID: slBuffAtkSpd,
				Stacks:     0,
				DurationMS: 2000,
			})
		}
		return res

	case slSkillE:
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:                    "circle",
				Template:                 slSkillE,
				StartX:                   tx,
				StartY:                   ty,
				DestX:                    tx,
				DestY:                    ty,
				Radius:                   144,
				ExactCenter:              true,
				School:                   "energy",
				DamageMult:               1.93,
				RequireHPLossForCallback: true,
				OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
					if len(hitTargets) == 0 {
						return ActionResult{}
					}
					s.mu.Lock()
					defer s.mu.Unlock()
					return s.applyBurnForTargetsLocked(ctx, hitTargets, tx, ty, ctx.Actors, ctx.HasBuffFrom, time.Now().UnixMilli())
				},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					red := uint32(1000 * hitCount)
					return ActionResult{
						CooldownPcts: []CooldownPctEvent{
							{SlotNo: 1, SkillID: slSkillE, ReduceMS: red},
							{SlotNo: 2, SkillID: slSkillSpace, ReduceMS: red},
							{SlotNo: 10, SkillID: slSkillR, ReduceMS: red},
						},
					}
				},
			}},
		}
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
				CasterID:   ctx.ActorID,
				TemplateID: slBuffSpKill,
				Stacks:     1,
				DurationMS: 1000,
			}},
		}
	}
	return ActionResult{}
}
