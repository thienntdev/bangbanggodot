package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000030, func() ActorBehavior {
		return &DarkKnightBehavior{}
	})
}

const (
	darkKnightTankID = 10000030

	// Skill IDs
	dkBasicNormal = 305100
	dkSkillE      = 305201
	dkSkillSpace  = 305301
	dkSkillR      = 305401
	dkSkillRDart  = 305411

	// Buff IDs
	dkBuffPoison1     = 305100 // 1% MaxHP/s DoT (3s)
	dkBuffPoison2     = 305101 // 2% MaxHP/s DoT (3s)
	dkBuffPoison3     = 305102 // 3% MaxHP/s DoT (3s)
	dkBuffHealRed     = 305112 // -30% healing received (3s)
	dkBuffStealthCrit = 305201 // +50% crit & +25% pierce (5s)
	dkBuffStealthInv  = 305202 // stealth / untargetable (5s)
	dkBuffStealthSpd  = 305203 // +25% move speed (5s)
	dkBuffStealthSup  = 305204 // stealth support (5s)
	dkBuffStealthWarn = 305205 // stealth warning pulse (5s)
	dkBuffSpaceDoT    = 305301 // 0.9x physical/s for 5s
	dkBuffSpaceSlow   = 305313 // -50% decaying slow (5s)
	dkBuffSpaceAnti   = 305314 // -50% healing received (5s)
	dkBuffRChan1      = 305401 // R channel state (1s)
	dkBuffRChanLock   = 305402 // lock other skills (1s)
	dkBuffRChanCC     = 305403 // CC-immune first 250ms
	dkBuffRChanFX     = 305404 // R channel FX (1s)
)

var dkStealthBuffs = []uint32{
	dkBuffStealthCrit,
	dkBuffStealthInv,
	dkBuffStealthSpd,
	dkBuffStealthSup,
	dkBuffStealthWarn,
}

var dkChannelBuffs = []uint32{
	dkBuffRChan1,
	dkBuffRChanLock,
	dkBuffRChanCC,
	dkBuffRChanFX,
}

// DarkKnightBehavior implements Dark Knight (10000030) combat logic matching BangBang_Offline/server/darkknight_actions.py.
// Damage school: physical. Resource: no Mana (MP = 0, all skills cost 0 MP).
type DarkKnightBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch     uint64
	stealthActive bool
	stealthEndMS  int64

	poisonStacks map[uint32]int
	poisonExpMS  map[uint32]int64
}

func (dk *DarkKnightBehavior) OnSpawn(ctx *ActorContext) {
	dk.mu.Lock()
	defer dk.mu.Unlock()

	dk.castEpoch++
	dk.stealthActive = false
	dk.stealthEndMS = 0
	dk.poisonStacks = make(map[uint32]int)
	dk.poisonExpMS = make(map[uint32]int64)
}

func (dk *DarkKnightBehavior) breakStealthLocked(actorID uint32) ActionResult {
	var res ActionResult
	if !dk.stealthActive {
		return res
	}
	dk.stealthActive = false
	dk.stealthEndMS = 0
	for _, bid := range dkStealthBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true,
		})
	}
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: dkSkillE, CooldownMS: 8000}}
	return res
}

func (dk *DarkKnightBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, skillID uint32, targetX, targetY int16) ActionResult {
	dk.mu.Lock()
	defer dk.mu.Unlock()

	now := time.Now().UnixMilli()
	var brk ActionResult
	if slotNo != 1 && dk.stealthActive {
		brk = dk.breakStealthLocked(ctx.ActorID)
	}

	var res ActionResult
	switch slotNo {
	case 0:
		res = dk.useBasic(ctx)
	case 1:
		res = dk.useSkillE(ctx, now)
	case 2:
		res = dk.useSkillSpace(ctx)
	case 10:
		res = dk.useSkillR(ctx)
	}

	res.Buffs = append(brk.Buffs, res.Buffs...)
	res.Cooldowns = append(brk.Cooldowns, res.Cooldowns...)
	return res
}

func (dk *DarkKnightBehavior) useBasic(ctx *ActorContext) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 580, true)
	return ActionResult{
		BypassMPCost: true,
		Fires: []FireEvent{{
			Template:   dkBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      1050,
			DamageMult: 1.5,
			School:     "physical",
			Basic:      true,
		}},
	}
}

func (dk *DarkKnightBehavior) useSkillE(ctx *ActorContext, now int64) ActionResult {
	dk.stealthActive = true
	dk.stealthEndMS = now + 5000

	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: dkSkillE, CooldownMS: 5000}}
	res.Skills = []SkillEvent{{
		Template: dkSkillE,
		TargetID: ctx.ActorID,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.PosX,
		DestY:    ctx.PosY,
	}}
	for _, bid := range dkStealthBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 5000,
		})
	}
	return res
}

func (dk *DarkKnightBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	// Jump backward 192px away from target direction
	backTargetX := 2*ctx.PosX - ctx.TargetX
	backTargetY := 2*ctx.PosY - ctx.TargetY
	intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, backTargetX, backTargetY, 192, true)
	landX, landY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: dkSkillSpace, CooldownMS: 25000}},
		Moves: []MoveEvent{{
			TargetID: ctx.ActorID,
			DestX:    landX,
			DestY:    landY,
			Speed:    960,
			MoveType: 4,
		}},
		Skills: []SkillEvent{{
			Template: dkSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.TargetX,
			DestY:    ctx.TargetY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "cone",
			Template:   dkSkillSpace,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.TargetX,
			DestY:      ctx.TargetY,
			Radius:     240,
			AngleDeg:   90,
			School:     "physical",
			DamageMult: 0.9,
			OnHitBuffs: []uint32{dkBuffSpaceDoT, dkBuffSpaceSlow, dkBuffSpaceAnti, dkBuffPoison1, dkBuffHealRed},
		}},
	}
}

func (dk *DarkKnightBehavior) useSkillR(ctx *ActorContext) ActionResult {
	epoch := dk.castEpoch
	actorID := ctx.ActorID
	dx := float64(ctx.TargetX - ctx.PosX)
	dy := float64(ctx.TargetY - ctx.PosY)
	if dx == 0 && dy == 0 {
		dx = 1
	}
	dist := math.Hypot(dx, dy)
	dirX := int16(math.Round(dx / dist * 600.0))
	dirY := int16(math.Round(dy / dist * 600.0))

	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: dkSkillR, CooldownMS: 6000}}
	res.Skills = []SkillEvent{{
		Template: dkSkillR,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    ctx.TargetX,
		DestY:    ctx.TargetY,
	}}
	res.Buffs = []BuffEvent{
		{TargetID: actorID, TemplateID: dkBuffRChan1, InstID: dkBuffRChan1, Stacks: 1, DurationMS: 1000},
		{TargetID: actorID, TemplateID: dkBuffRChanLock, InstID: dkBuffRChanLock, Stacks: 1, DurationMS: 1000},
		{TargetID: actorID, TemplateID: dkBuffRChanCC, InstID: dkBuffRChanCC, Stacks: 1, DurationMS: 250},
		{TargetID: actorID, TemplateID: dkBuffRChanFX, InstID: dkBuffRChanFX, Stacks: 1, DurationMS: 1000},
	}

	for _, delay := range []int{50, 250, 450, 650, 850} {
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: delay,
			Run: func() ActionResult {
				dk.mu.Lock()
				cancelled := dk.castEpoch != epoch
				dk.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					Fires: []FireEvent{{
						Template:   dkSkillRDart,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      ctx.PosX + dirX,
						DestY:      ctx.PosY + dirY,
						Speed:      700,
						DamageMult: 1.0,
						School:     "physical",
						Basic:      true,
						Piercing:   true,
					}},
				}
			},
		})
	}

	res.Delayed = append(res.Delayed, DelayedAction{
		DelayMS: 1000,
		Run: func() ActionResult {
			dk.mu.Lock()
			cancelled := dk.castEpoch != epoch
			dk.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			var endRes ActionResult
			endRes.SkillStops = []SkillStopEvent{{CasterID: actorID, SkillID: dkSkillR}}
			for _, bid := range dkChannelBuffs {
				endRes.Buffs = append(endRes.Buffs, BuffEvent{
					TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true,
				})
			}
			return endRes
		},
	})

	return res
}

func (dk *DarkKnightBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != dkBasicNormal && template != dkSkillRDart {
		return ActionResult{}
	}
	dk.mu.Lock()
	defer dk.mu.Unlock()

	now := time.Now().UnixMilli()
	if dk.poisonStacks == nil {
		dk.poisonStacks = make(map[uint32]int)
		dk.poisonExpMS = make(map[uint32]int64)
	}
	st := 1
	if exp := dk.poisonExpMS[targetID]; exp > now {
		st = dk.poisonStacks[targetID] + 1
		if st > 3 {
			st = 3
		}
	}
	dk.poisonStacks[targetID] = st
	dk.poisonExpMS[targetID] = now + 3000

	poisonBuff := uint32(dkBuffPoison1 + st - 1)
	var res ActionResult
	for _, old := range []uint32{dkBuffPoison1, dkBuffPoison2, dkBuffPoison3} {
		if old != poisonBuff {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: targetID, TemplateID: old, InstID: old, Remove: true,
			})
		}
	}
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: targetID, TemplateID: poisonBuff, InstID: poisonBuff, Stacks: 1, DurationMS: 3000},
		BuffEvent{TargetID: targetID, TemplateID: dkBuffHealRed, InstID: dkBuffHealRed, Stacks: 1, DurationMS: 3000},
	)
	return res
}

func (dk *DarkKnightBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	dk.mu.Lock()
	defer dk.mu.Unlock()

	if ctx.Killed {
		dk.castEpoch++
		res := dk.breakStealthLocked(ctx.ActorID)
		res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: dkSkillR}}
		for _, bid := range dkChannelBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
			})
		}
		return res
	}

	if damage > 0 && dk.stealthActive {
		return dk.breakStealthLocked(ctx.ActorID)
	}
	return ActionResult{}
}

func (dk *DarkKnightBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	dk.mu.Lock()
	defer dk.mu.Unlock()

	if dk.stealthActive && nowMS >= dk.stealthEndMS {
		return dk.breakStealthLocked(ctx.ActorID)
	}
	return ActionResult{}
}
