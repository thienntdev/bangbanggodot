package game

import (
	"math"
	"sync"
	"time"
)

const (
	qvBasicBlade    = uint32(331100) // Thanh Long Đao Khí (1.0x physical)
	qvPassiveSoul   = uint32(331101) // Thanh Long Chi Hồn
	qvSkillE1       = uint32(331201) // Phá Không Trảm (E1)
	qvBuffEDash     = uint32(331202) // Trạng thái lướt E1 (1s)
	qvBuffERoot     = uint32(331204) // Trói chân E1 (1s)
	qvBuffEUnstop   = uint32(331206) // Bá thể (2s)
	qvSkillE2       = uint32(331211) // Ngự Khí Trảm (E2) / choáng 1s
	qvBuffEBleed    = uint32(331212) // Chảy máu (900ms)
	qvSkillR        = uint32(331221) // Thanh Long Tảo Diệp Trảm (R, 1.5x, 240px)
	qvBuffRSlow     = uint32(331222) // Làm chậm R (-50%, 1.5s)
	qvBuffRDR       = uint32(331224) // Giảm 50% sát thương kỹ năng (1.5s)
	qvSkillSpace    = uint32(331301) // Thanh Long Yển Nguyệt Trảm (Space, 3.6x)
	qvBuffSpSpeed   = uint32(331304) // Tăng 60% tốc chạy (2s)
)

// QuanVuBehavior implements TankID 10000056 (Quan Vũ / QuanVuActions).
type QuanVuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	eSecondUntilMS int64
	rCount         int
	rNextChargeMS  int64
	spaceKillWinMS int64
}

func init() {
	RegisterTankBehavior(10000056, func() ActorBehavior {
		return &QuanVuBehavior{}
	})
}

func (q *QuanVuBehavior) OnSpawn(ctx *ActorContext) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.eSecondUntilMS = 0
	q.rCount = 3
	q.rNextChargeMS = 0
	q.spaceKillWinMS = 0
}

func (q *QuanVuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   qvBasicBlade,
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
		if q.eSecondUntilMS > now {
			q.eSecondUntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 216, false)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			return ActionResult{
				BypassMPCost:   true,
				BypassCooldown: false,
				Cooldowns: []CooldownEvent{{
					SlotNo:     1,
					SkillID:    qvSkillE1,
					CooldownMS: 8000,
				}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:  1,
					SkillID: qvSkillE1,
				}},
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    0,
					MoveType: 5,
				}},
				Skills: []SkillEvent{{
					Template: qvSkillE2,
					TargetID: targetID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
				}},
				AreaHits: []AreaHitEvent{{
					Shape:      "circle",
					Template:   qvSkillE2,
					StartX:     lx,
					StartY:     ly,
					DestX:      lx,
					DestY:      ly,
					Radius:     72,
					School:     "physical",
					DamageMult: 2.0,
					OnHitBuffs: []uint32{qvSkillE2, qvBuffEBleed},
				}},
			}
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		q.eSecondUntilMS = now + 3000
		return ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  1,
				SkillID: qvSkillE2,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    tx,
				DestY:    ty,
				Speed:    960,
				MoveType: 3,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: qvBuffEDash, Stacks: 1, DurationMS: 1000},
				{TargetID: ctx.ActorID, TemplateID: qvBuffEUnstop, Stacks: 1, DurationMS: 2000},
			},
			Skills: []SkillEvent{{
				Template: qvSkillE1,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "rect",
				Template:   qvSkillE1,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     dist,
				HalfWidth:  48,
				School:     "physical",
				DamageMult: 2.0,
				OnHitBuffs: []uint32{qvBuffERoot},
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 288, false)
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		dirX, dirY := 1.0, 0.0
		if dist > 0 {
			dirX = float64(tx-ctx.PosX) / dist
			dirY = float64(ty-ctx.PosY) / dist
		}
		pushX := tx + int16(math.Round(dirX*72))
		pushY := ty + int16(math.Round(dirY*72))
		q.spaceKillWinMS = now + 150

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    qvSkillSpace,
				CooldownMS: 25000,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: qvBuffSpSpeed,
				Stacks:     1,
				DurationMS: 2000,
			}},
			Skills: []SkillEvent{{
				Template: qvSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:        "circle",
				Template:     qvSkillSpace,
				StartX:       tx,
				StartY:       ty,
				DestX:        tx,
				DestY:        ty,
				Radius:       168,
				School:       "physical",
				DamageMult:   3.6,
				PushTargets:  true,
				PushDestX:    pushX,
				PushDestY:    pushY,
				PushSpeed:    480,
				PushMoveType: 3,
			}},
		}

	case 3, 10:
		if q.rCount <= 0 {
			return ActionResult{}
		}
		q.rCount--
		if q.rNextChargeMS == 0 {
			q.rNextChargeMS = now + 6000
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    qvSkillR,
				CooldownMS: 1500,
			}},
			Skills: []SkillEvent{{
				Template: qvSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   qvSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     240,
				School:     "physical",
				DamageMult: 1.5,
				OnHitBuffs: []uint32{qvBuffRSlow},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						DamageReducePct: 0.50,
						DamageReduceMS:  1500,
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: qvBuffRDR,
							Stacks:     1,
							DurationMS: 1500,
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (q *QuanVuBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixMilli()
	if now > q.spaceKillWinMS {
		return ActionResult{}
	}
	q.spaceKillWinMS = 0
	q.eSecondUntilMS = 0
	q.rCount = 3
	q.rNextChargeMS = 0
	return ActionResult{
		HealSelfMissingPct: 0.25,
		Skills: []SkillEvent{{
			Template: qvPassiveSoul,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:  1,
			SkillID: qvSkillE1,
		}},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: qvSkillE1, CooldownMS: 0},
			{SlotNo: 10, SkillID: qvSkillR, CooldownMS: 0},
			{SlotNo: 2, SkillID: qvSkillSpace, CooldownMS: 1500},
		},
	}
}

func (q *QuanVuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	q.mu.Lock()
	defer q.mu.Unlock()

	var res ActionResult
	if q.eSecondUntilMS != 0 && nowMs >= q.eSecondUntilMS {
		q.eSecondUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:  1,
			SkillID: qvSkillE1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     1,
			SkillID:    qvSkillE1,
			CooldownMS: 8000,
		})
	}

	for q.rNextChargeMS != 0 && q.rNextChargeMS <= nowMs {
		if q.rCount < 3 {
			q.rCount++
		}
		if q.rCount < 3 {
			q.rNextChargeMS += 6000
		} else {
			q.rNextChargeMS = 0
		}
	}

	return res
}
