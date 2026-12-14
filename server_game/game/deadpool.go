package game

import (
	"math"
	"sync"
	"time"
)

const (
	dpTankID uint32 = 10000070

	dpBasicAttack uint32 = 344100
	dpSkillE1     uint32 = 344201
	dpSkillE2     uint32 = 344202
	dpSkillSpace  uint32 = 344301
	dpSkillR      uint32 = 344101

	dpBuffRescueWindow uint32 = 344101
	dpBuffRebirthImm   uint32 = 344103
	dpBuffRebirthHide  uint32 = 344104
	dpBuffRebirthFX    uint32 = 344106
	dpObjRebirth       uint32 = 344107
	dpBuffUnstoppable  uint32 = 344108
	dpBuffRebirthSpd   uint32 = 344109
	dpBuffRebirthDR    uint32 = 344110
	dpBuffStackRespawn uint32 = 344111
	dpBuffStackATK     uint32 = 344112
	dpBuffStackDR      uint32 = 344113

	dpBuffESpeed      uint32 = 344204
	dpBuffEHitFX      uint32 = 344205
	dpBuffEPass       uint32 = 344206
	dpBuffEWeaken     uint32 = 344207
	dpBuffEMark       uint32 = 344211
	dpBuffESwap       uint32 = 344212
	dpBuffPushTrack   uint32 = 344303
	dpBuffPushCollide uint32 = 344305
	dpBuffPushWall    uint32 = 344307
)

func init() {
	RegisterTankBehavior(dpTankID, func() ActorBehavior {
		return &DeadpoolBehavior{}
	})
}

// DeadpoolBehavior implements Deadpool (10000070) matching deadpool_actions.py and garage.json.
type DeadpoolBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	epoch             uint64
	spaceEpoch        uint64
	markTargetID      uint32
	markIsNPC         bool
	markUntilMS       int64
	recastReady       bool
	recastToken       uint64
	rescueWindowUntil int64
	rebirthActive     bool
	rebirthUntilMS    int64
	rebirthStacks     uint8
}

// IsMoveLocked implements MoveLockable so movement packets are ignored during the 1000ms R vanish.
func (d *DeadpoolBehavior) IsMoveLocked(nowMS int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.rebirthActive && nowMS < d.rebirthUntilMS
}

func dpTargetSnapshot(actors, npcs []ActorPosSnapshot, id uint32, isNPC bool) (int16, int16, bool, bool) {
	list := actors
	if isNPC {
		list = npcs
	}
	for _, a := range list {
		if a.ID == id {
			return a.X, a.Y, a.Alive, true
		}
	}
	return 0, 0, false, false
}

func (d *DeadpoolBehavior) restoreE1ResultLocked(actorID uint32, stopE2 bool) ActionResult {
	d.markTargetID = 0
	d.markIsNPC = false
	d.markUntilMS = 0
	d.recastReady = false
	res := ActionResult{
		Buffs: []BuffEvent{{
			Remove:   true,
			TargetID: actorID,
			InstID:   dpBuffESwap,
		}},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:           1,
			SkillID:          dpSkillE1,
			PreserveCooldown: true,
		}},
	}
	if stopE2 {
		res.SkillStops = []SkillStopEvent{{CasterID: actorID, SkillID: dpSkillE2}}
	}
	return res
}

func (d *DeadpoolBehavior) OnSpawn(ctx *ActorContext) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.epoch++
	d.spaceEpoch++
	d.markTargetID = 0
	d.markIsNPC = false
	d.markUntilMS = 0
	d.recastReady = false
	d.recastToken = 0
	d.rescueWindowUntil = 0
	d.rebirthActive = false
	d.rebirthUntilMS = 0
	d.rebirthStacks = 0
}

func (d *DeadpoolBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now().UnixMilli()
	if d.rebirthActive && now < d.rebirthUntilMS {
		return ActionResult{}
	}
	isE2 := slotNo == 1 && d.markTargetID != 0 && now < d.markUntilMS
	if ctx.SlotOnCD && !isE2 {
		return ActionResult{}
	}

	switch slotNo {
	case 0:
		if d.recastReady {
			return ActionResult{}
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 336, false)
		return ActionResult{
			Fires: []FireEvent{{
				Template:   dpBasicAttack,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      560,
				DamageMult: 1.0,
				School:     "physical",
				Basic:      true,
			}},
		}

	case 1:
		if isE2 {
			if ctx.Stunned || d.recastReady {
				return ActionResult{}
			}
			markTarget := d.markTargetID
			markIsNPC := d.markIsNPC

			tx, ty, tAlive, tFound := dpTargetSnapshot(ctx.Actors, ctx.NPCs, markTarget, markIsNPC)
			if !markIsNPC {
				if (ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(markTarget)) || (tFound && !tAlive) || (ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(markTarget, dpBuffEMark, ctx.ActorID)) {
					return d.restoreE1ResultLocked(ctx.ActorID, false)
				}
				if ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(markTarget) {
					return ActionResult{}
				}
			} else if len(ctx.NPCs) > 0 && (!tFound || !tAlive) {
				return d.restoreE1ResultLocked(ctx.ActorID, false)
			}

			if !tFound {
				tx, ty = destX, destY
				if tx == 0 && ty == 0 {
					tx, ty = ctx.PosX, ctx.PosY
				}
			}
			if (tFound || len(ctx.Actors) == 0 && (tx != ctx.PosX || ty != ctx.PosY)) &&
				math.Hypot(float64(tx-ctx.PosX), float64(ty-ctx.PosY)) > 600 {
				return ActionResult{}
			}

			d.recastReady = true
			d.recastToken++
			tok := d.recastToken
			ep := d.epoch
			fallbackAimX, fallbackAimY := tx, ty

			execE2 := func(dctx *DelayedContext) ActionResult {
				d.mu.Lock()
				defer d.mu.Unlock()
				if d.epoch != ep || d.recastToken != tok || d.markTargetID != markTarget {
					return ActionResult{}
				}
				if dctx.Controlled || dctx.Stunned || dctx.SelfExiled || (dctx.CanCastSlot != nil && !dctx.CanCastSlot(1)) {
					return d.restoreE1ResultLocked(ctx.ActorID, true)
				}

				ltx, lty, lAlive, lFound := dpTargetSnapshot(dctx.Actors, dctx.NPCs, markTarget, markIsNPC)
				if !markIsNPC {
					if (dctx.IsTargetAlive != nil && !dctx.IsTargetAlive(markTarget)) ||
						(lFound && !lAlive) ||
						(dctx.IsTargetInStasis != nil && dctx.IsTargetInStasis(markTarget)) ||
						(dctx.HasBuffFrom != nil && !dctx.HasBuffFrom(markTarget, dpBuffEMark, ctx.ActorID)) {
						return d.restoreE1ResultLocked(ctx.ActorID, true)
					}
				} else if len(dctx.NPCs) > 0 && (!lFound || !lAlive) {
					return d.restoreE1ResultLocked(ctx.ActorID, true)
				}

				aimX, aimY := fallbackAimX, fallbackAimY
				if lFound {
					aimX, aimY = ltx, lty
				}
				if math.Hypot(float64(aimX-dctx.PosX), float64(aimY-dctx.PosY)) > 600 {
					return d.restoreE1ResultLocked(ctx.ActorID, true)
				}

				d.markTargetID = 0
				d.markIsNPC = false
				d.markUntilMS = 0
				d.recastReady = false
				landX, landY := ClearTankLanding(dctx.DashWalls, dctx.PosX, dctx.PosY, aimX, aimY, dctx.Bounds)
				buffs := []BuffEvent{
					{Remove: true, TargetID: ctx.ActorID, InstID: dpBuffESwap},
					{Remove: true, TargetID: markTarget, InstID: dpBuffEMark},
					{TargetID: ctx.ActorID, TemplateID: dpBuffESpeed, InstID: dpBuffESpeed, Stacks: 1, DurationMS: 2000},
					{TargetID: ctx.ActorID, TemplateID: dpBuffEPass, InstID: dpBuffEPass, Stacks: 1, DurationMS: 2000},
				}
				if markIsNPC {
					buffs = append(buffs, BuffEvent{TargetID: markTarget, TemplateID: dpBuffEHitFX, InstID: dpBuffEHitFX, Stacks: 1, DurationMS: 500})
				}
				return ActionResult{
					Moves: []MoveEvent{{
						TargetID: 0,
						DestX:    landX,
						DestY:    landY,
						Speed:    0,
						MoveType: 5,
					}},
					Skills: []SkillEvent{{
						Template: dpSkillE2,
						TargetID: markTarget,
						StartX:   dctx.PosX,
						StartY:   dctx.PosY,
						DestX:    landX,
						DestY:    landY,
					}},
					AreaHits: []AreaHitEvent{{
						Shape:            "target",
						Template:         dpSkillE2,
						TargetID:         markTarget,
						TargetMissingPct: 0.25,
						School:           "true",
						OnHitBuffs:       []uint32{dpBuffEHitFX, dpBuffEWeaken},
						RemoveOnHitBuffs: []uint32{dpBuffEMark},
					}},
					Buffs: buffs,
					SlotSwaps: []SlotSwapEvent{{
						SlotNo:           1,
						SkillID:          dpSkillE1,
						PreserveCooldown: true,
					}},
				}
			}

			return ActionResult{
				BypassCooldown: true,
				BypassMPCost:   true,
				Skills: []SkillEvent{{
					Template: dpSkillE2,
					TargetID: markTarget,
					StartX:   ctx.PosX,
					StartY:   ctx.PosY,
					DestX:    tx,
					DestY:    ty,
					Ready:    1,
				}},
				Delayed: []DelayedAction{{
					DelayMS: 50,
					RunEx:   execE2,
					Run: func() ActionResult {
						return execE2(&DelayedContext{
							PosX:             ctx.PosX,
							PosY:             ctx.PosY,
							DashWalls:        ctx.Walls,
							Bounds:           ctx.Bounds,
							HasBuffFrom:      ctx.HasBuffFrom,
							IsTargetAlive:    ctx.IsTargetAlive,
							IsTargetInStasis: ctx.IsTargetInStasis,
							CanCastSlot:      ctx.CanCastSlot,
							Actors:           ctx.Actors,
							NPCs:             ctx.NPCs,
						})
					},
				}},
			}
		}

		// E1 (344201): fixed 600px through-walls projectile that pierces structures/boxes/turrets and hits only enemy tanks or combat monsters
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 600, true)
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dpSkillE1,
				CooldownMS: 6000,
			}},
			Fires: []FireEvent{{
				Template:             dpSkillE1,
				StartX:               ctx.PosX,
				StartY:               ctx.PosY,
				DestX:                tx,
				DestY:                ty,
				Speed:                1000,
				DamageMult:           1.85,
				School:               "physical",
				ThroughWalls:         true,
				OnlyEnemyAndMonsters: true,
			}},
		}

	case 2:
		// Space (344301): Red Twin Blades — 3.58x physical + 480px knockback at 720px/s (requires opposing tank within 168px)
		if targetID == 0 {
			if nid, _, _, ok := ctx.NearestEnemy(ctx.PosX, ctx.PosY, 168); ok {
				targetID = nid
			}
		}
		if targetID == 0 {
			return ActionResult{}
		}
		tStartX, tStartY := destX, destY
		if len(ctx.Actors) > 0 {
			valid := false
			for _, a := range ctx.Actors {
				if a.ID == targetID {
					if a.Alive && a.ID != ctx.ActorID && a.Camp != ctx.Camp && !a.Untargetable &&
						math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 168 {
						tStartX, tStartY = a.X, a.Y
						valid = true
					}
					break
				}
			}
			if !valid {
				return ActionResult{}
			}
		}
		if tStartX == ctx.PosX && tStartY == ctx.PosY {
			if destX != ctx.PosX || destY != ctx.PosY {
				tStartX, tStartY = destX, destY
			} else {
				tStartX, tStartY = ctx.PosX+1, ctx.PosY
			}
		}
		dx, dy := float64(tStartX-ctx.PosX), float64(tStartY-ctx.PosY)
		rawPushX := tStartX + int16(math.Round(480.0*dx/math.Hypot(dx, dy)))
		rawPushY := tStartY + int16(math.Round(480.0*dy/math.Hypot(dx, dy)))
		clippedX, clippedY := ClipTankMotion(ctx.Walls, tStartX, tStartY, rawPushX, rawPushY, ctx.Bounds)
		hitWall := clippedX != rawPushX || clippedY != rawPushY
		dist := math.Hypot(float64(clippedX-tStartX), float64(clippedY-tStartY))
		pushDurMS := int(math.Round(dist * 1000.0 / 720.0))
		if pushDurMS < 40 {
			pushDurMS = 40
		}
		spEp := d.spaceEpoch

		hitEv := AreaHitEvent{
			Shape:        "circle",
			Template:     dpSkillSpace,
			TargetID:     targetID,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        ctx.PosX,
			DestY:        ctx.PosY,
			Radius:       168,
			School:       "physical",
			DamageMult:   3.58,
			PushTargets:  true,
			PushDist:     480,
			PushRadial:   true,
			PushSpeed:    720,
			PushMoveType: 1,
			PushBuff:     dpBuffPushTrack,
		}

		res := ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dpSkillSpace,
				CooldownMS: 15000,
			}},
			Skills: []SkillEvent{{
				Template: dpSkillSpace,
				TargetID: targetID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    destX,
				DestY:    destY,
			}},
			AreaHits: []AreaHitEvent{hitEv},
		}

		// Secondary collision along push path + wall slam at end (only while push track buff 344303 is active)
		collideSet := map[uint32]bool{targetID: true}
		execCollide := func(dctx *DelayedContext) ActionResult {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.spaceEpoch != spEp {
				return ActionResult{}
			}
			if dctx != nil {
				if (dctx.IsTargetAlive != nil && !dctx.IsTargetAlive(targetID)) ||
					(dctx.IsTargetInStasis != nil && dctx.IsTargetInStasis(targetID)) ||
					(dctx.HasBuffFrom != nil && !dctx.HasBuffFrom(targetID, dpBuffPushTrack, ctx.ActorID)) {
					return ActionResult{}
				}
			}
			area := AreaHitEvent{
				Shape:      "rect",
				Template:   dpSkillSpace,
				StartX:     tStartX,
				StartY:     tStartY,
				DestX:      clippedX,
				DestY:      clippedY,
				Radius:     dist,
				HalfWidth:  72,
				School:     "physical",
				DamageMult: 2.32, // garage.json 344301: 232% on secondary enemy collision
				HitSet:     collideSet,
				OnHitBuffs: []uint32{dpBuffPushCollide},
			}
			area.OnAreaHitTargets = func(hitTargets []uint32) ActionResult {
				if len(hitTargets) == 0 {
					return ActionResult{}
				}
				if dctx != nil {
					if (dctx.IsTargetAlive != nil && !dctx.IsTargetAlive(targetID)) ||
						(dctx.IsTargetInStasis != nil && dctx.IsTargetInStasis(targetID)) ||
						(dctx.HasBuffFrom != nil && !dctx.HasBuffFrom(targetID, dpBuffPushTrack, ctx.ActorID)) {
						return ActionResult{}
					}
				}
				return ActionResult{
					AreaHits: []AreaHitEvent{{
						Shape:      "target",
						Template:   dpSkillSpace,
						TargetID:   targetID,
						School:     "physical",
						DamageMult: 2.5 * float64(len(hitTargets)),
						OnHitBuffs: []uint32{dpBuffPushWall},
					}},
				}
			}
			return ActionResult{AreaHits: []AreaHitEvent{area}}
		}
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS:     pushDurMS / 2,
			RunEvenDead: true,
			RunEx:       execCollide,
			Run: func() ActionResult {
				return execCollide(nil)
			},
		})
		execEnd := func(dctx *DelayedContext) ActionResult {
			d.mu.Lock()
			defer d.mu.Unlock()
			if d.spaceEpoch != spEp {
				return ActionResult{}
			}
			if dctx != nil {
				if (dctx.IsTargetAlive != nil && !dctx.IsTargetAlive(targetID)) ||
					(dctx.IsTargetInStasis != nil && dctx.IsTargetInStasis(targetID)) ||
					(dctx.HasBuffFrom != nil && !dctx.HasBuffFrom(targetID, dpBuffPushTrack, ctx.ActorID)) {
					return ActionResult{}
				}
			}
			out := ActionResult{
				Buffs: []BuffEvent{{Remove: true, TargetID: targetID, TemplateID: dpBuffPushTrack, InstID: dpBuffPushTrack}},
			}
			if hitWall {
				out.AreaHits = []AreaHitEvent{{
					Shape:      "target",
					Template:   dpSkillSpace,
					TargetID:   targetID,
					School:     "physical",
					DamageMult: 2.5,
					OnHitBuffs: []uint32{dpBuffPushWall},
				}}
			}
			return out
		}
		res.Delayed = append(res.Delayed, DelayedAction{
			DelayMS:     pushDurMS,
			RunEvenDead: true,
			RunEx:       execEnd,
			Run: func() ActionResult {
				return execEnd(nil)
			},
		})
		return res

	case 3, 10:
		// R (344101): Healing Factor rescue window (2000ms)
		d.rescueWindowUntil = now + 2000
		return ActionResult{
			Cooldowns: []CooldownEvent{{
				SlotNo:     slotNo,
				SkillID:    dpSkillR,
				CooldownMS: 8000,
			}},
			Skills: []SkillEvent{{
				Template: dpSkillR,
				TargetID: ctx.ActorID,
				StartX:   ctx.PosX,
				StartY:   ctx.PosY,
				DestX:    ctx.PosX,
				DestY:    ctx.PosY,
			}},
			Buffs: []BuffEvent{{
				TargetID:   ctx.ActorID,
				TemplateID: dpBuffRescueWindow,
				InstID:     dpBuffRescueWindow,
				Stacks:     1,
				DurationMS: 2000,
			}},
		}
	}

	return ActionResult{}
}

func (d *DeadpoolBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template != dpSkillE1 || targetID == 0 || (ctx != nil && ctx.AttackerDead) {
		return ActionResult{}
	}
	if ctx != nil && ctx.NonTankTarget && !ctx.NonTankMonster {
		return ActionResult{}
	}
	isMonster := ctx != nil && ctx.NonTankMonster
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now().UnixMilli()
	d.markTargetID = targetID
	d.markIsNPC = isMonster
	d.markUntilMS = now + 6000
	return ActionResult{
		Buffs: []BuffEvent{
			{TargetID: targetID, TemplateID: dpBuffEMark, InstID: dpBuffEMark, Stacks: 1, DurationMS: 6000},
			{TargetID: ctx.ActorID, TemplateID: dpBuffESwap, InstID: dpBuffESwap, Stacks: 1, DurationMS: 6000},
		},
		SlotSwaps: []SlotSwapEvent{{
			SlotNo:             1,
			SkillID:            dpSkillE2,
			CooldownMS:         0,
			KeepServerCooldown: true,
		}},
	}
}

func (d *DeadpoolBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	if ctx == nil {
		return ActionResult{}
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	if ctx.Killed && !ctx.Rescued {
		wasMark := d.markTargetID != 0
		wasRecast := d.recastReady
		d.epoch++
		d.markTargetID = 0
		d.markIsNPC = false
		d.markUntilMS = 0
		d.recastReady = false
		d.rescueWindowUntil = 0
		d.rebirthActive = false
		d.rebirthStacks = 0
		var res ActionResult
		if wasMark {
			res.Buffs = append(res.Buffs, BuffEvent{Remove: true, TargetID: ctx.ActorID, InstID: dpBuffESwap})
			res.SlotSwaps = append(res.SlotSwaps, SlotSwapEvent{SlotNo: 1, SkillID: dpSkillE1, PreserveCooldown: true})
		}
		if wasRecast {
			res.SkillStops = append(res.SkillStops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: dpSkillE2})
		}
		return res
	}
	if (ctx.Controlled || ctx.Stunned || ctx.Silenced || ctx.SelfExiled) && d.recastReady {
		return d.restoreE1ResultLocked(ctx.ActorID, true)
	}
	if !ctx.Rescued || d.rebirthActive {
		return ActionResult{}
	}
	now := time.Now().UnixMilli()
	d.rescueWindowUntil = 0
	d.rebirthActive = true
	d.rebirthUntilMS = now + 1000
	d.epoch++
	ep := d.epoch

	var stops []SkillStopEvent
	if d.recastReady {
		d.recastReady = false
		stops = append(stops, SkillStopEvent{CasterID: ctx.ActorID, SkillID: dpSkillE2})
	}

	execRevive := func(dctx *DelayedContext) ActionResult {
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.epoch != ep || !d.rebirthActive {
			return ActionResult{}
		}
		d.rebirthActive = false
		if d.rebirthStacks < 3 {
			d.rebirthStacks++
		}
		st := d.rebirthStacks
		posX, posY := ctx.PosX, ctx.PosY
		if dctx != nil {
			posX, posY = dctx.PosX, dctx.PosY
		}
		return ActionResult{
			CleanseCC:      true,
			HealSelfMaxPct: 0.50,
			Buffs: []BuffEvent{
				{Remove: true, TargetID: ctx.ActorID, TemplateID: dpBuffRebirthImm, InstID: dpBuffRebirthImm, PreAreaHit: true},
				{Remove: true, TargetID: ctx.ActorID, TemplateID: dpBuffRebirthHide, InstID: dpBuffRebirthHide, PreAreaHit: true},
				{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthFX, InstID: dpBuffRebirthFX, Stacks: 1, DurationMS: 2000},
				{TargetID: ctx.ActorID, TemplateID: dpBuffUnstoppable, InstID: dpBuffUnstoppable, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthSpd, InstID: dpBuffRebirthSpd, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthDR, InstID: dpBuffRebirthDR, Stacks: 1, DurationMS: 4000},
				{TargetID: ctx.ActorID, TemplateID: dpBuffStackRespawn, InstID: dpBuffStackRespawn, Stacks: st, DurationMS: 0},
				{TargetID: ctx.ActorID, TemplateID: dpBuffStackATK, InstID: dpBuffStackATK, Stacks: st, DurationMS: 0},
				{TargetID: ctx.ActorID, TemplateID: dpBuffStackDR, InstID: dpBuffStackDR, Stacks: st, DurationMS: 0},
			},
			Objects: []ObjectEvent{{
				Template:        dpObjRebirth,
				PosX:            posX,
				PosY:            posY,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          1000,
				DestroyOnExpire: true,
			}},
		}
	}

	return ActionResult{
		ImmuneMS:   1000,
		CleanseCC:  true,
		SkillStops: stops,
		Moves: []MoveEvent{{
			TargetID: 0,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Speed:    0,
			MoveType: 5,
		}},
		Buffs: []BuffEvent{
			{Remove: true, TargetID: ctx.ActorID, TemplateID: dpBuffRescueWindow, InstID: dpBuffRescueWindow},
			{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthImm, InstID: dpBuffRebirthImm, Stacks: 1, DurationMS: 1000},
			{TargetID: ctx.ActorID, TemplateID: dpBuffRebirthHide, InstID: dpBuffRebirthHide, Stacks: 1, DurationMS: 1000},
		},
		Delayed: []DelayedAction{{
			DelayMS: 1000,
			RunEx:   execRevive,
			Run: func() ActionResult {
				return execRevive(nil)
			},
		}},
	}
}

func (d *DeadpoolBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.recastReady && ctx != nil && (ctx.Controlled || ctx.Stunned || ctx.Silenced || ctx.SelfExiled) {
		return d.restoreE1ResultLocked(ctx.ActorID, true)
	}
	if d.markTargetID != 0 {
		expired := nowMs >= d.markUntilMS
		if !expired && ctx != nil {
			if !d.markIsNPC {
				if (ctx.IsTargetAlive != nil && !ctx.IsTargetAlive(d.markTargetID)) ||
					(!d.recastReady && ctx.HasBuffFrom != nil && !ctx.HasBuffFrom(d.markTargetID, dpBuffEMark, ctx.ActorID)) {
					expired = true
				}
			} else if len(ctx.NPCs) > 0 {
				_, _, alive, found := dpTargetSnapshot(ctx.Actors, ctx.NPCs, d.markTargetID, true)
				if !found || !alive {
					expired = true
				}
			}
		}
		if expired {
			actorID := uint32(0)
			if ctx != nil {
				actorID = ctx.ActorID
			}
			return d.restoreE1ResultLocked(actorID, false)
		}
	}
	return ActionResult{}
}
