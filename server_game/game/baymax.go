package game

import (
	"math"
	"sync"
	"time"
)

const (
	bmTankID uint32 = 10000073

	bmBasicAttack uint32 = 347100
	bmPassiveID   uint32 = 347101
	bmBuffPassFX  uint32 = 347102
	bmBuffPassCD  uint32 = 347103
	bmBuffPassDR  uint32 = 347104

	bmSkillE      uint32 = 347201
	bmBuffESlow   uint32 = 347213
	bmBuffEMPRef  uint32 = 347214

	bmSkillSpace  uint32 = 347301
	bmBuffFly     uint32 = 347302
	bmBuffGuard   uint32 = 347303
	bmBuffFlyStun uint32 = 347312
	bmSkillForm   uint32 = 347321
	bmBuffSelfShd uint32 = 347321
	bmBuffAllyFX  uint32 = 347322
	bmBuffFormShd uint32 = 347324
	bmBuffFormSpd uint32 = 347325
	bmBuffFormBan uint32 = 347326
	bmBuffFormFX  uint32 = 347327
	bmBuffAllyShd uint32 = 347331

	bmSkillR      uint32 = 347401
	bmBuffRLink   uint32 = 347401
	bmBuffRSwap   uint32 = 347402
	bmSkillRBreak uint32 = 347421

	bmBasicRange         int16   = 336
	bmBasicSpeed         int16   = 560
	bmBasicLifeMS        int64   = 600
	bmPassiveRange       float64 = 360
	bmPassiveCooldownMS  int64   = 30000
	bmEMaxCharges        int     = 3
	bmERechargeMS        uint32  = 6000
	bmEIntervalMS        uint32  = 1250
	bmERange             int16   = 600
	bmEFlightMS          int     = 500
	bmERadius            float64 = 120
	bmEPushDist          int16   = 120
	bmEPushSpeed         int16   = 360
	bmSpaceCDMS          uint32  = 25000
	bmSpaceRange         float64 = 1200
	bmSpaceWindupMS      int     = 500
	bmSpaceDashSpeed     int16   = 720
	bmSpaceArriveRadius  float64 = 216
	bmSpaceArrivePush    int16   = 240
	bmSpaceArriveSpeed   int16   = 480
	bmSpaceFormDurMS     int64   = 10000
	bmSpaceFormPulseMS   int64   = 500
	bmSpaceFormRadius    float64 = 144
	bmSpaceFormPush      int16   = 72
	bmSpaceFormPushSpeed int16   = 480
	bmSpaceShieldDurMS   uint32  = 5000
	bmRCooldownMS        uint32  = 1000
	bmRCastRange         float64 = 336
	bmRBreakRange        float64 = 360
	bmRTickMS            int64   = 1000
	bmRMPCost            int32   = 20
	bmRTickMPCost        int32   = 10
)

var (
	_ SpawnResultBehavior    = (*BaymaxBehavior)(nil)
	_ MoveLockable           = (*BaymaxBehavior)(nil)
	_ ControlBehavior        = (*BaymaxBehavior)(nil)
	_ TargetDeathBehavior    = (*BaymaxBehavior)(nil)
	_ DeadTickBehavior       = (*BaymaxBehavior)(nil)
	_ AllyTakeDamageBehavior = (*BaymaxBehavior)(nil)
)

func init() {
	RegisterTankBehavior(bmTankID, func() ActorBehavior {
		return &BaymaxBehavior{}
	})
}

type bmSpaceCastState struct {
	ep        uint64
	seq       uint64
	targetID  uint32
	targetGen uint32
	power     float64
	maxHP     int32
	guardVer  uint64
	guardSet  bool
	startX    int16
	startY    int16
	prevX     int16
	prevY     int16
	destX     int16
	destY     int16
	segEndMS  int64
	hits      map[uint64]bool
}

type bmFormState struct {
	ep          uint64
	power       float64
	untilMS     int64
	nextPulseMS int64
}

// BaymaxBehavior implements Baymax (10000073) matching baymax_actions.py + XML + garage.json 347100..347421.
type BaymaxBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	clock func() int64

	initialized   bool
	respawnCount  int
	dead          bool
	epoch         uint64
	spawnBuffSent bool

	eCharges      int
	eNextChargeMS int64

	passiveReadyAtMS int64

	spaceSeq uint64
	ready    *bmSpaceCastState
	dash     *bmSpaceCastState
	form     *bmFormState

	linkSeq        uint64
	linkTargetID   uint32
	linkTargetGen  uint32
	linkVer        uint64
	linkVerSet     bool
	linkPower      float64
	linkNextTickMS int64
	linkUnlockMS   int64
}

func (b *BaymaxBehavior) now() int64 {
	if b.clock != nil {
		return b.clock()
	}
	return time.Now().UnixMilli()
}

func bmPhysAtk(base float64, ctx *ActorContext) float64 {
	if ctx != nil {
		if ctx.PhysAttack > 0 {
			return ctx.PhysAttack
		}
		if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
			return ctx.Config.Combat.Attack
		}
	}
	if base > 0 {
		return base
	}
	return 220
}

func bmMaxHP(ctx *ActorContext) int32 {
	if ctx != nil {
		if ctx.MaxHP > 0 {
			return ctx.MaxHP
		}
		if ctx.Config != nil && ctx.Config.HP > 0 {
			return ctx.Config.HP
		}
	}
	return 3075
}

func bmDashScaledSpeed() float64 {
	s := float64(GetGamePace().ScaleDashSpeed(bmSpaceDashSpeed))
	if s <= 0 {
		return float64(bmSpaceDashSpeed)
	}
	return s
}

func bmInterruptControlBuff(templateID uint32, isDashing bool) bool {
	if templateID == 0 {
		return true
	}
	if templateID == 357402 || templateID == 367303 || templateID == 354404 {
		return true
	}
	tpl, ok := GetBuffTemplate(templateID)
	if !ok {
		return false
	}
	switch tpl.EffectType {
	case BuffEffectStun, BuffEffectCharm, BuffEffectTaunt, 56:
		return true
	case BuffEffectRoot:
		return isDashing
	case BuffEffectSilence:
		return tpl.Aspect == -1
	case BuffEffectBanSkills, BuffEffectBanActions:
		if tpl.EffectType == BuffEffectBanActions && tpl.Aspect != -1 && tpl.EffectValB == 1 {
			return false
		}
		valB := int32(tpl.EffectValB)
		return valB == 0 || (valB&4) != 0
	}
	return false
}

func bmFindActorSnapshot(actors []ActorPosSnapshot, id uint32) (ActorPosSnapshot, bool) {
	for _, a := range actors {
		if a.ID == id {
			return a, true
		}
	}
	return ActorPosSnapshot{}, false
}

func (b *BaymaxBehavior) OnSpawn(ctx *ActorContext) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.initialized {
		b.initialized = true
		b.eCharges = bmEMaxCharges
		b.eNextChargeMS = 0
		b.passiveReadyAtMS = 0
	}
	b.respawnCount++
	b.dead = false
	b.epoch++
	b.spawnBuffSent = false
	b.ready = nil
	b.dash = nil
	b.form = nil
	b.linkSeq++
	b.linkTargetID = 0
	b.linkTargetGen = 0
	b.linkVer = 0
	b.linkVerSet = false
	b.linkPower = 0
	b.linkNextTickMS = 0
	b.linkUnlockMS = 0
}

func (b *BaymaxBehavior) catchUpEChargesLocked(nowMS int64, cdrPct float64) bool {
	if b.eNextChargeMS == 0 || nowMS < b.eNextChargeMS {
		return false
	}
	prevCharges := b.eCharges
	rechg := int64(ScaleCooldownMS(bmERechargeMS, cdrPct))
	if rechg < 1 {
		rechg = int64(bmERechargeMS)
	}
	for b.eNextChargeMS != 0 && nowMS >= b.eNextChargeMS {
		if b.eCharges < bmEMaxCharges {
			b.eCharges++
		}
		if b.eCharges < bmEMaxCharges {
			b.eNextChargeMS += rechg
		} else {
			b.eNextChargeMS = 0
		}
	}
	return b.eCharges != prevCharges || b.eNextChargeMS == 0
}

func (b *BaymaxBehavior) HasDeadTickWork(nowMS int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.eNextChargeMS != 0
}

func (b *BaymaxBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	b.spawnBuffSent = true

	var mpGain int32
	var cdrPct float64
	if ctx != nil {
		cdrPct = ctx.CDRPct
		maxMP := int32(100)
		if ctx.Config != nil && ctx.Config.MP > 0 {
			maxMP = ctx.Config.MP
		}
		if b.respawnCount > 1 || (ctx.HasMP && ctx.MP < maxMP) {
			mpGain = 10000
		}
	}
	b.catchUpEChargesLocked(now, cdrPct)
	var actorID uint32
	if ctx != nil {
		actorID = ctx.ActorID
	}
	buffs := []BuffEvent{{
		TargetID:   actorID,
		TemplateID: bmPassiveID,
		Stacks:     1,
		DurationMS: 0,
	}}
	if b.passiveReadyAtMS > now {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: bmBuffPassCD,
			Stacks:     1,
			DurationMS: uint32(b.passiveReadyAtMS - now),
		})
	}
	return ActionResult{
		MPGain: mpGain,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           10,
			SkillID:          bmSkillR,
			PreserveCooldown: true,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:       1,
			SkillID:      bmSkillE,
			HasCount:     true,
			Count:        int8(b.eCharges),
			NextChargeMS: uint64(b.eNextChargeMS),
		}},
		Buffs: buffs,
	}
}

// IsMoveLocked reports whether Baymax is locked by Space windup or Space interception flight.
func (b *BaymaxBehavior) IsMoveLocked(nowMS int64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ready != nil || b.dash != nil
}

func (b *BaymaxBehavior) clearGuardBuffLocked(cast *bmSpaceCastState, actorID uint32, hasBuffFrom func(uint32, uint32, uint32) bool, buffVer func(uint32, uint32) uint64) []BuffEvent {
	if cast == nil || cast.targetID == 0 {
		return nil
	}
	if hasBuffFrom != nil && (!hasBuffFrom(cast.targetID, bmBuffGuard, actorID) ||
		(cast.guardSet && buffVer != nil && buffVer(cast.targetID, bmBuffGuard) != cast.guardVer)) {
		return nil
	}
	return []BuffEvent{{Remove: true, TargetID: cast.targetID, TemplateID: bmBuffGuard}}
}

func bmSpaceWallsFromCtx(ctx *ActorContext) []WallRect {
	if ctx == nil {
		return nil
	}
	if len(ctx.DashWalls) > 0 {
		return ctx.DashWalls
	}
	return ctx.Walls
}

func (b *BaymaxBehavior) interruptSpaceLocked(actorID uint32, posX, posY int16, dashWalls, dynWater []WallRect, bounds ArenaBounds, hasBuffFrom func(uint32, uint32, uint32) bool, buffVer func(uint32, uint32) uint64) ActionResult {
	cast := b.ready
	wasDash := b.dash != nil
	if b.dash != nil {
		cast = b.dash
	}
	if cast == nil {
		return ActionResult{}
	}
	b.ready = nil
	b.dash = nil
	b.spaceSeq++

	var res ActionResult
	if wasDash {
		stopX, stopY := ClearTankLeapLanding(dashWalls, dynWater, cast.startX, cast.startY, posX, posY, bounds)
		res.Moves = []MoveEvent{{
			TargetID: 0,
			DestX:    stopX,
			DestY:    stopY,
			Speed:    0,
			MoveType: 5,
		}}
	}
	res.Buffs = append(res.Buffs, b.clearGuardBuffLocked(cast, actorID, hasBuffFrom, buffVer)...)
	res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: bmBuffFly})
	res.SkillStops = []SkillStopEvent{{CasterID: actorID, SkillID: bmSkillSpace}}
	return res
}

func (b *BaymaxBehavior) endLinkLocked(actorID uint32, hasBuffFrom func(uint32, uint32, uint32) bool, buffVer func(uint32, uint32) uint64) ActionResult {
	targetID := b.linkTargetID
	ver := b.linkVer
	verSet := b.linkVerSet
	b.linkTargetID = 0
	b.linkTargetGen = 0
	b.linkVer = 0
	b.linkVerSet = false
	b.linkPower = 0
	b.linkNextTickMS = 0
	b.linkUnlockMS = 0
	b.linkSeq++
	if targetID == 0 {
		return ActionResult{}
	}
	buffs := []BuffEvent{{Remove: true, TargetID: actorID, TemplateID: bmBuffRSwap}}
	removeTarget := true
	if hasBuffFrom != nil {
		removeTarget = hasBuffFrom(targetID, bmBuffRLink, actorID) && (!verSet || buffVer == nil || buffVer(targetID, bmBuffRLink) == ver)
	}
	if removeTarget {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: bmBuffRLink})
	}
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Buffs:          buffs,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           10,
			SkillID:          bmSkillR,
			PreserveCooldown: true,
		}},
	}
}

func (b *BaymaxBehavior) tryEmergencyLocked(ctx *ActorContext, now int64) ActionResult {
	if ctx == nil || b.dead || ctx.AttackerDead || now < b.passiveReadyAtMS {
		return ActionResult{}
	}
	var best ActorPosSnapshot
	bestRatio := 2.0
	found := false

	consider := func(a ActorPosSnapshot) {
		if !a.Alive || a.Camp != ctx.Camp || a.IsStructure || a.MaxHP <= 0 {
			return
		}
		if int64(a.HP)*10 > int64(a.MaxHP)*3 {
			return
		}
		if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > bmPassiveRange {
			return
		}
		ratio := float64(a.HP) / float64(a.MaxHP)
		if !found || ratio < bestRatio-1e-9 || (math.Abs(ratio-bestRatio) <= 1e-9 && a.ID < best.ID) {
			best = a
			bestRatio = ratio
			found = true
		}
	}

	if len(ctx.Actors) > 0 {
		for _, a := range ctx.Actors {
			consider(a)
		}
	} else {
		consider(ActorPosSnapshot{
			ID: ctx.ActorID, Camp: ctx.Camp, X: ctx.PosX, Y: ctx.PosY,
			HP: ctx.HP, MaxHP: ctx.MaxHP, Alive: ctx.HP > 0,
		})
	}
	if !found {
		return ActionResult{}
	}
	b.passiveReadyAtMS = now + bmPassiveCooldownMS
	healAmt := int32(math.Round(bmPhysAtk(0, ctx) * 4.5))
	return ActionResult{
		Heals: []HealEvent{{
			TargetID: best.ID,
			Amount:   healAmt,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: bmBuffPassCD, Stacks: 1, DurationMS: uint32(bmPassiveCooldownMS)},
			{TargetID: best.ID, TemplateID: bmBuffPassFX, Stacks: 1, DurationMS: 500},
			{TargetID: best.ID, TemplateID: bmBuffPassDR, Stacks: 1, DurationMS: 2000},
		},
	}
}

func (b *BaymaxBehavior) arriveSpaceLocked(actorID uint32, cast *bmSpaceCastState, ax, ay int16, liveMaxHP int32, now int64, hasBuffFrom func(uint32, uint32, uint32) bool, buffVer func(uint32, uint32) uint64) ActionResult {
	b.dash = nil
	b.spaceSeq++

	maxHP := cast.maxHP
	if liveMaxHP > 0 {
		maxHP = liveMaxHP
	}
	if maxHP <= 0 {
		maxHP = 3075
	}
	shieldAmt := int32(math.Round(float64(maxHP) * 0.50))

	b.form = &bmFormState{
		ep:          b.epoch,
		power:       cast.power,
		untilMS:     now + bmSpaceFormDurMS,
		nextPulseMS: now + bmSpaceFormPulseMS,
	}

	buffs := append([]BuffEvent{}, b.clearGuardBuffLocked(cast, actorID, hasBuffFrom, buffVer)...)
	buffs = append(buffs,
		BuffEvent{Remove: true, TargetID: actorID, TemplateID: bmBuffFly},
		BuffEvent{TargetID: actorID, TemplateID: bmBuffSelfShd, Stacks: 1, DurationMS: bmSpaceShieldDurMS},
		BuffEvent{TargetID: cast.targetID, TemplateID: bmBuffAllyShd, Stacks: 1, DurationMS: bmSpaceShieldDurMS},
		BuffEvent{TargetID: cast.targetID, TemplateID: bmBuffAllyFX, Stacks: 1, DurationMS: 1000},
		BuffEvent{TargetID: actorID, TemplateID: bmBuffFormShd, Stacks: 1, DurationMS: uint32(bmSpaceFormDurMS)},
		BuffEvent{TargetID: actorID, TemplateID: bmBuffFormSpd, Stacks: 1, DurationMS: uint32(bmSpaceFormDurMS)},
		BuffEvent{TargetID: actorID, TemplateID: bmBuffFormBan, Stacks: 1, DurationMS: uint32(bmSpaceFormDurMS)},
		BuffEvent{TargetID: actorID, TemplateID: bmBuffFormFX, Stacks: 1, DurationMS: 1000},
	)

	return ActionResult{
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    ax,
			DestY:    ay,
			Speed:    0,
			MoveType: 5,
		}},
		Shields: []ShieldEvent{
			{TargetID: actorID, CasterID: actorID, Amount: shieldAmt, TemplateID: bmBuffSelfShd, DurationMS: bmSpaceShieldDurMS},
			{TargetID: cast.targetID, CasterID: actorID, Amount: shieldAmt, TemplateID: bmBuffAllyShd, DurationMS: bmSpaceShieldDurMS},
		},
		AreaHits: []AreaHitEvent{{
			Shape:        "circle",
			Template:     bmSkillSpace,
			StartX:       ax,
			StartY:       ay,
			DestX:        ax,
			DestY:        ay,
			Radius:       bmSpaceArriveRadius,
			ExactCenter:  true,
			School:       "physical",
			NoDamage:     true,
			PushTargets:  true,
			PushDist:     bmSpaceArrivePush,
			PushRadial:   true,
			PushSpeed:    bmSpaceArriveSpeed,
			PushMoveType: 1,
		}},
		Buffs: buffs,
	}
}

func (b *BaymaxBehavior) scheduleDashStepLocked(actorID uint32, camp uint8, cast *bmSpaceCastState, delayMS int) DelayedAction {
	ep := cast.ep
	seq := cast.seq
	return DelayedAction{
		DelayMS: delayMS,
		RunEx: func(live *DelayedContext) ActionResult {
			b.mu.Lock()
			defer b.mu.Unlock()
			if live == nil || b.dead || b.epoch != ep || b.dash != cast || b.spaceSeq != seq {
				return ActionResult{}
			}
			slot2OK := live.CanCastSlot == nil || live.CanCastSlot(2)
			if !slot2OK || live.Stunned || live.SelfExiled {
				return b.interruptSpaceLocked(actorID, live.PosX, live.PosY, live.DashWalls, live.DynamicWater, live.Bounds, live.HasBuffFrom, live.BuffVersion)
			}
			allyAlive := true
			if live.IsTargetAlive != nil {
				allyAlive = live.IsTargetAlive(cast.targetID)
			}
			var allyX, allyY int16
			foundAlly := false
			if len(live.Actors) > 0 {
				if a, ok := bmFindActorSnapshot(live.Actors, cast.targetID); ok && a.Alive {
					allyX, allyY = a.X, a.Y
					foundAlly = true
				} else {
					allyAlive = false
				}
			} else {
				allyX, allyY = cast.destX, cast.destY
				foundAlly = true
			}
			genOK := live.TargetGen == nil || live.TargetGen(cast.targetID) == cast.targetGen
			if !allyAlive || !foundAlly || !genOK {
				return b.interruptSpaceLocked(actorID, live.PosX, live.PosY, live.DashWalls, live.DynamicWater, live.Bounds, live.HasBuffFrom, live.BuffVersion)
			}

			var hits []AreaHitEvent
			for _, enemy := range live.Actors {
				if !enemy.Alive || enemy.Camp == camp || enemy.IsStructure || enemy.Untargetable || enemy.InStasis {
					continue
				}
				eGen := uint32(0)
				if live.TargetGen != nil {
					eGen = live.TargetGen(enemy.ID)
				}
				hitKey := uint64(enemy.ID)<<32 | uint64(eGen)
				if cast.hits[hitKey] {
					continue
				}
				if hit, _ := SegmentCircleContact(float64(cast.prevX), float64(cast.prevY), float64(live.PosX), float64(live.PosY), float64(enemy.X), float64(enemy.Y), 36.0); hit {
					cast.hits[hitKey] = true
					hits = append(hits, AreaHitEvent{
						Shape:       "circle",
						Template:    bmSkillSpace,
						TargetID:    enemy.ID,
						StartX:      enemy.X,
						StartY:      enemy.Y,
						DestX:       enemy.X,
						DestY:       enemy.Y,
						Radius:      100,
						ExactCenter: true,
						School:      "physical",
						RawOverride: cast.power * 2.66,
						OnHitBuffs:  []uint32{bmBuffFlyStun},
					})
				}
			}
			cast.prevX, cast.prevY = live.PosX, live.PosY

			now := b.now()
			distRem := math.Hypot(float64(allyX-live.PosX), float64(allyY-live.PosY))
			if distRem <= 2.0 {
				arrRes := b.arriveSpaceLocked(actorID, cast, allyX, allyY, live.MaxHP, now, live.HasBuffFrom, live.BuffVersion)
				if len(hits) > 0 {
					arrRes.AreaHits = append(hits, arrRes.AreaHits...)
				}
				return arrRes
			}

			var out ActionResult
			out.AreaHits = hits
			scaledSpd := bmDashScaledSpeed()
			if allyX != cast.destX || allyY != cast.destY || now >= cast.segEndMS {
				cast.destX, cast.destY = allyX, allyY
				segDur := int64(math.Ceil(distRem * 1000.0 / scaledSpd))
				if segDur < 1 {
					segDur = 1
				}
				cast.segEndMS = now + segDur
				out.Moves = []MoveEvent{{
					TargetID: 0,
					DestX:    allyX,
					DestY:    allyY,
					Speed:    bmSpaceDashSpeed,
					MoveType: 3,
				}}
			}
			nextDelay := 20
			remMS := int(math.Ceil(distRem * 1000.0 / scaledSpd))
			if remMS < 1 {
				remMS = 1
			}
			if remMS < nextDelay {
				nextDelay = remMS
			}
			out.Delayed = []DelayedAction{b.scheduleDashStepLocked(actorID, camp, cast, nextDelay)}
			return out
		},
	}
}

func (b *BaymaxBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	if b.dead {
		return ActionResult{}
	}

	if (slotNo == 3 || slotNo == 10) && b.linkTargetID != 0 {
		if now < b.linkUnlockMS {
			return ActionResult{}
		}
		return b.endLinkLocked(ctx.ActorID, ctx.HasBuffFrom, ctx.BuffVersion)
	}
	if b.ready != nil || b.dash != nil {
		return ActionResult{}
	}
	if ctx.SlotOnCD || (ctx.CanCastSlot != nil && !ctx.CanCastSlot(slotNo)) {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, bmBasicRange, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       bmBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   bmBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      bmBasicSpeed,
				LifeMS:     bmBasicLifeMS,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if b.eCharges <= 0 {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, bmERange, false)
		tx, ty = ClampToArena(tx, ty, ctx.Bounds)
		b.eCharges--
		rechg := ScaleCooldownMS(bmERechargeMS, ctx.CDRPct)
		if b.eNextChargeMS == 0 {
			b.eNextChargeMS = now + int64(rechg)
		}
		ep := b.epoch
		shotPower := bmPhysAtk(0, ctx)
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		spd := int16(math.Max(1, math.Round(dist*2.0)))
		var lifeMS int64
		keepFull := false
		if dist < 1 {
			spd = 1
			lifeMS = int64(bmEFlightMS)
			keepFull = true
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       bmSkillE,
				CooldownMS:    ScaleCooldownMS(bmEIntervalMS, ctx.CDRPct),
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(b.eCharges),
				NextChargeMS:  uint64(b.eNextChargeMS),
			}},
			Fires: []FireEvent{{
				Template:            bmSkillE,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               tx,
				DestY:               ty,
				Speed:               spd,
				LifeMS:              lifeMS,
				KeepAliveFullLife:   keepFull,
				School:              "physical",
				IgnoreActors:        true,
				ThroughWalls:        true,
				SkipProjectileBlock: true,
				SkipDirectDamage:    true,
				BlowOnEnd:           true,
				OnEnd: func(endX, endY int16) ActionResult {
					return ActionResult{
						Objects: []ObjectEvent{{
							Template: bmSkillE,
							PosX:     endX,
							PosY:     endY,
							Camp:     ctx.Camp,
							OwnerID:  ctx.ActorID,
							LifeMS:   100,
						}},
						AreaHits: []AreaHitEvent{{
							Shape:                  "circle",
							Template:               bmSkillE,
							StartX:                 endX,
							StartY:                 endY,
							DestX:                  endX,
							DestY:                  endY,
							Radius:                 bmERadius,
							ExactCenter:            true,
							CountNPCHitsInCallback: true,
							School:                 "physical",
							RawOverride:            shotPower * 2.0,
							PushTargets:            true,
							PushDist:               bmEPushDist,
							PushRadial:             true,
							PushSpeed:              bmEPushSpeed,
							PushMoveType:           1,
							OnHitBuffs:             []uint32{bmBuffESlow},
							OnAreaHit: func(hitCount int) ActionResult {
								b.mu.Lock()
								aliveSameLife := hitCount > 0 && !b.dead && b.epoch == ep
								b.mu.Unlock()
								if !aliveSameLife {
									return ActionResult{}
								}
								return ActionResult{
									Buffs: []BuffEvent{{
										TargetID:   ctx.ActorID,
										TemplateID: bmBuffEMPRef,
										Stacks:     1,
										DurationMS: 1000,
									}},
								}
							},
						}},
					}
				},
			}},
		}

	case 2:
		if targetID == 0 || targetID == ctx.ActorID || (targetID>>26) != 0 {
			return ActionResult{}
		}
		allyX, allyY := destX, destY
		if len(ctx.Actors) > 0 {
			a, ok := bmFindActorSnapshot(ctx.Actors, targetID)
			if !ok || !a.Alive || a.Camp != ctx.Camp || a.IsStructure {
				return ActionResult{}
			}
			if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > bmSpaceRange {
				return ActionResult{}
			}
			allyX, allyY = a.X, a.Y
		} else if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > bmSpaceRange {
			return ActionResult{}
		}

		b.spaceSeq++
		var tgtGen uint32
		if ctx.TargetGen != nil {
			tgtGen = ctx.TargetGen(targetID)
		}
		cast := &bmSpaceCastState{
			ep:        b.epoch,
			seq:       b.spaceSeq,
			targetID:  targetID,
			targetGen: tgtGen,
			power:     bmPhysAtk(0, ctx),
			maxHP:     bmMaxHP(ctx),
			startX:    ctx.PosX,
			startY:    ctx.PosY,
			destX:     allyX,
			destY:     allyY,
			hits:      make(map[uint64]bool),
		}
		b.ready = cast
		cdMS := ScaleCooldownMS(bmSpaceCDMS, ctx.CDRPct)

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        slotNo,
				SkillID:       bmSkillSpace,
				CooldownMS:    cdMS,
				ExactCooldown: true,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: bmSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    allyX,
				DestY:    allyY,
				Ready:    1,
			}},
			Buffs: []BuffEvent{{
				TargetID:   targetID,
				TemplateID: bmBuffGuard,
				Stacks:     1,
				DurationMS: 5000,
				OnApplied: func(ver uint64) {
					b.mu.Lock()
					if cast.ep == b.epoch {
						cast.guardVer = ver
						cast.guardSet = true
					}
					b.mu.Unlock()
				},
			}},
			Delayed: []DelayedAction{{
				DelayMS: bmSpaceWindupMS,
				RunEx: func(live *DelayedContext) ActionResult {
					b.mu.Lock()
					defer b.mu.Unlock()
					if live == nil || b.dead || b.epoch != cast.ep || b.ready != cast || b.spaceSeq != cast.seq {
						return ActionResult{}
					}
					slot2OK := live.CanCastSlot == nil || live.CanCastSlot(2)
					allyAlive := live.IsTargetAlive == nil || live.IsTargetAlive(targetID)
					genOK := live.TargetGen == nil || live.TargetGen(targetID) == cast.targetGen
					var ax, ay int16
					foundAlly := false
					if len(live.Actors) > 0 {
						if a, ok := bmFindActorSnapshot(live.Actors, targetID); ok && a.Alive {
							ax, ay = a.X, a.Y
							foundAlly = true
						} else {
							allyAlive = false
						}
					} else {
						ax, ay = cast.destX, cast.destY
						foundAlly = true
					}
					if !slot2OK || live.Stunned || live.SelfExiled || !allyAlive || !foundAlly || !genOK {
						return b.interruptSpaceLocked(ctx.ActorID, live.PosX, live.PosY, live.DashWalls, live.DynamicWater, live.Bounds, live.HasBuffFrom, live.BuffVersion)
					}

					b.ready = nil
					cast.startX, cast.startY = live.PosX, live.PosY
					cast.prevX, cast.prevY = live.PosX, live.PosY
					cast.destX, cast.destY = ax, ay
					b.dash = cast

					dashNow := b.now()
					dist := math.Hypot(float64(ax-live.PosX), float64(ay-live.PosY))
					if dist <= 2.0 {
						return b.arriveSpaceLocked(ctx.ActorID, cast, ax, ay, live.MaxHP, dashNow, live.HasBuffFrom, live.BuffVersion)
					}

					scaledSpd := bmDashScaledSpeed()
					flyDurMS := int64(math.Ceil(dist * 1000.0 / scaledSpd))
					if flyDurMS < 1 {
						flyDurMS = 1
					}
					cast.segEndMS = dashNow + flyDurMS
					stepDelay := 20
					if int(flyDurMS) < stepDelay {
						stepDelay = int(flyDurMS)
					}

					return ActionResult{
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    ax,
							DestY:    ay,
							Speed:    bmSpaceDashSpeed,
							MoveType: 3,
						}},
						Skills: []SkillEvent{{
							Template: bmSkillSpace,
							TargetID: targetID,
							StartX:   live.PosX,
							StartY:   live.PosY,
							DestX:    ax,
							DestY:    ay,
						}},
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: bmBuffFly,
							Stacks:     1,
							DurationMS: 0,
						}},
						Delayed: []DelayedAction{b.scheduleDashStepLocked(ctx.ActorID, ctx.Camp, cast, stepDelay)},
					}
				},
			}},
		}

	case 3, 10:
		if targetID == 0 || targetID == ctx.ActorID || (targetID>>26) != 0 {
			return ActionResult{}
		}
		if ctx.HasMP && ctx.MP < bmRMPCost {
			return ActionResult{}
		}
		if len(ctx.Actors) > 0 {
			a, ok := bmFindActorSnapshot(ctx.Actors, targetID)
			if !ok || !a.Alive || a.Camp != ctx.Camp || a.IsStructure {
				return ActionResult{}
			}
			if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > bmRCastRange {
				return ActionResult{}
			}
			destX, destY = a.X, a.Y
		} else if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > bmRCastRange {
			return ActionResult{}
		}

		b.linkSeq++
		linkSeq := b.linkSeq
		ep := b.epoch
		var tgtGen uint32
		if ctx.TargetGen != nil {
			tgtGen = ctx.TargetGen(targetID)
		}
		b.linkTargetID = targetID
		b.linkTargetGen = tgtGen
		b.linkVer = 0
		b.linkVerSet = false
		b.linkPower = bmPhysAtk(0, ctx)
		b.linkNextTickMS = now + bmRTickMS
		b.linkUnlockMS = now + int64(bmRCooldownMS)

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        10,
				SkillID:       bmSkillR,
				CooldownMS:    bmRCooldownMS,
				ExactCooldown: true,
				ServerOnly:    true,
			}},
			Skills: []SkillEvent{{
				Template: bmSkillR,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			Buffs: []BuffEvent{
				{
					TargetID:   targetID,
					TemplateID: bmBuffRLink,
					Stacks:     1,
					DurationMS: 0,
					OnApplied: func(ver uint64) {
						b.mu.Lock()
						if b.epoch == ep && b.linkSeq == linkSeq {
							b.linkVer = ver
							b.linkVerSet = true
						}
						b.mu.Unlock()
					},
				},
				{TargetID: ctx.ActorID, TemplateID: bmBuffRSwap, Stacks: 1, DurationMS: 0},
			},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             10,
				SkillID:            bmSkillRBreak,
				CooldownMS:         bmRCooldownMS,
				KeepServerCooldown: true,
			}},
		}
	}
	return ActionResult{}
}

// OnControl interrupts Space windup or flight when Baymax is stunned, silenced, exiled, pushed, or rooted mid-flight.
func (b *BaymaxBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && templateID != 0) {
		return ActionResult{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ready == nil && b.dash == nil {
		return ActionResult{}
	}
	if !bmInterruptControlBuff(templateID, b.dash != nil) {
		return ActionResult{}
	}
	return b.interruptSpaceLocked(ctx.ActorID, ctx.PosX, ctx.PosY, bmSpaceWallsFromCtx(ctx), ctx.DynamicWater, ctx.Bounds, ctx.HasBuffFrom, ctx.BuffVersion)
}

// OnTargetDeath breaks Baymax's Space flight or R tether immediately if the targeted ally dies.
func (b *BaymaxBehavior) OnTargetDeath(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || victimID == 0 {
		return ActionResult{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	var res ActionResult
	if b.linkTargetID == victimID {
		endRes := b.endLinkLocked(ctx.ActorID, ctx.HasBuffFrom, ctx.BuffVersion)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
		res.BypassCooldown = true
		res.BypassMPCost = true
	}
	if (b.ready != nil && b.ready.targetID == victimID) || (b.dash != nil && b.dash.targetID == victimID) {
		intRes := b.interruptSpaceLocked(ctx.ActorID, ctx.PosX, ctx.PosY, bmSpaceWallsFromCtx(ctx), ctx.DynamicWater, ctx.Bounds, ctx.HasBuffFrom, ctx.BuffVersion)
		res.Moves = append(res.Moves, intRes.Moves...)
		res.Buffs = append(res.Buffs, intRes.Buffs...)
		res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
	}
	return res
}

// OnAllyTakeDamage immediately runs Quet Sinh Menh (347101) whenever a living allied combatant takes non-lethal damage.
func (b *BaymaxBehavior) OnAllyTakeDamage(ctx *ActorContext, victimID uint32, victimCamp uint8, damage int32, killed bool) ActionResult {
	if ctx == nil || killed || victimID == 0 || victimID == ctx.ActorID || victimCamp != ctx.Camp {
		return ActionResult{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.tryEmergencyLocked(ctx, b.now())
}

func (b *BaymaxBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	if ctx.Killed {
		b.dead = true
		b.epoch++
		b.form = nil
		var killRes ActionResult
		if b.ready != nil || b.dash != nil {
			intRes := b.interruptSpaceLocked(ctx.ActorID, ctx.PosX, ctx.PosY, bmSpaceWallsFromCtx(ctx), ctx.DynamicWater, ctx.Bounds, ctx.HasBuffFrom, ctx.BuffVersion)
			killRes.Moves = append(killRes.Moves, intRes.Moves...)
			killRes.Buffs = append(killRes.Buffs, intRes.Buffs...)
			killRes.SkillStops = append(killRes.SkillStops, intRes.SkillStops...)
		}
		if b.linkTargetID != 0 {
			endRes := b.endLinkLocked(ctx.ActorID, ctx.HasBuffFrom, ctx.BuffVersion)
			killRes.Buffs = append(killRes.Buffs, endRes.Buffs...)
			killRes.SlotSwaps = append(killRes.SlotSwaps, endRes.SlotSwaps...)
		}
		return killRes
	}
	return b.tryEmergencyLocked(ctx, now)
}

func (b *BaymaxBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	if nowMs <= 0 {
		nowMs = b.now()
	}

	var res ActionResult
	if !b.spawnBuffSent {
		b.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bmPassiveID,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if b.catchUpEChargesLocked(nowMs, ctx.CDRPct) {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      bmSkillE,
			HasCount:     true,
			Count:        int8(b.eCharges),
			NextChargeMS: uint64(b.eNextChargeMS),
		})
	}

	if b.dead || ctx.AttackerDead {
		return res
	}

	if emerRes := b.tryEmergencyLocked(ctx, nowMs); emerRes.HasEffects() {
		res.Heals = append(res.Heals, emerRes.Heals...)
		res.Buffs = append(res.Buffs, emerRes.Buffs...)
	}

	if b.ready != nil || b.dash != nil {
		slot2OK := ctx.CanCastSlot == nil || ctx.CanCastSlot(2)
		if !slot2OK || ctx.Stunned || ctx.SelfExiled {
			intRes := b.interruptSpaceLocked(ctx.ActorID, ctx.PosX, ctx.PosY, bmSpaceWallsFromCtx(ctx), ctx.DynamicWater, ctx.Bounds, ctx.HasBuffFrom, ctx.BuffVersion)
			res.Moves = append(res.Moves, intRes.Moves...)
			res.Buffs = append(res.Buffs, intRes.Buffs...)
			res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		}
	}

	if b.linkTargetID != 0 {
		linkValid := true
		if ctx.HasMP && ctx.MP <= 0 {
			linkValid = false
		}
		if linkValid && ctx.TargetGen != nil && ctx.TargetGen(b.linkTargetID) != b.linkTargetGen {
			linkValid = false
		}
		if linkValid && b.linkVerSet && ctx.HasBuffFrom != nil {
			if !ctx.HasBuffFrom(b.linkTargetID, bmBuffRLink, ctx.ActorID) ||
				(ctx.BuffVersion != nil && ctx.BuffVersion(b.linkTargetID, bmBuffRLink) != b.linkVer) {
				linkValid = false
			}
		}
		if linkValid && len(ctx.Actors) > 0 {
			if a, ok := bmFindActorSnapshot(ctx.Actors, b.linkTargetID); !ok || !a.Alive || math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) > bmRBreakRange {
				linkValid = false
			}
		}
		if !linkValid {
			endRes := b.endLinkLocked(ctx.ActorID, ctx.HasBuffFrom, ctx.BuffVersion)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
		} else if nowMs >= b.linkNextTickMS {
			b.linkNextTickMS += bmRTickMS
			if ctx.HasMP && ctx.MP < bmRTickMPCost {
				endRes := b.endLinkLocked(ctx.ActorID, ctx.HasBuffFrom, ctx.BuffVersion)
				res.Buffs = append(res.Buffs, endRes.Buffs...)
				res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			} else {
				res.MPGain -= bmRTickMPCost
				power := b.linkPower
				if power <= 0 {
					power = bmPhysAtk(0, ctx)
				}
				healAmt := int32(math.Round(power))
				res.Heals = append(res.Heals,
					HealEvent{TargetID: ctx.ActorID, Amount: healAmt},
					HealEvent{TargetID: b.linkTargetID, Amount: healAmt},
				)
				if ctx.HasMP && ctx.MP-bmRTickMPCost <= 0 {
					endRes := b.endLinkLocked(ctx.ActorID, ctx.HasBuffFrom, ctx.BuffVersion)
					res.Buffs = append(res.Buffs, endRes.Buffs...)
					res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
				}
			}
		}
	}

	if b.form != nil && b.epoch == b.form.ep {
		for b.form != nil && nowMs >= b.form.nextPulseMS {
			res.Skills = append(res.Skills, SkillEvent{
				Template: bmSkillForm,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:        "circle",
				Template:     bmSkillForm,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				Radius:       bmSpaceFormRadius,
				ExactCenter:  true,
				School:       "physical",
				RawOverride:  b.form.power * 0.5,
				PushTargets:  true,
				PushDist:     bmSpaceFormPush,
				PushRadial:   true,
				PushSpeed:    bmSpaceFormPushSpeed,
				PushMoveType: 1,
			})
			if b.form.nextPulseMS >= b.form.untilMS {
				b.form = nil
				break
			}
			b.form.nextPulseMS += bmSpaceFormPulseMS
		}
	}

	return res
}
