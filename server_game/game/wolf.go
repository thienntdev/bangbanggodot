package game

import (
	"math/rand"
	"sync"
	"time"
)

const (
	wolfBasicNormal   = uint32(314100) // Lang Trảo (đạn vật lý hút máu 25%)
	wolfBuffSpeed     = uint32(314112) // Thị Huyết Cuồng Nhiệt (+50% tốc chạy 1.5s)
	wolfBuffCtrMark   = uint32(314121) // Phản đòn visual (500ms)
	wolfBuffCtrCast   = uint32(314122) // Kích hoạt phản đòn R (250ms)
	wolfSkillE        = uint32(314201) // Ngạ Lang Đột Kích (lướt 360px)
	wolfBuffEDash     = uint32(314202) // Buff khi đang lướt E (1s)
	wolfSkillEHit     = uint32(314211) // Đòn va chạm E
	wolfBuffESlow     = uint32(314212) // Làm chậm -75% (1.5s)
	wolfBuffEHitFX    = uint32(314213) // Hiệu ứng trúng E (440ms)
	wolfSkillSpace    = uint32(314301) // Nộ Trảo Trào Phúng
	wolfBuffTaunt     = uint32(314303) // Khiêu khích (2.5s)
	wolfBuffTauntMove = uint32(314304) // Di chuyển cưỡng bức (2.5s)
	wolfBuffTauntSlow = uint32(314305) // Giảm tốc -85% (2.5s)
	wolfSkillR        = uint32(314401) // Tàn Sát (2 tích trữ, 168px)
)

var wolfPassiveBuffs = []uint32{314101, 314102, 314103, 314104}

// WolfBehavior implements TankID 10000040 (Người Sói / WolfActions).
type WolfBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent  bool
	castEpoch      uint64
	rCount         int
	rNextChargeMS  int64
	counterReadyMS int64
}

func init() {
	RegisterTankBehavior(10000040, func() ActorBehavior {
		return &WolfBehavior{}
	})
}

func (w *WolfBehavior) OnSpawn(ctx *ActorContext) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.spawnBuffSent = false
	w.castEpoch++
	w.rCount = 2
	w.rNextChargeMS = 0
	w.counterReadyMS = 0
}

func (w *WolfBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   wolfBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
				Lifesteal:  0.25,
			}},
		}
	case 1:
		return w.useSkillE(ctx, destX, destY)
	case 2:
		return w.useSkillSpace(ctx)
	case 10:
		return w.useSkillR(ctx, now)
	}
	return ActionResult{}
}

func (w *WolfBehavior) useSkillE(ctx *ActorContext, destX, destY int16) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, true)
	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: wolfSkillE, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: wolfSkillE,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    dx,
			DestY:    dy,
		}},
		Moves: []MoveEvent{{
			DestX:    dx,
			DestY:    dy,
			Speed:    720,
			MoveType: 3,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: wolfBuffEDash, InstID: wolfBuffEDash, Stacks: 1, DurationMS: 1000,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "rect",
			Template:   wolfSkillEHit,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      dx,
			DestY:      dy,
			Radius:     360,
			HalfWidth:  36,
			School:     "physical",
			DamageMult: 1.67,
			Lifesteal:  0.25,
			OnHitBuffs: []uint32{wolfBuffESlow, wolfBuffEHitFX},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{{
						TargetID: ctx.ActorID, TemplateID: wolfBuffSpeed, InstID: wolfBuffSpeed, Stacks: 1, DurationMS: 1500,
					}},
				}
			},
		}},
	}
}

func (w *WolfBehavior) useSkillSpace(ctx *ActorContext) ActionResult {
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: wolfSkillSpace, CooldownMS: 30000}},
		Skills: []SkillEvent{{
			Template: wolfSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:        "circle",
			Template:     wolfSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       192,
			School:       "physical",
			DamageMult:   2.68,
			Lifesteal:    0.25,
			OnHitBuffs:   []uint32{wolfBuffTaunt, wolfBuffTauntMove, wolfBuffTauntSlow},
			PushTargets:  true,
			PushDestX:    ctx.PosX,
			PushDestY:    ctx.PosY,
			PushSpeed:    24,
			PushMoveType: 1,
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{{
						TargetID: ctx.ActorID, TemplateID: wolfBuffSpeed, InstID: wolfBuffSpeed, Stacks: 1, DurationMS: 1500,
					}},
				}
			},
		}},
	}
}

func (w *WolfBehavior) useSkillR(ctx *ActorContext, now int64) ActionResult {
	if w.rCount <= 0 {
		return ActionResult{}
	}
	w.rCount--
	if w.rNextChargeMS == 0 {
		w.rNextChargeMS = now + 8000
	}
	res := w.buildRAOE(ctx)
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: wolfSkillR, CooldownMS: 4000}}
	return res
}

func (w *WolfBehavior) buildRAOE(ctx *ActorContext) ActionResult {
	return ActionResult{
		Skills: []SkillEvent{{
			Template: wolfSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   wolfSkillR,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     168,
			School:     "physical",
			DamageMult: 1.0,
			Lifesteal:  0.25,
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{{
						TargetID: ctx.ActorID, TemplateID: wolfBuffSpeed, InstID: wolfBuffSpeed, Stacks: 1, DurationMS: 1500,
					}},
				}
			},
		}},
	}
}

func (w *WolfBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if isSkill || damage <= 0 {
		return ActionResult{}
	}
	w.mu.Lock()
	now := time.Now().UnixMilli()
	if now < w.counterReadyMS {
		w.mu.Unlock()
		return ActionResult{}
	}
	w.counterReadyMS = now + 250
	epoch := w.castEpoch
	w.mu.Unlock()

	if rand.Float64() >= 0.25 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: wolfBuffCtrMark, InstID: wolfBuffCtrMark, Stacks: 1, DurationMS: 500},
			{TargetID: ctx.ActorID, TemplateID: wolfBuffCtrCast, InstID: wolfBuffCtrCast, Stacks: 1, DurationMS: 250},
		},
		Delayed: []DelayedAction{{
			DelayMS: 50,
			Run: func() ActionResult {
				w.mu.Lock()
				cancelled := w.castEpoch != epoch
				w.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return w.buildRAOE(ctx)
			},
		}},
	}
}

func (w *WolfBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	var res ActionResult
	if !w.spawnBuffSent {
		w.spawnBuffSent = true
		for _, bid := range wolfPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
			})
		}
	}

	if w.rNextChargeMS > 0 && nowMs >= w.rNextChargeMS {
		for w.rCount < 2 && nowMs >= w.rNextChargeMS {
			w.rCount++
			w.rNextChargeMS += 8000
		}
		if w.rCount >= 2 {
			w.rCount = 2
			w.rNextChargeMS = 0
		}
	}
	return res
}
