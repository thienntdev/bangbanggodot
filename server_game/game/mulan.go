package game

import (
	"math"
	"sync"
	"time"
)

const (
	mlTankID uint32 = 10000099

	mlBasicAttack uint32 = 374100
	mlBuffSil     uint32 = 374122
	mlBuffDebAtk  uint32 = 374123
	mlBuffDebSpd  uint32 = 374124
	mlBuffSelfCC  uint32 = 374125
	mlBuffSelfRed uint32 = 374126

	mlSkillE     uint32 = 374201
	mlBuffEStep  uint32 = 374203
	mlBuffEHit   uint32 = 374213
	mlBuffESw1   uint32 = 374222
	mlBuffESw2   uint32 = 374232
	mlBuffESlow3 uint32 = 374233

	mlSkillSpace  uint32 = 374301
	mlSkillSpRel  uint32 = 374321
	mlSkillR      uint32 = 374401
	mlObjRField   uint32 = 374402
	mlBuffRSlow   uint32 = 374404
	mlBuffRMark   uint32 = 374405
	mlBuffR2Win   uint32 = 374406
	mlSkillR2     uint32 = 374411
	mlBuffRFieldS uint32 = 374422
	mlBuffR2Deb1  uint32 = 374434
	mlBuffR2Deb2  uint32 = 374435
)

var mlMarks = [4]uint32{374111, 374112, 374113, 374114}
var mlEBuffs = []uint32{374204, 374205, 374206, 374207, 374211}
var mlChargeBuffs = []uint32{374311, 374312, 374313, 374314, 374315}
var mlR2Buffs = []uint32{374412, 374413, 374414, 374431}

func init() {
	RegisterTankBehavior(mlTankID, func() ActorBehavior {
		return &MulanBehavior{}
	})
}

// MulanBehavior implements Hoa Moc Lan (10000099) matching mulan_actions.py.
type MulanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	chargeActive  bool
	chargeBeginMS int64
	chargeDestX   int16
	chargeDestY   int16

	r2UntilMS int64
	marks     map[uint32]uint8
}

func (m *MulanBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.epoch++
	m.chargeActive = false
	m.r2UntilMS = 0
	m.marks = make(map[uint32]uint8)
}

func (m *MulanBehavior) releaseChargeLocked(ctx *ActorContext, now int64) ActionResult {
	if !m.chargeActive {
		return ActionResult{}
	}
	m.chargeActive = false
	frac := float64(now-m.chargeBeginMS) / 3000.0
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	length := 120.0 + 360.0*frac
	mult := 2.23 * (1.0 + frac)
	tx, ty := Aimed(ctx.PosX, ctx.PosY, m.chargeDestX, m.chargeDestY, int16(math.Round(length)), true)

	buffs := make([]BuffEvent, 0, len(mlChargeBuffs))
	for _, bid := range mlChargeBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
	}
	return ActionResult{
		BypassCooldown: true,
		Skills:         []SkillEvent{{Template: mlSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
		SkillStops:     []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: mlSkillSpace}},
		Buffs:          buffs,
		SlotSwaps:      []SlotSwapEvent{{SlotNo: 2, SkillID: mlSkillSpace, CooldownMS: 0}},
		AreaHits: []AreaHitEvent{{
			Shape:        "rect",
			Template:     mlSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Radius:       length,
			HalfWidth:    150,
			School:       "physical",
			DamageMult:   mult,
			OnHitBuffs:   []uint32{mlBuffEHit, mlMarks[0]},
			PushTargets:  true,
			PushDestX:    tx,
			PushDestY:    ty,
			PushSpeed:    360,
			PushMoveType: 1,
		}},
	}
}

func (m *MulanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := m.epoch

	if m.chargeActive && slotNo == 2 {
		return m.releaseChargeLocked(ctx, now)
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   mlBasicAttack,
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
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 360, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		buffs := []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffEStep, Stacks: 1, DurationMS: 416}}
		for _, bid := range mlEBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 1500})
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: mlSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: mlSkillE, CooldownMS: 8000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 240, MoveType: 3}},
			Buffs:     buffs,
			AreaHits: []AreaHitEvent{{
				Shape:        "rect",
				Template:     mlSkillE,
				StartX:       startX,
				StartY:       startY,
				DestX:        lx,
				DestY:        ly,
				Radius:       360,
				HalfWidth:    48,
				School:       "physical",
				DamageMult:   1.27,
				OnHitBuffs:   []uint32{mlBuffEHit, mlMarks[0]},
				PushTargets:  true,
				PushDestX:    lx,
				PushDestY:    ly,
				PushSpeed:    240,
				PushMoveType: 1,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 650,
					Run: func() ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffESw1, Stacks: 1, DurationMS: 416}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   mlSkillE,
								StartX:     ctx.PosX,
								StartY:     ctx.PosY,
								DestX:      ctx.PosX,
								DestY:      ctx.PosY,
								Radius:     144,
								School:     "physical",
								DamageMult: 1.59,
								OnHitBuffs: []uint32{mlBuffEHit, mlMarks[1]},
							}},
						}
					},
				},
				{
					DelayMS: 1300,
					Run: func() ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffESw2, Stacks: 1, DurationMS: 416}},
							AreaHits: []AreaHitEvent{
								{
									Shape:      "circle",
									Template:   mlSkillE,
									StartX:     ctx.PosX,
									StartY:     ctx.PosY,
									DestX:      ctx.PosX,
									DestY:      ctx.PosY,
									Radius:     144,
									School:     "physical",
									DamageMult: 1.98,
									OnHitBuffs: []uint32{mlBuffEHit, mlBuffESlow3, mlMarks[2]},
								},
								{
									Shape:            "circle",
									Template:         mlSkillE,
									StartX:           ctx.PosX,
									StartY:           ctx.PosY,
									DestX:            ctx.PosX,
									DestY:            ctx.PosY,
									Radius:           144,
									School:           "true",
									TargetMissingPct: 0.03,
								},
							},
						}
					},
				},
			},
		}

	case 2:
		m.chargeActive = true
		m.chargeBeginMS = now
		m.chargeDestX = destX
		m.chargeDestY = destY
		buffs := make([]BuffEvent, 0, len(mlChargeBuffs))
		for _, bid := range mlChargeBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
		}
		return ActionResult{
			Skills:    []SkillEvent{{Template: mlSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: mlSkillSpace, CooldownMS: 20000}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: mlSkillSpRel, CooldownMS: 0}},
			Delayed: []DelayedAction{{
				DelayMS: 3000,
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != epoch || !m.chargeActive {
						return ActionResult{}
					}
					return m.releaseChargeLocked(ctx, time.Now().UnixMilli())
				},
			}},
		}

	case 10:
		if m.r2UntilMS > now {
			m.r2UntilMS = 0
			startX, startY := ctx.PosX, ctx.PosY
			tx, ty := Aimed(startX, startY, destX, destY, 600, false)
			lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
			buffs := []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: mlBuffR2Win}}
			for _, bid := range mlR2Buffs {
				buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 2000})
			}
			return ActionResult{
				BypassCooldown: true,
				Skills:         []SkillEvent{{Template: mlSkillR2, TargetID: targetID, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
				Moves:          []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 720, MoveType: 3}},
				Buffs:          buffs,
				SlotSwaps:      []SlotSwapEvent{{SlotNo: 10, SkillID: mlSkillR, CooldownMS: 0}},
				AreaHits: []AreaHitEvent{{
					Shape:        "rect",
					Template:     mlSkillR2,
					StartX:       startX,
					StartY:       startY,
					DestX:        lx,
					DestY:        ly,
					Radius:       600,
					HalfWidth:    48,
					School:       "physical",
					DamageMult:   1.62,
					OnHitBuffs:   []uint32{mlBuffR2Deb1, mlBuffR2Deb2, mlMarks[0]},
					PushTargets:  true,
					PushDestX:    lx,
					PushDestY:    ly,
					PushSpeed:    600,
					PushMoveType: 1,
				}},
			}
		}

		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		delayed := []DelayedAction{{
			DelayMS: 500,
			Run: func() ActionResult {
				m.mu.Lock()
				defer m.mu.Unlock()
				if m.epoch != epoch {
					return ActionResult{}
				}
				return ActionResult{
					Objects: []ObjectEvent{{
						Template:        mlObjRField,
						PosX:            px,
						PosY:            py,
						Camp:            ctx.Camp,
						OwnerID:         ctx.ActorID,
						DestroyOnExpire: true,
						LifeMS:          4000,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   mlSkillR,
						StartX:     px,
						StartY:     py,
						DestX:      px,
						DestY:      py,
						Radius:     144,
						School:     "physical",
						DamageMult: 1.34,
						OnHitBuffs: []uint32{mlBuffRSlow, mlBuffRMark, mlMarks[0]},
						OnAreaHit: func(hitCount int) ActionResult {
							if hitCount <= 0 {
								return ActionResult{}
							}
							m.mu.Lock()
							defer m.mu.Unlock()
							m.r2UntilMS = time.Now().UnixMilli() + 2000
							return ActionResult{
								Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffR2Win, Stacks: 1, DurationMS: 2000}},
								SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: mlSkillR2, CooldownMS: 0}},
							}
						},
					}},
				}
			},
		}}
		for tick := 1; tick <= 4; tick++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 500 + 1000*tick,
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   mlObjRField,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     144,
							School:     "physical",
							DamageMult: 0.67,
							OnHitBuffs: []uint32{mlBuffRFieldS},
						}},
					}
				},
			})
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: mlSkillR, CooldownMS: 6000}},
			Objects: []ObjectEvent{{
				Template:        mlSkillR,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          500,
			}},
			Delayed: delayed,
		}
	}

	return ActionResult{}
}

func (m *MulanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != mlBasicAttack {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.marks == nil {
		m.marks = make(map[uint32]uint8)
	}
	cnt := m.marks[targetID] + 1
	var buffs []BuffEvent
	for _, b := range mlMarks {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: b})
	}
	if cnt < 4 {
		m.marks[targetID] = cnt
		buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: mlMarks[cnt-1], Stacks: 1, DurationMS: 4000})
		return ActionResult{Buffs: buffs}
	}
	delete(m.marks, targetID)
	buffs = append(buffs,
		BuffEvent{TargetID: targetID, TemplateID: mlBuffSil, Stacks: 1, DurationMS: 1000},
		BuffEvent{TargetID: targetID, TemplateID: mlBuffDebAtk, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: targetID, TemplateID: mlBuffDebSpd, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: mlBuffSelfCC, Stacks: 1, DurationMS: 1250},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: mlBuffSelfRed, Stacks: 1, DurationMS: 1250},
	)
	return ActionResult{
		Buffs: buffs,
		AreaHits: []AreaHitEvent{{
			Shape:            "circle",
			Template:         mlBasicAttack,
			TargetID:         targetID,
			StartX:           ctx.PosX,
			StartY:           ctx.PosY,
			DestX:            ctx.PosX,
			DestY:            ctx.PosY,
			Radius:           1000,
			School:           "physical",
			TargetMissingPct: 0.08,
		}},
	}
}
