package game

import (
	"math"
	"sync"
	"time"
)

const (
	edBasicSword   = uint32(341100) // Thánh Kiếm Đột Kích (1.0x energy)
	edBuffIdleHP   = uint32(341111) // Hồi 3% HP ngoài giao tranh
	edBuffIdleMP   = uint32(341112) // Hồi 5 MP ngoài giao tranh
	edSkillE       = uint32(341201) // Phong Thần Kết Giới
	edBuffESlow    = uint32(341212) // Làm chậm E (-25%/tầng)
	edSkillECancel = uint32(341221) // Hủy kết giới E
	edSkillSpace   = uint32(341301) // Thệ Ước Thắng Lợi Chi Kiếm
	edObjField     = uint32(341302) // Vùng kiếm 6s
	edBuffFldDot   = uint32(341311) // Dấu ấn sát thương vùng kiếm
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

	channelActive   bool
	channelNextMS   int64
	channelUnlockMS int64
	channelIdx      int

	readyActive bool
	readyGen    uint64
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
	e.channelUnlockMS = 0
	e.readyActive = false
	e.readyGen++
	e.fields = nil
	e.guardTicks = 0
}

func (e *EdwinaBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	e.mu.Lock()
	e.spawnBuffSent = true
	e.mp = 100
	if ctx.Config != nil && ctx.Config.MP > 0 {
		e.mp = ctx.Config.MP
	}
	e.idleNextMS = time.Now().UnixMilli() + 1000
	e.mu.Unlock()

	res := ActionResult{
		MPGain: e.mp,
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          edSkillE,
			PreserveCooldown: true,
		}},
	}
	for _, bid := range edPassiveBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: bid,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	return res
}

func (e *EdwinaBehavior) addMPLocked(delta int32) {
	e.mp += delta
	if e.mp < 0 {
		e.mp = 0
	} else if e.mp > 100 {
		e.mp = 100
	}
}

func edIsPointInStrip(px, py, sx, sy, dx, dy int16, length, halfWidth float64) bool {
	vx := float64(dx - sx)
	vy := float64(dy - sy)
	d := math.Hypot(vx, vy)
	if d <= 0 {
		return math.Hypot(float64(px-sx), float64(py-sy)) <= halfWidth
	}
	ux, uy := vx/d, vy/d
	rx, ry := float64(px-sx), float64(py-sy)
	along := rx*ux + ry*uy
	perp := math.Abs(rx*uy - ry*ux)
	return along >= 0 && along <= length && perp <= halfWidth
}

// ShouldHoldBorrowedSession reports whether an active Edwina channel should extend Kakashi's borrow window.
func (e *EdwinaBehavior) ShouldHoldBorrowedSession(_ int64) bool {
	e.mu.Lock()
	active := e.channelActive
	e.mu.Unlock()
	return active
}

// IsMoveLocked reports whether Edwina is stationary during her 500ms Space sword windup.
func (e *EdwinaBehavior) IsMoveLocked(nowMS int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.readyActive
}

func (e *EdwinaBehavior) endChannelLocked(ctx *ActorContext) ActionResult {
	e.channelActive = false
	e.channelUnlockMS = 0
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
	if slotNo == 1 && e.channelActive {
		if now < e.channelUnlockMS {
			return ActionResult{}
		}
		e.combatUntilMS = now + 5000
		return e.endChannelLocked(ctx)
	}
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	if (slotNo == 0 || slotNo == 2 || slotNo == 3 || slotNo == 10) && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}
	e.combatUntilMS = now + 5000

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       edBasicSword,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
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
		curMP := e.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if curMP < 10 {
			return ActionResult{}
		}
		e.channelActive = true
		e.channelNextMS = now + 500
		e.channelUnlockMS = now + 1000
		e.channelIdx = 1
		res := ActionResult{
			BypassMPCost: true,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             1,
				SkillID:            edSkillECancel,
				CooldownMS:         1000,
				KeepServerCooldown: true,
			}},
			Cooldowns: []CooldownEvent{{
				SlotNo:        1,
				SkillID:       edSkillE,
				CooldownMS:    1000,
				ExactCooldown: true,
				ServerOnly:    true,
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
		e.readyGen++
		gen := e.readyGen
		e.readyStartX = ctx.PosX
		e.readyStartY = ctx.PosY
		e.readyDestX = tx
		e.readyDestY = ty
		sx, sy := ctx.PosX, ctx.PosY
		actorID, camp := ctx.ActorID, ctx.Camp

		landSword := func() ActionResult {
			e.mu.Lock()
			if !e.readyActive || e.readyGen != gen {
				e.mu.Unlock()
				return ActionResult{}
			}
			e.readyActive = false
			nowLand := time.Now().UnixMilli()
			e.fields = append(e.fields, edFieldState{
				startX: sx,
				startY: sy,
				destX:  tx,
				destY:  ty,
				nextMS: nowLand + 500,
				ticks:  0,
			})
			e.mu.Unlock()
			return ActionResult{
				Skills: []SkillEvent{{
					Template: edSkillSpace,
					TargetID: actorID,
					StartX:   sx,
					StartY:   sy,
					DestX:    tx,
					DestY:    ty,
					Ready:    0,
				}},
				AreaHits: []AreaHitEvent{{
					Shape:       "rect",
					Template:    edSkillSpace,
					StartX:      sx,
					StartY:      sy,
					DestX:       tx,
					DestY:       ty,
					Radius:      600,
					HalfWidth:   75,
					ExactCenter: true,
					School:      "energy",
					DamageMult:  2.23,
				}},
				Objects: []ObjectEvent{{
					Template:        edObjField,
					PosX:            sx,
					PosY:            sy,
					Camp:            camp,
					OwnerID:         actorID,
					LifeMS:          6000,
					DestroyOnExpire: true,
				}},
			}
		}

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
			Delayed: []DelayedAction{{
				DelayMS: 500,
				Run:     landSword,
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
				SlotNo:     10,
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
	e.mu.Lock()
	defer e.mu.Unlock()

	if damage > 0 {
		e.combatUntilMS = time.Now().UnixMilli() + 5000
	}
	if ctx != nil && ctx.Killed {
		var res ActionResult
		if e.readyActive {
			e.readyActive = false
			e.readyGen++
			res.SkillStops = append(res.SkillStops, SkillStopEvent{
				CasterID: ctx.ActorID,
				SkillID:  edSkillSpace,
			})
		}
		if e.channelActive {
			endRes := e.endChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
		e.guardTicks = 0
		return res
	}
	return ActionResult{}
}

func (e *EdwinaBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var res ActionResult
	if !e.spawnBuffSent && (ctx == nil || !ctx.IsBorrowed) {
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

	if (ctx == nil || !ctx.IsBorrowed) && e.idleNextMS != 0 && nowMs >= e.idleNextMS {
		e.idleNextMS += 1000
		idle := !e.channelActive && !e.readyActive && e.guardTicks == 0 && nowMs >= e.combatUntilMS
		if idle {
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: edBuffIdleHP, Stacks: 1, DurationMS: 1000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: edBuffIdleMP, Stacks: 1, DurationMS: 1000},
			)
		} else {
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: edBuffIdleHP},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: edBuffIdleMP},
			)
		}
	}

	if e.channelActive && nowMs >= e.channelNextMS {
		e.channelNextMS += 500
		curMP := e.mp
		if ctx.HasMP {
			curMP = ctx.MP
		}
		if curMP < 10 {
			endRes := e.endChannelLocked(ctx)
			res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
			res.Cooldowns = append(res.Cooldowns, endRes.Cooldowns...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		} else {
			e.addMPLocked(-10)
			res.MPGain -= 10
			if e.channelIdx%2 == 0 {
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    edSkillE,
					StartX:      ctx.PosX,
					StartY:      ctx.PosY,
					DestX:       ctx.PosX,
					DestY:       ctx.PosY,
					Radius:      144,
					ExactCenter: true,
					School:      "energy",
					DamageMult:  1.52,
					Lifesteal:   0.30,
					OnHitBuffs:  []uint32{edBuffESlow},
				})
			}
			e.channelIdx++
		}
	}

	if e.guardTicks > 0 && nowMs >= e.guardNextMS {
		e.guardTicks--
		e.guardNextMS += 500
	}

	remFields := e.fields[:0]
	for i := range e.fields {
		f := &e.fields[i]
		if nowMs >= f.nextMS {
			f.ticks++
			f.nextMS += 500
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:       "rect",
				Template:    edObjField,
				StartX:      f.startX,
				StartY:      f.startY,
				DestX:       f.destX,
				DestY:       f.destY,
				Radius:      600,
				HalfWidth:   75,
				ExactCenter: true,
				Periodic:    true,
				School:      "energy",
				DamageMult:  0.82,
				OnHitBuffs:  []uint32{edBuffFldDot, edBuffFldSlow},
			})
			if edIsPointInStrip(ctx.PosX, ctx.PosY, f.startX, f.startY, f.destX, f.destY, 600, 75) {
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
