package game

import (
	"math"
	"sync"
	"time"
)

const (
	sgTankID uint32 = 10000081

	sgBasicAttack uint32 = 355100
	sgPassiveID   uint32 = 355101
	sgBuffAuraSpd uint32 = 355103
	sgSkillE      uint32 = 355201
	sgBuffEMark   uint32 = 355202
	sgBuffERefund uint32 = 355204
	sgBuffECharge uint32 = 355211
	sgSkillSpace  uint32 = 355301
	sgBuffSpLock  uint32 = 355301
	sgBuffSpHitFX uint32 = 355305
	sgSkillR      uint32 = 355401
	sgBuffRSpeed  uint32 = 355403
	sgBuffRWeaken uint32 = 355406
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
	initialized    bool
	energy         int
	lastPosX       int16
	lastPosY       int16
	posInit        bool
	walkDist       float64
	lastMoveGainMS int64
	lastGainMS     int64
	nearby         bool
	eCharges       int
	eNextChargeMS  int64
	eRechargeMS    int64
	eCastPower     float64
	eStartX        int16
	eStartY        int16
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
	s.nearby = false
	if !s.initialized {
		s.initialized = true
		s.eCharges = 3
		s.eNextChargeMS = 0
		s.eRechargeMS = 6000
	}
	s.readyUntilMS = 0
}

func (s *SwordGodBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ActionResult{
		MPGain: -100,
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: sgPassiveID,
			Stacks:     1,
			DurationMS: 0,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       1,
			SkillID:      sgSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(s.eCharges),
			NextChargeMS: uint64(s.eNextChargeMS),
		}},
	}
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
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	if slotNo != 10 && s.readyUntilMS > now {
		return ActionResult{}
	}
	if (slotNo == 0 || slotNo == 1) && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

	physAtk := ctx.PhysAttack
	if physAtk <= 0 && ctx.Config != nil {
		physAtk = ctx.Config.Combat.Attack
	}
	if physAtk <= 0 {
		physAtk = 245.0
	}

	eRatio := float64(s.energy) / 100.0
	baseMult := 1.0 + 0.25*eRatio

	switch slotNo {
	case 0:
		fireCD := uint32(900)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = uint32(ctx.FireIntervalMS)
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       sgBasicAttack,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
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
		// E (355201): 3 charges (6s*CDR), consume all movement energy, 50ms windup -> through-walls blade (ignore armor, dist-scaled)
		if s.eCharges <= 0 {
			return ActionResult{}
		}
		rechargeMS := int64(math.Round(6000.0 * (1.0 - ctx.CDRPct)))
		if rechargeMS < 1000 {
			rechargeMS = 1000
		}
		s.eRechargeMS = rechargeMS
		s.eCharges--
		if s.eNextChargeMS == 0 {
			s.eNextChargeMS = now + s.eRechargeMS
		}
		var consumed int
		var delta int32
		if ctx.IsBorrowed {
			if ctx.MP > 0 {
				consumed = int(ctx.MP)
				if consumed > 100 {
					consumed = 100
				}
			}
		} else {
			consumed = s.energy
			delta = s.addEnergyLocked(-100, now)
		}
		eMult := 1.0 + 0.50*float64(consumed)/100.0
		castPower := physAtk * eMult
		speed := int16(math.Round(764.0 * eMult))
		s.readyUntilMS = now + 50
		ep := s.epoch

		return ActionResult{
			MPGain: delta,
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       sgSkillE,
				CooldownMS:    2000,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(s.eCharges),
				NextChargeMS:  uint64(s.eNextChargeMS),
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: sgBuffECharge,
				Stacks:     1,
				DurationMS: 100,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				RunEx: func(live *DelayedContext) ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != ep {
						return ActionResult{}
					}
					s.readyUntilMS = 0
					if live != nil && live.Controlled {
						return ActionResult{}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					tx, ty := Aimed(sx, sy, destX, destY, 840, true)
					s.eCastPower = castPower
					s.eStartX = sx
					s.eStartY = sy
					return ActionResult{
						Fires: []FireEvent{{
							Template:         sgSkillE,
							StartX:           sx,
							StartY:           sy,
							DestX:            tx,
							DestY:            ty,
							Speed:            speed,
							DamageMult:       eMult,
							School:           "physical",
							ThroughWalls:     true,
							SkipDirectDamage: true,
							SkipStructures:   true,
						}},
					}
				},
			}},
		}

	case 2:
		// Space (355301): lock enemy players in 1200px ExactCenter, after 1500ms deal 1x (3x if E-marked) + 15% missing HP true
		ep := s.epoch
		cx, cy := ctx.PosX, ctx.PosY
		spacePower := physAtk * baseMult
		var lockedIDs []uint32
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    sgSkillSpace,
				CooldownMS: 25000,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    sgSkillSpace,
				StartX:      cx,
				StartY:      cy,
				DestX:       cx,
				DestY:       cy,
				Radius:      1200,
				ExactCenter: true,
				SkipNPCs:    true,
				NoDamage:    true,
				School:      "physical",
				OnAreaHitTargets: func(hitIDs []uint32) ActionResult {
					var lockBuffs []BuffEvent
					for _, tid := range hitIDs {
						if ctx.HasBuffFrom != nil && ctx.HasBuffFrom(tid, sgBuffSpLock, 0) {
							continue
						}
						lockedIDs = append(lockedIDs, tid)
						lockBuffs = append(lockBuffs, BuffEvent{
							TargetID:   tid,
							TemplateID: sgBuffSpLock,
							Stacks:     1,
							DurationMS: 1500,
						})
					}
					return ActionResult{Buffs: lockBuffs}
				},
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1490,
				RunEx: func(live *DelayedContext) ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.epoch != ep || len(lockedIDs) == 0 {
						return ActionResult{}
					}
					var out ActionResult
					for _, tid := range lockedIDs {
						if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(tid) {
							continue
						}
						if live != nil && live.HasBuffFrom != nil && !live.HasBuffFrom(tid, sgBuffSpLock, ctx.ActorID) {
							continue
						}
						marked := false
						if live != nil && live.HasBuffFrom != nil {
							marked = live.HasBuffFrom(tid, sgBuffEMark, ctx.ActorID)
						}
						missing := int32(0)
						if live != nil {
							for _, a := range live.Actors {
								if a.ID == tid && a.MaxHP > a.HP {
									missing = a.MaxHP - a.HP
									break
								}
							}
						}
						out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: tid, TemplateID: sgBuffSpLock})
						if marked {
							out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: tid, TemplateID: sgBuffEMark})
						}
						mult := 1.0
						if marked {
							mult = 3.0
						}
						out.AreaHits = append(out.AreaHits, AreaHitEvent{
							Shape:       "target",
							Template:    sgSkillSpace,
							TargetID:    tid,
							School:      "physical",
							RawOverride: spacePower * mult,
							DamageMult:  mult,
							OnHitBuffs:  []uint32{sgBuffSpHitFX},
						})
						if missing > 0 {
							out.AreaHits = append(out.AreaHits, AreaHitEvent{
								Shape:       "target",
								Template:    sgSkillSpace,
								TargetID:    tid,
								School:      "true",
								RawOverride: float64(missing) * 0.15,
							})
						}
					}
					return out
				},
			}},
		}

	case 10:
		// R (355401): cleanse +50 energy + 196px ExactCenter sweep 1.0x + radial push +240px + speed burst
		gain := s.addEnergyLocked(50, now)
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
				ExactCenter:  true,
				School:       "physical",
				DamageMult:   baseMult,
				PushTargets:  true,
				PushDist:     240,
				PushRadial:   true,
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

	sx, sy := ctx.PosX, ctx.PosY
	if s.eStartX != 0 || s.eStartY != 0 {
		sx, sy = s.eStartX, s.eStartY
	}
	castPower := s.eCastPower
	if castPower <= 0 {
		castPower = 245.0
	}
	dist := math.Min(840.0, math.Hypot(float64(ctx.TargetX-sx), float64(ctx.TargetY-sy)))
	raw := castPower * (1.0 + dist/840.0)

	var buffs []BuffEvent
	if !ctx.NonTankTarget {
		buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: sgBuffEMark, Stacks: 1, DurationMS: 10000})
	}
	ep := s.epoch

	return ActionResult{
		Buffs: buffs,
		AreaHits: []AreaHitEvent{{
			Shape:       "target",
			Template:    sgSkillE,
			TargetID:    targetID,
			School:      "physical",
			IgnoreArmor: true,
			RawOverride: raw,
			OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
				if hpLossCount <= 0 || ctx.AttackerDead || ctx.IsBorrowed {
					return ActionResult{}
				}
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
					Buffs:   []BuffEvent{{TargetID: ctx.ActorID, TemplateID: sgBuffERefund, Stacks: 1, DurationMS: 1500}},
					Delayed: refunds,
				}
			},
		}},
	}
}

func (s *SwordGodBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Killed {
		s.epoch++
		s.readyUntilMS = 0
	}
	return ActionResult{}
}

func (s *SwordGodBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx != nil && ctx.IsBorrowed {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	rechargeMS := s.eRechargeMS
	if rechargeMS <= 0 {
		rechargeMS = 6000
	}
	changed := false
	for s.eNextChargeMS != 0 && nowMs >= s.eNextChargeMS {
		if s.eCharges < 3 {
			s.eCharges++
			changed = true
		}
		if s.eCharges < 3 {
			s.eNextChargeMS += rechargeMS
		} else {
			s.eNextChargeMS = 0
		}
	}
	if changed {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      sgSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(s.eCharges),
			NextChargeMS: uint64(s.eNextChargeMS),
		})
	}

	// 360px enemy aura -> +25% MoveSpeed (355103)
	if len(ctx.Actors) > 0 || len(ctx.NPCs) > 0 {
		foundEnemy := false
		for _, a := range ctx.Actors {
			if a.Alive && !a.Untargetable && a.Camp != ctx.Camp && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 360 {
				foundEnemy = true
				break
			}
		}
		if !foundEnemy {
			for _, a := range ctx.NPCs {
				if a.Alive && !a.Untargetable && a.Camp != ctx.Camp && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 360 {
					foundEnemy = true
					break
				}
			}
		}
		if foundEnemy != s.nearby {
			s.nearby = foundEnemy
			if foundEnemy {
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: sgBuffAuraSpd, Stacks: 1, DurationMS: 0})
			} else {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: sgBuffAuraSpd})
			}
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
