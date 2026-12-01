package game

import (
	"sync"
	"time"
)

const (
	mmBasicWave    = uint32(340100) // Lãng Đào (1.0x energy)
	mmPassiveBuff  = uint32(340101) // Hải Dương Ý Chí
	mmBuffSlow     = uint32(340102) // Giảm 50% tốc chạy (5s)
	mmBuffMark     = uint32(340103) // Ấn Biển Cả (5s)
	mmBuffDmgDown  = uint32(340104) // Giảm 25% sát thương gây ra (5s)
	mmSkillE       = uint32(340201) // Toàn Qua Kích Lưu (2.16x energy, 120px)
	mmObjGeyserEnd = uint32(340202) // Hiệu ứng nổ xoáy nước
	mmBuffEKnock   = uint32(340212) // Hất tung E (1.5s)
	mmSkillSpace   = uint32(340301) // Hồng Đào Cự Lãng (4.44x energy, piercing)
	mmBuffSpKnock  = uint32(340302) // Hất tung Space (1.5s)
	mmSkillR       = uint32(340401) // Dương Lưu Bạo Liệt (2.05x energy, 120px)
	mmBuffRShield  = uint32(340403) // Khiên nước (1.5 * EnergyAtk, 3s)
)

type mmGeyserState struct {
	x    int16
	y    int16
	atMS int64
}

// MermaidBehavior implements TankID 10000065 (Tiên Cá / MermaidActions).
type MermaidBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	geysers       []mmGeyserState

	readyActive bool
	readyAtMS   int64
	readyDestX  int16
	readyDestY  int16
}

func init() {
	RegisterTankBehavior(10000065, func() ActorBehavior {
		return &MermaidBehavior{}
	})
}

func (m *MermaidBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.spawnBuffSent = false
	m.geysers = nil
	m.readyActive = false
}

func (m *MermaidBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.readyActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   mmBasicWave,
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
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		m.geysers = append(m.geysers, mmGeyserState{
			x:    tx,
			y:    ty,
			atMS: now + 800,
		})
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    mmSkillE,
				CooldownMS: 8000,
			}},
			Skills: []SkillEvent{{
				Template: mmSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template: mmSkillE,
				PosX:     tx,
				PosY:     ty,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   800,
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 840, false)
		m.readyActive = true
		m.readyAtMS = now + 500
		m.readyDestX = tx
		m.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    mmSkillSpace,
				CooldownMS: 25000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: mmSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    mmSkillR,
				CooldownMS: 6000,
			}},
			Fires: []FireEvent{{
				Template:   mmSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      900,
				DamageMult: 0,
				School:     "energy",
			}},
		}
	}

	return ActionResult{}
}

func (m *MermaidBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case mmSkillSpace:
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: mmBuffSpKnock, Stacks: 1, DurationMS: 1500},
				{TargetID: targetID, TemplateID: mmBuffSlow, Stacks: 1, DurationMS: 5000},
				{TargetID: targetID, TemplateID: mmBuffMark, Stacks: 1, DurationMS: 5000},
				{TargetID: targetID, TemplateID: mmBuffDmgDown, Stacks: 1, DurationMS: 5000},
			},
		}

	case mmSkillR:
		shieldAmt := int32(384)
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			shieldAmt = int32(1.5 * ctx.Config.Combat.EnergyAtk)
		}
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   mmSkillR,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     120,
				School:     "energy",
				DamageMult: 2.05,
				OnHitBuffs: []uint32{mmBuffSlow, mmBuffMark, mmBuffDmgDown},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						Shields: []ShieldEvent{{
							TargetID: ctx.ActorID,
							Amount:   shieldAmt,
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: mmBuffRShield,
							Stacks:     1,
							DurationMS: 3000,
						}},
						Cooldowns: []CooldownEvent{{
							SlotNo:     10,
							SkillID:    mmSkillR,
							CooldownMS: 3000,
						}},
					}
				},
			}},
		}
	}
	return ActionResult{}
}

func (m *MermaidBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	var res ActionResult
	if !m.spawnBuffSent {
		m.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: mmPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if m.readyActive && nowMs >= m.readyAtMS {
		m.readyActive = false
		res.Fires = append(res.Fires, FireEvent{
			Template:   mmSkillSpace,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      m.readyDestX,
			DestY:      m.readyDestY,
			Speed:      336,
			DamageMult: 4.44,
			School:     "energy",
			Piercing:   true,
		})
	}

	rem := m.geysers[:0]
	for _, g := range m.geysers {
		if nowMs >= g.atMS {
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        mmObjGeyserEnd,
				PosX:            g.x,
				PosY:            g.y,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          100,
				DestroyOnExpire: true,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   mmSkillE,
				StartX:     g.x,
				StartY:     g.y,
				DestX:      g.x,
				DestY:      g.y,
				Radius:     120,
				School:     "energy",
				DamageMult: 2.16,
				OnHitBuffs: []uint32{mmBuffEKnock, mmBuffSlow, mmBuffMark, mmBuffDmgDown},
			})
			continue
		}
		rem = append(rem, g)
	}
	m.geysers = rem

	return res
}
