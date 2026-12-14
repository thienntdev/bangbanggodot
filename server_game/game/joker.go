package game

import (
	"math"
	"sync"
	"time"
)

const (
	jkTankID uint32 = 10000071

	jkBasicAttack uint32 = 451100
	jkPassiveID   uint32 = 451101
	jkPassiveMark uint32 = 451102
	jkSkillE      uint32 = 451201
	jkBuffESlow   uint32 = 451204
	jkSkillSpace  uint32 = 451301
	jkBuffTearPre uint32 = 451302
	jkBuffTear    uint32 = 451303
	jkSkillR      uint32 = 451401
	jkBuffStealth uint32 = 451403
	jkSkillRExpl  uint32 = 451411
)

func init() {
	RegisterTankBehavior(jkTankID, func() ActorBehavior {
		return &JokerBehavior{}
	})
}

var _ SpawnResultBehavior = (*JokerBehavior)(nil)

type jkTearTrack struct {
	epoch     uint64
	targetID  uint32
	casterID  uint32
	lastX     int16
	lastY     int16
	distAccum float64
	endMS     int64
}

// JokerBehavior implements Joker (10000071) matching joker_actions.py.
type JokerBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch            uint64
	spawnBuffSent    bool
	eCharges         int
	eRechargeMS      int64
	eNextChargeMS    int64
	passiveReadyAtMS int64
	stealthUntilMS   int64

	cloneGen      uint64
	cloneID       uint32
	cloneX        int16
	cloneY        int16
	cloneMaxHP    int32
	clonePrevHP   int32
	cloneLostAcc  int32
	cloneExploded bool
}

func jkScaledCooldown(baseMS int64, cdrPct float64) int64 {
	if baseMS <= 0 || cdrPct <= 0 {
		return baseMS
	}
	scaled := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if scaled < 0 {
		return 0
	}
	return scaled
}

func jkFindActorPos(actors, npcs []ActorPosSnapshot, id uint32) (int16, int16, bool) {
	if id == 0 {
		return 0, 0, false
	}
	for _, a := range actors {
		if a.ID == id {
			return a.X, a.Y, true
		}
	}
	for _, n := range npcs {
		if n.ID == id {
			return n.X, n.Y, true
		}
	}
	return 0, 0, false
}

func (j *JokerBehavior) OnSpawn(ctx *ActorContext) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.epoch++
	j.spawnBuffSent = false
	j.eCharges = 3
	j.eRechargeMS = 8000
	j.eNextChargeMS = 0
	j.passiveReadyAtMS = 0
	j.stealthUntilMS = 0
	j.cloneGen++
	j.cloneID = 0
	j.cloneExploded = true
}

func (j *JokerBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	j.mu.Lock()
	defer j.mu.Unlock()
	if ctx == nil || j.spawnBuffSent {
		return ActionResult{}
	}
	j.spawnBuffSent = true
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: jkPassiveID, Stacks: 1, DurationMS: 0},
			{TargetID: ctx.ActorID, TemplateID: jkPassiveMark, Stacks: 1, DurationMS: 0},
		},
	}
}

// applyProcLocked triggers Joker passive (8% MaxHP heal + 8% remaining CD reduction, 250ms ICD).
func (j *JokerBehavior) applyProcLocked(now int64) ActionResult {
	if now < j.passiveReadyAtMS {
		return ActionResult{}
	}
	j.passiveReadyAtMS = now + 250
	var cds []CooldownEvent
	if j.eNextChargeMS > now {
		rem := j.eNextChargeMS - now
		j.eNextChargeMS = now + int64(math.Round(float64(rem)*0.92))
		if j.eCharges < 3 {
			cds = append(cds, CooldownEvent{
				SlotNo:        1,
				SkillID:       jkSkillE,
				ExactCooldown: true,
				HasCount:      true,
				Count:         int8(j.eCharges),
				NextChargeMS:  uint64(j.eNextChargeMS),
			})
		}
	}
	return ActionResult{
		HealSelfMaxPct: 0.08,
		Cooldowns:      cds,
		CooldownPcts: []CooldownPctEvent{
			{SlotNo: 1, SkillID: jkSkillE, Factor: 0.92},
			{SlotNo: 2, SkillID: jkSkillSpace, Factor: 0.92},
			{SlotNo: 10, SkillID: jkSkillR, Factor: 0.92},
		},
	}
}

func (j *JokerBehavior) clearStealthLocked(actorID uint32, now int64) []BuffEvent {
	if j.stealthUntilMS <= now {
		return nil
	}
	j.stealthUntilMS = 0
	return []BuffEvent{{
		Remove:     true,
		TargetID:   actorID,
		TemplateID: jkBuffStealth,
	}}
}

func (j *JokerBehavior) makeCloneExplosionLocked(actorID uint32, x, y int16) ActionResult {
	return ActionResult{
		Skills: []SkillEvent{{
			Template: jkSkillRExpl,
			TargetID: actorID,
			StartX:   x,
			StartY:   y,
			DestX:    x,
			DestY:    y,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:      "circle",
			Template:   jkSkillRExpl,
			StartX:     x,
			StartY:     y,
			DestX:      x,
			DestY:      y,
			Radius:     144,
			School:     "physical",
			DamageMult: 2.7,
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				j.mu.Lock()
				defer j.mu.Unlock()
				return j.applyProcLocked(time.Now().UnixMilli())
			},
		}},
	}
}

func (j *JokerBehavior) makeTearPollAction(track *jkTearTrack) DelayedAction {
	return DelayedAction{
		DelayMS: 20,
		RunEx: func(live *DelayedContext) ActionResult {
			j.mu.Lock()
			if j.epoch != track.epoch {
				j.mu.Unlock()
				return ActionResult{}
			}
			j.mu.Unlock()

			if live != nil {
				if live.IsTargetAlive != nil && !live.IsTargetAlive(track.targetID) {
					return ActionResult{}
				}
				if live.HasBuffFrom != nil && !live.HasBuffFrom(track.targetID, jkBuffTear, track.casterID) {
					return ActionResult{}
				}
			}

			now := time.Now().UnixMilli()
			if live != nil {
				if curX, curY, ok := jkFindActorPos(live.Actors, live.NPCs, track.targetID); ok {
					dx := float64(curX - track.lastX)
					dy := float64(curY - track.lastY)
					track.distAccum += math.Hypot(dx, dy)
					track.lastX = curX
					track.lastY = curY
				}
			}

			ticks := int(track.distAccum / 24.0)
			if ticks > 0 {
				track.distAccum -= float64(ticks) * 24.0
			}

			var res ActionResult
			for k := 0; k < ticks; k++ {
				res.AreaHits = append(res.AreaHits, AreaHitEvent{
					Shape:      "target",
					Template:   jkSkillSpace,
					TargetID:   track.targetID,
					School:     "true",
					DamageMult: 0.36,
					Periodic:   true,
					OnAreaHit: func(hitCount int) ActionResult {
						if hitCount <= 0 {
							return ActionResult{}
						}
						j.mu.Lock()
						defer j.mu.Unlock()
						return j.applyProcLocked(time.Now().UnixMilli())
					},
				})
			}

			if now < track.endMS {
				res.Delayed = append(res.Delayed, j.makeTearPollAction(track))
			}
			return res
		},
	}
}

func (j *JokerBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()

	now := time.Now().UnixMilli()
	stealthRem := j.clearStealthLocked(ctx.ActorID, now)

	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Buffs: stealthRem,
			Fires: []FireEvent{{
				Template:   jkBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		// E (451201): Jack-in-the-Box (max 3 charges, 8s*CDR recharge, 1s fuse -> 144px 3.54x + slow)
		if j.eCharges <= 0 {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, false)
		rechargeMS := jkScaledCooldown(8000, ctx.CDRPct)
		j.eRechargeMS = rechargeMS
		j.eCharges--
		if j.eNextChargeMS == 0 {
			j.eNextChargeMS = now + rechargeMS
		}
		ep := j.epoch
		return ActionResult{
			Buffs: stealthRem,
			Cooldowns: []CooldownEvent{{
				SlotNo:       slotNo,
				SkillID:      jkSkillE,
				CooldownMS:   1000,
				HasCount:     true,
				Count:        int8(j.eCharges),
				NextChargeMS: uint64(j.eNextChargeMS),
			}},
			Skills: []SkillEvent{{
				Template: jkSkillE,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    tx,
				DestY:    ty,
			}},
			Objects: []ObjectEvent{{
				Template:        jkSkillE,
				PosX:            tx,
				PosY:            ty,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS: 1000,
				Run: func() ActionResult {
					j.mu.Lock()
					defer j.mu.Unlock()
					if j.epoch != ep {
						return ActionResult{}
					}
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:      "circle",
							Template:   jkSkillE,
							StartX:     tx,
							StartY:     ty,
							DestX:      tx,
							DestY:      ty,
							Radius:     144,
							School:     "physical",
							DamageMult: 3.54,
							OnHitBuffs: []uint32{jkBuffESlow},
							OnAreaHit: func(hitCount int) ActionResult {
								if hitCount <= 0 {
									return ActionResult{}
								}
								j.mu.Lock()
								defer j.mu.Unlock()
								return j.applyProcLocked(time.Now().UnixMilli())
							},
						}},
					}
				},
			}},
		}

	case 2:
		// Space (451301): Ace Card (through walls, 4.12x physical + Soul Tear)
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			Buffs: stealthRem,
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    jkSkillSpace,
				CooldownMS: 25000,
			}},
			Fires: []FireEvent{{
				Template:     jkSkillSpace,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        tx,
				DestY:        ty,
				Speed:        800,
				DamageMult:   4.12,
				School:       "physical",
				ThroughWalls: true,
			}},
		}

	case 10:
		// R (451401): Deceive Clone — blink <= 336px, stealth 2s, leave destructible clone exploding after 2s or on death
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		landX, landY := ClearTankLanding(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)
		startX, startY := ctx.PosX, ctx.PosY
		j.stealthUntilMS = now + 2000
		ep := j.epoch

		cloneMaxHP := ctx.MaxHP
		if cloneMaxHP <= 0 {
			cloneMaxHP = 1000
		}

		j.cloneGen++
		cGen := j.cloneGen
		j.cloneID = 0
		j.cloneX = startX
		j.cloneY = startY
		j.cloneMaxHP = cloneMaxHP
		j.clonePrevHP = cloneMaxHP
		j.cloneLostAcc = 0
		j.cloneExploded = false

		buffs := append(stealthRem, BuffEvent{
			TargetID:   ctx.ActorID,
			TemplateID: jkBuffStealth,
			Stacks:     1,
			DurationMS: 2000,
		})
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    jkSkillR,
				CooldownMS: 8000,
			}},
			Moves: []MoveEvent{{
				TargetID: 0,
				DestX:    landX,
				DestY:    landY,
				Speed:    0,
				MoveType: 5,
			}},
			Skills: []SkillEvent{{
				Template: jkSkillR,
				TargetID: ctx.ActorID,
				StartX:   startX,
				StartY:   startY,
				DestX:    landX,
				DestY:    landY,
			}},
			Buffs: buffs,
			Objects: []ObjectEvent{{
				ObjectKind:       5,
				Template:         jkSkillR,
				PosX:             startX,
				PosY:             startY,
				Camp:             ctx.Camp,
				OwnerID:          ctx.ActorID,
				LifeMS:           2000,
				DestroyOnExpire:  true,
				RegisterNPC:      true,
				SpawnHP:          cloneMaxHP,
				SpawnMaxHP:       cloneMaxHP,
				SpawnArmor:       int32(ctx.PhysArmor),
				SpawnEnergyArmor: int32(ctx.EnergyArmor),
				OnSpawned: func(objID uint32) {
					j.mu.Lock()
					defer j.mu.Unlock()
					if j.cloneGen == cGen {
						j.cloneID = objID
					}
				},
			}},
			Delayed: []DelayedAction{{
				DelayMS: 2000,
				RunEx: func(live *DelayedContext) ActionResult {
					j.mu.Lock()
					defer j.mu.Unlock()
					if j.epoch != ep || j.cloneGen != cGen || j.cloneExploded {
						return ActionResult{}
					}
					j.cloneExploded = true
					j.cloneID = 0
					return j.makeCloneExplosionLocked(ctx.ActorID, startX, startY)
				},
			}},
		}
	}

	return ActionResult{}
}

func (j *JokerBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != jkSkillSpace || targetID == 0 {
		return ActionResult{}
	}
	j.mu.Lock()
	defer j.mu.Unlock()

	now := time.Now().UnixMilli()
	res := j.applyProcLocked(now)
	res.Buffs = append(res.Buffs, BuffEvent{
		TargetID:   targetID,
		TemplateID: jkBuffTearPre,
		Stacks:     1,
		DurationMS: 500,
	})
	ep := j.epoch
	casterID := ctx.ActorID
	hitX, hitY := ctx.TargetX, ctx.TargetY

	// After ~500ms windup (490ms so HasBuffFrom still distinguishes natural 500ms expiry from early cleanse),
	// apply 451303 (3000ms) and poll every 20ms to deal 0.36x true damage per 24px moved by target.
	res.Delayed = append(res.Delayed, DelayedAction{
		DelayMS: 490,
		RunEx: func(live *DelayedContext) ActionResult {
			j.mu.Lock()
			if j.epoch != ep {
				j.mu.Unlock()
				return ActionResult{}
			}
			j.mu.Unlock()

			if live != nil {
				if live.IsTargetAlive != nil && !live.IsTargetAlive(targetID) {
					return ActionResult{}
				}
				if live.HasBuffFrom != nil && !live.HasBuffFrom(targetID, jkBuffTearPre, casterID) {
					return ActionResult{}
				}
			}

			var startX, startY int16
			var ok bool
			if live != nil {
				startX, startY, ok = jkFindActorPos(live.Actors, live.NPCs, targetID)
			}
			if !ok {
				startX, startY = hitX, hitY
			}
			track := &jkTearTrack{
				epoch:    ep,
				targetID: targetID,
				casterID: casterID,
				lastX:    startX,
				lastY:    startY,
				endMS:    time.Now().UnixMilli() + 3000,
			}
			return ActionResult{
				Buffs: []BuffEvent{{
					TargetID:   targetID,
					TemplateID: jkBuffTear,
					Stacks:     1,
					DurationMS: 3000,
				}},
				Delayed: []DelayedAction{j.makeTearPollAction(track)},
			}
		},
	})
	return res
}

func (j *JokerBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	j.mu.Lock()
	defer j.mu.Unlock()

	var res ActionResult
	if !j.spawnBuffSent {
		j.spawnBuffSent = true
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: ctx.ActorID, TemplateID: jkPassiveID, Stacks: 1, DurationMS: 0},
			BuffEvent{TargetID: ctx.ActorID, TemplateID: jkPassiveMark, Stacks: 1, DurationMS: 0},
		)
	}

	rechargeMS := j.eRechargeMS
	if rechargeMS <= 0 {
		rechargeMS = 8000
	}
	recharged := false
	for j.eNextChargeMS != 0 && nowMs >= j.eNextChargeMS {
		if j.eCharges < 3 {
			j.eCharges++
			recharged = true
		}
		if j.eCharges < 3 {
			j.eNextChargeMS += rechargeMS
		} else {
			j.eNextChargeMS = 0
		}
	}
	if recharged {
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:        1,
			SkillID:       jkSkillE,
			ExactCooldown: true,
			HasCount:      true,
			Count:         int8(j.eCharges),
			NextChargeMS:  uint64(j.eNextChargeMS),
		})
	}

	// Track Joker R clone damage (8% MaxHP -> passive proc) and early destruction explosion.
	if !j.cloneExploded && j.cloneID != 0 && ctx != nil {
		found := false
		for _, n := range ctx.NPCs {
			if n.ID != j.cloneID {
				continue
			}
			found = true
			if n.HP < j.clonePrevHP {
				j.cloneLostAcc += j.clonePrevHP - n.HP
				j.clonePrevHP = n.HP
				step := int32(float64(j.cloneMaxHP) * 0.08)
				if step > 0 && j.cloneLostAcc >= step && nowMs >= j.passiveReadyAtMS {
					j.cloneLostAcc -= step
					proc := j.applyProcLocked(nowMs)
					res.HealSelfMaxPct = proc.HealSelfMaxPct
					res.Cooldowns = append(res.Cooldowns, proc.Cooldowns...)
					res.CooldownPcts = append(res.CooldownPcts, proc.CooldownPcts...)
				}
			}
			if !n.Alive {
				j.cloneExploded = true
				oldID := j.cloneID
				j.cloneID = 0
				expl := j.makeCloneExplosionLocked(ctx.ActorID, j.cloneX, j.cloneY)
				res.Skills = append(res.Skills, expl.Skills...)
				res.AreaHits = append(res.AreaHits, expl.AreaHits...)
				res.Objects = append(res.Objects, ObjectEvent{
					Remove:     true,
					ObjectID:   oldID,
					ObjectKind: 5,
				})
			}
			break
		}
		if !found {
			// Clone may have expired from bs.NPCs right before Delayed 2000ms runs;
			// clear cloneID without marking cloneExploded so Delayed still detonates 451411.
			j.cloneID = 0
		}
	}

	return res
}
