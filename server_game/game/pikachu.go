package game

import (
	"math"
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
	pikaSkillE      = uint32(321201) // Điện Quang Hỏa Thạch (gồng 150ms, lướt 360px + contact 4s)
	pikaBuffEWeak   = uint32(321213) // Giảm 50% sát thương gây ra (2s)
	pikaSkillSpace  = uint32(321301) // Thập Vạn Phục Đặc (5s, 10 nhịp 0.75x + 1 mark)
	pikaSkillR      = uint32(321401) // Điện Cầu (2 tích trữ, xuyên, HitRadius 84, 1.55x)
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
	readyAtMS     int64
	readyDestX    int16
	readyDestY    int16
	rCount        int
	rNextChargeMS int64
	rChargeCDMS   int64

	marks   map[uint32]int
	markExp map[uint32]int64

	contactActive bool
	contactEndMS  int64
	contactHits   map[uint32]bool

	dischargeActive bool
	dischargeNextMS int64
	dischargeTicks  int
}

func init() {
	RegisterTankBehavior(10000047, func() ActorBehavior {
		return &PikachuBehavior{}
	})
}

func pikaScaleCD(baseMS int64, cdrPct float64) int64 {
	if cdrPct <= 0 {
		return baseMS
	}
	if cdrPct > 0.40 {
		cdrPct = 0.40
	}
	scaled := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if scaled < 500 {
		return 500
	}
	return scaled
}

func (p *PikachuBehavior) ensureMapsLocked() {
	if p.marks == nil {
		p.marks = make(map[uint32]int)
	}
	if p.markExp == nil {
		p.markExp = make(map[uint32]int64)
	}
	if p.contactHits == nil {
		p.contactHits = make(map[uint32]bool)
	}
}

func (p *PikachuBehavior) IsMoveLocked(nowMS int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.readySlot != 0
}

func (p *PikachuBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.castEpoch++
	p.readySlot = 0
	p.readyAtMS = 0
	p.rCount = 2
	p.rNextChargeMS = 0
	p.rChargeCDMS = pikaScaleCD(6000, ctx.CDRPct)
	p.marks = make(map[uint32]int)
	p.markExp = make(map[uint32]int64)
	p.contactActive = false
	p.contactEndMS = 0
	p.contactHits = make(map[uint32]bool)
	p.dischargeActive = false
	p.dischargeTicks = 0
}

func (p *PikachuBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	p.OnSpawn(ctx)
	return ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:       10,
			SkillID:      pikaSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        2,
			NextChargeMS: 0,
		}},
	}
}

func (p *PikachuBehavior) applyMarkLocked(targetID uint32, count int, now int64, periodic bool) ([]BuffEvent, []AreaHitEvent) {
	p.ensureMapsLocked()
	if targetID == 0 {
		return nil, nil
	}
	var out []BuffEvent
	var hits []AreaHitEvent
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
			hits = append(hits, AreaHitEvent{
				Shape:             "circle",
				Template:          pikaBuffMarkFX,
				TargetID:          targetID,
				Radius:            144,
				ExactCenter:       true,
				School:            "energy",
				NoDamage:          true,
				ExtraTrueMaxHPPct: 0.10,
				Periodic:          periodic,
			})
		}
		out = append(out, BuffEvent{TargetID: targetID, TemplateID: pikaBuffReveal, InstID: pikaBuffReveal, Stacks: 1, DurationMS: 4000})
	}
	return out, hits
}

func (p *PikachuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureMapsLocked()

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
		return p.useSkillE(ctx, destX, destY, now)
	case 2:
		return p.useSkillSpace(ctx, now)
	case 10:
		return p.useSkillR(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (p *PikachuBehavior) useSkillE(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)
	p.readySlot = 1
	p.readyAtMS = now + 150
	p.readyDestX = tx
	p.readyDestY = ty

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
	p.rChargeCDMS = pikaScaleCD(6000, ctx.CDRPct)
	if p.rNextChargeMS == 0 {
		p.rNextChargeMS = now + p.rChargeCDMS
	}
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
	p.readySlot = 10
	p.readyAtMS = now + 150
	p.readyDestX = tx
	p.readyDestY = ty

	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo:       10,
			SkillID:      pikaSkillR,
			CooldownMS:   1000,
			HasCount:     true,
			Count:        int8(p.rCount),
			NextChargeMS: uint64(p.rNextChargeMS),
		}},
		Skills: []SkillEvent{{
			Template: pikaSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
	}
}

func (p *PikachuBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureMapsLocked()

	now := time.Now().UnixMilli()
	switch template {
	case pikaBasicNormal:
		if ctx.AttackerDead {
			return ActionResult{}
		}
		buffs, hits := p.applyMarkLocked(targetID, 1, now, false)
		return ActionResult{Buffs: buffs, AreaHits: hits}

	case pikaSkillR:
		var res ActionResult
		if !ctx.AttackerDead {
			if p.rNextChargeMS > 0 {
				p.rNextChargeMS -= 1000
				if p.rNextChargeMS <= now {
					cd := p.rChargeCDMS
					if cd <= 0 {
						cd = pikaScaleCD(6000, ctx.CDRPct)
					}
					for p.rCount < 2 && p.rNextChargeMS <= now {
						p.rCount++
						p.rNextChargeMS += cd
					}
					if p.rCount >= 2 {
						p.rCount = 2
						p.rNextChargeMS = 0
					}
				}
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:       10,
					SkillID:      pikaSkillR,
					CooldownMS:   0,
					HasCount:     true,
					Count:        int8(p.rCount),
					NextChargeMS: uint64(p.rNextChargeMS),
				})
			}
			buffs, hits := p.applyMarkLocked(targetID, 1, now, false)
			res.Buffs = append(res.Buffs, buffs...)
			res.AreaHits = append(res.AreaHits, hits...)
		}
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: targetID, TemplateID: pikaBuffRSlow, InstID: pikaBuffRSlow, Stacks: 1, DurationMS: 2000,
		})
		return res
	}
	return ActionResult{}
}

func (p *PikachuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if p.readySlot != 0 && (ctx.Killed || ctx.Controlled) {
		slot := p.readySlot
		p.readySlot = 0
		p.readyAtMS = 0
		sid := pikaSkillE
		if slot == 10 {
			sid = pikaSkillR
		}
		res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sid}}
	}
	if ctx.Killed {
		p.contactActive = false
		p.dischargeActive = false
	}
	return res
}

func (p *PikachuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureMapsLocked()

	var res ActionResult
	if p.rNextChargeMS > 0 && nowMs >= p.rNextChargeMS {
		cd := p.rChargeCDMS
		if cd <= 0 {
			cd = pikaScaleCD(6000, ctx.CDRPct)
		}
		for p.rCount < 2 && nowMs >= p.rNextChargeMS {
			p.rCount++
			p.rNextChargeMS += cd
		}
		if p.rCount >= 2 {
			p.rCount = 2
			p.rNextChargeMS = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      pikaSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(p.rCount),
			NextChargeMS: uint64(p.rNextChargeMS),
		})
	}

	if p.readySlot != 0 {
		if ctx.Controlled || ctx.AttackerDead {
			slot := p.readySlot
			p.readySlot = 0
			p.readyAtMS = 0
			sid := pikaSkillE
			if slot == 10 {
				sid = pikaSkillR
			}
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sid})
		} else if nowMs >= p.readyAtMS {
			slot := p.readySlot
			tx, ty := p.readyDestX, p.readyDestY
			p.readySlot = 0
			p.readyAtMS = 0
			if slot == 10 {
				res.Fires = append(res.Fires, FireEvent{
					Template:   pikaSkillR,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      706,
					DamageMult: 1.55,
					School:     "energy",
					Piercing:   true,
					HitRadius:  84,
				})
			} else {
				dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
				for _, bid := range pikaEBuffs {
					dur := uint32(4000)
					if bid == 321203 {
						dur = 2500
					} else if bid == 321221 {
						dur = 600
					}
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur,
					})
				}
				res.Moves = append(res.Moves, MoveEvent{
					DestX: dx, DestY: dy, Speed: 720, MoveType: 3,
				})
				res.Skills = append(res.Skills, SkillEvent{
					Template: pikaSkillE,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    dx,
					DestY:    dy,
				})
				p.contactActive = true
				p.contactEndMS = nowMs + 4000
				p.contactHits = make(map[uint32]bool)
			}
		}
	}

	// E mobile contact aura (4000ms): hits each enemy within 73px once for 1.85x energy + 2 marks + 321213.
	if p.contactActive {
		if ctx.AttackerDead || nowMs >= p.contactEndMS {
			p.contactActive = false
		} else {
			for _, a := range ctx.Actors {
				if !a.Alive || a.Camp == ctx.Camp || p.contactHits[a.ID] {
					continue
				}
				if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 73 {
					p.contactHits[a.ID] = true
					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:       "circle",
						Template:    pikaSkillE,
						TargetID:    a.ID,
						StartX:      ctx.PosX,
						StartY:      ctx.PosY,
						DestX:       ctx.PosX,
						DestY:       ctx.PosY,
						Radius:      144,
						ExactCenter: true,
						School:      "energy",
						DamageMult:  1.85,
						OnHitBuffs:  []uint32{pikaBuffEWeak},
					})
					mb, mh := p.applyMarkLocked(a.ID, 2, nowMs, false)
					res.Buffs = append(res.Buffs, mb...)
					res.AreaHits = append(res.AreaHits, mh...)
				}
			}
		}
	}

	// Space (321301): 10 ticks over 5000ms (0.75x energy, 30% lifesteal, +1 mark).
	if p.dischargeActive && nowMs >= p.dischargeNextMS {
		if ctx.AttackerDead {
			p.dischargeActive = false
			return res
		}
		p.dischargeTicks++
		p.dischargeNextMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:       "circle",
			Template:    pikaSkillSpace,
			StartX:      ctx.PosX,
			StartY:      ctx.PosY,
			DestX:       ctx.PosX,
			DestY:       ctx.PosY,
			Radius:      240,
			ExactCenter: true,
			School:      "energy",
			DamageMult:  0.75,
			Lifesteal:   0.3,
			Periodic:    true,
			OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
				if len(hitTargets) == 0 {
					return ActionResult{}
				}
				p.mu.Lock()
				defer p.mu.Unlock()
				var out ActionResult
				tNow := time.Now().UnixMilli()
				for _, tid := range hitTargets {
					mb, mh := p.applyMarkLocked(tid, 1, tNow, true)
					out.Buffs = append(out.Buffs, mb...)
					out.AreaHits = append(out.AreaHits, mh...)
				}
				return out
			},
		})
		if p.dischargeTicks >= 10 {
			p.dischargeActive = false
		}
	}

	return res
}
