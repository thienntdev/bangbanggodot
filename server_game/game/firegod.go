package game

import (
	"math"
	"sync"
	"time"
)

const (
	fgTankID uint32 = 10000105

	fgBasicAttack uint32 = 380100
	fgBuffTrail   uint32 = 380111
	fgBuffBurn1   uint32 = 380121
	fgMelee1      uint32 = 380141
	fgObjLava     uint32 = 380144
	fgObjDeathExp uint32 = 380161

	fgSkillE      uint32 = 380201
	fgObjELand    uint32 = 380202
	fgBuffEJump   uint32 = 380203
	fgSkillELand  uint32 = 380211
	fgBuffESlow   uint32 = 380212
	fgBuffELand1  uint32 = 380214
	fgBuffELand2  uint32 = 380215
	fgObjEWindup  uint32 = 380221

	fgSkillSpace     uint32 = 380301
	fgBuffSpaceSpd   uint32 = 380301
	fgBuffSpaceReady uint32 = 380302
	fgSkillSpaceHit  uint32 = 380311
	fgBuffSpaceStun  uint32 = 380312

	fgSkillR     uint32 = 380401
	fgBuffRDef   uint32 = 380401
	fgBuffRStage uint32 = 380402
	fgBuffRAura  uint32 = 380411
)

func init() {
	RegisterTankBehavior(fgTankID, func() ActorBehavior {
		return &FireGodBehavior{}
	})
}

type fgLavaPool struct {
	posX     int16
	posY     int16
	nextTick int64
	expireAt int64
}

// FireGodBehavior implements Hỏa Thần (10000105) matching firegod_actions.py.
type FireGodBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch      uint64
	meleeStage int // -1 = ranged, 0..2 = melee combo stage

	trailEndAt    int64
	trailNextAt   int64
	trailPrevX    int16
	trailPrevY    int16
	hasTrailPrev  bool
	lavaPools     []fgLavaPool
}

func (f *FireGodBehavior) OnSpawn(ctx *ActorContext) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.epoch++
	f.meleeStage = -1
	f.trailEndAt = 0
	f.trailNextAt = 0
	f.hasTrailPrev = false
	f.lavaPools = nil
}

func (f *FireGodBehavior) beginTrailLocked(ctx *ActorContext, now int64) BuffEvent {
	f.trailEndAt = now + 2000
	f.trailNextAt = now + 300
	f.trailPrevX = ctx.PosX
	f.trailPrevY = ctx.PosY
	f.hasTrailPrev = true
	return BuffEvent{
		TargetID:   ctx.ActorID,
		TemplateID: fgBuffTrail,
		Stacks:     1,
		DurationMS: 2000,
	}
}

func (f *FireGodBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	var res ActionResult

	if f.trailEndAt > 0 && nowMs <= f.trailEndAt && nowMs >= f.trailNextAt {
		f.trailNextAt = nowMs + 300
		if !f.hasTrailPrev || math.Hypot(float64(ctx.PosX-f.trailPrevX), float64(ctx.PosY-f.trailPrevY)) > 0 {
			f.trailPrevX = ctx.PosX
			f.trailPrevY = ctx.PosY
			f.hasTrailPrev = true
			res.Objects = append(res.Objects, ObjectEvent{
				Template:        fgObjLava,
				PosX:            ctx.PosX,
				PosY:            ctx.PosY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          6000,
				DestroyOnExpire: true,
			})
			f.lavaPools = append(f.lavaPools, fgLavaPool{
				posX:     ctx.PosX,
				posY:     ctx.PosY,
				nextTick: nowMs + 1000,
				expireAt: nowMs + 6000,
			})
		}
	}

	if len(f.lavaPools) > 0 {
		remaining := f.lavaPools[:0]
		for i := range f.lavaPools {
			p := &f.lavaPools[i]
			if nowMs >= p.nextTick {
				p.nextTick = nowMs + 1000
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:      "circle",
					Template:   fgObjLava,
					StartX:     p.posX,
					StartY:     p.posY,
					DestX:      p.posX,
					DestY:      p.posY,
					Radius:     72,
					School:     "energy",
					DamageMult: 0,
					OnHitBuffs: []uint32{fgBuffBurn1},
				})
			}
			if nowMs < p.expireAt {
				remaining = append(remaining, *p)
			}
		}
		f.lavaPools = remaining
	}

	return res
}

func (f *FireGodBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	tx, ty := ctx.TargetX, ctx.TargetY
	if tx == 0 && ty == 0 {
		tx, ty = ctx.PosX, ctx.PosY
	}
	return ActionResult{
		Objects: []ObjectEvent{{
			Template:        fgObjDeathExp,
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          300,
			DestroyOnExpire: true,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 300,
			Run: func() ActionResult {
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   fgObjDeathExp,
						StartX:     tx,
						StartY:     ty,
						DestX:      tx,
						DestY:      ty,
						Radius:     168,
						School:     "energy",
						DamageMult: 1.0,
					}},
				}
			},
		}},
	}
}

func (f *FireGodBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := f.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		if f.meleeStage < 0 || f.meleeStage > 2 {
			tx, ty := Aimed(startX, startY, destX, destY, 480, false)
			return ActionResult{
				Fires: []FireEvent{{
					Template:   fgBasicAttack,
					StartX:     startX,
					StartY:     startY,
					DestX:      tx,
					DestY:      ty,
					Speed:      600,
					DamageMult: 1.0,
					School:     "energy",
					Basic:      true,
				}},
			}
		}

		stage := f.meleeStage
		skillID := fgMelee1 + uint32(stage)
		shape := "cone"
		radius := 192.0
		angle := 180.0
		if stage == 2 {
			shape = "circle"
			radius = 216.0
			angle = 0
		}

		var buffs []BuffEvent
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + uint32(stage)})
		nextSlotSkill := fgBasicAttack
		if stage < 2 {
			f.meleeStage = stage + 1
			nextSlotSkill = fgMelee1 + uint32(f.meleeStage)
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: fgBuffRStage + uint32(f.meleeStage), Stacks: 1})
		} else {
			f.meleeStage = -1
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRAura})
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: skillID, StartX: startX, StartY: startY, DestX: destX, DestY: destY}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextSlotSkill}},
			AreaHits: []AreaHitEvent{{
				Shape:      shape,
				Template:   skillID,
				StartX:     startX,
				StartY:     startY,
				DestX:      destX,
				DestY:      destY,
				Radius:     radius,
				AngleDeg:   angle,
				School:     "energy",
				DamageMult: 1.5,
				Basic:      true,
				Lifesteal:  0.75,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					return ActionResult{
						CooldownPcts: []CooldownPctEvent{{SlotNo: 1, SkillID: fgSkillE, Factor: 0.9}},
					}
				},
			}},
		}

	case 1:
		trailBuff := f.beginTrailLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 480, true)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		speed := int16(math.Max(1, math.Hypot(float64(lx-startX), float64(ly-startY))*2))

		return ActionResult{
			Skills:    []SkillEvent{{Template: fgSkillE, StartX: startX, StartY: startY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: fgSkillE, CooldownMS: 8000}},
			Buffs:     []BuffEvent{trailBuff},
			Objects: []ObjectEvent{{
				Template:        fgObjEWindup,
				PosX:            startX,
				PosY:            startY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          300,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{
				{
					DelayMS: 300,
					Run: func() ActionResult {
						f.mu.Lock()
						valid := f.epoch == epoch
						f.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: speed, MoveType: 4}},
							Buffs: []BuffEvent{{TargetID: ctx.ActorID, TemplateID: fgBuffEJump, Stacks: 1, DurationMS: 800}},
							Objects: []ObjectEvent{{
								Template:        fgObjELand,
								PosX:            lx,
								PosY:            ly,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								LifeMS:          200,
								DestroyOnExpire: true,
							}},
						}
					},
				},
				{
					DelayMS: 850,
					Run: func() ActionResult {
						f.mu.Lock()
						valid := f.epoch == epoch
						f.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Skills: []SkillEvent{{Template: fgSkillELand, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							Buffs: []BuffEvent{
								{TargetID: ctx.ActorID, TemplateID: fgBuffELand1, Stacks: 1, DurationMS: 2000},
								{TargetID: ctx.ActorID, TemplateID: fgBuffELand2, Stacks: 1, DurationMS: 2000},
							},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   fgSkillELand,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     192,
								School:     "energy",
								DamageMult: 2.29,
								OnHitBuffs: []uint32{fgBuffBurn1, fgBuffESlow},
							}},
						}
					},
				},
			},
		}

	case 2:
		trailBuff := f.beginTrailLocked(ctx, now)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: fgSkillSpace, CooldownMS: 20000}},
			Buffs: []BuffEvent{
				trailBuff,
				{TargetID: ctx.ActorID, TemplateID: fgBuffSpaceSpd, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: fgBuffSpaceReady, Stacks: 1, DurationMS: 2000},
			},
			Delayed: []DelayedAction{{
				DelayMS: 2000,
				Run: func() ActionResult {
					f.mu.Lock()
					valid := f.epoch == epoch
					f.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					return ActionResult{
						Skills: []SkillEvent{{Template: fgSkillSpaceHit, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   fgSkillSpaceHit,
							StartX:     ctx.PosX,
							StartY:     ctx.PosY,
							DestX:      ctx.PosX,
							DestY:      ctx.PosY,
							Radius:     192,
							School:     "energy",
							DamageMult: 7.25,
							OnHitBuffs: []uint32{fgBuffBurn1, fgBuffSpaceStun},
						}},
					}
				},
			}},
		}

	case 10:
		trailBuff := f.beginTrailLocked(ctx, now)
		f.meleeStage = 0
		shieldAmt := int32(380)
		if ctx.Config != nil && ctx.Config.Combat.EnergyAtk > 0 {
			shieldAmt = int32(ctx.Config.Combat.EnergyAtk * 1.5)
		}
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: fgSkillR, CooldownMS: 8000}},
			Shields:   []ShieldEvent{{TargetID: ctx.ActorID, Amount: shieldAmt}},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: fgMelee1}},
			Buffs: []BuffEvent{
				trailBuff,
				{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 1},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: fgBuffRStage + 2},
				{TargetID: ctx.ActorID, TemplateID: fgBuffRDef, Stacks: 1, DurationMS: 3000},
				{TargetID: ctx.ActorID, TemplateID: fgBuffRStage, Stacks: 1},
				{TargetID: ctx.ActorID, TemplateID: fgBuffRAura, Stacks: 1},
			},
		}
	}

	return ActionResult{}
}
