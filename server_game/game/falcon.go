package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

const (
	flTankID uint32 = 10000104

	flBasicAttack uint32 = 379100
	flBuffPrec1   uint32 = 379111
	flBuffPrec2   uint32 = 379121
	flBuffPrec3   uint32 = 379122
	flBuffPrecMax uint32 = 379113
	flBuffReload  uint32 = 379114

	flSkillE       uint32 = 379201
	flBuffEDash    uint32 = 379202
	flBuffEEnh1    uint32 = 379203
	flBuffEEnh2    uint32 = 379204
	flBuffEEnh3    uint32 = 379206
	flBuffEDash2   uint32 = 379207
	flBasicEnh     uint32 = 379211
	flBuffEnhProc  uint32 = 379212
	flSkillSpace   uint32 = 379301
	flBuffSpMark1  uint32 = 379302
	flBuffSpMark2  uint32 = 379303
	flObjSpMine0   uint32 = 379321
	flSkillR       uint32 = 379401
	flObjRadar     uint32 = 379402
	flBuffRadarRev uint32 = 379411
	flBuffRadarVul uint32 = 379412
)

func init() {
	RegisterTankBehavior(flTankID, func() ActorBehavior {
		return &FalconBehavior{}
	})
}

type flMarkState struct {
	index    int
	expireAt int64
}

type flRadarState struct {
	posX       int16
	posY       int16
	nextPulse  int64
	expireAt   int64
}

// FalconBehavior implements Falcon (10000104) matching falcon_actions.py.
type FalconBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	mp             int32
	enhanced       int
	precisionCount int
	precisionExpAt int64

	reloading   bool
	reloadEndAt int64

	dashActive     bool
	dashForceUntil int64

	marks  map[uint32]*flMarkState
	radars []flRadarState
}

func (f *FalconBehavior) OnSpawn(ctx *ActorContext) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.epoch++
	f.mp = 100
	if ctx.Config != nil && ctx.Config.MP > 0 {
		f.mp = ctx.Config.MP
	}
	f.enhanced = 0
	f.precisionCount = 0
	f.precisionExpAt = 0
	f.reloading = false
	f.reloadEndAt = 0
	f.dashActive = false
	f.dashForceUntil = 0
	f.marks = make(map[uint32]*flMarkState)
	f.radars = nil
}

func (f *FalconBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	var buffs []BuffEvent
	for tid := uint32(379101); tid <= 379106; tid++ {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tid, Stacks: 1})
	}
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: flBasicAttack, PreserveCooldown: true}},
	}
}

func (f *FalconBehavior) IsMoveLocked(nowMs int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dashActive && nowMs < f.dashForceUntil
}

func (f *FalconBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ctx == nil || (!ctx.Controlled && !ctx.Killed) {
		return ActionResult{}
	}
	if ctx.Killed {
		f.epoch++
		wasDash := f.dashActive
		wasEnh := f.enhanced > 0
		f.dashActive = false
		f.dashForceUntil = 0
		f.enhanced = 0
		f.reloading = false
		f.reloadEndAt = 0
		var res ActionResult
		if wasDash {
			res.Moves = []MoveEvent{{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}}
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash2},
			)
		}
		if wasEnh {
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEEnh1},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEEnh2},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEEnh3},
			)
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: flBasicAttack, PreserveCooldown: true}}
		}
		return res
	}
	if !f.dashActive {
		return ActionResult{}
	}
	f.dashActive = false
	f.dashForceUntil = 0
	return ActionResult{
		Moves: []MoveEvent{{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash2},
		},
	}
}

func (f *FalconBehavior) startReloadLocked(ctx *ActorContext, now int64) ActionResult {
	if f.reloading || f.mp >= 10 {
		return ActionResult{}
	}
	f.reloading = true
	f.reloadEndAt = now + 1000
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: flBuffReload,
			Stacks:     1,
			DurationMS: 1000,
		}},
	}
}

func (f *FalconBehavior) HasBorrowedBasicActive(_ int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.enhanced > 0
}

func (f *FalconBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return flBasicEnh
}

func (f *FalconBehavior) ShouldHoldBorrowedSession(_ int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dashActive || f.enhanced > 0
}

func (f *FalconBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	var res ActionResult
	if ctx.Controlled && f.dashActive {
		f.dashActive = false
		f.dashForceUntil = 0
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash2},
		)
	}

	if ctx == nil || !ctx.IsBorrowed {
		if f.reloading && nowMs >= f.reloadEndAt {
			f.reloading = false
			f.reloadEndAt = 0
			maxMP := int32(100)
			if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
				maxMP = ctx.Config.MP
			}
			f.mp = maxMP
			res.MPGain += maxMP
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffReload})
		} else if !f.reloading && f.mp < 10 {
			rel := f.startReloadLocked(ctx, nowMs)
			res.Buffs = append(res.Buffs, rel.Buffs...)
		}
	}

	if len(f.radars) > 0 {
		remaining := f.radars[:0]
		for i := range f.radars {
			r := &f.radars[i]
			if nowMs >= r.nextPulse && nowMs < r.expireAt {
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    flSkillR,
					StartX:      r.posX,
					StartY:      r.posY,
					DestX:       r.posX,
					DestY:       r.posY,
					Radius:      192,
					ExactCenter: true,
					SkipNPCs:    true,
					School:      "energy",
					NoDamage:    true,
					OnHitBuffs:  []uint32{flBuffRadarRev, flBuffRadarVul},
				})
				r.nextPulse = nowMs + 250
			}
			if nowMs < r.expireAt {
				remaining = append(remaining, *r)
			}
		}
		f.radars = remaining
	}

	return res
}

func (f *FalconBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now().UnixMilli()

	if template == flSkillSpace {
		if f.marks == nil {
			f.marks = make(map[uint32]*flMarkState)
		}
		f.marks[targetID] = &flMarkState{index: 0, expireAt: now + 4000}
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: flBuffSpMark1, Stacks: 1, DurationMS: 4000},
				{TargetID: targetID, TemplateID: flBuffSpMark2, Stacks: 1, DurationMS: 4000},
			},
		}
	}

	if template != flBasicAttack && template != flBasicEnh {
		return ActionResult{}
	}

	var res ActionResult
	if ctx.Controlled && f.dashActive {
		f.dashActive = false
		f.dashForceUntil = 0
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEDash2},
		)
	}

	// Precision stacks: 1 -> 2 -> 3 -> 4 (armor reversal buff 379113)
	if !ctx.IsBorrowed {
		if now >= f.precisionExpAt {
			f.precisionCount = 0
		}
		for _, b := range []uint32{flBuffPrec1, flBuffPrec2, flBuffPrec3} {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: b})
		}
		f.precisionCount++
		if f.precisionCount >= 4 {
			f.precisionCount = 0
			f.precisionExpAt = 0
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: flBuffPrecMax, Stacks: 1, DurationMS: 2000})
		} else {
			f.precisionExpAt = now + 3000
			precBuffs := []uint32{flBuffPrec1, flBuffPrec2, flBuffPrec3}
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: precBuffs[f.precisionCount-1], Stacks: 1, DurationMS: 3000})
		}
	}

	// Enhanced basic 25% proc
	if template == flBasicEnh && rand.Float64() < 0.25 {
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: flBuffEnhProc, Stacks: 1, DurationMS: 500})
	}

	// Space mark explosions (up to 4)
	if mark, ok := f.marks[targetID]; ok && now < mark.expireAt && mark.index < 4 {
		idx := mark.index
		mark.index++

		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}

		res.Objects = append(res.Objects, ObjectEvent{
			Template:        flObjSpMine0 + uint32(idx),
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          400,
			DestroyOnExpire: true,
		})

		mult := 0.75 + 0.25*float64(idx)
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 400,
			Run: func() ActionResult {
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:       "circle",
						Template:    flSkillSpace,
						StartX:      tx,
						StartY:      ty,
						DestX:       tx,
						DestY:       ty,
						Radius:      192,
						ExactCenter: true,
						School:      "energy",
						DamageMult:  mult,
						EdgeFalloff: 0.5,
					}},
				}
			},
		})

		remBuff := flBuffSpMark2
		if idx > 0 {
			remBuff = 379310 + uint32(idx)
		}
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: remBuff})
		if idx < 3 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: 379311 + uint32(idx),
				Stacks:     1,
				DurationMS: uint32(mark.expireAt - now),
			})
		}
	}

	return res
}

func (f *FalconBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	if ctx.SlotOnCD {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	epoch := f.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		enh := f.enhanced > 0
		if ctx.IsBorrowed {
			if !enh {
				return ActionResult{}
			}
		} else {
			if f.mp < 10 {
				return f.startReloadLocked(ctx, now)
			}
			f.mp -= 10
		}
		tpl := flBasicAttack
		lifesteal := 0.0
		shotRange := int16(550)
		if enh {
			tpl = flBasicEnh
			lifesteal = 0.5
			shotRange = 600
		}
		tx, ty := Aimed(startX, startY, destX, destY, shotRange, false)
		res := ActionResult{
			BypassMPCost: ctx.IsBorrowed,
			Fires: []FireEvent{{
				Template:   tpl,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1050,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
				Lifesteal:  lifesteal,
			}},
		}
		if !ctx.IsBorrowed {
			res.MPGain = -10
		}
		if enh {
			f.enhanced--
			if f.enhanced == 0 {
				res.Buffs = append(res.Buffs,
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEEnh1},
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffEEnh2},
				)
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: flBasicAttack, PreserveCooldown: true})
			}
		}
		cdSkill := tpl
		if enh && f.enhanced == 0 {
			cdSkill = flBasicAttack
		}
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: cdSkill, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}}
		if !ctx.IsBorrowed && f.mp < 10 {
			rel := f.startReloadLocked(ctx, now)
			res.Buffs = append(res.Buffs, rel.Buffs...)
		}
		return res

	case 1:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dashDur := int64(math.Round(math.Hypot(float64(lx-startX), float64(ly-startY)) * 1000.0 / 720.0))
		f.dashActive = true
		f.dashForceUntil = now + dashDur

		return ActionResult{
			Skills:    []SkillEvent{{Template: flSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: flSkillE, CooldownMS: 6000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 720, MoveType: 4}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: flBuffEDash, Stacks: 1, DurationMS: 450},
				{TargetID: ctx.ActorID, TemplateID: flBuffEDash2, Stacks: 1, DurationMS: 300},
			},
			Delayed: []DelayedAction{{
				DelayMS: 450,
				Run: func() ActionResult {
					f.mu.Lock()
					defer f.mu.Unlock()
					if f.epoch != epoch || !f.dashActive {
						return ActionResult{}
					}
					f.dashActive = false
					f.dashForceUntil = 0
					f.enhanced = 5
					buffs := []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: flBuffEEnh1, Stacks: 1},
						{TargetID: ctx.ActorID, TemplateID: flBuffEEnh2, Stacks: 1},
						{TargetID: ctx.ActorID, TemplateID: flBuffEEnh3, Stacks: 1, DurationMS: 100},
					}
					var mpGain int32
					if !ctx.IsBorrowed {
						maxMP := int32(100)
						if ctx.Config != nil && ctx.Config.MP > 0 {
							maxMP = ctx.Config.MP
						}
						f.mp = maxMP
						f.reloading = false
						f.reloadEndAt = 0
						mpGain = maxMP
						buffs = append([]BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: flBuffReload}}, buffs...)
					}
					return ActionResult{
						MPGain:    mpGain,
						Buffs:     buffs,
						SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: flBasicEnh, PreserveCooldown: true}},
					}
				},
			}},
		}

	case 2:
		tx, ty := Aimed(startX, startY, destX, destY, 720, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: flSkillSpace, CooldownMS: 25000}},
			Fires: []FireEvent{{
				Template:     flSkillSpace,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        700,
				DamageMult:   1.57,
				School:       "energy",
				ThroughWalls: true,
			}},
		}

	case 3, 10:
		rx, ry := destX, destY
		dx, dy := float64(destX-startX), float64(destY-startY)
		if dist := math.Hypot(dx, dy); dist > 600 {
			rx, ry = Aimed(startX, startY, destX, destY, 600, true)
		}
		f.radars = append(f.radars, flRadarState{
			posX:      rx,
			posY:      ry,
			nextPulse: now + 250,
			expireAt:  now + 5000,
		})
		return ActionResult{
			Skills:    []SkillEvent{{Template: flSkillR, StartX: startX, StartY: startY, DestX: rx, DestY: ry}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: flSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:        flObjRadar,
				PosX:            rx,
				PosY:            ry,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          5000,
				DestroyOnExpire: true,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    flSkillR,
				StartX:      rx,
				StartY:      ry,
				DestX:       rx,
				DestY:       ry,
				Radius:      192,
				ExactCenter: true,
				SkipNPCs:    true,
				School:      "energy",
				NoDamage:    true,
				OnHitBuffs:  []uint32{flBuffRadarRev, flBuffRadarVul},
			}},
		}
	}

	return ActionResult{}
}
