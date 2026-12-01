package game

import (
	"math"
	"sync"
	"time"
)

const (
	hkTankID uint32 = 10000107

	hkBasicAttack uint32 = 382100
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

	hkSkillR    uint32 = 382401
	hkObjRStart uint32 = 382401
	hkObjRExp   uint32 = 382402
	hkBuffRDot  uint32 = 382412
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
}

func (h *HikariBehavior) OnSpawn(ctx *ActorContext) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.epoch++
	h.eCharges = 2
	h.eNextChargeAt = 0
}

func (h *HikariBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.eCharges < 2 && h.eNextChargeAt > 0 && nowMs >= h.eNextChargeAt {
		h.eCharges++
		if h.eCharges < 2 {
			h.eNextChargeAt = nowMs + 6000
		} else {
			h.eNextChargeAt = 0
		}
	}
	return ActionResult{}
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
		AreaHits: []AreaHitEvent{
			{
				Shape:      "circle",
				Template:   hkSkillE,
				StartX:     tx,
				StartY:     ty,
				DestX:      tx,
				DestY:      ty,
				Radius:     168,
				School:     "energy",
				DamageMult: 1.0,
				OnHitBuffs: []uint32{hkBuffMark1, hkBuffMark2, hkBuffMark3, hkBuffESlow1, hkBuffESlow2},
			},
			{
				Shape:            "circle",
				Template:         hkSkillE,
				StartX:           tx,
				StartY:           ty,
				DestX:            tx,
				DestY:            ty,
				Radius:           168,
				School:           "true",
				TargetMissingPct: 0.05,
			},
		},
	}
}

func (h *HikariBehavior) inspireBuffs(ctx *ActorContext) []BuffEvent {
	return []BuffEvent{
		{TargetID: ctx.ActorID, TemplateID: hkBuffInsp1, Stacks: 1, DurationMS: 500},
		{TargetID: ctx.ActorID, TemplateID: hkBuffInsp2, Stacks: 1, DurationMS: 830},
		{TargetID: ctx.ActorID, TemplateID: hkBuffInsp3, Stacks: 1, DurationMS: 2000},
	}
}

func (h *HikariBehavior) spacePulseAction(ctx *ActorContext, index int) ActionResult {
	cx, cy := ctx.PosX, ctx.PosY
	ratio := 0.05
	if index == 1 {
		ratio = 0.10
	}
	res := ActionResult{
		CleanseCC:      true,
		HealSelfMaxPct: ratio,
		AreaHits: []AreaHitEvent{{
			Shape:            "circle",
			Template:         hkSkillSpace,
			StartX:           cx,
			StartY:           cy,
			DestX:            cx,
			DestY:            cy,
			Radius:           432,
			School:           "true",
			TargetMissingPct: ratio,
			OnHitBuffs:       []uint32{hkBuffMark1, hkBuffMark2, hkBuffMark3, 382605, 382606, 382607, 382608},
			PushTargets:      true,
			PushDestX:        cx,
			PushDestY:        cy,
			PushSpeed:        360,
			PushMoveType:     1,
		}},
	}
	if index == 1 {
		res.Skills = []SkillEvent{{Template: hkSkillSpace, StartX: cx, StartY: cy, DestX: cx, DestY: cy}}
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: hkBuffSp1, Stacks: 1, DurationMS: 2750},
			{TargetID: ctx.ActorID, TemplateID: hkBuffSp2, Stacks: 1, DurationMS: 3500},
			{TargetID: ctx.ActorID, TemplateID: hkBuffSp3, Stacks: 1, DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: hkBuffSp4, Stacks: 1, DurationMS: 3000},
		}
	}
	if index == 3 {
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

func (h *HikariBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := h.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		return ActionResult{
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
			h.eNextChargeAt = now + 6000
		}
		tx, ty := Aimed(startX, startY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: hkSkillE, CooldownMS: 3000}},
			Buffs:     h.inspireBuffs(ctx),
			Fires: []FireEvent{{
				Template:     hkSkillE,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        750,
				DamageMult:   0,
				School:       "energy",
				ThroughWalls: true,
			}},
		}

	case 2:
		buffs := append(h.inspireBuffs(ctx), BuffEvent{TargetID: ctx.ActorID, TemplateID: hkBuffSpSelf, Stacks: 1, DurationMS: 1000})
		return ActionResult{
			Skills:    []SkillEvent{{Template: hkSkillSpace, StartX: startX, StartY: startY, DestX: startX, DestY: startY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: hkSkillSpace, CooldownMS: 30000}},
			Buffs:     buffs,
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   hkSkillSpace,
				StartX:     startX,
				StartY:     startY,
				DestX:      startX,
				DestY:      startY,
				Radius:     432,
				School:     "energy",
				DamageMult: 0,
				OnHitBuffs: []uint32{hkBuffSpEnemy},
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 1000,
					Run: func() ActionResult {
						h.mu.Lock()
						valid := h.epoch == epoch
						h.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return h.spacePulseAction(ctx, 1)
					},
				},
				{
					DelayMS: 2500,
					Run: func() ActionResult {
						h.mu.Lock()
						valid := h.epoch == epoch
						h.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return h.spacePulseAction(ctx, 2)
					},
				},
				{
					DelayMS: 4000,
					Run: func() ActionResult {
						h.mu.Lock()
						valid := h.epoch == epoch
						h.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return h.spacePulseAction(ctx, 3)
					},
				},
			},
		}

	case 10:
		rx, ry := destX, destY
		if dist := math.Hypot(float64(destX-startX), float64(destY-startY)); dist > 600 {
			rx, ry = Aimed(startX, startY, destX, destY, 600, true)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: hkSkillR, CooldownMS: 8000}},
			Buffs:     h.inspireBuffs(ctx),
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
							Shape:      "circle",
							Template:   hkSkillR,
							StartX:     rx,
							StartY:     ry,
							DestX:      rx,
							DestY:      ry,
							Radius:     168,
							School:     "energy",
							DamageMult: 1.0,
							OnHitBuffs: []uint32{hkBuffMark1, hkBuffMark2, hkBuffMark3, hkBuffRDot},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}
