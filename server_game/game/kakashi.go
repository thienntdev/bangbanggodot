package game

import (
	"math"
	"sync"
	"time"
)

const (
	kkBasicDart     = uint32(330100) // Thập Tự Phi Tiêu (1.0x energy)
	kkBuffEmpower   = uint32(330111) // Cường hóa Lôi Độn (2.5s)
	kkBuffMark      = uint32(330122) // Ấn Thần Uy (+5%/tầng, tối đa 5 tầng)
	kkBuffStealth   = uint32(330131) // Ẩn thân Thế Thân Thuật (2.5s)
	kkSkillThunder  = uint32(330141) // Lôi Độn (300px blink + 120px sét)
	kkObjThStart    = uint32(330142) // Hiệu ứng Lôi Độn điểm xuất phát (700ms)
	kkBuffThVanish  = uint32(330143) // Ẩn thân Lôi Độn (500ms)
	kkObjThEnd      = uint32(330144) // Hiệu ứng Lôi Độn điểm đáp (500ms)
	kkBuffThStun    = uint32(330145) // Tê liệt Lôi Độn (250ms)
	kkObjThWarn     = uint32(330151) // Cảnh báo Lôi Độn (450ms)
	kkSkillE        = uint32(330201) // Bí Nhẫn Đồng Thuật
	kkBuffEMark     = uint32(330202) // Dấu ấn sao chép (1s)
	kkBuffECopied   = uint32(330203) // Đang giữ chiêu sao chép
	kkSkillSpace    = uint32(330301) // Thần Uy Không Gian
	kkObjKamui1     = uint32(330302) // Vùng Thần Uy 1
	kkObjKamui2     = uint32(330303) // Vùng Thần Uy 2
	kkBuffKmStop    = uint32(330304) // Bất động trong Thần Uy
	kkBuffKmDR      = uint32(330305) // Giảm 99% sát thương trong Thần Uy
	kkBuffKmSwap    = uint32(330307) // Đổi Space thành 330311
	kkBuffKmLock    = uint32(330308) // Khóa Space 1s đầu
	kkSkillSpClose  = uint32(330311) // Đóng Thần Uy sớm
	kkSkillR        = uint32(330401) // Lôi Thiết Chi Nhẫn
	kkBuffRDash     = uint32(330402) // Trạng thái lướt R
	kkBuffRCounter  = uint32(330403) // Phản đòn Thế Thân (2s)
	kkSkillRImpact  = uint32(330411) // Hiệu ứng va chạm Lôi Thiết Chi Nhẫn
	kkBuffRSlow     = uint32(330412) // Làm chậm R (-50%, 2s)
	kkObjWood       = uint32(20003)  // Khúc gỗ Thế Thân (2.5s)
)

var kkPassiveBuffs = []uint32{330101, 330102, 330103}
var kkSubBuffs = []uint32{330131, 330132, 330133, 330135}

// KakashiBehavior implements TankID 10000055 (Kakashi / KakashiActions).
type KakashiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch uint64

	empoweredUntilMS int64
	passiveCDUntilMS int64
	counterUntilMS   int64
	stealthUntilMS   int64

	thunderPending bool
	thunderAtMS    int64
	thunderX       int16
	thunderY       int16

	kamuiActive      bool
	kamuiOpenMS      int64
	kamuiFieldNextMS int64
	kamuiHealNextMS  int64
	kamuiEndMS       int64
	kamuiX           int16
	kamuiY           int16
	kamuiHeals       int
	kamuiObj1ID      uint32
	kamuiObj2ID      uint32

	borrowedBeh       ActorBehavior
	borrowedTankID    uint32
	borrowedSkillID   uint32
	borrowedUsed      bool
	borrowCDUntilMS   int64
	borrowTickUntilMS int64
}

func init() {
	RegisterTankBehavior(10000055, func() ActorBehavior {
		return &KakashiBehavior{}
	})
}

func (k *KakashiBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.epoch++
	k.empoweredUntilMS = 0
	k.passiveCDUntilMS = 0
	k.counterUntilMS = 0
	k.stealthUntilMS = 0
	k.thunderPending = false
	k.kamuiActive = false
	k.kamuiObj1ID = 0
	k.kamuiObj2ID = 0
	k.borrowedBeh = nil
	k.borrowedTankID = 0
	k.borrowedSkillID = 0
	k.borrowedUsed = false
	k.borrowCDUntilMS = 0
	k.borrowTickUntilMS = 0
}

func (k *KakashiBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	var res ActionResult
	for _, bid := range kkPassiveBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			InstID:     bid,
			Stacks:     1,
		})
	}
	return res
}

func (k *KakashiBehavior) triggerSubstitute(ctx *ActorContext, now int64, lethal bool) ActionResult {
	if lethal {
		k.passiveCDUntilMS = now + 30000
	}
	k.stealthUntilMS = now + 2500
	res := ActionResult{
		ImmuneMS:  500,
		CleanseCC: lethal,
		Skills: []SkillEvent{{
			Template: 330101,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		Objects: []ObjectEvent{{
			Template:        kkObjWood,
			PosX:            ctx.PosX,
			PosY:            ctx.PosY,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          2500,
			DestroyOnExpire: true,
		}},
	}
	for _, bid := range kkSubBuffs {
		dur := uint32(2500)
		switch bid {
		case 330132:
			dur = 500
		case 330135:
			dur = 1000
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
}

func (k *KakashiBehavior) appendBreakStealth(ctx *ActorContext, now int64, res *ActionResult) {
	if k.stealthUntilMS > now {
		k.stealthUntilMS = 0
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: kkBuffStealth,
			InstID:     kkBuffStealth,
		})
	}
}

func (k *KakashiBehavior) skillHitBonusHandler(actorID uint32) func(int) ActionResult {
	return func(hitCount int) ActionResult {
		if hitCount <= 0 {
			return ActionResult{}
		}
		return ActionResult{
			MPGain: 10,
			Buffs: []BuffEvent{{
				TargetID:   actorID,
				TemplateID: kkBuffMark,
				InstID:     kkBuffMark,
				Stacks:     0,
				DurationMS: 5000,
			}},
		}
	}
}

// findFirstDashEnemy finds the closest living enemy within contact radius along (sx,sy)->(dx,dy).
func findFirstDashEnemy(ctx *ActorContext, sx, sy, dx, dy int16, hitRadius float64) (uint32, int16, int16, bool) {
	if ctx == nil || len(ctx.Actors) == 0 {
		return 0, 0, 0, false
	}
	segX := float64(dx - sx)
	segY := float64(dy - sy)
	segLenSq := segX*segX + segY*segY
	if segLenSq <= 0 {
		return 0, 0, 0, false
	}
	bestT := 2.0
	var bestID uint32
	var bx, by int16
	for _, a := range ctx.Actors {
		if !a.Alive || a.ID == ctx.ActorID || a.Camp == ctx.Camp {
			continue
		}
		apX := float64(a.X - sx)
		apY := float64(a.Y - sy)
		t := (apX*segX + apY*segY) / segLenSq
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		cx := float64(sx) + t*segX
		cy := float64(sy) + t*segY
		d := math.Hypot(float64(a.X)-cx, float64(a.Y)-cy)
		if d <= hitRadius && t < bestT {
			bestT = t
			bestID = a.ID
			bx = int16(math.Round(cx))
			by = int16(math.Round(cy))
		}
	}
	if bestID == 0 {
		return 0, 0, 0, false
	}
	return bestID, bx, by, true
}

func (k *KakashiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	isEarlyClose := slotNo == 2 && k.kamuiActive
	isBorrowedCast := slotNo == 1 && k.borrowedBeh != nil && !k.borrowedUsed
	if ctx.SlotOnCD && !isEarlyClose && !isBorrowedCast {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if k.empoweredUntilMS > now {
			k.empoweredUntilMS = 0
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 300, false)
			lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
			k.thunderPending = true
			k.thunderAtMS = now + 500
			k.thunderX = lx
			k.thunderY = ly
			res := ActionResult{
				BypassMPCost: true,
				ImmuneMS:     500,
				SlotSwaps:    []SlotSwapEvent{{SlotNo: 0, SkillID: kkBasicDart}},
				Moves: []MoveEvent{{
					TargetID: 0,
					DestX:    lx,
					DestY:    ly,
					Speed:    0,
					MoveType: 5,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffEmpower},
					{TargetID: ctx.ActorID, TemplateID: kkBuffThVanish, InstID: kkBuffThVanish, Stacks: 1, DurationMS: 500},
				},
				Objects: []ObjectEvent{
					{Template: kkObjThStart, PosX: ctx.PosX, PosY: ctx.PosY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 700, DestroyOnExpire: true},
					{Template: kkObjThEnd, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 500, DestroyOnExpire: true},
					{Template: kkObjThWarn, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 450, DestroyOnExpire: true},
				},
				Skills: []SkillEvent{{
					Template: kkSkillThunder,
					TargetID: ctx.ActorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
				}},
			}
			k.appendBreakStealth(ctx, now, &res)
			return res
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		res := ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   kkBasicDart,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
		k.appendBreakStealth(ctx, now, &res)
		return res

	case 1:
		// Execute previously borrowed E skill
		if k.borrowedBeh != nil && !k.borrowedUsed {
			donorCfg := GetTankConfig(k.borrowedTankID)
			borrowedCtx := *ctx
			borrowedCtx.TankID = k.borrowedTankID
			if donorCfg != nil {
				borrowedCtx.Config = donorCfg
			}
			borrowedCtx.SlotOnCD = false
			res := k.borrowedBeh.OnUseSkill(&borrowedCtx, 1, targetID, destX, destY)
			if !res.HasEffects() {
				return ActionResult{}
			}
			k.borrowedUsed = true
			k.borrowTickUntilMS = now + 4000
			k.empoweredUntilMS = now + 2500
			res.BypassMPCost = true
			res.BypassCooldown = true

			// Replace any donor slot-1 cooldown with remaining 330201 cooldown.
			remCD := uint32(0)
			if k.borrowCDUntilMS > now {
				remCD = uint32(k.borrowCDUntilMS - now)
			}
			filteredCD := make([]CooldownEvent, 0, len(res.Cooldowns))
			for _, cd := range res.Cooldowns {
				if cd.SlotNo != 1 {
					filteredCD = append(filteredCD, cd)
				}
			}
			res.Cooldowns = filteredCD
			hasSlot1Swap := false
			for _, sw := range res.SlotSwaps {
				if sw.SlotNo == 1 {
					hasSlot1Swap = true
					break
				}
			}
			if !hasSlot1Swap {
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:     1,
					SkillID:    kkSkillE,
					CooldownMS: remCD,
				})
				k.borrowedBeh = nil
				k.borrowedTankID = 0
				k.borrowedSkillID = 0
			}
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: kkSkillThunder})
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffECopied},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
			)
			k.appendBreakStealth(ctx, now, &res)
			return res
		}

		// Copy target tank's E skill (960px range, non-Kakashi living tank)
		var targetTankID uint32
		if len(ctx.Actors) > 0 {
			for _, a := range ctx.Actors {
				if a.ID == targetID && a.Alive && a.TankID != 0 && a.TankID != 10000055 {
					if math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 960 {
						targetTankID = a.TankID
					}
					break
				}
			}
			if targetTankID == 0 {
				return ActionResult{}
			}
		}

		k.empoweredUntilMS = now + 2500
		k.borrowCDUntilMS = now + 10000
		res := ActionResult{
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
			},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: kkSkillThunder}},
			Skills: []SkillEvent{{
				Template: kkSkillE,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
		}
		if targetID != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   targetID,
				TemplateID: kkBuffEMark,
				Stacks:     1,
				DurationMS: 1000,
			})
		}
		if targetTankID != 0 {
			donorCfg := GetTankConfig(targetTankID)
			if donorCfg != nil && donorCfg.Skills[0].SkillID != 0 {
				targetE := donorCfg.Skills[0].SkillID
				beh := NewTankBehavior(targetTankID)
				spawnCtx := *ctx
				spawnCtx.TankID = targetTankID
				spawnCtx.Config = donorCfg
				beh.OnSpawn(&spawnCtx)
				k.borrowedBeh = beh
				k.borrowedTankID = targetTankID
				k.borrowedSkillID = targetE
				k.borrowedUsed = false
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:  1,
					SkillID: targetE,
				})
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   ctx.ActorID,
					TemplateID: kkBuffECopied,
					InstID:     kkBuffECopied,
					Stacks:     1,
					DurationMS: 0,
				})
			} else {
				res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: kkSkillE, CooldownMS: 10000}}
			}
		} else {
			res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: kkSkillE, CooldownMS: 10000}}
		}
		k.appendBreakStealth(ctx, now, &res)
		return res

	case 2:
		if k.kamuiActive {
			if now < k.kamuiOpenMS+1000 {
				return ActionResult{}
			}
			k.kamuiActive = false
			res := ActionResult{
				BypassMPCost:   true,
				BypassCooldown: true,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:           2,
					SkillID:          kkSkillSpace,
					PreserveCooldown: true,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffKmSwap},
					{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffKmLock},
				},
			}
			if k.kamuiObj1ID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: k.kamuiObj1ID})
				k.kamuiObj1ID = 0
			}
			if k.kamuiObj2ID != 0 {
				res.Objects = append(res.Objects, ObjectEvent{Remove: true, ObjectID: k.kamuiObj2ID})
				k.kamuiObj2ID = 0
			}
			k.appendBreakStealth(ctx, now, &res)
			return res
		}

		k.empoweredUntilMS = now + 2500
		k.kamuiActive = true
		k.kamuiOpenMS = now
		k.kamuiFieldNextMS = now + 250
		k.kamuiHealNextMS = now + 1000
		k.kamuiEndMS = now + 3000
		k.kamuiX = ctx.PosX
		k.kamuiY = ctx.PosY
		k.kamuiHeals = 0
		k.kamuiObj1ID = 0
		k.kamuiObj2ID = 0
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    kkSkillSpace,
				CooldownMS: 30000,
			}},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: kkSkillThunder},
				{SlotNo: 2, SkillID: kkSkillSpClose},
			},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
				{TargetID: ctx.ActorID, TemplateID: kkBuffKmSwap, InstID: kkBuffKmSwap, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: kkBuffKmLock, InstID: kkBuffKmLock, Stacks: 1, DurationMS: 1000},
			},
			Objects: []ObjectEvent{
				{
					Template:        kkObjKamui1,
					PosX:            ctx.PosX,
					PosY:            ctx.PosY,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					LifeMS:          3000,
					DestroyOnExpire: true,
					OnSpawned: func(objID uint32) {
						k.mu.Lock()
						k.kamuiObj1ID = objID
						k.mu.Unlock()
					},
				},
				{
					Template:        kkObjKamui2,
					PosX:            ctx.PosX,
					PosY:            ctx.PosY,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					LifeMS:          3000,
					DestroyOnExpire: true,
					OnSpawned: func(objID uint32) {
						k.mu.Lock()
						k.kamuiObj2ID = objID
						k.mu.Unlock()
					},
				},
			},
			Skills: []SkillEvent{{
				Template: kkSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
		}
		k.appendBreakStealth(ctx, now, &res)
		return res

	case 3, 10:
		k.empoweredUntilMS = now + 2500
		k.counterUntilMS = now + 2000
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

		hitEnemyID, hitX, hitY, foundContact := findFirstDashEnemy(ctx, ctx.PosX, ctx.PosY, lx, ly, 48)
		endX, endY := lx, ly
		if foundContact {
			endX, endY = hitX, hitY
		}
		dist := math.Hypot(float64(endX-ctx.PosX), float64(endY-ctx.PosY))
		dirX, dirY := 0.0, 0.0
		if dist > 0 {
			dirX = float64(endX-ctx.PosX) / dist
			dirY = float64(endY-ctx.PosY) / dist
		}
		pushX := endX + int16(math.Round(dirX*72))
		pushY := endY + int16(math.Round(dirY*72))

		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    kkSkillR,
				CooldownMS: 8000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    endX,
				DestY:    endY,
				Speed:    720,
				MoveType: 3,
			}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: kkSkillThunder}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: kkBuffEmpower, InstID: kkBuffEmpower, Stacks: 1, DurationMS: 2500},
				{TargetID: ctx.ActorID, TemplateID: kkBuffRDash, InstID: kkBuffRDash, Stacks: 1, DurationMS: 1000},
				{TargetID: ctx.ActorID, TemplateID: kkBuffRCounter, InstID: kkBuffRCounter, Stacks: 1, DurationMS: 2000},
			},
			Skills: []SkillEvent{{
				Template: kkSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    endX,
				DestY:    endY,
			}},
		}
		if foundContact {
			res.Skills = append(res.Skills, SkillEvent{
				Template: kkSkillRImpact,
				TargetID: hitEnemyID,
				StartX:   endX,
				StartY:   endY,
				DestX:    endX,
				DestY:    endY,
			})
			res.AreaHits = []AreaHitEvent{
				{
					Shape:        "circle",
					Template:     kkSkillR,
					StartX:       endX,
					StartY:       endY,
					DestX:        endX,
					DestY:        endY,
					Radius:       144,
					School:       "energy",
					DamageMult:   1.75,
					OnHitBuffs:   []uint32{kkBuffRSlow},
					PushTargets:  true,
					PushDestX:    pushX,
					PushDestY:    pushY,
					PushSpeed:    480,
					PushMoveType: 1,
					OnAreaHit:    k.skillHitBonusHandler(ctx.ActorID),
				},
				{
					Shape:      "circle",
					Template:   kkSkillR,
					StartX:     endX,
					StartY:     endY,
					DestX:      endX,
					DestY:      endY,
					Radius:     144,
					School:     "true",
					DamageMult: 0.50,
				},
			}
		} else {
			res.AreaHits = []AreaHitEvent{
				{
					Shape:        "rect",
					Template:     kkSkillR,
					StartX:       ctx.PosX,
					StartY:       ctx.PosY,
					DestX:        endX,
					DestY:        endY,
					Radius:       dist,
					HalfWidth:    48,
					School:       "energy",
					DamageMult:   1.75,
					OnHitBuffs:   []uint32{kkBuffRSlow},
					PushTargets:  true,
					PushDestX:    pushX,
					PushDestY:    pushY,
					PushSpeed:    480,
					PushMoveType: 1,
					OnAreaHit:    k.skillHitBonusHandler(ctx.ActorID),
				},
				{
					Shape:      "rect",
					Template:   kkSkillR,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      endX,
					DestY:      endY,
					Radius:     dist,
					HalfWidth:  48,
					School:     "true",
					DamageMult: 0.50,
				},
			}
		}
		k.appendBreakStealth(ctx, now, &res)
		return res
	}

	return ActionResult{}
}

func (k *KakashiBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	if (ctx.Killed || ctx.Rescued) && now >= k.passiveCDUntilMS {
		return k.triggerSubstitute(ctx, now, true)
	}
	if ctx.Killed {
		wasEmp := k.empoweredUntilMS > 0
		wasKamui := k.kamuiActive
		wasBorrowed := k.borrowedBeh != nil
		remBorrowCD := uint32(0)
		if k.borrowCDUntilMS > now {
			remBorrowCD = uint32(k.borrowCDUntilMS - now)
		}
		k.epoch++
		k.empoweredUntilMS = 0
		k.counterUntilMS = 0
		k.stealthUntilMS = 0
		k.thunderPending = false
		k.kamuiActive = false
		k.borrowedBeh = nil
		k.borrowedTankID = 0
		k.borrowedSkillID = 0
		k.borrowedUsed = false
		var res ActionResult
		if wasEmp {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: kkBasicDart})
		}
		if wasBorrowed {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: kkSkillE, CooldownMS: remBorrowCD})
		}
		if wasKamui {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: kkSkillSpace, PreserveCooldown: true})
		}
		return res
	}
	if isSkill && damage > 0 && k.counterUntilMS > now {
		k.counterUntilMS = 0
		res := k.triggerSubstitute(ctx, now, false)
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			InstID:     kkBuffRCounter,
		})
		return res
	}
	if damage > 0 && k.stealthUntilMS > now {
		var res ActionResult
		k.appendBreakStealth(ctx, now, &res)
		return res
	}
	return ActionResult{}
}

func (k *KakashiBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	var res ActionResult
	if k.empoweredUntilMS > 0 && nowMs >= k.empoweredUntilMS {
		k.empoweredUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: kkBasicDart})
	}

	if k.thunderPending && nowMs >= k.thunderAtMS {
		k.thunderPending = false
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   kkSkillThunder,
			StartX:     k.thunderX,
			StartY:     k.thunderY,
			DestX:      k.thunderX,
			DestY:      k.thunderY,
			Radius:     120,
			School:     "true",
			DamageMult: 1.0,
			Basic:      true,
			OnHitBuffs: []uint32{kkBuffThStun},
		})
	}

	if k.borrowedBeh != nil && k.borrowedUsed {
		if nowMs >= k.borrowTickUntilMS {
			remCD := uint32(0)
			if k.borrowCDUntilMS > nowMs {
				remCD = uint32(k.borrowCDUntilMS - nowMs)
			}
			k.borrowedBeh = nil
			k.borrowedTankID = 0
			k.borrowedSkillID = 0
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:     1,
				SkillID:    kkSkillE,
				CooldownMS: remCD,
			})
		} else {
			bRes := k.borrowedBeh.OnTick(ctx, nowMs)
			if bRes.HasEffects() {
				res.AreaHits = append(res.AreaHits, bRes.AreaHits...)
				res.Fires = append(res.Fires, bRes.Fires...)
				res.Skills = append(res.Skills, bRes.Skills...)
				res.Buffs = append(res.Buffs, bRes.Buffs...)
				res.Moves = append(res.Moves, bRes.Moves...)
				res.Objects = append(res.Objects, bRes.Objects...)
				res.Shields = append(res.Shields, bRes.Shields...)
				res.HealSelfMaxPct += bRes.HealSelfMaxPct
				res.HealSelfMissingPct += bRes.HealSelfMissingPct
			}
		}
	}

	if k.kamuiActive {
		if nowMs >= k.kamuiFieldNextMS && nowMs < k.kamuiEndMS {
			k.kamuiFieldNextMS += 250
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   kkSkillSpace,
				StartX:     k.kamuiX,
				StartY:     k.kamuiY,
				DestX:      k.kamuiX,
				DestY:      k.kamuiY,
				Radius:     192,
				NoDamage:   true,
				OnHitBuffs: []uint32{kkBuffKmStop, kkBuffKmDR},
				AllyBuffs:  []uint32{kkBuffKmStop, kkBuffKmDR},
			})
		}
		if nowMs >= k.kamuiHealNextMS && k.kamuiHeals < 3 {
			k.kamuiHeals++
			k.kamuiHealNextMS += 1000
			if math.Hypot(float64(ctx.PosX-k.kamuiX), float64(ctx.PosY-k.kamuiY)) <= 192 {
				if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.EnergyAtk > 0 {
					res.HealSelfMaxPct += (0.75 * ctx.Config.Combat.EnergyAtk) / float64(ctx.Config.HP)
				}
			}
		}
		if nowMs >= k.kamuiEndMS {
			k.kamuiActive = false
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:           2,
				SkillID:          kkSkillSpace,
				PreserveCooldown: true,
			})
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffKmSwap},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: kkBuffKmLock},
			)
			res.AreaHits = append(res.AreaHits,
				AreaHitEvent{
					Shape:      "circle",
					Template:   kkSkillSpace,
					StartX:     k.kamuiX,
					StartY:     k.kamuiY,
					DestX:      k.kamuiX,
					DestY:      k.kamuiY,
					Radius:     192,
					School:     "energy",
					DamageMult: 3.39,
					OnAreaHit:  k.skillHitBonusHandler(ctx.ActorID),
				},
				AreaHitEvent{
					Shape:      "circle",
					Template:   kkSkillSpace,
					StartX:     k.kamuiX,
					StartY:     k.kamuiY,
					DestX:      k.kamuiX,
					DestY:      k.kamuiY,
					Radius:     192,
					School:     "true",
					DamageMult: 0.50,
				},
			)
		}
	}

	return res
}
