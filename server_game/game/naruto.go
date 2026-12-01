package game

import (
	"sync"
	"time"
)

const (
	narutoBasicNormal = uint32(318100) // Phong Kiếm
	narutoSkillE      = uint32(318201) // Phân Thân Tứ Liên Đạn
	narutoBuffEDR     = uint32(318202) // Giảm 50% sát thương nhận (2.5s)
	narutoBasicClone  = uint32(318211) // Phân Thân Liên Đạn (xuyên)
	narutoBuffESlow1  = uint32(318212) // -25% tốc chạy
	narutoBuffESlow2  = uint32(318213) // -50% tốc chạy
	narutoBuffESlow3  = uint32(318214) // -75% tốc chạy
	narutoBuffEStun   = uint32(318216) // Hất tung / Choáng 1s
	narutoSkillSpace  = uint32(318301) // Toàn Phong Thủ Lý Kiếm
	narutoBuffSpSil   = uint32(318302) // Câm lặng 1s
	narutoBuffSpSlow  = uint32(318303) // Làm chậm -50% (2s)
	narutoVortexObj   = uint32(318304) // Xoáy Thủ Lý Kiếm (4s)
	narutoBuffVorSlow = uint32(318311) // Làm chậm cộng dồn
	narutoBuffVorAmp  = uint32(318313) // +50% sát thương đánh thường nhận
	narutoSkillR      = uint32(318401) // Loa Toàn Hoàn
	narutoBuffRAbsorb = uint32(318402) // Hấp thụ đạn (1s)
	narutoSkillRHit   = uint32(318411) // Nổ Loa Toàn Hoàn
	narutoBuffRRoot   = uint32(318413) // Trói 1s
	narutoBuffRAtkSpd = uint32(318414) // +50% tốc đánh (3s)
	narutoBuffRMove   = uint32(318415) // +50% tốc chạy (3s)
	narutoBuffRDash   = uint32(318416) // Buff lướt R
)

var narutoPassiveBuffs = []uint32{318101, 318102, 318103}
var narutoNineTailsBuffs = []uint32{318111, 318112, 318113, 318115, 318116, 318117}

// NarutoBehavior implements TankID 10000044 (Naruto / NarutoActions).
type NarutoBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent bool
	castEpoch     uint64
	mpNextMS      int64

	eShots  int
	eEndMS  int64
	eHits   map[uint32]int
	eHitExp map[uint32]int64

	nineTailsEndMS int64

	spaceReady   bool
	vortexActive bool
	vortexX      int16
	vortexY      int16
	vortexNextMS int64
	vortexTicks  int
}

func init() {
	RegisterTankBehavior(10000044, func() ActorBehavior {
		return &NarutoBehavior{}
	})
}

func (n *NarutoBehavior) OnSpawn(ctx *ActorContext) {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	n.spawnBuffSent = false
	n.castEpoch++
	n.mpNextMS = now + 3000

	n.eShots = 0
	n.eEndMS = 0
	n.eHits = make(map[uint32]int)
	n.eHitExp = make(map[uint32]int64)

	n.nineTailsEndMS = 0
	n.spaceReady = false
	n.vortexActive = false
	n.vortexTicks = 0
}

func (n *NarutoBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.spaceReady {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		enhanced := n.eShots > 0 && now < n.eEndMS
		nine := now < n.nineTailsEndMS
		tmpl := narutoBasicNormal
		rng := float64(408)
		spd := int16(583)
		pierce := false
		if enhanced {
			tmpl = narutoBasicClone
			rng = 480
			spd = 960
			pierce = true
			n.eShots--
		}
		mult := 1.0
		lifesteal := 0.0
		if nine {
			mult = 1.5
			lifesteal = 0.5
		}
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, int16(rng), false)
		res := ActionResult{
			BypassMPCost: true,
			Fires: []FireEvent{{
				Template:   tmpl,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      spd,
				DamageMult: mult,
				School:     "physical",
				Basic:      true,
				Piercing:   pierce,
				Lifesteal:  lifesteal,
			}},
		}
		if enhanced && n.eShots == 0 {
			res.Buffs = []BuffEvent{{TargetID: ctx.ActorID, TemplateID: narutoSkillE, InstID: narutoSkillE, Remove: true}}
			res.SlotSwaps = []SlotSwapEvent{{SlotNo: 0, SkillID: narutoBasicNormal}}
		}
		return res

	case 1:
		n.eShots = 4
		n.eEndMS = now + 5000
		return ActionResult{
			Cooldowns:       []CooldownEvent{{SlotNo: 1, SkillID: narutoSkillE, CooldownMS: 5000}},
			DamageReducePct: 0.5,
			DamageReduceMS:  2500,
			SlotSwaps:       []SlotSwapEvent{{SlotNo: 0, SkillID: narutoBasicClone}},
			Buffs: []BuffEvent{
				{TargetID: ctx.ActorID, TemplateID: narutoSkillE, InstID: narutoSkillE, Stacks: 1, DurationMS: 5000},
				{TargetID: ctx.ActorID, TemplateID: narutoBuffEDR, InstID: narutoBuffEDR, Stacks: 1, DurationMS: 2500},
			},
		}

	case 2:
		return n.useSkillSpace(ctx, destX, destY)

	case 10:
		return n.useSkillR(ctx, destX, destY)
	}
	return ActionResult{}
}

func (n *NarutoBehavior) useSkillSpace(ctx *ActorContext, destX, destY int16) ActionResult {
	n.spaceReady = true
	epoch := n.castEpoch
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 528, false)

	return ActionResult{
		Cooldowns: []CooldownEvent{{SlotNo: 2, SkillID: narutoSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: narutoSkillSpace,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    tx,
			DestY:    ty,
			Ready:    1,
		}},
		Moves: []MoveEvent{{
			DestX: ctx.PosX, DestY: ctx.PosY, Speed: 0, MoveType: 5,
		}},
		Delayed: []DelayedAction{{
			DelayMS: 500,
			Run: func() ActionResult {
				n.mu.Lock()
				if n.castEpoch != epoch || !n.spaceReady {
					n.mu.Unlock()
					return ActionResult{}
				}
				n.spaceReady = false
				n.mu.Unlock()

				return ActionResult{
					Fires: []FireEvent{{
						Template:   narutoSkillSpace,
						StartX:     ctx.PosX,
						StartY:     ctx.PosY,
						DestX:      tx,
						DestY:      ty,
						Speed:      1056,
						DamageMult: 3.5,
						School:     "physical",
					}},
				}
			},
		}},
	}
}

func (n *NarutoBehavior) useSkillR(ctx *ActorContext, destX, destY int16) ActionResult {
	tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
	dx, dy := ClipTankMotion(ctx.Walls, ctx.PosX, ctx.PosY, tx, ty, ctx.Bounds)

	return ActionResult{
		Cooldowns: []CooldownEvent{{SlotNo: 10, SkillID: narutoSkillR, CooldownMS: 8000}},
		Skills: []SkillEvent{{
			Template: narutoSkillR,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    dx,
			DestY:    dy,
		}},
		Moves: []MoveEvent{{
			DestX: dx, DestY: dy, Speed: 960, MoveType: 3,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: narutoBuffRAbsorb, InstID: narutoBuffRAbsorb, Stacks: 1, DurationMS: 1000},
			{TargetID: ctx.ActorID, TemplateID: narutoBuffRDash, InstID: narutoBuffRDash, Stacks: 1, DurationMS: 500},
		},
		AreaHits: []AreaHitEvent{{
			Shape:        "rect",
			Template:     narutoSkillRHit,
			StartX:       ctx.PosX,
			StartY:       ctx.PosY,
			DestX:        dx,
			DestY:        dy,
			Radius:       480,
			HalfWidth:    36,
			School:       "physical",
			DamageMult:   1.96,
			OnHitBuffs:   []uint32{narutoBuffRRoot},
			PushTargets:  true,
			PushDestX:    dx,
			PushDestY:    dy,
			PushSpeed:    720,
			PushMoveType: 5,
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					MPGain: 25,
					Buffs: []BuffEvent{
						{TargetID: ctx.ActorID, TemplateID: narutoBuffRAtkSpd, InstID: narutoBuffRAtkSpd, Stacks: 1, DurationMS: 3000},
						{TargetID: ctx.ActorID, TemplateID: narutoBuffRMove, InstID: narutoBuffRMove, Stacks: 1, DurationMS: 3000},
					},
				}
			},
		}},
	}
}

func (n *NarutoBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	switch template {
	case narutoBasicNormal, narutoBasicClone:
		res := ActionResult{
			MPGain: 5,
			CooldownPcts: []CooldownPctEvent{
				{SlotNo: 1, SkillID: narutoSkillE, Factor: 0.95},
				{SlotNo: 2, SkillID: narutoSkillSpace, Factor: 0.95},
				{SlotNo: 10, SkillID: narutoSkillR, Factor: 0.95},
			},
		}
		if template == narutoBasicClone && targetID != 0 {
			cnt := 0
			if exp, ok := n.eHitExp[targetID]; ok && now < exp {
				cnt = n.eHits[targetID]
			}
			res.Buffs = append(res.Buffs,
				BuffEvent{TargetID: targetID, TemplateID: narutoBuffESlow1, InstID: narutoBuffESlow1, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: narutoBuffESlow2, InstID: narutoBuffESlow2, Remove: true},
				BuffEvent{TargetID: targetID, TemplateID: narutoBuffESlow3, InstID: narutoBuffESlow3, Remove: true},
			)
			if cnt >= 3 {
				n.eHits[targetID] = 0
				n.eHitExp[targetID] = 0
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: targetID, TemplateID: narutoBuffEStun, InstID: narutoBuffEStun, Stacks: 1, DurationMS: 1000,
				})
			} else {
				n.eHits[targetID] = cnt + 1
				n.eHitExp[targetID] = now + 1500
				slows := [3]uint32{narutoBuffESlow1, narutoBuffESlow2, narutoBuffESlow3}
				res.Buffs = append(res.Buffs, BuffEvent{
					TargetID: targetID, TemplateID: slows[cnt], InstID: slows[cnt], Stacks: 1, DurationMS: 1500,
				})
			}
		}
		return res

	case narutoSkillSpace:
		vx, vy := ctx.TargetX, ctx.TargetY
		n.vortexActive = true
		n.vortexX = vx
		n.vortexY = vy
		n.vortexNextMS = now + 500
		n.vortexTicks = 0
		return ActionResult{
			Objects: []ObjectEvent{{
				Template: narutoVortexObj, PosX: vx, PosY: vy, Camp: ctx.Camp, OwnerID: ctx.ActorID, LifeMS: 4000, DestroyOnExpire: true,
			}},
			AreaHits: []AreaHitEvent{{
				Shape:      "circle",
				Template:   narutoSkillSpace,
				StartX:     vx,
				StartY:     vy,
				DestX:      vx,
				DestY:      vy,
				Radius:     144,
				School:     "physical",
				DamageMult: 3.5,
				OnHitBuffs: []uint32{narutoBuffSpSil, narutoBuffSpSlow},
			}},
		}
	}
	return ActionResult{}
}

func (n *NarutoBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	if n.spaceReady && damage > 0 {
		n.spaceReady = false
		n.castEpoch++
		return ActionResult{
			SkillStops: []SkillStopEvent{{CasterID: ctx.ActorID, SkillID: narutoSkillSpace}},
			Cooldowns:  []CooldownEvent{{SlotNo: 2, SkillID: narutoSkillSpace, CooldownMS: 5000}},
		}
	}
	return ActionResult{}
}

func (n *NarutoBehavior) OnKill(ctx *ActorContext, victimID uint32) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	now := time.Now().UnixMilli()
	n.nineTailsEndMS = now + 5000

	res := ActionResult{
		MPGain:         50,
		HealSelfMaxPct: 0.15,
	}
	for _, bid := range narutoNineTailsBuffs {
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 5000,
		})
	}
	return res
}

func (n *NarutoBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	n.mu.Lock()
	defer n.mu.Unlock()

	var res ActionResult
	if !n.spawnBuffSent {
		n.spawnBuffSent = true
		for _, bid := range narutoPassiveBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
			})
		}
	}

	if n.mpNextMS > 0 && nowMs >= n.mpNextMS {
		n.mpNextMS += 3000
		res.MPGain += 10
	}

	if n.vortexActive && nowMs >= n.vortexNextMS {
		n.vortexTicks++
		n.vortexNextMS += 500
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   narutoVortexObj,
			StartX:     n.vortexX,
			StartY:     n.vortexY,
			DestX:      n.vortexX,
			DestY:      n.vortexY,
			Radius:     144,
			School:     "physical",
			DamageMult: 0.5,
			OnHitBuffs: []uint32{narutoBuffVorSlow, narutoBuffVorAmp},
		})
		if n.vortexTicks >= 8 {
			n.vortexActive = false
		}
	}

	return res
}
