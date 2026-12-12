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
	ssPassiveBuff uint32 = 368101
	ssBuffDotNorm uint32 = 368102
	ssBuffSprNorm uint32 = 368103
	ssBuffDotForm uint32 = 368311
	ssBuffSprForm uint32 = 368312

	ssSkillE    uint32 = 368201
	ssBuffEHit  uint32 = 368203
	ssBuffEStun uint32 = 368204

	ssSkillSpace uint32 = 368301
	ssBuffSpRed  uint32 = 368302
	ssBuffSpRdy2 uint32 = 368304
	ssBuffSpMark uint32 = 368305
	ssBuffSpSlow uint32 = 368306
	ssSkillSp2   uint32 = 368320
	ssObjSp2Art1 uint32 = 368321
	ssObjSp2Art2 uint32 = 368322
	ssObjSp2Warn uint32 = 368323

	ssSkillR         uint32 = 368401
	ssObjRClone      uint32 = 368402
	ssBuffRInvis     uint32 = 368403
	ssBuffR2Ready    uint32 = 368404
	ssBuffRCounter   uint32 = 368405
	ssBuffRSlowImm   uint32 = 368406
	ssBuffRDisappear uint32 = 368408
	ssSkillR2        uint32 = 368410
	ssBuffR2Lift     uint32 = 368412
	ssBuffR2Speed    uint32 = 368413
	ssBuffR2Ward     uint32 = 368414
	ssBuffR2Mark     uint32 = 368415
	ssSkillRClnEnd   uint32 = 368421
)

func init() {
	RegisterTankBehavior(ssTankID, func() ActorBehavior {
		return &SasukeBehavior{rSlotNo: 10}
	})
}

type ssDotState struct {
	targetID     uint32
	isNPC        bool
	chainEndMS   int64
	visited      map[uint32]bool
	dotEndMS     int64
	dotDone      [4]bool
	nextSpreadMS int64
	form         bool
	power        float64
	version      uint64
}

type ssDashState struct {
	actorID       uint32
	ep            uint64
	dEp           uint64
	startX        int16
	startY        int16
	destX         int16
	destY         int16
	startAt       int64
	prevAt        int64
	endAt         int64
	power         float64
	dashWalls     []WallRect
	bounds        ArenaBounds
	hitSet        map[uint32]bool
	isTargetAlive func(uint32) bool
}

type ssArrowState struct {
	launched bool
}

// SasukeBehavior implements Sasuke (10000093) matching sasuke_actions.py and SkillTemplate/garage descriptions.
type SasukeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch        uint64
	dotSeq       uint64
	dead         bool
	lastEnergyMS int64

	readyEpoch   uint64
	readyUntilMS int64
	readySkill   uint32

	dashEpoch   uint64
	dashUntilMS int64
	dash        *ssDashState

	formEpoch   uint64
	formUntilMS int64
	sp2UntilMS  int64

	subEpoch   uint64
	subUntilMS int64

	stealthEpoch   uint64
	stealthUntilMS int64

	rSlotNo        uint8
	counterEpoch   uint64
	counterTarget  uint32
	counterUntilMS int64
	counterVecX    int16
	counterVecY    int16

	dots map[uint32]*ssDotState
}

func ssEnergyPower(ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.EnergyAttack > 0 {
			return ctx.EnergyAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			return ctx.Config.Combat.EnergyAtk
		}
	}
	return 288
}

func ssScaleCD(baseMS uint32, ctx *ActorContext) uint32 {
	if ctx != nil && ctx.CDRPct > 0 && baseMS > 0 {
		factor := 1.0 - ctx.CDRPct
		if factor < 0 {
			factor = 0
		}
		eff := uint32(math.Round(float64(baseMS) * factor))
		if eff < 500 && baseMS >= 500 {
			eff = 500
		}
		return eff
	}
	return baseMS
}

func ssDashWalls(ctx *ActorContext) []WallRect {
	if ctx == nil {
		return nil
	}
	if len(ctx.DashWalls) > 0 {
		return ctx.DashWalls
	}
	return ctx.Walls
}

func ssLiveWalls(live *DelayedContext, fallback []WallRect) []WallRect {
	if live != nil && live.DashWalls != nil {
		return live.DashWalls
	}
	return fallback
}

// IsMoveLocked locks movement while winding up E (100ms), Space 2 (50ms), or R2 (50ms), matching Python _speed=0 when self.ready.
func (s *SasukeBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readyUntilMS > nowMS
}

func (s *SasukeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.dotSeq++
	s.dead = false
	s.lastEnergyMS = time.Now().UnixMilli()
	s.readyEpoch++
	s.readyUntilMS = 0
	s.readySkill = 0
	s.dashEpoch++
	s.dashUntilMS = 0
	s.dash = nil
	s.formEpoch++
	s.formUntilMS = 0
	s.sp2UntilMS = 0
	s.subEpoch++
	s.subUntilMS = 0
	s.stealthEpoch++
	s.stealthUntilMS = 0
	s.rSlotNo = 10
	s.counterEpoch++
	s.counterTarget = 0
	s.counterUntilMS = 0
	s.counterVecX = 0
	s.counterVecY = 0
	s.dots = make(map[uint32]*ssDotState)
}

func (s *SasukeBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: ssPassiveBuff,
			InstID:     ssPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		}},
	}
}

func (s *SasukeBehavior) isBusyLocked(now int64) bool {
	return s.readyUntilMS > now || s.dashUntilMS > now || s.dash != nil
}

func (s *SasukeBehavior) activeRSlotLocked() uint8 {
	if s.rSlotNo == 3 || s.rSlotNo == 10 {
		return s.rSlotNo
	}
	return 10
}

func (s *SasukeBehavior) breakStealthLocked(actorID uint32, now int64) ActionResult {
	if s.stealthUntilMS <= now {
		return ActionResult{}
	}
	s.stealthUntilMS = 0
	s.stealthEpoch++
	return ActionResult{
		Buffs: []BuffEvent{
			{Remove: true, TargetID: actorID, TemplateID: ssBuffRInvis, InstID: ssBuffRInvis},
			{TargetID: actorID, CasterID: actorID, TemplateID: ssBuffR2Ward, InstID: ssBuffR2Ward, Stacks: 1, DurationMS: 3000},
		},
	}
}

func (s *SasukeBehavior) interruptLocked(actorID uint32, posX, posY int16, walls []WallRect, bounds ArenaBounds, now int64) ActionResult {
	var res ActionResult
	if s.readyUntilMS > now {
		sk := s.readySkill
		s.readyUntilMS = 0
		s.readySkill = 0
		s.readyEpoch++
		if sk != 0 && actorID != 0 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: actorID, SkillID: sk})
		}
	}
	if s.dashUntilMS > now || s.dash != nil {
		startX, startY := posX, posY
		if s.dash != nil {
			startX, startY = s.dash.startX, s.dash.startY
			if len(walls) == 0 {
				walls = s.dash.dashWalls
			}
			if bounds.Right == 0 {
				bounds = s.dash.bounds
			}
		}
		stopX, stopY := ClearTankLanding(walls, startX, startY, posX, posY, bounds)
		s.dashUntilMS = 0
		s.dashEpoch++
		s.dash = nil
		if actorID != 0 {
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: stopX, DestY: stopY, Speed: 0, MoveType: 5})
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: ssSkillE, InstID: ssSkillE})
		}
	}
	return res
}

func (s *SasukeBehavior) makeDotArea(casterID uint32, px, py int16, targetID uint32, dotTpl uint32, requireBuff bool) AreaHitEvent {
	ev := AreaHitEvent{
		Shape:      "circle",
		Template:   dotTpl,
		TargetID:   targetID,
		StartX:     px,
		StartY:     py,
		DestX:      px,
		DestY:      py,
		Radius:     2000,
		School:     "energy",
		DamageMult: 0.75,
		Periodic:   true,
	}
	if requireBuff {
		ev.RequireTargetBuff = dotTpl
		ev.RequireTargetBuffCaster = casterID
	}
	return ev
}

func ssFindAliveSnap(snaps []ActorPosSnapshot, id uint32) (ActorPosSnapshot, bool) {
	for _, a := range snaps {
		if a.ID == id {
			return a, true
		}
	}
	return ActorPosSnapshot{}, false
}

func (s *SasukeBehavior) igniteTargetsLocked(ctx *ActorContext, targets []uint32, isNPC map[uint32]bool, form bool, chainEndMS int64, visited map[uint32]bool, now int64) ActionResult {
	if ctx == nil || len(targets) == 0 || s.dead {
		return ActionResult{}
	}
	if visited == nil {
		visited = make(map[uint32]bool)
		chainEndMS = now + 12000
	}
	if now >= chainEndMS {
		return ActionResult{}
	}
	if s.dots == nil {
		s.dots = make(map[uint32]*ssDotState)
	}
	dotTpl, sprTpl := ssBuffDotNorm, ssBuffSprNorm
	if form {
		dotTpl, sprTpl = ssBuffDotForm, ssBuffSprForm
	}
	power := ssEnergyPower(ctx)
	casterID := ctx.ActorID
	posX, posY := ctx.PosX, ctx.PosY
	isTargetAlive := ctx.IsTargetAlive
	var out ActionResult

	for _, tid := range targets {
		if tid == 0 || visited[tid] {
			continue
		}
		targetIsNPC := isNPC != nil && isNPC[tid]
		if targetIsNPC {
			if snap, ok := ssFindAliveSnap(ctx.NPCs, tid); ok && (!snap.Alive || snap.Untargetable || snap.IsStructure) {
				continue
			}
		} else {
			if isTargetAlive != nil && !isTargetAlive(tid) {
				continue
			}
			if snap, ok := ssFindAliveSnap(ctx.Actors, tid); ok && !snap.Alive {
				continue
			}
		}
		visited[tid] = true
		durMS := int64(4000)
		if rem := chainEndMS - now; rem < durMS {
			durMS = rem
		}
		if durMS <= 0 {
			continue
		}

		if !targetIsNPC {
			// Remove previous normal/form Amaterasu buffs before applying new ones (matches Python _ignite).
			for _, oldTpl := range []uint32{ssBuffDotNorm, ssBuffSprNorm, ssBuffDotForm, ssBuffSprForm} {
				out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: tid, TemplateID: oldTpl, InstID: oldTpl})
			}
			out.Buffs = append(out.Buffs,
				BuffEvent{TargetID: tid, CasterID: casterID, TemplateID: dotTpl, InstID: dotTpl, Stacks: 1, DurationMS: uint32(durMS)},
				BuffEvent{TargetID: tid, CasterID: casterID, TemplateID: sprTpl, InstID: sprTpl, Stacks: 1, DurationMS: uint32(durMS)},
			)
		}

		s.dotSeq++
		ver := s.dotSeq
		dot := &ssDotState{
			targetID:     tid,
			isNPC:        targetIsNPC,
			chainEndMS:   chainEndMS,
			visited:      visited,
			dotEndMS:     now + durMS,
			nextSpreadMS: now + 250,
			form:         form,
			power:        power,
			version:      ver,
		}
		dot.dotDone[0] = true
		s.dots[tid] = dot

		// Immediate DoT hit at t=0 (no RequireTargetBuff because out.Buffs apply right after out.AreaHits in handler).
		out.AreaHits = append(out.AreaHits, s.makeDotArea(casterID, posX, posY, tid, dotTpl, false))

		// Schedule 3 periodic DoT hits at +1000ms, +2000ms, +3000ms while dot remains valid and target is alive.
		for idx := 1; idx <= 3; idx++ {
			step := idx
			evalDot := func(live *DelayedContext) ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				cur, ok := s.dots[tid]
				if !ok || cur.version != ver || time.Now().UnixMilli() >= cur.dotEndMS || cur.dotDone[step] {
					return ActionResult{}
				}
				if cur.isNPC {
					if live != nil && len(live.NPCs) > 0 {
						if snap, found := ssFindAliveSnap(live.NPCs, tid); !found || !snap.Alive {
							delete(s.dots, tid)
							return ActionResult{}
						}
					}
				} else if isTargetAlive != nil && !isTargetAlive(tid) {
					delete(s.dots, tid)
					return ActionResult{}
				}
				cur.dotDone[step] = true
				ax, ay := posX, posY
				if live != nil {
					ax, ay = live.PosX, live.PosY
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{s.makeDotArea(casterID, ax, ay, tid, dotTpl, !cur.isNPC)},
				}
			}
			out.Delayed = append(out.Delayed, DelayedAction{
				DelayMS: 1000 * step,
				Run: func() ActionResult {
					return evalDot(nil)
				},
				RunEx: func(live *DelayedContext) ActionResult {
					return evalDot(live)
				},
			})
		}
	}
	return out
}

func (s *SasukeBehavior) makeIgniteCallback(ignCtx *ActorContext, form, isMonsters bool) func([]uint32) ActionResult {
	return func(ids []uint32) ActionResult {
		if len(ids) == 0 {
			return ActionResult{}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		var npcMap map[uint32]bool
		if isMonsters {
			npcMap = make(map[uint32]bool, len(ids))
			for _, id := range ids {
				npcMap[id] = true
			}
		}
		return s.igniteTargetsLocked(ignCtx, ids, npcMap, form, 0, nil, time.Now().UnixMilli())
	}
}

func (s *SasukeBehavior) buildEDashAreaHit(d *ssDashState) AreaHitEvent {
	return AreaHitEvent{
		Shape:      "rect",
		Template:   ssSkillE,
		StartX:     d.startX,
		StartY:     d.startY,
		DestX:      d.destX,
		DestY:      d.destY,
		HalfWidth:  0,     // ExactCenter=false expands segment by HitboxRadius (36px), matching Python actor_contact
		ExactCenter: false,
		School:     "energy",
		DamageMult: 2.06,
		HitSet:     d.hitSet,
		OnHitBuffs: []uint32{ssBuffEHit},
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
				MPGain:       int32(20 * hitCount),
				HealSelfFlat: int32(math.Round(d.power * float64(hitCount))),
			}
		},
		OnAreaHitTargets:  s.makeIgniteCallback(&ActorContext{ActorID: d.actorID, PosX: d.destX, PosY: d.destY, EnergyAttack: d.power, IsTargetAlive: d.isTargetAlive}, false, false),
		OnAreaHitMonsters: s.makeIgniteCallback(&ActorContext{ActorID: d.actorID, PosX: d.destX, PosY: d.destY, EnergyAttack: d.power, IsTargetAlive: d.isTargetAlive}, false, true),
	}
}

func (s *SasukeBehavior) runDashStep(d *ssDashState, live *DelayedContext, now int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d == nil || s.dash != d || s.dead || s.epoch != d.ep || s.dashEpoch != d.dEp {
		return ActionResult{}
	}
	if live != nil && live.Controlled {
		return s.interruptLocked(d.actorID, live.PosX, live.PosY, ssLiveWalls(live, d.dashWalls), live.Bounds, now)
	}
	dur := float64(d.endAt - d.startAt)
	prevFrac, currFrac := 0.0, 1.0
	if dur > 0 {
		prevFrac = math.Max(0, math.Min(1, float64(d.prevAt-d.startAt)/dur))
		currFrac = math.Max(0, math.Min(1, float64(now-d.startAt)/dur))
	}
	prevX := int16(math.Round(float64(d.startX) + float64(d.destX-d.startX)*prevFrac))
	prevY := int16(math.Round(float64(d.startY) + float64(d.destY-d.startY)*prevFrac))
	currX := int16(math.Round(float64(d.startX) + float64(d.destX-d.startX)*currFrac))
	currY := int16(math.Round(float64(d.startY) + float64(d.destY-d.startY)*currFrac))
	segDestX, segDestY := currX, currY
	var segLen float64
	if currX == prevX && currY == prevY {
		segDestX, segDestY = d.destX, d.destY
	} else {
		segLen = math.Hypot(float64(currX-prevX), float64(currY-prevY))
	}

	stepHit := s.buildEDashAreaHit(&ssDashState{
		actorID:       d.actorID,
		startX:        prevX,
		startY:        prevY,
		destX:         segDestX,
		destY:         segDestY,
		power:         d.power,
		hitSet:        d.hitSet,
		isTargetAlive: d.isTargetAlive,
	})
	stepHit.Radius = segLen

	var npcsSnap []ActorPosSnapshot
	if live != nil {
		npcsSnap = live.NPCs
	}
	ignCtx := &ActorContext{
		ActorID:       d.actorID,
		PosX:          currX,
		PosY:          currY,
		EnergyAttack:  d.power,
		IsTargetAlive: d.isTargetAlive,
		NPCs:          npcsSnap,
	}
	stepHit.OnAreaHitTargets = s.makeIgniteCallback(ignCtx, false, false)
	stepHit.OnAreaHitMonsters = s.makeIgniteCallback(ignCtx, false, true)

	res := ActionResult{
		AreaHits: []AreaHitEvent{stepHit},
	}
	if now >= d.endAt {
		s.dash = nil
		s.dashUntilMS = 0
		res.Buffs = []BuffEvent{{Remove: true, TargetID: d.actorID, TemplateID: ssSkillE, InstID: ssSkillE}}
		return res
	}
	d.prevAt = now
	rem := int(d.endAt - now)
	if rem > 20 {
		rem = 20
	}
	if rem < 1 {
		rem = 1
	}
	res.Delayed = []DelayedAction{{
		DelayMS: rem,
		Run: func() ActionResult {
			return s.runDashStep(d, nil, time.Now().UnixMilli())
		},
		RunEx: func(nextLive *DelayedContext) ActionResult {
			return s.runDashStep(d, nextLive, time.Now().UnixMilli())
		},
	}}
	return res
}

func (s *SasukeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dead {
		return ActionResult{}
	}
	var res ActionResult

	// 1. Passive MP regen: +2 MP per 1000ms (XML iMpRecover: 2)
	if s.lastEnergyMS == 0 {
		s.lastEnergyMS = nowMs
	} else if nowMs-s.lastEnergyMS >= 1000 {
		s.lastEnergyMS = nowMs
		res.MPGain = 2
	}

	// 2. Hard CC interrupt on windup (readySkill) or active E dash
	if ctx != nil && ctx.Controlled {
		intRes := s.interruptLocked(ctx.ActorID, ctx.PosX, ctx.PosY, ssDashWalls(ctx), ctx.Bounds, nowMs)
		res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		res.Moves = append(res.Moves, intRes.Moves...)
		res.Buffs = append(res.Buffs, intRes.Buffs...)
	} else {
		if s.readyUntilMS > 0 && nowMs >= s.readyUntilMS {
			s.readyUntilMS = 0
			s.readySkill = 0
		}
		if s.dashUntilMS > 0 && nowMs >= s.dashUntilMS {
			s.dashUntilMS = 0
		}
	}

	// 3. R1 natural 4s expiry without triggering substitution -> buff 368408
	if s.subUntilMS > 0 && nowMs >= s.subUntilMS {
		s.subUntilMS = 0
		s.subEpoch++
		if ctx != nil && ctx.ActorID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffRDisappear, InstID: ssBuffRDisappear, Stacks: 1, DurationMS: 700,
			})
		}
	}

	// 4. R1 stealth natural 3s expiry -> 3-hit direct damage ward 368414
	if s.stealthUntilMS > 0 && nowMs >= s.stealthUntilMS {
		s.stealthUntilMS = 0
		s.stealthEpoch++
		if ctx != nil && ctx.ActorID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffR2Ward, InstID: ssBuffR2Ward, Stacks: 1, DurationMS: 3000,
			})
		}
	}

	// 5. R2 counter window natural 3s expiry -> swap slot 10/3 back to R1 (preserving R1 CD)
	if s.counterUntilMS > 0 && nowMs >= s.counterUntilMS {
		s.counterUntilMS = 0
		s.counterTarget = 0
		s.counterEpoch++
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo: s.activeRSlotLocked(), SkillID: ssSkillR, CooldownMS: 0, PreserveCooldown: true,
		})
	}

	// 6. Susanoo form natural 8s expiry -> swap slot 0 & 2 back cleanly (preserving cooldowns)
	if s.formUntilMS > 0 && nowMs >= s.formUntilMS {
		s.formUntilMS = 0
		s.formEpoch++
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo: 0, SkillID: ssBasicNormal, CooldownMS: 0, PreserveCooldown: true,
		})
		if s.sp2UntilMS > 0 {
			s.sp2UntilMS = 0
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo: 2, SkillID: ssSkillSpace, CooldownMS: 0, PreserveCooldown: true,
			})
		}
	}

	// 7. Amaterasu DoT Cleanse cleanup & 144px live-position spreading (250ms, then every 900ms; form=true includes NPCs both ways)
	if ctx != nil && len(s.dots) > 0 {
		for tid, dot := range s.dots {
			if nowMs >= dot.dotEndMS {
				delete(s.dots, tid)
				continue
			}
			dotTpl := ssBuffDotNorm
			if dot.form {
				dotTpl = ssBuffDotForm
			}
			if ctx.HasBuffFrom != nil && !dot.isNPC && !ctx.HasBuffFrom(tid, dotTpl, ctx.ActorID) {
				delete(s.dots, tid)
				continue
			}
			var victim *ActorPosSnapshot
			if dot.isNPC {
				for i := range ctx.NPCs {
					if ctx.NPCs[i].ID == tid {
						victim = &ctx.NPCs[i]
						break
					}
				}
			} else {
				for i := range ctx.Actors {
					if ctx.Actors[i].ID == tid {
						victim = &ctx.Actors[i]
						break
					}
				}
			}
			if victim != nil && !victim.Alive {
				delete(s.dots, tid)
				continue
			}
			if victim != nil && nowMs >= dot.nextSpreadMS && dot.nextSpreadMS < dot.dotEndMS {
				next := dot.nextSpreadMS + 900
				if next >= dot.dotEndMS {
					dot.nextSpreadMS = dot.dotEndMS + 1
				} else {
					dot.nextSpreadMS = next
				}
				var spreadTargets []uint32
				spreadNPC := make(map[uint32]bool)
				for _, cand := range ctx.Actors {
					if !cand.Alive || cand.Camp == ctx.Camp || cand.Untargetable || cand.ID == tid || dot.visited[cand.ID] {
						continue
					}
					if math.Hypot(float64(cand.X-victim.X), float64(cand.Y-victim.Y)) <= 144 {
						spreadTargets = append(spreadTargets, cand.ID)
					}
				}
				if dot.form {
					for _, cand := range ctx.NPCs {
						if !cand.Alive || cand.Camp == ctx.Camp || cand.Untargetable || cand.IsStructure || cand.ID == tid || dot.visited[cand.ID] {
							continue
						}
						if math.Hypot(float64(cand.X-victim.X), float64(cand.Y-victim.Y)) <= 144 {
							spreadTargets = append(spreadTargets, cand.ID)
							spreadNPC[cand.ID] = true
						}
					}
				}
				if len(spreadTargets) > 0 {
					spRes := s.igniteTargetsLocked(ctx, spreadTargets, spreadNPC, dot.form, dot.chainEndMS, dot.visited, nowMs)
					res.Buffs = append(res.Buffs, spRes.Buffs...)
					res.AreaHits = append(res.AreaHits, spRes.AreaHits...)
					res.Delayed = append(res.Delayed, spRes.Delayed...)
				}
			}
		}
	}

	return res
}

func (s *SasukeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ctx == nil || s.dead {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	if s.isBusyLocked(now) {
		return ActionResult{}
	}
	canBypassCD := (slotNo == 2 && s.sp2UntilMS > now) || ((slotNo == 3 || slotNo == 10) && s.counterUntilMS > now)
	if !canBypassCD && ctx.SlotOnCD {
		return ActionResult{}
	}

	epoch := s.epoch
	inForm := s.formUntilMS > now
	power := ssEnergyPower(ctx)
	dashWalls := ssDashWalls(ctx)

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		brk := s.breakStealthLocked(ctx.ActorID, now)
		skill := ssBasicNormal
		// Python shoot(): iFlyRange / iLifeTime * 1000 => 408/0.7s=583, 408/0.6s=680
		speed := int16(583)
		if inForm {
			skill = ssBasicForm
			speed = 680
		}
		fireMS := ctx.FireIntervalMS
		if fireMS == 0 {
			if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
				fireMS = uint32(ctx.Config.FireRateMS)
			} else {
				fireMS = 950
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, true)
		return ActionResult{
			Buffs: brk.Buffs,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       skill,
				CooldownMS:    fireMS,
				ExactCooldown: true,
			}},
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
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		brk := s.breakStealthLocked(ctx.ActorID, now)
		initX, initY := ctx.PosX, ctx.PosY
		initTX, initTY := Aimed(initX, initY, destX, destY, 432, true)
		initLX, initLY := ClearTankLanding(dashWalls, initX, initY, initTX, initTY, ctx.Bounds)

		s.readyEpoch++
		rEpoch := s.readyEpoch
		s.readyUntilMS = now + 100
		s.readySkill = ssSkillE

		actorID := ctx.ActorID
		bounds := ctx.Bounds
		isTargetAlive := ctx.IsTargetAlive

		startEDash := func(live *DelayedContext) ActionResult {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.dead || s.epoch != epoch || s.readyEpoch != rEpoch {
				return ActionResult{}
			}
			execNow := time.Now().UnixMilli()
			liveX, liveY := initX, initY
			walls := ssLiveWalls(live, dashWalls)
			bnds := bounds
			if live != nil {
				liveX, liveY = live.PosX, live.PosY
				bnds = live.Bounds
				if live.Controlled {
					return s.interruptLocked(actorID, liveX, liveY, walls, bnds, execNow)
				}
			}
			s.readyUntilMS = 0
			s.readySkill = 0

			tx, ty := Aimed(liveX, liveY, destX, destY, 432, true)
			lx, ly := ClearTankLanding(walls, liveX, liveY, tx, ty, bnds)
			dist := math.Hypot(float64(lx-liveX), float64(ly-liveY))
			if dist <= 0 || (lx == liveX && ly == liveY) {
				return ActionResult{
					Skills: []SkillEvent{{Template: ssSkillE, StartX: liveX, StartY: liveY, DestX: lx, DestY: ly, Ready: 0}},
				}
			}
			scaledSpd := float64(GetGamePace().ScaleDashSpeed(960))
			if scaledSpd < 1 {
				scaledSpd = 960
			}
			durMS := int(math.Max(50, math.Round(dist/scaledSpd*1000.0)))
			s.dashEpoch++
			dEp := s.dashEpoch
			s.dashUntilMS = execNow + int64(durMS)
			dashState := &ssDashState{
				actorID:       actorID,
				ep:            epoch,
				dEp:           dEp,
				startX:        liveX,
				startY:        liveY,
				destX:         lx,
				destY:         ly,
				startAt:       execNow,
				prevAt:        execNow,
				endAt:         execNow + int64(durMS),
				power:         power,
				dashWalls:     walls,
				bounds:        bnds,
				hitSet:        make(map[uint32]bool),
				isTargetAlive: isTargetAlive,
			}
			s.dash = dashState

			stepDelay := 20
			if durMS < stepDelay {
				stepDelay = durMS
			}
			return ActionResult{
				Skills: []SkillEvent{{Template: ssSkillE, StartX: liveX, StartY: liveY, DestX: lx, DestY: ly, Ready: 0}},
				Moves:  []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 3}},
				Buffs:  []BuffEvent{{TargetID: actorID, CasterID: actorID, TemplateID: ssSkillE, InstID: ssSkillE, Stacks: 1, DurationMS: uint32(durMS)}},
				Delayed: []DelayedAction{{
					DelayMS: stepDelay,
					Run: func() ActionResult {
						return s.runDashStep(dashState, nil, time.Now().UnixMilli())
					},
					RunEx: func(stepLive *DelayedContext) ActionResult {
						return s.runDashStep(dashState, stepLive, time.Now().UnixMilli())
					},
				}},
			}
		}

		return ActionResult{
			Buffs: brk.Buffs,
			Skills: []SkillEvent{{
				Template: ssSkillE,
				StartX:   initX,
				StartY:   initY,
				DestX:    initLX,
				DestY:    initLY,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        1,
				SkillID:       ssSkillE,
				CooldownMS:    ssScaleCD(6000, ctx),
				ExactCooldown: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					return startEDash(nil)
				},
				RunEx: func(live *DelayedContext) ActionResult {
					return startEDash(live)
				},
			}},
		}

	case 2:
		if s.sp2UntilMS > now {
			if ctx.Bounds.Right > ctx.Bounds.Left && ctx.Bounds.Bottom > ctx.Bounds.Top {
				if destX < ctx.Bounds.Left || destX > ctx.Bounds.Right || destY < ctx.Bounds.Top || destY > ctx.Bounds.Bottom {
					return ActionResult{}
				}
			}
			if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 600 {
				return ActionResult{}
			}
			brk := s.breakStealthLocked(ctx.ActorID, now)
			s.sp2UntilMS = 0
			px, py := destX, destY

			s.readyEpoch++
			rEpoch := s.readyEpoch
			s.readyUntilMS = now + 50
			s.readySkill = ssSkillSp2

			arrow := &ssArrowState{}
			actorID := ctx.ActorID
			initX, initY := ctx.PosX, ctx.PosY
			camp := ctx.Camp
			isTargetAlive := ctx.IsTargetAlive

			evalSp2Launch := func(live *DelayedContext) ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.dead || s.epoch != epoch || s.readyEpoch != rEpoch {
					return ActionResult{}
				}
				lx, ly := initX, initY
				if live != nil {
					lx, ly = live.PosX, live.PosY
					if live.Controlled {
						return s.interruptLocked(actorID, lx, ly, ssLiveWalls(live, dashWalls), live.Bounds, time.Now().UnixMilli())
					}
				}
				s.readyUntilMS = 0
				s.readySkill = 0
				arrow.launched = true
				return ActionResult{
					Skills: []SkillEvent{{
						Template: ssSkillSp2,
						StartX:   lx,
						StartY:   ly,
						DestX:    px,
						DestY:    py,
						Ready:    0,
					}},
					Objects: []ObjectEvent{
						{Template: ssSkillSp2, PosX: px, PosY: py, Camp: camp, OwnerID: actorID, ObjectKind: 4, DestroyOnExpire: false, LifeMS: 500},
						{Template: ssObjSp2Warn, PosX: px, PosY: py, Camp: camp, OwnerID: actorID, ObjectKind: 4, DestroyOnExpire: false, LifeMS: 800},
					},
				}
			}

			buffs := append(brk.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: ssBuffSpRdy2, InstID: ssBuffSpRdy2})
			return ActionResult{
				BypassCooldown: true,
				BypassMPCost:   true,
				Skills: []SkillEvent{{
					Template: ssSkillSp2,
					StartX:   initX,
					StartY:   initY,
					DestX:    px,
					DestY:    py,
					Ready:    1,
				}},
				Buffs: buffs,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           2,
					SkillID:          ssSkillSpace,
					CooldownMS:       0,
					PreserveCooldown: true,
				}},
				Delayed: []DelayedAction{
					{
						DelayMS: 50,
						Run:     func() ActionResult { return evalSp2Launch(nil) },
						RunEx:   func(live *DelayedContext) ActionResult { return evalSp2Launch(live) },
					},
					{
						DelayMS: 550,
						Run: func() ActionResult {
							s.mu.Lock()
							defer s.mu.Unlock()
							if s.epoch != epoch || !arrow.launched {
								return ActionResult{}
							}
							return ActionResult{
								Objects: []ObjectEvent{
									{Template: ssObjSp2Art1, PosX: px, PosY: py, Camp: camp, OwnerID: actorID, ObjectKind: 4, DestroyOnExpire: false, LifeMS: 1000},
									{Template: ssObjSp2Art2, PosX: px, PosY: py, Camp: camp, OwnerID: actorID, ObjectKind: 4, DestroyOnExpire: false, LifeMS: 300},
								},
							}
						},
					},
					{
						DelayMS: 850,
						Run: func() ActionResult {
							s.mu.Lock()
							defer s.mu.Unlock()
							if s.epoch != epoch || !arrow.launched {
								return ActionResult{}
							}
							ignCtx := &ActorContext{
								ActorID:       actorID,
								PosX:          px,
								PosY:          py,
								EnergyAttack:  power,
								IsTargetAlive: isTargetAlive,
							}
							return ActionResult{
								AreaHits: []AreaHitEvent{{
									Shape:             "circle",
									Template:          ssSkillSp2,
									StartX:            px,
									StartY:            py,
									DestX:             px,
									DestY:             py,
									Radius:            192,
									ExactCenter:       true,
									School:            "energy",
									DamageMult:        3.87,
									OnAreaHitTargets:  s.makeIgniteCallback(ignCtx, false, false),
									OnAreaHitMonsters: s.makeIgniteCallback(ignCtx, false, true),
								}},
							}
						},
						RunEx: func(live *DelayedContext) ActionResult {
							s.mu.Lock()
							defer s.mu.Unlock()
							if s.epoch != epoch || !arrow.launched {
								return ActionResult{}
							}
							var sp2NPCs []ActorPosSnapshot
							if live != nil {
								sp2NPCs = live.NPCs
							}
							ignCtx := &ActorContext{
								ActorID:       actorID,
								PosX:          px,
								PosY:          py,
								EnergyAttack:  power,
								IsTargetAlive: isTargetAlive,
								NPCs:          sp2NPCs,
							}
							return ActionResult{
								AreaHits: []AreaHitEvent{{
									Shape:             "circle",
									Template:          ssSkillSp2,
									StartX:            px,
									StartY:            py,
									DestX:             px,
									DestY:             py,
									Radius:            192,
									ExactCenter:       true,
									School:            "energy",
									DamageMult:        3.87,
									OnAreaHitTargets:  s.makeIgniteCallback(ignCtx, false, false),
									OnAreaHitMonsters: s.makeIgniteCallback(ignCtx, false, true),
								}},
							}
						},
					},
				},
			}
		}

		if ctx.HasMP && ctx.MP < 100 {
			return ActionResult{}
		}
		brk := s.breakStealthLocked(ctx.ActorID, now)
		s.formEpoch++
		fEpoch := s.formEpoch
		s.formUntilMS = now + 8000
		s.sp2UntilMS = now + 8000

		buffs := append(brk.Buffs,
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssSkillSpace, InstID: ssSkillSpace, Stacks: 1, DurationMS: 8000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffSpRed, InstID: ssBuffSpRed, Stacks: 1, DurationMS: 8000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffSpRdy2, InstID: ssBuffSpRdy2, Stacks: 1, DurationMS: 8000},
		)

		return ActionResult{
			Skills: []SkillEvent{{
				Template: ssSkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        2,
				SkillID:       ssSkillSpace,
				CooldownMS:    ssScaleCD(20000, ctx),
				ExactCooldown: true,
				ServerOnly:    true,
			}},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: ssBasicForm, CooldownMS: 0, PreserveCooldown: true, KeepServerCooldown: true},
				{SlotNo: 2, SkillID: ssSkillSp2, CooldownMS: 0, KeepServerCooldown: true},
			},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    ssSkillSpace,
				StartX:      ctx.PosX,
				StartY:      ctx.PosY,
				DestX:       ctx.PosX,
				DestY:       ctx.PosY,
				Radius:      192,
				ExactCenter: true,
				School:      "energy",
				DamageMult:  2.46,
				OnHitBuffs:        []uint32{ssBuffSpMark, ssBuffSpSlow},
				OnAreaHitTargets:  s.makeIgniteCallback(ctx, false, false),
				OnAreaHitMonsters: s.makeIgniteCallback(ctx, false, true),
			}},
			Delayed: []DelayedAction{{
				DelayMS: 8000,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch || s.formEpoch != fEpoch || s.formUntilMS == 0 {
						return ActionResult{}
					}
					s.formUntilMS = 0
					swaps := []SlotSwapEvent{{SlotNo: 0, SkillID: ssBasicNormal, CooldownMS: 0, PreserveCooldown: true}}
					if s.sp2UntilMS > 0 {
						s.sp2UntilMS = 0
						swaps = append(swaps, SlotSwapEvent{SlotNo: 2, SkillID: ssSkillSpace, CooldownMS: 0, PreserveCooldown: true})
					}
					return ActionResult{SlotSwaps: swaps}
				},
			}},
		}

	case 3, 10:
		if s.counterUntilMS > now && s.counterTarget != 0 {
			cTarget := s.counterTarget
			if targetID != 0 && targetID != cTarget {
				return ActionResult{}
			}
			// Verify live target snapshot at cast time (alive, visible, enemy, <=720px, marked by 368405)
			tX, tY := destX, destY
			if len(ctx.Actors) > 0 {
				var snap *ActorPosSnapshot
				for i := range ctx.Actors {
					if ctx.Actors[i].ID == cTarget {
						snap = &ctx.Actors[i]
						break
					}
				}
				if snap == nil || !snap.Alive || snap.Camp == ctx.Camp || snap.Untargetable {
					return ActionResult{}
				}
				if math.Hypot(float64(snap.X-ctx.PosX), float64(snap.Y-ctx.PosY)) > 720 {
					return ActionResult{}
				}
				tX, tY = snap.X, snap.Y
			}
			if ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(cTarget, ssBuffRCounter, ctx.ActorID) {
				return ActionResult{}
			}

			brk := s.breakStealthLocked(ctx.ActorID, now)
			s.counterUntilMS = 0
			s.counterTarget = 0
			s.counterEpoch++

			initTX, initTY := tX, tY
			vecX, vecY := s.counterVecX, s.counterVecY
			initStartX, initStartY := ctx.PosX, ctx.PosY
			calcBehind := func(sx, sy, tx, ty int16, walls []WallRect, bnds ArenaBounds) (int16, int16) {
				dx, dy := float64(vecX), float64(vecY)
				vLen := math.Hypot(dx, dy)
				if vLen == 0 {
					dx, dy = float64(tx-sx), float64(ty-sy)
					vLen = math.Hypot(dx, dy)
				}
				if vLen == 0 {
					dx, dy, vLen = 1, 0, 1
				}
				rawBX := int16(math.Round(float64(tx) - 72.0*dx/vLen))
				rawBY := int16(math.Round(float64(ty) - 72.0*dy/vLen))
				return ClearTankLanding(walls, sx, sy, rawBX, rawBY, bnds)
			}
			initLX, initLY := calcBehind(initStartX, initStartY, initTX, initTY, dashWalls, ctx.Bounds)

			s.readyEpoch++
			rEpoch := s.readyEpoch
			s.readyUntilMS = now + 50
			rSlot := s.activeRSlotLocked()
			s.readySkill = ssSkillR2

			actorID := ctx.ActorID
			bounds := ctx.Bounds
			isTargetAlive := ctx.IsTargetAlive

			evalR2 := func(live *DelayedContext) ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.dead || s.epoch != epoch || s.readyEpoch != rEpoch {
					return ActionResult{}
				}
				startX, startY := initStartX, initStartY
				walls := ssLiveWalls(live, dashWalls)
				bnds := bounds
				if live != nil {
					startX, startY = live.PosX, live.PosY
					bnds = live.Bounds
					if live.Controlled {
						return s.interruptLocked(actorID, startX, startY, walls, bnds, time.Now().UnixMilli())
					}
				}
				s.readyUntilMS = 0
				s.readySkill = 0

				liveTX, liveTY := initTX, initTY
				if live != nil && len(live.Actors) > 0 {
					snap, ok := ssFindAliveSnap(live.Actors, cTarget)
					if !ok || !snap.Alive || snap.Untargetable {
						return ActionResult{
							Skills: []SkillEvent{{
								Template: ssSkillR2,
								TargetID: cTarget,
								StartX:   startX,
								StartY:   startY,
								DestX:    startX,
								DestY:    startY,
								Ready:    0,
							}},
						}
					}
					liveTX, liveTY = snap.X, snap.Y
				} else if isTargetAlive != nil && !isTargetAlive(cTarget) {
					return ActionResult{
						Skills: []SkillEvent{{
							Template: ssSkillR2,
							TargetID: cTarget,
							StartX:   startX,
							StartY:   startY,
							DestX:    startX,
							DestY:    startY,
							Ready:    0,
						}},
					}
				}
				lx, ly := calcBehind(startX, startY, liveTX, liveTY, walls, bnds)
				return ActionResult{
					MPGain: 30,
					Skills: []SkillEvent{{
						Template: ssSkillR2,
						TargetID: cTarget,
						StartX:   startX,
						StartY:   startY,
						DestX:    lx,
						DestY:    ly,
						Ready:    0,
					}},
					Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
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
						OnHitBuffs: []uint32{ssBuffR2Lift, ssBuffR2Mark},
						OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
							s.mu.Lock()
							defer s.mu.Unlock()
							ignCtx := &ActorContext{
								ActorID:       actorID,
								PosX:          lx,
								PosY:          ly,
								EnergyAttack:  power,
								IsTargetAlive: isTargetAlive,
							}
							return s.igniteTargetsLocked(ignCtx, hitTargets, nil, false, 0, nil, time.Now().UnixMilli())
						},
					}},
					Buffs: []BuffEvent{
						{TargetID: actorID, CasterID: actorID, TemplateID: ssBuffR2Speed, InstID: ssBuffR2Speed, Stacks: 1, DurationMS: 3000},
					},
				}
			}

			buffs := append(brk.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: ssBuffR2Ready, InstID: ssBuffR2Ready})
			return ActionResult{
				BypassCooldown: true,
				BypassMPCost:   true,
				Skills: []SkillEvent{{
					Template: ssSkillR2,
					TargetID: cTarget,
					StartX:   initStartX,
					StartY:   initStartY,
					DestX:    initLX,
					DestY:    initLY,
					Ready:    1,
				}},
				Buffs: buffs,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           rSlot,
					SkillID:          ssSkillR,
					CooldownMS:       0,
					PreserveCooldown: true,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					Run:     func() ActionResult { return evalR2(nil) },
					RunEx:   func(live *DelayedContext) ActionResult { return evalR2(live) },
				}},
			}
		}

		s.rSlotNo = slotNo
		brk := s.breakStealthLocked(ctx.ActorID, now)
		s.subEpoch++
		subEp := s.subEpoch
		s.subUntilMS = now + 4000
		buffs := append(brk.Buffs,
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssSkillR, InstID: ssSkillR, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffRSlowImm, InstID: ssBuffRSlowImm, Stacks: 1, DurationMS: 4000},
		)
		return ActionResult{
			Skills: []SkillEvent{{
				Template: ssSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       ssSkillR,
				CooldownMS:    ssScaleCD(8000, ctx),
				ExactCooldown: true,
			}},
			Buffs: buffs,
			Delayed: []DelayedAction{{
				DelayMS: 4000,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.dead || s.epoch != epoch || s.subEpoch != subEp || s.subUntilMS == 0 {
						return ActionResult{}
					}
					s.subUntilMS = 0
					return ActionResult{
						Buffs: []BuffEvent{{
							TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffRDisappear, InstID: ssBuffRDisappear, Stacks: 1, DurationMS: 700,
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (s *SasukeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != ssBasicForm || ctx == nil || targetID == 0 || ctx.AttackerDead {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dead {
		return ActionResult{}
	}
	var npcMap map[uint32]bool
	if ctx.NonTankTarget {
		npcMap = map[uint32]bool{targetID: true}
	}
	return s.igniteTargetsLocked(ctx, []uint32{targetID}, npcMap, true, 0, nil, time.Now().UnixMilli())
}

func (s *SasukeBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if ctx.Killed {
		intRes := s.interruptLocked(ctx.ActorID, ctx.PosX, ctx.PosY, ssDashWalls(ctx), ctx.Bounds, time.Now().UnixMilli())
		var swaps []SlotSwapEvent
		if s.formUntilMS > 0 {
			swaps = append(swaps, SlotSwapEvent{SlotNo: 0, SkillID: ssBasicNormal, CooldownMS: 0, PreserveCooldown: true})
		}
		if s.sp2UntilMS > 0 {
			swaps = append(swaps, SlotSwapEvent{SlotNo: 2, SkillID: ssSkillSpace, CooldownMS: 0, PreserveCooldown: true})
		}
		if s.counterUntilMS > 0 {
			swaps = append(swaps, SlotSwapEvent{SlotNo: s.activeRSlotLocked(), SkillID: ssSkillR, CooldownMS: 0, PreserveCooldown: true})
		}
		s.epoch++
		s.dead = true
		s.readyEpoch++
		s.readyUntilMS = 0
		s.readySkill = 0
		s.dashEpoch++
		s.dashUntilMS = 0
		s.dash = nil
		s.formEpoch++
		s.formUntilMS = 0
		s.sp2UntilMS = 0
		s.subEpoch++
		s.subUntilMS = 0
		s.stealthEpoch++
		s.stealthUntilMS = 0
		s.counterEpoch++
		s.counterTarget = 0
		s.counterUntilMS = 0
		s.dots = make(map[uint32]*ssDotState)
		return ActionResult{
			SkillStops: intRes.SkillStops,
			Moves:      intRes.Moves,
			Buffs:      intRes.Buffs,
			SlotSwaps:  swaps,
		}
	}

	if s.dead || isSkill || damage <= 0 || attackerID == 0 || attackerID == ctx.ActorID {
		return ActionResult{}
	}
	if len(ctx.Actors) > 0 {
		if _, isTank := ssFindAliveSnap(ctx.Actors, attackerID); !isTank {
			return ActionResult{}
		}
	}
	now := time.Now().UnixMilli()
	if s.subUntilMS <= now {
		return ActionResult{}
	}

	epoch := s.epoch
	s.subUntilMS = 0
	s.subEpoch++
	s.counterEpoch++
	cEp := s.counterEpoch
	s.stealthEpoch++
	stEp := s.stealthEpoch
	s.counterTarget = attackerID
	s.counterUntilMS = now + 3000
	s.stealthUntilMS = now + 3000

	vx, vy := ctx.PosX-ctx.TargetX, ctx.PosY-ctx.TargetY
	if vx == 0 && vy == 0 {
		vx = 1
	}
	s.counterVecX, s.counterVecY = vx, vy
	cloneX, cloneY := ctx.PosX, ctx.PosY
	rSlot := s.activeRSlotLocked()

	return ActionResult{
		CooldownPcts: []CooldownPctEvent{{SlotNo: 1, SkillID: ssSkillE, Factor: 0.25}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             rSlot,
			SkillID:            ssSkillR2,
			CooldownMS:         0,
			KeepServerCooldown: true,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: ssSkillR, InstID: ssSkillR},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: ssBuffRSlowImm, InstID: ssBuffRSlowImm},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffRDisappear, InstID: ssBuffRDisappear, Stacks: 1, DurationMS: 700},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffRInvis, InstID: ssBuffRInvis, Stacks: 1, DurationMS: 3000},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ssBuffR2Ready, InstID: ssBuffR2Ready, Stacks: 1, DurationMS: 3000},
			{TargetID: attackerID, CasterID: ctx.ActorID, TemplateID: ssBuffRCounter, InstID: ssBuffRCounter, Stacks: 1, DurationMS: 3000},
		},
		Objects: []ObjectEvent{{
			Template:        ssObjRClone,
			PosX:            cloneX,
			PosY:            cloneY,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			ObjectKind:      5,
			DestroyOnExpire: true,
			LifeMS:          3000,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 3000,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.dead || s.epoch != epoch {
					return ActionResult{}
				}
				var out ActionResult
				out.Skills = []SkillEvent{{
					Template: ssSkillRClnEnd,
					StartX:   cloneX,
					StartY:   cloneY,
					DestX:    cloneX,
					DestY:    cloneY,
				}}
				if s.stealthEpoch == stEp && s.stealthUntilMS > 0 {
					s.stealthUntilMS = 0
					out.Buffs = append(out.Buffs, BuffEvent{
						TargetID:   ctx.ActorID,
						CasterID:   ctx.ActorID,
						TemplateID: ssBuffR2Ward,
						InstID:     ssBuffR2Ward,
						Stacks:     1,
						DurationMS: 3000,
					})
				}
				if s.counterEpoch == cEp && s.counterUntilMS > 0 {
					s.counterUntilMS = 0
					s.counterTarget = 0
					out.SlotSwaps = append(out.SlotSwaps, SlotSwapEvent{
						SlotNo:           rSlot,
						SkillID:          ssSkillR,
						CooldownMS:       0,
						PreserveCooldown: true,
					})
				}
				return out
			},
		}},
	}
}
