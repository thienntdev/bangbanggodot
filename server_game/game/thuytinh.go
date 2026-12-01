package game

import (
	"math"
	"sync"
	"time"
)

const (
	ttTankID uint32 = 10000079

	ttBasicAttack uint32 = 353100
	ttSkillR      uint32 = 353101
	ttPassiveID   uint32 = 353111
	ttBuffIceImm  uint32 = 353121
	ttBuffIceRoot uint32 = 353122
	ttBuffIceHot  uint32 = 353123
	ttBuffIceCD   uint32 = 353124
	ttBuffIceBan  uint32 = 353125
	ttBuffIceEnd  uint32 = 353131

	ttSkillE       uint32 = 353201
	ttObjWall      uint32 = 353205
	ttBuffFrozen   uint32 = 353205
	ttSkillECancel uint32 = 353501
	ttBuffESwap    uint32 = 353501

	ttSkillSpace uint32 = 353301
	ttObjRReady  uint32 = 353801
	ttBuffRMark  uint32 = 353300
	ttBuffSpSlow uint32 = 353304
	ttBuffFrzFX  uint32 = 353401
	ttBuffFrzImm uint32 = 353403
	ttBuffShattr uint32 = 353601
)

var ttMarkBuffs = [4]uint32{353200, 353201, 353202, 353204}

type ttMark struct {
	stage   int
	untilMS int64
}

func init() {
	RegisterTankBehavior(ttTankID, func() ActorBehavior {
		return &ThuyTinhBehavior{}
	})
}

// ThuyTinhBehavior implements Thuy Tinh (10000079) matching thuytinh_actions.py.
type ThuyTinhBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch          uint64
	spawnBuffSent  bool
	iceActive      bool
	iceReadyAtMS   int64
	wallActive     bool
	wallUntilMS    int64
	readyUntilMS   int64
	marks          map[uint32]ttMark
	frozenUntil    map[uint32]int64
	freezeImmUntil map[uint32]int64
	freezeConsumed map[uint32]bool
}

func (t *ThuyTinhBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.epoch++
	t.spawnBuffSent = false
	t.iceActive = false
	t.iceReadyAtMS = 0
	t.wallActive = false
	t.wallUntilMS = 0
	t.readyUntilMS = 0
	t.marks = make(map[uint32]ttMark)
	t.frozenUntil = make(map[uint32]int64)
	t.freezeImmUntil = make(map[uint32]int64)
	t.freezeConsumed = make(map[uint32]bool)
}

func (t *ThuyTinhBehavior) addMarksLocked(targetID uint32, count int, now int64) []BuffEvent {
	if targetID == 0 {
		return nil
	}
	if t.marks == nil {
		t.marks = make(map[uint32]ttMark)
		t.frozenUntil = make(map[uint32]int64)
		t.freezeImmUntil = make(map[uint32]int64)
		t.freezeConsumed = make(map[uint32]bool)
	}
	if t.freezeImmUntil[targetID] > now {
		return nil
	}
	m := t.marks[targetID]
	if now >= m.untilMS {
		m.stage = 0
	}
	var buffs []BuffEvent
	for _, bid := range ttMarkBuffs {
		buffs = append(buffs, BuffEvent{Remove: true, TargetID: targetID, TemplateID: bid})
	}
	if m.stage+count < 5 {
		m.stage += count
		m.untilMS = now + 4000
		t.marks[targetID] = m
		buffs = append(buffs, BuffEvent{
			TargetID:   targetID,
			TemplateID: ttMarkBuffs[m.stage-1],
			Stacks:     1,
			DurationMS: 4000,
		})
		return buffs
	}
	delete(t.marks, targetID)
	t.frozenUntil[targetID] = now + 2000
	t.freezeImmUntil[targetID] = now + 4000
	t.freezeConsumed[targetID] = false
	buffs = append(buffs,
		BuffEvent{TargetID: targetID, TemplateID: ttBuffFrzFX, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: targetID, TemplateID: ttBuffFrzImm, Stacks: 1, DurationMS: 4000},
		BuffEvent{TargetID: targetID, TemplateID: ttBuffFrozen, Stacks: 1, DurationMS: 2000},
	)
	return buffs
}

func (t *ThuyTinhBehavior) endIceLocked(actorID uint32) []BuffEvent {
	if !t.iceActive {
		return nil
	}
	t.iceActive = false
	return []BuffEvent{
		{Remove: true, TargetID: actorID, TemplateID: ttBuffIceImm},
		{Remove: true, TargetID: actorID, TemplateID: ttBuffIceRoot},
		{Remove: true, TargetID: actorID, TemplateID: ttBuffIceHot},
		{Remove: true, TargetID: actorID, TemplateID: ttBuffIceBan},
		{TargetID: actorID, TemplateID: ttBuffIceEnd, Stacks: 1, DurationMS: 500},
	}
}

func (t *ThuyTinhBehavior) endWallLocked(actorID uint32) ActionResult {
	if !t.wallActive {
		return ActionResult{}
	}
	t.wallActive = false
	t.wallUntilMS = 0
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Buffs:          []BuffEvent{{Remove: true, TargetID: actorID, TemplateID: ttBuffESwap}},
		SlotSwaps:      []SlotSwapEvent{{SlotNo: 1, SkillID: ttSkillE}},
	}
}

func (t *ThuyTinhBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	if t.readyUntilMS > now {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   ttBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      686,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}

	case 1:
		// E (353201 <-> 353501): cancel existing wall or place new water wall
		if t.wallActive && now < t.wallUntilMS {
			res := t.endWallLocked(ctx.ActorID)
			res.Buffs = append(res.Buffs, t.endIceLocked(ctx.ActorID)...)
			res.Skills = []SkillEvent{{
				Template: ttSkillECancel,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}}
			return res
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		t.wallActive = true
		t.wallUntilMS = now + 4000
		buffs := append(t.endIceLocked(ctx.ActorID), BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: ttBuffESwap,
			Stacks:     1,
			DurationMS: 4000,
		})
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    ttSkillE,
				CooldownMS: 10000,
			}},
			Skills: []SkillEvent{{
				Template: ttSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template:        ttObjWall,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          4000,
				DestroyOnExpire: true,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "rect",
				Template:   ttSkillE,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Radius:     108,
				HalfWidth:  108,
				School:     "energy",
				DamageMult: 2.21,
				OnHitBuffs: []uint32{ttMarkBuffs[1]},
			}},
			Buffs: buffs,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:  1,
				SkillID: ttSkillECancel,
			}},
		}

	case 2:
		// Space (353301): 50ms windup -> vortex 288px (4s, 8 ticks x 0.81x + slow + heal 0.5x)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		t.readyUntilMS = now + 50
		ep := t.epoch
		buffs := t.endIceLocked(ctx.ActorID)

		return ActionResult{
			Buffs: buffs,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    ttSkillSpace,
				CooldownMS: 25000,
			}},
			Skills: []SkillEvent{{
				Template: ttSkillSpace,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
				Ready:    1,
			}},
			Objects: []ObjectEvent{{
				Template: ttObjRReady,
				PosX:     tx,
				PosY:     ty,
				Camp:     ctx.Camp,
				OwnerID:  ctx.ActorID,
				LifeMS:   50,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 50,
				Run: func() ActionResult {
					t.mu.Lock()
					defer t.mu.Unlock()
					if t.epoch != ep {
						return ActionResult{}
					}
					t.readyUntilMS = 0

					var ticks []DelayedAction
					for i := 1; i <= 8; i++ {
						ticks = append(ticks, DelayedAction{
							DelayMS: i * 500,
							Run: func() ActionResult {
								t.mu.Lock()
								defer t.mu.Unlock()
								if t.epoch != ep {
									return ActionResult{}
								}
								healPct := 0.0
								if math.Hypot(float64(ctx.PosX-tx), float64(ctx.PosY-ty)) <= 288 {
									if ctx.Config != nil && ctx.Config.HP > 0 && ctx.Config.Combat.EnergyAtk > 0 {
										healPct = (ctx.Config.Combat.EnergyAtk * 0.5) / float64(ctx.Config.HP)
									} else {
										healPct = 0.047
									}
								}
								return ActionResult{
									HealSelfMaxPct: healPct,
									AreaHits: []AreaHitEvent{{
										Shape:      "circle",
										Template:   ttSkillSpace,
										StartX:     tx,
										StartY:     ty,
										DestX:      tx,
										DestY:      ty,
										Radius:     288,
										School:     "energy",
										DamageMult: 0.81,
										OnHitBuffs: []uint32{ttBuffSpSlow, ttMarkBuffs[0]},
									}},
								}
							},
						})
					}
					return ActionResult{
						Objects: []ObjectEvent{{
							Template:        ttSkillSpace,
							PosX:            tx,
							PosY:            ty,
							Camp:            ctx.Camp,
							OwnerID:         ctx.ActorID,
							LifeMS:          4000,
							DestroyOnExpire: true,
						}},
						Delayed: ticks,
					}
				},
			}},
		}

	case 10:
		// R (353101): 192px burst 1.75x + shatter frozen target (2.25x + 15% missing HP & reset R)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		buffs := t.endIceLocked(ctx.ActorID)

		var extraHits []AreaHitEvent
		resetCD := false
		for tid, fUntil := range t.frozenUntil {
			if fUntil > now && !t.freezeConsumed[tid] {
				t.freezeConsumed[tid] = true
				resetCD = true
				extraHits = append(extraHits,
					AreaHitEvent{
						Shape:      "target",
						Template:   ttSkillR,
						TargetID:   tid,
						School:     "energy",
						DamageMult: 2.25,
						OnHitBuffs: []uint32{ttBuffShattr},
					},
					AreaHitEvent{
						Shape:            "target",
						Template:         ttSkillR,
						TargetID:         tid,
						TargetMissingPct: 0.15,
						School:           "energy",
					},
				)
			}
		}

		cdMS := uint32(6000)
		if resetCD {
			cdMS = 0
		}
		hits := append([]AreaHitEvent{{
			Shape:      "circle",
			Template:   ttSkillR,
			StartX:     tx,
			StartY:     ty,
			DestX:      tx,
			DestY:      ty,
			Radius:     192,
			School:     "energy",
			DamageMult: 1.75,
			OnHitBuffs: []uint32{ttBuffRMark, ttMarkBuffs[0]},
		}}, extraHits...)

		return ActionResult{
			Buffs: buffs,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    ttSkillR,
				CooldownMS: cdMS,
			}},
			Skills: []SkillEvent{{
				Template: ttSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: hits,
		}
	}
	return ActionResult{}
}

func (t *ThuyTinhBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != ttBasicAttack || targetID == 0 {
		return ActionResult{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return ActionResult{
		Buffs: t.addMarksLocked(targetID, 1, time.Now().UnixMilli()),
	}
}

func (t *ThuyTinhBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	if !ctx.Rescued || t.iceActive || now < t.iceReadyAtMS {
		return ActionResult{}
	}
	t.iceReadyAtMS = now + 15000
	t.iceActive = true
	ep := t.epoch

	var ticks []DelayedAction
	for i := 1; i <= 4; i++ {
		idx := i
		ticks = append(ticks, DelayedAction{
			DelayMS: idx * 500,
			Run: func() ActionResult {
				t.mu.Lock()
				defer t.mu.Unlock()
				if t.epoch != ep || !t.iceActive {
					return ActionResult{}
				}
				res := ActionResult{HealSelfMaxPct: 0.0375}
				if idx == 4 {
					res.Buffs = t.endIceLocked(ctx.ActorID)
				}
				return res
			},
		})
	}

	return ActionResult{
		ImmuneMS:  2000,
		CleanseCC: true,
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: ttBuffIceImm, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: ttBuffIceRoot, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: ttBuffIceHot, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: ttBuffIceBan, Stacks: 1, DurationMS: 2000},
			{TargetID: ctx.ActorID, TemplateID: ttBuffIceCD, Stacks: 1, DurationMS: 15000},
		},
		Delayed: ticks,
	}
}

func (t *ThuyTinhBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if !t.spawnBuffSent {
		t.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: ttPassiveID,
			Stacks:     1,
			DurationMS: 0,
		})
	}
	if t.wallActive && nowMs >= t.wallUntilMS {
		endRes := t.endWallLocked(ctx.ActorID)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
	}
	return res
}
