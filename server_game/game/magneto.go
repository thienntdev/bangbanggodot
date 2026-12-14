package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

const (
	mgTankID uint32 = 10000097

	mgBasicAttack uint32 = 372100
	mgBuffPassive uint32 = 372101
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

	epoch      uint64
	rEpoch     uint64
	readyUntil int64
}

func (m *MagnetoBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.epoch++
	m.rEpoch++
	m.readyUntil = 0
}

func (m *MagnetoBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mgBuffPassive, Stacks: 1, DurationMS: 0}},
	}
}

func (m *MagnetoBehavior) IsMoveLocked(nowMS int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.readyUntil > nowMS
}

func (m *MagnetoBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.readyUntil <= 0 {
		return ActionResult{}
	}
	m.readyUntil = 0
	m.rEpoch++
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: mgSkillR}},
	}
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
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := m.epoch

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
				Speed:      686,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		var liftedMu sync.Mutex
		liftedIDs := make(map[uint32]bool)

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
					RunEx: func(live *DelayedContext) ActionResult {
						m.mu.Lock()
						if m.epoch != epoch {
							m.mu.Unlock()
							return ActionResult{}
						}
						m.mu.Unlock()

						var buffs []BuffEvent
						if live != nil {
							liftedMu.Lock()
							for _, a := range live.Actors {
								if !a.Alive || a.HP <= 0 || a.Camp == ctx.Camp || a.Untargetable {
									continue
								}
								if math.Hypot(float64(a.X-px), float64(a.Y-py)) <= 108.0 {
									if !a.CCImmune {
										liftedIDs[a.ID] = true
										buffs = append(buffs,
											BuffEvent{TargetID: a.ID, TemplateID: mgBuffELift, Stacks: 1, DurationMS: 1500},
											BuffEvent{TargetID: a.ID, TemplateID: mgBuffELift2, Stacks: 1, DurationMS: 1500},
										)
									}
								}
							}
							liftedMu.Unlock()
						}
						return ActionResult{
							Buffs: buffs,
							AreaHits: []AreaHitEvent{{
								Shape:                 "circle",
								Template:              mgSkillE,
								StartX:                px,
								StartY:                py,
								DestX:                 px,
								DestY:                 py,
								Radius:                108,
								ExactCenter:           true,
								BlockedByDynamicWater: true,
								NoDamage:              true,
								OnHitBuffs:            []uint32{mgBuffELift},
							}},
						}
					},
				},
				{
					DelayMS: 2200,
					RunEx: func(live *DelayedContext) ActionResult {
						m.mu.Lock()
						if m.epoch != epoch {
							m.mu.Unlock()
							return ActionResult{}
						}
						m.mu.Unlock()

						if live == nil {
							return ActionResult{}
						}
						liftedMu.Lock()
						direct := make(map[uint32]bool, len(liftedIDs))
						for id := range liftedIDs {
							direct[id] = true
						}
						liftedMu.Unlock()

						var res ActionResult
						victims := make(map[uint32]bool)
						for _, a := range live.Actors {
							if !a.Alive || a.HP <= 0 || a.Camp == ctx.Camp {
								continue
							}
							if !direct[a.ID] && (live.HasBuffFrom == nil || !live.HasBuffFrom(a.ID, mgBuffELift, ctx.ActorID)) {
								continue
							}
							direct[a.ID] = true
							victims[a.ID] = true
							res.Buffs = append(res.Buffs, BuffEvent{TargetID: a.ID, TemplateID: mgBuffELand, Stacks: 1, DurationMS: 400})
							res.Objects = append(res.Objects, ObjectEvent{
								Template:        mgObjELand,
								PosX:            a.X,
								PosY:            a.Y,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								DestroyOnExpire: true,
								LifeMS:          400,
							})
							for _, other := range live.Actors {
								if !other.Alive || other.HP <= 0 || other.Camp == ctx.Camp || other.IsStructure || other.TankID == 0 || other.Untargetable {
									continue
								}
								if math.Hypot(float64(other.X-a.X), float64(other.Y-a.Y)) <= 108.0 {
									victims[other.ID] = true
								}
							}
						}
						for vID := range victims {
							var hitBuffs []uint32
							if !direct[vID] {
								hitBuffs = []uint32{mgBuffESplash}
							}
							res.AreaHits = append(res.AreaHits, AreaHitEvent{
								Shape:       "circle",
								Template:    mgSkillE,
								StartX:      px,
								StartY:      py,
								DestX:       px,
								DestY:       py,
								Radius:      20000,
								TargetID:    vID,
								ExactCenter: true,
								School:      "energy",
								DamageMult:  1.9,
								OnHitBuffs:  hitBuffs,
								OnAreaHit:   mgPassiveCallback(ctx.ActorID),
							})
						}
						return res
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
				RunEx: func(live *DelayedContext) ActionResult {
					m.mu.Lock()
					if m.epoch != epoch {
						m.mu.Unlock()
						return ActionResult{}
					}
					m.mu.Unlock()

					if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(ctx.ActorID) {
						return ActionResult{}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}

					var enhancedID uint32
					if live != nil {
						var closeIDs []uint32
						for _, a := range live.Actors {
							if !a.Alive || a.HP <= 0 || a.Camp == ctx.Camp || a.IsStructure || a.TankID == 0 {
								continue
							}
							if math.Hypot(float64(a.X-sx), float64(a.Y-sy)) <= 360.0 {
								closeIDs = append(closeIDs, a.ID)
							}
						}
						if len(closeIDs) > 0 {
							enhancedID = closeIDs[rand.Intn(len(closeIDs))]
						}
					}

					var hits []AreaHitEvent
					if enhancedID != 0 {
						hits = append(hits, AreaHitEvent{
							Shape:      "circle",
							Template:   mgSkillSpace,
							StartX:     sx,
							StartY:     sy,
							DestX:      sx,
							DestY:      sy,
							Radius:     20000,
							TargetID:   enhancedID,
							SkipNPCs:   true,
							School:     "energy",
							DamageMult: 1.5,
							OnHitBuffs: []uint32{372316 + sub},
							OnAreaHit:  mgPassiveCallback(ctx.ActorID),
						})
					}
					hits = append(hits, AreaHitEvent{
						Shape:           "circle",
						Template:        mgSkillSpace,
						StartX:          sx,
						StartY:          sy,
						DestX:           sx,
						DestY:           sy,
						Radius:          20000,
						ExcludeTargetID: enhancedID,
						SkipNPCs:        true,
						School:          "energy",
						DamageMult:      0.25,
						OnHitBuffs:      []uint32{372306 + sub},
						OnAreaHit:       mgPassiveCallback(ctx.ActorID),
					})
					return ActionResult{AreaHits: hits}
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
		m.readyUntil = now + 300
		m.rEpoch++
		rEp := m.rEpoch

		return ActionResult{
			Skills:    []SkillEvent{{Template: mgSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: mgSkillR, CooldownMS: 6000}},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					RunEx: func(live *DelayedContext) ActionResult {
						m.mu.Lock()
						if m.epoch != epoch || m.rEpoch != rEp {
							m.mu.Unlock()
							return ActionResult{}
						}
						m.readyUntil = 0
						m.mu.Unlock()

						if live != nil && (live.Controlled || (live.IsTargetAlive != nil && !live.IsTargetAlive(ctx.ActorID))) {
							m.mu.Lock()
							m.rEpoch++
							m.mu.Unlock()
							return ActionResult{
								SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: mgSkillR}},
							}
						}
						sx, sy := ctx.PosX, ctx.PosY
						if live != nil {
							sx, sy = live.PosX, live.PosY
						}
						return ActionResult{
							Skills: []SkillEvent{{Template: mgSkillR, StartX: sx, StartY: sy, DestX: px, DestY: py}},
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
						if m.epoch != epoch || m.rEpoch != rEp {
							m.mu.Unlock()
							return ActionResult{}
						}
						m.mu.Unlock()
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:                 "circle",
								Template:              mgSkillR,
								StartX:                px,
								StartY:                py,
								DestX:                 px,
								DestY:                 py,
								Radius:                144,
								ExactCenter:           true,
								BlockedByDynamicWater: true,
								School:                "energy",
								DamageMult:            1.24,
								OnHitBuffs:            []uint32{372411},
								OnAreaHit:             mgPassiveCallback(ctx.ActorID),
							}},
						}
					},
				},
				{
					DelayMS: 1600,
					Run: func() ActionResult {
						m.mu.Lock()
						if m.epoch != epoch || m.rEpoch != rEp {
							m.mu.Unlock()
							return ActionResult{}
						}
						m.mu.Unlock()
						return ActionResult{
							AreaHits: []AreaHitEvent{
								{
									Shape:                 "circle",
									Template:              mgObjR2,
									StartX:                px,
									StartY:                py,
									DestX:                 px,
									DestY:                 py,
									Radius:                144,
									ExactCenter:           true,
									BlockedByDynamicWater: true,
									School:                "energy",
									DamageMult:            1.83,
									MarkBuff:              372411,
									MarkRequireCaster:     true,
									MarkTrueMaxHPPct:      0.10,
									OnHitBuffs:            []uint32{372412},
									OnAreaHit:             mgPassiveCallback(ctx.ActorID),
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
