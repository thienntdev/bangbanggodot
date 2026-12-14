package game

import (
	"math"
	"sync"
	"time"
)

const (
	giongBasicNormal = uint32(317100) // Trúc Tử (đạn vật lý 1.5x)
	giongPassiveBuff = uint32(317101) // Bạo Trúc (nội tại)
	giongBasicBamboo = uint32(317102) // Phát thứ 3 Bạo Trúc (nổ 144px, 2.5x->1.25x)
	giongBuffBlastFX = uint32(317103) // Hiệu ứng nổ Bạo Trúc (500ms)
	giongSkillE      = uint32(317201) // Trúc Tử Trận Pháp (xuyên tường, xuyên địch, 2.15x)
	giongBuffEStun   = uint32(317211) // Choáng 1s
	giongSkillSpace  = uint32(317301) // Bạo Liệt Cự Trúc (homing interceptable, 3.0x/2.0x + 20% missing HP true)
	giongBuffSpBlast = uint32(317304) // Hiệu ứng nổ Space (500ms)
	giongBuffSpMark  = uint32(317311) // Khóa mục tiêu Space (8s)
	giongSkillR      = uint32(317401) // Thánh Dũng Lực Lượng (cleanse + bắn xuyên tường + 3 phát cường hóa)
	giongBuffRRange  = uint32(317402) // +25% tầm đánh thường (4s)
	giongBuffRRate   = uint32(317403) // +25% tốc bắn đánh thường (4s)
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

	readySlot         uint8
	readyAtMS         int64
	readyDestX        int16
	readyDestY        int16
	spaceTargetID     uint32
	spaceLockedTarget uint32
}

func init() {
	RegisterTankBehavior(10000043, func() ActorBehavior {
		return &GiongBehavior{}
	})
}

func (g *GiongBehavior) IsMoveLocked(nowMS int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.readySlot == 10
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
	g.readyAtMS = 0
	g.spaceTargetID = 0
	g.spaceLockedTarget = 0
}

func (g *GiongBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	g.OnSpawn(ctx)
	g.mu.Lock()
	g.spawnBuffSent = true
	g.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: giongPassiveBuff, InstID: giongPassiveBuff, Stacks: 1, DurationMS: 0,
		}},
	}
}

func (g *GiongBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if ctx.SlotOnCD || g.readySlot != 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		g.shotCount = (g.shotCount + 1) % 3
		tmpl := giongBasicNormal
		baseRange := float64(580)
		speed := int16(1243)
		skipDirect := false
		if g.shotCount == 0 {
			tmpl = giongBasicBamboo
			baseRange = 552
			speed = 1183
			skipDirect = true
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
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(baseRange), true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       giongBasicNormal,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Buffs: removeBuffs,
			Fires: []FireEvent{{
				Template:         tmpl,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            speed,
				DamageMult:       1.5,
				School:           "physical",
				Basic:            true,
				HitRadius:        36,
				BlowOnEnd:        g.shotCount == 0,
				SkipDirectDamage: skipDirect,
			}},
		}
	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: giongSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     giongSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        480,
				DamageMult:   2.15,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
				HitRadius:    72,
			}},
		}
	case 2:
		return g.useSkillSpace(ctx, targetID, destX, destY, now)
	case 3, 10:
		return g.useSkillR(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func findGiongSpaceTarget(ctx *ActorContext, targetID uint32, maxRange float64) (int16, int16, bool) {
	for _, a := range ctx.Actors {
		if a.ID == targetID {
			if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
				return 0, 0, false
			}
			if maxRange > 0 && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > maxRange {
				return 0, 0, false
			}
			return a.X, a.Y, true
		}
	}
	for _, n := range ctx.NPCs {
		if n.ID == targetID {
			if !n.Alive || n.Camp == ctx.Camp || n.Untargetable || n.IsStructure {
				return 0, 0, false
			}
			if maxRange > 0 && math.Hypot(float64(n.X-ctx.PosX), float64(n.Y-ctx.PosY)) > maxRange {
				return 0, 0, false
			}
			return n.X, n.Y, true
		}
	}
	return 0, 0, false
}

func (g *GiongBehavior) useSkillSpace(ctx *ActorContext, targetID uint32, destX, destY int16, now int64) ActionResult {
	if targetID == 0 {
		return ActionResult{}
	}
	tx, ty := destX, destY
	if len(ctx.Actors) > 0 || len(ctx.NPCs) > 0 {
		foundX, foundY, ok := findGiongSpaceTarget(ctx, targetID, 960)
		if !ok {
			return ActionResult{}
		}
		tx, ty = foundX, foundY
	} else if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 960 {
		return ActionResult{}
	}

	g.readySlot = 2
	g.readyAtMS = now + 1000
	g.readyDestX = tx
	g.readyDestY = ty
	g.spaceTargetID = targetID
	g.spaceLockedTarget = targetID

	return ActionResult{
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
		Buffs: []BuffEvent{{
			TargetID: targetID, TemplateID: giongBuffSpMark, InstID: giongBuffSpMark, Stacks: 1, DurationMS: 8000,
		}},
	}
}

func (g *GiongBehavior) useSkillR(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 552, false)
	g.readySlot = 10
	g.readyAtMS = now + 50
	g.readyDestX = tx
	g.readyDestY = ty
	g.enhancedCount = 3
	g.enhancedEndMS = now + 4000

	return ActionResult{
		BypassMPCost: true,
		CleanseCC:    true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: giongSkillR, CooldownMS: 6000}},
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			MoveType: 5,
		}},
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
	}
}

func (g *GiongBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case giongBasicBamboo, giongSkillR:
		var res ActionResult
		if template == giongSkillR {
			res.Buffs = []BuffEvent{{
				TargetID: targetID, TemplateID: giongBuffBlastFX, InstID: giongBuffBlastFX, Stacks: 1, DurationMS: 500,
			}}
		}
		if len(ctx.Actors) == 0 && len(ctx.NPCs) == 0 {
			res.AreaHits = []AreaHitEvent{{
				Shape:       "circle",
				Template:    template,
				TargetID:    targetID,
				StartX:      ctx.TargetX,
				StartY:      ctx.TargetY,
				DestX:       ctx.TargetX,
				DestY:       ctx.TargetY,
				Radius:      144,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  2.5,
				Basic:       true,
			}}
			return res
		}
		matchedTarget := false
		appendBambooHit := func(id uint32, d float64) {
			if d > 144 {
				return
			}
			if id == targetID {
				matchedTarget = true
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    template,
				TargetID:    id,
				StartX:      ctx.TargetX,
				StartY:      ctx.TargetY,
				DestX:       ctx.TargetX,
				DestY:       ctx.TargetY,
				Radius:      144,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  2.5 - 1.25*d/144.0,
				Basic:       true,
			})
		}
		for _, a := range ctx.Actors {
			if !a.Alive || a.Camp == ctx.Camp {
				continue
			}
			appendBambooHit(a.ID, math.Hypot(float64(a.X-ctx.TargetX), float64(a.Y-ctx.TargetY)))
		}
		for _, n := range ctx.NPCs {
			if !n.Alive || n.Camp == ctx.Camp {
				continue
			}
			appendBambooHit(n.ID, math.Hypot(float64(n.X-ctx.TargetX), float64(n.Y-ctx.TargetY)))
		}
		if !matchedTarget && targetID != 0 {
			appendBambooHit(targetID, 0)
		}
		return res

	case giongSkillE:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: giongBuffEStun, InstID: giongBuffEStun, Stacks: 1, DurationMS: 1000,
			}},
		}

	case giongSkillSpace:
		g.mu.Lock()
		lockedID := g.spaceLockedTarget
		g.mu.Unlock()
		var res ActionResult
		if len(ctx.Actors) == 0 && len(ctx.NPCs) == 0 {
			mult := 2.0
			if targetID == lockedID && lockedID != 0 {
				mult = 3.0
			}
			res.AreaHits = []AreaHitEvent{{
				Shape:               "circle",
				Template:            giongSkillSpace,
				TargetID:            targetID,
				StartX:              ctx.TargetX,
				StartY:              ctx.TargetY,
				DestX:               ctx.TargetX,
				DestY:               ctx.TargetY,
				Radius:              168,
				ExactCenter:         true,
				School:              "physical",
				DamageMult:          mult,
				ExtraTrueMissingPct: 0.20,
				OnHitBuffs:          []uint32{giongBuffSpBlast},
			}}
			return res
		}
		for _, a := range ctx.Actors {
			if !a.Alive || a.Camp == ctx.Camp {
				continue
			}
			if math.Hypot(float64(a.X-ctx.TargetX), float64(a.Y-ctx.TargetY)) <= 168 {
				mult := 2.0
				if a.ID == lockedID && lockedID != 0 {
					mult = 3.0
				}
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:               "circle",
					Template:            giongSkillSpace,
					TargetID:            a.ID,
					StartX:              ctx.TargetX,
					StartY:              ctx.TargetY,
					DestX:               ctx.TargetX,
					DestY:               ctx.TargetY,
					Radius:              168,
					ExactCenter:         true,
					School:              "physical",
					DamageMult:          mult,
					ExtraTrueMissingPct: 0.20,
					OnHitBuffs:          []uint32{giongBuffSpBlast},
				})
			}
		}
		for _, n := range ctx.NPCs {
			if !n.Alive || n.Camp == ctx.Camp {
				continue
			}
			if math.Hypot(float64(n.X-ctx.TargetX), float64(n.Y-ctx.TargetY)) <= 168 {
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:               "circle",
					Template:            giongSkillSpace,
					TargetID:            n.ID,
					StartX:              ctx.TargetX,
					StartY:              ctx.TargetY,
					DestX:               ctx.TargetX,
					DestY:               ctx.TargetY,
					Radius:              168,
					ExactCenter:         true,
					School:              "physical",
					DamageMult:          2.0,
					ExtraTrueMissingPct: 0.20,
					OnHitBuffs:          []uint32{giongBuffSpBlast},
				})
			}
		}
		return res
	}
	return ActionResult{}
}

func (g *GiongBehavior) interruptLocked(ctx *ActorContext) ActionResult {
	slot := g.readySlot
	g.readySlot = 0
	g.readyAtMS = 0
	g.spaceTargetID = 0
	if slot == 2 {
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: giongSkillSpace}},
			Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: giongSkillSpace, CooldownMS: 6000}},
		}
	}
	if slot == 10 {
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: giongSkillR}},
		}
	}
	return ActionResult{}
}

func (g *GiongBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.readySlot != 0 && (ctx.Killed || ctx.Controlled) {
		return g.interruptLocked(ctx)
	}
	return ActionResult{}
}

func (g *GiongBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	var res ActionResult
	if !g.spawnBuffSent {
		g.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: giongPassiveBuff, InstID: giongPassiveBuff, Stacks: 1, DurationMS: 0,
		})
	}

	if g.readySlot != 0 {
		if ctx.Controlled || ctx.AttackerDead {
			intRes := g.interruptLocked(ctx)
			res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
			res.Cooldowns = append(res.Cooldowns, intRes.Cooldowns...)
			return res
		}
		if g.readySlot == 2 {
			targetAlive := len(ctx.Actors) == 0 && len(ctx.NPCs) == 0
			tx, ty := g.readyDestX, g.readyDestY
			if !targetAlive {
				if foundX, foundY, ok := findGiongSpaceTarget(ctx, g.spaceTargetID, 0); ok {
					targetAlive = true
					tx, ty = foundX, foundY
				}
			}
			if !targetAlive {
				intRes := g.interruptLocked(ctx)
				res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
				res.Cooldowns = append(res.Cooldowns, intRes.Cooldowns...)
				return res
			}
			if nowMs >= g.readyAtMS {
				tid := g.spaceTargetID
				g.readySlot = 0
				g.readyAtMS = 0
				g.spaceTargetID = 0
				res.Fires = append(res.Fires, FireEvent{
					Template:             giongSkillSpace,
					StartX:               ctx.PosX,
					StartY:               ctx.PosY,
					DestX:                tx,
					DestY:                ty,
					Speed:                320,
					LifeMS:               3000,
					KeepAliveFullLife:    true,
					School:               "physical",
					TargetID:             tid,
					HomingInterceptable:  true,
					ThroughWalls:         true,
					OnlyEnemyAndMonsters: true,
					HitRadius:            36,
					SkipDirectDamage:     true,
				})
			}
		} else if g.readySlot == 10 && nowMs >= g.readyAtMS {
			tx, ty := g.readyDestX, g.readyDestY
			g.readySlot = 0
			g.readyAtMS = 0
			res.Fires = append(res.Fires, FireEvent{
				Template:         giongSkillR,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            1183,
				DamageMult:       1.5,
				School:           "physical",
				Basic:            true,
				ThroughWalls:     true,
				HitRadius:        36,
				SkipDirectDamage: true,
			})
		}
	}

	return res
}
