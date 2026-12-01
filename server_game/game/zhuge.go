package game

import (
	"sync"
	"time"
)

const (
	zgTankID uint32 = 10000084

	zgBasicAttack uint32 = 358100

	// Weather 0: Wind
	zgSkillWindE     uint32 = 358501
	zgSkillWindSpace uint32 = 358601
	zgSkillWindR     uint32 = 358401
	zgBuffWindSlow   uint32 = 358503
	zgBuffWindVuln   uint32 = 358505
	zgObjWindCore    uint32 = 358602
	zgObjWindRing    uint32 = 358603
	zgBuffWindPull1  uint32 = 358604
	zgBuffWindPull2  uint32 = 358607

	// Weather 1: Thunder
	zgSkillThE      uint32 = 358201
	zgSkillThSpace  uint32 = 358301
	zgSkillThR      uint32 = 358101
	zgBuffThSelf    uint32 = 358203
	zgBuffThSlow    uint32 = 358204
	zgBuffThMark    uint32 = 358205
	zgObjThField    uint32 = 358303
	zgObjThWarning  uint32 = 358305

	// Weather 2: Fog
	zgSkillFogE      uint32 = 358801
	zgSkillFogSpace  uint32 = 358901
	zgSkillFogR      uint32 = 358701
	zgBuffFogStealth uint32 = 358902
	zgBuffFogSpeed   uint32 = 358903
	zgBuffGuard      uint32 = 358921
	zgBuffCtrSil     uint32 = 358922
	zgBuffCtrDeb     uint32 = 358923
	zgBuffCtrShield  uint32 = 358924
	zgBuffCtrRegen   uint32 = 358925
	zgBuffCtrMP      uint32 = 358926
)

var zgWeatherSlots = [3]map[uint8]uint32{
	{0: zgBasicAttack, 1: zgSkillWindE, 2: zgSkillWindSpace, 10: zgSkillWindR},
	{0: zgBasicAttack, 1: zgSkillThE, 2: zgSkillThSpace, 10: zgSkillThR},
	{0: zgBasicAttack, 1: zgSkillFogE, 2: zgSkillFogSpace, 10: zgSkillFogR},
}

var zgAllWeatherBuffs = []uint32{
	358911, 358912, 358913, 358915,
	358102, 358103, 358104,
	358402, 358403, 358404,
	358702, 358703, 358704,
}

var zgWeatherBuffSets = [3][]uint32{
	{358911, 358912, 358702, 358703, 358704},
	{358913, 358402, 358403, 358404},
	{358915, 358102, 358103, 358104},
}

func init() {
	RegisterTankBehavior(zgTankID, func() ActorBehavior {
		return &ZhugeBehavior{}
	})
}

// ZhugeBehavior implements Gia Cat Luong (10000084) matching zhuge_actions.py.
type ZhugeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch        uint64
	weather      int
	lastEnergyMS int64
	guardUntilMS int64
}

func (z *ZhugeBehavior) OnSpawn(ctx *ActorContext) {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.epoch++
	z.weather = 0
	z.lastEnergyMS = time.Now().UnixMilli()
	z.guardUntilMS = 0
}

func (z *ZhugeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	z.mu.Lock()
	defer z.mu.Unlock()
	if z.lastEnergyMS == 0 {
		z.lastEnergyMS = nowMs
		return ActionResult{}
	}
	if nowMs-z.lastEnergyMS >= 1000 {
		z.lastEnergyMS = nowMs
		return ActionResult{MPGain: 5}
	}
	return ActionResult{}
}

func (z *ZhugeBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	return ActionResult{MPGain: 30}
}

func (z *ZhugeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	z.mu.Lock()
	defer z.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := z.epoch

	if slotNo == 0 {
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   zgBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
	}

	if slotNo == 10 {
		buffs := make([]BuffEvent, 0, len(zgAllWeatherBuffs)+6)
		for _, bid := range zgAllWeatherBuffs {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
		}
		z.weather = (z.weather + 1) % 3
		slots := zgWeatherSlots[z.weather]
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: slots[10], Stacks: 1, DurationMS: 1000})
		for _, bid := range zgWeatherBuffSets[z.weather] {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1})
		}
		return ActionResult{
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 1, SkillID: slots[1], CooldownMS: 0},
				{SlotNo: 2, SkillID: slots[2], CooldownMS: 0},
				{SlotNo: 10, SkillID: slots[10], CooldownMS: 1000},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: slots[1], CooldownMS: 0},
				{SlotNo: 2, SkillID: slots[2], CooldownMS: 0},
				{SlotNo: 10, SkillID: slots[10], CooldownMS: 1000},
			},
		}
	}

	skill, ok := zgWeatherSlots[z.weather][slotNo]
	if !ok {
		return ActionResult{}
	}

	switch skill {
	case zgSkillWindE:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: skill, CooldownMS: 6000}},
			Fires: []FireEvent{{
				Template:     zgSkillWindE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        850,
				DamageMult:   0,
				School:       "energy",
				Piercing:     true,
				ThroughWalls: true,
			}},
		}

	case zgSkillWindSpace:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		delayed := []DelayedAction{{
			DelayMS: 500,
			Run: func() ActionResult {
				return ActionResult{
					Objects: []ObjectEvent{
						{Template: zgObjWindCore, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 3000},
						{Template: zgObjWindRing, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 3000},
					},
				}
			},
		}}
		for tick := 1; tick <= 3; tick++ {
			isFinal := tick == 3
			delayed = append(delayed, DelayedAction{
				DelayMS: 500 + 1000*tick,
				Run: func() ActionResult {
					area := AreaHitEvent{
						Shape:      "circle",
						Template:   zgSkillWindSpace,
						StartX:     px,
						StartY:     py,
						DestX:      px,
						DestY:      py,
						Radius:     196,
						School:     "energy",
						DamageMult: 2.5,
						OnHitBuffs: []uint32{zgBuffWindPull1, zgBuffWindPull2},
					}
					if isFinal {
						area.PushTargets = true
						area.PushDestX = px
						area.PushDestY = py
						area.PushMoveType = 5
					}
					return ActionResult{AreaHits: []AreaHitEvent{area}}
				},
			})
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: skill, CooldownMS: 10000}},
			Objects: []ObjectEvent{{
				Template:        zgSkillWindSpace,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          500,
			}},
			Delayed: delayed,
		}

	case zgSkillThE:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: skill, CooldownMS: 2000}},
			Objects: []ObjectEvent{{
				Template:        zgSkillThE,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          300,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 300,
				Run: func() ActionResult {
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   zgSkillThE,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     120,
							School:     "energy",
							DamageMult: 1.81,
							OnHitBuffs: []uint32{zgBuffThSlow, zgBuffThMark},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								return ActionResult{
									Buffs: []BuffEvent{{
										TargetID:   ctx.ActorID,
										TemplateID: zgBuffThSelf,
										Stacks:     1,
										DurationMS: 5000,
									}},
								}
							},
						}},
					}
				},
			}},
		}

	case zgSkillThSpace:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: skill, CooldownMS: 4000}},
			Objects: []ObjectEvent{
				{Template: zgSkillThSpace, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 1250},
				{Template: zgObjThWarning, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 1250},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 1250,
					Run: func() ActionResult {
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   zgSkillThSpace,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     96,
								School:     "energy",
								DamageMult: 4.62,
							}},
							Objects: []ObjectEvent{{
								Template:        zgObjThField,
								PosX:            px,
								PosY:            py,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								DestroyOnExpire: true,
								LifeMS:          2000,
							}},
						}
					},
				},
				{
					DelayMS: 2250,
					Run: func() ActionResult {
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   zgObjThField,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     96,
								School:     "energy",
								DamageMult: 0.9,
							}},
						}
					},
				},
				{
					DelayMS: 3250,
					Run: func() ActionResult {
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   zgObjThField,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     96,
								School:     "energy",
								DamageMult: 0.9,
							}},
						}
					},
				},
			},
		}

	case zgSkillFogE:
		z.guardUntilMS = now + 2000
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: skill, CooldownMS: 6000}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: zgBuffGuard,
				Stacks:     1,
				DurationMS: 2000,
			}},
		}

	case zgSkillFogSpace:
		px, py := ctx.PosX, ctx.PosY
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: skill, CooldownMS: 6000}},
			Objects: []ObjectEvent{{
				Template:        zgSkillFogSpace,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          1000,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					z.mu.Lock()
					defer z.mu.Unlock()
					if z.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: zgBuffFogStealth, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, TemplateID: zgBuffFogSpeed, Stacks: 1, DurationMS: 3000},
						},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (z *ZhugeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != zgSkillWindE {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   targetID,
			TemplateID: zgSkillWindE,
			Stacks:     1,
			DurationMS: 1000,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   zgSkillWindE,
						TargetID:   targetID,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      ctx.PosX,
						DestY:      ctx.PosY,
						Radius:     1200,
						School:     "energy",
						DamageMult: 1.73,
						OnHitBuffs: []uint32{zgBuffWindSlow, zgBuffWindVuln},
					}},
				}
			},
		}},
	}
}

func (z *ZhugeBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !isSkill || attackerID == 0 || attackerID == ctx.ActorID {
		return ActionResult{}
	}
	z.mu.Lock()
	defer z.mu.Unlock()

	now := time.Now().UnixMilli()
	if z.guardUntilMS <= now {
		return ActionResult{}
	}
	z.guardUntilMS = 0
	epoch := z.epoch

	return ActionResult{
		MPGain: 30,
		Shields: []ShieldEvent{{
			TargetID: ctx.ActorID,
			MaxHPPct: 0.30,
		}},
		Skills: []SkillEvent{{
			Template: zgBuffGuard,
			TargetID: attackerID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   zgBuffGuard,
			TargetID:   attackerID,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     2000,
			School:     "energy",
			DamageMult: 1.17,
			OnHitBuffs: []uint32{zgBuffCtrSil, zgBuffCtrDeb},
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: zgBuffGuard},
			{TargetID: ctx.ActorID, TemplateID: zgBuffCtrShield, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: zgBuffCtrRegen, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: zgBuffCtrMP, Stacks: 1, DurationMS: 2000},
		},
		Delayed: []DelayedAction{
			{
				DelayMS: 1000,
				Run: func() ActionResult {
					z.mu.Lock()
					defer z.mu.Unlock()
					if z.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{HealSelfMaxPct: 0.05, MPGain: 5}
				},
			},
			{
				DelayMS: 2000,
				Run: func() ActionResult {
					z.mu.Lock()
					defer z.mu.Unlock()
					if z.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{HealSelfMaxPct: 0.05, MPGain: 5}
				},
			},
		},
	}
}
