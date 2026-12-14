package game

import (
	"math"
	"sync"
	"time"
)

const (
	fgTankID uint32 = 10000105

	fgBasicAttack uint32 = 380100
	fgPassive1    uint32 = 380101
	fgPassive2    uint32 = 380102
	fgBuffTrail   uint32 = 380111
	fgBuffBurn1   uint32 = 380121
	fgBuffConfuse uint32 = 380126
	fgBuffConfImm uint32 = 380127
	fgMelee1      uint32 = 380141
	fgObjLava     uint32 = 380144
	fgBuffAuraAtk uint32 = 380146
	fgBuffAuraDef uint32 = 380147
	fgObjDeathExp uint32 = 380161

	fgSkillE      uint32 = 380201
	fgObjELand    uint32 = 380202
	fgBuffEJump   uint32 = 380203
	fgSkillELand  uint32 = 380211
	fgBuffEStun   uint32 = 380212
	fgBuffESlow   uint32 = 380213
	fgBuffELand1  uint32 = 380214
	fgBuffELand2  uint32 = 380215
	fgObjEWindup  uint32 = 380221

	fgSkillSpace     uint32 = 380301
	fgBuffSpaceSpd   uint32 = 380301
	fgBuffSpaceReady uint32 = 380302
	fgSkillSpaceHit  uint32 = 380311
	fgBuffSpaceStun  uint32 = 380312

	fgSkillR     uint32 = 380401
	fgBuffRDef   uint32 = 380401
	fgBuffRStage uint32 = 380402
	fgBuffRAura  uint32 = 380411
)

func init() {
	RegisterTankBehavior(fgTankID, func() ActorBehavior {
		return &FireGodBehavior{}
	})
}

type fgLavaPool struct {
	posX     int16
	posY     int16
	nextTick int64
	expireAt int64
}

type fgBurnMark struct {
	stacks      int
	expireAt    int64
	nextStackAt int64
	nextDotAt   int64
	confused    bool
}

// FireGodBehavior implements Hỏa Thần (10000105) matching firegod_actions.py.
type FireGodBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	meleeStage    int // -1 = ranged, 0..2 = melee combo stage
	meleeExpireAt int64

	readyActive bool
	readyUntil  int64
	jumpActive  bool
	jumpUntil   int64

	trailEndAt   int64
	trailNextAt  int64
	trailPrevX   int16
	trailPrevY   int16
	hasTrailPrev bool
	lavaPools    []fgLavaPool
	marks        map[uint32]*fgBurnMark
}

func (f *FireGodBehavior) OnSpawn(ctx *ActorContext) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.epoch++
	f.meleeStage = -1
	f.meleeExpireAt = 0
	f.readyActive = false
	f.readyUntil = 0
	f.jumpActive = false
	f.jumpUntil = 0
	f.trailEndAt = 0
	f.trailNextAt = 0
	f.hasTrailPrev = false
	f.lavaPools = nil
	f.marks = make(map[uint32]*fgBurnMark)
}

func (f *FireGodBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: fgPassive1, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: fgPassive2, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: fgBasicAttack, PreserveCooldown: true}},
	}
}

func (f *FireGodBehavior) IsMoveLocked(nowMs int64) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return (f.readyActive && nowMs < f.readyUntil) || (f.jumpActive && nowMs < f.jumpUntil)
}

func (f *FireGodBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isBasic bool) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !ctx.Controlled && !ctx.Killed {
		return ActionResult{}
	}
	var res ActionResult
	if f.readyActive {
		f.readyActive = false
		f.readyUntil = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: fgSkillE})
	}
	if f.jumpActive {
		f.jumpActive = false
		f.jumpUntil = 0
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
	}
	if ctx.Killed {
		f.epoch++
		f.trailEndAt = 0
		if f.meleeStage >= 0 {
			f.meleeStage = -1
			f.meleeExpireAt = 0
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 1},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 2},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRAura},
			)
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: fgBasicAttack, PreserveCooldown: true})
		}
	}
	return res
}

func (f *FireGodBehavior) beginTrailLocked(ctx *ActorContext, now int64) BuffEvent {
	f.trailEndAt = now + 2000
	f.trailNextAt = now + 300
	f.trailPrevX = ctx.PosX
	f.trailPrevY = ctx.PosY
	f.hasTrailPrev = true
	return BuffEvent{
		TargetID:   ctx.ActorID,
		TemplateID: fgBuffTrail,
		Stacks:     1,
		DurationMS: 2000,
	}
}

func (f *FireGodBehavior) burnTargetLocked(actorID uint32, targetID uint32, now int64) ActionResult {
	if f.marks == nil {
		f.marks = make(map[uint32]*fgBurnMark)
	}
	var res ActionResult
	m, valid := f.marks[targetID]
	if !valid || now >= m.expireAt {
		m = &fgBurnMark{nextDotAt: now + 1000}
		f.marks[targetID] = m
	}
	if now >= m.nextStackAt {
		if m.stacks < 5 {
			m.stacks++
		}
		m.nextStackAt = now + 100
	}
	m.expireAt = now + 3000

	for i := 0; i < 5; i++ {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: fgBuffBurn1 + uint32(i)})
	}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   targetID,
		TemplateID: fgBuffBurn1 + uint32(m.stacks-1),
		Stacks:     1,
		DurationMS: 3000,
	})
	if m.stacks == 5 && !m.confused {
		m.confused = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: fgBuffConfuse,
			Stacks:     1,
			DurationMS: 1000,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 1000,
			Run: func() ActionResult {
				return ActionResult{
					Buffs: []BuffEvent{{
						TargetID:   targetID,
						TemplateID: fgBuffConfImm,
						Stacks:     1,
						DurationMS: 4000,
					}},
				}
			},
		})
	}
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: actorID, TemplateID: fgBuffAuraAtk, Stacks: 1, DurationMS: 1100},
		BuffEvent{TargetID: actorID, TemplateID: fgBuffAuraDef, Stacks: 1, DurationMS: 1100},
	)
	return res
}

func (f *FireGodBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	var res ActionResult
	if ctx.Controlled {
		if f.readyActive {
			f.readyActive = false
			f.readyUntil = 0
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: fgSkillE})
		}
		if f.jumpActive {
			f.jumpActive = false
			f.jumpUntil = 0
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		}
	}

	if f.meleeStage >= 0 && f.meleeExpireAt > 0 && nowMs >= f.meleeExpireAt {
		f.meleeStage = -1
		f.meleeExpireAt = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 1},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 2},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRAura},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: fgBasicAttack, PreserveCooldown: true})
	}

	if f.trailEndAt > 0 && nowMs <= f.trailEndAt && nowMs >= f.trailNextAt {
		f.trailNextAt = nowMs + 300
		if !f.hasTrailPrev || math.Hypot(float64(ctx.PosX-f.trailPrevX), float64(ctx.PosY-f.trailPrevY)) > 0 {
			f.trailPrevX = ctx.PosX
			f.trailPrevY = ctx.PosY
			f.hasTrailPrev = true
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        fgObjLava,
				PosX:            ctx.PosX,
				PosY:            ctx.PosY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          6000,
				DestroyOnExpire: true,
			})
			f.lavaPools = append(f.lavaPools, fgLavaPool{
				posX:     ctx.PosX,
				posY:     ctx.PosY,
				nextTick: nowMs + 1000,
				expireAt: nowMs + 6000,
			})
		}
	}

	if len(f.lavaPools) > 0 {
		remaining := f.lavaPools[:0]
		for i := range f.lavaPools {
			p := &f.lavaPools[i]
			if nowMs >= p.nextTick && nowMs <= p.expireAt {
				p.nextTick = nowMs + 1000
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    fgObjLava,
					StartX:      p.posX,
					StartY:      p.posY,
					DestX:       p.posX,
					DestY:       p.posY,
					Radius:      72,
					ExactCenter: true,
					SkipNPCs:    true,
					School:      "energy",
					NoDamage:    true,
					OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
						f.mu.Lock()
						defer f.mu.Unlock()
						var out ActionResult
						t := time.Now().UnixMilli()
						for _, tid := range hitTargets {
							b := f.burnTargetLocked(ctx.ActorID, tid, t)
							out.Buffs = append(out.Buffs, b.Buffs...)
							out.Delayed = append(out.Delayed, b.Delayed...)
						}
						return out
					},
				})
			}
			if nowMs < p.expireAt {
				remaining = append(remaining, *p)
			}
		}
		f.lavaPools = remaining
	}

	if len(f.marks) > 0 {
		anyActive := false
		for tid, m := range f.marks {
			if nowMs >= m.nextDotAt && nowMs <= m.expireAt {
				m.nextDotAt = nowMs + 1000
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    fgBuffBurn1 + uint32(m.stacks-1),
					TargetID:    tid,
					ExactCenter: true,
					SkipNPCs:    true,
					School:      "true",
					Periodic:    true,
					IgnoreArmor: true,
					DamageMult:  0.25 * float64(m.stacks),
				})
			}
			if nowMs >= m.expireAt {
				delete(f.marks, tid)
			} else {
				anyActive = true
			}
		}
		if anyActive {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: fgBuffAuraAtk, Stacks: 1, DurationMS: 1100},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: fgBuffAuraDef, Stacks: 1, DurationMS: 1100},
			)
		}
	}

	return res
}

func (f *FireGodBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	f.mu.Lock()
	m, ok := f.marks[victimID]
	if ok {
		delete(f.marks, victimID)
	}
	f.mu.Unlock()

	now := time.Now().UnixMilli()
	if !ok || now > m.expireAt || m.stacks <= 0 {
		return ActionResult{}
	}
	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.PosX, ctx.PosY
	}
	stacks := m.stacks
	mult := 1.0 + 0.25*float64(stacks-1)
	return ActionResult{
		Objects: []ObjectEvent{{
			Template:        fgObjDeathExp + uint32(stacks-1),
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          300,
			DestroyOnExpire: true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 300,
			Run: func() ActionResult {
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:       "circle",
						Template:    fgObjDeathExp + uint32(stacks-1),
						StartX:      tx,
						StartY:      ty,
						DestX:       tx,
						DestY:       ty,
						Radius:      168,
						ExactCenter: true,
						SkipNPCs:    true,
						School:      "true",
						IgnoreArmor: true,
						DamageMult:  mult,
					}},
				}
			},
		}},
	}
}

func (f *FireGodBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	if ctx.SlotOnCD || f.readyActive || f.jumpActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	epoch := f.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		fireCD := BasicFireCooldownMS(ctx)
		if f.meleeStage < 0 || f.meleeStage > 2 {
			tx, ty := Aimed(startX, startY, destX, destY, 480, false)
			return ActionResult{
				Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: fgBasicAttack, CooldownMS: fireCD, ExactCooldown: true}},
				Fires: []FireEvent{{
					Template:   fgBasicAttack,
					StartX:     startX,
					StartY:     startY,
					DestX:      tx,
					DestY:      ty,
					Speed:      700,
					DamageMult: 1.0,
					School:     "energy",
					Basic:      true,
				}},
			}
		}

		stage := f.meleeStage
		skillID := fgMelee1 + uint32(stage)
		shape := "cone"
		radius := 192.0
		angle := 180.0
		if stage == 2 {
			shape = "circle"
			radius = 216.0
			angle = 0
		}

		var buffs []BuffEvent
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + uint32(stage)})
		nextSlotSkill := fgBasicAttack
		if stage < 2 {
			f.meleeStage = stage + 1
			f.meleeExpireAt = now + 2000
			nextSlotSkill = fgMelee1 + uint32(f.meleeStage)
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: fgBuffRStage + uint32(f.meleeStage), Stacks: 1, DurationMS: 2000})
		} else {
			f.meleeStage = -1
			f.meleeExpireAt = 0
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRAura})
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: nextSlotSkill, CooldownMS: fireCD, ExactCooldown: true}},
			Skills:    []SkillEvent{{Template: skillID, StartX: startX, StartY: startY, DestX: destX, DestY: destY}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextSlotSkill, PreserveCooldown: true}},
			AreaHits: []AreaHitEvent{{
				Shape:                    shape,
				Template:                 skillID,
				StartX:                   startX,
				StartY:                   startY,
				DestX:                    destX,
				DestY:                    destY,
				Radius:                   radius,
				AngleDeg:                 angle,
				ExactCenter:              true,
				School:                   "energy",
				DamageMult:               1.5,
				Basic:                    true,
				Lifesteal:                0.75,
				NonTankLifestealHalf:     true,
				RequireHPLossForCallback: true,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						CooldownPcts: []CooldownPctEvent{{SlotNo: 1, SkillID: fgSkillE, Factor: 0.9}},
					}
				},
			}},
		}

	case 1:
		trailBuff := f.beginTrailLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		f.readyActive = true
		f.readyUntil = now + 300

		return ActionResult{
			Skills:    []SkillEvent{{Template: fgSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: fgSkillE, CooldownMS: 8000}},
			Buffs:     []BuffEvent{trailBuff},
			Objects: []ObjectEvent{{
				Template:        fgObjEWindup,
				PosX:            startX,
				PosY:            startY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          300,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					RunEx: func(cctx *DelayedContext) ActionResult {
						f.mu.Lock()
						if f.epoch != epoch || !f.readyActive {
							f.mu.Unlock()
							return ActionResult{}
						}
						f.readyActive = false
						f.readyUntil = 0
						if cctx != nil && cctx.Controlled {
							f.mu.Unlock()
							return ActionResult{
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: fgSkillE}},
							}
						}
						f.jumpActive = true
						f.jumpUntil = time.Now().UnixMilli() + 550
						f.mu.Unlock()

						curX, curY := startX, startY
						if cctx != nil {
							curX, curY = cctx.PosX, cctx.PosY
						}
						landX, landY := ClearTankLanding(ctx.Walls, curX, curY, tx, ty, ctx.Bounds)
						spd := int16(math.Max(1, math.Hypot(float64(landX-curX), float64(landY-curY))*2))
						return ActionResult{
							Moves: []MoveEvent{{TargetID: 0, DestX: landX, DestY: landY, Speed: spd, MoveType: 4}},
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: fgBuffEJump, Stacks: 1, DurationMS: 800}},
							Objects: []ObjectEvent{{
								Template:        fgObjELand,
								PosX:            landX,
								PosY:            landY,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								LifeMS:          200,
								DestroyOnExpire: true,
							}},
						}
					},
				},
				{
					DelayMS: 850,
					RunEx: func(cctx *DelayedContext) ActionResult {
						f.mu.Lock()
						if f.epoch != epoch || !f.jumpActive {
							f.mu.Unlock()
							return ActionResult{}
						}
						f.jumpActive = false
						f.jumpUntil = 0
						f.mu.Unlock()

						posX, posY := lx, ly
						if cctx != nil {
							posX, posY = cctx.PosX, cctx.PosY
						}
						return ActionResult{
							Skills: []SkillEvent{{Template: fgSkillELand, StartX: posX, StartY: posY, DestX: posX, DestY: posY}},
							Buffs: []BuffEvent{
								{TargetID: ctx.ActorID, TemplateID: fgBuffELand1, Stacks: 1, DurationMS: 2000},
								{TargetID: ctx.ActorID, TemplateID: fgBuffELand2, Stacks: 1, DurationMS: 2000},
							},
							AreaHits: []AreaHitEvent{{
								Shape:                    "circle",
								Template:                 fgSkillELand,
								StartX:                   posX,
								StartY:                   posY,
								DestX:                    posX,
								DestY:                    posY,
								Radius:                   192,
								ExactCenter:              true,
								School:                   "energy",
								DamageMult:               2.29,
								EdgeFalloff:              0.5,
								RequireHPLossForCallback: true,
								OnHitBuffs:               []uint32{fgBuffEStun},
								OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
									f.mu.Lock()
									defer f.mu.Unlock()
									var out ActionResult
									t := time.Now().UnixMilli()
									for _, tid := range hitTargets {
										b := f.burnTargetLocked(ctx.ActorID, tid, t)
										out.Buffs = append(out.Buffs, b.Buffs...)
										out.Delayed = append(out.Delayed, b.Delayed...)
									}
									if len(hitTargets) > 0 {
										ids := append([]uint32(nil), hitTargets...)
										out.Delayed = append(out.Delayed, DelayedAction{
											DelayMS: 500,
											Run: func() ActionResult {
												var slow ActionResult
												for _, tid := range ids {
													slow.Buffs = append(slow.Buffs, BuffEvent{
														TargetID:   tid,
														TemplateID: fgBuffESlow,
														Stacks:     1,
														DurationMS: 1500,
													})
												}
												return slow
											},
										})
									}
									return out
								},
							}},
						}
					},
				},
			},
		}

	case 2:
		trailBuff := f.beginTrailLocked(ctx, now)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: fgSkillSpace, CooldownMS: 20000}},
			Buffs: []BuffEvent{
				trailBuff,
				{TargetID: ctx.ActorID, TemplateID: fgBuffSpaceSpd, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: fgBuffSpaceReady, Stacks: 1, DurationMS: 2000},
			},
			Delayed: []DelayedAction{{
				DelayMS: 2000,
				RunEx: func(cctx *DelayedContext) ActionResult {
					f.mu.Lock()
					valid := f.epoch == epoch
					f.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					posX, posY := ctx.PosX, ctx.PosY
					if cctx != nil {
						posX, posY = cctx.PosX, cctx.PosY
					}
					return ActionResult{
						Skills: []SkillEvent{{Template: fgSkillSpaceHit, StartX: posX, StartY: posY, DestX: posX, DestY: posY}},
						AreaHits: []AreaHitEvent{
							{
								Shape:                    "circle",
								Template:                 fgSkillSpaceHit,
								StartX:                   posX,
								StartY:                   posY,
								DestX:                    posX,
								DestY:                    posY,
								Radius:                   192,
								ExactCenter:              true,
								School:                   "energy",
								DamageMult:               7.25,
								EdgeFalloff:              0.5,
								RequireHPLossForCallback: true,
								OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
									f.mu.Lock()
									defer f.mu.Unlock()
									var out ActionResult
									t := time.Now().UnixMilli()
									for _, tid := range hitTargets {
										b := f.burnTargetLocked(ctx.ActorID, tid, t)
										out.Buffs = append(out.Buffs, b.Buffs...)
										out.Delayed = append(out.Delayed, b.Delayed...)
									}
									return out
								},
							},
							{
								Shape:       "circle",
								Template:    fgSkillSpaceHit,
								StartX:      posX,
								StartY:      posY,
								DestX:       posX,
								DestY:       posY,
								Radius:      96,
								ExactCenter: true,
								SkipNPCs:    true,
								School:      "energy",
								NoDamage:    true,
								OnHitBuffs:  []uint32{fgBuffSpaceStun},
							},
						},
					}
				},
			}},
		}

	case 3, 10:
		trailBuff := f.beginTrailLocked(ctx, now)
		f.meleeStage = 0
		f.meleeExpireAt = now + 2000
		shieldAmt := int32(380)
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			shieldAmt = int32(ctx.Config.Combat.EnergyAtk * 1.5)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: fgSkillR, CooldownMS: 8000}},
			Shields:   []ShieldEvent{{TargetID: ctx.ActorID, Amount: shieldAmt}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: fgMelee1, PreserveCooldown: true}},
			Buffs: []BuffEvent{
				trailBuff,
				{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 1},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 2},
				{TargetID: ctx.ActorID, TemplateID: fgBuffRDef, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: fgBuffRStage, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: fgBuffRAura, Stacks: 1},
			},
		}
	}

	return ActionResult{}
}
