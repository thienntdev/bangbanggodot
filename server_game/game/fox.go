package game

import (
	"math"
	"sync"
	"time"
)

const (
	fxTankID uint32 = 10000086

	fxBasicAttack uint32 = 360100
	fxPassiveID   uint32 = 360101
	fxSkillE      uint32 = 360401
	fxSkillSpace  uint32 = 360701
	fxSkillR      uint32 = 360201
	fxSkillFire   uint32 = 360601

	fxBuffRSlow  uint32 = 360202
	fxBuffRShred uint32 = 360203
	fxBuffSpMark uint32 = 360302
	fxObjSpStart uint32 = 360303
	fxBuffSpRoot uint32 = 360311
)

func init() {
	RegisterTankBehavior(fxTankID, func() ActorBehavior {
		return &FoxBehavior{}
	})
}

// FoxBehavior implements Cuu Vi Ho (10000086) matching fox_actions.py.
type FoxBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	eCount        int
	eNextChargeMS int64
	spCount       int
	spNextCharge  int64

	fireCount    int
	fireStackEnd int64
	foxfireLeft  int
	foxfireEndMS int64
}

func (f *FoxBehavior) OnSpawn(ctx *ActorContext) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.epoch++
	f.eCount = 3
	f.eNextChargeMS = 0
	f.spCount = 3
	f.spNextCharge = 0
	f.fireCount = 0
	f.fireStackEnd = 0
	f.foxfireLeft = 0
	f.foxfireEndMS = 0
}

func (f *FoxBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	for f.eNextChargeMS > 0 && f.eNextChargeMS <= nowMs {
		if f.eCount < 3 {
			f.eCount++
		}
		if f.eCount < 3 {
			f.eNextChargeMS += 6000
		} else {
			f.eNextChargeMS = 0
		}
	}
	for f.spNextCharge > 0 && f.spNextCharge <= nowMs {
		if f.spCount < 3 {
			f.spCount++
		}
		if f.spCount < 3 {
			f.spNextCharge += 6000
		} else {
			f.spNextCharge = 0
		}
	}
	return ActionResult{}
}

func (f *FoxBehavior) fireVisualBuffs(actorID uint32, activeTemplate uint32) []BuffEvent {
	buffs := make([]BuffEvent, 0, 12)
	for t := uint32(360102); t <= 360112; t++ {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: t})
	}
	if activeTemplate != 0 {
		buffs = append(buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: activeTemplate,
			Stacks:     1,
			DurationMS: 10000,
		})
	}
	return buffs
}

func (f *FoxBehavior) stackFireLocked(ctx *ActorContext, now int64) ActionResult {
	if f.foxfireLeft > 0 && now < f.foxfireEndMS {
		return ActionResult{}
	}
	if f.fireCount > 0 && now > f.fireStackEnd {
		f.fireCount = 0
	}
	f.fireCount++
	f.fireStackEnd = now + 10000
	res := ActionResult{
		Buffs: f.fireVisualBuffs(ctx.ActorID, 360101+uint32(f.fireCount)),
	}
	if f.fireCount >= 5 {
		f.fireCount = 0
		f.foxfireLeft = 5
		f.foxfireEndMS = now + 10000
		epoch := f.epoch
		for i := 1; i <= 5; i++ {
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: 400 * i,
				Run: func() ActionResult {
					f.mu.Lock()
					defer f.mu.Unlock()
					if f.epoch != epoch || f.foxfireLeft <= 0 || time.Now().UnixMilli() >= f.foxfireEndMS {
						f.foxfireLeft = 0
						return ActionResult{}
					}
					f.foxfireLeft--
					var vis uint32
					if f.foxfireLeft > 0 {
						vis = 360113 - uint32(f.foxfireLeft)
					}
					tx, ty := Aimed(ctx.PosX, ctx.PosY, ctx.TargetX, ctx.TargetY, 480, false)
					return ActionResult{
						Fires: []FireEvent{{
							Template:     fxSkillFire,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        tx,
							DestY:        ty,
							Speed:        750,
							DamageMult:   1.0,
							School:       "energy",
							ThroughWalls: true,
							Lifesteal:    0.5,
						}},
						Buffs: f.fireVisualBuffs(ctx.ActorID, vis),
					}
				},
			})
		}
	}
	return res
}

func (f *FoxBehavior) blinkHitArea(ctx *ActorContext, px, py int16) AreaHitEvent {
	return AreaHitEvent{
		Shape:      "circle",
		Template:   fxSkillSpace,
		StartX:     px,
		StartY:     py,
		DestX:      px,
		DestY:      py,
		Radius:     168,
		School:     "energy",
		DamageMult: 1.0,
		OnHitBuffs: []uint32{fxBuffSpMark},
		ConditionalBuffs: []BuffEvent{{
			TemplateID:  fxBuffSpRoot,
			Stacks:      1,
			DurationMS:  1500,
			RequireBuff: fxBuffSpMark,
		}},
		OnAreaHit: func(hitCount int) ActionResult {
			if hitCount <= 0 {
				return ActionResult{}
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			now := time.Now().UnixMilli()
			var merged ActionResult
			for i := 0; i < hitCount; i++ {
				r := f.stackFireLocked(ctx, now)
				merged.Buffs = append(merged.Buffs, r.Buffs...)
				merged.Delayed = append(merged.Delayed, r.Delayed...)
			}
			return merged
		},
	}
}

func (f *FoxBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := f.epoch

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   fxBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      700,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		if f.eCount <= 0 {
			return ActionResult{}
		}
		f.eCount--
		if f.eNextChargeMS == 0 {
			f.eNextChargeMS = now + 6000
		}
		base := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
		fires := make([]FireEvent, 0, 3)
		for _, deg := range []float64{-15, 0, 15} {
			rad := base + deg*math.Pi/180.0
			ex := ctx.PosX + int16(math.Round(600*math.Cos(rad)))
			ey := ctx.PosY + int16(math.Round(600*math.Sin(rad)))
			fires = append(fires, FireEvent{
				Template:     fxSkillE,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ex,
				DestY:        ey,
				Speed:        750,
				DamageMult:   1.65,
				School:       "energy",
				Piercing:     true,
				ThroughWalls: true,
			})
		}
		return ActionResult{
			BypassCooldown: f.eCount > 0,
			Cooldowns:      []CooldownEvent{{SlotNo: 1, SkillID: fxSkillE, CooldownMS: 1500}},
			Fires:          fires,
		}

	case 2:
		if f.spCount <= 0 {
			return ActionResult{}
		}
		f.spCount--
		if f.spNextCharge == 0 {
			f.spNextCharge = now + 6000
		}
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)

		return ActionResult{
			BypassCooldown: f.spCount > 0,
			Cooldowns:      []CooldownEvent{{SlotNo: 2, SkillID: fxSkillSpace, CooldownMS: 1500}},
			Skills: []SkillEvent{{
				Template: fxSkillSpace,
				StartX:   startX,
				StartY:   startY,
				DestX:    lx,
				DestY:    ly,
				Ready:    1,
			}},
			Objects: []ObjectEvent{{
				Template:        fxObjSpStart,
				PosX:            startX,
				PosY:            startY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          800,
			}},
			AreaHits: []AreaHitEvent{f.blinkHitArea(ctx, startX, startY)},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					f.mu.Lock()
					defer f.mu.Unlock()
					if f.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						Skills: []SkillEvent{{
							Template: fxSkillSpace,
							StartX:   startX,
							StartY:   startY,
							DestX:    lx,
							DestY:    ly,
						}},
						Moves: []MoveEvent{{
							TargetID: 0,
							DestX:    lx,
							DestY:    ly,
							Speed:    0,
							MoveType: 5,
						}},
						AreaHits: []AreaHitEvent{f.blinkHitArea(ctx, lx, ly)},
					}
				},
			}},
		}

	case 10:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: fxSkillR, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     fxSkillR,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        600,
				DamageMult:   1.56,
				School:       "energy",
				TargetID:     targetID,
				ThroughWalls: true,
			}},
		}
	}

	return ActionResult{}
}

func (f *FoxBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case fxSkillR:
		res := f.stackFireLocked(ctx, now)
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: fxBuffRSlow, Stacks: 1, DurationMS: 3000},
			BuffEvent{TargetID: targetID, TemplateID: fxBuffRShred, Stacks: 1, DurationMS: 3000},
		)
		return res

	case fxSkillE:
		if f.eNextChargeMS > 0 {
			f.eNextChargeMS -= 300
			if f.eNextChargeMS < now {
				f.eNextChargeMS = now
			}
		}
		return f.stackFireLocked(ctx, now)
	}
	return ActionResult{}
}
