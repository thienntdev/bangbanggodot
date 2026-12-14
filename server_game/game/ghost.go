package game

import (
	"math"
	"sync"
	"time"
)

const (
	ghostBasicNormal = uint32(312100) // Hỏa Diễm Liên (đạn năng lượng)
	ghostPassiveBuff = uint32(312101) // Địa Ngục Nghiệp Hỏa
	ghostSkillE      = uint32(312201) // Ác Linh Thiết Trảo
	ghostBuffESil    = uint32(312212) // Câu Hồn Trường Liên (câm lặng 0.5s)
	ghostSkillSpace  = uint32(312301) // Đoạn Tội Chi Đồng
	ghostBuffSpRoot  = uint32(312311) // Trói chân + cấm đánh mục tiêu
	ghostBuffSpSil   = uint32(312321) // Câm lặng mục tiêu
	ghostBuffSpArmor = uint32(312331) // +200% Giáp VL bản thân
	ghostBuffSpEgDef = uint32(312341) // +200% Giáp NL bản thân
	ghostSkillR      = uint32(312401) // Địa Ngục Liệt Diễm
	ghostBuffRSlow   = uint32(312403) // Làm chậm -50% (2s)
	ghostDeathFlame  = uint32(312411) // Nổ chết khi kết thúc form

	ghostBuffSoulSlow  = uint32(312122) // Làm chậm -50% (550ms) từ aura Địa Ngục
	ghostBuffSoulMark  = uint32(312124) // Dấu ấn tăng sát thương nổ chết
	ghostBuffRevive    = uint32(312161) // Hiệu ứng hồi sinh tại chỗ
)

var ghostFormBuffs = []uint32{312111, 312114, 312115, 312116, 312117, 312118, 312121}
var ghostEmberBuffs = []uint32{312151, 312152, 312153, 312154, 312155, 312156, 312157, 312158, 312159}

// GhostBehavior implements TankID 10000038 (Ghost Rider / GhostActions).
type GhostBehavior struct {
	DefaultBehavior
	mu sync.Mutex

	spawnBuffSent  bool
	passiveReadyMS int64

	soulActive     bool
	soulNextTickMS int64
	emberStage     int

	channelActive bool
	channelTarget uint32
	channelStartX int16
	channelStartY int16
	channelEndMS  int64
	channelNextMS int64
	channelTicks  int
}

func init() {
	RegisterTankBehavior(10000038, func() ActorBehavior {
		return &GhostBehavior{}
	})
}

func (g *GhostBehavior) OnSpawn(ctx *ActorContext) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.spawnBuffSent = false
	g.passiveReadyMS = 0

	g.soulActive = false
	g.soulNextTickMS = 0
	g.emberStage = 0

	g.channelActive = false
	g.channelTarget = 0
	g.channelStartX = 0
	g.channelStartY = 0
	g.channelEndMS = 0
	g.channelNextMS = 0
	g.channelTicks = 0
}

func (g *GhostBehavior) OnSpawnResult(ctx *ActorContext) ActionResult {
	g.mu.Lock()
	g.spawnBuffSent = true
	g.mu.Unlock()
	return ActionResult{
		Buffs: []BuffEvent{{
			TargetID: ctx.ActorID, TemplateID: ghostPassiveBuff, InstID: ghostPassiveBuff, Stacks: 1,
		}},
	}
}

func (g *GhostBehavior) OnUseSkill(ctx *ActorContext, slotNo uint8, targetID uint32, destX, destY int16) ActionResult {
	if ctx.SlotOnCD {
		return ActionResult{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.soulActive || g.channelActive {
		return ActionResult{}
	}

	now := time.Now().UnixMilli()
	switch slotNo {
	case 0:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 480, false)
		return ActionResult{
			BypassMPCost: true,
			Cooldowns: []CooldownEvent{{
				SlotNo: 0, SkillID: ghostBasicNormal, CooldownMS: ctx.FireIntervalMS, ExactCooldown: true,
			}},
			Fires: []FireEvent{{
				Template:   ghostBasicNormal,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      tx,
				DestY:      ty,
				Speed:      565,
				DamageMult: 1.0,
				School:     "energy",
				Basic:      true,
			}},
		}
	case 1:
		tx, ty := Aimed(ctx.PosX, ctx.PosY, destX, destY, 720, true)
		if tx == ctx.PosX && ty == ctx.PosY {
			return ActionResult{}
		}
		return ActionResult{
			BypassMPCost: true,
			Cooldowns:    []CooldownEvent{{SlotNo: 1, SkillID: ghostSkillE, CooldownMS: 8000}},
			Fires: []FireEvent{{
				Template:            ghostSkillE,
				StartX:              ctx.PosX,
				StartY:              ctx.PosY,
				DestX:               tx,
				DestY:               ty,
				Speed:               576,
				DamageMult:          2.35,
				School:              "energy",
				ThroughWalls:        true,
				OnlyEnemyAndSummons: true,
				HitRadius:           54,
			}},
		}
	case 2:
		return g.useSkillSpace(ctx, targetID, destX, destY, now)
	case 10:
		return g.useSkillR(ctx)
	}
	return ActionResult{}
}

func (g *GhostBehavior) useSkillSpace(ctx *ActorContext, targetID uint32, destX, destY int16, now int64) ActionResult {
	if targetID == 0 || (ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(targetID)) {
		return ActionResult{}
	}
	if len(ctx.Actors) > 0 {
		valid := false
		for _, a := range ctx.Actors {
			if a.ID == targetID && a.Alive && a.Camp != ctx.Camp && !a.Untargetable && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 264 {
				valid = true
				break
			}
		}
		if !valid {
			return ActionResult{}
		}
	}
	g.channelActive = true
	g.channelTarget = targetID
	g.channelStartX = ctx.PosX
	g.channelStartY = ctx.PosY
	g.channelEndMS = now + 2500
	g.channelNextMS = now + 500
	g.channelTicks = 0

	res := ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 2, SkillID: ghostSkillSpace, CooldownMS: 25000}},
		Skills: []SkillEvent{{
			Template: ghostSkillSpace,
			TargetID: targetID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    destX,
			DestY:    destY,
		}},
		Moves: []MoveEvent{{
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
			Speed:    0,
			MoveType: 5,
		}},
		Buffs: []BuffEvent{
			{TargetID: ctx.ActorID, TemplateID: ghostBuffSpArmor, InstID: ghostBuffSpArmor, Stacks: 1, DurationMS: 2500},
			{TargetID: ctx.ActorID, TemplateID: ghostBuffSpEgDef, InstID: ghostBuffSpEgDef, Stacks: 1, DurationMS: 2500},
		},
	}
	if targetID != 0 {
		res.Buffs = append(res.Buffs,
			BuffEvent{TargetID: targetID, TemplateID: ghostBuffSpRoot, InstID: ghostBuffSpRoot, Stacks: 1, DurationMS: 2500},
			BuffEvent{TargetID: targetID, TemplateID: ghostBuffSpSil, InstID: ghostBuffSpSil, Stacks: 1, DurationMS: 2500},
		)
	}
	return res
}

func (g *GhostBehavior) useSkillR(ctx *ActorContext) ActionResult {
	return ActionResult{
		BypassMPCost: true,
		Cooldowns:    []CooldownEvent{{SlotNo: 10, SkillID: ghostSkillR, CooldownMS: 6000}},
		Skills: []SkillEvent{{
			Template: ghostSkillR,
			TargetID: ctx.ActorID,
			StartX:   ctx.PosX,
			StartY:   ctx.PosY,
			DestX:    ctx.PosX,
			DestY:    ctx.PosY,
		}},
		AreaHits: []AreaHitEvent{{
			Shape:               "circle",
			Template:            ghostSkillR,
			StartX:              ctx.PosX,
			StartY:              ctx.PosY,
			DestX:               ctx.PosX,
			DestY:               ctx.PosY,
			Radius:              192,
			School:              "energy",
			DamageMult:          2.21,
			ExtraTrueMissingPct: 0.15,
			OnHitBuffs:          []uint32{ghostBuffRSlow},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				return ActionResult{
					CooldownPcts: []CooldownPctEvent{{SlotNo: 10, SkillID: ghostSkillR, ReduceMS: 2000}},
				}
			},
		}},
	}
}

func (g *GhostBehavior) OnBulletHit(ctx *ActorContext, template uint32, targetID uint32) ActionResult {
	if template == ghostSkillE && !ctx.NonTankTarget {
		res := ActionResult{
			Buffs: []BuffEvent{{
				TargetID: targetID, TemplateID: ghostBuffESil, InstID: ghostBuffESil, Stacks: 1, DurationMS: 500,
			}},
		}
		if !ctx.AttackerDead {
			res.AreaHits = []AreaHitEvent{{
				Shape:        "circle",
				Template:     ghostSkillE,
				TargetID:     targetID,
				StartX:       ctx.PosX,
				StartY:       ctx.PosY,
				DestX:        ctx.PosX,
				DestY:        ctx.PosY,
				Radius:       5000,
				NoDamage:     true,
				PushTargets:  true,
				PushDestX:    ctx.PosX,
				PushDestY:    ctx.PosY,
				PushStopDist: 72,
				PushMoveType: 5,
			}}
		}
		return res
	}
	return ActionResult{}
}

// OnPlayerMove interrupts Ghost Rider's Space channel (312301) if the player starts moving.
func (g *GhostBehavior) OnPlayerMove(ctx *ActorContext, dir uint8, x, y int16) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.channelActive || dir > 7 {
		return ActionResult{}
	}
	return g.cancelChannelLocked(ctx.ActorID)
}

func (g *GhostBehavior) OnTakeDamage(ctx *ActorContext, attackerID uint32, damage int32, isSkill bool) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli()
	if ctx.Killed && g.soulActive {
		g.soulActive = false
		g.emberStage = 0
		px, py := ctx.PosX, ctx.PosY
		return ActionResult{
			Buffs: g.clearSoulBuffsLocked(ctx.ActorID),
			Objects: []ObjectEvent{{
				Template:        ghostDeathFlame,
				PosX:            px,
				PosY:            py,
				Camp:            ctx.Camp,
				OwnerID:         ctx.ActorID,
				LifeMS:          410,
				DestroyOnExpire: true,
			}},
			Delayed: []DelayedAction{{
				DelayMS:     410,
				RunEvenDead: true,
				Run: func() ActionResult {
					return ActionResult{
						AreaHits: []AreaHitEvent{{
							Shape:               "circle",
							Template:            ghostDeathFlame,
							StartX:              px,
							StartY:              py,
							DestX:               px,
							DestY:               py,
							Radius:              192,
							School:              "energy",
							DamageMult:          2.21,
							ExtraTrueMissingPct: 0.15,
							MarkBuff:            ghostBuffSoulMark,
							MarkBonusPerStack:   0.1,
							OnHitBuffs:          []uint32{ghostBuffRSlow},
						}},
					}
				},
			}},
		}
	}
	if ctx.Killed {
		return g.cancelChannelLocked(ctx.ActorID)
	}

	if !g.soulActive && now >= g.passiveReadyMS && ctx.Rescued {
		g.passiveReadyMS = now + 10000
		g.soulActive = true
		g.soulNextTickMS = now + 300
		g.emberStage = 0

		res := ActionResult{
			CleanseCC:      true,
			HealSelfMaxPct: 1.0,
			Shields:        []ShieldEvent{{TargetID: ctx.ActorID, MaxHPPct: 0.5}},
		}
		if stop := g.cancelChannelLocked(ctx.ActorID); stop.HasEffects() {
			res.SkillStops = append(res.SkillStops, stop.SkillStops...)
			res.Buffs = append(res.Buffs, stop.Buffs...)
		}
		for _, bid := range ghostFormBuffs {
			res.Buffs = append(res.Buffs, BuffEvent{
				TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1,
			})
		}
		return res
	}
	if g.channelActive && (ctx.Controlled || ctx.Stunned || ctx.Silenced || ctx.SelfExiled) {
		return g.cancelChannelLocked(ctx.ActorID)
	}
	return ActionResult{}
}

func (g *GhostBehavior) cancelChannelLocked(casterID uint32) ActionResult {
	if !g.channelActive {
		return ActionResult{}
	}
	g.channelActive = false
	res := ActionResult{
		SkillStops: []SkillStopEvent{{CasterID: casterID, SkillID: ghostSkillSpace}},
		Buffs:      g.clearChannelBuffsLocked(casterID),
	}
	g.channelTarget = 0
	return res
}

func (g *GhostBehavior) clearChannelBuffsLocked(casterID uint32) []BuffEvent {
	var out []BuffEvent
	out = append(out,
		BuffEvent{TargetID: casterID, TemplateID: ghostBuffSpArmor, InstID: ghostBuffSpArmor, Remove: true},
		BuffEvent{TargetID: casterID, TemplateID: ghostBuffSpEgDef, InstID: ghostBuffSpEgDef, Remove: true},
	)
	if g.channelTarget != 0 {
		out = append(out,
			BuffEvent{TargetID: g.channelTarget, TemplateID: ghostBuffSpRoot, InstID: ghostBuffSpRoot, Remove: true},
			BuffEvent{TargetID: g.channelTarget, TemplateID: ghostBuffSpSil, InstID: ghostBuffSpSil, Remove: true},
		)
	}
	return out
}

func (g *GhostBehavior) clearSoulBuffsLocked(casterID uint32) []BuffEvent {
	var out []BuffEvent
	for _, bid := range ghostFormBuffs {
		out = append(out, BuffEvent{TargetID: casterID, TemplateID: bid, InstID: bid, Remove: true})
	}
	for _, bid := range ghostEmberBuffs {
		out = append(out, BuffEvent{TargetID: casterID, TemplateID: bid, InstID: bid, Remove: true})
	}
	return out
}

func (g *GhostBehavior) OnTick(ctx *ActorContext, nowMs int64) ActionResult {
	g.mu.Lock()
	defer g.mu.Unlock()

	var res ActionResult
	if !g.spawnBuffSent {
		g.spawnBuffSent = true
		res.Buffs = append(res.Buffs, BuffEvent{
			TargetID: ctx.ActorID, TemplateID: ghostPassiveBuff, InstID: ghostPassiveBuff, Stacks: 1,
		})
	}

	// 1. Space Đoạn Tội Chi Đồng (312301): interrupts immediately on movement, hard CC, or invalid/out-of-range target;
	// otherwise deals 5 periodic ticks of 1.5x energy every 500ms within 264px.
	if g.channelActive {
		movedOrCC := ctx.PosX != g.channelStartX || ctx.PosY != g.channelStartY ||
			ctx.Controlled || ctx.Stunned || ctx.Silenced || ctx.SelfExiled
		targetValid := true
		if ctx.IsTargetInStasis != nil && ctx.IsTargetInStasis(g.channelTarget) {
			targetValid = false
		} else if len(ctx.Actors) > 0 {
			targetValid = false
			for _, a := range ctx.Actors {
				if a.ID == g.channelTarget && a.Alive && !a.Untargetable && math.Hypot(float64(a.X-ctx.PosX), float64(a.Y-ctx.PosY)) <= 264 {
					targetValid = true
					break
				}
			}
		}
		if movedOrCC || !targetValid {
			stop := g.cancelChannelLocked(ctx.ActorID)
			res.SkillStops = append(res.SkillStops, stop.SkillStops...)
			res.Buffs = append(res.Buffs, stop.Buffs...)
		} else if nowMs >= g.channelNextMS {
			g.channelTicks++
			g.channelNextMS += 500
			res.AreaHits = append(res.AreaHits, AreaHitEvent{
				Shape:      "circle",
				Template:   ghostSkillSpace,
				TargetID:   g.channelTarget,
				StartX:     ctx.PosX,
				StartY:     ctx.PosY,
				DestX:      ctx.PosX,
				DestY:      ctx.PosY,
				Radius:     264,
				School:     "energy",
				DamageMult: 1.5,
				Periodic:   true,
			})
			if g.channelTicks >= 5 || nowMs >= g.channelEndMS {
				stop := g.cancelChannelLocked(ctx.ActorID)
				res.SkillStops = append(res.SkillStops, stop.SkillStops...)
				res.Buffs = append(res.Buffs, stop.Buffs...)
			}
		}
	}

	// 2. Passive Hellfire form (312101): every 300ms deal 0.75x energy in 168px, 10 hits -> revive
	if g.soulActive && nowMs >= g.soulNextTickMS {
		g.soulNextTickMS += 300
		res.AreaHits = append(res.AreaHits, AreaHitEvent{
			Shape:      "circle",
			Template:   ghostPassiveBuff,
			StartX:     ctx.PosX,
			StartY:     ctx.PosY,
			DestX:      ctx.PosX,
			DestY:      ctx.PosY,
			Radius:     168,
			School:     "energy",
			DamageMult: 0.75,
			OnHitBuffs: []uint32{ghostBuffSoulSlow, ghostBuffSoulMark},
			OnAreaHit: func(hitCount int) ActionResult {
				if hitCount <= 0 {
					return ActionResult{}
				}
				g.mu.Lock()
				defer g.mu.Unlock()
				if !g.soulActive {
					return ActionResult{}
				}
				g.emberStage++
				var out ActionResult
				for _, bid := range ghostEmberBuffs {
					out.Buffs = append(out.Buffs, BuffEvent{TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Remove: true})
				}
				if g.emberStage < 10 {
					bid := ghostEmberBuffs[g.emberStage-1]
					out.Buffs = append(out.Buffs, BuffEvent{
						TargetID: ctx.ActorID, TemplateID: bid, InstID: bid, Stacks: 1, DurationMS: 4000,
					})
					return out
				}
				// 10th hit: revive in place
				g.soulActive = false
				g.emberStage = 0
				out.Buffs = append(out.Buffs, g.clearSoulBuffsLocked(ctx.ActorID)...)
				out.Buffs = append(out.Buffs, BuffEvent{
					TargetID: ctx.ActorID, TemplateID: ghostBuffRevive, InstID: ghostBuffRevive, Stacks: 1, DurationMS: 1000,
				})
				out.HealSelfMaxPct = 0.5
				return out
			},
		})
	}

	return res
}
