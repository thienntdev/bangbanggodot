package game

import (
	"math"
	"sync"
	"time"
)

const (
	sbTankID uint32 = 10000108

	sbBasicAttack uint32 = 383100

	sbSkillE     uint32 = 383201
	sbBuffE1     uint32 = 383201
	sbBuffEEnh   uint32 = 383203
	sbBuffE4     uint32 = 383204
	sbBuffE5     uint32 = 383205
	sbBasicEnh   uint32 = 383211
	sbBuffESlow1 uint32 = 383212
	sbBuffESlow2 uint32 = 383213

	sbSkillSpace   uint32 = 383301
	sbBuffSpDash1  uint32 = 383302
	sbBuffSpDash2  uint32 = 383303
	sbBuffSpDash3  uint32 = 383304
	sbBuffSpDash4  uint32 = 383305
	sbSkillSpLand  uint32 = 383311
	sbObjSpStart   uint32 = 383311
	sbBuffSpReady1 uint32 = 383312
	sbBuffSpReady2 uint32 = 383313
	sbBuffSpReady3 uint32 = 383314
	sbBuffSpLand   uint32 = 383315
	sbObjSpLand    uint32 = 383321
	sbObjSpField   uint32 = 383331
	sbBuffSpSlow1  uint32 = 383342
	sbBuffSpSlow2  uint32 = 383343
	sbBuffSpImmune uint32 = 383345

	sbSkillR      uint32 = 383401
	sbBuffRBlock  uint32 = 383402
	sbBuffRLink1  uint32 = 383403
	sbBuffRLink2  uint32 = 383404
	sbBuffRLink3  uint32 = 383405
	sbBuffRSelf   uint32 = 383406
)

func init() {
	RegisterTankBehavior(sbTankID, func() ActorBehavior {
		return &ShadowbladeBehavior{}
	})
}

// ShadowbladeBehavior implements Shadowblade (10000108) matching shadowblade_actions.py.
type ShadowbladeBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch           uint64
	mp              int32
	nextEnergyAt    int64
	eCharges        int
	eNextChargeAt   int64
	enhanced        bool
	enhFactor       float64

	fieldActive bool
	fieldPosX   int16
	fieldPosY   int16
	fieldEndAt  int64
	fieldNextAt int64
	fieldFactor float64
}

func (s *ShadowbladeBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UnixMilli()
	s.epoch++
	s.mp = 100
	s.nextEnergyAt = now + 1000
	s.eCharges = 2
	s.eNextChargeAt = 0
	s.enhanced = false
	s.enhFactor = 1.0
	s.fieldActive = false
}

func (s *ShadowbladeBehavior) factorLocked() float64 {
	return 1.0 + 0.05*float64(s.mp/10)
}

func (s *ShadowbladeBehavior) addMPLocked(delta int32) int32 {
	old := s.mp
	s.mp += delta
	if s.mp < 0 {
		s.mp = 0
	} else if s.mp > 100 {
		s.mp = 100
	}
	return s.mp - old
}

func (s *ShadowbladeBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult

	if s.nextEnergyAt > 0 && nowMs >= s.nextEnergyAt {
		s.nextEnergyAt = nowMs + 1000
		res.MPGain += s.addMPLocked(-5)
	}

	if s.eCharges < 2 && s.eNextChargeAt > 0 && nowMs >= s.eNextChargeAt {
		s.eCharges++
		if s.eCharges < 2 {
			s.eNextChargeAt = nowMs + 8000
		} else {
			s.eNextChargeAt = 0
		}
	}

	if s.fieldActive && nowMs >= s.fieldNextAt {
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   sbObjSpField,
			StartX:     s.fieldPosX,
			StartY:     s.fieldPosY,
			DestX:      s.fieldPosX,
			DestY:      s.fieldPosY,
			Radius:     216,
			School:     "energy",
			DamageMult: 0.18 * s.fieldFactor,
			OnHitBuffs: []uint32{sbBuffSpSlow1, sbBuffSpSlow2},
		})
		if math.Hypot(float64(ctx.PosX-s.fieldPosX), float64(ctx.PosY-s.fieldPosY)) <= 216 {
			res.MPGain += s.addMPLocked(5)
			if nowMs < s.fieldEndAt {
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: sbBuffSpImmune, Stacks: 1, DurationMS: 300})
			}
		}
		if nowMs >= s.fieldEndAt {
			s.fieldActive = false
		} else {
			s.fieldNextAt = nowMs + 250
		}
	}

	return res
}

func (s *ShadowbladeBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	if template == sbBasicAttack {
		return ActionResult{MPGain: s.addMPLocked(5)}
	}
	if template == sbBasicEnh {
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		return ActionResult{
			MPGain: s.addMPLocked(10),
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   sbBasicEnh,
				StartX:     tx,
				StartY:     ty,
				DestX:      tx,
				DestY:      ty,
				Radius:     96,
				School:     "energy",
				DamageMult: 1.97 * s.enhFactor,
				Basic:      true,
				Lifesteal:  0.25,
				OnHitBuffs: []uint32{sbBuffESlow1, sbBuffESlow2},
			}},
		}
	}
	return ActionResult{}
}

func (s *ShadowbladeBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ActionResult{
		HealSelfMaxPct: 0.15,
		MPGain:         s.addMPLocked(15),
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 2, SkillID: sbSkillSpace, Factor: 0.85},
			{SlotNo: 10, SkillID: sbSkillR, Factor: 0.85},
		},
	}
}

func (s *ShadowbladeBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := s.epoch
	startX, startY := ctx.PosX, ctx.PosY
	factor := s.factorLocked()

	switch slotNo {
	case 0:
		if s.enhanced {
			s.enhanced = false
			s.enhFactor = factor
			tx, ty := Aimed(startX, startY, destX, destY, 480, false)
			return ActionResult{
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: sbBasicAttack}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffEEnh},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffE4},
				},
				Fires: []FireEvent{{
					Template:     sbBasicEnh,
					StartX:       startX,
					StartY:       startY,
					DestX:        tx,
					DestY:        ty,
					Speed:        650,
					DamageMult:   0,
					School:       "energy",
					Basic:        true,
					ThroughWalls: true,
				}},
			}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 408, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   sbBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0 * factor,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if s.eCharges <= 0 {
			return ActionResult{}
		}
		s.eCharges--
		if s.eNextChargeAt == 0 {
			s.eNextChargeAt = now + 8000
		}
		tx, ty := Aimed(startX, startY, destX, destY, 240, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			Skills:    []SkillEvent{{Template: sbSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: sbSkillE, CooldownMS: 3000}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					s.mu.Lock()
					if s.epoch != epoch {
						s.mu.Unlock()
						return ActionResult{}
					}
					s.enhanced = true
					s.mu.Unlock()
					return ActionResult{
						Skills:    []SkillEvent{{Template: sbSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
						Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
						SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: sbBasicEnh}},
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: sbBuffE1, Stacks: 1, DurationMS: 500},
							{TargetID: ctx.ActorID, TemplateID: sbBuffEEnh, Stacks: 1},
							{TargetID: ctx.ActorID, TemplateID: sbBuffE4, Stacks: 1},
							{TargetID: ctx.ActorID, TemplateID: sbBuffE5, Stacks: 1, DurationMS: 100},
						},
					}
				},
			}},
		}

	case 2:
		tx, ty := Aimed(startX, startY, destX, destY, 720, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		dashMS := int(math.Round(dist * 1000.0 / 960.0))

		return ActionResult{
			Skills:    []SkillEvent{{Template: sbSkillSpace, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: sbSkillSpace, CooldownMS: 25000}},
			ImmuneMS:  int64(500 + dashMS),
			Objects: []ObjectEvent{{
				Template:        sbObjSpStart,
				PosX:            lx,
				PosY:            ly,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: sbBuffSpReady1, Stacks: 1, DurationMS: 400},
				{TargetID: ctx.ActorID, TemplateID: sbBuffSpReady2, Stacks: 1, DurationMS: 500},
				{TargetID: ctx.ActorID, TemplateID: sbBuffSpReady3, Stacks: 1, DurationMS: 500},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 500,
					Run: func() ActionResult {
						s.mu.Lock()
						valid := s.epoch == epoch
						s.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 3}},
							Buffs: []BuffEvent{
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpReady1},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpReady2},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: sbBuffSpReady3},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash1, Stacks: 1, DurationMS: uint32(dashMS + 100)},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash2, Stacks: 1, DurationMS: uint32(dashMS + 100)},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash3, Stacks: 1, DurationMS: uint32(dashMS + 100)},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpDash4, Stacks: 1, DurationMS: uint32(dashMS + 100)},
							},
						}
					},
				},
				{
					DelayMS: 500 + dashMS,
					Run: func() ActionResult {
						s.mu.Lock()
						if s.epoch != epoch {
							s.mu.Unlock()
							return ActionResult{}
						}
						landNow := time.Now().UnixMilli()
						s.fieldActive = true
						s.fieldPosX = lx
						s.fieldPosY = ly
						s.fieldEndAt = landNow + 3000
						s.fieldNextAt = landNow + 250
						s.fieldFactor = factor
						s.mu.Unlock()
						return ActionResult{
							Skills: []SkillEvent{{Template: sbSkillSpLand, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							Buffs: []BuffEvent{
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpLand, Stacks: 1, DurationMS: 100},
								{TargetID: ctx.ActorID, TemplateID: sbBuffSpImmune, Stacks: 1, DurationMS: 300},
							},
							Objects: []ObjectEvent{
								{Template: sbObjSpLand, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 250, DestroyOnExpire: true},
								{Template: sbObjSpField, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3000, DestroyOnExpire: true},
							},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   sbSkillSpLand,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     216,
								School:     "energy",
								DamageMult: 3.19 * factor,
								OnHitBuffs: []uint32{sbBuffSpSlow1, sbBuffSpSlow2},
							}},
						}
					},
				},
			},
		}

	case 10:
		return ActionResult{
			Skills:    []SkillEvent{{Template: sbSkillR, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: sbSkillR, CooldownMS: 10000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: sbBuffRSelf, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: sbBuffRBlock, Stacks: 1, DurationMS: 3000},
			},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   sbSkillR,
				StartX:     startX,
				StartY:     startY,
				DestX:      startX,
				DestY:      startY,
				Radius:     216,
				School:     "energy",
				DamageMult: 1.5 * factor,
				OnHitBuffs: []uint32{sbBuffRLink1, sbBuffRLink2, sbBuffRLink3},
			}},
		}
	}

	return ActionResult{}
}
