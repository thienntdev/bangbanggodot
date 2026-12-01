package game

import (
	"sync"
	"time"
)

const (
	asnBasicNormal  = uint32(322100) // Phi Đao (1.0x physical)
	asnBuffKillSpd  = uint32(322113) // +200% tốc chạy sau hạ gục (2s)
	asnSkillE       = uint32(322201) // Tứ Cơ Nhi Động (tàng hình 12s)
	asnSkillSpace1  = uint32(322301) // Lộn 240px + tàng hình 0.5s
	asnBuffRecast   = uint32(322302) // Mở Recast Space2 (3s)
	asnSkillSpace2  = uint32(322311) // Recast đâm xuyên 1.8x
	asnBuffStabAmp  = uint32(322322) // Cộng dồn +25% sát thương Space2 (3s)
	asnBuffStabFX   = uint32(322323) // Hiệu ứng đâm Space2 (500ms)
	asnSkillR       = uint32(322401) // Ám Sát Thủ Nỗ (xuyên 1.25x)
	asnBuffRHealFX  = uint32(322422) // Hiệu ứng hồi máu khi proc dấu ấn R
	asnBuffRStun    = uint32(322431) // Choáng 1s khi proc dấu ấn R
)

var asnPassiveBuffs = []uint32{322102, 322103}
var asnStealthBuffs = []uint32{322201, 322202, 322203, 322204}
var asnAmbushBuffs = []uint32{322211, 322212, 322213, 322214}
var asnRollBuffs = []uint32{322302, 322303, 322304, 322305, 322306, 322307, 322311}
var asnRMarkBuffs = []uint32{322402, 322403, 322404, 322405, 322406, 322407, 322409}

// AssassinBehavior implements TankID 10000048 (Sát thủ / AssassinActions).
type AssassinBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	stealthEndMS int64
	ambushEndMS  int64

	spaceCount        int
	spaceNextChargeMS int64
	recastEndMS       int64

	rReady     bool
	rMarks     map[uint32]int64
	rFirstProc map[uint32]bool
}

func init() {
	RegisterTankBehavior(10000048, func() ActorBehavior {
		return &AssassinBehavior{}
	})
}

func (a *AssassinBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.spawnBuffSent = false
	a.castEpoch++
	a.stealthEndMS = 0
	a.ambushEndMS = 0
	a.spaceCount = 3
	a.spaceNextChargeMS = 0
	a.recastEndMS = 0
	a.rReady = false
	a.rMarks = make(map[uint32]int64)
	a.rFirstProc = make(map[uint32]bool)
}

func (a *AssassinBehavior) revealLocked(actorID uint32, now int64) (buffs []BuffEvent, dr float64, drMS int64) {
	if a.stealthEndMS <= now {
		return nil, 0, 0
	}
	a.stealthEndMS = 0
	a.ambushEndMS = now + 5000
	for _, bid := range asnStealthBuffs {
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true})
	}
	for _, bid := range asnAmbushBuffs {
		dur := uint32(3000)
		if bid == 322212 || bid == 322213 {
			dur = 5000
		}
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur})
	}
	return buffs, 0.25, 3000
}

func (a *AssassinBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.rReady {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		revBuffs, dr, drMS := a.revealLocked(ctx.ActorID, now)
		crit := now < a.ambushEndMS
		critMult := 0.0
		if crit {
			critMult = 1.5
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			BypassMPCost:    true,
			Buffs:           revBuffs,
			DamageReducePct: dr,
			DamageReduceMS:  drMS,
			Fires: []FireEvent{{
				Template:       asnBasicNormal,
				StartX:         ctx.PosX,
				StartY:         ctx.PosY,
				DestX:          tx,
				DestY:          ty,
				Speed:          583,
				DamageMult:     1.0,
				School:         "physical",
				Basic:          true,
				ForceCrit:      crit,
				CritMultiplier: critMult,
			}},
		}

	case 1:
		if a.stealthEndMS > now {
			return ActionResult{}
		}
		a.stealthEndMS = now + 12000
		var buffs []BuffEvent
		for _, bid := range asnStealthBuffs {
			dur := uint32(12000)
			if bid == 322202 {
				dur = 750
			}
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur})
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: asnSkillE, CooldownMS: 10000}},
			Skills: []SkillEvent{{
				Template: asnSkillE, TargetID: ctx.ActorID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY,
			}},
			Buffs: buffs,
		}

	case 2:
		if a.recastEndMS > now {
			return a.useSpaceRecastLocked(ctx, destX, destY, now)
		}
		return a.useSpaceRollLocked(ctx, destX, destY, now)

	case 10:
		return a.useSkillRLocked(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (a *AssassinBehavior) useSpaceRollLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	if a.spaceCount <= 0 {
		return ActionResult{}
	}
	a.spaceCount--
	if a.spaceNextChargeMS == 0 {
		a.spaceNextChargeMS = now + 6000
	}
	a.recastEndMS = now + 3000

	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 240, true)
	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

	var buffs []BuffEvent
	for _, bid := range asnRollBuffs {
		dur := uint32(1000)
		if bid == asnBuffRecast {
			dur = 3000
		} else if bid == 322303 {
			dur = 500
		}
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur})
	}
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: asnSkillSpace1, CooldownMS: 1000}},
		SlotSwaps:    []SlotSwapEvent{{SlotNo: 2, SkillID: asnSkillSpace2}},
		Moves:        []MoveEvent{{DestX: dx, DestY: dy, Speed: 720, MoveType: 4}},
		Buffs:        buffs,
	}
}

func (a *AssassinBehavior) useSpaceRecastLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	a.recastEndMS = 0
	revBuffs, dr, drMS := a.revealLocked(ctx.ActorID, now)
	crit := now < a.ambushEndMS

	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 300, false)
	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

	buffs := append(revBuffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffRecast, InstID: asnBuffRecast, Remove: true})
	return ActionResult{
		BypassCooldown:  true,
		BypassMPCost:    true,
		DamageReducePct: dr,
		DamageReduceMS:  drMS,
		SlotSwaps:       []SlotSwapEvent{{SlotNo: 2, SkillID: asnSkillSpace1}},
		Buffs:           buffs,
		Skills: []SkillEvent{{
			Template: asnSkillSpace2, StartX: ctx.PosX, StartY: ctx.PosY, DestX: dx, DestY: dy,
		}},
		Moves: []MoveEvent{{DestX: dx, DestY: dy, Speed: 720, MoveType: 3}},
		AreaHits: []AreaHitEvent{{
			Shape:      "rect",
			Template:   asnSkillSpace2,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      dx,
			DestY:      dy,
			Radius:     300,
			HalfWidth:  72,
			School:     "physical",
			DamageMult: 1.8,
			Basic:      true,
			ForceCrit:  crit,
			OnHitBuffs: []uint32{asnBuffStabAmp, asnBuffStabFX},
		}},
	}
}

func (a *AssassinBehavior) useSkillRLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	a.rReady = true
	epoch := a.castEpoch
	revBuffs, dr, drMS := a.revealLocked(ctx.ActorID, now)
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)

	return ActionResult{
		BypassMPCost:    true,
		Cooldowns:       []CooldownEvent{{SlotNo: 10, SkillID: asnSkillR, CooldownMS: 8000}},
		DamageReducePct: dr,
		DamageReduceMS:  drMS,
		Buffs:           revBuffs,
		Skills: []SkillEvent{{
			Template: asnSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty, Ready: 1,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				a.mu.Lock()
				if a.castEpoch != epoch || !a.rReady {
					a.mu.Unlock()
					return ActionResult{}
				}
				a.rReady = false
				a.mu.Unlock()

				return ActionResult{
					Fires: []FireEvent{{
						Template:   asnSkillR,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      960,
						DamageMult: 1.25,
						School:     "physical",
						Piercing:   true,
					}},
				}
			},
		}},
	}
}

func (a *AssassinBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case asnBasicNormal:
		if exp, ok := a.rMarks[targetID]; ok && now < exp && !a.rFirstProc[targetID] {
			a.rFirstProc[targetID] = true
			atk := 273.0
			hp := 2175.0
			if ctx != nil && ctx.Config != nil {
				if ctx.Config.Combat.Attack > 0 {
					atk = ctx.Config.Combat.Attack
				}
				if ctx.Config.HP > 0 {
					hp = float64(ctx.Config.HP)
				}
			}
			return ActionResult{
				HealSelfMaxPct: (1.5 * atk) / hp,
				Buffs: []BuffEvent{
					{TargetID: ctx.ActorID, TemplateID: asnBuffRHealFX, InstID: asnBuffRHealFX, Stacks: 1, DurationMS: 500},
					{TargetID: targetID, TemplateID: asnBuffRStun, InstID: asnBuffRStun, Stacks: 1, DurationMS: 1000},
				},
			}
		}

	case asnSkillR:
		a.rMarks[targetID] = now + 3000
		a.rFirstProc[targetID] = false
		var buffs []BuffEvent
		for _, bid := range asnRMarkBuffs {
			buffs = append(buffs, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3000})
		}
		return ActionResult{Buffs: buffs}
	}
	return ActionResult{}
}

func (a *AssassinBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.rReady && damage > 0 {
		a.rReady = false
		a.castEpoch++
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: asnSkillR}},
		}
	}
	return ActionResult{}
}

func (a *AssassinBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	return ActionResult{
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: asnSkillE, CooldownMS: 0},
			{SlotNo: 10, SkillID: asnSkillR, CooldownMS: 0},
		},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: asnBuffKillSpd, InstID: asnBuffKillSpd, Stacks: 1, DurationMS: 2000,
		}},
	}
}

func (a *AssassinBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult
	if !a.spawnBuffSent {
		a.spawnBuffSent = true
		for _, bid := range asnPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1})
		}
	}

	if a.spaceNextChargeMS > 0 && nowMs >= a.spaceNextChargeMS {
		for a.spaceCount < 3 && nowMs >= a.spaceNextChargeMS {
			a.spaceCount++
			a.spaceNextChargeMS += 6000
		}
		if a.spaceCount >= 3 {
			a.spaceCount = 3
			a.spaceNextChargeMS = 0
		}
	}

	if a.recastEndMS > 0 && nowMs >= a.recastEndMS {
		a.recastEndMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: asnSkillSpace1})
	}
	return res
}
