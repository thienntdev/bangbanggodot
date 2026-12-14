package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

const (
	glTankID uint32 = 10000088

	glBasicAttack uint32 = 362100
	glBuffPass1   uint32 = 362101
	glBuffPass2   uint32 = 362102
	glBuffMark    uint32 = 362103
	glBuffRoot    uint32 = 362107

	glSkillE    uint32 = 362201
	glBuffESlow uint32 = 362203

	glSkillSpace  uint32 = 362301
	glBulletWeap  uint32 = 362501
	glBuffSpSpeed uint32 = 362302
	glBuffSp3     uint32 = 362303
	glBuffSp4     uint32 = 362304
	glBuffSpCCImm uint32 = 362305

	glSkillR      uint32 = 362401
	glBuffRShield uint32 = 362402
	glBuffRSpeed  uint32 = 362403
)

func init() {
	RegisterTankBehavior(glTankID, func() ActorBehavior {
		return &GilgameshBehavior{}
	})
}

// GilgameshBehavior implements Gilgamesh (10000088) matching gilgamesh_actions.py.
type GilgameshBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch        uint64
	sweepEpoch   uint64
	sweepActive  bool
	sweepBeginMS int64
	marks        map[uint32][]int64
}

func (g *GilgameshBehavior) OnSpawn(ctx *ActorContext) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.epoch++
	g.sweepEpoch++
	g.sweepActive = false
	g.sweepBeginMS = 0
	g.marks = make(map[uint32][]int64)
}

func (g *GilgameshBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	g.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffPass1, Stacks: 1},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffPass2, Stacks: 1},
		},
	}
}

func (g *GilgameshBehavior) endSweepBuffs(actorID uint32) []BuffEvent {
	return []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: glBuffSpSpeed},
		{Remove: true, TargetID: actorID, TemplateID: glBuffSp3},
		{Remove: true, TargetID: actorID, TemplateID: glBuffSp4},
		{Remove: true, TargetID: actorID, TemplateID: glBuffSpCCImm},
	}
}

func (g *GilgameshBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sweepActive && nowMs >= g.sweepBeginMS && ctx != nil && ctx.Controlled {
		g.sweepActive = false
		g.sweepEpoch++
		return ActionResult{Buffs: g.endSweepBuffs(ctx.ActorID)}
	}
	return ActionResult{}
}

func (g *GilgameshBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.sweepActive || time.Now().UnixMilli() < g.sweepBeginMS {
		return ActionResult{}
	}
	g.sweepActive = false
	g.sweepEpoch++
	return ActionResult{
		Buffs: g.endSweepBuffs(ctx.ActorID),
	}
}

func (g *GilgameshBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.epoch++
	if !g.sweepActive {
		return ActionResult{}
	}
	g.sweepActive = false
	g.sweepEpoch++
	return ActionResult{
		Buffs: g.endSweepBuffs(ctx.ActorID),
	}
}

func (g *GilgameshBehavior) recordMarkLocked(ctx *ActorContext, targetID uint32, tx, ty int16, hasBuffFrom func(uint32, uint32, uint32) bool, now int64) ActionResult {
	if g.marks == nil {
		g.marks = make(map[uint32][]int64)
	}
	cutoff := now - 2000
	prev := g.marks[targetID]
	hits := make([]int64, 0, len(prev)+1)
	if hasBuffFrom == nil || hasBuffFrom(targetID, glBuffMark, ctx.ActorID) {
		for _, ts := range prev {
			if ts >= cutoff {
				hits = append(hits, ts)
			}
		}
	}
	hits = append(hits, now)
	if len(hits) >= 7 {
		delete(g.marks, targetID)
		return ActionResult{
			Buffs: []BuffEvent{
				{Remove: true, TargetID: targetID, TemplateID: glBuffMark},
				{TargetID: targetID, CasterID: ctx.ActorID, TemplateID: glBuffRoot, Stacks: 1, DurationMS: 2000},
			},
			Objects: []ObjectEvent{{
				Template:        glBuffRSpeed,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          500,
			}},
		}
	}
	g.marks[targetID] = hits
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   targetID,
			CasterID:   ctx.ActorID,
			TemplateID: glBuffMark,
			Stacks:     1,
			DurationMS: 2000,
		}},
	}
}

func (g *GilgameshBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := g.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   glBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		delayed := make([]DelayedAction, 0, 10)
		for tick := 1; tick <= 10; tick++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 300 * tick,
				RunEx: func(live *DelayedContext) ActionResult {
					g.mu.Lock()
					stale := g.epoch != epoch
					g.mu.Unlock()
					if stale {
						return ActionResult{}
					}
					var hbf func(uint32, uint32, uint32) bool
					var actors []ActorPosSnapshot
					if live != nil {
						hbf = live.HasBuffFrom
						actors = live.Actors
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:                    "circle",
							Template:                 glSkillE,
							StartX:                   px,
							StartY:                   py,
							DestX:                    px,
							DestY:                    py,
							Radius:           144,
							ExactCenter:      true,
							Periodic:         true,
							School:           "energy",
							DamageMult:       0.6,
							StructureDmgMult: 0.5,
							ConditionalBuffs: []BuffEvent{{
								TemplateID: glBuffESlow,
								Stacks:     0,
								DurationMS: 500,
							}},
							OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
								if len(hitTargets) == 0 {
									return ActionResult{}
								}
								g.mu.Lock()
								defer g.mu.Unlock()
								curNow := time.Now().UnixMilli()
								var cb ActionResult
								for _, tid := range hitTargets {
									if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(tid) {
										continue
									}
									tx, ty := px, py
									for _, ac := range actors {
										if ac.ID == tid {
											tx, ty = ac.X, ac.Y
											break
										}
									}
									r := g.recordMarkLocked(ctx, tid, tx, ty, hbf, curNow)
									cb.Buffs = append(cb.Buffs, r.Buffs...)
									cb.Objects = append(cb.Objects, r.Objects...)
								}
								return cb
							},
						}},
					}
				},
			})
		}
		return ActionResult{
			Skills: []SkillEvent{{
				Template: glSkillE,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    px,
				DestY:    py,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: glSkillE, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:        glSkillE,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          3000,
			}},
			Delayed: delayed,
		}

	case 2:
		dx := float64(destX - ctx.PosX)
		dy := float64(destY - ctx.PosY)
		dist := math.Hypot(dx, dy)
		if dist < 1 {
			dx, dy, dist = 1, 0, 1
		}
		ux, uy := dx/dist, dy/dist

		g.sweepEpoch++
		swEpoch := g.sweepEpoch
		g.sweepActive = true
		g.sweepBeginMS = now + 300

		delayed := make([]DelayedAction, 0, 40)
		for i := 0; i < 40; i++ {
			isLast := i == 39
			delayed = append(delayed, DelayedAction{
				DelayMS: 400 + 100*i,
				RunEx: func(live *DelayedContext) ActionResult {
					g.mu.Lock()
					if g.epoch != epoch || g.sweepEpoch != swEpoch || !g.sweepActive {
						g.mu.Unlock()
						return ActionResult{}
					}
					if live != nil && live.Controlled {
						g.sweepActive = false
						g.sweepEpoch++
						g.mu.Unlock()
						return ActionResult{Buffs: g.endSweepBuffs(ctx.ActorID)}
					}
					if isLast {
						g.sweepActive = false
					}
					g.mu.Unlock()

					curX, curY := ctx.PosX, ctx.PosY
					if live != nil {
						curX, curY = live.PosX, live.PosY
					}
					offset := rand.Float64()*96 - 48
					sx := curX + int16(math.Round(-uy*offset))
					sy := curY + int16(math.Round(ux*offset))
					ex := sx + int16(math.Round(ux*840))
					ey := sy + int16(math.Round(uy*840))
					out := ActionResult{
						Fires: []FireEvent{{
							Template:     glBulletWeap,
							StartX:       sx,
							StartY:       sy,
							DestX:        ex,
							DestY:        ey,
							Speed:        1200,
							DamageMult:   0.72,
							School:       "energy",
							ThroughWalls: true,
						}},
					}
					if isLast {
						out.Buffs = g.endSweepBuffs(ctx.ActorID)
					}
					return out
				},
			})
		}

		return ActionResult{
			Skills: []SkillEvent{{
				Template: glSkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: glSkillSpace, CooldownMS: 25000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffSpSpeed, Stacks: 1, DurationMS: 4300},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffSp3, Stacks: 1, DurationMS: 4300},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffSp4, Stacks: 1, DurationMS: 4300},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffSpCCImm, Stacks: 1, DurationMS: 300},
			},
			Delayed: delayed,
		}

	case 10:
		return ActionResult{
			Skills: []SkillEvent{{
				Template: glSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: glSkillR, CooldownMS: 8000}},
			Shields:   []ShieldEvent{{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffRShield, DurationMS: 4000, MaxHPPct: 0.20}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glSkillR, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffRShield, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: glBuffRSpeed, Stacks: 1, DurationMS: 4000},
			},
		}
	}

	return ActionResult{}
}

func (g *GilgameshBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != glBulletWeap || ctx.ShieldBlocked || ctx.AttackerDead || targetID == 0 {
		return ActionResult{}
	}
	if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(targetID) {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	tx, ty := ctx.HitX, ctx.HitY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.TargetX, ctx.TargetY
	}
	return g.recordMarkLocked(ctx, targetID, tx, ty, ctx.HasBuffFrom, time.Now().UnixMilli())
}
