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
	ttObjWallBlock uint32 = 353201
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
	windupEpoch    uint64
	spawnBuffSent  bool
	iceActive      bool
	iceReadyAtMS   int64
	wallActive     bool
	wallUntilMS    int64
	wallPropObjID  uint32
	wallBlockIDs   []uint32
	readySkill     uint32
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
	t.windupEpoch++
	t.spawnBuffSent = false
	t.iceActive = false
	t.wallActive = false
	t.wallUntilMS = 0
	t.wallPropObjID = 0
	t.wallBlockIDs = nil
	t.readySkill = 0
	t.readyUntilMS = 0
	t.marks = make(map[uint32]ttMark)
	t.frozenUntil = make(map[uint32]int64)
	t.freezeImmUntil = make(map[uint32]int64)
	t.freezeConsumed = make(map[uint32]bool)
}

func (t *ThuyTinhBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.spawnBuffSent = true
	now := time.Now().UnixMilli()
	res := ActionResult{
		Buffs: []BuffEvent{{
			TargetID:   ctx.ActorID,
			TemplateID: ttPassiveID,
			Stacks:     1,
			DurationMS: 0,
		}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          ttSkillE,
			PreserveCooldown: true,
		}},
	}
	if t.iceReadyAtMS > now {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: ttBuffIceCD,
			Stacks:     1,
			DurationMS: uint32(t.iceReadyAtMS - now),
		})
	}
	return res
}

func (t *ThuyTinhBehavior) IsMoveLocked(nowMS int64) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.readyUntilMS > nowMS || t.iceActive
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

func (t *ThuyTinhBehavior) endIceLocked(actorID uint32, res *ActionResult) []BuffEvent {
	if !t.iceActive {
		return nil
	}
	t.iceActive = false
	if res != nil {
		res.ClearImmune = true
	}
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
	var objs []ObjectEvent
	for _, bid := range t.wallBlockIDs {
		objs = append(objs, ObjectEvent{
			Remove:          true,
			ObjectID:        bid,
			Template:        ttObjWallBlock,
			OwnerID:         actorID,
			DestroyOnExpire: true,
		})
	}
	if t.wallPropObjID != 0 {
		objs = append(objs, ObjectEvent{
			Remove:          true,
			ObjectID:        t.wallPropObjID,
			Template:        ttObjWall,
			OwnerID:         actorID,
			DestroyOnExpire: false,
		})
	} else {
		objs = append(objs, ObjectEvent{
			Remove:   true,
			Template: ttObjWallBlock,
			OwnerID:  actorID,
		})
	}
	t.wallPropObjID = 0
	t.wallBlockIDs = nil
	return ActionResult{
		BypassCooldown: true,
		BypassMPCost:   true,
		Objects:        objs,
		Buffs:          []BuffEvent{{Remove: true, TargetID: actorID, TemplateID: ttBuffESwap}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          ttSkillE,
			PreserveCooldown: true,
		}},
	}
}

func (t *ThuyTinhBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	if t.readyUntilMS > now {
		return ActionResult{}
	}
	cancel := slotNo == 1 && t.wallActive && now < t.wallUntilMS
	if !cancel && ctx.SlotOnCD {
		return ActionResult{}
	}
	if !cancel && (slotNo == 0 || slotNo == 1) && destX == ctx.PosX && destY == ctx.PosY {
		return ActionResult{}
	}
	energyAtk := ctx.EnergyAttack
	if energyAtk <= 0 && ctx.Config != nil {
		energyAtk = ctx.Config.Combat.EnergyAtk
	}
	if energyAtk <= 0 {
		energyAtk = 237.0
	}

	switch slotNo {
	case 0:
		fireCD := uint32(700)
		exactFireCD := false
		if ctx.FireIntervalMS > 0 {
			fireCD = uint32(ctx.FireIntervalMS)
			exactFireCD = true
		} else if ctx.Config != nil && ctx.Config.FireRateMS > 0 {
			fireCD = uint32(ctx.Config.FireRateMS)
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:        0,
				SkillID:       ttBasicAttack,
				CooldownMS:    fireCD,
				ExactCooldown: exactFireCD,
			}},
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
		// E (353201 <-> 353501): cancel existing wall or place 9-block water wall + 216x72 centered rect 2.21x + 2 marks
		if cancel {
			res := t.endWallLocked(ctx.ActorID)
			res.Buffs = append(res.Buffs, t.endIceLocked(ctx.ActorID, &res)...)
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
		dx := float64(tx - ctx.PosX)
		dy := float64(ty - ctx.PosY)
		length := math.Hypot(dx, dy)
		if length <= 0 {
			return ActionResult{}
		}
		nx, ny := dx/length, dy/length
		ax, ay := -ny, nx

		rectSX := tx - int16(math.Round(nx*36))
		rectSY := ty - int16(math.Round(ny*36))
		rectDX := tx + int16(math.Round(nx*36))
		rectDY := ty + int16(math.Round(ny*36))

		t.wallActive = true
		t.wallUntilMS = now + 4000
		t.wallPropObjID = 0
		t.wallBlockIDs = nil

		objs := []ObjectEvent{{
			Template:        ttObjWall,
			PosX:            tx,
			PosY:            ty,
			Camp:            ctx.Camp,
			OwnerID:         ctx.ActorID,
			LifeMS:          4000,
			DestroyOnExpire: true,
			OnSpawned: func(id uint32) {
				t.mu.Lock()
				defer t.mu.Unlock()
				if t.wallActive {
					t.wallPropObjID = id
				}
			},
		}}
		var wallCenters [][2]int16
		for idx := -4; idx <= 4; idx++ {
			bx := tx + int16(math.Round(ax*float64(idx)*72))
			by := ty + int16(math.Round(ay*float64(idx)*72))
			if ctx.Bounds.Right > ctx.Bounds.Left && (float64(bx) < float64(ctx.Bounds.Left)+36 || float64(bx) > float64(ctx.Bounds.Right)-36 || float64(by) < float64(ctx.Bounds.Top)+36 || float64(by) > float64(ctx.Bounds.Bottom)-36) {
				continue
			}
			// Skip tile if it overlaps a fixed structure/NPC
			blockedByStruct := false
			for _, a := range ctx.NPCs {
				if a.Alive && a.IsStructure && math.Abs(float64(a.X-bx)) < 72 && math.Abs(float64(a.Y-by)) < 72 {
					blockedByStruct = true
					break
				}
			}
			if !blockedByStruct {
				for _, a := range ctx.Actors {
					if a.Alive && a.IsStructure && math.Abs(float64(a.X-bx)) < 72 && math.Abs(float64(a.Y-by)) < 72 {
						blockedByStruct = true
						break
					}
				}
			}
			if blockedByStruct {
				continue
			}
			wallCenters = append(wallCenters, [2]int16{bx, by})
			objs = append(objs, ObjectEvent{
				Template:        ttObjWallBlock,
				ObjectKind:      3,
				PosX:            bx,
				PosY:            by,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          4000,
				DestroyOnExpire: true,
				OnSpawned: func(id uint32) {
					t.mu.Lock()
					defer t.mu.Unlock()
					if t.wallActive {
						t.wallBlockIDs = append(t.wallBlockIDs, id)
					}
				},
			})
		}

		areaHits := []AreaHitEvent{{
			Shape:       "rect",
			Template:    ttSkillE,
			StartX:      rectSX,
			StartY:      rectSY,
			DestX:       rectDX,
			DestY:       rectDY,
			Radius:      72,
			HalfWidth:   108,
			ExactCenter: true,
			School:      "energy",
			DamageMult:  2.21,
			OnAreaHitTargets: func(hitIDs []uint32) ActionResult {
				if ctx.IsBorrowed {
					return ActionResult{}
				}
				t.mu.Lock()
				defer t.mu.Unlock()
				hitNow := time.Now().UnixMilli()
				var mBuffs []BuffEvent
				for _, tid := range hitIDs {
					mBuffs = append(mBuffs, t.addMarksLocked(tid, 2, hitNow)...)
				}
				return ActionResult{Buffs: mBuffs}
			},
		}}
		// Push any tank standing inside the 72x72 wall tiles to a nearby free position
		for _, a := range ctx.Actors {
			if !a.Alive || a.IsStructure {
				continue
			}
			overlapping := false
			for _, wc := range wallCenters {
				if math.Abs(float64(a.X-wc[0])) < 72 && math.Abs(float64(a.Y-wc[1])) < 72 {
					overlapping = true
					break
				}
			}
			if !overlapping {
				continue
			}
			side := 1.0
			if float64(a.X-tx)*nx+float64(a.Y-ty)*ny < 0 {
				side = -1.0
			}
			px := tx + int16(math.Round(side*nx*76))
			py := ty + int16(math.Round(side*ny*76))
			px, py = ClipTankMotion(ctx.Walls, a.X, a.Y, px, py, ctx.Bounds)
			areaHits = append(areaHits, AreaHitEvent{
				Shape:        "target",
				Template:     ttSkillE,
				TargetID:     a.ID,
				NoDamage:     true,
				PushTargets:  true,
				PushDestX:    px,
				PushDestY:    py,
				PushSpeed:    0,
				PushMoveType: 5,
			})
		}

		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    ttSkillE,
				CooldownMS: 10000,
				ServerOnly: true,
			}},
			Skills: []SkillEvent{{
				Template: ttSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects:  objs,
			AreaHits: areaHits,
			SlotSwaps: []SlotSwapEvent{{
				SlotNo:             1,
				SkillID:            ttSkillECancel,
				KeepServerCooldown: true,
			}},
		}
		res.Buffs = append(t.endIceLocked(ctx.ActorID, &res), BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: ttBuffESwap,
			Stacks:     1,
			DurationMS: 4000,
		})
		return res

	case 2:
		// Space (353301): 50ms windup -> fixed-dest through-wall orb (700ms) -> vortex 288px (4s, 8 ticks x 0.81x + slow + mark + 0.5x heal)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		t.readySkill = ttSkillSpace
		t.readyUntilMS = now + 50
		ep := t.epoch
		wep := t.windupEpoch
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    ttSkillSpace,
				CooldownMS: 25000,
			}},
			Moves: []MoveEvent{{
				TargetID: ctx.ActorID,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
				Speed:    0,
				MoveType: 5,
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
				RunEx: func(live *DelayedContext) ActionResult {
					t.mu.Lock()
					defer t.mu.Unlock()
					if t.epoch != ep || t.windupEpoch != wep || t.readySkill != ttSkillSpace {
						return ActionResult{}
					}
					t.readySkill = 0
					t.readyUntilMS = 0
					if live != nil && live.Controlled {
						t.windupEpoch++
						return ActionResult{
							SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: ttSkillSpace}},
						}
					}
					sx, sy := ctx.PosX, ctx.PosY
					if live != nil {
						sx, sy = live.PosX, live.PosY
					}
					dist := math.Hypot(float64(tx-sx), float64(ty-sy))
					spd := int16(math.Round(dist * 1000.0 / 700.0))
					if spd < 1 {
						spd = 1
					}
					return ActionResult{
						Fires: []FireEvent{{
							Template:         ttSkillSpace,
							StartX:           sx,
							StartY:           sy,
							DestX:            tx,
							DestY:            ty,
							Speed:            spd,
							LifeMS:           700,
							HitRadius:        1,
							IgnoreActors:     true,
							School:           "energy",
							ThroughWalls:     true,
							SkipDirectDamage: true,
							ExplodeOnExpire:  true,
						}},
					}
				},
			}},
		}
		res.Buffs = t.endIceLocked(ctx.ActorID, &res)
		return res

	case 3, 10:
		// R (353101): 192px ExactCenter burst 1.75x + mark + shatter frozen targets inside 192px (2.25x + 15% pre-hit missing HP & reset R)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		preMissing := make(map[uint32]int32)
		wasFrozen := make(map[uint32]bool)
		for _, a := range ctx.Actors {
			if a.Alive && a.Camp != ctx.Camp {
				if a.MaxHP > a.HP {
					preMissing[a.ID] = a.MaxHP - a.HP
				}
				if ctx.HasBuffFrom != nil {
					wasFrozen[a.ID] = ctx.HasBuffFrom(a.ID, ttBuffFrozen, ctx.ActorID)
				} else {
					wasFrozen[a.ID] = t.frozenUntil[a.ID] > now
				}
			}
		}
		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     10,
				SkillID:    ttSkillR,
				CooldownMS: 6000,
			}},
			Skills: []SkillEvent{{
				Template: ttSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:       "circle",
				Template:    ttSkillR,
				StartX:      tx,
				StartY:      ty,
				DestX:       tx,
				DestY:       ty,
				Radius:      192,
				ExactCenter: true,
				School:      "energy",
				DamageMult:  1.75,
				OnHitBuffs:  []uint32{ttBuffRMark},
				OnAreaHitTargets: func(hitIDs []uint32) ActionResult {
					t.mu.Lock()
					defer t.mu.Unlock()
					hitNow := time.Now().UnixMilli()
					var out ActionResult
					resetCD := false
					for _, tid := range hitIDs {
						markBuffs := t.addMarksLocked(tid, 1, hitNow)
						out.Buffs = append(out.Buffs, markBuffs...)
						newlyFrozen := false
						for _, mb := range markBuffs {
							if !mb.Remove && mb.TemplateID == ttBuffFrozen {
								newlyFrozen = true
								break
							}
						}
						frozen := wasFrozen[tid] || newlyFrozen
						if ctx.HasBuffFrom == nil && t.frozenUntil[tid] > hitNow {
							frozen = true
						}
						if frozen && !t.freezeConsumed[tid] {
							t.freezeConsumed[tid] = true
							resetCD = true
							out.Buffs = append(out.Buffs, BuffEvent{
								TargetID:   tid,
								TemplateID: ttBuffShattr,
								Stacks:     1,
								DurationMS: 400,
							})
							out.AreaHits = append(out.AreaHits, AreaHitEvent{
								Shape:       "target",
								Template:    ttSkillR,
								TargetID:    tid,
								School:      "energy",
								RawOverride: energyAtk*2.25 + float64(preMissing[tid])*0.15,
								DamageMult:  2.25,
							})
						}
					}
					if resetCD {
						out.Cooldowns = []CooldownEvent{{
							SlotNo:        10,
							SkillID:       ttSkillR,
							CooldownMS:    0,
							ExactCooldown: true,
						}}
					}
					return out
				},
			}},
		}
		res.Buffs = t.endIceLocked(ctx.ActorID, &res)
		return res
	}
	return ActionResult{}
}

func (t *ThuyTinhBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	switch template {
	case ttBasicAttack:
		if targetID == 0 {
			return ActionResult{}
		}
		t.mu.Lock()
		defer t.mu.Unlock()
		return ActionResult{
			Buffs: t.addMarksLocked(targetID, 1, time.Now().UnixMilli()),
		}
	case ttSkillSpace:
		vx, vy := ctx.TargetX, ctx.TargetY
		if vx == 0 && vy == 0 {
			vx, vy = ctx.PosX, ctx.PosY
		}
		energyAtk := ctx.EnergyAttack
		if energyAtk <= 0 && ctx.Config != nil {
			energyAtk = ctx.Config.Combat.EnergyAtk
		}
		if energyAtk <= 0 {
			energyAtk = 237.0
		}
		maxHP := float64(ctx.MaxHP)
		if maxHP <= 0 && ctx.Config != nil && ctx.Config.HP > 0 {
			maxHP = float64(ctx.Config.HP)
		}
		if maxHP <= 0 {
			maxHP = 2500.0
		}
		var ticks []DelayedAction
		for i := 1; i <= 8; i++ {
			ticks = append(ticks, DelayedAction{
				DelayMS:     i * 500,
				RunEvenDead: true,
				RunEx: func(live *DelayedContext) ActionResult {
					cx, cy := ctx.PosX, ctx.PosY
					alive := true
					if live != nil {
						cx, cy = live.PosX, live.PosY
						if live.IsTargetAlive != nil {
							alive = live.IsTargetAlive(ctx.ActorID)
						}
					}
					healPct := 0.0
					if alive && math.Hypot(float64(cx-vx), float64(cy-vy)) <= 288 {
						healPct = (energyAtk * 0.5) / maxHP
					}
					return ActionResult{
						HealSelfMaxPct: healPct,
						AreaHits: []AreaHitEvent{{
							Shape:       "circle",
							Template:    ttSkillSpace,
							StartX:      vx,
							StartY:      vy,
							DestX:       vx,
							DestY:       vy,
							Radius:      288,
							ExactCenter: true,
							Periodic:    true,
							School:      "energy",
							DamageMult:  0.81,
							OnAreaHitTargets: func(hitIDs []uint32) ActionResult {
								t.mu.Lock()
								defer t.mu.Unlock()
								hitNow := time.Now().UnixMilli()
								var buffs []BuffEvent
								for _, tid := range hitIDs {
									buffs = append(buffs, BuffEvent{
										TargetID:   tid,
										TemplateID: ttBuffSpSlow,
										Stacks:     0,
										DurationMS: 550,
									})
									buffs = append(buffs, t.addMarksLocked(tid, 1, hitNow)...)
								}
								return ActionResult{Buffs: buffs}
							},
						}},
					}
				},
			})
		}
		return ActionResult{
			Objects: []ObjectEvent{{
				Template:        ttSkillSpace,
				PosX:            vx,
				PosY:            vy,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          4000,
				DestroyOnExpire: true,
			}},
			Delayed: ticks,
		}
	}
	return ActionResult{}
}

func (t *ThuyTinhBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	var res ActionResult
	if (ctx.Controlled || ctx.Killed) && t.readyUntilMS > now && t.readySkill != 0 {
		sk := t.readySkill
		t.readySkill = 0
		t.readyUntilMS = 0
		t.windupEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}
	if ctx.Killed {
		t.epoch++
		t.windupEpoch++
		res.Buffs = append(res.Buffs, t.endIceLocked(ctx.ActorID, &res)...)
		wEnd := t.endWallLocked(ctx.ActorID)
		res.Objects = append(res.Objects, wEnd.Objects...)
		res.Buffs = append(res.Buffs, wEnd.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, wEnd.SlotSwaps...)
		return res
	}
	if !ctx.Rescued || t.iceActive || now < t.iceReadyAtMS {
		return res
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
				out := ActionResult{HealSelfMaxPct: 0.0375}
				if idx == 4 {
					out.Buffs = t.endIceLocked(ctx.ActorID, &out)
				}
				return out
			},
		})
	}

	res.ImmuneMS = 2000
	res.CleanseCC = true
	res.Buffs = append(res.Buffs,
		BuffEvent{TargetID: ctx.ActorID, TemplateID: ttBuffIceImm, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: ttBuffIceRoot, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: ttBuffIceHot, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: ttBuffIceBan, Stacks: 1, DurationMS: 2000},
		BuffEvent{TargetID: ctx.ActorID, TemplateID: ttBuffIceCD, Stacks: 1, DurationMS: 15000},
	)
	res.Delayed = append(res.Delayed, ticks...)
	return res
}

func (t *ThuyTinhBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	if ctx.Controlled && t.readyUntilMS > nowMs && t.readySkill != 0 {
		sk := t.readySkill
		t.readySkill = 0
		t.readyUntilMS = 0
		t.windupEpoch++
		res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: sk})
	}
	if !t.spawnBuffSent && (ctx == nil || !ctx.IsBorrowed) {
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
		res.Objects = append(res.Objects, endRes.Objects...)
		res.Buffs = append(res.Buffs, endRes.Buffs...)
		res.SlotSwaps = append(res.SlotSwaps, endRes.SlotSwaps...)
	}
	return res
}
