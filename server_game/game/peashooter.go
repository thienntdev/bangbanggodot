package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000033, func() ActorBehavior {
		return &PeaShooterBehavior{eCount: 2}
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
	objID  uint32
}

type peaBomb struct {
	carrierID   uint32
	x, y        int16
	explodeAtMS int64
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
	bombs []*peaBomb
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
	p.bombs = nil
}

func (p *PeaShooterBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: peaBasicNormal, PreserveCooldown: true},
			{SlotNo: 2, SkillID: peaSkillSpace, PreserveCooldown: true},
		},
		Cooldowns: []CooldownEvent{{
			SlotNo:   1,
			SkillID:  peaSkillE,
			HasCount: true,
			Count:    2,
		}},
	}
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
		{SlotNo: 0, SkillID: peaBasicNormal, PreserveCooldown: true},
		{SlotNo: 2, SkillID: peaSkillSpace, PreserveCooldown: true},
	}
	return res
}

func resolvePeaAim(ctx *ActorContext, targetX, targetY int16) (int16, int16) {
	if targetX != 0 || targetY != 0 {
		return targetX, targetY
	}
	return ctx.TargetX, ctx.TargetY
}

func (p *PeaShooterBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()

	if ctx.SlotOnCD && !(slotNo == 2 && p.gatling) {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	if p.lastMPRegenMS == 0 {
		p.lastMPRegenMS = now
	}
	photoRes := p.clearPhotoLocked(ctx.ActorID, now)
	ax, ay := resolvePeaAim(ctx, targetX, targetY)

	var res ActionResult
	switch slotNo {
	case 0:
		res = p.useBasic(ctx, ax, ay)
	case 1:
		res = p.useSkillE(ctx, now, ax, ay)
	case 2:
		res = p.useSkillSpace(ctx)
	case 10:
		res = p.useSkillR(ctx, ax, ay)
	}
	res.Buffs = append(photoRes.Buffs, res.Buffs...)
	return res
}

func (p *PeaShooterBehavior) useBasic(ctx *ActorContext, aimX, aimY int16) ActionResult {
	if p.gatling {
		if ctx.HasMP && ctx.MP < 10 {
			res := p.endGatlingLocked(ctx.ActorID)
			res.BypassMPCost = true
			res.BypassCooldown = true
			return res
		}
		destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 720, true)
		return ActionResult{
			MPGain: -10,
			Fires: []FireEvent{{
				Template:         peaBasicGatling,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            destX,
				DestY:            destY,
				Speed:            700,
				DamageMult:       1.5,
				School:           "energy",
				Basic:            true,
				ThroughWalls:     true,
				StructureDmgMult: 0.25,
			}},
		}
	}

	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 550, true)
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

func (p *PeaShooterBehavior) useSkillE(ctx *ActorContext, now int64, aimX, aimY int16) ActionResult {
	if p.eCount <= 0 {
		return ActionResult{}
	}
	p.eCount--
	if p.eNextChargeMS == 0 {
		p.eNextChargeMS = now + 8000
	}

	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 360, false)
	trap := &peaTrap{
		x:     destX,
		y:     destY,
		armMS: now + 1000,
		endMS: now + 46000,
	}
	p.traps = append(p.traps, trap)

	cdMS := uint32(1000)
	exactCD := false
	if p.eCount == 0 && p.eNextChargeMS > now {
		cdMS = uint32(p.eNextChargeMS - now)
		exactCD = true
	}

	trapRef := trap
	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo:        1,
			SkillID:       peaSkillE,
			CooldownMS:    cdMS,
			ExactCooldown: exactCD,
			HasCount:      true,
			Count:         int8(p.eCount),
			NextChargeMS:  uint64(p.eNextChargeMS),
		}},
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
			OnSpawned: func(id uint32) {
				p.mu.Lock()
				trapRef.objID = id
				p.mu.Unlock()
			},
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
	if ctx.HasMP && ctx.MP < 10 {
		return ActionResult{}
	}

	p.gatling = true
	var res ActionResult
	res.BypassMPCost = true
	res.DamageReducePct = 0.25
	res.DamageReduceMS = 60000
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: peaSkillSpace, CooldownMS: 20000, ServerOnly: true}}
	for _, bid := range peaGatlingBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
		})
	}
	res.SlotSwaps = []SlotSwapEvent{
		{SlotNo: 0, SkillID: peaBasicGatling, PreserveCooldown: true},
		{SlotNo: 2, SkillID: peaSkillSpaceOff, KeepServerCooldown: true},
	}
	return res
}

func (p *PeaShooterBehavior) useSkillR(ctx *ActorContext, aimX, aimY int16) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 480, false)
	now := time.Now().UnixMilli()

	var carrierID uint32
	bx, by := destX, destY
	bestDist := 96.0
	for _, a := range ctx.Actors {
		if !a.Alive || math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > 480 {
			continue
		}
		d := math.Hypot(float64(a.X-destX), float64(a.Y-destY))
		if d <= bestDist {
			bestDist = d
			carrierID = a.ID
			bx, by = a.X, a.Y
		}
	}

	p.bombs = append(p.bombs, &peaBomb{
		carrierID:   carrierID,
		x:           bx,
		y:           by,
		explodeAtMS: now + 2000,
	})

	res := ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: peaSkillR, CooldownMS: 10000}},
		Skills: []SkillEvent{{
			Template: peaSkillR,
			TargetID: carrierID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    bx,
			DestY:    by,
		}},
	}
	if carrierID != 0 {
		res.Buffs = []BuffEvent{{
			TargetID: carrierID, TemplateID: peaBuffRBomb, InstID: peaBuffRBomb, Stacks: 1, DurationMS: 2000,
		}}
	}
	return res
}

func (p *PeaShooterBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != peaBasicNormal && template != peaBasicGatling {
		return ActionResult{}
	}
	mp := int32(0)
	if template == peaBasicNormal {
		mp = 5
	}
	return ActionResult{
		MPGain: mp,
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: peaBuffBloodSeed1, InstID: peaBuffBloodSeed1, Stacks: 0, DurationMS: 2000},
			{TargetID: targetID, TemplateID: peaBuffBloodSeed2, InstID: peaBuffBloodSeed2, Stacks: 0, DurationMS: 2000},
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
	res := p.clearPhotoLocked(ctx.ActorID, time.Now().UnixMilli())
	for _, tr := range p.traps {
		if tr.objID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove: true, DestroyOnExpire: true, ObjectID: tr.objID,
			})
		}
	}
	p.traps = nil
	for _, b := range p.bombs {
		if b.carrierID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: b.carrierID, TemplateID: peaBuffRBomb, InstID: peaBuffRBomb, Remove: true,
			})
		}
	}
	p.bombs = nil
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
		prev := p.eCount
		for p.eCount < 2 && nowMS >= p.eNextChargeMS {
			p.eCount++
			p.eNextChargeMS += 8000
		}
		if p.eCount >= 2 {
			p.eNextChargeMS = 0
		}
		if p.eCount != prev {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       1,
				SkillID:      peaSkillE,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(p.eCount),
				NextChargeMS: uint64(p.eNextChargeMS),
			})
		}
	}

	// 2b. Auto-exit Gatling when MP reaches 0
	if p.gatling && ctx.HasMP && ctx.MP <= 0 {
		gRes := p.endGatlingLocked(ctx.ActorID)
		res.ClearDamageReduce = gRes.ClearDamageReduce
		res.Buffs = append(res.Buffs, gRes.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, gRes.SlotSwaps...)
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
			if tr.objID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove: true, DestroyOnExpire: true, ObjectID: tr.objID,
				})
			}
			continue
		}
		if !tr.armed && nowMS >= tr.armMS {
			tr.armed = true
			trapRef := tr
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        peaSkillEArmed,
				PosX:            tr.x,
				PosY:            tr.y,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          45000,
				DestroyOnExpire: true,
				OnSpawned: func(id uint32) {
					p.mu.Lock()
					trapRef.objID = id
					p.mu.Unlock()
				},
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
				DamageMult: 2.37,
				Lifesteal:  0.5,
				OnHitBuffs: []uint32{peaBuffTrapRoot, peaBuffTrapSil},
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					p.mu.Lock()
					trapRef.used = true
					oid := trapRef.objID
					trapRef.objID = 0
					p.mu.Unlock()
					out := ActionResult{MPGain: 25}
					if oid != 0 {
						out.Objects = []ObjectEvent{{Remove: true, DestroyOnExpire: true, ObjectID: oid}}
					}
					return out
				},
			})
		}
		activeTraps = append(activeTraps, tr)
	}
	p.traps = activeTraps

	// 5. R carried cherry bombs tracking & detonation
	if len(p.bombs) > 0 {
		var activeBombs []*peaBomb
		for _, b := range p.bombs {
			if b.carrierID != 0 {
				carrierAlive := false
				for _, a := range ctx.Actors {
					if a.ID == b.carrierID {
						carrierAlive = a.Alive
						if a.Alive {
							b.x, b.y = a.X, a.Y
						}
						break
					}
				}
				if len(ctx.Actors) > 0 && !carrierAlive {
					continue
				}
			}
			if nowMS >= b.explodeAtMS {
				if b.carrierID != 0 {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID: b.carrierID, TemplateID: peaBuffRBombFX, InstID: peaBuffRBombFX, Stacks: 1, DurationMS: 500,
					})
				}
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:      "circle",
					Template:   peaSkillRExplode,
					StartX:     b.x,
					StartY:     b.y,
					DestX:      b.x,
					DestY:      b.y,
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
				})
				continue
			}
			activeBombs = append(activeBombs, b)
		}
		p.bombs = activeBombs
	}

	return res
}
