package game

import (
	"math"
	"sync"
	"time"
)

const (
	sbTankID uint32 = 10000108

	sbBasicAttack uint32 = 383100

	sbSkillE      uint32 = 383201
	sbBuffE1      uint32 = 383201
	sbBuffEEnh    uint32 = 383203
	sbBuffE4      uint32 = 383204
	sbBuffE5      uint32 = 383205
	sbBasicEnh    uint32 = 383211
	sbBasicBounce uint32 = 383221
	sbBuffESlow1  uint32 = 383212
	sbBuffESlow2  uint32 = 383213

	sbSkillSpace   uint32 = 383301
	sbBuffSpDash1  uint32 = 383302
	sbBuffSpDash2  uint32 = 383303
	sbBuffSpDash3  uint32 = 383304
	sbBuffSpDash4  uint32 = 383305
	sbSkillSpLand  uint32 = 383311
	sbObjSpStart   uint32 = 383311
	sbBuffSpReady1 uint32 = 383312
	sbBuffSpReady2 uint32 = 383313
	sbBuffSpReady3 uint32 = 383314
	sbBuffSpLand   uint32 = 383315
	sbObjSpLand    uint32 = 383321
	sbBuffSpDmgRed uint32 = 383323
	sbObjSpField   uint32 = 383331
	sbBuffSpSlow1  uint32 = 383342
	sbBuffSpSlow2  uint32 = 383343
	sbBuffSpImmune uint32 = 383345

	sbSkillR      uint32 = 383401
	sbBuffRBlock  uint32 = 383402
	sbBuffRLink1  uint32 = 383403
	sbBuffRLink2  uint32 = 383404
	sbBuffRLink3  uint32 = 383405
	sbBuffRSelf   uint32 = 383406
	sbBuffRPull1  uint32 = 383421
	sbBuffRPull2  uint32 = 383431
	sbBuffRBreakS uint32 = 383461
)

func init() {
	RegisterTankBehavior(sbTankID, func() ActorBehavior {
		return &ShadowbladeBehavior{}
	})
}

type sbBounceState struct {
	factor float64
	hits   map[uint32]bool
	index  int
}

type sbLinkState struct {
	targetID   uint32
	factor     float64
	endAt      int64
	nextTickAt int64
}

// ShadowbladeBehavior implements Shadowblade (10000108) matching shadowblade_actions.py.
type ShadowbladeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	mp            int32
	nextEnergyAt  int64
	eCharges      int
	eNextChargeAt int64
	enhanced      bool
	enhFactor     float64
	bounce        *sbBounceState

	readySlot  uint8
	readyUntil int64
	dashUntil  int64

	fieldActive bool
	fieldPosX   int16
	fieldPosY   int16
	fieldEndAt  int64
	fieldNextAt int64
	fieldFactor float64
	fieldHits   map[uint32]bool

	links map[uint32]*sbLinkState
}

func (s *ShadowbladeBehavior) resetLocked(now int64) {
	s.epoch++
	s.mp = 100
	s.nextEnergyAt = now + 1000
	s.eCharges = 2
	s.eNextChargeAt = 0
	s.enhanced = false
	s.enhFactor = 1.0
	s.bounce = nil
	s.readySlot = 0
	s.readyUntil = 0
	s.dashUntil = 0
	s.fieldActive = false
	s.fieldHits = nil
	s.links = make(map[uint32]*sbLinkState)
}

func (s *ShadowbladeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetLocked(time.Now().UnixMilli())
}

func (s *ShadowbladeBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	s.resetLocked(time.Now().UnixMilli())
	s.mu.Unlock()

	buffs := make([]BuffEvent, 0, 7)
	for tid := uint32(383101); tid <= 383107; tid++ {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tid, Stacks: 1})
	}
	return ActionResult{
		MPGain:    100,
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: sbBasicAttack, PreserveCooldown: true}},
	}
}

func (s *ShadowbladeBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return (s.readyUntil > nowMS) || (s.dashUntil > nowMS)
}

func (s *ShadowbladeBehavior) factorLocked() float64 {
	return 1.0 + 0.05*float64(s.mp/10)
}

func (s *ShadowbladeBehavior) addMPLocked(delta int32) int32 {
	old := s.mp
	s.mp += delta
	if s.mp < 0 {
		s.mp = 0
	} else if s.mp > 100 {
		s.mp = 100
	}
	return s.mp - old
}

func sbRemoveLinkBuffs(targetID uint32) []BuffEvent {
	return []BuffEvent{
		{Remove: true, TargetID: targetID, TemplateID: sbBuffRLink1},
		{Remove: true, TargetID: targetID, TemplateID: sbBuffRLink2},
		{Remove: true, TargetID: targetID, TemplateID: sbBuffRLink3},
		{Remove: true, TargetID: targetID, TemplateID: sbBuffRPull1},
		{Remove: true, TargetID: targetID, TemplateID: sbBuffRPull2},
	}
}

func (s *ShadowbladeBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isBasic bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if ctx.Killed {
		s.epoch++
		if s.readySlot != 0 {
			skillID := sbSkillE
			if s.readySlot == 2 {
				skillID = sbSkillSpace
			}
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: skillID})
		}
		s.readySlot = 0
		s.readyUntil = 0
		s.dashUntil = 0
		wasEnh := s.enhanced
		s.enhanced = false
		s.fieldActive = false
		for _, tid := range []uint32{sbBuffSpDash1, sbBuffSpDash2, sbBuffSpDash3, sbBuffSpDash4, sbBuffSpReady1, sbBuffSpReady2, sbBuffSpReady3} {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: tid})
		}
		if wasEnh {
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffEEnh},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffE4},
			)
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: sbBasicAttack, PreserveCooldown: true})
		}
		for tid := range s.links {
			res.Buffs = append(res.Buffs, sbRemoveLinkBuffs(tid)...)
		}
		s.links = make(map[uint32]*sbLinkState)
		return res
	}

	// Python on_control: only E ready (slot 1) is interrupted by CC (30, 35, 66); Space ready/dash is CC-immune.
	now := time.Now().UnixMilli()
	if ctx.Controlled && s.readySlot == 1 && now < s.readyUntil {
		s.epoch++
		s.readySlot = 0
		s.readyUntil = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sbSkillE})
	}
	return res
}

func (s *ShadowbladeBehavior) HasBorrowedBasicActive(_ int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enhanced
}

func (s *ShadowbladeBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return sbBasicEnh
}

func (s *ShadowbladeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult

	if ctx == nil || !ctx.IsBorrowed {
		if s.nextEnergyAt > 0 && nowMs >= s.nextEnergyAt {
			s.nextEnergyAt = nowMs + 1000
			res.MPGain += s.addMPLocked(-5)
		}

		if s.eCharges < 2 && s.eNextChargeAt > 0 && nowMs >= s.eNextChargeAt {
			stepCD := int64(ScaleCooldownMS(8000, ctx.CDRPct))
			s.eCharges++
			if s.eCharges < 2 {
				s.eNextChargeAt = nowMs + stepCD
			} else {
				s.eNextChargeAt = 0
			}
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       1,
				SkillID:      sbSkillE,
				HasCount:     true,
				Count:        int8(s.eCharges),
				NextChargeMS: uint64(s.eNextChargeAt),
			})
		}
	}

	if s.fieldActive && nowMs >= s.fieldNextAt {
		epoch := s.epoch
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                    "circle",
			Template:                 sbObjSpField,
			StartX:                   s.fieldPosX,
			StartY:                   s.fieldPosY,
			DestX:                    s.fieldPosX,
			DestY:                    s.fieldPosY,
			Radius:                   216,
			School:                   "energy",
			DamageMult:               0.18 * s.fieldFactor,
			OnHitBuffs:               []uint32{sbBuffSpSlow1, sbBuffSpSlow2},
			RequireHPLossForCallback: true,
			OnAreaHitTargets: func(hits []uint32) ActionResult {
				return s.grantFieldDmgRed(ctx.ActorID, epoch, hits)
			},
		})
		if math.Hypot(float64(ctx.PosX-s.fieldPosX), float64(ctx.PosY-s.fieldPosY)) <= 216 {
			res.MPGain += s.addMPLocked(5)
			if nowMs < s.fieldEndAt {
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: sbBuffSpImmune, Stacks: 1, DurationMS: 300})
			}
		}
		if nowMs >= s.fieldEndAt {
			s.fieldActive = false
		} else {
			s.fieldNextAt = nowMs + 250
		}
	}

	for tid, link := range s.links {
		var target *ActorPosSnapshot
		for i := range ctx.Actors {
			if ctx.Actors[i].ID == tid {
				target = &ctx.Actors[i]
				break
			}
		}
		if target == nil || !target.Alive || nowMs >= link.endAt {
			delete(s.links, tid)
			res.Buffs = append(res.Buffs, sbRemoveLinkBuffs(tid)...)
			continue
		}
		dist := math.Hypot(float64(target.X-ctx.PosX), float64(target.Y-ctx.PosY))
		if dist > 300 {
			delete(s.links, tid)
			res.Buffs = append(res.Buffs, sbRemoveLinkBuffs(tid)...)
			pullDist := math.Min(72, math.Max(0, dist-72))
			if pullDist > 0 {
				px, py := Aimed(target.X, target.Y, ctx.PosX, ctx.PosY, int16(math.Round(pullDist)), false)
				px, py = ClearTankLanding(ctx.Walls, target.X, target.Y, px, py, ctx.Bounds)
				actualDist := math.Hypot(float64(px-target.X), float64(py-target.Y))
				pullMS := int(math.Round(actualDist * 1000.0 / 720.0))
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: tid,
					DestX:    px,
					DestY:    py,
					Speed:    720,
					MoveType: 1,
				})
				epoch := s.epoch
				targetID := tid
				res.Delayed = append(res.Delayed, DelayedAction{
					DelayMS: pullMS,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(targetID) {
							return ActionResult{}
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: targetID, TemplateID: sbBuffRBreakS, Stacks: 1, DurationMS: 1500}},
						}
					},
				})
			} else {
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: tid, TemplateID: sbBuffRBreakS, Stacks: 1, DurationMS: 1500})
			}
			continue
		}
		if nowMs >= link.nextTickAt {
			link.nextTickAt += 1000
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    sbSkillR,
				TargetID:    tid,
				StartX:      target.X,
				StartY:      target.Y,
				DestX:       target.X,
				DestY:       target.Y,
				Radius:      50,
				ExactCenter: true,
				School:      "energy",
				DamageMult:  0.5 * link.factor,
			})
		}
	}

	return res
}

func (s *ShadowbladeBehavior) grantFieldDmgRed(casterID uint32, epoch uint64, hits []uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.epoch != epoch {
		return ActionResult{}
	}
	if s.fieldHits == nil {
		s.fieldHits = make(map[uint32]bool)
	}
	var res ActionResult
	for _, tid := range hits {
		if s.fieldHits[tid] {
			continue
		}
		s.fieldHits[tid] = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   casterID,
			TemplateID: sbBuffSpDmgRed,
			Stacks:     0,
			DurationMS: 3000,
		})
	}
	return res
}

func (s *ShadowbladeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if template == sbBasicAttack {
		if ctx.IsBorrowed || ctx.AttackerDead {
			return ActionResult{}
		}
		return ActionResult{MPGain: s.addMPLocked(5)}
	}
	if template == sbBasicEnh || template == sbBasicBounce {
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		if s.bounce == nil {
			s.bounce = &sbBounceState{factor: s.enhFactor, hits: make(map[uint32]bool), index: 0}
		}
		b := s.bounce
		if targetID != 0 {
			b.hits[targetID] = true
		}
		lifesteal := 0.0
		if !ctx.AttackerDead {
			lifesteal = 0.25
		}
		dmgMult := 1.97 * math.Pow(0.75, float64(b.index)) * b.factor
		res := ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   sbBasicEnh,
				StartX:     tx,
				StartY:     ty,
				DestX:      tx,
				DestY:      ty,
				Radius:     96,
				School:     "energy",
				DamageMult: dmgMult,
				Basic:      true,
				Lifesteal:  lifesteal,
				OnHitBuffs: []uint32{sbBuffESlow1, sbBuffESlow2},
			}},
		}
		if !ctx.IsBorrowed && !ctx.AttackerDead {
			res.MPGain = s.addMPLocked(10)
		}
		b.index++
		if b.index < 4 {
			bestID, bx, by, found := sbFindNextBounceTarget(ctx, tx, ty, b.hits)
			if found {
				res.Fires = append(res.Fires, FireEvent{
					Template:     sbBasicBounce,
					StartX:       tx,
					StartY:       ty,
					DestX:        bx,
					DestY:        by,
					TargetID:     bestID,
					Speed:            650,
					DamageMult:       0,
					SkipDirectDamage: true,
					School:           "energy",
					Basic:        true,
					ThroughWalls: true,
				})
			}
		}
		return res
	}
	return ActionResult{}
}

func sbFindNextBounceTarget(ctx *ActorContext, fromX, fromY int16, hits map[uint32]bool) (uint32, int16, int16, bool) {
	bestDist := 300.0
	var bestID uint32
	var bx, by int16
	found := false
	checkList := func(list []ActorPosSnapshot) {
		for _, a := range list {
			if !a.Alive || a.Untargetable || a.ID == ctx.ActorID || a.Camp == ctx.Camp || hits[a.ID] {
				continue
			}
			d := math.Hypot(float64(a.X-fromX), float64(a.Y-fromY))
			if d <= bestDist && (!found || d < bestDist || (d == bestDist && a.ID < bestID)) {
				bestDist = d
				bestID = a.ID
				bx, by = a.X, a.Y
				found = true
			}
		}
	}
	checkList(ctx.Actors)
	checkList(ctx.NPCs)
	return bestID, bx, by, found
}

func (s *ShadowbladeBehavior) killOrAssistRewardLocked(ratio float64, now int64) ActionResult {
	res := ActionResult{
		HealSelfMaxPct: ratio,
		MPGain:         s.addMPLocked(int32(math.Round(100 * ratio))),
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 2, SkillID: sbSkillSpace, Factor: 1.0 - ratio},
			{SlotNo: 10, SkillID: sbSkillR, Factor: 1.0 - ratio},
		},
	}
	if s.eCharges < 2 && s.eNextChargeAt > now {
		rem := s.eNextChargeAt - now
		s.eNextChargeAt = now + int64(math.Round(float64(rem)*(1.0-ratio)))
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      sbSkillE,
			HasCount:     true,
			Count:        int8(s.eCharges),
			NextChargeMS: uint64(s.eNextChargeAt),
		})
	}
	return res
}

func (s *ShadowbladeBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx.NonTankTarget {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.killOrAssistRewardLocked(0.15, time.Now().UnixMilli())
}

func (s *ShadowbladeBehavior) OnAssist(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx.NonTankTarget {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.killOrAssistRewardLocked(0.05, time.Now().UnixMilli())
}

func (s *ShadowbladeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD || s.readyUntil > now || s.dashUntil > now {
		return ActionResult{}
	}
	epoch := s.epoch
	startX, startY := ctx.PosX, ctx.PosY
	factor := 1.0
	if !ctx.IsBorrowed {
		factor = s.factorLocked()
	}

	switch slotNo {
	case 0:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		fireCD := BasicFireCooldownMS(ctx)
		if ctx.IsBorrowed && !s.enhanced {
			return ActionResult{}
		}
		if s.enhanced {
			s.enhanced = false
			s.enhFactor = factor
			s.bounce = &sbBounceState{factor: factor, hits: make(map[uint32]bool), index: 0}
			tx, ty := Aimed(startX, startY, destX, destY, 480, false)
			return ActionResult{
				Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: sbBasicAttack, CooldownMS: fireCD, ExactCooldown: true}},
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: sbBasicAttack, PreserveCooldown: true}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffEEnh},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffE4},
				},
				Fires: []FireEvent{{
					Template:     sbBasicEnh,
					StartX:       startX,
					StartY:       startY,
					DestX:        tx,
					DestY:        ty,
					Speed:            650,
					DamageMult:       0,
					SkipDirectDamage: true,
					School:           "energy",
					Basic:        true,
					ThroughWalls: true,
				}},
			}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 408, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: sbBasicAttack, CooldownMS: fireCD, ExactCooldown: true}},
			Fires: []FireEvent{{
				Template:   sbBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0 * factor,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if s.eCharges <= 0 {
			return ActionResult{}
		}
		s.eCharges--
		if s.eNextChargeAt == 0 {
			s.eNextChargeAt = now + int64(ScaleCooldownMS(8000, ctx.CDRPct))
		}
		tx, ty := Aimed(startX, startY, destX, destY, 240, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		s.readySlot = 1
		s.readyUntil = now + 100

		return ActionResult{
			Skills: []SkillEvent{{Template: sbSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      sbSkillE,
				CooldownMS:   3000,
				HasCount:     true,
				Count:        int8(s.eCharges),
				NextChargeMS: uint64(s.eNextChargeAt),
			}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					s.mu.Lock()
					if s.epoch != epoch {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.readySlot = 0
					s.readyUntil = 0
					s.enhanced = true
					s.mu.Unlock()
					return ActionResult{
						Skills:    []SkillEvent{{Template: sbSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
						Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
						SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: sbBasicEnh, PreserveCooldown: true, KeepServerCooldown: true}},
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: sbBuffE1, Stacks: 1, DurationMS: 500},
							{TargetID: ctx.ActorID, TemplateID: sbBuffEEnh, Stacks: 1},
							{TargetID: ctx.ActorID, TemplateID: sbBuffE4, Stacks: 1},
							{TargetID: ctx.ActorID, TemplateID: sbBuffE5, Stacks: 1, DurationMS: 100},
						},
					}
				},
			}},
		}

	case 2:
		tx, ty := Aimed(startX, startY, destX, destY, 720, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		dashMS := int(math.Round(dist * 1000.0 / 960.0))
		s.readySlot = 2
		s.readyUntil = now + 500
		s.dashUntil = now + 500 + int64(dashMS)

		return ActionResult{
			Skills:    []SkillEvent{{Template: sbSkillSpace, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: sbSkillSpace, CooldownMS: 25000}},
			ImmuneMS:  int64(500 + dashMS),
			Objects: []ObjectEvent{{
				Template:        sbObjSpStart,
				PosX:            lx,
				PosY:            ly,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: sbBuffSpReady1, Stacks: 1, DurationMS: 400},
				{TargetID: ctx.ActorID, TemplateID: sbBuffSpReady2, Stacks: 1, DurationMS: 500},
				{TargetID: ctx.ActorID, TemplateID: sbBuffSpReady3, Stacks: 1, DurationMS: 500},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 500,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						if valid {
							s.readySlot = 0
							s.readyUntil = 0
						}
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 3}},
							Buffs: []BuffEvent{
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpReady1},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpReady2},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpReady3},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash1, Stacks: 1, DurationMS: uint32(dashMS + 100)},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash2, Stacks: 1, DurationMS: uint32(dashMS + 100)},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash3, Stacks: 1, DurationMS: uint32(dashMS + 100)},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash4, Stacks: 1, DurationMS: uint32(dashMS + 100)},
							},
						}
					},
				},
				{
					DelayMS: 500 + dashMS,
					Run: func() ActionResult {
						s.mu.Lock()
						if s.epoch != epoch {
							s.mu.Unlock()
							return ActionResult{}
						}
						landNow := now + 500 + int64(dashMS)
						s.readySlot = 0
						s.readyUntil = 0
						s.dashUntil = 0
						s.fieldActive = true
						s.fieldPosX = lx
						s.fieldPosY = ly
						s.fieldEndAt = landNow + 3000
						s.fieldNextAt = landNow + 250
						s.fieldFactor = factor
						s.fieldHits = make(map[uint32]bool)
						s.mu.Unlock()
						return ActionResult{
							Skills: []SkillEvent{{Template: sbSkillSpLand, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							Buffs: []BuffEvent{
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpDash1},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpDash2},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpDash3},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpDash4},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpLand, Stacks: 1, DurationMS: 100},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpImmune, Stacks: 1, DurationMS: 300},
							},
							Objects: []ObjectEvent{
								{Template: sbObjSpLand, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 250, DestroyOnExpire: true},
								{Template: sbObjSpField, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3000, DestroyOnExpire: true},
							},
							AreaHits: []AreaHitEvent{{
								Shape:                    "circle",
								Template:                 sbSkillSpLand,
								StartX:                   lx,
								StartY:                   ly,
								DestX:                    lx,
								DestY:                    ly,
								Radius:                   216,
								School:                   "energy",
								DamageMult:               3.19 * factor,
								OnHitBuffs:               []uint32{sbBuffSpSlow1, sbBuffSpSlow2},
								RequireHPLossForCallback: true,
								OnAreaHitTargets: func(hits []uint32) ActionResult {
									return s.grantFieldDmgRed(ctx.ActorID, epoch, hits)
								},
							}},
						}
					},
				},
			},
		}

	case 3, 10:
		return ActionResult{
			Skills:    []SkillEvent{{Template: sbSkillR, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: sbSkillR, CooldownMS: 10000}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   sbSkillR,
				StartX:     startX,
				StartY:     startY,
				DestX:      startX,
				DestY:      startY,
				Radius:     216,
				School:     "energy",
				DamageMult: 1.5 * factor,
				OnHitBuffs: []uint32{sbBuffRLink1, sbBuffRLink2, sbBuffRLink3},
				OnAreaHitTargets: func(hits []uint32) ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch {
						return ActionResult{}
					}
					var cb ActionResult
					linked := false
					for _, tid := range hits {
						if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(tid) {
							continue
						}
						if ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(tid, sbBuffRLink1, ctx.ActorID) {
							continue
						}
						if s.links == nil {
							s.links = make(map[uint32]*sbLinkState)
						}
						s.links[tid] = &sbLinkState{
							targetID:   tid,
							factor:     factor,
							endAt:      now + 3000,
							nextTickAt: now + 1000,
						}
						linked = true
					}
					if linked {
						cb.Buffs = append(cb.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: sbBuffRSelf, Stacks: 1, DurationMS: 4000})
					}
					if len(hits) > 0 {
						cb.Buffs = append(cb.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: sbBuffRBlock, Stacks: 1, DurationMS: 2000})
					}
					return cb
				},
			}},
		}
	}

	return ActionResult{}
}
