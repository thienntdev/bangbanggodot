package game

import (
	"math"
	"sync"
	"time"
)

const (
	hkTankID uint32 = 10000107

	hkBasicAttack uint32 = 382100
	hkPassive1    uint32 = 382101
	hkPassive2    uint32 = 382102
	hkBuffMark1   uint32 = 382111
	hkBuffMark2   uint32 = 382112
	hkBuffMark3   uint32 = 382113
	hkBuffInsp1   uint32 = 382121
	hkBuffInsp2   uint32 = 382122
	hkBuffInsp3   uint32 = 382123

	hkSkillE     uint32 = 382201
	hkBuffESlow1 uint32 = 382213
	hkBuffESlow2 uint32 = 382214

	hkSkillSpace  uint32 = 382301
	hkBuffSp1     uint32 = 382301
	hkBuffSp2     uint32 = 382302
	hkBuffSp3     uint32 = 382303
	hkBuffSp4     uint32 = 382304
	hkBuffSpEnemy uint32 = 382321
	hkBuffSpSelf  uint32 = 382322
	hkBuffSpEnd   uint32 = 382331

	hkSkillR     uint32 = 382401
	hkObjRStart  uint32 = 382401
	hkObjRExp    uint32 = 382402
	hkBuffRDot   uint32 = 382412
	hkBuffRSlow  uint32 = 382422
)

func init() {
	RegisterTankBehavior(hkTankID, func() ActorBehavior {
		return &HikariBehavior{}
	})
}

// HikariBehavior implements Hikari (10000107) matching hikari_actions.py.
type HikariBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	eCharges      int
	eNextChargeAt int64

	readyActive  bool
	readyUntil   int64
	templeActive bool
}

func (h *HikariBehavior) OnSpawn(ctx *ActorContext) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.epoch++
	h.eCharges = 2
	h.eNextChargeAt = 0
	h.readyActive = false
	h.readyUntil = 0
	h.templeActive = false
}

func (h *HikariBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: hkPassive1, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: hkPassive2, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: hkSkillSpace, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       1,
			SkillID:      hkSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        2,
			NextChargeMS: 0,
		}},
	}
}

func (h *HikariBehavior) IsMoveLocked(nowMs int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.readyActive && nowMs < h.readyUntil
}

func (h *HikariBehavior) interruptReadyLocked(actorID uint32) ActionResult {
	h.readyActive = false
	h.readyUntil = 0
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: hkSkillSpace}},
		Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: hkSkillSpace, CooldownMS: 8000}},
		Buffs:      []BuffEvent{{Remove: true, TargetID: actorID, TemplateID: hkBuffSpSelf}},
	}
}

func (h *HikariBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !ctx.Controlled && !ctx.Killed {
		return ActionResult{}
	}
	var res ActionResult
	if h.readyActive {
		res = h.interruptReadyLocked(ctx.ActorID)
	}
	if ctx.Killed && h.templeActive {
		h.templeActive = false
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: hkSkillSpace, CooldownMS: 30000})
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: hkBuffSp1},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: hkBuffSp2},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: hkBuffSp3},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: hkBuffSp4},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: hkBuffSpEnd, Stacks: 1, DurationMS: 550},
		)
	}
	return res
}

func (h *HikariBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	var res ActionResult
	if h.readyActive && (ctx.Controlled || ctx.Silenced || ctx.AttackerDead) {
		res = h.interruptReadyLocked(ctx.ActorID)
	}

	if h.eCharges < 2 && h.eNextChargeAt > 0 && nowMs >= h.eNextChargeAt {
		chargeMS := int64(ScaleCooldownMS(6000, ctx.CDRPct))
		for h.eCharges < 2 && nowMs >= h.eNextChargeAt {
			h.eCharges++
			if h.eCharges < 2 {
				h.eNextChargeAt += chargeMS
			} else {
				h.eNextChargeAt = 0
			}
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      hkSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(h.eCharges),
			NextChargeMS: uint64(h.eNextChargeAt),
		})
	}
	return res
}

func hkMarkTargets(hitTargets []uint32) ActionResult {
	if len(hitTargets) == 0 {
		return ActionResult{}
	}
	var buffs []BuffEvent
	for _, tid := range hitTargets {
		buffs = append(buffs,
			BuffEvent{TargetID: tid, TemplateID: hkBuffMark1, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: tid, TemplateID: hkBuffMark2, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: tid, TemplateID: hkBuffMark3, Stacks: 1, DurationMS: 2000},
		)
	}
	return ActionResult{Buffs: buffs}
}

func (h *HikariBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != hkSkillE {
		return ActionResult{}
	}
	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.PosX, ctx.PosY
	}
	return ActionResult{
		Objects: []ObjectEvent{{
			Template:        hkSkillE,
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          380,
			DestroyOnExpire: true,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:                    "circle",
			Template:                 hkSkillE,
			StartX:                   tx,
			StartY:                   ty,
			DestX:                    tx,
			DestY:                    ty,
			Radius:                   168,
			ExactCenter:              true,
			SkipNPCs:                 true,
			School:                   "energy",
			DamageMult:               1.0,
			ExtraTrueMissingPct:      0.05,
			OnHitBuffs:               []uint32{hkBuffESlow1, hkBuffESlow2},
			RequireHPLossForCallback: true,
			OnAreaHitTargets:         hkMarkTargets,
		}},
	}
}

func (h *HikariBehavior) inspireBuffs(ctx *ActorContext) []BuffEvent {
	return []BuffEvent{
		{TargetID: ctx.ActorID, TemplateID: hkBuffInsp2, Stacks: 1, DurationMS: 830},
		{TargetID: ctx.ActorID, TemplateID: hkBuffInsp3, Stacks: 1, DurationMS: 2000},
	}
}

func (h *HikariBehavior) inspireAllyArea(ctx *ActorContext) AreaHitEvent {
	return AreaHitEvent{
		Shape:       "circle",
		Template:    hkBuffInsp1,
		StartX:      ctx.PosX,
		StartY:      ctx.PosY,
		DestX:       ctx.PosX,
		DestY:       ctx.PosY,
		Radius:      432,
		ExactCenter: true,
		SkipNPCs:    true,
		School:      "energy",
		NoDamage:    true,
		AllyBuffs:   []uint32{hkBuffInsp1},
	}
}

func (h *HikariBehavior) spacePulseAction(actorID uint32, cx, cy int16, index int) ActionResult {
	ratio := 0.05
	if index == 1 {
		ratio = 0.10
	}
	res := ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:                    "circle",
			Template:                 hkSkillSpace,
			StartX:                   cx,
			StartY:                   cy,
			DestX:                    cx,
			DestY:                    cy,
			Radius:                   432,
			ExactCenter:              true,
			SkipNPCs:                 true,
			School:                   "true",
			IgnoreArmor:              true,
			TargetMissingPct:         ratio,
			AllyCleanse:              true,
			AllyHealCasterMaxPct:     ratio,
			AllyBuffs:                []uint32{hkBuffInsp1},
			OnHitBuffs:               []uint32{382605, 382606, 382607, 382608},
			PushTargets:              true,
			PushDestX:                cx,
			PushDestY:                cy,
			PushMaxDist:              120,
			PushSpeed:                360,
			PushMoveType:             1,
			RequireHPLossForCallback: true,
			OnAreaHitTargets:         hkMarkTargets,
		}},
	}
	if index == 1 {
		res.Skills = []SkillEvent{{Template: hkSkillSpace, StartX: cx, StartY: cy, DestX: cx, DestY: cy}}
		res.Buffs = []BuffEvent{
			{TargetID: actorID, TemplateID: hkBuffSp1, Stacks: 1, DurationMS: 2750},
			{TargetID: actorID, TemplateID: hkBuffSp2, Stacks: 1, DurationMS: 3500},
			{TargetID: actorID, TemplateID: hkBuffSp3, Stacks: 1, DurationMS: 3000},
			{TargetID: actorID, TemplateID: hkBuffSp4, Stacks: 1, DurationMS: 3000},
		}
	}
	if index == 3 {
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: hkBuffSp1},
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: hkBuffSp2},
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: hkBuffSp3},
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: hkBuffSp4},
			BuffEvent{TargetID: actorID, TemplateID: hkBuffSpEnd, Stacks: 1, DurationMS: 550},
		)
	}
	return res
}

func (h *HikariBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	if ctx.SlotOnCD || h.readyActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	epoch := h.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       hkBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   hkBasicAttack,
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
		if h.eCharges <= 0 {
			return ActionResult{}
		}
		h.eCharges--
		if h.eNextChargeAt == 0 {
			h.eNextChargeAt = now + int64(ScaleCooldownMS(6000, ctx.CDRPct))
		}
		tx, ty := Aimed(startX, startY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      hkSkillE,
				CooldownMS:   3000,
				HasCount:     true,
				Count:        int8(h.eCharges),
				NextChargeMS: uint64(h.eNextChargeAt),
			}},
			Buffs:     h.inspireBuffs(ctx),
			AreaHits:  []AreaHitEvent{h.inspireAllyArea(ctx)},
			Fires: []FireEvent{{
				Template:         hkSkillE,
				StartX:           startX,
				StartY:           startY,
				DestX:            tx,
				DestY:            ty,
				Speed:            750,
				DamageMult:       0,
				SkipDirectDamage: true,
				School:           "energy",
				ThroughWalls:     true,
			}},
		}

	case 2:
		if h.templeActive {
			return ActionResult{}
		}
		h.readyActive = true
		h.readyUntil = now + 1000
		buffs := append(h.inspireBuffs(ctx), BuffEvent{TargetID: ctx.ActorID, TemplateID: hkBuffSpSelf, Stacks: 1, DurationMS: 1000})
		return ActionResult{
			Skills:    []SkillEvent{{Template: hkSkillSpace, StartX: startX, StartY: startY, DestX: startX, DestY: startY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: hkSkillSpace, CooldownMS: 34000}},
			Buffs:     buffs,
			AreaHits: []AreaHitEvent{
				h.inspireAllyArea(ctx),
				{
					Shape:       "circle",
					Template:    hkSkillSpace,
					StartX:      startX,
					StartY:      startY,
					DestX:       startX,
					DestY:       startY,
					Radius:      432,
					ExactCenter: true,
					SkipNPCs:    true,
					School:      "energy",
					NoDamage:    true,
					OnHitBuffs:  []uint32{hkBuffSpEnemy},
				},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 1000,
					RunEx: func(cctx *DelayedContext) ActionResult {
						h.mu.Lock()
						if h.epoch != epoch || !h.readyActive {
							h.mu.Unlock()
							return ActionResult{}
						}
						h.readyActive = false
						h.readyUntil = 0
						h.templeActive = true
						h.mu.Unlock()
						cx, cy := startX, startY
						if cctx != nil {
							cx, cy = cctx.PosX, cctx.PosY
						}
						return h.spacePulseAction(ctx.ActorID, cx, cy, 1)
					},
				},
				{
					DelayMS: 2500,
					RunEx: func(cctx *DelayedContext) ActionResult {
						h.mu.Lock()
						valid := h.epoch == epoch && h.templeActive
						h.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						cx, cy := startX, startY
						if cctx != nil {
							cx, cy = cctx.PosX, cctx.PosY
						}
						return h.spacePulseAction(ctx.ActorID, cx, cy, 2)
					},
				},
				{
					DelayMS: 4000,
					RunEx: func(cctx *DelayedContext) ActionResult {
						h.mu.Lock()
						if h.epoch != epoch || !h.templeActive {
							h.mu.Unlock()
							return ActionResult{}
						}
						h.templeActive = false
						h.mu.Unlock()
						cx, cy := startX, startY
						if cctx != nil {
							cx, cy = cctx.PosX, cctx.PosY
						}
						out := h.spacePulseAction(ctx.ActorID, cx, cy, 3)
						out.Cooldowns = append(out.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: hkSkillSpace, CooldownMS: 30000})
						return out
					},
				},
			},
		}

	case 3, 10:
		rx, ry := destX, destY
		if dist := math.Hypot(float64(destX-startX), float64(destY-startY)); dist > 600 {
			rx, ry = Aimed(startX, startY, destX, destY, 600, true)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: hkSkillR, CooldownMS: 8000}},
			Buffs:     h.inspireBuffs(ctx),
			AreaHits:  []AreaHitEvent{h.inspireAllyArea(ctx)},
			Objects: []ObjectEvent{{
				Template:        hkObjRStart,
				PosX:            rx,
				PosY:            ry,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          750,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 750,
				Run: func() ActionResult {
					h.mu.Lock()
					valid := h.epoch == epoch
					h.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        hkObjRExp,
							PosX:            rx,
							PosY:            ry,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							LifeMS:          550,
							DestroyOnExpire: true,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:                    "circle",
							Template:                 hkSkillR,
							StartX:                   rx,
							StartY:                   ry,
							DestX:                    rx,
							DestY:                    ry,
							Radius:                   168,
							ExactCenter:              true,
							SkipNPCs:                 true,
							School:                   "energy",
							DamageMult:               1.0,
							OnHitBuffs:               []uint32{hkBuffRDot},
							RequireHPLossForCallback: true,
							OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
								out := hkMarkTargets(hitTargets)
								for _, tid := range hitTargets {
									targetIDCopy := tid
									for step := 1; step <= 3; step++ {
										out.Delayed = append(out.Delayed, DelayedAction{
											DelayMS: 1500 * step,
											Run: func() ActionResult {
												return ActionResult{
													AreaHits: []AreaHitEvent{{
														Shape:                    "circle",
														Template:                 hkSkillR,
														TargetID:                 targetIDCopy,
														RequireTargetBuff:        hkBuffRDot,
														RequireTargetBuffCaster:  ctx.ActorID,
														ExactCenter:              true,
														SkipNPCs:                 true,
														School:                   "true",
														Periodic:                 true,
														IgnoreArmor:              true,
														TargetMissingPct:         0.05,
														OnHitBuffs:               []uint32{hkBuffRSlow},
														RequireHPLossForCallback: true,
														OnAreaHitTargets:         hkMarkTargets,
													}},
												}
											},
										})
									}
								}
								return out
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}
