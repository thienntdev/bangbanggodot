package game

import (
	"sync"
	"time"
)

const (
	giongBasicNormal  = uint32(317100) // Trúc Tử (đạn vật lý 1.5x)
	giongPassiveBuff  = uint32(317101) // Bạo Trúc (nội tại)
	giongBasicBamboo  = uint32(317102) // Phát thứ 3 Bạo Trúc (nổ 144px)
	giongBuffBlastFX  = uint32(317103) // Hiệu ứng nổ Bạo Trúc (500ms)
	giongSkillE       = uint32(317201) // Trúc Tử Trận Pháp (xuyên 2.15x)
	giongBuffEStun    = uint32(317211) // Choáng 1s
	giongSkillSpace   = uint32(317301) // Bạo Liệt Cự Trúc (homing 3.0x + nổ 168px)
	giongBuffSpBlast  = uint32(317304) // Hiệu ứng nổ Space (500ms)
	giongBuffSpMark   = uint32(317311) // Khóa mục tiêu Space (8s)
	giongSkillR       = uint32(317401) // Thánh Dũng Lực Lượng (cleanse + 3 phát cường hóa)
	giongBuffRRange   = uint32(317402) // +25% tầm đánh thường (4s)
	giongBuffRRate    = uint32(317403) // +25% tốc bắn đánh thường (4s)
)

// GiongBehavior implements TankID 10000043 (Thánh Gióng / GiongActions).
type GiongBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	shotCount     int
	enhancedCount int
	enhancedEndMS int64

	readySlot uint8
}

func init() {
	RegisterTankBehavior(10000043, func() ActorBehavior {
		return &GiongBehavior{}
	})
}

func (g *GiongBehavior) OnSpawn(ctx *ActorContext) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.spawnBuffSent = false
	g.castEpoch++
	g.shotCount = 0
	g.enhancedCount = 0
	g.enhancedEndMS = 0
	g.readySlot = 0
}

func (g *GiongBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.readySlot != 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		g.shotCount = (g.shotCount + 1) % 3
		tmpl := giongBasicNormal
		baseRange := float64(580)
		if g.shotCount == 0 {
			tmpl = giongBasicBamboo
			baseRange = 552
		}
		var removeBuffs []BuffEvent
		if g.enhancedCount > 0 && now < g.enhancedEndMS {
			baseRange *= 1.25
			g.enhancedCount--
			if g.enhancedCount == 0 {
				removeBuffs = []BuffEvent{
					{TargetID: ctx.ActorID, TemplateID: giongBuffRRange, InstID: giongBuffRRange, Remove: true},
					{TargetID: ctx.ActorID, TemplateID: giongBuffRRate, InstID: giongBuffRRate, Remove: true},
				}
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(baseRange), false)
		return ActionResult{
			BypassMPCost: true,
			Buffs:        removeBuffs,
			Fires: []FireEvent{{
				Template:   tmpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1243,
				DamageMult: 1.5,
				School:     "physical",
				Basic:      true,
			}},
		}
	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: giongSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:   giongSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      480,
				DamageMult: 2.15,
				School:     "physical",
				Piercing:   true,
			}},
		}
	case 2:
		return g.useSkillSpace(ctx, targetID, destX, destY)
	case 10:
		return g.useSkillR(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (g *GiongBehavior) useSkillSpace(ctx *ActorContext, targetID uint32, destX, destY int16) ActionResult {
	g.readySlot = 2
	epoch := g.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 960, false)

	res := ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: giongSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: giongSkillSpace,
			TargetID: targetID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				g.mu.Lock()
				if g.castEpoch != epoch || g.readySlot != 2 {
					g.mu.Unlock()
					return ActionResult{}
				}
				g.readySlot = 0
				g.mu.Unlock()

				return ActionResult{
					Fires: []FireEvent{{
						Template:   giongSkillSpace,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      320,
						DamageMult: 3.0,
						School:     "physical",
						TargetID:   targetID,
					}},
				}
			},
		}},
	}
	if targetID != 0 {
		res.Buffs = []BuffEvent{{
			TargetID: targetID, TemplateID: giongBuffSpMark, InstID: giongBuffSpMark, Stacks: 1, DurationMS: 8000,
		}}
	}
	return res
}

func (g *GiongBehavior) useSkillR(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	g.readySlot = 10
	g.enhancedCount = 3
	g.enhancedEndMS = now + 4000
	epoch := g.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 552, false)

	return ActionResult{
		BypassMPCost: true,
		CleanseCC:    true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: giongSkillR, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: giongSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: giongSkillR, InstID: giongSkillR, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: giongBuffRRange, InstID: giongBuffRRange, Stacks: 1, DurationMS: 4000},
			{TargetID: ctx.ActorID, TemplateID: giongBuffRRate, InstID: giongBuffRRate, Stacks: 1, DurationMS: 4000},
		},
		Delayed: []DelayedAction{{
			DelayMS: 50,
			Run: func() ActionResult {
				g.mu.Lock()
				if g.castEpoch != epoch || g.readySlot != 10 {
					g.mu.Unlock()
					return ActionResult{}
				}
				g.readySlot = 0
				g.mu.Unlock()

				return ActionResult{
					Fires: []FireEvent{{
						Template:   giongSkillR,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      1183,
						DamageMult: 1.5,
						School:     "physical",
						Basic:      true,
					}},
				}
			},
		}},
	}
}

func (g *GiongBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case giongBasicBamboo, giongSkillR:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: giongBuffBlastFX, InstID: giongBuffBlastFX, Stacks: 1, DurationMS: 500,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   template,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     144,
				School:     "physical",
				DamageMult: 2.5,
				Basic:      true,
			}},
		}
	case giongSkillE:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: giongBuffEStun, InstID: giongBuffEStun, Stacks: 1, DurationMS: 1000,
			}},
		}
	case giongSkillSpace:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: giongBuffSpBlast, InstID: giongBuffSpBlast, Stacks: 1, DurationMS: 500,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   giongSkillSpace,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     168,
				School:     "physical",
				DamageMult: 2.0,
				OnHitBuffs: []uint32{giongBuffSpBlast},
			}},
		}
	}
	return ActionResult{}
}

func (g *GiongBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.readySlot == 2 && damage > 0 {
		g.readySlot = 0
		g.castEpoch++
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: giongSkillSpace}},
			Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: giongSkillSpace, CooldownMS: 6000}},
		}
	}
	return ActionResult{}
}

func (g *GiongBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.spawnBuffSent {
		g.spawnBuffSent = true
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: ctx.ActorID, TemplateID: giongPassiveBuff, InstID: giongPassiveBuff, Stacks: 1,
			}},
		}
	}
	return ActionResult{}
}
