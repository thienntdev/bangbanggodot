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
	asnSkillSpace1  = uint32(322301) // Lộn 240px + tàng hình 0.75s
	asnBuffRecast   = uint32(322302) // Mở Recast Space2 / Đánh thường Hidden Blade (3s)
	asnSkillSpace2  = uint32(322311) // Recast đâm xuyên 1.5x (garage.json + EffectTemplate 322321)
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
var asnRollBuffs = []uint32{322302, 322303, 322304, 322305, 322306, 322311}
var asnRMarkBuffs = []uint32{322402, 322403, 322404, 322405, 322406, 322407, 322409}

type asnRMarkState struct {
	endAtMS   int64
	firstProc bool
	isoMult   float64
}

type asnDashState struct {
	kind        string // "roll", "track", "pierce"
	targetID    uint32
	targetIsNPC bool
	startX      int16
	startY      int16
	prevX       int16
	prevY       int16
	destX       int16
	destY       int16
	aimX        int16
	aimY        int16
	startAt     int64
	endAt       int64
	critical    bool
	isoMult     float64
	hits        map[uint32]bool
	pierceDone  bool
}

// AssassinBehavior implements TankID 10000048 (Sát thủ / AssassinActions).
type AssassinBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64

	isolatedActive    bool
	stealthEndMS      int64
	stealthWarnMS     int64
	ambushEndMS       int64
	spaceStealthEndMS int64

	spaceCount        int
	spaceNextChargeMS int64
	spaceChargeCDMS   int64
	recastEndMS       int64
	queuedStab        bool
	queuedAimX        int16
	queuedAimY        int16

	dash      *asnDashState
	stabStack map[uint32]int
	stabExp   map[uint32]int64

	rReady     bool
	rCastAtMS  int64
	rDestX     int16
	rDestY     int16
	rMarks     map[uint32]*asnRMarkState
}

func asnScaledDashSpeed() float64 {
	spd := float64(GetGamePace().ScaleDashSpeed(720))
	if spd <= 0 {
		return 720
	}
	return spd
}

func asnScaledDashDurMS(dist float64) int64 {
	durMS := int64(math.Round(dist * 1000.0 / asnScaledDashSpeed()))
	if durMS < 20 {
		return 20
	}
	return durMS
}

func asnDashWalls(ctx *ActorContext) []WallRect {
	if ctx == nil {
		return nil
	}
	if len(ctx.DashWalls) > 0 {
		return ctx.DashWalls
	}
	return ctx.Walls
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
	a.spaceStealthEndMS = 0
	a.spaceCount = 3
	a.spaceNextChargeMS = 0
	a.spaceChargeCDMS = asnScaleCD(6000, ctx.CDRPct)
	a.recastEndMS = 0
	a.queuedStab = false
	a.queuedAimX = 0
	a.queuedAimY = 0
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
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           2,
			SkillID:          asnSkillSpace1,
			PreserveCooldown: true,
			HasCount:         true,
			Count:            3,
		}},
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

func (a *AssassinBehavior) revealLocked(actorID uint32, now int64) []BuffEvent {
	var buffs []BuffEvent
	if a.spaceStealthEndMS > now {
		a.spaceStealthEndMS = 0
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: 322303, InstID: 322303, Remove: true})
	}
	if a.stealthEndMS <= now {
		return buffs
	}
	a.stealthEndMS = 0
	a.stealthWarnMS = 0
	a.ambushEndMS = now + 3000
	for _, bid := range asnStealthBuffs {
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Remove: true})
	}
	for _, bid := range asnAmbushBuffs {
		// Buff 322214 already grants 25% DR via BuffEffectDmgReduce; avoid setting ActionResult.DamageReducePct again (would stack to 43.75%).
		buffs = append(buffs, BuffEvent{TargetID: actorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 3000})
	}
	return buffs
}

func (a *AssassinBehavior) findStabTarget(ctx *ActorContext) (uint32, int16, int16, bool) {
	var bestID uint32
	var bestX, bestY int16
	var bestIsNPC bool
	bestDist := 1e9

	consider := func(snap ActorPosSnapshot, isNPC bool) {
		if !snap.Alive || snap.Camp == ctx.Camp || snap.Untargetable || snap.InStasis {
			return
		}
		if isNPC {
			if !snap.IsCombatTarget || snap.IsStructure {
				return
			}
		} else {
			if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(snap.ID) {
				return
			}
			if ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(snap.ID) {
				return
			}
		}
		dist := math.Hypot(float64(snap.X-ctx.PosX), float64(snap.Y-ctx.PosY))
		if dist <= 0 || dist > 300 {
			return
		}
		better := bestID == 0 || dist < bestDist-1e-6 ||
			(math.Abs(dist-bestDist) <= 1e-6 && ((!isNPC && bestIsNPC) || (isNPC == bestIsNPC && snap.ID < bestID)))
		if better {
			bestID = snap.ID
			bestX, bestY = snap.X, snap.Y
			bestIsNPC = isNPC
			bestDist = dist
		}
	}

	for _, act := range ctx.Actors {
		consider(act, false)
	}
	for _, npc := range ctx.NPCs {
		consider(npc, true)
	}
	return bestID, bestX, bestY, bestIsNPC
}

func (a *AssassinBehavior) procRMarkLocked(ctx *ActorContext, targetID uint32, isNPC bool, now int64) (ActionResult, bool) {
	a.ensureMapsLocked()
	mark, ok := a.rMarks[targetID]
	if !ok || now >= mark.endAtMS {
		return ActionResult{}, false
	}
	var res ActionResult
	if mark.firstProc {
		mark.firstProc = false
		var atk float64
		if ctx != nil {
			atk = ctx.PhysAttack
			if atk <= 0 && ctx.Config != nil {
				atk = ctx.Config.Combat.Attack
			}
		}
		if atk <= 0 {
			atk = 273.0
		}
		res.HealSelfFlat = int32(math.Round(1.5 * atk))
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffRHealFX, InstID: asnBuffRHealFX, Stacks: 1, DurationMS: 500},
			BuffEvent{TargetID: targetID, TemplateID: asnBuffRStun, InstID: asnBuffRStun, Stacks: 1, DurationMS: 1000, AllowNPCTarget: isNPC},
		)
	}
	return res, true
}

func (a *AssassinBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ensureMapsLocked()

	now := time.Now().UnixMilli()
	if a.rReady {
		return ActionResult{}
	}
	if a.dash != nil {
		if a.dash.kind == "roll" && (slotNo == 0 || slotNo == 2) && a.recastEndMS > now {
			a.queuedStab = true
			a.queuedAimX = destX
			a.queuedAimY = destY
		}
		return ActionResult{}
	}

	isSpaceRecast := (slotNo == 2 || slotNo == 0) && a.recastEndMS > now
	if ctx.SlotOnCD && !isSpaceRecast {
		return ActionResult{}
	}
	isoMult := a.isolatedMult(ctx)

	switch slotNo {
	case 0:
		if a.recastEndMS > now {
			// Buff 322302 replaces basic attack with Hidden Blade (322311) for up to 3s.
			// Never fire rapid throwing daggers while Space recast is armed.
			return a.useSpaceRecastLocked(ctx, destX, destY, now)
		}
		revBuffs := a.revealLocked(ctx.ActorID, now)
		crit := now < a.ambushEndMS
		critMult := 0.0
		if crit {
			critMult = 1.5
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 0, SkillID: asnBasicNormal, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true}},
			Buffs:        revBuffs,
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

	case 3, 10:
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
	a.spaceStealthEndMS = now + 750
	a.queuedStab = false

	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 240, true)
	dx, dy := ClipTankMotion(asnDashWalls(ctx), ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
	dist := math.Hypot(float64(dx-ctx.PosX), float64(dy-ctx.PosY))
	durMS := asnScaledDashDurMS(dist)
	a.dash = &asnDashState{
		kind:    "roll",
		startX:  ctx.PosX,
		startY:  ctx.PosY,
		prevX:   ctx.PosX,
		prevY:   ctx.PosY,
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
			dur = 750
		}
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: dur})
	}
	buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: uint32(durMS)})

	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo:        2,
			SkillID:       asnSkillSpace1,
			CooldownMS:    1000,
			ExactCooldown: true,
			ServerOnly:    true,
			HasCount:      true,
			Count:         int8(a.spaceCount),
			NextChargeMS:  uint64(a.spaceNextChargeMS),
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
	tid, tx, ty, isNPC := a.findStabTarget(ctx)
	if tid == 0 {
		return ActionResult{}
	}
	a.recastEndMS = 0
	a.queuedStab = false
	revBuffs := a.revealLocked(ctx.ActorID, now)
	crit := now < a.ambushEndMS

	dx, dy := ClipTankMotion(asnDashWalls(ctx), ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
	dist := math.Hypot(float64(dx-ctx.PosX), float64(dy-ctx.PosY))
	durMS := asnScaledDashDurMS(dist)
	a.dash = &asnDashState{
		kind:        "track",
		targetID:    tid,
		targetIsNPC: isNPC,
		startX:      ctx.PosX,
		startY:      ctx.PosY,
		prevX:       ctx.PosX,
		prevY:       ctx.PosY,
		destX:       dx,
		destY:       dy,
		aimX:        tx,
		aimY:        ty,
		startAt:     now,
		endAt:       now + durMS,
		critical:    crit,
		isoMult:     a.isolatedMult(ctx),
		hits:        make(map[uint32]bool),
	}

	buffs := append(revBuffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffRecast, InstID: asnBuffRecast, Remove: true},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: 322311, InstID: 322311, Remove: true},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: 322312, InstID: 322312, Stacks: 1, DurationMS: uint32(durMS)},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: 50353, InstID: 50353, Stacks: 1, DurationMS: uint32(durMS) + 400},
	)
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Cooldowns: []CooldownEvent{{
			SlotNo:        0,
			SkillID:       asnBasicNormal,
			CooldownMS:    BasicFireCooldownMS(ctx),
			ExactCooldown: true,
		}},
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
	revBuffs := a.revealLocked(ctx.ActorID, now)
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
	a.rReady = true
	a.rCastAtMS = now + 100
	a.rDestX = tx
	a.rDestY = ty

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: asnSkillR, CooldownMS: 8000}},
		Buffs:        revBuffs,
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
		res, _ := a.procRMarkLocked(ctx, targetID, false, now)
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

func (a *AssassinBehavior) interruptLocked(ctx *ActorContext, interruptDash, interruptR, cancelRecast bool) ActionResult {
	var res ActionResult
	if interruptR && a.rReady {
		a.rReady = false
		a.rCastAtMS = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: asnSkillR})
	}
	if interruptDash {
		a.queuedStab = false
		if a.dash != nil {
			endRes := a.endDashLocked(ctx)
			res.Moves = append(res.Moves, endRes.Moves...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
	}
	if cancelRecast && a.recastEndMS > 0 {
		a.recastEndMS = 0
		a.spaceStealthEndMS = 0
		a.queuedStab = false
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: asnBuffRecast, InstID: asnBuffRecast, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 322303, InstID: 322303, Remove: true},
		)
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           2,
			SkillID:          asnSkillSpace1,
			PreserveCooldown: true,
			HasCount:         true,
			Count:            int8(a.spaceCount),
			NextChargeMS:     uint64(a.spaceNextChargeMS),
		})
	}
	return res
}

// OnControl interrupts Space roll/dash immediately on harmful CC (and cancels R windup for non-root CC).
func (a *AssassinBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID) {
		return ActionResult{}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	tpl, ok := GetBuffTemplate(templateID)
	interruptR := !ok || tpl.EffectType != BuffEffectRoot
	return a.interruptLocked(ctx, true, interruptR, false)
}

func (a *AssassinBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx == nil || (!ctx.Killed && !ctx.Controlled && !ctx.Stunned) {
		return ActionResult{}
	}
	return a.interruptLocked(ctx, true, true, ctx.Killed)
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

	// 3. Space recast expiry -> revert slot 2 before charge cooldown emit so 1572 never overwrites active 322311
	if a.recastEndMS > 0 && nowMs >= a.recastEndMS {
		a.recastEndMS = 0
		a.queuedStab = false
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           2,
			SkillID:          asnSkillSpace1,
			PreserveCooldown: true,
			HasCount:         true,
			Count:            int8(a.spaceCount),
			NextChargeMS:     uint64(a.spaceNextChargeMS),
		})
	}

	// 4. Space charge recharge (6000ms * CDR)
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
		if a.recastEndMS <= nowMs {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       2,
				SkillID:      asnSkillSpace1,
				CooldownMS:   0,
				HasCount:     true,
				Count:        int8(a.spaceCount),
				NextChargeMS: uint64(a.spaceNextChargeMS),
			})
		}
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
		dashRes := a.stepDashLocked(ctx, nowMs)
		res.AreaHits = append(res.AreaHits, dashRes.AreaHits...)
		res.Skills = append(res.Skills, dashRes.Skills...)
		res.Moves = append(res.Moves, dashRes.Moves...)
		res.Cooldowns = append(res.Cooldowns, dashRes.Cooldowns...)
		res.SlotSwaps = append(res.SlotSwaps, dashRes.SlotSwaps...)
		res.Buffs = append(res.Buffs, dashRes.Buffs...)
		res.HealSelfFlat += dashRes.HealSelfFlat
		if dashRes.DamageReducePct > res.DamageReducePct {
			res.DamageReducePct = dashRes.DamageReducePct
			res.DamageReduceMS = dashRes.DamageReduceMS
		}
	}

	return res
}

func (a *AssassinBehavior) appendStabHitLocked(ctx *ActorContext, d *asnDashState, targetID uint32, tx, ty int16, isNPC bool, nowMs int64, res *ActionResult) {
	amp := 0.0
	if mark, hasR := a.rMarks[targetID]; hasR && nowMs < mark.endAtMS {
		amp += 0.25
	}
	st := 0
	if exp, ok := a.stabExp[targetID]; ok && nowMs < exp {
		st = a.stabStack[targetID]
	}
	amp += 0.25 * float64(st)
	if st < 2 {
		a.stabStack[targetID] = st + 1
	}
	a.stabExp[targetID] = nowMs + 3000

	isoMult := a.isolatedMult(ctx)
	critMult := 0.0
	if d.critical {
		critMult = 1.5
	}
	res.AreaHits = append(res.AreaHits, AreaHitEvent{
		Shape:          "circle",
		Template:       asnSkillSpace2,
		TargetID:       targetID,
		StartX:         tx,
		StartY:         ty,
		DestX:          tx,
		DestY:          ty,
		Radius:         144,
		ExactCenter:    true,
		School:         "physical",
		Basic:          true,
		DamageMult:     1.5 * (1.0 + amp) * isoMult,
		ForceCrit:      d.critical,
		CritMultiplier: critMult,
	})
	if procRes, ok := a.procRMarkLocked(ctx, targetID, isNPC, nowMs); ok && procRes.HealSelfFlat > 0 {
		res.HealSelfFlat += procRes.HealSelfFlat
		res.Buffs = append(res.Buffs, procRes.Buffs...)
	}
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: targetID, TemplateID: asnBuffStabAmp, InstID: asnBuffStabAmp, Stacks: 0, DurationMS: 3000, AllowNPCTarget: isNPC},
		BuffEvent{TargetID: targetID, TemplateID: asnBuffStabFX, InstID: asnBuffStabFX, Stacks: 1, DurationMS: 500, AllowNPCTarget: isNPC},
	)
	res.Skills = append(res.Skills, SkillEvent{
		Template: asnSkillStabFX, TargetID: targetID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty,
	})
}

func (a *AssassinBehavior) stepDashLocked(ctx *ActorContext, nowMs int64) ActionResult {
	var res ActionResult
	if ctx.Controlled || ctx.Stunned || ctx.AttackerDead {
		a.queuedStab = false
		return a.endDashLocked(ctx)
	}
	d := a.dash
	if d.kind == "roll" {
		if nowMs >= d.endAt {
			endRes := a.endDashLocked(ctx)
			if a.queuedStab && a.recastEndMS > nowMs {
				a.queuedStab = false
				stabRes := a.useSpaceRecastLocked(ctx, a.queuedAimX, a.queuedAimY, nowMs)
				if stabRes.HasEffects() {
					return stabRes
				}
			}
			a.queuedStab = false
			return endRes
		}
		return res
	}

	var liveTX, liveTY int16
	var targetAlive bool
	findLiveTarget := func(snaps []ActorPosSnapshot) {
		for _, s := range snaps {
			if s.ID == d.targetID && s.Alive && !s.InStasis {
				liveTX, liveTY = s.X, s.Y
				targetAlive = true
				return
			}
		}
	}
	if d.targetIsNPC {
		findLiveTarget(ctx.NPCs)
	} else {
		findLiveTarget(ctx.Actors)
	}
	if targetAlive && !d.targetIsNPC && (ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(d.targetID)) {
		targetAlive = false
	}
	if targetAlive && d.kind == "track" {
		d.aimX, d.aimY = liveTX, liveTY
	}

	touched := false
	sweepTargets := func(snaps []ActorPosSnapshot, isNPC bool) {
		for _, snap := range snaps {
			if !snap.Alive || snap.Camp == ctx.Camp || snap.Untargetable || snap.InStasis || d.hits[snap.ID] {
				continue
			}
			if isNPC {
				if !snap.IsCombatTarget || snap.IsStructure {
					continue
				}
			} else {
				if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(snap.ID) {
					continue
				}
				if ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(snap.ID) {
					continue
				}
			}
			if hit, _ := SegmentCircleContact(float64(d.prevX), float64(d.prevY), float64(ctx.PosX), float64(ctx.PosY), float64(snap.X), float64(snap.Y), 72); hit {
				d.hits[snap.ID] = true
				if snap.ID == d.targetID {
					touched = true
				}
				a.appendStabHitLocked(ctx, d, snap.ID, snap.X, snap.Y, isNPC, nowMs, &res)
			}
		}
	}
	sweepTargets(ctx.Actors, false)
	sweepTargets(ctx.NPCs, true)
	d.prevX, d.prevY = ctx.PosX, ctx.PosY

	if d.kind == "track" {
		if (touched || nowMs >= d.endAt || !targetAlive) && !d.pierceDone {
			d.kind = "pierce"
			d.pierceDone = true
			dirX := float64(d.aimX - d.startX)
			dirY := float64(d.aimY - d.startY)
			if dirX == 0 && dirY == 0 {
				dirX = float64(ctx.PosX - d.startX)
				dirY = float64(ctx.PosY - d.startY)
			}
			px, py := ctx.PosX, ctx.PosY
			if dirLen := math.Hypot(dirX, dirY); dirLen > 0 {
				px = ctx.PosX + int16(math.Round(dirX/dirLen*240.0))
				py = ctx.PosY + int16(math.Round(dirY/dirLen*240.0))
			}
			pDestX, pDestY := ClipTankMotion(asnDashWalls(ctx), ctx.PosX, ctx.PosY, px, py, ctx.Bounds)
			pDist := math.Hypot(float64(pDestX-ctx.PosX), float64(pDestY-ctx.PosY))
			pDur := asnScaledDashDurMS(pDist)
			d.destX, d.destY = pDestX, pDestY
			d.endAt = nowMs + pDur
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: 322312, InstID: 322312, Remove: true},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: 322332, InstID: 322332, Stacks: 1, DurationMS: 500},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: 322341, InstID: 322341, Stacks: 1, DurationMS: uint32(pDur)},
			)
			res.Moves = append(res.Moves, MoveEvent{DestX: pDestX, DestY: pDestY, Speed: 720, MoveType: 4})
			return res
		}
		if targetAlive {
			cx, cy := ClipTankMotion(asnDashWalls(ctx), ctx.PosX, ctx.PosY, liveTX, liveTY, ctx.Bounds)
			if cx != d.destX || cy != d.destY {
				remDist := math.Hypot(float64(cx-ctx.PosX), float64(cy-ctx.PosY))
				remDur := asnScaledDashDurMS(remDist)
				if capDur := (d.startAt + 1250) - nowMs; remDur > capDur && capDur >= 20 {
					remDur = capDur
				}
				d.destX, d.destY = cx, cy
				d.endAt = nowMs + remDur
				res.Moves = append(res.Moves, MoveEvent{DestX: cx, DestY: cy, Speed: 720, MoveType: 3})
			}
		}
	} else if nowMs >= d.endAt {
		endRes := a.endDashLocked(ctx)
		res.Moves = append(res.Moves, endRes.Moves...)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
	}
	return res
}
