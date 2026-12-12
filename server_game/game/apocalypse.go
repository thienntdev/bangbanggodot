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
	burstUntilMS       int64
	reloadReadyUntilMS int64
	nextReloadMS       int64
	passiveReadyAtMS   int64
	readySkill         uint32
	readyUntilMS       int64
	hasSpaceStart      bool
	spaceStartX        int16
	spaceStartY        int16
}

func (a *ApocalypseBehavior) OnSpawn(ctx *ActorContext) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now().UnixMilli()
	a.epoch++
	a.spawnBuffSent = false
	a.burstCount = 0
	a.burstUntilMS = 0
	a.reloadReadyUntilMS = 0
	a.nextReloadMS = now + 3000
	a.passiveReadyAtMS = 0
	a.readySkill = 0
	a.readyUntilMS = 0
	a.hasSpaceStart = false
}

func (a *ApocalypseBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.spawnBuffSent = true
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: apPassive1, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: apPassive2, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: apPassive3, Stacks: 1, DurationMS: 0},
		},
	}
}

func (a *ApocalypseBehavior) IsMoveLocked(nowMS int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.readyUntilMS > nowMS && a.readySkill != 0
}

func (a *ApocalypseBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD || a.readyUntilMS > now {
		return ActionResult{}
	}
	if destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		fireCD := uint32(450)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = uint32(ctx.FireIntervalMS)
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 580, true)
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       apBasicAttack,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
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
		if a.burstCount > 0 && a.burstUntilMS > now {
			a.burstCount--
			burst = true
			if a.burstCount == 0 {
				a.burstUntilMS = 0
				res.Buffs = append(res.Buffs,
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: apBuffBurst},
					BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: apBuffBurstAS},
				)
			}
		} else {
			a.burstCount = 0
			a.burstUntilMS = 0
			if a.reloadReadyUntilMS > now {
				a.reloadReadyUntilMS = 0
				burst = true
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: apBuffReload})
			}
		}
		if burst {
			ep := a.epoch
			dx := destX - ctx.PosX
			dy := destY - ctx.PosY
			for _, d := range []int{100, 200} {
				res.Delayed = append(res.Delayed, DelayedAction{
					DelayMS: d,
					RunEx: func(live *DelayedContext) ActionResult {
						a.mu.Lock()
						defer a.mu.Unlock()
						if a.epoch != ep || a.readyUntilMS > time.Now().UnixMilli() {
							return ActionResult{}
						}
						if live != nil && live.Controlled {
							return ActionResult{}
						}
						sx, sy := ctx.PosX, ctx.PosY
						if live != nil {
							sx, sy = live.PosX, live.PosY
						}
						fx, fy := Aimed(sx, sy, sx+dx, sy+dy, 580, true)
						return ActionResult{
							Fires: []FireEvent{{
								Template:   apBasicAttack,
								StartX:     sx,
								StartY:     sy,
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
			Moves: []MoveEvent{{
				TargetID: ctx.ActorID,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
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
				RunEx: func(live *DelayedContext) ActionResult {
					a.mu.Lock()
					defer a.mu.Unlock()
					if a.epoch != ep || a.readySkill != skillID {
						return ActionResult{}
					}
					a.readySkill = 0
					a.readyUntilMS = 0
					if live != nil && live.Controlled {
						a.epoch++
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: skillID}},
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					a.burstCount = 2
					a.burstUntilMS = time.Now().UnixMilli() + 3000

					out := ActionResult{
						Buffs: []BuffEvent{
							{TargetID: ctx.ActorID, TemplateID: apBuffBurst, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, TemplateID: apBuffBurstAS, Stacks: 1, DurationMS: 2000},
						},
					}
					switch slotNo {
					case 1:
						tx, ty := Aimed(sx, sy, destX, destY, 480, true)
						out.Skills = []SkillEvent{{
							Template: apSkillE,
							TargetID: ctx.ActorID,
							StartX:   sx,
							StartY:   sy,
							DestX:    destX,
							DestY:    destY,
						}}
						out.AreaHits = []AreaHitEvent{{
							Shape:       "rect",
							Template:    apSkillE,
							StartX:      sx,
							StartY:      sy,
							DestX:       tx,
							DestY:       ty,
							Radius:      480,
							HalfWidth:   36,
							ExactCenter: true,
							School:      "physical",
							DamageMult:  1.5,
							OnHitBuffs:  []uint32{apBuffEHitFX},
						}}
						out.Buffs = append(out.Buffs, BuffEvent{
							TargetID: ctx.ActorID, TemplateID: apBuffESpeed, Stacks: 1, DurationMS: 2000,
						})
					case 2:
						tx, ty := Aimed(sx, sy, destX, destY, 840, true)
						a.hasSpaceStart = true
						a.spaceStartX = sx
						a.spaceStartY = sy
						out.Fires = []FireEvent{{
							Template:         apSkillSpace,
							StartX:           sx,
							StartY:           sy,
							DestX:            tx,
							DestY:            ty,
							Speed:            1050,
							DamageMult:       2.03,
							School:           "physical",
							ThroughWalls:     true,
							SkipDirectDamage: true,
						}}
					case 10:
						out.AreaHits = []AreaHitEvent{{
							Shape:        "cone",
							Template:     apSkillR,
							StartX:       sx,
							StartY:       sy,
							DestX:        destX,
							DestY:        destY,
							Radius:       168,
							AngleDeg:     30,
							ExactCenter:  true,
							NoDamage:     true,
							School:       "physical",
							DamageMult:   0,
							PushTargets:  true,
							PushDist:     240,
							PushRadial:   true,
							PushSpeed:    720,
							PushMoveType: 1,
						}}
						power := 252.0
						if ctx.PhysAttack > 0 {
							power = ctx.PhysAttack
						} else if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
							power = ctx.Config.Combat.Attack
						}
						budget := &VolleyBudget{MaxRaw: power * 2.5}
						baseAngle := math.Atan2(float64(destY-sy), float64(destX-sx))
						for _, deg := range []float64{-15, -7.5, 0, 7.5, 15} {
							rad := baseAngle + deg*math.Pi/180.0
							ex := sx + int16(math.Round(600*math.Cos(rad)))
							ey := sy + int16(math.Round(600*math.Sin(rad)))
							out.Fires = append(out.Fires, FireEvent{
								Template:     apSkillR,
								StartX:       sx,
								StartY:       sy,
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
		a.mu.Lock()
		sx, sy := ctx.PosX, ctx.PosY
		if a.hasSpaceStart {
			sx, sy = a.spaceStartX, a.spaceStartY
		}
		a.mu.Unlock()
		hx, hy := ctx.HitX, ctx.HitY
		if hx == 0 && hy == 0 {
			hx, hy = ctx.TargetX, ctx.TargetY
		}
		dist := math.Hypot(float64(hx-sx), float64(hy-sy))
		ratio := math.Min(1.0, dist/840.0)
		return ActionResult{
			Objects: []ObjectEvent{{
				Template: apObjSpaceExpl,
				PosX:     hx,
				PosY:     hy,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   2000,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    apSkillSpace,
				StartX:      hx,
				StartY:      hy,
				DestX:       hx,
				DestY:       hy,
				Radius:      120,
				ExactCenter: true,
				School:      "physical",
				DamageMult:  2.03 + 3.15*ratio,
				OnHitBuffs:  []uint32{apBuffSpaceStn},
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
	var res ActionResult
	if (ctx.Controlled || ctx.Killed) && a.readyUntilMS > now && a.readySkill != 0 {
		sk := a.readySkill
		a.readySkill = 0
		a.readyUntilMS = 0
		a.epoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}
	if ctx.Killed || damage <= 0 || (ctx.HasHPLoss && ctx.HPLoss <= 0) || now < a.passiveReadyAtMS {
		return res
	}
	if ctx.MaxHP > 0 && ctx.HP*2 >= ctx.MaxHP {
		return res
	}
	a.passiveReadyAtMS = now + 30000
	res.CleanseCC = true
	res.HealSelfMaxPct = 0.10
	// Buff 346112 (EffectType 27, CoolTime 1000ms, FixParam 0.04) handles the 5x 4% MaxHP ticks in buff_system.go.
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: apBuffHot, Stacks: 1, DurationMS: 5000},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: apBuffPassCD, Stacks: 1, DurationMS: 30000},
	)
	return res
}

func (a *ApocalypseBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	var res ActionResult
	if ctx.Controlled && a.readyUntilMS > nowMs && a.readySkill != 0 {
		sk := a.readySkill
		a.readySkill = 0
		a.readyUntilMS = 0
		a.epoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}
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
