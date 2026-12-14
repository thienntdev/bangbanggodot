package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000036, func() ActorBehavior {
		return &WukongBehavior{}
	})
}

const (
	wukongBuffPassive     uint32 = 310101
	wukongBuffEmpower     uint32 = 310111
	wukongBuffEmpowerGlow uint32 = 310112
	wukongBuffEDashTag    uint32 = 310211
	wukongBuffVanish      uint32 = 310302
)

// WukongBehavior implements custom combat logic for Tank 10000036 (Wukong).
// Reference: BangBang_Offline/server/wukong_actions.py
type WukongBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	empowered      bool
	empoweredUntil int64
	lockedUntil    int64
	readySkill     uint32
	readyUntil     int64
	dashEUntil     int64
	counterUntil   int64
}

func (w *WukongBehavior) IsMoveLocked(nowMs int64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return nowMs < w.lockedUntil || nowMs < w.readyUntil
}

func (w *WukongBehavior) OnSpawn(ctx *ActorContext) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.epoch++
	w.empowered = false
	w.empoweredUntil = 0
	w.lockedUntil = 0
	w.readySkill = 0
	w.readyUntil = 0
	w.dashEUntil = 0
	w.counterUntil = 0
}

func (w *WukongBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: wukongBuffPassive, InstID: wukongBuffPassive, Stacks: 1},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: 310100, PreserveCooldown: true},
		},
	}
}

func (w *WukongBehavior) empowerLocked(actorID uint32, epoch uint64) ([]BuffEvent, []SlotSwapEvent, []DelayedAction) {
	w.empowered = true
	expireAt := time.Now().UnixMilli() + 3000
	w.empoweredUntil = expireAt
	buffs := []BuffEvent{
		{TargetID: actorID, TemplateID: wukongBuffEmpower, InstID: 9001, Stacks: 1, DurationMS: 3000},
		{TargetID: actorID, TemplateID: wukongBuffEmpowerGlow, InstID: 9002, Stacks: 1, DurationMS: 3000},
	}
	swaps := []SlotSwapEvent{
		{SlotNo: 0, SkillID: 310121, PreserveCooldown: true},
	}
	delayed := []DelayedAction{
		{
			DelayMS: 3000,
			Run: func() ActionResult {
				w.mu.Lock()
				defer w.mu.Unlock()
				if w.epoch != epoch || !w.empowered || time.Now().UnixMilli() < w.empoweredUntil {
					return ActionResult{} // already consumed or refreshed
				}
				b, sw := w.consumeEmpowerLocked(actorID)
				return ActionResult{Buffs: b, SlotSwaps: sw}
			},
		},
	}
	return buffs, swaps, delayed
}

func (w *WukongBehavior) consumeEmpowerLocked(actorID uint32) ([]BuffEvent, []SlotSwapEvent) {
	w.empowered = false
	w.empoweredUntil = 0
	buffs := []BuffEvent{
		{Remove: true, TargetID: actorID, InstID: 9001},
		{Remove: true, TargetID: actorID, InstID: 9002},
	}
	swaps := []SlotSwapEvent{
		{SlotNo: 0, SkillID: 310100, PreserveCooldown: true},
	}
	return buffs, swaps
}

func (w *WukongBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD || now < w.lockedUntil {
		return ActionResult{} // blocked by cooldown or Space vanish / R / empowered windup
	}
	if (slotNo == 0 || slotNo == 1 || slotNo == 2) && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{} // Python: if slot in (0,1,2) and start==dest: return []
	}

	var preBuffs []BuffEvent
	if w.dashEUntil > 0 && now < w.dashEUntil {
		w.dashEUntil = 0
		preBuffs = append(preBuffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: wukongBuffEDashTag})
	}
	epoch := w.epoch

	switch slotNo {
	case 0:
		// Empowered basic attack (310121): windup (ready=1) -> 10ms later sweep hit (ready=0) + clear empower
		if w.empowered && now < w.empoweredUntil {
			startX, startY := ctx.PosX, ctx.PosY
			sweepX, sweepY := ProjectDest(startX, startY, destX, destY, 192)
			buffs, swaps := w.consumeEmpowerLocked(ctx.ActorID)
			buffs = append(preBuffs, buffs...)
			fireCD := BasicFireCooldownMS(ctx)
			w.lockedUntil = now + 10
			w.readySkill = 310121
			w.readyUntil = now + 10
			return ActionResult{
				BypassMPCost: true,
				Moves: []MoveEvent{
					{DestX: startX, DestY: startY, Speed: 0, MoveType: 5},
				},
				Skills: []SkillEvent{
					{
						Template: 310121,
						StartX:   startX,
						StartY:   startY,
						DestX:    sweepX,
						DestY:    sweepY,
						Ready:    1,
					},
				},
				Buffs:     buffs,
				SlotSwaps: swaps,
				Cooldowns: []CooldownEvent{
					{SlotNo: 0, SkillID: 310100, CooldownMS: fireCD, ExactCooldown: true},
				},
				Delayed: []DelayedAction{
					{
						DelayMS: 10,
						Run: func() ActionResult {
							w.mu.Lock()
							valid := w.epoch == epoch && w.readySkill == 310121
							if valid {
								w.readySkill = 0
								w.readyUntil = 0
								w.lockedUntil = 0
							}
							w.mu.Unlock()
							if !valid {
								return ActionResult{}
							}
							return ActionResult{
								Skills: []SkillEvent{
									{
										Template: 310121,
										StartX:   startX,
										StartY:   startY,
										DestX:    sweepX,
										DestY:    sweepY,
										Ready:    0,
									},
								},
								AreaHits: []AreaHitEvent{
									{
										Shape:      "cone",
										Template:   310121,
										StartX:     startX,
										StartY:     startY,
										DestX:      sweepX,
										DestY:      sweepY,
										Radius:     192,
										AngleDeg:   180,
										School:     "physical",
										DamageMult: GetEffectAddVal(310121, 1.0),
										Basic:        true,
										ForceCrit:    true,
										Lifesteal:    0.40,
										NPCLifesteal: true,
										OnHitBuffs:   []uint32{310122, 310123},
									},
								},
							}
						},
					},
				},
			}
		}
		bDestX, bDestY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, true)
		return ActionResult{
			BypassMPCost: true,
			Buffs:        preBuffs,
			Cooldowns: []CooldownEvent{
				{SlotNo: 0, SkillID: 310100, CooldownMS: BasicFireCooldownMS(ctx), ExactCooldown: true},
			},
			Fires: []FireEvent{{
				Template:   310100,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      bDestX,
				DestY:      bDestY,
				Speed:      600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E (310201): Dash forward 384px at speed 960 + 50% dmg reduction (2s) + 1s counter-shield + empower
		intendedX, intendedY := Aimed(ctx.PosX, ctx.PosY, destX, destY, 384, true)
		dashX, dashY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, intendedX, intendedY, ctx.Bounds)
		dist := math.Hypot(float64(dashX-ctx.PosX), float64(dashY-ctx.PosY))
		dashMS := uint32(math.Round(dist * 1000.0 / 960.0))
		if dashMS < 50 {
			dashMS = 50
		}
		w.dashEUntil = now + int64(dashMS)

		buffs, swaps, expDelayed := w.empowerLocked(ctx.ActorID, epoch)
		buffs = append(preBuffs, buffs...)
		buffs = append(buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 310202, InstID: 310202, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 310203, InstID: 310203, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: 310204, InstID: 310204, Stacks: 1, DurationMS: 2000},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: wukongBuffEDashTag, InstID: wukongBuffEDashTag, Stacks: 1, DurationMS: dashMS},
		)
		w.counterUntil = now + 2000
		return ActionResult{
			BypassMPCost: true,
			Skills: []SkillEvent{
				{
					Template: 310201,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    dashX,
					DestY:    dashY,
				},
			},
			Moves: []MoveEvent{
				{DestX: dashX, DestY: dashY, Speed: 960, MoveType: 3},
			},
			Buffs:           buffs,
			SlotSwaps:       swaps,
			Delayed:         expDelayed,
			DamageReducePct: 0.50,
			DamageReduceMS:  2000,
			Cooldowns: []CooldownEvent{
				{SlotNo: 1, SkillID: 310201, CooldownMS: 6000},
			},
		}

	case 2:
		// Space (310301): Blink up to 264px + vanish buff (310302, immune 700ms) + scene objects → 700ms later land & empower
		// Description: "Sát thương gây lên công trình giảm 50%" -> StructureDmgMult: 0.5
		startX, startY := ctx.PosX, ctx.PosY
		intendedX, intendedY := Aimed(startX, startY, destX, destY, 264, false)
		blinkX, blinkY := ClearTankLanding(ctx.Walls, startX, startY, intendedX, intendedY, ctx.Bounds)
		actorID := ctx.ActorID
		camp := ctx.Camp
		w.lockedUntil = now + 700
		return ActionResult{
			BypassMPCost: true,
			ImmuneMS:     700,
			Moves: []MoveEvent{
				{DestX: blinkX, DestY: blinkY, Speed: 0, MoveType: 5},
			},
			Objects: []ObjectEvent{
				{Template: 310302, PosX: startX, PosY: startY, Camp: camp, OwnerID: actorID, LifeMS: 360},
				{Template: 310304, PosX: blinkX, PosY: blinkY, Camp: camp, OwnerID: actorID, LifeMS: 700},
				{Template: 310305, PosX: blinkX, PosY: blinkY, Camp: camp, OwnerID: actorID, LifeMS: 1350},
			},
			Buffs: append(preBuffs,
				BuffEvent{TargetID: actorID, TemplateID: wukongBuffVanish, InstID: 9003, Stacks: 1, DurationMS: 700},
			),
			Cooldowns: []CooldownEvent{
				{SlotNo: 2, SkillID: 310301, CooldownMS: 20000},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 700,
					Run: func() ActionResult {
						w.mu.Lock()
						valid := w.epoch == epoch
						if valid {
							w.lockedUntil = 0
						}
						var buffs []BuffEvent
						var swaps []SlotSwapEvent
						var expDelayed []DelayedAction
						if valid {
							buffs, swaps, expDelayed = w.empowerLocked(actorID, epoch)
						}
						w.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						buffs = append(buffs, BuffEvent{Remove: true, TargetID: actorID, InstID: 9003})
						return ActionResult{
							Skills: []SkillEvent{
								{
									Template: 310301,
									StartX:   blinkX,
									StartY:   blinkY,
									DestX:    blinkX,
									DestY:    blinkY,
									Ready:    0,
								},
							},
							AreaHits: []AreaHitEvent{
								{
									Shape:            "circle",
									Template:         310301,
									StartX:           blinkX,
									StartY:           blinkY,
									DestX:            blinkX,
									DestY:            blinkY,
									Radius:           192,
									School:           "physical",
									DamageMult:       GetEffectAddVal(310311, 4.87),
									StructureDmgMult: 0.5,
									OnHitBuffs:       []uint32{310312},
								},
							},
							Buffs:     buffs,
							SlotSwaps: swaps,
							Delayed:   expDelayed,
						}
					},
				},
			},
		}

	case 3, 10:
		// R (310401): Windup (ready=1, 100ms) -> 100ms later area slam (ready=0) & empower
		startX, startY := ctx.PosX, ctx.PosY
		actorID := ctx.ActorID
		w.lockedUntil = now + 100
		w.readySkill = 310401
		w.readyUntil = now + 100
		return ActionResult{
			BypassMPCost: true,
			Moves: []MoveEvent{
				{DestX: startX, DestY: startY, Speed: 0, MoveType: 5},
			},
			Skills: []SkillEvent{
				{
					Template: 310401,
					StartX:   startX,
					StartY:   startY,
					DestX:    destX,
					DestY:    destY,
					Ready:    1,
				},
			},
			Buffs: preBuffs,
			Cooldowns: []CooldownEvent{
				{SlotNo: 10, SkillID: 310401, CooldownMS: 8000},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 100,
					Run: func() ActionResult {
						w.mu.Lock()
						valid := w.epoch == epoch && w.readySkill == 310401
						var buffs []BuffEvent
						var swaps []SlotSwapEvent
						var expDelayed []DelayedAction
						if valid {
							w.readySkill = 0
							w.readyUntil = 0
							w.lockedUntil = 0
							buffs, swaps, expDelayed = w.empowerLocked(actorID, epoch)
						}
						w.mu.Unlock()
						if !valid {
							return ActionResult{}
						}
						return ActionResult{
							Skills: []SkillEvent{
								{
									Template: 310401,
									StartX:   startX,
									StartY:   startY,
									DestX:    destX,
									DestY:    destY,
									Ready:    0,
								},
							},
							AreaHits: []AreaHitEvent{
								{
									Shape:      "circle",
									Template:   310401,
									StartX:     startX,
									StartY:     startY,
									DestX:      startX,
									DestY:      startY,
									Radius:     216,
									School:     "physical",
									DamageMult: GetEffectAddVal(310401, 1.77),
									OnHitBuffs: []uint32{310402},
								},
							},
							Buffs:     buffs,
							SlotSwaps: swaps,
							Delayed:   expDelayed,
						}
					},
				},
			},
		}

	default:
		return w.DefaultBehavior.OnUseSkill(ctx, slotNo, targetID, destX, destY)
	}
}

func (w *WukongBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	// Interrupt R (310401) or empowered basic (310121) windup if hit by hard CC
	if w.readySkill != 0 && nowMS < w.readyUntil && ctx.Controlled {
		sk := w.readySkill
		w.readySkill = 0
		w.readyUntil = 0
		w.lockedUntil = 0
		w.epoch++
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sk}},
		}
	}
	return ActionResult{}
}

func (w *WukongBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	w.mu.Lock()
	defer w.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.Killed {
		readySk := w.readySkill
		wasEmp := w.empowered
		w.epoch++
		w.empowered = false
		w.empoweredUntil = 0
		w.lockedUntil = 0
		w.readySkill = 0
		w.readyUntil = 0
		w.dashEUntil = 0
		w.counterUntil = 0
		var res ActionResult
		if readySk != 0 {
			res.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: readySk}}
		}
		if wasEmp {
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 9001},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: 9002},
			)
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 0, SkillID: 310100, PreserveCooldown: true})
		}
		return res
	}

	if !isSkill || damage <= 0 || now >= w.counterUntil {
		return ActionResult{}
	}
	w.counterUntil = 0
	return ActionResult{
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, InstID: 310204},
			{TargetID: ctx.ActorID, TemplateID: 310223, InstID: 310223, Stacks: 1, DurationMS: 2000},
		},
		Shields: []ShieldEvent{
			{TargetID: ctx.ActorID, TemplateID: 310223, MaxHPPct: 0.25, DurationMS: 2000},
		},
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 1, SkillID: 310201, Factor: 0.75},
			{SlotNo: 10, SkillID: 310401, Factor: 0.75},
		},
	}
}
