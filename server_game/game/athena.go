package game

import (
	"math"
	"sync"
	"time"
)

const (
	athTankID uint32 = 10000085

	athBasicAttack uint32 = 359100
	athPassiveID   uint32 = 359101
	athSkillPass   uint32 = 359111
	athBuffPass1   uint32 = 359112
	athBuffPassHoT uint32 = 359113

	athSkillE     uint32 = 359201
	athSkillSpace uint32 = 359301
	athBuffSpImm  uint32 = 359301
	athBuffSpMark uint32 = 359302

	athSkillR   uint32 = 359401
	athBuffRMrk uint32 = 359401
	athObjRZone uint32 = 359701
)

func init() {
	RegisterTankBehavior(athTankID, func() ActorBehavior {
		return &AthenaBehavior{rCount: 3, rChargeStepMS: 6000}
	})
}

// AthenaBehavior implements Athena (10000085) matching athena_actions.py.
type AthenaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	rCount        int
	rNextChargeMS int64
	rChargeStepMS int64
	lastMPMS      int64
	readyUntilMS  int64
}

func (a *AthenaBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.epoch++
	a.rCount = 3
	a.rNextChargeMS = 0
	a.rChargeStepMS = 6000
	a.lastMPMS = time.Now().UnixMilli()
	a.readyUntilMS = 0
}

func (a *AthenaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.epoch++
	a.rCount = 3
	a.rNextChargeMS = 0
	a.rChargeStepMS = 6000
	a.lastMPMS = time.Now().UnixMilli()
	a.readyUntilMS = 0
	return ActionResult{
		MPGain: 150,
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: athPassiveID,
			Stacks:     1,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       10,
			SkillID:      athSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        3,
			NextChargeMS: 0,
		}},
	}
}

func (a *AthenaBehavior) IsMoveLocked(nowMS int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.readyUntilMS > 0 && nowMS < a.readyUntilMS
}

func (a *AthenaBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.readyUntilMS == 0 {
		return ActionResult{}
	}
	a.readyUntilMS = 0
	a.epoch++
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: athSkillE}},
	}
}

func (a *AthenaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult
	step := a.rChargeStepMS
	if step <= 0 {
		step = 6000
	}
	changedCharge := false
	for a.rNextChargeMS > 0 && a.rNextChargeMS <= nowMs {
		if a.rCount < 3 {
			a.rCount++
			changedCharge = true
		}
		if a.rCount < 3 {
			a.rNextChargeMS += step
		} else {
			a.rNextChargeMS = 0
		}
	}
	if changedCharge {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      athSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(a.rCount),
			NextChargeMS: uint64(a.rNextChargeMS),
		})
	}

	if a.lastMPMS == 0 {
		a.lastMPMS = nowMs
		return res
	}
	if nowMs-a.lastMPMS >= 3000 {
		a.lastMPMS = nowMs
		res.MPGain = 10
	}
	return res
}

func athEnergyAtk(ctx *ActorContext) float64 {
	if ctx != nil && ctx.EnergyAttack > 0 {
		return ctx.EnergyAttack
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
		return ctx.Config.Combat.EnergyAtk
	}
	return 0
}

func athMaxHP(ctx *ActorContext) float64 {
	if ctx != nil && ctx.MaxHP > 0 {
		return float64(ctx.MaxHP)
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.HP > 0 {
		return float64(ctx.Config.HP)
	}
	return 0
}

func (a *AthenaBehavior) passiveResult(ctx *ActorContext) ActionResult {
	power := athEnergyAtk(ctx)
	healAmt := int32(math.Round(power * 1.5))

	bestID := ctx.ActorID
	bestX, bestY := ctx.PosX, ctx.PosY
	bestRatio := 2.0
	for _, actor := range ctx.Actors {
		if !actor.Alive || actor.Camp != ctx.Camp || actor.IsStructure {
			continue
		}
		if math.Hypot(float64(actor.X-ctx.PosX), float64(actor.Y-ctx.PosY)) > 300 {
			continue
		}
		ratio := 1.0
		if actor.MaxHP > 0 {
			ratio = float64(actor.HP) / float64(actor.MaxHP)
		}
		if ratio < bestRatio || (ratio == bestRatio && actor.ID < bestID) {
			bestRatio = ratio
			bestID = actor.ID
			bestX, bestY = actor.X, actor.Y
		}
	}

	return ActionResult{
		Heals: []HealEvent{{
			TargetID: bestID,
			Amount:   healAmt,
		}},
		Skills: []SkillEvent{{
			Template: athSkillPass,
			TargetID: bestID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    bestX,
			DestY:    bestY,
		}},
		Buffs: []BuffEvent{
			{TargetID: bestID, CasterID: ctx.ActorID, TemplateID: athBuffPass1, Stacks: 1, DurationMS: 1000},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: athBuffPassHoT, Stacks: 1, DurationMS: 2000},
		},
	}
}

func athMergeResult(dst *ActionResult, src ActionResult) {
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.Delayed = append(dst.Delayed, src.Delayed...)
	dst.Heals = append(dst.Heals, src.Heals...)
	dst.HealSelfMaxPct += src.HealSelfMaxPct
}

func athValidateAlly(ctx *ActorContext, targetID uint32) (uint32, int16, int16, bool) {
	allyID := targetID
	if allyID == 0 {
		allyID = ctx.ActorID
	}
	if len(ctx.Actors) == 0 {
		return allyID, ctx.PosX, ctx.PosY, true
	}
	for _, actor := range ctx.Actors {
		if actor.ID == allyID {
			if !actor.Alive || actor.Camp != ctx.Camp {
				return 0, 0, 0, false
			}
			if math.Hypot(float64(actor.X-ctx.PosX), float64(actor.Y-ctx.PosY)) > 480 {
				return 0, 0, 0, false
			}
			return allyID, actor.X, actor.Y, true
		}
	}
	if allyID == ctx.ActorID {
		return allyID, ctx.PosX, ctx.PosY, true
	}
	return 0, 0, 0, false
}

func (a *AthenaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := a.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   athBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		allyID, ax, ay, ok := athValidateAlly(ctx, targetID)
		if !ok {
			return ActionResult{}
		}
		a.readyUntilMS = now + 50
		maxHP := athMaxHP(ctx)
		shieldAmt := int32(math.Round(maxHP * 0.30))
		stepHP := int32(math.Round(maxHP * 0.03))
		if stepHP < 1 {
			stepHP = 1
		}
		return ActionResult{
			Moves: []MoveEvent{{
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: athSkillE,
				TargetID: allyID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ax,
				DestY:    ay,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    athSkillE,
				CooldownMS: 8000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				RunEx: func(live *DelayedContext) ActionResult {
					a.mu.Lock()
					if a.epoch != epoch {
						a.mu.Unlock()
						return ActionResult{}
					}
					a.readyUntilMS = 0
					a.mu.Unlock()

					if live != nil && live.Controlled {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: athSkillE}},
						}
					}
					if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(allyID) {
						return ActionResult{}
					}
					sx, sy := ctx.PosX, ctx.PosY
					tx, ty := ax, ay
					if live != nil {
						sx, sy = live.PosX, live.PosY
						for _, ac := range live.Actors {
							if ac.ID == allyID {
								tx, ty = ac.X, ac.Y
								break
							}
						}
					}
					liveCtx := *ctx
					liveCtx.PosX, liveCtx.PosY = sx, sy
					if live != nil && len(live.Actors) > 0 {
						liveCtx.Actors = live.Actors
					}
					res := ActionResult{
						CleanseTargetIDs: []uint32{allyID},
						Skills: []SkillEvent{{
							Template: athSkillE,
							TargetID: allyID,
							StartX:   sx,
							StartY:   sy,
							DestX:    tx,
							DestY:    ty,
						}},
						Shields: []ShieldEvent{{
							TargetID:   allyID,
							CasterID:   ctx.ActorID,
							TemplateID: athSkillE,
							DurationMS: 2000,
							Amount:     shieldAmt,
							StepHP:     stepHP,
							MaxRewards: 10,
						}},
						Buffs: []BuffEvent{{
							TargetID:   allyID,
							CasterID:   ctx.ActorID,
							TemplateID: athSkillE,
							Stacks:     1,
							DurationMS: 2000,
						}},
					}
					athMergeResult(&res, a.passiveResult(&liveCtx))
					return res
				},
			}},
		}

	case 2:
		allyID, ax, ay, ok := athValidateAlly(ctx, targetID)
		if !ok {
			return ActionResult{}
		}
		healAmt := int32(math.Round(athMaxHP(ctx) * 0.30))
		res := ActionResult{
			Skills: []SkillEvent{{
				Template: athSkillSpace,
				TargetID: allyID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ax,
				DestY:    ay,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    athSkillSpace,
				CooldownMS: 25000,
			}},
			Buffs: []BuffEvent{
				{TargetID: allyID, CasterID: ctx.ActorID, TemplateID: athBuffSpImm, Stacks: 1, DurationMS: 3050},
				{TargetID: allyID, CasterID: ctx.ActorID, TemplateID: athBuffSpMark, Stacks: 1, DurationMS: 3000},
			},
			Delayed: []DelayedAction{{
				DelayMS: 3000,
				RunEx: func(live *DelayedContext) ActionResult {
					a.mu.Lock()
					stale := a.epoch != epoch
					a.mu.Unlock()
					if stale {
						return ActionResult{}
					}
					if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(allyID) {
						return ActionResult{}
					}
					if live != nil && live.HasBuffFrom != nil && !live.HasBuffFrom(allyID, athBuffSpMark, ctx.ActorID) {
						return ActionResult{}
					}
					return ActionResult{
						Heals: []HealEvent{{
							TargetID: allyID,
							Amount:   healAmt,
						}},
					}
				},
			}},
		}
		athMergeResult(&res, a.passiveResult(ctx))
		return res

	case 10:
		if a.rCount <= 0 || (ctx.HasMP && ctx.MP < 50) {
			return ActionResult{}
		}
		acquiredID := targetID
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		if len(ctx.Actors) > 0 {
			bestDist := 600.0001
			bestNonTank := true
			found := false
			for _, actor := range ctx.Actors {
				if !actor.Alive || actor.Camp == ctx.Camp || actor.Untargetable {
					continue
				}
				d := math.Hypot(float64(actor.X-ctx.PosX), float64(actor.Y-ctx.PosY))
				if d > 600 {
					continue
				}
				nonTank := actor.IsStructure
				if !found || (bestNonTank && !nonTank) || (nonTank == bestNonTank && (d < bestDist || (d == bestDist && actor.ID < acquiredID))) {
					found = true
					bestDist = d
					bestNonTank = nonTank
					acquiredID = actor.ID
					px, py = actor.X, actor.Y
				}
			}
			if !found {
				return ActionResult{}
			}
		}

		a.rCount--
		chargeStep := int64(math.Round(6000.0 * (1.0 - ctx.CDRPct)))
		if chargeStep < 200 {
			chargeStep = 200
		}
		a.rChargeStepMS = chargeStep
		if a.rNextChargeMS == 0 {
			a.rNextChargeMS = now + chargeStep
		}

		res := ActionResult{
			Skills: []SkillEvent{{
				Template: athSkillR,
				TargetID: acquiredID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    px,
				DestY:    py,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:       10,
				SkillID:      athSkillR,
				CooldownMS:   2000,
				HasCount:     true,
				Count:        int8(a.rCount),
				NextChargeMS: uint64(a.rNextChargeMS),
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				RunEx: func(live *DelayedContext) ActionResult {
					a.mu.Lock()
					stale := a.epoch != epoch
					a.mu.Unlock()
					if stale {
						return ActionResult{}
					}
					if acquiredID != 0 {
						if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(acquiredID) {
							return ActionResult{}
						}
						if live != nil && live.HasBuffFrom != nil && !live.HasBuffFrom(acquiredID, athBuffRMrk, ctx.ActorID) {
							return ActionResult{}
						}
					}
					tx, ty := px, py
					if live != nil && acquiredID != 0 {
						for _, actor := range live.Actors {
							if actor.ID == acquiredID {
								tx, ty = actor.X, actor.Y
								break
							}
						}
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        athObjRZone,
							PosX:            tx,
							PosY:            ty,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							DestroyOnExpire: true,
							LifeMS:          500,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:               "circle",
							Template:            athSkillR,
							StartX:              tx,
							StartY:              ty,
							DestX:               tx,
							DestY:               ty,
							Radius:              96,
							ExactCenter:         true,
							School:              "energy",
							DamageMult:          1.76,
							ExtraTrueMissingPct: 0.15,
						}},
					}
				},
			}},
		}
		if acquiredID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   acquiredID,
				CasterID:   ctx.ActorID,
				TemplateID: athBuffRMrk,
				Stacks:     1,
				DurationMS: 1050,
			})
		}
		athMergeResult(&res, a.passiveResult(ctx))
		return res
	}

	return ActionResult{}
}
