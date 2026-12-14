package game

import (
	"math"
	"sync"
	"time"
)

const (
	scTankID uint32 = 10000069

	scBasicSting     = uint32(343100) // Độc Châm (1.0x energy, 510px, speed 600)
	scPassive1       = uint32(343101) // Độc Tố Xâm Nhập passive trigger (skills)
	scPassive2       = uint32(343102) // Độc Tố Xâm Nhập passive trigger (basic)
	scBuffPoisonBase = uint32(343110) // 343111..343120 (1..10 stacks, 5000ms)

	scSkillE      = uint32(343201) // Ô Nhiễm Chí Mạng (buff E active 3000ms)
	scBuffEAS     = uint32(343202) // +200% tốc đánh (3000ms)
	scBuffESpeed  = uint32(343203) // +50% tốc chạy (3000ms)
	scBasicPierce = uint32(343211) // Đạn xuyên E (1.0x energy, 630px, speed 741, -75% lên công trình)

	scSkillSpace    = uint32(343301) // Bộc Phá Độc Tố (2.37x energy, 600px, 50% hút máu, 2 tích lũy)
	scBuffSpMark    = uint32(343302) // Phản ứng Space (250ms)
	scObjSpace      = uint32(343303) // Hiệu ứng Space (300ms)
	scBuffSpWeak    = uint32(343304) // Giảm 25% sát thương gây lên Bọ Cạp (3000ms)
	scBuffSpFX      = uint32(343305) // Hiệu ứng nổ Space (250ms)
	scExplosionBase = uint32(343310) // 343311..343320 nổ 120px theo số tầng (1.0x..2.5x, 25% hút máu)
	scBuffSpPara1   = uint32(343321) // Tê liệt tầng 10: cấm đánh/chiêu (2000ms)
	scBuffSpPara2   = uint32(343322) // Tê liệt tầng 10: trói chân (2000ms)

	scSkillR = uint32(343401) // Tử Vong Thôn Phệ (5 đợt nón 480px góc 30°, mỗi 300ms, 0.58x/đợt)

	scSpaceMaxCharges    = 2
	scSpaceRechargeMS    = 15000
	scSpaceUseIntervalMS = 5000
	scPoisonDurationMS   = 5000
	scSprayWaves         = 5
	scSprayIntervalMS    = 300
	scSprayRange         = 480
)

var scPassiveBuffs = []uint32{scPassive1, scPassive2}

type scPoisonMark struct {
	stacks      int
	templateID  uint32
	expiresAtMS int64
	sourceGen   uint32
}

type scSpaceExplosion struct {
	targetID uint32
	posX     int16
	posY     int16
	stacks   int
	oldTpl   uint32
}

// ScorpionBehavior implements TankID 10000069 (Bò Cạp Độc / ScorpionActions).
type ScorpionBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	initialized       bool
	spawnBuffSent     bool
	gen               uint32
	eActive           bool
	eUntilMS          int64
	spaceCount        int
	spaceNextChargeMS int64

	marks map[uint32]scPoisonMark

	sprayEpoch  uint64
	sprayActive bool
	sprayDirX   float64
	sprayDirY   float64
}

func init() {
	RegisterTankBehavior(scTankID, func() ActorBehavior {
		return &ScorpionBehavior{spaceCount: scSpaceMaxCharges}
	})
}

func scScaledRechargeMS(cdrPct float64) int64 {
	if cdrPct <= 0 {
		return scSpaceRechargeMS
	}
	v := int64(math.Round(float64(scSpaceRechargeMS) * (1.0 - cdrPct)))
	if v < 500 {
		return 500
	}
	return v
}

func (s *ScorpionBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.initialized {
		s.initialized = true
		s.spaceCount = scSpaceMaxCharges
		s.spaceNextChargeMS = 0
	}
	s.gen++
	s.spawnBuffSent = false
	s.eActive = false
	s.eUntilMS = 0
	if s.marks == nil {
		s.marks = make(map[uint32]scPoisonMark)
	}
	s.sprayEpoch++
	s.sprayActive = false
}

func (s *ScorpionBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	s.mu.Lock()
	s.spawnBuffSent = true
	s.eActive = false
	s.eUntilMS = 0
	s.sprayEpoch++
	s.sprayActive = false
	spCount := int8(s.spaceCount)
	spNext := uint64(s.spaceNextChargeMS)
	s.mu.Unlock()

	buffs := make([]BuffEvent, 0, len(scPassiveBuffs))
	for _, bid := range scPassiveBuffs {
		buffs = append(buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
		})
	}
	return ActionResult{
		Buffs: buffs,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           0,
			SkillID:          scBasicSting,
			PreserveCooldown: true,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       2,
			SkillID:      scSkillSpace,
			HasCount:     true,
			Count:        spCount,
			NextChargeMS: spNext,
		}},
	}
}

func (s *ScorpionBehavior) markValidLocked(
	targetID uint32,
	mark scPoisonMark,
	nowMS int64,
	hasBuffFrom func(targetID, buffTpl, casterID uint32) bool,
	isTargetAlive func(targetID uint32) bool,
	casterID uint32,
) bool {
	if mark.stacks <= 0 || mark.templateID == 0 || mark.sourceGen != s.gen || nowMS >= mark.expiresAtMS {
		return false
	}
	if isTargetAlive != nil && !isTargetAlive(targetID) {
		return false
	}
	if hasBuffFrom != nil && !hasBuffFrom(targetID, mark.templateID, casterID) {
		return false
	}
	return true
}

func (s *ScorpionBehavior) addPoisonLocked(
	targetID uint32,
	casterID uint32,
	nowMS int64,
	hasBuffFrom func(targetID, buffTpl, casterID uint32) bool,
	isTargetAlive func(targetID uint32) bool,
) []BuffEvent {
	if targetID == 0 || targetID == casterID {
		return nil
	}
	if isTargetAlive != nil && !isTargetAlive(targetID) {
		delete(s.marks, targetID)
		return nil
	}
	if s.marks == nil {
		s.marks = make(map[uint32]scPoisonMark)
	}
	old, exists := s.marks[targetID]
	valid := exists && s.markValidLocked(targetID, old, nowMS, hasBuffFrom, isTargetAlive, casterID)
	stacks := 1
	if valid {
		stacks = old.stacks + 1
		if stacks > 10 {
			stacks = 10
		}
	}
	newTpl := scBuffPoisonBase + uint32(stacks)
	s.marks[targetID] = scPoisonMark{
		stacks:      stacks,
		templateID:  newTpl,
		expiresAtMS: nowMS + scPoisonDurationMS,
		sourceGen:   s.gen,
	}

	// Add new template before removing old template so BattleState.applyBuffLocked
	// can inherit the active 1s DoT clock before the superseded template is dropped.
	out := []BuffEvent{{
		TargetID:   targetID,
		CasterID:   casterID,
		TemplateID: newTpl,
		InstID:     newTpl,
		Stacks:     1,
		DurationMS: scPoisonDurationMS,
	}}
	if valid && old.templateID != 0 && old.templateID != newTpl {
		out = append(out, BuffEvent{
			Remove:     true,
			TargetID:   targetID,
			TemplateID: old.templateID,
			InstID:     old.templateID,
		})
	}
	return out
}

func (s *ScorpionBehavior) makeSprayWaveLocked(
	actorID uint32,
	posX, posY int16,
	epoch uint64,
	waveIdx int,
	dirX, dirY float64,
	hasBuffFrom func(targetID, buffTpl, casterID uint32) bool,
	isTargetAlive func(targetID uint32) bool,
) (SkillEvent, AreaHitEvent, []DelayedAction) {
	tx := posX + int16(math.Round(dirX*float64(scSprayRange)))
	ty := posY + int16(math.Round(dirY*float64(scSprayRange)))

	skillEv := SkillEvent{
		Template: scSkillR,
		TargetID: actorID,
		StartX:   posX,
		StartY:   posY,
		DestX:    tx,
		DestY:    ty,
	}
	areaEv := AreaHitEvent{
		Shape:       "cone",
		Template:    scSkillR,
		StartX:      posX,
		StartY:      posY,
		DestX:       tx,
		DestY:       ty,
		Radius:      float64(scSprayRange),
		AngleDeg:    30,
		ExactCenter: true,
		School:      "energy",
		DamageMult:  0.58,
		OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
			if len(hitTargets) == 0 {
				return ActionResult{}
			}
			now := time.Now().UnixMilli()
			s.mu.Lock()
			defer s.mu.Unlock()
			var buffs []BuffEvent
			for _, tid := range hitTargets {
				buffs = append(buffs, s.addPoisonLocked(tid, actorID, now, hasBuffFrom, isTargetAlive)...)
			}
			return ActionResult{Buffs: buffs}
		},
	}

	var delayed []DelayedAction
	if waveIdx+1 < scSprayWaves {
		nextIdx := waveIdx + 1
		delayed = append(delayed, DelayedAction{
			DelayMS: scSprayIntervalMS,
			RunEx: func(live *DelayedContext) ActionResult {
				if live == nil || live.Stunned || live.SelfExiled {
					s.mu.Lock()
					if s.sprayEpoch == epoch {
						s.sprayActive = false
					}
					s.mu.Unlock()
					return ActionResult{}
				}
				s.mu.Lock()
				if !s.sprayActive || s.sprayEpoch != epoch {
					s.mu.Unlock()
					return ActionResult{}
				}
				if nextIdx == scSprayWaves-1 {
					s.sprayActive = false
				}
				sk, ar, nextDel := s.makeSprayWaveLocked(actorID, live.PosX, live.PosY, epoch, nextIdx, dirX, dirY, live.HasBuffFrom, live.IsTargetAlive)
				s.mu.Unlock()
				return ActionResult{
					Skills:   []SkillEvent{sk},
					AreaHits: []AreaHitEvent{ar},
					Delayed:  nextDel,
				}
			},
		})
	} else {
		s.sprayActive = false
	}

	return skillEv, areaEv, delayed
}

func (s *ScorpionBehavior) HasBorrowedBasicActive(nowMS int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.eActive && nowMS < s.eUntilMS
}

func (s *ScorpionBehavior) BorrowedBasicSlotSkillID(_ int64) uint32 {
	return scBasicPierce
}

func (s *ScorpionBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD || ctx.Controlled {
		return ActionResult{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		enhanced := s.eActive && now < s.eUntilMS && (ctx.HasBuffFrom == nil || ctx.HasBuffFrom(ctx.ActorID, scSkillE, 0))
		if ctx.IsBorrowed && !enhanced {
			s.eActive = false
			s.eUntilMS = 0
			return ActionResult{
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           0,
					SkillID:          scBasicSting,
					PreserveCooldown: true,
				}},
			}
		}
		tpl := scBasicSting
		rng := int16(510)
		spd := int16(600)
		hitR := 36.0
		var swaps []SlotSwapEvent
		if enhanced {
			tpl = scBasicPierce
			rng = 630
			spd = 741
			hitR = 60.0 // 36 + iWidth/2 (48/2 = 24)
		} else if s.eActive {
			s.eActive = false
			s.eUntilMS = 0
			swaps = append(swaps, SlotSwapEvent{
				SlotNo:           0,
				SkillID:          scBasicSting,
				PreserveCooldown: true,
			})
		}

		fireCD := uint32(1000)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = ctx.FireIntervalMS
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, rng, false)
		fe := FireEvent{
			Template:     tpl,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Speed:        spd,
			HitRadius:    hitR,
			DamageMult:   1.0,
			School:       "energy",
			Basic:        true,
			Piercing:     enhanced,
			ThroughWalls: enhanced,
		}
		if enhanced {
			fe.StructureDmgMult = 0.25
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       tpl,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
			SlotSwaps: swaps,
			Fires:     []FireEvent{fe},
		}

	case 1:
		s.eActive = true
		s.eUntilMS = now + 3000
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    scSkillE,
				CooldownMS: 6000,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:           0,
				SkillID:          scBasicPierce,
				PreserveCooldown: true,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: scSkillE, InstID: scSkillE, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: scBuffEAS, InstID: scBuffEAS, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: scBuffESpeed, InstID: scBuffESpeed, Stacks: 1, DurationMS: 3000},
			},
		}

	case 2:
		if s.spaceCount <= 0 {
			return ActionResult{}
		}
		if s.spaceCount == scSpaceMaxCharges {
			s.spaceNextChargeMS = now + scScaledRechargeMS(ctx.CDRPct)
		}
		s.spaceCount--

		var explosions []scSpaceExplosion
		var buffs []BuffEvent

		if len(ctx.Actors) > 0 {
			for _, a := range ctx.Actors {
				if !a.Alive || a.Camp == ctx.Camp || a.Untargetable {
					continue
				}
				if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > 600.0 {
					continue
				}
				mark, ok := s.marks[a.ID]
				if !ok || !s.markValidLocked(a.ID, mark, now, ctx.HasBuffFrom, ctx.IsTargetAlive, ctx.ActorID) {
					continue
				}
				delete(s.marks, a.ID)
				explosions = append(explosions, scSpaceExplosion{
					targetID: a.ID,
					posX:     a.X,
					posY:     a.Y,
					stacks:   mark.stacks,
					oldTpl:   mark.templateID,
				})
				buffs = append(buffs, BuffEvent{
					Remove:     true,
					PreAreaHit: true,
					TargetID:   a.ID,
					TemplateID: mark.templateID,
					InstID:     mark.templateID,
				})
			}
		} else if targetID != 0 {
			if mark, ok := s.marks[targetID]; ok && s.markValidLocked(targetID, mark, now, ctx.HasBuffFrom, ctx.IsTargetAlive, ctx.ActorID) {
				delete(s.marks, targetID)
				explosions = append(explosions, scSpaceExplosion{
					targetID: targetID,
					posX:     ctx.TargetX,
					posY:     ctx.TargetY,
					stacks:   mark.stacks,
					oldTpl:   mark.templateID,
				})
				buffs = append(buffs, BuffEvent{
					Remove:     true,
					PreAreaHit: true,
					TargetID:   targetID,
					TemplateID: mark.templateID,
					InstID:     mark.templateID,
				})
			}
		}

		areaHits := []AreaHitEvent{{
			Shape:        "circle",
			Template:     scSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       600,
			ExactCenter:  true,
			School:       "energy",
			DamageMult:   2.37,
			Lifesteal:    0.50,
			NPCLifesteal: true,
			OnHitBuffs:   []uint32{scBuffSpMark, scBuffSpWeak, scBuffSpFX},
		}}

		for _, exp := range explosions {
			mult := 1.0 + 0.5*float64((exp.stacks-1)/3)
			areaHits = append(areaHits, AreaHitEvent{
				Shape:        "circle",
				Template:     scExplosionBase + uint32(exp.stacks),
				StartX:       exp.posX,
				StartY:       exp.posY,
				DestX:        exp.posX,
				DestY:        exp.posY,
				Radius:       120,
				ExactCenter:  true,
				School:       "energy",
				DamageMult:   mult,
				Lifesteal:    0.25,
				NPCLifesteal: true,
			})
			if exp.stacks == 10 {
				buffs = append(buffs,
					BuffEvent{TargetID: exp.targetID, CasterID: ctx.ActorID, TemplateID: scBuffSpPara1, InstID: scBuffSpPara1, Stacks: 1, DurationMS: 2000},
					BuffEvent{TargetID: exp.targetID, CasterID: ctx.ActorID, TemplateID: scBuffSpPara2, InstID: scBuffSpPara2, Stacks: 1, DurationMS: 2000},
				)
			}
		}

		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        2,
				SkillID:       scSkillSpace,
				CooldownMS:    scSpaceUseIntervalMS,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(s.spaceCount),
				NextChargeMS:  uint64(s.spaceNextChargeMS),
			}},
			Skills: []SkillEvent{{
				Template: scSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Objects: []ObjectEvent{{
				Template: scObjSpace,
				PosX:     ctx.PosX,
				PosY:     ctx.PosY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   300,
			}},
			AreaHits: areaHits,
			Buffs:    buffs,
		}

	case 3, 10:
		dx := float64(destX - ctx.PosX)
		dy := float64(destY - ctx.PosY)
		length := math.Hypot(dx, dy)
		if length <= 0 {
			return ActionResult{}
		}
		ux, uy := dx/length, dy/length
		s.sprayEpoch++
		ep := s.sprayEpoch
		s.sprayActive = true
		s.sprayDirX = ux
		s.sprayDirY = uy

		sk, ar, del := s.makeSprayWaveLocked(ctx.ActorID, ctx.PosX, ctx.PosY, ep, 0, ux, uy, ctx.HasBuffFrom, ctx.IsTargetAlive)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    scSkillR,
				CooldownMS: 8000,
			}},
			Skills:   []SkillEvent{sk},
			AreaHits: []AreaHitEvent{ar},
			Delayed:  del,
		}
	}

	return ActionResult{}
}

func (s *ScorpionBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx.IsBorrowed || (template != scBasicSting && template != scBasicPierce) {
		return ActionResult{}
	}
	if ctx.NonTankTarget {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	s.mu.Lock()
	buffs := s.addPoisonLocked(targetID, ctx.ActorID, now, ctx.HasBuffFrom, ctx.IsTargetAlive)
	s.mu.Unlock()
	if len(buffs) == 0 {
		return ActionResult{}
	}
	return ActionResult{Buffs: buffs}
}

func (s *ScorpionBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if ctx.Killed || ctx.Stunned || ctx.SelfExiled {
		s.sprayEpoch++
		s.sprayActive = false
	}
	if ctx.Killed && s.eActive {
		s.eActive = false
		s.eUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           0,
			SkillID:          scBasicSting,
			PreserveCooldown: true,
		})
	}
	return res
}

func (s *ScorpionBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	s.mu.Lock()
	delete(s.marks, victimID)
	s.mu.Unlock()
	return ActionResult{}
}

func (s *ScorpionBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if !s.spawnBuffSent && (ctx == nil || !ctx.IsBorrowed) {
		s.spawnBuffSent = true
		for _, bid := range scPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				CasterID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
			})
		}
	}

	if (ctx.Stunned || ctx.SelfExiled) && s.sprayActive {
		s.sprayEpoch++
		s.sprayActive = false
	}

	if s.eActive {
		stillEnhanced := nowMs < s.eUntilMS && (ctx.HasBuffFrom == nil || ctx.HasBuffFrom(ctx.ActorID, scSkillE, 0))
		if !stillEnhanced {
			s.eActive = false
			s.eUntilMS = 0
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:           0,
				SkillID:          scBasicSting,
				PreserveCooldown: true,
			})
		}
	}

	for tid, mark := range s.marks {
		if !s.markValidLocked(tid, mark, nowMs, ctx.HasBuffFrom, ctx.IsTargetAlive, ctx.ActorID) {
			delete(s.marks, tid)
		}
	}

	if s.spaceNextChargeMS != 0 && nowMs >= s.spaceNextChargeMS {
		stepMS := scScaledRechargeMS(ctx.CDRPct)
		for s.spaceCount < scSpaceMaxCharges && s.spaceNextChargeMS != 0 && nowMs >= s.spaceNextChargeMS {
			s.spaceCount++
			if s.spaceCount < scSpaceMaxCharges {
				s.spaceNextChargeMS += stepMS
			} else {
				s.spaceNextChargeMS = 0
			}
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       2,
			SkillID:      scSkillSpace,
			HasCount:     true,
			Count:        int8(s.spaceCount),
			NextChargeMS: uint64(s.spaceNextChargeMS),
		})
	}

	return res
}
