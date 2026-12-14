package game

import (
	"math"
	"sync"
	"time"
)

const (
	opTankID = uint32(10000062)

	// Basic attacks and passive (819010..819013, 8190101..116).
	opSkillBasic      = uint32(819010)
	opBasicRocket     = opSkillBasic
	opPassive         = uint32(819011)
	opSkillMelee1     = uint32(819012)
	opMeleeSwing1     = opSkillMelee1
	opSkillMelee2     = uint32(819013)
	opMeleeSwing2     = opSkillMelee2
	opBuffPassiveLock = uint32(8190113)
	opBuffMeleeTgl1   = uint32(8190114)
	opBuffMeleeTgl2   = uint32(8190115)
	opBuffMeleeFX     = uint32(8190116)

	// E: Bảo Vệ Tự Do (819021).
	opSkillE     = uint32(819021)
	opBuffESlow  = uint32(8190214) // -50% MS for 1500ms (garage.json & SkillTemplate 819021)
	opBuffESelf  = uint32(8190215) // Unstoppable: 1000ms on sword hit, 500ms on miss (garage.json)
	opBuffEDash  = uint32(8190221) // Dash collision state
	opBuffEKnock = uint32(8190222) // 1000ms knockup/stun on swept enemies

	// Space: Hiệp Sĩ Phán Xét (819031).
	opSkillSpace  = uint32(819031)
	opBuffSpSlow1 = uint32(8190313) // -50% MS (3000ms)
	opBuffSpSlow2 = uint32(8190317) // -50% EnergyAtk (3000ms)
	opBuffSpEnd   = uint32(8190321) // Form-end visual buff (1000ms)

	// R: Kiếm Phán Xét (819041).
	opSkillR      = uint32(819041)
	opObjSwordPre = uint32(8190411) // 500ms cast/travel marker
	opObjSword    = uint32(8190412) // 3000ms grounded Judgment Sword (garage.json)
	opBuffSwSelf  = uint32(8190421) // Self 50% DR (<=192px)
	opBuffSwAlly  = uint32(8190422) // Ally 25% DR (<=192px)
	opBuffSwSlow  = uint32(8190423) // Enemy 50% slow (<=192px)
)

const (
	opMaxRage          = int32(200)
	opRageDecayAmt     = int32(5)
	opRageDecayMS      = int64(600)
	opBasicRange       = float64(336)
	opBasicSpeed       = int16(560)
	opBasicLifeMS      = int64(600)
	opMeleeRadius      = float64(216)
	opERectLen         = float64(480)
	opERectHalfW       = float64(36)
	opESlowDurMS       = uint32(1500)
	opEDashHitSelfMS   = uint32(1000)
	opEDashMissSelfMS  = uint32(500)
	opEDashSpeed       = int16(960)
	opEKnockDurMS      = uint32(1000)
	opSpaceCost        = int32(100)
	opSpaceCDMS        = uint32(25000)
	opSpaceFormMS      = int64(8000)
	opSpaceRadius      = float64(216)
	opRRange           = float64(480)
	opRLandDelayMS     = int64(500)
	opRSwordStayMS     = int64(3000) // garage.json & SkillTemplate 819041: 3s post-land
	opRRadius          = float64(192)
	opRAuraPeriodMS    = int64(500)
	opRAuraBuffMS      = int64(550)
	opPassiveLockMS    = int64(6000)
)

var (
	opPassiveStartBuffs = []uint32{8190101, 8190102, 8190103, 8190104, 8190105, 8190106, 8190107}
	opFormBuffs         = []uint32{8190311, 8190312, 8190315, 8190316}
	opFormClearBuffs    = []uint32{8190311, 8190312, 8190315, 8190316, opBuffMeleeTgl1, opBuffMeleeTgl2}
)

type opTargetKey struct {
	id  uint32
	gen uint32
}

type opSwordZone struct {
	id         uint32
	preObjID   uint32
	landObjID  uint32
	x, y       int16
	spawnMS    int64
	landMS     int64
	nextAuraMS int64
	endMS      int64
	landed     bool
	actorID    uint32
	camp       uint8
	gen        uint64
}

type opDashState struct {
	actorID uint32
	camp    uint8
	startX  int16
	startY  int16
	prevX   int16
	prevY   int16
	destX   int16
	destY   int16
	startMS int64
	endMS   int64
	gen     uint64
	hit     map[uint32]bool
}

type opCooldownSnap struct {
	formActive bool
	formRemMS  int64
	decayRemMS int64
	procRem    map[opTargetKey]int64
}

// OptimusBehavior implements TankID 10000062 (Optimus Prime / OptimusActions).
type OptimusBehavior struct {
	mu                  sync.Mutex
	initialized         bool
	pendingSpawnBuffs   bool
	pendingRemoveObjIDs []uint32
	epoch               uint64
	dead                bool
	mp                  int32
	nextDecayMS         int64
	formActive          bool
	formEndMS           int64
	swingSkill          uint32
	cooldownFrozen      bool
	selfExiled          bool
	procLocks           map[opTargetKey]int64
	swords              []*opSwordZone
	nextSwordID         uint32
	dash                *opDashState
	nowFn               func() int64
}

var (
	_ SpawnResultBehavior    = (*OptimusBehavior)(nil)
	_ ControlBehavior        = (*OptimusBehavior)(nil)
	_ DeadTickBehavior       = (*OptimusBehavior)(nil)
	_ CooldownFreezeBehavior = (*OptimusBehavior)(nil)
)

func init() {
	RegisterTankBehavior(opTankID, func() ActorBehavior {
		return &OptimusBehavior{}
	})
}

func (o *OptimusBehavior) OnKill(_ *ActorContext, _ uint32) ActionResult {
	return ActionResult{}
}

func (o *OptimusBehavior) now() int64 {
	if o.nowFn != nil {
		return o.nowFn()
	}
	return time.Now().UnixMilli()
}

func (o *OptimusBehavior) tickNow(nowMs int64) int64 {
	if nowMs > 0 {
		return nowMs
	}
	return o.now()
}

func (o *OptimusBehavior) ensureInitLocked() {
	if !o.initialized {
		o.initialized = true
		o.swingSkill = opSkillMelee1
		o.procLocks = make(map[opTargetKey]int64)
	}
}

func (o *OptimusBehavior) resetCombatLocked(now int64, full bool) {
	o.initialized = true
	o.dead = false
	o.pendingSpawnBuffs = true
	o.mp = 0
	o.nextDecayMS = now + opRageDecayMS
	o.formActive = false
	o.formEndMS = 0
	o.swingSkill = opSkillMelee1
	o.cooldownFrozen = false
	o.selfExiled = false
	o.dash = nil
	if o.procLocks == nil || full {
		o.procLocks = make(map[opTargetKey]int64)
	}
	if full {
		for _, sw := range o.swords {
			if sw.preObjID != 0 {
				o.pendingRemoveObjIDs = append(o.pendingRemoveObjIDs, sw.preObjID)
			}
			if sw.landObjID != 0 {
				o.pendingRemoveObjIDs = append(o.pendingRemoveObjIDs, sw.landObjID)
			}
		}
		o.swords = nil
		o.nextSwordID = 0
	}
}

func (o *OptimusBehavior) OnSpawn(ctx *ActorContext) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.epoch++
	now := o.now()
	roundReset := ctx != nil && ctx.RoundReset
	full := o.epoch == 1 || roundReset
	o.resetCombatLocked(now, full)
}

func (o *OptimusBehavior) spawnPassiveBuffsLocked(actorID uint32) []BuffEvent {
	buffs := make([]BuffEvent, 0, len(opPassiveStartBuffs))
	for _, bid := range opPassiveStartBuffs {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
		})
	}
	return buffs
}

func (o *OptimusBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ensureInitLocked()
	o.pendingSpawnBuffs = false
	res := ActionResult{
		Buffs: o.spawnPassiveBuffsLocked(ctx.ActorID),
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             0,
			SkillID:            opSkillBasic,
			KeepServerCooldown: true,
		}},
	}
	if len(o.pendingRemoveObjIDs) > 0 {
		for _, id := range o.pendingRemoveObjIDs {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove:   true,
				ObjectID: id,
			})
		}
		o.pendingRemoveObjIDs = nil
	}
	return res
}

// addRageLocked adds delta Rage capped to [0, 200] and returns the applied change.
func (o *OptimusBehavior) addRageLocked(delta int32, now int64) int32 {
	if delta == 0 {
		return 0
	}
	prev := o.mp
	next := prev + delta
	if next > opMaxRage {
		next = opMaxRage
	} else if next < 0 {
		next = 0
	}
	o.mp = next
	if prev == 0 && next > 0 {
		o.nextDecayMS = now + opRageDecayMS
	}
	return next - prev
}

func opTargetGeneration(ctx *ActorContext, targetID uint32) uint32 {
	if ctx != nil && ctx.TargetGen != nil {
		return ctx.TargetGen(targetID)
	}
	return 0
}

func opPhysAtk(ctx *ActorContext) float64 {
	if ctx != nil && ctx.PhysAttack > 0 {
		return ctx.PhysAttack
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
		return ctx.Config.Combat.Attack
	}
	return 211
}

func isOpHardCC(buffTplID uint32) bool {
	if buffTplID == 0 {
		return true
	}
	tpl, ok := GetBuffTemplate(buffTplID)
	if !ok {
		return false
	}
	switch tpl.EffectType {
	case BuffEffectStun, BuffEffectConfuse, BuffEffectCharm, BuffEffectTaunt:
		return true
	}
	return false
}

func (o *OptimusBehavior) stopDashLocked(ctx *ActorContext, res *ActionResult) {
	if o.dash == nil {
		return
	}
	d := o.dash
	o.dash = nil
	if ctx != nil && res != nil {
		stopX, stopY := ClearTankLanding(ctx.Walls, d.startX, d.startY, ctx.PosX, ctx.PosY, ctx.Bounds)
		res.Moves = append(res.Moves, MoveEvent{
			TargetID: ctx.ActorID,
			DestX:    stopX,
			DestY:    stopY,
			Speed:    0,
			MoveType: 5,
		})
	}
}

func (o *OptimusBehavior) OnControl(ctx *ActorContext, _ uint32, buffTplID uint32) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ensureInitLocked()
	var res ActionResult
	if ctx != nil && ctx.Killed {
		o.dead = true
		o.stopDashLocked(ctx, &res)
		if o.formActive {
			endRes := o.endFormLocked(ctx.ActorID, ctx.CDRPct, false)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
		return res
	}
	if o.dash != nil && isOpHardCC(buffTplID) {
		o.stopDashLocked(ctx, &res)
	}
	return res
}

func (o *OptimusBehavior) HasDeadTickWork(nowMS int64) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.swords) > 0 || o.formActive || o.dash != nil
}

func (o *OptimusBehavior) SnapshotCooldowns(nowMS int64) interface{} {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cooldownFrozen = true
	now := o.tickNow(nowMS)
	snap := opCooldownSnap{
		formActive: o.formActive,
		procRem:    make(map[opTargetKey]int64),
	}
	if o.formActive && o.formEndMS > now {
		snap.formRemMS = o.formEndMS - now
	}
	if o.mp > 0 && o.nextDecayMS > now {
		snap.decayRemMS = o.nextDecayMS - now
	}
	for k, exp := range o.procLocks {
		if exp > now {
			snap.procRem[k] = exp - now
		}
	}
	return snap
}

func (o *OptimusBehavior) RestoreCooldowns(raw interface{}, nowMS int64) []CooldownEvent {
	snap, ok := raw.(opCooldownSnap)
	if !ok {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cooldownFrozen = false
	now := o.tickNow(nowMS)
	if o.formActive && snap.formActive {
		o.formEndMS = now + snap.formRemMS
	}
	if o.mp > 0 && snap.decayRemMS > 0 {
		o.nextDecayMS = now + snap.decayRemMS
	}
	o.procLocks = make(map[opTargetKey]int64, len(snap.procRem))
	for k, rem := range snap.procRem {
		o.procLocks[k] = now + rem
	}
	return nil
}

func (o *OptimusBehavior) skillHitRageCallbackLocked(epoch uint64) func(int) ActionResult {
	return func(hitCount int) ActionResult {
		if hitCount <= 0 {
			return ActionResult{}
		}
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.dead || o.epoch != epoch || o.cooldownFrozen || o.selfExiled {
			return ActionResult{}
		}
		gain := o.addRageLocked(int32(25*hitCount), o.now())
		if gain <= 0 {
			return ActionResult{}
		}
		return ActionResult{MPGain: gain}
	}
}

func (o *OptimusBehavior) makeMonsterDebuffCallback(buffIDs []uint32, durMS uint32) func([]uint32) ActionResult {
	if len(buffIDs) == 0 {
		return nil
	}
	return func(monIDs []uint32) ActionResult {
		if len(monIDs) == 0 {
			return ActionResult{}
		}
		buffs := make([]BuffEvent, 0, len(monIDs)*len(buffIDs))
		for _, mid := range monIDs {
			for _, bid := range buffIDs {
				buffs = append(buffs, BuffEvent{
					TargetID:       mid,
					TemplateID:     bid,
					InstID:         bid,
					Stacks:         1,
					DurationMS:     durMS,
					AllowNPCTarget: true,
				})
			}
		}
		return ActionResult{Buffs: buffs}
	}
}

func (o *OptimusBehavior) tryTriggerPassiveLocked(targetID uint32, targetGen uint32, preHP int32, now int64, skipNPCs bool) ([]BuffEvent, []AreaHitEvent) {
	if preHP <= 0 {
		return nil, nil
	}
	key := opTargetKey{id: targetID, gen: targetGen}
	if o.procLocks == nil {
		o.procLocks = make(map[opTargetKey]int64)
	}
	if o.procLocks[key] > now {
		return nil, nil
	}
	o.procLocks[key] = now + opPassiveLockMS
	trueRaw := float64(preHP) * 0.10
	buffs := []BuffEvent{{
		TargetID:       targetID,
		TemplateID:     opBuffPassiveLock,
		InstID:         opBuffPassiveLock,
		Stacks:         1,
		DurationMS:     uint32(opPassiveLockMS),
		AllowNPCTarget: !skipNPCs,
	}}
	areas := []AreaHitEvent{{
		Template:     opPassive,
		TargetID:     targetID,
		School:       "true",
		NoDamage:     true,
		Basic:        true,
		SkipNPCs:     skipNPCs,
		ExtraTrueRaw: trueRaw,
	}}
	return buffs, areas
}

func (o *OptimusBehavior) meleeHitCallbackLocked(ctx *ActorContext, tpl uint32, epoch uint64, preHPMap map[uint32]int32, skipNPCs bool) func([]uint32) ActionResult {
	return func(hitIDs []uint32) ActionResult {
		if len(hitIDs) == 0 {
			return ActionResult{}
		}
		o.mu.Lock()
		defer o.mu.Unlock()
		if o.dead || o.epoch != epoch || o.cooldownFrozen || o.selfExiled {
			return ActionResult{}
		}
		now := o.now()
		gain := o.addRageLocked(int32(5*len(hitIDs)), now)
		var out ActionResult
		out.MPGain = gain
		for _, tid := range hitIDs {
			if skipNPCs {
				// Keep 8190116 melee hit VFX on NPC monsters too (player targets receive it via OnHitBuffs).
			} else {
				out.Buffs = append(out.Buffs, BuffEvent{
					TargetID:       tid,
					TemplateID:     opBuffMeleeFX,
					InstID:         opBuffMeleeFX,
					Stacks:         1,
					DurationMS:     410,
					AllowNPCTarget: true,
				})
			}
			tGen := opTargetGeneration(ctx, tid)
			if !skipNPCs {
				tGen = 0
			}
			if preHP, ok := preHPMap[tid]; ok && preHP > 0 {
				pb, pa := o.tryTriggerPassiveLocked(tid, tGen, preHP, now, skipNPCs)
				out.Buffs = append(out.Buffs, pb...)
				out.AreaHits = append(out.AreaHits, pa...)
			}
		}
		_ = tpl
		return out
	}
}

func (o *OptimusBehavior) findSwordInStripLocked(startX, startY, aimX, aimY int16, now int64) *opSwordZone {
	dxAim := float64(aimX - startX)
	dyAim := float64(aimY - startY)
	aimLen := math.Hypot(dxAim, dyAim)
	if aimLen <= 0 {
		return nil
	}
	ux, uy := dxAim/aimLen, dyAim/aimLen
	var best *opSwordZone
	bestDist := math.MaxFloat64
	for _, sw := range o.swords {
		if sw.gen != o.epoch || now >= sw.endMS {
			continue
		}
		dx := float64(sw.x - startX)
		dy := float64(sw.y - startY)
		along := dx*ux + dy*uy
		side := math.Abs(-dx*uy + dy*ux)
		if along >= 0 && along <= float64(opERectLen) && side <= float64(opERectHalfW) {
			d := math.Hypot(dx, dy)
			if d < bestDist {
				bestDist = d
				best = sw
			}
		}
	}
	return best
}

func (o *OptimusBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.AttackerDead || ctx.SelfExiled {
		return ActionResult{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ensureInitLocked()
	if o.dead {
		return ActionResult{}
	}
	now := o.now()
	if ctx.HasMP {
		o.mp = ctx.MP
	}
	fireCD := BasicFireCooldownMS(ctx)

	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		if o.formActive && now < o.formEndMS {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(opMeleeRadius), false)
			skill := o.swingSkill
			if skill != opSkillMelee1 && skill != opSkillMelee2 {
				skill = opSkillMelee1
			}
			if skill == opSkillMelee1 {
				o.swingSkill = opSkillMelee2
			} else {
				o.swingSkill = opSkillMelee1
			}
			preActors := make(map[uint32]int32, len(ctx.Actors))
			for _, a := range ctx.Actors {
				if a.Alive && a.Camp != ctx.Camp && a.ID != ctx.ActorID {
					preActors[a.ID] = a.HP
				}
			}
			preNPCs := make(map[uint32]int32, len(ctx.NPCs))
			for _, n := range ctx.NPCs {
				if n.Alive && n.IsCombatTarget && (n.Camp == 0 || n.Camp != ctx.Camp) {
					preNPCs[n.ID] = n.HP
				}
			}
			return ActionResult{
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:             0,
					SkillID:            o.swingSkill,
					KeepServerCooldown: true,
				}},
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       o.swingSkill,
					CooldownMS:    fireCD,
					ExactCooldown: true,
				}},
				Skills: []SkillEvent{{
					Template: skill,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    tx,
					DestY:    ty,
				}},
				AreaHits: []AreaHitEvent{{
					Template:                 skill,
					Shape:                    "cone",
					StartX:                   ctx.PosX,
					StartY:                   ctx.PosY,
					DestX:                    tx,
					DestY:                    ty,
					Radius:                   opMeleeRadius,
					AngleDeg:                 180,
					School:                   "true",
					DamageMult:               1.0,
					RawOverride:              opPhysAtk(ctx),
					Basic:                    true,
					ExactCenter:              true,
					RequireHPLossForCallback: true,
					OnHitBuffs:               []uint32{opBuffMeleeFX},
					OnAreaHitTargets:         o.meleeHitCallbackLocked(ctx, skill, o.epoch, preActors, true),
					OnAreaHitMonsters:        o.meleeHitCallbackLocked(ctx, skill, o.epoch, preNPCs, false),
				}},
			}
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(opBasicRange), true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       opSkillBasic,
				CooldownMS:    fireCD,
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:         opSkillBasic,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            tx,
				DestY:            ty,
				Speed:            opBasicSpeed,
				LifeMS:           opBasicLifeMS,
				DamageMult:       1.0,
				School:           "physical",
				Basic:            true,
				EmitNPCBulletHit: true,
			}},
		}

	case 1:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(opERectLen), false)
		hitSword := o.findSwordInStripLocked(ctx.PosX, ctx.PosY, tx, ty, now)

		// garage.json 819021: Unstoppable 1000ms on sword hit, 500ms on miss.
		selfImmuneDur := opEDashMissSelfMS
		if hitSword != nil {
			selfImmuneDur = opEDashHitSelfMS
		}
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    opSkillE,
				CooldownMS: 6000,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: opBuffESelf,
				InstID:     opBuffESelf,
				Stacks:     1,
				DurationMS: selfImmuneDur,
			}},
			Skills: []SkillEvent{{
				Template: opSkillE,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Template:               opSkillE,
				Shape:                  "rect",
				StartX:                 ctx.PosX,
				StartY:                 ctx.PosY,
				DestX:                  tx,
				DestY:                  ty,
				Radius:                 opERectLen,
				HalfWidth:              opERectHalfW,
				School:                 "physical",
				DamageMult:             1.46,
				ExactCenter:            true,
				CountNPCHitsInCallback: true,
				OnHitBuffs:             []uint32{opBuffESlow},
				OnAreaHitHPLoss:        o.skillHitRageCallbackLocked(o.epoch),
				OnAreaHitMonsters:      o.makeMonsterDebuffCallback([]uint32{opBuffESlow}, opESlowDurMS),
			}},
		}

		if hitSword != nil {
			dashX, dashY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, hitSword.x, hitSword.y, ctx.Bounds)
			dist := math.Hypot(float64(dashX-ctx.PosX), float64(dashY-ctx.PosY))
			if dist <= 1 {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: opBuffEDash,
					InstID:     opBuffEDash,
					Stacks:     1,
					DurationMS: 50,
				})
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Template:               opSkillE,
					Shape:                  "circle",
					StartX:                 ctx.PosX,
					StartY:                 ctx.PosY,
					DestX:                  ctx.PosX,
					DestY:                  ctx.PosY,
					Radius:                 HitboxRadius,
					School:                 "physical",
					DamageMult:             1.96,
					ExactCenter:            true,
					CountNPCHitsInCallback: true,
					OnHitBuffs:             []uint32{opBuffEKnock},
					OnAreaHitHPLoss:        o.skillHitRageCallbackLocked(o.epoch),
					OnAreaHitMonsters:      o.makeMonsterDebuffCallback([]uint32{opBuffEKnock}, opEKnockDurMS),
				})
			} else {
				effSpeed := GetGamePace().ScaleDashSpeed(opEDashSpeed)
				if effSpeed <= 0 {
					effSpeed = opEDashSpeed
				}
				scaledDur := int64(math.Round(dist * 1000.0 / float64(effSpeed)))
				if scaledDur < 50 {
					scaledDur = 50
				}
				o.dash = &opDashState{
					actorID: ctx.ActorID,
					camp:    ctx.Camp,
					startX:  ctx.PosX,
					startY:  ctx.PosY,
					prevX:   ctx.PosX,
					prevY:   ctx.PosY,
					destX:   dashX,
					destY:   dashY,
					startMS: now,
					endMS:   now + scaledDur,
					gen:     o.epoch,
					hit:     make(map[uint32]bool),
				}
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: ctx.ActorID,
					DestX:    dashX,
					DestY:    dashY,
					Speed:    opEDashSpeed,
					MoveType: 3,
				})
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: opBuffEDash,
					InstID:     opBuffEDash,
					Stacks:     1,
					DurationMS: uint32(scaledDur),
				})
			}
		}
		return res

	case 2:
		if o.formActive || o.mp < opSpaceCost {
			return ActionResult{}
		}
		o.mp -= opSpaceCost
		o.formActive = true
		o.formEndMS = now + opSpaceFormMS
		o.swingSkill = opSkillMelee1

		// When called via dispatch (HasMP=true), executeActorSkillEx:281 already deducted cfg.Skills[1].MPCost (100)
		// BEFORE dispatchActionResult & AreaHits so Rage gained on hit (+25/target) adds cleanly AFTER -100.
		var mpDelta int32
		if !ctx.HasMP {
			mpDelta = -opSpaceCost
		}
		res := ActionResult{
			MPGain: mpDelta,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             0,
				SkillID:            opSkillMelee1,
				PreserveCooldown:   true,
				KeepServerCooldown: true,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        2,
				SkillID:       opSkillSpace,
				CooldownMS:    0,
				ClearCooldown: true,
				ServerOnly:    true,
			}},
			Skills: []SkillEvent{{
				Template: opSkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Template:               opSkillSpace,
				Shape:                  "circle",
				StartX:                 ctx.PosX,
				StartY:                 ctx.PosY,
				DestX:                  ctx.PosX,
				DestY:                  ctx.PosY,
				Radius:                 opSpaceRadius,
				School:                 "physical",
				DamageMult:             3.37,
				EdgeFalloff:            0.5,
				ExactCenter:            true,
				CountNPCHitsInCallback: true,
				OnHitBuffs:             []uint32{opBuffSpSlow1, opBuffSpSlow2},
				OnAreaHitHPLoss:        o.skillHitRageCallbackLocked(o.epoch),
				OnAreaHitMonsters:      o.makeMonsterDebuffCallback([]uint32{opBuffSpSlow1, opBuffSpSlow2}, 3000),
			}},
		}
		for _, bid := range opFormBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: uint32(opSpaceFormMS),
			})
		}
		return res

	case 3, 10:
		if !inBoundsForTank(destX, destY, ctx.Bounds) {
			return ActionResult{}
		}
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > opRRange+1.0 {
			return ActionResult{}
		}
		o.nextSwordID++
		sw := &opSwordZone{
			id:         o.nextSwordID,
			x:          destX,
			y:          destY,
			spawnMS:    now,
			landMS:     now + opRLandDelayMS,
			nextAuraMS: now + opRLandDelayMS,
			endMS:      now + opRLandDelayMS + opRSwordStayMS,
			actorID:    ctx.ActorID,
			camp:       ctx.Camp,
			gen:        o.epoch,
		}
		o.swords = append(o.swords, sw)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    opSkillR,
				CooldownMS: 8000,
			}},
			Objects: []ObjectEvent{{
				SkipAutoRemove:     true,
				AllowWhenOwnerDead: true,
				Template:           opObjSwordPre,
				PosX:               destX,
				PosY:               destY,
				OwnerID:            ctx.ActorID,
				Camp:               ctx.Camp,
				LifeMS:             int(opRLandDelayMS),
				OnSpawned: func(id uint32) {
					o.mu.Lock()
					defer o.mu.Unlock()
					sw.preObjID = id
				},
			}},
			Skills: []SkillEvent{{
				Template: opSkillR,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
		}
	}
	return ActionResult{}
}

func (o *OptimusBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil || template != opSkillBasic || targetID == 0 {
		return ActionResult{}
	}
	if ctx.NonTankTarget && !ctx.NonTankMonster {
		return ActionResult{}
	}
	if ctx.ShieldBlocked || (ctx.HasHPLoss && ctx.HPLoss <= 0) {
		return ActionResult{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	now := o.now()

	var res ActionResult
	if !o.dead && !ctx.AttackerDead && !ctx.SelfExiled {
		if gain := o.addRageLocked(5, now); gain != 0 {
			res.MPGain = gain
		}
	}
	tGen := uint32(0)
	if !ctx.NonTankTarget {
		tGen = opTargetGeneration(ctx, targetID)
	}
	pb, pa := o.tryTriggerPassiveLocked(targetID, tGen, ctx.TargetPreHP, now, !ctx.NonTankMonster)
	res.Buffs = append(res.Buffs, pb...)
	res.AreaHits = append(res.AreaHits, pa...)
	return res
}

func (o *OptimusBehavior) endFormLocked(actorID uint32, cdrPct float64, applyEndBuff bool) ActionResult {
	if !o.formActive {
		return ActionResult{}
	}
	o.formActive = false
	o.formEndMS = 0
	o.swingSkill = opSkillMelee1

	var buffs []BuffEvent
	if applyEndBuff {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: opBuffSpEnd,
			InstID:     opBuffSpEnd,
			Stacks:     1,
			DurationMS: 1000,
		})
	}
	for _, bid := range opFormClearBuffs {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: bid,
			InstID:     bid,
			Remove:     true,
		})
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             0,
			SkillID:            opSkillBasic,
			PreserveCooldown:   true,
			KeepServerCooldown: true,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:        2,
			SkillID:       opSkillSpace,
			CooldownMS:    ScaleCooldownMS(opSpaceCDMS, cdrPct),
			ExactCooldown: true,
		}},
		Buffs: buffs,
	}
}

func (o *OptimusBehavior) OnTakeDamage(ctx *ActorContext, _ uint32, damage int32, _ bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ensureInitLocked()
	if ctx.Killed {
		o.dead = true
		var res ActionResult
		o.stopDashLocked(ctx, &res)
		if o.formActive {
			endRes := o.endFormLocked(ctx.ActorID, ctx.CDRPct, false)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
		return res
	}
	if ctx.AttackerDead || ctx.SelfExiled || o.dead || damage <= 0 || (ctx.HasHPLoss && ctx.HPLoss <= 0) {
		return ActionResult{}
	}
	now := o.now()
	if ctx.HasMP {
		o.mp = ctx.MP
	}
	gain := o.addRageLocked(5, now)
	if gain <= 0 {
		return ActionResult{}
	}
	return ActionResult{MPGain: gain}
}

func (o *OptimusBehavior) tickDashLocked(ctx *ActorContext, now int64, res *ActionResult) {
	d := o.dash
	if d == nil {
		return
	}
	if o.dead || ctx.AttackerDead || d.gen != o.epoch {
		o.stopDashLocked(ctx, res)
		return
	}
	curX, curY := ctx.PosX, ctx.PosY
	for _, a := range ctx.Actors {
		if !a.Alive || a.Camp == d.camp || a.ID == d.actorID || a.Untargetable || d.hit[a.ID] {
			continue
		}
		if hit, _ := SegmentCircleContact(float64(d.prevX), float64(d.prevY), float64(curX), float64(curY), float64(a.X), float64(a.Y), HitboxRadius); hit {
			d.hit[a.ID] = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Template:        opSkillE,
				TargetID:        a.ID,
				School:          "physical",
				DamageMult:      1.96,
				SkipNPCs:        true,
				OnHitBuffs:      []uint32{opBuffEKnock},
				OnAreaHitHPLoss: o.skillHitRageCallbackLocked(d.gen),
			})
		}
	}
	for _, n := range ctx.NPCs {
		if !n.Alive || n.Untargetable || !n.IsCombatTarget || n.IsStructure || (n.Camp != 0 && n.Camp == d.camp) || d.hit[n.ID] {
			continue
		}
		if hit, _ := SegmentCircleContact(float64(d.prevX), float64(d.prevY), float64(curX), float64(curY), float64(n.X), float64(n.Y), HitboxRadius); hit {
			d.hit[n.ID] = true
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Template:               opSkillE,
				TargetID:               n.ID,
				School:                 "physical",
				DamageMult:             1.96,
				CountNPCHitsInCallback: true,
				OnAreaHitHPLoss:        o.skillHitRageCallbackLocked(d.gen),
				OnAreaHitMonsters:      o.makeMonsterDebuffCallback([]uint32{opBuffEKnock}, opEKnockDurMS),
			})
		}
	}
	d.prevX, d.prevY = curX, curY
	if now >= d.endMS || (curX == d.destX && curY == d.destY) {
		o.dash = nil
	}
}

func (o *OptimusBehavior) tickSwordsLocked(ctx *ActorContext, now int64, res *ActionResult) {
	kept := o.swords[:0]
	for _, sw := range o.swords {
		if !sw.landed && now >= sw.landMS {
			sw.landed = true
			if sw.preObjID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:   true,
					ObjectID: sw.preObjID,
				})
				sw.preObjID = 0
			}
			remainLife := sw.endMS - sw.landMS
			if remainLife < opRSwordStayMS {
				remainLife = opRSwordStayMS
			}
			res.Objects = append(res.Objects, ObjectEvent{
				AllowWhenOwnerDead: true,
				Template:           opObjSword,
				PosX:               sw.x,
				PosY:               sw.y,
				OwnerID:            sw.actorID,
				Camp:               sw.camp,
				LifeMS:             int(remainLife),
				OnSpawned: func(id uint32) {
					o.mu.Lock()
					defer o.mu.Unlock()
					sw.landObjID = id
				},
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Template:               opSkillR,
				Shape:                  "circle",
				StartX:                 sw.x,
				StartY:                 sw.y,
				DestX:                  sw.x,
				DestY:                  sw.y,
				Radius:                 opRRadius,
				School:                 "physical",
				DamageMult:             1.88,
				ExactCenter:            true,
				CountNPCHitsInCallback: true,
				OnAreaHitHPLoss:        o.skillHitRageCallbackLocked(sw.gen),
			})
		}
		if sw.landed && now < sw.endMS && now >= sw.nextAuraMS {
			rem := sw.endMS - now
			dur := opRAuraBuffMS
			if rem < dur {
				dur = rem
			}
			if dur > 0 {
				durU := uint32(dur)
				if !o.dead && !ctx.AttackerDead && !ctx.SelfExiled && sw.gen == o.epoch &&
					math.Hypot(float64(ctx.PosX-sw.x), float64(ctx.PosY-sw.y)) <= float64(opRRadius) {
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID:   sw.actorID,
						TemplateID: opBuffSwSelf,
						InstID:     opBuffSwSelf,
						Stacks:     1,
						DurationMS: durU,
					})
				}
				for _, a := range ctx.Actors {
					if !a.Alive || a.Untargetable || a.ID == sw.actorID {
						continue
					}
					if math.Hypot(float64(a.X-sw.x), float64(a.Y-sw.y)) > float64(opRRadius) {
						continue
					}
					if a.Camp == sw.camp {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:   a.ID,
							TemplateID: opBuffSwAlly,
							InstID:     opBuffSwAlly,
							Stacks:     1,
							DurationMS: durU,
						})
					} else {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:   a.ID,
							TemplateID: opBuffSwSlow,
							InstID:     opBuffSwSlow,
							Stacks:     1,
							DurationMS: durU,
						})
					}
				}
				for _, n := range ctx.NPCs {
					if !n.Alive || n.Untargetable || !n.IsCombatTarget {
						continue
					}
					if math.Hypot(float64(n.X-sw.x), float64(n.Y-sw.y)) > float64(opRRadius) {
						continue
					}
					if n.Camp == sw.camp {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:       n.ID,
							TemplateID:     opBuffSwAlly,
							InstID:         opBuffSwAlly,
							Stacks:         1,
							DurationMS:     durU,
							AllowNPCTarget: true,
						})
					} else {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:       n.ID,
							TemplateID:     opBuffSwSlow,
							InstID:         opBuffSwSlow,
							Stacks:         1,
							DurationMS:     durU,
							AllowNPCTarget: true,
						})
					}
				}
			}
			for sw.nextAuraMS <= now {
				sw.nextAuraMS += opRAuraPeriodMS
			}
		}
		if now < sw.endMS {
			kept = append(kept, sw)
		}
	}
	o.swords = kept
}

func (o *OptimusBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	o.ensureInitLocked()
	o.selfExiled = ctx.SelfExiled
	now := o.tickNow(nowMs)
	if ctx.HasMP {
		o.mp = ctx.MP
	}

	var res ActionResult
	if o.pendingSpawnBuffs && !o.dead && !ctx.AttackerDead {
		o.pendingSpawnBuffs = false
		res.Buffs = append(res.Buffs, o.spawnPassiveBuffsLocked(ctx.ActorID)...)
	}
	if ctx.AttackerDead {
		o.dead = true
		o.stopDashLocked(ctx, &res)
		if o.formActive {
			endRes := o.endFormLocked(ctx.ActorID, ctx.CDRPct, false)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
	}
	if !o.dead && !ctx.AttackerDead && !o.cooldownFrozen && !ctx.SelfExiled {
		o.tickDashLocked(ctx, now, &res)
		if o.formActive && now >= o.formEndMS {
			endRes := o.endFormLocked(ctx.ActorID, ctx.CDRPct, true)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
	}
	o.tickSwordsLocked(ctx, now, &res)

	if !o.dead && !ctx.AttackerDead && !o.cooldownFrozen && !ctx.SelfExiled {
		if o.mp > 0 {
			if o.nextDecayMS == 0 {
				o.nextDecayMS = now + opRageDecayMS
			}
			var decayTotal int32
			for o.mp > 0 && now >= o.nextDecayMS {
				step := opRageDecayAmt
				if o.mp < step {
					step = o.mp
				}
				o.mp -= step
				decayTotal -= step
				o.nextDecayMS += opRageDecayMS
			}
			if decayTotal < 0 {
				res.MPGain += decayTotal
			}
		} else {
			o.nextDecayMS = now + opRageDecayMS
		}
	}
	return res
}
