package game

import (
	"math"
	"sync"
	"time"
)

const (
	qvBasicBlade  = uint32(331100) // Thanh Long Đao Khí (1.0x physical)
	qvPassiveSoul = uint32(331101) // Thanh Long Chi Hồn
	qvSkillE1     = uint32(331201) // Phá Không Trảm (E1)
	qvSkillEHit   = uint32(331203) // Phá Không Trảm (E1 slash visual)
	qvBuffEDash   = uint32(331202) // Trạng thái lướt E1 (1s)
	qvBuffERoot   = uint32(331204) // Trói chân E1 (1s)
	qvBuffEUnstop = uint32(331206) // Bá thể (2s)
	qvSkillE2     = uint32(331211) // Ngự Khí Trảm (E2) / choáng 1s
	qvBuffEBleed  = uint32(331212) // Chảy máu (900ms, 300ms/tick x 0.5x physical)
	qvSkillR      = uint32(331221) // Thanh Long Tảo Diệp Trảm (R, 1.5x, 240px)
	qvBuffRSlow   = uint32(331222) // Làm chậm R (-50%, 1.5s)
	qvBuffRDR     = uint32(331224) // Giảm 50% sát thương kỹ năng (1.5s)
	qvSkillSpace  = uint32(331301) // Thanh Long Yển Nguyệt Trảm (Space, execute <=30% HP or 3.6x)
	qvBuffSpSpeed = uint32(331304) // Tăng 60% tốc chạy (2s)
)

type qvDashState struct {
	actorID uint32
	camp    uint8
	gen     uint64
	dashEp  uint64
	startX  int16
	startY  int16
	destX   int16
	destY   int16
	prevX   int16
	prevY   int16
	startAt int64
	prevAt  int64
	endAt   int64
	walls   []WallRect
	bounds  ArenaBounds
}

// QuanVuBehavior implements TankID 10000056 (Quan Vũ / QuanVuActions).
type QuanVuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	eSecondUntilMS int64
	eCoolEndMS     int64
	rCount         int
	rNextChargeMS  int64
	spaceKillWinMS int64
	lifeGen        uint64
	dashEpoch      uint64
	dash           *qvDashState
}

func init() {
	RegisterTankBehavior(10000056, func() ActorBehavior {
		return &QuanVuBehavior{}
	})
}

func (q *QuanVuBehavior) OnSpawn(ctx *ActorContext) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.lifeGen++
	q.dashEpoch++
	q.dash = nil
	q.eSecondUntilMS = 0
	q.eCoolEndMS = 0
	q.rCount = 3
	q.rNextChargeMS = 0
	q.spaceKillWinMS = 0
}

func (q *QuanVuBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          qvSkillE1,
			PreserveCooldown: true,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: qvPassiveSoul, InstID: qvPassiveSoul, Stacks: 1,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:     10,
			SkillID:    qvSkillR,
			HasCount:   true,
			Count:      3,
			CooldownMS: 0,
		}},
	}
}

func (q *QuanVuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	if q.eSecondUntilMS > 0 {
		remCD := uint32(5000)
		if q.eCoolEndMS > now {
			remCD = uint32(q.eCoolEndMS - now)
		}
		if remCD < 500 {
			remCD = 500
		}
		res.SlotSwaps = []SlotSwapEvent{{
			SlotNo:             1,
			SkillID:            qvSkillE1,
			CooldownMS:         remCD,
			PreserveCooldown:   true,
			KeepServerCooldown: true,
		}}
	}

	q.lifeGen++
	q.dashEpoch++
	q.dash = nil
	q.eSecondUntilMS = 0
	q.eCoolEndMS = 0
	q.spaceKillWinMS = 0
	return res
}

func quanVuFindActor(ctx *ActorContext, id uint32) (ActorPosSnapshot, bool) {
	if ctx == nil || id == 0 {
		return ActorPosSnapshot{}, false
	}
	for _, a := range ctx.Actors {
		if a.ID == id {
			return a, true
		}
	}
	return ActorPosSnapshot{}, false
}

func quanVuTargetLowHP(ctx *ActorContext, targetID uint32) bool {
	a, ok := quanVuFindActor(ctx, targetID)
	return ok && a.Alive && a.MaxHP > 0 && a.HP*2 < a.MaxHP
}

func (q *QuanVuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixMilli()
	e2Active := slotNo == 1 && q.eSecondUntilMS > now
	if ctx.SlotOnCD && !e2Active {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:       qvBasicBlade,
				StartX:         ctx.PosX,
				StartY:         ctx.PosY,
				DestX:          tx,
				DestY:          ty,
				Speed:          560,
				DamageMult:     1.0,
				School:         "physical",
				Basic:          true,
				LowHPThreshold: 0.50,
				LowHPBonusMult: 1.25,
			}},
		}

	case 1:
		if q.eSecondUntilMS > now {
			aimX, aimY := destX, destY
			if len(ctx.Actors) > 0 {
				a, ok := quanVuFindActor(ctx, targetID)
				if !ok || !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
					return ActionResult{}
				}
				if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > 216 {
					return ActionResult{}
				}
				aimX, aimY = a.X, a.Y
			}
			// Cancel an unfinished E1 dash if E2 interrupts it (quanvu_actions.py:152).
			q.dashEpoch++
			q.dash = nil
			q.eSecondUntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 216, false)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

			remCD := uint32(8000)
			if q.eCoolEndMS > now && q.eCoolEndMS-now < 7900 {
				remCD = uint32(q.eCoolEndMS - now)
				if remCD < 500 {
					remCD = 500
				}
			}
			q.eCoolEndMS = 0

			gen := q.lifeGen
			bleedHits := make([]DelayedAction, 0, 3)
			for i := 1; i <= 3; i++ {
				bleedHits = append(bleedHits, DelayedAction{
					DelayMS: i * 300,
					Run: func() ActionResult {
						q.mu.Lock()
						dead := q.lifeGen != gen
						q.mu.Unlock()
						if dead {
							return ActionResult{}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:                   "circle",
								Template:                qvBuffEBleed,
								TargetID:                targetID,
								StartX:                  lx,
								StartY:                  ly,
								DestX:                   lx,
								DestY:                   ly,
								Radius:                  96,
								School:                  "physical",
								Periodic:                true,
								DamageMult:              0.5,
								LowHPThreshold:          0.50,
								LowHPBonusMult:          1.25,
								RequireTargetBuff:       qvBuffEBleed,
								RequireTargetBuffCaster: ctx.ActorID,
							}},
						}
					},
					RunEx: func(live *DelayedContext) ActionResult {
						q.mu.Lock()
						dead := q.lifeGen != gen
						q.mu.Unlock()
						if dead {
							return ActionResult{}
						}
						tx, ty := lx, ly
						if live != nil {
							if live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
								return ActionResult{}
							}
							found := false
							for _, a := range live.Actors {
								if a.ID == targetID {
									if !a.Alive {
										return ActionResult{}
									}
									tx, ty = a.X, a.Y
									found = true
									break
								}
							}
							if !found {
								for _, n := range live.NPCs {
									if n.ID == targetID {
										if !n.Alive {
											return ActionResult{}
										}
										tx, ty = n.X, n.Y
										break
									}
								}
							}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:                   "circle",
								Template:                qvBuffEBleed,
								TargetID:                targetID,
								StartX:                  tx,
								StartY:                  ty,
								DestX:                   tx,
								DestY:                   ty,
								Radius:                  96,
								School:                  "physical",
								Periodic:                true,
								DamageMult:              0.5,
								LowHPThreshold:          0.50,
								LowHPBonusMult:          1.25,
								RequireTargetBuff:       qvBuffEBleed,
								RequireTargetBuffCaster: ctx.ActorID,
							}},
						}
					},
				})
			}

			return ActionResult{
				BypassMPCost:   true,
				BypassCooldown: true,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:             1,
					SkillID:            qvSkillE1,
					CooldownMS:         remCD,
					PreserveCooldown:   true,
					KeepServerCooldown: true,
				}},
				Buffs: []BuffEvent{{
					Remove:     true,
					TargetID:   ctx.ActorID,
					TemplateID: qvBuffEDash,
					InstID:     qvBuffEDash,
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
					Shape:          "circle",
					Template:       qvSkillE2,
					TargetID:       targetID,
					StartX:         lx,
					StartY:         ly,
					DestX:          lx,
					DestY:          ly,
					Radius:         72,
					School:         "physical",
					DamageMult:     1.5, // 1.5x instant + 3 bleed ticks x 0.5x (LowHPBonusMult applies +25% once)
					LowHPThreshold: 0.50,
					LowHPBonusMult: 1.25,
					OnHitBuffs:     []uint32{qvSkillE2, qvBuffEBleed},
				}},
				Delayed: bleedHits,
			}
		}

		// E1 (331201): 480px wall-crossing dash; steps every 20ms against live tank/NPC positions
		// and stops + hits + roots (331204) ONLY on the first struck target (quanvu_actions.py:167-186).
		// Emit ServerOnly CooldownEvent so BattleState tracks E1's CDR-scaled CD (and R hit reduction)
		// while Msg 1572 is suppressed so it never overwrites Msg 1579 E2 swap on client.
		if q.eCoolEndMS > now || (destX == ctx.PosX && destY == ctx.PosY) {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		tx, ty = ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		scaledSpeed := GetGamePace().ScaleDashSpeed(960)
		if scaledSpeed <= 0 {
			scaledSpeed = 960
		}
		durMS := int64(math.Round(dist * 1000.0 / float64(scaledSpeed)))
		if durMS < 1 {
			durMS = 1
		}
		q.eSecondUntilMS = now + 3000
		effCD := uint32(8000)
		if ctx.CDRPct > 0 {
			scaled := uint32(float64(effCD) * (1.0 - ctx.CDRPct))
			if scaled < 500 {
				scaled = 500
			}
			effCD = scaled
		}
		q.eCoolEndMS = now + int64(effCD)
		q.dashEpoch++
		d := &qvDashState{
			actorID: ctx.ActorID,
			camp:    ctx.Camp,
			gen:     q.lifeGen,
			dashEp:  q.dashEpoch,
			startX:  ctx.PosX,
			startY:  ctx.PosY,
			destX:   tx,
			destY:   ty,
			prevX:   ctx.PosX,
			prevY:   ctx.PosY,
			startAt: now,
			prevAt:  now,
			endAt:   now + durMS,
			walls:   ctx.Walls,
			bounds:  ctx.Bounds,
		}
		q.dash = d
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    qvSkillE1,
				CooldownMS: 8000,
				ServerOnly: true,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             1,
				SkillID:            qvSkillE2,
				KeepServerCooldown: true,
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
			Delayed: []DelayedAction{q.newDashStepAction(d, now)},
		}

	case 2:
		aimX, aimY := destX, destY
		if len(ctx.Actors) > 0 {
			a, ok := quanVuFindActor(ctx, targetID)
			if !ok {
				for _, n := range ctx.NPCs {
					if n.ID == targetID {
						a, ok = n, true
						break
					}
				}
			}
			if !ok || !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
				return ActionResult{}
			}
			if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > 288 {
				return ActionResult{}
			}
			aimX, aimY = a.X, a.Y
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 288, false)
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
				Shape:           "circle",
				Template:        qvSkillSpace,
				StartX:          tx,
				StartY:          ty,
				DestX:           tx,
				DestY:           ty,
				Radius:          168,
				School:          "physical",
				DamageMult:      3.6, // LowHPThreshold/LowHPBonusMult in AreaHitEvent applies +25% once
				LowHPThreshold:  0.50,
				LowHPBonusMult:  1.25,
				ExecuteMaxHPPct: 0.30,
				ExecuteTargetID: targetID, // Text: only primary target <=30% HP is executed; nearby enemies take 360% + knockback
				PushTargets:     true,
				PushDestX:       pushX,
				PushDestY:       pushY,
				PushSpeed:       480,
				PushMoveType:    3,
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
				SlotNo:       10,
				SkillID:      qvSkillR,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(q.rCount),
				NextChargeMS: uint64(q.rNextChargeMS),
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
				Shape:          "circle",
				Template:       qvSkillR,
				StartX:         ctx.PosX,
				StartY:         ctx.PosY,
				DestX:          ctx.PosX,
				DestY:          ctx.PosY,
				Radius:         240,
				School:         "physical",
				DamageMult:     1.5,
				LowHPThreshold: 0.50,
				LowHPBonusMult: 1.25,
				OnHitBuffs:     []uint32{qvBuffRSlow},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					q.mu.Lock()
					if q.eCoolEndMS > 0 {
						q.eCoolEndMS -= 800
					}
					q.mu.Unlock()
					return ActionResult{
						DamageReducePct: 0.50,
						DamageReduceMS:  1500,
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: qvBuffRDR,
							Stacks:     1,
							DurationMS: 1500,
						}},
						CooldownPcts: []CooldownPctEvent{{
							SlotNo:         1,
							SkillID:        qvSkillE1,
							TotalReducePct: 0.10, // In-game text: "giảm 10% hồi chiêu 【E】" on effective total CD
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (q *QuanVuBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx != nil && ctx.IsBorrowed {
		return ActionResult{}
	}
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixMilli()
	if now > q.spaceKillWinMS {
		return ActionResult{}
	}
	q.spaceKillWinMS = 0
	q.eSecondUntilMS = 0
	q.eCoolEndMS = 0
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
			SlotNo:     1,
			SkillID:    qvSkillE1,
			CooldownMS: 0,
		}},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: qvSkillE1, CooldownMS: 0},
			{SlotNo: 10, SkillID: qvSkillR, CooldownMS: 0, HasCount: true, Count: 3, NextChargeMS: 0},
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
		rem := uint32(5000)
		if q.eCoolEndMS > nowMs {
			rem = uint32(q.eCoolEndMS - nowMs)
		}
		if rem < 500 {
			rem = 500
		}
		q.eCoolEndMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:             1,
			SkillID:            qvSkillE1,
			CooldownMS:         rem,
			PreserveCooldown:   true,
			KeepServerCooldown: true,
		})
	}
	if ctx != nil && ctx.IsBorrowed {
		return res
	}

	recharged := false
	for q.rNextChargeMS != 0 && q.rNextChargeMS <= nowMs {
		if q.rCount < 3 {
			q.rCount++
			recharged = true
		}
		if q.rCount < 3 {
			q.rNextChargeMS += 6000
		} else {
			q.rNextChargeMS = 0
		}
	}
	if recharged {
		var nextCharge uint64
		if q.rNextChargeMS > nowMs {
			nextCharge = uint64(q.rNextChargeMS)
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      qvSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(q.rCount),
			NextChargeMS: nextCharge,
		})
	}

	return res
}

func (q *QuanVuBehavior) newDashStepAction(d *qvDashState, prevTime int64) DelayedAction {
	nextAt := prevTime + 20
	if nextAt > d.endAt {
		nextAt = d.endAt
	}
	delay := int(nextAt - prevTime)
	if delay < 1 {
		delay = 1
	}
	return DelayedAction{
		DelayMS: delay,
		Run: func() ActionResult {
			return q.runDashStep(d, nextAt, nil)
		},
		RunEx: func(live *DelayedContext) ActionResult {
			return q.runDashStep(d, time.Now().UnixMilli(), live)
		},
	}
}

func (q *QuanVuBehavior) runDashStep(d *qvDashState, stepAt int64, live *DelayedContext) ActionResult {
	q.mu.Lock()
	defer q.mu.Unlock()
	if d == nil || q.dash != d || q.lifeGen != d.gen || q.dashEpoch != d.dashEp {
		return ActionResult{}
	}

	walls := d.walls
	if live != nil && live.DashWalls != nil {
		walls = live.DashWalls
	}
	bounds := d.bounds
	if live != nil && live.Bounds.Right > live.Bounds.Left {
		bounds = live.Bounds
	}

	var curX, curY int16
	if live != nil {
		if live.Controlled {
			stopX, stopY := ClearTankLanding(walls, d.startX, d.startY, live.PosX, live.PosY, bounds)
			q.dash = nil
			q.dashEpoch++
			return ActionResult{
				Moves: []MoveEvent{{TargetID: 0, DestX: stopX, DestY: stopY, Speed: 0, MoveType: 5}},
				Buffs: []BuffEvent{{Remove: true, TargetID: d.actorID, TemplateID: qvBuffEDash, InstID: qvBuffEDash}},
			}
		}
		curX, curY = live.PosX, live.PosY
	} else {
		ratio := 1.0
		if d.endAt > d.startAt {
			ratio = float64(stepAt-d.startAt) / float64(d.endAt-d.startAt)
			if ratio > 1.0 {
				ratio = 1.0
			} else if ratio < 0 {
				ratio = 0
			}
		}
		curX = int16(math.Round(float64(d.startX) + float64(d.destX-d.startX)*ratio))
		curY = int16(math.Round(float64(d.startY) + float64(d.destY-d.startY)*ratio))
	}

	bestFrac := 2.0
	var hitID uint32
	var hitX, hitY int16
	if live != nil {
		for _, a := range live.Actors {
			if !a.Alive || a.ID == d.actorID || a.Camp == d.camp || a.Untargetable {
				continue
			}
			if hit, frac := SegmentCircleContact(float64(d.prevX), float64(d.prevY), float64(curX), float64(curY), float64(a.X), float64(a.Y), HitboxRadius); hit && frac < bestFrac {
				bestFrac = frac
				hitID = a.ID
				hitX, hitY = a.X, a.Y
			}
		}
		for _, n := range live.NPCs {
			if !n.Alive || n.Untargetable || n.Camp == d.camp || (n.Camp == 0 && n.IsStructure) {
				continue
			}
			if hit, frac := SegmentCircleContact(float64(d.prevX), float64(d.prevY), float64(curX), float64(curY), float64(n.X), float64(n.Y), HitboxRadius); hit && frac < bestFrac {
				bestFrac = frac
				hitID = n.ID
				hitX, hitY = n.X, n.Y
			}
		}
	}

	if hitID != 0 && bestFrac <= 1.0 {
		ix := int16(math.Round(float64(d.prevX) + float64(curX-d.prevX)*bestFrac))
		iy := int16(math.Round(float64(d.prevY) + float64(curY-d.prevY)*bestFrac))
		stopX, stopY := ClearTankLanding(walls, d.startX, d.startY, ix, iy, bounds)
		q.dash = nil
		q.dashEpoch++
		return ActionResult{
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    stopX,
				DestY:    stopY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{{
				Remove:     true,
				TargetID:   d.actorID,
				TemplateID: qvBuffEDash,
				InstID:     qvBuffEDash,
			}},
			Skills: []SkillEvent{{
				Template: qvSkillEHit,
				TargetID: hitID,
				StartX:   stopX,
				StartY:   stopY,
				DestX:    hitX,
				DestY:    hitY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:          "circle",
				Template:       qvSkillE1,
				TargetID:       hitID,
				StartX:         stopX,
				StartY:         stopY,
				DestX:          hitX,
				DestY:          hitY,
				Radius:         1200,
				School:         "physical",
				DamageMult:     1.5,
				LowHPThreshold: 0.50,
				LowHPBonusMult: 1.25,
				OnHitBuffs:     []uint32{qvBuffERoot},
			}},
		}
	}

	d.prevX, d.prevY = curX, curY
	d.prevAt = stepAt
	if stepAt >= d.endAt {
		q.dash = nil
		q.dashEpoch++
		landX, landY := ClearTankLanding(walls, d.startX, d.startY, curX, curY, bounds)
		out := ActionResult{
			Buffs: []BuffEvent{{
				Remove:     true,
				TargetID:   d.actorID,
				TemplateID: qvBuffEDash,
				InstID:     qvBuffEDash,
			}},
		}
		if landX != curX || landY != curY {
			out.Moves = []MoveEvent{{
				TargetID: 0,
				DestX:    landX,
				DestY:    landY,
				Speed:    0,
				MoveType: 5,
			}}
		}
		return out
	}
	return ActionResult{
		Delayed: []DelayedAction{q.newDashStepAction(d, stepAt)},
	}
}
