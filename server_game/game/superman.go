package game

import (
	"math"
	"sync"
	"time"
)

const (
	smBasicLaser   = uint32(328100) // Nhiệt Xạ Tuyến (1.0x physical)
	smPassiveAura  = uint32(328131) // Gang Thép Chi Khu (aura buff)
	smSkillE       = uint32(328201) // Xung Kích Phi Hành
	smBuffEDash    = uint32(328212) // Buff trạng thái lướt E
	smBuffEStun    = uint32(328222) // Choáng 500ms khi trúng E
	smSkillSpace   = uint32(328301) // Lực Lượng Đầu Ném
	smBuffSpMark   = uint32(328303) // Đánh dấu nổ sau 1s
	smBuffSpFX1    = uint32(328304) // Hiệu ứng đáp đất 1
	smBuffSpStun   = uint32(328306) // Choáng 1000ms khi đáp đất
	smBuffSpFX2    = uint32(328307) // Hiệu ứng đáp đất 2
	smObjSpWarning = uint32(328311) // Vật thể cảnh báo vùng đáp
)

type smPendingLanding struct {
	x      int16
	y      int16
	landMS int64
}

// SupermanBehavior implements TankID 10000053 (Superman / SupermanActions).
type SupermanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	nearby     int
	nextAuraMS int64
	landings   []smPendingLanding
}

func init() {
	RegisterTankBehavior(10000053, func() ActorBehavior {
		return &SupermanBehavior{}
	})
}

func (s *SupermanBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nearby = 0
	s.nextAuraMS = 0
	s.landings = nil
}

func (s *SupermanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: smPassiveAura,
			InstID:     smPassiveAura,
			Stacks:     1,
		}},
	}
}

func (s *SupermanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   smBasicLaser,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-ctx.PosX), float64(ly-ctx.PosY))
		durMS := uint32(math.Round(dist * 1000.0 / 600.0))
		if durMS < 100 {
			durMS = 100
		}
		dirX, dirY := 0.0, 0.0
		if dist > 0 {
			dirX = float64(lx-ctx.PosX) / dist
			dirY = float64(ly-ctx.PosY) / dist
		}
		pushX := lx + int16(math.Round(dirX*72))
		pushY := ly + int16(math.Round(dirY*72))
		actorID := ctx.ActorID

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    smSkillE,
				CooldownMS: 6000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    600,
				MoveType: 3,
			}},
			Buffs: []BuffEvent{{
				TargetID:   actorID,
				TemplateID: smBuffEDash,
				InstID:     smBuffEDash,
				Stacks:     1,
				DurationMS: durMS,
			}},
			Skills: []SkillEvent{{
				Template: smSkillE,
				TargetID: actorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:        "rect",
				Template:     smSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        lx,
				DestY:        ly,
				Radius:       dist,
				HalfWidth:    48,
				School:       "physical",
				DamageMult:   1.32,
				OnHitBuffs:   []uint32{smBuffEStun},
				PushTargets:  true,
				PushDestX:    pushX,
				PushDestY:    pushY,
				PushSpeed:    480,
				PushMoveType: 1,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					c := hitCount
					if c > 4 {
						c = 4
					}
					var buffs []BuffEvent
					for i := 1; i <= 4; i++ {
						if i != c {
							buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, InstID: uint32(328230 + i)})
						}
					}
					buffs = append(buffs, BuffEvent{
						TargetID:   actorID,
						TemplateID: uint32(328230 + c),
						InstID:     uint32(328230 + c),
						Stacks:     1,
						DurationMS: 4000,
					})
					return ActionResult{
						DamageReducePct: 0.15 * float64(c),
						DamageReduceMS:  4000,
						Buffs:           buffs,
					}
				},
			}},
		}

	case 2:
		nearestID, _, _, _ := ctx.NearestEnemy(ctx.PosX, ctx.PosY, 240)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 528, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		s.landings = append(s.landings, smPendingLanding{
			x:      lx,
			y:      ly,
			landMS: now + 1000,
		})
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    smSkillSpace,
				CooldownMS: 20000,
			}},
			Skills: []SkillEvent{{
				Template: smSkillSpace,
				TargetID: nearestID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			Objects: []ObjectEvent{{
				Template:        smObjSpWarning,
				PosX:            lx,
				PosY:            ly,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:        "circle",
				Template:     smSkillSpace,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				TargetID:     nearestID,
				Radius:       240,
				School:       "physical",
				DamageMult:   1.05,
				OnHitBuffs:   []uint32{smBuffSpMark},
				PushTargets:  true,
				PushDestX:    lx,
				PushDestY:    ly,
				PushSpeed:    580,
				PushMoveType: 4,
			}},
		}
	}

	return ActionResult{}
}

func (s *SupermanBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if nowMs >= s.nextAuraMS {
		s.nextAuraMS = nowMs + 1000
		count := 0
		for _, act := range ctx.Actors {
			if !act.Alive || act.Camp == ctx.Camp || act.ID == ctx.ActorID {
				continue
			}
			if math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY)) <= 408 {
				count++
				if count == 5 {
					break
				}
			}
		}
		if count != s.nearby {
			if s.nearby > 0 {
				for _, base := range []uint32{328100, 328110, 328120} {
					bid := base + uint32(s.nearby)
					res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: bid})
				}
			}
			s.nearby = count
		}
		if count > 0 {
			for _, base := range []uint32{328100, 328110, 328120} {
				bid := base + uint32(count)
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 1200})
			}
		}
	}

	remaining := s.landings[:0]
	for _, l := range s.landings {
		if nowMs >= l.landMS {
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   smSkillSpace,
				StartX:     l.x,
				StartY:     l.y,
				DestX:      l.x,
				DestY:      l.y,
				Radius:     120,
				School:     "physical",
				DamageMult: 2.62,
				OnHitBuffs: []uint32{smBuffSpStun, smBuffSpFX1, smBuffSpFX2},
			})
			continue
		}
		remaining = append(remaining, l)
	}
	s.landings = remaining

	return res
}
