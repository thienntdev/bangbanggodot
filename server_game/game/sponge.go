package game

import (
	"math"
	"sync"
)

const (
	spongeBasicNormal  = uint32(319100) // Đánh thường (1.0x energy)
	spongePassiveBuff  = uint32(319101) // Nhặt Xà Phòng (nội tại)
	spongeSoapObj      = uint32(319102) // Cục xà phòng (8s)
	spongeBuffSoapRoot = uint32(319104) // Nhặt xà phòng (trói 1s)
	spongeSkillE       = uint32(319201) // Thổi Bong Bóng (nổ 96px 1.7x)
	spongeBuffEStun    = uint32(319211) // Lơ lửng bong bóng (choáng 1.5s)
	spongeSkillSpace   = uint32(319301) // Phát Bằng Lái (nổ 288px 3.8x)
	spongeBuffSpConf   = uint32(319311) // Hỗn loạn hướng di chuyển (3s)
)

// SpongeBehavior implements TankID 10000045 (Bọt Biển / SpongeActions).
type SpongeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64
}

func init() {
	RegisterTankBehavior(10000045, func() ActorBehavior {
		return &SpongeBehavior{}
	})
}

func (s *SpongeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.spawnBuffSent = false
	s.castEpoch++
}

func (s *SpongeBehavior) triggerPassive(ctx *ActorContext, epoch uint64) ActionResult {
	sx, sy := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, ctx.PosX+120, ctx.PosY, ctx.Bounds)
	dist := math.Hypot(float64(sx-ctx.PosX), float64(sy-ctx.PosY))
	spd := int16(math.Max(1, math.Round(dist)))

	return ActionResult{
		HealSelfMaxPct: 0.1,
		Fires: []FireEvent{{
			Template:   spongeSoapObj,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      sx,
			DestY:      sy,
			Speed:      spd,
			DamageMult: 0,
			School:     "energy",
		}},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				s.mu.Lock()
				cancelled := s.castEpoch != epoch
				s.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					Objects: []ObjectEvent{{
						Template:        spongeSoapObj,
						PosX:            sx,
						PosY:            sy,
						Camp:            ctx.Camp,
						OwnerID:         ctx.ActorID,
						LifeMS:          8000,
						DestroyOnExpire: true,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   spongeSoapObj,
						StartX:     sx,
						StartY:     sy,
						DestX:      sx,
						DestY:      sy,
						Radius:     36,
						OnHitBuffs: []uint32{spongeBuffSoapRoot},
					}},
				}
			},
		}},
	}
}

func (s *SpongeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	epoch := s.castEpoch
	s.mu.Unlock()

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   spongeBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      480,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, false)
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		spd := int16(math.Max(1, math.Round(dist)))
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: spongeSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:   spongeSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      spd,
				DamageMult: 0,
				School:     "energy",
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					s.mu.Lock()
					cancelled := s.castEpoch != epoch
					s.mu.Unlock()
					if cancelled {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   spongeSkillE,
							StartX:     tx,
							StartY:     ty,
							DestX:      tx,
							DestY:      ty,
							Radius:     96,
							School:     "energy",
							DamageMult: 1.7,
							OnHitBuffs: []uint32{spongeBuffEStun},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								return s.triggerPassive(ctx, epoch)
							},
						}},
					}
				},
			}},
		}

	case 2:
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: spongeSkillSpace, CooldownMS: 20000}},
			Skills: []SkillEvent{{
				Template: spongeSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   spongeSkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     288,
				School:     "energy",
				DamageMult: 3.8,
				OnHitBuffs: []uint32{spongeBuffSpConf},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return s.triggerPassive(ctx, epoch)
				},
			}},
		}
	}
	return ActionResult{}
}

func (s *SpongeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.spawnBuffSent {
		s.spawnBuffSent = true
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: ctx.ActorID, TemplateID: spongePassiveBuff, InstID: spongePassiveBuff, Stacks: 1,
			}},
		}
	}
	return ActionResult{}
}
