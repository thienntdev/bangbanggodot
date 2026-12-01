package game

import (
	"math"
	"sync"
	"time"
)

const (
	erTankID uint32 = 10000087

	erBasicAttack uint32 = 361100
	erBuffDebArm  uint32 = 361111
	erBuffDebEDef uint32 = 361112
	erBuffSelfSpd uint32 = 361113
	erBuffSelfArm uint32 = 361114

	erSkillE    uint32 = 361201
	erBulletDog uint32 = 361501
	erSkillE2   uint32 = 361801
	erBuffE2FX  uint32 = 361803

	erSkillSp1    uint32 = 361301
	erSkillSp2    uint32 = 361601
	erSkillSp3    uint32 = 361701
	erBuffSp2Rdy  uint32 = 361303
	erBuffSpGap   uint32 = 361304
	erBuffSpSlow  uint32 = 361305
	erBuffSp3Rdy  uint32 = 361603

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
		return &ErlangBehavior{}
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

	phase      int
	phaseEndMS int64
	phaseGapMS int64

	rMarks map[uint32]int64
}

func (e *ErlangBehavior) OnSpawn(ctx *ActorContext) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.epoch++
	e.dogActive = false
	e.phase = 1
	e.phaseEndMS = 0
	e.phaseGapMS = 0
	e.rMarks = make(map[uint32]int64)
}

func (e *ErlangBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res ActionResult
	if e.dogActive && nowMs >= e.dogFinishMS {
		e.dogActive = false
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: erSkillE, CooldownMS: 0})
	}
	if e.phase > 1 && nowMs >= e.phaseEndMS {
		e.phase = 1
		e.phaseEndMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp2Rdy},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: erBuffSp3Rdy},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: erSkillSp1, CooldownMS: 0})
	}
	return res
}

func (e *ErlangBehavior) selfHitBuffs(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{TargetID: actorID, TemplateID: erBuffSelfSpd, Stacks: 1, DurationMS: 2000},
		{TargetID: actorID, TemplateID: erBuffSelfArm, Stacks: 1, DurationMS: 2000},
	}
}

func (e *ErlangBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := e.epoch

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
				Speed:      600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if e.dogActive && now < e.dogFinishMS {
			frac := float64(now-e.dogBeginMS) / float64(e.dogFinishMS-e.dogBeginMS)
			if frac < 0 {
				frac = 0
			} else if frac > 1 {
				frac = 1
			}
			px := e.dogStartX + int16(math.Round(float64(e.dogEndX-e.dogStartX)*frac))
			py := e.dogStartY + int16(math.Round(float64(e.dogEndY-e.dogStartY)*frac))
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, px, py, ctx.Bounds)
			e.dogActive = false
			return ActionResult{
				BypassCooldown: true,
				Skills: []SkillEvent{{
					Template: erSkillE2,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
					Ready:    1,
				}},
				Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:     1,
					SkillID:    erSkillE,
					CooldownMS: 0,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					Run: func() ActionResult {
						e.mu.Lock()
						defer e.mu.Unlock()
						if e.epoch != epoch {
							return ActionResult{}
						}
						buffs := append(e.selfHitBuffs(ctx.ActorID), BuffEvent{
							TargetID:   ctx.ActorID,
							TemplateID: erBuffE2FX,
							Stacks:     1,
							DurationMS: 375,
						})
						return ActionResult{
							Skills: []SkillEvent{{Template: erSkillE2, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							Moves:  []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   erSkillE2,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     192,
								School:     "physical",
								DamageMult: 2.29,
								OnHitBuffs: []uint32{erBuffDebArm, erBuffDebEDef},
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
		e.dogFinishMS = now + 720

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: erSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     erBulletDog,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1000,
				DamageMult:   1.12,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: erSkillE,
				Stacks:     1,
				DurationMS: 2000,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:     1,
				SkillID:    erSkillE2,
				CooldownMS: 0,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 720,
				Run: func() ActionResult {
					e.mu.Lock()
					defer e.mu.Unlock()
					if e.epoch != epoch || !e.dogActive {
						return ActionResult{}
					}
					e.dogActive = false
					return ActionResult{
						Buffs:     []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: erSkillE}},
						SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: erSkillE, CooldownMS: 0}},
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
					Run: func() ActionResult {
						e.mu.Lock()
						defer e.mu.Unlock()
						if e.epoch != epoch {
							return ActionResult{}
						}
						nowExec := time.Now().UnixMilli()
						e.phase = nextPhase
						e.phaseEndMS = nowExec + 5000
						e.phaseGapMS = nowExec + 500

						buffs := append(e.selfHitBuffs(ctx.ActorID),
							BuffEvent{TargetID: ctx.ActorID, TemplateID: nextBuff, Stacks: 1, DurationMS: 5000},
							BuffEvent{TargetID: ctx.ActorID, TemplateID: erBuffSpGap, Stacks: 1, DurationMS: 500},
						)
						return ActionResult{
							Skills: []SkillEvent{{Template: skill, StartX: sx, StartY: sy, DestX: destX, DestY: destY}},
							AreaHits: []AreaHitEvent{{
								Shape:          "cone",
								Template:       skill,
								StartX:         sx,
								StartY:         sy,
								DestX:          destX,
								DestY:          destY,
								Radius:         192,
								AngleDeg:       180,
								School:         "physical",
								DamageMult:     2.0,
								HealMissingPct: 0.15,
								OnHitBuffs:     []uint32{erBuffDebArm, erBuffDebEDef, erBuffSpSlow},
							}},
							Buffs: buffs,
							SlotSwaps: []SlotSwapEvent{{
								SlotNo:     2,
								SkillID:    nextSkill,
								CooldownMS: 500,
							}},
						}
					},
				}},
			}
		}

		// Phase 3: 3 piercing waves
		e.phase = 1
		e.phaseEndMS = 0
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
				Speed:        750,
				DamageMult:   2.0,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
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
				SlotNo:     2,
				SkillID:    erSkillSp1,
				CooldownMS: 0,
			}},
		}

	case 10:
		buffs := append(e.selfHitBuffs(ctx.ActorID),
			BuffEvent{TargetID: ctx.ActorID, TemplateID: erBuffRSelf1, Stacks: 1, DurationMS: 5000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: erBuffRSelf2, Stacks: 1, DurationMS: 5000},
		)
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
				Shape:      "circle",
				Template:   erSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     192,
				School:     "physical",
				DamageMult: 1.36,
				OnHitBuffs: []uint32{erBuffDebArm, erBuffDebEDef, erBuffRLift, erBuffRMark},
			}},
			Buffs: buffs,
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   erBuffRLand,
							StartX:     ctx.PosX,
							StartY:     ctx.PosY,
							DestX:      ctx.PosX,
							DestY:      ctx.PosY,
							Radius:     300,
							DamageMult: 0,
							ConditionalBuffs: []BuffEvent{{
								TemplateID:  erBuffRLand,
								Stacks:      1,
								DurationMS:  2000,
								RequireBuff: erBuffRMark,
							}},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (e *ErlangBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	res := ActionResult{
		Buffs: append(e.selfHitBuffs(ctx.ActorID),
			BuffEvent{TargetID: targetID, TemplateID: erBuffDebArm, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: targetID, TemplateID: erBuffDebEDef, Stacks: 1, DurationMS: 2000},
		),
	}
	if template == erSkillSp3 {
		res.HealSelfMissingPct = 0.15
	}
	return res
}
