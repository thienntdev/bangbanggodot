package game

import (
	"math"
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
	luffyBuffWallStun = uint32(320411) // Choáng 1s khi đập tường / va chạm tank
)

type luffyPushState struct {
	targetID uint32
	startX   int16
	startY   int16
	destX    int16
	destY    int16
	startAt  int64
	endAt    int64
	hitWall  bool
	maxHP    int32
}

// LuffyBehavior implements TankID 10000046 (Luffy / LuffyActions).
type LuffyBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	channelActive bool
	channelDestX  int16
	channelDestY  int16
	channelNextMS int64
	channelTicks  int

	pushes     []*luffyPushState
	pushPairs  map[[2]uint32]bool
}

func init() {
	RegisterTankBehavior(10000046, func() ActorBehavior {
		return &LuffyBehavior{}
	})
}

func (l *LuffyBehavior) IsMoveLocked(nowMS int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.channelActive
}

func (l *LuffyBehavior) OnSpawn(ctx *ActorContext) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.spawnBuffSent = false
	l.channelActive = false
	l.channelTicks = 0
	l.pushes = nil
	l.pushPairs = make(map[[2]uint32]bool)
}

func (l *LuffyBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	l.OnSpawn(ctx)
	l.mu.Lock()
	l.spawnBuffSent = true
	l.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: luffyPassiveBuff, InstID: luffyPassiveBuff, Stacks: 1,
		}},
	}
}

func (l *LuffyBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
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
		// E = 320301 (Cự Nhân Chi Thương): 360x72 strip (HalfWidth=36), 1.24x physical + push 240px with wall/tank collision.
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 360, false)
		dirX := float64(tx - ctx.PosX)
		dirY := float64(ty - ctx.PosY)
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
				Shape:       "rect",
				Template:    luffySkillE,
				StartX:      ctx.PosX,
				StartY:      ctx.PosY,
				DestX:       tx,
				DestY:       ty,
				Radius:      360,
				HalfWidth:   36,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  1.24,
				OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
					if len(hitTargets) == 0 {
						return ActionResult{}
					}
					l.mu.Lock()
					defer l.mu.Unlock()
					if l.pushPairs == nil {
						l.pushPairs = make(map[[2]uint32]bool)
					}
					var out ActionResult
					tNow := time.Now().UnixMilli()
					for _, tid := range hitTargets {
						var snap *ActorPosSnapshot
						for i := range ctx.Actors {
							if ctx.Actors[i].ID == tid {
								snap = &ctx.Actors[i]
								break
							}
						}
						if snap == nil || !snap.Alive || snap.CCImmune {
							continue
						}
						rawFinX, rawFinY := Aimed(snap.X, snap.Y, snap.X+int16(dirX), snap.Y+int16(dirY), 240, true)
						finX, finY := ClipTankMotion(ctx.Walls, snap.X, snap.Y, rawFinX, rawFinY, ctx.Bounds)
						dist := math.Hypot(float64(finX-snap.X), float64(finY-snap.Y))
						durMS := int64(math.Round(dist * 1000.0 / 480.0))
						if durMS < 20 {
							durMS = 20
						}
						hitWall := finX != rawFinX || finY != rawFinY
						maxHP := snap.MaxHP
						if maxHP <= 0 {
							maxHP = 3000
						}
						l.pushes = append(l.pushes, &luffyPushState{
							targetID: tid,
							startX:   snap.X,
							startY:   snap.Y,
							destX:    finX,
							destY:    finY,
							startAt:  tNow,
							endAt:    tNow + durMS,
							hitWall:  hitWall,
							maxHP:    maxHP,
						})
						out.Buffs = append(out.Buffs,
							BuffEvent{TargetID: tid, TemplateID: luffyBuffEKnock, InstID: luffyBuffEKnock, Stacks: 1, DurationMS: uint32(durMS)},
							BuffEvent{TargetID: tid, TemplateID: luffyBuffEKnockTr, InstID: luffyBuffEKnockTr, Stacks: 1, DurationMS: uint32(durMS)},
						)
						out.Moves = append(out.Moves, MoveEvent{
							TargetID: tid, DestX: finX, DestY: finY, Speed: 480, MoveType: 1,
						})
					}
					return out
				},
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
				Shape:       "cone",
				Template:    luffySkillSpace,
				StartX:      ctx.PosX,
				StartY:      ctx.PosY,
				DestX:       tx,
				DestY:       ty,
				Radius:      360,
				AngleDeg:    60,
				ExactCenter: true,
				NoDamage:    true,
				OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
					if len(hitTargets) == 0 {
						return ActionResult{}
					}
					var b []BuffEvent
					for _, tid := range hitTargets {
						b = append(b, BuffEvent{
							TargetID: tid, TemplateID: luffyBuffSpRoot, InstID: luffyBuffSpRoot, Stacks: 1, DurationMS: 1000,
						})
					}
					return ActionResult{Buffs: b}
				},
			}},
		}
	}
	return ActionResult{}
}

func (l *LuffyBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.channelActive && (ctx.Killed || ctx.Controlled) {
		l.channelActive = false
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: luffySkillSpace}},
		}
	}
	return ActionResult{}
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

	// Cancel Space channel if CC'd, silenced, or dead.
	if l.channelActive && (ctx.Controlled || ctx.AttackerDead) {
		l.channelActive = false
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: luffySkillSpace})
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
			Shape:       "cone",
			Template:    luffySkillSpace,
			StartX:      ctx.PosX,
			StartY:      ctx.PosY,
			DestX:       l.channelDestX,
			DestY:       l.channelDestY,
			Radius:      360,
			AngleDeg:    60,
			ExactCenter: true,
			School:      "physical",
			DamageMult:  0.91,
			OnHitBuffs:  onHit,
		})
		if l.channelTicks >= 5 {
			l.channelActive = false
		}
	}

	// Monitor active E pushes for wall or tank-to-tank collisions.
	if len(l.pushes) > 0 {
		kept := l.pushes[:0]
		for _, p := range l.pushes {
			var targetSnap *ActorPosSnapshot
			for i := range ctx.Actors {
				if ctx.Actors[i].ID == p.targetID {
					targetSnap = &ctx.Actors[i]
					break
				}
			}
			if targetSnap == nil || !targetSnap.Alive {
				continue
			}
			frac := 1.0
			if p.endAt > p.startAt && nowMs < p.endAt {
				frac = float64(nowMs-p.startAt) / float64(p.endAt-p.startAt)
			}
			curX := int16(math.Round(float64(p.startX) + float64(p.destX-p.startX)*frac))
			curY := int16(math.Round(float64(p.startY) + float64(p.destY-p.startY)*frac))

			var collidedOther *ActorPosSnapshot
			for i := range ctx.Actors {
				other := &ctx.Actors[i]
				if other.ID == p.targetID || !other.Alive || other.Untargetable {
					continue
				}
				pair := [2]uint32{p.targetID, other.ID}
				if pair[0] > pair[1] {
					pair[0], pair[1] = pair[1], pair[0]
				}
				if l.pushPairs[pair] {
					continue
				}
				if math.Hypot(float64(curX-other.X), float64(curY-other.Y)) <= 72 {
					l.pushPairs[pair] = true
					collidedOther = other
					break
				}
			}

			if collidedOther != nil || nowMs >= p.endAt {
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: p.targetID, TemplateID: luffyBuffEKnock, InstID: luffyBuffEKnock, Remove: true},
					BuffEvent{TargetID: p.targetID, TemplateID: luffyBuffEKnockTr, InstID: luffyBuffEKnockTr, Remove: true},
				)
				res.Moves = append(res.Moves, MoveEvent{
					TargetID: p.targetID, DestX: curX, DestY: curY, Speed: 0, MoveType: 5,
				})
				if collidedOther != nil || p.hitWall {
					rawSlam := float64(p.maxHP) * 0.05
					res.Buffs = append(res.Buffs, BuffEvent{
						TargetID: p.targetID, TemplateID: luffyBuffWallStun, InstID: luffyBuffWallStun, Stacks: 1, DurationMS: 1000,
					})
					res.AreaHits = append(res.AreaHits, AreaHitEvent{
						Shape:       "circle",
						Template:    luffySkillE,
						TargetID:    p.targetID,
						StartX:      curX,
						StartY:      curY,
						DestX:       curX,
						DestY:       curY,
						Radius:      144,
						ExactCenter: true,
						School:      "physical",
						RawOverride: rawSlam,
					})
					if collidedOther != nil && collidedOther.Camp != ctx.Camp {
						res.Buffs = append(res.Buffs, BuffEvent{
							TargetID: collidedOther.ID, TemplateID: luffyBuffWallStun, InstID: luffyBuffWallStun, Stacks: 1, DurationMS: 1000,
						})
						res.AreaHits = append(res.AreaHits, AreaHitEvent{
							Shape:       "circle",
							Template:    luffySkillE,
							TargetID:    collidedOther.ID,
							StartX:      collidedOther.X,
							StartY:      collidedOther.Y,
							DestX:       collidedOther.X,
							DestY:       collidedOther.Y,
							Radius:      144,
							ExactCenter: true,
							School:      "physical",
							RawOverride: rawSlam,
						})
					}
				}
			} else {
				kept = append(kept, p)
			}
		}
		l.pushes = kept
	}

	return res
}
