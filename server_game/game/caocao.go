package game

import (
	"math"
	"sync"
	"time"
)

const (
	ccTankID uint32 = 10000091

	ccBasicAttack uint32 = 366100
	ccBuffPass    uint32 = 366101
	ccBuffPass2   uint32 = 366102
	ccBuffPass1   uint32 = 366103
	ccBuffPassICD uint32 = 366104

	ccSkillE    uint32 = 366201
	ccBuffESlow uint32 = 366202

	ccSkillSpace uint32 = 366301
	ccBuffSpDash uint32 = 366302
	ccSkillR     uint32 = 366401
	ccSkillAura  uint32 = 366701
	ccSkillHost  uint32 = 366501
	ccBuffRel    uint32 = 366901
)

var ccAuraBuffs = []uint32{366401, 366402, 366403, 366404}
var ccHostageTargetBuffs = []uint32{366801, 366802, 366803, 366804, 366805}
var ccHostageSelfBuffs = []uint32{366806, 366807, 366808, 366809, 366810, 366811}

func init() {
	RegisterTankBehavior(ccTankID, func() ActorBehavior {
		return &CaoCaoBehavior{}
	})
}

// CaoCaoBehavior implements Tao Thao (10000091) matching caocao_actions.py.
type CaoCaoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	passiveDmg     int32
	passiveReadyAt int64
	passiveUntilMS int64

	auraGen     uint64
	auraUntilMS int64

	readyUntilMS    int64
	dashUntilMS     int64
	hostageTargetID uint32
	hostageUntilMS  int64
}

func (c *CaoCaoBehavior) OnSpawn(ctx *ActorContext) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	c.passiveDmg = 0
	c.passiveReadyAt = 0
	c.passiveUntilMS = 0
	c.auraGen = 0
	c.auraUntilMS = 0
	c.readyUntilMS = 0
	c.dashUntilMS = 0
	c.hostageTargetID = 0
	c.hostageUntilMS = 0
}

func (c *CaoCaoBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	c.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ccBuffPass, Stacks: 1},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ccBuffPass2, Stacks: 1},
		},
	}
}

func (c *CaoCaoBehavior) IsMoveLocked(nowMS int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return (c.readyUntilMS > 0 && nowMS < c.readyUntilMS) ||
		(c.dashUntilMS > 0 && nowMS < c.dashUntilMS) ||
		(c.hostageUntilMS > 0 && nowMS < c.hostageUntilMS)
}

func (c *CaoCaoBehavior) releaseHostageLocked(actorID uint32) ActionResult {
	tid := c.hostageTargetID
	if tid == 0 && c.hostageUntilMS == 0 {
		return ActionResult{}
	}
	c.hostageTargetID = 0
	c.hostageUntilMS = 0
	var buffs []BuffEvent
	for _, bid := range ccHostageSelfBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: bid})
	}
	buffs = append(buffs, BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: ccBuffRel, Stacks: 1, DurationMS: 1000})
	if tid != 0 {
		buffs = append(buffs,
			BuffEvent{Remove: true, TargetID: tid, TemplateID: ccSkillSpace},
			BuffEvent{Remove: true, TargetID: tid, TemplateID: 366601},
		)
		for _, bid := range ccHostageTargetBuffs {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: tid, TemplateID: bid})
		}
		buffs = append(buffs, BuffEvent{TargetID: tid, CasterID: actorID, TemplateID: ccBuffRel, Stacks: 1, DurationMS: 1000})
	}
	return ActionResult{Buffs: buffs}
}

func (c *CaoCaoBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	var res ActionResult
	if c.readyUntilMS > 0 {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: ccSkillSpace})
		c.readyUntilMS = 0
		c.epoch++
	}
	if c.dashUntilMS > 0 {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: ccBuffSpDash})
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		c.dashUntilMS = 0
		c.epoch++
	}
	return res
}

func (c *CaoCaoBehavior) startAuraLocked(ctx *ActorContext, now int64) ActionResult {
	buffs := make([]BuffEvent, 0, len(ccAuraBuffs))
	for _, bid := range ccAuraBuffs {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 5000})
	}
	wasActive := c.auraUntilMS > now
	c.auraUntilMS = now + 5000
	if wasActive {
		return ActionResult{Buffs: buffs}
	}

	c.auraGen++
	gen := c.auraGen
	epoch := c.epoch

	var auraTick func() DelayedAction
	auraTick = func() DelayedAction {
		return DelayedAction{
			DelayMS: 500,
			RunEx: func(live *DelayedContext) ActionResult {
				c.mu.Lock()
				if c.epoch != epoch || c.auraGen != gen {
					c.mu.Unlock()
					return ActionResult{}
				}
				curNow := time.Now().UnixMilli()
				if curNow > c.auraUntilMS {
					c.auraUntilMS = 0
					c.mu.Unlock()
					return ActionResult{}
				}
				keepGoing := curNow < c.auraUntilMS
				c.mu.Unlock()

				cx, cy := ctx.PosX, ctx.PosY
				if live != nil {
					cx, cy = live.PosX, live.PosY
				}
				out := ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:                    "circle",
						Template:                 ccSkillAura,
						StartX:                   cx,
						StartY:                   cy,
						DestX:                    cx,
						DestY:                    cy,
						Radius:                   240,
						ExactCenter:              true,
						School:                   "physical",
						DamageMult:               0.5,
						RequireHPLossForCallback: true,
						OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
							if len(hitTargets) == 0 {
								return ActionResult{}
							}
							return ActionResult{HealSelfMaxPct: 0.02 * float64(len(hitTargets))}
						},
					}},
				}
				if keepGoing {
					out.Delayed = []DelayedAction{auraTick()}
				} else {
					c.mu.Lock()
					if c.auraGen == gen {
						c.auraUntilMS = 0
					}
					c.mu.Unlock()
				}
				return out
			},
		}
	}

	return ActionResult{Buffs: buffs, Delayed: []DelayedAction{auraTick()}}
}

func (c *CaoCaoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD ||
		(c.readyUntilMS > 0 && now < c.readyUntilMS) ||
		(c.dashUntilMS > 0 && now < c.dashUntilMS) ||
		(c.hostageUntilMS > 0 && now < c.hostageUntilMS) {
		return ActionResult{}
	}
	epoch := c.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       ccBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   ccBasicAttack,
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
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: ccSkillE, CooldownMS: 6000}},
			Fires: []FireEvent{{
				Template:         ccSkillE,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            800,
				LifeMS:           600,
				SkipDirectDamage: true,
				DamageMult:       0,
				School:           "physical",
				ThroughWalls:     true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 600,
				Run: func() ActionResult {
					c.mu.Lock()
					defer c.mu.Unlock()
					if c.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:        "circle",
							Template:     ccSkillE,
							StartX:       tx,
							StartY:       ty,
							DestX:        tx,
							DestY:        ty,
							Radius:       144,
							ExactCenter:  true,
							School:       "physical",
							DamageMult:   1.83,
							OnHitBuffs:   []uint32{ccBuffESlow},
							PushTargets:  true,
							PushDestX:    tx,
							PushDestY:    ty,
							PushMaxDist:  72,
							PushSpeed:    300,
							PushMoveType: 1,
						}},
					}
				},
			}},
		}

	case 2:
		if targetID == 0 {
			return ActionResult{}
		}
		tx, ty := destX, destY
		if len(ctx.Actors) > 0 {
			found := false
			for _, a := range ctx.Actors {
				if a.ID == targetID {
					if !a.Alive || a.Camp == ctx.Camp || a.Untargetable || a.IsStructure {
						return ActionResult{}
					}
					if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > 264 {
						return ActionResult{}
					}
					if ctx.HasBuffFrom != nil && ctx.HasBuffFrom(targetID, 366806, 0) {
						return ActionResult{}
					}
					tx, ty = a.X, a.Y
					found = true
					break
				}
			}
			if !found {
				return ActionResult{}
			}
		} else {
			tx, ty = Aimed(ctx.PosX, ctx.PosY, destX, destY, 264, false)
		}

		c.readyUntilMS = now + 10
		var buffs []BuffEvent
		buffs = append(buffs, BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: ccSkillSpace, Stacks: 1, DurationMS: 10000})

		beginHold := func(hx, hy int16) ActionResult {
			nowHold := time.Now().UnixMilli()
			c.mu.Lock()
			c.dashUntilMS = 0
			c.hostageTargetID = targetID
			c.hostageUntilMS = nowHold + 3000
			c.mu.Unlock()

			holdBuffs := []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ccBuffSpDash}}
			for _, bid := range ccHostageSelfBuffs {
				holdBuffs = append(holdBuffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
			}
			for _, bid := range ccHostageTargetBuffs {
				holdBuffs = append(holdBuffs, BuffEvent{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
			}

			holdDelayed := make([]DelayedAction, 0, 13)
			for tick := 1; tick <= 12; tick++ {
				holdDelayed = append(holdDelayed, DelayedAction{
					DelayMS: 250 * tick,
					RunEx: func(live *DelayedContext) ActionResult {
						c.mu.Lock()
						stale := c.epoch != epoch || c.hostageTargetID != targetID
						c.mu.Unlock()
						if stale {
							return ActionResult{}
						}
						if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
							c.mu.Lock()
							rel := c.releaseHostageLocked(ctx.ActorID)
							c.mu.Unlock()
							return rel
						}
						lx, ly := hx, hy
						if live != nil {
							for _, ac := range live.Actors {
								if ac.ID == targetID {
									lx, ly = ac.X, ac.Y
									break
								}
							}
						}
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:            "circle",
								Template:         ccSkillHost,
								TargetID:         targetID,
								StartX:           lx,
								StartY:           ly,
								DestX:            lx,
								DestY:            ly,
								Radius:           120,
								ExactCenter:      true,
								Periodic:         true,
								School:           "physical",
								DamageMult:       0.2,
								StripUnstoppable: true,
							}},
						}
					},
				})
			}
			holdDelayed = append(holdDelayed, DelayedAction{
				DelayMS: 3000,
				Run: func() ActionResult {
					c.mu.Lock()
					defer c.mu.Unlock()
					if c.epoch != epoch || c.hostageTargetID != targetID {
						return ActionResult{}
					}
					return c.releaseHostageLocked(ctx.ActorID)
				},
			})

			return ActionResult{
				Moves: []MoveEvent{
					{TargetID: 0, DestX: hx, DestY: hy, Speed: 0, MoveType: 5},
					{TargetID: targetID, DestX: hx, DestY: hy, Speed: 0, MoveType: 5},
				},
				Buffs:   holdBuffs,
				Delayed: holdDelayed,
			}
		}

		return ActionResult{
			Moves: []MoveEvent{{DestX: ctx.PosX, DestY: ctx.PosY, MoveType: 5}},
			Skills: []SkillEvent{{
				Template: ccSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: ccSkillSpace, CooldownMS: 30000}},
			Buffs:     buffs,
			Delayed: []DelayedAction{{
				DelayMS: 10,
				RunEx: func(live *DelayedContext) ActionResult {
					c.mu.Lock()
					if c.epoch != epoch {
						c.mu.Unlock()
						return ActionResult{}
					}
					c.readyUntilMS = 0
					if live != nil && live.Controlled {
						c.mu.Unlock()
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: ccSkillSpace}},
						}
					}
					if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
						c.mu.Unlock()
						return ActionResult{}
					}
					sx, sy := ctx.PosX, ctx.PosY
					dx, dy := tx, ty
					if live != nil {
						sx, sy = live.PosX, live.PosY
						for _, ac := range live.Actors {
							if ac.ID == targetID {
								dx, dy = ac.X, ac.Y
								break
							}
						}
					}
					lx, ly := ClearTankLanding(ctx.Walls, sx, sy, dx, dy, ctx.Bounds)
					dist := math.Hypot(float64(lx-sx), float64(ly-sy))
					dashMS := int(math.Max(20, math.Round(dist/960.0*1000.0)))
					nowDash := time.Now().UnixMilli()
					c.dashUntilMS = nowDash + int64(dashMS)
					aura := c.startAuraLocked(ctx, nowDash)
					c.mu.Unlock()

					var pollDash func(elapsed int) DelayedAction
					pollDash = func(elapsed int) DelayedAction {
						step := 20
						if elapsed+step > dashMS {
							step = dashMS - elapsed
						}
						if step < 1 {
							step = 1
						}
						return DelayedAction{
							DelayMS: step,
							RunEx: func(dLive *DelayedContext) ActionResult {
								c.mu.Lock()
								if c.epoch != epoch || c.dashUntilMS == 0 {
									c.mu.Unlock()
									return ActionResult{}
								}
								if dLive != nil && dLive.Controlled {
									c.dashUntilMS = 0
									c.mu.Unlock()
									return ActionResult{
										Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ccBuffSpDash}},
										Moves: []MoveEvent{{TargetID: 0, DestX: dLive.PosX, DestY: dLive.PosY, Speed: 0, MoveType: 5}},
									}
								}
								if dLive != nil && dLive.IsTargetAlive != nil && !dLive.IsTargetAlive(targetID) {
									c.dashUntilMS = 0
									c.mu.Unlock()
									return ActionResult{
										Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ccBuffSpDash}},
										Moves: []MoveEvent{{TargetID: 0, DestX: dLive.PosX, DestY: dLive.PosY, Speed: 0, MoveType: 5}},
									}
								}
								c.mu.Unlock()

								curX, curY := lx, ly
								tarX, tarY := dx, dy
								if dLive != nil {
									curX, curY = dLive.PosX, dLive.PosY
									for _, ac := range dLive.Actors {
										if ac.ID == targetID {
											tarX, tarY = ac.X, ac.Y
											break
										}
									}
								}
								if math.Hypot(float64(tarX-curX), float64(tarY-curY)) <= 72 || dLive == nil {
									return beginHold(curX, curY)
								}
								nextElapsed := elapsed + step
								if nextElapsed >= dashMS {
									c.mu.Lock()
									c.dashUntilMS = 0
									c.mu.Unlock()
									return ActionResult{
										Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ccBuffSpDash}},
										Moves: []MoveEvent{{TargetID: 0, DestX: curX, DestY: curY, Speed: 0, MoveType: 5}},
									}
								}
								return ActionResult{Delayed: []DelayedAction{pollDash(nextElapsed)}}
							},
						}
					}

					dashBuffs := append(aura.Buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ccBuffSpDash, Stacks: 1, DurationMS: uint32(dashMS)})
					dashDelayed := append(aura.Delayed, pollDash(0))
					return ActionResult{
						Skills: []SkillEvent{{
							Template: ccSkillSpace,
							TargetID: targetID,
							StartX:   sx,
							StartY:   sy,
							DestX:    lx,
							DestY:    ly,
						}},
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    lx,
							DestY:    ly,
							Speed:    960,
							MoveType: 3,
						}},
						Buffs:   dashBuffs,
						Delayed: dashDelayed,
					}
				},
			}},
		}

	case 3, 10:
		aura := c.startAuraLocked(ctx, now)
		return ActionResult{
			Skills: []SkillEvent{{
				Template: ccSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: ccSkillR, CooldownMS: 10000}},
			Buffs:     aura.Buffs,
			Delayed:   aura.Delayed,
		}
	}

	return ActionResult{}
}

func (c *CaoCaoBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	if ctx.Killed {
		c.epoch++
		c.auraGen++
		c.auraUntilMS = 0
		c.readyUntilMS = 0
		c.dashUntilMS = 0
		return c.releaseHostageLocked(ctx.ActorID)
	}
	if damage <= 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	var res ActionResult

	if isSkill && now < c.passiveUntilMS {
		res.HealSelfMaxPct += 0.03
	}
	maxHP := ctx.MaxHP
	if maxHP <= 0 && ctx.Config != nil {
		maxHP = ctx.Config.HP
	}
	if now >= c.passiveReadyAt && maxHP > 0 {
		c.passiveDmg += damage
		thresh := int32(math.Round(float64(maxHP) * 0.30))
		if thresh > 0 && c.passiveDmg >= thresh {
			c.passiveDmg -= thresh
			c.passiveReadyAt = now + 15000
			c.passiveUntilMS = now + 3000
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ccBuffPass1, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ccBuffPassICD, Stacks: 1, DurationMS: 15000},
			)
		}
	}
	return res
}

func (c *CaoCaoBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx.NonTankTarget {
		return ActionResult{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.hostageTargetID == victimID {
		rel := c.releaseHostageLocked(ctx.ActorID)
		aura := c.startAuraLocked(ctx, time.Now().UnixMilli())
		rel.Buffs = append(rel.Buffs, aura.Buffs...)
		rel.Delayed = append(rel.Delayed, aura.Delayed...)
		return rel
	}
	return c.startAuraLocked(ctx, time.Now().UnixMilli())
}
