package game

import (
	"math"
	"sync"
)

const (
	bpTankID uint32 = 10000100

	bpBasicAttack uint32 = 375100
	bpSkillE      uint32 = 375201
	bpBuffE1      uint32 = 375202
	bpSkillEHit   uint32 = 375210
	bpBuffEWait   uint32 = 375211
	bpBuffE2      uint32 = 375220

	bpSkillSpace   uint32 = 375301
	bpBuffSp2      uint32 = 375302
	bpBuffSpHit1   uint32 = 375304
	bpBuffSp5      uint32 = 375305
	bpBuffSp6      uint32 = 375306
	bpObjSpStart   uint32 = 375307
	bpBuffSpTarget uint32 = 375308
	bpBuffSpShred  uint32 = 375309
	bpBuffSpHit2   uint32 = 375312
	bpBuffSpFinRdy uint32 = 375313
	bpObjSpEnd1    uint32 = 375323
	bpObjSpEnd2    uint32 = 375326

	bpSkillR     uint32 = 375401
	bpBuffRJ1    uint32 = 375404
	bpBuffRJ2    uint32 = 375405
	bpBuffRAim   uint32 = 375406
	bpBuffRJLock uint32 = 375407
	bpBulletBomb uint32 = 375420
	bpBuffBSlow  uint32 = 375421
	bpBuffRSil   uint32 = 375430
)

func init() {
	RegisterTankBehavior(bpTankID, func() ActorBehavior {
		return &PantherBehavior{}
	})
}

// PantherBehavior implements Black Panther (10000100) matching panther_actions.py.
type PantherBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch   uint64
	rStartX int16
	rStartY int16
	rAimX   int16
	rAimY   int16
}

func (p *PantherBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.epoch++
}

func (p *PantherBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	epoch := p.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   bpBasicAttack,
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
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 408, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			Skills:    []SkillEvent{{Template: bpSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: bpSkillE, CooldownMS: 8000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 840, MoveType: 3}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: bpBuffE1, Stacks: 1, DurationMS: 1000}},
			AreaHits: []AreaHitEvent{{
				Shape:      "rect",
				Template:   bpSkillEHit,
				StartX:     startX,
				StartY:     startY,
				DestX:      lx,
				DestY:      ly,
				Radius:     408,
				HalfWidth:  48,
				School:     "physical",
				DamageMult: 1.25,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, TemplateID: bpBuffE1},
							{TargetID: ctx.ActorID, TemplateID: bpBuffEWait, Stacks: 1, DurationMS: 1200},
						},
						Delayed: []DelayedAction{{
							DelayMS: 200,
							Run: func() ActionResult {
								p.mu.Lock()
								defer p.mu.Unlock()
								if p.epoch != epoch {
									return ActionResult{}
								}
								s2x, s2y := ctx.PosX, ctx.PosY
								t2x, t2y := Aimed(s2x, s2y, destX, destY, 240, true)
								l2x, l2y := ClearTankLanding(ctx.Walls, s2x, s2y, t2x, t2y, ctx.Bounds)
								return ActionResult{
									Moves: []MoveEvent{{TargetID: 0, DestX: l2x, DestY: l2y, Speed: 792, MoveType: 3}},
									Buffs: []BuffEvent{
										{Remove: true, TargetID: ctx.ActorID, TemplateID: bpBuffEWait},
										{TargetID: ctx.ActorID, TemplateID: bpBuffE2, Stacks: 1, DurationMS: 1000},
									},
									AreaHits: []AreaHitEvent{{
										Shape:        "rect",
										Template:     bpSkillE,
										StartX:       s2x,
										StartY:       s2y,
										DestX:        l2x,
										DestY:        l2y,
										Radius:       240,
										HalfWidth:    48,
										School:       "physical",
										DamageMult:   1.65,
										PushTargets:  true,
										PushDestX:    l2x,
										PushDestY:    l2y,
										PushSpeed:    792,
										PushMoveType: 1,
									}},
								}
							},
						}},
					}
				},
			}},
		}

	case 2:
		sx, sy := ctx.PosX, ctx.PosY
		tx, ty := Aimed(sx, sy, destX, destY, 240, false)
		lx, ly := ClearTankLanding(ctx.Walls, sx, sy, tx, ty, ctx.Bounds)

		var buffs []BuffEvent
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bpBuffSp2, Stacks: 1, DurationMS: 600})
		if targetID != 0 {
			buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: bpBuffSpTarget, Stacks: 1, DurationMS: 600})
		}

		delayed := make([]DelayedAction, 0, 8)
		for idx := 0; idx < 6; idx++ {
			isFirst := idx == 0
			hitBuff := bpBuffSpHit2
			if isFirst {
				hitBuff = bpBuffSpHit1
			}
			delayed = append(delayed, DelayedAction{
				DelayMS: 600 + 500*idx,
				Run: func() ActionResult {
					p.mu.Lock()
					defer p.mu.Unlock()
					if p.epoch != epoch {
						return ActionResult{}
					}
					var b []BuffEvent
					if isFirst {
						b = append(b,
							BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bpBuffSp2},
							BuffEvent{TargetID: ctx.ActorID, TemplateID: bpBuffSp5, Stacks: 1, DurationMS: 3200},
							BuffEvent{TargetID: ctx.ActorID, TemplateID: bpBuffSp6, Stacks: 1, DurationMS: 3800},
						)
					}
					if targetID != 0 {
						b = append(b, BuffEvent{TargetID: targetID, TemplateID: hitBuff, Stacks: 1, DurationMS: 450})
					}
					return ActionResult{
						Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
						Buffs: b,
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   bpSkillSpace,
							StartX:     lx,
							StartY:     ly,
							DestX:      lx,
							DestY:      ly,
							Radius:     72,
							School:     "physical",
							DamageMult: 2.22,
							OnHitBuffs: []uint32{bpBuffSpShred},
						}},
					}
				},
			})
		}
		delayed = append(delayed,
			DelayedAction{
				DelayMS: 3800,
				Run: func() ActionResult {
					return ActionResult{
						Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: bpBuffSpFinRdy, Stacks: 1, DurationMS: 1200}},
					}
				},
			},
			DelayedAction{
				DelayMS: 4400,
				Run: func() ActionResult {
					p.mu.Lock()
					defer p.mu.Unlock()
					if p.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Objects: []ObjectEvent{
							{Template: bpObjSpEnd1, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 300},
							{Template: bpObjSpEnd2, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 100},
						},
						AreaHits: []AreaHitEvent{
							{
								Shape:        "circle",
								Template:     bpSkillSpace,
								StartX:       lx,
								StartY:       ly,
								DestX:        lx,
								DestY:        ly,
								Radius:       144,
								School:       "physical",
								DamageMult:   3.5,
								OnHitBuffs:   []uint32{bpBuffSpShred},
								PushTargets:  true,
								PushDestX:    lx + 144,
								PushDestY:    ly,
								PushSpeed:    720,
								PushMoveType: 1,
							},
							{
								Shape:            "circle",
								Template:         bpSkillSpace,
								StartX:           lx,
								StartY:           ly,
								DestX:            lx,
								DestY:            ly,
								Radius:           144,
								School:           "physical",
								TargetMissingPct: 0.15,
							},
						},
					}
				},
			},
		)

		return ActionResult{
			ImmuneMS:  4400,
			Skills:    []SkillEvent{{Template: bpSkillSpace, TargetID: targetID, StartX: sx, StartY: sy, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: bpSkillSpace, CooldownMS: 25000}},
			Objects: []ObjectEvent{{
				Template:        bpObjSpStart,
				PosX:            sx,
				PosY:            sy,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          700,
			}},
			Buffs:   buffs,
			Delayed: delayed,
		}

	case 10:
		p.rStartX, p.rStartY = ctx.PosX, ctx.PosY
		p.rAimX, p.rAimY = destX, destY
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: bpSkillR, CooldownMS: 6000}},
			Fires: []FireEvent{{
				Template:     bpSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        400,
				DamageMult:   0,
				School:       "physical",
				TargetID:     targetID,
				ThroughWalls: true,
			}},
		}
	}

	return ActionResult{}
}

func (p *PantherBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	epoch := p.epoch

	switch template {
	case bpSkillR:
		dx := float64(p.rStartX - ctx.PosX)
		dy := float64(p.rStartY - ctx.PosY)
		dist := math.Hypot(dx, dy)
		if dist < 1 {
			dx, dy, dist = -1, 0, 1
		}
		backX := ctx.PosX + int16(math.Round(336*dx/dist))
		backY := ctx.PosY + int16(math.Round(336*dy/dist))
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, backX, backY, ctx.Bounds)
		bDist := math.Hypot(float64(lx-ctx.PosX), float64(ly-ctx.PosY))
		jumpSpeed := int16(math.Max(1, math.Round(bDist*1000.0/700.0)))

		aimX, aimY := p.rAimX, p.rAimY
		return ActionResult{
			Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: jumpSpeed, MoveType: 4}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   bpSkillR,
				TargetID:   targetID,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     1000,
				School:     "physical",
				DamageMult: 1.45,
			}},
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: bpBuffRSil, Stacks: 1, DurationMS: 500},
				{TargetID: ctx.ActorID, TemplateID: bpBuffRJ1, Stacks: 1, DurationMS: 1200},
				{TargetID: ctx.ActorID, TemplateID: bpBuffRJ2, Stacks: 1, DurationMS: 300},
				{TargetID: ctx.ActorID, TemplateID: bpBuffRJLock, Stacks: 1, DurationMS: 700},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					Run: func() ActionResult {
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: bpBuffRAim, Stacks: 1, DurationMS: 1200}},
						}
					},
				},
				{
					DelayMS: 800,
					Run: func() ActionResult {
						p.mu.Lock()
						defer p.mu.Unlock()
						if p.epoch != epoch {
							return ActionResult{}
						}
						base := math.Atan2(float64(aimY-ly), float64(aimX-lx))
						fires := make([]FireEvent, 0, 5)
						for _, deg := range []float64{-45, -22.5, 0, 22.5, 45} {
							rad := base + deg*math.Pi/180.0
							ex := lx + int16(math.Round(336*math.Cos(rad)))
							ey := ly + int16(math.Round(336*math.Sin(rad)))
							fires = append(fires, FireEvent{
								Template:   bpBulletBomb,
								StartX:     lx,
								StartY:     ly,
								DestX:      ex,
								DestY:      ey,
								Speed:      600,
								DamageMult: 0,
								School:     "physical",
							})
						}
						return ActionResult{Fires: fires}
					},
				},
			},
		}

	case bpBulletBomb:
		return ActionResult{
			Objects: []ObjectEvent{{
				Template:        bpBulletBomb,
				PosX:            ctx.PosX,
				PosY:            ctx.PosY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          100,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   bpBulletBomb,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     96,
				School:     "physical",
				DamageMult: 1.94,
				OnHitBuffs: []uint32{bpBuffBSlow},
			}},
		}
	}

	return ActionResult{}
}
