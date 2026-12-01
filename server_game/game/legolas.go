package game

import (
	"sync"
	"time"
)

const (
	legBasicNormal = uint32(315100) // Tinh Linh Vương Tử Phổ Công (1.5x physical)
	legMark1       = uint32(315101) // 1 tầng Ma Pháp Ấn Ký (6s)
	legMark2       = uint32(315102) // 2 tầng Ma Pháp Ấn Ký (6s)
	legMark3       = uint32(315103) // 3 tầng Ma Pháp Ấn Ký (6s)
	legMarkBlast   = uint32(315104) // Vụ nổ ấn ký tầng 3 (400ms, 144px, 2.0x)
	legMarkFX      = uint32(315112) // Hiệu ứng kích nổ ấn ký (200ms)
	legBuffSpeed   = uint32(315121) // Tinh Linh Chi Lực (+30% tốc chạy 1.5s)
	legSkillE      = uint32(315201) // Sâm Lâm Chi Thỉ (3 tích trữ, xuyên, 2.01x)
	legBuffEMark   = uint32(315203) // Ấn ký Sâm Lâm Chi Thỉ (5s)
	legSkillSpace  = uint32(315301) // Sâm Lâm Chi Nộ (4.37x)
	legRootStart   = uint32(315303) // Khởi tạo pháp trận (200ms)
	legRootField   = uint32(315304) // Pháp trận trói chân (2s)
	legBuffRoot    = uint32(315305) // Trói chân (750ms)
	legSkillR      = uint32(315401) // Mưa Tên (gồng 200ms)
	legRainStart   = uint32(315402) // Mở màn mưa tên (500ms)
	legRainField   = uint32(315403) // Vùng mưa tên (3s)
	legBuffRSlow   = uint32(315405) // Làm chậm -50% (750ms)
	legBuffRCast   = uint32(315411) // Hiệu ứng bản thân khi gồng R (200ms)
)

var legMarkBuffs = []uint32{legMark1, legMark2, legMark3}

// LegolasBehavior implements TankID 10000041 (Legolas / LegolasActions).
type LegolasBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	castEpoch     uint64
	eCount        int
	eNextChargeMS int64
	rReady        bool

	marks   map[uint32]int
	markExp map[uint32]int64
	eHits   map[uint32]int64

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

func (l *LegolasBehavior) OnSpawn(ctx *ActorContext) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.castEpoch++
	l.eCount = 3
	l.eNextChargeMS = 0
	l.rReady = false
	l.marks = make(map[uint32]int)
	l.markExp = make(map[uint32]int64)
	l.eHits = make(map[uint32]int64)
	l.rainActive = false
	l.rainTicks = 0
}

func (l *LegolasBehavior) detonateLocked(ctx *ActorContext, targetID uint32, now int64) ActionResult {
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
		epoch := l.castEpoch
		bx, by := ctx.TargetX, ctx.TargetY
		res.Objects = append(res.Objects, ObjectEvent{
			Template: legMarkBlast, PosX: bx, PosY: by, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 400, DestroyOnExpire: true,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 400,
			Run: func() ActionResult {
				l.mu.Lock()
				cancelled := l.castEpoch != epoch
				l.mu.Unlock()
				if cancelled {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   legMarkBlast,
						StartX:     bx,
						StartY:     by,
						DestX:      bx,
						DestY:      by,
						Radius:     144,
						School:     "physical",
						DamageMult: 2.0,
						Lifesteal:  0.5,
					}},
				}
			},
		})
		return res
	}

	mult := 0.5
	if stage == 2 {
		mult = 1.0
	}
	res.AreaHits = append(res.AreaHits, AreaHitEvent{
		Shape:      "circle",
		Template:   legMarkFX,
		StartX:     ctx.TargetX,
		StartY:     ctx.TargetY,
		DestX:      ctx.TargetX,
		DestY:      ctx.TargetY,
		Radius:     72,
		School:     "physical",
		DamageMult: mult,
		Lifesteal:  0.5,
	})
	return res
}

func (l *LegolasBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.rReady {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 580, false)
		return ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   legBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1243,
				DamageMult: 1.5,
				School:     "physical",
				Basic:      true,
			}},
		}
	case 1:
		if l.eCount <= 0 {
			return ActionResult{}
		}
		l.eCount--
		if l.eNextChargeMS == 0 {
			l.eNextChargeMS = now + 6000
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: legSkillE, CooldownMS: 1000}},
			Fires: []FireEvent{{
				Template:   legSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      1000,
				DamageMult: 2.01,
				School:     "physical",
				Piercing:   true,
			}},
		}
	case 2:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: legSkillSpace, CooldownMS: 25000}},
			Fires: []FireEvent{{
				Template:   legSkillSpace,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      857,
				DamageMult: 4.37,
				School:     "physical",
			}},
		}
	case 10:
		return l.useSkillR(ctx, destX, destY)
	}
	return ActionResult{}
}

func (l *LegolasBehavior) useSkillR(ctx *ActorContext, destX, destY int16) ActionResult {
	l.rReady = true
	epoch := l.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)

	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: legSkillR, CooldownMS: 10000}},
		Skills: []SkillEvent{{
			Template: legSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: legBuffRCast, InstID: legBuffRCast, Stacks: 1, DurationMS: 200,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 200,
			Run: func() ActionResult {
				l.mu.Lock()
				if l.castEpoch != epoch || !l.rReady {
					l.mu.Unlock()
					return ActionResult{}
				}
				l.rReady = false
				l.mu.Unlock()

				return ActionResult{
					Objects: []ObjectEvent{{
						Template: legRainStart, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 500, DestroyOnExpire: true,
					}},
					Delayed: []DelayedAction{{
						DelayMS: 500,
						Run: func() ActionResult {
							now := time.Now().UnixMilli()
							l.mu.Lock()
							if l.castEpoch != epoch {
								l.mu.Unlock()
								return ActionResult{}
							}
							l.rainActive = true
							l.rainX = tx
							l.rainY = ty
							l.rainEndMS = now + 3000
							l.rainNextMS = now + 750
							l.rainTicks = 0
							l.mu.Unlock()

							return ActionResult{
								Objects: []ObjectEvent{{
									Template: legRainField, PosX: tx, PosY: ty, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 3000, DestroyOnExpire: true,
								}},
							}
						},
					}},
				}
			},
		}},
	}
}

func (l *LegolasBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case legBasicNormal:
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
		res := l.detonateLocked(ctx, targetID, now)
		if exp, ok := l.eHits[targetID]; ok && now < exp {
			l.eHits[targetID] = 0
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: targetID, TemplateID: legBuffEMark, InstID: legBuffEMark, Remove: true})
			px, py := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 72, true)
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:        "circle",
				Template:     legSkillE,
				StartX:       ctx.TargetX,
				StartY:       ctx.TargetY,
				DestX:        ctx.TargetX,
				DestY:        ctx.TargetY,
				Radius:       48,
				PushTargets:  true,
				PushDestX:    px,
				PushDestY:    py,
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
		res := l.detonateLocked(ctx, targetID, now)
		rx, ry := ctx.TargetX, ctx.TargetY
		res.Objects = append(res.Objects,
			ObjectEvent{Template: legRootStart, PosX: rx, PosY: ry, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 200, DestroyOnExpire: true},
			ObjectEvent{Template: legRootField, PosX: rx, PosY: ry, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 2000, DestroyOnExpire: true},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   legRootField,
			StartX:     rx,
			StartY:     ry,
			DestX:      rx,
			DestY:      ry,
			Radius:     144,
			OnHitBuffs: []uint32{legBuffRoot},
		})
		return res
	}
	return ActionResult{}
}

func (l *LegolasBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.rReady && damage > 0 {
		l.rReady = false
		l.castEpoch++
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: legSkillR}},
		}
	}
	return ActionResult{}
}

func (l *LegolasBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	var res ActionResult
	if l.eNextChargeMS > 0 && nowMs >= l.eNextChargeMS {
		for l.eCount < 3 && nowMs >= l.eNextChargeMS {
			l.eCount++
			l.eNextChargeMS += 6000
		}
		if l.eCount >= 3 {
			l.eCount = 3
			l.eNextChargeMS = 0
		}
	}

	if l.rainActive && nowMs >= l.rainNextMS {
		l.rainTicks++
		l.rainNextMS += 750
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   legRainField,
			StartX:     l.rainX,
			StartY:     l.rainY,
			DestX:      l.rainX,
			DestY:      l.rainY,
			Radius:     144,
			School:     "physical",
			DamageMult: 0.75,
			OnHitBuffs: []uint32{legBuffRSlow},
		})
		if l.rainTicks >= 4 || nowMs >= l.rainEndMS {
			l.rainActive = false
		}
	}

	return res
}
