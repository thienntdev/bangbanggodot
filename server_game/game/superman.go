package game

import (
	"math"
	"sync"
	"time"
)

const (
	smBasicLaser       = uint32(328100) // Nhiệt Xạ Tuyến (1.0x physical)
	smPassiveAura      = uint32(328131) // Gang Thép Chi Khu (aura buff)
	smSkillE           = uint32(328201) // Bay Lao Tới
	smBuffEDash        = uint32(328212) // Buff trạng thái lướt E
	smBuffEStun        = uint32(328222) // Choáng 750ms khi trúng E
	smSkillSpace       = uint32(328301) // Ném Sức Mạnh
	smBuffSpMark       = uint32(328303) // Đánh dấu bị ném trong 1s
	smBuffSpFX1        = uint32(328304) // Hiệu ứng đáp đất 1
	smBuffSpStun       = uint32(328306) // Choáng / hất tung khi đáp đất
	smBuffSpFX2        = uint32(328307) // Hiệu ứng đáp đất 2
	smObjSpWarning     = uint32(328311) // Vật thể cảnh báo vùng đáp
	smSkillR           = uint32(328401) // Tia Nhiệt
	smBuffRBurn        = uint32(328402) // Thiêu đốt 15% Công Vật Lý / giây trong 3s
	smBuffRSlow        = uint32(205)    // Làm chậm 30% trong 1.5s
	smMaxThrowWallSpan = DefaultMaxThrowWallSpan
)

// SupermanBehavior implements TankID 10000053 (Superman / Thân Thể Thép + Tia Nhiệt).
type SupermanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	nearby     int
	nextAuraMS int64

	rEpoch  uint64
	rActive bool

	leapEpoch     uint64
	leapActive    bool
	leapUntilMS   int64
	leapWarnObjID uint32
}

func init() {
	RegisterTankBehavior(10000053, func() ActorBehavior {
		return &SupermanBehavior{}
	})
}

func (s *SupermanBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nearby = 0
	s.nextAuraMS = 0
	s.rEpoch++
	s.rActive = false
	s.leapEpoch++
	s.leapActive = false
	s.leapUntilMS = 0
	s.leapWarnObjID = 0
}

func (s *SupermanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: smPassiveAura,
			InstID:     smPassiveAura,
			Stacks:     1,
		}},
	}
}

// IsMoveLocked locks player walk input during Space fallback self-leap flight.
func (s *SupermanBehavior) IsMoveLocked(nowMs int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leapActive && nowMs < s.leapUntilMS
}

// OnControl interrupts Space self-leap flight and R 0.25s charge when hit by hard CC or forced displacement.
func (s *SupermanBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && templateID != 0) {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	interrupt := templateID == 0 || templateID == 357402 || templateID == 367303 || templateID == 354404 ||
		templateID == 487402 || templateID == 488402
	if !interrupt {
		if tpl, ok := GetBuffTemplate(templateID); ok {
			switch tpl.EffectType {
			case BuffEffectStun, BuffEffectCharm, BuffEffectSilence, BuffEffectBanSkills, BuffEffectBanActions, 56:
				interrupt = true
			case BuffEffectRoot:
				interrupt = s.leapActive
			}
		}
	}
	if !interrupt {
		return ActionResult{}
	}

	var res ActionResult
	if s.rActive {
		s.rActive = false
		s.rEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: smSkillR})
	}
	if s.leapActive {
		s.leapActive = false
		s.leapEpoch++
		s.leapUntilMS = 0
		warnID := s.leapWarnObjID
		s.leapWarnObjID = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: smSkillSpace})
		if warnID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: warnID, ObjectKind: 4})
		}
		if templateID != 0 {
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		}
	}
	return res
}

func (s *SupermanBehavior) solarHealResult(hitCount int) ActionResult {
	if hitCount <= 0 {
		return ActionResult{}
	}
	return ActionResult{HealSelfMaxPct: 0.04}
}

func smPickSpaceTarget(ctx *ActorContext, destX, destY int16) (ActorPosSnapshot, bool) {
	if ctx == nil {
		return ActorPosSnapshot{}, false
	}
	var best ActorPosSnapshot
	bestAimDist := math.MaxFloat64
	bestSelfDist := math.MaxFloat64
	found := false
	for _, act := range ctx.Actors {
		if !act.Alive || act.Camp == ctx.Camp || act.ID == ctx.ActorID || act.Untargetable || act.InStasis {
			continue
		}
		selfDist := math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY))
		if selfDist > 240 {
			continue
		}
		aimDist := math.Hypot(float64(act.X-destX), float64(act.Y-destY))
		if !found || aimDist < bestAimDist-1e-6 || (math.Abs(aimDist-bestAimDist) <= 1e-6 && (selfDist < bestSelfDist-1e-6 || (math.Abs(selfDist-bestSelfDist) <= 1e-6 && act.ID < best.ID))) {
			best = act
			bestAimDist = aimDist
			bestSelfDist = selfDist
			found = true
		}
	}
	return best, found
}

func smBeamWallClip(solidWalls, dynWater []WallRect, fx, fy, endX, endY int16) (int16, int16) {
	beamX, beamY := endX, endY
	bestFrac := 2.0
	if len(solidWalls) > 0 {
		if hit, frac := SegmentHitsWall(solidWalls, float64(fx), float64(fy), float64(endX), float64(endY)); hit && frac >= 0 && frac <= 1.0 && frac < bestFrac {
			bestFrac = frac
		}
	}
	if len(dynWater) > 0 {
		if hit, frac := SegmentHitsWall(dynWater, float64(fx), float64(fy), float64(endX), float64(endY)); hit && frac >= 0 && frac <= 1.0 && frac < bestFrac {
			bestFrac = frac
		}
	}
	if bestFrac <= 1.0 {
		beamX = fx + int16(math.Round(float64(endX-fx)*bestFrac))
		beamY = fy + int16(math.Round(float64(endY-fy)*bestFrac))
	}
	return beamX, beamY
}

func (s *SupermanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.SlotOnCD {
		return ActionResult{}
	}
	s.mu.Lock()
	if s.leapActive && time.Now().UnixMilli() < s.leapUntilMS {
		s.mu.Unlock()
		return ActionResult{}
	}
	s.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   smBasicLaser,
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
		dashWalls := ctx.DashWalls
		if len(dashWalls) == 0 {
			dashWalls = ctx.Walls
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClipTankMotion(dashWalls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-ctx.PosX), float64(ly-ctx.PosY))
		scaledESpd := float64(GetGamePace().ScaleDashSpeed(600))
		if scaledESpd <= 0 {
			scaledESpd = 600
		}
		durMS := uint32(math.Round(dist * 1000.0 / scaledESpd))
		if durMS < 100 {
			durMS = 100
		}
		dirX, dirY := 0.0, 0.0
		if dist > 0 {
			dirX = float64(lx-ctx.PosX) / dist
			dirY = float64(ly-ctx.PosY) / dist
		}
		pushX := lx + int16(math.Round(dirX*72))
		pushY := ly + int16(math.Round(dirY*72))
		actorID := ctx.ActorID

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    smSkillE,
				CooldownMS: 6000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    600,
				MoveType: 3,
			}},
			Buffs: []BuffEvent{{
				TargetID:   actorID,
				TemplateID: smBuffEDash,
				InstID:     smBuffEDash,
				Stacks:     1,
				DurationMS: durMS,
			}},
			Skills: []SkillEvent{{
				Template: smSkillE,
				TargetID: actorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:        "rect",
				Template:     smSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        lx,
				DestY:        ly,
				Radius:       dist,
				HalfWidth:    48,
				School:       "physical",
				DamageMult:   1.75,
				OnHitBuffs:   []uint32{smBuffEStun},
				PushTargets:  true,
				PushDestX:    pushX,
				PushDestY:    pushY,
				PushSpeed:    480,
				PushMoveType: 1,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					c := hitCount
					if c > 4 {
						c = 4
					}
					var buffs []BuffEvent
					for i := 1; i <= 4; i++ {
						if i != c {
							buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, InstID: uint32(328230 + i)})
						}
					}
					buffs = append(buffs, BuffEvent{
						TargetID:   actorID,
						TemplateID: uint32(328230 + c),
						InstID:     uint32(328230 + c),
						Stacks:     1,
						DurationMS: 4000,
					})
					return ActionResult{
						DamageReducePct: 0.15 * float64(c),
						DamageReduceMS:  4000,
						HealSelfMaxPct:  0.04,
						Buffs:           buffs,
					}
				},
			}},
		}

	case 2:
		actorID := ctx.ActorID
		solidWalls := ctx.SolidWalls
		if len(solidWalls) == 0 {
			solidWalls = ctx.Walls
		}
		landWalls := ctx.DashWalls
		if len(landWalls) == 0 {
			landWalls = ctx.Walls
		}
		rawDestX, rawDestY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 528, false)
		grabbed, hasTarget := smPickSpaceTarget(ctx, destX, destY)

		// Fallback Self-Leap: no enemy within 240px OR selected target is CC-immune.
		if !hasTarget || grabbed.CCImmune {
			lx, ly := ClearTankLeapLanding(landWalls, ctx.DynamicWater, ctx.PosX, ctx.PosY, rawDestX, rawDestY, ctx.Bounds)
			scaledSpd := float64(GetGamePace().ScaleDashSpeed(720))
			if scaledSpd <= 0 {
				scaledSpd = 720
			}
			dist := math.Hypot(float64(lx-ctx.PosX), float64(ly-ctx.PosY))
			durMS := int(math.Round(dist * 1000.0 / scaledSpd))
			if durMS < 150 {
				durMS = 150
			}
			s.mu.Lock()
			s.leapEpoch++
			leapEp := s.leapEpoch
			s.leapActive = true
			s.leapUntilMS = now + int64(durMS)
			s.leapWarnObjID = 0
			s.mu.Unlock()

			return ActionResult{
				BypassMPCost: true,
				Cooldowns: []CooldownEvent{{
					SlotNo:     2,
					SkillID:    smSkillSpace,
					CooldownMS: 20000,
				}},
				Moves: []MoveEvent{{
					TargetID:        0,
					FromX:           ctx.PosX,
					FromY:           ctx.PosY,
					DestX:           lx,
					DestY:           ly,
					Speed:           720,
					MoveType:        4,
					UseThrowPacket:  true,
					ThrowDurationMS: uint32(durMS),
					ThrowType:       1,
				}},
				Skills: []SkillEvent{{
					Template: smSkillSpace,
					TargetID: actorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
				}},
				Objects: []ObjectEvent{{
					Template:        smObjSpWarning,
					PosX:            lx,
					PosY:            ly,
					Camp:            ctx.Camp,
					OwnerID:         actorID,
					LifeMS:          durMS,
					DestroyOnExpire: true,
					OnSpawned: func(objID uint32) {
						s.mu.Lock()
						if s.leapEpoch == leapEp && s.leapActive {
							s.leapWarnObjID = objID
						}
						s.mu.Unlock()
					},
				}},
				Delayed: []DelayedAction{{
					DelayMS: durMS,
					RunEx: func(live *DelayedContext) ActionResult {
						s.mu.Lock()
						if s.leapEpoch != leapEp || !s.leapActive {
							s.mu.Unlock()
							return ActionResult{}
						}
						s.leapActive = false
						s.leapUntilMS = 0
						s.leapWarnObjID = 0
						s.mu.Unlock()

						if live != nil && (live.Controlled || live.Stunned || live.SelfExiled) {
							return ActionResult{}
						}
						slamX, slamY := lx, ly
						if live != nil && (live.PosX != 0 || live.PosY != 0) {
							slamX, slamY = live.PosX, live.PosY
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   smSkillSpace,
								StartX:     slamX,
								StartY:     slamY,
								DestX:      slamX,
								DestY:      slamY,
								Radius:     120,
								School:     "physical",
								DamageMult: 2.50,
								OnHitBuffs: []uint32{smBuffSpFX1, smBuffSpFX2},
								ConditionalBuffs: []BuffEvent{{
									TemplateID: smBuffSpStun,
									InstID:     smBuffSpStun,
									Stacks:     1,
									DurationMS: 500,
								}},
								OnAreaHit: s.solarHealResult,
							}},
						}
					},
				}},
			}
		}

		// Grab & Throw nearest enemy within 240px (closest to aimed cursor).
		lx, ly, wallSlam := ClearThrowLanding(solidWalls, landWalls, grabbed.X, grabbed.Y, rawDestX, rawDestY, ctx.Bounds, smMaxThrowWallSpan)
		solarHealed := false
		claimSolarHeal := func(hitCount int) ActionResult {
			if hitCount <= 0 {
				return ActionResult{}
			}
			s.mu.Lock()
			already := solarHealed
			if !already {
				solarHealed = true
			}
			s.mu.Unlock()
			if already {
				return ActionResult{}
			}
			return ActionResult{HealSelfMaxPct: 0.04}
		}

		grabbedID := grabbed.ID
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    smSkillSpace,
				CooldownMS: 20000,
			}},
			Skills: []SkillEvent{{
				Template: smSkillSpace,
				TargetID: grabbedID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			Objects: []ObjectEvent{{
				Template:        smObjSpWarning,
				PosX:            lx,
				PosY:            ly,
				Camp:            ctx.Camp,
				OwnerID:         actorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:               "circle",
				Template:            smSkillSpace,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               ctx.PosX,
				DestY:               ctx.PosY,
				TargetID:            grabbedID,
				Radius:              240,
				School:              "physical",
				DamageMult:          1.50,
				OnHitBuffs:          []uint32{smBuffSpMark},
				PushTargets:         true,
				PushDestX:           rawDestX,
				PushDestY:           rawDestY,
				PushOverWalls:       true,
				PushThrowMaxSpan:    smMaxThrowWallSpan,
				PushUseThrowPacket:  true,
				PushThrowDurationMS: 1000,
				PushMoveType:        4,
				OnAreaHit:           claimSolarHeal,
			}},
			Delayed: []DelayedAction{{
				DelayMS:     1000,
				RunEvenDead: true,
				RunEx: func(live *DelayedContext) ActionResult {
					landX, landY := lx, ly
					if live != nil {
						for _, act := range live.Actors {
							if act.ID == grabbedID && act.Alive {
								// If pushed/cleansed elsewhere mid-flight, keep explosion at impact landing unless close.
								if math.Hypot(float64(act.X-lx), float64(act.Y-ly)) <= 72 {
									landX, landY = act.X, act.Y
								}
								break
							}
						}
					}
					if wallSlam {
						return ActionResult{
							AreaHits: []AreaHitEvent{
								{
									Shape:           "circle",
									Template:        smSkillSpace,
									StartX:          landX,
									StartY:          landY,
									DestX:           landX,
									DestY:           landY,
									ExcludeTargetID: grabbedID,
									Radius:          120,
									School:          "physical",
									DamageMult:      3.20,
									OnHitBuffs:      []uint32{smBuffSpStun, smBuffSpFX1, smBuffSpFX2},
									OnAreaHit:       claimSolarHeal,
								},
								{
									Shape:      "circle",
									Template:   smSkillSpace,
									StartX:     landX,
									StartY:     landY,
									DestX:      landX,
									DestY:      landY,
									TargetID:   grabbedID,
									Radius:     120,
									School:     "physical",
									DamageMult: 4.80,
									SkipNPCs:   true,
									OnHitBuffs: []uint32{smBuffSpFX1, smBuffSpFX2},
									ConditionalBuffs: []BuffEvent{{
										TemplateID: smBuffSpStun,
										InstID:     smBuffSpStun,
										Stacks:     1,
										DurationMS: 1500,
									}},
									OnAreaHit: claimSolarHeal,
								},
							},
						}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   smSkillSpace,
							StartX:     landX,
							StartY:     landY,
							DestX:      landX,
							DestY:      landY,
							Radius:     120,
							School:     "physical",
							DamageMult: 3.20,
							OnHitBuffs: []uint32{smBuffSpStun, smBuffSpFX1, smBuffSpFX2},
							OnAreaHit:  claimSolarHeal,
						}},
					}
				},
			}},
		}

	case 3, 10:
		actorID := ctx.ActorID
		aimDX, aimDY := Aimed(0, 0, destX-ctx.PosX, destY-ctx.PosY, 480, true)
		if aimDX == 0 && aimDY == 0 {
			aimDX = 480
		}
		fallbackWalls := ctx.SolidWalls
		if len(fallbackWalls) == 0 {
			fallbackWalls = ctx.Walls
		}
		fallbackDynWater := ctx.DynamicWater

		s.mu.Lock()
		s.rEpoch++
		rEp := s.rEpoch
		s.rActive = true
		s.mu.Unlock()

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    smSkillR,
				CooldownMS: 8000,
			}},
			Skills: []SkillEvent{{
				Template: smSkillR,
				TargetID: actorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX + aimDX,
				DestY:    ctx.PosY + aimDY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 250,
				RunEx: func(live *DelayedContext) ActionResult {
					s.mu.Lock()
					if s.rEpoch != rEp || !s.rActive {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.rActive = false
					s.mu.Unlock()

					if live != nil && (live.Stunned || live.Silenced || live.SelfExiled || (live.IsTargetAlive != nil && !live.IsTargetAlive(actorID))) {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: smSkillR}},
						}
					}

					fx, fy := ctx.PosX, ctx.PosY
					walls := fallbackWalls
					dynWater := fallbackDynWater
					if live != nil {
						if live.PosX != 0 || live.PosY != 0 {
							fx, fy = live.PosX, live.PosY
						}
						if len(live.SolidWalls) > 0 {
							walls = live.SolidWalls
						} else if len(live.BulletWalls) > 0 {
							walls = live.BulletWalls
						}
						if len(live.DynamicWater) > 0 {
							dynWater = live.DynamicWater
						}
					}
					endX, endY := fx+aimDX, fy+aimDY
					beamX, beamY := smBeamWallClip(walls, dynWater, fx, fy, endX, endY)
					beamLen := math.Hypot(float64(beamX-fx), float64(beamY-fy))

					var beamBulletID uint32
					return ActionResult{
						Skills: []SkillEvent{{
							Template: smSkillR,
							TargetID: actorID,
							StartX:   fx,
							StartY:   fy,
							DestX:    beamX,
							DestY:    beamY,
						}},
						Fires: []FireEvent{{
							Template:         smSkillR,
							StartX:           fx,
							StartY:           fy,
							DestX:            beamX,
							DestY:            beamY,
							Speed:            4800,
							LifeMS:           100,
							IgnoreActors:     true,
							ThroughWalls:     true,
							SkipDirectDamage: true,
							BlowOnEnd:        true,
							OnSpawned: func(bid uint32) {
								beamBulletID = bid
							},
						}},
						AreaHits: []AreaHitEvent{{
							Shape:                 "rect",
							Template:              smSkillR,
							StartX:                fx,
							StartY:                fy,
							DestX:                 beamX,
							DestY:                 beamY,
							Radius:                beamLen,
							HalfWidth:             48,
							School:                "physical",
							DamageMult:            1.50,
							StunnedOrThrownMult:   1.50,
							StunnedOrThrownBuff:   smBuffSpMark,
							BlockedByDynamicWater: true,
							OnHitBuffs:            []uint32{smBuffRBurn},
							ConditionalBuffs: []BuffEvent{{
								TemplateID: smBuffRSlow,
								InstID:     smBuffRSlow,
								Stacks:     1,
								DurationMS: 1500,
							}},
							OnAreaHit: s.solarHealResult,
						}},
						Delayed: []DelayedAction{{
							DelayMS:     350,
							RunEvenDead: true,
							Run: func() ActionResult {
								if beamBulletID == 0 {
									return ActionResult{}
								}
								return ActionResult{ExpiredBullets: []uint32{beamBulletID}}
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (s *SupermanBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if nowMs >= s.nextAuraMS {
		s.nextAuraMS = nowMs + 1000
		count := 0
		for _, act := range ctx.Actors {
			if !act.Alive || act.Camp == ctx.Camp || act.ID == ctx.ActorID {
				continue
			}
			if math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY)) <= 408 {
				count++
				if count == 5 {
					break
				}
			}
		}
		if count != s.nearby {
			if s.nearby > 0 {
				for _, base := range []uint32{328100, 328110, 328120} {
					bid := base + uint32(s.nearby)
					res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: bid})
				}
			}
			s.nearby = count
		}
		if count > 0 {
			for _, base := range []uint32{328100, 328110, 328120} {
				bid := base + uint32(count)
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 1200})
			}
		}
	}

	return res
}
