package game

import (
	"math"
	"sync"
	"time"
)

const (
	asnBasicNormal  = uint32(322100) // Phi Đao (1.0x physical)
	asnBuffIsolated = uint32(322101) // Độc Hành (+25% sát thương khi không có đồng đội trong 300px)
	asnBuffKillSpd  = uint32(322113) // +200% tốc chạy sau hạ gục (2s)
	asnSkillE       = uint32(322201) // Tứ Cơ Nhi Động (tàng hình 12s)
	asnBuffWarn     = uint32(305221) // Cảnh báo tàng hình trong 600px
	asnSkillSpace1  = uint32(322301) // Lộn 240px + tàng hình 0.5s
	asnBuffRecast   = uint32(322302) // Mở Recast Space2 (3s)
	asnSkillSpace2  = uint32(322311) // Recast đâm xuyên 1.8x
	asnSkillStabFX  = uint32(322321) // Hiệu ứng đâm kiếm tay áo
	asnBuffStabAmp  = uint32(322322) // Cộng dồn +25% sát thương Space2 (3s, tối đa 2 tầng)
	asnBuffStabFX   = uint32(322323) // Hiệu ứng đâm Space2 (500ms)
	asnSkillR       = uint32(322401) // Ám Sát Thủ Nỗ (xuyên tường, xuyên địch 1.25x)
	asnBuffRMark    = uint32(322404) // Ấn Sát Thủ (3s -> nổ 20% máu đã mất)
	asnBuffRBlastFX = uint32(322412) // Hiệu ứng nổ ấn Sát Thủ (500ms)
	asnBuffRHealFX  = uint32(322422) // Hiệu ứng hồi máu khi proc dấu ấn R (500ms)
	asnBuffRStun    = uint32(322431) // Choáng 1s khi proc dấu ấn R
)

var asnPassiveBuffs = []uint32{322102, 322103}
var asnStealthBuffs = []uint32{322201, 322202, 322203, 322204}
var asnAmbushBuffs = []uint32{322211, 322212, 322213, 322214}
var asnRollBuffs = []uint32{322302, 322303, 322304, 322305, 322306, 322307, 322311}
var asnRMarkBuffs = []uint32{322402, 322403, 322404, 322405, 322406, 322407, 322409}

type asnRMarkState struct {
	endAtMS   int64
	firstProc bool
	isoMult   float64
}

type asnDashState struct {
	kind       string // "roll", "track", "pierce"
	targetID   uint32
	startX     int16
	startY     int16
	destX      int16
	destY      int16
	aimX       int16
	aimY       int16
	startAt    int64
	endAt      int64
	critical   bool
	hits       map[uint32]bool
	pierceDone bool
}

// AssassinBehavior implements TankID 10000048 (Sát thủ / AssassinActions).
type AssassinBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	isolatedActive bool
	stealthEndMS   int64
	stealthWarnMS  int64
	ambushEndMS    int64

	spaceCount        int
	spaceNextChargeMS int64
	spaceChargeCDMS   int64
	recastEndMS       int64

	dash      *asnDashState
	stabStack map[uint32]int
	stabExp   map[uint32]int64

	rReady     bool
	rCastAtMS  int64
	rDestX     int16
	rDestY     int16
	rMarks     map[uint32]*asnRMarkState
}

func init() {
	RegisterTankBehavior(10000048, func() ActorBehavior {
		return &AssassinBehavior{}
	})
}

func asnScaleCD(baseMS int64, cdrPct float64) int64 {
	if cdrPct <= 0 {
		return baseMS
	}
	if cdrPct > 0.40 {
		cdrPct = 0.40
	}
	scaled := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if scaled < 500 {
		return 500
	}
	return scaled
}

func (a *AssassinBehavior) ensureMapsLocked() {
	if a.rMarks == nil {
		a.rMarks = make(map[uint32]*asnRMarkState)
	}
	if a.stabStack == nil {
		a.stabStack = make(map[uint32]int)
	}
	if a.stabExp == nil {
		a.stabExp = make(map[uint32]int64)
	}
}

func (a *AssassinBehavior) IsMoveLocked(nowMS int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.rReady || a.dash != nil
}

func (a *AssassinBehavior) isIsolated(ctx *ActorContext) bool {
	for _, act := range ctx.Actors {
		if act.ID != ctx.ActorID && act.Alive && act.Camp == ctx.Camp {
			if math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY)) <= 300 {
				return false
			}
		}
	}
	return true
}

func (a *AssassinBehavior) isolatedMult(ctx *ActorContext) float64 {
	if a.isIsolated(ctx) {
		return 1.25
	}
	return 1.0
}

func (a *AssassinBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.spawnBuffSent = false
	a.castEpoch++
	a.isolatedActive = false
	a.stealthEndMS = 0
	a.stealthWarnMS = 0
	a.ambushEndMS = 0
	a.spaceCount = 3
	a.spaceNextChargeMS = 0
	a.spaceChargeCDMS = asnScaleCD(6000, ctx.CDRPct)
	a.recastEndMS = 0
	a.dash = nil
	a.stabStack = make(map[uint32]int)
	a.stabExp = make(map[uint32]int64)
	a.rReady = false
	a.rCastAtMS = 0
	a.rMarks = make(map[uint32]*asnRMarkState)
}

func (a *AssassinBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	a.OnSpawn(ctx)
	a.mu.Lock()
	a.spawnBuffSent = true
	a.mu.Unlock()

	var buffs []BuffEvent
	for _, bid := range asnPassiveBuffs {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1})
	}
	return ActionResult{
		Buffs: buffs,
		Cooldowns: []CooldownEvent{{
			SlotNo:       2,
			SkillID:      asnSkillSpace1,
			CooldownMS:   0,
			HasCount:     true,
			Count:        3,
			NextChargeMS: 0,
		}},
	}
}

func (a *AssassinBehavior) revealLocked(actorID uint32, now int64) (buffs []BuffEvent, dr float64, drMS int64) {
	if a.stealthEndMS <= now {
		return nil, 0, 0
	}
	a.stealthEndMS = 0
	a.stealthWarnMS = 0
	a.ambushEndMS = now + 3000
	for _, bid := range asnStealthBuffs {
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true})
	}
	for _, bid := range asnAmbushBuffs {
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3000})
	}
	return buffs, 0.25, 3000
}

func (a *AssassinBehavior) findStabTarget(ctx *ActorContext, cursorX, cursorY int16) (uint32, int16, int16) {
	if len(ctx.Actors) == 0 {
		tx, ty := Aimed(ctx.PosX, ctx.PosY, cursorX, cursorY, 300, false)
		return 0, tx, ty
	}
	var bestID uint32
	var bestX, bestY int16
	bestNearCursor := false
	bestCursorDist := 1e9
	bestDist := 1e9
	bestHPPct := 2.0

	for _, act := range ctx.Actors {
		if !act.Alive || act.Camp == ctx.Camp || act.Untargetable {
			continue
		}
		dist := math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY))
		if dist <= 0 || dist > 300 {
			continue
		}
		cDist := math.Hypot(float64(act.X-cursorX), float64(act.Y-cursorY))
		hpPct := 1.0
		if act.MaxHP > 0 {
			hpPct = float64(act.HP) / float64(act.MaxHP)
		}
		if cDist <= 72 {
			if !bestNearCursor || cDist < bestCursorDist || (cDist == bestCursorDist && dist < bestDist) {
				bestNearCursor = true
				bestCursorDist = cDist
				bestDist = dist
				bestID = act.ID
				bestX, bestY = act.X, act.Y
			}
		} else if !bestNearCursor {
			if bestID == 0 || hpPct < bestHPPct || (hpPct == bestHPPct && dist < bestDist) {
				bestHPPct = hpPct
				bestDist = dist
				bestID = act.ID
				bestX, bestY = act.X, act.Y
			}
		}
	}
	return bestID, bestX, bestY
}

func (a *AssassinBehavior) procRMarkLocked(ctx *ActorContext, targetID uint32, now int64) (ActionResult, bool) {
	a.ensureMapsLocked()
	mark, ok := a.rMarks[targetID]
	if !ok || now >= mark.endAtMS {
		return ActionResult{}, false
	}
	var res ActionResult
	if mark.firstProc {
		mark.firstProc = false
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
		res.HealSelfMaxPct = (1.5 * atk) / hp
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffRHealFX, InstID: asnBuffRHealFX, Stacks: 1, DurationMS: 500},
			BuffEvent{TargetID: targetID, TemplateID: asnBuffRStun, InstID: asnBuffRStun, Stacks: 1, DurationMS: 1000},
		)
	}
	return res, true
}

func (a *AssassinBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureMapsLocked()

	if a.rReady || a.dash != nil {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	isoMult := a.isolatedMult(ctx)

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
				Template:          asnBasicNormal,
				StartX:            ctx.PosX,
				StartY:            ctx.PosY,
				DestX:             tx,
				DestY:             ty,
				Speed:             583,
				DamageMult:        1.0 * isoMult,
				School:            "physical",
				Basic:             true,
				ForceCrit:         crit,
				CritMultiplier:    critMult,
				MarkBuff:          asnBuffRMark,
				MarkRequireCaster: true,
				MarkBonusMult:     1.25,
			}},
		}

	case 1:
		if a.stealthEndMS > now {
			return ActionResult{}
		}
		a.stealthEndMS = now + 12000
		a.stealthWarnMS = now + 1000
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
	a.spaceChargeCDMS = asnScaleCD(6000, ctx.CDRPct)
	if a.spaceNextChargeMS == 0 {
		a.spaceNextChargeMS = now + a.spaceChargeCDMS
	}
	a.recastEndMS = now + 3000

	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 240, true)
	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
	dist := math.Hypot(float64(dx-ctx.PosX), float64(dy-ctx.PosY))
	durMS := int64(math.Round(dist * 1000.0 / 720.0))
	if durMS < 20 {
		durMS = 20
	}
	a.dash = &asnDashState{
		kind:    "roll",
		startX:  ctx.PosX,
		startY:  ctx.PosY,
		destX:   dx,
		destY:   dy,
		startAt: now,
		endAt:   now + durMS,
	}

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
	buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: uint32(durMS)})

	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo:       2,
			SkillID:      asnSkillSpace1,
			CooldownMS:   1000,
			HasCount:     true,
			Count:        int8(a.spaceCount),
			NextChargeMS: uint64(a.spaceNextChargeMS),
		}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             2,
			SkillID:            asnSkillSpace2,
			KeepServerCooldown: true,
		}},
		Moves: []MoveEvent{{DestX: dx, DestY: dy, Speed: 720, MoveType: 4}},
		Buffs: buffs,
	}
}

func (a *AssassinBehavior) useSpaceRecastLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	tid, tx, ty := a.findStabTarget(ctx, destX, destY)
	if len(ctx.Actors) > 0 && tid == 0 {
		return ActionResult{}
	}
	a.recastEndMS = 0
	revBuffs, dr, drMS := a.revealLocked(ctx.ActorID, now)
	crit := now < a.ambushEndMS

	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
	dist := math.Hypot(float64(dx-ctx.PosX), float64(dy-ctx.PosY))
	durMS := int64(math.Round(dist * 1000.0 / 720.0))
	if durMS < 20 {
		durMS = 20
	}
	a.dash = &asnDashState{
		kind:     "track",
		targetID: tid,
		startX:   ctx.PosX,
		startY:   ctx.PosY,
		destX:    dx,
		destY:    dy,
		aimX:     tx,
		aimY:     ty,
		startAt:  now,
		endAt:    now + durMS,
		critical: crit,
		hits:     make(map[uint32]bool),
	}

	buffs := append(revBuffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffRecast, InstID: asnBuffRecast, Remove: true},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: 322307, InstID: 322307, Remove: true},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: 322312, InstID: 322312, Stacks: 1, DurationMS: uint32(durMS)},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: uint32(durMS) + 400},
	)
	return ActionResult{
		BypassCooldown:  true,
		BypassMPCost:    true,
		DamageReducePct: dr,
		DamageReduceMS:  drMS,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           2,
			SkillID:          asnSkillSpace1,
			PreserveCooldown: true,
			HasCount:         true,
			Count:            int8(a.spaceCount),
			NextChargeMS:     uint64(a.spaceNextChargeMS),
		}},
		Buffs: buffs,
		Skills: []SkillEvent{{
			Template: asnSkillSpace2, TargetID: tid, StartX: ctx.PosX, StartY: ctx.PosY, DestX: dx, DestY: dy,
		}},
		Moves: []MoveEvent{{DestX: dx, DestY: dy, Speed: 720, MoveType: 3}},
	}
}

func (a *AssassinBehavior) useSkillRLocked(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	revBuffs, dr, drMS := a.revealLocked(ctx.ActorID, now)
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
	a.rReady = true
	a.rCastAtMS = now + 100
	a.rDestX = tx
	a.rDestY = ty

	return ActionResult{
		BypassMPCost:    true,
		Cooldowns:       []CooldownEvent{{SlotNo: 10, SkillID: asnSkillR, CooldownMS: 8000}},
		DamageReducePct: dr,
		DamageReduceMS:  drMS,
		Buffs:           revBuffs,
		Moves: []MoveEvent{{
			DestX: ctx.PosX, DestY: ctx.PosY, MoveType: 5,
		}},
		Skills: []SkillEvent{{
			Template: asnSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty, Ready: 1,
		}},
	}
}

func (a *AssassinBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureMapsLocked()

	now := time.Now().UnixMilli()
	switch template {
	case asnBasicNormal:
		if ctx.AttackerDead {
			return ActionResult{}
		}
		res, _ := a.procRMarkLocked(ctx, targetID, now)
		return res

	case asnSkillR:
		if ctx.AttackerDead {
			return ActionResult{}
		}
		a.rMarks[targetID] = &asnRMarkState{
			endAtMS:   now + 3000,
			firstProc: true,
			isoMult:   a.isolatedMult(ctx),
		}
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

	var res ActionResult
	if a.rReady && (ctx.Killed || ctx.Controlled) {
		a.rReady = false
		a.rCastAtMS = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: asnSkillR})
	}
	if a.dash != nil && (ctx.Killed || ctx.Controlled) {
		a.dash = nil
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 322311, InstID: 322311, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 322312, InstID: 322312, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 322341, InstID: 322341, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 50353, InstID: 50353, Remove: true},
		)
	}
	return res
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

func (a *AssassinBehavior) endDashLocked(ctx *ActorContext) ActionResult {
	a.dash = nil
	return ActionResult{
		Moves: []MoveEvent{{
			DestX: ctx.PosX, DestY: ctx.PosY, MoveType: 5,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 322311, InstID: 322311, Remove: true},
			{TargetID: ctx.ActorID, TemplateID: 322312, InstID: 322312, Remove: true},
			{TargetID: ctx.ActorID, TemplateID: 322341, InstID: 322341, Remove: true},
			{TargetID: ctx.ActorID, TemplateID: 50353, InstID: 50353, Remove: true},
		},
	}
}

func (a *AssassinBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureMapsLocked()

	var res ActionResult
	if !a.spawnBuffSent {
		a.spawnBuffSent = true
		for _, bid := range asnPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1})
		}
	}

	// 1. Isolated passive buff (322101)
	iso := !ctx.AttackerDead && a.isIsolated(ctx)
	if iso && !a.isolatedActive {
		a.isolatedActive = true
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffIsolated, InstID: asnBuffIsolated, Stacks: 1})
	} else if !iso && a.isolatedActive {
		a.isolatedActive = false
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffIsolated, InstID: asnBuffIsolated, Remove: true})
	}

	// 2. Stealth expiry -> grant Ambush buffs & warn enemies within 600px every 1s
	if a.stealthEndMS > 0 {
		if nowMs >= a.stealthEndMS {
			a.stealthEndMS = 0
			a.stealthWarnMS = 0
			if !ctx.AttackerDead {
				a.ambushEndMS = nowMs + 3000
				for _, bid := range asnAmbushBuffs {
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3000})
				}
				res.DamageReducePct = 0.25
				res.DamageReduceMS = 3000
			}
		} else if a.stealthWarnMS > 0 && nowMs >= a.stealthWarnMS {
			a.stealthWarnMS += 1000
			for _, act := range ctx.Actors {
				if act.Alive && act.Camp != ctx.Camp && math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY)) <= 600 {
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: act.ID, TemplateID: asnBuffWarn, InstID: asnBuffWarn, Stacks: 1, DurationMS: 1000})
				}
			}
		}
	}

	// 3. Space charge recharge (6000ms * CDR)
	if a.spaceNextChargeMS > 0 && nowMs >= a.spaceNextChargeMS {
		cd := a.spaceChargeCDMS
		if cd <= 0 {
			cd = asnScaleCD(6000, ctx.CDRPct)
		}
		for a.spaceCount < 3 && nowMs >= a.spaceNextChargeMS {
			a.spaceCount++
			a.spaceNextChargeMS += cd
		}
		if a.spaceCount >= 3 {
			a.spaceCount = 3
			a.spaceNextChargeMS = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       2,
			SkillID:      asnSkillSpace1,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(a.spaceCount),
			NextChargeMS: uint64(a.spaceNextChargeMS),
		})
	}

	if a.recastEndMS > 0 && nowMs >= a.recastEndMS {
		a.recastEndMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           2,
			SkillID:          asnSkillSpace1,
			PreserveCooldown: true,
			HasCount:         true,
			Count:            int8(a.spaceCount),
			NextChargeMS:     uint64(a.spaceNextChargeMS),
		})
	}

	// 4. R windup (100ms) -> shoot ThroughWalls piercing bolt
	if a.rReady {
		if ctx.Controlled || ctx.AttackerDead {
			a.rReady = false
			a.rCastAtMS = 0
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: asnSkillR})
		} else if nowMs >= a.rCastAtMS {
			a.rReady = false
			a.rCastAtMS = 0
			res.Fires = append(res.Fires, FireEvent{
				Template:     asnSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        a.rDestX,
				DestY:        a.rDestY,
				Speed:        960,
				DamageMult:   1.25 * a.isolatedMult(ctx),
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
			})
		}
	}

	// 5. R mark expiry (3s) -> 20% missing HP true damage (* isolatedMult) + 322412
	for tid, mark := range a.rMarks {
		if nowMs >= mark.endAtMS {
			delete(a.rMarks, tid)
			alive := true
			tx, ty := ctx.PosX, ctx.PosY
			if len(ctx.Actors) > 0 {
				alive = false
				for _, act := range ctx.Actors {
					if act.ID == tid {
						alive = act.Alive
						tx, ty = act.X, act.Y
						break
					}
				}
			}
			if alive {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: tid, TemplateID: asnBuffRBlastFX, InstID: asnBuffRBlastFX, Stacks: 1, DurationMS: 500,
				})
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:               "circle",
					Template:            asnSkillR,
					TargetID:            tid,
					StartX:              tx,
					StartY:              ty,
					DestX:               tx,
					DestY:               ty,
					Radius:              144,
					ExactCenter:         true,
					School:              "true",
					NoDamage:            true,
					ExtraTrueMissingPct: 0.20 * mark.isoMult,
				})
			}
		}
	}

	// 6. Active Space dash / pierce step
	if a.dash != nil {
		if ctx.Controlled || ctx.AttackerDead {
			endRes := a.endDashLocked(ctx)
			res.Moves = append(res.Moves, endRes.Moves...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
			return res
		}
		d := a.dash
		if d.kind != "roll" {
			touched := false
			isoMult := a.isolatedMult(ctx)
			for _, act := range ctx.Actors {
				if !act.Alive || act.Camp == ctx.Camp || d.hits[act.ID] {
					continue
				}
				if math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY)) <= 72 {
					d.hits[act.ID] = true
					if act.ID == d.targetID {
						touched = true
					}
					amp := 0.0
					if _, hasR := a.rMarks[act.ID]; hasR && nowMs < a.rMarks[act.ID].endAtMS {
						amp += 0.25
					}
					st := 0
					if exp, ok := a.stabExp[act.ID]; ok && nowMs < exp {
						st = a.stabStack[act.ID]
					}
					amp += 0.25 * float64(st)
					if st < 2 {
						a.stabStack[act.ID] = st + 1
					}
					a.stabExp[act.ID] = nowMs + 3000

					critMult := 0.0
					if d.critical {
						critMult = 1.5
					}
					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:          "circle",
						Template:       asnSkillSpace2,
						TargetID:       act.ID,
						StartX:         act.X,
						StartY:         act.Y,
						DestX:          act.X,
						DestY:          act.Y,
						Radius:         144,
						ExactCenter:    true,
						School:         "physical",
						Basic:          true,
						DamageMult:     1.8 * (1.0 + amp) * isoMult,
						ForceCrit:      d.critical,
						CritMultiplier: critMult,
					})
					procRes, _ := a.procRMarkLocked(ctx, act.ID, nowMs)
					if procRes.HealSelfMaxPct > 0 {
						res.HealSelfMaxPct += procRes.HealSelfMaxPct
						res.Buffs = append(res.Buffs, procRes.Buffs...)
					}
					res.Buffs = append(res.Buffs,
						BuffEvent{TargetID: act.ID, TemplateID: asnBuffStabAmp, InstID: asnBuffStabAmp, Stacks: 0, DurationMS: 3000},
						BuffEvent{TargetID: act.ID, TemplateID: asnBuffStabFX, InstID: asnBuffStabFX, Stacks: 1, DurationMS: 500},
					)
					res.Skills = append(res.Skills, SkillEvent{
						Template: asnSkillStabFX, TargetID: act.ID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: act.X, DestY: act.Y,
					})
				}
			}

			if d.kind == "track" && (touched || nowMs >= d.endAt) && !d.pierceDone {
				d.kind = "pierce"
				d.pierceDone = true
				px, py := Aimed(ctx.PosX, ctx.PosY, d.aimX, d.aimY, 240, true)
				if ctx.PosX == d.aimX && ctx.PosY == d.aimY {
					px, py = Aimed(d.startX, d.startY, d.aimX, d.aimY, 240, true)
				}
				pDestX, pDestY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, px, py, ctx.Bounds)
				pDist := math.Hypot(float64(pDestX-ctx.PosX), float64(pDestY-ctx.PosY))
				pDur := int64(math.Round(pDist * 1000.0 / 720.0))
				if pDur < 20 {
					pDur = 20
				}
				d.endAt = nowMs + pDur
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: ctx.ActorID, TemplateID: 322312, InstID: 322312, Remove: true},
					BuffEvent{TargetID: ctx.ActorID, TemplateID: 322332, InstID: 322332, Stacks: 1, DurationMS: 500},
					BuffEvent{TargetID: ctx.ActorID, TemplateID: 322341, InstID: 322341, Stacks: 1, DurationMS: uint32(pDur)},
				)
				res.Moves = append(res.Moves, MoveEvent{DestX: pDestX, DestY: pDestY, Speed: 720, MoveType: 4})
				return res
			}
		}

		if nowMs >= d.endAt {
			endRes := a.endDashLocked(ctx)
			res.Moves = append(res.Moves, endRes.Moves...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
	}

	return res
}
