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

// MermaidBehavior implements TankID 10000065 (Tiên Cá / MermaidActions).
type MermaidBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	rSlot         uint8

	readyActive bool
	readyGen    uint64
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
	m.rSlot = 10
	m.readyActive = false
	m.readyGen++
}

func (m *MermaidBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: mmPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		}},
	}
}

func (m *MermaidBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.readyActive {
		return ActionResult{}
	}
	m.readyActive = false
	m.readyGen++
	return ActionResult{
		SkillStops: []SkillStopEvent{{
			CasterID: ctx.ActorID,
			SkillID:  mmSkillSpace,
		}},
	}
}

func (m *MermaidBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.readyActive {
		return ActionResult{}
	}
	if destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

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
		actorID := ctx.ActorID
		camp := ctx.Camp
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
			Delayed: []DelayedAction{{
				DelayMS:     800,
				RunEvenDead: true,
				Run: func() ActionResult {
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        mmObjGeyserEnd,
							PosX:            tx,
							PosY:            ty,
							Camp:            camp,
							OwnerID:         actorID,
							LifeMS:          100,
							DestroyOnExpire: true,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:             "circle",
							Template:          mmSkillE,
							StartX:            tx,
							StartY:            ty,
							DestX:             tx,
							DestY:             ty,
							Radius:            120,
							ExactCenter:       true,
							School:            "energy",
							DamageMult:        2.16,
							MarkBuff:          mmBuffMark,
							MarkRequireCaster: true,
							MarkTrueMaxHPPct:  0.10,
							OnHitBuffs:        []uint32{mmBuffEKnock, mmBuffSlow, mmBuffMark, mmBuffDmgDown},
						}},
					}
				},
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 840, false)
		m.readyActive = true
		m.readyGen++
		gen := m.readyGen
		m.readyDestX = tx
		m.readyDestY = ty
		actorID := ctx.ActorID
		castX, castY := ctx.PosX, ctx.PosY

		fireWave := func(sx, sy int16, controlled bool) ActionResult {
			m.mu.Lock()
			if !m.readyActive || m.readyGen != gen {
				m.mu.Unlock()
				return ActionResult{}
			}
			m.readyActive = false
			m.mu.Unlock()
			if controlled {
				return ActionResult{
					SkillStops: []SkillStopEvent{{
						CasterID: actorID,
						SkillID:  mmSkillSpace,
					}},
				}
			}
			return ActionResult{
				Fires: []FireEvent{{
					Template:          mmSkillSpace,
					StartX:            sx,
					StartY:            sy,
					DestX:             tx,
					DestY:             ty,
					Speed:             336,
					DamageMult:        4.44,
					School:            "energy",
					Piercing:          true,
					ThroughWalls:      true,
					HitRadius:         120, // 120 + 36 tank radius = 156px contact (mermaid_actions.py:82)
					StructureDmgMult:  0.50,
					MarkBuff:          mmBuffMark,
					MarkRequireCaster: true,
				}},
			}
		}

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
			Delayed: []DelayedAction{{
				DelayMS: 500,
				Run: func() ActionResult {
					return fireWave(castX, castY, false)
				},
				RunEx: func(live *DelayedContext) ActionResult {
					if live != nil {
						return fireWave(live.PosX, live.PosY, live.Controlled)
					}
					return fireWave(castX, castY, false)
				},
			}},
		}

	case 3, 10:
		m.rSlot = slotNo
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    mmSkillR,
				CooldownMS: 6000,
			}},
			Fires: []FireEvent{{
				Template:         mmSkillR,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            900,
				DamageMult:       0,
				SkipDirectDamage: true,
				School:           "energy",
				ThroughWalls:     true,
				HitRadius:        48, // 48 + 36 tank radius = 84px contact (mermaid_actions.py:82)
				ExplodeOnExpire:  true,
			}},
		}
	}

	return ActionResult{}
}

func (m *MermaidBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case mmSkillSpace:
		if targetID == 0 {
			return ActionResult{}
		}
		res := ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: mmBuffSpKnock, Stacks: 1, DurationMS: 1500},
			},
		}
		if !ctx.ShieldBlocked {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: targetID, TemplateID: mmBuffSlow, Stacks: 1, DurationMS: 5000},
				BuffEvent{TargetID: targetID, TemplateID: mmBuffMark, Stacks: 1, DurationMS: 5000},
				BuffEvent{TargetID: targetID, TemplateID: mmBuffDmgDown, Stacks: 1, DurationMS: 5000},
			)
		}
		if ctx.TargetHasPassiveMark && !ctx.ShieldBlocked {
			res.AreaHits = []AreaHitEvent{{
				Shape:          "circle",
				Template:       mmSkillSpace,
				TargetID:       targetID,
				StartX:         ctx.TargetX,
				StartY:         ctx.TargetY,
				DestX:          ctx.TargetX,
				DestY:          ctx.TargetY,
				Radius:         1,
				School:         "true",
				TargetMaxHPPct: 0.10,
			}}
		}
		return res

	case mmSkillR:
		hx, hy := ctx.HitX, ctx.HitY
		if hx == 0 && hy == 0 {
			hx, hy = ctx.TargetX, ctx.TargetY
		}
		shieldAmt := int32(384)
		if ctx.EnergyAttack > 0 {
			shieldAmt = int32(1.5 * ctx.EnergyAttack)
		} else if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			shieldAmt = int32(1.5 * ctx.Config.Combat.EnergyAtk)
		}
		m.mu.Lock()
		rSlot := m.rSlot
		if rSlot == 0 {
			rSlot = 10
		}
		m.mu.Unlock()
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:             "circle",
				Template:          mmSkillR,
				StartX:            hx,
				StartY:            hy,
				DestX:             hx,
				DestY:             hy,
				Radius:            120,
				ExactCenter:       true,
				School:            "energy",
				DamageMult:        2.05,
				MarkBuff:          mmBuffMark,
				MarkRequireCaster: true,
				MarkTrueMaxHPPct:  0.10,
				OnHitBuffs:        []uint32{mmBuffSlow, mmBuffMark, mmBuffDmgDown},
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
						CooldownPcts: []CooldownPctEvent{{
							SlotNo:   rSlot,
							SkillID:  mmSkillR,
							ReduceMS: 3000,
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
	if m.readyActive && ctx.Controlled {
		m.readyActive = false
		m.readyGen++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{
			CasterID: ctx.ActorID,
			SkillID:  mmSkillSpace,
		})
	}
	return res
}

var _ = time.Now
