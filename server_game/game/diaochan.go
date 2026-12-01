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
	spawnBuffSent     bool
	marks             map[uint32]dcMark
	spaceCharges      int
	spaceNextChargeMS int64
	readyUntilMS      int64
}

func (d *DiaoChanBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.spawnBuffSent = false
	d.marks = make(map[uint32]dcMark)
	d.spaceCharges = 3
	d.spaceNextChargeMS = 0
	d.readyUntilMS = 0
}

func (d *DiaoChanBehavior) addMarkLocked(targetID uint32, tx, ty int16, now int64) ActionResult {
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
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   targetID,
		TemplateID: dcBuffExplFX,
		Stacks:     1,
		DurationMS: 375,
	})
	res.AreaHits = []AreaHitEvent{{
		Shape:      "circle",
		Template:   dcPassive1,
		StartX:     tx,
		StartY:     ty,
		DestX:      tx,
		DestY:      ty,
		Radius:     192,
		School:     "true",
		DamageMult: 1.0,
		Lifesteal:  0.25,
		OnHitBuffs: []uint32{dcBuffRoot},
	}}
	return res
}

func (d *DiaoChanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if d.readyUntilMS > now {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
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
				Lifesteal:  0.25,
			}},
		}

	case 1:
		// E (348201): 100ms windup -> dash 360px + 1s immune + 4 flowers (200..650ms)
		rawDestX, rawDestY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)
		dashX, dashY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, rawDestX, rawDestY, ctx.Bounds)
		d.readyUntilMS = now + 100
		ep := d.epoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dcSkillE,
				CooldownMS: 6000,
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
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					d.readyUntilMS = 0

					var flowers []DelayedAction
					for idx := 0; idx < 4; idx++ {
						delay := 200 + idx*150
						flowers = append(flowers, DelayedAction{
							DelayMS: delay,
							Run: func() ActionResult {
								d.mu.Lock()
								defer d.mu.Unlock()
								if d.epoch != ep {
									return ActionResult{}
								}
								fx, fy := Aimed(dashX, dashY, destX, destY, 480, false)
								return ActionResult{
									Fires: []FireEvent{{
										Template:     dcSkillEFlower,
										StartX:       dashX,
										StartY:       dashY,
										DestX:        fx,
										DestY:        fy,
										Speed:        600,
										DamageMult:   0.5,
										School:       "energy",
										Lifesteal:    0.25,
										ThroughWalls: true,
									}},
								}
							},
						})
					}

					return ActionResult{
						ImmuneMS: 1000,
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    dashX,
							DestY:    dashY,
							Speed:    960,
							MoveType: 3,
						}},
						Skills: []SkillEvent{{
							Template: dcSkillE,
							TargetID: ctx.ActorID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    dashX,
							DestY:    dashY,
						}},
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: dcBuffEImm, Stacks: 1, DurationMS: 1000},
							{TargetID: ctx.ActorID, TemplateID: dcBuffEAuto, Stacks: 1, DurationMS: 300},
							{TargetID: ctx.ActorID, TemplateID: dcBuffEPass, Stacks: 1, DurationMS: 2000},
							{TargetID: ctx.ActorID, TemplateID: dcBuffESpeed, Stacks: 1, DurationMS: 2000},
							{TargetID: ctx.ActorID, TemplateID: dcBuffEDashFX, Stacks: 1, DurationMS: 1000},
						},
						Delayed: flowers,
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
		d.readyUntilMS = now + 100
		ep := d.epoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dcSkillSpaceGo,
				CooldownMS: 3000,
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
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					d.readyUntilMS = 0

					baseAngle := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
					var outFires []FireEvent
					var endpoints [3][2]int16
					for i, deg := range []float64{-15, 0, 15} {
						rad := baseAngle + deg*math.Pi/180.0
						ex := ctx.PosX + int16(math.Round(480*math.Cos(rad)))
						ey := ctx.PosY + int16(math.Round(480*math.Sin(rad)))
						endpoints[i] = [2]int16{ex, ey}
						outFires = append(outFires, FireEvent{
							Template:     dcSkillSpaceGo,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        ex,
							DestY:        ey,
							Speed:        600,
							DamageMult:   0.6,
							School:       "energy",
							Lifesteal:    0.25,
							Piercing:     true,
							ThroughWalls: true,
						})
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: dcSkillSpaceGo,
							TargetID: ctx.ActorID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    destX,
							DestY:    destY,
						}},
						Fires: outFires,
						Delayed: []DelayedAction{{
							DelayMS: 800,
							Run: func() ActionResult {
								d.mu.Lock()
								defer d.mu.Unlock()
								if d.epoch != ep {
									return ActionResult{}
								}
								var retFires []FireEvent
								for _, epPos := range endpoints {
									retFires = append(retFires, FireEvent{
										Template:     dcSkillSpaceRet,
										StartX:       epPos[0],
										StartY:       epPos[1],
										DestX:        ctx.PosX,
										DestY:        ctx.PosY,
										Speed:        240,
										DamageMult:   1.8,
										School:       "energy",
										Lifesteal:    0.25,
										Piercing:     true,
										ThroughWalls: true,
										TargetID:     ctx.ActorID,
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
		d.readyUntilMS = now + 100
		ep := d.epoch
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dcSkillR,
				CooldownMS: 8000,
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
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					d.readyUntilMS = 0
					return ActionResult{
						Skills: []SkillEvent{{
							Template: dcSkillR,
							TargetID: ctx.ActorID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    tx,
							DestY:    ty,
						}},
						Fires: []FireEvent{{
							Template:     dcSkillR,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        tx,
							DestY:        ty,
							Speed:        600,
							DamageMult:   1.52,
							School:       "energy",
							Lifesteal:    0.25,
							ThroughWalls: true,
						}},
					}
				},
			}},
		}
	}
	return ActionResult{}
}

func (d *DiaoChanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if targetID == 0 {
		return ActionResult{}
	}
	switch template {
	case dcBasicAttack, dcSkillEFlower, dcSkillSpaceGo, dcSkillSpaceRet, dcSkillR:
	default:
		return ActionResult{}
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	res := d.addMarkLocked(targetID, ctx.TargetX, ctx.TargetY, now)
	if template == dcSkillEFlower || template == dcSkillSpaceGo || template == dcSkillSpaceRet {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: dcBuffFanHitFX,
			Stacks:     1,
			DurationMS: 400,
		})
	}
	if template == dcSkillSpaceGo || template == dcSkillSpaceRet {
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
		pullX, pullY := Aimed(ctx.TargetX, ctx.TargetY, ctx.PosX, ctx.PosY, 80, true)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:        "target",
			Template:     dcSkillR,
			TargetID:     targetID,
			School:       "energy",
			DamageMult:   0,
			PushTargets:  true,
			PushDestX:    pullX,
			PushDestY:    pullY,
			PushSpeed:    80,
			PushMoveType: 1,
		})
	}
	return res
}

func (d *DiaoChanBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	var res ActionResult
	if !d.spawnBuffSent {
		d.spawnBuffSent = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: dcPassive1, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: dcPassive2, Stacks: 1, DurationMS: 0},
		)
	}
	for d.spaceNextChargeMS != 0 && nowMs >= d.spaceNextChargeMS {
		if d.spaceCharges < 3 {
			d.spaceCharges++
		}
		if d.spaceCharges < 3 {
			d.spaceNextChargeMS += 8000
		} else {
			d.spaceNextChargeMS = 0
		}
	}
	return res
}
