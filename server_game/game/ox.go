package game

import (
	"math"
	"sync"
	"time"
)

const (
	oxTankID uint32 = 10000103

	oxBasicAttack     uint32 = 378100
	oxBuffPassiveSelf uint32 = 378131

	oxSkillE      uint32 = 378201
	oxBuffEShield uint32 = 378202
	oxBuffESelf   uint32 = 378203
	oxBuffESlow   uint32 = 378213

	oxSkillSpace     uint32 = 378301
	oxBuffSpaceSlow1 uint32 = 378302
	oxBuffSpaceSlow2 uint32 = 378303
	oxBuffSpaceStun  uint32 = 378304

	oxSkillR       uint32 = 378401
	oxBuffRStun    uint32 = 378402
	oxBuffRDebuff1 uint32 = 378411
	oxBuffRDebuff2 uint32 = 378412
	oxBuffRDebuff3 uint32 = 378413

	oxSkillCry      uint32 = 378501
	oxBuffCrySelf   uint32 = 378502
	oxBuffCryEnemy1 uint32 = 378503
	oxBuffCryEnemy2 uint32 = 378505
)

func init() {
	RegisterTankBehavior(oxTankID, func() ActorBehavior {
		return &OxBehavior{}
	})
}

// OxBehavior implements Nguu Ma Vuong (10000103) matching ox_actions.py + XML.
type OxBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch         uint64
	dead          bool
	cdrPct        float64
	readySlot     uint8
	readyEpoch    uint64
	dashActive    bool
	dashGen       uint64
	cryStacks     uint8
	cryExpireAt   int64
	periodicCryAt int64
	dmgAccum      int32

	rCharges      int
	rNextChargeAt int64

	shieldExpireAt int64
	convertTicks   int
	nextConvertAt  int64
}

func oxScaleCD(baseMS int64, cdrPct float64) int64 {
	if cdrPct <= 0 {
		return baseMS
	}
	if cdrPct > 0.8 {
		cdrPct = 0.8
	}
	v := int64(math.Round(float64(baseMS) * (1.0 - cdrPct)))
	if v < 100 {
		v = 100
	}
	return v
}

func (o *OxBehavior) resetStateLocked(now int64, cdrPct float64) {
	o.epoch++
	o.dead = false
	o.cdrPct = cdrPct
	o.readySlot = 0
	o.readyEpoch++
	o.dashActive = false
	o.dashGen++
	o.cryStacks = 0
	o.cryExpireAt = 0
	o.periodicCryAt = now + 3000
	o.dmgAccum = 0
	o.rCharges = 2
	o.rNextChargeAt = 0
	o.shieldExpireAt = 0
	o.convertTicks = 0
	o.nextConvertAt = 0
}

func (o *OxBehavior) OnSpawn(ctx *ActorContext) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.resetStateLocked(time.Now().UnixMilli(), ctx.CDRPct)
}

func (o *OxBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.resetStateLocked(time.Now().UnixMilli(), ctx.CDRPct)
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: 378111, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: 378112, Stacks: 1},
			{TargetID: ctx.ActorID, TemplateID: 378113, Stacks: 1},
		},
	}
}

func (o *OxBehavior) IsMoveLocked(nowMS int64) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return !o.dead && (o.readySlot != 0 || o.dashActive)
}

func (o *OxBehavior) triggerCryLocked(ctx *ActorContext, posX, posY int16, now int64) ActionResult {
	if now >= o.cryExpireAt {
		o.cryStacks = 0
	}
	if o.cryStacks < 10 {
		o.cryStacks++
	}
	o.cryExpireAt = now + 5000

	return ActionResult{
		Skills: []SkillEvent{{
			Template: oxSkillCry,
			TargetID: ctx.ActorID,
			StartX:   posX,
			StartY:   posY,
			DestX:    posX,
			DestY:    posY,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: oxBuffPassiveSelf, Stacks: 0, DurationMS: 5000},
			{TargetID: ctx.ActorID, TemplateID: oxBuffCrySelf, Stacks: 1, DurationMS: 3000},
		},
		AreaHits: []AreaHitEvent{{
			Shape:             "circle",
			Template:          oxSkillCry,
			StartX:            posX,
			StartY:            posY,
			DestX:             posX,
			DestY:             posY,
			Radius:            240,
			ExactCenter:       true,
			School:            "physical",
			DamageMult:        0.5,
			MarkBuff:          oxBuffCryEnemy1,
			MarkRequireCaster: true,
			MarkBonusPerStack: 0.15,
			OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
				if len(hitTargets) == 0 {
					return ActionResult{}
				}
				buffs := make([]BuffEvent, 0, len(hitTargets)*2)
				for _, tid := range hitTargets {
					buffs = append(buffs,
						BuffEvent{TargetID: tid, TemplateID: oxBuffCryEnemy1, Stacks: 0, DurationMS: 5000},
						BuffEvent{TargetID: tid, TemplateID: oxBuffCryEnemy2, Stacks: 0, DurationMS: 5000},
					)
				}
				return ActionResult{Buffs: buffs}
			},
		}},
	}
}

func (o *OxBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	if ctx.Killed && !ctx.Rescued {
		wasSlot := o.readySlot
		o.dead = true
		o.epoch++
		o.readySlot = 0
		o.readyEpoch++
		o.dashActive = false
		o.dashGen++
		o.dmgAccum = 0
		var out ActionResult
		if wasSlot != 0 {
			sk := map[uint8]uint32{1: oxSkillE, 2: oxSkillSpace, 10: oxSkillR}[wasSlot]
			out.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sk}}
			if wasSlot == 2 {
				out.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: oxSkillSpace, CooldownMS: 5000}}
			}
		}
		return out
	}

	var out ActionResult
	if ctx.Controlled && (o.readySlot != 0 || o.dashActive) {
		if o.readySlot != 0 {
			wasSlot := o.readySlot
			o.readySlot = 0
			o.readyEpoch++
			sk := map[uint8]uint32{1: oxSkillE, 2: oxSkillSpace, 10: oxSkillR}[wasSlot]
			out.SkillStops = []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: sk}}
			if wasSlot == 2 {
				out.Cooldowns = []CooldownEvent{{SlotNo: 2, SkillID: oxSkillSpace, CooldownMS: 5000}}
			}
		}
		if o.dashActive {
			o.dashActive = false
			o.dashGen++
			out.Moves = append(out.Moves, MoveEvent{TargetID: 0, DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5})
		}
	}

	effDmg := damage
	if ctx.HasHPLoss {
		effDmg = ctx.HPLoss
	}
	if o.dead || effDmg <= 0 {
		return out
	}
	maxHP := float64(ctx.MaxHP)
	if maxHP <= 0 && ctx.Config != nil {
		maxHP = float64(ctx.Config.HP)
	}
	if maxHP <= 0 {
		return out
	}
	o.dmgAccum += effDmg
	threshold := int32(maxHP * 0.10)
	if threshold < 1 {
		threshold = 1
	}
	now := time.Now().UnixMilli()
	for o.dmgAccum >= threshold {
		o.dmgAccum -= threshold
		cry := o.triggerCryLocked(ctx, ctx.PosX, ctx.PosY, now)
		out.Skills = append(out.Skills, cry.Skills...)
		out.Buffs = append(out.Buffs, cry.Buffs...)
		out.AreaHits = append(out.AreaHits, cry.AreaHits...)
	}
	return out
}

func (o *OxBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	o.mu.Lock()
	defer o.mu.Unlock()

	if ctx.CDRPct > 0 {
		o.cdrPct = ctx.CDRPct
	}
	rPeriod := oxScaleCD(6000, o.cdrPct)

	var res ActionResult
	for o.rNextChargeAt > 0 && o.rNextChargeAt <= nowMs {
		if o.rCharges < 2 {
			o.rCharges++
		}
		if o.rCharges < 2 {
			o.rNextChargeAt += rPeriod
		} else {
			o.rNextChargeAt = 0
		}
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      oxSkillR,
			CooldownMS:   0,
			HasCount:     true,
			Count:        int8(o.rCharges),
			NextChargeMS: uint64(o.rNextChargeAt),
		})
	}

	if o.dead {
		return res
	}

	if o.convertTicks > 0 && nowMs >= o.nextConvertAt {
		o.convertTicks--
		if nowMs <= o.shieldExpireAt {
			res.Shields = append(res.Shields, ShieldEvent{
				TargetID:    ctx.ActorID,
				TemplateID:  oxBuffEShield,
				MaxHPPct:    0.05,
				ConvertToHP: true,
			})
		}
		if o.convertTicks > 0 {
			o.nextConvertAt += 800
		}
	}

	if o.periodicCryAt > 0 && nowMs >= o.periodicCryAt {
		o.periodicCryAt = nowMs + 3000
		cry := o.triggerCryLocked(ctx, ctx.PosX, ctx.PosY, nowMs)
		res.Skills = append(res.Skills, cry.Skills...)
		res.Buffs = append(res.Buffs, cry.Buffs...)
		res.AreaHits = append(res.AreaHits, cry.AreaHits...)
	}

	return res
}

func (o *OxBehavior) buildEDashStepLocked(ctx *ActorContext, dGen, epoch uint64, startX, startY, endX, endY int16, startMS, endMS, prevMS int64, hits map[uint32]bool) DelayedAction {
	now := time.Now().UnixMilli()
	stepMS := int(endMS - now)
	if stepMS > 20 {
		stepMS = 20
	}
	if stepMS < 1 {
		stepMS = 1
	}
	interp := func(tMS int64) (int16, int16) {
		if endMS <= startMS || tMS >= endMS {
			return endX, endY
		}
		if tMS <= startMS {
			return startX, startY
		}
		f := float64(tMS-startMS) / float64(endMS-startMS)
		return int16(math.Round(float64(startX) + float64(endX-startX)*f)),
			int16(math.Round(float64(startY) + float64(endY-startY)*f))
	}
	return DelayedAction{
		DelayMS: stepMS,
		RunEx: func(dctx *DelayedContext) ActionResult {
			curNow := time.Now().UnixMilli()
			o.mu.Lock()
			if o.dead || !o.dashActive || o.dashGen != dGen || o.epoch != epoch {
				o.mu.Unlock()
				return ActionResult{}
			}
			px, py := interp(prevMS)
			cx, cy := interp(curNow)
			if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) && curNow < endMS {
				cx, cy = dctx.PosX, dctx.PosY
			}
			var areas []AreaHitEvent
			if dctx != nil {
				for _, a := range dctx.Actors {
					if !a.Alive || a.Camp == ctx.Camp || a.Untargetable || hits[a.ID] {
						continue
					}
					hit, _ := SegmentCircleContact(float64(px), float64(py), float64(cx), float64(cy), float64(a.X), float64(a.Y), HitboxRadius)
					if !hit {
						continue
					}
					hits[a.ID] = true
					areas = append(areas, AreaHitEvent{
						Shape:        "circle",
						Template:     oxSkillE,
						TargetID:     a.ID,
						StartX:       a.X,
						StartY:       a.Y,
						DestX:        a.X,
						DestY:        a.Y,
						Radius:       10,
						ExactCenter:  true,
						School:       "physical",
						DamageMult:   1.62,
						OnHitBuffs:   []uint32{oxBuffESlow},
						PushTargets:  true,
						PushDestX:    endX,
						PushDestY:    endY,
						PushSpeed:    360,
						PushMoveType: 1,
					})
				}
			}
			var delayed []DelayedAction
			if curNow >= endMS {
				o.dashActive = false
			} else {
				delayed = append(delayed, o.buildEDashStepLocked(ctx, dGen, epoch, startX, startY, endX, endY, startMS, endMS, curNow, hits))
			}
			o.mu.Unlock()
			return ActionResult{
				AreaHits: areas,
				Delayed:  delayed,
			}
		},
	}
}

func (o *OxBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.dead || o.readySlot != 0 || o.dashActive {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	epoch := o.epoch
	if ctx.CDRPct > 0 {
		o.cdrPct = ctx.CDRPct
	}
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		tx, ty := Aimed(startX, startY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   oxBasicAttack,
				StartX:     startX,
				StartY:     startY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		res := o.triggerCryLocked(ctx, startX, startY, now)
		o.readySlot = 1
		o.readyEpoch++
		rEpoch := o.readyEpoch

		res.Skills = append(res.Skills, SkillEvent{
			Template: oxSkillE,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     1,
			SkillID:    oxSkillE,
			CooldownMS: 8000,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 300,
			RunEx: func(dctx *DelayedContext) ActionResult {
				dNow := time.Now().UnixMilli()
				o.mu.Lock()
				if o.dead || o.epoch != epoch || o.readyEpoch != rEpoch || o.readySlot != 1 {
					o.mu.Unlock()
					return ActionResult{}
				}
				o.readySlot = 0
				if dctx != nil && dctx.Controlled {
					o.mu.Unlock()
					return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: oxSkillE}}}
				}
				cx, cy := startX, startY
				if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
					cx, cy = dctx.PosX, dctx.PosY
				}
				tx, ty := Aimed(cx, cy, destX, destY, 408, false)
				lx, ly := ClipTankMotion(ctx.Walls, cx, cy, tx, ty, ctx.Bounds)
				dist := math.Hypot(float64(lx-cx), float64(ly-cy))
				dur := int64(math.Round(dist * 1000.0 / 360.0))
				if dur < 20 {
					dur = 20
				}

				o.dashActive = true
				o.dashGen++
				dGen := o.dashGen
				o.shieldExpireAt = dNow + 4020
				o.convertTicks = 5
				o.nextConvertAt = dNow + 800
				dashStep := o.buildEDashStepLocked(ctx, dGen, epoch, cx, cy, lx, ly, dNow, dNow+dur, dNow, make(map[uint32]bool))
				o.mu.Unlock()

				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: oxSkillE}},
					Moves:      []MoveEvent{{TargetID: 0, DestX: lx, DestY: ly, Speed: 360, MoveType: 3}},
					Shields: []ShieldEvent{{
						TargetID:   ctx.ActorID,
						CasterID:   ctx.ActorID,
						TemplateID: oxBuffEShield,
						MaxHPPct:   0.25,
						DurationMS: 4050,
					}},
					Buffs: []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: oxBuffEShield, Stacks: 1, DurationMS: 4050},
						{TargetID: ctx.ActorID, TemplateID: oxBuffESelf, Stacks: 1, DurationMS: 4050},
					},
					Delayed: []DelayedAction{dashStep},
				}
			},
		})
		return res

	case 2:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		res := o.triggerCryLocked(ctx, startX, startY, now)
		o.readySlot = 2
		o.readyEpoch++
		rEpoch := o.readyEpoch

		res.Skills = append(res.Skills, SkillEvent{
			Template: oxSkillSpace,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:     2,
			SkillID:    oxSkillSpace,
			CooldownMS: 25000,
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 1000,
			RunEx: func(dctx *DelayedContext) ActionResult {
				o.mu.Lock()
				if o.dead || o.epoch != epoch || o.readyEpoch != rEpoch || o.readySlot != 2 {
					o.mu.Unlock()
					return ActionResult{}
				}
				o.readySlot = 0
				o.mu.Unlock()
				if dctx != nil && dctx.Controlled {
					return ActionResult{
						SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: oxSkillSpace}},
						Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: oxSkillSpace, CooldownMS: 5000}},
					}
				}
				cx, cy := startX, startY
				if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
					cx, cy = dctx.PosX, dctx.PosY
				}
				tx, ty := Aimed(cx, cy, destX, destY, 720, true)
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: oxSkillSpace}},
					Skills:     []SkillEvent{{Template: oxSkillSpace, StartX: cx, StartY: cy, DestX: tx, DestY: ty}},
					AreaHits: []AreaHitEvent{{
						Shape:       "rect",
						Template:    oxSkillSpace,
						StartX:      cx,
						StartY:      cy,
						DestX:       tx,
						DestY:       ty,
						Radius:      720,
						HalfWidth:   132,
						ExactCenter: true,
						School:      "physical",
						DamageMult:  3.57,
						OnHitBuffs:  []uint32{oxBuffSpaceStun},
						OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
							if len(hitTargets) == 0 {
								return ActionResult{}
							}
							var delayed []DelayedAction
							for _, tid := range hitTargets {
								if ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(tid, oxBuffSpaceStun, ctx.ActorID) {
									continue
								}
								dur := uint32(1500)
								if ctx.PreviewBuffDuration != nil {
									if d := ctx.PreviewBuffDuration(tid, oxBuffSpaceStun, 1500); d > 0 {
										dur = d
									}
								}
								targetID := tid
								delayed = append(delayed, DelayedAction{
									DelayMS:     int(dur),
									RunEvenDead: true,
									RunEx: func(dctx2 *DelayedContext) ActionResult {
										if dctx2 != nil && dctx2.IsTargetAlive != nil && !dctx2.IsTargetAlive(targetID) {
											return ActionResult{}
										}
										return ActionResult{
											Buffs: []BuffEvent{
												{TargetID: targetID, TemplateID: oxBuffSpaceSlow1, Stacks: 1, DurationMS: 2500},
												{TargetID: targetID, TemplateID: oxBuffSpaceSlow2, Stacks: 1, DurationMS: 2500},
											},
										}
									},
								})
							}
							return ActionResult{Delayed: delayed}
						},
					}},
				}
			},
		})
		return res

	case 10:
		if o.rCharges <= 0 {
			return ActionResult{}
		}
		o.rCharges--
		if o.rNextChargeAt == 0 {
			o.rNextChargeAt = now + oxScaleCD(6000, o.cdrPct)
		}

		res := o.triggerCryLocked(ctx, startX, startY, now)
		o.readySlot = 10
		o.readyEpoch++
		rEpoch := o.readyEpoch

		res.Skills = append(res.Skills, SkillEvent{
			Template: oxSkillR,
			StartX:   startX,
			StartY:   startY,
			DestX:    destX,
			DestY:    destY,
			Ready:    1,
		})
		res.Cooldowns = append(res.Cooldowns, CooldownEvent{
			SlotNo:       10,
			SkillID:      oxSkillR,
			CooldownMS:   3000,
			HasCount:     true,
			Count:        int8(o.rCharges),
			NextChargeMS: uint64(o.rNextChargeAt),
		})
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS: 300,
			RunEx: func(dctx *DelayedContext) ActionResult {
				o.mu.Lock()
				if o.dead || o.epoch != epoch || o.readyEpoch != rEpoch || o.readySlot != 10 {
					o.mu.Unlock()
					return ActionResult{}
				}
				o.readySlot = 0
				o.mu.Unlock()
				if dctx != nil && dctx.Controlled {
					return ActionResult{SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: oxSkillR}}}
				}
				cx, cy := startX, startY
				if dctx != nil && (dctx.PosX != 0 || dctx.PosY != 0) {
					cx, cy = dctx.PosX, dctx.PosY
				}
				return ActionResult{
					SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: oxSkillR}},
					Skills:     []SkillEvent{{Template: oxSkillR, StartX: cx, StartY: cy, DestX: cx, DestY: cy}},
					AreaHits: []AreaHitEvent{{
						Shape:        "circle",
						Template:     oxSkillR,
						StartX:       cx,
						StartY:       cy,
						DestX:        cx,
						DestY:        cy,
						Radius:       240,
						ExactCenter:  true,
						School:       "physical",
						DamageMult:   1.0,
						OnHitBuffs:   []uint32{oxBuffRStun},
						PushTargets:  true,
						PushDist:     72,
						PushRadial:   true,
						PushSpeed:    360,
						PushMoveType: 1,
						OnAreaHitTargets: func(hitTargets []uint32) ActionResult {
							if len(hitTargets) == 0 {
								return ActionResult{}
							}
							var delayed []DelayedAction
							for _, tid := range hitTargets {
								if ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(tid, oxBuffRStun, ctx.ActorID) {
									continue
								}
								dur := uint32(500)
								if ctx.PreviewBuffDuration != nil {
									if d := ctx.PreviewBuffDuration(tid, oxBuffRStun, 500); d > 0 {
										dur = d
									}
								}
								targetID := tid
								delayed = append(delayed, DelayedAction{
									DelayMS:     int(dur),
									RunEvenDead: true,
									RunEx: func(dctx2 *DelayedContext) ActionResult {
										if dctx2 != nil && dctx2.IsTargetAlive != nil && !dctx2.IsTargetAlive(targetID) {
											return ActionResult{}
										}
										return ActionResult{
											Buffs: []BuffEvent{
												{TargetID: targetID, TemplateID: oxBuffRDebuff1, Stacks: 1, DurationMS: 2000},
												{TargetID: targetID, TemplateID: oxBuffRDebuff2, Stacks: 1, DurationMS: 2000},
												{TargetID: targetID, TemplateID: oxBuffRDebuff3, Stacks: 1, DurationMS: 2000},
											},
										}
									},
								})
							}
							return ActionResult{Delayed: delayed}
						},
					}},
				}
			},
		})
		return res
	}

	return ActionResult{}
}
