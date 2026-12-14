package game

import (
	"math"
	"sync"
	"time"
)

const (
	stoneTankID uint32 = 10000109

	stoneBasicAttack uint32 = 384100
	stonePassive1    uint32 = 384101
	stonePassive2    uint32 = 384103
	stoneBuffShield  uint32 = 384111

	stoneSkillE       uint32 = 384201
	stoneBuffEStealth uint32 = 384208
	stoneSkillE2      uint32 = 384211
	stoneObjEEmerge   uint32 = 384213
	stoneBuffEEmerge  uint32 = 384222
	stoneBuffEFall    uint32 = 384223

	stoneSkillSpace     uint32 = 384301
	stoneBuffSpDash     uint32 = 384302
	stoneBuffSpAttach1  uint32 = 384311
	stoneBuffSpAttach2  uint32 = 384312
	stoneBuffSpHost1    uint32 = 384321
	stoneBuffSpHost2    uint32 = 384322
	stoneSkillSpTick    uint32 = 384331
	stoneBuffSpTickSelf uint32 = 384333
	stoneBuffSpAllyShd  uint32 = 384334
	stoneBuffSpAllyAS   uint32 = 384335
	stoneBuffSpAllyImm  uint32 = 384336
	stoneBuffSpEnVuln   uint32 = 384337
	stoneBuffSpEnSlow   uint32 = 384338
	stoneBuffSpHostMark uint32 = 384340
	stoneSkillSpLand    uint32 = 384341
	stoneBuffSpLandDeb  uint32 = 384342
	stoneBuffSpAllyEnd  uint32 = 384343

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

	readySlot  uint8
	readySkill uint32
	readyUntil int64

	burrowActive   bool
	burrowBegin    int64
	burrowPhaseEnd int64
	burrowNextAt   int64
	burrowSwapped  bool
	burrowEmerging bool

	dashActive bool
	dashPrevX  int16
	dashPrevY  int16
	dashEndAt  int64
	dashMaxHP  int32

	attachActive   bool
	attachTargetID uint32
	attachEndAt    int64
	attachNextAt   int64
	attachMaxHP    int32

	stormActive   bool
	stormEndAt    int64
	stormPhaseEnd int64
	stormNextAt   int64
	stormCount    int
}

func (s *StoneGodBehavior) resetLocked(now int64) {
	s.epoch++
	s.nextShieldAt = now + 3000
	s.readySlot = 0
	s.readySkill = 0
	s.readyUntil = 0
	s.burrowActive = false
	s.burrowSwapped = false
	s.burrowEmerging = false
	s.dashActive = false
	s.attachActive = false
	s.attachTargetID = 0
	s.stormActive = false
	s.stormCount = 0
}

func (s *StoneGodBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetLocked(time.Now().UnixMilli())
}

func (s *StoneGodBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	s.resetLocked(time.Now().UnixMilli())
	s.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: stonePassive1, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: stonePassive2, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 1, SkillID: stoneSkillE, PreserveCooldown: true},
			{SlotNo: 10, SkillID: stoneSkillR, PreserveCooldown: true},
		},
	}
}

func (s *StoneGodBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (s.readyUntil > nowMS) || s.burrowActive || s.attachActive
}

func (s *StoneGodBehavior) endBurrowLocked(ctx *ActorContext) ActionResult {
	if !s.burrowActive {
		return ActionResult{}
	}
	s.burrowActive = false
	s.burrowEmerging = false
	var buffs []BuffEvent
	for _, t := range []uint32{384201, 384202, 384203, 384204, 384205, 384206, 384207, 384208, 384209, 384210, 384217, 384218} {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: stoneSkillE, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: stoneSkillE, CooldownMS: 8000}},
		Buffs:     buffs,
	}
}

func (s *StoneGodBehavior) endStormLocked(ctx *ActorContext) ActionResult {
	if !s.stormActive {
		return ActionResult{}
	}
	s.stormActive = false
	s.stormCount = 0
	var buffs []BuffEvent
	for _, t := range []uint32{384401, 384402, 384414, 384415, 384416, 384417, 384418, 384431} {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: stoneSkillR, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: stoneSkillR, CooldownMS: 6000}},
		Buffs:     buffs,
	}
}

func (s *StoneGodBehavior) endAttachLocked(ctx *ActorContext, px, py int16, burst bool) ActionResult {
	if !s.attachActive {
		return ActionResult{}
	}
	tid := s.attachTargetID
	maxHP := s.attachMaxHP
	s.attachActive = false
	s.attachTargetID = 0

	var res ActionResult
	for _, t := range []uint32{stoneBuffSpAttach1, stoneBuffSpAttach2, stoneBuffSpTickSelf} {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: t})
	}
	if tid != 0 {
		for _, t := range []uint32{
			stoneBuffSpHost1, stoneBuffSpHost2, stoneSkillSpTick,
			stoneBuffSpAllyAS, stoneBuffSpAllyImm,
			stoneBuffSpEnVuln, stoneBuffSpEnSlow, stoneBuffSpHostMark,
		} {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: tid, TemplateID: t})
		}
	}
	res.ClearImmune = true
	res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: px, DestY: py, Speed: 0, MoveType: 5})
	if burst {
		res.Skills = append(res.Skills, SkillEvent{Template: stoneSkillSpLand, StartX: px, StartY: py, DestX: px, DestY: py})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   stoneSkillSpLand,
			StartX:     px,
			StartY:     py,
			DestX:      px,
			DestY:      py,
			Radius:     168,
			School:     "physical",
			DamageMult: 2.24,
			OnHitBuffs: []uint32{stoneBuffSpLandDeb},
		})
		if maxHP <= 0 && ctx.Config != nil {
			maxHP = ctx.Config.HP
		}
		shieldAmt := int32(math.Round(float64(maxHP) * 0.20))
		if shieldAmt > 0 {
			seenSelf := false
			for _, a := range ctx.Actors {
				if !a.Alive || a.Camp != ctx.Camp {
					continue
				}
				if math.Hypot(float64(a.X-px), float64(a.Y-py)) <= 168 {
					if a.ID == ctx.ActorID {
						seenSelf = true
					}
					res.Shields = append(res.Shields, ShieldEvent{
						TargetID:   a.ID,
						TemplateID: stoneBuffSpAllyEnd,
						Amount:     shieldAmt,
						DurationMS: 1500,
					})
				}
			}
			if !seenSelf {
				res.Shields = append(res.Shields, ShieldEvent{
					TargetID:   ctx.ActorID,
					TemplateID: stoneBuffSpAllyEnd,
					Amount:     shieldAmt,
					DurationMS: 1500,
				})
			}
		}
	}
	return res
}

func (s *StoneGodBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isBasic bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.Killed {
		s.epoch++
		var res ActionResult
		if s.readyUntil > 0 && s.readySkill != 0 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: s.readySkill})
		}
		s.readySlot = 0
		s.readySkill = 0
		s.readyUntil = 0
		if s.dashActive {
			s.dashActive = false
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash})
		}
		if b := s.endBurrowLocked(ctx); b.HasEffects() {
			res.SlotSwaps = append(res.SlotSwaps, b.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, b.Cooldowns...)
			res.Buffs = append(res.Buffs, b.Buffs...)
		}
		if st := s.endStormLocked(ctx); st.HasEffects() {
			res.SlotSwaps = append(res.SlotSwaps, st.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, st.Cooldowns...)
			res.Buffs = append(res.Buffs, st.Buffs...)
		}
		if at := s.endAttachLocked(ctx, ctx.PosX, ctx.PosY, false); at.HasEffects() {
			res.Buffs = append(res.Buffs, at.Buffs...)
		}
		return res
	}

	if ctx.Controlled {
		if s.attachActive {
			return ActionResult{} // Python cc_immune while attached
		}
		var res ActionResult
		if s.readyUntil > now && s.readySlot != 1 && s.readySkill != 0 {
			s.epoch++
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: s.readySkill})
			s.readySlot = 0
			s.readySkill = 0
			s.readyUntil = 0
		}
		if s.dashActive {
			s.dashActive = false
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash})
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		}
		return res
	}
	return ActionResult{}
}

func (s *StoneGodBehavior) clearWindupDashCCLocked(ctx *ActorContext, now int64) ActionResult {
	if s.attachActive {
		return ActionResult{}
	}
	var res ActionResult
	if s.readyUntil > now && s.readySlot != 1 && s.readySkill != 0 {
		s.epoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: s.readySkill})
		s.readySlot = 0
		s.readySkill = 0
		s.readyUntil = 0
	}
	if s.dashActive {
		s.dashActive = false
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash})
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
	}
	return res
}

func (s *StoneGodBehavior) emergeActionLocked(ctx *ActorContext, lx, ly int16) ActionResult {
	epoch := s.epoch
	s.readySlot = 0
	s.readySkill = 0
	s.readyUntil = 0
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
		OnAreaHitTargets: func(hits []uint32) ActionResult {
			if len(hits) == 0 {
				return ActionResult{}
			}
			targets := append([]uint32(nil), hits...)
			return ActionResult{
				Delayed: []DelayedAction{{
					DelayMS: 1000,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						var buffs []BuffEvent
						for _, tid := range targets {
							if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(tid) {
								continue
							}
							buffs = append(buffs, BuffEvent{
								TargetID:   tid,
								TemplateID: stoneBuffEFall,
								Stacks:     1,
								DurationMS: 2000,
							})
						}
						return ActionResult{Buffs: buffs}
					},
				}},
			}
		},
	})
	return endRes
}

func (s *StoneGodBehavior) recordStormHitLocked(nowMs int64, hits []uint32) ActionResult {
	if len(hits) == 0 {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stormActive || s.stormCount >= 5 {
		return ActionResult{}
	}
	var out ActionResult
	for t := uint32(384414); t <= 384417; t++ {
		out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: s.stormOwnerIDFallback(), TemplateID: t})
	}
	// Note: TargetID filled by caller wrapper when needed; below we use OnAreaHitTargets wrapper with ctx.ActorID.
	return out
}

func (s *StoneGodBehavior) stormOwnerIDFallback() uint32 { return 0 }

func (s *StoneGodBehavior) applyStormHitLocked(actorID uint32, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stormActive || s.stormCount >= 5 {
		return ActionResult{}
	}
	var out ActionResult
	for t := uint32(384414); t <= 384417; t++ {
		out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: t})
	}
	s.stormCount++
	s.stormPhaseEnd = nowMs + 3000
	out.Buffs = append(out.Buffs, BuffEvent{TargetID: actorID, TemplateID: stoneBuffRStack0 + uint32(s.stormCount), Stacks: 1, DurationMS: 3000})
	if s.stormCount == 5 {
		s.stormPhaseEnd = nowMs + 5000
		out.Buffs = append(out.Buffs,
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: stoneBuffRAura2},
			BuffEvent{TargetID: actorID, TemplateID: stoneBuffR2Ready, Stacks: 1, DurationMS: 5000},
		)
		out.SlotSwaps = append(out.SlotSwaps, SlotSwapEvent{SlotNo: 10, SkillID: stoneSkillR2, CooldownMS: 0})
		out.Cooldowns = append(out.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: stoneSkillR2, CooldownMS: 0})
	}
	return out
}

func (s *StoneGodBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if ctx.Controlled {
		if cc := s.clearWindupDashCCLocked(ctx, nowMs); cc.HasEffects() {
			res.SkillStops = append(res.SkillStops, cc.SkillStops...)
			res.Buffs = append(res.Buffs, cc.Buffs...)
			res.Moves = append(res.Moves, cc.Moves...)
		}
	}
	epoch := s.epoch

	if s.nextShieldAt > 0 && nowMs >= s.nextShieldAt && (ctx == nil || !ctx.IsBorrowed) {
		s.nextShieldAt = nowMs + 3000
		res.Shields = append(res.Shields, ShieldEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffShield, MaxHPPct: 0.05})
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
		if !s.burrowSwapped && nowMs >= s.burrowPhaseEnd && !s.burrowEmerging {
			s.burrowSwapped = true
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: stoneSkillE, PreserveCooldown: true})
		}
		if nowMs >= s.burrowBegin+3500 && !s.burrowEmerging {
			s.burrowEmerging = true
			px, py := ctx.PosX, ctx.PosY
			s.readySlot = 1
			s.readySkill = stoneSkillE2
			s.readyUntil = nowMs + 500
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
		if nowMs < s.burrowBegin+4000 {
			s.burrowNextAt = nowMs + 500
		} else {
			s.burrowNextAt = s.burrowBegin + 4500
		}
	}

	// Space dash live collision scan (ally OR enemy actor, radius 36px)
	if s.dashActive {
		bestFrac := 2.0
		var hitTarget *ActorPosSnapshot
		for i := range ctx.Actors {
			a := &ctx.Actors[i]
			if !a.Alive || a.ID == ctx.ActorID || a.Untargetable {
				continue
			}
			if hit, frac := SegmentCircleContact(float64(s.dashPrevX), float64(s.dashPrevY), float64(ctx.PosX), float64(ctx.PosY), float64(a.X), float64(a.Y), 36.0); hit && frac < bestFrac {
				bestFrac = frac
				hitTarget = a
			}
		}
		if hitTarget != nil {
			s.dashActive = false
			s.attachActive = true
			s.attachTargetID = hitTarget.ID
			s.attachEndAt = nowMs + 5000
			s.attachNextAt = nowMs + 500
			if s.dashMaxHP <= 0 && ctx.Config != nil {
				s.dashMaxHP = ctx.Config.HP
			}
			s.attachMaxHP = s.dashMaxHP
			res.ImmuneMS = 5000
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: hitTarget.X, DestY: hitTarget.Y, Speed: 0, MoveType: 5})
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffSpAttach1, Stacks: 1, DurationMS: 5000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffSpAttach2, Stacks: 1, DurationMS: 5000},
				BuffEvent{TargetID: hitTarget.ID, TemplateID: stoneBuffSpHost1, Stacks: 1, DurationMS: 5000},
				BuffEvent{TargetID: hitTarget.ID, TemplateID: stoneBuffSpHost2, Stacks: 1, DurationMS: 5000},
			)
		} else if nowMs >= s.dashEndAt {
			s.dashActive = false
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash})
		} else {
			s.dashPrevX, s.dashPrevY = ctx.PosX, ctx.PosY
		}
	}

	// Space host attachment 500ms tick
	if s.attachActive {
		var target *ActorPosSnapshot
		for i := range ctx.Actors {
			if ctx.Actors[i].ID == s.attachTargetID {
				target = &ctx.Actors[i]
				break
			}
		}
		if target == nil || !target.Alive {
			bx, by := ctx.PosX, ctx.PosY
			if target != nil {
				bx, by = target.X, target.Y
			}
			end := s.endAttachLocked(ctx, bx, by, true)
			res.ClearImmune = res.ClearImmune || end.ClearImmune
			res.Skills = append(res.Skills, end.Skills...)
			res.Moves = append(res.Moves, end.Moves...)
			res.Buffs = append(res.Buffs, end.Buffs...)
			res.Shields = append(res.Shields, end.Shields...)
			res.AreaHits = append(res.AreaHits, end.AreaHits...)
		} else if nowMs >= s.attachNextAt {
			rem := s.attachEndAt - nowMs
			dur := uint32(600)
			if rem > 0 && rem < 600 {
				dur = uint32(rem)
			} else if rem <= 0 {
				dur = 1
			}
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: target.X, DestY: target.Y, Speed: 0, MoveType: 5})
			res.Skills = append(res.Skills, SkillEvent{Template: stoneSkillSpTick, StartX: ctx.PosX, StartY: ctx.PosY, DestX: target.X, DestY: target.Y, TargetID: target.ID})
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: stoneBuffSpTickSelf, Stacks: 1, DurationMS: dur},
				BuffEvent{TargetID: target.ID, TemplateID: stoneBuffSpHostMark, Stacks: 1, DurationMS: 550},
			)
			if target.Camp == ctx.Camp {
				shieldAmt := int32(math.Round(float64(s.attachMaxHP) * 0.10))
				if shieldAmt > 0 {
					res.Shields = append(res.Shields, ShieldEvent{
						TargetID:   target.ID,
						TemplateID: stoneBuffSpAllyShd,
						Amount:     shieldAmt,
						DurationMS: 1500,
					})
				}
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: target.ID, TemplateID: stoneBuffSpAllyAS, Stacks: 1, DurationMS: 550},
					BuffEvent{TargetID: target.ID, TemplateID: stoneBuffSpAllyImm, Stacks: 1, DurationMS: 550},
				)
			} else {
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: target.ID, TemplateID: stoneBuffSpEnVuln, Stacks: 1, DurationMS: 550},
					BuffEvent{TargetID: target.ID, TemplateID: stoneBuffSpEnSlow, Stacks: 1, DurationMS: 550},
				)
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    stoneSkillSpTick,
					TargetID:    target.ID,
					StartX:      target.X,
					StartY:      target.Y,
					DestX:       target.X,
					DestY:       target.Y,
					Radius:      50,
					ExactCenter: true,
					Periodic:    true,
					School:      "physical",
					DamageMult:  0.35,
				})
			}
			if nowMs >= s.attachEndAt {
				end := s.endAttachLocked(ctx, target.X, target.Y, true)
				res.ClearImmune = res.ClearImmune || end.ClearImmune
				res.Skills = append(res.Skills, end.Skills...)
				res.Moves = append(res.Moves, end.Moves...)
				res.Buffs = append(res.Buffs, end.Buffs...)
				res.Shields = append(res.Shields, end.Shields...)
				res.AreaHits = append(res.AreaHits, end.AreaHits...)
			} else {
				s.attachNextAt = nowMs + 500
			}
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
		// Inner ring (<= 120px): 0.25x + 384411/384412; Outer ring (120..192px): 1.25x (5x) + 384411
		if nowMs <= s.stormEndAt {
			res.AreaHits = append(res.AreaHits,
				AreaHitEvent{
					Shape:                    "circle",
					Template:                 stoneSkillR,
					StartX:                   cx,
					StartY:                   cy,
					DestX:                    cx,
					DestY:                    cy,
					Radius:                   120,
					ExactCenter:              true,
					School:                   "physical",
					DamageMult:               0.25,
					OnHitBuffs:               []uint32{stoneBuffRSlow1, stoneBuffRSlow2},
					RequireHPLossForCallback: true,
					OnAreaHit: func(hitCount int) ActionResult {
						if hitCount <= 0 {
							return ActionResult{}
						}
						return s.applyStormHitLocked(ctx.ActorID, nowMs)
					},
				},
				AreaHitEvent{
					Shape:                    "circle",
					Template:                 stoneSkillR,
					StartX:                   cx,
					StartY:                   cy,
					DestX:                    cx,
					DestY:                    cy,
					MinRadius:                120,
					Radius:                   192,
					ExactCenter:              true,
					School:                   "physical",
					DamageMult:               1.25,
					OnHitBuffs:               []uint32{stoneBuffRSlow1},
					RequireHPLossForCallback: true,
					OnAreaHit: func(hitCount int) ActionResult {
						if hitCount <= 0 {
							return ActionResult{}
						}
						return s.applyStormHitLocked(ctx.ActorID, nowMs)
					},
				},
			)
		}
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
		} else if s.stormCount == 5 && nowMs >= s.stormEndAt {
			s.stormNextAt = s.stormPhaseEnd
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
	e2Ready := slotNo == 1 && s.burrowActive && now >= s.burrowBegin+1000 && now < s.burrowPhaseEnd && !s.burrowEmerging
	r2Ready := (slotNo == 3 || slotNo == 10) && s.stormActive && s.stormCount == 5
	if ctx.SlotOnCD && !e2Ready && !r2Ready {
		return ActionResult{}
	}
	if (s.readyUntil > now || s.burrowActive || s.dashActive || s.attachActive) && !e2Ready {
		return ActionResult{}
	}
	epoch := s.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       stoneBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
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
		if e2Ready {
			if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
				return ActionResult{}
			}
			lx, ly := ClearTankLanding(ctx.Walls, startX, startY, destX, destY, ctx.Bounds)
			s.burrowEmerging = true
			s.burrowPhaseEnd = now
			s.readySlot = 1
			s.readySkill = stoneSkillE2
			s.readyUntil = now + 500
			return ActionResult{
				Skills: []SkillEvent{{Template: stoneSkillE2, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
				Buffs:  []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: 384207}},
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
		s.burrowSwapped = false
		s.burrowEmerging = false
		var buffs []BuffEvent
		for t := uint32(384201); t <= 384210; t++ {
			if t == 384208 {
				continue
			}
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: t, Stacks: 1})
		}
		res := ActionResult{
			Skills:    []SkillEvent{{Template: stoneSkillE, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: stoneSkillE, CooldownMS: 1000, ExactCooldown: true, ServerOnly: true}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: stoneSkillE2, CooldownMS: 1000, KeepServerCooldown: true}},
			Buffs:     buffs,
		}
		if !ctx.IsBorrowed {
			res.Shields = []ShieldEvent{{TargetID: ctx.ActorID, TemplateID: stoneBuffShield, MaxHPPct: 0.05}}
		}
		return res

	case 2:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		endStorm := s.endStormLocked(ctx)
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		dashMS := int(math.Round(dist * 1000.0 / 960.0))
		s.readySlot = 2
		s.readySkill = stoneSkillSpace
		s.readyUntil = now + 300
		maxHP := ctx.MaxHP
		if maxHP <= 0 && ctx.Config != nil {
			maxHP = ctx.Config.HP
		}

		spaceFn := func(live *DelayedContext) ActionResult {
			s.mu.Lock()
			if s.epoch != epoch {
				s.mu.Unlock()
				return ActionResult{}
			}
			s.readySlot = 0
			s.readySkill = 0
			s.readyUntil = 0
			if live != nil && live.Controlled {
				s.mu.Unlock()
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: stoneSkillSpace}},
				}
			}
			s.dashActive = true
			s.dashPrevX = startX
			s.dashPrevY = startY
			s.dashEndAt = now + 300 + int64(dashMS)
			s.dashMaxHP = maxHP
			s.mu.Unlock()
			return ActionResult{
				Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 3}},
				Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: stoneBuffSpDash, Stacks: 1, DurationMS: uint32(dashMS + 100)}},
			}
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: stoneSkillSpace, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: append(endStorm.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: stoneSkillSpace, CooldownMS: 30000}),
			SlotSwaps: endStorm.SlotSwaps,
			Buffs:     endStorm.Buffs,
			Delayed: []DelayedAction{{
				DelayMS: 300,
				Run:     func() ActionResult { return spaceFn(nil) },
				RunEx:   spaceFn,
			}},
		}

	case 3, 10:
		if s.stormActive && s.stormCount == 5 {
			if startX == destX && startY == destY {
				return ActionResult{}
			}
			end := s.endStormLocked(ctx)
			baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))
			s.readySlot = 10
			s.readySkill = stoneSkillR2
			s.readyUntil = now + 150
			r2Fn := func(live *DelayedContext) ActionResult {
				s.mu.Lock()
				valid := s.epoch == epoch
				if valid {
					s.readySlot = 0
					s.readySkill = 0
					s.readyUntil = 0
				}
				s.mu.Unlock()
				if !valid {
					return ActionResult{}
				}
				if live != nil && live.Controlled {
					return ActionResult{
						SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: stoneSkillR2}},
					}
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
			}
			return ActionResult{
				Skills:    []SkillEvent{{Template: stoneSkillR2, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
				Cooldowns: end.Cooldowns,
				SlotSwaps: end.SlotSwaps,
				Buffs:     end.Buffs,
				Delayed: []DelayedAction{{
					DelayMS: 150,
					Run:     func() ActionResult { return r2Fn(nil) },
					RunEx:   r2Fn,
				}},
			}
		}

		s.stormActive = true
		s.stormEndAt = now + 5000
		s.stormPhaseEnd = now + 3000
		s.stormNextAt = now + 500
		s.stormCount = 0
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: stoneSkillR, CooldownMS: 5000, ExactCooldown: true}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: stoneBuffRAura1, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: stoneBuffRAura2, Stacks: 1, DurationMS: 5000},
			},
		}
	}

	return ActionResult{}
}
