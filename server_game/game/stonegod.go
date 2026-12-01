package game

import (
	"math"
	"sync"
	"time"
)

const (
	stoneTankID uint32 = 10000109

	stoneBasicAttack uint32 = 384100
	stoneBuffShield  uint32 = 384111

	stoneSkillE      uint32 = 384201
	stoneBuffEStealth uint32 = 384208
	stoneSkillE2     uint32 = 384211
	stoneObjEEmerge  uint32 = 384213
	stoneBuffEEmerge uint32 = 384222

	stoneSkillSpace    uint32 = 384301
	stoneBuffSpDash    uint32 = 384302
	stoneSkillSpLand   uint32 = 384341
	stoneBuffSpLandDeb uint32 = 384342

	stoneSkillR      uint32 = 384401
	stoneBuffRAura1  uint32 = 384401
	stoneBuffRAura2  uint32 = 384402
	stoneBuffRSlow1  uint32 = 384411
	stoneBuffRSlow2  uint32 = 384412
	stoneBuffRStack0 uint32 = 384413
	stoneSkillR2     uint32 = 384421
	stoneBuffR2Slow1 uint32 = 384422
	stoneBuffR2Slow2 uint32 = 384423
	stoneBuffR2Ready uint32 = 384431
)

func init() {
	RegisterTankBehavior(stoneTankID, func() ActorBehavior {
		return &StoneGodBehavior{}
	})
}

// StoneGodBehavior implements Thạch Thần (10000109) matching stonegod_actions.py.
type StoneGodBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch        uint64
	nextShieldAt int64

	burrowActive   bool
	burrowBegin    int64
	burrowPhaseEnd int64
	burrowNextAt   int64
	burrowEmerging bool

	stormActive   bool
	stormEndAt    int64
	stormPhaseEnd int64
	stormNextAt   int64
	stormCount    int
}

func (s *StoneGodBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	s.epoch++
	s.nextShieldAt = now + 3000
	s.burrowActive = false
	s.burrowEmerging = false
	s.stormActive = false
	s.stormCount = 0
}

func (s *StoneGodBehavior) endBurrowLocked(ctx *ActorContext) ActionResult {
	s.burrowActive = false
	s.burrowEmerging = false
	var buffs []BuffEvent
	for _, t := range []uint32{384201, 384202, 384203, 384204, 384205, 384206, 384207, 384208, 384209, 384210, 384217, 384218} {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: stoneSkillE}},
		Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: stoneSkillE, CooldownMS: 8000}},
		Buffs:     buffs,
	}
}

func (s *StoneGodBehavior) endStormLocked(ctx *ActorContext) ActionResult {
	s.stormActive = false
	s.stormCount = 0
	var buffs []BuffEvent
	for _, t := range []uint32{384401, 384402, 384414, 384415, 384416, 384417, 384418, 384431} {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: stoneSkillR}},
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: stoneSkillR, CooldownMS: 6000}},
		Buffs:     buffs,
	}
}

func (s *StoneGodBehavior) emergeActionLocked(ctx *ActorContext, lx, ly int16) ActionResult {
	endRes := s.endBurrowLocked(ctx)
	endRes.Skills = append(endRes.Skills, SkillEvent{Template: stoneSkillE2, StartX: lx, StartY: ly, DestX: lx, DestY: ly})
	endRes.Moves = append(endRes.Moves, MoveEvent{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5})
	endRes.AreaHits = append(endRes.AreaHits, AreaHitEvent{
		Shape:      "circle",
		Template:   stoneSkillE2,
		StartX:     lx,
		StartY:     ly,
		DestX:      lx,
		DestY:      ly,
		Radius:     168,
		School:     "physical",
		DamageMult: 1.62,
		OnHitBuffs: []uint32{stoneBuffEEmerge},
	})
	return endRes
}

func (s *StoneGodBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	epoch := s.epoch

	if s.nextShieldAt > 0 && nowMs >= s.nextShieldAt {
		s.nextShieldAt = nowMs + 3000
		res.Shields = append(res.Shields, ShieldEvent{TargetID: ctx.ActorID, MaxHPPct: 0.05})
	}

	if s.burrowActive && nowMs >= s.burrowNextAt {
		res.HealSelfMissingPct += 0.05
		if nowMs >= s.burrowBegin+1000 && nowMs < s.burrowBegin+1500 {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffEStealth, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: 384217, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: 384218, Stacks: 1, DurationMS: 3000},
			)
		}
		if nowMs >= s.burrowBegin+3500 && !s.burrowEmerging {
			s.burrowEmerging = true
			px, py := ctx.PosX, ctx.PosY
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        stoneObjEEmerge,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          500,
				DestroyOnExpire: true,
			})
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: 500,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch || !s.burrowActive {
						return ActionResult{}
					}
					return s.emergeActionLocked(ctx, px, py)
				},
			})
		}
		if nowMs >= s.burrowBegin+4000 {
			s.burrowActive = false
		} else {
			s.burrowNextAt = nowMs + 500
		}
	}

	if s.stormActive && nowMs >= s.stormNextAt {
		if s.stormCount < 5 && nowMs >= s.stormPhaseEnd {
			s.stormCount = 0
			for t := uint32(384414); t <= 384417; t++ {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
			}
		}
		cx, cy := ctx.PosX, ctx.PosY
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   stoneSkillR,
			StartX:     cx,
			StartY:     cy,
			DestX:      cx,
			DestY:      cy,
			Radius:     192,
			School:     "physical",
			DamageMult: 0.25,
			OnHitBuffs: []uint32{stoneBuffRSlow1, stoneBuffRSlow2},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				s.mu.Lock()
				defer s.mu.Unlock()
				if !s.stormActive || s.stormCount >= 5 {
					return ActionResult{}
				}
				var out ActionResult
				for t := uint32(384414); t <= 384417; t++ {
					out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
				}
				s.stormCount++
				s.stormPhaseEnd = nowMs + 3000
				out.Buffs = append(out.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffRStack0 + uint32(s.stormCount), Stacks: 1, DurationMS: 3000})
				if s.stormCount == 5 {
					s.stormPhaseEnd = nowMs + 5000
					out.Buffs = append(out.Buffs,
						BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: stoneBuffRAura2},
						BuffEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffR2Ready, Stacks: 1, DurationMS: 5000},
					)
					out.SlotSwaps = append(out.SlotSwaps, SlotSwapEvent{SlotNo: 10, SkillID: stoneSkillR2, CooldownMS: 0})
					out.Cooldowns = append(out.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: stoneSkillR2, CooldownMS: 0})
				}
				return out
			},
		})
		if nowMs >= s.stormEndAt && s.stormCount < 5 {
			end := s.endStormLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
			res.Buffs = append(res.Buffs, end.Buffs...)
		} else if s.stormCount == 5 && nowMs >= s.stormPhaseEnd {
			end := s.endStormLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, end.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, end.Cooldowns...)
			res.Buffs = append(res.Buffs, end.Buffs...)
		} else {
			s.stormNextAt = nowMs + 500
		}
	}

	return res
}

func (s *StoneGodBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != stoneSkillR2 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: stoneBuffR2Slow1, Stacks: 1, DurationMS: 1000},
			{TargetID: targetID, TemplateID: stoneBuffR2Slow2, Stacks: 1, DurationMS: 1000},
		},
	}
}

func (s *StoneGodBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   stoneBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E2: emerge early during burrow phase
		if s.burrowActive && now >= s.burrowBegin+1000 && now < s.burrowPhaseEnd && !s.burrowEmerging {
			s.burrowEmerging = true
			s.burrowPhaseEnd = now
			tx, ty := Aimed(startX, startY, destX, destY, 480, true)
			lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
			return ActionResult{
				Skills: []SkillEvent{{Template: stoneSkillE2, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
				Objects: []ObjectEvent{{
					Template:        stoneObjEEmerge,
					PosX:            lx,
					PosY:            ly,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					LifeMS:          500,
					DestroyOnExpire: true,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 500,
					Run: func() ActionResult {
						s.mu.Lock()
						defer s.mu.Unlock()
						if s.epoch != epoch {
							return ActionResult{}
						}
						return s.emergeActionLocked(ctx, lx, ly)
					},
				}},
			}
		}

		// E1: burrow
		s.burrowActive = true
		s.burrowBegin = now
		s.burrowPhaseEnd = now + 3000
		s.burrowNextAt = now + 500
		s.burrowEmerging = false
		var buffs []BuffEvent
		for t := uint32(384201); t <= 384210; t++ {
			if t == 384208 {
				continue
			}
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: t, Stacks: 1, DurationMS: 4000})
		}
		return ActionResult{
			Skills:    []SkillEvent{{Template: stoneSkillE, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: stoneSkillE, CooldownMS: 1000}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: stoneSkillE2, CooldownMS: 1000}},
			Shields:   []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.05}},
			Buffs:     buffs,
		}

	case 2:
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		dashMS := int(math.Round(dist * 1000.0 / 960.0))

		return ActionResult{
			Skills:    []SkillEvent{{Template: stoneSkillSpace, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: stoneSkillSpace, CooldownMS: 30000}},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 3}},
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash, Stacks: 1, DurationMS: uint32(dashMS + 100)}},
						}
					},
				},
				{
					DelayMS: 300 + dashMS,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Skills:  []SkillEvent{{Template: stoneSkillSpLand, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							Shields: []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.20}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   stoneSkillSpLand,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     168,
								School:     "physical",
								DamageMult: 2.24,
								OnHitBuffs: []uint32{stoneBuffSpLandDeb},
							}},
						}
					},
				},
			},
		}

	case 10:
		if s.stormActive && s.stormCount == 5 {
			end := s.endStormLocked(ctx)
			baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))
			return ActionResult{
				Skills:    []SkillEvent{{Template: stoneSkillR2, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
				Cooldowns: end.Cooldowns,
				SlotSwaps: end.SlotSwaps,
				Buffs:     end.Buffs,
				Delayed: []DelayedAction{{
					DelayMS: 150,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						var fires []FireEvent
						for _, deg := range []float64{0, 72, -72, 144, -144} {
							ang := baseAngle + deg*math.Pi/180.0
							fx := startX + int16(math.Round(480*math.Cos(ang)))
							fy := startY + int16(math.Round(480*math.Sin(ang)))
							fires = append(fires, FireEvent{
								Template:     stoneSkillR2,
								StartX:       startX,
								StartY:       startY,
								DestX:        fx,
								DestY:        fy,
								Speed:        1500,
								DamageMult:   2.08,
								School:       "physical",
								Piercing:     true,
								ThroughWalls: true,
							})
						}
						return ActionResult{Fires: fires}
					},
				}},
			}
		}

		s.stormActive = true
		s.stormEndAt = now + 5000
		s.stormPhaseEnd = now + 3000
		s.stormNextAt = now + 500
		s.stormCount = 0
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: stoneSkillR, CooldownMS: 5000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: stoneBuffRAura1, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: stoneBuffRAura2, Stacks: 1, DurationMS: 5000},
			},
		}
	}

	return ActionResult{}
}
