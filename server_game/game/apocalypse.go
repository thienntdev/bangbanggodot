package game

import (
	"math"
	"sync"
	"time"
)

const (
	apTankID uint32 = 10000072

	apBasicAttack  uint32 = 346100
	apPassive1     uint32 = 346101
	apPassive2     uint32 = 346102
	apPassive3     uint32 = 346103
	apBuffHot      uint32 = 346112
	apBuffPassCD   uint32 = 346113
	apBuffReload   uint32 = 346121
	apBuffBurst    uint32 = 346131
	apBuffBurstAS  uint32 = 346132
	apSkillE       uint32 = 346201
	apBuffESlow    uint32 = 346201
	apBuffEHitFX   uint32 = 346203
	apBuffESpeed   uint32 = 346204
	apSkillSpace   uint32 = 346301
	apObjSpaceExpl uint32 = 346302
	apBuffSpaceStn uint32 = 346303
	apSkillR       uint32 = 346401
)

func init() {
	RegisterTankBehavior(apTankID, func() ActorBehavior {
		return &ApocalypseBehavior{}
	})
}

// ApocalypseBehavior implements Apocalypse (10000072) matching apocalypse_actions.py.
type ApocalypseBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch              uint64
	spawnBuffSent      bool
	burstCount         int
	reloadReadyUntilMS int64
	nextReloadMS       int64
	passiveReadyAtMS   int64
	readySkill         uint32
	readyUntilMS       int64
}

func (a *ApocalypseBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().UnixMilli()
	a.epoch++
	a.spawnBuffSent = false
	a.burstCount = 0
	a.reloadReadyUntilMS = 0
	a.nextReloadMS = now + 3000
	a.passiveReadyAtMS = 0
	a.readySkill = 0
	a.readyUntilMS = 0
}

func (a *ApocalypseBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	if a.readyUntilMS > now {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 580, false)
		res := ActionResult{
			Fires: []FireEvent{{
				Template:   apBasicAttack,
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
		burst := false
		if a.burstCount > 0 {
			a.burstCount--
			burst = true
			if a.burstCount == 0 {
				res.Buffs = append(res.Buffs,
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: apBuffBurst},
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: apBuffBurstAS},
				)
			}
		} else if a.reloadReadyUntilMS > now {
			a.reloadReadyUntilMS = 0
			burst = true
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: apBuffReload})
		}
		if burst {
			ep := a.epoch
			dx := destX - ctx.PosX
			dy := destY - ctx.PosY
			for _, d := range []int{100, 200} {
				res.Delayed = append(res.Delayed, DelayedAction{
					DelayMS: d,
					Run: func() ActionResult {
						a.mu.Lock()
						defer a.mu.Unlock()
						if a.epoch != ep || a.readyUntilMS > time.Now().UnixMilli() {
							return ActionResult{}
						}
						fx, fy := Aimed(ctx.PosX, ctx.PosY, ctx.PosX+dx, ctx.PosY+dy, 580, false)
						return ActionResult{
							Fires: []FireEvent{{
								Template:   apBasicAttack,
								StartX:     ctx.PosX,
								StartY:     ctx.PosY,
								DestX:      fx,
								DestY:      fy,
								Speed:      1243,
								DamageMult: 1.5,
								School:     "physical",
								Basic:      true,
							}},
						}
					},
				})
			}
		}
		return res

	case 1, 2, 10:
		cdMap := map[uint8]uint32{1: 6000, 2: 25000, 10: 8000}
		skillMap := map[uint8]uint32{1: apSkillE, 2: apSkillSpace, 10: apSkillR}
		skillID := skillMap[slotNo]
		a.readySkill = skillID
		a.readyUntilMS = now + 100
		ep := a.epoch

		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    skillID,
				CooldownMS: cdMap[slotNo],
			}},
			Skills: []SkillEvent{{
				Template: skillID,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 100,
				Run: func() ActionResult {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.epoch != ep || a.readySkill != skillID {
						return ActionResult{}
					}
					a.readySkill = 0
					a.readyUntilMS = 0
					a.burstCount = 2

					out := ActionResult{
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: apBuffBurst, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, TemplateID: apBuffBurstAS, Stacks: 1, DurationMS: 2000},
						},
					}
					switch slotNo {
					case 1:
						tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
						out.Skills = []SkillEvent{{
							Template: apSkillE,
							TargetID: ctx.ActorID,
							StartX:   ctx.PosX,
							StartY:   ctx.PosY,
							DestX:    tx,
							DestY:    ty,
						}}
						out.AreaHits = []AreaHitEvent{{
							Shape:      "rect",
							Template:   apSkillE,
							StartX:     ctx.PosX,
							StartY:     ctx.PosY,
							DestX:      tx,
							DestY:      ty,
							Radius:     480,
							HalfWidth:  72,
							School:     "physical",
							DamageMult: 1.5,
							OnHitBuffs: []uint32{apBuffEHitFX, apBuffESlow},
						}}
						out.Buffs = append(out.Buffs, BuffEvent{
							TargetID: ctx.ActorID, TemplateID: apBuffESpeed, Stacks: 1, DurationMS: 2000,
						})
					case 2:
						tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 840, false)
						out.Fires = []FireEvent{{
							Template:     apSkillSpace,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        tx,
							DestY:        ty,
							Speed:        1050,
							DamageMult:   2.03,
							School:       "physical",
							ThroughWalls: true,
						}}
					case 10:
						px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 408, true)
						out.AreaHits = []AreaHitEvent{{
							Shape:        "cone",
							Template:     apSkillR,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        destX,
							DestY:        destY,
							Radius:       168,
							AngleDeg:     30,
							School:       "physical",
							DamageMult:   0,
							PushTargets:  true,
							PushDestX:    px,
							PushDestY:    py,
							PushSpeed:    720,
							PushMoveType: 1,
						}}
						power := 252.0
						if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
							power = ctx.Config.Combat.Attack
						}
						budget := &VolleyBudget{MaxRaw: power * 2.5}
						baseAngle := math.Atan2(float64(destY-ctx.PosY), float64(destX-ctx.PosX))
						for _, deg := range []float64{-15, -7.5, 0, 7.5, 15} {
							rad := baseAngle + deg*math.Pi/180.0
							ex := ctx.PosX + int16(math.Round(600*math.Cos(rad)))
							ey := ctx.PosY + int16(math.Round(600*math.Sin(rad)))
							out.Fires = append(out.Fires, FireEvent{
								Template:     apSkillR,
								StartX:       ctx.PosX,
								StartY:       ctx.PosY,
								DestX:        ex,
								DestY:        ey,
								Speed:        857,
								DamageMult:   1.6,
								School:       "physical",
								Basic:        true,
								ThroughWalls: true,
								Budget:       budget,
							})
						}
					}
					return out
				},
			}},
		}
	}
	return ActionResult{}
}

func (a *ApocalypseBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if targetID == 0 {
		return ActionResult{}
	}
	switch template {
	case apSkillSpace:
		dist := math.Hypot(float64(ctx.TargetX-ctx.PosX), float64(ctx.TargetY-ctx.PosY))
		ratio := math.Min(1.0, dist/840.0)
		return ActionResult{
			Objects: []ObjectEvent{{
				Template: apObjSpaceExpl,
				PosX:     ctx.TargetX,
				PosY:     ctx.TargetY,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   2000,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   apSkillSpace,
				StartX:     ctx.TargetX,
				StartY:     ctx.TargetY,
				DestX:      ctx.TargetX,
				DestY:      ctx.TargetY,
				Radius:     120,
				School:     "physical",
				DamageMult: 3.15 * ratio,
				OnHitBuffs: []uint32{apBuffSpaceStn},
			}},
		}
	case apSkillR:
		return ActionResult{
			Buffs: []BuffEvent{{
				TargetID:   targetID,
				TemplateID: apBuffESlow,
				Stacks:     1,
				DurationMS: 2000,
			}},
		}
	}
	return ActionResult{}
}

func (a *ApocalypseBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	if damage <= 0 || now < a.passiveReadyAtMS {
		return ActionResult{}
	}
	a.passiveReadyAtMS = now + 30000
	ep := a.epoch

	var ticks []DelayedAction
	for i := 1; i <= 5; i++ {
		ticks = append(ticks, DelayedAction{
			DelayMS: i * 1000,
			Run: func() ActionResult {
				a.mu.Lock()
				defer a.mu.Unlock()
				if a.epoch != ep {
					return ActionResult{}
				}
				return ActionResult{HealSelfMaxPct: 0.04}
			},
		})
	}
	return ActionResult{
		CleanseCC:      true,
		HealSelfMaxPct: 0.10,
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: apBuffHot, Stacks: 1, DurationMS: 5000},
			{TargetID: ctx.ActorID, TemplateID: apBuffPassCD, Stacks: 1, DurationMS: 30000},
		},
		Delayed: ticks,
	}
}

func (a *ApocalypseBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult
	if !a.spawnBuffSent {
		a.spawnBuffSent = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: apPassive1, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: apPassive2, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: apPassive3, Stacks: 1, DurationMS: 0},
		)
	}
	if a.nextReloadMS > 0 && nowMs >= a.nextReloadMS {
		a.nextReloadMS = nowMs + 3000
		a.reloadReadyUntilMS = nowMs + 3000
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: apBuffReload,
			Stacks:     1,
			DurationMS: 3000,
		})
	}
	return res
}
