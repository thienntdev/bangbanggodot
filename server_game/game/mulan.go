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

type mlMarkState struct {
	count uint8
	endMS int64
}

func init() {
	RegisterTankBehavior(mlTankID, func() ActorBehavior {
		return &MulanBehavior{}
	})
}

// MulanBehavior implements Hoa Moc Lan (10000099) matching mulan_actions.py + XML.
type MulanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	dead          bool
	chargeActive  bool
	chargeBeginMS int64
	chargeDestX   int16
	chargeDestY   int16

	dashActive bool
	dashGen    uint64

	r2UntilMS int64
	marks     map[uint32]mlMarkState
}

func (m *MulanBehavior) resetStateLocked() {
	m.epoch++
	m.dead = false
	m.chargeActive = false
	m.dashActive = false
	m.dashGen++
	m.r2UntilMS = 0
	m.marks = make(map[uint32]mlMarkState)
}

func (m *MulanBehavior) IsMoveLocked(nowMs int64) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.chargeActive || m.dashActive
}

func (m *MulanBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.dead && m.r2UntilMS > 0 && nowMs >= m.r2UntilMS {
		m.r2UntilMS = 0
		return ActionResult{
			SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: mlSkillR, CooldownMS: 0, PreserveCooldown: true}},
		}
	}
	return ActionResult{}
}

func (m *MulanBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resetStateLocked()
}

func (m *MulanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resetStateLocked()
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 374101, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: 374102, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 2, SkillID: mlSkillSpace, CooldownMS: 0, PreserveCooldown: true},
			{SlotNo: 10, SkillID: mlSkillR, CooldownMS: 0, PreserveCooldown: true},
		},
	}
}

func (m *MulanBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, dmg int32, isSkill bool) ActionResult {
	if !ctx.Killed || ctx.Rescued {
		return ActionResult{}
	}
	m.mu.Lock()
	wasCharge := m.chargeActive
	wasDash := m.dashActive
	m.epoch++
	m.dead = true
	m.chargeActive = false
	m.dashActive = false
	m.dashGen++
	m.r2UntilMS = 0
	m.mu.Unlock()

	var buffs []BuffEvent
	if wasCharge {
		for _, bid := range mlChargeBuffs {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
		}
	}
	if wasDash {
		for _, bid := range mlEBuffs {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
		}
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: 374431})
	}
	buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: mlBuffR2Win})

	var stops []SkillStopEvent
	if wasCharge {
		stops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: mlSkillSpace}}
	}
	return ActionResult{
		Buffs:      buffs,
		SkillStops: stops,
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 2, SkillID: mlSkillSpace, CooldownMS: 0, PreserveCooldown: true},
			{SlotNo: 10, SkillID: mlSkillR, CooldownMS: 0, PreserveCooldown: true},
		},
	}
}

func (m *MulanBehavior) markTargetLocked(casterID, targetID uint32, now int64) ActionResult {
	if m.marks == nil {
		m.marks = make(map[uint32]mlMarkState)
	}
	st := m.marks[targetID]
	cnt := uint8(0)
	if st.endMS > now {
		cnt = st.count
	}
	var buffs []BuffEvent
	for _, b := range mlMarks {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: b})
	}
	if cnt < 4 {
		next := cnt + 1
		m.marks[targetID] = mlMarkState{count: next, endMS: now + 4000}
		buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: mlMarks[next-1], Stacks: 1, DurationMS: 4000})
		return ActionResult{Buffs: buffs}
	}
	delete(m.marks, targetID)
	buffs = append(buffs,
		BuffEvent{TargetID: targetID, TemplateID: mlBuffSil, Stacks: 1, DurationMS: 1000},
		BuffEvent{TargetID: targetID, TemplateID: mlBuffDebAtk, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: targetID, TemplateID: mlBuffDebSpd, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: casterID, TemplateID: mlBuffSelfCC, Stacks: 1, DurationMS: 1250},
		BuffEvent{TargetID: casterID, TemplateID: mlBuffSelfRed, Stacks: 1, DurationMS: 1250},
	)
	return ActionResult{
		Buffs: buffs,
		AreaHits: []AreaHitEvent{{
			Shape:          "circle",
			Template:       374101,
			TargetID:       targetID,
			Radius:         10,
			ExactCenter:    true,
			SkipStructures: true,
			School:         "physical",
			TargetMaxHPPct: 0.08,
		}},
	}
}

func (m *MulanBehavior) makeMarkCallback(casterID uint32, epoch uint64) func(hitTargets []uint32) ActionResult {
	return func(hitTargets []uint32) ActionResult {
		if len(hitTargets) == 0 {
			return ActionResult{}
		}
		now := time.Now().UnixMilli()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.dead || m.epoch != epoch {
			return ActionResult{}
		}
		var out ActionResult
		for _, tid := range hitTargets {
			r := m.markTargetLocked(casterID, tid, now)
			out.Buffs = append(out.Buffs, r.Buffs...)
			out.AreaHits = append(out.AreaHits, r.AreaHits...)
		}
		return out
	}
}

func (m *MulanBehavior) releaseChargeLocked(casterID uint32, posX, posY int16, now int64, epoch uint64) ActionResult {
	if !m.chargeActive || m.dead {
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
	tx, ty := Aimed(posX, posY, m.chargeDestX, m.chargeDestY, int16(math.Round(length)), true)

	buffs := make([]BuffEvent, 0, len(mlChargeBuffs))
	for _, bid := range mlChargeBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: casterID, TemplateID: bid})
	}
	return ActionResult{
		BypassCooldown: true,
		Skills:         []SkillEvent{{Template: mlSkillSpace, StartX: posX, StartY: posY, DestX: tx, DestY: ty}},
		SkillStops:     []SkillStopEvent{{CasterID: casterID, SkillID: mlSkillSpace}},
		Buffs:          buffs,
		SlotSwaps:      []SlotSwapEvent{{SlotNo: 2, SkillID: mlSkillSpace, CooldownMS: 0, PreserveCooldown: true}},
		AreaHits: []AreaHitEvent{{
			Shape:                    "rect",
			Template:                 mlSkillSpace,
			StartX:                   posX,
			StartY:                   posY,
			DestX:                    tx,
			DestY:                    ty,
			Radius:                   length,
			HalfWidth:                150,
			ExactCenter:              true,
			SkipStructures:           true,
			School:                   "physical",
			DamageMult:               mult,
			OnHitBuffs:               []uint32{mlBuffEHit},
			PushTargets:              true,
			PushDist:                 120,
			PushSpeed:                360,
			PushMoveType:             1,
			RequireHPLossForCallback: true,
			OnAreaHitTargets:         m.makeMarkCallback(casterID, epoch),
		}},
	}
}

func (m *MulanBehavior) buildDashStepLocked(
	ctx *ActorContext,
	slot uint8,
	dashGen, epoch uint64,
	startX, startY, endX, endY int16,
	dirX, dirY float64,
	speed int16,
	startMS, motionEndMS, dashEndMS, prevMS int64,
	primaryTarget uint32,
	secondLeg bool,
	hits map[uint32]bool,
) DelayedAction {
	now := time.Now().UnixMilli()
	stepMS := int(dashEndMS - now)
	if stepMS > 20 {
		stepMS = 20
	}
	if stepMS < 1 {
		stepMS = 1
	}
	interp := func(tMS int64) (int16, int16) {
		if motionEndMS <= startMS || tMS >= motionEndMS {
			return endX, endY
		}
		if tMS <= startMS {
			return startX, startY
		}
		f := float64(tMS-startMS) / float64(motionEndMS-startMS)
		return int16(math.Round(float64(startX) + float64(endX-startX)*f)),
			int16(math.Round(float64(startY) + float64(endY-startY)*f))
	}
	return DelayedAction{
		DelayMS: stepMS,
		RunEx: func(dctx *DelayedContext) ActionResult {
			curNow := time.Now().UnixMilli()
			m.mu.Lock()
			if m.dead || !m.dashActive || m.dashGen != dashGen || m.epoch != epoch {
				m.mu.Unlock()
				return ActionResult{}
			}
			px, py := interp(prevMS)
			cx, cy := interp(curNow)
			if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) && curNow < motionEndMS {
				cx, cy = dctx.PosX, dctx.PosY
			}

			var areas []AreaHitEvent
			if dctx != nil {
				for _, a := range dctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp || hits[a.ID] {
						continue
					}
					hit, _ := SegmentCircleContact(float64(px), float64(py), float64(cx), float64(cy), float64(a.X), float64(a.Y), HitboxRadius)
					if !hit {
						continue
					}
					hits[a.ID] = true
					if slot == 1 {
						areas = append(areas, AreaHitEvent{
							Shape:                    "circle",
							Template:                 mlSkillE,
							TargetID:                 a.ID,
							StartX:                   a.X,
							StartY:                   a.Y,
							DestX:                    a.X,
							DestY:                    a.Y,
							Radius:                   10,
							ExactCenter:              true,
							School:                   "physical",
							DamageMult:               1.27,
							OnHitBuffs:               []uint32{mlBuffEHit},
							PushTargets:              true,
							PushDestX:                endX,
							PushDestY:                endY,
							PushSpeed:                240,
							PushMoveType:             1,
							RequireHPLossForCallback: true,
							OnAreaHitTargets:         m.makeMarkCallback(ctx.ActorID, epoch),
						})
					} else {
						pDist := int16(180)
						if a.ID == primaryTarget {
							pDist = 360
						}
						pDestX := int16(math.Round(float64(a.X) + dirX*float64(pDist)))
						pDestY := int16(math.Round(float64(a.Y) + dirY*float64(pDist)))
						areas = append(areas, AreaHitEvent{
							Shape:                    "circle",
							Template:                 mlSkillR2,
							TargetID:                 a.ID,
							StartX:                   a.X,
							StartY:                   a.Y,
							DestX:                    a.X,
							DestY:                    a.Y,
							Radius:                   10,
							ExactCenter:              true,
							SkipStructures:           true,
							School:                   "physical",
							DamageMult:               1.62,
							OnHitBuffs:               []uint32{mlBuffR2Deb1, mlBuffR2Deb2},
							PushTargets:              true,
							PushDestX:                pDestX,
							PushDestY:                pDestY,
							PushSpeed:                600,
							PushMoveType:             1,
							RequireHPLossForCallback: true,
							OnAreaHitTargets:         m.makeMarkCallback(ctx.ActorID, epoch),
						})
					}
				}
			}

			var moves []MoveEvent
			var buffs []BuffEvent
			var delayed []DelayedAction
			done := curNow >= dashEndMS
			if done && slot == 10 && !secondLeg {
				// Extra 168px thrust at 720px/s with the same hit set
				tx2 := int16(math.Round(float64(cx) + dirX*168.0))
				ty2 := int16(math.Round(float64(cy) + dirY*168.0))
				lx2, ly2 := ClipTankMotion(ctx.Walls, cx, cy, tx2, ty2, ctx.Bounds)
				dist2 := math.Hypot(float64(lx2-cx), float64(ly2-cy))
				dur2 := int64(math.Round(dist2 * 1000.0 / 720.0))
				if dur2 < 20 {
					dur2 = 20
				}
				moves = append(moves, MoveEvent{TargetID: 0, DestX: lx2, DestY: ly2, Speed: 720, MoveType: 3})
				delayed = append(delayed, m.buildDashStepLocked(ctx, 10, dashGen, epoch, cx, cy, lx2, ly2, dirX, dirY, 720, curNow, curNow+dur2, curNow+dur2, curNow, primaryTarget, true, hits))
			} else if done {
				m.dashActive = false
				for _, bid := range mlEBuffs {
					buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
				}
				buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: 374431})
			} else {
				delayed = append(delayed, m.buildDashStepLocked(ctx, slot, dashGen, epoch, startX, startY, endX, endY, dirX, dirY, speed, startMS, motionEndMS, dashEndMS, curNow, primaryTarget, secondLeg, hits))
			}
			m.mu.Unlock()

			return ActionResult{
				AreaHits: areas,
				Moves:    moves,
				Buffs:    buffs,
				Delayed:  delayed,
			}
		},
	}
}

func (m *MulanBehavior) buildRFieldStepLocked(ctx *ActorContext, epoch uint64, px, py int16, endMS, nextDmgAt int64, stacks map[uint32]uint8) DelayedAction {
	now := time.Now().UnixMilli()
	stepMS := int(endMS - now)
	if stepMS > 250 {
		stepMS = 250
	}
	if stepMS < 1 {
		stepMS = 1
	}
	return DelayedAction{
		DelayMS:     stepMS,
		RunEvenDead: true,
		RunEx: func(dctx *DelayedContext) ActionResult {
			curNow := time.Now().UnixMilli()
			dmgTick := curNow >= nextDmgAt
			if dmgTick {
				nextDmgAt += 1000
			}
			var areas []AreaHitEvent
			var buffs []BuffEvent
			remMS := uint32(550)
			if endMS-curNow < 550 {
				if endMS > curNow {
					remMS = uint32(endMS - curNow)
				} else {
					remMS = 0
				}
			}

			if dmgTick {
				areas = append(areas, AreaHitEvent{
					Shape:                    "circle",
					Template:                 mlObjRField,
					StartX:                   px,
					StartY:                   py,
					DestX:                    px,
					DestY:                    py,
					Radius:                   144,
					ExactCenter:              true,
					SkipStructures:           true,
					Periodic:                 true,
					School:                   "physical",
					DamageMult:               0.67,
					RequireHPLossForCallback: true,
					OnAreaHitTargets:         m.makeMarkCallback(ctx.ActorID, epoch),
				})
			}
			if remMS > 0 && dctx != nil {
				for _, a := range dctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp {
						continue
					}
					if math.Hypot(float64(a.X-px), float64(a.Y-py)) <= 144 {
						st := stacks[a.ID]
						if st == 0 {
							st = 1
						} else if dmgTick && st < 5 {
							st++
						}
						stacks[a.ID] = st
						buffs = append(buffs, BuffEvent{TargetID: a.ID, TemplateID: mlBuffRFieldS, Stacks: st, DurationMS: remMS})
					}
				}
			}

			var delayed []DelayedAction
			if curNow < endMS {
				m.mu.Lock()
				delayed = append(delayed, m.buildRFieldStepLocked(ctx, epoch, px, py, endMS, nextDmgAt, stacks))
				m.mu.Unlock()
			}
			return ActionResult{
				AreaHits: areas,
				Buffs:    buffs,
				Delayed:  delayed,
			}
		},
	}
}

func (m *MulanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := m.epoch

	if m.chargeActive && slotNo == 2 {
		return m.releaseChargeLocked(ctx.ActorID, ctx.PosX, ctx.PosY, now, epoch)
	}
	isR2 := (slotNo == 3 || slotNo == 10) && m.r2UntilMS > now
	if m.chargeActive || m.dashActive || (ctx.SlotOnCD && !isR2) {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       mlBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   mlBasicAttack,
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
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 360, true)
		lx, ly := ClipTankMotion(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dx := float64(tx - startX)
		dy := float64(ty - startY)
		d := math.Hypot(dx, dy)
		if d > 0 {
			dx /= d
			dy /= d
		}
		dashDist := math.Hypot(float64(lx-startX), float64(ly-startY))
		dashDur := int64(math.Round(dashDist * 1000.0 / 240.0))
		if dashDur < 20 {
			dashDur = 20
		}

		m.dashActive = true
		m.dashGen++
		dGen := m.dashGen

		buffs := []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffEStep, Stacks: 1, DurationMS: 416}}
		for _, bid := range mlEBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 1500})
		}

		hits := make(map[uint32]bool)
		swing2Hits := make(map[uint32]bool)
		swing3Hits := make(map[uint32]bool)

		return ActionResult{
			Skills:    []SkillEvent{{Template: mlSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: mlSkillE, CooldownMS: 8000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 240, MoveType: 3}},
			Buffs:     buffs,
			Delayed: []DelayedAction{
				m.buildDashStepLocked(ctx, 1, dGen, epoch, startX, startY, lx, ly, dx, dy, 240, now, now+dashDur, now+1500, now, 0, false, hits),
				{
					DelayMS: 650,
					RunEx: func(dctx *DelayedContext) ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.dead || !m.dashActive || m.dashGen != dGen || m.epoch != epoch {
							return ActionResult{}
						}
						cx, cy := ctx.PosX, ctx.PosY
						if dctx != nil {
							cx, cy = dctx.PosX, dctx.PosY
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffESw1, Stacks: 1, DurationMS: 416}},
							AreaHits: []AreaHitEvent{{
								Shape:                    "circle",
								Template:                 mlSkillE,
								StartX:                   cx,
								StartY:                   cy,
								DestX:                    cx,
								DestY:                    cy,
								Radius:                   144,
								ExactCenter:              true,
								School:                   "physical",
								DamageMult:               1.59,
								OnHitBuffs:               []uint32{mlBuffEHit},
								PushTargets:              true,
								PushDestX:                lx,
								PushDestY:                ly,
								PushSpeed:                240,
								PushMoveType:             1,
								HitSet:                   swing2Hits,
								RequireHPLossForCallback: true,
								OnAreaHitTargets:         m.makeMarkCallback(ctx.ActorID, epoch),
							}},
						}
					},
				},
				{
					DelayMS: 1300,
					RunEx: func(dctx *DelayedContext) ActionResult {
						m.mu.Lock()
						defer m.mu.Unlock()
						if m.dead || !m.dashActive || m.dashGen != dGen || m.epoch != epoch {
							return ActionResult{}
						}
						cx, cy := ctx.PosX, ctx.PosY
						if dctx != nil {
							cx, cy = dctx.PosX, dctx.PosY
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffESw2, Stacks: 1, DurationMS: 416}},
							AreaHits: []AreaHitEvent{
								{
									Shape:                    "circle",
									Template:                 mlSkillE,
									StartX:                   cx,
									StartY:                   cy,
									DestX:                    cx,
									DestY:                    cy,
									Radius:                   144,
									ExactCenter:              true,
									School:                   "physical",
									DamageMult:               1.98,
									OnHitBuffs:               []uint32{mlBuffEHit, mlBuffESlow3},
									PushTargets:              true,
									PushDestX:                lx,
									PushDestY:                ly,
									PushSpeed:                240,
									PushMoveType:             1,
									HitSet:                   swing3Hits,
									RequireHPLossForCallback: true,
									OnAreaHitTargets:         m.makeMarkCallback(ctx.ActorID, epoch),
								},
								{
									Shape:          "circle",
									Template:       mlSkillE,
									StartX:         cx,
									StartY:         cy,
									DestX:          cx,
									DestY:          cy,
									Radius:         144,
									ExactCenter:    true,
									School:         "true",
									TargetMaxHPPct: 0.03,
								},
							},
						}
					},
				},
			},
		}

	case 2:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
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
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: mlSkillSpace, CooldownMS: 20000, ServerOnly: true}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: mlSkillSpRel, CooldownMS: 0, KeepServerCooldown: true}},
			Delayed: []DelayedAction{{
				DelayMS: 3000,
				RunEx: func(dctx *DelayedContext) ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.dead || m.epoch != epoch || !m.chargeActive {
						return ActionResult{}
					}
					px, py := ctx.PosX, ctx.PosY
					if dctx != nil {
						px, py = dctx.PosX, dctx.PosY
					}
					return m.releaseChargeLocked(ctx.ActorID, px, py, time.Now().UnixMilli(), epoch)
				},
			}},
		}

	case 3, 10:
		if m.r2UntilMS > now {
			// R2: find lowest-HP enemy within 600px carrying 374405 mark
			var chosen *ActorPosSnapshot
			if ctx.Actors != nil {
				for i := range ctx.Actors {
					a := &ctx.Actors[i]
					if !a.Alive || a.Camp == ctx.Camp {
						continue
					}
					if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > 600 {
						continue
					}
					if ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(a.ID, mlBuffRMark, ctx.ActorID) {
						continue
					}
					if chosen == nil || a.HP < chosen.HP || (a.HP == chosen.HP && a.ID < chosen.ID) {
						chosen = a
					}
				}
			}
			if chosen == nil {
				return ActionResult{}
			}
			tx, ty := chosen.X, chosen.Y
			chosenID := chosen.ID

			m.r2UntilMS = 0
			startX, startY := ctx.PosX, ctx.PosY
			lx, ly := ClipTankMotion(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
			dx := float64(tx - startX)
			dy := float64(ty - startY)
			d := math.Hypot(dx, dy)
			if d > 0 {
				dx /= d
				dy /= d
			}
			dashDist := math.Hypot(float64(lx-startX), float64(ly-startY))
			dashDur := int64(math.Round(dashDist * 1000.0 / 720.0))
			if dashDur < 20 {
				dashDur = 20
			}

			m.dashActive = true
			m.dashGen++
			dGen := m.dashGen

			buffs := []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: mlBuffR2Win}}
			for _, bid := range mlR2Buffs {
				buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 2000})
			}
			return ActionResult{
				BypassCooldown: true,
				Skills:         []SkillEvent{{Template: mlSkillR2, TargetID: chosenID, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
				Moves:          []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 720, MoveType: 3}},
				Buffs:          buffs,
				SlotSwaps:      []SlotSwapEvent{{SlotNo: 10, SkillID: mlSkillR, PreserveCooldown: true, KeepServerCooldown: true}},
				Delayed: []DelayedAction{
					m.buildDashStepLocked(ctx, 10, dGen, epoch, startX, startY, lx, ly, dx, dy, 720, now, now+dashDur, now+dashDur, now, chosenID, false, make(map[uint32]bool)),
				},
			}
		}

		// R1: inside arena & dist <= 480px
		if (ctx.Bounds.Right > ctx.Bounds.Left && (destX < ctx.Bounds.Left || destX > ctx.Bounds.Right || destY < ctx.Bounds.Top || destY > ctx.Bounds.Bottom)) ||
			math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 480 {
			return ActionResult{}
		}
		px, py := destX, destY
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
			Delayed: []DelayedAction{{
				DelayMS:     500,
				RunEvenDead: true,
				Run: func() ActionResult {
					landNow := time.Now().UnixMilli()
					fieldStacks := make(map[uint32]uint8)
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
						AreaHits: []AreaHitEvent{
							{
								Shape:                    "circle",
								Template:                 mlSkillR,
								StartX:                   px,
								StartY:                   py,
								DestX:                    px,
								DestY:                    py,
								Radius:                   144,
								ExactCenter:              true,
								SkipStructures:           true,
								School:                   "physical",
								DamageMult:               1.34,
								OnHitBuffs:               []uint32{mlBuffRSlow, mlBuffRMark},
								RequireHPLossForCallback: true,
								OnAreaHitTargets:         m.makeMarkCallback(ctx.ActorID, epoch),
							},
							{
								Shape:          "circle",
								Template:       mlSkillR,
								StartX:         px,
								StartY:         py,
								DestX:          px,
								DestY:          py,
								Radius:         144,
								ExactCenter:    true,
								SkipStructures: true,
								NoDamage:       true,
								OnAreaHit: func(hitCount int) ActionResult {
									if hitCount <= 0 {
										return ActionResult{}
									}
									tNow := time.Now().UnixMilli()
									m.mu.Lock()
									aliveSame := !m.dead && m.epoch == epoch
									if aliveSame {
										m.r2UntilMS = tNow + 2000
									}
									m.mu.Unlock()
									if !aliveSame {
										return ActionResult{}
									}
									return ActionResult{
										Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: mlBuffR2Win, Stacks: 1, DurationMS: 2000}},
										SlotSwaps: []SlotSwapEvent{{SlotNo: 10, SkillID: mlSkillR2, CooldownMS: 0, KeepServerCooldown: true}},
									}
								},
							},
						},
						Delayed: []DelayedAction{
							m.buildRFieldStepLocked(ctx, epoch, px, py, landNow+4000, landNow+1000, fieldStacks),
						},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (m *MulanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != mlBasicAttack || ctx.ShieldBlocked || ctx.NonTankTarget || ctx.AttackerDead {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dead {
		return ActionResult{}
	}
	return m.markTargetLocked(ctx.ActorID, targetID, now)
}
