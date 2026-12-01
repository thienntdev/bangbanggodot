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
	id    uint64
	x, y  int16
	endMS int64
}

func init() {
	RegisterTankBehavior(smyTankID, func() ActorBehavior {
		return &SimayiBehavior{}
	})
}

// SimayiBehavior implements Tu Ma Y (10000098) matching simayi_actions.py.
type SimayiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	eCount        int
	eNextChargeMS int64
	rCount        int
	rNextChargeMS int64

	orbCount  int
	lastOrbMS int64
	nextOrbID uint64
	fieldOrbs []smyFieldOrb

	volleyHits map[uint32]int
}

func (s *SimayiBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.epoch++
	s.eCount = 3
	s.eNextChargeMS = 0
	s.rCount = 2
	s.rNextChargeMS = 0
	s.orbCount = 0
	s.lastOrbMS = time.Now().UnixMilli()
	s.fieldOrbs = nil
	s.volleyHits = make(map[uint32]int)
}

func (s *SimayiBehavior) setOrbsLocked(actorID uint32, count int) ActionResult {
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
	spSkill := smySkillSpace
	if s.orbCount > 0 {
		spSkill = 373310 + uint32(s.orbCount)*10
	}
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: spSkill, CooldownMS: 0}},
	}
}

func (s *SimayiBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	for s.eNextChargeMS > 0 && s.eNextChargeMS <= nowMs {
		if s.eCount < 3 {
			s.eCount++
		}
		if s.eCount < 3 {
			s.eNextChargeMS += 6000
		} else {
			s.eNextChargeMS = 0
		}
	}
	for s.rNextChargeMS > 0 && s.rNextChargeMS <= nowMs {
		if s.rCount < 2 {
			s.rCount++
		}
		if s.rCount < 2 {
			s.rNextChargeMS += 8000
		} else {
			s.rNextChargeMS = 0
		}
	}

	// Prune expired field orbs
	if len(s.fieldOrbs) > 0 {
		kept := s.fieldOrbs[:0]
		for _, o := range s.fieldOrbs {
			if o.endMS > nowMs {
				kept = append(kept, o)
			}
		}
		s.fieldOrbs = kept
	}

	if s.lastOrbMS == 0 {
		s.lastOrbMS = nowMs
		return ActionResult{}
	}
	if nowMs-s.lastOrbMS >= 5000 {
		s.lastOrbMS = nowMs
		if s.orbCount < 3 {
			return s.setOrbsLocked(ctx.ActorID, s.orbCount+1)
		}
	}
	return ActionResult{}
}

func (s *SimayiBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := s.setOrbsLocked(ctx.ActorID, 3)
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: 373340, CooldownMS: 0}}
	return res
}

func (s *SimayiBehavior) spawnOrbLocked(ctx *ActorContext, px, py int16, now int64, epoch uint64) (ObjectEvent, DelayedAction) {
	s.nextOrbID++
	oid := s.nextOrbID
	s.fieldOrbs = append(s.fieldOrbs, smyFieldOrb{id: oid, x: px, y: py, endMS: now + 8000})

	obj := ObjectEvent{
		Template:        smySkillE,
		PosX:            px,
		PosY:            py,
		Camp:            ctx.Camp,
		OwnerID:         ctx.ActorID,
		DestroyOnExpire: true,
		LifeMS:          8000,
	}
	del := DelayedAction{
		DelayMS: 8000,
		Run: func() ActionResult {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.epoch != epoch {
				return ActionResult{}
			}
			found := false
			kept := s.fieldOrbs[:0]
			for _, o := range s.fieldOrbs {
				if o.id == oid {
					found = true
					continue
				}
				kept = append(kept, o)
			}
			s.fieldOrbs = kept
			if !found {
				return ActionResult{}
			}
			return ActionResult{
				Skills: []SkillEvent{{Template: smySkillOrbEx, StartX: px, StartY: py, DestX: px, DestY: py}},
				AreaHits: []AreaHitEvent{{
					Shape:      "circle",
					Template:   smySkillOrbEx,
					StartX:     px,
					StartY:     py,
					DestX:      px,
					DestY:      py,
					Radius:     96,
					School:     "energy",
					DamageMult: 1.83,
				}},
			}
		},
	}
	return obj, del
}

func (s *SimayiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   smyBasicAttack,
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
		if s.eCount <= 0 {
			return ActionResult{}
		}
		s.eCount--
		if s.eNextChargeMS == 0 {
			s.eNextChargeMS = now + 6000
		}
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			BypassCooldown: s.eCount > 0,
			Cooldowns:      []CooldownEvent{{SlotNo: 1, SkillID: smySkillE, CooldownMS: 2000}},
			Objects: []ObjectEvent{
				{Template: smySkillE, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 950},
				{Template: smyObjE2, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 300},
			},
			Delayed: []DelayedAction{{
				DelayMS: 300,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != epoch {
						return ActionResult{}
					}
					obj, orbDel := s.spawnOrbLocked(ctx, px, py, time.Now().UnixMilli(), epoch)
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   smySkillE,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     108,
							School:     "energy",
							DamageMult: 1.83,
						}},
						Objects: []ObjectEvent{obj},
						Delayed: []DelayedAction{orbDel},
					}
				},
			}},
		}

	case 2:
		count := s.orbCount
		tpl := smySkillSpace
		if count > 0 {
			tpl = 373310 + uint32(count)*10
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)

		var fires []FireEvent
		var delayed []DelayedAction
		for i := 0; i < count; i++ {
			if i == 0 {
				fires = append(fires, FireEvent{
					Template:     tpl,
					StartX:       ctx.PosX,
					StartY:       ctx.PosY,
					DestX:        tx,
					DestY:        ty,
					Speed:        1500,
					DamageMult:   1.0,
					School:       "energy",
					TargetID:     targetID,
					ThroughWalls: true,
				})
			} else {
				delayed = append(delayed, DelayedAction{
					DelayMS: 500 * i,
					Run: func() ActionResult {
						return ActionResult{
							Fires: []FireEvent{{
								Template:     tpl,
								StartX:       ctx.PosX,
								StartY:       ctx.PosY,
								DestX:        tx,
								DestY:        ty,
								Speed:        1500,
								DamageMult:   1.0,
								School:       "energy",
								TargetID:     targetID,
								ThroughWalls: true,
							}},
						}
					},
				})
			}
		}

		// Launch all active field orbs toward target
		for _, o := range s.fieldOrbs {
			if o.endMS <= now {
				continue
			}
			fires = append(fires, FireEvent{
				Template:     smyBulletOrb,
				StartX:       o.x,
				StartY:       o.y,
				DestX:        tx,
				DestY:        ty,
				Speed:        1500,
				DamageMult:   1.0,
				School:       "energy",
				TargetID:     targetID,
				ThroughWalls: true,
			})
		}
		s.fieldOrbs = nil

		resetRes := s.setOrbsLocked(ctx.ActorID, 0)
		buffs := append(resetRes.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 373330, Stacks: 1, DurationMS: 1000},
		)
		if targetID != 0 {
			buffs = append(buffs,
				BuffEvent{TargetID: targetID, TemplateID: smySkillSpace, Stacks: 1, DurationMS: 800},
				BuffEvent{TargetID: targetID, TemplateID: 373350, Stacks: 1, DurationMS: 500},
			)
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: tpl, TargetID: targetID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: smySkillSpace, CooldownMS: 20000}},
			Fires:     fires,
			Buffs:     buffs,
			SlotSwaps: resetRes.SlotSwaps,
			Delayed:   delayed,
		}

	case 10:
		if s.rCount <= 0 {
			return ActionResult{}
		}
		s.rCount--
		if s.rNextChargeMS == 0 {
			s.rNextChargeMS = now + 8000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 384, false)
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 168, true)

		areas := []AreaHitEvent{{
			Shape:        "cone",
			Template:     smySkillR,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Radius:       384,
			AngleDeg:     45,
			School:       "energy",
			DamageMult:   1.83,
			OnHitBuffs:   []uint32{smyBuffRSlow},
			PushTargets:  true,
			PushDestX:    px,
			PushDestY:    py,
			PushSpeed:    504,
			PushMoveType: 1,
		}}

		// Check if any field orbs lie in the cone and push them 480px
		baseAngle := math.Atan2(float64(ty-ctx.PosY), float64(tx-ctx.PosX))
		for i := range s.fieldOrbs {
			o := &s.fieldOrbs[i]
			if o.endMS <= now {
				continue
			}
			dx := float64(o.x - ctx.PosX)
			dy := float64(o.y - ctx.PosY)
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
				ox, oy := o.x, o.y
				ex, ey := Aimed(ox, oy, destX, destY, 480, true)
				o.x, o.y = ex, ey
				areas = append(areas, AreaHitEvent{
					Shape:      "rect",
					Template:   smySkillR,
					StartX:     ox,
					StartY:     oy,
					DestX:      ex,
					DestY:      ey,
					Radius:     480,
					HalfWidth:  48,
					School:     "energy",
					DamageMult: 2.04,
					OnHitBuffs: []uint32{smyBuffRLift},
				})
			}
		}

		return ActionResult{
			BypassCooldown: s.rCount > 0,
			Skills:         []SkillEvent{{Template: smySkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
			Cooldowns:      []CooldownEvent{{SlotNo: 10, SkillID: smySkillR, CooldownMS: 2000}},
			AreaHits:       areas,
		}
	}

	return ActionResult{}
}

func (s *SimayiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != smyBulletOrb && template != 373320 && template != 373330 && template != 373340 {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.volleyHits == nil {
		s.volleyHits = make(map[uint32]int)
	}
	cnt := s.volleyHits[targetID]
	if cnt < 10 {
		s.volleyHits[targetID] = cnt + 1
	}

	var healFrac float64
	if ctx.Config != nil && ctx.Config.HP > 0 {
		healFrac = (float64(ctx.Config.Combat.EnergyAtk) * 0.5) / float64(ctx.Config.HP)
	}
	buffs := make([]BuffEvent, 0, 4)
	for t := uint32(373311); t <= 373314; t++ {
		buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: t, Stacks: uint8(cnt + 1), DurationMS: 1000})
	}
	return ActionResult{
		HealSelfMaxPct: healFrac,
		Buffs:          buffs,
	}
}
