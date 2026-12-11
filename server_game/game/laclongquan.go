package game

import (
	"math"
	"sync"
	"time"
)

const (
	llqTankID uint32 = 10000094

	llqBasicNormal uint32 = 387100
	llqBasicWater  uint32 = 387311

	llqBuffShield     uint32 = 387101
	llqBuffShieldICD  uint32 = 387102
	llqBuffShieldFX   uint32 = 387104
	llqBuffShieldSlow uint32 = 387105

	llqSkillE      uint32 = 387201
	llqBuffE2Win   uint32 = 387202
	llqBuffE1Burst uint32 = 387203
	llqBuffE2Dash  uint32 = 387206
	llqBuffE2Burst uint32 = 387207
	llqBuffE2Lift  uint32 = 387210
	llqSkillE2     uint32 = 387231

	llqSkillSpace   uint32 = 387301
	llqBuffWaterSp  uint32 = 387312
	llqBuffWaterAtk uint32 = 387313
	llqBuffWaterCD  uint32 = 387314
	llqBuffWaterHit uint32 = 387316
	llqBuffWaveEnh  uint32 = 387318
	llqSkillWave    uint32 = 387321
	llqBuffWaveSlow uint32 = 387327
	llqSkillWaveEnh uint32 = 387331
	llqBuffWaveESl  uint32 = 387337
	llqBuffWaveLift uint32 = 387339

	llqSkillR      uint32 = 387401
	llqBuffRSlow   uint32 = 387402
	llqBuffRAtkSpd uint32 = 387404
	llqBuffRShield uint32 = 387405
)

var llqFormBuffs = []uint32{387301, 387302, 387303, 387304}

func init() {
	RegisterTankBehavior(llqTankID, func() ActorBehavior {
		return &LacLongQuanBehavior{shieldActive: true}
	})
}

// LacLongQuanBehavior implements Lac Long Quan (10000094) matching laclongquan_actions.py.
type LacLongQuanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	shieldActive  bool
	shieldHP      int32
	shieldReadyAt int64

	e2UntilMS    int64
	eGapMS       int64
	e1CDUntilMS  int64

	formUntilMS int64
	formUsed    bool
	formStacks  uint8
	stackEndMS  int64
}

func (l *LacLongQuanBehavior) OnSpawn(ctx *ActorContext) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.epoch++
	l.shieldActive = true
	if ctx.Config != nil && ctx.Config.HP > 0 {
		l.shieldHP = int32(math.Round(float64(ctx.Config.HP) * 0.15))
	} else {
		l.shieldHP = 500
	}
	l.shieldReadyAt = 0
	l.e2UntilMS = 0
	l.eGapMS = 0
	l.e1CDUntilMS = 0
	l.formUntilMS = 0
	l.formUsed = false
	l.formStacks = 0
	l.stackEndMS = 0
}

func (l *LacLongQuanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	return ActionResult{
		Shields: []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.15}},
		Buffs:   []BuffEvent{{TargetID: ctx.ActorID, TemplateID: llqBuffShield, InstID: llqBuffShield, Stacks: 1}},
	}
}

func (l *LacLongQuanBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx != nil && ctx.Killed {
		wasE2 := l.e2UntilMS > now
		remE1 := l.e1CDUntilMS - now
		wasForm := l.formUntilMS > now
		l.epoch++
		l.shieldActive = false
		l.e2UntilMS = 0
		l.eGapMS = 0
		l.formUntilMS = 0
		l.formUsed = false
		l.formStacks = 0
		var res ActionResult
		if wasE2 {
			var cd uint32
			if remE1 > 0 {
				cd = uint32(remE1)
			}
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffE2Win})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: llqSkillE, CooldownMS: cd})
		}
		if wasForm {
			for _, bid := range llqFormBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: bid})
			}
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffWaveEnh})
			res.SlotSwaps = append(res.SlotSwaps,
				SlotSwapEvent{SlotNo: 0, SkillID: llqBasicNormal, CooldownMS: 0},
				SlotSwapEvent{SlotNo: 2, SkillID: llqSkillSpace, CooldownMS: 30000},
			)
		}
		return res
	}
	if damage <= 0 {
		return ActionResult{}
	}
	if !l.shieldActive || now < l.shieldReadyAt {
		return ActionResult{}
	}
	l.shieldHP -= damage
	if l.shieldHP > 0 {
		return ActionResult{}
	}
	l.shieldActive = false
	l.shieldHP = 0
	l.shieldReadyAt = now + 15000
	epoch := l.epoch

	return ActionResult{
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: llqBuffShield},
			{TargetID: ctx.ActorID, TemplateID: llqBuffShieldICD, Stacks: 1, DurationMS: 15000},
			{TargetID: ctx.ActorID, TemplateID: llqBuffShieldFX, Stacks: 1, DurationMS: 500},
		},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   llqBuffShield,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     192,
			School:     "physical",
			DamageMult: 2.31,
			OnHitBuffs: []uint32{llqBuffShieldSlow},
		}},
		Delayed: []DelayedAction{{
			DelayMS: 15000,
			Run: func() ActionResult {
				l.mu.Lock()
				defer l.mu.Unlock()
				if l.epoch != epoch {
					return ActionResult{}
				}
				l.shieldActive = true
				if ctx.Config != nil && ctx.Config.HP > 0 {
					l.shieldHP = int32(math.Round(float64(ctx.Config.HP) * 0.15))
				}
				return ActionResult{
					Shields: []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.15}},
					Buffs:   []BuffEvent{{TargetID: ctx.ActorID, TemplateID: llqBuffShield, Stacks: 1}},
				}
			},
		}},
	}
}

func (l *LacLongQuanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := l.epoch
	inForm := l.formUntilMS > now
	if ctx.SlotOnCD && !(slotNo == 1 && now < l.e2UntilMS) && !(slotNo == 2 && inForm) {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if inForm {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
			return ActionResult{
				Fires: []FireEvent{{
					Template:         llqBasicWater,
					StartX:           ctx.PosX,
					StartY:           ctx.PosY,
					DestX:            tx,
					DestY:            ty,
					Speed:            500,
					DamageMult:       1.5,
					School:           "physical",
					Basic:            true,
					StructureDmgMult: 0.5,
				}},
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   llqBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		second := now < l.e2UntilMS
		if second && now < l.eGapMS {
			return ActionResult{}
		}
		distLimit := int16(192)
		speed := int16(480)
		skill := llqSkillE
		dashBuff := llqSkillE
		burstBuff := llqBuffE1Burst
		mult := 1.23
		if second {
			distLimit = 240
			speed = 600
			skill = llqSkillE2
			dashBuff = llqBuffE2Dash
			burstBuff = llqBuffE2Burst
			mult = 1.57
			l.e2UntilMS = 0
		} else {
			l.e2UntilMS = now + 2000
			l.eGapMS = now + 500
			l.e1CDUntilMS = now + 8000
		}

		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, distLimit, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		durMS := int(math.Max(50, math.Round(dist/float64(speed)*1000.0)))

		var buffs []BuffEvent
		var cooldowns []CooldownEvent
		var swaps []SlotSwapEvent
		if second {
			var remCD uint32
			if rem := l.e1CDUntilMS - now; rem > 0 {
				remCD = uint32(rem)
			}
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffE2Win})
			swaps = append(swaps, SlotSwapEvent{SlotNo: 1, SkillID: llqSkillE, CooldownMS: remCD})
		} else {
			cooldowns = append(cooldowns, CooldownEvent{SlotNo: 1, SkillID: llqSkillE, CooldownMS: 8000})
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: llqBuffE2Win, Stacks: 1, DurationMS: 2000})
			swaps = append(swaps, SlotSwapEvent{SlotNo: 1, SkillID: llqSkillE2, CooldownMS: 500})
		}
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: dashBuff, Stacks: 1, DurationMS: uint32(durMS)})

		var onHits []uint32
		if second {
			onHits = []uint32{llqBuffE2Lift}
		}

		delayed := []DelayedAction{{
			DelayMS: durMS,
			Run: func() ActionResult {
				l.mu.Lock()
				defer l.mu.Unlock()
				if l.epoch != epoch {
					return ActionResult{}
				}
				return ActionResult{
					Moves: []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 0, MoveType: 5}},
					Buffs: []BuffEvent{
						{Remove: true, TargetID: ctx.ActorID, TemplateID: dashBuff},
						{TargetID: ctx.ActorID, TemplateID: burstBuff, Stacks: 1, DurationMS: 400},
					},
					AreaHits: []AreaHitEvent{{
						Shape:      "circle",
						Template:   skill,
						StartX:     lx,
						StartY:     ly,
						DestX:      lx,
						DestY:      ly,
						Radius:           168,
						School:           "physical",
						DamageMult:       mult,
						StructureDmgMult: 0.5,
						OnHitBuffs:       onHits,
					}},
				}
			},
		}}
		if !second {
			delayed = append(delayed, DelayedAction{
				DelayMS: 2000,
				Run: func() ActionResult {
					l.mu.Lock()
					defer l.mu.Unlock()
					if l.epoch != epoch || l.e2UntilMS == 0 || time.Now().UnixMilli() < l.e2UntilMS {
						return ActionResult{}
					}
					l.e2UntilMS = 0
					return ActionResult{
						SlotSwaps: []SlotSwapEvent{{SlotNo: 1, SkillID: llqSkillE, PreserveCooldown: true}},
					}
				},
			})
		}

		return ActionResult{
			BypassCooldown: second,
			Skills:         []SkillEvent{{Template: skill, StartX: startX, StartY: startY, DestX: lx, DestY: ly}},
			Cooldowns:      cooldowns,
			Moves:          []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: speed, MoveType: 1}},
			Buffs:          buffs,
			SlotSwaps:      swaps,
			Delayed:        delayed,
		}

	case 2:
		if inForm {
			if l.formUsed {
				return ActionResult{}
			}
			l.formUsed = true
			enhanced := l.formStacks >= 4 && now < l.stackEndMS
			waveSkill := llqSkillWave
			firstMult := 2.16
			firstDebuff := llqBuffWaveSlow
			if enhanced {
				waveSkill = llqSkillWaveEnh
				firstMult = 3.68
				firstDebuff = llqBuffWaveESl
			}
			px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
			delayed := []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   waveSkill,
							StartX:     px,
							StartY:     py,
							DestX:      px,
							DestY:      py,
							Radius:     192,
							School:     "physical",
							DamageMult: firstMult,
							OnHitBuffs: []uint32{firstDebuff},
						}},
					}
				},
			}}
			if enhanced {
				delayed = append(delayed, DelayedAction{
					DelayMS: 2000,
					Run: func() ActionResult {
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:      "circle",
								Template:   waveSkill,
								StartX:     px,
								StartY:     py,
								DestX:      px,
								DestY:      py,
								Radius:     192,
								School:     "physical",
								DamageMult: 2.16,
								OnHitBuffs: []uint32{llqBuffWaveLift},
							}},
						}
					},
				})
			}
			var spaceCD uint32 = 30000
			if rem := l.formUntilMS - now; rem > 0 {
				spaceCD = uint32(rem) + 30000
			}
			return ActionResult{
				BypassCooldown: true,
				Skills:         []SkillEvent{{Template: waveSkill, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py}},
				Objects: []ObjectEvent{{
					Template:        waveSkill,
					PosX:            px,
					PosY:            py,
					Camp:            ctx.Camp,
					OwnerID:         ctx.ActorID,
					DestroyOnExpire: true,
					LifeMS:          1000,
				}},
				Buffs: []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, InstID: 387304},
					{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffWaveEnh},
				},
				SlotSwaps: []SlotSwapEvent{{SlotNo: 2, SkillID: llqSkillSpace, CooldownMS: spaceCD}},
				Delayed:   delayed,
			}
		}

		// Enter Water Form (8000ms)
		l.formUntilMS = now + 8000
		l.formUsed = false
		buffs := make([]BuffEvent, 0, len(llqFormBuffs))
		for _, bid := range llqFormBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 8000})
		}
		return ActionResult{
			Skills:    []SkillEvent{{Template: llqSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: ctx.PosX, DestY: ctx.PosY}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: llqSkillSpace, CooldownMS: 38000}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 0, SkillID: llqBasicWater, CooldownMS: 0},
				{SlotNo: 2, SkillID: llqSkillWave, CooldownMS: 0},
			},
			Delayed: []DelayedAction{{
				DelayMS: 8000,
				Run: func() ActionResult {
					l.mu.Lock()
					defer l.mu.Unlock()
					if l.epoch != epoch || time.Now().UnixMilli() < l.formUntilMS {
						return ActionResult{}
					}
					wasUsed := l.formUsed
					l.formUsed = false
					spSwap := SlotSwapEvent{SlotNo: 2, SkillID: llqSkillSpace, CooldownMS: 30000}
					if wasUsed {
						spSwap = SlotSwapEvent{SlotNo: 2, SkillID: llqSkillSpace, PreserveCooldown: true}
					}
					return ActionResult{
						SlotSwaps: []SlotSwapEvent{
							{SlotNo: 0, SkillID: llqBasicNormal, CooldownMS: 0},
							spSwap,
						},
					}
				},
			}},
		}

	case 3, 10:
		px, py := Aimed(ctx.PosX, ctx.PosY, destX, destY, 192, false)
		if _, nx, ny, ok := ctx.NearestEnemy(ctx.PosX, ctx.PosY, 192); ok {
			px, py = nx, ny
		}
		return ActionResult{
			Skills:    []SkillEvent{{Template: llqSkillR, TargetID: targetID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: px, DestY: py}},
			Cooldowns: []CooldownEvent{{SlotNo: slotNo, SkillID: llqSkillR, CooldownMS: 6000}},
			Objects: []ObjectEvent{{
				Template:        llqSkillR,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				LifeMS:          50,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:            "circle",
				Template:         llqSkillR,
				StartX:           px,
				StartY:           py,
				DestX:            px,
				DestY:            py,
				Radius:           168,
				School:           "physical",
				DamageMult:       2.04,
				StructureDmgMult: 0.5,
				OnHitBuffs:       []uint32{llqBuffRSlow, llqBuffRAtkSpd},
			}},
			Shields: []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.15}},
			Buffs:   []BuffEvent{{TargetID: ctx.ActorID, TemplateID: llqBuffRShield, Stacks: 1, DurationMS: 2000}},
		}
	}

	return ActionResult{}
}

func (l *LacLongQuanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != llqBasicWater {
		return ActionResult{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UnixMilli()
	if now > l.stackEndMS {
		l.formStacks = 0
	}
	if l.formStacks < 5 {
		l.formStacks++
	}
	l.stackEndMS = now + 5000

	buffs := []BuffEvent{
		{TargetID: ctx.ActorID, TemplateID: llqBuffWaterAtk, Stacks: l.formStacks, DurationMS: 5000},
		{TargetID: ctx.ActorID, TemplateID: llqBuffWaterCD, Stacks: l.formStacks, DurationMS: 5000},
	}
	visIdx := l.formStacks
	if visIdx > 4 {
		visIdx = 4
	}
	vis := 387350 + uint32(visIdx)
	for other := uint32(387351); other <= 387354; other++ {
		if other != vis {
			buffs = append(buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: other})
		}
	}
	buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: vis, Stacks: 1, DurationMS: 5000})

	var swaps []SlotSwapEvent
	if l.formStacks >= 4 && !l.formUsed && l.formUntilMS > now {
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: llqBuffWaveEnh, Stacks: 1, DurationMS: uint32(l.formUntilMS - now)})
		swaps = append(swaps, SlotSwapEvent{SlotNo: 2, SkillID: llqSkillWaveEnh, CooldownMS: 0})
	}

	return ActionResult{
		HealSelfMissingPct: 0.05,
		AreaHits: []AreaHitEvent{{
			Shape:            "circle",
			Template:         llqBasicWater,
			StartX:           ctx.TargetX,
			StartY:           ctx.TargetY,
			DestX:            ctx.TargetX,
			DestY:            ctx.TargetY,
			Radius:           144,
			School:           "physical",
			DamageMult:       1.5,
			Basic:            true,
			StructureDmgMult: 0.5,
			ExcludeTargetID:  targetID,
			OnHitBuffs:       []uint32{llqBuffWaterSp, llqBuffWaterHit},
		}},
		Buffs:     buffs,
		SlotSwaps: swaps,
	}
}
