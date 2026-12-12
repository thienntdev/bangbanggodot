package game

import (
	"math"
	"sync"
	"time"
)

const (
	mkTankID uint32 = 10000078

	mkBasicAttack uint32 = 352100
	mkPassiveID   uint32 = 352101

	mkSkillE       uint32 = 352201
	mkBuffHookRoot uint32 = 352201
	mkBulletHook   uint32 = 352501
	mkBuffFlyCrit  uint32 = 352502
	mkBuffFlyDR    uint32 = 352504
	mkBuffFlyCol   uint32 = 352601
	mkBuffFlySlow  uint32 = 352602

	mkSkillSpace uint32 = 352301
	mkBuffSpMark uint32 = 352302

	mkSkillR     uint32 = 352401
	mkBuffRUnstp uint32 = 352404
	mkBuffRSpd   uint32 = 352405
	mkBuffRShd   uint32 = 352406
	mkBuffRBanR  uint32 = 352407
)

func init() {
	RegisterTankBehavior(mkTankID, func() ActorBehavior {
		return &MikasaBehavior{eCharges: 3, spaceCharges: 3, rSlotNo: 10}
	})
}

// MikasaBehavior implements Mikasa (10000078) matching mikasa_actions.py and garage.json.
type MikasaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	eCharges          int
	eNextChargeMS     int64
	spaceCharges      int
	spaceNextChargeMS int64
	flyUntilMS        int64
	hookUntilMS       int64
	hookGen           uint64
	hookBulletID      uint32
	dash              *mkDashState
	readyUntilMS      int64
	rReloadActive     bool
	rReloadGen        uint64
	rSlotNo           uint8
}

type mkDashState struct {
	ep      uint64
	hGen    uint64
	actorID uint32
	startX  int16
	startY  int16
	destX   int16
	destY   int16
	startAt int64
	prevAt  int64
	endAt   int64
	hitSet  map[uint32]bool
}

func (m *MikasaBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.epoch++
	m.eCharges = 3
	m.eNextChargeMS = 0
	m.spaceCharges = 3
	m.spaceNextChargeMS = 0
	m.flyUntilMS = 0
	m.hookUntilMS = 0
	m.hookGen++
	m.hookBulletID = 0
	m.dash = nil
	m.readyUntilMS = 0
	m.rReloadActive = false
	m.rReloadGen = 0
	m.rSlotNo = 10
}

func (m *MikasaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	m.mu.Lock()
	eCount := int8(m.eCharges)
	spCount := int8(m.spaceCharges)
	m.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: mkPassiveID, InstID: mkPassiveID, Stacks: 1},
		},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: mkSkillE, HasCount: true, Count: eCount},
			{SlotNo: 2, SkillID: mkSkillSpace, HasCount: true, Count: spCount},
		},
	}
}

func (m *MikasaBehavior) runDashStep(d *mkDashState, now int64) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d == nil || m.dash != d || m.epoch != d.ep || m.hookGen != d.hGen {
		return ActionResult{}
	}
	dur := float64(d.endAt - d.startAt)
	prevFrac, currFrac := 0.0, 1.0
	if dur > 0 {
		prevFrac = math.Max(0, math.Min(1, float64(d.prevAt-d.startAt)/dur))
		currFrac = math.Max(0, math.Min(1, float64(now-d.startAt)/dur))
	}
	prevX := int16(math.Round(float64(d.startX) + float64(d.destX-d.startX)*prevFrac))
	prevY := int16(math.Round(float64(d.startY) + float64(d.destY-d.startY)*prevFrac))
	currX := int16(math.Round(float64(d.startX) + float64(d.destX-d.startX)*currFrac))
	currY := int16(math.Round(float64(d.startY) + float64(d.destY-d.startY)*currFrac))
	segDestX, segDestY := currX, currY
	var segLen float64
	if currX == prevX && currY == prevY {
		segDestX, segDestY = d.destX, d.destY
	} else {
		segLen = math.Hypot(float64(currX-prevX), float64(currY-prevY))
	}
	res := ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:      "rect",
			Template:   mkSkillE,
			StartX:     prevX,
			StartY:     prevY,
			DestX:      segDestX,
			DestY:      segDestY,
			Radius:     segLen,
			HalfWidth:  48,
			School:     "physical",
			DamageMult: 1.0,
			OnHitBuffs: []uint32{mkBuffFlySlow},
			HitSet:     d.hitSet,
		}},
	}
	if now >= d.endAt {
		m.dash = nil
		res.Objects = m.expireHookLocked()
		res.Buffs = []BuffEvent{{Remove: true, TargetID: d.actorID, InstID: mkBuffFlyCol}}
		return res
	}
	d.prevAt = now
	rem := int(d.endAt - now)
	if rem > 20 {
		rem = 20
	}
	if rem < 1 {
		rem = 1
	}
	res.Delayed = []DelayedAction{{
		DelayMS: rem,
		Run: func() ActionResult {
			return m.runDashStep(d, time.Now().UnixMilli())
		},
	}}
	return res
}

func (m *MikasaBehavior) expireHookLocked() []ObjectEvent {
	m.hookGen++
	m.dash = nil
	if m.hookBulletID == 0 {
		return nil
	}
	id := m.hookBulletID
	m.hookBulletID = 0
	return []ObjectEvent{{Remove: true, ObjectID: id}}
}

func (m *MikasaBehavior) blowHookLocked() []ObjectEvent {
	if m.hookBulletID == 0 {
		return nil
	}
	return []ObjectEvent{{Remove: true, Blow: true, ObjectID: m.hookBulletID}}
}

func (m *MikasaBehavior) endReloadLocked(actorID uint32, expireShield bool) ActionResult {
	if !m.rReloadActive {
		return ActionResult{}
	}
	m.rReloadActive = false
	m.rReloadGen++
	slot := m.rSlotNo
	if slot == 0 {
		slot = 10
	}
	res := ActionResult{
		Buffs: []BuffEvent{
			{Remove: true, TargetID: actorID, InstID: mkBuffRUnstp},
			{Remove: true, TargetID: actorID, InstID: mkBuffRSpd},
			{Remove: true, TargetID: actorID, InstID: mkBuffRBanR},
		},
		Cooldowns: []CooldownEvent{{
			SlotNo:     slot,
			SkillID:    mkSkillR,
			CooldownMS: 7000,
		}},
	}
	if expireShield {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, InstID: mkBuffRShd})
		res.Shields = []ShieldEvent{{TargetID: actorID, MaxHPPct: -0.25}}
	}
	return res
}

func (m *MikasaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixMilli()
	if m.readyUntilMS > now {
		return ActionResult{}
	}
	if m.hookUntilMS > now && slotNo != 3 && slotNo != 10 {
		return ActionResult{}
	}
	if (slotNo == 0 || slotNo == 1 || slotNo == 3 || slotNo == 10) && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   mkBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E (352201 -> 352501): 3 charges (4s), 50 MP, wall-only hook pull
		if m.eCharges <= 0 {
			return ActionResult{}
		}
		m.eCharges--
		if m.eNextChargeMS == 0 {
			m.eNextChargeMS = now + 4000
		}
		pace := GetGamePace()
		hookSpeed := float64(pace.ScaleSkillBulletSpeed(1800))
		if hookSpeed <= 0 {
			hookSpeed = 1800
		}
		dashSpeed := float64(pace.ScaleDashSpeed(720))
		if dashSpeed <= 0 {
			dashSpeed = 720
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, true)
		hookWalls := ctx.BulletWalls
		if hookWalls == nil {
			hookWalls = ctx.Walls
		}
		dashWalls := ctx.DashWalls
		if dashWalls == nil {
			dashWalls = ctx.Walls
		}
		hitWall, frac := SegmentHitsWall(hookWalls, float64(ctx.PosX), float64(ctx.PosY), float64(tx), float64(ty))
		hookDestX, hookDestY := tx, ty
		hookLifeMS := int64(400)
		var latchX, latchY, dashX, dashY int16
		var dist float64
		var hookDelay int
		var dashDur uint32
		hookRootDur := uint32(400)
		if hitWall && frac <= 1.0 {
			latchX = ctx.PosX + int16(math.Round(float64(tx-ctx.PosX)*frac))
			latchY = ctx.PosY + int16(math.Round(float64(ty-ctx.PosY)*frac))
			hookDestX, hookDestY = latchX, latchY
			dashX, dashY = ClipTankMotion(dashWalls, ctx.PosX, ctx.PosY, latchX, latchY, ctx.Bounds)
			latchDist := math.Hypot(float64(latchX-ctx.PosX), float64(latchY-ctx.PosY))
			hookDelay = int(math.Round(latchDist * 1000.0 / hookSpeed))
			if hookDelay < 20 {
				hookDelay = 20
			}
			dist = math.Hypot(float64(dashX-ctx.PosX), float64(dashY-ctx.PosY))
			dashDur = uint32(math.Round(dist * 1000.0 / dashSpeed))
			if dashDur < 50 {
				dashDur = 50
			}
			hookLifeMS = int64(hookDelay) + int64(dashDur)
			hookRootDur = uint32(hookDelay)
			m.hookUntilMS = now + int64(hookDelay)
		} else {
			missDist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
			missDur := int64(math.Round(missDist * 1000.0 / hookSpeed))
			if missDur < 20 {
				missDur = 20
			}
			hookLifeMS = missDur
			hookRootDur = uint32(missDur)
			m.hookUntilMS = now + missDur
		}
		ep := m.epoch
		prevExpired := m.expireHookLocked()
		hGen := m.hookGen
		actorID := ctx.ActorID
		res := ActionResult{
			Objects: prevExpired,
			Cooldowns: []CooldownEvent{{
				SlotNo:       slotNo,
				SkillID:      mkSkillE,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(m.eCharges),
				NextChargeMS: uint64(m.eNextChargeMS),
			}},
			Buffs: []BuffEvent{{
				TargetID:   actorID,
				TemplateID: mkBuffHookRoot,
				InstID:     mkBuffHookRoot,
				Stacks:     1,
				DurationMS: hookRootDur,
			}},
			Fires: []FireEvent{{
				Template:     mkBulletHook,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        hookDestX,
				DestY:        hookDestY,
				Speed:        1800,
				LifeMS:       hookLifeMS,
				DamageMult:   0,
				School:        "physical",
				IgnoreActors:  true,
				ThroughWalls:  hitWall && frac <= 1.0,
				SkipCollision: true,
				OnSpawned: func(bid uint32) {
					m.mu.Lock()
					if m.epoch == ep && m.hookGen == hGen {
						m.hookBulletID = bid
					}
					m.mu.Unlock()
				},
			}},
		}

		if hitWall && frac <= 1.0 {
			startX, startY := ctx.PosX, ctx.PosY
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: hookDelay,
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != ep || m.hookGen != hGen {
						return ActionResult{}
					}
					nowDash := time.Now().UnixMilli()
					m.hookUntilMS = 0
					m.flyUntilMS = nowDash + 1000
					dashState := &mkDashState{
						ep:      ep,
						hGen:    hGen,
						actorID: actorID,
						startX:  startX,
						startY:  startY,
						destX:   dashX,
						destY:   dashY,
						startAt: nowDash,
						prevAt:  nowDash,
						endAt:   nowDash + int64(dashDur),
						hitSet:  make(map[uint32]bool),
					}
					m.dash = dashState
					stepDelay := int(dashDur)
					if stepDelay > 20 {
						stepDelay = 20
					}
					if stepDelay < 1 {
						stepDelay = 1
					}
					return ActionResult{
						Objects: m.blowHookLocked(),
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    dashX,
							DestY:    dashY,
							Speed:    720,
							MoveType: 3,
						}},
						Buffs: []BuffEvent{
							{Remove: true, TargetID: actorID, InstID: mkBuffHookRoot},
							{TargetID: actorID, TemplateID: mkBuffFlyCrit, InstID: mkBuffFlyCrit, Stacks: 1, DurationMS: 1000},
							{TargetID: actorID, TemplateID: mkBuffFlyDR, InstID: mkBuffFlyDR, Stacks: 1, DurationMS: 2000},
							{TargetID: actorID, TemplateID: mkBuffFlyCol, InstID: mkBuffFlyCol, Stacks: 1, DurationMS: dashDur},
						},
						Delayed: []DelayedAction{{
							DelayMS: stepDelay,
							Run: func() ActionResult {
								return m.runDashStep(dashState, time.Now().UnixMilli())
							},
						}},
					}
				},
			})
		} else {
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: int(hookLifeMS),
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != ep || m.hookGen != hGen {
						return ActionResult{}
					}
					m.hookUntilMS = 0
					return ActionResult{
						Objects: m.expireHookLocked(),
						Buffs:   []BuffEvent{{Remove: true, TargetID: actorID, InstID: mkBuffHookRoot}},
					}
				},
			})
		}
		return res

	case 2:
		// Space (352301): 3 charges (4s), 144px spin, 2x crit when flying, 50% lifesteal + stack 352302
		if m.spaceCharges <= 0 {
			return ActionResult{}
		}
		m.spaceCharges--
		if m.spaceNextChargeMS == 0 {
			m.spaceNextChargeMS = now + 4000
		}
		flying := m.flyUntilMS > now
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       slotNo,
				SkillID:      mkSkillSpace,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(m.spaceCharges),
				NextChargeMS: uint64(m.spaceNextChargeMS),
			}},
			Skills: []SkillEvent{{
				Template: mkSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:             "circle",
				Template:          mkSkillSpace,
				StartX:            ctx.PosX,
				StartY:            ctx.PosY,
				DestX:             ctx.PosX,
				DestY:             ctx.PosY,
				Radius:            144,
				School:            "physical",
				DamageMult:        1.0,
				ForceCrit:         flying,
				Lifesteal:         0.50,
				NPCLifesteal:      true,
				StructureDmgMult:  0.75, // In-game text: "Sát thương gây lên công trình giảm 25%."
				MarkBuff:          mkBuffSpMark,
				MarkBonusPerStack: 0.25,
				OnHitBuffs:        []uint32{mkBuffSpMark},
			}},
		}

	case 3, 10:
		// R (352401): cleanse + 150ms windup -> dash 336px BACKWARD (opposite cursor) + 75 MP + 25% MaxHP shield + unstoppable.
		// Per garage.json ("lùi ... ngược hướng con trỏ") and EffectTemplate 352402 (iEffect=18, nEffectValD=4),
		// retreat opposite destX/destY (mikasa_actions.py omitted the inversion).
		// Cooldown (7000ms) starts ONLY after shield (352406) breaks or expires (4000ms).
		if m.rReloadActive {
			return ActionResult{}
		}
		backX := int16(int32(ctx.PosX)*2 - int32(destX))
		backY := int16(int32(ctx.PosY)*2 - int32(destY))
		rawX, rawY := Aimed(ctx.PosX, ctx.PosY, backX, backY, 336, true)
		dashWalls := ctx.DashWalls
		if dashWalls == nil {
			dashWalls = ctx.Walls
		}
		dashX, dashY := ClipTankMotion(dashWalls, ctx.PosX, ctx.PosY, rawX, rawY, ctx.Bounds)
		m.epoch++
		m.hookUntilMS = 0
		m.readyUntilMS = now + 150
		m.rSlotNo = slotNo
		ep := m.epoch
		expiredHook := m.expireHookLocked()
		actorID := ctx.ActorID
		startX, startY := ctx.PosX, ctx.PosY

		return ActionResult{
			CleanseCC: true,
			Objects:   expiredHook,
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    startX,
				DestY:    startY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{
				{Remove: true, TargetID: actorID, InstID: mkBuffFlyCol},
				{TargetID: actorID, TemplateID: mkBuffHookRoot, InstID: mkBuffHookRoot, Stacks: 1, DurationMS: 150},
			},
			Skills: []SkillEvent{{
				Template: mkSkillR,
				TargetID: actorID,
				StartX:   startX,
				StartY:   startY,
				DestX:    dashX,
				DestY:    dashY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 150,
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != ep {
						return ActionResult{}
					}
					m.readyUntilMS = 0
					m.rReloadActive = true
					m.rReloadGen++
					rGen := m.rReloadGen
					return ActionResult{
						CleanseCC: true,
						MPGain:    75,
						Skills: []SkillEvent{{
							Template: mkSkillR,
							TargetID: actorID,
							StartX:   startX,
							StartY:   startY,
							DestX:    dashX,
							DestY:    dashY,
							Ready:    0,
						}},
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    dashX,
							DestY:    dashY,
							Speed:    960,
							MoveType: 3,
						}},
						Shields: []ShieldEvent{{
							TargetID: actorID,
							MaxHPPct: 0.25,
						}},
						Buffs: []BuffEvent{
							{Remove: true, TargetID: actorID, InstID: mkBuffHookRoot},
							{TargetID: actorID, TemplateID: mkBuffRUnstp, InstID: mkBuffRUnstp, Stacks: 1, DurationMS: 4000},
							{TargetID: actorID, TemplateID: mkBuffRSpd, InstID: mkBuffRSpd, Stacks: 1, DurationMS: 4000},
							{TargetID: actorID, TemplateID: mkBuffRShd, InstID: mkBuffRShd, Stacks: 1, DurationMS: 4000},
							{TargetID: actorID, TemplateID: mkBuffRBanR, InstID: mkBuffRBanR, Stacks: 1, DurationMS: 4000},
						},
						Delayed: []DelayedAction{{
							DelayMS: 4000,
							Run: func() ActionResult {
								m.mu.Lock()
								defer m.mu.Unlock()
								if m.epoch != ep || !m.rReloadActive || m.rReloadGen != rGen {
									return ActionResult{}
								}
								return m.endReloadLocked(actorID, true)
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (m *MikasaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	m.mu.Lock()
	defer m.mu.Unlock()

	if ctx.Killed {
		wasReady := m.readyUntilMS > now
		m.epoch++
		m.readyUntilMS = 0
		m.hookUntilMS = 0
		m.flyUntilMS = 0
		res := m.endReloadLocked(ctx.ActorID, false)
		res.Objects = append(res.Objects, m.expireHookLocked()...)
		if wasReady {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: mkSkillR})
		}
		return res
	}
	if ctx.ShieldBroken && m.rReloadActive {
		res := m.endReloadLocked(ctx.ActorID, false)
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: mkBuffRShd})
		return res
	}
	return ActionResult{}
}

func (m *MikasaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == mkBasicAttack && targetID != 0 {
		return ActionResult{MPGain: 5}
	}
	return ActionResult{}
}

func (m *MikasaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	var res ActionResult
	if ctx != nil && ctx.Controlled {
		// Python interrupt(): hook flight (before wall latch) and R 150ms windup can be interrupted by hard CC;
		// successful post-latch hook dash is CC-immune (352601).
		wasReady := m.readyUntilMS > nowMs
		wasHook := m.hookUntilMS > nowMs
		if wasReady || wasHook {
			m.epoch++
			m.readyUntilMS = 0
			m.hookUntilMS = 0
			res.Objects = append(res.Objects, m.expireHookLocked()...)
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: mkBuffHookRoot})
			if wasReady {
				res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: mkSkillR})
			}
		}
	}

	eChanged := false
	for m.eNextChargeMS != 0 && nowMs >= m.eNextChargeMS {
		if m.eCharges < 3 {
			m.eCharges++
			eChanged = true
		}
		if m.eCharges < 3 {
			m.eNextChargeMS += 4000
		} else {
			m.eNextChargeMS = 0
		}
	}
	if eChanged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      mkSkillE,
			HasCount:     true,
			Count:        int8(m.eCharges),
			NextChargeMS: uint64(m.eNextChargeMS),
		})
	}

	spChanged := false
	for m.spaceNextChargeMS != 0 && nowMs >= m.spaceNextChargeMS {
		if m.spaceCharges < 3 {
			m.spaceCharges++
			spChanged = true
		}
		if m.spaceCharges < 3 {
			m.spaceNextChargeMS += 4000
		} else {
			m.spaceNextChargeMS = 0
		}
	}
	if spChanged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       2,
			SkillID:      mkSkillSpace,
			HasCount:     true,
			Count:        int8(m.spaceCharges),
			NextChargeMS: uint64(m.spaceNextChargeMS),
		})
	}
	return res
}
