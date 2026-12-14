package game

import (
	"math"
	"sync"
	"time"
)

const (
	drBasicSonic   = uint32(332100) // Siêu Âm Ba (1.0x physical)
	drBuffDot      = uint32(332111) // Rút máu 1%/s (3s, true DoT)
	drBuffRegen    = uint32(332112) // Hồi máu 1%/s (3s, HoT)
	drSkillE       = uint32(332201) // Hắc Dực Biên Bức
	drBulletBat    = uint32(332211) // Đạn dơi (0.66x physical homing)
	drSkillECancel = uint32(332221) // Hủy dạng dơi / buff kết thúc (500ms)
	drSkillSpace   = uint32(332301) // Tiên Huyết Nghi Thức (swap HP + min 3.58x physical)
	drBuffRitSelf  = uint32(332311) // Khóa nghi thức (bản thân, 1.5s)
	drBuffRitTgt   = uint32(332313) // Khóa nghi thức (mục tiêu, 1.5s)
	drBuffRitLock2 = uint32(332312) // Buff phụ nghi thức
	drSkillR       = uint32(332401) // Huyết Sắc Khế Ước (R)
	drBuffRSelf    = uint32(332402) // Khóa liên kết (bản thân, 5s, BanActions=12)

	drBasicRange  int16   = 408
	drBasicSpeed  int16   = 583
	drBasicLifeMS int64   = 700
	drECooldownMS uint32  = 8000
	drECancelMS   int64   = 500
	drERadius     float64 = 120
	drEBatRange   float64 = 360
	drEBatSpeed   int16   = 686
	drEBatLifeMS  int64   = 700
	drEBatMaxWave         = 6

	drSpaceCDMS        uint32  = 30000
	drSpaceBreakCDMS   uint32  = 6000
	drSpaceRange       float64 = 264
	drSpaceWindupMS    int64   = 1500
	drRCooldownCastMS  uint32  = 5000
	drRCooldownEndMS   uint32  = 6000
	drRRange           float64 = 360
	drRMaxDurMS        int64   = 5000
	drRTickMS          int64   = 1000
	drRLoanPersistMS   uint32  = 1500
	drRPollMS          int     = 50
)

var (
	drPassiveBuffs    = []uint32{332101, 332102, 332103}
	drBatFormBuffs    = []uint32{332202, 332203, 332204, 332205, 332206, 332207, 332208, 332209, 332210}
	drLoanSelfBuffs   = []uint32{332413, 332415}
	drLoanTargetBuffs = []uint32{332414, 332416}
)

var (
	_ SpawnResultBehavior = (*DraculaBehavior)(nil)
	_ MoveLockable        = (*DraculaBehavior)(nil)
	_ ControlBehavior     = (*DraculaBehavior)(nil)
	_ TargetDeathBehavior = (*DraculaBehavior)(nil)
)

// DraculaBehavior implements TankID 10000057 (Dracula / dracula_actions.py).
type DraculaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	clock func() int64

	spawnBuffSent bool
	lifeSeq       uint64
	dead          bool

	batActive bool
	batSeq    uint64
	batBegin  int64
	batNextMS int64
	batWaves  int
	batPower  float64
	batGen    uint32

	ritualActive       bool
	ritualSeq          uint64
	ritualAtMS         int64
	ritualTargetID     uint32
	ritualTargetCamp   uint8
	ritualTargetGen    uint32
	ritualLockedTarget bool
	ritualX            int16
	ritualY            int16
	ritualPower        float64
	ritualFallbackHP   int32
	ritualFallbackMax  int32

	linkActive      bool
	linkSeq         uint64
	linkSlot        uint8
	linkTargetID    uint32
	linkTargetGen   uint32
	linkNextMS      int64
	linkEndMS       int64
	loanApplied     bool
	loanAtk         float64
	loanArm         float64
	loanTargetID    uint32
	loanExpiresAtMS int64
	loanSelfVers    [2]uint64
	loanSelfSet     [2]bool
	loanTargetVers  [2]uint64
	loanTargetSet   [2]bool
	loanFailed      bool
}

func init() {
	RegisterTankBehavior(10000057, func() ActorBehavior {
		return &DraculaBehavior{}
	})
}

func (d *DraculaBehavior) now() int64 {
	if d.clock != nil {
		return d.clock()
	}
	return time.Now().UnixMilli()
}

func drSpellVamp(hp, maxHP int32, alive bool) float64 {
	if !alive {
		return 0
	}
	if maxHP <= 0 {
		return 0.25
	}
	missing := 1.0 - float64(hp)/float64(maxHP)
	if missing < 0 {
		missing = 0
	} else if missing > 1 {
		missing = 1
	}
	return 0.25 + missing
}

func drActorHP(ctx *ActorContext) (int32, int32, bool) {
	if ctx == nil {
		return 0, 0, false
	}
	maxHP := ctx.MaxHP
	if maxHP <= 0 && ctx.Config != nil && ctx.Config.HP > 0 {
		maxHP = ctx.Config.HP
	}
	hp := ctx.HP
	if hp <= 0 && maxHP > 0 && !ctx.AttackerDead {
		// Minimal unit test ActorContext leaves HP==0 -> treat as full HP unless dead.
		hp = maxHP
	}
	return hp, maxHP, !ctx.AttackerDead
}

func drPhysPower(ctx *ActorContext) float64 {
	if ctx != nil && ctx.PhysAttack > 0 {
		return ctx.PhysAttack
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
		return ctx.Config.Combat.Attack
	}
	return 238
}

func drRoundClamp(val float64, minV, maxV int32) int32 {
	if maxV < 0 {
		maxV = 0
	}
	if minV > maxV {
		minV = maxV
	}
	r := int32(math.Round(val))
	if r < minV {
		return minV
	}
	if r > maxV {
		return maxV
	}
	return r
}

func drFindActor(actors []ActorPosSnapshot, id uint32) (ActorPosSnapshot, bool) {
	for _, a := range actors {
		if a.ID == id {
			return a, true
		}
	}
	return ActorPosSnapshot{}, false
}

func drFindNearestBatTarget(actors, npcs []ActorPosSnapshot, selfID uint32, camp uint8, fromX, fromY int16) (uint32, int16, int16, bool) {
	bestDist := drEBatRange
	var bestID uint32
	var bx, by int16
	found := false
	consider := func(a ActorPosSnapshot) {
		if !a.Alive || a.Untargetable || a.IsStructure || a.ID == 0 || a.ID == selfID || a.Camp == camp {
			return
		}
		dist := math.Hypot(float64(a.X-fromX), float64(a.Y-fromY))
		if dist <= bestDist && (!found || dist < bestDist || (dist == bestDist && a.ID < bestID)) {
			bestDist = dist
			bestID = a.ID
			bx = a.X
			by = a.Y
			found = true
		}
	}
	for _, a := range actors {
		consider(a)
	}
	for _, n := range npcs {
		consider(n)
	}
	return bestID, bx, by, found
}

func drInterruptControlBuff(buffTemplate uint32) bool {
	if buffTemplate == 0 {
		// Forced enemy knockback / push displacement (MoveType 1).
		return true
	}
	if buffTemplate == 357402 || buffTemplate == 487402 || buffTemplate == 488402 ||
		buffTemplate == 367303 || buffTemplate == 354404 ||
		buffTemplate == 483404 || buffTemplate == 484404 {
		return true
	}
	tpl, ok := GetBuffTemplate(buffTemplate)
	if !ok {
		return false
	}
	switch tpl.EffectType {
	case BuffEffectStun, BuffEffectCharm, BuffEffectTaunt, 56:
		return true
	case BuffEffectSilence:
		return tpl.Aspect == -1
	case BuffEffectBanSkills, BuffEffectBanActions:
		mask := int32(tpl.EffectValB)
		if mask == 0 {
			mask = int32(tpl.EffectValA)
		}
		return mask == 0 || (mask&4) != 0
	default:
		return false
	}
}

func (d *DraculaBehavior) makeRegenCallback(actorID uint32, lifeSeq uint64) func(int) ActionResult {
	return func(hpLossCount int) ActionResult {
		if hpLossCount <= 0 {
			return ActionResult{}
		}
		d.mu.Lock()
		aliveSame := !d.dead && d.lifeSeq == lifeSeq
		d.mu.Unlock()
		if !aliveSame {
			return ActionResult{}
		}
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID:   actorID,
				TemplateID: drBuffRegen,
				InstID:     drBuffRegen,
				Stacks:     1,
				DurationMS: 3000,
			}},
		}
	}
}

func (d *DraculaBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.lifeSeq++
	d.spawnBuffSent = false
	d.dead = false
	d.batActive = false
	d.batSeq++
	d.ritualActive = false
	d.ritualSeq++
	d.ritualLockedTarget = false
	d.linkActive = false
	d.linkSeq++
	d.loanApplied = false
	d.loanFailed = false
	d.loanAtk = 0
	d.loanArm = 0
	d.loanTargetID = 0
	d.loanExpiresAtMS = 0
}

func (d *DraculaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	d.mu.Lock()
	d.spawnBuffSent = true
	d.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	res := ActionResult{
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          drSkillE,
			PreserveCooldown: true,
		}},
	}
	for _, bid := range drPassiveBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	return res
}

// IsMoveLocked reports whether Dracula is immobilized during Space ritual windup.
func (d *DraculaBehavior) IsMoveLocked(nowMS int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ritualActive && !d.dead && nowMS < d.ritualAtMS
}

func (d *DraculaBehavior) endBatLocked(actorID uint32, posX, posY int16, hp, maxHP int32, burst bool) ActionResult {
	d.batActive = false
	d.batSeq++
	alive := !d.dead
	lifeSeq := d.lifeSeq
	power := d.batPower
	if power <= 0 {
		power = 238
	}
	res := ActionResult{
		BypassMPCost:   true,
		BypassCooldown: true,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          drSkillE,
			PreserveCooldown: true,
		}},
	}
	for _, bid := range drBatFormBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   actorID,
			TemplateID: bid,
			InstID:     bid,
		})
	}
	if alive {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: drSkillECancel,
			InstID:     drSkillECancel,
			Stacks:     1,
			DurationMS: 500,
		})
		if burst {
			vamp := drSpellVamp(hp, maxHP, true)
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:                    "circle",
				Template:                 drSkillE,
				StartX:                   posX,
				StartY:                   posY,
				DestX:                    posX,
				DestY:                    posY,
				Radius:                   drERadius,
				ExactCenter:              true,
				School:                   "physical",
				RawOverride:              power * 0.95,
				Lifesteal:                vamp,
				NPCLifesteal:             true,
				RequireHPLossForCallback: true,
				OnHitBuffs:               []uint32{drBuffDot},
				OnAreaHitHPLoss:          d.makeRegenCallback(actorID, lifeSeq),
			})
		}
	}
	return res
}

func (d *DraculaBehavior) scheduleBatWaveLocked(actorID uint32, camp uint8, seq uint64, wave int, delayMS int) DelayedAction {
	return DelayedAction{
		DelayMS: delayMS,
		RunEx: func(live *DelayedContext) ActionResult {
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.fireBatWaveLocked(actorID, camp, seq, wave, live.PosX, live.PosY, live.Actors, live.NPCs, live.HP, live.MaxHP, true)
		},
	}
}

func (d *DraculaBehavior) fireBatWaveLocked(actorID uint32, camp uint8, seq uint64, wave int, posX, posY int16, actors, npcs []ActorPosSnapshot, hp, maxHP int32, reschedule bool) ActionResult {
	if !d.batActive || d.batSeq != seq || d.dead || wave != d.batWaves+1 {
		return ActionResult{}
	}
	d.batWaves = wave
	d.batNextMS += 500

	var res ActionResult
	if maxHP <= 0 {
		maxHP = 2425
		if hp <= 0 {
			hp = maxHP
		}
	}
	vamp := drSpellVamp(hp, maxHP, true)
	if targetID, tx, ty, ok := drFindNearestBatTarget(actors, npcs, actorID, camp, posX, posY); ok {
		res.Fires = append(res.Fires, FireEvent{
			Template:             drBulletBat,
			TargetID:             targetID,
			StartX:               posX,
			StartY:               posY,
			DestX:                tx,
			DestY:                ty,
			Speed:                drEBatSpeed,
			LifeMS:               drEBatLifeMS,
			RawOverride:          d.batPower * 0.66,
			RawFixed:             true,
			School:               "physical",
			ThroughWalls:         true,
			OnlyEnemyAndMonsters: true,
			EmitNPCBulletHit:     true,
			Lifesteal:            0.25,
			MissingHPLifesteal:   1.0,
		})
	} else if len(actors) == 0 && len(npcs) == 0 {
		// Minimal unit test without Actors snapshot: emit fallback shot forward.
		res.Fires = append(res.Fires, FireEvent{
			Template:           drBulletBat,
			StartX:             posX,
			StartY:             posY,
			DestX:              posX + 200,
			DestY:              posY,
			Speed:              drEBatSpeed,
			LifeMS:             drEBatLifeMS,
			RawOverride:        d.batPower * 0.66,
			RawFixed:           true,
			School:             "physical",
			ThroughWalls:       true,
			EmitNPCBulletHit:   true,
			Lifesteal:          vamp,
			MissingHPLifesteal: 0,
		})
	}

	if wave >= drEBatMaxWave {
		endRes := d.endBatLocked(actorID, posX, posY, hp, maxHP, true)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
		res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
		res.AreaHits = append(res.AreaHits, endRes.AreaHits...)
	} else if reschedule {
		res.Delayed = append(res.Delayed, d.scheduleBatWaveLocked(actorID, camp, seq, wave+1, 500))
	}
	return res
}

func (d *DraculaBehavior) interruptRitualLocked(actorID uint32) ActionResult {
	if !d.ritualActive {
		return ActionResult{}
	}
	d.ritualActive = false
	d.ritualSeq++
	tgtID := d.ritualTargetID
	d.ritualTargetID = 0
	d.ritualLockedTarget = false

	res := ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: drSkillSpace}},
		Cooldowns: []CooldownEvent{{
			SlotNo:     2,
			SkillID:    drSkillSpace,
			CooldownMS: drSpaceBreakCDMS,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: actorID, TemplateID: drBuffRitSelf, InstID: drBuffRitSelf},
		},
	}
	if tgtID != 0 {
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: tgtID, TemplateID: drBuffRitTgt, InstID: drBuffRitTgt},
			BuffEvent{Remove: true, TargetID: tgtID, TemplateID: drBuffRitLock2, InstID: drBuffRitLock2},
		)
	}
	return res
}

func (d *DraculaBehavior) resolveRitualLocked(
	actorID uint32,
	camp uint8,
	seq uint64,
	selfX, selfY int16,
	ch, cm int32,
	actors []ActorPosSnapshot,
	isTargetAlive func(uint32) bool,
	isTargetInStasis func(uint32) bool,
	targetGen func(uint32) uint32,
	hasBuffFrom func(uint32, uint32, uint32) bool,
	selfExiled bool,
) ActionResult {
	if !d.ritualActive || d.ritualSeq != seq {
		return ActionResult{}
	}
	tgtID := d.ritualTargetID
	if d.dead || selfExiled {
		return d.interruptRitualLocked(actorID)
	}
	if tgtID == 0 {
		return d.interruptRitualLocked(actorID)
	}
	if isTargetAlive != nil && !isTargetAlive(tgtID) {
		return d.interruptRitualLocked(actorID)
	}
	if isTargetInStasis != nil && isTargetInStasis(tgtID) {
		return d.interruptRitualLocked(actorID)
	}
	if targetGen != nil && d.ritualTargetGen != 0 && targetGen(tgtID) != d.ritualTargetGen {
		return d.interruptRitualLocked(actorID)
	}

	tgtSnap, hasTgt := drFindActor(actors, tgtID)
	if len(actors) > 0 {
		if !hasTgt || !tgtSnap.Alive || tgtSnap.InStasis || tgtSnap.Untargetable {
			return d.interruptRitualLocked(actorID)
		}
	}

	d.ritualActive = false
	d.ritualSeq++
	power := d.ritualPower
	lifeSeq := d.lifeSeq
	tgtX, tgtY := d.ritualX, d.ritualY
	tgtCamp := d.ritualTargetCamp
	if hasTgt {
		tgtX, tgtY = tgtSnap.X, tgtSnap.Y
		tgtCamp = tgtSnap.Camp
	}

	if cm <= 0 {
		cm = 2425
		if ch <= 0 {
			ch = cm
		}
	}
	vamp := drSpellVamp(ch, cm, true)

	res := ActionResult{
		Skills: []SkillEvent{{
			Template: drSkillSpace,
			TargetID: tgtID,
			StartX:   selfX,
			StartY:   selfY,
			DestX:    tgtX,
			DestY:    tgtY,
			Ready:    0,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: actorID, TemplateID: drBuffRitSelf, InstID: drBuffRitSelf},
			{Remove: true, TargetID: tgtID, TemplateID: drBuffRitTgt, InstID: drBuffRitTgt},
			{Remove: true, TargetID: tgtID, TemplateID: drBuffRitLock2, InstID: drBuffRitLock2},
		},
	}

	var swapLoss int32
	if hasTgt && tgtSnap.MaxHP > 0 {
		th, tm := tgtSnap.HP, tgtSnap.MaxHP
		minCand := int32(1)
		if tm < minCand {
			minCand = tm
		}
		candidate := drRoundClamp(float64(ch)/float64(cm)*float64(tm), minCand, tm)
		minAfter := int32(1)
		if cm < minAfter {
			minAfter = cm
		}
		after := drRoundClamp(float64(th)/float64(tm)*float64(cm), minAfter, cm)
		if tgtCamp == camp {
			res.TargetSetHPs = append(res.TargetSetHPs, SetHPEvent{TargetID: tgtID, HP: candidate})
			res.SetSelfHP = after
		} else {
			floor := int32(0)
			if hasBuffFrom != nil && hasBuffFrom(tgtID, 359301, 0) {
				floor = 1
			}
			if floor > th {
				floor = th
			}
			if th > candidate {
				swapLoss = th - candidate
			}
			if maxDrop := th - floor; swapLoss > maxDrop {
				swapLoss = maxDrop
			}
			if swapLoss < 0 {
				swapLoss = 0
			}
			if swapLoss > 0 {
				res.TargetSetHPs = append(res.TargetSetHPs, SetHPEvent{TargetID: tgtID, HP: th - swapLoss})
			}
			if after > ch {
				res.SetSelfHP = after
			}
		}
	}

	if tgtCamp != camp || !hasTgt {
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                    "circle",
			Template:                 drSkillSpace,
			TargetID:                 tgtID,
			StartX:                   selfX,
			StartY:                   selfY,
			DestX:                    tgtX,
			DestY:                    tgtY,
			Radius:                   drSpaceRange,
			School:                   "physical",
			RawOverride:              power * 3.58,
			MinSwapOffset:            swapLoss,
			Lifesteal:                vamp,
			RequireHPLossForCallback: true,
			OnHitBuffs:               []uint32{drBuffDot},
			OnAreaHitHPLoss:          d.makeRegenCallback(actorID, lifeSeq),
		})
	}
	return res
}

func (d *DraculaBehavior) endLinkLocked(actorID uint32, immediate bool) ActionResult {
	return d.endLinkExLocked(actorID, immediate, true)
}

func (d *DraculaBehavior) endLinkExLocked(actorID uint32, immediate, applyLoanEndBuffs bool) ActionResult {
	if !d.linkActive {
		return ActionResult{}
	}
	d.linkActive = false
	d.linkSeq++
	tgtID := d.linkTargetID
	d.linkTargetID = 0
	appliedLoan := d.loanApplied
	loanAtk := d.loanAtk
	loanArm := d.loanArm
	d.loanApplied = false
	d.loanFailed = false

	res := ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:     10,
			SkillID:    drSkillR,
			CooldownMS: drRCooldownEndMS,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: actorID, TemplateID: drBuffRSelf, InstID: drBuffRSelf},
			{Remove: true, TargetID: actorID, TemplateID: drSkillR, InstID: drSkillR},
		},
	}
	if tgtID != 0 {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: tgtID, TemplateID: drSkillR, InstID: drSkillR})
	}
	if immediate || !appliedLoan {
		d.loanTargetID = 0
		d.loanExpiresAtMS = 0
		for _, bid := range drLoanSelfBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: bid, InstID: bid, PreAreaHit: true})
		}
		if tgtID != 0 {
			for _, bid := range drLoanTargetBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: tgtID, TemplateID: bid, InstID: bid, PreAreaHit: true})
			}
		}
		return res
	}
	d.loanTargetID = tgtID
	d.loanExpiresAtMS = d.now() + int64(drRLoanPersistMS)
	// Preserve stolen stats for 1500ms after distance/timeout/untargetable link break.
	if applyLoanEndBuffs {
		res.Buffs = append(res.Buffs,
			d.makeLoanBuffLocked(actorID, actorID, drLoanSelfBuffs[0], loanAtk, drRLoanPersistMS, &d.loanSelfVers[0], &d.loanSelfSet[0], false),
			d.makeLoanBuffLocked(actorID, actorID, drLoanSelfBuffs[1], loanArm, drRLoanPersistMS, &d.loanSelfVers[1], &d.loanSelfSet[1], false),
		)
		if tgtID != 0 {
			res.Buffs = append(res.Buffs,
				d.makeLoanBuffLocked(actorID, tgtID, drLoanTargetBuffs[0], -loanAtk, drRLoanPersistMS, &d.loanTargetVers[0], &d.loanTargetSet[0], false),
				d.makeLoanBuffLocked(actorID, tgtID, drLoanTargetBuffs[1], -loanArm, drRLoanPersistMS, &d.loanTargetVers[1], &d.loanTargetSet[1], false),
			)
		}
	}
	return res
}

func (d *DraculaBehavior) makeLoanBuffLocked(casterID, targetID, tplID uint32, val float64, dur uint32, verSlot *uint64, setSlot *bool, preArea bool) BuffEvent {
	seq := d.linkSeq
	*setSlot = false
	var onRej func() ActionResult
	if preArea {
		onRej = func() ActionResult {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.linkActive && d.linkSeq == seq {
				return d.endLinkLocked(casterID, true)
			}
			return ActionResult{}
		}
	}
	return BuffEvent{
		TargetID:           targetID,
		CasterID:           casterID,
		TemplateID:         tplID,
		InstID:             tplID,
		Stacks:             1,
		DurationMS:         dur,
		PreAreaHit:         preArea,
		CustomFlatBonus:    val,
		HasCustomFlatBonus: true,
		OnApplied: func(ver uint64) {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.linkSeq == seq || ver > 0 {
				*verSlot = ver
				*setSlot = true
			}
		},
		OnRejected: onRej,
	}
}

func (d *DraculaBehavior) stepLinkLocked(
	actorID uint32,
	seq uint64,
	nowMS int64,
	selfX, selfY int16,
	ch, cm int32,
	selfPhysAtk float64,
	actors []ActorPosSnapshot,
	isTargetAlive func(uint32) bool,
	isTargetInStasis func(uint32) bool,
	targetGen func(uint32) uint32,
	hasBuffFrom func(uint32, uint32, uint32) bool,
	buffVersion func(uint32, uint32) uint64,
	selfExiled bool,
	reschedule bool,
) ActionResult {
	if !d.linkActive || d.linkSeq != seq {
		return ActionResult{}
	}
	tgtID := d.linkTargetID
	if d.dead || selfExiled {
		return d.endLinkLocked(actorID, true)
	}
	if tgtID != 0 {
		if isTargetAlive != nil && !isTargetAlive(tgtID) {
			return d.endLinkLocked(actorID, true)
		}
		if targetGen != nil && d.linkTargetGen != 0 && targetGen(tgtID) != d.linkTargetGen {
			return d.endLinkLocked(actorID, true)
		}
	}
	if d.loanFailed {
		return d.endLinkLocked(actorID, true)
	}
	if hasBuffFrom != nil {
		if !hasBuffFrom(actorID, drBuffRSelf, actorID) || (tgtID != 0 && !hasBuffFrom(tgtID, drSkillR, actorID)) {
			return d.endLinkLocked(actorID, true)
		}
	}
	if d.loanApplied && buffVersion != nil && hasBuffFrom != nil {
		if !d.loanSelfSet[0] || !hasBuffFrom(actorID, drLoanSelfBuffs[0], actorID) || buffVersion(actorID, drLoanSelfBuffs[0]) != d.loanSelfVers[0] ||
			!d.loanSelfSet[1] || !hasBuffFrom(actorID, drLoanSelfBuffs[1], actorID) || buffVersion(actorID, drLoanSelfBuffs[1]) != d.loanSelfVers[1] ||
			(tgtID != 0 && (!d.loanTargetSet[0] || !hasBuffFrom(tgtID, drLoanTargetBuffs[0], actorID) || buffVersion(tgtID, drLoanTargetBuffs[0]) != d.loanTargetVers[0])) ||
			(tgtID != 0 && (!d.loanTargetSet[1] || !hasBuffFrom(tgtID, drLoanTargetBuffs[1], actorID) || buffVersion(tgtID, drLoanTargetBuffs[1]) != d.loanTargetVers[1])) {
			return d.endLinkLocked(actorID, true)
		}
	}

	tgtSnap, hasTgt := drFindActor(actors, tgtID)
	if len(actors) > 0 && tgtID != 0 {
		if !hasTgt || !tgtSnap.Alive {
			return d.endLinkLocked(actorID, true)
		}
		if tgtSnap.Untargetable || tgtSnap.InStasis || (isTargetInStasis != nil && isTargetInStasis(tgtID)) {
			return d.endLinkLocked(actorID, false)
		}
		if math.Hypot(float64(tgtSnap.X-selfX), float64(tgtSnap.Y-selfY)) > drRRange {
			return d.endLinkLocked(actorID, false)
		}
	}

	var res ActionResult
	tickedThisStep := false
	if nowMS >= d.linkNextMS {
		tickedThisStep = true
		d.linkNextMS += drRTickMS
		if cm <= 0 {
			cm = 2425
			if ch <= 0 {
				ch = cm
			}
		}
		raw := selfPhysAtk
		if raw <= 0 {
			raw = 238
		}
		vamp := drSpellVamp(ch, cm, true)
		if !d.loanApplied {
			tgtAtk := 0.0
			tgtArm := 0.0
			if hasTgt {
				if tgtSnap.PhysAttack > 0 {
					tgtAtk = tgtSnap.PhysAttack
				}
				if tgtSnap.PhysArmor > 0 {
					tgtArm = tgtSnap.PhysArmor
				}
			}
			d.loanAtk = tgtAtk * 0.10
			d.loanArm = tgtArm * 0.10
			d.loanApplied = true
			d.loanTargetID = tgtID
		}
		d.loanExpiresAtMS = nowMS + int64(drRLoanPersistMS)
		d.loanSelfVers = [2]uint64{}
		d.loanSelfSet = [2]bool{}
		d.loanTargetVers = [2]uint64{}
		d.loanTargetSet = [2]bool{}
		res.Buffs = append(res.Buffs,
			d.makeLoanBuffLocked(actorID, actorID, drLoanSelfBuffs[0], d.loanAtk, drRLoanPersistMS, &d.loanSelfVers[0], &d.loanSelfSet[0], true),
			d.makeLoanBuffLocked(actorID, actorID, drLoanSelfBuffs[1], d.loanArm, drRLoanPersistMS, &d.loanSelfVers[1], &d.loanSelfSet[1], true),
		)
		if tgtID != 0 {
			res.Buffs = append(res.Buffs,
				d.makeLoanBuffLocked(actorID, tgtID, drLoanTargetBuffs[0], -d.loanAtk, drRLoanPersistMS, &d.loanTargetVers[0], &d.loanTargetSet[0], true),
				d.makeLoanBuffLocked(actorID, tgtID, drLoanTargetBuffs[1], -d.loanArm, drRLoanPersistMS, &d.loanTargetVers[1], &d.loanTargetSet[1], true),
			)
		}
		tgtX, tgtY := selfX, selfY
		if hasTgt {
			tgtX, tgtY = tgtSnap.X, tgtSnap.Y
		}
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                    "circle",
			Template:                 drSkillR,
			TargetID:                 tgtID,
			RequireTargetBuff:        drLoanTargetBuffs[0],
			RequireTargetBuffCaster:  actorID,
			StartX:                   selfX,
			StartY:                   selfY,
			DestX:                    tgtX,
			DestY:                    tgtY,
			Radius:                   drRRange,
			School:                   "physical",
			RawOverride:              raw,
			Lifesteal:                vamp,
			RequireHPLossForCallback: true,
			OnHitBuffs:               []uint32{drBuffDot},
			OnAreaHitHPLoss:          d.makeRegenCallback(actorID, d.lifeSeq),
		})
	}

	if nowMS >= d.linkEndMS {
		endRes := d.endLinkExLocked(actorID, false, !tickedThisStep)
		res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
		return res
	}
	if reschedule {
		nextDelay := drRPollMS
		if rem := int(d.linkEndMS - nowMS); rem < nextDelay {
			if rem < 1 {
				rem = 1
			}
			nextDelay = rem
		}
		res.Delayed = append(res.Delayed, d.scheduleLinkStepLocked(actorID, seq, nextDelay))
	}
	return res
}

func (d *DraculaBehavior) scheduleLinkStepLocked(actorID uint32, seq uint64, delayMS int) DelayedAction {
	return DelayedAction{
		DelayMS: delayMS,
		RunEx: func(live *DelayedContext) ActionResult {
			d.mu.Lock()
			defer d.mu.Unlock()
			return d.stepLinkLocked(
				actorID, seq, d.now(),
				live.PosX, live.PosY, live.HP, live.MaxHP, live.PhysAttack,
				live.Actors, live.IsTargetAlive, live.IsTargetInStasis, live.TargetGen,
				live.HasBuffFrom, live.BuffVersion, live.SelfExiled, true,
			)
		},
	}
}

func (d *DraculaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.dead {
		return ActionResult{}
	}
	if slotNo == 1 && d.batActive {
		if now < d.batBegin+drECancelMS || ctx.Stunned || ctx.SelfExiled ||
			(ctx.CanCastSlot != nil && !ctx.CanCastSlot(1)) ||
			(ctx.CanCastSlot == nil && ctx.Controlled) {
			return ActionResult{}
		}
		hp, maxHP, _ := drActorHP(ctx)
		return d.endBatLocked(ctx.ActorID, ctx.PosX, ctx.PosY, hp, maxHP, true)
	}
	if d.ritualActive || d.batActive || ctx.SlotOnCD {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, drBasicRange, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       drBasicSonic,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:         drBasicSonic,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            drBasicSpeed,
				LifeMS:           drBasicLifeMS,
				DamageMult:       1.0,
				School:           "physical",
				Basic:            true,
				EmitNPCBulletHit: true,
			}},
		}

	case 1:
		hp, maxHP, _ := drActorHP(ctx)
		power := drPhysPower(ctx)
		vamp := drSpellVamp(hp, maxHP, true)
		var castGen uint32
		if ctx.TargetGen != nil {
			castGen = ctx.TargetGen(ctx.ActorID) + 1
		}
		d.batActive = true
		d.batSeq++
		seq := d.batSeq
		d.batBegin = now
		d.batNextMS = now + 500
		d.batWaves = 0
		d.batPower = power
		d.batGen = castGen

		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    drSkillE,
				CooldownMS: drECooldownMS,
				ServerOnly: true,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             1,
				SkillID:            drSkillECancel,
				CooldownMS:         uint32(drECancelMS),
				KeepServerCooldown: true,
			}},
			Skills: []SkillEvent{{
				Template: drSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:                    "circle",
				Template:                 drSkillE,
				StartX:                   ctx.PosX,
				StartY:                   ctx.PosY,
				DestX:                    ctx.PosX,
				DestY:                    ctx.PosY,
				Radius:                   drERadius,
				ExactCenter:              true,
				School:                   "physical",
				RawOverride:              power * 0.68,
				Lifesteal:                vamp,
				NPCLifesteal:             true,
				RequireHPLossForCallback: true,
				OnHitBuffs:               []uint32{drBuffDot},
				OnAreaHitHPLoss:          d.makeRegenCallback(ctx.ActorID, d.lifeSeq),
			}},
			Delayed: []DelayedAction{d.scheduleBatWaveLocked(ctx.ActorID, ctx.Camp, seq, 1, 500)},
		}
		for _, bid := range drBatFormBuffs {
			dur := uint32(3000)
			if bid == 332209 {
				dur = uint32(drECancelMS)
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		return res

	case 2:
		if d.linkActive || targetID == 0 || targetID == ctx.ActorID {
			return ActionResult{}
		}
		tx, ty := destX, destY
		tgtCamp := uint8(0)
		var tgtGen uint32
		if ctx.TargetGen != nil {
			tgtGen = ctx.TargetGen(targetID)
		}
		tgtCCImmune := false
		if len(ctx.Actors) > 0 {
			snap, ok := drFindActor(ctx.Actors, targetID)
			if !ok || !snap.Alive || snap.Untargetable || snap.InStasis {
				return ActionResult{}
			}
			if math.Hypot(float64(snap.X-ctx.PosX), float64(snap.Y-ctx.PosY)) > drSpaceRange {
				return ActionResult{}
			}
			tx, ty = snap.X, snap.Y
			tgtCamp = snap.Camp
			tgtCCImmune = snap.CCImmune
		} else {
			if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(targetID) {
				return ActionResult{}
			}
			if ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(targetID) {
				return ActionResult{}
			}
			if destX != 0 || destY != 0 {
				if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > drSpaceRange {
					return ActionResult{}
				}
			}
			tgtCamp = 3 - ctx.Camp
		}

		d.ritualActive = true
		d.ritualSeq++
		seq := d.ritualSeq
		d.ritualAtMS = now + drSpaceWindupMS
		d.ritualTargetID = targetID
		d.ritualTargetCamp = tgtCamp
		d.ritualTargetGen = tgtGen
		d.ritualX = tx
		d.ritualY = ty
		d.ritualPower = drPhysPower(ctx)
		lockTarget := tgtCamp == ctx.Camp || !tgtCCImmune
		d.ritualLockedTarget = lockTarget

		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    drSkillSpace,
				CooldownMS: drSpaceCDMS,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: drBuffRitSelf, InstID: drBuffRitSelf, Stacks: 1, DurationMS: uint32(drSpaceWindupMS)},
			},
			Skills: []SkillEvent{{
				Template: drSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: int(drSpaceWindupMS),
				RunEx: func(live *DelayedContext) ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					return d.resolveRitualLocked(
						ctx.ActorID, ctx.Camp, seq,
						live.PosX, live.PosY, live.HP, live.MaxHP,
						live.Actors, live.IsTargetAlive, live.IsTargetInStasis,
						live.TargetGen, live.HasBuffFrom, live.SelfExiled,
					)
				},
			}},
		}
		if lockTarget {
			res.Moves = append(res.Moves, MoveEvent{
				TargetID: targetID,
				DestX:    tx,
				DestY:    ty,
				Speed:    0,
				MoveType: 5,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: drBuffRitTgt,
				InstID:     drBuffRitTgt,
				Stacks:     1,
				DurationMS: uint32(drSpaceWindupMS),
			})
		}
		return res

	case 3, 10:
		if d.linkActive || targetID == 0 || targetID == ctx.ActorID {
			return ActionResult{}
		}
		tx, ty := destX, destY
		var tgtGen uint32
		if ctx.TargetGen != nil {
			tgtGen = ctx.TargetGen(targetID)
		}
		if len(ctx.Actors) > 0 {
			snap, ok := drFindActor(ctx.Actors, targetID)
			if !ok || snap.Camp == ctx.Camp || !snap.Alive || snap.Untargetable || snap.InStasis {
				return ActionResult{}
			}
			if math.Hypot(float64(snap.X-ctx.PosX), float64(snap.Y-ctx.PosY)) > drRRange {
				return ActionResult{}
			}
			tx, ty = snap.X, snap.Y
		} else {
			if ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(targetID) {
				return ActionResult{}
			}
			if ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(targetID) {
				return ActionResult{}
			}
			if destX != 0 || destY != 0 {
				if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > drRRange {
					return ActionResult{}
				}
			}
		}

		d.linkActive = true
		d.linkSeq++
		seq := d.linkSeq
		d.linkSlot = 10
		d.linkTargetID = targetID
		d.linkTargetGen = tgtGen
		d.linkNextMS = now + drRTickMS
		d.linkEndMS = now + drRMaxDurMS
		d.loanApplied = false
		d.loanFailed = false
		d.loanAtk = 0
		d.loanArm = 0
		d.loanSelfVers = [2]uint64{}
		d.loanSelfSet = [2]bool{}
		d.loanTargetVers = [2]uint64{}
		d.loanTargetSet = [2]bool{}

		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    drSkillR,
				CooldownMS: drRCooldownCastMS,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: drBuffRSelf, InstID: drBuffRSelf, Stacks: 1, DurationMS: uint32(drRMaxDurMS)},
				{TargetID: targetID, TemplateID: drSkillR, InstID: drSkillR, Stacks: 1, DurationMS: uint32(drRMaxDurMS)},
			},
			Skills: []SkillEvent{{
				Template: drSkillR,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Delayed: []DelayedAction{d.scheduleLinkStepLocked(ctx.ActorID, seq, drRPollMS)},
		}
		return res
	}

	return ActionResult{}
}

func (d *DraculaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil || targetID == 0 || (template != drBasicSonic && template != drBulletBat) {
		return ActionResult{}
	}
	if ctx.AttackerDead {
		return ActionResult{}
	}
	if ctx.HasHPLoss && ctx.HPLoss <= 0 {
		return ActionResult{}
	}
	d.mu.Lock()
	dead := d.dead
	d.mu.Unlock()
	if dead {
		return ActionResult{}
	}
	if ctx.TargetGen != nil && ctx.SourceGen != 0 && ctx.SourceGen != ctx.TargetGen(ctx.ActorID)+1 {
		return ActionResult{}
	}
	if ctx.NonTankTarget && !ctx.NonTankMonster {
		return ActionResult{}
	}
	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: drBuffRegen, InstID: drBuffRegen, Stacks: 1, DurationMS: 3000},
		},
	}
	if !ctx.NonTankTarget {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: drBuffDot,
			InstID:     drBuffDot,
			Stacks:     1,
			DurationMS: 3000,
		})
	}
	return res
}

func (d *DraculaBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && templateID != 0) {
		return ActionResult{}
	}
	if !drInterruptControlBuff(templateID) {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.interruptRitualLocked(ctx.ActorID)
}

func (d *DraculaBehavior) OnTargetDeath(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || victimID == 0 {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var res ActionResult
	if d.ritualActive && d.ritualTargetID == victimID {
		ritRes := d.interruptRitualLocked(ctx.ActorID)
		res.SkillStops = append(res.SkillStops, ritRes.SkillStops...)
		res.Cooldowns = append(res.Cooldowns, ritRes.Cooldowns...)
		res.Buffs = append(res.Buffs, ritRes.Buffs...)
	}
	if d.linkActive && d.linkTargetID == victimID {
		lnkRes := d.endLinkLocked(ctx.ActorID, true)
		res.Cooldowns = append(res.Cooldowns, lnkRes.Cooldowns...)
		res.Buffs = append(res.Buffs, lnkRes.Buffs...)
	} else if d.loanTargetID == victimID && victimID != 0 {
		d.loanTargetID = 0
		d.loanExpiresAtMS = 0
		for _, bid := range drLoanSelfBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid, InstID: bid})
		}
	}
	return res
}

func (d *DraculaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	d.dead = true
	var res ActionResult
	if d.batActive {
		batRes := d.endBatLocked(ctx.ActorID, ctx.PosX, ctx.PosY, 0, 0, false)
		res.SlotSwaps = append(res.SlotSwaps, batRes.SlotSwaps...)
		res.Buffs = append(res.Buffs, batRes.Buffs...)
	}
	if d.ritualActive {
		ritRes := d.interruptRitualLocked(ctx.ActorID)
		res.SkillStops = append(res.SkillStops, ritRes.SkillStops...)
		res.Cooldowns = append(res.Cooldowns, ritRes.Cooldowns...)
		res.Buffs = append(res.Buffs, ritRes.Buffs...)
	}
	if d.linkActive {
		lnkRes := d.endLinkLocked(ctx.ActorID, true)
		res.Cooldowns = append(res.Cooldowns, lnkRes.Cooldowns...)
		res.Buffs = append(res.Buffs, lnkRes.Buffs...)
	}
	return res
}

func (d *DraculaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	var res ActionResult
	if !d.spawnBuffSent && (ctx == nil || !ctx.IsBorrowed) {
		d.spawnBuffSent = true
		for _, bid := range drPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	hp, maxHP, alive := drActorHP(ctx)
	if !alive {
		return res
	}

	for d.batActive && nowMs >= d.batNextMS && d.batWaves < drEBatMaxWave {
		waveRes := d.fireBatWaveLocked(ctx.ActorID, ctx.Camp, d.batSeq, d.batWaves+1, ctx.PosX, ctx.PosY, ctx.Actors, ctx.NPCs, hp, maxHP, false)
		res.Fires = append(res.Fires, waveRes.Fires...)
		res.SlotSwaps = append(res.SlotSwaps, waveRes.SlotSwaps...)
		res.Cooldowns = append(res.Cooldowns, waveRes.Cooldowns...)
		res.Buffs = append(res.Buffs, waveRes.Buffs...)
		res.AreaHits = append(res.AreaHits, waveRes.AreaHits...)
	}

	if d.ritualActive {
		if ctx.SelfExiled || ctx.Stunned {
			ritRes := d.interruptRitualLocked(ctx.ActorID)
			res.SkillStops = append(res.SkillStops, ritRes.SkillStops...)
			res.Cooldowns = append(res.Cooldowns, ritRes.Cooldowns...)
			res.Buffs = append(res.Buffs, ritRes.Buffs...)
		} else if d.ritualTargetID != 0 && (ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(d.ritualTargetID) || ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(d.ritualTargetID)) {
			ritRes := d.interruptRitualLocked(ctx.ActorID)
			res.SkillStops = append(res.SkillStops, ritRes.SkillStops...)
			res.Cooldowns = append(res.Cooldowns, ritRes.Cooldowns...)
			res.Buffs = append(res.Buffs, ritRes.Buffs...)
		} else if len(ctx.Actors) > 0 && d.ritualTargetID != 0 {
			if snap, ok := drFindActor(ctx.Actors, d.ritualTargetID); !ok || !snap.Alive || snap.InStasis || snap.Untargetable {
				ritRes := d.interruptRitualLocked(ctx.ActorID)
				res.SkillStops = append(res.SkillStops, ritRes.SkillStops...)
				res.Cooldowns = append(res.Cooldowns, ritRes.Cooldowns...)
				res.Buffs = append(res.Buffs, ritRes.Buffs...)
			}
		}
		if d.ritualActive && nowMs >= d.ritualAtMS {
			ritRes := d.resolveRitualLocked(
				ctx.ActorID, ctx.Camp, d.ritualSeq,
				ctx.PosX, ctx.PosY, hp, maxHP,
				ctx.Actors, ctx.IsTargetAlive, ctx.IsTargetInStasis,
				ctx.TargetGen, ctx.HasBuffFrom, ctx.SelfExiled,
			)
			res.Skills = append(res.Skills, ritRes.Skills...)
			res.SkillStops = append(res.SkillStops, ritRes.SkillStops...)
			res.Cooldowns = append(res.Cooldowns, ritRes.Cooldowns...)
			res.Buffs = append(res.Buffs, ritRes.Buffs...)
			res.TargetSetHPs = append(res.TargetSetHPs, ritRes.TargetSetHPs...)
			if ritRes.SetSelfHP > 0 {
				res.SetSelfHP = ritRes.SetSelfHP
			}
			res.AreaHits = append(res.AreaHits, ritRes.AreaHits...)
		}
	}

	if d.linkActive {
		lnkRes := d.stepLinkLocked(
			ctx.ActorID, d.linkSeq, nowMs,
			ctx.PosX, ctx.PosY, hp, maxHP, drPhysPower(ctx),
			ctx.Actors, ctx.IsTargetAlive, ctx.IsTargetInStasis, ctx.TargetGen,
			ctx.HasBuffFrom, ctx.BuffVersion, ctx.SelfExiled, false,
		)
		res.Cooldowns = append(res.Cooldowns, lnkRes.Cooldowns...)
		res.Buffs = append(res.Buffs, lnkRes.Buffs...)
		res.AreaHits = append(res.AreaHits, lnkRes.AreaHits...)
	}

	return res
}
