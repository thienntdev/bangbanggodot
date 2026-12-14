package game

import (
	"math"
	"sync"
	"time"
)

const (
	kiTankID uint32 = 10000096

	kiBasicNormal uint32 = 371100
	kiPassive1    uint32 = 371101
	kiPassive2    uint32 = 371102
	kiBasicBlade  uint32 = 371131
	kiBuffLifest  uint32 = 371132

	kiBuffRescue   uint32 = 371111
	kiBuffRescueFX uint32 = 371113
	kiBuffEmpSlot  uint32 = 371121
	kiBuffEmpSpd   uint32 = 371122
	kiBuffEmpMove  uint32 = 371123
	kiBuffEmp4     uint32 = 371124

	kiSkillE     uint32 = 371201
	kiBuffECarry uint32 = 371221
	kiSkillEWSlam uint32 = 371231
	kiBuffEStun  uint32 = 371232

	kiSkillSpace uint32 = 371301
	kiBuffSp2    uint32 = 371302
	kiBuffSpStun uint32 = 371305
	kiBuffSpVan  uint32 = 371306
	kiBuffSpEnd  uint32 = 371307
	kiObjSpEnd   uint32 = 371308
	kiSkillSpFin uint32 = 371321
	kiBuffSpCut1 uint32 = 371312
	kiBuffSpCut2 uint32 = 371313
	kiBuffSpCut3 uint32 = 371314

	kiSkillR    uint32 = 371401
	kiObjRStart uint32 = 371402
	kiObjREnd   uint32 = 371404
	kiBuffRDeb  uint32 = 371405
	kiObjRVis   uint32 = 371411

	kiBasicSpeed = 583 // round(408 * 1000 / 700) from SkillTemplate 371100
	kiBladeSpeed = 800 // round(480 * 1000 / 600) from SkillTemplate 371131
)

func init() {
	RegisterTankBehavior(kiTankID, func() ActorBehavior {
		return &KiritoBehavior{rSlotNo: 10}
	})
}

type kiDashState struct {
	actorID       uint32
	ep            uint64
	dEp           uint64
	startX        int16
	startY        int16
	lastX         int16
	lastY         int16
	destX         int16
	destY         int16
	startAt       int64
	prevAt        int64
	endAt         int64
	wall          bool
	power         float64
	scaledSpd     float64
	hits          map[uint32]bool
	carried       map[uint32]bool
	walls         []WallRect
	bounds        ArenaBounds
	hasBuffFrom   func(targetID, buffTpl, casterID uint32) bool
	isTargetAlive func(targetID uint32) bool
}

type kiCarryState struct {
	actorID     uint32
	targetID    uint32
	ep          uint64
	startX      int16
	startY      int16
	destX       int16
	destY       int16
	startAt     int64
	endAt       int64
	wall        bool
	power       float64
	hasBuffFrom func(targetID, buffTpl, casterID uint32) bool
}

type kiVanishState struct {
	actorID uint32
	slot    uint8
	ep      uint64
	vEp     uint64
	startX  int16
	startY  int16
	destX   int16
	destY   int16
	power   float64
	untilMS int64
	objID1  uint32
}

// KiritoBehavior implements Kirito (10000096) matching kirito_actions.py.
type KiritoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	dead          bool
	empEpoch      uint64
	empSlotActive bool
	empUntilMS    int64
	rescueNextMS  int64

	rSlotNo      uint8
	readyEpoch   uint64
	readyUntilMS int64
	readySkill   uint32
	rVisObjID    uint32

	dashEpoch uint64
	dash      *kiDashState

	vanishEpoch   uint64
	vanishUntilMS int64
	vanish        *kiVanishState
}

func kiDashWalls(ctx *ActorContext) []WallRect {
	if ctx == nil {
		return nil
	}
	if ctx.DashWalls != nil {
		return ctx.DashWalls
	}
	return ctx.Walls
}

func kiLiveDashWalls(live *DelayedContext, fallback []WallRect) []WallRect {
	if live != nil && live.DashWalls != nil {
		return live.DashWalls
	}
	return fallback
}

func kiPhysPower(ctx *ActorContext) float64 {
	if ctx == nil {
		return 258
	}
	if ctx.PhysAttack > 0 {
		return ctx.PhysAttack
	}
	if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
		return ctx.Config.Combat.Attack
	}
	return 258
}

func kiSlot0CD(ctx *ActorContext) uint32 {
	if ctx != nil && ctx.FireIntervalMS > 0 {
		return ctx.FireIntervalMS
	}
	base := uint32(1357)
	if ctx != nil && ctx.Config != nil && ctx.Config.FireRateMS > 0 {
		base = uint32(ctx.Config.FireRateMS)
	}
	return GetGamePace().ScaleFireRateMS(base)
}

func (k *KiritoBehavior) IsMoveLocked(nowMS int64) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.dead {
		return false
	}
	return k.readyUntilMS > nowMS || (k.vanish != nil && k.vanishUntilMS > nowMS)
}

// UpdateChannelAim updates the final strike direction during Space (slot 2) vanish (msg 514).
func (k *KiritoBehavior) UpdateChannelAim(destX, destY int16) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.dead || k.vanish == nil || k.vanish.slot != 2 {
		return false
	}
	k.vanish.destX = destX
	k.vanish.destY = destY
	return true
}

func (k *KiritoBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.epoch++
	k.dead = false
	k.empEpoch++
	k.empSlotActive = false
	k.empUntilMS = 0
	k.readyEpoch++
	k.readyUntilMS = 0
	k.readySkill = 0
	k.rVisObjID = 0
	if k.rSlotNo != 3 && k.rSlotNo != 10 {
		k.rSlotNo = 10
	}
	k.dashEpoch++
	k.dash = nil
	k.vanishEpoch++
	k.vanishUntilMS = 0
	k.vanish = nil
}

func (k *KiritoBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: kiPassive1, InstID: kiPassive1, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: kiPassive2, InstID: kiPassive2, Stacks: 1, DurationMS: 0},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           0,
			SkillID:          kiBasicNormal,
			PreserveCooldown: true,
		}},
	}
}

func (k *KiritoBehavior) isBusyLocked(now int64) bool {
	if k.dead {
		return true
	}
	if k.readyUntilMS > now {
		return true
	}
	if k.vanish != nil && k.vanishUntilMS > now {
		return true
	}
	if k.dash != nil && now < k.dash.endAt {
		return true
	}
	return false
}

func (k *KiritoBehavior) empowerLocked(actorID uint32, ep uint64, now int64) ActionResult {
	if k.dead || k.epoch != ep {
		return ActionResult{}
	}
	k.empUntilMS = now + 3000
	k.empSlotActive = true
	k.empEpoch++
	eEp := k.empEpoch
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: actorID, CasterID: actorID, TemplateID: kiBuffEmpSlot, InstID: kiBuffEmpSlot, Stacks: 1, DurationMS: 3000},
			{TargetID: actorID, CasterID: actorID, TemplateID: kiBuffEmpSpd, InstID: kiBuffEmpSpd, Stacks: 1, DurationMS: 1500},
			{TargetID: actorID, CasterID: actorID, TemplateID: kiBuffEmpMove, InstID: kiBuffEmpMove, Stacks: 1, DurationMS: 2000},
			{TargetID: actorID, CasterID: actorID, TemplateID: kiBuffEmp4, InstID: kiBuffEmp4, Stacks: 1, DurationMS: 2000},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           0,
			SkillID:          kiBasicBlade,
			PreserveCooldown: true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 3000,
			Run: func() ActionResult {
				k.mu.Lock()
				defer k.mu.Unlock()
				if k.dead || k.epoch != ep || k.empEpoch != eEp || !k.empSlotActive {
					return ActionResult{}
				}
				k.empSlotActive = false
				k.empUntilMS = 0
				return ActionResult{
					Buffs: []BuffEvent{{Remove: true, TargetID: actorID, TemplateID: kiBuffEmpSpd, InstID: kiBuffEmpSpd}},
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:           0,
						SkillID:          kiBasicNormal,
						PreserveCooldown: true,
					}},
				}
			},
		}},
	}
}

func (k *KiritoBehavior) endVanishLocked(now int64) ActionResult {
	v := k.vanish
	if v == nil {
		return ActionResult{}
	}
	k.vanish = nil
	k.vanishUntilMS = 0
	k.vanishEpoch++
	var out ActionResult
	for _, bid := range []uint32{kiBuffSpVan, kiSkillR, kiBuffSp2} {
		out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: v.actorID, TemplateID: bid, InstID: bid})
	}
	if v.objID1 != 0 {
		out.Objects = append(out.Objects, ObjectEvent{Remove: true, ObjectID: v.objID1, DestroyOnExpire: true})
	}
	if k.rVisObjID != 0 {
		out.Objects = append(out.Objects, ObjectEvent{Remove: true, ObjectID: k.rVisObjID, DestroyOnExpire: false})
		k.rVisObjID = 0
	}
	return out
}

func (k *KiritoBehavior) interruptLocked(actorID uint32, curX, curY int16, now int64) ActionResult {
	if k.vanish != nil && !k.dead {
		// Python: if self.vanish and self.alive: return []
		return ActionResult{}
	}
	var out ActionResult
	if k.readySkill != 0 || k.readyUntilMS > now {
		sk := k.readySkill
		k.readyUntilMS = 0
		k.readySkill = 0
		k.readyEpoch++
		if sk != 0 {
			out.SkillStops = append(out.SkillStops, SkillStopEvent{CasterID: actorID, SkillID: sk})
		}
		if k.rVisObjID != 0 {
			out.Objects = append(out.Objects, ObjectEvent{Remove: true, ObjectID: k.rVisObjID, DestroyOnExpire: false})
			k.rVisObjID = 0
		}
	}
	if k.dash != nil {
		k.dash = nil
		k.dashEpoch++
		out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: kiSkillE, InstID: kiSkillE})
		out.Moves = append(out.Moves, MoveEvent{TargetID: 0, DestX: curX, DestY: curY, Speed: 0, MoveType: 5})
	}
	if k.dead && k.vanish != nil {
		vanOut := k.endVanishLocked(now)
		out.Buffs = append(out.Buffs, vanOut.Buffs...)
		out.Objects = append(out.Objects, vanOut.Objects...)
	}
	return out
}

func (k *KiritoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	if k.dash != nil && now >= k.dash.endAt {
		k.dash = nil
	}
	if ctx.SlotOnCD || k.isBusyLocked(now) {
		return ActionResult{}
	}
	epoch := k.epoch

	switch slotNo {
	case 0:
		if ctx.PosX == destX && ctx.PosY == destY {
			return ActionResult{}
		}
		fireIV := kiSlot0CD(ctx)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, true)
		fires := []FireEvent{{
			Template:   kiBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      tx,
			DestY:      ty,
			Speed:      kiBasicSpeed,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}}
		if k.empSlotActive && k.empUntilMS > now {
			k.empSlotActive = false
			k.empUntilMS = 0
			k.empEpoch++
			base := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
			for _, deg := range []float64{-144, -72, 72, 144} {
				rad := base + deg*math.Pi/180.0
				ex := ctx.PosX + int16(math.Round(480*math.Cos(rad)))
				ey := ctx.PosY + int16(math.Round(480*math.Sin(rad)))
				fires = append(fires, FireEvent{
					Template:   kiBasicBlade,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      ex,
					DestY:      ey,
					Speed:      kiBladeSpeed,
					DamageMult: 0.75,
					School:     "physical",
					Basic:      true,
					Lifesteal:  0.25,
				})
			}
			return ActionResult{
				Fires: fires,
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSlot, InstID: kiBuffEmpSlot},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSpd, InstID: kiBuffEmpSpd},
				},
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           0,
					SkillID:          kiBasicNormal,
					PreserveCooldown: true,
				}},
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       kiBasicNormal,
					CooldownMS:    fireIV,
					ExactCooldown: true,
				}},
			}
		}
		return ActionResult{
			Fires: fires,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       kiBasicNormal,
				CooldownMS:    fireIV,
				ExactCooldown: true,
			}},
		}

	case 1:
		startX, startY := ctx.PosX, ctx.PosY
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 336, true)
		walls := kiDashWalls(ctx)
		lx, ly := ClipTankMotion(walls, startX, startY, tx, ty, ctx.Bounds)
		castWall := lx != tx || ly != ty
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		scaledSpd := float64(GetGamePace().ScaleDashSpeed(1200))
		if scaledSpd <= 0 {
			scaledSpd = 1200
		}
		durMS := int(math.Max(1, math.Round(dist*1000.0/scaledSpd)))

		k.dashEpoch++
		d := &kiDashState{
			actorID:       ctx.ActorID,
			ep:            epoch,
			dEp:           k.dashEpoch,
			startX:        startX,
			startY:        startY,
			lastX:         startX,
			lastY:         startY,
			destX:         lx,
			destY:         ly,
			startAt:       now,
			prevAt:        now,
			endAt:         now + int64(durMS),
			wall:          castWall,
			power:         kiPhysPower(ctx),
			scaledSpd:     scaledSpd,
			hits:          make(map[uint32]bool),
			carried:       make(map[uint32]bool),
			walls:         walls,
			bounds:        ctx.Bounds,
			hasBuffFrom:   ctx.HasBuffFrom,
			isTargetAlive: ctx.IsTargetAlive,
		}
		k.dash = d

		stepMS := 20
		if durMS < stepMS {
			stepMS = durMS
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: kiSkillE, CooldownMS: 6000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 1200, MoveType: 3}},
			Buffs:     []BuffEvent{{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: kiSkillE, InstID: kiSkillE, Stacks: 1, DurationMS: uint32(durMS)}},
			Delayed: []DelayedAction{{
				DelayMS: stepMS,
				Run: func() ActionResult {
					return k.runDashStep(d, nil, time.Now().UnixMilli())
				},
				RunEx: func(live *DelayedContext) ActionResult {
					return k.runDashStep(d, live, time.Now().UnixMilli())
				},
			}},
		}

	case 2:
		sx, sy := ctx.PosX, ctx.PosY
		aimX, aimY := destX, destY
		if (aimX == sx && aimY == sy) || (aimX == 0 && aimY == 0) {
			aimX, aimY = sx+224, sy
		}
		k.vanishEpoch++
		v := &kiVanishState{
			actorID: ctx.ActorID,
			slot:    2,
			ep:      epoch,
			vEp:     k.vanishEpoch,
			startX:  sx,
			startY:  sy,
			destX:   aimX,
			destY:   aimY,
			power:   kiPhysPower(ctx),
			untilMS: now + 1500,
		}
		k.vanish = v
		k.vanishUntilMS = v.untilMS

		delayed := make([]DelayedAction, 0, 16)
		for i := 0; i < 15; i++ {
			idx := i
			delayed = append(delayed, DelayedAction{
				DelayMS: 100 * idx,
				Run: func() ActionResult {
					return k.runSpaceCut(v, idx)
				},
			})
		}
		delayed = append(delayed, DelayedAction{
			DelayMS: 1500,
			Run: func() ActionResult {
				return k.runSpaceFinal(v, time.Now().UnixMilli())
			},
		})

		return ActionResult{
			ImmuneMS:  1500,
			Skills:    []SkillEvent{{Template: kiSkillSpace, StartX: sx, StartY: sy, DestX: aimX, DestY: aimY}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: kiSkillSpace, CooldownMS: 25000}},
			Objects: []ObjectEvent{{
				Template:        kiSkillSpace,
				PosX:            sx,
				PosY:            sy,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          1500,
				OnSpawned: func(objID uint32) {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.vanish == v && k.epoch == v.ep && k.vanishEpoch == v.vEp {
						v.objID1 = objID
					}
				},
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: kiBuffSpVan, InstID: kiBuffSpVan, Stacks: 1, DurationMS: 1500},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: kiBuffSp2, InstID: kiBuffSp2, Stacks: 1, DurationMS: 1500},
			},
			Delayed: delayed,
		}

	case 3, 10:
		startX, startY := ctx.PosX, ctx.PosY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 360 {
			return ActionResult{}
		}
		if ctx.Bounds.Right > ctx.Bounds.Left && ctx.Bounds.Bottom > ctx.Bounds.Top {
			if destX < ctx.Bounds.Left || destX > ctx.Bounds.Right || destY < ctx.Bounds.Top || destY > ctx.Bounds.Bottom {
				return ActionResult{}
			}
		}
		k.rSlotNo = 10
		k.readyEpoch++
		rEp := k.readyEpoch
		k.readyUntilMS = now + 50
		k.readySkill = kiSkillR
		k.rVisObjID = 0
		power := kiPhysPower(ctx)
		fallbackWalls := kiDashWalls(ctx)
		fallbackBounds := ctx.Bounds
		camp := ctx.Camp
		actorID := ctx.ActorID

		k.vanishEpoch++
		v := &kiVanishState{
			actorID: actorID,
			slot:    slotNo,
			ep:      epoch,
			vEp:     k.vanishEpoch,
			startX:  startX,
			startY:  startY,
			destX:   destX,
			destY:   destY,
			power:   power,
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: kiSkillR, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: kiSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:        kiObjRVis,
				PosX:            destX,
				PosY:            destY,
				Camp:            camp,
				OwnerID:         actorID,
				DestroyOnExpire: true,
				LifeMS:          450,
				OnSpawned: func(objID uint32) {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch == epoch && k.readyEpoch == rEp {
						k.rVisObjID = objID
					}
				},
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 50,
					Run: func() ActionResult {
						return k.runRBlink(v, rEp, fallbackWalls, fallbackBounds, camp, startX, startY, nil, time.Now().UnixMilli())
					},
					RunEx: func(live *DelayedContext) ActionResult {
						return k.runRBlink(v, rEp, fallbackWalls, fallbackBounds, camp, startX, startY, live, time.Now().UnixMilli())
					},
				},
				{
					DelayMS: 550,
					Run: func() ActionResult {
						return k.runRLand(v, time.Now().UnixMilli())
					},
				},
			},
		}
	}

	return ActionResult{}
}

func (k *KiritoBehavior) runDashStep(d *kiDashState, live *DelayedContext, execNow int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if d == nil || k.dash != d || k.dead || k.epoch != d.ep || k.dashEpoch != d.dEp {
		return ActionResult{}
	}
	if live != nil && live.Controlled {
		return k.interruptLocked(d.actorID, live.PosX, live.PosY, execNow)
	}
	dur := float64(d.endAt - d.startAt)
	currFrac := 1.0
	if dur > 0 {
		currFrac = math.Max(0, math.Min(1, float64(execNow-d.startAt)/dur))
	}
	prevX, prevY := d.lastX, d.lastY
	currX := int16(math.Round(float64(d.startX) + float64(d.destX-d.startX)*currFrac))
	currY := int16(math.Round(float64(d.startY) + float64(d.destY-d.startY)*currFrac))
	liveWalls := kiLiveDashWalls(live, d.walls)
	liveBounds := d.bounds
	if live != nil && live.Bounds.Right > live.Bounds.Left {
		liveBounds = live.Bounds
	}
	clippedMid := false
	if live != nil && live.DashWalls != nil {
		cx, cy := ClipTankMotion(liveWalls, prevX, prevY, currX, currY, liveBounds)
		if cx != currX || cy != currY {
			d.wall = true
			d.destX, d.destY = cx, cy
			currX, currY = cx, cy
			clippedMid = true
		}
	}
	d.lastX, d.lastY = currX, currY
	segDestX, segDestY := currX, currY
	var segLen float64
	if currX == prevX && currY == prevY {
		segDestX, segDestY = d.destX, d.destY
	} else {
		segLen = math.Hypot(float64(currX-prevX), float64(currY-prevY))
	}

	var actorsSnap []ActorPosSnapshot
	var liveAlive func(uint32) bool
	if live != nil {
		actorsSnap = live.Actors
		liveAlive = live.IsTargetAlive
	}

	stepHit := AreaHitEvent{
		Shape:                  "rect",
		Template:               kiSkillE,
		StartX:                 prevX,
		StartY:                 prevY,
		DestX:                  segDestX,
		DestY:                  segDestY,
		Radius:                 segLen,
		HalfWidth:              0,
		School:                 "physical",
		DamageMult:             1.0,
		HitSet:                 d.hits,
		CountNPCHitsInCallback: true,
		OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
			if hpLossCount <= 0 {
				return ActionResult{}
			}
			k.mu.Lock()
			defer k.mu.Unlock()
			return k.empowerLocked(d.actorID, d.ep, time.Now().UnixMilli())
		},
		OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
			k.mu.Lock()
			defer k.mu.Unlock()
			if k.dead || k.epoch != d.ep {
				return ActionResult{}
			}
			var out ActionResult
			carryNow := time.Now().UnixMilli()
			for _, tid := range hitTargets {
				if d.carried[tid] {
					continue
				}
				if (liveAlive != nil && !liveAlive(tid)) || (d.isTargetAlive != nil && !d.isTargetAlive(tid)) {
					continue
				}
				var snap ActorPosSnapshot
				found := false
				for _, a := range actorsSnap {
					if a.ID == tid {
						snap = a
						found = true
						break
					}
				}
				if found && (!snap.Alive || snap.CCImmune) {
					continue
				}
				d.carried[tid] = true
				tStartX, tStartY := currX, currY
				if found {
					tStartX, tStartY = snap.X, snap.Y
				}
				tDestX, tDestY := ClipTankMotion(liveWalls, tStartX, tStartY, d.destX, d.destY, liveBounds)
				carryWall := d.wall || tDestX != d.destX || tDestY != d.destY
				cDist := math.Hypot(float64(tDestX-tStartX), float64(tDestY-tStartY))
				cDur := int64(math.Max(1, math.Round(cDist*1000.0/d.scaledSpd)))

				carry := &kiCarryState{
					actorID:     d.actorID,
					targetID:    tid,
					ep:          d.ep,
					startX:      tStartX,
					startY:      tStartY,
					destX:       tDestX,
					destY:       tDestY,
					startAt:     carryNow,
					endAt:       carryNow + cDur,
					wall:        carryWall,
					power:       d.power,
					hasBuffFrom: d.hasBuffFrom,
				}
				out.Moves = append(out.Moves, MoveEvent{
					TargetID: tid,
					DestX:    tDestX,
					DestY:    tDestY,
					Speed:    1200,
					MoveType: 1,
				})
				out.Buffs = append(out.Buffs, BuffEvent{
					TargetID:   tid,
					CasterID:   d.actorID,
					TemplateID: kiBuffECarry,
					InstID:     kiBuffECarry,
					Stacks:     1,
					DurationMS: 2000,
				})
				step := 20
				if cDur < int64(step) {
					step = int(cDur)
				}
				out.Delayed = append(out.Delayed, DelayedAction{
					DelayMS:     step,
					RunEvenDead: true,
					Run: func() ActionResult {
						return k.runCarryStep(carry, nil, time.Now().UnixMilli())
					},
					RunEx: func(nextLive *DelayedContext) ActionResult {
						return k.runCarryStep(carry, nextLive, time.Now().UnixMilli())
					},
				})
			}
			return out
		},
	}

	res := ActionResult{
		AreaHits: []AreaHitEvent{stepHit},
	}
	if clippedMid {
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: currX, DestY: currY, Speed: 0, MoveType: 5})
	}
	if clippedMid || execNow >= d.endAt {
		k.dash = nil
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: d.actorID, TemplateID: kiSkillE, InstID: kiSkillE})
		return res
	}
	d.prevAt = execNow
	rem := int(d.endAt - execNow)
	if rem > 20 {
		rem = 20
	}
	if rem < 1 {
		rem = 1
	}
	res.Delayed = append(res.Delayed, DelayedAction{
		DelayMS: rem,
		Run: func() ActionResult {
			return k.runDashStep(d, nil, time.Now().UnixMilli())
		},
		RunEx: func(nextLive *DelayedContext) ActionResult {
			return k.runDashStep(d, nextLive, time.Now().UnixMilli())
		},
	})
	return res
}

func (k *KiritoBehavior) runCarryStep(c *kiCarryState, live *DelayedContext, execNow int64) ActionResult {
	if c == nil {
		return ActionResult{}
	}
	if live != nil {
		var snap ActorPosSnapshot
		found := false
		for _, a := range live.Actors {
			if a.ID == c.targetID {
				snap = a
				found = true
				break
			}
		}
		if found && !snap.Alive {
			return ActionResult{
				Buffs: []BuffEvent{{Remove: true, TargetID: c.targetID, TemplateID: kiBuffECarry, InstID: kiBuffECarry}},
			}
		}
		if c.hasBuffFrom != nil && !c.hasBuffFrom(c.targetID, kiBuffECarry, c.actorID) {
			return ActionResult{
				Buffs: []BuffEvent{{Remove: true, TargetID: c.targetID, TemplateID: kiBuffECarry, InstID: kiBuffECarry}},
			}
		}
		if found && execNow < c.endAt && c.endAt > c.startAt {
			frac := math.Max(0, math.Min(1, float64(execNow-c.startAt)/float64(c.endAt-c.startAt)))
			expX := float64(c.startX) + float64(c.destX-c.startX)*frac
			expY := float64(c.startY) + float64(c.destY-c.startY)*frac
			if math.Hypot(float64(snap.X)-expX, float64(snap.Y)-expY) > 96 {
				return ActionResult{
					Buffs: []BuffEvent{{Remove: true, TargetID: c.targetID, TemplateID: kiBuffECarry, InstID: kiBuffECarry}},
				}
			}
		}
	}
	if execNow < c.endAt {
		rem := int(c.endAt - execNow)
		if rem > 20 {
			rem = 20
		}
		if rem < 1 {
			rem = 1
		}
		return ActionResult{
			Delayed: []DelayedAction{{
				DelayMS:     rem,
				RunEvenDead: true,
				Run: func() ActionResult {
					return k.runCarryStep(c, nil, time.Now().UnixMilli())
				},
				RunEx: func(nextLive *DelayedContext) ActionResult {
					return k.runCarryStep(c, nextLive, time.Now().UnixMilli())
				},
			}},
		}
	}

	out := ActionResult{
		Buffs: []BuffEvent{{Remove: true, TargetID: c.targetID, TemplateID: kiBuffECarry, InstID: kiBuffECarry}},
	}
	if !c.wall {
		return out
	}

	out.AreaHits = []AreaHitEvent{{
		Shape:      "circle",
		TargetID:   c.targetID,
		Template:   kiSkillEWSlam,
		StartX:     c.destX,
		StartY:     c.destY,
		DestX:      c.destX,
		DestY:      c.destY,
		Radius:     144,
		School:     "physical",
		DamageMult: 1.45,
		OnHitBuffs: []uint32{kiBuffEStun},
		SkipNPCs:   true,
	}}
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.dead && k.epoch == c.ep {
		out.HealSelfFlat = int32(math.Round(c.power))
		emp := k.empowerLocked(c.actorID, c.ep, execNow)
		out.Buffs = append(out.Buffs, emp.Buffs...)
		out.SlotSwaps = append(out.SlotSwaps, emp.SlotSwaps...)
		out.Delayed = append(out.Delayed, emp.Delayed...)
	}
	return out
}

func (k *KiritoBehavior) runSpaceCut(v *kiVanishState, index int) ActionResult {
	k.mu.Lock()
	if v == nil || k.vanish != v || k.dead || k.epoch != v.ep || k.vanishEpoch != v.vEp {
		k.mu.Unlock()
		return ActionResult{}
	}
	sx, sy := v.startX, v.startY
	curDX, curDY := v.destX, v.destY
	k.mu.Unlock()

	out := ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:                  "circle",
			Template:               kiSkillSpace,
			StartX:                 sx,
			StartY:                 sy,
			DestX:                  sx,
			DestY:                  sy,
			Radius:                 216,
			ExactCenter:            true,
			SplitByHitCount:        true,
			CountNPCHitsInCallback: true,
			School:                 "physical",
			DamageMult:             0.4,
			OnHitBuffs:      []uint32{kiBuffSpCut1, kiBuffSpCut2, kiBuffSpCut3},
			OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
				if hpLossCount <= 0 {
					return ActionResult{}
				}
				k.mu.Lock()
				defer k.mu.Unlock()
				return k.empowerLocked(v.actorID, v.ep, time.Now().UnixMilli())
			},
		}},
	}
	if index == 14 {
		rx, ry := Aimed(sx, sy, curDX, curDY, 224, true)
		if rx == sx && ry == sy {
			rx, ry = sx+224, sy
		}
		out.Skills = []SkillEvent{{Template: kiSkillSpFin, StartX: sx, StartY: sy, DestX: rx, DestY: ry, Ready: 1}}
	}
	return out
}

func (k *KiritoBehavior) runSpaceFinal(v *kiVanishState, execNow int64) ActionResult {
	k.mu.Lock()
	if v == nil || k.vanish != v || k.dead || k.epoch != v.ep || k.vanishEpoch != v.vEp {
		k.mu.Unlock()
		return ActionResult{}
	}
	endRes := k.endVanishLocked(execNow)
	sx, sy := v.startX, v.startY
	curDX, curDY := v.destX, v.destY
	k.mu.Unlock()

	fx, fy := Aimed(sx, sy, curDX, curDY, 224, true)
	if fx == sx && fy == sy {
		fx, fy = sx+224, sy
	}

	out := ActionResult{
		Buffs:  endRes.Buffs,
		Skills: []SkillEvent{{Template: kiSkillSpFin, StartX: sx, StartY: sy, DestX: fx, DestY: fy}},
		Objects: append(endRes.Objects, ObjectEvent{
			Template:        kiObjSpEnd,
			PosX:            sx,
			PosY:            sy,
			OwnerID:         v.actorID,
			DestroyOnExpire: false,
			LifeMS:          100,
		}),
		AreaHits: []AreaHitEvent{{
			Shape:                  "rect",
			Template:               kiSkillSpFin,
			StartX:                 sx,
			StartY:                 sy,
			DestX:                  fx,
			DestY:                  fy,
			Radius:                 224,
			HalfWidth:              150,
			ExactCenter:            true,
			SplitByHitCount:        true,
			CountNPCHitsInCallback: true,
			School:                 "physical",
			DamageMult:             1.75,
			ExtraTrueMissingPct: 0.20,
			OnHitBuffs:          []uint32{kiBuffSpStun, kiBuffSpEnd},
			OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
				if hpLossCount <= 0 {
					return ActionResult{}
				}
				k.mu.Lock()
				defer k.mu.Unlock()
				return k.empowerLocked(v.actorID, v.ep, time.Now().UnixMilli())
			},
		}},
	}
	return out
}

func (k *KiritoBehavior) runRBlink(v *kiVanishState, rEp uint64, fallbackWalls []WallRect, fallbackBounds ArenaBounds, camp uint8, fallbackX, fallbackY int16, live *DelayedContext, execNow int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if v == nil || k.dead || k.epoch != v.ep || k.readyEpoch != rEp || k.readySkill != kiSkillR {
		return ActionResult{}
	}
	liveX, liveY := fallbackX, fallbackY
	if live != nil {
		liveX, liveY = live.PosX, live.PosY
		if live.Controlled {
			return k.interruptLocked(v.actorID, liveX, liveY, execNow)
		}
	}
	k.readyUntilMS = 0
	k.readySkill = 0
	walls := kiLiveDashWalls(live, fallbackWalls)
	bounds := fallbackBounds
	if live != nil && live.Bounds.Right > live.Bounds.Left {
		bounds = live.Bounds
	}
	lx, ly := ClearTankLanding(walls, liveX, liveY, v.destX, v.destY, bounds)
	v.startX, v.startY = liveX, liveY
	v.destX, v.destY = lx, ly
	v.untilMS = execNow + 500
	k.vanish = v
	k.vanishUntilMS = v.untilMS

	return ActionResult{
		ImmuneMS: 500,
		Moves:    []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
		Buffs:    []BuffEvent{{TargetID: v.actorID, CasterID: v.actorID, TemplateID: kiSkillR, InstID: kiSkillR, Stacks: 1, DurationMS: 500}},
		Objects: []ObjectEvent{
			{Template: kiObjRStart, PosX: liveX, PosY: liveY, Camp: camp, OwnerID: v.actorID, DestroyOnExpire: false, LifeMS: 700},
			{
				Template:        kiObjREnd,
				PosX:            lx,
				PosY:            ly,
				Camp:            camp,
				OwnerID:         v.actorID,
				DestroyOnExpire: true,
				LifeMS:          500,
				OnSpawned: func(objID uint32) {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.vanish == v && k.epoch == v.ep && k.vanishEpoch == v.vEp {
						v.objID1 = objID
					}
				},
			},
		},
	}
}

func (k *KiritoBehavior) runRLand(v *kiVanishState, execNow int64) ActionResult {
	k.mu.Lock()
	if v == nil || k.vanish != v || k.dead || k.epoch != v.ep || k.vanishEpoch != v.vEp {
		k.mu.Unlock()
		return ActionResult{}
	}
	endRes := k.endVanishLocked(execNow)
	lx, ly := v.destX, v.destY
	k.mu.Unlock()

	return ActionResult{
		Buffs:   endRes.Buffs,
		Objects: endRes.Objects,
		AreaHits: []AreaHitEvent{{
			Shape:                  "circle",
			Template:               kiSkillR,
			StartX:                 lx,
			StartY:                 ly,
			DestX:                  lx,
			DestY:                  ly,
			Radius:                 144,
			ExactCenter:            true,
			CountNPCHitsInCallback: true,
			School:                 "physical",
			DamageMult:             1.27,
			OnHitBuffs:  []uint32{kiBuffRDeb},
			OnAreaHitHPLoss: func(hpLossCount int) ActionResult {
				if hpLossCount <= 0 {
					return ActionResult{}
				}
				k.mu.Lock()
				defer k.mu.Unlock()
				return k.empowerLocked(v.actorID, v.ep, time.Now().UnixMilli())
			},
		}},
	}
}

func (k *KiritoBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil || template != kiBasicBlade || ctx.AttackerDead || ctx.ShieldBlocked {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: kiBuffLifest,
			InstID:     kiBuffLifest,
			Stacks:     0,
			DurationMS: 5000,
		}},
	}
}

func (k *KiritoBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.dead {
		return ActionResult{}
	}
	var out ActionResult
	if ctx != nil && ctx.Controlled {
		intRes := k.interruptLocked(ctx.ActorID, ctx.PosX, ctx.PosY, nowMs)
		out.Buffs = append(out.Buffs, intRes.Buffs...)
		out.Moves = append(out.Moves, intRes.Moves...)
		out.SkillStops = append(out.SkillStops, intRes.SkillStops...)
		out.Objects = append(out.Objects, intRes.Objects...)
	}
	if k.empSlotActive && nowMs >= k.empUntilMS && ctx != nil && ctx.ActorID != 0 {
		k.empSlotActive = false
		k.empUntilMS = 0
		k.empEpoch++
		out.Buffs = append(out.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSpd, InstID: kiBuffEmpSpd})
		out.SlotSwaps = append(out.SlotSwaps, SlotSwapEvent{
			SlotNo:           0,
			SkillID:          kiBasicNormal,
			PreserveCooldown: true,
		})
	}
	return out
}

func (k *KiritoBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now().UnixMilli()
	if ctx.Killed {
		wasEmp := k.empSlotActive
		k.dead = true
		k.epoch++
		k.empSlotActive = false
		k.empUntilMS = 0
		k.empEpoch++
		intRes := k.interruptLocked(ctx.ActorID, ctx.PosX, ctx.PosY, now)
		if wasEmp {
			intRes.Buffs = append(intRes.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSlot, InstID: kiBuffEmpSlot},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: kiBuffEmpSpd, InstID: kiBuffEmpSpd},
			)
			intRes.SlotSwaps = append(intRes.SlotSwaps, SlotSwapEvent{
				SlotNo:           0,
				SkillID:          kiBasicNormal,
				PreserveCooldown: true,
			})
		}
		return intRes
	}
	if !ctx.Rescued {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: kiBuffRescueFX, InstID: kiBuffRescueFX, Stacks: 1, DurationMS: 900},
		},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: kiSkillE, CooldownMS: 0},
			{SlotNo: 10, SkillID: kiSkillR, CooldownMS: 0},
		},
	}
}
