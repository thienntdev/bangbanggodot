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

	epoch uint64
	marks map[uint32][]int64
}

func (g *GilgameshBehavior) OnSpawn(ctx *ActorContext) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.epoch++
	g.marks = make(map[uint32][]int64)
}

func (g *GilgameshBehavior) recordMarkLocked(ctx *ActorContext, targetID uint32, now int64) ActionResult {
	if g.marks == nil {
		g.marks = make(map[uint32][]int64)
	}
	cutoff := now - 2000
	prev := g.marks[targetID]
	hits := make([]int64, 0, len(prev)+1)
	for _, ts := range prev {
		if ts >= cutoff {
			hits = append(hits, ts)
		}
	}
	hits = append(hits, now)
	if len(hits) >= 7 {
		delete(g.marks, targetID)
		return ActionResult{
			Buffs: []BuffEvent{
				{Remove: true, TargetID: targetID, TemplateID: glBuffMark},
				{TargetID: targetID, TemplateID: glBuffRoot, Stacks: 1, DurationMS: 1500},
			},
			Objects: []ObjectEvent{{
				Template:        glBuffRSpeed,
				PosX:            ctx.PosX,
				PosY:            ctx.PosY,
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
			TemplateID: glBuffMark,
			Stacks:     1,
			DurationMS: 2000,
		}},
	}
}

func (g *GilgameshBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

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
				Speed:      700,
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
				Run: func() ActionResult {
					g.mu.Lock()
					defer g.mu.Unlock()
					if g.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   glSkillE,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     144,
							School:     "energy",
							DamageMult: 0.6,
							OnHitBuffs: []uint32{glBuffESlow},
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

		delayed := make([]DelayedAction, 0, 40)
		for i := 0; i < 40; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 400 + 100*i,
				Run: func() ActionResult {
					g.mu.Lock()
					defer g.mu.Unlock()
					if g.epoch != epoch {
						return ActionResult{}
					}
					offset := rand.Float64()*96 - 48
					sx := ctx.PosX + int16(math.Round(-uy*offset))
					sy := ctx.PosY + int16(math.Round(ux*offset))
					ex := sx + int16(math.Round(ux*840))
					ey := sy + int16(math.Round(uy*840))
					return ActionResult{
						Fires: []FireEvent{{
							Template:     glBulletWeap,
							StartX:       sx,
							StartY:       sy,
							DestX:        ex,
							DestY:        ey,
							Speed:        700,
							DamageMult:   0.72,
							School:       "energy",
							ThroughWalls: true,
						}},
					}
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
				{TargetID: ctx.ActorID, TemplateID: glBuffSpSpeed, Stacks: 1, DurationMS: 4300},
				{TargetID: ctx.ActorID, TemplateID: glBuffSp3, Stacks: 1, DurationMS: 4300},
				{TargetID: ctx.ActorID, TemplateID: glBuffSp4, Stacks: 1, DurationMS: 4300},
				{TargetID: ctx.ActorID, TemplateID: glBuffSpCCImm, Stacks: 1, DurationMS: 300},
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
			Shields:   []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.20}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: glSkillR, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: glBuffRShield, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: glBuffRSpeed, Stacks: 1, DurationMS: 4000},
			},
		}
	}

	return ActionResult{}
}

func (g *GilgameshBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != glBulletWeap {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.recordMarkLocked(ctx, targetID, time.Now().UnixMilli())
}
