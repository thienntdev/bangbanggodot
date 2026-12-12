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

	// Space charge tuning:
	// Python (1.58 * (1 + fraction)) & XML/garage.json (#PH_316%_IC# max): 1.58x at 0ms -> 3.16x at 3000ms.
	saiSpaceBaseMult    = 1.58
	saiSpaceXDame       = 2.0
	saiSpaceLockoutMS   = 0
	saiSpaceMaxChargeMS = 3000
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

	dead          bool
	stacks        int
	stackExpireMS int64
	receivedHP    float64

	serious       bool
	seriousEndMS  int64
	seriousHealMS int64
	seriousHeals  int

	lastMPRegenMS int64
	lastBasicProc int64
	lastSkillProc int64
	castCancelGen uint64
	windupSlot    uint8 // 1 (E) or 10 (R) during windup
	busyUntilMS   int64 // blocks other skills during E/R windup or E dash
	charging      bool
	chargeStartMS int64
	chargeDestX   int16
	chargeDestY   int16
}

func (s *SaitamaBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	s.dead = false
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
	s.windupSlot = 0
	s.busyUntilMS = 0
	s.charging = false
	s.chargeStartMS = 0
}

func (s *SaitamaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: saiBuffPassive1, InstID: saiBuffPassive1, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: saiBuffPassive2, InstID: saiBuffPassive2, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: saiBuffPassive3, InstID: saiBuffPassive3, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 2, SkillID: saiSkillSpace, CooldownMS: 0, KeepServerCooldown: true},
		},
	}
}

func (s *SaitamaBehavior) IsMoveLocked(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.dead && (s.charging || (s.windupSlot != 0 && nowMS < s.busyUntilMS))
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

func (s *SaitamaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	if s.lastMPRegenMS == 0 {
		s.lastMPRegenMS = now
	}
	if s.charging && slotNo != 2 {
		return ActionResult{} // Python: blocked('attack', now) while charging Space
	}
	if ctx.SlotOnCD && !(s.charging && slotNo == 2) {
		return ActionResult{}
	}
	if !s.charging && s.busyUntilMS > now {
		return ActionResult{} // Python: blocked('attack', now) during E/R windup or E dash
	}
	aimX, aimY := destX, destY
	if aimX == 0 && aimY == 0 {
		aimX, aimY = ctx.TargetX, ctx.TargetY
	}
	if !(s.charging && slotNo == 2) && aimX == ctx.PosX && aimY == ctx.PosY {
		return ActionResult{} // Python: start == dest
	}

	switch slotNo {
	case 0:
		return s.useBasic(ctx, aimX, aimY)
	case 1:
		return s.useSkillE(ctx, now, aimX, aimY)
	case 2:
		return s.useSkillSpace(ctx, now, aimX, aimY)
	case 10:
		return s.useSkillR(ctx, now, aimX, aimY)
	}
	return ActionResult{}
}

func (s *SaitamaBehavior) useBasic(ctx *ActorContext, aimX, aimY int16) ActionResult {
	fireCD := uint32(900)
	if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
		fireCD = uint32(ctx.Config.FireRateMS)
	}
	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 336, true)
	return ActionResult{
		Fires: []FireEvent{{
			Template:   saiBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      560,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
		Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: saiBasicNormal, CooldownMS: fireCD}},
	}
}

func (s *SaitamaBehavior) useSkillE(ctx *ActorContext, now int64, aimX, aimY int16) ActionResult {
	var res ActionResult
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: saiSkillE, CooldownMS: 6000}}
	res.Moves = []MoveEvent{{TargetID: ctx.ActorID, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}}
	res.Skills = []SkillEvent{{
		Template: saiSkillE,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    aimX,
		DestY:    aimY,
		Ready:    1,
	}}

	s.windupSlot = 1
	s.busyUntilMS = now + 100
	gen := s.castCancelGen
	actorID := ctx.ActorID

	res.Delayed = []DelayedAction{{
		DelayMS: 100,
		RunEx: func(dctx *DelayedContext) ActionResult {
			s.mu.Lock()
			cancelled := s.dead || s.castCancelGen != gen || (dctx != nil && dctx.Controlled)
			if cancelled {
				if s.windupSlot == 1 {
					s.windupSlot = 0
					s.busyUntilMS = 0
				}
				s.mu.Unlock()
				return ActionResult{}
			}
			curX, curY := ctx.PosX, ctx.PosY
			if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
				curX, curY = dctx.PosX, dctx.PosY
			}
			intendedX, intendedY := Aimed(curX, curY, aimX, aimY, 480, true)
			landX, landY := ClipTankMotion(ctx.Walls, curX, curY, intendedX, intendedY, ctx.Bounds)
			dist := math.Hypot(float64(landX-curX), float64(landY-curY))
			dashDur := int(math.Round(dist * 1000.0 / 960.0))
			if dashDur < 20 {
				dashDur = 20
			}
			s.windupSlot = 0
			s.busyUntilMS = time.Now().UnixMilli() + int64(dashDur)
			s.mu.Unlock()

			var dashRes ActionResult
			dashRes.SkillStops = []SkillStopEvent{{CasterID: actorID, SkillID: saiSkillE}}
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
			impactDone := false
			runImpact := func(ix, iy int16) ActionResult {
				s.mu.Lock()
				if s.dead || s.castCancelGen != gen || impactDone {
					s.mu.Unlock()
					return ActionResult{}
				}
				impactDone = true
				s.busyUntilMS = 0
				s.mu.Unlock()
				var impRes ActionResult
				impRes.Buffs = []BuffEvent{{
					TargetID: actorID, TemplateID: saiBuffEDash, InstID: saiBuffEDash, Remove: true,
				}}
				impRes.Skills = []SkillEvent{{
					Template: saiSkillEImpact,
					StartX:   ix,
					StartY:   iy,
					DestX:    ix,
					DestY:    iy,
				}}
				impRes.AreaHits = []AreaHitEvent{{
					Shape:                    "circle",
					Template:                 saiSkillEImpact,
					StartX:                   ix,
					StartY:                   iy,
					DestX:                    ix,
					DestY:                    iy,
					Radius:                   144,
					ExactCenter:              true,
					School:                   "physical",
					DamageMult:               2.25,
					OnHitBuffs:               []uint32{saiBuffEStun},
					RequireHPLossForCallback: true,
					OnAreaHit: func(hitCount int) ActionResult {
						if hitCount <= 0 {
							return ActionResult{}
						}
						s.mu.Lock()
						defer s.mu.Unlock()
						tNow := time.Now().UnixMilli()
						if tNow < s.lastSkillProc {
							return ActionResult{}
						}
						s.lastSkillProc = tNow + 500
						if s.serious {
							return ActionResult{MPGain: 10}
						}
						return s.addStacksLocked(ctx, 1, tNow)
					},
				}}
				return impRes
			}
			dashRes.DashImpacts = []DashImpactEvent{{
				Camp:        ctx.Camp,
				StartX:      curX,
				StartY:      curY,
				DestX:       landX,
				DestY:       landY,
				Radius:      HitboxRadius,
				DurationMS:  int64(dashDur),
				RequireBuff: saiBuffEDash,
				SkipOnMiss:  true,
				OnImpact: func(ix, iy, sx, sy int16) ActionResult {
					return runImpact(ix, iy)
				},
			}}
			dashRes.Delayed = []DelayedAction{{
				DelayMS: dashDur,
				Run: func() ActionResult {
					s.mu.Lock()
					if s.castCancelGen == gen && !impactDone {
						s.busyUntilMS = 0
					}
					done := impactDone
					s.mu.Unlock()
					if done {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{{TargetID: actorID, TemplateID: saiBuffEDash, InstID: saiBuffEDash, Remove: true}},
					}
				},
			}}
			return dashRes
		},
	}}

	return res
}

func (s *SaitamaBehavior) useSkillSpace(ctx *ActorContext, now int64, aimX, aimY int16) ActionResult {
	if !s.charging {
		s.charging = true
		s.chargeStartMS = now
		s.chargeDestX = aimX
		s.chargeDestY = aimY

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
		res.Moves = []MoveEvent{{TargetID: ctx.ActorID, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: saiSkillSpace, CooldownMS: 15000}}
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: saiSkillSpaceRel, CooldownMS: 0, KeepServerCooldown: true}}
		res.Skills = []SkillEvent{{
			Template: saiSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    aimX,
			DestY:    aimY,
			Ready:    1,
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
	if elapsed > saiSpaceMaxChargeMS {
		elapsed = saiSpaceMaxChargeMS
	}
	fraction := float64(elapsed) / float64(saiSpaceMaxChargeMS)
	radius := 240.0 + 360.0*fraction
	dmgMult := chargedDamageMult(elapsed, saiSpaceLockoutMS, saiSpaceMaxChargeMS, saiSpaceBaseMult, saiSpaceXDame)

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
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: saiSkillSpace, CooldownMS: 0, PreserveCooldown: true}}
	res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: saiSkillSpace}}
	res.Skills = []SkillEvent{{
		Template: saiSkillSpace,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    destX,
		DestY:    destY,
	}}

	res.AreaHits = []AreaHitEvent{{
		Shape:                    "cone",
		Template:                 saiSkillSpace,
		StartX:                   ctx.PosX,
		StartY:                   ctx.PosY,
		DestX:                    destX,
		DestY:                    destY,
		Radius:                   radius,
		AngleDeg:                 60,
		ExactCenter:              true,
		School:                   "physical",
		DamageMult:               dmgMult,
		SkipStructures:           true,
		OnHitBuffs:               []uint32{saiBuffSpaceMark},
		PushTargets:              true,
		PushDist:                 360,
		PushSpeed:                960,
		PushMoveType:             1,
		WallSlamMissingPct:       0.5,
		WallSlamBuff:             saiBuffWallStun,
		WallSlamDelayed:          true,
		RequireHPLossForCallback: true,
		OnAreaHit: func(hitCount int) ActionResult {
			if hitCount <= 0 {
				return ActionResult{}
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			tNow := time.Now().UnixMilli()
			if tNow < s.lastSkillProc {
				return ActionResult{}
			}
			s.lastSkillProc = tNow + 500
			if s.serious {
				return ActionResult{MPGain: 10}
			}
			return s.addStacksLocked(ctx, 1, tNow)
		},
	}}

	return res
}

func (s *SaitamaBehavior) useSkillR(ctx *ActorContext, now int64, aimX, aimY int16) ActionResult {
	var res ActionResult
	res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: saiSkillR, CooldownMS: 8000}}
	res.Moves = []MoveEvent{{TargetID: ctx.ActorID, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}}
	res.Skills = []SkillEvent{{
		Template: saiSkillR,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    aimX,
		DestY:    aimY,
		Ready:    1,
	}}

	s.windupSlot = 10
	s.busyUntilMS = now + 300
	gen := s.castCancelGen
	actorID := ctx.ActorID
	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := aimX, aimY

	res.Delayed = []DelayedAction{{
		DelayMS: 300,
		RunEx: func(dctx *DelayedContext) ActionResult {
			s.mu.Lock()
			cancelled := s.dead || s.castCancelGen != gen || (dctx != nil && dctx.Controlled)
			if !cancelled {
				s.windupSlot = 0
				s.busyUntilMS = 0
			}
			s.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			curX, curY := startX, startY
			if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
				curX, curY = dctx.PosX, dctx.PosY
			}
			cX, cY := Aimed(curX, curY, destX, destY, 360, false)
			var rRes ActionResult
			rRes.SkillStops = []SkillStopEvent{{CasterID: actorID, SkillID: saiSkillR}}
			rRes.Skills = []SkillEvent{{
				Template: saiSkillR,
				StartX:   curX,
				StartY:   curY,
				DestX:    destX,
				DestY:    destY,
				Ready:    0,
			}}
			rRes.AreaHits = []AreaHitEvent{{
				Shape:                    "cone",
				Template:                 saiSkillR,
				StartX:                   curX,
				StartY:                   curY,
				DestX:                    destX,
				DestY:                    destY,
				Radius:                   360,
				AngleDeg:                 60,
				ExactCenter:              true,
				School:                   "physical",
				DamageMult:               1.75,
				OnHitBuffs:               []uint32{saiBuffRSlow},
				PushTargets:              true,
				PushDestX:                cX,
				PushDestY:                cY,
				PushMaxDist:              120,
				PushSpeed:                720,
				PushMoveType:             1,
				RequireHPLossForCallback: true,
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
	if template != saiBasicNormal || ctx.ShieldBlocked {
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
	if ctx.Killed && !ctx.Rescued {
		s.dead = true
		s.castCancelGen++
		wasWindup := s.windupSlot
		s.windupSlot = 0
		s.busyUntilMS = 0
		wasCharging := s.charging
		s.charging = false
		s.chargeStartMS = 0
		s.serious = false
		s.stacks = 0
		s.receivedHP = 0

		var res ActionResult
		if wasWindup == 1 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: saiSkillE})
		} else if wasWindup == 10 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: saiSkillR})
		}
		if wasCharging {
			for _, bid := range saitamaChargeBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
				})
			}
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: saiSkillSpace, CooldownMS: 0, PreserveCooldown: true}}
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: saiSkillSpace})
		}
		return res
	}

	var ccRes ActionResult
	if ctx.Controlled && s.windupSlot != 0 {
		slot := s.windupSlot
		s.windupSlot = 0
		s.busyUntilMS = 0
		s.castCancelGen++
		sk := uint32(saiSkillE)
		if slot == 10 {
			sk = saiSkillR
		}
		ccRes.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sk}}
	}

	if damage <= 0 || s.serious || s.dead {
		return ccRes
	}
	maxHP := 3229.0
	if ctx.MaxHP > 0 {
		maxHP = float64(ctx.MaxHP)
	} else if base, ok := tankBaseStatsTable[saitamaTankID]; ok && base.HP > 0 {
		maxHP = float64(base.HP)
	}
	step := maxHP * 0.05
	s.receivedHP += float64(damage)
	cnt := int(s.receivedHP / step)
	if cnt <= 0 {
		return ccRes
	}
	s.receivedHP -= float64(cnt) * step
	stRes := s.addStacksLocked(ctx, cnt, now)
	stRes.SkillStops = append(stRes.SkillStops, ccRes.SkillStops...)
	return stRes
}

func (s *SaitamaBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult

	// 0. Interrupt E/R windup if hit by hard CC (Python: interrupt on_control)
	if s.windupSlot != 0 && nowMS < s.busyUntilMS && ctx.Controlled {
		slot := s.windupSlot
		s.windupSlot = 0
		s.busyUntilMS = 0
		s.castCancelGen++
		sk := uint32(saiSkillE)
		if slot == 10 {
			sk = saiSkillR
		}
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	} else if s.busyUntilMS > 0 && nowMS >= s.busyUntilMS {
		s.windupSlot = 0
		s.busyUntilMS = 0
	}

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
		res.Cooldowns = append(res.Cooldowns, rel.Cooldowns...)
		res.SkillStops = append(res.SkillStops, rel.SkillStops...)
		res.Skills = append(res.Skills, rel.Skills...)
		res.AreaHits = append(res.AreaHits, rel.AreaHits...)
		res.Delayed = append(res.Delayed, rel.Delayed...)
		res.MPGain += rel.MPGain
		if rel.ClearDamageReduce {
			res.ClearDamageReduce = true
		}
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
