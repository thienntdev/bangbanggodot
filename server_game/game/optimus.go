package game

import (
	"sync"
	"time"
)

const (
	opBasicRocket = uint32(819010) // Hỏa Tiễn Pháo (1.0x physical)
	opMeleeSwing1 = uint32(819012) // Chém cận chiến 1
	opMeleeSwing2 = uint32(819013) // Chém cận chiến 2
	opBuffMeleeFX = uint32(8190116)
	opSkillE      = uint32(819021) // Bảo Vệ Tự Do (480x72, 1.46x / 1.96x)
	opBuffESlow   = uint32(8190214)
	opBuffESelf   = uint32(8190215)
	opBuffEDash   = uint32(8190221)
	opBuffEKnock  = uint32(8190222)
	opSkillSpace  = uint32(819031) // Phán Xét Kỵ Sĩ (8s melee form)
	opBuffSpSlow1 = uint32(8190313)
	opBuffSpSlow2 = uint32(8190317)
	opBuffSpEnd   = uint32(8190321)
	opSkillR      = uint32(819041) // Kiếm Phán Xét (1.88x, 192px)
	opObjSwordPre = uint32(8190411)
	opObjSword    = uint32(8190412)
	opBuffSwSelf  = uint32(8190421)
	opBuffSwSlow  = uint32(8190423)
)

var opFormBuffs = []uint32{8190311, 8190312, 8190315, 8190316}

type opSwordState struct {
	x      int16
	y      int16
	landMS int64
	endMS  int64
	landed bool
}

// OptimusBehavior implements TankID 10000062 (Optimus Prime / OptimusActions).
type OptimusBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	mp            int32

	formActive bool
	formEndMS  int64
	swingSkill uint32

	swords []opSwordState
}

func init() {
	RegisterTankBehavior(10000062, func() ActorBehavior {
		return &OptimusBehavior{}
	})
}

func (o *OptimusBehavior) OnSpawn(ctx *ActorContext) {
	o.mu.Lock()
	defer o.mu.Unlock()

	o.spawnBuffSent = false
	o.mp = 0
	o.formActive = false
	o.swingSkill = opMeleeSwing1
	o.swords = nil
}

func (o *OptimusBehavior) addRageLocked(delta int32) {
	o.mp += delta
	if o.mp < 0 {
		o.mp = 0
	} else if o.mp > 200 {
		o.mp = 200
	}
}

func (o *OptimusBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		if !o.formActive {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
			return ActionResult{
				BypassMPCost: true,
				Fires: []FireEvent{{
					Template:   opBasicRocket,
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
		}

		skill := o.swingSkill
		if o.swingSkill == opMeleeSwing1 {
			o.swingSkill = opMeleeSwing2
		} else {
			o.swingSkill = opMeleeSwing1
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 216, false)
		return ActionResult{
			BypassMPCost: true,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  0,
				SkillID: o.swingSkill,
			}},
			Skills: []SkillEvent{{
				Template: skill,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "cone",
				Template:   skill,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     216,
				AngleDeg:   180,
				School:     "physical",
				DamageMult: 1.0,
				Basic:      true,
				OnHitBuffs: []uint32{opBuffMeleeFX},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					o.mu.Lock()
					o.addRageLocked(5)
					o.mu.Unlock()
					return ActionResult{MPGain: 5}
				},
			}},
		}

	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    opSkillE,
				CooldownMS: 6000,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: opBuffESelf,
				Stacks:     1,
				DurationMS: 1000,
			}},
			Skills: []SkillEvent{{
				Template: opSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "rect",
				Template:   opSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     480,
				HalfWidth:  36,
				School:     "physical",
				DamageMult: 1.46,
				OnHitBuffs: []uint32{opBuffESlow},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					o.mu.Lock()
					o.addRageLocked(25)
					o.mu.Unlock()
					return ActionResult{MPGain: 25}
				},
			}},
		}

		for _, sw := range o.swords {
			if sw.endMS > now {
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: 0,
					DestX:    sw.x,
					DestY:    sw.y,
					Speed:    960,
					MoveType: 3,
				})
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: opBuffEDash,
					Stacks:     1,
					DurationMS: 500,
				})
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:      "rect",
					Template:   opSkillE,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      sw.x,
					DestY:      sw.y,
					Radius:     480,
					HalfWidth:  36,
					School:     "physical",
					DamageMult: 1.96,
					OnHitBuffs: []uint32{opBuffEKnock},
				})
				break
			}
		}
		return res

	case 2:
		if o.formActive || o.mp < 100 {
			return ActionResult{}
		}
		o.addRageLocked(-100)
		o.formActive = true
		o.formEndMS = now + 8000
		o.swingSkill = opMeleeSwing1
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			MPGain:         -100,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  0,
				SkillID: opMeleeSwing1,
			}},
			Skills: []SkillEvent{{
				Template: opSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   opSkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     216,
				School:     "physical",
				DamageMult: 3.37,
				OnHitBuffs: []uint32{opBuffSpSlow1, opBuffSpSlow2},
			}},
		}
		for _, bid := range opFormBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 8000,
			})
		}
		return res

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		o.swords = append(o.swords, opSwordState{
			x:      tx,
			y:      ty,
			landMS: now + 500,
			endMS:  now + 2500,
		})
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    opSkillR,
				CooldownMS: 8000,
			}},
			Objects: []ObjectEvent{{
				Template: opObjSwordPre,
				PosX:     tx,
				PosY:     ty,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   500,
			}},
			Skills: []SkillEvent{{
				Template: opSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
		}
	}

	return ActionResult{}
}

func (o *OptimusBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != opBasicRocket {
		return ActionResult{}
	}
	o.mu.Lock()
	o.addRageLocked(5)
	o.mu.Unlock()
	return ActionResult{MPGain: 5}
}

func (o *OptimusBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if damage <= 0 {
		return ActionResult{}
	}
	o.mu.Lock()
	o.addRageLocked(5)
	o.mu.Unlock()
	return ActionResult{MPGain: 5}
}

func (o *OptimusBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	var res ActionResult
	if !o.spawnBuffSent {
		o.spawnBuffSent = true
		for bid := uint32(8190101); bid <= 8190107; bid++ {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	if o.formActive && nowMs >= o.formEndMS {
		o.formActive = false
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:  0,
			SkillID: opBasicRocket,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     2,
			SkillID:    opSkillSpace,
			CooldownMS: 25000,
		})
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: opBuffSpEnd,
			Stacks:     1,
			DurationMS: 1000,
		})
		for _, bid := range opFormBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				Remove:     true,
				TargetID:   ctx.ActorID,
				TemplateID: bid,
			})
		}
	}

	rem := o.swords[:0]
	for i := range o.swords {
		sw := &o.swords[i]
		if !sw.landed && nowMs >= sw.landMS {
			sw.landed = true
			res.Objects = append(res.Objects, ObjectEvent{
				Template: opObjSword,
				PosX:     sw.x,
				PosY:     sw.y,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   2000,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: opBuffSwSelf,
				Stacks:     1,
				DurationMS: 2000,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   opSkillR,
				StartX:     sw.x,
				StartY:     sw.y,
				DestX:      sw.x,
				DestY:      sw.y,
				Radius:     192,
				School:     "physical",
				DamageMult: 1.88,
				OnHitBuffs: []uint32{opBuffSwSlow},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					o.mu.Lock()
					o.addRageLocked(25)
					o.mu.Unlock()
					return ActionResult{MPGain: 25}
				},
			})
		}
		if nowMs < sw.endMS {
			rem = append(rem, *sw)
		}
	}
	o.swords = rem

	return res
}
