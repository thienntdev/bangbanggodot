package game

import (
	"math"
	"sync"
	"time"
)

const (
	krTankID uint32 = 10000095

	krBasicNormal uint32 = 370100
	krBasicBeam   uint32 = 370210
	krBasicEnh    uint32 = 370220

	krSkillE     uint32 = 370201
	krBuffESpeed uint32 = 370202
	krBuffEBeam  uint32 = 370203
	krBuffCombo1 uint32 = 370205
	krBuffCombo2 uint32 = 370206
	krBuffEEnh   uint32 = 370207
	krBuffECrit  uint32 = 370209
	krBuffESlow  uint32 = 370221
	krBuffEVis   uint32 = 370231

	krSkillSpace  uint32 = 370301
	krObjSpWarn   uint32 = 370305
	krBuffSpSil   uint32 = 370306
	krObjSpVisual uint32 = 370307

	krSkillR     uint32 = 370401
	krObjRClone  uint32 = 370402
	krObjRFX     uint32 = 370403
	krSkillRExpl uint32 = 370411
)

var krFieldDebuffs = []uint32{370302, 370303, 370304, 370308}

func init() {
	RegisterTankBehavior(krTankID, func() ActorBehavior {
		return &KurumiBehavior{}
	})
}

// KurumiBehavior implements Kurumi (10000095) matching kurumi_actions.py.
type KurumiBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch      uint64
	beamUntil  int64
	enhUntil   int64
	comboCount int
	comboUntil int64
}

func (k *KurumiBehavior) OnSpawn(ctx *ActorContext) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.epoch++
	k.beamUntil = 0
	k.enhUntil = 0
	k.comboCount = 0
	k.comboUntil = 0
}

func (k *KurumiBehavior) currentBasicLocked(now int64) uint32 {
	if k.enhUntil > now {
		return krBasicEnh
	}
	if k.beamUntil > now {
		return krBasicBeam
	}
	return krBasicNormal
}

func (k *KurumiBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	k.mu.Lock()
	defer k.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := k.epoch

	switch slotNo {
	case 0:
		tpl := k.currentBasicLocked(now)
		if tpl == krBasicNormal {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 550, false)
			return ActionResult{
				Fires: []FireEvent{{
					Template:   krBasicNormal,
					StartX:     ctx.PosX,
					StartY:     ctx.PosY,
					DestX:      tx,
					DestY:      ty,
					Speed:      1050,
					DamageMult: 1.5,
					School:     "physical",
					Basic:      true,
				}},
			}
		}

		isEnh := tpl == krBasicEnh
		k.beamUntil = 0
		k.enhUntil = 0
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		mult := 2.25
		var onHits []uint32
		if isEnh {
			mult = 4.5
			onHits = []uint32{krBuffESlow}
		}

		return ActionResult{
			Skills: []SkillEvent{{Template: tpl, StartX: ctx.PosX, StartY: ctx.PosY, DestX: tx, DestY: ty}},
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEBeam},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEEnh},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffECrit},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEVis},
			},
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: krBasicNormal, CooldownMS: 0}},
			AreaHits: []AreaHitEvent{{
				Shape:      "rect",
				Template:   tpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     600,
				HalfWidth:  48,
				School:     "physical",
				DamageMult: mult,
				Basic:      true,
				ForceCrit:  isEnh,
				OnHitBuffs: onHits,
				OnAreaHit: func(hitCount int) ActionResult {
					if hitCount <= 0 {
						return ActionResult{}
					}
					k.mu.Lock()
					defer k.mu.Unlock()
					var res ActionResult
					res.CooldownPcts = []CooldownPctEvent{{SlotNo: 1, SkillID: krSkillE, Factor: 0.9}}
					if isEnh {
						if ctx.Config != nil && ctx.Config.HP > 0 {
							res.HealSelfMaxPct = (float64(ctx.Config.Combat.Attack) * 2.09) / float64(ctx.Config.HP)
						}
					} else {
						nowHit := time.Now().UnixMilli()
						if nowHit >= k.comboUntil {
							k.comboCount = 0
						}
						if k.comboCount < 2 {
							k.comboCount++
						}
						k.comboUntil = nowHit + 10000
						res.Buffs = []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo1},
							{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo2},
							{TargetID: ctx.ActorID, TemplateID: krBuffCombo1 + uint32(k.comboCount) - 1, Stacks: 1, DurationMS: 10000},
						}
					}
					return res
				},
			}},
		}

	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 300, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		third := k.comboCount >= 2 && now < k.comboUntil

		buffs := []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEBeam},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffEEnh},
			{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffECrit},
			{TargetID: ctx.ActorID, TemplateID: krBuffESpeed, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: krBuffEVis, Stacks: 1, DurationMS: 7000},
		}
		var nextBasic uint32
		if third {
			k.comboCount = 0
			k.comboUntil = 0
			k.enhUntil = now + 3000
			k.beamUntil = 0
			nextBasic = krBasicEnh
			buffs = append(buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo1},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: krBuffCombo2},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: krBuffECrit, Stacks: 1, DurationMS: 3000},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: krBuffEEnh, Stacks: 1, DurationMS: 3000},
			)
		} else {
			k.beamUntil = now + 3000
			k.enhUntil = 0
			nextBasic = krBasicBeam
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: krBuffEBeam, Stacks: 1, DurationMS: 3000})
		}

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: krSkillE, CooldownMS: 6000}},
			Moves:     []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 960, MoveType: 4}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: nextBasic, CooldownMS: 0}},
			Delayed: []DelayedAction{{
				DelayMS: 3000,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != epoch || k.currentBasicLocked(time.Now().UnixMilli()) != krBasicNormal {
						return ActionResult{}
					}
					return ActionResult{
						SlotSwaps: []SlotSwapEvent{{SlotNo: 0, SkillID: krBasicNormal, CooldownMS: 0}},
					}
				},
			}},
		}

	case 2:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		dist := math.Hypot(float64(px-ctx.PosX), float64(py-ctx.PosY))
		flightMS := int(math.Round(dist / 700.0 * 1000.0))

		delayed := []DelayedAction{
			{
				DelayMS: 50,
				Run: func() ActionResult {
					return ActionResult{
						Fires: []FireEvent{{
							Template:     krSkillSpace,
							StartX:       ctx.PosX,
							StartY:       ctx.PosY,
							DestX:        px,
							DestY:        py,
							Speed:        700,
							DamageMult:   0,
							School:       "physical",
							ThroughWalls: true,
						}},
					}
				},
			},
			{
				DelayMS: 50 + flightMS,
				Run: func() ActionResult {
					return ActionResult{
						Objects: []ObjectEvent{
							{Template: krSkillSpace, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 3000},
							{Template: krObjSpVisual, PosX: px, PosY: py, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 3000},
						},
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   krSkillSpace,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     192,
							DamageMult: 0,
							OnHitBuffs: []uint32{krBuffSpSil},
						}},
					}
				},
			},
		}
		for i := 0; i < 20; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 50 + flightMS + 150*i,
				Run: func() ActionResult {
					k.mu.Lock()
					defer k.mu.Unlock()
					if k.epoch != epoch {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   krSkillSpace,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     192,
							DamageMult: 0,
							OnHitBuffs: krFieldDebuffs,
						}},
					}
				},
			})
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: krSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: krSkillSpace, CooldownMS: 30000}},
			Objects: []ObjectEvent{{
				Template:        krObjSpWarn,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          1000,
			}},
			Delayed: delayed,
		}

	case 10:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		lx, ly := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, px, py, ctx.Bounds)

		return ActionResult{
			Skills:    []SkillEvent{{Template: krSkillR, StartX: ctx.PosX, StartY: ctx.PosY, DestX: lx, DestY: ly, Ready: 1}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: krSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{
				{Template: krSkillR, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 1300},
				{Template: krObjRFX, PosX: lx, PosY: ly, Camp: ctx.Camp, OwnerID: ctx.ActorID, DestroyOnExpire: true, LifeMS: 500},
			},
			Delayed: []DelayedAction{
				{
					DelayMS: 500,
					Run: func() ActionResult {
						return ActionResult{
							Objects: []ObjectEvent{{
								Template:        krObjRClone,
								PosX:            lx,
								PosY:            ly,
								Camp:            ctx.Camp,
								OwnerID:         ctx.ActorID,
								DestroyOnExpire: true,
								LifeMS:          8000,
							}},
						}
					},
				},
				{
					DelayMS: 8500,
					Run: func() ActionResult {
						k.mu.Lock()
						defer k.mu.Unlock()
						if k.epoch != epoch {
							return ActionResult{}
						}
						return ActionResult{
							Skills: []SkillEvent{{Template: krSkillRExpl, StartX: lx, StartY: ly, DestX: lx, DestY: ly}},
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   krSkillRExpl,
								StartX:     lx,
								StartY:     ly,
								DestX:      lx,
								DestY:      ly,
								Radius:     144,
								School:     "physical",
								DamageMult: 1.035,
							}},
						}
					},
				},
			},
		}
	}

	return ActionResult{}
}

func (k *KurumiBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != krBasicNormal {
		return ActionResult{}
	}
	return ActionResult{
		CooldownPcts: []CooldownPctEvent{{
			SlotNo:  1,
			SkillID: krSkillE,
			Factor:  0.9,
		}},
	}
}
