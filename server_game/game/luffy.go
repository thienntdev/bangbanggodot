package game

import (
	"sync"
	"time"
)

const (
	luffyBasicNormal  = uint32(320100) // Hải Tặc Hỏa Pháo (1.0x physical)
	luffyBuffImmune   = uint32(320101) // Cao Su Thể Chất (miễn nhiễm sát thương 3s)
	luffyPassiveBuff  = uint32(320102) // Cao Su Thể Chất (theo dõi ngưỡng 40% HP)
	luffySkillSpace   = uint32(320201) // Cao Su Thương (kênh 1s, 5 nhịp 0.91x)
	luffyBuffSpRoot   = uint32(320211) // Trói chân Cao Su Thương (200ms)
	luffySkillE       = uint32(320301) // Cự Nhân Chi Thương (360x72, đẩy 240px)
	luffyBuffEKnock   = uint32(320311) // Đang bị đẩy lùi (500ms)
	luffyBuffEKnockTr = uint32(320321) // Đánh dấu va chạm đẩy lùi (2s)
	luffyBuffWallStun = uint32(320411) // Choáng 1s khi đập tường
)

// LuffyBehavior implements TankID 10000046 (Luffy / LuffyActions).
type LuffyBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent  bool
	passiveReadyMS int64
	accumulatedDmg int32

	channelActive bool
	channelDestX  int16
	channelDestY  int16
	channelNextMS int64
	channelTicks  int
}

func init() {
	RegisterTankBehavior(10000046, func() ActorBehavior {
		return &LuffyBehavior{}
	})
}

func (l *LuffyBehavior) OnSpawn(ctx *ActorContext) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.spawnBuffSent = false
	l.passiveReadyMS = 0
	l.accumulatedDmg = 0
	l.channelActive = false
	l.channelTicks = 0
}

func (l *LuffyBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.channelActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   luffyBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      583,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E = 320301 (Cự Nhân Chi Thương): 360x72 rect, 1.24x physical + push 240px
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, false)
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: luffySkillE, CooldownMS: 8000}},
			Skills: []SkillEvent{{
				Template: luffySkillE,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:              "rect",
				Template:           luffySkillE,
				StartX:             ctx.PosX,
				StartY:             ctx.PosY,
				DestX:              tx,
				DestY:              ty,
				Radius:             360,
				HalfWidth:          72,
				School:             "physical",
				DamageMult:         1.24,
				OnHitBuffs:         []uint32{luffyBuffEKnock, luffyBuffEKnockTr},
				PushTargets:        true,
				PushDestX:          px,
				PushDestY:          py,
				PushSpeed:          480,
				PushMoveType:       1,
				WallSlamMissingPct: 0.05,
				WallSlamBuff:       luffyBuffWallStun,
			}},
		}

	case 2:
		// Space = 320201 (Cao Su Thương): 1000ms channel, 5 punches every 200ms
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, false)
		l.channelActive = true
		l.channelDestX = tx
		l.channelDestY = ty
		l.channelNextMS = now + 200
		l.channelTicks = 0
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: luffySkillSpace, CooldownMS: 25000}},
			Skills: []SkillEvent{{
				Template: luffySkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Moves: []MoveEvent{{
				DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "cone",
				Template:   luffySkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     360,
				AngleDeg:   60,
				OnHitBuffs: []uint32{luffyBuffSpRoot},
			}},
		}
	}
	return ActionResult{}
}

func (l *LuffyBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if damage <= 0 {
		return ActionResult{}
	}
	l.accumulatedDmg += damage
	maxHP := int32(3328)
	if ctx != nil && ctx.Config != nil && ctx.Config.HP > 0 {
		maxHP = ctx.Config.HP
	}

	now := time.Now().UnixMilli()
	var res ActionResult
	if l.accumulatedDmg >= (maxHP*6)/10 && now >= l.passiveReadyMS {
		l.passiveReadyMS = now + 30000
		l.accumulatedDmg = 0
		res.ImmuneMS = 3000
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: luffyBuffImmune, InstID: luffyBuffImmune, Stacks: 1, DurationMS: 3000,
		})
	}
	return res
}

func (l *LuffyBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	var res ActionResult
	if !l.spawnBuffSent {
		l.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: luffyPassiveBuff, InstID: luffyPassiveBuff, Stacks: 1,
		})
	}

	if l.channelActive && nowMs >= l.channelNextMS {
		l.channelTicks++
		l.channelNextMS += 200
		var onHit []uint32
		if l.channelTicks < 5 {
			onHit = []uint32{luffyBuffSpRoot}
		}
		res.Skills = append(res.Skills, SkillEvent{
			Template: luffySkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    l.channelDestX,
			DestY:    l.channelDestY,
		})
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "cone",
			Template:   luffySkillSpace,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      l.channelDestX,
			DestY:      l.channelDestY,
			Radius:     360,
			AngleDeg:   60,
			School:     "physical",
			DamageMult: 0.91,
			OnHitBuffs: onHit,
		})
		if l.channelTicks >= 5 {
			l.channelActive = false
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: luffySkillSpace})
		}
	}

	return res
}
