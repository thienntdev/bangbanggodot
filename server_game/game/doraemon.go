package game

import (
	"math"
	"sync"
	"time"
)

const (
	doraTankID uint32 = 10000080

	doraBasicAttack uint32 = 354100
	doraPassiveID   uint32 = 354101
	doraBuffSpdHit  uint32 = 354111
	doraBuffFly1    uint32 = 354121
	doraBuffFly2    uint32 = 354122
	doraBuffFlyCD   uint32 = 354123
	doraBuffFly4    uint32 = 354124
	doraBuffFly5    uint32 = 354125
	doraBuffFly6    uint32 = 354126
	doraBuffFlyEnd  uint32 = 354131

	doraSkillE      uint32 = 354201
	doraObjTrapWarn uint32 = 354202
	doraObjTrapOpen uint32 = 354203
	doraBuffTrapSil uint32 = 354203
	doraBuffTrapSlw uint32 = 354204
	doraBuffEMark   uint32 = 354208
	doraBuffTrapHoT uint32 = 354209
	doraBuffTrapMP  uint32 = 354210

	doraSkillSpace       uint32 = 354301
	doraBuffSpMark       uint32 = 354303
	doraBuffRoot         uint32 = 354304
	doraObjSpWarn        uint32 = 354305

	doraSkillR           uint32 = 354401
	doraBuffPortalStasis uint32 = 354404

	doraBasicSpeedPPS     int16   = 686
	doraBasicLifeMS       int64   = 700
	doraBasicHitRadius    float64 = 36
	doraTrapRadius        float64 = 84
	doraSpaceRadius       float64 = 168
	doraPortalRadius      float64 = 72
	doraLowHPThreshold    float64 = 0.30
	doraPassiveICDMS      int64   = 30000
	doraFlightDurationMS  int64   = 4000
)

func init() {
	RegisterTankBehavior(doraTankID, func() ActorBehavior {
		return &DoraemonBehavior{}
	})
}

type doraMarkKey struct {
	targetID uint32
	kind     string // "e" or "space"
}

type doraMarkInfo struct {
	castToken   uint64
	expiresAtMS int64
}

type doraReactionKey struct {
	eToken   uint64
	spToken  uint64
	targetID uint32
}

type doraReadyState struct {
	token     uint64
	lifeEpoch uint64
	power     float64
	destX     int16
	destY     int16
	warnObjID uint32
	endsAtMS  int64
}

type doraTrapCast struct {
	token            uint64
	spawnGen         uint64
	x                int16
	y                int16
	power            float64
	scheduledStartMS int64
	baseObjID        uint32
	warnObjID        uint32
	openObjID        uint32
}

type doraPortalState struct {
	objID    uint32
	posX     int16
	posY     int16
	power    float64
	spawnGen uint64
	endAtMS  int64
	prevAtMS int64
	prevPos  map[uint32][2]int16
	active   bool
}

// DoraemonBehavior implements Doraemon (10000080) matching doraemon_actions.py and Skill/Buff XML.
// Passive Bamboo Copter uses 4000ms (garage 354401, XML 354121..126, Python) + 500ms portal-exit immunity.
type DoraemonBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	actorID          uint32
	camp             uint8
	alive            bool
	spawnGen         uint64
	lifeEpoch        uint64
	nextToken        uint64
	spawnBuffSent    bool
	passiveReadyAtMS int64
	flightUntilMS    int64
	ready            *doraReadyState

	trapNextDamageAtMS map[uint32]int64
	marks              map[doraMarkKey]doraMarkInfo
	reactions          map[doraReactionKey]bool
	portals            []*doraPortalState
}

func (d *DoraemonBehavior) nextTokenLocked() uint64 {
	d.nextToken++
	return d.nextToken
}

func (d *DoraemonBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if ctx != nil {
		d.actorID = ctx.ActorID
		d.camp = ctx.Camp
	}
	d.alive = true
	d.spawnGen++
	d.lifeEpoch++
	d.spawnBuffSent = false
	d.flightUntilMS = 0
	d.ready = nil
	for _, p := range d.portals {
		p.active = false
	}
	d.portals = nil
}

// OnSpawnResult applies Doraemon passive 354101 immediately on spawn/respawn.
func (d *DoraemonBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	d.mu.Lock()
	d.actorID = ctx.ActorID
	d.camp = ctx.Camp
	d.alive = true
	d.spawnBuffSent = true
	d.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: doraPassiveID,
			InstID:     doraPassiveID,
			Stacks:     1,
		}},
	}
}

// IsMoveLocked reports whether Doraemon is currently locked during the 50ms Space cast windup.
func (d *DoraemonBehavior) IsMoveLocked(nowMS int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ready != nil && nowMS < d.ready.endsAtMS
}

func (d *DoraemonBehavior) effectiveEnergyPower(ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.EnergyAttack > 0 {
			return ctx.EnergyAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			return ctx.Config.Combat.EnergyAtk
		}
	}
	return 100
}

func (d *DoraemonBehavior) slotCooldownExact(ctx *ActorContext, slotNo uint8, baseMS uint32) uint32 {
	if baseMS == 0 {
		return 0
	}
	cdr := 0.0
	if ctx != nil {
		cdr = ctx.CDRPct
	}
	if cdr <= 0 {
		return baseMS
	}
	v := uint32(math.Round(float64(baseMS) * (1.0 - cdr)))
	if v < 500 {
		return 500
	}
	return v
}

func (d *DoraemonBehavior) endFlightLocked(actorID uint32, now int64, hasBuffFrom func(tid, bid, cid uint32) bool) []BuffEvent {
	if d.flightUntilMS <= now {
		return nil
	}
	if hasBuffFrom != nil && !hasBuffFrom(actorID, doraBuffFly1, 0) {
		d.flightUntilMS = 0
		return nil
	}
	d.flightUntilMS = 0
	return []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly1, InstID: doraBuffFly1},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly2, InstID: doraBuffFly2},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly4, InstID: doraBuffFly4},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly5, InstID: doraBuffFly5},
		{Remove: true, TargetID: actorID, TemplateID: doraBuffFly6, InstID: doraBuffFly6},
		{TargetID: actorID, CasterID: actorID, TemplateID: doraBuffFlyEnd, InstID: doraBuffFlyEnd, Stacks: 1, DurationMS: 1000},
	}
}

func (d *DoraemonBehavior) interruptReadyLocked(actorID uint32) []SkillStopEvent {
	if d.ready == nil {
		return nil
	}
	d.ready = nil
	return []SkillStopEvent{{CasterID: actorID, SkillID: doraSkillSpace}}
}

func (d *DoraemonBehavior) clearPortalsLocked() []ObjectEvent {
	if len(d.portals) == 0 {
		return nil
	}
	var objs []ObjectEvent
	for _, p := range d.portals {
		if p.active && p.objID != 0 {
			objs = append(objs, ObjectEvent{
				Remove:          true,
				ObjectID:        p.objID,
				DestroyOnExpire: false,
			})
		}
		p.active = false
	}
	d.portals = nil
	return objs
}

func (d *DoraemonBehavior) pruneMarksLocked(now int64) {
	if len(d.marks) == 0 {
		d.reactions = nil
		return
	}
	activeTokens := make(map[uint64]bool, len(d.marks))
	for k, m := range d.marks {
		if m.expiresAtMS <= now {
			delete(d.marks, k)
		} else {
			activeTokens[m.castToken] = true
		}
	}
	for rk := range d.reactions {
		if !activeTokens[rk.eToken] && !activeTokens[rk.spToken] {
			delete(d.reactions, rk)
		}
	}
}

func (d *DoraemonBehavior) triggerPairedReactionLocked(
	tid uint32,
	castToken uint64,
	kind string,
	actorID uint32,
	skillTemplate uint32,
	nowMS int64,
	hasBuffFrom func(tid, tpl, cid uint32) bool,
	preAppliedOther bool,
) (ActionResult, bool) {
	if d.marks == nil {
		d.marks = make(map[doraMarkKey]doraMarkInfo)
	}
	if d.reactions == nil {
		d.reactions = make(map[doraReactionKey]bool)
	}
	d.marks[doraMarkKey{targetID: tid, kind: kind}] = doraMarkInfo{
		castToken:   castToken,
		expiresAtMS: nowMS + 3000,
	}

	otherKind := "space"
	otherTpl := doraBuffSpMark
	if kind == "space" {
		otherKind = "e"
		otherTpl = doraBuffEMark
	}
	other, ok := d.marks[doraMarkKey{targetID: tid, kind: otherKind}]
	if !ok || other.expiresAtMS <= nowMS {
		return ActionResult{}, false
	}
	if !preAppliedOther && hasBuffFrom != nil && !hasBuffFrom(tid, otherTpl, actorID) {
		return ActionResult{}, false
	}

	pair := doraReactionKey{targetID: tid}
	if kind == "e" {
		pair.eToken = castToken
		pair.spToken = other.castToken
	} else {
		pair.eToken = other.castToken
		pair.spToken = castToken
	}
	if d.reactions[pair] {
		return ActionResult{}, false
	}

	pairCopy := pair
	return ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:                   "circle",
			Template:                skillTemplate,
			TargetID:                tid,
			Radius:                  9999,
			ExactCenter:             true,
			School:                  "true",
			TargetMaxHPPct:          0.10,
			SkipNPCs:                true,
			RequireTargetBuff:       otherTpl,
			RequireTargetBuffCaster: actorID,
			OnHitBuffs:              []uint32{doraBuffRoot},
			OnAreaHitTargets: func(hit []uint32) ActionResult {
				if len(hit) == 0 {
					return ActionResult{}
				}
				d.mu.Lock()
				if d.reactions == nil {
					d.reactions = make(map[doraReactionKey]bool)
				}
				d.reactions[pairCopy] = true
				d.mu.Unlock()
				return ActionResult{}
			},
		}},
	}, true
}

func (d *DoraemonBehavior) trapTickLocked(cast *doraTrapCast, actorID uint32, camp uint8, index int, live *DelayedContext, nowMS int64) ActionResult {
	var res ActionResult
	if live != nil {
		allyHeal := int32(math.Round(cast.power * 2.09))
		if allyHeal < 1 {
			allyHeal = 1
		}
		for _, a := range live.Actors {
			if !a.Alive || a.IsStructure {
				continue
			}
			if live.IsTargetAlive != nil && !live.IsTargetAlive(a.ID) {
				continue
			}
			if live.IsTargetInStasis != nil && live.IsTargetInStasis(a.ID) {
				continue
			}
			if math.Hypot(float64(a.X-cast.x), float64(a.Y-cast.y)) > doraTrapRadius {
				continue
			}
			if a.Camp == camp {
				if a.ID == actorID && cast.spawnGen != d.spawnGen {
					continue
				}
				if live.HasBuffFrom != nil && live.HasBuffFrom(a.ID, doraBuffTrapHoT, 0) {
					continue
				}
				res.CleanseTargetIDs = append(res.CleanseTargetIDs, a.ID)
				res.Heals = append(res.Heals, HealEvent{TargetID: a.ID, Amount: allyHeal})
				res.TargetMPs = append(res.TargetMPs, TargetMPEvent{TargetID: a.ID, Delta: 30})
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: a.ID, CasterID: actorID, TemplateID: doraBuffTrapHoT, InstID: doraBuffTrapHoT, Stacks: 1, DurationMS: 3500},
					BuffEvent{TargetID: a.ID, CasterID: actorID, TemplateID: doraBuffTrapMP, InstID: doraBuffTrapMP, Stacks: 1, DurationMS: 3500},
				)
				continue
			}

			// Enemy inside Time Trap: Silence (354203) + Slow (354204) on every 250ms tick.
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: a.ID, CasterID: actorID, TemplateID: doraBuffTrapSil, InstID: doraBuffTrapSil, Stacks: 1, DurationMS: 1000},
				BuffEvent{TargetID: a.ID, CasterID: actorID, TemplateID: doraBuffTrapSlw, InstID: doraBuffTrapSlw, Stacks: 1, DurationMS: 1000},
			)
			if index > 0 && index%2 == 0 {
				if d.trapNextDamageAtMS == nil {
					d.trapNextDamageAtMS = make(map[uint32]int64)
				}
				schedNow := cast.scheduledStartMS + int64(index)*250
				if d.trapNextDamageAtMS[a.ID] <= schedNow {
					d.trapNextDamageAtMS[a.ID] = schedNow + 500
					targetID := a.ID
					hasBuffSnapshot := live.HasBuffFrom
					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:                    "circle",
						Template:                 doraSkillE,
						TargetID:                 targetID,
						StartX:                   cast.x,
						StartY:                   cast.y,
						DestX:                    cast.x,
						DestY:                    cast.y,
						Radius:                   doraTrapRadius,
						ExactCenter:              true,
						School:                   "energy",
						RawOverride:              cast.power * 0.5,
						Periodic:                 true,
						SkipNPCs:                 true,
						RequireHPLossForCallback: true,
						OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
							if len(hitTargets) == 0 {
								return ActionResult{}
							}
							tNow := time.Now().UnixMilli()
							d.mu.Lock()
							defer d.mu.Unlock()
							var markRes ActionResult
							markRes.Buffs = append(markRes.Buffs, BuffEvent{
								PreAreaHit: true,
								TargetID:   targetID,
								CasterID:   actorID,
								TemplateID: doraBuffEMark,
								InstID:     doraBuffEMark,
								Stacks:     1,
								DurationMS: 3000,
							})
							if rxRes, triggered := d.triggerPairedReactionLocked(targetID, cast.token, "e", actorID, doraSkillE, tNow, hasBuffSnapshot, false); triggered {
								markRes.AreaHits = append(markRes.AreaHits, rxRes.AreaHits...)
							}
							return markRes
						},
					})
				}
			}
		}
	}

	if index >= 12 {
		if cast.baseObjID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: cast.baseObjID, DestroyOnExpire: false})
		}
		if cast.openObjID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: cast.openObjID, DestroyOnExpire: false})
		}
		return res
	}

	nextIdx := index + 1
	res.Delayed = append(res.Delayed, DelayedAction{
		DelayMS:     250,
		RunEvenDead: true,
		RunEx: func(nextLive *DelayedContext) ActionResult {
			tNow := time.Now().UnixMilli()
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.trapTickLocked(cast, actorID, camp, nextIdx, nextLive, tNow)
		},
	})
	return res
}

func (d *DoraemonBehavior) pollPortalLocked(portal *doraPortalState, actorID uint32, camp uint8, defaultBounds ArenaBounds, fallbackWalls []WallRect, live *DelayedContext, nowMS int64) ActionResult {
	if !d.alive || !portal.active {
		return ActionResult{}
	}

	var chosen *ActorPosSnapshot
	bestFrac := 2.0
	if live != nil {
		if portal.prevPos == nil {
			portal.prevPos = make(map[uint32][2]int16)
		}
		nextPrev := make(map[uint32][2]int16, len(live.Actors))
		for i := range live.Actors {
			a := &live.Actors[i]
			nextPrev[a.ID] = [2]int16{a.X, a.Y}
			if !a.Alive || a.Camp != camp || a.IsStructure {
				continue
			}
			if live.IsTargetAlive != nil && !live.IsTargetAlive(a.ID) {
				continue
			}
			// Note: doraemon_actions.py:180 allows EffectType 21 (e.g. respawn shield) & 26 stealth into R portals,
			// rejecting only stasis/exile, Bamboo Copter 354121, and untargetable airborne 364409.
			if live.IsTargetInStasis != nil && live.IsTargetInStasis(a.ID) {
				continue
			}
			if live.HasBuffFrom != nil && (live.HasBuffFrom(a.ID, doraBuffFly1, 0) || live.HasBuffFrom(a.ID, 364409, 0)) {
				continue
			}
			if a.ID == actorID && d.flightUntilMS > nowMS {
				continue
			}
			px, py := a.X, a.Y
			if prev, ok := portal.prevPos[a.ID]; ok {
				px, py = prev[0], prev[1]
			}
			hit, frac := SegmentCircleContact(float64(px), float64(py), float64(a.X), float64(a.Y), float64(portal.posX), float64(portal.posY), doraPortalRadius)
			if hit && (chosen == nil || frac < bestFrac || (frac == bestFrac && a.ID < chosen.ID)) {
				bestFrac = frac
				chosen = a
			}
		}
		portal.prevPos = nextPrev
	}

	if chosen != nil {
		portal.active = false
		d.removePortalRefLocked(portal)
		allyID := chosen.ID
		allyX, allyY := chosen.X, chosen.Y
		var allyEntryGen uint32
		if live != nil && live.TargetGen != nil {
			allyEntryGen = live.TargetGen(allyID)
		}
		travelGen := portal.spawnGen
		power := portal.power
		travelPosX, travelPosY := allyX, allyY

		return ActionResult{
			Objects: []ObjectEvent{{
				Remove:          true,
				ObjectID:        portal.objID,
				DestroyOnExpire: true,
			}},
			Moves: []MoveEvent{{
				TargetID: allyID,
				DestX:    allyX,
				DestY:    allyY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{{
				TargetID:   allyID,
				CasterID:   actorID,
				TemplateID: doraBuffPortalStasis,
				InstID:     doraBuffPortalStasis,
				Stacks:     1,
				DurationMS: 1000,
			}},
			Delayed: []DelayedAction{{
				DelayMS:     1000,
				RunEvenDead: true,
				RunEx: func(exitLive *DelayedContext) ActionResult {
					d.mu.Lock()
					doraAlive := d.alive
					curGen := d.spawnGen
					d.mu.Unlock()

					if exitLive != nil {
						if exitLive.IsTargetAlive != nil && !exitLive.IsTargetAlive(allyID) {
							return ActionResult{}
						}
						if exitLive.TargetGen != nil && exitLive.TargetGen(allyID) != allyEntryGen {
							return ActionResult{}
						}
					}

					destX, destY := travelPosX, travelPosY
					if doraAlive && curGen == travelGen {
						if exitLive != nil {
							foundDora := false
							for _, a := range exitLive.Actors {
								if a.ID == actorID && a.Alive {
									destX, destY = a.X, a.Y
									foundDora = true
									break
								}
							}
							if !foundDora {
								destX, destY = exitLive.PosX, exitLive.PosY
							}
						}
					}

					curAllyX, curAllyY := travelPosX, travelPosY
					bounds := defaultBounds
					walls := fallbackWalls
					if exitLive != nil {
						for _, a := range exitLive.Actors {
							if a.ID == allyID {
								curAllyX, curAllyY = a.X, a.Y
								break
							}
						}
						if exitLive.Bounds.Right > exitLive.Bounds.Left && exitLive.Bounds.Bottom > exitLive.Bounds.Top {
							bounds = exitLive.Bounds
						}
						if len(exitLive.DashWalls) > 0 {
							walls = exitLive.DashWalls
						}
					}
					destX, destY = ClearTankLanding(walls, curAllyX, curAllyY, destX, destY, bounds)

					healAmt := int32(math.Round(power * 2.13))
					if healAmt < 1 {
						healAmt = 1
					}
					return ActionResult{
						Buffs: []BuffEvent{{
							Remove:     true,
							TargetID:   allyID,
							TemplateID: doraBuffPortalStasis,
							InstID:     doraBuffPortalStasis,
						}},
						Moves: []MoveEvent{{
							TargetID: allyID,
							DestX:    destX,
							DestY:    destY,
							Speed:    0,
							MoveType: 5,
						}},
						Heals: []HealEvent{{
							TargetID: allyID,
							Amount:   healAmt,
						}},
						TargetImmunes: []TargetImmuneEvent{{
							TargetID:   allyID,
							DurationMS: 500,
						}},
					}
				},
			}},
		}
	}

	if nowMS >= portal.endAtMS {
		portal.active = false
		d.removePortalRefLocked(portal)
		return ActionResult{
			Objects: []ObjectEvent{{
				Remove:          true,
				ObjectID:        portal.objID,
				DestroyOnExpire: false,
			}},
		}
	}

	nextDelay := 50
	if rem := int(portal.endAtMS - nowMS); rem > 0 && rem < nextDelay {
		nextDelay = rem
	}
	if nextDelay < 10 {
		nextDelay = 10
	}
	portal.prevAtMS = nowMS
	return ActionResult{
		Delayed: []DelayedAction{{
			DelayMS: nextDelay,
			RunEx: func(nextLive *DelayedContext) ActionResult {
				tNow := time.Now().UnixMilli()
				d.mu.Lock()
				defer d.mu.Unlock()
				return d.pollPortalLocked(portal, actorID, camp, defaultBounds, fallbackWalls, nextLive, tNow)
			},
		}},
	}
}

func (d *DoraemonBehavior) removePortalRefLocked(target *doraPortalState) {
	for i, p := range d.portals {
		if p == target {
			d.portals = append(d.portals[:i], d.portals[i+1:]...)
			return
		}
	}
}

func (d *DoraemonBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.actorID == 0 {
		d.alive = true
	}
	if !d.alive {
		return ActionResult{}
	}
	d.actorID = ctx.ActorID
	d.camp = ctx.Camp
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	if d.ready != nil && now < d.ready.endsAtMS {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if ctx.CanCastSlot != nil && !ctx.CanCastSlot(0) {
			return ActionResult{}
		}
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		if tx == ctx.PosX && ty == ctx.PosY {
			return ActionResult{}
		}
		fireCD := uint32(1000)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = ctx.FireIntervalMS
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       doraBasicAttack,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
			Fires: []FireEvent{{
				Template:   doraBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      doraBasicSpeedPPS,
				HitRadius:  doraBasicHitRadius,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		cancelFlight := d.endFlightLocked(ctx.ActorID, now, ctx.HasBuffFrom)
		power := d.effectiveEnergyPower(ctx)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		cast := &doraTrapCast{
			token:            d.nextTokenLocked(),
			spawnGen:         d.spawnGen,
			x:                tx,
			y:                ty,
			power:            power,
			scheduledStartMS: now + 500,
		}
		actorID := ctx.ActorID
		camp := ctx.Camp
		effCD := d.slotCooldownExact(ctx, 1, 8000)

		return ActionResult{
			Buffs: cancelFlight,
			Cooldowns: []CooldownEvent{{
				SlotNo:        1,
				SkillID:       doraSkillE,
				CooldownMS:    effCD,
				ExactCooldown: true,
			}},
			Objects: []ObjectEvent{
				{
					Template:   doraSkillE,
					PosX:       tx,
					PosY:       ty,
					Camp:       camp,
					OwnerID:    actorID,
					ObjectKind: 4,
					OnSpawned: func(id uint32) {
						d.mu.Lock()
						cast.baseObjID = id
						d.mu.Unlock()
					},
				},
				{
					Template:   doraObjTrapWarn,
					PosX:       tx,
					PosY:       ty,
					Camp:       camp,
					OwnerID:    actorID,
					ObjectKind: 4,
					OnSpawned: func(id uint32) {
						d.mu.Lock()
						cast.warnObjID = id
						d.mu.Unlock()
					},
				},
			},
			Delayed: []DelayedAction{{
				DelayMS:     500,
				RunEvenDead: true,
				RunEx: func(openLive *DelayedContext) ActionResult {
					openNow := time.Now().UnixMilli()
					d.mu.Lock()
					defer d.mu.Unlock()
					openRes := ActionResult{}
					if cast.warnObjID != 0 {
						openRes.Objects = append(openRes.Objects, ObjectEvent{
							Remove:          true,
							ObjectID:        cast.warnObjID,
							DestroyOnExpire: false,
						})
					}
					openRes.Objects = append(openRes.Objects, ObjectEvent{
						Template:   doraObjTrapOpen,
						PosX:       tx,
						PosY:       ty,
						Camp:       camp,
						OwnerID:    actorID,
						ObjectKind: 4,
						OnSpawned: func(id uint32) {
							d.mu.Lock()
							cast.openObjID = id
							d.mu.Unlock()
						},
					})
					tickRes := d.trapTickLocked(cast, actorID, camp, 0, openLive, openNow)
					openRes.Buffs = append(openRes.Buffs, tickRes.Buffs...)
					openRes.Heals = append(openRes.Heals, tickRes.Heals...)
					openRes.TargetMPs = append(openRes.TargetMPs, tickRes.TargetMPs...)
					openRes.CleanseTargetIDs = append(openRes.CleanseTargetIDs, tickRes.CleanseTargetIDs...)
					openRes.AreaHits = append(openRes.AreaHits, tickRes.AreaHits...)
					openRes.Delayed = append(openRes.Delayed, tickRes.Delayed...)
					return openRes
				},
			}},
		}

	case 2:
		cancelFlight := d.endFlightLocked(ctx.ActorID, now, ctx.HasBuffFrom)
		power := d.effectiveEnergyPower(ctx)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		readyToken := d.nextTokenLocked()
		lifeEpoch := d.lifeEpoch
		ready := &doraReadyState{
			token:     readyToken,
			lifeEpoch: lifeEpoch,
			power:     power,
			destX:     tx,
			destY:     ty,
			endsAtMS:  now + 50,
		}
		d.ready = ready
		actorID := ctx.ActorID
		camp := ctx.Camp
		effCD := d.slotCooldownExact(ctx, 2, 25000)

		warnLifeMS := 700
		if s := GetGamePace().SkillBulletSpeedScale; s > 0 && s < 1.0 {
			scaled := int(math.Round(600.0/s)) + 100
			if scaled > warnLifeMS {
				warnLifeMS = scaled
			}
		}

		return ActionResult{
			Buffs: cancelFlight,
			Cooldowns: []CooldownEvent{{
				SlotNo:        2,
				SkillID:       doraSkillSpace,
				CooldownMS:    effCD,
				ExactCooldown: true,
			}},
			Moves: []MoveEvent{{
				TargetID: actorID,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: doraSkillSpace,
				TargetID: actorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Objects: []ObjectEvent{{
				Template:   doraObjSpWarn,
				PosX:       tx,
				PosY:       ty,
				Camp:       camp,
				OwnerID:    actorID,
				ObjectKind: 4,
				LifeMS:     warnLifeMS,
				OnSpawned: func(id uint32) {
					d.mu.Lock()
					ready.warnObjID = id
					d.mu.Unlock()
				},
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				RunEx: func(live *DelayedContext) ActionResult {
					d.mu.Lock()
					if !d.alive || d.lifeEpoch != lifeEpoch || d.ready != ready {
						d.mu.Unlock()
						return ActionResult{}
					}
					if live != nil && (live.Stunned || live.SelfExiled || (live.CanCastSlot != nil && !live.CanCastSlot(2)) || (live.CanCastSlot == nil && live.Controlled)) {
						stops := d.interruptReadyLocked(actorID)
						d.mu.Unlock()
						return ActionResult{SkillStops: stops}
					}
					d.ready = nil
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					d.mu.Unlock()

					dist := math.Hypot(float64(tx-sx), float64(ty-sy))
					spd := int16(math.Round(dist * 1000.0 / 600.0))
					if spd < 1 {
						spd = 1
					}
					spaceLifeMS := int64(0)
					if dist <= 0 {
						spaceLifeMS = 600
					}

					onBlockedFn := func() ActionResult {
						d.mu.Lock()
						wid := ready.warnObjID
						d.mu.Unlock()
						if wid == 0 {
							return ActionResult{}
						}
						return ActionResult{
							Objects: []ObjectEvent{{Remove: true, ObjectID: wid, DestroyOnExpire: false}},
						}
					}

					onEndFn := func(endX, endY int16) ActionResult {
						d.mu.Lock()
						wid := ready.warnObjID
						d.mu.Unlock()

						var endRes ActionResult
						if wid != 0 {
							endRes.Objects = append(endRes.Objects, ObjectEvent{Remove: true, ObjectID: wid, DestroyOnExpire: false})
						}
						endRes.AreaHits = []AreaHitEvent{{
							Shape:                    "circle",
							Template:                 doraSkillSpace,
							StartX:                   endX,
							StartY:                   endY,
							DestX:                    endX,
							DestY:                    endY,
							Radius:                   doraSpaceRadius,
							ExactCenter:              true,
							School:                   "energy",
							RawOverride:              power * 3.35,
							SkipNPCs:                 true,
							RequireHPLossForCallback: false,
							OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
								if len(hitTargets) == 0 {
									return ActionResult{}
								}
								hitNow := time.Now().UnixMilli()
								var subRes ActionResult
								for _, tid := range hitTargets {
									targetID := tid
									subRes.AreaHits = append(subRes.AreaHits, AreaHitEvent{
										Shape:        "circle",
										Template:     doraSkillSpace,
										TargetID:     targetID,
										Radius:       9999,
										ExactCenter:  true,
										NoDamage:     true,
										SkipNPCs:     true,
										PushTargets:  true,
										PushDestX:    endX,
										PushDestY:    endY,
										PushSpeed:    0,
										PushMoveType: 5,
										OnHitBuffs:   []uint32{doraBuffSpMark},
										OnAreaHitTargets: func(living []uint32) ActionResult {
											if len(living) == 0 {
												return ActionResult{}
											}
											d.mu.Lock()
											defer d.mu.Unlock()
											rxRes, triggered := d.triggerPairedReactionLocked(targetID, readyToken, "space", actorID, doraSkillSpace, hitNow, nil, true)
											if !triggered {
												return ActionResult{}
											}
											return rxRes
										},
									})
								}
								return subRes
							},
						}}
						return endRes
					}

					return ActionResult{
						Fires: []FireEvent{{
							Template:          doraSkillSpace,
							StartX:            sx,
							StartY:            sy,
							DestX:             tx,
							DestY:             ty,
							Speed:             spd,
							LifeMS:            spaceLifeMS,
							KeepAliveFullLife: dist <= 0,
							DamageMult:        0,
							School:           "energy",
							ThroughWalls:     true,
							IgnoreActors:     true,
							BlockEndsBullet:  true,
							SkipDirectDamage: true,
							OnBlocked:        onBlockedFn,
							OnEnd:            onEndFn,
						}},
					}
				},
			}},
		}

	case 3, 10:
		cancelFlight := d.endFlightLocked(ctx.ActorID, now, ctx.HasBuffFrom)
		power := d.effectiveEnergyPower(ctx)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		walls := ctx.DashWalls
		if len(walls) == 0 {
			walls = ctx.Walls
		}
		px, py := ClearTankLanding(walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(px-ctx.PosX), float64(py-ctx.PosY))
		spd := int16(math.Round(dist * 1000.0 / 500.0))
		if spd < 1 {
			spd = 1
		}
		rLifeMS := int64(0)
		if dist <= 0 {
			rLifeMS = 500
		}
		actorID := ctx.ActorID
		camp := ctx.Camp
		lifeEpoch := d.lifeEpoch
		spawnGen := d.spawnGen
		bounds := ctx.Bounds
		effCD := d.slotCooldownExact(ctx, 10, 8000)

		return ActionResult{
			Buffs: cancelFlight,
			Cooldowns: []CooldownEvent{{
				SlotNo:        10,
				SkillID:       doraSkillR,
				CooldownMS:    effCD,
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:            doraSkillR,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               px,
				DestY:               py,
				Speed:               spd,
				LifeMS:              rLifeMS,
				KeepAliveFullLife:   dist <= 0,
				DamageMult:          0,
				School:              "energy",
				ThroughWalls:        true,
				IgnoreActors:        true,
				SkipProjectileBlock: true,
				SkipDirectDamage:    true,
				OnEnd: func(endX, endY int16) ActionResult {
					endNow := time.Now().UnixMilli()
					d.mu.Lock()
					if !d.alive || d.lifeEpoch != lifeEpoch {
						d.mu.Unlock()
						return ActionResult{}
					}
					portal := &doraPortalState{
						posX:     endX,
						posY:     endY,
						power:    power,
						spawnGen: spawnGen,
						endAtMS:  endNow + 4000,
						prevAtMS: endNow,
						prevPos:  make(map[uint32][2]int16),
						active:   true,
					}
					d.mu.Unlock()

					return ActionResult{
						Objects: []ObjectEvent{{
							Template:   doraSkillR,
							PosX:       endX,
							PosY:       endY,
							Camp:       camp,
							OwnerID:    actorID,
							ObjectKind: 4,
							ShouldSpawn: func() bool {
								d.mu.Lock()
								defer d.mu.Unlock()
								return portal.active && d.alive && d.lifeEpoch == lifeEpoch
							},
							OnSpawned: func(id uint32) {
								d.mu.Lock()
								portal.objID = id
								if portal.active && d.alive && d.lifeEpoch == lifeEpoch {
									d.portals = append(d.portals, portal)
								}
								d.mu.Unlock()
							},
						}},
						Delayed: []DelayedAction{{
							DelayMS: 50,
							RunEx: func(pollLive *DelayedContext) ActionResult {
								tNow := time.Now().UnixMilli()
								d.mu.Lock()
								defer d.mu.Unlock()
								return d.pollPortalLocked(portal, actorID, camp, bounds, walls, pollLive, tNow)
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (d *DoraemonBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	if ctx.Killed {
		d.alive = false
		d.lifeEpoch++
		d.flightUntilMS = 0
		return ActionResult{
			SkillStops: d.interruptReadyLocked(ctx.ActorID),
			Objects:    d.clearPortalsLocked(),
		}
	}

	if !d.alive {
		return ActionResult{}
	}
	if ctx.HasHPLoss {
		if ctx.HPLoss <= 0 {
			return ActionResult{}
		}
	} else if damage <= 0 {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	buffs := []BuffEvent{{
		TargetID:   ctx.ActorID,
		CasterID:   ctx.ActorID,
		TemplateID: doraBuffSpdHit,
		InstID:     doraBuffSpdHit,
		Stacks:     1,
		DurationMS: 2000,
	}}
	if ctx.MaxHP > 0 && float64(ctx.HP) < float64(ctx.MaxHP)*doraLowHPThreshold && now >= d.passiveReadyAtMS {
		d.passiveReadyAtMS = now + doraPassiveICDMS
		d.flightUntilMS = now + doraFlightDurationMS
		buffs = append(buffs,
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: doraBuffFly1, InstID: doraBuffFly1, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: doraBuffFly2, InstID: doraBuffFly2, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: doraBuffFlyCD, InstID: doraBuffFlyCD, Stacks: 1, DurationMS: 30000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: doraBuffFly4, InstID: doraBuffFly4, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: doraBuffFly5, InstID: doraBuffFly5, Stacks: 1, DurationMS: 4000},
			BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: doraBuffFly6, InstID: doraBuffFly6, Stacks: 1, DurationMS: 4000},
		)
	}
	return ActionResult{Buffs: buffs}
}

func (d *DoraemonBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	var res ActionResult
	if !d.spawnBuffSent {
		d.actorID = ctx.ActorID
		d.camp = ctx.Camp
		d.alive = true
		d.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: doraPassiveID,
			InstID:     doraPassiveID,
			Stacks:     1,
		})
	}

	d.pruneMarksLocked(nowMs)

	if d.ready != nil {
		sealed := !d.alive || ctx.Stunned || ctx.SelfExiled ||
			(ctx.CanCastSlot != nil && !ctx.CanCastSlot(2)) ||
			(ctx.CanCastSlot == nil && ctx.Controlled)
		if sealed {
			res.SkillStops = append(res.SkillStops, d.interruptReadyLocked(ctx.ActorID)...)
		}
	}
	return res
}
