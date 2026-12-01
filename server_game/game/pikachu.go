package game

import (
	"sync"
	"time"
)

const (
	pikaBasicNormal = uint32(321100) // Tinh Linh Cầu (1.0x energy)
	pikaBuffReveal  = uint32(321102) // Lộ diện / Cấm tàng hình (4s)
	pikaBuffStun    = uint32(321111) // Choáng 0.75s khi đủ 5 tầng
	pikaBuffAmpDmg  = uint32(321113) // +25% sát thương nhận (2s)
	pikaBuffAntiHl  = uint32(321114) // -50% hồi máu & khiên nhận (2s)
	pikaBuffMarkFX  = uint32(321115) // Hiệu ứng nổ ấn ký (500ms)
	pikaSkillE      = uint32(321201) // Điện Quang Hỏa Thạch (gồng 150ms, lướt 360px)
	pikaBuffEWeak   = uint32(321213) // Giảm 50% sát thương gây ra (2s)
	pikaSkillSpace  = uint32(321301) // Thập Vạn Phục Đặc (5s, 10 nhịp 0.75x)
	pikaSkillR      = uint32(321401) // Điện Cầu (2 tích trữ, xuyên 1.55x)
	pikaBuffRSlow   = uint32(321402) // Làm chậm -50% (2s)
)

var pikaMarkBuffs = []uint32{321121, 321122, 321123, 321124}
var pikaEBuffs = []uint32{321202, 321203, 321204, 321205, 321221}
var pikaSpaceBuffs = []uint32{321301, 321302, 321303, 321304}

// PikachuBehavior implements TankID 10000047 (Pikachu / PikachuActions).
type PikachuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	castEpoch     uint64
	readySlot     uint8
	rCount        int
	rNextChargeMS int64

	marks   map[uint32]int
	markExp map[uint32]int64

	dischargeActive bool
	dischargeNextMS int64
	dischargeTicks  int
}

func init() {
	RegisterTankBehavior(10000047, func() ActorBehavior {
		return &PikachuBehavior{}
	})
}

func (p *PikachuBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.castEpoch++
	p.readySlot = 0
	p.rCount = 2
	p.rNextChargeMS = 0
	p.marks = make(map[uint32]int)
	p.markExp = make(map[uint32]int64)
	p.dischargeActive = false
	p.dischargeTicks = 0
}

func (p *PikachuBehavior) applyMarkLocked(targetID uint32, count int, now int64) []BuffEvent {
	if targetID == 0 {
		return nil
	}
	var out []BuffEvent
	for i := 0; i < count; i++ {
		stage := 0
		if exp, ok := p.markExp[targetID]; ok && now < exp {
			stage = p.marks[targetID]
		}
		for _, bid := range pikaMarkBuffs {
			out = append(out, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Remove: true})
		}
		if stage < 4 {
			p.marks[targetID] = stage + 1
			p.markExp[targetID] = now + 4000
			bid := pikaMarkBuffs[stage]
			out = append(out, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 4000})
		} else {
			p.marks[targetID] = 0
			p.markExp[targetID] = 0
			out = append(out,
				BuffEvent{TargetID: targetID, TemplateID: pikaBuffStun, InstID: pikaBuffStun, Stacks: 1, DurationMS: 750},
				BuffEvent{TargetID: targetID, TemplateID: pikaBuffAmpDmg, InstID: pikaBuffAmpDmg, Stacks: 1, DurationMS: 2000},
				BuffEvent{TargetID: targetID, TemplateID: pikaBuffAntiHl, InstID: pikaBuffAntiHl, Stacks: 1, DurationMS: 2000},
				BuffEvent{TargetID: targetID, TemplateID: pikaBuffMarkFX, InstID: pikaBuffMarkFX, Stacks: 1, DurationMS: 500},
			)
		}
		out = append(out, BuffEvent{TargetID: targetID, TemplateID: pikaBuffReveal, InstID: pikaBuffReveal, Stacks: 1, DurationMS: 4000})
	}
	return out
}

func (p *PikachuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.readySlot != 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   pikaBasicNormal,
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
		return p.useSkillE(ctx, destX, destY)
	case 2:
		return p.useSkillSpace(ctx, now)
	case 10:
		return p.useSkillR(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (p *PikachuBehavior) useSkillE(ctx *ActorContext, destX, destY int16) ActionResult {
	p.readySlot = 1
	epoch := p.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: pikaSkillE, CooldownMS: 8000}},
		Skills: []SkillEvent{{
			Template: pikaSkillE,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 150,
			Run: func() ActionResult {
				p.mu.Lock()
				if p.castEpoch != epoch || p.readySlot != 1 {
					p.mu.Unlock()
					return ActionResult{}
				}
				p.readySlot = 0
				p.mu.Unlock()

				dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
				var buffs []BuffEvent
				for _, bid := range pikaEBuffs {
					dur := uint32(4000)
					if bid == 321203 {
						dur = 2500
					} else if bid == 321221 {
						dur = 600
					}
					buffs = append(buffs, BuffEvent{
						TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur,
					})
				}
				return ActionResult{
					Moves: []MoveEvent{{
						DestX: dx, DestY: dy, Speed: 720, MoveType: 3,
					}},
					Skills: []SkillEvent{{
						Template: pikaSkillE,
						StartX:   ctx.PosX,
						StartY:   ctx.PosY,
						DestX:    dx,
						DestY:    dy,
					}},
					Buffs: buffs,
					AreaHits: []AreaHitEvent{{
						Shape:      "rect",
						Template:   pikaSkillE,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      dx,
						DestY:      dy,
						Radius:     360,
						HalfWidth:  73,
						School:     "energy",
						DamageMult: 1.85,
						OnHitBuffs: []uint32{pikaBuffEWeak},
					}},
				}
			},
		}},
	}
}

func (p *PikachuBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	p.dischargeActive = true
	p.dischargeNextMS = now + 500
	p.dischargeTicks = 0

	var buffs []BuffEvent
	for _, bid := range pikaSpaceBuffs {
		buffs = append(buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 5000,
		})
	}
	return ActionResult{
		BypassMPCost:    true,
		Cooldowns:       []CooldownEvent{{SlotNo: 2, SkillID: pikaSkillSpace, CooldownMS: 25000}},
		DamageReducePct: 0.5,
		DamageReduceMS:  5000,
		Skills: []SkillEvent{{
			Template: pikaSkillSpace,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Buffs: buffs,
	}
}

func (p *PikachuBehavior) useSkillR(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	if p.rCount <= 0 {
		return ActionResult{}
	}
	p.rCount--
	if p.rNextChargeMS == 0 {
		p.rNextChargeMS = now + 6000
	}
	p.readySlot = 10
	epoch := p.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: pikaSkillR, CooldownMS: 1000}},
		Skills: []SkillEvent{{
			Template: pikaSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 150,
			Run: func() ActionResult {
				p.mu.Lock()
				if p.castEpoch != epoch || p.readySlot != 10 {
					p.mu.Unlock()
					return ActionResult{}
				}
				p.readySlot = 0
				p.mu.Unlock()

				return ActionResult{
					Fires: []FireEvent{{
						Template:   pikaSkillR,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      706,
						DamageMult: 1.55,
						School:     "energy",
						Piercing:   true,
					}},
				}
			},
		}},
	}
}

func (p *PikachuBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case pikaBasicNormal:
		return ActionResult{
			Buffs: p.applyMarkLocked(targetID, 1, now),
		}
	case pikaSkillR:
		if p.rNextChargeMS > 0 {
			p.rNextChargeMS -= 1000
			if p.rNextChargeMS <= now {
				p.rNextChargeMS = now
			}
		}
		buffs := p.applyMarkLocked(targetID, 1, now)
		buffs = append(buffs, BuffEvent{
			TargetID: targetID, TemplateID: pikaBuffRSlow, InstID: pikaBuffRSlow, Stacks: 1, DurationMS: 2000,
		})
		return ActionResult{Buffs: buffs}
	}
	return ActionResult{}
}

func (p *PikachuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.readySlot != 0 && damage > 0 {
		slot := p.readySlot
		p.readySlot = 0
		p.castEpoch++
		sid := pikaSkillE
		if slot == 10 {
			sid = pikaSkillR
		}
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sid}},
		}
	}
	return ActionResult{}
}

func (p *PikachuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if p.rNextChargeMS > 0 && nowMs >= p.rNextChargeMS {
		for p.rCount < 2 && nowMs >= p.rNextChargeMS {
			p.rCount++
			p.rNextChargeMS += 6000
		}
		if p.rCount >= 2 {
			p.rCount = 2
			p.rNextChargeMS = 0
		}
	}

	if p.dischargeActive && nowMs >= p.dischargeNextMS {
		p.dischargeTicks++
		p.dischargeNextMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   pikaSkillSpace,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     240,
			School:     "energy",
			DamageMult: 0.75,
			Lifesteal:  0.3,
		})
		if p.dischargeTicks >= 10 {
			p.dischargeActive = false
		}
	}

	return res
}
