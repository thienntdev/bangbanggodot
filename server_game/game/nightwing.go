package game

import (
	"math"
	"sync"
	"time"
)

const (
	nwTankID uint32 = 10000114

	nwBasicAttack uint32 = 390100
	nwBuffMark0   uint32 = 390110
	nwBuffWound1  uint32 = 390115
	nwBuffWound2  uint32 = 390117

	nwSkillE      uint32 = 390201
	nwBuffEStealth uint32 = 390201
	nwBuffESpd    uint32 = 390202
	nwBuffETrace  uint32 = 390203
	nwBuffEEnh    uint32 = 390204
	nwBasicEnh    uint32 = 390221
	nwBuffESil    uint32 = 390222
	nwBuffESlow   uint32 = 390223

	nwSkillSpace  uint32 = 390301
	nwBuffSp1     uint32 = 390301
	nwBuffSp2     uint32 = 390302
	nwBuffSp3     uint32 = 390303
	nwBuffSp4     uint32 = 390304
	nwBuffSpMark  uint32 = 390305
	nwBulletGhost uint32 = 390311

	nwSkillR     uint32 = 390401
	nwBuffRDeb   uint32 = 390413
	nwBuffRCast  uint32 = 390421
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
	mp            int32
	nextEnergyAt  int64
	rCharges      int
	rNextChargeAt int64
	enhanced      bool
	marks         map[uint32]*nwMarkState

	channelActive bool
	channelTarget uint32
	channelCount  int
	channelNextAt int64
}

func (n *NightWingBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now().UnixMilli()
	n.epoch++
	n.mp = 100
	if ctx.Config != nil && ctx.Config.MP > 0 {
		n.mp = ctx.Config.MP
	}
	n.nextEnergyAt = now + 3000
	n.rCharges = 2
	n.rNextChargeAt = 0
	n.enhanced = false
	n.marks = make(map[uint32]*nwMarkState)
	n.channelActive = false
}

func (n *NightWingBehavior) addMPLocked(ctx *ActorContext, delta int32) int32 {
	maxMP := int32(100)
	if ctx.Config != nil && ctx.Config.MP > 0 {
		maxMP = ctx.Config.MP
	}
	old := n.mp
	n.mp += delta
	if n.mp < 0 {
		n.mp = 0
	} else if n.mp > maxMP {
		n.mp = maxMP
	}
	return n.mp - old
}

func (n *NightWingBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	var res ActionResult

	if n.nextEnergyAt > 0 && nowMs >= n.nextEnergyAt {
		n.nextEnergyAt = nowMs + 3000
		res.MPGain += n.addMPLocked(ctx, 10)
	}

	if n.rCharges < 2 && n.rNextChargeAt > 0 && nowMs >= n.rNextChargeAt {
		n.rCharges++
		if n.rCharges < 2 {
			n.rNextChargeAt = nowMs + 8000
		} else {
			n.rNextChargeAt = 0
		}
	}

	if n.channelActive && nowMs >= n.channelNextAt {
		n.channelCount++
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX+100, ctx.PosY
		}
		res.Fires = append(res.Fires, FireEvent{
			Template:     nwBulletGhost,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Speed:        1400,
			DamageMult:   0.5,
			School:       "physical",
			TargetID:     n.channelTarget,
			ThroughWalls: true,
		})
		if n.channelCount >= 12 {
			n.channelActive = false
		} else {
			n.channelNextAt = nowMs + 250
		}
	}

	return res
}

func (n *NightWingBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult

	if template == nwBasicAttack || template == nwBasicEnh {
		res.MPGain += n.addMPLocked(ctx, 5)
		if n.marks == nil {
			n.marks = make(map[uint32]*nwMarkState)
		}
		m := n.marks[targetID]
		if m == nil || now >= m.expireAt {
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

	if template == nwBasicEnh {
		res.MPGain += n.addMPLocked(ctx, 25)
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: nwBuffESil, Stacks: 1, DurationMS: 1500},
			BuffEvent{TargetID: targetID, TemplateID: nwBuffESlow, Stacks: 1, DurationMS: 1500},
		)
	}

	if template == nwBulletGhost {
		res.HealSelfMaxPct += 0.03
	}

	if template == nwSkillR {
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: nwBuffRDeb, Stacks: 1, DurationMS: 2000})
		res.CooldownPcts = append(res.CooldownPcts, CooldownPctEvent{SlotNo: 1, SkillID: nwSkillE, Factor: 0.9})
	}

	return res
}

func (n *NightWingBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := n.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		enh := n.enhanced
		n.enhanced = false
		tpl := nwBasicAttack
		mult := 0.5
		speed := int16(700)
		var res ActionResult
		if enh {
			tpl = nwBasicEnh
			mult = 0.75
			speed = 700
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: nwBasicAttack}}
			res.Buffs = []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: nwBuffEEnh}}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 408, false)
		res.Fires = []FireEvent{{
			Template:   tpl,
			StartX:     startX,
			StartY:     startY,
			DestX:      tx,
			DestY:      ty,
			Speed:      speed,
			DamageMult: mult,
			School:     "physical",
			Basic:      true,
		}}
		return res

	case 1:
		if n.mp < 15 {
			return ActionResult{}
		}
		mpDelta := n.addMPLocked(ctx, -15)
		n.enhanced = true
		return ActionResult{
			MPGain:    mpDelta,
			Skills:    []SkillEvent{{Template: nwSkillE, StartX: startX, StartY: startY, DestX: startX, DestY: startY}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: nwSkillE, CooldownMS: 8000}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nwBasicEnh}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: nwBuffEStealth, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: nwBuffESpd, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: nwBuffETrace, Stacks: 1, DurationMS: 6000},
				{TargetID: ctx.ActorID, TemplateID: nwBuffEEnh, Stacks: 1, DurationMS: 6000},
			},
		}

	case 2:
		if n.mp < 60 {
			return ActionResult{}
		}
		mpDelta := n.addMPLocked(ctx, -60)
		return ActionResult{
			MPGain:    mpDelta,
			Skills:    []SkillEvent{{Template: nwSkillSpace, StartX: startX, StartY: startY, DestX: destX, DestY: destY, TargetID: targetID, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: nwSkillSpace, CooldownMS: 25000}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					n.mu.Lock()
					if n.epoch != epoch {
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
							{TargetID: targetID, TemplateID: nwBuffSpMark, Stacks: 1, DurationMS: 3000},
						},
					}
				},
			}},
		}

	case 10:
		if n.rCharges <= 0 || n.mp < 25 {
			return ActionResult{}
		}
		n.rCharges--
		if n.rNextChargeAt == 0 {
			n.rNextChargeAt = now + 8000
		}
		mpDelta := n.addMPLocked(ctx, -25)
		baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))

		return ActionResult{
			MPGain:    mpDelta,
			Skills:    []SkillEvent{{Template: nwSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: nwSkillR, CooldownMS: 4000}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, TemplateID: nwBuffRCast, Stacks: 1, DurationMS: 500}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					n.mu.Lock()
					valid := n.epoch == epoch
					n.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					var fires []FireEvent
					for _, deg := range []float64{0, -30, 30} {
						ang := baseAngle + deg*math.Pi/180.0
						fx := startX + int16(math.Round(408*math.Cos(ang)))
						fy := startY + int16(math.Round(408*math.Sin(ang)))
						fires = append(fires, FireEvent{
							Template:     nwSkillR,
							StartX:       startX,
							StartY:       startY,
							DestX:        fx,
							DestY:        fy,
							Speed:        450,
							DamageMult:   0.15,
							School:       "physical",
							ThroughWalls: true,
						})
					}
					return ActionResult{Fires: fires}
				},
			}},
		}
	}

	return ActionResult{}
}
