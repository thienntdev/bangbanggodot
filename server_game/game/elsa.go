package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

const (
	elTankID uint32 = 10000106

	elBasicAttack uint32 = 381100
	elBuffMark1   uint32 = 381111
	elBuffMark4   uint32 = 381114
	elBuffRetal1  uint32 = 381121
	elBuffRetal2  uint32 = 381122
	elBuffFreeze1 uint32 = 381131
	elBuffFreeze2 uint32 = 381132

	elSkillE     uint32 = 381201
	elBuffESlow1 uint32 = 381203
	elBuffESlow2 uint32 = 381204

	elSkillSpace    uint32 = 381301
	elObjSpStart    uint32 = 381301
	elObjSpWave     uint32 = 381302
	elBuffSp3       uint32 = 381303
	elBuffSp5       uint32 = 381305
	elBuffSp6       uint32 = 381306
	elBuffSp7       uint32 = 381307
	elBuffSp8       uint32 = 381308
	elSkillSpCancel uint32 = 381501

	elSkillR    uint32 = 381401
	elObjRStart uint32 = 381401
	elObjRExp   uint32 = 381403
	elBuffROut1 uint32 = 381412
	elBuffROut2 uint32 = 381415
)

func init() {
	RegisterTankBehavior(elTankID, func() ActorBehavior {
		return &ElsaBehavior{}
	})
}

func elMarkBuffIDs() []uint32 {
	return []uint32{381111, 381112, 381113, 381114, 381115, 381116}
}

// ElsaBehavior implements Elsa (10000106) matching elsa_actions.py.
type ElsaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	rCharges      int
	rNextChargeAt int64

	readyActive bool
	readyUntil  int64

	channelActive bool
	channelBegin  int64
	channelPosX   int16
	channelPosY   int16
	channelWave   int
	channelNextAt int64

	markUntil map[uint32]int64
}

func (e *ElsaBehavior) OnSpawn(ctx *ActorContext) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.epoch++
	e.rCharges = 2
	e.rNextChargeAt = 0
	e.readyActive = false
	e.readyUntil = 0
	e.channelActive = false
	e.channelWave = 0
	e.channelNextAt = 0
	e.markUntil = make(map[uint32]int64)
}

func (e *ElsaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	var buffs []BuffEvent
	for tid := uint32(381101); tid <= 381105; tid++ {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tid, Stacks: 1})
	}
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: elSkillSpace, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: elSkillR, HasCount: true, Count: 2}},
	}
}

func (e *ElsaBehavior) IsMoveLocked(nowMs int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return (e.readyActive && nowMs < e.readyUntil) || e.channelActive
}

func (e *ElsaBehavior) stopChannelLocked(ctx *ActorContext) ActionResult {
	e.channelActive = false
	e.channelWave = 0
	e.channelNextAt = 0
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		SlotSwaps:      []SlotSwapEvent{{SlotNo: 2, SkillID: elSkillSpace, PreserveCooldown: true}},
		SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: elSkillSpace}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: elBuffSp3},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: elBuffSp5},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: elBuffSp6},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: elBuffSp7},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: elBuffSp8},
		},
	}
}

func (e *ElsaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res ActionResult
	if ctx.Controlled || ctx.Killed {
		if e.readyActive {
			e.readyActive = false
			e.readyUntil = 0
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: elSkillE})
		}
		if e.channelActive {
			stop := e.stopChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, stop.SlotSwaps...)
			res.SkillStops = append(res.SkillStops, stop.SkillStops...)
			res.Buffs = append(res.Buffs, stop.Buffs...)
		}
	}

	hpLost := damage > 0
	if ctx.HasHPLoss {
		hpLost = ctx.HPLoss > 0
	}
	if !ctx.Killed && isSkill && hpLost && attackerID != 0 {
		if e.markUntil == nil {
			e.markUntil = make(map[uint32]int64)
		}
		e.markUntil[attackerID] = time.Now().UnixMilli() + 2000
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: elBuffRetal1, Stacks: 1, DurationMS: 1500},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: elBuffRetal2, Stacks: 1, DurationMS: 1500},
		)
		for _, bid := range elMarkBuffIDs() {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: attackerID, TemplateID: bid, Stacks: 1, DurationMS: 2000})
		}
	}
	return res
}

func (e *ElsaBehavior) onSkillHitTargets(hitTargets []uint32) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.markUntil == nil {
		e.markUntil = make(map[uint32]int64)
	}
	now := time.Now().UnixMilli()
	var res ActionResult
	for _, tid := range hitTargets {
		wasMarked := e.markUntil[tid] > now
		e.markUntil[tid] = now + 2000
		if wasMarked && rand.Float64() < 0.25 {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: tid, TemplateID: elBuffFreeze1, Stacks: 1, DurationMS: 500},
				BuffEvent{TargetID: tid, TemplateID: elBuffFreeze2, Stacks: 1, DurationMS: 500},
			)
		}
	}
	return res
}

func (e *ElsaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res ActionResult

	if ctx.Controlled {
		if e.readyActive {
			e.readyActive = false
			e.readyUntil = 0
			e.epoch++
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: elSkillE})
		}
		if e.channelActive {
			stop := e.stopChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, stop.SlotSwaps...)
			res.SkillStops = append(res.SkillStops, stop.SkillStops...)
			res.Buffs = append(res.Buffs, stop.Buffs...)
		}
	}

	if e.rCharges < 2 && e.rNextChargeAt > 0 && nowMs >= e.rNextChargeAt {
		e.rCharges++
		if e.rCharges < 2 {
			recharge := int64(8000)
			if ctx.CDRPct > 0 {
				recharge = int64(math.Round(float64(recharge) * (1.0 - ctx.CDRPct)))
				if recharge < 500 {
					recharge = 500
				}
			}
			e.rNextChargeAt = nowMs + recharge
		} else {
			e.rNextChargeAt = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      elSkillR,
			HasCount:     true,
			Count:        int8(e.rCharges),
			NextChargeMS: uint64(e.rNextChargeAt),
		})
	}

	if e.channelActive && nowMs >= e.channelNextAt {
		e.channelWave++
		if e.channelWave == 1 {
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        elObjSpWave,
				PosX:            e.channelPosX,
				PosY:            e.channelPosY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          3000,
				DestroyOnExpire: true,
			})
		}
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                    "circle",
			Template:                 elSkillSpace,
			StartX:                   e.channelPosX,
			StartY:                   e.channelPosY,
			DestX:                    e.channelPosX,
			DestY:                    e.channelPosY,
			Radius:                   216,
			ExactCenter:              true,
			StructureDmgMult:         0.25,
			School:                   "energy",
			DamageMult:               1.77,
			MarkBuff:                 elBuffMark4,
			MarkRequireCaster:        true,
			MarkBonusMult:            1.5,
			OnHitBuffs:               elMarkBuffIDs(),
			RequireHPLossForCallback: true,
			OnAreaHitTargets:         e.onSkillHitTargets,
		})
		if e.channelWave >= 5 {
			stop := e.stopChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, stop.SlotSwaps...)
			res.SkillStops = append(res.SkillStops, stop.SkillStops...)
			res.Buffs = append(res.Buffs, stop.Buffs...)
		} else {
			e.channelNextAt = nowMs + 750
		}
	}

	return res
}

func (e *ElsaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := e.epoch
	startX, startY := ctx.PosX, ctx.PosY

	if slotNo == 2 && e.channelActive {
		if now >= e.channelBegin+1000 {
			return e.stopChannelLocked(ctx)
		}
		return ActionResult{}
	}
	if e.readyActive || e.channelActive || ctx.SlotOnCD {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   elBasicAttack,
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

	case 1:
		e.readyActive = true
		e.readyUntil = now + 200
		return ActionResult{
			Skills:    []SkillEvent{{Template: elSkillE, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: elSkillE, CooldownMS: 6000}},
			Delayed: []DelayedAction{{
				DelayMS: 200,
				RunEx: func(cctx *DelayedContext) ActionResult {
					e.mu.Lock()
					if e.epoch != epoch || !e.readyActive || (cctx != nil && cctx.Controlled) {
						e.readyActive = false
						e.readyUntil = 0
						e.mu.Unlock()
						if cctx != nil && cctx.Controlled {
							return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: elSkillE}}}
						}
						return ActionResult{}
					}
					e.readyActive = false
					e.readyUntil = 0
					e.mu.Unlock()

					sx, sy := startX, startY
					if cctx != nil {
						sx, sy = cctx.PosX, cctx.PosY
					}
					tx, ty := Aimed(sx, sy, destX, destY, 360, true)
					hitBuffs := append(elMarkBuffIDs(), elBuffESlow1, elBuffESlow2)
					return ActionResult{
						Skills: []SkillEvent{{Template: elSkillE, StartX: sx, StartY: sy, DestX: tx, DestY: ty}},
						AreaHits: []AreaHitEvent{{
							Shape:                    "cone",
							Template:                 elSkillE,
							StartX:                   sx,
							StartY:                   sy,
							DestX:                    tx,
							DestY:                    ty,
							Radius:                   360,
							AngleDeg:                 60,
							ExactCenter:              true,
							School:                   "energy",
							DamageMult:               1.88,
							MarkBuff:                 elBuffMark4,
							MarkRequireCaster:        true,
							MarkBonusMult:            1.5,
							OnHitBuffs:               hitBuffs,
							PushTargets:              true,
							PushDist:                 216,
							PushRadial:               true,
							PushSpeed:                480,
							PushMoveType:             1,
							RequireHPLossForCallback: true,
							OnAreaHitTargets:         e.onSkillHitTargets,
						}},
					}
				},
			}},
		}

	case 2:
		cx, cy := destX, destY
		if dist := math.Hypot(float64(destX-startX), float64(destY-startY)); dist > 600 {
			cx, cy = Aimed(startX, startY, destX, destY, 600, true)
		}
		e.channelActive = true
		e.channelBegin = now
		e.channelPosX = cx
		e.channelPosY = cy
		e.channelWave = 0
		e.channelNextAt = now + 750

		return ActionResult{
			Skills:    []SkillEvent{{Template: elSkillSpace, StartX: startX, StartY: startY, DestX: cx, DestY: cy, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: elSkillSpace, CooldownMS: 25000, ServerOnly: true}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: elSkillSpCancel, CooldownMS: 1000, KeepServerCooldown: true}},
			Objects: []ObjectEvent{{
				Template:        elObjSpStart,
				PosX:            cx,
				PosY:            cy,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          750,
				DestroyOnExpire: true,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: elBuffSp3, Stacks: 1, DurationMS: 3750},
				{TargetID: ctx.ActorID, TemplateID: elBuffSp5, Stacks: 1, DurationMS: 3750},
				{TargetID: ctx.ActorID, TemplateID: elBuffSp6, Stacks: 1, DurationMS: 3750},
				{TargetID: ctx.ActorID, TemplateID: elBuffSp7, Stacks: 1, DurationMS: 3750},
				{TargetID: ctx.ActorID, TemplateID: elBuffSp8, Stacks: 1, DurationMS: 1000},
			},
		}

	case 3, 10:
		if e.rCharges <= 0 {
			return ActionResult{}
		}
		e.rCharges--
		if e.rNextChargeAt == 0 {
			recharge := int64(8000)
			if ctx.CDRPct > 0 {
				recharge = int64(math.Round(float64(recharge) * (1.0 - ctx.CDRPct)))
				if recharge < 500 {
					recharge = 500
				}
			}
			e.rNextChargeAt = now + recharge
		}

		rx, ry := destX, destY
		if dist := math.Hypot(float64(destX-startX), float64(destY-startY)); dist > 600 {
			rx, ry = Aimed(startX, startY, destX, destY, 600, true)
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       10,
				SkillID:      elSkillR,
				CooldownMS:   4000,
				HasCount:     true,
				Count:        int8(e.rCharges),
				NextChargeMS: uint64(e.rNextChargeAt),
			}},
			Objects: []ObjectEvent{{
				Template:        elObjRStart,
				PosX:            rx,
				PosY:            ry,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          650,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 650,
				Run: func() ActionResult {
					e.mu.Lock()
					valid := e.epoch == epoch
					e.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        elObjRExp,
							PosX:            rx,
							PosY:            ry,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							LifeMS:          1000,
							DestroyOnExpire: true,
						}},
						AreaHits: []AreaHitEvent{
							{
								Shape:                    "circle",
								Template:                 elSkillR,
								StartX:                   rx,
								StartY:                   ry,
								DestX:                    rx,
								DestY:                    ry,
								Radius:                   168,
								ExactCenter:              true,
								School:                   "energy",
								DamageMult:               2.37,
								MarkBuff:                 elBuffMark4,
								MarkRequireCaster:        true,
								MarkBonusMult:            1.5,
								OnHitBuffs:               elMarkBuffIDs(),
								RequireHPLossForCallback: true,
								OnAreaHitTargets:         e.onSkillHitTargets,
							},
							{
								Shape:       "circle",
								Template:    elSkillR,
								StartX:      rx,
								StartY:      ry,
								DestX:       rx,
								DestY:       ry,
								Radius:      168,
								MinRadius:   72,
								ExactCenter: true,
								SkipNPCs:    true,
								School:      "energy",
								NoDamage:    true,
								OnHitBuffs:  []uint32{elBuffROut1, elBuffROut2},
							},
						},
					}
				},
			}},
		}
	}

	return ActionResult{}
}
