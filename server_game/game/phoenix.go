package game

import (
	"math"
	"sync"
	"time"
)

const (
	phTankID       uint32 = 10000059
	phBasicFlame   uint32 = 334010 // Liet Diem (1.0x energy, 408px, 700ms, no burn)
	phPassiveBuff  uint32 = 334101 // Liet Diem Chuoc Thieu
	phBuffBurn     uint32 = 334111 // Dot 3% target MaxHP/s energy (2000ms, 1 burn clock)
	phBuffBurnAS   uint32 = 334112 // -30% attack speed (2000ms per XML + garage 334041)
	phSkillE1      uint32 = 334021 // Phuong Vu Cuu Thien E1
	phSkillETrail  uint32 = 334022 // Phuong Hoang Liet Diem (trail spawn visual)
	phSkillE2      uint32 = 334023 // Phuong Vu Cuu Thien E2
	phBuffEDashA   uint32 = 334210 // Dash trail aura FX
	phBuffEDash1   uint32 = 334211 // Dash 1 aura
	phBuffEDashW   uint32 = 334212 // Projectile block (projBlockAll)
	phBuffE2Ready  uint32 = 334232 // Unlock E2 for 3000ms
	phObjTrail     uint32 = 334241 // Fire trail SceneItem (3000ms)
	phBuffTrail    uint32 = 334251 // Trail burn debuff marker (1000ms)
	phBuffEDashDR  uint32 = 334252 // -50% non-projectile damage taken during dash
	phBuffEDash2   uint32 = 334261 // Dash 2 aura
	phSkillSpace   uint32 = 334031 // Niet Ban Trong Sinh (2.5s Egg, iUseInStun=1)
	phBuffEggState uint32 = 334301 // Egg state marker (100ms)
	phBuffEggArmor uint32 = 334303 // +250% Phys & Energy Armor (2500ms)
	phBuffEggShld  uint32 = 334304 // Egg shield 50% MaxHP (2600ms)
	phBuffEggStun  uint32 = 334305 // Self stun Egg lock (2500ms)
	phObjEgg       uint32 = 334306 // Egg SceneItem (2500ms)
	phBuffEggAura  uint32 = 334307 // Egg aura trigger (3000ms)
	phBuffEggSlow  uint32 = 334312 // -60% MoveSpeed (550ms)
	phBuffEggWeak  uint32 = 334313 // -50% damage dealt to caster (550ms)
	phBuffEggFail  uint32 = 334321 // Nirvana interrupted marker (500ms)
	phBuffEggCC    uint32 = 334332 // Rebirth stun 2000ms (288px, NoDamage)
	phBuffEggDone  uint32 = 334333 // Rebirth success FX (760ms)
	phSkillR       uint32 = 334041 // Liet Diem Xung Kich (2.14x energy, 192px)
	phBuffRSilence uint32 = 334411 // Silence ValB=30 (1500ms)
	phBuffRSlow    uint32 = 334412 // -35% MoveSpeed (1500ms)

	phBasicRange     int16   = 408
	phBasicSpeed     int16   = 583
	phBasicLifeMS    int64   = 700
	phECooldownMS    uint32  = 6000
	phEDashDist      int16   = 432
	phEDashSpeed     int16   = 600
	phEDashRadius    float64 = 60
	phEDashSweepMS   int     = 40
	phETrailStepMS   int64   = 144
	phETrailMax              = 5
	phETrailRadius   float64 = 72
	phETrailLifeMS           = 3000
	phE2WindowMS     int     = 3000
	phSpaceCDMS      uint32  = 25000
	phEggWaveMS      int     = 500
	phEggWaveMax             = 5
	phEggRadius      float64 = 288
	phRCooldownMS    uint32  = 8000
	phRRadius        float64 = 192
)

var (
	phDashBuffs       = []uint32{phBuffEDashA, phBuffEDash1, phBuffEDashW, phBuffEDashDR, phBuffEDash2}
	phEggAllSelfBuffs = []uint32{phBuffEggState, phBuffEggArmor, phBuffEggShld, phBuffEggStun, phBuffEggAura}
)

var (
	_ MoveLockable    = (*PhoenixBehavior)(nil)
	_ ControlBehavior = (*PhoenixBehavior)(nil)
)

// PhoenixBehavior implements Phượng Hoàng Lửa / Phoenix (10000059) matching phoenix_actions.py + XML + garage.json.
type PhoenixBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	clock func() int64

	spawnBuffSent bool

	dashEpoch          uint64
	dashActive         bool
	dashEndMS          int64
	dashBorrowed       bool
	dashSecond         bool
	dashRecastUnlocked bool

	e2Epoch        uint64
	eSecondUntilMS int64

	trailHitUntil map[uint32]int64

	eggEpoch  uint64
	eggActive bool
	eggX      int16
	eggY      int16
	eggObjID  uint32
}

func init() {
	RegisterTankBehavior(phTankID, func() ActorBehavior {
		return &PhoenixBehavior{}
	})
}

func (p *PhoenixBehavior) now() int64 {
	if p.clock != nil {
		return p.clock()
	}
	return time.Now().UnixMilli()
}

// IsMoveLocked locks player WASD movement during active E dash or Space Egg form.
func (p *PhoenixBehavior) IsMoveLocked(nowMS int64) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.eggActive || (p.dashActive && nowMS < p.dashEndMS)
}

func (p *PhoenixBehavior) OnSpawn(ctx *ActorContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.spawnBuffSent = false
	p.dashEpoch++
	p.dashActive = false
	p.dashEndMS = 0
	p.e2Epoch++
	p.eSecondUntilMS = 0
	p.trailHitUntil = make(map[uint32]int64)
	p.eggEpoch++
	p.eggActive = false
	p.eggObjID = 0
}

func (p *PhoenixBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	p.mu.Lock()
	p.spawnBuffSent = true
	p.mu.Unlock()
	if ctx == nil {
		return ActionResult{}
	}
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          phSkillE1,
			PreserveCooldown: true,
		}},
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: phPassiveBuff,
			InstID:     phPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		}},
	}
}

func (p *PhoenixBehavior) OnBasicAttack(ctx *ActorContext, targetX, targetY int16) ActionResult {
	return p.OnUseSkill(ctx, 0, 0, targetX, targetY)
}

func (p *PhoenixBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	slot := NormalizeCooldownSlot(slotNo)
	now := mNow(p.clock)

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.eggActive {
		return ActionResult{}
	}
	// Block all actions except Space (Egg) during active E flight (phoenix_actions.py:185).
	if p.dashActive && now < p.dashEndMS && slot != 2 {
		return ActionResult{}
	}
	secondE := slot == 1 && p.eSecondUntilMS > now
	if ctx.SlotOnCD && !secondE {
		return ActionResult{}
	}

	switch slot {
	case 0: // Basic attack 334010 (408px, Speed 583, LifeMS 700, no passive burn)
		ax, ay := phAimFallback(ctx.PosX, ctx.PosY, destX, destY, phBasicRange)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, ax, ay, phBasicRange, true)
		fireCD := ctx.FireIntervalMS
		if fireCD == 0 && ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		if fireCD == 0 {
			fireCD = 1000
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       phBasicFlame,
				CooldownMS:    fireCD,
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   phBasicFlame,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      phBasicSpeed,
				LifeMS:     phBasicLifeMS,
				School:     "energy",
				DamageMult: 1.0,
				Basic:      true,
			}},
		}

	case 1: // E: Phuong Vu Cuu Thien (334021 -> 334023)
		second := p.eSecondUntilMS > now
		if second {
			p.eSecondUntilMS = 0
			p.e2Epoch++
		}
		ax, ay := phAimFallback(ctx.PosX, ctx.PosY, destX, destY, phEDashDist)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, ax, ay, phEDashDist, true)
		dashWalls := ctx.DashWalls
		if len(dashWalls) == 0 {
			dashWalls = ctx.Walls
		}
		dx, dy := ClearTankLeapLanding(dashWalls, ctx.DynamicWater, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(dx-ctx.PosX), float64(dy-ctx.PosY))
		nomDur := int64(math.Round(dist * 1000.0 / float64(phEDashSpeed)))
		if nomDur < 40 {
			nomDur = 40
		}
		actualDur := GetGamePace().ScaleDashDuration(nomDur)
		if actualDur < 40 {
			actualDur = 40
		}

		skillID := phSkillE1
		dashAura := phBuffEDash1
		if second {
			skillID = phSkillE2
			dashAura = phBuffEDash2
		}

		p.dashEpoch++
		dEpoch := p.dashEpoch
		p.dashActive = true
		p.dashEndMS = now + actualDur
		p.dashBorrowed = ctx.IsBorrowed
		p.dashSecond = second
		p.dashRecastUnlocked = false

		state := &phDashRunState{
			actorID:      ctx.ActorID,
			camp:         ctx.Camp,
			startMS:      now,
			nomDur:       nomDur,
			actualDur:    actualDur,
			dashEndMS:    p.dashEndMS,
			prevX:        ctx.PosX,
			prevY:        ctx.PosY,
			skillID:      skillID,
			second:       second,
			borrowed:     ctx.IsBorrowed,
			epoch:        dEpoch,
			hitSet:       make(map[uint32]bool),
			nextTrailIdx: 1,
			maxTrails:    int(math.Min(float64(phETrailMax), float64(nomDur/phETrailStepMS))),
		}
		if p.trailHitUntil == nil {
			p.trailHitUntil = make(map[uint32]int64)
		}

		durU32 := uint32(actualDur)
		res := ActionResult{
			BypassMPCost:   true,
			BypassCooldown: second,
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    dx,
				DestY:    dy,
				Speed:    phEDashSpeed,
				MoveType: 3,
			}},
			Skills: []SkillEvent{{
				Template: skillID,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    dx,
				DestY:    dy,
			}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: phBuffEDashA, InstID: phBuffEDashA, Stacks: 1, DurationMS: durU32},
				{TargetID: ctx.ActorID, TemplateID: dashAura, InstID: dashAura, Stacks: 1, DurationMS: durU32},
				{TargetID: ctx.ActorID, TemplateID: phBuffEDashW, InstID: phBuffEDashW, Stacks: 1, DurationMS: durU32},
				{TargetID: ctx.ActorID, TemplateID: phBuffEDashDR, InstID: phBuffEDashDR, Stacks: 1, DurationMS: durU32},
			},
			Delayed: []DelayedAction{p.nextDashStepActionLocked(state, int(minInt64(int64(phEDashSweepMS), actualDur)))},
		}
		if second {
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:           1,
				SkillID:          phSkillE1,
				PreserveCooldown: true,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				Remove:     true,
				TargetID:   ctx.ActorID,
				TemplateID: phBuffE2Ready,
				InstID:     phBuffE2Ready,
			})
		} else {
			res.Cooldowns = append(res.Cooldowns, CooldownEvent{
				SlotNo:     1,
				SkillID:    phSkillE1,
				CooldownMS: phECooldownMS,
			})
		}
		return res

	case 2: // Space: Niet Ban Trong Sinh (334031, iUseInStun=1)
		var res ActionResult
		if p.dashActive {
			endRes := p.endDashLocked(ctx.ActorID, ctx.PosX, ctx.PosY)
			res.Moves = append(res.Moves, endRes.Moves...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}

		targetHP := ctx.HP
		if ctx.MaxHP > 0 {
			costHP := int32(math.Round(float64(ctx.MaxHP) * 0.5))
			targetHP = ctx.HP - costHP
			if targetHP < 1 {
				targetHP = 1
			}
		} else if targetHP < 1 {
			targetHP = 1
		}

		p.eggEpoch++
		eEpoch := p.eggEpoch
		p.eggActive = true
		p.eggX = ctx.PosX
		p.eggY = ctx.PosY
		p.eggObjID = 0

		res.BypassMPCost = true
		res.SetSelfHP = targetHP
		res.Cooldowns = []CooldownEvent{{
			SlotNo:     2,
			SkillID:    phSkillSpace,
			CooldownMS: phSpaceCDMS,
		}}
		res.Shields = []ShieldEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: phBuffEggShld,
			MaxHPPct:   0.50,
			DurationMS: 2600,
		}}
		res.Objects = []ObjectEvent{{
			Template:        phObjEgg,
			PosX:            ctx.PosX,
			PosY:            ctx.PosY,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          2500,
			DestroyOnExpire: true,
			OnSpawned: func(id uint32) {
				p.mu.Lock()
				if p.eggEpoch == eEpoch && p.eggActive {
					p.eggObjID = id
				}
				p.mu.Unlock()
			},
		}}
		res.Skills = []SkillEvent{{
			Template: phSkillSpace,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}}
		for _, bid := range phEggAllSelfBuffs {
			dur := uint32(2500)
			switch bid {
			case phBuffEggState:
				dur = 100
			case phBuffEggShld:
				dur = 2600
			case phBuffEggAura:
				dur = 3000
			}
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID:   ctx.ActorID,
				TemplateID: bid,
				InstID:     bid,
				Stacks:     1,
				DurationMS: dur,
			})
		}
		res.Delayed = []DelayedAction{p.nextEggWaveActionLocked(ctx.ActorID, ctx.PosX, ctx.PosY, eEpoch, 1)}
		return res

	case 10: // R: Liet Diem Xung Kich (334041)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    phSkillR,
				CooldownMS: phRCooldownMS,
			}},
			Skills: []SkillEvent{{
				Template: phSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:            "circle",
				Template:         phSkillR,
				StartX:           ctx.PosX,
				StartY:           ctx.PosY,
				DestX:            ctx.PosX,
				DestY:            ctx.PosY,
				Radius:           phRRadius,
				ExactCenter:      true,
				School:           "energy",
				DamageMult:       2.14,
				StructureDmgMult: 0.60,
				OnHitBuffs:       []uint32{phBuffRSilence, phBuffRSlow, phBuffBurn, phBuffBurnAS},
			}},
		}
	}

	return ActionResult{}
}

// OnTick syncs passive spawn fallback and expires E2 recast window if DelayedAction wasn't invoked.
func (p *PhoenixBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if !p.spawnBuffSent {
		p.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: phPassiveBuff,
			InstID:     phPassiveBuff,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	if p.eSecondUntilMS != 0 && nowMs >= p.eSecondUntilMS {
		p.eSecondUntilMS = 0
		p.e2Epoch++
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           1,
			SkillID:          phSkillE1,
			PreserveCooldown: true,
		})
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   ctx.ActorID,
			TemplateID: phBuffE2Ready,
			InstID:     phBuffE2Ready,
		})
	}
	for k, until := range p.trailHitUntil {
		if nowMs >= until {
			delete(p.trailHitUntil, k)
		}
	}
	return res
}

// OnControl interrupts active E dash on hard CC/displacement (Egg form is unaffected by external CC).
func (p *PhoenixBehavior) OnControl(ctx *ActorContext, _ uint32, buffTemplate uint32) ActionResult {
	if ctx == nil || !phDashInterruptBuff(buffTemplate) {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.dashActive {
		return ActionResult{}
	}
	closeBorrowed := p.dashBorrowed && !p.dashSecond && !p.dashRecastUnlocked
	res := p.endDashLocked(ctx.ActorID, ctx.PosX, ctx.PosY)
	if closeBorrowed {
		res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
			SlotNo:           1,
			SkillID:          phSkillE1,
			PreserveCooldown: true,
		})
	}
	return res
}

// OnTakeDamage handles Phoenix death cleanup and early Egg cancellation on shield 334304 break.
func (p *PhoenixBehavior) OnTakeDamage(ctx *ActorContext, _ uint32, _ int32, _ bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	var res ActionResult
	if ctx.Killed {
		if p.dashActive {
			endRes := p.endDashLocked(ctx.ActorID, ctx.PosX, ctx.PosY)
			res.Moves = append(res.Moves, endRes.Moves...)
			res.Buffs = append(res.Buffs, endRes.Buffs...)
		}
		if p.eSecondUntilMS > 0 {
			p.eSecondUntilMS = 0
			p.e2Epoch++
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
				SlotNo:           1,
				SkillID:          phSkillE1,
				PreserveCooldown: true,
			})
			res.Buffs = append(res.Buffs, BuffEvent{
				Remove:     true,
				TargetID:   ctx.ActorID,
				TemplateID: phBuffE2Ready,
				InstID:     phBuffE2Ready,
			})
		}
		if p.eggActive {
			eggEnd := p.cancelEggLocked(ctx.ActorID, false)
			res.Buffs = append(res.Buffs, eggEnd.Buffs...)
			res.Objects = append(res.Objects, eggEnd.Objects...)
		}
		return res
	}
	if p.eggActive && ctx.HasBrokenShield(phBuffEggShld) {
		return p.cancelEggLocked(ctx.ActorID, true)
	}
	return res
}

type phDashRunState struct {
	actorID        uint32
	camp           uint8
	startMS        int64
	nomDur         int64
	actualDur      int64
	dashEndMS      int64
	prevX          int16
	prevY          int16
	skillID        uint32
	second         bool
	borrowed       bool
	recastUnlocked bool
	epoch          uint64
	hitSet         map[uint32]bool
	nextTrailIdx   int
	maxTrails      int
}

func (p *PhoenixBehavior) nextDashStepActionLocked(st *phDashRunState, delayMS int) DelayedAction {
	if delayMS < 1 {
		delayMS = 1
	}
	return DelayedAction{
		DelayMS: delayMS,
		RunEx: func(live *DelayedContext) ActionResult {
			if live == nil {
				return ActionResult{}
			}
			tickNow := p.now()
			p.mu.Lock()
			if !p.dashActive || st.epoch != p.dashEpoch {
				p.mu.Unlock()
				return ActionResult{}
			}
			if live.Stunned || live.SelfExiled {
				closeBorrowed := st.borrowed && !st.second && !st.recastUnlocked
				res := p.endDashLocked(st.actorID, live.PosX, live.PosY)
				if closeBorrowed {
					res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
						SlotNo:           1,
						SkillID:          phSkillE1,
						PreserveCooldown: true,
					})
				}
				p.mu.Unlock()
				return res
			}

			isFinalTick := tickNow >= st.dashEndMS
			curX, curY := live.PosX, live.PosY
			prevX, prevY := st.prevX, st.prevY
			st.prevX, st.prevY = curX, curY

			var res ActionResult
			onDashHit := func(hitCount int) ActionResult {
				if st.second || hitCount <= 0 {
					return ActionResult{}
				}
				hitNow := p.now()
				p.mu.Lock()
				if st.recastUnlocked {
					p.mu.Unlock()
					return ActionResult{}
				}
				st.recastUnlocked = true
				p.dashRecastUnlocked = true
				p.eSecondUntilMS = hitNow + int64(phE2WindowMS)
				p.e2Epoch++
				e2Ep := p.e2Epoch
				p.mu.Unlock()

				return ActionResult{
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:             1,
						SkillID:            phSkillE2,
						KeepServerCooldown: true,
					}},
					Buffs: []BuffEvent{{
						TargetID:   st.actorID,
						TemplateID: phBuffE2Ready,
						InstID:     phBuffE2Ready,
						Stacks:     1,
						DurationMS: uint32(phE2WindowMS),
					}},
					Delayed: []DelayedAction{{
						DelayMS: phE2WindowMS,
						RunEx: func(_ *DelayedContext) ActionResult {
							p.mu.Lock()
							defer p.mu.Unlock()
							if p.eSecondUntilMS == 0 || e2Ep != p.e2Epoch {
								return ActionResult{}
							}
							p.eSecondUntilMS = 0
							return ActionResult{
								SlotSwaps: []SlotSwapEvent{{
									SlotNo:           1,
									SkillID:          phSkillE1,
									PreserveCooldown: true,
								}},
								Buffs: []BuffEvent{{
									Remove:     true,
									TargetID:   st.actorID,
									TemplateID: phBuffE2Ready,
									InstID:     phBuffE2Ready,
								}},
							}
						},
					}},
				}
			}

			stepDist := math.Hypot(float64(curX-prevX), float64(curY-prevY))
			if stepDist > 1 {
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:                  "rect",
					Template:               st.skillID,
					StartX:                 prevX,
					StartY:                 prevY,
					DestX:                  curX,
					DestY:                  curY,
					Radius:                 stepDist,
					HalfWidth:              phEDashRadius,
					ExactCenter:            true,
					CountNPCHitsInCallback: true,
					School:                 "energy",
					DamageMult:             1.38,
					HitSet:                 st.hitSet,
					OnHitBuffs:             []uint32{phBuffBurn, phBuffBurnAS},
					OnAreaHit:              onDashHit,
				})
			}
			onCircleHit := onDashHit
			if isFinalTick && st.borrowed && !st.second {
				onCircleHit = func(hitCount int) ActionResult {
					hitRes := onDashHit(hitCount)
					p.mu.Lock()
					missedBorrow := !st.recastUnlocked && !p.dashActive
					p.mu.Unlock()
					if missedBorrow {
						hitRes.SlotSwaps = append(hitRes.SlotSwaps, SlotSwapEvent{
							SlotNo:           1,
							SkillID:          phSkillE1,
							PreserveCooldown: true,
						})
					}
					return hitRes
				}
			}
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:                  "circle",
				Template:               st.skillID,
				StartX:                 curX,
				StartY:                 curY,
				DestX:                  curX,
				DestY:                  curY,
				Radius:                 phEDashRadius,
				ExactCenter:            true,
				CountNPCHitsInCallback: true,
				School:                 "energy",
				DamageMult:             1.38,
				HitSet:                 st.hitSet,
				OnHitBuffs:             []uint32{phBuffBurn, phBuffBurnAS},
				OnAreaHit:              onCircleHit,
			})

			elapsed := tickNow - st.startMS
			for st.nextTrailIdx <= st.maxTrails && elapsed*st.nomDur >= int64(st.nextTrailIdx)*phETrailStepMS*st.actualDur {
				st.nextTrailIdx++
				res.Objects = append(res.Objects, ObjectEvent{
					Template:        phObjTrail,
					PosX:            curX,
					PosY:            curY,
					Camp:            st.camp,
					OwnerID:         st.actorID,
					LifeMS:          phETrailLifeMS,
					DestroyOnExpire: true,
				})
				res.Skills = append(res.Skills, SkillEvent{
					Template: phSkillETrail,
					TargetID: st.actorID,
					StartX:   curX,
					StartY:   curY,
					DestX:    curX,
					DestY:    curY,
				})
				res.Delayed = append(res.Delayed, p.nextTrailBurnActionLocked(st.actorID, curX, curY, 1))
			}

			if tickNow >= st.dashEndMS {
				endRes := p.endDashLocked(st.actorID, curX, curY)
				res.Moves = append(res.Moves, endRes.Moves...)
				res.Buffs = append(res.Buffs, endRes.Buffs...)
			} else {
				rem := int(minInt64(int64(phEDashSweepMS), st.dashEndMS-tickNow))
				res.Delayed = append(res.Delayed, p.nextDashStepActionLocked(st, rem))
			}
			p.mu.Unlock()
			return res
		},
	}
}

func (p *PhoenixBehavior) nextTrailBurnActionLocked(actorID uint32, tx, ty int16, tickIdx int) DelayedAction {
	return DelayedAction{
		DelayMS: 1000,
		RunEx: func(_ *DelayedContext) ActionResult {
			now := p.now()
			p.mu.Lock()
			exclude := make(map[uint32]bool)
			for tid, until := range p.trailHitUntil {
				if until > now {
					exclude[tid] = true
				}
			}
			p.mu.Unlock()

			recordTrailHits := func(ids []uint32) ActionResult {
				hitNow := p.now()
				p.mu.Lock()
				if p.trailHitUntil == nil {
					p.trailHitUntil = make(map[uint32]int64)
				}
				for _, tid := range ids {
					p.trailHitUntil[tid] = hitNow + 950
				}
				p.mu.Unlock()
				return ActionResult{}
			}
			res := ActionResult{
				AreaHits: []AreaHitEvent{{
					Shape:             "circle",
					Template:          phObjTrail,
					StartX:            tx,
					StartY:            ty,
					DestX:             tx,
					DestY:             ty,
					Radius:            phETrailRadius,
					ExactCenter:       true,
					Periodic:          true,
					School:            "energy",
					DamageMult:        0.91,
					HitSet:            exclude,
					OnHitBuffs:        []uint32{phBuffTrail, phBuffBurn, phBuffBurnAS},
					OnAreaHitTargets:  recordTrailHits,
					OnAreaHitMonsters: recordTrailHits,
				}},
			}
			if tickIdx < 3 {
				res.Delayed = []DelayedAction{p.nextTrailBurnActionLocked(actorID, tx, ty, tickIdx+1)}
			}
			return res
		},
	}
}

func (p *PhoenixBehavior) nextEggWaveActionLocked(actorID uint32, eggX, eggY int16, eEpoch uint64, waveIdx int) DelayedAction {
	return DelayedAction{
		DelayMS: phEggWaveMS,
		RunEx: func(live *DelayedContext) ActionResult {
			p.mu.Lock()
			if !p.eggActive || eEpoch != p.eggEpoch {
				p.mu.Unlock()
				return ActionResult{}
			}

			if waveIdx >= phEggWaveMax && live != nil && live.HasNamedShield != nil && !live.HasNamedShield(phBuffEggShld) {
				failRes := p.cancelEggLocked(actorID, true)
				p.mu.Unlock()
				return failRes
			}

			res := ActionResult{
				AreaHits: []AreaHitEvent{{
					Shape:       "circle",
					Template:    phSkillSpace,
					StartX:      eggX,
					StartY:      eggY,
					DestX:       eggX,
					DestY:       eggY,
					Radius:      phEggRadius,
					ExactCenter: true,
					Periodic:    true,
					School:      "energy",
					DamageMult:  0.88,
					OnHitBuffs:  []uint32{phBuffEggSlow, phBuffEggWeak, phBuffBurn, phBuffBurnAS},
				}},
			}

			if waveIdx >= phEggWaveMax {
				p.eggActive = false
				p.eggEpoch++
				objID := p.eggObjID
				p.eggObjID = 0
				res.HealSelfMaxPct = 5.0
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID:   actorID,
					TemplateID: phBuffEggDone,
					InstID:     phBuffEggDone,
					Stacks:     1,
					DurationMS: 760,
				})
				for _, bid := range phEggAllSelfBuffs {
					res.Buffs = append(res.Buffs, BuffEvent{
						Remove:     true,
						TargetID:   actorID,
						TemplateID: bid,
						InstID:     bid,
					})
				}
				if p.eSecondUntilMS > 0 {
					p.eSecondUntilMS = 0
					p.e2Epoch++
					res.Buffs = append(res.Buffs, BuffEvent{
						Remove:     true,
						TargetID:   actorID,
						TemplateID: phBuffE2Ready,
						InstID:     phBuffE2Ready,
					})
				}
				if objID != 0 {
					res.Objects = append(res.Objects, ObjectEvent{
						Remove:          true,
						ObjectID:        objID,
						DestroyOnExpire: true,
					})
				}
				res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{
					SlotNo:     1,
					SkillID:    phSkillE1,
					CooldownMS: 0,
				})
				res.Cooldowns = append(res.Cooldowns,
					CooldownEvent{SlotNo: 1, SkillID: phSkillE1, CooldownMS: 0},
					CooldownEvent{SlotNo: 10, SkillID: phSkillR, CooldownMS: 0},
				)
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:       "circle",
					Template:    phSkillSpace,
					StartX:      eggX,
					StartY:      eggY,
					DestX:       eggX,
					DestY:       eggY,
					Radius:      phEggRadius,
					ExactCenter: true,
					NoDamage:    true,
					OnHitBuffs:  []uint32{phBuffEggCC},
				})
			} else {
				res.Delayed = []DelayedAction{p.nextEggWaveActionLocked(actorID, eggX, eggY, eEpoch, waveIdx+1)}
			}
			p.mu.Unlock()
			return res
		},
	}
}

func (p *PhoenixBehavior) endDashLocked(actorID uint32, stopX, stopY int16) ActionResult {
	p.dashActive = false
	p.dashEndMS = 0
	p.dashBorrowed = false
	p.dashSecond = false
	p.dashRecastUnlocked = false
	p.dashEpoch++
	res := ActionResult{
		Moves: []MoveEvent{{
			DestX:    stopX,
			DestY:    stopY,
			Speed:    0,
			MoveType: 5,
		}},
	}
	for _, bid := range phDashBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   actorID,
			TemplateID: bid,
			InstID:     bid,
		})
	}
	return res
}

func (p *PhoenixBehavior) cancelEggLocked(actorID uint32, addFailBuff bool) ActionResult {
	p.eggActive = false
	p.eggEpoch++
	objID := p.eggObjID
	p.eggObjID = 0
	var res ActionResult
	if objID != 0 {
		res.Objects = append(res.Objects, ObjectEvent{
			Remove:          true,
			ObjectID:        objID,
			DestroyOnExpire: true,
		})
	}
	for _, bid := range phEggAllSelfBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			Remove:     true,
			TargetID:   actorID,
			TemplateID: bid,
			InstID:     bid,
		})
	}
	if addFailBuff {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   actorID,
			TemplateID: phBuffEggFail,
			InstID:     phBuffEggFail,
			Stacks:     1,
			DurationMS: 500,
		})
	}
	return res
}

func phAimFallback(sx, sy, dx, dy, dist int16) (int16, int16) {
	if dx == sx && dy == sy {
		return sx + dist, sy
	}
	return dx, dy
}

func phDashInterruptBuff(buffTemplate uint32) bool {
	if buffTemplate == 357402 || buffTemplate == 367303 || buffTemplate == 354404 {
		return true
	}
	tpl, ok := GetBuffTemplate(buffTemplate)
	if !ok {
		return false
	}
	switch tpl.EffectType {
	case BuffEffectStun, BuffEffectRoot, BuffEffectCharm, BuffEffectTaunt, 56:
		return true
	default:
		return false
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func mNow(fn func() int64) int64 {
	if fn != nil {
		return fn()
	}
	return time.Now().UnixMilli()
}
