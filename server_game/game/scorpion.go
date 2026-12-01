package game

import (
	"sync"
	"time"
)

const (
	scBasicSting   = uint32(343100) // Độc Châm (1.0x energy)
	scSkillE       = uint32(343201) // Ô Nhiễm Chí Mạng (3s)
	scBuffEAS      = uint32(343202) // +200% tốc đánh (3s)
	scBuffESpeed   = uint32(343203) // +50% tốc chạy (3s)
	scBasicPierce  = uint32(343211) // Đạn xuyên E (1.0x energy, 630px)
	scSkillSpace   = uint32(343301) // Bộc Phá Độc Tố (2.37x energy, 600px)
	scBuffSpMark   = uint32(343302) // Phản ứng Space (250ms)
	scObjSpace     = uint32(343303) // Hiệu ứng Space (300ms)
	scBuffSpWeak   = uint32(343304) // Giảm 25% sát thương gây ra (3s)
	scBuffSpFX     = uint32(343305) // Hiệu ứng nổ (250ms)
	scBuffSpPara1  = uint32(343321) // Tê liệt tầng 10 (2s)
	scBuffSpPara2  = uint32(343322) // Cấm di chuyển tầng 10 (2s)
	scSkillR       = uint32(343401) // Phun Độc (5 đợt nón 0.58x)
)

var scPassiveBuffs = []uint32{343101, 343102}

// ScorpionBehavior implements TankID 10000069 (Bò Cạp Độc / ScorpionActions).
type ScorpionBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent     bool
	eUntilMS          int64
	spaceCount        int
	spaceNextChargeMS int64

	marks map[uint32]int

	sprayActive bool
	sprayNextMS int64
	sprayWaves  int
	sprayDestX  int16
	sprayDestY  int16
}

func init() {
	RegisterTankBehavior(10000069, func() ActorBehavior {
		return &ScorpionBehavior{}
	})
}

func (s *ScorpionBehavior) OnSpawn(ctx *ActorContext) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.spawnBuffSent = false
	s.eUntilMS = 0
	s.spaceCount = 2
	s.spaceNextChargeMS = 0
	s.marks = make(map[uint32]int)
	s.sprayActive = false
}

func (s *ScorpionBehavior) addPoisonLocked(targetID uint32) []BuffEvent {
	if targetID == 0 {
		return nil
	}
	cnt := s.marks[targetID] + 1
	if cnt > 10 {
		cnt = 10
	}
	s.marks[targetID] = cnt
	return []BuffEvent{{
		TargetID:   targetID,
		TemplateID: uint32(343110 + cnt),
		Stacks:     1,
		DurationMS: 5000,
	}}
}

func (s *ScorpionBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		enhanced := s.eUntilMS > now
		tpl := scBasicSting
		rng := int16(510)
		spd := int16(600)
		if enhanced {
			tpl = scBasicPierce
			rng = 630
			spd = 741
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, rng, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   tpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      spd,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
				Piercing:   enhanced,
			}},
		}

	case 1:
		s.eUntilMS = now + 3000
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    scSkillE,
				CooldownMS: 6000,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  0,
				SkillID: scBasicPierce,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: scSkillE, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: scBuffEAS, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: scBuffESpeed, Stacks: 1, DurationMS: 3000},
			},
		}

	case 2:
		if s.spaceCount <= 0 {
			return ActionResult{}
		}
		if s.spaceCount == 2 {
			s.spaceNextChargeMS = now + 15000
		}
		s.spaceCount--

		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    scSkillSpace,
				CooldownMS: 5000,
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
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   scSkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     600,
				School:     "energy",
				DamageMult: 2.37,
				Lifesteal:  0.50,
				OnHitBuffs: []uint32{scBuffSpMark, scBuffSpWeak, scBuffSpFX},
			}},
		}

		tid := targetID
		if tid != 0 {
			if stacks := s.marks[tid]; stacks > 0 {
				delete(s.marks, tid)
				res.Buffs = append(res.Buffs, BuffEvent{
					Remove:     true,
					TargetID:   tid,
					TemplateID: uint32(343110 + stacks),
				})
				mult := 1.0 + 0.5*float64((stacks-1)/3)
				var extraBuffs []uint32
				if stacks == 10 {
					extraBuffs = []uint32{scBuffSpPara1, scBuffSpPara2}
				}
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:      "circle",
					Template:   scSkillSpace,
					StartX:     ctx.TargetX,
					StartY:     ctx.TargetY,
					DestX:      ctx.TargetX,
					DestY:      ctx.TargetY,
					Radius:     120,
					School:     "energy",
					DamageMult: mult,
					Lifesteal:  0.25,
					OnHitBuffs: extraBuffs,
				})
			}
		}
		return res

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		s.sprayActive = true
		s.sprayNextMS = now + 300
		s.sprayWaves = 1
		s.sprayDestX = tx
		s.sprayDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    scSkillR,
				CooldownMS: 8000,
			}},
			Skills: []SkillEvent{{
				Template: scSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "cone",
				Template:   scSkillR,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     480,
				AngleDeg:   30,
				School:     "energy",
				DamageMult: 0.58,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 || targetID == 0 {
						return ActionResult{}
					}
					s.mu.Lock()
					buffs := s.addPoisonLocked(targetID)
					s.mu.Unlock()
					return ActionResult{Buffs: buffs}
				},
			}},
		}
	}

	return ActionResult{}
}

func (s *ScorpionBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != scBasicSting && template != scBasicPierce {
		return ActionResult{}
	}
	s.mu.Lock()
	buffs := s.addPoisonLocked(targetID)
	s.mu.Unlock()
	return ActionResult{Buffs: buffs}
}

func (s *ScorpionBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	s.mu.Lock()
	defer s.mu.Unlock()

	var res ActionResult
	if !s.spawnBuffSent {
		s.spawnBuffSent = true
		for _, bid := range scPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	if s.eUntilMS != 0 && nowMs >= s.eUntilMS {
		s.eUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:  0,
			SkillID: scBasicSting,
		})
	}

	for s.spaceNextChargeMS != 0 && s.spaceNextChargeMS <= nowMs {
		if s.spaceCount < 2 {
			s.spaceCount++
		}
		if s.spaceCount < 2 {
			s.spaceNextChargeMS += 15000
		} else {
			s.spaceNextChargeMS = 0
		}
	}

	if s.sprayActive && nowMs >= s.sprayNextMS {
		s.sprayWaves++
		s.sprayNextMS += 300
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "cone",
			Template:   scSkillR,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      s.sprayDestX,
			DestY:      s.sprayDestY,
			Radius:     480,
			AngleDeg:   30,
			School:     "energy",
			DamageMult: 0.58,
		})
		if s.sprayWaves >= 5 {
			s.sprayActive = false
		}
	}

	return res
}
