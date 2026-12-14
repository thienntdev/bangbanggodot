package game

import (
	"math"
	"sync"
	"time"
)

const (
	dsTankID uint32 = 10000083

	dsBasicNormal    uint32 = 357100
	dsBasicEmpowered uint32 = 357411

	dsPassive1     uint32 = 357101
	dsPassive2     uint32 = 357102
	dsPassive3     uint32 = 357103
	dsBuffShield   uint32 = 357111
	dsBuffReveal   uint32 = 357121
	dsBuffShSlow   uint32 = 357132
	dsBuffShSelf   uint32 = 357133
	dsBuffRevealed uint32 = 357141

	dsSkillE        uint32 = 357201
	dsSkillE2       uint32 = 357211
	dsSkillEPulse   uint32 = 357221
	dsBuffEAreaDeb  uint32 = 357204
	dsBuffE2Ready   uint32 = 357205
	dsBuffEPulseXP  uint32 = 357206
	dsBuffESelfLock uint32 = 357207
	dsBuffENoCol    uint32 = 357208
	dsBuffEPulseAmp uint32 = 357312

	dsSkillSpace    uint32 = 357301
	dsObjSpField    uint32 = 357305
	dsBuffSpHit1    uint32 = 357303
	dsBuffSpSlow    uint32 = 357304
	dsBuffSpField   uint32 = 357306
	dsBuffSpEntered uint32 = 357311
	dsBuffSpSilence uint32 = 357322
	dsBuffSpSelf    uint32 = 357323

	dsSkillR       uint32 = 357401
	dsBuffRExile   uint32 = 357402
	dsBuffRSlow    uint32 = 357403
	dsBuffRMark    uint32 = 357404
	dsObjRExile    uint32 = 357405
	dsBuffREmpower uint32 = 357406

	// Skill / Effect constants from XML & strange_actions.py
	dsBasicRange    int16   = 480
	dsBasicSpeed    int16   = 686 // round(480 * 1000 / 700)
	dsBasicLifeMS   int64   = 700
	dsERange        int16   = 600
	dsERadius       float64 = 144
	dsEDebuffRadius float64 = 96
	dsSpaceRange    int16   = 600
	dsSpaceRadius   float64 = 144
	dsRRange        int16   = 600
	dsRSpeed        int16   = 857 // round(600 * 1000 / 700)
	dsRLifeMS       int64   = 700
	dsShieldBurstR  float64 = 144
	dsRevealRadius  float64 = 360
	dsRevealMS      int64   = 2000
	dsRevealTickMS  int64   = 250
	dsSkillECD      uint32  = 8000
	dsSkillSpCD     uint32  = 20000
	dsSkillRCD      uint32  = 6000
)

func init() {
	RegisterTankBehavior(dsTankID, func() ActorBehavior {
		return &StrangeBehavior{}
	})
}

// StrangeBehavior implements Doctor Strange (10000083) matching strange_actions.py & XML templates.
type StrangeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnGen uint64 // bumped on OnSpawn to preserve cast fields across death while gating caster-only buffs
	dead     bool

	readySkill uint32 // 357201 or 357211 during 50ms E windup
	readyEpoch uint64 // cancels 50ms E windup on CC/death/respawn

	shadowActive    bool
	shadowObjID     uint32
	orphanShadowIDs []uint32
	shadowX         int16
	shadowY       int16
	shadowBeginMS int64
	shadowEndMS   int64
	eBaseEndMS    int64 // scaled E1 cooldown end timestamp (preserved across E2 & shadow expiry)

	shieldGen     uint64
	shieldUntilMS int64
	shieldPower   float64

	revealEndMS    int64
	revealNextAtMS int64

	empoweredEndMS int64
	rMarks         map[uint32]int64
}

var (
	_ ActorBehavior       = (*StrangeBehavior)(nil)
	_ MoveLockable        = (*StrangeBehavior)(nil)
	_ SpawnResultBehavior = (*StrangeBehavior)(nil)
)

func dsScaledCD(baseCD uint32, cdrPct float64) uint32 {
	if baseCD == 0 || cdrPct <= 0 {
		return baseCD
	}
	scaled := uint32(float64(baseCD) * (1.0 - cdrPct))
	if scaled < 500 {
		scaled = 500
	}
	return scaled
}

func dsRemainingMS(endMS, nowMS int64) uint32 {
	if endMS <= nowMS {
		return 0
	}
	return uint32(endMS - nowMS)
}

func dsEnergyPower(ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.EnergyAttack > 0 {
			return ctx.EnergyAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			return ctx.Config.Combat.EnergyAtk
		}
	}
	return 254
}

// IsMoveLocked locks Strange's movement during the 50ms E1/E2 windup (Python _speed = 0).
func (s *StrangeBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	locked := s.readySkill != 0
	s.mu.Unlock()
	return locked
}

func (s *StrangeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.spawnGen++
	s.dead = false
	s.readySkill = 0
	s.readyEpoch++
	s.shadowActive = false
	s.shadowObjID = 0
	s.shadowBeginMS = 0
	s.shadowEndMS = 0
	s.shieldGen = 0
	s.shieldUntilMS = 0
	s.shieldPower = 0
	s.revealEndMS = 0
	s.revealNextAtMS = 0
	s.empoweredEndMS = 0
	s.rMarks = make(map[uint32]int64)
}

func (s *StrangeBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: dsPassive1, InstID: dsPassive1, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: dsPassive2, InstID: dsPassive2, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: dsPassive3, InstID: dsPassive3, Stacks: 1},
			{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffShield},
			{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffReveal},
			{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffE2Ready},
			{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffREmpower},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: dsBasicNormal, PreserveCooldown: true},
			{SlotNo: 1, SkillID: dsSkillE, PreserveCooldown: true},
		},
	}
}

func dsShieldBurstAreaAt(posX, posY int16, power float64) AreaHitEvent {
	if power <= 0 {
		power = 254
	}
	return AreaHitEvent{
		Shape:       "circle",
		Template:    dsBuffShield,
		StartX:      posX,
		StartY:      posY,
		DestX:       posX,
		DestY:       posY,
		Radius:      dsShieldBurstR,
		ExactCenter: true,
		School:      "true",
		DamageMult:  0.25,
		RawOverride: power * 0.25,
		OnHitBuffs:  []uint32{dsBuffShSlow},
	}
}

func (s *StrangeBehavior) grantShieldAtLocked(actorID uint32, posX, posY int16, power float64, now int64) ActionResult {
	if actorID == 0 || s.dead {
		return ActionResult{}
	}
	genSnap := s.spawnGen
	var res ActionResult
	if s.shieldUntilMS > 0 {
		burstPower := s.shieldPower
		if burstPower <= 0 {
			burstPower = power
		}
		res.AreaHits = append(res.AreaHits, dsShieldBurstAreaAt(posX, posY, burstPower))
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: dsBuffShSelf,
			InstID:     dsBuffShSelf,
			Stacks:     1,
			DurationMS: 500,
		})
	}
	s.shieldGen++
	shGen := s.shieldGen
	s.shieldUntilMS = now + 2000
	s.shieldPower = power

	res.Shields = []ShieldEvent{{
		TargetID:   actorID,
		TemplateID: dsBuffShield,
		MaxHPPct:   0.10,
		DurationMS: 2000,
	}}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   actorID,
		TemplateID: dsBuffShield,
		InstID:     dsBuffShield,
		Stacks:     1,
		DurationMS: 2000,
	})
	res.Delayed = []DelayedAction{{
		DelayMS: 2000,
		Run: func() ActionResult {
			return s.runShieldExpire(actorID, genSnap, shGen, posX, posY, nil)
		},
		RunEx: func(live *DelayedContext) ActionResult {
			return s.runShieldExpire(actorID, genSnap, shGen, posX, posY, live)
		},
	}}
	return res
}

func (s *StrangeBehavior) runShieldExpire(actorID uint32, genSnap, shGen uint64, fallbackX, fallbackY int16, live *DelayedContext) ActionResult {
	s.mu.Lock()
	if s.dead || s.spawnGen != genSnap || s.shieldGen != shGen || s.shieldUntilMS == 0 {
		s.mu.Unlock()
		return ActionResult{}
	}
	burstPower := s.shieldPower
	s.shieldUntilMS = 0
	s.shieldPower = 0
	s.mu.Unlock()

	bx, by := fallbackX, fallbackY
	if live != nil && (live.PosX != 0 || live.PosY != 0) {
		bx, by = live.PosX, live.PosY
	}
	return ActionResult{
		AreaHits: []AreaHitEvent{dsShieldBurstAreaAt(bx, by, burstPower)},
		Buffs: []BuffEvent{{
			TargetID:   actorID,
			TemplateID: dsBuffShSelf,
			InstID:     dsBuffShSelf,
			Stacks:     1,
			DurationMS: 500,
		}},
	}
}

func (s *StrangeBehavior) grantShieldCountLocked(actorID uint32, posX, posY int16, power float64, count int, now int64) ActionResult {
	if count <= 0 || s.dead {
		return ActionResult{}
	}
	var merged ActionResult
	for i := 0; i < count; i++ {
		dsMergeResult(&merged, s.grantShieldAtLocked(actorID, posX, posY, power, now))
	}
	return merged
}

func dsRevealPulseArea(posX, posY int16) AreaHitEvent {
	return AreaHitEvent{
		Shape:       "circle",
		Template:    dsBuffReveal,
		StartX:      posX,
		StartY:      posY,
		DestX:       posX,
		DestY:       posY,
		Radius:      dsRevealRadius,
		ExactCenter: true,
		NoDamage:    true,
		SkipNPCs:    true,
		OnHitBuffs:  []uint32{dsBuffRevealed},
	}
}

func (s *StrangeBehavior) activateRevealLocked(actorID uint32, posX, posY int16, now int64) ActionResult {
	if actorID == 0 || s.dead {
		return ActionResult{}
	}
	needImmediate := now >= s.revealEndMS
	s.revealEndMS = now + dsRevealMS
	res := ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   actorID,
			TemplateID: dsBuffReveal,
			InstID:     dsBuffReveal,
			Stacks:     1,
			DurationMS: uint32(dsRevealMS),
		}},
	}
	if needImmediate {
		s.revealNextAtMS = now + dsRevealTickMS
		res.AreaHits = []AreaHitEvent{dsRevealPulseArea(posX, posY)}
	}
	return res
}

func dsMergeResult(dst *ActionResult, src ActionResult) {
	dst.Fires = append(dst.Fires, src.Fires...)
	dst.AreaHits = append(dst.AreaHits, src.AreaHits...)
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Moves = append(dst.Moves, src.Moves...)
	dst.Cooldowns = append(dst.Cooldowns, src.Cooldowns...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.SlotSwaps = append(dst.SlotSwaps, src.SlotSwaps...)
	dst.Objects = append(dst.Objects, src.Objects...)
	dst.Delayed = append(dst.Delayed, src.Delayed...)
	dst.Shields = append(dst.Shields, src.Shields...)
}

func (s *StrangeBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if ctx.Killed {
		s.dead = true
		s.readyEpoch++
		if s.readySkill != 0 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: s.readySkill})
			s.readySkill = 0
		}
		if s.shadowActive {
			if s.shadowObjID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:          true,
					DestroyOnExpire: true,
					ObjectKind:      5,
					ObjectID:        s.shadowObjID,
				})
			}
			s.shadowActive = false
			s.shadowObjID = 0
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffE2Ready})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:             1,
				SkillID:            dsSkillE,
				PreserveCooldown:   true,
				KeepServerCooldown: true,
			})
		}
		for _, oid := range s.orphanShadowIDs {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove: true, DestroyOnExpire: true, ObjectKind: 5, ObjectID: oid,
			})
		}
		s.orphanShadowIDs = nil
		s.shieldGen++
		s.shieldUntilMS = 0
		s.revealEndMS = 0
		s.empoweredEndMS = 0
		return res
	}

	shieldBroken := false
	for _, bid := range ctx.BrokenShieldIDs {
		if bid == dsBuffShield {
			shieldBroken = true
			break
		}
	}
	if shieldBroken && s.shieldUntilMS > 0 {
		burstPower := s.shieldPower
		if burstPower <= 0 {
			burstPower = dsEnergyPower(ctx)
		}
		s.shieldGen++
		s.shieldUntilMS = 0
		s.shieldPower = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffShield},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: dsBuffShSelf, InstID: dsBuffShSelf, Stacks: 1, DurationMS: 500},
		)
		res.AreaHits = append(res.AreaHits, dsShieldBurstAreaAt(ctx.PosX, ctx.PosY, burstPower))
	}
	return res
}

func (s *StrangeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.dead || s.readySkill != 0 {
		return ActionResult{}
	}
	second := slotNo == 1 && s.shadowActive && now < s.shadowEndMS
	if !second && ctx.SlotOnCD {
		return ActionResult{}
	}
	if (slotNo == 0 || slotNo == 10) && ctx.PosX == destX && ctx.PosY == destY {
		return ActionResult{}
	}

	genSnap := s.spawnGen
	power := dsEnergyPower(ctx)

	switch slotNo {
	case 0:
		tx, ty := ProjectDest(ctx.PosX, ctx.PosY, destX, destY, dsBasicRange)
		fireCD := uint32(1000)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = ctx.FireIntervalMS
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}

		if s.empoweredEndMS > now {
			s.empoweredEndMS = 0
			return ActionResult{
				Fires: []FireEvent{{
					Template:          dsBasicEmpowered,
					StartX:            ctx.PosX,
					StartY:            ctx.PosY,
					DestX:             tx,
					DestY:             ty,
					Speed:             dsBasicSpeed,
					LifeMS:            dsBasicLifeMS,
					DamageMult:        1.0,
					School:            "energy",
					Basic:             true,
					MarkBuff:          dsBuffRMark,
					MarkRequireCaster: true,
					MarkBonusMult:     2.0,
					ConsumeMarkOnHit:  true,
				}},
				Buffs: []BuffEvent{{
					Remove:     true,
					TargetID:   ctx.ActorID,
					InstID:     dsBuffREmpower,
					TemplateID: dsBuffREmpower,
				}},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           0,
					SkillID:          dsBasicNormal,
					PreserveCooldown: true,
				}},
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       dsBasicNormal,
					CooldownMS:    fireCD,
					ExactCooldown: exactFireCD,
				}},
			}
		}
		return ActionResult{
			Fires: []FireEvent{{
				Template:   dsBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      dsBasicSpeed,
				LifeMS:     dsBasicLifeMS,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       dsBasicNormal,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
		}

	case 1:
		// E2: 50ms windup -> return to Shadow's live position and destroy Shadow
		if second {
			if now < s.shadowBeginMS+1000 {
				return ActionResult{}
			}
			shID := s.shadowObjID
			fbX, fbY := s.shadowX, s.shadowY
			castDashWalls := ctx.DashWalls
			castBounds := ctx.Bounds

			s.readySkill = dsSkillE2
			s.readyEpoch++
			windupEpoch := s.readyEpoch

			e2Exec := func(live *DelayedContext) ActionResult {
				s.mu.Lock()
				if s.dead || s.readyEpoch != windupEpoch || s.readySkill != dsSkillE2 {
					s.mu.Unlock()
					return ActionResult{}
				}
				s.readySkill = 0
				nowExec := time.Now().UnixMilli()
				if live != nil && live.Controlled {
					s.mu.Unlock()
					return ActionResult{
						SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: dsSkillE2}},
					}
				}
				if !s.shadowActive {
					s.mu.Unlock()
					return ActionResult{}
				}

				sx, sy := fbX, fbY
				curX, curY := ctx.PosX, ctx.PosY
				dw := castDashWalls
				bnd := castBounds
				if live != nil {
					if live.PosX != 0 || live.PosY != 0 {
						curX, curY = live.PosX, live.PosY
					}
					if len(live.DashWalls) > 0 {
						dw = live.DashWalls
					}
					if live.Bounds.Right > live.Bounds.Left && live.Bounds.Bottom > live.Bounds.Top {
						bnd = live.Bounds
					}
					if shID != 0 && len(live.NPCs) > 0 {
						foundAlive := false
						for _, n := range live.NPCs {
							if n.ID == shID {
								if n.Alive {
									foundAlive = true
									sx, sy = n.X, n.Y
								}
								break
							}
						}
						if !foundAlive {
							s.shadowActive = false
							s.shadowObjID = 0
							eRem := dsRemainingMS(s.eBaseEndMS, nowExec)
							s.mu.Unlock()
							return ActionResult{
								Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffE2Ready}},
								SlotSwaps: []SlotSwapEvent{{
									SlotNo:             1,
									SkillID:            dsSkillE,
									CooldownMS:         eRem,
									PreserveCooldown:   true,
									KeepServerCooldown: true,
								}},
							}
						}
					}
				}

				destPtX, destPtY := ClearTankLanding(dw, curX, curY, sx, sy, bnd)
				s.shadowActive = false
				s.shadowObjID = 0
				eRem := dsRemainingMS(s.eBaseEndMS, nowExec)
				var revealRes ActionResult
				if !ctx.IsBorrowed {
					revealRes = s.activateRevealLocked(ctx.ActorID, destPtX, destPtY, nowExec)
				}
				s.mu.Unlock()

				res := ActionResult{
					Skills: []SkillEvent{{
						Template: dsSkillE2,
						TargetID: shID,
						StartX:   curX,
						StartY:   curY,
						DestX:    destPtX,
						DestY:    destPtY,
					}},
					Moves: []MoveEvent{{
						TargetID: 0,
						DestX:    destPtX,
						DestY:    destPtY,
						Speed:    0,
						MoveType: 5,
					}},
					Buffs: []BuffEvent{{
						Remove:     true,
						TargetID:   ctx.ActorID,
						InstID:     dsBuffE2Ready,
						TemplateID: dsBuffE2Ready,
					}},
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:             1,
						SkillID:            dsSkillE,
						CooldownMS:         eRem,
						PreserveCooldown:   true,
						KeepServerCooldown: true,
					}},
				}
				if shID != 0 {
					res.Objects = append(res.Objects, ObjectEvent{
						Remove:          true,
						DestroyOnExpire: true,
						ObjectKind:      5,
						ObjectID:        shID,
					})
				}
				dsMergeResult(&res, revealRes)
				return res
			}

			return ActionResult{
				BypassCooldown: true,
				Moves: []MoveEvent{{
					TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
				}},
				Skills: []SkillEvent{{
					Template: dsSkillE2, TargetID: shID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: fbX, DestY: fbY, Ready: 1,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					Run:     func() ActionResult { return e2Exec(nil) },
					RunEx:   e2Exec,
				}},
			}
		}

		// E1: 50ms windup -> spawn Shadow NPC at live start, blink <= 600px, 144px burst + 4 orbital pulses + 5s E2
		scaledECD := dsScaledCD(dsSkillECD, ctx.CDRPct)
		s.eBaseEndMS = now + int64(scaledECD)
		s.readySkill = dsSkillE
		s.readyEpoch++
		windupEpoch := s.readyEpoch
		startX, startY := ctx.PosX, ctx.PosY
		previewDestX, previewDestY := Aimed(startX, startY, destX, destY, dsERange, false)
		castDashWalls := ctx.DashWalls
		castBounds := ctx.Bounds
		actorHP := ctx.HP
		if actorHP <= 0 && ctx.Config != nil {
			actorHP = ctx.Config.HP
		}
		actorMaxHP := ctx.MaxHP
		if actorMaxHP <= 0 {
			actorMaxHP = actorHP
		}
		var armor, eArmor int32
		if ctx.PhysArmor > 0 || ctx.EnergyArmor > 0 {
			armor = int32(math.Round(ctx.PhysArmor))
			eArmor = int32(math.Round(ctx.EnergyArmor))
		} else if ctx.Config != nil {
			armor = int32(ctx.Config.Combat.Armor)
			eArmor = int32(ctx.Config.Combat.EnergyDef)
		}

		e1Exec := func(live *DelayedContext) ActionResult {
			s.mu.Lock()
			if s.dead || s.readyEpoch != windupEpoch || s.readySkill != dsSkillE {
				s.mu.Unlock()
				return ActionResult{}
			}
			s.readySkill = 0
			if live != nil && live.Controlled {
				s.mu.Unlock()
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: dsSkillE}},
				}
			}

			sx, sy := startX, startY
			dw := castDashWalls
			bnd := castBounds
			if live != nil {
				if live.PosX != 0 || live.PosY != 0 {
					sx, sy = live.PosX, live.PosY
				}
				if len(live.DashWalls) > 0 {
					dw = live.DashWalls
				}
				if live.Bounds.Right > live.Bounds.Left && live.Bounds.Bottom > live.Bounds.Top {
					bnd = live.Bounds
				}
			}
			aimX, aimY := Aimed(sx, sy, destX, destY, dsERange, false)
			lx, ly := ClearTankLanding(dw, sx, sy, aimX, aimY, bnd)

			nowCast := time.Now().UnixMilli()
			s.shadowActive = true
			s.shadowObjID = 0
			s.shadowX = sx
			s.shadowY = sy
			s.shadowBeginMS = now
			s.shadowEndMS = now + 5000
			curShadowBegin := s.shadowBeginMS
			var revealRes ActionResult
			if !ctx.IsBorrowed {
				revealRes = s.activateRevealLocked(ctx.ActorID, lx, ly, nowCast)
			}
			s.mu.Unlock()

			// Schedule 4 orbital pulses relative to E1 execution (750, 1500, 2250, 3000ms)
			var followUps []DelayedAction
			for tick := 1; tick <= 4; tick++ {
				pulseRun := func(plive *DelayedContext) ActionResult {
					s.mu.Lock()
					if s.dead || s.spawnGen != genSnap {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.mu.Unlock()

					px, py := lx, ly
					if plive != nil && (plive.PosX != 0 || plive.PosY != 0) {
						px, py = plive.PosX, plive.PosY
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: dsSkillEPulse,
							StartX:   px,
							StartY:   py,
							DestX:    px,
							DestY:    py,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:                    "circle",
							Template:                 dsSkillEPulse,
							StartX:                   px,
							StartY:                   py,
							DestX:                    px,
							DestY:                    py,
							Radius:                   dsERadius,
							ExactCenter:              true,
							CountNPCHitsInCallback:   true,
							School:                   "energy",
							DamageMult:               0.5,
							MarkBuff:                 dsBuffEPulseAmp,
							MarkRequireCaster:        true,
							MarkBonusMult:            2.0,
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 || ctx.IsBorrowed {
									return ActionResult{}
								}
								s.mu.Lock()
								defer s.mu.Unlock()
								if s.dead || s.spawnGen != genSnap {
									return ActionResult{}
								}
								return s.grantShieldCountLocked(ctx.ActorID, px, py, power, hitCount, time.Now().UnixMilli())
							},
						}},
					}
				}
				followUps = append(followUps, DelayedAction{
					DelayMS: 750 * tick,
					Run:     func() ActionResult { return pulseRun(nil) },
					RunEx:   pulseRun,
				})
			}

			// Shadow natural expiry after 5000ms
			followUps = append(followUps, DelayedAction{
				DelayMS: 5000,
				Run: func() ActionResult {
					s.mu.Lock()
					defer s.mu.Unlock()
					if s.spawnGen != genSnap || !s.shadowActive || s.shadowBeginMS != curShadowBegin {
						return ActionResult{}
					}
					shID := s.shadowObjID
					s.shadowActive = false
					s.shadowObjID = 0
					eRem := dsRemainingMS(s.eBaseEndMS, time.Now().UnixMilli())
					out := ActionResult{
						SlotSwaps: []SlotSwapEvent{{
							SlotNo:             1,
							SkillID:            dsSkillE,
							CooldownMS:         eRem,
							PreserveCooldown:   true,
							KeepServerCooldown: true,
						}},
					}
					if shID != 0 {
						out.Objects = []ObjectEvent{{
							Remove: true, DestroyOnExpire: true, ObjectKind: 5, ObjectID: shID,
						}}
					}
					return out
				},
			})

			res := ActionResult{
				Skills: []SkillEvent{{
					Template: dsSkillE,
					StartX:   sx,
					StartY:   sy,
					DestX:    lx,
					DestY:    ly,
				}},
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    0,
					MoveType: 5,
				}},
				Objects: []ObjectEvent{{
					ObjectKind:       5,
					Template:         dsSkillE,
					PosX:             sx,
					PosY:             sy,
					Camp:             ctx.Camp,
					OwnerID:          ctx.ActorID,
					LifeMS:           5000,
					DestroyOnExpire:  true,
					RegisterNPC:      true,
					SpawnHP:          actorHP,
					SpawnMaxHP:       actorMaxHP,
					SpawnArmor:       armor,
					SpawnEnergyArmor: eArmor,
					ShouldSpawn: func() bool {
						s.mu.Lock()
						defer s.mu.Unlock()
						return !s.dead && s.spawnGen == genSnap && s.shadowActive && s.shadowBeginMS == curShadowBegin
					},
					OnSpawned: func(objID uint32) {
						s.mu.Lock()
						if !s.dead && s.spawnGen == genSnap && s.shadowActive && s.shadowBeginMS == curShadowBegin {
							s.shadowObjID = objID
						} else {
							s.orphanShadowIDs = append(s.orphanShadowIDs, objID)
						}
						s.mu.Unlock()
					},
				}},
				AreaHits: []AreaHitEvent{
					{
						Shape:                  "circle",
						Template:               dsSkillE,
						StartX:                 lx,
						StartY:                 ly,
						DestX:                  lx,
						DestY:                  ly,
						Radius:                 dsERadius,
						ExactCenter:            true,
						CountNPCHitsInCallback: true,
						School:                 "energy",
						DamageMult:             1.63,
						OnAreaHit: func(hitCount int) ActionResult {
							if hitCount <= 0 || ctx.IsBorrowed {
								return ActionResult{}
							}
							s.mu.Lock()
							defer s.mu.Unlock()
							if s.dead || s.spawnGen != genSnap {
								return ActionResult{}
							}
							return s.grantShieldCountLocked(ctx.ActorID, lx, ly, power, hitCount, time.Now().UnixMilli())
						},
					},
					{
						Shape:       "circle",
						Template:    dsBuffEAreaDeb,
						StartX:      lx,
						StartY:      ly,
						DestX:       lx,
						DestY:       ly,
						Radius:      dsEDebuffRadius,
						ExactCenter: true,
						NoDamage:    true,
						SkipNPCs:    true,
						OnHitBuffs:  []uint32{dsBuffEAreaDeb},
					},
				},
				Buffs: []BuffEvent{
					{TargetID: ctx.ActorID, TemplateID: dsBuffE2Ready, InstID: dsBuffE2Ready, Stacks: 1, DurationMS: 5000},
					{TargetID: ctx.ActorID, TemplateID: dsBuffEPulseXP, InstID: dsBuffEPulseXP, Stacks: 1, DurationMS: 3000},
					{TargetID: ctx.ActorID, TemplateID: dsBuffESelfLock, InstID: dsBuffESelfLock, Stacks: 1, DurationMS: 500},
					{TargetID: ctx.ActorID, TemplateID: dsBuffENoCol, InstID: dsBuffENoCol, Stacks: 1, DurationMS: 3000},
				},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:             1,
					SkillID:            dsSkillE2,
					CooldownMS:         950,
					KeepServerCooldown: true,
				}},
				Delayed: followUps,
			}
			dsMergeResult(&res, revealRes)
			return res
		}

		return ActionResult{
			Moves: []MoveEvent{{
				TargetID: 0, DestX: startX, DestY: startY, Speed: 0, MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: dsSkillE,
				TargetID: targetID,
				StartX:   startX,
				StartY:   startY,
				DestX:    previewDestX,
				DestY:    previewDestY,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    dsSkillE,
				CooldownMS: dsSkillECD,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run:     func() ActionResult { return e1Exec(nil) },
				RunEx:   e1Exec,
			}},
		}

	case 2:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, dsSpaceRange, false)
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    dsSkillSpace,
				CooldownMS: dsSkillSpCD,
			}},
			Objects: []ObjectEvent{{
				ObjectKind: 4,
				Template:   dsSkillSpace,
				PosX:       px,
				PosY:       py,
				Camp:       ctx.Camp,
				OwnerID:    ctx.ActorID,
				LifeMS:     1000,
			}},
			Delayed: []DelayedAction{{
				DelayMS:     1000,
				RunEvenDead: true,
				Run: func() ActionResult {
					return s.runSpaceFieldOpen(ctx.ActorID, ctx.Camp, genSnap, px, py, power, nil)
				},
				RunEx: func(live *DelayedContext) ActionResult {
					return s.runSpaceFieldOpen(ctx.ActorID, ctx.Camp, genSnap, px, py, power, live)
				},
			}},
		}
		dsMergeResult(&res, s.activateRevealLocked(ctx.ActorID, ctx.PosX, ctx.PosY, now))
		return res

	case 10, 3:
		tx, ty := ProjectDest(ctx.PosX, ctx.PosY, destX, destY, dsRRange)
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    dsSkillR,
				CooldownMS: dsSkillRCD,
			}},
			Fires: []FireEvent{{
				Template:     dsSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        dsRSpeed,
				LifeMS:       dsRLifeMS,
				DamageMult:   1.44,
				School:       "energy",
				ThroughWalls: true,
			}},
		}
		dsMergeResult(&res, s.activateRevealLocked(ctx.ActorID, ctx.PosX, ctx.PosY, now))
		return res
	}
	return ActionResult{}
}

func (s *StrangeBehavior) runSpaceFieldOpen(actorID uint32, camp uint8, genSnap uint64, px, py int16, power float64, live *DelayedContext) ActionResult {
	nowOpen := time.Now().UnixMilli()
	s.mu.Lock()
	sameAlive := !s.dead && s.spawnGen == genSnap
	s.mu.Unlock()

	liveX, liveY := px, py
	if live != nil && (live.PosX != 0 || live.PosY != 0) {
		liveX, liveY = live.PosX, live.PosY
	}

	entered := false
	tick0 := s.runSpaceFieldTick(actorID, camp, genSnap, px, py, power, nowOpen+4000, &entered, live)

	res := ActionResult{
		AreaHits: append([]AreaHitEvent{{
			Shape:                  "circle",
			Template:               dsSkillSpace,
			StartX:                 px,
			StartY:                 py,
			DestX:                  px,
			DestY:                  py,
			Radius:                 dsSpaceRadius,
			ExactCenter:            true,
			CountNPCHitsInCallback: true,
			School:                 "energy",
			DamageMult:             2.03,
			OnHitBuffs:             []uint32{dsBuffSpHit1, dsBuffSpSlow},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.dead || s.spawnGen != genSnap {
					return ActionResult{}
				}
				return s.grantShieldCountLocked(actorID, liveX, liveY, power, hitCount, time.Now().UnixMilli())
			},
		}}, tick0.AreaHits...),
		Objects: []ObjectEvent{{
			ObjectKind: 4,
			Template:   dsObjSpField,
			PosX:       px,
			PosY:       py,
			Camp:       camp,
			OwnerID:    actorID,
			LifeMS:     4000,
		}},
		Buffs:   tick0.Buffs,
		Delayed: tick0.Delayed,
	}
	if sameAlive {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: actorID, TemplateID: dsBuffSpField, InstID: dsBuffSpField, Stacks: 1, DurationMS: 4000,
		})
	}
	return res
}

func (s *StrangeBehavior) runSpaceFieldTick(
	actorID uint32,
	camp uint8,
	genSnap uint64,
	px, py int16,
	power float64,
	endAtMS int64,
	entered *bool,
	live *DelayedContext,
) ActionResult {
	now := time.Now().UnixMilli()
	if now >= endAtMS {
		return ActionResult{}
	}
	res := ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:       "circle",
			Template:    dsBuffEPulseAmp,
			StartX:      px,
			StartY:      py,
			DestX:       px,
			DestY:       py,
			Radius:      dsSpaceRadius,
			ExactCenter: true,
			NoDamage:    true,
			SkipNPCs:    true,
			OnHitBuffs:  []uint32{dsBuffEPulseAmp},
		}},
	}

	s.mu.Lock()
	sameAlive := !s.dead && s.spawnGen == genSnap
	s.mu.Unlock()

	inside := false
	var curX, curY int16
	if sameAlive && live != nil {
		exiled := live.SelfExiled
		curX, curY = live.PosX, live.PosY
		if len(live.Actors) > 0 {
			found := false
			for _, a := range live.Actors {
				if a.ID == actorID {
					found = true
					curX, curY = a.X, a.Y
					if !a.Alive {
						sameAlive = false
					}
					break
				}
			}
			if !found {
				sameAlive = false
			}
		}
		inside = sameAlive && !exiled && math.Hypot(float64(curX-px), float64(curY-py)) <= dsSpaceRadius
	}
	if inside && !*entered {
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: actorID, TemplateID: dsBuffSpEntered, InstID: dsBuffSpEntered, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: actorID, TemplateID: dsBuffSpSelf, InstID: dsBuffSpSelf, Stacks: 1, DurationMS: 500},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                  "circle",
			Template:               dsObjSpField,
			StartX:                 curX,
			StartY:                 curY,
			DestX:                  curX,
			DestY:                  curY,
			Radius:                 dsSpaceRadius,
			ExactCenter:            true,
			CountNPCHitsInCallback: true,
			School:                 "energy",
			DamageMult:             1.67,
			OnHitBuffs:             []uint32{dsBuffSpSilence},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				s.mu.Lock()
				defer s.mu.Unlock()
				if s.dead || s.spawnGen != genSnap {
					return ActionResult{}
				}
				return s.grantShieldCountLocked(actorID, curX, curY, power, hitCount, time.Now().UnixMilli())
			},
		})
	}
	*entered = inside

	stepMS := endAtMS - now
	if stepMS > 100 {
		stepMS = 100
	}
	if stepMS > 0 {
		nextFn := func(nextLive *DelayedContext) ActionResult {
			return s.runSpaceFieldTick(actorID, camp, genSnap, px, py, power, endAtMS, entered, nextLive)
		}
		res.Delayed = []DelayedAction{{
			DelayMS:     int(stepMS),
			RunEvenDead: true,
			Run:         func() ActionResult { return nextFn(nil) },
			RunEx:       nextFn,
		}}
	}
	return res
}

func (s *StrangeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	genSnap := s.spawnGen
	power := dsEnergyPower(ctx)

	switch template {
	case dsSkillR:
		var res ActionResult
		if !ctx.AttackerDead && !s.dead {
			dsMergeResult(&res, s.grantShieldAtLocked(ctx.ActorID, ctx.PosX, ctx.PosY, power, now))
		}
		if ctx.NonTankTarget || targetID == 0 {
			return res
		}
		if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(targetID) {
			return res
		}
		if len(ctx.Actors) > 0 {
			for _, a := range ctx.Actors {
				if a.ID == targetID {
					if !a.Alive {
						return res
					}
					break
				}
			}
		}

		// Target survived R hit -> grant 357406 empowered basic (3s) + exile 357402 (unless CCImmune)
		if !ctx.AttackerDead && !s.dead {
			s.empoweredEndMS = now + 3000
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: dsBuffREmpower, InstID: dsBuffREmpower, Stacks: 1, DurationMS: 3000,
			})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:           0,
				SkillID:          dsBasicEmpowered,
				PreserveCooldown: true,
			})
		}

		if s.rMarks == nil {
			s.rMarks = make(map[uint32]int64)
		}
		markEnd := now + 3000
		s.rMarks[targetID] = markEnd

		targetCCImm := false
		for _, a := range ctx.Actors {
			if a.ID == targetID {
				targetCCImm = a.CCImmune
				break
			}
		}
		exileDur := uint32(1000)
		if !targetCCImm && ctx.PreviewBuffDuration != nil {
			exileDur = ctx.PreviewBuffDuration(targetID, dsBuffRExile, 1000)
		}
		if targetCCImm || exileDur == 0 {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: targetID, TemplateID: dsBuffRSlow, InstID: dsBuffRSlow, Stacks: 1, DurationMS: 2000},
				BuffEvent{TargetID: targetID, TemplateID: dsBuffRMark, InstID: dsBuffRMark, Stacks: 1, DurationMS: 3000},
			)
			return res
		}

		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: targetID, TemplateID: dsBuffRExile, InstID: dsBuffRExile, Stacks: 1, DurationMS: 1000,
		})
		res.Objects = append(res.Objects, ObjectEvent{
			ObjectKind: 4,
			Template:   dsObjRExile,
			PosX:       ctx.TargetX,
			PosY:       ctx.TargetY,
			Camp:       ctx.Camp,
			OwnerID:    ctx.ActorID,
			LifeMS:     int(exileDur),
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS:     int(exileDur),
			RunEvenDead: true,
			RunEx: func(live *DelayedContext) ActionResult {
				return s.runExileEnd(targetID, markEnd, live)
			},
			Run: func() ActionResult {
				return s.runExileEnd(targetID, markEnd, nil)
			},
		})
		_ = genSnap
		return res

	case dsBasicEmpowered:
		if ctx.NonTankTarget || !ctx.TargetHasPassiveMark {
			return ActionResult{}
		}
		delete(s.rMarks, targetID)
		if ctx.AttackerDead || s.dead {
			return ActionResult{}
		}
		return ActionResult{
			HealSelfFlat: int32(math.Round(power * 1.5)),
		}
	}
	return ActionResult{}
}

func (s *StrangeBehavior) runExileEnd(targetID uint32, markEndMS int64, live *DelayedContext) ActionResult {
	if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
		return ActionResult{}
	}
	if live != nil && len(live.Actors) > 0 {
		for _, a := range live.Actors {
			if a.ID == targetID && !a.Alive {
				return ActionResult{}
			}
		}
	}
	now := time.Now().UnixMilli()
	rem := int64(2000)
	if markEndMS > now {
		rem = markEndMS - now
	}
	if rem < 1 {
		rem = 1
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: dsBuffRSlow, InstID: dsBuffRSlow, Stacks: 1, DurationMS: 2000},
			{TargetID: targetID, TemplateID: dsBuffRMark, InstID: dsBuffRMark, Stacks: 1, DurationMS: uint32(rem)},
		},
	}
}

func (s *StrangeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if len(s.orphanShadowIDs) > 0 {
		for _, oid := range s.orphanShadowIDs {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove: true, DestroyOnExpire: true, ObjectKind: 5, ObjectID: oid,
			})
		}
		s.orphanShadowIDs = nil
	}

	if s.dead {
		return res
	}

	// 1. Sync empowered basic slot 0 when 357406 expires naturally without attacking
	if s.empoweredEndMS > 0 && nowMs >= s.empoweredEndMS {
		s.empoweredEndMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           0,
			SkillID:          dsBasicNormal,
			PreserveCooldown: true,
		})
	}

	// 2. Stealth reveal aura 250ms ticks around Strange's live (PosX, PosY)
	if s.revealEndMS > 0 {
		if nowMs >= s.revealEndMS {
			s.revealEndMS = 0
		} else if nowMs >= s.revealNextAtMS {
			s.revealNextAtMS = nowMs + dsRevealTickMS
			dur := s.revealEndMS - nowMs
			if dur > 300 {
				dur = 300
			}
			if dur < 1 {
				dur = 1
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    dsBuffReveal,
				StartX:      ctx.PosX,
				StartY:      ctx.PosY,
				DestX:       ctx.PosX,
				DestY:       ctx.PosY,
				Radius:      dsRevealRadius,
				ExactCenter: true,
				NoDamage:    true,
				SkipNPCs:    true,
				ConditionalBuffs: []BuffEvent{{
					TemplateID: dsBuffRevealed,
					InstID:     dsBuffRevealed,
					Stacks:     1,
					DurationMS: uint32(dur),
				}},
			})
		}
	}

	// 3. Cancel E2 if Shadow NPC was destroyed prematurely by enemies
	if s.shadowActive && s.shadowObjID != 0 && len(ctx.NPCs) > 0 {
		alive := false
		for _, n := range ctx.NPCs {
			if n.ID == s.shadowObjID {
				alive = n.Alive
				break
			}
		}
		if !alive {
			s.shadowActive = false
			s.shadowObjID = 0
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: dsBuffE2Ready})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:             1,
				SkillID:            dsSkillE,
				CooldownMS:         dsRemainingMS(s.eBaseEndMS, nowMs),
				PreserveCooldown:   true,
				KeepServerCooldown: true,
			})
		}
	}

	return res
}
