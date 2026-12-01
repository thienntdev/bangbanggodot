package game

import (
	"math"
	"sync"
	"time"
)

const (
	ccTankID uint32 = 10000091

	ccBasicAttack uint32 = 366100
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
	c.hostageTargetID = 0
	c.hostageUntilMS = 0
}

func (c *CaoCaoBehavior) startAuraLocked(ctx *ActorContext, now int64) ActionResult {
	buffs := make([]BuffEvent, 0, len(ccAuraBuffs))
	for _, bid := range ccAuraBuffs {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 5000})
	}
	wasActive := c.auraUntilMS > now
	c.auraUntilMS = now + 5000
	if wasActive {
		return ActionResult{Buffs: buffs}
	}

	c.auraGen++
	gen := c.auraGen
	epoch := c.epoch
	delayed := make([]DelayedAction, 0, 10)
	for i := 1; i <= 10; i++ {
		delayed = append(delayed, DelayedAction{
			DelayMS: 500 * i,
			Run: func() ActionResult {
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.epoch != epoch || c.auraGen != gen {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   ccSkillAura,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      ctx.PosX,
						DestY:      ctx.PosY,
						Radius:     240,
						School:     "physical",
						DamageMult: 0.5,
						OnAreaHit: func(hitCount int) ActionResult {
							if hitCount <= 0 {
								return ActionResult{}
							}
							return ActionResult{HealSelfMaxPct: 0.02}
						},
					}},
				}
			},
		})
	}
	return ActionResult{Buffs: buffs, Delayed: delayed}
}

func (c *CaoCaoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := c.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   ccBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      600,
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
				Template:     ccSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        600,
				DamageMult:   0,
				School:       "physical",
				ThroughWalls: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 800,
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
							School:       "physical",
							DamageMult:   1.83,
							OnHitBuffs:   []uint32{ccBuffESlow},
							PushTargets:  true,
							PushDestX:    tx,
							PushDestY:    ty,
							PushSpeed:    300,
							PushMoveType: 1,
						}},
					}
				},
			}},
		}

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 264, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-ctx.PosX), float64(ly-ctx.PosY))
		dashMS := int(math.Max(50, math.Round(dist/960.0*1000.0)))

		aura := c.startAuraLocked(ctx, now)
		buffs := append(aura.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: ccBuffSpDash, Stacks: 1, DurationMS: uint32(dashMS)})
		if targetID != 0 {
			buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: ccSkillSpace, Stacks: 1, DurationMS: 10000})
		}

		delayed := append(aura.Delayed, DelayedAction{
			DelayMS: dashMS,
			Run: func() ActionResult {
				c.mu.Lock()
				defer c.mu.Unlock()
				if c.epoch != epoch {
					return ActionResult{}
				}
				nowHold := time.Now().UnixMilli()
				c.hostageTargetID = targetID
				c.hostageUntilMS = nowHold + 3000

				holdBuffs := []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ccBuffSpDash}}
				for _, bid := range ccHostageSelfBuffs {
					holdBuffs = append(holdBuffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
				}
				if targetID != 0 {
					for _, bid := range ccHostageTargetBuffs {
						holdBuffs = append(holdBuffs, BuffEvent{TargetID: targetID, TemplateID: bid, Stacks: 1, DurationMS: 3000})
					}
				}
				holdDelayed := make([]DelayedAction, 0, 13)
				for tick := 1; tick <= 12; tick++ {
					holdDelayed = append(holdDelayed, DelayedAction{
						DelayMS: 250 * tick,
						Run: func() ActionResult {
							if targetID == 0 {
								return ActionResult{}
							}
							return ActionResult{
								AreaHits: []AreaHitEvent{{
									Shape:      "circle",
									Template:   ccSkillHost,
									TargetID:   targetID,
									StartX:     lx,
									StartY:     ly,
									DestX:      lx,
									DestY:      ly,
									Radius:     1200,
									School:     "physical",
									DamageMult: 0.2,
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
						if c.epoch != epoch {
							return ActionResult{}
						}
						c.hostageTargetID = 0
						c.hostageUntilMS = 0
						rel := []BuffEvent{{TargetID: ctx.ActorID, TemplateID: ccBuffRel, Stacks: 1, DurationMS: 1000}}
						if targetID != 0 {
							rel = append(rel, BuffEvent{TargetID: targetID, TemplateID: ccBuffRel, Stacks: 1, DurationMS: 1000})
						}
						return ActionResult{Buffs: rel}
					},
				})
				return ActionResult{
					Buffs:   holdBuffs,
					Delayed: holdDelayed,
				}
			},
		})

		return ActionResult{
			Skills: []SkillEvent{{
				Template: ccSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    lx,
				DestY:    ly,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: ccSkillSpace, CooldownMS: 30000}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    960,
				MoveType: 3,
			}},
			Buffs:   buffs,
			Delayed: delayed,
		}

	case 10:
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
	if damage <= 0 {
		return ActionResult{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult

	if isSkill && now < c.passiveUntilMS {
		res.HealSelfMaxPct += 0.03
	}
	if now >= c.passiveReadyAt && ctx.Config != nil && ctx.Config.HP > 0 {
		c.passiveDmg += damage
		thresh := int32(math.Round(float64(ctx.Config.HP) * 0.30))
		if thresh > 0 && c.passiveDmg >= thresh {
			c.passiveDmg -= thresh
			c.passiveReadyAt = now + 15000
			c.passiveUntilMS = now + 3000
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: ccBuffPass1, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: ccBuffPassICD, Stacks: 1, DurationMS: 15000},
			)
		}
	}
	return res
}

func (c *CaoCaoBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.startAuraLocked(ctx, time.Now().UnixMilli())
}
