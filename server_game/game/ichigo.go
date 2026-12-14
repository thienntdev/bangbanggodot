package game

import (
	"math"
	"sync"
	"time"
)

const (
	icBasicZangetsu  = uint32(339100) // Trảm Nguyệt (1.0x physical)
	icBankaiBasic    = uint32(339106) // Thiên Tỏa Trảm Nguyệt (1.0x physical, 96px splash)
	icBuffEmpower    = uint32(339111) // Cường hóa Kiếm Áp (3s)
	icBuffStackAtk   = uint32(339112) // +5% ATK/tầng (tối đa 5, 5s)
	icBuffStackPen   = uint32(339113) // +10% xuyên giáp/tầng (tối đa 5, 5s)
	icBuffStackDR    = uint32(339114) // -10% ST kỹ năng nhận/tầng (tối đa 5, 5s)
	icSkillSlash     = uint32(339121) // Kiếm Áp (408x72)
	icBuffSlashTip   = uint32(339122) // Hất tung cuối vùng Kiếm Áp (0.25s)
	icBuffSlashFX    = uint32(339127) // Hiệu ứng trúng Kiếm Áp (350ms)
	icSkillE         = uint32(339201) // Quỷ Ảnh Bộ (1.25x physical)
	icSkillESpeed    = int16(864)     // Tốc độ bay cố định của 339201 (432px / 0.5s)
	icBuffEDR        = uint32(339204) // Giảm 25% sát thương nhận (2s)
	icBuffESpd       = uint32(339205) // Tăng tốc chạy E (2s)
	icBuffEFX        = uint32(339206) // Hiệu ứng E (2s)
	icBuffEMark      = uint32(339210) // Dấu Tử Thần (6s)
	icSkillSpace     = uint32(339301) // Vạn Giải (Bankai)
	icBuffBkR        = uint32(339302) // Đổi R thành 339305
	icBuffBkSp       = uint32(339303) // Đổi Space thành 339306
	icSkillBkR       = uint32(339305) // Nguyệt Nha Tàn Nhẫn (1.65x, hất tung)
	icSkillBkSp      = uint32(339306) // Hắc Lưu Đột Thứ (4 nhát 0.75x * 2.0 crit)
	icBuffBkBasic    = uint32(339308) // Đổi đánh thường thành 339106
	icBuffBkSlowStun = uint32(339315) // Hất tung (1.5s)
	icObjCut         = uint32(339327) // Vật thể Hắc Lưu Đột Thứ (1.5s)
	icSkillR         = uint32(339401) // Nguyệt Nha Thiên Xung (1.65x)
	icBuffRSlow      = uint32(339402) // Làm chậm -50% (1.5s)
)

var icPassiveBuffs = []uint32{339101, 339102}
var icBankaiBuffs = []uint32{339301, 339302, 339303, 339308, 339309}
var icCutSelfBuffs = []uint32{339336, 339346}

// IchigoBehavior implements TankID 10000064 (Ichigo / IchigoActions).
type IchigoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	eCount        int
	eNextChargeMS int64

	empoweredUntilMS int64
	bankaiUntilMS    int64
	rUpgraded        bool
	spUpgraded       bool
	nextStackAtMS    int64

	stepPending        bool
	stepAtMS           int64
	stepArrivalPending bool
	stepArrivalAtMS    int64
	stepTargetID       uint32
	stepDestX          int16
	stepDestY          int16
	eMarkedUntilMS     map[uint32]int64

	formPending bool
	formAtMS    int64

	cutActive   bool
	cutNextMS   int64
	cutCount    int
	cutTargetID uint32
	cutX        int16
	cutY        int16
}

func init() {
	RegisterTankBehavior(10000064, func() ActorBehavior {
		return &IchigoBehavior{eCount: 3}
	})
}

func (ic *IchigoBehavior) OnSpawn(ctx *ActorContext) {
	ic.mu.Lock()
	defer ic.mu.Unlock()

	ic.epoch++
	ic.eCount = 3
	ic.eNextChargeMS = 0
	ic.empoweredUntilMS = 0
	ic.bankaiUntilMS = 0
	ic.rUpgraded = false
	ic.spUpgraded = false
	ic.nextStackAtMS = 0
	ic.stepPending = false
	ic.stepArrivalPending = false
	ic.stepTargetID = 0
	ic.eMarkedUntilMS = make(map[uint32]int64)
	ic.formPending = false
	ic.cutActive = false
	ic.cutTargetID = 0
}

func (ic *IchigoBehavior) IsMoveLocked(nowMS int64) bool {
	ic.mu.Lock()
	defer ic.mu.Unlock()
	return ic.stepPending || ic.formPending || ic.cutActive
}

func (ic *IchigoBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	ic.mu.Lock()
	eCnt := int8(ic.eCount)
	eNext := uint64(ic.eNextChargeMS)
	ic.mu.Unlock()
	res := ActionResult{
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: icBasicZangetsu, PreserveCooldown: true},
			{SlotNo: 2, SkillID: icSkillSpace, PreserveCooldown: true},
			{SlotNo: 10, SkillID: icSkillR, PreserveCooldown: true},
		},
		Cooldowns: []CooldownEvent{{
			SlotNo:       1,
			SkillID:      icSkillE,
			HasCount:     true,
			Count:        eCnt,
			NextChargeMS: eNext,
		}},
	}
	for _, bid := range icPassiveBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
		})
	}
	return res
}

func (ic *IchigoBehavior) grantPassiveStacksLocked(actorID uint32, nowMS int64) []BuffEvent {
	if nowMS < ic.nextStackAtMS {
		return nil
	}
	ic.nextStackAtMS = nowMS + 500
	return []BuffEvent{
		{TargetID: actorID, TemplateID: icBuffStackAtk, InstID: icBuffStackAtk, Stacks: 0, DurationMS: 5000},
		{TargetID: actorID, TemplateID: icBuffStackPen, InstID: icBuffStackPen, Stacks: 0, DurationMS: 5000},
		{TargetID: actorID, TemplateID: icBuffStackDR, InstID: icBuffStackDR, Stacks: 0, DurationMS: 5000},
	}
}

func (ic *IchigoBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil || !ctx.Killed {
		return ActionResult{}
	}
	ic.mu.Lock()
	wasEmp := ic.empoweredUntilMS > 0
	wasBankai := ic.bankaiUntilMS > 0
	ic.epoch++
	ic.empoweredUntilMS = 0
	ic.bankaiUntilMS = 0
	ic.rUpgraded = false
	ic.spUpgraded = false
	ic.stepPending = false
	ic.stepArrivalPending = false
	ic.stepTargetID = 0
	ic.eMarkedUntilMS = make(map[uint32]int64)
	ic.formPending = false
	ic.cutActive = false
	ic.cutTargetID = 0
	ic.mu.Unlock()

	var res ActionResult
	if wasEmp || wasBankai {
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: icBasicZangetsu, PreserveCooldown: true})
	}
	if wasBankai {
		res.SlotSwaps = append(res.SlotSwaps,
			SlotSwapEvent{SlotNo: 2, SkillID: icSkillSpace, PreserveCooldown: true},
			SlotSwapEvent{SlotNo: 10, SkillID: icSkillR, PreserveCooldown: true},
		)
	}
	return res
}

func (ic *IchigoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	ic.mu.Lock()
	defer ic.mu.Unlock()

	if ic.cutActive || ic.stepPending || ic.formPending {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	isBkSp := slotNo == 2 && ic.spUpgraded && ic.bankaiUntilMS > now
	if ctx.SlotOnCD && !isBkSp {
		return ActionResult{}
	}
	if ic.stepPending || ic.formPending || ic.cutActive {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if ic.empoweredUntilMS > now {
			ic.empoweredUntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, true)
			healAtk := ctx.PhysAttack
			if healAtk <= 0 && ctx.Config != nil {
				healAtk = ctx.Config.Combat.Attack
			}
			healMaxHP := float64(ctx.MaxHP)
			if healMaxHP <= 0 && ctx.Config != nil {
				healMaxHP = float64(ctx.Config.HP)
			}
			healPct := 0.10
			if healMaxHP > 0 && healAtk > 0 {
				healPct = healAtk / healMaxHP
			}
			basicID := icBasicZangetsu
			if ic.bankaiUntilMS > now {
				basicID = icBankaiBasic
			}
			actorID := ctx.ActorID
			slashHitSet := make(map[uint32]bool)
			slashed := false
			onSlashHit := func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				ic.mu.Lock()
				for hid := range slashHitSet {
					delete(ic.eMarkedUntilMS, hid)
				}
				already := slashed
				slashed = true
				ic.mu.Unlock()
				if already {
					return ActionResult{}
				}
				return ActionResult{MPGain: 15, HealSelfMaxPct: healPct}
			}
			return ActionResult{
				BypassMPCost: true,
				Cooldowns: []CooldownEvent{{
					SlotNo:        0,
					SkillID:       basicID,
					CooldownMS:    BasicFireCooldownMS(ctx),
					ExactCooldown: true,
				}},
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: basicID, PreserveCooldown: true}},
				Buffs:     []BuffEvent{{Remove: true, TargetID: actorID, InstID: icBuffEmpower}},
				Skills: []SkillEvent{{
					Template: icSkillSlash,
					TargetID: actorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    tx,
					DestY:    ty,
				}},
				AreaHits: []AreaHitEvent{
					{
						Shape:                  "rect",
						Template:               icSkillSlash,
						StartX:                 ctx.PosX,
						StartY:                 ctx.PosY,
						DestX:                  tx,
						DestY:                  ty,
						Radius:                 240,
						HalfWidth:              36,
						School:                 "physical",
						DamageMult:             1.0,
						Basic:                  true,
						ExactCenter:            true,
						BlockedByDynamicWater:  true,
						CountNPCHitsInCallback: true,
						HitSet:                 slashHitSet,
						OnHitBuffs:             []uint32{icBuffSlashFX},
						RemoveOnHitBuffs:       []uint32{icBuffEMark},
						OnAreaHit:              onSlashHit,
					},
					{
						Shape:                  "rect",
						Template:               icSkillSlash,
						StartX:                 ctx.PosX,
						StartY:                 ctx.PosY,
						DestX:                  tx,
						DestY:                  ty,
						Radius:                 408,
						HalfWidth:              36,
						School:                 "physical",
						DamageMult:             1.5, // Distal tip (>240..408) +50% damage + 0.25s knockup (339122)
						Basic:                  true,
						ExactCenter:            true,
						BlockedByDynamicWater:  true,
						CountNPCHitsInCallback: true,
						HitSet:                 slashHitSet,
						OnHitBuffs:             []uint32{icBuffSlashTip, icBuffSlashFX},
						RemoveOnHitBuffs:       []uint32{icBuffEMark},
						OnAreaHit:              onSlashHit,
					},
				},
			}
		}

		skill := icBasicZangetsu
		speed := int16(583)
		if ic.bankaiUntilMS > now {
			skill = icBankaiBasic
			speed = 816
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       skill,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   skill,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      speed,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if ic.eCount <= 0 {
			return ActionResult{}
		}
		if targetID != 0 && ic.eMarkedUntilMS != nil && ic.eMarkedUntilMS[targetID] > now {
			return ActionResult{}
		}
		if len(ctx.Actors) > 0 {
			if targetID == 0 {
				return ActionResult{}
			}
			validTarget := false
			for _, a := range ctx.Actors {
				if a.ID == targetID && a.Alive && a.ID != ctx.ActorID {
					if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 432 {
						validTarget = true
						destX, destY = a.X, a.Y
					}
					break
				}
			}
			if !validTarget {
				return ActionResult{}
			}
		}
		ic.eCount--
		if ic.eNextChargeMS == 0 {
			ic.eNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 432, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		ic.stepPending = true
		ic.stepAtMS = now + 50
		ic.stepTargetID = targetID
		ic.stepDestX = lx
		ic.stepDestY = ly
		return ActionResult{
			MPGain: -40,
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: 339207,
				InstID:     339207,
				Stacks:     1,
				DurationMS: 50,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      icSkillE,
				CooldownMS:   1500,
				HasCount:     true,
				Count:        int8(ic.eCount),
				NextChargeMS: uint64(ic.eNextChargeMS),
			}},
		}

	case 2:
		if isBkSp {
			var bestTargetID uint32
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
			if len(ctx.Actors) > 0 {
				bestDist := math.MaxFloat64
				found := false
				for _, a := range ctx.Actors {
					if !a.Alive || a.ID == ctx.ActorID || a.Camp == ctx.Camp || !a.Airborne {
						continue
					}
					d := math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY))
					if d <= 600 && (!found || d < bestDist || (d == bestDist && a.ID < bestTargetID)) {
						bestDist = d
						bestTargetID = a.ID
						tx, ty = a.X, a.Y
						found = true
					}
				}
				if !found {
					return ActionResult{}
				}
			}
			ic.spUpgraded = false
			ic.empoweredUntilMS = now + 3000
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			ic.cutActive = true
			ic.cutNextMS = now + 375
			ic.cutCount = 0
			ic.cutTargetID = bestTargetID
			ic.cutX = lx
			ic.cutY = ly
			res := ActionResult{
				BypassMPCost:   true,
				BypassCooldown: true,
				ImmuneMS:       1500,
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    0,
					MoveType: 5,
				}},
				SlotSwaps: []SlotSwapEvent{
					{SlotNo: 2, SkillID: icSkillSpace, PreserveCooldown: true},
					{SlotNo: 0, SkillID: icSkillSlash, PreserveCooldown: true},
				},
				Objects: []ObjectEvent{{
					Template:        icObjCut,
					PosX:            lx,
					PosY:            ly,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					LifeMS:          1500,
					DestroyOnExpire: true,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, InstID: icBuffBkSp},
					{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, InstID: icBuffEmpower, Stacks: 1, DurationMS: 3000},
				},
			}
			for _, bid := range icCutSelfBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: bid,
					InstID:     bid,
					Stacks:     1,
					DurationMS: 1500,
				})
			}
			return res
		}

		ic.formPending = true
		ic.formAtMS = now + 50
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    icSkillSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: icSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}

	case 3, 10:
		skill := icSkillR
		upgraded := ic.rUpgraded && ic.bankaiUntilMS > now
		if upgraded {
			skill = icSkillBkR
			ic.rUpgraded = false
		}
		ic.empoweredUntilMS = now + 3000
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		res := ActionResult{
			MPGain: -30,
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    icSkillR,
				CooldownMS: 8000,
			}},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: icSkillSlash, PreserveCooldown: true},
			},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, InstID: icBuffEmpower, Stacks: 1, DurationMS: 3000},
			},
			Fires: []FireEvent{{
				Template:     skill,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        750,
				DamageMult:   1.65,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
			}},
		}
		if upgraded {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 10, SkillID: icSkillR, PreserveCooldown: true})
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: icBuffBkR})
		}
		return res
	}

	return ActionResult{}
}

func (ic *IchigoBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	now := time.Now().UnixMilli()
	switch template {
	case icBankaiBasic:
		return ActionResult{
			AreaHits: []AreaHitEvent{{
				Shape:           "circle",
				Template:        icBankaiBasic,
				StartX:          ctx.TargetX,
				StartY:          ctx.TargetY,
				DestX:           ctx.TargetX,
				DestY:           ctx.TargetY,
				Radius:          96,
				School:          "physical",
				DamageMult:      1.0,
				Basic:           true,
				ExcludeTargetID: targetID,
				ExactCenter:     true,
			}},
		}
	case icSkillR:
		ic.mu.Lock()
		stacks := ic.grantPassiveStacksLocked(ctx.ActorID, now)
		ic.mu.Unlock()
		return ActionResult{
			Buffs: append([]BuffEvent{{TargetID: targetID, TemplateID: icBuffRSlow, InstID: icBuffRSlow, Stacks: 1, DurationMS: 1500}}, stacks...),
		}
	case icSkillBkR:
		ic.mu.Lock()
		stacks := ic.grantPassiveStacksLocked(ctx.ActorID, now)
		ic.mu.Unlock()
		return ActionResult{
			Buffs: append([]BuffEvent{{TargetID: targetID, TemplateID: icBuffBkSlowStun, InstID: icBuffBkSlowStun, Stacks: 1, DurationMS: 1500}}, stacks...),
		}
	}
	return ActionResult{}
}

func (ic *IchigoBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	ic.mu.Lock()
	defer ic.mu.Unlock()

	var res ActionResult
	eChanged := false
	for ic.eNextChargeMS != 0 && ic.eNextChargeMS <= nowMs {
		if ic.eCount < 3 {
			ic.eCount++
			eChanged = true
		}
		if ic.eCount < 3 {
			ic.eNextChargeMS += 6000
		} else {
			ic.eNextChargeMS = 0
		}
	}
	if eChanged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      icSkillE,
			HasCount:     true,
			Count:        int8(ic.eCount),
			NextChargeMS: uint64(ic.eNextChargeMS),
		})
	}

	if ic.empoweredUntilMS > 0 && nowMs >= ic.empoweredUntilMS {
		ic.empoweredUntilMS = 0
		basicID := icBasicZangetsu
		if ic.bankaiUntilMS > nowMs {
			basicID = icBankaiBasic
		}
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: basicID, PreserveCooldown: true})
	}

	if ic.bankaiUntilMS > 0 && nowMs >= ic.bankaiUntilMS {
		ic.bankaiUntilMS = 0
		ic.rUpgraded = false
		ic.spUpgraded = false
		if ic.empoweredUntilMS <= nowMs {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: icBasicZangetsu, PreserveCooldown: true})
		}
		res.SlotSwaps = append(res.SlotSwaps,
			SlotSwapEvent{SlotNo: 2, SkillID: icSkillSpace, PreserveCooldown: true},
			SlotSwapEvent{SlotNo: 10, SkillID: icSkillR, PreserveCooldown: true},
		)
	}

	if ic.stepPending && (ctx.Controlled || ctx.Silenced) {
		ic.stepPending = false
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: icSkillE})
	} else if ic.stepPending && nowMs >= ic.stepAtMS {
		ic.stepPending = false
		stepAimX, stepAimY := ic.stepDestX, ic.stepDestY
		if ic.stepTargetID != 0 {
			for _, a := range ctx.Actors {
				if a.ID == ic.stepTargetID && a.Alive {
					stepAimX, stepAimY = a.X, a.Y
					break
				}
			}
		}
		hookDist := math.Hypot(float64(stepAimX-ctx.PosX), float64(stepAimY-ctx.PosY))
		effSpeed := float64(GetGamePace().ScaleSkillBulletSpeed(icSkillESpeed))
		if effSpeed <= 0 {
			effSpeed = float64(icSkillESpeed)
		}
		travelMS := int64(math.Round(hookDist * 1000.0 / effSpeed))
		lifeMS := travelMS
		if lifeMS < 50 {
			lifeMS = 50
		}
		res.Fires = append(res.Fires, FireEvent{
			Template:     icSkillE,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        stepAimX,
			DestY:        stepAimY,
			Speed:        icSkillESpeed,
			LifeMS:       lifeMS,
			DamageMult:   0,
			School:       "physical",
			IgnoreActors: true,
			ThroughWalls: true,
		})
		ic.stepArrivalPending = true
		ic.stepArrivalAtMS = nowMs + travelMS
	}

	if ic.stepArrivalPending && nowMs >= ic.stepArrivalAtMS {
		ic.stepArrivalPending = false
		ic.empoweredUntilMS = nowMs + 3000
		actorID := ctx.ActorID
		stepDestX, stepDestY := ic.stepDestX, ic.stepDestY
		if ic.stepTargetID != 0 {
			for _, a := range ctx.Actors {
				if a.ID == ic.stepTargetID && a.Alive {
					stepDestX, stepDestY = ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, a.X, a.Y, ctx.Bounds)
					break
				}
			}
			if ic.eMarkedUntilMS == nil {
				ic.eMarkedUntilMS = make(map[uint32]int64)
			}
			ic.eMarkedUntilMS[ic.stepTargetID] = nowMs + 6000
		}
		res.DamageReducePct = 0.25
		res.DamageReduceMS = 2000
		res.Moves = append(res.Moves, MoveEvent{
			TargetID: 0,
			DestX:    stepDestX,
			DestY:    stepDestY,
			Speed:    0,
			MoveType: 5,
		})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: icSkillSlash, PreserveCooldown: true})
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: actorID, TemplateID: icBuffEDR, InstID: icBuffEDR, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: actorID, TemplateID: icBuffESpd, InstID: icBuffESpd, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: actorID, TemplateID: icBuffEFX, InstID: icBuffEFX, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: actorID, TemplateID: icBuffEmpower, InstID: icBuffEmpower, Stacks: 1, DurationMS: 3000},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   icSkillE,
			StartX:     stepDestX,
			StartY:     stepDestY,
			DestX:      stepDestX,
			DestY:      stepDestY,
			Radius:     72,
			School:     "physical",
			DamageMult: 1.25,
			SkipNPCs:   true,
			OnHitBuffs: []uint32{icBuffEMark},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				ic.mu.Lock()
				stacks := ic.grantPassiveStacksLocked(actorID, time.Now().UnixMilli())
				ic.mu.Unlock()
				return ActionResult{Buffs: stacks}
			},
		})
	}

	if ic.formPending && nowMs >= ic.formAtMS {
		ic.formPending = false
		ic.bankaiUntilMS = nowMs + 10000
		ic.empoweredUntilMS = nowMs + 3000
		ic.rUpgraded = true
		ic.spUpgraded = true
		res.CleanseCC = true
		res.MPGain = 75
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     10,
			SkillID:    icSkillBkR,
			CooldownMS: 0,
		})
		res.SlotSwaps = append(res.SlotSwaps,
			SlotSwapEvent{SlotNo: 0, SkillID: icSkillSlash, PreserveCooldown: true},
			SlotSwapEvent{SlotNo: 2, SkillID: icSkillBkSp, KeepServerCooldown: true},
			SlotSwapEvent{SlotNo: 10, SkillID: icSkillBkR},
		)
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: icBuffEmpower, InstID: icBuffEmpower, Stacks: 1, DurationMS: 3000})
		for _, bid := range icBankaiBuffs {
			dur := uint32(10000)
			if bid == 339301 || bid == 339309 {
				dur = 2000
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
	}

	if ic.cutActive && nowMs >= ic.cutNextMS {
		ic.cutCount++
		ic.cutNextMS += 375
		if ic.cutTargetID != 0 {
			for _, a := range ctx.Actors {
				if a.ID == ic.cutTargetID && a.Alive {
					ic.cutX, ic.cutY = a.X, a.Y
					break
				}
			}
		}
		actorID := ctx.ActorID
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   icSkillBkSp,
			StartX:     ic.cutX,
			StartY:     ic.cutY,
			DestX:      ic.cutX,
			DestY:      ic.cutY,
			Radius:     96,
			School:     "physical",
			DamageMult: 0.75, // In-game text: "4 lần 75% STVL + chí mạng" -> 0.75 * 2.0 = 1.5x per hit
			ForceCrit:  true,
			SkipNPCs:   true,
			OnHitBuffs: []uint32{icBuffBkSlowStun},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				ic.mu.Lock()
				stacks := ic.grantPassiveStacksLocked(actorID, time.Now().UnixMilli())
				ic.mu.Unlock()
				return ActionResult{Buffs: stacks}
			},
		})
		if ic.cutCount >= 4 {
			ic.cutActive = false
			for _, bid := range icCutSelfBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{
					Remove:   true,
					TargetID: ctx.ActorID,
					InstID:   bid,
				})
			}
		}
	}

	return res
}
