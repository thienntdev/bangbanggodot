package game

import (
	"math"
	"sync"
	"time"
)

const (
	erTankID uint32 = 10000087

	erBasicAttack uint32 = 361100
	erBuffPassive uint32 = 361101
	erBuffPass2   uint32 = 361102
	erBuffDebArm  uint32 = 361111
	erBuffDebEDef uint32 = 361112
	erBuffSelfSpd uint32 = 361113
	erBuffSelfArm uint32 = 361114

	erSkillE    uint32 = 361201
	erBulletDog uint32 = 361501
	erSkillE2   uint32 = 361801
	erBuffE2FX  uint32 = 361803

	erSkillSp1   uint32 = 361301
	erSkillSp2   uint32 = 361601
	erSkillSp3   uint32 = 361701
	erBuffSp2Rdy uint32 = 361303
	erBuffSpGap  uint32 = 361304
	erBuffSpSlow uint32 = 361305
	erBuffSp3Rdy uint32 = 361603

	erSkillR     uint32 = 361401
	erBuffRLift  uint32 = 361402
	erBuffRMark  uint32 = 361403
	erBuffRSelf1 uint32 = 361404
	erBuffRSelf2 uint32 = 361405
	erBuffRLand  uint32 = 361406
	erBuffRProc  uint32 = 361901
)

func init() {
	RegisterTankBehavior(erTankID, func() ActorBehavior {
		return &ErlangBehavior{phase: 1}
	})
}

// ErlangBehavior implements Duong Tien (10000087) matching erlang_actions.py.
type ErlangBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch       uint64
	dogActive   bool
	dogStartX   int16
	dogStartY   int16
	dogEndX     int16
	dogEndY     int16
	dogBeginMS  int64
	dogFinishMS int64

	phase        int
	phaseEndMS   int64
	phaseGapMS   int64
	readyUntilMS int64
	readySlot    uint8
	readySkill   uint32

	sp3Healed map[uint32]bool
}

func (e *ErlangBehavior) OnSpawn(ctx *ActorContext) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.epoch++
	e.dogActive = false
	e.phase = 1
	e.phaseEndMS = 0
	e.phaseGapMS = 0
	e.readyUntilMS = 0
	e.readySlot = 0
	e.readySkill = 0
	e.sp3Healed = make(map[uint32]bool)
}

func (e *ErlangBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	e.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: erBuffPassive, Stacks: 1},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: erBuffPass2, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 1, SkillID: erSkillE, PreserveCooldown: true},
			{SlotNo: 2, SkillID: erSkillSp1, PreserveCooldown: true},
		},
	}
}

func (e *ErlangBehavior) IsMoveLocked(nowMS int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.readyUntilMS > 0 && nowMS < e.readyUntilMS
}

func (e *ErlangBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.readyUntilMS == 0 {
		return ActionResult{}
	}
	slot := e.readySlot
	skill := e.readySkill
	e.readyUntilMS = 0
	e.readySlot = 0
	e.readySkill = 0
	e.epoch++
	res := ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: skill}},
	}
	if slot == 2 {
		e.phase = 1
		e.phaseEndMS = 0
		res.Buffs = []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
		}
		res.SlotSwaps = []SlotSwapEvent{{
			SlotNo:     2,
			SkillID:    erSkillSp1,
			CooldownMS: 500,
		}}
		res.Cooldowns = []CooldownEvent{{
			SlotNo:     2,
			SkillID:    erSkillSp1,
			CooldownMS: 500,
		}}
	}
	return res
}

func (e *ErlangBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.epoch++
	var res ActionResult
	if e.dogActive {
		e.dogActive = false
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: erSkillE, PreserveCooldown: true})
	}
	if e.phase > 1 {
		e.phase = 1
		e.phaseEndMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: erSkillSp1, PreserveCooldown: true})
	}
	if e.readyUntilMS > 0 {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: e.readySkill})
		e.readyUntilMS = 0
		e.readySlot = 0
		e.readySkill = 0
	}
	return res
}

func (e *ErlangBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res ActionResult
	if e.readyUntilMS > 0 && nowMs < e.readyUntilMS && (ctx.Controlled || ctx.Silenced) {
		slot := e.readySlot
		skill := e.readySkill
		e.readyUntilMS = 0
		e.readySlot = 0
		e.readySkill = 0
		e.epoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: skill})
		if slot == 2 {
			e.phase = 1
			e.phaseEndMS = 0
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
			)
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: erSkillSp1, CooldownMS: 500})
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: erSkillSp1, CooldownMS: 500})
		}
	}
	if e.dogActive && nowMs >= e.dogFinishMS {
		e.dogActive = false
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: erSkillE, PreserveCooldown: true})
	}
	if e.phase > 1 && nowMs >= e.phaseEndMS {
		e.phase = 1
		e.phaseEndMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: erSkillSp1, PreserveCooldown: true})
	}
	return res
}

func (e *ErlangBehavior) selfHitBuffs(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, CasterID: actorID, TemplateID: erBuffSelfSpd, Stacks: 1, DurationMS: 2000},
		{TargetID: actorID, CasterID: actorID, TemplateID: erBuffSelfArm, Stacks: 1, DurationMS: 2000},
	}
}

func (e *ErlangBehavior) applyMarkProc(ctx *ActorContext, targetID uint32, tx, ty int16, res *ActionResult) {
	res.AreaHits = append(res.AreaHits, AreaHitEvent{
		Shape:       "circle",
		Template:    erBuffRProc,
		TargetID:    targetID,
		StartX:      tx,
		StartY:      ty,
		DestX:       tx,
		DestY:       ty,
		Radius:      120,
		ExactCenter: true,
		School:      "physical",
		DamageMult:  0.45,
	})
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   targetID,
		CasterID:   ctx.ActorID,
		TemplateID: erBuffRMark - erBuffRMark + erBuffRProc, // 361901
		Stacks:     1,
		DurationMS: 1000,
	})
	res.HealSelfMaxPct += 0.015
	res.CooldownPcts = append(res.CooldownPcts, CooldownPctEvent{
		SlotNo:  1,
		SkillID: erSkillE,
		Factor:  0.9,
	})
}

func (e *ErlangBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := e.epoch

	e2Active := slotNo == 1 && e.dogActive && now < e.dogFinishMS
	spPhase := 1
	if e.phase > 1 && now < e.phaseEndMS {
		spPhase = e.phase
	}
	spRecast := slotNo == 2 && spPhase > 1
	if ctx.SlotOnCD && !e2Active && !spRecast {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   erBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if e.dogActive && now < e.dogFinishMS {
			e.readyUntilMS = now + 50
			e.readySlot = 1
			e.readySkill = erSkillE2
			return ActionResult{
				BypassCooldown: true,
				Moves:          []MoveEvent{{DestX: ctx.PosX, DestY: ctx.PosY, MoveType: 5}},
				Skills: []SkillEvent{{
					Template: erSkillE2,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    ctx.PosX,
					DestY:    ctx.PosY,
					Ready:    1,
				}},
				Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           1,
					SkillID:          erSkillE,
					PreserveCooldown: true,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					RunEx: func(live *DelayedContext) ActionResult {
						e.mu.Lock()
						if e.epoch != epoch || !e.dogActive {
							e.mu.Unlock()
							return ActionResult{}
						}
						e.readyUntilMS = 0
						e.readySlot = 0
						e.readySkill = 0
						execNow := time.Now().UnixMilli()
						if execNow >= e.dogFinishMS {
							e.dogActive = false
							e.mu.Unlock()
							return ActionResult{}
						}
						frac := float64(execNow-e.dogBeginMS) / float64(e.dogFinishMS-e.dogBeginMS)
						if frac < 0 {
							frac = 0
						} else if frac > 1 {
							frac = 1
						}
						px := e.dogStartX + int16(math.Round(float64(e.dogEndX-e.dogStartX)*frac))
						py := e.dogStartY + int16(math.Round(float64(e.dogEndY-e.dogStartY)*frac))
						e.dogActive = false
						e.mu.Unlock()

						if live != nil && live.Controlled {
							return ActionResult{
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: erSkillE2}},
							}
						}
						curX, curY := ctx.PosX, ctx.PosY
						var hbf func(uint32, uint32, uint32) bool
						var actors []ActorPosSnapshot
						if live != nil {
							curX, curY = live.PosX, live.PosY
							hbf = live.HasBuffFrom
							actors = live.Actors
						}
						lx, ly := ClearTankLanding(ctx.Walls, curX, curY, px, py, ctx.Bounds)

						buffs := []BuffEvent{{
							TargetID:   ctx.ActorID,
							CasterID:   ctx.ActorID,
							TemplateID: erBuffE2FX,
							Stacks:     1,
							DurationMS: 375,
						}}
						return ActionResult{
							Skills: []SkillEvent{{Template: erSkillE2, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							Moves:  []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
							AreaHits: []AreaHitEvent{{
								Shape:       "circle",
								Template:    erSkillE2,
								StartX:      lx,
								StartY:      ly,
								DestX:       lx,
								DestY:       ly,
								Radius:      192,
								ExactCenter: true,
								School:      "physical",
								DamageMult:  2.29,
								OnHitBuffs:  []uint32{erBuffDebArm, erBuffDebEDef},
								OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
									if len(hitTargets) == 0 {
										return ActionResult{}
									}
									cb := ActionResult{Buffs: e.selfHitBuffs(ctx.ActorID)}
									for _, tid := range hitTargets {
										if hbf != nil && hbf(tid, erBuffRMark, ctx.ActorID) {
											tx, ty := lx, ly
											for _, ac := range actors {
												if ac.ID == tid {
													tx, ty = ac.X, ac.Y
													break
												}
											}
											e.applyMarkProc(ctx, tid, tx, ty, &cb)
										}
									}
									return cb
								},
								OnAreaHitMonsters: func(hitMonsters []uint32) ActionResult {
									if len(hitMonsters) == 0 {
										return ActionResult{}
									}
									return ActionResult{Buffs: e.selfHitBuffs(ctx.ActorID)}
								},
							}},
							Buffs: buffs,
						}
					},
				}},
			}
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, true)
		e.dogActive = true
		e.dogStartX, e.dogStartY = ctx.PosX, ctx.PosY
		e.dogEndX, e.dogEndY = tx, ty
		e.dogBeginMS = now
		e.dogFinishMS = now + 1000

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: erSkillE, CooldownMS: 8000, ServerOnly: true}},
			Fires: []FireEvent{{
				Template:     erBulletDog,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        720,
				LifeMS:       1000,
				DamageMult:   1.12,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				CasterID:   ctx.ActorID,
				TemplateID: erSkillE,
				Stacks:     1,
				DurationMS: 2000,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             1,
				SkillID:            erSkillE2,
				CooldownMS:         0,
				KeepServerCooldown: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					e.mu.Lock()
					defer e.mu.Unlock()
					if e.epoch != epoch || !e.dogActive {
						return ActionResult{}
					}
					e.dogActive = false
					return ActionResult{
						Buffs:     []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE}},
						SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: erSkillE, PreserveCooldown: true}},
					}
				},
			}},
		}

	case 2:
		phase := 1
		if e.phase > 1 && now < e.phaseEndMS {
			phase = e.phase
		}
		if phase > 1 && now < e.phaseGapMS {
			return ActionResult{}
		}

		if phase < 3 {
			skill := erSkillSp1
			if phase == 2 {
				skill = erSkillSp2
			}
			var cooldowns []CooldownEvent
			if phase == 1 {
				cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: erSkillSp1, CooldownMS: 15000}}
			}
			e.readyUntilMS = now + 100
			e.readySlot = 2
			e.readySkill = skill
			sx, sy := ctx.PosX, ctx.PosY
			nextPhase := phase + 1
			nextSkill := erSkillSp2
			nextBuff := erBuffSp2Rdy
			if nextPhase == 3 {
				nextSkill = erSkillSp3
				nextBuff = erBuffSp3Rdy
			}
			return ActionResult{
				BypassCooldown: phase > 1,
				Moves:          []MoveEvent{{DestX: sx, DestY: sy, MoveType: 5}},
				Skills: []SkillEvent{{
					Template: skill,
					StartX:   sx,
					StartY:   sy,
					DestX:    destX,
					DestY:    destY,
					Ready:    1,
				}},
				Cooldowns: cooldowns,
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
				},
				Delayed: []DelayedAction{{
					DelayMS: 100,
					RunEx: func(live *DelayedContext) ActionResult {
						e.mu.Lock()
						if e.epoch != epoch {
							e.mu.Unlock()
							return ActionResult{}
						}
						e.readyUntilMS = 0
						e.readySlot = 0
						e.readySkill = 0
						if live != nil && live.Controlled {
							e.phase = 1
							e.phaseEndMS = 0
							e.mu.Unlock()
							return ActionResult{
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: skill}},
								SlotSwaps:  []SlotSwapEvent{{SlotNo: 2, SkillID: erSkillSp1, CooldownMS: 500}},
								Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: erSkillSp1, CooldownMS: 500}},
							}
						}
						nowExec := time.Now().UnixMilli()
						e.phase = nextPhase
						e.phaseEndMS = nowExec + 5000
						e.phaseGapMS = nowExec + 500
						e.mu.Unlock()

						curX, curY := sx, sy
						var hbf func(uint32, uint32, uint32) bool
						var actors []ActorPosSnapshot
						if live != nil {
							curX, curY = live.PosX, live.PosY
							hbf = live.HasBuffFrom
							actors = live.Actors
						}

						buffs := []BuffEvent{
							{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: nextBuff, Stacks: 1, DurationMS: 5000},
							{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: erBuffSpGap, Stacks: 1, DurationMS: 500},
						}
						return ActionResult{
							Skills: []SkillEvent{{Template: skill, StartX: curX, StartY: curY, DestX: destX, DestY: destY}},
							AreaHits: []AreaHitEvent{{
								Shape:          "cone",
								Template:       skill,
								StartX:         curX,
								StartY:         curY,
								DestX:          destX,
								DestY:          destY,
								Radius:         192,
								AngleDeg:       180,
								ExactCenter:    true,
								School:         "physical",
								DamageMult:     2.0,
								HealMissingPct: 0.15,
								OnHitBuffs:     []uint32{erBuffDebArm, erBuffDebEDef},
								OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
									if len(hitTargets) == 0 {
										return ActionResult{}
									}
									cb := ActionResult{Buffs: e.selfHitBuffs(ctx.ActorID)}
									for _, tid := range hitTargets {
										cb.Buffs = append(cb.Buffs, BuffEvent{
											TargetID:   tid,
											CasterID:   ctx.ActorID,
											TemplateID: erBuffSpSlow,
											Stacks:     1,
											DurationMS: 1500,
										})
										if hbf != nil && hbf(tid, erBuffRMark, ctx.ActorID) {
											tx, ty := curX, curY
											for _, ac := range actors {
												if ac.ID == tid {
													tx, ty = ac.X, ac.Y
													break
												}
											}
											e.applyMarkProc(ctx, tid, tx, ty, &cb)
										}
									}
									return cb
								},
								OnAreaHitMonsters: func(hitMonsters []uint32) ActionResult {
									if len(hitMonsters) == 0 {
										return ActionResult{}
									}
									return ActionResult{
										Buffs:              e.selfHitBuffs(ctx.ActorID),
										HealSelfMissingPct: 1.0 - math.Pow(1.0-0.075, float64(len(hitMonsters))),
									}
								},
							}},
							Buffs: buffs,
							SlotSwaps: []SlotSwapEvent{{
								SlotNo:             2,
								SkillID:            nextSkill,
								CooldownMS:         500,
								KeepServerCooldown: true,
							}},
						}
					},
				}},
			}
		}

		// Phase 3: 3 piercing waves with 0.75^index decay
		e.phase = 1
		e.phaseEndMS = 0
		e.sp3Healed = make(map[uint32]bool)
		waveBudget := &VolleyBudget{PerTargetDecay: 0.75}
		base := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
		fires := make([]FireEvent, 0, 3)
		for _, deg := range []float64{-15, 0, 15} {
			rad := base + deg*math.Pi/180.0
			ex := ctx.PosX + int16(math.Round(600*math.Cos(rad)))
			ey := ctx.PosY + int16(math.Round(600*math.Sin(rad)))
			fires = append(fires, FireEvent{
				Template:     erSkillSp3,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ex,
				DestY:        ey,
				Speed:        800,
				DamageMult:   2.0,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
				Budget:       waveBudget,
			})
		}
		return ActionResult{
			BypassCooldown: true,
			Fires:          fires,
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
			},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:           2,
				SkillID:          erSkillSp1,
				PreserveCooldown: true,
			}},
		}

	case 3, 10:
		buffs := []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: erBuffRSelf1, Stacks: 1, DurationMS: 5000},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: erBuffRSelf2, Stacks: 1, DurationMS: 5000},
		}
		return ActionResult{
			Skills: []SkillEvent{{
				Template: erSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: erSkillR, CooldownMS: 6000}},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    erSkillR,
				StartX:      ctx.PosX,
				StartY:      ctx.PosY,
				DestX:       ctx.PosX,
				DestY:       ctx.PosY,
				Radius:      192,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  1.36,
				OnHitBuffs:  []uint32{erBuffDebArm, erBuffDebEDef, erBuffRLift},
				OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
					if len(hitTargets) == 0 {
						return ActionResult{}
					}
					cb := ActionResult{Buffs: e.selfHitBuffs(ctx.ActorID)}
					for _, tid := range hitTargets {
						if ctx.HasBuffFrom != nil && ctx.HasBuffFrom(tid, erBuffRMark, ctx.ActorID) {
							tx, ty := ctx.PosX, ctx.PosY
							for _, ac := range ctx.Actors {
								if ac.ID == tid {
									tx, ty = ac.X, ac.Y
									break
								}
							}
							e.applyMarkProc(ctx, tid, tx, ty, &cb)
						}
						cb.Buffs = append(cb.Buffs, BuffEvent{
							TargetID:   tid,
							CasterID:   ctx.ActorID,
							TemplateID: erBuffRMark,
							Stacks:     1,
							DurationMS: 5000,
						})
						var pollLanding func(elapsed int, sawLift bool) DelayedAction
						targetIDCopy := tid
						pollLanding = func(elapsed int, sawLift bool) DelayedAction {
							return DelayedAction{
								DelayMS: 20,
								RunEx: func(live *DelayedContext) ActionResult {
									e.mu.Lock()
									stale := e.epoch != epoch
									e.mu.Unlock()
									if stale {
										return ActionResult{}
									}
									if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetIDCopy) {
										return ActionResult{}
									}
									hasLift := false
									if live != nil && live.HasBuffFrom != nil {
										hasLift = live.HasBuffFrom(targetIDCopy, erBuffRLift, ctx.ActorID)
									}
									if hasLift || (!sawLift && elapsed < 1000) {
										return ActionResult{
											Delayed: []DelayedAction{pollLanding(elapsed+20, sawLift || hasLift)},
										}
									}
									return ActionResult{
										Buffs: []BuffEvent{{
											TargetID:   targetIDCopy,
											CasterID:   ctx.ActorID,
											TemplateID: erBuffRLand,
											Stacks:     1,
											DurationMS: 2000,
										}},
									}
								},
							}
						}
						cb.Delayed = append(cb.Delayed, pollLanding(20, false))
					}
					return cb
				},
				OnAreaHitMonsters: func(hitMonsters []uint32) ActionResult {
					if len(hitMonsters) == 0 {
						return ActionResult{}
					}
					return ActionResult{Buffs: e.selfHitBuffs(ctx.ActorID)}
				},
			}},
			Buffs: buffs,
		}
	}

	return ActionResult{}
}

func (e *ErlangBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	res := ActionResult{
		Buffs: append(e.selfHitBuffs(ctx.ActorID),
			BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: erBuffDebArm, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: erBuffDebEDef, Stacks: 1, DurationMS: 2000},
		),
	}
	if ctx.HasBuffFrom != nil && ctx.HasBuffFrom(targetID, erBuffRMark, ctx.ActorID) {
		tx, ty := ctx.HitX, ctx.HitY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.TargetX, ctx.TargetY
		}
		e.applyMarkProc(ctx, targetID, tx, ty, &res)
	}
	if template == erSkillSp3 {
		if e.sp3Healed == nil {
			e.sp3Healed = make(map[uint32]bool)
		}
		if !e.sp3Healed[targetID] {
			e.sp3Healed[targetID] = true
			if ctx.NonTankTarget {
				res.HealSelfMissingPct = 0.075
			} else {
				res.HealSelfMissingPct = 0.15
			}
		}
	}
	return res
}
