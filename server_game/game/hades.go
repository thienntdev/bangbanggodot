package game

import (
	"sync"
	"time"
)

const (
	hdTankID uint32 = 10000092

	hdBasicRanged   uint32 = 367100
	hdBuffRangedDeb uint32 = 367102
	hdBasicMelee1   uint32 = 367110
	hdBasicMelee2   uint32 = 367130
	hdBasicEnh1     uint32 = 367120
	hdBasicEnh2     uint32 = 367140
	hdBuffAltNorm   uint32 = 367113
	hdBuffAltEnh    uint32 = 367124
	hdBuffMeleeDeb  uint32 = 367120

	hdSkillERanged uint32 = 367201
	hdBuffESlow    uint32 = 367202
	hdSkillEMelee  uint32 = 367601
	hdBuffEEnh     uint32 = 367602
	hdBuffEAtkSpd  uint32 = 367603

	hdSkillSpace   uint32 = 367301
	hdObjSpVanish  uint32 = 367302
	hdBuffSpVanish uint32 = 367303
	hdBuffSpFear   uint32 = 367307
	hdObjSpDomain  uint32 = 367312
	hdBuffSpSelf   uint32 = 367310
	hdBuffSpLand   uint32 = 367311

	hdSkillRRanged uint32 = 367401
	hdSkillRMelee  uint32 = 367501
)

var hdEMarks = []uint32{367203, 367204, 367205, 367206}
var hdMeleeFormBuffs = []uint32{367401, 367402, 367403, 367404}
var hdRangedFormBuffs = []uint32{367501, 367504}
var hdSwitchBuffs = []uint32{367405, 367406, 367407}

func init() {
	RegisterTankBehavior(hdTankID, func() ActorBehavior {
		return &HadesBehavior{}
	})
}

// HadesBehavior implements Hades (10000092) matching hades_actions.py.
type HadesBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch      uint64
	melee      bool
	altNorm    bool
	altEnh     bool
	enhUntilMS int64
	eBankEndMS [2]int64
}

func (h *HadesBehavior) OnSpawn(ctx *ActorContext) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.epoch++
	h.melee = false
	h.altNorm = false
	h.altEnh = false
	h.enhUntilMS = 0
	h.eBankEndMS = [2]int64{}
}

func (h *HadesBehavior) currentBasicLocked(now int64) uint32 {
	if !h.melee {
		return hdBasicRanged
	}
	if h.enhUntilMS > now {
		if h.altEnh {
			return hdBasicEnh2
		}
		return hdBasicEnh1
	}
	if h.altNorm {
		return hdBasicMelee2
	}
	return hdBasicMelee1
}

func (h *HadesBehavior) currentELocked() uint32 {
	if h.melee {
		return hdSkillEMelee
	}
	return hdSkillERanged
}

func (h *HadesBehavior) currentRLocked() uint32 {
	if h.melee {
		return hdSkillRMelee
	}
	return hdSkillRRanged
}

func (h *HadesBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	h.mu.Lock()
	defer h.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := h.epoch

	switch slotNo {
	case 0:
		if !h.melee {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
			return ActionResult{
				Fires: []FireEvent{{
					Template:   hdBasicRanged,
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

		skill := h.currentBasicLocked(now)
		enhanced := h.enhUntilMS > now
		lifesteal := 0.30
		if enhanced {
			lifesteal = 1.80
			h.altEnh = !h.altEnh
		} else {
			h.altNorm = !h.altNorm
		}
		nextBasic := h.currentBasicLocked(now)
		altBuff := hdBuffAltNorm
		altActive := h.altNorm
		if enhanced {
			altBuff = hdBuffAltEnh
			altActive = h.altEnh
		}
		var buffs []BuffEvent
		if altActive {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: altBuff, Stacks: 1, DurationMS: 2000})
		} else {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: altBuff})
		}

		return ActionResult{
			Skills: []SkillEvent{{
				Template: skill,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:         "cone",
				Template:      skill,
				StartX:        ctx.PosX,
				StartY:        ctx.PosY,
				DestX:         destX,
				DestY:         destY,
				Radius:        168,
				AngleDeg:      180,
				School:        "energy",
				DamageMult:    1.0,
				Basic:         true,
				Lifesteal:     lifesteal,
				MarkBuff:      hdEMarks[0],
				MarkBonusMult: 1.5,
				OnHitBuffs:    []uint32{hdBuffMeleeDeb},
			}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextBasic, CooldownMS: 0}},
		}

	case 1:
		bankIdx := 0
		if h.melee {
			bankIdx = 1
		}
		h.eBankEndMS[bankIdx] = now + 6000
		skill := h.currentELocked()

		if h.melee {
			return ActionResult{
				Skills: []SkillEvent{{
					Template: skill,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    destX,
					DestY:    destY,
				}},
				Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: skill, CooldownMS: 6000}},
				AreaHits: []AreaHitEvent{{
					Shape:      "circle",
					Template:   skill,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      ctx.PosX,
					DestY:      ctx.PosY,
					Radius:     192,
					School:     "energy",
					DamageMult: 1.67,
					OnAreaHit: func(hitCount int) ActionResult {
						if hitCount <= 0 {
							return ActionResult{}
						}
						h.mu.Lock()
						defer h.mu.Unlock()
						h.enhUntilMS = time.Now().UnixMilli() + 5000
						return ActionResult{
							Buffs: []BuffEvent{
								{TargetID: ctx.ActorID, TemplateID: hdBuffEEnh, Stacks: 1, DurationMS: 5000},
								{TargetID: ctx.ActorID, TemplateID: hdBuffEAtkSpd, Stacks: 1, DurationMS: 5000},
							},
							SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: h.currentBasicLocked(time.Now().UnixMilli()), CooldownMS: 0}},
						}
					},
				}},
			}
		}

		onHit := append([]uint32{hdBuffESlow}, hdEMarks...)
		return ActionResult{
			Skills: []SkillEvent{{
				Template: skill,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: skill, CooldownMS: 6000}},
			AreaHits: []AreaHitEvent{{
				Shape:      "cone",
				Template:   skill,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      destX,
				DestY:      destY,
				Radius:     480,
				AngleDeg:   45,
				School:     "energy",
				DamageMult: 1.32,
				OnHitBuffs: onHit,
			}},
		}

	case 2:
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		var buffs []BuffEvent
		if targetID != 0 {
			buffs = []BuffEvent{
				{TargetID: targetID, TemplateID: hdSkillSpace, Stacks: 1, DurationMS: 1000},
				{TargetID: targetID, TemplateID: 367306, Stacks: 1, DurationMS: 5000},
				{TargetID: targetID, TemplateID: hdBuffSpFear, Stacks: 1, DurationMS: 1500},
			}
		}

		delayed := []DelayedAction{
			{
				DelayMS: 10,
				Run: func() ActionResult {
					return ActionResult{
						ImmuneMS: 1000,
						Objects: []ObjectEvent{{
							Template:        hdObjSpVanish,
							PosX:            startX,
							PosY:            startY,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							DestroyOnExpire: true,
							LifeMS:          1000,
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: hdBuffSpVanish,
							Stacks:     1,
							DurationMS: 1000,
						}},
					}
				},
			},
			{
				DelayMS: 1010,
				Run: func() ActionResult {
					h.mu.Lock()
					defer h.mu.Unlock()
					if h.epoch != epoch {
						return ActionResult{}
					}
					var landBuffs []BuffEvent
					if targetID != 0 {
						landBuffs = append(landBuffs, BuffEvent{TargetID: targetID, TemplateID: hdBuffSpLand, Stacks: 1, DurationMS: 450})
					}
					landBuffs = append(landBuffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: hdBuffSpSelf, Stacks: 1, DurationMS: 300})
					return ActionResult{
						Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
						Objects: []ObjectEvent{{
							Template:        hdObjSpDomain,
							PosX:            lx,
							PosY:            ly,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							DestroyOnExpire: true,
							LifeMS:          4000,
						}},
						Buffs: landBuffs,
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   hdSkillSpace,
							StartX:     lx,
							StartY:     ly,
							DestX:      lx,
							DestY:      ly,
							Radius:     264,
							School:     "energy",
							DamageMult: 2.23,
						}},
					}
				},
			},
		}
		for i := 1; i <= 16; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 1010 + 250*i,
				Run: func() ActionResult {
					h.mu.Lock()
					defer h.mu.Unlock()
					if h.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   hdObjSpDomain,
							StartX:     lx,
							StartY:     ly,
							DestX:      lx,
							DestY:      ly,
							Radius:     264,
							DamageMult: 0,
							OnHitBuffs: []uint32{367308, 367309, 367313},
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: hdBuffSpSelf,
							Stacks:     1,
							DurationMS: 300,
						}},
					}
				},
			})
		}

		return ActionResult{
			Skills: []SkillEvent{{
				Template: hdSkillSpace,
				TargetID: targetID,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: hdSkillSpace, CooldownMS: 25000}},
			Buffs:     buffs,
			Delayed:   delayed,
		}

	case 10:
		oldSkill := h.currentRLocked()
		h.melee = !h.melee
		newBank := 0
		if h.melee {
			newBank = 1
		}
		var eRemMS uint32
		if h.eBankEndMS[newBank] > now {
			eRemMS = uint32(h.eBankEndMS[newBank] - now)
		}

		var buffs []BuffEvent
		for _, bid := range append(append([]uint32{}, hdMeleeFormBuffs...), hdRangedFormBuffs...) {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
		}
		buffs = append(buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: hdBuffAltNorm},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: hdBuffAltEnh},
		)
		if h.melee {
			for _, bid := range hdMeleeFormBuffs {
				buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1})
			}
		} else {
			for _, bid := range hdRangedFormBuffs {
				buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1})
			}
		}
		for _, bid := range hdSwitchBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
		}

		newBasic := h.currentBasicLocked(now)
		newE := h.currentELocked()
		newR := h.currentRLocked()

		return ActionResult{
			Skills: []SkillEvent{{
				Template: oldSkill,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: newBasic, CooldownMS: 0},
				{SlotNo: 1, SkillID: newE, CooldownMS: eRemMS},
				{SlotNo: 10, SkillID: newR, CooldownMS: 6000},
			},
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: newE, CooldownMS: eRemMS},
				{SlotNo: 10, SkillID: newR, CooldownMS: 6000},
			},
		}
	}

	return ActionResult{}
}

func (h *HadesBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != hdBasicRanged {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   targetID,
			TemplateID: hdBuffRangedDeb,
			Stacks:     1,
			DurationMS: 3000,
		}},
		CooldownPcts: []CooldownPctEvent{{
			SlotNo:  10,
			SkillID: hdSkillRRanged,
			Factor:  0.85,
		}},
	}
}
