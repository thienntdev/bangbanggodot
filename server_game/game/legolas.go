package game

import (
	"math"
	"sync"
	"time"
)

const (
	legBasicNormal = uint32(315100) // Tinh Linh Vương Tử Phổ Công (1.5x physical, xuyên tường)
	legMark1       = uint32(315101) // 1 tầng Ma Pháp Ấn Ký (6s)
	legMark2       = uint32(315102) // 2 tầng Ma Pháp Ấn Ký (6s)
	legMark3       = uint32(315103) // 3 tầng Ma Pháp Ấn Ký (6s)
	legMarkBlast   = uint32(315104) // Vụ nổ ấn ký tầng 3 (400ms, 144px, 2.0x)
	legMarkFX      = uint32(315112) // Hiệu ứng kích nổ ấn ký (200ms)
	legBuffSpeed   = uint32(315121) // Tinh Linh Chi Lực (+30% tốc chạy 1.5s)
	legSkillE      = uint32(315201) // Sâm Lâm Chi Thỉ (3 tích trữ, xuyên, xuyên tường, 2.01x)
	legBuffEMark   = uint32(315203) // Ấn ký Sâm Lâm Chi Thỉ (5s)
	legSkillSpace  = uint32(315301) // Sâm Lâm Chi Nộ (xuyên tường, 4.37x)
	legRootStart   = uint32(315303) // Khởi tạo pháp trận (200ms)
	legRootField   = uint32(315304) // Pháp trận trói chân (2s)
	legBuffRoot    = uint32(315305) // Trói chân (750ms/lần)
	legSkillR      = uint32(315401) // Mưa Tên (gồng 200ms)
	legRainStart   = uint32(315402) // Mở màn mưa tên (500ms)
	legRainField   = uint32(315403) // Vùng mưa tên (3s)
	legBuffRSlow   = uint32(315405) // Làm chậm -50% (750ms)
	legBuffRCast   = uint32(315411) // Hiệu ứng bản thân khi gồng R (200ms)
)

var legMarkBuffs = []uint32{legMark1, legMark2, legMark3}

type legMarkBlastState struct {
	x          int16
	y          int16
	camp       uint8
	ownerID    uint32
	fireAtMS   int64
	generation uint64
}

type legRootFieldState struct {
	x        int16
	y        int16
	camp     uint8
	ownerID  uint32
	startAt  int64
	nextTick int64
	endAt    int64
	started  bool
}

// LegolasBehavior implements TankID 10000041 (Legolas / LegolasActions).
type LegolasBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	castEpoch     uint64
	eCount        int
	eNextChargeMS int64
	eChargeCDMS   int64
	eStartX       int16
	eStartY       int16

	rReady        bool
	rCastAtMS     int64
	rDestX        int16
	rDestY        int16
	rainStartAtMS int64

	marks   map[uint32]int
	markExp map[uint32]int64
	eHits   map[uint32]int64

	markBlasts []legMarkBlastState
	rootFields []legRootFieldState

	rainActive bool
	rainX      int16
	rainY      int16
	rainNextMS int64
	rainEndMS  int64
	rainTicks  int
}

func init() {
	RegisterTankBehavior(10000041, func() ActorBehavior {
		return &LegolasBehavior{}
	})
}

func legScaleCD(baseMS int64, cdrPct float64) int64 {
	if cdrPct <= 0 {
		return baseMS
	}
	if cdrPct > 0.40 {
		cdrPct = 0.40
	}
	scaled := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if scaled < 500 {
		return 500
	}
	return scaled
}

func (l *LegolasBehavior) IsMoveLocked(nowMS int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.rReady
}

func legMergeResult(dst *ActionResult, src ActionResult) {
	dst.Buffs = append(dst.Buffs, src.Buffs...)
	dst.Objects = append(dst.Objects, src.Objects...)
	dst.AreaHits = append(dst.AreaHits, src.AreaHits...)
}

func (l *LegolasBehavior) ensureMapsLocked() {
	if l.marks == nil {
		l.marks = make(map[uint32]int)
	}
	if l.markExp == nil {
		l.markExp = make(map[uint32]int64)
	}
	if l.eHits == nil {
		l.eHits = make(map[uint32]int64)
	}
}

func (l *LegolasBehavior) OnSpawn(ctx *ActorContext) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.castEpoch++
	l.eCount = 3
	l.eNextChargeMS = 0
	l.eChargeCDMS = legScaleCD(6000, ctx.CDRPct)
	l.rReady = false
	l.rCastAtMS = 0
	l.rainStartAtMS = 0
	l.marks = make(map[uint32]int)
	l.markExp = make(map[uint32]int64)
	l.eHits = make(map[uint32]int64)
	l.rainActive = false
	l.rainTicks = 0
}

func (l *LegolasBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	l.OnSpawn(ctx)
	return ActionResult{
		Cooldowns: []CooldownEvent{{
			SlotNo:       1,
			SkillID:      legSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        3,
			NextChargeMS: 0,
		}},
	}
}

func (l *LegolasBehavior) detonateAtLocked(actorID uint32, camp uint8, targetID uint32, tx, ty int16, now int64, casterAlive bool) ActionResult {
	l.ensureMapsLocked()
	exp, ok := l.markExp[targetID]
	stage := l.marks[targetID]
	if !ok || now >= exp || stage <= 0 {
		return ActionResult{}
	}
	l.marks[targetID] = 0
	l.markExp[targetID] = 0

	var res ActionResult
	for _, bid := range legMarkBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Remove: true})
	}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID: targetID, TemplateID: legMarkFX, InstID: legMarkFX, Stacks: 1, DurationMS: 200,
	})

	if stage == 3 {
		res.Objects = append(res.Objects, ObjectEvent{
			Template: legMarkBlast, PosX: tx, PosY: ty, Camp: camp, OwnerID: actorID, LifeMS: 400, DestroyOnExpire: true,
		})
		l.markBlasts = append(l.markBlasts, legMarkBlastState{
			x:          tx,
			y:          ty,
			camp:       camp,
			ownerID:    actorID,
			fireAtMS:   now + 400,
			generation: l.castEpoch,
		})
		return res
	}

	mult := 0.5
	if stage == 2 {
		mult = 1.0
	}
	vamp := 0.0
	if casterAlive {
		vamp = 0.5
	}
	res.AreaHits = append(res.AreaHits, AreaHitEvent{
		Shape:      "circle",
		Template:   legMarkFX,
		TargetID:   targetID,
		StartX:     tx,
		StartY:     ty,
		DestX:      tx,
		DestY:      ty,
		Radius:     5000,
		School:     "physical",
		DamageMult: mult,
		Lifesteal:  vamp,
	})
	return res
}

func (l *LegolasBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if ctx.SlotOnCD || l.rReady {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 580, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       legBasicNormal,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:     legBasicNormal,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1243,
				DamageMult:   1.5,
				School:       "physical",
				Basic:        true,
				ThroughWalls: true,
				HitRadius:    36,
			}},
		}
	case 1:
		if l.eCount <= 0 || (destX == ctx.PosX && destY == ctx.PosY) {
			return ActionResult{}
		}
		l.eCount--
		l.eChargeCDMS = legScaleCD(6000, ctx.CDRPct)
		if l.eNextChargeMS == 0 {
			l.eNextChargeMS = now + l.eChargeCDMS
		}
		l.eStartX = ctx.PosX
		l.eStartY = ctx.PosY
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:       1,
				SkillID:      legSkillE,
				CooldownMS:   1000,
				HasCount:     true,
				Count:        int8(l.eCount),
				NextChargeMS: uint64(l.eNextChargeMS),
			}},
			Fires: []FireEvent{{
				Template:     legSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1000,
				DamageMult:   2.01,
				School:       "physical",
				Piercing:     true,
				ThroughWalls: true,
				HitRadius:    84,
			}},
		}
	case 2:
		if destX == ctx.PosX && destY == ctx.PosY {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: legSkillSpace, CooldownMS: 25000}},
			Fires: []FireEvent{{
				Template:     legSkillSpace,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        857,
				DamageMult:   4.37,
				School:       "physical",
				ThroughWalls: true,
				HitRadius:    84,
			}},
		}
	case 3, 10:
		if math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 600 {
			return ActionResult{}
		}
		return l.useSkillR(ctx, destX, destY, now)
	}
	return ActionResult{}
}

func (l *LegolasBehavior) useSkillR(ctx *ActorContext, destX, destY int16, now int64) ActionResult {
	l.rReady = true
	l.rCastAtMS = now + 200
	l.rDestX = destX
	l.rDestY = destY

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: legSkillR, CooldownMS: 10000}},
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			MoveType: 5,
		}},
		Skills: []SkillEvent{{
			Template: legSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: legBuffRCast, InstID: legBuffRCast, Stacks: 1, DurationMS: 200,
		}},
	}
}

func (l *LegolasBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ensureMapsLocked()

	now := time.Now().UnixMilli()
	switch template {
	case legBasicNormal:
		if ctx.AttackerDead {
			return ActionResult{}
		}
		stage := 0
		if exp, ok := l.markExp[targetID]; ok && now < exp {
			stage = l.marks[targetID]
		}
		if stage < 3 {
			stage++
		}
		l.marks[targetID] = stage
		l.markExp[targetID] = now + 6000

		var res ActionResult
		for _, bid := range legMarkBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: bid, InstID: bid, Remove: true})
		}
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: legMarkBuffs[stage-1], InstID: legMarkBuffs[stage-1], Stacks: 1, DurationMS: 6000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: legBuffSpeed, InstID: legBuffSpeed, Stacks: 1, DurationMS: 1500},
		)
		return res

	case legSkillE:
		res := l.detonateAtLocked(ctx.ActorID, ctx.Camp, targetID, ctx.TargetX, ctx.TargetY, now, !ctx.AttackerDead)
		if exp, ok := l.eHits[targetID]; ok && now < exp {
			l.eHits[targetID] = 0
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: legBuffEMark, InstID: legBuffEMark, Remove: true})
			sx, sy := l.eStartX, l.eStartY
			if sx == 0 && sy == 0 {
				sx, sy = ctx.PosX, ctx.PosY
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:        "circle",
				Template:     legSkillE,
				TargetID:     targetID,
				StartX:       sx,
				StartY:       sy,
				DestX:        sx,
				DestY:        sy,
				Radius:       5000,
				NoDamage:     true,
				SkipNPCs:     true,
				PushTargets:  true,
				PushDist:     72,
				PushSpeed:    720,
				PushMoveType: 3,
			})
		} else {
			l.eHits[targetID] = now + 5000
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: targetID, TemplateID: legBuffEMark, InstID: legBuffEMark, Stacks: 1, DurationMS: 5000,
			})
		}
		return res

	case legSkillSpace:
		res := l.detonateAtLocked(ctx.ActorID, ctx.Camp, targetID, ctx.TargetX, ctx.TargetY, now, !ctx.AttackerDead)
		rx, ry := ctx.TargetX, ctx.TargetY
		res.Objects = append(res.Objects,
			ObjectEvent{Template: legRootStart, PosX: rx, PosY: ry, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 200, DestroyOnExpire: true},
		)
		l.rootFields = append(l.rootFields, legRootFieldState{
			x:        rx,
			y:        ry,
			camp:     ctx.Camp,
			ownerID:  ctx.ActorID,
			startAt:  now + 200,
			nextTick: now + 200,
			endAt:    now + 2200,
		})
		return res
	}
	return ActionResult{}
}

func (l *LegolasBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.rReady && (ctx.Killed || ctx.Controlled) {
		l.rReady = false
		l.rCastAtMS = 0
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: legSkillR}},
			Buffs: []BuffEvent{{
				TargetID: ctx.ActorID, TemplateID: legBuffRCast, InstID: legBuffRCast, Remove: true,
			}},
		}
	}
	return ActionResult{}
}

func (l *LegolasBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	var res ActionResult
	if l.eNextChargeMS > 0 && nowMs >= l.eNextChargeMS {
		cd := l.eChargeCDMS
		if cd <= 0 {
			cd = legScaleCD(6000, ctx.CDRPct)
		}
		for l.eCount < 3 && nowMs >= l.eNextChargeMS {
			l.eCount++
			l.eNextChargeMS += cd
		}
		if l.eCount >= 3 {
			l.eCount = 3
			l.eNextChargeMS = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       1,
			SkillID:      legSkillE,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(l.eCount),
			NextChargeMS: uint64(l.eNextChargeMS),
		})
	}

	// Cancel R windup if CC'd or dead during 200ms cast.
	if l.rReady && (ctx.Controlled || ctx.AttackerDead) {
		l.rReady = false
		l.rCastAtMS = 0
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: legSkillR})
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: legBuffRCast, InstID: legBuffRCast, Remove: true,
		})
	}

	// Mark Stage 3 delayed blasts (400ms).
	if len(l.markBlasts) > 0 {
		kept := l.markBlasts[:0]
		for _, mb := range l.markBlasts {
			if nowMs >= mb.fireAtMS {
				vamp := 0.0
				if !ctx.AttackerDead && mb.generation == l.castEpoch {
					vamp = 0.5
				}
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    legMarkBlast,
					StartX:      mb.x,
					StartY:      mb.y,
					DestX:       mb.x,
					DestY:       mb.y,
					Radius:      144,
					ExactCenter: true,
					School:      "physical",
					DamageMult:  2.0,
					Lifesteal:   vamp,
				})
			} else {
				kept = append(kept, mb)
			}
		}
		l.markBlasts = kept
	}

	// Space root fields: 200ms root_start -> 2000ms root_field (ticks at t=0, +750, +1500).
	if len(l.rootFields) > 0 {
		kept := l.rootFields[:0]
		for i := range l.rootFields {
			rf := &l.rootFields[i]
			if !rf.started && nowMs >= rf.startAt {
				rf.started = true
				res.Objects = append(res.Objects, ObjectEvent{
					Template:        legRootField,
					PosX:            rf.x,
					PosY:            rf.y,
					Camp:            rf.camp,
					OwnerID:         rf.ownerID,
					LifeMS:          2000,
					DestroyOnExpire: true,
				})
			}
			if rf.started && nowMs < rf.endAt && nowMs >= rf.nextTick {
				dur := uint32(750)
				if rem := rf.endAt - nowMs; rem < 750 {
					dur = uint32(rem)
				}
				rf.nextTick += 750
				fieldX, fieldY := rf.x, rf.y
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    legRootField,
					StartX:      fieldX,
					StartY:      fieldY,
					DestX:       fieldX,
					DestY:       fieldY,
					Radius:      144,
					ExactCenter: true,
					NoDamage:    true,
					OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
						if len(hitTargets) == 0 {
							return ActionResult{}
						}
						var b []BuffEvent
						for _, tid := range hitTargets {
							b = append(b, BuffEvent{
								TargetID:   tid,
								TemplateID: legBuffRoot,
								InstID:     legBuffRoot,
								Stacks:     1,
								DurationMS: dur,
							})
						}
						return ActionResult{Buffs: b}
					},
				})
			}
			if nowMs < rf.endAt {
				kept = append(kept, *rf)
			}
		}
		l.rootFields = kept
	}

	// R rain_cast (after 200ms windup): detonate marks in 144px + spawn legRainStart (500ms).
	if l.rReady && nowMs >= l.rCastAtMS {
		l.rReady = false
		l.rCastAtMS = 0
		rx, ry := l.rDestX, l.rDestY
		for _, a := range ctx.Actors {
			if a.Alive && a.Camp != ctx.Camp && math.Hypot(float64(a.X-rx), float64(a.Y-ry)) <= 144 {
				det := l.detonateAtLocked(ctx.ActorID, ctx.Camp, a.ID, a.X, a.Y, nowMs, !ctx.AttackerDead)
				legMergeResult(&res, det)
			}
		}
		for _, n := range ctx.NPCs {
			if n.Alive && n.Camp != ctx.Camp && math.Hypot(float64(n.X-rx), float64(n.Y-ry)) <= 144 {
				det := l.detonateAtLocked(ctx.ActorID, ctx.Camp, n.ID, n.X, n.Y, nowMs, !ctx.AttackerDead)
				legMergeResult(&res, det)
			}
		}
		res.Objects = append(res.Objects, ObjectEvent{
			Template: legRainStart, PosX: rx, PosY: ry, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 500, DestroyOnExpire: true,
		})
		l.rainStartAtMS = nowMs + 500
	}

	// R rain_start -> rain_field (after 500ms): spawn legRainField (3000ms) + schedule 4 ticks every 750ms.
	if l.rainStartAtMS > 0 && nowMs >= l.rainStartAtMS {
		l.rainStartAtMS = 0
		l.rainActive = true
		l.rainX = l.rDestX
		l.rainY = l.rDestY
		l.rainEndMS = nowMs + 3000
		l.rainNextMS = nowMs + 750
		l.rainTicks = 0
		res.Objects = append(res.Objects, ObjectEvent{
			Template: legRainField, PosX: l.rainX, PosY: l.rainY, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3000, DestroyOnExpire: true,
		})
	}

	// R rain_tick (every 750ms x 4): 0.75x physical + slow 315405 + detonate marks.
	if l.rainActive && nowMs >= l.rainNextMS {
		l.rainTicks++
		l.rainNextMS += 750
		rx, ry := l.rainX, l.rainY
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:       "circle",
			Template:    legRainField,
			StartX:      rx,
			StartY:      ry,
			DestX:       rx,
			DestY:       ry,
			Radius:      144,
			ExactCenter: true,
			School:      "physical",
			DamageMult:  0.75,
			Periodic:    true,
			OnHitBuffs:  []uint32{legBuffRSlow},
			OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
				if len(hitTargets) == 0 {
					return ActionResult{}
				}
				l.mu.Lock()
				defer l.mu.Unlock()
				var out ActionResult
				now := time.Now().UnixMilli()
				for _, tid := range hitTargets {
					tx, ty := rx, ry
					for _, a := range ctx.Actors {
						if a.ID == tid {
							tx, ty = a.X, a.Y
							break
						}
					}
					legMergeResult(&out, l.detonateAtLocked(ctx.ActorID, ctx.Camp, tid, tx, ty, now, !ctx.AttackerDead))
				}
				return out
			},
		})
		if l.rainTicks >= 4 || nowMs >= l.rainEndMS {
			l.rainActive = false
		}
	}

	return res
}
