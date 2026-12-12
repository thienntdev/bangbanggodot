package game

import (
	"math"
	"sync"
	"time"
)

// Lạc Long Quân (TankID 10000094) — Python ref: BangBang_Offline/server/laclongquan_actions.py.
// Passive shield 387101 (15% MaxHP) + break burst 192px 2.31x + 15s regen;
// Normal basic 387100 / Water Form 387311 splash 144px 1.5x + 5% missing HP heal + 387313/387314 stacks;
// E1 387201 / E2 387231 20ms dash sweep push + 168px end burst (1.23x / 1.57x + 387210 stun);
// Space1 387301 (8s form) -> Space2 387321/387331 delayed waves (2.16x / 3.68x + 2.16x stun);
// R 387401 nearest visible enemy in 192px (players before NPCs) -> 168px 2.04x + 387405 2s 15% shield.

const (
	llqBasicNormal uint32 = 387100
	llqBasicWater  uint32 = 387311

	llqBasicSpeed      int16 = 560 // XML 387100: iFlyRange 336 / iLifeTime 600ms
	llqWaterBasicSpeed int16 = 960 // XML 387311: iFlyRange 480 / iLifeTime 500ms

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
	llqPropWave1    uint32 = 387322
	llqBuffWaveSlow uint32 = 387327
	llqSkillWaveEnh uint32 = 387331
	llqPropWaveE1   uint32 = 387332
	llqPropWaveE2   uint32 = 387333
	llqBuffWaveESl  uint32 = 387337
	llqBuffWaveLift uint32 = 387339

	llqSkillR      uint32 = 387401
	llqBuffRSlow   uint32 = 387402
	llqBuffRAtkSpd uint32 = 387404
	llqBuffRShield uint32 = 387405
)

var llqFormBuffs = []uint32{387301, 387302, 387303, 387304}

type llqDashState struct {
	actorID uint32
	camp    uint8
	epoch   uint64
	second  bool
	startX  int16
	startY  int16
	endX    int16
	endY    int16
	prevX   int16
	prevY   int16
	dirX    int16
	dirY    int16
	dist    int16
	speed   int16
	startMS int64
	endMS   int64
	walls   []WallRect
	bounds  ArenaBounds
	hits    map[uint32]bool
	actors  []ActorPosSnapshot
}

// LacLongQuanBehavior implements all skills, water form evolutions, two-step dashes,
// and dual independent shields for Lạc Long Quân (10000094).
type LacLongQuanBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	lifeEpoch uint64
	formEpoch uint64
	dashEpoch uint64

	dash *llqDashState

	e2UntilMS   int64
	eGapUntilMS int64

	inForm      bool
	formUsed    bool
	formUntilMS int64

	waterStacks  int
	waterUntilMS int64
	waterVisBuff uint32
}

func init() {
	RegisterTankBehavior(10000094, func() ActorBehavior {
		return &LacLongQuanBehavior{}
	})
}

func llqDashWalls(ctx *ActorContext) []WallRect {
	if ctx != nil && ctx.DashWalls != nil {
		return ctx.DashWalls
	}
	if ctx != nil {
		return ctx.Walls
	}
	return nil
}

func llqLiveDashWalls(live *DelayedContext, fallback []WallRect) []WallRect {
	if live != nil && live.DashWalls != nil {
		return live.DashWalls
	}
	return fallback
}

func llqScaledCD(baseMS uint32, cdrPct float64) uint32 {
	if baseMS == 0 || cdrPct <= 0 {
		return baseMS
	}
	if cdrPct >= 1.0 {
		return 0
	}
	return uint32(math.Round(float64(baseMS) * (1.0 - cdrPct)))
}

func llqInsideBounds(x, y int16, b ArenaBounds) bool {
	if b.Right <= b.Left || b.Bottom <= b.Top {
		return true
	}
	return x >= b.Left && x <= b.Right && y >= b.Top && y <= b.Bottom
}

func llqSlot0CD(ctx *ActorContext) uint32 {
	if ctx != nil && ctx.FireIntervalMS > 0 {
		return ctx.FireIntervalMS
	}
	var fireIV uint32 = 850
	if ctx != nil && ctx.Config != nil && ctx.Config.FireRateMS > 0 {
		fireIV = uint32(ctx.Config.FireRateMS)
	}
	return GetGamePace().ScaleFireRateMS(fireIV)
}

// IsMoveLocked locks player walking while dashing E1/E2 (Python: blocked returns True when self.dash is active).
func (l *LacLongQuanBehavior) IsMoveLocked(nowMS int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.dash != nil && nowMS < l.dash.endMS
}

func (l *LacLongQuanBehavior) resetStateLocked() {
	l.lifeEpoch++
	l.formEpoch++
	l.dashEpoch++
	l.dash = nil
	l.e2UntilMS = 0
	l.eGapUntilMS = 0
	l.inForm = false
	l.formUsed = false
	l.formUntilMS = 0
	l.waterStacks = 0
	l.waterUntilMS = 0
	l.waterVisBuff = 0
}

func (l *LacLongQuanBehavior) OnSpawn(ctx *ActorContext) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.resetStateLocked()
}

func (l *LacLongQuanBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	if ctx == nil || ctx.ActorID == 0 {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: llqBuffShield, InstID: llqBuffShield, Stacks: 1},
		},
		Shields: []ShieldEvent{
			{TargetID: ctx.ActorID, MaxHPPct: 0.15, TemplateID: llqBuffShield, DurationMS: 0},
		},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 0, SkillID: llqBasicNormal, PreserveCooldown: true},
			{SlotNo: 1, SkillID: llqSkillE, PreserveCooldown: true},
			{SlotNo: 2, SkillID: llqSkillSpace, PreserveCooldown: true},
		},
	}
}

func (l *LacLongQuanBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	var res ActionResult
	if ctx.Killed {
		// Python interrupt(now) on death clears E2 window & Water Form, putting Space on scaled 30s CD.
		l.lifeEpoch++
		l.dashEpoch++
		wasDash := l.dash != nil
		var dashStartX, dashStartY int16
		if l.dash != nil {
			dashStartX, dashStartY = l.dash.startX, l.dash.startY
			l.dash = nil
		}
		if wasDash {
			stopX, stopY := ClipTankMotion(llqDashWalls(ctx), dashStartX, dashStartY, ctx.PosX, ctx.PosY, ctx.Bounds)
			res.Moves = append(res.Moves, MoveEvent{TargetID: 0, DestX: stopX, DestY: stopY, Speed: 0, MoveType: 5})
			res.Buffs = append(res.Buffs,
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqSkillE},
				BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffE2Dash},
			)
		}
		if l.e2UntilMS > 0 {
			l.e2UntilMS = 0
			l.eGapUntilMS = 0
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffE2Win})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: llqSkillE, PreserveCooldown: true})
		}
		if l.inForm {
			l.inForm = false
			l.formUsed = false
			l.formUntilMS = 0
			l.formEpoch++
			l.waterStacks = 0
			l.waterUntilMS = 0
			l.waterVisBuff = 0
			for _, bf := range llqFormBuffs {
				res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: bf})
			}
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffWaveEnh})
			scaled30s := llqScaledCD(30000, ctx.CDRPct)
			res.SlotSwaps = append(res.SlotSwaps,
				SlotSwapEvent{SlotNo: 0, SkillID: llqBasicNormal, PreserveCooldown: true},
				SlotSwapEvent{SlotNo: 2, SkillID: llqSkillSpace, CooldownMS: scaled30s},
			)
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:     2,
				SkillID:    llqSkillSpace,
				CooldownMS: 30000,
			})
		}
		return res
	}

	// Passive shield 387101 break (ONLY when 387101 broke and caster survived — R shield 387405 never triggers this).
	if ctx.HasBrokenShield(llqBuffShield) {
		curGen := l.lifeEpoch
		actorID := ctx.ActorID
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: llqBuffShieldICD, InstID: llqBuffShieldICD, Stacks: 1, DurationMS: 15000},
			BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: llqBuffShieldFX, InstID: llqBuffShieldFX, Stacks: 1, DurationMS: 500},
		)
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:                 "circle",
			Template:              llqBuffShield,
			StartX:                ctx.PosX,
			StartY:                ctx.PosY,
			DestX:                 ctx.PosX,
			DestY:                 ctx.PosY,
			Radius:                192,
			ExactCenter:           true,
			BlockedByDynamicWater: true,
			School:                "physical",
			DamageMult:            2.31,
			StructureDmgMult:      1.0, // XML Effect 387106 nBuildingAmend="100"
			OnHitBuffs:            []uint32{llqBuffShieldSlow},
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 15000,
			Run: func() ActionResult {
				l.mu.Lock()
				defer l.mu.Unlock()
				if l.lifeEpoch != curGen {
					return ActionResult{}
				}
				return ActionResult{
					Buffs: []BuffEvent{
						{TargetID: actorID, CasterID: actorID, TemplateID: llqBuffShield, InstID: llqBuffShield, Stacks: 1},
					},
					Shields: []ShieldEvent{
						{TargetID: actorID, MaxHPPct: 0.15, TemplateID: llqBuffShield, DurationMS: 0},
					},
				}
			},
		})
	}
	return res
}

func (l *LacLongQuanBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.e2UntilMS > 0 && nowMs >= l.e2UntilMS {
		l.e2UntilMS = 0
		l.eGapUntilMS = 0
		return ActionResult{
			Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffE2Win}},
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 1, SkillID: llqSkillE, PreserveCooldown: true},
			},
		}
	}
	return ActionResult{}
}

func (l *LacLongQuanBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UnixMilli()
	if l.dash != nil && now < l.dash.endMS {
		// Python blocked('attack', now): dash blocks all skill casts including basic attack.
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if ctx.SlotOnCD || (destX == ctx.PosX && destY == ctx.PosY) || !llqInsideBounds(destX, destY, ctx.Bounds) {
			return ActionResult{}
		}
		fireIV := llqSlot0CD(ctx)
		if l.inForm && now < l.formUntilMS {
			tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
			return ActionResult{
				Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: llqBasicWater, CooldownMS: fireIV, ExactCooldown: true}},
				Fires: []FireEvent{{
					Template:         llqBasicWater,
					StartX:           ctx.PosX,
					StartY:           ctx.PosY,
					DestX:            tx,
					DestY:            ty,
					Speed:            llqWaterBasicSpeed,
					LifeMS:           500,
					DamageMult:       1.5,
					School:           "physical",
					Basic:            true,
					HitRadius:        48, // Python contact_radius=48
					SkipDirectDamage: true,
				}},
			}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: llqBasicNormal, CooldownMS: fireIV, ExactCooldown: true}},
			Fires: []FireEvent{{
				Template:   llqBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      llqBasicSpeed,
				LifeMS:     600,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if (destX == ctx.PosX && destY == ctx.PosY) || !llqInsideBounds(destX, destY, ctx.Bounds) {
			return ActionResult{}
		}
		second := l.e2UntilMS > 0 && now < l.e2UntilMS
		if !second && ctx.SlotOnCD {
			return ActionResult{}
		}
		if second && now < l.eGapUntilMS {
			return ActionResult{}
		}

		dist, speed := int16(192), int16(480)
		skillID := llqSkillE
		dashBuff := llqSkillE
		if second {
			dist, speed = 240, 600
			skillID = llqSkillE2
			dashBuff = llqBuffE2Dash
		}

		aimX, aimY := Aimed(ctx.PosX, ctx.PosY, destX, destY, dist, false)
		walls := llqDashWalls(ctx)
		endX, endY := ClipTankMotion(walls, ctx.PosX, ctx.PosY, aimX, aimY, ctx.Bounds)
		actualDist := math.Hypot(float64(endX-ctx.PosX), float64(endY-ctx.PosY))
		scaledSpeed := float64(GetGamePace().ScaleDashSpeed(speed))
		if scaledSpeed <= 0 {
			scaledSpeed = float64(speed)
		}
		durMS := int64(math.Round(actualDist * 1000.0 / scaledSpeed))
		if durMS < 1 {
			durMS = 1
		}

		l.dashEpoch++
		d := &llqDashState{
			actorID: ctx.ActorID,
			camp:    ctx.Camp,
			epoch:   l.dashEpoch,
			second:  second,
			startX:  ctx.PosX,
			startY:  ctx.PosY,
			endX:    endX,
			endY:    endY,
			prevX:   ctx.PosX,
			prevY:   ctx.PosY,
			dirX:    destX - ctx.PosX,
			dirY:    destY - ctx.PosY,
			dist:    dist,
			speed:   speed,
			startMS: now,
			endMS:   now + durMS,
			walls:   walls,
			bounds:  ctx.Bounds,
			hits:    make(map[uint32]bool),
			actors:  ctx.Actors,
		}
		l.dash = d

		var res ActionResult
		res.BypassCooldown = second
		res.Skills = []SkillEvent{{Template: skillID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: endX, DestY: endY}}
		res.Moves = []MoveEvent{{DestX: endX, DestY: endY, Speed: speed, MoveType: 1}}

		if second {
			l.e2UntilMS = 0
			l.eGapUntilMS = 0
			res.Buffs = []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, InstID: llqBuffE2Win},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: dashBuff, InstID: dashBuff, Stacks: 1, DurationMS: uint32(durMS)},
			}
			res.SlotSwaps = []SlotSwapEvent{
				{SlotNo: 1, SkillID: llqSkillE, PreserveCooldown: true},
			}
		} else {
			l.e2UntilMS = now + 2000
			l.eGapUntilMS = now + 500
			res.Cooldowns = []CooldownEvent{
				{SlotNo: 1, SkillID: llqSkillE, CooldownMS: 8000, ServerOnly: true},
			}
			res.SlotSwaps = []SlotSwapEvent{
				{SlotNo: 1, SkillID: llqSkillE2, CooldownMS: 500},
			}
			res.Buffs = []BuffEvent{
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: llqBuffE2Win, InstID: llqBuffE2Win, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: dashBuff, InstID: dashBuff, Stacks: 1, DurationMS: uint32(durMS)},
			}
		}
		res.Delayed = []DelayedAction{l.newDashStepAction(d, now)}
		return res

	case 2:
		if !l.inForm {
			if ctx.SlotOnCD {
				return ActionResult{}
			}
			l.inForm = true
			l.formUsed = false
			l.formUntilMS = now + 8000
			l.formEpoch++
			ep := l.formEpoch
			actorID := ctx.ActorID

			buffs := make([]BuffEvent, 0, len(llqFormBuffs))
			for _, id := range llqFormBuffs {
				buffs = append(buffs, BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: id, InstID: id, Stacks: 1, DurationMS: 8000})
			}
			totalServerCD := uint32(8000) + llqScaledCD(30000, ctx.CDRPct)

			return ActionResult{
				Skills: []SkillEvent{{Template: llqSkillSpace, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY}},
				Cooldowns: []CooldownEvent{{
					SlotNo:        2,
					SkillID:       llqSkillSpace,
					CooldownMS:    totalServerCD,
					ExactCooldown: true,
					ServerOnly:    true,
				}},
				SlotSwaps: []SlotSwapEvent{
					{SlotNo: 0, SkillID: llqBasicWater, PreserveCooldown: true},
					{SlotNo: 2, SkillID: llqSkillWave, CooldownMS: 0, KeepServerCooldown: true},
				},
				Buffs: buffs,
				Delayed: []DelayedAction{{
					DelayMS: 8000,
					RunEx: func(live *DelayedContext) ActionResult {
						l.mu.Lock()
						defer l.mu.Unlock()
						if !l.inForm || l.formEpoch != ep {
							return ActionResult{}
						}
						l.inForm = false
						l.formUsed = false
						l.formUntilMS = 0
						cdr := ctx.CDRPct
						if live != nil {
							cdr = live.CDRPct
						}
						scaled30s := llqScaledCD(30000, cdr)
						rm := make([]BuffEvent, 0, len(llqFormBuffs)+1)
						for _, id := range llqFormBuffs {
							rm = append(rm, BuffEvent{Remove: true, TargetID: actorID, InstID: id})
						}
						rm = append(rm, BuffEvent{Remove: true, TargetID: actorID, InstID: llqBuffWaveEnh})
						return ActionResult{
							Buffs: rm,
							SlotSwaps: []SlotSwapEvent{
								{SlotNo: 0, SkillID: llqBasicNormal, PreserveCooldown: true},
								{SlotNo: 2, SkillID: llqSkillSpace, CooldownMS: scaled30s},
							},
							Cooldowns: []CooldownEvent{{
								SlotNo:     2,
								SkillID:    llqSkillSpace,
								CooldownMS: 30000,
							}},
						}
					},
				}},
			}
		}

		// Space 2: Roaring Waves (387321 normal / 387331 enhanced >=4 stacks)
		if l.formUsed || now >= l.formUntilMS {
			return ActionResult{}
		}
		if !llqInsideBounds(destX, destY, ctx.Bounds) || math.Hypot(float64(destX-ctx.PosX), float64(destY-ctx.PosY)) > 600 {
			return ActionResult{}
		}

		enhanced := l.waterStacks >= 4 && now < l.waterUntilMS
		waveSkill := llqSkillWave
		mult1 := 2.16
		debuff1 := llqBuffWaveSlow
		if enhanced {
			waveSkill = llqSkillWaveEnh
			mult1 = 3.68
			debuff1 = llqBuffWaveESl
		}
		l.formUsed = true
		actorID := ctx.ActorID

		remCD := uint32(0)
		if l.formUntilMS > now {
			remCD = uint32(l.formUntilMS - now)
		}
		remCD += llqScaledCD(30000, ctx.CDRPct)

		var mainObjID uint32
		objects := []ObjectEvent{{
			ObjectKind:      4,
			Template:        waveSkill,
			PosX:            destX,
			PosY:            destY,
			Camp:            ctx.Camp,
			OwnerID:         actorID,
			DestroyOnExpire: false,
			OnSpawned:       func(id uint32) { mainObjID = id },
		}}
		propSpecs := []struct {
			tpl   uint32
			delay int
		}{{llqPropWave1, 300}}
		if enhanced {
			propSpecs = []struct {
				tpl   uint32
				delay int
			}{{llqPropWaveE1, 300}, {llqPropWaveE2, 1300}}
		}

		delayed := make([]DelayedAction, 0, 5)
		for _, p := range propSpecs {
			var propID uint32
			objects = append(objects, ObjectEvent{
				Template:        p.tpl,
				PosX:            destX,
				PosY:            destY,
				Camp:            ctx.Camp,
				OwnerID:         actorID,
				DestroyOnExpire: true,
				OnSpawned:       func(id uint32) { propID = id },
			})
			delayed = append(delayed, DelayedAction{
				DelayMS:     p.delay,
				RunEvenDead: true,
				Run: func() ActionResult {
					if propID == 0 {
						return ActionResult{}
					}
					return ActionResult{Objects: []ObjectEvent{{Remove: true, ObjectID: propID, DestroyOnExpire: true}}}
				},
			})
		}

		// Main wave visual expires at +1000ms (Python: _queue(now+1000, 'object_expire', obj)) alongside wave 1 impact.
		delayed = append(delayed, DelayedAction{
			DelayMS:     1000,
			RunEvenDead: true,
			Run: func() ActionResult {
				out := ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:                 "circle",
						Template:              waveSkill,
						StartX:                destX,
						StartY:                destY,
						DestX:                 destX,
						DestY:                 destY,
						Radius:                192,
						ExactCenter:           true,
						BlockedByDynamicWater: true,
						School:                "physical",
						DamageMult:            mult1,
						StructureDmgMult:      1.0, // XML Effect 387326/387336 nBuildingAmend="100"
						OnHitBuffs:            []uint32{debuff1},
					}},
				}
				if mainObjID != 0 {
					out.Objects = []ObjectEvent{{Remove: true, ObjectID: mainObjID, DestroyOnExpire: false}}
				}
				return out
			},
		})
		if enhanced {
			delayed = append(delayed, DelayedAction{
				DelayMS:     2000,
				RunEvenDead: true,
				Run: func() ActionResult {
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:                 "circle",
							Template:              waveSkill,
							StartX:                destX,
							StartY:                destY,
							DestX:                 destX,
							DestY:                 destY,
							Radius:                192,
							ExactCenter:           true,
							BlockedByDynamicWater: true,
							School:                "physical",
							DamageMult:            2.16,
							StructureDmgMult:      1.0, // XML Effect 387338 nBuildingAmend="100"
							OnHitBuffs:            []uint32{llqBuffWaveLift},
						}},
					}
				},
			})
		}

		return ActionResult{
			BypassCooldown: true,
			Skills:         []SkillEvent{{Template: waveSkill, StartX: ctx.PosX, StartY: ctx.PosY, DestX: destX, DestY: destY}},
			SlotSwaps:      []SlotSwapEvent{{SlotNo: 2, SkillID: waveSkill, PreserveCooldown: true}},
			Cooldowns:      []CooldownEvent{{SlotNo: 2, SkillID: waveSkill, CooldownMS: remCD, ExactCooldown: true}},
			Buffs: []BuffEvent{
				{Remove: true, TargetID: actorID, InstID: 387304},
				{Remove: true, TargetID: actorID, InstID: llqBuffWaveEnh},
			},
			Objects: objects,
			Delayed: delayed,
		}

	case 3, 10:
		if ctx.SlotOnCD {
			return ActionResult{}
		}
		// Python: requires living visible enemy within 192px (tanks before NPCs); returns empty if none.
		tgtID, aimX, aimY, ok := llqSelectRTarget(ctx, 192)
		if !ok {
			return ActionResult{}
		}
		var rObjID uint32
		return ActionResult{
			Skills:    []SkillEvent{{Template: llqSkillR, TargetID: tgtID, StartX: ctx.PosX, StartY: ctx.PosY, DestX: aimX, DestY: aimY}},
			Cooldowns: []CooldownEvent{{SlotNo: slotNo, SkillID: llqSkillR, CooldownMS: 6000}},
			Objects: []ObjectEvent{{
				Template:        llqSkillR,
				PosX:            aimX,
				PosY:            aimY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				DestroyOnExpire: true,
				OnSpawned:       func(id uint32) { rObjID = id },
			}},
			AreaHits: []AreaHitEvent{{
				Shape:                 "circle",
				Template:              llqSkillR,
				StartX:                aimX,
				StartY:                aimY,
				DestX:                 aimX,
				DestY:                 aimY,
				Radius:                168,
				ExactCenter:           true,
				BlockedByDynamicWater: true,
				School:                "physical",
				DamageMult:            2.04,
				StructureDmgMult:      0.5, // XML Effect 387403 nBuildingAmend="50"
				OnHitBuffs:            []uint32{llqBuffRSlow, llqBuffRAtkSpd},
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: llqBuffRShield, InstID: llqBuffRShield, Stacks: 1, DurationMS: 2000},
			},
			Shields: []ShieldEvent{
				{TargetID: ctx.ActorID, MaxHPPct: 0.15, TemplateID: llqBuffRShield, DurationMS: 2000},
			},
			Delayed: []DelayedAction{{
				DelayMS:     50,
				RunEvenDead: true,
				Run: func() ActionResult {
					if rObjID == 0 {
						return ActionResult{}
					}
					return ActionResult{Objects: []ObjectEvent{{Remove: true, ObjectID: rObjID, DestroyOnExpire: true}}}
				},
			}},
		}
	}

	return ActionResult{}
}

func llqSelectRTarget(ctx *ActorContext, maxRange float64) (uint32, int16, int16, bool) {
	pick := func(list []ActorPosSnapshot) (ActorPosSnapshot, bool) {
		var best ActorPosSnapshot
		bestDist := maxRange
		found := false
		for _, a := range list {
			if !a.Alive || a.ID == ctx.ActorID || (a.Camp != 0 && a.Camp == ctx.Camp) || a.Untargetable {
				continue
			}
			d := math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY))
			if d <= bestDist && (!found || d < bestDist || (d == bestDist && a.ID < best.ID)) {
				best = a
				bestDist = d
				found = true
			}
		}
		return best, found
	}
	if best, ok := pick(ctx.Actors); ok {
		return best.ID, best.X, best.Y, true
	}
	if best, ok := pick(ctx.NPCs); ok {
		return best.ID, best.X, best.Y, true
	}
	return 0, 0, 0, false
}

func (l *LacLongQuanBehavior) newDashStepAction(d *llqDashState, prevTime int64) DelayedAction {
	nextAt := prevTime + 20
	if nextAt > d.endMS {
		nextAt = d.endMS
	}
	delay := int(nextAt - prevTime)
	if delay < 1 {
		delay = 1
	}
	return DelayedAction{
		DelayMS: delay,
		Run: func() ActionResult {
			return l.runDashStep(d, nextAt, nil)
		},
		RunEx: func(live *DelayedContext) ActionResult {
			return l.runDashStep(d, nextAt, live)
		},
	}
}

func (l *LacLongQuanBehavior) runDashStep(d *llqDashState, targetAt int64, live *DelayedContext) ActionResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.dash != d || l.dashEpoch != d.epoch {
		return ActionResult{}
	}

	walls := llqLiveDashWalls(live, d.walls)
	bounds := d.bounds
	if live != nil && live.Bounds.Right > live.Bounds.Left {
		bounds = live.Bounds
	}

	var curX, curY int16
	if live != nil {
		curX, curY = live.PosX, live.PosY
	} else {
		ratio := 1.0
		if d.endMS > d.startMS {
			ratio = float64(targetAt-d.startMS) / float64(d.endMS-d.startMS)
			if ratio > 1.0 {
				ratio = 1.0
			} else if ratio < 0 {
				ratio = 0
			}
		}
		curX = int16(math.Round(float64(d.startX) + float64(d.endX-d.startX)*ratio))
		curY = int16(math.Round(float64(d.startY) + float64(d.endY-d.startY)*ratio))
	}

	dashBuff := llqSkillE
	if d.second {
		dashBuff = llqBuffE2Dash
	}

	if live != nil && live.Controlled {
		stopX, stopY := ClipTankMotion(walls, d.startX, d.startY, curX, curY, bounds)
		l.dash = nil
		l.dashEpoch++
		return ActionResult{
			Moves: []MoveEvent{{TargetID: 0, DestX: stopX, DestY: stopY, Speed: 0, MoveType: 5}},
			Buffs: []BuffEvent{
				{Remove: true, TargetID: d.actorID, InstID: dashBuff},
			},
		}
	}

	actors := d.actors
	if live != nil && live.Actors != nil {
		actors = live.Actors
	}
	var out ActionResult
	for _, enemy := range actors {
		if !enemy.Alive || enemy.Camp == d.camp || enemy.ID == d.actorID || enemy.Untargetable || d.hits[enemy.ID] {
			continue
		}
		if hit, _ := SegmentCircleContact(float64(d.prevX), float64(d.prevY), float64(curX), float64(curY), float64(enemy.X), float64(enemy.Y), 36); !hit {
			continue
		}
		d.hits[enemy.ID] = true
		if enemy.CCImmune {
			continue
		}
		aimDestX, aimDestY := Aimed(enemy.X, enemy.Y, enemy.X+d.dirX, enemy.Y+d.dirY, d.dist, true)
		pushX, pushY := ClipTankMotion(walls, enemy.X, enemy.Y, aimDestX, aimDestY, bounds)
		if pushX != enemy.X || pushY != enemy.Y {
			out.Moves = append(out.Moves, MoveEvent{
				TargetID: enemy.ID,
				DestX:    pushX,
				DestY:    pushY,
				Speed:    d.speed,
				MoveType: 1,
			})
		}
	}
	d.prevX, d.prevY = curX, curY

	stepNow := targetAt
	if realNow := time.Now().UnixMilli(); live != nil && realNow >= d.endMS {
		stepNow = d.endMS
	}
	if stepNow < d.endMS {
		out.Delayed = []DelayedAction{l.newDashStepAction(d, stepNow)}
		return out
	}

	// Dash completed normally -> stop, switch to post-dash slash FX, and deal 168px burst (+ E2 stun).
	stopX, stopY := ClipTankMotion(walls, d.startX, d.startY, curX, curY, bounds)
	l.dash = nil
	l.dashEpoch++

	burstMult := 1.23
	burstBuff := llqBuffE1Burst
	skillTpl := llqSkillE
	var onHitBuffs []uint32
	if d.second {
		burstMult = 1.57
		burstBuff = llqBuffE2Burst
		skillTpl = llqSkillE2
		onHitBuffs = []uint32{llqBuffE2Lift}
	}

	out.Moves = append(out.Moves, MoveEvent{TargetID: 0, DestX: stopX, DestY: stopY, Speed: 0, MoveType: 5})
	out.Buffs = []BuffEvent{
		{Remove: true, TargetID: d.actorID, InstID: dashBuff},
		{TargetID: d.actorID, CasterID: d.actorID, TemplateID: burstBuff, InstID: burstBuff, Stacks: 1, DurationMS: 400},
	}
	out.AreaHits = []AreaHitEvent{{
		Shape:                 "circle",
		Template:              skillTpl,
		StartX:                stopX,
		StartY:                stopY,
		DestX:                 stopX,
		DestY:                 stopY,
		Radius:                168,
		ExactCenter:           true,
		BlockedByDynamicWater: true,
		School:                "physical",
		DamageMult:            burstMult,
		StructureDmgMult:      0.5, // XML Effect 387204/387208 nBuildingAmend="50"
		OnHitBuffs:            onHitBuffs,
	}}
	return out
}

func (l *LacLongQuanBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if ctx == nil || template != llqBasicWater {
		return ActionResult{}
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UnixMilli()
	// Splash 144px around target center ALWAYS runs once water bullet lands, including primary target (NO ExcludeTargetID).
	res := ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:                 "circle",
			Template:              llqBasicWater,
			StartX:                ctx.TargetX,
			StartY:                ctx.TargetY,
			DestX:                 ctx.TargetX,
			DestY:                 ctx.TargetY,
			Radius:                144,
			ExactCenter:           true,
			BlockedByDynamicWater: true,
			School:                "physical",
			DamageMult:            1.5,
			Basic:                 true,
			StructureDmgMult:      0.5, // XML Effect 387311 nBuildingAmend="50"
			OnHitBuffs:            []uint32{llqBuffWaterSp, llqBuffWaterHit},
		}},
	}

	if ctx.AttackerDead || !l.inForm || now >= l.formUntilMS {
		return res
	}

	res.HealSelfMissingPct = 0.05
	count := 1
	if now < l.waterUntilMS && l.waterStacks > 0 {
		count = l.waterStacks + 1
		if count > 5 {
			count = 5
		}
	}
	l.waterStacks = count
	l.waterUntilMS = now + 5000

	visIdx := count
	if visIdx > 4 {
		visIdx = 4
	}
	vis := uint32(387350) + uint32(visIdx)

	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: llqBuffWaterAtk, InstID: llqBuffWaterAtk, Stacks: uint8(count), DurationMS: 5000},
		BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: llqBuffWaterCD, InstID: llqBuffWaterCD, Stacks: uint8(count), DurationMS: 5000},
	)
	if l.waterVisBuff != 0 && l.waterVisBuff != vis {
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: l.waterVisBuff})
	}
	l.waterVisBuff = vis
	res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: vis, InstID: vis, Stacks: 1, DurationMS: 5000})

	if count >= 4 && !l.formUsed && l.formUntilMS > now {
		remFormMS := uint32(l.formUntilMS - now)
		res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: llqBuffWaveEnh, InstID: llqBuffWaveEnh, Stacks: 1, DurationMS: remFormMS})
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: llqSkillWaveEnh, CooldownMS: 0, KeepServerCooldown: true})
	}
	return res
}
