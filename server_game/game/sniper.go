package game

import (
	"math"
	"sync"
	"time"
)

const (
	snTankID uint32 = 10000101

	snBasicNormal uint32 = 376100
	snBasicAimed  uint32 = 376151

	snBuffCamo    uint32 = 376111
	snBuffCamoSpd uint32 = 376112
	snBuffReveal  uint32 = 376121
	snBuffAimStk  uint32 = 376141
	snBuffAimed   uint32 = 376142
	snBuffAimCD   uint32 = 376143

	snSkillE    uint32 = 376201
	snBuffEPush uint32 = 376202
	snBuffESpd  uint32 = 376203
	snBuffEStun uint32 = 376210

	snSkillSpace uint32 = 376301
	snShot1      uint32 = 376310
	snShot2      uint32 = 376320
	snShot3      uint32 = 376330

	snSkillR    uint32 = 376401
	snObjRBlast uint32 = 376402
	snBuffRSlow uint32 = 376404
	snBuffRMark uint32 = 376410
	snBuffRProc uint32 = 376412
)

var snShots = [3]uint32{snShot1, snShot2, snShot3}
var snSpaceBuffs = []uint32{376301, 376302, 376303, 376304, 376305, 376306}

type snTrap struct {
	id        uint64
	objID     uint32
	x, y      int16
	endMS     int64
	triggered bool
}

func init() {
	RegisterTankBehavior(snTankID, func() ActorBehavior {
		return &SniperBehavior{}
	})
}

// SniperBehavior implements Sniper (10000101) matching sniper_actions.py + XML.
type SniperBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	dead              bool
	lastX             int16
	lastY             int16
	posInit           bool
	aimBeginMS        int64
	aimStackMS        int64
	aimStacks         uint8
	aimedActive       bool
	readySkill        uint32
	readyEpoch        uint64
	combatEndMS       int64
	concealed         bool
	specialActive     bool
	specialIdx        int
	nextSpecialShotMS int64
	eCastAimed        bool
	eStartX           int16
	eStartY           int16

	nextTrapID uint64
	traps      []*snTrap
	rMarks     map[uint32]int64
}

func (s *SniperBehavior) resetStateLocked(posX, posY int16, now int64) {
	s.epoch++
	s.dead = false
	s.lastX, s.lastY = posX, posY
	s.posInit = true
	s.aimBeginMS = now
	s.aimStackMS = now + 2000
	s.aimStacks = 0
	s.aimedActive = false
	s.readySkill = 0
	s.combatEndMS = 0
	s.concealed = true
	s.specialActive = false
	s.specialIdx = 0
	s.nextSpecialShotMS = 0
	if s.rMarks == nil {
		s.rMarks = make(map[uint32]int64)
	}
}

func (s *SniperBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetStateLocked(ctx.PosX, ctx.PosY, time.Now().UnixMilli())
}

func (s *SniperBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetStateLocked(ctx.PosX, ctx.PosY, time.Now().UnixMilli())
	buffs := make([]BuffEvent, 0, 9)
	for tpl := uint32(376101); tpl <= 376107; tpl++ {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tpl, Stacks: 1})
	}
	buffs = append(buffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffCamo, Stacks: 1},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffCamoSpd, Stacks: 1},
	)
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: snBasicNormal, CooldownMS: 0, PreserveCooldown: true}},
	}
}

func (s *SniperBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.dead && s.readySkill != 0
}

func (s *SniperBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dead {
		return ActionResult{}
	}

	var res ActionResult
	if !s.posInit {
		s.lastX, s.lastY = ctx.PosX, ctx.PosY
		s.posInit = true
		s.aimBeginMS = nowMs
		s.aimStackMS = nowMs + 2000
	}

	if ctx.PosX != s.lastX || ctx.PosY != s.lastY {
		hadStacks := s.aimStacks > 0
		s.lastX, s.lastY = ctx.PosX, ctx.PosY
		s.aimBeginMS = nowMs
		s.aimStackMS = nowMs + 2000
		s.aimStacks = 0
		if s.aimedActive || hadStacks {
			if s.aimedActive {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: snBuffAimed})
				if !s.specialActive {
					res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: snBasicNormal, CooldownMS: 0, PreserveCooldown: true})
				}
			}
			s.aimedActive = false
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: snBuffAimStk})
		}
	} else {
		if !s.specialActive && !s.aimedActive && nowMs >= s.aimBeginMS+1500 {
			s.aimedActive = true
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffAimed, Stacks: 1})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: snBasicAimed, CooldownMS: 0, PreserveCooldown: true})
		}
		if nowMs >= s.aimStackMS {
			add := uint8(1 + (nowMs-s.aimStackMS)/500)
			s.aimStackMS += 500 * int64(add)
			if s.aimStacks+add > 10 {
				s.aimStacks = 10
			} else {
				s.aimStacks += add
			}
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffAimStk, Stacks: s.aimStacks})
		}
	}

	if s.specialActive || nowMs < s.combatEndMS {
		if s.concealed {
			s.concealed = false
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: snBuffCamo},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: snBuffCamoSpd},
			)
		}
	} else if !s.concealed {
		s.concealed = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffCamo, Stacks: 1},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffCamoSpd, Stacks: 1},
		)
	}

	// Poll active R mines every tick (20ms)
	if len(s.traps) > 0 {
		kept := s.traps[:0]
		for _, tr := range s.traps {
			if tr.triggered {
				continue
			}
			if nowMs >= tr.endMS {
				if tr.objID != 0 {
					res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: tr.objID})
				}
				continue
			}
			hit := false
			for _, a := range ctx.Actors {
				if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
					continue
				}
				if math.Hypot(float64(a.X-tr.x), float64(a.Y-tr.y)) <= 96 {
					hit = true
					break
				}
			}
			if hit {
				tr.triggered = true
				if tr.objID != 0 {
					res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: tr.objID})
				}
				res.Objects = append(res.Objects, ObjectEvent{
					Template:        snObjRBlast,
					PosX:            tr.x,
					PosY:            tr.y,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					DestroyOnExpire: true,
					LifeMS:          1000,
				})
				for _, a := range ctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp {
						continue
					}
					if math.Hypot(float64(a.X-tr.x), float64(a.Y-tr.y)) <= 120 {
						res.Buffs = append(res.Buffs, BuffEvent{TargetID: a.ID, TemplateID: snBuffRSlow, Stacks: 1, DurationMS: 2000})
					}
				}
				tx, ty := tr.x, tr.y
				res.Delayed = append(res.Delayed, DelayedAction{
					DelayMS:     1000,
					RunEvenDead: true,
					Run: func() ActionResult {
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:                    "circle",
								Template:                 snSkillR,
								StartX:                   tx,
								StartY:                   ty,
								DestX:                    tx,
								DestY:                    ty,
								Radius:                   120,
								ExactCenter:              true,
								SkipStructures:           true,
								School:                   "physical",
								DamageMult:               2.05,
								RequireHPLossForCallback: true,
								OnAreaHitTargets:         s.makeMarkCallback(ctx.ActorID),
							}},
						}
					},
				})
				continue
			}
			kept = append(kept, tr)
		}
		s.traps = kept
	}

	return res
}

func (s *SniperBehavior) activityBuffsLocked(actorID uint32, now int64) []BuffEvent {
	s.combatEndMS = now + 2000
	s.concealed = false
	return []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: snBuffCamo},
		{Remove: true, TargetID: actorID, TemplateID: snBuffCamoSpd},
		{TargetID: actorID, TemplateID: snBuffReveal, Stacks: 1, DurationMS: 2000},
	}
}

func (s *SniperBehavior) endSpecialLocked(actorID uint32) ActionResult {
	s.specialActive = false
	s.specialIdx = 0
	var buffs []BuffEvent
	for _, bid := range snSpaceBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: bid})
	}
	return ActionResult{
		Buffs:     buffs,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: snBasicNormal, CooldownMS: 0, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: snSkillSpace, CooldownMS: 15000}},
	}
}

func (s *SniperBehavior) markTargetLocked(targetID uint32, now int64) ActionResult {
	if s.rMarks == nil {
		s.rMarks = make(map[uint32]int64)
	}
	var out ActionResult
	if exp, ok := s.rMarks[targetID]; ok && exp > now {
		out.Buffs = append(out.Buffs,
			BuffEvent{Remove: true, TargetID: targetID, TemplateID: snBuffRMark},
			BuffEvent{TargetID: targetID, TemplateID: snBuffRProc, Stacks: 1, DurationMS: 400},
		)
		out.AreaHits = append(out.AreaHits, AreaHitEvent{
			Shape:          "circle",
			Template:       376410,
			TargetID:       targetID,
			Radius:         10,
			ExactCenter:    true,
			SkipStructures: true,
			School:         "true",
			DamageMult:     1.0,
		})
	}
	s.rMarks[targetID] = now + 3000
	out.Buffs = append(out.Buffs, BuffEvent{TargetID: targetID, TemplateID: snBuffRMark, Stacks: 1, DurationMS: 3000})
	return out
}

func (s *SniperBehavior) makeMarkCallback(casterID uint32, extraBuffs ...uint32) func(hitTargets []uint32) ActionResult {
	return func(hitTargets []uint32) ActionResult {
		if len(hitTargets) == 0 {
			return ActionResult{}
		}
		now := time.Now().UnixMilli()
		s.mu.Lock()
		defer s.mu.Unlock()
		var out ActionResult
		for _, tid := range hitTargets {
			r := s.markTargetLocked(tid, now)
			out.Buffs = append(out.Buffs, r.Buffs...)
			out.AreaHits = append(out.AreaHits, r.AreaHits...)
			for _, bid := range extraBuffs {
				dur := uint32(2000)
				if bid == 376312 || bid == 376321 {
					dur = 400
				}
				out.Buffs = append(out.Buffs, BuffEvent{TargetID: tid, TemplateID: bid, Stacks: 1, DurationMS: dur})
			}
		}
		return out
	}
}

func (s *SniperBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dead || s.readySkill != 0 {
		return ActionResult{}
	}
	if ctx.SlotOnCD && !(slotNo == 0 && s.specialActive) {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	epoch := s.epoch

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		if s.specialActive {
			if now < s.nextSpecialShotMS {
				return ActionResult{}
			}
			buffs := s.activityBuffsLocked(ctx.ActorID, now)
			idx := s.specialIdx
			skill := snShots[idx]
			windup := 50
			if idx == 2 {
				windup = 100
			}
			sx, sy := ctx.PosX, ctx.PosY
			s.readySkill = skill
			s.readyEpoch++
			rEpoch := s.readyEpoch
			s.nextSpecialShotMS = now + 1250

			var res ActionResult
			res.BypassCooldown = true
			cdSkill := snBasicNormal
			if idx != 2 {
				cdSkill = snShots[idx+1]
			}
			res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: cdSkill, CooldownMS: 1250, ExactCooldown: true}}
			res.Skills = []SkillEvent{{Template: skill, StartX: sx, StartY: sy, DestX: destX, DestY: destY, Ready: 1}}

			buffs = append(buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: 376313, Stacks: 1, DurationMS: 1250},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: 376301 + uint32(idx)},
			)
			if idx == 2 {
				endRes := s.endSpecialLocked(ctx.ActorID)
				buffs = append(buffs, endRes.Buffs...)
				res.SlotSwaps = endRes.SlotSwaps
				res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			} else {
				s.specialIdx++
				buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: 376302 + uint32(idx), Stacks: 1})
				res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: snShots[s.specialIdx], CooldownMS: 0, PreserveCooldown: true}}
				if idx == 1 {
					res.Delayed = append(res.Delayed, DelayedAction{
						DelayMS: 3000,
						Run: func() ActionResult {
							s.mu.Lock()
							defer s.mu.Unlock()
							if s.dead || s.epoch != epoch || !s.specialActive || s.specialIdx != 2 {
								return ActionResult{}
							}
							return s.endSpecialLocked(ctx.ActorID)
						},
					})
				}
			}
			res.Buffs = buffs
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: windup,
				RunEx: func(dctx *DelayedContext) ActionResult {
					s.mu.Lock()
					if s.dead || s.epoch != epoch || s.readyEpoch != rEpoch || s.readySkill != skill {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.readySkill = 0
					s.mu.Unlock()
					if dctx != nil && dctx.Controlled {
						return ActionResult{}
					}
					curX, curY := sx, sy
					if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
						curX, curY = dctx.PosX, dctx.PosY
					}
					if skill == snShot3 {
						tx, ty := Aimed(curX, curY, destX, destY, 960, true)
						return ActionResult{
							Skills: []SkillEvent{{Template: snShot3, StartX: curX, StartY: curY, DestX: tx, DestY: ty}},
							AreaHits: []AreaHitEvent{{
								Shape:                    "rect",
								Template:                 snShot3,
								StartX:                   curX,
								StartY:                   curY,
								DestX:                    tx,
								DestY:                    ty,
								Radius:                   960,
								HalfWidth:                48,
								ExactCenter:              true,
								SkipStructures:           true,
								BlockedByDynamicWater:    true,
								School:                   "physical",
								DamageMult:               3.5,
								RequireHPLossForCallback: true,
								OnAreaHitTargets:         s.makeMarkCallback(ctx.ActorID, 376312, 376421),
							}},
						}
					}
					tx, ty := Aimed(curX, curY, destX, destY, 960, false)
					mult := 2.5
					skipDmg := false
					if skill == snShot2 {
						mult = 0
						skipDmg = true
					}
					return ActionResult{
						Fires: []FireEvent{{
							Template:         skill,
							StartX:           curX,
							StartY:           curY,
							DestX:            tx,
							DestY:            ty,
							Speed:            2400,
							DamageMult:       mult,
							SkipDirectDamage: skipDmg,
							SkipStructures:   true,
							School:           "physical",
							ThroughWalls:     true,
						}},
					}
				},
			})
			return res
		}

		buffs := s.activityBuffsLocked(ctx.ActorID, now)
		isAimed := s.aimedActive
		tpl := snBasicNormal
		rng := int16(480)
		spd := int16(800)
		mult := 1.0
		if isAimed {
			tpl = snBasicAimed
			rng = 960
			spd = 1600
			mult = 2.0
			s.aimedActive = false
			s.aimBeginMS = now
			buffs = append(buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: snBuffAimed},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffAimCD, Stacks: 1, DurationMS: 1000},
			)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, rng, false)
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       snBasicNormal,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Buffs: buffs,
			Fires: []FireEvent{{
				Template:   tpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      spd,
				DamageMult: mult,
				School:     "physical",
				Basic:      true,
			}},
		}
		if isAimed {
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: snBasicNormal, CooldownMS: 0, PreserveCooldown: true}}
		}
		return res

	case 1:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		buffs := s.activityBuffsLocked(ctx.ActorID, now)
		s.eCastAimed = s.aimedActive || s.specialActive
		s.eStartX, s.eStartY = ctx.PosX, ctx.PosY
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: snSkillE, CooldownMS: 6000}},
			Buffs:     buffs,
			Fires: []FireEvent{{
				Template:     snSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1200,
				DamageMult:   1.75,
				School:       "physical",
				ThroughWalls: true,
			}},
		}

	case 2:
		if s.specialActive {
			return ActionResult{}
		}
		buffs := s.activityBuffsLocked(ctx.ActorID, now)
		s.specialActive = true
		s.specialIdx = 0
		s.nextSpecialShotMS = 0
		s.aimedActive = false
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: snBuffAimed})
		for _, bid := range []uint32{376301, 376304, 376305, 376306} {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1})
		}
		return ActionResult{
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: snShot1, CooldownMS: 0, KeepServerCooldown: true}},
		}

	case 3, 10:
		buffs := s.activityBuffsLocked(ctx.ActorID, now)
		px, py := ctx.PosX, ctx.PosY
		s.readySkill = snSkillR
		s.readyEpoch++
		rEpoch := s.readyEpoch
		return ActionResult{
			Skills:    []SkillEvent{{Template: snSkillR, StartX: px, StartY: py, DestX: px, DestY: py, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: snSkillR, CooldownMS: 8000}},
			Buffs:     buffs,
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(dctx *DelayedContext) ActionResult {
					s.mu.Lock()
					if s.dead || s.epoch != epoch || s.readyEpoch != rEpoch || s.readySkill != snSkillR {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.readySkill = 0
					if dctx != nil && dctx.Controlled {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.nextTrapID++
					tr := &snTrap{
						id:    s.nextTrapID,
						x:     px,
						y:     py,
						endMS: time.Now().UnixMilli() + 15000,
					}
					s.traps = append(s.traps, tr)
					s.mu.Unlock()
					return ActionResult{
						Objects: []ObjectEvent{{
							Template: snSkillR,
							PosX:     px,
							PosY:     py,
							Camp:     ctx.Camp,
							OwnerID:  ctx.ActorID,
							LifeMS:   15000,
							OnSpawned: func(oid uint32) {
								s.mu.Lock()
								tr.objID = oid
								s.mu.Unlock()
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (s *SniperBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx.ShieldBlocked {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()

	switch template {
	case snBasicAimed:
		res := ActionResult{
			Buffs: []BuffEvent{{TargetID: targetID, TemplateID: 376321, Stacks: 1, DurationMS: 400}},
		}
		if !ctx.AttackerDead {
			res.CooldownPcts = []CooldownPctEvent{{SlotNo: 2, SkillID: snSkillSpace, Factor: 0.85}}
		}
		return res

	case snSkillE:
		s.mu.Lock()
		aimedCast := s.eCastAimed
		sx, sy := s.eStartX, s.eStartY
		markRes := s.markTargetLocked(targetID, now)
		sameLife := !s.dead
		s.mu.Unlock()

		var buffs []BuffEvent
		buffs = append(buffs, markRes.Buffs...)
		if !aimedCast && sameLife && !ctx.AttackerDead {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: snBuffESpd, Stacks: 1, DurationMS: 2000})
		}
		return ActionResult{
			Buffs: buffs,
			AreaHits: append(markRes.AreaHits, AreaHitEvent{
				Shape:        "circle",
				Template:     snSkillE,
				TargetID:     targetID,
				StartX:       sx,
				StartY:       sy,
				DestX:        ctx.TargetX,
				DestY:        ctx.TargetY,
				Radius:       10,
				ExactCenter:  true,
				NoDamage:     true,
				OnHitBuffs:   []uint32{snBuffEPush},
				PushTargets:  true,
				PushDist:     240,
				PushSpeed:    720,
				PushMoveType: 1,
				WallSlamBuff: snBuffEStun,
			}),
		}

	case snShot1:
		s.mu.Lock()
		markRes := s.markTargetLocked(targetID, now)
		s.mu.Unlock()
		buffs := append(markRes.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: 376311, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: targetID, TemplateID: 376312, Stacks: 1, DurationMS: 400},
			BuffEvent{TargetID: targetID, TemplateID: 376421, Stacks: 1, DurationMS: 2000},
		)
		return ActionResult{
			Buffs:    buffs,
			AreaHits: markRes.AreaHits,
		}

	case snShot2:
		bx, by := ctx.HitX, ctx.HitY
		if bx == 0 && by == 0 {
			bx, by = ctx.TargetX, ctx.TargetY
		}
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:                    "circle",
				Template:                 snShot2,
				StartX:                   bx,
				StartY:                   by,
				DestX:                    bx,
				DestY:                    by,
				Radius:                   120,
				ExactCenter:              true,
				SkipStructures:           true,
				School:                   "physical",
				DamageMult:               3.0,
				RequireHPLossForCallback: true,
				OnAreaHitTargets:         s.makeMarkCallback(ctx.ActorID, 376321, 376421),
			}},
		}
	}
	return ActionResult{}
}

func (s *SniperBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ctx.Killed && !ctx.Rescued {
		wasReady := s.readySkill
		wasSpecial := s.specialActive
		s.dead = true
		s.epoch++
		s.readySkill = 0
		s.readyEpoch++
		s.aimedActive = false
		s.specialActive = false
		s.specialIdx = 0

		var out ActionResult
		if wasReady != 0 {
			out.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: wasReady}}
		}
		if wasSpecial {
			endRes := s.endSpecialLocked(ctx.ActorID)
			out.Buffs = append(out.Buffs, endRes.Buffs...)
			out.SlotSwaps = endRes.SlotSwaps
			out.Cooldowns = endRes.Cooldowns
		}
		return out
	}

	var out ActionResult
	if ctx.Controlled && s.readySkill != 0 {
		wasReady := s.readySkill
		s.readySkill = 0
		s.readyEpoch++
		out.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: wasReady}}
	}

	if damage <= 0 || s.dead {
		return out
	}
	out.Buffs = append(out.Buffs, s.activityBuffsLocked(ctx.ActorID, time.Now().UnixMilli())...)
	return out
}
