package game

import (
	"sync"
	"time"
)

const (
	edBasicSword   = uint32(341100) // Thánh Kiếm Đột Kích (1.0x energy)
	edBuffIdleHP   = uint32(341111) // Hồi 3% HP ngoài giao tranh
	edBuffIdleMP   = uint32(341112) // Hồi 5 MP ngoài giao tranh
	edSkillE       = uint32(341201) // Phong Thần Kết Giới
	edBuffESlow    = uint32(341212) // Làm chậm E (-25%/tầng, max 2)
	edSkillECancel = uint32(341221) // Hủy kết giới E
	edSkillSpace   = uint32(341301) // Thệ Ước Thắng Lợi Chi Kiếm
	edObjField     = uint32(341302) // Vùng kiếm 6s
	edBuffFldSlow  = uint32(341312) // Làm chậm -75%
	edBuffFldDR    = uint32(341313) // Giảm 30% sát thương nhận
	edBuffSpImm    = uint32(341321) // Bá thể tụ lực 500ms
	edSkillR       = uint32(341401) // Kiếm Thuẫn Thủ Hộ (R)
)

var edPassiveBuffs = []uint32{341101, 341102, 341103, 341104}
var edChannelBuffs = []uint32{341201, 341202, 341203, 341204}
var edGuardBuffs = []uint32{341401, 341402, 341403, 341404}

type edFieldState struct {
	startX int16
	startY int16
	destX  int16
	destY  int16
	nextMS int64
	ticks  int
}

// EdwinaBehavior implements TankID 10000066 (Edwina Knight / EdwinaActions).
type EdwinaBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	mp            int32
	combatUntilMS int64
	idleNextMS    int64

	channelActive bool
	channelNextMS int64
	channelIdx    int

	readyActive bool
	readyAtMS   int64
	readyStartX int16
	readyStartY int16
	readyDestX  int16
	readyDestY  int16

	fields []edFieldState

	guardNextMS int64
	guardTicks  int
}

func init() {
	RegisterTankBehavior(10000066, func() ActorBehavior {
		return &EdwinaBehavior{}
	})
}

func (e *EdwinaBehavior) OnSpawn(ctx *ActorContext) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.spawnBuffSent = false
	e.mp = 100
	if ctx.Config != nil && ctx.Config.MP > 0 {
		e.mp = ctx.Config.MP
	}
	e.combatUntilMS = 0
	e.idleNextMS = 0
	e.channelActive = false
	e.readyActive = false
	e.fields = nil
	e.guardTicks = 0
}

func (e *EdwinaBehavior) addMPLocked(delta int32) {
	e.mp += delta
	if e.mp < 0 {
		e.mp = 0
	} else if e.mp > 100 {
		e.mp = 100
	}
}

func (e *EdwinaBehavior) endChannelLocked(ctx *ActorContext) ActionResult {
	e.channelActive = false
	res := ActionResult{
		BypassMPCost:   true,
		BypassCooldown: true,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:  1,
			SkillID: edSkillE,
		}},
		Cooldowns: []CooldownEvent{{
			SlotNo:     1,
			SkillID:    edSkillE,
			CooldownMS: 1000,
		}},
	}
	for _, bid := range edChannelBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: bid,
		})
	}
	return res
}

func (e *EdwinaBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.readyActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	e.combatUntilMS = now + 5000

	if slotNo == 1 && e.channelActive {
		return e.endChannelLocked(ctx)
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   edBasicSword,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if e.mp < 10 {
			return ActionResult{}
		}
		e.channelActive = true
		e.channelNextMS = now + 500
		e.channelIdx = 1
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: true,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  1,
				SkillID: edSkillECancel,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:     1,
				SkillID:    edSkillE,
				CooldownMS: 1000,
			}},
		}
		for _, bid := range edChannelBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
		return res

	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		e.readyActive = true
		e.readyAtMS = now + 500
		e.readyStartX = ctx.PosX
		e.readyStartY = ctx.PosY
		e.readyDestX = tx
		e.readyDestY = ty
		return ActionResult{
			BypassMPCost: true,
			ImmuneMS:     500,
			Cooldowns: []CooldownEvent{{
				SlotNo:     2,
				SkillID:    edSkillSpace,
				CooldownMS: 25000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: edBuffSpImm,
				Stacks:     1,
				DurationMS: 500,
			}},
			Skills: []SkillEvent{{
				Template: edSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
		}

	case 3, 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, true)
		lx, ly := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		e.guardNextMS = now + 500
		e.guardTicks = 5
		res := ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    edSkillR,
				CooldownMS: 10000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    600,
				MoveType: 3,
			}},
		}
		for _, bid := range edGuardBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 2500,
			})
		}
		return res
	}

	return ActionResult{}
}

func (e *EdwinaBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != edBasicSword {
		return ActionResult{}
	}
	e.mu.Lock()
	e.addMPLocked(5)
	e.mu.Unlock()
	return ActionResult{MPGain: 5}
}

func (e *EdwinaBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if damage > 0 {
		e.mu.Lock()
		e.combatUntilMS = time.Now().UnixMilli() + 5000
		e.mu.Unlock()
	}
	return ActionResult{}
}

func (e *EdwinaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res ActionResult
	if !e.spawnBuffSent {
		e.spawnBuffSent = true
		e.idleNextMS = nowMs + 1000
		for _, bid := range edPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				Stacks:     1,
				DurationMS: 0,
			})
		}
	}

	if e.idleNextMS != 0 && nowMs >= e.idleNextMS {
		e.idleNextMS += 1000
		if !e.channelActive && !e.readyActive && e.guardTicks == 0 && nowMs >= e.combatUntilMS {
			e.addMPLocked(5)
			res.HealSelfMaxPct += 0.03
			res.MPGain += 5
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: edBuffIdleHP, Stacks: 1, DurationMS: 1000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: edBuffIdleMP, Stacks: 1, DurationMS: 1000},
			)
		}
	}

	if e.channelActive && nowMs >= e.channelNextMS {
		e.channelNextMS += 500
		if e.mp < 10 {
			endRes := e.endChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		} else {
			e.addMPLocked(-10)
			res.MPGain -= 10
			if e.channelIdx%2 == 0 {
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:      "circle",
					Template:   edSkillE,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      ctx.PosX,
					DestY:      ctx.PosY,
					Radius:     144,
					School:     "energy",
					DamageMult: 1.52,
					Lifesteal:  0.30,
					OnHitBuffs: []uint32{edBuffESlow},
				})
			}
			e.channelIdx++
		}
	}

	if e.guardTicks > 0 && nowMs >= e.guardNextMS {
		e.guardTicks--
		e.guardNextMS += 500
		e.addMPLocked(10)
		res.HealSelfMaxPct += 0.03
		res.MPGain += 10
	}

	if e.readyActive && nowMs >= e.readyAtMS {
		e.readyActive = false
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "rect",
			Template:   edSkillSpace,
			StartX:     e.readyStartX,
			StartY:     e.readyStartY,
			DestX:      e.readyDestX,
			DestY:      e.readyDestY,
			Radius:     600,
			HalfWidth:  75,
			School:     "energy",
			DamageMult: 2.23,
		})
		res.Objects = append(res.Objects, ObjectEvent{
			Template: edObjField,
			PosX:     e.readyStartX,
			PosY:     e.readyStartY,
			Camp:     ctx.Camp,
			OwnerID:  ctx.ActorID,
			LifeMS:   6000,
		})
		e.fields = append(e.fields, edFieldState{
			startX: e.readyStartX,
			startY: e.readyStartY,
			destX:  e.readyDestX,
			destY:  e.readyDestY,
			nextMS: nowMs + 500,
			ticks:  0,
		})
	}

	remFields := e.fields[:0]
	for i := range e.fields {
		f := &e.fields[i]
		if nowMs >= f.nextMS {
			f.ticks++
			f.nextMS += 500
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "rect",
				Template:   edObjField,
				StartX:     f.startX,
				StartY:     f.startY,
				DestX:      f.destX,
				DestY:      f.destY,
				Radius:     600,
				HalfWidth:  75,
				School:     "energy",
				DamageMult: 0.82,
				OnHitBuffs: []uint32{edBuffFldSlow},
			})
			res.DamageReducePct = 0.30
			res.DamageReduceMS = 550
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: edBuffFldDR,
				Stacks:     1,
				DurationMS: 550,
			})
			if f.ticks%2 == 0 {
				e.addMPLocked(15)
				res.HealSelfMaxPct += 0.03
				res.MPGain += 15
			}
			if f.ticks >= 12 {
				continue
			}
		}
		remFields = append(remFields, *f)
	}
	e.fields = remFields

	return res
}
