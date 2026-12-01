package game

import (
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000033, func() ActorBehavior {
		return &PeaShooterBehavior{}
	})
}

const (
	peaShooterTankID = 10000033

	// Skill IDs
	peaBasicNormal   = 307100
	peaSkillE        = 307201
	peaSkillEArmed   = 307211
	peaSkillSpace    = 307301
	peaSkillSpaceOff = 307311
	peaBasicGatling  = 307321
	peaSkillR        = 307401
	peaSkillRExplode = 307402

	// Buff IDs
	peaBuffBloodSeed1 = 307121 // +5%/stack basic damage (2s)
	peaBuffBloodSeed2 = 307122 // +5%/stack gatling damage (2s)
	peaBuffPhotoHeal  = 307131 // +2.5% MaxHP / 500ms
	peaBuffPhotoInv   = 307132 // stealth / untargetable
	peaBuffPhotoMP    = 307133 // +5 MP / 500ms
	peaBuffTrapRoot   = 307231 // E trap root (1.5s)
	peaBuffTrapSil    = 307232 // E trap silence (2s)
	peaBuffGatRoot    = 307301 // root self during Gatling
	peaBuffGatSpd     = 307302 // +300% fire rate
	peaBuffGatDR      = 307303 // -50% incoming damage
	peaBuffGatFX      = 307304 // Gatling FX
	peaBuffGatSwap2   = 307305 // swap Space to 307311
	peaBuffGatSwap0   = 307306 // swap Basic to 307321
	peaBuffRBomb      = 307401 // R cherry bomb mark (2s)
	peaBuffRBombFX    = 307403 // R explosion FX (500ms)
)

var peaPhotoBuffs = []uint32{peaBuffPhotoHeal, peaBuffPhotoInv, peaBuffPhotoMP}
var peaGatlingBuffs = []uint32{peaBuffGatRoot, peaBuffGatSpd, peaBuffGatDR, peaBuffGatFX, peaBuffGatSwap2, peaBuffGatSwap0}

type peaTrap struct {
	x, y   int16
	armMS  int64
	endMS  int64
	armed  bool
	used   bool
}

// PeaShooterBehavior implements Pea Shooter (10000033) combat logic matching BangBang_Offline/server/pea_actions.py.
// Damage school: energy. Resource: 200 MP (regen +5 MP/s, +5 MP on bullet hit, Gatling shots cost 10 MP).
type PeaShooterBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch     uint64
	lastMPRegenMS int64

	eCount        int
	eNextChargeMS int64

	gatling bool

	lastPosX          int16
	lastPosY          int16
	stationarySinceMS int64
	photosynthesis    bool
	photoNextTickMS   int64

	traps []*peaTrap
}

func (p *PeaShooterBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	p.castEpoch++
	p.lastMPRegenMS = now
	p.eCount = 2
	p.eNextChargeMS = 0
	p.gatling = false
	p.lastPosX = ctx.PosX
	p.lastPosY = ctx.PosY
	p.stationarySinceMS = now
	p.photosynthesis = false
	p.photoNextTickMS = 0
	p.traps = nil
}

func (p *PeaShooterBehavior) clearPhotoLocked(actorID uint32, now int64) ActionResult {
	p.stationarySinceMS = now
	if !p.photosynthesis {
		return ActionResult{}
	}
	p.photosynthesis = false
	p.photoNextTickMS = 0
	var res ActionResult
	for _, bid := range peaPhotoBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true,
		})
	}
	return res
}

func (p *PeaShooterBehavior) endGatlingLocked(actorID uint32) ActionResult {
	p.gatling = false
	var res ActionResult
	res.ClearDamageReduce = true
	for _, bid := range peaGatlingBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true,
		})
	}
	res.SlotSwaps = []SlotSwapEvent{
		{SlotNo: 0, SkillID: peaBasicNormal},
		{SlotNo: 2, SkillID: peaSkillSpace},
	}
	return res
}

func (p *PeaShooterBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now().UnixMilli()
	if p.lastMPRegenMS == 0 {
		p.lastMPRegenMS = now
	}
	photoRes := p.clearPhotoLocked(ctx.ActorID, now)

	var res ActionResult
	switch slotNo {
	case 0:
		res = p.useBasic(ctx)
	case 1:
		res = p.useSkillE(ctx, now)
	case 2:
		res = p.useSkillSpace(ctx)
	case 10:
		res = p.useSkillR(ctx)
	}
	res.Buffs = append(photoRes.Buffs, res.Buffs...)
	return res
}

func (p *PeaShooterBehavior) useBasic(ctx *ActorContext) ActionResult {
	if p.gatling {
		destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 720, true)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   peaBasicGatling,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      destX,
				DestY:      destY,
				Speed:      600,
				DamageMult: 1.5,
				School:     "energy",
				Basic:      true,
				Piercing:   true,
			}},
		}
	}

	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 550, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   peaBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      1050,
			DamageMult: 1.5,
			School:     "energy",
			Basic:      true,
		}},
	}
}

func (p *PeaShooterBehavior) useSkillE(ctx *ActorContext, now int64) ActionResult {
	if p.eCount <= 0 {
		return ActionResult{}
	}
	p.eCount--
	if p.eNextChargeMS == 0 {
		p.eNextChargeMS = now + 8000
	}

	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 360, false)
	trap := &peaTrap{
		x:     destX,
		y:     destY,
		armMS: now + 1000,
		endMS: now + 46000,
	}
	p.traps = append(p.traps, trap)

	cdMS := uint32(1000)
	if p.eCount == 0 && p.eNextChargeMS > now {
		cdMS = uint32(p.eNextChargeMS - now)
	}

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: peaSkillE, CooldownMS: cdMS}},
		Skills: []SkillEvent{{
			Template: peaSkillE,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		Objects: []ObjectEvent{{
			Template:        peaSkillE,
			PosX:            destX,
			PosY:            destY,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          1000,
			DestroyOnExpire: true,
		}},
	}
}

func (p *PeaShooterBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	if p.gatling {
		res := p.endGatlingLocked(ctx.ActorID)
		res.BypassCooldown = true
		res.BypassMPCost = true
		return res
	}

	p.gatling = true
	var res ActionResult
	res.BypassMPCost = true
	res.DamageReducePct = 0.5
	res.DamageReduceMS = 60000
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: peaSkillSpace, CooldownMS: 20000}}
	for _, bid := range peaGatlingBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
		})
	}
	res.SlotSwaps = []SlotSwapEvent{
		{SlotNo: 0, SkillID: peaBasicGatling},
		{SlotNo: 2, SkillID: peaSkillSpaceOff},
	}
	return res
}

func (p *PeaShooterBehavior) useSkillR(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 480, false)
	epoch := p.castEpoch

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: peaSkillR, CooldownMS: 10000}},
		Skills: []SkillEvent{{
			Template: peaSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 2000,
			Run: func() ActionResult {
				p.mu.Lock()
				cancelled := p.castEpoch != epoch
				p.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   peaSkillRExplode,
						StartX:     destX,
						StartY:     destY,
						DestX:      destX,
						DestY:      destY,
						Radius:     144,
						School:     "energy",
						DamageMult: 2.78,
						Lifesteal:  0.5,
						OnAreaHit: func(hitCount int) ActionResult {
							if hitCount <= 0 {
								return ActionResult{}
							}
							return ActionResult{MPGain: 25}
						},
					}},
				}
			},
		}},
	}
}

func (p *PeaShooterBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != peaBasicNormal && template != peaBasicGatling {
		return ActionResult{}
	}
	return ActionResult{
		MPGain: 5,
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: peaBuffBloodSeed1, InstID: peaBuffBloodSeed1, Stacks: 1, DurationMS: 2000},
			{TargetID: targetID, TemplateID: peaBuffBloodSeed2, InstID: peaBuffBloodSeed2, Stacks: 1, DurationMS: 2000},
		},
	}
}

func (p *PeaShooterBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	p.castEpoch++
	p.traps = nil
	res := p.clearPhotoLocked(ctx.ActorID, time.Now().UnixMilli())
	if p.gatling {
		gRes := p.endGatlingLocked(ctx.ActorID)
		res.ClearDamageReduce = true
		res.Buffs = append(res.Buffs, gRes.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, gRes.SlotSwaps...)
	}
	return res
}

func (p *PeaShooterBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult

	// 1. Passive MP regen (+5 MP / 1000ms)
	if p.lastMPRegenMS == 0 {
		p.lastMPRegenMS = nowMS
	} else if nowMS-p.lastMPRegenMS >= 1000 {
		ticks := int32((nowMS - p.lastMPRegenMS) / 1000)
		p.lastMPRegenMS += int64(ticks) * 1000
		res.MPGain += 5 * ticks
	}

	// 2. E charge recharge
	if p.eNextChargeMS > 0 && nowMS >= p.eNextChargeMS {
		for p.eCount < 2 && nowMS >= p.eNextChargeMS {
			p.eCount++
			p.eNextChargeMS += 8000
		}
		if p.eCount >= 2 {
			p.eNextChargeMS = 0
		}
	}

	// 3. Photosynthesis stationary check (2500ms)
	if ctx.PosX != p.lastPosX || ctx.PosY != p.lastPosY || p.gatling {
		p.lastPosX = ctx.PosX
		p.lastPosY = ctx.PosY
		clr := p.clearPhotoLocked(ctx.ActorID, nowMS)
		res.Buffs = append(res.Buffs, clr.Buffs...)
	} else if !p.photosynthesis && nowMS-p.stationarySinceMS >= 2500 {
		p.photosynthesis = true
		p.photoNextTickMS = nowMS + 500
		for _, bid := range peaPhotoBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
			})
		}
	} else if p.photosynthesis && nowMS >= p.photoNextTickMS {
		p.photoNextTickMS += 500
		res.HealSelfMaxPct += 0.025
		res.MPGain += 5
	}

	// 4. E traps arm & trigger check
	var activeTraps []*peaTrap
	for _, tr := range p.traps {
		if tr.used || nowMS >= tr.endMS {
			continue
		}
		if !tr.armed && nowMS >= tr.armMS {
			tr.armed = true
			res.Objects = append(res.Objects, ObjectEvent{
				Template: peaSkillEArmed,
				PosX:     tr.x,
				PosY:     tr.y,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   45000,
			})
		}
		if tr.armed {
			trapRef := tr
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   peaSkillE,
				StartX:     tr.x,
				StartY:     tr.y,
				DestX:      tr.x,
				DestY:      tr.y,
				Radius:     72,
				School:     "energy",
				DamageMult: 1.57,
				Lifesteal:  0.5,
				OnHitBuffs: []uint32{peaBuffTrapRoot, peaBuffTrapSil},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					p.mu.Lock()
					trapRef.used = true
					p.mu.Unlock()
					return ActionResult{MPGain: 25}
				},
			})
		}
		activeTraps = append(activeTraps, tr)
	}
	p.traps = activeTraps

	return res
}
