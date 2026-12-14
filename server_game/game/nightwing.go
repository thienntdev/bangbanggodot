package game

import (
	"math"
	"sync"
	"time"
)

const (
	nwTankID uint32 = 10000114

	nwBasicAttack  uint32 = 390100
	nwBuffMark0    uint32 = 390110
	nwBuffWound1   uint32 = 390115
	nwBuffWound2   uint32 = 390117
	nwBuffDodgeFX  uint32 = 390131
	nwSkillE       uint32 = 390201
	nwBuffEStealth uint32 = 390201
	nwBuffESpd     uint32 = 390202
	nwBuffETrace   uint32 = 390203
	nwBuffEEnh     uint32 = 390204
	nwObjTrace1    uint32 = 390211
	nwObjTrace2    uint32 = 390212
	nwBasicEnh     uint32 = 390221
	nwBuffESil     uint32 = 390222
	nwBuffESlow    uint32 = 390223

	nwSkillSpace  uint32 = 390301
	nwBuffSp1     uint32 = 390301
	nwBuffSp2     uint32 = 390302
	nwBuffSp3     uint32 = 390303
	nwBuffSp4     uint32 = 390304
	nwBuffSpMark  uint32 = 390305
	nwBulletGhost uint32 = 390311

	nwSkillR       uint32 = 390401
	nwBulletReturn uint32 = 390411
	nwBuffRDeb     uint32 = 390413
	nwBuffRCast    uint32 = 390421
)

func init() {
	RegisterTankBehavior(nwTankID, func() ActorBehavior {
		return &NightWingBehavior{}
	})
}

type nwMarkState struct {
	count    int
	expireAt int64
}

// NightWingBehavior implements Night Wing (10000114) matching nightwing_actions.py.
type NightWingBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	readyEpoch    uint64
	readyUntil    int64
	readySkill    uint32
	mp            int32
	nextEnergyAt  int64
	rInitialized  bool
	rCharges      int
	rNextChargeAt int64
	rRechargeMS   int64
	enhanced      bool
	enhancedUntil int64
	marks         map[uint32]*nwMarkState

	traceActive bool
	traceEndAt  int64
	traceNextAt int64
	traceLastX  int16
	traceLastY  int16

	channelActive bool
	channelTarget uint32
	channelCount  int
	channelNextAt int64
}

func (n *NightWingBehavior) maxMP(ctx *ActorContext) int32 {
	if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
		return ctx.Config.MP
	}
	return 100
}

func (n *NightWingBehavior) currentMP(ctx *ActorContext) int32 {
	if ctx != nil && ctx.HasMP {
		return ctx.MP
	}
	return n.mp
}

func (n *NightWingBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now().UnixMilli()
	n.epoch++
	n.readyEpoch++
	n.readyUntil = 0
	n.readySkill = 0
	n.mp = n.maxMP(ctx)
	n.nextEnergyAt = now + 3000
	if !n.rInitialized {
		n.rCharges = 2
		n.rNextChargeAt = 0
		n.rRechargeMS = 8000
		n.rInitialized = true
	}
	n.enhanced = false
	n.enhancedUntil = 0
	n.marks = make(map[uint32]*nwMarkState)
	n.traceActive = false
	n.channelActive = false
}

func (n *NightWingBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	n.mu.Lock()
	rCharges := n.rCharges
	rNext := n.rNextChargeAt
	n.mu.Unlock()
	maxMP := n.maxMP(ctx)
	return ActionResult{
		MPGain:    maxMP,
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nwBasicAttack, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: nwSkillR, CooldownMS: 0, HasCount: true, Count: int8(rCharges), NextChargeMS: uint64(rNext)}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 390101, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 390102, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 390103, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 390104, Stacks: 1, DurationMS: 0},
		},
	}
}

func (n *NightWingBehavior) IsMoveLocked(nowMs int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.readyUntil > 0 && nowMs < n.readyUntil
}

func (n *NightWingBehavior) HasBorrowedBasicActive(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.enhanced && nowMS < n.enhancedUntil
}

func (n *NightWingBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return nwBasicEnh
}

func (n *NightWingBehavior) ShouldHoldBorrowedSession(nowMS int64) bool {
	return n.HasBorrowedBasicActive(nowMS)
}

func (n *NightWingBehavior) BreakBorrowedStealth(actorID uint32) []BuffEvent {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.breakStealthLocked(actorID)
}

func (n *NightWingBehavior) breakStealthLocked(actorID uint32) []BuffEvent {
	n.traceActive = false
	return []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: nwBuffEStealth},
		{Remove: true, TargetID: actorID, TemplateID: nwBuffESpd},
		{Remove: true, TargetID: actorID, TemplateID: nwBuffETrace},
		{Remove: true, TargetID: actorID, TemplateID: nwBuffSp4},
	}
}

func (n *NightWingBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	if ctx.Killed && n.enhanced {
		n.enhanced = false
		n.enhancedUntil = 0
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: nwBuffEEnh})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: nwBasicAttack, PreserveCooldown: true})
	}
	if (ctx.Controlled || ctx.Killed) && n.readyUntil > now && n.readySkill != 0 {
		sk := n.readySkill
		n.readyEpoch++
		n.readyUntil = 0
		n.readySkill = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}
	hpLost := damage > 0 && (!ctx.HasHPLoss || ctx.HPLoss > 0)
	if hpLost {
		res.Buffs = append(res.Buffs, n.breakStealthLocked(ctx.ActorID)...)
	}
	return res
}

func (n *NightWingBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	var res ActionResult

	if !ctx.IsBorrowed && !ctx.AttackerDead && n.nextEnergyAt > 0 && nowMs >= n.nextEnergyAt {
		n.nextEnergyAt = nowMs + 3000
		maxMP := n.maxMP(ctx)
		cur := n.currentMP(ctx)
		if cur < maxMP {
			gain := int32(10)
			if cur+gain > maxMP {
				gain = maxMP - cur
			}
			n.mp = cur + gain
			res.MPGain += gain
		}
	}

	if !ctx.IsBorrowed && n.rCharges < 2 && n.rNextChargeAt > 0 && nowMs >= n.rNextChargeAt {
		step := n.rRechargeMS
		if step <= 0 {
			step = 8000
		}
		changed := false
		for n.rCharges < 2 && n.rNextChargeAt > 0 && nowMs >= n.rNextChargeAt {
			n.rCharges++
			changed = true
			if n.rCharges < 2 {
				n.rNextChargeAt += step
			} else {
				n.rNextChargeAt = 0
			}
		}
		if changed {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       10,
				SkillID:      nwSkillR,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(n.rCharges),
				NextChargeMS: uint64(n.rNextChargeAt),
			})
		}
	}

	if n.enhanced && n.enhancedUntil > 0 && nowMs >= n.enhancedUntil {
		n.enhanced = false
		n.enhancedUntil = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: nwBasicAttack, PreserveCooldown: true})
	}

	if n.traceActive {
		if ctx.AttackerDead || nowMs >= n.traceEndAt || (ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(ctx.ActorID, nwBuffETrace, ctx.ActorID)) {
			n.traceActive = false
		} else if nowMs >= n.traceNextAt {
			n.traceNextAt = nowMs + 750
			if ctx.PosX != n.traceLastX || ctx.PosY != n.traceLastY {
				tx, ty := ctx.PosX, ctx.PosY
				n.traceLastX, n.traceLastY = tx, ty
				res.Objects = append(res.Objects, ObjectEvent{
					Template:        nwObjTrace1,
					PosX:            tx,
					PosY:            ty,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					LifeMS:          500,
					DestroyOnExpire: true,
				})
				epoch := n.epoch
				res.Delayed = append(res.Delayed, DelayedAction{
					DelayMS: 500,
					Run: func() ActionResult {
						n.mu.Lock()
						valid := n.epoch == epoch
						n.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Objects: []ObjectEvent{{
								Template:        nwObjTrace2,
								PosX:            tx,
								PosY:            ty,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								LifeMS:          750,
								DestroyOnExpire: true,
							}},
						}
					},
				})
			}
		}
	}

	if n.channelActive && nowMs >= n.channelNextAt {
		if ctx.AttackerDead || (ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(n.channelTarget)) || (ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(n.channelTarget, nwBuffSpMark, ctx.ActorID)) {
			n.channelActive = false
		} else {
			n.channelCount++
			var tx, ty int16
			for _, a := range ctx.Actors {
				if a.ID == n.channelTarget {
					tx, ty = a.X, a.Y
					break
				}
			}
			if tx == 0 && ty == 0 {
				tx, ty = ctx.TargetX, ctx.TargetY
			}
			if tx == 0 && ty == 0 {
				tx, ty = ctx.PosX+100, ctx.PosY
			}
			res.Fires = append(res.Fires, FireEvent{
				Template:            nwBulletGhost,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               tx,
				DestY:               ty,
				Speed:               1440,
				DamageMult:          0.5,
				ProximityScaleRef:   408,
				School:              "physical",
				TargetID:            n.channelTarget,
				HomingInterceptable: true,
				ThroughWalls:        true,
			})
			if n.channelCount >= 12 {
				n.channelActive = false
			} else {
				n.channelNextAt += 250
			}
		}
	}

	return res
}

func (n *NightWingBehavior) applyMarkLocked(ctx *ActorContext, targetID uint32, now int64, res *ActionResult) {
	maxMP := n.maxMP(ctx)
	cur := n.currentMP(ctx)
	if !ctx.AttackerDead && cur < maxMP {
		gain := int32(5)
		if cur+gain > maxMP {
			gain = maxMP - cur
		}
		n.mp = cur + gain
		res.MPGain += gain
	}
	if n.marks == nil {
		n.marks = make(map[uint32]*nwMarkState)
	}
	m := n.marks[targetID]
	if m == nil || now >= m.expireAt || (m.count > 0 && ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(targetID, nwBuffMark0+uint32(m.count), ctx.ActorID)) {
		m = &nwMarkState{count: 0}
		n.marks[targetID] = m
	}
	m.count++
	m.expireAt = now + 3000
	for t := uint32(390111); t <= 390114; t++ {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: t})
	}
	if m.count < 5 {
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: nwBuffMark0 + uint32(m.count), Stacks: 1, DurationMS: 3000})
	} else {
		delete(n.marks, targetID)
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: nwBuffWound1, Stacks: 1, DurationMS: 3000},
			BuffEvent{TargetID: targetID, TemplateID: nwBuffWound2, Stacks: 1, DurationMS: 3000},
		)
	}
}

func (n *NightWingBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	hpLost := !ctx.ShieldBlocked && (!ctx.HasHPLoss || ctx.HPLoss > 0)

	if template == nwBasicAttack || template == nwBasicEnh {
		n.applyMarkLocked(ctx, targetID, now, &res)
	} else if hpLost && (template == nwBulletGhost || template == nwSkillR || template == nwBulletReturn) {
		n.applyMarkLocked(ctx, targetID, now, &res)
	}

	if template == nwBasicEnh {
		if !ctx.AttackerDead {
			maxMP := n.maxMP(ctx)
			cur := n.currentMP(ctx) + res.MPGain
			if cur < maxMP {
				gain := int32(25)
				if cur+gain > maxMP {
					gain = maxMP - cur
				}
				n.mp = cur + gain
				res.MPGain += gain
			}
		}
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: nwBuffESil, Stacks: 1, DurationMS: 1500},
			BuffEvent{TargetID: targetID, TemplateID: nwBuffESlow, Stacks: 1, DurationMS: 1500},
		)
	}

	if template == nwBulletGhost && !ctx.AttackerDead {
		heal := int32(math.Round(ctx.PhysAttack * 0.25))
		if heal <= 0 {
			heal = 100
		}
		res.HealSelfFlat += heal
	}

	if template == nwSkillR || template == nwBulletReturn {
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: nwBuffRDeb, Stacks: 1, DurationMS: 2000})
		if hpLost && !ctx.AttackerDead {
			res.CooldownPcts = append(res.CooldownPcts, CooldownPctEvent{SlotNo: 1, SkillID: nwSkillE, Factor: 0.9})
		}
	}

	return res
}

func (n *NightWingBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	if n.readyUntil > now {
		return ActionResult{}
	}
	epoch := n.epoch
	startX, startY := ctx.PosX, ctx.PosY
	curMP := n.currentMP(ctx)

	switch slotNo {
	case 0:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		enh := n.enhanced && now < n.enhancedUntil
		if enh && ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(ctx.ActorID, nwBuffEEnh, ctx.ActorID) {
			enh = false
		}
		if ctx.IsBorrowed && !enh {
			n.enhanced = false
			n.enhancedUntil = 0
			return ActionResult{
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nwBasicAttack, PreserveCooldown: true}},
			}
		}
		n.enhanced = false
		n.enhancedUntil = 0

		tpl := nwBasicAttack
		mult := 0.5
		speed := int16(583) // 408px / 0.7s
		var res ActionResult
		res.Buffs = append(res.Buffs, n.breakStealthLocked(ctx.ActorID)...)
		if enh {
			tpl = nwBasicEnh
			mult = 0.75
			speed = 1166 // 408px / 0.35s
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: nwBasicAttack, PreserveCooldown: true}}
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: nwBuffEEnh})
		}
		fireCD := BasicFireCooldownMS(ctx)
		res.Cooldowns = []CooldownEvent{{SlotNo: 0, SkillID: nwBasicAttack, CooldownMS: fireCD, ExactCooldown: true}}
		tx, ty := Aimed(startX, startY, destX, destY, 408, false)
		res.Fires = []FireEvent{{
			Template:          tpl,
			StartX:            startX,
			StartY:            startY,
			DestX:             tx,
			DestY:             ty,
			Speed:             speed,
			DamageMult:        mult,
			ProximityScaleRef: 408,
			School:            "physical",
			Basic:             true,
		}}
		return res

	case 1:
		if !ctx.IsBorrowed {
			if curMP < 15 {
				return ActionResult{}
			}
			n.mp = curMP - 15
		}
		n.enhanced = true
		n.enhancedUntil = now + 6000
		n.traceActive = true
		n.traceEndAt = now + 6000
		n.traceNextAt = now + 500
		n.traceLastX, n.traceLastY = startX, startY
		return ActionResult{
			Skills:    []SkillEvent{{Template: nwSkillE, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: nwSkillE, CooldownMS: 8000}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nwBasicEnh, PreserveCooldown: true}},
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, TemplateID: nwBuffSp4},
				{TargetID: ctx.ActorID, TemplateID: nwBuffEStealth, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: nwBuffESpd, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: nwBuffETrace, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: nwBuffEEnh, Stacks: 1, DurationMS: 6000},
			},
		}

	case 2:
		if curMP < 60 || targetID == 0 {
			return ActionResult{}
		}
		if len(ctx.Actors) > 0 {
			validTarget := false
			for _, a := range ctx.Actors {
				if a.ID == targetID && a.Alive && !a.Untargetable && a.Camp != ctx.Camp && math.Hypot(float64(a.X-startX), float64(a.Y-startY)) <= 480 {
					validTarget = true
					break
				}
			}
			if !validTarget {
				return ActionResult{}
			}
		}
		n.mp = curMP - 60
		n.readyEpoch++
		rEpoch := n.readyEpoch
		n.readyUntil = now + 100
		n.readySkill = nwSkillSpace

		res := ActionResult{
			Skills:    []SkillEvent{{Template: nwSkillSpace, StartX: startX, StartY: startY, DestX: destX, DestY: destY, TargetID: targetID, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: nwSkillSpace, CooldownMS: 25000}},
			Buffs:     n.breakStealthLocked(ctx.ActorID),
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					if n.epoch != epoch || n.readyEpoch != rEpoch {
						n.mu.Unlock()
						return ActionResult{}
					}
					n.readyUntil = 0
					n.readySkill = 0
					if live != nil && live.Controlled {
						n.mu.Unlock()
						return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: nwSkillSpace}}}
					}
					if live != nil && live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
						n.mu.Unlock()
						return ActionResult{}
					}
					chNow := time.Now().UnixMilli()
					n.channelActive = true
					n.channelTarget = targetID
					n.channelCount = 0
					n.channelNextAt = chNow + 250
					n.mu.Unlock()
					return ActionResult{
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: nwBuffSp1, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, TemplateID: nwBuffSp2, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, TemplateID: nwBuffSp3, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, TemplateID: nwBuffSp4, Stacks: 1, DurationMS: 3000},
							{TargetID: targetID, TemplateID: nwBuffSpMark, Stacks: 1, DurationMS: 3150},
						},
					}
				},
			}},
		}
		return res

	case 3, 10:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		if n.rCharges <= 0 || curMP < 25 {
			return ActionResult{}
		}
		n.rCharges--
		recharge := int64(math.Round(8000 * (1.0 - ctx.CDRPct)))
		if recharge < 1000 {
			recharge = 1000
		}
		n.rRechargeMS = recharge
		if n.rNextChargeAt == 0 {
			n.rNextChargeAt = now + recharge
		}
		n.mp = curMP - 25
		n.readyEpoch++
		rEpoch := n.readyEpoch
		n.readyUntil = now + 100
		n.readySkill = nwSkillR
		baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))

		buffs := append(n.breakStealthLocked(ctx.ActorID), BuffEvent{TargetID: ctx.ActorID, TemplateID: nwBuffRCast, Stacks: 1, DurationMS: 2000})
		return ActionResult{
			Skills:    []SkillEvent{{Template: nwSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: nwSkillR, CooldownMS: 4000, HasCount: true, Count: int8(n.rCharges), NextChargeMS: uint64(n.rNextChargeAt)}},
			Buffs:     buffs,
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					valid := n.epoch == epoch && n.readyEpoch == rEpoch
					if valid {
						n.readyUntil = 0
						n.readySkill = 0
					}
					n.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					if live != nil && live.Controlled {
						return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: nwSkillR}}}
					}
					sx, sy := startX, startY
					if live != nil && (live.PosX != 0 || live.PosY != 0) {
						sx, sy = live.PosX, live.PosY
					}
					var fires []FireEvent
					for _, deg := range []float64{0, -30, 30} {
						ang := baseAngle + deg*math.Pi/180.0
						fx := sx + int16(math.Round(408*math.Cos(ang)))
						fy := sy + int16(math.Round(408*math.Sin(ang)))
						fires = append(fires, FireEvent{
							Template:          nwSkillR,
							StartX:            sx,
							StartY:            sy,
							DestX:             fx,
							DestY:             fy,
							Speed:             907, // 408px / 0.45s
							DamageMult:        0.15,
							ProximityScaleRef: 408,
							School:            "physical",
							Piercing:          true,
							BlockEndsBullet:   true,
							ThroughWalls:      true,
							OnEnd: func(endX, endY int16) ActionResult {
								n.mu.Lock()
								aliveEpoch := n.epoch == epoch
								n.mu.Unlock()
								if !aliveEpoch {
									return ActionResult{}
								}
								return ActionResult{
									Fires: []FireEvent{{
										Template:            nwBulletReturn,
										StartX:              endX,
										StartY:              endY,
										DestX:               sx,
										DestY:               sy,
										Speed:               1303, // 456px / 0.35s
										DamageMult:          0.3,
										ProximityScaleRef:   408,
										School:              "physical",
										TargetID:            ctx.ActorID,
										HomingInterceptable: true,
										ReturnToCaster:      true,
										Piercing:            true,
										BlockEndsBullet:     true,
										ThroughWalls:        true,
										LifeMS:              2000,
									}},
								}
							},
						})
					}
					return ActionResult{Fires: fires}
				},
			}},
		}
	}

	return ActionResult{}
}
