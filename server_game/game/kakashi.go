package game

import (
	"math"
	"sync"
	"time"
)

const (
	kkBasicDart     = uint32(330100) // Thập Tự Phi Tiêu (1.0x energy)
	kkBuffEmpower   = uint32(330111) // Cường hóa Lôi Độn (2.5s)
	kkBuffMark      = uint32(330122) // Ấn Thần Uy (+10%/tầng)
	kkSkillThunder  = uint32(330141) // Lôi Độn (300px blink + 120px sét)
	kkBuffThVanish  = uint32(330143) // Ẩn thân Lôi Độn (500ms)
	kkBuffThStun    = uint32(330145) // Tê liệt Lôi Độn (250ms)
	kkObjThWarn     = uint32(330151) // Cảnh báo Lôi Độn (450ms)
	kkSkillE        = uint32(330201) // Bí Nhẫn Đồng Thuật
	kkBuffEMark     = uint32(330202) // Dấu ấn sao chép (1s)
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

	thunderPending bool
	thunderAtMS    int64
	thunderX       int16
	thunderY       int16

	kamuiActive  bool
	kamuiOpenMS  int64
	kamuiNextMS  int64
	kamuiEndMS   int64
	kamuiX       int16
	kamuiY       int16
	kamuiHeals   int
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
	k.thunderPending = false
	k.kamuiActive = false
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

func (k *KakashiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	isEarlyClose := slotNo == 2 && k.kamuiActive
	if ctx.SlotOnCD && !isEarlyClose {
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
			return ActionResult{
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
				Objects: []ObjectEvent{{
					Template:        kkObjThWarn,
					PosX:            lx,
					PosY:            ly,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					LifeMS:          450,
					DestroyOnExpire: true,
				}},
				Skills: []SkillEvent{{
					Template: kkSkillThunder,
					TargetID: ctx.ActorID,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    lx,
					DestY:    ly,
				}},
			}
		}

		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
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

	case 1:
		k.empoweredUntilMS = now + 2500
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    kkSkillE,
				CooldownMS: 10000,
			}},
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
		return res

	case 2:
		if k.kamuiActive {
			if now < k.kamuiOpenMS+1000 {
				return ActionResult{}
			}
			k.kamuiActive = false
			return ActionResult{
				BypassMPCost:   true,
				BypassCooldown: true,
				SlotSwaps: []SlotSwapEvent{{
					SlotNo:  2,
					SkillID: kkSkillSpace,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, TemplateID: kkBuffKmSwap},
					{Remove: true, TargetID: ctx.ActorID, TemplateID: kkBuffKmLock},
				},
			}
		}

		k.empoweredUntilMS = now + 2500
		k.kamuiActive = true
		k.kamuiOpenMS = now
		k.kamuiNextMS = now + 1000
		k.kamuiEndMS = now + 3000
		k.kamuiX = ctx.PosX
		k.kamuiY = ctx.PosY
		k.kamuiHeals = 0
		return ActionResult{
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
				{Template: kkObjKamui1, PosX: ctx.PosX, PosY: ctx.PosY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3000, DestroyOnExpire: true},
				{Template: kkObjKamui2, PosX: ctx.PosX, PosY: ctx.PosY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3000, DestroyOnExpire: true},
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

	case 3, 10:
		k.empoweredUntilMS = now + 2500
		k.counterUntilMS = now + 2000
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-ctx.PosX), float64(ly-ctx.PosY))
		dirX, dirY := 0.0, 0.0
		if dist > 0 {
			dirX = float64(lx-ctx.PosX) / dist
			dirY = float64(ly-ctx.PosY) / dist
		}
		pushX := lx + int16(math.Round(dirX*72))
		pushY := ly + int16(math.Round(dirY*72))

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    kkSkillR,
				CooldownMS: 8000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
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
				DestX:    lx,
				DestY:    ly,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:        "rect",
				Template:     kkSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        lx,
				DestY:        ly,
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
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						MPGain: 10,
						Buffs: []BuffEvent{{
							TargetID:   ctx.ActorID,
							TemplateID: kkBuffMark,
							InstID:     kkBuffMark,
							Stacks:     0,
							DurationMS: 5000,
						}},
					}
				},
			}},
		}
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
		k.epoch++
		k.empoweredUntilMS = 0
		k.counterUntilMS = 0
		k.thunderPending = false
		k.kamuiActive = false
		var res ActionResult
		if wasEmp {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: kkBasicDart})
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
			School:     "true", // In-game text: "gây 100% Sát Thương Chuẩn"
			DamageMult: 1.0,
			Basic:      true,
			OnHitBuffs: []uint32{kkBuffThStun},
		})
	}

	if k.kamuiActive {
		if nowMs >= k.kamuiNextMS && k.kamuiHeals < 3 {
			k.kamuiHeals++
			k.kamuiNextMS += 1000
			if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.EnergyAtk > 0 {
				res.HealSelfMaxPct += (0.75 * ctx.Config.Combat.EnergyAtk) / float64(ctx.Config.HP)
			}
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
			})
		}
		if nowMs >= k.kamuiEndMS {
			k.kamuiActive = false
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:  2,
				SkillID: kkSkillSpace,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   kkSkillSpace,
				StartX:     k.kamuiX,
				StartY:     k.kamuiY,
				DestX:      k.kamuiX,
				DestY:      k.kamuiY,
				Radius:     192,
				School:     "energy",
				DamageMult: 3.39,
			})
		}
	}

	return res
}
