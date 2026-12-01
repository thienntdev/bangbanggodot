package game

import (
	"math"
	"sync"
	"time"
)

const (
	mdBasicSnake   = uint32(333100) // Xà Phát (1.0x energy)
	mdBuffPenDown  = uint32(333112) // Giảm 10%/tầng xuyên giáp (2s)
	mdBuffStone    = uint32(333125) // Hóa đá tầng 5 (500ms)
	mdSkillE       = uint32(333201) // Bí Thuật Dị Xà (1.51x energy)
	mdBulletEBnc   = uint32(333211) // Đạn rắn nảy
	mdSkillSpace   = uint32(333301) // Ma Xà Chi Xúc
	mdBulletSpWave = uint32(333311) // Rắn xuyên (1.0x energy)
	mdSkillR       = uint32(333401) // Tử Vong Ngưng Thị (1.87x energy, cone 60 deg)
	mdBuffRStone   = uint32(333402) // Hóa đá R (1000ms)
)

var mdPassiveBuffs = []uint32{333101, 333102}
var mdChannelBuffs = []uint32{333301, 333302, 333303, 333304, 333305}

// MedusaBehavior implements TankID 10000058 (Medusa / MedusaActions).
type MedusaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	mp            int32

	eCount        int
	eNextChargeMS int64

	channelActive bool
	channelNextMS int64
	channelDestX  int16
	channelDestY  int16

	readyActive bool
	readyAtMS   int64
	readyDestX  int16
	readyDestY  int16

	curseStacks map[uint32]int
}

func init() {
	RegisterTankBehavior(10000058, func() ActorBehavior {
		return &MedusaBehavior{}
	})
}

func (m *MedusaBehavior) OnSpawn(ctx *ActorContext) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.spawnBuffSent = false
	m.mp = 150
	if ctx.Config != nil && ctx.Config.MP > 0 {
		m.mp = ctx.Config.MP
	}
	m.eCount = 2
	m.eNextChargeMS = 0
	m.channelActive = false
	m.readyActive = false
	m.curseStacks = make(map[uint32]int)
}

func (m *MedusaBehavior) applyCurseLocked(targetID uint32) []BuffEvent {
	if targetID == 0 {
		return nil
	}
	cnt := m.curseStacks[targetID] + 1
	buffs := []BuffEvent{{
		TargetID:   targetID,
		TemplateID: mdBuffPenDown,
		Stacks:     1,
		DurationMS: 2000,
	}}
	if cnt >= 5 {
		m.curseStacks[targetID] = 0
		buffs = append(buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: mdBuffStone,
			Stacks:     1,
			DurationMS: 500,
		})
	} else {
		m.curseStacks[targetID] = cnt
		buffs = append(buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: uint32(333120 + cnt),
			Stacks:     1,
			DurationMS: 2000,
		})
	}
	return buffs
}

func (m *MedusaBehavior) endChannelLocked(ctx *ActorContext) ActionResult {
	m.channelActive = false
	res := ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:     2,
			SkillID:    mdSkillSpace,
			CooldownMS: 15000,
		}},
	}
	for _, bid := range mdChannelBuffs[1:] {
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: bid,
		})
	}
	return res
}

func (m *MedusaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.readyActive {
		return ActionResult{}
	}
	if m.channelActive && (slotNo == 0 || slotNo == 2) {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   mdBasicSnake,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if m.eCount <= 0 {
			return ActionResult{}
		}
		m.eCount--
		if m.eNextChargeMS == 0 {
			m.eNextChargeMS = now + 8000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    mdSkillE,
				CooldownMS: 3000,
			}},
			Fires: []FireEvent{{
				Template:   mdSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      400,
				DamageMult: 1.51,
				School:     "energy",
				TargetID:   targetID,
			}},
		}

	case 2:
		m.channelActive = true
		m.channelNextMS = now + 500
		m.channelDestX = destX
		m.channelDestY = destY
		if destX == ctx.PosX && destY == ctx.PosY {
			m.channelDestX = ctx.PosX + 600
		}
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			Skills: []SkillEvent{{
				Template: mdSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}
		for _, bid := range mdChannelBuffs {
			dur := uint32(0)
			if bid == 333301 {
				dur = 1000
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		return res

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		m.readyActive = true
		m.readyAtMS = now + 500
		m.readyDestX = tx
		m.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    mdSkillR,
				CooldownMS: 10000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: mdSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}
	}

	return ActionResult{}
}

func (m *MedusaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	if template != mdBasicSnake && template != mdSkillE && template != mdBulletEBnc && template != mdBulletSpWave {
		return ActionResult{}
	}

	m.mp = min(150, m.mp+5)
	res := ActionResult{
		MPGain: 5,
		Buffs:  m.applyCurseLocked(targetID),
	}

	if template == mdSkillE || template == mdBulletEBnc {
		if m.eNextChargeMS > 0 {
			m.eNextChargeMS = max(int64(0), m.eNextChargeMS-800)
		}
	}
	return res
}

func (m *MedusaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	m.mu.Lock()
	defer m.mu.Unlock()

	var res ActionResult
	if !m.spawnBuffSent {
		m.spawnBuffSent = true
		for _, bid := range mdPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	for m.eNextChargeMS != 0 && m.eNextChargeMS <= nowMs {
		if m.eCount < 2 {
			m.eCount++
		}
		if m.eCount < 2 {
			m.eNextChargeMS += 8000
		} else {
			m.eNextChargeMS = 0
		}
	}

	if m.channelActive && nowMs >= m.channelNextMS {
		m.channelNextMS += 500
		if m.mp < 25 {
			endRes := m.endChannelLocked(ctx)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		} else {
			m.mp -= 25
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: 333301,
				Stacks:     1,
				DurationMS: 500,
			})
			baseAngle := math.Atan2(float64(m.channelDestY-ctx.PosY), float64(m.channelDestX-ctx.PosX))
			for _, deg := range []float64{-15, 0, 15} {
				rad := baseAngle + deg*math.Pi/180.0
				dx := ctx.PosX + int16(math.Round(600*math.Cos(rad)))
				dy := ctx.PosY + int16(math.Round(600*math.Sin(rad)))
				res.Fires = append(res.Fires, FireEvent{
					Template:   mdBulletSpWave,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      dx,
					DestY:      dy,
					Speed:      857,
					DamageMult: 1.0,
					School:     "energy",
					Piercing:   true,
				})
			}
		}
	}

	if m.readyActive && nowMs >= m.readyAtMS {
		m.readyActive = false
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "cone",
			Template:   mdSkillR,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      m.readyDestX,
			DestY:      m.readyDestY,
			Radius:     480,
			AngleDeg:   60,
			School:     "energy",
			DamageMult: 1.87,
			OnHitBuffs: []uint32{mdBuffRStone},
		})
	}

	return res
}
