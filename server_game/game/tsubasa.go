package game

import (
	"math"
	"sync"
	"time"
)

const (
	tsbTankID uint32 = 10000111

	tsbBasicAttack = uint32(386100)
	tsbPassive     = uint32(386101)
	tsbBasicBounce = uint32(386110)
	tsbBuffReflect = uint32(386111)
	tsbBulletRefl  = uint32(386121)

	tsbSkillE      = uint32(386201)
	tsbBuffE1      = uint32(386202)
	tsbBuffERoot   = uint32(386211)
	tsbBuffE2      = uint32(386221)
	tsbBuffEBounce = uint32(386231)
	tsbBuffESpd    = uint32(386232)

	tsbSkillSpace = uint32(386301)
	tsbBuffSp1    = uint32(386311)
	tsbBuffSp2    = uint32(386312)

	tsbSkillR      = uint32(386401)
	tsbBuffRSlow   = uint32(386402)
	tsbBuffRSelf   = uint32(386403)
	tsbBulletBall  = uint32(386411)
	tsbBuffRShield = uint32(386413)
)

func init() {
	RegisterTankBehavior(tsbTankID, func() ActorBehavior {
		return &TsubasaBehavior{eCharges: 2}
	})
}

type tsbBounceState struct {
	count      int
	mult       float64
	nextTarget uint32
	visited    map[uint32]bool
}

type tsbReflectReq struct {
	power float64
	endAt int64
}

// TsubasaBehavior implements Tsubasa (10000111) matching tsubasa_actions.py.
type TsubasaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	mp            int32
	eCharges      int
	eNextChargeAt int64

	readyUntil int64

	dashActive  bool
	dashBounced bool
	dashPrevX   int16
	dashPrevY   int16
	dashDestX   int16
	dashDestY   int16
	dashUntil   int64

	bounces         []*tsbBounceState
	reflectAvailable bool
	reflections     []tsbReflectReq

	lastReflStartX, lastReflStartY   int16
	lastSpaceStartX, lastSpaceStartY int16
	lastRStartX, lastRStartY         int16
}

func (t *TsubasaBehavior) resetLocked(ctx *ActorContext, preserveCharges bool) {
	t.epoch++
	t.mp = 150
	if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
		t.mp = ctx.Config.MP
	}
	if !preserveCharges {
		t.eCharges = 2
		t.eNextChargeAt = 0
	}
	t.readyUntil = 0
	t.dashActive = false
	t.dashBounced = false
	t.dashUntil = 0
	t.bounces = nil
	t.reflectAvailable = false
	t.reflections = nil
}

func (t *TsubasaBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.resetLocked(ctx, false)
}

func (t *TsubasaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	t.mu.Lock()
	// Python on_spawn preserves E charges across respawn while resetting MP, ready/dash/reflections.
	t.resetLocked(ctx, true)
	mp := t.mp
	t.mu.Unlock()
	return ActionResult{
		MPGain: mp,
		Buffs:  []BuffEvent{{TargetID: ctx.ActorID, TemplateID: tsbPassive, Stacks: 1}},
	}
}

func (t *TsubasaBehavior) IsMoveLocked(nowMS int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return (t.readyUntil > nowMS) || (t.dashActive && t.dashUntil > nowMS)
}

// UpdateChannelAim handles C514 during E dash to redirect the 300px bounce toward the player's cursor.
func (t *TsubasaBehavior) UpdateChannelAim(destX, destY int16) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.dashActive && time.Now().UnixMilli() < t.dashUntil {
		t.dashDestX = destX
		t.dashDestY = destY
		return true
	}
	return false
}

func (t *TsubasaBehavior) addMPLocked(ctx *ActorContext, delta int32) int32 {
	maxMP := int32(150)
	if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
		maxMP = ctx.Config.MP
	}
	old := t.mp
	t.mp += delta
	if t.mp < 0 {
		t.mp = 0
	} else if t.mp > maxMP {
		t.mp = maxMP
	}
	return t.mp - old
}

func tsbScaledRechargeMS(cdrPct float64) int64 {
	if cdrPct <= 0 {
		return 6000
	}
	cd := int64(math.Round(6000.0 * (1.0 - cdrPct)))
	if cd < 500 {
		cd = 500
	}
	return cd
}

func (t *TsubasaBehavior) clearDashLocked(ctx *ActorContext, sendStop bool) ActionResult {
	t.epoch++
	t.dashActive = false
	t.dashUntil = 0
	var res ActionResult
	if sendStop {
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
	}
	for _, bid := range []uint32{tsbBuffE1, tsbBuffE2, tsbBuffEBounce} {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
	}
	return res
}

func (t *TsubasaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isBasic bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	if !ctx.Killed && !ctx.Controlled {
		return ActionResult{}
	}
	var res ActionResult
	if t.readyUntil > now || (ctx.Killed && t.readyUntil > 0) {
		t.epoch++
		t.readyUntil = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: tsbSkillSpace})
		res.Buffs = append(res.Buffs,
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffSp1},
			BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffSp2},
		)
	}
	if t.dashActive {
		dRes := t.clearDashLocked(ctx, !ctx.Killed)
		res.Moves = append(res.Moves, dRes.Moves...)
		res.Buffs = append(res.Buffs, dRes.Buffs...)
	}
	if ctx.Killed {
		t.reflectAvailable = false
		t.reflections = nil
	}
	return res
}

func (t *TsubasaBehavior) OnProjectileBlocked(ctx *ActorContext, attackerID uint32, alreadyReflected bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.reflectAvailable {
		return ActionResult{}
	}
	t.reflectAvailable = false
	res := ActionResult{
		Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffReflect}},
	}
	if alreadyReflected {
		return res
	}
	rawAtk := ctx.AttackerAttack
	if rawAtk <= 0 {
		rawAtk = ctx.PhysAttack
	}
	if !ctx.IsBot {
		t.reflections = append(t.reflections, tsbReflectReq{
			power: rawAtk,
			endAt: time.Now().UnixMilli() + 2000,
		})
		res.PrivateFrames = []uint16{1590}
		return res
	}
	if ctx.PosX == ctx.TargetX && ctx.PosY == ctx.TargetY {
		return res
	}
	t.lastReflStartX, t.lastReflStartY = ctx.PosX, ctx.PosY
	tx, ty := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 552, true)
	res.Fires = []FireEvent{{
		Template:     tsbBulletRefl,
		StartX:       ctx.PosX,
		StartY:       ctx.PosY,
		DestX:        tx,
		DestY:        ty,
		Speed:        789,
		RawOverride:  rawAtk,
		RawFixed:     true,
		School:       "physical",
		Reflected:    true,
		ThroughWalls: true,
	}}
	return res
}

// OnReflectReply handles C510 RequestAutoBullet from human clients aiming the reflected 386121 ball.
func (t *TsubasaBehavior) OnReflectReply(ctx *ActorContext, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.reflections) == 0 {
		return ActionResult{}
	}
	req := t.reflections[0]
	t.reflections = t.reflections[1:]
	if time.Now().UnixMilli() > req.endAt || (ctx.PosX == destX && ctx.PosY == destY) {
		return ActionResult{}
	}
	t.lastReflStartX, t.lastReflStartY = ctx.PosX, ctx.PosY
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 552, true)
	return ActionResult{
		Fires: []FireEvent{{
			Template:     tsbBulletRefl,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        tx,
			DestY:        ty,
			Speed:        789,
			RawOverride:  req.power,
			RawFixed:     true,
			School:       "physical",
			Reflected:    true,
			ThroughWalls: true,
		}},
	}
}

func (t *TsubasaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	for len(t.reflections) > 0 && t.reflections[0].endAt <= nowMs {
		t.reflections = t.reflections[1:]
	}

	if (ctx == nil || !ctx.IsBorrowed) && t.eCharges < 2 && t.eNextChargeAt > 0 && nowMs >= t.eNextChargeAt {
		t.eCharges++
		if t.eCharges < 2 {
			t.eNextChargeAt = nowMs + tsbScaledRechargeMS(ctx.CDRPct)
		} else {
			t.eNextChargeAt = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      tsbSkillE,
			HasCount:     true,
			Count:        int8(t.eCharges),
			NextChargeMS: uint64(t.eNextChargeAt),
		})
	}

	if t.dashActive {
		if ctx.Controlled {
			dRes := t.clearDashLocked(ctx, true)
			res.Moves = append(res.Moves, dRes.Moves...)
			res.Buffs = append(res.Buffs, dRes.Buffs...)
			return res
		}
		if !t.dashBounced {
			bestFrac := 2.0
			var hitTarget *ActorPosSnapshot
			for i := range ctx.Actors {
				a := &ctx.Actors[i]
				if !a.Alive || a.ID == ctx.ActorID || a.Untargetable {
					continue
				}
				if hit, frac := SegmentCircleContact(float64(t.dashPrevX), float64(t.dashPrevY), float64(ctx.PosX), float64(ctx.PosY), float64(a.X), float64(a.Y), 36.0); hit && frac < bestFrac {
					bestFrac = frac
					hitTarget = a
				}
			}
			if hitTarget != nil {
				t.dashBounced = true
				if hitTarget.Camp != ctx.Camp {
					res.Buffs = append(res.Buffs, BuffEvent{TargetID: hitTarget.ID, TemplateID: tsbBuffERoot, Stacks: 1, DurationMS: 1000})
				}
				res.Buffs = append(res.Buffs,
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffE1},
					BuffEvent{TargetID: ctx.ActorID, TemplateID: tsbBuffEBounce, Stacks: 1, DurationMS: 1000},
				)
				bx, by := Aimed(ctx.PosX, ctx.PosY, t.dashDestX, t.dashDestY, 300, true)
				bx, by = ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, bx, by, ctx.Bounds)
				scaledSpd := float64(GetGamePace().ScaleDashSpeed(720))
				if scaledSpd <= 0 {
					scaledSpd = 720
				}
				bDist := math.Hypot(float64(bx-ctx.PosX), float64(by-ctx.PosY))
				bMS := int64(math.Round(bDist * 1000.0 / scaledSpd))
				t.dashUntil = nowMs + bMS
				res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: bx, DestY: by, Speed: 720, MoveType: 3})
			}
		}
		if nowMs >= t.dashUntil {
			t.dashActive = false
			t.dashUntil = 0
			for _, bid := range []uint32{tsbBuffE1, tsbBuffE2, tsbBuffEBounce} {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
			}
		} else {
			t.dashPrevX, t.dashPrevY = ctx.PosX, ctx.PosY
		}
	}

	return res
}

func tsbPushAway(ctx *ActorContext, targetID uint32, originX, originY, tx, ty int16, dist float64, speed int16) MoveEvent {
	baseDist := math.Hypot(float64(tx-originX), float64(ty-originY))
	px, py := Aimed(originX, originY, tx, ty, int16(math.Round(baseDist+dist)), true)
	px, py = ClearTankLanding(ctx.Walls, tx, ty, px, py, ctx.Bounds)
	return MoveEvent{TargetID: targetID, DestX: px, DestY: py, Speed: speed, MoveType: 1}
}

func (t *TsubasaBehavior) ballCatchResultLocked(ctx *ActorContext) ActionResult {
	shieldAmt := int32(411)
	if ctx.PhysAttack > 0 {
		shieldAmt = int32(math.Round(ctx.PhysAttack * 1.5))
	} else if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
		shieldAmt = int32(math.Round(ctx.Config.Combat.Attack * 1.5))
	}
	t.reflectAvailable = true
	return ActionResult{
		MPGain:       t.addMPLocked(ctx, 50),
		Shields:      []ShieldEvent{{TargetID: ctx.ActorID, TemplateID: tsbBuffRShield, Amount: shieldAmt, DurationMS: 2000}},
		CooldownPcts: []CooldownPctEvent{{SlotNo: 10, SkillID: tsbSkillR, Factor: 0.75}},
		Buffs:        []BuffEvent{{TargetID: ctx.ActorID, TemplateID: tsbBuffReflect, Stacks: 1, DurationMS: 1500}},
	}
}

func (t *TsubasaBehavior) findOrCreateBounceLocked(template uint32, targetID uint32) *tsbBounceState {
	if template == tsbBasicAttack {
		b := &tsbBounceState{count: 0, mult: 1.5, visited: make(map[uint32]bool)}
		t.bounces = append(t.bounces, b)
		if len(t.bounces) > 8 {
			t.bounces = t.bounces[len(t.bounces)-8:]
		}
		return b
	}
	for i, b := range t.bounces {
		if b.nextTarget == targetID {
			t.bounces = append(t.bounces[:i], t.bounces[i+1:]...)
			t.bounces = append(t.bounces, b)
			return b
		}
	}
	if len(t.bounces) > 0 {
		return t.bounces[len(t.bounces)-1]
	}
	b := &tsbBounceState{count: 0, mult: 1.5, visited: make(map[uint32]bool)}
	t.bounces = append(t.bounces, b)
	return b
}

func (t *TsubasaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.PosX, ctx.PosY
	}

	switch template {
	case tsbBasicAttack, tsbBasicBounce:
		var res ActionResult
		if !ctx.AttackerDead {
			res.MPGain = t.addMPLocked(ctx, 5)
		}
		b := t.findOrCreateBounceLocked(template, targetID)
		if targetID != 0 {
			b.visited[targetID] = true
		}
		if b.count < 3 {
			nextID, nx, ny, found := sbFindNextBounceTarget(ctx, tx, ty, b.visited)
			if found {
				b.count++
				b.mult *= 0.5
				b.nextTarget = nextID
				res.Fires = append(res.Fires, FireEvent{
					Template:   tsbBasicBounce,
					StartX:     tx,
					StartY:     ty,
					DestX:      nx,
					DestY:      ny,
					TargetID:   nextID,
					Speed:      529,
					DamageMult: b.mult,
					School:     "physical",
					Basic:      true,
				})
			} else {
				b.nextTarget = 0
			}
		} else {
			b.nextTarget = 0
		}
		return res

	case tsbBulletRefl:
		if targetID != 0 && !ctx.NonTankTarget {
			return ActionResult{
				Moves: []MoveEvent{tsbPushAway(ctx, targetID, t.lastReflStartX, t.lastReflStartY, tx, ty, 72, 240)},
			}
		}
		return ActionResult{}

	case tsbSkillSpace:
		var res ActionResult
		if !ctx.AttackerDead {
			res.MPGain = t.addMPLocked(ctx, 25)
		}
		if targetID != 0 && !ctx.NonTankTarget {
			res.Moves = append(res.Moves, tsbPushAway(ctx, targetID, t.lastSpaceStartX, t.lastSpaceStartY, tx, ty, 240, 720))
		}
		return res

	case tsbSkillR:
		var res ActionResult
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: tsbBuffRSlow, Stacks: 1, DurationMS: 1500})
			if !ctx.NonTankTarget {
				res.Moves = append(res.Moves, tsbPushAway(ctx, targetID, t.lastRStartX, t.lastRStartY, tx, ty, 120, 480))
			}
		}
		if !ctx.AttackerDead {
			if !ctx.ShieldBlocked {
				res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tsbBuffRSelf, Stacks: 1, DurationMS: 1500})
			}
			actorID := ctx.ActorID
			res.Fires = append(res.Fires, FireEvent{
				Template:       tsbBulletBall,
				StartX:         tx,
				StartY:         ty,
				DestX:          ctx.PosX,
				DestY:          ctx.PosY,
				Speed:          480,
				LifeMS:         1250,
				DamageMult:     0,
				School:         "physical",
				TargetID:       actorID,
				ReturnToCaster: true,
				IgnoreActors:   true,
				ThroughWalls:   true,
				OnEnd: func(endX, endY int16) ActionResult {
					t.mu.Lock()
					defer t.mu.Unlock()
					return t.ballCatchResultLocked(ctx)
				},
			})
		}
		return res

	case tsbBulletBall:
		return t.ballCatchResultLocked(ctx)
	}

	return ActionResult{}
}

func (t *TsubasaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	if t.readyUntil > now || (t.dashActive && t.dashUntil > now) {
		return ActionResult{}
	}
	epoch := t.epoch
	startX, startY := ctx.PosX, ctx.PosY
	if startX == destX && startY == destY {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(startX, startY, destX, destY, 550, true)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   tsbBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1179,
				DamageMult: 1.5,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		curMP := t.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if t.eCharges <= 0 || (!ctx.IsBorrowed && curMP < 50) {
			return ActionResult{}
		}
		t.eCharges--
		if t.eNextChargeAt == 0 {
			t.eNextChargeAt = now + tsbScaledRechargeMS(ctx.CDRPct)
		}
		if !ctx.IsBorrowed {
			t.addMPLocked(ctx, -50)
		}
		t.reflectAvailable = true
		tx, ty := Aimed(startX, startY, destX, destY, 300, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		scaledSpd := float64(GetGamePace().ScaleDashSpeed(720))
		if scaledSpd <= 0 {
			scaledSpd = 720
		}
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		durMS := int64(math.Round(dist * 1000.0 / scaledSpd))
		t.dashActive = true
		t.dashBounced = false
		t.dashPrevX, t.dashPrevY = startX, startY
		t.dashDestX, t.dashDestY = destX, destY
		t.dashUntil = now + durMS

		return ActionResult{
			Skills: []SkillEvent{{Template: tsbSkillE, StartX: startX, StartY: startY, DestX: destX, DestY: destY}},
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      tsbSkillE,
				CooldownMS:   3000,
				HasCount:     true,
				Count:        int8(t.eCharges),
				NextChargeMS: uint64(t.eNextChargeAt),
			}},
			Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 720, MoveType: 3}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: tsbBuffReflect, Stacks: 1, DurationMS: 1500},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffESpd, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffE1, Stacks: 1, DurationMS: uint32(durMS + 100)},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffE2, Stacks: 1, DurationMS: uint32(durMS + 500)},
			},
		}

	case 2:
		curMP := t.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if curMP < 50 {
			return ActionResult{}
		}
		t.addMPLocked(ctx, -50)
		t.readyUntil = now + 500
		t.lastSpaceStartX, t.lastSpaceStartY = startX, startY
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)

		return ActionResult{
			Skills:    []SkillEvent{{Template: tsbSkillSpace, StartX: startX, StartY: startY, DestX: destX, DestY: destY, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: tsbSkillSpace, CooldownMS: 30000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: tsbBuffSp1, Stacks: 1, DurationMS: 500},
				{TargetID: ctx.ActorID, TemplateID: tsbBuffSp2, Stacks: 1, DurationMS: 500},
			},
			Delayed: []DelayedAction{{
				DelayMS: 500,
				RunEx: func(live *DelayedContext) ActionResult {
					t.mu.Lock()
					valid := t.epoch == epoch
					if valid {
						t.readyUntil = 0
					}
					t.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					if live != nil && live.Controlled {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: tsbSkillSpace}},
							Buffs: []BuffEvent{
								{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffSp1},
								{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffSp2},
							},
						}
					}
					sx, sy := startX, startY
					if live != nil {
						sx, sy = live.PosX, live.PosY
						tx, ty = Aimed(sx, sy, destX, destY, 480, true)
						t.mu.Lock()
						t.lastSpaceStartX, t.lastSpaceStartY = sx, sy
						t.mu.Unlock()
					}
					return ActionResult{
						Buffs: []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffSp1},
							{Remove: true, TargetID: ctx.ActorID, TemplateID: tsbBuffSp2},
						},
						Fires: []FireEvent{{
							Template:     tsbSkillSpace,
							StartX:       sx,
							StartY:       sy,
							DestX:        tx,
							DestY:        ty,
							Speed:        738,
							DamageMult:   2.94,
							HitRadius:    132,
							School:       "physical",
							Piercing:     true,
							ThroughWalls: true,
						}},
					}
				},
			}},
		}

	case 10:
		curMP := t.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if curMP < 25 {
			return ActionResult{}
		}
		t.addMPLocked(ctx, -25)
		t.lastRStartX, t.lastRStartY = startX, startY
		tx, ty := Aimed(startX, startY, destX, destY, 552, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: tsbSkillR, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     tsbSkillR,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        789,
				DamageMult:   1.58,
				School:       "physical",
				ThroughWalls: true,
			}},
		}
	}

	return ActionResult{}
}
