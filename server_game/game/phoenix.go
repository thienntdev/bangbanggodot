package game

import (
	"sync"
	"time"
)

const (
	phBasicFlame   = uint32(334010) // Liệt Diễm (1.0x energy)
	phPassiveBuff  = uint32(334101) // Liệt Diễm Chước Thiêu
	phBuffBurn     = uint32(334111) // Thiêu đốt 3%/s (2s)
	phBuffBurnAS   = uint32(334112) // Giảm 30% tốc đánh (2s)
	phSkillE1      = uint32(334021) // Phượng Vũ Cửu Thiên (E1)
	phSkillE2      = uint32(334023) // Phượng Vũ Cửu Thiên (E2)
	phBuffE2Ready  = uint32(334232) // Mở khóa E2 trong 3s
	phObjTrail     = uint32(334241) // Vệt lửa (3s)
	phSkillSpace   = uint32(334031) // Niết Bàn Trọng Sinh
	phObjEgg       = uint32(334306) // Trứng Phượng Hoàng (2.5s)
	phBuffEggSlow  = uint32(334312) // Giảm 60% tốc chạy (550ms)
	phBuffEggWeak  = uint32(334313) // Giảm 50% sát thương (550ms)
	phBuffEggStun  = uint32(334332) // Choáng tái sinh (2s)
	phBuffEggDone  = uint32(334333) // Hiệu ứng tái sinh thành công
	phSkillR       = uint32(334041) // Liệt Diễm Xung Kích (2.14x energy, 192px)
	phBuffRSilence = uint32(334411) // Câm lặng (1.5s)
	phBuffRSlow    = uint32(334412) // Làm chậm -35% (1.5s)
)

var phEggSelfBuffs = []uint32{334301, 334303, 334305, 334307}

type phFireTrail struct {
	x      int16
	y      int16
	nextMS int64
	endMS  int64
}

// PhoenixBehavior implements TankID 10000059 (Phượng Hoàng Lửa / PhoenixActions).
type PhoenixBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool

	eSecondUntilMS int64
	trails         []phFireTrail

	eggActive bool
	eggNextMS int64
	eggWaves  int
	eggX      int16
	eggY      int16
}

func init() {
	RegisterTankBehavior(10000059, func() ActorBehavior {
		return &PhoenixBehavior{}
	})
}

func (p *PhoenixBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.spawnBuffSent = false
	p.eSecondUntilMS = 0
	p.trails = nil
	p.eggActive = false
}

func (p *PhoenixBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.eggActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   phBasicFlame,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		second := p.eSecondUntilMS > now
		if second {
			p.eSecondUntilMS = 0
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 432, true)
		skillID := phSkillE1
		if second {
			skillID = phSkillE2
		}
		midX := int16((int32(ctx.PosX) + int32(tx)) / 2)
		midY := int16((int32(ctx.PosY) + int32(ty)) / 2)
		p.trails = append(p.trails, phFireTrail{
			x:      midX,
			y:      midY,
			nextMS: now + 1000,
			endMS:  now + 3000,
		})

		res := ActionResult{
			BypassMPCost:    true,
			BypassCooldown:  second,
			DamageReducePct: 0.50,
			DamageReduceMS:  720,
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    tx,
				DestY:    ty,
				Speed:    600,
				MoveType: 3,
			}},
			Skills: []SkillEvent{{
				Template: skillID,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template: phObjTrail,
				PosX:     midX,
				PosY:     midY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   3000,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "rect",
				Template:   skillID,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     432,
				HalfWidth:  60,
				School:     "energy",
				DamageMult: 1.38,
				OnHitBuffs: []uint32{phBuffBurn, phBuffBurnAS},
				OnAreaHit: func(hitCount int) ActionResult {
					if second || hitCount <= 0 {
						return ActionResult{}
					}
					p.mu.Lock()
					p.eSecondUntilMS = time.Now().UnixMilli() + 3000
					p.mu.Unlock()
					return ActionResult{
						SlotSwaps: []SlotSwapEvent{{
							SlotNo:  1,
							SkillID: phSkillE2,
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: phBuffE2Ready,
							Stacks:     1,
							DurationMS: 3000,
						}},
					}
				},
			}},
		}
		if second {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:  1,
				SkillID: phSkillE1,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				Remove:     true,
				TargetID:   ctx.ActorID,
				TemplateID: phBuffE2Ready,
			})
		} else {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:     1,
				SkillID:    phSkillE1,
				CooldownMS: 6000,
			})
		}
		return res

	case 2:
		p.eggActive = true
		p.eggNextMS = now + 500
		p.eggWaves = 0
		p.eggX = ctx.PosX
		p.eggY = ctx.PosY
		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    phSkillSpace,
				CooldownMS: 25000,
			}},
			Shields: []ShieldEvent{{
				TargetID: ctx.ActorID,
				MaxHPPct: 0.50,
			}},
			Objects: []ObjectEvent{{
				Template: phObjEgg,
				PosX:     ctx.PosX,
				PosY:     ctx.PosY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   2500,
			}},
			Skills: []SkillEvent{{
				Template: phSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}
		for _, bid := range phEggSelfBuffs {
			dur := uint32(2500)
			if bid == 334301 {
				dur = 100
			} else if bid == 334307 {
				dur = 3000
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		return res

	case 3, 10:
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    phSkillR,
				CooldownMS: 8000,
			}},
			Skills: []SkillEvent{{
				Template: phSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   phSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     192,
				School:     "energy",
				DamageMult: 2.14,
				OnHitBuffs: []uint32{phBuffRSilence, phBuffRSlow, phBuffBurn, phBuffBurnAS},
			}},
		}
	}

	return ActionResult{}
}

func (p *PhoenixBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if !p.spawnBuffSent {
		p.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: phPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if p.eSecondUntilMS != 0 && nowMs >= p.eSecondUntilMS {
		p.eSecondUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:  1,
			SkillID: phSkillE1,
		})
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: phBuffE2Ready,
		})
	}

	remainingTrails := p.trails[:0]
	for i := range p.trails {
		tr := &p.trails[i]
		if nowMs >= tr.nextMS {
			tr.nextMS += 1000
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   phObjTrail,
				StartX:     tr.x,
				StartY:     tr.y,
				DestX:      tr.x,
				DestY:      tr.y,
				Radius:     72,
				School:     "energy",
				DamageMult: 0.91,
				OnHitBuffs: []uint32{phBuffBurn, phBuffBurnAS},
			})
		}
		if nowMs < tr.endMS {
			remainingTrails = append(remainingTrails, *tr)
		}
	}
	p.trails = remainingTrails

	if p.eggActive && nowMs >= p.eggNextMS {
		p.eggWaves++
		p.eggNextMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   phSkillSpace,
			StartX:     p.eggX,
			StartY:     p.eggY,
			DestX:      p.eggX,
			DestY:      p.eggY,
			Radius:     288,
			School:     "energy",
			DamageMult: 0.88,
			OnHitBuffs: []uint32{phBuffEggSlow, phBuffEggWeak, phBuffBurn, phBuffBurnAS},
		})
		if p.eggWaves >= 5 {
			p.eggActive = false
			res.HealSelfMaxPct = 1.0
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: phBuffEggDone,
				Stacks:     1,
				DurationMS: 760,
			})
			for _, bid := range phEggSelfBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					Remove:     true,
					TargetID:   ctx.ActorID,
					TemplateID: bid,
				})
			}
			res.Cooldowns = append(res.Cooldowns,
				CooldownEvent{SlotNo: 1, SkillID: phSkillE1, CooldownMS: 0},
				CooldownEvent{SlotNo: 10, SkillID: phSkillR, CooldownMS: 0},
			)
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   phSkillSpace,
				StartX:     p.eggX,
				StartY:     p.eggY,
				DestX:      p.eggX,
				DestY:      p.eggY,
				Radius:     288,
				OnHitBuffs: []uint32{phBuffEggStun},
			})
		}
	}

	return res
}
