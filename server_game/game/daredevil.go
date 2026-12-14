package game

import (
	"math"
	"sync"
	"time"
)

const (
	ddTankID uint32 = 10000115

	ddBasicAttack uint32 = 391100
	ddBasicEmp    uint32 = 391111
	ddBuffLedger  uint32 = 391113
	ddBuffEmpSlow uint32 = 391122
	ddBuffDodge   uint32 = 391131
	ddSkillDodge  uint32 = 391141

	ddSkillE     uint32 = 391201
	ddBulletHook uint32 = 391211
	ddBuffHook   uint32 = 391212
	ddBuffPull   uint32 = 391214

	ddSkillSpace   uint32 = 391301
	ddBuffSpStun   uint32 = 391302
	ddBuffSp3      uint32 = 391303
	ddBuffSp5      uint32 = 391305
	ddBuffSp6      uint32 = 391306
	ddBuffSpSpread uint32 = 391307
	ddBuffSp8      uint32 = 391308
	ddBasicSpread  uint32 = 391311

	ddSkillR    uint32 = 391401
	ddBulletR   uint32 = 391411
	ddBuffR1    uint32 = 391412
	ddBuffRMark uint32 = 391413
	ddBuffR3    uint32 = 391414
)

func init() {
	RegisterTankBehavior(ddTankID, func() ActorBehavior {
		return &DaredevilBehavior{}
	})
}

// DaredevilBehavior implements Daredevil (10000115) matching daredevil_actions.py.
type DaredevilBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch       uint64
	readyEpoch  uint64
	readyUntil  int64
	dashUntil   int64
	chargesInit bool

	eCharges       int
	eNextChargeAt  int64
	eRechargeMS    int64
	spCharges      int
	spNextChargeAt int64
	spRechargeMS   int64
	rCharges       int
	rNextChargeAt  int64
	rRechargeMS    int64

	empowered    bool
	empowerExp   int64
	spreadActive bool
	spreadUntil  int64
	ledgerUntil  int64
	lastDodgeAt  int64
}

func (d *DaredevilBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.readyEpoch++
	d.readyUntil = 0
	d.dashUntil = 0
	if !d.chargesInit {
		d.eCharges = 2
		d.eNextChargeAt = 0
		d.eRechargeMS = 8000
		d.spCharges = 3
		d.spNextChargeAt = 0
		d.spRechargeMS = 8000
		d.rCharges = 2
		d.rNextChargeAt = 0
		d.rRechargeMS = 6000
		d.chargesInit = true
	}
	d.empowered = false
	d.empowerExp = 0
	d.spreadActive = false
	d.spreadUntil = 0
	d.ledgerUntil = 0
}

func (d *DaredevilBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	d.mu.Lock()
	ec, en := d.eCharges, d.eNextChargeAt
	sc, sn := d.spCharges, d.spNextChargeAt
	rc, rn := d.rCharges, d.rNextChargeAt
	d.mu.Unlock()

	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: ddBasicAttack, PreserveCooldown: true}},
		Cooldowns: []CooldownEvent{
			{SlotNo: 1, SkillID: ddSkillE, CooldownMS: 0, HasCount: true, Count: int8(ec), NextChargeMS: uint64(en)},
			{SlotNo: 2, SkillID: ddSkillSpace, CooldownMS: 0, HasCount: true, Count: int8(sc), NextChargeMS: uint64(sn)},
			{SlotNo: 10, SkillID: ddSkillR, CooldownMS: 0, HasCount: true, Count: int8(rc), NextChargeMS: uint64(rn)},
		},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 391101, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 391102, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 391103, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 391104, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: 391105, Stacks: 1, DurationMS: 0},
		},
	}
}

func (d *DaredevilBehavior) IsMoveLocked(nowMs int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return (d.readyUntil > 0 && nowMs < d.readyUntil) || (d.dashUntil > 0 && nowMs < d.dashUntil)
}

func (d *DaredevilBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	if ctx.Controlled && d.dashUntil > now {
		d.dashUntil = 0
		res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: ddBuffPull})
	}
	if ctx.Killed {
		d.epoch++
		d.dashUntil = 0
		if d.readyUntil > now {
			d.readyEpoch++
			d.readyUntil = 0
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: ddSkillSpace})
		}
		if d.empowered || d.spreadActive {
			d.empowered = false
			d.spreadActive = false
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: ddBasicAttack, PreserveCooldown: true, KeepServerCooldown: true})
		}
	} else if ctx.Silenced && d.readyUntil > now {
		d.readyEpoch++
		d.readyUntil = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: ddSkillSpace})
	}
	// If 391131 dodge buff was just applied by checkPreDamageBlockLocked, refund 5% charge duration & emit 391141 FX
	if ctx.HasBuffFrom != nil && ctx.HasBuffFrom(ctx.ActorID, ddBuffDodge, ctx.ActorID) && now-d.lastDodgeAt >= 200 {
		d.lastDodgeAt = now
		res.Skills = append(res.Skills, SkillEvent{Template: ddSkillDodge, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY})
		if d.eNextChargeAt > now {
			d.eNextChargeAt -= 400 // 5% of 8000ms
			if d.eNextChargeAt < now {
				d.eNextChargeAt = now
			}
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 1, SkillID: ddSkillE, CooldownMS: 0, HasCount: true, Count: int8(d.eCharges), NextChargeMS: uint64(d.eNextChargeAt)})
		}
		if d.spNextChargeAt > now {
			d.spNextChargeAt -= 400 // 5% of 8000ms
			if d.spNextChargeAt < now {
				d.spNextChargeAt = now
			}
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 2, SkillID: ddSkillSpace, CooldownMS: 0, HasCount: true, Count: int8(d.spCharges), NextChargeMS: uint64(d.spNextChargeAt)})
		}
		if d.rNextChargeAt > now {
			d.rNextChargeAt -= 300 // 5% of 6000ms
			if d.rNextChargeAt < now {
				d.rNextChargeAt = now
			}
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{SlotNo: 10, SkillID: ddSkillR, CooldownMS: 0, HasCount: true, Count: int8(d.rCharges), NextChargeMS: uint64(d.rNextChargeAt)})
		}
	}
	return res
}

func (d *DaredevilBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	var res ActionResult

	recoverCharge := func(slot uint8, skillID uint32, charges *int, maxCharges int, nextAt *int64, step int64) {
		if *charges < maxCharges && *nextAt > 0 && nowMs >= *nextAt {
			if step <= 0 {
				step = 8000
			}
			changed := false
			for *charges < maxCharges && *nextAt > 0 && nowMs >= *nextAt {
				*charges++
				changed = true
				if *charges < maxCharges {
					*nextAt += step
				} else {
					*nextAt = 0
				}
			}
			if changed {
				res.Cooldowns = append(res.Cooldowns, CooldownEvent{
					SlotNo:       slot,
					SkillID:      skillID,
					CooldownMS:   0,
					HasCount:     true,
					Count:        int8(*charges),
					NextChargeMS: uint64(*nextAt),
				})
			}
		}
	}

	recoverCharge(1, ddSkillE, &d.eCharges, 2, &d.eNextChargeAt, d.eRechargeMS)
	recoverCharge(2, ddSkillSpace, &d.spCharges, 3, &d.spNextChargeAt, d.spRechargeMS)
	recoverCharge(10, ddSkillR, &d.rCharges, 2, &d.rNextChargeAt, d.rRechargeMS)

	swapSlot0 := false
	if d.empowered && nowMs >= d.empowerExp {
		d.empowered = false
		swapSlot0 = true
	}
	if d.spreadActive && nowMs >= d.spreadUntil {
		d.spreadActive = false
		swapSlot0 = true
	}
	if swapSlot0 && !d.empowered {
		next := ddBasicAttack
		if d.spreadActive && nowMs < d.spreadUntil {
			next = ddBasicSpread
		}
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: next, PreserveCooldown: true, KeepServerCooldown: true})
	}

	return res
}

func (d *DaredevilBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case ddBasicEmp:
		res := ActionResult{
			Buffs: []BuffEvent{{TargetID: targetID, TemplateID: ddBuffEmpSlow, Stacks: 1, DurationMS: 500}},
		}
		if !ctx.ShieldBlocked && !ctx.AttackerDead {
			res.HealSelfMissingPct = 0.10
		}
		return res

	case ddBulletHook:
		res := ActionResult{
			Buffs: []BuffEvent{{TargetID: targetID, TemplateID: ddBuffHook, Stacks: 1, DurationMS: 1000}},
		}
		if ctx.AttackerDead || ctx.Controlled {
			return res
		}
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		dist := math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY))
		travelMS := int64(math.Round(dist * 1000.0 / 720.0))
		if travelMS < 100 {
			travelMS = 100
		}
		d.mu.Lock()
		d.dashUntil = time.Now().UnixMilli() + travelMS
		d.mu.Unlock()
		res.Moves = []MoveEvent{{TargetID: 0, DestX: tx, DestY: ty, Speed: 720, MoveType: 3}}
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: ddBuffPull, Stacks: 1, DurationMS: 2000})
		return res

	case ddBulletR:
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: ddBuffR1, Stacks: 1, DurationMS: 2000},
				{TargetID: targetID, TemplateID: ddBuffRMark, Stacks: 1, DurationMS: 2000},
				{TargetID: targetID, TemplateID: ddBuffR3, Stacks: 1, DurationMS: 2000},
			},
		}
	}
	return ActionResult{}
}

func (d *DaredevilBehavior) castCostLocked(ctx *ActorContext, now int64) ActionResult {
	d.empowered = true
	d.empowerExp = now + 1500
	var res ActionResult
	if ctx.HP > 1 {
		costHP := int32(math.Round(float64(ctx.HP) * 0.85))
		if costHP < 1 {
			costHP = 1
		}
		res.SetSelfHP = costHP
	}
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: ddBasicEmp, PreserveCooldown: true, KeepServerCooldown: true}}
	res.Buffs = []BuffEvent{
		{TargetID: ctx.ActorID, TemplateID: ddBasicEmp, Stacks: 1, DurationMS: 1500},
	}
	if now >= d.ledgerUntil {
		d.ledgerUntil = now + 1000
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: ddBuffLedger, Stacks: 1, DurationMS: 1000})
	}
	return res
}

func (d *DaredevilBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if (d.readyUntil > 0 && now < d.readyUntil) || (d.dashUntil > 0 && now < d.dashUntil) {
		return ActionResult{}
	}
	epoch := d.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		emp := d.empowered && now < d.empowerExp
		if emp && ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(ctx.ActorID, ddBasicEmp, ctx.ActorID) {
			emp = false
		}
		spread := d.spreadActive && now < d.spreadUntil
		if spread && ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(ctx.ActorID, ddBuffSpSpread, ctx.ActorID) {
			spread = false
		}
		var missing float64
		if ctx.MaxHP > 0 && ctx.HP < ctx.MaxHP {
			missing = math.Max(0, 1.0-float64(ctx.HP)/float64(ctx.MaxHP))
		}
		vamp := missing
		if spread {
			vamp += 0.25
		}
		fireCD := ctx.FireIntervalMS
		if fireCD <= 0 {
			fireCD = 600
		}

		if emp {
			d.empowered = false
			d.empowerExp = 0
			nextSlot := ddBasicAttack
			cdSkill := ddBasicAttack
			var budget *VolleyBudget
			angles := []float64{0}
			if spread {
				nextSlot = ddBasicSpread
				cdSkill = ddBasicSpread
				angles = []float64{0, 15, -15}
				budget = &VolleyBudget{SharedHits: make(map[uint32]bool)}
			}
			baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))
			fires := make([]FireEvent, 0, len(angles))
			for _, deg := range angles {
				ang := baseAngle + deg*math.Pi/180.0
				tx := startX + int16(math.Round(480*math.Cos(ang)))
				ty := startY + int16(math.Round(480*math.Sin(ang)))
				fires = append(fires, FireEvent{
					Template:          ddBasicEmp,
					StartX:            startX,
					StartY:            startY,
					DestX:             tx,
					DestY:             ty,
					Speed:             800,
					DamageMult:        1.5,
					School:            "physical",
					Basic:             true,
					Lifesteal:         vamp,
					Budget:            budget,
					MarkBuff:          ddBuffRMark,
					MarkRequireCaster: true,
					MarkBonusMult:     1.25,
				})
			}
			return ActionResult{
				Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: cdSkill, CooldownMS: fireCD, ExactCooldown: true}},
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextSlot, PreserveCooldown: true, KeepServerCooldown: true}},
				Buffs:     []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ddBasicEmp}},
				Fires:     fires,
			}
		}
		if spread {
			baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))
			maxRaw := ctx.PhysAttack
			if maxRaw <= 0 && ctx.Config != nil {
				maxRaw = ctx.Config.Combat.Attack
			}
			var budget *VolleyBudget
			if maxRaw > 0 {
				budget = &VolleyBudget{MaxRaw: maxRaw, Used: make(map[uint32]float64), SharedHits: make(map[uint32]bool)}
			}
			var fires []FireEvent
			for _, deg := range []float64{0, 15, -15} {
				ang := baseAngle + deg*math.Pi/180.0
				fx := startX + int16(math.Round(336*math.Cos(ang)))
				fy := startY + int16(math.Round(336*math.Sin(ang)))
				fires = append(fires, FireEvent{
					Template:          ddBasicSpread,
					StartX:            startX,
					StartY:            startY,
					DestX:             fx,
					DestY:             fy,
					Speed:             560,
					DamageMult:        1.0,
					School:            "physical",
					Basic:             true,
					Lifesteal:         vamp,
					Budget:            budget,
					MarkBuff:          ddBuffRMark,
					MarkRequireCaster: true,
					MarkBonusMult:     1.25,
				})
			}
			return ActionResult{
				Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: ddBasicSpread, CooldownMS: fireCD, ExactCooldown: true}},
				Fires:     fires,
			}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 336, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: ddBasicAttack, CooldownMS: fireCD, ExactCooldown: true}},
			Fires: []FireEvent{{
				Template:          ddBasicAttack,
				StartX:            startX,
				StartY:            startY,
				DestX:             tx,
				DestY:             ty,
				Speed:             560,
				DamageMult:        1.0,
				School:            "physical",
				Basic:             true,
				Lifesteal:         vamp,
				MarkBuff:          ddBuffRMark,
				MarkRequireCaster: true,
				MarkBonusMult:     1.25,
			}},
		}

	case 1:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		if d.eCharges <= 0 {
			return ActionResult{}
		}
		d.eCharges--
		recharge := int64(math.Round(8000 * (1.0 - ctx.CDRPct)))
		if recharge < 1000 {
			recharge = 1000
		}
		d.eRechargeMS = recharge
		if d.eNextChargeAt == 0 {
			d.eNextChargeAt = now + recharge
		}
		res := d.castCostLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)
		res.Skills = []SkillEvent{{Template: ddSkillE, StartX: startX, StartY: startY, DestX: tx, DestY: ty}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: ddSkillE, CooldownMS: 4000, ExactCooldown: true, HasCount: true, Count: int8(d.eCharges), NextChargeMS: uint64(d.eNextChargeAt)}}
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: ddSkillE, Stacks: 1, DurationMS: 250})
		res.Fires = []FireEvent{{
			Template:        ddBulletHook,
			StartX:          startX,
			StartY:          startY,
			DestX:           tx,
			DestY:           ty,
			Speed:           1805, // 480px / 0.266s
			HitRadius:       48,
			DamageMult:      1.58,
			School:          "physical",
			BlockEndsBullet: true,
			ThroughWalls:    true,
		}}
		return res

	case 2:
		if d.spCharges <= 0 {
			return ActionResult{}
		}
		d.spCharges--
		recharge := int64(math.Round(8000 * (1.0 - ctx.CDRPct)))
		if recharge < 1000 {
			recharge = 1000
		}
		d.spRechargeMS = recharge
		if d.spNextChargeAt == 0 {
			d.spNextChargeAt = now + recharge
		}
		res := d.castCostLocked(ctx, now)
		d.readyEpoch++
		rEpoch := d.readyEpoch
		d.readyUntil = now + 100

		res.Skills = []SkillEvent{{Template: ddSkillSpace, StartX: startX, StartY: startY, DestX: startX, DestY: startY, Ready: 1}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: ddSkillSpace, CooldownMS: 5000, ExactCooldown: true, HasCount: true, Count: int8(d.spCharges), NextChargeMS: uint64(d.spNextChargeAt)}}
		res.Delayed = []DelayedAction{{
			DelayMS: 100,
			RunEx: func(live *DelayedContext) ActionResult {
				d.mu.Lock()
				if d.epoch != epoch || d.readyEpoch != rEpoch {
					d.mu.Unlock()
					return ActionResult{}
				}
				d.readyUntil = 0
				if live != nil && (live.SelfExiled || (live.CanCastSlot != nil && !live.CanCastSlot(2))) {
					d.mu.Unlock()
					return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: ddSkillSpace}}}
				}
				spNow := time.Now().UnixMilli()
				d.spreadActive = true
				d.spreadUntil = spNow + 2000
				isEmp := d.empowered && spNow < d.empowerExp
				d.mu.Unlock()

				px, py := startX, startY
				if live != nil && (live.PosX != 0 || live.PosY != 0) {
					px, py = live.PosX, live.PosY
				}
				spRes := ActionResult{
					Skills: []SkillEvent{{Template: ddSkillSpace, StartX: px, StartY: py, DestX: px, DestY: py}},
					Buffs: []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp3, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp5, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp6, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSpSpread, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp8, Stacks: 1, DurationMS: 2000},
					},
					EraseProjectiles: []EraseProjectileEvent{{
						Shape:  "circle",
						Camp:   ctx.Camp,
						StartX: px,
						StartY: py,
						Radius: 240,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:       "circle",
						Template:    ddSkillSpace,
						StartX:      px,
						StartY:      py,
						DestX:       px,
						DestY:       py,
						Radius:      192,
						ExactCenter: true,
						School:      "physical",
						DamageMult:  2.06,
						OnHitBuffs:  []uint32{ddBuffSpStun},
					}},
				}
				if !isEmp {
					spRes.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: ddBasicSpread, PreserveCooldown: true, KeepServerCooldown: true}}
				}
				return spRes
			},
		}}
		return res

	case 3, 10:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		if d.rCharges <= 0 {
			return ActionResult{}
		}
		d.rCharges--
		recharge := int64(math.Round(6000 * (1.0 - ctx.CDRPct)))
		if recharge < 1000 {
			recharge = 1000
		}
		d.rRechargeMS = recharge
		if d.rNextChargeAt == 0 {
			d.rNextChargeAt = now + recharge
		}
		res := d.castCostLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)
		res.Skills = []SkillEvent{{Template: ddSkillR, StartX: startX, StartY: startY, DestX: tx, DestY: ty}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: ddSkillR, CooldownMS: 3000, ExactCooldown: true, HasCount: true, Count: int8(d.rCharges), NextChargeMS: uint64(d.rNextChargeAt)}}
		res.EraseProjectiles = []EraseProjectileEvent{{
			Shape:     "strip",
			Camp:      ctx.Camp,
			StartX:    startX,
			StartY:    startY,
			DestX:     tx,
			DestY:     ty,
			Radius:    480,
			HalfWidth: 60,
		}}
		res.Fires = []FireEvent{{
			Template:     ddBulletR,
			StartX:       startX,
			StartY:       startY,
			DestX:        tx,
			DestY:        ty,
			Speed:        1600, // 480px / 0.3s
			HitRadius:    96,
			DamageMult:   1.87,
			School:       "physical",
			Piercing:     true,
			ThroughWalls: true,
		}}
		return res
	}

	return ActionResult{}
}
