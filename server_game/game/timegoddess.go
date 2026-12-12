package game

import (
	"math"
	"sync"
	"time"
)

const (
	tgTankID uint32 = 10000113

	tgBasicAttack uint32 = 389100
	tgBuffReload  uint32 = 389121

	tgSkillE     uint32 = 389201
	tgBuffESleep uint32 = 389202
	tgBuffEDeb   uint32 = 389203

	tgSkillSpace  uint32 = 389301
	tgBuffSpMark  uint32 = 389301
	tgBuffSpDone  uint32 = 389302
	tgBuffSpSelf  uint32 = 389304
	tgBuffSpMark2 uint32 = 389305

	tgSkillR      uint32 = 389401
	tgObjGuardian uint32 = 389401
)

func init() {
	RegisterTankBehavior(tgTankID, func() ActorBehavior {
		return &TimeGoddessBehavior{}
	})
}

type tgSpaceSnap struct {
	actorID uint32
	hp      int32
}

// TimeGoddessBehavior implements Nữ Thần Thời Gian (10000113) matching timegoddess_actions.py.
type TimeGoddessBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch       uint64
	mp          int32
	combatUntil int64
	nextRegenAt int64

	reloading   bool
	reloadEndAt int64

	basicStartX int16
	basicStartY int16

	guardianActive bool
	guardianObjID  uint32
	guardianPosX   int16
	guardianPosY   int16
	guardianNextAt int64
	guardianEndAt  int64
}

func (t *TimeGoddessBehavior) maxMP(ctx *ActorContext) int32 {
	if ctx != nil && ctx.Config != nil && ctx.Config.MP > 0 {
		return ctx.Config.MP
	}
	return 100
}

func (t *TimeGoddessBehavior) currentMP(ctx *ActorContext) int32 {
	if ctx != nil && ctx.HasMP {
		return ctx.MP
	}
	return t.mp
}

func (t *TimeGoddessBehavior) OnSpawn(ctx *ActorContext) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now().UnixMilli()
	t.epoch++
	t.mp = t.maxMP(ctx)
	t.combatUntil = now
	t.nextRegenAt = now + 500
	t.reloading = false
	t.reloadEndAt = 0
}

func (t *TimeGoddessBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	t.mu.Lock()
	maxMP := t.maxMP(ctx)
	t.mp = maxMP
	t.reloading = false
	t.reloadEndAt = 0
	t.mu.Unlock()
	return ActionResult{
		MPGain: maxMP,
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: tgBuffReload},
		},
	}
}

func (t *TimeGoddessBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if damage > 0 {
		t.mu.Lock()
		t.combatUntil = time.Now().UnixMilli() + 4000
		t.mu.Unlock()
	}
	return ActionResult{}
}

func (t *TimeGoddessBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	t.mu.Lock()
	defer t.mu.Unlock()

	var res ActionResult
	maxMP := t.maxMP(ctx)

	if t.reloading && nowMs >= t.reloadEndAt {
		t.reloading = false
		t.reloadEndAt = 0
		cur := t.currentMP(ctx)
		gain := maxMP - cur
		if gain < 0 {
			gain = 0
		}
		t.mp = maxMP
		res.MPGain += gain
		res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, TemplateID: tgBuffReload})
	} else if !t.reloading && nowMs >= t.combatUntil && nowMs >= t.nextRegenAt {
		t.nextRegenAt = nowMs + 500
		cur := t.currentMP(ctx)
		if cur < maxMP {
			gain := int32(10)
			if cur+gain > maxMP {
				gain = maxMP - cur
			}
			t.mp = cur + gain
			res.MPGain += gain
		}
	}

	if t.guardianActive {
		if t.guardianObjID != 0 && ctx.NPCs != nil {
			alive := false
			for _, npc := range ctx.NPCs {
				if npc.ID == t.guardianObjID && npc.Alive {
					alive = true
					break
				}
			}
			if !alive {
				t.guardianActive = false
				t.guardianObjID = 0
			}
		}
		if t.guardianActive && nowMs >= t.guardianNextAt {
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:        "circle",
				Template:     tgObjGuardian,
				StartX:       t.guardianPosX,
				StartY:       t.guardianPosY,
				DestX:        t.guardianPosX,
				DestY:        t.guardianPosY,
				Radius:       300,
				ExactCenter:  true,
				NoDamage:     true,
				School:       "energy",
				AllyHealMult: 0.75,
			})
			if nowMs >= t.guardianEndAt {
				t.guardianActive = false
				t.guardianObjID = 0
			} else {
				t.guardianNextAt = nowMs + 1000
			}
		}
	}

	return res
}

func (t *TimeGoddessBehavior) basicImpactArea(ctx *ActorContext, impactX, impactY int16) ActionResult {
	t.mu.Lock()
	sx, sy := t.basicStartX, t.basicStartY
	t.mu.Unlock()
	if sx == 0 && sy == 0 {
		sx, sy = ctx.PosX, ctx.PosY
	}
	dist := math.Min(720, math.Hypot(float64(impactX-sx), float64(impactY-sy)))
	factor := 0.5 + dist/1440.0
	return ActionResult{
		AreaHits: []AreaHitEvent{{
			Shape:                 "circle",
			Template:              tgBasicAttack,
			StartX:                impactX,
			StartY:                impactY,
			DestX:                 impactX,
			DestY:                 impactY,
			Radius:                144,
			ExactCenter:           true,
			School:                "energy",
			DamageMult:            factor,
			AllyHealMult:          1.0,
			Basic:                 true,
			IgnoreArmor:           dist >= 720,
			BlockedByDynamicWater: true,
		}},
	}
}

func (t *TimeGoddessBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == tgSkillE {
		return ActionResult{
			Buffs: []BuffEvent{
				{TargetID: targetID, TemplateID: tgBuffESleep, Stacks: 1, DurationMS: 4000},
				{TargetID: targetID, TemplateID: tgBuffEDeb, Stacks: 1, DurationMS: 4000},
			},
		}
	}
	if template == tgBasicAttack {
		tx, ty := ctx.HitX, ctx.HitY
		if tx == 0 && ty == 0 {
			tx, ty = ctx.TargetX, ctx.TargetY
		}
		if tx == 0 && ty == 0 {
			tx, ty = ctx.PosX, ctx.PosY
		}
		return t.basicImpactArea(ctx, tx, ty)
	}
	return ActionResult{}
}

func (t *TimeGoddessBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	now := time.Now().UnixMilli()
	epoch := t.epoch
	startX, startY := ctx.PosX, ctx.PosY

	switch slotNo {
	case 0:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		cur := t.currentMP(ctx)
		if t.reloading || cur < 20 {
			return ActionResult{}
		}
		t.combatUntil = now + 4000
		t.mp = cur - 20
		if t.mp < 0 {
			t.mp = 0
		}
		t.basicStartX = startX
		t.basicStartY = startY
		tx, ty := Aimed(startX, startY, destX, destY, 720, false)
		fireCD := ctx.FireIntervalMS
		if fireCD <= 0 {
			fireCD = 1000
		}
		res := ActionResult{
			MPGain:    -20,
			Cooldowns: []CooldownEvent{{SlotNo: 0, SkillID: tgBasicAttack, CooldownMS: fireCD}},
			Fires: []FireEvent{{
				Template:         tgBasicAttack,
				StartX:           startX,
				StartY:           startY,
				DestX:            tx,
				DestY:            ty,
				Speed:            1440,
				DamageMult:       0,
				SkipDirectDamage: true,
				School:           "energy",
				Basic:            true,
				ThroughWalls:     true,
				ExplodeOnExpire:  true,
			}},
		}
		if t.mp == 0 {
			t.reloading = true
			t.reloadEndAt = now + 1000
			res.Buffs = append(res.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: tgBuffReload, Stacks: 1, DurationMS: 1000})
		}
		return res

	case 1:
		if startX == destX && startY == destY {
			return ActionResult{}
		}
		t.combatUntil = now + 4000
		tx, ty := Aimed(startX, startY, destX, destY, 720, false)
		return ActionResult{
			Cooldowns: []CooldownEvent{{SlotNo: 1, SkillID: tgSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:     tgSkillE,
				StartX:       startX,
				StartY:       startY,
				DestX:        tx,
				DestY:        ty,
				Speed:        800,
				DamageMult:   1.75,
				School:       "energy",
				ThroughWalls: true,
			}},
		}

	case 2:
		t.combatUntil = now + 4000
		rx, ry := destX, destY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
			rx, ry = Aimed(startX, startY, destX, destY, 480, true)
		}
		res := ActionResult{
			Skills:    []SkillEvent{{Template: tgSkillSpace, StartX: startX, StartY: startY, DestX: rx, DestY: ry}},
			Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: tgSkillSpace, CooldownMS: 30000}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: tgBuffSpSelf, Stacks: 1, DurationMS: 4000},
			},
		}

		var snaps []tgSpaceSnap
		if len(ctx.Actors) > 0 {
			for _, a := range ctx.Actors {
				if !a.Alive || a.Camp != ctx.Camp {
					continue
				}
				if math.Hypot(float64(a.X-rx), float64(a.Y-ry)) > 300 {
					continue
				}
				res.Buffs = append(res.Buffs,
					BuffEvent{TargetID: a.ID, TemplateID: tgBuffSpMark, Stacks: 1, DurationMS: 2200},
					BuffEvent{TargetID: a.ID, TemplateID: tgBuffSpMark2, Stacks: 1, DurationMS: 2200},
				)
				if a.TankID != 10000104 && a.TankID != 10000060 {
					if a.ID == ctx.ActorID {
						maxMP := t.maxMP(ctx)
						cur := t.currentMP(ctx)
						gain := maxMP - cur
						if gain < 0 {
							gain = 0
						}
						t.mp = maxMP
						res.MPGain += gain
					} else {
						res.TargetMPs = append(res.TargetMPs, TargetMPEvent{TargetID: a.ID, Delta: 100})
					}
				}
				snaps = append(snaps, tgSpaceSnap{actorID: a.ID, hp: a.HP})
			}
		} else if math.Hypot(float64(startX-rx), float64(startY-ry)) <= 300 {
			maxMP := t.maxMP(ctx)
			cur := t.currentMP(ctx)
			gain := maxMP - cur
			if gain < 0 {
				gain = 0
			}
			t.mp = maxMP
			res.MPGain += gain
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: ctx.ActorID, TemplateID: tgBuffSpMark, Stacks: 1, DurationMS: 2200},
				BuffEvent{TargetID: ctx.ActorID, TemplateID: tgBuffSpMark2, Stacks: 1, DurationMS: 2200},
			)
			snaps = append(snaps, tgSpaceSnap{actorID: ctx.ActorID, hp: ctx.HP})
		}

		if len(snaps) > 0 {
			res.Delayed = []DelayedAction{{
				DelayMS: 2000,
				RunEx: func(dctx *DelayedContext) ActionResult {
					t.mu.Lock()
					valid := t.epoch == epoch
					t.mu.Unlock()
					if !valid {
						return ActionResult{}
					}
					var dr ActionResult
					for _, s := range snaps {
						alive := true
						if dctx != nil && dctx.IsTargetAlive != nil {
							alive = dctx.IsTargetAlive(s.actorID)
						} else if dctx != nil && len(dctx.Actors) > 0 {
							alive = false
							for _, a := range dctx.Actors {
								if a.ID == s.actorID && a.Alive {
									alive = true
									break
								}
							}
						}
						if !alive {
							continue
						}
						if dctx != nil && dctx.HasBuffFrom != nil && !dctx.HasBuffFrom(s.actorID, tgBuffSpMark, ctx.ActorID) {
							continue
						}
						dr.Buffs = append(dr.Buffs,
							BuffEvent{Remove: true, TargetID: s.actorID, TemplateID: tgBuffSpMark},
							BuffEvent{Remove: true, TargetID: s.actorID, TemplateID: tgBuffSpMark2},
							BuffEvent{TargetID: s.actorID, TemplateID: tgBuffSpDone, Stacks: 1, DurationMS: 850},
						)
						if s.hp > 0 {
							if s.actorID == ctx.ActorID {
								dr.SetSelfHP = s.hp
							} else {
								dr.TargetSetHPs = append(dr.TargetSetHPs, SetHPEvent{TargetID: s.actorID, HP: s.hp})
							}
						}
					}
					return dr
				},
			}}
		}
		return res

	case 10:
		t.combatUntil = now + 4000
		gx, gy := destX, destY
		if math.Hypot(float64(destX-startX), float64(destY-startY)) > 480 {
			gx, gy = Aimed(startX, startY, destX, destY, 480, true)
		}
		t.guardianActive = true
		t.guardianObjID = 0
		t.guardianPosX = gx
		t.guardianPosY = gy
		t.guardianNextAt = now + 1000
		t.guardianEndAt = now + 12000

		spawnHP := int32(1000)
		if ctx.MaxHP > 0 {
			spawnHP = int32(math.Round(float64(ctx.MaxHP) * 0.5))
			if spawnHP < 1 {
				spawnHP = 1
			}
		}
		var spawnArmor, spawnEnergyArmor int32
		if ctx.Config != nil {
			spawnArmor = int32(math.Round(ctx.Config.Combat.Armor))
			spawnEnergyArmor = spawnArmor
		}

		return ActionResult{
			Skills:    []SkillEvent{{Template: tgSkillR, StartX: startX, StartY: startY, DestX: gx, DestY: gy}},
			Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: tgSkillR, CooldownMS: 8000}},
			Objects: []ObjectEvent{{
				Template:         tgObjGuardian,
				PosX:             gx,
				PosY:             gy,
				Camp:             ctx.Camp,
				OwnerID:          ctx.ActorID,
				RegisterNPC:      true,
				SpawnHP:          spawnHP,
				SpawnMaxHP:       spawnHP,
				SpawnArmor:       spawnArmor,
				SpawnEnergyArmor: spawnEnergyArmor,
				LifeMS:           12000,
				DestroyOnExpire:  true,
				OnSpawned: func(objID uint32) {
					t.mu.Lock()
					t.guardianObjID = objID
					t.mu.Unlock()
				},
			}},
		}
	}

	return ActionResult{}
}
