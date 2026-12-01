package game

import (
	"sync"
	"time"
)

const (
	mgTankID uint32 = 10000097

	mgBasicAttack uint32 = 372100
	mgBuffPassSpd uint32 = 372102
	mgBuffPassImm uint32 = 372103

	mgSkillE      uint32 = 372201
	mgBuffELift   uint32 = 372202
	mgBuffELift2  uint32 = 372204
	mgBuffELand   uint32 = 372206
	mgBuffESplash uint32 = 372207
	mgObjELand    uint32 = 372209

	mgSkillSpace uint32 = 372301
	mgBuffSp2    uint32 = 372302

	mgSkillR  uint32 = 372401
	mgObjR2   uint32 = 372402
	mgObjRVis uint32 = 372403
)

func init() {
	RegisterTankBehavior(mgTankID, func() ActorBehavior {
		return &MagnetoBehavior{}
	})
}

// MagnetoBehavior implements Magneto (10000097) matching magneto_actions.py.
type MagnetoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch uint64
}

func (m *MagnetoBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.epoch++
}

func mgPassiveCallback(actorID uint32) func(hitCount int) ActionResult {
	return func(hitCount int) ActionResult {
		if hitCount <= 0 {
			return ActionResult{}
		}
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: actorID, TemplateID: mgBuffPassSpd, Stacks: 1, DurationMS: 2000},
				{TargetID: actorID, TemplateID: mgBuffPassImm, Stacks: 1, DurationMS: 2000},
			},
		}
	}
}

func (m *MagnetoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	epoch := m.epoch
	_ = time.Now().UnixMilli()

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   mgBasicAttack,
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

	case 1:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Skills:    []SkillEvent{{Template: mgSkillE, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: mgSkillE, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:        mgSkillE,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          700,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 700,
					Run: func() ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   mgSkillE,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     108,
								DamageMult: 0,
								OnHitBuffs: []uint32{mgBuffELift, mgBuffELift2},
							}},
						}
					},
				},
				{
					DelayMS: 2200,
					Run: func() ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							Objects: []ObjectEvent{{
								Template:        mgObjELand,
								PosX:            px,
								PosY:            py,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								DestroyOnExpire: true,
								LifeMS:          400,
							}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   mgSkillE,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     108,
								School:     "energy",
								DamageMult: 1.9,
								OnHitBuffs: []uint32{mgBuffELand, mgBuffESplash},
								OnAreaHit:  mgPassiveCallback(ctx.ActorID),
							}},
						}
					},
				},
			},
		}

	case 2:
		delayed := make([]DelayedAction, 0, 8)
		for tick := 1; tick <= 8; tick++ {
			sub := uint32((tick - 1) % 3)
			delayed = append(delayed, DelayedAction{
				DelayMS: 750 * tick,
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{
							{
								Shape:      "circle",
								Template:   mgSkillSpace,
								StartX:     ctx.PosX,
								StartY:     ctx.PosY,
								DestX:      ctx.PosX,
								DestY:      ctx.PosY,
								Radius:     10000,
								School:     "energy",
								DamageMult: 0.25,
								OnHitBuffs: []uint32{372306 + sub},
								OnAreaHit:  mgPassiveCallback(ctx.ActorID),
							},
							{
								Shape:      "circle",
								Template:   mgSkillSpace,
								StartX:     ctx.PosX,
								StartY:     ctx.PosY,
								DestX:      ctx.PosX,
								DestY:      ctx.PosY,
								Radius:     360,
								School:     "energy",
								DamageMult: 1.25,
								OnHitBuffs: []uint32{372316 + sub},
							},
						},
					}
				},
			})
		}
		return ActionResult{
			Skills:    []SkillEvent{{Template: mgSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: mgSkillSpace, CooldownMS: 30000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: mgSkillSpace, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: mgBuffSp2, Stacks: 1, DurationMS: 6000},
			},
			Delayed: delayed,
		}

	case 10:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Skills:    []SkillEvent{{Template: mgSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: mgSkillR, CooldownMS: 6000}},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					Run: func() ActionResult {
						return ActionResult{
							Skills: []SkillEvent{{Template: mgSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py}},
							Objects: []ObjectEvent{
								{Template: mgObjRVis, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 100},
								{Template: mgSkillR, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 700},
								{Template: mgObjR2, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 1300},
							},
						}
					},
				},
				{
					DelayMS: 1000,
					Run: func() ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   mgSkillR,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     144,
								School:     "energy",
								DamageMult: 1.24,
								OnHitBuffs: []uint32{372411},
								OnAreaHit:  mgPassiveCallback(ctx.ActorID),
							}},
						}
					},
				},
				{
					DelayMS: 1600,
					Run: func() ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{
								{
									Shape:      "circle",
									Template:   mgObjR2,
									StartX:     px,
									StartY:     py,
									DestX:      px,
									DestY:      py,
									Radius:     144,
									School:     "energy",
									DamageMult: 1.83,
									OnAreaHit:  mgPassiveCallback(ctx.ActorID),
								},
								{
									Shape:            "circle",
									Template:         mgObjR2,
									StartX:           px,
									StartY:           py,
									DestX:            px,
									DestY:            py,
									Radius:           144,
									School:           "true",
									TargetMissingPct: 0.10,
								},
							},
						}
					},
				},
			},
		}
	}

	return ActionResult{}
}
