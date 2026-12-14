package game

import (
	"math"
	"sync"
	"time"
)

func init() {
	RegisterTankBehavior(10000001, func() ActorBehavior {
		return &IronManBehavior{}
	})
}

const (
	ironManTankID = 10000001

	// Skill IDs
	ironBasicNormal = 363100
	ironSkillE      = 363201
	ironSkillEArea  = 363204
	ironSkillEHit   = 363205
	ironSkillSpace  = 363301
	ironSkillBeam   = 363501
	ironSkillCancel = 363601
	ironSkillR      = 363401

	// Buff IDs
	ironBuffShield      = 363102 // 30% MaxHP passive shield
	ironBuffShieldWait  = 363103 // 15s shield cooldown indicator
	ironBuffShieldBreak = 363104 // shield break explosion FX
	ironBuffComboStun   = 363203 // 1s stun when E+R combo triggers
	ironBuffEMark       = 363206 // -50% heal & E combo mark (1s)
	ironBuffChan1       = 363301 // beam channel state
	ironBuffChanCC      = 363302 // CC-immune during Space channel
	ironBuffChanLock    = 363303 // block other actions
	ironBuffChanRoot    = 363304 // root self
	ironBuffChanFX      = 363308 // beam visual FX
	ironBuffChanArmor   = 363309 // +50% defense
	ironBuffRMark       = 363402 // R combo mark (1s)
	ironBuffRSlow       = 363403 // 75% decaying slow (2.5s)
)

var ironChannelBuffs = []uint32{
	ironBuffChan1,
	ironBuffChanCC,
	ironBuffChanLock,
	ironBuffChanRoot,
	ironBuffChanFX,
	ironBuffChanArmor,
}

// IronManBehavior implements Iron Man (10000001) combat logic matching BangBang_Offline/server/ironman_actions.py.
// Damage school: physical. Resource: no Mana (MP = 0, all skills cost 0 MP).
type IronManBehavior struct {
	DefaultBehavior

	mu sync.Mutex

	castEpoch   uint64
	shieldEpoch uint64

	shieldActive   bool
	shieldHP       int32
	shieldMaxHP    int32
	shieldReturnMS int64

	readySkill   uint32
	channeling   bool
	chanEndMS    int64
	chanNextTick int64
	chanUnlockMS int64
	cancelReady  bool
	chanDestX    int16
	chanDestY    int16
	chanGen      uint64
}

func ironManMaxShieldHP(ctx *ActorContext) int32 {
	if ctx != nil {
		for _, a := range ctx.Actors {
			if a.ID == ctx.ActorID && a.MaxHP > 0 {
				return int32(math.Round(float64(a.MaxHP) * 0.30))
			}
		}
		if ctx.Config != nil && ctx.Config.HP > 0 {
			return int32(math.Round(float64(ctx.Config.HP) * 0.30))
		}
	}
	maxHP := int32(2325)
	if base, ok := tankBaseStatsTable[ironManTankID]; ok && base.HP > 0 {
		maxHP = base.HP
	}
	return int32(math.Round(float64(maxHP) * 0.30))
}

func (im *IronManBehavior) OnSpawn(ctx *ActorContext) {
	im.mu.Lock()
	defer im.mu.Unlock()

	im.castEpoch++
	im.shieldEpoch++
	im.shieldActive = false
	im.shieldMaxHP = ironManMaxShieldHP(ctx)
	im.shieldHP = im.shieldMaxHP
	im.shieldReturnMS = 0
	im.readySkill = 0
	im.channeling = false
	im.chanEndMS = 0
	im.chanNextTick = 0
	im.chanUnlockMS = 0
	im.cancelReady = false
	im.chanGen++
}

func (im *IronManBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	im.mu.Lock()
	defer im.mu.Unlock()

	im.shieldMaxHP = ironManMaxShieldHP(ctx)
	im.shieldHP = im.shieldMaxHP
	im.shieldActive = true
	im.shieldReturnMS = 0
	return ActionResult{
		SlotSwaps: []SlotSwapEvent{{
			SlotNo: 2, SkillID: ironSkillSpace, PreserveCooldown: true,
		}},
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: ironBuffShield, InstID: ironBuffShield, Stacks: 1,
		}},
		Shields: []ShieldEvent{{
			TargetID: ctx.ActorID, MaxHPPct: 0.30,
		}},
	}
}

// IsMoveLocked reports whether Iron Man is in a stationary windup or channeling Space.
func (im *IronManBehavior) IsMoveLocked(nowMS int64) bool {
	im.mu.Lock()
	defer im.mu.Unlock()
	return im.channeling || im.readySkill != 0
}

func resolveIronManAim(ctx *ActorContext, targetX, targetY int16) (int16, int16) {
	if targetX != 0 || targetY != 0 {
		return targetX, targetY
	}
	return ctx.TargetX, ctx.TargetY
}

func (im *IronManBehavior) UpdateChannelAim(destX, destY int16) bool {
	im.mu.Lock()
	defer im.mu.Unlock()
	if !im.channeling {
		return false
	}
	im.chanDestX = destX
	im.chanDestY = destY
	return true
}

func (im *IronManBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, targetX, targetY int16) ActionResult {
	im.mu.Lock()
	defer im.mu.Unlock()

	now := time.Now().UnixMilli()
	if im.channeling {
		if slotNo != 2 || !im.cancelReady {
			return ActionResult{} // Python: blocked('attack', now) until cancel_available (1000ms)
		}
		return im.useSkillSpace(ctx, now, targetX, targetY)
	}
	if im.readySkill != 0 || ctx.SlotOnCD {
		return ActionResult{} // Python: blocked('attack', now) while ready or on cooldown
	}
	ax, ay := resolveIronManAim(ctx, targetX, targetY)
	if slotNo != 1 && !(im.channeling && slotNo == 2) && ax == ctx.PosX && ay == ctx.PosY {
		return ActionResult{} // Python: start == dest
	}

	// Grant initial passive shield on first combat action if OnSpawnResult wasn't dispatched (e.g. unit tests)
	var initRes ActionResult
	if !ctx.IsBorrowed && !im.shieldActive && im.shieldReturnMS == 0 && im.shieldHP > 0 {
		im.shieldActive = true
		im.shieldMaxHP = ironManMaxShieldHP(ctx)
		im.shieldHP = im.shieldMaxHP
		initRes.Buffs = append(initRes.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: ironBuffShield, InstID: ironBuffShield, Stacks: 1,
		})
		initRes.Shields = append(initRes.Shields, ShieldEvent{
			TargetID: ctx.ActorID, MaxHPPct: 0.30,
		})
	}

	var res ActionResult
	switch slotNo {
	case 0:
		res = im.useBasic(ctx, ax, ay)
	case 1:
		res = im.useSkillE(ctx, ax, ay)
	case 2:
		res = im.useSkillSpace(ctx, now, ax, ay)
	case 3, 10:
		res = im.useSkillR(ctx, ax, ay)
	}

	res.Buffs = append(initRes.Buffs, res.Buffs...)
	res.Shields = append(initRes.Shields, res.Shields...)
	return res
}

func (im *IronManBehavior) useBasic(ctx *ActorContext, aimX, aimY int16) ActionResult {
	destX, destY := Aimed(ctx.PosX, ctx.PosY, aimX, aimY, 480, true)
	fireCD := ctx.FireIntervalMS
	exactCD := true
	if fireCD == 0 {
		fireCD = 900
		if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		exactCD = false
	}
	return ActionResult{
		BypassMPCost: true,
		Cooldowns: []CooldownEvent{{
			SlotNo: 0, SkillID: ironBasicNormal, CooldownMS: fireCD, ExactCooldown: exactCD,
		}},
		Fires: []FireEvent{{
			Template:   ironBasicNormal,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      destX,
			DestY:      destY,
			Speed:      700,
			DamageMult: 1.0,
			School:     "physical",
			Basic:      true,
		}},
	}
}

func (im *IronManBehavior) useSkillE(ctx *ActorContext, aimX, aimY int16) ActionResult {
	if math.Hypot(float64(aimX-ctx.PosX), float64(aimY-ctx.PosY)) > 600 {
		return ActionResult{} // Python: math.dist(start, dest) > int(row['iRange'])
	}
	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 1, SkillID: ironSkillE, CooldownMS: 8000}}
	res.Moves = []MoveEvent{{
		TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
	}}
	res.Skills = []SkillEvent{{
		Template: ironSkillE,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    aimX,
		DestY:    aimY,
		Ready:    1,
	}}
	im.readySkill = ironSkillE

	epoch := im.castEpoch
	actorID := ctx.ActorID
	camp := ctx.Camp
	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := Aimed(startX, startY, aimX, aimY, 600, false)

	res.Delayed = []DelayedAction{{
		DelayMS: 100,
		Run: func() ActionResult {
			im.mu.Lock()
			cancelled := im.castEpoch != epoch
			if !cancelled && im.readySkill == ironSkillE {
				im.readySkill = 0
			}
			im.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			var prep ActionResult
			prep.Skills = []SkillEvent{{
				Template: ironSkillE,
				StartX:   startX,
				StartY:   startY,
				DestX:    destX,
				DestY:    destY,
			}}
			prep.Objects = []ObjectEvent{{
				Template:        ironSkillE,
				PosX:            destX,
				PosY:            destY,
				Camp:            camp,
				OwnerID:         actorID,
				LifeMS:          50,
				ObjectKind:      4,
				DestroyOnExpire: true,
			}}

			var startArea DelayedAction
			startArea.DelayMS = 50
			startArea.Run = func() ActionResult {
				im.mu.Lock()
				cancelled2 := im.castEpoch != epoch
				im.mu.Unlock()
				if cancelled2 {
					return ActionResult{}
				}
				var areaRes ActionResult
				areaRes.Objects = []ObjectEvent{{
					Template:        ironSkillEArea,
					PosX:            destX,
					PosY:            destY,
					Camp:            camp,
					OwnerID:         actorID,
					LifeMS:          3000,
					ObjectKind:      4,
					DestroyOnExpire: true,
				}}
				for offset := 500; offset <= 3000; offset += 500 {
					areaRes.Delayed = append(areaRes.Delayed, DelayedAction{
						DelayMS: offset,
						Run: func() ActionResult {
							im.mu.Lock()
							cancelled3 := im.castEpoch != epoch
							im.mu.Unlock()
							if cancelled3 {
								return ActionResult{}
							}
							return ActionResult{
								AreaHits: []AreaHitEvent{{
									Shape:      "circle",
									Template:   ironSkillEHit,
									StartX:     destX,
									StartY:     destY,
									DestX:      destX,
									DestY:      destY,
									Radius:           144,
									School:           "physical",
									DamageMult:       0.75,
									StructureDmgMult: 0.5,
									OnHitBuffs:       []uint32{ironBuffEMark},
									ConditionalBuffs: []BuffEvent{{
										TemplateID:  ironBuffComboStun,
										InstID:      ironBuffComboStun,
										Stacks:      1,
										DurationMS:  1000,
										RequireBuff: ironBuffRMark,
									}},
								}},
							}
						},
					})
				}
				return areaRes
			}
			prep.Delayed = []DelayedAction{startArea}
			return prep
		},
	}}

	return res
}

func (im *IronManBehavior) useSkillSpace(ctx *ActorContext, now int64, aimX, aimY int16) ActionResult {
	if im.channeling {
		if !im.cancelReady {
			return ActionResult{}
		}
		res := im.stopChannelLocked(ctx)
		res.BypassCooldown = true
		res.BypassMPCost = true
		return res
	}

	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: ironSkillSpace, CooldownMS: 20000}}
	res.Moves = []MoveEvent{{
		TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
	}}
	res.Skills = []SkillEvent{{
		Template: ironSkillSpace,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    aimX,
		DestY:    aimY,
		Ready:    1,
	}}
	im.readySkill = ironSkillSpace

	epoch := im.castEpoch
	actorID := ctx.ActorID
	destX, destY := aimX, aimY

	res.Delayed = []DelayedAction{{
		DelayMS: 50,
		Run: func() ActionResult {
			im.mu.Lock()
			defer im.mu.Unlock()
			if im.readySkill == ironSkillSpace {
				im.readySkill = 0
			}
			if im.castEpoch != epoch {
				return ActionResult{}
			}
			tNow := time.Now().UnixMilli()
			im.channeling = true
			im.chanGen++
			im.chanEndMS = tNow + 4000
			im.chanNextTick = tNow + 200
			im.chanUnlockMS = tNow + 1000
			im.cancelReady = false
			im.chanDestX = destX
			im.chanDestY = destY

			// Space refreshes the passive shield
			im.shieldEpoch++
			im.shieldActive = true
			im.shieldMaxHP = ironManMaxShieldHP(ctx)
			im.shieldHP = im.shieldMaxHP
			im.shieldReturnMS = 0

			var chanRes ActionResult
			chanRes.Buffs = append(chanRes.Buffs,
				BuffEvent{TargetID: actorID, TemplateID: ironBuffShieldWait, InstID: ironBuffShieldWait, Remove: true},
				BuffEvent{TargetID: actorID, TemplateID: ironBuffShield, InstID: ironBuffShield, Stacks: 1},
			)
			chanRes.Shields = []ShieldEvent{{TargetID: actorID, MaxHPPct: 0.30}}
			for _, bid := range ironChannelBuffs {
				chanRes.Buffs = append(chanRes.Buffs, BuffEvent{
					TargetID: actorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 4000,
				})
			}
			chanRes.Skills = []SkillEvent{{
				Template: ironSkillSpace,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}}
			return chanRes
		},
	}}

	return res
}

func (im *IronManBehavior) stopChannelLocked(ctx *ActorContext) ActionResult {
	im.channeling = false
	im.cancelReady = false
	im.chanEndMS = 0
	im.chanNextTick = 0
	im.chanUnlockMS = 0

	var res ActionResult
	for _, bid := range ironChannelBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true,
		})
	}
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID: ctx.ActorID, TemplateID: ironSkillCancel, InstID: ironSkillCancel, Remove: true,
	})
	res.SlotSwaps = []SlotSwapEvent{{SlotNo: 2, SkillID: ironSkillSpace, PreserveCooldown: true}}
	res.SkillStops = []SkillStopEvent{
		{CasterID: ctx.ActorID, SkillID: ironSkillSpace},
		{CasterID: ctx.ActorID, SkillID: ironSkillBeam},
	}
	return res
}

func (im *IronManBehavior) useSkillR(ctx *ActorContext, aimX, aimY int16) ActionResult {
	var res ActionResult
	res.BypassMPCost = true
	res.Cooldowns = []CooldownEvent{{SlotNo: 10, SkillID: ironSkillR, CooldownMS: 6000}}
	res.Moves = []MoveEvent{{
		TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
	}}
	res.Skills = []SkillEvent{{
		Template: ironSkillR,
		StartX:   ctx.PosX,
		StartY:   ctx.PosY,
		DestX:    aimX,
		DestY:    aimY,
		Ready:    1,
	}}
	im.readySkill = ironSkillR

	epoch := im.castEpoch
	startX, startY := ctx.PosX, ctx.PosY
	destX, destY := Aimed(startX, startY, aimX, aimY, 600, true)

	res.Delayed = []DelayedAction{{
		DelayMS: 100,
		Run: func() ActionResult {
			im.mu.Lock()
			cancelled := im.castEpoch != epoch
			if !cancelled && im.readySkill == ironSkillR {
				im.readySkill = 0
			}
			im.mu.Unlock()
			if cancelled {
				return ActionResult{}
			}
			return ActionResult{
				BypassMPCost: true,
				Skills: []SkillEvent{{
					Template: ironSkillR,
					StartX:   startX,
					StartY:   startY,
					DestX:    aimX,
					DestY:    aimY,
				}},
				Fires: []FireEvent{{
					Template:             ironSkillR,
					StartX:               startX,
					StartY:               startY,
					DestX:                destX,
					DestY:                destY,
					Speed:                750,
					DamageMult:           2.67,
					School:               "physical",
					OnlyEnemyAndMonsters: true,
					SkipStructures:       true,
				}},
			}
		},
	}}

	return res
}

func (im *IronManBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != ironSkillR {
		return ActionResult{}
	}
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: ironBuffComboStun, InstID: ironBuffComboStun, Stacks: 1, DurationMS: 1000, RequireBuff: ironBuffEMark},
			{TargetID: targetID, TemplateID: ironBuffRMark, InstID: ironBuffRMark, Stacks: 1, DurationMS: 1000},
			{TargetID: targetID, TemplateID: ironBuffRSlow, InstID: ironBuffRSlow, Stacks: 1, DurationMS: 2500},
		},
		AreaHits: []AreaHitEvent{{
			Shape:           "circle",
			Template:        ironSkillR,
			StartX:          ctx.TargetX,
			StartY:          ctx.TargetY,
			DestX:           ctx.TargetX,
			DestY:           ctx.TargetY,
			Radius:          144,
			School:          "physical",
			DamageMult:      2.67,
			SkipStructures:  true,
			ExcludeTargetID: targetID,
			OnHitBuffs:      []uint32{ironBuffRMark, ironBuffRSlow},
			ConditionalBuffs: []BuffEvent{{
				TemplateID: ironBuffComboStun, InstID: ironBuffComboStun, Stacks: 1, DurationMS: 1000, RequireBuff: ironBuffEMark,
			}},
		}},
	}
}

func (im *IronManBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	im.mu.Lock()
	defer im.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult

	if im.shieldActive {
		broken := ctx.ShieldBroken
		if !broken && ctx.MaxHP == 0 && im.shieldHP > 0 && damage > 0 {
			im.shieldHP -= damage
			if im.shieldHP <= 0 {
				broken = true
			}
		}
		if broken {
			im.shieldActive = false
			im.shieldHP = 0
			im.shieldEpoch++
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: ironBuffShield, InstID: ironBuffShield, Remove: true},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: ironBuffShieldBreak, InstID: ironBuffShieldBreak, Stacks: 1, DurationMS: 500},
			)
			if !ctx.Killed {
				im.shieldReturnMS = now + 15000
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: ctx.ActorID, TemplateID: ironBuffShieldWait, InstID: ironBuffShieldWait, Stacks: 1, DurationMS: 15000,
				})
			}
			res.AreaHits = []AreaHitEvent{{
				Shape:          "circle",
				Template:       ironBuffShield,
				StartX:         ctx.PosX,
				StartY:         ctx.PosY,
				DestX:          ctx.PosX,
				DestY:          ctx.PosY,
				Radius:         300,
				School:         "physical",
				DamageMult:     2.36,
				SkipStructures: true,
			}}
		}
	}

	if ctx.Killed {
		im.castEpoch++
		im.shieldEpoch++
		im.shieldActive = false
		im.shieldHP = 0
		im.shieldReturnMS = 0
		if im.readySkill != 0 {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: im.readySkill})
			im.readySkill = 0
		}
		if im.channeling {
			stopRes := im.stopChannelLocked(ctx)
			res.Buffs = append(res.Buffs, stopRes.Buffs...)
			res.SlotSwaps = append(res.SlotSwaps, stopRes.SlotSwaps...)
			res.SkillStops = append(res.SkillStops, stopRes.SkillStops...)
		}
		return res
	}

	return res
}

func (im *IronManBehavior) OnTick(ctx *ActorContext, nowMS int64) ActionResult {
	im.mu.Lock()
	defer im.mu.Unlock()

	var res ActionResult

	// 0. Interrupt E/Space/R windup if hit by hard CC (Python: interrupt)
	if im.readySkill != 0 && ctx.Controlled {
		sk := im.readySkill
		im.readySkill = 0
		im.castEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}

	// 1. Passive shield return after 15000ms
	if (ctx == nil || !ctx.IsBorrowed) && !im.shieldActive && im.shieldReturnMS > 0 && nowMS >= im.shieldReturnMS {
		im.shieldActive = true
		im.shieldMaxHP = ironManMaxShieldHP(ctx)
		im.shieldHP = im.shieldMaxHP
		im.shieldReturnMS = 0
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: ironBuffShieldWait, InstID: ironBuffShieldWait, Remove: true},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: ironBuffShield, InstID: ironBuffShield, Stacks: 1},
		)
		res.Shields = append(res.Shields, ShieldEvent{TargetID: ctx.ActorID, MaxHPPct: 0.30})
	}

	// 2. Space channel beam ticks (every 200ms up to 4000ms) & early cancel unlock (at 1000ms)
	if im.channeling {
		if ctx.Controlled {
			stopRes := im.stopChannelLocked(ctx)
			res.Buffs = append(res.Buffs, stopRes.Buffs...)
			res.SlotSwaps = append(res.SlotSwaps, stopRes.SlotSwaps...)
			res.SkillStops = append(res.SkillStops, stopRes.SkillStops...)
			return res
		}
		if !im.cancelReady && nowMS >= im.chanUnlockMS {
			im.cancelReady = true
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: ironSkillCancel, InstID: ironSkillCancel, Stacks: 1, DurationMS: 3000,
			})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 2, SkillID: ironSkillCancel, KeepServerCooldown: true})
		}

		if nowMS >= im.chanNextTick && nowMS <= im.chanEndMS {
			im.chanNextTick += 200
			beamDestX, beamDestY := Aimed(ctx.PosX, ctx.PosY, im.chanDestX, im.chanDestY, 600, true)
			res.Skills = append(res.Skills, SkillEvent{
				Template: ironSkillBeam,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    beamDestX,
				DestY:    beamDestY,
			})
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "rect",
				Template:   ironSkillBeam,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      beamDestX,
				DestY:      beamDestY,
				Radius:         600,
				HalfWidth:      24,
				School:         "physical",
				DamageMult:     1.25,
				Lifesteal:      0.25,
				SkipStructures: true,
			})
		}

		if nowMS >= im.chanEndMS {
			stopRes := im.stopChannelLocked(ctx)
			res.Buffs = append(res.Buffs, stopRes.Buffs...)
			res.SlotSwaps = append(res.SlotSwaps, stopRes.SlotSwaps...)
			res.SkillStops = append(res.SkillStops, stopRes.SkillStops...)
		}
	}

	return res
}
