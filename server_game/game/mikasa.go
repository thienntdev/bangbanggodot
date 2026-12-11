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
	readyUntilMS      int64
	rReloadActive     bool
	rReloadGen        uint64
	rSlotNo           uint8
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

func (m *MikasaBehavior) endReloadLocked(actorID uint32) ActionResult {
	if !m.rReloadActive {
		return ActionResult{}
	}
	m.rReloadActive = false
	m.rReloadGen++
	slot := m.rSlotNo
	if slot == 0 {
		slot = 10
	}
	return ActionResult{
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
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
		hitWall, frac := SegmentHitsWall(ctx.Walls, float64(ctx.PosX), float64(ctx.PosY), float64(tx), float64(ty))
		hookLifeMS := int64(400)
		var latchX, latchY, dashX, dashY int16
		var dist float64
		var hookDelay int
		var dashDur uint32
		hookRootDur := uint32(400)
		if hitWall && frac <= 1.0 {
			latchX = ctx.PosX + int16(math.Round(float64(tx-ctx.PosX)*frac))
			latchY = ctx.PosY + int16(math.Round(float64(ty-ctx.PosY)*frac))
			dashX, dashY = ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, latchX, latchY, ctx.Bounds)
			hookDelay = int(math.Round(frac * 400.0))
			if hookDelay < 20 {
				hookDelay = 20
			}
			dist = math.Hypot(float64(dashX-ctx.PosX), float64(dashY-ctx.PosY))
			dashDur = uint32(math.Round(dist * 1000.0 / 720.0))
			if dashDur < 50 {
				dashDur = 50
			}
			hookLifeMS = int64(hookDelay) + int64(dashDur)
			hookRootDur = uint32(hookDelay)
			m.hookUntilMS = now + int64(hookDelay)
		} else {
			m.hookUntilMS = now + 400
		}
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:       slotNo,
				SkillID:      mkSkillE,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(m.eCharges),
				NextChargeMS: uint64(m.eNextChargeMS),
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: mkBuffHookRoot,
				InstID:     mkBuffHookRoot,
				Stacks:     1,
				DurationMS: hookRootDur,
			}},
			Fires: []FireEvent{{
				Template:     mkBulletHook,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1800,
				LifeMS:       hookLifeMS,
				DamageMult:   0,
				School:       "physical",
				IgnoreActors: true,
				ThroughWalls: hitWall && frac <= 1.0,
			}},
		}

		if hitWall && frac <= 1.0 {
			ep := m.epoch
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: hookDelay,
				Run: func() ActionResult {
					m.mu.Lock()
					defer m.mu.Unlock()
					if m.epoch != ep {
						return ActionResult{}
					}
					m.hookUntilMS = 0
					m.flyUntilMS = time.Now().UnixMilli() + 1000
					return ActionResult{
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    dashX,
							DestY:    dashY,
							Speed:    720,
							MoveType: 3,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:      "rect",
							Template:   mkSkillE,
							StartX:     ctx.PosX,
							StartY:     ctx.PosY,
							DestX:      dashX,
							DestY:      dashY,
							Radius:     dist,
							HalfWidth:  48,
							School:     "physical",
							DamageMult: 1.0,
							OnHitBuffs: []uint32{mkBuffFlySlow},
						}},
						Buffs: []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, InstID: mkBuffHookRoot},
							{TargetID: ctx.ActorID, TemplateID: mkBuffFlyCrit, InstID: mkBuffFlyCrit, Stacks: 1, DurationMS: 1000},
							{TargetID: ctx.ActorID, TemplateID: mkBuffFlyDR, InstID: mkBuffFlyDR, Stacks: 1, DurationMS: 2000},
							{TargetID: ctx.ActorID, TemplateID: mkBuffFlyCol, InstID: mkBuffFlyCol, Stacks: 1, DurationMS: dashDur},
						},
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
		mult := 1.0
		if flying {
			mult = 2.0
		}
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
				Shape:            "circle",
				Template:         mkSkillSpace,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            ctx.PosX,
				DestY:            ctx.PosY,
				Radius:           144,
				School:           "physical",
				DamageMult:       mult,
				ForceCrit:        flying,
				Lifesteal:        0.50,
				StructureDmgMult: 0.75, // In-game text: "Sát thương gây lên công trình giảm 25%."
				MarkBuff:          mkBuffSpMark,
				MarkBonusPerStack: 0.25,
				OnHitBuffs:        []uint32{mkBuffSpMark},
			}},
		}

	case 3, 10:
		// R (352401): cleanse + 150ms windup -> dash 336px + 75 MP + 25% MaxHP shield + unstoppable
		// Cooldown (7000ms) starts ONLY after shield (352406) breaks or expires (4000ms).
		if m.rReloadActive {
			return ActionResult{}
		}
		rawX, rawY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, true)
		dashX, dashY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, rawX, rawY, ctx.Bounds)
		m.epoch++
		m.hookUntilMS = 0
		m.flyUntilMS = 0
		m.readyUntilMS = now + 150
		m.rSlotNo = slotNo
		ep := m.epoch

		return ActionResult{
			CleanseCC: true,
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, InstID: mkBuffHookRoot},
				{Remove: true, TargetID: ctx.ActorID, InstID: mkBuffFlyCol},
			},
			Skills: []SkillEvent{{
				Template: mkSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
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
					actorID := ctx.ActorID
					return ActionResult{
						CleanseCC: true,
						MPGain:    75,
						Skills: []SkillEvent{{
							Template: mkSkillR,
							TargetID: actorID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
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
								return m.endReloadLocked(actorID)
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
		res := m.endReloadLocked(ctx.ActorID)
		if wasReady {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: mkSkillR})
		}
		return res
	}
	if ctx.ShieldBroken && m.rReloadActive {
		res := m.endReloadLocked(ctx.ActorID)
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
