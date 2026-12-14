package game

import (
	"math"
	"sync"
	"time"
)

const (
	fxTankID uint32 = 10000086

	fxBasicAttack uint32 = 360100
	fxPassiveID   uint32 = 360101
	fxSkillE      uint32 = 360401
	fxSkillSpace  uint32 = 360701
	fxSkillR      uint32 = 360201
	fxSkillFire   uint32 = 360601

	fxBuffRSlow  uint32 = 360202
	fxBuffRShred uint32 = 360203
	fxBuffSpMark uint32 = 360302
	fxObjSpStart uint32 = 360303
	fxBuffSpRoot uint32 = 360311
)

func init() {
	RegisterTankBehavior(fxTankID, func() ActorBehavior {
		return &FoxBehavior{
			eCount:         3,
			spCount:        3,
			eChargeStepMS:  6000,
			spChargeStepMS: 6000,
		}
	})
}

// FoxBehavior implements Cuu Vi Ho (10000086) matching fox_actions.py.
type FoxBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	eCount         int
	eNextChargeMS  int64
	eChargeStepMS  int64
	spCount        int
	spNextCharge   int64
	spChargeStepMS int64
	readyUntilMS   int64

	fireCount    int
	fireStackEnd int64
	foxfireLeft  int
	foxfireEndMS int64
	fireBudget   *VolleyBudget
}

func (f *FoxBehavior) OnSpawn(ctx *ActorContext) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.epoch++
	f.eCount = 3
	f.eNextChargeMS = 0
	f.eChargeStepMS = 6000
	f.spCount = 3
	f.spNextCharge = 0
	f.spChargeStepMS = 6000
	f.readyUntilMS = 0
	f.fireCount = 0
	f.fireStackEnd = 0
	f.foxfireLeft = 0
	f.foxfireEndMS = 0
	f.fireBudget = nil
}

func (f *FoxBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	f.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: fxPassiveID,
			Stacks:     1,
		}},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: fxSkillE, CooldownMS: 0, HasCount: true, Count: 3, NextChargeMS: 0},
			{SlotNo: 2, SkillID: fxSkillSpace, CooldownMS: 0, HasCount: true, Count: 3, NextChargeMS: 0},
		},
	}
}

func (f *FoxBehavior) IsMoveLocked(nowMS int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.readyUntilMS > 0 && nowMS < f.readyUntilMS
}

func (f *FoxBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readyUntilMS == 0 {
		return ActionResult{}
	}
	f.readyUntilMS = 0
	f.epoch++
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: fxSkillSpace}},
	}
}

func (f *FoxBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.epoch++
	f.readyUntilMS = 0
	f.fireCount = 0
	f.fireStackEnd = 0
	f.foxfireLeft = 0
	f.foxfireEndMS = 0
	f.fireBudget = nil
	return ActionResult{}
}

func (f *FoxBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	var cds []CooldownEvent
	eStep := f.eChargeStepMS
	if eStep <= 0 {
		eStep = 6000
	}
	eChanged := false
	for f.eNextChargeMS > 0 && f.eNextChargeMS <= nowMs {
		if f.eCount < 3 {
			f.eCount++
			eChanged = true
		}
		if f.eCount < 3 {
			f.eNextChargeMS += eStep
		} else {
			f.eNextChargeMS = 0
		}
	}
	if eChanged {
		cds = append(cds, CooldownEvent{
			SlotNo:       1,
			SkillID:      fxSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(f.eCount),
			NextChargeMS: uint64(f.eNextChargeMS),
		})
	}

	spStep := f.spChargeStepMS
	if spStep <= 0 {
		spStep = 6000
	}
	spChanged := false
	for f.spNextCharge > 0 && f.spNextCharge <= nowMs {
		if f.spCount < 3 {
			f.spCount++
			spChanged = true
		}
		if f.spCount < 3 {
			f.spNextCharge += spStep
		} else {
			f.spNextCharge = 0
		}
	}
	if spChanged {
		cds = append(cds, CooldownEvent{
			SlotNo:       2,
			SkillID:      fxSkillSpace,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(f.spCount),
			NextChargeMS: uint64(f.spNextCharge),
		})
	}

	if len(cds) == 0 {
		return ActionResult{}
	}
	return ActionResult{Cooldowns: cds}
}

func (f *FoxBehavior) fireVisualBuffs(actorID uint32, activeTemplate uint32) []BuffEvent {
	buffs := make([]BuffEvent, 0, 12)
	for t := uint32(360102); t <= 360112; t++ {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: t})
	}
	if activeTemplate != 0 {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			CasterID:   actorID,
			TemplateID: activeTemplate,
			Stacks:     1,
			DurationMS: 10000,
		})
	}
	return buffs
}

func fxEnergyAtk(ctx *ActorContext) float64 {
	if ctx != nil && ctx.EnergyAttack > 0 {
		return ctx.EnergyAttack
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
		return ctx.Config.Combat.EnergyAtk
	}
	return 0
}

func (f *FoxBehavior) stackFireLocked(ctx *ActorContext, now int64) ActionResult {
	if f.foxfireLeft > 0 && now < f.foxfireEndMS {
		return ActionResult{}
	}
	if f.fireCount > 0 && now > f.fireStackEnd {
		f.fireCount = 0
	}
	f.fireCount++
	f.fireStackEnd = now + 10000
	res := ActionResult{
		Buffs: f.fireVisualBuffs(ctx.ActorID, 360101+uint32(f.fireCount)),
	}
	if f.fireCount >= 5 {
		f.fireCount = 0
		f.foxfireLeft = 5
		f.foxfireEndMS = now + 10000
		f.fireBudget = &VolleyBudget{PerTargetDecay: 0.8}
		epoch := f.epoch
		budget := f.fireBudget

		var foxfireTick func(elapsedMS int) DelayedAction
		foxfireTick = func(elapsedMS int) DelayedAction {
			return DelayedAction{
				DelayMS: 400,
				RunEx: func(live *DelayedContext) ActionResult {
					f.mu.Lock()
					defer f.mu.Unlock()
					curNow := time.Now().UnixMilli()
					if f.epoch != epoch || f.foxfireLeft <= 0 {
						f.foxfireLeft = 0
						return ActionResult{}
					}
					if curNow >= f.foxfireEndMS || elapsedMS >= 10000 {
						f.foxfireLeft = 0
						return ActionResult{
							Buffs: f.fireVisualBuffs(ctx.ActorID, 0),
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					var targetID uint32
					tx, ty := Aimed(sx, sy, ctx.TargetX, ctx.TargetY, 480, false)
					found := false
					if live != nil && len(live.Actors) > 0 {
						bestDist := 480.0001
						for _, a := range live.Actors {
							if !a.Alive || a.Camp == ctx.Camp || a.Untargetable || a.IsStructure {
								continue
							}
							d := math.Hypot(float64(a.X-sx), float64(a.Y-sy))
							if d <= 480 && (d < bestDist || (d == bestDist && a.ID < targetID)) {
								bestDist = d
								targetID = a.ID
								tx, ty = a.X, a.Y
								found = true
							}
						}
					} else {
						// Unit test fallback without BattleState actor snapshots
						found = true
					}
					if !found {
						return ActionResult{
							Delayed: []DelayedAction{foxfireTick(elapsedMS + 400)},
						}
					}
					f.foxfireLeft--
					var vis uint32
					if f.foxfireLeft > 0 {
						vis = 360113 - uint32(f.foxfireLeft)
					}
					out := ActionResult{
						Fires: []FireEvent{{
							Template:     fxSkillFire,
							StartX:       sx,
							StartY:       sy,
							DestX:        tx,
							DestY:        ty,
							TargetID:     targetID,
							Speed:        800,
							DamageMult:   1.0,
							School:       "energy",
							ThroughWalls: true,
							Budget:       budget,
						}},
						Buffs: f.fireVisualBuffs(ctx.ActorID, vis),
					}
					if f.foxfireLeft > 0 {
						out.Delayed = []DelayedAction{foxfireTick(elapsedMS + 400)}
					}
					return out
				},
			}
		}
		res.Delayed = append(res.Delayed, foxfireTick(400))
	}
	return res
}

func (f *FoxBehavior) blinkHitArea(ctx *ActorContext, hasBuffFrom func(uint32, uint32, uint32) bool, px, py int16) AreaHitEvent {
	return AreaHitEvent{
		Shape:       "circle",
		Template:    fxSkillSpace,
		StartX:      px,
		StartY:      py,
		DestX:       px,
		DestY:       py,
		Radius:      168,
		ExactCenter: true,
		School:      "energy",
		DamageMult:  1.0,
		OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
			if len(hitTargets) == 0 {
				return ActionResult{}
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			now := time.Now().UnixMilli()
			var merged ActionResult
			for _, tid := range hitTargets {
				if hasBuffFrom != nil && hasBuffFrom(tid, fxBuffSpMark, ctx.ActorID) {
					merged.Buffs = append(merged.Buffs, BuffEvent{
						TargetID:   tid,
						CasterID:   ctx.ActorID,
						TemplateID: fxBuffSpRoot,
						Stacks:     1,
						DurationMS: 1500,
					})
				}
				merged.Buffs = append(merged.Buffs, BuffEvent{
					TargetID:   tid,
					CasterID:   ctx.ActorID,
					TemplateID: fxBuffSpMark,
					Stacks:     1,
					DurationMS: 1000,
				})
				r := f.stackFireLocked(ctx, now)
				merged.Buffs = append(merged.Buffs, r.Buffs...)
				merged.Delayed = append(merged.Delayed, r.Delayed...)
			}
			return merged
		},
	}
}

func (f *FoxBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := f.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   fxBasicAttack,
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
		if f.eCount <= 0 {
			return ActionResult{}
		}
		f.eCount--
		step := int64(math.Round(6000.0 * (1.0 - ctx.CDRPct)))
		if step < 200 {
			step = 200
		}
		f.eChargeStepMS = step
		if f.eNextChargeMS == 0 {
			f.eNextChargeMS = now + step
		}
		base := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
		waveBudget := &VolleyBudget{PerTargetDecay: 0.75, PerBulletDecay: 0.75}
		fires := make([]FireEvent, 0, 3)
		for _, deg := range []float64{-15, 0, 15} {
			rad := base + deg*math.Pi/180.0
			ex := ctx.PosX + int16(math.Round(600*math.Cos(rad)))
			ey := ctx.PosY + int16(math.Round(600*math.Sin(rad)))
			fires = append(fires, FireEvent{
				Template:         fxSkillE,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            ex,
				DestY:            ey,
				Speed:            800,
				DamageMult:       1.65,
				StructureDmgMult: 0.5,
				School:           "energy",
				Piercing:         true,
				ThroughWalls:     true,
				Budget:           waveBudget,
			})
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      fxSkillE,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(f.eCount),
				NextChargeMS: uint64(f.eNextChargeMS),
			}},
			Fires: fires,
		}

	case 2:
		if f.spCount <= 0 {
			return ActionResult{}
		}
		f.spCount--
		step := int64(math.Round(6000.0 * (1.0 - ctx.CDRPct)))
		if step < 200 {
			step = 200
		}
		f.spChargeStepMS = step
		if f.spNextCharge == 0 {
			f.spNextCharge = now + step
		}
		f.readyUntilMS = now + 50
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       2,
				SkillID:      fxSkillSpace,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(f.spCount),
				NextChargeMS: uint64(f.spNextCharge),
			}},
			Moves: []MoveEvent{{
				DestX:    startX,
				DestY:    startY,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: fxSkillSpace,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
				Ready:    1,
			}},
			Objects: []ObjectEvent{{
				Template:        fxObjSpStart,
				PosX:            startX,
				PosY:            startY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          800,
			}},
			AreaHits: []AreaHitEvent{f.blinkHitArea(ctx, ctx.HasBuffFrom, startX, startY)},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				RunEx: func(live *DelayedContext) ActionResult {
					f.mu.Lock()
					if f.epoch != epoch {
						f.mu.Unlock()
						return ActionResult{}
					}
					f.readyUntilMS = 0
					f.mu.Unlock()

					if live != nil && live.Controlled {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: fxSkillSpace}},
						}
					}
					curX, curY := startX, startY
					walls := ctx.Walls
					var hbf func(uint32, uint32, uint32) bool
					if live != nil {
						curX, curY = live.PosX, live.PosY
						hbf = live.HasBuffFrom
					}
					endX, endY := ClearTankLanding(walls, curX, curY, tx, ty, ctx.Bounds)
					liveCtx := *ctx
					liveCtx.PosX, liveCtx.PosY = endX, endY
					return ActionResult{
						Skills: []SkillEvent{{
							Template: fxSkillSpace,
							StartX:   curX,
							StartY:   curY,
							DestX:    endX,
							DestY:    endY,
						}},
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    endX,
							DestY:    endY,
							Speed:    0,
							MoveType: 5,
						}},
						AreaHits: []AreaHitEvent{f.blinkHitArea(&liveCtx, hbf, endX, endY)},
					}
				},
			}},
		}

	case 10:
		if targetID != 0 && len(ctx.Actors) > 0 {
			valid := false
			for _, a := range ctx.Actors {
				if a.ID == targetID {
					valid = a.Alive && a.Camp != ctx.Camp && !a.Untargetable &&
						math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 480
					break
				}
			}
			if !valid {
				return ActionResult{}
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: fxSkillR, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     fxSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        800,
				DamageMult:   1.56,
				School:       "energy",
				TargetID:     targetID,
				ThroughWalls: true,
			}},
		}
	}

	return ActionResult{}
}

func (f *FoxBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case fxSkillR:
		var res ActionResult
		if !ctx.NonTankTarget {
			res = f.stackFireLocked(ctx, now)
		}
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: fxBuffRSlow, Stacks: 1, DurationMS: 3000},
			BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: fxBuffRShred, Stacks: 1, DurationMS: 3000},
		)
		return res

	case fxSkillE:
		var res ActionResult
		if !ctx.NonTankTarget {
			res = f.stackFireLocked(ctx, now)
		}
		if f.eNextChargeMS > 0 {
			f.eNextChargeMS -= 300
			if f.eNextChargeMS < now {
				f.eNextChargeMS = now
			}
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       1,
				SkillID:      fxSkillE,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(f.eCount),
				NextChargeMS: uint64(f.eNextChargeMS),
			})
		}
		return res

	case fxSkillFire:
		if ctx.NonTankTarget {
			return ActionResult{}
		}
		healAmt := int32(math.Round(fxEnergyAtk(ctx) * 0.5))
		if healAmt <= 0 {
			return ActionResult{}
		}
		return ActionResult{HealSelfFlat: healAmt}
	}
	return ActionResult{}
}
