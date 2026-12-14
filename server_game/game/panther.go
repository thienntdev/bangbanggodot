package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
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
	bpBulletSpVis  uint32 = 375310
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

var bpOwnBuffs = []uint32{
	375202, 375211, 375220,
	375404, 375405, 375406, 375407,
	375302, 375305, 375306, 375313, 375321, 375330,
}

func init() {
	RegisterTankBehavior(bpTankID, func() ActorBehavior {
		return &PantherBehavior{}
	})
}

// PantherBehavior implements Black Panther (10000100) matching panther_actions.py + XML.
type PantherBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	dead           bool
	comboKind      string
	comboGen       uint64
	finalTriggered bool

	rStartX int16
	rStartY int16
	rAimX   int16
	rAimY   int16
}

func (p *PantherBehavior) resetStateLocked() {
	p.epoch++
	p.dead = false
	p.comboKind = ""
	p.comboGen++
	p.finalTriggered = false
}

func (p *PantherBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resetStateLocked()
}

func (p *PantherBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resetStateLocked()
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 375101, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: 375102, Stacks: 1},
		},
	}
}

func (p *PantherBehavior) clearOwnBuffs(actorID uint32) []BuffEvent {
	buffs := make([]BuffEvent, 0, len(bpOwnBuffs))
	for _, bid := range bpOwnBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: bid})
	}
	return buffs
}

func (p *PantherBehavior) IsMoveLocked(nowMS int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.dead && p.comboKind != ""
}

func (p *PantherBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, dmg int32, isSkill bool) ActionResult {
	p.mu.Lock()
	killed := ctx.Killed && !ctx.Rescued
	ccInterrupted := ctx.Controlled && p.comboKind != "" && p.comboKind != "space"
	if !killed && !ccInterrupted {
		p.mu.Unlock()
		return ActionResult{}
	}
	wasSpace := p.comboKind == "space"
	if killed {
		p.dead = true
	}
	p.epoch++
	p.comboKind = ""
	p.comboGen++
	p.mu.Unlock()
	return ActionResult{
		ClearImmune: wasSpace,
		Buffs:       p.clearOwnBuffs(ctx.ActorID),
	}
}

func (p *PantherBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx.NonTankTarget {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.dead || p.comboKind != "space" || p.finalTriggered {
		return ActionResult{}
	}
	if ctx.Actors != nil {
		var remain []ActorPosSnapshot
		for _, a := range p.visibleEnemiesInRange(ctx.Actors, ctx.Camp, ctx.PosX, ctx.PosY, 408) {
			if a.ID != victimID {
				remain = append(remain, a)
			}
		}
		if len(remain) == 0 {
			return p.spaceFinalLocked(ctx, ctx.PosX, ctx.PosY)
		}
	}
	return ActionResult{}
}

func (p *PantherBehavior) UpdateChannelAim(destX, destY int16) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.comboKind != "r" || p.dead {
		return false
	}
	p.rAimX = destX
	p.rAimY = destY
	return true
}

func (p *PantherBehavior) findTargetSnap(actors []ActorPosSnapshot, tid uint32) *ActorPosSnapshot {
	for i := range actors {
		if actors[i].ID == tid {
			return &actors[i]
		}
	}
	return nil
}

func (p *PantherBehavior) visibleEnemiesInRange(actors []ActorPosSnapshot, myCamp uint8, cx, cy int16, radius float64) []ActorPosSnapshot {
	var out []ActorPosSnapshot
	for _, a := range actors {
		if !a.Alive || a.Camp == myCamp || a.Untargetable {
			continue
		}
		if math.Hypot(float64(a.X-cx), float64(a.Y-cy)) <= radius {
			out = append(out, a)
		}
	}
	return out
}

func (p *PantherBehavior) spaceFinalLocked(ctx *ActorContext, cx, cy int16) ActionResult {
	if p.finalTriggered {
		return ActionResult{}
	}
	p.finalTriggered = true
	p.comboKind = ""
	p.comboGen++
	return ActionResult{
		ClearImmune: true,
		Buffs:       p.clearOwnBuffs(ctx.ActorID),
		Objects: []ObjectEvent{
			{Template: bpObjSpEnd1, PosX: cx, PosY: cy, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 300},
			{Template: bpObjSpEnd2, PosX: cx, PosY: cy, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 100},
		},
		AreaHits: []AreaHitEvent{
			{
				Shape:        "circle",
				Template:     bpSkillSpace,
				StartX:       cx,
				StartY:       cy,
				DestX:        cx,
				DestY:        cy,
				Radius:       144,
				ExactCenter:  true,
				SkipNPCs:     true,
				School:       "physical",
				DamageMult:   3.5,
				OnHitBuffs:   []uint32{bpBuffSpShred},
				PushTargets:  true,
				PushDist:     144,
				PushRadial:   true,
				PushSpeed:    720,
				PushMoveType: 1,
			},
			{
				Shape:            "circle",
				Template:         bpSkillSpace,
				StartX:           cx,
				StartY:           cy,
				DestX:            cx,
				DestY:            cy,
				Radius:           144,
				ExactCenter:      true,
				SkipNPCs:         true,
				School:           "physical",
				TargetMissingPct: 0.15,
			},
		},
	}
}

func (p *PantherBehavior) buildESecondStepLocked(ctx *ActorContext, cGen, epoch uint64, startX, startY, endX, endY int16, startMS, endMS, prevMS int64, hits map[uint32]bool) DelayedAction {
	now := time.Now().UnixMilli()
	stepMS := int(endMS - now)
	if stepMS > 20 {
		stepMS = 20
	}
	if stepMS < 1 {
		stepMS = 1
	}
	interp := func(tMS int64) (int16, int16) {
		if endMS <= startMS || tMS >= endMS {
			return endX, endY
		}
		if tMS <= startMS {
			return startX, startY
		}
		f := float64(tMS-startMS) / float64(endMS-startMS)
		return int16(math.Round(float64(startX) + float64(endX-startX)*f)),
			int16(math.Round(float64(startY) + float64(endY-startY)*f))
	}
	return DelayedAction{
		DelayMS: stepMS,
		RunEx: func(dctx *DelayedContext) ActionResult {
			curNow := time.Now().UnixMilli()
			p.mu.Lock()
			if p.dead || p.comboKind != "e" || p.comboGen != cGen || p.epoch != epoch {
				p.mu.Unlock()
				return ActionResult{}
			}
			px, py := interp(prevMS)
			cx, cy := interp(curNow)
			if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) && curNow < endMS {
				cx, cy = dctx.PosX, dctx.PosY
			}
			var areas []AreaHitEvent
			if dctx != nil {
				for _, a := range dctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp || a.Untargetable || hits[a.ID] {
						continue
					}
					hit, _ := SegmentCircleContact(float64(px), float64(py), float64(cx), float64(cy), float64(a.X), float64(a.Y), HitboxRadius)
					if !hit {
						continue
					}
					hits[a.ID] = true
					areas = append(areas, AreaHitEvent{
						Shape:        "circle",
						Template:     bpSkillE,
						TargetID:     a.ID,
						StartX:       a.X,
						StartY:       a.Y,
						DestX:        a.X,
						DestY:        a.Y,
						Radius:       10,
						ExactCenter:  true,
						School:       "physical",
						DamageMult:   1.65,
						PushTargets:  true,
						PushDestX:    endX,
						PushDestY:    endY,
						PushSpeed:    792,
						PushMoveType: 1,
					})
				}
			}
			var buffs []BuffEvent
			var delayed []DelayedAction
			if curNow >= endMS {
				p.comboKind = ""
				buffs = p.clearOwnBuffs(ctx.ActorID)
			} else {
				delayed = append(delayed, p.buildESecondStepLocked(ctx, cGen, epoch, startX, startY, endX, endY, startMS, endMS, curNow, hits))
			}
			p.mu.Unlock()
			return ActionResult{
				AreaHits: areas,
				Buffs:    buffs,
				Delayed:  delayed,
			}
		},
	}
}

func (p *PantherBehavior) buildEFirstStepLocked(ctx *ActorContext, cGen, epoch uint64, startX, startY, endX, endY, aimX, aimY int16, startMS, endMS, prevMS int64) DelayedAction {
	now := time.Now().UnixMilli()
	stepMS := int(endMS - now)
	if stepMS > 20 {
		stepMS = 20
	}
	if stepMS < 1 {
		stepMS = 1
	}
	interp := func(tMS int64) (int16, int16) {
		if endMS <= startMS || tMS >= endMS {
			return endX, endY
		}
		if tMS <= startMS {
			return startX, startY
		}
		f := float64(tMS-startMS) / float64(endMS-startMS)
		return int16(math.Round(float64(startX) + float64(endX-startX)*f)),
			int16(math.Round(float64(startY) + float64(endY-startY)*f))
	}
	return DelayedAction{
		DelayMS: stepMS,
		RunEx: func(dctx *DelayedContext) ActionResult {
			curNow := time.Now().UnixMilli()
			p.mu.Lock()
			if p.dead || p.comboKind != "e" || p.comboGen != cGen || p.epoch != epoch {
				p.mu.Unlock()
				return ActionResult{}
			}
			px, py := interp(prevMS)
			cx, cy := interp(curNow)
			if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) && curNow < endMS {
				cx, cy = dctx.PosX, dctx.PosY
			}
			var bestTarget *ActorPosSnapshot
			bestFrac := 2.0
			if dctx != nil {
				for i := range dctx.Actors {
					a := &dctx.Actors[i]
					if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
						continue
					}
					if hit, frac := SegmentCircleContact(float64(px), float64(py), float64(cx), float64(cy), float64(a.X), float64(a.Y), HitboxRadius); hit && frac < bestFrac {
						bestFrac = frac
						bestTarget = a
					}
				}
			}
			if bestTarget != nil {
				ix := int16(math.Round(float64(px) + float64(cx-px)*bestFrac))
				iy := int16(math.Round(float64(py) + float64(cy-py)*bestFrac))
				ix, iy = ClipTankMotion(ctx.Walls, px, py, ix, iy, ctx.Bounds)
				tid := bestTarget.ID
				tx, ty := bestTarget.X, bestTarget.Y
				p.mu.Unlock()
				return ActionResult{
					Moves:  []MoveEvent{{TargetID: 0, DestX: ix, DestY: iy, Speed: 0, MoveType: 5}},
					Skills: []SkillEvent{{Template: bpSkillEHit, TargetID: tid, StartX: ix, StartY: iy, DestX: tx, DestY: ty}},
					AreaHits: []AreaHitEvent{{
						Shape:       "circle",
						Template:    bpSkillEHit,
						TargetID:    tid,
						StartX:      tx,
						StartY:      ty,
						DestX:       tx,
						DestY:       ty,
						Radius:      10,
						ExactCenter: true,
						School:      "physical",
						DamageMult:  1.25,
					}},
					Buffs: []BuffEvent{
						{Remove: true, TargetID: ctx.ActorID, TemplateID: bpBuffE1},
						{TargetID: ctx.ActorID, TemplateID: bpBuffEWait, Stacks: 1, DurationMS: 1200},
					},
					Delayed: []DelayedAction{{
						DelayMS: 200,
						RunEx: func(dctx2 *DelayedContext) ActionResult {
							s2Now := time.Now().UnixMilli()
							p.mu.Lock()
							if p.dead || p.comboKind != "e" || p.comboGen != cGen || p.epoch != epoch {
								p.mu.Unlock()
								return ActionResult{}
							}
							sx, sy := ix, iy
							if dctx2 != nil && (dctx2.PosX != 0 || dctx2.PosY != 0) {
								sx, sy = dctx2.PosX, dctx2.PosY
							}
							var target2 *ActorPosSnapshot
							if dctx2 != nil {
								cand := p.findTargetSnap(dctx2.Actors, tid)
								if cand != nil && cand.Alive && !cand.Untargetable {
									target2 = cand
								} else {
									cands := p.visibleEnemiesInRange(dctx2.Actors, ctx.Camp, sx, sy, 336)
									bestDist := 1e9
									for i := range cands {
										d := math.Hypot(float64(cands[i].X-sx), float64(cands[i].Y-sy))
										if d < bestDist || (d == bestDist && (target2 == nil || cands[i].ID < target2.ID)) {
											bestDist = d
											target2 = &cands[i]
										}
									}
								}
							}
							if target2 == nil {
								p.comboKind = ""
								buffs := p.clearOwnBuffs(ctx.ActorID)
								p.mu.Unlock()
								return ActionResult{Buffs: buffs}
							}
							dirX, dirY := target2.X, target2.Y
							if dirX == sx && dirY == sy {
								dirX, dirY = aimX, aimY
							}
							t2x, t2y := Aimed(sx, sy, dirX, dirY, 240, true)
							l2x, l2y := ClipTankMotion(ctx.Walls, sx, sy, t2x, t2y, ctx.Bounds)
							d2 := math.Hypot(float64(l2x-sx), float64(l2y-sy))
							dur2 := int64(math.Round(d2 * 1000.0 / 792.0))
							if dur2 < 20 {
								dur2 = 20
							}
							del2 := p.buildESecondStepLocked(ctx, cGen, epoch, sx, sy, l2x, l2y, s2Now, s2Now+dur2, s2Now, make(map[uint32]bool))
							p.mu.Unlock()
							return ActionResult{
								Moves: []MoveEvent{{TargetID: 0, DestX: l2x, DestY: l2y, Speed: 792, MoveType: 3}},
								Buffs: []BuffEvent{
									{Remove: true, TargetID: ctx.ActorID, TemplateID: bpBuffEWait},
									{TargetID: ctx.ActorID, TemplateID: bpBuffE2, Stacks: 1, DurationMS: 1000},
								},
								Delayed: []DelayedAction{del2},
							}
						},
					}},
				}
			}

			var buffs []BuffEvent
			var delayed []DelayedAction
			if curNow >= endMS {
				p.comboKind = ""
				buffs = p.clearOwnBuffs(ctx.ActorID)
			} else {
				delayed = append(delayed, p.buildEFirstStepLocked(ctx, cGen, epoch, startX, startY, endX, endY, aimX, aimY, startMS, endMS, curNow))
			}
			p.mu.Unlock()
			return ActionResult{
				Buffs:   buffs,
				Delayed: delayed,
			}
		},
	}
}

func (p *PantherBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if ctx.SlotOnCD || p.dead || p.comboKind != "" {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	epoch := p.epoch

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       bpBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   bpBasicAttack,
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
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 408, true)
		lx, ly := ClipTankMotion(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		dur := int64(math.Round(dist * 1000.0 / 840.0))
		if dur < 20 {
			dur = 20
		}
		p.comboKind = "e"
		p.comboGen++
		cGen := p.comboGen
		return ActionResult{
			Skills:    []SkillEvent{{Template: bpSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: bpSkillE, CooldownMS: 8000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 840, MoveType: 3}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: bpBuffE1, Stacks: 1, DurationMS: 1000}},
			Delayed: []DelayedAction{
				p.buildEFirstStepLocked(ctx, cGen, epoch, startX, startY, lx, ly, destX, destY, now, now+dur, now),
			},
		}

	case 2:
		if targetID == 0 {
			return ActionResult{}
		}
		sx, sy := ctx.PosX, ctx.PosY
		tx, ty := destX, destY
		if ctx.Actors != nil {
			cand := p.findTargetSnap(ctx.Actors, targetID)
			if cand == nil || !cand.Alive || cand.Camp == ctx.Camp || cand.Untargetable ||
				math.Hypot(float64(cand.X-sx), float64(cand.Y-sy)) > 240 {
				return ActionResult{}
			}
			tx, ty = cand.X, cand.Y
		} else if math.Hypot(float64(destX-sx), float64(destY-sy)) > 240 {
			return ActionResult{}
		}

		p.comboKind = "space"
		p.comboGen++
		cGen := p.comboGen
		p.finalTriggered = false
		curTarget := targetID

		buffs := []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: bpBuffSp2, Stacks: 1, DurationMS: 600},
			{TargetID: targetID, TemplateID: bpBuffSpTarget, Stacks: 1, DurationMS: 600},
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
				RunEx: func(dctx *DelayedContext) ActionResult {
					p.mu.Lock()
					if p.dead || p.comboKind != "space" || p.comboGen != cGen || p.epoch != epoch || p.finalTriggered {
						p.mu.Unlock()
						return ActionResult{}
					}
					centerX, centerY := sx, sy
					if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
						centerX, centerY = dctx.PosX, dctx.PosY
					}
					var chosen *ActorPosSnapshot
					if dctx != nil && dctx.Actors != nil {
						if isFirst {
							c0 := p.findTargetSnap(dctx.Actors, curTarget)
							if c0 != nil && c0.Alive && !c0.Untargetable {
								chosen = c0
							}
						}
						if chosen == nil {
							cands := p.visibleEnemiesInRange(dctx.Actors, ctx.Camp, centerX, centerY, 408)
							if len(cands) > 0 {
								pick := cands[rand.Intn(len(cands))]
								chosen = &pick
							}
						}
						if chosen == nil {
							fin := p.spaceFinalLocked(ctx, centerX, centerY)
							p.mu.Unlock()
							return fin
						}
					}

					px, py := tx, ty
					tid := curTarget
					if chosen != nil {
						px, py = chosen.X, chosen.Y
						tid = chosen.ID
						curTarget = tid
					}
					px, py = ClipTankMotion(ctx.Walls, centerX, centerY, px, py, ctx.Bounds)

					var b []BuffEvent
					var fires []FireEvent
					if isFirst {
						b = append(b,
							BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bpBuffSp2},
							BuffEvent{TargetID: ctx.ActorID, TemplateID: bpBuffSp5, Stacks: 1, DurationMS: 3200},
							BuffEvent{TargetID: ctx.ActorID, TemplateID: bpBuffSp6, Stacks: 1, DurationMS: 3800},
						)
					} else {
						fires = append(fires, FireEvent{
							Template:         bpBulletSpVis,
							StartX:           centerX,
							StartY:           centerY,
							DestX:            px,
							DestY:            py,
							Speed:            1020,
							DamageMult:       0,
							SkipDirectDamage: true,
							School:           "physical",
							TargetID:         tid,
							ThroughWalls:     true,
						})
					}
					if tid != 0 {
						b = append(b, BuffEvent{TargetID: tid, TemplateID: hitBuff, Stacks: 1, DurationMS: 450})
					}
					p.mu.Unlock()

					return ActionResult{
						Moves: []MoveEvent{{TargetID: 0, DestX: px, DestY: py, Speed: 0, MoveType: 5}},
						Fires: fires,
						Buffs: b,
						AreaHits: []AreaHitEvent{{
							Shape:       "circle",
							Template:    bpSkillSpace,
							StartX:      px,
							StartY:      py,
							DestX:       px,
							DestY:       py,
							Radius:      72,
							ExactCenter: true,
							SkipNPCs:    true,
							School:      "physical",
							DamageMult:  2.22,
							OnHitBuffs:  []uint32{bpBuffSpShred},
						}},
					}
				},
			})
		}
		delayed = append(delayed,
			DelayedAction{
				DelayMS: 3800,
				Run: func() ActionResult {
					p.mu.Lock()
					ok := !p.dead && p.comboKind == "space" && p.comboGen == cGen && p.epoch == epoch && !p.finalTriggered
					p.mu.Unlock()
					if !ok {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: bpBuffSpFinRdy, Stacks: 1, DurationMS: 1200}},
					}
				},
			},
			DelayedAction{
				DelayMS: 4400,
				RunEx: func(dctx *DelayedContext) ActionResult {
					p.mu.Lock()
					defer p.mu.Unlock()
					if p.dead || p.comboKind != "space" || p.comboGen != cGen || p.epoch != epoch || p.finalTriggered {
						return ActionResult{}
					}
					cx, cy := sx, sy
					if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
						cx, cy = dctx.PosX, dctx.PosY
					}
					return p.spaceFinalLocked(ctx, cx, cy)
				},
			},
		)

		return ActionResult{
			ImmuneMS:  4400,
			Skills:    []SkillEvent{{Template: bpSkillSpace, TargetID: targetID, StartX: sx, StartY: sy, DestX: tx, DestY: ty}},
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

	case 3, 10:
		if targetID == 0 {
			return ActionResult{}
		}
		tx, ty := destX, destY
		if ctx.Actors != nil {
			cand := p.findTargetSnap(ctx.Actors, targetID)
			if cand == nil || !cand.Alive || cand.Camp == ctx.Camp || cand.Untargetable ||
				math.Hypot(float64(cand.X-ctx.PosX), float64(cand.Y-ctx.PosY)) > 408 {
				return ActionResult{}
			}
			tx, ty = cand.X, cand.Y
		} else if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 408 {
			return ActionResult{}
		}

		p.comboKind = "r"
		p.comboGen++
		rGen := p.comboGen
		p.rStartX, p.rStartY = ctx.PosX, ctx.PosY
		p.rAimX, p.rAimY = destX, destY
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: bpSkillR, CooldownMS: 6000}},
			Fires: []FireEvent{{
				Template:         bpSkillR,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            1020,
				DamageMult:       0,
				SkipDirectDamage: true,
				School:           "physical",
				TargetID:         targetID,
				ThroughWalls:     true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 450,
				Run: func() ActionResult {
					p.mu.Lock()
					defer p.mu.Unlock()
					if p.comboKind == "r" && p.comboGen == rGen && p.epoch == epoch {
						p.comboKind = ""
						p.comboGen++
						return ActionResult{Buffs: p.clearOwnBuffs(ctx.ActorID)}
					}
					return ActionResult{}
				},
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
		if p.comboKind == "r" {
			p.comboKind = ""
		}
		if ctx.ShieldBlocked || p.dead {
			return ActionResult{Buffs: p.clearOwnBuffs(ctx.ActorID)}
		}
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		tx, ty = ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

		dx := float64(p.rStartX - tx)
		dy := float64(p.rStartY - ty)
		dist := math.Hypot(dx, dy)
		if dist < 1 {
			dx, dy, dist = -1, 0, 1
		}
		backX := tx + int16(math.Round(336*dx/dist))
		backY := ty + int16(math.Round(336*dy/dist))
		lx, ly := ClipTankMotion(ctx.Walls, tx, ty, backX, backY, ctx.Bounds)
		bDist := math.Hypot(float64(lx-tx), float64(ly-ty))
		jumpSpeed := int16(math.Max(1, math.Round(bDist*1000.0/700.0)))

		p.comboKind = "r"
		p.comboGen++
		cGen := p.comboGen

		return ActionResult{
			Moves: []MoveEvent{
				{TargetID: 0, DestX: tx, DestY: ty, Speed: 0, MoveType: 5},
				{TargetID: 0, DestX: lx, DestY: ly, Speed: jumpSpeed, MoveType: 4},
			},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    bpSkillR,
				TargetID:    targetID,
				StartX:      tx,
				StartY:      ty,
				DestX:       tx,
				DestY:       ty,
				Radius:      10,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  1.45,
			}},
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: bpBuffRSil, Stacks: 1, DurationMS: 500},
				{TargetID: ctx.ActorID, TemplateID: bpBuffRJ1, Stacks: 1, DurationMS: 1200},
				{TargetID: ctx.ActorID, TemplateID: bpBuffRJ2, Stacks: 1, DurationMS: 300},
				{TargetID: ctx.ActorID, TemplateID: bpBuffRJLock, Stacks: 1, DurationMS: 800},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					Run: func() ActionResult {
						p.mu.Lock()
						ok := !p.dead && p.comboKind == "r" && p.comboGen == cGen && p.epoch == epoch
						p.mu.Unlock()
						if !ok {
							return ActionResult{}
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: bpBuffRAim, Stacks: 1, DurationMS: 1200}},
						}
					},
				},
				{
					DelayMS: 800,
					RunEx: func(dctx *DelayedContext) ActionResult {
						p.mu.Lock()
						defer p.mu.Unlock()
						if p.dead || p.comboKind != "r" || p.comboGen != cGen || p.epoch != epoch {
							return ActionResult{}
						}
						p.comboKind = ""
						sx, sy := lx, ly
						if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
							sx, sy = dctx.PosX, dctx.PosY
						}
						ax, ay := p.rAimX, p.rAimY
						if ax == sx && ay == sy {
							ax = sx + 1
						}
						base := math.Atan2(float64(ay-sy), float64(ax-sx))
						fires := make([]FireEvent, 0, 5)
						for _, deg := range []float64{-45, -22.5, 0, 22.5, 45} {
							rad := base + deg*math.Pi/180.0
							ex := sx + int16(math.Round(336*math.Cos(rad)))
							ey := sy + int16(math.Round(336*math.Sin(rad)))
							fires = append(fires, FireEvent{
								Template:         bpBulletBomb,
								StartX:           sx,
								StartY:           sy,
								DestX:            ex,
								DestY:            ey,
								Speed:            560,
								DamageMult:       0,
								SkipDirectDamage: true,
								ExplodeOnExpire:  true,
								School:           "physical",
							})
						}
						return ActionResult{
							Fires: fires,
							Buffs: p.clearOwnBuffs(ctx.ActorID),
						}
					},
				},
			},
		}

	case bpBulletBomb:
		if ctx.ShieldBlocked {
			return ActionResult{}
		}
		bx, by := ctx.HitX, ctx.HitY
		if bx == 0 && by == 0 {
			bx, by = ctx.TargetX, ctx.TargetY
		}
		if bx == 0 && by == 0 {
			bx, by = ctx.PosX, ctx.PosY
		}
		return ActionResult{
			Objects: []ObjectEvent{{
				Template:        bpBulletBomb,
				PosX:            bx,
				PosY:            by,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          100,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    bpBulletBomb,
				StartX:      bx,
				StartY:      by,
				DestX:       bx,
				DestY:       by,
				Radius:      96,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  1.94,
				OnHitBuffs:  []uint32{bpBuffBSlow},
			}},
		}
	}

	return ActionResult{}
}
