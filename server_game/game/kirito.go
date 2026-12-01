package game

import (
	"math"
	"sync"
	"time"
)

const (
	kiTankID uint32 = 10000096

	kiBasicNormal uint32 = 371100
	kiBasicBlade  uint32 = 371131
	kiBuffLifest  uint32 = 371132

	kiBuffRescue   uint32 = 371111
	kiBuffRescueFX uint32 = 371113
	kiBuffEmpSlot  uint32 = 371121
	kiBuffEmpSpd   uint32 = 371122
	kiBuffEmpMove  uint32 = 371123
	kiBuffEmp4     uint32 = 371124

	kiSkillE     uint32 = 371201
	kiBuffECarry uint32 = 371221
	kiBuffEStun  uint32 = 371232

	kiSkillSpace  uint32 = 371301
	kiBuffSp2     uint32 = 371302
	kiBuffSpStun  uint32 = 371305
	kiBuffSpVan   uint32 = 371306
	kiBuffSpEnd   uint32 = 371307
	kiObjSpEnd    uint32 = 371308
	kiSkillSpFin  uint32 = 371321
	kiBuffSpCut1  uint32 = 371312
	kiBuffSpCut2  uint32 = 371313
	kiBuffSpCut3  uint32 = 371314

	kiSkillR    uint32 = 371401
	kiObjRStart uint32 = 371402
	kiObjREnd   uint32 = 371404
	kiBuffRDeb  uint32 = 371405
	kiObjRVis   uint32 = 371411
)

func init() {
	RegisterTankBehavior(kiTankID, func() ActorBehavior {
		return &KiritoBehavior{}
	})
}

// KiritoBehavior implements Kirito (10000096) matching kirito_actions.py.
type KiritoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch        uint64
	empUntilMS   int64
	rescueNextMS int64
}

func (k *KiritoBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.epoch++
	k.empUntilMS = 0
	k.rescueNextMS = 0
}

func (k *KiritoBehavior) empowerLocked(actorID uint32, now int64) ActionResult {
	k.empUntilMS = now + 3000
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: actorID, TemplateID: kiBuffEmpSlot, Stacks: 1, DurationMS: 3000},
			{TargetID: actorID, TemplateID: kiBuffEmpSpd, Stacks: 1, DurationMS: 1500},
			{TargetID: actorID, TemplateID: kiBuffEmpMove, Stacks: 1, DurationMS: 2000},
			{TargetID: actorID, TemplateID: kiBuffEmp4, Stacks: 1, DurationMS: 2000},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:     0,
			SkillID:    kiBasicBlade,
			CooldownMS: 0,
		}},
	}
}

func (k *KiritoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := k.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		fires := []FireEvent{{
			Template:   kiBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      tx,
			DestY:      ty,
			Speed:      700,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}}
		if k.empUntilMS > now {
			k.empUntilMS = 0
			base := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
			for _, deg := range []float64{-144, -72, 72, 144} {
				rad := base + deg*math.Pi/180.0
				ex := ctx.PosX + int16(math.Round(480*math.Cos(rad)))
				ey := ctx.PosY + int16(math.Round(480*math.Sin(rad)))
				fires = append(fires, FireEvent{
					Template:   kiBasicBlade,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      ex,
					DestY:      ey,
					Speed:      600,
					DamageMult: 0.75,
					School:     "physical",
					Basic:      true,
					Lifesteal:  0.25,
				})
			}
			return ActionResult{
				Fires: fires,
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSlot},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSpd},
				},
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: kiBasicNormal, CooldownMS: 0}},
			}
		}
		return ActionResult{Fires: fires}

	case 1:
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 336, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		durMS := int(math.Max(50, math.Round(dist/1200.0*1000.0)))

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: kiSkillE, CooldownMS: 6000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 1200, MoveType: 3}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: kiSkillE, Stacks: 1, DurationMS: uint32(durMS)}},
			AreaHits: []AreaHitEvent{{
				Shape:              "rect",
				Template:           kiSkillE,
				StartX:             startX,
				StartY:             startY,
				DestX:              lx,
				DestY:              ly,
				Radius:             336,
				HalfWidth:          48,
				School:             "physical",
				DamageMult:         1.0,
				OnHitBuffs:         []uint32{kiBuffECarry},
				PushTargets:        true,
				PushDestX:          lx,
				PushDestY:          ly,
				PushSpeed:          1200,
				PushMoveType:       1,
				WallSlamMissingPct: 0.20,
				WallSlamBuff:       kiBuffEStun,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					k.mu.Lock()
					defer k.mu.Unlock()
					return k.empowerLocked(ctx.ActorID, time.Now().UnixMilli())
				},
			}},
		}

	case 2:
		sx, sy := ctx.PosX, ctx.PosY
		fx, fy := Aimed(sx, sy, destX, destY, 224, true)
		delayed := make([]DelayedAction, 0, 16)
		for i := 0; i < 15; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 100 * i,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   kiSkillSpace,
							StartX:     sx,
							StartY:     sy,
							DestX:      sx,
							DestY:      sy,
							Radius:     216,
							School:     "physical",
							DamageMult: 0.4,
							OnHitBuffs: []uint32{kiBuffSpCut1, kiBuffSpCut2, kiBuffSpCut3},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								k.mu.Lock()
								defer k.mu.Unlock()
								return k.empowerLocked(ctx.ActorID, time.Now().UnixMilli())
							},
						}},
					}
				},
			})
		}
		delayed = append(delayed, DelayedAction{
			DelayMS: 1500,
			Run: func() ActionResult {
				k.mu.Lock()
				defer k.mu.Unlock()
				if k.epoch != epoch {
					return ActionResult{}
				}
				return ActionResult{
					Skills: []SkillEvent{{Template: kiSkillSpFin, StartX: sx, StartY: sy, DestX: fx, DestY: fy}},
					Objects: []ObjectEvent{{
						Template:        kiObjSpEnd,
						PosX:            sx,
						PosY:            sy,
						Camp:            ctx.Camp,
						OwnerID:         ctx.ActorID,
						DestroyOnExpire: true,
						LifeMS:          100,
					}},
					AreaHits: []AreaHitEvent{
						{
							Shape:      "rect",
							Template:   kiSkillSpFin,
							StartX:     sx,
							StartY:     sy,
							DestX:      fx,
							DestY:      fy,
							Radius:     224,
							HalfWidth:  150,
							School:     "physical",
							DamageMult: 1.75,
							OnHitBuffs: []uint32{kiBuffSpStun, kiBuffSpEnd},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								k.mu.Lock()
								defer k.mu.Unlock()
								return k.empowerLocked(ctx.ActorID, time.Now().UnixMilli())
							},
						},
						{
							Shape:            "rect",
							Template:         kiSkillSpFin,
							StartX:           sx,
							StartY:           sy,
							DestX:            fx,
							DestY:            fy,
							Radius:           224,
							HalfWidth:        150,
							School:           "true",
							TargetMissingPct: 0.20,
						},
					},
				}
			},
		})

		return ActionResult{
			ImmuneMS:  1500,
			Skills:    []SkillEvent{{Template: kiSkillSpace, StartX: sx, StartY: sy, DestX: fx, DestY: fy}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: kiSkillSpace, CooldownMS: 25000}},
			Objects: []ObjectEvent{{
				Template:        kiSkillSpace,
				PosX:            sx,
				PosY:            sy,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          1500,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: kiBuffSpVan, Stacks: 1, DurationMS: 1500},
				{TargetID: ctx.ActorID, TemplateID: kiBuffSp2, Stacks: 1, DurationMS: 1500},
			},
			Delayed: delayed,
		}

	case 10:
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 360, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			Skills:    []SkillEvent{{Template: kiSkillR, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: kiSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:        kiObjRVis,
				PosX:            lx,
				PosY:            ly,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          450,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 50,
					Run: func() ActionResult {
						return ActionResult{
							ImmuneMS: 500,
							Moves:    []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
							Buffs:    []BuffEvent{{TargetID: ctx.ActorID, TemplateID: kiSkillR, Stacks: 1, DurationMS: 500}},
							Objects: []ObjectEvent{
								{Template: kiObjRStart, PosX: startX, PosY: startY, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 700},
								{Template: kiObjREnd, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 500},
							},
						}
					},
				},
				{
					DelayMS: 550,
					Run: func() ActionResult {
						k.mu.Lock()
						defer k.mu.Unlock()
						if k.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   kiSkillR,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     144,
								School:     "physical",
								DamageMult: 1.27,
								OnHitBuffs: []uint32{kiBuffRDeb},
								OnAreaHit: func(hitCount int) ActionResult {
									if hitCount <= 0 {
										return ActionResult{}
									}
									k.mu.Lock()
									defer k.mu.Unlock()
									return k.empowerLocked(ctx.ActorID, time.Now().UnixMilli())
								},
							}},
						}
					},
				},
			},
		}
	}

	return ActionResult{}
}

func (k *KiritoBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != kiBasicBlade {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: kiBuffLifest,
			Stacks:     1,
			DurationMS: 5000,
		}},
	}
}

func (k *KiritoBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Rescued {
		return ActionResult{}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now().UnixMilli()
	if now < k.rescueNextMS {
		return ActionResult{}
	}
	k.rescueNextMS = now + 30000
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: kiBuffRescue, Stacks: 1, DurationMS: 1500},
			{TargetID: ctx.ActorID, TemplateID: kiBuffRescueFX, Stacks: 1, DurationMS: 900},
		},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: kiSkillE, CooldownMS: 0},
			{SlotNo: 10, SkillID: kiSkillR, CooldownMS: 0},
		},
	}
}
