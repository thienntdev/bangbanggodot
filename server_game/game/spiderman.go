package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000008, func() ActorBehavior {
		return &SpiderManBehavior{rCount: 3}
	})
}

const (
	spiderManTankID = 10000008

	// Skill IDs
	spiderBasicNormal   = 303100
	spiderBasicEnhanced = 303131
	spiderSkillE        = 303201
	spiderSkillSpace    = 303301
	spiderSkillSpacePre = 303311
	spiderSkillR        = 303401
	spiderSkillRWeb     = 303402

	// Buff IDs
	spiderBuffSense     = 303111 // Spider-Sense FX on skill cast (500ms)
	spiderBuffBasicLock = 303112 // block basic briefly after R (250ms)
	spiderBuffBasicSwap = 303113 // swap Slot 0 to 303131 (3s)
	spiderBuffSpdStack  = 303121 // +10% move speed/stack (max 5, 3s)
	spiderBuffVampStack = 303122 // +10% energy lifesteal/stack (max 5, 3s)
	spiderBuffSafe      = 303136 // damage immunity after 303131 hit (500ms)
	spiderBuffEDashFX   = 303202 // E dash FX
	spiderBuffEDash2    = 303203 // E dash state
	spiderBuffESlow     = 303213 // -50% slow (2s)
	spiderBuffEFX1      = 303214 // E hit FX (350ms)
	spiderBuffEFX2      = 303215 // E hit FX (350ms)
	spiderBuffFieldSlow = 303303 // Space -50% slow (2s)
	spiderBuffFieldVuln = 303305 // Space +30% incoming damage (1s)
	spiderBuffWebPoison = 303403 // R web DoT (2s)
	spiderBuffWebSlow   = 303404 // R web -50% slow (1s)
	spiderBuffWebFX     = 303405 // R web FX (1s)
	spiderBuffWebSelfFX = 303406 // R web caster FX (1s)
	spiderBuffWebRoot   = 303141 // R web root when pulled into web by 303131 (1s)
)

type spiderWeb struct {
	objID          uint32
	x, y           int16
	endMS          int64
	nextTick       int64
	nextPresenceMS int64
}

type spiderField struct {
	objID          uint32
	x, y           int16
	endMS          int64
	nextTick       int64
	nextPresenceMS int64
	nextCDRMS      int64
}

// SpiderManBehavior implements Spider Man (10000008) combat logic matching BangBang_Offline/server/spider_actions.py.
// Damage school: energy. Resource: 100 MP (regen +5 MP/s, E costs 25 MP, E hit +25 MP, Space +20 MP/s).
type SpiderManBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch        uint64
	lastMPRegenMS    int64
	basicLockUntilMS int64

	enhancedUntilMS int64
	rCount          int
	rNextChargeMS   int64
	webSeq          uint64
	pendingWebs     map[uint64]bool

	webs   []*spiderWeb
	fields []*spiderField
}

func (s *SpiderManBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	s.castEpoch++
	s.lastMPRegenMS = now
	s.basicLockUntilMS = 0
	s.enhancedUntilMS = 0
	s.rCount = 3
	s.rNextChargeMS = 0
	s.webSeq = 0
	s.pendingWebs = make(map[uint64]bool)
	s.webs = nil
	s.fields = nil
}

func (s *SpiderManBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 303101, InstID: 303101, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: 303102, InstID: 303102, Stacks: 1},
		},
	}
}

func (s *SpiderManBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if ctx.SlotOnCD {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	if s.lastMPRegenMS == 0 {
		s.lastMPRegenMS = now
	}

	switch slotNo {
	case 0:
		return s.useBasic(ctx, now)
	case 1:
		return s.useSkillE(ctx, now)
	case 2:
		return s.useSkillSpace(ctx)
	case 3, 10:
		return s.useSkillR(ctx, now)
	}
	return ActionResult{}
}

func (s *SpiderManBehavior) useBasic(ctx *ActorContext, now int64) ActionResult {
	if s.basicLockUntilMS > now {
		return ActionResult{}
	}
	fireRateMS := uint32(950)
	if bs := GetTankBaseStats(spiderManTankID); bs != nil && bs.FireRateMS > 0 {
		fireRateMS = uint32(bs.FireRateMS)
	}
	if s.enhancedUntilMS > now {
		s.enhancedUntilMS = 0
		epoch := s.castEpoch
		startX, startY := ctx.PosX, ctx.PosY
		destX, destY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 480, true)

		var res ActionResult
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: spiderBasicEnhanced, CooldownMS: fireRateMS}}
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: spiderBuffBasicSwap, InstID: spiderBuffBasicSwap, Remove: true},
		}
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: spiderBasicNormal}}
		res.Delayed = []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				s.mu.Lock()
				cancelled := s.castEpoch != epoch
				s.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					Fires: []FireEvent{{
						Template:   spiderBasicEnhanced,
						StartX:     startX,
						StartY:     startY,
						DestX:      destX,
						DestY:      destY,
						Speed:      686,
						DamageMult: 1.05, // In-game text (garage.json 303401): 105% Energy Damage
						School:     "energy",
						Basic:      true,
					}},
				}
			},
		}}
		return res
	}

	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 408, true)
	return ActionResult{
		Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: spiderBasicNormal, CooldownMS: fireRateMS}},
		Fires: []FireEvent{{
			Template:   spiderBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      583,
			DamageMult: 1.0,
			School:     "energy",
			Basic:      true,
		}},
	}
}

func (s *SpiderManBehavior) useSkillE(ctx *ActorContext, now int64) ActionResult {
	startX, startY := ctx.PosX, ctx.PosY
	intendedX, intendedY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 360, true)
	destX, destY := ClipTankMotion(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
	dist := math.Hypot(float64(destX-startX), float64(destY-startY))
	if dist < 1 {
		dist = 1
	}
	durMS := uint32(math.Round(dist * 1000.0 / 720.0))
	if durMS < 50 {
		durMS = 50
	}

	// Check if dash passes through any active R web (144px) -> absorb & reset E CD
	resetE := false
	var remaining []*spiderWeb
	var absorbedObjs []ObjectEvent
	for _, w := range s.webs {
		if now < w.endMS && pointToSegmentDist(float64(w.x), float64(w.y), float64(startX), float64(startY), float64(destX), float64(destY)) <= 144 {
			resetE = true
			if w.objID != 0 {
				absorbedObjs = append(absorbedObjs, ObjectEvent{Remove: true, DestroyOnExpire: true, ObjectID: w.objID})
			}
			continue
		}
		if now < w.endMS {
			remaining = append(remaining, w)
		}
	}
	s.webs = remaining

	actorID := ctx.ActorID
	var res ActionResult
	res.ImmuneMS = 500
	res.Objects = absorbedObjs
	cdMS := uint32(8000)
	if resetE {
		cdMS = 0
	}
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: spiderSkillE, CooldownMS: cdMS}}
	res.Moves = []MoveEvent{{
		TargetID: actorID,
		DestX:    destX,
		DestY:    destY,
		Speed:    720,
		MoveType: 3,
	}}
	res.Skills = []SkillEvent{{
		Template: spiderSkillE,
		StartX:   startX,
		StartY:   startY,
		DestX:    destX,
		DestY:    destY,
	}}
	res.Buffs = []BuffEvent{
		{TargetID: actorID, TemplateID: spiderBuffSense, InstID: spiderBuffSense, Stacks: 1, DurationMS: 500},
		{TargetID: actorID, TemplateID: spiderBuffEDashFX, InstID: spiderBuffEDashFX, Stacks: 1, DurationMS: durMS},
		{TargetID: actorID, TemplateID: spiderBuffEDash2, InstID: spiderBuffEDash2, Stacks: 1, DurationMS: durMS},
	}
	res.AreaHits = []AreaHitEvent{{
		Shape:      "rect",
		Template:   spiderSkillE,
		StartX:     startX,
		StartY:     startY,
		DestX:      destX,
		DestY:      destY,
		Radius:     dist,
		HalfWidth:  72,
		School:        "energy",
		DamageMult:    2.46,
		HealPowerMult: 0.75,
		MarkBuff:      spiderBuffFieldVuln,
		MarkBonusMult: 1.3,
		OnHitBuffs:    []uint32{spiderBuffESlow, spiderBuffEFX1, spiderBuffEFX2},
		OnAreaHit: func(hitCount int) ActionResult {
			if hitCount <= 0 {
				return ActionResult{}
			}
			return ActionResult{
				MPGain: 25, // In-game text (garage.json 303201): "+25 MP (chỉ hồi một lần mỗi lần lao)"
				Buffs: []BuffEvent{
					{TargetID: actorID, TemplateID: spiderBuffSpdStack, InstID: spiderBuffSpdStack, Stacks: 0, DurationMS: 3000},
					{TargetID: actorID, TemplateID: spiderBuffVampStack, InstID: spiderBuffVampStack, Stacks: 0, DurationMS: 3000},
				},
			}
		},
	}}
	return res
}

func (s *SpiderManBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	epoch := s.castEpoch
	actorID := ctx.ActorID
	camp := ctx.Camp
	posX, posY := ctx.PosX, ctx.PosY

	var res ActionResult
	res.BypassMPCost = true
	res.ImmuneMS = 500
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: spiderSkillSpace, CooldownMS: 25000}}
	res.Skills = []SkillEvent{{
		Template: spiderSkillSpace,
		TargetID: actorID,
		StartX:   posX,
		StartY:   posY,
		DestX:    posX,
		DestY:    posY,
	}}
	res.Buffs = []BuffEvent{{
		TargetID: actorID, TemplateID: spiderBuffSense, InstID: spiderBuffSense, Stacks: 1, DurationMS: 500,
	}}
	res.Objects = []ObjectEvent{{
		Template:        spiderSkillSpacePre,
		PosX:            posX,
		PosY:            posY,
		Camp:            camp,
		OwnerID:         actorID,
		LifeMS:          500,
		DestroyOnExpire: true,
	}}

	res.Delayed = []DelayedAction{{
		DelayMS: 500,
		Run: func() ActionResult {
			s.mu.Lock()
			if s.castEpoch != epoch {
				s.mu.Unlock()
				return ActionResult{}
			}
			tNow := time.Now().UnixMilli()
			field := &spiderField{
				x:              posX,
				y:              posY,
				endMS:          tNow + 6000,
				nextTick:       tNow + 1000,
				nextPresenceMS: tNow,
				nextCDRMS:      tNow + 200,
			}
			s.fields = append(s.fields, field)
			s.mu.Unlock()

			return ActionResult{
				Objects: []ObjectEvent{{
					Template:        spiderSkillSpace,
					PosX:            posX,
					PosY:            posY,
					Camp:            camp,
					OwnerID:         actorID,
					LifeMS:          6000,
					DestroyOnExpire: true,
					OnSpawned: func(objID uint32) {
						s.mu.Lock()
						field.objID = objID
						s.mu.Unlock()
					},
				}},
			}
		},
	}}

	return res
}

func (s *SpiderManBehavior) useSkillR(ctx *ActorContext, now int64) ActionResult {
	if s.rCount <= 0 {
		return ActionResult{}
	}
	s.rCount--
	if s.rNextChargeMS == 0 {
		s.rNextChargeMS = now + 6000
	}

	s.basicLockUntilMS = now + 250
	s.enhancedUntilMS = now + 3000
	epoch := s.castEpoch
	actorID := ctx.ActorID
	camp := ctx.Camp
	startX, startY := ctx.PosX, ctx.PosY
	intendedX, intendedY := Aimed(startX, startY, ctx.TargetX, ctx.TargetY, 480, false)
	destX, destY := ClipTankMotion(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
	dist := math.Hypot(float64(destX-startX), float64(destY-startY))
	flyMS := int(math.Round(dist * 1000.0 / 1000.0))
	if flyMS < 50 {
		flyMS = 50
	}
	s.webSeq++
	webToken := s.webSeq
	if s.pendingWebs == nil {
		s.pendingWebs = make(map[uint64]bool)
	}
	s.pendingWebs[webToken] = true

	var res ActionResult
	res.BypassMPCost = true
	res.ImmuneMS = 500
	cdMS := uint32(1500)
	if s.rCount == 0 && s.rNextChargeMS > now {
		cdMS = uint32(s.rNextChargeMS - now)
	}
	res.Cooldowns = []CooldownEvent{{
		SlotNo:       10,
		SkillID:      spiderSkillR,
		CooldownMS:   cdMS,
		HasCount:     true,
		Count:        int8(s.rCount),
		NextChargeMS: uint64(s.rNextChargeMS),
	}}
	res.Buffs = []BuffEvent{
		{TargetID: actorID, TemplateID: spiderBuffSense, InstID: spiderBuffSense, Stacks: 1, DurationMS: 500},
		{TargetID: actorID, TemplateID: spiderBuffBasicLock, InstID: spiderBuffBasicLock, Stacks: 1, DurationMS: 250},
		{TargetID: actorID, TemplateID: spiderBuffBasicSwap, InstID: spiderBuffBasicSwap, Stacks: 1, DurationMS: 3000},
	}
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: spiderBasicEnhanced}}

	res.Delayed = []DelayedAction{{
		DelayMS: 100,
		Run: func() ActionResult {
			s.mu.Lock()
			cancelled := s.castEpoch != epoch
			s.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			var shot ActionResult
			shot.Fires = []FireEvent{{
				Template:   spiderSkillR,
				StartX:     startX,
				StartY:     startY,
				DestX:      destX,
				DestY:      destY,
				Speed:      1000,
				DamageMult: 1.05,
				School:     "energy",
			}}
			shot.Delayed = []DelayedAction{{
				DelayMS: flyMS,
				Run: func() ActionResult {
					s.mu.Lock()
					if s.castEpoch != epoch || !s.pendingWebs[webToken] {
						s.mu.Unlock()
						return ActionResult{}
					}
					delete(s.pendingWebs, webToken)
					tNow := time.Now().UnixMilli()
					web := &spiderWeb{
						x:              destX,
						y:              destY,
						endMS:          tNow + 8000,
						nextTick:       tNow + 1000,
						nextPresenceMS: tNow,
					}
					s.webs = append(s.webs, web)
					s.mu.Unlock()
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        spiderSkillRWeb,
							PosX:            destX,
							PosY:            destY,
							Camp:            camp,
							OwnerID:         actorID,
							LifeMS:          8000,
							DestroyOnExpire: true,
							OnSpawned: func(objID uint32) {
								s.mu.Lock()
								web.objID = objID
								s.mu.Unlock()
							},
						}},
					}
				},
			}}
			return shot
		},
	}}

	return res
}

func (s *SpiderManBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	switch template {
	case spiderBasicEnhanced:
		res.ImmuneMS = 500
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: spiderBuffSafe, InstID: spiderBuffSafe, Stacks: 1, DurationMS: 500},
		}
		dist := math.Hypot(float64(ctx.TargetX-ctx.PosX), float64(ctx.TargetY-ctx.PosY))
		if dist > 72 {
			half := (dist - 72.0) / 2.0
			midX, midY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, int16(math.Round(half)), true)
			clippedX, clippedY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, midX, midY, ctx.Bounds)
			res.Moves = append(res.Moves, MoveEvent{
				TargetID: ctx.ActorID,
				DestX:    clippedX,
				DestY:    clippedY,
				Speed:    720,
				MoveType: 3,
			})
			if targetID != 0 {
				pullDist := math.Hypot(float64(ctx.TargetX-ctx.PosX), float64(ctx.TargetY-ctx.PosY))
				pullDurMS := uint32(math.Round(((pullDist - 72.0) / 2.0) * 1000.0 / 720.0))
				if pullDurMS < 50 {
					pullDurMS = 50
				}
				pullX, pullY := Aimed(ctx.TargetX, ctx.TargetY, ctx.PosX, ctx.PosY, int16(math.Round(half)), true)
				clippedPullX, clippedPullY := ClipTankMotion(ctx.Walls, ctx.TargetX, ctx.TargetY, pullX, pullY, ctx.Bounds)
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: targetID,
					DestX:    clippedPullX,
					DestY:    clippedPullY,
					Speed:    720,
					MoveType: 1,
				})
				for _, bid := range []uint32{303132, 303133, 303134, 303135} {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID:   targetID,
						TemplateID: bid,
						InstID:     bid,
						Stacks:     1,
						DurationMS: pullDurMS,
					})
				}
				now := time.Now().UnixMilli()
				for _, w := range s.webs {
					if now < w.endMS && pointToSegmentDist(float64(w.x), float64(w.y), float64(ctx.TargetX), float64(ctx.TargetY), float64(clippedPullX), float64(clippedPullY)) <= 72 {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:   targetID,
							TemplateID: spiderBuffWebRoot,
							InstID:     spiderBuffWebRoot,
							Stacks:     1,
							DurationMS: 1000,
						})
						break
					}
				}
			}
		}
	case spiderSkillR:
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: spiderBuffSpdStack, InstID: spiderBuffSpdStack, Stacks: 0, DurationMS: 3000},
			{TargetID: ctx.ActorID, TemplateID: spiderBuffVampStack, InstID: spiderBuffVampStack, Stacks: 0, DurationMS: 3000},
		}
		// Spawn R web immediately at hit position (cancelling the max-range delayed web)
		var minTok uint64
		for tok := range s.pendingWebs {
			if minTok == 0 || tok < minTok {
				minTok = tok
			}
		}
		if minTok != 0 {
			delete(s.pendingWebs, minTok)
			tNow := time.Now().UnixMilli()
			hitX, hitY := ctx.TargetX, ctx.TargetY
			web := &spiderWeb{
				x:              hitX,
				y:              hitY,
				endMS:          tNow + 8000,
				nextTick:       tNow + 1000,
				nextPresenceMS: tNow,
			}
			s.webs = append(s.webs, web)
			res.Objects = []ObjectEvent{{
				Template:        spiderSkillRWeb,
				PosX:            hitX,
				PosY:            hitY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          8000,
				DestroyOnExpire: true,
				OnSpawned: func(objID uint32) {
					s.mu.Lock()
					web.objID = objID
					s.mu.Unlock()
				},
			}}
		}
	}
	return res
}

func (s *SpiderManBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	s.castEpoch++
	wasEnhanced := s.enhancedUntilMS > 0
	s.basicLockUntilMS = 0
	s.enhancedUntilMS = 0
	s.pendingWebs = nil

	var res ActionResult
	for _, w := range s.webs {
		if w.objID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{Remove: true, DestroyOnExpire: true, ObjectID: w.objID})
		}
	}
	for _, f := range s.fields {
		if f.objID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{Remove: true, DestroyOnExpire: true, ObjectID: f.objID})
		}
	}
	s.webs = nil
	s.fields = nil

	if wasEnhanced {
		res.Buffs = []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: spiderBuffBasicSwap, InstID: spiderBuffBasicSwap, Remove: true},
		}
		res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: spiderBasicNormal}}
	}
	return res
}

func (s *SpiderManBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult

	// 1. Passive MP regen: +5 MP / 1000ms
	if s.lastMPRegenMS == 0 {
		s.lastMPRegenMS = nowMS
	} else if nowMS-s.lastMPRegenMS >= 1000 {
		ticks := int32((nowMS - s.lastMPRegenMS) / 1000)
		s.lastMPRegenMS += int64(ticks) * 1000
		res.MPGain += 5 * ticks
	}

	// 2. Enhanced basic 303113 expiry
	if s.enhancedUntilMS > 0 && nowMS >= s.enhancedUntilMS {
		s.enhancedUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: spiderBasicNormal})
	}

	// 3. R charge recharge (max 3, every 6000ms)
	if s.rNextChargeMS > 0 && nowMS >= s.rNextChargeMS {
		prevCount := s.rCount
		for s.rCount < 3 && nowMS >= s.rNextChargeMS {
			s.rCount++
			s.rNextChargeMS += 6000
		}
		if s.rCount >= 3 {
			s.rNextChargeMS = 0
		}
		if s.rCount != prevCount {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       10,
				SkillID:      spiderSkillR,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(s.rCount),
				NextChargeMS: uint64(s.rNextChargeMS),
			})
		}
	}

	// 4. Space fields: presence (303303/303305) every 500ms, damage/regen/CDR every 1000ms
	actorID := ctx.ActorID
	var activeFields []*spiderField
	for _, f := range s.fields {
		if nowMS >= f.endMS {
			continue
		}
		if nowMS >= f.nextPresenceMS {
			f.nextPresenceMS += 500
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:          "circle",
				Template:       spiderSkillSpace,
				StartX:         f.x,
				StartY:         f.y,
				DestX:          f.x,
				DestY:          f.y,
				Radius:         300,
				NoDamage:       true,
				SkipStructures: true,
				OnHitBuffs:     []uint32{spiderBuffFieldSlow, spiderBuffFieldVuln},
			})
		}
		if nowMS >= f.nextCDRMS {
			steps := (nowMS-f.nextCDRMS)/200 + 1
			f.nextCDRMS += steps * 200
			if math.Hypot(float64(ctx.PosX-f.x), float64(ctx.PosY-f.y)) <= 300 {
				reduceMS := uint32(steps * 200)
				res.CooldownPcts = append(res.CooldownPcts,
					CooldownPctEvent{SlotNo: 1, SkillID: spiderSkillE, ReduceMS: reduceMS},
					CooldownPctEvent{SlotNo: 10, SkillID: spiderSkillR, ReduceMS: reduceMS},
				)
				if s.rNextChargeMS > 0 {
					s.rNextChargeMS -= int64(reduceMS)
					if s.rNextChargeMS <= nowMS {
						prevCount := s.rCount
						for s.rCount < 3 && nowMS >= s.rNextChargeMS {
							s.rCount++
							s.rNextChargeMS += 6000
						}
						if s.rCount >= 3 {
							s.rNextChargeMS = 0
						}
						if s.rCount != prevCount {
							res.Cooldowns = append(res.Cooldowns, CooldownEvent{
								SlotNo:       10,
								SkillID:      spiderSkillR,
								CooldownMS:   0,
								HasCount:     true,
								Count:        int8(s.rCount),
								NextChargeMS: uint64(s.rNextChargeMS),
							})
						}
					}
				}
			}
		}
		if nowMS >= f.nextTick {
			f.nextTick += 1000
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:          "circle",
				Template:       spiderSkillSpace,
				StartX:         f.x,
				StartY:         f.y,
				DestX:          f.x,
				DestY:          f.y,
				Radius:         300,
				School:         "energy",
				DamageMult:     0.30, // In-game text (garage.json 303301): 30% Energy Damage/s
				SkipStructures: true,
				OnHitBuffs:     []uint32{spiderBuffFieldSlow, spiderBuffFieldVuln},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{
							{TargetID: actorID, TemplateID: spiderBuffSpdStack, InstID: spiderBuffSpdStack, Stacks: 0, DurationMS: 3000},
							{TargetID: actorID, TemplateID: spiderBuffVampStack, InstID: spiderBuffVampStack, Stacks: 0, DurationMS: 3000},
						},
					}
				},
			})
			if math.Hypot(float64(ctx.PosX-f.x), float64(ctx.PosY-f.y)) <= 300 {
				res.MPGain += 10 // In-game text (garage.json 303301): +10 MP/s
			}
		}
		activeFields = append(activeFields, f)
	}
	s.fields = activeFields

	// 5. R webs: presence (303403/303404/303405) every 250ms, DoT damage every 1000ms
	var activeWebs []*spiderWeb
	for _, w := range s.webs {
		if nowMS >= w.endMS {
			continue
		}
		if nowMS >= w.nextPresenceMS {
			w.nextPresenceMS += 250
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   spiderSkillRWeb,
				StartX:     w.x,
				StartY:     w.y,
				DestX:      w.x,
				DestY:      w.y,
				Radius:     72,
				NoDamage:   true,
				OnHitBuffs: []uint32{spiderBuffWebPoison, spiderBuffWebSlow, spiderBuffWebFX},
			})
		}
		if nowMS >= w.nextTick {
			w.nextTick += 1000
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   spiderSkillRWeb,
				StartX:     w.x,
				StartY:     w.y,
				DestX:      w.x,
				DestY:      w.y,
				Radius:     72,
				School:     "energy",
				DamageMult: 0.5,
				OnHitBuffs: []uint32{spiderBuffWebPoison, spiderBuffWebSlow, spiderBuffWebFX},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						Buffs: []BuffEvent{
							{TargetID: actorID, TemplateID: spiderBuffSpdStack, InstID: spiderBuffSpdStack, Stacks: 0, DurationMS: 3000},
							{TargetID: actorID, TemplateID: spiderBuffVampStack, InstID: spiderBuffVampStack, Stacks: 0, DurationMS: 3000},
						},
					}
				},
			})
		}
		activeWebs = append(activeWebs, w)
	}
	s.webs = activeWebs

	return res
}

func pointToSegmentDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	lenSq := dx*dx + dy*dy
	if lenSq == 0 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	projX := ax + t*dx
	projY := ay + t*dy
	return math.Hypot(px-projX, py-projY)
}
