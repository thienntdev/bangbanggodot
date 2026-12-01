package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000102, func() ActorBehavior {
		return &SaitamaBehavior{}
	})
}

const (
	saitamaTankID = 10000102

	// Skill IDs
	saiBasicNormal    = 377100
	saiSkillE         = 377201
	saiSkillEImpact   = 377211
	saiSkillSpace     = 377301
	saiSkillSpaceRel  = 377311
	saiSkillSpaceWall = 377331
	saiSkillR         = 377401

	// Buff IDs
	saiBuffPassive1   = 377101
	saiBuffPassive2   = 377102
	saiBuffPassive3   = 377103
	saiBuffStackBase  = 377110 // +1..10 -> 377111..377120
	saiBuffSerious1   = 377121
	saiBuffSerious2   = 377122
	saiBuffSeriousCC  = 377123
	saiBuffSeriousFX  = 377124
	saiBuffSeriousHot = 377126
	saiBuffSeriousT1  = 377127
	saiBuffSeriousT2  = 377128
	saiBuffSeriousEnd = 377141
	saiBuffEDash      = 377202
	saiBuffEStun      = 377212
	saiBuffSpaceMark  = 377303
	saiBuffChargeCC   = 377321
	saiBuffChargeFX   = 377322
	saiBuffChargeSwap = 377323
	saiBuffChargeLock = 377324
	saiBuffChargeDR   = 377325
	saiBuffWallStun   = 377332
	saiBuffRSlow      = 377403
)

var saitamaChargeBuffs = []uint32{
	saiBuffChargeCC,
	saiBuffChargeFX,
	saiBuffChargeSwap,
	saiBuffChargeLock,
	saiBuffChargeDR,
}

var saitamaSeriousBuffs = []uint32{
	saiBuffSerious1,
	saiBuffSerious2,
	saiBuffSeriousCC,
	saiBuffSeriousFX,
	saiBuffSeriousHot,
	saiBuffSeriousT1,
	saiBuffSeriousT2,
}

// SaitamaBehavior implements Saitama (10000102) combat logic matching BangBang_Offline/server/saitama_actions.py.
// Damage school: physical. Resource: 100 MP (+10 MP / 3000ms passive regen, +5 MP on basic hit, +10 MP on hit during serious mode).
type SaitamaBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	stacks        int
	stackExpireMS int64
	receivedHP    float64

	serious       bool
	seriousEndMS  int64
	seriousHealMS int64
	seriousHeals  int

	lastMPRegenMS  int64
	lastBasicProc  int64
	lastSkillProc  int64
	castCancelGen  uint64
	charging       bool
	chargeStartMS  int64
	chargeDestX    int16
	chargeDestY    int16
}

func (s *SaitamaBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	s.stacks = 0
	s.stackExpireMS = 0
	s.receivedHP = 0
	s.serious = false
	s.seriousEndMS = 0
	s.seriousHealMS = 0
	s.seriousHeals = 0
	s.lastMPRegenMS = now
	s.lastBasicProc = 0
	s.lastSkillProc = 0
	s.castCancelGen++
	s.charging = false
	s.chargeStartMS = 0
}

func (s *SaitamaBehavior) addStacksLocked(ctx *ActorContext, count int, now int64) ActionResult {
	var res ActionResult
	if s.serious || count <= 0 {
		return res
	}
	if s.stacks > 0 && now >= s.stackExpireMS {
		s.stacks = 0
	}
	for id := uint32(377111); id <= 377120; id++ {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: id, InstID: id, Remove: true,
		})
	}
	s.stacks += count
	if s.stacks > 10 {
		s.stacks = 10
	}
	s.stackExpireMS = now + 5000
	stackBuff := uint32(saiBuffStackBase + s.stacks)
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID: ctx.ActorID, TemplateID: stackBuff, InstID: stackBuff, Stacks: 1, DurationMS: 5000,
	})

	if s.stacks == 10 {
		s.serious = true
		s.seriousEndMS = now + 3000
		s.seriousHealMS = now + 500
		s.seriousHeals = 0
		for _, bid := range saitamaSeriousBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3000,
			})
		}
	}
	return res
}

func (s *SaitamaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if s.lastMPRegenMS == 0 {
		s.lastMPRegenMS = now
	}

	switch slotNo {
	case 0:
		return s.useBasic(ctx)
	case 1:
		return s.useSkillE(ctx)
	case 2:
		return s.useSkillSpace(ctx, now)
	case 10:
		return s.useSkillR(ctx, now)
	}
	return ActionResult{}
}

func (s *SaitamaBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 336, true)
	return ActionResult{
		Fires: []FireEvent{{
			Template:   saiBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      600,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
	}
}

func (s *SaitamaBehavior) useSkillE(ctx *ActorContext) ActionResult {
	var res ActionResult
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: saiSkillE, CooldownMS: 6000}}
	res.Skills = []SkillEvent{{
		Template: saiSkillE,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.TargetX,
		DestY:    ctx.TargetY,
	}}

	gen := s.castCancelGen
	actorID := ctx.ActorID
	startX, startY := ctx.PosX, ctx.PosY
	intendedX, intendedY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 480, true)
	landX, landY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
	dist := math.Hypot(float64(landX-startX), float64(landY-startY))
	dashDur := int(math.Round(dist * 1000.0 / 960.0))
	if dashDur < 100 {
		dashDur = 100
	}

	res.Delayed = []DelayedAction{{
		DelayMS: 100,
		Run: func() ActionResult {
			s.mu.Lock()
			cancelled := s.castCancelGen != gen
			s.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			var dashRes ActionResult
			dashRes.Moves = []MoveEvent{{
				TargetID: actorID,
				DestX:    landX,
				DestY:    landY,
				Speed:    960,
				MoveType: 3,
			}}
			dashRes.Buffs = []BuffEvent{{
				TargetID:   actorID,
				TemplateID: saiBuffEDash,
				InstID:     saiBuffEDash,
				Stacks:     1,
				DurationMS: uint32(dashDur),
			}}
			dashRes.Delayed = []DelayedAction{{
				DelayMS: dashDur,
				Run: func() ActionResult {
					s.mu.Lock()
					cancelled2 := s.castCancelGen != gen
					now := time.Now().UnixMilli()
					var procRes ActionResult
					if !cancelled2 {
						if s.serious {
							if now >= s.lastSkillProc {
								s.lastSkillProc = now + 500
								procRes.MPGain = 10
							}
						} else if now >= s.lastSkillProc {
							s.lastSkillProc = now + 500
							procRes = s.addStacksLocked(ctx, 1, now)
						}
					}
					s.mu.Unlock()
					if cancelled2 {
						return ActionResult{}
					}
					procRes.Buffs = append(procRes.Buffs, BuffEvent{
						TargetID: actorID, TemplateID: saiBuffEDash, InstID: saiBuffEDash, Remove: true,
					})
					procRes.Skills = []SkillEvent{{
						Template: saiSkillEImpact,
						StartX:   landX,
						StartY:   landY,
						DestX:    landX,
						DestY:    landY,
					}}
					procRes.AreaHits = []AreaHitEvent{{
						Shape:      "circle",
						Template:   saiSkillEImpact,
						StartX:     landX,
						StartY:     landY,
						DestX:      landX,
						DestY:      landY,
						Radius:     144,
						School:     "physical",
						DamageMult: 2.25,
						OnHitBuffs: []uint32{saiBuffEStun},
					}}
					return procRes
				},
			}}
			return dashRes
		},
	}}

	return res
}

func (s *SaitamaBehavior) useSkillSpace(ctx *ActorContext, now int64) ActionResult {
	if !s.charging {
		s.charging = true
		s.chargeStartMS = now
		s.chargeDestX = ctx.TargetX
		s.chargeDestY = ctx.TargetY

		var res ActionResult
		for _, bid := range saitamaChargeBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: 3000,
			})
		}
		res.DamageReducePct = 0.5
		res.DamageReduceMS = 3000
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: saiSkillSpaceRel}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: saiSkillSpace, CooldownMS: 15000}}
		res.Skills = []SkillEvent{{
			Template: saiSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.TargetX,
			DestY:    ctx.TargetY,
		}}
		return res
	}

	res := s.releaseSpaceLocked(ctx, now)
	res.BypassCooldown = true
	res.BypassMPCost = true
	return res
}

func (s *SaitamaBehavior) releaseSpaceLocked(ctx *ActorContext, now int64) ActionResult {
	elapsed := now - s.chargeStartMS
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > 3000 {
		elapsed = 3000
	}
	fraction := float64(elapsed) / 3000.0
	radius := 240.0 + 360.0*fraction
	dmgMult := 1.58 * (1.0 + fraction)

	destX, destY := s.chargeDestX, s.chargeDestY
	s.charging = false
	s.chargeStartMS = 0

	var res ActionResult
	for _, bid := range saitamaChargeBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
		})
	}
	res.ClearDamageReduce = true
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: saiSkillSpace}}
	res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: saiSkillSpace}}
	res.Skills = []SkillEvent{{
		Template: saiSkillSpace,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    destX,
		DestY:    destY,
	}}

	pushX, pushY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)

	res.AreaHits = []AreaHitEvent{{
		Shape:              "cone",
		Template:           saiSkillSpace,
		StartX:             ctx.PosX,
		StartY:             ctx.PosY,
		DestX:              destX,
		DestY:              destY,
		Radius:             radius,
		AngleDeg:           60,
		School:             "physical",
		DamageMult:         dmgMult,
		OnHitBuffs:         []uint32{saiBuffSpaceMark},
		PushTargets:        true,
		PushDestX:          pushX,
		PushDestY:          pushY,
		PushSpeed:          960,
		PushMoveType:       1,
		WallSlamMissingPct: 0.5,
		WallSlamBuff:       saiBuffWallStun,
	}}

	if s.serious {
		if now >= s.lastSkillProc {
			s.lastSkillProc = now + 500
			res.MPGain = 10
		}
	} else if now >= s.lastSkillProc {
		s.lastSkillProc = now + 500
		stRes := s.addStacksLocked(ctx, 1, now)
		res.Buffs = append(res.Buffs, stRes.Buffs...)
	}
	return res
}

func (s *SaitamaBehavior) useSkillR(ctx *ActorContext, now int64) ActionResult {
	var res ActionResult
	res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: saiSkillR, CooldownMS: 8000}}
	res.Skills = []SkillEvent{{
		Template: saiSkillR,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.TargetX,
		DestY:    ctx.TargetY,
	}}

	gen := s.castCancelGen
	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := ctx.TargetX, ctx.TargetY
	pushX, pushY := Aimed(startX, startY, destX, destY, 120, true)

	res.Delayed = []DelayedAction{{
		DelayMS: 300,
		Run: func() ActionResult {
			s.mu.Lock()
			cancelled := s.castCancelGen != gen
			s.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			var rRes ActionResult
			rRes.Skills = []SkillEvent{{
				Template: saiSkillR,
				StartX:   startX,
				StartY:   startY,
				DestX:    destX,
				DestY:    destY,
			}}
			rRes.AreaHits = []AreaHitEvent{{
				Shape:        "cone",
				Template:     saiSkillR,
				StartX:       startX,
				StartY:       startY,
				DestX:        destX,
				DestY:        destY,
				Radius:       360,
				AngleDeg:     60,
				School:       "physical",
				DamageMult:   1.75,
				OnHitBuffs:   []uint32{saiBuffRSlow},
				PushTargets:  true,
				PushDestX:    pushX,
				PushDestY:    pushY,
				PushSpeed:    720,
				PushMoveType: 1,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					s.mu.Lock()
					defer s.mu.Unlock()
					tNow := time.Now().UnixMilli()
					var cb ActionResult
					if s.serious {
						if tNow >= s.lastSkillProc {
							s.lastSkillProc = tNow + 500
							cb.MPGain = 10
						}
						return cb
					}
					extra := hitCount - 1
					baseStack := 0
					if tNow >= s.lastSkillProc {
						s.lastSkillProc = tNow + 500
						baseStack = 1
					}
					if baseStack+extra > 0 {
						cb = s.addStacksLocked(ctx, baseStack+extra, tNow)
					}
					return cb
				},
			}}
			return rRes
		},
	}}

	return res
}

func (s *SaitamaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != saiBasicNormal {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	res.MPGain = 5
	if now >= s.lastBasicProc {
		s.lastBasicProc = now + 150
		if s.serious {
			res.MPGain += 10
		} else {
			stRes := s.addStacksLocked(ctx, 1, now)
			res.Buffs = append(res.Buffs, stRes.Buffs...)
		}
	}
	return res
}

func (s *SaitamaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.Killed {
		s.castCancelGen++
		wasCharging := s.charging
		s.charging = false
		s.chargeStartMS = 0
		s.serious = false
		s.stacks = 0
		s.receivedHP = 0

		var res ActionResult
		if wasCharging {
			for _, bid := range saitamaChargeBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
				})
			}
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: saiSkillSpace}}
			res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: saiSkillSpace}}
		}
		return res
	}

	if damage <= 0 || s.serious {
		return ActionResult{}
	}
	maxHP := 3229.0
	if base, ok := tankBaseStatsTable[saitamaTankID]; ok && base.HP > 0 {
		maxHP = float64(base.HP)
	}
	step := maxHP * 0.05
	s.receivedHP += float64(damage)
	cnt := int(s.receivedHP / step)
	if cnt <= 0 {
		return ActionResult{}
	}
	s.receivedHP -= float64(cnt) * step
	return s.addStacksLocked(ctx, cnt, now)
}

func (s *SaitamaBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult

	// 1. Passive MP regen: +10 MP every 3000ms (Python saitama_energy)
	if s.lastMPRegenMS == 0 {
		s.lastMPRegenMS = nowMS
	} else if nowMS-s.lastMPRegenMS >= 3000 {
		ticks := int32((nowMS - s.lastMPRegenMS) / 3000)
		s.lastMPRegenMS += int64(ticks) * 3000
		res.MPGain += 10 * ticks
	}

	// 2. Auto-release Space at 3000ms charge
	if s.charging && nowMS-s.chargeStartMS >= 3000 {
		rel := s.releaseSpaceLocked(ctx, nowMS)
		res.Buffs = append(res.Buffs, rel.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, rel.SlotSwaps...)
		res.SkillStops = append(res.SkillStops, rel.SkillStops...)
		res.Skills = append(res.Skills, rel.Skills...)
		res.AreaHits = append(res.AreaHits, rel.AreaHits...)
		res.Delayed = append(res.Delayed, rel.Delayed...)
		res.MPGain += rel.MPGain
	}

	// 3. Serious mode: 6 heals every 500ms over 3000ms (5% missing HP), then end serious mode
	if s.serious && nowMS >= s.seriousHealMS {
		s.seriousHeals++
		s.seriousHealMS += 500
		res.HealSelfMissingPct += 0.05
		if s.seriousHeals >= 6 || nowMS >= s.seriousEndMS {
			s.serious = false
			s.stacks = 0
			for id := uint32(377111); id <= 377129; id++ {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: ctx.ActorID, TemplateID: id, InstID: id, Remove: true,
				})
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: saiBuffSeriousEnd, InstID: saiBuffSeriousEnd, Stacks: 1, DurationMS: 100,
			})
		}
	}

	return res
}
