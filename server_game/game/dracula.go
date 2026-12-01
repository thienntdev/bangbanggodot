package game

import (
	"sync"
	"time"
)

const (
	drBasicSonic   = uint32(332100) // Siêu Âm Ba (1.0x physical)
	drBuffDot      = uint32(332111) // Rút máu 1%/s (3s)
	drBuffRegen    = uint32(332112) // Hồi máu 1%/s (3s)
	drSkillE       = uint32(332201) // Hắc Dực Biên Bức
	drBulletBat    = uint32(332211) // Đạn dơi (0.66x physical)
	drSkillECancel = uint32(332221) // Hủy dạng dơi / buff kết thúc (500ms)
	drSkillSpace   = uint32(332301) // Tiên Huyết Nghi Thức (3.58x physical)
	drBuffRitSelf  = uint32(332311) // Khóa nghi thức (bản thân, 1.5s)
	drBuffRitTgt   = uint32(332313) // Khóa nghi thức (mục tiêu, 1.5s)
	drSkillR       = uint32(332401) // Huyết Sắc Khế Ước (R)
	drBuffRSelf    = uint32(332402) // Khóa liên kết (bản thân, 5s)
)

var drPassiveBuffs = []uint32{332101, 332102, 332103}
var drBatFormBuffs = []uint32{332202, 332203, 332204, 332205, 332206, 332207, 332208, 332209, 332210}
var drLoanSelfBuffs = []uint32{332413, 332415}
var drLoanTargetBuffs = []uint32{332414, 332416}

// DraculaBehavior implements TankID 10000057 (Dracula / DraculaActions).
type DraculaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool

	batActive bool
	batBegin  int64
	batNextMS int64
	batWaves  int

	ritualActive   bool
	ritualAtMS     int64
	ritualTargetID uint32
	ritualX        int16
	ritualY        int16

	linkActive   bool
	linkSlot     uint8
	linkTargetID uint32
	linkNextMS   int64
	linkEndMS    int64
}

func init() {
	RegisterTankBehavior(10000057, func() ActorBehavior {
		return &DraculaBehavior{}
	})
}

func (d *DraculaBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.spawnBuffSent = false
	d.batActive = false
	d.ritualActive = false
	d.linkActive = false
}

func (d *DraculaBehavior) endBatLocked(ctx *ActorContext, burst bool) ActionResult {
	d.batActive = false
	res := ActionResult{
		BypassMPCost:   true,
		BypassCooldown: true,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:  1,
			SkillID: drSkillE,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    drSkillE,
			CooldownMS: 8000,
		}},
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: drSkillECancel,
			Stacks:     1,
			DurationMS: 500,
		}},
	}
	for _, bid := range drBatFormBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: bid,
		})
	}
	if burst {
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   drSkillE,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     120,
			School:     "physical",
			DamageMult: 0.95,
			Lifesteal:  0.25,
			OnHitBuffs: []uint32{drBuffDot},
		})
	}
	return res
}

func (d *DraculaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if slotNo == 1 && d.batActive {
		if now < d.batBegin+500 {
			return ActionResult{}
		}
		return d.endBatLocked(ctx, true)
	}
	if d.ritualActive || d.batActive {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   drBasicSonic,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		d.batActive = true
		d.batBegin = now
		d.batNextMS = now + 500
		d.batWaves = 0
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  1,
				SkillID: drSkillECancel,
			}},
			Skills: []SkillEvent{{
				Template: drSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   drSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     120,
				School:     "physical",
				DamageMult: 0.68,
				Lifesteal:  0.25,
				OnHitBuffs: []uint32{drBuffDot},
			}},
		}
		for _, bid := range drBatFormBuffs {
			dur := uint32(3000)
			if bid == 332209 {
				dur = 500
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		return res

	case 2:
		if d.linkActive {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 264, false)
		d.ritualActive = true
		d.ritualAtMS = now + 1500
		d.ritualTargetID = targetID
		d.ritualX = tx
		d.ritualY = ty
		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    drSkillSpace,
				CooldownMS: 30000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: drBuffRitSelf, Stacks: 1, DurationMS: 1500},
			},
			Skills: []SkillEvent{{
				Template: drSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: drBuffRitTgt,
				Stacks:     1,
				DurationMS: 1500,
			})
		}
		return res

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, false)
		d.linkActive = true
		d.linkSlot = slotNo
		d.linkTargetID = targetID
		d.linkNextMS = now + 1000
		d.linkEndMS = now + 5000
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: drBuffRSelf, Stacks: 1, DurationMS: 5000},
			},
			Skills: []SkillEvent{{
				Template: drSkillR,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
		}
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: drSkillR,
				Stacks:     1,
				DurationMS: 5000,
			})
		}
		return res
	}

	return ActionResult{}
}

func (d *DraculaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != drBasicSonic && template != drBulletBat {
		return ActionResult{}
	}
	return ActionResult{
		HealSelfMaxPct: 0.01,
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: drBuffDot, Stacks: 1, DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: drBuffRegen, Stacks: 1, DurationMS: 3000},
		},
	}
}

func (d *DraculaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	var res ActionResult
	if !d.spawnBuffSent {
		d.spawnBuffSent = true
		for _, bid := range drPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	if d.batActive && nowMs >= d.batNextMS {
		d.batWaves++
		d.batNextMS += 500
		tx, ty := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 360, false)
		res.Fires = append(res.Fires, FireEvent{
			Template:   drBulletBat,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      tx,
			DestY:      ty,
			Speed:      685,
			DamageMult: 0.66,
			School:     "physical",
			Lifesteal:  0.25,
		})
		if d.batWaves >= 6 {
			endRes := d.endBatLocked(ctx, true)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
			res.AreaHits = append(res.AreaHits, endRes.AreaHits...)
		}
	}

	if d.ritualActive && nowMs >= d.ritualAtMS {
		d.ritualActive = false
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: drBuffRitSelf},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: drBuffRegen, Stacks: 1, DurationMS: 3000},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   drSkillSpace,
			StartX:     d.ritualX,
			StartY:     d.ritualY,
			DestX:      d.ritualX,
			DestY:      d.ritualY,
			Radius:     96,
			School:     "physical",
			DamageMult: 3.58,
			Lifesteal:  0.25,
			OnHitBuffs: []uint32{drBuffDot},
		})
	}

	if d.linkActive {
		if nowMs >= d.linkNextMS {
			d.linkNextMS += 1000
			for _, bid := range drLoanSelfBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: bid,
					Stacks:     1,
					DurationMS: 1500,
				})
			}
			if d.linkTargetID != 0 {
				for _, bid := range drLoanTargetBuffs {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID:   d.linkTargetID,
						TemplateID: bid,
						Stacks:     1,
						DurationMS: 1500,
					})
				}
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   drSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     360,
				School:     "physical",
				DamageMult: 1.0,
				Lifesteal:  0.25,
				OnHitBuffs: []uint32{drBuffDot},
			})
		}
		if nowMs >= d.linkEndMS {
			d.linkActive = false
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:     d.linkSlot,
				SkillID:    drSkillR,
				CooldownMS: 6000,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				Remove:     true,
				TargetID:   ctx.ActorID,
				TemplateID: drBuffRSelf,
			})
		}
	}

	return res
}
