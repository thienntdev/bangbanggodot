package game

import (
	"sync"
	"time"
)

const (
	noelBasicSnow   = uint32(329100) // Cầu Tuyết (1.0x energy)
	noelPassiveGift = uint32(329101) // Phát Quà Đại Tiệc
	noelSkillE      = uint32(329201) // Tuần Lộc Xung Phong (2.25x energy, piercing)
	noelSkillSpace  = uint32(329301) // Hộp Quà Noel
	noelBuffBoxTick = uint32(329302) // Hẹn giờ nhốt hộp (830ms)
	noelObjBox      = uint32(329303) // Hộp Quà Noel (8s)
	noelSkillR      = uint32(329401) // Cầu Tuyết Điên Cuồng (1.65x energy, 120px)
	noelBuffRSlow   = uint32(329402) // Làm chậm -50% (2s)
)

var noelGiftTemplates = []uint32{329103, 329104, 329105}
var noelBoxLockBuffs = []uint32{329304, 329305, 329306}

type noelPendingBox struct {
	targetID uint32
	x        int16
	y        int16
	lockMS   int64
}

// NoelBehavior implements TankID 10000054 (Ông già Noel / NoelActions).
type NoelBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	giftIdx       int

	eCount        int
	eNextChargeMS int64
	rCount        int
	rNextChargeMS int64

	readyActive bool
	readySlot   uint8
	readyAtMS   int64
	readyDestX  int16
	readyDestY  int16

	pendingBoxes []noelPendingBox
}

func init() {
	RegisterTankBehavior(10000054, func() ActorBehavior {
		return &NoelBehavior{}
	})
}

func (n *NoelBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.spawnBuffSent = false
	n.giftIdx = 0
	n.eCount = 3
	n.eNextChargeMS = 0
	n.rCount = 3
	n.rNextChargeMS = 0
	n.readyActive = false
	n.pendingBoxes = nil
}

func (n *NoelBehavior) nextGiftObject(ctx *ActorContext) ObjectEvent {
	tpl := noelGiftTemplates[n.giftIdx%len(noelGiftTemplates)]
	n.giftIdx++
	return ObjectEvent{
		Template:        tpl,
		PosX:            ctx.PosX + 72,
		PosY:            ctx.PosY,
		Camp:            ctx.Camp,
		OwnerID:         ctx.ActorID,
		LifeMS:          5000,
		DestroyOnExpire: true,
	}
}

func (n *NoelBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.readyActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   noelBasicSnow,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if n.eCount <= 0 {
			return ActionResult{}
		}
		n.eCount--
		if n.eNextChargeMS == 0 {
			n.eNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 1000, true)
		n.readyActive = true
		n.readySlot = 1
		n.readyAtMS = now + 50
		n.readyDestX = tx
		n.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    noelSkillE,
				CooldownMS: 1500,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: noelSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Objects: []ObjectEvent{n.nextGiftObject(ctx)},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 960, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    noelSkillSpace,
				CooldownMS: 25000,
			}},
			Objects: []ObjectEvent{n.nextGiftObject(ctx)},
			Fires: []FireEvent{{
				Template:   noelSkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      870,
				DamageMult: 0,
				School:     "energy",
			}},
		}

	case 3, 10:
		if n.rCount <= 0 {
			return ActionResult{}
		}
		n.rCount--
		if n.rNextChargeMS == 0 {
			n.rNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
		n.readyActive = true
		n.readySlot = slotNo
		n.readyAtMS = now + 50
		n.readyDestX = tx
		n.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    noelSkillR,
				CooldownMS: 1500,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: noelSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Objects: []ObjectEvent{n.nextGiftObject(ctx)},
		}
	}

	return ActionResult{}
}

func (n *NoelBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case noelSkillSpace:
		n.mu.Lock()
		n.pendingBoxes = append(n.pendingBoxes, noelPendingBox{
			targetID: targetID,
			x:        ctx.TargetX,
			y:        ctx.TargetY,
			lockMS:   time.Now().UnixMilli() + 830,
		})
		n.mu.Unlock()
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: noelSkillSpace, Stacks: 1, DurationMS: 1150},
				{TargetID: targetID, TemplateID: noelBuffBoxTick, Stacks: 1, DurationMS: 830},
			},
		}

	case noelSkillR:
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   noelSkillR,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     120,
				School:     "energy",
				DamageMult: 1.65,
				OnHitBuffs: []uint32{noelBuffRSlow},
			}},
		}
	}
	return ActionResult{}
}

func (n *NoelBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	var res ActionResult
	if !n.spawnBuffSent {
		n.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: noelPassiveGift,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	for n.eNextChargeMS != 0 && n.eNextChargeMS <= nowMs {
		if n.eCount < 3 {
			n.eCount++
		}
		if n.eCount < 3 {
			n.eNextChargeMS += 6000
		} else {
			n.eNextChargeMS = 0
		}
	}

	for n.rNextChargeMS != 0 && n.rNextChargeMS <= nowMs {
		if n.rCount < 3 {
			n.rCount++
		}
		if n.rCount < 3 {
			n.rNextChargeMS += 6000
		} else {
			n.rNextChargeMS = 0
		}
	}

	if n.readyActive && nowMs >= n.readyAtMS {
		n.readyActive = false
		if n.readySlot == 1 {
			healPct := 0.20
			if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.EnergyAtk > 0 {
				healPct = (2.25 * ctx.Config.Combat.EnergyAtk) / float64(ctx.Config.HP)
			}
			res.HealSelfMaxPct = healPct
			res.Fires = append(res.Fires, FireEvent{
				Template:   noelSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      n.readyDestX,
				DestY:      n.readyDestY,
				Speed:      740,
				DamageMult: 2.25,
				School:     "energy",
				Piercing:   true,
			})
		} else {
			res.Fires = append(res.Fires, FireEvent{
				Template:   noelSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      n.readyDestX,
				DestY:      n.readyDestY,
				Speed:      1020,
				DamageMult: 0,
				School:     "energy",
			})
		}
	}

	remaining := n.pendingBoxes[:0]
	for _, b := range n.pendingBoxes {
		if nowMs >= b.lockMS {
			res.Objects = append(res.Objects, ObjectEvent{
				Template: noelObjBox,
				PosX:     b.x,
				PosY:     b.y,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   8000,
			})
			for _, bid := range noelBoxLockBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   b.targetID,
					TemplateID: bid,
					Stacks:     1,
					DurationMS: 8000,
				})
			}
			continue
		}
		remaining = append(remaining, b)
	}
	n.pendingBoxes = remaining

	return res
}
