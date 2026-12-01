package game

import (
	"math"
	"sync"
	"time"
)

const (
	pkBasicPumpkin  = uint32(327100) // Đầu Bí Ngô (1.0x energy)
	pkPassiveSpawn  = uint32(327102) // Tà Linh Nhập Thể (spawn buff)
	pkSkillE        = uint32(327201) // Quỷ Hỏa Bí Ngô (trap 45s)
	pkSkillSpace    = uint32(327301) // U Linh Chi Vương
	pkBuffSpaceStun = uint32(327302) // Choáng U Linh Chi Vương (1.5s)
	pkObjPortal     = uint32(327303) // Cổng U Linh (6s)
	pkSkillR        = uint32(327401) // U Linh Đại Quân
	pkBuffRLock     = uint32(327402) // Khóa R trong lúc duy trì
	pkBulletVolley  = uint32(327411) // Đạn U Linh (0.65x energy, hồi 5% missing HP)
)

// PumpkinBehavior implements TankID 10000052 (Bí Ngô Vương / PumpkinActions).
type PumpkinBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool

	eCount        int
	eNextChargeMS int64

	readyActive bool
	readyAtMS   int64
	readyDestX  int16
	readyDestY  int16

	spaceStartX int16
	spaceStartY int16

	volleyActive bool
	volleyNextMS int64
	volleyCount  int
	volleySlot   uint8
}

func init() {
	RegisterTankBehavior(10000052, func() ActorBehavior {
		return &PumpkinBehavior{}
	})
}

func (p *PumpkinBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.spawnBuffSent = false
	p.eCount = 2
	p.eNextChargeMS = 0
	p.readyActive = false
	p.readyAtMS = 0
	p.volleyActive = false
	p.volleyNextMS = 0
	p.volleyCount = 0
}

func (p *PumpkinBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.readyActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   pkBasicPumpkin,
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
		if p.eCount <= 0 {
			return ActionResult{}
		}
		p.eCount--
		if p.eNextChargeMS == 0 {
			p.eNextChargeMS = now + 8000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    pkSkillE,
				CooldownMS: 4000,
			}},
			Skills: []SkillEvent{{
				Template: pkSkillE,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template:        pkSkillE,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          45000,
				DestroyOnExpire: true,
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 960, true)
		p.readyActive = true
		p.readyAtMS = now + 500
		p.readyDestX = tx
		p.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    pkSkillSpace,
				CooldownMS: 30000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: pkSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}

	case 3, 10:
		if p.volleyActive {
			return ActionResult{}
		}
		p.volleyActive = true
		p.volleyNextMS = now + 500
		p.volleyCount = 0
		p.volleySlot = slotNo
		return ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: pkSkillR, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: pkBuffRLock, Stacks: 1, DurationMS: 5000},
			},
			Skills: []SkillEvent{{
				Template: pkSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}
	}

	return ActionResult{}
}

func (p *PumpkinBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case pkSkillSpace:
		p.mu.Lock()
		sx, sy := p.spaceStartX, p.spaceStartY
		p.mu.Unlock()
		dist := math.Hypot(float64(ctx.TargetX-sx), float64(ctx.TargetY-sy))
		if dist > 960 {
			dist = 960
		}
		mult := 1.11 + 6.66*(dist/960.0)
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   pkSkillSpace,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     192,
				School:     "energy",
				DamageMult: mult,
				OnHitBuffs: []uint32{pkBuffSpaceStun},
			}},
			Objects: []ObjectEvent{{
				Template: pkObjPortal,
				PosX:     ctx.TargetX,
				PosY:     ctx.TargetY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   6000,
			}},
		}

	case pkBulletVolley:
		return ActionResult{
			HealSelfMissingPct: 0.05,
		}
	}
	return ActionResult{}
}

func (p *PumpkinBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if ctx.Config != nil && ctx.Config.HP <= 0 && p.volleyActive {
		p.volleyActive = false
		return ActionResult{
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, TemplateID: pkSkillR},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: pkBuffRLock},
			},
			Cooldowns: []CooldownEvent{{
				SlotNo:     p.volleySlot,
				SkillID:    pkSkillR,
				CooldownMS: 10000,
			}},
		}
	}
	return ActionResult{}
}

func (p *PumpkinBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if !p.spawnBuffSent {
		p.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: pkPassiveSpawn,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	for p.eNextChargeMS != 0 && p.eNextChargeMS <= nowMs {
		if p.eCount < 2 {
			p.eCount++
		}
		if p.eCount < 2 {
			p.eNextChargeMS += 8000
		} else {
			p.eNextChargeMS = 0
		}
	}

	if p.readyActive && nowMs >= p.readyAtMS {
		p.readyActive = false
		p.spaceStartX = ctx.PosX
		p.spaceStartY = ctx.PosY
		res.Fires = append(res.Fires, FireEvent{
			Template:   pkSkillSpace,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      p.readyDestX,
			DestY:      p.readyDestY,
			Speed:      192,
			DamageMult: 0,
			School:     "energy",
			Piercing:   false,
		})
	}

	if p.volleyActive && nowMs >= p.volleyNextMS {
		p.volleyCount++
		tx, ty := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 600, false)
		res.Fires = append(res.Fires, FireEvent{
			Template:   pkBulletVolley,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      tx,
			DestY:      ty,
			Speed:      300,
			DamageMult: 0.65,
			School:     "energy",
		})
		if p.volleyCount < 10 {
			p.volleyNextMS += 500
		} else {
			p.volleyActive = false
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: pkSkillR},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: pkBuffRLock},
			)
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:     p.volleySlot,
				SkillID:    pkSkillR,
				CooldownMS: 10000,
			})
		}
	}

	return res
}
