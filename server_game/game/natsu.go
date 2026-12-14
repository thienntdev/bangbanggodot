package game

import (
	"math"
	"sync"
	"time"
)

const (
	ntTankID uint32 = 10000090

	ntBasicAttack uint32 = 365100
	ntBuffPassive uint32 = 365101
	ntBuffPass3   uint32 = 365108
	ntBuffPassP1  uint32 = 365109
	ntBuffPassP2  uint32 = 365110

	ntSkillE     uint32 = 365201
	ntSkillEEnh  uint32 = 365501
	ntBuffESlow  uint32 = 365202
	ntBuffESil   uint32 = 365503
	ntSkillSpace uint32 = 365401
	ntSkillAura  uint32 = 365801
	ntSkillR     uint32 = 365301
	ntSkillREnh  uint32 = 365601

	ntBuffREnhSelf uint32 = 365604
)

var ntStages = [3][2]uint32{
	{365102, 365103},
	{365104, 365105},
	{365106, 365107},
}

var ntAuraBuffs = []uint32{365402, 365403, 365404, 365405, 365406, 365407}

func init() {
	RegisterTankBehavior(ntTankID, func() ActorBehavior {
		return &NatsuBehavior{}
	})
}

// NatsuBehavior implements Natsu (10000090) matching natsu_actions.py.
type NatsuBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch        uint64
	auraEpoch    uint64
	powerStacks  int
	auraUntilMS  int64
	readyUntilMS int64
	readySkill   uint32
	dashUntilMS  int64
	dashBuff     uint32
}

func (n *NatsuBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.epoch++
	n.auraEpoch++
	n.powerStacks = 0
	n.auraUntilMS = 0
	n.readyUntilMS = 0
	n.readySkill = 0
	n.dashUntilMS = 0
	n.dashBuff = 0
}

func (n *NatsuBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	n.OnSpawn(ctx)
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			CasterID:   ctx.ActorID,
			TemplateID: ntBuffPassive,
			Stacks:     1,
		}},
		SlotSwaps: []SlotSwapEvent{
			{SlotNo: 1, SkillID: ntSkillE, PreserveCooldown: true},
			{SlotNo: 10, SkillID: ntSkillR, PreserveCooldown: true},
		},
	}
}

func (n *NatsuBehavior) IsMoveLocked(nowMS int64) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return (n.readyUntilMS > 0 && nowMS < n.readyUntilMS) || (n.dashUntilMS > 0 && nowMS < n.dashUntilMS)
}

func (n *NatsuBehavior) interruptLocked(actorID uint32) ActionResult {
	var res ActionResult
	if n.readyUntilMS > 0 {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: actorID, SkillID: n.readySkill})
		n.readyUntilMS = 0
		n.readySkill = 0
		n.epoch++
	}
	if n.dashUntilMS > 0 {
		if n.dashBuff != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: actorID, TemplateID: n.dashBuff})
		}
		n.dashUntilMS = 0
		n.dashBuff = 0
		n.epoch++
	}
	return res
}

func (n *NatsuBehavior) OnCCInterrupt(ctx *ActorContext) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.interruptLocked(ctx.ActorID)
}

func (n *NatsuBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()
	var res ActionResult
	if ctx.Controlled || ctx.Silenced {
		if cc := n.interruptLocked(ctx.ActorID); cc.HasEffects() {
			res.SkillStops = append(res.SkillStops, cc.SkillStops...)
			res.Buffs = append(res.Buffs, cc.Buffs...)
		}
	}
	if n.auraUntilMS > 0 && nowMs >= n.auraUntilMS {
		n.auraUntilMS = 0
		res.SlotSwaps = append(res.SlotSwaps,
			SlotSwapEvent{SlotNo: 1, SkillID: ntSkillE, PreserveCooldown: true},
			SlotSwapEvent{SlotNo: 10, SkillID: ntSkillR, PreserveCooldown: true},
		)
	}
	return res
}

func (n *NatsuBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if !ctx.Killed {
		return ActionResult{}
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.epoch++
	n.auraEpoch++
	n.powerStacks = 0
	wasAura := n.auraUntilMS > 0
	n.auraUntilMS = 0
	var res ActionResult
	if n.readyUntilMS > 0 {
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: n.readySkill})
		n.readyUntilMS = 0
		n.readySkill = 0
	}
	if n.dashUntilMS > 0 {
		if n.dashBuff != 0 {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: n.dashBuff})
		}
		n.dashUntilMS = 0
		n.dashBuff = 0
	}
	if wasAura {
		for _, bid := range ntAuraBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: bid})
		}
		res.SlotSwaps = []SlotSwapEvent{
			{SlotNo: 1, SkillID: ntSkillE, PreserveCooldown: true},
			{SlotNo: 10, SkillID: ntSkillR, PreserveCooldown: true},
		}
	}
	return res
}

func (n *NatsuBehavior) passiveLocked(actorID uint32, cdrPct float64, baseCD uint32) ([]BuffEvent, uint32, bool) {
	buffs := make([]BuffEvent, 0, 10)
	for _, pair := range ntStages {
		buffs = append(buffs,
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: pair[0]},
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: pair[1]},
		)
	}
	if n.powerStacks == 3 {
		n.powerStacks = 0
		buffs = append(buffs,
			BuffEvent{Remove: true, TargetID: actorID, TemplateID: ntBuffPass3},
			BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: ntBuffPassP1, Stacks: 1, DurationMS: 1500},
			BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: ntBuffPassP2, Stacks: 1, DurationMS: 1500},
		)
		effCD := uint32(math.Round(float64(baseCD) * (1.0 - cdrPct)))
		if effCD > 6000 {
			return buffs, effCD - 6000, true
		}
		return buffs, 0, true
	}
	n.powerStacks++
	pair := ntStages[n.powerStacks-1]
	buffs = append(buffs,
		BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: pair[0], Stacks: 1},
		BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: pair[1], Stacks: 1},
	)
	if n.powerStacks == 3 {
		buffs = append(buffs, BuffEvent{TargetID: actorID, CasterID: actorID, TemplateID: ntBuffPass3, Stacks: 1})
	}
	return buffs, baseCD, false
}

func (n *NatsuBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	if (n.readyUntilMS > 0 && now < n.readyUntilMS) || (n.dashUntilMS > 0 && now < n.dashUntilMS) {
		return ActionResult{}
	}
	epoch := n.epoch
	enhanced := n.auraUntilMS > now

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       ntBasicAttack,
				CooldownMS:    BasicFireCooldownMS(ctx),
				ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   ntBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		skill := ntSkillE
		if enhanced {
			skill = ntSkillEEnh
		}
		buffs, cd, exactCD := n.passiveLocked(ctx.ActorID, ctx.CDRPct, 6000)
		sx, sy := ctx.PosX, ctx.PosY
		n.readyUntilMS = now + 100
		n.readySkill = skill

		return ActionResult{
			Moves: []MoveEvent{{DestX: sx, DestY: sy, MoveType: 5}},
			Skills: []SkillEvent{{
				Template: skill,
				StartX:   sx,
				StartY:   sy,
				DestX:    destX,
				DestY:    destY,
				Ready:    1,
			}},
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: skill, CooldownMS: cd, ExactCooldown: exactCD}},
			Buffs:     buffs,
			Delayed: []DelayedAction{{
				DelayMS: 100,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					if n.epoch != epoch {
						n.mu.Unlock()
						return ActionResult{}
					}
					n.readyUntilMS = 0
					n.readySkill = 0
					n.mu.Unlock()

					if live != nil && live.Controlled {
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: skill}},
						}
					}
					curX, curY := sx, sy
					if live != nil {
						curX, curY = live.PosX, live.PosY
					}
					if enhanced {
						tx, ty := Aimed(curX, curY, destX, destY, 528, false)
						return ActionResult{
							Skills: []SkillEvent{{Template: skill, StartX: curX, StartY: curY, DestX: tx, DestY: ty}},
							AreaHits: []AreaHitEvent{{
								Shape:       "cone",
								Template:    skill,
								StartX:      curX,
								StartY:      curY,
								DestX:       tx,
								DestY:       ty,
								Radius:      528,
								AngleDeg:    45,
								ExactCenter: true,
								School:      "energy",
								DamageMult:  1.66,
								Lifesteal:   0.30,
								OnHitBuffs:  []uint32{ntBuffESlow, ntBuffESil},
							}},
						}
					}
					tx, ty := Aimed(curX, curY, destX, destY, 480, true)
					return ActionResult{
						Skills: []SkillEvent{{Template: skill, StartX: curX, StartY: curY, DestX: tx, DestY: ty}},
						AreaHits: []AreaHitEvent{{
							Shape:      "rect",
							Template:   skill,
							StartX:     curX,
							StartY:     curY,
							DestX:      tx,
							DestY:      ty,
							Radius:     480,
							HalfWidth:  48,
							School:     "energy",
							DamageMult: 1.28,
							OnHitBuffs: []uint32{ntBuffESlow},
						}},
					}
				},
			}},
		}

	case 2:
		buffs, cd, exactCD := n.passiveLocked(ctx.ActorID, ctx.CDRPct, 25000)
		for _, bid := range ntAuraBuffs {
			buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: bid, Stacks: 1, DurationMS: 8000})
		}
		n.auraUntilMS = now + 8000
		n.auraEpoch++
		aEpoch := n.auraEpoch

		delayed := make([]DelayedAction, 0, 17)
		for i := 1; i <= 16; i++ {
			delayed = append(delayed, DelayedAction{
				DelayMS: 500 * i,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					stale := n.epoch != epoch || n.auraEpoch != aEpoch
					n.mu.Unlock()
					if stale {
						return ActionResult{}
					}
					cx, cy := ctx.PosX, ctx.PosY
					if live != nil {
						cx, cy = live.PosX, live.PosY
					}
					return ActionResult{
						HealSelfMissingPct: 0.03,
						Skills: []SkillEvent{{
							Template: ntSkillAura,
							TargetID: ctx.ActorID,
							StartX:   cx,
							StartY:   cy,
							DestX:    cx,
							DestY:    cy,
						}},
						AreaHits: []AreaHitEvent{
							{
								Shape:       "circle",
								Template:    ntSkillAura,
								StartX:      cx,
								StartY:      cy,
								DestX:       cx,
								DestY:       cy,
								Radius:      240,
								ExactCenter: true,
								Periodic:    true,
								School:      "energy",
								DamageMult:  0.50,
							},
							{
								Shape:       "circle",
								Template:    ntSkillAura,
								StartX:      cx,
								StartY:      cy,
								DestX:       cx,
								DestY:       cy,
								Radius:      120,
								ExactCenter: true,
								Periodic:    true,
								School:      "energy",
								DamageMult:  0.25,
							},
						},
					}
				},
			})
		}
		delayed = append(delayed, DelayedAction{
			DelayMS: 8000,
			Run: func() ActionResult {
				n.mu.Lock()
				defer n.mu.Unlock()
				if n.epoch != epoch || n.auraEpoch != aEpoch || time.Now().UnixMilli() < n.auraUntilMS {
					return ActionResult{}
				}
				n.auraUntilMS = 0
				return ActionResult{
					SlotSwaps: []SlotSwapEvent{
						{SlotNo: 1, SkillID: ntSkillE, PreserveCooldown: true},
						{SlotNo: 10, SkillID: ntSkillR, PreserveCooldown: true},
					},
				}
			},
		})

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: ntSkillSpace, CooldownMS: cd, ExactCooldown: exactCD}},
			Buffs:     buffs,
			SlotSwaps: []SlotSwapEvent{
				{SlotNo: 1, SkillID: ntSkillEEnh, PreserveCooldown: true, KeepServerCooldown: true},
				{SlotNo: 10, SkillID: ntSkillREnh, PreserveCooldown: true, KeepServerCooldown: true},
			},
			Delayed: delayed,
		}

	case 3, 10:
		skill := ntSkillR
		if enhanced {
			skill = ntSkillREnh
		}
		buffs, cd, exactCD := n.passiveLocked(ctx.ActorID, ctx.CDRPct, 8000)
		startX, startY := ctx.PosX, ctx.PosY
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		lx, ly := ClearTankLanding(ctx.Walls, startX, startY, tx, ty, ctx.Bounds)
		dist := math.Hypot(float64(lx-startX), float64(ly-startY))
		durMS := int(math.Max(50, math.Round(dist/600.0*1000.0)))
		n.dashUntilMS = now + int64(durMS)
		n.dashBuff = skill
		buffs = append(buffs, BuffEvent{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: skill, Stacks: 1, DurationMS: uint32(durMS)})

		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: skill, CooldownMS: cd, ExactCooldown: exactCD}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    lx,
				DestY:    ly,
				Speed:    600,
				MoveType: 3,
			}},
			Buffs: buffs,
			Delayed: []DelayedAction{{
				DelayMS: durMS,
				RunEx: func(live *DelayedContext) ActionResult {
					n.mu.Lock()
					if n.epoch != epoch {
						n.mu.Unlock()
						return ActionResult{}
					}
					n.dashUntilMS = 0
					n.dashBuff = 0
					n.mu.Unlock()

					if live != nil && live.Controlled {
						return ActionResult{
							Buffs: []BuffEvent{{Remove: true, TargetID: ctx.ActorID, TemplateID: skill}},
						}
					}
					cx, cy := lx, ly
					if live != nil {
						cx, cy = live.PosX, live.PosY
					}
					if enhanced {
						return ActionResult{
							AreaHits: []AreaHitEvent{{
								Shape:               "circle",
								Template:            skill,
								StartX:              cx,
								StartY:              cy,
								DestX:               cx,
								DestY:               cy,
								Radius:              240,
								ExactCenter:         true,
								School:              "energy",
								DamageMult:          2.29,
								Lifesteal:           0.30,
								ExtraTrueMissingPct: 0.06,
							}},
							Buffs: []BuffEvent{
								{Remove: true, TargetID: ctx.ActorID, TemplateID: skill},
								{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: ntBuffREnhSelf, Stacks: 1, DurationMS: 800},
								{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: 365303, Stacks: 1, DurationMS: 3000},
							},
						}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:       "circle",
							Template:    skill,
							StartX:      cx,
							StartY:      cy,
							DestX:       cx,
							DestY:       cy,
							Radius:      192,
							ExactCenter: true,
							School:      "energy",
							DamageMult:  1.76,
						}},
						Buffs: []BuffEvent{
							{Remove: true, TargetID: ctx.ActorID, TemplateID: skill},
							{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: 365303, Stacks: 1, DurationMS: 3000},
							{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: 365304, Stacks: 1, DurationMS: 300},
							{TargetID: ctx.ActorID, CasterID: ctx.ActorID, TemplateID: 365305, Stacks: 1, DurationMS: 3000},
						},
					}
				},
			}},
		}
	}

	return ActionResult{}
}
