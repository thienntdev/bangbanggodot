package game

import (
	"math"
	"sync"
	"time"
)

const (
	pumpkinTankID uint32 = 10000052

	// Skill IDs
	pumpkinBasicID      uint32 = 327100 // Đầu Bí Ngô (1.0x energy, 480px fixed)
	pumpkinPassiveID    uint32 = 327101 // Tà Linh Nhập Thể
	pumpkinGhostAtkID   uint32 = 327112 // Đòn đánh thường U Linh (0.50x energy, 96px)
	pumpkinGhostDieID   uint32 = 327121 // U Linh tan biến (1.50x energy, 168px)
	pumpkinSkillEID     uint32 = 327201 // Bí Ngô Ma Trơi
	pumpkinTrapHitID    uint32 = 327211 // Sát thương bẫy bí ngô (2.15x energy)
	pumpkinSkillSpaceID uint32 = 327301 // Vua U Linh
	pumpkinSkillRID     uint32 = 327401 // Đại Quân U Linh
	pumpkinRBulletID    uint32 = 327411 // Đạn U Linh (0.65x energy)

	// Buff IDs
	pumpkinBuffSpawn      uint32 = 327102
	pumpkinBuffGhostSlow  uint32 = 327113
	pumpkinBuffGhostDecay uint32 = 327122
	pumpkinBuffEPush      uint32 = 327213
	pumpkinBuffECollide   uint32 = 327214
	pumpkinBuffEAllyInvul uint32 = 327222
	pumpkinBuffEStunSelf  uint32 = 327231
	pumpkinBuffEStunOther uint32 = 327232
	pumpkinBuffSpaceStun  uint32 = 327302
	pumpkinBuffRActive    uint32 = 327401
	pumpkinBuffRLock      uint32 = 327402

	// Scene / NPC Template IDs
	pumpkinNPCGhost  uint32 = 20001
	pumpkinObjTrap   uint32 = 327201
	pumpkinObjPortal uint32 = 327303

	// Tuning & Geometry
	pumpkinBasicRange         int16   = 480
	pumpkinBasicSpeed         int16   = 600
	pumpkinBasicLifeMS        int64   = 850
	pumpkinGhostHPPct         float64 = 0.50
	pumpkinGhostDecayPerSec   float64 = 0.125
	pumpkinGhostThinkMS       int64   = 100
	pumpkinGhostSpeed         int16   = 150
	pumpkinGhostMeleeRange    float64 = 96.0
	pumpkinGhostMeleeCDMS     int64   = 1500
	pumpkinGhostDieRadius     float64 = 168.0
	pumpkinGhostDieMult       float64 = 1.50
	pumpkinGhostMeleeMult     float64 = 0.50
	pumpkinEMaxCharges        int8    = 2
	pumpkinEChargeCDMS        uint32  = 8000
	pumpkinEGapCDMS           uint32  = 4000
	pumpkinERange             float64 = 480.0
	pumpkinELobSpeed          int16   = 800
	pumpkinETrapLifeMS        int64   = 45000
	pumpkinETrapPollMS        int64   = 50
	pumpkinETrapRadius        float64 = 96.0
	pumpkinEAllyHealMult      float64 = 1.27
	pumpkinEDmgMult           float64 = 2.15
	pumpkinEPushDist          float64 = 240.0
	pumpkinEPushSpeed         int16   = 480
	pumpkinEPushStepMS        int     = 20
	pumpkinECollideRadius     float64 = 72.0
	pumpkinSpaceWindupMS      int     = 500
	pumpkinSpaceRange         int16   = 960
	pumpkinSpaceSpeed         int16   = 192
	pumpkinSpaceLifeMS        int64   = 5000
	pumpkinSpaceBlastRadius   float64 = 192.0
	pumpkinSpaceMinMult       float64 = 1.11
	pumpkinSpaceMaxMult       float64 = 7.77
	pumpkinSpaceCDMS          uint32  = 30000
	pumpkinSpaceStunMS        uint32  = 1500
	pumpkinPortalSpawns       int     = 6
	pumpkinPortalIntervalMS   int64   = 1000
	pumpkinRTotalWaves        int     = 10
	pumpkinRWaveIntervalMS    int64   = 500
	pumpkinRRange             float64 = 600.0
	pumpkinRSpeed             int16   = 300
	pumpkinRLifeMS            int64   = 6000
	pumpkinRDmgMult           float64 = 0.65
	pumpkinRHealMissingPct    float64 = 0.05
	pumpkinRCooldownMS        uint32  = 10000
)

type pumpkinTrap struct {
	objID   uint32
	x       int16
	y       int16
	aimX    int16
	aimY    int16
	power   float64
	endAt   int64
	nextAt  int64
	expired bool
}

type pumpkinGhost struct {
	id           uint32
	x            int16
	y            int16
	moveDestX    int16
	moveDestY    int16
	moving       bool
	seenAlive    bool
	nextThinkAt  int64
	lastAttackAt int64
	moveRefresh  int64
	lastSpeed    int16
	exploded     bool
}

type pumpkinPortal struct {
	objID       uint32
	x           int16
	y           int16
	spawned     int
	nextSpawnAt int64
	maxHP       int32
	physArmor   int32
	energyArmor int32
}

type pumpkinPush struct {
	targetID  uint32
	targetGen uint32
	startX    int16
	startY    int16
	destX     int16
	destY     int16
	startAt   int64
	endAt     int64
	hitWall   bool
	cancelled bool
}

type pumpkinSpaceWindup struct {
	gen     uint32
	seq     uint64
	targetX int16
	targetY int16
	dirX    int16
	dirY    int16
}

type pumpkinRState struct {
	gen        uint32
	wavesLeft  int
	nextWaveAt int64
}

type pumpkinCooldownSnap struct {
	eCount  int8
	eRemMS  int64
	gapRem  int64
}

// PumpkinBehavior implements Bí Ngô Vương (10000052).
type PumpkinBehavior struct {
	DefaultBehavior
	mu             sync.Mutex
	inited         bool
	dead           bool
	cooldownFrozen bool
	spawnGen       uint32
	eCount         int8
	eNextChargeMS  int64
	eGapEndMS      int64
	traps          []*pumpkinTrap
	ghosts         []*pumpkinGhost
	portals        []*pumpkinPortal
	spaceSeq       uint64
	spaceWindup    *pumpkinSpaceWindup
	rState         *pumpkinRState
	nowFn          func() int64
}

var (
	_ SpawnResultBehavior    = (*PumpkinBehavior)(nil)
	_ TargetDeathBehavior    = (*PumpkinBehavior)(nil)
	_ ControlBehavior        = (*PumpkinBehavior)(nil)
	_ DeadTickBehavior       = (*PumpkinBehavior)(nil)
	_ MoveLockable           = (*PumpkinBehavior)(nil)
	_ CooldownFreezeBehavior = (*PumpkinBehavior)(nil)
)

func init() {
	RegisterTankBehavior(pumpkinTankID, func() ActorBehavior {
		return &PumpkinBehavior{}
	})
}

func (p *PumpkinBehavior) ensureInitLocked() {
	if !p.inited {
		p.inited = true
		p.eCount = pumpkinEMaxCharges
	}
	if p.nowFn == nil {
		p.nowFn = func() int64 { return time.Now().UnixMilli() }
	}
}

func (p *PumpkinBehavior) now() int64 {
	if p.nowFn != nil {
		return p.nowFn()
	}
	return time.Now().UnixMilli()
}

func (p *PumpkinBehavior) HasDeadTickWork(nowMS int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.traps) > 0 || len(p.ghosts) > 0 || len(p.portals) > 0
}

func (p *PumpkinBehavior) IsMoveLocked(nowMS int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.dead && p.spaceWindup != nil
}

func (p *PumpkinBehavior) SnapshotCooldowns(nowMS int64) interface{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	p.cooldownFrozen = true
	var eRem, gapRem int64
	if p.eNextChargeMS > nowMS {
		eRem = p.eNextChargeMS - nowMS
	}
	if p.eGapEndMS > nowMS {
		gapRem = p.eGapEndMS - nowMS
	}
	return pumpkinCooldownSnap{
		eCount: p.eCount,
		eRemMS: eRem,
		gapRem: gapRem,
	}
}

func (p *PumpkinBehavior) RestoreCooldowns(snap interface{}, nowMS int64) []CooldownEvent {
	s, ok := snap.(pumpkinCooldownSnap)
	if !ok {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	p.cooldownFrozen = false
	p.eCount = s.eCount
	if s.eRemMS > 0 {
		p.eNextChargeMS = nowMS + s.eRemMS
	} else {
		p.eNextChargeMS = 0
	}
	if s.gapRem > 0 {
		p.eGapEndMS = nowMS + s.gapRem
	} else {
		p.eGapEndMS = 0
	}
	return []CooldownEvent{p.eCooldownEventLocked(nowMS)}
}

func (p *PumpkinBehavior) catchUpChargeLocked(nowMS int64, cdrPct float64) bool {
	if p.cooldownFrozen || p.eNextChargeMS == 0 {
		return false
	}
	step := int64(ScaleCooldownMS(pumpkinEChargeCDMS, cdrPct))
	if step <= 0 {
		step = int64(pumpkinEChargeCDMS)
	}
	changed := false
	for p.eNextChargeMS != 0 && p.eNextChargeMS <= nowMS {
		if p.eCount < pumpkinEMaxCharges {
			p.eCount++
			changed = true
		}
		if p.eCount < pumpkinEMaxCharges {
			p.eNextChargeMS += step
		} else {
			p.eNextChargeMS = 0
		}
	}
	return changed
}

func (p *PumpkinBehavior) eCooldownEventLocked(nowMS int64) CooldownEvent {
	var cdMS uint32
	if p.eCount > 0 {
		if p.eGapEndMS > nowMS {
			cdMS = uint32(p.eGapEndMS - nowMS)
		}
	} else if p.eNextChargeMS > nowMS {
		cdMS = uint32(p.eNextChargeMS - nowMS)
	}
	return CooldownEvent{
		SlotNo:        1,
		SkillID:       pumpkinSkillEID,
		CooldownMS:    cdMS,
		ExactCooldown: true,
		ClearCooldown: p.eCount > 0 && cdMS == 0,
		HasCount:      true,
		Count:         p.eCount,
		NextChargeMS:  uint64(p.eNextChargeMS),
	}
}

func pumpkinEffectiveStats(ctx *ActorContext) (maxHP, physArmor, energyArmor int32, energyAtk float64) {
	maxHP = 2400
	physArmor = 155
	energyArmor = 180
	energyAtk = 263
	if ctx == nil {
		return
	}
	if ctx.Config != nil {
		if ctx.Config.HP > 0 {
			maxHP = ctx.Config.HP
		}
		if ctx.Config.Combat.Armor > 0 {
			physArmor = int32(math.Round(ctx.Config.Combat.Armor))
		}
		if ctx.Config.Combat.EnergyDef > 0 {
			energyArmor = int32(math.Round(ctx.Config.Combat.EnergyDef))
		}
		if ctx.Config.Combat.EnergyAtk > 0 {
			energyAtk = ctx.Config.Combat.EnergyAtk
		}
	}
	if ctx.MaxHP > 0 {
		maxHP = ctx.MaxHP
	}
	if ctx.PhysArmor > 0 {
		physArmor = int32(math.Round(ctx.PhysArmor))
	}
	if ctx.EnergyArmor > 0 {
		energyArmor = int32(math.Round(ctx.EnergyArmor))
	}
	if ctx.EnergyAttack > 0 {
		energyAtk = ctx.EnergyAttack
	}
	return
}

func (p *PumpkinBehavior) newGhostObjectLocked(walls []WallRect, bounds ArenaBounds, camp uint8, ownerID uint32, x, y int16, maxHP, physArmor, energyArmor int32, nowMS int64) ObjectEvent {
	lx, ly := ClearTankLanding(walls, x, y, x, y, bounds)
	ghHP := int32(math.Round(float64(maxHP) * pumpkinGhostHPPct))
	if ghHP < 1 {
		ghHP = 1
	}
	gh := &pumpkinGhost{
		x:           lx,
		y:           ly,
		nextThinkAt: nowMS,
	}
	p.ghosts = append(p.ghosts, gh)
	return ObjectEvent{
		ObjectKind:         5,
		Template:           pumpkinNPCGhost,
		PosX:               lx,
		PosY:               ly,
		Camp:               camp,
		OwnerID:            ownerID,
		SkipAutoRemove:     true,
		AllowWhenOwnerDead: true,
		RegisterNPC:        true,
		SpawnHP:            ghHP,
		SpawnMaxHP:         ghHP,
		SpawnArmor:         physArmor,
		SpawnEnergyArmor:   energyArmor,
		SpawnDecayPct:      pumpkinGhostDecayPerSec,
		SpawnPvpKind:       "shadow",
		InitBuffs:          []uint32{pumpkinBuffGhostDecay},
		OnSpawned: func(objID uint32) {
			p.mu.Lock()
			gh.id = objID
			p.mu.Unlock()
		},
	}
}

func (p *PumpkinBehavior) isPrimaryLivingPumpkinLocked(ctx *ActorContext) bool {
	if ctx == nil || p.dead || ctx.AttackerDead {
		return false
	}
	minID := ctx.ActorID
	for _, a := range ctx.Actors {
		if a.Alive && a.Camp == ctx.Camp && a.TankID == pumpkinTankID {
			if minID == 0 || a.ID < minID {
				minID = a.ID
			}
		}
	}
	return minID == ctx.ActorID
}

func (p *PumpkinBehavior) cancelSpaceWindupLocked(actorID uint32) ActionResult {
	if p.spaceWindup == nil {
		return ActionResult{}
	}
	p.spaceWindup = nil
	p.spaceSeq++
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: pumpkinSkillSpaceID}},
	}
}

func (p *PumpkinBehavior) finishRLocked(actorID uint32, cdrPct float64, withCD bool) ActionResult {
	if p.rState == nil {
		return ActionResult{}
	}
	p.rState = nil
	res := ActionResult{
		Buffs: []BuffEvent{
			{TargetID: actorID, TemplateID: pumpkinBuffRActive, InstID: pumpkinBuffRActive, Remove: true},
			{TargetID: actorID, TemplateID: pumpkinBuffRLock, InstID: pumpkinBuffRLock, Remove: true},
		},
	}
	if withCD {
		res.Cooldowns = []CooldownEvent{{
			SlotNo:        10,
			SkillID:       pumpkinSkillRID,
			CooldownMS:    ScaleCooldownMS(pumpkinRCooldownMS, cdrPct),
			ExactCooldown: true,
		}}
	}
	return res
}

func (p *PumpkinBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	p.dead = false
	p.cooldownFrozen = false
	p.spawnGen++
	p.spaceSeq++
	p.spaceWindup = nil
	p.rState = nil
	if ctx != nil && ctx.RoundReset {
		p.eCount = pumpkinEMaxCharges
		p.eNextChargeMS = 0
		p.eGapEndMS = 0
		p.traps = nil
		p.ghosts = nil
		p.portals = nil
	}
}

func (p *PumpkinBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	if ctx == nil {
		return ActionResult{}
	}
	now := p.now()
	if !p.cooldownFrozen {
		p.catchUpChargeLocked(now, ctx.CDRPct)
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: pumpkinBuffSpawn,
			InstID:     pumpkinBuffSpawn,
			Stacks:     1,
			DurationMS: 0,
		}},
		Cooldowns: []CooldownEvent{p.eCooldownEventLocked(now)},
	}
}

func (p *PumpkinBehavior) OnTargetDeath(ctx *ActorContext, victimID uint32) ActionResult {
	if ctx == nil || victimID == 0 {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	if !p.isPrimaryLivingPumpkinLocked(ctx) {
		return ActionResult{}
	}
	var victim *ActorPosSnapshot
	for i := range ctx.Actors {
		a := &ctx.Actors[i]
		if a.ID == victimID {
			victim = a
			break
		}
	}
	if victim == nil || victim.IsStructure || victim.Camp == ctx.Camp || victim.Camp == 0 {
		return ActionResult{}
	}
	maxHP, physArmor, energyArmor, _ := pumpkinEffectiveStats(ctx)
	now := p.now()
	obj := p.newGhostObjectLocked(ctx.Walls, ctx.Bounds, ctx.Camp, ctx.ActorID, victim.X, victim.Y, maxHP, physArmor, energyArmor, now)
	return ActionResult{Objects: []ObjectEvent{obj}}
}

func (p *PumpkinBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && (templateID == pumpkinBuffRActive || templateID == pumpkinBuffRLock || templateID == pumpkinBuffSpawn)) {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.spaceWindup == nil || !noelWindupInterrupted(templateID, 2) {
		return ActionResult{}
	}
	return p.cancelSpaceWindupLocked(ctx.ActorID)
}

func (p *PumpkinBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	p.dead = true
	p.cooldownFrozen = false

	var res ActionResult
	if p.spaceWindup != nil {
		stopRes := p.cancelSpaceWindupLocked(ctx.ActorID)
		res.SkillStops = append(res.SkillStops, stopRes.SkillStops...)
	}
	if p.rState != nil {
		rRes := p.finishRLocked(ctx.ActorID, ctx.CDRPct, true)
		res.Buffs = append(res.Buffs, rRes.Buffs...)
		res.Cooldowns = append(res.Cooldowns, rRes.Cooldowns...)
	}
	return res
}

func (p *PumpkinBehavior) spawnTrapAtLocked(ctx *ActorContext, x, y, aimX, aimY int16, power float64, nowMS int64) ActionResult {
	tr := &pumpkinTrap{
		x:      x,
		y:      y,
		aimX:   aimX,
		aimY:   aimY,
		power:  power,
		endAt:  nowMS + pumpkinETrapLifeMS,
		nextAt: nowMS,
	}
	p.traps = append(p.traps, tr)
	return ActionResult{
		Objects: []ObjectEvent{{
			ObjectKind:      4,
			Template:        pumpkinObjTrap,
			PosX:            x,
			PosY:            y,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			DestroyOnExpire: true,
			SkipAutoRemove:  true,
			OnSpawned: func(objID uint32) {
				p.mu.Lock()
				tr.objID = objID
				p.mu.Unlock()
			},
		}},
	}
}

func (p *PumpkinBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil || ctx.SlotOnCD || ctx.SelfExiled || ctx.AttackerDead {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()
	if p.dead {
		return ActionResult{}
	}
	now := p.now()
	if !p.cooldownFrozen {
		p.catchUpChargeLocked(now, ctx.CDRPct)
	}

	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, pumpkinBasicRange, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       pumpkinBasicID,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   pumpkinBasicID,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      pumpkinBasicSpeed,
				LifeMS:     pumpkinBasicLifeMS,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
				SourceGen:  p.spawnGen,
			}},
		}

	case 1:
		if p.eCount <= 0 {
			return ActionResult{}
		}
		dist := math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY))
		if dist > pumpkinERange {
			return ActionResult{}
		}
		p.eCount--
		recovMS := int64(ScaleCooldownMS(pumpkinEChargeCDMS, ctx.CDRPct))
		if recovMS <= 0 {
			recovMS = int64(pumpkinEChargeCDMS)
		}
		if p.eNextChargeMS == 0 {
			p.eNextChargeMS = now + recovMS
		}
		gapMS := int64(ScaleCooldownMS(pumpkinEGapCDMS, ctx.CDRPct))
		p.eGapEndMS = now + gapMS

		_, _, _, power := pumpkinEffectiveStats(ctx)
		gen := p.spawnGen
		cdEv := p.eCooldownEventLocked(now)

		if dist < 1 {
			trapRes := p.spawnTrapAtLocked(ctx, destX, destY, 1, 0, power, now)
			trapRes.Cooldowns = []CooldownEvent{cdEv}
			trapRes.Skills = []SkillEvent{{Template: pumpkinSkillEID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY}}
			return trapRes
		}

		lifeMS := int64(math.Round(dist * 1000.0 / float64(pumpkinELobSpeed)))
		if lifeMS < 50 {
			lifeMS = 50
		}
		aimDX, aimDY := destX-ctx.PosX, destY-ctx.PosY
		snapCtx := *ctx
		return ActionResult{
			Cooldowns: []CooldownEvent{cdEv},
			Skills:    []SkillEvent{{Template: pumpkinSkillEID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY}},
			Fires: []FireEvent{{
				Template:            pumpkinSkillEID,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               destX,
				DestY:               destY,
				Speed:               pumpkinELobSpeed,
				LifeMS:              lifeMS,
				ThroughWalls:        true,
				IgnoreActors:        true,
				SkipProjectileBlock: true,
				BlowOnEnd:           true,
				SourceGen:           gen,
				OnEnd: func(endX, endY int16) ActionResult {
					p.mu.Lock()
					defer p.mu.Unlock()
					if p.spawnGen != gen {
						return ActionResult{}
					}
					return p.spawnTrapAtLocked(&snapCtx, endX, endY, aimDX, aimDY, power, p.now())
				},
			}},
		}

	case 2:
		if p.spaceWindup != nil {
			return ActionResult{}
		}
		dirX, dirY := destX-ctx.PosX, destY-ctx.PosY
		if dirX == 0 && dirY == 0 {
			dirX = pumpkinSpaceRange
		}
		visX, visY := Aimed(ctx.PosX, ctx.PosY, ctx.PosX+dirX, ctx.PosY+dirY, pumpkinSpaceRange, true)
		p.spaceSeq++
		seq := p.spaceSeq
		gen := p.spawnGen
		p.spaceWindup = &pumpkinSpaceWindup{
			gen:     gen,
			seq:     seq,
			targetX: destX,
			targetY: destY,
			dirX:    dirX,
			dirY:    dirY,
		}
		actorID := ctx.ActorID
		return ActionResult{
			Skills: []SkillEvent{{Template: pumpkinSkillSpaceID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: visX, DestY: visY, Ready: 1}},
			Moves:  []MoveEvent{{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        2,
				SkillID:       pumpkinSkillSpaceID,
				CooldownMS:    ScaleCooldownMS(pumpkinSpaceCDMS, ctx.CDRPct),
				ExactCooldown: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS:     pumpkinSpaceWindupMS,
				RunEvenDead: true,
				RunEx: func(live *DelayedContext) ActionResult {
					p.mu.Lock()
					defer p.mu.Unlock()
					if p.spaceWindup == nil || p.spawnGen != gen || p.spaceSeq != seq {
						return ActionResult{}
					}
					windup := p.spaceWindup
					p.spaceWindup = nil
					p.spaceSeq++
					if p.dead || live == nil || live.Controlled || live.Stunned || live.SelfExiled || live.Silenced {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: pumpkinSkillSpaceID}},
						}
					}
					aimX, aimY := windup.targetX, windup.targetY
					if aimX == live.PosX && aimY == live.PosY {
						aimX, aimY = live.PosX+windup.dirX, live.PosY+windup.dirY
					}
					fx, fy := Aimed(live.PosX, live.PosY, aimX, aimY, pumpkinSpaceRange, true)
					return ActionResult{
						Fires: []FireEvent{{
							Template:          pumpkinSkillSpaceID,
							StartX:            live.PosX,
							StartY:            live.PosY,
							DestX:             fx,
							DestY:             fy,
							Speed:             pumpkinSpaceSpeed,
							LifeMS:            pumpkinSpaceLifeMS,
							School:            "energy",
							DamageMult:        pumpkinSpaceMinMult,
							ThroughWalls:      true,
							OnlyCombatTargets: true,
							SkipDirectDamage:  true,
							ExplodeOnExpire:   true,
							BlowOnEnd:         true,
							SourceGen:         gen,
						}},
					}
				},
			}},
		}

	case 3, 10:
		if p.rState != nil {
			return ActionResult{}
		}
		p.rState = &pumpkinRState{
			gen:        p.spawnGen,
			wavesLeft:  pumpkinRTotalWaves,
			nextWaveAt: now + pumpkinRWaveIntervalMS,
		}
		return ActionResult{
			Skills: []SkillEvent{{Template: pumpkinSkillRID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: pumpkinBuffRActive, InstID: pumpkinBuffRActive, Stacks: 1, DurationMS: 60000},
				{TargetID: ctx.ActorID, TemplateID: pumpkinBuffRLock, InstID: pumpkinBuffRLock, Stacks: 1, DurationMS: 0},
			},
			Cooldowns: []CooldownEvent{{
				SlotNo:        10,
				SkillID:       pumpkinSkillRID,
				CooldownMS:    0,
				ExactCooldown: true,
				ClearCooldown: true,
			}},
		}
	}
	return ActionResult{}
}

func (p *PumpkinBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()

	switch template {
	case pumpkinSkillSpaceID:
		hx, hy := ctx.HitX, ctx.HitY
		if hx == 0 && hy == 0 {
			hx, hy = ctx.TargetX, ctx.TargetY
		}
		now := p.now()
		maxHP, physArmor, energyArmor, _ := pumpkinEffectiveStats(ctx)
		pr := &pumpkinPortal{
			x:           hx,
			y:           hy,
			spawned:     0,
			nextSpawnAt: now + pumpkinPortalIntervalMS,
			maxHP:       maxHP,
			physArmor:   physArmor,
			energyArmor: energyArmor,
		}
		p.portals = append(p.portals, pr)

		res := ActionResult{
			Objects: []ObjectEvent{{
				ObjectKind:         4,
				Template:           pumpkinObjPortal,
				PosX:               hx,
				PosY:               hy,
				Camp:               ctx.Camp,
				OwnerID:            ctx.ActorID,
				DestroyOnExpire:    true,
				SkipAutoRemove:     true,
				AllowWhenOwnerDead: true,
				OnSpawned: func(objID uint32) {
					p.mu.Lock()
					pr.objID = objID
					p.mu.Unlock()
				},
			}},
		}

		addSpaceHit := func(tid uint32, tx, ty int16, isNPC bool) {
			d := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
			ratio := math.Min(1.0, math.Max(0.0, d/float64(pumpkinSpaceRange)))
			mult := pumpkinSpaceMinMult + (pumpkinSpaceMaxMult-pumpkinSpaceMinMult)*ratio
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    pumpkinSkillSpaceID,
				TargetID:    tid,
				StartX:      hx,
				StartY:      hy,
				DestX:       tx,
				DestY:       ty,
				Radius:      pumpkinSpaceBlastRadius,
				ExactCenter: true,
				School:      "energy",
				DamageMult:  mult,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:       tid,
				TemplateID:     pumpkinBuffSpaceStun,
				InstID:         pumpkinBuffSpaceStun,
				Stacks:         1,
				DurationMS:     pumpkinSpaceStunMS,
				AllowNPCTarget: isNPC,
			})
		}

		for _, a := range ctx.Actors {
			if !a.Alive || a.Untargetable || a.InStasis || a.Camp == ctx.Camp {
				continue
			}
			if math.Hypot(float64(a.X-hx), float64(a.Y-hy)) <= pumpkinSpaceBlastRadius {
				addSpaceHit(a.ID, a.X, a.Y, false)
			}
		}
		for _, n := range ctx.NPCs {
			if !n.Alive || n.Untargetable || n.InStasis || (!n.IsCombatTarget && n.IsStructure) || (n.Camp != 0 && n.Camp == ctx.Camp) {
				continue
			}
			if math.Hypot(float64(n.X-hx), float64(n.Y-hy)) <= pumpkinSpaceBlastRadius {
				addSpaceHit(n.ID, n.X, n.Y, true)
			}
		}
		return res

	case pumpkinRBulletID:
		if ctx.SourceGen != 0 && ctx.TargetGen != nil && ctx.SourceGen != ctx.TargetGen(ctx.ActorID)+1 {
			return ActionResult{}
		}
		if p.dead || ctx.AttackerDead || ctx.SelfExiled || ctx.NonTankTarget || targetID == 0 {
			return ActionResult{}
		}
		return ActionResult{
			HealSelfMissingPct: pumpkinRHealMissingPct,
		}
	}
	return ActionResult{}
}

func (p *PumpkinBehavior) schedulePushPoll(actorID uint32, camp uint8, ps *pumpkinPush) DelayedAction {
	return DelayedAction{
		DelayMS:     pumpkinEPushStepMS,
		RunEvenDead: true,
		RunEx: func(live *DelayedContext) ActionResult {
			if live == nil {
				return ActionResult{}
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			if ps.cancelled {
				return ActionResult{}
			}
			if live.IsTargetAlive != nil && !live.IsTargetAlive(ps.targetID) {
				ps.cancelled = true
				if live.HasBuffFrom != nil && !live.HasBuffFrom(ps.targetID, pumpkinBuffECollide, actorID) {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{
						{TargetID: ps.targetID, TemplateID: pumpkinBuffEPush, InstID: pumpkinBuffEPush, Remove: true},
						{TargetID: ps.targetID, TemplateID: pumpkinBuffECollide, InstID: pumpkinBuffECollide, Remove: true},
					},
				}
			}
			if live.TargetGen != nil && live.TargetGen(ps.targetID) != ps.targetGen {
				ps.cancelled = true
				return ActionResult{}
			}
			if live.IsTargetInStasis != nil && live.IsTargetInStasis(ps.targetID) {
				ps.cancelled = true
				return ActionResult{
					Buffs: []BuffEvent{
						{TargetID: ps.targetID, TemplateID: pumpkinBuffEPush, InstID: pumpkinBuffEPush, Remove: true},
						{TargetID: ps.targetID, TemplateID: pumpkinBuffECollide, InstID: pumpkinBuffECollide, Remove: true},
					},
				}
			}
			now := p.now()
			frac := 1.0
			if ps.endAt > ps.startAt {
				frac = math.Min(1.0, math.Max(0.0, float64(now-ps.startAt)/float64(ps.endAt-ps.startAt)))
			}
			curX := int16(math.Round(float64(ps.startX) + float64(ps.destX-ps.startX)*frac))
			curY := int16(math.Round(float64(ps.startY) + float64(ps.destY-ps.startY)*frac))

			var collidedOther *ActorPosSnapshot
			for i := range live.Actors {
				other := &live.Actors[i]
				if other.ID == ps.targetID || !other.Alive || other.Untargetable || other.InStasis {
					continue
				}
				if math.Hypot(float64(curX-other.X), float64(curY-other.Y)) <= pumpkinECollideRadius {
					collidedOther = other
					break
				}
			}

			if collidedOther != nil || now >= ps.endAt {
				ps.cancelled = true
				res := ActionResult{
					Buffs: []BuffEvent{
						{TargetID: ps.targetID, TemplateID: pumpkinBuffEPush, InstID: pumpkinBuffEPush, Remove: true},
						{TargetID: ps.targetID, TemplateID: pumpkinBuffECollide, InstID: pumpkinBuffECollide, Remove: true},
					},
				}
				if collidedOther != nil || ps.hitWall {
					res.Moves = append(res.Moves, MoveEvent{
						TargetID: ps.targetID, DestX: curX, DestY: curY, Speed: 0, MoveType: 5,
					})
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID: ps.targetID, TemplateID: pumpkinBuffEStunSelf, InstID: pumpkinBuffEStunSelf, Stacks: 1, DurationMS: 500,
					})
					if collidedOther != nil && collidedOther.Camp != camp {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID: collidedOther.ID, TemplateID: pumpkinBuffEStunOther, InstID: pumpkinBuffEStunOther, Stacks: 1, DurationMS: 500,
						})
					}
				}
				return res
			}
			return ActionResult{
				Delayed: []DelayedAction{p.schedulePushPoll(actorID, camp, ps)},
			}
		},
	}
}

func (p *PumpkinBehavior) findNearestVisibleEnemyInRange(ctx *ActorContext, fromX, fromY int16, maxRange float64, includeCombatNPCs bool) (uint32, int16, int16, bool, bool) {
	if ctx == nil {
		return 0, 0, 0, false, false
	}
	bestDist := math.MaxFloat64
	if maxRange > 0 {
		bestDist = maxRange
	}
	var bestID uint32
	var bx, by int16
	var isNPC bool
	found := false

	for _, a := range ctx.Actors {
		if !a.Alive || a.Untargetable || a.InStasis || a.Camp == ctx.Camp {
			continue
		}
		d := math.Hypot(float64(a.X-fromX), float64(a.Y-fromY))
		if d <= bestDist && (!found || d < bestDist || (d == bestDist && a.ID < bestID)) {
			bestDist = d
			bestID = a.ID
			bx, by = a.X, a.Y
			isNPC = false
			found = true
		}
	}
	if includeCombatNPCs {
		for _, n := range ctx.NPCs {
			if !n.Alive || n.Untargetable || n.InStasis || (!n.IsCombatTarget && n.IsStructure) || (n.Camp != 0 && n.Camp == ctx.Camp) {
				continue
			}
			d := math.Hypot(float64(n.X-fromX), float64(n.Y-fromY))
			if d <= bestDist && (!found || d < bestDist || (d == bestDist && n.ID < bestID)) {
				bestDist = d
				bestID = n.ID
				bx, by = n.X, n.Y
				isNPC = true
				found = true
			}
		}
	}
	return bestID, bx, by, isNPC, found
}

func appendActionResult(dst *ActionResult, src ActionResult) {
	dst.Fires = append(dst.Fires, src.Fires...)
	dst.AreaHits = append(dst.AreaHits, src.AreaHits...)
	dst.Skills = append(dst.Skills, src.Skills...)
	dst.Moves = append(dst.Moves, src.Moves...)
	dst.Cooldowns = append(dst.Cooldowns, src.Cooldowns...)
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.Objects = append(dst.Objects, src.Objects...)
	dst.Heals = append(dst.Heals, src.Heals...)
	dst.Delayed = append(dst.Delayed, src.Delayed...)
	dst.SkillStops = append(dst.SkillStops, src.SkillStops...)
}

func (p *PumpkinBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ensureInitLocked()

	var res ActionResult

	// 1. Charge recovery on Slot 1 (E)
	if !p.dead && !p.cooldownFrozen && p.catchUpChargeLocked(nowMs, ctx.CDRPct) {
		res.Cooldowns = append(res.Cooldowns, p.eCooldownEventLocked(nowMs))
	}

	// 2. Active R homing ghost waves (327401)
	if p.rState != nil && !p.dead && !ctx.AttackerDead {
		if ctx.SelfExiled {
			if p.rState.nextWaveAt < nowMs+pumpkinRWaveIntervalMS {
				p.rState.nextWaveAt = nowMs + pumpkinRWaveIntervalMS
			}
		} else {
			for p.rState != nil && p.rState.wavesLeft > 0 && nowMs >= p.rState.nextWaveAt {
				p.rState.wavesLeft--
				p.rState.nextWaveAt += pumpkinRWaveIntervalMS
				if tid, tx, ty, _, ok := p.findNearestVisibleEnemyInRange(ctx, ctx.PosX, ctx.PosY, pumpkinRRange, true); ok {
					res.Fires = append(res.Fires, FireEvent{
						Template:          pumpkinRBulletID,
						StartX:            ctx.PosX,
						StartY:            ctx.PosY,
						DestX:             tx,
						DestY:             ty,
						Speed:             pumpkinRSpeed,
						LifeMS:            pumpkinRLifeMS,
						DamageMult:        pumpkinRDmgMult,
						School:            "energy",
						ThroughWalls:      true,
						OnlyCombatTargets: true,
						TargetID:          tid,
					})
				}
			}
			if p.rState != nil && p.rState.wavesLeft <= 0 {
				appendActionResult(&res, p.finishRLocked(ctx.ActorID, ctx.CDRPct, true))
			}
		}
	}

	// 3. Space Portal (327303) spawning 6 Ghosts every 1s (even if caster died)
	keptPortals := p.portals[:0]
	for _, pr := range p.portals {
		for pr.spawned < pumpkinPortalSpawns && nowMs >= pr.nextSpawnAt {
			pr.spawned++
			pr.nextSpawnAt += pumpkinPortalIntervalMS
			res.Objects = append(res.Objects, p.newGhostObjectLocked(ctx.Walls, ctx.Bounds, ctx.Camp, ctx.ActorID, pr.x, pr.y, pr.maxHP, pr.physArmor, pr.energyArmor, nowMs))
		}
		if pr.spawned >= pumpkinPortalSpawns {
			if pr.objID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:          true,
					ObjectID:        pr.objID,
					ObjectKind:      4,
					DestroyOnExpire: true,
				})
			}
			continue
		}
		keptPortals = append(keptPortals, pr)
	}
	p.portals = keptPortals

	// 4. Active E Traps (327201) polled every 50ms
	keptTraps := p.traps[:0]
	for _, tr := range p.traps {
		if tr.expired || nowMs >= tr.endAt {
			if tr.objID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:          true,
					ObjectID:        tr.objID,
					ObjectKind:      4,
					DestroyOnExpire: true,
				})
			}
			continue
		}
		if nowMs >= tr.nextAt {
			tr.nextAt = nowMs + pumpkinETrapPollMS
			var trigger *ActorPosSnapshot
			bestDist := pumpkinETrapRadius + 1e-6
			for i := range ctx.Actors {
				a := &ctx.Actors[i]
				if !a.Alive || a.Untargetable || a.InStasis || a.Camp == 0 {
					continue
				}
				d := math.Hypot(float64(a.X-tr.x), float64(a.Y-tr.y))
				if d <= pumpkinETrapRadius && (trigger == nil || d < bestDist || (d == bestDist && a.Camp != ctx.Camp && trigger.Camp == ctx.Camp) || (d == bestDist && a.ID < trigger.ID)) {
					bestDist = d
					trigger = a
				}
			}
			if trigger != nil {
				tr.expired = true
				if tr.objID != 0 {
					res.Objects = append(res.Objects, ObjectEvent{
						Remove:          true,
						ObjectID:        tr.objID,
						ObjectKind:      4,
						DestroyOnExpire: true,
					})
				}
				if trigger.Camp == ctx.Camp {
					healAmt := int32(math.Round(tr.power * pumpkinEAllyHealMult))
					if healAmt > 0 {
						res.Heals = append(res.Heals, HealEvent{
							TargetID: trigger.ID,
							Amount:   healAmt,
						})
					}
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID:   trigger.ID,
						TemplateID: pumpkinBuffEAllyInvul,
						InstID:     pumpkinBuffEAllyInvul,
						Stacks:     1,
						DurationMS: 1000,
					})
				} else {
					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:       "circle",
						Template:    pumpkinTrapHitID,
						TargetID:    trigger.ID,
						StartX:      tr.x,
						StartY:      tr.y,
						DestX:       trigger.X,
						DestY:       trigger.Y,
						Radius:      24,
						ExactCenter: true,
						School:      "energy",
						DamageMult:  pumpkinEDmgMult,
					})
					if !trigger.CCImmune {
						vx := float64(trigger.X - tr.x)
						vy := float64(trigger.Y - tr.y)
						vLen := math.Hypot(vx, vy)
						if vLen < 1 {
							vx, vy = float64(tr.aimX), float64(tr.aimY)
							vLen = math.Hypot(vx, vy)
							if vLen < 1 {
								vx, vy, vLen = 1, 0, 1
							}
						}
						rawX := trigger.X + int16(math.Round(vx/vLen*pumpkinEPushDist))
						rawY := trigger.Y + int16(math.Round(vy/vLen*pumpkinEPushDist))
						dashW := ctx.DashWalls
						if len(dashW) == 0 {
							dashW = ctx.Walls
						}
						allWalls := make([]WallRect, 0, len(dashW)+len(ctx.DynamicWater))
						allWalls = append(allWalls, dashW...)
						allWalls = append(allWalls, ctx.DynamicWater...)
						endX, endY := ClipTankMotion(allWalls, trigger.X, trigger.Y, rawX, rawY, ctx.Bounds)
						hitWall := math.Hypot(float64(endX-rawX), float64(endY-rawY)) > 2
						pushDist := math.Hypot(float64(endX-trigger.X), float64(endY-trigger.Y))
						durMS := int64(math.Round(pushDist * 1000.0 / float64(pumpkinEPushSpeed)))
						if durMS < 50 {
							durMS = 50
						}
						scaledDur := GetGamePace().ScaleDashDuration(durMS)
						res.Moves = append(res.Moves, MoveEvent{
							TargetID: trigger.ID,
							DestX:    endX,
							DestY:    endY,
							Speed:    pumpkinEPushSpeed,
							MoveType: 1,
						})
						res.Buffs = append(res.Buffs,
							BuffEvent{TargetID: trigger.ID, TemplateID: pumpkinBuffEPush, InstID: pumpkinBuffEPush, Stacks: 1, DurationMS: uint32(scaledDur)},
							BuffEvent{TargetID: trigger.ID, TemplateID: pumpkinBuffECollide, InstID: pumpkinBuffECollide, Stacks: 1, DurationMS: 1000},
						)
						var tGen uint32
						if ctx.TargetGen != nil {
							tGen = ctx.TargetGen(trigger.ID)
						}
						ps := &pumpkinPush{
							targetID:  trigger.ID,
							targetGen: tGen,
							startX:    trigger.X,
							startY:    trigger.Y,
							destX:     endX,
							destY:     endY,
							startAt:   nowMs,
							endAt:     nowMs + scaledDur,
							hitWall:   hitWall,
						}
						res.Delayed = append(res.Delayed, p.schedulePushPoll(ctx.ActorID, ctx.Camp, ps))
					}
				}
				continue
			}
		}
		keptTraps = append(keptTraps, tr)
	}
	p.traps = keptTraps

	// 5. Movable 20001 Ghost AI (100ms patrol, melee <=96px every 1500ms, wall-safe, CC/slow-aware, death AoE 168px)
	npcByID := make(map[uint32]ActorPosSnapshot, len(ctx.NPCs))
	for _, n := range ctx.NPCs {
		npcByID[n.ID] = n
	}
	keptGhosts := p.ghosts[:0]
	for _, gh := range p.ghosts {
		if gh.exploded {
			continue
		}
		if gh.id == 0 {
			keptGhosts = append(keptGhosts, gh)
			continue
		}
		snap, found := npcByID[gh.id]
		if found {
			gh.x = snap.X
			gh.y = snap.Y
			if snap.Alive && snap.HP > 0 {
				gh.seenAlive = true
			}
		}
		deadNow := (found && (!snap.Alive || snap.HP <= 0)) || (!found && gh.seenAlive)
		if deadNow {
			gh.exploded = true
			res.Skills = append(res.Skills, SkillEvent{
				Template: pumpkinGhostDieID,
				TargetID: gh.id,
				StartX:   gh.x,
				StartY:   gh.y,
				DestX:    gh.x,
				DestY:    gh.y,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "circle",
				Template:    pumpkinGhostDieID,
				StartX:      gh.x,
				StartY:      gh.y,
				DestX:       gh.x,
				DestY:       gh.y,
				Radius:      pumpkinGhostDieRadius,
				ExactCenter: true,
				School:      "energy",
				DamageMult:  pumpkinGhostDieMult,
			})
			res.Objects = append(res.Objects, ObjectEvent{
				Remove:          true,
				ObjectID:        gh.id,
				ObjectKind:      5,
				DestroyOnExpire: true,
			})
			continue
		}
		if !gh.seenAlive && !found {
			keptGhosts = append(keptGhosts, gh)
			continue
		}
		if found && snap.MoveBlocked && gh.moving {
			gh.moving = false
			gh.lastSpeed = 0
			res.Moves = append(res.Moves, MoveEvent{
				TargetID: gh.id,
				DestX:    gh.x,
				DestY:    gh.y,
				Speed:    0,
				MoveType: 0,
			})
		}
		if nowMs >= gh.nextThinkAt {
			gh.nextThinkAt = nowMs + pumpkinGhostThinkMS
			tid, tx, ty, isNPC, ok := p.findNearestVisibleEnemyInRange(ctx, gh.x, gh.y, 0, true)
			if ok {
				d := math.Hypot(float64(tx-gh.x), float64(ty-gh.y))
				if d <= pumpkinGhostMeleeRange {
					if gh.moving {
						gh.moving = false
						gh.lastSpeed = 0
						res.Moves = append(res.Moves, MoveEvent{
							TargetID: gh.id,
							DestX:    gh.x,
							DestY:    gh.y,
							Speed:    0,
							MoveType: 0,
						})
					}
					if !snap.AttackBlocked && nowMs-gh.lastAttackAt >= pumpkinGhostMeleeCDMS {
						gh.lastAttackAt = nowMs
						res.Skills = append(res.Skills, SkillEvent{
							Template: pumpkinGhostAtkID,
							TargetID: tid,
							StartX:   gh.x,
							StartY:   gh.y,
							DestX:    tx,
							DestY:    ty,
						})
						res.AreaHits = append(res.AreaHits, AreaHitEvent{
							Shape:       "circle",
							Template:    pumpkinGhostAtkID,
							TargetID:    tid,
							StartX:      tx,
							StartY:      ty,
							DestX:       tx,
							DestY:       ty,
							Radius:      24,
							ExactCenter: true,
							School:      "energy",
							DamageMult:  pumpkinGhostMeleeMult,
						})
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID:       tid,
							TemplateID:     pumpkinBuffGhostSlow,
							InstID:         pumpkinBuffGhostSlow,
							Stacks:         0,
							AllowNPCTarget: isNPC,
						})
					}
				} else if !snap.MoveBlocked {
					scale := 1.0
					if snap.SpeedScale > 0 {
						scale = snap.SpeedScale
					}
					effSpeed := int16(math.Round(float64(pumpkinGhostSpeed) * scale))
					if effSpeed < 15 {
						effSpeed = 15
					}
					desiredX, desiredY := Aimed(gh.x, gh.y, tx, ty, int16(math.Max(0, math.Round(d-90))), true)
					if desiredX == gh.x && desiredY == gh.y && d > 96 {
						desiredX, desiredY = tx, ty
					}
					moveDestX, moveDestY := ClipTankMotion(ctx.Walls, gh.x, gh.y, desiredX, desiredY, ctx.Bounds)
					if moveDestX == gh.x && moveDestY == gh.y {
						sx, _ := ClipTankMotion(ctx.Walls, gh.x, gh.y, desiredX, gh.y, ctx.Bounds)
						_, sy := ClipTankMotion(ctx.Walls, gh.x, gh.y, gh.x, desiredY, ctx.Bounds)
						if math.Hypot(float64(sx-gh.x), 0) >= math.Hypot(0, float64(sy-gh.y)) && sx != gh.x {
							moveDestX, moveDestY = sx, gh.y
						} else if sy != gh.y {
							moveDestX, moveDestY = gh.x, sy
						}
					}
					if moveDestX == gh.x && moveDestY == gh.y {
						if gh.moving {
							gh.moving = false
							gh.lastSpeed = 0
							res.Moves = append(res.Moves, MoveEvent{
								TargetID: gh.id,
								DestX:    gh.x,
								DestY:    gh.y,
								Speed:    0,
								MoveType: 0,
							})
						}
					} else if !gh.moving || gh.lastSpeed != effSpeed || math.Hypot(float64(moveDestX-gh.moveDestX), float64(moveDestY-gh.moveDestY)) >= 8 || nowMs >= gh.moveRefresh {
						gh.moving = true
						gh.lastSpeed = effSpeed
						gh.moveDestX = moveDestX
						gh.moveDestY = moveDestY
						gh.moveRefresh = nowMs + 300
						res.Moves = append(res.Moves, MoveEvent{
							TargetID: gh.id,
							DestX:    moveDestX,
							DestY:    moveDestY,
							Speed:    effSpeed,
							MoveType: 3,
						})
					}
				}
			} else if gh.moving {
				gh.moving = false
				gh.lastSpeed = 0
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: gh.id,
					DestX:    gh.x,
					DestY:    gh.y,
					Speed:    0,
					MoveType: 0,
				})
			}
		}
		keptGhosts = append(keptGhosts, gh)
	}
	p.ghosts = keptGhosts

	return res
}
