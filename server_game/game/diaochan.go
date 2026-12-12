package game

import (
	"math"
	"sync"
	"time"
)

const (
	dcTankID uint32 = 10000074

	dcBasicAttack uint32 = 348100
	dcPassive1    uint32 = 348101
	dcPassive2    uint32 = 348102
	dcBuffExplFX  uint32 = 348122
	dcBuffRoot    uint32 = 348123

	dcSkillE       uint32 = 348201
	dcBuffEImm     uint32 = 348202
	dcBuffEAuto    uint32 = 348203
	dcBuffEPass    uint32 = 348204
	dcBuffESpeed   uint32 = 348205
	dcBuffEDashFX  uint32 = 348211
	dcSkillEFlower uint32 = 348211

	dcSkillSpaceGo  uint32 = 348301
	dcSkillSpaceRet uint32 = 348311
	dcBuffFanHitFX  uint32 = 348313
	dcBuffSpaceCCIm uint32 = 348321

	dcSkillR        uint32 = 348401
	dcBuffCharm     uint32 = 348402
	dcBuffCharmSlow uint32 = 348403
	dcBuffCharmMove uint32 = 348404
)

var dcMarkBuffs = [4]uint32{348111, 348112, 348113, 348114}

type dcMark struct {
	count   int
	untilMS int64
}

func init() {
	RegisterTankBehavior(dcTankID, func() ActorBehavior {
		return &DiaoChanBehavior{}
	})
}

// DiaoChanBehavior implements Diao Chan (10000074) matching diaochan_actions.py.
type DiaoChanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	windupEpoch       uint64
	initialized       bool
	spawnBuffSent     bool
	marks             map[uint32]dcMark
	spaceCharges      int
	spaceNextChargeMS int64
	readySkill        uint32
	readyUntilMS      int64
	dashUntilMS       int64
}

func (d *DiaoChanBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.windupEpoch++
	d.spawnBuffSent = false
	d.marks = make(map[uint32]dcMark)
	if !d.initialized {
		d.initialized = true
		d.spaceCharges = 3
		d.spaceNextChargeMS = 0
	}
	d.readySkill = 0
	d.readyUntilMS = 0
	d.dashUntilMS = 0
}

func (d *DiaoChanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.spawnBuffSent = true
	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: dcPassive1, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: dcPassive2, Stacks: 1, DurationMS: 0},
		},
	}
	if d.spaceCharges < 3 || d.spaceNextChargeMS > 0 {
		res.Cooldowns = []CooldownEvent{{
			SlotNo:       2,
			SkillID:      dcSkillSpaceGo,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(d.spaceCharges),
			NextChargeMS: uint64(d.spaceNextChargeMS),
		}}
	}
	return res
}

func (d *DiaoChanBehavior) IsMoveLocked(nowMS int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.readyUntilMS > nowMS || d.dashUntilMS > nowMS
}

func (d *DiaoChanBehavior) addMarkLocked(targetID uint32, tx, ty int16, energyAtk float64, now int64) ActionResult {
	if d.marks == nil {
		d.marks = make(map[uint32]dcMark)
	}
	m := d.marks[targetID]
	if now >= m.untilMS {
		m.count = 0
	}
	var res ActionResult
	for _, bid := range dcMarkBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: bid})
	}
	if m.count < 4 {
		m.count++
		m.untilMS = now + 4000
		d.marks[targetID] = m
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: dcMarkBuffs[m.count-1],
			Stacks:     1,
			DurationMS: 4000,
		})
		return res
	}
	// 5th hit detonates 4 marks -> 192px true damage 1.0 * EnergyAtk + 500ms root
	delete(d.marks, targetID)
	if energyAtk <= 0 {
		energyAtk = 282.0
	}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   targetID,
		TemplateID: dcBuffExplFX,
		Stacks:     1,
		DurationMS: 375,
	})
	res.AreaHits = []AreaHitEvent{{
		Shape:       "circle",
		Template:    dcPassive1,
		StartX:      tx,
		StartY:      ty,
		DestX:       tx,
		DestY:       ty,
		Radius:      192,
		ExactCenter: true,
		School:      "true",
		RawOverride: energyAtk,
		DamageMult:  1.0,
		Lifesteal:   0.25,
		OnHitBuffs:  []uint32{dcBuffRoot},
	}}
	return res
}

func (d *DiaoChanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD || d.readyUntilMS > now || d.dashUntilMS > now {
		return ActionResult{}
	}
	if destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		fireCD := uint32(550)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = uint32(ctx.FireIntervalMS)
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       dcBasicAttack,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
			Fires: []FireEvent{{
				Template:   dcBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		// E (348201): 100ms windup -> dash 360px + 1s immune + 4 homing flowers (200..650ms)
		rawDestX, rawDestY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)
		dashX, dashY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, rawDestX, rawDestY, ctx.Bounds)
		d.readySkill = dcSkillE
		d.readyUntilMS = now + 100
		ep := d.epoch
		wep := d.windupEpoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dcSkillE,
				CooldownMS: 6000,
			}},
			Moves: []MoveEvent{{
				TargetID: ctx.ActorID,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: dcSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    dashX,
				DestY:    dashY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep || d.windupEpoch != wep || d.readySkill != dcSkillE {
						return ActionResult{}
					}
					d.readySkill = 0
					d.readyUntilMS = 0
					if live != nil && live.Controlled {
						d.windupEpoch++
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: dcSkillE}},
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					rDestX, rDestY := Aimed(sx, sy, destX, destY, 360, true)
					dX, dY := ClipTankMotion(ctx.Walls, sx, sy, rDestX, rDestY, ctx.Bounds)
					dashDist := math.Hypot(float64(dX-sx), float64(dY-sy))
					dashDur := int64(math.Round(dashDist * 1000.0 / 960.0))
					d.dashUntilMS = time.Now().UnixMilli() + dashDur

					var flowerDelayed []DelayedAction
					var spawnFlower func(idx int) DelayedAction
					spawnFlower = func(idx int) DelayedAction {
						delay := 200
						if idx > 0 {
							delay = 150
						}
						return DelayedAction{
							DelayMS: delay,
							RunEx: func(fLive *DelayedContext) ActionResult {
								d.mu.Lock()
								defer d.mu.Unlock()
								if d.epoch != ep {
									return ActionResult{}
								}
								fx, fy := dX, dY
								var actors []ActorPosSnapshot
								if fLive != nil {
									fx, fy = fLive.PosX, fLive.PosY
									actors = append(actors, fLive.Actors...)
									actors = append(actors, fLive.NPCs...)
								}
								maxRange := 480.0
								if idx == 0 {
									maxRange = 336.0
								}
								var best *ActorPosSnapshot
								bestDist := maxRange + 1.0
								for i := range actors {
									a := &actors[i]
									if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
										continue
									}
									dist := math.Hypot(float64(a.X-fx), float64(a.Y-fy))
									if dist > maxRange {
										continue
									}
									isNPC := a.IsStructure || a.ID >= 0x0E000000
									bestIsNPC := best != nil && (best.IsStructure || best.ID >= 0x0E000000)
									if best == nil || (!isNPC && bestIsNPC) || (isNPC == bestIsNPC && (dist < bestDist || (dist == bestDist && a.ID < best.ID))) {
										best = a
										bestDist = dist
									}
								}
								if idx == 0 && best == nil && len(actors) > 0 {
									return ActionResult{}
								}
								var out ActionResult
								if best != nil {
									out.Fires = []FireEvent{{
										Template:     dcSkillEFlower,
										StartX:       fx,
										StartY:       fy,
										DestX:        best.X,
										DestY:        best.Y,
										Speed:        600,
										LifeMS:       5000,
										DamageMult:   0.5,
										School:       "energy",
										Lifesteal:    0.25,
										ThroughWalls: true,
										TargetID:     best.ID,
									}}
								} else if len(actors) == 0 {
									// Fallback for minimal unit tests without live actors
									tx, ty := Aimed(fx, fy, destX, destY, 480, true)
									out.Fires = []FireEvent{{
										Template:     dcSkillEFlower,
										StartX:       fx,
										StartY:       fy,
										DestX:        tx,
										DestY:        ty,
										Speed:        600,
										LifeMS:       5000,
										DamageMult:   0.5,
										School:       "energy",
										Lifesteal:    0.25,
										ThroughWalls: true,
									}}
								}
								if idx < 3 {
									out.Delayed = []DelayedAction{spawnFlower(idx + 1)}
								}
								return out
							},
						}
					}
					flowerDelayed = append(flowerDelayed, spawnFlower(0))

					return ActionResult{
						ImmuneMS: 1000,
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    dX,
							DestY:    dY,
							Speed:    960,
							MoveType: 3,
						}},
						Skills: []SkillEvent{{
							Template: dcSkillE,
							TargetID: ctx.ActorID,
							StartX:   sx,
							StartY:   sy,
							DestX:    dX,
							DestY:    dY,
						}},
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: dcBuffEImm, Stacks: 1, DurationMS: 1000},
							{TargetID: ctx.ActorID, TemplateID: dcBuffEAuto, Stacks: 1, DurationMS: 300},
							{TargetID: ctx.ActorID, TemplateID: dcBuffEPass, Stacks: 1, DurationMS: 2000},
							{TargetID: ctx.ActorID, TemplateID: dcBuffESpeed, Stacks: 1, DurationMS: 2000},
							{TargetID: ctx.ActorID, TemplateID: dcBuffEDashFX, Stacks: 1, DurationMS: 1000},
						},
						Delayed: flowerDelayed,
					}
				},
			}},
		}

	case 2:
		// Space (348301 -> 348311): 3 charges (8s recharge), 3 fans out (0.6x) and return (1.8x)
		if d.spaceCharges <= 0 {
			return ActionResult{}
		}
		d.spaceCharges--
		if d.spaceNextChargeMS == 0 {
			d.spaceNextChargeMS = now + 8000
		}
		d.readySkill = dcSkillSpaceGo
		d.readyUntilMS = now + 100
		ep := d.epoch
		wep := d.windupEpoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       dcSkillSpaceGo,
				CooldownMS:    3000,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(d.spaceCharges),
				NextChargeMS:  uint64(d.spaceNextChargeMS),
			}},
			Moves: []MoveEvent{{
				TargetID: ctx.ActorID,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: dcSkillSpaceGo,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: dcBuffSpaceCCIm,
				Stacks:     1,
				DurationMS: 2000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep || d.windupEpoch != wep || d.readySkill != dcSkillSpaceGo {
						return ActionResult{}
					}
					d.readySkill = 0
					d.readyUntilMS = 0
					if live != nil && live.Controlled {
						d.windupEpoch++
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: dcSkillSpaceGo}},
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}

					baseAngle := math.Atan2(float64(destY-sy), float64(destX-sx))
					var outFires []FireEvent
					var endpoints [3][2]int16
					for i, deg := range []float64{-15, 0, 15} {
						rad := baseAngle + deg*math.Pi/180.0
						ex := sx + int16(math.Round(480*math.Cos(rad)))
						ey := sy + int16(math.Round(480*math.Sin(rad)))
						endpoints[i] = [2]int16{ex, ey}
						outFires = append(outFires, FireEvent{
							Template:         dcSkillSpaceGo,
							StartX:           sx,
							StartY:           sy,
							DestX:            ex,
							DestY:            ey,
							Speed:            600,
							DamageMult:       0.6,
							School:           "energy",
							Lifesteal:        0.25,
							Piercing:         true,
							ThroughWalls:     true,
							HitRadius:        84,
							StructureDmgMult: 0.5,
						})
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: dcSkillSpaceGo,
							TargetID: ctx.ActorID,
							StartX:   sx,
							StartY:   sy,
							DestX:    destX,
							DestY:    destY,
						}},
						Fires: outFires,
						Delayed: []DelayedAction{{
							DelayMS: 800,
							RunEx: func(retLive *DelayedContext) ActionResult {
								d.mu.Lock()
								defer d.mu.Unlock()
								if d.epoch != ep {
									return ActionResult{}
								}
								rx, ry := sx, sy
								if retLive != nil {
									rx, ry = retLive.PosX, retLive.PosY
								}
								var retFires []FireEvent
								for _, epPos := range endpoints {
									retFires = append(retFires, FireEvent{
										Template:         dcSkillSpaceRet,
										StartX:           epPos[0],
										StartY:           epPos[1],
										DestX:            rx,
										DestY:            ry,
										Speed:            240,
										LifeMS:           5000,
										DamageMult:       1.8,
										School:           "energy",
										Lifesteal:        0.25,
										Piercing:         true,
										ThroughWalls:     true,
										HitRadius:        84,
										StructureDmgMult: 0.5,
										ReturnToCaster:   true,
									})
								}
								return ActionResult{Fires: retFires}
							},
						}},
					}
				},
			}},
		}

	case 10:
		// R (348401): 100ms windup -> through-walls heart 1.52x energy + 1s charm
		d.readySkill = dcSkillR
		d.readyUntilMS = now + 100
		ep := d.epoch
		wep := d.windupEpoch
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dcSkillR,
				CooldownMS: 8000,
			}},
			Moves: []MoveEvent{{
				TargetID: ctx.ActorID,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: dcSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep || d.windupEpoch != wep || d.readySkill != dcSkillR {
						return ActionResult{}
					}
					d.readySkill = 0
					d.readyUntilMS = 0
					if live != nil && live.Controlled {
						d.windupEpoch++
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: dcSkillR}},
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					ftx, fty := Aimed(sx, sy, destX, destY, 480, true)
					return ActionResult{
						Skills: []SkillEvent{{
							Template: dcSkillR,
							TargetID: ctx.ActorID,
							StartX:   sx,
							StartY:   sy,
							DestX:    ftx,
							DestY:    fty,
						}},
						Fires: []FireEvent{{
							Template:     dcSkillR,
							StartX:       sx,
							StartY:       sy,
							DestX:        ftx,
							DestY:        fty,
							Speed:        600,
							DamageMult:   1.52,
							School:       "energy",
							Lifesteal:    0.25,
							ThroughWalls: true,
							HitRadius:    72,
						}},
					}
				},
			}},
		}
	}
	return ActionResult{}
}

func charmStepAreaHit(targetID uint32, tx, ty, sx, sy int16) *AreaHitEvent {
	dist := math.Hypot(float64(tx-sx), float64(ty-sy))
	if dist <= 72 {
		return nil
	}
	step := dist - 72
	if step > 9.0 {
		step = 9.0
	}
	px, py := Aimed(tx, ty, sx, sy, int16(math.Round(step)), true)
	if px == tx && py == ty {
		return nil
	}
	return &AreaHitEvent{
		Shape:        "target",
		Template:     dcSkillR,
		TargetID:     targetID,
		NoDamage:     true,
		School:       "energy",
		DamageMult:   0,
		PushTargets:  true,
		PushDestX:    px,
		PushDestY:    py,
		PushSpeed:    85,
		PushMoveType: 1,
	}
}

func (d *DiaoChanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if targetID == 0 {
		return ActionResult{}
	}
	switch template {
	case dcSkillEFlower, dcSkillSpaceGo, dcSkillSpaceRet, dcSkillR:
	default:
		return ActionResult{}
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	energyAtk := ctx.EnergyAttack
	if energyAtk <= 0 && ctx.Config != nil {
		energyAtk = ctx.Config.Combat.EnergyAtk
	}
	res := d.addMarkLocked(targetID, ctx.TargetX, ctx.TargetY, energyAtk, now)
	if template == dcSkillEFlower || template == dcSkillSpaceGo || template == dcSkillSpaceRet {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: dcBuffFanHitFX,
			Stacks:     1,
			DurationMS: 400,
		})
	}
	if (template == dcSkillSpaceGo || template == dcSkillSpaceRet) && !ctx.AttackerDead {
		res.CooldownPcts = append(res.CooldownPcts,
			CooldownPctEvent{SlotNo: 1, SkillID: dcSkillE, Factor: 0.70},
			CooldownPctEvent{SlotNo: 10, SkillID: dcSkillR, Factor: 0.70},
		)
	}
	if template == dcSkillR {
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: dcBuffCharm, Stacks: 1, DurationMS: 1000},
			BuffEvent{TargetID: targetID, TemplateID: dcBuffCharmSlow, Stacks: 1, DurationMS: 1500},
			BuffEvent{TargetID: targetID, TemplateID: dcBuffCharmMove, Stacks: 1, DurationMS: 1000},
		)
		ep := d.epoch
		var charmTick func(step int) DelayedAction
		charmTick = func(step int) DelayedAction {
			return DelayedAction{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
						return ActionResult{}
					}
					if live != nil && live.HasBuffFrom != nil && !live.HasBuffFrom(targetID, dcBuffCharm, ctx.ActorID) {
						return ActionResult{}
					}
					sx, sy := ctx.PosX, ctx.PosY
					tx, ty := ctx.TargetX, ctx.TargetY
					if live != nil {
						sx, sy = live.PosX, live.PosY
						for _, a := range live.Actors {
							if a.ID == targetID {
								tx, ty = a.X, a.Y
								break
							}
						}
					}
					var out ActionResult
					if ah := charmStepAreaHit(targetID, tx, ty, sx, sy); ah != nil {
						out.AreaHits = []AreaHitEvent{*ah}
					}
					if step < 9 {
						out.Delayed = []DelayedAction{charmTick(step + 1)}
					}
					return out
				},
			}
		}
		if ah := charmStepAreaHit(targetID, ctx.TargetX, ctx.TargetY, ctx.PosX, ctx.PosY); ah != nil {
			res.AreaHits = append(res.AreaHits, *ah)
		}
		res.Delayed = append(res.Delayed, charmTick(1))
	}
	return res
}

func (d *DiaoChanBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	if (ctx.Controlled || ctx.Killed) && d.readyUntilMS > now && d.readySkill != 0 {
		sk := d.readySkill
		d.readySkill = 0
		d.readyUntilMS = 0
		d.dashUntilMS = 0
		d.windupEpoch++
		if ctx.Killed {
			d.epoch++
		}
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	} else if ctx.Killed {
		d.dashUntilMS = 0
		d.windupEpoch++
		d.epoch++
	}
	return res
}

func (d *DiaoChanBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	var res ActionResult
	if ctx.Controlled && d.readyUntilMS > nowMs && d.readySkill != 0 {
		sk := d.readySkill
		d.readySkill = 0
		d.readyUntilMS = 0
		d.dashUntilMS = 0
		d.windupEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}
	if !d.spawnBuffSent {
		d.spawnBuffSent = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: dcPassive1, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: dcPassive2, Stacks: 1, DurationMS: 0},
		)
	}
	changed := false
	for d.spaceNextChargeMS != 0 && nowMs >= d.spaceNextChargeMS {
		if d.spaceCharges < 3 {
			d.spaceCharges++
			changed = true
		}
		if d.spaceCharges < 3 {
			d.spaceNextChargeMS += 8000
		} else {
			d.spaceNextChargeMS = 0
		}
	}
	if changed {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       2,
			SkillID:      dcSkillSpaceGo,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(d.spaceCharges),
			NextChargeMS: uint64(d.spaceNextChargeMS),
		})
	}
	return res
}
