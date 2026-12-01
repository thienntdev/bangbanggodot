package game

import (
	"math"
	"sync"
	"time"
)

const (
	ddTankID uint32 = 10000115

	ddBasicAttack uint32 = 391100
	ddBasicEmp    uint32 = 391111
	ddBuffLedger  uint32 = 391113
	ddBuffEmpSlow uint32 = 391122

	ddSkillE     uint32 = 391201
	ddBulletHook uint32 = 391211
	ddBuffHook   uint32 = 391212
	ddBuffPull   uint32 = 391214

	ddSkillSpace   uint32 = 391301
	ddBuffSpStun   uint32 = 391302
	ddBuffSp3      uint32 = 391303
	ddBuffSp5      uint32 = 391305
	ddBuffSp6      uint32 = 391306
	ddBuffSpSpread uint32 = 391307
	ddBuffSp8      uint32 = 391308
	ddBasicSpread  uint32 = 391311

	ddSkillR     uint32 = 391401
	ddBulletR    uint32 = 391411
	ddBuffR1     uint32 = 391412
	ddBuffRMark  uint32 = 391413
	ddBuffR3     uint32 = 391414
)

func init() {
	RegisterTankBehavior(ddTankID, func() ActorBehavior {
		return &DaredevilBehavior{}
	})
}

// DaredevilBehavior implements Daredevil (10000115) matching daredevil_actions.py.
type DaredevilBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch uint64

	eCharges      int
	eNextChargeAt int64
	spCharges     int
	spNextChargeAt int64
	rCharges      int
	rNextChargeAt int64

	empowered   bool
	empowerExp  int64
	spreadUntil int64
}

func (d *DaredevilBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.eCharges = 2
	d.eNextChargeAt = 0
	d.spCharges = 3
	d.spNextChargeAt = 0
	d.rCharges = 2
	d.rNextChargeAt = 0
	d.empowered = false
	d.empowerExp = 0
	d.spreadUntil = 0
}

func (d *DaredevilBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.eCharges < 2 && d.eNextChargeAt > 0 && nowMs >= d.eNextChargeAt {
		d.eCharges++
		if d.eCharges < 2 {
			d.eNextChargeAt = nowMs + 8000
		} else {
			d.eNextChargeAt = 0
		}
	}
	if d.spCharges < 3 && d.spNextChargeAt > 0 && nowMs >= d.spNextChargeAt {
		d.spCharges++
		if d.spCharges < 3 {
			d.spNextChargeAt = nowMs + 8000
		} else {
			d.spNextChargeAt = 0
		}
	}
	if d.rCharges < 2 && d.rNextChargeAt > 0 && nowMs >= d.rNextChargeAt {
		d.rCharges++
		if d.rCharges < 2 {
			d.rNextChargeAt = nowMs + 6000
		} else {
			d.rNextChargeAt = 0
		}
	}
	if d.empowered && nowMs >= d.empowerExp {
		d.empowered = false
	}
	return ActionResult{}
}

func (d *DaredevilBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case ddBasicEmp:
		return ActionResult{
			HealSelfMissingPct: 0.10,
			Buffs:              []BuffEvent{{TargetID: targetID, TemplateID: ddBuffEmpSlow, Stacks: 1, DurationMS: 500}},
		}
	case ddBulletHook:
		tx, ty := ctx.TargetX, ctx.TargetY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		return ActionResult{
			Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 720, MoveType: 3}},
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: ddBuffHook, Stacks: 1, DurationMS: 1000},
				{TargetID: ctx.ActorID, TemplateID: ddBuffPull, Stacks: 1, DurationMS: 2000},
			},
		}
	case ddBulletR:
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: ddBuffR1, Stacks: 1, DurationMS: 3000},
				{TargetID: targetID, TemplateID: ddBuffRMark, Stacks: 1, DurationMS: 3000},
				{TargetID: targetID, TemplateID: ddBuffR3, Stacks: 1, DurationMS: 3000},
			},
		}
	}
	return ActionResult{}
}

func (d *DaredevilBehavior) castCostLocked(ctx *ActorContext, now int64) ActionResult {
	d.empowered = true
	d.empowerExp = now + 1500
	return ActionResult{
		DamageReducePct: 0.25,
		DamageReduceMS:  1000,
		SlotSwaps:       []SlotSwapEvent{{SlotNo: 0, SkillID: ddBasicEmp}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: ddBasicEmp, Stacks: 1, DurationMS: 1500},
			{TargetID: ctx.ActorID, TemplateID: ddBuffLedger, Stacks: 1, DurationMS: 1000},
		},
	}
}

func (d *DaredevilBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := d.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		emp := d.empowered && now < d.empowerExp
		spread := now < d.spreadUntil
		if emp {
			d.empowered = false
			tx, ty := Aimed(startX, startY, destX, destY, 480, false)
			nextSlot := ddBasicAttack
			if spread {
				nextSlot = ddBasicSpread
			}
			return ActionResult{
				SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextSlot}},
				Buffs:     []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: ddBasicEmp}},
				Fires: []FireEvent{{
					Template:   ddBasicEmp,
					StartX:     startX,
					StartY:     startY,
					DestX:      tx,
					DestY:      ty,
					Speed:      600,
					DamageMult: 1.5,
					School:     "physical",
					Basic:      true,
				}},
			}
		}
		if spread {
			baseAngle := math.Atan2(float64(destY-startY), float64(destX-startX))
			var budget *VolleyBudget
			if ctx.Config != nil && ctx.Config.Combat.Attack > 0 {
				budget = &VolleyBudget{MaxRaw: ctx.Config.Combat.Attack, Used: make(map[uint32]float64)}
			}
			var fires []FireEvent
			for _, deg := range []float64{0, 15, -15} {
				ang := baseAngle + deg*math.Pi/180.0
				fx := startX + int16(math.Round(336*math.Cos(ang)))
				fy := startY + int16(math.Round(336*math.Sin(ang)))
				fires = append(fires, FireEvent{
					Template:   ddBasicSpread,
					StartX:     startX,
					StartY:     startY,
					DestX:      fx,
					DestY:      fy,
					Speed:      600,
					DamageMult: 1.0,
					School:     "physical",
					Basic:      true,
					Lifesteal:  0.25,
					Budget:     budget,
				})
			}
			return ActionResult{Fires: fires}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   ddBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if d.eCharges <= 0 {
			return ActionResult{}
		}
		d.eCharges--
		if d.eNextChargeAt == 0 {
			d.eNextChargeAt = now + 8000
		}
		res := d.castCostLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		res.Skills = []SkillEvent{{Template: ddSkillE, StartX: startX, StartY: startY, DestX: tx, DestY: ty}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: ddSkillE, CooldownMS: 4000}}
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: ddSkillE, Stacks: 1, DurationMS: 250})
		res.Fires = []FireEvent{{
			Template:     ddBulletHook,
			StartX:       startX,
			StartY:       startY,
			DestX:        tx,
			DestY:        ty,
			Speed:        266,
			DamageMult:   1.58,
			School:       "physical",
			ThroughWalls: true,
		}}
		return res

	case 2:
		if d.spCharges <= 0 {
			return ActionResult{}
		}
		d.spCharges--
		if d.spNextChargeAt == 0 {
			d.spNextChargeAt = now + 8000
		}
		res := d.castCostLocked(ctx, now)
		res.Skills = []SkillEvent{{Template: ddSkillSpace, StartX: startX, StartY: startY, DestX: startX, DestY: startY, Ready: 1}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: ddSkillSpace, CooldownMS: 5000}}
		res.Delayed = []DelayedAction{{
			DelayMS: 100,
			Run: func() ActionResult {
				d.mu.Lock()
				if d.epoch != epoch {
					d.mu.Unlock()
					return ActionResult{}
				}
				spNow := time.Now().UnixMilli()
				d.spreadUntil = spNow + 2000
				d.mu.Unlock()
				return ActionResult{
					Skills: []SkillEvent{{Template: ddSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
					Buffs: []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp3, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp5, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp6, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSpSpread, Stacks: 1, DurationMS: 2000},
						{TargetID: ctx.ActorID, TemplateID: ddBuffSp8, Stacks: 1, DurationMS: 2000},
					},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   ddSkillSpace,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      ctx.PosX,
						DestY:      ctx.PosY,
						Radius:     192,
						School:     "physical",
						DamageMult: 2.06,
						OnHitBuffs: []uint32{ddBuffSpStun},
					}},
				}
			},
		}}
		return res

	case 10:
		if d.rCharges <= 0 {
			return ActionResult{}
		}
		d.rCharges--
		if d.rNextChargeAt == 0 {
			d.rNextChargeAt = now + 6000
		}
		res := d.castCostLocked(ctx, now)
		tx, ty := Aimed(startX, startY, destX, destY, 480, false)
		res.Skills = []SkillEvent{{Template: ddSkillR, StartX: startX, StartY: startY, DestX: tx, DestY: ty}}
		res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: ddSkillR, CooldownMS: 3000}}
		res.Fires = []FireEvent{{
			Template:     ddBulletR,
			StartX:       startX,
			StartY:       startY,
			DestX:        tx,
			DestY:        ty,
			Speed:        300,
			DamageMult:   1.87,
			School:       "physical",
			Piercing:     true,
			ThroughWalls: true,
		}}
		return res
	}

	return ActionResult{}
}
