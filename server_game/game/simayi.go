package game

import (
	"math"
	"sync"
	"time"
)

const (
	smyTankID uint32 = 10000098

	smyBasicAttack uint32 = 373100

	smySkillE     uint32 = 373201
	smyObjE2      uint32 = 373202
	smySkillSpace uint32 = 373301
	smyBulletOrb  uint32 = 373310
	smySkillR     uint32 = 373401
	smyBuffRLift  uint32 = 373421
	smyBuffRSlow  uint32 = 373404
	smySkillOrbEx uint32 = 373430
)

type smyFieldOrb struct {
	id          uint64
	objID       uint32
	x, y        int16
	startX      int16
	startY      int16
	endX        int16
	endY        int16
	moveStartMS int64
	moveEndMS   int64
	moving      bool
	pushGen     uint64
	endMS       int64
}

func (o *smyFieldOrb) posAt(now int64) (int16, int16) {
	if !o.moving || o.moveEndMS <= o.moveStartMS || now >= o.moveEndMS {
		if o.moving && now >= o.moveEndMS {
			return o.endX, o.endY
		}
		return o.x, o.y
	}
	if now <= o.moveStartMS {
		return o.startX, o.startY
	}
	t := float64(now-o.moveStartMS) / float64(o.moveEndMS-o.moveStartMS)
	px := float64(o.startX) + float64(o.endX-o.startX)*t
	py := float64(o.startY) + float64(o.endY-o.startY)*t
	return int16(math.Round(px)), int16(math.Round(py))
}

type smyVolleyHit struct {
	count int
	endMS int64
}

func init() {
	RegisterTankBehavior(smyTankID, func() ActorBehavior {
		return &SimayiBehavior{}
	})
}

// SimayiBehavior implements Tu Ma Y (10000098) matching simayi_actions.py + XML.
type SimayiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	aliveEpoch       uint64
	volleyAliveEpoch uint64
	dead             bool
	cdrPct           float64
	eCount           int
	eNextChargeMS int64
	rCount        int
	rNextChargeMS int64

	orbCount  int
	lastOrbMS int64
	nextOrbID uint64
	fieldOrbs []*smyFieldOrb

	volleyHits map[uint32]smyVolleyHit
}

func smyScaleCD(baseMS int64, cdrPct float64) int64 {
	if cdrPct <= 0 {
		return baseMS
	}
	if cdrPct > 0.8 {
		cdrPct = 0.8
	}
	v := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if v < 100 {
		v = 100
	}
	return v
}

func (s *SimayiBehavior) resetStateLocked(now int64, cdrPct float64) {
	s.aliveEpoch++
	s.dead = false
	s.cdrPct = cdrPct
	s.eCount = 3
	s.eNextChargeMS = 0
	s.rCount = 2
	s.rNextChargeMS = 0
	s.orbCount = 0
	s.lastOrbMS = now
	s.volleyHits = make(map[uint32]smyVolleyHit)
}

func (s *SimayiBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetStateLocked(time.Now().UnixMilli(), ctx.CDRPct)
}

func (s *SimayiBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetStateLocked(time.Now().UnixMilli(), ctx.CDRPct)
	return ActionResult{
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: 373102},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: 373103},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: 373104},
			{TargetID: ctx.ActorID, TemplateID: 373101, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: 373111, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 2, SkillID: smySkillSpace, PreserveCooldown: true},
		},
	}
}

func (s *SimayiBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, dmg int32, isSkill bool) ActionResult {
	if ctx.Killed && !ctx.Rescued {
		s.mu.Lock()
		s.dead = true
		s.aliveEpoch++
		s.mu.Unlock()
	}
	return ActionResult{}
}

func (s *SimayiBehavior) setOrbsLocked(actorID uint32, count int, preserveCD bool) ActionResult {
	if count > 3 {
		count = 3
	} else if count < 0 {
		count = 0
	}
	s.orbCount = count
	buffs := []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: 373102},
		{Remove: true, TargetID: actorID, TemplateID: 373103},
		{Remove: true, TargetID: actorID, TemplateID: 373104},
	}
	if s.orbCount > 0 {
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: 373101 + uint32(s.orbCount), Stacks: 1})
	}
	spSkill := s.spaceSkillLocked()
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: spSkill, CooldownMS: 0, PreserveCooldown: preserveCD}},
	}
}

func (s *SimayiBehavior) spaceSkillLocked() uint32 {
	if s.orbCount > 0 {
		return 373310 + uint32(s.orbCount)*10
	}
	return smySkillSpace
}

func (s *SimayiBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ctx.CDRPct > 0 {
		s.cdrPct = ctx.CDRPct
	}
	ePeriod := smyScaleCD(6000, s.cdrPct)
	rPeriod := smyScaleCD(8000, s.cdrPct)

	var cds []CooldownEvent
	for s.eNextChargeMS > 0 && s.eNextChargeMS <= nowMs {
		if s.eCount < 3 {
			s.eCount++
		}
		if s.eCount < 3 {
			s.eNextChargeMS += ePeriod
		} else {
			s.eNextChargeMS = 0
		}
		cds = append(cds, CooldownEvent{
			SlotNo:       1,
			SkillID:      smySkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(s.eCount),
			NextChargeMS: uint64(s.eNextChargeMS),
		})
	}
	for s.rNextChargeMS > 0 && s.rNextChargeMS <= nowMs {
		if s.rCount < 2 {
			s.rCount++
		}
		if s.rCount < 2 {
			s.rNextChargeMS += rPeriod
		} else {
			s.rNextChargeMS = 0
		}
		cds = append(cds, CooldownEvent{
			SlotNo:       10,
			SkillID:      smySkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(s.rCount),
			NextChargeMS: uint64(s.rNextChargeMS),
		})
	}

	if s.dead {
		return ActionResult{Cooldowns: cds}
	}

	if s.lastOrbMS == 0 {
		s.lastOrbMS = nowMs
		return ActionResult{Cooldowns: cds}
	}
	// XML BuffTemplate 373101 (iCoolTime=3000) & garage.json 373401 ("3 giay")
	if nowMs-s.lastOrbMS >= 3000 {
		s.lastOrbMS = nowMs
		if s.orbCount < 3 {
			res := s.setOrbsLocked(ctx.ActorID, s.orbCount+1, true)
			res.Cooldowns = append(res.Cooldowns, cds...)
			return res
		}
	}
	if len(cds) > 0 {
		return ActionResult{Cooldowns: cds}
	}
	return ActionResult{}
}

func (s *SimayiBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.NonTankTarget || s.dead {
		return ActionResult{}
	}
	res := s.setOrbsLocked(ctx.ActorID, 3, false)
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: 373340, CooldownMS: 0}}
	return res
}

func (s *SimayiBehavior) spawnOrbLocked(ctx *ActorContext, px, py int16, now int64) (ObjectEvent, DelayedAction) {
	s.nextOrbID++
	oid := s.nextOrbID
	orb := &smyFieldOrb{id: oid, x: px, y: py, endMS: now + 8000}
	s.fieldOrbs = append(s.fieldOrbs, orb)

	obj := ObjectEvent{
		Template:   smySkillE,
		ObjectKind: 5,
		PosX:       px,
		PosY:       py,
		Camp:       ctx.Camp,
		OwnerID:    ctx.ActorID,
		SpawnHP:    1000,
		SpawnMaxHP: 1000,
		LifeMS:     8000,
		OnSpawned: func(spawnedID uint32) {
			s.mu.Lock()
			orb.objID = spawnedID
			s.mu.Unlock()
		},
	}
	del := DelayedAction{
		DelayMS:     8000,
		RunEvenDead: true,
		Run: func() ActionResult {
			s.mu.Lock()
			var ex, ey int16
			var objID uint32
			found := false
			kept := s.fieldOrbs[:0]
			for _, o := range s.fieldOrbs {
				if o.id == oid {
					found = true
					ex, ey = o.posAt(time.Now().UnixMilli())
					objID = o.objID
					continue
				}
				kept = append(kept, o)
			}
			s.fieldOrbs = kept
			s.mu.Unlock()
			if !found {
				return ActionResult{}
			}
			var objs []ObjectEvent
			if objID != 0 {
				objs = []ObjectEvent{{Remove: true, ObjectID: objID, ObjectKind: 5}}
			}
			return ActionResult{
				Objects: objs,
				Skills:  []SkillEvent{{Template: smySkillOrbEx, StartX: ex, StartY: ey, DestX: ex, DestY: ey}},
				AreaHits: []AreaHitEvent{{
					Shape:       "circle",
					Template:    smySkillOrbEx,
					StartX:      ex,
					StartY:      ey,
					DestX:       ex,
					DestY:       ey,
					Radius:      96,
					ExactCenter: true,
					School:      "energy",
					DamageMult:  1.83,
				}},
			}
		},
	}
	return obj, del
}

func (s *SimayiBehavior) buildOrbPushStepLocked(ctx *ActorContext, orb *smyFieldOrb, pushGen, castAliveEpoch uint64, prevMS, finishMS int64, hits map[uint32]bool) DelayedAction {
	now := time.Now().UnixMilli()
	stepMS := int(finishMS - now)
	if stepMS > 20 {
		stepMS = 20
	}
	if stepMS < 1 {
		stepMS = 1
	}
	return DelayedAction{
		DelayMS:     stepMS,
		RunEvenDead: true,
		RunEx: func(dctx *DelayedContext) ActionResult {
			curNow := time.Now().UnixMilli()
			s.mu.Lock()
			aliveOrb := false
			for _, o := range s.fieldOrbs {
				if o == orb && o.pushGen == pushGen {
					aliveOrb = true
					break
				}
			}
			if !aliveOrb {
				s.mu.Unlock()
				return ActionResult{}
			}
			sx, sy := orb.posAt(prevMS)
			ex, ey := orb.posAt(curNow)

			var areas []AreaHitEvent
			var objs []ObjectEvent
			var delayed []DelayedAction
			var cdPcts []CooldownPctEvent
			var cds []CooldownEvent

			if dctx != nil {
				for _, a := range dctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp || hits[a.ID] {
						continue
					}
					hit, _ := SegmentCircleContact(float64(sx), float64(sy), float64(ex), float64(ey), float64(a.X), float64(a.Y), HitboxRadius)
					if !hit {
						continue
					}
					hits[a.ID] = true
					areas = append(areas, AreaHitEvent{
						Shape:       "circle",
						Template:    373420,
						TargetID:    a.ID,
						StartX:      a.X,
						StartY:      a.Y,
						DestX:       a.X,
						DestY:       a.Y,
						Radius:      10,
						ExactCenter: true,
						School:      "energy",
						DamageMult:  2.04,
						OnHitBuffs:  []uint32{smyBuffRLift},
					})
					if !s.dead && s.aliveEpoch == castAliveEpoch {
						if s.eNextChargeMS > curNow {
							s.eNextChargeMS = curNow + int64(math.Round(float64(s.eNextChargeMS-curNow)*0.9))
						}
						if s.rNextChargeMS > curNow {
							s.rNextChargeMS = curNow + int64(math.Round(float64(s.rNextChargeMS-curNow)*0.9))
						}
						cdPcts = append(cdPcts,
							CooldownPctEvent{SlotNo: 1, SkillID: smySkillE, Factor: 0.9},
							CooldownPctEvent{SlotNo: 2, SkillID: s.spaceSkillLocked(), Factor: 0.9},
							CooldownPctEvent{SlotNo: 10, SkillID: smySkillR, Factor: 0.9},
						)
						cds = append(cds,
							CooldownEvent{SlotNo: 1, SkillID: smySkillE, CooldownMS: 0, HasCount: true, Count: int8(s.eCount), NextChargeMS: uint64(s.eNextChargeMS)},
							CooldownEvent{SlotNo: 10, SkillID: smySkillR, CooldownMS: 0, HasCount: true, Count: int8(s.rCount), NextChargeMS: uint64(s.rNextChargeMS)},
						)
					}
					newObj, newDel := s.spawnOrbLocked(ctx, a.X, a.Y, curNow)
					objs = append(objs, newObj)
					delayed = append(delayed, newDel)
				}
			}

			done := curNow >= finishMS || !orb.moving
			if done {
				orb.x, orb.y = ex, ey
				orb.moving = false
			} else {
				delayed = append(delayed, s.buildOrbPushStepLocked(ctx, orb, pushGen, castAliveEpoch, curNow, finishMS, hits))
			}
			s.mu.Unlock()

			return ActionResult{
				AreaHits:     areas,
				Objects:      objs,
				Delayed:      delayed,
				CooldownPcts: cdPcts,
				Cooldowns:    cds,
			}
		},
	}
}

func (s *SimayiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	aliveEpoch := s.aliveEpoch
	if ctx.CDRPct > 0 {
		s.cdrPct = ctx.CDRPct
	}

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: smyBasicAttack, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}},
			Fires: []FireEvent{{
				Template:   smyBasicAttack,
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
		if s.eCount <= 0 {
			return ActionResult{}
		}
		s.eCount--
		if s.eNextChargeMS == 0 {
			s.eNextChargeMS = now + smyScaleCD(6000, s.cdrPct)
		}
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      smySkillE,
				CooldownMS:   2000,
				HasCount:     true,
				Count:        int8(s.eCount),
				NextChargeMS: uint64(s.eNextChargeMS),
			}},
			Objects: []ObjectEvent{
				{Template: smySkillE, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 950},
				{Template: smyObjE2, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 300},
			},
			Delayed: []DelayedAction{{
				DelayMS:     300,
				RunEvenDead: true,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					curNow := time.Now().UnixMilli()
					obj, orbDel := s.spawnOrbLocked(ctx, px, py, curNow)
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:       "circle",
							Template:    smySkillE,
							StartX:      px,
							StartY:      py,
							DestX:       px,
							DestY:       py,
							Radius:      108,
							ExactCenter: true,
							School:      "energy",
							DamageMult:  1.83,
						}},
						Objects: []ObjectEvent{obj},
						Delayed: []DelayedAction{orbDel},
					}
				},
			}},
		}

	case 2:
		if targetID == 0 {
			return ActionResult{}
		}
		tx, ty := destX, destY
		if ctx.Actors != nil || ctx.NPCs != nil {
			var found *ActorPosSnapshot
			for i := range ctx.Actors {
				if ctx.Actors[i].ID == targetID {
					found = &ctx.Actors[i]
					break
				}
			}
			if found == nil {
				for i := range ctx.NPCs {
					if ctx.NPCs[i].ID == targetID {
						found = &ctx.NPCs[i]
						break
					}
				}
			}
			if found == nil || !found.Alive || found.Camp == ctx.Camp {
				return ActionResult{}
			}
			if math.Hypot(float64(found.X-ctx.PosX), float64(found.Y-ctx.PosY)) > 720 {
				return ActionResult{}
			}
			tx, ty = found.X, found.Y
		} else if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 720 {
			return ActionResult{}
		}

		s.volleyHits = make(map[uint32]smyVolleyHit)
		s.volleyAliveEpoch = aliveEpoch
		count := s.orbCount
		tpl := smySkillSpace
		if count > 0 {
			tpl = 373310 + uint32(count)*10
		}

		var fires []FireEvent
		var delayed []DelayedAction
		for i := 0; i < count; i++ {
			if i == 0 {
				fires = append(fires, FireEvent{
					Template:         tpl,
					StartX:           ctx.PosX,
					StartY:           ctx.PosY,
					DestX:            tx,
					DestY:            ty,
					Speed:            800,
					DamageMult:       1.0,
					SkipDirectDamage: true,
					School:           "energy",
					TargetID:         targetID,
					ThroughWalls:     true,
				})
			} else {
				delayed = append(delayed, DelayedAction{
					DelayMS: 500 * i,
					RunEx: func(dctx *DelayedContext) ActionResult {
						s.mu.Lock()
						if s.dead || s.aliveEpoch != aliveEpoch {
							s.mu.Unlock()
							return ActionResult{}
						}
						s.mu.Unlock()
						if dctx != nil && dctx.IsTargetAlive != nil && !dctx.IsTargetAlive(targetID) {
							return ActionResult{}
						}
						sx, sy := ctx.PosX, ctx.PosY
						dx, dy := tx, ty
						if dctx != nil {
							sx, sy = dctx.PosX, dctx.PosY
							for _, a := range dctx.Actors {
								if a.ID == targetID && a.Alive {
									dx, dy = a.X, a.Y
									break
								}
							}
						}
						return ActionResult{
							Fires: []FireEvent{{
								Template:         tpl,
								StartX:           sx,
								StartY:           sy,
								DestX:            dx,
								DestY:            dy,
								Speed:            800,
								DamageMult:       1.0,
								SkipDirectDamage: true,
								School:           "energy",
								TargetID:         targetID,
								ThroughWalls:     true,
							}},
						}
					},
				})
			}
		}

		var removeObjs []ObjectEvent
		for _, o := range s.fieldOrbs {
			if o.endMS <= now {
				continue
			}
			ox, oy := o.posAt(now)
			fires = append(fires, FireEvent{
				Template:         smyBulletOrb,
				StartX:           ox,
				StartY:           oy,
				DestX:            tx,
				DestY:            ty,
				Speed:            800,
				DamageMult:       1.0,
				SkipDirectDamage: true,
				School:           "energy",
				TargetID:         targetID,
				ThroughWalls:     true,
			})
			if o.objID != 0 {
				removeObjs = append(removeObjs, ObjectEvent{Remove: true, ObjectID: o.objID, ObjectKind: 5})
			}
		}
		s.fieldOrbs = nil

		resetRes := s.setOrbsLocked(ctx.ActorID, 0, true)
		buffs := append(resetRes.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 373330, Stacks: 1, DurationMS: 1000},
			BuffEvent{TargetID: targetID, TemplateID: smySkillSpace, Stacks: 1, DurationMS: 800},
			BuffEvent{TargetID: targetID, TemplateID: 373350, Stacks: 1, DurationMS: 500},
		)
		if count >= 2 {
			visTpl := uint32(373106)
			if count == 3 {
				visTpl = 373105
				delayed = append(delayed, DelayedAction{
					DelayMS: 500,
					Run: func() ActionResult {
						s.mu.Lock()
						ok := !s.dead && s.aliveEpoch == aliveEpoch
						s.mu.Unlock()
						if !ok {
							return ActionResult{}
						}
						return ActionResult{
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: 373106, Stacks: 1, DurationMS: 500}},
						}
					},
				})
			}
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: visTpl, Stacks: 1, DurationMS: 500})
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: tpl, TargetID: targetID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: smySkillSpace, CooldownMS: 20000}},
			Fires:     fires,
			Objects:   removeObjs,
			Buffs:     buffs,
			SlotSwaps: resetRes.SlotSwaps,
			Delayed:   delayed,
		}

	case 3, 10:
		if (ctx.PosX == destX && ctx.PosY == destY) || s.rCount <= 0 {
			return ActionResult{}
		}
		s.rCount--
		if s.rNextChargeMS == 0 {
			s.rNextChargeMS = now + smyScaleCD(8000, s.cdrPct)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 384, false)

		areas := []AreaHitEvent{{
			Shape:        "cone",
			Template:     smySkillR,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Radius:       384,
			AngleDeg:     45,
			ExactCenter:  true,
			School:       "energy",
			DamageMult:   1.83,
			OnHitBuffs:   []uint32{smyBuffRSlow},
			PushTargets:  true,
			PushDist:     168,
			PushRadial:   true,
			PushSpeed:    504,
			PushMoveType: 1,
		}}

		// Snapshot orbs in cone before any contact-created orbs can join
		baseAngle := math.Atan2(float64(ty-ctx.PosY), float64(tx-ctx.PosX))
		var moves []MoveEvent
		var delayed []DelayedAction
		for _, o := range s.fieldOrbs {
			if o.endMS <= now {
				continue
			}
			ox, oy := o.posAt(now)
			dx := float64(ox - ctx.PosX)
			dy := float64(oy - ctx.PosY)
			dist := math.Hypot(dx, dy)
			if dist > 384 {
				continue
			}
			ang := math.Atan2(dy, dx) - baseAngle
			for ang > math.Pi {
				ang -= 2 * math.Pi
			}
			for ang < -math.Pi {
				ang += 2 * math.Pi
			}
			if math.Abs(ang) <= (22.5 * math.Pi / 180.0) {
				ex, ey := Aimed(ctx.PosX, ctx.PosY, ox, oy, int16(math.Round(dist+480)), true)
				o.pushGen++
				o.startX, o.startY = ox, oy
				o.endX, o.endY = ex, ey
				o.moveStartMS = now
				o.moveEndMS = now + 500
				o.moving = true
				if o.objID != 0 {
					moves = append(moves, MoveEvent{
						TargetID: o.objID,
						DestX:    ex,
						DestY:    ey,
						Speed:    960,
						MoveType: 1,
					})
				}
				delayed = append(delayed, s.buildOrbPushStepLocked(ctx, o, o.pushGen, aliveEpoch, now, now+500, make(map[uint32]bool)))
			}
		}

		return ActionResult{
			Skills: []SkillEvent{{Template: smySkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
			Cooldowns: []CooldownEvent{{
				SlotNo:       10,
				SkillID:      smySkillR,
				CooldownMS:   2000,
				HasCount:     true,
				Count:        int8(s.rCount),
				NextChargeMS: uint64(s.rNextChargeMS),
			}},
			AreaHits: areas,
			Moves:    moves,
			Delayed:  delayed,
		}
	}

	return ActionResult{}
}

func (s *SimayiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != smyBulletOrb && template != 373320 && template != 373330 && template != 373340 {
		return ActionResult{}
	}
	if ctx.ShieldBlocked {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	s.mu.Lock()
	if s.volleyHits == nil {
		s.volleyHits = make(map[uint32]smyVolleyHit)
	}
	prev := s.volleyHits[targetID]
	cnt := 0
	if prev.endMS > now {
		cnt = prev.count
	}
	nextCnt := cnt + 1
	if nextCnt > 10 {
		nextCnt = 10
	}
	s.volleyHits[targetID] = smyVolleyHit{count: nextCnt, endMS: now + 1000}
	sameLife := !s.dead && s.aliveEpoch == s.volleyAliveEpoch
	s.mu.Unlock()

	mult := 1.0 + 0.5*float64(cnt)
	var buffs []BuffEvent
	if !ctx.NonTankTarget {
		buffs = make([]BuffEvent, 0, 4)
		for t := uint32(373311); t <= 373314; t++ {
			buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: t, Stacks: uint8(nextCnt), DurationMS: 1000})
		}
	}

	var healFlat int32
	if !ctx.AttackerDead && sameLife {
		enAtk := ctx.EnergyAttack
		if enAtk <= 0 && ctx.Config != nil {
			enAtk = ctx.Config.Combat.EnergyAtk
		}
		healFlat = int32(math.Round(enAtk * 0.5))
	}

	return ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:       "circle",
			Template:    template,
			TargetID:    targetID,
			StartX:      ctx.TargetX,
			StartY:      ctx.TargetY,
			DestX:       ctx.TargetX,
			DestY:       ctx.TargetY,
			Radius:      10,
			ExactCenter: true,
			School:      "energy",
			DamageMult:  mult,
		}},
		HealSelfFlat: healFlat,
		Buffs:        buffs,
	}
}
