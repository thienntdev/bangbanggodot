package game

import (
	"math"
	"sync"
	"time"
)

const (
	sgTankID uint32 = 10000081

	sgBasicAttack  uint32 = 355100
	sgPassiveID    uint32 = 355101
	sgSkillE       uint32 = 355201
	sgBuffEMark    uint32 = 355202
	sgBuffERefund  uint32 = 355204
	sgBuffECharge  uint32 = 355211
	sgSkillSpace   uint32 = 355301
	sgBuffSpLock   uint32 = 355301
	sgBuffSpHitFX  uint32 = 355305
	sgSkillR       uint32 = 355401
	sgBuffRSpeed   uint32 = 355403
	sgBuffRWeaken  uint32 = 355406
)

func init() {
	RegisterTankBehavior(sgTankID, func() ActorBehavior {
		return &SwordGodBehavior{}
	})
}

// SwordGodBehavior implements Kiem Than (10000081) matching swordgod_actions.py.
type SwordGodBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	energy         int
	lastPosX       int16
	lastPosY       int16
	posInit        bool
	walkDist       float64
	lastMoveGainMS int64
	lastGainMS     int64
	eCharges       int
	eNextChargeMS  int64
	readyUntilMS   int64
}

func (s *SwordGodBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	s.epoch++
	s.energy = 0
	s.posInit = false
	s.walkDist = 0
	s.lastMoveGainMS = 0
	s.lastGainMS = now
	s.eCharges = 3
	s.eNextChargeMS = 0
	s.readyUntilMS = 0
}

func (s *SwordGodBehavior) addEnergyLocked(delta int, now int64) int32 {
	old := s.energy
	s.energy += delta
	if s.energy < 0 {
		s.energy = 0
	} else if s.energy > 100 {
		s.energy = 100
	}
	if delta > 0 {
		s.lastGainMS = now
	}
	return int32(s.energy - old)
}

func (s *SwordGodBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if slotNo != 10 && s.readyUntilMS > now {
		return ActionResult{}
	}

	eRatio := float64(s.energy) / 100.0
	baseMult := 1.0 + 0.25*eRatio

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   sgBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				DamageMult: baseMult,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E (355201): 3 charges (6s), consume all movement energy, 50ms windup -> through-walls blade
		if s.eCharges <= 0 {
			return ActionResult{}
		}
		s.eCharges--
		if s.eNextChargeMS == 0 {
			s.eNextChargeMS = now + 6000
		}
		consumed := s.energy
		s.addEnergyLocked(-100, now)
		eMult := 1.0 + 0.50*float64(consumed)/100.0
		speed := int16(math.Round(764.0 * (1.0 + 0.50*float64(consumed)/100.0)))
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 840, false)
		s.readyUntilMS = now + 50
		ep := s.epoch

		return ActionResult{
			MPGain: -int32(consumed),
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    sgSkillE,
				CooldownMS: 2000,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: sgBuffECharge,
				Stacks:     1,
				DurationMS: 100,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != ep {
						return ActionResult{}
					}
					s.readyUntilMS = 0
					return ActionResult{
						Fires: []FireEvent{{
							Template:     sgSkillE,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        tx,
							DestY:        ty,
							Speed:        speed,
							DamageMult:   eMult,
							School:       "physical",
							ThroughWalls: true,
						}},
					}
				},
			}},
		}

	case 2:
		// Space (355301): lock enemies in 1200px, after 1500ms deal 1x (3x if E-marked) + 15% missing HP true
		ep := s.epoch
		cx, cy := ctx.PosX, ctx.PosY
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    sgSkillSpace,
				CooldownMS: 25000,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   sgSkillSpace,
				StartX:     cx,
				StartY:     cy,
				DestX:      cx,
				DestY:      cy,
				Radius:     1200,
				School:     "physical",
				DamageMult: 0,
				OnHitBuffs: []uint32{sgBuffSpLock},
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1500,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{
							{
								Shape:         "circle",
								Template:      sgSkillSpace,
								StartX:        cx,
								StartY:        cy,
								DestX:         cx,
								DestY:         cy,
								Radius:        1200,
								School:        "physical",
								DamageMult:    baseMult,
								MarkBuff:      sgBuffEMark,
								MarkBonusMult: 3.0,
								OnHitBuffs:    []uint32{sgBuffSpHitFX},
							},
							{
								Shape:            "circle",
								Template:         sgSkillSpace,
								StartX:           cx,
								StartY:           cy,
								DestX:            cx,
								DestY:            cy,
								Radius:           1200,
								School:           "true",
								TargetMissingPct: 0.15,
							},
						},
					}
				},
			}},
		}

	case 10:
		// R (355401): cleanse +50 energy + 196px sweep 1.0x + push 240px + speed burst
		gain := s.addEnergyLocked(50, now)
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 240, true)
		return ActionResult{
			CleanseCC: true,
			MPGain:    gain,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    sgSkillR,
				CooldownMS: 10000,
			}},
			Skills: []SkillEvent{{
				Template: sgSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: sgBuffRSpeed,
				Stacks:     1,
				DurationMS: 3000,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:        "circle",
				Template:     sgSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				Radius:       196,
				School:       "physical",
				DamageMult:   baseMult,
				PushTargets:  true,
				PushDestX:    px,
				PushDestY:    py,
				PushSpeed:    720,
				PushMoveType: 1,
				OnHitBuffs:   []uint32{sgBuffRWeaken},
			}},
		}
	}
	return ActionResult{}
}

func (s *SwordGodBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != sgSkillE || targetID == 0 {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	dist := math.Min(840.0, math.Hypot(float64(ctx.TargetX-ctx.PosX), float64(ctx.TargetY-ctx.PosY)))
	bonusMult := dist / 840.0
	ep := s.epoch

	var refunds []DelayedAction
	for i := 1; i <= 5; i++ {
		refunds = append(refunds, DelayedAction{
			DelayMS: i * 300,
			Run: func() ActionResult {
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.epoch != ep {
					return ActionResult{}
				}
				g := s.addEnergyLocked(5, time.Now().UnixMilli())
				return ActionResult{MPGain: g}
			},
		})
	}

	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: sgBuffEMark, Stacks: 1, DurationMS: 10000},
			{TargetID: ctx.ActorID, TemplateID: sgBuffERefund, Stacks: 1, DurationMS: 1500},
		},
		AreaHits: []AreaHitEvent{{
			Shape:      "target",
			Template:   sgSkillE,
			TargetID:   targetID,
			School:     "physical",
			DamageMult: bonusMult,
		}},
		Delayed: refunds,
	}
}

func (s *SwordGodBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	for s.eNextChargeMS != 0 && nowMs >= s.eNextChargeMS {
		if s.eCharges < 3 {
			s.eCharges++
		}
		if s.eCharges < 3 {
			s.eNextChargeMS += 6000
		} else {
			s.eNextChargeMS = 0
		}
	}

	if !s.posInit {
		s.posInit = true
		s.lastPosX, s.lastPosY = ctx.PosX, ctx.PosY
		s.lastGainMS = nowMs
		return res
	}

	stepDist := math.Hypot(float64(ctx.PosX-s.lastPosX), float64(ctx.PosY-s.lastPosY))
	s.lastPosX, s.lastPosY = ctx.PosX, ctx.PosY
	if stepDist > 0 {
		s.walkDist += stepDist
		s.lastGainMS = nowMs
		if s.walkDist >= 120 && nowMs >= s.lastMoveGainMS {
			s.walkDist -= 120
			s.lastMoveGainMS = nowMs + 1000
			res.MPGain = s.addEnergyLocked(5, nowMs)
		}
	} else if s.energy > 0 && nowMs-s.lastGainMS >= 2000 {
		s.walkDist = 0
		res.MPGain = s.addEnergyLocked(-100, nowMs)
	}
	return res
}
