package game

import (
	"math"
	"math/rand"
	"sync"
	"time"
)

const (
	noelTankID      = uint32(10000054)
	noelBasicSnow   = uint32(329100) // Cầu Tuyết (1.0x energy, 480px, 850ms)
	noelPassiveGift = uint32(329101) // Đại Tiệc Quà Tặng

	noelGiftPurple = uint32(329103) // Hộp quà Tím -> buff 329113 (+60% move speed 2s)
	noelGiftGreen  = uint32(329104) // Hộp quà Xanh lá -> khiên 329114 (20% MaxHP 3s)
	noelGiftRed    = uint32(329105) // Hộp quà Đỏ -> -20% CD E/R (ngoài Space)
	noelBuffPurple = uint32(329113)
	noelBuffGreen  = uint32(329114)

	noelSkillE      = uint32(329201) // Tuần Lộc Xông Lên (2.25x energy, piercing, no structures)
	noelSkillSpace  = uint32(329301) // Phát Quà / Hộp Quà Noel (CD 25s bắt đầu sau khi thoát hộp)
	noelBuffBoxTick = uint32(329302) // Hẹn giờ nhốt hộp (830ms)
	noelObjBox      = uint32(329303) // Hộp Quà Noel NPC (6000 HP, 8s, decay 8%/s)
	noelBuffBoxSeal = uint32(329311) // Khóa Space trong thời gian hộp tồn tại
	noelSkillR      = uint32(329401) // Cầu Tuyết Điên Cuồng (1.65x energy, 120px)
	noelBuffRSlow   = uint32(329402) // Làm chậm -50% (2s)

	noelMaxCharges    = 3
	noelChargeCDMS    = uint32(6000)
	noelGapCDMS       = uint32(1500)
	noelSpaceCDMS     = uint32(25000)
	noelWindupMS      = 50
	noelGiftLifeMS    = int64(5000)
	noelGiftPickupR   = 72.0
	noelBoxWindupMS   = 830
	noelBoxDurationMS = int64(8000)
	noelBoxHP         = int32(6000)
)

var (
	noelGiftTemplates = []uint32{noelGiftPurple, noelGiftGreen, noelGiftRed}
	noelGiftRadii     = []float64{72, 120, 168}
	noelBoxLockBuffs  = []uint32{329304, 329305, 329306}
	noelESkipNPCs     = []uint32{20017, 20006, 20008, 20018, 329303, 613303}
)

type noelReadyCast struct {
	ep    uint64
	seq   uint64
	slot  uint8
	skill uint32
	destX int16
	destY int16
}

type noelPendingBox struct {
	ep         uint64
	targetID   uint32
	targetGen  uint32
	ver        uint64
	verSet     bool
	x          int16
	y          int16
	spaceSeq   uint64
	cdrPct     float64
	lockAtMS   int64
}

type noelActiveBox struct {
	ep        uint64
	boxID     uint32
	seenAlive bool
	targetID  uint32
	targetGen uint32
	expireMS  int64
	cdrPct    float64
	released  bool
}

type noelCooldownSnap struct {
	eCount int
	eRemMS int64
	rCount int
	rRemMS int64
}

var (
	_ SpawnResultBehavior    = (*NoelBehavior)(nil)
	_ DeadTickBehavior       = (*NoelBehavior)(nil)
	_ MoveLockable           = (*NoelBehavior)(nil)
	_ ControlBehavior        = (*NoelBehavior)(nil)
	_ CooldownFreezeBehavior = (*NoelBehavior)(nil)
)

// NoelBehavior implements TankID 10000054 (Ông già Noel / NoelActions + garage.json rules).
type NoelBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	clock   func() int64
	rngInt  func(int) int

	initialized    bool
	dead           bool
	epoch          uint64
	spawnGen       uint64
	spawnBuffSent  bool
	cooldownFrozen bool

	eCount        int
	eNextChargeMS int64
	rCount        int
	rNextChargeMS int64

	readySeq uint64
	ready    *noelReadyCast

	gifts GroundDropTracker

	spaceSeq       uint64
	spaceInFlight  bool
	spaceHitSeqs   map[uint64]bool
	pendingBoxes   []*noelPendingBox
	activeBoxes    []*noelActiveBox
}

func init() {
	RegisterTankBehavior(noelTankID, func() ActorBehavior {
		return &NoelBehavior{}
	})
}

func (n *NoelBehavior) now() int64 {
	if n.clock != nil {
		return n.clock()
	}
	return time.Now().UnixMilli()
}

func (n *NoelBehavior) pickRand(limit int) int {
	if limit <= 1 {
		return 0
	}
	if n.rngInt != nil {
		v := n.rngInt(limit)
		if v >= 0 && v < limit {
			return v
		}
	}
	return rand.Intn(limit)
}

func noelEnergyAtk(base float64, ctx *ActorContext) float64 {
	if ctx != nil && ctx.EnergyAttack > 0 {
		return ctx.EnergyAttack
	}
	if ctx != nil && ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
		return ctx.Config.Combat.EnergyAtk
	}
	if base > 0 {
		return base
	}
	return 238
}

func noelWindupInterrupted(templateID uint32, slot uint8) bool {
	if templateID == 0 {
		return true
	}
	if templateID == 357402 || templateID == 367303 || templateID == 354404 || templateID == 329304 {
		return true
	}
	tpl, ok := GetBuffTemplate(templateID)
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
		bit := int32(2)
		if slot == 10 {
			bit = 8
		}
		return mask == 0 || (mask&bit) != 0
	}
	return false
}

func (n *NoelBehavior) ensureInitLocked() {
	if !n.initialized {
		n.initialized = true
		n.eCount = noelMaxCharges
		n.rCount = noelMaxCharges
		n.spaceHitSeqs = make(map[uint64]bool)
	}
}

func (n *NoelBehavior) catchUpChargeLocked(count *int, nextMS *int64, nowMS int64, cdrPct float64) bool {
	if *nextMS == 0 || nowMS < *nextMS {
		return false
	}
	prev := *count
	rechg := int64(ScaleCooldownMS(noelChargeCDMS, cdrPct))
	if rechg < 1 {
		rechg = int64(noelChargeCDMS)
	}
	for *nextMS != 0 && nowMS >= *nextMS {
		if *count < noelMaxCharges {
			*count++
		}
		if *count < noelMaxCharges {
			*nextMS += rechg
		} else {
			*nextMS = 0
		}
	}
	return *count != prev || *nextMS == 0
}

func (n *NoelBehavior) reduceChargeLocked(count *int, nextMS *int64, nowMS int64, reduceMS int64, redGift bool, cdrPct float64) bool {
	if *nextMS == 0 || *count >= noelMaxCharges {
		return false
	}
	rem := *nextMS - nowMS - reduceMS
	if rem < 0 {
		rem = 0
	}
	if redGift && rem > 0 {
		rem = int64(math.Round(float64(rem) * 0.8))
	}
	if rem <= 0 {
		*nextMS = nowMS
		n.catchUpChargeLocked(count, nextMS, nowMS, cdrPct)
	} else {
		*nextMS = nowMS + rem
	}
	return true
}

func (n *NoelBehavior) spaceLockedByBoxLocked() bool {
	return n.spaceInFlight || len(n.pendingBoxes) > 0 || len(n.activeBoxes) > 0
}

func (n *NoelBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.ensureInitLocked()
	if ctx != nil && ctx.RoundReset {
		n.eCount = noelMaxCharges
		n.rCount = noelMaxCharges
		n.eNextChargeMS = 0
		n.rNextChargeMS = 0
		n.gifts.Reset()
		n.pendingBoxes = nil
		n.activeBoxes = nil
		n.spaceInFlight = false
		n.spaceHitSeqs = make(map[uint64]bool)
	}
	n.dead = false
	n.cooldownFrozen = false
	n.epoch++
	n.spawnGen++
	n.spawnBuffSent = false
	n.ready = nil
	n.readySeq++
}

func (n *NoelBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.ensureInitLocked()
	now := n.now()
	n.spawnBuffSent = true
	var actorID uint32
	var cdrPct float64
	if ctx != nil {
		actorID = ctx.ActorID
		cdrPct = ctx.CDRPct
	}
	if !n.cooldownFrozen {
		n.catchUpChargeLocked(&n.eCount, &n.eNextChargeMS, now, cdrPct)
		n.catchUpChargeLocked(&n.rCount, &n.rNextChargeMS, now, cdrPct)
	}
	buffs := []BuffEvent{{
		TargetID:   actorID,
		TemplateID: noelPassiveGift,
		Stacks:     1,
		DurationMS: 0,
	}}
	if n.spaceLockedByBoxLocked() {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: noelBuffBoxSeal,
			Stacks:     1,
			DurationMS: 10000,
		})
	}
	return ActionResult{
		Buffs: buffs,
		Cooldowns: []CooldownEvent{
			{
				SlotNo:       1,
				SkillID:      noelSkillE,
				HasCount:     true,
				Count:        int8(n.eCount),
				NextChargeMS: uint64(n.eNextChargeMS),
			},
			{
				SlotNo:       10,
				SkillID:      noelSkillR,
				HasCount:     true,
				Count:        int8(n.rCount),
				NextChargeMS: uint64(n.rNextChargeMS),
			},
		},
	}
}

func (n *NoelBehavior) HasDeadTickWork(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return (!n.cooldownFrozen && (n.eNextChargeMS != 0 || n.rNextChargeMS != 0)) ||
		n.gifts.Len() > 0 ||
		len(n.pendingBoxes) > 0 ||
		len(n.activeBoxes) > 0
}

func (n *NoelBehavior) IsMoveLocked(nowMs int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.ready != nil
}

func (n *NoelBehavior) SnapshotCooldowns(nowMS int64) interface{} {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ensureInitLocked()
	n.cooldownFrozen = true
	var eRem, rRem int64
	if n.eNextChargeMS > nowMS {
		eRem = n.eNextChargeMS - nowMS
	}
	if n.rNextChargeMS > nowMS {
		rRem = n.rNextChargeMS - nowMS
	}
	return noelCooldownSnap{
		eCount: n.eCount,
		eRemMS: eRem,
		rCount: n.rCount,
		rRemMS: rRem,
	}
}

func (n *NoelBehavior) RestoreCooldowns(snap interface{}, nowMS int64) []CooldownEvent {
	s, ok := snap.(noelCooldownSnap)
	if !ok {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.ensureInitLocked()
	n.cooldownFrozen = false
	n.eCount = s.eCount
	n.rCount = s.rCount
	if s.eRemMS > 0 {
		n.eNextChargeMS = nowMS + s.eRemMS
	} else {
		n.eNextChargeMS = 0
	}
	if s.rRemMS > 0 {
		n.rNextChargeMS = nowMS + s.rRemMS
	} else {
		n.rNextChargeMS = 0
	}
	return []CooldownEvent{
		{
			SlotNo:       1,
			SkillID:      noelSkillE,
			HasCount:     true,
			Count:        int8(n.eCount),
			NextChargeMS: uint64(n.eNextChargeMS),
		},
		{
			SlotNo:       10,
			SkillID:      noelSkillR,
			HasCount:     true,
			Count:        int8(n.rCount),
			NextChargeMS: uint64(n.rNextChargeMS),
		},
	}
}

func (n *NoelBehavior) buildGiftThrowLocked(ctx *ActorContext) ([]FireEvent, bool) {
	gx, gy, ok := PickGroundDropLanding(ctx.Walls, ctx.PosX, ctx.PosY, ctx.Bounds, noelGiftRadii, n.pickRand)
	if !ok {
		return nil, false
	}
	tpl := noelGiftTemplates[n.pickRand(len(noelGiftTemplates))]
	dist := math.Hypot(float64(gx-ctx.PosX), float64(gy-ctx.PosY))
	spd := int16(math.Max(1, math.Round(dist)))
	var lifeMS int64
	keepFull := false
	if dist < 1 {
		spd = 1
		lifeMS = 1000
		keepFull = true
	}
	sGen := n.spawnGen
	camp := ctx.Camp
	actorID := ctx.ActorID

	return []FireEvent{{
		Template:            tpl,
		StartX:              ctx.PosX,
		StartY:              ctx.PosY,
		DestX:               gx,
		DestY:               gy,
		Speed:               spd,
		LifeMS:              lifeMS,
		KeepAliveFullLife:   keepFull,
		School:              "energy",
		IgnoreActors:        true,
		ThroughWalls:        true,
		SkipProjectileBlock: true,
		SkipDirectDamage:    true,
		BlowOnEnd:           true,
		OnEnd: func(endX, endY int16) ActionResult {
			endNow := n.now()
			n.mu.Lock()
			drop := n.gifts.Add(tpl, endX, endY, camp, sGen, endNow+noelGiftLifeMS, nil)
			n.mu.Unlock()
			return ActionResult{
				Objects: []ObjectEvent{{
					Template:       tpl,
					PosX:           endX,
					PosY:           endY,
					Camp:           camp,
					OwnerID:        actorID,
					LifeMS:         int(noelGiftLifeMS),
					ObjectKind:     4,
					SkipAutoRemove: true,
					OnSpawned: func(objID uint32) {
						n.mu.Lock()
						drop.ObjID = objID
						n.mu.Unlock()
					},
				}},
			}
		},
	}}, true
}

func (n *NoelBehavior) interruptReadyLocked(actorID uint32) ActionResult {
	if n.ready == nil {
		return ActionResult{}
	}
	skill := n.ready.skill
	n.ready = nil
	n.readySeq++
	return ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: actorID, SkillID: skill}},
	}
}

func (n *NoelBehavior) releaseBoxLocked(actorID uint32, ab *noelActiveBox, clearNPC bool, unfreezeTarget bool, hasBuffFrom func(uint32, uint32, uint32) bool) ActionResult {
	if ab == nil || ab.released {
		return ActionResult{}
	}
	ab.released = true
	var res ActionResult
	if !n.dead {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: noelBuffBoxSeal})
	}
	for _, bid := range noelBoxLockBuffs {
		if hasBuffFrom == nil || hasBuffFrom(ab.targetID, bid, actorID) {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ab.targetID, TemplateID: bid})
		}
	}
	if clearNPC && ab.boxID != 0 {
		res.Objects = append(res.Objects, ObjectEvent{
			Remove:          true,
			ObjectID:        ab.boxID,
			ObjectKind:      5,
			DestroyOnExpire: true,
		})
	}
	if unfreezeTarget {
		res.UnfreezeCooldownTargetIDs = []uint32{ab.targetID}
	}
	res.Cooldowns = []CooldownEvent{{
		SlotNo:        2,
		SkillID:       noelSkillSpace,
		CooldownMS:    ScaleCooldownMS(noelSpaceCDMS, ab.cdrPct),
		ExactCooldown: true,
	}}
	return res
}

func (n *NoelBehavior) startBoxOnTargetLocked(actorID uint32, camp uint8, pb *noelPendingBox, ax, ay int16, now int64) ActionResult {
	boxExpireMS := now + noelBoxDurationMS
	ab := &noelActiveBox{
		ep:        pb.ep,
		targetID:  pb.targetID,
		targetGen: pb.targetGen,
		expireMS:  boxExpireMS,
		cdrPct:    pb.cdrPct,
	}
	n.activeBoxes = append(n.activeBoxes, ab)

	var buffs []BuffEvent
	buffs = append(buffs, BuffEvent{Remove: true, TargetID: pb.targetID, TemplateID: noelBuffBoxTick})
	for _, bid := range noelBoxLockBuffs {
		buffs = append(buffs, BuffEvent{
			TargetID:   pb.targetID,
			TemplateID: bid,
			Stacks:     1,
			DurationMS: 8500,
		})
	}
	return ActionResult{
		FreezeCooldownTargetIDs: []uint32{pb.targetID},
		Moves: []MoveEvent{{
			TargetID: pb.targetID,
			DestX:    ax,
			DestY:    ay,
			Speed:    0,
			MoveType: 5,
		}},
		Objects: []ObjectEvent{{
			Template:           noelObjBox,
			ObjectKind:         5,
			PosX:               ax,
			PosY:               ay,
			Camp:               camp,
			OwnerID:            actorID,
			LifeMS:             int(noelBoxDurationMS),
			RegisterNPC:        true,
			SkipAutoRemove:     true,
			AllowWhenOwnerDead: true,
			SpawnHP:            noelBoxHP,
			SpawnMaxHP:         noelBoxHP,
			SpawnPvpKind:       "summon",
			SpawnDecayPct:      0.08,
			InitBuffs:          []uint32{noelObjBox},
			OnSpawned: func(objID uint32) {
				n.mu.Lock()
				ab.boxID = objID
				n.mu.Unlock()
			},
		}},
		Buffs: buffs,
	}
}

func (n *NoelBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	n.ensureInitLocked()
	if n.dead || n.ready != nil || ctx.SlotOnCD || (ctx.CanCastSlot != nil && !ctx.CanCastSlot(slotNo)) {
		return ActionResult{}
	}
	if ctx.PosX == destX && ctx.PosY == destY {
		return ActionResult{}
	}

	now := n.now()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       noelBasicSnow,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   noelBasicSnow,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				LifeMS:     850,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if n.eCount <= 0 {
			return ActionResult{}
		}
		n.eCount--
		if n.eNextChargeMS == 0 {
			n.eNextChargeMS = now + int64(ScaleCooldownMS(noelChargeCDMS, ctx.CDRPct))
		}
		giftFires, _ := n.buildGiftThrowLocked(ctx)
		n.readySeq++
		cast := &noelReadyCast{
			ep:    n.epoch,
			seq:   n.readySeq,
			slot:  1,
			skill: noelSkillE,
			destX: destX,
			destY: destY,
		}
		n.ready = cast
		sGen := n.spawnGen

		return ActionResult{
			BypassMPCost: true,
			Fires:        giftFires,
			Cooldowns: []CooldownEvent{{
				SlotNo:        1,
				SkillID:       noelSkillE,
				CooldownMS:    noelGapCDMS,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(n.eCount),
				NextChargeMS:  uint64(n.eNextChargeMS),
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: noelSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: noelWindupMS,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					defer n.mu.Unlock()
					if live == nil || n.dead || n.spawnGen != sGen || n.ready != cast || n.readySeq != cast.seq {
						return ActionResult{}
					}
					if live.Stunned || live.SelfExiled || (live.CanCastSlot != nil && !live.CanCastSlot(1)) {
						return n.interruptReadyLocked(ctx.ActorID)
					}
					n.ready = nil
					n.readySeq++
					if live.PosX == cast.destX && live.PosY == cast.destY {
						return ActionResult{}
					}
					tx, ty := Aimed(live.PosX, live.PosY, cast.destX, cast.destY, 10000, true)
					egAtk := live.EnergyAttack
					if egAtk <= 0 && ctx.Config != nil {
						egAtk = ctx.Config.Combat.EnergyAtk
					}
					return ActionResult{
						HealSelfFlat: int32(math.Round(2.25 * egAtk)),
						Fires: []FireEvent{{
							Template:         noelSkillE,
							StartX:           live.PosX,
							StartY:           live.PosY,
							DestX:            tx,
							DestY:            ty,
							Speed:            741,
							LifeMS:           13500,
							DamageMult:       2.25,
							AllyHealMult:     2.25,
							School:           "energy",
							Piercing:         true,
							ThroughWalls:     true,
							BlockEndsBullet:  true,
							SkipStructures:   true,
							SkipNPCTemplates: noelESkipNPCs,
							HitRadius:        84,
						}},
					}
				},
			}},
		}

	case 2:
		if n.spaceLockedByBoxLocked() {
			return ActionResult{}
		}
		giftFires, _ := n.buildGiftThrowLocked(ctx)
		n.spaceSeq++
		spSeq := n.spaceSeq
		n.spaceInFlight = true
		cdrPct := ctx.CDRPct
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 960, true)

		onSpaceMiss := func() ActionResult {
			n.mu.Lock()
			defer n.mu.Unlock()
			if n.spaceHitSeqs[spSeq] {
				delete(n.spaceHitSeqs, spSeq)
				return ActionResult{}
			}
			n.spaceInFlight = false
			return ActionResult{
				Cooldowns: []CooldownEvent{{
					SlotNo:        2,
					SkillID:       noelSkillSpace,
					CooldownMS:    ScaleCooldownMS(noelSpaceCDMS, cdrPct),
					ExactCooldown: true,
				}},
			}
		}

		spFire := FireEvent{
			Template:         noelSkillSpace,
			StartX:           ctx.PosX,
			StartY:           ctx.PosY,
			DestX:            tx,
			DestY:            ty,
			Speed:            873,
			LifeMS:           1100,
			HitRadius:        72,
			DamageMult:       0,
			SkipDirectDamage: true,
			SkipNPCs:         true,
			School:           "energy",
			ThroughWalls:     true,
			ChainHop:         int(spSeq),
			OnEnd:            func(_, _ int16) ActionResult { return onSpaceMiss() },
			OnBlocked:        onSpaceMiss,
		}
		fires := append(giftFires, spFire)
		return ActionResult{
			BypassMPCost: true,
			Fires:        fires,
		}

	case 3, 10:
		if n.rCount <= 0 {
			return ActionResult{}
		}
		n.rCount--
		if n.rNextChargeMS == 0 {
			n.rNextChargeMS = now + int64(ScaleCooldownMS(noelChargeCDMS, ctx.CDRPct))
		}
		giftFires, _ := n.buildGiftThrowLocked(ctx)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, false)
		n.readySeq++
		cast := &noelReadyCast{
			ep:    n.epoch,
			seq:   n.readySeq,
			slot:  10,
			skill: noelSkillR,
			destX: tx,
			destY: ty,
		}
		n.ready = cast
		sGen := n.spawnGen

		return ActionResult{
			BypassMPCost: true,
			Fires:        giftFires,
			Cooldowns: []CooldownEvent{{
				SlotNo:        10,
				SkillID:       noelSkillR,
				CooldownMS:    noelGapCDMS,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(n.rCount),
				NextChargeMS:  uint64(n.rNextChargeMS),
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: noelSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: noelWindupMS,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					defer n.mu.Unlock()
					if live == nil || n.dead || n.spawnGen != sGen || n.ready != cast || n.readySeq != cast.seq {
						return ActionResult{}
					}
					if live.Stunned || live.SelfExiled || (live.CanCastSlot != nil && !live.CanCastSlot(10)) {
						return n.interruptReadyLocked(ctx.ActorID)
					}
					n.ready = nil
					n.readySeq++
					dist := math.Hypot(float64(cast.destX-live.PosX), float64(cast.destY-live.PosY))
					spd := int16(math.Max(1, math.Round(dist*1000.0/700.0)))
					var rLifeMS int64
					rKeepFull := false
					if dist < 1 {
						spd = 1
						rLifeMS = 700
						rKeepFull = true
					}
					return ActionResult{
						Fires: []FireEvent{{
							Template:          noelSkillR,
							StartX:            live.PosX,
							StartY:            live.PosY,
							DestX:             cast.destX,
							DestY:             cast.destY,
							Speed:             spd,
							LifeMS:            rLifeMS,
							KeepAliveFullLife: rKeepFull,
							DamageMult:        0,
							IgnoreActors:      true,
							SkipDirectDamage:  true,
							BlockEndsBullet:   true,
							ThroughWalls:      true,
							BlowOnEnd:         true,
							OnEnd: func(endX, endY int16) ActionResult {
								n.mu.Lock()
								skipSelf := n.dead || n.spawnGen != sGen
								n.mu.Unlock()
								return ActionResult{
									AreaHits: []AreaHitEvent{{
										Shape:          "circle",
										Template:       noelSkillR,
										StartX:         endX,
										StartY:         endY,
										DestX:          endX,
										DestY:          endY,
										Radius:         120,
										ExactCenter:    true,
										School:         "energy",
										DamageMult:     1.65,
										AllyHealMult:   1.65,
										SkipCasterHeal: skipSelf,
										OnHitBuffs:     []uint32{noelBuffRSlow},
									}},
								}
							},
						}},
					}
				},
			}},
		}
	}

	return ActionResult{}
}

func (n *NoelBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil || template != noelSkillSpace {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	n.ensureInitLocked()
	spSeq := n.spaceSeq
	if ctx.ChainHop > 0 {
		spSeq = uint64(ctx.ChainHop)
	}
	if ctx.NonTankTarget || targetID == 0 || (targetID>>26) != 0 {
		n.spaceInFlight = false
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        2,
				SkillID:       noelSkillSpace,
				CooldownMS:    ScaleCooldownMS(noelSpaceCDMS, ctx.CDRPct),
				ExactCooldown: true,
			}},
		}
	}
	for _, a := range ctx.Actors {
		if a.ID == targetID && (!a.Alive || a.Untargetable || a.CCImmune) {
			n.spaceInFlight = false
			return ActionResult{
				Cooldowns: []CooldownEvent{{
					SlotNo:        2,
					SkillID:       noelSkillSpace,
					CooldownMS:    ScaleCooldownMS(noelSpaceCDMS, ctx.CDRPct),
					ExactCooldown: true,
				}},
			}
		}
	}

	n.spaceHitSeqs[spSeq] = true
	n.spaceInFlight = false
	var tgtGen uint32
	if ctx.TargetGen != nil {
		tgtGen = ctx.TargetGen(targetID)
	}
	now := n.now()
	pb := &noelPendingBox{
		ep:        n.epoch,
		targetID:  targetID,
		targetGen: tgtGen,
		x:         ctx.TargetX,
		y:         ctx.TargetY,
		spaceSeq:  spSeq,
		cdrPct:    ctx.CDRPct,
		lockAtMS:  now + int64(noelBoxWindupMS),
	}
	n.pendingBoxes = append(n.pendingBoxes, pb)

	buffs := []BuffEvent{
		{TargetID: targetID, TemplateID: noelSkillSpace, Stacks: 1, DurationMS: 1150},
		{
			TargetID:   targetID,
			TemplateID: noelBuffBoxTick,
			Stacks:     1,
			DurationMS: 1000,
			OnApplied: func(ver uint64) {
				n.mu.Lock()
				pb.ver = ver
				pb.verSet = true
				n.mu.Unlock()
			},
		},
	}
	if !n.dead {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: noelBuffBoxSeal, Stacks: 1, DurationMS: 10000})
	}

	camp := ctx.Camp
	actorID := ctx.ActorID
	return ActionResult{
		Buffs: buffs,
		Delayed: []DelayedAction{{
			DelayMS:     noelBoxWindupMS,
			RunEvenDead: true,
			Run: func() ActionResult {
				return ActionResult{} // handled via RunEx when ctx provides live state; kept fallback below
			},
			RunEx: func(live *DelayedContext) ActionResult {
				n.mu.Lock()
				defer n.mu.Unlock()
				idx := -1
				for i, cand := range n.pendingBoxes {
					if cand == pb {
						idx = i
						break
					}
				}
				if idx < 0 {
					return ActionResult{}
				}
				n.pendingBoxes = append(n.pendingBoxes[:idx], n.pendingBoxes[idx+1:]...)

				failBox := func() ActionResult {
					var fRes ActionResult
					if !n.dead {
						fRes.Buffs = []BuffEvent{{Remove: true, TargetID: actorID, TemplateID: noelBuffBoxSeal}}
					}
					fRes.Cooldowns = []CooldownEvent{{
						SlotNo:        2,
						SkillID:       noelSkillSpace,
						CooldownMS:    ScaleCooldownMS(noelSpaceCDMS, pb.cdrPct),
						ExactCooldown: true,
					}}
					return fRes
				}
				if live == nil {
					return failBox()
				}
				if live.IsTargetAlive != nil && !live.IsTargetAlive(pb.targetID) {
					return failBox()
				}
				if live.TargetGen != nil && pb.targetGen != 0 && live.TargetGen(pb.targetID) != pb.targetGen {
					return failBox()
				}
				if pb.verSet && live.HasBuffFrom != nil {
					if !live.HasBuffFrom(pb.targetID, noelBuffBoxTick, actorID) ||
						(live.BuffVersion != nil && live.BuffVersion(pb.targetID, noelBuffBoxTick) != pb.ver) {
						return failBox()
					}
				}
				ax, ay := pb.x, pb.y
				for _, a := range live.Actors {
					if a.ID == pb.targetID {
						if !a.Alive || a.Untargetable || a.CCImmune {
							return failBox()
						}
						ax, ay = a.X, a.Y
						break
					}
				}
				return n.startBoxOnTargetLocked(actorID, camp, pb, ax, ay, n.now())
			},
		}},
	}
}

func (n *NoelBehavior) OnControl(ctx *ActorContext, casterID uint32, templateID uint32) ActionResult {
	if ctx == nil || (casterID != 0 && casterID == ctx.ActorID && templateID != 0) {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.ready == nil || !noelWindupInterrupted(templateID, n.ready.slot) {
		return ActionResult{}
	}
	return n.interruptReadyLocked(ctx.ActorID)
}

func (n *NoelBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	if ctx.Killed {
		n.dead = true
		n.cooldownFrozen = false
		n.epoch++
		res := n.interruptReadyLocked(ctx.ActorID)
		return res
	}
	return ActionResult{}
}

func (n *NoelBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()

	n.ensureInitLocked()
	if nowMs <= 0 {
		nowMs = n.now()
	}
	var res ActionResult

	if !n.dead && !ctx.AttackerDead && !n.spawnBuffSent {
		n.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: noelPassiveGift,
			Stacks:     1,
			DurationMS: 0,
		})
	}

	if !n.cooldownFrozen {
		if n.catchUpChargeLocked(&n.eCount, &n.eNextChargeMS, nowMs, ctx.CDRPct) {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       1,
				SkillID:      noelSkillE,
				HasCount:     true,
				Count:        int8(n.eCount),
				NextChargeMS: uint64(n.eNextChargeMS),
			})
		}
		if n.catchUpChargeLocked(&n.rCount, &n.rNextChargeMS, nowMs, ctx.CDRPct) {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:       10,
				SkillID:      noelSkillR,
				HasCount:     true,
				Count:        int8(n.rCount),
				NextChargeMS: uint64(n.rNextChargeMS),
			})
		}
	}

	if n.ready != nil {
		if n.dead || ctx.AttackerDead || ctx.Stunned || ctx.SelfExiled || (ctx.CanCastSlot != nil && !ctx.CanCastSlot(n.ready.slot)) {
			intRes := n.interruptReadyLocked(ctx.ActorID)
			res.SkillStops = append(res.SkillStops, intRes.SkillStops...)
		}
	}

	// Poll dropped gifts (works even while Noel is dead for allied pickup)
	expiredGifts, pickedGifts := n.gifts.Poll(nowMs, noelGiftPickupR, ctx.Actors, func(a ActorPosSnapshot) bool {
		return a.Alive && a.Camp == ctx.Camp && !a.IsStructure && !a.Untargetable && !a.InStasis
	})
	for _, eg := range expiredGifts {
		if eg.ObjID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove:          true,
				ObjectID:        eg.ObjID,
				ObjectKind:      4,
				DestroyOnExpire: false,
			})
		}
	}
	for _, pg := range pickedGifts {
		if pg.Item.ObjID != 0 {
			res.Objects = append(res.Objects, ObjectEvent{
				Remove:          true,
				ObjectID:        pg.Item.ObjID,
				ObjectKind:      4,
				DestroyOnExpire: true,
			})
		}
		switch pg.Item.Template {
		case noelGiftPurple:
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   pg.Picker.ID,
				TemplateID: noelBuffPurple,
				Stacks:     1,
				DurationMS: 2000,
			})
		case noelGiftGreen:
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   pg.Picker.ID,
				TemplateID: noelBuffGreen,
				Stacks:     1,
				DurationMS: 3000,
			})
			res.Shields = append(res.Shields, ShieldEvent{
				TargetID:   pg.Picker.ID,
				CasterID:   ctx.ActorID,
				TemplateID: noelBuffGreen,
				MaxHPPct:   0.20,
				DurationMS: 3000,
			})
		}

		// Cooldown reward applies only if Noel is alive in the same life & not self-exiled/in-stasis
		if !n.dead && !ctx.AttackerDead && pg.Item.SpawnGen == n.spawnGen && !ctx.SelfExiled {
			isRed := pg.Item.Template == noelGiftRed
			// garage.json 329101: -1000ms for all Noel skills; Red gift 329105 gives additional -20% on E & R (NOT Space)
			res.CooldownPcts = append(res.CooldownPcts, CooldownPctEvent{
				SlotNo:   2,
				SkillID:  noelSkillSpace,
				ReduceMS: 1000,
			})
			if !n.cooldownFrozen {
				if n.reduceChargeLocked(&n.eCount, &n.eNextChargeMS, nowMs, 1000, isRed, ctx.CDRPct) {
					res.Cooldowns = append(res.Cooldowns, CooldownEvent{
						SlotNo:       1,
						SkillID:      noelSkillE,
						HasCount:     true,
						Count:        int8(n.eCount),
						NextChargeMS: uint64(n.eNextChargeMS),
					})
				}
				if n.reduceChargeLocked(&n.rCount, &n.rNextChargeMS, nowMs, 1000, isRed, ctx.CDRPct) {
					res.Cooldowns = append(res.Cooldowns, CooldownEvent{
						SlotNo:       10,
						SkillID:      noelSkillR,
						HasCount:     true,
						Count:        int8(n.rCount),
						NextChargeMS: uint64(n.rNextChargeMS),
					})
				}
			}
		}
	}

	// Track active NoelBoxes (early destruction, victim death/respawn, round reset, or 8s timeout) -> release target, unfreeze valid CDs, start Noel Space 25s CD
	if len(n.activeBoxes) > 0 {
		kept := n.activeBoxes[:0]
		for _, ab := range n.activeBoxes {
			destroyedEarly := false
			if ab.boxID != 0 {
				foundInNPCs := false
				foundAlive := false
				for _, npc := range ctx.NPCs {
					if npc.ID == ab.boxID {
						foundInNPCs = true
						if npc.Alive && npc.HP > 0 {
							foundAlive = true
							ab.seenAlive = true
						}
						break
					}
				}
				if (ab.seenAlive && !foundAlive) || (foundInNPCs && !foundAlive) {
					destroyedEarly = true
				}
			}
			targetAlive := ctx.IsTargetAlive == nil || ctx.IsTargetAlive(ab.targetID)
			targetSameGen := ab.targetGen == 0 || ctx.TargetGen == nil || ctx.TargetGen(ab.targetID) == ab.targetGen
			expired := nowMs >= ab.expireMS
			if expired || destroyedEarly || !targetAlive || !targetSameGen {
				clearNPC := (expired && !destroyedEarly) || (!destroyedEarly && (!targetAlive || !targetSameGen))
				rel := n.releaseBoxLocked(ctx.ActorID, ab, clearNPC, targetAlive && targetSameGen, ctx.HasBuffFrom)
				res.Buffs = append(res.Buffs, rel.Buffs...)
				res.Objects = append(res.Objects, rel.Objects...)
				res.UnfreezeCooldownTargetIDs = append(res.UnfreezeCooldownTargetIDs, rel.UnfreezeCooldownTargetIDs...)
				res.Cooldowns = append(res.Cooldowns, rel.Cooldowns...)
				continue
			}
			kept = append(kept, ab)
		}
		n.activeBoxes = kept
	}

	return res
}
