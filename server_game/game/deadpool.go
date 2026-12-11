package game

import (
	"math"
	"sync"
	"time"
)

const (
	dpTankID uint32 = 10000070

	dpBasicAttack uint32 = 344100
	dpSkillE1     uint32 = 344201
	dpSkillE2     uint32 = 344202
	dpSkillSpace  uint32 = 344301
	dpSkillR      uint32 = 344101

	dpBuffRescueWindow uint32 = 344101
	dpBuffRebirthImm   uint32 = 344103
	dpBuffRebirthHide  uint32 = 344104
	dpBuffRebirthFX    uint32 = 344106
	dpObjRebirth       uint32 = 344107
	dpBuffUnstoppable  uint32 = 344108
	dpBuffRebirthSpd   uint32 = 344109
	dpBuffRebirthDR    uint32 = 344110
	dpBuffStackRespawn uint32 = 344111
	dpBuffStackATK     uint32 = 344112
	dpBuffStackDR      uint32 = 344113

	dpBuffESpeed      uint32 = 344204
	dpBuffEHitFX      uint32 = 344205
	dpBuffEPass       uint32 = 344206
	dpBuffEWeaken     uint32 = 344207
	dpBuffEMark       uint32 = 344211
	dpBuffESwap       uint32 = 344212
	dpBuffPushTrack   uint32 = 344303
	dpBuffPushCollide uint32 = 344305
	dpBuffPushWall    uint32 = 344307
)

func init() {
	RegisterTankBehavior(dpTankID, func() ActorBehavior {
		return &DeadpoolBehavior{}
	})
}

// DeadpoolBehavior implements Deadpool (10000070) matching deadpool_actions.py.
type DeadpoolBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	markTargetID      uint32
	markUntilMS       int64
	recastReady       bool
	recastToken       uint64
	rescueWindowUntil int64
	rebirthActive     bool
	rebirthUntilMS    int64
	rebirthStacks     uint8
}

func (d *DeadpoolBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.markTargetID = 0
	d.markUntilMS = 0
	d.recastReady = false
	d.recastToken = 0
	d.rescueWindowUntil = 0
	d.rebirthActive = false
	d.rebirthUntilMS = 0
	d.rebirthStacks = 0
}

func (d *DeadpoolBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if d.rebirthActive && now < d.rebirthUntilMS {
		return ActionResult{}
	}
	isE2 := slotNo == 1 && d.markTargetID != 0 && now < d.markUntilMS
	if ctx.SlotOnCD && !isE2 {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if d.recastReady {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   dpBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E2 recast (344202): blink to marked target (within 600px) after 50ms windup
		if isE2 {
			if targetID != 0 && targetID != d.markTargetID {
				return ActionResult{}
			}
			markTarget := d.markTargetID
			aimX, aimY := destX, destY
			for _, act := range ctx.Actors {
				if act.ID == markTarget {
					if !act.Alive || math.Hypot(float64(act.X-ctx.PosX), float64(act.Y-ctx.PosY)) > 600 {
						return ActionResult{}
					}
					aimX, aimY = act.X, act.Y
					break
				}
			}
			d.markTargetID = 0
			d.markUntilMS = 0
			d.recastReady = true
			d.recastToken++
			tok := d.recastToken
			ep := d.epoch

			landX, landY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, aimX, aimY, ctx.Bounds)
			return ActionResult{
				BypassCooldown: true,
				BypassMPCost:   true,
				Buffs: []BuffEvent{{
					Remove:     true,
					TargetID:   ctx.ActorID,
					InstID:     dpBuffESwap,
				}},
				Skills: []SkillEvent{{
					Template: dpSkillE2,
					TargetID: markTarget,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    aimX,
					DestY:    aimY,
					Ready:    1,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					Run: func() ActionResult {
						d.mu.Lock()
						defer d.mu.Unlock()
						if d.epoch != ep || !d.recastReady || d.recastToken != tok || d.rebirthActive {
							return ActionResult{}
						}
						d.recastReady = false
						return ActionResult{
							Moves: []MoveEvent{{
								TargetID: 0,
								DestX:    landX,
								DestY:    landY,
								Speed:    0,
								MoveType: 5,
							}},
							Skills: []SkillEvent{{
								Template: dpSkillE2,
								TargetID: markTarget,
								StartX:   ctx.PosX,
								StartY:   ctx.PosY,
								DestX:    landX,
								DestY:    landY,
							}},
							SlotSwaps: []SlotSwapEvent{{
								SlotNo:           1,
								SkillID:          dpSkillE1,
								PreserveCooldown: true,
							}},
							AreaHits: []AreaHitEvent{{
								Shape:            "target",
								Template:         dpSkillE2,
								TargetID:         markTarget,
								TargetMissingPct: 0.25,
								School:           "true",
								OnHitBuffs:       []uint32{dpBuffEHitFX, dpBuffEWeaken},
							}},
							Buffs: []BuffEvent{
								{TargetID: ctx.ActorID, TemplateID: dpBuffESpeed, Stacks: 1, DurationMS: 2000},
								{TargetID: ctx.ActorID, TemplateID: dpBuffEPass, Stacks: 1, DurationMS: 2000},
							},
						}
					},
				}},
			}
		}

		// E1 (344201): through-walls projectile
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dpSkillE1,
				CooldownMS: 6000,
			}},
			Fires: []FireEvent{{
				Template:     dpSkillE1,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        1000,
				DamageMult:   1.85,
				School:       "physical",
				ThroughWalls: true,
			}},
		}

	case 2:
		// Space (344301): Red Twin Blades — 3.58x physical + 480px knockback at 720px/s
		rawPushX, rawPushY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		clippedX, clippedY := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, rawPushX, rawPushY, ctx.Bounds)
		hitWall := clippedX != rawPushX || clippedY != rawPushY
		dist := math.Hypot(float64(clippedX-ctx.PosX), float64(clippedY-ctx.PosY))
		pushDurMS := int(math.Round(dist * 1000.0 / 720.0))
		if pushDurMS < 40 {
			pushDurMS = 40
		}
		ep := d.epoch

		hitEv := AreaHitEvent{
			Shape:        "circle",
			Template:     dpSkillSpace,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       168,
			School:       "physical",
			DamageMult:   3.58,
			PushTargets:  true,
			PushDestX:    rawPushX,
			PushDestY:    rawPushY,
			PushSpeed:    720,
			PushMoveType: 1,
			OnHitBuffs:   []uint32{dpBuffPushTrack},
		}
		if targetID == 0 {
			if nid, _, _, ok := ctx.NearestEnemy(ctx.PosX, ctx.PosY, 168); ok {
				targetID = nid
			}
		}
		if targetID != 0 {
			hitEv.TargetID = targetID
		}

		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dpSkillSpace,
				CooldownMS: 15000,
			}},
			Skills: []SkillEvent{{
				Template: dpSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			AreaHits: []AreaHitEvent{hitEv},
		}

		// Secondary collision along push path + wall slam at end
		collideSet := map[uint32]bool{}
		if targetID != 0 {
			collideSet[targetID] = true
		}
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: pushDurMS / 2,
			Run: func() ActionResult {
				d.mu.Lock()
				defer d.mu.Unlock()
				if d.epoch != ep {
					return ActionResult{}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "rect",
						Template:   dpSkillSpace,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      clippedX,
						DestY:      clippedY,
						Radius:     dist,
						HalfWidth:  72,
						School:     "physical",
						DamageMult: 2.32, // In-game text (garage.json 344301): 232% on secondary enemy collision
						HitSet:     collideSet,
						OnHitBuffs: []uint32{dpBuffPushCollide},
					}},
				}
			},
		})
		if hitWall && targetID != 0 {
			res.Delayed = append(res.Delayed, DelayedAction{
				DelayMS: pushDurMS,
				Run: func() ActionResult {
					d.mu.Lock()
					defer d.mu.Unlock()
					if d.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "target",
							Template:   dpSkillSpace,
							TargetID:   targetID,
							School:     "physical",
							DamageMult: 2.5,
							OnHitBuffs: []uint32{dpBuffPushWall},
						}},
					}
				},
			})
		}
		return res

	case 3, 10:
		// R (344101): Healing Factor rescue window (2000ms)
		d.rescueWindowUntil = now + 2000
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dpSkillR,
				CooldownMS: 8000,
			}},
			Skills: []SkillEvent{{
				Template: dpSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: dpBuffRescueWindow,
				Stacks:     1,
				DurationMS: 2000,
			}},
		}
	}

	return ActionResult{}
}

func (d *DeadpoolBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != dpSkillE1 || targetID == 0 {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now().UnixMilli()
	d.markTargetID = targetID
	d.markUntilMS = now + 6000
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: dpBuffEMark, Stacks: 1, DurationMS: 6000},
			{TargetID: ctx.ActorID, TemplateID: dpBuffESwap, Stacks: 1, DurationMS: 6000},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:     1,
			SkillID:    dpSkillE2,
			CooldownMS: 0,
		}},
	}
}

func (d *DeadpoolBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	if ctx != nil && ctx.Killed && !ctx.Rescued {
		wasMark := d.markTargetID != 0
		wasRecast := d.recastReady
		d.epoch++
		d.markTargetID = 0
		d.markUntilMS = 0
		d.recastReady = false
		d.rescueWindowUntil = 0
		d.rebirthActive = false
		d.rebirthStacks = 0
		var res ActionResult
		if wasMark {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: dpBuffESwap})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: dpSkillE1, PreserveCooldown: true})
		}
		if wasRecast {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: dpSkillE2})
		}
		return res
	}
	if !ctx.Rescued || d.rebirthActive {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	d.rescueWindowUntil = 0
	d.rebirthActive = true
	d.rebirthUntilMS = now + 1000
	d.epoch++
	ep := d.epoch

	var stops []SkillStopEvent
	if d.recastReady {
		d.recastReady = false
		stops = append(stops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: dpSkillE2})
	}

	return ActionResult{
		ImmuneMS:   1000,
		CleanseCC:  true,
		SkillStops: stops,
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Speed:    0,
			MoveType: 5,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: dpBuffRescueWindow},
			{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthImm, Stacks: 1, DurationMS: 1000},
			{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthHide, Stacks: 1, DurationMS: 1000},
		},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			Run: func() ActionResult {
				d.mu.Lock()
				defer d.mu.Unlock()
				if d.epoch != ep || !d.rebirthActive {
					return ActionResult{}
				}
				d.rebirthActive = false
				if d.rebirthStacks < 3 {
					d.rebirthStacks++
				}
				st := d.rebirthStacks
				return ActionResult{
					HealSelfMaxPct: 0.50,
					Buffs: []BuffEvent{
						{Remove: true, TargetID: ctx.ActorID, TemplateID: dpBuffRebirthImm},
						{Remove: true, TargetID: ctx.ActorID, TemplateID: dpBuffRebirthHide},
						{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthFX, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: dpBuffUnstoppable, Stacks: 1, DurationMS: 4000},
						{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthSpd, Stacks: 1, DurationMS: 4000},
						{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthDR, Stacks: 1, DurationMS: 4000},
						{TargetID: ctx.ActorID, TemplateID: dpBuffStackRespawn, Stacks: st, DurationMS: 0},
						{TargetID: ctx.ActorID, TemplateID: dpBuffStackATK, Stacks: st, DurationMS: 0},
						{TargetID: ctx.ActorID, TemplateID: dpBuffStackDR, Stacks: st, DurationMS: 0},
					},
					Objects: []ObjectEvent{{
						Template:        dpObjRebirth,
						PosX:            ctx.PosX,
						PosY:            ctx.PosY,
						Camp:            ctx.Camp,
						OwnerID:         ctx.ActorID,
						LifeMS:          1000,
						DestroyOnExpire: true,
					}},
				}
			},
		}},
	}
}

func (d *DeadpoolBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.markTargetID != 0 && nowMs >= d.markUntilMS {
		d.markTargetID = 0
		d.markUntilMS = 0
		return ActionResult{
			Buffs: []BuffEvent{{
				Remove:     true,
				TargetID:   ctx.ActorID,
				InstID:     dpBuffESwap,
			}},
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:           1,
				SkillID:          dpSkillE1,
				PreserveCooldown: true,
			}},
		}
	}
	return ActionResult{}
}
