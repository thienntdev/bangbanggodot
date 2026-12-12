package game

import (
	"math"
	"sync"
	"time"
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

type spongeSoapState struct {
	objID    uint32
	x        int16
	y        int16
	nextTick int64
	endAt    int64
}

// SpongeBehavior implements TankID 10000045 (Bọt Biển / SpongeActions).
type SpongeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64
	soaps         []*spongeSoapState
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
	s.soaps = nil
}

func (s *SpongeBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.OnSpawn(ctx)
	s.mu.Lock()
	s.spawnBuffSent = true
	s.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: spongePassiveBuff, InstID: spongePassiveBuff, Stacks: 1,
		}},
	}
}

func (s *SpongeBehavior) pickSoapLanding(ctx *ActorContext) (int16, int16) {
	radii := []float64{72, 120, 168}
	for _, r := range radii {
		for idx := 0; idx < 16; idx++ {
			ang := 2.0 * math.Pi * float64(idx) / 16.0
			cx := int16(math.Round(float64(ctx.PosX) + r*math.Cos(ang)))
			cy := int16(math.Round(float64(ctx.PosY) + r*math.Sin(ang)))
			if (ctx.Bounds.Right > ctx.Bounds.Left || ctx.Bounds.Bottom > ctx.Bounds.Top) &&
				(cx < ctx.Bounds.Left || cx > ctx.Bounds.Right || cy < ctx.Bounds.Top || cy > ctx.Bounds.Bottom) {
				continue
			}
			if blocked, _ := SegmentHitsWall(ctx.Walls, float64(cx), float64(cy), float64(cx), float64(cy)); !blocked {
				return cx, cy
			}
		}
	}
	return ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, ctx.PosX+120, ctx.PosY, ctx.Bounds)
}

func (s *SpongeBehavior) triggerPassive(ctx *ActorContext, epoch uint64) ActionResult {
	sx, sy := s.pickSoapLanding(ctx)
	dist := math.Hypot(float64(sx-ctx.PosX), float64(sy-ctx.PosY))
	spd := int16(math.Max(1, math.Round(dist)))

	return ActionResult{
		HealSelfMaxPct: 0.1,
		Fires: []FireEvent{{
			Template:         spongeSoapObj,
			StartX:           ctx.PosX,
			StartY:           ctx.PosY,
			DestX:            sx,
			DestY:            sy,
			Speed:            spd,
			School:           "energy",
			IgnoreActors:     true,
			ThroughWalls:     true,
			SkipDirectDamage: true,
			OnEnd: func(endX, endY int16) ActionResult {
				s.mu.Lock()
				if s.castEpoch != epoch {
					s.mu.Unlock()
					return ActionResult{}
				}
				now := time.Now().UnixMilli()
				soap := &spongeSoapState{
					x:        endX,
					y:        endY,
					nextTick: now + 50,
					endAt:    now + 8000,
				}
				s.soaps = append(s.soaps, soap)
				s.mu.Unlock()

				return ActionResult{
					Objects: []ObjectEvent{{
						Template:        spongeSoapObj,
						PosX:            endX,
						PosY:            endY,
						Camp:            ctx.Camp,
						OwnerID:         ctx.ActorID,
						LifeMS:          8000,
						DestroyOnExpire: true,
						OnSpawned: func(objID uint32) {
							s.mu.Lock()
							soap.objID = objID
							s.mu.Unlock()
						},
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
				Template:         spongeSkillE,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            spd,
				School:           "energy",
				IgnoreActors:     true,
				ThroughWalls:     true,
				SkipDirectDamage: true,
				OnEnd: func(endX, endY int16) ActionResult {
					s.mu.Lock()
					cancelled := s.castEpoch != epoch
					s.mu.Unlock()
					if cancelled {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:                    "circle",
							Template:                 spongeSkillE,
							StartX:                   endX,
							StartY:                   endY,
							DestX:                    endX,
							DestY:                    endY,
							Radius:                   96,
							ExactCenter:              true,
							School:                   "energy",
							DamageMult:               1.7,
							OnHitBuffs:               []uint32{spongeBuffEStun},
							RequireHPLossForCallback: true,
							OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
								if hpLossCount <= 0 {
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
				Shape:                    "circle",
				Template:                 spongeSkillSpace,
				StartX:                   ctx.PosX,
				StartY:                   ctx.PosY,
				DestX:                    ctx.PosX,
				DestY:                    ctx.PosY,
				Radius:                   288,
				ExactCenter:              true,
				School:                   "energy",
				DamageMult:               3.8,
				OnHitBuffs:               []uint32{spongeBuffSpConf},
				RequireHPLossForCallback: true,
				OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
					if hpLossCount <= 0 {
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

	var res ActionResult
	if !s.spawnBuffSent {
		s.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: spongePassiveBuff, InstID: spongePassiveBuff, Stacks: 1,
		})
	}

	if len(s.soaps) > 0 {
		kept := s.soaps[:0]
		for _, soap := range s.soaps {
			if nowMs >= soap.endAt {
				continue
			}
			if nowMs < soap.nextTick {
				kept = append(kept, soap)
				continue
			}
			soap.nextTick += 50
			pickedID := uint32(0)
			pickedCamp := uint8(0)
			for _, a := range ctx.Actors {
				if !a.Alive || a.Untargetable {
					continue
				}
				if math.Hypot(float64(a.X-soap.x), float64(a.Y-soap.y)) <= 36 {
					pickedID = a.ID
					pickedCamp = a.Camp
					break
				}
			}
			if pickedID != 0 {
				if soap.objID != 0 {
					res.Objects = append(res.Objects, ObjectEvent{
						Remove:          true,
						DestroyOnExpire: true,
						ObjectID:        soap.objID,
					})
				}
				if pickedCamp == ctx.Camp {
					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:          "circle",
						Template:       spongeSoapObj,
						TargetID:       pickedID,
						StartX:         soap.x,
						StartY:         soap.y,
						DestX:          soap.x,
						DestY:          soap.y,
						Radius:         5000,
						NoDamage:       true,
						AllyHealMaxPct: 0.10,
					})
				} else {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID:   pickedID,
						TemplateID: spongeBuffSoapRoot,
						InstID:     spongeBuffSoapRoot,
						Stacks:     1,
						DurationMS: 1000,
					})
				}
			} else {
				kept = append(kept, soap)
			}
		}
		s.soaps = kept
	}

	return res
}
